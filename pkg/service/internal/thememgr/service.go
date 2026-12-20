package thememgr

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/themes"
)

// Service 编排 Studio 本地主题库与 Antigravity 插件目录（只读发现 + 手动导出）。
type Service struct {
	Paths             *store.AppDataPaths
	Config            *store.ConfigStore
	UpdateConfig      func(func(*model.AppConfig) error) (model.AppConfig, error)
	EmitThemesChanged func()
}

// ListThemes 扫描并返回所有可用主题包轻量摘要（不含壁纸二进制内容）。
func (s *Service) ListThemes() model.ThemeCatalogSnapshot {
	themesDir := s.Paths.ThemesDir()
	pluginsDir := s.Paths.AntigravityPluginsDir()
	discoverPlugins := true
	if s.Config != nil {
		discoverPlugins = s.Config.Get().ThemeProfile.IsDiscoverAppPluginsEnabled()
	}

	packs, warnings := themes.ScanRoot(themesDir, model.ThemeSourcePack)
	if discoverPlugins {
		pluginPacks, pluginWarnings := themes.ScanRoot(pluginsDir, model.ThemeSourceAntigravityPlugin)
		packs = append(packs, pluginPacks...)
		warnings = append(warnings, pluginWarnings...)
	}
	if packs == nil {
		packs = []model.ThemePackSummary{}
	}
	return model.ThemeCatalogSnapshot{
		Packs:              packs,
		StudioThemesDir:    themesDir,
		AppPluginsDir:      pluginsDir,
		DiscoverAppPlugins: discoverPlugins,
		Warnings:           warnings,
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

// ExportPackArchive 将已安装的主题包或发现的插件主题导出打包为 .agtheme 文件。
func (s *Service) ExportPackArchive(source, packID, outputPath string) (model.ThemePackActionResult, error) {
	packDir, err := s.resolvePackDirectory(source, packID)
	if err != nil {
		return model.ThemePackActionResult{}, err
	}
	return themes.PackDirectory(packDir, strings.TrimSpace(outputPath))
}

// ExportToAntigravity 将 Studio 本地主题包复制导出到 ~/.gemini/config/plugins/<packID>。
func (s *Service) ExportToAntigravity(source, packID string) (model.ThemeExportToAppResult, error) {
	normSource := strings.ToLower(strings.TrimSpace(source))
	if normSource == "" {
		normSource = model.ThemeSourcePack
	}
	if normSource == model.ThemeSourceAntigravityPlugin {
		return model.ThemeExportToAppResult{}, errors.New("该主题已位于 Antigravity 插件目录中，无需重复导出")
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
		}
		if req.ThemeLabel != nil {
			next.ThemeLabel = *req.ThemeLabel
		}
		if req.ThemeID != nil {
			next.ThemeID = *req.ThemeID
		}
		next = model.NormalizeThemeProfileConfig(next)
		if next.Source != model.ThemeSourceBuiltin {
			packDir, err := s.resolvePackDirectory(next.Source, next.PackID)
			if err != nil {
				return err
			}
			payload := themes.LoadActivePayload(packDir, next.Source, next.PackID, next.ThemeLabel, next.ThemeID, cfg.ThemeMode, false, nil)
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
