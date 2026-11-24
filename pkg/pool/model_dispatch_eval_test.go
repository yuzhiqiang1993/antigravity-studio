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

	// [P3-1] 持久化的历史唤醒状态 RATE_LIMITED / ERROR 不误拦可用账号，仅 RESTRICTED 与 passStage1ProviderMatch 一致判为 model_unsupported。
	makeAcc("stale-provider-rl", "stalerl@test.invalid", func(a *model.AccountInfo) {
		a.GeminiStatus = model.ProviderStatusRateLimited
		a.ClaudeStatus = model.ProviderStatusError
	})
	makeAcc("gem-restricted", "gemrest@test.invalid", func(a *model.AccountInfo) {
		a.GeminiStatus = model.ProviderStatusRestricted
	})
	for _, id := range []string{"stale-provider-rl", "gem-restricted"} {
		if err := quotaStore.UpsertSnapshot(context.Background(), dispatchTestQuota(id, []string{"gemini-3-flash", "gemini-4-argon-high", "claude-opus-4-6-thinking"}, 24*time.Hour, 0.8, 0.8)); err != nil {
			t.Fatal(err)
		}
	}
	eval = ap.EvaluateModelDispatch(draft, model.OfficialCatalogSnapshot{})
	assertReason("gemini-3-flash", "stale-provider-rl", true, "")
	assertReason("claude-opus-4-6", "stale-provider-rl", true, "")
	assertReason("gemini-3-flash", "gem-restricted", false, "model_unsupported")
	assertReason("gemini-4-argon", "gem-restricted", true, "")
}

func TestEvaluateModelDispatchUltraSharedAndLegacyMisclassifiedSnapshots(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	quotaStore := store.NewAccountQuotaStore(accStore)

	for _, tc := range []struct {
		id, email string
	}{
		{"ultra-legacy", "ultra-legacy@test.invalid"},
		{"ultra-shared", "ultra-shared@test.invalid"},
	} {
		if err := accStore.SaveAccount(model.AccountInfo{
			ID:     tc.id,
			Status: model.AccountStatusActive,
			Profile: model.AccountProfile{
				Email: tc.email,
			},
			Tokens: model.OAuthTokens{RefreshToken: "refresh-" + tc.id},
		}); err != nil {
			t.Fatalf("save account %s: %v", tc.id, err)
		}
	}

	fiveHourReset := time.Now().Add(3 * time.Hour).Unix()
	weeklyReset := time.Now().Add(4 * 24 * time.Hour).Unix()
	geminiFamily := "gemini"

	// 1. 复现 Issue #37 存量污染快照：共享 Gemini 组被误标为 id=gemini-argon（displayName="Gemini Models"），
	//    Argon 模型被标为 weekly，其余 Neon/Carbon/Hydrogen 模型为 5h。
	legacySnap := model.AccountQuotaSnapshot{
		AccountID:  "ultra-legacy",
		Tier:       model.TierUltra,
		PaidTierID: "g1-ultra-tier",
		IsPro:      true,
		Groups: []model.QuotaGroup{
			{
				ID:          model.QuotaGroupGeminiArgon,
				Family:      "gemini",
				Label:       "Gemini Argon",
				DisplayName: "Gemini Models",
				Buckets: []model.ModelQuotaInfo{
					{
						ID:                    "gemini-5h",
						DisplayName:           "Gemini Models",
						Family:                &geminiFamily,
						Window:                model.QuotaWindowFiveHour,
						RemainingFraction:     0.96,
						Percentage:            96,
						ResetTimeEpochSeconds: &fiveHourReset,
					},
					{
						ID:                    "gemini-weekly",
						DisplayName:           "Gemini Models",
						Family:                &geminiFamily,
						Window:                model.QuotaWindowWeekly,
						RemainingFraction:     0.94,
						Percentage:            94,
						ResetTimeEpochSeconds: &weeklyReset,
					},
				},
			},
		},
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-4-neon-high", DisplayName: "Gemini 4 Neon (High)", Family: &geminiFamily, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.96, Percentage: 96, ResetTimeEpochSeconds: &fiveHourReset},
			{ID: "gemini-4-argon-high", DisplayName: "Gemini 4 Argon (High)", Family: &geminiFamily, Window: model.QuotaWindowWeekly, RemainingFraction: 0.96, Percentage: 96, ResetTimeEpochSeconds: &fiveHourReset},
		},
	}

	// 2. 修复后的正常 Ultra 共享池快照：id=gemini，所有模型（含 Argon）均为 5h。
	sharedSnap := model.AccountQuotaSnapshot{
		AccountID:  "ultra-shared",
		Tier:       model.TierUltra,
		PaidTierID: "g1-ultra-lite-tier",
		IsPro:      true,
		Groups: []model.QuotaGroup{
			{
				ID:          "gemini",
				Family:      "gemini",
				Label:       "Gemini",
				DisplayName: "Gemini Models",
				Buckets: []model.ModelQuotaInfo{
					{ID: "gemini-5h", DisplayName: "Gemini Models", Family: &geminiFamily, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.99, Percentage: 99, ResetTimeEpochSeconds: &fiveHourReset},
					{ID: "gemini-weekly", DisplayName: "Gemini Models", Family: &geminiFamily, Window: model.QuotaWindowWeekly, RemainingFraction: 0.99, Percentage: 99, ResetTimeEpochSeconds: &weeklyReset},
				},
			},
		},
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-4-neon-high", DisplayName: "Gemini 4 Neon (High)", Family: &geminiFamily, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.99, Percentage: 99, ResetTimeEpochSeconds: &fiveHourReset},
			{ID: "gemini-4-argon-high", DisplayName: "Gemini 4 Argon (High)", Family: &geminiFamily, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.99, Percentage: 99, ResetTimeEpochSeconds: &fiveHourReset},
		},
	}

	for _, snap := range []model.AccountQuotaSnapshot{legacySnap, sharedSnap} {
		if err := quotaStore.UpsertSnapshot(context.Background(), snap); err != nil {
			t.Fatalf("save quota %s: %v", snap.AccountID, err)
		}
	}

	ap := pool.NewAccountPool(accStore, pool.WithQuotaStore(quotaStore))
	defer ap.Close()

	draft := model.AccountPoolRelayConfig{
		Enabled:              true,
		ModelDispatchEnabled: true,
		Strategy:             model.StrategyFailoverRelay,
		CandidateMinPercent:  5,
	}
	eval := ap.EvaluateModelDispatch(draft, model.OfficialCatalogSnapshot{})
	for _, series := range []string{"gemini-4-neon", "gemini-4-argon"} {
		perAcc := eval.Availability[series]
		if perAcc == nil {
			t.Fatalf("missing availability map for series %q", series)
		}
		for _, accountID := range []string{"ultra-legacy", "ultra-shared"} {
			got := perAcc[accountID]
			if !got.Available || got.ReasonCode != "" {
				t.Fatalf("series=%q account=%q got=(avail=%v, reason=%q), want available", series, accountID, got.Available, got.ReasonCode)
			}
		}
	}

	// 验证重启加载 store 时存量污染快照会自动归一化并写回。
	reloadedStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("reload AccountStore: %v", err)
	}
	reloadedSnap, ok := reloadedStore.GetQuotaSnapshot("ultra-legacy")
	if !ok || len(reloadedSnap.Groups) != 1 || reloadedSnap.Groups[0].ID != "gemini" {
		t.Fatalf("expected legacy ultra snapshot normalized on reload, got ok=%v snap=%+v", ok, reloadedSnap)
	}
	for _, m := range reloadedSnap.Models {
		if m.Window != model.QuotaWindowFiveHour {
			t.Fatalf("expected normalized model %s window=5h, got %q", m.ID, m.Window)
		}
	}
}
