package codec

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// NonStreamResult 保存中立非流式编解码结果与原始用量/回放信息，供上层组装 SSEMetrics。
type NonStreamResult struct {
	Payload            []byte
	Usage              *NeutralUsage
	OutputChars        int
	ResponseModelID    string
	ResponseError      bool
	HistoryReplay      *HistoryReplayReceipt
	ResponsesReasoning []ResponsesReasoningBundle
}

// ConvertNonStreamRaw 把上游非流式响应转换为下游协议响应体及元信息。
func ConvertNonStreamRaw(
	body []byte,
	providerProtocol string,
	downstream DownstreamProtocol,
	cloudCode bool,
	modelID string,
) (*NonStreamResult, error) {
	adapter, ok := protocolAdapters[providerProtocol]
	if !ok {
		return nil, NewConversionFailure("UPSTREAM_PROTOCOL", fmt.Errorf("暂不支持的 Provider 协议: %s", providerProtocol))
	}
	chunks, err := adapter.DecodeResponse(body)
	if err != nil {
		return nil, NewConversionFailure("UPSTREAM_PROTOCOL", err)
	}
	replayObserver := NewHistoryReplayObserver()
	responsesObserver := NewResponsesReasoningObserver()
	portable := make([]NeutralChunk, 0, len(chunks))
	for _, chunk := range chunks {
		replayObserver.Observe(chunk)
		responsesObserver.Observe(chunk)
		if chunk.Kind == NeutralChunkError {
			return nil, NewConversionFailure("UPSTREAM_PROTOCOL", fmt.Errorf("上游响应异常: %s", chunk.ErrMessage))
		}
		normalized, keep := NormalizeChunkForDownstream(chunk, providerProtocol, downstream)
		if !keep {
			continue
		}
		portable = append(portable, normalized)
	}
	chunks = portable
	// 只发布解码得到的上游元数据，不能使用编码阶段的 requested-model 回退值。
	responseModelID := ""
	for _, chunk := range chunks {
		if chunk.Kind == NeutralChunkMetadata && chunk.ModelID != "" {
			responseModelID = chunk.ModelID
			break
		}
	}
	result, err := EncodeNeutralNonStreamRaw(chunks, downstream, cloudCode, modelID)
	if err != nil {
		return nil, NewConversionFailure("STUDIO_ADAPTER", err)
	}
	result.ResponseModelID = responseModelID
	result.HistoryReplay = replayObserver.Receipt()
	result.ResponsesReasoning = responsesObserver.Bundles()
	return result, nil
}

// EncodeNeutralNonStreamRaw 把中立分片聚合后编码为下游非流式响应体。
func EncodeNeutralNonStreamRaw(
	chunks []NeutralChunk,
	downstream DownstreamProtocol,
	cloudCode bool,
	modelID string,
) (*NonStreamResult, error) {
	for _, chunk := range chunks {
		if chunk.Kind == NeutralChunkError {
			return nil, fmt.Errorf("上游响应异常: %s", chunk.ErrMessage)
		}
	}
	agg := aggregateNeutralChunks(chunks)
	if agg.modelID == "" {
		agg.modelID = modelID
	}

	var payload []byte
	var err error
	switch downstream {
	case DownstreamOpenAIChat:
		payload, err = encodeOpenAINonStream(agg)
	case DownstreamAnthropic:
		payload, err = encodeAnthropicNonStream(agg)
	case DownstreamOpenAIResponses:
		payload, err = encodeResponsesNonStream(agg)
	default:
		payload, err = encodeGeminiNonStream(agg, cloudCode)
	}
	if err != nil {
		return nil, err
	}

	respErr := false
	for _, chunk := range chunks {
		if chunk.Kind == NeutralChunkError {
			respErr = true
			break
		}
	}
	return &NonStreamResult{
		Payload:       payload,
		Usage:         agg.usage,
		OutputChars:   utf8.RuneCountInString(agg.text.String()),
		ResponseError: respErr,
	}, nil
}

// ---------------------------------------------------------------------------
// 非流式聚合
// ---------------------------------------------------------------------------

type neutralImage struct {
	mimeType string
	data     string
}

type aggregatedNeutral struct {
	modelID    string
	responseID string
	text       strings.Builder
	// reasoning 供 OpenAI / Anthropic / Responses 非流式聚合
	reasoning strings.Builder
	// geminiParts 保留逐 delta 的 parts 顺序
	geminiParts  []any
	images       []neutralImage
	toolCalls    map[int]*geminiPendingTool
	finishReason *string
	usage        *NeutralUsage
}

func aggregateNeutralChunks(chunks []NeutralChunk) *aggregatedNeutral {
	agg := &aggregatedNeutral{toolCalls: make(map[int]*geminiPendingTool)}
	for _, chunk := range chunks {
		switch chunk.Kind {
		case NeutralChunkMetadata:
			if chunk.ModelID != "" {
				agg.modelID = chunk.ModelID
			}
			if id := safeResponseID(chunk.ResponseID); id != "" {
				agg.responseID = id
			}
		case NeutralChunkText:
			agg.text.WriteString(chunk.Text)
			agg.geminiParts = append(agg.geminiParts, map[string]any{"text": chunk.Text})
		case NeutralChunkReasoning:
			agg.reasoning.WriteString(chunk.Text)
			part := map[string]any{"text": chunk.Text, "thought": true}
			if chunk.Signature != nil && *chunk.Signature != "" {
				part["thoughtSignature"] = *chunk.Signature
			}
			agg.geminiParts = append(agg.geminiParts, part)
		case NeutralChunkInlineData:
			if chunk.Data != "" {
				agg.images = append(agg.images, neutralImage{mimeType: chunk.MimeType, data: chunk.Data})
			}
		case NeutralChunkToolCall:
			tool, ok := agg.toolCalls[chunk.ToolIndex]
			if !ok {
				tool = &geminiPendingTool{}
				agg.toolCalls[chunk.ToolIndex] = tool
			}
			if chunk.ToolID != "" {
				tool.id = chunk.ToolID
			}
			if chunk.ToolName != "" {
				tool.name = chunk.ToolName
			}
			tool.arguments += chunk.ArgsText
		case NeutralChunkCompleted:
			agg.usage = agg.usage.Merge(chunk.Usage)
			if chunk.FinishReason != nil {
				agg.finishReason = chunk.FinishReason
			}
		}
	}
	return agg
}

func encodeGeminiNonStream(agg *aggregatedNeutral, cloudCode bool) ([]byte, error) {
	// Gemini 非流式保留逐 delta 的 parts 顺序
	parts := make([]any, 0, len(agg.geminiParts)+len(agg.images)+len(agg.toolCalls))
	parts = append(parts, agg.geminiParts...)
	for _, image := range agg.images {
		parts = append(parts, map[string]any{
			"inlineData": map[string]any{"mimeType": image.mimeType, "data": image.data},
		})
	}
	for _, index := range sortedToolIndexes(agg.toolCalls) {
		tool := agg.toolCalls[index]
		if tool.name == "" {
			continue
		}
		args := map[string]any{}
		if tool.arguments != "" {
			if err := json.Unmarshal([]byte(tool.arguments), &args); err != nil {
				args = map[string]any{"_raw": tool.arguments}
			}
		}
		functionCall := map[string]any{"name": tool.name, "args": args}
		if tool.id != "" {
			functionCall["id"] = tool.id
		}
		parts = append(parts, map[string]any{"functionCall": functionCall})
	}

	payload := map[string]any{
		"candidates": []any{
			map[string]any{
				"index":        0,
				"content":      map[string]any{"role": "model", "parts": parts},
				"finishReason": geminiFinishReasonFor(agg),
			},
		},
	}
	if agg.modelID != "" {
		payload["modelVersion"] = agg.modelID
	}
	if agg.responseID != "" {
		payload["responseId"] = agg.responseID
	}
	if agg.usage != nil {
		payload["usageMetadata"] = geminiUsageMetadata(agg.usage)
	}

	var target any = payload
	if cloudCode {
		target = map[string]any{"response": payload, "traceId": "", "metadata": map[string]any{}}
	}
	return json.Marshal(target)
}

func encodeOpenAINonStream(agg *aggregatedNeutral) ([]byte, error) {
	message := map[string]any{"role": "assistant", "content": agg.text.String()}
	if agg.reasoning.Len() > 0 {
		message["reasoning_content"] = agg.reasoning.String()
	}
	if len(agg.toolCalls) > 0 {
		calls := make([]any, 0, len(agg.toolCalls))
		for _, index := range sortedToolIndexes(agg.toolCalls) {
			tool := agg.toolCalls[index]
			if tool.name == "" {
				continue
			}
			calls = append(calls, map[string]any{
				"id":   tool.id,
				"type": "function",
				"function": map[string]any{
					"name":      tool.name,
					"arguments": tool.arguments,
				},
			})
		}
		if len(calls) > 0 {
			message["tool_calls"] = calls
			if agg.text.Len() == 0 {
				message["content"] = nil
			}
		}
	}

	payload := map[string]any{
		"id":      fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano()),
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   agg.modelID,
		"choices": []any{
			map[string]any{
				"index":         0,
				"message":       message,
				"finish_reason": openAIFinishReason(agg.finishReason),
			},
		},
	}
	if agg.usage != nil {
		payload["usage"] = openAIUsagePayload(agg.usage)
	}
	return json.Marshal(payload)
}

// encodeAnthropicNonStream 生成 Anthropic Messages 非流式响应体。
func encodeAnthropicNonStream(agg *aggregatedNeutral) ([]byte, error) {
	content := make([]any, 0, 4)
	if agg.reasoning.Len() > 0 {
		return nil, fmt.Errorf("无法合成可回放的 Anthropic thinking（缺少有效签名）")
	}
	if agg.text.Len() > 0 {
		content = append(content, map[string]any{
			"type": "text",
			"text": agg.text.String(),
		})
	}
	for _, index := range sortedToolIndexes(agg.toolCalls) {
		tool := agg.toolCalls[index]
		if tool.name == "" {
			continue
		}
		input := map[string]any{}
		if tool.arguments != "" {
			if err := json.Unmarshal([]byte(tool.arguments), &input); err != nil {
				input = map[string]any{"_raw": tool.arguments}
			}
		}
		content = append(content, map[string]any{
			"type":  "tool_use",
			"id":    tool.id,
			"name":  tool.name,
			"input": input,
		})
	}

	usage := map[string]any{"input_tokens": 0, "output_tokens": 0}
	if agg.usage != nil {
		if agg.usage.InputTokens != nil {
			input := *agg.usage.InputTokens
			if !agg.usage.InputExcludesCache {
				if agg.usage.CacheReadTokens != nil {
					input -= *agg.usage.CacheReadTokens
				}
				if agg.usage.CacheWriteTokens != nil {
					input -= *agg.usage.CacheWriteTokens
				}
			}
			usage["input_tokens"] = max(input, 0)
		}
		if agg.usage.OutputTokens != nil {
			usage["output_tokens"] = inclusiveOutputTokens(agg.usage)
		}
		if agg.usage.CacheReadTokens != nil {
			usage["cache_read_input_tokens"] = *agg.usage.CacheReadTokens
		}
		if agg.usage.CacheWriteTokens != nil {
			usage["cache_creation_input_tokens"] = *agg.usage.CacheWriteTokens
		}
	}

	payload := map[string]any{
		"id":            fmt.Sprintf("msg_%d", time.Now().UnixNano()),
		"type":          "message",
		"role":          "assistant",
		"model":         agg.modelID,
		"content":       content,
		"stop_reason":   anthropicStopReason(agg.finishReason, len(agg.toolCalls) > 0, "stop"),
		"stop_sequence": nil,
		"usage":         usage,
	}
	return json.Marshal(payload)
}

// encodeResponsesNonStream 生成 Responses 非流式响应体。
func encodeResponsesNonStream(agg *aggregatedNeutral) ([]byte, error) {
	output := make([]any, 0, 2)
	if agg.reasoning.Len() > 0 {
		output = append(output, map[string]any{
			"id": fmt.Sprintf("rs_%d", time.Now().UnixNano()), "type": "reasoning",
			"summary": []any{map[string]any{"type": "summary_text", "text": agg.reasoning.String()}},
		})
	}
	if agg.text.Len() > 0 {
		output = append(output, map[string]any{
			"id":   fmt.Sprintf("msg_%d", time.Now().UnixNano()),
			"type": "message",
			"role": "assistant",
			"content": []any{
				map[string]any{"type": "output_text", "text": agg.text.String()},
			},
		})
	}
	for _, index := range sortedToolIndexes(agg.toolCalls) {
		tool := agg.toolCalls[index]
		if tool.name == "" {
			continue
		}
		name, namespace := splitNamespacedTool(tool.name, "")
		callID := tool.id
		if callID == "" {
			callID = fmt.Sprintf("call_%d", index)
		}
		item := map[string]any{
			"id":        fmt.Sprintf("fc_%d_%d", time.Now().UnixNano(), index),
			"call_id":   callID,
			"type":      "function_call",
			"name":      name,
			"arguments": tool.arguments,
			"status":    "completed",
		}
		if namespace != "" {
			item["namespace"] = namespace
		}
		output = append(output, item)
	}

	usage := map[string]any{}
	if agg.usage != nil {
		if agg.usage.InputTokens != nil {
			usage["input_tokens"] = inclusiveInputTokens(agg.usage)
		}
		if agg.usage.OutputTokens != nil {
			usage["output_tokens"] = inclusiveOutputTokens(agg.usage)
		}
		if agg.usage.TotalTokens != nil {
			usage["total_tokens"] = *agg.usage.TotalTokens
		}
		if agg.usage.CacheReadTokens != nil {
			usage["input_tokens_details"] = map[string]any{"cached_tokens": *agg.usage.CacheReadTokens}
		}
		if agg.usage.ReasoningTokens != nil {
			usage["output_tokens_details"] = map[string]any{"reasoning_tokens": *agg.usage.ReasoningTokens}
		}
	}

	payload := map[string]any{
		"id":     fmt.Sprintf("resp_%d", time.Now().UnixNano()),
		"model":  agg.modelID,
		"status": "completed",
		"output": output,
	}
	if len(usage) > 0 {
		payload["usage"] = usage
	}
	if agg.finishReason != nil && !IsNormalNeutralFinishReason(agg.finishReason) {
		payload["status"] = "incomplete"
		reason := "unknown"
		switch NeutralFinishReason(agg.finishReason) {
		case "MAX_TOKENS":
			reason = "max_output_tokens"
		case "SAFETY":
			reason = "content_filter"
		}
		payload["incomplete_details"] = map[string]any{"reason": reason}
	}
	return json.Marshal(payload)
}

func geminiFinishReasonFor(agg *aggregatedNeutral) string {
	if len(agg.toolCalls) > 0 && IsNormalNeutralFinishReason(agg.finishReason) {
		return "TOOL_CALL"
	}
	return NeutralFinishReason(agg.finishReason)
}

func sortedToolIndexes(tools map[int]*geminiPendingTool) []int {
	indexes := make([]int, 0, len(tools))
	for index := range tools {
		indexes = append(indexes, index)
	}
	slices.Sort(indexes)
	return indexes
}
