package codec

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// Gemini GenerateContent 上游响应解码。
//
// candidates[].content.parts（text / thought / functionCall / inlineData）与 usageMetadata。

// DecodeGeminiChunk 解析单个 Gemini SSE data 负载。
func DecodeGeminiChunk(data []byte) ([]NeutralChunk, error) {
	root, err := unmarshalJSONObject(data, "Gemini 分片不是合法 JSON")
	if err != nil {
		return nil, err
	}
	return decodeGeminiPayload(root), nil
}

// DecodeGeminiResponse 解析 Gemini 非流式响应体。
func DecodeGeminiResponse(data []byte) ([]NeutralChunk, error) {
	root, err := unmarshalJSONObject(data, "Gemini 响应不是合法 JSON")
	if err != nil {
		return nil, err
	}
	return decodeGeminiPayload(root), nil
}

func decodeGeminiPayload(root jsonwire.Object) []NeutralChunk {
	chunks := make([]NeutralChunk, 0, 4)

	if errObj, ok := root.LookupObject("error"); ok {
		return []NeutralChunk{neutralErrorChunk(errObj, "code", "status")}
	}
	if model, respID := root.Text("modelVersion"), root.Text("responseId"); model != "" || respID != "" {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkMetadata, ModelID: model, ResponseID: respID})
	}
	if feedback, ok := root.LookupObject("promptFeedback"); ok {
		if reason := feedback.Text("blockReason"); reason != "" {
			return []NeutralChunk{{
				Kind:       NeutralChunkError,
				ErrMessage: "Gemini 安全策略阻断: " + reason,
				ErrStatus:  422,
			}}
		}
	}

	for _, candidateItem := range root.Array("candidates") {
		candidate, ok := jsonwire.AsObject(candidateItem)
		if !ok {
			continue
		}
		if content, ok := candidate.LookupObject("content"); ok {
			for partIdx, partItem := range content.Array("parts") {
				part, ok := jsonwire.AsObject(partItem)
				if !ok {
					continue
				}
				if fc, ok := part.LookupObject("functionCall", "function_call"); ok {
					args := jsonwire.CompactValue(fc["args"])
					chunks = append(chunks, NeutralChunk{
						Kind:       NeutralChunkToolCall,
						ToolIndex:  partIdx,
						ToolID:     fc.Text("id"),
						ToolName:   fc.Text("name"),
						ArgsText:   args,
						IsComplete: true,
					})
					continue
				}
				if inline, ok := part.LookupObject("inlineData", "inline_data"); ok {
					mimeType := inline.SelectedString("mimeType", "mime_type")
					if mimeType == "" {
						mimeType = model.ContentTypeBinary
					}
					chunks = append(chunks, NeutralChunk{
						Kind:     NeutralChunkInlineData,
						MimeType: mimeType,
						Data:     inline.Text("data"),
					})
					continue
				}
				text, hasText := part.String("text")
				thought, _ := part.Bool("thought")
				signature := part.SelectedString("thoughtSignature", "thought_signature")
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
		if reason := candidate.Text("finishReason"); reason != "" {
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

func geminiUsageFromRoot(root jsonwire.Object) *NeutralUsage {
	metadata, ok := root.LookupObject("usageMetadata")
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
func GeminiUsageFromRoot(root jsonwire.Object) *NeutralUsage {
	return geminiUsageFromRoot(root)
}
