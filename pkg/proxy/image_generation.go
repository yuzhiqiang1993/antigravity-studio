package proxy

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// OpenAI 生图链路。
//
// 对齐 CMP `OpenAiImageHandler`：当宿主声明 IMAGE 输出模态时，
// 请求改写为 `/images/generations`，响应解析为中立内联图片分片。

// IsImageIntent 判定是否请求图片输出。
func IsImageIntent(req *NeutralRequest) bool {
	for _, modality := range req.OutputModalities {
		if modality == "image" || modality == "images" {
			return true
		}
	}
	return false
}

// BuildOpenAIImageRequest 构造 OpenAI 生图请求体。
func BuildOpenAIImageRequest(req *NeutralRequest, providerModel string) ([]byte, error) {
	prompt := imagePromptOf(req)
	if strings.TrimSpace(prompt) == "" {
		return nil, fmt.Errorf("生图请求缺少文本提示词")
	}
	body := map[string]any{
		"model":           providerModel,
		"prompt":          prompt,
		"n":               1,
		"size":            "1024x1024",
		"response_format": "b64_json",
	}
	mergeExtraBodyWithProtection(body, req.ExtraBody, map[string]struct{}{
		"model": {}, "prompt": {}, "n": {}, "response_format": {},
	})
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("序列化生图请求失败: %w", err)
	}
	return raw, nil
}

// BuildOpenAIImageEndpoint 返回生图端点（基于 Provider BaseURL）。
func BuildOpenAIImageEndpoint(provider model.Provider) (string, error) {
	base := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	if base == "" {
		return "", fmt.Errorf("provider %s 未配置 base_url", provider.ID)
	}
	if strings.HasSuffix(base, "/images/generations") {
		return base, nil
	}
	return base + "/images/generations", nil
}

// DecodeOpenAIImageResponse 解析生图响应为中立分片。
func DecodeOpenAIImageResponse(data []byte) ([]NeutralChunk, error) {
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("生图响应不是合法 JSON: %w", err)
	}
	if errObj, ok := mapValue(root, "error"); ok {
		return []NeutralChunk{{
			Kind:       NeutralChunkError,
			ErrMessage: stringValue(errObj, "message"),
			ErrStatus:  502,
		}}, nil
	}

	chunks := make([]NeutralChunk, 0, 2)
	for _, item := range arrayValue(root, "data") {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		b64 := stringValue(entry, "b64_json")
		if b64 == "" {
			continue
		}
		chunks = append(chunks, NeutralChunk{
			Kind:     NeutralChunkInlineData,
			MimeType: "image/png",
			Data:     b64,
		})
	}
	if len(chunks) == 0 {
		return nil, fmt.Errorf("生图响应中没有可用的 b64_json 图片数据")
	}
	finish := "stop"
	chunks = append(chunks, NeutralChunk{Kind: NeutralChunkCompleted, FinishReason: &finish})
	return chunks, nil
}

// imagePromptOf 从最后一条用户消息提取生图提示词。
func imagePromptOf(req *NeutralRequest) string {
	for i := len(req.Messages) - 1; i >= 0; i-- {
		if req.Messages[i].Role != NeutralRoleUser {
			continue
		}
		var parts []string
		for _, content := range req.Messages[i].Contents {
			if content.Kind == NeutralContentText && content.Text != "" {
				parts = append(parts, content.Text)
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, "\n")
		}
	}
	return req.SystemPrompt
}
