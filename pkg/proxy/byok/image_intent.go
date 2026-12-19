package byok

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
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
	ResponseModalities      json.RawMessage `json:"responseModalities"`
	ResponseModalitiesSnake json.RawMessage `json:"response_modalities"`
	OutputModalities        json.RawMessage `json:"outputModalities"`
	OutputModalitiesSnake   json.RawMessage `json:"output_modalities"`
}

func (m *modalityFieldSet) firstPresent() json.RawMessage {
	if m == nil {
		return nil
	}
	for _, v := range [...]json.RawMessage{m.ResponseModalities, m.ResponseModalitiesSnake, m.OutputModalities, m.OutputModalitiesSnake} {
		if len(v) > 0 && !bytes.Equal(v, []byte("null")) {
			return v
		}
	}
	return nil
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
// 采用轻量结构体跳过 contents/messages 大数组，仅解码实际生效的模态字段。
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

	for _, src := range []*modalityFieldSet{payload.GenerationConfig, &payload.modalityFieldSet, &env.modalityFieldSet} {
		if raw := src.firstPresent(); len(raw) > 0 {
			return containsImageModality(raw)
		}
	}
	return false
}

// 数组中非字符串项不影响其他模态，字符串形态按逗号拆分。
func containsImageModality(raw json.RawMessage) bool {
	isImage := func(s string) bool {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "image", "images":
			return true
		}
		return false
	}
	if raw[0] == '[' {
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return false
		}
		for _, item := range items {
			var modality string
			if json.Unmarshal(item, &modality) == nil && isImage(modality) {
				return true
			}
		}
		return false
	}
	var list string
	if json.Unmarshal(raw, &list) != nil {
		return false
	}
	for part := range strings.SplitSeq(list, ",") {
		if isImage(part) {
			return true
		}
	}
	return false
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
