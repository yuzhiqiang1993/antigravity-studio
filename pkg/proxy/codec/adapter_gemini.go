package codec

import (
	"encoding/json"
	"fmt"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// Gemini GenerateContent 请求体构造。
//
// contents 角色映射（assistant → model）、functionCall/functionResponse、
// inlineData、systemInstruction 与 generationConfig（含 thinkingConfig）。

// geminiProtectedKeys 不允许被 extra_body 覆盖的字段。
var geminiProtectedKeys = map[string]struct{}{
	"model":              {},
	"contents":           {},
	"systemInstruction":  {},
	"system_instruction": {},
	"tools":              {},
	"toolConfig":         {},
	"tool_config":        {},
	"generationConfig":   {},
	"generation_config":  {},
}

// BuildGeminiRequestBody 构造 Gemini GenerateContent 上游请求体。
func BuildGeminiRequestBody(req *NeutralRequest, exec *ResolvedExecution) ([]byte, error) {
	contents := make([]any, 0, len(req.Messages))
	for _, message := range req.Messages {
		encoded, err := encodeGeminiMessage(message)
		if err != nil {
			return nil, err
		}
		if encoded == nil {
			continue
		}
		if len(contents) > 0 {
			last := contents[len(contents)-1].(map[string]any)
			if last["role"] == encoded["role"] {
				last["parts"] = append(last["parts"].([]any), encoded["parts"].([]any)...)
				continue
			}
		}
		contents = append(contents, encoded)
	}

	body := map[string]any{"contents": contents}
	if req.SystemPrompt != "" {
		body["systemInstruction"] = map[string]any{
			"parts": []any{map[string]any{"text": req.SystemPrompt}},
		}
	}
	selected, choice, err := resolveToolChoice(req)
	if err != nil {
		return nil, err
	}
	tools, err := buildGeminiTools(selected)
	if err != nil {
		return nil, err
	}
	if len(tools) > 0 {
		body["tools"] = tools
		if choice != nil {
			body["toolConfig"] = map[string]any{"functionCallingConfig": geminiToolChoice(choice)}
		}
	}

	generation := map[string]any{}
	if exec != nil {
		if exec.Temperature != nil {
			generation["temperature"] = *exec.Temperature
		}
		if exec.MaxTokens != nil {
			generation["maxOutputTokens"] = *exec.MaxTokens
		}
		if exec.TopP != nil {
			generation["topP"] = *exec.TopP
		}
		if exec.TopK != nil {
			generation["topK"] = *exec.TopK
		}
		if exec.ReasoningMapping != nil && exec.ReasoningMapping.Kind == "budget_tokens" {
			if budget, ok := exec.ReasoningMapping.Value.(float64); ok && budget > 0 {
				generation["thinkingConfig"] = map[string]any{"thinkingBudget": int(budget)}
			}
		}
		if exec.IncludeThoughts != nil {
			config, _ := generation["thinkingConfig"].(map[string]any)
			if config == nil {
				config = map[string]any{}
			}
			config["includeThoughts"] = *exec.IncludeThoughts
			generation["thinkingConfig"] = config
		}
	} else {
		if req.Temperature != nil {
			generation["temperature"] = *req.Temperature
		}
		if req.MaxTokens != nil {
			generation["maxOutputTokens"] = *req.MaxTokens
		}
		if req.TopP != nil {
			generation["topP"] = *req.TopP
		}
		if req.TopK != nil {
			generation["topK"] = *req.TopK
		}
	}
	if len(generation) > 0 {
		body["generationConfig"] = generation
	}

	mergeExtraBodyWithProtection(body, req.ExtraBody, geminiProtectedKeys)

	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("序列化 Gemini 请求失败: %w", err)
	}
	return raw, nil
}

// encodeGeminiMessage 编码单条消息为 Gemini contents 元素。
func encodeGeminiMessage(message NeutralMessage) (map[string]any, error) {
	role := "user"
	if message.Role == NeutralRoleAssistant {
		role = "model"
	}

	parts := make([]any, 0, len(message.Contents))
	for _, content := range message.Contents {
		switch content.Kind {
		case NeutralContentText:
			if content.Text != "" {
				parts = append(parts, map[string]any{"text": content.Text})
			}
		case NeutralContentThinking:
			if content.Signature != nil && *content.Signature != "" {
				return nil, fmt.Errorf("跨协议思考签名不能冒充 Gemini thoughtSignature")
			}
			if content.Text != "" {
				parts = append(parts, map[string]any{"text": content.Text, "thought": true})
			}
		case NeutralContentImage:
			if content.Data == "" {
				return nil, fmt.Errorf("Gemini 图片缺少可转换的 base64 数据")
			}
			parts = append(parts, map[string]any{
				"inlineData": map[string]any{"mimeType": content.MimeType, "data": content.Data},
			})
		case NeutralContentToolResult:
			if content.ToolName == "" {
				return nil, fmt.Errorf("Gemini functionResponse 缺少可关联的工具名称")
			}
			response := map[string]any{}
			if content.Text != "" {
				if err := json.Unmarshal([]byte(content.Text), &response); err != nil {
					response = map[string]any{"result": content.Text}
				}
			}
			functionResponse := map[string]any{"name": content.ToolName, "response": response}
			if content.ToolCallID != "" {
				functionResponse["id"] = content.ToolCallID
			}
			role = "user"
			parts = append(parts, map[string]any{"functionResponse": functionResponse})
		case NeutralContentToolCall:
			args := map[string]any{}
			if content.Arguments != "" {
				if err := json.Unmarshal([]byte(content.Arguments), &args); err != nil {
					return nil, fmt.Errorf("Gemini 工具 %s 参数不是合法 JSON: %w", content.ToolName, err)
				}
			}
			functionCall := map[string]any{"name": content.ToolName, "args": args}
			if content.ToolCallID != "" {
				functionCall["id"] = content.ToolCallID
			}
			parts = append(parts, map[string]any{"functionCall": functionCall})
		}
	}

	if len(parts) == 0 {
		return nil, nil
	}
	return map[string]any{"role": role, "parts": parts}, nil
}

func geminiToolChoice(choice *NeutralToolChoice) map[string]any {
	// allowedFunctionNames 仅适用于 ANY，AUTO 通过裁剪函数声明限制范围。
	config := map[string]any{"mode": "AUTO"}
	switch choice.Mode {
	case NeutralToolChoiceNone:
		config["mode"] = "NONE"
	case NeutralToolChoiceTool, NeutralToolChoiceRequired:
		config["mode"] = "ANY"
		if choice.AllowedNames != nil {
			config["allowedFunctionNames"] = choice.AllowedNames
		}
	}
	return config
}

func buildGeminiTools(tools []NeutralToolDefinition) ([]any, error) {
	declarations := make([]any, 0, len(tools))
	for _, tool := range tools {
		if tool.Kind != "" && tool.Kind != NeutralToolFunction {
			continue
		}
		schema, err := normalizeToolDefinitionParameters(tool, model.ProtocolGeminiGenerateContent, nil)
		if err != nil {
			return nil, err
		}
		declarations = append(declarations, map[string]any{
			"name":        tool.Name,
			"description": tool.Description,
			"parameters":  schema,
		})
	}
	if len(declarations) == 0 {
		return nil, nil
	}
	return []any{map[string]any{"functionDeclarations": declarations}}, nil
}
