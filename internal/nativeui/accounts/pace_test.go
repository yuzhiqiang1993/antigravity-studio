package accounts

import (
	"slices"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestReminderDoesNotSuggestBlockedOrStaleQuota(t *testing.T) {
	tt, v := isolatedView(t, false, "zh-CN")
	now := v.clock.Peek()
	d := *v.data.Peek()
	e := *d.accounts[0]
	d.accounts = slices.Clone(d.accounts)
	d.accounts[0] = &e
	e.quota = &model.AccountQuotaSnapshot{FetchedAt: now * 1000, Groups: []model.QuotaGroup{{Family: gemini, Buckets: []model.ModelQuotaInfo{
		{ID: "gemini-5h", Window: "5h", RemainingFraction: .6, ResetTimeEpochSeconds: new(now + 600)},
		{ID: "gemini-weekly", Window: "weekly", RemainingFraction: .8, ResetTimeEpochSeconds: new(now + 86400)},
	}}}}
	e.windows[0] = familyWindows(e.quota, gemini, d.relay.QuotaThresholds())
	v.data.Set(&d)
	tt.Advance(time.Second)
	label := v.T("accountsPaceSoon", "window", v.T("accountsQuotaFiveHour"), "left", "60.00%")
	if !tt.HasText(label) {
		t.Fatal("missing reminder")
	}
	v.serving.Set(&activity{cooldown: map[string][]string{e.ID: {"gemini"}}})
	tt.Frame()
	if tt.HasText(label) {
		t.Fatal("blocked reminder")
	}
	v.serving.Set(&activity{})
	v.clock.Set(now + 1)
	tt.Frame()
	if !tt.HasText(label) {
		t.Fatal("reminder not restored")
	}
	v.clock.Set(now + 600)
	tt.Frame()
	if tt.HasText(label) {
		t.Fatal("expired reminder")
	}
}

func TestActiveWindowUsageRequiresMatchingBucketAndReset(t *testing.T) {
	_, v := isolatedView(t, false, "zh-CN")
	key := activityKey{"0", gemini}
	end := v.clock.Peek() + 300
	q := &model.ModelQuotaInfo{Window: "5h", ID: "first", ResetTimeEpochSeconds: &end}
	live := &model.QuotaWindowLiveSnapshot{BucketID: "first", ResetAtEpochSec: &end, ObservedRequests: 4, ObservedTokens: 128, ObservedCostUSD: 1.879, PricingIncomplete: true}
	v.live.Set(map[activityKey]model.QuotaAccountWindowSample{key: {CurrentFiveHour: live}})
	if got := v.usageNumbers(v.liveWindow(key, q)); got.requests != "4" || got.cost != "≥$1.87" {
		t.Fatalf("incomplete price %+v", got)
	}
	q.ID = "other"
	if v.liveWindow(key, q) != nil {
		t.Fatal("different bucket")
	}
	q.ID = "first"
	q.ResetTimeEpochSeconds = new(end + 1)
	if v.liveWindow(key, q) != nil {
		t.Fatal("different period")
	}
	q.ResetTimeEpochSeconds = &end
	v.clock.Set(end)
	if v.liveWindow(key, q) != nil {
		t.Fatal("expired period")
	}
}
