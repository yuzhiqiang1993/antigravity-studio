package thememgr

import (
	"os"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/themes"
)

type watchedFileState struct {
	path string
	info os.FileInfo
}

// OctopusTheme 缓存当前 Antigravity App 激活主题对应的声明式输入框伙伴（composerPet）快照，
// 仅在宿主配置、插件目录或已命中主题清单/精灵图发生变化时重新解析。
type OctopusTheme struct {
	mu      sync.Mutex
	root    os.FileInfo
	config  os.FileInfo
	watched []watchedFileState
	pet     *model.ActiveComposerPet
}

// Mode 返回当前激活宠物的明暗槽位（"light" | "dark" | "both" | ""），兼容既有调用方。
func (o *OctopusTheme) Mode(paths *store.AppDataPaths) string {
	pet := o.Resolve(paths, "")
	if pet == nil {
		return ""
	}
	return pet.Mode
}

// PreviewWithConfig 从配置仓库读取发现开关与语言后返回当前宿主主题的宠物预览快照。
func (o *OctopusTheme) PreviewWithConfig(paths *store.AppDataPaths, configStore *store.ConfigStore) model.HostComposerPetPreview {
	discover := true
	locale := store.DetectDefaultStudioLanguage()
	if configStore != nil {
		if snap := configStore.ReadOnlySnapshot(); snap != nil {
			discover = snap.ThemeProfile.IsDiscoverAppPluginsEnabled()
			locale = themes.NormalizeLocaleTag(snap.Language)
			if locale == "" {
				locale = themes.LocaleEN
			}
		}
	}
	return o.Preview(paths, discover, locale)
}

// Preview 返回当前 Antigravity App 激活主题的宠物支持状态与完整预览快照，供设置界面展示。
func (o *OctopusTheme) Preview(paths *store.AppDataPaths, discoverPlugins bool, studioLocale string) model.HostComposerPetPreview {
	if !discoverPlugins {
		return model.HostComposerPetPreview{Status: "discovery_disabled"}
	}
	if paths == nil {
		return model.HostComposerPetPreview{Status: "no_theme"}
	}
	state := readHostActiveState(paths)
	hostMode := state.ThemeMode
	if hostMode == "" {
		hostMode = "system"
	}
	if state.ActiveLightPreset == "" && state.ActiveDarkPreset == "" {
		return model.HostComposerPetPreview{
			Status:        "no_theme",
			HostThemeMode: hostMode,
		}
	}
	pet := o.Resolve(paths, "")
	matchedTheme, themeName, petName := themes.InspectActiveHostThemeForPet(paths.AntigravityPluginsDir(), state, studioLocale)
	if pet != nil {
		// 宿主固定单侧明暗模式时，确认当前生效主题支持精灵后再补齐另一侧已配置槽位，
		// 供控制面 hud status 准确统计亮/暗形态数，且不干扰 HUD 实时下发的激活槽位语义。
		if (hostMode == "light" || hostMode == "dark") && (pet.Light == nil || pet.Dark == nil) {
			bothState := state
			bothState.ThemeMode = "system"
			if full, _ := themes.ResolveActiveHostComposerPet(paths.AntigravityPluginsDir(), bothState); full != nil {
				pet = full
			}
		}
		return model.HostComposerPetPreview{
			Status:        "supported",
			HostThemeMode: hostMode,
			ThemeName:     themeName,
			PetName:       petName,
			Pet:           pet,
		}
	}
	if matchedTheme {
		return model.HostComposerPetPreview{
			Status:        "no_pet",
			HostThemeMode: hostMode,
			ThemeName:     themeName,
		}
	}
	return model.HostComposerPetPreview{
		Status:        "no_theme",
		HostThemeMode: hostMode,
	}
}

// Resolve 解析当前宿主激活主题的输入框伙伴配置；若客户端传入的 knownHash 与缓存一致，
// 仅返回轻量确认载荷（Unchanged=true），避免重复传输精灵图 base64。
func (o *OctopusTheme) Resolve(paths *store.AppDataPaths, knownHash string) *model.ActiveComposerPet {
	if paths == nil {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()

	rootPath, configPath := paths.AntigravityPluginsDir(), paths.AntigravityConfigFile()
	rootInfo, err := os.Stat(rootPath)
	if err != nil || !rootInfo.IsDir() {
		o.clearCache()
		return nil
	}
	configInfo, err := os.Lstat(configPath)
	if err != nil || !configInfo.Mode().IsRegular() {
		o.clearCache()
		return nil
	}
	if !sameFileState(o.root, rootInfo) || !sameFileState(o.config, configInfo) || !o.watchedUnchanged() {
		configChanged := !sameFileState(o.config, configInfo)
		state := readHostActiveState(paths)
		if configChanged {
			_, _ = themes.SyncInstalledHostDisplayAdapt(rootPath, state.ContrastStrong, state.ConversationWide)
		}
		pet, files := themes.ResolveActiveHostComposerPet(rootPath, state)
		o.pet = pet
		o.root = rootInfo
		o.config = configInfo
		o.watched = snapshotWatchedFiles(append(files, paths.HostThemeSelectionFile()))
	}
	if o.pet == nil {
		return nil
	}
	if knownHash != "" && knownHash == o.pet.Hash {
		return &model.ActiveComposerPet{
			Hash:      o.pet.Hash,
			Mode:      o.pet.Mode,
			Unchanged: true,
		}
	}
	return o.pet
}

func (o *OctopusTheme) clearCache() {
	o.root = nil
	o.config = nil
	o.watched = nil
	o.pet = nil
}

func (o *OctopusTheme) watchedUnchanged() bool {
	for _, item := range o.watched {
		info, err := os.Lstat(item.path)
		if item.info == nil {
			if err == nil {
				return false
			}
			continue
		}
		if err != nil || !sameFileState(item.info, info) {
			return false
		}
	}
	return true
}

func snapshotWatchedFiles(paths []string) []watchedFileState {
	if len(paths) == 0 {
		return nil
	}
	out := make([]watchedFileState, 0, len(paths))
	for _, p := range paths {
		info, err := os.Lstat(p)
		if err != nil {
			info = nil
		}
		out = append(out, watchedFileState{path: p, info: info})
	}
	return out
}

func sameFileState(old, current os.FileInfo) bool {
	return old != nil && current != nil &&
		os.SameFile(old, current) &&
		old.Size() == current.Size() &&
		old.ModTime().Equal(current.ModTime())
}
