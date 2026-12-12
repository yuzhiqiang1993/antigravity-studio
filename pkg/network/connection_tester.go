package network

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ConnectionTester 负责对各模型与服务商发起真实网络探测。

// ProviderModelProbeOptions 控制单模型连通性探测的可选变体参数（如 Fast 档位与推理档位）。
type ProviderModelProbeOptions struct {
	Fast             bool
	ReasoningLevel   string
	ReasoningMapping map[string]any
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

// NewProviderModelProbeClient 复用出站策略和重定向限制。返回的清理函数只释放为本次探测创建的连接池。
func NewProviderModelProbeClient(baseClient *http.Client, provider model.Provider) (*http.Client, func()) {
	timeoutMs := provider.RequestTimeoutMs
	if timeoutMs < 3000 {
		timeoutMs = 10000
	}
	timeout := time.Duration(min(timeoutMs, 30000)) * time.Millisecond
	closeIdle := func() {}
	if baseClient == nil {
		baseClient, closeIdle = newAutoProxyClient(timeout)
	}
	return ProviderProbeClient(baseClient, timeout, provider), closeIdle
}

// TestProviderModelWithClient 使用指定 HTTP 客户端（如全局出站代理客户端）探测自定义 Provider 模型连通性。
func TestProviderModelWithClient(ctx context.Context, provider model.Provider, modelID string, baseClient *http.Client) *model.ModelTestResult {
	return TestProviderModelWithOptions(ctx, provider, modelID, baseClient, ProviderModelProbeOptions{})
}

// TestProviderModelWithOptions 探测自定义 Provider 模型连通性，并可选核验 Fast 加速档或指定推理档位。
func TestProviderModelWithOptions(
	ctx context.Context,
	provider model.Provider,
	modelID string,
	baseClient *http.Client,
	opts ProviderModelProbeOptions,
) *model.ModelTestResult {
	start := time.Now()
	client, closeIdle := NewProviderModelProbeClient(baseClient, provider)
	defer closeIdle()

	effectiveProvider := provider
	if effectiveProvider.Protocol == "" {
		effectiveProvider.Protocol = model.ProtocolOpenAIChatCompletions
	}
	cleanModelID := model.StripContextWindowSuffix(strings.TrimSpace(modelID))
	reqMethod, reqURL, reqBody, buildErr := providerProbeRequest(effectiveProvider, cleanModelID, opts)
	if buildErr != nil {
		return &model.ModelTestResult{
			BindingID:            modelID,
			Status:               "error",
			LatencyMs:            0,
			StatusCode:           0,
			Error:                buildErr.Error(),
			RequestedServiceTier: requestedProbeServiceTier(opts),
			ReasoningLevel:       opts.ReasoningLevel,
		}
	}

	// 服务账号 JSON 鉴权：换取 access token，并补全 Vertex 项目级地址
	reqURL, googleToken, err := ResolveGoogleServiceAccountAuth(ctx, client, effectiveProvider, reqURL)
	if err != nil {
		return &model.ModelTestResult{
			BindingID:            modelID,
			Status:               "error",
			LatencyMs:            time.Since(start).Milliseconds(),
			Error:                err.Error(),
			RequestedServiceTier: requestedProbeServiceTier(opts),
			ReasoningLevel:       opts.ReasoningLevel,
		}
	}
	if cleanModelID == "" {
		reqURL = VertexPublisherModelsEndpoint(reqURL)
	}

	httpReq, err := http.NewRequestWithContext(ctx, reqMethod, reqURL, bytes.NewReader(reqBody))
	if err != nil {
		return &model.ModelTestResult{
			BindingID:            modelID,
			Status:               "error",
			LatencyMs:            0,
			StatusCode:           0,
			Error:                "构造探测请求失败: " + err.Error(),
			RequestedServiceTier: requestedProbeServiceTier(opts),
			ReasoningLevel:       opts.ReasoningLevel,
		}
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	ApplyProviderHeaders(httpReq.Header, effectiveProvider)
	if opts.Fast {
		httpReq.Header.Del("OpenAI-Service-Tier")
	}
	ApplyGoogleBearer(httpReq.Header, effectiveProvider, googleToken)
	httpReq.Header.Set("Accept-Encoding", "identity")

	resp, err := client.Do(httpReq)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return newModelProbeError(modelID, opts, latency, 0, "网络探测异常: "+err.Error())
	}
	defer resp.Body.Close()

	return finalizeProviderModelProbeResponse(effectiveProvider.Protocol, modelID, cleanModelID, opts, resp, latency)
}

func newModelProbeError(modelID string, opts ProviderModelProbeOptions, latency int64, status int, errMsg string) *model.ModelTestResult {
	return &model.ModelTestResult{
		BindingID:            modelID,
		Status:               "error",
		LatencyMs:            latency,
		StatusCode:           status,
		Error:                errMsg,
		RequestedServiceTier: requestedProbeServiceTier(opts),
		ReasoningLevel:       opts.ReasoningLevel,
	}
}

func finalizeProviderModelProbeResponse(
	protocol, modelID, cleanModelID string,
	opts ProviderModelProbeOptions,
	resp *http.Response,
	latency int64,
) *model.ModelTestResult {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		result := &model.ModelTestResult{
			BindingID:            modelID,
			Status:               "success",
			LatencyMs:            latency,
			StatusCode:           resp.StatusCode,
			Message:              fmt.Sprintf("HTTP %d OK", resp.StatusCode),
			RequestedServiceTier: requestedProbeServiceTier(opts),
			ReasoningLevel:       opts.ReasoningLevel,
		}
		if cleanModelID == "" {
			return result
		}
		rawBody, readErr := readModelProbeBody(resp)
		if readErr != nil {
			result.Status, result.Message, result.Error = "error", "", readErr.Error()
			return result
		}
		parsed, valErr := validateModelProbeResponse(protocol, resp.Header.Get("Content-Type"), rawBody)
		if valErr != nil {
			result.Status, result.Message, result.Error = "error", "", valErr.Error()
			return result
		}
		result.ResponseServiceTier = parsed.serviceTier
		if opts.Fast {
			tierStatus, tierMsg := classifyFastTierStatus(parsed.serviceTier)
			result.ServiceTierStatus = tierStatus
			result.Message = tierMsg
		}
		return result
	}

	rawErr, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	errText := strings.TrimSpace(string(rawErr))
	if errText == "" {
		errText = http.StatusText(resp.StatusCode)
	}
	return newModelProbeError(modelID, opts, latency, resp.StatusCode, fmt.Sprintf("HTTP %d: %s", resp.StatusCode, errText))
}

func requestedProbeServiceTier(opts ProviderModelProbeOptions) string {
	if opts.Fast {
		return "priority"
	}
	return ""
}

func providerProbeRequest(provider model.Provider, modelID string, opts ProviderModelProbeOptions) (string, string, []byte, error) {
	if modelID == "" {
		reqURL := ResolveModelsEndpoint(provider)
		if reqURL == "" {
			return "", "", nil, fmt.Errorf("服务商未配置有效 Base URL")
		}
		return http.MethodGet, reqURL, nil, nil
	}

	reqURL, err := BuildProviderUpstreamURL(provider, modelID, false)
	if err != nil {
		return "", "", nil, err
	}
	var payload map[string]any
	switch provider.Protocol {
	case model.ProtocolAnthropicMessages:
		payload = map[string]any{
			"model":      modelID,
			"messages":   []map[string]string{{"role": "user", "content": "Reply with OK."}},
			"max_tokens": 16,
		}
	case model.ProtocolGeminiGenerateContent:
		payload = map[string]any{
			"contents": []map[string]any{
				{"role": "user", "parts": []map[string]string{{"text": "Reply with OK."}}},
			},
			"generationConfig": map[string]any{
				"maxOutputTokens": 16,
			},
		}
	case model.ProtocolOpenAIResponses:
		payload = map[string]any{
			"model":             modelID,
			"input":             []map[string]string{{"role": "user", "content": "Reply with OK."}},
			"stream":            false,
			"store":             false,
			"max_output_tokens": 16,
		}
		if opts.Fast {
			payload["service_tier"] = "priority"
		}
		applyProbeReasoningMapping(provider.Protocol, payload, opts.ReasoningMapping)
	default: // model.ProtocolOpenAIChatCompletions
		payload = map[string]any{
			"model":      modelID,
			"messages":   []map[string]string{{"role": "user", "content": "Reply with OK."}},
			"max_tokens": 16,
			"stream":     false,
		}
		if opts.Fast {
			payload["service_tier"] = "priority"
		}
		applyProbeReasoningMapping(provider.Protocol, payload, opts.ReasoningMapping)
	}
	reqBody, err := json.Marshal(payload)
	if err != nil {
		return "", "", nil, fmt.Errorf("构造探测报文失败: %w", err)
	}
	return http.MethodPost, reqURL, reqBody, nil
}

func applyProbeReasoningMapping(protocol string, payload map[string]any, mapping map[string]any) {
	if len(mapping) == 0 {
		return
	}
	kind, _ := mapping["kind"].(string)
	val := mapping["value"]
	if kind != "effort" {
		return
	}
	effort, _ := val.(string)
	effort = strings.TrimSpace(effort)
	if effort == "" {
		return
	}
	switch protocol {
	case model.ProtocolOpenAIResponses:
		payload["reasoning"] = map[string]any{"effort": effort}
	case model.ProtocolOpenAIChatCompletions:
		payload["reasoning_effort"] = effort
	}
}

func TestOfficialModelWithProjectWriter(
	ctx context.Context,
	account *model.AccountInfo,
	modelID string,
	client *http.Client,
	writeProject ProjectIDWriter,
) *model.ModelTestResult {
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

	baseURL := EffectiveCloudCodeBaseURL()
	userAgent, uaErr := ResolveCloudCodeUserAgentStrict()
	if uaErr != nil {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			LatencyMs:  0,
			StatusCode: 0,
			Error:      uaErr.Error(),
		}
	}

	if client == nil {
		reg := NewRegistry()
		client = reg.GetAPIClient(account)
		defer reg.Close()
	}

	targetModel := model.NormalizeModelID(modelID)
	if targetModel != "" {
		if cachedProject := strings.TrimSpace(account.CloudCodeProjectID); cachedProject != "" {
			return probeOfficialGeneration(ctx, client, account, baseURL, userAgent, modelID, targetModel, cachedProject, start)
		}
	}

	loadBody, statusCode, errResult := probeLoadCodeAssist(ctx, client, baseURL, account.Tokens.AccessToken, userAgent, modelID, start)
	if errResult != nil {
		return errResult
	}

	projectID := ParseCloudCodeProjectID(loadBody)
	if projectID != "" && projectID != strings.TrimSpace(account.CloudCodeProjectID) && writeProject != nil {
		_ = writeProject(*account, projectID)
		account.CloudCodeProjectID = projectID
	}

	if targetModel == "" {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "success",
			LatencyMs:  time.Since(start).Milliseconds(),
			StatusCode: statusCode,
			Message:    "官方服务连通正常",
		}
	}

	if projectID == "" {
		projectID = strings.TrimSpace(account.CloudCodeProjectID)
	}
	if projectID == "" {
		onboarded, onboardErr := TryAutoOnboardFromLoadCodeAssist(ctx, client, baseURL, account.Tokens.AccessToken, userAgent, loadBody)
		if onboardErr != nil || onboarded == "" {
			errMsg := ErrMissingCloudCodeProjectID.Error()
			if onboardErr != nil {
				errMsg = onboardErr.Error()
			}
			return &model.ModelTestResult{
				BindingID:  modelID,
				Status:     "error",
				LatencyMs:  time.Since(start).Milliseconds(),
				StatusCode: statusCode,
				Error:      errMsg,
			}
		}
		projectID = onboarded
		if writeProject != nil {
			_ = writeProject(*account, projectID)
		}
		account.CloudCodeProjectID = projectID
	}

	return probeOfficialGeneration(ctx, client, account, baseURL, userAgent, modelID, targetModel, projectID, start)
}

func probeLoadCodeAssist(ctx context.Context, client *http.Client, baseURL, accessToken, userAgent, modelID string, start time.Time) ([]byte, int, *model.ModelTestResult) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1internal:loadCodeAssist", strings.NewReader(`{"metadata":{"ideType":"ANTIGRAVITY"}}`))
	if err != nil {
		return nil, 0, &model.ModelTestResult{BindingID: modelID, Status: "error", Error: err.Error()}
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)

	resp, err := client.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return nil, 0, &model.ModelTestResult{BindingID: modelID, Status: "error", LatencyMs: latency, Error: "官方网络探测失败: " + err.Error()}
	}
	loadBody, readErr := DrainStreamResponse(ctx, resp.Body, maxLoadCodeAssistResponseBytes)
	resp.Body.Close()
	if readErr != nil {
		return nil, resp.StatusCode, &model.ModelTestResult{BindingID: modelID, Status: "error", LatencyMs: time.Since(start).Milliseconds(), StatusCode: resp.StatusCode, Error: "读取官方接口响应失败: " + readErr.Error()}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errSnippet := strings.TrimSpace(string(loadBody))
		if len(errSnippet) > 1024 {
			errSnippet = errSnippet[:1024]
		}
		return nil, resp.StatusCode, &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			LatencyMs:  latency,
			StatusCode: resp.StatusCode,
			Error:      fmt.Sprintf("官方接口返回 HTTP %d: %s", resp.StatusCode, errSnippet),
		}
	}
	return loadBody, resp.StatusCode, nil
}

func probeOfficialGeneration(ctx context.Context, client *http.Client, account *model.AccountInfo, baseURL, userAgent, modelID, targetModel, projectID string, start time.Time) *model.ModelTestResult {
	probePayload, err := BuildOfficialProbePayload(projectID, targetModel, "", userAgent)
	if err != nil {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			LatencyMs:  time.Since(start).Milliseconds(),
			StatusCode: 0,
			Error:      err.Error(),
		}
	}

	probeReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1internal:streamGenerateContent?alt=sse", bytes.NewReader(probePayload))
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

	probeResp, err := client.Do(probeReq)
	latency := time.Since(start).Milliseconds()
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
		data, readErr := DrainStreamResponse(ctx, probeResp.Body, 256<<10)
		if readErr != nil || !CompletedCloudCodeProbe(string(data)) {
			message := "模型已连接，但未收到完整的成功推理结果"
			if readErr != nil {
				message = "读取模型响应失败: " + readErr.Error()
			}
			return &model.ModelTestResult{BindingID: modelID, Status: "error", LatencyMs: time.Since(start).Milliseconds(), StatusCode: probeResp.StatusCode, Error: message}
		}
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
