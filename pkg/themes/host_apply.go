package themes

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	maxHostConfigBytes           = 4 * 1024 * 1024
	hostThemeModeLightRaw        = "THEME_MODE_LIGHT"
	hostThemeModeDarkRaw         = "THEME_MODE_DARK"
	hostThemeModeSystemRaw       = "THEME_MODE_INHERIT"
	hostContrastStrongRaw        = "CONTRAST_LEVEL_STRONG"
	hostConversationWidthWideRaw = "CONVERSATION_WIDTH_WIDE"
)

// HostActiveThemeState 包含宿主当前预设和 Studio 应用该预设时记录的安装包 ID。
type HostActiveThemeState struct {
	ThemeMode         string // "light" | "dark" | "system" | ""
	ContrastStrong    bool
	ConversationWide  bool
	ActiveLightPreset string
	ActiveDarkPreset  string
	LightPackID       string
	DarkPackID        string
}

type hostPluginThemeEntry struct {
	Preset                    string `json:"preset"`
	Background                string `json:"background,omitempty"`
	Primary                   string `json:"primary,omitempty"`
	ForegroundOverride        string `json:"foregroundOverride,omitempty"`
	PrimaryForegroundOverride string `json:"primaryForegroundOverride,omitempty"`
	CodeForegroundOverride    string `json:"codeForegroundOverride,omitempty"`
}

// ReadHostActiveThemeState 只读解析 Antigravity config.json 中当前激活的主题模式与浅色/暗色插件预设名。
func ReadHostActiveThemeState(configPath string) HostActiveThemeState {
	root, err := readJSONObjectMap(configPath)
	if err != nil || len(root) == 0 {
		return HostActiveThemeState{}
	}
	rawSettings, ok := root["userSettings"]
	if !ok || len(rawSettings) == 0 {
		return HostActiveThemeState{}
	}
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(rawSettings, &settings); err != nil {
		return HostActiveThemeState{}
	}

	var state HostActiveThemeState
	if rawMode, ok := settings["themeMode"]; ok {
		var mode string
		if json.Unmarshal(rawMode, &mode) == nil {
			state.ThemeMode = normalizeHostThemeMode(mode)
		}
	}
	if rawContrast, ok := settings["contrast"]; ok {
		var contrast string
		if json.Unmarshal(rawContrast, &contrast) == nil {
			state.ContrastStrong = isHostContrastStrong(contrast)
		}
	}
	if rawWidth, ok := settings["conversationWidth"]; ok {
		var width string
		if json.Unmarshal(rawWidth, &width) == nil {
			state.ConversationWide = isHostConversationWide(width)
		}
	}
	state.ActiveLightPreset = resolveActivePluginPreset(settings["pluginThemeLight"])
	state.ActiveDarkPreset = resolveActivePluginPreset(settings["pluginThemeDark"])
	return state
}

// ReadHostContrastStrong 读取 Antigravity 宿主当前是否开启「增强」对比度。
func ReadHostContrastStrong(configPath string) bool {
	return ReadHostActiveThemeState(configPath).ContrastStrong
}

func isHostContrastStrong(raw string) bool {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case hostContrastStrongRaw, "STRONG":
		return true
	default:
		return false
	}
}

func isHostConversationWide(raw string) bool {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case hostConversationWidthWideRaw, "WIDE":
		return true
	default:
		return false
	}
}

// IsPackActiveInHost 判断指定主题包当前是否在 Antigravity 宿主中处于生效状态。
func IsPackActiveInHost(pack model.ThemePackSummary, state HostActiveThemeState) bool {
	return PackActiveHostMode(pack, state) != ""
}

// packMatchedHostSlots 返回指定主题包在宿主浅色与暗色预设槽中的独立匹配结果（不受当前 ThemeMode 屏蔽）。
func packMatchedHostSlots(pack model.ThemePackSummary, state HostActiveThemeState) (matchLight, matchDark bool) {
	if !pack.InstalledInApp && pack.Source != model.ThemeSourceAntigravityPlugin {
		return false, false
	}
	if state.ActiveLightPreset == "" && state.ActiveDarkPreset == "" {
		return false, false
	}
	for _, v := range pack.Themes {
		switch v.Mode {
		case "light":
			matchLight = matchLight || matchesHostVariant(pack, v, state.LightPackID, state.ActiveLightPreset)
		case "dark":
			matchDark = matchDark || matchesHostVariant(pack, v, state.DarkPackID, state.ActiveDarkPreset)
		}
	}
	return matchLight, matchDark
}

// PackActiveHostMode 返回指定主题包当前在 Antigravity 宿主中生效的明暗模式：
// "light" | "dark" | "both"（跟随系统且双槽均匹配）| ""（未生效）。
func PackActiveHostMode(pack model.ThemePackSummary, state HostActiveThemeState) string {
	matchLight, matchDark := packMatchedHostSlots(pack, state)
	if !matchLight && !matchDark {
		return ""
	}
	switch state.ThemeMode {
	case "light":
		if matchLight {
			return "light"
		}
		return ""
	case "dark":
		if matchDark {
			return "dark"
		}
		return ""
	default:
		switch {
		case matchLight && matchDark:
			return "both"
		case matchLight:
			return "light"
		case matchDark:
			return "dark"
		default:
			return ""
		}
	}
}

// ActivateHostThemePack 将已安装到 Antigravity 插件目录的主题包直接写入 config.json 设为当前生效主题，
// 仅更新 userSettings 下的主题字段并无损保留其余全部配置；可选同步 app_storage.json 启动缓存。
// preferredMode 为可选目标模式（"" | "light" | "dark"）：显式指定时仅切换对应槽位并同步宿主明暗模式。
func ActivateHostThemePack(packDir, packID, preferredMode, configPath, appStoragePath string) (model.ThemeActivateHostResult, error) {
	if strings.TrimSpace(configPath) == "" {
		return model.ThemeActivateHostResult{}, errors.New("未解析到 Antigravity 配置文件路径")
	}
	targetMode, err := normalizePreferredApplyMode(preferredMode)
	if err != nil {
		return model.ThemeActivateHostResult{}, err
	}
	loaded, err := loadPackDirectory(packDir, model.ThemeSourceAntigravityPlugin, packID)
	if err != nil {
		return model.ThemeActivateHostResult{}, fmt.Errorf("读取已安装主题包失败: %w", err)
	}
	lightVar, darkVar := pickActivatableVariants(loaded.variants)
	if lightVar == nil && darkVar == nil {
		return model.ThemeActivateHostResult{}, errors.New("该主题包缺少可激活的自定义变体（或与 Antigravity 内置预设重名）")
	}
	applyLight, applyDark, err := selectVariantsForTargetMode(lightVar, darkVar, targetMode)
	if err != nil {
		return model.ThemeActivateHostResult{}, err
	}

	root, err := readOrInitJSONObjectMap(configPath)
	if err != nil {
		return model.ThemeActivateHostResult{}, fmt.Errorf("读取 Antigravity 配置失败: %w", err)
	}
	settings, err := decodeChildObjectMap(root, "userSettings")
	if err != nil {
		return model.ThemeActivateHostResult{}, fmt.Errorf("解析 userSettings 失败: %w", err)
	}

	result := model.ThemeActivateHostResult{
		PackID:      loaded.summary.PackID,
		DisplayName: loaded.summary.DisplayName,
		ConfigPath:  configPath,
	}
	if applyLight != nil {
		if err := assignPluginThemeField(settings, "pluginThemeLight", applyLight.variant); err != nil {
			return model.ThemeActivateHostResult{}, err
		}
		result.AppliedLightLabel = applyLight.variant.Label
	}
	if applyDark != nil {
		if err := assignPluginThemeField(settings, "pluginThemeDark", applyDark.variant); err != nil {
			return model.ThemeActivateHostResult{}, err
		}
		result.AppliedDarkLabel = applyDark.variant.Label
	}
	result.AppliedThemeMode, err = applyHostThemeMode(settings, applyLight != nil, applyDark != nil, targetMode)
	if err != nil {
		return model.ThemeActivateHostResult{}, err
	}

	rawSettings, err := json.Marshal(settings)
	if err != nil {
		return model.ThemeActivateHostResult{}, err
	}
	root["userSettings"] = rawSettings
	ensurePluginNotDisabled(root, loaded.summary.PackID)

	if err := writeJSONObjectMapAtomically(configPath, root); err != nil {
		return model.ThemeActivateHostResult{}, fmt.Errorf("写入 Antigravity 配置失败: %w", err)
	}
	syncAppStorageThemeCache(appStoragePath, result.AppliedLightLabel, result.AppliedDarkLabel)
	return result, nil
}

func normalizePreferredApplyMode(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return "", nil
	case "light":
		return "light", nil
	case "dark":
		return "dark", nil
	default:
		return "", fmt.Errorf("不支持的主题模式 %q（仅支持 light 或 dark）", raw)
	}
}

func selectVariantsForTargetMode(lightVar, darkVar *parsedVariant, targetMode string) (*parsedVariant, *parsedVariant, error) {
	switch targetMode {
	case "light":
		if lightVar == nil {
			return nil, nil, errors.New("该主题包不包含可应用的浅色变体")
		}
		return lightVar, nil, nil
	case "dark":
		if darkVar == nil {
			return nil, nil, errors.New("该主题包不包含可应用的暗色变体")
		}
		return nil, darkVar, nil
	default:
		return lightVar, darkVar, nil
	}
}

func pickActivatableVariants(variants []parsedVariant) (lightVar *parsedVariant, darkVar *parsedVariant) {
	for i := range variants {
		v := &variants[i]
		if strings.TrimSpace(v.variant.Label) == "" || IsReservedAntigravityLabel(v.variant.Label, v.variant.Mode) {
			continue
		}
		if v.variant.Mode == "light" && lightVar == nil {
			lightVar = v
		} else if v.variant.Mode == "dark" && darkVar == nil {
			darkVar = v
		}
	}
	return lightVar, darkVar
}

func assignPluginThemeField(settings map[string]json.RawMessage, pluginKey string, v model.ThemeVariant) error {
	entry := hostPluginThemeEntry{
		Preset:                    strings.TrimSpace(v.Label),
		Background:                strings.TrimSpace(v.Seeds.Background),
		Primary:                   strings.TrimSpace(v.Seeds.Primary),
		ForegroundOverride:        strings.TrimSpace(v.Seeds.Foreground),
		PrimaryForegroundOverride: strings.TrimSpace(v.Seeds.PrimaryForeground),
		CodeForegroundOverride:    strings.TrimSpace(v.Seeds.CodeForeground),
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	// 插件主题以 overlay 方式存放在 pluginThemeLight/Dark，保留 customThemeSeedsLight/Dark 以便禁用或卸载插件后恢复原常规主题。
	settings[pluginKey] = raw
	return nil
}

func applyHostThemeMode(settings map[string]json.RawMessage, hasLight, hasDark bool, targetMode string) (string, error) {
	var currentRaw string
	if existing, ok := settings["themeMode"]; ok {
		_ = json.Unmarshal(existing, &currentRaw)
	}
	nextRaw := currentRaw
	switch {
	case targetMode == "light":
		nextRaw = hostThemeModeLightRaw
	case targetMode == "dark":
		nextRaw = hostThemeModeDarkRaw
	case hasLight && !hasDark:
		nextRaw = hostThemeModeLightRaw
	case hasDark && !hasLight:
		nextRaw = hostThemeModeDarkRaw
	case strings.TrimSpace(currentRaw) == "":
		nextRaw = hostThemeModeSystemRaw
	}
	if nextRaw != currentRaw {
		encoded, err := json.Marshal(nextRaw)
		if err != nil {
			return "", err
		}
		settings["themeMode"] = encoded
	}
	return normalizeHostThemeMode(nextRaw), nil
}

func ensurePluginNotDisabled(root map[string]json.RawMessage, packID string) {
	rawPlugins, ok := root["plugins"]
	if !ok || len(rawPlugins) == 0 {
		return
	}
	var plugins map[string]json.RawMessage
	if err := json.Unmarshal(rawPlugins, &plugins); err != nil {
		return
	}
	rawEntry, exists := plugins[packID]
	if !exists || len(rawEntry) == 0 {
		return
	}
	var entry map[string]json.RawMessage
	if err := json.Unmarshal(rawEntry, &entry); err != nil {
		return
	}
	rawEnabled, hasEnabled := entry["enabled"]
	if !hasEnabled {
		return
	}
	var enabled bool
	if json.Unmarshal(rawEnabled, &enabled) == nil && !enabled {
		entry["enabled"] = json.RawMessage("true")
		if updated, err := json.Marshal(entry); err == nil {
			plugins[packID] = updated
			if all, err := json.Marshal(plugins); err == nil {
				root["plugins"] = all
			}
		}
	}
}

func syncAppStorageThemeCache(appStoragePath, lightLabel, darkLabel string) {
	if strings.TrimSpace(appStoragePath) == "" || (lightLabel == "" && darkLabel == "") {
		return
	}
	info, err := os.Lstat(appStoragePath)
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	root, err := readJSONObjectMap(appStoragePath)
	if err != nil || len(root) == 0 {
		return
	}
	if lightLabel != "" {
		if raw, err := json.Marshal(lightLabel); err == nil {
			root["theme-preset-light"] = raw
		}
	}
	if darkLabel != "" {
		if raw, err := json.Marshal(darkLabel); err == nil {
			root["theme-preset-dark"] = raw
		}
	}
	delete(root, "jetski.pluginThemePresetCache.v1")
	_ = writeJSONObjectMapAtomically(appStoragePath, root)
}

func resolveActivePluginPreset(rawPlugin json.RawMessage) string {
	return readPresetName(rawPlugin)
}

func readPresetName(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var entry struct {
		Preset string `json:"preset"`
	}
	if err := json.Unmarshal(raw, &entry); err != nil {
		return ""
	}
	return strings.TrimSpace(entry.Preset)
}

func normalizeHostThemeMode(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case hostThemeModeLightRaw, "LIGHT":
		return "light"
	case hostThemeModeDarkRaw, "DARK":
		return "dark"
	case hostThemeModeSystemRaw, "THEME_MODE_SYSTEM", "SYSTEM", "INHERIT":
		return "system"
	default:
		return ""
	}
}

func readJSONObjectMap(filePath string) (map[string]json.RawMessage, error) {
	if strings.TrimSpace(filePath) == "" {
		return nil, os.ErrNotExist
	}
	info, err := os.Lstat(filePath)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("目标配置文件不是常规文件")
	}
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, exceeded, err := limitio.Read(f, maxHostConfigBytes)
	if err != nil {
		return nil, err
	}
	if exceeded {
		return nil, errors.New("配置文件体积超出安全上限")
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return map[string]json.RawMessage{}, nil
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]json.RawMessage{}
	}
	return out, nil
}

func readOrInitJSONObjectMap(filePath string) (map[string]json.RawMessage, error) {
	out, err := readJSONObjectMap(filePath)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]json.RawMessage{}, nil
	}
	return out, err
}

func decodeChildObjectMap(root map[string]json.RawMessage, key string) (map[string]json.RawMessage, error) {
	raw, ok := root[key]
	if !ok || len(strings.TrimSpace(string(raw))) == 0 {
		return map[string]json.RawMessage{}, nil
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]json.RawMessage{}
	}
	return out, nil
}

func writeJSONObjectMapAtomically(filePath string, payload map[string]json.RawMessage) error {
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if info, err := os.Lstat(filePath); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return errors.New("拒绝覆盖符号链接配置文件")
	}
	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')

	tmp, err := os.CreateTemp(dir, ".ag-theme-cfg-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	success := false
	defer func() {
		if !success {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(encoded); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, filePath); err != nil {
		return err
	}
	success = true
	return nil
}

func matchesHostVariant(pack model.ThemePackSummary, v model.ThemeVariantSummary, packID, preset string) bool {
	if packID != "" {
		return pack.PackID == packID
	}
	// 用户直接在 App 里选预设时，宿主只提供名称。
	if preset == "" {
		return false
	}
	if strings.EqualFold(v.Label, preset) {
		return true
	}
	for _, entry := range pack.I18n {
		if strings.EqualFold(pickLabelFromEntry(entry, v.ID, v.Mode), preset) {
			return true
		}
	}
	return false
}
