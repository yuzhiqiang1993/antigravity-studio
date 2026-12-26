package model

import "strings"

const (
	LanguageChinese = "zh-CN"
	LanguageEnglish = "en-US"
)

// 和前端 LANGUAGE_OPTIONS 保持一致。同语种存在多个地区版本时，首项是缺省值。
var studioLanguages = [...]string{LanguageChinese, LanguageEnglish}

// ResolveStudioDefaultLanguage 接受系统区域名和 BCP 47 标签。未提供界面翻译的语种使用英文。
func ResolveStudioDefaultLanguage(raw string) string {
	for _, tag := range studioLanguages {
		if tag == raw {
			return tag
		}
	}
	s := strings.TrimSpace(raw)
	if i := strings.IndexAny(s, ".@:"); i >= 0 {
		s = s[:i]
	}
	s = strings.ReplaceAll(s, "_", "-")
	primary, _, _ := strings.Cut(s, "-")
	fallback := ""
	for _, tag := range studioLanguages {
		if strings.EqualFold(tag, s) {
			return tag
		}
		base, _, _ := strings.Cut(tag, "-")
		if fallback == "" && strings.EqualFold(primary, base) {
			fallback = tag
		}
	}
	if fallback != "" {
		return fallback
	}
	return LanguageEnglish
}

// NormalizeStudioLanguage 保留旧调用方未传语言时的中文默认值。系统语言检测另走 ResolveStudioDefaultLanguage。
func NormalizeStudioLanguage(lang string) string {
	if strings.TrimSpace(lang) == "" {
		return LanguageChinese
	}
	return ResolveStudioDefaultLanguage(lang)
}

// IsChineseLanguage 用于区分中文和英文的内容规则，例如标题长度与提示词模板。
func IsChineseLanguage(lang string) bool {
	tag := NormalizeStudioLanguage(lang)
	return tag == "zh" || strings.HasPrefix(tag, "zh-")
}

// LocalizedMessage 按界面语言保存同一条文案。新语种缺少这条翻译时使用英文。
type LocalizedMessage map[string]string

func (m LocalizedMessage) Text(lang string) string {
	if text, ok := m[NormalizeStudioLanguage(lang)]; ok {
		return text
	}
	return m[LanguageEnglish]
}
