package themes

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type rawPluginManifest struct {
	Name        string                            `json:"name"`
	StudioUID   string                            `json:"studioUid"`
	StudioSlug  string                            `json:"studioSlug"`
	DisplayName string                            `json:"displayName"`
	Description string                            `json:"description"`
	Version     string                            `json:"version"`
	Author      model.ThemeAuthorField            `json:"author"`
	Homepage    string                            `json:"homepage"`
	Repository  model.ThemeRepositoryField        `json:"repository"`
	Logo        string                            `json:"logo"`
	Tags        []string                          `json:"tags"`
	I18n        map[string]model.ThemeLocaleEntry `json:"i18n,omitempty"`
}

type rawThemeWallpapers struct {
	Background *model.ThemeWallpaperSpec `json:"background,omitempty"`
	Home       *model.ThemeWallpaperSpec `json:"home,omitempty"`
	Chat       *model.ThemeWallpaperSpec `json:"chat,omitempty"`
	ChatColumn *model.ThemeWallpaperSpec `json:"chatColumn,omitempty"`
}

type rawThemeFile struct {
	ID         string                    `json:"id"`
	Label      string                    `json:"label"`
	Mode       string                    `json:"mode"`
	Seeds      model.ThemeSeeds          `json:"seeds"`
	Syntax     model.ThemeSyntax         `json:"syntax,omitempty"`
	Wallpapers rawThemeWallpapers        `json:"wallpapers,omitempty"`
	Studio     *model.ThemeStudioOptions `json:"studio,omitempty"`
}

type parsedVariant struct {
	variant      model.ThemeVariant
	summary      model.ThemeVariantSummary
	wallpaperSrc string
}

type loadedPack struct {
	summary  model.ThemePackSummary
	manifest model.ThemePackManifest
	variants []parsedVariant
	warnings []string
}

// ScanRoot 扫描某个主题根目录（Studio themes 目录或 Antigravity plugins 目录），仅返回包含有效主题的包摘要（含内联封面）。
func ScanRoot(rootDir, source string) ([]model.ThemePackSummary, []string) {
	return scanRoot(rootDir, source, true)
}

// ScanRootMetadata 仅解析主题包清单与变体元数据，跳过壁纸文件读取与封面 base64 编码，供安装态匹配与宠物检测高频复用。
func ScanRootMetadata(rootDir, source string) ([]model.ThemePackSummary, []string) {
	return scanRoot(rootDir, source, false)
}

func scanRoot(rootDir, source string, includeAssets bool) ([]model.ThemePackSummary, []string) {
	entries, err := os.ReadDir(rootDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, []string{fmt.Sprintf("读取主题目录 %s 失败: %v", rootDir, err)}
	}

	var packs []model.ThemePackSummary
	var warnings []string
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		packDir := filepath.Join(rootDir, name)
		fi, statErr := os.Stat(packDir)
		if statErr != nil || !fi.IsDir() {
			continue
		}
		themesDir := filepath.Join(packDir, "themes")
		if tfi, err := os.Stat(themesDir); err != nil || !tfi.IsDir() {
			continue
		}
		loaded, loadErr := loadPackDirectoryWithOptions(packDir, source, name, includeAssets)
		if loadErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", name, loadErr))
			continue
		}
		if len(loaded.variants) == 0 {
			continue
		}
		packs = append(packs, loaded.summary)
		warnings = append(warnings, loaded.warnings...)
	}

	sort.Slice(packs, func(i, j int) bool {
		if !strings.EqualFold(packs[i].DisplayName, packs[j].DisplayName) {
			return strings.ToLower(packs[i].DisplayName) < strings.ToLower(packs[j].DisplayName)
		}
		return packs[i].PackID < packs[j].PackID
	})
	return packs, warnings
}

// ValidateDirectory 校验指定主题目录是否符合 /theme + Studio 规范。
func ValidateDirectory(packDir string) model.ThemeValidationReport {
	dirName := filepath.Base(filepath.Clean(packDir))
	report := model.ThemeValidationReport{
		PackID: SanitizePackID(dirName),
	}
	fi, err := os.Stat(packDir)
	if err != nil {
		report.Errors = append(report.Errors, fmt.Sprintf("目录不存在或无法访问: %v", err))
		return report
	}
	if !fi.IsDir() {
		report.Errors = append(report.Errors, "目标路径不是目录")
		return report
	}

	loaded, err := loadPackDirectory(packDir, model.ThemeSourcePack, dirName)
	if err != nil {
		report.Errors = append(report.Errors, err.Error())
		return report
	}
	report.Manifest = loaded.manifest
	report.Warnings = append(report.Warnings, loaded.warnings...)
	if id := SanitizePackID(loaded.manifest.Name); id != "" {
		report.PackID = id
	}
	if len(loaded.variants) == 0 {
		report.Errors = append(report.Errors, "themes/ 目录下未找到任何有效的主题 JSON 文件")
		return report
	}
	for _, v := range loaded.variants {
		report.Themes = append(report.Themes, v.summary)
		if IsReservedAntigravityLabel(v.variant.Label, v.variant.Mode) {
			report.Warnings = append(report.Warnings,
				fmt.Sprintf("主题 %q (%s) 与 Antigravity App 内置预设同名，在 Studio 中可正常使用，但导出到 Antigravity App 时会被内置主题覆盖", v.variant.Label, v.variant.Mode))
		}
	}
	if petErrs, petWarns := ValidateComposerPet(packDir, ReadPackComposerPetRaw(packDir)); len(petErrs) > 0 || len(petWarns) > 0 {
		report.Errors = append(report.Errors, petErrs...)
		report.Warnings = append(report.Warnings, petWarns...)
	}
	report.ThemeCount = len(loaded.variants)
	report.Valid = len(report.Errors) == 0
	return report
}

// LoadActivePayload 按需解析指定主题包与当前明暗模式对应的变体，仅在此处读取激活态单张壁纸。
func LoadActivePayload(
	packDir, source, packID, themeLabel, themeID, resolvedMode string,
	wallpaperEnabled bool,
	wallpaperOpacityOverride *float64,
) model.ActiveThemePayload {
	loaded, err := loadPackDirectory(packDir, source, packID)
	if err != nil || len(loaded.variants) == 0 {
		reason := "主题包未找到或无可用主题变体"
		if err != nil {
			reason = err.Error()
		}
		return model.ActiveThemePayload{Found: false, FallbackReason: reason}
	}

	selected := selectVariant(loaded.variants, themeLabel, themeID, resolvedMode)
	payload := model.ActiveThemePayload{
		Found:       true,
		Source:      source,
		PackID:      packID,
		DisplayName: loaded.summary.DisplayName,
		Variant:     selected.variant,
	}

	if wallpaperEnabled && selected.wallpaperSrc != "" {
		mimeType, rawBytes, wpErr := ValidateWallpaperFile(packDir, selected.wallpaperSrc)
		if wpErr == nil {
			opacity := selected.variant.WallpaperOpacity
			if wallpaperOpacityOverride != nil {
				opacity = clampOpacity(*wallpaperOpacityOverride, opacity)
			}
			payload.Wallpaper = &model.ActiveThemeWallpaper{
				DataURL:   fmt.Sprintf("data:%s;base64,%s", mimeType, base64.StdEncoding.EncodeToString(rawBytes)),
				MimeType:  mimeType,
				Rendering: selected.variant.WallpaperRendering,
				Opacity:   opacity,
				Slot:      selected.variant.WallpaperSlot,
			}
		}
	}
	return payload
}

func selectVariant(variants []parsedVariant, label, id, resolvedMode string) parsedVariant {
	mode := normalizeMode(resolvedMode)
	wantLabel := strings.TrimSpace(label)
	wantID := strings.TrimSpace(id)

	// 1. 若用户选中了共享 label 的双模式主题，优先匹配同 label + 当前明暗模式
	if wantLabel != "" {
		for _, v := range variants {
			if strings.EqualFold(v.variant.Label, wantLabel) && v.variant.Mode == mode {
				return v
			}
		}
	}
	// 2. 精确匹配 theme_id（兼容单模式主题）
	if wantID != "" {
		for _, v := range variants {
			if strings.EqualFold(v.variant.ID, wantID) {
				return v
			}
		}
	}
	// 3. 回退同 label 的另一模式
	if wantLabel != "" {
		for _, v := range variants {
			if strings.EqualFold(v.variant.Label, wantLabel) {
				return v
			}
		}
	}
	// 4. 匹配当前明暗模式的首个变体
	for _, v := range variants {
		if v.variant.Mode == mode {
			return v
		}
	}
	return variants[0]
}

func loadPackDirectory(packDir, source, packID string) (loadedPack, error) {
	return loadPackDirectoryWithOptions(packDir, source, packID, true)
}

func loadPackDirectoryWithOptions(packDir, source, packID string, includeAssets bool) (loadedPack, error) {
	manifest, warnings, err := readManifest(packDir, packID)
	if err != nil {
		return loadedPack{}, err
	}
	themesDir := filepath.Join(packDir, "themes")
	entries, err := os.ReadDir(themesDir)
	if err != nil {
		return loadedPack{}, fmt.Errorf("读取 themes 目录失败: %w", err)
	}

	var fileNames []string
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		lower := strings.ToLower(entry.Name())
		if strings.HasSuffix(lower, ".json") || strings.HasSuffix(lower, ".jsonc") {
			fileNames = append(fileNames, entry.Name())
		}
	}
	slices.Sort(fileNames)

	seenIDs := make(map[string]bool)
	var variants []parsedVariant
	for _, name := range fileNames {
		if len(variants) >= MaxThemesPerPack {
			warnings = append(warnings, fmt.Sprintf("主题文件超过 %d 个上限，已忽略多余文件", MaxThemesPerPack))
			break
		}
		parsed, fileWarnings, parseErr := readThemeFile(packDir, filepath.Join(themesDir, name), name, includeAssets)
		warnings = append(warnings, fileWarnings...)
		if parseErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", name, parseErr))
			continue
		}
		idKey := strings.ToLower(parsed.variant.ID)
		if seenIDs[idKey] {
			warnings = append(warnings, fmt.Sprintf("%s: 重复的主题 id %q，已保留先加载的文件", name, parsed.variant.ID))
			continue
		}
		seenIDs[idKey] = true
		variants = append(variants, parsed)
	}

	sort.SliceStable(variants, func(i, j int) bool {
		return strings.ToLower(variants[i].variant.ID) < strings.ToLower(variants[j].variant.ID)
	})

	summary := buildPackSummary(packDir, source, packID, manifest, variants)
	if includeAssets {
		attachInlineCover(&summary, variants)
	}
	if source == model.ThemeSourcePack || (source == model.ThemeSourceAntigravityPlugin && IsPureThemePluginDir(packDir)) {
		summary.CanUninstall = true
	}
	return loadedPack{summary: summary, manifest: manifest, variants: variants, warnings: warnings}, nil
}

func readManifest(packDir, fallbackID string) (model.ThemePackManifest, []string, error) {
	manifestPath := filepath.Join(packDir, "plugin.json")
	info, err := os.Stat(manifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			return model.ThemePackManifest{Name: fallbackID, DisplayName: fallbackID}, nil, nil
		}
		return model.ThemePackManifest{}, nil, fmt.Errorf("读取 plugin.json 失败: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() > MaxManifestBytes {
		return model.ThemePackManifest{}, nil, fmt.Errorf("plugin.json 超出大小限制（最大 %d 字节）", MaxManifestBytes)
	}
	rawBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		return model.ThemePackManifest{}, nil, err
	}
	if int64(len(rawBytes)) > MaxManifestBytes {
		return model.ThemePackManifest{}, nil, fmt.Errorf("plugin.json 超出大小限制（最大 %d 字节）", MaxManifestBytes)
	}
	var raw rawPluginManifest
	if err := json.Unmarshal(StripJSONC(rawBytes), &raw); err != nil {
		return model.ThemePackManifest{}, nil, fmt.Errorf("解析 plugin.json 失败: %w", err)
	}

	name := strings.TrimSpace(raw.Name)
	if name == "" {
		name = fallbackID
	}
	display := strings.TrimSpace(raw.DisplayName)
	if display == "" {
		display = name
	}
	var warnings []string
	logo := strings.TrimSpace(raw.Logo)
	if logo != "" {
		if _, err := ResolveContainedFile(packDir, logo); err != nil {
			warnings = append(warnings, fmt.Sprintf("plugin.json logo 无效已忽略: %v", err))
			logo = ""
		}
	}
	if len(raw.I18n) > 0 {
		for k := range raw.I18n {
			if NormalizeLocaleTag(k) == "" {
				warnings = append(warnings, fmt.Sprintf("plugin.json i18n 包含不受支持的语言 %q（支持 %s），已忽略", k, strings.Join(supportedLocaleOrder, ", ")))
			}
		}
	}
	manifest := model.ThemePackManifest{
		Name:        name,
		UID:         NormalizeThemeUID(raw.StudioUID),
		Slug:        SanitizePackID(raw.StudioSlug),
		DisplayName: display,
		Description: strings.TrimSpace(raw.Description),
		Version:     strings.TrimSpace(raw.Version),
		AuthorName:  raw.Author.Name,
		AuthorURL:   safeHTTPURL(raw.Author.URL),
		Homepage:    safeHTTPURL(raw.Homepage),
		Repository:  safeHTTPURL(raw.Repository.URL),
		Logo:        logo,
		Tags:        cleanTags(raw.Tags),
		I18n:        SanitizeThemeI18n(raw.I18n),
	}
	return manifest, warnings, nil
}

func readThemeFile(packDir, filePath, fileName string, validateAssets bool) (parsedVariant, []string, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		return parsedVariant{}, nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > MaxThemeJSONBytes {
		return parsedVariant{}, nil, fmt.Errorf("主题文件超出 %d 字节限制", MaxThemeJSONBytes)
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return parsedVariant{}, nil, err
	}
	if int64(len(data)) > MaxThemeJSONBytes {
		return parsedVariant{}, nil, fmt.Errorf("主题文件超出 %d 字节限制", MaxThemeJSONBytes)
	}
	var raw rawThemeFile
	if err := json.Unmarshal(StripJSONC(data), &raw); err != nil {
		return parsedVariant{}, nil, fmt.Errorf("JSONC 解析失败: %w", err)
	}

	stem := strings.TrimSuffix(strings.TrimSuffix(fileName, ".jsonc"), ".json")
	id := strings.TrimSpace(raw.ID)
	if id == "" {
		id = stem
	}
	label := strings.TrimSpace(raw.Label)
	if label == "" {
		label = id
	}
	mode := normalizeMode(raw.Mode)
	seeds := sanitizeSeeds(raw.Seeds)
	syntax := sanitizeSyntax(raw.Syntax)
	studio := sanitizeStudioOptions(raw.Studio)

	var warnings []string
	slot, spec := pickStudioWallpaper(raw.Wallpapers, studio)
	wallpaperSrc := ""
	wallpaperRendering := "auto"
	wallpaperOpacity := 1.0
	if spec != nil && strings.TrimSpace(spec.Src) != "" {
		if !validateAssets {
			wallpaperSrc = strings.TrimSpace(spec.Src)
			wallpaperRendering = normalizeRendering(spec.Rendering)
			wallpaperOpacity = clampOpacity(spec.Opacity, 1.0)
		} else if _, _, wpErr := ValidateWallpaperFile(packDir, spec.Src); wpErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s 壁纸已忽略: %v", fileName, wpErr))
		} else {
			wallpaperSrc = strings.TrimSpace(spec.Src)
			wallpaperRendering = normalizeRendering(spec.Rendering)
			wallpaperOpacity = clampOpacity(spec.Opacity, 1.0)
		}
	}

	variant := model.ThemeVariant{
		ID:                 id,
		Label:              label,
		Mode:               mode,
		Seeds:              seeds,
		Syntax:             syntax,
		HasWallpaper:       wallpaperSrc != "",
		WallpaperSlot:      slot,
		WallpaperRendering: wallpaperRendering,
		WallpaperOpacity:   wallpaperOpacity,
		Studio:             studio,
	}
	summary := model.ThemeVariantSummary{
		ID:           id,
		Label:        label,
		Mode:         mode,
		HasWallpaper: wallpaperSrc != "",
		Preview:      buildPreviewPalette(mode, seeds),
	}
	return parsedVariant{variant: variant, summary: summary, wallpaperSrc: wallpaperSrc}, warnings, nil
}

func buildPackSummary(
	packDir, source, packID string,
	manifest model.ThemePackManifest,
	variants []parsedVariant,
) model.ThemePackSummary {
	summary := model.ThemePackSummary{
		Source:        source,
		PackID:        packID,
		UID:           manifest.UID,
		Slug:          manifest.Slug,
		Name:          manifest.Name,
		DisplayName:   manifest.DisplayName,
		Description:   manifest.Description,
		Version:       manifest.Version,
		AuthorName:    manifest.AuthorName,
		AuthorURL:     manifest.AuthorURL,
		Homepage:      manifest.Homepage,
		Repository:    manifest.Repository,
		Tags:          manifest.Tags,
		Directory:     packDir,
		I18n:          CloneThemeI18n(manifest.I18n),
		SearchAliases: CollectI18nSearchAliases(manifest.I18n, manifest.DisplayName, manifest.Description),
		Themes:        make([]model.ThemeVariantSummary, 0, len(variants)),
	}
	for _, v := range variants {
		summary.Themes = append(summary.Themes, v.summary)
		if v.variant.Mode == "dark" {
			summary.HasDark = true
		} else {
			summary.HasLight = true
		}
		if v.variant.HasWallpaper {
			summary.HasWallpaper = true
		}
	}
	return summary
}

// ValidatePath 自动识别目录或 .agtheme 压缩包并执行完整校验。
func ValidatePath(sourcePath string) model.ThemeValidationReport {
	fi, err := os.Stat(sourcePath)
	if err != nil {
		return model.ThemeValidationReport{
			Valid:  false,
			Errors: []string{fmt.Sprintf("无法访问路径 %s: %v", sourcePath, err)},
		}
	}
	if fi.IsDir() {
		return ValidateDirectory(sourcePath)
	}
	if !strings.HasSuffix(strings.ToLower(sourcePath), ArchiveExtension) && !strings.HasSuffix(strings.ToLower(sourcePath), ".zip") {
		return model.ThemeValidationReport{
			Valid:  false,
			Errors: []string{"仅支持主题目录、.agtheme 或 .zip 主题归档"},
		}
	}
	tmpDir, err := os.MkdirTemp("", "agstudio-theme-validate-*")
	if err != nil {
		return model.ThemeValidationReport{Valid: false, Errors: []string{err.Error()}}
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	if err := ExtractArchive(sourcePath, tmpDir); err != nil {
		return model.ThemeValidationReport{Valid: false, Errors: []string{err.Error()}}
	}
	report := ValidateDirectory(tmpDir)
	if report.PackID == "" {
		report.PackID = SanitizePackID(filepath.Base(sourcePath))
	}
	return report
}

// EnsureErrInvalidPack 在报告不合法时拼接错误摘要。
func EnsureErrInvalidPack(report model.ThemeValidationReport) error {
	if report.Valid {
		return nil
	}
	if len(report.Errors) == 0 {
		return errors.New("主题包校验失败")
	}
	return errors.New(strings.Join(report.Errors, "; "))
}
