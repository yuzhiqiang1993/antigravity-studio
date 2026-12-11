package sse

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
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
	OnChunk            func(tokens int, isFirst bool)
	OnPayloadBytes     func(payload []byte)
	OnDoneMarker       func()
	OnTruncatedTail    func()
	OnModel            []func(string)
	OfferedTools       map[string]struct{}
	ReuseEncoder       codec.NeutralEncoder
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
		return nil, codec.NewConversionFailure("UPSTREAM_PROTOCOL", fmt.Errorf("暂不支持的 Provider 协议: %s", providerProtocol))
	}
	if !codec.SupportsDownstream(downstream) {
		return nil, codec.NewConversionFailure("STUDIO_ADAPTER", fmt.Errorf("暂不支持的下游协议: %s", downstream))
	}
	flusher, _ := w.(http.Flusher)
	if hooks.OnBeforeFirstWrite == nil {
		SetSSEHeaders(w)
	}
	if start.IsZero() {
		start = time.Now()
	}
	encoder := hooks.ReuseEncoder
	if encoder == nil {
		encoder = codec.NewDownstreamEncoder(downstream, cloudCode, modelID)
	}
	c := conversionStream{
		w: w, flusher: flusher, body: body,
		providerProtocol: providerProtocol, downstream: downstream, start: start, hooks: hooks,
		adapter: adapter, encoder: encoder, decoder: adapter.NewDecoder(),
		metrics: &SSEMetrics{SpeedMetricsVersion: SpeedMetricsVersionGeneration}, replayObserver: codec.NewHistoryReplayObserver(),
		responsesObserver: codec.NewResponsesReasoningObserver(),
		screener:          newToolCallScreener(hooks.OfferedTools),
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
		nil,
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
	screenerFinishChunk                    *codec.NeutralChunk
	wroteAny                               bool
	deferredInitialKeepAlive               bool
	dataEvents, decodedEvents              int
	sawDone                                bool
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
		return c.metrics, codec.NewConversionFailure("DOWNSTREAM_TRANSPORT", c.downstreamWriteErr)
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
		return codec.NewConversionFailure("STUDIO_ADAPTER", failure)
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
		return codec.NewConversionFailure("DOWNSTREAM_TRANSPORT", c.downstreamWriteErr)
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
			_, failErr := c.failStream("UPSTREAM_PROTOCOL", protocolErr)
			return true, failErr
		}
		_, failErr := c.failStream("UPSTREAM_TRANSPORT", err)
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
		_, failErr := c.failStream("UPSTREAM_PROTOCOL", decodeErr)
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

// NormalizeUpstreamEvent 补齐 Anthropic 与 Responses 仅在 SSE event 字段声明的事件类型。
func NormalizeUpstreamEvent(providerProtocol, event string, payloadBytes []byte) []byte {
	if providerProtocol == model.ProtocolOpenAIResponses || providerProtocol == model.ProtocolAnthropicMessages {
		if (event == "" || event == "message") && !bytes.Contains(payloadBytes, []byte(`"error"`)) {
			return payloadBytes
		}
		var root map[string]json.RawMessage
		if json.Unmarshal(payloadBytes, &root) == nil && root != nil {
			hasType := hasNonNullJSONField(root, "type")
			hasError := hasNonNullJSONField(root, "error")
			// 显式非 null type 不覆盖；非 null 错误负载优先于 event 中的完成标记。
			if !hasType && (hasError || (event != "" && event != "message")) {
				if hasError {
					event = "error"
				}
				root["type"], _ = json.Marshal(event)
				payloadBytes, _ = json.Marshal(root)
			}
		}
	}
	return payloadBytes
}

func hasNonNullJSONField(root map[string]json.RawMessage, key string) bool {
	raw, ok := root[key]
	if !ok {
		return false
	}
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null"))
}

func (c *conversionStream) deliverChunk(chunk codec.NeutralChunk) error {
	if handled, err := c.screener.ObserveChunk(chunk); err != nil {
		_, failure := c.failStream("UPSTREAM_PROTOCOL", err)
		return failure
	} else if handled {
		return nil
	}
	c.replayObserver.Observe(chunk)
	c.responsesObserver.Observe(chunk)
	if c.screener != nil && chunk.Kind == codec.NeutralChunkCompleted {
		if chunk.FinishReason != nil {
			switch codec.NeutralFinishReason(chunk.FinishReason) {
			case "MAX_TOKENS", "SAFETY":
				// 全协议受限终帧保留可用正文、用量及此前已完成的合法工具，丢弃残缺/未提供工具且不启动纠偏。
				c.screener.dropTruncatedOrDisallowed()
			}
		}
		if c.screenerFinishChunk == nil {
			c.screenerFinishChunk = &chunk
		} else {
			usage := c.screenerFinishChunk.Usage.Merge(chunk.Usage)
			if chunk.FinishReason != nil {
				c.screenerFinishChunk = &chunk
			}
			c.screenerFinishChunk.Usage = usage
		}
		return nil
	}
	chunk, keep := codec.NormalizeChunkForDownstream(chunk, c.providerProtocol, c.downstream)
	if !keep {
		return nil
	}
	if chunk.Kind == codec.NeutralChunkError {
		_, err := c.failStreamWithChunk("UPSTREAM_PROTOCOL", fmt.Errorf("上游返回错误事件: %s", chunk.ErrMessage), chunk)
		return err
	}
	if chunk.Kind == codec.NeutralChunkMetadata && c.responseModelID == "" && chunk.ModelID != "" {
		c.responseModelID = chunk.ModelID
		NotifyResponseModel(c.responseModelID, c.hooks.OnModel)
	}
	c.observeOutput(chunk)
	return c.writeEncoded(c.encoder.Encode(chunk))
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
		return c.failStream("UPSTREAM_PROTOCOL", fmt.Errorf("上游 SSE 在收到 %s 协议终止事件前结束 (data_events=%d decoded_events=%d saw_done=%t)",
			c.providerProtocol, c.dataEvents, c.decodedEvents, c.sawDone))
	}
	if c.screener != nil {
		kept, rejected := c.screener.Resolve()
		for _, item := range kept {
			for _, reasoning := range item.prefixReasoning {
				c.responsesObserver.Observe(reasoning)
			}
			c.replayObserver.Observe(item.chunk)
			c.responsesObserver.Observe(item.chunk)
			c.observeOutput(item.chunk)
			if err := c.writeEncoded(c.encoder.Encode(item.chunk)); err != nil {
				return c.metrics, err
			}
		}
		if len(rejected) > 0 {
			if c.hooks.DeferFinish {
				if c.screener.textOverflow {
					return c.failStream("UPSTREAM_PROTOCOL", fmt.Errorf("工具纠偏需要的文本超过 %d 字节", maxGuardTextBytes))
				}
				if c.hooks.OnScreenOutcome != nil {
					c.hooks.OnScreenOutcome(ToolScreenOutcome{
						RejectedCalls: rejected,
						EmittedText:   c.screener.emittedText.String(),
						Encoder:       c.encoder,
					})
				}
				totalDuration := time.Since(c.start).Milliseconds()
				c.metrics.FirstTokenMs = c.firstTokenMs
				c.metrics.FirstTextMs = c.firstTextMs
				c.metrics.LastTokenMs = c.lastTokenMs
				c.metrics.GenerationDurationMs = totalDuration
				FillUsageMetrics(c.metrics, c.encoder.Usage(), c.outputChars, totalDuration)
				return c.metrics, nil
			}
			// 未启用纠偏续跑时也拦截未提供工具并回传明确错误。
			return c.failStream("UPSTREAM_PROTOCOL", fmt.Errorf("模型调用了本轮未提供的工具 (%s)", rejected[0].Name))
		}
		if c.hooks.AccumulatedUsage != nil {
			if usage := c.hooks.AccumulatedUsage(); usage != nil {
				if c.screenerFinishChunk == nil {
					c.screenerFinishChunk = &codec.NeutralChunk{Kind: codec.NeutralChunkCompleted}
				}
				c.screenerFinishChunk.Usage = usage
			}
		}
		if c.screenerFinishChunk != nil {
			c.replayObserver.Observe(*c.screenerFinishChunk)
			c.responsesObserver.Observe(*c.screenerFinishChunk)
			if err := c.writeEncoded(c.encoder.Encode(*c.screenerFinishChunk)); err != nil {
				return c.metrics, err
			}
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
	c.metrics.ResponsesReasoning = c.responsesObserver.Bundles()
	return c.metrics, nil
}

func (c *conversionStream) firstOutput(elapsed int64, tokens int) {
	c.sawFirst = true
	c.firstTokenMs = max(1, elapsed)
	if c.hooks.OnChunk != nil {
		c.hooks.OnChunk(tokens, true)
	}
}
