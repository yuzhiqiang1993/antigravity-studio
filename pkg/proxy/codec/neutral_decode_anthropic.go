package codec

import (
	"fmt"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
)

// Anthropic Messages 上游响应解码。

// anthropicToolRef 记录 content_block 与工具调用的映射，供 content_block_stop 收尾。
type anthropicToolRef struct {
	id   string
	name string
}

// AnthropicStreamDecoder Anthropic SSE 有状态解码器（工具块需要跨事件跟踪）。
type AnthropicStreamDecoder struct {
	model string
	tools map[int]anthropicToolRef
	usage *NeutralUsage
}

// NewAnthropicStreamDecoder 创建解码器。
func NewAnthropicStreamDecoder() *AnthropicStreamDecoder {
	return &AnthropicStreamDecoder{tools: make(map[int]anthropicToolRef)}
}

// Decode 解析单个 SSE data 负载。
func (d *AnthropicStreamDecoder) Decode(data []byte) ([]NeutralChunk, error) {
	root, err := unmarshalJSONObject(data, "Anthropic 分片不是合法 JSON")
	if err != nil {
		return nil, err
	}
	eventType := root.Text("type")
	chunks := make([]NeutralChunk, 0, 3)

	switch eventType {
	case "message_start":
		if message, ok := root.LookupObject("message"); ok {
			modelID := message.Text("model")
			respID := message.Text("id")
			if modelID != "" || respID != "" {
				d.model = modelID
				chunks = append(chunks, NeutralChunk{Kind: NeutralChunkMetadata, ModelID: modelID, ResponseID: respID})
			}
			if usage, ok := message.LookupObject("usage"); ok {
				d.usage = d.usage.Merge(anthropicUsage(usage))
			}
		}

	case "content_block_start":
		chunks = d.decodeContentBlockStart(chunks, root)

	case "content_block_delta":
		chunks = d.decodeContentBlockDelta(chunks, root)

	case "content_block_stop":
		index := intValueOr(root, 0, "index")
		if ref, ok := d.tools[index]; ok {
			chunks = append(chunks, NeutralChunk{
				Kind:       NeutralChunkToolCall,
				ToolIndex:  index,
				ToolID:     ref.id,
				ToolName:   ref.name,
				IsComplete: true,
			})
			delete(d.tools, index)
		}

	case "message_delta":
		if delta, ok := root.LookupObject("delta"); ok {
			if reason := delta.Text("stop_reason"); reason != "" {
				finish := reason
				chunks = append(chunks, NeutralChunk{
					Kind:         NeutralChunkCompleted,
					FinishReason: &finish,
					Usage:        d.usage,
				})
			}
		}
		if usage, ok := root.LookupObject("usage"); ok {
			d.usage = d.usage.Merge(anthropicUsage(usage))
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkCompleted, Usage: d.usage})
		}

	case "message_stop":
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkCompleted, Usage: d.usage})

	case "error":
		chunks = append(chunks, decodeAnthropicErrorChunk(root))
	}

	return chunks, nil
}

func (d *AnthropicStreamDecoder) decodeContentBlockStart(chunks []NeutralChunk, root jsonwire.Object) []NeutralChunk {
	index := intValueOr(root, 0, "index")
	block := root.Object("content_block")
	if block == nil {
		return chunks
	}
	switch block.Text("type") {
	case "text":
		if text := block.Text("text"); text != "" {
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkText, Text: text})
		}
	case "tool_use":
		ref := anthropicToolRef{id: block.Text("id"), name: block.Text("name")}
		if ref.id == "" {
			ref.id = fmt.Sprintf("call_0_%d", index)
		}
		d.tools[index] = ref
		chunks = append(chunks, NeutralChunk{
			Kind:      NeutralChunkToolCall,
			ToolIndex: index,
			ToolID:    ref.id,
			ToolName:  ref.name,
		})
	case "thinking":
		if signature := block.Text("signature"); signature != "" {
			sig := signature
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoning, Signature: &sig})
		}
	}
	return chunks
}

func (d *AnthropicStreamDecoder) decodeContentBlockDelta(chunks []NeutralChunk, root jsonwire.Object) []NeutralChunk {
	index := intValueOr(root, 0, "index")
	delta := root.Object("delta")
	if delta == nil {
		return chunks
	}
	switch delta.Text("type") {
	case "text_delta":
		if text := delta.Text("text"); text != "" {
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkText, Text: text})
		}
	case "thinking_delta":
		if text := delta.Text("thinking"); text != "" {
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoning, Text: text})
		}
	case "signature_delta":
		if signature := delta.Text("signature"); signature != "" {
			sig := signature
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoning, Signature: &sig})
		}
	case "input_json_delta":
		chunks = append(chunks, NeutralChunk{
			Kind:      NeutralChunkToolCall,
			ToolIndex: index,
			ArgsText:  delta.Text("partial_json"),
		})
	}
	return chunks
}

func decodeAnthropicErrorChunk(root jsonwire.Object) NeutralChunk {
	message := "Anthropic 上游流式错误"
	status := 502
	if errObj, ok := root.LookupObject("error"); ok {
		if msg := errObj.Text("message"); msg != "" {
			message = msg
		}
		status = intValueOr(errObj, 502, "status", "code")
	}
	return NeutralChunk{Kind: NeutralChunkError, ErrMessage: message, ErrStatus: status}
}

// DecodeAnthropicResponse 解析 Anthropic 非流式响应体。
func DecodeAnthropicResponse(data []byte) ([]NeutralChunk, error) {
	root, err := unmarshalJSONObject(data, "Anthropic 响应不是合法 JSON")
	if err != nil {
		return nil, err
	}
	if errObj, ok := root.LookupObject("error"); ok {
		return []NeutralChunk{neutralErrorChunk(errObj)}, nil
	}

	chunks := make([]NeutralChunk, 0, 4)
	if modelID, respID := root.Text("model"), root.Text("id"); modelID != "" || respID != "" {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkMetadata, ModelID: modelID, ResponseID: respID})
	}
	for index, item := range root.Array("content") {
		block, ok := jsonwire.AsObject(item)
		if !ok {
			continue
		}
		switch block.Text("type") {
		case "text":
			if text := block.Text("text"); text != "" {
				chunks = append(chunks, NeutralChunk{Kind: NeutralChunkText, Text: text})
			}
		case "thinking":
			chunk := NeutralChunk{Kind: NeutralChunkReasoning, Text: block.Text("thinking")}
			if signature := block.Text("signature"); signature != "" {
				sig := signature
				chunk.Signature = &sig
			}
			chunks = append(chunks, chunk)
		case "tool_use":
			args := jsonwire.CompactValue(block["input"])
			chunks = append(chunks, NeutralChunk{
				Kind:       NeutralChunkToolCall,
				ToolIndex:  index,
				ToolID:     block.Text("id"),
				ToolName:   block.Text("name"),
				ArgsText:   args,
				IsComplete: true,
			})
		}
	}

	usage := anthropicUsageFromRoot(root)
	if reason := root.Text("stop_reason"); reason != "" {
		finish := reason
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkCompleted, FinishReason: &finish, Usage: usage})
	} else {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkCompleted, Usage: usage})
	}
	return chunks, nil
}

func anthropicUsageFromRoot(root jsonwire.Object) *NeutralUsage {
	usage, ok := root.LookupObject("usage")
	if !ok {
		return nil
	}
	return anthropicUsage(usage)
}

func anthropicUsage(usage jsonwire.Object) *NeutralUsage {
	result := &NeutralUsage{InputExcludesCache: true}
	if v, ok := int64Value(usage, "input_tokens"); ok {
		result.InputTokens = &v
	}
	if v, ok := int64Value(usage, "output_tokens"); ok {
		result.OutputTokens = &v
	}
	if v, ok := int64Value(usage, "cache_read_input_tokens"); ok {
		result.CacheReadTokens = &v
	}
	if v, ok := int64Value(usage, "cache_creation_input_tokens"); ok {
		result.CacheWriteTokens = &v
	}
	return result
}

// AnthropicUsage 解析 Anthropic usage 对象中的 Token 计数。
func AnthropicUsage(usage jsonwire.Object) *NeutralUsage {
	return anthropicUsage(usage)
}
