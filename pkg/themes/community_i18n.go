package themes

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	maxCommunityLocalePatchBytes = 1 << 20 // 1 MiB
	communityLocalePatchTimeout  = 2500 * time.Millisecond
)

type rawCommunityLocalePatch struct {
	SchemaVersion int                               `json:"schema_version"`
	Locale        string                            `json:"locale"`
	Themes        map[string]model.ThemeLocaleEntry `json:"themes"`
}

// normalizeAvailableLocales 规范并去重仓库声明的独立语言补丁列表。
func normalizeAvailableLocales(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		norm := NormalizeLocaleTag(item)
		if norm == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		out = append(out, norm)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// matchAvailableLocaleTag 按 BCP 47 回退链在仓库声明的可用语言包中找到最匹配的一个（忽略纯英文根索引）。
func matchAvailableLocaleTag(available []string, targetLocale string) string {
	if len(available) == 0 {
		return ""
	}
	availMap := make(map[string]string, len(available))
	for _, a := range available {
		availMap[strings.ToLower(a)] = a
	}
	for _, cand := range LocaleFallbackChain(targetLocale) {
		if strings.EqualFold(cand, "en") || strings.EqualFold(cand, "en-US") {
			return ""
		}
		if hit, ok := availMap[strings.ToLower(cand)]; ok {
			return hit
		}
	}
	return ""
}

// fetchCommunityLocalePatch 按需拉取仓库拆分出来的静态语言补丁（i18n/<locale>.json）。
// 仅当目标语言存在独立语言包且主索引中有主题未内联该语言时才会触发；拉取失败时静默降级不阻断主列表。
func fetchCommunityLocalePatch(
	ctx context.Context,
	transport http.RoundTripper,
	primaryBase, fallbackBase, localeTag string,
	forceRefresh bool,
) map[string]model.ThemeLocaleEntry {
	cleanLocale := NormalizeLocaleTag(localeTag)
	if cleanLocale == "" || primaryBase == "" {
		return nil
	}
	rel := "i18n/" + cleanLocale + ".json"
	primaryURL, fallbackURL := buildAssetMirrorURLs(primaryBase, fallbackBase, rel)
	urls := collectCandidateURLs(primaryURL, fallbackURL)
	if len(urls) == 0 {
		return nil
	}
	if forceRefresh {
		ts := "?_ts=" + time.Now().Format("20060102150405")
		for i := range urls {
			urls[i] += ts
		}
	}
	reqCtx, cancel := withDefaultTimeout(ctx, communityLocalePatchTimeout)
	defer cancel()

	body, _, err := fetchFirstFromMirrors(reqCtx, transport, urls, maxCommunityLocalePatchBytes, forceRefresh)
	if err != nil {
		return nil
	}
	var parsed rawCommunityLocalePatch
	if err := json.Unmarshal(body, &parsed); err != nil || len(parsed.Themes) == 0 {
		return nil
	}
	out := make(map[string]model.ThemeLocaleEntry, len(parsed.Themes))
	for key, entry := range parsed.Themes {
		normKey := strings.ToLower(strings.TrimSpace(key))
		cleanEntry := sanitizeLocaleEntry(entry)
		if normKey == "" || isLocaleEntryEmpty(cleanEntry) {
			continue
		}
		out[normKey] = cleanEntry
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// needsLocalePatch 判断当前索引里的条目是否还有未覆盖 matchedLocale 的主题，避免重复无意义请求。
func needsLocalePatch(records map[string]CommunityRegistryRecord, matchedLocale string) bool {
	if matchedLocale == "" || len(records) == 0 {
		return false
	}
	for _, rec := range records {
		if _, ok := lookupLocaleEntry(rec.I18n, matchedLocale); !ok {
			return true
		}
	}
	return false
}

// applyLocalePatchToCommunityItems 将按需拉取的静态语言补丁合并回社区主题条目与记录并刷新展示字段。
func applyLocalePatchToCommunityItems(
	items []model.CommunityThemeItem,
	records map[string]CommunityRegistryRecord,
	localeTag string,
	patch map[string]model.ThemeLocaleEntry,
	targetLocale string,
) {
	normTag := NormalizeLocaleTag(localeTag)
	if normTag == "" || len(patch) == 0 {
		return
	}
	for i := range items {
		item := &items[i]
		entry, ok := lookupThemePatchEntry(patch, item.UID, item.ID, item.Slug)
		if !ok {
			continue
		}
		merged := MergeThemeI18n(item.I18n, map[string]model.ThemeLocaleEntry{normTag: entry})
		item.I18n = merged
		applyLocalizedCommunityItem(item, targetLocale)
		if rec, exists := records[strings.ToLower(item.ID)]; exists {
			if locCover := resolveCommunityLocalizedCoverPath(rec.SourcePath, rec.DefaultCover, merged, targetLocale); locCover != "" {
				item.CoverURL, item.CoverFallback = buildAssetMirrorURLs(rec.PrimaryBase, rec.FallbackBase, locCover)
			}
			rec.I18n = CloneThemeI18n(merged)
			rec.Item = *item
			records[strings.ToLower(item.ID)] = rec
			if item.UID != "" {
				records[strings.ToLower(item.UID)] = rec
			}
		}
	}
}

func lookupThemePatchEntry(patch map[string]model.ThemeLocaleEntry, uid, id, slug string) (model.ThemeLocaleEntry, bool) {
	for _, key := range []string{uid, id, slug} {
		norm := strings.ToLower(strings.TrimSpace(key))
		if norm == "" {
			continue
		}
		if entry, ok := patch[norm]; ok {
			return entry, true
		}
	}
	return model.ThemeLocaleEntry{}, false
}

// applyLocalizedCommunityItem 按目标 BCP 47 语言刷新 CommunityThemeItem 的展示名、简介、变体标签与搜索别名。
func applyLocalizedCommunityItem(item *model.CommunityThemeItem, targetLocale string) {
	if item == nil {
		return
	}
	display, desc := ResolveLocalizedPackTexts(item.I18n, item.DisplayName, item.Description, targetLocale)
	if display != "" {
		item.DisplayName = display
	}
	if desc != "" {
		item.Description = desc
	}
	for i := range item.Variants {
		lbl := ResolveLocalizedVariantLabel(item.I18n, item.Variants[i].ID, item.Variants[i].Mode, item.Variants[i].Label, targetLocale)
		if lbl != "" {
			item.Variants[i].Label = lbl
		}
	}
	item.SearchAliases = CollectI18nSearchAliases(item.I18n, item.DisplayName, item.Description)
}

func resolveCommunityLocalizedCoverPath(
	sourcePath, defaultCover string,
	i18n map[string]model.ThemeLocaleEntry,
	targetLocale string,
) string {
	prefix := strings.TrimRight(strings.TrimSpace(sourcePath), "/")
	if prefix != "" && len(i18n) > 0 {
		for _, mode := range []string{"light", "dark"} {
			if rel := ResolveLocalizedWallpaper(i18n, "", mode, "home", "", targetLocale); rel != "" {
				return prefix + "/" + normalizeWallpaperRelKey(rel)
			}
		}
	}
	return strings.TrimSpace(defaultCover)
}
