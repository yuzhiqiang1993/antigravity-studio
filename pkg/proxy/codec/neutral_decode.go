package codec

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
)

// 上游响应解码：OpenAI Chat Completions → 中立分片。

// DecodeOpenAIChatChunk 解析单个 SSE data 负载。
func DecodeOpenAIChatChunk(data []byte) ([]NeutralChunk, error) {
	return decodeOpenAIChat(data, true)
}

// DecodeOpenAIChatResponse 解析非流式响应体。
func DecodeOpenAIChatResponse(data []byte) ([]NeutralChunk, error) {
	return decodeOpenAIChat(data, false)
}

func decodeOpenAIChat(data []byte, stream bool) ([]NeutralChunk, error) {
	label, field := "响应", "message"
	if stream {
		label, field = "分片", "delta"
	}
	root := make(jsonwire.Object)
	ok, err := readJSONObject(root, data)
	if err != nil {
		return nil, fmt.Errorf("上游%s不是合法 JSON: %w", label, err)
	}
	if !ok {
		return nil, fmt.Errorf("上游%s为空对象", label)
	}
	if errObj, ok := root.LookupObject("error"); ok {
		return []NeutralChunk{neutralErrorChunk(errObj, "code", "status", "status_code", "statusCode")}, nil
	}
	usage := parseOpenAIUsage(root)
	choices := root.Array("choices")
	size := 2
	if !stream {
		size = 4
	}
	chunks := make([]NeutralChunk, 0, size)
	if id, model := root.Text("id"), root.Text("model"); id != "" || model != "" {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkMetadata, ModelID: model, ResponseID: id})
	}
	choice, message := make(jsonwire.Object), make(jsonwire.Object)
	for pos, item := range choices {
		if !choice.ReadView(item) {
			continue
		}
		index := intValueOr(choice, pos, "index")
		reason := choice.Text("finish_reason")
		if message.ReadView(choice[field]) {
			chunks = appendOpenAIMessage(chunks, message, index, stream, reason)
		}
		if reason != "" {
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkCompleted, Index: index, FinishReason: &reason, Usage: usage})
		} else if stream && usage != nil {
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkCompleted, Index: index, Usage: usage})
		}
	}
	usageOnly := stream && len(choices) == 0 && usage != nil
	requireEnd := !stream && (len(chunks) == 0 || usage != nil && !hasCompleted(chunks))
	if usageOnly || requireEnd {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkCompleted, Usage: usage})
	}
	return chunks, nil
}

func appendOpenAIMessage(chunks []NeutralChunk, message jsonwire.Object, index int, stream bool, reason string) []NeutralChunk {
	// 增量帧先交付正文，完整响应把思考块放在正文之前。
	addText := func() {
		chunks = appendTextDelta(chunks, message["content"], index)
		chunks = appendTextDelta(chunks, message["refusal"], index)
	}
	if stream {
		addText()
	}
	for _, key := range []string{"reasoning_content", "reasoning"} {
		if text := message.Text(key); text != "" {
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoning, Text: text, Index: index})
			break
		}
	}
	if !stream {
		addText()
		// Chat 没有单项完成标记，受限结束时无法确认工具及参数完整。
		if IsRestrictedFinishReason(&reason) {
			return chunks
		}
	}
	tool, fn := make(jsonwire.Object), make(jsonwire.Object)
	for pos, item := range message.Array("tool_calls", "toolCalls") {
		if !tool.ReadView(item) {
			continue
		}
		if stream {
			pos = intValueOr(tool, pos, "index")
		}
		chunk := NeutralChunk{Kind: NeutralChunkToolCall, Index: index, ToolIndex: pos, ToolID: tool.Text("id"), IsComplete: !stream}
		if fn.ReadView(tool["function"]) {
			chunk.ToolName = fn.Text("name")
			chunk.ArgsText = fn.Text("arguments")
		}
		chunks = append(chunks, chunk)
	}
	return chunks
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
func appendTextDelta(chunks []NeutralChunk, content json.RawMessage, choiceIndex int) []NeutralChunk {
	add := func(text string) {
		if text != "" {
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkText, Text: text, Index: choiceIndex})
		}
	}
	if value, ok := jsonwire.String(content); ok {
		add(value)
	} else {
		for _, item := range jsonwire.Array(content) {
			add(jsonwire.ViewObject(item).Text("text"))
		}
	}
	return chunks
}

// parseOpenAIUsage 解析 usage（含 cached / reasoning 明细）。
func parseOpenAIUsage(root jsonwire.Object) *NeutralUsage {
	usage, ok := root.LookupObject("usage")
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
	if details, ok := usage.LookupObject("prompt_tokens_details", "input_tokens_details"); ok {
		if v, ok := int64Value(details, "cached_tokens", "cache_read_tokens"); ok {
			result.CacheReadTokens = &v
		}
	}
	if result.CacheReadTokens == nil {
		if v, ok := int64Value(usage, "prompt_cache_hit_tokens"); ok {
			result.CacheReadTokens = &v
		}
	}
	if details, ok := usage.LookupObject("completion_tokens_details", "output_tokens_details"); ok {
		if v, ok := int64Value(details, "reasoning_tokens"); ok {
			result.ReasoningTokens = &v
		}
	}
	return result
}

func intValue(m jsonwire.Object, key string) (int, bool) {
	val, ok := m.Float(key)
	return int(val), ok
}

func unmarshalJSONObject(data []byte, invalidJSON string) (jsonwire.Object, error) {
	root := make(jsonwire.Object)
	ok, err := readJSONObject(root, data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", invalidJSON, err)
	}
	if !ok {
		return nil, nil
	}
	return root, nil
}

func readJSONObject(root jsonwire.Object, data []byte) (bool, error) {
	if json.Valid(data) && root.ReadView(data) {
		return true, jsonwire.CheckFloatRange(data)
	}
	// 仅错误路径交给标准解码器返回语法位置和类型错误，保留 null 语义。
	var value jsonwire.Object
	return false, json.Unmarshal(data, &value)
}

// neutralErrorChunk 把上游 error 对象收成中立错误分片。
// 未提供状态字段名时固定为 502；提供时读取第一个可解析的整数。
func neutralErrorChunk(errObj jsonwire.Object, statusKeys ...string) NeutralChunk {
	status := 502
	if len(statusKeys) > 0 {
		status = intValueOr(errObj, 502, statusKeys...)
	}
	return NeutralChunk{
		Kind:       NeutralChunkError,
		ErrMessage: errObj.Text("message"),
		ErrStatus:  status,
	}
}

func intValueOr(m jsonwire.Object, fallback int, keys ...string) int {
	for _, key := range keys {
		if v, ok := intValue(m, key); ok {
			return v
		}
	}
	return fallback
}

func int64Value(m jsonwire.Object, keys ...string) (int64, bool) {
	val, ok := m.Float(keys...)
	return int64(val), ok
}

// ParseOpenAIUsage 解析 OpenAI 兼容响应的 usage 明细。
func ParseOpenAIUsage(root jsonwire.Object) *NeutralUsage {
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
