package proxy

import "strings"

// Neutral 请求 / 流式分片中转模型。
//
// 1:1 对齐 CMP `domain/model/proxy/NeutralTypes.kt`：
//   - 入站协议（Gemini / OpenAI Chat）先归一为 NeutralRequest；
//   - Provider 适配器再把 NeutralRequest 重新编码为上游协议请求体；
//   - 上游响应先解码为 NeutralChunk，再按下游协议编码回客户端。
//
// 这一层是「多协议互通」的唯一中间表示，任何协议转换都不得绕过它直接改字节。

// NeutralRole 中立消息角色。
type NeutralRole string

const (
	NeutralRoleSystem    NeutralRole = "system"
	NeutralRoleUser      NeutralRole = "user"
	NeutralRoleAssistant NeutralRole = "assistant"
	NeutralRoleTool      NeutralRole = "tool"
)

// NeutralContentKind 中立内容块类型。
type NeutralContentKind string

const (
	NeutralContentText       NeutralContentKind = "text"
	NeutralContentImage      NeutralContentKind = "image"
	NeutralContentThinking   NeutralContentKind = "thinking"
	NeutralContentToolCall   NeutralContentKind = "tool_call"
	NeutralContentToolResult NeutralContentKind = "tool_result"
)

// NeutralContent 单个内容块。
type NeutralContent struct {
	Kind NeutralContentKind

	// Text 正文 / 思考文本 / 工具结果内容。
	Text string
	// MimeType / Data 图片（base64）。
	MimeType string
	Data     string
	// Signature 思考签名（Gemini thoughtSignature）。
	Signature *string
	// replayable 只由网关按来源回执确认当前模型的工具轮次，不能由请求字段指定。
	replayable bool
	// ToolCallID / ToolName / Arguments 工具调用与工具结果。
	ToolCallID string
	ToolName   string
	Arguments  string
}

// NeutralToolKind 工具类型。
type NeutralToolKind string

const (
	NeutralToolFunction        NeutralToolKind = "function"
	NeutralToolCustom          NeutralToolKind = "custom"
	NeutralToolHostedWebSearch NeutralToolKind = "hosted_web_search"
)

// NeutralToolDefinition 工具定义。
type NeutralToolDefinition struct {
	Name         string
	Description  string
	Parameters   map[string]any
	Kind         NeutralToolKind
	Namespace    string
	CustomFormat string
}

// NeutralMessage 单条消息。
type NeutralMessage struct {
	Role     NeutralRole
	Contents []NeutralContent
	// ToolCallID / Name 仅工具结果消息使用。
	ToolCallID string
	Name       string
}

// NeutralRequest 归一化后的请求。
type NeutralRequest struct {
	OriginalModelID string
	TargetModelID   string
	SystemPrompt    string
	Messages        []NeutralMessage
	Tools           []NeutralToolDefinition

	Temperature *float64
	MaxTokens   *int
	TopP        *float64
	TopK        *int
	Stream      bool
	// ExtraBody 客户端透传的自定义字段（已在执行参数解析阶段剔除受保护键）。
	ExtraBody map[string]any
	// OutputModalities 宿主声明的输出模态（小写）。
	OutputModalities []string
	// IncludeThoughts 是否回传思考过程。
	IncludeThoughts *bool
}

// NeutralUsage 上游汇报的用量。
type NeutralUsage struct {
	InputTokens      *int64
	OutputTokens     *int64
	CacheReadTokens  *int64
	CacheWriteTokens *int64
	ReasoningTokens  *int64
	TotalTokens      *int64
	// Anthropic input_tokens 不包含单列的缓存用量；OpenAI/Gemini 的输入总数包含缓存。
	InputExcludesCache bool
	// Gemini candidatesTokenCount 不包含另列的 thoughtsTokenCount；OpenAI 输出总数包含推理。
	OutputExcludesReasoning bool
}

// Merge 合并用量：新值非零时覆盖旧值（对齐 CMP mergeNonZero）。
func (u *NeutralUsage) Merge(next *NeutralUsage) *NeutralUsage {
	if next == nil {
		return u
	}
	if u == nil {
		u = &NeutralUsage{}
	}
	mergeInt64 := func(dst **int64, src *int64) {
		if src != nil && *src != 0 {
			v := *src
			*dst = &v
		}
	}
	if next.InputTokens != nil {
		u.InputExcludesCache = next.InputExcludesCache
	}
	if next.OutputTokens != nil {
		u.OutputExcludesReasoning = next.OutputExcludesReasoning
	}
	mergeInt64(&u.InputTokens, next.InputTokens)
	mergeInt64(&u.OutputTokens, next.OutputTokens)
	mergeInt64(&u.CacheReadTokens, next.CacheReadTokens)
	mergeInt64(&u.CacheWriteTokens, next.CacheWriteTokens)
	mergeInt64(&u.ReasoningTokens, next.ReasoningTokens)
	mergeInt64(&u.TotalTokens, next.TotalTokens)
	return u
}

func inclusiveInputTokens(usage *NeutralUsage) int64 {
	if usage == nil || usage.InputTokens == nil {
		return 0
	}
	input := *usage.InputTokens
	if usage.InputExcludesCache {
		if usage.CacheReadTokens != nil {
			input += *usage.CacheReadTokens
		}
		if usage.CacheWriteTokens != nil {
			input += *usage.CacheWriteTokens
		}
	}
	return input
}

func inclusiveOutputTokens(usage *NeutralUsage) int64 {
	if usage == nil || usage.OutputTokens == nil {
		return 0
	}
	output := *usage.OutputTokens
	if usage.OutputExcludesReasoning && usage.ReasoningTokens != nil {
		output += *usage.ReasoningTokens
	}
	return output
}

// NeutralChunkKind 流式分片类型。
type NeutralChunkKind int

const (
	NeutralChunkMetadata NeutralChunkKind = iota
	NeutralChunkText
	NeutralChunkReasoning
	NeutralChunkInlineData
	NeutralChunkToolCall
	NeutralChunkCompleted
	NeutralChunkError
)

// NeutralChunk 中立流式分片。
type NeutralChunk struct {
	Kind  NeutralChunkKind
	Index int // 候选序号（choice index）

	// Text / Reasoning / InlineData
	Text     string
	MimeType string
	Data     string
	// Signature 思考签名。
	Signature *string

	// ToolCall
	ToolIndex     int
	ToolID        string
	ToolName      string
	ToolNamespace string
	ArgsText      string
	IsComplete    bool

	// Completed
	FinishReason *string
	Usage        *NeutralUsage

	// Metadata
	ModelID string

	// Error
	ErrMessage string
	ErrStatus  int
}

// NeutralFinishReason 把各家 finish_reason 归一为 STOP / MAX_TOKENS / TOOL_CALL / SAFETY / OTHER。
//
// 1:1 对齐 CMP `ResponseEncoderSupport.finishReasonValue`。
func NeutralFinishReason(value *string) string {
	if value == nil {
		return "STOP"
	}
	switch upper := strings.ToUpper(*value); upper {
	case "STOP", "END_TURN", "STOP_SEQUENCE":
		return "STOP"
	case "MAX_TOKENS", "MAX_OUTPUT_TOKENS", "MAX_OUTPUT_TOKEN", "LENGTH", "INCOMPLETE":
		return "MAX_TOKENS"
	case "TOOL_CALL", "TOOL_CALLS", "TOOL_USE", "FUNCTION_CALL", "FUNCTION_CALLS":
		return "TOOL_CALL"
	case "SAFETY", "CONTENT_FILTER", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII", "RECITATION", "REFUSAL",
		"IMAGE_SAFETY", "IMAGE_PROHIBITED_CONTENT":
		return "SAFETY"
	case "OTHER":
		return "OTHER"
	default:
		return "OTHER"
	}
}

// IsNormalNeutralFinishReason 判定是否为正常终止（STOP / TOOL_CALL）。
func IsNormalNeutralFinishReason(reason *string) bool {
	normalized := NeutralFinishReason(reason)
	return normalized == "STOP" || normalized == "TOOL_CALL"
}
