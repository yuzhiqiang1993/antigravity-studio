package proxy

import (
	"encoding/json"
	"fmt"
	"time"
)

// OpenAI Chat Completions 下游 SSE 编码器。
//
// 1:1 对齐 CMP `proxy/encoder/OpenAiChatStreamEncoder.kt`：
// 供直接使用 OpenAI 协议调用本地代理的客户端（/v1/chat/completions）使用。

// OpenAIStreamEncoder 把中立分片编码为 OpenAI chat.completion.chunk 帧。
type OpenAIStreamEncoder struct {
	id      string
	model   string
	created int64

	sentRole      bool
	finished      bool
	usage         *NeutralUsage
	finishReasons map[int]*string
}

// NewOpenAIStreamEncoder 创建 OpenAI 编码器。
func NewOpenAIStreamEncoder(model string) *OpenAIStreamEncoder {
	return &OpenAIStreamEncoder{
		id:            fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano()),
		model:         model,
		created:       time.Now().Unix(),
		finishReasons: make(map[int]*string),
	}
}

// Encode 编码单个中立分片。
func (e *OpenAIStreamEncoder) Encode(chunk NeutralChunk) []string {
	if e.finished {
		return nil
	}

	switch chunk.Kind {
	case NeutralChunkMetadata:
		if chunk.ModelID != "" {
			e.model = chunk.ModelID
		}
		return nil

	case NeutralChunkText:
		if chunk.Text == "" {
			return nil
		}
		delta := map[string]any{"content": chunk.Text}
		return []string{e.chunkFrame(chunk.Index, delta, nil, nil)}

	case NeutralChunkReasoning:
		if chunk.Text == "" {
			return nil
		}
		return []string{e.chunkFrame(chunk.Index, map[string]any{"reasoning_content": chunk.Text}, nil, nil)}

	case NeutralChunkToolCall:
		toolCall := map[string]any{
			"index": chunk.ToolIndex,
			"type":  "function",
			"function": map[string]any{
				"arguments": chunk.ArgsText,
			},
		}
		if chunk.ToolID != "" {
			toolCall["id"] = chunk.ToolID
		}
		if chunk.ToolName != "" {
			toolCall["function"].(map[string]any)["name"] = chunk.ToolName
		}
		return []string{e.chunkFrame(chunk.Index, map[string]any{"tool_calls": []any{toolCall}}, nil, nil)}

	case NeutralChunkCompleted:
		e.usage = e.usage.Merge(chunk.Usage)
		if chunk.FinishReason == nil {
			return nil
		}
		e.finishReasons[chunk.Index] = chunk.FinishReason
		reason := openAIFinishReason(chunk.FinishReason)
		// CMP golden：终止帧内嵌 usage，随后 Finish 再补独立 usage 帧
		var usagePayload map[string]any
		if e.usage != nil {
			usagePayload = openAIUsagePayload(e.usage)
		}
		return []string{e.chunkFrame(chunk.Index, map[string]any{}, &reason, usagePayload)}

	case NeutralChunkError:
		e.finished = true
		message := chunk.ErrMessage
		if message == "" {
			message = "上游响应异常"
		}
		status := chunk.ErrStatus
		if status == 0 {
			status = 502
		}
		raw, _ := json.Marshal(map[string]any{
			"error": map[string]any{
				"message": message,
				"code":    status,
				"type":    "upstream_error",
			},
		})
		return []string{"data: " + string(raw) + "\n\n", "data: [DONE]\n\n"}
	}

	return nil
}

// Finish 结束流：补发 usage 帧与 [DONE]。
func (e *OpenAIStreamEncoder) Finish() []string {
	if e.finished {
		return nil
	}
	frames := make([]string, 0, 2)

	// 未收到 finish_reason 时补一个 stop，避免客户端悬挂
	if len(e.finishReasons) == 0 {
		reason := "stop"
		frames = append(frames, e.chunkFrame(0, map[string]any{}, &reason, nil))
	}

	if e.usage != nil {
		frames = append(frames, e.usageFrame())
	}
	frames = append(frames, "data: [DONE]\n\n")
	e.finished = true
	return frames
}

// Usage 返回聚合后的用量。
func (e *OpenAIStreamEncoder) Usage() *NeutralUsage {
	return e.usage
}

func (e *OpenAIStreamEncoder) chunkFrame(index int, delta map[string]any, finishReason *string, usage map[string]any) string {
	choice := map[string]any{
		"index":         index,
		"delta":         delta,
		"finish_reason": nil,
	}
	if finishReason != nil {
		choice["finish_reason"] = *finishReason
	}
	payload := map[string]any{
		"id":      e.id,
		"object":  "chat.completion.chunk",
		"created": e.created,
		"model":   e.model,
		"choices": []any{choice},
	}
	if usage != nil {
		payload["usage"] = usage
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return "data: " + string(raw) + "\n\n"
}

func (e *OpenAIStreamEncoder) usageFrame() string {
	payload := map[string]any{
		"id":      e.id,
		"object":  "chat.completion.chunk",
		"created": e.created,
		"model":   e.model,
		"choices": []any{},
		"usage":   openAIUsagePayload(e.usage),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return "data: " + string(raw) + "\n\n"
}

// openAIFinishReason 把中立终止原因映射为 OpenAI finish_reason。
func openAIFinishReason(reason *string) string {
	switch NeutralFinishReason(reason) {
	case "MAX_TOKENS":
		return "length"
	case "TOOL_CALL":
		return "tool_calls"
	case "SAFETY":
		return "content_filter"
	default:
		return "stop"
	}
}

// openAIUsagePayload 生成 OpenAI usage 对象。
func openAIUsagePayload(usage *NeutralUsage) map[string]any {
	var input, output, total, cacheRead, reasoning int64
	if usage.InputTokens != nil {
		input = inclusiveInputTokens(usage)
	}
	if usage.OutputTokens != nil {
		output = inclusiveOutputTokens(usage)
	}
	if usage.TotalTokens != nil {
		total = *usage.TotalTokens
	}
	if total == 0 {
		total = input + output
	}
	if usage.CacheReadTokens != nil {
		cacheRead = *usage.CacheReadTokens
	}
	if usage.ReasoningTokens != nil {
		reasoning = *usage.ReasoningTokens
	}
	payload := map[string]any{
		"prompt_tokens":     input,
		"completion_tokens": output,
		"total_tokens":      total,
	}
	if cacheRead > 0 {
		payload["prompt_tokens_details"] = map[string]any{"cached_tokens": cacheRead}
	}
	if reasoning > 0 {
		payload["completion_tokens_details"] = map[string]any{"reasoning_tokens": reasoning}
	}
	return payload
}
