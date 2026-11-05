package proxy

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 下游协议判定与协议转换编排。
//
// 1:1 对齐 CMP `ByokForwardHandler.forwardToByok`：
// 入站请求 → NeutralRequest → Provider 适配器 → 上游；
// 上游响应 → NeutralChunk → 下游编码器 → 客户端。

type conversionFailure struct {
	source string
	err    error
}

func (e *conversionFailure) Error() string { return e.err.Error() }
func (e *conversionFailure) Unwrap() error { return e.err }

func conversionFailureSource(err error) string {
	var failure *conversionFailure
	if errors.As(err, &failure) {
		return failure.source
	}
	return "STUDIO_ADAPTER"
}

// DownstreamProtocol 客户端侧协议。
type DownstreamProtocol string

const (
	// DownstreamRaw 未识别的协议，保持原始字节直通。
	DownstreamRaw DownstreamProtocol = "raw"
	// DownstreamGemini Antigravity / Gemini 原生协议（generateContent）。
	DownstreamGemini DownstreamProtocol = "gemini"
	// DownstreamOpenAIChat OpenAI Chat Completions 协议。
	DownstreamOpenAIChat DownstreamProtocol = "openai_chat"
	// DownstreamAnthropic Anthropic Messages 协议。
	DownstreamAnthropic DownstreamProtocol = "anthropic"
	// DownstreamOpenAIResponses OpenAI Responses 协议。
	DownstreamOpenAIResponses DownstreamProtocol = "openai_responses"
)

// DetectDownstreamProtocol 按请求路径判定客户端协议。
func DetectDownstreamProtocol(path string) DownstreamProtocol {
	lower := strings.ToLower(path)
	switch {
	case strings.Contains(lower, "/chat/completions"):
		return DownstreamOpenAIChat
	case strings.Contains(lower, "/responses"):
		return DownstreamOpenAIResponses
	case strings.Contains(lower, "/messages"):
		return DownstreamAnthropic
	case strings.Contains(lower, "generatecontent") || strings.Contains(lower, "v1internal"):
		return DownstreamGemini
	default:
		return DownstreamRaw
	}
}

// IsCloudCodeEnvelope 判定是否需要 Cloud Code 信封（/v1internal 路径）。
func IsCloudCodeEnvelope(path string) bool {
	return strings.Contains(strings.ToLower(path), "v1internal")
}

type upstreamDecoder interface {
	Decode(data []byte) ([]NeutralChunk, error)
}

type protocolAdapter struct {
	nativeDownstream    DownstreamProtocol
	buildUpstreamBody   func(*NeutralRequest, *ResolvedExecution, *model.DiagnosticCollector) ([]byte, error)
	newDecoder          func() upstreamDecoder
	decodeResponse      func([]byte) ([]NeutralChunk, error)
	streamCompleted     func([]byte, []NeutralChunk) bool
	doneMarkerCompletes bool
}

type openAIChunkDecoder struct{}

func (openAIChunkDecoder) Decode(data []byte) ([]NeutralChunk, error) {
	return DecodeOpenAIChatChunk(data)
}

type geminiChunkDecoder struct{}

func (geminiChunkDecoder) Decode(data []byte) ([]NeutralChunk, error) {
	return DecodeGeminiChunk(data)
}

// protocolAdapters 是静态协议能力表；新增协议只需在此登记适配能力。
var protocolAdapters = map[string]protocolAdapter{
	model.ProtocolOpenAIChatCompletions: {
		nativeDownstream:    DownstreamOpenAIChat,
		buildUpstreamBody:   BuildOpenAIChatRequestBody,
		newDecoder:          func() upstreamDecoder { return openAIChunkDecoder{} },
		decodeResponse:      DecodeOpenAIChatResponse,
		streamCompleted:     completedWithFinishReason,
		doneMarkerCompletes: true,
	},
	model.ProtocolAnthropicMessages: {
		nativeDownstream:  DownstreamAnthropic,
		buildUpstreamBody: BuildAnthropicRequestBody,
		newDecoder:        func() upstreamDecoder { return NewAnthropicStreamDecoder() },
		decodeResponse:    DecodeAnthropicResponse,
		streamCompleted:   completedByEventType("message_stop"),
	},
	model.ProtocolGeminiGenerateContent: {
		nativeDownstream: DownstreamGemini,
		buildUpstreamBody: func(req *NeutralRequest, exec *ResolvedExecution, _ *model.DiagnosticCollector) ([]byte, error) {
			return BuildGeminiRequestBody(req, exec)
		},
		newDecoder:          func() upstreamDecoder { return geminiChunkDecoder{} },
		decodeResponse:      DecodeGeminiResponse,
		streamCompleted:     completedWithFinishReason,
		doneMarkerCompletes: true,
	},
	model.ProtocolOpenAIResponses: {
		nativeDownstream:  DownstreamOpenAIResponses,
		buildUpstreamBody: BuildOpenAIResponsesRequestBody,
		newDecoder:        func() upstreamDecoder { return NewResponsesStreamDecoder() },
		decodeResponse:    DecodeResponsesResponse,
		streamCompleted:   completedByEventType("response.completed", "response.done"),
	},
}

func completedWithFinishReason(_ []byte, chunks []NeutralChunk) bool {
	for _, chunk := range chunks {
		if chunk.Kind == NeutralChunkCompleted && chunk.FinishReason != nil {
			return true
		}
	}
	return false
}

func completedByEventType(types ...string) func([]byte, []NeutralChunk) bool {
	return func(payload []byte, _ []NeutralChunk) bool {
		var event struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(payload, &event) != nil {
			return false
		}
		for _, eventType := range types {
			if event.Type == eventType {
				return true
			}
		}
		return false
	}
}

func supportsDownstream(downstream DownstreamProtocol) bool {
	switch downstream {
	case DownstreamGemini, DownstreamOpenAIChat, DownstreamAnthropic, DownstreamOpenAIResponses:
		return true
	default:
		return false
	}
}

// NeedsConversion 判定上下游协议是否不同（相同协议无需转换）。
func NeedsConversion(downstream DownstreamProtocol, providerProtocol string) bool {
	adapter, ok := protocolAdapters[providerProtocol]
	return ok && supportsDownstream(downstream) && downstream != adapter.nativeDownstream
}

// CanConvert 判定当前是否已具备该方向的转换实现。
func CanConvert(downstream DownstreamProtocol, providerProtocol string) bool {
	_, ok := protocolAdapters[providerProtocol]
	return ok && supportsDownstream(downstream)
}

// BuildUpstreamBody 按上游协议构造请求体。
func BuildUpstreamBody(protocol string, req *NeutralRequest, exec *ResolvedExecution, diag *model.DiagnosticCollector) ([]byte, error) {
	adapter, ok := protocolAdapters[protocol]
	if !ok {
		return nil, fmt.Errorf("暂不支持的 Provider 协议: %s", protocol)
	}
	// 原生同协议请求走直通；Neutral 路径只重放可移植历史，不能把旧模型的
	// 思考或签名冒充目标模型的原生推理状态。正文与工具轮次保持不变。
	portable := *req
	portable.Messages = make([]NeutralMessage, 0, len(req.Messages))
	stripped := false
	for _, message := range req.Messages {
		contents := make([]NeutralContent, 0, len(message.Contents))
		for _, content := range message.Contents {
			if content.Kind == NeutralContentThinking && !(content.replayable && protocol == model.ProtocolOpenAIChatCompletions) {
				stripped = true
				continue
			}
			contents = append(contents, content)
		}
		if len(contents) > 0 {
			message.Contents = contents
			portable.Messages = append(portable.Messages, message)
		}
	}
	if stripped {
		diag.RecordWarning(model.DiagnosticHistoryReasoningStripped, "跨协议续聊未重放旧模型的私有思考状态，正文和工具历史已保留", protocol)
	}
	return adapter.buildUpstreamBody(&portable, exec, diag)
}

// NewUpstreamDecoder 按上游协议创建解码器；未知协议不再回退为 OpenAI Chat。
func NewUpstreamDecoder(protocol string) upstreamDecoder {
	adapter, ok := protocolAdapters[protocol]
	if !ok {
		return nil
	}
	return adapter.newDecoder()
}

// NeutralEncoder 下游编码器统一接口。
type NeutralEncoder interface {
	Encode(chunk NeutralChunk) []string
	Finish() []string
	Usage() *NeutralUsage
}

// NewDownstreamEncoder 按下游协议创建编码器。
func NewDownstreamEncoder(downstream DownstreamProtocol, cloudCode bool, modelID string) NeutralEncoder {
	switch downstream {
	case DownstreamOpenAIChat:
		return NewOpenAIStreamEncoder(modelID)
	case DownstreamAnthropic:
		return NewAnthropicStreamEncoder(modelID)
	case DownstreamOpenAIResponses:
		return NewResponsesStreamEncoder(modelID)
	default:
		return NewGeminiStreamEncoder(cloudCode)
	}
}

var sseKeepAliveIntervalNs atomic.Int64

func init() {
	sseKeepAliveIntervalNs.Store(int64(15 * time.Second))
}

// SetSSEKeepAliveIntervalForTest 覆写 SSE 保活帧发送间隔，供测试使用。
func SetSSEKeepAliveIntervalForTest(d time.Duration) func() {
	prev := sseKeepAliveIntervalNs.Swap(int64(d))
	return func() {
		sseKeepAliveIntervalNs.Store(prev)
	}
}

func currentSSEKeepAliveInterval() time.Duration {
	ns := sseKeepAliveIntervalNs.Load()
	if ns <= 0 {
		return 15 * time.Second
	}
	return time.Duration(ns)
}

type sseEventReadResult struct {
	payload string
	event   string
	done    bool
	err     error
}

// ConvertStream 把上游 SSE 流转换为下游协议 SSE 流。
//
// onChunk 与既有字节直通保持一致的回调语义：tokens 为本次增量估算 Token 数，
// isFirst 标记首个可交付分片（用于 TTFT 打点）。
func ConvertStream(
	w http.ResponseWriter,
	body io.Reader,
	providerProtocol string,
	downstream DownstreamProtocol,
	cloudCode bool,
	modelID string,
	onChunk func(tokens int, isFirst bool),
	onModel ...func(string),
) (*SSEMetrics, error) {
	return ConvertStreamWithStart(w, body, providerProtocol, downstream, cloudCode, modelID, time.Time{}, onChunk, onModel...)
}

// ConvertStreamWithStart 使用请求进入 handler 时的起点统计流式指标。
func ConvertStreamWithStart(
	w http.ResponseWriter,
	body io.Reader,
	providerProtocol string,
	downstream DownstreamProtocol,
	cloudCode bool,
	modelID string,
	start time.Time,
	onChunk func(tokens int, isFirst bool),
	onModel ...func(string),
) (*SSEMetrics, error) {
	adapter, ok := protocolAdapters[providerProtocol]
	if !ok {
		return nil, &conversionFailure{source: "UPSTREAM_PROTOCOL", err: fmt.Errorf("暂不支持的 Provider 协议: %s", providerProtocol)}
	}
	if !supportsDownstream(downstream) {
		return nil, &conversionFailure{source: "STUDIO_ADAPTER", err: fmt.Errorf("暂不支持的下游协议: %s", downstream)}
	}
	flusher, _ := w.(http.Flusher)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	if start.IsZero() {
		start = time.Now()
	}
	encoder := NewDownstreamEncoder(downstream, cloudCode, modelID)
	decoder := adapter.newDecoder()
	reader := bufio.NewReaderSize(body, 16*1024)

	metrics := &SSEMetrics{SpeedMetricsVersion: 5}
	var firstTokenMs int64
	var firstTextMs int64
	var lastTokenMs int64
	var outputChars int
	sawFirst := false
	responseModelID := ""

	var downstreamWriteErr error
	writeFrames := func(frames []string) {
		for _, frame := range frames {
			if frame == "" || downstreamWriteErr != nil {
				continue
			}
			_, downstreamWriteErr = io.WriteString(w, frame)
		}
		if downstreamWriteErr == nil && flusher != nil {
			flusher.Flush()
		}
	}

	completed := false
	failed := false
	failStream := func(source string, err error) (*SSEMetrics, error) {
		metrics.ResponseError = true
		if !failed && downstreamWriteErr == nil && !errors.Is(err, context.Canceled) {
			failed = true
			writeFrames(encoder.Encode(NeutralChunk{Kind: NeutralChunkError, ErrMessage: err.Error(), ErrStatus: 502}))
		}
		if downstreamWriteErr != nil {
			return metrics, &conversionFailure{source: "DOWNSTREAM_TRANSPORT", err: downstreamWriteErr}
		}
		return metrics, &conversionFailure{source: source, err: err}
	}
	replayObserver := newHistoryReplayObserver()
	dataEvents, decodedEvents := 0, 0
	sawDone := false

	eventCh := make(chan sseEventReadResult)
	nextRead := make(chan struct{})
	stopRead := make(chan struct{})
	defer close(stopRead)
	go func() {
		defer close(eventCh)
		for {
			payload, event, done, err := readSSEEvent(reader)
			select {
			case eventCh <- sseEventReadResult{payload: payload, event: event, done: done, err: err}:
			case <-stopRead:
				return
			}
			if err != nil || done {
				return
			}
			select {
			case <-nextRead:
			case <-stopRead:
				return
			}
		}
	}()

	keepAliveInterval := currentSSEKeepAliveInterval()
	keepAliveTimer := time.NewTimer(keepAliveInterval)
	defer keepAliveTimer.Stop()

	for {
		var readRes sseEventReadResult
		var ok bool
		select {
		case readRes, ok = <-eventCh:
			if !keepAliveTimer.Stop() {
				select {
				case <-keepAliveTimer.C:
				default:
				}
			}
			keepAliveTimer.Reset(keepAliveInterval)
			if !ok {
				readRes.err = io.EOF
			}
		case <-keepAliveTimer.C:
			writeFrames([]string{": keepalive\n\n"})
			if downstreamWriteErr != nil {
				if closer, ok := body.(io.Closer); ok {
					_ = closer.Close()
				}
				return metrics, &conversionFailure{source: "DOWNSTREAM_TRANSPORT", err: downstreamWriteErr}
			}
			keepAliveTimer.Reset(keepAliveInterval)
			continue
		}

		payload, event, done, err := readRes.payload, readRes.event, readRes.done, readRes.err
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			var protocolErr *sseProtocolError
			if errors.As(err, &protocolErr) {
				return failStream("UPSTREAM_PROTOCOL", protocolErr)
			}
			return failStream("UPSTREAM_TRANSPORT", err)
		}
		dataEvents++
		if done {
			sawDone = true
			completed = completed || adapter.doneMarkerCompletes
			break
		}
		if payload == "" {
			select {
			case nextRead <- struct{}{}:
			case <-stopRead:
			}
			continue
		}

		payloadBytes := []byte(payload)
		if providerProtocol == model.ProtocolOpenAIResponses || providerProtocol == model.ProtocolAnthropicMessages {
			var root map[string]json.RawMessage
			if json.Unmarshal(payloadBytes, &root) == nil && root != nil {
				_, hasType := root["type"]
				_, hasError := root["error"]
				// 显式 type 不覆盖；错误负载优先于 event 中的完成标记。
				if !hasType && (hasError || (event != "" && event != "message")) {
					if hasError {
						event = "error"
					}
					root["type"], _ = json.Marshal(event)
					payloadBytes, _ = json.Marshal(root)
				}
			}
		}
		chunks, decodeErr := decoder.Decode(payloadBytes)
		if decodeErr != nil {
			return failStream("UPSTREAM_PROTOCOL", decodeErr)
		}
		if len(chunks) > 0 {
			decodedEvents++
		}
		if adapter.streamCompleted(payloadBytes, chunks) {
			completed = true
		}
		for _, chunk := range chunks {
			replayObserver.Observe(chunk)
			if chunk.Kind == NeutralChunkReasoning && downstream == DownstreamAnthropic && providerProtocol != model.ProtocolAnthropicMessages {
				// Anthropic thinking 必须有原生签名；省略不可回放的思考，
				// 不因此中断后续正文或工具调用，也不伪造签名。
				continue
			}
			if chunk.Kind == NeutralChunkReasoning && downstream == DownstreamGemini && providerProtocol != model.ProtocolGeminiGenerateContent {
				chunk.Signature = nil
			}
			if chunk.Kind == NeutralChunkError {
				metrics.ResponseError = true
				failed = true
			}
			if chunk.Kind == NeutralChunkMetadata && responseModelID == "" && chunk.ModelID != "" {
				responseModelID = chunk.ModelID
				notifyResponseModel(responseModelID, onModel)
			}
			if chunk.Kind == NeutralChunkText || chunk.Kind == NeutralChunkReasoning {
				outputChars += utf8.RuneCountInString(chunk.Text)
				elapsed := time.Since(start).Milliseconds()
				if chunk.Kind == NeutralChunkText && chunk.Text != "" && firstTextMs == 0 {
					firstTextMs = elapsed
					if firstTextMs <= 0 {
						firstTextMs = 1
					}
				}
				if !sawFirst && chunk.Text != "" {
					sawFirst = true
					firstTokenMs = elapsed
					if firstTokenMs <= 0 {
						firstTokenMs = 1
					}
					if onChunk != nil {
						onChunk(estimateTokens(chunk.Text), true)
					}
				} else if onChunk != nil {
					onChunk(estimateTokens(chunk.Text), false)
				}
				if chunk.Text != "" {
					lastTokenMs = max(elapsed, firstTokenMs)
				}
			}
			if chunk.Kind == NeutralChunkToolCall && (chunk.ToolName != "" || chunk.ArgsText != "") {
				outputChars += utf8.RuneCountInString(chunk.ToolName) + utf8.RuneCountInString(chunk.ArgsText)
				elapsed := time.Since(start).Milliseconds()
				if !sawFirst {
					sawFirst = true
					firstTokenMs = elapsed
					if firstTokenMs <= 0 {
						firstTokenMs = 1
					}
					if onChunk != nil {
						tokens := max(1, (len(chunk.ToolName)+len(chunk.ArgsText))/3)
						onChunk(tokens, true)
					}
				} else if onChunk != nil && len(chunk.ArgsText) > 0 {
					onChunk(max(1, len(chunk.ArgsText)/3), false)
				}
				lastTokenMs = max(elapsed, firstTokenMs)
			}
			writeFrames(encoder.Encode(chunk))
			if downstreamWriteErr != nil {
				return metrics, &conversionFailure{source: "DOWNSTREAM_TRANSPORT", err: downstreamWriteErr}
			}
			if errored, ok := encoder.(interface{ Failure() error }); ok && chunk.Kind != NeutralChunkError && errored.Failure() != nil {
				metrics.ResponseError = true
				return metrics, &conversionFailure{source: "STUDIO_ADAPTER", err: errored.Failure()}
			}
			if chunk.Kind == NeutralChunkError {
				return failStream("UPSTREAM_PROTOCOL", fmt.Errorf("上游返回错误事件: %s", chunk.ErrMessage))
			}
		}
		select {
		case nextRead <- struct{}{}:
		case <-stopRead:
		}
	}

	if !completed {
		return failStream("UPSTREAM_PROTOCOL", fmt.Errorf("上游 SSE 在收到 %s 协议终止事件前结束 (data_events=%d decoded_events=%d saw_done=%t)",
			providerProtocol, dataEvents, decodedEvents, sawDone))
	}
	if completed {
		writeFrames(encoder.Finish())
		if downstreamWriteErr != nil {
			return metrics, &conversionFailure{source: "DOWNSTREAM_TRANSPORT", err: downstreamWriteErr}
		}
		if errored, ok := encoder.(interface{ Failure() error }); ok && errored.Failure() != nil {
			metrics.ResponseError = true
			return metrics, &conversionFailure{source: "STUDIO_ADAPTER", err: errored.Failure()}
		}
	}

	totalDuration := time.Since(start).Milliseconds()
	metrics.FirstTokenMs = firstTokenMs
	metrics.FirstTextMs = firstTextMs
	metrics.LastTokenMs = lastTokenMs
	metrics.GenerationDurationMs = totalDuration
	fillUsageMetrics(metrics, encoder.Usage(), outputChars, totalDuration)
	metrics.historyReplay = replayObserver.Receipt()
	return metrics, nil
}

// ConvertNonStream 把上游非流式响应转换为下游协议响应体。
func ConvertNonStream(
	body []byte,
	providerProtocol string,
	downstream DownstreamProtocol,
	cloudCode bool,
	modelID string,
	onModel ...func(string),
) ([]byte, *SSEMetrics, error) {
	adapter, ok := protocolAdapters[providerProtocol]
	if !ok {
		return nil, nil, &conversionFailure{source: "UPSTREAM_PROTOCOL", err: fmt.Errorf("暂不支持的 Provider 协议: %s", providerProtocol)}
	}
	chunks, err := adapter.decodeResponse(body)
	if err != nil {
		return nil, nil, &conversionFailure{source: "UPSTREAM_PROTOCOL", err: err}
	}
	replayObserver := newHistoryReplayObserver()
	portable := make([]NeutralChunk, 0, len(chunks))
	for _, chunk := range chunks {
		replayObserver.Observe(chunk)
		if chunk.Kind == NeutralChunkError {
			return nil, nil, &conversionFailure{source: "UPSTREAM_PROTOCOL", err: fmt.Errorf("上游响应异常: %s", chunk.ErrMessage)}
		}
		if chunk.Kind == NeutralChunkReasoning && downstream == DownstreamAnthropic && providerProtocol != model.ProtocolAnthropicMessages {
			continue
		}
		if chunk.Kind == NeutralChunkReasoning && downstream == DownstreamGemini && providerProtocol != model.ProtocolGeminiGenerateContent {
			chunk.Signature = nil
		}
		portable = append(portable, chunk)
	}
	chunks = portable
	// 只发布解码得到的上游元数据，不能使用编码阶段的 requested-model 回退值。
	for _, chunk := range chunks {
		if chunk.Kind == NeutralChunkMetadata && chunk.ModelID != "" {
			notifyResponseModel(chunk.ModelID, onModel)
			break
		}
	}
	payload, metrics, err := EncodeNeutralNonStream(chunks, downstream, cloudCode, modelID)
	if err != nil {
		return nil, nil, &conversionFailure{source: "STUDIO_ADAPTER", err: err}
	}
	metrics.historyReplay = replayObserver.Receipt()
	return payload, metrics, nil
}

// EncodeNeutralNonStream 把中立分片聚合后编码为下游非流式响应体。
func EncodeNeutralNonStream(
	chunks []NeutralChunk,
	downstream DownstreamProtocol,
	cloudCode bool,
	modelID string,
) ([]byte, *SSEMetrics, error) {
	for _, chunk := range chunks {
		if chunk.Kind == NeutralChunkError {
			return nil, nil, fmt.Errorf("上游响应异常: %s", chunk.ErrMessage)
		}
	}
	agg := aggregateNeutralChunks(chunks)
	if agg.modelID == "" {
		agg.modelID = modelID
	}

	var payload []byte
	var err error
	switch downstream {
	case DownstreamOpenAIChat:
		payload, err = encodeOpenAINonStream(agg)
	case DownstreamAnthropic:
		payload, err = encodeAnthropicNonStream(agg)
	case DownstreamOpenAIResponses:
		payload, err = encodeResponsesNonStream(agg)
	default:
		payload, err = encodeGeminiNonStream(agg, cloudCode)
	}
	if err != nil {
		return nil, nil, err
	}

	metrics := &SSEMetrics{SpeedMetricsVersion: 5}
	for _, chunk := range chunks {
		if chunk.Kind == NeutralChunkError {
			metrics.ResponseError = true
		}
	}
	outputChars := utf8.RuneCountInString(agg.text.String())
	fillUsageMetrics(metrics, agg.usage, outputChars, 0)
	return payload, metrics, nil
}

// ---------------------------------------------------------------------------
// 非流式聚合
// ---------------------------------------------------------------------------

type neutralImage struct {
	mimeType string
	data     string
}

type aggregatedNeutral struct {
	modelID string
	text    strings.Builder
	// reasoning 供 OpenAI / Anthropic / Responses 非流式聚合
	reasoning strings.Builder
	// geminiParts 保留逐 delta 的 parts 顺序（对齐 CMP gemini 非流式快照）
	geminiParts  []any
	images       []neutralImage
	toolCalls    map[int]*geminiPendingTool
	finishReason *string
	usage        *NeutralUsage
}

func aggregateNeutralChunks(chunks []NeutralChunk) *aggregatedNeutral {
	agg := &aggregatedNeutral{toolCalls: make(map[int]*geminiPendingTool)}
	for _, chunk := range chunks {
		switch chunk.Kind {
		case NeutralChunkMetadata:
			agg.modelID = chunk.ModelID
		case NeutralChunkText:
			agg.text.WriteString(chunk.Text)
			agg.geminiParts = append(agg.geminiParts, map[string]any{"text": chunk.Text})
		case NeutralChunkReasoning:
			agg.reasoning.WriteString(chunk.Text)
			part := map[string]any{"text": chunk.Text, "thought": true}
			if chunk.Signature != nil && *chunk.Signature != "" {
				part["thoughtSignature"] = *chunk.Signature
			}
			agg.geminiParts = append(agg.geminiParts, part)
		case NeutralChunkInlineData:
			if chunk.Data != "" {
				agg.images = append(agg.images, neutralImage{mimeType: chunk.MimeType, data: chunk.Data})
			}
		case NeutralChunkToolCall:
			tool, ok := agg.toolCalls[chunk.ToolIndex]
			if !ok {
				tool = &geminiPendingTool{}
				agg.toolCalls[chunk.ToolIndex] = tool
			}
			if chunk.ToolID != "" {
				tool.id = chunk.ToolID
			}
			if chunk.ToolName != "" {
				tool.name = chunk.ToolName
			}
			tool.arguments += chunk.ArgsText
		case NeutralChunkCompleted:
			agg.usage = agg.usage.Merge(chunk.Usage)
			if chunk.FinishReason != nil {
				agg.finishReason = chunk.FinishReason
			}
		}
	}
	return agg
}

func encodeGeminiNonStream(agg *aggregatedNeutral, cloudCode bool) ([]byte, error) {
	// Gemini 非流式保留逐 delta 的 parts 顺序（对齐 CMP golden）
	parts := make([]any, 0, len(agg.geminiParts)+len(agg.images)+len(agg.toolCalls))
	parts = append(parts, agg.geminiParts...)
	for _, image := range agg.images {
		parts = append(parts, map[string]any{
			"inlineData": map[string]any{"mimeType": image.mimeType, "data": image.data},
		})
	}
	for _, index := range sortedToolIndexes(agg.toolCalls) {
		tool := agg.toolCalls[index]
		if tool.name == "" {
			continue
		}
		args := map[string]any{}
		if tool.arguments != "" {
			if err := json.Unmarshal([]byte(tool.arguments), &args); err != nil {
				args = map[string]any{"_raw": tool.arguments}
			}
		}
		functionCall := map[string]any{"name": tool.name, "args": args}
		if tool.id != "" {
			functionCall["id"] = tool.id
		}
		parts = append(parts, map[string]any{"functionCall": functionCall})
	}

	payload := map[string]any{
		"candidates": []any{
			map[string]any{
				"index":        0,
				"content":      map[string]any{"role": "model", "parts": parts},
				"finishReason": geminiFinishReasonFor(agg),
			},
		},
	}
	if agg.modelID != "" {
		payload["modelVersion"] = agg.modelID
	}
	if agg.usage != nil {
		payload["usageMetadata"] = geminiUsageMetadata(agg.usage)
	}

	var target any = payload
	if cloudCode {
		target = map[string]any{"response": payload, "traceId": "", "metadata": map[string]any{}}
	}
	return json.Marshal(target)
}

func encodeOpenAINonStream(agg *aggregatedNeutral) ([]byte, error) {
	message := map[string]any{"role": "assistant", "content": agg.text.String()}
	if agg.reasoning.Len() > 0 {
		message["reasoning_content"] = agg.reasoning.String()
	}
	if len(agg.toolCalls) > 0 {
		calls := make([]any, 0, len(agg.toolCalls))
		for _, index := range sortedToolIndexes(agg.toolCalls) {
			tool := agg.toolCalls[index]
			if tool.name == "" {
				continue
			}
			calls = append(calls, map[string]any{
				"id":   tool.id,
				"type": "function",
				"function": map[string]any{
					"name":      tool.name,
					"arguments": tool.arguments,
				},
			})
		}
		if len(calls) > 0 {
			message["tool_calls"] = calls
			if agg.text.Len() == 0 {
				message["content"] = nil
			}
		}
	}

	payload := map[string]any{
		"id":      fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano()),
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   agg.modelID,
		"choices": []any{
			map[string]any{
				"index":         0,
				"message":       message,
				"finish_reason": openAIFinishReason(agg.finishReason),
			},
		},
	}
	if agg.usage != nil {
		payload["usage"] = openAIUsagePayload(agg.usage)
	}
	return json.Marshal(payload)
}

// encodeAnthropicNonStream 生成 Anthropic Messages 非流式响应体。
func encodeAnthropicNonStream(agg *aggregatedNeutral) ([]byte, error) {
	content := make([]any, 0, 4)
	if agg.reasoning.Len() > 0 {
		return nil, fmt.Errorf("无法合成可回放的 Anthropic thinking（缺少有效签名）")
	}
	if agg.text.Len() > 0 {
		content = append(content, map[string]any{
			"type": "text",
			"text": agg.text.String(),
		})
	}
	for _, index := range sortedToolIndexes(agg.toolCalls) {
		tool := agg.toolCalls[index]
		if tool.name == "" {
			continue
		}
		input := map[string]any{}
		if tool.arguments != "" {
			if err := json.Unmarshal([]byte(tool.arguments), &input); err != nil {
				input = map[string]any{"_raw": tool.arguments}
			}
		}
		content = append(content, map[string]any{
			"type":  "tool_use",
			"id":    tool.id,
			"name":  tool.name,
			"input": input,
		})
	}

	usage := map[string]any{"input_tokens": 0, "output_tokens": 0}
	if agg.usage != nil {
		if agg.usage.InputTokens != nil {
			input := *agg.usage.InputTokens
			if !agg.usage.InputExcludesCache {
				if agg.usage.CacheReadTokens != nil {
					input -= *agg.usage.CacheReadTokens
				}
				if agg.usage.CacheWriteTokens != nil {
					input -= *agg.usage.CacheWriteTokens
				}
			}
			usage["input_tokens"] = max(input, 0)
		}
		if agg.usage.OutputTokens != nil {
			usage["output_tokens"] = inclusiveOutputTokens(agg.usage)
		}
		if agg.usage.CacheReadTokens != nil {
			usage["cache_read_input_tokens"] = *agg.usage.CacheReadTokens
		}
		if agg.usage.CacheWriteTokens != nil {
			usage["cache_creation_input_tokens"] = *agg.usage.CacheWriteTokens
		}
	}

	payload := map[string]any{
		"id":            fmt.Sprintf("msg_%d", time.Now().UnixNano()),
		"type":          "message",
		"role":          "assistant",
		"model":         agg.modelID,
		"content":       content,
		"stop_reason":   anthropicNonStreamStopReason(agg.finishReason, len(agg.toolCalls) > 0),
		"stop_sequence": nil,
		"usage":         usage,
	}
	return json.Marshal(payload)
}

// encodeResponsesNonStream 生成 Responses 非流式响应体。
func encodeResponsesNonStream(agg *aggregatedNeutral) ([]byte, error) {
	output := make([]any, 0, 2)
	if agg.reasoning.Len() > 0 {
		output = append(output, map[string]any{
			"id": fmt.Sprintf("rs_%d", time.Now().UnixNano()), "type": "reasoning",
			"summary": []any{map[string]any{"type": "summary_text", "text": agg.reasoning.String()}},
		})
	}
	if agg.text.Len() > 0 {
		output = append(output, map[string]any{
			"id":   fmt.Sprintf("msg_%d", time.Now().UnixNano()),
			"type": "message",
			"role": "assistant",
			"content": []any{
				map[string]any{"type": "output_text", "text": agg.text.String()},
			},
		})
	}
	for _, index := range sortedToolIndexes(agg.toolCalls) {
		tool := agg.toolCalls[index]
		if tool.name == "" {
			continue
		}
		name, namespace := splitNamespacedTool(tool.name, "")
		callID := tool.id
		if callID == "" {
			callID = fmt.Sprintf("call_%d", index)
		}
		item := map[string]any{
			"id":        fmt.Sprintf("fc_%d_%d", time.Now().UnixNano(), index),
			"call_id":   callID,
			"type":      "function_call",
			"name":      name,
			"arguments": tool.arguments,
			"status":    "completed",
		}
		if namespace != "" {
			item["namespace"] = namespace
		}
		output = append(output, item)
	}

	usage := map[string]any{}
	if agg.usage != nil {
		if agg.usage.InputTokens != nil {
			usage["input_tokens"] = inclusiveInputTokens(agg.usage)
		}
		if agg.usage.OutputTokens != nil {
			usage["output_tokens"] = inclusiveOutputTokens(agg.usage)
		}
		if agg.usage.TotalTokens != nil {
			usage["total_tokens"] = *agg.usage.TotalTokens
		}
		if agg.usage.CacheReadTokens != nil {
			usage["input_tokens_details"] = map[string]any{"cached_tokens": *agg.usage.CacheReadTokens}
		}
		if agg.usage.ReasoningTokens != nil {
			usage["output_tokens_details"] = map[string]any{"reasoning_tokens": *agg.usage.ReasoningTokens}
		}
	}

	payload := map[string]any{
		"id":     fmt.Sprintf("resp_%d", time.Now().UnixNano()),
		"model":  agg.modelID,
		"status": "completed",
		"output": output,
	}
	if len(usage) > 0 {
		payload["usage"] = usage
	}
	if agg.finishReason != nil && !IsNormalNeutralFinishReason(agg.finishReason) {
		payload["status"] = "incomplete"
		reason := "unknown"
		switch NeutralFinishReason(agg.finishReason) {
		case "MAX_TOKENS":
			reason = "max_output_tokens"
		case "SAFETY":
			reason = "content_filter"
		}
		payload["incomplete_details"] = map[string]any{"reason": reason}
	}
	return json.Marshal(payload)
}

// anthropicNonStreamStopReason 非流式响应的 stop_reason（对齐 CMP：STOP → "stop"）。
func anthropicNonStreamStopReason(reason *string, hasToolCall bool) string {
	switch NeutralFinishReason(reason) {
	case "MAX_TOKENS":
		return "max_tokens"
	case "TOOL_CALL":
		return "tool_use"
	case "SAFETY":
		return "refusal"
	default:
		if hasToolCall {
			return "tool_use"
		}
		return "stop"
	}
}

func geminiFinishReasonFor(agg *aggregatedNeutral) string {
	if len(agg.toolCalls) > 0 {
		return "TOOL_CALL"
	}
	return NeutralFinishReason(agg.finishReason)
}

func sortedToolIndexes(tools map[int]*geminiPendingTool) []int {
	indexes := make([]int, 0, len(tools))
	for index := range tools {
		indexes = append(indexes, index)
	}
	sortInts(indexes)
	return indexes
}

// ---------------------------------------------------------------------------
// 辅助
// ---------------------------------------------------------------------------

type sseProtocolError struct {
	message string
}

func (e *sseProtocolError) Error() string { return e.message }

// readSSEData 读取一个有界 SSE 事件的数据负载。
//
// done=true 表示收到 `[DONE]` 终止标记。
func readSSEData(reader *bufio.Reader) (payload string, done bool, err error) {
	payload, _, done, err = readSSEEvent(reader)
	return
}

// readSSEEvent 同时保留事件名；事件名与 data 共用单行及单事件大小限制。
func readSSEEvent(reader *bufio.Reader) (payload, event string, done bool, err error) {
	var eventBytes int
	var data strings.Builder
	hasData := false
	for {
		line, readErr := readBoundedSSELine(reader)
		if readErr != nil {
			if errors.Is(readErr, io.EOF) && hasData {
				payload = data.String()
				return payload, event, payload == "[DONE]", nil
			}
			return "", "", false, readErr
		}
		if line == "" {
			if hasData {
				payload = data.String()
				return payload, event, payload == "[DONE]", nil
			}
			event = ""
			eventBytes = 0
			continue
		}
		if len(line)+1 > maxSSEEventBytes-eventBytes {
			return "", "", false, &sseProtocolError{message: fmt.Sprintf("SSE 单事件超过 %d 字节上限", maxSSEEventBytes)}
		}
		eventBytes += len(line) + 1
		if strings.HasPrefix(line, "event:") {
			event = strings.TrimPrefix(strings.TrimPrefix(line, "event:"), " ")
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		if hasData {
			data.WriteByte('\n')
		}
		data.WriteString(strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		hasData = true
	}
}

func readBoundedSSELine(reader *bufio.Reader) (string, error) {
	var line strings.Builder
	for {
		fragment, err := reader.ReadSlice('\n')
		if len(fragment) > maxSSELineBytes-line.Len() {
			return "", &sseProtocolError{message: fmt.Sprintf("SSE 单行超过 %d 字节上限", maxSSELineBytes)}
		}
		line.Write(fragment)
		switch {
		case err == nil:
			return strings.TrimRight(line.String(), "\r\n"), nil
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			if line.Len() == 0 {
				return "", io.EOF
			}
			return strings.TrimRight(line.String(), "\r\n"), nil
		default:
			return "", err
		}
	}
}

// estimateTokens 以字符数估算增量 Token（与既有观测器口径一致）。
func estimateTokens(text string) int {
	count := utf8.RuneCountInString(text)
	if count <= 0 {
		return 0
	}
	tokens := count / 3
	if tokens < 1 {
		tokens = 1
	}
	return tokens
}

// fillUsageMetrics 用上游真实 usage 填充指标；缺失时按字符数估算。
func fillUsageMetrics(metrics *SSEMetrics, usage *NeutralUsage, outputChars int, durationMs int64) {
	if usage != nil {
		if usage.InputTokens != nil {
			metrics.InputTokens = int(*usage.InputTokens)
		}
		if usage.OutputTokens != nil {
			metrics.OutputTokens = int(*usage.OutputTokens)
		}
		if usage.CacheReadTokens != nil {
			metrics.CacheReadTokens = int(*usage.CacheReadTokens)
		}
		if usage.ReasoningTokens != nil {
			metrics.ReasoningTokens = int(*usage.ReasoningTokens)
		}
		if usage.TotalTokens != nil {
			metrics.TotalTokens = int(*usage.TotalTokens)
		}
	}
	if metrics.OutputTokens == 0 && outputChars > 0 {
		metrics.OutputTokens = outputChars / 3
		if metrics.OutputTokens < 1 {
			metrics.OutputTokens = 1
		}
	}
	if metrics.TotalTokens == 0 {
		metrics.TotalTokens = metrics.InputTokens + metrics.OutputTokens
	}
	if durationMs > 0 && metrics.OutputTokens > 0 {
		metrics.TokensPerSecond = float64(metrics.OutputTokens) / (float64(durationMs) / 1000.0)
	}
}
