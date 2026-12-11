package codec

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// OpenAI Chat Completions 请求体构造。
//
// 把中立请求重新编码为上游可执行的 OpenAI Chat 报文（含工具、图片、推理档位）。

// openAIChatProtectedKeys 不允许被客户端 extra_body 覆盖的字段。
//
// 协议骨架字段（model / messages / stream / tools）一旦被覆盖会破坏整条链路。
var openAIChatProtectedKeys = map[string]struct{}{
	"model":                 {},
	"messages":              {},
	"stream":                {},
	"tools":                 {},
	"tool_choice":           {},
	"max_completion_tokens": {},
	"prompt_cache_key":      {},
}

// BuildOpenAIChatRequestBody 构造 OpenAI Chat 上游请求体。
func BuildOpenAIChatRequestBody(req *NeutralRequest, exec *ResolvedExecution, diag *model.DiagnosticCollector) ([]byte, error) {
	body := map[string]any{
		"model":  req.TargetModelID,
		"stream": req.Stream,
	}
	if req.Stream {
		// 只有显式开启 include_usage，上游才会在流末尾回传真实 usage
		body["stream_options"] = map[string]any{"include_usage": true}
	}

	messages := make([]any, 0, len(req.Messages)+len(req.HistoryUpdates)+1)
	if req.SystemPrompt != "" {
		messages = append(messages, map[string]any{"role": "system", "content": req.SystemPrompt})
	}
	appendChatUpdate := func(text string) {
		messages = append(messages, map[string]any{"role": "user", "content": text})
	}
	nextUpdate := 0
	for msgIdx, message := range req.Messages {
		if message.Role != NeutralRoleTool {
			nextUpdate = applyHistoryUpdatesAt(nextUpdate, req.HistoryUpdates, msgIdx, appendChatUpdate)
		}
		encoded, err := encodeOpenAIChatMessage(message)
		if err != nil {
			return nil, err
		}
		if encoded != nil {
			messages = append(messages, encoded)
		}
	}
	applyHistoryUpdatesAt(nextUpdate, req.HistoryUpdates, len(req.Messages), appendChatUpdate)
	body["messages"] = messages

	maxTokensField := "max_tokens"
	if req.OfficialOpenAI {
		maxTokensField = "max_completion_tokens"
		if req.PromptCacheKey != "" {
			body["prompt_cache_key"] = req.PromptCacheKey
		}
	}

	// 参数以执行解析结果为准（已包含推理档位映射与客户端覆盖）
	if exec != nil {
		if exec.Temperature != nil {
			body["temperature"] = *exec.Temperature
		}
		if exec.MaxTokens != nil {
			body[maxTokensField] = *exec.MaxTokens
		}
		if exec.TopP != nil {
			body["top_p"] = *exec.TopP
		}
		if effort := reasoningEffortOf(exec); effort != "" {
			body["reasoning_effort"] = effort
		}
	} else {
		if req.Temperature != nil {
			body["temperature"] = *req.Temperature
		}
		if req.MaxTokens != nil {
			body[maxTokensField] = *req.MaxTokens
		}
		if req.TopP != nil {
			body["top_p"] = *req.TopP
		}
	}

	filteredTools := filterToolsByAllowedNames(req.Tools, req.ToolChoice)
	if tools := buildOpenAIChatTools(filteredTools, diag); len(tools) > 0 {
		body["tools"] = tools
		if choice := openAIChatToolChoice(req.ToolChoice); choice != nil {
			body["tool_choice"] = choice
		}
	} else if req.ToolChoice != nil && req.ToolChoice.Mode == NeutralToolChoiceNone && len(req.Tools) > 0 {
		body["tool_choice"] = "none"
	}

	// 托管搜索工具映射为 web_search_options
	for _, tool := range req.Tools {
		if tool.Kind == NeutralToolHostedWebSearch {
			body["web_search_options"] = map[string]any{}
			break
		}
	}

	mergeExtraBodyWithProtection(body, req.ExtraBody, openAIChatProtectedKeys)

	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("序列化 OpenAI Chat 请求失败: %w", err)
	}
	return raw, nil
}

// encodeOpenAIChatMessage 把单条中立消息编码为 OpenAI Chat 消息。
//
// 返回 nil 表示该消息没有可下发的内容。
func encodeOpenAIChatMessage(message NeutralMessage) (map[string]any, error) {
	var texts []string
	var images []NeutralContent
	var toolCalls []any
	var toolResult *NeutralContent
	var reasoning []string

	for i := range message.Contents {
		content := message.Contents[i]
		switch content.Kind {
		case NeutralContentText:
			if content.Text != "" {
				texts = append(texts, content.Text)
			}
		case NeutralContentImage:
			images = append(images, content)
		case NeutralContentToolCall:
			toolCalls = append(toolCalls, map[string]any{
				"id":   content.ToolCallID,
				"type": "function",
				"function": map[string]any{
					"name":      content.ToolName,
					"arguments": content.Arguments,
				},
			})
		case NeutralContentToolResult:
			result := content
			toolResult = &result
		case NeutralContentThinking:
			// 签名只对来源协议有效；Chat 只保留可见思考正文。
			if content.Text != "" {
				reasoning = append(reasoning, content.Text)
			}
		}
	}

	if toolResult != nil {
		id := toolResult.ToolCallID
		if id == "" {
			id = message.ToolCallID
		}
		return map[string]any{
			"role":         "tool",
			"tool_call_id": id,
			"content":      toolResult.Text,
		}, nil
	}

	role := string(message.Role)
	if role == "" {
		role = "user"
	}

	if len(toolCalls) > 0 {
		payload := map[string]any{"role": "assistant", "tool_calls": toolCalls}
		if len(reasoning) > 0 {
			payload["reasoning_content"] = strings.Join(reasoning, "\n")
		}
		if len(texts) > 0 {
			payload["content"] = strings.Join(texts, "\n")
		} else {
			payload["content"] = nil
		}
		return payload, nil
	}

	if len(images) > 0 {
		parts := make([]any, 0, len(texts)+len(images))
		for _, text := range texts {
			parts = append(parts, map[string]any{"type": "text", "text": text})
		}
		for _, image := range images {
			if image.Data == "" {
				return nil, fmt.Errorf("Chat 图片缺少可转换的 base64 数据")
			}
			parts = append(parts, map[string]any{
				"type": "image_url",
				"image_url": map[string]any{
					"url": fmt.Sprintf("data:%s;base64,%s", image.MimeType, image.Data),
				},
			})
		}
		payload := map[string]any{"role": role, "content": parts}
		if len(reasoning) > 0 {
			payload["reasoning_content"] = strings.Join(reasoning, "\n")
		}
		return payload, nil
	}

	if len(texts) == 0 && len(reasoning) == 0 {
		return nil, nil
	}
	payload := map[string]any{"role": role, "content": strings.Join(texts, "\n")}
	if len(reasoning) > 0 {
		payload["reasoning_content"] = strings.Join(reasoning, "\n")
	}
	return payload, nil
}

func buildOpenAIChatTools(tools []NeutralToolDefinition, diag *model.DiagnosticCollector) []any {
	result := make([]any, 0, len(tools))
	for _, tool := range tools {
		if tool.Kind == NeutralToolCustom {
			// OpenAI Chat 不支持自定义格式工具：记 ERROR 诊断（SAFE 策略下即阻断）
			diag.RecordError(
				model.DiagnosticUnsupportedToolType,
				fmt.Sprintf("OpenAI Chat 协议不支持自定义格式工具 (工具: %s)", tool.Name),
				model.ProtocolOpenAIChatCompletions,
			)
			continue
		}
		if tool.Kind != "" && tool.Kind != NeutralToolFunction {
			continue
		}
		params := normalizeToolDefinitionParameters(tool, model.ProtocolOpenAIChatCompletions, diag)
		result = append(result, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        tool.Name,
				"description": tool.Description,
				"parameters":  params,
			},
		})
	}
	return result
}

func openAIChatToolChoice(choice *NeutralToolChoice) any {
	if choice == nil {
		return nil
	}
	switch choice.Mode {
	case NeutralToolChoiceNone:
		return "none"
	case NeutralToolChoiceRequired:
		return "required"
	case NeutralToolChoiceTool:
		if choice.ToolName != "" {
			return map[string]any{
				"type":     "function",
				"function": map[string]any{"name": choice.ToolName},
			}
		}
	}
	return nil
}

func filterToolsByAllowedNames(tools []NeutralToolDefinition, choice *NeutralToolChoice) []NeutralToolDefinition {
	if choice == nil || len(choice.AllowedNames) == 0 {
		return tools
	}
	allowed := make(map[string]struct{}, len(choice.AllowedNames))
	for _, name := range choice.AllowedNames {
		allowed[name] = struct{}{}
	}
	filtered := make([]NeutralToolDefinition, 0, len(tools))
	for _, tool := range tools {
		if tool.Kind != "" && tool.Kind != NeutralToolFunction {
			filtered = append(filtered, tool)
			continue
		}
		if _, ok := allowed[tool.Name]; ok {
			filtered = append(filtered, tool)
		}
	}
	return filtered
}

func applyHistoryUpdatesAt(next int, updates []NeutralHistoryUpdate, boundary int, emit func(string)) int {
	for next < len(updates) && updates[next].AfterIndex <= boundary {
		// 连续工具结果期间跳过的边界在本次一起补发。
		if updates[next].Text != "" {
			emit(updates[next].Text)
		}
		next++
	}
	return next
}

// reasoningEffortOf 从执行解析结果提取 reasoning_effort。
func reasoningEffortOf(exec *ResolvedExecution) string {
	if exec == nil || exec.ReasoningMapping == nil {
		return ""
	}
	switch exec.ReasoningMapping.Kind {
	case "disabled":
		return "none"
	case "effort":
		if value, ok := exec.ReasoningMapping.Value.(string); ok {
			return value
		}
	}
	return ""
}
