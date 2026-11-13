package proxy

import (
	"encoding/json"
	"fmt"
	"time"
)

// Anthropic Messages 下游 SSE 编码器。
//
// 1:1 对齐 CMP `proxy/encoder/ClaudeMessagesStreamEncoder.kt`：
// message_start → content_block_start/delta/stop → message_delta → message_stop。

// AnthropicStreamEncoder 把中立分片编码为 Anthropic Messages 事件流。
type AnthropicStreamEncoder struct {
	id      string
	model   string
	created int64

	started        bool
	finished       bool
	nextBlockIndex int
	textBlock      int
	thinkingBlock  int
	toolBlocks     map[int]int
	closedBlocks   map[int]bool
	stopReason     *string
	usage          *NeutralUsage
	hasToolCall    bool
}

// NewAnthropicStreamEncoder 创建 Anthropic 编码器。
func NewAnthropicStreamEncoder(modelID string) *AnthropicStreamEncoder {
	return &AnthropicStreamEncoder{
		id:            fmt.Sprintf("msg_%d", time.Now().UnixNano()),
		model:         modelID,
		created:       time.Now().Unix(),
		textBlock:     -1,
		thinkingBlock: -1,
		toolBlocks:    make(map[int]int),
		closedBlocks:  make(map[int]bool),
	}
}

// Encode 编码单个中立分片。
func (e *AnthropicStreamEncoder) Encode(chunk NeutralChunk) []string {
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
		frames := e.ensureStart()
		e.closeBlock(&e.thinkingBlock, &frames)
		if e.textBlock < 0 {
			e.textBlock = e.nextBlockIndex
			e.nextBlockIndex++
			frames = append(frames, e.eventFrame("content_block_start", map[string]any{
				"type":  "content_block_start",
				"index": e.textBlock,
				"content_block": map[string]any{
					"type": "text",
					"text": "",
				},
			}))
		}
		frames = append(frames, e.eventFrame("content_block_delta", map[string]any{
			"type":  "content_block_delta",
			"index": e.textBlock,
			"delta": map[string]any{"type": "text_delta", "text": chunk.Text},
		}))
		return frames

	case NeutralChunkReasoning:
		if chunk.Text == "" && chunk.Signature == nil {
			return nil
		}
		frames := e.ensureStart()
		e.closeBlock(&e.textBlock, &frames)
		if e.thinkingBlock < 0 {
			e.thinkingBlock = e.nextBlockIndex
			e.nextBlockIndex++
			frames = append(frames, e.eventFrame("content_block_start", map[string]any{
				"type":  "content_block_start",
				"index": e.thinkingBlock,
				"content_block": map[string]any{
					"type":     "thinking",
					"thinking": "",
				},
			}))
		}
		if chunk.Text != "" {
			frames = append(frames, e.eventFrame("content_block_delta", map[string]any{
				"type":  "content_block_delta",
				"index": e.thinkingBlock,
				"delta": map[string]any{"type": "thinking_delta", "thinking": chunk.Text},
			}))
		}
		if chunk.Signature != nil && *chunk.Signature != "" {
			frames = append(frames, e.eventFrame("content_block_delta", map[string]any{
				"type":  "content_block_delta",
				"index": e.thinkingBlock,
				"delta": map[string]any{"type": "signature_delta", "signature": *chunk.Signature},
			}))
		}
		return frames

	case NeutralChunkToolCall:
		frames := e.ensureStart()
		e.closeBlock(&e.textBlock, &frames)
		e.closeBlock(&e.thinkingBlock, &frames)

		blockIndex, ok := e.toolBlocks[chunk.ToolIndex]
		if !ok {
			blockIndex = e.nextBlockIndex
			e.nextBlockIndex++
			e.toolBlocks[chunk.ToolIndex] = blockIndex
			e.hasToolCall = true
			frames = append(frames, e.eventFrame("content_block_start", map[string]any{
				"type":  "content_block_start",
				"index": blockIndex,
				"content_block": map[string]any{
					"type":  "tool_use",
					"id":    chunk.ToolID,
					"name":  chunk.ToolName,
					"input": map[string]any{},
				},
			}))
		}
		if chunk.ArgsText != "" {
			frames = append(frames, e.eventFrame("content_block_delta", map[string]any{
				"type":  "content_block_delta",
				"index": blockIndex,
				"delta": map[string]any{"type": "input_json_delta", "partial_json": chunk.ArgsText},
			}))
		}
		if chunk.IsComplete && !e.closedBlocks[blockIndex] {
			frames = append(frames, e.eventFrame("content_block_stop", map[string]any{
				"type":  "content_block_stop",
				"index": blockIndex,
			}))
			e.closedBlocks[blockIndex] = true
		}
		return frames

	case NeutralChunkCompleted:
		e.usage = e.usage.Merge(chunk.Usage)
		if chunk.FinishReason != nil {
			e.stopReason = chunk.FinishReason
		}
		return nil

	case NeutralChunkError:
		message := chunk.ErrMessage
		if message == "" {
			message = "上游响应异常"
		}
		e.finished = true
		return []string{e.eventFrame("error", map[string]any{
			"type": "error",
			"error": map[string]any{
				"type":    "upstream_error",
				"message": message,
			},
		})}
	}

	return nil
}

// Finish 结束流：关闭内容块并下发 message_delta / message_stop。
func (e *AnthropicStreamEncoder) Finish() []string {
	if e.finished {
		return nil
	}
	frames := e.ensureStart()
	e.closeBlock(&e.textBlock, &frames)
	e.closeBlock(&e.thinkingBlock, &frames)
	for toolIndex, blockIndex := range e.toolBlocks {
		if !e.closedBlocks[blockIndex] {
			frames = append(frames, e.eventFrame("content_block_stop", map[string]any{
				"type":  "content_block_stop",
				"index": blockIndex,
			}))
			e.closedBlocks[blockIndex] = true
		}
		_ = toolIndex
	}

	usage := map[string]any{"output_tokens": 0}
	if e.usage != nil && e.usage.OutputTokens != nil {
		usage["output_tokens"] = inclusiveOutputTokens(e.usage)
	}
	frames = append(frames, e.eventFrame("message_delta", map[string]any{
		"type": "message_delta",
		"delta": map[string]any{
			"stop_reason":   anthropicStopReason(e.stopReason, e.hasToolCall),
			"stop_sequence": nil,
		},
		"usage": usage,
	}))
	frames = append(frames, e.eventFrame("message_stop", map[string]any{"type": "message_stop"}))
	e.finished = true
	return frames
}

// Usage 返回聚合后的用量。
func (e *AnthropicStreamEncoder) Usage() *NeutralUsage {
	return e.usage
}

// ---------------------------------------------------------------------------

func (e *AnthropicStreamEncoder) ensureStart() []string {
	if e.started {
		return nil
	}
	e.started = true
	inputTokens := int64(0)
	if e.usage != nil && e.usage.InputTokens != nil {
		inputTokens = *e.usage.InputTokens
		if !e.usage.InputExcludesCache {
			if e.usage.CacheReadTokens != nil {
				inputTokens -= *e.usage.CacheReadTokens
			}
			if e.usage.CacheWriteTokens != nil {
				inputTokens -= *e.usage.CacheWriteTokens
			}
		}
		inputTokens = max(inputTokens, 0)
	}
	return []string{e.eventFrame("message_start", map[string]any{
		"type": "message_start",
		"message": map[string]any{
			"id":            e.id,
			"type":          "message",
			"role":          "assistant",
			"model":         e.model,
			"content":       []any{},
			"stop_reason":   nil,
			"stop_sequence": nil,
			"usage":         map[string]any{"input_tokens": inputTokens, "output_tokens": 0},
		},
	})}
}

func (e *AnthropicStreamEncoder) closeBlock(block *int, frames *[]string) {
	if *block < 0 || e.closedBlocks[*block] {
		*block = -1
		return
	}
	*frames = append(*frames, e.eventFrame("content_block_stop", map[string]any{
		"type":  "content_block_stop",
		"index": *block,
	}))
	e.closedBlocks[*block] = true
	*block = -1
}

func formatSSEFrame(event string, payload map[string]any) string {
	raw, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return "event: " + event + "\ndata: " + string(raw) + "\n\n"
}

func (e *AnthropicStreamEncoder) eventFrame(event string, payload map[string]any) string {
	return formatSSEFrame(event, payload)
}

// anthropicStopReason 把中立终止原因映射为 Anthropic stop_reason。
func anthropicStopReason(reason *string, hasToolCall bool) string {
	switch NeutralFinishReason(reason) {
	case "MAX_TOKENS":
		return "max_tokens"
	case "TOOL_CALL":
		return "tool_use"
	case "SAFETY":
		return "refusal"
	default:
		if hasToolCall {
			return "tool_use"
		}
		return "end_turn"
	}
}
