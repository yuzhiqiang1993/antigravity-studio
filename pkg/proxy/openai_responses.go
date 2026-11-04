package proxy

import (
	"encoding/json"
	"fmt"
	"sort"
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
	toolDeltas    map[int]bool
	reasoningSeen map[string]bool
	nextToolIndex int
	usage         *NeutralUsage
}

// NewResponsesStreamDecoder 创建解码器。
func NewResponsesStreamDecoder() *ResponsesStreamDecoder {
	return &ResponsesStreamDecoder{
		toolItems: make(map[string]int), toolDeltas: make(map[int]bool), reasoningSeen: make(map[string]bool),
	}
}

// Decode 解析单个 SSE data 负载。
func (d *ResponsesStreamDecoder) Decode(data []byte) ([]NeutralChunk, error) {
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("Responses 分片不是合法 JSON: %w", err)
	}
	if len(d.toolItems) > 1024 || len(d.reasoningSeen) > 1024 {
		return nil, fmt.Errorf("Responses 流中未收尾的工具或思考分段过多")
	}
	if _, ok := root["choices"].([]any); ok {
		return nil, fmt.Errorf("Responses 协议形状不匹配: 收到 Chat Completions choices")
	}
	eventType := stringValue(root, "type")
	if _, hasType := root["type"]; !hasType {
		if _, ok := mapValue(root, "error"); ok {
			eventType = "error"
		}
	}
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

	case "response.reasoning_text.delta", "response.reasoning_summary_text.delta":
		if text := stringValue(root, "delta"); text != "" {
			d.reasoningSeen[responsesReasoningKey(root, eventType)] = true
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoning, Text: text})
		}

	case "response.reasoning_text.done", "response.reasoning_summary_text.done":
		key := responsesReasoningKey(root, eventType)
		if !d.reasoningSeen[key] {
			if text := stringValue(root, "text"); text != "" {
				d.reasoningSeen[key] = true
				chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoning, Text: text})
			}
		}

	case "response.function_call_arguments.delta":
		itemID := stringValue(root, "item_id")
		index, ok := d.toolItems[itemID]
		if !ok {
			index = d.nextToolIndex
			d.nextToolIndex++
			d.toolItems[itemID] = index
		}
		if delta := stringValue(root, "delta"); delta != "" {
			d.toolDeltas[index] = true
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkToolCall, ToolIndex: index, ArgsText: delta})
		}

	case "response.function_call_arguments.done":
		itemID := stringValue(root, "item_id")
		index, ok := d.toolItems[itemID]
		if !ok {
			index = d.nextToolIndex
			d.nextToolIndex++
			d.toolItems[itemID] = index
		}
		if !d.toolDeltas[index] {
			if args := stringValue(root, "arguments"); args != "" {
				d.toolDeltas[index] = true
				chunks = append(chunks, NeutralChunk{Kind: NeutralChunkToolCall, ToolIndex: index, ArgsText: args})
			}
		}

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
			args := ""
			if !d.toolDeltas[index] {
				args = stringValue(item, "arguments")
			}
			chunks = append(chunks, NeutralChunk{
				Kind: NeutralChunkToolCall, ToolIndex: index,
				ToolID:   firstStringValue([]string{"call_id", "id"}, item),
				ToolName: stringValue(item, "name"), ArgsText: args, IsComplete: true,
			})
			delete(d.toolDeltas, index)
			delete(d.toolItems, itemID)
		} else if item != nil && stringValue(item, "type") == "reasoning" {
			base := responsesReasoningBase(root)
			for _, part := range responsesReasoningParts(item) {
				key := fmt.Sprintf("%s:%s:%d", base, part.kind, part.index)
				if !d.reasoningSeen[key] {
					chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoning, Text: part.text})
				}
			}
			for key := range d.reasoningSeen {
				if strings.HasPrefix(key, base+":") {
					delete(d.reasoningSeen, key)
				}
			}
		}

	case "response.completed", "response.done":
		if response, ok := mapValue(root, "response"); ok {
			if status := stringValue(response, "status"); status != "" && status != "completed" {
				return []NeutralChunk{{Kind: NeutralChunkError, ErrMessage: "Responses 上游响应状态: " + status, ErrStatus: 502}}, nil
			}
			if usage, ok := mapValue(response, "usage"); ok {
				d.usage = d.usage.Merge(responsesUsage(usage))
			}
		}
		finish := "stop"
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkCompleted, FinishReason: &finish, Usage: d.usage})

	case "response.failed", "response.incomplete", "error":
		message := "Responses 上游错误"
		status := 502
		if eventType == "response.incomplete" {
			message = "Responses 上游响应不完整"
		}
		if response, ok := mapValue(root, "response"); ok {
			if details, ok := mapValue(response, "incomplete_details"); ok && stringValue(details, "reason") != "" {
				message += ": " + stringValue(details, "reason")
			}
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

// responsesReasoningBase 用 output_index 关联 delta/done/item；没有索引时使用 item_id。
func responsesReasoningBase(root map[string]any) string {
	if index, ok := intValue(root, "output_index"); ok {
		return fmt.Sprintf("index:%d", index)
	}
	if item, ok := mapValue(root, "item"); ok {
		return "id:" + stringValue(item, "id")
	}
	return "id:" + stringValue(root, "item_id")
}

func responsesReasoningKey(root map[string]any, eventType string) string {
	kind := "reasoning_text"
	indexField := "content_index"
	if strings.Contains(eventType, "reasoning_summary_text") {
		kind, indexField = "summary_text", "summary_index"
	}
	index, _ := intValue(root, indexField)
	return fmt.Sprintf("%s:%s:%d", responsesReasoningBase(root), kind, index)
}

type responsesReasoningPart struct {
	kind  string
	index int
	text  string
}

func responsesReasoningParts(item map[string]any) []responsesReasoningPart {
	for _, field := range []string{"content", "summary"} {
		var parts []responsesReasoningPart
		for index, value := range arrayValue(item, field) {
			part, ok := value.(map[string]any)
			if !ok {
				continue
			}
			kind := stringValue(part, "type")
			if kind == "summary_text" || kind == "reasoning_text" {
				if text := stringValue(part, "text"); text != "" {
					parts = append(parts, responsesReasoningPart{kind: kind, index: index, text: text})
				}
			}
		}
		if len(parts) > 0 {
			return parts
		}
	}
	return nil
}

func responsesReasoningTexts(item map[string]any) []string {
	var texts []string
	for _, part := range responsesReasoningParts(item) {
		texts = append(texts, part.text)
	}
	return texts
}

// DecodeResponsesResponse 解析 Responses 非流式响应体。
func DecodeResponsesResponse(data []byte) ([]NeutralChunk, error) {
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("Responses 响应不是合法 JSON: %w", err)
	}
	if status := stringValue(root, "status"); status != "" && status != "completed" {
		message := "Responses 响应状态: " + status
		if details, ok := mapValue(root, "incomplete_details"); ok && stringValue(details, "reason") != "" {
			message += ": " + stringValue(details, "reason")
		}
		if errObj, ok := mapValue(root, "error"); ok && stringValue(errObj, "message") != "" {
			message += ": " + stringValue(errObj, "message")
		}
		return nil, fmt.Errorf("Responses 上游未正常完成: %s", message)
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
		case "reasoning":
			for _, text := range responsesReasoningTexts(item) {
				chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoning, Text: text})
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
		if chunk.Text == "" {
			return nil
		}
		if len(chunk.Text) > maxResponsesBufferedText-e.bufferedBytes {
			return e.Encode(NeutralChunk{Kind: NeutralChunkError, ErrMessage: "Responses 输出文本超过缓冲上限", ErrStatus: 502})
		}
		frames := e.ensureStart()
		if !e.textStarted {
			e.textStarted = true
			e.textIndex = e.nextIndex
			e.nextIndex++
			frames = append(frames, e.eventFrame("response.output_item.added", map[string]any{
				"type":         "response.output_item.added",
				"output_index": e.textIndex,
				"item": map[string]any{
					"id": e.textItemID, "type": "message", "status": "in_progress",
					"role": "assistant", "content": []any{},
				},
			}))
			frames = append(frames, e.eventFrame("response.content_part.added", map[string]any{
				"type": "response.content_part.added", "item_id": e.textItemID,
				"output_index": e.textIndex, "content_index": 0,
				"part": map[string]any{"type": "output_text", "text": ""},
			}))
		}
		e.bufferedBytes += len(chunk.Text)
		e.textBuffer.WriteString(chunk.Text)
		frames = append(frames, e.eventFrame("response.output_text.delta", map[string]any{
			"type":          "response.output_text.delta",
			"output_index":  e.textIndex,
			"content_index": 0,
			"delta":         chunk.Text,
		}))
		return frames

	case NeutralChunkReasoning:
		if chunk.Text == "" {
			return nil // 签名不能作为 Responses 可见思考文本回放。
		}
		if len(chunk.Text) > maxResponsesBufferedText-e.bufferedBytes {
			return e.Encode(NeutralChunk{Kind: NeutralChunkError, ErrMessage: "Responses 思考文本超过缓冲上限", ErrStatus: 502})
		}
		frames := e.ensureStart()
		if e.reasoningText.Len() == 0 {
			e.reasoningIndex = e.nextIndex
			e.nextIndex++
			frames = append(frames, e.eventFrame("response.output_item.added", map[string]any{
				"type": "response.output_item.added", "output_index": e.reasoningIndex,
				"item": map[string]any{"id": e.reasoningID, "type": "reasoning", "summary": []any{}},
			}))
			frames = append(frames, e.eventFrame("response.reasoning_summary_part.added", map[string]any{
				"type": "response.reasoning_summary_part.added", "item_id": e.reasoningID,
				"output_index": e.reasoningIndex, "summary_index": 0,
				"part": map[string]any{"type": "summary_text", "text": ""},
			}))
		}
		e.bufferedBytes += len(chunk.Text)
		e.reasoningText.WriteString(chunk.Text)
		frames = append(frames, e.eventFrame("response.reasoning_summary_text.delta", map[string]any{
			"type": "response.reasoning_summary_text.delta", "output_index": e.reasoningIndex,
			"item_id": e.reasoningID, "summary_index": 0, "delta": chunk.Text,
		}))
		return frames

	case NeutralChunkToolCall:
		frames := e.ensureStart()
		item, ok := e.toolItems[chunk.ToolIndex]
		if !ok {
			if len(e.toolItems) >= 1024 || len(chunk.ToolID)+len(chunk.ToolName)+len(chunk.ToolNamespace) > maxResponsesBufferedText-e.bufferedBytes {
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
			itemPayload := map[string]any{
				"id":        item.id,
				"call_id":   item.callID,
				"type":      "function_call",
				"name":      item.name,
				"status":    "in_progress",
				"arguments": "",
			}
			if item.namespace != "" {
				itemPayload["namespace"] = item.namespace
			}
			frames = append(frames, e.eventFrame("response.output_item.added", map[string]any{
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
			frames = append(frames, e.eventFrame("response.function_call_arguments.delta", map[string]any{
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
			frames = append(frames, e.eventFrame("response.function_call_arguments.done", map[string]any{
				"type":         "response.function_call_arguments.done",
				"output_index": item.outputIndex,
				"item_id":      item.id,
				"call_id":      item.callID,
				"arguments":    item.arguments.String(),
			}))
			itemPayload := map[string]any{
				"id":        item.id,
				"call_id":   item.callID,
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
				"output_index": item.outputIndex,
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
		e.failure = fmt.Errorf("%s", message)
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

func (e *ResponsesStreamEncoder) ensureStart() []string {
	if e.started {
		return nil
	}
	e.started = true
	return []string{e.eventFrame("response.created", map[string]any{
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
	if e.textStarted {
		full := e.textBuffer.String()
		item := map[string]any{
			"id": e.textItemID, "type": "message", "role": "assistant",
			"content": []any{map[string]any{"type": "output_text", "text": full}},
		}
		output[e.textIndex] = item
		frames = append(frames, e.eventFrame("response.output_text.done", map[string]any{
			"type": "response.output_text.done", "output_index": e.textIndex,
			"content_index": 0, "text": full,
		}))
		frames = append(frames, e.eventFrame("response.content_part.done", map[string]any{
			"type": "response.content_part.done", "item_id": e.textItemID,
			"output_index": e.textIndex, "content_index": 0,
			"part": map[string]any{"type": "output_text", "text": full},
		}))
		frames = append(frames, e.eventFrame("response.output_item.done", map[string]any{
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
		frames = append(frames, e.eventFrame("response.reasoning_summary_text.done", map[string]any{
			"type": "response.reasoning_summary_text.done", "output_index": e.reasoningIndex,
			"item_id": e.reasoningID, "summary_index": 0, "text": full,
		}))
		frames = append(frames, e.eventFrame("response.reasoning_summary_part.done", map[string]any{
			"type": "response.reasoning_summary_part.done", "item_id": e.reasoningID,
			"output_index": e.reasoningIndex, "summary_index": 0,
			"part": map[string]any{"type": "summary_text", "text": full},
		}))
		frames = append(frames, e.eventFrame("response.output_item.done", map[string]any{
			"type": "response.output_item.done", "output_index": e.reasoningIndex, "item": item,
		}))
	}
	for _, item := range e.toolItems {
		status := "in_progress"
		if item.done {
			status = "completed"
		}
		payload := map[string]any{
			"id": item.id, "call_id": item.callID, "type": "function_call", "name": item.name,
			"arguments": item.arguments.String(), "status": status,
		}
		if item.namespace != "" {
			payload["namespace"] = item.namespace
		}
		output[item.outputIndex] = payload
	}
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
	if e.usage != nil {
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
		if len(usage) > 0 {
			response["usage"] = usage
		}
	}
	frames = append(frames, e.eventFrame(eventType, map[string]any{
		"type": eventType, "response": response,
	}))
	e.finished = true
	return frames
}

// Failure 返回编码过程中不能以成功事件收尾的错误。
func (e *ResponsesStreamEncoder) Failure() error { return e.failure }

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
