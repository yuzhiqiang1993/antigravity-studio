package pool

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestExactOfficialModelSupport(t *testing.T) {
	const target = "official-future-model-v99-high"
	for _, tc := range []struct {
		name   string
		models []model.ModelQuotaInfo
		want   bool
	}{
		{"missing list", nil, false},
		{"exact without quota", []model.ModelQuotaInfo{{ID: target, Window: model.QuotaWindowUnknown}}, true},
		{"namespace", []model.ModelQuotaInfo{{ID: "models/" + target}}, true},
		{"runtime alias", []model.ModelQuotaInfo{{ID: "catalog-entry", RuntimeModelID: target}}, true},
		{"disabled", []model.ModelQuotaInfo{{ID: target, Disabled: true}}, false},
		{"disabled sentinel", []model.ModelQuotaInfo{{ID: target}, {ID: "official-future-model-v99-disabled", Disabled: true}}, false},
		{"disabled alias", []model.ModelQuotaInfo{{ID: "catalog-entry", RuntimeModelID: target, Disabled: true}}, false},
		{"conflicting alias", []model.ModelQuotaInfo{{ID: target}, {ID: "catalog-entry", RuntimeModelID: target, Disabled: true}}, false},
		{"different reasoning", []model.ModelQuotaInfo{{ID: "official-future-model-v99-low"}}, false},
		{"different version", []model.ModelQuotaInfo{{ID: "official-future-model-v98-high"}}, false},
		{"display name is not identity", []model.ModelQuotaInfo{{ID: "other", DisplayName: target}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap := relayTestQuota("account", "gemini", .8, .8)
			snap.Models = tc.models
			if got := passModelSupport(&snap, " models/"+target+" "); got != tc.want {
				t.Fatalf("support=%t want=%t", got, tc.want)
			}
		})
	}
	if passModelSupport(nil, target) {
		t.Fatal("missing snapshot is not permission evidence")
	}
}

func TestOfficialModelFilteringAcrossStrategies(t *testing.T) {
	for _, target := range []string{"claude-opus-5-5-high", "claude-opus-4-6", "gemini-4-pro", "official-future-model-v99"} {
		for _, strategy := range allPoolStrategies {
			t.Run(target+"/"+string(strategy), func(t *testing.T) {
				host, disabled := relayTestAccount("host", true), relayTestAccount("disabled", false)
				a, b := relayTestAccount("a", false), relayTestAccount("b", false)
				a.Tags = []string{"jio"}
				accounts := []model.AccountInfo{host, disabled, a, b}
				quotas := make(map[string]model.AccountQuotaSnapshot)
				family := ResolveModelFamily(target)
				for _, acc := range accounts {
					snap := relayTestQuota(acc.ID, family, .8, .8)
					snap.Models = []model.ModelQuotaInfo{{ID: target, Window: model.QuotaWindowUnknown}}
					if acc.ID == a.ID {
						snap.ProChannelTier = model.ProChannelPromoGemini
					}
					if acc.ID == host.ID {
						snap.Models[0].ID = target + "-other"
					}
					if acc.ID == disabled.ID {
						snap.Models[0].Disabled = true
					}
					reset := time.Now().Add(time.Duration(1+len(quotas)) * time.Hour).Unix()
					snap.Groups[0].Buckets[0].ResetTimeEpochSeconds = &reset
					quotas[acc.ID] = snap
				}
				p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(strategy))
				dCtx := model.AccountDecisionContext{HostAccountID: host.ID, ModelID: target + "-other", SessionID: "same-session"}
				initial, err := p.SelectAccountWithContext(context.Background(), dCtx)
				if err != nil || initial == nil || initial.SelectedAccount.ID != host.ID {
					t.Fatalf("initial model selection=%+v err=%v", initial, err)
				}
				dCtx.ModelID = target
				selected, err := p.SelectAccountWithContext(context.Background(), dCtx)
				if err != nil || selected == nil || (selected.SelectedAccount.ID != a.ID && selected.SelectedAccount.ID != b.ID) {
					t.Fatalf("model switch reused unsupported account: %+v err=%v", selected, err)
				}
				if strategy == model.StrategyResetFirst && selected.SelectedAccount.ID != a.ID {
					t.Fatal("reset priority must still rank the matching accounts")
				}
				next, err := p.SelectNextAfterFailure(context.Background(), selected.SelectedAccount.ID, dCtx)
				if err != nil || next == nil || next.SelectedAccount.ID == selected.SelectedAccount.ID ||
					(next.SelectedAccount.ID != a.ID && next.SelectedAccount.ID != b.ID) {
					t.Fatalf("retry did not use another matching account: %+v err=%v", next, err)
				}
				if _, ok := p.AcquireRetryLease(host.ID, dCtx); ok {
					t.Fatal("in-place retry bypassed exact model support")
				}
				if _, ok := p.AcquireRetryLease(next.SelectedAccount.ID, dCtx); !ok {
					t.Fatal("matching account cannot retry")
				}
				refreshed := quotas[next.SelectedAccount.ID]
				refreshed.Models = nil
				if err := p.accountStore.SaveQuotaSnapshot(next.SelectedAccount.ID, refreshed); err != nil {
					t.Fatal(err)
				}
				if _, ok := p.AcquireRetryLease(next.SelectedAccount.ID, dCtx); ok {
					t.Fatal("retry ignored refreshed model permissions")
				}
			})
		}
	}
}

func TestOfficialModelSupportCannotBeRelaxed(t *testing.T) {
	host, backup := relayTestAccount("host", true), relayTestAccount("backup", false)
	const target = "claude-future-high"
	quotas := map[string]model.AccountQuotaSnapshot{
		host.ID:   relayTestQuota(host.ID, "claude", .8, .8),
		backup.ID: relayTestQuota(backup.ID, "claude", .8, .01),
	}
	snap := quotas[backup.ID]
	snap.Models = []model.ModelQuotaInfo{{ID: target, Window: model.QuotaWindowUnknown}}
	quotas[backup.ID] = snap
	p := NewAccountPool(nil)
	cfg := model.AccountPoolRelayConfig{Enabled: true, Strategy: model.StrategyStickySession, CandidateMinPercent: 5}
	dCtx := model.AccountDecisionContext{HostAccountID: host.ID, ModelID: target}
	accounts := []model.AccountInfo{host, backup}
	got := filterEligibleCandidates(accounts, quotas, dCtx, cfg, nil, nil, true, true)
	if len(got) != 1 || got[0].ID != backup.ID {
		t.Fatalf("unsupported healthy account blocked matching relaxed candidate: %+v", got)
	}
	fallback := p.selectLastGaspFallback(&host, accounts, quotas, "claude", cfg, dCtx)
	if fallback == nil || fallback.SelectedAccount.ID != backup.ID {
		t.Fatalf("last-gasp bypassed permissions: %+v", fallback)
	}
	delete(quotas, backup.ID)
	if got := p.selectLastGaspFallback(&host, accounts, quotas, "claude", cfg, dCtx); got != nil {
		t.Fatal("no exact support must not fall back to family-only evidence")
	}
}

func TestOfficialRuntimeIdentityUsesCanonicalRouting(t *testing.T) {
	for _, target := range []string{"claude-future-high", testGeminiModel} {
		for _, strategy := range allPoolStrategies {
			t.Run(target+"/"+string(strategy), func(t *testing.T) {
				host, backup := relayTestAccount("host", true), relayTestAccount("backup", false)
				quotas := make(map[string]model.AccountQuotaSnapshot)
				for _, acc := range []model.AccountInfo{host, backup} {
					snap := relayTestQuota(acc.ID, ResolveModelFamily(target), .8, .8)
					snap.Models = []model.ModelQuotaInfo{{ID: target, Window: model.QuotaWindowUnknown}}
					if target == testGeminiModel {
						snap = geminiModelTestQuota(acc.ID, .8, time.Hour)
					}
					snap.Models[0].RuntimeModelID = "opaque-runtime-id"
					quotas[acc.ID] = snap
				}
				p := NewAccountPool(relayTestStore(t, []model.AccountInfo{host, backup}, quotas), WithStrategy(strategy))
				dCtx := model.AccountDecisionContext{HostAccountID: host.ID, ModelID: "opaque-runtime-id"}
				selected, err := p.SelectAccountWithContext(context.Background(), dCtx)
				if err != nil || selected == nil {
					t.Fatalf("explicit runtime identity rejected: %+v %v", selected, err)
				}
				if got := selected.Reservation.SchedulingGroup; got != ResolveQuotaFamily(target) {
					t.Fatalf("runtime group=%s want=%s", got, ResolveQuotaFamily(target))
				}
				accountID := selected.SelectedAccount.ID
				p.BeginRelayAttempt(accountID, dCtx.ModelID, selected.Reservation).Complete(&model.RelayResult{StatusCode: 403})
				for _, id := range []string{target, dCtx.ModelID} {
					dCtx.ModelID = id
					if _, ok := p.AcquireRetryLease(accountID, dCtx); ok {
						t.Fatalf("model denial bypassed using %s", id)
					}
				}
				if target == testGeminiModel {
					p.ClearCooldown(accountID)
					p.BeginRelayAttempt(accountID, "gemini-4-argon-low").Complete(&model.RelayResult{StatusCode: 403})
					if !passScopedRouting(*selected.SelectedAccount, snapshotForAccount(quotas, accountID), "opaque-runtime-id", p.cooldownTracker, p.circuitBreaker) {
						t.Fatal("unrelated variant denial blocked exact runtime mapping")
					}
					for id, snap := range quotas {
						snap.Groups[0].Buckets[0].RemainingFraction = 0
						snap.Groups[0].Buckets[1].RemainingFraction = 0
						quotas[id] = snap
						if err := p.accountStore.SaveQuotaSnapshot(id, snap); err != nil {
							t.Fatal(err)
						}
					}
					dCtx.ModelID = "opaque-runtime-id"
					if got, err := p.SelectAccountWithContext(context.Background(), dCtx); err != nil || got != nil {
						t.Fatalf("runtime alias bypassed quota exhaustion: %+v %v", got, err)
					}
				}
			})
		}
	}
}

func TestBackupPreviewUsesCanonicalRuntimeFamily(t *testing.T) {
	const runtimeID = "opaque-runtime-id"
	host, early, late := relayTestAccount("host", true), relayTestAccount("z-early", false), relayTestAccount("a-late", false)
	accounts := []model.AccountInfo{host, early, late}
	quotas := make(map[string]model.AccountQuotaSnapshot)
	for _, account := range accounts {
		snap := relayTestQuota(account.ID, "claude", .8, .8)
		snap.Models = []model.ModelQuotaInfo{{ID: "claude-future-high", RuntimeModelID: runtimeID}}
		if account.ID == host.ID {
			snap.Groups[0].Buckets[0].RemainingFraction = 0
		}
		if account.ID == early.ID {
			snap.Groups[0].Buckets[0].ResetTimeEpochSeconds = new(time.Now().Add(time.Hour).Unix())
		}
		quotas[account.ID] = snap
	}
	for _, strategy := range []model.AccountSelectionStrategy{model.StrategyResetFirst, model.StrategyFailoverRelay} {
		t.Run(string(strategy), func(t *testing.T) {
			p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(strategy))
			if got := p.GetTopRelayBackupAccounts(host.ID, runtimeID); len(got) != 1 || got[0].ID != early.ID {
				t.Errorf("preview did not prefer the earliest Claude reset: %v", accountIDs(got))
			}
			decision, err := p.SelectAccountWithContext(t.Context(), model.AccountDecisionContext{HostAccountID: host.ID, ModelID: runtimeID})
			if err != nil || decision == nil || decision.SelectedAccount.ID != early.ID {
				t.Fatalf("Claude selection did not use earliest reset: %v", err)
			}
			if got := p.GetTopRelayBackupAccounts(host.ID, runtimeID); len(got) != 1 || got[0].ID != late.ID {
				t.Fatalf("preview did not exclude the serving Claude account: %v", accountIDs(got))
			}
		})
	}
}

func TestRuntimeIdentityConflictIgnoresUnavailableAccounts(t *testing.T) {
	a, b := relayTestAccount("a", true), relayTestAccount("b", false)
	accounts := []model.AccountInfo{a, b}
	quotas := make(map[string]model.AccountQuotaSnapshot)
	for _, acc := range accounts {
		snap := relayTestQuota(acc.ID, "gemini", .8, .8)
		snap.Models = []model.ModelQuotaInfo{{ID: "gemini-" + acc.ID, RuntimeModelID: "runtime-id"}}
		quotas[acc.ID] = snap
	}
	if _, valid := routingModelID(accounts, quotas, "runtime-id"); valid {
		t.Fatal("conflicting active mappings must not depend on iteration order")
	}
	accounts[1].Status = model.AccountStatusError
	if id, valid := routingModelID(accounts, quotas, "runtime-id"); !valid || id != "gemini-a" {
		t.Fatalf("unavailable account polluted identity resolution: %q %t", id, valid)
	}
}

func TestOfficialModelDirectRoutingRequiresSupport(t *testing.T) {
	for _, relayDisabled := range []bool{false, true} {
		for _, supported := range []bool{false, true} {
			host := relayTestAccount("host", true)
			accounts := []model.AccountInfo{host}
			if relayDisabled {
				accounts = append(accounts, relayTestAccount("backup", false))
			}
			const target = "gemini-future-pro"
			snap := relayTestQuota(host.ID, "gemini", .8, .8)
			if supported {
				snap.Models = []model.ModelQuotaInfo{{ID: target, Window: model.QuotaWindowUnknown}}
			}
			cs, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
			if err != nil {
				t.Fatal(err)
			}
			if err := cs.Update(func(cfg *model.AppConfig) error {
				cfg.AccountPoolRelayConfig.Enabled = !relayDisabled
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			p := NewAccountPool(relayTestStore(t, accounts, map[string]model.AccountQuotaSnapshot{host.ID: snap}), WithConfigStore(cs))
			dCtx := model.AccountDecisionContext{HostAccountID: host.ID, ModelID: target}
			got, err := p.SelectAccountWithContext(context.Background(), dCtx)
			if supported || relayDisabled {
				if err != nil || got == nil || got.SelectedAccount.ID != host.ID {
					t.Fatalf("matching direct account rejected: %+v %v", got, err)
				}
			} else if err != ErrRoutingDenied || got != nil {
				t.Fatalf("unsupported direct account allowed: %+v %v", got, err)
			}
			if relayDisabled && (got.Strategy != "" || got.Reservation != nil) {
				t.Fatal("disabled routing entered a strategy or acquired a reservation")
			}
			if reservation, ok := p.AcquireRetryLease(host.ID, dCtx); ok != (supported || relayDisabled) || (relayDisabled && reservation != nil) {
				t.Fatal("retry did not respect scheduling enabled/disabled semantics")
			}
		}
	}
}

func TestOrdinaryDirectRoutingHonorsScopedAdmissionAndProbeOwnership(t *testing.T) {
	for _, requested := range []string{"gemini-2.5-pro", "claude-sonnet"} {
		for _, relayDisabled := range []bool{false, true} {
			for _, guard := range []string{"healthy", "other group", "group cooldown", "quota lock", "model denial", "open", "half-open", "weekly zero", "5h zero", "weekly rounded zero", "5h rounded zero", "weekly exhausted flag", "5h exhausted flag", "second weekly NaN", "second weekly Inf", "duplicate 5h exhausted", "missing permission", "failed request"} {
				t.Run(requested+"/"+map[bool]string{true: "relay off", false: "single account"}[relayDisabled]+"/"+guard, func(t *testing.T) {
					host := relayTestAccount("host", true)
					accounts := []model.AccountInfo{host}
					if relayDisabled {
						accounts = append(accounts, relayTestAccount("backup", false))
					}
					group := ResolveQuotaFamily(requested)
					snap := relayTestQuota(host.ID, group, .8, .8)
					snap.Models = []model.ModelQuotaInfo{{ID: requested}}
					switch guard {
					case "weekly zero":
						snap.Groups[0].Buckets[0].RemainingFraction = 0
					case "5h zero":
						snap.Groups[0].Buckets[1].RemainingFraction = 0
					case "weekly rounded zero":
						snap.Groups[0].Buckets[0].RemainingFraction = .001
						snap.Groups[0].Buckets[0].Percentage = 0
					case "5h rounded zero":
						snap.Groups[0].Buckets[1].RemainingFraction = .001
						snap.Groups[0].Buckets[1].Percentage = 0
					case "weekly exhausted flag":
						snap.Groups[0].Buckets[0].IsExhausted = true
					case "5h exhausted flag":
						snap.Groups[0].Buckets[1].IsExhausted = true
					case "second weekly NaN", "second weekly Inf":
						q := snap.Groups[0].Buckets[0]
						q.RemainingFraction = math.NaN()
						if guard == "second weekly Inf" {
							q.RemainingFraction = math.Inf(1)
						}
						snap.Groups[0].Buckets = append(snap.Groups[0].Buckets, q)
					case "duplicate 5h exhausted":
						q := snap.Groups[0].Buckets[1]
						q.IsExhausted = true
						snap.Groups[0].Buckets = append(snap.Groups[0].Buckets, q)
					case "missing permission":
						snap.Models = nil
					}
					if !relayDisabled && (guard == "second weekly NaN" || guard == "second weekly Inf") {
						// Nonfinite upstream values cannot be JSON-persisted; exercise admission with an in-memory snapshot.
						p := NewAccountPool(nil)
						if p.passDirectModelRouting(&host, requested, map[string]model.AccountQuotaSnapshot{host.ID: snap}) {
							t.Fatalf("direct quota check ignored %s", guard)
						}
						return
					}
					cs, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
					if err != nil {
						t.Fatal(err)
					}
					if err := cs.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.Enabled = !relayDisabled; return nil }); err != nil {
						t.Fatal(err)
					}
					quotas := map[string]model.AccountQuotaSnapshot{host.ID: snap}
					if relayDisabled {
						quotas = nil
					}
					p := NewAccountPool(relayTestStore(t, accounts, quotas), WithConfigStore(cs))
					dCtx := model.AccountDecisionContext{HostAccountID: host.ID, ModelID: requested}
					switch guard {
					case "group cooldown":
						p.MarkCooldown(host.ID, time.Hour, group)
					case "quota lock":
						p.cooldownTracker.Record429(host.ID, "quota/"+group, time.Hour, snap.FetchedAt)
					case "model denial":
						p.BeginRelayAttempt(host.ID, requested).Complete(&model.RelayResult{StatusCode: 403})
					case "open":
						for range FailuresToTrip {
							p.circuitBreaker.RecordFailure(host.ID, group, 503)
						}
					case "half-open":
						p.circuitBreaker.getEntry(host.ID, group).state = model.CircuitBreakerHalfOpen
					case "failed request":
						dCtx.FailedAccountIDs = []string{host.ID}
					case "other group":
						other := "claude"
						if group == other {
							other = "gemini"
						}
						p.MarkCooldown(host.ID, time.Hour, other)
						for range FailuresToTrip {
							p.circuitBreaker.RecordFailure(host.ID, other, 503)
						}
					}
					got, err := p.SelectAccountWithContext(context.Background(), dCtx)
					if relayDisabled {
						if err != nil || got == nil || got.SelectedAccount.ID != host.ID || got.Strategy != "" || got.Reservation != nil {
							t.Fatalf("disabled scheduling did not pass through host: %+v %v", got, err)
						}
						if reservation, ok := p.AcquireRetryLease(host.ID, dCtx); !ok || reservation != nil {
							t.Fatal("disabled retry used pool admission")
						}
						return
					}
					allowed := guard == "healthy" || guard == "other group" || guard == "half-open" || guard == "weekly rounded zero" || guard == "5h rounded zero"
					if !allowed {
						if got != nil || err != ErrRoutingDenied {
							t.Fatalf("direct routing bypassed %s: %+v %v", guard, got, err)
						}
						if _, ok := p.AcquireRetryLease(host.ID, dCtx); ok {
							t.Fatal("in-place retry bypassed admission")
						}
						return
					}
					if err != nil || got == nil || got.Reservation == nil {
						t.Fatalf("direct reservation missing: %+v %v", got, err)
					}
					if guard == "half-open" {
						if second, err := p.SelectAccountWithContext(context.Background(), dCtx); second != nil || err != ErrRoutingDenied {
							t.Fatal("direct routing admitted a second probe")
						}
						if _, ok := p.AcquireRetryLease(host.ID, dCtx); ok {
							t.Fatal("in-place retry stole the active probe")
						}
						p.BeginRelayAttempt(host.ID, requested, got.Reservation).Complete(&model.RelayResult{FailureKind: "client_cancelled"})
						reservation, ok := p.AcquireRetryLease(host.ID, dCtx)
						if !ok || reservation == nil {
							t.Fatal("released direct probe could not retry")
						}
						p.BeginRelayAttempt(host.ID, requested, reservation).Cancel()
					} else {
						reservation, ok := p.AcquireRetryLease(host.ID, dCtx)
						if !ok || reservation == nil {
							t.Fatal("positive direct quota could not retry")
						}
						p.BeginRelayAttempt(host.ID, requested, reservation).Cancel()
					}
				})
			}
		}
	}
}
