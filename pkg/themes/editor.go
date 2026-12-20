package themes

import (
	"encoding/base64"
	"encoding/json"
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

// LoadEditableDirectory 读取本地目录的完整主题包与壁纸预览 DataURL 映射，供主题工坊编辑与热预览。
func LoadEditableDirectory(packDir, source, packID string) (model.EditableThemePack, error) {
	manifest, warnings, err := readManifest(packDir, packID)
	if err != nil {
		return model.EditableThemePack{}, err
	}
	themesDir := filepath.Join(packDir, "themes")
	entries, err := os.ReadDir(themesDir)
	if err != nil {
		return model.EditableThemePack{}, fmt.Errorf("读取 themes 目录失败: %w", err)
	}
	fileNames := filterThemeJSONFiles(entries)
	variants := make([]model.EditableThemeVariant, 0, len(fileNames))
	wallpaperURLs := make(map[string]string)

	for _, name := range fileNames {
		if len(variants) >= MaxThemesPerPack {
			break
		}
		data, readErr := os.ReadFile(filepath.Join(themesDir, name))
		if readErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", name, readErr))
			continue
		}
		v, parseErr := parseEditableVariantBytes(data, name)
		if parseErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", name, parseErr))
			continue
		}
		collectEditableWallpaperURLs(v.Wallpapers, wallpaperURLs, func(src string) (string, []byte, error) {
			return ValidateWallpaperFile(packDir, src)
		}, &warnings)
		variants = append(variants, v)
	}
	readOnly := source == model.ThemeSourcePreset ||
		(source == model.ThemeSourceAntigravityPlugin && !IsPureThemePluginDir(packDir))
	return model.EditableThemePack{
		Source:        source,
		PackID:        packID,
		Directory:     packDir,
		ReadOnly:      readOnly,
		Manifest:      manifest,
		Variants:      variants,
		WallpaperURLs: wallpaperURLs,
		Warnings:      warnings,
	}, nil
}

// LoadEditableEmbeddedPreset 读取内嵌精选主题包的完整只读结构，供工坊预览与 Remix 另存。
func LoadEditableEmbeddedPreset(packID string) (model.EditableThemePack, error) {
	cleanID := SanitizePackID(packID)
	if !IsEmbeddedPreset(cleanID) {
		return model.EditableThemePack{}, fmt.Errorf("未找到内置精选主题 %q", packID)
	}
	root := path.Join("presets", cleanID)
	manifest, warnings, err := readEmbeddedManifest(root, cleanID)
	if err != nil {
		return model.EditableThemePack{}, err
	}
	entries, err := fs.ReadDir(embeddedPresetsFS, path.Join(root, "themes"))
	if err != nil {
		return model.EditableThemePack{}, err
	}
	fileNames := filterThemeJSONFiles(entries)
	variants := make([]model.EditableThemeVariant, 0, len(fileNames))
	wallpaperURLs := make(map[string]string)

	for _, name := range fileNames {
		data, readErr := fs.ReadFile(embeddedPresetsFS, path.Join(root, "themes", name))
		if readErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", name, readErr))
			continue
		}
		v, parseErr := parseEditableVariantBytes(data, name)
		if parseErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", name, parseErr))
			continue
		}
		collectEditableWallpaperURLs(v.Wallpapers, wallpaperURLs, func(src string) (string, []byte, error) {
			return readEmbeddedWallpaper(cleanID, src)
		}, &warnings)
		variants = append(variants, v)
	}
	return model.EditableThemePack{
		Source:        model.ThemeSourcePreset,
		PackID:        cleanID,
		ReadOnly:      true,
		Manifest:      manifest,
		Variants:      variants,
		WallpaperURLs: wallpaperURLs,
		Warnings:      warnings,
	}, nil
}

// ListPresetWallpapers 返回内置精选包中的主画幅壁纸（轻量 WebP 与动态 SVG），供工坊一键混搭复用。
func ListPresetWallpapers() []model.PresetWallpaperOption {
	var options []model.PresetWallpaperOption
	seen := make(map[string]bool)
	for _, packID := range curatedPresetOrder {
		pack, err := LoadEditableEmbeddedPreset(packID)
		if err != nil {
			continue
		}
		for _, v := range pack.Variants {
			spec := v.Wallpapers.Home
			if spec == nil || strings.TrimSpace(spec.Src) == "" {
				spec = v.Wallpapers.Background
			}
			if spec == nil || strings.TrimSpace(spec.Src) == "" {
				continue
			}
			rel := strings.TrimSpace(spec.Src)
			key := packID + "/" + rel
			if seen[key] {
				continue
			}
			dataURL := pack.WallpaperURLs[rel]
			if dataURL == "" {
				continue
			}
			seen[key] = true
			options = append(options, model.PresetWallpaperOption{
				Key:       key,
				PackID:    packID,
				PackName:  pack.Manifest.DisplayName,
				RelPath:   rel,
				Label:     v.Label,
				Mode:      v.Mode,
				Rendering: normalizeRendering(spec.Rendering),
				DataURL:   dataURL,
			})
		}
	}
	return options
}

// ReadLocalWallpaperPreview 校验用户通过系统选择器选取的单个壁纸文件并返回安全 DataURL。
func ReadLocalWallpaperPreview(absPath string) (model.PickedThemeWallpaper, error) {
	cleaned := strings.TrimSpace(absPath)
	if cleaned == "" {
		return model.PickedThemeWallpaper{}, errors.New("未选择壁纸文件")
	}
	info, err := os.Stat(cleaned)
	if err != nil {
		return model.PickedThemeWallpaper{}, fmt.Errorf("无法读取壁纸文件: %w", err)
	}
	if !info.Mode().IsRegular() {
		return model.PickedThemeWallpaper{}, errors.New("所选路径不是常规文件")
	}
	ext := strings.ToLower(filepath.Ext(cleaned))
	maxBytes, _, err := wallpaperFormatLimit(ext)
	if err != nil {
		return model.PickedThemeWallpaper{}, err
	}
	if info.Size() <= 0 || info.Size() > maxBytes {
		return model.PickedThemeWallpaper{}, fmt.Errorf("壁纸大小超出限制（允许 1..%d 字节）", maxBytes)
	}
	data, err := os.ReadFile(cleaned)
	if err != nil {
		return model.PickedThemeWallpaper{}, err
	}
	mimeType, err := ValidateWallpaperBytes(ext, data)
	if err != nil {
		return model.PickedThemeWallpaper{}, err
	}
	return model.PickedThemeWallpaper{
		FilePath:  cleaned,
		FileName:  filepath.Base(cleaned),
		MimeType:  mimeType,
		DataURL:   fmt.Sprintf("data:%s;base64,%s", mimeType, base64.StdEncoding.EncodeToString(data)),
		SizeBytes: info.Size(),
	}, nil
}

func filterThemeJSONFiles(entries []fs.DirEntry) []string {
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
	return fileNames
}

func parseEditableVariantBytes(data []byte, fileName string) (model.EditableThemeVariant, error) {
	if int64(len(data)) > MaxThemeJSONBytes {
		return model.EditableThemeVariant{}, fmt.Errorf("主题文件超出 %d 字节限制", MaxThemeJSONBytes)
	}
	var raw rawThemeFile
	if err := json.Unmarshal(StripJSONC(data), &raw); err != nil {
		return model.EditableThemeVariant{}, fmt.Errorf("JSONC 解析失败: %w", err)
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
	return model.EditableThemeVariant{
		FileName: fileName,
		ID:       id,
		Label:    label,
		Mode:     normalizeMode(raw.Mode),
		Seeds:    sanitizeSeeds(raw.Seeds),
		Syntax:   sanitizeSyntax(raw.Syntax),
		Wallpapers: model.ThemeWallpapersSpec{
			Background: sanitizeWallpaperSpec(raw.Wallpapers.Background),
			Home:       sanitizeWallpaperSpec(raw.Wallpapers.Home),
			Chat:       sanitizeWallpaperSpec(raw.Wallpapers.Chat),
			ChatColumn: sanitizeWallpaperSpec(raw.Wallpapers.ChatColumn),
		},
		Studio: sanitizeStudioOptions(raw.Studio),
	}, nil
}

func sanitizeWallpaperSpec(spec *model.ThemeWallpaperSpec) *model.ThemeWallpaperSpec {
	if spec == nil || strings.TrimSpace(spec.Src) == "" {
		return nil
	}
	return &model.ThemeWallpaperSpec{
		Src:       strings.TrimSpace(spec.Src),
		Rendering: normalizeRendering(spec.Rendering),
		Opacity:   clampOpacity(spec.Opacity, 1.0),
	}
}

func collectEditableWallpaperURLs(
	wp model.ThemeWallpapersSpec,
	out map[string]string,
	loader func(string) (string, []byte, error),
	warnings *[]string,
) {
	specs := []*model.ThemeWallpaperSpec{wp.Background, wp.Home, wp.Chat, wp.ChatColumn}
	for _, spec := range specs {
		if spec == nil || spec.Src == "" {
			continue
		}
		if _, exists := out[spec.Src]; exists {
			continue
		}
		mimeType, rawBytes, err := loader(spec.Src)
		if err != nil {
			*warnings = append(*warnings, fmt.Sprintf("壁纸 %s 加载失败: %v", spec.Src, err))
			continue
		}
		out[spec.Src] = fmt.Sprintf("data:%s;base64,%s", mimeType, base64.StdEncoding.EncodeToString(rawBytes))
	}
}
