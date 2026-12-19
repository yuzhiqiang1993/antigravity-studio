package codec

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// Anthropic Messages 请求体构造。
//
// 顶层 system、messages 内容块（text / image / document / tool_use / tool_result）、
// max_tokens 必填与思考预算钳位、开启 thinking 时清洗采样参数。

// anthropicProtectedKeys 不允许被 extra_body 覆盖的字段。
var anthropicProtectedKeys = map[string]struct{}{
	"model":       {},
	"messages":    {},
	"max_tokens":  {},
	"stream":      {},
	"system":      {},
	"tools":       {},
	"tool_choice": {},
}

type anthropicRequest struct {
	MaxTokens    int                     `json:"max_tokens"`
	Messages     []anthropicInputMessage `json:"messages"`
	Model        string                  `json:"model"`
	OutputConfig map[string]string       `json:"output_config,omitempty"`
	Stream       bool                    `json:"stream"`
	System       json.RawMessage         `json:"system,omitempty"`
	Temperature  *float64                `json:"temperature,omitempty"`
	Thinking     *anthropicThinking      `json:"thinking,omitempty"`
	Choice       map[string]string       `json:"tool_choice,omitempty"`
	Tools        []anthropicTool         `json:"tools,omitempty"`
	TopP         *float64                `json:"top_p,omitempty"`
}

type anthropicThinking struct {
	Budget *int   `json:"budget_tokens,omitempty"`
	Type   string `json:"type"`
}

type anthropicTool struct {
	Cache       map[string]string `json:"cache_control,omitempty"`
	Description string            `json:"description"`
	Schema      jsonwire.Object   `json:"input_schema"`
	Name        string            `json:"name"`
}

type anthropicInputMessage struct {
	Content []anthropicInputBlock `json:"content"`
	Role    string                `json:"role"`
}

type anthropicInputBlock struct {
	Cache     map[string]string `json:"cache_control,omitempty"`
	Content   *string           `json:"content,omitempty"`
	ID        *string           `json:"id,omitempty"`
	Input     json.RawMessage   `json:"input,omitempty"`
	Name      *string           `json:"name,omitempty"`
	Source    map[string]string `json:"source,omitempty"`
	Text      string            `json:"text,omitempty"`
	ToolUseID *string           `json:"tool_use_id,omitempty"`
	Type      string            `json:"type"`
}

// BuildAnthropicRequestBody 构造 Anthropic Messages 上游请求体。
func BuildAnthropicRequestBody(req *NeutralRequest, exec *ResolvedExecution, diag *model.DiagnosticCollector) ([]byte, error) {
	body := anthropicRequest{Model: req.TargetModelID, Stream: req.Stream, Messages: make([]anthropicInputMessage, 0, len(req.Messages)+len(req.HistoryUpdates))}
	appendMessage := func(msg anthropicInputMessage) {
		if len(msg.Content) == 0 {
			return
		}
		if last := len(body.Messages) - 1; last >= 0 && body.Messages[last].Role == msg.Role {
			body.Messages[last].Content = append(body.Messages[last].Content, msg.Content...)
		} else {
			body.Messages = append(body.Messages, msg)
		}
	}
	appendUpdate := func(text string) {
		appendMessage(anthropicInputMessage{Role: "user", Content: []anthropicInputBlock{{Type: "text", Text: text}}})
	}
	nextUpdate := 0
	for idx, message := range req.Messages {
		if message.Role != NeutralRoleTool {
			nextUpdate = applyHistoryUpdatesAt(nextUpdate, req.HistoryUpdates, idx, appendUpdate)
		}
		if message.Role == NeutralRoleSystem {
			continue
		}
		encoded, err := encodeAnthropicMessage(message)
		if err != nil {
			return nil, err
		}
		appendMessage(encoded)
	}
	applyHistoryUpdatesAt(nextUpdate, req.HistoryUpdates, len(req.Messages), appendUpdate)
	if req.SystemPrompt != "" {
		if req.EnablePromptCache {
			body.System, _ = json.Marshal([]anthropicInputBlock{{Type: "text", Text: req.SystemPrompt, Cache: anthropicEphemeralCacheControl()}})
		} else {
			body.System = jsonwire.Scalar(req.SystemPrompt)
		}
	}
	hasThinking := applyAnthropicThinkingAndMaxTokens(&body, req, exec, diag)
	applyAnthropicSampling(&body, req, exec, hasThinking, diag)
	selected, choice, err := resolveToolChoice(req)
	if err != nil {
		return nil, err
	}
	body.Tools, err = buildAnthropicTools(selected, diag)
	if err != nil {
		return nil, err
	}
	if len(body.Tools) > 0 {
		if req.EnablePromptCache {
			body.Tools[len(body.Tools)-1].Cache = anthropicEphemeralCacheControl()
		}
		body.Choice = anthropicToolChoice(choice, hasThinking, diag)
	}
	if req.EnablePromptCache {
		markAnthropicUserCacheBreakpoints(body.Messages, 2)
	}
	raw, err := marshalProviderRequest(body, req.ExtraBody, anthropicProtectedKeys)
	if err != nil {
		return nil, fmt.Errorf("序列化 Anthropic 请求失败: %w", err)
	}
	return raw, nil
}

func applyAnthropicThinkingAndMaxTokens(
	body *anthropicRequest,
	req *NeutralRequest,
	exec *ResolvedExecution,
	diag *model.DiagnosticCollector,
) bool {
	var mapping *model.ReasoningMapping
	budget := 0
	hasBudget := false
	if exec != nil {
		mapping = exec.ReasoningMapping
		if exec.EffectiveBudget != nil {
			budget = *exec.EffectiveBudget
			hasBudget = true
		}
	}
	if mapping != nil && mapping.Kind == "budget_tokens" {
		if raw, ok := mapping.Value.(float64); ok {
			budget = int(raw)
			hasBudget = true
		}
	}
	effectiveBudget := 0
	if hasBudget && budget != -1 {
		effectiveBudget = budget
		if effectiveBudget < model.AnthropicMinThinkingBudget {
			diag.RecordWarning(
				model.DiagnosticClaudeBudgetClamped,
				fmt.Sprintf("Claude 思考预算低于 %d 被钳位 (原值 %d)", model.AnthropicMinThinkingBudget, budget),
				model.ProtocolAnthropicMessages,
			)
			effectiveBudget = model.AnthropicMinThinkingBudget
		}
	}

	requested := req.MaxTokens
	if exec != nil && exec.MaxTokens != nil {
		requested = exec.MaxTokens
	}
	body.MaxTokens = model.AnthropicMaxTokens(requested, effectiveBudget)

	if mapping != nil {
		switch mapping.Kind {
		case "disabled":
			body.Thinking = &anthropicThinking{Type: "disabled"}
		case "budget_tokens":
			if budget == -1 {
				body.Thinking = &anthropicThinking{Type: "adaptive"}
			} else {
				body.Thinking = &anthropicThinking{Type: "enabled", Budget: &effectiveBudget}
			}
		case "adaptive":
			body.Thinking = &anthropicThinking{Type: "adaptive"}
		case "effort":
			body.Thinking = &anthropicThinking{Type: "adaptive"}
			if effort, ok := mapping.Value.(string); ok && effort != "" {
				body.OutputConfig = map[string]string{"effort": effort}
			}
		}
	}
	return mapping != nil && mapping.Kind != "disabled"
}

// encodeAnthropicMessage 编码单条消息为 Anthropic messages 元素。
func encodeAnthropicMessage(message NeutralMessage) (anthropicInputMessage, error) {
	out := anthropicInputMessage{Role: "user", Content: make([]anthropicInputBlock, 0, len(message.Contents))}
	if message.Role == NeutralRoleAssistant {
		out.Role = "assistant"
	}
	for _, content := range message.Contents {
		var block anthropicInputBlock
		switch content.Kind {
		case NeutralContentText:
			if content.Text == "" {
				continue
			}
			block = anthropicInputBlock{Type: "text", Text: content.Text}
		case NeutralContentThinking:
			return anthropicInputMessage{}, fmt.Errorf("跨协议可见思考文本缺少 Anthropic 有效签名，不能回放为 thinking 块")
		case NeutralContentImage:
			if content.Data == "" {
				return anthropicInputMessage{}, fmt.Errorf("Anthropic 图片缺少可转换的 base64 数据")
			}
			block.Type = "document"
			if strings.HasPrefix(content.MimeType, "image/") {
				block.Type = "image"
			}
			block.Source = map[string]string{"type": "base64", "media_type": content.MimeType, "data": content.Data}
		case NeutralContentToolResult:
			out.Role = "user"
			block = anthropicInputBlock{Type: "tool_result", ToolUseID: new(content.ToolCallID), Content: new(content.Text)}
		case NeutralContentToolCall:
			input, err := toolObject(content.Arguments)
			if err != nil {
				return anthropicInputMessage{}, fmt.Errorf("Anthropic 工具 %s 参数不是合法 JSON: %w", content.ToolName, err)
			}
			block = anthropicInputBlock{Type: "tool_use", ID: new(content.ToolCallID), Name: new(content.ToolName), Input: input}
		default:
			continue
		}
		out.Content = append(out.Content, block)
	}
	return out, nil
}

func firstToolResult(contents []NeutralContent) *NeutralContent {
	for i := range contents {
		if contents[i].Kind == NeutralContentToolResult {
			return &contents[i]
		}
	}
	return nil
}

func buildAnthropicTools(tools []NeutralToolDefinition, diag *model.DiagnosticCollector) ([]anthropicTool, error) {
	result := make([]anthropicTool, 0, len(tools))
	for _, tool := range tools {
		if tool.Kind != "" && tool.Kind != NeutralToolFunction {
			continue
		}
		schema, err := normalizeToolDefinitionParameters(tool, model.ProtocolAnthropicMessages, diag)
		if err != nil {
			return nil, err
		}
		result = append(result, anthropicTool{Name: tool.Name, Description: tool.Description, Schema: schema})
	}
	return result, nil
}

func anthropicEphemeralCacheControl() map[string]string {
	return map[string]string{"type": "ephemeral"}
}

// markAnthropicUserCacheBreakpoints 为最近最多 maxBreakpoints 条 user 消息的最后一个可缓存内容块
// 注入 cache_control: {type: ephemeral}，配合 tools 末项与 system 块，总断点严格不超过 Anthropic 的 4 个上限。
func markAnthropicUserCacheBreakpoints(messages []anthropicInputMessage, maxBreakpoints int) {
	for i := len(messages) - 1; i >= 0 && maxBreakpoints > 0; i-- {
		if messages[i].Role != "user" {
			continue
		}
		blocks := messages[i].Content
		for j := len(blocks) - 1; j >= 0; j-- {
			block := &blocks[j]
			switch block.Type {
			case "text":
				if block.Text == "" {
					continue
				}
			case "tool_result", "image", "document":
			default:
				continue
			}
			block.Cache = anthropicEphemeralCacheControl()
			maxBreakpoints--
			break
		}
	}
}

func anthropicToolChoice(choice *NeutralToolChoice, hasThinking bool, diag *model.DiagnosticCollector) map[string]string {
	if choice == nil {
		return nil
	}
	switch choice.Mode {
	case NeutralToolChoiceNone:
		return map[string]string{"type": "none"}
	case NeutralToolChoiceRequired:
		if hasThinking {
			diag.RecordWarning(model.DiagnosticUnsupportedToolChoice, "Anthropic 开启 thinking 时不支持强制 tool_choice=any，已放宽为 auto", model.ProtocolAnthropicMessages)
			return nil
		}
		return map[string]string{"type": "any"}
	case NeutralToolChoiceTool:
		if hasThinking {
			diag.RecordWarning(model.DiagnosticUnsupportedToolChoice, "Anthropic 开启 thinking 时不支持指定 tool_choice，已放宽为 auto", model.ProtocolAnthropicMessages)
			return nil
		}
		if choice.ToolName != "" {
			return map[string]string{"type": "tool", "name": choice.ToolName}
		}
	}
	return nil
}

func applyAnthropicSampling(body *anthropicRequest, req *NeutralRequest, exec *ResolvedExecution, thinking bool, diag *model.DiagnosticCollector) {
	options := req.sampling(exec)
	if thinking {
		if options.temperature != nil || options.topP != nil {
			diag.RecordWarning(
				model.DiagnosticAnthropicSamplingStripped,
				"Anthropic 开启 thinking 时清洗了 temperature/top_p 采样参数",
				model.ProtocolAnthropicMessages,
			)
		}
		return
	}
	body.Temperature, body.TopP = options.temperature, options.topP
}
