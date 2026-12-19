package codec

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// 下游编码
// ---------------------------------------------------------------------------

// 收尾事件需要完整 item；超过此上限时发送错误，而不是无界缓存或伪造完整输出。
const maxResponsesBufferedText = 1 << 20

// ResponsesStreamEncoder 把中立分片编码为 Responses 事件流。
type ResponsesStreamEncoder struct {
	id      string
	model   string
	created int64

	started        bool
	finished       bool
	textItemID     string
	textStarted    bool
	textIndex      int
	textBuffer     strings.Builder
	reasoningID    string
	reasoningIndex int
	reasoningText  strings.Builder
	nextIndex      int
	bufferedBytes  int
	failure        error
	toolItems      map[int]*responsesToolItem
	finishReason   *string
	usage          *NeutralUsage
}

type responsesToolItem struct {
	id          string
	callID      string
	name        string
	namespace   string
	arguments   strings.Builder
	outputIndex int
	done        bool
}

// NewResponsesStreamEncoder 创建 Responses 编码器。
func NewResponsesStreamEncoder(modelID string) *ResponsesStreamEncoder {
	return &ResponsesStreamEncoder{
		id:          fmt.Sprintf("resp_%d", time.Now().UnixNano()),
		model:       modelID,
		created:     time.Now().Unix(),
		textItemID:  fmt.Sprintf("msg_%d", time.Now().UnixNano()),
		reasoningID: fmt.Sprintf("rs_%d", time.Now().UnixNano()),
		toolItems:   make(map[int]*responsesToolItem),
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
		return e.encodeTextDelta(chunk.Text)

	case NeutralChunkReasoning:
		return e.encodeReasoningDelta(chunk.Text)

	case NeutralChunkToolCall:
		return e.encodeToolCall(chunk)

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
		e.failure = fmt.Errorf("%s", message)
		return []string{formatSSEFrame("error", map[string]any{
			"type": "error",
			"error": map[string]any{
				"message": message,
				"code":    chunk.ErrStatus,
			},
		})}
	}
	return nil
}

func (e *ResponsesStreamEncoder) encodeTextDelta(text string) []string {
	if text == "" {
		return nil
	}
	if len(text) > maxResponsesBufferedText-e.bufferedBytes {
		return e.Encode(NeutralChunk{Kind: NeutralChunkError, ErrMessage: "Responses 输出文本超过缓冲上限", ErrStatus: 502})
	}
	frames := e.ensureStart()
	if !e.textStarted {
		e.textStarted = true
		e.textIndex = e.nextIndex
		e.nextIndex++
		frames = append(frames, formatSSEFrame("response.output_item.added", map[string]any{
			"type":         "response.output_item.added",
			"output_index": e.textIndex,
			"item": map[string]any{
				"id": e.textItemID, "type": "message", "status": "in_progress",
				"role": "assistant", "content": []any{},
			},
		}))
		frames = append(frames, formatSSEFrame("response.content_part.added", map[string]any{
			"type": "response.content_part.added", "item_id": e.textItemID,
			"output_index": e.textIndex, "content_index": 0,
			"part": map[string]any{"type": "output_text", "text": ""},
		}))
	}
	e.bufferedBytes += len(text)
	e.textBuffer.WriteString(text)
	frames = append(frames, formatSSEFrame("response.output_text.delta", map[string]any{
		"type":          "response.output_text.delta",
		"output_index":  e.textIndex,
		"content_index": 0,
		"delta":         text,
	}))
	return frames
}

func (e *ResponsesStreamEncoder) encodeReasoningDelta(text string) []string {
	if text == "" {
		return nil // 签名不能作为 Responses 可见思考文本回放。
	}
	if len(text) > maxResponsesBufferedText-e.bufferedBytes {
		return e.Encode(NeutralChunk{Kind: NeutralChunkError, ErrMessage: "Responses 思考文本超过缓冲上限", ErrStatus: 502})
	}
	frames := e.ensureStart()
	if e.reasoningText.Len() == 0 {
		e.reasoningIndex = e.nextIndex
		e.nextIndex++
		frames = append(frames, formatSSEFrame("response.output_item.added", map[string]any{
			"type": "response.output_item.added", "output_index": e.reasoningIndex,
			"item": map[string]any{"id": e.reasoningID, "type": "reasoning", "summary": []any{}},
		}))
		frames = append(frames, formatSSEFrame("response.reasoning_summary_part.added", map[string]any{
			"type": "response.reasoning_summary_part.added", "item_id": e.reasoningID,
			"output_index": e.reasoningIndex, "summary_index": 0,
			"part": map[string]any{"type": "summary_text", "text": ""},
		}))
	}
	e.bufferedBytes += len(text)
	e.reasoningText.WriteString(text)
	frames = append(frames, formatSSEFrame("response.reasoning_summary_text.delta", map[string]any{
		"type": "response.reasoning_summary_text.delta", "output_index": e.reasoningIndex,
		"item_id": e.reasoningID, "summary_index": 0, "delta": text,
	}))
	return frames
}

func (e *ResponsesStreamEncoder) ensureStart() []string {
	if e.started {
		return nil
	}
	e.started = true
	return []string{formatSSEFrame("response.created", map[string]any{
		"type": "response.created",
		"response": map[string]any{
			"id": e.id, "object": "response", "created_at": e.created,
			"model": e.model, "status": "in_progress", "output": []any{},
		},
	})}
}

// Finish 结束流：只发布已收到的完整 item 和真实用量。
func (e *ResponsesStreamEncoder) Finish() []string {
	if e.finished {
		return nil
	}
	frames := e.ensureStart()
	indexes := make([]int, 0, len(e.toolItems))
	for index := range e.toolItems {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)
	incomplete := e.finishReason != nil && !IsNormalNeutralFinishReason(e.finishReason)
	for _, index := range indexes {
		if !incomplete && !e.toolItems[index].done {
			frames = append(frames, e.Encode(NeutralChunk{Kind: NeutralChunkToolCall, ToolIndex: index, IsComplete: true})...)
			if e.finished {
				return frames
			}
		}
	}
	output := make([]any, e.nextIndex)
	frames = append(frames, e.finishTextAndReasoning(output)...)
	for _, item := range e.toolItems {
		status := "in_progress"
		if item.done {
			status = "completed"
		}
		output[item.outputIndex] = item.payload(status)
	}
	eventType, response := e.buildFinalResponsePayload(output)
	frames = append(frames, formatSSEFrame(eventType, map[string]any{
		"type": eventType, "response": response,
	}))
	e.finished = true
	return frames
}

func (e *ResponsesStreamEncoder) finishTextAndReasoning(output []any) []string {
	var frames []string
	if e.textStarted {
		full := e.textBuffer.String()
		item := map[string]any{
			"id": e.textItemID, "type": "message", "role": "assistant",
			"content": []any{map[string]any{"type": "output_text", "text": full}},
		}
		output[e.textIndex] = item
		frames = append(frames, formatSSEFrame("response.output_text.done", map[string]any{
			"type": "response.output_text.done", "output_index": e.textIndex,
			"content_index": 0, "text": full,
		}))
		frames = append(frames, formatSSEFrame("response.content_part.done", map[string]any{
			"type": "response.content_part.done", "item_id": e.textItemID,
			"output_index": e.textIndex, "content_index": 0,
			"part": map[string]any{"type": "output_text", "text": full},
		}))
		frames = append(frames, formatSSEFrame("response.output_item.done", map[string]any{
			"type": "response.output_item.done", "output_index": e.textIndex, "item": item,
		}))
	}
	if e.reasoningText.Len() > 0 {
		full := e.reasoningText.String()
		item := map[string]any{
			"id": e.reasoningID, "type": "reasoning",
			"summary": []any{map[string]any{"type": "summary_text", "text": full}},
		}
		output[e.reasoningIndex] = item
		frames = append(frames, formatSSEFrame("response.reasoning_summary_text.done", map[string]any{
			"type": "response.reasoning_summary_text.done", "output_index": e.reasoningIndex,
			"item_id": e.reasoningID, "summary_index": 0, "text": full,
		}))
		frames = append(frames, formatSSEFrame("response.reasoning_summary_part.done", map[string]any{
			"type": "response.reasoning_summary_part.done", "item_id": e.reasoningID,
			"output_index": e.reasoningIndex, "summary_index": 0,
			"part": map[string]any{"type": "summary_text", "text": full},
		}))
		frames = append(frames, formatSSEFrame("response.output_item.done", map[string]any{
			"type": "response.output_item.done", "output_index": e.reasoningIndex, "item": item,
		}))
	}
	return frames
}

func (e *ResponsesStreamEncoder) buildFinalResponsePayload(output []any) (string, map[string]any) {
	eventType := "response.completed"
	response := map[string]any{"id": e.id, "status": "completed", "model": e.model, "output": output}
	if e.finishReason != nil && !IsNormalNeutralFinishReason(e.finishReason) {
		eventType = "response.incomplete"
		response["status"] = "incomplete"
		reason := "unknown"
		switch NeutralFinishReason(e.finishReason) {
		case "MAX_TOKENS":
			reason = "max_output_tokens"
		case "SAFETY":
			reason = "content_filter"
		}
		response["incomplete_details"] = map[string]any{"reason": reason}
	}
	if usage := e.buildFinalUsagePayload(); len(usage) > 0 {
		response["usage"] = usage
	}
	return eventType, response
}

func (e *ResponsesStreamEncoder) buildFinalUsagePayload() map[string]any {
	if e.usage == nil {
		return nil
	}
	usage := map[string]any{}
	if e.usage.InputTokens != nil {
		usage["input_tokens"] = inclusiveInputTokens(e.usage)
	}
	if e.usage.OutputTokens != nil {
		usage["output_tokens"] = inclusiveOutputTokens(e.usage)
	}
	if e.usage.TotalTokens != nil {
		usage["total_tokens"] = *e.usage.TotalTokens
	}
	if e.usage.CacheReadTokens != nil {
		usage["input_tokens_details"] = map[string]any{"cached_tokens": *e.usage.CacheReadTokens}
	}
	if e.usage.ReasoningTokens != nil {
		usage["output_tokens_details"] = map[string]any{"reasoning_tokens": *e.usage.ReasoningTokens}
	}
	return usage
}

// Failure 返回编码过程中不能以成功事件收尾的错误。
func (e *ResponsesStreamEncoder) Failure() error { return e.failure }

// Usage 返回聚合后的用量。
func (e *ResponsesStreamEncoder) Usage() *NeutralUsage {
	return e.usage
}

// splitNamespacedTool 把 "ns__name" 扁平名拆回名称与命名空间。
func splitNamespacedTool(name, namespace string) (string, string) {
	if namespace != "" {
		return name, namespace
	}
	if idx := strings.Index(name, "__"); idx > 0 {
		return name[idx+2:], name[:idx]
	}
	return name, ""
}

func (e *ResponsesStreamEncoder) encodeToolCall(chunk NeutralChunk) []string {
	frames := e.ensureStart()
	item, ok := e.toolItems[chunk.ToolIndex]
	if !ok {
		if len(e.toolItems) >= maxResponseItems || len(chunk.ToolID)+len(chunk.ToolName)+len(chunk.ToolNamespace) > maxResponsesBufferedText-e.bufferedBytes {
			return e.Encode(NeutralChunk{Kind: NeutralChunkError, ErrMessage: "Responses 工具调用超过缓冲上限", ErrStatus: 502})
		}
		e.bufferedBytes += len(chunk.ToolID) + len(chunk.ToolName) + len(chunk.ToolNamespace)
		name, namespace := splitNamespacedTool(chunk.ToolName, chunk.ToolNamespace)
		callID := chunk.ToolID
		if callID == "" {
			callID = fmt.Sprintf("call_%d_%d", time.Now().UnixNano(), chunk.ToolIndex)
		}
		item = &responsesToolItem{
			id:     fmt.Sprintf("fc_%d_%d", time.Now().UnixNano(), chunk.ToolIndex),
			callID: callID, name: name, namespace: namespace, outputIndex: e.nextIndex,
		}
		e.nextIndex++
		e.toolItems[chunk.ToolIndex] = item
		itemPayload := item.payload("in_progress")
		frames = append(frames, formatSSEFrame("response.output_item.added", map[string]any{
			"type":         "response.output_item.added",
			"output_index": item.outputIndex,
			"item":         itemPayload,
		}))
	}
	if item.done {
		return frames
	}
	if len(chunk.ArgsText) > maxResponsesBufferedText-e.bufferedBytes {
		return append(frames, e.Encode(NeutralChunk{Kind: NeutralChunkError, ErrMessage: "Responses 工具参数超过缓冲上限", ErrStatus: 502})...)
	}
	if chunk.ArgsText != "" {
		e.bufferedBytes += len(chunk.ArgsText)
		item.arguments.WriteString(chunk.ArgsText)
		frames = append(frames, formatSSEFrame("response.function_call_arguments.delta", map[string]any{
			"type":         "response.function_call_arguments.delta",
			"output_index": item.outputIndex,
			"item_id":      item.id,
			"delta":        chunk.ArgsText,
		}))
	}
	if chunk.IsComplete && !item.done {
		if item.arguments.Len() == 0 {
			item.arguments.WriteString("{}")
		}
		var arguments map[string]any
		if err := json.Unmarshal([]byte(item.arguments.String()), &arguments); err != nil || arguments == nil {
			return append(frames, e.Encode(NeutralChunk{Kind: NeutralChunkError, ErrMessage: "Responses 工具调用参数不是完整 JSON 对象", ErrStatus: 502})...)
		}
		item.done = true
		frames = append(frames, formatSSEFrame("response.function_call_arguments.done", map[string]any{
			"type":         "response.function_call_arguments.done",
			"output_index": item.outputIndex,
			"item_id":      item.id,
			"call_id":      item.callID,
			"arguments":    item.arguments.String(),
		}))
		itemPayload := item.payload("completed")
		frames = append(frames, formatSSEFrame("response.output_item.done", map[string]any{
			"type":         "response.output_item.done",
			"output_index": item.outputIndex,
			"item":         itemPayload,
		}))
	}
	return frames
}

func (item *responsesToolItem) payload(status string) map[string]any {
	payload := map[string]any{"id": item.id, "call_id": item.callID, "type": "function_call", "name": item.name, "arguments": item.arguments.String(), "status": status}
	if item.namespace != "" {
		payload["namespace"] = item.namespace
	}
	return payload
}
