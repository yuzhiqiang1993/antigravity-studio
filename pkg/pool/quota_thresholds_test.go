package pool

import (
	"context"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestIndependentQuotaThresholdsAdmission(t *testing.T) {
	for _, tc := range []struct {
		name             string
		weekly, fiveHour float64
		fiveMin, weekMin int
		window           string
		want             bool
	}{
		{"weekly override", .03, .11, 10, 2, "", true},
		{"five-hour override", .8, .08, 10, 2, "", false},
		{"exact weekly threshold", .02, .8, 10, 2, "", false},
		{"exact five-hour threshold", .8, .10, 10, 2, "", false},
		{"inherit five-hour", .03, .051, 0, 2, "", true},
		{"inherit weekly", .04, .11, 10, 0, "", false},
		{"weekly-only", .03, .8, 10, 2, model.QuotaWindowWeekly, true},
		{"five-hour-only", .8, .08, 10, 2, model.QuotaWindowFiveHour, false},
		{"positive rounded to zero", .004, .8, 10, 2, "", false},
		{"truly exhausted", 0, .8, 10, 2, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			acc := relayTestAccount("account", false)
			snap := relayTestQuota(acc.ID, "gemini", tc.weekly, tc.fiveHour)
			if tc.window == model.QuotaWindowWeekly {
				snap.Groups[0].Buckets = snap.Groups[0].Buckets[:1]
			} else if tc.window == model.QuotaWindowFiveHour {
				snap.Groups[0].Buckets = snap.Groups[0].Buckets[1:]
			}
			cfg := model.AccountPoolRelayConfig{CandidateMinPercent: 5, FiveHourMinPercent: tc.fiveMin, WeeklyMinPercent: tc.weekMin}
			healthy := relayTestAccount("healthy", false)
			quotas := map[string]model.AccountQuotaSnapshot{acc.ID: snap, healthy.ID: relayTestQuota(healthy.ID, "gemini", .8, .8)}
			got := FilterEligibleCandidates([]model.AccountInfo{acc, healthy}, quotas, model.AccountDecisionContext{ModelID: "gemini"}, cfg, nil, nil)
			found := false
			for _, candidate := range got {
				found = found || candidate.ID == acc.ID
			}
			if found != tc.want {
				t.Fatalf("admitted=%t, want %t", found, tc.want)
			}
		})
	}
}

func TestIndependentQuotaThresholdsDiagnosis(t *testing.T) {
	for _, tc := range []struct {
		name             string
		weekly, fiveHour float64
		want             LowQuotaScope
	}{
		{"only five-hour low", .03, .08, LowQuotaScopeFiveHour},
		{"only weekly low", .02, .8, LowQuotaScopeWeekly},
		{"both low", .02, .1, LowQuotaScopeBoth},
		{"rounded positive weekly", .004, .8, LowQuotaScopeWeekly},
	} {
		t.Run(tc.name, func(t *testing.T) {
			accounts := []model.AccountInfo{relayTestAccount("a", false), relayTestAccount("b", false)}
			quotas := map[string]model.AccountQuotaSnapshot{}
			for _, a := range accounts {
				quotas[a.ID] = relayTestQuota(a.ID, "gemini", tc.weekly, tc.fiveHour)
			}
			p := independentThresholdTestPool(t, accounts, quotas, model.StrategyFailoverRelay)
			diag := p.DiagnosePreflight("gemini", "gemini")
			if diag.Reason != model.PreflightNoAccountReasonAllBelowThreshold || diag.BelowThresholdScope != tc.want {
				t.Fatalf("diagnosis=%+v, want below threshold in %s", diag, tc.want)
			}
		})
	}
}

func independentThresholdTestPool(t *testing.T, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, strategy model.AccountSelectionStrategy) *AccountPool {
	t.Helper()
	cs, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if err := cs.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig = model.AccountPoolRelayConfig{Enabled: true, Strategy: strategy, CandidateMinPercent: 5, FiveHourMinPercent: 10, WeeklyMinPercent: 2}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(strategy))
	p.SetConfigStore(cs)
	t.Cleanup(p.Close)
	return p
}

func TestIndependentQuotaThresholdsRecovery(t *testing.T) {
	thresholds := model.QuotaThresholds{FiveHour: 10, Weekly: 2}
	for _, family := range []string{"gemini", "default", "quota/gemini"} {
		for _, tc := range []struct {
			name             string
			weekly, fiveHour float64
			want             bool
		}{
			{"healthy weekly override", .03, .11, true},
			{"five-hour below override", .8, .08, false},
			{"weekly at override", .02, .8, false},
			{"truly zero", 0, .8, false},
		} {
			t.Run(family+"/"+tc.name, func(t *testing.T) {
				ct := NewCooldownTracker()
				expireRelayTest429(ct, "a", family)
				snap := relayTestQuota("a", "gemini", tc.weekly, tc.fiveHour)
				ct.CleanRecovered(map[string]model.AccountQuotaSnapshot{"a": snap}, thresholds)
				want := tc.want
				if family == "quota/gemini" {
					want = tc.weekly > 0 && tc.fiveHour > 0
				}
				if got := !ct.IsCoolingDown("a", family); got != want {
					t.Fatalf("recovered=%t, want %t", got, want)
				}
			})
		}
	}
}

func TestIndependentQuotaThresholdsSelectionAndFallback(t *testing.T) {
	for _, strategy := range allPoolStrategies {
		t.Run(strategy, func(t *testing.T) {
			accounts := []model.AccountInfo{relayTestAccount("a", false), relayTestAccount("b", false)}
			quotas := map[string]model.AccountQuotaSnapshot{"a": relayTestQuota("a", "gemini", .03, .8), "b": relayTestQuota("b", "gemini", .8, .8)}
			later := time.Now().Add(6 * 24 * time.Hour).Unix()
			snap := quotas["b"]
			snap.Groups[0].Buckets[0].ResetTimeEpochSeconds = &later
			quotas["b"] = snap
			p := independentThresholdTestPool(t, accounts, quotas, strategy)
			dCtx := model.AccountDecisionContext{ModelID: "gemini", SessionID: "new", HostAccountID: "a"}
			got, err := p.SelectAccountWithContext(context.Background(), dCtx)
			if err != nil || got == nil || got.SelectedAccount.ID != "a" {
				t.Fatalf("eligible near-reset account was not selected: %+v, %v", got, err)
			}
			for _, a := range accounts {
				if err := p.accountStore.SaveQuotaSnapshot(a.ID, relayTestQuota(a.ID, "gemini", .01, .08)); err != nil {
					t.Fatal(err)
				}
			}
			got, err = p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{ModelID: "gemini", SessionID: "fallback", HostAccountID: "a"})
			if err != nil || (got != nil) != strategyAllowsRelaxed(strategy) {
				t.Fatalf("fallback decision=%+v, err=%v", got, err)
			}
		})
	}
}

func TestIndependentQuotaThresholdsTransientWait(t *testing.T) {
	for _, tc := range []struct {
		name             string
		weekly, fiveHour float64
		want             bool
	}{
		{"weekly override admits", .03, .8, true},
		{"five-hour override rejects", .8, .08, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			accounts := []model.AccountInfo{relayTestAccount("a", false), relayTestAccount("b", false)}
			quotas := map[string]model.AccountQuotaSnapshot{}
			for _, a := range accounts {
				quotas[a.ID] = relayTestQuota(a.ID, "gemini", tc.weekly, tc.fiveHour)
			}
			p := independentThresholdTestPool(t, accounts, quotas, model.StrategyFailoverRelay)
			for _, a := range accounts {
				p.MarkCooldown(a.ID, time.Minute, "gemini")
			}
			wait := p.TransientRateLimitWait(model.AccountDecisionContext{ModelID: "gemini"})
			if (wait > 0) != tc.want || wait > time.Minute {
				t.Fatalf("transient wait=%s, want positive=%t", wait, tc.want)
			}
		})
	}
}
