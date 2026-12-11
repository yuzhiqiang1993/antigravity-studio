package codec

import (
	"encoding/json"
	"fmt"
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
	eventType := stringValue(root, "type")
	chunks := make([]NeutralChunk, 0, 3)

	switch eventType {
	case "message_start":
		if message, ok := mapValue(root, "message"); ok {
			modelID := stringValue(message, "model")
			respID := stringValue(message, "id")
			if modelID != "" || respID != "" {
				d.model = modelID
				chunks = append(chunks, NeutralChunk{Kind: NeutralChunkMetadata, ModelID: modelID, ResponseID: respID})
			}
			if usage, ok := mapValue(message, "usage"); ok {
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
		if delta, ok := mapValue(root, "delta"); ok {
			if reason := stringValue(delta, "stop_reason"); reason != "" {
				finish := reason
				chunks = append(chunks, NeutralChunk{
					Kind:         NeutralChunkCompleted,
					FinishReason: &finish,
					Usage:        d.usage,
				})
			}
		}
		if usage, ok := mapValue(root, "usage"); ok {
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

func (d *AnthropicStreamDecoder) decodeContentBlockStart(chunks []NeutralChunk, root map[string]any) []NeutralChunk {
	index := intValueOr(root, 0, "index")
	block, _ := mapValue(root, "content_block")
	if block == nil {
		return chunks
	}
	switch stringValue(block, "type") {
	case "text":
		if text := stringValue(block, "text"); text != "" {
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkText, Text: text})
		}
	case "tool_use":
		ref := anthropicToolRef{id: stringValue(block, "id"), name: stringValue(block, "name")}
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
		if signature := stringValue(block, "signature"); signature != "" {
			sig := signature
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoning, Signature: &sig})
		}
	}
	return chunks
}

func (d *AnthropicStreamDecoder) decodeContentBlockDelta(chunks []NeutralChunk, root map[string]any) []NeutralChunk {
	index := intValueOr(root, 0, "index")
	delta, _ := mapValue(root, "delta")
	if delta == nil {
		return chunks
	}
	switch stringValue(delta, "type") {
	case "text_delta":
		if text := stringValue(delta, "text"); text != "" {
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkText, Text: text})
		}
	case "thinking_delta":
		if text := stringValue(delta, "thinking"); text != "" {
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoning, Text: text})
		}
	case "signature_delta":
		if signature := stringValue(delta, "signature"); signature != "" {
			sig := signature
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoning, Signature: &sig})
		}
	case "input_json_delta":
		chunks = append(chunks, NeutralChunk{
			Kind:      NeutralChunkToolCall,
			ToolIndex: index,
			ArgsText:  stringValue(delta, "partial_json"),
		})
	}
	return chunks
}

func decodeAnthropicErrorChunk(root map[string]any) NeutralChunk {
	message := "Anthropic 上游流式错误"
	status := 502
	if errObj, ok := mapValue(root, "error"); ok {
		if msg := stringValue(errObj, "message"); msg != "" {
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
	if errObj, ok := mapValue(root, "error"); ok {
		return []NeutralChunk{neutralErrorChunk(errObj)}, nil
	}

	chunks := make([]NeutralChunk, 0, 4)
	if modelID, respID := stringValue(root, "model"), stringValue(root, "id"); modelID != "" || respID != "" {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkMetadata, ModelID: modelID, ResponseID: respID})
	}
	for index, item := range arrayValue(root, "content") {
		block, ok := item.(map[string]any)
		if !ok {
			continue
		}
		switch stringValue(block, "type") {
		case "text":
			if text := stringValue(block, "text"); text != "" {
				chunks = append(chunks, NeutralChunk{Kind: NeutralChunkText, Text: text})
			}
		case "thinking":
			chunk := NeutralChunk{Kind: NeutralChunkReasoning, Text: stringValue(block, "thinking")}
			if signature := stringValue(block, "signature"); signature != "" {
				sig := signature
				chunk.Signature = &sig
			}
			chunks = append(chunks, chunk)
		case "tool_use":
			args, _ := json.Marshal(block["input"])
			chunks = append(chunks, NeutralChunk{
				Kind:       NeutralChunkToolCall,
				ToolIndex:  index,
				ToolID:     stringValue(block, "id"),
				ToolName:   stringValue(block, "name"),
				ArgsText:   string(args),
				IsComplete: true,
			})
		}
	}

	usage := anthropicUsageFromRoot(root)
	if reason := stringValue(root, "stop_reason"); reason != "" {
		finish := reason
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkCompleted, FinishReason: &finish, Usage: usage})
	} else {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkCompleted, Usage: usage})
	}
	return chunks, nil
}

func anthropicUsageFromRoot(root map[string]any) *NeutralUsage {
	usage, ok := mapValue(root, "usage")
	if !ok {
		return nil
	}
	return anthropicUsage(usage)
}

func anthropicUsage(usage map[string]any) *NeutralUsage {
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
func AnthropicUsage(usage map[string]any) *NeutralUsage {
	return anthropicUsage(usage)
}
