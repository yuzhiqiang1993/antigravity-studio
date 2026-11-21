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

// ConvertStreamHooks 描述协议转换流期间的可选回调，允许上层复用单次 SSE 拆帧做实时观测，避免 TeeReader 二次解析。
type ConvertStreamHooks struct {
	OnChunk        func(tokens int, isFirst bool)
	OnPayloadBytes func(payload []byte)
	OnDoneMarker   func()
	OnModel        []func(string)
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
	downstream DownstreamProtocol,
	cloudCode bool,
	modelID string,
	start time.Time,
	hooks ConvertStreamHooks,
) (*SSEMetrics, error) {
	adapter, ok := protocolAdapters[providerProtocol]
	if !ok {
		return nil, &conversionFailure{source: "UPSTREAM_PROTOCOL", err: fmt.Errorf("暂不支持的 Provider 协议: %s", providerProtocol)}
	}
	if !supportsDownstream(downstream) {
		return nil, &conversionFailure{source: "STUDIO_ADAPTER", err: fmt.Errorf("暂不支持的下游协议: %s", downstream)}
	}
	flusher, _ := w.(http.Flusher)
	setSSEHeaders(w)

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
	onChunk := hooks.OnChunk
	onModel := hooks.OnModel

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

	pumpErr := pumpWithKeepAlive[sseEventReadResult](
		currentSSEKeepAliveInterval(),
		func(emit func(sseEventReadResult, bool) bool) {
			for {
				payload, event, done, err := readSSEEvent(reader)
				hasNext := err == nil && !done
				if !emit(sseEventReadResult{payload: payload, event: event, done: done, err: err}, hasNext) || !hasNext {
					return
				}
			}
		},
		func() error {
			writeFrames([]string{": keepalive\n\n"})
			if downstreamWriteErr != nil {
				closeReaderIfCloser(body)
				return &conversionFailure{source: "DOWNSTREAM_TRANSPORT", err: downstreamWriteErr}
			}
			return nil
		},
		func(readRes sseEventReadResult) (bool, error) {
			payload, event, done, err := readRes.payload, readRes.event, readRes.done, readRes.err
			if err != nil {
				if errors.Is(err, io.EOF) {
					return true, nil
				}
				var protocolErr *sseProtocolError
				if errors.As(err, &protocolErr) {
					_, failErr := failStream("UPSTREAM_PROTOCOL", protocolErr)
					return true, failErr
				}
				_, failErr := failStream("UPSTREAM_TRANSPORT", err)
				return true, failErr
			}
			dataEvents++
			if done {
				sawDone = true
				completed = completed || adapter.doneMarkerCompletes
				if hooks.OnDoneMarker != nil {
					hooks.OnDoneMarker()
				}
				return true, nil
			}
			if payload == "" {
				return false, nil
			}

			payloadBytes := []byte(payload)
			if hooks.OnPayloadBytes != nil {
				hooks.OnPayloadBytes(payloadBytes)
			}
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
				_, failErr := failStream("UPSTREAM_PROTOCOL", decodeErr)
				return true, failErr
			}
			if len(chunks) > 0 {
				decodedEvents++
			}
			if adapter.streamCompleted(payloadBytes, chunks) {
				completed = true
			}
			for _, chunk := range chunks {
				replayObserver.Observe(chunk)
				chunk, keep := normalizeChunkForDownstream(chunk, providerProtocol, downstream)
				if !keep {
					continue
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
					closeReaderIfCloser(body)
					return true, &conversionFailure{source: "DOWNSTREAM_TRANSPORT", err: downstreamWriteErr}
				}
				if errored, ok := encoder.(interface{ Failure() error }); ok && chunk.Kind != NeutralChunkError && errored.Failure() != nil {
					metrics.ResponseError = true
					return true, &conversionFailure{source: "STUDIO_ADAPTER", err: errored.Failure()}
				}
				if chunk.Kind == NeutralChunkError {
					_, failErr := failStream("UPSTREAM_PROTOCOL", fmt.Errorf("上游返回错误事件: %s", chunk.ErrMessage))
					return true, failErr
				}
			}
			return false, nil
		},
		nil,
	)
	if pumpErr != nil {
		return metrics, pumpErr
	}

	if !completed {
		return failStream("UPSTREAM_PROTOCOL", fmt.Errorf("上游 SSE 在收到 %s 协议终止事件前结束 (data_events=%d decoded_events=%d saw_done=%t)",
			providerProtocol, dataEvents, decodedEvents, sawDone))
	}
	if completed {
		writeFrames(encoder.Finish())
		if downstreamWriteErr != nil {
			closeReaderIfCloser(body)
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

// normalizeChunkForDownstream 按下游协议裁剪不可移植的思考块或签名。
func normalizeChunkForDownstream(chunk NeutralChunk, providerProtocol string, downstream DownstreamProtocol) (NeutralChunk, bool) {
	if chunk.Kind == NeutralChunkReasoning {
		if downstream == DownstreamAnthropic && providerProtocol != model.ProtocolAnthropicMessages {
			// Anthropic thinking 必须有原生签名；省略不可回放的思考，
			// 不因此中断后续正文或工具调用，也不伪造签名。
			return chunk, false
		}
		if downstream == DownstreamGemini && providerProtocol != model.ProtocolGeminiGenerateContent {
			chunk.Signature = nil
		}
	}
	return chunk, true
}

func closeReaderIfCloser(r io.Reader) {
	if closer, ok := r.(io.Closer); ok {
		_ = closer.Close()
	}
}

// ---------------------------------------------------------------------------
// 辅助
// ---------------------------------------------------------------------------

type sseProtocolError struct {
	message string
}

func (e *sseProtocolError) Error() string { return e.message }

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
		if after, ok := strings.CutPrefix(line, "event:"); ok {
			event = strings.TrimPrefix(after, " ")
			continue
		}
		rawData, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue
		}
		if hasData {
			data.WriteByte('\n')
		}
		data.WriteString(strings.TrimSpace(rawData))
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
	return max(count/3, 1)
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
		metrics.OutputTokens = max(outputChars/3, 1)
	}
	if metrics.TotalTokens == 0 {
		metrics.TotalTokens = metrics.InputTokens + metrics.OutputTokens
	}
	if durationMs > 0 && metrics.OutputTokens > 0 {
		metrics.TokensPerSecond = float64(metrics.OutputTokens) / (float64(durationMs) / 1000.0)
	}
}
