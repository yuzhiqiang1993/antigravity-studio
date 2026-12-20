package themes

import (
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	LocaleEN   = "en"
	LocaleZHCN = "zh-CN"

	maxLocaleLabelKeys = 64
	maxLocaleTextRunes = 400
)

// NormalizeLocaleTag 将语言标识规范为受支持的双语白名单标签（仅允许 "en" 或 "zh-CN"）。
// 所有 zh*（含 zh / zh-CN / zh-Hans / zh-TW 等）归一为 "zh-CN"，所有 en*（含 en / en-US / en-GB 等）归一为 "en"，
// 其他语种返回空串并由调用方拒绝或忽略。
func NormalizeLocaleTag(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if idx := strings.IndexAny(s, ".@:"); idx >= 0 {
		s = s[:idx]
	}
	s = strings.ToLower(strings.ReplaceAll(s, "_", "-"))
	primary, _, _ := strings.Cut(s, "-")
	switch primary {
	case "zh":
		return LocaleZHCN
	case "en":
		return LocaleEN
	default:
		return ""
	}
}

// LocaleFallbackChain 生成目标语言的解析回退链（仅在 zh-CN 与 en 之间，始终以 en 兜底）。
func LocaleFallbackChain(rawLocale string) []string {
	if NormalizeLocaleTag(rawLocale) == LocaleZHCN {
		return []string{LocaleZHCN, LocaleEN}
	}
	return []string{LocaleEN}
}

// SanitizeThemeI18n 规范化并裁剪主题多语言字典，仅保留受支持的 "en" 与 "zh-CN" 条目。
func SanitizeThemeI18n(raw map[string]model.ThemeLocaleEntry) map[string]model.ThemeLocaleEntry {
	if len(raw) == 0 {
		return nil
	}
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	out := make(map[string]model.ThemeLocaleEntry, 2)
	for _, k := range keys {
		normKey := NormalizeLocaleTag(k)
		if normKey == "" {
			continue
		}
		entry := sanitizeLocaleEntry(raw[k])
		if isLocaleEntryEmpty(entry) {
			continue
		}
		if existing, exists := out[normKey]; exists {
			out[normKey] = mergeLocaleEntry(existing, entry)
		} else {
			out[normKey] = entry
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// CloneThemeI18n 深拷贝主题多语言字典，避免跨缓存或跨 goroutine 共享可变 map。
func CloneThemeI18n(src map[string]model.ThemeLocaleEntry) map[string]model.ThemeLocaleEntry {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]model.ThemeLocaleEntry, len(src))
	for k, v := range src {
		copied := model.ThemeLocaleEntry{
			DisplayName: v.DisplayName,
			Description: v.Description,
		}
		if len(v.Labels) > 0 {
			copied.Labels = make(map[string]string, len(v.Labels))
			for lk, lv := range v.Labels {
				copied.Labels[lk] = lv
			}
		}
		out[k] = copied
	}
	return out
}

// MergeThemeI18n 合并两组多语言字典（后者覆盖前者非空字段），仅保留受支持的中英文键。
func MergeThemeI18n(base, overlay map[string]model.ThemeLocaleEntry) map[string]model.ThemeLocaleEntry {
	cleanBase := SanitizeThemeI18n(base)
	cleanOverlay := SanitizeThemeI18n(overlay)
	if len(cleanBase) == 0 && len(cleanOverlay) == 0 {
		return nil
	}
	out := CloneThemeI18n(cleanBase)
	if out == nil {
		out = make(map[string]model.ThemeLocaleEntry, len(cleanOverlay))
	}
	for k, v := range cleanOverlay {
		if cur, ok := out[k]; ok {
			out[k] = mergeLocaleEntry(cur, v)
		} else {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ResolveLocalizedPackTexts 按中/英回退链解析主题包在目标语言下的展示名与简介。
func ResolveLocalizedPackTexts(
	i18n map[string]model.ThemeLocaleEntry,
	fallbackDisplay, fallbackDesc, targetLocale string,
) (displayName, description string) {
	for _, tag := range LocaleFallbackChain(targetLocale) {
		entry, ok := lookupLocaleEntry(i18n, tag)
		if !ok {
			continue
		}
		if displayName == "" && entry.DisplayName != "" {
			displayName = entry.DisplayName
		}
		if description == "" && entry.Description != "" {
			description = entry.Description
		}
		if displayName != "" && description != "" {
			break
		}
	}
	if displayName == "" {
		displayName = strings.TrimSpace(fallbackDisplay)
	}
	if description == "" {
		description = strings.TrimSpace(fallbackDesc)
	}
	return displayName, description
}

// ResolveLocalizedVariantLabel 解析指定变体在目标语言下应使用的宿主预设 label。
// 匹配顺序：labels[variantID] -> labels[mode] -> labels["*"] -> entry.DisplayName -> fallbackLabel。
func ResolveLocalizedVariantLabel(
	i18n map[string]model.ThemeLocaleEntry,
	variantID, mode, fallbackLabel, targetLocale string,
) string {
	normMode := normalizeMode(mode)
	cleanID := strings.TrimSpace(variantID)
	for _, tag := range LocaleFallbackChain(targetLocale) {
		entry, ok := lookupLocaleEntry(i18n, tag)
		if !ok {
			continue
		}
		if lbl := pickLabelFromEntry(entry, cleanID, normMode); lbl != "" {
			return lbl
		}
	}
	return strings.TrimSpace(fallbackLabel)
}

// CollectI18nSearchAliases 汇总中英文展示名、变体标签与简介，支持前端跨语言搜索。
func CollectI18nSearchAliases(i18n map[string]model.ThemeLocaleEntry, extra ...string) []string {
	if len(i18n) == 0 && len(extra) == 0 {
		return nil
	}
	seen := make(map[string]bool)
	var aliases []string
	add := func(s string) {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			return
		}
		key := strings.ToLower(trimmed)
		if seen[key] {
			return
		}
		seen[key] = true
		aliases = append(aliases, trimmed)
	}
	for _, s := range extra {
		add(s)
	}
	for _, k := range []string{LocaleEN, LocaleZHCN} {
		entry, ok := lookupLocaleEntry(i18n, k)
		if !ok {
			continue
		}
		add(entry.DisplayName)
		add(entry.Description)
		if len(entry.Labels) > 0 {
			lKeys := make([]string, 0, len(entry.Labels))
			for lk := range entry.Labels {
				lKeys = append(lKeys, lk)
			}
			sort.Strings(lKeys)
			for _, lk := range lKeys {
				add(entry.Labels[lk])
			}
		}
	}
	if len(aliases) == 0 {
		return nil
	}
	return aliases
}

// CollectAllKnownLabels 收集主题包中英文出现过的全部预设 label（用于判断宿主主题是否被用户手工改名）。
func CollectAllKnownLabels(i18n map[string]model.ThemeLocaleEntry, extra ...string) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(s string) {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			return
		}
		key := strings.ToLower(trimmed)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, trimmed)
	}
	for _, s := range extra {
		add(s)
	}
	for _, entry := range i18n {
		add(entry.DisplayName)
		for _, lv := range entry.Labels {
			add(lv)
		}
	}
	return out
}

// ResolveHostLocaleTag 结合 Studio 实验开关、宿主 app_storage.json 与系统首选语言，
// 解析 Antigravity App 当前实际使用的语言标签（仅返回 "zh-CN" 或 "en"）。
func ResolveHostLocaleTag(studioExpEnabled bool, studioOverrides map[string]bool, appStoragePath string) string {
	i18nOn := false
	if localVal, found := ReadHostI18nEnabled(appStoragePath); found {
		i18nOn = localVal
	} else if studioExpEnabled && studioOverrides != nil {
		if v, ok := studioOverrides["enable-i18n"]; ok {
			i18nOn = v
		}
	}
	if !i18nOn {
		return LocaleEN
	}
	if DetectSystemLocaleTag() == LocaleZHCN {
		return LocaleZHCN
	}
	return LocaleEN
}

func lookupLocaleEntry(i18n map[string]model.ThemeLocaleEntry, targetTag string) (model.ThemeLocaleEntry, bool) {
	if len(i18n) == 0 || targetTag == "" {
		return model.ThemeLocaleEntry{}, false
	}
	if v, ok := i18n[targetTag]; ok {
		return v, true
	}
	for k, v := range i18n {
		if NormalizeLocaleTag(k) == targetTag {
			return v, true
		}
	}
	return model.ThemeLocaleEntry{}, false
}

func pickLabelFromEntry(entry model.ThemeLocaleEntry, variantID, normMode string) string {
	if len(entry.Labels) > 0 {
		if variantID != "" {
			if v := strings.TrimSpace(entry.Labels[variantID]); v != "" {
				return v
			}
			for k, v := range entry.Labels {
				if strings.EqualFold(k, variantID) && strings.TrimSpace(v) != "" {
					return strings.TrimSpace(v)
				}
			}
		}
		if v := strings.TrimSpace(entry.Labels[normMode]); v != "" {
			return v
		}
		if v := strings.TrimSpace(entry.Labels["*"]); v != "" {
			return v
		}
		if v := strings.TrimSpace(entry.Labels["default"]); v != "" {
			return v
		}
	}
	return strings.TrimSpace(entry.DisplayName)
}

func sanitizeLocaleEntry(raw model.ThemeLocaleEntry) model.ThemeLocaleEntry {
	out := model.ThemeLocaleEntry{
		DisplayName: truncateRunes(strings.TrimSpace(raw.DisplayName), 120),
		Description: truncateRunes(strings.TrimSpace(raw.Description), maxLocaleTextRunes),
	}
	if len(raw.Labels) > 0 {
		keys := make([]string, 0, len(raw.Labels))
		for k := range raw.Labels {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		labels := make(map[string]string, len(raw.Labels))
		for _, k := range keys {
			if len(labels) >= maxLocaleLabelKeys {
				break
			}
			ck := strings.TrimSpace(k)
			cv := truncateRunes(strings.TrimSpace(raw.Labels[k]), 120)
			if ck == "" || cv == "" {
				continue
			}
			labels[ck] = cv
		}
		if len(labels) > 0 {
			out.Labels = labels
		}
	}
	return out
}

func mergeLocaleEntry(base, overlay model.ThemeLocaleEntry) model.ThemeLocaleEntry {
	out := base
	if overlay.DisplayName != "" {
		out.DisplayName = overlay.DisplayName
	}
	if overlay.Description != "" {
		out.Description = overlay.Description
	}
	if len(overlay.Labels) > 0 {
		merged := make(map[string]string, len(base.Labels)+len(overlay.Labels))
		for k, v := range base.Labels {
			merged[k] = v
		}
		for k, v := range overlay.Labels {
			if strings.TrimSpace(v) != "" {
				merged[k] = v
			}
		}
		out.Labels = merged
	}
	return out
}

func isLocaleEntryEmpty(e model.ThemeLocaleEntry) bool {
	return e.DisplayName == "" && e.Description == "" && len(e.Labels) == 0
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || len(s) <= maxRunes {
		return s
	}
	count := 0
	for i := range s {
		if count == maxRunes {
			return s[:i]
		}
		count++
	}
	return s
}
