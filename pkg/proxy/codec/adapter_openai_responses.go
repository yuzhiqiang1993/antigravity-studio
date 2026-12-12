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

	applyResponsesTools(body, req, diag)

	mergeExtraBodyWithProtection(body, req.ExtraBody, responsesProtectedKeys)

	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("序列化 Responses 请求失败: %w", err)
	}
	return raw, nil
}

func applyResponsesTools(body map[string]any, req *NeutralRequest, diag *model.DiagnosticCollector) {
	allTools := buildResponsesTools(req.Tools, diag)
	if len(allTools) == 0 {
		return
	}
	choice := req.ToolChoice
	if req.SingleToolCall || req.HasStrippedToolIDs {
		body["parallel_tool_calls"] = false
	}
	if choice == nil {
		body["tools"] = allTools
		return
	}
	if choice.Mode == NeutralToolChoiceNone {
		body["tools"] = allTools
		body["tool_choice"] = "none"
		return
	}
	if choice.Mode == NeutralToolChoiceTool && choice.ToolName != "" {
		body["tools"] = allTools
		body["tool_choice"] = map[string]any{"type": "function", "name": choice.ToolName}
		return
	}
	mode := "auto"
	if choice.Mode == NeutralToolChoiceRequired {
		mode = "required"
	}
	if len(choice.AllowedNames) > 0 {
		allowedNames, fnCount := intersectAllowedFunctionTools(req.Tools, choice.AllowedNames)
		if len(allowedNames) > 0 && len(allowedNames) < fnCount {
			if req.OfficialOpenAI {
				allowedRefs := make([]any, 0, len(allowedNames))
				for _, name := range allowedNames {
					allowedRefs = append(allowedRefs, map[string]any{"type": "function", "name": name})
				}
				body["tools"] = allTools
				body["tool_choice"] = map[string]any{
					"type":  "allowed_tools",
					"mode":  mode,
					"tools": allowedRefs,
				}
				return
			}
			filtered := buildResponsesTools(filterToolsByAllowedNames(req.Tools, choice), diag)
			if len(filtered) > 0 {
				body["tools"] = filtered
				if mode == "required" {
					body["tool_choice"] = "required"
				}
				return
			}
		}
	}
	body["tools"] = allTools
	if mode == "required" {
		body["tool_choice"] = "required"
	}
}

func intersectAllowedFunctionTools(tools []NeutralToolDefinition, allowedNames []string) ([]string, int) {
	declared := make(map[string]struct{}, len(tools))
	for _, t := range tools {
		if t.Kind == "" || t.Kind == NeutralToolFunction {
			declared[t.Name] = struct{}{}
		}
	}
	seen := make(map[string]struct{}, len(allowedNames))
	matched := make([]string, 0, len(allowedNames))
	for _, name := range allowedNames {
		if _, ok := declared[name]; !ok {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		matched = append(matched, name)
	}
	return matched, len(declared)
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

	role := "user"
	if message.Role == NeutralRoleAssistant {
		role = "assistant"
	}

	reasonings := make([]any, 0, 1)
	prefixItems := make([]any, 0, 1)
	toolCalls := make([]any, 0, 1)
	content := make([]any, 0, 2)
	for _, block := range message.Contents {
		switch block.Kind {
		case NeutralContentText:
			if block.Text == "" {
				continue
			}
			partType := "input_text"
			if role == "assistant" {
				partType = "output_text"
			}
			content = append(content, map[string]any{"type": partType, "text": block.Text})
		case NeutralContentImage:
			if block.Data == "" {
				return nil, fmt.Errorf("Responses 图片缺少可转换的 base64 数据")
			}
			content = append(content, map[string]any{
				"type":      "input_image",
				"image_url": fmt.Sprintf("data:%s;base64,%s", block.MimeType, block.Data),
			})
		case NeutralContentThinking:
			// 可见思考作为 reasoning summary 回放，
			// 签名只对来源协议有效，不能带到 Responses。
			if strings.TrimSpace(block.Text) == "" {
				continue
			}
			reasonings = append(reasonings, map[string]any{
				"type": "reasoning",
				"summary": []any{
					map[string]any{"type": "summary_text", "text": block.Text},
				},
				"content": []any{},
			})
		case NeutralContentToolCall:
			args := CanonicalJSONString(block.Arguments)
			if replay := block.responsesReplay; message.Role == NeutralRoleAssistant && replay != nil &&
				replay.CallID == block.ToolCallID && replay.ToolName == block.ToolName && replay.CanonicalArgs == args {
				// 首个调用的推理在助手正文之前，后续调用各自保留紧邻的前缀。
				for _, item := range replay.PrefixItems {
					if len(toolCalls) == 0 {
						prefixItems = append(prefixItems, item)
					} else {
						toolCalls = append(toolCalls, item)
					}
				}
			}
			toolCalls = append(toolCalls, map[string]any{
				"type":      "function_call",
				"call_id":   block.ToolCallID,
				"name":      block.ToolName,
				"arguments": args,
			})
		}
	}

	items := make([]any, 0, len(reasonings)+len(prefixItems)+1+len(toolCalls))
	items = append(items, reasonings...)
	items = append(items, prefixItems...)
	if len(content) > 0 {
		items = append(items, map[string]any{"role": role, "content": content})
	}
	items = append(items, toolCalls...)
	return items, nil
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
