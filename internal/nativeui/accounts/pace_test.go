package accounts

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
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

func TestCardUsageChoicesAndExpiration(t *testing.T) {
	tt, v := isolatedView(t, false, "zh-CN")
	e := v.data.Peek().accounts[0]
	q := e.windows[0].five
	v.live.Set(map[activityKey]model.QuotaAccountWindowSample{{e.ID, gemini}: {CurrentFiveHour: &model.QuotaWindowLiveSnapshot{
		BucketID: q.ID, ResetAtEpochSec: new(q.ResetUnix()), ObservedRequests: 33, ObservedTokens: 2500, ObservedCostUSD: 3.75,
	}}})
	tt.Frame()
	label := v.T("accountsLocalRequestCount", "count", "33")
	if tt.HasText(label) || v.prefs.Peek().showUsage() {
		t.Fatal("legacy layout changed")
	}
	if err := tt.Click(v.T("accountsCardViewButton")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	for _, key := range []string{"accountsCardViewModuleRequests", "accountsCardViewModuleTokens", "accountsCardViewModuleCost"} {
		if err := tt.Click(v.T(key)); err != nil {
			t.Fatal(err)
		}
		tt.Advance(100 * time.Millisecond)
	}
	pref := v.prefs.Peek()
	if !pref.requests || !pref.tokens || !pref.cost || cardPreferences(pref.config()) != pref {
		t.Fatal("settings round-trip failed")
	}
	if texts := strings.Join(tt.Texts(), " "); !strings.Contains(texts, label) || !strings.Contains(texts, "≈$3.75") {
		t.Fatalf("missing metrics: %s", texts)
	}
	v.clock.Set(q.ResetUnix())
	tt.Frame()
	if strings.Contains(strings.Join(tt.Texts(), " "), label) {
		t.Fatal("previous window still visible")
	}
}

func TestCardUsageRefreshCoalescesWhileVisible(t *testing.T) {
	bus := service.NewEventBus()
	var p *page
	reads := 0
	tt := ui.NewTester(func() {
		p = newPage(kit.NewPage(nil, bus, "zh-CN", false, nil))
		p.watchCardUsage(func() { reads++ })
	}, 420, 300)
	defer tt.Close()
	tt.Frame()
	burst := func() {
		for range 100 {
			bus.EmitQuotaUpdated(model.QuotaUpdateEvent{})
		}
		tt.Frame()
		p.clock.Set(p.clock.Peek() + 10)
		tt.Frame()
	}
	burst()
	if reads != 0 {
		t.Fatal("unused metrics refreshed")
	}
	p.prefs.Set(preferences{requests: true})
	tt.Frame()
	burst()
	if reads != 2 {
		t.Fatalf("expected enable + one batched read, got %d", reads)
	}
	tt.SetWindowHidden(true)
	tt.Frame()
	burst()
	tt.SetWindowHidden(false)
	tt.Frame()
	if reads != 2 {
		t.Fatal("hidden page collected updates")
	}
}
