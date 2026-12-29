package accounts

import (
	"testing"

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
