package codec

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"hash"
	"strings"
)

// OpenAI Responses 上游响应解码。

// ResponsesStreamDecoder Responses SSE 有状态解码器。
type ResponsesStreamDecoder struct {
	tools         []*responsesStreamTool
	toolItems     map[responsesToolKey]*responsesStreamTool
	toolBytes     int
	responseID    string
	sawModel      bool
	reasoningSeen map[string]bool
	textSeen      map[string]bool
	anonymousText map[string]hash.Hash
	stateSeen     map[string]bool
	usage         *NeutralUsage
}

// NewResponsesStreamDecoder 创建解码器。
func NewResponsesStreamDecoder() *ResponsesStreamDecoder {
	return &ResponsesStreamDecoder{
		toolItems:     make(map[responsesToolKey]*responsesStreamTool),
		reasoningSeen: make(map[string]bool),
		textSeen:      make(map[string]bool),
		anonymousText: make(map[string]hash.Hash),
		stateSeen:     make(map[string]bool),
	}
}

// Decode 解析单个 SSE data 负载。
func (d *ResponsesStreamDecoder) Decode(data []byte) ([]NeutralChunk, error) {
	root, err := unmarshalJSONObject(data, "Responses 分片不是合法 JSON")
	if err != nil {
		return nil, err
	}
	if len(d.reasoningSeen) > 1024 || len(d.textSeen) > 2048 || len(d.anonymousText) > 1024 || len(d.stateSeen) > 1024 {
		return nil, fmt.Errorf("Responses 流中的文本或思考分段过多")
	}
	if _, ok := root["choices"].([]any); ok {
		return nil, fmt.Errorf("Responses 协议形状不匹配: 收到 Chat Completions choices")
	}
	eventType := stringValue(root, "type")
	if _, ok := mapValue(root, "error"); ok {
		eventType = "error"
	}
	chunks := make([]NeutralChunk, 0, 3)

	switch eventType {
	case "response.created", "response.in_progress":
		if response, ok := mapValue(root, "response"); ok {
			modelID := stringValue(response, "model")
			respID := stringValue(response, "id")
			if err := d.checkResponseID(respID); err != nil {
				return nil, err
			}
			if modelID != "" {
				d.sawModel = true
			}
			if modelID != "" || respID != "" {
				chunks = append(chunks, NeutralChunk{Kind: NeutralChunkMetadata, ModelID: modelID, ResponseID: respID})
			}
		}

	case "response.output_item.added", "response.output_item.done":
		item, _ := mapValue(root, "item")
		if stringValue(item, "type") == "function_call" {
			return d.decodeToolEvent(root, item, eventType)
		}
		if eventType == "response.output_item.done" {
			chunks = d.appendFinishedReasoning(chunks, root, item)
		}

	case "response.output_text.delta", "response.refusal.delta", "response.output_text.done", "response.refusal.done":
		kind := strings.Split(eventType, ".")[1]
		delta := strings.HasSuffix(eventType, ".delta")
		field := "text"
		if delta {
			field = "delta"
		} else if kind == "refusal" {
			field = "refusal"
		}
		outIdx, ok := intValue(root, "output_index")
		if !ok {
			outIdx = -1
		}
		partIdx, _ := intValue(root, "content_index")
		chunks = d.appendTextPart(chunks, stringValue(root, "item_id"), outIdx, partIdx, kind, stringValue(root, field), delta)

	case "response.reasoning_text.delta", "response.reasoning_summary_text.delta",
		"response.reasoning_text.done", "response.reasoning_summary_text.done":
		chunks = d.decodeReasoningEvent(chunks, root, eventType)

	case "response.function_call_arguments.delta", "response.function_call_arguments.done":
		return d.decodeToolEvent(root, nil, eventType)

	case "response.completed", "response.done":
		return d.decodeCompleted(root)

	case "response.failed", "response.incomplete", "error":
		chunks = append(chunks, responsesErrorChunk(root, eventType))
	}

	return chunks, nil
}

func (d *ResponsesStreamDecoder) decodeCompleted(root map[string]any) ([]NeutralChunk, error) {
	response, ok := mapValue(root, "response")
	if !ok && root["response"] != nil {
		return nil, fmt.Errorf("Responses 终帧的 response 不是对象")
	}
	if status := response["status"]; status != nil && status != "" && status != "completed" {
		if status, ok := status.(string); ok {
			return []NeutralChunk{{Kind: NeutralChunkError, ErrMessage: "Responses 上游响应状态: " + status, ErrStatus: 502}}, nil
		}
		return nil, fmt.Errorf("Responses 终帧的 status 不是字符串")
	}
	if response["error"] != nil || response["incomplete_details"] != nil {
		return []NeutralChunk{responsesErrorChunk(root, "response.incomplete")}, nil
	}
	respID, modelID := stringValue(response, "id"), stringValue(response, "model")
	previousID := d.responseID
	if err := d.checkResponseID(respID); err != nil {
		return nil, err
	}
	var chunks []NeutralChunk
	if (previousID == "" && respID != "") || (!d.sawModel && modelID != "") {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkMetadata, ModelID: modelID, ResponseID: respID})
	}
	chunks, err := d.appendCompletedSnapshotItems(chunks, response)
	if err != nil {
		return nil, err
	}
	for _, tool := range d.tools {
		if tool.completed {
			continue
		}
		// 兼容省略 output 的终帧，但仍需验证此前收到的完整参数。
		if response["output"] != nil || tool.args.Len() == 0 {
			return nil, fmt.Errorf("Responses 终帧缺少未完成的工具调用")
		}
		chunk, err := d.finishTool(tool, nil)
		if err != nil {
			return nil, err
		}
		chunks = append(chunks, chunk...)
	}
	if usage, ok := mapValue(response, "usage"); ok {
		d.usage = d.usage.Merge(responsesUsage(usage))
	}
	finish := "stop"
	if len(d.tools) > 0 {
		finish = "tool_calls"
	}
	return append(chunks, NeutralChunk{Kind: NeutralChunkCompleted, FinishReason: &finish, Usage: d.usage}), nil
}

func (d *ResponsesStreamDecoder) checkResponseID(id string) error {
	if id == "" {
		return nil
	}
	if d.responseID != "" && d.responseID != id {
		return fmt.Errorf("Responses 流中的响应 ID 不一致")
	}
	d.responseID = id
	return nil
}

func (d *ResponsesStreamDecoder) decodeReasoningEvent(chunks []NeutralChunk, root map[string]any, eventType string) []NeutralChunk {
	switch eventType {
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
	}
	return chunks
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
	root, err := unmarshalJSONObject(data, "Responses 响应不是合法 JSON")
	if err != nil {
		return nil, err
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
	if modelID, respID := stringValue(root, "model"), stringValue(root, "id"); modelID != "" || respID != "" {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkMetadata, ModelID: modelID, ResponseID: respID})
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
				if text := responsesMessagePartText(content); text != "" {
					chunks = append(chunks, NeutralChunk{Kind: NeutralChunkText, Text: text})
				}
			}
		case "reasoning":
			if stringValue(item, "encrypted_content") != "" {
				chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoningState, RawItem: cloneJSONObject(item)})
			}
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

func (d *ResponsesStreamDecoder) appendFinishedReasoning(chunks []NeutralChunk, root, item map[string]any) []NeutralChunk {
	if stringValue(item, "type") == "reasoning" {
		if stateKey := responsesStateKey(root, item); stringValue(item, "encrypted_content") != "" && (d.stateSeen == nil || !d.stateSeen[stateKey]) {
			if d.stateSeen != nil {
				d.stateSeen[stateKey] = true
			}
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoningState, RawItem: cloneJSONObject(item)})
		}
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
	return chunks
}

func (d *ResponsesStreamDecoder) appendCompletedSnapshotItems(chunks []NeutralChunk, response map[string]any) ([]NeutralChunk, error) {
	output, ok := response["output"].([]any)
	if !ok && response["output"] != nil {
		return nil, fmt.Errorf("Responses 终帧的 output 不是数组")
	}
	for outIdx, itemVal := range output {
		item, ok := itemVal.(map[string]any)
		if !ok {
			continue
		}
		switch stringValue(item, "type") {
		case "reasoning":
			if stringValue(item, "encrypted_content") == "" {
				continue
			}
			stateKey := fmt.Sprintf("idx:%d", outIdx)
			if id := stringValue(item, "id"); id != "" {
				stateKey = "id:" + id
			}
			if d.stateSeen == nil || !d.stateSeen[stateKey] {
				if d.stateSeen != nil {
					d.stateSeen[stateKey] = true
				}
				chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoningState, RawItem: cloneJSONObject(item)})
			}
		case "function_call":
			tool, err := d.findTool(stringValue(item, "id"), stringValue(item, "call_id"), stringValue(item, "name"), outIdx)
			if err != nil {
				return nil, err
			}
			completed, err := d.finishTool(tool, item)
			if err != nil {
				return nil, err
			}
			chunks = append(chunks, completed...)
		case "message":
			itemID := stringValue(item, "id")
			for partIdx, partVal := range arrayValue(item, "content") {
				part, ok := partVal.(map[string]any)
				if !ok {
					continue
				}
				chunks = d.appendTextPart(chunks, itemID, outIdx, partIdx, stringValue(part, "type"), responsesMessagePartText(part), false)
			}
		}
	}
	return chunks, nil
}

// 少数兼容端点不发 item_id 或 output_index。只保存这类增量的滚动摘要，
// 完成快照按实际内容认领，避免吞掉位置相同的其他消息或缓存整段文本。
func (d *ResponsesStreamDecoder) appendTextPart(chunks []NeutralChunk, itemID string, outIdx, partIdx int, kind, text string, delta bool) []NeutralChunk {
	if text == "" {
		return chunks
	}
	partKey := fmt.Sprintf("%d:%s", partIdx, kind)
	indexKey, idKey := fmt.Sprintf("idx:%d:%s", outIdx, partKey), "id:"+itemID+":"+partKey
	seen := (outIdx >= 0 && d.textSeen[indexKey]) || (itemID != "" && d.textSeen[idKey])
	anonymous := itemID == "" && outIdx < 0
	if !delta {
		if pending := d.anonymousText[partKey]; pending != nil {
			digest := sha256.Sum256([]byte(text))
			if bytes.Equal(pending.Sum(nil), digest[:]) {
				seen = true
				if !anonymous {
					delete(d.anonymousText, partKey)
				}
			}
		}
	}
	if outIdx >= 0 {
		d.textSeen[indexKey] = true
	}
	if itemID != "" {
		d.textSeen[idKey] = true
	}
	if !delta && seen {
		return chunks
	}
	if anonymous {
		if !delta || d.anonymousText[partKey] == nil {
			d.anonymousText[partKey] = sha256.New()
		}
		_, _ = d.anonymousText[partKey].Write([]byte(text))
	}
	return append(chunks, NeutralChunk{Kind: NeutralChunkText, Text: text})
}

func responsesStateKey(root, item map[string]any) string {
	if id := stringValue(item, "id"); id != "" {
		return "id:" + id
	}
	if outIdx, ok := intValue(root, "output_index"); ok {
		return fmt.Sprintf("idx:%d", outIdx)
	}
	return "id:" + stringValue(root, "item_id")
}

func responsesMessagePartText(part map[string]any) string {
	if stringValue(part, "type") == "refusal" {
		return stringValue(part, "refusal")
	}
	return stringValue(part, "text")
}

func responsesErrorChunk(root map[string]any, eventType string) NeutralChunk {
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
	return NeutralChunk{Kind: NeutralChunkError, ErrMessage: message, ErrStatus: status}
}
