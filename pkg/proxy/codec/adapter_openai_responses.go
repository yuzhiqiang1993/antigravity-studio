package codec

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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

type responsesRequest struct {
	Include         []string          `json:"include,omitempty"`
	Input           []jsonwire.Object `json:"input"`
	Instructions    string            `json:"instructions,omitempty"`
	MaxOutputTokens *int              `json:"max_output_tokens,omitempty"`
	Model           string            `json:"model"`
	Parallel        *bool             `json:"parallel_tool_calls,omitempty"`
	PromptCacheKey  string            `json:"prompt_cache_key,omitempty"`
	Reasoning       map[string]string `json:"reasoning,omitempty"`
	ServiceTier     string            `json:"service_tier,omitempty"`
	Store           bool              `json:"store"`
	Stream          bool              `json:"stream"`
	Temperature     *float64          `json:"temperature,omitempty"`
	Choice          json.RawMessage   `json:"tool_choice,omitempty"`
	Tools           []responseTool    `json:"tools,omitempty"`
	TopP            *float64          `json:"top_p,omitempty"`
}

type responseTool struct {
	functionSpec
	Strict bool   `json:"strict"`
	Type   string `json:"type"`
}

type responseInputPart struct {
	ImageURL string `json:"image_url,omitempty"`
	Text     string `json:"text,omitempty"`
	Type     string `json:"type"`
}

func responseMessage(role string, parts []responseInputPart) jsonwire.Object {
	raw, _ := json.Marshal(parts)
	return jsonwire.Object{"role": jsonwire.Scalar(role), "content": raw}
}

// BuildOpenAIResponsesRequestBody 构造 OpenAI Responses 上游请求体。
func BuildOpenAIResponsesRequestBody(req *NeutralRequest, exec *ResolvedExecution, diag *model.DiagnosticCollector) ([]byte, error) {
	input := make([]jsonwire.Object, 0, len(req.Messages)+len(req.HistoryUpdates)+1)
	if req.OfficialOpenAI && req.SystemPrompt != "" {
		systemRole := "system"
		if req.PreferDeveloperRole {
			systemRole = "developer"
		}
		input = append(input, jsonwire.Object{"role": jsonwire.Scalar(systemRole), "content": jsonwire.Scalar(req.SystemPrompt)})
	}
	updateRole := "user"
	if req.OfficialOpenAI || req.PreferDeveloperRole {
		updateRole = "developer"
	}
	appendUpdate := func(text string) {
		input = append(input, jsonwire.Object{"role": jsonwire.Scalar(updateRole), "content": jsonwire.Scalar(text)})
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

	options := req.sampling(exec)
	body := responsesRequest{Model: req.TargetModelID, Input: input, Stream: req.Stream, Temperature: options.temperature, MaxOutputTokens: options.maxTokens, TopP: options.topP}
	if req.OfficialOpenAI {
		body.Include = []string{"reasoning.encrypted_content"}
	} else {
		body.Instructions = req.SystemPrompt
	}
	if req.OfficialOpenAI || req.SendPromptCacheKey {
		body.PromptCacheKey = req.PromptCacheKey
	}
	if effort := reasoningEffortOf(exec); effort != "" {
		body.Reasoning = map[string]string{"effort": effort}
	}
	if err := applyResponsesTools(&body, req, diag); err != nil {
		return nil, err
	}
	tier, extra := req.openAIFields(exec, false)
	body.ServiceTier = tier
	raw, err := marshalProviderRequest(body, extra, responsesProtectedKeys)
	if err != nil {
		return nil, fmt.Errorf("序列化 Responses 请求失败: %w", err)
	}
	return raw, nil
}

func applyResponsesTools(body *responsesRequest, req *NeutralRequest, diag *model.DiagnosticCollector) error {
	selected, choice, err := resolveToolChoice(req)
	if err != nil {
		return err
	}
	declarations := selected
	if req.OfficialOpenAI {
		// 官方端点支持 allowed_tools，保留完整声明以复用缓存前缀。
		declarations = req.Tools
	}
	tools, err := buildResponsesTools(declarations, diag)
	if err != nil {
		return err
	}
	if len(tools) == 0 {
		return nil
	}
	body.Tools = tools
	if req.SingleToolCall || req.HasStrippedToolIDs {
		body.Parallel = new(false)
	}
	if choice == nil {
		return nil
	}
	switch choice.Mode {
	case NeutralToolChoiceNone:
		body.Choice = jsonwire.Scalar("none")
	case NeutralToolChoiceTool:
		body.Choice, _ = json.Marshal(map[string]string{"type": "function", "name": choice.ToolName})
	default:
		mode := "auto"
		if choice.Mode == NeutralToolChoiceRequired {
			mode = "required"
		}
		if req.OfficialOpenAI && len(selected) < len(tools) {
			refs := make([]map[string]string, 0, len(selected))
			for _, tool := range selected {
				refs = append(refs, map[string]string{"type": "function", "name": tool.Name})
			}
			body.Choice, _ = json.Marshal(struct {
				Mode  string              `json:"mode"`
				Tools []map[string]string `json:"tools"`
				Type  string              `json:"type"`
			}{Mode: mode, Tools: refs, Type: "allowed_tools"})
		} else if mode == "required" {
			body.Choice = jsonwire.Scalar(mode)
		}
	}
	return nil
}

// encodeResponsesMessage 把单条中立消息编码为 Responses input 条目。
func encodeResponsesMessage(message NeutralMessage) ([]jsonwire.Object, error) {
	if message.Role == NeutralRoleSystem {
		return nil, nil
	}
	if result := firstToolResult(message.Contents); result != nil {
		return []jsonwire.Object{{"type": jsonwire.Scalar("function_call_output"), "call_id": jsonwire.Scalar(result.ToolCallID), "output": jsonwire.Scalar(result.Text)}}, nil
	}
	if message.Role == NeutralRoleAssistant {
		return encodeResponsesAssistantMessage(message)
	}

	content := make([]responseInputPart, 0, len(message.Contents))
	for _, block := range message.Contents {
		switch block.Kind {
		case NeutralContentText:
			if block.Text == "" {
				continue
			}
			content = append(content, responseInputPart{Type: "input_text", Text: block.Text})
		case NeutralContentImage:
			if block.Data == "" {
				return nil, fmt.Errorf("Responses 图片缺少可转换的 base64 数据")
			}
			content = append(content, responseInputPart{Type: "input_image", ImageURL: "data:" + block.MimeType + ";base64," + block.Data})
		}
	}
	if len(content) == 0 {
		return nil, nil
	}
	return []jsonwire.Object{responseMessage("user", content)}, nil
}

type assistantReplayPlan struct {
	reasoning []string
	messages  []string
	lastTool  int
}

// 先核对缓存与入站文本的边界，再决定本轮是否可以沿用原始消息。
func planAssistantReplay(message NeutralMessage) assistantReplayPlan {
	plan := assistantReplayPlan{lastTool: -1}
	var inboundTexts []string

	for idx, block := range message.Contents {
		switch block.Kind {
		case NeutralContentText:
			if block.Text != "" {
				inboundTexts = append(inboundTexts, block.Text)
			}
		case NeutralContentThinking:
			if strings.TrimSpace(block.Text) == "" {
				continue
			}
			plan.reasoning = append(plan.reasoning, block.Text)
		case NeutralContentToolCall:
			plan.lastTool = idx
			if replay := block.responsesReplay; replay != nil && matchesResponsesReplay(replay, block, CanonicalJSONString(block.Arguments)) {
				for _, item := range replay.PrefixItems {
					if text, ok := replayAssistantMessageText(item); ok {
						plan.messages = append(plan.messages, text)
					}
				}
			}
		}
	}

	if len(plan.messages) > 0 && len(inboundTexts) > 0 {
		text := strings.TrimSpace(strings.Join(inboundTexts, "\n"))
		if _, consumed := stripReplayPrefixesFromText(text, plan.messages); consumed != len(plan.messages) {
			plan.messages = nil
		}
	}
	return plan
}

// encodeResponsesAssistantMessage 按原始顺序编码助手的思考、commentary、正文与工具调用，
// 宿主合并多段 commentary 文本时自动按缓存边界拆回各工具前且不重复发送文本。
func encodeResponsesAssistantMessage(message NeutralMessage) ([]jsonwire.Object, error) {
	plan := planAssistantReplay(message)
	items := make([]jsonwire.Object, 0, len(plan.reasoning)+len(message.Contents)+2)
	for _, text := range plan.reasoning {
		summary, _ := json.Marshal([]responsePart{{Type: "summary_text", Text: text}})
		items = append(items, jsonwire.Object{"type": jsonwire.Scalar("reasoning"), "summary": summary, "content": json.RawMessage("[]")})
	}

	var pendingContent, trailingContent []responseInputPart
	flushContent := func(parts *[]responseInputPart) {
		if len(*parts) > 0 {
			items = append(items, responseMessage("assistant", *parts))
			*parts = nil
		}
	}
	remainingReplay := plan.messages
	for idx, block := range message.Contents {
		switch block.Kind {
		case NeutralContentText:
			if block.Text == "" {
				continue
			}
			text := block.Text
			if len(remainingReplay) > 0 {
				var consumed int
				text, consumed = stripReplayPrefixesFromText(text, remainingReplay)
				remainingReplay = remainingReplay[consumed:]
				if text == "" {
					continue
				}
				// 合并文本被全部 commentary 剥离后若仍有尾随正文，放到最后一个工具之后。
				if len(remainingReplay) == 0 && idx < plan.lastTool {
					trailingContent = append(trailingContent, responseInputPart{Type: "output_text", Text: text})
					continue
				}
			}
			pendingContent = append(pendingContent, responseInputPart{Type: "output_text", Text: text})
		case NeutralContentToolCall:
			args := CanonicalJSONString(block.Arguments)
			if replay := block.responsesReplay; replay != nil && matchesResponsesReplay(replay, block, args) {
				for _, item := range replay.PrefixItems {
					if len(plan.messages) == 0 && item.Text("type") == "message" {
						continue
					}
					items = append(items, item)
				}
			}
			flushContent(&pendingContent)
			items = append(items, jsonwire.Object{
				"type":      jsonwire.Scalar("function_call"),
				"call_id":   jsonwire.Scalar(block.ToolCallID),
				"name":      jsonwire.Scalar(block.ToolName),
				"arguments": jsonwire.Scalar(args),
			})
		}
	}
	flushContent(&pendingContent)
	flushContent(&trailingContent)
	return items, nil
}

func matchesResponsesReplay(replay *ResponsesReasoningBundle, block NeutralContent, args string) bool {
	return replay.CallID == block.ToolCallID && replay.ToolName == block.ToolName && replay.CanonicalArgs == args
}

func replayAssistantMessageText(item jsonwire.Object) (string, bool) {
	if item.Text("type") != "message" {
		return "", false
	}
	var b strings.Builder
	for _, raw := range item.Array("content") {
		if part, ok := jsonwire.AsObject(raw); ok {
			if text := part.Text("text"); text != "" {
				b.WriteString(text)
			}
		}
	}
	text := strings.TrimSpace(b.String())
	return text, text != ""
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

func buildResponsesTools(tools []NeutralToolDefinition, diag *model.DiagnosticCollector) ([]responseTool, error) {
	result := make([]responseTool, 0, len(tools))
	for _, tool := range tools {
		if tool.Kind != "" && tool.Kind != NeutralToolFunction {
			continue
		}
		parameters, err := normalizeToolDefinitionParameters(tool, model.ProtocolOpenAIResponses, diag)
		if err != nil {
			return nil, err
		}
		result = append(result, responseTool{functionSpec: functionSpec{Name: tool.Name, Description: tool.Description, Parameters: parameters}, Type: "function"})
	}
	return result, nil
}
