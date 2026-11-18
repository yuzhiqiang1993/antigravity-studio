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

// forwardBYOK 执行真实的 BYOK 上游转发，返回上游状态码与流式性能指标。
func (s *Server) forwardBYOK(
	w http.ResponseWriter, r *http.Request, bodyBytes []byte, requestedModelID string,
	stream bool, reqID, clientSource string, errorSource, errorMessage **string,
	start time.Time, prepared byokPrepared, observations ...byokObservation,
) (int, *SSEMetrics) {
	onResponseModel := func(modelID string) {
		for _, obs := range observations {
			if obs.onResponseModel != nil {
				obs.onResponseModel(modelID)
			}
		}
	}
	onResolved := func(route *BYOKRoute, exec *ResolvedExecution, upstreamModelID string) {
		for _, obs := range observations {
			if obs.onResolved != nil {
				obs.onResolved(route, exec, upstreamModelID)
			}
		}
	}
	markFailure := func(source string, err error) {
		if err == nil {
			return
		}
		message := err.Error()
		if errorSource != nil {
			*errorSource = &source
		}
		if errorMessage != nil {
			*errorMessage = &message
		}
	}
	cfg, route, wantsImageOutput := prepared.cfg, prepared.route, prepared.wantsImageOutput
	if route == nil {
		markFailure("STUDIO_PROXY", fmt.Errorf("模型未配置可用的 Provider 路由: %s", requestedModelID))
		http.Error(w, fmt.Sprintf("模型未配置可用的 Provider 路由: %s", requestedModelID), http.StatusNotFound)
		return http.StatusNotFound, nil
	}

	upstreamURL, err := BuildUpstreamURL(route.Provider, route.ProviderModelID, stream)
	if err != nil {
		log.Printf("[ProxyServer] Provider 上游地址组装失败: %v", requestLogValue(r, err))
		markFailure("STUDIO_PROXY", err)
		http.Error(w, "上游地址组装失败: "+err.Error(), http.StatusBadGateway)
		return http.StatusBadGateway, nil
	}

	// 诊断收集器：记录有损改写（参数清洗 / 预算钳位），
	// 最终按 ToolLossPolicy 门禁并在响应头回传
	// （1:1 对齐 CMP ConversionDiagnosticCollector + X-Antigravity-Diagnostics）
	diag := model.NewDiagnosticCollector()

	// 解析完整执行参数：推理档位映射 + 参数覆盖 + 受保护 extra_body 剔除
	// （1:1 对齐 Kotlin RouteResolver.buildResolvedRoute）
	if route.Variant == nil || route.Binding == nil {
		markFailure("STUDIO_PROXY", fmt.Errorf("路由上下文不完整，无法解析执行参数"))
		http.Error(w, "路由上下文不完整，无法解析执行参数", http.StatusInternalServerError)
		return http.StatusInternalServerError, nil
	}
	root := decodeJSONObject(bodyBytes)
	exec, err := ResolveExecution(cfg, route.Variant, extractParameterOverridesFromRoot(root, wantsImageOutput))
	if err != nil {
		log.Printf("[ProxyServer] 执行参数解析失败 variant=%s: %v", route.VariantID, requestLogValue(r, err))
		markFailure("STUDIO_PROXY", err)
		http.Error(w, "执行参数解析失败: "+err.Error(), http.StatusBadRequest)
		return http.StatusBadRequest, nil
	}

	onResolved(route, exec, exec.TargetUpstreamModelID)

	// 输入 Token 本地预检：超出模型声明上限时直接以 400 拒绝，
	// 避免上游返回难以归因的上下文超限错误
	// （1:1 对齐 Kotlin RouteResolver.validateInputTokenBudget）
	if budgetErr := ValidateInputTokenBudget(route.Provider, *route.Binding, root, exec.ExtraBody); budgetErr != nil {
		log.Printf("[ProxyServer] 输入 Token 预检拒绝 provider=%s: %v", route.Provider.Name, requestLogValue(r, budgetErr))
		markFailure("STUDIO_PROXY", budgetErr)
		http.Error(w, budgetErr.Error(), http.StatusBadRequest)
		return http.StatusBadRequest, nil
	}

	// 协议转换判定：上下游协议不同且已具备该方向实现时，走 Neutral 中转链路。
	// （1:1 对齐 CMP ByokForwardHandler：入站归一 -> Provider 适配 -> 下游编码）
	downstream := DetectDownstreamProtocol(r.URL.Path)
	convertProtocol := NeedsConversion(downstream, route.Provider.Protocol) &&
		CanConvert(downstream, route.Provider.Protocol)

	sessionID := prepared.sessionID
	releaseReplay, replayGeneration, replayErr := s.historyReplay.Acquire(r.Context(), sessionID)
	if replayErr != nil {
		status, source := http.StatusServiceUnavailable, "STUDIO_PROXY"
		if r.Context().Err() != nil {
			status, source = 499, "REQUEST_CANCELLED"
		}
		markFailure(source, replayErr)
		http.Error(w, replayErr.Error(), status)
		return status, nil
	}
	defer releaseReplay()
	scopeJSON, _ := json.Marshal(struct {
		Provider  model.Provider
		Execution *ResolvedExecution
	}{route.Provider, exec})
	replayScope := sha256.Sum256(scopeJSON)
	thoughtScopeKey := "byok:" + route.Provider.ID + ":" + exec.TargetUpstreamModelID
	var upstreamBody []byte
	imageIntent := false
	if convertProtocol {
		_, _ = s.thoughtSignatures.PrepareRequest(sessionID, thoughtScopeKey, nil)
		neutralReq, parseErr := ParseInboundRequestWithDiagnostics(bodyBytes, stream, diag, downstream)
		if parseErr != nil {
			log.Printf("[ProxyServer] 入站请求归一失败 variant=%s: %v", route.VariantID, requestLogValue(r, parseErr))
			markFailure("STUDIO_ADAPTER", parseErr)
			status := http.StatusBadRequest
			if json.Valid(bodyBytes) {
				status = http.StatusUnprocessableEntity
				diag.RecordError(model.DiagnosticUnsupportedInputContent, parseErr.Error(), route.Provider.Protocol)
				emitDiagnostics(w, diag)
			}
			http.Error(w, "请求格式无法转换为上游协议: "+parseErr.Error(), status)
			return status, nil
		}
		neutralReq.TargetModelID = exec.TargetUpstreamModelID
		if neutralReq.TargetModelID == "" {
			neutralReq.TargetModelID = route.ProviderModelID
		}
		neutralReq.Stream = stream
		if route.Provider.Protocol == model.ProtocolOpenAIChatCompletions {
			s.historyReplay.Allow(neutralReq, sessionID, replayScope)
		} else {
			s.historyReplay.Store(sessionID, replayScope, nil, replayGeneration)
		}

		// 生图意图：改写为 OpenAI /images/generations（仅 OpenAI Chat Provider 支持）
		if IsImageIntent(neutralReq) && route.Provider.Protocol == model.ProtocolOpenAIChatCompletions {
			if imageURL, urlErr := BuildOpenAIImageEndpoint(route.Provider); urlErr == nil {
				upstreamURL = imageURL
				imageIntent = true
			}
		}

		if imageIntent {
			upstreamBody, err = BuildOpenAIImageRequest(neutralReq, route.ProviderModelID)
		} else {
			upstreamBody, err = BuildUpstreamBody(route.Provider.Protocol, neutralReq, exec, diag)
			if err == nil && route.Provider.Protocol == model.ProtocolGeminiGenerateContent {
				upstreamBody, _ = s.thoughtSignatures.PrepareRequest(sessionID, thoughtScopeKey, upstreamBody)
			}
		}
		if err != nil {
			log.Printf("[ProxyServer] 上游请求体构造失败 variant=%s: %v", route.VariantID, requestLogValue(r, err))
			markFailure("STUDIO_ADAPTER", err)
			http.Error(w, "上游请求体构造失败: "+err.Error(), http.StatusBadGateway)
			return http.StatusBadGateway, nil
		}
	} else {
		s.historyReplay.Store(sessionID, replayScope, nil, replayGeneration)
		upstreamBody = s.buildBYOKPassthroughBody(bodyBytes, route, exec, diag, sessionID, thoughtScopeKey)
	}

	// 工具/参数丢失门禁：出现 ERROR 级诊断（STRICT 下任意诊断）时以 422 拒绝
	if policyErr := diag.CheckLossPolicy(model.ParseToolLossPolicy(
		r.Header.Get("X-Antigravity-Tool-Loss-Policy"))); policyErr != nil {
		log.Printf("[ProxyServer] 工具丢失门禁拒绝 variant=%s: %v", route.VariantID, requestLogValue(r, policyErr))
		markFailure("STUDIO_ADAPTER", policyErr)
		http.Error(w, policyErr.Error(), http.StatusUnprocessableEntity)
		return http.StatusUnprocessableEntity, nil
	}

	upstreamBody = s.stripCachedUnsupportedBYOKParams(route.Provider.ID, exec.TargetUpstreamModelID, upstreamBody)
	client := s.generationHTTPClient(nil)
	// 服务账号 JSON 鉴权：换取 access token，并把 Vertex 地址补全为项目级路径
	upstreamURL, googleToken, err := network.ResolveGoogleServiceAccountAuth(r.Context(), client, route.Provider, upstreamURL)
	if err != nil {
		log.Printf("[ProxyServer] Provider 服务账号鉴权失败 provider=%s: %v", route.Provider.Name, requestLogValue(r, err))
		markFailure("UPSTREAM_AUTH", err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return http.StatusBadGateway, nil
	}
	var resolvedNotified bool
	sendUpstream := func(bodyBytes []byte) (*http.Response, error, error) {
		req, reqErr := http.NewRequestWithContext(r.Context(), http.MethodPost, upstreamURL, bytes.NewReader(bodyBytes))
		if reqErr != nil {
			return nil, reqErr, nil
		}
		if !resolvedNotified {
			resolvedNotified = true
			onResolved(route, exec, outgoingModelID(bodyBytes, req.URL.Path))
		}
		return sendBYOKUpstreamRequest(client, r, req, route, stream, googleToken)
	}

	upstreamResp, reqOrDecodeErr, transportErr := sendUpstream(upstreamBody)
	if reqOrDecodeErr != nil && upstreamResp == nil && transportErr == nil {
		if strings.HasPrefix(reqOrDecodeErr.Error(), "上游响应解压失败:") {
			markFailure("UPSTREAM_PROTOCOL", reqOrDecodeErr)
			http.Error(w, reqOrDecodeErr.Error(), http.StatusBadGateway)
			return http.StatusBadGateway, nil
		}
		markFailure("STUDIO_PROXY", reqOrDecodeErr)
		http.Error(w, "无法创建上游请求: "+reqOrDecodeErr.Error(), http.StatusInternalServerError)
		return http.StatusInternalServerError, nil
	}
	if transportErr != nil {
		log.Printf("[ProxyServer] BYOK 上游请求失败 provider=%s: %v", route.Provider.Name, requestLogValue(r, transportErr))
		source, statusCode, message := "UPSTREAM_TRANSPORT", http.StatusBadGateway, "上游服务不可达: "+transportErr.Error()
		if r.Context().Err() == context.Canceled {
			source, statusCode, message = "REQUEST_CANCELLED", 499, "客户端取消了请求"
		}
		markFailure(source, errors.New(message))
		http.Error(w, message, statusCode)
		return statusCode, nil
	}

	upstreamResp, upstreamBody = s.executeBYOKWithRetries(
		r, upstreamResp, upstreamBody, route, exec.TargetUpstreamModelID, sessionID, thoughtScopeKey, sendUpstream,
	)
	defer upstreamResp.Body.Close()

	for _, obs := range observations {
		if obs.onStatusCode != nil {
			obs.onStatusCode(upstreamResp.StatusCode)
		}
	}
	if headerModel := sniffModelFromHeaders(upstreamResp.Header); headerModel != "" {
		onResponseModel(headerModel)
	}

	// 上游错误可诊断：把响应体片段写入日志（同时保留给下游透传）
	if upstreamResp.StatusCode >= 400 {
		snippet, _ := io.ReadAll(io.LimitReader(upstreamResp.Body, 4096))
		log.Printf("[ProxyServer] BYOK 上游错误 provider=%s model=%s status=%d body=%s",
			route.Provider.Name, exec.TargetUpstreamModelID, upstreamResp.StatusCode, requestLogValue(r, truncateForLog(snippet, 800)))
		if payload, ok := parseOfficialErrorPayload(snippet); ok && strings.TrimSpace(payload.Error.Message) != "" {
			markFailure("UPSTREAM_RESPONSE", errors.New(strings.TrimSpace(payload.Error.Message)))
		}
		prependResponseBody(upstreamResp, snippet)
	}

	// 回写上游响应头（剔除逐跳与长度相关头，避免流式截断）
	for k, vv := range upstreamResp.Header {
		if isHopByHopHeader(k) || strings.EqualFold(k, "Content-Length") {
			continue
		}
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}

	contentType := upstreamResp.Header.Get("Content-Type")
	isStreaming := strings.Contains(contentType, "event-stream")

	// 生图响应：解析 b64_json 后按下游协议编码为内联图片
	if imageIntent && upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 {
		return deliverBYOKImageResponse(w, r, upstreamResp, downstream, requestedModelID, diag, onResponseModel, markFailure)
	}

	// 协议转换回写：上游响应先解码为中立分片，再按客户端协议编码。
	// 仅在上游 2xx 时转换；错误响应保持原样透传，便于客户端看到上游原始报错。
	if convertProtocol && upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 {
		return s.deliverBYOKConvertedResponse(
			w, r, upstreamResp, route, downstream, requestedModelID, reqID, sessionID,
			replayScope, replayGeneration, start, isStreaming, diag, onResponseModel, markFailure,
		)
	}

	needsCloudCodeWrap := route.Provider.Protocol == model.ProtocolGeminiGenerateContent &&
		IsCloudCodeEnvelope(r.URL.Path) &&
		upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300
	if needsCloudCodeWrap {
		w.Header().Del("Content-Length")
	}
	emitDiagnostics(w, diag)
	w.WriteHeader(upstreamResp.StatusCode)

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
		if s.inFlightRegistry != nil {
			onContext = func(ctxTokens int64) {
				s.inFlightRegistry.SetContextTokens(reqID, ctxTokens)
			}
		}
		metrics, streamErr := StreamSSEThroughWithHooks(w, streamSource, start, StreamSSEHooks{
			OnChunk:    s.newStreamChunkCallback(reqID, requestedModelID, start, true, &recordedTTFT),
			OnContext:  onContext,
			OnActivity: s.newStreamActivityCallback(reqID, true),
			OnModel:    []func(string){onResponseModel},
		})
		if metrics != nil && metrics.FirstTokenMs == 0 && recordedTTFT > 0 {
			metrics.FirstTokenMs = recordedTTFT
		}
		if upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 && metrics != nil {
			s.thoughtSignatures.RecordIssued(thoughtScopeKey, metrics.ThoughtSignatures)
		}
		if !(upstreamResp.StatusCode >= 400 && errors.Is(streamErr, errIncompleteSSE)) {
			markFailure(responseBody.errorSource(streamErr), streamErr)
		}
		return upstreamResp.StatusCode, metrics
	}

	metrics, copyErr := copyResponseWithUsageObservation(w, streamSource, onResponseModel)
	if upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 && metrics != nil {
		s.thoughtSignatures.RecordIssued(thoughtScopeKey, metrics.ThoughtSignatures)
	}
	markFailure(responseBody.errorSource(copyErr), copyErr)
	if metrics.ResponseError {
		markFailure("UPSTREAM_RESPONSE", fmt.Errorf("上游响应包含错误"))
	}
	return upstreamResp.StatusCode, metrics
}

func sendBYOKUpstreamRequest(
	client *http.Client, r, req *http.Request, route *BYOKRoute, stream bool, googleToken string,
) (*http.Response, error, error) {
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
		return nil, nil, doErr
	}
	encoding := strings.ToLower(strings.TrimSpace(strings.Join(resp.Header.Values("Content-Encoding"), ",")))
	switch encoding {
	case "", "identity":
	case "gzip", "x-gzip":
		decoded, gzErr := gzip.NewReader(resp.Body)
		if gzErr != nil {
			_ = resp.Body.Close()
			return nil, fmt.Errorf("上游响应解压失败: %w", gzErr), nil
		}
		origBody := resp.Body
		resp.Body = &gzipReadCloser{Reader: decoded, underlying: origBody}
		resp.Uncompressed = true
		resp.ContentLength = -1
		resp.Header.Del("Content-Length")
	default:
		_ = resp.Body.Close()
		return nil, fmt.Errorf("上游响应解压失败: 不支持的上游 Content-Encoding: %s", encoding), nil
	}
	// 解析与转码后回写的是明文，绝不能保留上游压缩标记。
	resp.Header.Del("Content-Encoding")
	return resp, nil, nil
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
	sendUpstream func([]byte) (*http.Response, error, error),
) (*http.Response, []byte) {
	attemptRetry := func(nextBody []byte) {
		// 有界保存错误正文供失败回退；必须先释放旧连接，再发送重试请求。
		restoreBody, readErr := readLimitedBody(upstreamResp.Body, maxOfficialErrorBodyBytes)
		_ = upstreamResp.Body.Close()
		retryResp, retryReqErr, retryTransportErr := sendUpstream(nextBody)
		if retryReqErr == nil && retryTransportErr == nil && retryResp != nil {
			upstreamResp = retryResp
			upstreamBody = nextBody
			return
		}
		if retryResp != nil {
			_ = retryResp.Body.Close()
		}
		log.Printf("[ProxyServer] BYOK 重试失败 provider=%s model=%s status=%d request_error=%v transport_error=%v original_body_error=%v",
			route.Provider.Name, targetUpstreamModelID, upstreamResp.StatusCode, requestLogValue(r, retryReqErr), requestLogValue(r, retryTransportErr), requestLogValue(r, readErr))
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

func (s *Server) deliverBYOKConvertedResponse(
	w http.ResponseWriter, r *http.Request, upstreamResp *http.Response,
	route *BYOKRoute, downstream DownstreamProtocol, requestedModelID, reqID, sessionID string,
	replayScope [32]byte, replayGeneration uint64, start time.Time, isStreaming bool,
	diag *model.DiagnosticCollector, onResponseModel func(string), markFailure func(string, error),
) (int, *SSEMetrics) {
	cloudCode := IsCloudCodeEnvelope(r.URL.Path)
	if isStreaming {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		emitDiagnostics(w, diag)
		w.WriteHeader(upstreamResp.StatusCode)

		var recordedTTFT int64
		usageObserver := NewStreamObserverWithStartTime(start, nil)
		if s.inFlightRegistry != nil {
			usageObserver.onContext = func(ctxTokens int64) {
				s.inFlightRegistry.SetContextTokens(reqID, ctxTokens)
			}
			usageObserver.SetActivityCallback(s.newStreamActivityCallback(reqID, true))
		}
		metrics, convertErr := ConvertStreamWithStart(
			w,
			&replayResponseBody{Reader: io.TeeReader(upstreamResp.Body, usageObserver), Closer: upstreamResp.Body},
			route.Provider.Protocol, downstream, cloudCode, requestedModelID, start,
			s.newStreamChunkCallback(reqID, requestedModelID, start, true, &recordedTTFT),
			onResponseModel,
		)
		usageObserver.Finalize(time.Since(start).Milliseconds(), upstreamResp.StatusCode)
		metrics = usageObserver.applyUsage(metrics, convertErr == nil)
		if metrics != nil && metrics.FirstTokenMs == 0 && recordedTTFT > 0 {
			metrics.FirstTokenMs = recordedTTFT
		}
		if convertErr != nil {
			log.Printf("[ProxyServer] 下游协议编码失败 variant=%s: %v", route.VariantID, requestLogValue(r, convertErr))
			source := conversionFailureSource(convertErr)
			if r.Context().Err() == context.Canceled {
				source = "REQUEST_CANCELLED"
			}
			markFailure(source, convertErr)
		} else {
			s.historyReplay.Store(sessionID, replayScope, metrics.historyReplay, replayGeneration)
		}
		return upstreamResp.StatusCode, metrics
	}

	rawBody, readErr := readLimitedBody(upstreamResp.Body, maxUpstreamBodyBytes)
	if readErr != nil {
		log.Printf("[ProxyServer] 读取上游非流式响应失败 variant=%s: %v", route.VariantID, requestLogValue(r, readErr))
		source := "UPSTREAM_TRANSPORT"
		if r.Context().Err() == context.Canceled {
			source = "REQUEST_CANCELLED"
		}
		markFailure(source, readErr)
		emitDiagnostics(w, diag)
		http.Error(w, "读取上游响应失败", http.StatusBadGateway)
		return http.StatusBadGateway, nil
	}
	converted, metrics, convertErr := ConvertNonStream(rawBody, route.Provider.Protocol, downstream, cloudCode, requestedModelID, onResponseModel)
	metrics = observeNonStreamUsage(rawBody, metrics)
	if convertErr != nil {
		log.Printf("[ProxyServer] 非流式协议转换失败 variant=%s: %v", route.VariantID, requestLogValue(r, convertErr))
		markFailure(conversionFailureSource(convertErr), convertErr)
		emitDiagnostics(w, diag)
		http.Error(w, "上游响应无法转换为客户端协议: "+convertErr.Error(), http.StatusBadGateway)
		metrics.ResponseError = true
		metrics.UsageComplete = false
		return http.StatusBadGateway, metrics
	}
	if writeJSONPayloadWithDiagnostics(w, upstreamResp.StatusCode, converted, diag, markFailure) {
		s.historyReplay.Store(sessionID, replayScope, metrics.historyReplay, replayGeneration)
	}
	return upstreamResp.StatusCode, metrics
}

// decodeJSONObject 解析请求体为 JSON 对象；非对象或解析失败时返回 nil，
// 由调用方按"放行"处理（与 CMP 的失败即放行语义一致）。
func decodeJSONObject(body []byte) map[string]any {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil
	}
	return root
}

// emitDiagnostics 把转换诊断写入响应头
// （1:1 对齐 Kotlin ByokForwardHandler 的 X-Antigravity-Diagnostics 回写）。
func emitDiagnostics(w http.ResponseWriter, diag *model.DiagnosticCollector) {
	encoded := model.EncodeDiagnosticsHeader(diag.GetAll())
	if encoded != "" {
		w.Header().Set("X-Antigravity-Diagnostics", encoded)
	}
}
