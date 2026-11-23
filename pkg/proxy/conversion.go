package proxy

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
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
		matchedHint := false
		for _, eventType := range types {
			if bytes.Contains(payload, []byte(eventType)) {
				matchedHint = true
				break
			}
		}
		if !matchedHint {
			return false
		}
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
	payload, event, done, _, err = readSSEEventBounded(reader)
	return payload, event, done, err
}

// readSSEEventBounded 额外返回 completeBoundary，仅在读到标准空行事件分隔符时为 true；
// 未见空行即遇到 io.EOF 的尾帧返回 completeBoundary=false，供上层识别异常断流。
func readSSEEventBounded(reader *bufio.Reader) (payload, event string, done, completeBoundary bool, err error) {
	var eventBytes int
	var data strings.Builder
	hasData := false
	for {
		line, completeLine, readErr := readBoundedSSELineWithState(reader)
		if readErr != nil {
			if errors.Is(readErr, io.EOF) && hasData {
				payload = data.String()
				return payload, event, payload == "[DONE]", false, nil
			}
			return "", "", false, false, readErr
		}
		if line == "" {
			if hasData {
				payload = data.String()
				return payload, event, payload == "[DONE]", true, nil
			}
			event = ""
			eventBytes = 0
			continue
		}
		if len(line)+1 > maxSSEEventBytes-eventBytes {
			return "", "", false, false, &sseProtocolError{message: fmt.Sprintf("SSE 单事件超过 %d 字节上限", maxSSEEventBytes)}
		}
		eventBytes += len(line) + 1
		if after, ok := strings.CutPrefix(line, "event:"); ok {
			event = strings.TrimPrefix(after, " ")
		} else if rawData, ok := strings.CutPrefix(line, "data:"); ok {
			if hasData {
				data.WriteByte('\n')
			}
			data.WriteString(strings.TrimSpace(rawData))
			hasData = true
		}
		if !completeLine {
			if hasData {
				payload = data.String()
				return payload, event, payload == "[DONE]", false, nil
			}
			return "", "", false, false, io.EOF
		}
	}
}

func readBoundedSSELine(reader *bufio.Reader) (string, error) {
	line, _, err := readBoundedSSELineWithState(reader)
	return line, err
}

func readBoundedSSELineWithState(reader *bufio.Reader) (string, bool, error) {
	var line strings.Builder
	for {
		fragment, err := reader.ReadSlice('\n')
		if len(fragment) > maxSSELineBytes-line.Len() {
			return "", false, &sseProtocolError{message: fmt.Sprintf("SSE 单行超过 %d 字节上限", maxSSELineBytes)}
		}
		line.Write(fragment)
		switch {
		case err == nil:
			return strings.TrimRight(line.String(), "\r\n"), true, nil
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			if line.Len() == 0 {
				return "", false, io.EOF
			}
			return strings.TrimRight(line.String(), "\r\n"), false, nil
		default:
			return "", false, err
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
