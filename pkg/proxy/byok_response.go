package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
)

// 阶段 4：回写响应头、按生图/协议转换/直通分支交付流式或非流式响应。
func (p *byokPipeline) deliverResponse(upstreamResp *http.Response) {
	p.onStatusCode(upstreamResp.StatusCode)
	if headerModel := sniffModelFromHeaders(upstreamResp.Header); headerModel != "" {
		p.onResponseModel(headerModel)
	}
	if upstreamResp.StatusCode < 400 && len(p.result.diagnostics.RetryReasons) > 0 &&
		p.server != nil && p.server.inFlightRegistry != nil && p.in.reqID != "" {
		p.server.inFlightRegistry.SetLiveAction(p.in.reqID, "waiting", "", "", false)
	}

	// 上游错误可诊断：把响应体片段写入日志（同时保留给下游透传）
	if upstreamResp.StatusCode >= 400 {
		snippet, _ := io.ReadAll(io.LimitReader(upstreamResp.Body, maxUpstreamErrorPrefixBytes))
		log.Printf("[ProxyServer] BYOK 上游错误 provider=%s model=%s status=%d body=%s",
			p.route.Provider.Name, p.exec.TargetUpstreamModelID, upstreamResp.StatusCode, requestLogValue(p.in.r, truncateForLog(snippet, 800)))
		if payload, ok := parseOfficialErrorPayload(snippet); ok && strings.TrimSpace(payload.Error.Message) != "" {
			p.markFailure(model.ErrorSourceUpstreamResponse, errors.New(strings.TrimSpace(payload.Error.Message)))
		}
		if p.in.deferFailureWrite {
			if p.result.errorSource == nil {
				msg := strings.TrimSpace(truncateForLog(snippet, 240))
				if msg == "" {
					msg = fmt.Sprintf("HTTP %d", upstreamResp.StatusCode)
				}
				p.markFailure(model.ErrorSourceUpstreamResponse, errors.New(msg))
			}
			p.result.statusCode = upstreamResp.StatusCode
			p.result.fallbackEligible = true
			return
		}
		prependResponseBody(upstreamResp, snippet)
	}

	isStreaming := isEventStreamContentType(upstreamResp.Header.Get(model.HeaderContentType))

	if p.imageIntent && upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 {
		p.result.statusCode, p.result.metrics = deliverBYOKImageResponse(
			p.in.w, p.in.r, upstreamResp, p.downstream, p.in.requestedModelID, p.diag, p.onResponseModel, p.markFailure,
		)
		return
	}

	// 仅在上游 2xx 时做协议转换；错误响应保持原样透传，便于客户端看到上游原始报错。
	if p.convertProtocol && upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 {
		isStreaming = sniffConvertedStreamMode(upstreamResp, isStreaming)
		p.result.statusCode, p.result.metrics = p.deliverConvertedResponse(upstreamResp, isStreaming)
		return
	}

	p.deliverPassthroughResponse(upstreamResp, isStreaming)
}

func isEventStreamContentType(headerValue string) bool {
	if mediaType, _, err := mime.ParseMediaType(headerValue); err == nil && mediaType != "" {
		return strings.EqualFold(mediaType, model.ContentTypeEventStream)
	}
	return strings.Contains(strings.ToLower(headerValue), "event-stream")
}

// sniffConvertedStreamMode 在协议转换路径上做有界前导字节嗅探，兼容错误标注 Content-Type 的上游响应。
// 读到首个决定性字节或单次 Read 即返回，不阻塞慢流式响应，并把已读字节无损放回 Body。
func sniffConvertedStreamMode(resp *http.Response, headerIsStream bool) bool {
	if resp == nil || resp.Body == nil {
		return headerIsStream
	}
	const maxSniffBytes = 256
	var peeked []byte
	buf := make([]byte, maxSniffBytes)
	for len(peeked) < maxSniffBytes {
		n, err := resp.Body.Read(buf[:maxSniffBytes-len(peeked)])
		if n > 0 {
			peeked = append(peeked, buf[:n]...)
			if decided, ok := classifySniffedStreamPrefix(peeked); ok {
				prependResponseBody(resp, peeked)
				return decided
			}
			// 读到首行换行符或单次大块仍未决定时不再继续阻塞等待慢流。
			if bytes.IndexByte(peeked, '\n') >= 0 || len(peeked) >= 32 {
				break
			}
		}
		if err != nil {
			break
		}
	}
	if len(peeked) > 0 {
		prependResponseBody(resp, peeked)
	}
	return headerIsStream
}

func classifySniffedStreamPrefix(raw []byte) (isStream bool, decided bool) {
	trimmed := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	trimmed = bytes.TrimLeft(trimmed, " \t\r\n")
	if len(trimmed) == 0 {
		return false, false
	}
	switch trimmed[0] {
	case '{', '[':
		return false, true
	case ':':
		return true, true
	}
	lower := bytes.ToLower(trimmed)
	for _, prefix := range [][]byte{[]byte("data:"), []byte("event:"), []byte("id:"), []byte("retry:")} {
		if bytes.HasPrefix(lower, prefix) {
			return true, true
		}
		if len(lower) < len(prefix) && bytes.HasPrefix(prefix, lower) {
			return false, false
		}
	}
	return false, false
}

var upstreamRepresentationHeaders = []string{
	model.HeaderCacheControl,
	"ETag",
	model.HeaderLastModified,
	"Content-Disposition",
	"Content-Range",
	model.HeaderContentEncoding,
	model.HeaderContentLength,
	"Content-MD5",
	"Expires",
	"Pragma",
	model.HeaderXAccelBuffering,
}

func isUpstreamRepresentationHeader(key string) bool {
	switch strings.ToLower(key) {
	case "cache-control", "etag", "last-modified", "content-disposition", "content-range",
		"content-encoding", "content-length", "content-md5", "expires", "pragma",
		"x-accel-buffering", "content-type":
		return true
	}
	return false
}

// copySafeUpstreamConversionHeaders 仅复制安全的非表示层上游头，避免上游实体/缓存头污染协议转换后的响应或错误体。
func copySafeUpstreamConversionHeaders(dst, src http.Header) {
	for k, vv := range src {
		if isHopByHopHeader(k) || isUpstreamRepresentationHeader(k) {
			continue
		}
		for _, v := range vv {
			dst.Add(k, v)
		}
	}
}

func (p *byokPipeline) deliverConvertedResponse(upstreamResp *http.Response, isStreaming bool) (int, *sse.SSEMetrics) {
	cloudCode := codec.IsCloudCodeEnvelope(p.in.r.URL.Path)
	if isStreaming {
		copySafeUpstreamConversionHeaders(p.in.w.Header(), upstreamResp.Header)
		return p.deliverConvertedStreamWithToolGuard(upstreamResp)
	}

	rawBody, readErr := readLimitedBody(upstreamResp.Body, maxUpstreamBodyBytes)
	if readErr != nil {
		log.Printf("[ProxyServer] 读取上游非流式响应失败 variant=%s: %v", p.route.VariantID, requestLogError(p.in.r, readErr))
		source, status := model.ErrorSourceUpstreamTransport, http.StatusBadGateway
		if errors.Is(readErr, context.Canceled) || errors.Is(p.in.r.Context().Err(), context.Canceled) {
			source, status = model.ErrorSourceRequestCancelled, model.StatusClientClosedRequest
		}
		p.markFailure(source, readErr)
		if status != upstreamResp.StatusCode {
			p.onStatusCode(status)
		}
		_ = p.writeBYOKStreamHTTPError(status, fmt.Errorf("读取上游响应失败: %w", readErr))
		return status, nil
	}
	if p.offeredTools != nil {
		copySafeUpstreamConversionHeaders(p.in.w.Header(), upstreamResp.Header)
		return p.deliverConvertedNonStreamWithToolGuard(upstreamResp.StatusCode, rawBody, cloudCode)
	}
	converted, metrics, convertErr := sse.ConvertNonStream(rawBody, p.route.Provider.Protocol, p.downstream, cloudCode, p.in.requestedModelID, p.onResponseModel)
	metrics = sse.ObserveNonStreamUsage(rawBody, metrics)
	if convertErr != nil {
		log.Printf("[ProxyServer] 非流式协议转换失败 variant=%s: %v", p.route.VariantID, requestLogError(p.in.r, convertErr))
		p.markFailure(codec.ConversionFailureSource(convertErr), convertErr)
		if http.StatusBadGateway != upstreamResp.StatusCode {
			p.onStatusCode(http.StatusBadGateway)
		}
		_ = p.writeBYOKStreamHTTPError(http.StatusBadGateway, fmt.Errorf("上游响应无法转换为客户端协议: %w", convertErr))
		if metrics == nil {
			metrics = &sse.SSEMetrics{}
		}
		metrics.ResponseError = true
		metrics.UsageComplete = false
		return http.StatusBadGateway, metrics
	}
	copySafeUpstreamConversionHeaders(p.in.w.Header(), upstreamResp.Header)
	if writeJSONPayloadWithDiagnostics(p.in.w, upstreamResp.StatusCode, converted, p.diag, p.markFailure) {
		p.storeSuccessReplayState(metrics)
	}
	return upstreamResp.StatusCode, metrics
}

func (p *byokPipeline) deliverPassthroughResponse(upstreamResp *http.Response, isStreaming bool) {
	copyUpstreamResponseHeaders(p.in.w.Header(), upstreamResp.Header)
	needsCloudCodeWrap := p.route.Provider.Protocol == model.ProtocolGeminiGenerateContent &&
		codec.IsCloudCodeEnvelope(p.in.r.URL.Path) &&
		upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300
	if needsCloudCodeWrap {
		p.in.w.Header().Del(model.HeaderContentLength)
	}
	if isStreaming {
		sse.SetSSEHeaders(p.in.w)
	}
	emitDiagnostics(p.in.w, p.diag)
	p.in.w.WriteHeader(upstreamResp.StatusCode)

	responseBody := &responseTransportReader{Reader: upstreamResp.Body}
	var streamSource io.Reader = responseBody
	var cloudCodeSSEReader *cloudCodeSSEWrapReader
	if needsCloudCodeWrap {
		if isStreaming {
			cloudCodeSSEReader = newCloudCodeSSEWrapReader(responseBody)
			streamSource = cloudCodeSSEReader
		} else {
			streamSource = newCloudCodeJSONWrapReader(responseBody)
		}
	}
	if isStreaming {
		var recordedTTFT int64
		metrics, streamErr := sse.StreamSSEThroughWithHooks(p.in.w, streamSource, p.in.start, sse.StreamSSEHooks{
			Buffers:      &p.server.streamBuffers,
			OnChunk:      p.server.newStreamChunkCallback(p.in.reqID, p.in.requestedModelID, p.in.start, true, &recordedTTFT),
			OnContext:    p.server.newStreamContextCallback(p.in.reqID, true),
			OnActivity:   p.server.newStreamActivityCallback(p.in.reqID, true),
			ExternalDone: cloudCodeSSEReader.SawDoneMarker,
			OnModel:      []func(string){p.onResponseModel},
		})
		if metrics != nil && metrics.FirstTokenMs == 0 && recordedTTFT > 0 {
			metrics.FirstTokenMs = recordedTTFT
		}
		if upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 && metrics != nil {
			p.server.thoughtSignatures.RecordIssued(p.thoughtScopeKey, metrics.ThoughtSignatures)
		}
		if !(upstreamResp.StatusCode >= 400 && errors.Is(streamErr, sse.ErrIncompleteSSE)) {
			p.markFailure(responseBody.errorSource(streamErr), streamErr)
		}
		p.result.statusCode = upstreamResp.StatusCode
		p.result.metrics = metrics
		return
	}

	metrics, copyErr := sse.CopyResponseWithUsageObservation(p.in.w, streamSource, p.onResponseModel)
	if upstreamResp.StatusCode >= 200 && upstreamResp.StatusCode < 300 && metrics != nil {
		p.server.thoughtSignatures.RecordIssued(p.thoughtScopeKey, metrics.ThoughtSignatures)
	}
	p.markFailure(responseBody.errorSource(copyErr), copyErr)
	if metrics.ResponseError {
		p.markFailure(model.ErrorSourceUpstreamResponse, fmt.Errorf("上游响应包含错误"))
	}
	p.result.statusCode = upstreamResp.StatusCode
	p.result.metrics = metrics
}

// 多个下游共用同一错误信封，协议未定义的字段不写入。
type gatewayErrorEnvelope struct {
	Error gatewayErrorDetail `json:"error"`
	Type  string             `json:"type,omitempty"`
}

type gatewayErrorDetail struct {
	Category string `json:"category,omitempty"`
	Code     int    `json:"code,omitempty"`
	Message  string `json:"message"`
	Status   string `json:"status,omitempty"`
	Type     string `json:"type,omitempty"`
}

// writeBYOKStreamHTTPError 仅在下游尚未收到响应头时使用普通协议错误体。
func (p *byokPipeline) writeBYOKStreamHTTPError(status int, cause error) error {
	if p.in.deferFailureWrite && status != model.StatusClientClosedRequest {
		p.result.fallbackEligible = true
		return cause
	}
	w := p.in.w
	for _, key := range upstreamRepresentationHeaders {
		w.Header().Del(key)
	}
	if status == model.StatusClientClosedRequest {
		w.Header().Del(model.HeaderContentType)
		emitDiagnostics(w, p.diag)
		w.WriteHeader(status)
		return cause
	}

	errMessage := http.StatusText(status)
	if cause != nil && strings.TrimSpace(cause.Error()) != "" {
		errMessage = cause.Error()
	}
	payload := gatewayErrorEnvelope{Error: gatewayErrorDetail{Message: errMessage}}
	switch p.downstream {
	case codec.DownstreamGemini:
		payload.Error.Code = status
		payload.Error.Status = byokStreamRPCStatus[status]
	case codec.DownstreamAnthropic:
		payload.Type = "error"
		payload.Error.Type = "api_error"
	default:
		payload.Error.Type = "upstream_error"
		payload.Error.Code = status
	}
	w.Header().Set(model.HeaderContentType, model.ContentTypeJSON)
	emitDiagnostics(w, p.diag)
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		return codec.NewConversionFailure(model.ErrorSourceDownstreamTransport, err)
	}
	return cause
}

var byokStreamRPCStatus = map[int]string{
	http.StatusBadRequest:         "INVALID_ARGUMENT",
	http.StatusUnauthorized:       "UNAUTHENTICATED",
	http.StatusForbidden:          "PERMISSION_DENIED",
	http.StatusTooManyRequests:    "RESOURCE_EXHAUSTED",
	http.StatusBadGateway:         "UNAVAILABLE",
	http.StatusServiceUnavailable: "UNAVAILABLE",
	http.StatusGatewayTimeout:     "DEADLINE_EXCEEDED",
}

func writeJSONPayloadWithDiagnostics(
	w http.ResponseWriter, statusCode int, payload []byte,
	diag *model.DiagnosticCollector, markFailure func(string, error),
) bool {
	w.Header().Set(model.HeaderContentType, model.ContentTypeJSON)
	w.Header().Del(model.HeaderContentLength)
	emitDiagnostics(w, diag)
	w.WriteHeader(statusCode)
	_, writeErr := w.Write(payload)
	markFailure(model.ErrorSourceDownstreamTransport, writeErr)
	return writeErr == nil
}

func deliverBYOKImageResponse(
	w http.ResponseWriter, r *http.Request, upstreamResp *http.Response,
	downstream codec.DownstreamProtocol, requestedModelID string, diag *model.DiagnosticCollector,
	onResponseModel func(string), markFailure func(string, error),
) (int, *sse.SSEMetrics) {
	rawBody, readErr := readLimitedBody(upstreamResp.Body, maxUpstreamBodyBytes)
	if readErr != nil {
		markFailure(model.ErrorSourceUpstreamTransport, readErr)
		emitDiagnostics(w, diag)
		w.WriteHeader(upstreamResp.StatusCode)
		return upstreamResp.StatusCode, nil
	}
	sse.ObserveResponseModel(rawBody, onResponseModel)
	chunks, decodeErr := codec.DecodeOpenAIImageResponse(rawBody)
	if decodeErr != nil {
		markFailure(model.ErrorSourceUpstreamProtocol, decodeErr)
		log.Printf("[ProxyServer] 生图响应解析失败: %v", requestLogError(r, decodeErr))
		copySafeUpstreamConversionHeaders(w.Header(), upstreamResp.Header)
		w.Header().Set(model.HeaderContentType, model.ContentTypeJSON)
		emitDiagnostics(w, diag)
		w.WriteHeader(upstreamResp.StatusCode)
		_, _ = w.Write(rawBody)
		return upstreamResp.StatusCode, nil
	}
	payload, metrics, encodeErr := sse.EncodeNeutralNonStream(
		chunks, downstream, codec.IsCloudCodeEnvelope(r.URL.Path), requestedModelID)
	metrics = sse.ObserveNonStreamUsage(rawBody, metrics)
	if encodeErr != nil {
		markFailure(model.ErrorSourceStudioAdapter, encodeErr)
		emitDiagnostics(w, diag)
		w.WriteHeader(upstreamResp.StatusCode)
		return upstreamResp.StatusCode, nil
	}
	copySafeUpstreamConversionHeaders(w.Header(), upstreamResp.Header)
	writeJSONPayloadWithDiagnostics(w, upstreamResp.StatusCode, payload, diag, markFailure)
	return upstreamResp.StatusCode, metrics
}

// emitDiagnostics 把转换诊断写入响应头。
func emitDiagnostics(w http.ResponseWriter, diag *model.DiagnosticCollector) {
	encoded := model.EncodeDiagnosticsHeader(diag.GetAll())
	if encoded != "" {
		w.Header().Set("X-Antigravity-Diagnostics", encoded)
	}
}
