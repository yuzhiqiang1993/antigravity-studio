package auth

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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
	wakeUserAgent           = "antigravity/2.24.0"
)

var (
	cachedProjectIDs   sync.Map
	defaultGeminiChain = []string{"gemini-2.5-flash", "gemini-2.5-pro", "gemini-1.5-flash"}
	defaultClaudeChain = []string{"claude-3-5-sonnet", "claude-3-7-sonnet", "claude-3-5-haiku"}
)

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

// ResolveCloudCodeProjectID 解析该账号关联的 CloudCode 项目标识
func ResolveCloudCodeProjectID(email, token string) string {
	if val, ok := cachedProjectIDs.Load(email); ok {
		if s, ok := val.(string); ok && s != "" {
			return s
		}
	}

	client := &http.Client{Timeout: 5 * time.Second}
	reqBody := []byte(`{"metadata":{"ideType":"ANTIGRAVITY"}}`)
	req, err := http.NewRequest(http.MethodPost, defaultCloudCodeBaseURL+"/v1internal:loadCodeAssist", bytes.NewReader(reqBody))
	if err != nil {
		return defaultEnterpriseProjID
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", wakeUserAgent)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return defaultEnterpriseProjID
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		var root struct {
			Project string `json:"cloudaicompanionProject"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&root); err == nil && root.Project != "" {
			cachedProjectIDs.Store(email, root.Project)
			return root.Project
		}
	}

	return defaultEnterpriseProjID
}

// WakeAccount 执行真实的 Google 上游 /v1internal:streamGenerateContent 探测与会话唤醒
func WakeAccount(account *model.AccountInfo, token string, targetModel string, prompt string, clientRegistry ...*network.Registry) (*AccountWakeResult, error) {
	if account == nil {
		return nil, fmt.Errorf("account cannot be nil")
	}

	effectivePrompt := strings.TrimSpace(prompt)
	if effectivePrompt == "" {
		effectivePrompt = "hi，你是什么模型"
	}

	effectiveModel := strings.TrimPrefix(strings.TrimSpace(targetModel), "models/")
	if effectiveModel == "" {
		effectiveModel = "gemini-2.5-flash"
	}

	// 1. 解析/读取项目 ID
	projectID := ResolveCloudCodeProjectID(account.Profile.Email, token)

	// 2. 构造候选模型回退链
	isClaude := strings.Contains(strings.ToLower(effectiveModel), "claude")
	var candidates []string
	candidates = append(candidates, effectiveModel)
	if isClaude {
		candidates = append(candidates, defaultClaudeChain...)
	} else {
		candidates = append(candidates, defaultGeminiChain...)
	}

	seen := make(map[string]bool)
	var uniqueCandidates []string
	for _, c := range candidates {
		if !seen[c] {
			seen[c] = true
			uniqueCandidates = append(uniqueCandidates, c)
		}
	}

	client := &http.Client{Timeout: 18 * time.Second}
	if len(clientRegistry) > 0 && clientRegistry[0] != nil && account != nil {
		client = clientRegistry[0].GetAPIClient(account)
	}
	var lastErr string
	isRateLimit := false

	startTime := time.Now()

	for _, cand := range uniqueCandidates {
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
					"candidateCount": 1,
				},
			},
		}

		bodyBytes, _ := json.Marshal(payload)
		req, err := http.NewRequestWithContext(
			context.Background(),
			http.MethodPost,
			defaultCloudCodeBaseURL+"/v1internal:streamGenerateContent",
			bytes.NewReader(bodyBytes),
		)
		if err != nil {
			lastErr = err.Error()
			continue
		}

		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("User-Agent", wakeUserAgent)
		req.Header.Set("X-Goog-Api-Client", wakeClientHeader)
		req.Header.Set("Accept", "text/event-stream")
		req.Header.Set("Content-Type", "application/json")

		resp, err := client.Do(req)
		if err != nil {
			lastErr = err.Error()
			continue
		}

		// 只读到能判定结果为止：拿到首个有效内容或 [DONE] 即结束，
		// 避免长输出场景被客户端超时截断，也避免无谓等待整段生成。
		respBody, _ := readWakeStream(resp.Body)
		resp.Body.Close()

		latency := time.Since(startTime).Milliseconds()

		if resp.StatusCode == http.StatusOK {
			text := extractStreamResponseText(string(respBody))
			if text == "" {
				text = "已成功响应并激活会话"
			}
			return &AccountWakeResult{
				AccountID:       account.ID,
				Email:           account.Profile.Email,
				ModelID:         targetModel,
				Success:         true,
				LatencyMs:       latency,
				ResponseText:    text,
				ExecutedModelID: cand,
			}, nil
		}

		if resp.StatusCode == http.StatusTooManyRequests {
			isRateLimit = true
			lastErr = fmt.Sprintf("429 Too Many Requests (模型 %s 限流)", cand)
		} else {
			lastErr = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(respBody))
		}
	}

	return &AccountWakeResult{
		AccountID:       account.ID,
		Email:           account.Profile.Email,
		ModelID:         targetModel,
		Success:         false,
		LatencyMs:       time.Since(startTime).Milliseconds(),
		ErrorMessage:    lastErr,
		IsRateLimited:   isRateLimit,
		ExecutedModelID: effectiveModel,
	}, nil
}

// readWakeStream 按 SSE 事件边界增量读取响应，拿到首个可判定结果后提前返回。
// 上限 2MB 防止异常上游无限输出；超限或读错时返回已读部分。
func readWakeStream(body io.Reader) ([]byte, error) {
	const maxWakeResponseBytes = 2 * 1024 * 1024

	var buf bytes.Buffer
	reader := bufio.NewReaderSize(body, 4096)

	for {
		// 逐行读取，凑满一个 SSE 事件（空行）后再判定
		line, err := reader.ReadString('\n')
		if line != "" {
			buf.WriteString(line)
			// 事件结束标记：当前行为空行
			if strings.TrimSpace(line) == "" {
				current := buf.String()
				if strings.Contains(current, "[DONE]") || extractStreamResponseText(current) != "" {
					return buf.Bytes(), nil
				}
			}
			if buf.Len() >= maxWakeResponseBytes {
				return buf.Bytes(), nil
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
	var sb strings.Builder
	lines := strings.Split(body, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "data:") {
			data := strings.TrimPrefix(trimmed, "data:")
			var obj map[string]any
			if err := json.Unmarshal([]byte(data), &obj); err == nil {
				if candidates, ok := obj["candidates"].([]any); ok && len(candidates) > 0 {
					if c0, ok := candidates[0].(map[string]any); ok {
						if content, ok := c0["content"].(map[string]any); ok {
							if parts, ok := content["parts"].([]any); ok {
								for _, p := range parts {
									if pm, ok := p.(map[string]any); ok {
										if t, ok := pm["text"].(string); ok {
											sb.WriteString(t)
										}
									}
								}
							}
						}
					}
				}
			}
		}
	}
	return strings.TrimSpace(sb.String())
}
