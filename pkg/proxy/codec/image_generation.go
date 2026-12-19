package codec

import (
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// OpenAI 生图链路。
//
// 当宿主声明 IMAGE 输出模态时，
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

type imageRequest struct {
	Model          string `json:"model"`
	N              int    `json:"n"`
	Prompt         string `json:"prompt"`
	ResponseFormat string `json:"response_format"`
	Size           string `json:"size"`
}

// BuildOpenAIImageRequest 构造 OpenAI 生图请求体。
func BuildOpenAIImageRequest(req *NeutralRequest, providerModel string) ([]byte, error) {
	prompt := imagePromptOf(req)
	if strings.TrimSpace(prompt) == "" {
		return nil, fmt.Errorf("生图请求缺少文本提示词")
	}
	body := imageRequest{Model: providerModel, Prompt: prompt, N: 1, Size: "1024x1024", ResponseFormat: "b64_json"}
	raw, err := marshalProviderRequest(body, req.ExtraBody, map[string]struct{}{"model": {}, "prompt": {}, "n": {}, "response_format": {}})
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
	root, err := unmarshalJSONObject(data, "生图响应不是合法 JSON")
	if err != nil {
		return nil, err
	}
	if errObj, ok := root.LookupObject("error"); ok {
		return []NeutralChunk{neutralErrorChunk(errObj)}, nil
	}

	chunks := make([]NeutralChunk, 0, 2)
	for _, item := range root.Array("data") {
		entry, ok := jsonwire.AsObject(item)
		if !ok {
			continue
		}
		b64 := entry.Text("b64_json")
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
