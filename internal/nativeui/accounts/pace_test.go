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
