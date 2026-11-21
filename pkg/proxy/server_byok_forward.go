package proxy

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

// upstreamErrorKind 强类型标识上游发送阶段的错误类别，取代字符串前缀判断。
type upstreamErrorKind uint8

const (
	upstreamErrNone upstreamErrorKind = iota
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
	w                http.ResponseWriter
	r                *http.Request
	bodyBytes        []byte
	requestedModelID string
	stream           bool
	reqID            string
	clientSource     string
	start            time.Time
	prepared         byokPrepared
	observations     []byokObservation
}

type byokForwardResult struct {
	statusCode   int
	metrics      *SSEMetrics
	errorSource  *string
	errorMessage *string
}

type byokPipeline struct {
	server *Server
	in     byokForwardInput

	// 运行时阶段状态
	route            *BYOKRoute
	exec             *ResolvedExecution
	diag             *model.DiagnosticCollector
	downstream       DownstreamProtocol
	convertProtocol  bool
	imageIntent      bool
	upstreamURL      string
	upstreamBody     []byte
	thoughtScopeKey  string
	replayScope      [32]byte
	replayGeneration uint64
	releaseReplay    func()

	result byokForwardResult
}

func (s *Server) runBYOKPipeline(in byokForwardInput) byokForwardResult {
	p := &byokPipeline{
		server: s,
		in:     in,
		diag:   model.NewDiagnosticCollector(),
	}
	return p.run()
}

// forwardBYOK 保留兼容薄转发（供现有单测直接驱动），内部全部走 byokPipeline。
func (s *Server) forwardBYOK(
	w http.ResponseWriter, r *http.Request, bodyBytes []byte, requestedModelID string,
	stream bool, reqID, clientSource string, errorSource, errorMessage **string,
	start time.Time, prepared byokPrepared, observations ...byokObservation,
) (int, *SSEMetrics) {
	res := s.runBYOKPipeline(byokForwardInput{
		w: w, r: r, bodyBytes: bodyBytes, requestedModelID: requestedModelID,
		stream: stream, reqID: reqID, clientSource: clientSource, start: start,
		prepared: prepared, observations: observations,
	})
	if errorSource != nil && res.errorSource != nil {
		*errorSource = res.errorSource
	}
	if errorMessage != nil && res.errorMessage != nil {
		*errorMessage = res.errorMessage
	}
	return res.statusCode, res.metrics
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
	defer upstreamResp.Body.Close()

	p.deliverResponse(upstreamResp)
	return p.result
}

func (p *byokPipeline) onResponseModel(modelID string) {
	for _, obs := range p.in.observations {
		if obs.onResponseModel != nil {
			obs.onResponseModel(modelID)
		}
	}
}

func (p *byokPipeline) onResolved(route *BYOKRoute, exec *ResolvedExecution, upstreamModelID string) {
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
	http.Error(p.in.w, httpMsg, status)
	p.result.statusCode = status
	return false
}

// 阶段 1：校验路由、解析执行参数、预检 Token 预算并获取历史重放租约。
func (p *byokPipeline) prepareExecution() bool {
	cfg, route, wantsImageOutput := p.in.prepared.cfg, p.in.prepared.route, p.in.prepared.wantsImageOutput
	if route == nil {
		msg := fmt.Sprintf("模型未配置可用的 Provider 路由: %s", p.in.requestedModelID)
		return p.abortWithHTTP(http.StatusNotFound, "STUDIO_PROXY", errors.New(msg), msg)
	}
	p.route = route

	upstreamURL, err := BuildUpstreamURL(route.Provider, route.ProviderModelID, p.in.stream)
	if err != nil {
		log.Printf("[ProxyServer] Provider 上游地址组装失败: %v", requestLogValue(p.in.r, err))
		return p.abortWithHTTP(http.StatusBadGateway, "STUDIO_PROXY", err, "上游地址组装失败: "+err.Error())
	}
	p.upstreamURL = upstreamURL

	if route.Variant == nil || route.Binding == nil {
		msg := "路由上下文不完整，无法解析执行参数"
		return p.abortWithHTTP(http.StatusInternalServerError, "STUDIO_PROXY", errors.New(msg), msg)
	}

	root := decodeJSONObject(p.in.bodyBytes)
	exec, err := ResolveExecution(cfg, route.Variant, extractParameterOverridesFromRoot(root, wantsImageOutput))
	if err != nil {
		log.Printf("[ProxyServer] 执行参数解析失败 variant=%s: %v", route.VariantID, requestLogValue(p.in.r, err))
		return p.abortWithHTTP(http.StatusBadRequest, "STUDIO_PROXY", err, "执行参数解析失败: "+err.Error())
	}
	p.exec = exec
	p.onResolved(route, exec, exec.TargetUpstreamModelID)

	// 输入 Token 本地预检：超出模型声明上限时直接以 400 拒绝，避免上游返回难以归因的上下文超限错误。
	if budgetErr := ValidateInputTokenBudget(route.Provider, *route.Binding, root, exec.ExtraBody); budgetErr != nil {
		log.Printf("[ProxyServer] 输入 Token 预检拒绝 provider=%s: %v", route.Provider.Name, requestLogValue(p.in.r, budgetErr))
		return p.abortWithHTTP(http.StatusBadRequest, "STUDIO_PROXY", budgetErr, budgetErr.Error())
	}

	p.downstream = DetectDownstreamProtocol(p.in.r.URL.Path)
	p.convertProtocol = NeedsConversion(p.downstream, route.Provider.Protocol) &&
		CanConvert(p.downstream, route.Provider.Protocol)

	releaseReplay, replayGeneration, replayErr := p.server.historyReplay.Acquire(p.in.r.Context(), p.in.prepared.sessionID)
	if replayErr != nil {
		status, source := http.StatusServiceUnavailable, "STUDIO_PROXY"
		if p.in.r.Context().Err() != nil {
			status, source = 499, "REQUEST_CANCELLED"
		}
		return p.abortWithHTTP(status, source, replayErr, replayErr.Error())
	}
	p.releaseReplay = releaseReplay
	p.replayGeneration = replayGeneration

	scopeJSON, _ := json.Marshal(struct {
		Provider  model.Provider
		Execution *ResolvedExecution
	}{route.Provider, exec})
	p.replayScope = sha256.Sum256(scopeJSON)
	p.thoughtScopeKey = "byok:" + route.Provider.ID + ":" + exec.TargetUpstreamModelID
	return true
}

// 阶段 2：按直通或协议转换路径组装上游请求体，执行工具/参数丢失门禁并剔除已缓存的不支持参数。
func (p *byokPipeline) buildUpstreamPayload() bool {
	sessionID := p.in.prepared.sessionID
	route, exec := p.route, p.exec

	if p.convertProtocol {
		_, _ = p.server.thoughtSignatures.PrepareRequest(sessionID, p.thoughtScopeKey, nil)
		neutralReq, parseErr := ParseInboundRequestWithDiagnostics(p.in.bodyBytes, p.in.stream, p.diag, p.downstream)
		if parseErr != nil {
			log.Printf("[ProxyServer] 入站请求归一失败 variant=%s: %v", route.VariantID, requestLogValue(p.in.r, parseErr))
			status := http.StatusBadRequest
			if json.Valid(p.in.bodyBytes) {
				status = http.StatusUnprocessableEntity
				p.diag.RecordError(model.DiagnosticUnsupportedInputContent, parseErr.Error(), route.Provider.Protocol)
				emitDiagnostics(p.in.w, p.diag)
			}
			return p.abortWithHTTP(status, "STUDIO_ADAPTER", parseErr, "请求格式无法转换为上游协议: "+parseErr.Error())
		}
		neutralReq.TargetModelID = exec.TargetUpstreamModelID
		if neutralReq.TargetModelID == "" {
			neutralReq.TargetModelID = route.ProviderModelID
		}
		neutralReq.Stream = p.in.stream
		if route.Provider.Protocol == model.ProtocolOpenAIChatCompletions {
			p.server.historyReplay.Allow(neutralReq, sessionID, p.replayScope)
		} else {
			p.server.historyReplay.Store(sessionID, p.replayScope, nil, p.replayGeneration)
		}

		if IsImageIntent(neutralReq) && route.Provider.Protocol == model.ProtocolOpenAIChatCompletions {
			if imageURL, urlErr := BuildOpenAIImageEndpoint(route.Provider); urlErr == nil {
				p.upstreamURL = imageURL
				p.imageIntent = true
			}
		}

		var err error
		if p.imageIntent {
			p.upstreamBody, err = BuildOpenAIImageRequest(neutralReq, route.ProviderModelID)
		} else {
			p.upstreamBody, err = BuildUpstreamBody(route.Provider.Protocol, neutralReq, exec, p.diag)
			if err == nil && route.Provider.Protocol == model.ProtocolGeminiGenerateContent {
				p.upstreamBody, _ = p.server.thoughtSignatures.PrepareRequest(sessionID, p.thoughtScopeKey, p.upstreamBody)
			}
		}
		if err != nil {
			log.Printf("[ProxyServer] 上游请求体构造失败 variant=%s: %v", route.VariantID, requestLogValue(p.in.r, err))
			return p.abortWithHTTP(http.StatusBadGateway, "STUDIO_ADAPTER", err, "上游请求体构造失败: "+err.Error())
		}
	} else {
		p.server.historyReplay.Store(sessionID, p.replayScope, nil, p.replayGeneration)
		p.upstreamBody = p.server.buildBYOKPassthroughBody(p.in.bodyBytes, route, exec, p.diag, sessionID, p.thoughtScopeKey)
	}

	if policyErr := p.diag.CheckLossPolicy(model.ParseToolLossPolicy(
		p.in.r.Header.Get("X-Antigravity-Tool-Loss-Policy"))); policyErr != nil {
		log.Printf("[ProxyServer] 工具丢失门禁拒绝 variant=%s: %v", route.VariantID, requestLogValue(p.in.r, policyErr))
		return p.abortWithHTTP(http.StatusUnprocessableEntity, "STUDIO_ADAPTER", policyErr, policyErr.Error())
	}

	p.upstreamBody = p.server.stripCachedUnsupportedBYOKParams(route.Provider.ID, exec.TargetUpstreamModelID, p.upstreamBody)
	return true
}

// 阶段 3：解析服务账号鉴权、发送上游请求并执行被动降级重试（413 媒体剥离 / 思考签名清洗 / 不支持参数剔除）。
func (p *byokPipeline) sendWithRetries() (*http.Response, bool) {
	client := p.server.generationHTTPClient(nil)
	upstreamURL, googleToken, err := network.ResolveGoogleServiceAccountAuth(p.in.r.Context(), client, p.route.Provider, p.upstreamURL)
	if err != nil {
		log.Printf("[ProxyServer] Provider 服务账号鉴权失败 provider=%s: %v", p.route.Provider.Name, requestLogValue(p.in.r, err))
		return nil, p.abortWithHTTP(http.StatusBadGateway, "UPSTREAM_AUTH", err, err.Error())
	}
	p.upstreamURL = upstreamURL

	resolvedNotified := false
	sendUpstream := func(bodyBytes []byte) (*http.Response, *byokSendError) {
		req, reqErr := http.NewRequestWithContext(p.in.r.Context(), http.MethodPost, p.upstreamURL, bytes.NewReader(bodyBytes))
		if reqErr != nil {
			return nil, &byokSendError{kind: upstreamErrRequestBuild, err: reqErr}
		}
		if !resolvedNotified {
			resolvedNotified = true
			p.onResolved(p.route, p.exec, outgoingModelID(bodyBytes, req.URL.Path))
		}
		return sendBYOKUpstreamRequest(client, p.in.r, req, p.route, p.in.stream, googleToken)
	}

	upstreamResp, sendErr := sendUpstream(p.upstreamBody)
	if sendErr != nil {
		switch sendErr.kind {
		case upstreamErrDecompress:
			return nil, p.abortWithHTTP(http.StatusBadGateway, "UPSTREAM_PROTOCOL", sendErr.err, sendErr.Error())
		case upstreamErrRequestBuild:
			return nil, p.abortWithHTTP(http.StatusInternalServerError, "STUDIO_PROXY", sendErr.err, "无法创建上游请求: "+sendErr.Error())
		default:
			log.Printf("[ProxyServer] BYOK 上游请求失败 provider=%s: %v", p.route.Provider.Name, requestLogValue(p.in.r, sendErr.err))
			source, statusCode, message := "UPSTREAM_TRANSPORT", http.StatusBadGateway, "上游服务不可达: "+sendErr.Error()
			if p.in.r.Context().Err() == context.Canceled {
				source, statusCode, message = "REQUEST_CANCELLED", 499, "客户端取消了请求"
			}
			return nil, p.abortWithHTTP(statusCode, source, errors.New(message), message)
		}
	}

	upstreamResp, p.upstreamBody = p.server.executeBYOKWithRetries(
		p.in.r, upstreamResp, p.upstreamBody, p.route, p.exec.TargetUpstreamModelID, p.in.prepared.sessionID, p.thoughtScopeKey, sendUpstream,
	)
	return upstreamResp, true
}

// 阶段 4：回写响应头、按生图/协议转换/直通分支交付流式或非流式响应。
func (p *byokPipeline) deliverResponse(upstreamResp *http.Response) {
	p.onStatusCode(upstreamResp.StatusCode)
	if headerModel := sniffModelFromHeaders(upstreamResp.Header); headerModel != "" {
		p.onResponseModel(headerModel)
	}

	// 上游错误可诊断：把响应体片段写入日志（同时保留给下游透传）
	if upstreamResp.StatusCode >= 400 {
		snippet, _ := io.ReadAll(io.LimitReader(upstreamResp.Body, 4096))
		log.Printf("[ProxyServer] BYOK 上游错误 provider=%s model=%s status=%d body=%s",
			p.route.Provider.Name, p.exec.TargetUpstreamModelID, upstreamResp.StatusCode, requestLogValue(p.in.r, truncateForLog(snippet, 800)))
		if payload, ok := parseOfficialErrorPayload(snippet); ok && strings.TrimSpace(payload.Error.Message) != "" {
			p.markFailure("UPSTREAM_RESPONSE", errors.New(strings.TrimSpace(payload.Error.Message)))
		}
		prependResponseBody(upstreamResp, snippet)
	}

	for k, vv := range upstreamResp.Header {
		if isHopByHopHeader(k) || strings.EqualFold(k, "Content-Length") {
			continue
		}
		for _, v := range vv {
			p.in.w.Header().Add(k, v)
		}
	}

	isStreaming := strings.Contains(upstreamResp.Header.Get("Content-Type"), "event-stream")

	if p.imageIntent && upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 {
		p.result.statusCode, p.result.metrics = deliverBYOKImageResponse(
			p.in.w, p.in.r, upstreamResp, p.downstream, p.in.requestedModelID, p.diag, p.onResponseModel, p.markFailure,
		)
		return
	}

	// 仅在上游 2xx 时做协议转换；错误响应保持原样透传，便于客户端看到上游原始报错。
	if p.convertProtocol && upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 {
		p.result.statusCode, p.result.metrics = p.deliverConvertedResponse(upstreamResp, isStreaming)
		return
	}

	p.deliverPassthroughResponse(upstreamResp, isStreaming)
}

func (p *byokPipeline) deliverConvertedResponse(upstreamResp *http.Response, isStreaming bool) (int, *SSEMetrics) {
	cloudCode := IsCloudCodeEnvelope(p.in.r.URL.Path)
	if isStreaming {
		setSSEHeaders(p.in.w)
		emitDiagnostics(p.in.w, p.diag)
		p.in.w.WriteHeader(upstreamResp.StatusCode)

		var recordedTTFT int64
		usageObserver := NewStreamObserverWithStartTime(p.in.start, nil)
		if p.server.inFlightRegistry != nil {
			usageObserver.onContext = func(ctxTokens int64) {
				p.server.inFlightRegistry.SetContextTokens(p.in.reqID, ctxTokens)
			}
			usageObserver.SetActivityCallback(p.server.newStreamActivityCallback(p.in.reqID, true))
		}
		// 复用 ConvertStreamWithHooks 的单次 SSE 拆帧，直接向 usageObserver 投喂 JSON 帧，彻底消除 TeeReader 二次 SSE 拆帧。
		metrics, convertErr := ConvertStreamWithHooks(
			p.in.w,
			upstreamResp.Body,
			p.route.Provider.Protocol, p.downstream, cloudCode, p.in.requestedModelID, p.in.start,
			ConvertStreamHooks{
				OnChunk:        p.server.newStreamChunkCallback(p.in.reqID, p.in.requestedModelID, p.in.start, true, &recordedTTFT),
				OnPayloadBytes: usageObserver.FeedPayloadBytes,
				OnDoneMarker:   usageObserver.ObserveDoneMarker,
				OnModel:        []func(string){p.onResponseModel},
			},
		)
		usageObserver.Finalize(time.Since(p.in.start).Milliseconds(), upstreamResp.StatusCode)
		metrics = usageObserver.applyUsage(metrics, convertErr == nil)
		if metrics != nil && metrics.FirstTokenMs == 0 && recordedTTFT > 0 {
			metrics.FirstTokenMs = recordedTTFT
		}
		if convertErr != nil {
			log.Printf("[ProxyServer] 下游协议编码失败 variant=%s: %v", p.route.VariantID, requestLogValue(p.in.r, convertErr))
			source := conversionFailureSource(convertErr)
			if p.in.r.Context().Err() == context.Canceled {
				source = "REQUEST_CANCELLED"
			}
			p.markFailure(source, convertErr)
		} else {
			p.server.historyReplay.Store(p.in.prepared.sessionID, p.replayScope, metrics.historyReplay, p.replayGeneration)
		}
		return upstreamResp.StatusCode, metrics
	}

	rawBody, readErr := readLimitedBody(upstreamResp.Body, maxUpstreamBodyBytes)
	if readErr != nil {
		log.Printf("[ProxyServer] 读取上游非流式响应失败 variant=%s: %v", p.route.VariantID, requestLogValue(p.in.r, readErr))
		source := "UPSTREAM_TRANSPORT"
		if p.in.r.Context().Err() == context.Canceled {
			source = "REQUEST_CANCELLED"
		}
		p.markFailure(source, readErr)
		emitDiagnostics(p.in.w, p.diag)
		http.Error(p.in.w, "读取上游响应失败", http.StatusBadGateway)
		return http.StatusBadGateway, nil
	}
	converted, metrics, convertErr := ConvertNonStream(rawBody, p.route.Provider.Protocol, p.downstream, cloudCode, p.in.requestedModelID, p.onResponseModel)
	metrics = observeNonStreamUsage(rawBody, metrics)
	if convertErr != nil {
		log.Printf("[ProxyServer] 非流式协议转换失败 variant=%s: %v", p.route.VariantID, requestLogValue(p.in.r, convertErr))
		p.markFailure(conversionFailureSource(convertErr), convertErr)
		emitDiagnostics(p.in.w, p.diag)
		http.Error(p.in.w, "上游响应无法转换为客户端协议: "+convertErr.Error(), http.StatusBadGateway)
		metrics.ResponseError = true
		metrics.UsageComplete = false
		return http.StatusBadGateway, metrics
	}
	if writeJSONPayloadWithDiagnostics(p.in.w, upstreamResp.StatusCode, converted, p.diag, p.markFailure) {
		p.server.historyReplay.Store(p.in.prepared.sessionID, p.replayScope, metrics.historyReplay, p.replayGeneration)
	}
	return upstreamResp.StatusCode, metrics
}

func (p *byokPipeline) deliverPassthroughResponse(upstreamResp *http.Response, isStreaming bool) {
	needsCloudCodeWrap := p.route.Provider.Protocol == model.ProtocolGeminiGenerateContent &&
		IsCloudCodeEnvelope(p.in.r.URL.Path) &&
		upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300
	if needsCloudCodeWrap {
		p.in.w.Header().Del("Content-Length")
	}
	if isStreaming {
		setSSEHeaders(p.in.w)
	}
	emitDiagnostics(p.in.w, p.diag)
	p.in.w.WriteHeader(upstreamResp.StatusCode)

	responseBody := &responseTransportReader{Reader: upstreamResp.Body}
	var streamSource io.Reader = responseBody
	if needsCloudCodeWrap {
		if isStreaming {
			streamSource = newCloudCodeSSEWrapReader(responseBody)
		} else {
			streamSource = newCloudCodeJSONWrapReader(responseBody)
		}
	}
	if isStreaming {
		var recordedTTFT int64
		var onContext func(int64)
		if p.server.inFlightRegistry != nil {
			onContext = func(ctxTokens int64) {
				p.server.inFlightRegistry.SetContextTokens(p.in.reqID, ctxTokens)
			}
		}
		metrics, streamErr := StreamSSEThroughWithHooks(p.in.w, streamSource, p.in.start, StreamSSEHooks{
			OnChunk:    p.server.newStreamChunkCallback(p.in.reqID, p.in.requestedModelID, p.in.start, true, &recordedTTFT),
			OnContext:  onContext,
			OnActivity: p.server.newStreamActivityCallback(p.in.reqID, true),
			OnModel:    []func(string){p.onResponseModel},
		})
		if metrics != nil && metrics.FirstTokenMs == 0 && recordedTTFT > 0 {
			metrics.FirstTokenMs = recordedTTFT
		}
		if upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 && metrics != nil {
			p.server.thoughtSignatures.RecordIssued(p.thoughtScopeKey, metrics.ThoughtSignatures)
		}
		if !(upstreamResp.StatusCode >= 400 && errors.Is(streamErr, errIncompleteSSE)) {
			p.markFailure(responseBody.errorSource(streamErr), streamErr)
		}
		p.result.statusCode = upstreamResp.StatusCode
		p.result.metrics = metrics
		return
	}

	metrics, copyErr := copyResponseWithUsageObservation(p.in.w, streamSource, p.onResponseModel)
	if upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 && metrics != nil {
		p.server.thoughtSignatures.RecordIssued(p.thoughtScopeKey, metrics.ThoughtSignatures)
	}
	p.markFailure(responseBody.errorSource(copyErr), copyErr)
	if metrics.ResponseError {
		p.markFailure("UPSTREAM_RESPONSE", fmt.Errorf("上游响应包含错误"))
	}
	p.result.statusCode = upstreamResp.StatusCode
	p.result.metrics = metrics
}

func sendBYOKUpstreamRequest(
	client *http.Client, r, req *http.Request, route *BYOKRoute, stream bool, googleToken string,
) (*http.Response, *byokSendError) {
	// 透传客户端头，再覆盖协议鉴权与 Provider 自定义头
	for k, vv := range r.Header {
		for _, v := range vv {
			req.Header.Add(k, v)
		}
	}
	req.Header.Set("Content-Type", "application/json")
	if stream {
		req.Header.Set("Accept", "text/event-stream")
	}
	// 逐跳头不向上游透传
	req.Header.Del("Host")
	req.Header.Del("Content-Length")
	req.Header.Del("Connection")
	// /v1internal 入站携带的是宿主访问官方 Cloud Code 的 OAuth 令牌，禁止透传给 BYOK 上游
	if IsCloudCodeEnvelope(r.URL.Path) {
		req.Header.Del("Authorization")
	}
	ApplyProviderAuth(req.Header, route.Provider)
	network.ApplyGoogleBearer(req.Header, route.Provider, googleToken)
	stripInternalRequestHeaders(req.Header)
	// 网关需要解析响应，不能沿用客户端（或自定义头）的压缩协商。
	// 优先请求明文，仍兼容不遵循 identity、主动返回 gzip 的上游。
	req.Header.Set("Accept-Encoding", "identity")

	resp, doErr := client.Do(req)
	if doErr != nil {
		return nil, &byokSendError{kind: upstreamErrTransport, err: doErr}
	}
	encoding := strings.ToLower(strings.TrimSpace(strings.Join(resp.Header.Values("Content-Encoding"), ",")))
	switch encoding {
	case "", "identity":
	case "gzip", "x-gzip":
		decoded, gzErr := gzip.NewReader(resp.Body)
		if gzErr != nil {
			_ = resp.Body.Close()
			return nil, &byokSendError{kind: upstreamErrDecompress, err: fmt.Errorf("上游响应解压失败: %w", gzErr)}
		}
		origBody := resp.Body
		resp.Body = &gzipReadCloser{Reader: decoded, underlying: origBody}
		resp.Uncompressed = true
		resp.ContentLength = -1
		resp.Header.Del("Content-Length")
	default:
		_ = resp.Body.Close()
		return nil, &byokSendError{kind: upstreamErrDecompress, err: fmt.Errorf("上游响应解压失败: 不支持的上游 Content-Encoding: %s", encoding)}
	}
	// 解析与转码后回写的是明文，绝不能保留上游压缩标记。
	resp.Header.Del("Content-Encoding")
	return resp, nil
}

func writeJSONPayloadWithDiagnostics(
	w http.ResponseWriter, statusCode int, payload []byte,
	diag *model.DiagnosticCollector, markFailure func(string, error),
) bool {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Del("Content-Length")
	emitDiagnostics(w, diag)
	w.WriteHeader(statusCode)
	_, writeErr := w.Write(payload)
	markFailure("DOWNSTREAM_TRANSPORT", writeErr)
	return writeErr == nil
}

func deliverBYOKImageResponse(
	w http.ResponseWriter, r *http.Request, upstreamResp *http.Response,
	downstream DownstreamProtocol, requestedModelID string, diag *model.DiagnosticCollector,
	onResponseModel func(string), markFailure func(string, error),
) (int, *SSEMetrics) {
	rawBody, readErr := readLimitedBody(upstreamResp.Body, maxUpstreamBodyBytes)
	if readErr != nil {
		markFailure("UPSTREAM_TRANSPORT", readErr)
		emitDiagnostics(w, diag)
		w.WriteHeader(upstreamResp.StatusCode)
		return upstreamResp.StatusCode, nil
	}
	observeResponseModel(rawBody, onResponseModel)
	chunks, decodeErr := DecodeOpenAIImageResponse(rawBody)
	if decodeErr != nil {
		markFailure("UPSTREAM_PROTOCOL", decodeErr)
		log.Printf("[ProxyServer] 生图响应解析失败: %v", requestLogValue(r, decodeErr))
		w.Header().Set("Content-Type", "application/json")
		emitDiagnostics(w, diag)
		w.WriteHeader(upstreamResp.StatusCode)
		_, _ = w.Write(rawBody)
		return upstreamResp.StatusCode, nil
	}
	payload, metrics, encodeErr := EncodeNeutralNonStream(
		chunks, downstream, IsCloudCodeEnvelope(r.URL.Path), requestedModelID)
	metrics = observeNonStreamUsage(rawBody, metrics)
	if encodeErr != nil {
		markFailure("STUDIO_ADAPTER", encodeErr)
		emitDiagnostics(w, diag)
		w.WriteHeader(upstreamResp.StatusCode)
		return upstreamResp.StatusCode, nil
	}
	writeJSONPayloadWithDiagnostics(w, upstreamResp.StatusCode, payload, diag, markFailure)
	return upstreamResp.StatusCode, metrics
}

func (s *Server) executeBYOKWithRetries(
	r *http.Request, upstreamResp *http.Response, upstreamBody []byte, route *BYOKRoute,
	targetUpstreamModelID, sessionID, thoughtScopeKey string,
	sendUpstream func([]byte) (*http.Response, *byokSendError),
) (*http.Response, []byte) {
	attemptRetry := func(nextBody []byte) {
		// 有界保存错误正文供失败回退；必须先释放旧连接，再发送重试请求。
		restoreBody, readErr := readLimitedBody(upstreamResp.Body, maxOfficialErrorBodyBytes)
		_ = upstreamResp.Body.Close()
		retryResp, retryErr := sendUpstream(nextBody)
		if retryErr == nil && retryResp != nil {
			upstreamResp = retryResp
			upstreamBody = nextBody
			return
		}
		if retryResp != nil {
			_ = retryResp.Body.Close()
		}
		log.Printf("[ProxyServer] BYOK 重试失败 provider=%s model=%s status=%d retry_error=%v original_body_error=%v",
			route.Provider.Name, targetUpstreamModelID, upstreamResp.StatusCode, requestLogValue(r, retryErr), requestLogValue(r, readErr))
		if readErr != nil {
			message := fmt.Sprintf("BYOK 重试失败，原始上游 HTTP %d 错误正文读取失败或超过 %d 字节，无法完整恢复", upstreamResp.StatusCode, maxOfficialErrorBodyBytes)
			restoreBody, _ = json.Marshal(map[string]any{"error": map[string]any{"message": message}})
			upstreamResp = &http.Response{
				StatusCode:    http.StatusBadGateway,
				Header:        http.Header{"Content-Type": {"application/json"}},
				ContentLength: int64(len(restoreBody)),
			}
		}
		upstreamResp.Body = io.NopCloser(bytes.NewReader(restoreBody))
	}

	// 当上游返回 413（或 400 请求体体积超限）时，被动剥离早期历史轮次的内联媒体并原地重试一次。
	if isPayloadTooLargeResponse(upstreamResp) {
		if strippedBody, strippedCount := tryStripHistoricalInlineMedia(upstreamBody); strippedCount > 0 {
			log.Printf("[ProxyServer] BYOK 上游返回 %d 请求体超限，已剥离 %d 处历史内联媒体 (%d -> %d bytes) 并重试 provider=%s model=%s",
				upstreamResp.StatusCode, strippedCount, len(upstreamBody), len(strippedBody), route.Provider.Name, targetUpstreamModelID)
			attemptRetry(strippedBody)
		}
	}

	// 当 Gemini / Vertex AI 上游返回 400 Invalid thought signature 时，自动清洗异源历史思考签名并原地重试一次。
	if route.Provider.Protocol == model.ProtocolGeminiGenerateContent && isInvalidThoughtSignatureResponse(upstreamResp) {
		if sanitizedBody, sanitizedTurns := s.thoughtSignatures.SanitizeOnError(sessionID, thoughtScopeKey, upstreamBody); sanitizedTurns > 0 {
			log.Printf("[ProxyServer] BYOK 上游返回 400 思考签名不兼容，已清洗 %d 个异源历史轮次并重试 provider=%s model=%s",
				sanitizedTurns, route.Provider.Name, targetUpstreamModelID)
			attemptRetry(sanitizedBody)
		}
	}

	// 当上游返回 400 / 422 且明确指认拒绝了某个可选参数（如 reasoning_effort / temperature 等）时，
	// 记录到缓存、自动剥离该参数并原地重试一次。
	if upstreamResp.StatusCode == http.StatusBadRequest || upstreamResp.StatusCode == http.StatusUnprocessableEntity {
		snippet, _ := io.ReadAll(io.LimitReader(upstreamResp.Body, 4096))
		prependResponseBody(upstreamResp, snippet)
		if strippedBody, strippedKeys := s.tryStripUnsupportedBYOKParams(route.Provider.ID, targetUpstreamModelID, upstreamBody, snippet); len(strippedKeys) > 0 {
			log.Printf("[ProxyServer] BYOK 上游拒绝可选参数 %v，自动剥离并重试 provider=%s model=%s",
				requestLogValue(r, strippedKeys), route.Provider.Name, targetUpstreamModelID)
			attemptRetry(strippedBody)
		}
	}
	return upstreamResp, upstreamBody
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

// emitDiagnostics 把转换诊断写入响应头。
func emitDiagnostics(w http.ResponseWriter, diag *model.DiagnosticCollector) {
	encoded := model.EncodeDiagnosticsHeader(diag.GetAll())
	if encoded != "" {
		w.Header().Set("X-Antigravity-Diagnostics", encoded)
	}
}
