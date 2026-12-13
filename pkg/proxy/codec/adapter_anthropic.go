package codec

import (
	"encoding/json"
	"fmt"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// Anthropic Messages 请求体构造。
//
// 顶层 system、messages 内容块（text / image / document / tool_use / tool_result）、
// max_tokens 必填与思考预算钳位、开启 thinking 时清洗采样参数。

// anthropicDefaultMaxTokens Anthropic 协议要求 max_tokens 必填，缺省 4096。
const anthropicDefaultMaxTokens = 4096

// anthropicMinThinkingBudget 思考预算下限。
const anthropicMinThinkingBudget = 1024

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

// BuildAnthropicRequestBody 构造 Anthropic Messages 上游请求体。
func BuildAnthropicRequestBody(req *NeutralRequest, exec *ResolvedExecution, diag *model.DiagnosticCollector) ([]byte, error) {
	messages := make([]any, 0, len(req.Messages)+len(req.HistoryUpdates))
	appendAnthropicMsg := func(encoded map[string]any) {
		if encoded == nil {
			return
		}
		if len(messages) > 0 {
			last := messages[len(messages)-1].(map[string]any)
			if last["role"] == encoded["role"] {
				last["content"] = append(last["content"].([]any), encoded["content"].([]any)...)
				return
			}
		}
		messages = append(messages, encoded)
	}
	appendAnthropicUpdate := func(text string) {
		appendAnthropicMsg(map[string]any{
			"role":    "user",
			"content": []any{map[string]any{"type": "text", "text": text}},
		})
	}
	nextUpdate := 0
	for msgIdx, message := range req.Messages {
		if message.Role != NeutralRoleTool {
			nextUpdate = applyHistoryUpdatesAt(nextUpdate, req.HistoryUpdates, msgIdx, appendAnthropicUpdate)
		}
		if message.Role == NeutralRoleSystem {
			continue
		}
		encoded, err := encodeAnthropicMessage(message)
		if err != nil {
			return nil, err
		}
		appendAnthropicMsg(encoded)
	}
	applyHistoryUpdatesAt(nextUpdate, req.HistoryUpdates, len(req.Messages), appendAnthropicUpdate)

	body := map[string]any{
		"model":    req.TargetModelID,
		"messages": messages,
		"stream":   req.Stream,
	}
	if req.SystemPrompt != "" {
		if req.EnablePromptCache {
			body["system"] = []any{map[string]any{
				"type":          "text",
				"text":          req.SystemPrompt,
				"cache_control": anthropicEphemeralCacheControl(),
			}}
		} else {
			body["system"] = req.SystemPrompt
		}
	}

	hasThinking := applyAnthropicThinkingAndMaxTokens(body, req, exec, diag)
	applyAnthropicSampling(body, req, exec, hasThinking, diag)

	selected, choice, err := resolveToolChoice(req)
	if err != nil {
		return nil, err
	}
	if tools := buildAnthropicTools(selected, diag); len(tools) > 0 {
		if req.EnablePromptCache {
			tools[len(tools)-1].(map[string]any)["cache_control"] = anthropicEphemeralCacheControl()
		}
		body["tools"] = tools
		if encoded := anthropicToolChoice(choice, hasThinking, diag); encoded != nil {
			body["tool_choice"] = encoded
		}
	}
	if req.EnablePromptCache {
		markAnthropicUserCacheBreakpoints(messages, 2)
	}

	mergeExtraBodyWithProtection(body, req.ExtraBody, anthropicProtectedKeys)

	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("序列化 Anthropic 请求失败: %w", err)
	}
	return raw, nil
}

func applyAnthropicThinkingAndMaxTokens(
	body map[string]any,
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
		if effectiveBudget < anthropicMinThinkingBudget {
			diag.RecordWarning(
				model.DiagnosticClaudeBudgetClamped,
				fmt.Sprintf("Claude 思考预算低于 %d 被钳位 (原值 %d)", anthropicMinThinkingBudget, budget),
				model.ProtocolAnthropicMessages,
			)
			effectiveBudget = anthropicMinThinkingBudget
		}
	}

	requestedMaxTokens := anthropicDefaultMaxTokens
	if exec != nil && exec.MaxTokens != nil {
		requestedMaxTokens = *exec.MaxTokens
	} else if req.MaxTokens != nil {
		requestedMaxTokens = *req.MaxTokens
	}
	maxTokens := requestedMaxTokens
	if effectiveBudget > 0 {
		if requestedMaxTokens <= effectiveBudget {
			maxTokens = effectiveBudget + anthropicDefaultMaxTokens
		} else if requestedMaxTokens < effectiveBudget+1 {
			maxTokens = effectiveBudget + 1
		}
	}
	body["max_tokens"] = maxTokens

	if mapping != nil {
		switch mapping.Kind {
		case "disabled":
			body["thinking"] = map[string]any{"type": "disabled"}
		case "budget_tokens":
			if budget == -1 {
				body["thinking"] = map[string]any{"type": "adaptive"}
			} else {
				body["thinking"] = map[string]any{"type": "enabled", "budget_tokens": effectiveBudget}
			}
		case "adaptive":
			body["thinking"] = map[string]any{"type": "adaptive"}
		case "effort":
			body["thinking"] = map[string]any{"type": "adaptive"}
			if effort, ok := mapping.Value.(string); ok && effort != "" {
				body["output_config"] = map[string]any{"effort": effort}
			}
		}
	}
	return mapping != nil && mapping.Kind != "disabled"
}

// encodeAnthropicMessage 编码单条消息为 Anthropic messages 元素。
func encodeAnthropicMessage(message NeutralMessage) (map[string]any, error) {
	role := "user"
	if message.Role == NeutralRoleAssistant {
		role = "assistant"
	}

	blocks := make([]any, 0, len(message.Contents))
	for _, content := range message.Contents {
		switch content.Kind {
		case NeutralContentText:
			if content.Text == "" {
				continue
			}
			blocks = append(blocks, map[string]any{"type": "text", "text": content.Text})
		case NeutralContentThinking:
			return nil, fmt.Errorf("跨协议可见思考文本缺少 Anthropic 有效签名，不能回放为 thinking 块")
		case NeutralContentImage:
			if content.Data == "" {
				return nil, fmt.Errorf("Anthropic 图片缺少可转换的 base64 数据")
			}
			blockType := "document"
			if len(content.MimeType) >= 6 && content.MimeType[:6] == "image/" {
				blockType = "image"
			}
			blocks = append(blocks, map[string]any{
				"type": blockType,
				"source": map[string]any{
					"type":       "base64",
					"media_type": content.MimeType,
					"data":       content.Data,
				},
			})
		case NeutralContentToolResult:
			role = "user"
			blocks = append(blocks, map[string]any{
				"type":        "tool_result",
				"tool_use_id": content.ToolCallID,
				"content":     content.Text,
			})
		case NeutralContentToolCall:
			input := map[string]any{}
			if content.Arguments != "" {
				if err := json.Unmarshal([]byte(content.Arguments), &input); err != nil {
					return nil, fmt.Errorf("Anthropic 工具 %s 参数不是合法 JSON: %w", content.ToolName, err)
				}
			}
			blocks = append(blocks, map[string]any{
				"type":  "tool_use",
				"id":    content.ToolCallID,
				"name":  content.ToolName,
				"input": input,
			})
		}
	}

	if len(blocks) == 0 {
		return nil, nil
	}
	return map[string]any{"role": role, "content": blocks}, nil
}

func firstToolResult(contents []NeutralContent) *NeutralContent {
	for i := range contents {
		if contents[i].Kind == NeutralContentToolResult {
			return &contents[i]
		}
	}
	return nil
}

func buildAnthropicTools(tools []NeutralToolDefinition, diag *model.DiagnosticCollector) []any {
	result := make([]any, 0, len(tools))
	for _, tool := range tools {
		if tool.Kind != "" && tool.Kind != NeutralToolFunction {
			continue
		}
		schema := normalizeToolDefinitionParameters(tool, model.ProtocolAnthropicMessages, diag)
		result = append(result, map[string]any{
			"name":         tool.Name,
			"description":  tool.Description,
			"input_schema": schema,
		})
	}
	return result
}

func anthropicEphemeralCacheControl() map[string]any {
	return map[string]any{"type": "ephemeral"}
}

// markAnthropicUserCacheBreakpoints 为最近最多 maxBreakpoints 条 user 消息的最后一个可缓存内容块
// 注入 cache_control: {type: ephemeral}，配合 tools 末项与 system 块，总断点严格不超过 Anthropic 的 4 个上限。
func markAnthropicUserCacheBreakpoints(messages []any, maxBreakpoints int) {
	marked := 0
	for i := len(messages) - 1; i >= 0 && marked < maxBreakpoints; i-- {
		msg, ok := messages[i].(map[string]any)
		if !ok || msg["role"] != "user" {
			continue
		}
		blocks, ok := msg["content"].([]any)
		if !ok {
			continue
		}
		for j := len(blocks) - 1; j >= 0; j-- {
			block, ok := blocks[j].(map[string]any)
			if !ok || !isAnthropicCacheableBlock(block) {
				continue
			}
			block["cache_control"] = anthropicEphemeralCacheControl()
			marked++
			break
		}
	}
}

func isAnthropicCacheableBlock(block map[string]any) bool {
	blockType, _ := block["type"].(string)
	switch blockType {
	case "text":
		text, _ := block["text"].(string)
		return text != ""
	case "tool_result", "image", "document":
		return true
	default:
		return false
	}
}

func anthropicToolChoice(choice *NeutralToolChoice, hasThinking bool, diag *model.DiagnosticCollector) any {
	if choice == nil {
		return nil
	}
	switch choice.Mode {
	case NeutralToolChoiceNone:
		return map[string]any{"type": "none"}
	case NeutralToolChoiceRequired:
		if hasThinking {
			diag.RecordWarning(model.DiagnosticUnsupportedToolChoice, "Anthropic 开启 thinking 时不支持强制 tool_choice=any，已放宽为 auto", model.ProtocolAnthropicMessages)
			return nil
		}
		return map[string]any{"type": "any"}
	case NeutralToolChoiceTool:
		if hasThinking {
			diag.RecordWarning(model.DiagnosticUnsupportedToolChoice, "Anthropic 开启 thinking 时不支持指定 tool_choice，已放宽为 auto", model.ProtocolAnthropicMessages)
			return nil
		}
		if choice.ToolName != "" {
			return map[string]any{"type": "tool", "name": choice.ToolName}
		}
	}
	return nil
}

// mergeExtraBodyWithProtection 合并透传字段，跳过协议骨架字段。
func mergeExtraBodyWithProtection(body map[string]any, extra map[string]any, protected map[string]struct{}) {
	for key, value := range extra {
		if _, skip := protected[key]; skip {
			continue
		}
		body[key] = value
	}
}

func applyAnthropicSampling(body map[string]any, req *NeutralRequest, exec *ResolvedExecution, thinking bool, diag *model.DiagnosticCollector) {
	temperature, topP := req.Temperature, req.TopP
	if exec != nil {
		temperature, topP = exec.Temperature, exec.TopP
	}
	if thinking {
		if temperature != nil || topP != nil {
			diag.RecordWarning(
				model.DiagnosticAnthropicSamplingStripped,
				"Anthropic 开启 thinking 时清洗了 temperature/top_p 采样参数",
				model.ProtocolAnthropicMessages,
			)
		}
		return
	}
	if temperature != nil {
		body["temperature"] = *temperature
	}
	if topP != nil {
		body["top_p"] = *topP
	}
}
