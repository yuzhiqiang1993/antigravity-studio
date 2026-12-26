package themes

import (
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	LocaleEN   = "en"
	LocaleZHCN = "zh-CN"
	LocaleZHTW = "zh-TW"

	maxLocaleLabelKeys = 64
	maxLocaleTextRunes = 400
)

var supportedLocaleOrder = []string{
	LocaleEN,
	LocaleZHCN,
	LocaleZHTW,
	"ja",
	"ko",
	"fr",
	"de",
	"es",
	"pt-BR",
	"ru",
	"id",
	"vi",
}

// NormalizeLocaleTag 将语言标识规范为主题支持的 BCP 47 标签。
// 示例：zh / zh-CN / zh-Hans -> "zh-CN"；zh-TW / zh-HK / zh-Hant -> "zh-TW"；
// en / en-US -> "en"；ja / ja-JP -> "ja"；pt / pt-BR -> "pt-BR"；未在白名单内的语种返回空串。
func NormalizeLocaleTag(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if idx := strings.IndexAny(s, ".@:"); idx >= 0 {
		s = s[:idx]
	}
	s = strings.ToLower(strings.ReplaceAll(s, "_", "-"))
	parts := strings.Split(s, "-")
	primary := parts[0]
	switch primary {
	case "en":
		return LocaleEN
	case "zh":
		for _, sub := range parts[1:] {
			if sub == "tw" || sub == "hk" || sub == "mo" || sub == "hant" {
				return LocaleZHTW
			}
		}
		return LocaleZHCN
	case "ja", "ko", "fr", "de", "es", "ru", "id", "vi":
		return primary
	case "pt":
		return "pt-BR"
	default:
		return ""
	}
}

// LocaleFallbackChain 生成目标语言的逐级回退链（始终以 "en" 兜底）。
func LocaleFallbackChain(rawLocale string) []string {
	norm := NormalizeLocaleTag(rawLocale)
	switch norm {
	case "", LocaleEN:
		return []string{LocaleEN}
	case LocaleZHTW:
		return []string{LocaleZHTW, LocaleZHCN, LocaleEN}
	case LocaleZHCN:
		return []string{LocaleZHCN, LocaleEN}
	default:
		return []string{norm, LocaleEN}
	}
}

// SanitizeThemeI18n 规范化并裁剪主题多语言字典，仅保留白名单内的语种。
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
		if len(v.Wallpapers) > 0 {
			copied.Wallpapers = make(map[string]map[string]string, len(v.Wallpapers))
			for wk, slots := range v.Wallpapers {
				slotCopy := make(map[string]string, len(slots))
				for sk, sv := range slots {
					slotCopy[sk] = sv
				}
				copied.Wallpapers[wk] = slotCopy
			}
		}
		out[k] = copied
	}
	return out
}

// MergeThemeI18n 合并两组多语言字典（后者覆盖前者非空字段），仅保留白名单内的语言标签。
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

// ResolveLocalizedPackTexts 按语言回退链解析主题包在目标语言下的展示名与简介。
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

// CollectI18nSearchAliases 汇总各语言的展示名、变体标签与简介，支持前端跨语言搜索。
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
	for _, k := range supportedLocaleOrder {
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

// CollectAllKnownLabels 收集主题包各语言中出现过的全部预设 label（用于判断宿主主题是否被用户手工改名）。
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
// 解析 Antigravity App 当前实际使用的规范语言标签（未开启 enable-i18n 时固定回退 "en"）。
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
	if sys := DetectSystemLocaleTag(); sys != "" {
		return sys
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
	if len(raw.Wallpapers) > 0 {
		out.Wallpapers = sanitizeLocaleWallpapers(raw.Wallpapers)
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
	if len(overlay.Wallpapers) > 0 {
		merged := make(map[string]map[string]string, len(base.Wallpapers)+len(overlay.Wallpapers))
		for k, slots := range base.Wallpapers {
			cp := make(map[string]string, len(slots))
			for sk, sv := range slots {
				cp[sk] = sv
			}
			merged[k] = cp
		}
		for k, slots := range overlay.Wallpapers {
			if merged[k] == nil {
				merged[k] = make(map[string]string, len(slots))
			}
			for sk, sv := range slots {
				if strings.TrimSpace(sv) != "" {
					merged[k][sk] = sv
				}
			}
		}
		out.Wallpapers = merged
	}
	return out
}

func isLocaleEntryEmpty(e model.ThemeLocaleEntry) bool {
	return e.DisplayName == "" && e.Description == "" && len(e.Labels) == 0 && len(e.Wallpapers) == 0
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
