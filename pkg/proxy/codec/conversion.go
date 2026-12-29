package codec

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 下游协议判定与协议转换编排。
//
// 入站请求 → NeutralRequest → Provider 适配器 → 上游；
// 上游响应 → NeutralChunk → 下游编码器 → 客户端。

// ConversionFailure 标记协议转换期间的错误归属来源。
type ConversionFailure struct {
	Source string
	Err    error
}

// NewConversionFailure 构造带错误来源的协议转换错误。
func NewConversionFailure(source string, err error) error {
	return &ConversionFailure{Source: source, Err: err}
}

func (e *ConversionFailure) Error() string { return e.Err.Error() }
func (e *ConversionFailure) Unwrap() error { return e.Err }

// ConversionFailureSource 提取协议转换错误的来源分类。
func ConversionFailureSource(err error) string {
	if failure, ok := errors.AsType[*ConversionFailure](err); ok {
		return failure.Source
	}
	return model.ErrorSourceStudioAdapter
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

// UpstreamDecoder 抽象单个上游 SSE 分片解码器。
type UpstreamDecoder interface {
	Decode(data []byte) ([]NeutralChunk, error)
}

// ProtocolAdapter 描述单个上游协议的编解码与流完成判断能力。
type ProtocolAdapter struct {
	NativeDownstream    DownstreamProtocol
	BuildUpstreamBody   func(*NeutralRequest, *ResolvedExecution, *model.DiagnosticCollector) ([]byte, error)
	NewDecoder          func() UpstreamDecoder
	DecodeResponse      func([]byte) ([]NeutralChunk, error)
	finishReasonEnd     StreamEnd
	terminalEvent       string
	doneMarkerCompletes bool
}

// StreamEnd 区分候选结束和整流结束。候选结束后仍可能收到用量或其他候选。
type StreamEnd uint8

const (
	StreamContinues StreamEnd = iota
	StreamCandidateEnded
	StreamEnded
)

// NewFrameDecoder 为逐帧消费的流复用常见的元数据和正文两个分片。
// 返回切片仅在下次 Decode 前有效。需要持有整帧的调用方仍用 NewDecoder。
func (a ProtocolAdapter) NewFrameDecoder() UpstreamDecoder {
	decoder := a.NewDecoder()
	if _, ok := decoder.(openAIChunkDecoder); ok {
		return openAIChunkDecoder{frame: make([]NeutralChunk, 2)}
	}
	return decoder
}

type openAIChunkDecoder struct{ frame []NeutralChunk }

func (d openAIChunkDecoder) Decode(data []byte) ([]NeutralChunk, error) {
	if d.frame == nil {
		return DecodeOpenAIChatChunk(data)
	}
	clear(d.frame)
	return decodeOpenAIChat(data, true, d.frame[:0])
}

type geminiChunkDecoder struct{}

func (geminiChunkDecoder) Decode(data []byte) ([]NeutralChunk, error) {
	return DecodeGeminiChunk(data)
}

// protocolAdapters 是静态协议能力表；新增协议只需在此登记适配能力。
var protocolAdapters = map[string]ProtocolAdapter{
	model.ProtocolOpenAIChatCompletions: {
		NativeDownstream:    DownstreamOpenAIChat,
		BuildUpstreamBody:   BuildOpenAIChatRequestBody,
		NewDecoder:          func() UpstreamDecoder { return openAIChunkDecoder{} },
		DecodeResponse:      DecodeOpenAIChatResponse,
		finishReasonEnd:     StreamCandidateEnded,
		doneMarkerCompletes: true,
	},
	model.ProtocolAnthropicMessages: {
		NativeDownstream:  DownstreamAnthropic,
		BuildUpstreamBody: BuildAnthropicRequestBody,
		NewDecoder:        func() UpstreamDecoder { return NewAnthropicStreamDecoder() },
		DecodeResponse:    DecodeAnthropicResponse,
		terminalEvent:     "message_stop",
	},
	model.ProtocolGeminiGenerateContent: {
		NativeDownstream: DownstreamGemini,
		BuildUpstreamBody: func(req *NeutralRequest, exec *ResolvedExecution, _ *model.DiagnosticCollector) ([]byte, error) {
			return BuildGeminiRequestBody(req, exec)
		},
		NewDecoder:          func() UpstreamDecoder { return geminiChunkDecoder{} },
		DecodeResponse:      DecodeGeminiResponse,
		finishReasonEnd:     StreamCandidateEnded,
		doneMarkerCompletes: true,
	},
	model.ProtocolOpenAIResponses: {
		NativeDownstream:  DownstreamOpenAIResponses,
		BuildUpstreamBody: BuildOpenAIResponsesRequestBody,
		NewDecoder:        func() UpstreamDecoder { return NewResponsesStreamDecoder() },
		DecodeResponse:    DecodeResponsesResponse,
		finishReasonEnd:   StreamEnded,
	},
}

// LookupProtocolAdapter 查询协议对应的适配器能力定义。
func LookupProtocolAdapter(providerProtocol string) (ProtocolAdapter, bool) {
	adapter, ok := protocolAdapters[providerProtocol]
	return adapter, ok
}

// StreamEnd 判断已解码的事件是否结束了一个候选或完整响应。
func (a ProtocolAdapter) StreamEnd(payload []byte, chunks []NeutralChunk, done bool) StreamEnd {
	if done && a.doneMarkerCompletes {
		return StreamEnded
	}
	if a.finishReasonEnd != StreamContinues {
		for _, chunk := range chunks {
			if chunk.Kind == NeutralChunkCompleted && chunk.FinishReason != nil {
				return a.finishReasonEnd
			}
		}
	}
	if a.terminalEvent != "" && bytes.Contains(payload, []byte(a.terminalEvent)) {
		var event struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(payload, &event) == nil && event.Type == a.terminalEvent {
			return StreamEnded
		}
	}
	return StreamContinues
}

// SupportsDownstream 判定下游协议是否受支持。
func SupportsDownstream(downstream DownstreamProtocol) bool {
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
	return ok && SupportsDownstream(downstream) && downstream != adapter.NativeDownstream
}

// CanConvert 判定当前是否已具备该方向的转换实现。
func CanConvert(downstream DownstreamProtocol, providerProtocol string) bool {
	_, ok := protocolAdapters[providerProtocol]
	return ok && SupportsDownstream(downstream)
}

// BuildUpstreamBody 按上游协议构造请求体。
func BuildUpstreamBody(protocol string, req *NeutralRequest, exec *ResolvedExecution, diag *model.DiagnosticCollector) ([]byte, error) {
	adapter, ok := protocolAdapters[protocol]
	if !ok {
		return nil, fmt.Errorf("暂不支持的 Provider 协议: %s", protocol)
	}
	// 原生同协议请求走直通；Neutral 路径只重放可移植历史，不能把旧模型的
	// 思考或签名冒充目标模型的原生推理状态。正文与工具轮次保持不变。
	stripThinking := func(content NeutralContent) bool {
		return content.Kind == NeutralContentThinking && !(content.replayable && protocol == model.ProtocolOpenAIChatCompletions)
	}
	// 适配器仅读取历史。没有空消息或待剔除的思考块时，直接复用原请求。
	if !slices.ContainsFunc(req.Messages, func(message NeutralMessage) bool {
		return len(message.Contents) == 0 || slices.ContainsFunc(message.Contents, stripThinking)
	}) {
		return adapter.BuildUpstreamBody(req, exec, diag)
	}
	portable := *req
	portable.Messages = make([]NeutralMessage, 0, len(req.Messages))
	var boundaries []int
	if len(req.HistoryUpdates) > 0 {
		boundaries = make([]int, len(req.Messages)+1)
	}
	stripped := false
	for i, message := range req.Messages {
		if slices.ContainsFunc(message.Contents, stripThinking) {
			stripped = true
			message.Contents = slices.DeleteFunc(slices.Clone(message.Contents), stripThinking)
		}
		if len(message.Contents) > 0 {
			portable.Messages = append(portable.Messages, message)
		}
		if boundaries != nil {
			boundaries[i+1] = len(portable.Messages)
		}
	}
	if boundaries != nil && len(portable.Messages) != len(req.Messages) {
		portable.HistoryUpdates = slices.Clone(req.HistoryUpdates)
		for i := range portable.HistoryUpdates {
			update := &portable.HistoryUpdates[i]
			if update.AfterIndex >= 0 && update.AfterIndex < len(boundaries) {
				update.AfterIndex = boundaries[update.AfterIndex]
			}
		}
	}
	if stripped {
		diag.RecordWarning(model.DiagnosticHistoryReasoningStripped, "跨协议续聊未重放旧模型的私有思考状态，正文和工具历史已保留", protocol)
	}
	return adapter.BuildUpstreamBody(&portable, exec, diag)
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

// NormalizeChunkForDownstream 按下游协议裁剪不可移植的思考块或签名。
func NormalizeChunkForDownstream(chunk NeutralChunk, providerProtocol string, downstream DownstreamProtocol) (NeutralChunk, bool) {
	if chunk.Kind == NeutralChunkReasoningState || chunk.Kind == neutralChunkReplayTool {
		return chunk, false
	}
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

// EstimateTokens 以字符数估算增量 Token（与既有观测器口径一致）。
func EstimateTokens(text string) int {
	count := utf8.RuneCountInString(text)
	if count <= 0 {
		return 0
	}
	return max(count/3, 1)
}
