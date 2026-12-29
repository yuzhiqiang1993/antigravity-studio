package pool_test

import (
	"context"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func testAccount(id string, active bool) model.AccountInfo {
	return model.AccountInfo{
		ID: id,
		Profile: model.AccountProfile{
			Email: id + "@example.com",
			Tier:  model.TierPro,
		},
		Tokens: model.OAuthTokens{
			AccessToken:  "access-" + id,
			RefreshToken: "refresh-" + id,
		},
		IsActive:     active,
		Status:       model.AccountStatusActive,
		GeminiStatus: model.ProviderStatusAvailable,
		ClaudeStatus: model.ProviderStatusAvailable,
	}
}

func testQuota(accountID string, resetAfter time.Duration, weekly, fiveHour float64) model.AccountQuotaSnapshot {
	family := "gemini"
	weeklyReset := time.Now().Add(resetAfter).Unix()
	fiveHourReset := time.Now().Add(4 * time.Hour).Unix()
	return model.AccountQuotaSnapshot{
		AccountID: accountID,
		Models:    []model.ModelQuotaInfo{{ID: "gemini-2.5-pro", Window: model.QuotaWindowUnknown}},
		Groups: []model.QuotaGroup{{
			Family: family,
			Buckets: []model.ModelQuotaInfo{
				{
					ID:                    accountID + "-weekly",
					Family:                &family,
					Window:                model.QuotaWindowWeekly,
					RemainingFraction:     weekly,
					Percentage:            int(weekly * 100),
					ResetTimeEpochSeconds: &weeklyReset,
					IsExhausted:           weekly <= 0,
				},
				{
					ID:                    accountID + "-5h",
					Family:                &family,
					Window:                model.QuotaWindowFiveHour,
					RemainingFraction:     fiveHour,
					Percentage:            int(fiveHour * 100),
					ResetTimeEpochSeconds: &fiveHourReset,
					IsExhausted:           fiveHour <= 0,
				},
			},
		}},
	}
}

func TestFilterEligibleCandidates_UsesQuotaHealth(t *testing.T) {
	healthy := testAccount("healthy", true)
	low := testAccount("low", false)
	exhausted := testAccount("exhausted", false)
	forbidden := testAccount("forbidden", false)

	quotas := map[string]model.AccountQuotaSnapshot{
		healthy.ID:   testQuota(healthy.ID, 24*time.Hour, 0.8, 0.7),
		low.ID:       testQuota(low.ID, 24*time.Hour, 0.8, 0.05),
		exhausted.ID: testQuota(exhausted.ID, 24*time.Hour, 0, 0.8),
		forbidden.ID: testQuota(forbidden.ID, 24*time.Hour, 0.8, 0.8),
	}
	forbiddenSnapshot := quotas[forbidden.ID]
	forbiddenSnapshot.IsForbidden = true
	quotas[forbidden.ID] = forbiddenSnapshot

	got := pool.FilterEligibleCandidates(
		[]model.AccountInfo{low, exhausted, forbidden, healthy},
		quotas,
		model.AccountDecisionContext{ModelID: "gemini-2.5-pro"},
		model.AccountPoolRelayConfig{CandidateMinPercent: 5},
		nil,
		nil,
	)
	if len(got) != 1 || got[0].ID != healthy.ID {
		t.Fatalf("eligible accounts = %+v, want only %s", got, healthy.ID)
	}
}

func TestResetPriorityKeepsRoundedPositiveBalance(t *testing.T) {
	for _, window := range []string{model.QuotaWindowWeekly, model.QuotaWindowFiveHour} {
		t.Run(window, func(t *testing.T) {
			near, later := testAccount("near", false), testAccount("later", false)
			nearQuota := testQuota(near.ID, time.Hour, .004, .004)
			laterQuota := testQuota(later.ID, 24*time.Hour, .8, .8)
			if window == model.QuotaWindowFiveHour {
				nearQuota.Groups[0].Buckets = nearQuota.Groups[0].Buckets[1:]
				laterQuota.Groups[0].Buckets = laterQuota.Groups[0].Buckets[1:]
				reset := time.Now().Add(time.Hour).Unix()
				nearQuota.Groups[0].Buckets[0].ResetTimeEpochSeconds = &reset
			}
			if key := pool.BuildSortKey(near, &nearQuota, "gemini", time.Now().Unix()); key.IsExhausted {
				t.Fatal("rounded 0% hid a positive balance")
			}
			got := pool.SortAccountsByResetPriority([]model.AccountInfo{later, near}, map[string]model.AccountQuotaSnapshot{
				near.ID: nearQuota, later.ID: laterQuota,
			}, "gemini")
			if got[0].ID != near.ID {
				t.Fatalf("first account=%s, want earlier-reset positive account %s", got[0].ID, near.ID)
			}
			nearQuota.Groups[0].Buckets[0].IsExhausted = true
			if key := pool.BuildSortKey(near, &nearQuota, "gemini", time.Now().Unix()); !key.IsExhausted {
				t.Fatal("explicit exhaustion was ignored")
			}
		})
	}
}

func TestExplicitExhaustionCooldownUsesRealBalances(t *testing.T) {
	for _, tc := range []struct {
		name       string
		remaining  float64
		percentage int
		disabled   bool
		cooldown   time.Duration
	}{
		{"rounded positive", .004, 0, false, time.Minute},
		{"healthy rounded to five", .054, 5, false, 15 * time.Second},
		{"disabled zero", 0, 0, true, time.Minute},
		{"invalid balance", 1.5, 80, false, time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			acc := testAccount("rounded", true)
			as, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
			if err != nil {
				t.Fatal(err)
			}
			if err := as.SaveAccounts([]model.AccountInfo{acc}); err != nil {
				t.Fatal(err)
			}
			snap := testQuota(acc.ID, 48*time.Hour, tc.remaining, .8)
			snap.Groups[0].Buckets[0].Percentage = tc.percentage
			snap.Groups[0].Buckets[0].Disabled = tc.disabled
			if err := as.SaveQuotaSnapshot(acc.ID, snap); err != nil {
				t.Fatal(err)
			}
			p := pool.NewAccountPool(as)
			before := time.Now()
			p.BeginRelayAttempt(acc.ID, "gemini-2.5-pro").Complete(&model.RelayResult{StatusCode: 429, FailureKind: "quota_exhausted", ModelID: "gemini-2.5-pro"})
			after := time.Now()
			until, ok := p.GetCooldownTracker().GetThawTime(acc.ID, "quota/gemini")
			if !ok || until.Before(before.Add(tc.cooldown)) || until.After(after.Add(tc.cooldown)) {
				t.Fatalf("cooldown deadline=%v, want %v from feedback", until, tc.cooldown)
			}
			if !p.GetCooldownTracker().HasQuotaExhaustionLock(acc.ID, "gemini") {
				t.Fatal("explicit upstream exhaustion lost its quota version lock")
			}
		})
	}
}

func TestAccountSelectors_CoreStrategies(t *testing.T) {
	ctx := context.Background()
	host := testAccount("host", true)
	backup := testAccount("backup", false)
	accounts := []model.AccountInfo{host, backup}
	decisionContext := model.AccountDecisionContext{
		ModelID:       "gemini-2.5-pro",
		HostAccountID: host.ID,
	}

	t.Run("failover relay", func(t *testing.T) {
		selector := pool.NewFailoverRelayAccountSelector()

		primary, err := selector.SelectAccount(ctx, accounts, nil, decisionContext)
		if err != nil || primary.SelectedAccount == nil || primary.SelectedAccount.ID != host.ID || primary.IsRelayed {
			t.Fatalf("healthy primary selection = %+v, err=%v", primary, err)
		}

		relayed, err := selector.SelectAccount(ctx, []model.AccountInfo{backup}, nil, decisionContext)
		if err != nil || relayed.SelectedAccount == nil || relayed.SelectedAccount.ID != backup.ID || !relayed.IsRelayed {
			t.Fatalf("failover selection = %+v, err=%v", relayed, err)
		}

		restored, err := selector.SelectAccount(ctx, accounts, nil, decisionContext)
		if err != nil || restored.SelectedAccount == nil || restored.SelectedAccount.ID != host.ID || restored.IsRelayed {
			t.Fatalf("restored primary selection = %+v, err=%v", restored, err)
		}
	})

	t.Run("failure switches relay and healthy host restores", func(t *testing.T) {
		reserve := testAccount("reserve", false)
		allAccounts := []model.AccountInfo{host, backup, reserve}
		accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
		if err != nil {
			t.Fatal(err)
		}
		if err := accountStore.SaveAccounts(allAccounts); err != nil {
			t.Fatal(err)
		}
		quotaByID := map[string]model.AccountQuotaSnapshot{
			host.ID:    testQuota(host.ID, 24*time.Hour, 0.8, 0.8),
			backup.ID:  testQuota(backup.ID, 2*time.Hour, 0.8, 0.8),
			reserve.ID: testQuota(reserve.ID, 4*time.Hour, 0.8, 0.8),
		}
		for id, quota := range quotaByID {
			if err := accountStore.SaveQuotaSnapshot(id, quota); err != nil {
				t.Fatal(err)
			}
		}

		accountPool := pool.NewAccountPool(accountStore)
		accountPool.MarkCooldown(host.ID, time.Minute, "gemini")
		if !accountPool.GetCooldownTracker().IsCoolingDown(host.ID, "gemini") {
			t.Fatal("gemini cooldown was not recorded")
		}
		if accountPool.GetCooldownTracker().IsCoolingDown(host.ID, "claude") {
			t.Fatal("gemini cooldown leaked into claude family")
		}

		accountPool.CheckAndRestoreHostRelay()
		servingID := ""
		for _, assignment := range accountPool.GetActiveRelayAssignments() {
			if assignment.HostAccountID == host.ID && assignment.Family == "gemini" {
				servingID = assignment.ServingAccountID
			}
		}
		if servingID == "" || servingID == host.ID {
			t.Fatalf("relay assignment did not leave cooling host: %+v", accountPool.GetActiveRelayAssignments())
		}

		next, err := accountPool.SelectNextAfterFailure(ctx, servingID, model.AccountDecisionContext{
			ModelID:       "gemini-2.5-pro",
			HostAccountID: host.ID,
		})
		if err != nil || next == nil || next.SelectedAccount == nil || next.SelectedAccount.ID == servingID || next.SelectedAccount.ID == host.ID {
			t.Fatalf("selection after %s failure = %+v, err=%v", servingID, next, err)
		}

		accountPool.ClearCooldown(host.ID)
		accountPool.CheckAndRestoreHostRelay()
		for _, assignment := range accountPool.GetActiveRelayAssignments() {
			if assignment.HostAccountID == host.ID && assignment.Family == "gemini" {
				t.Fatalf("healthy host retained relay assignment: %+v", assignment)
			}
		}
	})

	t.Run("reset first", func(t *testing.T) {
		selector := pool.NewResetFirstAccountSelector()
		quotas := map[string]model.AccountQuotaSnapshot{
			host.ID:   testQuota(host.ID, 48*time.Hour, 0.8, 0.8),
			backup.ID: testQuota(backup.ID, 2*time.Hour, 0.6, 0.8),
		}
		decision, err := selector.SelectAccount(ctx, accounts, quotas, decisionContext)
		if err != nil || decision.SelectedAccount == nil || decision.SelectedAccount.ID != backup.ID || decision.Strategy != model.StrategyResetFirst {
			t.Fatalf("reset-first selection = %+v, err=%v", decision, err)
		}
	})

	t.Run("sticky parent child", func(t *testing.T) {
		selector := pool.NewStickySessionAccountSelector()
		parent, err := selector.SelectAccount(ctx, accounts, nil, model.AccountDecisionContext{
			ModelID:   "gemini-2.5-pro",
			SessionID: "parent-session",
		})
		if err != nil || parent.SelectedAccount == nil {
			t.Fatalf("parent selection = %+v, err=%v", parent, err)
		}

		child, err := selector.SelectAccount(ctx, accounts, nil, model.AccountDecisionContext{
			ModelID:         "gemini-2.5-pro",
			SessionID:       "child-session",
			ParentSessionID: "parent-session",
			IsSubagent:      true,
		})
		if err != nil || child.SelectedAccount == nil || child.SelectedAccount.ID != parent.SelectedAccount.ID || child.Strategy != model.StrategyStickySession {
			t.Fatalf("child selection = %+v, parent=%+v, err=%v", child, parent, err)
		}
	})

	t.Run("round robin", func(t *testing.T) {
		selector := pool.NewSWRRAccountSelector(pool.NewAccountTelemetryTracker())
		seen := make(map[string]bool)
		for range 2 {
			decision, err := selector.SelectAccount(ctx, accounts, nil, decisionContext)
			if err != nil || decision.SelectedAccount == nil || decision.Strategy != model.StrategyRoundRobin {
				t.Fatalf("round-robin selection = %+v, err=%v", decision, err)
			}
			seen[decision.SelectedAccount.ID] = true
		}
		if len(seen) != 2 {
			t.Fatalf("round-robin selected %v, want both accounts", seen)
		}
	})

	t.Run("default parent format and injected resolver", func(t *testing.T) {
		defaultSelector := pool.NewStickySessionAccountSelector()
		parent, err := defaultSelector.SelectAccount(ctx, accounts, nil, model.AccountDecisionContext{
			ModelID:   "gemini-2.5-pro",
			SessionID: "parent-session",
		})
		if err != nil || parent.SelectedAccount == nil {
			t.Fatalf("default parent selection = %+v, err=%v", parent, err)
		}
		child, err := defaultSelector.SelectAccount(ctx, accounts, nil, model.AccountDecisionContext{
			ModelID:   "gemini-2.5-pro",
			SessionID: "parent-session::child-session",
		})
		if err != nil || child.SelectedAccount == nil || child.SelectedAccount.ID != parent.SelectedAccount.ID {
			t.Fatalf(":: child selection = %+v, parent=%+v, err=%v", child, parent, err)
		}

		slashSelector := pool.NewStickySessionAccountSelector()
		slashParent, err := slashSelector.SelectAccount(ctx, accounts, nil, model.AccountDecisionContext{
			ModelID:   "gemini-2.5-pro",
			SessionID: "parent-session",
		})
		if err != nil || slashParent.SelectedAccount == nil {
			t.Fatalf("slash parent selection = %+v, err=%v", slashParent, err)
		}
		slashChild, err := slashSelector.SelectAccount(ctx, accounts, nil, model.AccountDecisionContext{
			ModelID:   "gemini-2.5-pro",
			SessionID: "parent-session/child-session",
		})
		if err != nil || slashChild.SelectedAccount == nil || slashChild.ReasonCode != model.ReasonStickyBoundNew {
			t.Fatalf("default resolver unexpectedly parsed slash child: child=%+v parent=%+v err=%v", slashChild, slashParent, err)
		}
		if bound, ok := slashSelector.GetBoundAccount("parent-session/child-session", "gemini"); !ok || bound != slashChild.SelectedAccount.ID {
			t.Fatal("slash child did not create its own binding")
		}

		accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
		if err != nil {
			t.Fatal(err)
		}
		if err := accountStore.SaveAccounts(accounts); err != nil {
			t.Fatal(err)
		}
		for _, account := range accounts {
			if err := accountStore.SaveQuotaSnapshot(account.ID, testQuota(account.ID, 24*time.Hour, 0.8, 0.8)); err != nil {
				t.Fatal(err)
			}
		}
		accountPool := pool.NewAccountPool(
			accountStore,
			pool.WithStrategy(model.StrategyStickySession),
			pool.WithParentSessionResolver(func(sessionID string) string {
				if sessionID == "host-child-session" {
					return "host-parent-session"
				}
				return ""
			}),
		)
		injectedParent, err := accountPool.SelectAccountWithContext(ctx, model.AccountDecisionContext{
			ModelID:   "gemini-2.5-pro",
			SessionID: "host-parent-session",
		})
		if err != nil || injectedParent == nil || injectedParent.SelectedAccount == nil {
			t.Fatalf("injected parent selection = %+v, err=%v", injectedParent, err)
		}
		injectedChild, err := accountPool.SelectAccountWithContext(ctx, model.AccountDecisionContext{
			ModelID:   "gemini-2.5-pro",
			SessionID: "host-child-session",
		})
		if err != nil || injectedChild == nil || injectedChild.SelectedAccount == nil || injectedChild.SelectedAccount.ID != injectedParent.SelectedAccount.ID {
			t.Fatalf("injected child selection = %+v, parent=%+v, err=%v", injectedChild, injectedParent, err)
		}
	})

	t.Run("replacement sticky stays connected to round robin", func(t *testing.T) {
		accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
		if err != nil {
			t.Fatal(err)
		}
		if err := accountStore.SaveAccounts(accounts); err != nil {
			t.Fatal(err)
		}
		for _, account := range accounts {
			if err := accountStore.SaveQuotaSnapshot(account.ID, testQuota(account.ID, 24*time.Hour, 0.8, 0.8)); err != nil {
				t.Fatal(err)
			}
		}

		replacement := pool.NewStickySessionAccountSelector()
		accountPool := pool.NewAccountPool(
			accountStore,
			pool.WithSelector(replacement),
			pool.WithStrategy(model.StrategyRoundRobin),
			pool.WithParentSessionResolver(func(sessionID string) string {
				if sessionID == "replacement-child" {
					return "replacement-parent"
				}
				return ""
			}),
		)
		if accountPool.GetStickySelector() != replacement {
			t.Fatal("registered sticky selector was not retained")
		}

		parent, err := accountPool.SelectAccountWithContext(ctx, model.AccountDecisionContext{
			ModelID:   "gemini-2.5-pro",
			SessionID: "replacement-parent",
		})
		if err != nil || parent == nil || parent.SelectedAccount == nil {
			t.Fatalf("round-robin parent selection = %+v, err=%v", parent, err)
		}
		child, err := accountPool.SelectAccountWithContext(ctx, model.AccountDecisionContext{
			ModelID:   "gemini-2.5-pro",
			SessionID: "replacement-child",
		})
		if err != nil || child == nil || child.SelectedAccount == nil || child.SelectedAccount.ID != parent.SelectedAccount.ID {
			t.Fatalf("round-robin child selection = %+v, parent=%+v, err=%v", child, parent, err)
		}
	})

	t.Run("registered selector state capabilities", func(t *testing.T) {
		selector := &testRegisteredSelector{}
		accountPool := pool.NewAccountPool(nil, pool.WithSelector(selector), pool.WithStrategy(testRegisteredStrategy))
		if got := accountPool.GetHostServingAccounts(); got["host"] != "serving" {
			t.Fatalf("custom serving map = %v", got)
		}
		if got := accountPool.GetAllServingAccountIDs(); len(got) != 1 || got[0] != "serving" {
			t.Fatalf("custom serving IDs = %v", got)
		}
		if got := accountPool.GetActiveRelayAssignments(); len(got) != 1 || got[0].ServingAccountID != "serving" {
			t.Fatalf("custom assignments = %+v", got)
		}
		accountPool.SetStrategy(model.StrategyFailoverRelay)
		if selector.clearCount != 1 {
			t.Fatalf("custom selector clear count = %d, want 1", selector.clearCount)
		}
	})
}

const testRegisteredStrategy model.AccountSelectionStrategy = "TEST_REGISTERED"

type testRegisteredSelector struct {
	clearCount int
}

func (s *testRegisteredSelector) Strategy() model.AccountSelectionStrategy {
	return testRegisteredStrategy
}

func (s *testRegisteredSelector) SelectAccount(
	_ context.Context,
	accounts []model.AccountInfo,
	_ map[string]model.AccountQuotaSnapshot,
	_ model.AccountDecisionContext,
) (*model.AccountSelectionDecision, error) {
	if len(accounts) == 0 {
		return nil, nil
	}
	return &model.AccountSelectionDecision{SelectedAccount: &accounts[0], Strategy: testRegisteredStrategy}, nil
}

func (s *testRegisteredSelector) SelectNextAfterFailure(
	ctx context.Context,
	_ string,
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext,
) (*model.AccountSelectionDecision, error) {
	return s.SelectAccount(ctx, accounts, quotas, dCtx)
}

func (s *testRegisteredSelector) Clear() {
	s.clearCount++
}

func (s *testRegisteredSelector) GetHostServingAccounts() map[string]string {
	return map[string]string{"host": "serving"}
}

func (s *testRegisteredSelector) GetAllServingAccountIDs() []string {
	return []string{"serving"}
}

func (s *testRegisteredSelector) GetActiveRelayAssignments() []model.RelayServingAssignment {
	return []model.RelayServingAssignment{{HostAccountID: "host", ServingAccountID: "serving", Family: "gemini"}}
}

func TestAccountPool_GetCooldownScopesByAccount(t *testing.T) {
	accA := testAccount("acc-a", true)
	accB := testAccount("acc-b", false)
	accC := testAccount("acc-c", false)

	as, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if err := as.SaveAccounts([]model.AccountInfo{accA, accB, accC}); err != nil {
		t.Fatal(err)
	}
	claudeFamily := "claude"
	claudeWeeklyReset := time.Now().Add(24 * time.Hour).Unix()
	baseSnap := func(id string) model.AccountQuotaSnapshot {
		snap := testQuota(id, 24*time.Hour, 0.8, 0.8)
		snap.Groups = append(snap.Groups, model.QuotaGroup{
			Family: claudeFamily,
			Buckets: []model.ModelQuotaInfo{{
				ID:                    id + "-claude-weekly",
				Family:                &claudeFamily,
				Window:                model.QuotaWindowWeekly,
				RemainingFraction:     0.8,
				ResetTimeEpochSeconds: &claudeWeeklyReset,
			}},
		})
		snap.FetchedAt = 100
		return snap
	}
	for _, acc := range []model.AccountInfo{accA, accB, accC} {
		if err := as.SaveQuotaSnapshot(acc.ID, baseSnap(acc.ID)); err != nil {
			t.Fatal(err)
		}
	}

	p := pool.NewAccountPool(as)
	// 1. 瞬时 429 冷却与 429 配额版本锁分别进入对应作用域
	p.MarkCooldown(accA.ID, time.Minute, "gemini")
	p.GetCooldownTracker().Record429(accB.ID, "quota/claude", 0, 100)
	// 2. 连续 3 次 429 触发 accC 断路器熔断（即使 MarkCooldown 为 0）
	for i := 0; i < pool.FailuresToTrip; i++ {
		p.GetCircuitBreaker().RecordFailure(accC.ID, "claude", 429)
	}

	got := p.GetCooldownScopesByAccount()
	if len(got[accA.ID]) != 1 || got[accA.ID][0] != "gemini" {
		t.Fatalf("accA scopes = %v, want [gemini]", got[accA.ID])
	}
	if len(got[accB.ID]) != 1 || got[accB.ID][0] != "quota/claude" {
		t.Fatalf("accB scopes = %v, want [quota/claude]", got[accB.ID])
	}
	if len(got[accC.ID]) != 1 || got[accC.ID][0] != "claude" {
		t.Fatalf("accC scopes = %v, want [claude]", got[accC.ID])
	}

	// 3. 当 accB 拿到更新的健康快照后，GetCooldownScopesByAccount 自动释放已恢复的配额锁
	recovered := baseSnap(accB.ID)
	recovered.FetchedAt = 200
	if err := as.SaveQuotaSnapshot(accB.ID, recovered); err != nil {
		t.Fatal(err)
	}
	p.ClearCooldown(accA.ID)
	after := p.GetCooldownScopesByAccount()
	if len(after[accA.ID]) != 0 || len(after[accB.ID]) != 0 {
		t.Fatalf("expected recovered accA/accB cleared, got %v", after)
	}
	if len(after[accC.ID]) != 1 || after[accC.ID][0] != "claude" {
		t.Fatalf("expected accC circuit breaker remain active, got %v", after[accC.ID])
	}
}

func TestAccountPool_RuntimeStatePersistence(t *testing.T) {
	tempDir := t.TempDir()
	paths := store.NewAppDataPaths(tempDir)
	as, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	accA := model.AccountInfo{
		ID:       "acc-a",
		IsActive: true,
		Status:   model.AccountStatusActive,
		Profile:  model.AccountProfile{Email: "a@example.com"},
		Tokens:   model.OAuthTokens{AccessToken: "tok-a", RefreshToken: "ref-a", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()},
	}
	accB := model.AccountInfo{
		ID:      "acc-b",
		Status:  model.AccountStatusActive,
		Profile: model.AccountProfile{Email: "b@example.com"},
		Tokens:  model.OAuthTokens{AccessToken: "tok-b", RefreshToken: "ref-b", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()},
	}
	if err := as.SaveAccounts([]model.AccountInfo{accA, accB}); err != nil {
		t.Fatalf("save accounts: %v", err)
	}
	stateFile := paths.PoolRuntimeStateFile()

	p1 := pool.NewAccountPool(
		as,
		pool.WithStrategy(model.StrategyStickySession),
		pool.WithRuntimeStatePath(stateFile),
	)
	p1.MarkCooldown(accA.ID, 5*time.Minute, "claude")
	p1.GetCooldownTracker().Record429(accB.ID, "quota/gemini", 10*time.Minute, 12345)
	// 短冷却（< 30s）不应持久化，避免重启后锁住短暂抖动账号
	p1.MarkCooldown(accB.ID, 5*time.Second, "claude")
	p1.GetStickySelector().BindSession("sess-persist", "claude", accB.ID)
	p1.Close()

	// 新建 AccountPool 实例模拟进程重启
	p2 := pool.NewAccountPool(
		as,
		pool.WithStrategy(model.StrategyStickySession),
		pool.WithRuntimeStatePath(stateFile),
	)
	defer p2.Close()

	if !p2.GetCooldownTracker().IsCoolingDown(accA.ID, "claude") {
		t.Fatal("expected long cooldown on accA:claude to be restored across restart")
	}
	if !p2.GetCooldownTracker().HasQuotaExhaustionLock(accB.ID, "gemini") {
		t.Fatal("expected quota exhaustion version lock on accB:gemini to be restored across restart")
	}
	if p2.GetCooldownTracker().IsCoolingDown(accB.ID, "claude") {
		t.Fatal("expected short cooldown (<30s) not to persist across restart")
	}
	if boundID, ok := p2.GetStickySelector().GetBoundAccount("sess-persist", "claude"); !ok || boundID != accB.ID {
		t.Fatalf("restored sticky binding = (%q, %v), want (%q, true)", boundID, ok, accB.ID)
	}
}

func TestAccountTelemetry_ConsecutiveTransportFailures(t *testing.T) {
	tracker := pool.NewAccountTelemetryTracker()
	for i := 1; i <= 3; i++ {
		if got := tracker.RecordFailureSignal("acc-proxy", "transport"); got != i {
			t.Fatalf("consecutive failures = %d, want %d", got, i)
		}
	}

	// 一次成功请求后连续传输失败清零
	tracker.RecordObservation("acc-proxy", 120, true, "gemini")
	if got := tracker.RecordFailureSignal("acc-proxy", "transport"); got != 1 {
		t.Fatalf("expected consecutive failures reset after success, got %d", got)
	}
}

func TestHasUsableCredential_MillisecondExpiryAndSharedMarkers(t *testing.T) {
	expiredMs := time.Now().Add(-time.Hour).UnixMilli()
	acc := model.AccountInfo{
		ID:     "acc-ms-expired",
		Status: model.AccountStatusActive,
		Tokens: model.OAuthTokens{AccessToken: "tok", ExpiryTimestamp: expiredMs},
	}
	if pool.HasUsableCredential(acc) {
		t.Fatal("expired millisecond ExpiryTimestamp without refresh token must not be usable")
	}

	acc.Tokens.ExpiryTimestamp = time.Now().Add(time.Hour).UnixMilli()
	if !pool.HasUsableCredential(acc) {
		t.Fatal("valid millisecond ExpiryTimestamp should be usable")
	}

	msg := "Upstream error: invalid grant"
	if !pool.CredentialExpired(acc, &model.AccountQuotaSnapshot{ErrorMessage: &msg}) {
		t.Fatal("CredentialExpired should recognize shared credential failure markers")
	}
}
