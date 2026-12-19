package codec

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func isAnthropicMessages(payload, root jsonwire.Object) bool {
	if _, ok := firstElementValue([]string{"anthropic_version"}, payload, root); ok {
		return true
	}
	if system, ok := firstElementValue([]string{"system"}, payload, root); ok {
		if system[0] == '[' || system[0] == '"' {
			return true
		}
	}
	for _, value := range firstArrayValue([]string{"tools"}, payload, root) {
		if tool, ok := jsonwire.AsObject(value); ok && tool.Present("input_schema") {
			return true
		}
	}
	message := make(jsonwire.Object)
	for _, value := range firstArrayValue([]string{"messages"}, payload, root) {
		if !message.ReadView(value) {
			continue
		}
		for _, value := range message.Array("content") {
			if part, ok := jsonwire.AsObject(value); ok {
				switch part.Text("type") {
				case "thinking", "redacted_thinking", "tool_use", "tool_result", "image", "document":
					return true
				}
			}
		}
	}
	return false
}

func parseAnthropicNeutral(root, payload jsonwire.Object, streamHint bool, diag *model.DiagnosticCollector) (*NeutralRequest, error) {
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
	message := make(jsonwire.Object)
	for _, value := range firstArrayValue([]string{"messages"}, payload, root) {
		if !message.ReadView(value) {
			return nil, fmt.Errorf("Anthropic messages 包含非对象项")
		}
		if err := parseAnthropicMessage(req, message, toolNames, diag); err != nil {
			return nil, err
		}
	}
	for _, value := range firstArrayValue([]string{"tools"}, payload, root) {
		tool, ok := jsonwire.AsObject(value)
		if !ok || tool.Text("name") == "" || (tool.Text("type") != "" && tool.Text("type") != "custom") {
			return nil, fmt.Errorf("Anthropic 工具定义无法转换")
		}
		params := tool.Object("input_schema").Snapshot()
		req.Tools = append(req.Tools, NeutralToolDefinition{Name: tool.Text("name"), Description: tool.Text("description"), Parameters: params, Kind: NeutralToolFunction})
	}
	req.ToolChoice = readInboundToolChoice(payload, root)
	return req, nil
}

func parseAnthropicSystemPrompt(payload, root jsonwire.Object) (string, error) {
	system, ok := firstElementValue([]string{"system"}, payload, root)
	if !ok {
		return "", nil
	}
	return anthropicText(system, "Anthropic system 格式无法转换", "Anthropic system 包含无法转换的内容块")
}

func parseAnthropicMessage(
	req *NeutralRequest,
	message jsonwire.Object,
	toolNames map[string]string,
	diag *model.DiagnosticCollector,
) error {
	role := neutralRoleOf(message.Text("role"))
	var contents []NeutralContent
	if content, ok := message.String("content"); ok {
		contents = append(contents, NeutralContent{Kind: NeutralContentText, Text: content})
	} else if content := message.Array("content"); content != nil {
		block := make(jsonwire.Object)
		for _, value := range content {
			if !block.ReadView(value) {
				return fmt.Errorf("Anthropic content 包含非对象块")
			}
			switch block.Text("type") {
			case "text":
				contents = append(contents, NeutralContent{Kind: NeutralContentText, Text: block.Text("text")})
			case "thinking":
				if block.Present("signature") {
					recordPrivateHistoryStripped(diag)
					continue
				}
				contents = append(contents, NeutralContent{Kind: NeutralContentThinking, Text: block.Text("thinking")})
			case "redacted_thinking":
				recordPrivateHistoryStripped(diag)
				continue
			case "tool_use":
				if block.Present("input") {
					if block["input"][0] != '{' {
						return fmt.Errorf("Anthropic tool_use input 不是 JSON 对象")
					}
				}
				toolNames[block.Text("id")] = block.Text("name")
				args := jsonTextValue(block, "input")
				if args == "" {
					args = "{}"
				}
				contents = append(contents, NeutralContent{Kind: NeutralContentToolCall, ToolCallID: block.Text("id"), ToolName: block.Text("name"), Arguments: args})
			case "tool_result":
				if len(contents) > 0 {
					req.Messages = append(req.Messages, NeutralMessage{Role: role, Contents: contents})
					contents = nil
				}
				text, err := anthropicText(block["content"], "Anthropic tool_result 格式无法转换", "Anthropic tool_result 含无法转换的非文本块")
				if err != nil {
					return err
				}
				id := block.Text("tool_use_id")
				name := toolNames[id]
				req.Messages = append(req.Messages, NeutralMessage{Role: NeutralRoleTool, ToolCallID: id, Name: name, Contents: []NeutralContent{{Kind: NeutralContentToolResult, ToolCallID: id, ToolName: name, Text: text}}})
			case "image":
				source := block.Object("source")
				if source.Text("type") != "base64" {
					return fmt.Errorf("Anthropic 远程图片无法跨协议转换")
				}
				data := source.Text("data")
				if data == "" {
					return fmt.Errorf("Anthropic image 缺少 base64 数据")
				}
				contents = append(contents, NeutralContent{Kind: NeutralContentImage, MimeType: source.Text("media_type"), Data: data})
			default:
				return fmt.Errorf("Anthropic 内容块 %q 无法跨协议转换", block.Text("type"))
			}
		}
	} else {
		return fmt.Errorf("Anthropic content 格式无法转换")
	}
	if len(contents) > 0 {
		req.Messages = append(req.Messages, NeutralMessage{Role: role, Contents: contents})
	}
	return nil
}

func anthropicText(raw json.RawMessage, invalidFormat, invalidBlock string) (string, error) {
	if value, ok := jsonwire.String(raw); ok {
		return value, nil
	}
	blocks := jsonwire.Array(raw)
	if blocks == nil {
		return "", fmt.Errorf("%s", invalidFormat)
	}
	texts := make([]string, 0, len(blocks))
	part := make(jsonwire.Object)
	for _, block := range blocks {
		if !part.ReadView(block) || part.Text("type") != "text" {
			return "", fmt.Errorf("%s", invalidBlock)
		}
		texts = append(texts, part.Text("text"))
	}
	return strings.Join(texts, "\n"), nil
}
