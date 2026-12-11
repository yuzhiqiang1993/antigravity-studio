package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/sse"
)

func (p *byokPipeline) deliverConvertedNonStreamWithToolGuard(status int, body []byte, cloudCode bool) (int, *sse.SSEMetrics) {
	var previous *sse.SSEMetrics
	for attempt := 0; ; attempt++ {
		metrics := sse.ObserveNonStreamUsage(body, nil)
		metrics.AddPreviousUsage(previous)
		screened, err := p.screenNonStreamBody(body)
		if err != nil {
			return p.failNonStreamGuard(metrics, http.StatusBadGateway, "UPSTREAM_PROTOCOL", err)
		}
		if len(screened.rejectedCalls) == 0 || screened.hasAllowedCall {
			return p.finalizeNonStreamGuarded(status, cloudCode, screened.portable, metrics)
		}
		if attempt >= maxUnofferedToolCorrections || p.neutralReq == nil {
			err := fmt.Errorf("模型调用本轮未提供的工具 (%s)，已停止自动纠偏。", screened.rejectedCalls[0].Name)
			return p.failNonStreamGuard(metrics, http.StatusBadRequest, "UPSTREAM_PROTOCOL", err)
		}
		resp, err := p.sendUnofferedToolContinuation(&sse.ToolScreenOutcome{RejectedCalls: screened.rejectedCalls, EmittedText: screened.turnText})
		if err != nil {
			return p.failNonStreamGuard(metrics, http.StatusBadGateway, codec.ConversionFailureSource(err), err)
		}
		status = resp.StatusCode
		body, err = readLimitedBody(resp.Body, maxUpstreamBodyBytes)
		_ = resp.Body.Close()
		if err != nil {
			return p.failNonStreamGuard(metrics, http.StatusBadGateway, "UPSTREAM_TRANSPORT", err)
		}
		previous = metrics
	}
}

func (p *byokPipeline) failNonStreamGuard(metrics *sse.SSEMetrics, status int, source string, err error) (int, *sse.SSEMetrics) {
	if errors.Is(p.in.r.Context().Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		source, status = "REQUEST_CANCELLED", 499
	}
	p.markFailure(source, err)
	emitDiagnostics(p.in.w, p.diag)
	http.Error(p.in.w, err.Error(), status)
	metrics.ResponseError, metrics.UsageComplete = true, false
	return status, metrics
}

type nonStreamScreenResult struct {
	portable       []codec.NeutralChunk
	turnText       string
	hasAllowedCall bool
	rejectedCalls  []sse.ScreenedToolCall
}

func (p *byokPipeline) screenNonStreamBody(body []byte) (*nonStreamScreenResult, error) {
	chunks, err := decodeNonStreamForGuard(body, p.route.Provider.Protocol)
	if err != nil {
		return nil, fmt.Errorf("上游响应无法转换为客户端协议: %w", err)
	}
	res := &nonStreamScreenResult{portable: make([]codec.NeutralChunk, 0, len(chunks))}
	var turnText strings.Builder
	for _, chunk := range chunks {
		if chunk.Kind == codec.NeutralChunkError {
			return nil, fmt.Errorf("上游响应异常: %s", chunk.ErrMessage)
		}
		normalized, keep := codec.NormalizeChunkForDownstream(chunk, p.route.Provider.Protocol, p.downstream)
		if !keep {
			continue
		}
		switch normalized.Kind {
		case codec.NeutralChunkText:
			turnText.WriteString(normalized.Text)
		case codec.NeutralChunkToolCall:
			call := sse.ScreenedToolCall{
				ID: normalized.ToolID, Name: normalized.ToolName, Arguments: normalized.ArgsText, Index: normalized.ToolIndex,
			}
			if _, offered := p.offeredTools[call.Name]; p.offeredTools != nil && !offered {
				res.rejectedCalls = append(res.rejectedCalls, call)
				continue
			}
			res.hasAllowedCall = true
		}
		res.portable = append(res.portable, normalized)
	}
	res.turnText = turnText.String()
	return res, nil
}

func (p *byokPipeline) finalizeNonStreamGuarded(
	statusCode int,
	cloudCode bool,
	portable []codec.NeutralChunk,
	metrics *sse.SSEMetrics,
) (int, *sse.SSEMetrics) {
	replayObs := codec.NewHistoryReplayObserver()
	responsesObs := codec.NewResponsesReasoningObserver()
	for i, chunk := range portable {
		if chunk.Kind == codec.NeutralChunkCompleted {
			portable[i].Usage = metrics.UpstreamUsage
		}
		replayObs.Observe(chunk)
		responsesObs.Observe(chunk)
		if chunk.Kind == codec.NeutralChunkMetadata && chunk.ModelID != "" {
			p.onResponseModel(chunk.ModelID)
		}
	}
	converted, _, encErr := sse.EncodeNeutralNonStream(portable, p.downstream, cloudCode, p.in.requestedModelID)
	if encErr != nil {
		return p.failNonStreamGuard(metrics, http.StatusBadGateway, "STUDIO_ADAPTER", encErr)
	}
	metrics.HistoryReplay = replayObs.Receipt()
	metrics.ResponsesReasoning = responsesObs.Bundles()
	if writeJSONPayloadWithDiagnostics(p.in.w, statusCode, converted, p.diag, p.markFailure) {
		p.storeSuccessReplayState(metrics)
	}
	return statusCode, metrics
}

func decodeNonStreamForGuard(body []byte, protocol string) ([]codec.NeutralChunk, error) {
	adapter, ok := codec.LookupProtocolAdapter(protocol)
	if !ok {
		return nil, fmt.Errorf("暂不支持的 Provider 协议: %s", protocol)
	}
	return adapter.DecodeResponse(body)
}

const maxUnofferedToolCorrections = 2

func (p *byokPipeline) applyStabilityAndReplay(neutralReq *codec.NeutralRequest) {
	if neutralReq == nil {
		return
	}
	protocol := p.route.Provider.Protocol
	if protocol != model.ProtocolOpenAIChatCompletions && protocol != model.ProtocolOpenAIResponses {
		return
	}
	officialOpenAI := isOfficialOpenAIProvider(p.route.Provider)
	neutralReq.OfficialOpenAI = officialOpenAI
	neutralReq.PreferDeveloperRole = officialOpenAI
	if p.in.isAuxTask {
		return
	}
	neutralReq.PromptCacheKey = providerPromptCacheKey(p.route.Provider.ID, p.exec.TargetUpstreamModelID)
	if neutralReq.ToolChoice != nil && neutralReq.ToolChoice.Mode == codec.NeutralToolChoiceNone {
		p.offeredTools = map[string]struct{}{}
		p.neutralReq = neutralReq
	}
	sessionID := p.in.prepared.sessionID
	if sessionID == "" {
		return
	}
	if p.route.Provider.Protocol == model.ProtocolOpenAIResponses {
		p.server.responsesReasoning.Attach(neutralReq, p.replaySessionID, p.replayScope, p.reasoningGeneration)
	}

	catalogKey := codec.DigestShortHex(string(p.downstream), protocol, p.route.Provider.ID, p.route.Provider.BaseURL, p.exec.TargetUpstreamModelID)
	serverLimitsTools := officialOpenAI && p.route.Provider.Protocol == model.ProtocolOpenAIResponses
	p.promptDraft = p.server.promptStability.Apply(neutralReq, codec.PromptStabilityOptions{
		Generation:        p.promptGeneration,
		Enabled:           true,
		CatalogKey:        catalogKey,
		SessionID:         sessionID,
		ServerLimitsTools: serverLimitsTools,
		NormalizeToolJSON: true,
	})
	if p.promptDraft.OfferedTools != nil {
		p.offeredTools = p.promptDraft.OfferedTools
		p.neutralReq = neutralReq
	}
}

func (p *byokPipeline) deliverConvertedStreamWithToolGuard(upstreamResp *http.Response) (int, *sse.SSEMetrics) {
	cloudCode := codec.IsCloudCodeEnvelope(p.in.r.URL.Path)
	var httpStatus, failureStatus int
	ensureHeaders := func(status int) {
		if httpStatus != 0 {
			return
		}
		httpStatus = status
		p.in.w.Header().Del("Content-Length")
		sse.SetSSEHeaders(p.in.w)
		emitDiagnostics(p.in.w, p.diag)
		p.in.w.WriteHeader(status)
	}

	var recordedTTFT int64
	usageObserver := sse.NewStreamObserverWithStartTime(p.in.start, nil)
	usageObserver.SetContextCallback(p.server.newStreamContextCallback(p.in.reqID, true))
	usageObserver.SetActivityCallback(p.server.newStreamActivityCallback(p.in.reqID, true))

	curResp := upstreamResp
	var reuseEncoder codec.NeutralEncoder
	onChunk := p.server.newStreamChunkCallback(p.in.reqID, p.in.requestedModelID, p.in.start, true, &recordedTTFT)
	var metrics *sse.SSEMetrics
	var convertErr error

	for attempt := 0; ; attempt++ {
		var outcome *sse.ToolScreenOutcome
		hooks := sse.ConvertStreamHooks{
			OnChunk:            func(tokens int, first bool) { onChunk(tokens, first && recordedTTFT == 0) },
			AccumulatedUsage:   usageObserver.AccumulatedUsage,
			OnPayloadBytes:     usageObserver.FeedPayloadBytes,
			OnDoneMarker:       usageObserver.ObserveDoneMarker,
			OnTruncatedTail:    usageObserver.MarkTruncatedTail,
			OnModel:            []func(string){p.onResponseModel},
			OfferedTools:       p.offeredTools,
			ReuseEncoder:       reuseEncoder,
			DeferFinish:        p.offeredTools != nil && p.neutralReq != nil,
			OnBeforeFirstWrite: func() { ensureHeaders(curResp.StatusCode) },
			DeferErrorFrame: func(status int) bool {
				failureStatus = status
				return httpStatus == 0
			},
		}
		hooks.OnScreenOutcome = func(res sse.ToolScreenOutcome) { outcome = &res }

		metrics, convertErr = sse.ConvertStreamWithHooks(
			p.in.w,
			curResp.Body,
			p.route.Provider.Protocol, p.downstream, cloudCode, p.in.requestedModelID, p.in.start,
			hooks,
		)
		if attempt > 0 {
			_ = curResp.Body.Close()
		}
		if convertErr != nil || outcome == nil || len(outcome.RejectedCalls) == 0 {
			break
		}
		if attempt >= maxUnofferedToolCorrections {
			msg := fmt.Sprintf("模型多次调用本轮未提供的工具 (%s)，已停止自动纠偏。", outcome.RejectedCalls[0].Name)
			convertErr = codec.NewConversionFailure("UPSTREAM_PROTOCOL", errors.New(msg))
			failureStatus = http.StatusBadRequest
			if httpStatus != 0 {
				convertErr = p.emitGuardedStreamError(outcome.Encoder, convertErr, failureStatus)
			}
			break
		}

		reuseEncoder = outcome.Encoder
		nextResp, nextErr := p.sendUnofferedToolContinuation(outcome)
		if nextErr != nil {
			convertErr = nextErr
			if httpStatus != 0 && !errors.Is(p.in.r.Context().Err(), context.Canceled) && !errors.Is(nextErr, context.Canceled) {
				convertErr = p.emitGuardedStreamError(reuseEncoder, nextErr, byokStreamFailureStatus(nextErr, 0))
			}
			break
		}
		usageObserver.BeginContinuation()
		curResp = nextResp
	}

	if ctxErr := p.in.r.Context().Err(); ctxErr != nil && convertErr == nil {
		convertErr = ctxErr
	}
	if httpStatus == 0 {
		if convertErr == nil {
			ensureHeaders(curResp.StatusCode)
		} else {
			httpStatus = byokStreamFailureStatus(convertErr, failureStatus)
			if errors.Is(p.in.r.Context().Err(), context.Canceled) {
				httpStatus = 499
			}
			convertErr = p.writeBYOKStreamHTTPError(httpStatus, convertErr)
		}
	}
	if httpStatus != upstreamResp.StatusCode {
		p.onStatusCode(httpStatus)
	}
	streamMetrics := usageObserver.Finalize(time.Since(p.in.start).Milliseconds(), httpStatus)
	metrics = usageObserver.ApplyUsageWithSpeed(metrics, streamMetrics, convertErr == nil)
	if metrics != nil && metrics.FirstTokenMs == 0 && recordedTTFT > 0 {
		metrics.FirstTokenMs = recordedTTFT
	}
	if convertErr != nil {
		log.Printf("[ProxyServer] 下游协议编码失败 variant=%s: %v", p.route.VariantID, requestLogValue(p.in.r, convertErr))
		metrics.ResponseError = true
		source := codec.ConversionFailureSource(convertErr)
		if errors.Is(convertErr, context.Canceled) || errors.Is(p.in.r.Context().Err(), context.Canceled) {
			source = "REQUEST_CANCELLED"
		}
		p.markFailure(source, convertErr)
	} else {
		p.storeSuccessReplayState(metrics)
	}
	return httpStatus, metrics
}

func byokStreamFailureStatus(err error, reported int) int {
	if errors.Is(err, context.Canceled) {
		return 499
	}
	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() {
		return http.StatusGatewayTimeout
	}
	if reported >= 400 && reported <= 599 {
		return reported
	}
	return http.StatusBadGateway
}

func (p *byokPipeline) emitGuardedStreamError(enc codec.NeutralEncoder, cause error, status int) error {
	for _, frame := range enc.Encode(codec.NeutralChunk{Kind: codec.NeutralChunkError, ErrMessage: cause.Error(), ErrStatus: status}) {
		if _, err := io.WriteString(p.in.w, frame); err != nil {
			return codec.NewConversionFailure("DOWNSTREAM_TRANSPORT", err)
		}
	}
	if flusher, ok := p.in.w.(http.Flusher); ok {
		flusher.Flush()
	}
	return cause
}

func (p *byokPipeline) sendUnofferedToolContinuation(outcome *sse.ToolScreenOutcome) (*http.Response, error) {
	if p.neutralReq == nil || outcome == nil || len(outcome.RejectedCalls) == 0 {
		return nil, fmt.Errorf("缺少工具纠偏上下文")
	}
	var assistantBlocks []codec.NeutralContent
	if outcome.EmittedText != "" {
		assistantBlocks = append(assistantBlocks, codec.NeutralContent{Kind: codec.NeutralContentText, Text: outcome.EmittedText})
	}
	var toolMsgs []codec.NeutralMessage
	for idx, call := range outcome.RejectedCalls {
		callID := call.ID
		if callID == "" {
			callID = fmt.Sprintf("call_guard_%d_%d", len(p.neutralReq.Messages), idx)
		}
		assistantBlocks = append(assistantBlocks, codec.NeutralContent{
			Kind:       codec.NeutralContentToolCall,
			ToolCallID: callID,
			ToolName:   call.Name,
			Arguments:  call.Arguments,
		})
		errPayload := fmt.Sprintf(`{"error":%q}`, fmt.Sprintf("Tool %s is not available at this step.", call.Name))
		toolMsgs = append(toolMsgs, codec.NeutralMessage{
			Role:       codec.NeutralRoleTool,
			ToolCallID: callID,
			Name:       call.Name,
			Contents: []codec.NeutralContent{{
				Kind:       codec.NeutralContentToolResult,
				ToolCallID: callID,
				ToolName:   call.Name,
				Text:       errPayload,
			}},
		})
	}
	p.neutralReq.Messages = append(p.neutralReq.Messages, codec.NeutralMessage{
		Role:     codec.NeutralRoleAssistant,
		Contents: assistantBlocks,
	})
	p.neutralReq.Messages = append(p.neutralReq.Messages, toolMsgs...)

	nextBody, err := codec.BuildUpstreamBody(p.route.Provider.Protocol, p.neutralReq, p.exec, p.diag)
	if err != nil {
		return nil, err
	}
	nextBody = p.server.stripCachedUnsupportedBYOKParams(p.route.Provider.ID, p.exec.TargetUpstreamModelID, nextBody)
	nextResp, sendErr := p.doSendUpstream(nextBody)
	if sendErr != nil {
		source := "UPSTREAM_TRANSPORT"
		switch sendErr.kind {
		case upstreamErrRequestBuild:
			source = "STUDIO_PROXY"
		case upstreamErrDecompress:
			source = "UPSTREAM_PROTOCOL"
		}
		return nil, codec.NewConversionFailure(source, fmt.Errorf("工具纠偏续发失败: %w", sendErr))
	}
	if nextResp.StatusCode < 200 || nextResp.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(nextResp.Body, 2048))
		_ = nextResp.Body.Close()
		return nil, codec.NewConversionFailure("UPSTREAM_RESPONSE", fmt.Errorf("纠偏续发返回 HTTP %d: %s", nextResp.StatusCode, strings.TrimSpace(string(snippet))))
	}
	return nextResp, nil
}

func (p *byokPipeline) storeSuccessReplayState(metrics *sse.SSEMetrics) {
	if p == nil || p.server == nil || metrics == nil {
		return
	}
	if !metrics.ResponseError && p.in.r.Context().Err() == nil {
		p.promptDraft.Commit()
	}
	p.server.historyReplay.Store(p.replaySessionID, p.replayScope, metrics.HistoryReplay, p.replayGeneration)
	if p.route != nil && p.route.Provider.Protocol == model.ProtocolOpenAIResponses && len(metrics.ResponsesReasoning) > 0 {
		p.server.responsesReasoning.Store(p.replaySessionID, p.replayScope, metrics.ResponsesReasoning, p.reasoningGeneration)
	}
}
