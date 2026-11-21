package pool_test

import (
	"context"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestEvaluateModelDispatchConsistentWithPoolRules(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	quotaStore := store.NewAccountQuotaStore(accStore)

	makeAcc := func(id, email string, mutate func(*model.AccountInfo)) model.AccountInfo {
		acc := model.AccountInfo{
			ID:     id,
			Status: model.AccountStatusActive,
			Profile: model.AccountProfile{
				Email: email,
			},
			Tokens: model.OAuthTokens{
				RefreshToken: "refresh-" + id,
			},
		}
		if mutate != nil {
			mutate(&acc)
		}
		if err := accStore.SaveAccount(acc); err != nil {
			t.Fatalf("save account %s: %v", id, err)
		}
		return acc
	}

	makeAcc("ok", "ok@test.invalid", nil)
	makeAcc("excluded", "excluded@test.invalid", nil)
	makeAcc("bad-cred", "bad@test.invalid", func(a *model.AccountInfo) {
		a.Status = model.AccountStatusExpired
	})
	makeAcc("cooldown-gemini", "cd@test.invalid", nil)
	makeAcc("exhausted", "ex@test.invalid", nil)
	makeAcc("no-argon", "noargon@test.invalid", nil)

	snapOK := dispatchTestQuota("ok", []string{"gemini-3-flash", "gemini-4-argon-high", "claude-opus-4-6-thinking"}, 24*time.Hour, 0.8, 0.8)
	snapExcl := dispatchTestQuota("excluded", []string{"gemini-3-flash", "gemini-4-argon-high", "claude-opus-4-6-thinking"}, 24*time.Hour, 0.8, 0.8)
	snapBad := dispatchTestQuota("bad-cred", []string{"gemini-3-flash"}, 24*time.Hour, 0.8, 0.8)
	snapCD := dispatchTestQuota("cooldown-gemini", []string{"gemini-3-flash", "gemini-4-argon-high", "claude-opus-4-6-thinking"}, 24*time.Hour, 0.8, 0.8)
	snapExhausted := dispatchTestQuota("exhausted", []string{"gemini-3-flash"}, 24*time.Hour, 0.0, 0.0)
	snapNoArgon := dispatchTestQuota("no-argon", []string{"gemini-3-flash"}, 24*time.Hour, 0.8, 0.8)
	snapNoArgon.Models = append(snapNoArgon.Models, model.ModelQuotaInfo{
		ID:       "gemini-4-argon-disabled",
		Disabled: true,
	})

	for id, snap := range map[string]model.AccountQuotaSnapshot{
		"ok":              snapOK,
		"excluded":        snapExcl,
		"bad-cred":        snapBad,
		"cooldown-gemini": snapCD,
		"exhausted":       snapExhausted,
		"no-argon":        snapNoArgon,
	} {
		if err := quotaStore.UpsertSnapshot(context.Background(), snap); err != nil {
			t.Fatalf("save quota %s: %v", id, err)
		}
	}

	ap := pool.NewAccountPool(accStore, pool.WithQuotaStore(quotaStore))
	defer ap.Close()

	// 对 cooldown-gemini 仅施加普通 gemini 冷却：应当阻断 gemini-3-flash，但不得误伤独立池 gemini-4-argon 或 claude-opus-4-6。
	ap.ReportRelayResult("cooldown-gemini", &model.RelayResult{
		AccountID:  "cooldown-gemini",
		StatusCode: 429,
		IsSuccess:  false,
		ModelID:    "gemini-3-flash",
		Error:      "rate limited",
	}, "gemini-3-flash")

	draft := model.AccountPoolRelayConfig{
		Enabled:             true,
		ModelDispatchEnabled: true,
		Strategy:            model.StrategyFailoverRelay,
		CandidateMinPercent: 5,
		ExcludedAccountIDs:  []string{"excluded"},
	}

	eval := ap.EvaluateModelDispatch(draft, model.OfficialCatalogSnapshot{})
	if len(eval.SeriesOptions) == 0 {
		t.Fatalf("expected non-empty series options")
	}

	assertReason := func(series, accountID string, wantAvail bool, wantReason string) {
		t.Helper()
		perAcc := eval.Availability[series]
		if perAcc == nil {
			t.Fatalf("missing availability map for series %q", series)
		}
		got := perAcc[accountID]
		if got.Available != wantAvail || got.ReasonCode != wantReason {
			t.Fatalf("series=%q account=%q got=(avail=%v, reason=%q) want=(avail=%v, reason=%q)",
				series, accountID, got.Available, got.ReasonCode, wantAvail, wantReason)
		}
	}

	assertReason("gemini-3-flash", "ok", true, "")
	assertReason("gemini-3-flash", "excluded", false, "excluded")
	assertReason("gemini-3-flash", "bad-cred", false, "invalid_credential")
	assertReason("gemini-3-flash", "cooldown-gemini", false, "rate_limited")
	assertReason("gemini-3-flash", "exhausted", false, "quota_exhausted")

	// Argon 独立池不受普通 gemini 冷却连带影响，且 disabled 账号被精准判为 model_unsupported。
	assertReason("gemini-4-argon", "ok", true, "")
	assertReason("gemini-4-argon", "cooldown-gemini", true, "")
	assertReason("gemini-4-argon", "no-argon", false, "model_unsupported")

	// Claude 独立家族不受普通 gemini 冷却影响。
	assertReason("claude-opus-4-6", "cooldown-gemini", true, "")
}
