package proxy

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// OpenAI Responses 上游解码与下游编码。
//
// 1:1 对齐 CMP `OpenAiResponsesCodec.parseChunk / parseNonStreamingResponse`
// 与 `OpenAiResponsesStreamEncoder`。

// ---------------------------------------------------------------------------
// 上游解码
// ---------------------------------------------------------------------------

// ResponsesStreamDecoder Responses SSE 有状态解码器（函数调用需要 item_id 关联）。
type ResponsesStreamDecoder struct {
	toolItems     map[string]int
	nextToolIndex int
	usage         *NeutralUsage
}

// NewResponsesStreamDecoder 创建解码器。
func NewResponsesStreamDecoder() *ResponsesStreamDecoder {
	return &ResponsesStreamDecoder{toolItems: make(map[string]int)}
}

// Decode 解析单个 SSE data 负载。
func (d *ResponsesStreamDecoder) Decode(data []byte) ([]NeutralChunk, error) {
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("Responses 分片不是合法 JSON: %w", err)
	}
	eventType := stringValue(root, "type")
	chunks := make([]NeutralChunk, 0, 3)

	switch eventType {
	case "response.created", "response.in_progress":
		if response, ok := mapValue(root, "response"); ok {
			if modelID := stringValue(response, "model"); modelID != "" {
				chunks = append(chunks, NeutralChunk{Kind: NeutralChunkMetadata, ModelID: modelID})
			}
		}

	case "response.output_item.added":
		item, _ := mapValue(root, "item")
		if item != nil && stringValue(item, "type") == "function_call" {
			itemID := stringValue(item, "id")
			index := d.nextToolIndex
			d.nextToolIndex++
			d.toolItems[itemID] = index
			chunks = append(chunks, NeutralChunk{
				Kind:      NeutralChunkToolCall,
				ToolIndex: index,
				ToolID:    firstStringValue([]string{"call_id", "id"}, item),
				ToolName:  stringValue(item, "name"),
			})
		}

	case "response.output_text.delta":
		if delta := stringValue(root, "delta"); delta != "" {
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkText, Text: delta})
		}

	case "response.function_call_arguments.delta":
		itemID := stringValue(root, "item_id")
		index, ok := d.toolItems[itemID]
		if !ok {
			index = d.nextToolIndex
			d.nextToolIndex++
			d.toolItems[itemID] = index
		}
		chunks = append(chunks, NeutralChunk{
			Kind:      NeutralChunkToolCall,
			ToolIndex: index,
			ArgsText:  stringValue(root, "delta"),
		})

	case "response.output_item.done":
		item, _ := mapValue(root, "item")
		if item != nil && stringValue(item, "type") == "function_call" {
			itemID := stringValue(item, "id")
			index, ok := d.toolItems[itemID]
			if !ok {
				index = d.nextToolIndex
				d.nextToolIndex++
				d.toolItems[itemID] = index
			}
			chunks = append(chunks, NeutralChunk{
				Kind:       NeutralChunkToolCall,
				ToolIndex:  index,
				ToolID:     firstStringValue([]string{"call_id", "id"}, item),
				ToolName:   stringValue(item, "name"),
				ArgsText:   stringValue(item, "arguments"),
				IsComplete: true,
			})
		}

	case "response.completed", "response.done":
		if response, ok := mapValue(root, "response"); ok {
			if usage, ok := mapValue(response, "usage"); ok {
				d.usage = d.usage.Merge(responsesUsage(usage))
			}
		}
		finish := "stop"
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkCompleted, FinishReason: &finish, Usage: d.usage})

	case "response.failed", "error":
		message := "Responses 上游错误"
		status := 502
		if response, ok := mapValue(root, "response"); ok {
			if errObj, ok := mapValue(response, "error"); ok {
				if msg := stringValue(errObj, "message"); msg != "" {
					message = msg
				}
			}
		}
		if errObj, ok := mapValue(root, "error"); ok {
			if msg := stringValue(errObj, "message"); msg != "" {
				message = msg
			}
			status = intValueOr(errObj, 502, "code", "status")
		}
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkError, ErrMessage: message, ErrStatus: status})
	}

	return chunks, nil
}

// DecodeResponsesResponse 解析 Responses 非流式响应体。
func DecodeResponsesResponse(data []byte) ([]NeutralChunk, error) {
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("Responses 响应不是合法 JSON: %w", err)
	}
	chunks := make([]NeutralChunk, 0, 4)
	if modelID := stringValue(root, "model"); modelID != "" {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkMetadata, ModelID: modelID})
	}

	for index, itemValue := range arrayValue(root, "output") {
		item, ok := itemValue.(map[string]any)
		if !ok {
			continue
		}
		switch stringValue(item, "type") {
		case "message":
			for _, contentValue := range arrayValue(item, "content") {
				content, ok := contentValue.(map[string]any)
				if !ok {
					continue
				}
				if text := stringValue(content, "text"); text != "" {
					chunks = append(chunks, NeutralChunk{Kind: NeutralChunkText, Text: text})
				}
			}
		case "function_call":
			chunks = append(chunks, NeutralChunk{
				Kind:       NeutralChunkToolCall,
				ToolIndex:  index,
				ToolID:     firstStringValue([]string{"call_id", "id"}, item),
				ToolName:   stringValue(item, "name"),
				ArgsText:   stringValue(item, "arguments"),
				IsComplete: true,
			})
		}
	}

	usage := (*NeutralUsage)(nil)
	if usageMap, ok := mapValue(root, "usage"); ok {
		usage = responsesUsage(usageMap)
	}
	finish := "stop"
	chunks = append(chunks, NeutralChunk{Kind: NeutralChunkCompleted, FinishReason: &finish, Usage: usage})
	return chunks, nil
}

func responsesUsage(usage map[string]any) *NeutralUsage {
	result := &NeutralUsage{}
	if v, ok := int64Value(usage, "input_tokens"); ok {
		result.InputTokens = &v
	}
	if v, ok := int64Value(usage, "output_tokens"); ok {
		result.OutputTokens = &v
	}
	if v, ok := int64Value(usage, "total_tokens"); ok {
		result.TotalTokens = &v
	}
	if details, ok := mapValue(usage, "input_tokens_details"); ok {
		if v, ok := int64Value(details, "cached_tokens"); ok {
			result.CacheReadTokens = &v
		}
	}
	if details, ok := mapValue(usage, "output_tokens_details"); ok {
		if v, ok := int64Value(details, "reasoning_tokens"); ok {
			result.ReasoningTokens = &v
		}
	}
	return result
}

// ---------------------------------------------------------------------------
// 下游编码
// ---------------------------------------------------------------------------

// ResponsesStreamEncoder 把中立分片编码为 Responses 事件流。
type ResponsesStreamEncoder struct {
	id      string
	model   string
	created int64

	started      bool
	finished     bool
	textItemID   string
	textStarted  bool
	textBuffer   strings.Builder
	toolItems    map[int]*responsesToolItem
	finishReason *string
	usage        *NeutralUsage
}

type responsesToolItem struct {
	id        string
	name      string
	namespace string
	arguments strings.Builder
	done      bool
}

// NewResponsesStreamEncoder 创建 Responses 编码器。
func NewResponsesStreamEncoder(modelID string) *ResponsesStreamEncoder {
	return &ResponsesStreamEncoder{
		id:         fmt.Sprintf("resp_%d", time.Now().UnixNano()),
		model:      modelID,
		created:    time.Now().Unix(),
		textItemID: fmt.Sprintf("msg_%d", time.Now().UnixNano()),
		toolItems:  make(map[int]*responsesToolItem),
	}
}

// Encode 编码单个中立分片。
func (e *ResponsesStreamEncoder) Encode(chunk NeutralChunk) []string {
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
		frames := make([]string, 0, 2)
		if !e.textStarted {
			e.started = true
			e.textStarted = true
			frames = append(frames, e.eventFrame("response.output_item.added", map[string]any{
				"type":         "response.output_item.added",
				"output_index": 0,
				"item": map[string]any{
					"id":      e.textItemID,
					"type":    "message",
					"role":    "assistant",
					"content": []any{map[string]any{"type": "output_text", "text": ""}},
				},
			}))
		}
		e.textBuffer.WriteString(chunk.Text)
		frames = append(frames, e.eventFrame("response.output_text.delta", map[string]any{
			"type":          "response.output_text.delta",
			"output_index":  0,
			"content_index": 0,
			"delta":         chunk.Text,
		}))
		return frames

	case NeutralChunkToolCall:
		frames := make([]string, 0, 3)
		item, ok := e.toolItems[chunk.ToolIndex]
		if !ok {
			e.started = true
			name, namespace := splitNamespacedTool(chunk.ToolName, chunk.ToolNamespace)
			item = &responsesToolItem{id: chunk.ToolID, name: name, namespace: namespace}
			e.toolItems[chunk.ToolIndex] = item
			itemPayload := map[string]any{
				"id":        item.id,
				"type":      "function_call",
				"name":      item.name,
				"arguments": "",
			}
			if item.namespace != "" {
				itemPayload["namespace"] = item.namespace
			}
			frames = append(frames, e.eventFrame("response.output_item.added", map[string]any{
				"type":         "response.output_item.added",
				"output_index": chunk.ToolIndex,
				"item":         itemPayload,
			}))
		}
		if chunk.ArgsText != "" {
			item.arguments.WriteString(chunk.ArgsText)
			frames = append(frames, e.eventFrame("response.function_call_arguments.delta", map[string]any{
				"type":         "response.function_call_arguments.delta",
				"output_index": chunk.ToolIndex,
				"delta":        chunk.ArgsText,
			}))
		}
		if chunk.IsComplete && !item.done {
			item.done = true
			frames = append(frames, e.eventFrame("response.function_call_arguments.done", map[string]any{
				"type":         "response.function_call_arguments.done",
				"output_index": chunk.ToolIndex,
				"arguments":    item.arguments.String(),
			}))
			itemPayload := map[string]any{
				"id":        item.id,
				"type":      "function_call",
				"name":      item.name,
				"arguments": item.arguments.String(),
				"status":    "completed",
			}
			if item.namespace != "" {
				itemPayload["namespace"] = item.namespace
			}
			frames = append(frames, e.eventFrame("response.output_item.done", map[string]any{
				"type":         "response.output_item.done",
				"output_index": chunk.ToolIndex,
				"item":         itemPayload,
			}))
		}
		return frames

	case NeutralChunkCompleted:
		e.usage = e.usage.Merge(chunk.Usage)
		if chunk.FinishReason != nil {
			e.finishReason = chunk.FinishReason
		}
		return nil

	case NeutralChunkError:
		e.finished = true
		message := chunk.ErrMessage
		if message == "" {
			message = "上游响应异常"
		}
		return []string{e.eventFrame("error", map[string]any{
			"type": "error",
			"error": map[string]any{
				"message": message,
				"code":    chunk.ErrStatus,
			},
		})}
	}
	return nil
}

// Finish 结束流：收尾文本块并下发 response.completed。
func (e *ResponsesStreamEncoder) Finish() []string {
	if e.finished {
		return nil
	}
	frames := make([]string, 0, 3)

	if e.textStarted {
		full := e.textBuffer.String()
		frames = append(frames, e.eventFrame("response.output_text.done", map[string]any{
			"type":          "response.output_text.done",
			"output_index":  0,
			"content_index": 0,
			"text":          full,
		}))
		frames = append(frames, e.eventFrame("response.output_item.done", map[string]any{
			"type":         "response.output_item.done",
			"output_index": 0,
			"item": map[string]any{
				"id":      e.textItemID,
				"type":    "message",
				"role":    "assistant",
				"content": []any{map[string]any{"type": "output_text", "text": full}},
			},
		}))
	}

	usage := map[string]any{"input_tokens": 0, "output_tokens": 0, "total_tokens": 0}
	if e.usage != nil {
		if e.usage.InputTokens != nil {
			usage["input_tokens"] = *e.usage.InputTokens
		}
		if e.usage.OutputTokens != nil {
			usage["output_tokens"] = *e.usage.OutputTokens
		}
		if e.usage.TotalTokens != nil {
			usage["total_tokens"] = *e.usage.TotalTokens
		} else {
			usage["total_tokens"] = usage["input_tokens"].(int64) + usage["output_tokens"].(int64)
		}
	}
	frames = append(frames, e.eventFrame("response.completed", map[string]any{
		"type": "response.completed",
		"response": map[string]any{
			"id":     e.id,
			"status": "completed",
			"model":  e.model,
			"output": []any{},
			"usage":  usage,
		},
	}))
	e.finished = true
	return frames
}

// Usage 返回聚合后的用量。
func (e *ResponsesStreamEncoder) Usage() *NeutralUsage {
	return e.usage
}

// splitNamespacedTool 把 "ns__name" 扁平名拆回名称与命名空间
// （对齐 CMP：Responses 工具项携带独立 namespace 字段）。
func splitNamespacedTool(name, namespace string) (string, string) {
	if namespace != "" {
		return name, namespace
	}
	if idx := strings.Index(name, "__"); idx > 0 {
		return name[idx+2:], name[:idx]
	}
	return name, ""
}

func (e *ResponsesStreamEncoder) eventFrame(event string, payload map[string]any) string {
	raw, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return "event: " + event + "\ndata: " + string(raw) + "\n\n"
}
