package codec

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// OpenAI Responses 请求体构造。
//
// input 数组（首条系统消息 / message / function_call / function_call_output / 加密推理回放）、
// store=false、reasoning.effort、扁平化工具定义、allowed_tools 与 max_output_tokens。

var responsesProtectedKeys = map[string]struct{}{
	"model":               {},
	"input":               {},
	"instructions":        {},
	"tools":               {},
	"tool_choice":         {},
	"parallel_tool_calls": {},
	"stream":              {},
	"store":               {},
	"reasoning":           {},
	"include":             {},
	"prompt_cache_key":    {},
	"max_output_tokens":   {},
}

// BuildOpenAIResponsesRequestBody 构造 OpenAI Responses 上游请求体。
func BuildOpenAIResponsesRequestBody(req *NeutralRequest, exec *ResolvedExecution, diag *model.DiagnosticCollector) ([]byte, error) {
	input := make([]any, 0, len(req.Messages)+len(req.HistoryUpdates)+1)
	if req.OfficialOpenAI && req.SystemPrompt != "" {
		systemRole := "system"
		if req.PreferDeveloperRole {
			systemRole = "developer"
		}
		input = append(input, map[string]any{"role": systemRole, "content": req.SystemPrompt})
	}
	updateRole := "user"
	if req.OfficialOpenAI || req.PreferDeveloperRole {
		updateRole = "developer"
	}
	appendUpdate := func(text string) {
		input = append(input, map[string]any{"role": updateRole, "content": text})
	}
	nextUpdate := 0
	for msgIdx, message := range req.Messages {
		if message.Role != NeutralRoleTool {
			nextUpdate = applyHistoryUpdatesAt(nextUpdate, req.HistoryUpdates, msgIdx, appendUpdate)
		}
		items, err := encodeResponsesMessage(message)
		if err != nil {
			return nil, err
		}
		input = append(input, items...)
	}
	applyHistoryUpdatesAt(nextUpdate, req.HistoryUpdates, len(req.Messages), appendUpdate)

	body := map[string]any{
		"model":  req.TargetModelID,
		"input":  input,
		"store":  false,
		"stream": req.Stream,
	}
	if !req.OfficialOpenAI && req.SystemPrompt != "" {
		body["instructions"] = req.SystemPrompt
	}
	if exec != nil {
		if exec.Temperature != nil {
			body["temperature"] = *exec.Temperature
		}
		if exec.TopP != nil {
			body["top_p"] = *exec.TopP
		}
		if exec.MaxTokens != nil {
			body["max_output_tokens"] = *exec.MaxTokens
		}
		if effort := reasoningEffortOf(exec); effort != "" {
			body["reasoning"] = map[string]any{"effort": effort}
		}
	} else {
		if req.Temperature != nil {
			body["temperature"] = *req.Temperature
		}
		if req.TopP != nil {
			body["top_p"] = *req.TopP
		}
		if req.MaxTokens != nil {
			body["max_output_tokens"] = *req.MaxTokens
		}
	}
	if req.OfficialOpenAI {
		body["include"] = []string{"reasoning.encrypted_content"}
		if req.PromptCacheKey != "" {
			body["prompt_cache_key"] = req.PromptCacheKey
		}
	}

	if err := applyResponsesTools(body, req, diag); err != nil {
		return nil, err
	}

	mergeExtraBodyWithProtection(body, req.ExtraBody, responsesProtectedKeys)
	exec.ApplyOpenAIServiceTier(body)

	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("序列化 Responses 请求失败: %w", err)
	}
	return raw, nil
}

func applyResponsesTools(body map[string]any, req *NeutralRequest, diag *model.DiagnosticCollector) error {
	selected, choice, err := resolveToolChoice(req)
	if err != nil {
		return err
	}
	declarations := selected
	if req.OfficialOpenAI {
		// 官方端点支持 allowed_tools，保留完整声明以复用缓存前缀。
		declarations = req.Tools
	}
	tools := buildResponsesTools(declarations, diag)
	if len(tools) == 0 {
		return nil
	}
	body["tools"] = tools
	if req.SingleToolCall || req.HasStrippedToolIDs {
		body["parallel_tool_calls"] = false
	}
	if choice == nil {
		return nil
	}
	switch choice.Mode {
	case NeutralToolChoiceNone:
		body["tool_choice"] = "none"
	case NeutralToolChoiceTool:
		body["tool_choice"] = map[string]any{"type": "function", "name": choice.ToolName}
	default:
		mode := "auto"
		if choice.Mode == NeutralToolChoiceRequired {
			mode = "required"
		}
		if req.OfficialOpenAI && len(selected) < len(tools) {
			refs := make([]any, 0, len(selected))
			for _, tool := range selected {
				refs = append(refs, map[string]any{"type": "function", "name": tool.Name})
			}
			body["tool_choice"] = map[string]any{"type": "allowed_tools", "mode": mode, "tools": refs}
		} else if mode == "required" {
			body["tool_choice"] = mode
		}
	}
	return nil
}

// encodeResponsesMessage 把单条中立消息编码为 Responses input 条目。
func encodeResponsesMessage(message NeutralMessage) ([]any, error) {
	if message.Role == NeutralRoleSystem {
		return nil, nil
	}
	if result := firstToolResult(message.Contents); result != nil {
		return []any{map[string]any{
			"type":    "function_call_output",
			"call_id": result.ToolCallID,
			"output":  result.Text,
		}}, nil
	}
	if message.Role == NeutralRoleAssistant {
		return encodeResponsesAssistantMessage(message)
	}

	content := make([]any, 0, len(message.Contents))
	for _, block := range message.Contents {
		switch block.Kind {
		case NeutralContentText:
			if block.Text == "" {
				continue
			}
			content = append(content, map[string]any{"type": "input_text", "text": block.Text})
		case NeutralContentImage:
			if block.Data == "" {
				return nil, fmt.Errorf("Responses 图片缺少可转换的 base64 数据")
			}
			content = append(content, map[string]any{
				"type":      "input_image",
				"image_url": fmt.Sprintf("data:%s;base64,%s", block.MimeType, block.Data),
			})
		}
	}
	if len(content) == 0 {
		return nil, nil
	}
	return []any{map[string]any{"role": "user", "content": content}}, nil
}

// encodeResponsesAssistantMessage 按原始顺序编码助手的思考、commentary、正文与工具调用，
// 宿主合并多段 commentary 文本时自动按缓存边界拆回各工具前且不重复发送文本。
func encodeResponsesAssistantMessage(message NeutralMessage) ([]any, error) {
	reasonings := make([]any, 0, 1)
	var inboundTexts []string
	var replayMsgTexts []string

	for _, block := range message.Contents {
		switch block.Kind {
		case NeutralContentText:
			if block.Text != "" {
				inboundTexts = append(inboundTexts, block.Text)
			}
		case NeutralContentThinking:
			if strings.TrimSpace(block.Text) == "" {
				continue
			}
			reasonings = append(reasonings, map[string]any{
				"type":    "reasoning",
				"summary": []any{map[string]any{"type": "summary_text", "text": block.Text}},
				"content": []any{},
			})
		case NeutralContentToolCall:
			if replay := matchingResponsesReplay(block); replay != nil {
				for _, item := range replay.PrefixItems {
					if text, ok := replayAssistantMessageText(item); ok {
						replayMsgTexts = append(replayMsgTexts, text)
					}
				}
			}
		}
	}

	useReplayMessages := false
	if len(replayMsgTexts) > 0 {
		if len(inboundTexts) == 0 {
			useReplayMessages = true
		} else if _, ok := consumeReplayMessageTexts(inboundTexts, replayMsgTexts); ok {
			useReplayMessages = true
		}
	}

	items := make([]any, 0, len(reasonings)+len(message.Contents)+2)
	items = append(items, reasonings...)

	pendingContent := make([]any, 0, 2)
	trailingContent := make([]any, 0, 1)
	flushContent := func(parts *[]any) {
		if len(*parts) == 0 {
			return
		}
		items = append(items, map[string]any{"role": "assistant", "content": *parts})
		*parts = nil
	}
	remainingReplay := replayMsgTexts
	lastToolPos := -1
	for idx, block := range message.Contents {
		if block.Kind == NeutralContentToolCall {
			lastToolPos = idx
		}
	}

	for idx, block := range message.Contents {
		switch block.Kind {
		case NeutralContentText:
			if block.Text == "" {
				continue
			}
			text := block.Text
			if useReplayMessages && len(remainingReplay) > 0 {
				var consumed int
				text, consumed = stripReplayPrefixesFromText(text, remainingReplay)
				remainingReplay = remainingReplay[consumed:]
				if text == "" {
					continue
				}
				// 合并文本被全部 commentary 剥离后若仍有尾随正文，放到最后一个工具之后。
				if len(remainingReplay) == 0 && idx < lastToolPos {
					trailingContent = append(trailingContent, map[string]any{"type": "output_text", "text": text})
					continue
				}
			}
			pendingContent = append(pendingContent, map[string]any{"type": "output_text", "text": text})
		case NeutralContentToolCall:
			args := CanonicalJSONString(block.Arguments)
			if replay := matchingResponsesReplay(block); replay != nil {
				for _, item := range replay.PrefixItems {
					if !useReplayMessages && stringValue(item, "type") == "message" {
						continue
					}
					items = append(items, item)
				}
			}
			flushContent(&pendingContent)
			items = append(items, map[string]any{
				"type":      "function_call",
				"call_id":   block.ToolCallID,
				"name":      block.ToolName,
				"arguments": args,
			})
		}
	}
	flushContent(&pendingContent)
	flushContent(&trailingContent)
	return items, nil
}

func matchingResponsesReplay(block NeutralContent) *ResponsesReasoningBundle {
	replay := block.responsesReplay
	if replay == nil {
		return nil
	}
	args := CanonicalJSONString(block.Arguments)
	if replay.CallID != block.ToolCallID || replay.ToolName != block.ToolName || replay.CanonicalArgs != args {
		return nil
	}
	return replay
}

func replayAssistantMessageText(item map[string]any) (string, bool) {
	if stringValue(item, "type") != "message" {
		return "", false
	}
	var b strings.Builder
	for _, raw := range arrayValue(item, "content") {
		if part, ok := raw.(map[string]any); ok {
			if text := stringValue(part, "text"); text != "" {
				b.WriteString(text)
			}
		}
	}
	text := strings.TrimSpace(b.String())
	return text, text != ""
}

func consumeReplayMessageTexts(inboundTexts, replayTexts []string) (string, bool) {
	remaining := strings.TrimSpace(strings.Join(inboundTexts, "\n"))
	for _, seg := range replayTexts {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		remaining = strings.TrimLeft(remaining, " \t\r\n")
		if !strings.HasPrefix(remaining, seg) {
			return "", false
		}
		remaining = remaining[len(seg):]
	}
	return strings.TrimSpace(remaining), true
}

func stripReplayPrefixesFromText(text string, replayTexts []string) (string, int) {
	remaining := text
	consumed := 0
	for consumed < len(replayTexts) {
		seg := strings.TrimSpace(replayTexts[consumed])
		if seg == "" {
			consumed++
			continue
		}
		trimmed := strings.TrimLeft(remaining, " \t\r\n")
		if !strings.HasPrefix(trimmed, seg) {
			break
		}
		remaining = trimmed[len(seg):]
		consumed++
	}
	if consumed > 0 {
		remaining = strings.TrimSpace(remaining)
	}
	return remaining, consumed
}

func buildResponsesTools(tools []NeutralToolDefinition, diag *model.DiagnosticCollector) []any {
	result := make([]any, 0, len(tools))
	for _, tool := range tools {
		if tool.Kind != "" && tool.Kind != NeutralToolFunction {
			continue
		}
		parameters := normalizeToolDefinitionParameters(tool, model.ProtocolOpenAIResponses, diag)
		result = append(result, map[string]any{
			"type":        "function",
			"name":        tool.Name,
			"description": tool.Description,
			"parameters":  parameters,
			"strict":      false,
		})
	}
	return result
}
