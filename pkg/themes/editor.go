package themes

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func isCommunityPack(manifest model.ThemePackManifest) bool {
	return manifest.UID != "" && !strings.HasPrefix(manifest.UID, "local/")
}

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
		collectEditableWallpaperURLs(packDir, v.Wallpapers, wallpaperURLs, &warnings)
		variants = append(variants, v)
	}
	// 广场预览解压目录会立即清理。只携带校验过的精灵图，已安装包直接从源目录复制。
	var sprites map[string]string
	if source == model.ThemeSourceCommunity {
		manifest.ComposerPet = ReadPackComposerPetRaw(packDir)
	}
	if manifest.ComposerPet != nil {
		parsed, errs, _ := loadValidatedComposerPet(packDir, manifest.ComposerPet)
		if len(errs) > 0 {
			return model.EditableThemePack{}, fmt.Errorf("读取宠物精灵图失败: %s", strings.Join(errs, "；"))
		}
		if parsed != nil && len(parsed.spriteURLs) > 0 {
			sprites = parsed.spriteURLs
		}
	}
	readOnly := source == model.ThemeSourceCommunity || isCommunityPack(manifest) ||
		(source == model.ThemeSourceAntigravityPlugin && !IsPureThemePluginDir(packDir))
	return model.EditableThemePack{
		Source:        source,
		PackID:        packID,
		Directory:     packDir,
		ReadOnly:      readOnly,
		Manifest:      manifest,
		Variants:      variants,
		WallpaperURLs: wallpaperURLs,
		PetSpriteURLs: sprites,
		Warnings:      warnings,
	}, nil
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
	slices.Sort(fileNames)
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
	out := &model.ThemeWallpaperSpec{
		Src:       strings.TrimSpace(spec.Src),
		Rendering: normalizeRendering(spec.Rendering),
		Opacity:   clampOpacity(spec.Opacity, 1.0),
	}
	if spec.OpacityDefault > 0 && spec.OpacityDefault <= 1 {
		out.OpacityDefault = spec.OpacityDefault
	}
	if spec.OpacityStrong > 0 && spec.OpacityStrong <= 1 {
		out.OpacityStrong = spec.OpacityStrong
	}
	return out
}

func collectEditableWallpaperURLs(
	packDir string,
	wp model.ThemeWallpapersSpec,
	out map[string]string,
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
		mimeType, rawBytes, err := ValidateWallpaperFile(packDir, spec.Src)
		if err != nil {
			*warnings = append(*warnings, fmt.Sprintf("壁纸 %s 加载失败: %v", spec.Src, err))
			continue
		}
		out[spec.Src] = fmt.Sprintf("data:%s;base64,%s", mimeType, base64.StdEncoding.EncodeToString(rawBytes))
	}
}
