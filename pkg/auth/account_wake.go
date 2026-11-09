package auth

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

const (
	defaultCloudCodeBaseURL = "https://daily-cloudcode-pa.googleapis.com"
	defaultEnterpriseProjID = "cloudaicompanion-enterprise"
	wakeClientHeader        = "antigravity-cockpit"
)

var (
	cachedProjectIDs   sync.Map
	projectResolveMu   sync.Mutex
	projectResolveWait = make(map[string]chan struct{})
)

type wakeCandidateObserverKey struct{}

// WithWakeCandidateObserver 注入候选模型尝试回调，用于在开始请求或回退候选时实时通知当前执行的模型 ID。
func WithWakeCandidateObserver(ctx context.Context, fn func(modelID string)) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, wakeCandidateObserverKey{}, fn)
}

// AccountWakeResult 账号唤醒探测结果 (1:1 对齐 CMP AccountWakeCallResult)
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
func wakeCloudCodeBaseURL(clientRegistry ...*network.Registry) string {
	if custom := strings.TrimRight(strings.TrimSpace(os.Getenv("ANTIGRAVITY_CLOUD_CODE_URL")), "/"); custom != "" {
		if len(clientRegistry) > 0 && clientRegistry[0] != nil && clientRegistry[0].IsSelfGatewayURL(custom) {
			return defaultCloudCodeBaseURL
		}
		return custom
	}
	return defaultCloudCodeBaseURL
}

// ResolveCloudCodeProjectID 解析该账号关联的 CloudCode 项目标识
func ResolveCloudCodeProjectID(email, token string) string {
	return ResolveCloudCodeProjectIDWithClient(context.Background(), email, token, nil)
}

// ResolveCloudCodeProjectIDWithClient 使用指定 HTTP 客户端与 Context 解析 CloudCode 项目标识
func ResolveCloudCodeProjectIDWithClient(ctx context.Context, email, token string, client *http.Client) string {
	return resolveCloudCodeProjectIDAtBaseURL(ctx, wakeCloudCodeBaseURL(), email, token, client)
}

func resolveCloudCodeProjectIDAtBaseURL(ctx context.Context, baseURL, email, token string, client *http.Client) string {
	if baseURL == "" {
		baseURL = defaultCloudCodeBaseURL
	}
	cacheKey := baseURL + "|" + email
	if val, ok := cachedProjectIDs.Load(cacheKey); ok {
		if s, ok := val.(string); ok && s != "" {
			return s
		}
	}

	// 同账号并发唤醒多个模型族时合并 in-flight loadCodeAssist 请求，避免重复等待
	projectResolveMu.Lock()
	if val, ok := cachedProjectIDs.Load(cacheKey); ok {
		if s, ok := val.(string); ok && s != "" {
			projectResolveMu.Unlock()
			return s
		}
	}
	if waitCh, exists := projectResolveWait[cacheKey]; exists {
		projectResolveMu.Unlock()
		select {
		case <-waitCh:
			if val, ok := cachedProjectIDs.Load(cacheKey); ok {
				if s, ok := val.(string); ok && s != "" {
					return s
				}
			}
			return defaultEnterpriseProjID
		case <-ctx.Done():
			return defaultEnterpriseProjID
		}
	}
	waitCh := make(chan struct{})
	projectResolveWait[cacheKey] = waitCh
	projectResolveMu.Unlock()

	defer func() {
		projectResolveMu.Lock()
		delete(projectResolveWait, cacheKey)
		close(waitCh)
		projectResolveMu.Unlock()
	}()

	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	reqBody := []byte(`{"metadata":{"ideType":"ANTIGRAVITY"}}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1internal:loadCodeAssist", bytes.NewReader(reqBody))
	if err != nil {
		return defaultEnterpriseProjID
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", network.DefaultCloudCodeHostUserAgent())
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return defaultEnterpriseProjID
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		var root struct {
			Project json.RawMessage `json:"cloudaicompanionProject"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&root); err == nil && len(root.Project) > 0 {
			var project string
			if json.Unmarshal(root.Project, &project) != nil {
				var obj struct {
					ID string `json:"id"`
				}
				if json.Unmarshal(root.Project, &obj) == nil {
					project = obj.ID
				}
			}
			project = strings.TrimSpace(project)
			if project != "" {
				cachedProjectIDs.Store(cacheKey, project)
				return project
			}
		}
	}

	return defaultEnterpriseProjID
}

// WakeAccount 执行真实的 Google 上游 /v1internal:streamGenerateContent 探测与会话唤醒（单模型入参兼容包装）
func WakeAccount(account *model.AccountInfo, token string, targetModel string, prompt string, clientRegistry ...*network.Registry) (*AccountWakeResult, error) {
	return WakeAccountContext(context.Background(), account, token, targetModel, prompt, clientRegistry...)
}

// WakeAccountContext 带上下文的单模型唤醒探测包装
func WakeAccountContext(ctx context.Context, account *model.AccountInfo, token string, targetModel string, prompt string, clientRegistry ...*network.Registry) (*AccountWakeResult, error) {
	var candidates []string
	if trimmed := strings.TrimSpace(targetModel); trimmed != "" {
		candidates = append(candidates, trimmed)
	}
	return WakeAccountWithCandidatesContext(ctx, account, token, candidates, prompt, clientRegistry...)
}

// WakeAccountWithCandidates 使用账号动态可用的候选模型链执行唤醒探测。
// 不包含任何硬编码的模型链，完全由传入的账号实际可用模型依次尝试。
func WakeAccountWithCandidates(account *model.AccountInfo, token string, candidates []string, prompt string, clientRegistry ...*network.Registry) (*AccountWakeResult, error) {
	return WakeAccountWithCandidatesContext(context.Background(), account, token, candidates, prompt, clientRegistry...)
}

// WakeAccountWithCandidatesContext 带上下文控制的候选模型链探测执行函数。
func WakeAccountWithCandidatesContext(ctx context.Context, account *model.AccountInfo, token string, candidates []string, prompt string, clientRegistry ...*network.Registry) (*AccountWakeResult, error) {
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

	client := &http.Client{Timeout: 18 * time.Second}
	if len(clientRegistry) > 0 && clientRegistry[0] != nil && account != nil {
		client = clientRegistry[0].GetAPIClient(account)
	}

	// 1. 解析/读取项目 ID（复用账号专属客户端，直连目标上游，绝不经过本地调度网关）
	baseURL := wakeCloudCodeBaseURL(clientRegistry...)
	projectID := resolveCloudCodeProjectIDAtBaseURL(ctx, baseURL, account.Profile.Email, token, client)

	type wakeAttemptFailure struct {
		modelID     string
		errMsg      string
		isRateLimit bool
	}
	var chosenFailure *wakeAttemptFailure
	recordFailure := func(modelID, errMsg string, rateLimited bool) {
		// 若前序候选已命中 429 限流而回退候选非 429（如无权限 403 / 404），
		// 保留 429 尝试的模型、报错和限流标记，确保 ExecutedModelID、ErrorMessage 与 IsRateLimited 始终同源。
		if chosenFailure != nil && chosenFailure.isRateLimit && !rateLimited {
			return
		}
		chosenFailure = &wakeAttemptFailure{
			modelID:     modelID,
			errMsg:      errMsg,
			isRateLimit: rateLimited,
		}
	}

	startTime := time.Now()

	for _, cand := range uniqueCandidates {
		if err := ctx.Err(); err != nil {
			execModel := cand
			if chosenFailure != nil && chosenFailure.modelID != "" {
				execModel = chosenFailure.modelID
			}
			return &AccountWakeResult{
				AccountID:       account.ID,
				Email:           account.Profile.Email,
				ModelID:         uniqueCandidates[0],
				LatencyMs:       time.Since(startTime).Milliseconds(),
				ErrorMessage:    err.Error(),
				ExecutedModelID: execModel,
			}, err
		}
		if obs, ok := ctx.Value(wakeCandidateObserverKey{}).(func(string)); ok && obs != nil {
			obs(cand)
		}

		payload := map[string]any{
			"project": projectID,
			"model":   cand,
			"request": map[string]any{
				"model": cand,
				"contents": []any{
					map[string]any{
						"role": "user",
						"parts": []any{
							map[string]any{"text": effectivePrompt},
						},
					},
				},
				"generationConfig": map[string]any{
					"candidateCount":  1,
					"maxOutputTokens": 32,
				},
			},
		}

		bodyBytes, _ := json.Marshal(payload)
		req, err := http.NewRequestWithContext(
			ctx,
			http.MethodPost,
			baseURL+"/v1internal:streamGenerateContent",
			bytes.NewReader(bodyBytes),
		)
		if err != nil {
			recordFailure(cand, err.Error(), false)
			continue
		}

		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("User-Agent", network.DefaultCloudCodeHostUserAgent())
		req.Header.Set("X-Goog-Api-Client", wakeClientHeader)
		req.Header.Set("Accept", "text/event-stream")
		req.Header.Set("Content-Type", "application/json")

		resp, err := client.Do(req)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return &AccountWakeResult{
					AccountID:       account.ID,
					Email:           account.Profile.Email,
					ModelID:         uniqueCandidates[0],
					LatencyMs:       time.Since(startTime).Milliseconds(),
					ErrorMessage:    ctxErr.Error(),
					ExecutedModelID: cand,
				}, ctxErr
			}
			recordFailure(cand, err.Error(), false)
			continue
		}

		// 只读到能判定结果为止：拿到首个有效内容或 [DONE] 即结束，
		// 避免长输出场景被客户端超时截断，也避免无谓等待整段生成。
		respBody, readErr := readWakeStreamContext(ctx, resp.Body)
		resp.Body.Close()
		rateLimited := resp.StatusCode == http.StatusTooManyRequests
		if readErr != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return &AccountWakeResult{
					AccountID:       account.ID,
					Email:           account.Profile.Email,
					ModelID:         uniqueCandidates[0],
					LatencyMs:       time.Since(startTime).Milliseconds(),
					ErrorMessage:    ctxErr.Error(),
					IsRateLimited:   rateLimited,
					ExecutedModelID: cand,
				}, ctxErr
			}
			recordFailure(cand, fmt.Sprintf("HTTP %d: 读取唤醒响应失败: %v", resp.StatusCode, readErr), rateLimited)
			continue
		}

		latency := time.Since(startTime).Milliseconds()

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
				LatencyMs:       latency,
				ResponseText:    text,
				ExecutedModelID: cand,
			}, nil
		}

		if rateLimited {
			recordFailure(cand, fmt.Sprintf("429 Too Many Requests (模型 %s 限流)", cand), true)
		} else {
			recordFailure(cand, fmt.Sprintf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody))), false)
		}
	}

	execModel := uniqueCandidates[len(uniqueCandidates)-1]
	var lastErr string
	isRateLimit := false
	if chosenFailure != nil {
		execModel = chosenFailure.modelID
		lastErr = chosenFailure.errMsg
		isRateLimit = chosenFailure.isRateLimit
	}

	return &AccountWakeResult{
		AccountID:       account.ID,
		Email:           account.Profile.Email,
		ModelID:         uniqueCandidates[0],
		Success:         false,
		LatencyMs:       time.Since(startTime).Milliseconds(),
		ErrorMessage:    lastErr,
		IsRateLimited:   isRateLimit,
		ExecutedModelID: execModel,
	}, nil
}

// readWakeStream 按 SSE 事件边界增量读取响应（默认 Background Context）。
func readWakeStream(body io.Reader) ([]byte, error) {
	return readWakeStreamContext(context.Background(), body)
}

// readWakeStreamContext 按 SSE 事件边界增量读取响应，拿到首个可判定结果后提前返回。
// 上限 2MB 防止异常上游无限输出；超限或读错时返回已读部分。
func readWakeStreamContext(ctx context.Context, body io.Reader) ([]byte, error) {
	const maxWakeResponseBytes = 2 * 1024 * 1024

	var buf bytes.Buffer
	reader := bufio.NewReaderSize(io.LimitReader(body, maxWakeResponseBytes+1), 4096)

	for {
		if err := ctx.Err(); err != nil {
			return buf.Bytes(), err
		}
		// 逐行读取，凑满一个 SSE 事件（空行）后再判定
		line, err := reader.ReadString('\n')
		buf.WriteString(line)
		if buf.Len() > maxWakeResponseBytes {
			return buf.Bytes()[:maxWakeResponseBytes], fmt.Errorf("唤醒响应超过 %d 字节限制", maxWakeResponseBytes)
		}
		if err != nil && err != io.EOF {
			return buf.Bytes(), err
		}
		if line != "" {
			// 事件结束标记：当前行为空行
			if strings.TrimSpace(line) == "" {
				current := buf.String()
				if strings.Contains(current, "[DONE]") || extractStreamResponseText(current) != "" {
					return buf.Bytes(), nil
				}
			}
		}
		if err == io.EOF {
			return buf.Bytes(), nil
		}
	}
}

func extractStreamResponseText(body string) string {
	var textBuf strings.Builder
	var thoughtBuf strings.Builder
	lines := strings.Split(body, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(trimmed, "data:"))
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
