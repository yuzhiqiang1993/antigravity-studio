package codec

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"
)

// Anthropic Messages 下游 SSE 编码器。
//
// message_start → content_block_start/delta/stop → message_delta → message_stop。

type anthropicEvent struct {
	Block   *anthropicBlock   `json:"content_block,omitempty"`
	Delta   *anthropicDelta   `json:"delta,omitempty"`
	Error   map[string]string `json:"error,omitempty"`
	Index   *int              `json:"index,omitempty"`
	Message *anthropicMessage `json:"message,omitempty"`
	Type    string            `json:"type"`
	Usage   *anthropicTokens  `json:"usage,omitempty"`
}

type anthropicMessage struct {
	Content      []anthropicBlock `json:"content"`
	ID           string           `json:"id"`
	Model        string           `json:"model"`
	Role         string           `json:"role"`
	StopReason   *string          `json:"stop_reason"`
	StopSequence *string          `json:"stop_sequence"`
	Type         string           `json:"type"`
	Usage        anthropicTokens  `json:"usage"`
}

type anthropicBlock struct {
	ID       *string         `json:"id,omitempty"`
	Input    json.RawMessage `json:"input,omitempty"`
	Name     *string         `json:"name,omitempty"`
	Text     *string         `json:"text,omitempty"`
	Thinking *string         `json:"thinking,omitempty"`
	Type     string          `json:"type"`
}

type anthropicDelta struct {
	PartialJSON  string          `json:"partial_json,omitempty"`
	Signature    string          `json:"signature,omitempty"`
	StopReason   string          `json:"stop_reason,omitempty"`
	StopSequence json.RawMessage `json:"stop_sequence,omitempty"`
	Text         string          `json:"text,omitempty"`
	Thinking     string          `json:"thinking,omitempty"`
	Type         string          `json:"type,omitempty"`
}

type anthropicTokens struct {
	CacheWrite *int64 `json:"cache_creation_input_tokens,omitempty"`
	CacheRead  *int64 `json:"cache_read_input_tokens,omitempty"`
	Input      *int64 `json:"input_tokens,omitempty"`
	Output     int64  `json:"output_tokens"`
}

func anthropicInput(usage *NeutralUsage) int64 {
	if usage == nil || usage.InputTokens == nil {
		return 0
	}
	input := *usage.InputTokens
	if !usage.InputExcludesCache {
		if usage.CacheReadTokens != nil {
			input -= *usage.CacheReadTokens
		}
		if usage.CacheWriteTokens != nil {
			input -= *usage.CacheWriteTokens
		}
	}
	return max(input, 0)
}

func (e anthropicEvent) frame() string { return formatSSEFrame(e.Type, e) }

func startAnthropicBlock(index int, block anthropicBlock) string {
	return anthropicEvent{Type: "content_block_start", Index: &index, Block: &block}.frame()
}
func anthropicBlockDelta(index int, delta anthropicDelta) string {
	return anthropicEvent{Type: "content_block_delta", Index: &index, Delta: &delta}.frame()
}

// AnthropicStreamEncoder 把中立分片编码为 Anthropic Messages 事件流。
type AnthropicStreamEncoder struct {
	id    string
	model string

	started        bool
	finished       bool
	nextBlockIndex int
	textBlock      int
	thinkingBlock  int
	toolBlocks     map[int]int
	closedBlocks   map[int]bool
	stopReason     *string
	usage          *NeutralUsage
}

// NewAnthropicStreamEncoder 创建 Anthropic 编码器。
func NewAnthropicStreamEncoder(modelID string) *AnthropicStreamEncoder {
	return &AnthropicStreamEncoder{
		id:            fmt.Sprintf("msg_%d", time.Now().UnixNano()),
		model:         modelID,
		textBlock:     -1,
		thinkingBlock: -1,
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
			frames = append(frames, startAnthropicBlock(e.textBlock, anthropicBlock{Type: "text", Text: new("")}))
		}
		return append(frames, anthropicBlockDelta(e.textBlock, anthropicDelta{Type: "text_delta", Text: chunk.Text}))

	case NeutralChunkReasoning:
		if chunk.Text == "" && chunk.Signature == nil {
			return nil
		}
		frames := e.ensureStart()
		e.closeBlock(&e.textBlock, &frames)
		if e.thinkingBlock < 0 {
			e.thinkingBlock = e.nextBlockIndex
			e.nextBlockIndex++
			frames = append(frames, startAnthropicBlock(e.thinkingBlock, anthropicBlock{Type: "thinking", Thinking: new("")}))
		}
		if chunk.Text != "" {
			frames = append(frames, anthropicBlockDelta(e.thinkingBlock, anthropicDelta{Type: "thinking_delta", Thinking: chunk.Text}))
		}
		if chunk.Signature != nil && *chunk.Signature != "" {
			frames = append(frames, anthropicBlockDelta(e.thinkingBlock, anthropicDelta{Type: "signature_delta", Signature: *chunk.Signature}))
		}
		return frames

	case NeutralChunkToolCall:
		return e.encodeToolCall(chunk)

	case NeutralChunkCompleted:
		e.usage = e.usage.Merge(chunk.Usage)
		if chunk.FinishReason != nil {
			e.stopReason = chunk.FinishReason
		}
		return nil

	case NeutralChunkError:
		e.finished = true
		failure := map[string]string{"type": "upstream_error", "message": chunk.errorMessage()}
		return []string{anthropicEvent{Type: "error", Error: failure}.frame()}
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
	for _, toolIdx := range slices.Sorted(maps.Keys(e.toolBlocks)) {
		blockIndex := e.toolBlocks[toolIdx]
		e.closeBlock(&blockIndex, &frames)
	}

	stop := anthropicStopReason(e.stopReason, len(e.toolBlocks) > 0, "end_turn")
	end := anthropicEvent{Type: "message_delta",
		Delta: &anthropicDelta{StopReason: stop, StopSequence: json.RawMessage("null")},
		Usage: &anthropicTokens{Output: inclusiveOutputTokens(e.usage)}}
	frames = append(frames, end.frame(), anthropicEvent{Type: "message_stop"}.frame())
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
	message := anthropicMessage{ID: e.id, Type: "message", Role: "assistant", Model: e.model,
		Content: []anthropicBlock{}, Usage: anthropicTokens{Input: new(anthropicInput(e.usage))}}
	return []string{anthropicEvent{Type: "message_start", Message: &message}.frame()}
}

func (e *AnthropicStreamEncoder) closeBlock(block *int, frames *[]string) {
	if *block < 0 || e.closedBlocks[*block] {
		*block = -1
		return
	}
	*frames = append(*frames, anthropicEvent{Type: "content_block_stop", Index: block}.frame())
	e.closedBlocks[*block] = true
	*block = -1
}

func formatSSEFrame[T anthropicEvent | responsesEvent](event string, payload T) string {
	raw, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return "event: " + event + "\ndata: " + string(raw) + "\n\n"
}

// anthropicStopReason 把中立终止原因映射为 Anthropic stop_reason。
// 流式 message_delta 的默认值是 end_turn，非流式 message 的默认值是 stop。
func anthropicStopReason(reason *string, hasToolCall bool, fallback string) string {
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
		return fallback
	}
}

func (e *AnthropicStreamEncoder) encodeToolCall(chunk NeutralChunk) []string {
	frames := e.ensureStart()
	e.closeBlock(&e.textBlock, &frames)
	e.closeBlock(&e.thinkingBlock, &frames)

	if e.toolBlocks == nil {
		e.toolBlocks = make(map[int]int)
	}
	blockIndex, ok := e.toolBlocks[chunk.ToolIndex]
	if !ok {
		blockIndex = e.nextBlockIndex
		e.nextBlockIndex++
		e.toolBlocks[chunk.ToolIndex] = blockIndex
		block := anthropicBlock{Type: "tool_use", ID: new(chunk.ToolID), Name: new(chunk.ToolName), Input: json.RawMessage("{}")}
		frames = append(frames, startAnthropicBlock(blockIndex, block))
	}
	if chunk.ArgsText != "" {
		frames = append(frames, anthropicBlockDelta(blockIndex, anthropicDelta{Type: "input_json_delta", PartialJSON: chunk.ArgsText}))
	}
	if chunk.IsComplete {
		e.closeBlock(&blockIndex, &frames)
	}
	return frames
}
