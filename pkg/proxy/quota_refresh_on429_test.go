package proxy

import (
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 周余量 0.4% 显示为 0%，但严格准入仍放行；429 后必须刷新配额，否则同号会在短冷却后被反复选中。
func TestQuotaRefreshOn429UsesRealRemainingFraction(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyResetFirst)
	var refreshed []string
	s.SetQuotaRefreshTrigger(func(accountID string, _ time.Time) { refreshed = append(refreshed, accountID) })

	for _, tc := range []struct {
		name     string
		fraction float64
		want     bool
	}{
		{"display zero but positive", .004, true},
		{"truly exhausted", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			refreshed = nil
			snap := proxyArgonQuota("primary", true)
			snap.Groups[0].Buckets[0].RemainingFraction = tc.fraction
			snap.Groups[0].Buckets[0].Percentage = 0
			if err := s.accountStore.SaveQuotaSnapshot("primary", snap); err != nil {
				t.Fatal(err)
			}
			s.triggerQuotaRefreshOn429("primary", "gemini-2.5-pro", time.Now())
			if got := len(refreshed) == 1; got != tc.want {
				t.Fatalf("refresh triggered=%v, want %v", got, tc.want)
			}
		})
	}
}
