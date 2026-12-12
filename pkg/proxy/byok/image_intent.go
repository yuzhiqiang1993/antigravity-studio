package byok

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
)

// officialImageKeywords 官方生图模型关键词。
var officialImageKeywords = []string{
	"flash-image", "imagen", "nano-banana", "image-generation", "image_generation",
	"text-to-image", "text2image", "image-to-image", "image2image", "text-to-video",
	"text2video", "dall-e", "dalle", "gpt-image", "gpt_image", "flux", "midjourney",
	"sdxl", "stable-diffusion", "stable_diffusion", "stable-image", "recraft", "ideogram",
	"kling", "cogview", "grok-imagine", "imagine", "hunyuan-image", "hunyuan-video",
	"doubao-image", "wanx",
}

type modalityFieldSet struct {
	ResponseModalities      any `json:"responseModalities"`
	ResponseModalitiesSnake any `json:"response_modalities"`
	OutputModalities        any `json:"outputModalities"`
	OutputModalitiesSnake   any `json:"output_modalities"`
}

func (m *modalityFieldSet) firstPresent() (any, bool) {
	if m == nil {
		return nil, false
	}
	for _, v := range []any{
		m.ResponseModalities,
		m.ResponseModalitiesSnake,
		m.OutputModalities,
		m.OutputModalitiesSnake,
	} {
		if v != nil {
			return v, true
		}
	}
	return nil, false
}

type modalityContainer struct {
	modalityFieldSet
	GenerationConfig *modalityFieldSet `json:"generationConfig"`
}

type modalityRequestEnvelope struct {
	modalityContainer
	Request *modalityContainer `json:"request"`
}

// RequestWantsImageOutput 从请求体判断是否显式要求图片输出。
//
// 取值顺序：generationConfig -> payload 顶层 -> root，
// 支持数组与逗号分隔字符串两种形态。
// 采用轻量结构体跳过 contents/messages 大数组，避免全量反序列化 map[string]any 导致内存放大。
func RequestWantsImageOutput(body []byte) bool {
	if len(body) == 0 {
		return false
	}
	if !requestctx.ContainsFoldASCII(body, "modalities") && !bytes.Contains(body, []byte(`\u`)) {
		return false
	}
	var env modalityRequestEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return false
	}

	payload := &env.modalityContainer
	if env.Request != nil {
		payload = env.Request
	}

	var raw any
	for _, src := range []*modalityFieldSet{payload.GenerationConfig, &payload.modalityFieldSet, &env.modalityFieldSet} {
		if v, ok := src.firstPresent(); ok {
			raw = v
			break
		}
	}
	for _, v := range normalizeModalityValues(raw) {
		switch v {
		case "image", "images":
			return true
		}
	}
	return false
}

// normalizeModalityValues 把模态字段归一化为小写字符串列表。
func normalizeModalityValues(raw any) []string {
	switch v := raw.(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, strings.ToLower(strings.TrimSpace(s)))
			}
		}
		return out
	case string:
		parts := strings.Split(v, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			out = append(out, strings.ToLower(strings.TrimSpace(p)))
		}
		return out
	}
	return nil
}

// IsOfficialImageModelID 判定请求 ID 是否为官方生图模型。
func IsOfficialImageModelID(modelID string) bool {
	lower := strings.ToLower(modelID)
	for _, kw := range officialImageKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	imageIndex := strings.Index(lower, "image")
	if imageIndex < 0 {
		return false
	}
	suffix := strings.TrimLeft(lower[imageIndex+len("image"):], "-_ ")
	if suffix == "" {
		return false
	}
	first := suffix[0]
	return (first >= '0' && first <= '9') || first == 'v'
}
