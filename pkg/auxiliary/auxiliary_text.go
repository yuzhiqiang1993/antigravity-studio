package auxiliary

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

var auxiliaryRetryDelayFn = defaultAuxiliaryRetryDelay

func defaultAuxiliaryRetryDelay(ctx context.Context) bool {
	return network.SleepContext(ctx, time.Duration(300+rand.IntN(601))*time.Millisecond)
}

func waitAuxiliaryRetryDelay(ctx context.Context) bool {
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	if fn := auxiliaryRetryDelayFn; fn != nil {
		return fn(ctx)
	}
	return true
}

// AuxiliaryTextAttempt 是一次真实辅助文本生成请求的结果，不包含 loadCodeAssist。
// StatusCode 为实际收到的 HTTP 状态；未收到响应时为 0。ResponseBody 保留有界的原始响应，
// 包括失败或读取中断时的部分内容。LocalProxy 请求由网关记日志，调用方不得重复记录。
// Account 仅在官方直连时设置；调用方不得修改其内容或持久化其中的凭据。
type AuxiliaryTextAttempt struct {
	StartedAt    time.Time
	DurationMs   int64
	ModelID      string
	Account      *model.AccountInfo
	RequestBody  []byte
	ResponseBody []byte
	StatusCode   int
	RetryAfterMs int64
	Err          error
	LocalProxy   bool
}

// AuxiliaryExecution 是提示词优化、会话标题和底层辅助文本共用的账号与上游通道。
type AuxiliaryExecution struct {
	Account            *model.AccountInfo                    `json:"-"`
	Accounts           []model.AccountInfo                   `json:"-"`
	PreselectedAccount bool                                  `json:"-"`
	Quotas             map[string]model.AccountQuotaSnapshot `json:"-"`
	OfficialModels     []model.OfficialCatalogModel          `json:"-"`
	LookupPlaceholder  func(string) (string, bool)           `json:"-"`
	HTTPClient         *http.Client                          `json:"-"`
	ClientForAccount   func(*model.AccountInfo) *http.Client `json:"-"`
	WriteProjectID     network.ProjectIDWriter               `json:"-"`
	UserAgentProvider  func() string                         `json:"-"`
	OfficialEndpoint   string                                `json:"-"`
	LocalProxyBaseURL  string                                `json:"-"`
	// ForceLocalProxy 表示调用方已将 ModelID 解析为 BYOK。
	ForceLocalProxy bool   `json:"-"`
	ClientSource    string `json:"-"`
	OperationID     string `json:"-"`
}

// AuxiliaryTextRequest 统一的辅助文本生成底层执行入参（提示词优化与会话标题生成共用）。
type AuxiliaryTextRequest struct {
	ModelID                 string
	SystemPrompt            string
	UserInput               string
	ConversationID          string
	Language                string
	MaxOutputTokensOverride int
	AuxiliaryExecution
	OnAttempt func(AuxiliaryTextAttempt)
}

// AuxiliaryTextSpec 定义具体辅助文本任务的协议参数与本地化提示。
type AuxiliaryTextSpec struct {
	Purpose           string
	Temperature       float64
	MaxOutputTokens   int
	Timeout           time.Duration
	ActionZh          string
	ActionEn          string
	MissingModelZh    string
	MissingModelEn    string
	SwitchModelHintZh string
	SwitchModelHintEn string
}

func (s AuxiliaryTextSpec) effectiveTimeout() time.Duration {
	if s.Timeout > 0 {
		return s.Timeout
	}
	return model.PromptOptimizeTimeout
}

func effectiveMaxOutputTokens(req AuxiliaryTextRequest, spec AuxiliaryTextSpec) int {
	if req.MaxOutputTokensOverride > 0 {
		return req.MaxOutputTokensOverride
	}
	return spec.MaxOutputTokens
}

func beginAuxiliaryCall(ctx context.Context, lang string, spec AuxiliaryTextSpec) (context.Context, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, wrapAuxiliaryTimeoutError(lang, spec, spec.effectiveTimeout(), err)
	}
	return ctx, nil
}

func executeAuxiliaryText[T any](
	ctx context.Context,
	req AuxiliaryTextRequest,
	spec AuxiliaryTextSpec,
	parseOfficial func([]byte) (T, error),
	parseLocalProxy func([]byte) (T, error),
) (T, int64, error) {
	var zero T
	ctx, err := beginAuxiliaryCall(ctx, req.Language, spec)
	if err != nil {
		return zero, 0, err
	}
	timeout := spec.effectiveTimeout()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	modelID := strings.TrimSpace(req.ModelID)
	if modelID == "" {
		return zero, 0, errors.New(model.LocalizedText(req.Language, spec.MissingModelZh, spec.MissingModelEn))
	}

	client := network.WithTimeoutClient(req.HTTPClient, timeout)
	start := time.Now()

	if req.ForceLocalProxy {
		localProxy := strings.TrimRight(strings.TrimSpace(req.LocalProxyBaseURL), "/")
		if localProxy == "" {
			return zero, 0, fmt.Errorf(model.LocalizedText(req.Language,
				"本地代理网关未运行，无法调用模型 %s，请开启网关或%s",
				"Local proxy gateway is not running, cannot call model %s; start the gateway or %s"),
				modelID, model.LocalizedText(req.Language, spec.SwitchModelHintZh, spec.SwitchModelHintEn))
		}
		res, err := callLocalProxyAuxiliaryText(ctx, localProxy, modelID, client, req, spec, parseLocalProxy)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return zero, 0, wrapAuxiliaryTimeoutError(req.Language, spec, timeout, context.DeadlineExceeded)
			}
			return zero, 0, fmt.Errorf(model.LocalizedText(req.Language,
				"模型 %s 调用失败: %w，%s",
				"Model %s call failed: %w; %s"),
				modelID, err, model.LocalizedText(req.Language, spec.SwitchModelHintZh, spec.SwitchModelHintEn))
		}
		return res, time.Since(start).Milliseconds(), nil
	}

	return executeOfficialAuxiliaryText(ctx, req, spec, modelID, client, start, parseOfficial)
}

func wrapAuxiliaryTimeoutError(lang string, spec AuxiliaryTextSpec, timeout time.Duration, err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf(model.LocalizedText(lang,
			"%s超时（总上限 %d 秒），请检查网络连接或更换更快的 Flash 模型: %w",
			"%s timed out (%ds limit); check your network or try a faster Flash model: %w",
		), model.LocalizedText(lang, spec.ActionZh, spec.ActionEn), timeout/time.Second, err)
	}
	return err
}

func resolveAccountAuxiliaryClient(req AuxiliaryTextRequest, fallback *http.Client, acc *model.AccountInfo, timeout time.Duration) *http.Client {
	if req.ClientForAccount != nil && acc != nil {
		if c := req.ClientForAccount(acc); c != nil {
			return network.WithTimeoutClient(c, timeout)
		}
	}
	return fallback
}

func executeOfficialAuxiliaryText[T any](
	ctx context.Context,
	req AuxiliaryTextRequest,
	spec AuxiliaryTextSpec,
	modelID string,
	fallbackClient *http.Client,
	start time.Time,
	parseOfficial func([]byte) (T, error),
) (T, int64, error) {
	var zero T
	timeout := spec.effectiveTimeout()
	endpoint, baseURL := resolveOptimizeEndpoint(req.OfficialEndpoint)
	var accounts []model.AccountInfo
	if req.PreselectedAccount {
		if isUsableAccountToken(req.Account) && req.Account.Status != model.AccountStatusError {
			accounts = []model.AccountInfo{*req.Account}
		}
	} else {
		accounts = selectUsableOptimizeAccounts(req.Account, req.Accounts, req.Quotas, modelID)
		accounts = accounts[:min(len(accounts), promptOptimizeMaxAccountsTry)]
	}
	var lastErr error
	for i := range accounts {
		if i > 0 && !waitAuxiliaryRetryDelay(ctx) {
			if lastErr != nil && !errors.Is(lastErr, context.DeadlineExceeded) {
				return zero, 0, fmt.Errorf(
					model.LocalizedText(req.Language, "模型 %s 调用失败: %w，%s", "Model %s call failed: %w; %s"),
					modelID, lastErr, model.LocalizedText(req.Language, spec.SwitchModelHintZh, spec.SwitchModelHintEn),
				)
			}
			return zero, 0, wrapAuxiliaryTimeoutError(req.Language, spec, timeout, ctx.Err())
		}
		if err := ctx.Err(); err != nil {
			if lastErr != nil && !errors.Is(lastErr, context.DeadlineExceeded) {
				return zero, 0, fmt.Errorf(
					model.LocalizedText(req.Language, "模型 %s 调用失败: %w，%s", "Model %s call failed: %w; %s"),
					modelID, lastErr, model.LocalizedText(req.Language, spec.SwitchModelHintZh, spec.SwitchModelHintEn),
				)
			}
			return zero, 0, wrapAuxiliaryTimeoutError(req.Language, spec, timeout, err)
		}
		acc := &accounts[i]
		accClient := resolveAccountAuxiliaryClient(req, fallbackClient, acc, timeout)
		projectID, projErr := resolveOptimizeProjectID(ctx, acc, baseURL, accClient, req.WriteProjectID)
		if projErr != nil {
			lastErr = projErr
			break
		}
		attemptCtx, cancelAttempt := optimizeAttemptContext(ctx, i+1 < len(accounts))
		res, err := callCloudCodeAuxiliaryText(attemptCtx, endpoint, acc, projectID, modelID, accClient, req, spec, parseOfficial)
		cancelAttempt()
		if err == nil {
			return res, time.Since(start).Milliseconds(), nil
		}
		lastErr = err
	}
	if lastErr != nil {
		if errors.Is(lastErr, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return zero, 0, wrapAuxiliaryTimeoutError(req.Language, spec, timeout, context.DeadlineExceeded)
		}
		return zero, 0, fmt.Errorf(
			model.LocalizedText(req.Language, "模型 %s 调用失败: %w，%s", "Model %s call failed: %w; %s"),
			modelID, lastErr, model.LocalizedText(req.Language, spec.SwitchModelHintZh, spec.SwitchModelHintEn),
		)
	}
	return zero, 0, fmt.Errorf(
		model.LocalizedText(
			req.Language,
			"当前没有可用于模型 %s 的健康账号或可用配额，%s",
			"No healthy account or quota available for model %s; %s",
		),
		modelID, model.LocalizedText(req.Language, spec.SwitchModelHintZh, spec.SwitchModelHintEn),
	)
}

func callCloudCodeAuxiliaryText[T any](
	ctx context.Context,
	endpoint string,
	account *model.AccountInfo,
	projectID string,
	modelID string,
	client *http.Client,
	req AuxiliaryTextRequest,
	spec AuxiliaryTextSpec,
	parseOfficial func([]byte) (T, error),
) (result T, retErr error) {
	lang := req.Language
	attempt := AuxiliaryTextAttempt{ModelID: modelID, Account: account}
	defer func() { finishAuxiliaryAttempt(req.OnAttempt, attempt, retErr) }()

	genConfig := map[string]any{
		"candidateCount":  1,
		"maxOutputTokens": effectiveMaxOutputTokens(req, spec),
		"temperature":     spec.Temperature,
	}
	if thinkingCfg := auxiliaryThinkingConfig(modelID, account, req.Quotas, auxiliaryThinkingResolveOpts{
		officialModels:    req.OfficialModels,
		lookupPlaceholder: req.LookupPlaceholder,
	}); thinkingCfg != nil {
		genConfig["thinkingConfig"] = thinkingCfg
	}

	ua, uaErr := network.ResolveCloudCodeUserAgentStrict(req.UserAgentProvider)
	if uaErr != nil {
		return result, uaErr
	}
	innerReq := map[string]any{
		"systemInstruction": map[string]any{
			"parts": []map[string]string{{"text": req.SystemPrompt}},
		},
		"contents": []map[string]any{
			{
				"role":  "user",
				"parts": []map[string]string{{"text": req.UserInput}},
			},
		},
		"generationConfig": genConfig,
	}
	bodyBytes, err := network.BuildOfficialGenerateEnvelope(projectID, modelID, innerReq, ua)
	if err != nil {
		return result, err
	}
	wantSSE := strings.Contains(strings.ToLower(endpoint), "streamgeneratecontent")
	attempt.RequestBody = bodyBytes
	respBytes, err := postCloudCodeJSONAttemptWithAction(ctx, client, endpoint, account.Tokens.AccessToken, bodyBytes, wantSSE, lang, spec.ActionZh, spec.ActionEn, ua, &attempt)
	attempt.ResponseBody = respBytes
	if err != nil {
		return result, err
	}

	return parseOfficial(respBytes)
}

type chatCompletionsRequest struct {
	Model       string               `json:"model"`
	Messages    []chatCompletionsMsg `json:"messages"`
	Temperature float64              `json:"temperature"`
	MaxTokens   int                  `json:"max_tokens"`
	Stream      bool                 `json:"stream"`
}

type chatCompletionsMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func callLocalProxyAuxiliaryText[T any](
	ctx context.Context,
	baseURL string,
	modelID string,
	client *http.Client,
	auxReq AuxiliaryTextRequest,
	spec AuxiliaryTextSpec,
	parseLocalProxy func([]byte) (T, error),
) (result T, retErr error) {
	lang := auxReq.Language
	attempt := AuxiliaryTextAttempt{ModelID: modelID, LocalProxy: true}
	defer func() { finishAuxiliaryAttempt(auxReq.OnAttempt, attempt, retErr) }()

	body, err := json.Marshal(chatCompletionsRequest{
		Model: modelID,
		Messages: []chatCompletionsMsg{
			{Role: "system", Content: auxReq.SystemPrompt},
			{Role: "user", Content: auxReq.UserInput},
		},
		Temperature: spec.Temperature,
		MaxTokens:   effectiveMaxOutputTokens(auxReq, spec),
		Stream:      false,
	})
	if err != nil {
		return result, err
	}

	endpoint := strings.TrimRight(baseURL, "/") + "/v1/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return result, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Session-Id", auxReq.ConversationID)
	req.Header.Set("X-Client-Source", auxReq.ClientSource)
	req.Header.Set("X-Studio-Request-Purpose", spec.Purpose)
	req.Header.Set("X-Studio-Operation-Id", auxReq.OperationID)

	attempt.RequestBody = body
	attempt.StartedAt = time.Now()
	resp, err := client.Do(req)
	if resp != nil {
		attempt.StatusCode = resp.StatusCode
	}
	if err != nil {
		return result, fmt.Errorf(model.LocalizedText(lang, "本地代理%s请求失败: %w", "Local proxy %s request failed: %w"), model.LocalizedText(lang, spec.ActionZh, strings.ToLower(spec.ActionEn)), err)
	}
	defer resp.Body.Close()

	raw, err := readOptimizeBodyWithLimit(resp.Body, model.LocalizedText(lang, "本地代理"+spec.ActionZh+"响应", "Local proxy "+strings.ToLower(spec.ActionEn)+" response"), lang)
	attempt.ResponseBody = raw
	if err != nil {
		return result, err
	}
	if resp.StatusCode != http.StatusOK {
		return result, fmt.Errorf(model.LocalizedText(lang, "本地代理返回 HTTP %d: %s", "Local proxy returned HTTP %d: %s"), resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	return parseLocalProxy(raw)
}

func finishAuxiliaryAttempt(onAttempt func(AuxiliaryTextAttempt), attempt AuxiliaryTextAttempt, err error) {
	if onAttempt == nil || attempt.StartedAt.IsZero() {
		return
	}
	attempt.DurationMs = time.Since(attempt.StartedAt).Milliseconds()
	if attempt.Err != nil {
		attempt.Err = errors.Join(err, attempt.Err)
	} else {
		attempt.Err = err
	}
	onAttempt(attempt)
}

func postCloudCodeJSONAttemptWithAction(
	ctx context.Context,
	client *http.Client,
	endpoint, token string,
	bodyBytes []byte,
	sse bool,
	lang, actionZh, actionEn, userAgent string,
	attempt *AuxiliaryTextAttempt,
) ([]byte, error) {
	ua := strings.TrimSpace(userAgent)
	if ua == "" {
		var uaErr error
		ua, uaErr = network.ResolveCloudCodeUserAgentStrict()
		if uaErr != nil {
			return nil, uaErr
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	if sse {
		req.Header.Set("Accept", "text/event-stream")
	} else {
		req.Header.Set("Accept", "application/json")
	}
	req.Header.Set("User-Agent", ua)

	if attempt != nil {
		attempt.StartedAt = time.Now()
	}
	resp, err := client.Do(req)
	if attempt != nil && resp != nil {
		attempt.StatusCode = resp.StatusCode
	}
	if err != nil {
		return nil, fmt.Errorf(model.LocalizedText(lang, "%s请求失败: %w", "%s request failed: %w"), model.LocalizedText(lang, actionZh, actionEn), err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		if attempt != nil && resp.StatusCode == http.StatusTooManyRequests {
			attempt.RetryAfterMs = parseHTTPHeaderRetryAfterMs(resp.Header.Get("Retry-After"))
		}
		const maxErrorBytes = 1024
		rawErr, readErr := io.ReadAll(io.LimitReader(resp.Body, maxErrorBytes))
		if attempt != nil {
			// 保持调用方原有 HTTP 错误语义，回调额外保留错误响应读取时的取消/超时。
			attempt.Err = readErr
		}
		return rawErr, fmt.Errorf(model.LocalizedText(lang, "上游返回 HTTP %d: %s", "Upstream returned HTTP %d: %s"), resp.StatusCode, strings.TrimSpace(string(rawErr)))
	}

	return readOptimizeBodyWithLimit(resp.Body, model.LocalizedText(lang, actionZh+"响应", actionEn+" response"), lang)
}

func parseHTTPHeaderRetryAfterMs(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	if secs, err := strconv.Atoi(raw); err == nil {
		if secs <= 0 {
			return 0
		}
		return int64(secs) * 1000
	}
	if at, err := http.ParseTime(raw); err == nil {
		ms := time.Until(at).Milliseconds()
		if ms > 0 {
			return ms
		}
	}
	return 0
}

// extractChatCompletionContent 取出 OpenAI 兼容响应的正文。
func extractChatCompletionContent(raw []byte) string {
	var parsed struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(raw, &parsed) != nil || len(parsed.Choices) == 0 {
		return ""
	}
	contentRaw := bytes.TrimSpace(parsed.Choices[0].Message.Content)
	if len(contentRaw) == 0 || bytes.Equal(contentRaw, []byte("null")) {
		return ""
	}
	var text string
	if json.Unmarshal(contentRaw, &text) == nil {
		return strings.TrimSpace(text)
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(contentRaw, &blocks) == nil {
		var sb strings.Builder
		for _, block := range blocks {
			kind := strings.ToLower(strings.TrimSpace(block.Type))
			if kind == "reasoning" || kind == "thinking" {
				continue
			}
			if block.Text != "" {
				sb.WriteString(block.Text)
			}
		}
		return strings.TrimSpace(sb.String())
	}
	return ""
}

// sanitizeUTF8 丢弃非法 UTF-8 字节，避免辅助文本包耦合会话解析层。
func sanitizeUTF8(value string) string {
	if utf8.ValidString(value) {
		return value
	}
	return strings.ToValidUTF8(value, "")
}
