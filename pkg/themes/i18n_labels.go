package themes

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// LocalizePackSummary 根据目标语言（en / zh-CN），使用主题包自带 plugin.json.i18n 动态本地化摘要展示字段。
// 仅在内存态调整 DisplayName / Description / SearchAliases，不改写磁盘文件，不包含任何硬编码预设表。
func LocalizePackSummary(summary *model.ThemePackSummary, targetLocale string) {
	if summary == nil || len(summary.I18n) == 0 {
		return
	}
	summary.SearchAliases = CollectI18nSearchAliases(summary.I18n, summary.DisplayName, summary.Description)
	display, desc := ResolveLocalizedPackTexts(summary.I18n, summary.DisplayName, summary.Description, targetLocale)
	if display != "" {
		summary.DisplayName = display
	}
	if desc != "" {
		summary.Description = desc
	}
}

// LocalizeEditablePack 在主题工坊打开主题包时，按目标语言对齐展示名、简介与默认变体标签。
func LocalizeEditablePack(pack *model.EditableThemePack, targetLocale string, overlayI18n map[string]model.ThemeLocaleEntry) {
	if pack == nil {
		return
	}
	i18n := MergeThemeI18n(pack.Manifest.I18n, overlayI18n)
	if len(i18n) == 0 {
		return
	}
	pack.Manifest.I18n = i18n
	display, desc := ResolveLocalizedPackTexts(i18n, pack.Manifest.DisplayName, pack.Manifest.Description, targetLocale)
	if display != "" {
		pack.Manifest.DisplayName = display
	}
	if desc != "" {
		pack.Manifest.Description = desc
	}
	knownLabels := CollectAllKnownLabels(i18n, pack.Manifest.DisplayName)
	knownWps := CollectAllKnownWallpapers(i18n)
	for i := range pack.Variants {
		v := &pack.Variants[i]
		targetLabel := ResolveLocalizedVariantLabel(i18n, v.ID, v.Mode, v.Label, targetLocale)
		if targetLabel != "" && (len(knownLabels) == 0 || matchesAnyLabel(v.Label, knownLabels)) {
			v.Label = targetLabel
		}
		if len(knownWps) > 0 {
			localizeEditableWallpaperSlot(v.Wallpapers.Home, i18n, v.ID, v.Mode, "home", targetLocale, knownWps)
			localizeEditableWallpaperSlot(v.Wallpapers.Chat, i18n, v.ID, v.Mode, "chat", targetLocale, knownWps)
			localizeEditableWallpaperSlot(v.Wallpapers.ChatColumn, i18n, v.ID, v.Mode, "chatColumn", targetLocale, knownWps)
		}
	}
}

func localizeEditableWallpaperSlot(
	spec *model.ThemeWallpaperSpec,
	i18n map[string]model.ThemeLocaleEntry,
	variantID, mode, slot, targetLocale string,
	knownWps []string,
) {
	if spec == nil || strings.TrimSpace(spec.Src) == "" {
		return
	}
	targetSrc := ResolveLocalizedWallpaper(i18n, variantID, mode, slot, spec.Src, targetLocale)
	if targetSrc != "" && targetSrc != spec.Src && matchesAnyWallpaper(spec.Src, knownWps) {
		spec.Src = targetSrc
	}
}

// SyncInstalledHostLabels 遍历 Antigravity 插件目录，使所有携带 i18n 字典的纯主题插件
// 的宿主 preset label 与当前宿主语言对齐。仅更新未经用户手工改名的默认标签，绝不破坏用户自定义名称。
func SyncInstalledHostLabels(pluginsRoot, hostLocale string) (int, error) {
	entries, err := os.ReadDir(pluginsRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	updated := 0
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		packDir := filepath.Join(pluginsRoot, entry.Name())
		if !IsPureThemePluginDir(packDir) {
			continue
		}
		packID := SanitizePackID(entry.Name())
		manifest, _, _ := readManifest(packDir, packID)
		if len(manifest.I18n) == 0 {
			continue
		}
		changed, syncErr := SyncPackHostLabelsForLocale(packDir, hostLocale, manifest.I18n, true)
		if syncErr == nil && changed {
			updated++
		}
	}
	return updated, nil
}

// SyncPackHostLabelsForLocale 按目标宿主语言更新单个主题包的 themes/*.json 预设 label，
// 并将规范化后的中英文 i18n 字典持久化到 plugin.json 中（确保离线切换零丢失）。
func SyncPackHostLabelsForLocale(
	packDir, hostLocale string,
	extraI18n map[string]model.ThemeLocaleEntry,
	onlyIfDefault bool,
) (bool, error) {
	packID := SanitizePackID(filepath.Base(packDir))
	manifest, _, err := readManifest(packDir, packID)
	if err != nil {
		return false, err
	}
	mergedI18n := MergeThemeI18n(manifest.I18n, extraI18n)
	if len(mergedI18n) == 0 {
		return false, nil
	}

	knownLabels := CollectAllKnownLabels(mergedI18n, manifest.DisplayName)
	knownWallpapers := CollectAllKnownWallpapers(mergedI18n)
	changed := false

	themesDir := filepath.Join(packDir, "themes")
	entries, err := os.ReadDir(themesDir)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		lower := strings.ToLower(entry.Name())
		if !strings.HasSuffix(lower, ".json") && !strings.HasSuffix(lower, ".jsonc") {
			continue
		}
		filePath := filepath.Join(themesDir, entry.Name())
		fileChanged, rwErr := rewriteThemeFileByI18n(packDir, filePath, mergedI18n, hostLocale, knownLabels, knownWallpapers, onlyIfDefault)
		if rwErr != nil {
			return changed, rwErr
		}
		if fileChanged {
			changed = true
		}
	}

	manifestChanged, err := persistManifestI18nAndLocale(filepath.Join(packDir, "plugin.json"), mergedI18n, hostLocale, onlyIfDefault)
	if err != nil {
		return changed, err
	}
	return changed || manifestChanged, nil
}

func rewriteThemeFileByI18n(
	packDir, filePath string,
	i18n map[string]model.ThemeLocaleEntry,
	targetLocale string,
	knownLabels, knownWallpapers []string,
	onlyIfDefault bool,
) (bool, error) {
	rawBytes, err := os.ReadFile(filePath)
	if err != nil {
		return false, err
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(StripJSONC(rawBytes), &doc); err != nil || doc == nil {
		return false, err
	}
	var curID, curMode, curLabel string
	_ = json.Unmarshal(doc["id"], &curID)
	_ = json.Unmarshal(doc["mode"], &curMode)
	_ = json.Unmarshal(doc["label"], &curLabel)
	curLabel = strings.TrimSpace(curLabel)

	changed := false
	targetLabel := ResolveLocalizedVariantLabel(i18n, curID, curMode, curLabel, targetLocale)
	if targetLabel != "" && curLabel != targetLabel && (!onlyIfDefault || matchesAnyLabel(curLabel, knownLabels)) {
		if encLabel, encErr := json.Marshal(targetLabel); encErr == nil {
			doc["label"] = encLabel
			changed = true
		}
	}
	if len(knownWallpapers) > 0 {
		if wpChanged := syncThemeDocWallpapers(packDir, doc, i18n, curID, curMode, targetLocale, knownWallpapers, onlyIfDefault); wpChanged {
			changed = true
		}
	}
	if !changed {
		return false, nil
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return false, err
	}
	if err := os.WriteFile(filePath, append(encoded, '\n'), 0o600); err != nil {
		return false, err
	}
	return true, nil
}

func syncThemeDocWallpapers(
	packDir string,
	doc map[string]json.RawMessage,
	i18n map[string]model.ThemeLocaleEntry,
	variantID, mode, targetLocale string,
	knownWallpapers []string,
	onlyIfDefault bool,
) bool {
	rawWP, ok := doc["wallpapers"]
	if !ok || len(rawWP) == 0 {
		return false
	}
	var wpMap map[string]map[string]json.RawMessage
	if err := json.Unmarshal(rawWP, &wpMap); err != nil || len(wpMap) == 0 {
		return false
	}
	changed := false
	for _, slot := range []string{"home", "chat", "chatColumn"} {
		slotObj := wpMap[slot]
		if len(slotObj) == 0 {
			continue
		}
		var curSrc string
		_ = json.Unmarshal(slotObj["src"], &curSrc)
		curNorm := normalizeWallpaperRelKey(curSrc)
		targetSrc := ResolveLocalizedWallpaper(i18n, variantID, mode, slot, curNorm, targetLocale)
		targetNorm := normalizeWallpaperRelKey(targetSrc)
		if targetNorm == "" || targetNorm == curNorm {
			continue
		}
		if onlyIfDefault && !matchesAnyWallpaper(curNorm, knownWallpapers) {
			continue
		}
		if _, _, valErr := ValidateWallpaperFile(packDir, targetNorm); valErr != nil {
			continue
		}
		if encSrc, err := json.Marshal(targetNorm); err == nil {
			slotObj["src"] = encSrc
			wpMap[slot] = slotObj
			changed = true
		}
	}
	if !changed {
		return false
	}
	if encWP, err := json.Marshal(wpMap); err == nil {
		doc["wallpapers"] = encWP
		return true
	}
	return false
}

func persistManifestI18nAndLocale(
	manifestPath string,
	mergedI18n map[string]model.ThemeLocaleEntry,
	hostLocale string,
	onlyIfDefault bool,
) (bool, error) {
	rawBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(StripJSONC(rawBytes), &doc); err != nil || doc == nil {
		return false, err
	}
	changed := false

	var existingI18n map[string]model.ThemeLocaleEntry
	if rawI18n, ok := doc["i18n"]; ok {
		_ = json.Unmarshal(rawI18n, &existingI18n)
	}
	sanitizedExisting := SanitizeThemeI18n(existingI18n)
	if !i18nMapsEqual(sanitizedExisting, mergedI18n) {
		encI18n, encErr := json.Marshal(mergedI18n)
		if encErr != nil {
			return false, encErr
		}
		doc["i18n"] = encI18n
		changed = true
	}

	var curDisplay, curDesc string
	_ = json.Unmarshal(doc["displayName"], &curDisplay)
	_ = json.Unmarshal(doc["description"], &curDesc)
	curDisplay = strings.TrimSpace(curDisplay)
	curDesc = strings.TrimSpace(curDesc)
	targetDisplay, targetDesc := ResolveLocalizedPackTexts(mergedI18n, curDisplay, curDesc, hostLocale)
	knownNames := CollectAllKnownLabels(mergedI18n)
	canUpdateDisplay := !onlyIfDefault || curDisplay == "" || matchesKnownDisplayName(curDisplay, knownNames)
	if canUpdateDisplay && targetDisplay != "" && curDisplay != targetDisplay {
		if enc, encErr := json.Marshal(targetDisplay); encErr == nil {
			doc["displayName"] = enc
			changed = true
		}
	}
	if canUpdateDisplay && targetDesc != "" && curDesc != targetDesc {
		if enc, encErr := json.Marshal(targetDesc); encErr == nil {
			doc["description"] = enc
			changed = true
		}
	}

	if !changed {
		return false, nil
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return false, err
	}
	if err := os.WriteFile(manifestPath, append(encoded, '\n'), 0o600); err != nil {
		return false, err
	}
	return true, nil
}

func matchesAnyLabel(candidate string, known []string) bool {
	trimmed := strings.TrimSpace(candidate)
	if trimmed == "" {
		return true
	}
	for _, k := range known {
		if strings.EqualFold(trimmed, k) {
			return true
		}
	}
	return false
}

func matchesKnownDisplayName(cur string, known []string) bool {
	if matchesAnyLabel(cur, known) {
		return true
	}
	if left, right, ok := strings.Cut(cur, " · "); ok {
		return matchesAnyLabel(left, known) && matchesAnyLabel(right, known)
	}
	return false
}

// ResolveLocalizedWallpaper 按回退链解析指定变体与槽位（home / chat / chatColumn）在目标语言下的壁纸相对路径。
// 匹配顺序：wallpapers[variantID][slot] -> wallpapers[mode][slot] -> wallpapers["*"][slot] -> fallbackSrc。
func ResolveLocalizedWallpaper(
	i18n map[string]model.ThemeLocaleEntry,
	variantID, mode, slot, fallbackSrc, targetLocale string,
) string {
	normMode := normalizeMode(mode)
	cleanID := strings.TrimSpace(variantID)
	cleanSlot := strings.TrimSpace(slot)
	if cleanSlot == "" {
		return strings.TrimSpace(fallbackSrc)
	}
	for _, tag := range LocaleFallbackChain(targetLocale) {
		entry, ok := lookupLocaleEntry(i18n, tag)
		if !ok || len(entry.Wallpapers) == 0 {
			continue
		}
		if hit := pickWallpaperFromEntry(entry.Wallpapers, cleanID, normMode, cleanSlot); hit != "" {
			return hit
		}
	}
	return strings.TrimSpace(fallbackSrc)
}

// CollectAllKnownWallpapers 收集主题包所有语种声明过的壁纸路径（用于避免覆盖用户自定义壁纸）。
func CollectAllKnownWallpapers(i18n map[string]model.ThemeLocaleEntry) []string {
	if len(i18n) == 0 {
		return nil
	}
	seen := make(map[string]bool)
	var out []string
	for _, entry := range i18n {
		for _, slots := range entry.Wallpapers {
			for _, rel := range slots {
				norm := normalizeWallpaperRelKey(rel)
				if norm == "" || seen[norm] {
					continue
				}
				seen[norm] = true
				out = append(out, norm)
			}
		}
	}
	return out
}

func normalizeWallpaperRelKey(raw string) string {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	return strings.TrimPrefix(s, "./")
}

func pickWallpaperFromEntry(wps map[string]map[string]string, variantID, normMode, slot string) string {
	if variantID != "" {
		if hit := strings.TrimSpace(wps[variantID][slot]); hit != "" {
			return hit
		}
		for k, slots := range wps {
			if strings.EqualFold(k, variantID) {
				if hit := strings.TrimSpace(slots[slot]); hit != "" {
					return hit
				}
			}
		}
	}
	for _, key := range []string{normMode, "*", "default"} {
		if hit := strings.TrimSpace(wps[key][slot]); hit != "" {
			return hit
		}
	}
	return ""
}

func sanitizeLocaleWallpapers(raw map[string]map[string]string) map[string]map[string]string {
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make(map[string]map[string]string, len(raw))
	for _, k := range keys {
		if len(out) >= maxLocaleLabelKeys {
			break
		}
		ck := strings.TrimSpace(k)
		if ck == "" || len(raw[k]) == 0 {
			continue
		}
		slots := make(map[string]string, len(raw[k]))
		for _, slot := range []string{"home", "chat", "chatColumn"} {
			if val := normalizeWallpaperRelKey(raw[k][slot]); val != "" {
				slots[slot] = truncateRunes(val, 240)
			}
		}
		if len(slots) > 0 {
			out[ck] = slots
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func matchesAnyWallpaper(candidate string, known []string) bool {
	norm := normalizeWallpaperRelKey(candidate)
	if norm == "" {
		return true
	}
	// 默认自带的 SVG <switch> 多语言自动壁纸（*.auto.svg）视为包内置默认壁纸，允许 Studio 按选定语言平滑接管。
	if strings.HasSuffix(strings.ToLower(norm), ".auto.svg") {
		return true
	}
	for _, k := range known {
		if strings.EqualFold(norm, k) {
			return true
		}
	}
	return false
}

func i18nMapsEqual(a, b map[string]model.ThemeLocaleEntry) bool {
	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		vb, ok := b[k]
		if !ok || va.DisplayName != vb.DisplayName || va.Description != vb.Description ||
			len(va.Labels) != len(vb.Labels) || len(va.Wallpapers) != len(vb.Wallpapers) {
			return false
		}
		for lk, lv := range va.Labels {
			if vb.Labels[lk] != lv {
				return false
			}
		}
		for wk, wSlots := range va.Wallpapers {
			if len(vb.Wallpapers[wk]) != len(wSlots) {
				return false
			}
			for sk, sv := range wSlots {
				if vb.Wallpapers[wk][sk] != sv {
					return false
				}
			}
		}
	}
	return true
}
