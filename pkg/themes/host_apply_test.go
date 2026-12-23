package themes_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/themes"
)

func writeTestPluginPack(t *testing.T, root, packID, displayName string, variants []string) string {
	t.Helper()
	dir := filepath.Join(root, packID)
	if err := os.MkdirAll(filepath.Join(dir, "themes"), 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"` + packID + `","displayName":"` + displayName + `"}`
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	for i, raw := range variants {
		name := filepath.Join(dir, "themes", "variant-"+string(rune('a'+i))+".json")
		if err := os.WriteFile(name, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestActivateHostThemePackPreservesUnrelatedConfigAndSwitchesSingleMode(t *testing.T) {
	tmp := t.TempDir()
	packDir := writeTestPluginPack(t, tmp, "sakura-washi", "樱雪和纸", []string{
		`{"id":"sakura-light","label":"樱雪和纸","mode":"light","seeds":{"background":"#faf5f2","foreground":"#2d2228","primary":"#be4d6b","primaryForeground":"#ffffff","codeForeground":"#8a3450"}}`,
	})
	cfgPath := filepath.Join(tmp, "config.json")
	storagePath := filepath.Join(tmp, "app_storage.json")

	initialCfg := `{
  "sidecars": {"foo": true},
  "plugins": {"sakura-washi": {"enabled": false}, "other": {"enabled": true}},
  "userSettings": {
    "themeMode": "THEME_MODE_DARK",
    "contrast": "CONTRAST_LEVEL_STRONG",
    "customThemeSeedsLight": {"preset": "Default Light", "background": "#ffffff"},
    "pluginThemeDark": {"preset": "Monokai Citadel", "background": "#121212"}
  }
}`
	if err := os.WriteFile(cfgPath, []byte(initialCfg), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(storagePath, []byte(`{"theme-preset-light":"Old","jetski.pluginThemePresetCache.v1":"stale","unrelated":"keep"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := themes.ActivateHostThemePack(packDir, "sakura-washi", "", cfgPath, storagePath)
	if err != nil {
		t.Fatalf("ActivateHostThemePack failed: %v", err)
	}
	if res.AppliedLightLabel != "樱雪和纸" || res.AppliedDarkLabel != "" || res.AppliedThemeMode != "light" {
		t.Fatalf("unexpected activate result: %+v", res)
	}

	state := themes.ReadHostActiveThemeState(cfgPath)
	if state.ThemeMode != "light" || state.ActiveLightPreset != "樱雪和纸" || state.ActiveDarkPreset != "Monokai Citadel" {
		t.Fatalf("unexpected host active state: %+v", state)
	}

	rawAfter, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Sidecars map[string]bool `json:"sidecars"`
		Plugins  map[string]struct {
			Enabled bool `json:"enabled"`
		} `json:"plugins"`
		UserSettings struct {
			Contrast              string            `json:"contrast"`
			ThemeMode             string            `json:"themeMode"`
			CustomThemeSeedsLight map[string]string `json:"customThemeSeedsLight"`
			PluginThemeLight      struct {
				Preset         string `json:"preset"`
				Background     string `json:"background"`
				Primary        string `json:"primary"`
				CodeForeground string `json:"codeForegroundOverride"`
			} `json:"pluginThemeLight"`
		} `json:"userSettings"`
	}
	if err := json.Unmarshal(rawAfter, &parsed); err != nil {
		t.Fatalf("invalid written json: %v", err)
	}
	if !parsed.Sidecars["foo"] || parsed.UserSettings.Contrast != "CONTRAST_LEVEL_STRONG" {
		t.Fatalf("unrelated config fields were lost: %+v", parsed)
	}
	if !parsed.Plugins["sakura-washi"].Enabled || !parsed.Plugins["other"].Enabled {
		t.Fatalf("plugin enabled flags not preserved/re-enabled: %+v", parsed.Plugins)
	}
	if parsed.UserSettings.CustomThemeSeedsLight["preset"] != "Default Light" || parsed.UserSettings.CustomThemeSeedsLight["background"] != "#ffffff" {
		t.Fatalf("expected customThemeSeedsLight preserved as overlay fallback, got %+v", parsed.UserSettings.CustomThemeSeedsLight)
	}
	if parsed.UserSettings.PluginThemeLight.Preset != "樱雪和纸" || parsed.UserSettings.PluginThemeLight.CodeForeground != "#8a3450" {
		t.Fatalf("pluginThemeLight mismatch: %+v", parsed.UserSettings.PluginThemeLight)
	}

	storageRaw, err := os.ReadFile(storagePath)
	if err != nil {
		t.Fatal(err)
	}
	var storage map[string]string
	if err := json.Unmarshal(storageRaw, &storage); err != nil {
		t.Fatal(err)
	}
	if storage["theme-preset-light"] != "樱雪和纸" || storage["unrelated"] != "keep" {
		t.Fatalf("app_storage.json not synced cleanly: %+v", storage)
	}
	if _, exists := storage["jetski.pluginThemePresetCache.v1"]; exists {
		t.Fatalf("expected stale preset cache key deleted")
	}

	// 验证 IsPackActiveInHost 仅匹配当前浅色生效包
	lightPack := model.ThemePackSummary{
		Source: model.ThemeSourceAntigravityPlugin,
		Themes: []model.ThemeVariantSummary{{Label: "樱雪和纸", Mode: "light"}},
	}
	darkPack := model.ThemePackSummary{
		Source: model.ThemeSourceAntigravityPlugin,
		Themes: []model.ThemeVariantSummary{{Label: "Monokai Citadel", Mode: "dark"}},
	}
	if !themes.IsPackActiveInHost(lightPack, state) || themes.IsPackActiveInHost(darkPack, state) {
		t.Fatalf("IsPackActiveInHost mismatch for light-mode host")
	}
}

func TestActivateHostThemePackDualModePreservesThemeModeAndRejectsCorruptJSON(t *testing.T) {
	tmp := t.TempDir()
	packDir := writeTestPluginPack(t, tmp, "nordic-snow", "初雪极境", []string{
		`{"id":"nordic-light","label":"初雪极境","mode":"light","seeds":{"background":"#f6f8fb","foreground":"#243242","primary":"#276382"}}`,
		`{"id":"nordic-dark","label":"初雪极境","mode":"dark","seeds":{"background":"#0d1522","foreground":"#e6edf7","primary":"#5ab0e2"}}`,
	})
	cfgPath := filepath.Join(tmp, "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"userSettings":{"themeMode":"THEME_MODE_DARK"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := themes.ActivateHostThemePack(packDir, "nordic-snow", "", cfgPath, "")
	if err != nil {
		t.Fatalf("dual mode activate failed: %v", err)
	}
	if res.AppliedLightLabel != "初雪极境" || res.AppliedDarkLabel != "初雪极境" || res.AppliedThemeMode != "dark" {
		t.Fatalf("dual mode should keep existing dark themeMode, got %+v", res)
	}

	// 双模式显式指定浅色：切到 THEME_MODE_LIGHT 且不覆盖对侧暗色槽已有预设
	cfgExplicit := filepath.Join(tmp, "explicit.json")
	initialExplicit := `{"userSettings":{"themeMode":"THEME_MODE_DARK","pluginThemeLight":{"preset":"Old Light"},"pluginThemeDark":{"preset":"Monokai Citadel"}}}`
	if err := os.WriteFile(cfgExplicit, []byte(initialExplicit), 0o600); err != nil {
		t.Fatal(err)
	}
	lightRes, err := themes.ActivateHostThemePack(packDir, "nordic-snow", "light", cfgExplicit, "")
	if err != nil {
		t.Fatalf("explicit light activate failed: %v", err)
	}
	if lightRes.AppliedLightLabel != "初雪极境" || lightRes.AppliedDarkLabel != "" || lightRes.AppliedThemeMode != "light" {
		t.Fatalf("unexpected explicit light result: %+v", lightRes)
	}
	stAfterLight := themes.ReadHostActiveThemeState(cfgExplicit)
	if stAfterLight.ThemeMode != "light" || stAfterLight.ActiveLightPreset != "初雪极境" || stAfterLight.ActiveDarkPreset != "Monokai Citadel" {
		t.Fatalf("explicit light should preserve existing dark slot, got %+v", stAfterLight)
	}
	dualSummary := model.ThemePackSummary{
		Source: model.ThemeSourceAntigravityPlugin,
		Themes: []model.ThemeVariantSummary{
			{Label: "初雪极境", Mode: "light"},
			{Label: "初雪极境", Mode: "dark"},
		},
	}
	if got := themes.PackActiveHostMode(dualSummary, stAfterLight); got != "light" {
		t.Fatalf("expected active host mode light, got %q", got)
	}

	// 再显式切到暗色：切到 THEME_MODE_DARK 且保留刚才设好的浅色槽
	darkRes, err := themes.ActivateHostThemePack(packDir, "nordic-snow", "dark", cfgExplicit, "")
	if err != nil {
		t.Fatalf("explicit dark activate failed: %v", err)
	}
	if darkRes.AppliedDarkLabel != "初雪极境" || darkRes.AppliedLightLabel != "" || darkRes.AppliedThemeMode != "dark" {
		t.Fatalf("unexpected explicit dark result: %+v", darkRes)
	}
	stAfterDark := themes.ReadHostActiveThemeState(cfgExplicit)
	if got := themes.PackActiveHostMode(dualSummary, stAfterDark); got != "dark" {
		t.Fatalf("expected active host mode dark, got %q", got)
	}
	if _, err := themes.ActivateHostThemePack(packDir, "nordic-snow", "neon", cfgExplicit, ""); err == nil {
		t.Fatalf("expected invalid preferredMode to fail")
	}

	corruptPath := filepath.Join(tmp, "corrupt.json")
	if err := os.WriteFile(corruptPath, []byte(`{invalid`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := themes.ActivateHostThemePack(packDir, "nordic-snow", "", corruptPath, ""); err == nil {
		t.Fatalf("expected corrupt config.json to be rejected without overwriting")
	}
}
