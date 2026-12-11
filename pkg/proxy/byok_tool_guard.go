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
			return p.finalizeNonStreamGuarded(status, cloudCode, screened, metrics)
		}
		if attempt >= maxUnofferedToolCorrections || p.neutralReq == nil || len(p.neutralReq.Tools) == 0 {
			err := fmt.Errorf("模型调用本轮未提供的工具 (%s)，已停止自动纠偏。", screened.rejectedCalls[0].Name)
			return p.failNonStreamGuard(metrics, http.StatusBadGateway, "UPSTREAM_PROTOCOL", err)
		}
		resp, upstreamStatus, err := p.sendUnofferedToolContinuation(
			&sse.ToolScreenOutcome{RejectedCalls: screened.rejectedCalls, EmittedText: screened.turnText},
			false,
		)
		if err != nil {
			failStatus := byokStreamFailureStatus(err, upstreamStatus)
			return p.failNonStreamGuard(metrics, failStatus, codec.ConversionFailureSource(err), err)
		}
		status = resp.StatusCode
		body, err = readAndCloseLimitedBody(resp.Body, maxUpstreamBodyBytes)
		if err != nil {
			return p.failNonStreamGuard(metrics, http.StatusBadGateway, "UPSTREAM_TRANSPORT", err)
		}
		previous = metrics
	}
}

func readAndCloseLimitedBody(body io.ReadCloser, limit int64) ([]byte, error) {
	defer func() { _ = body.Close() }()
	return readLimitedBody(body, limit)
}

func (p *byokPipeline) failNonStreamGuard(metrics *sse.SSEMetrics, status int, source string, err error) (int, *sse.SSEMetrics) {
	if errors.Is(p.in.r.Context().Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		source, status = "REQUEST_CANCELLED", 499
	}
	p.onStatusCode(status)
	p.markFailure(source, err)
	emitDiagnostics(p.in.w, p.diag)
	http.Error(p.in.w, err.Error(), status)
	metrics.ResponseError, metrics.UsageComplete = true, false
	return status, metrics
}

type nonStreamScreenResult struct {
	portable           []codec.NeutralChunk
	turnText           string
	hasAllowedCall     bool
	rejectedCalls      []sse.ScreenedToolCall
	historyReplay      *codec.HistoryReplayReceipt
	responsesReasoning []codec.ResponsesReasoningBundle
}

func (p *byokPipeline) screenNonStreamBody(body []byte) (*nonStreamScreenResult, error) {
	chunks, err := decodeNonStreamForGuard(body, p.route.Provider.Protocol)
	if err != nil {
		return nil, fmt.Errorf("上游响应无法转换为客户端协议: %w", err)
	}
	res := &nonStreamScreenResult{portable: make([]codec.NeutralChunk, 0, len(chunks))}
	replayObs := codec.NewHistoryReplayObserver()
	responsesObs := codec.NewResponsesReasoningObserver()
	var pendingReasoning []codec.NeutralChunk
	nextToolIdx := make(map[int]int)
	var turnText strings.Builder
	for _, chunk := range chunks {
		if chunk.Kind == codec.NeutralChunkError {
			return nil, fmt.Errorf("上游响应异常: %s", chunk.ErrMessage)
		}
		if chunk.Kind == codec.NeutralChunkReasoningState {
			if len(pendingReasoning) <= 8 {
				pendingReasoning = append(pendingReasoning, chunk)
			}
			continue
		}
		if chunk.Kind == codec.NeutralChunkToolCall {
			if strings.TrimSpace(chunk.ToolName) == "" {
				pendingReasoning = nil
				continue
			}
			if _, offered := p.offeredTools[chunk.ToolName]; p.offeredTools != nil && !offered {
				res.rejectedCalls = append(res.rejectedCalls, sse.ScreenedToolCall{
					ID: chunk.ToolID, Name: chunk.ToolName, Arguments: chunk.ArgsText, Index: chunk.ToolIndex,
				})
				pendingReasoning = nil
				continue
			}
			for _, reasoning := range pendingReasoning {
				responsesObs.Observe(reasoning)
			}
			pendingReasoning = nil
			res.hasAllowedCall = true
			reindexed := nextToolIdx[chunk.Index]
			nextToolIdx[chunk.Index] = reindexed + 1
			chunk.ToolIndex = reindexed
		}
		// 先对未裁剪的合法分片执行回放与推理观测，再按下游协议裁剪，避免 Anthropic 下游丢失 HistoryReplay。
		replayObs.Observe(chunk)
		responsesObs.Observe(chunk)
		normalized, keep := codec.NormalizeChunkForDownstream(chunk, p.route.Provider.Protocol, p.downstream)
		if !keep {
			continue
		}
		if normalized.Kind == codec.NeutralChunkText {
			turnText.WriteString(normalized.Text)
		}
		res.portable = append(res.portable, normalized)
	}
	res.turnText = turnText.String()
	res.historyReplay = replayObs.Receipt()
	res.responsesReasoning = responsesObs.Bundles()
	return res, nil
}

func (p *byokPipeline) finalizeNonStreamGuarded(
	statusCode int,
	cloudCode bool,
	screened *nonStreamScreenResult,
	metrics *sse.SSEMetrics,
) (int, *sse.SSEMetrics) {
	portable := screened.portable
	for i, chunk := range portable {
		if chunk.Kind == codec.NeutralChunkCompleted {
			portable[i].Usage = metrics.UpstreamUsage
		}
		if chunk.Kind == codec.NeutralChunkMetadata && chunk.ModelID != "" {
			p.onResponseModel(chunk.ModelID)
		}
	}
	converted, _, encErr := sse.EncodeNeutralNonStream(portable, p.downstream, cloudCode, p.in.requestedModelID)
	if encErr != nil {
		return p.failNonStreamGuard(metrics, http.StatusBadGateway, "STUDIO_ADAPTER", encErr)
	}
	metrics.HistoryReplay = screened.historyReplay
	metrics.ResponsesReasoning = screened.responsesReasoning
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
	sessionID := p.in.prepared.sessionID
	neutralReq.PromptCacheKey = providerSessionPromptCacheKey(p.route.Provider.ID, p.exec.TargetUpstreamModelID, sessionID)
	if neutralReq.ToolChoice != nil && neutralReq.ToolChoice.Mode == codec.NeutralToolChoiceNone {
		p.offeredTools = map[string]struct{}{}
		p.neutralReq = neutralReq
	}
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
	defer func() {
		if curResp != nil && curResp != upstreamResp {
			sse.CloseReaderIfCloser(curResp.Body)
		}
	}()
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
			DeferFinish:        p.offeredTools != nil && p.neutralReq != nil && len(p.neutralReq.Tools) > 0,
			OnBeforeFirstWrite: func() { ensureHeaders(curResp.StatusCode) },
			DeferErrorFrame: func(status int) bool {
				failureStatus = status
				return httpStatus == 0
			},
			OnScreenOutcome: func(res sse.ToolScreenOutcome) { outcome = &res },
		}

		metrics, convertErr = sse.ConvertStreamWithHooks(
			p.in.w,
			curResp.Body,
			p.route.Provider.Protocol, p.downstream, cloudCode, p.in.requestedModelID, p.in.start,
			hooks,
		)
		// 已读到整流终帧时，上游可能仍未关闭连接。先释放这一轮，再决定是否续发。
		sse.CloseReaderIfCloser(curResp.Body)
		curResp.Body = nil
		if convertErr != nil || outcome == nil || len(outcome.RejectedCalls) == 0 {
			break
		}
		if attempt >= maxUnofferedToolCorrections {
			msg := fmt.Sprintf("模型多次调用本轮未提供的工具 (%s)，已停止自动纠偏。", outcome.RejectedCalls[0].Name)
			convertErr = codec.NewConversionFailure("UPSTREAM_PROTOCOL", errors.New(msg))
			failureStatus = http.StatusBadGateway
			if httpStatus != 0 {
				convertErr = p.emitGuardedStreamError(outcome.Encoder, convertErr, failureStatus)
			}
			break
		}

		reuseEncoder = outcome.Encoder
		nextResp, upstreamStatus, nextErr := p.sendUnofferedToolContinuation(outcome, true)
		if nextErr != nil {
			convertErr = nextErr
			if upstreamStatus >= 400 && upstreamStatus <= 599 {
				failureStatus = upstreamStatus
			}
			if httpStatus != 0 && !errors.Is(p.in.r.Context().Err(), context.Canceled) && !errors.Is(nextErr, context.Canceled) {
				convertErr = p.emitGuardedStreamError(reuseEncoder, nextErr, byokStreamFailureStatus(nextErr, failureStatus))
			}
			break
		}
		usageObserver.BeginContinuation()
		curResp = nextResp
	}

	return p.finalizeGuardedStream(upstreamResp.StatusCode, curResp.StatusCode, httpStatus, failureStatus, recordedTTFT, ensureHeaders, usageObserver, metrics, convertErr)
}

func (p *byokPipeline) finalizeGuardedStream(
	initialStatus, curStatus, httpStatus, failureStatus int,
	recordedTTFT int64,
	ensureHeaders func(int),
	usageObserver *sse.DefaultStreamObserver,
	metrics *sse.SSEMetrics,
	convertErr error,
) (int, *sse.SSEMetrics) {
	if ctxErr := p.in.r.Context().Err(); ctxErr != nil && convertErr == nil {
		convertErr = ctxErr
	}
	if httpStatus == 0 {
		if convertErr == nil {
			ensureHeaders(curStatus)
			httpStatus = curStatus
		} else {
			httpStatus = byokStreamFailureStatus(convertErr, failureStatus)
			if errors.Is(p.in.r.Context().Err(), context.Canceled) {
				httpStatus = 499
			}
			convertErr = p.writeBYOKStreamHTTPError(httpStatus, convertErr)
		}
	}
	if httpStatus != initialStatus {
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

func (p *byokPipeline) sendUnofferedToolContinuation(outcome *sse.ToolScreenOutcome, stream bool) (*http.Response, int, error) {
	if p.neutralReq == nil || len(p.neutralReq.Tools) == 0 || outcome == nil || len(outcome.RejectedCalls) == 0 {
		return nil, 0, codec.NewConversionFailure("UPSTREAM_PROTOCOL", fmt.Errorf("缺少工具纠偏上下文"))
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
	p.neutralReq.Stream = stream
	p.neutralReq.Messages = append(p.neutralReq.Messages, codec.NeutralMessage{
		Role:     codec.NeutralRoleAssistant,
		Contents: assistantBlocks,
	})
	p.neutralReq.Messages = append(p.neutralReq.Messages, toolMsgs...)

	nextBody, err := codec.BuildUpstreamBody(p.route.Provider.Protocol, p.neutralReq, p.exec, model.NewDiagnosticCollector())
	if err != nil {
		return nil, 0, err
	}
	nextBody = p.server.stripCachedUnsupportedBYOKParams(p.route.Provider.ID, p.exec.TargetUpstreamModelID, nextBody)
	nextResp, sendErr := p.doSendUpstreamWithStream(nextBody, stream)
	if sendErr != nil {
		source := "UPSTREAM_TRANSPORT"
		switch sendErr.kind {
		case upstreamErrRequestBuild:
			source = "STUDIO_PROXY"
		case upstreamErrDecompress:
			source = "UPSTREAM_PROTOCOL"
		}
		return nil, 0, codec.NewConversionFailure(source, fmt.Errorf("工具纠偏续发失败: %w", sendErr))
	}
	if nextResp.StatusCode < 200 || nextResp.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(nextResp.Body, 2048))
		_ = nextResp.Body.Close()
		return nil, nextResp.StatusCode, codec.NewConversionFailure("UPSTREAM_RESPONSE", fmt.Errorf("纠偏续发返回 HTTP %d: %s", nextResp.StatusCode, strings.TrimSpace(string(snippet))))
	}
	if stream && !strings.Contains(strings.ToLower(nextResp.Header.Get("Content-Type")), "text/event-stream") {
		ct := nextResp.Header.Get("Content-Type")
		_ = nextResp.Body.Close()
		return nil, 0, codec.NewConversionFailure("UPSTREAM_PROTOCOL", fmt.Errorf("纠偏续发未返回 SSE 流 (Content-Type=%q)", ct))
	}
	return nextResp, nextResp.StatusCode, nil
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
