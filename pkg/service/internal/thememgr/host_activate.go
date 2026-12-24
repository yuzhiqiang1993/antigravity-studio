package thememgr

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/themes"
)

var hostThemeMu sync.Mutex

type hostSelection struct {
	PackID string `json:"pack_id"`
	Preset string `json:"preset"`
}

type hostSelections struct {
	Light hostSelection `json:"light"`
	Dark  hostSelection `json:"dark"`
}

func loadHostSelections(paths *store.AppDataPaths) hostSelections {
	file := paths.HostThemeSelectionFile()
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<10 {
		return hostSelections{}
	}
	var saved hostSelections
	if data, err := os.ReadFile(file); err != nil || json.Unmarshal(data, &saved) != nil {
		return hostSelections{}
	}
	return saved
}

func readHostActiveState(paths *store.AppDataPaths) themes.HostActiveThemeState {
	if paths == nil {
		return themes.HostActiveThemeState{}
	}
	hostThemeMu.Lock()
	defer hostThemeMu.Unlock()
	state := themes.ReadHostActiveThemeState(paths.AntigravityConfigFile())
	saved := loadHostSelections(paths)
	// 宿主已切换预设或原包已卸载时，不能沿用 Studio 上次应用的 ID。
	activeID := func(slot hostSelection, preset string) string {
		if preset == "" || preset != slot.Preset || slot.PackID == "" || themes.SanitizePackID(slot.PackID) != slot.PackID {
			return ""
		}
		if info, err := os.Lstat(filepath.Join(paths.AntigravityPluginsDir(), slot.PackID)); err != nil || !info.IsDir() {
			return ""
		}
		return slot.PackID
	}
	state.LightPackID = activeID(saved.Light, state.ActiveLightPreset)
	state.DarkPackID = activeID(saved.Dark, state.ActiveDarkPreset)
	return state
}

func (s *Service) applyHostPack(dir, packID, mode string) (model.ThemeActivateHostResult, error) {
	storagePath := s.resolveAppStoragePathForWrite()
	hostThemeMu.Lock()
	defer hostThemeMu.Unlock()
	res, err := themes.ActivateHostThemePack(dir, packID, mode, s.Paths.AntigravityConfigFile(), storagePath)
	if err != nil {
		return res, err
	}
	saved := loadHostSelections(s.Paths)
	if res.AppliedLightLabel != "" {
		saved.Light = hostSelection{PackID: res.PackID, Preset: res.AppliedLightLabel}
	}
	if res.AppliedDarkLabel != "" {
		saved.Dark = hostSelection{PackID: res.PackID, Preset: res.AppliedDarkLabel}
	}
	data, _ := json.Marshal(saved)
	if err := store.WriteFileAtomically(s.Paths.HostThemeSelectionFile(), data, true); err != nil {
		log.Printf("[Theme] 保存宿主主题选择失败: %v", err)
	}
	return res, nil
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
	// 先按宿主当前语言、对比度与对话宽度同步磁盘上的主题文件，避免预设名失配并让壁纸透明度与宽窄布局即时对齐。
	_, _ = themes.SyncPackHostLabelsForLocale(packDir, s.hostLocaleTag(), nil, true)
	s.syncPackHostDisplayAdapt(packDir)

	res, err := s.applyHostPack(packDir, targetPackID, preferredMode)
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

func (s *Service) syncPackHostDisplayAdapt(packDir string) {
	if s.Paths == nil || strings.TrimSpace(packDir) == "" {
		return
	}
	state := themes.ReadHostActiveThemeState(s.Paths.AntigravityConfigFile())
	_, _ = themes.SyncPackHostDisplayAdapt(packDir, state.ContrastStrong, state.ConversationWide)
}
