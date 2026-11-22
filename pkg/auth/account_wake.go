package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

type wakeCandidateObserverKey struct{}

// WithWakeCandidateObserver 注入候选模型尝试回调，用于在开始请求或回退候选时实时通知当前执行的模型 ID。
func WithWakeCandidateObserver(ctx context.Context, fn func(modelID string)) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, wakeCandidateObserverKey{}, fn)
}

// AccountWakeResult 账号唤醒探测结果
type AccountWakeResult struct {
	AccountID       string `json:"account_id"`
	Email           string `json:"email"`
	ModelID         string `json:"model_id"`
	Success         bool   `json:"success"`
	LatencyMs       int64  `json:"latency_ms"`
	ResponseText    string `json:"response_text,omitempty"`
	ErrorMessage    string `json:"error_message,omitempty"`
	IsRateLimited   bool   `json:"is_rate_limited"`
	ExecutedModelID string `json:"executed_model_id"`
}

// wakeCloudCodeBaseURL 解析唤醒请求的目标 CloudCode 上游基地址。
// 额度唤醒必须使用当前指定账号凭据直连官方上游，严禁将请求发往本地网关触发 AccountPool 调度策略换号。
func wakeCloudCodeBaseURL(registry *network.Registry) string {
	if custom := network.CloudCodeEnvBaseURL(); custom != "" {
		if registry != nil && registry.IsSelfGatewayURL(custom) {
			return network.DefaultCloudCodeBaseURL
		}
		return custom
	}
	return network.DefaultCloudCodeBaseURL
}

// WakeAccountWithCandidatesContext 带上下文控制的候选模型链探测执行函数。
func WakeAccountWithCandidatesContext(ctx context.Context, account *model.AccountInfo, token string, candidates []string, prompt string, registry *network.Registry, writeProject network.ProjectIDWriter) (*AccountWakeResult, error) {
	if account == nil {
		return nil, fmt.Errorf("account cannot be nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	effectivePrompt := strings.TrimSpace(prompt)
	if effectivePrompt == "" {
		effectivePrompt = "hi，你是什么模型"
	}

	seen := make(map[string]bool)
	var uniqueCandidates []string
	for _, c := range candidates {
		trimmed := strings.TrimPrefix(strings.TrimSpace(c), "models/")
		if trimmed != "" && !seen[trimmed] {
			seen[trimmed] = true
			uniqueCandidates = append(uniqueCandidates, trimmed)
		}
	}

	if len(uniqueCandidates) == 0 {
		return nil, fmt.Errorf("未指定有效候选模型")
	}
	const maxWakeModelCandidates = 2
	if len(uniqueCandidates) > maxWakeModelCandidates {
		uniqueCandidates = uniqueCandidates[:maxWakeModelCandidates]
	}

	client := &http.Client{Timeout: 18 * time.Second}
	if registry != nil {
		client = registry.GetAPIClient(account)
	}

	// 1. 解析/读取真实项目 ID（复用账号专属客户端，直连目标上游，缺失直接报错）
	baseURL := wakeCloudCodeBaseURL(registry)
	projectID, err := network.ResolveCloudCodeProjectID(ctx, client, baseURL, *account, token, nil, writeProject)
	if err != nil {
		return nil, err
	}
	account.CloudCodeProjectID = projectID

	probe := wakeProbeRequest{baseURL: baseURL, projectID: projectID, token: token, prompt: effectivePrompt}
	return probe.run(ctx, client, account, uniqueCandidates)
}

type wakeProbeRequest struct{ baseURL, projectID, token, prompt string }

func (p wakeProbeRequest) request(ctx context.Context, cand string) (*http.Request, error) {
	ua, err := network.ResolveCloudCodeUserAgentStrict()
	if err != nil {
		return nil, err
	}
	bodyBytes, err := network.BuildOfficialProbePayload(p.projectID, cand, p.prompt, ua)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		p.baseURL+"/v1internal:streamGenerateContent?alt=sse",
		bytes.NewReader(bodyBytes),
	)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

type wakeAttemptFailure struct {
	modelID     string
	errMsg      string
	isRateLimit bool
}

func recordWakeFailure(current **wakeAttemptFailure, modelID, errMsg string, rateLimited bool) {
	// 若前序候选已命中 429 限流而回退候选非 429（如无权限 403 / 404），
	// 保留 429 尝试的模型、报错和限流标记，确保 ExecutedModelID、ErrorMessage 与 IsRateLimited 始终同源。
	if *current != nil && (*current).isRateLimit && !rateLimited {
		return
	}
	*current = &wakeAttemptFailure{modelID: modelID, errMsg: errMsg, isRateLimit: rateLimited}
}

func buildFailedWakeResult(account *model.AccountInfo, primaryModel string, startTime time.Time, fallbackModel string, chosen *wakeAttemptFailure) *AccountWakeResult {
	execModel, lastErr, isRateLimit := fallbackModel, "", false
	if chosen != nil {
		execModel, lastErr, isRateLimit = chosen.modelID, chosen.errMsg, chosen.isRateLimit
	}
	return &AccountWakeResult{
		AccountID:       account.ID,
		Email:           account.Profile.Email,
		ModelID:         primaryModel,
		Success:         false,
		LatencyMs:       time.Since(startTime).Milliseconds(),
		ErrorMessage:    lastErr,
		IsRateLimited:   isRateLimit,
		ExecutedModelID: execModel,
	}
}

func (p wakeProbeRequest) run(ctx context.Context, client *http.Client, account *model.AccountInfo, uniqueCandidates []string) (*AccountWakeResult, error) {
	var chosenFailure *wakeAttemptFailure
	startTime := time.Now()
	cancelled := func(cand string, rateLimited bool, err error) (*AccountWakeResult, error) {
		return &AccountWakeResult{
			AccountID:       account.ID,
			Email:           account.Profile.Email,
			ModelID:         uniqueCandidates[0],
			LatencyMs:       time.Since(startTime).Milliseconds(),
			ErrorMessage:    err.Error(),
			IsRateLimited:   rateLimited,
			ExecutedModelID: cand,
		}, err
	}
	resolveCancelModel := func(cand string) string {
		if chosenFailure != nil && chosenFailure.modelID != "" {
			return chosenFailure.modelID
		}
		return cand
	}

	for i, cand := range uniqueCandidates {
		if i > 0 && !waitAuthPacing(ctx, wakeCandidateRetryDelayFn) {
			return cancelled(resolveCancelModel(cand), false, ctx.Err())
		}
		if err := ctx.Err(); err != nil {
			return cancelled(resolveCancelModel(cand), false, err)
		}
		if obs, ok := ctx.Value(wakeCandidateObserverKey{}).(func(string)); ok && obs != nil {
			obs(cand)
		}

		req, err := p.request(ctx, cand)
		if err != nil {
			if errors.Is(err, network.ErrCloudCodeUserAgentUnavailable) || errors.Is(err, network.ErrMissingCloudCodeProjectID) {
				return cancelled(cand, false, err)
			}
			recordWakeFailure(&chosenFailure, cand, err.Error(), false)
			continue
		}

		resp, err := client.Do(req)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return cancelled(cand, false, ctxErr)
			}
			recordWakeFailure(&chosenFailure, cand, err.Error(), false)
			continue
		}

		// 完整读取短流响应直至 EOF，避免收到首帧即 Close() 发送 RST_STREAM 触发风控统计。
		respBody, readErr := readWakeStreamContext(ctx, resp.Body)
		resp.Body.Close()
		rateLimited := resp.StatusCode == http.StatusTooManyRequests
		if readErr != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return cancelled(cand, rateLimited, ctxErr)
			}
			recordWakeFailure(&chosenFailure, cand, fmt.Sprintf("HTTP %d: 读取唤醒响应失败: %v", resp.StatusCode, readErr), rateLimited)
			continue
		}

		if resp.StatusCode == http.StatusOK {
			text := extractStreamResponseText(string(respBody))
			if text == "" {
				text = "已成功响应并激活会话"
			}
			return &AccountWakeResult{
				AccountID:       account.ID,
				Email:           account.Profile.Email,
				ModelID:         uniqueCandidates[0],
				Success:         true,
				LatencyMs:       time.Since(startTime).Milliseconds(),
				ResponseText:    text,
				ExecutedModelID: cand,
			}, nil
		}

		if rateLimited {
			recordWakeFailure(&chosenFailure, cand, fmt.Sprintf("429 Too Many Requests (模型 %s 限流)", cand), true)
		} else {
			bodyStr := strings.TrimSpace(string(respBody))
			recordWakeFailure(&chosenFailure, cand, fmt.Sprintf("HTTP %d: %s", resp.StatusCode, bodyStr), false)
			if (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusBadRequest) && model.IsAccountSuspendedMessage(bodyStr) {
				break
			}
		}
	}

	return buildFailedWakeResult(account, uniqueCandidates[0], startTime, uniqueCandidates[len(uniqueCandidates)-1], chosenFailure), nil
}

// readWakeStream 按 SSE 事件边界增量读取响应（默认 Background Context）。
func readWakeStream(body io.Reader) ([]byte, error) {
	return readWakeStreamContext(context.Background(), body)
}

// readWakeStreamContext 完整读取 SSE 唤醒短响应流直至 io.EOF；上限 2MB，超限准确停在 limit+1 并返回明确错误。
func readWakeStreamContext(ctx context.Context, body io.Reader) ([]byte, error) {
	const maxWakeResponseBytes = 2 * 1024 * 1024

	var buf bytes.Buffer
	limited := io.LimitReader(body, maxWakeResponseBytes+1)
	chunk := make([]byte, 4096)
	for {
		if err := ctx.Err(); err != nil {
			return buf.Bytes(), err
		}
		n, err := limited.Read(chunk)
		if n > 0 {
			buf.Write(chunk[:n])
			if buf.Len() > maxWakeResponseBytes {
				return buf.Bytes()[:maxWakeResponseBytes], fmt.Errorf("唤醒响应超过 %d 字节限制", maxWakeResponseBytes)
			}
		}
		if err != nil {
			if err == io.EOF {
				return buf.Bytes(), nil
			}
			return buf.Bytes(), err
		}
	}
}

func extractStreamResponseText(body string) string {
	var textBuf strings.Builder
	var thoughtBuf strings.Builder
	lines := strings.Split(body, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		rawData, ok := strings.CutPrefix(trimmed, "data:")
		if !ok {
			continue
		}
		data := strings.TrimSpace(rawData)
		if data == "" || data == "[DONE]" {
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(data), &obj); err != nil {
			continue
		}
		target := obj
		if nested, ok := obj["response"].(map[string]any); ok {
			target = nested
		}
		candidates, ok := target["candidates"].([]any)
		if !ok || len(candidates) == 0 {
			continue
		}
		c0, ok := candidates[0].(map[string]any)
		if !ok {
			continue
		}
		content, ok := c0["content"].(map[string]any)
		if !ok {
			continue
		}
		parts, ok := content["parts"].([]any)
		if !ok {
			continue
		}
		for _, p := range parts {
			pm, ok := p.(map[string]any)
			if !ok {
				continue
			}
			isThought, _ := pm["thought"].(bool)
			if t, ok := pm["text"].(string); ok && t != "" {
				if isThought {
					thoughtBuf.WriteString(t)
				} else {
					textBuf.WriteString(t)
				}
			}
			if th, ok := pm["thought"].(string); ok && th != "" {
				thoughtBuf.WriteString(th)
			}
		}
	}
	if res := strings.TrimSpace(textBuf.String()); res != "" {
		return res
	}
	return strings.TrimSpace(thoughtBuf.String())
}
