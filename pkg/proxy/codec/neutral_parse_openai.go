package codec

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ---------------------------------------------------------------------------
// OpenAI Chat Completions 体
// ---------------------------------------------------------------------------

func parseOpenAIChatNeutral(root, payload jsonwire.Object, streamHint bool, diag *model.DiagnosticCollector) (*NeutralRequest, error) {
	req := newBaseNeutralRequest(root, payload, streamHint, []string{"model", "modelId", "model_id"}, []string{"stream"})
	req.Temperature = firstFloatValue([]string{"temperature"}, payload, root)
	req.MaxTokens = firstIntValue([]string{"max_tokens", "max_completion_tokens"}, payload, root)
	req.TopP = firstFloatValue([]string{"top_p"}, payload, root)

	pending := newPendingToolCalls()
	toolNames := make(map[string]string)
	message := make(jsonwire.Object)
	for msgIdx, item := range firstArrayValue([]string{"messages"}, payload, root) {
		if !message.ReadView(item) {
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
	message jsonwire.Object,
	msgIdx int,
	pending *pendingToolCalls,
	toolNames map[string]string,
) error {
	roleText := strings.ToLower(message.Text("role"))
	toolCallID := message.SelectedString("tool_call_id", "toolCallId")

	contents, err := readOpenAIContentParts(message["content"], "Chat", true)
	if err != nil {
		return err
	}

	if roleText == "assistant" {
		for _, key := range []string{"reasoning_content", "reasoning"} {
			if message.Present(key) {
				if message[key][0] != '"' {
					return fmt.Errorf("Chat %s 不是可移植的可见思考文本", key)
				}
			}
		}
		text := message.Text("reasoning_content")
		if text == "" {
			text = message.Text("reasoning")
		}
		if text != "" {
			contents = append([]NeutralContent{{Kind: NeutralContentThinking, Text: text}}, contents...)
		}
	}
	if roleText == "system" || roleText == "developer" {
		return appendSystemTextContents(req, contents, "Chat system/developer 包含无法转换的非文本内容")
	}

	for callIdx, callItem := range message.Array("tool_calls", "toolCalls") {
		call, ok := jsonwire.AsObject(callItem)
		if !ok {
			continue
		}
		fn := call
		if inner, ok := call.LookupObject("function"); ok {
			fn = inner
		}
		name := fn.Text("name")
		id := call.Text("id")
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
		name := message.Text("name")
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

func parseResponsesNeutral(root, payload jsonwire.Object, streamHint bool, diag *model.DiagnosticCollector) (*NeutralRequest, error) {
	// input 可能只是增量；没有完整历史契约时，不能静默丢弃上游续接依赖。
	for _, source := range []jsonwire.Object{payload, root} {
		for _, key := range []string{"previous_response_id", "conversation"} {
			if source.Present(key) {
				if text, ok := source.String(key); ok && strings.TrimSpace(text) == "" {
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
		if value, ok := jsonwire.String(input); ok {
			if strings.TrimSpace(value) != "" {
				req.Messages = append(req.Messages, NeutralMessage{
					Role:     NeutralRoleUser,
					Contents: []NeutralContent{{Kind: NeutralContentText, Text: value}},
				})
			}
		} else {
			item := make(jsonwire.Object)
			for itemIdx, itemValue := range jsonwire.Array(input) {
				if !item.ReadView(itemValue) {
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
	item jsonwire.Object,
	itemIdx int,
	pending *pendingToolCalls,
	toolNames map[string]string,
	diag *model.DiagnosticCollector,
) error {
	switch strings.ToLower(item.Text("type")) {
	case "function_call":
		name := item.Text("name")
		id := item.SelectedString("call_id", "id")
		syntheticID := id == ""
		if syntheticID {
			id = pending.next(name, itemIdx, 0)
		}
		args := item.Text("arguments")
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
		id := item.SelectedString("call_id", "id")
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
		if kind := item.Text("type"); kind != "" && kind != "message" {
			return fmt.Errorf("Responses input 类型 %q 无法跨协议转换", kind)
		}
		role := neutralRoleOf(item.Text("role"))
		contents, err := readOpenAIContentParts(item["content"], "Responses", false)
		if err != nil {
			return err
		}
		if role == NeutralRoleSystem || item.Text("role") == "developer" {
			return appendSystemTextContents(req, contents, "Responses system 包含非文本内容")
		}
		if len(contents) > 0 {
			req.Messages = append(req.Messages, NeutralMessage{Role: role, Contents: contents})
		}
	}
	return nil
}

func appendResponsesTools(req *NeutralRequest, tools []json.RawMessage) error {
	for _, toolValue := range tools {
		tool, ok := jsonwire.AsObject(toolValue)
		if !ok || tool.Text("type") != "function" {
			return fmt.Errorf("Responses 工具类型无法跨协议转换")
		}
		name := tool.Text("name")
		if name == "" {
			return fmt.Errorf("Responses 工具缺少名称")
		}
		req.Tools = append(req.Tools, NeutralToolDefinition{
			Name:        name,
			Description: tool.Text("description"),
			Parameters:  firstMapValue([]string{"parameters"}, tool).Snapshot(),
			Kind:        NeutralToolFunction,
		})
	}
	return nil
}

// ---------------------------------------------------------------------------
// OpenAI Chat / Responses 共用解析助手
// ---------------------------------------------------------------------------

// readOpenAIContentParts 解析 OpenAI Chat 与 Responses 的字符串或块数组 content。
func readOpenAIContentParts(rawContent json.RawMessage, label string, keepEmptyText bool) ([]NeutralContent, error) {
	contents := make([]NeutralContent, 0, 1)
	if content, ok := jsonwire.String(rawContent); ok {
		if content != "" {
			contents = append(contents, NeutralContent{Kind: NeutralContentText, Text: content})
		}
	} else {
		part := make(jsonwire.Object)
		for _, partValue := range jsonwire.Array(rawContent) {
			if !part.ReadView(partValue) {
				return nil, fmt.Errorf("%s content 包含非对象块", label)
			}
			switch strings.ToLower(part.Text("type")) {
			case "text", "input_text", "output_text":
				if keepEmptyText {
					if text, ok := part.String("text"); ok {
						contents = append(contents, NeutralContent{Kind: NeutralContentText, Text: text})
					}
				} else if text := part.Text("text"); text != "" {
					contents = append(contents, NeutralContent{Kind: NeutralContentText, Text: text})
				}
			case "image_url", "input_image":
				url := ""
				if obj, ok := part.LookupObject("image_url", "imageUrl"); ok {
					url = obj.Text("url")
				}
				if url == "" {
					url = part.Text("image_url")
				}
				if mime, data, ok := parseDataURL(url); ok {
					contents = append(contents, NeutralContent{Kind: NeutralContentImage, MimeType: mime, Data: data})
				} else {
					return nil, fmt.Errorf("%s 远程或无效图片 URL 无法跨协议转换", label)
				}
			default:
				return nil, fmt.Errorf("%s 内容块 %q 无法跨协议转换", label, part.Text("type"))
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

func appendChatTools(req *NeutralRequest, tools []json.RawMessage, diag *model.DiagnosticCollector) {
	for _, item := range tools {
		tool, ok := jsonwire.AsObject(item)
		if !ok {
			continue
		}
		switch strings.ToLower(tool.Text("type")) {
		case "namespace":
			// Responses 命名空间工具：扁平化为 ns__name
			ns := tool.SelectedString("namespace", "name")
			if ns == "" {
				ns = "ns"
			}
			for _, childItem := range tool.Array("tools", "functions", "function_declarations", "functionDeclarations") {
				child, ok := jsonwire.AsObject(childItem)
				if !ok {
					continue
				}
				fn := child
				if inner, ok := child.LookupObject("function"); ok {
					fn = inner
				}
				childName := fn.Text("name")
				if childName == "" {
					continue
				}
				req.Tools = append(req.Tools, NeutralToolDefinition{
					Name:        ns + "__" + childName,
					Description: fn.Text("description"),
					Parameters:  firstMapValue([]string{"parameters", "parameters_schema", "input_schema"}, fn).Snapshot(),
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
			name := tool.Text("name")
			if name == "" {
				continue
			}
			req.Tools = append(req.Tools, NeutralToolDefinition{
				Name:         name,
				Description:  tool.Text("description"),
				Parameters:   firstMapValue([]string{"parameters", "parameters_schema", "input_schema"}, tool).Snapshot(),
				Kind:         NeutralToolCustom,
				CustomFormat: tool.SelectedString("format", "custom_format"),
			})
		case "web_search", "web_search_preview", "hosted_web_search":
			name := tool.SelectedString("name")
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
			if inner, ok := tool.LookupObject("function"); ok {
				fn = inner
			}
			name := fn.Text("name")
			if name == "" {
				continue
			}
			req.Tools = append(req.Tools, NeutralToolDefinition{
				Name:        name,
				Description: fn.Text("description"),
				Parameters:  firstMapValue([]string{"parameters"}, fn).Snapshot(),
				Kind:        NeutralToolFunction,
			})
		}
	}
}

func appendResponsesReasoning(req *NeutralRequest, item jsonwire.Object, diag *model.DiagnosticCollector) error {
	recordPrivateHistoryStripped(diag)
	if item.Present("encrypted_content") {
		return nil
	}
	var thinking []NeutralContent
	// summary 是上游历史状态，不冒充完整可见思考。
	for _, value := range item.Array("content") {
		part, ok := jsonwire.AsObject(value)
		if !ok {
			return fmt.Errorf("Responses reasoning 包含非对象内容块")
		}
		switch part.Text("type") {
		case "summary_text":
			continue
		case "reasoning_text":
			if text := part.Text("text"); text != "" {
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

func readInboundToolChoice(payload, root jsonwire.Object) *NeutralToolChoice {
	raw, ok := firstElementValue([]string{"tool_choice", "toolChoice"}, payload, root)
	if !ok {
		return nil
	}
	return parseInboundToolChoice(raw)
}

func parseInboundToolChoice(raw json.RawMessage) *NeutralToolChoice {
	if value, ok := jsonwire.String(raw); ok {
		if mode := parseToolChoiceMode(value); mode != "" {
			return &NeutralToolChoice{Mode: mode}
		}
	} else if value := jsonwire.ViewObject(raw); value != nil {
		kind := strings.ToLower(strings.TrimSpace(value.Text("type")))
		switch kind {
		case "auto", "none", "required", "any":
			return &NeutralToolChoice{Mode: parseToolChoiceMode(kind)}
		case "function", "tool", "custom":
			name := value.SelectedString("name")
			if name == "" {
				if fn, ok := value.LookupObject("function", "custom"); ok {
					name = fn.SelectedString("name")
				}
			}
			return &NeutralToolChoice{Mode: NeutralToolChoiceTool, ToolName: name}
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

func parseAllowedToolsChoice(obj jsonwire.Object) *NeutralToolChoice {
	src := obj
	if nested, ok := obj.LookupObject("allowed_tools"); ok {
		src = nested
	}
	mode := parseToolChoiceMode(src.Text("mode"))
	allowed := []string{}
	for _, item := range src.Array("tools") {
		tool, ok := jsonwire.AsObject(item)
		if !ok {
			continue
		}
		name := tool.SelectedString("name")
		if name == "" {
			if fn, ok := tool.LookupObject("function", "custom"); ok {
				name = fn.SelectedString("name")
			}
		}
		if name != "" {
			allowed = append(allowed, name)
		}
	}
	if mode == "" {
		mode = NeutralToolChoiceAuto
	}
	return &NeutralToolChoice{Mode: mode, AllowedNames: allowed}
}
