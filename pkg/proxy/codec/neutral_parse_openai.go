package codec

import (
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ---------------------------------------------------------------------------
// OpenAI Chat Completions 体
// ---------------------------------------------------------------------------

func parseOpenAIChatNeutral(root, payload map[string]any, streamHint bool, diag *model.DiagnosticCollector) (*NeutralRequest, error) {
	req := newBaseNeutralRequest(root, payload, streamHint, []string{"model", "modelId", "model_id"}, []string{"stream"})
	req.Temperature = firstFloatValue([]string{"temperature"}, payload, root)
	req.MaxTokens = firstIntValue([]string{"max_tokens", "max_completion_tokens"}, payload, root)
	req.TopP = firstFloatValue([]string{"top_p"}, payload, root)

	pending := newPendingToolCalls()
	toolNames := make(map[string]string)
	for msgIdx, item := range firstArrayValue([]string{"messages"}, payload, root) {
		message, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if err := parseOpenAIChatMessage(req, message, msgIdx, pending, toolNames); err != nil {
			return nil, err
		}
	}

	appendChatTools(req, firstArrayValue([]string{"tools"}, payload, root), diag)
	req.ToolChoice = readInboundToolChoice(payload, root)
	return req, nil
}

func parseOpenAIChatMessage(
	req *NeutralRequest,
	message map[string]any,
	msgIdx int,
	pending *pendingToolCalls,
	toolNames map[string]string,
) error {
	roleText := strings.ToLower(stringValue(message, "role"))
	toolCallID := firstStringValue([]string{"tool_call_id", "toolCallId"}, message, nil)

	contents, err := readOpenAIContentParts(message["content"], "Chat", true)
	if err != nil {
		return err
	}

	if roleText == "assistant" {
		for _, key := range []string{"reasoning_content", "reasoning"} {
			if value := message[key]; value != nil {
				if _, ok := value.(string); !ok {
					return fmt.Errorf("Chat %s 不是可移植的可见思考文本", key)
				}
			}
		}
		text := stringValue(message, "reasoning_content")
		if text == "" {
			text = stringValue(message, "reasoning")
		}
		if text != "" {
			contents = append([]NeutralContent{{Kind: NeutralContentThinking, Text: text}}, contents...)
		}
	}
	if roleText == "system" || roleText == "developer" {
		return appendSystemTextContents(req, contents, "Chat system/developer 包含无法转换的非文本内容")
	}

	for callIdx, callItem := range arrayValue(message, "tool_calls", "toolCalls") {
		call, ok := callItem.(map[string]any)
		if !ok {
			continue
		}
		fn := call
		if inner, ok := mapValue(call, "function"); ok {
			fn = inner
		}
		name := stringValue(fn, "name")
		id := stringValue(call, "id")
		syntheticID := id == ""
		if syntheticID {
			id = pending.next(name, msgIdx, callIdx)
		}
		args := jsonTextValue(fn, "arguments", "args")
		if args == "" {
			args = "{}"
		}
		pending.add(name, id)
		toolNames[id] = name
		contents = append(contents, NeutralContent{
			Kind:            NeutralContentToolCall,
			syntheticCallID: syntheticID,
			ToolCallID:      id,
			ToolName:        name,
			Arguments:       args,
		})
	}

	if roleText == "tool" || toolCallID != "" {
		name := stringValue(message, "name")
		id := pending.resolve(name, toolCallID, msgIdx, 0)
		if name == "" {
			name = toolNames[id]
		}
		text := jsonTextValue(message, "content")
		if text == "" {
			text = "{}"
		}
		req.Messages = append(req.Messages, NeutralMessage{
			Role:       NeutralRoleTool,
			Contents:   []NeutralContent{{Kind: NeutralContentToolResult, ToolCallID: id, ToolName: name, Text: text}},
			ToolCallID: id,
			Name:       name,
		})
		return nil
	}

	if len(contents) > 0 {
		req.Messages = append(req.Messages, NeutralMessage{Role: neutralRoleOf(roleText), Contents: contents})
	}
	return nil
}

// ---------------------------------------------------------------------------
// OpenAI Responses 体
// ---------------------------------------------------------------------------

func parseResponsesNeutral(root, payload map[string]any, streamHint bool, diag *model.DiagnosticCollector) (*NeutralRequest, error) {
	// input 可能只是增量；没有完整历史契约时，不能静默丢弃上游续接依赖。
	for _, source := range []map[string]any{payload, root} {
		for _, key := range []string{"previous_response_id", "conversation"} {
			if value := source[key]; value != nil {
				if text, ok := value.(string); ok && strings.TrimSpace(text) == "" {
					continue
				}
				return nil, fmt.Errorf("Responses %s 依赖上游历史，无法证明 input 包含完整历史，不能跨协议转换", key)
			}
		}
	}

	req := newBaseNeutralRequest(root, payload, streamHint, []string{"model", "modelId", "model_id"}, []string{"stream"})
	req.Temperature = firstFloatValue([]string{"temperature"}, payload, root)
	req.MaxTokens = firstIntValue([]string{"max_output_tokens", "max_tokens"}, payload, root)
	req.SystemPrompt = firstStringValue([]string{"instructions", "system"}, payload, root)

	pending := newPendingToolCalls()
	toolNames := make(map[string]string)
	if input, hasInput := firstElementValue([]string{"input"}, payload, root); hasInput {
		switch value := input.(type) {
		case string:
			if strings.TrimSpace(value) != "" {
				req.Messages = append(req.Messages, NeutralMessage{
					Role:     NeutralRoleUser,
					Contents: []NeutralContent{{Kind: NeutralContentText, Text: value}},
				})
			}
		case []any:
			for itemIdx, itemValue := range value {
				item, ok := itemValue.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("Responses input 包含非对象项")
				}
				if err := parseResponsesInputItem(req, item, itemIdx, pending, toolNames, diag); err != nil {
					return nil, err
				}
			}
		}
	}

	if err := appendResponsesTools(req, firstArrayValue([]string{"tools"}, payload, root)); err != nil {
		return nil, err
	}
	req.ToolChoice = readInboundToolChoice(payload, root)
	return req, nil
}

func parseResponsesInputItem(
	req *NeutralRequest,
	item map[string]any,
	itemIdx int,
	pending *pendingToolCalls,
	toolNames map[string]string,
	diag *model.DiagnosticCollector,
) error {
	switch strings.ToLower(stringValue(item, "type")) {
	case "function_call":
		name := stringValue(item, "name")
		id := firstStringValue([]string{"call_id", "id"}, item)
		syntheticID := id == ""
		if syntheticID {
			id = pending.next(name, itemIdx, 0)
		}
		args := stringValue(item, "arguments")
		if args == "" {
			args = "{}"
		}
		pending.add(name, id)
		toolNames[id] = name
		req.Messages = append(req.Messages, NeutralMessage{
			Role: NeutralRoleAssistant,
			Contents: []NeutralContent{{
				Kind: NeutralContentToolCall, ToolCallID: id, ToolName: name, Arguments: args, syntheticCallID: syntheticID,
			}},
		})
	case "function_call_output":
		id := firstStringValue([]string{"call_id", "id"}, item)
		if id == "" {
			return fmt.Errorf("Responses function_call_output 缺少 call_id")
		}
		name := toolNames[id]
		output := jsonTextValue(item, "output", "content")
		if output == "" {
			output = "{}"
		}
		req.Messages = append(req.Messages, NeutralMessage{
			Role: NeutralRoleTool,
			Contents: []NeutralContent{{
				Kind: NeutralContentToolResult, ToolCallID: id, ToolName: name, Text: output,
			}},
			ToolCallID: id,
			Name:       name,
		})
	case "reasoning":
		return appendResponsesReasoning(req, item, diag)
	default:
		if kind := stringValue(item, "type"); kind != "" && kind != "message" {
			return fmt.Errorf("Responses input 类型 %q 无法跨协议转换", kind)
		}
		role := neutralRoleOf(stringValue(item, "role"))
		contents, err := readOpenAIContentParts(item["content"], "Responses", false)
		if err != nil {
			return err
		}
		if role == NeutralRoleSystem || stringValue(item, "role") == "developer" {
			return appendSystemTextContents(req, contents, "Responses system 包含非文本内容")
		}
		if len(contents) > 0 {
			req.Messages = append(req.Messages, NeutralMessage{Role: role, Contents: contents})
		}
	}
	return nil
}

func appendResponsesTools(req *NeutralRequest, tools []any) error {
	for _, toolValue := range tools {
		tool, ok := toolValue.(map[string]any)
		if !ok || stringValue(tool, "type") != "function" {
			return fmt.Errorf("Responses 工具类型无法跨协议转换")
		}
		name := stringValue(tool, "name")
		if name == "" {
			return fmt.Errorf("Responses 工具缺少名称")
		}
		req.Tools = append(req.Tools, NeutralToolDefinition{
			Name:        name,
			Description: stringValue(tool, "description"),
			Parameters:  firstMapValue([]string{"parameters"}, tool),
			Kind:        NeutralToolFunction,
		})
	}
	return nil
}

// ---------------------------------------------------------------------------
// OpenAI Chat / Responses 共用解析助手
// ---------------------------------------------------------------------------

// readOpenAIContentParts 解析 OpenAI Chat 与 Responses 的字符串或块数组 content。
func readOpenAIContentParts(rawContent any, label string, keepEmptyText bool) ([]NeutralContent, error) {
	contents := make([]NeutralContent, 0, 4)
	switch content := rawContent.(type) {
	case string:
		if content != "" {
			contents = append(contents, NeutralContent{Kind: NeutralContentText, Text: content})
		}
	case []any:
		for _, partValue := range content {
			part, ok := partValue.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("%s content 包含非对象块", label)
			}
			switch strings.ToLower(stringValue(part, "type")) {
			case "text", "input_text", "output_text":
				if keepEmptyText {
					if text, ok := part["text"].(string); ok {
						contents = append(contents, NeutralContent{Kind: NeutralContentText, Text: text})
					}
				} else if text := stringValue(part, "text"); text != "" {
					contents = append(contents, NeutralContent{Kind: NeutralContentText, Text: text})
				}
			case "image_url", "input_image":
				url := ""
				if obj, ok := mapValue(part, "image_url", "imageUrl"); ok {
					url = stringValue(obj, "url")
				}
				if url == "" {
					url = stringValue(part, "image_url")
				}
				if mime, data, ok := parseDataURL(url); ok {
					contents = append(contents, NeutralContent{Kind: NeutralContentImage, MimeType: mime, Data: data})
				} else {
					return nil, fmt.Errorf("%s 远程或无效图片 URL 无法跨协议转换", label)
				}
			default:
				return nil, fmt.Errorf("%s 内容块 %q 无法跨协议转换", label, stringValue(part, "type"))
			}
		}
	}
	return contents, nil
}

func appendSystemTextContents(req *NeutralRequest, contents []NeutralContent, nonTextErr string) error {
	for _, block := range contents {
		if block.Kind != NeutralContentText {
			return fmt.Errorf("%s", nonTextErr)
		}
		if req.SystemPrompt != "" {
			req.SystemPrompt += "\n"
		}
		req.SystemPrompt += block.Text
	}
	return nil
}

func appendChatTools(req *NeutralRequest, tools []any, diag *model.DiagnosticCollector) {
	for _, item := range tools {
		tool, ok := item.(map[string]any)
		if !ok {
			continue
		}
		switch strings.ToLower(stringValue(tool, "type")) {
		case "namespace":
			// Responses 命名空间工具：扁平化为 ns__name
			ns := firstStringValue([]string{"namespace", "name"}, tool)
			if ns == "" {
				ns = "ns"
			}
			for _, childItem := range arrayValue(tool, "tools", "functions", "function_declarations", "functionDeclarations") {
				child, ok := childItem.(map[string]any)
				if !ok {
					continue
				}
				fn := child
				if inner, ok := mapValue(child, "function"); ok {
					fn = inner
				}
				childName := stringValue(fn, "name")
				if childName == "" {
					continue
				}
				req.Tools = append(req.Tools, NeutralToolDefinition{
					Name:        ns + "__" + childName,
					Description: stringValue(fn, "description"),
					Parameters:  firstMapValue([]string{"parameters", "parameters_schema", "input_schema"}, fn),
					Kind:        NeutralToolFunction,
					Namespace:   ns,
				})
				if diag != nil {
					diag.RecordWarning(
						model.DiagnosticResponsesNamespaceFlattened,
						fmt.Sprintf("OpenAI Responses 命名空间 '%s' 工具被扁平化为 '%s__%s'", ns, ns, childName),
						model.ProtocolOpenAIResponses,
					)
				}
			}
		case "custom":
			name := stringValue(tool, "name")
			if name == "" {
				continue
			}
			req.Tools = append(req.Tools, NeutralToolDefinition{
				Name:         name,
				Description:  stringValue(tool, "description"),
				Parameters:   firstMapValue([]string{"parameters", "parameters_schema", "input_schema"}, tool),
				Kind:         NeutralToolCustom,
				CustomFormat: firstStringValue([]string{"format", "custom_format"}, tool),
			})
		case "web_search", "web_search_preview", "hosted_web_search":
			name := firstStringValue([]string{"name"}, tool)
			if name == "" {
				name = "web_search"
			}
			req.Tools = append(req.Tools, NeutralToolDefinition{Name: name, Kind: NeutralToolHostedWebSearch})
		default:
			if _, hasGoogle := tool["googleSearch"]; hasGoogle {
				req.Tools = append(req.Tools, NeutralToolDefinition{Name: "web_search", Kind: NeutralToolHostedWebSearch})
				continue
			}
			fn := tool
			if inner, ok := mapValue(tool, "function"); ok {
				fn = inner
			}
			name := stringValue(fn, "name")
			if name == "" {
				continue
			}
			req.Tools = append(req.Tools, NeutralToolDefinition{
				Name:        name,
				Description: stringValue(fn, "description"),
				Parameters:  firstMapValue([]string{"parameters"}, fn),
				Kind:        NeutralToolFunction,
			})
		}
	}
}

func appendResponsesReasoning(req *NeutralRequest, item map[string]any, diag *model.DiagnosticCollector) error {
	recordPrivateHistoryStripped(diag)
	if item["encrypted_content"] != nil {
		return nil
	}
	var thinking []NeutralContent
	// summary 是上游历史状态，不冒充完整可见思考。
	for _, value := range arrayValue(item, "content") {
		part, ok := value.(map[string]any)
		if !ok {
			return fmt.Errorf("Responses reasoning 包含非对象内容块")
		}
		switch stringValue(part, "type") {
		case "summary_text":
			continue
		case "reasoning_text":
			if text := stringValue(part, "text"); text != "" {
				thinking = append(thinking, NeutralContent{Kind: NeutralContentThinking, Text: text})
			}
		default:
			return fmt.Errorf("Responses reasoning 包含未知内容块")
		}
	}
	if len(thinking) > 0 {
		req.Messages = append(req.Messages, NeutralMessage{Role: NeutralRoleAssistant, Contents: thinking})
	}
	return nil
}

func readInboundToolChoice(payload, root map[string]any) *NeutralToolChoice {
	raw, ok := firstElementValue([]string{"tool_choice", "toolChoice"}, payload, root)
	if !ok {
		return nil
	}
	return parseInboundToolChoice(raw)
}

func parseInboundToolChoice(raw any) *NeutralToolChoice {
	switch value := raw.(type) {
	case string:
		if mode := parseToolChoiceMode(value); mode != "" {
			return &NeutralToolChoice{Mode: mode}
		}
	case map[string]any:
		kind := strings.ToLower(strings.TrimSpace(stringValue(value, "type")))
		switch kind {
		case "auto", "none", "required", "any":
			return &NeutralToolChoice{Mode: parseToolChoiceMode(kind)}
		case "function", "tool", "custom":
			name := firstStringValue([]string{"name"}, value)
			if name == "" {
				if fn, ok := mapValue(value, "function", "custom"); ok {
					name = firstStringValue([]string{"name"}, fn)
				}
			}
			if name != "" {
				return &NeutralToolChoice{Mode: NeutralToolChoiceTool, ToolName: name}
			}
		case "allowed_tools":
			return parseAllowedToolsChoice(value)
		}
	}
	return nil
}

func parseToolChoiceMode(raw string) NeutralToolChoiceMode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "auto":
		return NeutralToolChoiceAuto
	case "none":
		return NeutralToolChoiceNone
	case "required", "any":
		return NeutralToolChoiceRequired
	default:
		return ""
	}
}

func parseAllowedToolsChoice(obj map[string]any) *NeutralToolChoice {
	src := obj
	if nested, ok := mapValue(obj, "allowed_tools"); ok {
		src = nested
	}
	mode := parseToolChoiceMode(stringValue(src, "mode"))
	var allowed []string
	for _, item := range arrayValue(src, "tools") {
		tool, ok := item.(map[string]any)
		if !ok {
			continue
		}
		name := firstStringValue([]string{"name"}, tool)
		if name == "" {
			if fn, ok := mapValue(tool, "function", "custom"); ok {
				name = firstStringValue([]string{"name"}, fn)
			}
		}
		if name != "" {
			allowed = append(allowed, name)
		}
	}
	if mode == "" && len(allowed) == 0 {
		return nil
	}
	if mode == "" {
		mode = NeutralToolChoiceAuto
	}
	return &NeutralToolChoice{Mode: mode, AllowedNames: allowed}
}
