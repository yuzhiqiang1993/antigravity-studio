package pool_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func dispatchTestQuota(
	accountID string,
	modelIDs []string,
	resetAfter time.Duration,
	weekly, fiveHour float64,
) model.AccountQuotaSnapshot {
	weeklyReset := time.Now().Add(resetAfter).Unix()
	fiveHourReset := time.Now().Add(4 * time.Hour).Unix()

	models := make([]model.ModelQuotaInfo, 0, len(modelIDs))
	hasArgon := false
	for _, id := range modelIDs {
		q := model.ModelQuotaInfo{
			ID:     id,
			Window: model.QuotaWindowUnknown,
		}
		if model.ModelSeriesKey(id) == "gemini-4-argon" {
			hasArgon = true
			q.Window = model.QuotaWindowWeekly
			q.RemainingFraction = weekly
			q.Percentage = int(weekly * 100)
			q.ResetTimeEpochSeconds = &weeklyReset
			q.IsExhausted = weekly <= 0
		}
		models = append(models, q)
	}

	makeGroup := func(groupID, family string) model.QuotaGroup {
		fam := family
		return model.QuotaGroup{
			ID:     groupID,
			Family: family,
			Buckets: []model.ModelQuotaInfo{
				{
					ID:                    accountID + "-" + groupID + "-weekly",
					Family:                &fam,
					Window:                model.QuotaWindowWeekly,
					RemainingFraction:     weekly,
					Percentage:            int(weekly * 100),
					ResetTimeEpochSeconds: &weeklyReset,
					IsExhausted:           weekly <= 0,
				},
				{
					ID:                    accountID + "-" + groupID + "-5h",
					Family:                &fam,
					Window:                model.QuotaWindowFiveHour,
					RemainingFraction:     fiveHour,
					Percentage:            int(fiveHour * 100),
					ResetTimeEpochSeconds: &fiveHourReset,
					IsExhausted:           fiveHour <= 0,
				},
			},
		}
	}

	groups := []model.QuotaGroup{makeGroup("gemini", "gemini"), makeGroup("claude", "claude")}
	if hasArgon {
		groups = append(groups, makeGroup(model.QuotaGroupGeminiArgon, "gemini"))
	}

	return model.AccountQuotaSnapshot{
		AccountID: accountID,
		Models:    models,
		Groups:    groups,
	}
}

func boolPtr(v bool) *bool { return &v }

func newModelDispatchPool(
	t *testing.T,
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	relayCfg model.AccountPoolRelayConfig,
) *pool.AccountPool {
	t.Helper()
	paths := store.NewAppDataPaths(t.TempDir())
	as, err := store.NewAccountStore(paths)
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
	cs, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := cs.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig = relayCfg
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return pool.NewAccountPool(as, pool.WithConfigStore(cs), pool.WithStrategy(relayCfg.Strategy))
}

func TestModelPriority_SelectionAndUnconfiguredPassthrough(t *testing.T) {
	ctx := context.Background()
	ultra := testAccount("ultra", false)
	ultra.Profile.Tier = model.TierUltra
	pro := testAccount("pro", true)
	pro.Profile.Tier = model.TierPro

	allModels := []string{"gemini-4-carbon-high", "gemini-4-carbon-low", "gemini-2.5-flash"}
	accounts := []model.AccountInfo{pro, ultra}
	quotas := map[string]model.AccountQuotaSnapshot{
		ultra.ID: dispatchTestQuota(ultra.ID, allModels, 12*time.Hour, 0.9, 0.9),
		pro.ID:   dispatchTestQuota(pro.ID, allModels, 24*time.Hour, 0.9, 0.9),
	}

	relayCfg := model.AccountPoolRelayConfig{
		Enabled:              true,
		ModelDispatchEnabled: true,
		Strategy:             model.StrategyFailoverRelay,
		ModelPreferredAccounts: map[string][]string{
			"gemini-4-carbon": {ultra.ID},
		},
	}

	p := newModelDispatchPool(t, accounts, quotas, relayCfg)

	// 1. Carbon 命中「模型优先账号」规则，即使 pro 为 HostAccountID 仍优先路由到 ultra
	dec, err := p.SelectAccountWithContext(ctx, model.AccountDecisionContext{
		ModelID:       "models/gemini-4-carbon-high",
		SessionID:     "sess-carbon",
		HostAccountID: pro.ID,
	})
	if err != nil || dec == nil || dec.SelectedAccount == nil {
		t.Fatalf("carbon selection failed: dec=%+v err=%v", dec, err)
	}
	if dec.SelectedAccount.ID != ultra.ID || dec.Strategy != model.StrategyFailoverRelay || !strings.Contains(dec.Reason, "[模型优先账号 · 优先]") {
		t.Fatalf("got=(%s, %s, %q), want=(%s, %s, [模型优先账号 · 优先])", dec.SelectedAccount.ID, dec.Strategy, dec.Reason, ultra.ID, model.StrategyFailoverRelay)
	}

	// 2. 未配置规则的 gemini-2.5-flash 直接回落基础 4 选 1 策略（FAILOVER_RELAY 选当前宿主 pro），不被拦截
	flashDec, err := p.SelectAccountWithContext(ctx, model.AccountDecisionContext{
		ModelID:       "gemini-2.5-flash",
		SessionID:     "sess-flash",
		HostAccountID: pro.ID,
	})
	if err != nil || flashDec == nil || flashDec.SelectedAccount == nil || flashDec.SelectedAccount.ID != pro.ID {
		t.Fatalf("unconfigured flash expected host %s, got %+v, err=%v", pro.ID, flashDec, err)
	}
	if strings.Contains(flashDec.Reason, "[模型优先账号") {
		t.Fatalf("unconfigured model should not carry priority prefix, got %q", flashDec.Reason)
	}
}

func TestModelPriority_FallbackBorrowAndStrictBlock(t *testing.T) {
	ctx := context.Background()
	reserve := testAccount("reserve", false)
	pro := testAccount("pro", true)
	ultra := testAccount("ultra", false)
	models := []string{"gemini-3.8-flash", "claude-opus-5-5"}
	accounts := []model.AccountInfo{pro, ultra, reserve}

	t.Run("fallback=true borrows other pool accounts on cooldown or exhaustion", func(t *testing.T) {
		quotas := map[string]model.AccountQuotaSnapshot{
			reserve.ID: dispatchTestQuota(reserve.ID, models, 24*time.Hour, 0.9, 0.9),
			pro.ID:     dispatchTestQuota(pro.ID, models, 2*time.Hour, 0.9, 0.9),
			ultra.ID:   dispatchTestQuota(ultra.ID, models, 12*time.Hour, 0.9, 0.9),
		}
		p := newModelDispatchPool(t, accounts, quotas, model.AccountPoolRelayConfig{
			Enabled:               true,
			ModelDispatchEnabled:  true,
			Strategy:              model.StrategyResetFirst,
			ModelPriorityFallback: boolPtr(true),
			ModelPreferredAccounts: map[string][]string{
				"gemini-3.8-flash": {reserve.ID},
			},
		})

		// 即使 pro 重置更早，仍优先使用配置的 reserve
		d1, err := p.SelectAccountWithContext(ctx, model.AccountDecisionContext{ModelID: "gemini-3.8-flash", HostAccountID: pro.ID})
		if err != nil || d1 == nil || d1.SelectedAccount.ID != reserve.ID {
			t.Fatalf("step1 want preferred %s, got %+v err=%v", reserve.ID, d1, err)
		}

		// reserve 429 冷却后，允许借用其他账号，按基础策略 RESET_FIRST 选中重置最早的 pro
		p.MarkCooldown(reserve.ID, 5*time.Minute, "gemini")
		d2, err := p.SelectAccountWithContext(ctx, model.AccountDecisionContext{ModelID: "gemini-3.8-flash", HostAccountID: pro.ID})
		if err != nil || d2 == nil || d2.SelectedAccount.ID != pro.ID || !strings.Contains(d2.Reason, "[模型优先账号 · 借用兜底]") {
			t.Fatalf("step2 borrow want %s with [借用兜底], got %+v err=%v", pro.ID, d2, err)
		}

		// 本轮失败接力也从备用借用账号里顺延选中 ultra
		d3, err := p.SelectNextAfterFailure(ctx, pro.ID, model.AccountDecisionContext{
			ModelID:          "gemini-3.8-flash",
			HostAccountID:    pro.ID,
			FailedAccountIDs: []string{reserve.ID, pro.ID},
		})
		if err != nil || d3 == nil || d3.SelectedAccount.ID != ultra.ID {
			t.Fatalf("step3 relay borrow want %s, got %+v err=%v", ultra.ID, d3, err)
		}
	})

	t.Run("fallback=false blocks borrowing, isolates preflight reason and wait time", func(t *testing.T) {
		quotas := map[string]model.AccountQuotaSnapshot{
			ultra.ID:   dispatchTestQuota(ultra.ID, models, 12*time.Hour, 0.9, 0.9),
			pro.ID:     dispatchTestQuota(pro.ID, models, 6*time.Hour, 0.9, 0.9),
			reserve.ID: dispatchTestQuota(reserve.ID, models, 6*time.Hour, 0, 0),
		}
		p := newModelDispatchPool(t, []model.AccountInfo{ultra, pro}, quotas, model.AccountPoolRelayConfig{
			Enabled:               true,
			ModelDispatchEnabled:  true,
			Strategy:              model.StrategyFailoverRelay,
			ModelPriorityFallback: boolPtr(false),
			ModelPreferredAccounts: map[string][]string{
				"gemini-3.8-flash": {ultra.ID},
			},
		})

		// 1. ultra 冷却 5m，pro 冷却 10s（若发生借用可能只等 10s）；开启严格模式时应仅围绕 ultra 返回 AllRateLimited 与 >1m 的等待
		p.MarkCooldown(ultra.ID, 5*time.Minute, "gemini")
		p.MarkCooldown(pro.ID, 10*time.Second, "gemini")
		denied, err := p.SelectAccountWithContext(ctx, model.AccountDecisionContext{
			ModelID:       "gemini-3.8-flash",
			HostAccountID: pro.ID,
		})
		if err != nil || (denied != nil && denied.SelectedAccount != nil) {
			t.Fatalf("strict fallback=false must not borrow pro, got %+v err=%v", denied, err)
		}
		if reason := p.ResolvePreflightNoAccountReason("gemini", "gemini-3.8-flash"); reason != model.PreflightNoAccountReasonAllRateLimited {
			t.Fatalf("ResolvePreflightNoAccountReason(rate-limited preferred) = %q, want %q", reason, model.PreflightNoAccountReasonAllRateLimited)
		}
		wait := p.TransientRateLimitWait(model.AccountDecisionContext{ModelID: "gemini-3.8-flash", HostAccountID: pro.ID})
		if wait < 4*time.Minute {
			t.Fatalf("TransientRateLimitWait = %v, want >= 4m (must ignore non-preferred 10s account)", wait)
		}

		// 2. 优先账号额度耗尽且池内仍有健康非优先账号 pro 时，返回 PolicyRestricted
		exhaustedQuotas := map[string]model.AccountQuotaSnapshot{
			ultra.ID: dispatchTestQuota(ultra.ID, models, 12*time.Hour, 0, 0),
			pro.ID:   dispatchTestQuota(pro.ID, models, 6*time.Hour, 0.9, 0.9),
		}
		pExhausted := newModelDispatchPool(t, []model.AccountInfo{ultra, pro}, exhaustedQuotas, model.AccountPoolRelayConfig{
			Enabled:               true,
			ModelDispatchEnabled:  true,
			Strategy:              model.StrategyFailoverRelay,
			ModelPriorityFallback: boolPtr(false),
			ModelPreferredAccounts: map[string][]string{
				"gemini-3.8-flash": {ultra.ID},
			},
		})
		if denied, err := pExhausted.SelectAccountWithContext(ctx, model.AccountDecisionContext{
			ModelID:       "gemini-3.8-flash",
			HostAccountID: pro.ID,
		}); err != nil || (denied != nil && denied.SelectedAccount != nil) {
			t.Fatalf("strict fallback=false must stop when preferred exhausted, got %+v err=%v", denied, err)
		}
		if reason := pExhausted.ResolvePreflightNoAccountReason("gemini", "gemini-3.8-flash"); reason != model.PreflightNoAccountReasonPolicyRestricted {
			t.Fatalf("ResolvePreflightNoAccountReason(exhausted preferred with healthy others) = %q, want %q", reason, model.PreflightNoAccountReasonPolicyRestricted)
		}
	})
}

func TestModelPriority_StrategiesAndStickyPreservation(t *testing.T) {
	ctx := context.Background()
	accA := testAccount("acc-a", true)
	accB := testAccount("acc-b", false)
	accC := testAccount("acc-c", false)
	models := []string{"gemini-2.5-flash", "gemini-4-carbon-high"}
	accounts := []model.AccountInfo{accA, accB, accC}

	t.Run("reset_first orders preferred accounts by earliest reset", func(t *testing.T) {
		quotas := map[string]model.AccountQuotaSnapshot{
			accA.ID: dispatchTestQuota(accA.ID, models, 48*time.Hour, 0.9, 0.9),
			accB.ID: dispatchTestQuota(accB.ID, models, 4*time.Hour, 0.9, 0.9),
			accC.ID: dispatchTestQuota(accC.ID, models, 1*time.Hour, 0.9, 0.9), // 更早重置但未列入优先账号
		}
		p := newModelDispatchPool(t, accounts, quotas, model.AccountPoolRelayConfig{
			Enabled:              true,
			ModelDispatchEnabled: true,
			Strategy:             model.StrategyResetFirst,
			ModelPreferredAccounts: map[string][]string{
				"gemini-2.5-flash": {accA.ID, accB.ID},
			},
		})
		dec, err := p.SelectAccountWithContext(ctx, model.AccountDecisionContext{
			ModelID:       "gemini-2.5-flash",
			HostAccountID: accA.ID,
		})
		if err != nil || dec == nil || dec.SelectedAccount == nil || dec.SelectedAccount.ID != accB.ID {
			t.Fatalf("expected earliest-reset preferred acc-b, got %+v, err=%v", dec, err)
		}
		if dec.Strategy != model.StrategyResetFirst || !strings.Contains(dec.Reason, "[模型优先账号 · 优先]") {
			t.Fatalf("dec.Strategy = %q Reason=%q, want %q with [模型优先账号 · 优先]", dec.Strategy, dec.Reason, model.StrategyResetFirst)
		}
	})

	t.Run("round_robin distributes across configured preferred accounts", func(t *testing.T) {
		quotas := map[string]model.AccountQuotaSnapshot{
			accA.ID: dispatchTestQuota(accA.ID, models, 10*time.Hour, 0.9, 0.9),
			accB.ID: dispatchTestQuota(accB.ID, models, 10*time.Hour, 0.9, 0.9),
			accC.ID: dispatchTestQuota(accC.ID, models, 10*time.Hour, 0.9, 0.9),
		}
		p := newModelDispatchPool(t, accounts, quotas, model.AccountPoolRelayConfig{
			Enabled:               true,
			ModelDispatchEnabled:  true,
			Strategy:              model.StrategyRoundRobin,
			ModelPriorityFallback: boolPtr(false),
			ModelPreferredAccounts: map[string][]string{
				"gemini-2.5-flash": {accA.ID, accB.ID},
			},
		})
		seen := map[string]int{}
		for i := 0; i < 4; i++ {
			dec, err := p.SelectAccountWithContext(ctx, model.AccountDecisionContext{
				ModelID:   "gemini-2.5-flash",
				SessionID: "rr-sess-" + string(rune('a'+i)),
			})
			if err != nil || dec == nil || dec.SelectedAccount == nil {
				t.Fatalf("round robin step %d failed: %+v, err=%v", i, dec, err)
			}
			seen[dec.SelectedAccount.ID]++
		}
		if seen[accA.ID] == 0 || seen[accB.ID] == 0 || seen[accC.ID] != 0 {
			t.Fatalf("expected round robin strictly across acc-a and acc-b, got %v", seen)
		}
	})

	t.Run("sticky_session preserves binding across different preferred models", func(t *testing.T) {
		quotas := map[string]model.AccountQuotaSnapshot{
			accA.ID: dispatchTestQuota(accA.ID, models, 10*time.Hour, 0.9, 0.9),
			accB.ID: dispatchTestQuota(accB.ID, models, 10*time.Hour, 0.9, 0.9),
			accC.ID: dispatchTestQuota(accC.ID, models, 10*time.Hour, 0.9, 0.9),
		}
		p := newModelDispatchPool(t, accounts, quotas, model.AccountPoolRelayConfig{
			Enabled:              true,
			ModelDispatchEnabled: true,
			Strategy:             model.StrategyStickySession,
			ModelPreferredAccounts: map[string][]string{
				"gemini-2.5-flash": {accA.ID},
				"gemini-4-carbon":  {accB.ID, accC.ID},
			},
		})

		first, err := p.SelectAccountWithContext(ctx, model.AccountDecisionContext{
			ModelID:       "gemini-2.5-flash",
			SessionID:     "sess-sticky",
			HostAccountID: accA.ID,
		})
		if err != nil || first == nil || first.SelectedAccount == nil || first.SelectedAccount.ID != accA.ID {
			t.Fatalf("first sticky flash = %+v, err=%v", first, err)
		}

		carbonDec, err := p.SelectAccountWithContext(ctx, model.AccountDecisionContext{
			ModelID:       "gemini-4-carbon-high",
			SessionID:     "sess-sticky",
			HostAccountID: accA.ID,
		})
		if err != nil || carbonDec == nil || carbonDec.SelectedAccount == nil || carbonDec.SelectedAccount.ID == accA.ID {
			t.Fatalf("carbon should route to preferred acc-b/acc-c, got %+v, err=%v", carbonDec, err)
		}

		if bound, ok := p.GetStickySelector().GetBoundAccount("sess-sticky", "gemini"); !ok || bound != accA.ID {
			t.Fatalf("existing healthy binding for sess-sticky:gemini was lost or overwritten: bound=%q, ok=%v", bound, ok)
		}
	})
}

func TestModelPriority_LastGaspLeaseSingleAccountAndAuxFallback(t *testing.T) {
	ctx := context.Background()
	host := testAccount("host", true)
	other := testAccount("other", false)
	accounts := []model.AccountInfo{host, other}

	t.Run("last_gasp and AcquireRetryLease enforce ModelPriorityFallback=false", func(t *testing.T) {
		quotas := map[string]model.AccountQuotaSnapshot{
			// 周额度低于 5% 门槛（2%）但 5h 仍有余量，触发 sticky 下的 last-gasp 检查
			host.ID:  dispatchTestQuota(host.ID, []string{"gemini-2.5-flash", "gemini-4-carbon-high"}, 12*time.Hour, 0.02, 0.3),
			other.ID: dispatchTestQuota(other.ID, []string{"gemini-2.5-flash", "gemini-4-carbon-high"}, 12*time.Hour, 0.02, 0.3),
		}
		p := newModelDispatchPool(t, accounts, quotas, model.AccountPoolRelayConfig{
			Enabled:               true,
			ModelDispatchEnabled:  true,
			Strategy:              model.StrategyStickySession,
			ModelPriorityFallback: boolPtr(false),
			ModelPreferredAccounts: map[string][]string{
				"gemini-4-carbon": {other.ID},
			},
		})
		if dec, err := p.SelectAccountWithContext(ctx, model.AccountDecisionContext{
			ModelID:       "gemini-4-carbon-high",
			SessionID:     "lg-sess",
			HostAccountID: host.ID,
		}); err != nil || dec == nil || dec.SelectedAccount == nil || dec.SelectedAccount.ID != other.ID {
			t.Fatalf("last-gasp must stay in preferred subset other, got %+v err=%v", dec, err)
		}
		if res, ok := p.AcquireRetryLease(host.ID, model.AccountDecisionContext{ModelID: "gemini-4-carbon-high"}); ok || res != nil {
			t.Fatalf("AcquireRetryLease must reject non-preferred host when fallback=false, got res=%+v ok=%v", res, ok)
		}
		if res, ok := p.AcquireRetryLease(other.ID, model.AccountDecisionContext{ModelID: "gemini-4-carbon-high"}); !ok || res == nil {
			t.Fatalf("AcquireRetryLease should allow preferred account, got res=%+v ok=%v", res, ok)
		} else {
			p.BeginRelayAttempt(other.ID, "gemini-4-carbon-high", res).Cancel()
		}
	})

	t.Run("single account and auxiliary task respect strict block and aux fallback", func(t *testing.T) {
		quotas := map[string]model.AccountQuotaSnapshot{
			host.ID: dispatchTestQuota(host.ID, []string{"gemini-2.5-flash", "tab_autocomplete"}, 12*time.Hour, 0.9, 0.9),
		}
		p := newModelDispatchPool(t, []model.AccountInfo{host}, quotas, model.AccountPoolRelayConfig{
			Enabled:               true,
			ModelDispatchEnabled:  true,
			Strategy:              model.StrategyFailoverRelay,
			ModelPriorityFallback: boolPtr(false),
			ModelPreferredAccounts: map[string][]string{
				"gemini-2.5-flash": {other.ID},
				"tab_autocomplete": {other.ID},
			},
		})

		normalDec, err := p.SelectAccountWithContext(ctx, model.AccountDecisionContext{
			ModelID:       "gemini-2.5-flash",
			HostAccountID: host.ID,
		})
		if !errors.Is(err, pool.ErrRoutingDenied) || normalDec != nil {
			t.Fatalf("single non-preferred account should return ErrRoutingDenied when fallback=false, got dec=%+v err=%v", normalDec, err)
		}

		auxDec, err := p.SelectAccountWithContext(ctx, model.AccountDecisionContext{
			ModelID:         "tab_autocomplete",
			IsAuxiliaryTask: true,
			HostAccountID:   host.ID,
		})
		if err != nil || auxDec == nil || auxDec.SelectedAccount == nil || auxDec.SelectedAccount.ID != host.ID {
			t.Fatalf("auxiliary task expected fallback to host, got %+v, err=%v", auxDec, err)
		}
	})
}
