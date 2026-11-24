package codec

import (
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func parseGeminiNeutral(root, payload map[string]any, streamHint bool, diag *model.DiagnosticCollector) (*NeutralRequest, error) {
	req := newBaseNeutralRequest(
		root, payload, streamHint,
		[]string{"model", "requestedModel", "requested_model", "planModel", "plan_model", "modelId", "model_id"},
		[]string{"stream", "streaming"},
	)
	req.OutputModalities = readOutputModalities(payload, root)

	req.SystemPrompt = readGeminiSystemPrompt(payload, root)

	pending := newPendingToolCalls()
	for msgIdx, item := range firstArrayValue([]string{"contents"}, payload, root) {
		message, ok := item.(map[string]any)
		if !ok {
			continue
		}
		role := neutralRoleOf(stringValue(message, "role"))
		contents := make([]NeutralContent, 0, 4)
		toolResults := make([]NeutralContent, 0, 2)

		for partIdx, partItem := range arrayValue(message, "parts") {
			part, ok := partItem.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("Gemini 消息 %d 的 part %d 不是对象", msgIdx, partIdx)
			}
			hasPayload := false
			for key, value := range part {
				switch key {
				case "functionCall", "function_call", "functionResponse", "function_response", "inlineData", "inline_data":
					if _, ok := value.(map[string]any); !ok {
						return nil, fmt.Errorf("Gemini part %d.%d 的 %s 不是对象", msgIdx, partIdx, key)
					}
					hasPayload = true
				case "text":
					if _, ok := value.(string); !ok {
						return nil, fmt.Errorf("Gemini part %d.%d 的 text 不是字符串", msgIdx, partIdx)
					}
					hasPayload = true
				case "thought":
					if _, ok := value.(bool); !ok {
						return nil, fmt.Errorf("Gemini part %d.%d 的 thought 不是布尔值", msgIdx, partIdx)
					}
				case "thoughtSignature", "thought_signature":
					// 签名是 Gemini 专属的完整性标记，本身不是可转换内容；
					// 跨协议时由 readGeminiPart 丢弃，不能据此拒绝整个请求。
					hasPayload = true
				default:
					return nil, fmt.Errorf("Gemini part %d.%d 的 %s 无法跨协议转换", msgIdx, partIdx, key)
				}
			}
			if !hasPayload {
				return nil, fmt.Errorf("Gemini 消息 %d 的 part %d 缺少可转换的内容", msgIdx, partIdx)
			}
			readGeminiPart(part, msgIdx, partIdx, pending, &contents, &toolResults)
		}

		// 先结清同轮工具调用，再发送用户补充文本，避免打断工具结果序列。
		for _, result := range toolResults {
			req.Messages = append(req.Messages, NeutralMessage{
				Role:       NeutralRoleTool,
				Contents:   []NeutralContent{result},
				ToolCallID: result.ToolCallID,
				Name:       result.ToolName,
			})
		}
		if len(contents) > 0 || len(toolResults) == 0 {
			req.Messages = append(req.Messages, NeutralMessage{Role: role, Contents: contents})
		}
	}

	req.Tools = readGeminiTools(payload, root)

	generation := firstMapValue([]string{"generationConfig", "generation_config"}, payload, root)
	req.Temperature = firstFloatValue([]string{"temperature"}, generation, payload, root)
	req.MaxTokens = firstIntValue([]string{"maxOutputTokens", "max_output_tokens", "max_tokens"}, generation, payload, root)
	req.TopP = firstFloatValue([]string{"topP", "top_p"}, generation, payload, root)
	req.TopK = firstIntValue([]string{"topK", "top_k"}, generation, payload, root)
	req.IncludeThoughts = firstBoolPtrValue([]string{"includeThoughts", "include_thoughts"}, generation, payload, root)

	return req, nil
}

// readGeminiPart 解析单个 Gemini part。
func readGeminiPart(
	part map[string]any,
	msgIdx, partIdx int,
	pending *pendingToolCalls,
	blocks *[]NeutralContent,
	results *[]NeutralContent,
) {
	if fc, ok := mapValue(part, "functionCall", "function_call"); ok {
		name := stringValue(fc, "name")
		id := firstStringValue([]string{"id", "call_id", "callId"}, fc, part)
		if id == "" {
			id = pending.next(name, msgIdx, partIdx)
		}
		args := jsonTextValue(fc, "args", "arguments")
		if args == "" {
			args = "{}"
		}
		pending.add(name, id)
		*blocks = append(*blocks, NeutralContent{
			Kind:       NeutralContentToolCall,
			ToolCallID: id,
			ToolName:   name,
			Arguments:  args,
		})
		return
	}

	if fr, ok := mapValue(part, "functionResponse", "function_response"); ok {
		name := stringValue(fr, "name")
		explicit := firstStringValue([]string{"id", "toolCallId", "tool_call_id", "call_id", "callId"}, fr, part)
		id := pending.resolve(name, explicit, msgIdx, partIdx)
		content := jsonTextValue(fr, "response", "content")
		if content == "" {
			content = "{}"
		}
		*results = append(*results, NeutralContent{
			Kind:       NeutralContentToolResult,
			ToolCallID: id,
			ToolName:   name,
			Text:       content,
		})
		return
	}

	if inline, ok := mapValue(part, "inlineData", "inline_data"); ok {
		mimeType := firstStringValue([]string{"mimeType", "mime_type"}, inline, nil)
		if mimeType == "" {
			mimeType = "application/octet-stream"
		}
		*blocks = append(*blocks, NeutralContent{
			Kind:     NeutralContentImage,
			MimeType: mimeType,
			Data:     stringValue(inline, "data"),
		})
		return
	}

	text, hasText := part["text"].(string)
	thought, _ := part["thought"].(bool)
	signature := firstStringValue([]string{"thoughtSignature", "thought_signature"}, part, nil)
	if !hasText && !thought {
		// 只有签名、没有正文或 thought 标记的 part 不携带可转换内容。
		return
	}

	if thought {
		if n := len(*blocks); n > 0 && (*blocks)[n-1].Kind == NeutralContentThinking {
			(*blocks)[n-1].Text += text
			if signature != "" {
				sig := signature
				(*blocks)[n-1].Signature = &sig
			}
			return
		}
		block := NeutralContent{Kind: NeutralContentThinking, Text: text}
		if signature != "" {
			sig := signature
			block.Signature = &sig
		}
		*blocks = append(*blocks, block)
		return
	}

	// thought=false 的正文即使带签名也按正文处理：签名只对 Gemini 有效，
	// 不能把回答误判成思考块。
	*blocks = append(*blocks, NeutralContent{Kind: NeutralContentText, Text: text})
}

func readGeminiSystemPrompt(payload, root map[string]any) string {
	instruction, ok := firstElementValue([]string{"systemInstruction", "system_instruction", "instructions"}, payload, root)
	if !ok {
		return ""
	}
	if text, ok := instruction.(string); ok {
		return text
	}
	obj, ok := instruction.(map[string]any)
	if !ok {
		return ""
	}
	var parts []string
	for _, item := range arrayValue(obj, "parts") {
		if part, ok := item.(map[string]any); ok {
			if text, ok := part["text"].(string); ok && text != "" {
				parts = append(parts, text)
			}
		} else if text, ok := item.(string); ok && text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n")
}

func readGeminiTools(payload, root map[string]any) []NeutralToolDefinition {
	var tools []NeutralToolDefinition
	for _, item := range firstArrayValue([]string{"tools"}, payload, root) {
		tool, ok := item.(map[string]any)
		if !ok {
			continue
		}
		decls := arrayValue(tool, "functionDeclarations", "function_declarations", "functions")
		if decls == nil {
			// 单个 function 声明直接挂在 tool 上
			if _, ok := tool["name"].(string); ok {
				decls = []any{tool}
			}
		}
		for _, declItem := range decls {
			decl, ok := declItem.(map[string]any)
			if !ok {
				continue
			}
			fn := decl
			if inner, ok := mapValue(decl, "function"); ok {
				fn = inner
			}
			name, _ := fn["name"].(string)
			if name == "" {
				continue
			}
			tools = append(tools, NeutralToolDefinition{
				Name:        name,
				Description: stringValue(fn, "description"),
				Parameters:  firstMapValue([]string{"parameters", "parameters_schema", "input_schema"}, fn),
				Kind:        NeutralToolFunction,
			})
		}
	}
	return tools
}

// ---------------------------------------------------------------------------
// Anthropic Messages 体
// ---------------------------------------------------------------------------
