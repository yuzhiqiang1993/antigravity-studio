package proxy

import (
	"encoding/json"
	"fmt"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// OpenAI Responses 请求体构造。
//
// 1:1 对齐 CMP `OpenAiResponsesCodec.buildRequestBody`：
// input 数组（message / function_call / function_call_output）、instructions、
// 扁平化工具定义与 max_output_tokens。

var responsesProtectedKeys = map[string]struct{}{
	"model":             {},
	"input":             {},
	"instructions":      {},
	"tools":             {},
	"stream":            {},
	"max_output_tokens": {},
}

// BuildOpenAIResponsesRequestBody 构造 Responses 上游请求体。
func BuildOpenAIResponsesRequestBody(req *NeutralRequest, exec *ResolvedExecution, diag *model.DiagnosticCollector) ([]byte, error) {
	input := make([]any, 0, len(req.Messages))
	for _, message := range req.Messages {
		items, err := encodeResponsesMessage(message)
		if err != nil {
			return nil, err
		}
		input = append(input, items...)
	}

	body := map[string]any{
		"model":  req.TargetModelID,
		"input":  input,
		"stream": req.Stream,
	}
	if req.SystemPrompt != "" {
		body["instructions"] = req.SystemPrompt
	}
	if exec != nil {
		if exec.Temperature != nil {
			body["temperature"] = *exec.Temperature
		}
		if exec.MaxTokens != nil {
			body["max_output_tokens"] = *exec.MaxTokens
		}
	} else {
		if req.Temperature != nil {
			body["temperature"] = *req.Temperature
		}
		if req.MaxTokens != nil {
			body["max_output_tokens"] = *req.MaxTokens
		}
	}

	if tools := buildResponsesTools(req.Tools, diag); len(tools) > 0 {
		body["tools"] = tools
	}

	mergeExtraBodyWithProtection(body, req.ExtraBody, responsesProtectedKeys)

	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("序列化 Responses 请求失败: %w", err)
	}
	return raw, nil
}

// encodeResponsesMessage 把单条中立消息编码为 Responses input 条目。
func encodeResponsesMessage(message NeutralMessage) ([]any, error) {
	if result := firstToolResult(message.Contents); result != nil {
		return []any{map[string]any{
			"type":    "function_call_output",
			"call_id": result.ToolCallID,
			"output":  result.Text,
		}}, nil
	}

	role := "user"
	if message.Role == NeutralRoleAssistant {
		role = "assistant"
	}

	items := make([]any, 0, 2)
	content := make([]any, 0, 2)
	for _, block := range message.Contents {
		switch block.Kind {
		case NeutralContentText:
			if block.Text == "" {
				continue
			}
			partType := "input_text"
			if role == "assistant" {
				partType = "output_text"
			}
			content = append(content, map[string]any{"type": partType, "text": block.Text})
		case NeutralContentImage:
			content = append(content, map[string]any{
				"type":      "input_image",
				"image_url": fmt.Sprintf("data:%s;base64,%s", block.MimeType, block.Data),
			})
		case NeutralContentToolCall:
			items = append(items, map[string]any{
				"type":      "function_call",
				"call_id":   block.ToolCallID,
				"name":      block.ToolName,
				"arguments": block.Arguments,
			})
		}
	}
	if len(content) > 0 {
		items = append([]any{map[string]any{"role": role, "content": content}}, items...)
	}
	return items, nil
}

func buildResponsesTools(tools []NeutralToolDefinition, diag *model.DiagnosticCollector) []any {
	result := make([]any, 0, len(tools))
	for _, tool := range tools {
		if tool.Kind != "" && tool.Kind != NeutralToolFunction {
			continue
		}
		parameters := tool.Parameters
		if parameters == nil {
			parameters = map[string]any{"type": "object", "properties": map[string]any{}}
		} else if normalized, ok := NormalizeJSONSchema(parameters).(map[string]any); ok {
			if SchemaChanged(parameters, normalized) {
				diag.RecordWarning(
					model.DiagnosticToolSchemaSanitized,
					fmt.Sprintf("工具 '%s' 参数 Schema 被规范化清理", tool.Name),
					model.ProtocolOpenAIResponses,
				)
			}
			parameters = normalized
		}
		result = append(result, map[string]any{
			"type":        "function",
			"name":        tool.Name,
			"description": tool.Description,
			"parameters":  parameters,
		})
	}
	return result
}
