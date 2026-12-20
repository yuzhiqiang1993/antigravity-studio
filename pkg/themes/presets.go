package themes

import (
	"archive/zip"
	"embed"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

//go:embed all:presets
var embeddedPresetsFS embed.FS

// curatedPresetOrder 定义内置在 Studio 二进制内的精选主题（仅保留 Studio 品牌双模式主题，其余主题由社区仓库按需拉取）。
var curatedPresetOrder = []string{
	"antigravity-studio",
}

// IsEmbeddedPreset 判断给定 packID 是否属于内嵌只读精选主题包。
func IsEmbeddedPreset(packID string) bool {
	cleanID := SanitizePackID(packID)
	if cleanID == "" {
		return false
	}
	for _, id := range curatedPresetOrder {
		if id == cleanID {
			return true
		}
	}
	return false
}

// ScanEmbeddedPresets 返回全部内置精选主题包的轻量摘要（按精选顺序排列，不携带壁纸二进制数据）。
func ScanEmbeddedPresets() ([]model.ThemePackSummary, []string) {
	packs := make([]model.ThemePackSummary, 0, len(curatedPresetOrder))
	var warnings []string
	for _, packID := range curatedPresetOrder {
		loaded, err := loadEmbeddedPack(packID)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("内置精选主题 %s 加载失败: %v", packID, err))
			continue
		}
		if len(loaded.variants) == 0 {
			continue
		}
		packs = append(packs, loaded.summary)
		warnings = append(warnings, loaded.warnings...)
	}
	return packs, warnings
}

// LoadEmbeddedPresetActivePayload 按需加载指定内置精选主题包的匹配变体与单张动态壁纸。
func LoadEmbeddedPresetActivePayload(
	packID, themeLabel, themeID, resolvedMode string,
	wallpaperEnabled bool,
	wallpaperOpacityOverride *float64,
) model.ActiveThemePayload {
	loaded, err := loadEmbeddedPack(packID)
	if err != nil || len(loaded.variants) == 0 {
		reason := "内置精选主题未找到"
		if err != nil {
			reason = err.Error()
		}
		return model.ActiveThemePayload{Found: false, FallbackReason: reason}
	}

	selected := selectVariant(loaded.variants, themeLabel, themeID, resolvedMode)
	payload := model.ActiveThemePayload{
		Found:       true,
		Source:      model.ThemeSourcePreset,
		PackID:      loaded.summary.PackID,
		DisplayName: loaded.summary.DisplayName,
		Variant:     selected.variant,
	}

	if wallpaperEnabled && selected.wallpaperSrc != "" {
		mimeType, rawBytes, wpErr := readEmbeddedWallpaper(loaded.summary.PackID, selected.wallpaperSrc)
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

// PackEmbeddedPreset 将指定内置精选主题包打包为标准单文件 .agtheme 归档。
func PackEmbeddedPreset(packID, outputPath string) (model.ThemePackActionResult, error) {
	loaded, err := loadEmbeddedPack(packID)
	if err != nil {
		return model.ThemePackActionResult{}, err
	}
	target := strings.TrimSpace(outputPath)
	if target == "" {
		return model.ThemePackActionResult{}, errors.New("请指定导出 .agtheme 文件路径")
	}
	if !strings.HasSuffix(strings.ToLower(target), ArchiveExtension) && !strings.HasSuffix(strings.ToLower(target), ".zip") {
		target += ArchiveExtension
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return model.ThemePackActionResult{}, err
	}

	tmpPath := target + ".tmp"
	if err := writeEmbeddedThemeZip(loaded.summary.PackID, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		return model.ThemePackActionResult{}, err
	}
	if err := os.Rename(tmpPath, target); err != nil {
		_ = os.Remove(tmpPath)
		return model.ThemePackActionResult{}, err
	}
	return model.ThemePackActionResult{
		PackID:     loaded.summary.PackID,
		Source:     model.ThemeSourcePreset,
		OutputPath: target,
		ThemeCount: len(loaded.variants),
		Warnings:   loaded.warnings,
	}, nil
}

// ExportEmbeddedPresetToDirectory 将指定内置精选主题包原子复制到目标目录（如 Antigravity 插件目录）。
func ExportEmbeddedPresetToDirectory(packID, destRoot string) (model.ThemeExportToAppResult, error) {
	return ExportEmbeddedPresetToDirectoryForLocale(packID, destRoot, false)
}

// ExportEmbeddedPresetToDirectoryForLocale 按宿主语言将内置精选主题包原子写入目标插件目录。
// 当 useChinese 为 true 时，themes/*.json 的 label 与 plugin.json 写入中文名；否则写入英文名。
func ExportEmbeddedPresetToDirectoryForLocale(packID, destRoot string, useChinese bool) (model.ThemeExportToAppResult, error) {
	loaded, err := loadEmbeddedPack(packID)
	if err != nil {
		return model.ThemeExportToAppResult{}, err
	}
	cleanID := loaded.summary.PackID
	if err := os.MkdirAll(destRoot, 0o700); err != nil {
		return model.ThemeExportToAppResult{}, err
	}
	targetDir := filepath.Join(destRoot, cleanID)
	overwritten := false
	if _, statErr := os.Stat(targetDir); statErr == nil {
		overwritten = true
	}

	stagingDir, err := os.MkdirTemp(destRoot, ".theme-preset-export-*")
	if err != nil {
		return model.ThemeExportToAppResult{}, err
	}
	defer func() { _ = os.RemoveAll(stagingDir) }()

	if err := copyEmbeddedPackContents(cleanID, stagingDir); err != nil {
		return model.ThemeExportToAppResult{}, err
	}
	if err := ensurePluginManifest(stagingDir, cleanID, loaded.manifest); err != nil {
		return model.ThemeExportToAppResult{}, err
	}
	if meta, ok := curatedPresetI18n[cleanID]; ok {
		if _, locErr := applyLocalizedPresetMetadata(stagingDir, meta, useChinese, false); locErr != nil {
			return model.ThemeExportToAppResult{}, locErr
		}
	}
	if err := replaceDirectoryAtomically(stagingDir, targetDir); err != nil {
		return model.ThemeExportToAppResult{}, err
	}
	return model.ThemeExportToAppResult{
		PackID:      cleanID,
		TargetDir:   targetDir,
		Overwritten: overwritten,
	}, nil
}

func loadEmbeddedPack(packID string) (loadedPack, error) {
	cleanID := SanitizePackID(packID)
	if !IsEmbeddedPreset(cleanID) {
		return loadedPack{}, fmt.Errorf("未找到内置精选主题 %q", packID)
	}
	root := path.Join("presets", cleanID)
	manifest, warnings, err := readEmbeddedManifest(root, cleanID)
	if err != nil {
		return loadedPack{}, err
	}
	themesRoot := path.Join(root, "themes")
	entries, err := fs.ReadDir(embeddedPresetsFS, themesRoot)
	if err != nil {
		return loadedPack{}, fmt.Errorf("读取精选主题变体失败: %w", err)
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
	sort.Strings(fileNames)

	variants := make([]parsedVariant, 0, len(fileNames))
	seenIDs := make(map[string]bool, len(fileNames))
	for _, name := range fileNames {
		rawBytes, readErr := fs.ReadFile(embeddedPresetsFS, path.Join(themesRoot, name))
		if readErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", name, readErr))
			continue
		}
		parsed, fileWarnings, parseErr := parseThemeFileBytes(rawBytes, name, func(src string) error {
			_, _, wpErr := readEmbeddedWallpaper(cleanID, src)
			return wpErr
		})
		warnings = append(warnings, fileWarnings...)
		if parseErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", name, parseErr))
			continue
		}
		idKey := strings.ToLower(parsed.variant.ID)
		if seenIDs[idKey] {
			continue
		}
		seenIDs[idKey] = true
		variants = append(variants, parsed)
	}
	sort.SliceStable(variants, func(i, j int) bool {
		return strings.ToLower(variants[i].variant.ID) < strings.ToLower(variants[j].variant.ID)
	})
	summary := buildPackSummary("", model.ThemeSourcePreset, cleanID, manifest, variants)
	attachInlineCover(&summary, variants, func(src string) (string, []byte, error) {
		return readEmbeddedWallpaper(cleanID, src)
	})
	return loadedPack{summary: summary, manifest: manifest, variants: variants, warnings: warnings}, nil
}

func readEmbeddedManifest(root, packID string) (model.ThemePackManifest, []string, error) {
	rawBytes, err := fs.ReadFile(embeddedPresetsFS, path.Join(root, "plugin.json"))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return model.ThemePackManifest{Name: packID, DisplayName: packID}, nil, nil
		}
		return model.ThemePackManifest{}, nil, err
	}
	return parseManifestBytes(rawBytes, packID, func(logo string) error {
		_, relErr := resolveEmbeddedRelativePath(root, logo)
		return relErr
	})
}

func resolveEmbeddedRelativePath(root, relPath string) (string, error) {
	trimmed := strings.TrimSpace(relPath)
	if trimmed == "" || strings.Contains(trimmed, "://") || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "\\") {
		return "", fmt.Errorf("非法的精选主题资产路径: %s", relPath)
	}
	cleaned := path.Clean(strings.ReplaceAll(trimmed, "\\", "/"))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("越界的精选主题资产路径: %s", relPath)
	}
	full := path.Join(root, cleaned)
	if _, err := fs.Stat(embeddedPresetsFS, full); err != nil {
		return "", err
	}
	return full, nil
}

func readEmbeddedWallpaper(packID, relPath string) (string, []byte, error) {
	full, err := resolveEmbeddedRelativePath(path.Join("presets", packID), relPath)
	if err != nil {
		return "", nil, err
	}
	data, err := fs.ReadFile(embeddedPresetsFS, full)
	if err != nil {
		return "", nil, err
	}
	mimeType, err := ValidateWallpaperBytes(path.Ext(full), data)
	if err != nil {
		return "", nil, err
	}
	return mimeType, data, nil
}

func writeEmbeddedThemeZip(packID, outPath string) error {
	outFile, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(outFile)
	root := path.Join("presets", packID)
	walkErr := walkEmbeddedPackFiles(root, func(slashRel string, data []byte) error {
		w, createErr := zw.Create(slashRel)
		if createErr != nil {
			return createErr
		}
		_, writeErr := w.Write(data)
		return writeErr
	})
	closeZipErr := zw.Close()
	closeFileErr := outFile.Close()
	if walkErr != nil {
		return walkErr
	}
	if closeZipErr != nil {
		return closeZipErr
	}
	return closeFileErr
}

func copyEmbeddedPackContents(packID, dstDir string) error {
	root := path.Join("presets", packID)
	return walkEmbeddedPackFiles(root, func(slashRel string, data []byte) error {
		target := filepath.Join(dstDir, filepath.FromSlash(slashRel))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o600)
	})
}

func walkEmbeddedPackFiles(root string, fn func(slashRel string, data []byte) error) error {
	var totalBytes int64
	fileCount := 0
	return fs.WalkDir(embeddedPresetsFS, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == root {
			return err
		}
		slashRel := strings.TrimPrefix(p, root+"/")
		if !isPackableThemeEntry(slashRel, d.IsDir()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		fileCount++
		if fileCount > MaxArchiveFiles {
			return fmt.Errorf("主题文件数量超出 %d 上限", MaxArchiveFiles)
		}
		data, readErr := fs.ReadFile(embeddedPresetsFS, p)
		if readErr != nil {
			return readErr
		}
		totalBytes += int64(len(data))
		if totalBytes > MaxArchiveTotalBytes {
			return fmt.Errorf("主题包总大小超出 %d 字节限制", MaxArchiveTotalBytes)
		}
		return fn(slashRel, data)
	})
}
