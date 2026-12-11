package codec

import (
	"fmt"
	"strconv"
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
	reasoningSeen  map[string]bool
	reasoningParts []*responsesTextPart
	textParts      map[string]*responsesTextPart
	textPartList   []*responsesTextPart
	anonymousText map[string]*responsesTextPart
	stateSeen     map[string]bool
	itemToIndex   map[string]int
	indexToItem   map[int]string
	usage         *NeutralUsage
}

// NewResponsesStreamDecoder 创建解码器。
func NewResponsesStreamDecoder() *ResponsesStreamDecoder {
	return &ResponsesStreamDecoder{
		toolItems:     make(map[responsesToolKey]*responsesStreamTool),
		reasoningSeen: make(map[string]bool),
		textParts:     make(map[string]*responsesTextPart),
		anonymousText: make(map[string]*responsesTextPart),
		stateSeen:     make(map[string]bool),
		itemToIndex:   make(map[string]int),
		indexToItem:   make(map[int]string),
	}
}

// Decode 解析单个 SSE data 负载。
func (d *ResponsesStreamDecoder) Decode(data []byte) ([]NeutralChunk, error) {
	root, err := unmarshalJSONObject(data, "Responses 分片不是合法 JSON")
	if err != nil {
		return nil, err
	}
	if len(d.reasoningSeen) > 2048 || len(d.reasoningParts) > 1024 || len(d.textParts) > 2048 || len(d.anonymousText) > 1024 ||
		len(d.stateSeen) > 2048 || len(d.itemToIndex) > 1024 {
		return nil, fmt.Errorf("Responses 流中的文本或思考分段过多")
	}
	if _, ok := root["choices"].([]any); ok {
		return nil, fmt.Errorf("Responses 协议形状不匹配: 收到 Chat Completions choices")
	}
	eventType := stringValue(root, "type")
	if root["error"] != nil {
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
		outIdx, ok := intValue(root, "output_index")
		if !ok {
			outIdx = -1
		}
		itemID := stringValue(item, "id")
		if itemID == "" {
			itemID = stringValue(root, "item_id")
		}
		itemID, outIdx = d.resolveItemIndex(itemID, outIdx)
		if eventType == "response.output_item.done" {
			if stringValue(item, "type") == "message" {
				return d.appendMessageText(chunks, item, itemID, outIdx, false), nil
			}
			chunks = d.appendReasoningItem(chunks, item, itemID, outIdx, false)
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
		chunks = d.appendTextPart(chunks, stringValue(root, "item_id"), outIdx, partIdx, kind, stringValue(root, field), delta, false)

	case "response.reasoning_text.delta", "response.reasoning_summary_text.delta",
		"response.reasoning_text.done", "response.reasoning_summary_text.done":
		chunks = d.decodeReasoningEvent(chunks, root, eventType)

	case "response.function_call_arguments.delta", "response.function_call_arguments.done":
		return d.decodeToolEvent(root, nil, eventType)

	case "response.completed", "response.done", "response.incomplete":
		return d.decodeTerminal(root, eventType)

	case "response.failed", "error":
		chunks = append(chunks, responsesErrorChunk(root, eventType))
	}

	return chunks, nil
}

func (d *ResponsesStreamDecoder) decodeTerminal(root map[string]any, eventType string) ([]NeutralChunk, error) {
	response, ok := mapValue(root, "response")
	if !ok && root["response"] != nil {
		return nil, fmt.Errorf("Responses 终帧的 response 不是对象")
	}
	finish := ResponsesIncompleteFinishReason(root)
	if finish == "" && (eventType == "response.incomplete" || responsesTerminalError(response)) {
		return []NeutralChunk{responsesErrorChunk(root, eventType)}, nil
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
	chunks, err := d.appendTerminalOutput(chunks, response, finish == "")
	if err != nil {
		return nil, err
	}
	if finish == "" {
		chunks, err = d.finishRemainingTools(chunks, response["output"] != nil)
		if err != nil {
			return nil, err
		}
		finish = "stop"
		if len(d.tools) > 0 {
			finish = "tool_calls"
		}
	}
	if usage, ok := mapValue(response, "usage"); ok {
		d.usage = d.usage.Merge(responsesUsage(usage))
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

func (d *ResponsesStreamDecoder) linkItemIndex(itemID string, outIdx int) {
	if itemID == "" || outIdx < 0 {
		return
	}
	if _, exists := d.itemToIndex[itemID]; !exists {
		d.itemToIndex[itemID] = outIdx
	}
	if _, exists := d.indexToItem[outIdx]; !exists {
		d.indexToItem[outIdx] = itemID
	}
}

func (d *ResponsesStreamDecoder) resolveItemIndex(itemID string, outIdx int) (string, int) {
	if itemID != "" && outIdx < 0 {
		if idx, ok := d.itemToIndex[itemID]; ok {
			outIdx = idx
		}
	} else if itemID == "" && outIdx >= 0 {
		if id, ok := d.indexToItem[outIdx]; ok {
			itemID = id
		}
	}
	d.linkItemIndex(itemID, outIdx)
	return itemID, outIdx
}

func (d *ResponsesStreamDecoder) decodeReasoningEvent(chunks []NeutralChunk, root map[string]any, eventType string) []NeutralChunk {
	outIdx, ok := intValue(root, "output_index")
	if !ok {
		outIdx = -1
	}
	itemID, outIdx := d.resolveItemIndex(stringValue(root, "item_id"), outIdx)
	kind, indexField := "reasoning_text", "content_index"
	if strings.Contains(eventType, "reasoning_summary_text") {
		kind, indexField = "summary_text", "summary_index"
	}
	partIdx, _ := intValue(root, indexField)
	switch eventType {
	case "response.reasoning_text.delta", "response.reasoning_summary_text.delta":
		if text := stringValue(root, "delta"); text != "" {
			chunks = d.appendReasoningText(chunks, itemID, outIdx, kind, partIdx, text, true, false)
		}
	case "response.reasoning_text.done", "response.reasoning_summary_text.done":
		if text := stringValue(root, "text"); text != "" {
			chunks = d.appendReasoningText(chunks, itemID, outIdx, kind, partIdx, text, false, false)
		}
	}
	return chunks
}

func responsesReasoningKeys(itemID string, outIdx int, kind string, partIdx int) []string {
	suffix := ":" + kind + ":" + strconv.Itoa(partIdx)
	keys := make([]string, 0, 2)
	if itemID != "" {
		keys = append(keys, "id:"+itemID+suffix)
	}
	if outIdx >= 0 {
		keys = append(keys, "index:"+strconv.Itoa(outIdx)+suffix)
	}
	if len(keys) == 0 {
		keys = append(keys, "anon"+suffix)
	}
	return keys
}

func (d *ResponsesStreamDecoder) hasSeenReasoning(keys []string) bool {
	for _, key := range keys {
		if d.reasoningSeen[key] {
			return true
		}
	}
	return false
}

func (d *ResponsesStreamDecoder) markSeenReasoning(keys []string) {
	for _, key := range keys {
		d.reasoningSeen[key] = true
	}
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
	if _, ok := root["choices"].([]any); ok {
		return nil, fmt.Errorf("Responses 协议形状不匹配: 收到 Chat Completions choices")
	}
	finish := ResponsesIncompleteFinishReason(root)
	if finish == "" {
		if responsesTerminalError(root) {
			return nil, fmt.Errorf("%s", responsesErrorChunk(root, "").ErrMessage)
		}
		finish = "stop"
	}
	chunks := make([]NeutralChunk, 0, 4)
	if modelID, respID := stringValue(root, "model"), stringValue(root, "id"); modelID != "" || respID != "" {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkMetadata, ModelID: modelID, ResponseID: respID})
	}

	toolCount := 0
	for _, itemValue := range arrayValue(root, "output") {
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
			chunk, keep, err := decodeNonStreamResponsesToolCall(item, toolCount, finish == "stop")
			if err != nil {
				return nil, err
			}
			if keep {
				chunks = append(chunks, chunk)
				toolCount++
			}
		}
	}
	if finish == "stop" && toolCount > 0 {
		finish = "tool_calls"
	}

	usage := (*NeutralUsage)(nil)
	if usageMap, ok := mapValue(root, "usage"); ok {
		usage = responsesUsage(usageMap)
	}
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

func (d *ResponsesStreamDecoder) appendReasoningItem(chunks []NeutralChunk, item map[string]any, itemID string, outIdx int, terminal bool) []NeutralChunk {
	if stringValue(item, "type") != "reasoning" {
		return chunks
	}
	if id := stringValue(item, "id"); id != "" {
		itemID = id
	}
	if !terminal {
		itemID, outIdx = d.resolveItemIndex(itemID, outIdx)
	} else if itemID != "" {
		if idx, ok := d.itemToIndex[itemID]; ok {
			outIdx = idx
		} else if owner := d.indexToItem[outIdx]; owner != "" && owner != itemID {
			outIdx = -1
		}
	}
	if stringValue(item, "encrypted_content") != "" {
		stateKeys := responsesStateKeys(itemID, outIdx)
		if !d.hasSeenState(stateKeys) {
			d.markSeenState(stateKeys)
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoningState, RawItem: cloneJSONObject(item)})
		}
	}
	for _, part := range responsesReasoningParts(item) {
		chunks = d.appendReasoningText(chunks, itemID, outIdx, part.kind, part.index, part.text, false, terminal)
	}
	return chunks
}

func (d *ResponsesStreamDecoder) appendTerminalOutput(chunks []NeutralChunk, response map[string]any, normal bool) ([]NeutralChunk, error) {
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
			chunks = d.appendReasoningItem(chunks, item, "", outIdx, true)
		case "function_call":
			if !normal && stringValue(item, "status") != "completed" {
				continue
			}
			tool, err := d.findTool(stringValue(item, "id"), stringValue(item, "call_id"), stringValue(item, "name"), outIdx, true)
			if err != nil {
				return nil, err
			}
			completed, err := d.finishTool(tool, item)
			if err != nil {
				return nil, err
			}
			chunks = append(chunks, completed...)
		case "message":
			chunks = d.appendMessageText(chunks, item, "", outIdx, true)
		}
	}
	return chunks, nil
}

func responsesStateKeys(itemID string, outIdx int) []string {
	keys := make([]string, 0, 2)
	if itemID != "" {
		keys = append(keys, "id:"+itemID)
	}
	if outIdx >= 0 {
		keys = append(keys, "idx:"+strconv.Itoa(outIdx))
	}
	if len(keys) == 0 {
		keys = append(keys, "anon")
	}
	return keys
}

func (d *ResponsesStreamDecoder) hasSeenState(keys []string) bool {
	for _, key := range keys {
		if d.stateSeen[key] {
			return true
		}
	}
	return false
}

func (d *ResponsesStreamDecoder) markSeenState(keys []string) {
	for _, key := range keys {
		d.stateSeen[key] = true
	}
}

func responsesMessagePartText(part map[string]any) string {
	if stringValue(part, "type") == "refusal" {
		return stringValue(part, "refusal")
	}
	return stringValue(part, "text")
}

// ResponsesIncompleteFinishReason 识别有明确协议语义的受限结束，其他原因仍按失败处理。
func ResponsesIncompleteFinishReason(root map[string]any) string {
	response := root
	eventType := stringValue(root, "type")
	switch eventType {
	case "response.incomplete", "response.completed", "response.done":
		var ok bool
		response, ok = mapValue(root, "response")
		if !ok {
			return ""
		}
	case "", "response":
	default:
		return ""
	}
	if root["error"] != nil || response["error"] != nil {
		return ""
	}
	status := response["status"]
	if status != "incomplete" && (eventType != "response.incomplete" || (status != nil && status != "")) {
		return ""
	}
	details, _ := mapValue(response, "incomplete_details")
	switch stringValue(details, "reason") {
	case "max_output_tokens":
		return "MAX_TOKENS"
	case "content_filter":
		return "SAFETY"
	}
	return ""
}

func responsesTerminalError(response map[string]any) bool {
	status := response["status"]
	return response["error"] != nil || response["incomplete_details"] != nil ||
		(status != nil && status != "" && status != "completed")
}

func responsesErrorChunk(root map[string]any, eventType string) NeutralChunk {
	message := "Responses 上游错误"
	status := 502
	if eventType == "response.incomplete" {
		message = "Responses 上游响应不完整"
	}
	response, ok := mapValue(root, "response")
	if !ok {
		response = root
	}
	if eventType != "response.incomplete" {
		if state := stringValue(response, "status"); state != "" && state != "completed" {
			message = "Responses 上游响应状态: " + state
		}
	}
	if details, ok := mapValue(response, "incomplete_details"); ok && stringValue(details, "reason") != "" {
		message += ": " + stringValue(details, "reason")
	}
	if errObj, ok := mapValue(response, "error"); ok {
		if msg := stringValue(errObj, "message"); msg != "" {
			message = msg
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
