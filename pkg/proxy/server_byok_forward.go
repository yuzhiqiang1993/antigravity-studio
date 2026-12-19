package proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
)

// upstreamErrorKind 强类型标识上游发送阶段的错误类别，取代字符串前缀判断。
type upstreamErrorKind uint8

const (
	_ upstreamErrorKind = iota
	upstreamErrRequestBuild
	upstreamErrDecompress
	upstreamErrTransport
)

type byokSendError struct {
	kind upstreamErrorKind
	err  error
}

func (e *byokSendError) Error() string {
	if e == nil || e.err == nil {
		return ""
	}
	return e.err.Error()
}

func (e *byokSendError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

type byokForwardInput struct {
	w                 http.ResponseWriter
	r                 *http.Request
	bodyBytes         []byte
	requestedModelID  string
	stream            bool
	reqID             string
	clientSource      string
	isAuxTask         bool
	start             time.Time
	prepared          byokPrepared
	deferFailureWrite bool
	observations      []byokObservation
}

type byokForwardResult struct {
	statusCode           int
	metrics              *sse.SSEMetrics
	errorSource          *string
	errorMessage         *string
	diagnostics          byokDiagnostics
	requestedServiceTier string
	fallbackEligible     bool
}

// 一次下游调用可以包含兼容重试和多轮工具纠偏。这里只保留计数、固定原因和本地前缀状态。
type byokDiagnostics struct {
	PostAttempts int                      `json:"post_attempts"`
	Generations  int                      `json:"generations"`
	UsageReports int                      `json:"usage_reports"`
	RetryReasons []string                 `json:"retry_reasons,omitempty"`
	Prefix       *codec.PromptDiagnostics `json:"prefix,omitempty"`
}

type byokPipeline struct {
	server *Server
	in     byokForwardInput

	// 运行时阶段状态
	route               *byok.BYOKRoute
	exec                *codec.ResolvedExecution
	diag                *model.DiagnosticCollector
	downstream          codec.DownstreamProtocol
	convertProtocol     bool
	imageIntent         bool
	upstreamURL         string
	upstreamBody        []byte
	thoughtScopeKey     string
	replayScope         [32]byte
	replaySessionID     string
	reasoningGeneration uint64
	replayGeneration    uint64
	promptGeneration    uint64
	promptDraft         codec.PromptStabilityResult
	releaseReplay       func()
	offeredTools        map[string]struct{}
	neutralReq          *codec.NeutralRequest
	client              *http.Client
	googleToken         string
	anonymousSession    string
	resolvedNotified    bool

	result byokForwardResult
}

func (s *Server) runBYOKPipeline(in byokForwardInput) byokForwardResult {
	p := &byokPipeline{
		server:           s,
		in:               in,
		promptGeneration: s.promptStability.Generation(),
		diag:             model.NewDiagnosticCollector(),
	}
	return p.run()
}

func (p *byokPipeline) run() byokForwardResult {
	if !p.prepareExecution() {
		return p.result
	}
	defer p.releaseReplay()

	if !p.buildUpstreamPayload() {
		return p.result
	}

	upstreamResp, ok := p.sendWithRetries()
	if !ok {
		return p.result
	}
	defer func() { sse.CloseReaderIfCloser(upstreamResp.Body) }()

	p.deliverResponse(upstreamResp)
	if p.result.metrics != nil {
		p.result.diagnostics.UsageReports = p.result.metrics.UsageReports
		if p.result.statusCode >= 200 && p.result.statusCode < 300 && p.result.errorSource == nil &&
			!p.result.metrics.ResponseError && p.in.r.Context().Err() == nil {
			p.promptDraft.Commit()
		}
	}
	return p.result
}

func (p *byokPipeline) onResponseModel(modelID string) {
	for _, obs := range p.in.observations {
		if obs.onResponseModel != nil {
			obs.onResponseModel(modelID)
		}
	}
}

func (p *byokPipeline) onResolved(route *byok.BYOKRoute, exec *codec.ResolvedExecution, upstreamModelID string) {
	for _, obs := range p.in.observations {
		if obs.onResolved != nil {
			obs.onResolved(route, exec, upstreamModelID)
		}
	}
}

func (p *byokPipeline) onStatusCode(code int) {
	for _, obs := range p.in.observations {
		if obs.onStatusCode != nil {
			obs.onStatusCode(code)
		}
	}
}

func (p *byokPipeline) markFailure(source string, err error) {
	if err == nil {
		return
	}
	src := source
	msg := err.Error()
	p.result.errorSource = &src
	p.result.errorMessage = &msg
}

func (p *byokPipeline) abortWithHTTP(status int, source string, err error, httpMsg string) bool {
	p.markFailure(source, err)
	p.result.statusCode = status
	if p.in.deferFailureWrite && status != model.StatusClientClosedRequest {
		p.result.fallbackEligible = true
		return false
	}
	http.Error(p.in.w, httpMsg, status)
	return false
}

// 阶段 1：校验路由、解析执行参数、预检 Token 预算并获取历史重放租约。
func (p *byokPipeline) prepareExecution() bool {
	cfg, route, wantsImageOutput := p.in.prepared.cfg, p.in.prepared.route, p.in.prepared.wantsImageOutput
	if route == nil {
		msg := fmt.Sprintf("模型未配置可用的 Provider 路由: %s", p.in.requestedModelID)
		return p.abortWithHTTP(http.StatusNotFound, model.ErrorSourceStudioProxy, errors.New(msg), msg)
	}
	p.route = route

	upstreamURL, err := byok.BuildUpstreamURL(route.Provider, route.ProviderModelID, p.in.stream)
	if err != nil {
		log.Printf("[ProxyServer] Provider 上游地址组装失败: %v", requestLogError(p.in.r, err))
		return p.abortWithHTTP(http.StatusBadGateway, model.ErrorSourceStudioProxy, err, "上游地址组装失败: "+err.Error())
	}
	p.upstreamURL = upstreamURL

	if route.Variant == nil || route.Binding == nil {
		msg := "路由上下文不完整，无法解析执行参数"
		return p.abortWithHTTP(http.StatusInternalServerError, model.ErrorSourceStudioProxy, errors.New(msg), msg)
	}

	controlRoot := decodeJSONControlRoot(p.in.bodyBytes)
	if route.Variant.Fast {
		if err := validateFastRequest(controlRoot, p.in.r.Header, route.Provider, wantsImageOutput); err != nil {
			return p.abortWithHTTP(http.StatusBadRequest, model.ErrorSourceStudioProxy, err, err.Error())
		}
	}
	exec, err := codec.ResolveExecution(cfg, route.Variant, byok.ExtractParameterOverridesFromRoot(controlRoot, wantsImageOutput))
	if err != nil {
		log.Printf("[ProxyServer] 执行参数解析失败 variant=%s: %v", route.VariantID, requestLogError(p.in.r, err))
		return p.abortWithHTTP(http.StatusBadRequest, model.ErrorSourceStudioProxy, err, "执行参数解析失败: "+err.Error())
	}
	p.exec = exec
	p.onResolved(route, exec, "")

	// 输入 Token 本地预检：仅在协议与绑定实际开启预算闸门时才解码完整请求体。
	if requestctx.NeedsInputTokenBudgetCheck(route.Provider, *route.Binding) {
		fullRoot := decodeJSONObject(p.in.bodyBytes)
		if budgetErr := requestctx.ValidateInputTokenBudget(route.Provider, *route.Binding, fullRoot, exec.ExtraBody); budgetErr != nil {
			log.Printf("[ProxyServer] 输入 Token 预检拒绝 provider=%s: %v", route.Provider.Name, requestLogError(p.in.r, budgetErr))
			return p.abortWithHTTP(http.StatusBadRequest, model.ErrorSourceStudioProxy, budgetErr, budgetErr.Error())
		}
	}

	p.downstream = codec.DetectDownstreamProtocol(p.in.r.URL.Path)
	p.convertProtocol = codec.NeedsConversion(p.downstream, route.Provider.Protocol) &&
		codec.CanConvert(p.downstream, route.Provider.Protocol)

	if !p.in.isAuxTask {
		p.replaySessionID = p.in.prepared.sessionID
	}
	p.replayScope, err = byokReplayScope(p.in.r, route, upstreamURL, exec)
	if err != nil {
		return p.abortWithHTTP(http.StatusBadRequest, model.ErrorSourceStudioProxy, err, "无法解析请求的推理映射")
	}
	releaseReplay, replayGeneration, replayErr := p.server.historyReplay.Acquire(p.in.r.Context(), p.replaySessionID)
	if replayErr != nil {
		status, source := http.StatusServiceUnavailable, model.ErrorSourceStudioProxy
		if p.in.r.Context().Err() != nil {
			status, source = model.StatusClientClosedRequest, model.ErrorSourceRequestCancelled
		}
		return p.abortWithHTTP(status, source, replayErr, replayErr.Error())
	}
	p.releaseReplay = releaseReplay
	p.replayGeneration = replayGeneration

	p.reasoningGeneration = p.server.responsesReasoning.Begin(p.replaySessionID, p.replayScope,
		p.convertProtocol && route.Provider.Protocol == model.ProtocolOpenAIResponses)
	p.thoughtScopeKey = "byok:" + route.Provider.ID + ":" + exec.TargetUpstreamModelID
	return true
}

// Fast 变体明确申请付费档。遇到相冲突的显式设置时，在发送前告知调用方。
func validateFastRequest(root map[string]any, header http.Header, provider model.Provider, image bool) error {
	if root == nil || image {
		return errors.New("Fast 版本仅支持 GPT 对话请求")
	}
	payload, _ := root["request"].(map[string]any)
	for _, src := range []map[string]any{root, payload} {
		extra, _ := src["extra_body"].(map[string]any)
		camel, _ := src["extraBody"].(map[string]any)
		for _, obj := range []map[string]any{src, extra, camel} {
			if tier := obj["service_tier"]; tier != nil && tier != "fast" && tier != codec.OpenAIFastTier {
				return errors.New("service_tier 与所选 Fast 版本冲突")
			}
		}
	}
	effective := header.Clone()
	network.ApplyProviderHeaders(effective, provider)
	for _, tier := range effective.Values(model.HeaderOpenAIServiceTier) {
		if tier != "fast" && tier != codec.OpenAIFastTier {
			return errors.New("OpenAI-Service-Tier 与所选 Fast 版本冲突")
		}
	}
	return nil
}

// 回放和工具目录只共享同一生成端点、实际生效身份头与模型的历史。缓存只保存摘要，采样参数与每请求追踪头不参与计算。
func byokReplayScope(r *http.Request, route *byok.BYOKRoute, endpoint string, exec *codec.ResolvedExecution) ([32]byte, error) {
	provider := route.Provider
	identity := buildBYOKOutboundHeaders(r, route, false, false)
	for key := range identity {
		if isBYOKNonIdentityReplayHeader(key) {
			delete(identity, key)
		}
	}
	raw, err := json.Marshal([]any{provider.ID, provider.Protocol, provider.BaseURL, endpoint, identity,
		provider.CredentialsFile, provider.GCPProjectID, provider.GCPLocation, exec.TargetUpstreamModelID, exec.ReasoningMapping})
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(raw), nil
}

// 阶段 2：按直通或协议转换路径组装上游请求体，执行工具/参数丢失门禁并剔除已缓存的不支持参数。
func (p *byokPipeline) buildUpstreamPayload() bool {
	sessionID := p.in.prepared.sessionID
	route, exec := p.route, p.exec

	if p.convertProtocol {
		_, _ = p.server.thoughtSignatures.PrepareRequest(sessionID, p.thoughtScopeKey, nil)
		neutralReq, parseErr := codec.ParseInboundRequestWithDiagnostics(p.in.bodyBytes, p.in.stream, p.diag, p.downstream)
		if parseErr != nil {
			log.Printf("[ProxyServer] 入站请求归一失败 variant=%s: %v", route.VariantID, requestLogError(p.in.r, parseErr))
			status := http.StatusBadRequest
			if json.Valid(p.in.bodyBytes) {
				status = http.StatusUnprocessableEntity
				p.diag.RecordError(model.DiagnosticUnsupportedInputContent, parseErr.Error(), route.Provider.Protocol)
				emitDiagnostics(p.in.w, p.diag)
			}
			return p.abortWithHTTP(status, model.ErrorSourceStudioAdapter, parseErr, "请求格式无法转换为上游协议: "+parseErr.Error())
		}
		neutralReq.TargetModelID = exec.TargetUpstreamModelID
		if neutralReq.TargetModelID == "" {
			neutralReq.TargetModelID = route.ProviderModelID
		}
		neutralReq.Stream = p.in.stream
		neutralReq.EnablePromptCache = !p.in.isAuxTask
		if err := codec.ValidateToolChoice(neutralReq); err != nil {
			p.result.statusCode = http.StatusUnprocessableEntity
			p.markFailure(model.ErrorSourceStudioAdapter, err)
			_ = p.writeBYOKStreamHTTPError(p.result.statusCode, err)
			return false
		}
		if route.Provider.Protocol == model.ProtocolOpenAIChatCompletions {
			p.server.historyReplay.Allow(neutralReq, p.replaySessionID, p.replayScope)
		} else {
			p.server.historyReplay.Store(p.replaySessionID, p.replayScope, nil, p.replayGeneration)
		}

		if codec.IsImageIntent(neutralReq) && route.Provider.Protocol == model.ProtocolOpenAIChatCompletions {
			if imageURL, urlErr := codec.BuildOpenAIImageEndpoint(route.Provider); urlErr == nil {
				p.upstreamURL = imageURL
				p.imageIntent = true
			}
		}

		var err error
		if p.imageIntent {
			p.upstreamBody, err = codec.BuildOpenAIImageRequest(neutralReq, route.ProviderModelID)
		} else {
			p.applyStabilityAndReplay(neutralReq)
			p.upstreamBody, err = codec.BuildUpstreamBody(route.Provider.Protocol, neutralReq, exec, p.diag)
			if err == nil && route.Provider.Protocol == model.ProtocolGeminiGenerateContent {
				p.upstreamBody, _ = p.server.thoughtSignatures.PrepareRequest(sessionID, p.thoughtScopeKey, p.upstreamBody)
			}
		}
		if err != nil {
			log.Printf("[ProxyServer] 上游请求体构造失败 variant=%s: %v", route.VariantID, requestLogError(p.in.r, err))
			return p.abortWithHTTP(http.StatusBadGateway, model.ErrorSourceStudioAdapter, err, "上游请求体构造失败: "+err.Error())
		}
	} else {
		p.server.historyReplay.Store(p.replaySessionID, p.replayScope, nil, p.replayGeneration)
		p.upstreamBody = p.server.buildBYOKPassthroughBody(p.in.bodyBytes, route, exec, p.diag, sessionID, p.thoughtScopeKey)
	}

	if policyErr := p.diag.CheckLossPolicy(model.ParseToolLossPolicy(
		p.in.r.Header.Get("X-Antigravity-Tool-Loss-Policy"))); policyErr != nil {
		log.Printf("[ProxyServer] 工具丢失门禁拒绝 variant=%s: %v", route.VariantID, requestLogError(p.in.r, policyErr))
		return p.abortWithHTTP(http.StatusUnprocessableEntity, model.ErrorSourceStudioAdapter, policyErr, policyErr.Error())
	}

	p.upstreamBody = p.server.stripCachedUnsupportedBYOKParams(route.Provider, exec.TargetUpstreamModelID, p.upstreamBody)
	return true
}

func (p *byokPipeline) promptOptions() codec.PromptStabilityOptions {
	return codec.PromptStabilityOptions{
		Generation: p.promptGeneration, Enabled: true, SessionID: p.replaySessionID,
		CatalogKey: fmt.Sprintf("%s:%x", p.downstream, p.replayScope),
	}
}

// 阶段 3：解析服务账号鉴权、发送上游请求并执行被动降级重试（413 媒体剥离 / 思考签名清洗 / 不支持参数剔除）。
func (p *byokPipeline) sendWithRetries() (*http.Response, bool) {
	client := network.ProviderGenerationClient(p.server.generationHTTPClient(nil))
	upstreamURL, googleToken, err := p.server.getClientRegistry().ResolveGoogleServiceAccountAuth(p.in.r.Context(), client, p.route.Provider, p.upstreamURL)
	if err != nil {
		log.Printf("[ProxyServer] Provider 服务账号鉴权失败 provider=%s: %v", p.route.Provider.Name, requestLogError(p.in.r, err))
		return nil, p.abortWithHTTP(http.StatusBadGateway, model.ErrorSourceUpstreamAuth, err, err.Error())
	}
	p.upstreamURL = upstreamURL
	p.client = client
	p.googleToken = googleToken

	upstreamResp, ok := p.sendUpstreamWithBody(p.upstreamBody)
	if !ok {
		return nil, false
	}

	upstreamResp, p.upstreamBody = p.server.executeBYOKWithRetries(
		p.in.r, upstreamResp, p.upstreamBody, p.route, p.exec.TargetUpstreamModelID, p.in.prepared.sessionID, p.thoughtScopeKey, p.doSendUpstream,
	)
	return upstreamResp, true
}

func (p *byokPipeline) doSendUpstream(bodyBytes []byte, reason string) (*http.Response, *byokSendError) {
	return p.doSendUpstreamWithStream(bodyBytes, p.in.stream, reason)
}

func (p *byokPipeline) doSendUpstreamWithStream(bodyBytes []byte, stream bool, reason string) (*http.Response, *byokSendError) {
	req, reqErr := http.NewRequestWithContext(p.in.r.Context(), http.MethodPost, p.upstreamURL, bytes.NewReader(bodyBytes))
	if reqErr != nil {
		return nil, &byokSendError{kind: upstreamErrRequestBuild, err: reqErr}
	}
	if !p.resolvedNotified {
		p.resolvedNotified = true
		p.onResolved(p.route, p.exec, outgoingModelID(bodyBytes, req.URL.Path))
	}
	// 兼容重试可能已剥离媒体或签名，以实际发出的请求更新草稿。工具纠偏仍属于原轮次。
	protocol := p.route.Provider.Protocol
	if reason != "tool_correction" && p.replaySessionID != "" && !p.imageIntent &&
		(!p.convertProtocol || !p.promptDraft.Applied) {
		p.promptDraft = p.server.promptStability.ObservePrefix(bodyBytes, p.promptOptions())
	}
	d := &p.result.diagnostics
	d.PostAttempts++
	d.Prefix = p.promptDraft.Diagnostics
	if reason == "" || reason == "tool_correction" {
		d.Generations++
	}
	if reason != "" {
		d.RetryReasons = append(d.RetryReasons, reason)
	}
	if p.result.requestedServiceTier == "" &&
		(protocol == model.ProtocolOpenAIChatCompletions || protocol == model.ProtocolOpenAIResponses) {
		if tier := outgoingFastServiceTier(bodyBytes, p.in.r, p.route); tier != "" {
			p.result.requestedServiceTier = tier
		}
	}
	return p.sendBYOKUpstreamRequest(req, stream)
}

func outgoingFastServiceTier(bodyBytes []byte, inboundReq *http.Request, route *byok.BYOKRoute) string {
	if route != nil && route.Variant != nil && route.Variant.Fast {
		return codec.OpenAIFastTier
	}
	if bytes.Contains(bodyBytes, []byte(`"service_tier"`)) {
		if fields, ok := jsonwire.IndexObject(bodyBytes, 0); ok {
			if span, exists := fields["service_tier"]; exists {
				var tier string
				if json.Unmarshal(span.Raw, &tier) == nil {
					switch strings.ToLower(strings.TrimSpace(tier)) {
					case "priority", "fast":
						return codec.OpenAIFastTier
					}
				}
			}
		}
	}
	if hasServiceTierHeaderCandidate(inboundReq, route) {
		headers := buildBYOKOutboundHeaders(inboundReq, route, false, false)
		for _, tier := range headers.Values(model.HeaderOpenAIServiceTier) {
			switch strings.ToLower(strings.TrimSpace(tier)) {
			case "priority", "fast":
				return codec.OpenAIFastTier
			}
		}
	}
	return ""
}

func hasServiceTierHeaderCandidate(inboundReq *http.Request, route *byok.BYOKRoute) bool {
	if inboundReq != nil && len(inboundReq.Header.Values(model.HeaderOpenAIServiceTier)) > 0 {
		return true
	}
	if route == nil {
		return false
	}
	for k := range route.Provider.Headers {
		if strings.EqualFold(strings.TrimSpace(k), model.HeaderOpenAIServiceTier) {
			return true
		}
	}
	for k := range route.Provider.HeaderOverrides {
		if strings.EqualFold(strings.TrimSpace(k), model.HeaderOpenAIServiceTier) {
			return true
		}
	}
	return false
}

func (p *byokPipeline) sendUpstreamWithBody(bodyBytes []byte) (*http.Response, bool) {
	upstreamResp, sendErr := p.doSendUpstream(bodyBytes, "")
	if sendErr == nil {
		return upstreamResp, true
	}
	switch sendErr.kind {
	case upstreamErrDecompress:
		return nil, p.abortWithHTTP(http.StatusBadGateway, model.ErrorSourceUpstreamProtocol, sendErr.err, sendErr.Error())
	case upstreamErrRequestBuild:
		return nil, p.abortWithHTTP(http.StatusInternalServerError, model.ErrorSourceStudioProxy, sendErr.err, "无法创建上游请求: "+sendErr.Error())
	default:
		log.Printf("[ProxyServer] BYOK 上游请求失败 provider=%s: %v", p.route.Provider.Name, requestLogError(p.in.r, sendErr.err))
		source, statusCode, message := model.ErrorSourceUpstreamTransport, http.StatusBadGateway, "上游服务不可达: "+sendErr.Error()
		if errors.Is(p.in.r.Context().Err(), context.Canceled) {
			source, statusCode, message = model.ErrorSourceRequestCancelled, model.StatusClientClosedRequest, "客户端取消了请求"
		}
		return nil, p.abortWithHTTP(statusCode, source, errors.New(message), message)
	}
}

// decodeJSONControlRoot 仅解码请求体顶层（及 request 包装层）的非消息控制字段，跳过大型历史消息与内联媒体切片。
func decodeJSONControlRoot(body []byte) map[string]any {
	if !json.Valid(body) {
		return nil
	}
	return decodeJSONControlRootValidated(body)
}

func decodeJSONControlRootValidated(body []byte) map[string]any {
	fields, ok := jsonwire.IndexObject(body, 0)
	if !ok {
		return nil
	}
	out := make(map[string]any, len(fields))
	for key, span := range fields {
		if byok.IsHeavyConversationField(key) {
			continue
		}
		if key == "request" {
			if sub := decodeJSONControlRootValidated(span.Raw); sub != nil {
				out[key] = sub
				continue
			}
		}
		var v any
		if json.Unmarshal(span.Raw, &v) == nil {
			out[key] = v
		}
	}
	return out
}

// decodeJSONObject 解析请求体为 JSON 对象；非对象或解析失败时返回 nil，
// 由调用方按"放行"处理。
func decodeJSONObject(body []byte) map[string]any {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil
	}
	return root
}
