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

type geminiRequest struct {
	Contents   []geminiContent                `json:"contents"`
	Generation geminiGeneration               `json:"generationConfig,omitzero"`
	System     *geminiInstruction             `json:"systemInstruction,omitempty"`
	ToolConfig map[string]geminiCallingConfig `json:"toolConfig,omitempty"`
	Tools      []map[string][]functionSpec    `json:"tools,omitempty"`
}

type geminiGeneration struct {
	MaxTokens   *int           `json:"maxOutputTokens,omitempty"`
	Temperature *float64       `json:"temperature,omitempty"`
	Thinking    geminiThinking `json:"thinkingConfig,omitzero"`
	TopK        *int           `json:"topK,omitempty"`
	TopP        *float64       `json:"topP,omitempty"`
}

type geminiThinking struct {
	Include *bool `json:"includeThoughts,omitempty"`
	Budget  *int  `json:"thinkingBudget,omitempty"`
}

type geminiInstruction struct {
	Parts []geminiPart `json:"parts"`
}

type geminiCallingConfig struct {
	Allowed []string `json:"allowedFunctionNames,omitzero"`
	Mode    string   `json:"mode"`
}

type geminiFunctionResponse struct {
	ID       string          `json:"id,omitempty"`
	Name     string          `json:"name"`
	Response json.RawMessage `json:"response"`
}

// BuildGeminiRequestBody 构造 Gemini GenerateContent 上游请求体。
func BuildGeminiRequestBody(req *NeutralRequest, exec *ResolvedExecution) ([]byte, error) {
	contents := make([]geminiContent, 0, len(req.Messages))
	for _, message := range req.Messages {
		encoded, err := encodeGeminiMessage(message)
		if err != nil {
			return nil, err
		}
		if len(encoded.Parts) == 0 {
			continue
		}
		if last := len(contents) - 1; last >= 0 && contents[last].Role == encoded.Role {
			contents[last].Parts = append(contents[last].Parts, encoded.Parts...)
		} else {
			contents = append(contents, encoded)
		}
	}
	body := geminiRequest{Contents: contents}
	if req.SystemPrompt != "" {
		body.System = &geminiInstruction{Parts: []geminiPart{{Text: &req.SystemPrompt}}}
	}
	selected, choice, err := resolveToolChoice(req)
	if err != nil {
		return nil, err
	}
	body.Tools, err = buildGeminiTools(selected)
	if err != nil {
		return nil, err
	}
	if len(body.Tools) > 0 && choice != nil {
		body.ToolConfig = map[string]geminiCallingConfig{"functionCallingConfig": geminiToolChoice(choice)}
	}
	options := req.sampling(exec)
	body.Generation = geminiGeneration{MaxTokens: options.maxTokens, Temperature: options.temperature, TopP: options.topP, TopK: options.topK}
	if exec != nil {
		body.Generation.Thinking.Include = exec.IncludeThoughts
		if mapping := exec.ReasoningMapping; mapping != nil && mapping.Kind == "budget_tokens" {
			if budget, ok := mapping.DeclaredBudget(); ok && budget > 0 {
				body.Generation.Thinking.Budget = new(int(budget))
			}
		}
	}
	raw, err := marshalProviderRequest(body, req.ExtraBody, geminiProtectedKeys)
	if err != nil {
		return nil, fmt.Errorf("序列化 Gemini 请求失败: %w", err)
	}
	return raw, nil
}

func encodeGeminiMessage(message NeutralMessage) (geminiContent, error) {
	out := geminiContent{Role: "user", Parts: make([]geminiPart, 0, len(message.Contents))}
	if message.Role == NeutralRoleAssistant {
		out.Role = "model"
	}
	for _, content := range message.Contents {
		var part geminiPart
		switch content.Kind {
		case NeutralContentText, NeutralContentThinking:
			part.Thought = content.Kind == NeutralContentThinking
			if part.Thought && content.Signature != nil && *content.Signature != "" {
				return geminiContent{}, fmt.Errorf("跨协议思考签名不能冒充 Gemini thoughtSignature")
			}
			if content.Text == "" {
				continue
			}
			part.Text = new(content.Text)
		case NeutralContentImage:
			if content.Data == "" {
				return geminiContent{}, fmt.Errorf("Gemini 图片缺少可转换的 base64 数据")
			}
			part.InlineData = &geminiInlineData{MimeType: content.MimeType, Data: content.Data}
		case NeutralContentToolResult:
			if content.ToolName == "" {
				return geminiContent{}, fmt.Errorf("Gemini functionResponse 缺少可关联的工具名称")
			}
			response, err := toolObject(content.Text)
			if err != nil {
				response, _ = json.Marshal(map[string]string{"result": content.Text})
			}
			part.FunctionResponse = &geminiFunctionResponse{ID: content.ToolCallID, Name: content.ToolName, Response: response}
			out.Role = "user"
		case NeutralContentToolCall:
			args, err := toolObject(content.Arguments)
			if err != nil {
				return geminiContent{}, fmt.Errorf("Gemini 工具 %s 参数不是合法 JSON: %w", content.ToolName, err)
			}
			part.FunctionCall = &geminiFunctionCall{Name: content.ToolName, ID: content.ToolCallID, Args: args}
		default:
			continue
		}
		out.Parts = append(out.Parts, part)
	}
	return out, nil
}

func geminiToolChoice(choice *NeutralToolChoice) geminiCallingConfig {
	// allowedFunctionNames 仅适用于 ANY，AUTO 通过裁剪函数声明限制范围。
	switch choice.Mode {
	case NeutralToolChoiceNone:
		return geminiCallingConfig{Mode: "NONE"}
	case NeutralToolChoiceTool, NeutralToolChoiceRequired:
		return geminiCallingConfig{Mode: "ANY", Allowed: choice.AllowedNames}
	default:
		return geminiCallingConfig{Mode: "AUTO"}
	}
}

func buildGeminiTools(tools []NeutralToolDefinition) ([]map[string][]functionSpec, error) {
	declarations := make([]functionSpec, 0, len(tools))
	for _, tool := range tools {
		if tool.Kind != "" && tool.Kind != NeutralToolFunction {
			continue
		}
		schema, err := normalizeToolDefinitionParameters(tool, model.ProtocolGeminiGenerateContent, nil)
		if err != nil {
			return nil, err
		}
		declarations = append(declarations, functionSpec{Name: tool.Name, Description: tool.Description, Parameters: schema})
	}
	if len(declarations) == 0 {
		return nil, nil
	}
	return []map[string][]functionSpec{{"functionDeclarations": declarations}}, nil
}
