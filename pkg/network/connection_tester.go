package network

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ConnectionTester 负责对各模型与服务商发起真实网络探测。
// 1:1 对齐 Kotlin 原版 `proxy/src/main/kotlin/com/yuzhiqiang/antigravity/proxy/network/ConnectionTester.kt`。

// TestProviderModel 真实探测自定义 Provider 模型连通性与延迟。
// joinProviderPath 拼接版本化端点，避免 Base URL 已含 /v1 时出现 /v1/v1 双前缀。
//
// 例：base=https://api.openai.com/v1 → .../v1/chat/completions
//
//	base=https://gateway.example.com  → .../v1/chat/completions
func joinProviderPath(baseURL, versionedPath, plainPath string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	for _, suffix := range []string{"/v1", "/v1beta", "/v1alpha", "/v1alpha1"} {
		if strings.HasSuffix(base, suffix) {
			return base + plainPath
		}
	}
	return base + versionedPath
}

func TestProviderModel(ctx context.Context, provider model.Provider, modelID string) *model.ModelTestResult {
	start := time.Now()

	timeoutMs := provider.RequestTimeoutMs
	if timeoutMs < 3000 {
		timeoutMs = 10000
	}
	if timeoutMs > 30000 {
		timeoutMs = 30000
	}
	timeout := time.Duration(timeoutMs) * time.Millisecond

	client := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			ResponseHeaderTimeout: timeout,
			TLSHandshakeTimeout:   10 * time.Second,
		},
	}

	baseURL := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	if baseURL == "" {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			LatencyMs:  0,
			StatusCode: 0,
			Error:      "服务商未配置有效 Base URL",
		}
	}

	var reqURL string
	var reqMethod string
	var reqBody []byte
	var headers = make(map[string]string)

	headers["Content-Type"] = "application/json"
	headers["Accept"] = "application/json"

	if modelID != "" {
		reqMethod = http.MethodPost
		switch provider.Protocol {
		case model.ProtocolAnthropicMessages:
			if provider.GenerateEndpoint != nil && strings.TrimSpace(*provider.GenerateEndpoint) != "" {
				reqURL = strings.ReplaceAll(*provider.GenerateEndpoint, "{model}", modelID)
			} else {
				reqURL = joinProviderPath(baseURL, "/v1/messages", "/messages")
			}
			headers["anthropic-version"] = "2023-06-01"
			if provider.APIKey != nil && *provider.APIKey != "" {
				headers["x-api-key"] = *provider.APIKey
			}
			payload := map[string]any{
				"model":      modelID,
				"messages":   []map[string]string{{"role": "user", "content": "Reply with OK."}},
				"max_tokens": 8,
			}
			reqBody, _ = json.Marshal(payload)

		case model.ProtocolGeminiGenerateContent:
			if provider.GenerateEndpoint != nil && strings.TrimSpace(*provider.GenerateEndpoint) != "" {
				ep := strings.ReplaceAll(*provider.GenerateEndpoint, "{model}", modelID)
				ep = strings.ReplaceAll(ep, ":streamGenerateContent", ":generateContent")
				reqURL = ep
			} else {
				reqURL = joinProviderPath(baseURL, "/v1beta/models/"+modelID+":generateContent", "/models/"+modelID+":generateContent")
			}
			if provider.APIKey != nil && *provider.APIKey != "" {
				headers["x-goog-api-key"] = *provider.APIKey
			}
			payload := map[string]any{
				"contents": []map[string]any{
					{"parts": []map[string]string{{"text": "Reply with OK."}}},
				},
				"generationConfig": map[string]any{
					"maxOutputTokens": 8,
				},
			}
			reqBody, _ = json.Marshal(payload)

		case model.ProtocolOpenAIResponses:
			if provider.GenerateEndpoint != nil && strings.TrimSpace(*provider.GenerateEndpoint) != "" {
				reqURL = strings.ReplaceAll(*provider.GenerateEndpoint, "{model}", modelID)
			} else {
				reqURL = joinProviderPath(baseURL, "/v1/responses", "/responses")
			}
			if provider.APIKey != nil && *provider.APIKey != "" {
				headers["Authorization"] = "Bearer " + *provider.APIKey
			}
			payload := map[string]any{
				"model":             modelID,
				"input":             []map[string]string{{"role": "user", "content": "Reply with OK."}},
				"stream":            false,
				"max_output_tokens": 8,
			}
			reqBody, _ = json.Marshal(payload)

		default: // model.ProtocolOpenAIChatCompletions
			if provider.GenerateEndpoint != nil && strings.TrimSpace(*provider.GenerateEndpoint) != "" {
				reqURL = strings.ReplaceAll(*provider.GenerateEndpoint, "{model}", modelID)
			} else {
				reqURL = joinProviderPath(baseURL, "/v1/chat/completions", "/chat/completions")
			}
			if provider.APIKey != nil && *provider.APIKey != "" {
				headers["Authorization"] = "Bearer " + *provider.APIKey
			}
			payload := map[string]any{
				"model":      modelID,
				"messages":   []map[string]string{{"role": "user", "content": "Reply with OK."}},
				"max_tokens": 8,
				"stream":     false,
			}
			reqBody, _ = json.Marshal(payload)
		}
	} else {
		// 仅探测服务商可达性
		reqMethod = http.MethodGet
		if provider.ModelsEndpoint != nil && strings.TrimSpace(*provider.ModelsEndpoint) != "" {
			reqURL = *provider.ModelsEndpoint
		} else {
			reqURL = baseURL + "/models"
		}
		if provider.APIKey != nil && *provider.APIKey != "" {
			if provider.Protocol == model.ProtocolAnthropicMessages {
				headers["x-api-key"] = *provider.APIKey
				headers["anthropic-version"] = "2023-06-01"
			} else if provider.Protocol == model.ProtocolGeminiGenerateContent {
				headers["x-goog-api-key"] = *provider.APIKey
			} else {
				headers["Authorization"] = "Bearer " + *provider.APIKey
			}
		}
	}

	// 注入 Provider 自定义 Headers
	for k, v := range provider.Headers {
		headers[k] = v
	}
	for k, v := range provider.HeaderOverrides {
		headers[k] = v
	}

	httpReq, err := http.NewRequestWithContext(ctx, reqMethod, reqURL, bytes.NewReader(reqBody))
	if err != nil {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			LatencyMs:  0,
			StatusCode: 0,
			Error:      "构造探测请求失败: " + err.Error(),
		}
	}
	for k, v := range headers {
		httpReq.Header.Set(k, v)
	}

	resp, err := client.Do(httpReq)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			LatencyMs:  latency,
			StatusCode: 0,
			Error:      "网络探测异常: " + err.Error(),
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "success",
			LatencyMs:  latency,
			StatusCode: resp.StatusCode,
			Message:    fmt.Sprintf("HTTP %d OK", resp.StatusCode),
		}
	}

	rawErr, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	errText := strings.TrimSpace(string(rawErr))
	if errText == "" {
		errText = http.StatusText(resp.StatusCode)
	}
	return &model.ModelTestResult{
		BindingID:  modelID,
		Status:     "error",
		LatencyMs:  latency,
		StatusCode: resp.StatusCode,
		Error:      fmt.Sprintf("HTTP %d: %s", resp.StatusCode, errText),
	}
}

// TestOfficialModel 真实探测官方模型连通性与延迟。
func TestOfficialModel(ctx context.Context, account *model.AccountInfo, modelID string, client *http.Client) *model.ModelTestResult {
	start := time.Now()
	if account == nil || account.Tokens.AccessToken == "" {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			LatencyMs:  0,
			StatusCode: 401,
			Error:      "无有效账号或 Access Token",
		}
	}

	url := "https://daily-cloudcode-pa.googleapis.com/v1internal:loadCodeAssist"
	payload := `{"metadata":{"ideType":"ANTIGRAVITY"}}`

	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(payload))
	if err != nil {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			LatencyMs:  0,
			StatusCode: 0,
			Error:      err.Error(),
		}
	}
	req.Header.Set("Authorization", "Bearer "+account.Tokens.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "antigravity/2.24.0")

	resp, err := client.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			LatencyMs:  latency,
			StatusCode: 0,
			Error:      "官方网络探测失败: " + err.Error(),
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "success",
			LatencyMs:  latency,
			StatusCode: resp.StatusCode,
			Message:    "官方服务连通正常",
		}
	}

	rawErr, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	return &model.ModelTestResult{
		BindingID:  modelID,
		Status:     "error",
		LatencyMs:  latency,
		StatusCode: resp.StatusCode,
		Error:      fmt.Sprintf("官方接口返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(rawErr))),
	}
}
