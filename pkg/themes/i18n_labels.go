package themes

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ResolveHostThemeLabel 返回指定内置精选主题在目标语言（en / zh-CN）下应写入 Antigravity 下拉框的标签名。
// 数据完全来自内嵌主题包自身的 plugin.json.i18n，不维护硬编码映射表。
func ResolveHostThemeLabel(packID, targetLocale string) (string, bool) {
	loaded, err := loadEmbeddedPack(packID)
	if err != nil || len(loaded.manifest.I18n) == 0 {
		return "", false
	}
	mode := "dark"
	variantID := ""
	if len(loaded.variants) > 0 {
		mode = loaded.variants[0].variant.Mode
		variantID = loaded.variants[0].variant.ID
	}
	if lbl := ResolveLocalizedVariantLabel(loaded.manifest.I18n, variantID, mode, "", targetLocale); lbl != "" {
		return lbl, true
	}
	return "", false
}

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
	for i := range pack.Variants {
		targetLabel := ResolveLocalizedVariantLabel(i18n, pack.Variants[i].ID, pack.Variants[i].Mode, pack.Variants[i].Label, targetLocale)
		if targetLabel != "" && (len(knownLabels) == 0 || matchesAnyLabel(pack.Variants[i].Label, knownLabels)) {
			pack.Variants[i].Label = targetLabel
		}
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
		fileChanged, rwErr := rewriteThemeFileLabelByI18n(filePath, mergedI18n, hostLocale, knownLabels, onlyIfDefault)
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

func rewriteThemeFileLabelByI18n(
	filePath string,
	i18n map[string]model.ThemeLocaleEntry,
	targetLocale string,
	knownLabels []string,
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

	targetLabel := ResolveLocalizedVariantLabel(i18n, curID, curMode, curLabel, targetLocale)
	if targetLabel == "" || curLabel == targetLabel {
		return false, nil
	}
	if onlyIfDefault && !matchesAnyLabel(curLabel, knownLabels) {
		return false, nil
	}
	encLabel, err := json.Marshal(targetLabel)
	if err != nil {
		return false, err
	}
	doc["label"] = encLabel
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return false, err
	}
	if err := os.WriteFile(filePath, append(encoded, '\n'), 0o600); err != nil {
		return false, err
	}
	return true, nil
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

func i18nMapsEqual(a, b map[string]model.ThemeLocaleEntry) bool {
	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		vb, ok := b[k]
		if !ok || va.DisplayName != vb.DisplayName || va.Description != vb.Description || len(va.Labels) != len(vb.Labels) {
			return false
		}
		for lk, lv := range va.Labels {
			if vb.Labels[lk] != lv {
				return false
			}
		}
	}
	return true
}
