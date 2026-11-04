package proxy

import (
	"encoding/json"
	"fmt"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// Anthropic Messages 请求体构造。
//
// 1:1 对齐 CMP `proxy/adapters/AnthropicAdapter.buildRequestBody`：
// 顶层 system、messages 内容块（text / image / document / tool_use / tool_result）、
// max_tokens 必填与思考预算钳位、开启 thinking 时清洗采样参数。

// anthropicDefaultMaxTokens Anthropic 协议要求 max_tokens 必填，缺省 4096（对齐 CMP）。
const anthropicDefaultMaxTokens = 4096

// anthropicMinThinkingBudget 思考预算下限（对齐 CMP 钳位规则）。
const anthropicMinThinkingBudget = 1024

// anthropicProtectedKeys 不允许被 extra_body 覆盖的字段。
var anthropicProtectedKeys = map[string]struct{}{
	"model":      {},
	"messages":   {},
	"max_tokens": {},
	"stream":     {},
	"system":     {},
	"tools":      {},
}

// BuildAnthropicRequestBody 构造 Anthropic Messages 上游请求体。
func BuildAnthropicRequestBody(req *NeutralRequest, exec *ResolvedExecution, diag *model.DiagnosticCollector) ([]byte, error) {
	messages := make([]any, 0, len(req.Messages))
	for _, message := range req.Messages {
		if message.Role == NeutralRoleSystem {
			continue
		}
		encoded, err := encodeAnthropicMessage(message)
		if err != nil {
			return nil, err
		}
		if encoded == nil {
			continue
		}
		if len(messages) > 0 {
			last := messages[len(messages)-1].(map[string]any)
			if last["role"] == encoded["role"] {
				last["content"] = append(last["content"].([]any), encoded["content"].([]any)...)
				continue
			}
		}
		messages = append(messages, encoded)
	}

	// 思考档位解析（budget_tokens / adaptive / effort / disabled）
	mapping := (*model.ReasoningMapping)(nil)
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

	hasThinking := mapping != nil && mapping.Kind != "disabled"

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

	body := map[string]any{
		"model":      req.TargetModelID,
		"messages":   messages,
		"max_tokens": maxTokens,
		"stream":     req.Stream,
	}
	if req.SystemPrompt != "" {
		body["system"] = req.SystemPrompt
	}

	// 开启 thinking 时 Anthropic 不接受自定义采样参数
	samplingProvided := false
	if exec != nil {
		samplingProvided = exec.Temperature != nil || exec.TopP != nil
	} else {
		samplingProvided = req.Temperature != nil || req.TopP != nil
	}
	if hasThinking && samplingProvided {
		diag.RecordWarning(
			model.DiagnosticAnthropicSamplingStripped,
			"Anthropic 开启 thinking 时清洗了 temperature/top_p 采样参数",
			model.ProtocolAnthropicMessages,
		)
	}
	if !hasThinking {
		if exec != nil {
			if exec.Temperature != nil {
				body["temperature"] = *exec.Temperature
			}
			if exec.TopP != nil {
				body["top_p"] = *exec.TopP
			}
		} else {
			if req.Temperature != nil {
				body["temperature"] = *req.Temperature
			}
			if req.TopP != nil {
				body["top_p"] = *req.TopP
			}
		}
	}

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

	if tools := buildAnthropicTools(req.Tools); len(tools) > 0 {
		body["tools"] = tools
	}

	mergeExtraBodyWithProtection(body, req.ExtraBody, anthropicProtectedKeys)

	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("序列化 Anthropic 请求失败: %w", err)
	}
	return raw, nil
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

func buildAnthropicTools(tools []NeutralToolDefinition) []any {
	result := make([]any, 0, len(tools))
	for _, tool := range tools {
		if tool.Kind != "" && tool.Kind != NeutralToolFunction {
			continue
		}
		schema := tool.Parameters
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		result = append(result, map[string]any{
			"name":         tool.Name,
			"description":  tool.Description,
			"input_schema": schema,
		})
	}
	return result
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
