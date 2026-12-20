package themes

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type presetLocalizedMeta struct {
	LabelZH       string
	LabelEN       string
	DisplayNameZH string
	DisplayNameEN string
	DescriptionZH string
	DescriptionEN string
}

// curatedPresetI18n 维护内置精选主题的中英文名称与简介；安装到 Antigravity 时按宿主语言写入对应的单语 label。
var curatedPresetI18n = map[string]presetLocalizedMeta{
	"antigravity-studio": {
		LabelZH:       "Antigravity Studio",
		LabelEN:       "Antigravity Studio",
		DisplayNameZH: "Antigravity Studio",
		DisplayNameEN: "Antigravity Studio",
		DescriptionZH: "复刻 Studio 自身极简白与深空蓝双模式色板，背景融入品牌电路 A 字徽标和轻柔脉冲光点。",
		DescriptionEN: "Mirrors Studio's signature clean-white and deep-slate palettes with the brand circuit-A emblem and subtle pulse trails.",
	},
	"sakura-washi": {
		LabelZH:       "樱雪和纸",
		LabelEN:       "Sakura Washi",
		DisplayNameZH: "樱雪和纸",
		DisplayNameEN: "Sakura Washi",
		DescriptionZH: "暖白宣纸底色，顶部垂着两枝水彩樱花，配色偏柔，参考了 Rosé Pine Dawn。",
		DescriptionEN: "Warm washi paper with soft sakura branches overhead, inspired by Rosé Pine Dawn.",
	},
	"latte-cloud": {
		LabelZH:       "拿铁云窗",
		LabelEN:       "Latte Cloud",
		DisplayNameZH: "拿铁云窗",
		DisplayNameEN: "Latte Cloud",
		DescriptionZH: "Catppuccin Latte 风格的雾灰底色，配晴天积云插画，白天看着不刺眼。",
		DescriptionEN: "Soft misty grey palette inspired by Catppuccin Latte with sunny clouds, easy on the eyes.",
	},
	"matcha-mist": {
		LabelZH:       "抹茶晨雾",
		LabelEN:       "Matcha Mist",
		DisplayNameZH: "抹茶晨雾",
		DisplayNameEN: "Matcha Mist",
		DescriptionZH: "米白纸底配晨雾竹林，走 Everforest Light 路子，适合长时间看代码。",
		DescriptionEN: "Warm cream paper with misty bamboo groves, following Everforest Light for long reading sessions.",
	},
	"nordic-snow": {
		LabelZH:       "初雪极境",
		LabelEN:       "Nordic Snow",
		DisplayNameZH: "初雪极境",
		DisplayNameEN: "Nordic Snow",
		DescriptionZH: "日夜双模式：白天是浅灰蓝的北欧雪岭，晚上切到深蓝极夜，带动态极光和落雪。",
		DescriptionEN: "Light & Dark pair: pale Nordic snow ridges by day, animated aurora and snowfall by night.",
	},
	"floating-greenhouse": {
		LabelZH:       "浮空温室",
		LabelEN:       "Floating Greenhouse",
		DisplayNameZH: "浮空温室",
		DisplayNameEN: "Floating Greenhouse",
		DescriptionZH: "像素风浮空玻璃温室，自带日夜两套配色：白天晴空流云，夜里星空萤火。",
		DescriptionEN: "16-bit pixel floating greenhouse in Light and Dark: drifting clouds by day, fireflies by night.",
	},
	"porcelain-ink": {
		LabelZH:       "青花山岚",
		LabelEN:       "Porcelain Ink",
		DisplayNameZH: "青花山岚",
		DisplayNameEN: "Porcelain Ink",
		DescriptionZH: "水墨青花日夜双模式，白天是宣纸釉青，夜里是月下墨山，比较素净。",
		DescriptionEN: "Porcelain-blue ink wash in Light and Dark: glazed paper daylight and moonlit ink peaks.",
	},
	"kyoto-midnight-rain": {
		LabelZH:       "京都夜雨",
		LabelEN:       "Kyoto Midnight Rain",
		DisplayNameZH: "京都夜雨",
		DisplayNameEN: "Kyoto Midnight Rain",
		DescriptionZH: "深夜雨幕配暖黄灯笼和飘落的樱花，暗色偏温润，晚上看屏幕很舒服。",
		DescriptionEN: "Midnight shrine rain with warm amber lanterns and drifting petals on a soft dark canvas.",
	},
	"abyssal-biolume": {
		LabelZH:       "深渊荧光",
		LabelEN:       "Abyssal Biolume",
		DisplayNameZH: "深渊荧光",
		DisplayNameEN: "Abyssal Biolume",
		DescriptionZH: "深海青蓝暗底，背景有游动的荧光水母和光束，整体偏冷色调。",
		DescriptionEN: "Deep-sea blue-teal dark theme with glowing jellyfish and drifting caustic light beams.",
	},
	"sunken-dragon": {
		LabelZH:       "沉渊火龙",
		LabelEN:       "Sunken Dragon",
		DisplayNameZH: "沉渊火龙",
		DisplayNameEN: "Sunken Dragon",
		DescriptionZH: "偏 Monokai 风格的深炭黑配色，熔岩橙红做高亮，背景画着古堡和喷火巨龙。",
		DescriptionEN: "Monokai-inspired charcoal dark palette with lava-orange accents, citadel silhouettes, and dragon fire.",
	},
}

// ResolveHostThemeLabel 返回指定精选主题在目标语言下应写入 Antigravity 预设下拉框的标签名。
func ResolveHostThemeLabel(packID string, useChinese bool) (string, bool) {
	meta, ok := curatedPresetI18n[SanitizePackID(packID)]
	if !ok {
		return "", false
	}
	if useChinese {
		return meta.LabelZH, true
	}
	return meta.LabelEN, true
}

// SyncInstalledPresetLabels 将已安装在 Antigravity 插件目录中的内置精选主题标签与当前宿主语言对齐。
// 仅更新未经用户改名的精选预设（原 label 匹配中文名或英文名），绝不覆盖用户自定义名称。
func SyncInstalledPresetLabels(pluginsRoot string, useChinese bool) (int, error) {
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
		presetKey := resolveOfficialPresetLocaleKey(packID, manifest)
		meta, ok := curatedPresetI18n[presetKey]
		if !ok {
			continue
		}
		changed, syncErr := applyLocalizedPresetMetadata(packDir, meta, useChinese, true)
		if syncErr != nil {
			continue
		}
		if changed {
			updated++
		}
	}
	return updated, nil
}

func resolveOfficialPresetLocaleKey(packID string, manifest model.ThemePackManifest) string {
	if uid := NormalizeThemeUID(manifest.UID); uid != "" {
		scope, slug, ok := strings.Cut(uid, "/")
		if ok && scope == "yuzhiqiang1993" {
			return slug
		}
		return ""
	}
	return packID
}

func applyLocalizedPresetMetadata(packDir string, meta presetLocalizedMeta, useChinese bool, onlyIfDefault bool) (bool, error) {
	targetLabel := meta.LabelEN
	targetDisplay := meta.DisplayNameEN
	targetDesc := meta.DescriptionEN
	if useChinese {
		targetLabel = meta.LabelZH
		targetDisplay = meta.DisplayNameZH
		targetDesc = meta.DescriptionZH
	}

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
		fileChanged, rewriteErr := rewriteThemeFileLabel(filePath, meta, targetLabel, onlyIfDefault)
		if rewriteErr != nil {
			return changed, rewriteErr
		}
		if fileChanged {
			changed = true
		}
	}

	manifestChanged, err := rewritePluginManifestLocale(filepath.Join(packDir, "plugin.json"), meta, targetDisplay, targetDesc, onlyIfDefault)
	if err != nil {
		return changed, err
	}
	return changed || manifestChanged, nil
}

func rewriteThemeFileLabel(filePath string, meta presetLocalizedMeta, targetLabel string, onlyIfDefault bool) (bool, error) {
	rawBytes, err := os.ReadFile(filePath)
	if err != nil {
		return false, err
	}
	var doc rawThemeFile
	if err := json.Unmarshal(StripJSONC(rawBytes), &doc); err != nil {
		return false, err
	}
	cur := strings.TrimSpace(doc.Label)
	if cur == targetLabel {
		return false, nil
	}
	if onlyIfDefault && !isKnownPresetLabel(cur, meta) {
		return false, nil
	}
	doc.Label = targetLabel
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return false, err
	}
	if err := os.WriteFile(filePath, append(encoded, '\n'), 0o600); err != nil {
		return false, err
	}
	return true, nil
}

func rewritePluginManifestLocale(manifestPath string, meta presetLocalizedMeta, targetDisplay, targetDesc string, onlyIfDefault bool) (bool, error) {
	rawBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	manifest, _, err := parseManifestBytes(rawBytes, "", nil)
	if err != nil {
		return false, err
	}
	curDisplay := strings.TrimSpace(manifest.DisplayName)
	curDesc := strings.TrimSpace(manifest.Description)
	if onlyIfDefault && !isKnownPresetDisplayName(curDisplay, meta) {
		return false, nil
	}
	if curDisplay == targetDisplay && curDesc == targetDesc {
		return false, nil
	}
	doc := draftManifestFile{
		Name:        manifest.Name,
		DisplayName: targetDisplay,
		Description: targetDesc,
		Version:     manifest.Version,
		Homepage:    manifest.Homepage,
		Repository:  manifest.Repository,
		StudioUID:   manifest.UID,
		StudioSlug:  manifest.Slug,
	}
	if manifest.AuthorName != "" || manifest.AuthorURL != "" {
		doc.Author = &draftManifestAuthor{Name: manifest.AuthorName, URL: manifest.AuthorURL}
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

func isKnownPresetLabel(label string, meta presetLocalizedMeta) bool {
	return strings.EqualFold(label, meta.LabelEN) || label == meta.LabelZH
}

func isKnownPresetDisplayName(name string, meta presetLocalizedMeta) bool {
	if name == meta.DisplayNameZH || strings.EqualFold(name, meta.DisplayNameEN) {
		return true
	}
	combined := meta.DisplayNameZH + " · " + meta.DisplayNameEN
	return name == combined
}

// LocalizePresetSummary 根据界面语言为内置精选包补充对应展示名与简介。
func LocalizePresetSummary(summary *model.ThemePackSummary, useChinese bool) {
	if summary == nil {
		return
	}
	meta, ok := curatedPresetI18n[SanitizePackID(summary.PackID)]
	if !ok {
		return
	}
	if useChinese {
		if meta.DisplayNameZH == meta.DisplayNameEN {
			summary.DisplayName = meta.DisplayNameZH
		} else {
			summary.DisplayName = meta.DisplayNameZH + " · " + meta.DisplayNameEN
		}
		summary.Description = meta.DescriptionZH
	} else {
		summary.DisplayName = meta.DisplayNameEN
		summary.Description = meta.DescriptionEN
	}
}

// LocalizeEditablePresetPack 在主题工坊打开内置精选包时，将变体 label 与清单按宿主语言对齐，
// 避免二次修改另存后下拉框仍显示英文名。
func LocalizeEditablePresetPack(pack *model.EditableThemePack, useChinese bool) {
	if pack == nil {
		return
	}
	meta, ok := curatedPresetI18n[SanitizePackID(pack.PackID)]
	if !ok {
		return
	}
	targetLabel := meta.LabelEN
	targetDisplay := meta.DisplayNameEN
	targetDesc := meta.DescriptionEN
	if useChinese {
		targetLabel = meta.LabelZH
		targetDisplay = meta.DisplayNameZH
		targetDesc = meta.DescriptionZH
	}
	pack.Manifest.DisplayName = targetDisplay
	pack.Manifest.Description = targetDesc
	for i := range pack.Variants {
		if isKnownPresetLabel(pack.Variants[i].Label, meta) {
			pack.Variants[i].Label = targetLabel
		}
	}
}
