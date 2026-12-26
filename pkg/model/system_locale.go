package model

import (
	_ "embed"
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

const (
	LanguageChinese = "zh-CN"
	LanguageEnglish = "en-US"
)

//go:embed studio_languages.json
var studioLanguageJSON []byte

var studioLanguageTags, studioLanguages = loadStudioLanguageTags()

// StudioLanguages 供 CLI 和 MCP 生成可选语言说明，不包含只在系统检测时使用的别名。
func StudioLanguages() []string { return slices.Clone(studioLanguages) }

func loadStudioLanguageTags() (map[string]string, []string) {
	var languages map[string]struct{ Aliases []string }
	if err := json.Unmarshal(studioLanguageJSON, &languages); err != nil {
		panic(err)
	}
	tags := make(map[string]string)
	for language, spec := range languages {
		for _, tag := range append(spec.Aliases, language) {
			tags[strings.ToLower(tag)] = language
		}
	}
	return tags, slices.Sorted(maps.Keys(languages))
}

// ResolveStudioDefaultLanguage 从完整标签逐级回退，例如 zh_Hant_HK.UTF-8 → zh-Hant → zh-TW。
func ResolveStudioDefaultLanguage(raw string) string {
	tag := strings.TrimSpace(raw)
	if i := strings.IndexAny(tag, ".@:"); i >= 0 {
		tag = tag[:i]
	}
	tag = strings.ToLower(strings.ReplaceAll(tag, "_", "-"))
	for {
		if language, ok := studioLanguageTags[tag]; ok {
			return language
		}
		i := strings.LastIndexByte(tag, '-')
		if i < 0 {
			return LanguageEnglish
		}
		tag = tag[:i]
	}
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
	language := NormalizeStudioLanguage(lang)
	if text, ok := m[language]; ok {
		return text
	}
	if language == "zh-TW" && m[LanguageChinese] != "" {
		return m[LanguageChinese]
	}
	return m[LanguageEnglish]
}
