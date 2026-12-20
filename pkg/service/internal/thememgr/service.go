package thememgr

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/themes"
)

// Service 编排 Studio 本地主题库与 Antigravity 插件目录（只读发现 + 手动导出 + 社区主题广场）。
type Service struct {
	Paths              *store.AppDataPaths
	Config             *store.ConfigStore
	UpdateConfig       func(func(*model.AppConfig) error) (model.AppConfig, error)
	EmitThemesChanged  func()
	HostAppStoragePath func() string
	HTTPTransport      http.RoundTripper
	OpContext          func() context.Context
}

func (s *Service) hostLocaleTag() string {
	var expEnabled bool
	var overrides map[string]bool
	if s.Config != nil {
		if snap := s.Config.ReadOnlySnapshot(); snap != nil {
			expEnabled = snap.HostExperiments.Enabled
			overrides = snap.HostExperiments.Overrides
		}
	}
	appStoragePath := ""
	if s.HostAppStoragePath != nil {
		appStoragePath = s.HostAppStoragePath()
	}
	return themes.ResolveHostLocaleTag(expEnabled, overrides, appStoragePath)
}

func (s *Service) studioLocaleTag() string {
	if s.Config == nil {
		return "zh-CN"
	}
	if snap := s.Config.ReadOnlySnapshot(); snap != nil {
		if norm := themes.NormalizeLocaleTag(snap.Language); norm != "" {
			return norm
		}
		if model.IsEnglishLanguage(snap.Language) {
			return "en-US"
		}
	}
	return "zh-CN"
}

// SyncInstalledHostThemeLabels 让已安装的带 i18n 主题在 Antigravity 预设下拉框里自动跟随当前宿主语言。
func (s *Service) SyncInstalledHostThemeLabels() {
	if s.Paths == nil {
		return
	}
	if updated, err := themes.SyncInstalledHostLabels(s.Paths.AntigravityPluginsDir(), s.hostLocaleTag()); err == nil && updated > 0 {
		s.notifyChanged()
	}
}

// ListThemes 扫描并返回所有可用主题包轻量摘要（不含壁纸二进制内容）。
func (s *Service) ListThemes() model.ThemeCatalogSnapshot {
	themesDir := s.Paths.ThemesDir()
	pluginsDir := s.Paths.AntigravityPluginsDir()
	discoverPlugins := true
	if s.Config != nil {
		discoverPlugins = s.Config.Get().ThemeProfile.IsDiscoverAppPluginsEnabled()
	}
	if discoverPlugins {
		_, _ = themes.SyncInstalledHostLabels(pluginsDir, s.hostLocaleTag())
	}

	studioLocale := s.studioLocaleTag()
	packs, warnings := themes.ScanEmbeddedPresets()
	presetI18nByID := make(map[string]map[string]model.ThemeLocaleEntry, len(packs))
	for i := range packs {
		if len(packs[i].I18n) > 0 {
			presetI18nByID[strings.ToLower(packs[i].PackID)] = packs[i].I18n
		}
		themes.LocalizePackSummary(&packs[i], studioLocale)
	}
	hostState := s.readHostActiveState()
	localPacks, localWarnings := themes.ScanRoot(themesDir, model.ThemeSourcePack)
	for i := range localPacks {
		themes.LocalizePackSummary(&localPacks[i], studioLocale)
	}
	installedByID := make(map[string]model.ThemePackSummary)
	installedByUID := make(map[string]model.ThemePackSummary)
	if discoverPlugins {
		pluginPacks, pluginWarnings := themes.ScanRoot(pluginsDir, model.ThemeSourceAntigravityPlugin)
		for i := range pluginPacks {
			if len(pluginPacks[i].I18n) == 0 {
				if presetI18n, ok := presetI18nByID[strings.ToLower(pluginPacks[i].PackID)]; ok {
					pluginPacks[i].I18n = themes.CloneThemeI18n(presetI18n)
					_, _ = themes.SyncPackHostLabelsForLocale(pluginPacks[i].Directory, s.hostLocaleTag(), presetI18n, true)
				}
			}
			pluginPacks[i].InstalledInApp = true
			activeMode := themes.PackActiveHostMode(pluginPacks[i], hostState)
			pluginPacks[i].ActiveInHost = activeMode != ""
			pluginPacks[i].ActiveHostMode = activeMode
			themes.LocalizePackSummary(&pluginPacks[i], studioLocale)
			installedByID[strings.ToLower(pluginPacks[i].PackID)] = pluginPacks[i]
			if uid := themes.NormalizeThemeUID(pluginPacks[i].UID); uid != "" {
				installedByUID[uid] = pluginPacks[i]
			}
		}
		packs = append(packs, pluginPacks...)
		warnings = append(warnings, pluginWarnings...)
	}
	matchInstalled := func(p *model.ThemePackSummary) {
		uid := themes.NormalizeThemeUID(p.UID)
		if uid != "" {
			if inst, ok := installedByUID[uid]; ok {
				p.InstalledInApp = true
				p.InstalledVersion = inst.Version
				p.HasUpdate = themes.CompareThemeVersions(p.Version, inst.Version) > 0
				p.ActiveInHost = inst.ActiveInHost
				p.ActiveHostMode = inst.ActiveHostMode
				return
			}
		}
		if inst, ok := installedByID[strings.ToLower(p.PackID)]; ok {
			p.InstalledInApp = true
			p.InstalledVersion = inst.Version
			p.HasUpdate = themes.CompareThemeVersions(p.Version, inst.Version) > 0
			p.ActiveInHost = inst.ActiveInHost
			p.ActiveHostMode = inst.ActiveHostMode
		}
	}
	for i := range packs {
		if packs[i].Source == model.ThemeSourcePreset {
			matchInstalled(&packs[i])
		}
	}
	for i := range localPacks {
		matchInstalled(&localPacks[i])
	}
	packs = append(packs, localPacks...)
	warnings = append(warnings, localWarnings...)
	if packs == nil {
		packs = []model.ThemePackSummary{}
	}
	return model.ThemeCatalogSnapshot{
		Packs:                 packs,
		StudioThemesDir:       themesDir,
		AppPluginsDir:         pluginsDir,
		DiscoverAppPlugins:    discoverPlugins,
		HostThemeMode:         hostState.ThemeMode,
		HostActiveLightPreset: hostState.ActiveLightPreset,
		HostActiveDarkPreset:  hostState.ActiveDarkPreset,
		Warnings:              warnings,
	}
}

// GetActiveTheme 按需加载当前激活外部主题的完整变体与壁纸数据（内置主题返回 Found=false）。
func (s *Service) GetActiveTheme(resolvedMode string) model.ActiveThemePayload {
	if s.Config == nil {
		return model.ActiveThemePayload{Found: false}
	}
	profile := model.NormalizeThemeProfileConfig(s.Config.Get().ThemeProfile)
	if profile.Source == model.ThemeSourceBuiltin || profile.PackID == "" {
		return model.ActiveThemePayload{Found: false}
	}
	if profile.Source == model.ThemeSourcePreset {
		return themes.LoadEmbeddedPresetActivePayload(
			profile.PackID,
			profile.ThemeLabel,
			profile.ThemeID,
			resolvedMode,
			profile.IsWallpaperEnabled(),
			profile.WallpaperOpacity,
		)
	}
	if profile.Source == model.ThemeSourceAntigravityPlugin && !profile.IsDiscoverAppPluginsEnabled() {
		return model.ActiveThemePayload{
			Found:          false,
			FallbackReason: "已关闭 Antigravity 插件主题自动发现",
		}
	}
	packDir, err := s.resolvePackDirectory(profile.Source, profile.PackID)
	if err != nil {
		return model.ActiveThemePayload{Found: false, FallbackReason: err.Error()}
	}
	return themes.LoadActivePayload(
		packDir,
		profile.Source,
		profile.PackID,
		profile.ThemeLabel,
		profile.ThemeID,
		resolvedMode,
		profile.IsWallpaperEnabled(),
		profile.WallpaperOpacity,
	)
}

// ValidatePath 校验目录或 .agtheme 压缩包是否合规。
func (s *Service) ValidatePath(sourcePath string) model.ThemeValidationReport {
	return themes.ValidatePath(strings.TrimSpace(sourcePath))
}

// InstallFromPath 安装本地主题目录或 .agtheme 压缩包至 Studio 主题目录。
func (s *Service) InstallFromPath(sourcePath string) (model.ThemePackActionResult, error) {
	trimmed := strings.TrimSpace(sourcePath)
	if trimmed == "" {
		return model.ThemePackActionResult{}, errors.New("请提供主题目录或 .agtheme 文件路径")
	}
	res, err := themes.InstallFromPath(trimmed, s.Paths.ThemesDir())
	if err != nil {
		return model.ThemePackActionResult{}, err
	}
	s.notifyChanged()
	return res, nil
}

// PackDirectory 将本地主题目录打包为 .agtheme 文件。
func (s *Service) PackDirectory(sourceDir, outputPath string) (model.ThemePackActionResult, error) {
	trimmed := strings.TrimSpace(sourceDir)
	if trimmed == "" {
		return model.ThemePackActionResult{}, errors.New("请提供待打包的主题目录路径")
	}
	return themes.PackDirectory(trimmed, strings.TrimSpace(outputPath))
}

// ExportPackArchive 将内置精选、本地主题包或发现的插件主题导出打包为 .agtheme 文件。
func (s *Service) ExportPackArchive(source, packID, outputPath string) (model.ThemePackActionResult, error) {
	if strings.EqualFold(strings.TrimSpace(source), model.ThemeSourcePreset) {
		return themes.PackEmbeddedPreset(packID, strings.TrimSpace(outputPath))
	}
	packDir, err := s.resolvePackDirectory(source, packID)
	if err != nil {
		return model.ThemePackActionResult{}, err
	}
	return themes.PackDirectory(packDir, strings.TrimSpace(outputPath))
}

// ExportToAntigravity 将 Studio 精选或本地主题包复制导出到 ~/.gemini/config/plugins/<packID>。
func (s *Service) ExportToAntigravity(source, packID string) (model.ThemeExportToAppResult, error) {
	normSource := strings.ToLower(strings.TrimSpace(source))
	if normSource == model.ThemeSourceAntigravityPlugin {
		return model.ThemeExportToAppResult{}, errors.New("该主题已位于 Antigravity 插件目录中，无需重复导出")
	}
	if normSource == model.ThemeSourcePreset {
		res, err := themes.ExportEmbeddedPresetToDirectoryForLocale(packID, s.Paths.AntigravityPluginsDir(), s.hostLocaleTag())
		if err != nil {
			return model.ThemeExportToAppResult{}, err
		}
		s.reportCommunityInstallAsync("yuzhiqiang1993/"+res.PackID, res.PackID)
		s.notifyChanged()
		return res, nil
	}
	if normSource == "" {
		normSource = model.ThemeSourcePack
		if _, err := s.resolvePackDirectory(model.ThemeSourcePack, packID); err != nil && themes.IsEmbeddedPreset(packID) {
			res, presetErr := themes.ExportEmbeddedPresetToDirectoryForLocale(packID, s.Paths.AntigravityPluginsDir(), s.hostLocaleTag())
			if presetErr != nil {
				return model.ThemeExportToAppResult{}, presetErr
			}
			s.notifyChanged()
			return res, nil
		}
	}
	packDir, err := s.resolvePackDirectory(normSource, packID)
	if err != nil {
		return model.ThemeExportToAppResult{}, err
	}
	res, err := themes.ExportPackToDirectory(packDir, s.Paths.AntigravityPluginsDir(), packID)
	if err != nil {
		return model.ThemeExportToAppResult{}, err
	}
	s.notifyChanged()
	return res, nil
}

// UninstallPack 卸载 Studio 本地已安装的主题包（绝不删除 Antigravity 插件目录内的内容）。
func (s *Service) UninstallPack(packID string) error {
	cleanID := themes.SanitizePackID(packID)
	if cleanID == "" {
		return errors.New("无效的主题包 ID")
	}
	rootDir := filepath.Clean(s.Paths.ThemesDir())
	targetDir := filepath.Join(rootDir, cleanID)
	if filepath.Dir(targetDir) != rootDir {
		return errors.New("非法主题路径")
	}
	if _, err := os.Stat(targetDir); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("未找到已安装的主题包 %q", cleanID)
		}
		return err
	}
	if err := os.RemoveAll(targetDir); err != nil {
		return fmt.Errorf("卸载主题包失败: %w", err)
	}

	if s.Config != nil && s.UpdateConfig != nil {
		cur := model.NormalizeThemeProfileConfig(s.Config.Get().ThemeProfile)
		if cur.Source == model.ThemeSourcePack && cur.PackID == cleanID {
			_, _ = s.UpdateConfig(func(cfg *model.AppConfig) error {
				cfg.ThemeProfile.Source = model.ThemeSourceBuiltin
				cfg.ThemeProfile.PackID = ""
				cfg.ThemeProfile.ThemeLabel = ""
				cfg.ThemeProfile.ThemeID = ""
				return nil
			})
		}
	}
	s.notifyChanged()
	return nil
}

// ApplyTheme 统一更新主题模式、内置色板、外部主题包及壁纸覆写偏好。
func (s *Service) ApplyTheme(req model.ApplyThemeRequest) (model.AppConfig, error) {
	if s.UpdateConfig == nil {
		return model.AppConfig{}, errors.New("配置更新服务未就绪")
	}
	return s.UpdateConfig(func(cfg *model.AppConfig) error {
		if req.ThemeMode != nil {
			cfg.ThemeMode = model.NormalizeThemeMode(*req.ThemeMode)
		}
		if req.ThemePalette != nil {
			palette := strings.ToLower(strings.TrimSpace(*req.ThemePalette))
			if palette != "" {
				cfg.ThemePalette = palette
			}
		}
		next := model.NormalizeThemeProfileConfig(cfg.ThemeProfile)
		if req.DiscoverAppPlugins != nil {
			v := *req.DiscoverAppPlugins
			next.DiscoverAppPlugins = &v
		}
		if req.WallpaperEnabled != nil {
			v := *req.WallpaperEnabled
			next.WallpaperEnabled = &v
		}
		if req.WallpaperOpacity != nil {
			op := *req.WallpaperOpacity
			next.WallpaperOpacity = &op
		}
		if req.Source != nil {
			next.Source = *req.Source
		}
		if req.PackID != nil {
			next.PackID = *req.PackID
			if req.Source == nil && strings.TrimSpace(next.PackID) != "" {
				if _, err := s.resolvePackDirectory(model.ThemeSourcePack, next.PackID); err == nil {
					next.Source = model.ThemeSourcePack
				} else if themes.IsEmbeddedPreset(next.PackID) {
					next.Source = model.ThemeSourcePreset
				} else {
					next.Source = model.ThemeSourcePack
				}
			}
		}
		if req.ThemeLabel != nil {
			next.ThemeLabel = *req.ThemeLabel
		}
		if req.ThemeID != nil {
			next.ThemeID = *req.ThemeID
		}
		next = model.NormalizeThemeProfileConfig(next)
		if next.Source != model.ThemeSourceBuiltin {
			payload, err := s.resolveVariantForApply(next, cfg.ThemeMode)
			if err != nil {
				return err
			}
			if !payload.Found {
				return fmt.Errorf("主题包 %q 中未找到可用主题", next.PackID)
			}
			if next.ThemeLabel == "" {
				next.ThemeLabel = payload.Variant.Label
			}
			if next.ThemeID == "" {
				next.ThemeID = payload.Variant.ID
			}
		}
		cfg.ThemeProfile = next
		return nil
	})
}

func (s *Service) resolveVariantForApply(profile model.ThemeProfileConfig, themeMode string) (model.ActiveThemePayload, error) {
	if profile.Source == model.ThemeSourcePreset {
		payload := themes.LoadEmbeddedPresetActivePayload(profile.PackID, profile.ThemeLabel, profile.ThemeID, themeMode, false, nil)
		if !payload.Found {
			return payload, fmt.Errorf("未找到内置精选主题 %q", profile.PackID)
		}
		return payload, nil
	}
	packDir, err := s.resolvePackDirectory(profile.Source, profile.PackID)
	if err != nil {
		return model.ActiveThemePayload{}, err
	}
	return themes.LoadActivePayload(packDir, profile.Source, profile.PackID, profile.ThemeLabel, profile.ThemeID, themeMode, false, nil), nil
}

func (s *Service) resolvePackDirectory(source, packID string) (string, error) {
	trimmedID := strings.TrimSpace(packID)
	if trimmedID == "" || strings.Contains(trimmedID, "/") || strings.Contains(trimmedID, "\\") || trimmedID == "." || trimmedID == ".." {
		return "", fmt.Errorf("非法的主题包标识 %q", packID)
	}
	var root string
	switch strings.ToLower(strings.TrimSpace(source)) {
	case model.ThemeSourcePack:
		root = s.Paths.ThemesDir()
	case model.ThemeSourceAntigravityPlugin:
		root = s.Paths.AntigravityPluginsDir()
	default:
		return "", fmt.Errorf("未知主题来源 %q", source)
	}
	cleanRoot := filepath.Clean(root)
	candidate := filepath.Join(cleanRoot, trimmedID)
	if filepath.Dir(candidate) != cleanRoot {
		return "", fmt.Errorf("非法的主题包路径 %q", packID)
	}
	fi, err := os.Stat(candidate)
	if err != nil || !fi.IsDir() {
		return "", fmt.Errorf("未找到主题包 %q", trimmedID)
	}
	return candidate, nil
}

func (s *Service) notifyChanged() {
	if s.EmitThemesChanged != nil {
		s.EmitThemesChanged()
	}
}

// GetEditablePack 读取指定主题包的完整编辑结构与壁纸 DataURL 映射，供主题工坊实时调校。
func (s *Service) GetEditablePack(source, packID string) (model.EditableThemePack, error) {
	normSource := strings.ToLower(strings.TrimSpace(source))
	if normSource == model.ThemeSourcePreset {
		pack, err := themes.LoadEditableEmbeddedPreset(packID)
		if err != nil {
			return model.EditableThemePack{}, err
		}
		themes.LocalizeEditablePack(&pack, s.studioLocaleTag(), nil)
		return pack, nil
	}
	packDir, err := s.resolvePackDirectory(normSource, packID)
	if err != nil {
		return model.EditableThemePack{}, err
	}
	pack, err := themes.LoadEditableDirectory(packDir, normSource, strings.TrimSpace(packID))
	if err != nil {
		return model.EditableThemePack{}, err
	}
	themes.LocalizeEditablePack(&pack, s.studioLocaleTag(), nil)
	return pack, nil
}

// ListPresetWallpapers 返回内置精选包自带的动态 SVG 壁纸目录，供主题工坊自由混搭。
func (s *Service) ListPresetWallpapers() []model.PresetWallpaperOption {
	return themes.ListPresetWallpapers()
}

// PreviewLocalWallpaper 对用户选中的本地图片/SVG 做完整安全校验并返回预览 DataURL。
func (s *Service) PreviewLocalWallpaper(filePath string) (model.PickedThemeWallpaper, error) {
	return themes.ReadLocalWallpaperPreview(filePath)
}

// SaveDraftPack 将工坊草稿原子保存至 Antigravity 插件目录或 Studio 本地主题库。
func (s *Service) SaveDraftPack(req model.SaveThemePackDraftRequest) (model.ThemePackActionResult, error) {
	sourceDir := ""
	if req.SourceType != "" && req.SourceType != model.ThemeSourcePreset && req.SourcePackID != "" {
		if dir, err := s.resolvePackDirectory(req.SourceType, req.SourcePackID); err == nil {
			sourceDir = dir
		}
	}
	destRoot := s.Paths.ThemesDir()
	if strings.EqualFold(strings.TrimSpace(req.Target), model.ThemeSourceAntigravityPlugin) {
		req.Target = model.ThemeSourceAntigravityPlugin
		destRoot = s.Paths.AntigravityPluginsDir()
	}
	res, err := themes.SaveDraftPack(destRoot, sourceDir, req)
	if err != nil {
		return model.ThemePackActionResult{}, err
	}
	if req.Apply && req.Target != model.ThemeSourceAntigravityPlugin {
		src := model.ThemeSourcePack
		id := res.PackID
		applyReq := model.ApplyThemeRequest{Source: &src, PackID: &id}
		if lbl := strings.TrimSpace(req.ActiveLabel); lbl != "" {
			applyReq.ThemeLabel = &lbl
		}
		if tid := strings.TrimSpace(req.ActiveThemeID); tid != "" {
			applyReq.ThemeID = &tid
		}
		if _, applyErr := s.ApplyTheme(applyReq); applyErr != nil {
			res.Warnings = append(res.Warnings, "保存成功但立即应用失败: "+applyErr.Error())
		}
	}
	s.notifyChanged()
	return res, nil
}

// InstallHostThemeFromPath 将 .agtheme 压缩包或 /theme 目录直接安装至 ~/.gemini/config/plugins/<packID>。
func (s *Service) InstallHostThemeFromPath(sourcePath string) (model.ThemePackActionResult, error) {
	trimmed := strings.TrimSpace(sourcePath)
	if trimmed == "" {
		return model.ThemePackActionResult{}, errors.New("请提供主题目录或 .agtheme 文件路径")
	}
	res, err := themes.InstallHostThemePlugin(trimmed, s.Paths.AntigravityPluginsDir())
	if err != nil {
		return model.ThemePackActionResult{}, err
	}
	s.notifyChanged()
	return res, nil
}

// UninstallHostThemePlugin 安全卸载 ~/.gemini/config/plugins/<packID> 中的纯主题插件。
func (s *Service) UninstallHostThemePlugin(packID string) error {
	if err := themes.UninstallPureThemePlugin(s.Paths.AntigravityPluginsDir(), packID); err != nil {
		return err
	}
	s.notifyChanged()
	return nil
}
