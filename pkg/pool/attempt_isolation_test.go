package pool

import (
	"context"
	"math"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const testGeminiModel = "gemini-4-argon-high"

func geminiModelTestQuota(id string, remaining float64, resetAfter time.Duration, models ...string) model.AccountQuotaSnapshot {
	snap := relayTestQuota(id, "gemini", remaining, remaining)
	reset := time.Now().Add(resetAfter).Unix()
	for i := range snap.Groups[0].Buckets {
		snap.Groups[0].Buckets[i].ResetTimeEpochSeconds = &reset
	}
	if len(models) == 0 {
		models = []string{testGeminiModel, "gemini-4-argon-medium", "gemini-4-argon-low"}
	}
	family := "gemini"
	for _, m := range models {
		snap.Models = append(snap.Models, model.ModelQuotaInfo{
			ID:                    m,
			Family:                &family,
			Window:                model.QuotaWindowFiveHour,
			RemainingFraction:     remaining,
			Percentage:            int(remaining * 100),
			IsExhausted:           remaining <= 0,
			ResetTimeEpochSeconds: &reset,
		})
	}
	return snap
}

func TestUrgencyScoresUseRemainingQuota(t *testing.T) {
	const now int64 = 1800000000
	for _, tc := range []struct {
		name       string
		shape      string
		remaining  float64
		shortReset bool
		wantWeekly float64
		wantFive   float64
	}{
		{"high balance", "ordinary", .8, false, 80, 80},
		{"low balance", "ordinary", .2, false, 20, 20},
		{"rounded zero", "ordinary", .001, false, 0, 0},
		{"minimum reset denominator", "ordinary", .2, true, 28800, 1200},
		{"missing windows fallback to models", "fallback", .2, false, 20, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap := relayTestQuota("account", "gemini", tc.remaining, tc.remaining)
			for bi := range snap.Groups[0].Buckets {
				q := &snap.Groups[0].Buckets[bi]
				reset := now + 86400
				if q.Window == model.QuotaWindowFiveHour {
					reset = now + 3600
				}
				if tc.shortReset {
					reset = now + 30
				}
				q.ResetTimeEpochSeconds = &reset
				q.RemainingFraction, q.Percentage = tc.remaining, int(tc.remaining*100)
			}
			if tc.shape == "fallback" {
				snap.Models = append(snap.Models, snap.Groups[0].Buckets...)
				snap.Groups[0].Buckets = nil
			}
			for _, score := range []struct {
				name string
				got  float64
				want float64
			}{
				{"weekly", WeeklyUrgencyScore(&snap, "gemini", now), tc.wantWeekly},
				{"5h", FiveHourUrgencyScore(&snap, "gemini", now), tc.wantFive},
				{"combined", CombinedUrgencyScore(&snap, "gemini", now), tc.wantFive + tc.wantWeekly*1.5},
			} {
				if math.IsNaN(score.got) || math.Abs(score.got-score.want) > 1e-9 {
					t.Errorf("%s score = %v, want %v", score.name, score.got, score.want)
				}
			}
		})
	}
}

func TestUrgencyScoresRejectInvalidQuota(t *testing.T) {
	const now int64 = 1800000000
	for _, invalid := range []string{
		"nil", "missing buckets", "forbidden", "error", "zero", "exhausted flag",
		"negative", "above one", "nan", "positive infinity", "negative infinity",
		"missing reset", "past reset", "reset now",
	} {
		t.Run(invalid, func(t *testing.T) {
			value := relayTestQuota("account", "gemini", .5, .5)
			snap := &value
			for bi := range snap.Groups[0].Buckets {
				q := &snap.Groups[0].Buckets[bi]
				reset := now + 3600
				q.ResetTimeEpochSeconds = &reset
				switch invalid {
				case "zero":
					q.RemainingFraction = 0
				case "exhausted flag":
					q.IsExhausted = true
				case "negative":
					q.RemainingFraction = -.1
				case "above one":
					q.RemainingFraction = 1.1
				case "nan":
					q.RemainingFraction = math.NaN()
				case "positive infinity":
					q.RemainingFraction = math.Inf(1)
				case "negative infinity":
					q.RemainingFraction = math.Inf(-1)
				case "missing reset":
					q.ResetTimeEpochSeconds = nil
				case "past reset":
					reset = now - 1
				case "reset now":
					reset = now
				}
			}
			switch invalid {
			case "nil":
				snap = nil
			case "missing buckets":
				snap.Groups, snap.Models = nil, nil
			case "forbidden":
				snap.IsForbidden = true
			case "error":
				snap.IsError = true
			}
			if weekly, five, combined := WeeklyUrgencyScore(snap, "gemini", now), FiveHourUrgencyScore(snap, "gemini", now), CombinedUrgencyScore(snap, "gemini", now); weekly != 0 || five != 0 || combined != 0 {
				t.Fatalf("invalid quota scores: weekly=%v, 5h=%v, combined=%v", weekly, five, combined)
			}
		})
	}
}

func invalidGeminiModelQuota(id, guard string) model.AccountQuotaSnapshot {
	snap := geminiModelTestQuota(id, .8, time.Hour)
	switch guard {
	case "disabled":
		snap.Models[0] = model.ModelQuotaInfo{ID: testGeminiModel, Disabled: true}
	case "disabled sentinel":
		snap.Models = append(snap.Models, model.ModelQuotaInfo{ID: "gemini-4-argon-disabled", Disabled: true})
	case "no exact model":
		snap.Models = snap.Models[1:]
	case "group only":
		snap.Models = nil
	case "weekly exhausted":
		snap.Groups[0].Buckets[0].RemainingFraction = 0
		snap.Groups[0].Buckets[0].Percentage = 0
	case "five-hour exhausted":
		snap.Groups[0].Buckets[1].RemainingFraction = 0
		snap.Groups[0].Buckets[1].Percentage = 0
	case "exhausted flag":
		snap.Groups[0].Buckets[0].IsExhausted = true
	case "forbidden":
		snap.IsForbidden = true
	case "error":
		snap.IsError = true
	}
	return snap
}

func TestOfficialGuardsAcrossSelectionPaths(t *testing.T) {
	for _, strategy := range allPoolStrategies {
		for _, guard := range []string{"disabled", "disabled sentinel", "no exact model", "group only", "weekly exhausted", "five-hour exhausted", "exhausted flag", "forbidden", "error", "no snapshot"} {
			t.Run(string(strategy)+"/"+guard, func(t *testing.T) {
				host, backup := relayTestAccount("host", true), relayTestAccount("backup", false)
				accounts := []model.AccountInfo{host, backup}
				quotas := map[string]model.AccountQuotaSnapshot{}
				if guard != "no snapshot" {
					for _, acc := range accounts {
						quotas[acc.ID] = invalidGeminiModelQuota(acc.ID, guard)
					}
				}
				p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(strategy))
				dCtx := model.AccountDecisionContext{HostAccountID: host.ID, ModelID: testGeminiModel, SessionID: "session"}
				p.GetStickySelector().BindSession("session", "gemini", host.ID)
				if got, err := p.SelectAccountWithContext(context.Background(), dCtx); err != nil || got != nil {
					t.Fatalf("initial selection bypassed %s: %+v, %v", guard, got, err)
				}
				if got, err := p.SelectNextAfterFailure(context.Background(), host.ID, dCtx); err != nil || got != nil {
					t.Fatalf("reselection bypassed %s: %+v, %v", guard, got, err)
				}
				if got := p.lastGaspForTest(&host, accounts, quotas, p.getRelayConfig(), dCtx); got != nil {
					t.Fatalf("last-gasp bypassed %s: %+v", guard, got)
				}
				if got := p.GetRankedBackupCandidates(host.ID, testGeminiModel); len(got) != 0 {
					t.Fatalf("backup ranking bypassed %s: %+v", guard, got)
				}
			})
		}
	}
}

func TestRevokedModelSupportCannotReuseBindings(t *testing.T) {
	for _, strategy := range allPoolStrategies {
		for _, mode := range []string{"session", "subagent", "auxiliary", "retry"} {
			for _, guard := range []string{"disabled", "no exact model"} {
				t.Run(string(strategy)+"/"+mode+"/"+guard, func(t *testing.T) {
					host, serving, next := relayTestAccount("host", true), relayTestAccount("serving", false), relayTestAccount("next", false)
					accounts := []model.AccountInfo{host, serving, next}
					quotas := map[string]model.AccountQuotaSnapshot{
						host.ID:    invalidGeminiModelQuota(host.ID, "disabled"),
						serving.ID: geminiModelTestQuota(serving.ID, .8, time.Hour),
						next.ID:    invalidGeminiModelQuota(next.ID, "no exact model"),
					}
					p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(strategy))
					dCtx := model.AccountDecisionContext{HostAccountID: host.ID, ModelID: testGeminiModel, SessionID: "parent"}
					initial, err := p.SelectAccountWithContext(context.Background(), dCtx)
					if err != nil || initial == nil || initial.SelectedAccount == nil || initial.SelectedAccount.ID != serving.ID {
						t.Fatalf("initial serving account = %+v, %v", initial, err)
					}
					for id, snap := range map[string]model.AccountQuotaSnapshot{
						serving.ID: invalidGeminiModelQuota(serving.ID, guard),
						next.ID:    geminiModelTestQuota(next.ID, .8, time.Hour),
					} {
						if err := p.accountStore.SaveQuotaSnapshot(id, snap); err != nil {
							t.Fatal(err)
						}
					}
					if mode == "subagent" {
						dCtx.SessionID, dCtx.ParentSessionID, dCtx.IsSubagent = "child", "parent", true
					}
					dCtx.IsAuxiliaryTask = mode == "auxiliary"
					var got *model.AccountSelectionDecision
					if mode == "retry" {
						got, err = p.SelectNextAfterFailure(context.Background(), host.ID, dCtx)
					} else {
						got, err = p.SelectAccountWithContext(context.Background(), dCtx)
					}
					if err != nil || got == nil || got.SelectedAccount == nil || got.SelectedAccount.ID != next.ID {
						t.Fatalf("revoked serving account reused (%s): %+v, %v", guard, got, err)
					}
				})
			}
		}
	}
}

func TestLocationUnsupportedCooldownAndGeminiRestrictedPreflight(t *testing.T) {
	// 1. location_unsupported 施加短时全账号级冷却并清理粘性会话绑定，不写永久封禁。
	acc := relayTestAccount("loc-acc", true)
	snap := geminiModelTestQuota(acc.ID, .85, 24*time.Hour, "gemini-pro-orchestrator-argon")
	p := NewAccountPool(relayTestStore(t, []model.AccountInfo{acc}, map[string]model.AccountQuotaSnapshot{acc.ID: snap}))
	p.GetStickySelector().BindSession("sess-loc", "gemini", acc.ID)
	p.BeginRelayAttempt(acc.ID, "gemini-pro-orchestrator-argon").Complete(&model.RelayResult{
		StatusCode:  400,
		FailureKind: "location_unsupported",
	})
	if !p.cooldownTracker.IsCoolingDown(acc.ID, "gemini") || !p.cooldownTracker.IsCoolingDown(acc.ID, "claude") {
		t.Fatal("expected account-wide short cooldown on location_unsupported")
	}
	if _, bound := p.GetStickySelector().GetBoundAccount("sess-loc", "gemini"); bound {
		t.Fatal("expected sticky session binding invalidated on location_unsupported")
	}
	if p.accountStore.GetAccounts()[0].IsSuspended() {
		t.Fatal("location_unsupported must not mark account suspended")
	}

	// 2. GeminiStatus=RESTRICTED 统一拦截全部 Gemini 模型（含 gemini-4-argon-*），且预检归入 MODEL_UNSUPPORTED。
	restricted := relayTestAccount("gem-restricted", true)
	restricted.GeminiStatus = model.ProviderStatusRestricted
	ordSnap := geminiModelTestQuota(restricted.ID, 0.9, 24*time.Hour, "gemini-2.5-pro", testGeminiModel)
	quotas := map[string]model.AccountQuotaSnapshot{restricted.ID: ordSnap}
	p2 := NewAccountPool(relayTestStore(t, []model.AccountInfo{restricted}, quotas))
	for _, modelID := range []string{"gemini-2.5-pro", testGeminiModel} {
		got := FilterEligibleCandidates([]model.AccountInfo{restricted}, quotas, model.AccountDecisionContext{ModelID: modelID}, model.AccountPoolRelayConfig{CandidateMinPercent: 5}, p2.cooldownTracker, p2.circuitBreaker)
		if len(got) != 0 {
			t.Fatalf("GeminiStatus=RESTRICTED allowed %s: %+v", modelID, got)
		}
		if reason := p2.ResolvePreflightNoAccountReason("gemini", modelID); reason != model.PreflightNoAccountReasonModelUnsupported {
			t.Fatalf("preflight reason for GeminiStatus=RESTRICTED (%s) = %q, want %q", modelID, reason, model.PreflightNoAccountReasonModelUnsupported)
		}
	}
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
				quotas[acc.ID] = geminiModelTestQuota(acc.ID, remaining, 2*time.Hour)
			}
			cs, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
			if err != nil {
				t.Fatal(err)
			}
			if err := cs.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.RateLimitCooldownSeconds = 90; return nil }); err != nil {
				t.Fatal(err)
			}
			p := NewAccountPool(relayTestStore(t, []model.AccountInfo{acc}, quotas), WithConfigStore(cs))
			attempt := p.BeginRelayAttempt(acc.ID, testGeminiModel)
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
			until, ok := p.cooldownTracker.GetThawTime(acc.ID, "gemini")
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
	for _, tc := range []struct {
		name, requested, kind                        string
		status, count                                int
		geminiBlocked, claudeBlocked, siblingBlocked bool
	}{
		{"gemini quota", testGeminiModel, "quota_exhausted", 429, 1, true, false, true},
		{"claude quota", "claude-sonnet-4", "quota_exhausted", 429, 1, false, true, false},
		{"gemini transient", testGeminiModel, "", 429, 1, true, false, true},
		{"claude transient", "claude-sonnet-4", "", 429, 1, false, true, false},
		{"gemini model denied", testGeminiModel, "", 403, 1, true, false, false},
		{"gemini server errors", testGeminiModel, "", 503, FailuresToTrip, true, false, true},
		{"account revoked", testGeminiModel, "account_unavailable", 403, 1, true, true, true},
		{"client cancelled", testGeminiModel, "client_cancelled", 429, FailuresToTrip, false, false, false},
		{"downstream failed", testGeminiModel, "downstream_error", 503, FailuresToTrip, false, false, false},
		{"upstream transport", testGeminiModel, "upstream_transport", 0, FailuresToTrip, true, false, true},
		{"transport is not model denial", testGeminiModel, "upstream_transport", 403, FailuresToTrip, true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			acc := relayTestAccount("a", true)
			snap := geminiModelTestQuota(acc.ID, .8, time.Hour, testGeminiModel, "gemini-2.5-pro")
			claudeSnap := relayTestQuota(acc.ID, "claude", .8, .8)
			snap.Groups = append(snap.Groups, claudeSnap.Groups...)
			snap.Models = append(snap.Models, model.ModelQuotaInfo{ID: "claude-sonnet-4", Window: model.QuotaWindowUnknown})
			quotas := map[string]model.AccountQuotaSnapshot{acc.ID: snap}
			p := NewAccountPool(relayTestStore(t, []model.AccountInfo{acc}, quotas))
			for range tc.count {
				p.BeginRelayAttempt(acc.ID, tc.requested).Complete(&model.RelayResult{StatusCode: tc.status, FailureKind: tc.kind})
			}
			for requested, blocked := range map[string]bool{
				testGeminiModel:   tc.geminiBlocked,
				"claude-sonnet-4": tc.claudeBlocked,
				"gemini-2.5-pro":  tc.siblingBlocked,
			} {
				got := FilterEligibleCandidates([]model.AccountInfo{acc}, quotas, model.AccountDecisionContext{ModelID: requested}, model.AccountPoolRelayConfig{CandidateMinPercent: 5}, p.cooldownTracker, p.circuitBreaker)
				if (len(got) == 0) != blocked {
					t.Errorf("%s blocked=%t want %t", requested, len(got) == 0, blocked)
				}
			}
			if tc.name == "gemini transient" || tc.name == "claude transient" {
				if len(p.cooldownTracker.exhaustedVersions) != 0 {
					t.Fatal("ambiguous 429 acquired quota version lock")
				}
			}
			if tc.name == "gemini model denied" && p.accountStore.GetAccounts()[0].GeminiStatus != model.ProviderStatusAvailable {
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

func TestAttemptFreezesScopeAndVersionAcrossRefresh(t *testing.T) {
	acc := relayTestAccount("a", true)
	initial := geminiModelTestQuota(acc.ID, .8, time.Hour)
	refreshed := geminiModelTestQuota(acc.ID, .8, time.Hour)
	initial.FetchedAt, refreshed.FetchedAt = 100, 200
	p := NewAccountPool(relayTestStore(t, []model.AccountInfo{acc}, map[string]model.AccountQuotaSnapshot{acc.ID: initial}))
	attempt := p.BeginRelayAttempt(acc.ID, testGeminiModel)
	if err := p.accountStore.SaveQuotaSnapshot(acc.ID, refreshed); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			attempt.Complete(&model.RelayResult{StatusCode: 429, FailureKind: "quota_exhausted"})
		})
	}
	wg.Wait()
	key := cooldownKey(acc.ID, "quota/gemini")
	if got := p.cooldownTracker.exhaustedVersions[key]; got != 100 {
		t.Fatalf("version=%d; must retain attempt-start version", got)
	}
	if len(p.cooldownTracker.exhaustedVersions) != 1 {
		t.Fatal("feedback wrote multiple quota pools")
	}
	if p.telemetryTracker.stats[acc.ID].observationCount != 1 || p.telemetryTracker.stats[acc.ID+":gemini"].observationCount != 1 {
		t.Fatal("attempt counted more than once")
	}
	p.BeginRelayAttempt(acc.ID, "claude-sonnet-4").Complete(&model.RelayResult{StatusCode: 200, IsSuccess: true})
	if _, ok := p.cooldownTracker.exhaustedVersions[key]; !ok {
		t.Fatal("other family success cleared quota lock")
	}
}

func TestLateExhaustionDoesNotWeakenNewerQuotaLock(t *testing.T) {
	ct := NewCooldownTracker()
	ct.Record429("a", "quota/gemini", time.Hour, 200)
	ct.Record429("a", "quota/gemini", time.Second, 100)
	if ct.exhaustedVersions["a:quota/gemini"] != 200 || time.Until(ct.cooldowns["a:quota/gemini"]) < 59*time.Minute {
		t.Fatal("late old failure weakened newer lock")
	}
}

func TestFamilyStickyAndParentIsolation(t *testing.T) {
	for _, strategy := range []string{model.StrategyStickySession, model.StrategyRoundRobin} {
		t.Run(strategy, func(t *testing.T) {
			accounts := []model.AccountInfo{relayTestAccount("a", true), relayTestAccount("b", false)}
			quotas := make(map[string]model.AccountQuotaSnapshot)
			for i, acc := range accounts {
				snap := geminiModelTestQuota(acc.ID, .8, time.Duration(i+1)*time.Hour, "gemini-2.5-pro", testGeminiModel)
				snap.Groups = append(snap.Groups, relayTestQuota(acc.ID, "claude", .8, .8).Groups...)
				snap.Models = append(snap.Models, model.ModelQuotaInfo{ID: "claude-sonnet-4", Window: model.QuotaWindowUnknown})
				quotas[acc.ID] = snap
			}
			p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(strategy))
			sticky := p.GetStickySelector()
			sticky.BindSession("parent", "gemini", "a")
			sticky.BindSession("parent", "claude", "b")
			for _, requested := range []string{"gemini-2.5-pro", "claude-sonnet-4"} {
				got, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{ModelID: requested, SessionID: "parent::child", HostAccountID: "a"})
				want := "a"
				if requested == "claude-sonnet-4" {
					want = "b"
				}
				if err != nil || got == nil || got.SelectedAccount.ID != want {
					t.Fatalf("%s: %+v %v", requested, got, err)
				}
			}
			before := sticky.CurrentBindings()
			_, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{ModelID: testGeminiModel, SessionID: "aux", IsAuxiliaryTask: true, HostAccountID: "a"})
			if err != nil || !reflect.DeepEqual(before, sticky.CurrentBindings()) {
				t.Fatal("auxiliary created binding")
			}
			p.BeginRelayAttempt("b", "claude-sonnet-4").Complete(&model.RelayResult{StatusCode: 403})
			got, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{ModelID: "claude-sonnet-4", SessionID: "parent::child", HostAccountID: "a"})
			if err != nil || got == nil || got.SelectedAccount.ID != "a" {
				t.Fatal("parent inheritance bypassed exact-model denial")
			}
			if bound, _ := sticky.GetBoundAccount("parent", "gemini"); bound != "a" {
				t.Fatal("cross-family binding changed")
			}
		})
	}
}

func TestAuxiliaryReuseFollowsSessionWhenAdmittedAndFallsBackWhenIneligible(t *testing.T) {
	accounts := []model.AccountInfo{relayTestAccount("a", true), relayTestAccount("b", false)}
	quotas := make(map[string]model.AccountQuotaSnapshot)
	for i, acc := range accounts {
		snap := geminiModelTestQuota(acc.ID, .8, time.Duration(i+1)*time.Hour, "gemini-3.5-flash-lite", testGeminiModel)
		snap.Groups = append(snap.Groups, relayTestQuota(acc.ID, "claude", .8, .8).Groups...)
		snap.Models = append(snap.Models, model.ModelQuotaInfo{ID: "claude-sonnet-4", Window: model.QuotaWindowUnknown})
		quotas[acc.ID] = snap
	}
	// 当会话主账号已通过目标辅助模型准入（位于候选集 accounts）时，跨 Gemini / Claude 均统一复用同会话账号且不新增绑定。
	for _, tc := range []struct {
		boundGroup string
		requested  string
	}{
		{"claude", "gemini"},
		{"gemini", "claude"},
		{"gemini", testGeminiModel},
	} {
		s := NewStickySessionAccountSelector()
		s.BindSession("session", tc.boundGroup, "b")
		got, err := s.SelectAccount(context.Background(), accounts, quotas, model.AccountDecisionContext{ModelID: tc.requested, SessionID: "session", IsAuxiliaryTask: true})
		if err != nil || got == nil || got.SelectedAccount == nil || got.SelectedAccount.ID != "b" || len(s.CurrentBindings()) != 1 {
			t.Fatalf("%s -> %s auxiliary should reuse admitted session account b: %+v %v", tc.boundGroup, tc.requested, got, err)
		}
	}

	// 当主账号 b 对辅助模型不合格（例如 Gemini 额度耗尽）时，必须安全降级至合格账号 a，且不得破坏主会话在 Claude 上的绑定。
	bSnap := quotas["b"]
	for j := range bSnap.Groups[0].Buckets {
		bSnap.Groups[0].Buckets[j].RemainingFraction = 0
		bSnap.Groups[0].Buckets[j].Percentage = 0
		bSnap.Groups[0].Buckets[j].IsExhausted = true
	}
	quotas["b"] = bSnap

	p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(model.StrategyStickySession))
	p.GetStickySelector().BindSession("session", "claude", "b")
	got, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{
		ModelID: "gemini-3.5-flash-lite", SessionID: "session", HostAccountID: "a", IsAuxiliaryTask: true,
	})
	if err != nil || got == nil || got.SelectedAccount == nil || got.SelectedAccount.ID != "a" {
		t.Fatalf("ineligible session account b must fall back to a: %+v %v", got, err)
	}
	if bound, ok := p.GetStickySelector().GetBoundAccount("session", "claude"); !ok || bound != "b" {
		t.Fatalf("fallback corrupted primary Claude binding: bound=%q ok=%v", bound, ok)
	}
}

func TestSWRRInterleavingAndTelemetryIsolation(t *testing.T) {
	accounts := []model.AccountInfo{relayTestAccount("a", true), relayTestAccount("b", false), relayTestAccount("c", false)}
	quotas := map[string]model.AccountQuotaSnapshot{}
	for i, acc := range accounts {
		snap := geminiModelTestQuota(acc.ID, .8, time.Duration(i+1)*time.Hour)
		snap.Groups = append(snap.Groups, relayTestQuota(acc.ID, "claude", .8, .8).Groups...)
		quotas[acc.ID] = snap
	}
	telemetry := NewAccountTelemetryTracker()
	for range 20 {
		telemetry.RecordObservation("a", 10000, false, "claude")
	}
	if telemetry.GetHealthScore("a", "gemini") != 1 || telemetry.GetHealthScore("a", "claude") >= 1 || telemetry.GetHealthScore("a") >= 1 {
		t.Fatal("group health contaminated or aggregate lost")
	}
	mixed := NewSWRRAccountSelector(telemetry)
	isolated := map[string]*SWRRAccountSelector{"gemini": NewSWRRAccountSelector(telemetry), "claude": NewSWRRAccountSelector(telemetry)}
	for range 20 {
		for _, group := range []string{"gemini", "claude"} {
			candidates := accounts
			if group == "claude" {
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

func TestHalfOpenLeaseAndLateFeedback(t *testing.T) {
	acc := relayTestAccount("a", true)
	p := NewAccountPool(relayTestStore(t, []model.AccountInfo{acc}, map[string]model.AccountQuotaSnapshot{acc.ID: geminiModelTestQuota(acc.ID, .8, time.Hour)}))
	entry := p.circuitBreaker.getEntry(acc.ID, "gemini")
	entry.state = model.CircuitBreakerHalfOpen
	dctx := model.AccountDecisionContext{ModelID: testGeminiModel, HostAccountID: acc.ID}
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
	old := p.BeginRelayAttempt(acc.ID, testGeminiModel, first.Reservation)
	current := p.BeginRelayAttempt(acc.ID, testGeminiModel, next.Reservation)
	old.Complete(&model.RelayResult{StatusCode: 200, IsSuccess: true})
	if !entry.halfOpenProbeLeased || entry.state != model.CircuitBreakerHalfOpen {
		t.Fatal("late success stole new probe")
	}
	current.Complete(&model.RelayResult{StatusCode: 401})
	if entry.halfOpenProbeLeased {
		t.Fatal("401 leaked lease")
	}
	reservation, ok := p.circuitBreaker.AcquireLease(acc.ID, "gemini")
	if !ok {
		t.Fatal("probe lease not released")
	}
	p.BeginRelayAttempt(acc.ID, testGeminiModel, reservation).Complete(&model.RelayResult{StatusCode: 200, IsSuccess: true})
	if state, _, _ := p.circuitBreaker.GetState(acc.ID, "gemini"); state != model.CircuitBreakerClosed {
		t.Fatal("successful probe did not recover its group")
	}
}

func TestUnusedAttemptReservationDoesNotProduceFeedback(t *testing.T) {
	p := NewAccountPool(nil)
	entry := p.circuitBreaker.getEntry("a", "gemini")
	entry.state = model.CircuitBreakerHalfOpen
	reservation, ok := p.circuitBreaker.AcquireLease("a", "gemini")
	if !ok {
		t.Fatal("cannot reserve probe")
	}
	attempt := p.BeginRelayAttempt("a", testGeminiModel, reservation)
	attempt.Cancel()
	attempt.Complete(&model.RelayResult{StatusCode: 200, IsSuccess: true})
	if entry.halfOpenProbeLeased || len(p.telemetryTracker.stats) != 0 {
		t.Fatal("unused reservation leaked lease or fabricated feedback")
	}
}

func TestQuotaRecoveryAllowsRelaxedButNotStrictSelection(t *testing.T) {
	for _, condition := range []string{"healthy", "no-reset", "expired"} {
		t.Run(condition, func(t *testing.T) {
			acc := relayTestAccount("a", true)
			snap := geminiModelTestQuota("a", .8, time.Hour)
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
			ct.CleanRecovered(quotas, model.QuotaThresholds{FiveHour: 5, Weekly: 5})
			if ct.IsCoolingDown("a", "quota/gemini") {
				t.Fatal("positive refreshed pool stayed exhausted")
			}
			cfg := model.AccountPoolRelayConfig{CandidateMinPercent: 5}
			dctx := model.AccountDecisionContext{ModelID: testGeminiModel}
			for _, relaxed := range []bool{false, true} {
				got := filterEligibleCandidates([]model.AccountInfo{acc}, quotas, dctx, cfg, ct, nil, relaxed, false)
				if (len(got) == 1) != relaxed {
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
				quotas := map[string]model.AccountQuotaSnapshot{"a": geminiModelTestQuota("a", .8, time.Hour)}
				strategy := model.StrategyStickySession
				if path != "direct" {
					accounts = append(accounts, relayTestAccount("no-quota", false))
				}
				if path == model.StrategyFailoverRelay || path == model.StrategyResetFirst || path == model.StrategyRoundRobin {
					strategy = path
				}
				p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(strategy))
				entry := p.circuitBreaker.getEntry(acc.ID, "gemini")
				entry.state = model.CircuitBreakerHalfOpen
				dctx := model.AccountDecisionContext{ModelID: testGeminiModel, HostAccountID: acc.ID, SessionID: "session"}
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
						decision = p.lastGaspForTest(&acc, accounts, quotas, p.getRelayConfig(), dctx)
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
				late := p.BeginRelayAttempt(acc.ID, testGeminiModel, first)
				switch outcome {
				case "cancel":
					late.Cancel()
				case "success":
					late.Complete(&model.RelayResult{StatusCode: 200, IsSuccess: true})
				case "failure":
					late.Complete(&model.RelayResult{StatusCode: 503})
				case "unreserved success":
					p.BeginRelayAttempt(acc.ID, testGeminiModel).Complete(&model.RelayResult{StatusCode: 200, IsSuccess: true})
				}
				if !entry.halfOpenProbeLeased || entry.state != model.CircuitBreakerHalfOpen || entry.generation != second.Generation {
					t.Fatal("A changed B's reservation")
				}
				p.BeginRelayAttempt(acc.ID, testGeminiModel, second).Cancel()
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
					ct.CleanRecovered(quotas, model.QuotaThresholds{FiveHour: 5, Weekly: 5})
					wantRecovered := condition == "healthy" || condition == "expired" || condition == "no-reset" || condition == "fractional positive rounded to zero"
					if recovered := !ct.IsCoolingDown("a", "quota/"+family); recovered != wantRecovered {
						t.Fatalf("recovered=%t want %t", recovered, wantRecovered)
					}
					if condition == "expired" || condition == "no-reset" || condition == "healthy" {
						for _, relaxed := range []bool{false, true} {
							got := filterEligibleCandidates([]model.AccountInfo{acc}, quotas, model.AccountDecisionContext{ModelID: family}, model.AccountPoolRelayConfig{CandidateMinPercent: 5}, ct, nil, relaxed, false)
							// 只要存在至少一个健康的真实配额窗口，不因缺少另一窗口、
							// 上游对满额桶省略 resetTime 或重置时刻刚过期而阻断有额度的账号。
							if len(got) != 1 {
								t.Fatalf("window=%s condition=%s relaxed=%t candidates=%v, want 1", window, condition, relaxed, got)
							}
						}
					}
				})
			}
		}
	}
}

func TestFailoverRecoveryAndDashboard(t *testing.T) {
	for _, strategy := range []string{model.StrategyFailoverRelay, model.StrategyResetFirst} {
		t.Run(strategy, func(t *testing.T) {
			host, backup := relayTestAccount("host", true), relayTestAccount("backup", false)
			quotas := map[string]model.AccountQuotaSnapshot{
				host.ID:   geminiModelTestQuota(host.ID, .8, time.Hour),
				backup.ID: geminiModelTestQuota(backup.ID, .8, 2*time.Hour),
			}
			p := NewAccountPool(relayTestStore(t, []model.AccountInfo{host, backup}, quotas), WithStrategy(strategy))
			p.BeginRelayAttempt(host.ID, testGeminiModel).Complete(&model.RelayResult{StatusCode: 429, FailureKind: "quota_exhausted"})
			got, _ := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{ModelID: testGeminiModel, HostAccountID: host.ID})
			if got == nil || got.SelectedAccount.ID != backup.ID {
				t.Fatal("gemini did not fail over")
			}
			p.CheckAndRestoreHostRelay()
			if serving := p.selectors.FindServingAccount(strategy, host.ID, "gemini"); serving != backup.ID {
				t.Fatal("recovery bypassed quota lock")
			}
			for _, assignment := range p.GetActiveRelayAssignments() {
				if assignment.SchedulingGroup == "gemini" && assignment.Family != "gemini" {
					t.Fatal("assignment changed model family")
				}
			}
			p.ClearCooldown(host.ID)
			p.CheckAndRestoreHostRelay()
			if serving := p.selectors.FindServingAccount(strategy, host.ID, "gemini"); serving != "" {
				t.Fatal("healthy host not restored")
			}
			if candidates := p.GetTopRelayBackupAccounts(host.ID, "gemini"); len(candidates) != 1 || candidates[0].ID != backup.ID {
				t.Fatalf("dashboard group preview=%v", candidates)
			}
			if candidates := p.GetTopRelayBackupAccounts(host.ID, testGeminiModel); len(candidates) != 1 {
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
	for _, requested := range []string{"gemini", "claude"} {
		t.Run(requested, func(t *testing.T) {
			acc := relayTestAccount("a", true)
			snap := relayTestQuota("a", requested, 0, .8)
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

func TestRateLimitedAttemptConcurrentRetryAfter(t *testing.T) {
	p := NewAccountPool(nil)
	attempt := p.BeginRelayAttempt("a", "gemini")
	// 两个退避值均超过上限，先后顺序不应影响结算。
	attempt.SetRetryAfter(6 * time.Minute)
	start := time.Now()
	var wg sync.WaitGroup
	wg.Go(func() { attempt.SetRetryAfter(10 * time.Minute) })
	wg.Go(func() {
		attempt.Complete(&model.RelayResult{StatusCode: 429, FailureKind: model.RelayFailureRateLimited})
	})
	wg.Wait()

	until, ok := p.cooldownTracker.GetThawTime("a", "gemini")
	if !ok || until.Before(start.Add(5*time.Minute)) || until.After(time.Now().Add(5*time.Minute)) {
		t.Fatalf("expected capped five-minute cooldown, got %v", until)
	}
}

func TestCircuitBreakerIdleDecayAndPreflightDistinction(t *testing.T) {
	acc := relayTestAccount("a", true)
	snap := geminiModelTestQuota("a", .8, time.Hour)
	p := NewAccountPool(relayTestStore(t, []model.AccountInfo{acc}, map[string]model.AccountQuotaSnapshot{"a": snap}))
	breaker := p.GetCircuitBreaker()

	// 1. CLOSED 态长期空闲后，历史零星失败计数必须衰减归零，不再跨越数小时叠加熔断
	breaker.RecordFailure("a", "gemini", 503)
	breaker.RecordFailure("a", "gemini", 503)
	entry := breaker.getEntry("a", "gemini")
	entry.mu.Lock()
	entry.lastFailureTime = time.Now().Add(-FailureResetIdleWindow - time.Second)
	entry.mu.Unlock()
	breaker.RecordFailure("a", "gemini", 503)
	if state, failures, _ := breaker.GetState("a", "gemini"); state != model.CircuitBreakerClosed || failures != 1 {
		t.Fatalf("stale closed failures did not decay: state=%s failures=%d", state, failures)
	}

	// 2. HALF_OPEN 态距上次退避到期超过衰减窗口后再失败，tripCount 应重置为 1 而非继续指数放大
	for range FailuresToTrip {
		breaker.RecordFailure("a", "gemini", 503)
	}
	entry.mu.Lock()
	entry.state = model.CircuitBreakerHalfOpen
	entry.tripCount = 6
	entry.nextRetryTime = time.Now().Add(-TripCountDecayIdleWindow - time.Second)
	entry.mu.Unlock()
	breaker.RecordFailure("a", "gemini", 503)
	entry.mu.Lock()
	gotTripCount := entry.tripCount
	entry.mu.Unlock()
	if gotTripCount != 1 {
		t.Fatalf("stale half-open tripCount = %d, want 1", gotTripCount)
	}

	// 3. 全池仅因断路器熔断不可用时，预检归因必须是 ALL_CIRCUIT_BROKEN 而非 ALL_RATE_LIMITED
	if got := p.ResolvePreflightNoAccountReason("gemini", testGeminiModel); got != model.PreflightNoAccountReasonAllCircuitBroken {
		t.Fatalf("circuit-broken preflight reason = %q, want %q", got, model.PreflightNoAccountReasonAllCircuitBroken)
	}
	// 叠加 429 冷却后才归因为 ALL_RATE_LIMITED
	p.MarkCooldown("a", time.Minute, "gemini")
	if got := p.ResolvePreflightNoAccountReason("gemini", testGeminiModel); got != model.PreflightNoAccountReasonAllRateLimited {
		t.Fatalf("rate-limited preflight reason = %q, want %q", got, model.PreflightNoAccountReasonAllRateLimited)
	}
}

func TestResolveQuotaFamilyUnifiesGeminiAndClaude(t *testing.T) {
	for _, tc := range []struct {
		modelID string
		want    string
	}{
		{"gemini-2.5-pro", "gemini"},
		{"gemini-4-argon-high", "gemini"},
		{"gemini-pro-orchestrator-argon", "gemini"},
		{"claude-opus-5-5-high", "claude"},
		{"claude-sonnet-4", "claude"},
	} {
		if got := ResolveQuotaFamily(tc.modelID); got != tc.want {
			t.Fatalf("ResolveQuotaFamily(%q) = %q, want %q", tc.modelID, got, tc.want)
		}
		if got := ResolveModelFamily(tc.modelID); got != tc.want {
			t.Fatalf("ResolveModelFamily(%q) = %q, want %q", tc.modelID, got, tc.want)
		}
	}
}
