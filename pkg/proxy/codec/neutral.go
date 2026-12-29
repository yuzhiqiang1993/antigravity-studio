package codec

import (
	"cmp"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"strings"
)

// Neutral 请求 / 流式分片中转模型。
//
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
	// syntheticCallID 标记解析入站调用时补齐的 ID，仅该类调用可按名称和参数寻找回放。
	syntheticCallID bool
	// responsesReplay 由网关匹配到当前工具调用的原始推理项，随内容块一起裁剪或复制。
	responsesReplay *ResponsesReasoningBundle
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

// NeutralToolChoiceMode 工具调用策略模式。
type NeutralToolChoiceMode string

const (
	NeutralToolChoiceAuto     NeutralToolChoiceMode = "auto"
	NeutralToolChoiceRequired NeutralToolChoiceMode = "required"
	NeutralToolChoiceNone     NeutralToolChoiceMode = "none"
	NeutralToolChoiceTool     NeutralToolChoiceMode = "tool"
)

// NeutralToolChoice 描述宿主传入或缓存层限制的工具调用策略。
type NeutralToolChoice struct {
	Mode         NeutralToolChoiceMode
	ToolName     string
	AllowedNames []string
}

// NeutralHistoryUpdate 描述待插入到历史消息边界的系统/工具可用性更新文本。
type NeutralHistoryUpdate struct {
	AfterIndex int
	Text       string
}

// NeutralToolDefinition 工具定义。
type NeutralToolDefinition struct {
	Name          string
	Description   string
	Parameters    jsonwire.Object
	RawJSONSchema bool
	Kind          NeutralToolKind
	Namespace     string
	CustomFormat  string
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
	ExtraBody jsonwire.Object
	// OutputModalities 宿主声明的输出模态（小写）。
	OutputModalities []string
	// IncludeThoughts 是否回传思考过程。
	IncludeThoughts *bool
	// ToolChoice 工具调用约束与允许白名单。
	ToolChoice *NeutralToolChoice
	// HasStrippedToolIDs 标识入站历史中是否存在缺失 call_id 的工具调用或结果。
	HasStrippedToolIDs bool
	// OfficialOpenAI 标识上游是否为官方 api.openai.com（控制 max_completion_tokens / allowed_tools / include 等专属特性）。
	OfficialOpenAI bool
	// SendPromptCacheKey 为兼容端点单独开启会话缓存键，不影响其他官方扩展。
	SendPromptCacheKey bool
	// PreferDeveloperRole 标识 Responses 系统消息与历史更新优先使用 developer 角色。
	PreferDeveloperRole bool
	// SingleToolCall 强制下发 parallel_tool_calls=false（当历史存在剥离的 tool id 时由网关降级）。
	SingleToolCall bool
	// PromptCacheKey 路由与前缀缓存稳定标识。
	PromptCacheKey string
	// EnablePromptCache 允许上游适配器注入显式 Prompt Caching 断点（如 Anthropic cache_control）。
	EnablePromptCache bool
	// HistoryUpdates 按消息下标边界插入的系统提示或工具可用性增量更新。
	HistoryUpdates []NeutralHistoryUpdate
}

// RestrictedToolNames 在合并历史工具前保留客户端的显式约束。空集合表示全部禁用。
func (r *NeutralRequest) RestrictedToolNames() map[string]struct{} {
	choice := r.ToolChoice
	if choice == nil || (choice.Mode != NeutralToolChoiceNone && choice.Mode != NeutralToolChoiceTool && choice.AllowedNames == nil) {
		return nil
	}
	_, allowed := ResolveAllowedToolNames(r.Tools, choice)
	return allowed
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

// Merge 合并用量：新值非零时覆盖旧值。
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
	NeutralChunkReasoningState
	NeutralChunkInlineData
	NeutralChunkToolCall
	NeutralChunkCompleted
	NeutralChunkError
	// 仅供回放观察器关联终帧才补全的密文，下游不能再次发出工具调用。
	neutralChunkReplayTool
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
	// RawItem 透传供同通道加密推理状态缓存的原样对象（如 Responses reasoning item）。
	RawItem jsonwire.Object
	// replayOrder 仅在 Responses 终帧补齐密文时记录对应工具的前缀顺序。
	replayOrder []string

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
	ModelID    string
	ResponseID string

	// Error
	ErrMessage string
	ErrStatus  int
}

// NeutralFinishReason 把各家 finish_reason 归一为 STOP / MAX_TOKENS / TOOL_CALL / SAFETY / OTHER。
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

// IsRestrictedFinishReason 标识应保留原结束原因、禁止纠偏续发的受限响应。
func IsRestrictedFinishReason(reason *string) bool {
	switch NeutralFinishReason(reason) {
	case "MAX_TOKENS", "SAFETY":
		return true
	}
	return false
}

// IsNormalNeutralFinishReason 判定是否为正常终止（STOP / TOOL_CALL）。
func IsNormalNeutralFinishReason(reason *string) bool {
	normalized := NeutralFinishReason(reason)
	return normalized == "STOP" || normalized == "TOOL_CALL"
}

// upstreamError 表达 Chat、Gemini 与 Responses 的协议错误。
type upstreamError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Type    string `json:"type,omitempty"`
}

func (c NeutralChunk) errorMessage() string {
	return cmp.Or(c.ErrMessage, "上游响应异常")
}

// Chat 与 Gemini 补齐缺失状态码，Responses 保留上游原值。
func (c NeutralChunk) upstreamError() upstreamError {
	return upstreamError{Code: cmp.Or(c.ErrStatus, 502), Message: c.errorMessage()}
}

const doneFrame = "data: [DONE]\n\n"
