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

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ProviderModelProbeOptions 控制单模型连通性探测的可选变体参数（如 Fast 档位与推理档位）。
type ProviderModelProbeOptions struct {
	Fast            bool
	ReasoningLevel  string
	ReasoningEffort string
}

// WithTimeoutClient 复制 base 并设置超时，保留其 Transport（出站代理与连接池）；独立探测沿用注册表的自动代理策略。
func WithTimeoutClient(base *http.Client, timeout time.Duration) *http.Client {
	if base == nil {
		base = NewRegistry().GlobalAPIClient()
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

const (
	MinProbeTimeout     = 3 * time.Second
	DefaultProbeTimeout = 10 * time.Second
	MaxProbeTimeout     = 30 * time.Second
)

// ProviderModelProbeClient 在当前出站连接池上应用服务商的超时和重定向约束。
func (r *Registry) ProviderModelProbeClient(provider model.Provider) *http.Client {
	timeoutMs := provider.RequestTimeoutMs
	if timeoutMs < MinProbeTimeout.Milliseconds() {
		timeoutMs = DefaultProbeTimeout.Milliseconds()
	}
	timeout := time.Duration(min(timeoutMs, MaxProbeTimeout.Milliseconds())) * time.Millisecond
	return ProviderProbeClient(r.GlobalAPIClient(), timeout, provider)
}

// TestProviderModelWithClient 通过注入的账号网络注册表探测服务商模型，并可选核验 Fast 加速档或指定推理档位。
func TestProviderModelWithClient(
	ctx context.Context,
	r *Registry,
	provider model.Provider,
	modelID string,
	opts ProviderModelProbeOptions,
) *model.ModelTestResult {
	start := time.Now()
	client := r.ProviderModelProbeClient(provider)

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
	reqURL, googleToken, err := r.ResolveGoogleServiceAccountAuth(ctx, client, effectiveProvider, reqURL)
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
	httpReq.Header.Set(model.HeaderContentType, model.ContentTypeJSON)
	httpReq.Header.Set(model.HeaderAccept, model.ContentTypeJSON)
	ApplyProviderHeaders(httpReq.Header, effectiveProvider)
	if opts.Fast {
		httpReq.Header.Del(model.HeaderOpenAIServiceTier)
	}
	ApplyGoogleBearer(httpReq.Header, effectiveProvider, googleToken)
	httpReq.Header.Set(model.HeaderAcceptEncoding, "identity")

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
		parsed, valErr := validateModelProbeResponse(protocol, resp.Header.Get(model.HeaderContentType), rawBody)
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
		return model.OpenAIFastTier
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
	reqBody, err := marshalProbePayload(provider.Protocol, modelID, opts)
	if err != nil {
		return "", "", nil, fmt.Errorf("构造探测报文失败: %w", err)
	}
	return http.MethodPost, reqURL, reqBody, nil
}

type probeMessage struct {
	Content string `json:"content"`
	Role    string `json:"role"`
}

func marshalProbePayload(protocol, modelID string, opts ProviderModelProbeOptions) ([]byte, error) {
	const prompt = "Reply with OK."
	const maxTokens = 16
	messages := []probeMessage{{Role: "user", Content: prompt}}
	tier := requestedProbeServiceTier(opts)
	effort := strings.TrimSpace(opts.ReasoningEffort)
	switch protocol {
	case model.ProtocolGeminiGenerateContent:
		return json.Marshal(struct {
			Contents []textContent  `json:"contents"`
			Config   map[string]int `json:"generationConfig"`
		}{
			Contents: []textContent{{Role: "user", Parts: []textPart{{Text: prompt}}}},
			Config:   map[string]int{"maxOutputTokens": maxTokens},
		})
	case model.ProtocolOpenAIResponses:
		payload := struct {
			Input     []probeMessage    `json:"input"`
			MaxTokens int               `json:"max_output_tokens"`
			Model     string            `json:"model"`
			Reasoning map[string]string `json:"reasoning,omitempty"`
			Tier      string            `json:"service_tier,omitempty"`
			Store     bool              `json:"store"`
			Stream    bool              `json:"stream"`
		}{Input: messages, MaxTokens: maxTokens, Model: modelID, Tier: tier}
		if effort != "" {
			payload.Reasoning = map[string]string{"effort": effort}
		}
		return json.Marshal(payload)
	default:
		payload := struct {
			MaxTokens int            `json:"max_tokens"`
			Messages  []probeMessage `json:"messages"`
			Model     string         `json:"model"`
			Effort    string         `json:"reasoning_effort,omitempty"`
			Tier      string         `json:"service_tier,omitempty"`
			Stream    *bool          `json:"stream,omitempty"`
		}{MaxTokens: maxTokens, Messages: messages, Model: modelID}
		if protocol != model.ProtocolAnthropicMessages {
			payload.Stream, payload.Tier = new(false), tier
		}
		if protocol == model.ProtocolOpenAIChatCompletions {
			payload.Effort = effort
		}
		return json.Marshal(payload)
	}
}

func (r *Registry) TestOfficialModelWithProjectWriter(
	ctx context.Context,
	account *model.AccountInfo,
	modelID string,
	client *http.Client,
	writeProject ProjectIDWriter,
	userAgentProvider ...func() string,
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
	userAgent, uaErr := ResolveCloudCodeUserAgentStrict(userAgentProvider...)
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
		client = r.GetAPIClient(account)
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
		onboarded, onboardErr := r.Projects().TryAutoOnboardFromLoadCodeAssist(ctx, client, baseURL, account.Tokens.AccessToken, userAgent, loadBody)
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+CloudCodeLoadCodeAssistPath, strings.NewReader(`{"metadata":{"ideType":"ANTIGRAVITY"}}`))
	if err != nil {
		return nil, 0, &model.ModelTestResult{BindingID: modelID, Status: "error", Error: err.Error()}
	}
	SetCloudCodeHeaders(req, accessToken, userAgent)

	resp, err := client.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return nil, 0, &model.ModelTestResult{BindingID: modelID, Status: "error", LatencyMs: latency, Error: "官方网络探测失败: " + err.Error()}
	}
	loadBody, readErr := DrainStreamResponse(ctx, resp.Body, maxProjectResponseBytes)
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

	probeReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+CloudCodeStreamGeneratePath, bytes.NewReader(probePayload))
	if err != nil {
		return &model.ModelTestResult{
			BindingID:  modelID,
			Status:     "error",
			LatencyMs:  time.Since(start).Milliseconds(),
			StatusCode: 0,
			Error:      err.Error(),
		}
	}
	SetCloudCodeHeaders(probeReq, account.Tokens.AccessToken, userAgent)
	probeReq.Header.Set(model.HeaderAccept, model.ContentTypeEventStream)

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
	return NewRegistry().NewEphemeralAPIClient(timeout)
}
