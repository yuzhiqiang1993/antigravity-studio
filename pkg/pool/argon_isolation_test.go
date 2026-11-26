package pool

import (
	"context"
	"math"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func sharedArgonTestQuota(id string) model.AccountQuotaSnapshot {
	snap := argonTestQuota(id, .8, time.Hour)
	snap.Groups = snap.Groups[:1]
	return snap
}

func TestTransient429PreservesConfiguredCooldownFallback(t *testing.T) {
	for _, condition := range []string{"healthy", "low", "unknown", "fractional positive rounded to zero"} {
		t.Run(condition, func(t *testing.T) {
			acc := relayTestAccount("a", true)
			quotas := map[string]model.AccountQuotaSnapshot{}
			if condition != "unknown" {
				remaining := .8
				if condition == "low" {
					remaining = .02
				}
				if condition == "fractional positive rounded to zero" {
					remaining = .001
				}
				quotas[acc.ID] = argonTestQuota(acc.ID, remaining, 2*time.Hour)
			}
			cs, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
			if err != nil {
				t.Fatal(err)
			}
			if err := cs.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.RateLimitCooldownSeconds = 90; return nil }); err != nil {
				t.Fatal(err)
			}
			p := NewAccountPool(relayTestStore(t, []model.AccountInfo{acc}, quotas), WithConfigStore(cs))
			attempt := p.BeginRelayAttempt(acc.ID, argonHigh)
			want := 90 * time.Second
			if condition == "healthy" {
				want = 15 * time.Second
			}
			if attempt.cooldown != want || !attempt.cooldownDeadline.IsZero() {
				t.Fatalf("cooldown=%v deadline=%v; want %v without reset deadline", attempt.cooldown, attempt.cooldownDeadline, want)
			}
			// Even if a reset-derived deadline elapsed in flight, transient 429 starts at feedback time.
			attempt.cooldownDeadline = time.Now().Add(-time.Minute)
			before := time.Now()
			attempt.Complete(&model.RelayResult{StatusCode: 429})
			after := time.Now()
			until, ok := p.cooldownTracker.GetThawTime(acc.ID, model.QuotaGroupGeminiArgon)
			if !ok || until.Before(before.Add(want)) || until.After(after.Add(want)) {
				t.Fatalf("cooldown=%v want=%v", until.Sub(before), want)
			}
			if len(p.cooldownTracker.exhaustedVersions) != 0 {
				t.Fatal("transient 429 acquired a quota lock")
			}
		})
	}
}

func TestAttemptFeedbackScopes(t *testing.T) {
	for _, shared := range []bool{false, true} {
		for _, tc := range []struct {
			name, requested, kind                   string
			status, count                           int
			geminiBlocked, argonBlocked, lowBlocked bool
		}{
			{"argon quota", argonHigh, "quota_exhausted", 429, 1, shared, true, true},
			{"gemini quota", "gemini-2.5-pro", "quota_exhausted", 429, 1, true, shared, shared},
			{"argon transient", argonHigh, "", 429, 1, false, true, true},
			{"gemini transient", "gemini-2.5-pro", "", 429, 1, true, false, false},
			{"argon model denied", argonHigh, "", 403, 1, false, true, false},
			{"argon server errors", argonHigh, "", 503, FailuresToTrip, false, true, true},
			{"account revoked", argonHigh, "account_unavailable", 403, 1, true, true, true},
			{"client cancelled", argonHigh, "client_cancelled", 429, FailuresToTrip, false, false, false},
			{"downstream failed", argonHigh, "downstream_error", 503, FailuresToTrip, false, false, false},
			{"upstream transport", argonHigh, "upstream_transport", 0, FailuresToTrip, false, true, true},
			{"transport is not model denial", argonHigh, "upstream_transport", 403, FailuresToTrip, false, true, true},
		} {
			t.Run(tc.name+map[bool]string{true: "/shared", false: "/independent"}[shared], func(t *testing.T) {
				acc := relayTestAccount("a", true)
				snap := argonTestQuota(acc.ID, .8, time.Hour)
				if shared {
					snap = sharedArgonTestQuota(acc.ID)
				}
				snap.Models = append(snap.Models, model.ModelQuotaInfo{ID: "gemini-2.5-pro", Window: model.QuotaWindowUnknown})
				quotas := map[string]model.AccountQuotaSnapshot{acc.ID: snap}
				p := NewAccountPool(relayTestStore(t, []model.AccountInfo{acc}, quotas))
				for range tc.count {
					p.BeginRelayAttempt(acc.ID, tc.requested).Complete(&model.RelayResult{StatusCode: tc.status, FailureKind: tc.kind})
				}
				for requested, blocked := range map[string]bool{"gemini-2.5-pro": tc.geminiBlocked, argonHigh: tc.argonBlocked, "gemini-4-argon-low": tc.lowBlocked} {
					got := FilterEligibleCandidates([]model.AccountInfo{acc}, quotas, model.AccountDecisionContext{ModelID: requested}, model.AccountPoolRelayConfig{CandidateMinPercent: 5}, p.cooldownTracker, p.circuitBreaker)
					if (len(got) == 0) != blocked {
						t.Errorf("%s blocked=%t want %t", requested, len(got) == 0, blocked)
					}
				}
				if tc.name == "argon transient" || tc.name == "gemini transient" {
					if len(p.cooldownTracker.exhaustedVersions) != 0 {
						t.Fatal("ambiguous 429 acquired quota version lock")
					}
				}
				if tc.name == "argon model denied" && p.accountStore.GetAccounts()[0].GeminiStatus != model.ProviderStatusAvailable {
					t.Fatal("model 403 mutated account status")
				}
				if tc.kind == "upstream_transport" && (len(p.cooldownTracker.cooldowns) != 0 || len(p.cooldownTracker.exhaustedVersions) != 0) {
					t.Fatal("transport failure fabricated a model/account/quota denial")
				}
				if (tc.kind == "client_cancelled" || tc.kind == "downstream_error") && len(p.telemetryTracker.stats) != 0 {
					t.Fatal("local failure changed upstream telemetry")
				}
			})
		}
	}
}

func TestAttemptFreezesScopeAndVersionAcrossRefresh(t *testing.T) {
	for _, initiallyShared := range []bool{false, true} {
		t.Run(map[bool]string{true: "shared to independent", false: "independent to shared"}[initiallyShared], func(t *testing.T) {
			acc := relayTestAccount("a", true)
			initial, refreshed := argonTestQuota(acc.ID, .8, time.Hour), sharedArgonTestQuota(acc.ID)
			wantScope := model.QuotaGroupGeminiArgon
			if initiallyShared {
				initial, refreshed = refreshed, initial
				wantScope = "gemini"
			}
			initial.FetchedAt, refreshed.FetchedAt = 100, 200
			p := NewAccountPool(relayTestStore(t, []model.AccountInfo{acc}, map[string]model.AccountQuotaSnapshot{acc.ID: initial}))
			attempt := p.BeginRelayAttempt(acc.ID, argonHigh)
			if err := p.accountStore.SaveQuotaSnapshot(acc.ID, refreshed); err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			for range 20 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					attempt.Complete(&model.RelayResult{StatusCode: 429, FailureKind: "quota_exhausted"})
				}()
			}
			wg.Wait()
			key := cooldownKey(acc.ID, "quota/"+wantScope)
			if got := p.cooldownTracker.exhaustedVersions[key]; got != 100 {
				t.Fatalf("version=%d; must retain attempt-start version", got)
			}
			if len(p.cooldownTracker.exhaustedVersions) != 1 {
				t.Fatal("feedback wrote multiple quota pools")
			}
			if p.telemetryTracker.stats[acc.ID].observationCount != 1 || p.telemetryTracker.stats[acc.ID+":"+model.QuotaGroupGeminiArgon].observationCount != 1 {
				t.Fatal("attempt counted more than once")
			}
			p.BeginRelayAttempt(acc.ID, "gemini-2.5-pro").Complete(&model.RelayResult{StatusCode: 200, IsSuccess: true})
			if _, ok := p.cooldownTracker.exhaustedVersions[key]; !ok {
				t.Fatal("other group success cleared quota lock")
			}
			p.cooldownTracker.cooldowns[key] = time.Now().Add(-time.Second)
			if !initiallyShared {
				p.cooldownTracker.CleanRecovered(p.getQuotas(), 5)
				if _, ok := p.cooldownTracker.exhaustedVersions[key]; !ok {
					t.Fatal("missing independent pool recovered from shared quota")
				}
			}
		})
	}
}

func TestArgonExhaustionRecoveryRequiresFreshValidPool(t *testing.T) {
	for _, condition := range []string{"same version", "older", "cooling", "expired reset", "missing reset", "shared only", "disabled", "exhausted", "error", "forbidden", "healthy low"} {
		t.Run(condition, func(t *testing.T) {
			ct := NewCooldownTracker()
			key := cooldownKey("a", "quota/"+model.QuotaGroupGeminiArgon)
			ct.Record429("a", "quota/"+model.QuotaGroupGeminiArgon, time.Minute, 100)
			ct.cooldowns[key] = time.Now().Add(-time.Second)
			snap := argonTestQuota("a", .01, time.Hour)
			snap.FetchedAt = 200
			switch condition {
			case "same version":
				snap.FetchedAt = 100
			case "older":
				snap.FetchedAt = 99
			case "cooling":
				ct.cooldowns[key] = time.Now().Add(time.Hour)
			case "expired reset":
				reset := time.Now().Add(-time.Second).Unix()
				snap.Groups[1].Buckets[0].ResetTimeEpochSeconds = &reset
			case "missing reset":
				snap.Groups[1].Buckets[0].ResetTimeEpochSeconds = nil
			case "shared only":
				snap.Groups = snap.Groups[:1]
			case "disabled":
				snap.Groups[1].Buckets[0].Disabled = true
			case "exhausted":
				snap.Groups[1].Buckets[0].RemainingFraction = 0
			case "error":
				snap.IsError = true
			case "forbidden":
				snap.IsForbidden = true
			}
			ct.CleanRecovered(map[string]model.AccountQuotaSnapshot{"a": snap}, 5)
			if recovered := !ct.IsCoolingDown("a", "quota/"+model.QuotaGroupGeminiArgon); recovered != (condition == "healthy low") {
				t.Fatalf("recovered=%t", recovered)
			}
		})
	}
	ct := NewCooldownTracker()
	ct.Record429("a", "quota/gemini", time.Hour, 200)
	ct.Record429("a", "quota/gemini", time.Second, 100)
	if ct.exhaustedVersions["a:quota/gemini"] != 200 || time.Until(ct.cooldowns["a:quota/gemini"]) < 59*time.Minute {
		t.Fatal("late old failure weakened newer lock")
	}
}

func TestArgonStickyAndParentIsolation(t *testing.T) {
	for _, strategy := range []string{model.StrategyStickySession, model.StrategyRoundRobin} {
		t.Run(strategy, func(t *testing.T) {
			accounts := []model.AccountInfo{relayTestAccount("a", true), relayTestAccount("b", false)}
			quotas := map[string]model.AccountQuotaSnapshot{"a": argonTestQuota("a", .8, time.Hour), "b": argonTestQuota("b", .8, 2*time.Hour)}
			for id, snap := range quotas {
				snap.Models = append(snap.Models, model.ModelQuotaInfo{ID: "gemini-2.5-pro", Window: model.QuotaWindowUnknown})
				quotas[id] = snap
			}
			p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(strategy))
			sticky := p.GetStickySelector()
			sticky.BindSession("parent", "gemini", "a")
			sticky.BindSession("parent", model.QuotaGroupGeminiArgon, "b")
			for _, requested := range []string{"gemini-2.5-pro", argonHigh} {
				got, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{ModelID: requested, SessionID: "parent::child", HostAccountID: "a"})
				want := "a"
				if requested == argonHigh {
					want = "b"
				}
				if err != nil || got == nil || got.SelectedAccount.ID != want {
					t.Fatalf("%s: %+v %v", requested, got, err)
				}
			}
			before := sticky.CurrentBindings()
			_, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{ModelID: argonHigh, SessionID: "aux", IsAuxiliaryTask: true, HostAccountID: "a"})
			if err != nil || !reflect.DeepEqual(before, sticky.CurrentBindings()) {
				t.Fatal("auxiliary created binding")
			}
			p.BeginRelayAttempt("b", argonHigh).Complete(&model.RelayResult{StatusCode: 403})
			got, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{ModelID: argonHigh, SessionID: "parent::child", HostAccountID: "a"})
			if err != nil || got == nil || got.SelectedAccount.ID != "a" {
				t.Fatal("parent inheritance bypassed exact-model denial")
			}
			if bound, _ := sticky.GetBoundAccount("parent", "gemini"); bound != "a" {
				t.Fatal("cross-group binding changed")
			}
		})
	}
}

func TestAuxiliaryReuseFollowsSessionWhenAdmittedAndFallsBackWhenIneligible(t *testing.T) {
	accounts := []model.AccountInfo{relayTestAccount("a", true), relayTestAccount("b", false)}
	quotas := map[string]model.AccountQuotaSnapshot{"a": argonTestQuota("a", .8, time.Hour), "b": argonTestQuota("b", .8, 2*time.Hour)}
	// 当会话主账号已通过目标辅助模型准入（位于候选集 accounts）时，跨 Argon / Gemini / Claude 均统一复用同会话账号且不新增绑定。
	for _, tc := range []struct {
		boundGroup string
		requested  string
	}{
		{model.QuotaGroupGeminiArgon, "gemini"},
		{"gemini", argonHigh},
		{"claude", "gemini"},
	} {
		s := NewStickySessionAccountSelector()
		s.BindSession("session", tc.boundGroup, "b")
		got, err := s.SelectAccount(context.Background(), accounts, quotas, model.AccountDecisionContext{ModelID: tc.requested, SessionID: "session", IsAuxiliaryTask: true})
		if err != nil || got == nil || got.SelectedAccount == nil || got.SelectedAccount.ID != "b" || len(s.CurrentBindings()) != 1 {
			t.Fatalf("%s -> %s auxiliary should reuse admitted session account b: %+v %v", tc.boundGroup, tc.requested, got, err)
		}
	}

	// 当主账号 b 对辅助模型不合格（例如普通 Gemini 额度耗尽）时，必须安全降级至合格账号 a，且不得破坏主会话在 Argon 上的绑定。
	ineligibleQuotas := map[string]model.AccountQuotaSnapshot{
		"a": argonTestQuota("a", .8, time.Hour),
		"b": argonTestQuota("b", .8, 2*time.Hour),
	}
	bSnap := ineligibleQuotas["b"]
	for i := range bSnap.Groups {
		if bSnap.Groups[i].Family == "gemini" && bSnap.Groups[i].ID != model.QuotaGroupGeminiArgon {
			for j := range bSnap.Groups[i].Buckets {
				bSnap.Groups[i].Buckets[j].RemainingFraction = 0
				bSnap.Groups[i].Buckets[j].Percentage = 0
				bSnap.Groups[i].Buckets[j].IsExhausted = true
			}
		}
	}
	bSnap.Models = append(bSnap.Models, model.ModelQuotaInfo{ID: "gemini-3.5-flash-lite", Window: model.QuotaWindowFiveHour, RemainingFraction: 0, IsExhausted: true})
	aSnap := ineligibleQuotas["a"]
	aSnap.Models = append(aSnap.Models, model.ModelQuotaInfo{ID: "gemini-3.5-flash-lite", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.8})
	ineligibleQuotas["a"], ineligibleQuotas["b"] = aSnap, bSnap

	p := NewAccountPool(relayTestStore(t, accounts, ineligibleQuotas), WithStrategy(model.StrategyStickySession))
	p.GetStickySelector().BindSession("session", model.QuotaGroupGeminiArgon, "b")
	got, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{
		ModelID: "gemini-3.5-flash-lite", SessionID: "session", HostAccountID: "a", IsAuxiliaryTask: true,
	})
	if err != nil || got == nil || got.SelectedAccount == nil || got.SelectedAccount.ID != "a" {
		t.Fatalf("ineligible session account b must fall back to a: %+v %v", got, err)
	}
	if bound, ok := p.GetStickySelector().GetBoundAccount("session", model.QuotaGroupGeminiArgon); !ok || bound != "b" {
		t.Fatalf("fallback corrupted primary Argon binding: bound=%q ok=%v", bound, ok)
	}
}

func TestSWRRInterleavingAndTelemetryIsolation(t *testing.T) {
	accounts := []model.AccountInfo{relayTestAccount("a", true), relayTestAccount("b", false), relayTestAccount("c", false)}
	quotas := map[string]model.AccountQuotaSnapshot{}
	for i, acc := range accounts {
		quotas[acc.ID] = argonTestQuota(acc.ID, .8, time.Duration(i+1)*time.Hour)
	}
	telemetry := NewAccountTelemetryTracker()
	for range 20 {
		telemetry.RecordObservation("a", 10000, false, model.QuotaGroupGeminiArgon)
	}
	if telemetry.GetHealthScore("a", "gemini") != 1 || telemetry.GetHealthScore("a", model.QuotaGroupGeminiArgon) >= 1 || telemetry.GetHealthScore("a") >= 1 {
		t.Fatal("group health contaminated or aggregate lost")
	}
	mixed := NewSWRRAccountSelector(telemetry)
	isolated := map[string]*SWRRAccountSelector{"gemini": NewSWRRAccountSelector(telemetry), model.QuotaGroupGeminiArgon: NewSWRRAccountSelector(telemetry)}
	for range 20 {
		for _, group := range []string{"gemini", model.QuotaGroupGeminiArgon} {
			candidates := accounts
			if group == model.QuotaGroupGeminiArgon {
				candidates = accounts[:2]
			}
			dctx := model.AccountDecisionContext{ModelID: group}
			got, _ := mixed.SelectAccount(context.Background(), candidates, quotas, dctx)
			want, _ := isolated[group].SelectAccount(context.Background(), candidates, quotas, dctx)
			if got.SelectedAccount.ID != want.SelectedAccount.ID {
				t.Fatalf("interleaving advanced/cleared %s weights", group)
			}
		}
	}
}

func TestArgonHalfOpenLeaseAndLateFeedback(t *testing.T) {
	acc := relayTestAccount("a", true)
	p := NewAccountPool(relayTestStore(t, []model.AccountInfo{acc}, map[string]model.AccountQuotaSnapshot{acc.ID: argonTestQuota(acc.ID, .8, time.Hour)}))
	entry := p.circuitBreaker.getEntry(acc.ID, model.QuotaGroupGeminiArgon)
	entry.state = model.CircuitBreakerHalfOpen
	dctx := model.AccountDecisionContext{ModelID: argonHigh, HostAccountID: acc.ID}
	first, _ := p.SelectAccountWithContext(context.Background(), dctx)
	if first == nil {
		t.Fatal("probe not admitted")
	}
	if second, _ := p.SelectAccountWithContext(context.Background(), dctx); second != nil {
		t.Fatal("two simultaneous probes")
	}
	entry.probeLeaseTime = time.Now().Add(-time.Minute)
	next, _ := p.SelectNextAfterFailure(context.Background(), "other", dctx)
	if next == nil {
		t.Fatal("expired probe not replaced on retry")
	}
	// A begins only after B has replaced its expired reservation.
	old := p.BeginRelayAttempt(acc.ID, argonHigh, first.Reservation)
	current := p.BeginRelayAttempt(acc.ID, argonHigh, next.Reservation)
	old.Complete(&model.RelayResult{StatusCode: 200, IsSuccess: true})
	if !entry.halfOpenProbeLeased || entry.state != model.CircuitBreakerHalfOpen {
		t.Fatal("late success stole new probe")
	}
	current.Complete(&model.RelayResult{StatusCode: 401})
	if entry.halfOpenProbeLeased {
		t.Fatal("401 leaked lease")
	}
	reservation, ok := p.circuitBreaker.AcquireLease(acc.ID, model.QuotaGroupGeminiArgon)
	if !ok {
		t.Fatal("probe lease not released")
	}
	p.BeginRelayAttempt(acc.ID, argonHigh, reservation).Complete(&model.RelayResult{StatusCode: 200, IsSuccess: true})
	if state, _, _ := p.circuitBreaker.GetState(acc.ID, model.QuotaGroupGeminiArgon); state != model.CircuitBreakerClosed {
		t.Fatal("successful probe did not recover its group")
	}
}

func TestUnusedAttemptReservationDoesNotProduceFeedback(t *testing.T) {
	p := NewAccountPool(nil)
	entry := p.circuitBreaker.getEntry("a", model.QuotaGroupGeminiArgon)
	entry.state = model.CircuitBreakerHalfOpen
	reservation, ok := p.circuitBreaker.AcquireLease("a", model.QuotaGroupGeminiArgon)
	if !ok {
		t.Fatal("cannot reserve probe")
	}
	attempt := p.BeginRelayAttempt("a", argonHigh, reservation)
	attempt.Cancel()
	attempt.Complete(&model.RelayResult{StatusCode: 200, IsSuccess: true})
	if entry.halfOpenProbeLeased || len(p.telemetryTracker.stats) != 0 {
		t.Fatal("unused reservation leaked lease or fabricated feedback")
	}
}

func TestSharedQuotaRecoveryAllowsRelaxedButNotStrictSelection(t *testing.T) {
	for _, condition := range []string{"healthy", "no-reset", "expired"} {
		t.Run(condition, func(t *testing.T) {
			acc := relayTestAccount("a", true)
			snap := sharedArgonTestQuota("a")
			snap.Groups[0].Buckets[1].RemainingFraction = .01
			snap.Groups[0].Buckets[1].Percentage = 1
			switch condition {
			case "no-reset":
				snap.Groups[0].Buckets[0].ResetTimeEpochSeconds = nil
			case "expired":
				reset := time.Now().Add(-time.Second).Unix()
				snap.Groups[0].Buckets[0].ResetTimeEpochSeconds = &reset
			}
			quotas := map[string]model.AccountQuotaSnapshot{"a": snap}
			ct := NewCooldownTracker()
			ct.Record429("a", "quota/gemini", time.Minute, 100)
			ct.cooldowns["a:quota/gemini"] = time.Now().Add(-time.Second)
			ct.CleanRecovered(quotas, 5)
			if ct.IsCoolingDown("a", "quota/gemini") {
				t.Fatal("positive refreshed shared pool stayed exhausted")
			}
			cfg := model.AccountPoolRelayConfig{CandidateMinPercent: 5}
			dctx := model.AccountDecisionContext{ModelID: argonHigh}
			for _, relaxed := range []bool{false, true} {
				got := filterEligibleCandidates([]model.AccountInfo{acc}, quotas, dctx, cfg, ct, nil, relaxed, false)
				if (len(got) == 1) != (relaxed && condition == "healthy") {
					t.Fatalf("relaxed=%t candidates=%v", relaxed, got)
				}
			}
		})
	}
}

func TestDelayedAttemptCannotAdoptReplacementReservation(t *testing.T) {
	for _, path := range []string{"direct", "in-place", "reselection", "fallback", model.StrategyFailoverRelay, model.StrategyResetFirst, model.StrategyStickySession, model.StrategyRoundRobin} {
		for _, outcome := range []string{"cancel", "success", "failure", "unreserved success"} {
			t.Run(path+"/"+outcome, func(t *testing.T) {
				acc := relayTestAccount("a", true)
				accounts := []model.AccountInfo{acc}
				quotas := map[string]model.AccountQuotaSnapshot{"a": argonTestQuota("a", .8, time.Hour)}
				strategy := model.StrategyStickySession
				if path != "direct" {
					accounts = append(accounts, relayTestAccount("no-quota", false))
				}
				if path == model.StrategyFailoverRelay || path == model.StrategyResetFirst || path == model.StrategyRoundRobin {
					strategy = path
				}
				p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(strategy))
				entry := p.circuitBreaker.getEntry(acc.ID, model.QuotaGroupGeminiArgon)
				entry.state = model.CircuitBreakerHalfOpen
				dctx := model.AccountDecisionContext{ModelID: argonHigh, HostAccountID: acc.ID, SessionID: "session"}
				acquire := func() *model.RelayReservation {
					t.Helper()
					var decision *model.AccountSelectionDecision
					var err error
					switch path {
					case "in-place":
						token, ok := p.AcquireRetryLease(acc.ID, dctx)
						if !ok || token == nil {
							t.Fatal("retry reservation missing")
						}
						return token
					case "reselection":
						decision, err = p.SelectNextAfterFailure(context.Background(), "other", dctx)
					case "fallback":
						decision = p.selectLastGaspFallback(&acc, accounts, quotas, model.QuotaGroupGeminiArgon, p.getRelayConfig(), dctx)
					default:
						decision, err = p.SelectAccountWithContext(context.Background(), dctx)
					}
					if err != nil || decision == nil || decision.Reservation == nil {
						t.Fatalf("reservation missing: %+v %v", decision, err)
					}
					return decision.Reservation
				}
				first := acquire()
				entry.mu.Lock()
				entry.probeLeaseTime = time.Now().Add(-time.Minute)
				entry.mu.Unlock()
				second := acquire()
				if first.Generation == second.Generation {
					t.Fatal("replacement reused reservation generation")
				}
				// Deliberately begin A after B's acquisition, not before expiry.
				late := p.BeginRelayAttempt(acc.ID, argonHigh, first)
				switch outcome {
				case "cancel":
					late.Cancel()
				case "success":
					late.Complete(&model.RelayResult{StatusCode: 200, IsSuccess: true})
				case "failure":
					late.Complete(&model.RelayResult{StatusCode: 503})
				case "unreserved success":
					p.BeginRelayAttempt(acc.ID, argonHigh).Complete(&model.RelayResult{StatusCode: 200, IsSuccess: true})
				}
				if !entry.halfOpenProbeLeased || entry.state != model.CircuitBreakerHalfOpen || entry.generation != second.Generation {
					t.Fatal("A changed B's reservation")
				}
				p.BeginRelayAttempt(acc.ID, argonHigh, second).Cancel()
				if entry.halfOpenProbeLeased {
					t.Fatal("owner B could not release its reservation")
				}
			})
		}
	}
}

func TestHasQuotaExhaustionLockIsScopeLocal(t *testing.T) {
	ct := NewCooldownTracker()
	ct.MarkCooldown("a", time.Hour)
	ct.Record429("a", "", time.Hour, 100)
	ct.Record429("a", "default", time.Hour, 100)
	ct.MarkCooldown("a", time.Hour, "quota/gemini")
	if ct.HasQuotaExhaustionLock("a", "gemini") {
		t.Fatal("global/default locks or a deadline were mistaken for a scoped quota lock")
	}
	ct.Record429("a", "quota/claude", 0, 0)
	if !ct.HasQuotaExhaustionLock("a", "claude") {
		t.Fatal("quota lock without a deadline or positive version was ignored")
	}
	if ct.HasQuotaExhaustionLock("a", "gemini") || ct.HasQuotaExhaustionLock("b", "claude") {
		t.Fatal("quota lock leaked to another scope or account")
	}
}

func TestOrdinarySingleWindowQuotaRecovery(t *testing.T) {
	for _, family := range []string{"gemini", "claude"} {
		for _, window := range []string{"weekly", "five-hour"} {
			for _, condition := range []string{
				"healthy", "same-version", "older-version", "cooling", "empty", "expired", "no-reset",
				"disabled", "exhausted", "exhausted-flag", "negative", "nan", "infinity", "invalid-fraction",
				"fractional positive rounded to zero", "error", "forbidden",
			} {
				t.Run(family+"/"+window+"/"+condition, func(t *testing.T) {
					acc := relayTestAccount("a", true)
					snap := relayTestQuota("a", family, .8, .8)
					if window == "weekly" {
						snap.Groups[0].Buckets = snap.Groups[0].Buckets[:1]
					} else {
						snap.Groups[0].Buckets = snap.Groups[0].Buckets[1:]
					}
					ct := NewCooldownTracker()
					key := "a:quota/" + family
					ct.Record429("a", "quota/"+family, time.Minute, 100)
					ct.cooldowns[key] = time.Now().Add(-time.Second)
					switch condition {
					case "same-version":
						snap.FetchedAt = 100
					case "older-version":
						snap.FetchedAt = 99
					case "cooling":
						ct.cooldowns[key] = time.Now().Add(time.Hour)
					case "empty":
						snap.Groups = nil
					case "expired":
						reset := time.Now().Add(-time.Second).Unix()
						snap.Groups[0].Buckets[0].ResetTimeEpochSeconds = &reset
					case "no-reset":
						snap.Groups[0].Buckets[0].ResetTimeEpochSeconds = nil
					case "disabled":
						snap.Groups[0].Buckets[0].Disabled = true
					case "exhausted":
						snap.Groups[0].Buckets[0].RemainingFraction = 0
					case "exhausted-flag":
						snap.Groups[0].Buckets[0].IsExhausted = true
					case "negative":
						snap.Groups[0].Buckets[0].RemainingFraction = -.1
					case "nan":
						snap.Groups[0].Buckets[0].RemainingFraction = math.NaN()
					case "infinity":
						snap.Groups[0].Buckets[0].RemainingFraction = math.Inf(1)
					case "invalid-fraction":
						snap.Groups[0].Buckets[0].RemainingFraction = 1.1
					case "fractional positive rounded to zero":
						snap.Groups[0].Buckets[0].RemainingFraction = .004
						snap.Groups[0].Buckets[0].Percentage = 0
					case "error":
						snap.IsError = true
					case "forbidden":
						snap.IsForbidden = true
					}
					quotas := map[string]model.AccountQuotaSnapshot{"a": snap}
					ct.CleanRecovered(quotas, 5)
					wantRecovered := condition == "healthy" || condition == "expired" || condition == "no-reset" || condition == "fractional positive rounded to zero"
					if recovered := !ct.IsCoolingDown("a", "quota/"+family); recovered != wantRecovered {
						t.Fatalf("recovered=%t want %t", recovered, wantRecovered)
					}
					if condition == "expired" || condition == "no-reset" {
						got := filterEligibleCandidates([]model.AccountInfo{acc}, quotas, model.AccountDecisionContext{ModelID: family}, model.AccountPoolRelayConfig{CandidateMinPercent: 5}, ct, nil, false, false)
						if len(got) != 0 {
							t.Fatalf("quota recovery bypassed strict selection: %v", got)
						}
					}
					if condition == "healthy" {
						for _, relaxed := range []bool{false, true} {
							got := filterEligibleCandidates([]model.AccountInfo{acc}, quotas, model.AccountDecisionContext{ModelID: family}, model.AccountPoolRelayConfig{CandidateMinPercent: 5}, ct, nil, relaxed, false)
							// 单窗口快照的严格准入结论取决于缺的是哪个窗口：
							//   - 只有周桶：周桶本身已是充分证据，严格准入与放宽层同样放行。
							//     旧实现额外要求 5h 桶必须存在，导致同一份快照下严格策略拒绝、
							//     而单账号直通与 Sticky/RR 放行；账号越多反而越不可用。
							//   - 只有 5h 桶：缺周桶即缺重置时间证据，严格准入仍然拒绝，只有放宽层接受。
							wantCandidates := 1
							if window == "five-hour" && !relaxed {
								wantCandidates = 0
							}
							if len(got) != wantCandidates {
								t.Fatalf("window=%s relaxed=%t candidates=%v, want %d", window, relaxed, got, wantCandidates)
							}
						}
					}
				})
			}
		}
	}
}

func TestArgonFailoverRecoveryAndDashboard(t *testing.T) {
	for _, strategy := range []string{model.StrategyFailoverRelay, model.StrategyResetFirst} {
		t.Run(strategy, func(t *testing.T) {
			host, backup := relayTestAccount("host", true), relayTestAccount("backup", false)
			quotas := map[string]model.AccountQuotaSnapshot{host.ID: argonTestQuota(host.ID, .8, time.Hour), backup.ID: argonTestQuota(backup.ID, .8, 2*time.Hour)}
			p := NewAccountPool(relayTestStore(t, []model.AccountInfo{host, backup}, quotas), WithStrategy(strategy))
			p.BeginRelayAttempt(host.ID, argonHigh).Complete(&model.RelayResult{StatusCode: 429, FailureKind: "quota_exhausted"})
			got, _ := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{ModelID: argonHigh, HostAccountID: host.ID})
			if got == nil || got.SelectedAccount.ID != backup.ID {
				t.Fatal("Argon did not fail over")
			}
			p.CheckAndRestoreHostRelay()
			if serving := p.selectors.FindServingAccount(strategy, host.ID, model.QuotaGroupGeminiArgon); serving != backup.ID {
				t.Fatal("recovery bypassed Argon lock")
			}
			for _, assignment := range p.GetActiveRelayAssignments() {
				if assignment.SchedulingGroup == model.QuotaGroupGeminiArgon && assignment.Family != "gemini" {
					t.Fatal("Argon changed model family")
				}
			}
			p.ClearCooldown(host.ID)
			p.CheckAndRestoreHostRelay()
			if serving := p.selectors.FindServingAccount(strategy, host.ID, model.QuotaGroupGeminiArgon); serving != "" {
				t.Fatal("healthy host not restored")
			}
			if candidates := p.GetTopRelayBackupAccounts(host.ID, model.QuotaGroupGeminiArgon); len(candidates) != 1 || candidates[0].ID != backup.ID {
				t.Fatalf("dashboard group preview=%v", candidates)
			}
			snap := quotas[backup.ID]
			snap.Models = snap.Models[:1]
			if err := p.accountStore.SaveQuotaSnapshot(backup.ID, snap); err != nil {
				t.Fatal(err)
			}
			if candidates := p.GetTopRelayBackupAccounts(host.ID, model.QuotaGroupGeminiArgon); len(candidates) != 0 {
				t.Fatal("group preview guessed missing variant permission")
			}
			if candidates := p.GetTopRelayBackupAccounts(host.ID, argonHigh); len(candidates) != 1 {
				t.Fatal("exact model preview rejected known permission")
			}
		})
	}
}

func TestLocalAttemptFailureOnlyReleasesOwnedProbe(t *testing.T) {
	for _, kind := range []string{"client_cancelled", "downstream_error"} {
		t.Run(kind, func(t *testing.T) {
			p := NewAccountPool(nil)
			entry := p.circuitBreaker.getEntry("a", "gemini")
			entry.state = model.CircuitBreakerHalfOpen
			reservation, ok := p.circuitBreaker.AcquireLease("a", "gemini")
			if !ok {
				t.Fatal("probe not admitted")
			}
			attempt := p.BeginRelayAttempt("a", "gemini", reservation)
			attempt.Complete(&model.RelayResult{StatusCode: 429, FailureKind: kind})
			attempt.Complete(&model.RelayResult{StatusCode: 200, IsSuccess: true})
			if entry.halfOpenProbeLeased || entry.state != model.CircuitBreakerHalfOpen || entry.consecutiveFailures != 0 || len(p.telemetryTracker.stats) != 0 || p.cooldownTracker.IsCoolingDown("a") {
				t.Fatal("local failure changed upstream health or leaked its probe")
			}
			second, ok := p.circuitBreaker.AcquireLease("a", "gemini")
			if !ok {
				t.Fatal("local failure did not release probe")
			}
			// A stale local outcome may not release a replacement request reservation.
			p.BeginRelayAttempt("a", "gemini", reservation).Complete(&model.RelayResult{FailureKind: kind})
			if !entry.halfOpenProbeLeased || entry.generation != second.Generation {
				t.Fatal("local failure released another request probe")
			}
			p.BeginRelayAttempt("a", "gemini", second).Cancel()
		})
	}
}

func TestResetCooldownKeepsAttemptStartDeadline(t *testing.T) {
	for _, requested := range []string{"gemini", argonHigh} {
		t.Run(requested, func(t *testing.T) {
			acc := relayTestAccount("a", true)
			snap := relayTestQuota("a", "gemini", 0, .8)
			if requested == argonHigh {
				snap = argonTestQuota("a", 0, 2*time.Hour)
			}
			p := NewAccountPool(relayTestStore(t, []model.AccountInfo{acc}, map[string]model.AccountQuotaSnapshot{"a": snap}))
			attempt := p.BeginRelayAttempt("a", requested)
			weekly := FamilyWeeklyQuota(&snap, ResolveQuotaFamily(requested))
			want := time.Unix(*weekly.ResetTimeEpochSeconds+5, 0)
			if !attempt.cooldownDeadline.Equal(want) {
				t.Fatalf("deadline=%v want reset+5s=%v", attempt.cooldownDeadline, want)
			}
			// Simulate completing after the frozen reset without waiting hours or changing the duration.
			frozen := time.Now().Add(-time.Minute)
			attempt.cooldownDeadline = frozen
			attempt.Complete(&model.RelayResult{StatusCode: 429, FailureKind: "quota_exhausted"})
			until, ok := p.cooldownTracker.GetThawTime("a", "quota/"+ResolveQuotaFamily(requested))
			if !ok || !until.Equal(frozen) {
				t.Fatalf("attempt duration was added again: until=%v want=%v", until, frozen)
			}
			if !p.cooldownTracker.IsCoolingDown("a", "quota/"+ResolveQuotaFamily(requested)) {
				t.Fatal("elapsed deadline bypassed quota version lock")
			}
		})
	}
}

func TestCircuitBreakerIgnoresContextOverflowAndClientCancel(t *testing.T) {
	for _, tc := range []struct {
		name        string
		statusCode  int
		failureKind string
	}{
		{name: "context_overflow_400", statusCode: 400, failureKind: "context_overflow"},
		{name: "context_overflow_500", statusCode: 500, failureKind: "context_overflow"},
		{name: "client_cancelled_499_empty_kind", statusCode: 499, failureKind: ""},
		{name: "client_cancelled_499_named", statusCode: 499, failureKind: "client_cancelled"},
		{name: "client_cancelled_0_named", statusCode: 0, failureKind: "client_cancelled"},
		{name: "server_overloaded_503", statusCode: 503, failureKind: "server_overloaded"},
		{name: "server_overloaded_429", statusCode: 429, failureKind: "server_overloaded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			acc := relayTestAccount("a", true)
			snap := relayTestQuota("a", "gemini", .8, .8)
			p := NewAccountPool(relayTestStore(t, []model.AccountInfo{acc}, map[string]model.AccountQuotaSnapshot{"a": snap}))
			breaker := p.GetCircuitBreaker()

			// 连续触发超过熔断阈值次数，断路器计数与遥测 EWMA 均不得被污染
			for range FailuresToTrip + 2 {
				breaker.RecordAttemptFailure("a", "gemini", tc.statusCode, tc.failureKind)
				if tc.statusCode == 499 || tc.statusCode == 400 {
					breaker.RecordFailure("a", "gemini", tc.statusCode)
				}
				attempt := p.BeginRelayAttempt("a", "gemini-2.5-pro")
				attempt.Complete(&model.RelayResult{
					StatusCode:  tc.statusCode,
					DurationMs:  25,
					FailureKind: tc.failureKind,
				})
			}

			state, failures, _ := breaker.GetState("a", "gemini")
			if state != model.CircuitBreakerClosed || failures != 0 {
				t.Fatalf("unexpected breaker state=%s failures=%d (want CLOSED failures=0)", state, failures)
			}
			if p.cooldownTracker.IsCoolingDown("a", "gemini") {
				t.Fatal("non-account failure put account into cooldown")
			}
			_, rate := p.GetTelemetry().GetEWMA("a", "gemini")
			if rate != 1 {
				t.Fatalf("non-account failure penalized EWMA rate=%g (want 1)", rate)
			}
			savedAcc, err := p.accountStore.GetAccount(context.Background(), "a")
			if err != nil || savedAcc == nil || savedAcc.Status != model.AccountStatusActive {
				t.Fatalf("account status altered unexpectedly: %+v err=%v", savedAcc, err)
			}

			// HALF_OPEN 探针收到同类非账号错误时，应仅释放租约而不打回 OPEN
			for range FailuresToTrip {
				breaker.RecordFailure("a", "gemini", 503)
			}
			_, _, retryAt := breaker.GetState("a", "gemini")
			if wait := time.Until(retryAt); wait > 0 {
				time.Sleep(wait + time.Millisecond)
			}
			lease, ok := breaker.AcquireLease("a", "gemini")
			if !ok {
				t.Fatal("expected half-open lease")
			}
			probeAttempt := p.BeginRelayAttempt("a", "gemini-2.5-pro", lease)
			probeAttempt.Complete(&model.RelayResult{
				StatusCode:  tc.statusCode,
				DurationMs:  15,
				FailureKind: tc.failureKind,
			})
			stateAfter, _, _ := breaker.GetState("a", "gemini")
			if stateAfter != model.CircuitBreakerHalfOpen {
				t.Fatalf("probe failure state=%s want HALF_OPEN", stateAfter)
			}
			if !breaker.CanAcquireLease("a", "gemini", true) {
				t.Fatal("probe lease was not released after non-account failure")
			}
		})
	}
}

func TestRateLimitedAttemptHonorsRetryAfterCooldown(t *testing.T) {
	acc := relayTestAccount("a", true)
	snap := relayTestQuota("a", "gemini", .8, .8)
	p := NewAccountPool(relayTestStore(t, []model.AccountInfo{acc}, map[string]model.AccountQuotaSnapshot{"a": snap}))

	attempt := p.BeginRelayAttempt("a", "gemini-2.5-pro")
	attempt.SetRetryAfter(90 * time.Second)
	attempt.Complete(&model.RelayResult{
		StatusCode:  429,
		DurationMs:  40,
		FailureKind: "rate_limited",
	})

	until, ok := p.cooldownTracker.GetThawTime("a", "gemini")
	if !ok || until.Before(time.Now().Add(80*time.Second)) {
		t.Fatalf("expected ~90s cooldown honoring Retry-After, got ok=%v until=%v", ok, until)
	}
	if p.cooldownTracker.IsCoolingDown("a", "quota/gemini") {
		t.Fatal("transient rate_limited must not lock exhausted quota version")
	}
}

func TestCircuitBreakerIdleDecayAndPreflightDistinction(t *testing.T) {
	acc := relayTestAccount("a", true)
	snap := argonTestQuota("a", .8, time.Hour)
	p := NewAccountPool(relayTestStore(t, []model.AccountInfo{acc}, map[string]model.AccountQuotaSnapshot{"a": snap}))
	breaker := p.GetCircuitBreaker()

	// 1. CLOSED 态长期空闲后，历史零星失败计数必须衰减归零，不再跨越数小时叠加熔断
	breaker.RecordFailure("a", model.QuotaGroupGeminiArgon, 503)
	breaker.RecordFailure("a", model.QuotaGroupGeminiArgon, 503)
	entry := breaker.getEntry("a", model.QuotaGroupGeminiArgon)
	entry.mu.Lock()
	entry.lastFailureTime = time.Now().Add(-FailureResetIdleWindow - time.Second)
	entry.mu.Unlock()
	breaker.RecordFailure("a", model.QuotaGroupGeminiArgon, 503)
	if state, failures, _ := breaker.GetState("a", model.QuotaGroupGeminiArgon); state != model.CircuitBreakerClosed || failures != 1 {
		t.Fatalf("stale closed failures did not decay: state=%s failures=%d", state, failures)
	}

	// 2. HALF_OPEN 态距上次退避到期超过衰减窗口后再失败，tripCount 应重置为 1 而非继续指数放大
	for range FailuresToTrip {
		breaker.RecordFailure("a", model.QuotaGroupGeminiArgon, 503)
	}
	entry.mu.Lock()
	entry.state = model.CircuitBreakerHalfOpen
	entry.tripCount = 6
	entry.nextRetryTime = time.Now().Add(-TripCountDecayIdleWindow - time.Second)
	entry.mu.Unlock()
	breaker.RecordFailure("a", model.QuotaGroupGeminiArgon, 503)
	entry.mu.Lock()
	gotTripCount := entry.tripCount
	entry.mu.Unlock()
	if gotTripCount != 1 {
		t.Fatalf("stale half-open tripCount = %d, want 1", gotTripCount)
	}

	// 3. 全池仅因断路器熔断不可用时，预检归因必须是 ALL_CIRCUIT_BROKEN 而非 ALL_RATE_LIMITED
	if got := p.ResolvePreflightNoAccountReason("gemini", argonHigh); got != model.PreflightNoAccountReasonAllCircuitBroken {
		t.Fatalf("circuit-broken preflight reason = %q, want %q", got, model.PreflightNoAccountReasonAllCircuitBroken)
	}
	// 叠加 429 冷却后才归因为 ALL_RATE_LIMITED
	p.MarkCooldown("a", time.Minute, model.QuotaGroupGeminiArgon)
	if got := p.ResolvePreflightNoAccountReason("gemini", argonHigh); got != model.PreflightNoAccountReasonAllRateLimited {
		t.Fatalf("rate-limited preflight reason = %q, want %q", got, model.PreflightNoAccountReasonAllRateLimited)
	}
}

func TestGeminiRestrictedBlocksSharedArgonOnly(t *testing.T) {
	for _, shared := range []bool{true, false} {
		acc := relayTestAccount("a", true)
		acc.GeminiStatus = model.ProviderStatusRestricted
		snap := argonTestQuota(acc.ID, .8, time.Hour)
		if shared {
			snap = sharedArgonTestQuota(acc.ID)
		}
		quotas := map[string]model.AccountQuotaSnapshot{acc.ID: snap}
		p := NewAccountPool(relayTestStore(t, []model.AccountInfo{acc}, quotas))
		got := FilterEligibleCandidates([]model.AccountInfo{acc}, quotas, model.AccountDecisionContext{ModelID: argonHigh}, model.AccountPoolRelayConfig{CandidateMinPercent: 5}, p.cooldownTracker, p.circuitBreaker)
		if (len(got) == 0) != shared {
			t.Fatalf("shared=%v FilterEligibleCandidates len=%d, want blocked=%v", shared, len(got), shared)
		}
	}
}
