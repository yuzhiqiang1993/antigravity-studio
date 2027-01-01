package composer

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestHostActionsAreScopedToDesktopClients(t *testing.T) {
	hosts := orderedHosts([]model.HostCDPStatus{
		{HostType: model.HostTypeVSCode, IsInstalled: true, IsRunning: true, DebugEnabled: true},
		{HostType: model.HostTypeCLI, IsInjected: true},
		{HostType: model.HostTypeExtension, IsInjected: true},
		{HostType: model.HostTypeApp, State: model.HostCDPStateDebugDisabled},
	})
	if len(hosts) != 2 || hosts[0].HostType != model.HostTypeApp || hosts[1].HostType != model.HostTypeExtension || hosts[1].State != model.HostCDPStateReady {
		t.Fatalf("unexpected desktop targets: %v", hosts)
	}
	cfg := model.AppConfig{CustomHostPaths: map[string]string{"vscode": "client"}, CustomHostLaunchArgs: map[string]string{"vscode": "--verbose"}}
	if path, args := launchFields(cfg, "extension"); path != "client" || args != "--verbose" {
		t.Fatal("VS Code launch settings lost on read")
	}
	setLaunchFields(&cfg, "extension", "", "")
	if path, args := launchFields(cfg, "extension"); path != "" || args != "" {
		t.Fatal("stale VS Code arguments")
	}
	setExcluded(&cfg, "vscode", model.HostLaunchInjectionEnvHTTPProxy, true)
	setExcluded(&cfg, "extension", model.HostLaunchInjectionEnvNoProxy, true)
	setExcluded(&cfg, "app", model.HostLaunchInjectionEnvGateway, true)
	if !slices.Equal(cfg.HostLaunchExcludedInjections["extension"], []string{model.HostLaunchInjectionEnvHTTPProxy}) || len(cfg.HostLaunchExcludedInjections) != 1 {
		t.Fatal("incorrect host injection exclusions")
	}
	setExcluded(&cfg, "extension", model.HostLaunchInjectionEnvHTTPProxy, false)
	if len(cfg.HostLaunchExcludedInjections) != 0 {
		t.Fatal("exclusion was not cleared")
	}
}

func TestPresetsAndShortcuts(t *testing.T) {
	for _, p := range presets {
		added, active := togglePreset(model.DefaultPromptOptimizeInstructionZh, p.id, false)
		if active || added == model.DefaultPromptOptimizeInstructionEn {
			t.Fatalf("preset %s not applied", p.id)
		}
		if got, active := togglePreset("other\n"+added, p.id, true); !active || got != "other" {
			t.Fatalf("preset %s did not round trip", p.id)
		}
		if got, _ := togglePreset(added, p.id, true); promptText(got) != "" {
			t.Fatalf("preset %s did not restore default", p.id)
		}
	}
	for _, raw := range []string{"", "none", "F12", "Mod+Shift+KeyG", "Alt+Digit9", "Mod+Backquote", "Alt+BracketRight"} {
		if got := model.NormalizePromptOptimizeShortcut(shortcutCode(parseShortcut(raw))); got != raw {
			t.Errorf("%s -> %s", raw, got)
		}
	}
	if got := shortcutCode(ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyC}); got != "Mod+KeyC" || model.NormalizePromptOptimizeShortcut(got) != "" {
		t.Fatal("reserved shortcut was accepted")
	}
}

func TestSidebarRestoresLayoutAndRealWindows(t *testing.T) {
	cfg := model.ComposerHUDConfig{}
	layout := model.ComposerHUDSidebarConfig{Enabled: true, ShowPoolQuota: true, PoolFamily: "claude", PoolWindow: model.QuotaWindowFiveHour}
	applySidebar(&cfg, layout)
	applySidebar(&cfg, model.ComposerHUDSidebarConfig{Enabled: true})
	if !cfg.HidePoolQuota || cfg.EffectivePoolSidebar() != layout {
		t.Fatal("empty selection erased previous layout")
	}
	applySidebar(&cfg, model.DefaultComposerHUDSidebarConfig())
	if cfg.HidePoolQuota || cfg.PoolSidebar != nil {
		t.Fatal("default layout should inherit defaults")
	}
	c := controller{Page: &kit.Page{Lang: "en-US"}}
	got := c.quotaText([]model.ModelQuotaInfo{{Window: "5h", RemainingFraction: .65}, {Window: "5h", RemainingFraction: .000001}})
	if got != "5h 0.01%" {
		t.Fatalf("incorrect quota window: %s", got)
	}
}

func TestSpriteLayoutAndStageOverrides(t *testing.T) {
	slot := &model.ActiveComposerPetSlot{Builtin: true, DualSheet: true, RowsPerMode: 4, Stages: []model.ActiveComposerPetStage{{MinContextPct: 90}, {MinContextPct: 90}}}
	p := model.HostComposerPetPreview{Status: "supported", HostThemeMode: "dark", Pet: &model.ActiveComposerPet{Dark: slot}}
	selected, dark := petSlot(p, false)
	pic, err := spriteFor(p.Pet, selected, dark, 0).bitmap()
	if !dark || err != nil || pic == nil {
		t.Fatalf("could not decode embedded sprite: %v", err)
	}
	if _, err := (sprite{data: "file:///outside.png"}).bitmap(); err == nil {
		t.Fatal("accepted external sprite source")
	}
	defaults := currentPet(model.ComposerHUDConfig{}, slot)
	if defaults.low != 90 || defaults.high != 91 || defaults.custom {
		t.Fatal(defaults)
	}
	cfg := model.ComposerHUDConfig{PetStageThresholds: []int{20, 40, 60, 80}}
	prev := currentPet(cfg, slot)
	next := prev
	next.speed = 140
	next.apply(prev, &cfg)
	if !slices.Equal(cfg.PetStageThresholds, []int{20, 40, 60, 80}) || cfg.PetSpeedScale != 140 {
		t.Fatal("speed changed stage overrides")
	}
}

func TestPrivatePreviewAndModelChoices(t *testing.T) {
	c := &controller{Page: &kit.Page{Lang: "en-US", Private: true}}
	options := []model.TitleModelOption{{ID: "m1", IsDefault: true}, {ID: "m1"}, {ID: "m2", DisplayName: "owner@example.com", GroupName: "BYOK"}}
	ids, labels := c.modelLabels(options, false)
	if !slices.Equal(ids, []string{"", "m1", "m2"}) || labels[""] == labels["m1"] || strings.Contains(labels["m2"], "owner") {
		t.Fatal("model selection or privacy mismatch")
	}
	_, follow := c.modelLabels(options, true)
	if follow[""] != c.T("composerHudPredictionFollowOptimize") {
		t.Fatal("prediction lost follow option")
	}
	for _, raw := range []string{"--api-key value", "access_token=example", "http://name:pass@localhost", "Authorization: value"} {
		if c.safeText(raw) != "•••" {
			t.Fatal("credential was visible")
		}
	}
	data := sidebarData{email: "owner@example.com", pool: &model.ComposerHUDPoolQuota{Families: []model.ComposerHUDPoolFamily{{Family: "claude", Available: 2, Members: 3, Weekly: &model.ComposerHUDPoolWindow{Remaining: 128, Capacity: 200}}}}}
	lines := strings.Join(c.poolLines(model.DefaultComposerHUDSidebarConfig(), &data), " ")
	if strings.Contains(lines, "owner@") || !strings.Contains(lines, "128.00%") || !strings.Contains(lines, "2/3") {
		t.Fatal("pool preview lost real quota or privacy")
	}
}

func TestPetDialogWithoutHost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var c *controller
		tt := ui.NewTester(func() {
			page := kit.NewPage(&service.StudioService{}, nil, "en-US", true, nil)
			preview := model.HostComposerPetPreview{Status: "supported", ThemeName: "private-name", Pet: &model.ActiveComposerPet{Light: &model.ActiveComposerPetSlot{Builtin: true, Stages: []model.ActiveComposerPetStage{{MinContextPct: 30}, {MinContextPct: 80}}}}}
			c = &controller{Page: page, prefs: ui.NewSignal(&preferences{}), pet: ui.NewSignal(preview), dialog: ui.NewSignal("pet")}
			ui.DialogFor(c.dialog, c.openDialog)
		}, 1080, 700)
		defer tt.Close()
		tt.Frame()
		synctest.Wait()
		tt.Frame()
		if tt.HasText("private-name") || tt.HasText(c.T("themeImgDecodeFailed")) {
			t.Fatal("unexpected sprite preview")
		}
		if err := tt.Click(c.T("composerHudPetStagesSwitchCustom")); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click(c.T("composerHudPetScalePresetMedium")); err != nil {
			t.Fatal(err)
		}
		if !tt.HasText("125%") || !tt.HasText(c.T("composerHudPetStagesSwitchDefault")) {
			t.Fatal("draft did not reach preview")
		}
		// 未初始化存储的隔离服务应拒绝保存，原草稿仍可手动重试。
		tt.Advance(400 * time.Millisecond)
		synctest.Wait()
		tt.Frame()
		if c.saving() || !tt.HasText("125%") || !tt.HasText(c.T("composerHudOptimizeSaveBtn")) || !tt.HasText(c.T("commonError")) {
			t.Fatal("failed write lost draft or retry action")
		}
		if err := tt.Click(c.T("composerHudPetScalePresetLarge")); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyEscape)
		tt.Advance(time.Second)
		synctest.Wait()
		if c.dialog.Peek() != "" || c.saving() {
			t.Fatal("delayed save leaked after dismissal")
		}
		if u := tt.Untracked(); len(u) != 0 {
			t.Error(strings.Join(u, "\n"))
		}
	})
}

func TestNativePreferenceDialogs(t *testing.T) {
	var c *controller
	tt := ui.NewTester(func() {
		page := kit.NewPage(nil, nil, "zh-CN", false, nil)
		cfg := &preferences{hud: model.NormalizeComposerHUDConfig(model.ComposerHUDConfig{})}
		c = &controller{Page: page, prefs: ui.NewSignal(cfg), models: ui.NewSignalFunc([]model.TitleModelOption{{ID: "light", IsDefault: true}}, slices.Equal),
			hosts:   ui.NewSignalFunc([]model.HostCDPStatus{{HostType: model.HostTypeApp, State: model.HostCDPStateInjected}, {HostType: model.HostTypeIDE, State: model.HostCDPStateReady}, {HostType: model.HostTypeExtension, State: model.HostCDPStateDebugDisabled}}, slices.Equal),
			probing: ui.NewSignal(false), probeError: ui.NewSignal(""),
			pet: ui.NewSignal(model.HostComposerPetPreview{Status: "no_theme"}), dialog: ui.NewSignal("")}
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(c.render)
	}, 1080, 700)
	defer tt.Close()
	tt.Frame()
	click := func(key string) {
		t.Helper()
		if err := tt.Click(c.T(key)); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
	}
	click("composerHudStopAllBtn")
	if !tt.HasText(c.T("composerHudManualStopHint")) {
		t.Fatal("missing stop confirmation")
	}
	click("commonCancel")
	click("composerHudOptimizeSettingsBtn")
	click("composerHudOptimizeShortcutLabel")
	tt.Key(ui.Alt, ui.KeyG)
	if !tt.HasText(c.T("composerHudOptimizeShortcutWarnConflict")) {
		t.Fatal("shortcut was not recorded")
	}
	click("composerHudOptimizePresetEngineering")
	if !tt.HasText(c.T("composerHudOptimizePromptStatusCustom")) {
		t.Fatal("preset did not edit prompt")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !tt.HasText(c.T("providerDiscardConfirmTitle")) {
		t.Fatal("退出前应确认是否放弃未保存的提示词")
	}
	click("commonCancel")
	if !tt.HasText(c.T("composerHudOptimizePromptStatusCustom")) || c.dialog.Peek() != "prompt" {
		t.Fatal("取消退出后应保留自定义提示词")
	}
	click("composerHudOptimizeRestoreDefaultPromptBtn")
	click("commonConfirm")
	if !tt.HasText(c.T("composerHudOptimizePromptStatusDefault")) {
		t.Fatal("prompt not restored")
	}
	click("commonCancel")
	click("composerHudPoolCustomize")
	click("composerHudPoolItemPoolQuota")
	click("composerHudPoolItemHostAccount")
	click("composerHudPoolItemAccountQuota")
	if !tt.HasText(c.T("composerHudPoolSaveAndHideBtn")) {
		t.Fatal("missing empty selection warning")
	}
	click("commonCancel")
	if c.dialog.Peek() != "" {
		t.Fatal("dialog not closed")
	}
	if untracked := tt.Untracked(); len(untracked) != 0 {
		t.Error(strings.Join(untracked, "\n"))
	}
}

func TestQuickSettingsSharesEditors(t *testing.T) {
	var c *controller
	open := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		c = newController(kit.NewPage(nil, nil, "zh-CN", false, nil))
		c.prefs = ui.NewSignal(&preferences{hud: model.NormalizeComposerHUDConfig(model.ComposerHUDConfig{AutoInject: true})})
		c.pet = ui.NewSignal(model.HostComposerPetPreview{Status: "supported", Pet: &model.ActiveComposerPet{Light: &model.ActiveComposerPetSlot{Builtin: true}}})
		c.quickDialog(open, func(editPath func(string)) {
			ui.Button("host").OnClick(func() { editPath(model.HostTypeApp) })
		}, func() {})
	}, 1360, 760)
	defer tt.Close()
	tt.SetReduceMotion(true)
	tt.Frame()
	click := func(key string) {
		t.Helper()
		if err := tt.Click(c.T(key)); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		tt.Frame()
	}
	if err := tt.Click("host"); err != nil || c.dialog.Peek() != model.HostTypeApp {
		t.Fatal("client path did not open in the shared editor")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	click("composerHudDialogPrefsSection")
	for _, row := range []struct{ key, content string }{
		{"composerHudOptimizeSettingsBtn", "composerHudOptimizeCustomPromptLabel"},
		{"composerHudPoolCustomize", "composerHudPoolDefaultStateLabel"},
		{"composerHudPetTuneTitle", "composerHudPetSpeedLabel"},
	} {
		click(row.key)
		if !tt.HasText(c.T(row.content)) || tt.HasText(c.T("composerHudDialogPrefsSection")) {
			t.Fatalf("expected single editor for %s", row.key)
		}
		tt.MoveTo(ui.Point{X: 20, Y: 20})
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if auto, ok := tt.AccessByRole(ui.RoleSwitch, c.T("composerHudAutoInjectLabel")); !open.Peek() || !ok || !auto.Checked {
			t.Fatalf("%s did not return to preferences", row.key)
		}
	}
	click("composerHudDialogHostsSection")
	click("composerHudDialogPrefsSection")
	if files, ok := tt.AccessByRole(ui.RoleCheckBox, c.T("composerHudFileActionsLabel")); !ok || !files.Checked || len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Fatalf("preferences lost on tab switch: %v %v", tt.Untracked(), tt.OwnedWrites())
	}
}

func TestAuxiliaryDestinationFocusesComposerPreference(t *testing.T) {
	for _, target := range []string{"title", "optimize"} {
		t.Run(target, func(t *testing.T) {
			var c *controller
			tt := ui.NewTester(func() {
				p := kit.NewPage(nil, nil, "en-US", false, nil)
				p.Spotlight = ui.NewSignal(kit.SpotlightMark{ID: target, Seq: 1, At: ui.Current().Now()})
				c = newController(p)
				c.prefs = ui.NewSignal(&preferences{hud: model.NormalizeComposerHUDConfig(model.ComposerHUDConfig{})})
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(c.render)
			}, 1080, 700)
			defer tt.Close()
			tt.Frame()
			tt.Advance(time.Second)
			if c.Spotlight.Peek().ID != target {
				t.Fatal("composer lost its inherited preference spotlight")
			}
			label := c.T("settingsAiTitleModel")
			if target == "optimize" {
				label = c.T("composerHudOptimizeModelLabel")
			}
			row, found := tt.AccessNamed(label)
			if !found || row.Bounds.Y < 0 || row.Bounds.Y >= 700 {
				t.Fatalf("preference %s not scrolled into view: %+v", target, row)
			}
			if issues := append(tt.Untracked(), tt.OwnedWrites()...); len(issues) > 0 {
				t.Fatal(issues)
			}
		})
	}
}
