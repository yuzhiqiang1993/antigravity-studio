package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestComposerOctopusOnlyForActiveStudioApp(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	const id = "antigravity-studio-4a215d63"
	dir := filepath.Join(paths.AntigravityPluginsDir(), id)
	if err := os.MkdirAll(filepath.Join(dir, "themes"), 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(host, want string, reduced bool) {
		t.Helper()
		raw, err := svc.composer().Handle(t.Context(), host, "fixture", `{"action":"get_metrics"}`)
		var reply struct {
			Mode   string `json:"octopus_mode"`
			Reduce bool   `json:"reduce_motion"`
		}
		if err != nil || json.Unmarshal([]byte(raw), &reply) != nil || reply.Mode != want || reply.Reduce != reduced {
			t.Fatalf("host %s: got %+v, want %q, reduced %t (err=%v)", host, reply, want, reduced, err)
		}
	}
	for _, mode := range []string{"light", "dark"} {
		write(filepath.Join(dir, "themes", mode+".json"), `{"id":"`+mode+`","mode":"`+mode+`","label":"Antigravity Studio","seeds":{"primary":"#134fac","background":"#ffffff","foreground":"#101125"}}`)
	}
	m := filepath.Join(dir, "plugin.json")
	cfg := paths.AntigravityConfigFile()
	write(cfg, `{"userSettings":{"themeMode":"THEME_MODE_INHERIT","pluginThemeLight":{"preset":"Antigravity Studio"},"pluginThemeDark":{"preset":"Other"}}}`)
	check(model.HostTypeApp, "", false)
	write(m, `{"studioUid":"other/antigravity-studio","version":"1.1.0"}`)
	check(model.HostTypeApp, "", false)
	for _, version := range []string{"", "invalid", "1.0.0"} {
		write(m, `{"studioUid":"yuzhiqiang1993/antigravity-studio","version":"`+version+`"}`)
		check(model.HostTypeApp, "", false)
	}
	write(m, `{"studioUid":"yuzhiqiang1993/antigravity-studio","version":"1.1.0","name":"`+id+`"}`)
	check(model.HostTypeApp, "light", false)
	check(model.HostTypeIDE, "", false)
	check(model.HostTypeExtension, "", false)
	write(cfg, `{"userSettings":{"themeMode":"THEME_MODE_DARK","pluginThemeLight":{"preset":"Antigravity Studio"},"pluginThemeDark":{"preset":"Other"}}}`)
	check(model.HostTypeApp, "", false)
	write(cfg, `{"userSettings":{"themeMode":"THEME_MODE_INHERIT","pluginThemeLight":{"preset":"Antigravity Studio"},"pluginThemeDark":{"preset":"Antigravity Studio"}}}`)
	check(model.HostTypeApp, "both", false)
	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{HideOctopus: true}); err != nil {
		t.Fatal(err)
	}
	check(model.HostTypeApp, "", false)
	if err := svc.configStore.Update(func(c *model.AppConfig) error {
		c.ComposerHUD.HideOctopus = false
		c.ReduceMotion = true
		c.ThemeProfile.DiscoverAppPlugins = new(false)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	check(model.HostTypeApp, "", false)
	if err := svc.configStore.Update(func(c *model.AppConfig) error {
		c.ThemeProfile.DiscoverAppPlugins = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	check(model.HostTypeApp, "both", true)
	if err := os.Remove(m); err != nil {
		t.Fatal(err)
	}
	check(model.HostTypeApp, "", false)
}

func TestComposerPetProtocolAndHashDedup(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	dir := filepath.Join(paths.AntigravityPluginsDir(), "pixel-shiba-11111111")
	if err := os.MkdirAll(filepath.Join(dir, "themes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeSprite := func(w, h int) {
		t.Helper()
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "assets", "shiba.png"), buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeSprite(128, 64)
	if err := os.WriteFile(filepath.Join(dir, "themes", "light.json"),
		[]byte(`{"id":"shiba-light","mode":"light","label":"Pixel Shiba","seeds":{"primary":"#d97706","background":"#fffbeb","foreground":"#451a03"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(`{
		"name": "pixel-shiba-11111111",
		"displayName": "Pixel Shiba",
		"version": "1.0.0",
		"composerPet": {
			"version": 1,
			"name": "Pixel Shiba",
			"sprite": "assets/shiba.png",
			"facing": "right",
			"effects": { "bubbles": false },
			"captions": { "zh-CN": { "idea": "汪！想到了，开干" } }
		}
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.AntigravityConfigFile(),
		[]byte(`{"userSettings":{"themeMode":"THEME_MODE_LIGHT","pluginThemeLight":{"preset":"Pixel Shiba"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	call := func(host, payload string) (string, *model.ActiveComposerPet) {
		t.Helper()
		raw, err := svc.composer().Handle(t.Context(), host, "fixture", payload)
		if err != nil {
			t.Fatalf("handle %s: %v", payload, err)
		}
		var reply struct {
			OctopusMode string                   `json:"octopus_mode"`
			ComposerPet *model.ActiveComposerPet `json:"composer_pet"`
		}
		if err := json.Unmarshal([]byte(raw), &reply); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return reply.OctopusMode, reply.ComposerPet
	}

	// 1. 首次请求下发完整社区宠物载荷（含精灵图、朝向、特效与台词）
	mode, pet := call(model.HostTypeApp, `{"action":"get_metrics"}`)
	if mode != "light" || pet == nil || pet.Unchanged || pet.Hash == "" || pet.Light == nil {
		t.Fatalf("unexpected initial pet reply: mode=%q pet=%+v", mode, pet)
	}
	if pet.Light.DualSheet || pet.Light.Facing != "right" || pet.Light.Bubbles || !strings.HasPrefix(pet.Light.SpriteDataURL, "data:image/png;base64,") {
		t.Fatalf("unexpected custom slot: %+v", pet.Light)
	}
	if pet.Light.Captions["zh-CN"]["idea"] != "汪！想到了，开干" {
		t.Fatalf("unexpected custom captions: %+v", pet.Light.Captions)
	}

	// 2. 携带相同 petHash 再次请求 -> 仅返回 unchanged=true，零 base64 重复传输
	mode2, pet2 := call(model.HostTypeApp, fmt.Sprintf(`{"action":"get_metrics","petHash":%q}`, pet.Hash))
	if mode2 != "light" || pet2 == nil || !pet2.Unchanged || pet2.Hash != pet.Hash || pet2.SharedSprite != "" || pet2.Light != nil || pet2.Dark != nil {
		t.Fatalf("expected lightweight unchanged reply, got mode=%q pet=%+v", mode2, pet2)
	}

	// 3. 更新精灵图文件（改变体积与尺寸）-> 缓存自动失效并重新下发新 Hash
	writeSprite(256, 128)
	_, pet3 := call(model.HostTypeApp, fmt.Sprintf(`{"action":"get_metrics","petHash":%q}`, pet.Hash))
	if pet3 == nil || pet3.Unchanged || pet3.Hash == pet.Hash || pet3.Light == nil {
		t.Fatalf("expected refreshed pet after sprite update, got %+v", pet3)
	}

	// 4. 非 App 宿主或隐藏开关生效时均不下发
	if mIDE, pIDE := call(model.HostTypeIDE, `{"action":"get_metrics"}`); mIDE != "" || pIDE != nil {
		t.Fatalf("IDE host must not receive composer pet: mode=%q pet=%+v", mIDE, pIDE)
	}
}

func TestGetActiveComposerPetPreviewStates(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)

	// 1. 未启用任何插件主题 -> no_theme
	if got := svc.GetActiveComposerPet(); got.Status != "no_theme" || got.Pet != nil {
		t.Fatalf("expected no_theme without active preset, got %+v", got)
	}

	// 2. 安装一个不含 composerPet 的主题并设为宿主激活 -> no_pet 且返回本地化主题名
	plainDir := filepath.Join(paths.AntigravityPluginsDir(), "plain-theme-11111111")
	if err := os.MkdirAll(filepath.Join(plainDir, "themes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plainDir, "themes", "light.json"),
		[]byte(`{"id":"plain-light","mode":"light","label":"Plain Light","seeds":{"primary":"#0284c7","background":"#ffffff","foreground":"#0f172a"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plainDir, "plugin.json"), []byte(`{
		"name": "plain-theme-11111111",
		"displayName": "Plain Theme",
		"version": "1.0.0",
		"i18n": { "zh-CN": { "displayName": "纯色极简" } }
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.AntigravityConfigFile(),
		[]byte(`{"userSettings":{"themeMode":"THEME_MODE_LIGHT","pluginThemeLight":{"preset":"Plain Light"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	gotNoPet := svc.GetActiveComposerPet()
	if gotNoPet.Status != "no_pet" || gotNoPet.ThemeName != "纯色极简" || gotNoPet.Pet != nil {
		t.Fatalf("expected no_pet with localized theme name, got %+v", gotNoPet)
	}

	// 3. 切换到带 composerPet 的主题 -> supported 且附带精灵图快照
	petDir := filepath.Join(paths.AntigravityPluginsDir(), "pet-theme-22222222")
	if err := os.MkdirAll(filepath.Join(petDir, "themes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(petDir, "assets"), 0o700); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 128, 64))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(petDir, "assets", "cat.png"), buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(petDir, "themes", "light.json"),
		[]byte(`{"id":"cat-light","mode":"light","label":"Cat Light","seeds":{"primary":"#0284c7","background":"#ffffff","foreground":"#0f172a"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(petDir, "themes", "dark.json"),
		[]byte(`{"id":"cat-dark","mode":"dark","label":"Cat Dark","seeds":{"primary":"#38bdf8","background":"#0f172a","foreground":"#f8fafc"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(petDir, "plugin.json"), []byte(`{
		"name": "pet-theme-22222222",
		"displayName": "Cat Theme",
		"version": "1.0.0",
		"i18n": { "zh-CN": { "displayName": "幽林三花" } },
		"composerPet": { "version": 1, "name": "Calico", "sprite": "assets/cat.png" }
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.AntigravityConfigFile(),
		[]byte(`{"userSettings":{"themeMode":"THEME_MODE_LIGHT","pluginThemeLight":{"preset":"Cat Light"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	gotSupported := svc.GetActiveComposerPet()
	if gotSupported.Status != "supported" || gotSupported.ThemeName != "幽林三花" || gotSupported.PetName != "Calico" || gotSupported.Pet == nil || gotSupported.Pet.Light == nil {
		t.Fatalf("expected supported pet preview, got %+v", gotSupported)
	}

	// 3b. 固定暗色模式下双槽均启用双模式精灵主题 -> 预览同时保留亮/暗双槽供状态计数，未启用精灵的暗色槽绝不误报浅色槽
	if err := os.WriteFile(paths.AntigravityConfigFile(),
		[]byte(`{"userSettings":{"themeMode":"THEME_MODE_DARK","pluginThemeLight":{"preset":"Cat Light"},"pluginThemeDark":{"preset":"Cat Dark"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	gotFixedDark := svc.GetActiveComposerPet()
	if gotFixedDark.Status != "supported" || gotFixedDark.HostThemeMode != "dark" || gotFixedDark.Pet == nil || gotFixedDark.Pet.Light == nil || gotFixedDark.Pet.Dark == nil {
		t.Fatalf("fixed dark dual-slot theme should expose both slots in preview, got %+v", gotFixedDark)
	}
	if err := os.WriteFile(paths.AntigravityConfigFile(),
		[]byte(`{"userSettings":{"themeMode":"THEME_MODE_DARK","pluginThemeLight":{"preset":"Cat Light"},"pluginThemeDark":{"preset":"Other"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if gotDarkOther := svc.GetActiveComposerPet(); gotDarkOther.Status != "no_theme" || gotDarkOther.Pet != nil {
		t.Fatalf("fixed dark non-pet preset must not leak light slot in preview, got %+v", gotDarkOther)
	}

	// 4. 关闭插件目录发现 -> discovery_disabled
	disabled := false
	if _, err := svc.updateConfig(func(cfg *model.AppConfig) error {
		cfg.ThemeProfile.DiscoverAppPlugins = &disabled
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if gotDisabled := svc.GetActiveComposerPet(); gotDisabled.Status != "discovery_disabled" || gotDisabled.Pet != nil {
		t.Fatalf("expected discovery_disabled, got %+v", gotDisabled)
	}
}
