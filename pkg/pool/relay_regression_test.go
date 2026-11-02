package pool

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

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

func relayTestStore(t *testing.T, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot) *store.AccountStore {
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
				if got := p.selectLastGaspFallback(&host, accounts, quotas, "claude", cfg, dCtx); got != nil {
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
	got := p.selectLastGaspFallback(&host, accounts, quotas, "gemini", cfg, dCtx)
	if got == nil || got.SelectedAccount.ID != host.ID || got.IsRelayed {
		t.Fatalf("low-quota access-only host must remain a valid fallback: %+v", got)
	}
	p.MarkCooldown(host.ID, time.Hour, "gemini")
	got = p.selectLastGaspFallback(&host, accounts, quotas, "gemini", cfg, dCtx)
	if got == nil || got.SelectedAccount.ID != backup.ID || !got.IsRelayed {
		t.Fatalf("eligible low-quota backup must remain available: %+v", got)
	}
	backup.Tokens.RefreshToken = ""
	accounts[1] = backup
	if got := p.selectLastGaspFallback(&host, accounts, quotas, "gemini", cfg, dCtx); got != nil {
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
			{"low weekly", .01, .8, 5, true},
			{"fractional weekly", .001, .8, 5, true},
			{"fractional 5h", .8, .055, 5, true},
			{"exact threshold", .8, .05, 5, false},
			{"below threshold", .8, .049, 5, false},
			{"zero weekly", 0, .8, 5, false},
			{"effective threshold rejects", .8, .04, 0, false},
			{"effective threshold accepts", .01, .055, 0, true},
			{"nan", .8, math.NaN(), 5, false},
			{"infinity", .8, math.Inf(1), 5, false},
			{"invalid fraction", .8, 1.1, 5, false},
		} {
			t.Run(family+"/"+tc.name, func(t *testing.T) {
				ct := NewCooldownTracker()
				expireRelayTest429(ct, "account", family)
				snap := relayTestQuota("account", "gemini", tc.weekly, tc.fiveHour)
				ct.CleanRecovered(map[string]model.AccountQuotaSnapshot{"account": snap}, tc.threshold)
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
			{"models only", true}, {"another low 5h bucket", false}, {"exhausted flag", false},
			{"other family exhausted", true},
		} {
			t.Run(family+"/"+tc.name, func(t *testing.T) {
				ct := NewCooldownTracker()
				expireRelayTest429(ct, "account", family)
				snap := relayTestQuota("account", "gemini", .01, .055)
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
				ct.CleanRecovered(quotas, 5)
				want := tc.want && !(family == "default" && tc.name == "other family exhausted")
				if got := !ct.IsCoolingDown("account", "gemini"); got != want {
					t.Fatalf("recovered=%t, want %t", got, want)
				}
			})
		}
	}
}

func TestRecoveredLowWeeklyHostRestoresFailover(t *testing.T) {
	host, backup := relayTestAccount("host", true), relayTestAccount("backup", false)
	quotas := map[string]model.AccountQuotaSnapshot{
		host.ID: relayTestQuota(host.ID, "gemini", .01, .055), backup.ID: relayTestQuota(backup.ID, "gemini", .8, .8),
	}
	p := NewAccountPool(relayTestStore(t, []model.AccountInfo{host, backup}, quotas))
	expireRelayTest429(p.cooldownTracker, host.ID, "gemini")
	got, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{HostAccountID: host.ID, ModelID: "gemini"})
	if err != nil || got == nil || got.SelectedAccount.ID != host.ID || got.IsRelayed {
		t.Fatalf("eligible recovered host must restore: %+v, err=%v", got, err)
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
					wg.Add(1)
					go func() {
						defer wg.Done()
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
					}()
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
			if err != nil || decision == nil || decision.SelectedAccount.ID != preferred.ID {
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
				if err != nil || got == nil || got.SelectedAccount.ID != host.ID || got.IsRelayed {
					t.Fatalf("disabled relay no longer passes host through: %+v, err=%v", got, err)
				}
			})
		}
	}
}
