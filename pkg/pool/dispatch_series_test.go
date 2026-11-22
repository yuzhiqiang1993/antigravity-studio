package pool

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestDispatchSeriesCatalogEnrichesButDoesNotGrantSupport(t *testing.T) {
	quotaOrder, catalogOrder := 5, int64(1)
	quotas := map[string]model.AccountQuotaSnapshot{
		"account": {Models: []model.ModelQuotaInfo{
			{ID: "gemini-example-high", RuntimeModelID: "MODEL_PLACEHOLDER_42", AgentSortOrder: &quotaOrder},
			{ID: "claude-saved", Disabled: true, AgentSortOrder: &quotaOrder},
		}},
	}
	catalog := []model.OfficialCatalogModel{
		{CatalogModelID: "official-key", RuntimeModelID: "MODEL_PLACEHOLDER_42", Roles: []string{"agent"}, IsRecommended: true, AgentSortOrder: &catalogOrder},
		{CatalogModelID: "catalog-only", Roles: []string{"agent"}, IsRecommended: true},
	}
	got := buildDispatchSeriesOptions(catalog, quotas, []string{"claude-saved"})
	if len(got) != 2 || got[0].SeriesKey != "gemini-example" || got[1].SeriesKey != "claude-saved" {
		t.Fatalf("unexpected series or order: %+v", got)
	}
	if !got[0].HasActiveAccountSupport || got[0].SortOrder == nil || *got[0].SortOrder != catalogOrder || !slices.Contains(got[0].Aliases, "official-key") {
		t.Errorf("matched runtime alias should enrich the supported series: %+v", got[0])
	}
	if got[1].HasActiveAccountSupport || !got[1].OnlyInDisabledSnapshots {
		t.Errorf("saved disabled series should remain visible but unsupported: %+v", got[1])
	}
}

func TestUltraAndPaidProMixedPoolArgonAndOrchestratorCompatibility(t *testing.T) {
	reg := store.NewOfficialIdentityRegistry("")
	t.Cleanup(store.SetDefaultOfficialIdentityRegistry(reg))

	sortOrder1, sortOrder2 := 1, 2
	futureReset := time.Now().Add(4 * time.Hour).Unix()
	weeklyReset := time.Now().Add(72 * time.Hour).Unix()

	ultraAcc := relayTestAccount("ultra", true)
	ultraAcc.Profile.Tier = model.TierUltra
	proAcc := relayTestAccount("paid-pro", false)
	proAcc.Profile.Tier = model.TierPro
	stdProAcc := relayTestAccount("std-pro", false)
	stdProAcc.Profile.Tier = model.TierPro

	ultraSnap := model.AccountQuotaSnapshot{
		AccountID:     ultraAcc.ID,
		Tier:          model.TierUltra,
		IsPro:         true,
		CurrentTierID: "free-tier",
		PaidTierID:    "g1-ultra-lite-tier",
		PaidTierName:  "Google AI Ultra",
		Groups: []model.QuotaGroup{{
			ID: "gemini", Family: "gemini", DisplayName: "Gemini Models",
			Buckets: []model.ModelQuotaInfo{
				{ID: "gemini-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.9, ResetTimeEpochSeconds: &futureReset},
				{ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.9, ResetTimeEpochSeconds: &weeklyReset},
			},
		}},
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-4-carbon-high", RuntimeModelID: "MODEL_PLACEHOLDER_M665", DisplayName: "Gemini 4 Carbon (High)", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.9, ResetTimeEpochSeconds: &futureReset, AgentSortOrder: &sortOrder1},
			{ID: "gemini-pro-orchestrator", RuntimeModelID: "MODEL_PLACEHOLDER_M667", DisplayName: "Orchestrator (Carbon)", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.9, ResetTimeEpochSeconds: &futureReset, AgentSortOrder: &sortOrder1},
			{ID: "gemini-4-argon-high", RuntimeModelID: "MODEL_PLACEHOLDER_M415", DisplayName: "Gemini 4 Argon (High)", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.9, ResetTimeEpochSeconds: &futureReset, AgentSortOrder: &sortOrder2},
			{ID: "gemini-pro-orchestrator-argon", RuntimeModelID: "MODEL_PLACEHOLDER_M681", DisplayName: "Orchestrator (Argon)", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.9, ResetTimeEpochSeconds: &futureReset, AgentSortOrder: &sortOrder2},
		},
	}

	proSnap := model.AccountQuotaSnapshot{
		AccountID:     proAcc.ID,
		Tier:          model.TierPro,
		IsPro:         true,
		CurrentTierID: "free-tier",
		PaidTierID:    "g1-pro-tier",
		PaidTierName:  "Google AI Pro",
		Groups: []model.QuotaGroup{
			{
				ID: "gemini", Family: "gemini", DisplayName: "Gemini Models",
				Buckets: []model.ModelQuotaInfo{
					{ID: "gemini-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.85, ResetTimeEpochSeconds: &futureReset},
					{ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.85, ResetTimeEpochSeconds: &weeklyReset},
				},
			},
			{
				ID: "gemini-argon", Family: "gemini", DisplayName: "Gemini 4 Argon",
				Buckets: []model.ModelQuotaInfo{
					{ID: "gemini-argon-wtu-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.8, ResetTimeEpochSeconds: &weeklyReset},
				},
			},
		},
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-4-carbon-disabled", RuntimeModelID: "MODEL_PLACEHOLDER_M670", DisplayName: "Gemini 4 Carbon", Disabled: true, AgentSortOrder: &sortOrder1},
			{ID: "gemini-4-argon-high", RuntimeModelID: "MODEL_PLACEHOLDER_M415", DisplayName: "Gemini 4 Argon (High)", Window: model.QuotaWindowWeekly, RemainingFraction: 0.8, ResetTimeEpochSeconds: &weeklyReset, AgentSortOrder: &sortOrder2},
			{ID: "gemini-pro-orchestrator-g1-pro", RuntimeModelID: "MODEL_PLACEHOLDER_M668", DisplayName: "Orchestrator (Argon)", Window: model.QuotaWindowWeekly, RemainingFraction: 0.8, ResetTimeEpochSeconds: &weeklyReset, AgentSortOrder: &sortOrder2},
		},
	}

	stdProSnap := model.AccountQuotaSnapshot{
		AccountID: stdProAcc.ID, Tier: model.TierPro, IsPro: true, PaidTierID: "g1-pro-tier",
		Groups: proSnap.Groups[:1],
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-4-argon-disabled", DisplayName: "Gemini 4 Argon", Disabled: true},
		},
	}

	reg.LearnFromQuotaSnapshot(ultraSnap)
	reg.LearnFromQuotaSnapshot(proSnap)

	quotas := map[string]model.AccountQuotaSnapshot{
		ultraAcc.ID:  ultraSnap,
		proAcc.ID:    proSnap,
		stdProAcc.ID: stdProSnap,
	}
	p := NewAccountPool(relayTestStore(t, []model.AccountInfo{ultraAcc, proAcc, stdProAcc}, quotas))

	// 1. 混池下 gemini-argon 组级预览不被各自专属的 orchestrator 变体互杀
	backups := p.GetTopRelayBackupAccounts(ultraAcc.ID, model.QuotaGroupGeminiArgon)
	if len(backups) != 1 || backups[0].ID != proAcc.ID {
		t.Fatalf("expected paid-pro as valid gemini-argon backup in mixed Ultra+Pro pool, got %+v", backups)
	}

	// 2. Ultra 的 Orchestrator (Argon) [M681] 可双向接力至 Paid Pro [M668]，而 Carbon [M667] 严格隔离给 Ultra
	dCtxArgonOrch := model.AccountDecisionContext{
		HostAccountID:    ultraAcc.ID,
		ModelID:          "MODEL_PLACEHOLDER_M681",
		FailedAccountIDs: []string{ultraAcc.ID},
	}
	dec, err := p.SelectAccountWithContext(context.Background(), dCtxArgonOrch)
	if err != nil || dec == nil || dec.SelectedAccount == nil || dec.SelectedAccount.ID != proAcc.ID {
		t.Fatalf("expected Ultra M681 failover to select paid-pro equivalent M668, got dec=%+v err=%v", dec, err)
	}
	if scope := ResolveQuotaScope(&proSnap, "MODEL_PLACEHOLDER_M681", quotas); scope != model.QuotaGroupGeminiArgon {
		t.Fatalf("expected paid-pro equivalent scope to be gemini-argon, got %q", scope)
	}
	if scope := ResolveQuotaScope(&ultraSnap, "MODEL_PLACEHOLDER_M668", quotas); scope != "gemini" {
		t.Fatalf("expected ultra equivalent scope to be shared gemini, got %q", scope)
	}

	dCtxCarbonOrch := model.AccountDecisionContext{
		HostAccountID:    ultraAcc.ID,
		ModelID:          "MODEL_PLACEHOLDER_M667",
		FailedAccountIDs: []string{ultraAcc.ID},
	}
	if decCarbon, _ := p.SelectAccountWithContext(context.Background(), dCtxCarbonOrch); decCarbon != nil && decCarbon.SelectedAccount != nil {
		t.Fatalf("Ultra-exclusive Carbon orchestrator M667 must not fail over to Pro account: %+v", decCarbon)
	}

	// 3. 模型优先账号评估将两套 Orchestrator (Argon) 归并为单一选项且 Ultra 与 Paid Pro 账号均可用
	eval := p.EvaluateModelDispatch(model.AccountPoolRelayConfig{Enabled: true, Strategy: model.StrategyModelDispatch}, model.OfficialCatalogSnapshot{})
	var orchArgon *model.DispatchModelSeriesOption
	for i := range eval.SeriesOptions {
		if eval.SeriesOptions[i].DisplayName == "Orchestrator (Argon)" {
			if orchArgon != nil {
				t.Fatalf("duplicate Orchestrator (Argon) series in mixed pool: %+v", eval.SeriesOptions)
			}
			orchArgon = &eval.SeriesOptions[i]
		}
	}
	if orchArgon == nil {
		t.Fatalf("missing Orchestrator (Argon) series option: %+v", eval.SeriesOptions)
	}
	avail := eval.Availability[orchArgon.SeriesKey]
	if !avail[ultraAcc.ID].Available || !avail[proAcc.ID].Available || avail[stdProAcc.ID].Available {
		t.Fatalf("unexpected Orchestrator (Argon) availability across tiers: %+v", avail)
	}
}
