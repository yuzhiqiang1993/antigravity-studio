package sse

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
)

// ConvertNonStream 把上游非流式响应转换为下游协议响应体及 SSEMetrics。
func ConvertNonStream(
	body []byte,
	providerProtocol string,
	downstream codec.DownstreamProtocol,
	cloudCode bool,
	modelID string,
	onModel ...func(string),
) ([]byte, *SSEMetrics, error) {
	result, err := codec.ConvertNonStreamRaw(body, providerProtocol, downstream, cloudCode, modelID)
	if err != nil {
		return nil, nil, err
	}
	if result.ResponseModelID != "" {
		NotifyResponseModel(result.ResponseModelID, onModel)
	}
	metrics := &SSEMetrics{
		SpeedMetricsVersion: SpeedMetricsVersionGeneration,
		ResponseError:       result.ResponseError,
		HistoryReplay:       result.HistoryReplay,
		ResponsesReasoning:  result.ResponsesReasoning,
	}
	FillUsageMetrics(metrics, result.Usage, result.OutputChars, 0)
	return result.Payload, metrics, nil
}

// EncodeNeutralNonStream 把中立分片聚合后编码为下游非流式响应体及 SSEMetrics。
func EncodeNeutralNonStream(
	chunks []codec.NeutralChunk,
	downstream codec.DownstreamProtocol,
	cloudCode bool,
	modelID string,
) ([]byte, *SSEMetrics, error) {
	result, err := codec.EncodeNeutralNonStreamRaw(chunks, downstream, cloudCode, modelID)
	if err != nil {
		return nil, nil, err
	}
	metrics := &SSEMetrics{
		SpeedMetricsVersion: SpeedMetricsVersionGeneration,
		ResponseError:       result.ResponseError,
	}
	FillUsageMetrics(metrics, result.Usage, result.OutputChars, 0)
	return result.Payload, metrics, nil
}

// ConvertStream 把上游 SSE 流转换为下游协议 SSE 流。
func ConvertStream(
	w http.ResponseWriter,
	body io.Reader,
	providerProtocol string,
	downstream codec.DownstreamProtocol,
	cloudCode bool,
	modelID string,
	onChunk func(tokens int, isFirst bool),
	onModel ...func(string),
) (*SSEMetrics, error) {
	return ConvertStreamWithStart(w, body, providerProtocol, downstream, cloudCode, modelID, time.Time{}, onChunk, onModel...)
}

// ConvertStreamHooks 描述协议转换流期间的可选回调，允许上层复用单次 SSE 拆帧做实时观测，避免 TeeReader 二次解析。
type ConvertStreamHooks struct {
	GeminiJSONOnly     bool
	OnChunk            func(tokens int, isFirst bool)
	OnPayloadBytes     func(payload []byte)
	OnDoneMarker       func()
	OnTruncatedTail    func()
	OnModel            []func(string)
	OfferedTools       map[string]struct{}
	AccumulatedUsage   func() *codec.NeutralUsage
	DeferFinish        bool
	OnBeforeFirstWrite func()
	// DeferErrorFrame 允许交付层在响应尚未提交时接管错误，返回 true 时不写 SSE 错误帧。
	DeferErrorFrame func(status int) bool
	OnScreenOutcome func(ToolScreenOutcome)
}

// ConvertStreamWithStart 使用请求进入 handler 时的起点统计流式指标。
func ConvertStreamWithStart(
	w http.ResponseWriter,
	body io.Reader,
	providerProtocol string,
	downstream codec.DownstreamProtocol,
	cloudCode bool,
	modelID string,
	start time.Time,
	onChunk func(tokens int, isFirst bool),
	onModel ...func(string),
) (*SSEMetrics, error) {
	return ConvertStreamWithHooks(w, body, providerProtocol, downstream, cloudCode, modelID, start, ConvertStreamHooks{
		OnChunk: onChunk,
		OnModel: onModel,
	})
}

// ConvertStreamWithHooks 把上游 SSE 流转换为下游协议 SSE 流，并复用单次 SSE 拆帧向观测器投喂载荷。
func ConvertStreamWithHooks(
	w http.ResponseWriter,
	body io.Reader,
	providerProtocol string,
	downstream codec.DownstreamProtocol,
	cloudCode bool,
	modelID string,
	start time.Time,
	hooks ConvertStreamHooks,
) (*SSEMetrics, error) {
	adapter, ok := codec.LookupProtocolAdapter(providerProtocol)
	if !ok {
		return nil, codec.NewConversionFailure(model.ErrorSourceUpstreamProtocol, fmt.Errorf("暂不支持的 Provider 协议: %s", providerProtocol))
	}
	if !codec.SupportsDownstream(downstream) {
		return nil, codec.NewConversionFailure(model.ErrorSourceStudioAdapter, fmt.Errorf("暂不支持的下游协议: %s", downstream))
	}
	flusher, _ := w.(http.Flusher)
	if hooks.OnBeforeFirstWrite == nil {
		SetSSEHeaders(w)
	}
	if start.IsZero() {
		start = time.Now()
	}
	encoder := codec.NewDownstreamEncoder(downstream, cloudCode, modelID)
	if gemini, ok := encoder.(*codec.GeminiStreamEncoder); ok {
		gemini.JSONOnly = hooks.GeminiJSONOnly
	}
	c := conversionStream{
		w: w, flusher: flusher, body: body,
		providerProtocol: providerProtocol, downstream: downstream, start: start, hooks: hooks,
		adapter: adapter, encoder: encoder, decoder: adapter.NewDecoder(),
		metrics: &SSEMetrics{SpeedMetricsVersion: SpeedMetricsVersionGeneration}, replayObserver: codec.NewHistoryReplayObserver(),
		responsesObserver: codec.NewResponsesReasoningObserver(),
		screener:          newToolCallScreener(hooks.OfferedTools),
		candidateFinish:   make(map[int]string),
		candidateTools:    make(map[int]int),
		seenToolKeys:      make(map[[2]int]bool),
	}
	reader := bufio.NewReaderSize(body, 16*1024)

	pumpErr := pumpWithKeepAlive[sseEventReadResult](
		currentSSEKeepAliveInterval(),
		func(emit func(sseEventReadResult, bool) bool) {
			for {
				payload, event, done, completeBoundary, err := ReadSSEEventBounded(reader)
				hasNext := err == nil && completeBoundary && !done
				if !emit(sseEventReadResult{payload: payload, event: event, done: done, completeBoundary: completeBoundary, err: err}, hasNext) || !hasNext {
					return
				}
			}
		},
		c.keepAlive, c.consume,
		&c.flush,
	)
	if pumpErr != nil {
		return c.metrics, pumpErr
	}
	return c.finish()
}

type conversionStream struct {
	w                                      http.ResponseWriter
	flusher                                http.Flusher
	body                                   io.Reader
	providerProtocol                       string
	downstream                             codec.DownstreamProtocol
	start                                  time.Time
	hooks                                  ConvertStreamHooks
	adapter                                codec.ProtocolAdapter
	encoder                                codec.NeutralEncoder
	decoder                                codec.UpstreamDecoder
	metrics                                *SSEMetrics
	firstTokenMs, firstTextMs, lastTokenMs int64
	outputChars                            int
	sawFirst                               bool
	responseModelID                        string
	downstreamWriteErr                     error
	completed, failed                      bool
	replayObserver                         *codec.HistoryReplayObserver
	responsesObserver                      *codec.ResponsesReasoningObserver
	screener                               *toolCallScreener
	flush                                  pendingFlush
	draft                                  []codec.NeutralChunk
	draftBytes                             int
	wroteAny                               bool
	deferredInitialKeepAlive               bool
	dataEvents, decodedEvents              int
	sawDone                                bool
	hasNonEmptyText                        bool
	hasInlineData                          bool
	restricted                             bool
	candidateFinish                        map[int]string
	candidateTools                         map[int]int
	seenToolKeys                           map[[2]int]bool
}

func (c *conversionStream) writeFrames(frames []string) {
	hasNonEmpty := false
	for _, frame := range frames {
		if frame != "" {
			hasNonEmpty = true
			break
		}
	}
	if !hasNonEmpty {
		return
	}
	if !c.wroteAny {
		c.wroteAny = true
		if c.hooks.OnBeforeFirstWrite != nil {
			c.hooks.OnBeforeFirstWrite()
		}
	}
	for _, frame := range frames {
		if frame == "" || c.downstreamWriteErr != nil {
			continue
		}
		_, c.downstreamWriteErr = io.WriteString(c.w, frame)
	}
	if c.downstreamWriteErr == nil && c.flusher != nil {
		c.flusher.Flush()
	}
}

func (c *conversionStream) failStream(source string, err error) (*SSEMetrics, error) {
	return c.failStreamWithChunk(source, err, codec.NeutralChunk{
		Kind: codec.NeutralChunkError, ErrMessage: err.Error(), ErrStatus: http.StatusBadGateway,
	})
}

func (c *conversionStream) failStreamWithChunk(source string, err error, chunk codec.NeutralChunk) (*SSEMetrics, error) {
	c.metrics.ResponseError = true
	if !c.failed && c.downstreamWriteErr == nil && !errors.Is(err, context.Canceled) {
		c.failed = true
		if c.hooks.DeferErrorFrame == nil || !c.hooks.DeferErrorFrame(chunk.ErrStatus) {
			c.writeFrames(c.encoder.Encode(chunk))
		}
	}
	if c.downstreamWriteErr != nil {
		return c.metrics, codec.NewConversionFailure(model.ErrorSourceDownstreamTransport, c.downstreamWriteErr)
	}
	return c.metrics, codec.NewConversionFailure(source, err)
}

// writeEncoded 先检查编码器是否生成了错误帧，避免用错误帧提交尚未开始的响应。
func (c *conversionStream) writeEncoded(frames []string) error {
	var failure error
	if encoder, ok := c.encoder.(interface{ Failure() error }); ok {
		failure = encoder.Failure()
	}
	if failure == nil || c.hooks.DeferErrorFrame == nil || !c.hooks.DeferErrorFrame(http.StatusBadGateway) {
		c.writeFrames(frames)
	}
	if err := c.writeFailure(); err != nil {
		return err
	}
	if failure != nil {
		c.metrics.ResponseError = true
		return codec.NewConversionFailure(model.ErrorSourceStudioAdapter, failure)
	}
	return nil
}

func (c *conversionStream) keepAlive() error {
	// 首包尚未提交且配置了 DeferErrorFrame 时，跳过首次保活以给慢模型留出宽限，避免过早提交 HTTP 200 头。
	if !c.wroteAny && c.hooks.DeferErrorFrame != nil && !c.deferredInitialKeepAlive {
		c.deferredInitialKeepAlive = true
		return nil
	}
	c.writeFrames([]string{": keepalive\n\n"})
	return c.writeFailure()
}

func (c *conversionStream) writeFailure() error {
	if c.downstreamWriteErr != nil {
		CloseReaderIfCloser(c.body)
		return codec.NewConversionFailure(model.ErrorSourceDownstreamTransport, c.downstreamWriteErr)
	}
	return nil
}

func (c *conversionStream) consume(readRes sseEventReadResult) (bool, error) {
	payload, event, done, err := readRes.payload, readRes.event, readRes.done, readRes.err
	if err != nil {
		if errors.Is(err, io.EOF) {
			return true, nil
		}
		var protocolErr *SSEProtocolError
		if errors.As(err, &protocolErr) {
			_, failErr := c.failStream(model.ErrorSourceUpstreamProtocol, protocolErr)
			return true, failErr
		}
		_, failErr := c.failStream(model.ErrorSourceUpstreamTransport, err)
		return true, failErr
	}
	if !readRes.completeBoundary && !done && payload != "" && c.hooks.OnTruncatedTail != nil {
		c.hooks.OnTruncatedTail()
	}
	c.dataEvents++
	if done {
		c.sawDone = true
		c.completed = c.completed || c.adapter.StreamEnd(nil, nil, true) == codec.StreamEnded
		if c.hooks.OnDoneMarker != nil {
			c.hooks.OnDoneMarker()
		}
		return true, nil
	}
	if payload == "" {
		return false, nil
	}

	payloadBytes := NormalizeUpstreamEvent(c.providerProtocol, event, []byte(payload))
	if c.hooks.OnPayloadBytes != nil {
		c.hooks.OnPayloadBytes(payloadBytes)
	}
	chunks, decodeErr := c.decoder.Decode(payloadBytes)
	if decodeErr != nil {
		_, failErr := c.failStream(model.ErrorSourceUpstreamProtocol, decodeErr)
		return true, failErr
	}
	if len(chunks) > 0 {
		c.decodedEvents++
	}
	end := c.adapter.StreamEnd(payloadBytes, chunks, false)
	for _, chunk := range chunks {
		if err := c.deliverChunk(chunk); err != nil {
			return true, err
		}
	}
	c.completed = c.completed || end != codec.StreamContinues
	return end == codec.StreamEnded, nil
}

func (c *conversionStream) deliverChunk(chunk codec.NeutralChunk) error {
	// 先按原顺序绑定推理与工具。观察器立即执行整轮预算，筛选器不持有密文。
	c.responsesObserver.Observe(chunk)
	if handled, err := c.screener.ObserveChunk(chunk); err != nil {
		_, failure := c.failStream(model.ErrorSourceUpstreamProtocol, err)
		return failure
	} else if handled {
		return nil
	}
	c.replayObserver.Observe(chunk)
	chunk, keep := codec.NormalizeChunkForDownstream(chunk, c.providerProtocol, c.downstream)
	if !keep {
		return nil
	}
	if chunk.Kind == codec.NeutralChunkError {
		_, err := c.failStreamWithChunk(model.ErrorSourceUpstreamProtocol, fmt.Errorf("上游返回错误事件: %s", chunk.ErrMessage), chunk)
		return err
	}
	if chunk.Kind == codec.NeutralChunkMetadata && c.responseModelID == "" && chunk.ModelID != "" {
		c.responseModelID = chunk.ModelID
		NotifyResponseModel(c.responseModelID, c.hooks.OnModel)
	}
	c.trackDeliveryEvidence(chunk)
	if c.shouldBufferDraft(chunk) {
		// 仅给可纠偏流短前言或开头的纯空白留一个有界窗口，超时或超量后恢复正常增量交付。
		if len(c.draft) < 32 && len(chunk.Text) <= maxGuardTextBytes-c.draftBytes {
			if len(c.draft) == 0 && c.screener != nil && c.hooks.DeferFinish {
				c.flush = pendingFlush{deadline: time.After(100 * time.Millisecond), emit: c.flushDraft}
			}
			c.draft = append(c.draft, chunk)
			c.draftBytes += len(chunk.Text)
			return nil
		}
		if err := c.flushDraft(); err != nil {
			return err
		}
	} else if len(c.draft) > 0 && (c.screener == nil || !c.hooks.DeferFinish) {
		if err := c.flushDraft(); err != nil {
			return err
		}
	}
	c.observeOutput(chunk)
	return c.writeEncoded(c.encoder.Encode(chunk))
}

func (c *conversionStream) shouldBufferDraft(chunk codec.NeutralChunk) bool {
	if c.sawFirst {
		return false
	}
	if c.screener != nil && c.hooks.DeferFinish && (chunk.Kind == codec.NeutralChunkText || chunk.Kind == codec.NeutralChunkReasoning) {
		return true
	}
	return c.providerProtocol == model.ProtocolOpenAIChatCompletions &&
		chunk.Kind == codec.NeutralChunkText && !c.hasNonEmptyText && strings.TrimSpace(chunk.Text) == ""
}

func (c *conversionStream) trackDeliveryEvidence(chunk codec.NeutralChunk) {
	switch chunk.Kind {
	case codec.NeutralChunkText:
		if strings.TrimSpace(chunk.Text) != "" {
			c.hasNonEmptyText = true
		}
	case codec.NeutralChunkInlineData:
		if chunk.Data != "" {
			c.hasInlineData = true
		}
	case codec.NeutralChunkToolCall:
		if strings.TrimSpace(chunk.ToolName) != "" {
			if c.seenToolKeys == nil {
				c.seenToolKeys = make(map[[2]int]bool)
				c.candidateTools = make(map[int]int)
			}
			key := [2]int{chunk.Index, chunk.ToolIndex}
			if !c.seenToolKeys[key] {
				c.seenToolKeys[key] = true
				c.candidateTools[chunk.Index]++
			}
		}
	case codec.NeutralChunkCompleted:
		if chunk.FinishReason != nil {
			if c.candidateFinish == nil {
				c.candidateFinish = make(map[int]string)
			}
			reason := codec.NeutralFinishReason(chunk.FinishReason)
			if !codec.IsRestrictedFinishReason(&reason) {
				if prev, ok := c.candidateFinish[chunk.Index]; !ok || !codec.IsRestrictedFinishReason(&prev) {
					c.candidateFinish[chunk.Index] = reason
				}
			} else {
				c.candidateFinish[chunk.Index] = reason
				c.restricted = true
			}
		}
	}
}

func (c *conversionStream) validateDelivery() error {
	totalTools := 0
	hasStop := false
	for idx, reason := range c.candidateFinish {
		if reason == "TOOL_CALL" && c.candidateTools[idx] == 0 {
			return fmt.Errorf("上游声称返回工具调用，但未提供有效工具")
		}
		if reason == "STOP" {
			hasStop = true
		}
	}
	for _, count := range c.candidateTools {
		totalTools += count
	}
	if c.providerProtocol == model.ProtocolOpenAIChatCompletions && hasStop && !c.restricted &&
		!c.hasNonEmptyText && !c.hasInlineData && totalTools == 0 {
		return fmt.Errorf("上游正常结束但未返回任何可见内容或工具调用")
	}
	return nil
}

func (c *conversionStream) flushDraft() error {
	c.flush = pendingFlush{}
	for _, chunk := range c.draft {
		c.observeOutput(chunk)
		if err := c.writeEncoded(c.encoder.Encode(chunk)); err != nil {
			return err
		}
	}
	c.draft = nil
	return nil
}

func (c *conversionStream) observeOutput(chunk codec.NeutralChunk) {
	if chunk.Kind == codec.NeutralChunkText || chunk.Kind == codec.NeutralChunkReasoning {
		c.outputChars += utf8.RuneCountInString(chunk.Text)
		elapsed := time.Since(c.start).Milliseconds()
		if chunk.Kind == codec.NeutralChunkText && chunk.Text != "" && c.firstTextMs == 0 {
			c.firstTextMs = max(1, elapsed)
		}
		if !c.sawFirst && chunk.Text != "" {
			c.firstOutput(elapsed, codec.EstimateTokens(chunk.Text))
		} else if c.hooks.OnChunk != nil {
			c.hooks.OnChunk(codec.EstimateTokens(chunk.Text), false)
		}
		if chunk.Text != "" {
			c.lastTokenMs = max(elapsed, c.firstTokenMs)
		}
	}
	if chunk.Kind == codec.NeutralChunkToolCall && (chunk.ToolName != "" || chunk.ArgsText != "") {
		c.outputChars += utf8.RuneCountInString(chunk.ToolName) + utf8.RuneCountInString(chunk.ArgsText)
		elapsed := time.Since(c.start).Milliseconds()
		if !c.sawFirst {
			c.firstOutput(elapsed, max(1, (len(chunk.ToolName)+len(chunk.ArgsText))/3))
		} else if c.hooks.OnChunk != nil && len(chunk.ArgsText) > 0 {
			c.hooks.OnChunk(max(1, len(chunk.ArgsText)/3), false)
		}
		c.lastTokenMs = max(elapsed, c.firstTokenMs)
	}
}

func (c *conversionStream) finish() (*SSEMetrics, error) {
	if !c.completed {
		return c.failStream(model.ErrorSourceUpstreamProtocol, fmt.Errorf("上游 SSE 在收到 %s 协议终止事件前结束 (data_events=%d decoded_events=%d saw_done=%t)",
			c.providerProtocol, c.dataEvents, c.decodedEvents, c.sawDone))
	}
	if c.screener != nil {
		kept, rejected := c.screener.Resolve()
		if len(rejected) > 0 {
			// 已输出的正文或思考无法撤回，禁止再把另一轮的回答拼到当前流。
			if c.sawFirst || !c.hooks.DeferFinish || c.hooks.OnScreenOutcome == nil {
				return c.failStream(model.ErrorSourceUpstreamProtocol, fmt.Errorf("模型调用了本轮未提供的工具 (%s)", rejected[0].Name))
			}
			var text strings.Builder
			for _, chunk := range c.draft {
				if chunk.Kind == codec.NeutralChunkText {
					text.WriteString(chunk.Text)
				}
			}
			c.hooks.OnScreenOutcome(ToolScreenOutcome{RejectedCalls: rejected, DraftText: text.String(), Encoder: c.encoder})
			return c.metrics, nil
		}
		for _, item := range kept {
			if _, err := codec.ParseToolArgumentsObject(item.ArgsText); err != nil {
				return c.failStream(model.ErrorSourceUpstreamProtocol, fmt.Errorf("工具 %s 参数无效: %w", item.ToolName, err))
			}
			c.trackDeliveryEvidence(item)
		}
		finishChunks := c.screener.finishChunks(c.hooks.AccumulatedUsage)
		for _, chunk := range finishChunks {
			c.trackDeliveryEvidence(chunk)
		}
		if err := c.validateDelivery(); err != nil {
			return c.failStream(model.ErrorSourceUpstreamProtocol, err)
		}
		if err := c.flushDraft(); err != nil {
			return c.metrics, err
		}
		for _, item := range kept {
			c.replayObserver.Observe(item)
			c.observeOutput(item)
			if err := c.writeEncoded(c.encoder.Encode(item)); err != nil {
				return c.metrics, err
			}
		}
		for _, chunk := range finishChunks {
			if err := c.writeEncoded(c.encoder.Encode(chunk)); err != nil {
				return c.metrics, err
			}
		}
	} else {
		if err := c.validateDelivery(); err != nil {
			return c.failStream(model.ErrorSourceUpstreamProtocol, err)
		}
		if err := c.flushDraft(); err != nil {
			return c.metrics, err
		}
	}
	if err := c.writeEncoded(c.encoder.Finish()); err != nil {
		return c.metrics, err
	}
	totalDuration := time.Since(c.start).Milliseconds()
	c.metrics.FirstTokenMs = c.firstTokenMs
	c.metrics.FirstTextMs = c.firstTextMs
	c.metrics.LastTokenMs = c.lastTokenMs
	c.metrics.GenerationDurationMs = totalDuration
	FillUsageMetrics(c.metrics, c.encoder.Usage(), c.outputChars, totalDuration)
	if c.replayObserver != nil {
		c.metrics.HistoryReplay = c.replayObserver.Receipt()
	}
	c.metrics.ResponsesReasoning = c.responsesObserver.BundlesForTools(c.hooks.OfferedTools)
	return c.metrics, nil
}

func (c *conversionStream) firstOutput(elapsed int64, tokens int) {
	c.sawFirst = true
	c.firstTokenMs = max(1, elapsed)
	if c.hooks.OnChunk != nil {
		c.hooks.OnChunk(tokens, true)
	}
}
