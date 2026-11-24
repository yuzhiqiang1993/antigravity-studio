package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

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

// AuxiliaryTextRequest 统一的辅助文本生成底层执行入参（提示词优化与会话标题生成共用）。
type AuxiliaryTextRequest struct {
	ModelID                 string
	SystemPrompt            string
	UserInput               string
	ConversationID          string
	Language                string
	MaxOutputTokensOverride int
	Account                 *model.AccountInfo
	Accounts                []model.AccountInfo
	Quotas                  map[string]model.AccountQuotaSnapshot
	OfficialModels          []model.OfficialCatalogModel
	LookupPlaceholder       func(string) (string, bool)
	HTTPClient              *http.Client
	ClientForAccount        func(*model.AccountInfo) *http.Client
	WriteProjectID          network.ProjectIDWriter
	OfficialEndpoint        string
	LocalProxyBaseURL       string
	ForceLocalProxy         bool
	ClientSource            string
	OperationID             string
	OnAttempt               func(AuxiliaryTextAttempt)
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

func executeAuxiliaryText[T any](
	ctx context.Context,
	req AuxiliaryTextRequest,
	spec AuxiliaryTextSpec,
	parseOfficial func([]byte) (T, error),
	parseLocalProxy func([]byte) (T, error),
) (T, int64, error) {
	var zero T
	if ctx == nil {
		ctx = context.Background()
	}
	timeout := spec.effectiveTimeout()
	if err := ctx.Err(); err != nil {
		return zero, 0, wrapAuxiliaryTimeoutError(req.Language, spec, timeout, err)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	modelID := strings.TrimSpace(req.ModelID)
	if modelID == "" {
		return zero, 0, errors.New(optimizeText(req.Language, spec.MissingModelZh, spec.MissingModelEn))
	}

	client := network.WithTimeoutClient(req.HTTPClient, timeout)
	start := time.Now()

	if req.ForceLocalProxy {
		localProxy := strings.TrimRight(strings.TrimSpace(req.LocalProxyBaseURL), "/")
		if localProxy == "" {
			return zero, 0, fmt.Errorf(optimizeText(req.Language,
				"本地代理网关未运行，无法调用模型 %s，请开启网关或%s",
				"Local proxy gateway is not running, cannot call model %s; start the gateway or %s"),
				modelID, spec.SwitchModelHintEn)
		}
		res, err := callLocalProxyAuxiliaryText(ctx, localProxy, modelID, client, req, spec, parseLocalProxy)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return zero, 0, wrapAuxiliaryTimeoutError(req.Language, spec, timeout, context.DeadlineExceeded)
			}
			return zero, 0, fmt.Errorf(optimizeText(req.Language,
				"模型 %s 调用失败: %w，%s",
				"Model %s call failed: %w; %s"),
				modelID, err, optimizeText(req.Language, spec.SwitchModelHintZh, spec.SwitchModelHintEn))
		}
		return res, time.Since(start).Milliseconds(), nil
	}

	return executeOfficialAuxiliaryText(ctx, req, spec, modelID, client, start, parseOfficial)
}

func wrapAuxiliaryTimeoutError(lang string, spec AuxiliaryTextSpec, timeout time.Duration, err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf(optimizeText(lang,
			"%s超时（总上限 %d 秒），请检查网络连接或更换更快的 Flash 模型: %w",
			"%s timed out (%ds limit); check your network or try a faster Flash model: %w",
		), optimizeText(lang, spec.ActionZh, spec.ActionEn), timeout/time.Second, err)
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
	accounts := selectUsableOptimizeAccounts(req.Account, req.Accounts, req.Quotas, modelID)
	accounts = accounts[:min(len(accounts), promptOptimizeMaxAccountsTry)]
	var lastErr error
	for i := range accounts {
		if err := ctx.Err(); err != nil {
			if lastErr != nil && !errors.Is(lastErr, context.DeadlineExceeded) {
				return zero, 0, fmt.Errorf(
					optimizeText(req.Language, "模型 %s 调用失败: %w，%s", "Model %s call failed: %w; %s"),
					modelID, lastErr, optimizeText(req.Language, spec.SwitchModelHintZh, spec.SwitchModelHintEn),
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
			optimizeText(req.Language, "模型 %s 调用失败: %w，%s", "Model %s call failed: %w; %s"),
			modelID, lastErr, optimizeText(req.Language, spec.SwitchModelHintZh, spec.SwitchModelHintEn),
		)
	}
	return zero, 0, fmt.Errorf(
		optimizeText(
			req.Language,
			"当前没有可用于模型 %s 的健康账号或可用配额，%s",
			"No healthy account or quota available for model %s; %s",
		),
		modelID, optimizeText(req.Language, spec.SwitchModelHintZh, spec.SwitchModelHintEn),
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

	ua, uaErr := network.ResolveCloudCodeUserAgentStrict()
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
		return result, fmt.Errorf(optimizeText(lang, "本地代理%s请求失败: %w", "Local proxy %s request failed: %w"), optimizeText(lang, spec.ActionZh, strings.ToLower(spec.ActionEn)), err)
	}
	defer resp.Body.Close()

	raw, err := readOptimizeBodyWithLimit(resp.Body, optimizeText(lang, "本地代理"+spec.ActionZh+"响应", "Local proxy "+strings.ToLower(spec.ActionEn)+" response"), lang)
	attempt.ResponseBody = raw
	if err != nil {
		return result, err
	}
	if resp.StatusCode != http.StatusOK {
		return result, fmt.Errorf(optimizeText(lang, "本地代理返回 HTTP %d: %s", "Local proxy returned HTTP %d: %s"), resp.StatusCode, strings.TrimSpace(string(raw)))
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
		req.Header.Set("Accept", "text/event-stream, application/json")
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
		return nil, fmt.Errorf(optimizeText(lang, "%s请求失败: %w", "%s request failed: %w"), optimizeText(lang, actionZh, actionEn), err)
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
		return rawErr, fmt.Errorf(optimizeText(lang, "上游返回 HTTP %d: %s", "Upstream returned HTTP %d: %s"), resp.StatusCode, strings.TrimSpace(string(rawErr)))
	}

	return readOptimizeBodyWithLimit(resp.Body, optimizeText(lang, actionZh+"响应", actionEn+" response"), lang)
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

var gemini3Or4AuxPattern = regexp.MustCompile(`(?i)(?:^|[/._-])gemini[-_]?[34](?:\D|$)`)

type auxiliaryThinkingResolveOpts struct {
	officialModels    []model.OfficialCatalogModel
	lookupPlaceholder func(string) (string, bool)
}

func auxiliaryThinkingConfig(
	modelID string,
	account *model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	opts ...auxiliaryThinkingResolveOpts,
) map[string]any {
	norm := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model.NormalizeModelID(modelID))), "models/")
	if norm == "" {
		return nil
	}
	var opt auxiliaryThinkingResolveOpts
	if len(opts) > 0 {
		opt = opts[0]
	}
	resolved := norm
	if opt.lookupPlaceholder != nil {
		if canon, ok := opt.lookupPlaceholder(norm); ok && strings.TrimSpace(canon) != "" {
			resolved = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(canon)), "models/")
		} else if strings.HasPrefix(norm, "model_placeholder_") {
			return nil
		}
	} else if strings.HasPrefix(norm, "model_placeholder_") {
		return nil
	}

	identifiers := collectAuxiliaryModelIdentifiers(norm, resolved, account, quotas, opt.lookupPlaceholder)
	if isCatalogFixedOrDisabledThinking(identifiers, opt.officialModels) {
		return nil
	}
	for _, id := range identifiers {
		if hasFixedThinkingTierIdentifier(id) {
			return nil
		}
	}
	if model.IsGemini25Flash(resolved) && !strings.Contains(resolved, "lite") {
		return map[string]any{"thinkingBudget": 0}
	}
	if gemini3Or4AuxPattern.MatchString(resolved) && !strings.Contains(resolved, "lite") {
		return map[string]any{"thinkingLevel": "LOW"}
	}
	return nil
}

func collectAuxiliaryModelIdentifiers(
	norm, resolved string,
	account *model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	lookupPlaceholder func(string) (string, bool),
) []string {
	identifiers := []string{norm}
	if resolved != norm {
		identifiers = append(identifiers, resolved)
	}
	if quotas == nil {
		return identifiers
	}
	collectFromSnap := func(snap model.AccountQuotaSnapshot) {
		for _, q := range snap.Models {
			qID := strings.ToLower(model.NormalizeModelID(q.ID))
			qRT := strings.ToLower(model.NormalizeModelID(q.RuntimeModelID))
			if qID != norm && qRT != norm && qID != resolved && qRT != resolved {
				continue
			}
			for _, extra := range []string{qID, qRT} {
				if extra == "" {
					continue
				}
				identifiers = append(identifiers, extra)
				if lookupPlaceholder != nil {
					if canon, ok := lookupPlaceholder(extra); ok && canon != "" {
						identifiers = append(identifiers, strings.TrimPrefix(strings.ToLower(strings.TrimSpace(canon)), "models/"))
					}
				}
			}
		}
	}
	if account != nil {
		if snap, ok := quotas[account.ID]; ok {
			collectFromSnap(snap)
		}
		return identifiers
	}
	for _, snap := range quotas {
		collectFromSnap(snap)
	}
	return identifiers
}

func isCatalogFixedOrDisabledThinking(identifiers []string, official []model.OfficialCatalogModel) bool {
	if len(official) == 0 {
		return false
	}
	matchSet := make(map[string]bool, len(identifiers))
	for _, id := range identifiers {
		if clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model.NormalizeModelID(id))), "models/"); clean != "" {
			matchSet[clean] = true
		}
	}
	for _, m := range official {
		matched := false
		for _, raw := range []string{m.CatalogModelID, m.CanonicalModelID, m.RuntimeModelID} {
			if clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model.NormalizeModelID(raw))), "models/"); clean != "" && matchSet[clean] {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		if !m.SupportsReasoning {
			return true
		}
		if m.ReasoningProfile != nil && m.ReasoningProfile.Level != nil {
			lvl := strings.ToLower(strings.TrimSpace(*m.ReasoningProfile.Level))
			if lvl != "" && lvl != "adaptive" {
				return true
			}
		}
	}
	return false
}

func hasFixedThinkingTierIdentifier(id string) bool {
	stripped := strings.TrimSpace(model.StripContextWindowSuffix(strings.ToLower(strings.TrimSpace(id))))
	if stripped == "" {
		stripped = strings.ToLower(strings.TrimSpace(id))
	}
	for _, suffix := range []string{
		"-low", "_low", "-minimal", "_minimal",
		"-medium", "_medium", "-mid", "_mid",
		"-high", "_high", "-xhigh", "_xhigh", "-x-high", "-x_high",
		"-max", "_max", "-tiered", "_tiered",
		"-off", "_off", "-none", "_none", "-disabled", "_disabled",
	} {
		if strings.HasSuffix(stripped, suffix) {
			return true
		}
	}
	return false
}
