package pool

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

var allPoolStrategies = []model.AccountSelectionStrategy{
	model.StrategyFailoverRelay, model.StrategyResetFirst, model.StrategyStickySession, model.StrategyRoundRobin,
}

func relayTestAccount(id string, active bool) model.AccountInfo {
	return model.AccountInfo{
		ID: id, Profile: model.AccountProfile{Email: id + "@example.invalid", Tier: model.TierPro},
		Tokens: model.OAuthTokens{AccessToken: "fictional-access-" + id, RefreshToken: "fictional-refresh-" + id,
			ExpiryTimestamp: time.Now().Add(time.Hour).Unix()},
		IsActive: active, Status: model.AccountStatusActive,
		GeminiStatus: model.ProviderStatusAvailable, ClaudeStatus: model.ProviderStatusAvailable,
	}
}

func relayTestQuota(id, family string, weekly, fiveHour float64) model.AccountQuotaSnapshot {
	reset := time.Now().Add(24 * time.Hour).Unix()
	return model.AccountQuotaSnapshot{AccountID: id, FetchedAt: 200, Groups: []model.QuotaGroup{{
		Family: family, Buckets: []model.ModelQuotaInfo{
			{ID: id + "-weekly", Family: &family, Window: model.QuotaWindowWeekly,
				RemainingFraction: weekly, Percentage: int(weekly * 100), IsExhausted: weekly <= 0, ResetTimeEpochSeconds: &reset},
			{ID: id + "-5h", Family: &family, Window: model.QuotaWindowFiveHour,
				RemainingFraction: fiveHour, Percentage: int(fiveHour * 100), IsExhausted: fiveHour <= 0, ResetTimeEpochSeconds: &reset},
		},
	}}}
}

func relayTestStore(t testing.TB, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot) *store.AccountStore {
	t.Helper()
	as, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if err := as.SaveAccounts(accounts); err != nil {
		t.Fatal(err)
	}
	for id, snap := range quotas {
		if err := as.SaveQuotaSnapshot(id, snap); err != nil {
			t.Fatal(err)
		}
	}
	return as
}

func TestUtilitySortingHealthyPoolPermutations(t *testing.T) {
	now := time.Now().Unix()
	accounts := []model.AccountInfo{relayTestAccount("A", false), relayTestAccount("B", false), relayTestAccount("C", false)}
	quotas := make(map[string]model.AccountQuotaSnapshot)
	for i, acc := range accounts {
		snap := relayTestQuota(acc.ID, "gemini", .1, .8)
		weeklyReset, fiveHourReset := now+24*3600, now+4*3600
		snap.Groups[0].Buckets[0].ResetTimeEpochSeconds = &weeklyReset
		snap.Groups[0].Buckets[1].ResetTimeEpochSeconds = &fiveHourReset
		switch acc.ID {
		case "B":
			weeklyReset = now + 48*3600
			snap.Groups[0].Buckets[0].RemainingFraction = 1
			snap.Groups[0].Buckets[0].Percentage = 100
		case "C":
			fiveHourReset = now + 2*3600
			snap.Groups[0].Buckets = snap.Groups[0].Buckets[1:]
			snap.Groups[0].Buckets[0].RemainingFraction = 1
			snap.Groups[0].Buckets[0].Percentage = 100
		}
		if !isEligibleForHealthyRoutingPool(&snap, "gemini", model.QuotaThresholds{FiveHour: 5, Weekly: 5}, now) || IsNearDeath(acc, &snap, "gemini", model.QuotaThresholds{FiveHour: 5, Weekly: 5}) {
			t.Fatalf("%s must qualify for the ordinary healthy tier", acc.ID)
		}
		if got, want := CombinedUrgencyScore(&snap, "gemini", now), []float64{35, 95, 50}[i]; got != want {
			t.Fatalf("%s combined score=%v, want %v", acc.ID, got, want)
		}
		quotas[acc.ID] = snap
	}
	for _, order := range [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		t.Run(accounts[order[0]].ID+accounts[order[1]].ID+accounts[order[2]].ID, func(t *testing.T) {
			input := []model.AccountInfo{accounts[order[0]], accounts[order[1]], accounts[order[2]]}
			healthy := FilterEligibleCandidates(input, quotas, model.AccountDecisionContext{ModelID: "gemini"}, model.AccountPoolRelayConfig{CandidateMinPercent: 5}, nil, nil)
			if len(healthy) != 3 {
				t.Fatalf("healthy candidates=%v, want all three", healthy)
			}
			got := SortAccountsByUtility(healthy, quotas, "gemini", model.QuotaThresholds{FiveHour: 5, Weekly: 5})
			for i, acc := range got {
				if acc.ID != accounts[i].ID {
					t.Fatalf("sorted=%s%s%s, want ABC", got[0].ID, got[1].ID, got[2].ID)
				}
			}
		})
	}
}

func TestNearDeathUtilityKeepsMissingWeeklyFractionAtZero(t *testing.T) {
	withWeekly := relayTestAccount("A", false)
	fiveHourOnly := relayTestAccount("B", false)
	weeklySnap := relayTestQuota(withWeekly.ID, "gemini", .02, .80)
	fiveHourSnap := relayTestQuota(fiveHourOnly.ID, "gemini", 0, .04)
	fiveHourSnap.Groups[0].Buckets = fiveHourSnap.Groups[0].Buckets[1:]
	if !IsNearDeath(withWeekly, &weeklySnap, "gemini", model.QuotaThresholds{FiveHour: 5, Weekly: 5}) || !IsNearDeath(fiveHourOnly, &fiveHourSnap, "gemini", model.QuotaThresholds{FiveHour: 5, Weekly: 5}) {
		t.Fatal("both accounts must be in the near-death tier")
	}
	got := SortAccountsByUtility(
		[]model.AccountInfo{fiveHourOnly, withWeekly},
		map[string]model.AccountQuotaSnapshot{withWeekly.ID: weeklySnap, fiveHourOnly.ID: fiveHourSnap},
		"gemini",
		model.QuotaThresholds{FiveHour: 5, Weekly: 5},
	)
	if len(got) != 2 || got[0].ID != withWeekly.ID || got[1].ID != fiveHourOnly.ID {
		t.Fatalf("sorted=%v, want weekly remainder before a missing weekly bucket", []string{got[0].ID, got[1].ID})
	}
}

func TestHealthyPoolUsesRealFiveHourThreshold(t *testing.T) {
	for _, tc := range []struct {
		name      string
		remaining float64
		exhausted bool
		eligible  bool
	}{
		{"rounded above threshold", .014, false, true},
		{"exact threshold", .01, false, false},
		{"exhausted flag", .014, true, false},
		{"invalid fraction", math.NaN(), false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate, healthy := relayTestAccount("candidate", false), relayTestAccount("healthy", false)
			snap := relayTestQuota(candidate.ID, "gemini", .8, .8)
			snap.Groups[0].Buckets[1].RemainingFraction = tc.remaining
			snap.Groups[0].Buckets[1].Percentage = 1
			snap.Groups[0].Buckets[1].IsExhausted = tc.exhausted
			if got := isEligibleForHealthyRoutingPool(&snap, "gemini", model.QuotaThresholds{FiveHour: 1, Weekly: 1}, time.Now().Unix()); got != tc.eligible {
				t.Fatalf("healthy admission=%t, want %t", got, tc.eligible)
			}
			quotas := map[string]model.AccountQuotaSnapshot{
				candidate.ID: snap,
				healthy.ID:   relayTestQuota(healthy.ID, "gemini", .8, .8),
			}
			// A healthy peer prevents the relaxed fallback from masking rejection.
			got := FilterEligibleCandidates([]model.AccountInfo{candidate, healthy}, quotas, model.AccountDecisionContext{ModelID: "gemini"}, model.AccountPoolRelayConfig{CandidateMinPercent: 1}, nil, nil)
			wantCount := 1
			if tc.eligible {
				wantCount = 2
			}
			if len(got) != wantCount || got[len(got)-1].ID != healthy.ID {
				t.Fatalf("healthy candidates=%v, want count=%d including healthy peer", got, wantCount)
			}
		})
	}
}

func (p *AccountPool) lastGaspForTest(
	host *model.AccountInfo, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot,
	cfg model.AccountPoolRelayConfig, dCtx model.AccountDecisionContext,
) *model.AccountSelectionDecision {
	remaining, opts, valid := prepareCandidateAdmission(nil, accounts, quotas, dCtx, cfg, p.cooldownTracker, p.circuitBreaker, true, true)
	if !valid {
		return nil
	}
	return p.selectLastGaspFallback(host, remaining, opts, effectivePoolStrategy(cfg, p.GetStrategy()), dCtx)
}

func TestLastGaspPreservesRoutingGuards(t *testing.T) {
	for _, strategy := range []model.AccountSelectionStrategy{model.StrategyStickySession, model.StrategyRoundRobin} {
		for _, guard := range []string{"claude restricted", "jio", "gemini promo", "no claude group", "error status", "standby status", "expired", "no credential", "forbidden snapshot", "error snapshot", "other host", "excluded", "cooldown", "breaker"} {
			t.Run(string(strategy)+"/"+guard, func(t *testing.T) {
				host, backup := relayTestAccount("host", true), relayTestAccount("backup", false)
				snap := relayTestQuota(backup.ID, "claude", .8, .8)
				cfg := model.AccountPoolRelayConfig{Enabled: true, Strategy: strategy, CandidateMinPercent: 5}
				dCtx := model.AccountDecisionContext{HostAccountID: host.ID, ModelID: "claude", SessionID: "session"}
				switch guard {
				case "claude restricted":
					backup.ClaudeStatus = model.ProviderStatusRestricted
				case "jio":
					backup.Tags = []string{"JiO"}
				case "gemini promo":
					snap.ProChannelTier = model.ProChannelPromoGemini
				case "no claude group":
					snap = relayTestQuota(backup.ID, "gemini", .8, .8)
				case "error status":
					backup.Status = model.AccountStatusError
				case "standby status":
					backup.Status = model.AccountStatusStandby
				case "expired":
					backup.Status = model.AccountStatusExpired
				case "no credential":
					backup.Tokens = model.OAuthTokens{}
				case "forbidden snapshot":
					snap.IsForbidden = true
				case "error snapshot":
					snap.IsError = true
				case "other host":
					dCtx.ActiveHostIDs = []string{host.ID, backup.ID}
				case "excluded":
					cfg.ExcludedAccountIDs = []string{backup.ID}
				}
				accounts := []model.AccountInfo{host, backup}
				quotas := map[string]model.AccountQuotaSnapshot{host.ID: relayTestQuota(host.ID, "claude", .8, .8), backup.ID: snap}
				cs, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
				if err != nil {
					t.Fatal(err)
				}
				config := cs.Get()
				config.AccountPoolRelayConfig = cfg
				if err := cs.Save(config); err != nil {
					t.Fatal(err)
				}
				p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(strategy), WithConfigStore(cs))
				p.MarkCooldown(host.ID, time.Hour, "claude")
				if guard == "cooldown" {
					p.MarkCooldown(backup.ID, time.Hour, "claude")
				}
				if guard == "breaker" {
					for range FailuresToTrip {
						p.circuitBreaker.RecordFailure(backup.ID, "claude", 500)
					}
				}
				if candidates := filterEligibleCandidates(accounts, quotas, dCtx, cfg, p.cooldownTracker, p.circuitBreaker, true, true); len(candidates) != 0 {
					t.Fatalf("fixture must have no eligible candidates: %+v", candidates)
				}
				if got := p.lastGaspForTest(&host, accounts, quotas, cfg, dCtx); got != nil {
					t.Fatalf("fallback bypassed %s: %+v", guard, got)
				}
				if got, err := p.SelectAccountWithContext(context.Background(), dCtx); err != nil || got != nil {
					t.Fatalf("public selection bypassed %s: %+v, err=%v", guard, got, err)
				}
			})
		}
	}
}

func TestLastGaspPreservesHostAndQuotaRelaxation(t *testing.T) {
	host, backup := relayTestAccount("host", true), relayTestAccount("backup", false)
	host.Tokens.RefreshToken = "" // The host may keep serving with only a valid access token.
	accounts := []model.AccountInfo{host, backup}
	quotas := map[string]model.AccountQuotaSnapshot{
		host.ID: relayTestQuota(host.ID, "gemini", .8, .01), backup.ID: relayTestQuota(backup.ID, "gemini", .8, .02),
	}
	p := NewAccountPool(nil)
	cfg := p.getRelayConfig()
	dCtx := model.AccountDecisionContext{HostAccountID: host.ID, ModelID: "gemini", ActiveHostIDs: []string{host.ID}}
	got := p.lastGaspForTest(&host, accounts, quotas, cfg, dCtx)
	if got == nil || got.SelectedAccount.ID != backup.ID || !got.IsRelayed {
		t.Fatalf("eligible low-quota backup must be preferred before host: %+v", got)
	}
	backup.Tokens.RefreshToken = ""
	accounts[1] = backup
	got = p.lastGaspForTest(&host, accounts, quotas, cfg, dCtx)
	if got == nil || got.SelectedAccount.ID != host.ID || got.IsRelayed {
		t.Fatalf("low-quota access-only host must remain a valid fallback when no backup qualifies: %+v", got)
	}
	p.MarkCooldown(host.ID, time.Hour, "gemini")
	if got := p.lastGaspForTest(&host, accounts, quotas, cfg, dCtx); got != nil {
		t.Fatalf("backup fallback must retain refresh-token requirement: %+v", got)
	}
}

func expireRelayTest429(ct *CooldownTracker, id, family string) {
	ct.Record429(id, family, time.Hour, 100)
	ct.mu.Lock()
	ct.cooldowns[cooldownKey(id, family)] = time.Now().Add(-time.Minute)
	ct.mu.Unlock()
}

func TestCleanRecoveredWindowRules(t *testing.T) {
	for _, family := range []string{"gemini", "default", ""} {
		for _, tc := range []struct {
			name             string
			weekly, fiveHour float64
			threshold        int
			want             bool
		}{
			{"low weekly", .01, .8, 5, false},
			{"fractional weekly below threshold", .001, .8, 5, false},
			{"exact weekly threshold", .05, .8, 5, false},
			{"weekly above threshold", .055, .8, 5, true},
			{"fractional 5h", .8, .055, 5, true},
			{"exact threshold", .8, .05, 5, false},
			{"below threshold", .8, .049, 5, false},
			{"zero weekly", 0, .8, 5, false},
			{"effective threshold rejects", .8, .04, 0, false},
			{"effective threshold rejects low weekly", .04, .8, 0, false},
			{"effective threshold accepts", .055, .055, 0, true},
			{"nan", .8, math.NaN(), 5, false},
			{"infinity", .8, math.Inf(1), 5, false},
			{"invalid fraction", .8, 1.1, 5, false},
		} {
			t.Run(family+"/"+tc.name, func(t *testing.T) {
				ct := NewCooldownTracker()
				expireRelayTest429(ct, "account", family)
				snap := relayTestQuota("account", "gemini", tc.weekly, tc.fiveHour)
				ct.CleanRecovered(map[string]model.AccountQuotaSnapshot{"account": snap}, (model.AccountPoolRelayConfig{CandidateMinPercent: tc.threshold}).QuotaThresholds())
				if got := !ct.IsCoolingDown("account", "gemini"); got != tc.want {
					t.Fatalf("recovered=%t, want %t", got, tc.want)
				}
			})
		}
	}
}

func TestCleanRecoveredPreservesSnapshotAndWindowCompatibility(t *testing.T) {
	for _, family := range []string{"gemini", "default"} {
		for _, tc := range []struct {
			name string
			want bool
		}{
			{"no snapshot", false}, {"no buckets", false}, {"error", false}, {"forbidden", false},
			{"same version", false}, {"older version", false}, {"cooldown active", false},
			{"weekly only", true}, {"5h only", true}, {"no reset time", true},
			{"models only", true}, {"another low 5h bucket", false}, {"low weekly bucket", false}, {"exhausted flag", false},
			{"other family exhausted", true},
		} {
			t.Run(family+"/"+tc.name, func(t *testing.T) {
				ct := NewCooldownTracker()
				expireRelayTest429(ct, "account", family)
				snap := relayTestQuota("account", "gemini", .055, .055)
				switch tc.name {
				case "no buckets":
					snap.Groups = nil
				case "error":
					snap.IsError = true
				case "forbidden":
					snap.IsForbidden = true
				case "same version":
					snap.FetchedAt = 100
				case "older version":
					snap.FetchedAt = 99
				case "cooldown active":
					ct.MarkCooldown("account", time.Hour, family)
				case "weekly only":
					snap.Groups[0].Buckets = snap.Groups[0].Buckets[:1]
				case "5h only":
					snap.Groups[0].Buckets = snap.Groups[0].Buckets[1:]
				case "no reset time":
					snap.Groups[0].Buckets[0].ResetTimeEpochSeconds = nil
				case "models only":
					snap.Models, snap.Groups = snap.Groups[0].Buckets, nil
				case "another low 5h bucket":
					q := snap.Groups[0].Buckets[1]
					q.ID = "another-model"
					q.RemainingFraction = .04
					snap.Groups[0].Buckets = append(snap.Groups[0].Buckets, q)
				case "low weekly bucket":
					snap.Groups[0].Buckets[0].RemainingFraction = .03
				case "exhausted flag":
					snap.Groups[0].Buckets[1].IsExhausted = true
				case "other family exhausted":
					other := relayTestQuota("account", "claude", 0, 0)
					snap.Groups = append(snap.Groups, other.Groups...)
				}
				quotas := map[string]model.AccountQuotaSnapshot{"account": snap}
				if tc.name == "no snapshot" {
					quotas = nil
				}
				ct.CleanRecovered(quotas, model.QuotaThresholds{FiveHour: 5, Weekly: 5})
				want := tc.want && !(family == "default" && tc.name == "other family exhausted")
				if got := !ct.IsCoolingDown("account", "gemini"); got != want {
					t.Fatalf("recovered=%t, want %t", got, want)
				}
			})
		}
	}
}

func TestLowWeeklyHostStaysFailoverUntilWeeklyAboveThreshold(t *testing.T) {
	host, backup := relayTestAccount("host", true), relayTestAccount("backup", false)
	quotas := map[string]model.AccountQuotaSnapshot{
		host.ID: relayTestQuota(host.ID, "gemini", .03, .98), backup.ID: relayTestQuota(backup.ID, "gemini", .8, .8),
	}
	as := relayTestStore(t, []model.AccountInfo{host, backup}, quotas)
	p := NewAccountPool(as)
	expireRelayTest429(p.cooldownTracker, host.ID, "gemini")
	got, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{HostAccountID: host.ID, ModelID: "gemini"})
	if err != nil || got == nil || got.SelectedAccount.ID != backup.ID || !got.IsRelayed {
		t.Fatalf("host with weekly below threshold must stay relayed to backup: %+v, err=%v", got, err)
	}

	// 周额度恢复高于默认阈值 5% 且快照版本前进后，主号应正常恢复。
	recovered := relayTestQuota(host.ID, "gemini", .06, .98)
	recovered.FetchedAt = 300
	if err := as.SaveQuotaSnapshot(host.ID, recovered); err != nil {
		t.Fatal(err)
	}
	got, err = p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{HostAccountID: host.ID, ModelID: "gemini"})
	if err != nil || got == nil || got.SelectedAccount.ID != host.ID || got.IsRelayed || got.Reason != "Selected primary host account" {
		t.Fatalf("eligible recovered host must restore once weekly exceeds threshold: %+v, err=%v", got, err)
	}
}

func TestAnnotateSuspendedReasonsQuotaLocks(t *testing.T) {
	host, backup := relayTestAccount("host", true), relayTestAccount("backup", false)
	dual := relayTestQuota(host.ID, "gemini", .8, .8)
	dual.Groups = append(dual.Groups, relayTestQuota(host.ID, "claude", .8, .8).Groups...)
	for _, tc := range []struct {
		name               string
		group, scope, want string
	}{
		{"gemini lock", "gemini", "gemini", model.SuspendedReasonQuotaLow},
		{"claude lock", "claude", "claude", model.SuspendedReasonQuotaLow},
		{"claude lock does not affect gemini", "gemini", "claude", ""},
		{"gemini lock does not affect claude", "claude", "gemini", ""},
	} {
		for _, expired := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/expired=%t", tc.name, expired), func(t *testing.T) {
				quotas := map[string]model.AccountQuotaSnapshot{
					host.ID: dual, backup.ID: relayTestQuota(backup.ID, tc.group, .8, .8),
				}
				p := NewAccountPool(relayTestStore(t, []model.AccountInfo{host, backup}, quotas))
				deadline := time.Now().Add(time.Hour)
				if expired {
					deadline = time.Now().Add(-time.Minute)
				}
				// The healthy snapshot predates the failure; elapsed time alone cannot clear its version lock.
				p.cooldownTracker.record429Until(host.ID, "quota/"+tc.scope, deadline, dual.FetchedAt)
				got := p.AnnotateSuspendedReasons([]model.RelayServingAssignment{{
					HostAccountID: host.ID, ServingAccountID: backup.ID, Family: tc.group, SchedulingGroup: tc.group,
				}})
				if len(got) != 1 || got[0].SuspendedReason != tc.want {
					t.Fatalf("scope=%s group=%s: assignments=%+v, want reason %q", tc.scope, tc.group, got, tc.want)
				}
			})
		}
	}
}

func TestAnnotateSuspendedReasonsPriority(t *testing.T) {
	for _, tc := range []struct {
		name, cooldown string
		quotaLock      bool
		strategy       model.AccountSelectionStrategy
		want           string
	}{
		{"snapshot low", "", false, model.StrategyFailoverRelay, model.SuspendedReasonQuotaLow},
		{"transient group with quota lock", "gemini", true, model.StrategyFailoverRelay, model.SuspendedReasonRateLimited},
		{"global account", "global", false, model.StrategyFailoverRelay, model.SuspendedReasonRateLimited},
		{"global account with quota lock", "global", true, model.StrategyFailoverRelay, model.SuspendedReasonRateLimited},
		{"reset first with cooldown and quota lock", "gemini", true, model.StrategyResetFirst, model.SuspendedReasonPreemptive},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, backup := relayTestAccount("host", true), relayTestAccount("backup", false)
			snap := relayTestQuota(host.ID, "gemini", .8, .01)
			p := NewAccountPool(relayTestStore(t, []model.AccountInfo{host, backup}, map[string]model.AccountQuotaSnapshot{host.ID: snap}), WithStrategy(tc.strategy))
			if tc.quotaLock {
				p.cooldownTracker.Record429(host.ID, "quota/gemini", time.Hour, snap.FetchedAt)
			}
			if tc.cooldown == "global" {
				p.MarkCooldown(host.ID, time.Hour)
			} else if tc.cooldown != "" {
				p.MarkCooldown(host.ID, time.Hour, tc.cooldown)
			}
			got := p.AnnotateSuspendedReasons([]model.RelayServingAssignment{{
				HostAccountID: host.ID, ServingAccountID: backup.ID, Family: "gemini", SchedulingGroup: "gemini",
			}})
			if len(got) != 1 || got[0].SuspendedReason != tc.want {
				t.Fatalf("assignments=%+v, want reason %q", got, tc.want)
			}
		})
	}
}

func TestStickyConcurrentFirstBinding(t *testing.T) {
	accounts := []model.AccountInfo{relayTestAccount("a", true), relayTestAccount("b", false)}
	for _, publicPool := range []bool{false, true} {
		t.Run(fmt.Sprintf("pool=%t", publicPool), func(t *testing.T) {
			p := NewAccountPool(relayTestStore(t, accounts, nil), WithStrategy(model.StrategyStickySession))
			s := p.GetStickySelector()
			for round := range 30 {
				start := make(chan struct{})
				results := make(chan string, 64)
				var wg sync.WaitGroup
				for worker := range 64 {
					wg.Go(func() {
						<-start
						dCtx := model.AccountDecisionContext{SessionID: fmt.Sprintf("session-%d", round), ModelID: "gemini"}
						if worker%2 != 0 {
							dCtx.SessionID += "::child"
						}
						var got *model.AccountSelectionDecision
						var err error
						if publicPool {
							got, err = p.SelectAccountWithContext(context.Background(), dCtx)
						} else {
							got, err = s.SelectAccount(context.Background(), accounts, nil, dCtx)
						}
						if err != nil || got == nil || got.SelectedAccount == nil {
							results <- "invalid"
							return
						}
						results <- got.SelectedAccount.ID
					})
				}
				close(start)
				wg.Wait()
				close(results)
				bound, ok := s.GetBoundAccount(fmt.Sprintf("session-%d", round), "gemini")
				if !ok {
					t.Fatal("concurrent session was not bound")
				}
				for id := range results {
					if id != bound {
						t.Fatalf("same session selected %q and %q", id, bound)
					}
				}
			}
		})
	}
}

func TestStickyPreservesAuxiliaryFamilyAndLRUSemantics(t *testing.T) {
	s := NewStickySessionAccountSelector()
	s.capacity = 2
	accounts := []model.AccountInfo{relayTestAccount("a", true), relayTestAccount("b", false)}
	s.BindSession("parent", "gemini", "a")
	s.BindSession("other", "gemini", "b")
	s.evictMap[s.makeKey("parent", "gemini")].Value.(*lruItem).updatedAt = time.Now().Add(-365 * 24 * time.Hour)
	got, err := s.SelectAccount(context.Background(), accounts, nil, model.AccountDecisionContext{SessionID: "parent::child", ModelID: "gemini"})
	if err != nil || got.SelectedAccount.ID != "a" {
		t.Fatalf("old parent binding was not retained: %+v, err=%v", got, err)
	}
	got, err = s.SelectAccount(context.Background(), accounts, nil, model.AccountDecisionContext{SessionID: "parent", ModelID: "claude", IsAuxiliaryTask: true})
	if err != nil || got.SelectedAccount.ID != "a" || len(s.CurrentBindings()) != 2 {
		t.Fatalf("auxiliary cross-family reuse changed binding: %+v, err=%v", got, err)
	}
	_, err = s.SelectAccount(context.Background(), accounts, nil, model.AccountDecisionContext{SessionID: "aux-only", IsAuxiliaryTask: true})
	if err != nil || len(s.CurrentBindings()) != 2 {
		t.Fatal("auxiliary task created a binding")
	}
	s.BindSession("new", "claude", "b")
	if _, ok := s.GetBoundAccount("other", "gemini"); ok {
		t.Fatal("LRU did not evict least recently used session")
	}
	if _, ok := s.GetBoundAccount("parent", "gemini"); !ok {
		t.Fatal("LRU evicted recently reused parent")
	}
	s.Clear()
	s.BindSession("parent", "gemini", "b")
	s.BindSession("parent", "claude", "b")
	s.InvalidateAccountFamily("b", "claude")
	if _, ok := s.GetBoundAccount("parent", "claude"); ok {
		t.Fatal("failed family binding survived")
	}
	if id, ok := s.GetBoundAccount("parent", "gemini"); !ok || id != "b" {
		t.Fatal("failure invalidation removed another family's binding")
	}
	got, err = s.SelectAccount(context.Background(), accounts[:1], nil, model.AccountDecisionContext{SessionID: "parent", ModelID: "gemini"})
	if err != nil || got.SelectedAccount.ID != "a" {
		t.Fatalf("unavailable sticky account was not replaced: %+v, err=%v", got, err)
	}
}

func TestFailoverBackupRankingMatchesRequestSelection(t *testing.T) {
	for _, criterion := range []string{"weekly reset", "weekly remaining", "five-hour remaining", "added at"} {
		t.Run(criterion, func(t *testing.T) {
			host := relayTestAccount("host", true)
			older, preferred := relayTestAccount("older", false), relayTestAccount("preferred", false)
			older.AddedAt, preferred.AddedAt = 1, 2
			olderQuota := relayTestQuota(older.ID, "gemini", .6, .6)
			preferredQuota := relayTestQuota(preferred.ID, "gemini", .6, .6)
			preferredQuota.Groups[0].Buckets[0].ResetTimeEpochSeconds = olderQuota.Groups[0].Buckets[0].ResetTimeEpochSeconds
			switch criterion {
			case "weekly reset":
				reset := time.Now().Add(time.Hour).Unix()
				preferredQuota.Groups[0].Buckets[0].ResetTimeEpochSeconds = &reset
			case "weekly remaining":
				preferredQuota.Groups[0].Buckets[0].RemainingFraction = .9
			case "five-hour remaining":
				preferredQuota.Groups[0].Buckets[1].RemainingFraction = .9
			case "added at":
				preferred.AddedAt = 0
			}
			quotas := map[string]model.AccountQuotaSnapshot{
				host.ID:  relayTestQuota(host.ID, "gemini", 0, .8),
				older.ID: olderQuota, preferred.ID: preferredQuota,
			}
			p := NewAccountPool(relayTestStore(t, []model.AccountInfo{host, older, preferred}, quotas))
			preview := p.GetRankedBackupCandidates(host.ID, "gemini")
			if len(preview) != 2 || preview[0].ID != preferred.ID {
				t.Fatalf("backup ranking differs: %+v", preview)
			}
			decision, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{HostAccountID: host.ID, ModelID: "gemini"})
			if err != nil || decision == nil || decision.SelectedAccount.ID != preferred.ID || !decision.IsRelayed || decision.Reason != "Primary unavailable; failover relayed to optimal backup account" {
				t.Fatalf("request selection differs: %+v, err=%v", decision, err)
			}
			p.BeginRelayAttempt(preferred.ID, "gemini", decision.Reservation).Cancel()
			p.selectors.ClearAll()
			p.CheckAndRestoreHostRelay()
			if serving := p.selectors.FindServingAccount(model.StrategyFailoverRelay, host.ID, "gemini"); serving != preferred.ID {
				t.Fatalf("background selection=%q, want %q", serving, preferred.ID)
			}
		})
	}
}

func TestPoolNormalizesLegacyExclusions(t *testing.T) {
	for _, strategy := range []model.AccountSelectionStrategy{model.StrategyFailoverRelay, model.StrategyResetFirst, model.StrategyStickySession, model.StrategyRoundRobin} {
		for _, exclusion := range []string{"id", "email"} {
			t.Run(string(strategy)+"/"+exclusion, func(t *testing.T) {
				host, backup := relayTestAccount("host", true), relayTestAccount("backup", false)
				quotas := map[string]model.AccountQuotaSnapshot{host.ID: relayTestQuota(host.ID, "gemini", .8, .8), backup.ID: relayTestQuota(backup.ID, "gemini", .8, .8)}
				cs, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
				if err != nil {
					t.Fatal(err)
				}
				cfg := cs.Get()
				value := "  " + backup.ID + "  "
				if exclusion == "email" {
					value = "  " + strings.ToUpper(backup.Profile.Email) + "  "
				}
				cfg.AccountPoolRelayConfig = model.AccountPoolRelayConfig{Enabled: true, Strategy: strategy, CandidateMinPercent: 5, ExcludedAccountIDs: []string{value, value}}
				if err := cs.Save(cfg); err != nil {
					t.Fatal(err)
				}
				p := NewAccountPool(relayTestStore(t, []model.AccountInfo{host, backup}, quotas), WithStrategy(strategy), WithConfigStore(cs))
				p.MarkCooldown(host.ID, time.Hour, "gemini")
				dCtx := model.AccountDecisionContext{HostAccountID: host.ID, ModelID: "gemini", SessionID: "session"}
				if got, err := p.SelectAccountWithContext(context.Background(), dCtx); err != nil || got != nil {
					t.Fatalf("excluded account selected: %+v, err=%v", got, err)
				}
				if got, err := p.SelectNextAfterFailure(context.Background(), host.ID, dCtx); err != nil || got != nil {
					t.Fatalf("excluded account selected after failure: %+v, err=%v", got, err)
				}
				if got := p.GetRankedBackupCandidates(host.ID, "gemini"); len(got) != 0 {
					t.Fatalf("excluded backup preview: %+v", got)
				}
				p.CheckAndRestoreHostRelay()
				for _, assignment := range p.GetActiveRelayAssignments() {
					if assignment.ServingAccountID == backup.ID {
						t.Fatalf("excluded relay assignment: %+v", assignment)
					}
				}
				cfg.AccountPoolRelayConfig.Enabled = false
				cfg.AccountPoolRelayConfig.ExcludedAccountIDs = []string{host.Profile.Email, value}
				if err := cs.Save(cfg); err != nil {
					t.Fatal(err)
				}
				got, err := p.SelectAccountWithContext(context.Background(), dCtx)
				if err != nil || got == nil || got.SelectedAccount.ID != host.ID || got.IsRelayed || got.Strategy != "" || got.Reservation != nil {
					t.Fatalf("disabled scheduling did not bypass pool state: %+v, err=%v", got, err)
				}
			})
		}
	}
}

type disabledQuotaReadGuard struct {
	store.QuotaStore
	t *testing.T
}

func (s disabledQuotaReadGuard) GetAllSnapshots(context.Context) (map[string]model.AccountQuotaSnapshot, error) {
	s.t.Error("disabled scheduling read quota snapshots")
	return nil, nil
}

func TestDisabledSchedulingUsesOnlyCurrentHostWithoutAdmission(t *testing.T) {
	for _, strategy := range allPoolStrategies {
		for _, single := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/single=%t", strategy, single), func(t *testing.T) {
				host, other := relayTestAccount("host", true), relayTestAccount("other", false)
				host.Tokens = model.OAuthTokens{}
				host.Status = model.AccountStatusExpired
				accounts := []model.AccountInfo{host}
				if !single {
					accounts = append(accounts, other)
				}
				cs, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
				if err != nil {
					t.Fatal(err)
				}
				if err := cs.Update(func(cfg *model.AppConfig) error {
					cfg.AccountPoolRelayConfig.Enabled = false
					cfg.AccountPoolRelayConfig.Strategy = strategy
					cfg.AccountPoolRelayConfig.ExcludedAccountIDs = []string{host.ID, other.ID}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
				runtimeStrategy := model.StrategyFailoverRelay
				if strategy == runtimeStrategy {
					runtimeStrategy = model.StrategyStickySession
				}
				p := NewAccountPool(relayTestStore(t, accounts, nil), WithConfigStore(cs), WithStrategy(runtimeStrategy), WithQuotaStore(disabledQuotaReadGuard{t: t}), WithParentSessionResolver(func(string) string {
					t.Error("disabled scheduling resolved parent session")
					return ""
				}))
				p.cooldownTracker.MarkCooldown(host.ID, time.Hour)
				groups := []string{"gemini", "claude"}
				generations := make(map[string]uint64)
				for _, group := range groups {
					entry := p.circuitBreaker.getEntry(host.ID, group)
					entry.state = model.CircuitBreakerHalfOpen
					entry.halfOpenProbeLeased = group == "claude"
					generations[group] = entry.generation
				}
				failover := p.selectors.Get(model.StrategyFailoverRelay).(*FailoverRelayAccountSelector)
				reset := p.selectors.Get(model.StrategyResetFirst).(*ResetFirstAccountSelector)
				rr := p.selectors.Get(model.StrategyRoundRobin).(*SWRRAccountSelector)
				seed := func() {
					failover.SetServingAccount(host.ID, "gemini", other.ID)
					reset.SetServingAccount(host.ID, "gemini", other.ID)
					p.GetStickySelector().BindSession("parent", "gemini", other.ID)
					rr.currentWeights["gemini:"+other.ID] = 10
				}
				assertCleared := func() {
					t.Helper()
					if len(failover.GetServingMap()) != 0 || len(reset.GetServingMap()) != 0 || len(p.GetSessionServingAccounts()) != 0 || len(rr.currentWeights) != 0 {
						t.Fatal("disabled scheduling retained selector state")
					}
				}
				for _, requested := range []string{"gemini-2.5-pro", "claude-sonnet", testGeminiModel} {
					dCtx := model.AccountDecisionContext{HostAccountID: host.ID, HostAccountEmail: other.Profile.Email, ModelID: requested, SessionID: "parent::child", FailedAccountIDs: []string{host.ID, other.ID}}
					seed()
					got, err := p.SelectAccountWithContext(context.Background(), dCtx)
					if err != nil || got == nil || got.SelectedAccount.ID != host.ID || got.Strategy != "" || got.IsRelayed || got.Reservation != nil || !strings.Contains(got.Reason, "disabled") {
						t.Fatalf("disabled %s routed through scheduling: %+v %v", requested, got, err)
					}
					assertCleared()
					seed()
					if got, err := p.SelectNextAfterFailure(context.Background(), host.ID, dCtx); got != nil || err != nil {
						t.Fatal("disabled scheduling reselected after failure")
					}
					assertCleared()
					seed()
					if reservation, ok := p.AcquireRetryLease(host.ID, dCtx); !ok || reservation != nil {
						t.Fatal("disabled host retry acquired a pool lease")
					}
					if reservation, ok := p.AcquireRetryLease(other.ID, dCtx); ok || reservation != nil {
						t.Fatal("disabled retry crossed accounts")
					}
					assertCleared()
					seed()
					if account, relayed := p.SelectControlPlaneAccount(dCtx); account == nil || account.ID != host.ID || relayed {
						t.Fatal("disabled control plane reused serving account")
					}
					assertCleared()
					seed()
					p.CheckAndRestoreHostRelay()
					assertCleared()
				}
				for _, dCtx := range []model.AccountDecisionContext{
					{HostAccountID: "missing"},
					{HostAccountEmail: "missing@example.invalid"},
					{HostAccountID: "missing", HostAccountEmail: host.Profile.Email},
				} {
					if got, err := p.SelectAccountWithContext(context.Background(), dCtx); got != nil || err != ErrRoutingDenied {
						t.Fatal("unknown explicit host fell back to another account")
					}
					if got, relayed := p.SelectControlPlaneAccount(dCtx); got != nil || relayed {
						t.Fatal("unknown control-plane host fell back")
					}
					if reservation, ok := p.AcquireRetryLease(host.ID, dCtx); ok || reservation != nil {
						t.Fatal("unknown retry host crossed accounts")
					}
				}
				if got, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{}); err != nil || got == nil || got.SelectedAccount.ID != host.ID {
					t.Fatal("legacy host inference changed")
				}
				emailHost := host
				if !single {
					emailHost = other
				}
				emailCtx := model.AccountDecisionContext{HostAccountEmail: strings.ToUpper(emailHost.Profile.Email)}
				if got, err := p.SelectAccountWithContext(context.Background(), emailCtx); err != nil || got == nil || got.SelectedAccount.ID != emailHost.ID {
					t.Fatal("explicit host email was ignored")
				}
				if reservation, ok := p.AcquireRetryLease(emailHost.ID, emailCtx); !ok || reservation != nil {
					t.Fatal("email host retry was rejected")
				}
				for _, group := range groups {
					entry := p.circuitBreaker.getEntry(host.ID, group)
					if entry.state != model.CircuitBreakerHalfOpen || entry.generation != generations[group] || entry.halfOpenProbeLeased != (group == "claude") {
						t.Fatal("disabled routing changed breaker/probe state")
					}
				}
				if p.GetStrategy() != runtimeStrategy || p.bindingStrategy != runtimeStrategy || len(p.telemetryTracker.stats) != 0 {
					t.Fatal("disabled routing synchronized strategy or emitted feedback")
				}
				// Cleanup is required even if all managed accounts have already been removed.
				empty := NewAccountPool(nil, WithConfigStore(cs), WithQuotaStore(disabledQuotaReadGuard{t: t}))
				empty.GetStickySelector().BindSession("old", "gemini", other.ID)
				empty.CheckAndRestoreHostRelay()
				if len(empty.GetSessionServingAccounts()) != 0 {
					t.Fatal("disabled empty pool retained bindings")
				}
			})
		}
	}
}

func TestSWRRPreservesDebtAcrossCandidateSubsets(t *testing.T) {
	accounts := []model.AccountInfo{relayTestAccount("a", true), relayTestAccount("b", false), relayTestAccount("c", false)}
	quotas := make(map[string]model.AccountQuotaSnapshot)
	for _, acc := range accounts {
		snap := geminiModelTestQuota(acc.ID, .8, 48*time.Hour)
		if acc.ID != "a" {
			for i := range snap.Models {
				if snap.Models[i].ID == "gemini-4-argon-medium" {
					snap.Models[i].Disabled = true
				}
			}
		}
		quotas[acc.ID] = snap
	}
	p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(model.StrategyRoundRobin))
	selectOne := func(modelID string) string {
		t.Helper()
		got, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{ModelID: modelID, HostAccountID: "a"})
		if err != nil || got == nil || got.SelectedAccount == nil {
			t.Fatalf("selection: %+v %v", got, err)
		}
		p.BeginRelayAttempt(got.SelectedAccount.ID, modelID, got.Reservation).Cancel()
		return got.SelectedAccount.ID
	}
	for _, interleaved := range []bool{false, true} {
		p.selectors.Get(model.StrategyRoundRobin).(*SWRRAccountSelector).Clear()
		counts := make(map[string]int)
		for range 30 {
			counts[selectOne(testGeminiModel)]++
			if interleaved && selectOne("gemini-4-argon-medium") != "a" {
				t.Fatal("subset permission was bypassed")
			}
		}
		for _, acc := range accounts {
			if counts[acc.ID] != 10 {
				t.Fatalf("interleaved=%t counts=%v; temporary absence must retain debt", interleaved, counts)
			}
		}
	}
}

func TestRoundRobinQuotaRefreshPreservesParentBinding(t *testing.T) {
	accounts := []model.AccountInfo{relayTestAccount("a", true), relayTestAccount("b", false)}
	quotas := map[string]model.AccountQuotaSnapshot{"a": geminiModelTestQuota("a", .8, 48*time.Hour), "b": geminiModelTestQuota("b", .8, 48*time.Hour)}
	p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(model.StrategyRoundRobin))
	dCtx := model.AccountDecisionContext{ModelID: testGeminiModel, SessionID: "parent", HostAccountID: "a"}
	parent, err := p.SelectAccountWithContext(context.Background(), dCtx)
	if err != nil || parent == nil {
		t.Fatal(parent, err)
	}
	p.CheckAndRestoreHostRelay()
	if id, ok := p.GetStickySelector().GetBoundAccount("parent", "gemini"); !ok || id != parent.SelectedAccount.ID {
		t.Fatal("quota refresh cleared RR parent affinity")
	}
	dCtx.SessionID = "parent::child"
	child, err := p.SelectAccountWithContext(context.Background(), dCtx)
	if err != nil || child == nil || child.SelectedAccount.ID != parent.SelectedAccount.ID {
		t.Fatalf("child=%+v parent=%+v err=%v", child, parent, err)
	}
}

type pausedRoundRobinSelector struct {
	*SWRRAccountSelector
	entered chan struct{}
	resume  chan struct{}
}

func (s *pausedRoundRobinSelector) SelectAccount(ctx context.Context, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, dCtx model.AccountDecisionContext) (*model.AccountSelectionDecision, error) {
	close(s.entered)
	<-s.resume
	return s.SWRRAccountSelector.SelectAccount(ctx, accounts, quotas, dCtx)
}

func TestStrategySwitchSerializesSelectorCommit(t *testing.T) {
	accounts := []model.AccountInfo{relayTestAccount("a", true), relayTestAccount("b", false)}
	quotas := map[string]model.AccountQuotaSnapshot{"a": geminiModelTestQuota("a", .8, 96*time.Hour), "b": geminiModelTestQuota("b", .8, 48*time.Hour)}
	sticky := NewStickySessionAccountSelector()
	paused := &pausedRoundRobinSelector{SWRRAccountSelector: NewSWRRAccountSelector(nil, sticky), entered: make(chan struct{}), resume: make(chan struct{})}
	var once sync.Once
	release := func() { once.Do(func() { close(paused.resume) }) }
	defer release()
	p := NewAccountPool(relayTestStore(t, accounts, quotas), WithSelector(sticky), WithSelector(paused), WithStrategy(model.StrategyRoundRobin))
	dCtx := model.AccountDecisionContext{ModelID: testGeminiModel, SessionID: "parent", HostAccountID: "a"}
	selected := make(chan struct{})
	var old *model.AccountSelectionDecision
	var oldErr error
	go func() {
		old, oldErr = p.SelectAccountWithContext(context.Background(), dCtx)
		close(selected)
	}()
	<-paused.entered
	switched := make(chan struct{})
	go func() { p.SetStrategy(model.StrategyStickySession); close(switched) }()
	select {
	case <-switched:
		t.Fatal("strategy reset passed an unfinished selector commit")
	case <-time.After(20 * time.Millisecond):
	}
	release()
	<-selected
	<-switched
	if oldErr != nil || old == nil || old.SelectedAccount.ID != "a" {
		t.Fatalf("old RR selection: %+v %v", old, oldErr)
	}
	for range 2 {
		got, err := p.SelectAccountWithContext(context.Background(), dCtx)
		if err != nil || got == nil || got.Strategy != model.StrategyStickySession || got.SelectedAccount.ID != "b" {
			t.Fatalf("old RR overwrote the new sticky binding: %+v %v", got, err)
		}
	}
	if len(paused.currentWeights) != 0 {
		t.Fatal("strategy reset retained old RR weights")
	}
}

func TestDelayedStrategyApplyPreservesAlreadyCommittedBindings(t *testing.T) {
	accounts := []model.AccountInfo{relayTestAccount("a", true), relayTestAccount("b", false)}
	quotas := map[string]model.AccountQuotaSnapshot{"a": geminiModelTestQuota("a", .8, 96*time.Hour), "b": geminiModelTestQuota("b", .8, 48*time.Hour)}
	cs, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if err := cs.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.Enabled = true
		cfg.AccountPoolRelayConfig.Strategy = model.StrategyRoundRobin
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	p := NewAccountPool(relayTestStore(t, accounts, quotas), WithConfigStore(cs), WithStrategy(model.StrategyRoundRobin))
	if err := cs.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.Strategy = model.StrategyStickySession
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// New requests apply the committed config before its runtime callback arrives.
	for _, session := range []string{"first", "second"} {
		got, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{ModelID: testGeminiModel, SessionID: session})
		if err != nil || got == nil || got.Strategy != model.StrategyStickySession {
			t.Fatal(got, err)
		}
	}
	before := p.GetSessionServingAccounts()
	p.SetStrategy(model.StrategyRoundRobin)
	after := p.GetSessionServingAccounts()
	if len(before) != 2 || len(after) != len(before) {
		t.Fatalf("delayed apply cleared new bindings: %v -> %v", before, after)
	}
	for key, accountID := range before {
		if after[key] != accountID {
			t.Fatalf("binding %s changed on delayed apply", key)
		}
	}
}

func TestStrategySwitchDoesNotHoldSelectorLockDuringParentLookup(t *testing.T) {
	accounts := []model.AccountInfo{relayTestAccount("a", true), relayTestAccount("b", false)}
	quotas := map[string]model.AccountQuotaSnapshot{"a": geminiModelTestQuota("a", .8, 96*time.Hour), "b": geminiModelTestQuota("b", .8, 48*time.Hour)}
	entered, resume := make(chan struct{}), make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(resume) }) }
	defer release()
	var p *AccountPool
	calls := 0
	p = NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(model.StrategyRoundRobin), WithParentSessionResolver(func(string) string {
		calls++
		if p.selectorMu.TryLock() {
			p.selectorMu.Unlock()
		} else {
			t.Error("parent lookup ran under selectorMu")
		}
		if calls == 1 {
			close(entered)
			<-resume
		}
		return ""
	}))
	selected := make(chan struct{})
	var got *model.AccountSelectionDecision
	var err error
	go func() {
		got, err = p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{ModelID: testGeminiModel, SessionID: "parent"})
		close(selected)
	}()
	<-entered
	switched := make(chan struct{})
	go func() { p.SetStrategy(model.StrategyStickySession); close(switched) }()
	select {
	case <-switched:
	case <-time.After(2 * time.Second):
		t.Fatal("strategy switch waited for parent-session I/O")
	}
	release()
	<-selected
	if err != nil || got == nil || got.Strategy != model.StrategyStickySession || got.SelectedAccount.ID != "b" || calls != 1 {
		t.Fatalf("stale strategy or repeated lookup: %+v %v calls=%d", got, err, calls)
	}
}

func TestFailoverConcurrentFirstElectionAcrossQuotaSnapshots(t *testing.T) {
	accounts := []model.AccountInfo{relayTestAccount("a", false), relayTestAccount("b", false)}
	// A nontrivial candidate set widens the original check/sort/commit gap without production hooks.
	for i := range 10000 {
		accounts = append(accounts, model.AccountInfo{ID: fmt.Sprintf("other-%05d", i)})
	}
	oldA, newA := relayTestQuota("a", "gemini", .8, .8), relayTestQuota("a", "gemini", .8, .8)
	b := relayTestQuota("b", "gemini", .8, .8)
	oldReset, newReset, bReset := time.Now().Add(time.Hour).Unix(), time.Now().Add(3*time.Hour).Unix(), time.Now().Add(2*time.Hour).Unix()
	oldA.Groups[0].Buckets[0].ResetTimeEpochSeconds = &oldReset
	newA.Groups[0].Buckets[0].ResetTimeEpochSeconds = &newReset
	b.Groups[0].Buckets[0].ResetTimeEpochSeconds = &bReset
	snapshots := []map[string]model.AccountQuotaSnapshot{{"a": oldA, "b": b}, {"a": newA, "b": b}}
	s := NewFailoverRelayAccountSelector()
	for range 10 {
		s.Clear()
		start := make(chan struct{})
		results := make(chan string, 2)
		var wg sync.WaitGroup
		for _, quotas := range snapshots {
			wg.Go(func() {
				<-start
				got, err := s.SelectAccount(context.Background(), accounts, quotas, model.AccountDecisionContext{ModelID: "gemini", HostAccountID: "host"})
				if err != nil || got == nil {
					results <- "invalid"
					return
				}
				results <- got.SelectedAccount.ID
			})
		}
		close(start)
		wg.Wait()
		close(results)
		bound := s.GetServingAccount("host", "gemini")
		for id := range results {
			if bound == "" || id != bound {
				t.Fatalf("overlapping elections returned %s and %s", id, bound)
			}
		}
	}
}

func TestRequestFailuresAreExcludedBeforeQuotaTiersAndProbeAdmission(t *testing.T) {
	for _, requested := range []string{"gemini-2.5-pro", "claude-sonnet", testGeminiModel} {
		for _, strategy := range allPoolStrategies {
			t.Run(requested+"/"+strategy, func(t *testing.T) {
				accounts := []model.AccountInfo{relayTestAccount("a", true), relayTestAccount("b", false), relayTestAccount("c", false)}
				quotas := make(map[string]model.AccountQuotaSnapshot)
				for _, acc := range accounts {
					remaining := .8
					if acc.ID == "b" {
						remaining = .01
					}
					snap := relayTestQuota(acc.ID, ResolveModelFamily(requested), .8, remaining)
					snap.Models = []model.ModelQuotaInfo{{ID: requested}}
					quotas[acc.ID] = snap
				}
				p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(strategy))
				group := ResolveQuotaFamily(requested)
				entry := p.circuitBreaker.getEntry("a", group)
				entry.state = model.CircuitBreakerHalfOpen
				dCtx := model.AccountDecisionContext{ModelID: requested, HostAccountID: "a", FailedAccountIDs: []string{"c"}}
				got, err := p.SelectNextAfterFailure(context.Background(), "a", dCtx)
				relaxed := strategy == model.StrategyStickySession || strategy == model.StrategyRoundRobin
				check := func(got *model.AccountSelectionDecision, err error) {
					t.Helper()
					if err != nil || (got != nil) != relaxed || (got != nil && got.SelectedAccount.ID != "b") {
						t.Fatalf("failed healthy accounts blocked relaxed tier: %+v %v", got, err)
					}
				}
				check(got, err)
				dCtx.FailedAccountIDs = []string{"a", "c"}
				got, err = p.SelectAccountWithContext(context.Background(), dCtx)
				check(got, err)
				if _, ok := p.AcquireRetryLease("a", dCtx); ok {
					t.Fatal("same-account retry ignored failure set")
				}
				if _, ok := p.AcquireRetryLease("c", dCtx); ok {
					t.Fatal("retry ignored earlier failed account")
				}
				if entry.halfOpenProbeLeased {
					t.Fatal("failed account acquired a probe")
				}
				if relaxed {
					fallback := p.lastGaspForTest(&accounts[0], accounts, quotas, p.getRelayConfig(), dCtx)
					if fallback == nil || fallback.SelectedAccount.ID != "b" {
						t.Fatal("fallback ignored request failure set")
					}
				}
				// With no remaining positive quota, rejecting fallback must not leak the failed host probe.
				snap := quotas["b"]
				for gi := range snap.Groups {
					for bi := range snap.Groups[gi].Buckets {
						snap.Groups[gi].Buckets[bi].IsExhausted = true
					}
				}
				if err := p.accountStore.SaveQuotaSnapshot("b", snap); err != nil {
					t.Fatal(err)
				}
				got, err = p.SelectNextAfterFailure(context.Background(), "a", dCtx)
				if err != nil || got != nil || entry.halfOpenProbeLeased {
					t.Fatalf("rejected fallback leaked probe: %+v %v", got, err)
				}
			})
		}
	}
}

func TestGeminiRestrictedFilteredFromStandardGeminiRouting(t *testing.T) {
	acc := relayTestAccount("restricted-gemini", true)
	acc.GeminiStatus = model.ProviderStatusRestricted
	snap := relayTestQuota("restricted-gemini", "gemini", 0.8, 0.8)

	// 普通 Gemini 应该被 passStage1ProviderMatch 拦截
	if passStage1ProviderMatch(acc, &snap, "gemini-2.5-pro") {
		t.Fatal("expected Gemini restricted account to be filtered from standard Gemini routing")
	}

	// 账号未受限时应正常通过
	acc.GeminiStatus = model.AccountStatusActive
	if !passStage1ProviderMatch(acc, &snap, "gemini-2.5-pro") {
		t.Fatal("expected active Gemini account to pass Stage 1 provider match")
	}
}

func TestLastGaspFallbackTriesNextCandidateOnProbeConflict(t *testing.T) {
	host := relayTestAccount("host", true)
	best := relayTestAccount("best", false)
	second := relayTestAccount("second", false)
	accounts := []model.AccountInfo{host, best, second}

	now := time.Now().Unix()
	nowTime := time.Now()
	// host 已耗尽
	snapHost := relayTestQuota("host", "gemini", 0.0, 0.0)
	// best 有 80% 5h 余额
	snapBest := relayTestQuota("best", "gemini", 0.8, 0.8)
	// second 有 50% 5h 余额
	snapSecond := relayTestQuota("second", "gemini", 0.5, 0.5)

	quotas := map[string]model.AccountQuotaSnapshot{
		"host":   snapHost,
		"best":   snapBest,
		"second": snapSecond,
	}

	p := NewAccountPool(relayTestStore(t, accounts, quotas))
	// 将 best 置为 HALF_OPEN 且探针已被并发抢占
	entry := p.circuitBreaker.getEntry("best", "gemini")
	entry.state = model.CircuitBreakerHalfOpen
	entry.halfOpenProbeLeased = true
	entry.probeLeaseTime = nowTime

	dCtx := model.AccountDecisionContext{
		HostAccountID: "host",
		ModelID:       "gemini",
	}

	cfg := model.AccountPoolRelayConfig{
		Enabled:  true,
		Strategy: model.StrategyStickySession,
	}

	decision := p.lastGaspForTest(&host, accounts, quotas, cfg, dCtx)
	if decision == nil {
		t.Fatal("expected last gasp fallback to succeed by trying second candidate")
	}
	if decision.SelectedAccount.ID != "second" {
		t.Fatalf("expected fallback to pick 'second' when 'best' probe leased, got %s", decision.SelectedAccount.ID)
	}
	_ = now
}

func TestSoftBypassDoesNotBypassLeasedHalfOpenProbe(t *testing.T) {
	newSoftBypassPool := func(t *testing.T, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot) *AccountPool {
		t.Helper()
		as := relayTestStore(t, accounts, quotas)
		cs, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
		if err != nil {
			t.Fatal(err)
		}
		if err := cs.Update(func(cfg *model.AppConfig) error {
			cfg.AccountPoolRelayConfig.Enabled = true
			cfg.AccountPoolRelayConfig.Strategy = model.StrategyFailoverRelay
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return NewAccountPool(as, WithConfigStore(cs), WithQuotaStore(store.NewAccountQuotaStore(as)))
	}
	setupBreaker := func(p *AccountPool, accountID string, state model.CircuitBreakerState, leased bool, failureKind string) {
		entry := p.circuitBreaker.getEntry(accountID, "gemini")
		entry.mu.Lock()
		defer entry.mu.Unlock()
		entry.state = state
		entry.lastFailureCode = 502
		entry.lastFailureKind = failureKind
		entry.halfOpenProbeLeased = leased
		entry.probeLeaseTime = time.Now()
		entry.nextRetryTime = time.Now().Add(30 * time.Second)
	}

	t.Run("single account", func(t *testing.T) {
		acc := relayTestAccount("solo", true)
		quotas := map[string]model.AccountQuotaSnapshot{"solo": relayTestQuota("solo", "gemini", 0.8, 0.8)}
		p := newSoftBypassPool(t, []model.AccountInfo{acc}, quotas)
		dCtx := model.AccountDecisionContext{HostAccountID: "solo", ModelID: "gemini"}

		setupBreaker(p, "solo", model.CircuitBreakerHalfOpen, true, "upstream_transport")
		if got := p.SelectBestEffortCircuitBrokenAccount(dCtx); got != nil {
			t.Fatalf("single account soft-bypass bypassed leased HALF_OPEN probe: %+v", got)
		}

		// 上游真实 HTTP 502（非 upstream_transport）触发的 OPEN 绝不软放行。
		setupBreaker(p, "solo", model.CircuitBreakerOpen, false, "")
		if got := p.SelectBestEffortCircuitBrokenAccount(dCtx); got != nil {
			t.Fatalf("single account HTTP 502 OPEN must not soft-bypass: %+v", got)
		}

		setupBreaker(p, "solo", model.CircuitBreakerOpen, false, "upstream_transport")
		got := p.SelectBestEffortCircuitBrokenAccount(dCtx)
		if got == nil || got.SelectedAccount == nil || got.SelectedAccount.ID != "solo" {
			t.Fatalf("single account upstream_transport OPEN should allow soft-bypass, got %+v", got)
		}
	})

	t.Run("multi account", func(t *testing.T) {
		host := relayTestAccount("host", true)
		backup := relayTestAccount("backup", false)
		accounts := []model.AccountInfo{host, backup}
		quotas := map[string]model.AccountQuotaSnapshot{
			"host":   relayTestQuota("host", "gemini", 0.0, 0.0),
			"backup": relayTestQuota("backup", "gemini", 0.8, 0.8),
		}
		p := newSoftBypassPool(t, accounts, quotas)
		dCtx := model.AccountDecisionContext{HostAccountID: "host", ModelID: "gemini"}

		setupBreaker(p, "backup", model.CircuitBreakerHalfOpen, true, "upstream_transport")
		if got := p.SelectBestEffortCircuitBrokenAccount(dCtx); got != nil {
			t.Fatalf("multi account soft-bypass bypassed leased HALF_OPEN probe: %+v", got)
		}

		setupBreaker(p, "backup", model.CircuitBreakerOpen, false, "")
		if got := p.SelectBestEffortCircuitBrokenAccount(dCtx); got != nil {
			t.Fatalf("multi account HTTP 502 OPEN must not soft-bypass: %+v", got)
		}

		setupBreaker(p, "backup", model.CircuitBreakerOpen, false, "upstream_transport")
		got := p.SelectBestEffortCircuitBrokenAccount(dCtx)
		if got == nil || got.SelectedAccount == nil || got.SelectedAccount.ID != "backup" {
			t.Fatalf("multi account upstream_transport OPEN should allow soft-bypass, got %+v", got)
		}
	})
}

func TestLastGaspFallbackNilWeeklyQuotaSafe(t *testing.T) {
	host := relayTestAccount("host", true)
	backup := relayTestAccount("backup", false)
	accounts := []model.AccountInfo{host, backup}

	snapHost := relayTestQuota("host", "gemini", 0.0, 0.0)
	snapBackup := model.AccountQuotaSnapshot{
		AccountID: backup.ID,
		FetchedAt: 200,
		Groups:    []model.QuotaGroup{},
		Models:    []model.ModelQuotaInfo{},
	}

	quotas := map[string]model.AccountQuotaSnapshot{
		"host":   snapHost,
		"backup": snapBackup,
	}

	p := NewAccountPool(relayTestStore(t, accounts, quotas))
	dCtx := model.AccountDecisionContext{
		HostAccountID: "host",
		ModelID:       "gemini",
	}
	cfg := model.AccountPoolRelayConfig{
		Enabled:  true,
		Strategy: model.StrategyStickySession,
	}

	// 必须安全返回 nil，绝不能解引用 nil WeeklyQuota 发生 panic
	decision := p.lastGaspForTest(&host, accounts, quotas, cfg, dCtx)
	if decision != nil {
		t.Fatalf("expected nil decision for completely empty snapshot, got %+v", decision)
	}
}

func TestPreflightReasonAndTransientWaitMixedExhaustedAndRateLimited(t *testing.T) {
	exhausted := relayTestAccount("exhausted", true)
	cooling := relayTestAccount("cooling", false)
	accounts := []model.AccountInfo{exhausted, cooling}

	snapExhausted := relayTestQuota("exhausted", "claude", 0.0, 0.45)
	snapExhausted.Models = []model.ModelQuotaInfo{{ID: "claude-opus-5-5-high"}}

	snapCooling := relayTestQuota("cooling", "claude", 0.62, 0.81)
	snapCooling.Models = []model.ModelQuotaInfo{{ID: "claude-opus-5-5-high"}}

	quotas := map[string]model.AccountQuotaSnapshot{
		exhausted.ID: snapExhausted,
		cooling.ID:   snapCooling,
	}
	p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(model.StrategyResetFirst))

	// cooling 处于 429 瞬时冷却，exhausted 为 0% 且未处于冷却：
	// 预检原因必须识别为 ALL_RATE_LIMITED，而不能因混合状态掉入 GENERIC_UNQUALIFIED。
	p.MarkCooldown(cooling.ID, 2*time.Second, "claude")
	if got := p.ResolvePreflightNoAccountReason("claude", "claude-opus-5-5-high"); got != model.PreflightNoAccountReasonAllRateLimited {
		t.Fatalf("mixed exhausted+rate-limited preflight reason = %s, want %s", got, model.PreflightNoAccountReasonAllRateLimited)
	}

	wait := p.TransientRateLimitWait(model.AccountDecisionContext{
		HostAccountID: exhausted.ID,
		ModelID:       "claude-opus-5-5-high",
	})
	if wait <= 0 || wait > 2*time.Second {
		t.Fatalf("expected positive transient wait <= 2s, got %v", wait)
	}
}

func TestSessionDerivedTasksFollowPrimaryAccountAcrossStrategies(t *testing.T) {
	now := time.Now().Unix()
	makeDualFamilyQuota := func(id string, claudeResetOffset, geminiResetOffset int64, geminiRem float64) model.AccountQuotaSnapshot {
		cReset := now + claudeResetOffset
		gReset := now + geminiResetOffset
		cFam, gFam := "claude", "gemini"
		return model.AccountQuotaSnapshot{
			AccountID: id,
			Models: []model.ModelQuotaInfo{
				{ID: "claude-sonnet-4", Family: &cFam, Window: model.QuotaWindowWeekly, RemainingFraction: 0.8, Percentage: 80, ResetTimeEpochSeconds: &cReset},
				{ID: "gemini-3.5-flash-lite", Family: &gFam, Window: model.QuotaWindowWeekly, RemainingFraction: geminiRem, Percentage: int(geminiRem * 100), ResetTimeEpochSeconds: &gReset},
			},
			Groups: []model.QuotaGroup{
				{
					ID: "claude", Family: "claude",
					Buckets: []model.ModelQuotaInfo{
						{ID: "claude-weekly", Family: &cFam, Window: model.QuotaWindowWeekly, RemainingFraction: 0.8, Percentage: 80, ResetTimeEpochSeconds: &cReset},
						{ID: "claude-5h", Family: &cFam, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.8, Percentage: 80, ResetTimeEpochSeconds: &cReset},
					},
				},
				{
					ID: "gemini", Family: "gemini",
					Buckets: []model.ModelQuotaInfo{
						{ID: "gemini-weekly", Family: &gFam, Window: model.QuotaWindowWeekly, RemainingFraction: geminiRem, Percentage: int(geminiRem * 100), IsExhausted: geminiRem <= 0, ResetTimeEpochSeconds: &gReset},
						{ID: "gemini-5h", Family: &gFam, Window: model.QuotaWindowFiveHour, RemainingFraction: geminiRem, Percentage: int(geminiRem * 100), IsExhausted: geminiRem <= 0, ResetTimeEpochSeconds: &gReset},
					},
				},
			},
		}
	}

	strategies := []model.AccountSelectionStrategy{
		model.StrategyFailoverRelay,
		model.StrategyResetFirst,
		model.StrategyStickySession,
		model.StrategyRoundRobin,
	}

	for _, strategy := range strategies {
		t.Run(string(strategy), func(t *testing.T) {
			accA := relayTestAccount("acc-a", true)
			accB := relayTestAccount("acc-b", false)
			accounts := []model.AccountInfo{accA, accB}
			// 刻意制造跨族重置顺序相反：claude 周重置最早为 acc-a，gemini 周重置最早为 acc-b。
			quotas := map[string]model.AccountQuotaSnapshot{
				accA.ID: makeDualFamilyQuota(accA.ID, 3600, 7200, 0.8),
				accB.ID: makeDualFamilyQuota(accB.ID, 7200, 3600, 0.8),
			}
			p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(strategy))

			primary, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{
				ModelID: "claude-sonnet-4", SessionID: "sess-1", HostAccountID: accA.ID,
			})
			if err != nil || primary == nil || primary.SelectedAccount == nil {
				t.Fatalf("primary selection failed: %+v err=%v", primary, err)
			}
			primaryID := primary.SelectedAccount.ID
			fallbackID := accB.ID
			if primaryID == accB.ID {
				fallbackID = accA.ID
			}

			// 同会话连续触发多次跨族辅助请求（安全审查 / 生成标题 / 提示词优化）：
			// 全部 4 种策略都必须稳定跟随主会话账号，绝不因跨族或 SWRR 轮询切换至另一账号。
			for range 3 {
				aux, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{
					ModelID: "gemini-3.5-flash-lite", SessionID: "sess-1", HostAccountID: accA.ID, IsAuxiliaryTask: true,
				})
				if err != nil || aux == nil || aux.SelectedAccount == nil || aux.SelectedAccount.ID != primaryID {
					t.Fatalf("auxiliary drifted from session account %s: got %+v err=%v", primaryID, aux, err)
				}
			}

			// 同会话派生的子代理（跨模型重写至 Flash）同样跟随父会话主账号。
			sub, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{
				ModelID: "gemini-3.5-flash-lite", SessionID: "sess-1::child-1", ParentSessionID: "sess-1",
				HostAccountID: accA.ID, IsSubagent: true,
			})
			if err != nil || sub == nil || sub.SelectedAccount == nil || sub.SelectedAccount.ID != primaryID {
				t.Fatalf("subagent drifted from parent session account %s: got %+v err=%v", primaryID, sub, err)
			}

			// 无 SessionID 的辅助请求按当前策略正常选号（RESET_FIRST 选 gemini 周重置最早的 acc-b）。
			if strategy == model.StrategyResetFirst {
				noSessAux, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{
					ModelID: "gemini-3.5-flash-lite", HostAccountID: accA.ID, IsAuxiliaryTask: true,
				})
				if err != nil || noSessAux == nil || noSessAux.SelectedAccount == nil || noSessAux.SelectedAccount.ID != accB.ID {
					t.Fatalf("RESET_FIRST sessionless auxiliary should pick earliest weekly reset %s, got %+v err=%v", accB.ID, noSessAux, err)
				}
			}

			// 主账号在辅助模型所属组（gemini）冷却/不可用时，辅助请求安全降级到另一合格账号，且不破坏主会话 claude 归属。
			p.MarkCooldown(primaryID, 5*time.Minute, "gemini")
			degraded, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{
				ModelID: "gemini-3.5-flash-lite", SessionID: "sess-1", HostAccountID: accA.ID, IsAuxiliaryTask: true,
			})
			if err != nil || degraded == nil || degraded.SelectedAccount == nil || degraded.SelectedAccount.ID != fallbackID {
				t.Fatalf("ineligible primary account should fall back to %s: got %+v err=%v", fallbackID, degraded, err)
			}
			if strategy != model.StrategyRoundRobin {
				nextPrimary, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{
					ModelID: "claude-sonnet-4", SessionID: "sess-1", HostAccountID: accA.ID,
				})
				if err != nil || nextPrimary == nil || nextPrimary.SelectedAccount == nil || nextPrimary.SelectedAccount.ID != primaryID {
					t.Fatalf("auxiliary degradation disturbed primary claude session account %s: got %+v err=%v", primaryID, nextPrimary, err)
				}
			}
		})
	}
}

func TestFailoverRelayClearsStaleServingWhenBackupBecomesIneligible(t *testing.T) {
	host := relayTestAccount("host", true)
	backupB := relayTestAccount("backup-b", false)
	backupC := relayTestAccount("backup-c", false)

	quotas := map[string]model.AccountQuotaSnapshot{
		host.ID:    relayTestQuota(host.ID, "gemini", .01, .01),
		backupB.ID: relayTestQuota(backupB.ID, "gemini", .8, .8),
		backupC.ID: relayTestQuota(backupC.ID, "gemini", .7, .7),
	}
	as := relayTestStore(t, []model.AccountInfo{host, backupB, backupC}, quotas)
	p := NewAccountPool(as, WithStrategy(model.StrategyFailoverRelay))

	first, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{
		ModelID: "gemini", HostAccountID: host.ID,
	})
	if err != nil || first == nil || first.SelectedAccount == nil || first.SelectedAccount.ID != backupB.ID {
		t.Fatalf("first failover = %+v err=%v, want %s", first, err, backupB.ID)
	}

	// 代跑号 backupB 进入 429 冷却后，不应误判为“仅缺模型权限”而保留僵尸映射。
	p.MarkCooldown(backupB.ID, 5*time.Minute, "gemini")
	second, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{
		ModelID: "gemini", HostAccountID: host.ID,
	})
	if err != nil || second == nil || second.SelectedAccount == nil || second.SelectedAccount.ID != backupC.ID {
		t.Fatalf("second failover = %+v err=%v, want %s", second, err, backupC.ID)
	}
	if second.ReasonCode == model.ReasonTempBackupModelPermission {
		t.Fatalf("cooled-down backup was misclassified as model-permission mismatch")
	}
	failover := p.selectors.Get(model.StrategyFailoverRelay).(*FailoverRelayAccountSelector)
	if serving := failover.GetServingAccount(host.ID, "gemini"); serving != backupC.ID {
		t.Fatalf("serving mapping stayed stale: got %q, want %q", serving, backupC.ID)
	}
}

func TestRemainingTransientCooldownRecognizesQuotaScopeVersionLock(t *testing.T) {
	ct := NewCooldownTracker()
	ct.Record429("acc-1", "quota/gemini", time.Hour, 100)
	if wait, ok := ct.RemainingTransientCooldown("acc-1", "gemini"); ok || wait != 0 {
		t.Fatalf("RemainingTransientCooldown = (%v, %v), want (0, false)", wait, ok)
	}
}
