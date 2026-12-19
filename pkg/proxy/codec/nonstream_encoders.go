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
	if cand.reasoning.Len() > 0 {
		return nil, fmt.Errorf("无法合成可回放的 Anthropic thinking（缺少有效签名）")
	}
	content := make([]anthropicBlock, 0, 1+len(cand.tools))
	if cand.text.Len() > 0 {
		content = append(content, anthropicBlock{Type: "text", Text: new(cand.text.String())})
	}
	for _, tool := range cand.tools {
		content = append(content, anthropicBlock{Type: "tool_use", ID: &tool.id, Name: &tool.name, Input: tool.input})
	}
	usage := anthropicTokens{Input: new(anthropicInput(agg.usage)), Output: inclusiveOutputTokens(agg.usage)}
	if agg.usage != nil {
		usage.CacheRead = agg.usage.CacheReadTokens
		usage.CacheWrite = agg.usage.CacheWriteTokens
	}
	stop := anthropicStopReason(cand.finishReason, len(cand.toolCalls) > 0, "stop")
	return json.Marshal(anthropicMessage{
		ID: fmt.Sprintf("msg_%d", time.Now().UnixNano()), Type: "message", Role: "assistant", Model: agg.modelID,
		Content: content, StopReason: &stop, Usage: usage,
	})
}

// encodeResponsesNonStream 生成 Responses 非流式响应体。
func encodeResponsesNonStream(agg *aggregatedNeutral) ([]byte, error) {
	cands := agg.candidates
	if len(cands) > 1 {
		return nil, fmt.Errorf("下游 OpenAI Responses 协议不支持多候选响应 (%d 个候选)", len(cands))
	}
	cand := cands[0]
	output := make([]responseOutput, 0, len(cand.tools)+2)
	if cand.reasoning.Len() > 0 {
		output = append(output, responseOutput{ID: fmt.Sprintf("rs_%d", time.Now().UnixNano()), Type: "reasoning",
			Summary: []responsePart{{Type: "summary_text", Text: cand.reasoning.String()}}})
	}
	if cand.text.Len() > 0 {
		output = append(output, responseOutput{ID: fmt.Sprintf("msg_%d", time.Now().UnixNano()), Type: "message", Role: "assistant",
			Content: []responsePart{{Type: "output_text", Text: cand.text.String()}}})
	}
	for _, tool := range cand.tools {
		name, namespace := splitNamespacedTool(tool.name, "")
		callID := tool.id
		if callID == "" {
			callID = fmt.Sprintf("call_%d", tool.index)
		}
		output = append(output, responseOutput{
			ID: fmt.Sprintf("fc_%d_%d", time.Now().UnixNano(), tool.index), CallID: callID, Type: "function_call",
			Name: &name, Namespace: namespace, Arguments: new(tool.argsText()), Status: "completed",
		})
	}
	id := fmt.Sprintf("resp_%d", time.Now().UnixNano())
	return json.Marshal(finalResponse(id, agg.modelID, output, cand.finishReason, agg.usage))
}

func geminiFinishReasonFor(cand *aggregatedCandidate) string {
	if len(cand.toolCalls) > 0 && IsNormalNeutralFinishReason(cand.finishReason) {
		return "TOOL_CALL"
	}
	return NeutralFinishReason(cand.finishReason)
}
