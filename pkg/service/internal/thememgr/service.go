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
	return s.studioLocaleTag()
}

// EffectiveHostLocale 返回当前生效的主题语言（统一以 Studio 语言为准），
// 供壁纸同步、预设名与 Composer HUD 互动精灵台词共用，保证同屏语种一致。
func (s *Service) EffectiveHostLocale() string {
	return s.studioLocaleTag()
}

func (s *Service) studioLocaleTag() string {
	if s.Config != nil {
		if snap := s.Config.ReadOnlySnapshot(); snap != nil {
			if norm := themes.NormalizeLocaleTag(snap.Language); norm != "" {
				return norm
			}
			if model.IsEnglishLanguage(snap.Language) {
				return themes.LocaleEN
			}
		}
	}
	if norm := themes.NormalizeLocaleTag(store.DetectDefaultStudioLanguage()); norm != "" {
		return norm
	}
	return themes.LocaleEN
}

// SyncInstalledHostThemeLabels 让已安装的带 i18n 主题的预设名与壁纸统一跟随当前 Studio 语言，
// 若当前 Antigravity 宿主正激活某个已同步主题，顺带更新其 config.json 预设名避免改名后失配。
func (s *Service) SyncInstalledHostThemeLabels() {
	if s.Paths == nil {
		return
	}
	if s.syncInstalledHostThemes(s.Paths.AntigravityPluginsDir()) {
		s.notifyChanged()
	}
}

func (s *Service) syncInstalledHostThemes(pluginsDir string) bool {
	activeBefore := readHostActiveState(s.Paths)
	updated, err := themes.SyncInstalledHostLabels(pluginsDir, s.studioLocaleTag())
	contrastUpdated, _ := themes.SyncInstalledHostDisplayAdapt(pluginsDir, activeBefore.ContrastStrong, activeBefore.ConversationWide)
	if err != nil {
		return contrastUpdated > 0
	}
	resynced := s.resyncActiveHostThemePresets(pluginsDir, activeBefore, updated > 0)
	return updated > 0 || contrastUpdated > 0 || resynced
}

func (s *Service) resyncActiveHostThemePresets(pluginsDir string, active themes.HostActiveThemeState, force bool) bool {
	lightID := themes.SanitizePackID(active.LightPackID)
	darkID := themes.SanitizePackID(active.DarkPackID)
	if lightID == "" && darkID == "" {
		return false
	}
	needsSync := func(packID, mode, curPreset string) bool {
		if force || packID == "" {
			return force && packID != ""
		}
		pack, err := themes.LoadEditableDirectory(filepath.Join(pluginsDir, packID), model.ThemeSourceAntigravityPlugin, packID)
		if err != nil {
			return false
		}
		for _, v := range pack.Variants {
			if v.Mode == mode && v.Label != "" && v.Label != curPreset {
				return true
			}
		}
		return false
	}
	if lightID != "" && lightID == darkID {
		if needsSync(lightID, "light", active.ActiveLightPreset) || needsSync(darkID, "dark", active.ActiveDarkPreset) {
			_, _ = s.applyHostPack(filepath.Join(pluginsDir, lightID), lightID, "")
			return true
		}
		return false
	}
	changed := false
	// 浅色与暗色来自不同包或仅单槽命中时，不强改用户当前 themeMode，仅按原模式刷新对应包。
	if lightID != "" && active.ThemeMode != "dark" && needsSync(lightID, "light", active.ActiveLightPreset) {
		_, _ = s.applyHostPack(filepath.Join(pluginsDir, lightID), lightID, "")
		changed = true
	}
	if darkID != "" && active.ThemeMode != "light" && needsSync(darkID, "dark", active.ActiveDarkPreset) {
		_, _ = s.applyHostPack(filepath.Join(pluginsDir, darkID), darkID, "")
		changed = true
	}
	return changed
}

func (s *Service) discoverPlugins() bool {
	cfg := s.Config.ReadOnlySnapshot()
	return cfg == nil || cfg.ThemeProfile.IsDiscoverAppPluginsEnabled()
}

// ListThemes 扫描并返回所有可用主题包轻量摘要（不含壁纸二进制内容）。
func (s *Service) ListThemes() model.ThemeCatalogSnapshot {
	themesDir := s.Paths.ThemesDir()
	pluginsDir := s.Paths.AntigravityPluginsDir()
	discoverPlugins := s.discoverPlugins()
	studioLocale := s.studioLocaleTag()
	packs := []model.ThemePackSummary{}
	var warnings []string
	installedByID := make(map[string]model.ThemePackSummary)
	installedByUID := make(map[string]model.ThemePackSummary)
	if discoverPlugins {
		s.syncInstalledHostThemes(pluginsDir)
	}
	hostState := readHostActiveState(s.Paths)
	if discoverPlugins {
		pluginPacks, pluginWarnings := themes.ScanRoot(pluginsDir, model.ThemeSourceAntigravityPlugin)
		for i := range pluginPacks {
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
	localPacks, localWarnings := themes.ScanRoot(themesDir, model.ThemeSourcePack)
	for i := range localPacks {
		p := &localPacks[i]
		themes.LocalizePackSummary(p, studioLocale)
		inst, ok := installedByUID[themes.NormalizeThemeUID(p.UID)]
		if !ok {
			inst, ok = installedByID[strings.ToLower(p.PackID)]
		}
		if ok {
			p.InstalledInApp = true
			p.InstalledVersion = inst.Version
			p.HasUpdate = themes.CompareThemeVersions(p.Version, inst.Version) > 0
			p.ActiveInHost = inst.ActiveInHost
			p.ActiveHostMode = inst.ActiveHostMode
		}
	}
	packs = append(packs, localPacks...)
	warnings = append(warnings, localWarnings...)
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
	if profile.Source == model.ThemeSourceAntigravityPlugin && !profile.IsDiscoverAppPluginsEnabled() {
		return model.ActiveThemePayload{
			Found:          false,
			FallbackReason: "已关闭 Antigravity 插件主题自动发现",
		}
	}
	source, packDir, err := s.resolvePack(profile.Source, profile.PackID, profile.IsDiscoverAppPluginsEnabled())
	if err != nil {
		return model.ActiveThemePayload{Found: false, FallbackReason: err.Error()}
	}
	return themes.LoadActivePayload(
		packDir,
		source,
		filepath.Base(packDir),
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

// ExportPackArchive 将本地主题包或发现的插件主题导出打包为 .agtheme 文件。
func (s *Service) ExportPackArchive(source, packID, outputPath string) (model.ThemePackActionResult, error) {
	_, packDir, err := s.resolvePack(source, packID, s.discoverPlugins())
	if err != nil {
		return model.ThemePackActionResult{}, err
	}
	return themes.PackDirectory(packDir, strings.TrimSpace(outputPath))
}

// ExportToAntigravity 将 Studio 本地主题包复制导出到 ~/.gemini/config/plugins/<packID>。
func (s *Service) ExportToAntigravity(source, packID string) (model.ThemeExportToAppResult, error) {
	normSource := strings.ToLower(strings.TrimSpace(source))
	if normSource == model.ThemeSourceAntigravityPlugin {
		return model.ThemeExportToAppResult{}, errors.New("该主题已位于 Antigravity 插件目录中，无需重复导出")
	}
	if normSource == model.ThemeSourcePreset {
		return model.ThemeExportToAppResult{}, errors.New("该主题已移至社区，请从主题广场安装")
	}
	if normSource == "" {
		normSource = model.ThemeSourcePack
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
				next.Source = model.ThemeSourcePack
				if strings.EqualFold(strings.TrimSpace(next.PackID), themes.LegacyStudioPackID) {
					if _, err := s.resolvePackDirectory(next.Source, next.PackID); err != nil {
						next.Source = model.ThemeSourcePreset
					}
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
			source, dir, err := s.resolvePack(next.Source, next.PackID, next.IsDiscoverAppPluginsEnabled())
			if err != nil {
				// 旧配置未安装对应插件时，仍允许调整色板、模式和发现开关。
				if next.Source == model.ThemeSourcePreset && req.Source == nil && req.PackID == nil {
					cfg.ThemeProfile = next
					return nil
				}
				return err
			}
			payload := themes.LoadActivePayload(dir, source, filepath.Base(dir), next.ThemeLabel, next.ThemeID, cfg.ThemeMode, false, nil)
			if !payload.Found {
				return fmt.Errorf("主题包 %q 中未找到可用主题", next.PackID)
			}
			migrated := source != next.Source || payload.PackID != next.PackID
			next.Source, next.PackID = source, payload.PackID
			if migrated || next.ThemeLabel == "" {
				next.ThemeLabel = payload.Variant.Label
			}
			if migrated || next.ThemeID == "" {
				next.ThemeID = payload.Variant.ID
			}
		}
		cfg.ThemeProfile = next
		return nil
	})
}

// resolvePack 兼容旧版精选主题引用，以及社区升级后已移除的旧插件目录。仅解析本机文件。
func (s *Service) resolvePack(source, packID string, discover bool) (string, string, error) {
	source = strings.ToLower(strings.TrimSpace(source))
	packID = strings.TrimSpace(packID)
	if source != model.ThemeSourcePreset {
		dir, err := s.resolvePackDirectory(source, packID)
		if err == nil || source != model.ThemeSourceAntigravityPlugin || packID != themes.LegacyStudioPackID {
			return source, dir, err
		}
	}
	if !discover {
		return "", "", errors.New("已关闭 Antigravity 插件主题自动发现")
	}
	if strings.EqualFold(packID, themes.LegacyStudioPackID) {
		root := s.Paths.AntigravityPluginsDir()
		if id, ok := themes.FindStudioPluginID(root); ok {
			return model.ThemeSourceAntigravityPlugin, filepath.Join(root, id), nil
		}
	}
	return "", "", fmt.Errorf("未找到已安装的主题 %q，请从主题广场安装", packID)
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
	normSource, packDir, err := s.resolvePack(source, packID, s.discoverPlugins())
	if err != nil {
		return model.EditableThemePack{}, err
	}
	pack, err := themes.LoadEditableDirectory(packDir, normSource, filepath.Base(packDir))
	if err != nil {
		return model.EditableThemePack{}, err
	}
	if strings.EqualFold(strings.TrimSpace(source), model.ThemeSourcePreset) {
		pack.ReadOnly = true
	}
	themes.LocalizeEditablePack(&pack, s.studioLocaleTag(), nil)
	return pack, nil
}

// ListPresetWallpapers 兼容旧版主题工坊，始终返回空列表。
func (s *Service) ListPresetWallpapers() []model.PresetWallpaperOption {
	return []model.PresetWallpaperOption{}
}

// PreviewLocalWallpaper 对用户选中的本地图片/SVG 做完整安全校验并返回预览 DataURL。
func (s *Service) PreviewLocalWallpaper(filePath string) (model.PickedThemeWallpaper, error) {
	return themes.ReadLocalWallpaperPreview(filePath)
}

// SaveDraftPack 将工坊草稿原子保存至 Antigravity 插件目录或 Studio 本地主题库。
func (s *Service) SaveDraftPack(req model.SaveThemePackDraftRequest) (model.ThemePackActionResult, error) {
	sourceDir := ""
	if req.SourceType != "" && req.SourcePackID != "" && req.SourceType != model.ThemeSourceCommunity {
		_, dir, err := s.resolvePack(req.SourceType, req.SourcePackID, s.discoverPlugins())
		if err != nil {
			return model.ThemePackActionResult{}, err
		}
		sourceDir = dir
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
	if res.Directory != "" {
		_, _ = themes.SyncPackHostLabelsForLocale(res.Directory, s.hostLocaleTag(), nil, false)
		s.syncPackHostDisplayAdapt(res.Directory)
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
