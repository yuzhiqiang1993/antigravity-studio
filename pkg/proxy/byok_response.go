package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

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
				OnChunk:         p.server.newStreamChunkCallback(p.in.reqID, p.in.requestedModelID, p.in.start, true, &recordedTTFT),
				OnPayloadBytes:  usageObserver.FeedPayloadBytes,
				OnDoneMarker:    usageObserver.ObserveDoneMarker,
				OnTruncatedTail: usageObserver.MarkTruncatedTail,
				OnModel:         []func(string){p.onResponseModel},
			},
		)
		streamMetrics := usageObserver.Finalize(time.Since(p.in.start).Milliseconds(), upstreamResp.StatusCode)
		metrics = usageObserver.applyUsageWithSpeed(metrics, streamMetrics, convertErr == nil)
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
		var onContext func(int64)
		if p.server.inFlightRegistry != nil {
			onContext = func(ctxTokens int64) {
				p.server.inFlightRegistry.SetContextTokens(p.in.reqID, ctxTokens)
			}
		}
		metrics, streamErr := StreamSSEThroughWithHooks(p.in.w, streamSource, p.in.start, StreamSSEHooks{
			OnChunk:      p.server.newStreamChunkCallback(p.in.reqID, p.in.requestedModelID, p.in.start, true, &recordedTTFT),
			OnContext:    onContext,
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

// emitDiagnostics 把转换诊断写入响应头。
func emitDiagnostics(w http.ResponseWriter, diag *model.DiagnosticCollector) {
	encoded := model.EncodeDiagnosticsHeader(diag.GetAll())
	if encoded != "" {
		w.Header().Set("X-Antigravity-Diagnostics", encoded)
	}
}
