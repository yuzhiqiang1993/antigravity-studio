package nativeui

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/accounts"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/relay"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestAccountsEditQuotaThresholds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, bus := windowService(t)
		cfg := model.DefaultAccountPoolRelayConfig()
		cfg.Enabled = false
		cfg.CandidateMinPercent = 7
		cfg.Strategy = model.StrategyStickySession
		cfg.RateLimitCooldownSeconds = 120
		if err := svc.SetRelayConfig(cfg, svc.GetConfig().ConfigRevision); err != nil {
			t.Fatal(err)
		}
		var p *kit.Page
		pages := []route{
			{"accounts", "navAccounts", "users", "", func(page *kit.Page) { p = page; accounts.View(p) }},
			{"relay", "accountsRelayConfigTitle", "waypoints", "accounts", relay.View},
		}
		tt := ui.NewTester(func() { mount(svc, bus, &atomic.Bool{}, pages, nil) }, 1280, 800)
		defer tt.Close()
		settle := func() {
			for range 5 {
				synctest.Wait()
				tt.Frame()
			}
			tt.Advance(time.Second)
		}
		click := func(label string) {
			t.Helper()
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
			settle()
		}
		open := func(five, weekly string) {
			t.Helper()
			click(p.T("accountsPoolThresholdPrefix") + " " + p.T("accountsPoolThresholdPair", "five", five, "weekly", weekly))
		}
		settle()
		open("7", "7")
		chooseThreshold(t, tt, p.T("accountsRelayWeeklyThresholdLabel"), "2%")
		bus.EmitQuotaUpdated(model.QuotaUpdateEvent{})
		settle()
		click(p.T("accountsRelaySaveAction"))
		got := svc.GetConfig().AccountPoolRelayConfig
		if got.QuotaThresholds() != (model.QuotaThresholds{FiveHour: 7, Weekly: 2}) || got.Enabled || got.Strategy != cfg.Strategy || got.RateLimitCooldownSeconds != 120 {
			t.Fatalf("editing the weekly threshold changed other settings: %+v", got)
		}
		open("7", "2")
		chooseThreshold(t, tt, p.T("accountsRelayThresholdLabel"), "10%")
		tt.Key(0, ui.KeyEscape)
		settle()
		if !tt.HasText(p.T("providerDiscardConfirmTitle")) {
			t.Fatal("Escape discarded the threshold draft without confirmation")
		}
		click(p.T("commonCancel")) // 先取消放弃，草稿仍可编辑。
		if draft, ok := tt.AccessByRole(ui.RolePopUpButton, p.T("accountsRelayThresholdLabel")); !ok || draft.Value != "10%" {
			t.Fatal("declining to discard lost the selected threshold")
		}
		click(p.T("commonCancel")) // 再从弹层的取消按钮放弃草稿。
		click(p.T("commonDiscardChanges"))

		click(p.T("accountsPoolConfigureBtnLabel"))
		five, ok := tt.AccessByRole(ui.RolePopUpButton, p.T("accountsRelayThresholdLabel"))
		if !ok || five.Value != "7%" {
			t.Fatal("the settings dialog lost the custom threshold or retained a cancelled edit")
		}
		chooseThreshold(t, tt, p.T("accountsRelayThresholdLabel"), "10%")
		click(p.T("accountsRelaySaveAction"))
		open("10", "2")
		click(p.T("accountsPoolThresholdBoth") + " 5%")
		click(p.T("accountsRelaySaveAction"))
		got = svc.GetConfig().AccountPoolRelayConfig
		if got.CandidateMinPercent != 5 || got.FiveHourMinPercent != 0 || got.WeeklyMinPercent != 0 {
			t.Fatalf("uniform preset did not restore the shared threshold: %+v", got)
		}

		open("5", "5")
		chooseThreshold(t, tt, p.T("accountsRelayThresholdLabel"), "15%")
		got.SetQuotaThresholds(8, 4)
		if err := svc.SetRelayConfig(got, svc.GetConfig().ConfigRevision); err != nil {
			t.Fatal(err)
		}
		settle()
		save, ok := tt.AccessByRole(ui.RoleButton, p.T("accountsRelaySaveAction"))
		if !ok || !save.Disabled || !tt.HasText(p.T("accountsRelayConfigStale")) {
			t.Fatal("a stale draft must not overwrite a more recent change")
		}
		click(p.T("accountsRelayConfigRefreshDraft"))
		click(p.T("commonDiscardChanges"))
		field, ok := tt.AccessByRole(ui.RolePopUpButton, p.T("accountsRelayThresholdLabel"))
		if !ok || field.Value != "8%" {
			t.Fatal("refresh did not load the latest threshold")
		}
		tt.Key(0, ui.KeyEscape)
		settle()
		if tt.HasText(p.T("accountsRelayWeeklyThresholdLabel")) || tt.HasText(p.T("providerDiscardConfirmTitle")) {
			t.Fatal("an unchanged draft must close without confirmation")
		}
	})
}

// 下拉菜单和统一预设有相同的百分比文字，按控件角色选择，避免误点预设。
func chooseThreshold(t *testing.T, tt *ui.Tester, label, value string) {
	t.Helper()
	field, ok := tt.AccessByRole(ui.RolePopUpButton, label)
	if !ok || field.Offscreen {
		t.Fatalf("threshold selector missing: %s", label)
	}
	tt.ClickAt(field.Bounds.Center())
	tt.Advance(300 * time.Millisecond)
	item, ok := tt.AccessByRole(ui.RoleListItem, value)
	if !ok || item.Offscreen {
		t.Fatalf("missing threshold option %s for %s", value, label)
	}
	tt.ClickAt(item.Bounds.Center())
	tt.Advance(300 * time.Millisecond)
}
