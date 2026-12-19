package codec

import (
	"encoding/json"
	"fmt"
	"time"
)

func encodeGeminiNonStream(agg *aggregatedNeutral, cloudCode bool) ([]byte, error) {
	candidates := make([]geminiCandidate, 0, len(agg.candidates))
	for _, cand := range agg.candidates {
		parts := cand.geminiParts
		if parts == nil {
			parts = []geminiPart{}
		}
		for i := range cand.images {
			parts = append(parts, geminiPart{InlineData: &cand.images[i]})
		}
		for _, tool := range cand.tools {
			call := &geminiFunctionCall{Args: tool.input, ID: tool.id, Name: tool.name}
			parts = append(parts, geminiPart{FunctionCall: call})
		}
		candidates = append(candidates, modelCandidate(cand.index, parts, geminiFinishReasonFor(cand)))
	}
	payload := geminiResponse{Candidates: candidates, ModelVersion: agg.modelID, ResponseID: agg.responseID, Usage: geminiUsageMetadata(agg.usage)}
	return payload.marshal(cloudCode)
}

func encodeOpenAINonStream(agg *aggregatedNeutral) ([]byte, error) {
	choices := make([]chatChoice, 0, len(agg.candidates))
	for _, cand := range agg.candidates {
		message := &chatMessage{Role: "assistant", Reasoning: cand.reasoning.String()}
		if cand.text.Len() > 0 || len(cand.tools) == 0 {
			message.Content = new(cand.text.String())
		}
		for _, tool := range cand.tools {
			message.ToolCalls = append(message.ToolCalls, chatToolCall{ID: tool.id, Type: "function", Function: chatFunction{Name: tool.name, Arguments: tool.argsText()}})
		}
		choices = append(choices, chatChoice{Index: cand.index, Message: message, FinishReason: new(openAIFinishReason(cand.finishReason))})
	}
	return json.Marshal(chatResponse{ID: fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano()), Object: "chat.completion", Created: time.Now().Unix(), Model: agg.modelID, Choices: choices, Usage: openAIUsagePayload(agg.usage)})
}

// encodeAnthropicNonStream 生成 Anthropic Messages 非流式响应体。
func encodeAnthropicNonStream(agg *aggregatedNeutral) ([]byte, error) {
	cands := agg.candidates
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
	for _, tool := range cand.tools {
		content = append(content, map[string]any{
			"type":  "tool_use",
			"id":    tool.id,
			"name":  tool.name,
			"input": tool.input,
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
	cands := agg.candidates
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
	for _, tool := range cand.tools {
		index := tool.index
		name, namespace := splitNamespacedTool(tool.name, "")
		callID := tool.id
		if callID == "" {
			callID = fmt.Sprintf("call_%d", index)
		}
		argsText := tool.argsText()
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
