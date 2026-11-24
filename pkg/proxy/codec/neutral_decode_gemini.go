package codec

import (
	"encoding/json"
	"fmt"
)

// Gemini GenerateContent 上游响应解码。
//
// candidates[].content.parts（text / thought / functionCall / inlineData）与 usageMetadata。

// DecodeGeminiChunk 解析单个 Gemini SSE data 负载。
func DecodeGeminiChunk(data []byte) ([]NeutralChunk, error) {
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("Gemini 分片不是合法 JSON: %w", err)
	}
	return decodeGeminiPayload(root), nil
}

// DecodeGeminiResponse 解析 Gemini 非流式响应体。
func DecodeGeminiResponse(data []byte) ([]NeutralChunk, error) {
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("Gemini 响应不是合法 JSON: %w", err)
	}
	return decodeGeminiPayload(root), nil
}

func decodeGeminiPayload(root map[string]any) []NeutralChunk {
	chunks := make([]NeutralChunk, 0, 4)

	if errObj, ok := mapValue(root, "error"); ok {
		return []NeutralChunk{{
			Kind:       NeutralChunkError,
			ErrMessage: stringValue(errObj, "message"),
			ErrStatus:  intValueOr(errObj, 502, "code", "status"),
		}}
	}
	if model := stringValue(root, "modelVersion"); model != "" {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkMetadata, ModelID: model})
	}
	if feedback, ok := mapValue(root, "promptFeedback"); ok {
		if reason := stringValue(feedback, "blockReason"); reason != "" {
			return []NeutralChunk{{
				Kind:       NeutralChunkError,
				ErrMessage: "Gemini 安全策略阻断: " + reason,
				ErrStatus:  422,
			}}
		}
	}

	for _, candidateItem := range arrayValue(root, "candidates") {
		candidate, ok := candidateItem.(map[string]any)
		if !ok {
			continue
		}
		if content, ok := mapValue(candidate, "content"); ok {
			for partIdx, partItem := range arrayValue(content, "parts") {
				part, ok := partItem.(map[string]any)
				if !ok {
					continue
				}
				if fc, ok := mapValue(part, "functionCall", "function_call"); ok {
					args, _ := json.Marshal(fc["args"])
					chunks = append(chunks, NeutralChunk{
						Kind:       NeutralChunkToolCall,
						ToolIndex:  partIdx,
						ToolID:     stringValue(fc, "id"),
						ToolName:   stringValue(fc, "name"),
						ArgsText:   string(args),
						IsComplete: true,
					})
					continue
				}
				if inline, ok := mapValue(part, "inlineData", "inline_data"); ok {
					mimeType := firstStringValue([]string{"mimeType", "mime_type"}, inline)
					if mimeType == "" {
						mimeType = "application/octet-stream"
					}
					chunks = append(chunks, NeutralChunk{
						Kind:     NeutralChunkInlineData,
						MimeType: mimeType,
						Data:     stringValue(inline, "data"),
					})
					continue
				}
				text, hasText := part["text"].(string)
				thought, _ := part["thought"].(bool)
				signature := firstStringValue([]string{"thoughtSignature", "thought_signature"}, part)
				if !hasText && signature == "" {
					continue
				}
				if thought {
					chunk := NeutralChunk{Kind: NeutralChunkReasoning, Text: text}
					if signature != "" {
						sig := signature
						chunk.Signature = &sig
					}
					chunks = append(chunks, chunk)
					continue
				}
				if text != "" {
					chunks = append(chunks, NeutralChunk{Kind: NeutralChunkText, Text: text})
				}
			}
		}
		if reason := stringValue(candidate, "finishReason"); reason != "" {
			finish := reason
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkCompleted, FinishReason: &finish})
		}
	}

	usage := geminiUsageFromRoot(root)
	if usage != nil {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkCompleted, Usage: usage})
	}
	return chunks
}

func geminiUsageFromRoot(root map[string]any) *NeutralUsage {
	metadata, ok := mapValue(root, "usageMetadata")
	if !ok {
		return nil
	}
	result := &NeutralUsage{OutputExcludesReasoning: true}
	if v, ok := int64Value(metadata, "promptTokenCount", "prompt_token_count"); ok {
		result.InputTokens = &v
	}
	if v, ok := int64Value(metadata, "candidatesTokenCount", "candidates_token_count"); ok {
		result.OutputTokens = &v
	}
	if v, ok := int64Value(metadata, "thoughtsTokenCount", "thoughts_token_count"); ok {
		result.ReasoningTokens = &v
	}
	if v, ok := int64Value(metadata, "cachedContentTokenCount", "cached_content_token_count"); ok {
		result.CacheReadTokens = &v
	}
	if v, ok := int64Value(metadata, "totalTokenCount", "total_token_count"); ok {
		result.TotalTokens = &v
	}
	return result
}

// GeminiUsageFromRoot 解析 Gemini 响应根对象中的 usageMetadata。
func GeminiUsageFromRoot(root map[string]any) *NeutralUsage {
	return geminiUsageFromRoot(root)
}
