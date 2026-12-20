package themes

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	// MaxInlineCoverSVGBytes 列表封面内联 SVG 的体积上限（64 KiB），避免大图撑爆内存。
	MaxInlineCoverSVGBytes = 64 << 10
	// MaxInlineCoverRasterBytes 列表封面内联轻量位图（WebP/JPG/PNG）的体积上限（260 KiB）。
	MaxInlineCoverRasterBytes = 260 << 10
)

type draftManifestAuthor struct {
	Name string `json:"name,omitempty"`
	URL  string `json:"url,omitempty"`
}

type draftManifestFile struct {
	Name        string               `json:"name"`
	DisplayName string               `json:"displayName"`
	Description string               `json:"description,omitempty"`
	Version     string               `json:"version,omitempty"`
	Author      *draftManifestAuthor `json:"author,omitempty"`
	Homepage    string               `json:"homepage,omitempty"`
	Repository  string               `json:"repository,omitempty"`
}

func attachInlineCover(
	summary *model.ThemePackSummary,
	variants []parsedVariant,
	loader func(src string) (string, []byte, error),
) {
	if summary == nil || len(variants) == 0 || loader == nil {
		return
	}
	chosen := pickCoverVariant(variants)
	summary.CoverBackground = chosen.summary.Preview.Background
	if chosen.wallpaperSrc == "" {
		return
	}
	mimeType, rawBytes, err := loader(chosen.wallpaperSrc)
	if err != nil {
		return
	}
	limit := MaxInlineCoverRasterBytes
	if mimeType == "image/svg+xml" {
		limit = MaxInlineCoverSVGBytes
	}
	if len(rawBytes) == 0 || len(rawBytes) > limit {
		return
	}
	summary.CoverDataURL = "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(rawBytes)
	summary.CoverRendering = chosen.variant.WallpaperRendering
}

func pickCoverVariant(variants []parsedVariant) parsedVariant {
	for _, v := range variants {
		if v.wallpaperSrc != "" && v.variant.Mode == "light" {
			return v
		}
	}
	for _, v := range variants {
		if v.wallpaperSrc != "" {
			return v
		}
	}
	for _, v := range variants {
		if v.variant.Mode == "light" {
			return v
		}
	}
	return variants[0]
}

// IsPureThemePluginDir 判断目标插件目录是否仅为纯主题插件（不包含 skills/agents/rules/mcp/hooks），
// 用于防止覆盖或卸载用户的功能型 Antigravity 插件。
func IsPureThemePluginDir(packDir string) bool {
	entries, err := os.ReadDir(packDir)
	if err != nil {
		return false
	}
	hasThemes := false
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		switch name {
		case "themes":
			if entry.IsDir() {
				hasThemes = true
			}
		case "assets", "plugin.json", "README.md", "LICENSE", "LICENSE.md":
			continue
		default:
			return false
		}
	}
	return hasThemes
}

// UninstallPureThemePlugin 安全卸载 ~/.gemini/config/plugins/<packID> 中的纯主题插件。
func UninstallPureThemePlugin(pluginsRoot, packID string) error {
	cleanID := SanitizePackID(packID)
	if cleanID == "" {
		return errors.New("无效的主题插件 ID")
	}
	root := filepath.Clean(pluginsRoot)
	target := filepath.Join(root, cleanID)
	if filepath.Dir(target) != root {
		return errors.New("非法主题插件路径")
	}
	if _, err := os.Stat(target); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("未找到已安装的宿主主题插件 %q", cleanID)
		}
		return err
	}
	if !IsPureThemePluginDir(target) {
		return fmt.Errorf("插件 %q 包含非主题扩展（如 skills/MCP/hooks），为安全起见请在 Antigravity App 的 Plugins 页面管理", cleanID)
	}
	return os.RemoveAll(target)
}

// InstallHostThemePlugin 将 .agtheme 或主题目录经安全校验后原子安装到 Antigravity 插件目录。
func InstallHostThemePlugin(sourcePath, pluginsRoot string) (model.ThemePackActionResult, error) {
	fi, err := os.Stat(sourcePath)
	if err != nil {
		return model.ThemePackActionResult{}, fmt.Errorf("无法读取主题源: %w", err)
	}
	if err := os.MkdirAll(pluginsRoot, 0o700); err != nil {
		return model.ThemePackActionResult{}, err
	}
	stagingDir, err := os.MkdirTemp(pluginsRoot, ".host-theme-*")
	if err != nil {
		return model.ThemePackActionResult{}, err
	}
	defer func() { _ = os.RemoveAll(stagingDir) }()

	if fi.IsDir() {
		if err := copyPackContents(sourcePath, stagingDir); err != nil {
			return model.ThemePackActionResult{}, err
		}
	} else {
		if err := ExtractArchive(sourcePath, stagingDir); err != nil {
			return model.ThemePackActionResult{}, err
		}
	}
	report := ValidateDirectory(stagingDir)
	if err := EnsureErrInvalidPack(report); err != nil {
		return model.ThemePackActionResult{}, err
	}
	packID := report.PackID
	if packID == "" {
		packID = SanitizePackID(filepath.Base(sourcePath))
	}
	if packID == "" {
		return model.ThemePackActionResult{}, errors.New("无法推导有效的主题插件 ID")
	}
	targetDir := filepath.Join(pluginsRoot, packID)
	if _, statErr := os.Stat(targetDir); statErr == nil && !IsPureThemePluginDir(targetDir) {
		return model.ThemePackActionResult{}, fmt.Errorf("插件目录 %q 已存在非主题插件，已拒绝覆盖", packID)
	}
	if err := ensurePluginManifest(stagingDir, packID, report.Manifest); err != nil {
		return model.ThemePackActionResult{}, err
	}
	if err := replaceDirectoryAtomically(stagingDir, targetDir); err != nil {
		return model.ThemePackActionResult{}, err
	}
	return model.ThemePackActionResult{
		PackID:     packID,
		Source:     model.ThemeSourceAntigravityPlugin,
		Directory:  targetDir,
		ThemeCount: report.ThemeCount,
		Warnings:   report.Warnings,
	}, nil
}

// SaveDraftPack 将主题工坊草稿经完整安全校验后原子写入 StudioThemesDir/<packID>。
func SaveDraftPack(destThemesRoot, sourceDir string, req model.SaveThemePackDraftRequest) (model.ThemePackActionResult, error) {
	packID := SanitizePackID(req.PackID)
	if packID == "" {
		packID = SanitizePackID(req.Manifest.Name)
	}
	if packID == "" {
		return model.ThemePackActionResult{}, errors.New("请提供合法的主题包 ID（仅限小写字母、数字和连字符）")
	}
	if len(req.Variants) == 0 {
		return model.ThemePackActionResult{}, errors.New("主题包至少需要包含一个主题变体")
	}
	if err := os.MkdirAll(destThemesRoot, 0o700); err != nil {
		return model.ThemePackActionResult{}, err
	}
	stagingDir, err := os.MkdirTemp(destThemesRoot, ".draft-*")
	if err != nil {
		return model.ThemePackActionResult{}, err
	}
	defer func() { _ = os.RemoveAll(stagingDir) }()

	if err := seedDraftAssets(stagingDir, sourceDir, req); err != nil {
		return model.ThemePackActionResult{}, err
	}
	if err := writeDraftFiles(stagingDir, packID, req.Manifest, req.Variants); err != nil {
		return model.ThemePackActionResult{}, err
	}
	report := ValidateDirectory(stagingDir)
	if err := EnsureErrInvalidPack(report); err != nil {
		return model.ThemePackActionResult{}, err
	}
	targetDir := filepath.Join(destThemesRoot, packID)
	if req.Target == model.ThemeSourceAntigravityPlugin {
		if _, statErr := os.Stat(targetDir); statErr == nil && !IsPureThemePluginDir(targetDir) {
			return model.ThemePackActionResult{}, fmt.Errorf("插件目录 %q 已存在非主题扩展，已拒绝覆盖", packID)
		}
	}
	if err := replaceDirectoryAtomically(stagingDir, targetDir); err != nil {
		return model.ThemePackActionResult{}, err
	}
	resSource := model.ThemeSourcePack
	if req.Target == model.ThemeSourceAntigravityPlugin {
		resSource = model.ThemeSourceAntigravityPlugin
	}
	return model.ThemePackActionResult{
		PackID:     packID,
		Source:     resSource,
		Directory:  targetDir,
		ThemeCount: report.ThemeCount,
		Warnings:   report.Warnings,
	}, nil
}

// PollDirectoryThemeDraft 轻量比对本地主题目录指纹，文件变更时返回最新完整可编辑包与校验错误。
func PollDirectoryThemeDraft(packDir, lastFingerprint string) model.ThemeDirWatchResult {
	fp, err := computeThemeDirFingerprint(packDir)
	if err != nil {
		return model.ThemeDirWatchResult{
			Changed: true,
			Valid:   false,
			Errors:  []string{fmt.Sprintf("无法读取监听目录: %v", err)},
		}
	}
	if lastFingerprint != "" && fp == lastFingerprint {
		return model.ThemeDirWatchResult{Changed: false, Fingerprint: fp, Valid: true}
	}
	dirName := filepath.Base(filepath.Clean(packDir))
	packID := SanitizePackID(dirName)
	if packID == "" {
		packID = "preview-dir"
	}
	report := ValidateDirectory(packDir)
	pack, loadErr := LoadEditableDirectory(packDir, model.ThemeSourcePack, packID)
	res := model.ThemeDirWatchResult{
		Changed:     true,
		Fingerprint: fp,
		Valid:       report.Valid && loadErr == nil,
		Errors:      report.Errors,
	}
	if loadErr != nil {
		res.Errors = append(res.Errors, loadErr.Error())
		return res
	}
	pack.ReadOnly = true
	res.Pack = &pack
	return res
}

func seedDraftAssets(stagingDir, sourceDir string, req model.SaveThemePackDraftRequest) error {
	if req.SourceType == model.ThemeSourcePreset && IsEmbeddedPreset(req.SourcePackID) {
		if err := copyEmbeddedAssetsOnly(req.SourcePackID, stagingDir); err != nil {
			return err
		}
	} else if sourceDir != "" {
		if err := copyLocalAssetsOnly(sourceDir, stagingDir); err != nil {
			return err
		}
	}
	for relSrc, presetKey := range req.PresetWallpapers {
		parts := strings.SplitN(strings.TrimSpace(presetKey), "/", 2)
		if len(parts) != 2 || !IsEmbeddedPreset(parts[0]) {
			return fmt.Errorf("无效的精选壁纸引用: %s", presetKey)
		}
		_, data, err := readEmbeddedWallpaper(parts[0], parts[1])
		if err != nil {
			return fmt.Errorf("读取精选壁纸 %s 失败: %w", presetKey, err)
		}
		if err := writeContainedAsset(stagingDir, relSrc, data); err != nil {
			return err
		}
	}
	for relSrc, absPath := range req.LocalWallpaperFiles {
		picked, err := ReadLocalWallpaperPreview(absPath)
		if err != nil {
			return fmt.Errorf("校验壁纸 %s 失败: %w", filepath.Base(absPath), err)
		}
		raw, err := os.ReadFile(picked.FilePath)
		if err != nil {
			return err
		}
		if err := writeContainedAsset(stagingDir, relSrc, raw); err != nil {
			return err
		}
	}
	return writeInlineDraftWallpapers(stagingDir, req.InlineWallpapers)
}

func writeInlineDraftWallpapers(stagingDir string, inline map[string]string) error {
	for relSrc, dataURL := range inline {
		raw, err := decodeAndValidateInlineWallpaper(relSrc, dataURL)
		if err != nil {
			return err
		}
		if err := writeContainedAsset(stagingDir, relSrc, raw); err != nil {
			return err
		}
	}
	return nil
}

func decodeAndValidateInlineWallpaper(relSrc, dataURL string) ([]byte, error) {
	trimmed := strings.TrimSpace(dataURL)
	commaIdx := strings.Index(trimmed, ",")
	if commaIdx <= 0 || !strings.HasPrefix(strings.ToLower(trimmed[:commaIdx]), "data:image/") || !strings.Contains(strings.ToLower(trimmed[:commaIdx]), ";base64") {
		return nil, fmt.Errorf("壁纸 %s 的图片编码格式无效", relSrc)
	}
	payload := strings.TrimSpace(trimmed[commaIdx+1:])
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return nil, fmt.Errorf("解码处理后的壁纸 %s 失败: %w", relSrc, err)
	}
	if _, err := ValidateWallpaperBytes(path.Ext(relSrc), raw); err != nil {
		return nil, fmt.Errorf("校验处理后的壁纸 %s 失败: %w", relSrc, err)
	}
	return raw, nil
}

func copyEmbeddedAssetsOnly(packID, dstDir string) error {
	root := path.Join("presets", SanitizePackID(packID))
	return walkEmbeddedPackFiles(root, func(slashRel string, data []byte) error {
		if !strings.HasPrefix(slashRel, "assets/") {
			return nil
		}
		return writeContainedAsset(dstDir, slashRel, data)
	})
}

func copyLocalAssetsOnly(srcDir, dstDir string) error {
	assetsRoot := filepath.Join(srcDir, "assets")
	if fi, err := os.Stat(assetsRoot); err != nil || !fi.IsDir() {
		return nil
	}
	return filepath.WalkDir(assetsRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return err
		}
		rel, relErr := filepath.Rel(srcDir, p)
		if relErr != nil {
			return relErr
		}
		slashRel := filepath.ToSlash(rel)
		if !isPackableThemeEntry(slashRel, false) {
			return nil
		}
		data, readErr := os.ReadFile(p)
		if readErr != nil {
			return readErr
		}
		return writeContainedAsset(dstDir, slashRel, data)
	})
}

func writeContainedAsset(stagingDir, relSrc string, data []byte) error {
	cleaned := path.Clean(strings.ReplaceAll(strings.TrimSpace(relSrc), "\\", "/"))
	if !strings.HasPrefix(cleaned, "assets/") || strings.Contains(cleaned, "..") {
		return fmt.Errorf("壁纸相对路径必须位于 assets/ 下: %s", relSrc)
	}
	target := filepath.Join(stagingDir, filepath.FromSlash(cleaned))
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	return os.WriteFile(target, data, 0o600)
}

func writeDraftFiles(
	stagingDir, packID string,
	manifest model.ThemePackManifest,
	variants []model.EditableThemeVariant,
) error {
	displayName := strings.TrimSpace(manifest.DisplayName)
	if displayName == "" {
		displayName = packID
	}
	version := strings.TrimSpace(manifest.Version)
	if version == "" {
		version = "1.0.0"
	}
	pluginDoc := draftManifestFile{
		Name:        packID,
		DisplayName: displayName,
		Description: strings.TrimSpace(manifest.Description),
		Version:     version,
		Homepage:    safeHTTPURL(manifest.Homepage),
		Repository:  safeHTTPURL(manifest.Repository),
	}
	if strings.TrimSpace(manifest.AuthorName) != "" || strings.TrimSpace(manifest.AuthorURL) != "" {
		pluginDoc.Author = &draftManifestAuthor{
			Name: strings.TrimSpace(manifest.AuthorName),
			URL:  safeHTTPURL(manifest.AuthorURL),
		}
	}
	rawManifest, err := json.MarshalIndent(pluginDoc, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(stagingDir, "plugin.json"), append(rawManifest, '\n'), 0o600); err != nil {
		return err
	}
	themesDir := filepath.Join(stagingDir, "themes")
	if err := os.MkdirAll(themesDir, 0o700); err != nil {
		return err
	}
	usedFiles := make(map[string]bool, len(variants))
	for i, v := range variants {
		fileName := sanitizeVariantFileName(v.FileName, v.Mode, i, usedFiles)
		doc := rawThemeFile{
			ID:     strings.TrimSpace(v.ID),
			Label:  strings.TrimSpace(v.Label),
			Mode:   normalizeMode(v.Mode),
			Seeds:  sanitizeSeeds(v.Seeds),
			Syntax: sanitizeSyntax(v.Syntax),
			Wallpapers: rawThemeWallpapers{
				Home:       sanitizeWallpaperSpec(v.Wallpapers.Home),
				Chat:       sanitizeWallpaperSpec(v.Wallpapers.Chat),
				ChatColumn: sanitizeWallpaperSpec(v.Wallpapers.ChatColumn),
			},
		}
		if doc.ID == "" {
			doc.ID = fmt.Sprintf("%s-%s", packID, doc.Mode)
		}
		if doc.Label == "" {
			doc.Label = displayName
		}
		rawTheme, marshalErr := json.MarshalIndent(doc, "", "  ")
		if marshalErr != nil {
			return marshalErr
		}
		if err := os.WriteFile(filepath.Join(themesDir, fileName), append(rawTheme, '\n'), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func sanitizeVariantFileName(raw, mode string, index int, used map[string]bool) string {
	base := strings.TrimSpace(filepath.Base(strings.ReplaceAll(raw, "\\", "/")))
	base = strings.TrimSuffix(strings.TrimSuffix(base, ".jsonc"), ".json")
	stem := SanitizePackID(base)
	if stem == "" {
		stem = normalizeMode(mode)
	}
	candidate := stem + ".json"
	if used[candidate] {
		candidate = fmt.Sprintf("%s-%d.json", stem, index+1)
	}
	used[candidate] = true
	return candidate
}

func computeThemeDirFingerprint(packDir string) (string, error) {
	var records []string
	count := 0
	err := filepath.WalkDir(packDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, relErr := filepath.Rel(packDir, p)
		if relErr != nil || rel == "." {
			return relErr
		}
		slashRel := filepath.ToSlash(rel)
		if !isPackableThemeEntry(slashRel, d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		count++
		if count > MaxArchiveFiles {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return nil
		}
		records = append(records, slashRel+"|"+strconv.FormatInt(info.ModTime().UnixNano(), 10)+"|"+strconv.FormatInt(info.Size(), 10))
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(records)
	sum := sha256.Sum256([]byte(strings.Join(records, "\n")))
	return hex.EncodeToString(sum[:12]), nil
}
