package thememgr

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/themes"
)

func (s *Service) readHostActiveState() themes.HostActiveThemeState {
	if s.Paths == nil {
		return themes.HostActiveThemeState{}
	}
	return themes.ReadHostActiveThemeState(s.Paths.AntigravityConfigFile())
}

func (s *Service) resolveAppStoragePathForWrite() string {
	if s.HostAppStoragePath == nil {
		return ""
	}
	return strings.TrimSpace(s.HostAppStoragePath())
}

// ActivateHostTheme 将指定主题设为 Antigravity 宿主当前生效主题：
// 本地主题包先导出到插件目录，再原子写入 ~/.gemini/config/config.json。
// preferredMode 为可选目标模式（"" | "light" | "dark"）。
func (s *Service) ActivateHostTheme(source, packID, preferredMode string) (model.ThemeActivateHostResult, error) {
	if s.Paths == nil {
		return model.ThemeActivateHostResult{}, errors.New("路径服务未就绪")
	}
	normSource := strings.ToLower(strings.TrimSpace(source))
	targetPackID := themes.SanitizePackID(packID)
	if normSource == model.ThemeSourcePreset || (normSource == model.ThemeSourceAntigravityPlugin && targetPackID == themes.LegacyStudioPackID) {
		_, dir, err := s.resolvePack(normSource, packID, s.discoverPlugins())
		if err != nil {
			return model.ThemeActivateHostResult{}, err
		}
		targetPackID = filepath.Base(dir)
	} else if normSource != model.ThemeSourceAntigravityPlugin {
		exported, err := s.ExportToAntigravity(normSource, packID)
		if err != nil {
			return model.ThemeActivateHostResult{}, err
		}
		targetPackID = themes.SanitizePackID(exported.PackID)
	}
	if targetPackID == "" {
		return model.ThemeActivateHostResult{}, errors.New("无效的主题插件 ID")
	}

	pluginsDir := filepath.Clean(s.Paths.AntigravityPluginsDir())
	packDir := filepath.Join(pluginsDir, targetPackID)
	if filepath.Dir(packDir) != pluginsDir {
		return model.ThemeActivateHostResult{}, errors.New("非法主题插件路径")
	}
	if fi, err := os.Stat(packDir); err != nil || !fi.IsDir() {
		return model.ThemeActivateHostResult{}, fmt.Errorf("未找到已安装的宿主主题插件 %q", targetPackID)
	}

	res, err := themes.ActivateHostThemePack(
		packDir,
		targetPackID,
		preferredMode,
		s.Paths.AntigravityConfigFile(),
		s.resolveAppStoragePathForWrite(),
	)
	if err != nil {
		return model.ThemeActivateHostResult{}, err
	}
	if loaded, loadErr := themes.LoadEditableDirectory(packDir, model.ThemeSourceAntigravityPlugin, targetPackID); loadErr == nil {
		if len(loaded.Manifest.I18n) > 0 {
			if name, _ := themes.ResolveLocalizedPackTexts(loaded.Manifest.I18n, res.DisplayName, "", s.studioLocaleTag()); name != "" {
				res.DisplayName = name
			}
		}
	}
	s.notifyChanged()
	return res, nil
}
