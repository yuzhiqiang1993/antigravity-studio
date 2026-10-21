package proxy

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 入站请求归一化解析。
//
// 1:1 对齐 CMP `proxy/parser/AntigravityRequestParser.kt`：
// 支持 Antigravity/Gemini 原生体（含 /v1internal 的 request 信封）与
// OpenAI Chat Completions 体，统一产出 NeutralRequest。

// ParseInboundRequest 解析客户端请求体为中立请求。
//
// streamHint 来自路径判定（streamGenerateContent 等），当请求体未显式声明 stream 时作为兜底。
func ParseInboundRequest(body []byte, streamHint bool) (*NeutralRequest, error) {
	return ParseInboundRequestWithDiagnostics(body, streamHint, nil)
}

// ParseInboundRequestWithDiagnostics 解析请求并记录有损转换诊断。
func ParseInboundRequestWithDiagnostics(body []byte, streamHint bool, diag *model.DiagnosticCollector) (*NeutralRequest, error) {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, fmt.Errorf("请求体不是合法 JSON 对象: %w", err)
	}
	if root == nil {
		return nil, fmt.Errorf("请求体为空对象")
	}

	payload := root
	if req, ok := root["request"].(map[string]any); ok {
		payload = req
	}

	switch {
	case payload["contents"] != nil || root["contents"] != nil:
		return parseGeminiNeutral(root, payload, streamHint, diag)
	case payload["messages"] != nil || root["messages"] != nil:
		return parseOpenAIChatNeutral(root, payload, streamHint, diag)
	case payload["input"] != nil || root["input"] != nil:
		return parseResponsesNeutral(root, payload, streamHint, diag)
	default:
		return nil, fmt.Errorf("无法识别的入站请求格式：既无 contents 也无 messages")
	}
}

// ---------------------------------------------------------------------------
// Gemini / Antigravity 原生体
// ---------------------------------------------------------------------------

func parseGeminiNeutral(root, payload map[string]any, streamHint bool, diag *model.DiagnosticCollector) (*NeutralRequest, error) {
	req := &NeutralRequest{
		OriginalModelID:  firstStringValue([]string{"model", "requestedModel", "requested_model", "planModel", "plan_model", "modelId", "model_id"}, root, payload),
		Stream:           firstBoolValue([]string{"stream", "streaming"}, payload, root),
		OutputModalities: readOutputModalities(payload, root),
	}
	if !req.Stream && streamHint {
		req.Stream = true
	}
	req.OriginalModelID = strings.TrimPrefix(req.OriginalModelID, "models/")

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
				continue
			}
			readGeminiPart(part, msgIdx, partIdx, pending, &contents, &toolResults)
		}

		if len(contents) > 0 || len(toolResults) == 0 {
			req.Messages = append(req.Messages, NeutralMessage{Role: role, Contents: contents})
		}
		for _, result := range toolResults {
			req.Messages = append(req.Messages, NeutralMessage{
				Role:       NeutralRoleTool,
				Contents:   []NeutralContent{result},
				ToolCallID: result.ToolCallID,
				Name:       result.ToolName,
			})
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

// readGeminiPart 解析单个 Gemini part（1:1 对齐 CMP readGeminiPart）。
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
	if !hasText && !thought && signature == "" {
		return
	}

	if thought || signature != "" {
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
			params, _ := firstElementValue([]string{"parameters", "parameters_schema", "input_schema"}, fn, nil)
			paramsMap, _ := params.(map[string]any)
			tools = append(tools, NeutralToolDefinition{
				Name:        name,
				Description: stringValue(fn, "description"),
				Parameters:  paramsMap,
				Kind:        NeutralToolFunction,
			})
		}
	}
	return tools
}

// ---------------------------------------------------------------------------
// OpenAI Chat Completions 体
// ---------------------------------------------------------------------------

func parseOpenAIChatNeutral(root, payload map[string]any, streamHint bool, diag *model.DiagnosticCollector) (*NeutralRequest, error) {
	req := &NeutralRequest{
		OriginalModelID: firstStringValue([]string{"model", "modelId", "model_id"}, root, payload),
		Stream:          firstBoolValue([]string{"stream"}, payload, root),
		Temperature:     firstFloatValue([]string{"temperature"}, payload, root),
		MaxTokens:       firstIntValue([]string{"max_tokens", "max_completion_tokens"}, payload, root),
		TopP:            firstFloatValue([]string{"top_p"}, payload, root),
	}
	if !req.Stream && streamHint {
		req.Stream = true
	}
	req.OriginalModelID = strings.TrimPrefix(req.OriginalModelID, "models/")

	pending := newPendingToolCalls()
	for msgIdx, item := range firstArrayValue([]string{"messages"}, payload, root) {
		message, ok := item.(map[string]any)
		if !ok {
			continue
		}
		roleText := strings.ToLower(stringValue(message, "role"))
		toolCallID := firstStringValue([]string{"tool_call_id", "toolCallId"}, message, nil)

		contents := make([]NeutralContent, 0, 4)
		switch content := message["content"].(type) {
		case string:
			if content != "" {
				contents = append(contents, NeutralContent{Kind: NeutralContentText, Text: content})
			}
		case []any:
			for _, partItem := range content {
				part, ok := partItem.(map[string]any)
				if !ok {
					continue
				}
				switch strings.ToLower(stringValue(part, "type")) {
				case "text", "input_text", "output_text":
					if text, ok := part["text"].(string); ok {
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
					}
				}
			}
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
			if id == "" {
				id = pending.next(name, msgIdx, callIdx)
			}
			args := jsonTextValue(fn, "arguments", "args")
			if args == "" {
				args = "{}"
			}
			pending.add(name, id)
			contents = append(contents, NeutralContent{
				Kind:       NeutralContentToolCall,
				ToolCallID: id,
				ToolName:   name,
				Arguments:  args,
			})
		}

		if roleText == "tool" || toolCallID != "" {
			name := stringValue(message, "name")
			id := pending.resolve(name, toolCallID, msgIdx, 0)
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
			continue
		}

		if len(contents) > 0 {
			req.Messages = append(req.Messages, NeutralMessage{Role: neutralRoleOf(roleText), Contents: contents})
		}
	}

	for _, item := range firstArrayValue([]string{"tools"}, payload, root) {
		tool, ok := item.(map[string]any)
		if !ok {
			continue
		}
		switch strings.ToLower(stringValue(tool, "type")) {
		case "namespace":
			// Responses 命名空间工具：扁平化为 ns__name（1:1 对齐 CMP readTools）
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
				params, _ := firstElementValue([]string{"parameters", "parameters_schema", "input_schema"}, fn, nil)
				paramsMap, _ := params.(map[string]any)
				req.Tools = append(req.Tools, NeutralToolDefinition{
					Name:        ns + "__" + childName,
					Description: stringValue(fn, "description"),
					Parameters:  paramsMap,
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
			params, _ := firstElementValue([]string{"parameters", "parameters_schema", "input_schema"}, tool, nil)
			paramsMap, _ := params.(map[string]any)
			req.Tools = append(req.Tools, NeutralToolDefinition{
				Name:         name,
				Description:  stringValue(tool, "description"),
				Parameters:   paramsMap,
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
			params, _ := firstElementValue([]string{"parameters"}, fn, nil)
			paramsMap, _ := params.(map[string]any)
			req.Tools = append(req.Tools, NeutralToolDefinition{
				Name:        name,
				Description: stringValue(fn, "description"),
				Parameters:  paramsMap,
				Kind:        NeutralToolFunction,
			})
		}
	}

	return req, nil
}

// ---------------------------------------------------------------------------
// OpenAI Responses 体
// ---------------------------------------------------------------------------

func parseResponsesNeutral(root, payload map[string]any, streamHint bool, diag *model.DiagnosticCollector) (*NeutralRequest, error) {
	req := &NeutralRequest{
		OriginalModelID: firstStringValue([]string{"model", "modelId", "model_id"}, root, payload),
		Stream:          firstBoolValue([]string{"stream"}, payload, root),
		Temperature:     firstFloatValue([]string{"temperature"}, payload, root),
		MaxTokens:       firstIntValue([]string{"max_output_tokens", "max_tokens"}, payload, root),
		SystemPrompt:    firstStringValue([]string{"instructions", "system"}, payload, root),
	}
	if !req.Stream && streamHint {
		req.Stream = true
	}
	req.OriginalModelID = strings.TrimPrefix(req.OriginalModelID, "models/")

	pending := newPendingToolCalls()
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
					continue
				}
				switch strings.ToLower(stringValue(item, "type")) {
				case "function_call":
					name := stringValue(item, "name")
					id := firstStringValue([]string{"call_id", "id"}, item)
					if id == "" {
						id = pending.next(name, itemIdx, 0)
					}
					args := stringValue(item, "arguments")
					if args == "" {
						args = "{}"
					}
					pending.add(name, id)
					req.Messages = append(req.Messages, NeutralMessage{
						Role: NeutralRoleAssistant,
						Contents: []NeutralContent{{
							Kind: NeutralContentToolCall, ToolCallID: id, ToolName: name, Arguments: args,
						}},
					})
				case "function_call_output":
					id := firstStringValue([]string{"call_id", "id"}, item)
					output := jsonTextValue(item, "output", "content")
					if output == "" {
						output = "{}"
					}
					req.Messages = append(req.Messages, NeutralMessage{
						Role: NeutralRoleTool,
						Contents: []NeutralContent{{
							Kind: NeutralContentToolResult, ToolCallID: id, Text: output,
						}},
						ToolCallID: id,
					})
				default:
					role := neutralRoleOf(stringValue(item, "role"))
					contents := readResponsesContent(item)
					if len(contents) > 0 {
						req.Messages = append(req.Messages, NeutralMessage{Role: role, Contents: contents})
					}
				}
			}
		}
	}

	for _, toolValue := range firstArrayValue([]string{"tools"}, payload, root) {
		tool, ok := toolValue.(map[string]any)
		if !ok || stringValue(tool, "type") != "function" {
			continue
		}
		name := stringValue(tool, "name")
		if name == "" {
			continue
		}
		params, _ := firstElementValue([]string{"parameters"}, tool)
		paramsMap, _ := params.(map[string]any)
		req.Tools = append(req.Tools, NeutralToolDefinition{
			Name:        name,
			Description: stringValue(tool, "description"),
			Parameters:  paramsMap,
			Kind:        NeutralToolFunction,
		})
	}
	return req, nil
}

func readResponsesContent(item map[string]any) []NeutralContent {
	contents := make([]NeutralContent, 0, 2)
	switch content := item["content"].(type) {
	case string:
		if content != "" {
			contents = append(contents, NeutralContent{Kind: NeutralContentText, Text: content})
		}
	case []any:
		for _, partValue := range content {
			part, ok := partValue.(map[string]any)
			if !ok {
				continue
			}
			switch strings.ToLower(stringValue(part, "type")) {
			case "input_text", "output_text", "text":
				if text := stringValue(part, "text"); text != "" {
					contents = append(contents, NeutralContent{Kind: NeutralContentText, Text: text})
				}
			case "input_image", "image_url":
				url := stringValue(part, "image_url")
				if obj, ok := mapValue(part, "image_url", "imageUrl"); ok {
					url = stringValue(obj, "url")
				}
				if mime, data, ok := parseDataURL(url); ok {
					contents = append(contents, NeutralContent{Kind: NeutralContentImage, MimeType: mime, Data: data})
				}
			}
		}
	}
	return contents
}

// ---------------------------------------------------------------------------
// 工具调用 ID 追踪
// ---------------------------------------------------------------------------

// pendingToolCalls 维护工具调用 ID 的生成与回填。
//
// Gemini 原生请求的 functionCall 经常不带 id，而 functionResponse 只能靠 name 关联，
// 这里按 name 维护队列，保证「调用 → 结果」能稳定配对。
type pendingToolCalls struct {
	byName map[string][]string
	seq    int
}

func newPendingToolCalls() *pendingToolCalls {
	return &pendingToolCalls{byName: make(map[string][]string)}
}

func (p *pendingToolCalls) next(name string, msgIdx, partIdx int) string {
	p.seq++
	return fmt.Sprintf("call_%d_%d_%d", msgIdx, partIdx, p.seq)
}

func (p *pendingToolCalls) add(name, id string) {
	if name == "" || id == "" {
		return
	}
	p.byName[name] = append(p.byName[name], id)
}

func (p *pendingToolCalls) resolve(name, explicitID string, msgIdx, partIdx int) string {
	if explicitID != "" {
		return explicitID
	}
	if ids := p.byName[name]; len(ids) > 0 {
		id := ids[0]
		p.byName[name] = ids[1:]
		return id
	}
	return p.next(name, msgIdx, partIdx)
}

// ---------------------------------------------------------------------------
// 通用 JSON 取值助手
// ---------------------------------------------------------------------------

func neutralRoleOf(role string) NeutralRole {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "system":
		return NeutralRoleSystem
	case "assistant", "model":
		return NeutralRoleAssistant
	case "tool", "function":
		return NeutralRoleTool
	default:
		return NeutralRoleUser
	}
}

func parseDataURL(raw string) (mimeType, data string, ok bool) {
	if !strings.HasPrefix(raw, "data:") {
		return "", "", false
	}
	rest := strings.TrimPrefix(raw, "data:")
	comma := strings.Index(rest, ",")
	if comma < 0 {
		return "", "", false
	}
	header := rest[:comma]
	payload := rest[comma+1:]
	if !strings.Contains(header, ";base64") {
		return "", "", false
	}
	mimeType = strings.TrimSuffix(header, ";base64")
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	return mimeType, payload, true
}

func mapValue(m map[string]any, keys ...string) (map[string]any, bool) {
	for _, key := range keys {
		if v, ok := m[key].(map[string]any); ok {
			return v, true
		}
	}
	return nil, false
}

func arrayValue(m map[string]any, keys ...string) []any {
	for _, key := range keys {
		if v, ok := m[key].([]any); ok {
			return v
		}
	}
	return nil
}

func stringValue(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

// firstElementValue 按「key 优先、容器次之」的顺序取第一个命中的值
// （对齐 CMP firstElement 的变参语义：外层遍历 key，内层遍历容器）。
func firstElementValue(keys []string, containers ...map[string]any) (any, bool) {
	for _, key := range keys {
		for _, src := range containers {
			if src == nil {
				continue
			}
			if v, ok := src[key]; ok && v != nil {
				return v, true
			}
		}
	}
	return nil, false
}

func firstStringValue(keys []string, containers ...map[string]any) string {
	if v, ok := firstElementValue(keys, containers...); ok {
		if s, ok := v.(string); ok {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func firstBoolValue(keys []string, containers ...map[string]any) bool {
	if v := firstBoolPtrValue(keys, containers...); v != nil {
		return *v
	}
	return false
}

func firstBoolPtrValue(keys []string, containers ...map[string]any) *bool {
	if v, ok := firstElementValue(keys, containers...); ok {
		if b, ok := v.(bool); ok {
			return &b
		}
	}
	return nil
}

func firstFloatValue(keys []string, containers ...map[string]any) *float64 {
	if v, ok := firstElementValue(keys, containers...); ok {
		switch n := v.(type) {
		case float64:
			return &n
		case int:
			f := float64(n)
			return &f
		}
	}
	return nil
}

func firstIntValue(keys []string, containers ...map[string]any) *int {
	if v, ok := firstElementValue(keys, containers...); ok {
		switch n := v.(type) {
		case float64:
			i := int(n)
			return &i
		case int:
			return &n
		}
	}
	return nil
}

func firstArrayValue(keys []string, containers ...map[string]any) []any {
	if v, ok := firstElementValue(keys, containers...); ok {
		if arr, ok := v.([]any); ok {
			return arr
		}
	}
	return nil
}

func firstMapValue(keys []string, containers ...map[string]any) map[string]any {
	if v, ok := firstElementValue(keys, containers...); ok {
		if m, ok := v.(map[string]any); ok {
			return m
		}
	}
	return nil
}

// jsonTextValue 把任意 JSON 值序列化为文本（对象/数组输出紧凑 JSON）。
func jsonTextValue(m map[string]any, keys ...string) string {
	if m == nil {
		return ""
	}
	for _, key := range keys {
		v, ok := m[key]
		if !ok || v == nil {
			continue
		}
		switch t := v.(type) {
		case string:
			return t
		default:
			if raw, err := json.Marshal(t); err == nil {
				return string(raw)
			}
		}
	}
	return ""
}

// readOutputModalities 读取宿主声明的输出模态（对齐 CMP readOutputModalities）。
func readOutputModalities(payload, root map[string]any) []string {
	generation := firstMapValue([]string{"generationConfig", "generation_config"}, payload, root)
	for _, key := range []string{"responseModalities", "response_modalities", "outputModalities", "output_modalities"} {
		for _, src := range []map[string]any{generation, payload, root} {
			if src == nil {
				continue
			}
			switch v := src[key].(type) {
			case []any:
				out := make([]string, 0, len(v))
				for _, item := range v {
					if s, ok := item.(string); ok {
						out = append(out, strings.ToLower(strings.TrimSpace(s)))
					}
				}
				if len(out) > 0 {
					return out
				}
			case string:
				parts := strings.Split(v, ",")
				out := make([]string, 0, len(parts))
				for _, p := range parts {
					if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
						out = append(out, p)
					}
				}
				if len(out) > 0 {
					return out
				}
			}
		}
	}
	return nil
}
