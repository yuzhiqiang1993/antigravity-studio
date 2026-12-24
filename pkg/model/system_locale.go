package model

import "strings"

// ResolveStudioDefaultLanguage 将原始系统语言标识归一为 Studio 初始界面语言：
// 1. 中文系统（zh / zh-CN / zh-TW / zh-HK / zh-Hans / zh-Hant 等）返回 "zh-CN"；
// 2. 英文、日语、韩语及其他语种统一优先返回 "en-US"。
func ResolveStudioDefaultLanguage(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "en-US"
	}
	if idx := strings.IndexAny(s, ".@:"); idx >= 0 {
		s = s[:idx]
	}
	s = strings.ToLower(strings.ReplaceAll(s, "_", "-"))
	primary, _, _ := strings.Cut(s, "-")
	if primary == "zh" {
		return "zh-CN"
	}
	return "en-US"
}
