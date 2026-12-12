package codec

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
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
		return nil, NewConversionFailure(model.ErrorSourceUpstreamProtocol, fmt.Errorf("暂不支持的 Provider 协议: %s", providerProtocol))
	}
	chunks, err := adapter.DecodeResponse(body)
	if err != nil {
		return nil, NewConversionFailure(model.ErrorSourceUpstreamProtocol, err)
	}
	replayObserver := NewHistoryReplayObserver()
	responsesObserver := NewResponsesReasoningObserver()
	portable := make([]NeutralChunk, 0, len(chunks))
	for _, chunk := range chunks {
		replayObserver.Observe(chunk)
		responsesObserver.Observe(chunk)
		if chunk.Kind == NeutralChunkError {
			return nil, NewConversionFailure(model.ErrorSourceUpstreamProtocol, fmt.Errorf("上游响应异常: %s", chunk.ErrMessage))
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
		var convErr *ConversionFailure
		if errors.As(err, &convErr) {
			return nil, err
		}
		return nil, NewConversionFailure(model.ErrorSourceStudioAdapter, err)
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
	if err := validateAggregatedNeutral(agg); err != nil {
		return nil, err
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

	return &NonStreamResult{
		Payload:       payload,
		Usage:         agg.usage,
		OutputChars:   agg.totalOutputChars(),
		ResponseError: false,
	}, nil
}

// ---------------------------------------------------------------------------
// 非流式聚合
// ---------------------------------------------------------------------------

type neutralImage struct {
	mimeType string
	data     string
}

type aggregatedCandidate struct {
	index        int
	text         strings.Builder
	reasoning    strings.Builder
	geminiParts  []any
	images       []neutralImage
	toolCalls    map[int]*geminiPendingTool
	finishReason *string
}

type aggregatedNeutral struct {
	modelID    string
	responseID string
	candidates map[int]*aggregatedCandidate
	usage      *NeutralUsage
}

func (a *aggregatedNeutral) candidate(index int) *aggregatedCandidate {
	cand, ok := a.candidates[index]
	if !ok {
		cand = &aggregatedCandidate{index: index, toolCalls: make(map[int]*geminiPendingTool)}
		a.candidates[index] = cand
	}
	return cand
}

func (a *aggregatedNeutral) sortedCandidates() []*aggregatedCandidate {
	if len(a.candidates) == 0 {
		return []*aggregatedCandidate{{index: 0, toolCalls: make(map[int]*geminiPendingTool)}}
	}
	indexes := make([]int, 0, len(a.candidates))
	for index := range a.candidates {
		indexes = append(indexes, index)
	}
	slices.Sort(indexes)
	out := make([]*aggregatedCandidate, 0, len(indexes))
	for _, index := range indexes {
		out = append(out, a.candidates[index])
	}
	return out
}

func (a *aggregatedNeutral) totalOutputChars() int {
	total := 0
	for _, cand := range a.candidates {
		total += utf8.RuneCountInString(cand.text.String())
	}
	return total
}

func aggregateNeutralChunks(chunks []NeutralChunk) *aggregatedNeutral {
	agg := &aggregatedNeutral{candidates: make(map[int]*aggregatedCandidate)}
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
			cand := agg.candidate(chunk.Index)
			cand.text.WriteString(chunk.Text)
			cand.geminiParts = append(cand.geminiParts, map[string]any{"text": chunk.Text})
		case NeutralChunkReasoning:
			cand := agg.candidate(chunk.Index)
			cand.reasoning.WriteString(chunk.Text)
			part := map[string]any{"text": chunk.Text, "thought": true}
			if chunk.Signature != nil && *chunk.Signature != "" {
				part["thoughtSignature"] = *chunk.Signature
			}
			cand.geminiParts = append(cand.geminiParts, part)
		case NeutralChunkInlineData:
			if chunk.Data != "" {
				cand := agg.candidate(chunk.Index)
				cand.images = append(cand.images, neutralImage{mimeType: chunk.MimeType, data: chunk.Data})
			}
		case NeutralChunkToolCall:
			cand := agg.candidate(chunk.Index)
			tool, ok := cand.toolCalls[chunk.ToolIndex]
			if !ok {
				tool = &geminiPendingTool{}
				cand.toolCalls[chunk.ToolIndex] = tool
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
				agg.candidate(chunk.Index).finishReason = chunk.FinishReason
			}
		}
	}
	return agg
}

func validateAggregatedNeutral(agg *aggregatedNeutral) error {
	for _, cand := range agg.sortedCandidates() {
		restricted := IsRestrictedFinishReason(cand.finishReason)
		validTools := 0
		for _, index := range sortedToolIndexes(cand.toolCalls) {
			tool := cand.toolCalls[index]
			if strings.TrimSpace(tool.name) == "" {
				continue
			}
			if _, err := ParseToolArgumentsObject(tool.arguments); err != nil {
				return NewConversionFailure(model.ErrorSourceUpstreamProtocol, fmt.Errorf("工具 %s 参数无效: %w", tool.name, err))
			}
			validTools++
		}
		if !restricted && NeutralFinishReason(cand.finishReason) == "TOOL_CALL" && validTools == 0 {
			return NewConversionFailure(model.ErrorSourceUpstreamProtocol, fmt.Errorf("上游声称返回工具调用，但未提供有效工具"))
		}
	}
	return nil
}

func encodeGeminiNonStream(agg *aggregatedNeutral, cloudCode bool) ([]byte, error) {
	cands := agg.sortedCandidates()
	candidates := make([]any, 0, len(cands))
	for _, cand := range cands {
		parts := make([]any, 0, len(cand.geminiParts)+len(cand.images)+len(cand.toolCalls))
		parts = append(parts, cand.geminiParts...)
		for _, image := range cand.images {
			parts = append(parts, map[string]any{
				"inlineData": map[string]any{"mimeType": image.mimeType, "data": image.data},
			})
		}
		for _, index := range sortedToolIndexes(cand.toolCalls) {
			tool := cand.toolCalls[index]
			if strings.TrimSpace(tool.name) == "" {
				continue
			}
			args, err := ParseToolArgumentsObject(tool.arguments)
			if err != nil {
				return nil, NewConversionFailure(model.ErrorSourceUpstreamProtocol, fmt.Errorf("工具 %s 参数无效: %w", tool.name, err))
			}
			functionCall := map[string]any{"name": tool.name, "args": args}
			if tool.id != "" {
				functionCall["id"] = tool.id
			}
			parts = append(parts, map[string]any{"functionCall": functionCall})
		}
		candidates = append(candidates, map[string]any{
			"index":        cand.index,
			"content":      map[string]any{"role": "model", "parts": parts},
			"finishReason": geminiFinishReasonFor(cand),
		})
	}

	payload := map[string]any{"candidates": candidates}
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
	cands := agg.sortedCandidates()
	choices := make([]any, 0, len(cands))
	for _, cand := range cands {
		message := map[string]any{"role": "assistant", "content": cand.text.String()}
		if cand.reasoning.Len() > 0 {
			message["reasoning_content"] = cand.reasoning.String()
		}
		if len(cand.toolCalls) > 0 {
			calls := make([]any, 0, len(cand.toolCalls))
			for _, index := range sortedToolIndexes(cand.toolCalls) {
				tool := cand.toolCalls[index]
				if strings.TrimSpace(tool.name) == "" {
					continue
				}
				argsText := strings.TrimSpace(tool.arguments)
				if argsText == "" {
					argsText = "{}"
				}
				calls = append(calls, map[string]any{
					"id":   tool.id,
					"type": "function",
					"function": map[string]any{
						"name":      tool.name,
						"arguments": argsText,
					},
				})
			}
			if len(calls) > 0 {
				message["tool_calls"] = calls
				if cand.text.Len() == 0 {
					message["content"] = nil
				}
			}
		}
		choices = append(choices, map[string]any{
			"index":         cand.index,
			"message":       message,
			"finish_reason": openAIFinishReason(cand.finishReason),
		})
	}

	payload := map[string]any{
		"id":      fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano()),
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   agg.modelID,
		"choices": choices,
	}
	if agg.usage != nil {
		payload["usage"] = openAIUsagePayload(agg.usage)
	}
	return json.Marshal(payload)
}

// encodeAnthropicNonStream 生成 Anthropic Messages 非流式响应体。
func encodeAnthropicNonStream(agg *aggregatedNeutral) ([]byte, error) {
	cands := agg.sortedCandidates()
	if len(cands) > 1 {
		return nil, fmt.Errorf("下游 Anthropic Messages 协议不支持多候选响应 (%d 个候选)", len(cands))
	}
	cand := cands[0]
	content := make([]any, 0, 4)
	if cand.reasoning.Len() > 0 {
		return nil, fmt.Errorf("无法合成可回放的 Anthropic thinking（缺少有效签名）")
	}
	if cand.text.Len() > 0 {
		content = append(content, map[string]any{
			"type": "text",
			"text": cand.text.String(),
		})
	}
	for _, index := range sortedToolIndexes(cand.toolCalls) {
		tool := cand.toolCalls[index]
		if strings.TrimSpace(tool.name) == "" {
			continue
		}
		input, err := ParseToolArgumentsObject(tool.arguments)
		if err != nil {
			return nil, NewConversionFailure(model.ErrorSourceUpstreamProtocol, fmt.Errorf("工具 %s 参数无效: %w", tool.name, err))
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
		"stop_reason":   anthropicStopReason(cand.finishReason, len(cand.toolCalls) > 0, "stop"),
		"stop_sequence": nil,
		"usage":         usage,
	}
	return json.Marshal(payload)
}

// encodeResponsesNonStream 生成 Responses 非流式响应体。
func encodeResponsesNonStream(agg *aggregatedNeutral) ([]byte, error) {
	cands := agg.sortedCandidates()
	if len(cands) > 1 {
		return nil, fmt.Errorf("下游 OpenAI Responses 协议不支持多候选响应 (%d 个候选)", len(cands))
	}
	cand := cands[0]
	output := make([]any, 0, 2)
	if cand.reasoning.Len() > 0 {
		output = append(output, map[string]any{
			"id": fmt.Sprintf("rs_%d", time.Now().UnixNano()), "type": "reasoning",
			"summary": []any{map[string]any{"type": "summary_text", "text": cand.reasoning.String()}},
		})
	}
	if cand.text.Len() > 0 {
		output = append(output, map[string]any{
			"id":   fmt.Sprintf("msg_%d", time.Now().UnixNano()),
			"type": "message",
			"role": "assistant",
			"content": []any{
				map[string]any{"type": "output_text", "text": cand.text.String()},
			},
		})
	}
	for _, index := range sortedToolIndexes(cand.toolCalls) {
		tool := cand.toolCalls[index]
		if strings.TrimSpace(tool.name) == "" {
			continue
		}
		name, namespace := splitNamespacedTool(tool.name, "")
		callID := tool.id
		if callID == "" {
			callID = fmt.Sprintf("call_%d", index)
		}
		argsText := strings.TrimSpace(tool.arguments)
		if argsText == "" {
			argsText = "{}"
		}
		item := map[string]any{
			"id":        fmt.Sprintf("fc_%d_%d", time.Now().UnixNano(), index),
			"call_id":   callID,
			"type":      "function_call",
			"name":      name,
			"arguments": argsText,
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
	if cand.finishReason != nil && !IsNormalNeutralFinishReason(cand.finishReason) {
		payload["status"] = "incomplete"
		reason := "unknown"
		switch NeutralFinishReason(cand.finishReason) {
		case "MAX_TOKENS":
			reason = "max_output_tokens"
		case "SAFETY":
			reason = "content_filter"
		}
		payload["incomplete_details"] = map[string]any{"reason": reason}
	}
	return json.Marshal(payload)
}

func geminiFinishReasonFor(cand *aggregatedCandidate) string {
	if len(cand.toolCalls) > 0 && IsNormalNeutralFinishReason(cand.finishReason) {
		return "TOOL_CALL"
	}
	return NeutralFinishReason(cand.finishReason)
}

func sortedToolIndexes(tools map[int]*geminiPendingTool) []int {
	indexes := make([]int, 0, len(tools))
	for index := range tools {
		indexes = append(indexes, index)
	}
	slices.Sort(indexes)
	return indexes
}
