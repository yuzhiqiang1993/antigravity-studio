package model

import "strings"

// TitleModelOption 辅助模型（会话标题与提示词优化）下拉项。
type TitleModelOption struct {
	ID           string `json:"id"`
	DisplayName  string `json:"display_name"`
	GroupName    string `json:"group_name"`
	VariantLabel string `json:"variant_label,omitempty"`
	IsDefault    bool   `json:"is_default,omitempty"` // 未手选时实际使用的官方默认模型。
}

// IsShortPlaceholderModelID 判断规范化模型 ID 是否为简短占位符（如 m18）。
func IsShortPlaceholderModelID(norm string) bool {
	if len(norm) < 2 || norm[0] != 'm' {
		return false
	}
	for i := 1; i < len(norm); i++ {
		if norm[i] < '0' || norm[i] > '9' {
			return false
		}
	}
	return true
}

// SplitModelName 从 `Name (Variant)` 拆出基础名与档位标签。
func SplitModelName(rawName string) (baseName string, variantLabel string) {
	trimmed := strings.TrimSpace(rawName)
	if trimmed == "" {
		return "", ""
	}
	open := strings.LastIndex(trimmed, "(")
	if open < 0 || !strings.HasSuffix(trimmed, ")") {
		return trimmed, ""
	}
	base := strings.TrimSpace(trimmed[:open])
	label := strings.TrimSpace(trimmed[open+1 : len(trimmed)-1])
	if base == "" {
		return trimmed, ""
	}
	return base, label
}

// HasNonTextTitleModality 判断模型标识或名称是否包含图像/语音/视频/向量等非文本标题生成模态词。
func HasNonTextTitleModality(values ...string) bool {
	for _, raw := range values {
		tokens := strings.FieldsFunc(strings.ToLower(raw), func(r rune) bool {
			return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'))
		})
		for _, tok := range tokens {
			switch tok {
			case "image", "imagen", "tts", "veo", "embedding", "whisper", "audio", "speech", "video":
				return true
			}
		}
	}
	return false
}
