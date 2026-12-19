package codec

import (
	"fmt"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
)

// 同时约束 Responses 正文、推理与工具状态的索引大小，防止长流无界增长。
const (
	maxResponseItems = 1024
	maxResponseParts = 2048
)

// ResponsesStreamDecoder Responses SSE 有状态解码器。
type ResponsesStreamDecoder struct {
	ResponsesTextTracker
	tools            []*responsesStreamTool
	toolItems        map[responsesToolKey]*responsesStreamTool
	toolBytes        int
	responseID       string
	sawModel         bool
	reasoningSeen    responsesKeySet
	reasoningParts   []*responsesTextPart
	stateSeen        responsesKeySet
	emittedStates    responsesKeySet
	pendingStates    []stagedReasoningState
	stagedStateBytes int
	usage            *NeutralUsage
}

// NewResponsesStreamDecoder 创建解码器。
func NewResponsesStreamDecoder() *ResponsesStreamDecoder {
	return &ResponsesStreamDecoder{
		toolItems:     make(map[responsesToolKey]*responsesStreamTool),
		reasoningSeen: make(responsesKeySet),
		stateSeen:     make(responsesKeySet),
		emittedStates: make(responsesKeySet),
	}
}

// Decode 解析单个 SSE data 负载。
func (d *ResponsesStreamDecoder) Decode(data []byte) ([]NeutralChunk, error) {
	root, err := unmarshalJSONObject(data, "Responses 分片不是合法 JSON")
	if err != nil {
		return nil, err
	}
	if d.exceededPartLimit() {
		return nil, fmt.Errorf("Responses 流中的文本或思考分段过多")
	}
	if raw := root["choices"]; len(raw) > 0 && raw[0] == '[' {
		return nil, fmt.Errorf("Responses 协议形状不匹配: 收到 Chat Completions choices")
	}
	if err := d.checkResponseID(root.Text("response_id")); err != nil {
		return nil, err
	}
	eventType := root.Text("type")
	if root.Present("error") {
		eventType = "error"
	}
	chunks := make([]NeutralChunk, 0, 3)

	switch eventType {
	case "response.created", "response.in_progress":
		if response, ok := root.LookupObject("response"); ok {
			modelID := response.Text("model")
			respID := response.Text("id")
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
		item := root.Object("item")
		if item.Text("type") == "function_call" {
			return d.decodeToolEvent(root, item, eventType)
		}
		if item.Text("type") == "message" {
			textChunks := d.ObserveText(root)
			if eventType == "response.output_item.done" {
				d.stageCommentaryItem(item, root)
			}
			return textChunks, nil
		}
		outIdx, ok := intValue(root, "output_index")
		if !ok {
			outIdx = -1
		}
		itemID := item.Text("id")
		if itemID == "" {
			itemID = root.Text("item_id")
		}
		itemID, outIdx = d.resolveItemIndex(itemID, outIdx)
		if eventType == "response.output_item.done" {
			chunks = d.appendReasoningItem(chunks, item, itemID, outIdx, false)
		}

	case "response.output_text.delta", "response.refusal.delta", "response.output_text.done", "response.refusal.done",
		"response.content_part.done":
		return d.ObserveText(root), nil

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

func (d *ResponsesStreamDecoder) exceededPartLimit() bool {
	return d.full() || len(d.reasoningSeen) > maxResponseParts || len(d.reasoningParts) > maxResponseItems || len(d.stateSeen) > maxResponseParts
}

func (d *ResponsesStreamDecoder) decodeTerminal(root jsonwire.Object, eventType string) ([]NeutralChunk, error) {
	response, ok := root.LookupObject("response")
	if !ok && root.Present("response") {
		return nil, fmt.Errorf("Responses 终帧的 response 不是对象")
	}
	finish := ResponsesIncompleteFinishReason(root)
	if finish == "" && (eventType == "response.incomplete" || responsesTerminalError(response)) {
		return []NeutralChunk{responsesErrorChunk(root, eventType)}, nil
	}
	respID, modelID := response.Text("id"), response.Text("model")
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
	if d.exceededPartLimit() {
		return nil, fmt.Errorf("Responses 流中的文本或思考分段过多")
	}
	if finish == "" {
		chunks, err = d.finishRemainingTools(chunks, response.Present("output"))
		if err != nil {
			return nil, err
		}
		finish = "stop"
		if d.hasEmittedTool() {
			finish = "tool_calls"
		}
	} else if !d.SawRefusal() && !response.Present("output") {
		// 受限结束省略 output 快照时，保留流中已完整完成的工具调用，丢弃未完成项。
		for _, tool := range d.tools {
			if tool.emitted || !tool.completed {
				continue
			}
			chunks, err = d.deliverTool(chunks, tool, nil)
			if err != nil {
				return nil, err
			}
		}
	}
	if usage, ok := response.LookupObject("usage"); ok {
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

// DecodeResponsesResponse 解析 Responses 非流式响应体。
func DecodeResponsesResponse(data []byte) ([]NeutralChunk, error) {
	root, err := unmarshalJSONObject(data, "Responses 响应不是合法 JSON")
	if err != nil {
		return nil, err
	}
	if raw := root["choices"]; len(raw) > 0 && raw[0] == '[' {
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
	if modelID, respID := root.Text("model"), root.Text("id"); modelID != "" || respID != "" {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkMetadata, ModelID: modelID, ResponseID: respID})
	}

	toolCount := 0
	pendingReasoning := false
	for _, itemValue := range root.Array("output") {
		item, ok := jsonwire.AsObject(itemValue)
		if !ok {
			continue
		}
		switch item.Text("type") {
		case "message":
			for _, contentValue := range item.Array("content") {
				content, ok := jsonwire.AsObject(contentValue)
				if !ok {
					continue
				}
				if text := responsesMessagePartText(content); text != "" {
					chunks = append(chunks, NeutralChunk{Kind: NeutralChunkText, Text: text})
				}
			}
			if replay := responsesCommentaryReplayItem(item); replay != nil {
				chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoningState, RawItem: replay})
			}
		case "reasoning":
			if item.Text("encrypted_content") != "" {
				pendingReasoning = true
				chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoningState, RawItem: item.Snapshot()})
			}
			for _, part := range responsesReasoningParts(item) {
				chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoning, Text: part.text})
			}
		case "function_call":
			chunk, keep, err := decodeNonStreamResponsesToolCall(item, toolCount, finish == "stop")
			if err != nil {
				return nil, err
			}
			if keep {
				chunks = append(chunks, chunk)
				toolCount++
			} else if pendingReasoning {
				chunks = append(chunks, NeutralChunk{Kind: neutralChunkReplayTool})
			}
			pendingReasoning = false
		}
	}
	if finish == "stop" && toolCount > 0 {
		finish = "tool_calls"
	}

	usage := (*NeutralUsage)(nil)
	if usageMap, ok := root.LookupObject("usage"); ok {
		usage = responsesUsage(usageMap)
	}
	chunks = append(chunks, NeutralChunk{Kind: NeutralChunkCompleted, FinishReason: &finish, Usage: usage})
	return chunks, nil
}

func responsesUsage(usage jsonwire.Object) *NeutralUsage {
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
	if details, ok := usage.LookupObject("input_tokens_details"); ok {
		if v, ok := int64Value(details, "cached_tokens"); ok {
			result.CacheReadTokens = &v
		}
	}
	if details, ok := usage.LookupObject("output_tokens_details"); ok {
		if v, ok := int64Value(details, "reasoning_tokens"); ok {
			result.ReasoningTokens = &v
		}
	}
	return result
}

func (d *ResponsesStreamDecoder) appendTerminalOutput(chunks []NeutralChunk, response jsonwire.Object, normal bool) ([]NeutralChunk, error) {
	output := response.Array("output")
	if output == nil && response.Present("output") {
		return nil, fmt.Errorf("Responses 终帧的 output 不是数组")
	}
	for outIdx, itemVal := range output {
		item, ok := jsonwire.AsObject(itemVal)
		if !ok {
			continue
		}
		switch item.Text("type") {
		case "reasoning":
			chunks = d.appendReasoningItem(chunks, item, "", outIdx, true)
		case "function_call":
			if !normal && item.Text("status") != "completed" {
				// 丢弃当前调用的前缀，避免误绑到下一次已完成的调用。
				if len(d.emittedStates) > 0 {
					chunks = append(chunks, NeutralChunk{Kind: neutralChunkReplayTool})
				}
				continue
			}
			tool, err := d.findTool(item.Text("id"), item.Text("call_id"), item.Text("name"), outIdx, true)
			if err != nil {
				return nil, err
			}
			chunks, err = d.deliverTool(chunks, tool, item)
			if err != nil {
				return nil, err
			}
		case "message":
			chunks = d.appendMessageText(chunks, item, "", outIdx, true)
			chunks = d.appendCommentaryItem(chunks, item, outIdx)
		}
	}
	return chunks, nil
}

func responsesMessagePartText(part jsonwire.Object) string {
	if part.Text("type") == "refusal" {
		return part.Text("refusal")
	}
	return part.Text("text")
}

// ResponsesIncompleteFinishReason 识别有明确协议语义的受限结束，其他原因仍按失败处理。
func ResponsesIncompleteFinishReason(root jsonwire.Object) string {
	response := root
	eventType := root.Text("type")
	switch eventType {
	case "response.incomplete", "response.completed", "response.done":
		var ok bool
		response, ok = root.LookupObject("response")
		if !ok {
			return ""
		}
	case "", "response":
	default:
		return ""
	}
	if root.Present("error") || response.Present("error") {
		return ""
	}
	status, isString := response.String("status")
	if status != "incomplete" && (eventType != "response.incomplete" || (response.Present("status") && (!isString || status != ""))) {
		return ""
	}
	details := response.Object("incomplete_details")
	switch details.Text("reason") {
	case "max_output_tokens":
		return "MAX_TOKENS"
	case "content_filter":
		return "SAFETY"
	}
	return ""
}

func uncompletedStatus(item jsonwire.Object) bool {
	status, ok := item.String("status")
	return item.Present("status") && (!ok || status != "" && status != "completed")
}

func responsesTerminalError(response jsonwire.Object) bool {
	return response.Present("error") || response.Present("incomplete_details") || uncompletedStatus(response)
}

func responsesErrorChunk(root jsonwire.Object, eventType string) NeutralChunk {
	message := "Responses 上游错误"
	status := 502
	if eventType == "response.incomplete" {
		message = "Responses 上游响应不完整"
	}
	response, ok := root.LookupObject("response")
	if !ok {
		response = root
	}
	if eventType != "response.incomplete" {
		if state := response.Text("status"); state != "" && state != "completed" {
			message = "Responses 上游响应状态: " + state
		}
	}
	if details, ok := response.LookupObject("incomplete_details"); ok && details.Text("reason") != "" {
		message += ": " + details.Text("reason")
	}
	if errObj, ok := response.LookupObject("error"); ok {
		if msg := errObj.Text("message"); msg != "" {
			message = msg
		}
	}
	if errObj, ok := root.LookupObject("error"); ok {
		if msg := errObj.Text("message"); msg != "" {
			message = msg
		}
		status = intValueOr(errObj, 502, "code", "status")
	}
	return NeutralChunk{Kind: NeutralChunkError, ErrMessage: message, ErrStatus: status}
}
