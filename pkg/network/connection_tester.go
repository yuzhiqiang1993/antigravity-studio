package network

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ConnectionTester 负责对各模型与服务商发起真实网络探测。
// 1:1 对齐 Kotlin 原版 `proxy/src/main/kotlin/com/yuzhiqiang/antigravity/proxy/network/ConnectionTester.kt`。

// TestProviderModel 真实探测自定义 Provider 模型连通性与延迟。
// joinProviderPath 拼接版本化端点，避免 Base URL 已含版本段（如 /v1、/v1/publishers/google、/v4）时出现双前缀。
func joinProviderPath(baseURL, versionedPath, plainPath string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if HasAPIVersionSegment(base) {
		return base + plainPath
	}
	return base + versionedPath
}

// WithTimeoutClient 复制 base 并设置超时，保留其 Transport（出站代理与连接池）；base 为空时回落默认 Transport。
func WithTimeoutClient(base *http.Client, timeout time.Duration) *http.Client {
	if base == nil {
		return &http.Client{Timeout: timeout}
	}
	copied := *base
	copied.Timeout = timeout
	return &copied
}

// ResolveModelsEndpoint 计算模型列表端点。
func ResolveModelsEndpoint(provider model.Provider) string {
	if provider.ModelsEndpoint != nil {
		if endpoint := strings.TrimSpace(*provider.ModelsEndpoint); endpoint != "" {
			return endpoint
		}
	}
	base := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	if base == "" {
		return ""
	}
	if strings.HasSuffix(base, "/models") {
		return base
	}
	return base + "/models"
}

// HasAPIVersionSegment 判断地址路径中是否已有 API 版本段（v1 / v1beta / v1beta1 / v4 等）。
func HasAPIVersionSegment(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	for _, segment := range strings.Split(parsed.Path, "/") {
		if IsAPIVersionSegment(segment) {
			return true
		}
	}
	return false
}

// IsAPIVersionSegment 判断单个路径段是否为 API 版本号（如 v1 / v1beta / v4）。
func IsAPIVersionSegment(segment string) bool {
	rest, ok := strings.CutPrefix(segment, "v")
	if !ok || rest == "" || rest[0] < '0' || rest[0] > '9' {
		return false
	}
	rest = strings.TrimLeft(rest, "0123456789")
	for _, tag := range []string{"alpha", "beta"} {
		if after, found := strings.CutPrefix(rest, tag); found {
			rest = strings.TrimLeft(after, "0123456789")
			break
		}
	}
	return rest == ""
}

func TestProviderModel(ctx context.Context, provider model.Provider, modelID string) *model.ModelTestResult {
	return TestProviderModelWithClient(ctx, provider, modelID, nil)
}

// TestProviderModelWithClient 使用指定 HTTP 客户端（如全局出站代理客户端）探测自定义 Provider 模型连通性。
func TestProviderModelWithClient(ctx context.Context, provider model.Provider, modelID string, baseClient *http.Client) *model.ModelTestResult {
	start := time.Now()

	timeoutMs := provider.RequestTimeoutMs
	if timeoutMs < 3000 {
		timeoutMs = 10000
	}
	if timeoutMs > 30000 {
		timeoutMs = 30000
	}
	timeout := time.Duration(timeoutMs) * time.Millisecond

	var client *http.Client
	if baseClient != nil {
		client = WithTimeoutClient(baseClient, timeout)
	} else {
		var closeIdle func()
		client, closeIdle = newAutoProxyClient(timeout)
		defer closeIdle()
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
					{"role": "user", "parts": []map[string]string{{"text": "Reply with OK."}}},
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
		reqURL = ResolveModelsEndpoint(provider)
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

	// 服务账号 JSON 鉴权：换取 access token，并补全 Vertex 项目级地址
	reqURL, googleToken, err := ResolveGoogleServiceAccountAuth(ctx, client, provider, reqURL)
	if err != nil {
		return &model.ModelTestResult{
			BindingID: modelID,
			Status:    "error",
			LatencyMs: time.Since(start).Milliseconds(),
			Error:     err.Error(),
		}
	}
	if modelID == "" {
		reqURL = VertexPublisherModelsEndpoint(reqURL)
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
	ApplyGoogleBearer(httpReq.Header, provider, googleToken)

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
	if account == nil || strings.TrimSpace(account.Tokens.AccessToken) == "" {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			LatencyMs:  0,
			StatusCode: 401,
			Error:      "无有效账号或 Access Token",
		}
	}

	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("ANTIGRAVITY_CLOUD_CODE_URL")), "/")
	if baseURL == "" {
		baseURL = defaultOutboundProbeBaseURL
	}
	userAgent := DefaultCloudCodeHostUserAgent()

	if client == nil {
		var closeIdle func()
		client, closeIdle = newAutoProxyClient(10 * time.Second)
		defer closeIdle()
	}

	loadURL := baseURL + "/v1internal:loadCodeAssist"
	loadPayload := `{"metadata":{"ideType":"ANTIGRAVITY"}}`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, loadURL, strings.NewReader(loadPayload))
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
	req.Header.Set("User-Agent", userAgent)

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
	loadBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errSnippet := strings.TrimSpace(string(loadBody))
		if len(errSnippet) > 1024 {
			errSnippet = errSnippet[:1024]
		}
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			LatencyMs:  latency,
			StatusCode: resp.StatusCode,
			Error:      fmt.Sprintf("官方接口返回 HTTP %d: %s", resp.StatusCode, errSnippet),
		}
	}

	targetModel := model.NormalizeModelID(modelID)
	if targetModel == "" {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "success",
			LatencyMs:  latency,
			StatusCode: resp.StatusCode,
			Message:    "官方服务连通正常",
		}
	}

	projectID := parseCloudCodeProjectID(loadBody)
	if projectID == "" {
		projectID = "cloudaicompanion-enterprise"
	}

	probePayload, _ := json.Marshal(map[string]any{
		"project": projectID,
		"model":   targetModel,
		"request": map[string]any{
			"model": targetModel,
			"contents": []map[string]any{
				{
					"role": "user",
					"parts": []map[string]any{
						{"text": "ping"},
					},
				},
			},
			"generationConfig": map[string]any{
				"candidateCount":  1,
				"maxOutputTokens": 1,
			},
		},
	})

	probeReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1internal:streamGenerateContent", bytes.NewReader(probePayload))
	if err != nil {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			LatencyMs:  time.Since(start).Milliseconds(),
			StatusCode: 0,
			Error:      err.Error(),
		}
	}
	probeReq.Header.Set("Authorization", "Bearer "+account.Tokens.AccessToken)
	probeReq.Header.Set("Content-Type", "application/json")
	probeReq.Header.Set("Accept", "text/event-stream")
	probeReq.Header.Set("User-Agent", userAgent)
	probeReq.Header.Set("X-Goog-Api-Client", "antigravity-cockpit")

	probeResp, err := client.Do(probeReq)
	latency = time.Since(start).Milliseconds()
	if err != nil {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			LatencyMs:  latency,
			StatusCode: 0,
			Error:      fmt.Sprintf("官方模型 %s 探测失败: %s", targetModel, err.Error()),
		}
	}
	defer probeResp.Body.Close()

	if probeResp.StatusCode >= 200 && probeResp.StatusCode < 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(probeResp.Body, 4096))
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "success",
			LatencyMs:  time.Since(start).Milliseconds(),
			StatusCode: probeResp.StatusCode,
			Message:    fmt.Sprintf("官方模型 %s 连通正常", targetModel),
		}
	}

	rawErr, _ := io.ReadAll(io.LimitReader(probeResp.Body, 1024))
	return &model.ModelTestResult{
		BindingID:  modelID,
		Status:     "error",
		LatencyMs:  latency,
		StatusCode: probeResp.StatusCode,
		Error:      fmt.Sprintf("官方模型 %s 返回 HTTP %d: %s", targetModel, probeResp.StatusCode, strings.TrimSpace(string(rawErr))),
	}
}

func parseCloudCodeProjectID(body []byte) string {
	var root struct {
		Project json.RawMessage `json:"cloudaicompanionProject"`
	}
	if err := json.Unmarshal(body, &root); err != nil || len(root.Project) == 0 {
		return ""
	}
	var project string
	if json.Unmarshal(root.Project, &project) == nil && strings.TrimSpace(project) != "" {
		return strings.TrimSpace(project)
	}
	var obj struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(root.Project, &obj) == nil {
		return strings.TrimSpace(obj.ID)
	}
	return ""
}

func newAutoProxyClient(timeout time.Duration) (*http.Client, func()) {
	tr := &http.Transport{
		Proxy: func(req *http.Request) (*url.URL, error) {
			return resolveGlobalProxyURL(req, model.OutboundProxyConfig{Mode: model.OutboundProxyModeAuto}, 0), nil
		},
		ResponseHeaderTimeout: timeout,
		TLSHandshakeTimeout:   10 * time.Second,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: tr,
	}, tr.CloseIdleConnections
}
