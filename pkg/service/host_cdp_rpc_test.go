package service

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auxiliary"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/account"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/assistance"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hud"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/sqliteutil"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func newTestStudioServiceForCDP(t *testing.T) (*StudioService, *store.AppDataPaths) {
	t.Helper()

	tmp := t.TempDir()
	fakeHome := filepath.Join(tmp, "home")
	fakeAppData := filepath.Join(fakeHome, ".gemini", "antigravity")
	if err := os.MkdirAll(fakeAppData, 0o755); err != nil {
		t.Fatalf("create fake app data dir: %v", err)
	}
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, fakeHome)
	}
	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", fakeAppData)

	paths := store.NewAppDataPaths(filepath.Join(tmp, "studio-root"))
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	actStore, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatalf("NewActivityStore: %v", err)
	}
	t.Cleanup(func() {
		_ = actStore.Close()
	})
	accountPool := pool.NewAccountPool(accStore, pool.WithConfigStore(cfgStore))

	svc := NewStudioServiceWithDependencies(
		cfgStore,
		accStore,
		actStore,
		accountPool,
		nil,
		StudioServiceDependencies{
			Paths:          paths,
			EventBus:       NewEventBus(),
			PricingCatalog: store.NewPricingCatalogFromJSON([]byte(`{}`)),
		},
	)
	isolateTestHostProcesses(svc.hostManager)
	t.Cleanup(func() { CloseStudioService(svc) })
	return svc, paths
}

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

func TestComposerConfigLifecycleAndNormalization(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)

	initial, err := svc.GetComposerConfig()
	if err != nil {
		t.Fatalf("GetComposerConfig initial: %v", err)
	}
	if initial.AutoInject || initial.OptimizeStyle != model.PromptOptimizeStyleConcise || initial.OptimizeModel != "" {
		t.Fatalf("unexpected initial composer config: %+v", initial)
	}

	if err := svc.accountStore.SaveQuotaSnapshot("cfg-fixture", model.AccountQuotaSnapshot{Models: []model.ModelQuotaInfo{{ID: "gemini-3-flash"}, {ID: "deepseek-chat"}}}); err != nil {
		t.Fatal(err)
	}
	revBefore := svc.GetConfig().ConfigRevision
	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{OptimizeModel: "absent"}); err == nil || svc.GetConfig().ConfigRevision != revBefore {
		t.Fatal("unlisted model must not be saved")
	}
	err = svc.SaveComposerConfig(model.ComposerHUDConfig{
		AutoInject:    true,
		OptimizeStyle: "structured",
		OptimizeModel: "  gemini-3-flash  ",
		HidePoolQuota: true,
		PoolSidebar: &model.ComposerHUDSidebarConfig{
			Enabled:          true,
			Expanded:         true,
			ShowPoolQuota:    true,
			PoolFamily:       "both",
			PoolWindow:       "5h",
			ShowPoolMembers:  true,
			ShowHostAccount:  true,
			ShowAccountQuota: true,
		},
	})
	if err != nil {
		t.Fatalf("SaveComposerConfig: %v", err)
	}

	saved, err := svc.GetComposerConfig()
	if err != nil {
		t.Fatalf("GetComposerConfig saved: %v", err)
	}
	if !saved.AutoInject || saved.OptimizeStyle != model.PromptOptimizeStyleConcise || saved.OptimizeModel != "gemini-3-flash" {
		t.Fatalf("unexpected saved composer config: %+v", saved)
	}

	appCfg := svc.GetConfig()
	if appCfg.ConfigRevision <= revBefore {
		t.Fatalf("expected ConfigRevision to increment: before=%d after=%d", revBefore, appCfg.ConfigRevision)
	}
	if !reflect.DeepEqual(appCfg.ComposerHUD, saved) {
		t.Fatalf("GetConfig().ComposerHUD=%+v want %+v", appCfg.ComposerHUD, saved)
	}
	reopened, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.GetComposerConfig(); !got.HidePoolQuota ||
		got.PoolSidebar == nil || !got.PoolSidebar.Enabled || !got.PoolSidebar.Expanded || got.PoolSidebar.PoolFamily != "both" || got.PoolSidebar.PoolWindow != "5h" || !got.PoolSidebar.ShowHostAccount || !got.PoolSidebar.ShowAccountQuota {
		t.Fatalf("unexpected persisted HUD pool layout: sidebar=%+v", got.PoolSidebar)
	}

	// 无效风格应回退为 concise，同时保留并规范化宠物倍率与阶段阈值
	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{
		AutoInject:         false,
		PetSizeScale:       180,
		PetSpeedScale:      240,
		PetStageThresholds: []int{60, 30, 30, 120},
		OptimizeStyle:      "unknown-style",
		OptimizeModel:      "deepseek-chat",
	}); err != nil {
		t.Fatalf("SaveComposerConfig invalid style normalization: %v", err)
	}
	normalized, err := svc.GetComposerConfig()
	if err != nil {
		t.Fatalf("GetComposerConfig normalized: %v", err)
	}
	if normalized.OptimizeStyle != model.PromptOptimizeStyleConcise || normalized.OptimizeModel != "deepseek-chat" ||
		normalized.PetSizeScale != 150 || normalized.PetSpeedScale != 200 || !slices.Equal(normalized.PetStageThresholds, []int{30, 60}) {
		t.Fatalf("unexpected normalized composer config: %+v", normalized)
	}
}

func TestComposerBridgeSaveDisplayPrefs(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	if err := svc.accountStore.SaveQuotaSnapshot("pref-fixture", model.AccountQuotaSnapshot{Models: []model.ModelQuotaInfo{{ID: "gemini-3-flash"}}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{
		AutoInject:           true,
		OptimizeModel:        "gemini-3-flash",
		OptimizeCustomPrompt: "keep-custom",
	}); err != nil {
		t.Fatal(err)
	}
	revBefore := svc.GetConfig().ConfigRevision

	// 客户端通过 save_display_prefs 仅更新展示布局，严禁覆盖 AutoInject / OptimizeModel 等敏感字段。
	reqPayload := `{"action":"save_display_prefs","hide_pool_quota":false,"pool_sidebar":{"enabled":true,"expanded":true,"show_pool_quota":true,"pool_family":"gemini","pool_window":"5h","show_pool_members":false,"show_host_account":true,"show_dispatch_account":false,"show_account_quota":true,"compact_top_bar":false},"pool_quota_slots":[{"position":"metrics","family":"both"},{"position":"fold","family":"claude","window":"weekly","show_members":true}]}`
	raw, err := svc.composer().Handle(t.Context(), model.HostTypeApp, "fixture", reqPayload)
	if err != nil {
		t.Fatalf("save_display_prefs: %v", err)
	}
	var resp struct {
		OK            bool                            `json:"ok"`
		HidePoolQuota bool                            `json:"hide_pool_quota"`
		PoolSidebar   *model.ComposerHUDSidebarConfig `json:"pool_sidebar"`
	}
	if err := json.Unmarshal([]byte(raw), &resp); err != nil || !resp.OK {
		t.Fatalf("unexpected bridge response: raw=%s err=%v", raw, err)
	}
	if svc.GetConfig().ConfigRevision <= revBefore {
		t.Fatalf("expected ConfigRevision increment after save_display_prefs")
	}
	reopened, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	got := reopened.GetComposerConfig()
	if !got.AutoInject || got.OptimizeModel != "gemini-3-flash" || got.OptimizeCustomPrompt != "keep-custom" {
		t.Fatalf("non-display fields were modified: %+v", got)
	}
	if got.HidePoolQuota ||
		got.PoolSidebar == nil || !got.PoolSidebar.Enabled || !got.PoolSidebar.Expanded || got.PoolSidebar.PoolFamily != "gemini" || !got.PoolSidebar.ShowHostAccount || !got.PoolSidebar.ShowAccountQuota {
		t.Fatalf("unexpected persisted display prefs: %+v", got)
	}

	// 隐藏总开关后，get_metrics 仍透传 hidden=true 及历史侧栏配置以便在 Studio 重新开启时恢复。
	if _, err := svc.composer().Handle(t.Context(), model.HostTypeApp, "fixture", `{"action":"save_display_prefs","hide_pool_quota":true}`); err != nil {
		t.Fatalf("hide via save_display_prefs: %v", err)
	}
	metricsRaw, err := svc.composer().Handle(t.Context(), model.HostTypeApp, "fixture", `{"action":"get_metrics"}`)
	if err != nil {
		t.Fatalf("get_metrics when hidden: %v", err)
	}
	var metricsResp struct {
		PoolQuota *model.ComposerHUDPoolQuota `json:"pool_quota"`
	}
	if err := json.Unmarshal([]byte(metricsRaw), &metricsResp); err != nil || metricsResp.PoolQuota == nil {
		t.Fatalf("expected pool_quota metadata when hidden: raw=%s err=%v", metricsRaw, err)
	}
	if !metricsResp.PoolQuota.Hidden || len(metricsResp.PoolQuota.Families) != 0 ||
		metricsResp.PoolQuota.Sidebar == nil || !metricsResp.PoolQuota.Sidebar.Expanded {
		t.Fatalf("unexpected hidden pool_quota payload: %+v", metricsResp.PoolQuota)
	}
}

func TestComposerAutoInjectionConfigCommit(t *testing.T) {
	for _, global := range []bool{false, true} {
		t.Run(fmt.Sprintf("global=%v", global), func(t *testing.T) {
			svc, paths := newTestStudioServiceForCDP(t)
			save := func(enabled bool) error {
				if global {
					cfg := svc.GetConfig()
					cfg.ComposerHUD.AutoInject = enabled
					return svc.SaveConfig(cfg)
				}
				return svc.SaveComposerConfig(model.ComposerHUDConfig{AutoInject: enabled})
			}
			if err := save(true); err != nil {
				t.Fatal(err)
			}
			if svc.cdpManager.SetAutoInjectionEnabled(true) {
				t.Fatal("successful commit did not enable manager policy")
			}
			select {
			case <-svc.hud.AutoWakeCh():
			default:
				t.Fatal("successful preference change did not wake worker")
			}
			if err := save(true); err != nil {
				t.Fatal(err)
			}
			if len(svc.hud.AutoWakeCh()) != 0 {
				t.Fatal("unchanged preference should not wake worker")
			}
			before := svc.GetConfig()
			if err := os.Remove(paths.ConfigFile()); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(paths.ConfigFile(), 0700); err != nil {
				t.Fatal(err)
			}
			if err := save(false); err == nil {
				t.Fatal("expected persistence failure")
			}
			if svc.GetConfig().ConfigRevision != before.ConfigRevision || svc.cdpManager.SetAutoInjectionEnabled(true) || len(svc.hud.AutoWakeCh()) != 0 {
				t.Fatal("failed commit changed auto policy or woke worker")
			}
			if err := os.Remove(paths.ConfigFile()); err != nil {
				t.Fatal(err)
			}
			if err := save(false); err != nil {
				t.Fatal(err)
			}
			if svc.cdpManager.SetAutoInjectionEnabled(false) || len(svc.hud.AutoWakeCh()) != 1 {
				t.Fatal("successful disable did not reach manager and worker")
			}
		})
	}
}

func TestComposerAutoInjectionWorker(t *testing.T) {
	for _, startup := range []bool{false, true} {
		t.Run(fmt.Sprintf("startup=%v", startup), func(t *testing.T) {
			svc, _ := newTestStudioServiceForCDP(t)
			dir := t.TempDir()
			exe := filepath.Join(dir, "fake.exe")
			if err := os.WriteFile(exe, []byte("not executable code"), 0700); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.updateConfig(func(cfg *model.AppConfig) error {
				cfg.CustomHostPaths = map[string]string{
					"ide": exe, "app": filepath.Join(dir, "missing-app"),
					"extension": filepath.Join(dir, "missing-vscode"), "vscode": filepath.Join(dir, "missing-vscode"),
				}
				cfg.ComposerHUD.AutoInject = startup
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			// 模拟启动时直接加载已保存的偏好，而非配置变更唤醒。
			select {
			case <-svc.hud.AutoWakeCh():
			default:
			}
			ctx, _ := svc.lifecycle.BeginStart()
			svc.composer().StartAutoInject(ctx)
			if !startup {
				if err := svc.SaveComposerConfig(model.ComposerHUDConfig{AutoInject: true}); err != nil {
					t.Fatal(err)
				}
			}
			waitConfigured := func(timeout time.Duration) {
				t.Helper()
				deadline := time.Now().Add(timeout)
				for time.Now().Before(deadline) {
					status, err := host.InspectHostArgvDebug(model.HostTypeIDE)
					if err == nil && status.Configured {
						return
					}
					time.Sleep(10 * time.Millisecond)
				}
				t.Fatal("background worker did not configure stopped IDE")
			}
			if startup {
				waitConfigured(3 * time.Second)
			} else {
				waitConfigured(time.Second) // 小于启动延迟，验证即时生效。
				argv, err := host.ResolveHostArgvPath(model.HostTypeIDE)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(argv); err != nil {
					t.Fatal(err)
				}
				waitConfigured(hud.AutoInjectInterval + 2*time.Second) // 不是一次性任务。
			}
			CloseStudioService(svc) // 必须取消循环并等待退出，不依赖 UI。
		})
	}
}

func TestComposerAutoInjectionStatusAfterTimeout(t *testing.T) {
	svc, _ := newTestStudioServiceForCDP(t)
	dir := t.TempDir()
	if _, err := svc.updateConfig(func(cfg *model.AppConfig) error {
		cfg.CustomHostPaths = map[string]string{
			"ide": filepath.Join(dir, "missing-ide"), "app": filepath.Join(dir, "missing-app"),
			"extension": filepath.Join(dir, "missing-vscode"), "vscode": filepath.Join(dir, "missing-vscode"),
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	type probeBudget struct {
		err       error
		remaining time.Duration
	}
	statusProbe := make(chan probeBudget, 1)
	calls := 0
	svc.hostManager.SetProcessScanner(func(ctx context.Context) ([]host.ProcessSnapshot, error) {
		calls++
		if calls == 1 {
			<-ctx.Done() // 消耗完整的注入预算，模拟探测超时。
			return nil, ctx.Err()
		}
		deadline, _ := ctx.Deadline()
		select {
		case statusProbe <- probeBudget{ctx.Err(), time.Until(deadline)}:
		default:
		}
		return nil, ctx.Err()
	})
	ctx, _ := svc.lifecycle.BeginStart()
	svc.composer().StartAutoInject(ctx)
	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{AutoInject: true}); err != nil {
		t.Fatal(err)
	}
	select {
	case budget := <-statusProbe:
		if budget.err != nil || budget.remaining <= 0 || budget.remaining > 4*time.Second {
			t.Fatalf("status probe did not receive an independent live budget: %+v", budget)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("timed-out reconcile prevented status publication probe")
	}
	CloseStudioService(svc)
}

func TestComposerAutoInjectionSingleScanAndDedupStatus(t *testing.T) {
	svc, _ := newTestStudioServiceForCDP(t)
	dir := t.TempDir()
	if _, err := svc.updateConfig(func(cfg *model.AppConfig) error {
		cfg.CustomHostPaths = map[string]string{
			"ide": filepath.Join(dir, "missing-ide"), "app": filepath.Join(dir, "missing-app"),
			"extension": filepath.Join(dir, "missing-vscode"), "vscode": filepath.Join(dir, "missing-vscode"),
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	scans := 0
	svc.hostManager.SetProcessScanner(func(context.Context) ([]host.ProcessSnapshot, error) {
		scans++
		return nil, nil
	})
	svc.cdpManager.SetAutoInjectionEnabled(true)

	started, statuses, err := svc.cdpManager.ReconcileAutoInjectionWithStatus(context.Background())
	if err != nil || started || len(statuses) != 3 {
		t.Fatalf("ReconcileAutoInjectionWithStatus = (%v, len=%d, %v), want (false, 3, nil)", started, len(statuses), err)
	}
	if scans != 1 {
		t.Fatalf("expected single process scan per reconcile round, got %d", scans)
	}
	if !svc.composer().PublishStatuses(statuses, false) {
		t.Fatal("first status snapshot should be published")
	}
	if svc.composer().PublishStatuses(statuses, false) {
		t.Fatal("unchanged steady-state status snapshot should be deduplicated")
	}
	statuses[0].LastError = "updated"
	if !svc.composer().PublishStatuses(statuses, false) {
		t.Fatal("changed status snapshot should be published")
	}
	CloseStudioService(svc)
}

func TestHostCDPRPCValidationAndProbe(t *testing.T) {
	svc, _ := newTestStudioServiceForCDP(t)

	statuses, err := svc.GetHostCDPStatus()
	if err != nil {
		t.Fatalf("GetHostCDPStatus: %v", err)
	}
	if len(statuses) != 3 {
		t.Fatalf("expected 3 CDP host statuses, got %d (%+v)", len(statuses), statuses)
	}

	if err := svc.EnableHostCDPDebug("app"); err == nil {
		t.Fatal("expected EnableHostCDPDebug(\"app\") to fail")
	}
	if err := svc.EnableHostCDPDebug("unknown_editor"); err == nil {
		t.Fatal("expected EnableHostCDPDebug(\"unknown_editor\") to fail")
	}
	if err := svc.InjectHostComposer("unknown_editor"); err == nil {
		t.Fatal("expected InjectHostComposer(\"unknown_editor\") to fail")
	}
	if err := svc.StopHostComposer("unknown_editor"); err == nil {
		t.Fatal("expected StopHostComposer(\"unknown_editor\") to fail")
	}
	if err := svc.StopHostComposer("vscode"); err != nil {
		t.Fatalf("StopHostComposer(\"vscode\") unexpected error: %v", err)
	}
}

func TestBridgeGetMetricsAndRealTimePush(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)

	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{
		OptimizeStyle: "coding",
	}); err != nil {
		t.Fatalf("SaveComposerConfig: %v", err)
	}

	const convID = "conv-cdp-metrics-001"
	transcriptPath := filepath.Join(paths.SharedRuntimeDir(), "brain", convID, ".system_generated", "logs", "transcript.jsonl")
	if err := os.MkdirAll(filepath.Dir(transcriptPath), 0o755); err != nil {
		t.Fatalf("mkdir transcript dir: %v", err)
	}
	transcriptLines := strings.Join([]string{
		`{"step_index":0,"type":"USER_INPUT","content":"请排查这段 Go 并发竞态问题，并给出最小修复方案。","metadata":{"model":"gemini-3-flash"}}`,
		`{"step_index":1,"type":"PLANNER_RESPONSE","thinking":"先检查锁保护与 WaitGroup 时序是否存在竞争条件。","content":"我已经定位到问题根因。","tool_calls":[{"name":"read_file","arguments":{"path":"pkg/service/host_cdp_rpc.go"}}]}`,
		`{"step_index":2,"type":"TOOL_RESULT","content":"package service // 模拟工具输出文本内容"}`,
	}, "\n") + "\n"
	if err := os.WriteFile(transcriptPath, []byte(transcriptLines), 0o600); err != nil {
		t.Fatalf("write transcript fixture: %v", err)
	}

	db := svc.activityStore.DB()
	if db == nil {
		t.Fatal("expected non-nil activityStore DB")
	}

	insertRow := func(
		id string,
		ts int64,
		statusCode int,
		durMs int64,
		firstTokenMs *int64,
		tps *float64,
		inTok, outTok, cacheRead int,
		sessionID string,
		compState string,
		isSubagent bool,
		extraJSON string,
	) {
		t.Helper()
		subVal := 0
		if isSubagent {
			subVal = 1
		}
		var errSrc, errMsg *string
		if statusCode >= 400 {
			errSrc = new("upstream")
			errMsg = new("rate limited")
		}
		var speedVer *int
		if tps != nil && *tps > 0 {
			speedVer = new(5)
		}
		if _, err := db.Exec(`
			INSERT INTO activity_logs (
				id, timestamp, method, path, status_code, duration_ms,
				first_token_ms, tokens_per_second, speed_metrics_version,
				input_tokens, output_tokens, cache_read_tokens,
				model_id, is_official_passthrough, session_id,
				error_source, error_message, compression_state,
				extra_metadata_json, is_subagent
			) VALUES (?, ?, 'POST', '/v1/generateContent', ?, ?, ?, ?, ?, ?, ?, ?, 'gemini-3-flash', 1, ?, ?, ?, ?, ?, ?)
		`, id, ts, statusCode, durMs, firstTokenMs, tps, speedVer, inTok, outTok, cacheRead, sessionID, errSrc, errMsg, compState, extraJSON, subVal); err != nil {
			t.Fatalf("insert activity_log %s: %v", id, err)
		}
	}

	ttft1 := int64(510)
	tps1 := 48.0
	insertRow("log-turn-1", 1000, 200, 1200, &ttft1, &tps1, 800, 180, 200, convID, "", false, `{"cost_usd":0.0040}`)

	ttftSub := int64(15)
	tpsSub := 120.0
	insertRow("log-sub-1", 2000, 200, 300, &ttftSub, &tpsSub, 300, 90, 0, "sub-conv-9", "", true, `{"parent_session_id":"`+convID+`","cost_usd":0.0010}`)

	ttft2 := int64(320)
	tps2 := 82.5
	insertRow("log-turn-2", 3000, 200, 1450, &ttft2, &tps2, 1000, 250, 400, convID, "", false, `{"cost_usd":0.0060,"context_breakdown":{"system_prompt_tokens":350,"tools_tokens":450,"mcp_tokens":100,"skills_tokens":100,"messages_tokens":400,"context_limit":256000,"physical_context_limit":1048576,"compression_threshold":50000,"limit_kind":"official_compression"}}`)

	// 更新时间更晚的辅助任务与失败请求：辅助任务不覆盖，429 保留最近有效上下文/TPS 并附带限流状态提示
	ttftAux := int64(18)
	tpsAux := 150.0
	insertRow("log-aux-title", 4000, 200, 210, &ttftAux, &tpsAux, 150, 20, 0, convID, "title_generation", false, `{"cost_usd":0.0005}`)
	insertRow("log-err-429", 5000, 429, 90, nil, nil, 0, 0, 0, convID, "", false, `{}`)

	resJSON, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "target-1", `{"reqId":"r1","action":"get_metrics","conversationId":"`+convID+`"}`)
	if err != nil {
		t.Fatalf("handleCDPBridgeRequest get_metrics: %v", err)
	}

	var metrics model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(resJSON), &metrics); err != nil {
		t.Fatalf("unmarshal ComposerHUDMetrics: %v", err)
	}
	if metrics.ConversationID != convID {
		t.Fatalf("ConversationID=%q want %q", metrics.ConversationID, convID)
	}
	if metrics.OptimizeStyle != model.PromptOptimizeStyleConcise {
		t.Fatalf("OptimizeStyle=%q want concise", metrics.OptimizeStyle)
	}
	if metrics.SourceKind != "gateway" || metrics.SourceLabel != "网关实时" {
		t.Fatalf("expected gateway source, got kind=%q label=%q", metrics.SourceKind, metrics.SourceLabel)
	}
	if metrics.Context == nil || metrics.Context.BreakdownKind != "gateway_5" ||
		metrics.Context.SystemPromptTokens != 350 || metrics.Context.ToolsTokens != 450 ||
		metrics.Context.McpTokens != 100 || metrics.Context.SkillsTokens != 100 || metrics.Context.MessagesTokens != 400 ||
		metrics.Context.CompressionThreshold != 50000 || metrics.Context.PhysicalContextLimit != 1048576 ||
		metrics.Context.LimitKind != "official_compression" {
		t.Fatalf("expected L1 gateway_5 context breakdown with Plan A bounds, got %+v", metrics.Context)
	}
	if metrics.Performance == nil {
		t.Fatal("expected non-nil performance metrics")
	}
	if metrics.Performance.Scope != "conversation" || metrics.Performance.LogID != "log-turn-2" {
		t.Fatalf("unexpected performance selection: %+v", metrics.Performance)
	}
	if metrics.Performance.Status != "rate_limited" || !strings.Contains(metrics.Performance.ErrorHint, "rate limited") {
		t.Fatalf("expected rate_limited status preserved alongside valid turn telemetry, got %+v", metrics.Performance)
	}
	if metrics.Performance.FirstTokenMs == nil || *metrics.Performance.FirstTokenMs != 415 || !metrics.Performance.FirstTokenFallbackUsed {
		t.Fatalf("FirstTokenMs=%v fallback=%v want session avg 415 (fallback=true)", metrics.Performance.FirstTokenMs, metrics.Performance.FirstTokenFallbackUsed)
	}
	if metrics.Performance.DurationMs == nil || *metrics.Performance.DurationMs != 1325 || !metrics.Performance.DurationFallbackUsed {
		t.Fatalf("DurationMs=%v fallback=%v want session avg 1325 (fallback=true)", metrics.Performance.DurationMs, metrics.Performance.DurationFallbackUsed)
	}
	if metrics.Performance.TokensPerSecond == nil || math.Abs(*metrics.Performance.TokensPerSecond-82.5) > 0.001 {
		t.Fatalf("TokensPerSecond=%v want 82.5", metrics.Performance.TokensPerSecond)
	}
	if math.Abs(metrics.Performance.EstimatedCostUsd-0.0060) > 1e-6 {
		t.Fatalf("EstimatedCostUsd=%v want 0.0060", metrics.Performance.EstimatedCostUsd)
	}
	if math.Abs(metrics.Performance.SessionCostUsd-0.0115) > 1e-6 {
		t.Fatalf("SessionCostUsd=%v want 0.0115 (all completed requests of conversation, excluding 429 error)", metrics.Performance.SessionCostUsd)
	}
	if metrics.Performance.SessionTotalTokens != 3390 ||
		metrics.Performance.SessionInputTokens != 2250 ||
		metrics.Performance.SessionCacheReadTokens != 600 ||
		metrics.Performance.SessionOutputTokens != 540 {
		t.Fatalf("unexpected session token breakdown: %+v", metrics.Performance)
	}

	// L3 纯 transcript 会话验证（无 activity_logs 与 .db 时精准标明“本地估算”）
	const convTranscriptOnly = "conv-cdp-transcript-001"
	l3Path := filepath.Join(paths.SharedRuntimeDir(), "brain", convTranscriptOnly, ".system_generated", "logs", "transcript.jsonl")
	if err := os.MkdirAll(filepath.Dir(l3Path), 0o755); err != nil {
		t.Fatalf("mkdir l3 dir: %v", err)
	}
	if err := os.WriteFile(l3Path, []byte(transcriptLines), 0o600); err != nil {
		t.Fatalf("write l3 transcript: %v", err)
	}
	l3JSON, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "target-l3", `{"action":"get_metrics","conversationId":"`+convTranscriptOnly+`"}`)
	if err != nil {
		t.Fatalf("handleCDPBridgeRequest L3: %v", err)
	}
	var l3Metrics model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(l3JSON), &l3Metrics); err != nil {
		t.Fatalf("unmarshal L3 metrics: %v", err)
	}
	if l3Metrics.SourceKind != "transcript" || l3Metrics.SourceLabel != "本地估算" ||
		l3Metrics.Context == nil || l3Metrics.Context.BreakdownKind != "conversation_6" ||
		l3Metrics.Context.UserTokens == 0 || l3Metrics.Context.AssistantTokens == 0 ||
		l3Metrics.Context.ThinkingTokens == 0 || l3Metrics.Context.ToolsTokens == 0 {
		t.Fatalf("expected L3 transcript breakdown, got %+v", l3Metrics)
	}

	// 严格会话隔离：未知会话 ID 与空白占位符 "conversation" 严禁串读全局最近请求（no scope=latest）
	for _, emptyID := range []string{"conv-not-exist", "conversation", ""} {
		emptyJSON, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "target-1", `{"action":"get_metrics","conversationId":"`+emptyID+`"}`)
		if err != nil {
			t.Fatalf("handleCDPBridgeRequest(%q): %v", emptyID, err)
		}
		var emptyMetrics model.ComposerHUDMetrics
		if err := json.Unmarshal([]byte(emptyJSON), &emptyMetrics); err != nil {
			t.Fatalf("unmarshal empty metrics(%q): %v", emptyID, err)
		}
		if emptyMetrics.SourceKind != "empty" || emptyMetrics.Context != nil || emptyMetrics.Performance != nil {
			t.Fatalf("expected strict isolated empty metrics for %q, got %+v", emptyID, emptyMetrics)
		}
	}

	// 安全校验：包含路径穿越或分隔符的恶意 conversationId 必须立即拒绝
	if _, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "target-1", `{"action":"get_metrics","conversationId":"../etc/passwd"}`); err == nil {
		t.Fatal("expected traversal conversationId to be rejected")
	}

	// 启动后台推送 worker，验证 NotifyActivityLogged 与空白刷新信标在并发与关闭期间无竞态
	StartStudioService(svc)
	auxComp := "title_generation"
	sid := convID
	NotifyActivityLogged(svc, &model.ActivityLog{ID: "ignored-aux", StatusCode: 200, SessionID: &sid, CompressionState: &auxComp})
	NotifyActivityLogged(svc, &model.ActivityLog{ID: "ignored-sub", StatusCode: 200, SessionID: &sid, IsSubagent: true})
	NotifyActivityLogged(svc, &model.ActivityLog{ID: "err-notify", StatusCode: 429, SessionID: &sid})
	NotifyActivityLogged(svc, &model.ActivityLog{ID: "log-turn-2", StatusCode: 200, SessionID: &sid})
	svc.hud.EnqueuePush(svc.cdpManager, "")
}

func TestOptimizePromptViaService(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	svc.hostEnv().Observe([]model.HostDetailedStatus{fixtureInstalledApp()})
	const selected = "gemini-3.8-flash-low"
	const alternative = "gemini-3.5-flash-lite"
	const prompt = "帮我查一下竞态问题并修掉"

	// 无文本与不支持 Bridge action 校验
	if _, err := svc.OptimizePrompt(model.PromptOptimizeRequest{Text: "   "}); err == nil {
		t.Fatal("expected OptimizePrompt on empty text to fail")
	}
	if _, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"invalid_op"}`); err == nil {
		t.Fatal("expected unknown bridge action to fail")
	}

	// 写入测试账号以验证 StudioService 凭据装配与官方通道调用
	err := svc.accountStore.SaveAccount(model.AccountInfo{
		ID:       "acc-opt-1",
		Status:   model.AccountStatusActive,
		IsActive: true,
		Profile: model.AccountProfile{
			Email: "opt@example.com",
		},
		Tokens: model.OAuthTokens{
			AccessToken:     "test-access-token",
			ExpiryTimestamp: time.Now().Add(time.Hour).UnixMilli(),
		},
	})
	if err != nil {
		t.Fatalf("SaveAccount: %v", err)
	}

	if err := svc.accountStore.SaveQuotaSnapshot("acc-opt-1", model.AccountQuotaSnapshot{
		AccountID: "acc-opt-1",
		Models: []model.ModelQuotaInfo{
			{ID: alternative, DisplayName: "Gemini 3.5 Flash Lite", RemainingFraction: 1},
			{ID: "gemini-2.5-flash-lite", DisplayName: "Gemini 3.5 Flash Lite", RemainingFraction: 1},
			{ID: selected, DisplayName: "Gemini 3.8 Flash (Low)", RemainingFraction: 1},
			{ID: "gemini-3.8-flash-high", DisplayName: "Gemini 3.8 Flash (High)", RemainingFraction: 1},
			{ID: "gemini-3.8-flash-tiered", RemainingFraction: 1},
			{ID: "gemini-4-carbon", Disabled: true, RemainingFraction: 1},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{OptimizeStyle: "coding", OptimizeModel: selected}); err != nil {
		t.Fatalf("SaveComposerConfig: %v", err)
	}

	var mu sync.Mutex
	var sentModels []string
	var projectLookups atomic.Int32
	takeSentModels := func() []string {
		mu.Lock()
		defer mu.Unlock()
		sent := sentModels
		sentModels = nil
		return sent
	}
	mockUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "loadCodeAssist") {
			projectLookups.Add(1)
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-optimize"}`)
			return
		}

		if auth := r.Header.Get("Authorization"); auth != "Bearer test-access-token" {
			t.Errorf("unexpected Authorization header: %q", auth)
		}
		body, err := io.ReadAll(r.Body)
		var payload struct {
			Model string `json:"model"`
		}
		if err != nil || json.Unmarshal(body, &payload) != nil || !strings.Contains(string(body), prompt) {
			t.Error("expected generation payload containing the original prompt")
		}
		mu.Lock()
		sentModels = append(sentModels, payload.Model)
		mu.Unlock()
		_, _ = w.Write([]byte(`{"response":{"candidates":[{"content":{"parts":[{"text":"优化后的编码任务提示词：请检查并发安全并提供修复补丁。"}]}}]}}`))
	}))
	defer mockUpstream.Close()

	const optimizeConvID = "11111111-1111-4111-8111-111111111111"
	optimizeCtx := assistance.WithHost(context.Background(), model.HostTypeIDE)
	res, err := svc.assist().OptimizeAt(optimizeCtx, model.PromptOptimizeRequest{
		Text: prompt, ConversationID: optimizeConvID,
	}, mockUpstream.URL)
	if err != nil {
		t.Fatalf("optimizePromptWithEndpoint: %v", err)
	}
	if sent := takeSentModels(); !slices.Equal(sent, []string{selected}) {
		t.Fatalf("models sent=%q, want only %q", sent, selected)
	}
	if res == nil {
		t.Fatal("missing optimization result")
	}
	requireAuxiliaryProjectOnDisk(t, paths, "opt@example.com", "proj-optimize")
	if res.Style != model.PromptOptimizeStyleConcise {
		t.Fatalf("Style=%q want concise", res.Style)
	}
	if res.ModelID != selected {
		t.Fatalf("ModelID=%q want %s", res.ModelID, selected)
	}
	if res.OptimizedText == "" || !strings.Contains(res.OptimizedText, "优化后的编码任务提示词") {
		t.Fatalf("unexpected OptimizedText: %+v", res)
	}

	// 官方直连也持久化，归属固定到发起宿主及会话；缺失 usage 不填零。
	var optimizePage model.ActivityLogPage
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		optimizePage, err = svc.activityStore.QueryLogsMulti(1, 20, "提示词优化", "", 0, &model.ActivityLogFilter{
			Sessions: []string{optimizeConvID}, Clients: []string{"ide"}, OnlyAiChat: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		if optimizePage.Total > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if optimizePage.Total != 1 || len(optimizePage.Items) != 1 {
		t.Fatalf("official optimize log count=%d", optimizePage.Total)
	}
	optRow := optimizePage.Items[0]
	if optRow.StatusCode != 200 || optRow.HasPayload || optRow.InputTokens != nil || optRow.TotalTokens != nil || optRow.FirstTokenMs != nil || optRow.TokensPerSecond != nil {
		t.Fatalf("unexpected optimize log: %+v", optRow)
	}
	if optRow.RoutedAccountEmail == nil || *optRow.RoutedAccountEmail != "opt@example.com" || optRow.ExtraMetadataJSON == nil || !strings.Contains(*optRow.ExtraMetadataJSON, "prompt_optimize_operation_id") {
		t.Fatalf("missing optimize attribution: %+v", optRow)
	}

	if metrics, agg, _ := hud.QueryGatewaySession(svc.hudDeps(), context.Background(), optimizeConvID, "concise", 0, "zh-CN"); metrics != nil || agg.RequestCount != 0 || agg.TotalTokens != 0 {
		t.Fatal("optimization polluted main HUD metrics")
	}

	// 非法路径穿越会话 ID 在提示词优化路径同样拦截
	if _, err := svc.assist().OptimizeAt(context.Background(), model.PromptOptimizeRequest{
		Text:           "hello",
		ConversationID: "../bad-conv",
	}, mockUpstream.URL); err == nil {
		t.Fatal("expected optimizePromptWithEndpoint with traversal ID to fail")
	}
	if sent := takeSentModels(); len(sent) != 0 {
		t.Fatalf("traversal ID reached upstream: %q", sent)
	}

	// 模拟未选模型的旧配置：即使标题模型及可用额度均存在，也不能代为选择。
	bindingID := "binding-deepseek"
	byok := newOptimizeTestProvider(t, "opt-provider", `{"data":[{"id":"deepseek-chat"}]}`)
	if result := svc.FetchProviderModels(byok); result.ErrorMessage != "" {
		t.Fatal(result.ErrorMessage)
	}
	if err := svc.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AITitleModel = "gemini-3.8-flash-high"
		cfg.ComposerHUD.OptimizeModel = ""
		cfg.OfficialCatalogAccountID = "acc-opt-1"
		cfg.Language = "zh-CN"
		cfg.Providers = []model.Provider{byok}
		cfg.ProviderModelBindings = []model.ProviderModelBinding{{
			BindingID: bindingID, ProviderConfigID: "opt-provider", ProviderModelID: "deepseek-chat", Enabled: true,
			Capabilities: model.ModelCapabilities{Roles: []string{"command"}},
		}}
		cfg.ModelRouteVariants = []model.ModelRouteVariant{
			{
				VariantID:      "v-byok",
				BindingID:      &bindingID,
				CatalogModelID: "byok-deepseek-fast",
				RuntimeModelID: "MODEL_PLACEHOLDER_M900",
				Kind:           model.ModelVariantReasoningVariant,
				DisplayName:    "DeepSeek Fast",
				Enabled:        true,
			},
			{
				VariantID:      "v-disabled",
				BindingID:      &bindingID,
				CatalogModelID: "byok-disabled",
				RuntimeModelID: "MODEL_PLACEHOLDER_M901",
				Kind:           model.ModelVariantReasoningVariant,
				DisplayName:    "Disabled",
				Enabled:        false,
			},
		}
		return nil
	}); err != nil {
		t.Fatalf("update config for optimize options: %v", err)
	}

	opts := svc.GetPromptOptimizeModelOptions()
	for _, id := range []string{selected, alternative, "gemini-3.8-flash-high"} {
		if !slices.ContainsFunc(opts, func(opt model.TitleModelOption) bool { return opt.ID == id }) {
			t.Fatalf("missing selectable model %q: %+v", id, opts)
		}
	}
	foundBYOK := false
	for _, opt := range opts {
		if opt.IsDefault {
			t.Fatalf("no official catalog role: unexpected default %+v", opt)
		}
		if opt.ID == "byok-disabled" || opt.ID == "gemini-3.8-flash-tiered" || opt.ID == "gemini-4-carbon" {
			t.Fatalf("excluded/disabled model should not be listed: %+v", opt)
		}
		if opt.ID == "byok-deepseek-fast" && opt.GroupName == "BYOK" {
			foundBYOK = true
		}
	}
	if !foundBYOK {
		t.Fatalf("expected enabled BYOK option in GetPromptOptimizeModelOptions, got %+v", opts)
	}

	_, err = svc.assist().OptimizeAt(context.Background(), model.PromptOptimizeRequest{Text: prompt}, mockUpstream.URL)
	if sent := takeSentModels(); err == nil || !strings.Contains(err.Error(), "选择") || len(sent) != 0 {
		t.Fatalf("no role: want prompt to choose before generation, err=%v models sent=%q", err, sent)
	}
	publishDefault := func(id string) {
		t.Helper()
		body := fmt.Sprintf(`{"models":{%q:{}},"commitMessageModelIds":[%q]}`, id, id)
		if _, err := svc.catalogProbe.ApplyRawCatalogForSource(body, nil, svc.catalogResolver().Source()); err != nil {
			t.Fatal(err)
		}
	}
	const firstDefault = "catalog-default-v1"
	publishDefault(firstDefault)
	for _, tc := range []struct{ name, saved, requested string }{
		{name: "conflicting_selectable_ids", saved: selected, requested: alternative},
		{name: "unlisted_request", requested: "gemini-not-in-catalog"},
		{name: "stale_saved_selection", saved: "gemini-not-in-catalog"},
		{name: "disabled_selection", saved: "gemini-4-carbon"},
		{name: "tier_alias", requested: "gemini-3.8-flash-tiered"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// 直接写入快照以覆盖曾经有效、执行时已不在清单中的配置。
			if err := svc.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.ComposerHUD.OptimizeModel = tc.saved
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			_, err := svc.assist().OptimizeAt(context.Background(), model.PromptOptimizeRequest{Text: prompt, ModelID: tc.requested}, mockUpstream.URL)
			if sent := takeSentModels(); err == nil || len(sent) != 0 {
				t.Fatalf("saved=%q requested=%q: err=%v, models sent=%q; want rejection before generation", tc.saved, tc.requested, err, sent)
			}
		})
	}

	wantSent := func(requested, want string) {
		t.Helper()
		res, err := svc.assist().OptimizeAt(context.Background(), model.PromptOptimizeRequest{Text: prompt, ModelID: requested}, mockUpstream.URL)
		if sent := takeSentModels(); err != nil || res == nil || res.ModelID != want || !slices.Equal(sent, []string{want}) {
			t.Fatalf("requested=%q want=%q: result=%+v err=%v models sent=%q", requested, want, res, err, sent)
		}
	}
	// 两个目录项同名；普通 HUD 请求不带 ModelID，必须使用设置中保存的确切 ID。
	for _, id := range []string{"gemini-2.5-flash-lite", alternative} {
		if err := svc.SaveComposerConfig(model.ComposerHUDConfig{OptimizeModel: id}); err != nil {
			t.Fatal(err)
		}
		wantSent("", id)
	}

	// 无已保存选择时，显式 RPC 的 concrete ID 可以作为本次选择。
	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{}); err != nil {
		t.Fatal(err)
	}
	wantSent(alternative, alternative)
	wantSent("", firstDefault)
	publishDefault(selected)
	wantSent("", selected)
	if got := projectLookups.Load(); got != 1 {
		t.Fatalf("repeated optimizations made %d project lookups, want 1", got)
	}
	_, err = svc.assist().OptimizeAt(context.Background(), model.PromptOptimizeRequest{Text: prompt, ModelID: firstDefault}, mockUpstream.URL)
	if sent := takeSentModels(); err == nil || len(sent) != 0 {
		t.Fatalf("delisted explicit ID: err=%v models sent=%q", err, sent)
	}
	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{OptimizeModel: selected}); err != nil {
		t.Fatal(err)
	}

	// 验证显式首选模型成功走主号解析 SSE；当主账号返回 429 时直接报错返回，不跨号扫描备用账号也不静默替换模型。
	if err := svc.accountStore.SaveAccount(model.AccountInfo{
		ID:     "acc-opt-2",
		Status: model.AccountStatusActive,
		Profile: model.AccountProfile{
			Email: "opt-backup@example.com",
		},
		Tokens: model.OAuthTokens{
			AccessToken:     "backup-access-token",
			ExpiryTimestamp: time.Now().Add(time.Hour).UnixMilli(),
		},
	}); err != nil {
		t.Fatalf("SaveAccount(acc-opt-2): %v", err)
	}
	if err := svc.accountStore.SaveQuotaSnapshot("acc-opt-2", model.AccountQuotaSnapshot{
		AccountID: "acc-opt-2", Models: []model.ModelQuotaInfo{{ID: selected, RemainingFraction: 1}, {ID: alternative, RemainingFraction: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, requested string
		primaryFails    bool
	}{
		{name: "primary_succeeds_with_selected_model_and_sse", requested: selected},
		{name: "single_account_429_does_not_failover_or_substitute", requested: selected, primaryFails: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "loadCodeAssist") {
					_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-service-single"}`)
					return
				}
				auth := r.Header.Get("Authorization")
				var body struct {
					Model string `json:"model"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("invalid upstream body: %v", err)
				}
				calls = append(calls, auth+"|"+body.Model)
				// 备用账号和其他模型即使可用，也绝不能在 429 后触发跨号扫池或静默换型。
				if tc.primaryFails && auth == "Bearer test-access-token" && body.Model == selected {
					w.WriteHeader(http.StatusTooManyRequests)
					_, _ = io.WriteString(w, `{"error":"RESOURCE_EXHAUSTED"}`)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, "data: {\"response\":{\"candidates\":[{\"finishReason\":\"STOP\",\"content\":{\"parts\":[{\"text\":\"已完成单账号提示词优化。\"}]}}]}}\n\n")
			}))
			res, err := svc.assist().OptimizeAt(context.Background(), model.PromptOptimizeRequest{
				Text: "检查单账号稳定边界", ModelID: tc.requested,
			}, upstream.URL)
			upstream.Close()
			if want := []string{"Bearer test-access-token|" + selected}; !slices.Equal(calls, want) {
				t.Fatalf("upstream calls=%v, want %v", calls, want)
			}
			if tc.primaryFails {
				if err == nil {
					t.Fatalf("primary account 429 must fail directly without cross-account failover; got success: %+v", res)
				}
			} else if err != nil || res == nil || res.ModelID != selected || res.OptimizedText != "已完成单账号提示词优化。" {
				t.Fatalf("unexpected primary result=%+v err=%v", res, err)
			}
		})
	}
}

func TestRecordPromptOptimizeAttemptBoundaries(t *testing.T) {
	svc, _ := newTestStudioServiceForCDP(t)
	svc.pricing.Catalog = store.NewPricingCatalogFromJSON([]byte(`{"gemini-3-flash":{"input":1,"output":2,"reasoning":2}}`))
	// 复用组合根的落盘通知入口，不启动 HUD worker 或连接真实宿主。
	persisted := make(chan struct{}, 1)
	svc.activityStore.SetRecordListener(func(row *model.ActivityLog) {
		NotifyActivityLogged(svc, row)
		persisted <- struct{}{}
	})
	t.Cleanup(func() { svc.activityStore.SetRecordListener(nil) })

	const secret = "private-prompt-token-and-upstream-url"
	for i, tc := range []struct {
		name      string
		status    int
		err       error
		source    string
		message   string
		usage     string
		tokens    map[string]int
		priced    bool
		cost      float64
		developer bool
	}{
		{name: "error", err: fmt.Errorf("upstream: %s", secret), source: "PROMPT_OPTIMIZE", message: "Prompt optimization failed; inspect the response in developer mode for details"},
		{name: "http_error", status: 429, err: fmt.Errorf("response: %s", secret), source: "UPSTREAM_RESPONSE", message: "Prompt optimization returned HTTP 429"},
		{name: "canceled", status: 499, err: fmt.Errorf("%s: %w", secret, context.Canceled), source: "REQUEST_CANCELLED", message: "Prompt optimization was canceled"},
		{name: "deadline", status: 504, err: fmt.Errorf("%s: %w", secret, context.DeadlineExceeded), source: "UPSTREAM_TIMEOUT", message: "Prompt optimization timed out"},
		{name: "network_timeout", err: &net.DNSError{Err: secret, Name: secret, IsTimeout: true}, source: "UPSTREAM_TIMEOUT", message: "Prompt optimization timed out"},
		{name: "missing_usage", status: 200},
		{name: "empty_usage", status: 200, usage: `{}`},
		{name: "total_only", status: 200, usage: `{"totalTokenCount":42}`, tokens: map[string]int{"total": 42}},
		{name: "explicit_zero", status: 200, usage: `{"promptTokenCount":0}`, tokens: map[string]int{"input": 0}, priced: true},
		{name: "developer_reasoning_only", status: 200, usage: `{"thoughtsTokenCount":7}`, tokens: map[string]int{"reasoning": 7}, priced: true, cost: 0.000014, developer: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := svc.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.ActivityPersistenceEnabled = true
				cfg.DeveloperMode = tc.developer
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			convID := fmt.Sprintf("11111111-1111-4111-8111-%012d", i)
			response := `{"response":{"candidates":[{"content":{"parts":[{"text":"` + secret + `"}]}}]`
			if tc.usage != "" {
				response += `,"usageMetadata":` + tc.usage
			}
			response += `}}`
			request := secret
			if tc.developer {
				request += strings.Repeat("r", 17*1024)
				response += strings.Repeat(" ", 17*1024)
			}
			svc.assist().RecordPromptAttempt(convID, "ide", tc.name, auxiliary.PromptOptimizeAttempt{
				StartedAt: time.Now(), DurationMs: 25, ModelID: "gemini-3-flash",
				Account:    &model.AccountInfo{ID: "mock-account", Profile: model.AccountProfile{Email: "mock@example.invalid"}},
				StatusCode: tc.status, Err: tc.err, RequestBody: []byte(request), ResponseBody: []byte(response),
			}, nil, "")
			select {
			case <-persisted:
			case <-time.After(3 * time.Second):
				t.Fatal("optimization was not recorded")
			}
			if len(svc.hud.PushCh()) != 0 {
				t.Fatal("optimization logs must not trigger a HUD push")
			}
			page, err := svc.activityStore.QueryLogsMulti(1, 1, "提示词优化", "", 0, &model.ActivityLogFilter{
				Sessions: []string{convID}, Clients: []string{"ide"}, OnlyAiChat: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			if page.Total != 1 || len(page.Items) != 1 {
				t.Fatalf("persisted optimization logs: total=%d items=%d, want one", page.Total, len(page.Items))
			}
			row := page.Items[0]
			if !row.IsOfficialPassthrough || row.StatusCode != tc.status {
				t.Fatalf("unexpected official attempt: %+v", row)
			}
			if tc.source != "" {
				if row.ErrorSource == nil || *row.ErrorSource != tc.source || row.ErrorMessage == nil || *row.ErrorMessage != tc.message {
					t.Fatalf("unexpected sanitized error: %+v", row)
				}
			} else if row.ErrorSource != nil || row.ErrorMessage != nil {
				t.Fatalf("successful attempt has error: %+v", row)
			}
			summary, err := json.Marshal(row)
			if err != nil || strings.Contains(string(summary), secret) {
				t.Fatalf("summary leaked raw details: %s err=%v", summary, err)
			}
			for key, got := range map[string]*int{
				"input": row.InputTokens, "output": row.OutputTokens, "cache_read": row.CacheReadTokens,
				"cache_write": row.CacheWriteTokens, "reasoning": row.ReasoningTokens, "total": row.TotalTokens,
			} {
				want, known := tc.tokens[key]
				if (got != nil) != known || (got != nil && *got != want) {
					t.Fatalf("%s=%v, want known=%v value=%d", key, got, known, want)
				}
			}
			var meta jsonwire.Object
			if row.ExtraMetadataJSON == nil {
				t.Fatal("missing usage metadata")
			}
			if err := json.Unmarshal([]byte(*row.ExtraMetadataJSON), &meta); err != nil {
				t.Fatal(err)
			}
			if string(meta["pricing_matched"]) != strconv.FormatBool(tc.priced) || meta.Text("prompt_optimize_operation_id") != tc.name {
				t.Fatalf("unexpected pricing/operation metadata: %v", meta)
			}
			if tc.priced {
				cost, ok := meta.Float("cost_usd")
				if !ok || math.Abs(cost-tc.cost) > 1e-12 {
					t.Fatalf("cost=%s, want %g", meta["cost_usd"], tc.cost)
				}
			} else {
				for _, key := range []string{"cost_usd", "savings_usd", "pricing_key", "pricing_revision"} {
					if _, exists := meta[key]; exists {
						t.Fatalf("unpriceable usage has %s: %v", key, meta)
					}
				}
				if string(meta["cost_lower_bound"]) != "true" || string(meta["usage_complete"]) != "false" {
					t.Fatalf("unknown usage marked complete: %v", meta)
				}
			}
			payload, err := svc.activityStore.GetPayload(row.ID)
			if err != nil {
				t.Fatal(err)
			}
			if row.HasPayload != tc.developer || (payload != nil) != tc.developer {
				t.Fatalf("developer=%v has_payload=%v payload=%+v", tc.developer, row.HasPayload, payload)
			}
			if tc.developer && (payload.RequestBody == nil || payload.ResponseBody == nil ||
				*payload.RequestBody != request[:16*1024] || *payload.ResponseBody != response[:16*1024]) {
				t.Fatal("developer payload must preserve only the first 16 KiB of each body")
			}
		})
	}
}

func appendProtoVarintField(dst []byte, num int, val uint64) []byte {
	dst = binary.AppendUvarint(dst, uint64(num<<3))
	return binary.AppendUvarint(dst, val)
}

func appendProtoBytesField(dst []byte, num int, payload []byte) []byte {
	dst = binary.AppendUvarint(dst, uint64((num<<3)|2))
	dst = binary.AppendUvarint(dst, uint64(len(payload)))
	return append(dst, payload...)
}

func encodeTestGenMetadataBlob(modelID string, in, cw, cr, reas, outText int64) []byte {
	var usage []byte
	usage = appendProtoVarintField(usage, 2, uint64(in))
	usage = appendProtoVarintField(usage, 4, uint64(cw))
	usage = appendProtoVarintField(usage, 5, uint64(cr))
	usage = appendProtoVarintField(usage, 9, uint64(reas))
	usage = appendProtoVarintField(usage, 10, uint64(outText))

	var chat []byte
	chat = appendProtoBytesField(chat, 19, []byte(modelID))
	chat = appendProtoBytesField(chat, 4, usage)
	return appendProtoBytesField(nil, 1, chat)
}

func createTestSessionDB(t *testing.T, dbPath string, blobs [][]byte, stepCount int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatalf("mkdir session db dir: %v", err)
	}
	db, err := sqliteutil.Open(dbPath, sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatalf("open session db: %v", err)
	}
	defer db.Close()

	for _, stmt := range []string{
		`CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER)`,
		`CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("create schema: %v", err)
		}
	}
	for i := 0; i < stepCount; i++ {
		if _, err := db.Exec(`INSERT INTO steps (idx, step_type) VALUES (?, 14)`, i); err != nil {
			t.Fatalf("insert step %d: %v", i, err)
		}
	}
	for i, blob := range blobs {
		if _, err := db.Exec(`INSERT INTO gen_metadata (idx, data) VALUES (?, ?)`, i, blob); err != nil {
			t.Fatalf("insert gen_metadata %d: %v", i, err)
		}
	}
}

func TestComposerHUDFourTierTPSFallbackAndSessionDB(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	pricingJSON := `{
		"custom-db-model": {
			"input": 2.0,
			"output": 10.0,
			"cache_read": 0.2,
			"cache_write": 0.5,
			"reasoning": 10.0
		}
	}`
	svc.pricing.Catalog = store.NewPricingCatalogFromJSON([]byte(pricingJSON))

	// 1. L1 多轮整体均值兜底：第 3 轮缺失 TTFT/耗时/TPS 且存在限流失败记录时，只取有效成功轮次的会话均值（不被 429 短延迟拉低）
	const convTPS = "conv-tps-backtrack-01"
	db := svc.activityStore.DB()
	for _, row := range []struct {
		id     string
		ts     int64
		status int
		dur    int64
		ttft   int64
		tps    float64
		inTok  int
		crTok  int
		outTok int
	}{
		{"turn-a", 1000, 200, 1000, 200, 60.0, 1000, 200, 120},
		{"turn-a2", 1500, 200, 3000, 400, 100.0, 1800, 400, 180},
		{"turn-b", 2000, 200, 0, 0, 0.0, 2200, 800, 5},
		{"turn-err", 2500, 429, 20, 0, 0.0, 2200, 800, 0},
	} {
		ttftVal := &row.ttft
		if row.ttft == 0 {
			ttftVal = nil
		}
		var speedVer *int
		if row.tps > 0 {
			speedVer = new(5)
		}
		if _, err := db.Exec(`
			INSERT INTO activity_logs (
				id, timestamp, method, path, status_code, duration_ms,
				first_token_ms, tokens_per_second, speed_metrics_version,
				input_tokens, output_tokens, cache_read_tokens,
				model_id, is_official_passthrough, session_id, is_subagent
			) VALUES (?, ?, 'POST', '/v1/generateContent', ?, ?, ?, ?, ?, ?, ?, ?, 'gemini-3-flash', 1, ?, 0)
		`, row.id, row.ts, row.status, row.dur, ttftVal, row.tps, speedVer, row.inTok, row.outTok, row.crTok, convTPS); err != nil {
			t.Fatalf("insert %s: %v", row.id, err)
		}
	}
	resJSON, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convTPS+`"}`)
	if err != nil {
		t.Fatalf("get_metrics convTPS: %v", err)
	}
	var mTPS model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(resJSON), &mTPS); err != nil {
		t.Fatalf("unmarshal mTPS: %v", err)
	}
	if mTPS.Performance == nil || mTPS.Performance.LogID != "turn-b" ||
		!mTPS.Performance.FirstTokenFallbackUsed || mTPS.Performance.FirstTokenMs == nil || *mTPS.Performance.FirstTokenMs != 300 ||
		!mTPS.Performance.DurationFallbackUsed || mTPS.Performance.DurationMs == nil || *mTPS.Performance.DurationMs != 2000 ||
		!mTPS.Performance.TpsFallbackUsed || mTPS.Performance.TokensPerSecond == nil || math.Abs(*mTPS.Performance.TokensPerSecond-80.0) > 0.01 {
		t.Fatalf("expected session averages (ttft=300 dur=2000 tps=80.0) with all fallback flags=true, got %+v", mTPS.Performance)
	}
	if mTPS.Context == nil || mTPS.Context.UsedTokens != 3000 {
		t.Fatalf("expected UsedTokens=3000 from turn-b, got %+v", mTPS.Context)
	}

	// 2. L2b 宿主物理库 (.db) + DOM 上下文容量提示（domContextWindow="900K"）
	const convDB = "conv-session-db-01"
	sessionDBPath := filepath.Join(paths.SharedRuntimeDir(), "conversations", convDB+".db")
	createTestSessionDB(t, sessionDBPath, [][]byte{
		encodeTestGenMetadataBlob("custom-db-model", 1000, 0, 500, 0, 100),
		encodeTestGenMetadataBlob("custom-db-model", 2000, 500, 4000, 50, 150),
	}, 2)

	dbResJSON, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t2", `{"action":"get_metrics","conversationId":"`+convDB+`","domContextWindow":"900K"}`)
	if err != nil {
		t.Fatalf("get_metrics convDB: %v", err)
	}
	var mDB model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(dbResJSON), &mDB); err != nil {
		t.Fatalf("unmarshal mDB: %v", err)
	}
	if mDB.SourceKind != "session_db" || mDB.SourceLabel != "本地记录" || mDB.Context == nil {
		t.Fatalf("expected session_db source, got %+v", mDB)
	}
	if mDB.Context.UsedTokens != 6650 || mDB.Context.LimitTokens != 0 || mDB.Context.PhysicalContextLimit != 900000 || mDB.Context.StepsCount != 2 {
		t.Fatalf("unexpected L2b context metrics: %+v", mDB.Context)
	}
	// 精确校验 L2b session_db 费用（不得对 Reasoning Token 双重计费）：
	// Turn1: (1000*2 + 500*0.2 + 100*10) / 1e6 = 0.0031
	// Turn2: (2000*2 + 500*0.5 + 4000*0.2 + 150*10 + 50*10) / 1e6 = 0.00705
	// Total: 0.01015
	if mDB.Performance == nil ||
		math.Abs(mDB.Performance.EstimatedCostUsd-0.00705) > 1e-9 ||
		math.Abs(mDB.Performance.SessionCostUsd-0.01015) > 1e-9 ||
		mDB.Performance.SessionTotalTokens <= 0 || mDB.Performance.SessionStepsCount != 2 ||
		mDB.Performance.SessionInputTokens != 3000 || mDB.Performance.SessionCacheWriteTokens != 500 ||
		mDB.Performance.SessionCacheReadTokens != 4500 || mDB.Performance.SessionReasoningTokens != 50 ||
		mDB.Performance.SessionOutputTokens != 300 {
		t.Fatalf("expected exact non-double-counted pricing cost (0.00705 / 0.01015), session token breakdown and steps_count=2 for L2b session_db, got %+v", mDB.Performance)
	}
	if mDB.Routing != nil && (mDB.Routing.Strategy != "" || mDB.Routing.StrategyLabel != "" || strings.Contains(mDB.Routing.DecisionReason, "未经")) {
		t.Fatalf("expected no bypass/未经网关 routing hint on L2b session_db, got %+v", mDB.Routing)
	}

	// 3. L1 过期探测：当会话后续脱离网关直连，.db 更新时间明显晚于旧网关日志且水位变化时，切换为实时物理库数据
	const convStale = "conv-stale-gateway-01"
	oldTS := time.Now().Add(-2 * time.Minute).UnixMilli()
	if _, err := db.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			input_tokens, output_tokens, cache_read_tokens,
			model_id, is_official_passthrough, session_id, is_subagent
		) VALUES ('stale-turn', ?, 'POST', '/v1/generateContent', 200, 300, 500, 50, 0, 'custom-db-model', 1, ?, 0)
	`, oldTS, convStale); err != nil {
		t.Fatalf("insert stale gateway row: %v", err)
	}
	staleDBPath := filepath.Join(paths.SharedRuntimeDir(), "conversations", convStale+".db")
	createTestSessionDB(t, staleDBPath, [][]byte{
		encodeTestGenMetadataBlob("custom-db-model", 8000, 0, 400, 0, 200),
	}, 3)

	staleJSON, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t3", `{"action":"get_metrics","conversationId":"`+convStale+`"}`)
	if err != nil {
		t.Fatalf("get_metrics convStale: %v", err)
	}
	var mStale model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(staleJSON), &mStale); err != nil {
		t.Fatalf("unmarshal mStale: %v", err)
	}
	if mStale.SourceKind != "session_db" || mStale.Context == nil || mStale.Context.UsedTokens != 8600 {
		t.Fatalf("expected stale L1 to yield to newer L2b session_db (8600 tok), got %+v", mStale)
	}

	// 4. Magpie 的物理库只含响应模型名，网关记录携带真实 BYOK 上限与压缩阈值；
	// 会话完成后回退至 L2b 时仍须使用该上限，而非按响应名称推断为 128K。
	const convMagpie = "conv-magpie-response-01"
	const requestedModel = "byok-group-auto-deepseek-test-max"
	const responseModel = "raccoon/sn-deepseek-v4-1-flash"
	bindingID := "magpie-binding"
	physicalLimit := int64(1_000_000)
	if err := svc.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.ModelRouteVariants = []model.ModelRouteVariant{{
			VariantID: "magpie-variant", BindingID: &bindingID, CatalogModelID: requestedModel,
			RuntimeModelID: "MODEL_PLACEHOLDER_M870", Enabled: true,
		}}
		cfg.ProviderModelBindings = []model.ProviderModelBinding{{
			BindingID: bindingID, ProviderModelID: "group/auto-deepseek", Source: "byok",
			TokenLimits: model.ModelTokenLimits{ContextWindow: &physicalLimit}, Enabled: true,
		}}
		cfg.CompressionPolicyAssignments = []model.ModelCompressionPolicyAssignment{{
			TargetType: model.CompressionTargetProviderBinding, TargetID: bindingID,
			Policy: model.ModelCompressionPolicy{Enabled: true, MaxTokenLimit: 500_000, TokenThreshold: 270_000, MaxOutputTokens: 16_384},
		}}
		return nil
	}); err != nil {
		t.Fatalf("configure Magpie BYOK fixture: %v", err)
	}

	magpieOldTs := time.Now().Add(-2 * time.Minute).UnixMilli()
	identityJSON := `{"requested_model_id":"` + requestedModel + `","response_model_id":"` + responseModel + `"}`
	if _, err := db.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			input_tokens, output_tokens, cache_read_tokens,
			model_id, model_identity_json, provider_name, is_official_passthrough, session_id, is_subagent
		) VALUES ('magpie-gateway-turn', ?, 'POST', '/v1internal:streamGenerateContent', 200, 300,
			3000, 50, 297000, ?, ?, 'Magpie', 0, ?, 0)
	`, magpieOldTs, requestedModel, identityJSON, convMagpie); err != nil {
		t.Fatalf("insert Magpie gateway row: %v", err)
	}
	magpieDBPath := filepath.Join(paths.SharedRuntimeDir(), "conversations", convMagpie+".db")
	createTestSessionDB(t, magpieDBPath, [][]byte{
		encodeTestGenMetadataBlob(responseModel, 50000, 0, 300000, 0, 200),
	}, 1)
	magpieJSON, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t4", `{"action":"get_metrics","conversationId":"`+convMagpie+`"}`)
	if err != nil {
		t.Fatalf("get_metrics Magpie: %v", err)
	}
	var mMagpie model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(magpieJSON), &mMagpie); err != nil {
		t.Fatalf("unmarshal Magpie HUD: %v", err)
	}
	if mMagpie.SourceKind != "session_db" || mMagpie.Context == nil || mMagpie.Context.UsedTokens != 350200 ||
		mMagpie.Context.LimitTokens != 500000 || mMagpie.Context.PhysicalContextLimit != 1000000 ||
		mMagpie.Context.CompressionThreshold != 270000 || mMagpie.Context.LimitKind != "custom_compression" ||
		mMagpie.Context.UsedPercent != 70 {
		t.Fatalf("expected Magpie L2b 350.2K/500K with 270K threshold instead of generic 128K, got ctx=%+v source=%q", mMagpie.Context, mMagpie.SourceKind)
	}
	// 路由归因与展示模型同样必须沿用网关记录，不能退化为上游响应名。
	if mMagpie.Routing == nil || mMagpie.Routing.IsOfficial ||
		mMagpie.Routing.RequestedModelID != requestedModel || mMagpie.Routing.ProviderName != "Magpie" {
		t.Fatalf("expected Magpie gateway routing to be inherited on L2b fallback, got %+v", mMagpie.Routing)
	}
	if mMagpie.Context.ModelID != requestedModel || mMagpie.Performance == nil || mMagpie.Performance.ModelID != requestedModel {
		t.Fatalf("expected Studio model identity to replace upstream response name, got ctx=%q perf=%+v", mMagpie.Context.ModelID, mMagpie.Performance)
	}
}

func TestComposerHUDInFlightLiveStreamingAndCompletionOverlay(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	proxySrv := proxy.NewServer(svc.configStore, svc.accountStore, svc.activityStore, svc.accountPool, svc.pricing.Catalog, nil)
	t.Cleanup(func() {
		_ = proxySrv.Stop()
	})
	svcWithProxy := NewStudioServiceWithDependencies(
		svc.configStore,
		svc.accountStore,
		svc.activityStore,
		svc.accountPool,
		proxySrv,
		StudioServiceDependencies{
			Paths:          paths,
			EventBus:       svc.eventBus,
			PricingCatalog: svc.pricing.Catalog,
		},
	)
	isolateTestHostProcesses(svcWithProxy.hostManager)
	t.Cleanup(func() { CloseStudioService(svcWithProxy) })

	const convLive = "conv-live-stream-01"
	geminiFamily := "gemini"
	if err := svcWithProxy.accountStore.SaveQuotaSnapshot("acc-1", model.AccountQuotaSnapshot{
		AccountID: "acc-1",
		Groups: []model.QuotaGroup{
			{
				ID:     "gemini",
				Family: geminiFamily,
				Buckets: []model.ModelQuotaInfo{
					{ID: "gemini-5h", Family: &geminiFamily, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.98, Percentage: 98},
				},
			},
		},
	}); err != nil {
		t.Fatalf("SaveQuotaSnapshot: %v", err)
	}
	db := svcWithProxy.activityStore.DB()
	if _, err := db.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			first_token_ms, tokens_per_second, speed_metrics_version,
			input_tokens, output_tokens, cache_read_tokens,
			model_id, is_official_passthrough, session_id, is_subagent, extra_metadata_json
		) VALUES ('prior-turn', 1000, 'POST', '/v1/generateContent', 200, 500, 180, 50.0, 5, 900, 100, 100, 'gemini-3-flash', 1, ?, 0, '{"cost_usd":0.0042}')
	`, convLive); err != nil {
		t.Fatalf("insert prior turn: %v", err)
	}

	reg := proxySrv.GetInFlightRegistry()
	reqID := reg.RegisterSessionWithParams(inflight.RegisterSessionParams{
		SessionID:  convLive,
		Host:       "app",
		Email:      "a@example.com",
		ModelName:  "gemini-3-flash",
		IsOfficial: true,
		AccountID:  "acc-1",
		Attribution: model.SessionAttribution{
			RuntimeModelID: "gemini-3-flash",
		},
	})
	reg.SetContextWeights(reqID, requestctx.ContextWeights{
		SystemPromptLen: 200,
		ToolsLen:        300,
		MessagesLen:     500,
	})
	reg.SetContextTokens(reqID, 4500)
	// 首包到达前的思考阶段：TTFT 未产生前保持 nil（前端显示 -），耗时从 0 开始实时计时，速率保留会话均值参考
	preJSON, err := svcWithProxy.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convLive+`"}`)
	if err != nil {
		t.Fatalf("get_metrics pre-chunk: %v", err)
	}
	var mPre model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(preJSON), &mPre); err != nil {
		t.Fatalf("unmarshal mPre: %v", err)
	}
	if mPre.Performance == nil ||
		mPre.Performance.FirstTokenFallbackUsed || mPre.Performance.FirstTokenMs != nil ||
		mPre.Performance.DurationFallbackUsed || mPre.Performance.DurationMs == nil || *mPre.Performance.DurationMs < 0 || *mPre.Performance.DurationMs >= 200 || mPre.Performance.StartedAtMs <= 0 ||
		!mPre.Performance.TpsFallbackUsed || mPre.Performance.TokensPerSecond == nil || math.Abs(*mPre.Performance.TokensPerSecond-50.0) > 0.01 {
		t.Fatalf("expected nil TTFT, live zero-start duration & session avg fallback for TPS before first token chunk, got %+v", mPre.Performance)
	}

	reg.RecordChunk(reqID, 120, true, 240)
	reg.RecordChunk(reqID, 120, false, 1200)

	// 验证流式在途阶段无需等待 SQLite 终态落盘即可返回实时 5 桶、TTFT、TPS 与规范动作文案
	liveJSON, err := svcWithProxy.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convLive+`"}`)
	if err != nil {
		t.Fatalf("get_metrics live: %v", err)
	}
	var mLive model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(liveJSON), &mLive); err != nil {
		t.Fatalf("unmarshal mLive: %v", err)
	}
	if mLive.SourceLabel != "生成回复" || mLive.Context == nil || mLive.Context.UsedTokens != 4500 ||
		mLive.Context.BreakdownKind != "gateway_5" || mLive.Context.StepsCount != 1 {
		t.Fatalf("unexpected live streaming context: label=%q ctx=%+v", mLive.SourceLabel, mLive.Context)
	}
	if mLive.Performance == nil || mLive.Performance.Status != "streaming" || mLive.Performance.SourceLabel != "生成回复" ||
		mLive.Performance.ActionLabel != "生成回复" ||
		mLive.Performance.FirstTokenFallbackUsed || mLive.Performance.FirstTokenMs == nil || *mLive.Performance.FirstTokenMs != 240 ||
		mLive.Performance.TpsFallbackUsed || mLive.Performance.TokensPerSecond == nil || *mLive.Performance.TokensPerSecond <= 0 ||
		mLive.Performance.DurationFallbackUsed || mLive.Performance.DurationMs == nil || *mLive.Performance.DurationMs < 0 || mLive.Performance.StartedAtMs != mPre.Performance.StartedAtMs ||
		mLive.Performance.SessionTotalTokens != 1340 || mLive.Performance.QuotaBadge != "5h 98.00%" ||
		mLive.Performance.SessionInputTokens != 900 || mLive.Performance.SessionCacheReadTokens != 100 ||
		mLive.Performance.SessionOutputTokens != 340 ||
		mLive.Performance.SessionRequestCount != 1 ||
		mLive.Performance.SessionAvgFirstTokenMs == nil || *mLive.Performance.SessionAvgFirstTokenMs != 180 ||
		mLive.Performance.SessionAvgDurationMs == nil || *mLive.Performance.SessionAvgDurationMs != 500 ||
		mLive.Performance.SessionAvgTokensPerSecond == nil || math.Abs(*mLive.Performance.SessionAvgTokensPerSecond-50.0) > 0.01 ||
		math.Abs(mLive.Performance.SessionCostUsd-0.0042) > 1e-6 {
		t.Fatalf("unexpected live streaming perf: %+v", mLive.Performance)
	}

	// 工具调用实时动作映射（查看文件 / 执行命令 / 创建文件 / 浏览 / 子代理 / 辅助审查 / 未知工具兜底）
	toolCases := []struct {
		kind, tool, target, wantLabel, wantTarget string
	}{
		{"waiting", "", "", "等待响应", ""},
		{"retrying", "", "", "重试中", ""},
		{"thinking", "", "", "模型思考", ""},
		{"responding", "", "", "生成回复", ""},
		{"agent_monitoring", "run_command", "git status", "安全审查", "git status"},
		{"agent_review", "run_command", "rm -rf /tmp/x", "安全复审", "rm -rf /tmp/x"},
		{"chapter_title", "", "", "章节标题", ""},
		{"tool_call", "view_file", "composer_hud.js (L1-50)", "查看文件", "composer_hud.js (L1-50)"},
		{"tool_call", "run_command", "", "执行命令", ""},
		{"tool_call", "command_status", "", "查看终端", ""},
		{"tool_call", "write_to_file", "new.go", "创建文件", "new.go"},
		{"tool_call", "replace_file_content", "edit.go", "编辑文件", "edit.go"},
		{"tool_call", "delete_file", "old.go", "删除文件", "old.go"},
		{"tool_call", "open_browser_url", "https://example.com", "操作浏览器", "https://example.com"},
		{"tool_call", "ask_question", "", "等待确认", ""},
		{"tool_call", "invoke_subagent", "", "唤起子代理", ""},
		{"tool_call", "swarm", "", "蜂群调度", ""},
		{"tool_call", "mcp_custom_lookup", "", "调用工具", "mcp_custom_lookup"},
	}
	for _, tc := range toolCases {
		reg.SetLiveAction(reqID, tc.kind, tc.tool, tc.target, false)
		rawJSON, err := svcWithProxy.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convLive+`"}`)
		if err != nil {
			t.Fatalf("get_metrics(%s): %v", tc.tool, err)
		}
		var mTool model.ComposerHUDMetrics
		if err := json.Unmarshal([]byte(rawJSON), &mTool); err != nil {
			t.Fatalf("unmarshal mTool: %v", err)
		}
		if mTool.SourceLabel != tc.wantLabel || mTool.Performance == nil || mTool.Performance.ActionLabel != tc.wantLabel || mTool.Performance.ActionTarget != tc.wantTarget {
			t.Fatalf("tool(%s) = label:%q target:%q, want %q / %q", tc.tool, mTool.SourceLabel, mTool.Performance.ActionTarget, tc.wantLabel, tc.wantTarget)
		}
		// 同步核对 ActiveSessionNodeState 下发给 Studio 前端的 ActionLabel 一致性
		var matchedSess *model.ActiveSessionNodeState
		for _, item := range reg.GetActiveSessions() {
			if item.RequestID == reqID {
				copyItem := item
				matchedSess = &copyItem
				break
			}
		}
		if matchedSess == nil || matchedSess.ActionLabel != tc.wantLabel {
			t.Fatalf("ActiveSessionNodeState(%s/%s).ActionLabel = %v, want %q", tc.kind, tc.tool, matchedSess, tc.wantLabel)
		}
	}

	// 通知限流节流函数覆盖（正常入队，不因空队列/子代理异常）
	hud.NotifyInFlightHUD(svcWithProxy.hudDeps(), reg.GetActiveSessions())

	// 完成请求后（即使 activity_logs 尚未 flush），PhaseCompleted 阶段即刻反映终态 4800 上下文
	reg.CompleteSession(reqID, 320, 4800)
	doneJSON, err := svcWithProxy.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convLive+`"}`)
	if err != nil {
		t.Fatalf("get_metrics completed retiring: %v", err)
	}
	var mDone model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(doneJSON), &mDone); err != nil {
		t.Fatalf("unmarshal mDone: %v", err)
	}
	if mDone.SourceLabel != "网关实时" || mDone.Context == nil || mDone.Context.UsedTokens != 4800 ||
		mDone.Performance == nil || mDone.Performance.Status != "ok" ||
		!mDone.Performance.FirstTokenFallbackUsed || mDone.Performance.FirstTokenMs == nil || *mDone.Performance.FirstTokenMs != 180 ||
		!mDone.Performance.DurationFallbackUsed || mDone.Performance.DurationMs == nil || *mDone.Performance.DurationMs != 500 {
		t.Fatalf("unexpected completed retiring overlay: %+v", mDone)
	}

	// 上下文压缩任务即使在主会话名下流式返回摘要，也必须显示“上下文压缩”并保持主会话已提交上下文，退场后平滑回归“网关实时”
	reqComp := reg.RegisterSessionWithParams(inflight.RegisterSessionParams{
		SessionID:  convLive,
		Host:       "app",
		Email:      "a@example.com",
		ModelName:  "gemini-3-flash",
		IsOfficial: true,
		AccountID:  "acc-1",
	})
	reg.SetLiveAction(reqComp, "compression_task", "", "", true)
	reg.RecordChunk(reqComp, 15, true, 52130)
	compJSON, err := svcWithProxy.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convLive+`"}`)
	if err != nil {
		t.Fatalf("get_metrics compression: %v", err)
	}
	var mComp model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(compJSON), &mComp); err != nil {
		t.Fatalf("unmarshal mComp: %v", err)
	}
	if mComp.SourceLabel != "上下文压缩" || mComp.Performance == nil || mComp.Performance.ActionLabel != "上下文压缩" || mComp.Performance.Status != "streaming" ||
		mComp.Performance.DurationFallbackUsed || mComp.Performance.DurationMs == nil || mComp.Performance.StartedAtMs <= 0 {
		t.Fatalf("expected 上下文压缩 during compaction task with live 0-start timer, got %+v / %+v", mComp, mComp.Performance)
	}
	if mComp.Context == nil || mComp.Context.UsedTokens != 1000 {
		t.Fatalf("expected prior committed conversation context preserved during compaction, got %+v", mComp.Context)
	}
	reg.CompleteSession(reqComp, 15, 509000)
	compDoneJSON, err := svcWithProxy.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convLive+`"}`)
	if err != nil {
		t.Fatalf("get_metrics compression done: %v", err)
	}
	var mCompDone model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(compDoneJSON), &mCompDone); err != nil {
		t.Fatalf("unmarshal mCompDone: %v", err)
	}
	if mCompDone.SourceLabel != "网关实时" || mCompDone.Performance == nil || mCompDone.Performance.Status != "ok" || mCompDone.Performance.StartedAtMs != 0 {
		t.Fatalf("expected clean fallback to committed state after compaction retires, got %+v", mCompDone)
	}
}

func TestComposerHUDRoutingAndLongTurnL1Preservation(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	db := svc.activityStore.DB()

	// 1. L1 官方接力重试轮次提取 + 长耗时请求 (.db 延后落盘不误判 L1 过期)
	const convRelay = "conv-routing-relay-01"
	startTS := time.Now().Add(-28 * time.Second).UnixMilli()
	identityJSON := `{"requested_model_id":"gemini-3-pro","runtime_model_id":"gemini-3-pro-high","upstream_model_id":"gemini-3-pro-preview-05","response_model_id":"gemini-3-pro-preview-05"}`
	extraJSON := `{"cost_usd":0.012,"decision_reason":"Primary unavailable; failover relayed to optimal backup account"}`
	if _, err := db.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			first_token_ms, tokens_per_second, speed_metrics_version,
			input_tokens, output_tokens, cache_read_tokens,
			model_id, is_official_passthrough, session_id, is_subagent,
			routed_account_id, routed_account_email, host_account_email,
			routing_strategy, is_relayed, retry_count,
			model_identity_json, extra_metadata_json
		) VALUES (
			'relay-turn-1', ?, 'POST', '/v1/generateContent', 200, 23000,
			10680, 140.0, 5,
			5000, 3100, 270000,
			'gemini-3-pro-high', 1, ?, 0,
			'acc-backup', 'backup@example.com', 'primary@example.com',
			'FAILOVER_RELAY', 1, 1,
			?, ?
		)
	`, startTS, convRelay, identityJSON, extraJSON); err != nil {
		t.Fatalf("insert relay row: %v", err)
	}

	// 模拟宿主在长耗时轮次结束后 500ms 才落盘 sessions DB（晚于请求 startTS+2500ms），且本地估算上下文与网关偏差 150 token
	relayDBPath := filepath.Join(paths.SharedRuntimeDir(), "conversations", convRelay+".db")
	createTestSessionDB(t, relayDBPath, [][]byte{
		encodeTestGenMetadataBlob("gemini-3-pro-high", 5150, 0, 270000, 0, 3100),
	}, 1)

	relayJSON, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t-relay", `{"action":"get_metrics","conversationId":"`+convRelay+`"}`)
	if err != nil {
		t.Fatalf("get_metrics convRelay: %v", err)
	}
	var mRelay model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(relayJSON), &mRelay); err != nil {
		t.Fatalf("unmarshal mRelay: %v", err)
	}
	if mRelay.SourceKind != "gateway" || mRelay.SourceLabel != "网关实时" {
		t.Fatalf("expected long turn to preserve L1 gateway source instead of false stale fallback, got %+v", mRelay)
	}
	if mRelay.Routing == nil {
		t.Fatalf("expected Routing populated on mRelay")
	}
	if mRelay.Routing.StrategyLabel != "故障转移" || !mRelay.Routing.IsRelayed ||
		mRelay.Routing.AccountEmail != "backup@example.com" || mRelay.Routing.HostAccountEmail != "primary@example.com" ||
		mRelay.Routing.UpstreamModelID != "gemini-3-pro-preview-05" || mRelay.Routing.DisplayModel != "gemini-3-pro" ||
		mRelay.Routing.RetryCount != 1 {
		t.Fatalf("unexpected relay routing metrics: %+v", mRelay.Routing)
	}
	if !strings.Contains(mRelay.Routing.DecisionReason, "备用账号") || !strings.Contains(mRelay.Routing.DecisionReason, "重试 1 次") {
		t.Fatalf("expected translated Chinese failover reason with retry count, got %q", mRelay.Routing.DecisionReason)
	}

	// 2. BYOK 路由归因：展示服务商名与上游实际模型
	const convBYOK = "conv-routing-byok-01"
	byokIdentity := `{"requested_model_id":"byok-sonnet","provider_model_id":"anthropic/claude-sonnet-4.5","display_name":"Claude Sonnet 4.5 (High)","reasoning_profile":{"level":"max"}}`
	if _, err := db.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			input_tokens, output_tokens, model_id, is_official_passthrough,
			session_id, is_subagent, provider_name, model_identity_json
		) VALUES (
			'byok-turn-1', ?, 'POST', '/v1/messages', 200, 900,
			1200, 320, 'byok-sonnet', 0,
			?, 0, 'OpenRouter', ?
		)
	`, time.Now().UnixMilli(), convBYOK, byokIdentity); err != nil {
		t.Fatalf("insert byok row: %v", err)
	}
	byokJSON, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t-byok", `{"action":"get_metrics","conversationId":"`+convBYOK+`"}`)
	if err != nil {
		t.Fatalf("get_metrics convBYOK: %v", err)
	}
	var mBYOK model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(byokJSON), &mBYOK); err != nil {
		t.Fatalf("unmarshal mBYOK: %v", err)
	}
	if mBYOK.Routing == nil || mBYOK.Routing.StrategyLabel != "BYOK" ||
		mBYOK.Routing.ProviderName != "OpenRouter" || mBYOK.Routing.UpstreamModelID != "" || mBYOK.Routing.ResponseModelID != "" || mBYOK.Routing.DisplayModel != "Claude Sonnet 4.5 (Max)" {
		t.Fatalf("unexpected BYOK routing metrics: %+v", mBYOK.Routing)
	}

	// 3. 在途路由/上游切换时，notifyInFlightHUD 无需等待节流间隔即刻入队推送
	hud.NotifyInFlightHUD(svc.hudDeps(), []model.ActiveSessionNodeState{{
		SessionID:          convRelay,
		RequestID:          "req-rt-1",
		FlowPhase:          model.PhaseStreamingBack,
		AccountID:          "acc-primary",
		AccountEmail:       "primary@example.com",
		IsOfficial:         true,
		SessionAttribution: model.SessionAttribution{RoutingStrategy: "FAILOVER_RELAY", UpstreamModelID: "gemini-3-pro"},
	}})
	select {
	case got := <-svc.hud.PushCh():
		if got != convRelay {
			t.Fatalf("first push = %q, want %q", got, convRelay)
		}
	default:
		t.Fatalf("expected immediate first in-flight push")
	}
	hud.NotifyInFlightHUD(svc.hudDeps(), []model.ActiveSessionNodeState{{
		SessionID:    convRelay,
		RequestID:    "req-rt-1",
		FlowPhase:    model.PhaseStreamingBack,
		AccountID:    "acc-backup",
		AccountEmail: "backup@example.com",
		IsOfficial:   true,
		SessionAttribution: model.SessionAttribution{
			RoutingStrategy: "FAILOVER_RELAY",
			IsRelayed:       true,
			UpstreamModelID: "gemini-3-pro-preview-05",
			DecisionReason:  "Primary unavailable; failover relayed to optimal backup account",
		},
	}})
	select {
	case got := <-svc.hud.PushCh():
		if got != convRelay {
			t.Fatalf("failover push = %q, want %q", got, convRelay)
		}
	default:
		t.Fatalf("expected immediate push when routing carrier or upstream model changes within throttle window")
	}
}

func encodeTestProtoDuration(secs, nanos uint64) []byte {
	var out []byte
	if secs > 0 {
		out = appendProtoVarintField(out, 1, secs)
	}
	if nanos > 0 {
		out = appendProtoVarintField(out, 2, nanos)
	}
	return out
}

func encodeTestGenMetadataBlobWithTiming(modelID string, in, cw, cr, reas, outText int64, ttftMs, streamMs int64) []byte {
	var usage []byte
	usage = appendProtoVarintField(usage, 2, uint64(in))
	usage = appendProtoVarintField(usage, 4, uint64(cw))
	usage = appendProtoVarintField(usage, 5, uint64(cr))
	usage = appendProtoVarintField(usage, 9, uint64(reas))
	usage = appendProtoVarintField(usage, 10, uint64(outText))

	var chat []byte
	chat = appendProtoBytesField(chat, 19, []byte(modelID))
	chat = appendProtoBytesField(chat, 4, usage)
	if ttftMs > 0 {
		chat = appendProtoBytesField(chat, 11, encodeTestProtoDuration(uint64(ttftMs/1000), uint64((ttftMs%1000)*1_000_000)))
	}
	if streamMs > 0 {
		chat = appendProtoBytesField(chat, 12, encodeTestProtoDuration(uint64(streamMs/1000), uint64((streamMs%1000)*1_000_000)))
	}
	return appendProtoBytesField(nil, 1, chat)
}

func TestComposerHUDSessionDBTimingIncrementalAndUndo(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	const convID = "conv-db-inc-001"
	dbPath := filepath.Join(paths.SharedRuntimeDir(), "conversations", convID+".db")

	// 第 1 轮 500ms TTFT + 2000ms 流输出 200 tokens (100 tok/s)；第 2 轮极短流 100ms 应回落会话均值 100 tok/s
	createTestSessionDB(t, dbPath, [][]byte{
		encodeTestGenMetadataBlobWithTiming("custom-db-model", 1000, 0, 500, 0, 200, 500, 2000),
		encodeTestGenMetadataBlobWithTiming("custom-db-model", 2000, 0, 500, 0, 20, 300, 100),
	}, 2)

	res1, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t-db1", `{"action":"get_metrics","conversationId":"`+convID+`"}`)
	if err != nil {
		t.Fatalf("get_metrics db1: %v", err)
	}
	var m1 model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(res1), &m1); err != nil {
		t.Fatalf("unmarshal m1: %v", err)
	}
	if m1.Performance == nil || m1.Performance.FirstTokenMs == nil || *m1.Performance.FirstTokenMs != 400 {
		t.Fatalf("expected L2b avg TTFT=400ms, got %+v", m1.Performance)
	}
	if m1.Performance.TokensPerSecond == nil || math.Abs(*m1.Performance.TokensPerSecond-100.0) > 0.1 || !m1.Performance.TpsFallbackUsed {
		t.Fatalf("expected <250ms burst filtered and fallback TPS=100.0, got %+v", m1.Performance)
	}

	// 追加第 3 轮验证增量游标合并
	rawDB, err := sqliteutil.Open(dbPath, sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatalf("open raw db append: %v", err)
	}
	blob3 := encodeTestGenMetadataBlobWithTiming("custom-db-model", 3000, 0, 1000, 0, 400, 600, 2000)
	if _, err := rawDB.Exec(`INSERT INTO gen_metadata (idx, data) VALUES (2, ?)`, blob3); err != nil {
		t.Fatalf("insert row 2: %v", err)
	}
	_ = rawDB.Close()

	res2, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t-db2", `{"action":"get_metrics","conversationId":"`+convID+`"}`)
	if err != nil {
		t.Fatalf("get_metrics db2: %v", err)
	}
	var m2 model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(res2), &m2); err != nil {
		t.Fatalf("unmarshal m2: %v", err)
	}
	if m2.Context == nil || m2.Context.UsedTokens != 4400 {
		t.Fatalf("expected incremental context 4400, got %+v", m2.Context)
	}
	if m2.Performance == nil || m2.Performance.TokensPerSecond == nil || math.Abs(*m2.Performance.TokensPerSecond-200.0) > 0.1 || m2.Performance.TpsFallbackUsed {
		t.Fatalf("expected latest turn TPS=200.0 with TpsFallbackUsed=false, got %+v", m2.Performance)
	}
	if m2.Performance.FirstTokenMs == nil || *m2.Performance.FirstTokenMs != 467 || !m2.Performance.FirstTokenFallbackUsed {
		t.Fatalf("expected incremental 3-turn avg TTFT=467ms with FirstTokenFallbackUsed=true, got %+v", m2.Performance)
	}

	// 追加第 3 条有效之后再追加极短流，验证增量累计后 AvgTPS = (100+200)/2 = 150.0 回退
	rawDBBurst, err := sqliteutil.Open(dbPath, sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatalf("open raw db burst: %v", err)
	}
	blobBurst := encodeTestGenMetadataBlobWithTiming("custom-db-model", 3200, 0, 1000, 0, 15, 200, 80)
	if _, err := rawDBBurst.Exec(`INSERT INTO gen_metadata (idx, data) VALUES (3, ?)`, blobBurst); err != nil {
		t.Fatalf("insert row 3: %v", err)
	}
	_ = rawDBBurst.Close()

	resBurst, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t-db-burst", `{"action":"get_metrics","conversationId":"`+convID+`"}`)
	if err != nil {
		t.Fatalf("get_metrics dbBurst: %v", err)
	}
	var mBurst model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(resBurst), &mBurst); err != nil {
		t.Fatalf("unmarshal mBurst: %v", err)
	}
	if mBurst.Performance == nil || mBurst.Performance.TokensPerSecond == nil || math.Abs(*mBurst.Performance.TokensPerSecond-150.0) > 0.1 || !mBurst.Performance.TpsFallbackUsed {
		t.Fatalf("expected incremental avg fallback TPS=150.0, got %+v", mBurst.Performance)
	}

	// 模拟 Undo 回滚删掉最后两行：游标检测到 MAX(idx) 缩小后自动重置全扫
	rawDB2, err := sqliteutil.Open(dbPath, sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatalf("open raw db undo: %v", err)
	}
	if _, err := rawDB2.Exec(`DELETE FROM gen_metadata WHERE idx >= 1`); err != nil {
		t.Fatalf("delete rows for undo: %v", err)
	}
	_ = rawDB2.Close()

	res3, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t-db3", `{"action":"get_metrics","conversationId":"`+convID+`"}`)
	if err != nil {
		t.Fatalf("get_metrics db3: %v", err)
	}
	var m3 model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(res3), &m3); err != nil {
		t.Fatalf("unmarshal m3: %v", err)
	}
	if m3.Context == nil || m3.Context.UsedTokens != 1700 {
		t.Fatalf("expected reset context 1700 after undo, got %+v", m3.Context)
	}
}

func drainHUDPushChan(ch <-chan string) []string {
	var out []string
	for {
		select {
		case v := <-ch:
			out = append(out, v)
		default:
			return out
		}
	}
}

func waitForHUDPush(ch <-chan string, want string, timeout time.Duration) bool {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		select {
		case v := <-ch:
			if v == want {
				return true
			}
		case <-deadline.C:
			return false
		}
	}
}

func TestComposerHUDSubagentsAggregationAndWakeup(t *testing.T) {
	baseSvc, paths := newTestStudioServiceForCDP(t)
	proxySrv := proxy.NewServer(baseSvc.configStore, baseSvc.accountStore, baseSvc.activityStore, baseSvc.accountPool, baseSvc.pricing.Catalog, nil)
	t.Cleanup(func() {
		_ = proxySrv.Stop()
	})

	parentByChild := map[string]string{
		"sub-research-alive-1": "conv-sub-parent-01",
		"sub-worker-swarm-2":   "conv-sub-parent-01",
		"sub-live-gateway-3":   "conv-sub-parent-01",
	}
	svc := NewStudioServiceWithDependencies(
		baseSvc.configStore,
		baseSvc.accountStore,
		baseSvc.activityStore,
		baseSvc.accountPool,
		proxySrv,
		StudioServiceDependencies{
			Paths:          paths,
			EventBus:       baseSvc.eventBus,
			PricingCatalog: baseSvc.pricing.Catalog,
			ParentSessionResolver: func(id string) string {
				return parentByChild[id]
			},
		},
	)
	isolateTestHostProcesses(svc.hostManager)
	t.Cleanup(func() { CloseStudioService(svc) })

	const parentConv = "conv-sub-parent-01"
	db := svc.activityStore.DB()
	nowMs := time.Now().UnixMilli()

	// 1. 父会话自身已结束并有历史轮次；另插入已结束子代理、遗留未闭环的 status_code=0 孤立记录及辅助任务
	if _, err := db.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			input_tokens, output_tokens, cache_read_tokens,
			model_id, is_official_passthrough, session_id, is_subagent,
			compression_state, extra_metadata_json
		) VALUES
		('p-turn-1', ?, 'POST', '/v1/generateContent', 200, 1200, 2000, 300, 1000, 'gemini-4-hydrogen', 1, ?, 0, '', '{"cost_usd":0.012}'),
		('sub-done-1', ?, 'POST', '/v1/generateContent', 200, 900, 800, 150, 0, 'gemini-3-flash', 1, 'sub-research-alive-1', 1, '', '{"parent_session_id":"conv-sub-parent-01","cost_usd":0.002}'),
		('sub-orphan-pending', ?, 'POST', '/v1/generateContent', 0, 0, 0, 0, 0, 'gemini-3-flash', 1, 'sub-research-alive-1', 1, '', '{"parent_session_id":"conv-sub-parent-01"}'),
		('aux-title-1', ?, 'POST', '/v1/generateContent', 200, 180, 120, 20, 0, 'gemini-3-flash-lite', 1, 'aux-title-session', 0, 'title_generation', '{"parent_session_id":"conv-sub-parent-01","cost_usd":0.0001}')
	`, nowMs-4000, parentConv, nowMs-2000, nowMs-1500, nowMs-1000); err != nil {
		t.Fatalf("insert baseline rows: %v", err)
	}

	// 两个子代理的历史回报不同，下一轮开始后不得沿用旧响应。
	for _, child := range []string{"sub-live-gateway-3", "sub-worker-swarm-2"} {
		if _, err := db.Exec(`INSERT INTO activity_logs (id,timestamp,method,path,status_code,duration_ms,model_id,session_id,is_subagent,model_identity_json,extra_metadata_json)
			VALUES (?,?,'POST','/v1/messages',200,5,'MODEL_PLACEHOLDER_M995',?,1,?,?)`, "history-"+child, nowMs-5000, child,
			`{"requested_model_id":"child-choice","display_name":"Child Model (High)","reasoning_profile":{"level":"low"},"upstream_model_id":"sent-child","response_model_id":"reported-child"}`,
			`{"parent_session_id":"conv-sub-parent-01"}`); err != nil {
			t.Fatal(err)
		}
	}

	// 2. 磁盘写入静态 SUBAGENT_STATE_ALIVE（真实宿主完成子代理后仍保持 ALIVE）以及 Swarm members.json
	subagentsDir := filepath.Join(paths.SharedRuntimeDir(), "brain", parentConv, ".system_generated", "subagents")
	if err := os.MkdirAll(subagentsDir, 0o755); err != nil {
		t.Fatalf("mkdir subagentsDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(subagentsDir, "sub-research-alive-1.json"), []byte(
		`{"conversationId":"sub-research-alive-1","subagentDescriptor":{"typeName":"research","role":"UI Visual Reviewer"},"state":"SUBAGENT_STATE_ALIVE","spawnStepIndex":12}`,
	), 0o600); err != nil {
		t.Fatalf("write finished subagent json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(subagentsDir, "sub-worker-swarm-2.json"), []byte(
		`{"conversationId":"sub-worker-swarm-2","subagentDescriptor":{"typeName":"worker","role":"Swarm Worker (cdp-engine)"},"state":"SUBAGENT_STATE_ALIVE","spawnStepIndex":14}`,
	), 0o600); err != nil {
		t.Fatalf("write swarm worker json: %v", err)
	}

	swarmDir := filepath.Join(paths.SharedRuntimeDir(), "brain", parentConv, ".system_generated", "swarm")
	if err := os.MkdirAll(swarmDir, 0o755); err != nil {
		t.Fatalf("mkdir swarmDir: %v", err)
	}
	// 初始仅 Swarm worker 为 mentions（待命），静态 SUBAGENT_STATE_ALIVE 绝不能被误判为运行中
	swarmIdleJSON := `{
		"title":"Swarm Test",
		"members":{
			"coordinator":{"conversation_id":"conv-sub-parent-01","role":"coordinator","phase":"RUNNING","wake_mode":"working","killed":false,"model":"gemini-4-hydrogen"},
			"cdp-engine":{"conversation_id":"sub-worker-swarm-2","role":"worker","phase":"RUNNING","wake_mode":"mentions","killed":false,"model":"gemini-4-hydrogen-xhigh"}
		}
	}`
	if err := os.WriteFile(filepath.Join(swarmDir, "members.json"), []byte(swarmIdleJSON), 0o600); err != nil {
		t.Fatalf("write swarm idle json: %v", err)
	}

	rawIdle, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+parentConv+`"}`)
	if err != nil {
		t.Fatalf("get_metrics idle subagents: %v", err)
	}
	var mIdle model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawIdle), &mIdle); err != nil {
		t.Fatalf("unmarshal mIdle: %v", err)
	}
	if mIdle.Subagents != nil {
		t.Fatalf("expected nil Subagents when zero active despite SUBAGENT_STATE_ALIVE/mentions/orphan pending row, got %+v", mIdle.Subagents)
	}
	if mIdle.Performance == nil || mIdle.Performance.LogID != "p-turn-1" || mIdle.Performance.Status != "ok" {
		t.Fatalf("expected parent performance row intact, got %+v", mIdle.Performance)
	}

	// 3. 将 Swarm cdp-engine 切换为 working + 在 InFlightRegistry 注册一个活跃子代理工具调用
	swarmWorkingJSON := strings.Replace(swarmIdleJSON, `"wake_mode":"mentions"`, `"wake_mode":"working"`, 1)
	if err := os.WriteFile(filepath.Join(swarmDir, "members.json"), []byte(swarmWorkingJSON), 0o600); err != nil {
		t.Fatalf("write swarm working json: %v", err)
	}

	drainHUDPushChan(svc.hud.PushCh())
	reg := proxySrv.GetInFlightRegistry()
	subReqID := reg.RegisterSessionWithParams(inflight.RegisterSessionParams{
		SessionID:  "sub-live-gateway-3",
		Host:       "app",
		ModelName:  "GPT-6.2-Astra (Max)",
		IsSubagent: true,
		Attribution: model.SessionAttribution{
			RequestedModelID: "byok-gpt-6-2-astra-ed9e8edc-max",
			RuntimeModelID:   "MODEL_PLACEHOLDER_M995",
			UpstreamModelID:  "provider/actual-target",
			ProviderName:     "Magpie",
		},
	})
	reg.SetLiveAction(subReqID, "tool_call", "replace_file_content", "/repo/pkg/service/host_cdp_rpc.go", false)
	reg.RecordChunk(subReqID, 240, true, 180)
	reg.RecordChunk(subReqID, 160, false, 1000)

	// notifyInFlightHUD 对子代理变化必须唤醒父会话推送
	hud.NotifyInFlightHUD(svc.hudDeps(), reg.GetActiveSessions())
	if !waitForHUDPush(svc.hud.PushCh(), parentConv, 500*time.Millisecond) {
		t.Fatalf("expected in-flight subagent activity to enqueue parent HUD push %q", parentConv)
	}

	rawLive, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+parentConv+`"}`)
	if err != nil {
		t.Fatalf("get_metrics live subagents: %v", err)
	}
	var mLive model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawLive), &mLive); err != nil {
		t.Fatalf("unmarshal mLive: %v", err)
	}
	if mLive.Subagents == nil || mLive.Subagents.TotalCount != 2 || mLive.Subagents.ActiveCount != 2 || mLive.Subagents.DoneCount != 0 || len(mLive.Subagents.Items) != 2 {
		t.Fatalf("expected strictly 2 active subagents (1 gateway + 1 swarm working) with finished ones excluded, got %+v", mLive.Subagents)
	}
	if mLive.Subagents.TotalTokens != 400 {
		t.Fatalf("expected active-only Subagents.TotalTokens=400, got %d", mLive.Subagents.TotalTokens)
	}
	if mLive.Performance == nil || mLive.Performance.SessionTotalTokens != 4390+400 ||
		mLive.Performance.SessionInputTokens != 2920 || mLive.Performance.SessionCacheReadTokens != 1000 ||
		mLive.Performance.SessionOutputTokens != 470+400 {
		t.Fatalf("expected parent SessionTotalTokens (4390+400) & breakdown (in=2920, cr=1000, out=870), got %+v", mLive.Performance)
	}
	byID := make(map[string]model.ComposerHUDSubagentItem, len(mLive.Subagents.Items))
	for _, item := range mLive.Subagents.Items {
		byID[item.ID] = item
		if item.ID == "conv-sub-parent-01" || item.ID == "aux-title-session" {
			t.Fatalf("unexpected coordinator or aux task in subagent items: %+v", item)
		}
	}
	if got := byID["sub-live-gateway-3"]; got.Status != "streaming" || got.ActionLabel != "编辑文件" || got.ActionTarget != "/repo/pkg/service/host_cdp_rpc.go" || got.TokensPerSecond == nil || *got.TokensPerSecond <= 0 {
		t.Fatalf("unexpected live gateway subagent item: %+v", got)
	}
	if got := byID["sub-worker-swarm-2"]; got.Status != "streaming" || got.Role != "cdp-engine" || got.SourceKind != "swarm" {
		t.Fatalf("unexpected swarm working item: %+v", got)
	}
	if got := byID["sub-live-gateway-3"]; got.DisplayModel != "GPT-6.2-Astra (Max)" || got.RequestedModelID != "byok-gpt-6-2-astra-ed9e8edc-max" || got.UpstreamModelID != "provider/actual-target" || got.ResponseModelID != "" {
		t.Fatalf("unexpected live child model evidence: %+v", got)
	}
	if got := byID["sub-worker-swarm-2"]; got.DisplayModel != "Child Model (Low)" || got.RequestedModelID != "child-choice" || got.UpstreamModelID != "sent-child" || got.ResponseModelID != "reported-child" {
		t.Fatalf("unexpected historical child model evidence: %+v", got)
	}
	if _, hasDone := byID["sub-research-alive-1"]; hasDone {
		t.Fatalf("expected finished subagent sub-research-alive-1 to be excluded, got %+v", byID["sub-research-alive-1"])
	}

	// 4. 完成子代理 + 通知活动日志落库，均应唤醒父会话并恢复空闲计数
	drainHUDPushChan(svc.hud.PushCh())
	reg.CompleteSession(subReqID, 400, 2200)
	hud.NotifyInFlightHUD(svc.hudDeps(), reg.GetActiveSessions())
	if !waitForHUDPush(svc.hud.PushCh(), parentConv, 500*time.Millisecond) {
		t.Fatalf("expected completing subagent to enqueue parent HUD push %q", parentConv)
	}

	subSessionID := "sub-live-gateway-3"
	extraSub := `{"parent_session_id":"conv-sub-parent-01"}`
	NotifyActivityLogged(svc, &model.ActivityLog{
		ID:                "sub-log-done",
		SessionID:         &subSessionID,
		IsSubagent:        true,
		StatusCode:        200,
		ExtraMetadataJSON: &extraSub,
	})
	pushesAfterLog := drainHUDPushChan(svc.hud.PushCh())
	if len(pushesAfterLog) == 0 || pushesAfterLog[0] != parentConv {
		t.Fatalf("expected notifyActivityLogged for subagent to enqueue %q, got %v", parentConv, pushesAfterLog)
	}

	// 5. 主会话自身历史轮次/在途请求误标 is_subagent=1（无 parent_session_id）时，绝不丢弃其网关流水与实时运行态
	const compactedRootConv = "conv-compacted-root-99"
	if _, err := db.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			input_tokens, output_tokens, cache_read_tokens,
			model_id, is_official_passthrough, session_id, is_subagent,
			routed_account_email, routing_strategy, compression_state, extra_metadata_json
		) VALUES (
			'compacted-turn-1', ?, 'POST', '/v1/generateContent', 200, 1400,
			4200, 210, 20000, 'gemini-4-hydrogen-xhigh', 1, ?, 1,
			'acc@example.com', 'STICKY_SESSION', 'compressed', '{"cost_usd":0.015}'
		)
	`, time.Now().UnixMilli(), compactedRootConv); err != nil {
		t.Fatalf("insert misclassified root row: %v", err)
	}
	rawCompRoot, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+compactedRootConv+`"}`)
	if err != nil {
		t.Fatalf("get_metrics compacted root: %v", err)
	}
	var mCompRoot model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawCompRoot), &mCompRoot); err != nil {
		t.Fatalf("unmarshal mCompRoot: %v", err)
	}
	if mCompRoot.SourceKind != "gateway" || mCompRoot.Performance == nil || mCompRoot.Performance.LogID != "compacted-turn-1" || mCompRoot.Routing == nil || mCompRoot.Routing.AccountEmail != "acc@example.com" {
		t.Fatalf("expected misclassified unparented root session to preserve gateway telemetry, got %+v", mCompRoot)
	}

	drainHUDPushChan(svc.hud.PushCh())
	rootInFlightID := reg.RegisterSessionWithParams(inflight.RegisterSessionParams{
		SessionID:  compactedRootConv,
		Host:       "app",
		Email:      "acc@example.com",
		ModelName:  "gemini-4-hydrogen",
		IsSubagent: true,
		IsOfficial: true,
		AccountID:  "acc-1",
	})
	reg.SetLiveAction(rootInFlightID, "tool_call", "run_command", "go test", false)
	hud.NotifyInFlightHUD(svc.hudDeps(), reg.GetActiveSessions())
	if !waitForHUDPush(svc.hud.PushCh(), compactedRootConv, 500*time.Millisecond) {
		t.Fatalf("expected unparented in-flight session marked is_subagent=true to still push to %q", compactedRootConv)
	}
	rawRootLive, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+compactedRootConv+`"}`)
	if err != nil {
		t.Fatalf("get_metrics compacted root live: %v", err)
	}
	var mRootLive model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawRootLive), &mRootLive); err != nil {
		t.Fatalf("unmarshal mRootLive: %v", err)
	}
	if mRootLive.Performance == nil || mRootLive.Performance.Status != "streaming" || mRootLive.Performance.ActionLabel != "执行命令" {
		t.Fatalf("expected unparented in-flight session to show streaming/执行命令 instead of 空闲中, got %+v", mRootLive.Performance)
	}
	reg.CompleteSession(rootInFlightID, 0)

	// 6. 本地命令执行期间（无 HTTP 流在途，但 conversations/<id>.db steps 尾部 status=2 运行中）：
	//    HUD 与 Studio Overview 均须识别为“执行命令”活跃态，且不触发额外配额轮询；步骤完成后立即恢复空闲。
	parentDBPath := filepath.Join(paths.SharedRuntimeDir(), "conversations", parentConv+".db")
	if err := os.MkdirAll(filepath.Dir(parentDBPath), 0o755); err != nil {
		t.Fatalf("mkdir conversations dir: %v", err)
	}
	parentSQLDB, err := sqliteutil.Open(parentDBPath, sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatalf("open parent session db: %v", err)
	}
	defer parentSQLDB.Close()
	// 结束请求会异步触发拓扑读取。一次提交整张会话表和首个运行步骤，避免读到半初始化状态。
	tx, err := parentSQLDB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, stmt := range []string{
		`CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER NOT NULL DEFAULT 0, status INTEGER NOT NULL DEFAULT 0, metadata BLOB)`,
		`CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB, size INTEGER NOT NULL DEFAULT 0)`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			t.Fatalf("init parent session db schema: %v", err)
		}
	}

	stepStartMs := time.Now().UnixMilli() - 1200
	var tsProto []byte
	tsProto = appendProtoVarintField(tsProto, 1, uint64(stepStartMs/1000))
	tsProto = appendProtoVarintField(tsProto, 2, uint64((stepStartMs%1000)*1_000_000))
	var toolProto []byte
	toolProto = appendProtoBytesField(toolProto, 1, []byte("call_local_cmd_1"))
	toolProto = appendProtoBytesField(toolProto, 2, []byte("run_command"))
	toolProto = appendProtoBytesField(toolProto, 3, []byte(`{"CommandLine":"go test ./..."}`))
	var stepMeta []byte
	stepMeta = appendProtoBytesField(stepMeta, 1, tsProto)
	stepMeta = appendProtoBytesField(stepMeta, 4, toolProto)
	stepMeta = appendProtoBytesField(stepMeta, 32, tsProto)

	if _, err := tx.Exec(`INSERT INTO steps (idx, step_type, status, metadata) VALUES (1, 14, 3, NULL), (2, 15, 3, NULL), (3, 132, 2, ?)`, stepMeta); err != nil {
		t.Fatalf("insert running command step: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit running command fixture: %v", err)
	}
	svc.hud.InvalidateLocalStepCandidates()

	ovLive, err := svc.GetOverviewData()
	if err != nil {
		t.Fatalf("GetOverviewData during local command: %v", err)
	}
	foundLocalTopo := false
	for _, ts := range ovLive.TopologySessions {
		if ts.SessionID == parentConv && ts.ActionKind == "local_tool" && ts.ToolCallName == "run_command" {
			foundLocalTopo = true
			break
		}
	}
	if !foundLocalTopo || ovLive.ActiveChannelsCount < 1 {
		t.Fatalf("expected Overview TopologySessions to include local running command for %s, got %+v (activeReqs=%d)", parentConv, ovLive.TopologySessions, ovLive.ActiveChannelsCount)
	}
	if quotaAccs := inflight.SessionActivity(ovLive.TopologySessions).IDs(svc.accountStore.AccountsSnapshotReadOnly()); len(quotaAccs) != 0 {
		t.Fatalf("expected local_tool sessions not to trigger quota polling accounts, got %+v", quotaAccs)
	}

	rawLocalHUD, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+parentConv+`"}`)
	if err != nil {
		t.Fatalf("get_metrics during local command: %v", err)
	}
	var mLocalHUD model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawLocalHUD), &mLocalHUD); err != nil {
		t.Fatalf("unmarshal mLocalHUD: %v", err)
	}
	if mLocalHUD.Performance == nil || mLocalHUD.Performance.Status != "streaming" || mLocalHUD.Performance.ActionLabel != "执行命令" || mLocalHUD.SourceLabel != "执行命令" {
		t.Fatalf("expected HUD to display streaming/执行命令 during local command step, got %+v / %+v", mLocalHUD, mLocalHUD.Performance)
	}
	if mLocalHUD.Performance.InputTokens == nil || *mLocalHUD.Performance.InputTokens != 2000 || mLocalHUD.Performance.OutputTokens == nil || *mLocalHUD.Performance.OutputTokens != 300 {
		t.Fatalf("expected HUD to preserve committed turn tokens during local command step, got %+v", mLocalHUD.Performance)
	}

	// 命令步骤变为 status=3 (DONE) 后，Overview 与 HUD 均立即回归空闲态
	if _, err := parentSQLDB.Exec(`UPDATE steps SET status = 3 WHERE idx = 3`); err != nil {
		t.Fatalf("complete running command step: %v", err)
	}
	// 更新文件 mtime 触发签名刷新
	nowTouch := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(parentDBPath, nowTouch, nowTouch)

	rawAfterCmd, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+parentConv+`"}`)
	if err != nil {
		t.Fatalf("get_metrics after local command done: %v", err)
	}
	var mAfterCmd model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawAfterCmd), &mAfterCmd); err != nil {
		t.Fatalf("unmarshal mAfterCmd: %v", err)
	}
	if mAfterCmd.Performance == nil || mAfterCmd.Performance.Status != "ok" || mAfterCmd.SourceLabel != "网关实时" {
		t.Fatalf("expected HUD to return to idle ok/网关实时 after local command completes, got %+v / %+v", mAfterCmd, mAfterCmd.Performance)
	}
}

func TestSessionAndHUDStepCountUnified(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	runtimeDir := paths.SharedRuntimeDir()
	svc.sessionRootsOverride = []session.Root{{
		SourceType: model.SessionSourceStandaloneApp,
		RootDir:    runtimeDir,
	}}

	const convID = "12345678-1234-4234-8234-123456789012"
	sessionDBPath := filepath.Join(runtimeDir, "conversations", convID+".db")
	blobs := make([][]byte, 6)
	for i := range blobs {
		blobs[i] = encodeTestGenMetadataBlob("gemini-4-hydrogen", 1200, 0, 180, 0, 100)
	}
	createTestSessionDB(t, sessionDBPath, blobs, 3)

	// 追加非用户输入内部步骤（step_type=15 模型生成、132 工具执行），验证不会污染步数口径
	sessDB, err := sqliteutil.Open(sessionDBPath, sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatalf("open session db for internal steps: %v", err)
	}
	for i := 3; i < 23; i++ {
		stType := 15
		if i%2 == 0 {
			stType = 132
		}
		if _, err := sessDB.Exec(`INSERT INTO steps (idx, step_type) VALUES (?, ?)`, i, stType); err != nil {
			sessDB.Close()
			t.Fatalf("insert internal step %d: %v", i, err)
		}
	}
	sessDB.Close()

	// 写入膨胀的宿主摘要步数（420 步），网关只补抓其中 2 条主请求（验证会话列表与 HUD 均能补齐 .db 的 6 次模型调用）
	sumDB, err := sqliteutil.Open(filepath.Join(runtimeDir, "conversation_summaries.db"), sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatalf("open conversation_summaries.db: %v", err)
	}
	if _, err := sumDB.Exec(`CREATE TABLE conversation_summaries (conversation_id TEXT, title TEXT, preview TEXT, step_count INTEGER, last_modified_time TEXT, workspace_uris TEXT, source TEXT);
		INSERT INTO conversation_summaries VALUES (?, 'Unified Steps Test', '', 420, '2026-11-14T08:00:00Z', '["file:///tmp/ws"]', 'antigravity')`, convID); err != nil {
		sumDB.Close()
		t.Fatalf("insert summary row: %v", err)
	}
	sumDB.Close()

	actDB := svc.activityStore.DB()
	nowMs := time.Now().UnixMilli()
	for i := 0; i < 2; i++ {
		if _, err := actDB.Exec(`
			INSERT INTO activity_logs (
				id, timestamp, method, path, status_code, duration_ms,
				input_tokens, output_tokens, cache_read_tokens,
				model_id, is_official_passthrough, session_id, is_subagent
			) VALUES (?, ?, 'POST', '/v1/generateContent', 200, 1200, 1200, 180, 0, 'gemini-4-hydrogen', 1, ?, 0)
		`, fmtID("req", i), nowMs+int64(i), convID); err != nil {
			t.Fatalf("insert activity_logs row %d: %v", i, err)
		}
	}

	items, err := svc.GetSessions(model.SessionFilter{SortOrder: model.SessionSortOrderRecent})
	if err != nil || len(items) != 1 {
		t.Fatalf("GetSessions = %+v, %v", items, err)
	}
	if items[0].StepCount != 3 || items[0].ModelCallCount != 6 {
		t.Fatalf("expected Sessions list StepCount=3 & ModelCallCount=6, got step=%d calls=%d", items[0].StepCount, items[0].ModelCallCount)
	}

	rawHUD, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convID+`"}`)
	if err != nil {
		t.Fatalf("get_metrics unified steps: %v", err)
	}
	var mHUD model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawHUD), &mHUD); err != nil {
		t.Fatalf("unmarshal mHUD: %v", err)
	}
	if mHUD.Context == nil || mHUD.Context.StepsCount != 3 {
		t.Fatalf("expected HUD Context.StepsCount=3, got %+v", mHUD.Context)
	}
	if mHUD.Performance == nil || mHUD.Performance.SessionStepsCount != 3 || mHUD.Performance.SessionRequestCount != 6 {
		t.Fatalf("expected HUD SessionStepsCount=3 & SessionRequestCount=6, got %+v", mHUD.Performance)
	}
}

func fmtID(prefix string, i int) string {
	return prefix + "-" + string(rune('a'+i))
}

func makeStepMetadataProto(createdMs int64, toolName string) []byte {
	var meta []byte
	if createdMs > 0 {
		var tsProto []byte
		tsProto = appendProtoVarintField(tsProto, 1, uint64(createdMs/1000))
		tsProto = appendProtoVarintField(tsProto, 2, uint64((createdMs%1000)*1_000_000))
		meta = appendProtoBytesField(meta, 1, tsProto)
	}
	if toolName != "" {
		var toolProto []byte
		toolProto = appendProtoBytesField(toolProto, 1, []byte("call_"+toolName))
		toolProto = appendProtoBytesField(toolProto, 2, []byte(toolName))
		toolProto = appendProtoBytesField(toolProto, 3, []byte(`{"TargetFile":"/repo/ui.tsx"}`))
		meta = appendProtoBytesField(meta, 4, toolProto)
	}
	return meta
}

func TestStudioOverviewIgnoresUnproxiedSessions(t *testing.T) {
	baseSvc, paths := newTestStudioServiceForCDP(t)
	proxySrv := proxy.NewServer(baseSvc.configStore, baseSvc.accountStore, baseSvc.activityStore, baseSvc.accountPool, baseSvc.pricing.Catalog, nil)
	t.Cleanup(func() {
		_ = proxySrv.Stop()
	})
	svc := NewStudioServiceWithDependencies(
		baseSvc.configStore,
		baseSvc.accountStore,
		baseSvc.activityStore,
		baseSvc.accountPool,
		proxySrv,
		StudioServiceDependencies{
			Paths:          paths,
			EventBus:       baseSvc.eventBus,
			PricingCatalog: baseSvc.pricing.Catalog,
		},
	)
	isolateTestHostProcesses(svc.hostManager)
	t.Cleanup(func() { CloseStudioService(svc) })

	convDir := filepath.Join(paths.SharedRuntimeDir(), "conversations")
	if err := os.MkdirAll(convDir, 0o755); err != nil {
		t.Fatalf("mkdir conversations dir: %v", err)
	}
	createStepsDB := func(convID string, rows []struct {
		idx      int
		stepType int
		status   int
		meta     []byte
	}) {
		t.Helper()
		dbPath := filepath.Join(convDir, convID+".db")
		db, err := sqliteutil.Open(dbPath, sqliteutil.WriteTimeout)
		if err != nil {
			t.Fatalf("open db %s: %v", convID, err)
		}
		defer db.Close()
		for _, stmt := range []string{
			`CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER NOT NULL DEFAULT 0, status INTEGER NOT NULL DEFAULT 0, metadata BLOB)`,
			`CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB, size INTEGER NOT NULL DEFAULT 0)`,
		} {
			if _, err := db.Exec(stmt); err != nil {
				t.Fatalf("init db schema %s: %v", convID, err)
			}
		}
		for _, r := range rows {
			if _, err := db.Exec(`INSERT INTO steps (idx, step_type, status, metadata) VALUES (?, ?, ?, ?)`, r.idx, r.stepType, r.status, r.meta); err != nil {
				t.Fatalf("insert step %s/%d: %v", convID, r.idx, err)
			}
		}
	}

	nowMs := time.Now().UnixMilli()
	actDB := svc.activityStore.DB()

	// 1. 从未走过网关的直连会话，Studio Overview 不得有任何活跃响应
	const pureDirectConv = "11111111-1111-4111-8111-111111111111"
	createStepsDB(pureDirectConv, []struct {
		idx      int
		stepType int
		status   int
		meta     []byte
	}{
		{1, 14, 3, makeStepMetadataProto(nowMs-5000, "")},
		{2, 15, 3, makeStepMetadataProto(nowMs-4000, "")},
		{3, 132, 2, makeStepMetadataProto(nowMs-1000, "edit_file")},
	})

	// 2. 老 200 请求后接了一个新的绕过网关的模型轮次（step_type=15 在老网关请求结束后才发起）
	const bypassedTurnConv = "22222222-2222-4222-8222-222222222222"
	if _, err := actDB.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			model_id, is_official_passthrough, session_id, is_subagent, client_source
		) VALUES ('gw-old-200', ?, 'POST', '/v1/generateContent', 200, 1500, 'gemini-4-argon-high', 1, ?, 0, 'antigravity_app')
	`, nowMs-60000, bypassedTurnConv); err != nil {
		t.Fatalf("insert gw-old-200: %v", err)
	}
	createStepsDB(bypassedTurnConv, []struct {
		idx      int
		stepType int
		status   int
		meta     []byte
	}{
		{1, 15, 3, makeStepMetadataProto(nowMs-60000, "")},
		{2, 15, 3, makeStepMetadataProto(nowMs-2000, "")},
		{3, 132, 2, makeStepMetadataProto(nowMs-500, "edit_file")},
	})

	// 3. 老 200 请求之后最新一条网关记录为 429 限流失败，不得跨越失败记录沿用老 200
	const failedAfterConv = "33333333-3333-4333-8333-333333333333"
	if _, err := actDB.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			model_id, is_official_passthrough, session_id, is_subagent, client_source
		) VALUES
		('gw-earlier-200', ?, 'POST', '/v1/generateContent', 200, 1000, 'gemini-4-argon-high', 1, ?, 0, 'antigravity_app'),
		('gw-latest-429', ?, 'POST', '/v1/generateContent', 429, 20, 'gemini-4-argon-high', 1, ?, 0, 'antigravity_app')
	`, nowMs-60000, failedAfterConv, nowMs-5000, failedAfterConv); err != nil {
		t.Fatalf("insert failedAfterConv logs: %v", err)
	}
	createStepsDB(failedAfterConv, []struct {
		idx      int
		stepType int
		status   int
		meta     []byte
	}{
		{1, 15, 3, nil},
		{2, 132, 2, makeStepMetadataProto(nowMs-500, "edit_file")},
	})

	// 4. 当前未进 InFlightRegistry 的 step_type=15（模型思考）表明走直连，不得在 Overview 冒出
	const unproxiedThinkingConv = "44444444-4444-4444-8444-444444444444"
	if _, err := actDB.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			model_id, is_official_passthrough, session_id, is_subagent, client_source
		) VALUES ('gw-prev-200', ?, 'POST', '/v1/generateContent', 200, 1000, 'gemini-4-argon-high', 1, ?, 0, 'antigravity_app')
	`, nowMs-10000, unproxiedThinkingConv); err != nil {
		t.Fatalf("insert gw-prev-200: %v", err)
	}
	createStepsDB(unproxiedThinkingConv, []struct {
		idx      int
		stepType int
		status   int
		meta     []byte
	}{
		{1, 15, 2, makeStepMetadataProto(nowMs-1000, "")},
	})

	svc.hud.InvalidateLocalStepCandidates()
	ov, err := svc.GetOverviewData()
	if err != nil {
		t.Fatalf("GetOverviewData: %v", err)
	}
	if len(ov.TopologySessions) != 0 || ov.ActiveChannelsCount != 0 {
		t.Fatalf("expected zero Studio UI active sessions for unproxied activity, got count=%d sessions=%+v", ov.ActiveChannelsCount, ov.TopologySessions)
	}

	// 5. 合法走代理的续跑工具在 Host 为 MANAGED 时可显示；Host 切回 DIRECT（断开）后立即消失
	const managedConv = "55555555-5555-4555-8555-555555555555"
	if _, err := actDB.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			model_id, is_official_passthrough, session_id, is_subagent, client_source
		) VALUES ('gw-managed-200', ?, 'POST', '/v1/generateContent', 200, 1200, 'gemini-4-hydrogen', 1, ?, 0, 'antigravity_app')
	`, nowMs-3000, managedConv); err != nil {
		t.Fatalf("insert gw-managed-200: %v", err)
	}
	createStepsDB(managedConv, []struct {
		idx      int
		stepType int
		status   int
		meta     []byte
	}{
		{1, 15, 3, makeStepMetadataProto(nowMs-3050, "")},
		{2, 132, 2, makeStepMetadataProto(nowMs-1000, "edit_file")},
	})

	svc.hud.MarkHostIntegrationState(model.HostTypeApp, model.IntegrationManaged, svc.proxyServer, svc.cdpManager)
	ovManaged, err := svc.GetOverviewData()
	if err != nil {
		t.Fatalf("GetOverviewData managed: %v", err)
	}
	if len(ovManaged.TopologySessions) != 1 || ovManaged.TopologySessions[0].SessionID != managedConv {
		t.Fatalf("expected managed proxied follow-up tool session %s, got %+v", managedConv, ovManaged.TopologySessions)
	}

	svc.hud.MarkHostIntegrationState(model.HostTypeApp, model.IntegrationDirect, svc.proxyServer, svc.cdpManager)
	ovDirect, err := svc.GetOverviewData()
	if err != nil {
		t.Fatalf("GetOverviewData direct: %v", err)
	}
	if len(ovDirect.TopologySessions) != 0 || ovDirect.ActiveChannelsCount != 0 {
		t.Fatalf("expected Overview to clear immediately once host returns to DIRECT, got count=%d sessions=%+v", ovDirect.ActiveChannelsCount, ovDirect.TopologySessions)
	}
}

func TestComposerHUDLocalizationAndHotLanguageSwitch(t *testing.T) {
	baseSvc, paths := newTestStudioServiceForCDP(t)
	proxySrv := proxy.NewServer(baseSvc.configStore, baseSvc.accountStore, baseSvc.activityStore, baseSvc.accountPool, baseSvc.pricing.Catalog, nil)
	t.Cleanup(func() {
		_ = proxySrv.Stop()
	})
	svc := NewStudioServiceWithDependencies(
		baseSvc.configStore,
		baseSvc.accountStore,
		baseSvc.activityStore,
		baseSvc.accountPool,
		proxySrv,
		StudioServiceDependencies{
			Paths:          paths,
			EventBus:       baseSvc.eventBus,
			PricingCatalog: baseSvc.pricing.Catalog,
		},
	)
	isolateTestHostProcesses(svc.hostManager)
	t.Cleanup(func() { CloseStudioService(svc) })

	// 1. 切换语言至 en-US 应触发 HUD 热刷新信标并更新注入语言
	drainHUDPushChan(svc.hud.PushCh())
	if err := svc.UpdateLanguage("en-US"); err != nil {
		t.Fatalf("UpdateLanguage(en-US): %v", err)
	}
	select {
	case pushed := <-svc.hud.PushCh():
		if pushed != "" {
			t.Fatalf("expected empty convID config refresh push on language switch, got %q", pushed)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected UpdateLanguage(en-US) to enqueue HUD refresh push")
	}

	// 2. 空会话应返回 en-US 与 New Chat
	rawEmpty, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":""}`)
	if err != nil {
		t.Fatalf("get_metrics empty: %v", err)
	}
	var mEmpty model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawEmpty), &mEmpty); err != nil {
		t.Fatalf("unmarshal mEmpty: %v", err)
	}
	if mEmpty.Language != "en-US" || mEmpty.SourceLabel != "New Chat" {
		t.Fatalf("expected en-US / New Chat for empty conversation, got %+v", mEmpty)
	}

	// 3. 网关记录（429 + FAILOVER_RELAY）应返回英文来源、策略与错误提示
	const convID = "99999999-9999-4999-8999-999999999999"
	db := svc.activityStore.DB()
	if _, err := db.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			model_id, is_official_passthrough, routed_account_email, routing_strategy,
			is_relayed, session_id, extra_metadata_json
		) VALUES (
			'en-429-1', 5000, 'POST', '/v1/generateContent', 429, 45,
			'gemini-4-hydrogen', 1, 'backup@example.com', 'FAILOVER_RELAY',
			1, ?, '{"decision_reason":"Primary unavailable; failover relayed to optimal backup account"}'
		)
	`, convID); err != nil {
		t.Fatalf("insert 429 activity log: %v", err)
	}

	raw429, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convID+`"}`)
	if err != nil {
		t.Fatalf("get_metrics 429: %v", err)
	}
	var m429 model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(raw429), &m429); err != nil {
		t.Fatalf("unmarshal m429: %v", err)
	}
	if m429.Language != "en-US" || m429.SourceLabel != "Gateway Live" {
		t.Fatalf("expected en-US / Gateway Live, got %+v", m429)
	}
	if m429.Performance == nil || m429.Performance.ErrorHint != "Rate limited (429)" {
		t.Fatalf("expected English ErrorHint 'Rate limited (429)', got %+v", m429.Performance)
	}
	if m429.Routing == nil || m429.Routing.StrategyLabel != "Failover" || !strings.Contains(m429.Routing.DecisionReason, "Primary unavailable, failed over to") {
		t.Fatalf("expected English routing labels, got %+v", m429.Routing)
	}

	// 4. 在途工具调用应返回英文动作标签
	reg := svc.proxyServer.GetInFlightRegistry()
	reqID := reg.RegisterSessionWithParams(inflight.RegisterSessionParams{
		SessionID:  convID,
		Host:       "app",
		Email:      "acc@example.com",
		ModelName:  "gemini-4-hydrogen",
		IsSubagent: true,
		AccountID:  "acc-1",
	})
	reg.SetLiveAction(reqID, "tool_call", "run_command", "go test", false)
	rawLive, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convID+`"}`)
	if err != nil {
		t.Fatalf("get_metrics live: %v", err)
	}
	var mLive model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawLive), &mLive); err != nil {
		t.Fatalf("unmarshal mLive: %v", err)
	}
	if mLive.Performance == nil || mLive.Performance.ActionLabel != "Run Command" || mLive.SourceLabel != "Run Command" {
		t.Fatalf("expected English ActionLabel 'Run Command', got %+v / %+v", mLive.SourceLabel, mLive.Performance)
	}
	reg.CompleteSession(reqID, 0)

	// 5. Bridge 非法会话 ID 错误及空提示词错误应返回英文
	if _, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"../bad"}`); err == nil || !strings.Contains(err.Error(), "Invalid conversation ID") {
		t.Fatalf("expected English invalid conversation error, got %v", err)
	}
	if _, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"optimize_prompt","text":"   "}`); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("expected English empty prompt error, got %v", err)
	}

	// 6. 通过 SaveConfig 切回 zh-CN 同样应入队热刷新信标并恢复中文输出
	drainHUDPushChan(svc.hud.PushCh())
	cfg := svc.GetConfig()
	cfg.Language = "zh-CN"
	if err := svc.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig(zh-CN): %v", err)
	}
	if !waitForHUDPush(svc.hud.PushCh(), "", 500*time.Millisecond) {
		t.Fatal("expected SaveConfig language change to enqueue HUD refresh push")
	}
	rawZh, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":""}`)
	if err != nil {
		t.Fatalf("get_metrics zh: %v", err)
	}
	var mZh model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawZh), &mZh); err != nil {
		t.Fatalf("unmarshal mZh: %v", err)
	}
	if mZh.Language != "zh-CN" || mZh.SourceLabel != "新会话" {
		t.Fatalf("expected zh-CN / 新会话 after SaveConfig, got %+v", mZh)
	}
}

func TestPromptOptimizeHostIsolationFeedbackAndThrottle(t *testing.T) {
	svc, _ := newTestStudioServiceForCDP(t)
	const selected = "gemini-3.8-flash-low"

	hostEmail := "ide-host@example.com"
	otherEmail := "backup-pool@example.com"
	excludedEmail := "excluded-pool@example.com"
	nowExp := time.Now().Add(time.Hour).UnixMilli()

	weeklyReset := time.Now().Add(48 * time.Hour).Unix()
	geminiFam := "gemini"
	for _, acc := range []model.AccountInfo{
		{ID: "acc-backup", Status: model.AccountStatusActive, IsActive: true, Profile: model.AccountProfile{Email: otherEmail}, Tokens: model.OAuthTokens{AccessToken: "tok-backup", ExpiryTimestamp: nowExp}},
		{ID: "acc-host", Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: hostEmail}, Tokens: model.OAuthTokens{AccessToken: "tok-host", ExpiryTimestamp: nowExp}},
		{ID: "acc-excluded", Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: excludedEmail}, Tokens: model.OAuthTokens{AccessToken: "tok-excluded", ExpiryTimestamp: nowExp}},
	} {
		if err := svc.accountStore.SaveAccount(acc); err != nil {
			t.Fatal(err)
		}
		if err := svc.accountStore.SaveQuotaSnapshot(acc.ID, model.AccountQuotaSnapshot{
			AccountID: acc.ID,
			Models: []model.ModelQuotaInfo{
				{ID: selected, Family: &geminiFam, Window: model.QuotaWindowWeekly, RemainingFraction: 0.9, Percentage: 90, ResetTimeEpochSeconds: &weeklyReset},
			},
			Groups: []model.QuotaGroup{{
				ID: "gemini", Family: "gemini",
				Buckets: []model.ModelQuotaInfo{
					{ID: "gemini-weekly", Family: &geminiFam, Window: model.QuotaWindowWeekly, RemainingFraction: 0.9, Percentage: 90, ResetTimeEpochSeconds: &weeklyReset},
					{ID: "gemini-5h", Family: &geminiFam, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.9, Percentage: 90, ResetTimeEpochSeconds: &weeklyReset},
				},
			}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{OptimizeModel: selected}); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var authSeen []string
	statusMode := http.StatusOK
	errPayload := `{"error":{"code":429,"message":"RESOURCE_EXHAUSTED"}}`
	blockCh := make(chan struct{})
	close(blockCh)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "loadCodeAssist") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-guard"}`)
			return
		}
		mu.Lock()
		ch := blockCh
		code := statusMode
		body := errPayload
		authSeen = append(authSeen, r.Header.Get("Authorization"))
		mu.Unlock()
		<-ch
		if code != http.StatusOK {
			if code == http.StatusTooManyRequests {
				w.Header().Set("Retry-After", "25")
			}
			w.WriteHeader(code)
			_, _ = io.WriteString(w, body)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"response":{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"已安全改写提示词。"}]}}]}}`)
	}))
	defer upstream.Close()

	takeAuths := func() []string {
		mu.Lock()
		defer mu.Unlock()
		out := authSeen
		authSeen = nil
		return out
	}

	ideCtx := assistance.WithHost(context.Background(), model.HostTypeIDE)

	// 1a. 关闭调度 + 宿主运行中但未登录账号 -> 直接报错，绝不偷用 acc-backup
	svc.optimizeGuard.Cooldown = -1
	svc.hostEnv().Observe([]model.HostDetailedStatus{{Type: model.HostTypeIDE, IsInstalled: true, IsRunning: true, Version: "1.0.0", ActiveEmail: nil}})
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "优化这段描述"}, upstream.URL); err == nil || !strings.Contains(err.Error(), "未登录") {
		t.Fatalf("expected signed-out host rejection when relay disabled, got %v", err)
	}
	if got := takeAuths(); len(got) != 0 {
		t.Fatalf("signed-out host leaked upstream request: %v", got)
	}

	// 1b. 关闭调度 + 宿主登录未录入邮箱 -> 直接报错，绝不偷用其他号
	unlistedEmail := "outsider@example.com"
	svc.hostEnv().Observe([]model.HostDetailedStatus{{Type: model.HostTypeIDE, IsInstalled: true, IsRunning: true, Version: "1.0.0", ActiveEmail: &unlistedEmail}})
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "优化这段描述"}, upstream.URL); err == nil || !strings.Contains(err.Error(), unlistedEmail) {
		t.Fatalf("expected unimported host email rejection, got %v", err)
	}
	if got := takeAuths(); len(got) != 0 {
		t.Fatalf("unimported host leaked upstream request: %v", got)
	}

	// 1c. 关闭调度 + 宿主登录 ide-host@example.com -> 即使 acc-backup 是全局 IsActive 也严格只用 acc-host
	svc.hostEnv().Observe([]model.HostDetailedStatus{{Type: model.HostTypeIDE, IsInstalled: true, IsRunning: true, Version: "1.0.0", ActiveEmail: &hostEmail}})
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "优化这段描述"}, upstream.URL); err != nil {
		t.Fatalf("expected host account optimize to succeed, got %v", err)
	}
	if got := takeAuths(); !slices.Equal(got, []string{"Bearer tok-host"}) {
		t.Fatalf("expected strict host token Bearer tok-host, got %v", got)
	}

	// 直通请求仍须记录失败，但不得给账号池留下冷却。
	mu.Lock()
	statusMode = http.StatusTooManyRequests
	mu.Unlock()
	_, _ = svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "直通请求限流"}, upstream.URL)
	if got := takeAuths(); !slices.Equal(got, []string{"Bearer tok-host"}) {
		t.Fatalf("直通限流不得跨号重试，实际请求 %d 次", len(got))
	}
	tracker := svc.accountPool.GetCooldownTracker()
	if tracker.IsCoolingDown("acc-host", "gemini") || tracker.IsCoolingDown("acc-host", "quota/gemini") {
		t.Fatal("关闭调度时的限流写入了账号池")
	}
	mu.Lock()
	statusMode = http.StatusOK
	mu.Unlock()

	// 2a. 开启调度 + 首选宿主号 Token 过期但有 RefreshToken -> 优先续期宿主号而非因备用号未过期静默切号
	if err := svc.configStore.Update(func(c *model.AppConfig) error {
		c.AccountPoolRelayConfig.Enabled = true
		c.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"acc-excluded"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.accountStore.SaveAccount(model.AccountInfo{
		ID: "acc-host", Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: hostEmail},
		Tokens: model.OAuthTokens{AccessToken: "expired-host", RefreshToken: "refresh-host", ExpiryTimestamp: 1},
	}); err != nil {
		t.Fatal(err)
	}
	origTransport := svc.clientRegistry.GetAPIClient(&model.AccountInfo{ID: "acc-host"}).Transport
	svc.clientRegistry.GetAPIClient(&model.AccountInfo{ID: "acc-host"}).Transport = serviceRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() == auth.GoogleTokenURL {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"access_token":"tok-host-renewed","expires_in":3600}`)),
				Request:    req,
			}, nil
		}
		if origTransport != nil {
			return origTransport.RoundTrip(req)
		}
		return http.DefaultTransport.RoundTrip(req)
	})
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "测试宿主号优先续期"}, upstream.URL); err != nil {
		t.Fatalf("expected host refresh to succeed: %v", err)
	}
	if got := takeAuths(); !slices.Equal(got, []string{"Bearer tok-host-renewed"}) {
		t.Fatalf("expected renewed host token instead of silent backup switch, got %v", got)
	}

	// 2b. 上游 429 与 403(ToS) 回写账号池冷却，且开启调度下自动跳过冷却与排除账号
	mu.Lock()
	statusMode = http.StatusTooManyRequests
	mu.Unlock()
	_, _ = svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "触发429冷却"}, upstream.URL)
	_ = takeAuths()
	if !svc.accountPool.GetCooldownTracker().IsCoolingDown("acc-host", "gemini") && !svc.accountPool.GetCooldownTracker().IsCoolingDown("acc-host", "quota/gemini") {
		t.Fatal("expected acc-host to enter pool cooldown after 429")
	}

	mu.Lock()
	statusMode = http.StatusForbidden
	errPayload = `{"error":{"code":403,"status":"PERMISSION_DENIED","message":"tos_denied"}}`
	mu.Unlock()
	// 此时 acc-host 已冷却、acc-excluded 已排除，唯一可用的是 acc-backup；让 acc-backup 触发 403 ToS 封禁冷却
	_, _ = svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "触发403冷却"}, upstream.URL)
	if got := takeAuths(); !slices.Equal(got, []string{"Bearer tok-backup"}) {
		t.Fatalf("expected fallback to non-excluded acc-backup while acc-host cooled down, got %v", got)
	}
	if !svc.accountPool.GetCooldownTracker().IsCoolingDown("acc-backup") {
		t.Fatal("expected acc-backup to enter forbidden cooldown after 403 tos_denied")
	}

	// 全部候选均被排除或冷却时，不得向已封禁/已排除账号发包
	mu.Lock()
	statusMode = http.StatusOK
	mu.Unlock()
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "池耗尽检查"}, upstream.URL); err == nil {
		t.Fatal("expected error when all accounts are excluded or cooling down")
	}
	if got := takeAuths(); len(got) != 0 {
		t.Fatalf("excluded/cooling-down accounts must not be called: %v", got)
	}
	svc.accountPool.ClearCooldown("acc-host")
	svc.accountPool.ClearCooldown("acc-backup")

	// 2c. 跨族隔离：Claude 冷却不得误杀 Gemini 辅助请求
	svc.accountPool.MarkCooldown("acc-host", 5*time.Minute, "claude")
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "Claude 冷却不应影响 Gemini 优化"}, upstream.URL); err != nil {
		t.Fatalf("claude cooldown must not block gemini prompt optimization: %v", err)
	}
	if got := takeAuths(); !slices.Equal(got, []string{"Bearer tok-host-renewed"}) {
		t.Fatalf("expected gemini optimize to stay on acc-host during claude cooldown, got %v", got)
	}
	svc.accountPool.ClearCooldown("acc-host")

	// 2d. 调度策略对齐（RESET_FIRST）与同会话衍生跟随：
	// - 无 ConversationID（新会话首轮前）严格按 RESET_FIRST 选周重置最早的 acc-backup，不再私自回退 IDE 宿主号；
	// - 已有会话主请求在 acc-host（Claude 组）时，同会话的 Gemini 提示词优化跟随主会话账号 acc-host；
	// - 主会话账号的 Gemini 组不可用时，安全降级到合格的 acc-backup。
	earlierReset := time.Now().Add(6 * time.Hour).Unix()
	laterReset := time.Now().Add(72 * time.Hour).Unix()
	claudeFam := "claude"
	saveDualSnapshot := func(id string, claudeReset, geminiReset int64) {
		t.Helper()
		if err := svc.accountStore.SaveQuotaSnapshot(id, model.AccountQuotaSnapshot{
			AccountID: id,
			Models: []model.ModelQuotaInfo{
				{ID: "claude-sonnet-4", Family: &claudeFam, Window: model.QuotaWindowWeekly, RemainingFraction: 0.9, Percentage: 90, ResetTimeEpochSeconds: &claudeReset},
				{ID: selected, Family: &geminiFam, Window: model.QuotaWindowWeekly, RemainingFraction: 0.9, Percentage: 90, ResetTimeEpochSeconds: &geminiReset},
			},
			Groups: []model.QuotaGroup{
				{ID: "claude", Family: "claude", Buckets: []model.ModelQuotaInfo{
					{ID: "claude-weekly", Family: &claudeFam, Window: model.QuotaWindowWeekly, RemainingFraction: 0.9, Percentage: 90, ResetTimeEpochSeconds: &claudeReset},
					{ID: "claude-5h", Family: &claudeFam, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.9, Percentage: 90, ResetTimeEpochSeconds: &claudeReset},
				}},
				{ID: "gemini", Family: "gemini", Buckets: []model.ModelQuotaInfo{
					{ID: "gemini-weekly", Family: &geminiFam, Window: model.QuotaWindowWeekly, RemainingFraction: 0.9, Percentage: 90, ResetTimeEpochSeconds: &geminiReset},
					{ID: "gemini-5h", Family: &geminiFam, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.9, Percentage: 90, ResetTimeEpochSeconds: &geminiReset},
				}},
			},
		}); err != nil {
			t.Fatal(err)
		}
	}
	saveDualSnapshot("acc-host", earlierReset, laterReset)
	saveDualSnapshot("acc-backup", laterReset, earlierReset)
	if err := svc.configStore.Update(func(c *model.AppConfig) error {
		c.AccountPoolRelayConfig.Enabled = true
		c.AccountPoolRelayConfig.Strategy = model.StrategyResetFirst
		c.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"acc-excluded"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	svc.accountPool.SetStrategy(model.StrategyResetFirst)

	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "新会话首轮前重置优先选号"}, upstream.URL); err != nil {
		t.Fatalf("RESET_FIRST sessionless optimize failed: %v", err)
	}
	if got := takeAuths(); !slices.Equal(got, []string{"Bearer tok-backup"}) {
		t.Fatalf("RESET_FIRST sessionless optimize must follow pool strategy (acc-backup), got %v", got)
	}

	const convFollow = "33333333-3333-4333-8333-333333333333"
	primaryDecision, err := svc.accountPool.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{
		ModelID: "claude-sonnet-4", SessionID: convFollow, HostAccountID: "acc-host", HostAccountEmail: hostEmail,
	})
	if err != nil || primaryDecision == nil || primaryDecision.SelectedAccount == nil || primaryDecision.SelectedAccount.ID != "acc-host" {
		t.Fatalf("expected primary Claude session to pick acc-host under RESET_FIRST, got %+v err=%v", primaryDecision, err)
	}
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "已有会话跟随主账号优化", ConversationID: convFollow}, upstream.URL); err != nil {
		t.Fatalf("session-bound optimize failed: %v", err)
	}
	if got := takeAuths(); !slices.Equal(got, []string{"Bearer tok-host-renewed"}) {
		t.Fatalf("session-bound optimize must follow primary session account acc-host, got %v", got)
	}

	svc.accountPool.MarkCooldown("acc-host", 5*time.Minute, "gemini")
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "主账号辅助模型冷却时安全降级", ConversationID: convFollow}, upstream.URL); err != nil {
		t.Fatalf("fallback optimize failed when primary gemini cooled down: %v", err)
	}
	if got := takeAuths(); !slices.Equal(got, []string{"Bearer tok-backup"}) {
		t.Fatalf("expected fallback to acc-backup when primary gemini cooled down, got %v", got)
	}
	svc.accountPool.ClearCooldown("acc-host")

	if err := svc.configStore.Update(func(c *model.AppConfig) error {
		c.AccountPoolRelayConfig.Strategy = model.StrategyFailoverRelay
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	svc.accountPool.SetStrategy(model.StrategyFailoverRelay)

	// 3. 验证 HUD 官方直连 1.5s 冷却与最大 2 路并发门控
	svc.optimizeGuard.Cooldown = 200 * time.Millisecond
	const convThrottle = "22222222-2222-4222-8222-222222222222"
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "首次点击", ConversationID: convThrottle}, upstream.URL); err != nil {
		t.Fatalf("first HUD optimize failed: %v", err)
	}
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "立即连点", ConversationID: convThrottle}, upstream.URL); err == nil || !strings.Contains(err.Error(), "频繁") {
		t.Fatalf("expected rapid second HUD click to be throttled, got %v", err)
	}

	svc.optimizeGuard.Cooldown = -1
	gate := make(chan struct{})
	mu.Lock()
	blockCh = gate
	mu.Unlock()
	var wg sync.WaitGroup
	errs := make(chan error, 3)
	for i := range 3 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, err := svc.assist().OptimizeAt(context.Background(), model.PromptOptimizeRequest{
				Text: fmt.Sprintf("并发请求 %d", idx),
			}, upstream.URL)
			errs <- err
		}(i)
	}
	// 等待超额请求明确被拒后再放行，不能在第三个 goroutine 开始前就释放两个槽位。
	rejected := 0
	select {
	case err := <-errs:
		if err != nil && strings.Contains(err.Error(), "请求较多") {
			rejected++
		} else {
			t.Errorf("expected concurrency rejection, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("timeout while waiting for concurrency rejection")
	}
	close(gate)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil && strings.Contains(err.Error(), "请求较多") {
			rejected++
		}
	}
	if rejected != 1 {
		t.Fatalf("expected exactly 1 of 3 concurrent official requests rejected by concurrency cap, got %d", rejected)
	}
}

func TestComposerHUDDisconnectClearsStalePoolRoutingAndSyncsDirectTurns(t *testing.T) {
	baseSvc, paths := newTestStudioServiceForCDP(t)
	proxySrv := proxy.NewServer(baseSvc.configStore, baseSvc.accountStore, baseSvc.activityStore, baseSvc.accountPool, baseSvc.pricing.Catalog, nil)
	t.Cleanup(func() { _ = proxySrv.Stop() })

	svc := NewStudioServiceWithDependencies(
		baseSvc.configStore,
		baseSvc.accountStore,
		baseSvc.activityStore,
		baseSvc.accountPool,
		proxySrv,
		StudioServiceDependencies{
			Paths:          paths,
			EventBus:       baseSvc.eventBus,
			PricingCatalog: baseSvc.pricing.Catalog,
		},
	)
	isolateTestHostProcesses(svc.hostManager)
	t.Cleanup(func() { CloseStudioService(svc) })

	const convID = "77777777-7777-4777-8777-777777777777"
	actDB := svc.activityStore.DB()
	baseTs := time.Now().Add(-30 * time.Second).UnixMilli()

	// 1. 构造超长历史会话（累计 255M+ Token）与最新一轮网关账号池接力记录
	if _, err := actDB.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			input_tokens, output_tokens, cache_read_tokens,
			model_id, is_official_passthrough, session_id, is_subagent, client_source
		) VALUES ('gw-bulk-hist', ?, 'POST', '/v1/generateContent', 200, 5000,
			5000000, 200000, 250000000, 'gemini-4-hydrogen-xhigh', 1, ?, 0, 'antigravity_app')
	`, baseTs-60000, convID); err != nil {
		t.Fatalf("insert bulk history: %v", err)
	}
	extraJSON := `{"requested_model_id":"gemini-4-hydrogen-xhigh","routing_strategy":"RESET_FIRST","decision_reason":"Selected by earliest weekly reset priority"}`
	if _, err := actDB.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms, first_token_ms, tokens_per_second, speed_metrics_version,
			input_tokens, output_tokens, cache_read_tokens,
			routed_account_id, routed_account_email, host_account_email, routing_strategy, is_relayed,
			model_id, extra_metadata_json, is_official_passthrough, session_id, is_subagent, client_source
		) VALUES ('gw-latest-relay', ?, 'POST', '/v1/generateContent', 200, 12000, 7740, 285.0, 5,
			7000, 10900, 273000,
			'acc-pool-1', 'pool-account@example.test', 'host-owner@example.test', 'RESET_FIRST', 1,
			'gemini-4-hydrogen-xhigh', ?, 1, ?, 0, 'antigravity_app')
	`, baseTs, extraJSON, convID); err != nil {
		t.Fatalf("insert latest relay row: %v", err)
	}

	svc.hud.MarkHostIntegrationState(model.HostTypeApp, model.IntegrationManaged, svc.proxyServer, svc.cdpManager)
	drainHUDPushChan(svc.hud.PushCh())

	rawManaged, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+convID+`","domContextWindow":"1M","domModelLabel":"Gemini 4 Hydrogen XHigh"}`)
	if err != nil {
		t.Fatalf("get_metrics managed: %v", err)
	}
	var mManaged model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawManaged), &mManaged); err != nil {
		t.Fatalf("unmarshal managed: %v", err)
	}
	if mManaged.Routing == nil || mManaged.Routing.StrategyLabel != "重置优先" ||
		mManaged.Routing.AccountEmail != "pool-account@example.test" || !mManaged.Routing.IsRelayed ||
		mManaged.Routing.DisplayModel != "gemini-4-hydrogen-xhigh" {
		t.Fatalf("expected managed pool routing before disconnect, got %+v", mManaged.Routing)
	}

	// 2. 从 Studio 断开连接（恢复直连）并在宿主切换模型为 Gemini 4 Carbon High：
	// 应立即触发刷新信标，清除残留策略/池账号/配额，并同步当前选中的模型
	svc.hud.MarkHostIntegrationState(model.HostTypeApp, model.IntegrationDirect, svc.proxyServer, svc.cdpManager)
	select {
	case sig := <-svc.hud.PushCh():
		if sig != "" {
			t.Fatalf("expected empty refresh signal on host disconnect, got %q", sig)
		}
	case <-time.After(300 * time.Millisecond):
		t.Fatal("expected markHostIntegrationState(DIRECT) to enqueue HUD refresh push")
	}

	rawDirectIdle, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+convID+`","domContextWindow":"512K","domModelLabel":"Gemini 4 Carbon High"}`)
	if err != nil {
		t.Fatalf("get_metrics direct after disconnect: %v", err)
	}
	var mDirectIdle model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawDirectIdle), &mDirectIdle); err != nil {
		t.Fatalf("unmarshal mDirectIdle: %v", err)
	}
	if mDirectIdle.Routing == nil ||
		mDirectIdle.Routing.Strategy != "" ||
		mDirectIdle.Routing.StrategyLabel != "" ||
		mDirectIdle.Routing.AccountEmail != "" ||
		mDirectIdle.Routing.QuotaBadge != "" ||
		mDirectIdle.Routing.IsRelayed ||
		mDirectIdle.Routing.DisplayModel != "gemini-4-carbon-high" {
		t.Fatalf("expected stale pool account/strategy cleared and DOM model synced after disconnect, got %+v", mDirectIdle.Routing)
	}
	if mDirectIdle.Performance == nil || mDirectIdle.Performance.QuotaBadge != "" || mDirectIdle.Performance.ModelID != "gemini-4-carbon-high" {
		t.Fatalf("expected performance quota_badge cleared and model updated, got %+v", mDirectIdle.Performance)
	}
	if mDirectIdle.SourceKind == "gateway" || mDirectIdle.SourceLabel == "网关实时" {
		t.Fatalf("expected source kind/label not to claim Gateway Live after disconnect, got %s/%s", mDirectIdle.SourceKind, mDirectIdle.SourceLabel)
	}

	// 3. 断开后发起单轮直连对话落盘 conversations/<id>.db（单轮仅 +295K Token，远小于 255M/20=12.7M）：
	// 即便在未收到宿主观测状态时，l1Stale 也必须准确检出新直连轮次而非卡死在旧 L1
	dbPath := filepath.Join(paths.SharedRuntimeDir(), "conversations", convID+".db")
	createTestSessionDB(t, dbPath, [][]byte{
		encodeTestGenMetadataBlob("gemini-4-hydrogen-xhigh", 7000, 0, 273000, 0, 10900),
		encodeTestGenMetadataBlob("gemini-4-carbon-high", 12000, 0, 273000, 0, 4200),
	}, 47)

	// 清除宿主显式状态以同时验证纯 l1Stale 在 255M 会话下的检测能力
	svc.hud.ClearObservedHostStateForTest(model.HostTypeApp)

	rawAfterDirectTurn, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+convID+`","domContextWindow":"512K"}`)
	if err != nil {
		t.Fatalf("get_metrics after direct turn in 255M session: %v", err)
	}
	var mAfterDirect model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawAfterDirectTurn), &mAfterDirect); err != nil {
		t.Fatalf("unmarshal mAfterDirect: %v", err)
	}
	if mAfterDirect.SourceKind != "session_db" || mAfterDirect.Routing == nil ||
		mAfterDirect.Routing.AccountEmail != "" || mAfterDirect.Routing.StrategyLabel != "" ||
		mAfterDirect.Routing.DisplayModel != "gemini-4-carbon-high" {
		t.Fatalf("expected 255M session to switch from stale L1 to latest direct session_db turn, got source=%q routing=%+v", mAfterDirect.SourceKind, mAfterDirect.Routing)
	}

	// 4. 未接入 Studio 服务但宿主已登录账号时：展示宿主当前登录邮箱与对应模型池额度，
	// 切换模型时实时联动配额池，并在直连新轮次完成时按节流触发异步配额刷新与落盘唤醒。
	hostOwner := model.AccountInfo{
		ID:      "acc-host-owner",
		Profile: model.AccountProfile{Email: "host-owner@example.com", Name: "Host Owner", Tier: model.TierPro},
		Tokens:  model.OAuthTokens{AccessToken: "at-owner", RefreshToken: "rt-owner", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()},
		Status:  model.AccountStatusActive,
	}
	if err := svc.accountStore.SaveAccount(hostOwner); err != nil {
		t.Fatalf("SaveAccount hostOwner: %v", err)
	}
	geminiFam := "gemini"
	claudeFam := "claude"
	if err := svc.accountStore.SaveQuotaSnapshot(hostOwner.ID, model.AccountQuotaSnapshot{
		AccountID: hostOwner.ID,
		Groups: []model.QuotaGroup{
			{
				ID:     "gemini",
				Family: geminiFam,
				Buckets: []model.ModelQuotaInfo{
					{ID: "gemini-5h", Family: &geminiFam, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.824},
				},
			},
			{
				ID:          "claude",
				DisplayName: "Claude",
				Family:      claudeFam,
				Buckets: []model.ModelQuotaInfo{
					{ID: "claude-5h", DisplayName: "Claude", Family: &claudeFam, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.355},
				},
			},
		},
	}); err != nil {
		t.Fatalf("SaveQuotaSnapshot hostOwner: %v", err)
	}
	svc.hostAccountSync.RecordObservedHostEmail(model.HostTypeApp, "host-owner@example.com")

	var refreshTriggered []string
	svc.hud.SetDirectQuotaHookForTest(func(accountID string, _ time.Time) {
		refreshTriggered = append(refreshTriggered, accountID)
	})

	const pureDirectConv = "88888888-8888-4888-8888-888888888888"
	pureDBPath := filepath.Join(paths.SharedRuntimeDir(), "conversations", pureDirectConv+".db")
	createTestSessionDB(t, pureDBPath, [][]byte{
		encodeTestGenMetadataBlob("gemini-4-carbon-high", 357000, 0, 355000, 0, 995),
	}, 5)

	// 首次加载纯直连会话：展示当前登录账号与 Carbon(Gemini 池) 5h 82.40%，不触发额外上游刷新
	rawDirectCarbon, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+pureDirectConv+`","domContextWindow":"512K","domModelLabel":"Gemini 4 Carbon High"}`)
	if err != nil {
		t.Fatalf("get_metrics pureDirectConv carbon: %v", err)
	}
	var mDirectCarbon model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawDirectCarbon), &mDirectCarbon); err != nil {
		t.Fatalf("unmarshal mDirectCarbon: %v", err)
	}
	if mDirectCarbon.Routing == nil ||
		mDirectCarbon.Routing.Strategy != "" ||
		mDirectCarbon.Routing.StrategyLabel != "" ||
		mDirectCarbon.Routing.IsRelayed ||
		mDirectCarbon.Routing.AccountEmail != "host-owner@example.com" ||
		mDirectCarbon.Routing.QuotaBadge != "5h 82.40%" ||
		mDirectCarbon.Routing.DisplayModel != "gemini-4-carbon-high" {
		t.Fatalf("expected direct host account + 5h 82.40%% + carbon model without strategy tag, got %+v", mDirectCarbon.Routing)
	}
	if len(refreshTriggered) != 0 {
		t.Fatalf("opening existing session must not trigger upstream quota refresh, got %v", refreshTriggered)
	}

	// 直连状态下切换左下角模型为 Claude Sonnet 4 High：额度实时联动至 Claude 池 5h 35.50%
	rawDirectClaude, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+pureDirectConv+`","domContextWindow":"512K","domModelLabel":"Claude Sonnet 4 High"}`)
	if err != nil {
		t.Fatalf("get_metrics pureDirectConv claude: %v", err)
	}
	var mDirectClaude model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawDirectClaude), &mDirectClaude); err != nil {
		t.Fatalf("unmarshal mDirectClaude: %v", err)
	}
	if mDirectClaude.Routing == nil ||
		mDirectClaude.Routing.AccountEmail != "host-owner@example.com" ||
		mDirectClaude.Routing.QuotaBadge != "5h 35.50%" ||
		mDirectClaude.Routing.DisplayModel != "claude-sonnet-4-high" {
		t.Fatalf("expected Claude pool quota 5h 35.50%% on model switch, got %+v", mDirectClaude.Routing)
	}
	if len(refreshTriggered) != 0 {
		t.Fatalf("switching model selector must not trigger upstream quota refresh, got %v", refreshTriggered)
	}

	// 直连新增一轮完成生成（1 轮 -> 2 轮）：触发 1 次按需配额刷新，且 60s 冷却内不重复触发
	time.Sleep(15 * time.Millisecond)
	_ = os.Remove(pureDBPath)
	createTestSessionDB(t, pureDBPath, [][]byte{
		encodeTestGenMetadataBlob("claude-sonnet-4-high", 357000, 0, 355000, 0, 995),
		encodeTestGenMetadataBlob("claude-sonnet-4-high", 362000, 0, 358000, 0, 1200),
	}, 6)
	if _, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+pureDirectConv+`","domContextWindow":"512K","domModelLabel":"Claude Sonnet 4 High"}`); err != nil {
		t.Fatalf("get_metrics after new direct turn: %v", err)
	}
	if len(refreshTriggered) != 1 || refreshTriggered[0] != hostOwner.ID {
		t.Fatalf("expected exactly 1 on-demand quota refresh for %s after new direct turn, got %v", hostOwner.ID, refreshTriggered)
	}
	// 冷却期内再次拉取不重复触发
	_, _ = svc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+pureDirectConv+`","domContextWindow":"512K"}`)
	if len(refreshTriggered) != 1 {
		t.Fatalf("expected cooldown to suppress duplicate direct quota refresh, got %v", refreshTriggered)
	}

	// 配额刷新提交后自动向 HUD 广播刷新信标
	drainHUDPushChan(svc.hud.PushCh())
	svc.quotaService.EmitQuotaUpdated(model.QuotaUpdateEvent{
		AccountID: hostOwner.ID,
		Email:     hostOwner.Profile.Email,
	})
	if !waitForHUDPush(svc.hud.PushCh(), "", 300*time.Millisecond) {
		t.Fatal("expected EmitQuotaUpdated to enqueue HUD refresh beacon")
	}

	// 5. Antigravity App 2.34+ 从未经过网关（无 ObservedHostEmail、无 state.vscdb），
	// 仅在系统凭据库（Keychain / Credential Manager）持有登录凭据时，同样能识别当前账号与额度
	svc2, paths2 := newTestStudioServiceForCDP(t)
	proxySrv2 := proxy.NewServer(svc2.configStore, svc2.accountStore, svc2.activityStore, svc2.accountPool, svc2.pricing.Catalog, nil)
	t.Cleanup(func() { _ = proxySrv2.Stop() })
	appSvc := NewStudioServiceWithDependencies(
		svc2.configStore,
		svc2.accountStore,
		svc2.activityStore,
		svc2.accountPool,
		proxySrv2,
		StudioServiceDependencies{
			Paths:                 paths2,
			SystemCredentialStore: fakeSystemCredStoreForTest{payload: []byte(account.BuildCredentialPayload(hostOwner, true))},
			EventBus:              svc2.eventBus,
			PricingCatalog:        svc2.pricing.Catalog,
		},
	)
	isolateTestHostProcesses(appSvc.hostManager)
	t.Cleanup(func() { CloseStudioService(appSvc) })

	if err := appSvc.accountStore.SaveAccount(hostOwner); err != nil {
		t.Fatalf("appSvc SaveAccount: %v", err)
	}
	if err := appSvc.accountStore.SaveQuotaSnapshot(hostOwner.ID, model.AccountQuotaSnapshot{
		AccountID: hostOwner.ID,
		Groups: []model.QuotaGroup{{
			ID:     "gemini",
			Family: geminiFam,
			Buckets: []model.ModelQuotaInfo{
				{ID: "gemini-5h", Family: &geminiFam, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.7615},
			},
		}},
	}); err != nil {
		t.Fatalf("appSvc SaveQuotaSnapshot: %v", err)
	}

	appDBPath := filepath.Join(paths2.SharedRuntimeDir(), "conversations", pureDirectConv+".db")
	createTestSessionDB(t, appDBPath, [][]byte{
		encodeTestGenMetadataBlob("gemini-4-carbon-high", 120000, 0, 110000, 0, 600),
	}, 2)

	rawAppKeychain, err := appSvc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+pureDirectConv+`","domContextWindow":"512K","domModelLabel":"Gemini 4 Carbon High"}`)
	if err != nil {
		t.Fatalf("get_metrics keychain app: %v", err)
	}
	var mAppKeychain model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawAppKeychain), &mAppKeychain); err != nil {
		t.Fatalf("unmarshal mAppKeychain: %v", err)
	}
	if mAppKeychain.Routing == nil ||
		mAppKeychain.Routing.AccountEmail != "host-owner@example.com" ||
		mAppKeychain.Routing.QuotaBadge != "5h 76.15%" ||
		mAppKeychain.Routing.DisplayModel != "gemini-4-carbon-high" {
		t.Fatalf("expected Antigravity App keychain credential fallback to show host-owner@example.com + 5h 76.15%%, got %+v", mAppKeychain.Routing)
	}
}

type fakeSystemCredStoreForTest struct {
	payload []byte
}

func (f fakeSystemCredStoreForTest) Capture(context.Context) (*account.SystemCredentialSnapshot, error) {
	cp := make([]byte, len(f.payload))
	copy(cp, f.payload)
	return &account.SystemCredentialSnapshot{Backend: "fake", Existed: len(cp) > 0, OriginalBytes: cp}, nil
}

func (f fakeSystemCredStoreForTest) Inject(context.Context, model.AccountInfo) error { return nil }

func (f fakeSystemCredStoreForTest) Restore(context.Context, *account.SystemCredentialSnapshot) error {
	return nil
}

func encodeTestProtoTimestampField(fieldNum int, unixMs int64) []byte {
	sec := unixMs / 1000
	nanos := (unixMs % 1000) * 1_000_000
	var inner []byte
	inner = append(inner, byte(1<<3))
	inner = binary.AppendUvarint(inner, uint64(sec))
	if nanos > 0 {
		inner = append(inner, byte(2<<3))
		inner = binary.AppendUvarint(inner, uint64(nanos))
	}
	var out []byte
	out = append(out, byte((fieldNum<<3)|2))
	out = binary.AppendUvarint(out, uint64(len(inner)))
	out = append(out, inner...)
	return out
}

func createTestSessionDBWithSteps(t *testing.T, dbPath string, blobs [][]byte, steps [][3]int64, stepMeta map[int64][]byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatalf("mkdir session db dir: %v", err)
	}
	db, err := sqliteutil.Open(dbPath, sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatalf("open session db: %v", err)
	}
	defer db.Close()
	for _, stmt := range []string{
		`CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER, status INTEGER, metadata BLOB)`,
		`CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("create schema: %v", err)
		}
	}
	for _, st := range steps {
		if _, err := db.Exec(`INSERT INTO steps (idx, step_type, status, metadata) VALUES (?, ?, ?, ?)`, st[0], st[1], st[2], stepMeta[st[0]]); err != nil {
			t.Fatalf("insert step %v: %v", st, err)
		}
	}
	for i, blob := range blobs {
		if _, err := db.Exec(`INSERT INTO gen_metadata (idx, data) VALUES (?, ?)`, i, blob); err != nil {
			t.Fatalf("insert gen_metadata %d: %v", i, err)
		}
	}
}

func TestComposerHUDDirectUnproxiedSubagentsDetection(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	isolateTestHostProcesses(svc.hostManager)

	const (
		parentConv = "conv-direct-parent-01"
		subGen     = "sub-direct-gen-status8"
		subGap     = "sub-direct-summary-gap"
		subStale   = "sub-direct-stale-crash"
		subIdle    = "sub-direct-finished-idle"
	)

	if err := svc.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.ModelRouteVariants = []model.ModelRouteVariant{{VariantID: "child-max", CatalogModelID: "byok-gpt-6-2-astra-ed9e8edc-max", RuntimeModelID: "MODEL_PLACEHOLDER_M995", DisplayName: "GPT-6.2-Astra (Max)", Enabled: true}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	nowMs := now.UnixMilli()
	sharedDir := paths.SharedRuntimeDir()
	convDir := filepath.Join(sharedDir, "conversations")

	// 父会话本身直连且已结束当前 turn（无网关流水、无 InFlightRegistry）
	createTestSessionDBWithSteps(t, filepath.Join(convDir, parentConv+".db"), [][]byte{
		encodeTestGenMetadataBlob("gemini-4-carbon-high", 145000, 0, 124000, 0, 468),
	}, [][3]int64{{0, 14, 3}, {1, 15, 3}}, nil)

	// 子代理 A：处于模型流式生成阶段 (step_type=15, status=8)，未走 Studio 代理
	subGenDB := filepath.Join(convDir, subGen+".db")
	createTestSessionDBWithSteps(t, subGenDB, [][]byte{
		encodeTestGenMetadataBlob("MODEL_PLACEHOLDER_M995", 32000, 0, 28000, 0, 520),
	}, [][3]int64{
		{0, 132, 3},
		{1, 15, 8},
	}, map[int64][]byte{
		1: append(encodeTestProtoTimestampField(1, nowMs-4500), encodeTestProtoTimestampField(6, nowMs-4000)...),
	})

	// 子代理 B：刚处两步切换间隙（steps 末尾均为 status=3），且缺少 subagents/*.json，仅由 conversation_summaries.db 标为 RUNNING
	subGapDB := filepath.Join(convDir, subGap+".db")
	createTestSessionDBWithSteps(t, subGapDB, [][]byte{
		encodeTestGenMetadataBlob("MODEL_PLACEHOLDER_M996", 18000, 0, 12000, 0, 240),
	}, [][3]int64{{0, 132, 3}, {1, 15, 3}}, nil)

	// 子代理 C：宿主异常崩溃遗留的 2 小时前僵尸 RUNNING（steps 全已完成且 .db 2 小时未改）
	subStaleDB := filepath.Join(convDir, subStale+".db")
	createTestSessionDBWithSteps(t, subStaleDB, nil, [][3]int64{{0, 15, 3}}, nil)
	staleTime := now.Add(-2 * time.Hour)
	if err := os.Chtimes(subStaleDB, staleTime, staleTime); err != nil {
		t.Fatalf("chtimes stale db: %v", err)
	}

	// 子代理 D：已完成（json 保持静态 SUBAGENT_STATE_ALIVE，但 summary 已置 IDLE）
	subIdleDB := filepath.Join(convDir, subIdle+".db")
	createTestSessionDBWithSteps(t, subIdleDB, nil, [][3]int64{{0, 15, 3}}, nil)

	// 写入 subagents/*.json（刻意不包含 subGap，验证 summary DB 兜底发现能力）
	subagentsDir := filepath.Join(sharedDir, "brain", parentConv, ".system_generated", "subagents")
	if err := os.MkdirAll(subagentsDir, 0o755); err != nil {
		t.Fatalf("mkdir subagentsDir: %v", err)
	}
	for id, role := range map[string]string{
		subGen:  "Gateway & Host Go Auditor",
		subIdle: "Frontend Architecture Auditor",
	} {
		payload := fmt.Sprintf(`{"conversationId":%q,"subagentDescriptor":{"typeName":"research","role":%q},"state":"SUBAGENT_STATE_ALIVE","spawnStepIndex":43}`, id, role)
		if err := os.WriteFile(filepath.Join(subagentsDir, id+".json"), []byte(payload), 0o600); err != nil {
			t.Fatalf("write subagent json %s: %v", id, err)
		}
	}

	// 写入宿主 conversation_summaries.db
	summaryDBPath := filepath.Join(sharedDir, "conversation_summaries.db")
	sdb, err := sqliteutil.Open(summaryDBPath, sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatalf("open summary db: %v", err)
	}
	if _, err := sdb.Exec(`
		CREATE TABLE conversation_summaries (
			conversation_id TEXT PRIMARY KEY,
			parent_conversation_id TEXT,
			status TEXT,
			not_fully_idle INTEGER,
			killed INTEGER,
			agent_name TEXT,
			last_modified_time TEXT
		)`); err != nil {
		t.Fatalf("create summary schema: %v", err)
	}
	recentUTC := now.Add(-6 * time.Minute).UTC().Format("2006-01-02 15:04:05.000000+00:00")
	staleUTC := staleTime.UTC().Format("2006-01-02 15:04:05.000000+00:00")
	if _, err := sdb.Exec(`
		INSERT INTO conversation_summaries (conversation_id, parent_conversation_id, status, not_fully_idle, killed, agent_name, last_modified_time) VALUES
		(?, '', 'CASCADE_RUN_STATUS_IDLE', 1, 0, '', ?),
		(?, ?, 'CASCADE_RUN_STATUS_RUNNING', 1, 0, 'research', ?),
		(?, ?, 'CASCADE_RUN_STATUS_RUNNING', 1, 0, 'research', ?),
		(?, ?, 'CASCADE_RUN_STATUS_RUNNING', 1, 0, 'research', ?),
		(?, ?, 'CASCADE_RUN_STATUS_IDLE', 0, 0, 'research', ?)
	`, parentConv, recentUTC, subGen, parentConv, recentUTC, subGap, parentConv, recentUTC, subStale, parentConv, staleUTC, subIdle, parentConv, recentUTC); err != nil {
		t.Fatalf("insert summary rows: %v", err)
	}
	_ = sdb.Close()

	// 1. 验证 HUD get_metrics 准确识别 subGen (status=8 模型思考) 与 subGap (summary RUNNING 间隙)，排除僵尸与已完成子代理
	raw, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+parentConv+`","domContextWindow":"512K"}`)
	if err != nil {
		t.Fatalf("get_metrics direct subagents: %v", err)
	}
	var m model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("unmarshal direct metrics: %v", err)
	}
	if m.Subagents == nil || m.Subagents.ActiveCount != 2 || len(m.Subagents.Items) != 2 {
		t.Fatalf("expected strictly 2 active direct subagents (status=8 + summary gap), got %+v", m.Subagents)
	}
	hudByID := make(map[string]model.ComposerHUDSubagentItem, len(m.Subagents.Items))
	for _, it := range m.Subagents.Items {
		hudByID[it.ID] = it
	}
	if got := hudByID[subGen]; got.Status != "streaming" || got.ActionKind != "thinking" || got.ActionLabel != "模型思考" || got.Role != "Gateway & Host Go Auditor" || got.TotalTokens <= 0 {
		t.Fatalf("unexpected status=8 generating subagent HUD item: %+v", got)
	}
	if got := hudByID[subGap]; got.Status != "streaming" || got.ActionLabel != "运行中" || got.TypeName != "research" || got.TotalTokens <= 0 {
		t.Fatalf("unexpected summary-running gap subagent HUD item: %+v", got)
	}
	if got := hudByID[subGen]; got.DisplayModel != "GPT-6.2-Astra (Max)" || got.UpstreamModelID != "" || got.ResponseModelID != "" {
		t.Fatalf("child DB slot must resolve without inventing transport evidence: %+v", got)
	}
	if got := hudByID[subGap]; got.DisplayModel != "" || got.UpstreamModelID != "" || got.ResponseModelID != "" {
		t.Fatalf("unmapped child slot must not inherit another child's model: %+v", got)
	}
	if _, bad := hudByID[subStale]; bad {
		t.Fatalf("stale crashed summary RUNNING row must be filtered out: %+v", hudByID[subStale])
	}
	if _, bad := hudByID[subIdle]; bad {
		t.Fatalf("idle finished subagent must be filtered out: %+v", hudByID[subIdle])
	}

	// 2. 验证会话详情页子代理谱系树 GetSessionSubagents 同样能识别未接管直连运行态
	tree, err := svc.GetSessionSubagents(parentConv)
	if err != nil {
		t.Fatalf("GetSessionSubagents: %v", err)
	}
	if tree.ActiveCount != 2 {
		t.Fatalf("expected tree.ActiveCount=2, got %d (%+v)", tree.ActiveCount, tree.Nodes)
	}
	treeByID := make(map[string]model.SessionSubagentNode, len(tree.Nodes))
	for _, n := range tree.Nodes {
		treeByID[n.ID] = n
	}
	if treeByID[subGen].Status != "streaming" || treeByID[subGen].ActionLabel != "模型思考" {
		t.Fatalf("unexpected tree node for subGen: %+v", treeByID[subGen])
	}
	if treeByID[subGap].Status != "streaming" || treeByID[subGap].ActionLabel != "运行中" {
		t.Fatalf("unexpected tree node for subGap: %+v", treeByID[subGap])
	}
	if treeByID[subStale].Status != "done" || treeByID[subIdle].Status != "done" {
		t.Fatalf("expected stale and idle nodes to be done, got stale=%+v idle=%+v", treeByID[subStale], treeByID[subIdle])
	}

	// 3. 模拟两个活跃子代理结束（step 15 status 8->3 且 summary 翻回 IDLE），缓存必须自动失效并清空 HUD Subagents
	time.Sleep(15 * time.Millisecond)
	if gDB, err := sqliteutil.Open(subGenDB, sqliteutil.WriteTimeout); err == nil {
		_, _ = gDB.Exec(`UPDATE steps SET status = 3 WHERE idx = 1`)
		_ = gDB.Close()
	}
	if sdb2, err := sqliteutil.Open(summaryDBPath, sqliteutil.WriteTimeout); err == nil {
		_, _ = sdb2.Exec(`UPDATE conversation_summaries SET status = 'CASCADE_RUN_STATUS_IDLE', not_fully_idle = 0 WHERE conversation_id IN (?, ?)`, subGen, subGap)
		_ = sdb2.Close()
	}
	rawDone, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+parentConv+`","domContextWindow":"512K"}`)
	if err != nil {
		t.Fatalf("get_metrics after direct subagents done: %v", err)
	}
	var mDone model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawDone), &mDone); err != nil {
		t.Fatalf("unmarshal mDone: %v", err)
	}
	if mDone.Subagents != nil {
		t.Fatalf("expected nil Subagents once direct subagents finish, got %+v", mDone.Subagents)
	}
}

func TestComposerHUDDecisionReasonCodePriority(t *testing.T) {
	svc, _ := newTestStudioServiceForCDP(t)

	// 1. 携带自定义前缀且同时带 decision_reason_code 时，应优先按 ReasonCode 翻译
	zhReason, zhKey := hud.FormatDecisionReason(
		model.ReasonPrimaryUnavailableFailover,
		"[custom-prefix] Primary unavailable; failover relayed to optimal backup account",
		"backup@example.com",
		true,
		"",
		0,
		true,
		"zh-CN",
	)
	if zhReason != "主账号暂不可用，切至备用账号：backup@example.com" {
		t.Fatalf("zhReason = %q", zhReason)
	}
	enReason, enKey := hud.FormatDecisionReason(
		model.ReasonPrimaryUnavailableFailover,
		"[custom-prefix] arbitrary changed raw reason",
		"backup@example.com",
		true,
		"",
		1,
		true,
		"en-US",
	)
	if enKey != "routeFailover" || zhKey != enKey {
		t.Fatalf("inconsistent HUD decision keys %q and %q", zhKey, enKey)
	}
	if enReason != "Primary unavailable, failed over to: backup@example.com (retried 1 time)" {
		t.Fatalf("enReason = %q", enReason)
	}

	// 2. ReasonRelayDisabledKeepHost 应识别为官方直连（不依赖英文前缀）
	if label := hud.FormatRoutingStrategyLabel("", true, "", model.ReasonRelayDisabledKeepHost, "custom raw", "zh-CN"); label != "官方直连" {
		t.Fatalf("relay disabled zh label = %q", label)
	}
	if label := hud.FormatRoutingStrategyLabel("", false, "", model.ReasonRelayDisabledKeepHost, "custom raw", "en-US"); label != "Official Direct" {
		t.Fatalf("relay disabled en label = %q", label)
	}

	// 3. 在途会话结构化 DecisionReasonCode 透传到 buildComposerHUDRoutingFromSession
	sessRouting := hud.BuildRoutingFromSession(nil, &model.ActiveSessionNodeState{
		AccountEmail: "pref@example.com",
		IsOfficial:   true,
		SessionAttribution: model.SessionAttribution{
			IsRelayed:          true,
			RoutingStrategy:    model.StrategyStickySession,
			DecisionReasonCode: model.ReasonStickyTempModelPermission,
			DecisionReason:     "[custom-prefix] Temporary account for model-scoped permission; sticky binding preserved",
		},
	}, "", "zh-CN")
	if sessRouting == nil || sessRouting.DecisionReason != "当前模型权限临时切号（保留原绑定）：pref@example.com" {
		t.Fatalf("unexpected session routing: %+v", sessRouting)
	}

	// 4. Activity JSON 中同时包含 decision_reason_code 与前缀文案时，优先按 code 映射
	const convCode = "conv-reason-code-01"
	extraJSON := `{"decision_reason_code":"RESET_FIRST_EARLIEST_WEEKLY","decision_reason":"[custom-prefix] Selected by earliest weekly reset priority"}`
	if _, err := svc.activityStore.DB().Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			model_id, is_official_passthrough, session_id, is_subagent,
			routed_account_id, routed_account_email, routing_strategy, is_relayed,
			extra_metadata_json
		) VALUES (
			'reason-code-turn-1', ?, 'POST', '/v1/generateContent', 200, 1200,
			'gemini-3-pro', 1, ?, 0,
			'acc-1', 'urgent@example.com', 'RESET_FIRST', 1, ?
		)
	`, time.Now().UnixMilli(), convCode, extraJSON); err != nil {
		t.Fatalf("insert reason code row: %v", err)
	}
	rawResp, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t-code", `{"action":"get_metrics","conversationId":"`+convCode+`"}`)
	if err != nil {
		t.Fatalf("get_metrics convCode: %v", err)
	}
	var mCode model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawResp), &mCode); err != nil {
		t.Fatalf("unmarshal mCode: %v", err)
	}
	if mCode.Routing == nil || mCode.Routing.DecisionReason != "按周额度重置时间优先分配给 urgent@example.com" {
		t.Fatalf("unexpected activity reason-code routing: %+v", mCode.Routing)
	}
}

func TestComposerHUDSubagentQuotaAndStalePreservation(t *testing.T) {
	baseSvc, paths := newTestStudioServiceForCDP(t)
	proxySrv := proxy.NewServer(baseSvc.configStore, baseSvc.accountStore, baseSvc.activityStore, baseSvc.accountPool, baseSvc.pricing.Catalog, nil)
	t.Cleanup(func() { _ = proxySrv.Stop() })
	svc := NewStudioServiceWithDependencies(
		baseSvc.configStore,
		baseSvc.accountStore,
		baseSvc.activityStore,
		baseSvc.accountPool,
		proxySrv,
		StudioServiceDependencies{
			Paths:          paths,
			EventBus:       baseSvc.eventBus,
			PricingCatalog: baseSvc.pricing.Catalog,
		},
	)
	isolateTestHostProcesses(svc.hostManager)
	t.Cleanup(func() { CloseStudioService(svc) })

	hostEmail := "testhost.qa.main@example.com"
	poolEmail := "poolagent@example.com"
	subWorkerEmail := "sub-worker@example.com"
	nowExp := time.Now().Add(time.Hour).UnixMilli()
	fiveHReset := time.Now().Add(4 * time.Hour).Unix()
	geminiFam := "gemini"

	seedAcc := func(id, email string, frac float64) {
		t.Helper()
		if err := svc.accountStore.SaveAccount(model.AccountInfo{
			ID:      id,
			Status:  model.AccountStatusActive,
			Profile: model.AccountProfile{Email: email},
			Tokens:  model.OAuthTokens{AccessToken: "tok-" + id, ExpiryTimestamp: nowExp},
		}); err != nil {
			t.Fatalf("SaveAccount(%s): %v", id, err)
		}
		if err := svc.accountStore.SaveQuotaSnapshot(id, model.AccountQuotaSnapshot{
			AccountID: id,
			Groups: []model.QuotaGroup{{
				ID:     "gemini",
				Family: "gemini",
				Buckets: []model.ModelQuotaInfo{{
					ID:                    "gemini-5h",
					Family:                &geminiFam,
					Window:                model.QuotaWindowFiveHour,
					RemainingFraction:     frac,
					Percentage:            int(math.Round(frac * 100)),
					ResetTimeEpochSeconds: &fiveHReset,
				}},
			}},
		}); err != nil {
			t.Fatalf("SaveQuotaSnapshot(%s): %v", id, err)
		}
	}
	seedAcc("acc-host", hostEmail, 1.0)
	seedAcc("acc-pool", poolEmail, 0.824)
	seedAcc("acc-sub", subWorkerEmail, 0.385)

	svc.hostEnv().Observe([]model.HostDetailedStatus{{
		Type:        model.HostTypeApp,
		IsInstalled: true,
		IsRunning:   true,
		Version:     "1.0.0",
		ActiveEmail: &hostEmail,
	}})
	svc.hud.MarkHostIntegrationState(model.HostTypeApp, model.IntegrationManaged, svc.proxyServer, svc.cdpManager)

	now := time.Now()
	nowMs := now.UnixMilli()
	sharedDir := paths.SharedRuntimeDir()
	convDir := filepath.Join(sharedDir, "conversations")

	// 场景 1：父会话历史含未走代理轮次（DB TotalTokens > L1 SessionTotalTokens），最新一轮经 Studio RESET_FIRST 接力到 acc-pool，
	// 子代理运行期间父会话 .db mtime 更新（晚于 L1 30s），且 DB LastContextTokens = l1UsedTok + outText。
	// 验证：不得误判 L1 过期而回退显示宿主账号 5h 100%，且子代理项完整携带真实路由账号与额度。
	const (
		parentConv1 = "470a9da1-b581-48ea-9f61-6a7556349158"
		subConv1    = "0adcf4a1-b3c8-43e2-a0d5-c40f6d05eed0"
	)
	parentDB1 := filepath.Join(convDir, parentConv1+".db")
	createTestSessionDBWithSteps(t, parentDB1, [][]byte{
		encodeTestGenMetadataBlob("gemini-4-neon-xhigh", 900000, 0, 0, 0, 500),
		encodeTestGenMetadataBlob("gemini-4-neon-xhigh", 2504, 0, 367000, 0, 84),
	}, [][3]int64{{0, 14, 3}, {1, 15, 3}}, nil)
	laterTime := now.Add(30 * time.Second)
	if err := os.Chtimes(parentDB1, laterTime, laterTime); err != nil {
		t.Fatalf("chtimes parentDB1: %v", err)
	}

	actDB := svc.activityStore.DB()
	if _, err := actDB.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			input_tokens, output_tokens, cache_read_tokens, reasoning_tokens,
			model_id, is_official_passthrough, routed_account_id, routed_account_email, host_account_email,
			routing_strategy, is_relayed, session_id, is_subagent, client_source
		) VALUES (
			'p1-turn-latest', ?, 'POST', '/v1/generateContent', 200, 14200,
			2504, 84, 367000, 30,
			'gemini-4-neon-xhigh', 1, 'acc-pool', ?, ?,
			'RESET_FIRST', 1, ?, 0, 'antigravity_app'
		)
	`, nowMs-45000, poolEmail, hostEmail, parentConv1); err != nil {
		t.Fatalf("insert parent1 activity: %v", err)
	}

	subDir1 := filepath.Join(sharedDir, "brain", parentConv1, ".system_generated", "subagents")
	if err := os.MkdirAll(subDir1, 0o755); err != nil {
		t.Fatalf("mkdir subDir1: %v", err)
	}
	subDesc1 := fmt.Sprintf(`{"conversationId":%q,"subagentDescriptor":{"typeName":"browser","role":"Tencent Cloud Browser Navigator"},"state":"SUBAGENT_STATE_ALIVE","spawnStepIndex":12}`, subConv1)
	if err := os.WriteFile(filepath.Join(subDir1, subConv1+".json"), []byte(subDesc1), 0o600); err != nil {
		t.Fatalf("write subDesc1: %v", err)
	}

	reg := proxySrv.GetInFlightRegistry()
	reg.RegisterSessionWithParams(inflight.RegisterSessionParams{
		SessionID:  parentConv1 + "::" + subConv1,
		Host:       "app",
		Email:      poolEmail,
		ModelName:  "gemini-4-hydrogen-tiered-high",
		IsSubagent: true,
		IsOfficial: true,
		AccountID:  "acc-pool",
		Attribution: model.SessionAttribution{
			HostAccountEmail: hostEmail,
			IsRelayed:        true,
			RoutingStrategy:  model.StrategyResetFirst,
		},
	})

	raw1, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t-sub1",
		`{"action":"get_metrics","conversationId":"`+parentConv1+`","domContextWindow":"512K"}`)
	if err != nil {
		t.Fatalf("get_metrics parentConv1: %v", err)
	}
	var m1 model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(raw1), &m1); err != nil {
		t.Fatalf("unmarshal m1: %v", err)
	}
	if m1.Routing == nil || m1.Routing.AccountEmail != poolEmail || !m1.Routing.IsRelayed || m1.Routing.StrategyLabel != "重置优先" {
		t.Fatalf("expected top bar to keep Studio routed account %s (not host %s), got %+v", poolEmail, hostEmail, m1.Routing)
	}
	if m1.Routing.QuotaBadge != "5h 82.40%" {
		t.Fatalf("expected top bar quota '5h 82.40%%', got %q", m1.Routing.QuotaBadge)
	}
	if m1.Subagents == nil || len(m1.Subagents.Items) != 1 {
		t.Fatalf("expected 1 active subagent item, got %+v", m1.Subagents)
	}
	subItem1 := m1.Subagents.Items[0]
	if subItem1.AccountEmail != poolEmail || subItem1.HostAccountEmail != hostEmail || !subItem1.IsRelayed || subItem1.StrategyLabel != "重置优先" || subItem1.QuotaBadge != "5h 82.40%" {
		t.Fatalf("expected subagent item routing & quota for %s, got %+v", poolEmail, subItem1)
	}

	// 场景 2：父会话仅有本地被动快照（无网关记录），Studio 代理开启态下活跃子代理消耗 acc-sub (38.50%)，
	// 顶栏应覆写为子代理实际消耗的账号与额度，而不回退宿主账号 100%；切回 DIRECT 后再显示宿主账号。
	const (
		parentConv2 = "570a9da1-b581-48ea-9f61-6a7556349159"
		subConv2    = "1adcf4a1-b3c8-43e2-a0d5-c40f6d05eed1"
	)
	createTestSessionDBWithSteps(t, filepath.Join(convDir, parentConv2+".db"), [][]byte{
		encodeTestGenMetadataBlob("gemini-4-neon-xhigh", 12000, 0, 8000, 0, 120),
	}, [][3]int64{{0, 14, 3}, {1, 15, 3}}, nil)
	reg.RegisterSessionWithParams(inflight.RegisterSessionParams{
		SessionID:  parentConv2 + "::" + subConv2,
		Host:       "app",
		Email:      subWorkerEmail,
		ModelName:  "gemini-4-hydrogen-tiered-high",
		IsSubagent: true,
		IsOfficial: true,
		AccountID:  "acc-sub",
		Attribution: model.SessionAttribution{
			HostAccountEmail: hostEmail,
			IsRelayed:        true,
			RoutingStrategy:  model.StrategyFailoverRelay,
		},
	})

	raw2, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t-sub2",
		`{"action":"get_metrics","conversationId":"`+parentConv2+`","domContextWindow":"512K"}`)
	if err != nil {
		t.Fatalf("get_metrics parentConv2: %v", err)
	}
	var m2 model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(raw2), &m2); err != nil {
		t.Fatalf("unmarshal m2: %v", err)
	}
	if m2.Routing == nil || m2.Routing.AccountEmail != subWorkerEmail || m2.Routing.QuotaBadge != "5h 38.50%" || !m2.Routing.IsRelayed || m2.Routing.StrategyLabel != "故障转移" {
		t.Fatalf("expected top bar overlaid with active subagent account %s (5h 38.50%%), got %+v", subWorkerEmail, m2.Routing)
	}
	if m2.Performance == nil || m2.Performance.QuotaBadge != "5h 38.50%" {
		t.Fatalf("expected performance quota badge synced to '5h 38.50%%', got %+v", m2.Performance)
	}

	// 宿主切回 DIRECT（关闭 Studio 代理）后，顶栏应恢复为宿主登录账号与宿主额度
	svc.hud.MarkHostIntegrationState(model.HostTypeApp, model.IntegrationDirect, svc.proxyServer, svc.cdpManager)
	raw2Direct, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t-sub2-direct",
		`{"action":"get_metrics","conversationId":"`+parentConv2+`","domContextWindow":"512K"}`)
	if err != nil {
		t.Fatalf("get_metrics parentConv2 direct: %v", err)
	}
	var m2Direct model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(raw2Direct), &m2Direct); err != nil {
		t.Fatalf("unmarshal m2Direct: %v", err)
	}
	if m2Direct.Routing == nil || m2Direct.Routing.AccountEmail != hostEmail || m2Direct.Routing.QuotaBadge != "5h 100%" {
		t.Fatalf("expected direct host mode to display host account %s (5h 100%%), got %+v", hostEmail, m2Direct.Routing)
	}

	// 场景 3：isHUDL2aSameLatestTurn 应将 L1 OutputTokens + ReasoningTokens 视为与 L2a OutputTokens 同一轮
	out84, reas30, out114 := 84, 30, 114
	l1Turn := &model.ComposerHUDMetrics{
		Context:     &model.ComposerHUDContextMetrics{UsedTokens: 369504},
		Performance: &model.ComposerHUDPerfMetrics{ModelID: "gemini-4-neon-xhigh", OutputTokens: &out84, ReasoningTokens: &reas30},
	}
	l2aTurn := &model.ComposerHUDMetrics{
		Context:     &model.ComposerHUDContextMetrics{UsedTokens: 369588},
		Performance: &model.ComposerHUDPerfMetrics{ModelID: "gemini-4-neon-xhigh", OutputTokens: &out114},
	}
	if !hud.IsL2aSameLatestTurn(l1Turn, l2aTurn) {
		t.Fatal("expected isHUDL2aSameLatestTurn to match when L1 output+reasoning equals L2a output")
	}
}
