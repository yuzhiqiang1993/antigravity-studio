package codec

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"mime"
	"strings"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/ianaindex"
	"golang.org/x/text/encoding/unicode/utf32"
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
			if err := readGeminiPart(req, part, msgIdx, partIdx, pending, &contents, &toolResults, diag); err != nil {
				return nil, err
			}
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
			if len(toolResults) > 0 {
				role = NeutralRoleUser
			}
			req.Messages = append(req.Messages, NeutralMessage{Role: role, Contents: contents})
		}
	}

	req.Tools = readGeminiTools(payload, root)
	req.ToolChoice = readGeminiToolChoice(payload, root)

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
	req *NeutralRequest,
	part map[string]any,
	msgIdx, partIdx int,
	pending *pendingToolCalls,
	blocks *[]NeutralContent,
	results *[]NeutralContent,
	diag *model.DiagnosticCollector,
) error {
	if fc, ok := mapValue(part, "functionCall", "function_call"); ok {
		name := stringValue(fc, "name")
		id := firstStringValue([]string{"id", "call_id", "callId"}, fc, part)
		syntheticID := id == ""
		if syntheticID {
			req.HasStrippedToolIDs = true
			id = pending.next(name, msgIdx, partIdx)
		}
		args := jsonTextValue(fc, "args", "arguments")
		if args == "" {
			args = "{}"
		}
		pending.add(name, id)
		*blocks = append(*blocks, NeutralContent{
			Kind:            NeutralContentToolCall,
			syntheticCallID: syntheticID,
			ToolCallID:      id,
			ToolName:        name,
			Arguments:       args,
		})
		return nil
	}

	if fr, ok := mapValue(part, "functionResponse", "function_response"); ok {
		name := stringValue(fr, "name")
		explicit := firstStringValue([]string{"id", "toolCallId", "tool_call_id", "call_id", "callId"}, fr, part)
		if explicit == "" {
			req.HasStrippedToolIDs = true
		}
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
		for subIdx, subPartRaw := range arrayValue(fr, "parts") {
			subPart, ok := subPartRaw.(map[string]any)
			if !ok {
				continue
			}
			if subText, ok := subPart["text"].(string); ok && subText != "" {
				*blocks = append(*blocks, NeutralContent{Kind: NeutralContentText, Text: subText})
			} else if inline, ok := mapValue(subPart, "inlineData", "inline_data"); ok {
				decoded, err := parseGeminiInlineData(inline, diag, fmt.Sprintf("contents[%d].parts[%d].functionResponse.parts[%d]", msgIdx, partIdx, subIdx))
				if err != nil {
					return err
				}
				*blocks = append(*blocks, decoded)
			}
		}
		return nil
	}

	if inline, ok := mapValue(part, "inlineData", "inline_data"); ok {
		decoded, err := parseGeminiInlineData(inline, diag, fmt.Sprintf("contents[%d].parts[%d]", msgIdx, partIdx))
		if err != nil {
			return err
		}
		*blocks = append(*blocks, decoded)
		return nil
	}

	text, hasText := part["text"].(string)
	thought, _ := part["thought"].(bool)
	signature := firstStringValue([]string{"thoughtSignature", "thought_signature"}, part, nil)
	if !hasText && !thought {
		// 只有签名、没有正文或 thought 标记的 part 不携带可转换内容。
		return nil
	}

	if thought {
		if n := len(*blocks); n > 0 && (*blocks)[n-1].Kind == NeutralContentThinking {
			(*blocks)[n-1].Text += text
			if signature != "" {
				sig := signature
				(*blocks)[n-1].Signature = &sig
			}
			return nil
		}
		block := NeutralContent{Kind: NeutralContentThinking, Text: text}
		if signature != "" {
			sig := signature
			block.Signature = &sig
		}
		*blocks = append(*blocks, block)
		return nil
	}

	// thought=false 的正文即使带签名也按正文处理：签名只对 Gemini 有效，
	// 不能把回答误判成思考块。
	*blocks = append(*blocks, NeutralContent{Kind: NeutralContentText, Text: text})
	return nil
}

const maxGeminiTextInlineBytes = 2 << 20

func parseGeminiInlineData(inline map[string]any, diag *model.DiagnosticCollector, path string) (NeutralContent, error) {
	rawMime := firstStringValue([]string{"mimeType", "mime_type"}, inline, nil)
	base := normalizeBaseMime(rawMime)
	data := stringValue(inline, "data")
	if !isTextInlineMime(base) {
		if base == "" {
			base = "application/octet-stream"
		}
		return NeutralContent{Kind: NeutralContentImage, MimeType: base, Data: data}, nil
	}
	raw, err := decodeBase64Bounded(data, maxGeminiTextInlineBytes)
	if err != nil {
		return NeutralContent{}, err
	}
	_, params, _ := mime.ParseMediaType(rawMime)
	text, warning := decodeTextAttachmentBytes(raw, params["charset"])
	if warning != "" {
		source := model.ProtocolGeminiGenerateContent
		diag.Record(model.ConversionDiagnostic{
			Code:           model.DiagnosticGeminiAttachmentCharsetFallback,
			Severity:       model.DiagnosticSeverityWarning,
			Message:        warning,
			Path:           &path,
			SourceProtocol: &source,
		})
	}
	label := base
	if name := firstStringValue([]string{"displayName", "display_name"}, inline, nil); name != "" {
		label = fmt.Sprintf("%s (%s)", name, base)
	}
	return NeutralContent{Kind: NeutralContentText, Text: fmt.Sprintf("[%s]\n%s", label, text)}, nil
}

func decodeBase64Bounded(data string, maxDecodedBytes int) ([]byte, error) {
	maxChars := ((maxDecodedBytes + 2) / 3) * 4
	nonWS := 0
	urlSafe := false
	hasPadding := false
	for i := 0; i < len(data); i++ {
		b := data[i]
		if b == ' ' || b == '\n' || b == '\r' || b == '\t' || b == '\v' || b == '\f' {
			continue
		}
		nonWS++
		if nonWS > maxChars {
			return nil, fmt.Errorf("文本内联附件解码体积超过 %d 字节上限", maxDecodedBytes)
		}
		if b == '-' || b == '_' {
			urlSafe = true
		} else if b == '=' {
			hasPadding = true
		}
	}
	if nonWS == 0 {
		return nil, nil
	}
	var cleaned strings.Builder
	cleaned.Grow(nonWS)
	for i := 0; i < len(data); i++ {
		b := data[i]
		if b == ' ' || b == '\n' || b == '\r' || b == '\t' || b == '\v' || b == '\f' {
			continue
		}
		cleaned.WriteByte(b)
	}
	enc := base64.RawStdEncoding
	switch {
	case urlSafe && hasPadding:
		enc = base64.URLEncoding
	case urlSafe:
		enc = base64.RawURLEncoding
	case hasPadding:
		enc = base64.StdEncoding
	}
	raw, err := enc.DecodeString(cleaned.String())
	if err != nil {
		return nil, fmt.Errorf("文本内联附件 base64 解码失败: %w", err)
	}
	if len(raw) > maxDecodedBytes {
		return nil, fmt.Errorf("文本内联附件解码体积超过 %d 字节上限", maxDecodedBytes)
	}
	return raw, nil
}

func normalizeBaseMime(mimeType string) string {
	base, _, _ := strings.Cut(mimeType, ";")
	base = strings.ToLower(strings.TrimSpace(base))
	if base == "image/jpg" {
		return "image/jpeg"
	}
	return base
}

func isTextInlineMime(baseMime string) bool {
	if strings.HasPrefix(baseMime, "text/") || strings.HasSuffix(baseMime, "+json") || strings.HasSuffix(baseMime, "+xml") {
		return true
	}
	switch baseMime {
	case "application/json", "application/xml", "application/javascript",
		"application/yaml", "application/x-yaml", "application/toml",
		"application/typescript", "application/x-sh":
		return true
	default:
		return false
	}
}

// BOM 优先于 MIME charset；缺省 UTF-8。只有发生替换或编码未知时记录警告。
func decodeTextAttachmentBytes(raw []byte, charset string) (string, string) {
	for _, bom := range []struct{ prefix, charset string }{
		{"\x00\x00\xFE\xFF", "utf-32be"}, {"\xFF\xFE\x00\x00", "utf-32le"},
		{"\xEF\xBB\xBF", "utf-8"}, {"\xFF\xFE", "utf-16le"}, {"\xFE\xFF", "utf-16be"},
	} {
		if bytes.HasPrefix(raw, []byte(bom.prefix)) {
			raw, charset = raw[len(bom.prefix):], bom.charset
			break
		}
	}
	var enc encoding.Encoding
	charset = strings.ToLower(strings.TrimSpace(charset))
	switch charset {
	case "", "utf-8", "utf8":
		if utf8.Valid(raw) {
			return string(raw), ""
		}
		return strings.ToValidUTF8(string(raw), "�"), "文本附件中的无效 UTF-8 字节已替换为 �"
	case "utf-32le", "utf32le":
		enc = utf32.UTF32(utf32.LittleEndian, utf32.IgnoreBOM)
	case "utf-32", "utf32", "utf-32be", "utf32be":
		enc = utf32.UTF32(utf32.BigEndian, utf32.IgnoreBOM)
	case "utf16", "utf16le", "utf16be":
		enc, _ = ianaindex.MIME.Encoding("utf-" + charset[3:])
	default:
		enc, _ = ianaindex.MIME.Encoding(charset)
	}
	if enc == nil {
		return strings.ToValidUTF8(string(raw), "�"), "文本附件声明了未知字符集，已按 UTF-8 解码"
	}
	text, err := enc.NewDecoder().Bytes(raw)
	if err != nil {
		return strings.ToValidUTF8(string(raw), "�"), "文本附件字符集解码失败，已按 UTF-8 解码"
	}
	if bytes.ContainsRune(text, utf8.RuneError) {
		// 合法原文也可能包含 �，回编码确认后才报告字节损失。
		restored, err := enc.NewEncoder().Bytes(text)
		if err != nil || !bytes.Equal(restored, raw) {
			return string(text), "文本附件中的无效字符已替换为 �"
		}
	}
	return string(text), ""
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
			rawSchema, hasRawSchema := mapValue(fn, "parametersJsonSchema", "parameters_json_schema")
			params := rawSchema
			if !hasRawSchema {
				params = firstMapValue([]string{"parameters", "parameters_schema", "input_schema"}, fn)
			}
			tools = append(tools, NeutralToolDefinition{
				Name:          name,
				Description:   stringValue(fn, "description"),
				Parameters:    params,
				RawJSONSchema: hasRawSchema,
				Kind:          NeutralToolFunction,
			})
		}
	}
	return tools
}

func readGeminiToolChoice(payload, root map[string]any) *NeutralToolChoice {
	tc := firstMapValue([]string{"toolConfig", "tool_config"}, payload, root)
	if tc == nil {
		return nil
	}
	fc, ok := mapValue(tc, "functionCallingConfig", "function_calling_config")
	if !ok {
		return nil
	}
	rawMode := strings.ToUpper(stringValue(fc, "mode"))
	var allowed []string
	for _, item := range arrayValue(fc, "allowedFunctionNames", "allowed_function_names") {
		if name, ok := item.(string); ok && strings.TrimSpace(name) != "" {
			allowed = append(allowed, strings.TrimSpace(name))
		}
	}
	var mode NeutralToolChoiceMode
	switch rawMode {
	case "AUTO":
		mode = NeutralToolChoiceAuto
	case "ANY":
		mode = NeutralToolChoiceRequired
	case "NONE":
		mode = NeutralToolChoiceNone
	}
	if mode == "" && len(allowed) == 0 {
		return nil
	}
	if mode == "" {
		mode = NeutralToolChoiceAuto
	}
	return &NeutralToolChoice{Mode: mode, AllowedNames: allowed}
}

// ---------------------------------------------------------------------------
// Anthropic Messages 体
// ---------------------------------------------------------------------------
