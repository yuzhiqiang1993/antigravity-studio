package codec

import (
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func isAnthropicMessages(payload, root map[string]any) bool {
	if _, ok := firstElementValue([]string{"anthropic_version"}, payload, root); ok {
		return true
	}
	if system, ok := firstElementValue([]string{"system"}, payload, root); ok {
		if _, ok := system.([]any); ok {
			return true
		}
		if _, ok := system.(string); ok {
			return true
		}
	}
	for _, value := range firstArrayValue([]string{"tools"}, payload, root) {
		if tool, ok := value.(map[string]any); ok && tool["input_schema"] != nil {
			return true
		}
	}
	for _, value := range firstArrayValue([]string{"messages"}, payload, root) {
		message, ok := value.(map[string]any)
		if !ok {
			continue
		}
		for _, value := range arrayValue(message, "content") {
			if part, ok := value.(map[string]any); ok {
				switch stringValue(part, "type") {
				case "thinking", "redacted_thinking", "tool_use", "tool_result", "image", "document":
					return true
				}
			}
		}
	}
	return false
}

func parseAnthropicNeutral(root, payload map[string]any, streamHint bool, diag *model.DiagnosticCollector) (*NeutralRequest, error) {
	req := newBaseNeutralRequest(root, payload, streamHint, []string{"model", "modelId", "model_id"}, []string{"stream"})
	req.Temperature = firstFloatValue([]string{"temperature"}, payload, root)
	req.MaxTokens = firstIntValue([]string{"max_tokens"}, payload, root)
	req.TopP = firstFloatValue([]string{"top_p"}, payload, root)

	systemPrompt, err := parseAnthropicSystemPrompt(payload, root)
	if err != nil {
		return nil, err
	}
	req.SystemPrompt = systemPrompt

	toolNames := make(map[string]string)
	for _, value := range firstArrayValue([]string{"messages"}, payload, root) {
		message, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("Anthropic messages 包含非对象项")
		}
		if err := parseAnthropicMessage(req, message, toolNames, diag); err != nil {
			return nil, err
		}
	}
	for _, value := range firstArrayValue([]string{"tools"}, payload, root) {
		tool, ok := value.(map[string]any)
		if !ok || stringValue(tool, "name") == "" || (stringValue(tool, "type") != "" && stringValue(tool, "type") != "custom") {
			return nil, fmt.Errorf("Anthropic 工具定义无法转换")
		}
		params, _ := tool["input_schema"].(map[string]any)
		req.Tools = append(req.Tools, NeutralToolDefinition{Name: stringValue(tool, "name"), Description: stringValue(tool, "description"), Parameters: params, Kind: NeutralToolFunction})
	}
	req.ToolChoice = readInboundToolChoice(payload, root)
	return req, nil
}

func parseAnthropicSystemPrompt(payload, root map[string]any) (string, error) {
	system, ok := firstElementValue([]string{"system"}, payload, root)
	if !ok {
		return "", nil
	}
	switch value := system.(type) {
	case string:
		return value, nil
	case []any:
		var texts []string
		for _, block := range value {
			part, ok := block.(map[string]any)
			if !ok || stringValue(part, "type") != "text" {
				return "", fmt.Errorf("Anthropic system 包含无法转换的内容块")
			}
			texts = append(texts, stringValue(part, "text"))
		}
		return strings.Join(texts, "\n"), nil
	default:
		return "", fmt.Errorf("Anthropic system 格式无法转换")
	}
}

func parseAnthropicMessage(
	req *NeutralRequest,
	message map[string]any,
	toolNames map[string]string,
	diag *model.DiagnosticCollector,
) error {
	role := neutralRoleOf(stringValue(message, "role"))
	var contents []NeutralContent
	switch content := message["content"].(type) {
	case string:
		contents = append(contents, NeutralContent{Kind: NeutralContentText, Text: content})
	case []any:
		for _, value := range content {
			block, ok := value.(map[string]any)
			if !ok {
				return fmt.Errorf("Anthropic content 包含非对象块")
			}
			switch stringValue(block, "type") {
			case "text":
				contents = append(contents, NeutralContent{Kind: NeutralContentText, Text: stringValue(block, "text")})
			case "thinking":
				if block["signature"] != nil {
					recordPrivateHistoryStripped(diag)
					continue
				}
				contents = append(contents, NeutralContent{Kind: NeutralContentThinking, Text: stringValue(block, "thinking")})
			case "redacted_thinking":
				recordPrivateHistoryStripped(diag)
				continue
			case "tool_use":
				if block["input"] != nil {
					if _, ok := block["input"].(map[string]any); !ok {
						return fmt.Errorf("Anthropic tool_use input 不是 JSON 对象")
					}
				}
				toolNames[stringValue(block, "id")] = stringValue(block, "name")
				args := jsonTextValue(block, "input")
				if args == "" {
					args = "{}"
				}
				contents = append(contents, NeutralContent{Kind: NeutralContentToolCall, ToolCallID: stringValue(block, "id"), ToolName: stringValue(block, "name"), Arguments: args})
			case "tool_result":
				if len(contents) > 0 {
					req.Messages = append(req.Messages, NeutralMessage{Role: role, Contents: contents})
					contents = nil
				}
				text, err := readAnthropicToolResult(block["content"])
				if err != nil {
					return err
				}
				id := stringValue(block, "tool_use_id")
				name := toolNames[id]
				req.Messages = append(req.Messages, NeutralMessage{Role: NeutralRoleTool, ToolCallID: id, Name: name, Contents: []NeutralContent{{Kind: NeutralContentToolResult, ToolCallID: id, ToolName: name, Text: text}}})
			case "image":
				source, _ := mapValue(block, "source")
				if stringValue(source, "type") != "base64" {
					return fmt.Errorf("Anthropic 远程图片无法跨协议转换")
				}
				if stringValue(source, "data") == "" {
					return fmt.Errorf("Anthropic image 缺少 base64 数据")
				}
				contents = append(contents, NeutralContent{Kind: NeutralContentImage, MimeType: stringValue(source, "media_type"), Data: stringValue(source, "data")})
			default:
				return fmt.Errorf("Anthropic 内容块 %q 无法跨协议转换", stringValue(block, "type"))
			}
		}
	default:
		return fmt.Errorf("Anthropic content 格式无法转换")
	}
	if len(contents) > 0 {
		req.Messages = append(req.Messages, NeutralMessage{Role: role, Contents: contents})
	}
	return nil
}

func readAnthropicToolResult(value any) (string, error) {
	switch content := value.(type) {
	case string:
		return content, nil
	case []any:
		var texts []string
		for _, value := range content {
			part, ok := value.(map[string]any)
			if !ok || stringValue(part, "type") != "text" {
				return "", fmt.Errorf("Anthropic tool_result 含无法转换的非文本块")
			}
			texts = append(texts, stringValue(part, "text"))
		}
		return strings.Join(texts, "\n"), nil
	default:
		return "", fmt.Errorf("Anthropic tool_result 格式无法转换")
	}
}
