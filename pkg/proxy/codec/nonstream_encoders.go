package codec

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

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
