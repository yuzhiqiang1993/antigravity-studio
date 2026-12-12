package codec

import (
	"encoding/json"
	"fmt"
	"strings"
)

// 上游响应解码：OpenAI Chat Completions → 中立分片。

// DecodeOpenAIChatChunk 解析单个 SSE data 负载。
func DecodeOpenAIChatChunk(data []byte) ([]NeutralChunk, error) {
	root, err := unmarshalJSONObject(data, "上游分片不是合法 JSON")
	if err != nil {
		return nil, err
	}
	if root == nil {
		return nil, fmt.Errorf("上游分片为空对象")
	}

	if errObj, ok := mapValue(root, "error"); ok {
		return []NeutralChunk{neutralErrorChunk(errObj, "code", "status", "status_code", "statusCode")}, nil
	}

	usage := parseOpenAIUsage(root)
	chunks := make([]NeutralChunk, 0, 4)

	if model, ok := root["model"].(string); ok && model != "" {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkMetadata, ModelID: model, ResponseID: stringValue(root, "id")})
	} else if respID := stringValue(root, "id"); respID != "" {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkMetadata, ResponseID: respID})
	}

	choices, _ := root["choices"].([]any)
	if len(choices) == 0 {
		if usage != nil {
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkCompleted, Usage: usage})
		}
		return chunks, nil
	}

	for pos, choiceItem := range choices {
		choice, ok := choiceItem.(map[string]any)
		if !ok {
			continue
		}
		choiceIndex := pos
		if idx, ok := intValue(choice, "index"); ok {
			choiceIndex = idx
		}
		delta, _ := mapValue(choice, "delta")

		if delta != nil {
			chunks = appendTextDelta(chunks, delta["content"], choiceIndex)
			chunks = appendTextDelta(chunks, delta["refusal"], choiceIndex)
			for _, key := range []string{"reasoning_content", "reasoning"} {
				if text, ok := delta[key].(string); ok && text != "" {
					chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoning, Text: text, Index: choiceIndex})
					break
				}
			}
			for toolPos, toolItem := range arrayValue(delta, "tool_calls", "toolCalls") {
				tool, ok := toolItem.(map[string]any)
				if !ok {
					continue
				}
				toolIndex := toolPos
				if idx, ok := intValue(tool, "index"); ok {
					toolIndex = idx
				}
				chunk := NeutralChunk{
					Kind:      NeutralChunkToolCall,
					Index:     choiceIndex,
					ToolIndex: toolIndex,
				}
				applyOpenAIToolFields(&chunk, tool)
				chunks = append(chunks, chunk)
			}
		}

		if next, finished := appendOpenAIFinishReason(chunks, choice, choiceIndex, usage); finished {
			chunks = next
		} else if usage != nil {
			chunks = append(chunks, NeutralChunk{
				Kind:  NeutralChunkCompleted,
				Index: choiceIndex,
				Usage: usage,
			})
		}
	}

	return chunks, nil
}

func appendOpenAIFinishReason(chunks []NeutralChunk, choice map[string]any, choiceIndex int, usage *NeutralUsage) ([]NeutralChunk, bool) {
	reason, ok := choice["finish_reason"].(string)
	if !ok || reason == "" {
		return chunks, false
	}
	finish := reason
	return append(chunks, NeutralChunk{
		Kind:         NeutralChunkCompleted,
		Index:        choiceIndex,
		FinishReason: &finish,
		Usage:        usage,
	}), true
}

func applyOpenAIToolFields(chunk *NeutralChunk, tool map[string]any) {
	if fn, _ := mapValue(tool, "function"); fn != nil {
		chunk.ToolName = stringValue(fn, "name")
		chunk.ArgsText = stringValue(fn, "arguments")
	}
	chunk.ToolID = stringValue(tool, "id")
}

// DecodeOpenAIChatResponse 解析非流式响应体。
func DecodeOpenAIChatResponse(data []byte) ([]NeutralChunk, error) {
	root, err := unmarshalJSONObject(data, "上游响应不是合法 JSON")
	if err != nil {
		return nil, err
	}
	if root == nil {
		return nil, fmt.Errorf("上游响应为空对象")
	}
	if errObj, ok := mapValue(root, "error"); ok {
		return []NeutralChunk{neutralErrorChunk(errObj, "code", "status", "status_code", "statusCode")}, nil
	}

	chunks := make([]NeutralChunk, 0, 6)
	if model, ok := root["model"].(string); ok && model != "" {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkMetadata, ModelID: model, ResponseID: stringValue(root, "id")})
	} else if respID := stringValue(root, "id"); respID != "" {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkMetadata, ResponseID: respID})
	}

	usage := parseOpenAIUsage(root)
	choices, _ := root["choices"].([]any)
	for pos, choiceItem := range choices {
		choice, ok := choiceItem.(map[string]any)
		if !ok {
			continue
		}
		choiceIndex := pos
		if idx, ok := intValue(choice, "index"); ok {
			choiceIndex = idx
		}
		message, _ := mapValue(choice, "message")
		if message != nil {
			for _, key := range []string{"reasoning_content", "reasoning"} {
				if text, ok := message[key].(string); ok && text != "" {
					chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoning, Text: text, Index: choiceIndex})
					break
				}
			}
			chunks = appendTextDelta(chunks, message["content"], choiceIndex)
			chunks = appendTextDelta(chunks, message["refusal"], choiceIndex)
			// Chat 没有单项完成标记，受限结束时无法确认工具及参数完整。
			if reason := stringValue(choice, "finish_reason"); IsRestrictedFinishReason(&reason) {
				chunks, _ = appendOpenAIFinishReason(chunks, choice, choiceIndex, usage)
				continue
			}
			for toolPos, toolItem := range arrayValue(message, "tool_calls", "toolCalls") {
				tool, ok := toolItem.(map[string]any)
				if !ok {
					continue
				}
				chunk := NeutralChunk{
					Kind:       NeutralChunkToolCall,
					Index:      choiceIndex,
					ToolIndex:  toolPos,
					IsComplete: true,
				}
				applyOpenAIToolFields(&chunk, tool)
				chunks = append(chunks, chunk)
			}
		}
		chunks, _ = appendOpenAIFinishReason(chunks, choice, choiceIndex, usage)
	}

	if len(chunks) == 0 || (usage != nil && !hasCompleted(chunks)) {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkCompleted, Usage: usage})
	}
	return chunks, nil
}

func hasCompleted(chunks []NeutralChunk) bool {
	for _, chunk := range chunks {
		if chunk.Kind == NeutralChunkCompleted {
			return true
		}
	}
	return false
}

// appendTextDelta 解析 content 字段（字符串或分块数组）。
func appendTextDelta(chunks []NeutralChunk, content any, choiceIndex int) []NeutralChunk {
	switch value := content.(type) {
	case string:
		if value != "" {
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkText, Text: value, Index: choiceIndex})
		}
	case []any:
		for _, item := range value {
			part, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if text, ok := part["text"].(string); ok && text != "" {
				chunks = append(chunks, NeutralChunk{Kind: NeutralChunkText, Text: text, Index: choiceIndex})
			}
		}
	}
	return chunks
}

// parseOpenAIUsage 解析 usage（含 cached / reasoning 明细）。
func parseOpenAIUsage(root map[string]any) *NeutralUsage {
	usage, ok := mapValue(root, "usage")
	if !ok {
		return nil
	}
	result := &NeutralUsage{}
	if v, ok := int64Value(usage, "prompt_tokens", "input_tokens"); ok {
		result.InputTokens = &v
	}
	if v, ok := int64Value(usage, "completion_tokens", "output_tokens"); ok {
		result.OutputTokens = &v
	}
	if v, ok := int64Value(usage, "total_tokens"); ok {
		result.TotalTokens = &v
	}
	if details, ok := mapValue(usage, "prompt_tokens_details", "input_tokens_details"); ok {
		if v, ok := int64Value(details, "cached_tokens", "cache_read_tokens"); ok {
			result.CacheReadTokens = &v
		}
	}
	if result.CacheReadTokens == nil {
		if v, ok := int64Value(usage, "prompt_cache_hit_tokens"); ok {
			result.CacheReadTokens = &v
		}
	}
	if details, ok := mapValue(usage, "completion_tokens_details", "output_tokens_details"); ok {
		if v, ok := int64Value(details, "reasoning_tokens"); ok {
			result.ReasoningTokens = &v
		}
	}
	return result
}

func intValue(m map[string]any, key string) (int, bool) {
	if m == nil {
		return 0, false
	}
	switch v := m[key].(type) {
	case float64:
		return int(v), true
	case int:
		return v, true
	}
	return 0, false
}

func unmarshalJSONObject(data []byte, invalidJSON string) (map[string]any, error) {
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("%s: %w", invalidJSON, err)
	}
	return root, nil
}

// neutralErrorChunk 把上游 error 对象收成中立错误分片。
// 未提供状态字段名时固定为 502；提供时读取第一个可解析的整数。
func neutralErrorChunk(errObj map[string]any, statusKeys ...string) NeutralChunk {
	status := 502
	if len(statusKeys) > 0 {
		status = intValueOr(errObj, 502, statusKeys...)
	}
	return NeutralChunk{
		Kind:       NeutralChunkError,
		ErrMessage: stringValue(errObj, "message"),
		ErrStatus:  status,
	}
}

func intValueOr(m map[string]any, fallback int, keys ...string) int {
	for _, key := range keys {
		if v, ok := intValue(m, key); ok {
			return v
		}
	}
	return fallback
}

func int64Value(m map[string]any, keys ...string) (int64, bool) {
	for _, key := range keys {
		switch v := m[key].(type) {
		case float64:
			return int64(v), true
		case int64:
			return v, true
		case int:
			return int64(v), true
		}
	}
	return 0, false
}

// ParseOpenAIUsage 解析 OpenAI 兼容响应的 usage 明细。
func ParseOpenAIUsage(root map[string]any) *NeutralUsage {
	return parseOpenAIUsage(root)
}

// ParseToolArgumentsObject 校验并解析工具调用参数为 JSON 对象；空串归一为空对象，拒绝损坏 JSON 或非对象值。
func ParseToolArgumentsObject(raw string) (map[string]any, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return map[string]any{}, nil
	}
	if !strings.HasPrefix(trimmed, "{") || !json.Valid([]byte(trimmed)) {
		return nil, fmt.Errorf("工具调用参数不是合法 JSON 对象")
	}
	var args map[string]any
	if err := json.Unmarshal([]byte(trimmed), &args); err != nil || args == nil {
		return nil, fmt.Errorf("工具调用参数不是合法 JSON 对象")
	}
	return args, nil
}
