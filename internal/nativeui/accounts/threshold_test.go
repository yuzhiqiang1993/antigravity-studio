package accounts

import (
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestSeparateWindowThresholdsRefreshCards(t *testing.T) {
	q := &model.AccountQuotaSnapshot{Groups: []model.QuotaGroup{{Family: gemini, Buckets: []model.ModelQuotaInfo{
		{ID: "short", Window: model.QuotaWindowFiveHour, RemainingFraction: .12},
		{ID: "week", Window: model.QuotaWindowWeekly, RemainingFraction: .08},
	}}}}
	cfg := model.DefaultAccountPoolRelayConfig()
	cfg.SetQuotaThresholds(10, 2)
	old := &snapshot{relay: cfg}
	original := &entry{quota: q}
	original.windows[0] = familyWindows(q, gemini, cfg.QuotaThresholds())
	old.accounts = []*entry{original}
	if !original.windows[0].eligible {
		t.Fatal("12% short and 8% weekly must exceed their respective 10% and 2% thresholds")
	}
	next := &snapshot{relay: cfg}
	if got := next.prepareEntry(old, &entry{quota: q}, false); got != original {
		t.Fatal("unchanged thresholds should reuse the card")
	}
	next.relay.SetQuotaThresholds(10, 8)
	if got := next.prepareEntry(old, &entry{quota: q}, false); got == original || got.windows[0].eligible {
		t.Fatal("weekly threshold changes must rebuild the card and reject an equal balance")
	}
	next.relay.SetQuotaThresholds(12, 2)
	if familyWindows(q, gemini, next.relay.QuotaThresholds()).eligible {
		t.Fatal("5-hour balance equal to its threshold must remain ineligible")
	}
}

func TestPoolSummaryExplainsWindowThresholds(t *testing.T) {
	tt, v := isolatedView(t, false, "zh-CN")
	d := *v.data.Peek()
	d.pool = &model.ComposerHUDPoolQuota{Threshold: 10, FiveHourThreshold: 10, WeeklyThreshold: 2,
		Families: []model.ComposerHUDPoolFamily{{Family: gemini, Members: 1, Available: 1,
			FiveHour: &model.ComposerHUDPoolWindow{Remaining: 2, Capacity: 90}, Weekly: &model.ComposerHUDPoolWindow{Remaining: 6, Capacity: 98},
		}},
	}
	v.data.Set(&d)
	tt.Frame()
	if err := tt.Click(v.T("accountsPoolQuotaOverview")); err != nil {
		t.Fatal(err)
	}
	five, weekly := false, false
	for _, node := range tt.AccessAll() {
		five = five || node.Description == v.T("accountsPoolQuotaSchedulableUnitHint", "threshold", "10", "percent", "90")
		weekly = weekly || node.Description == v.T("accountsPoolQuotaSchedulableUnitHint", "threshold", "2", "percent", "98")
	}
	if !five || !weekly {
		t.Fatal("pool summary must explain the threshold used by each window")
	}
}

func TestPoolQuotaHoverAndDetailsShowTheSameBalances(t *testing.T) {
	tt, v := isolatedView(t, true, "zh-CN")
	tt.SetReduceMotion(true)
	d := *v.data.Peek()
	d.relay.SetQuotaThresholds(5, 2)
	d.pool = &model.ComposerHUDPoolQuota{Threshold: 5, FiveHourThreshold: 5, WeeklyThreshold: 2,
		Families: []model.ComposerHUDPoolFamily{{Family: gemini, Members: 8, Available: 8,
			FiveHour: &model.ComposerHUDPoolWindow{Remaining: 760, Capacity: 760, Reserved: 40},
			Weekly:   &model.ComposerHUDPoolWindow{Remaining: 784, Capacity: 784, Reserved: 16},
		}, {Family: claude, Members: 1, Available: 0,
			FiveHour: &model.ComposerHUDPoolWindow{Remaining: 0, Capacity: 95, Reserved: 5, WeeklyBlocked: 73},
			Weekly:   &model.ComposerHUDPoolWindow{Remaining: 0, Capacity: 98, Reserved: 1},
		}},
	}
	v.data.Set(&d)
	tt.Frame()
	check := func() {
		t.Helper()
		for _, label := range []string{v.T("accountsPoolQuotaActual"), v.T("accountsPoolQuotaReserved"), v.T("accountsPoolQuotaNet"), "800%", "40%", "16%", "760%", "784%"} {
			if !tt.HasText(label) {
				t.Errorf("missing pool breakdown %q", label)
			}
		}
		if tt.HasText(v.T("accountsPoolQuotaWeeklyBlocked")) {
			t.Fatal("unrestricted windows reported a weekly lock")
		}
	}
	trigger := v.T("accountsPoolQuotaOverview")
	if err := tt.Hover(trigger); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	check()
	if err := tt.Click(trigger); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	check()
	if err := tt.Click("Claude"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("78%") || !tt.HasText("73%") || !tt.HasText(v.T("accountsPoolQuotaWeeklyBlocked")) || tt.HasText("800%") {
		t.Fatal("weekly lock was hidden or the old family remained visible")
	}
}
