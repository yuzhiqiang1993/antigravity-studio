package pool_test

import (
	"context"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func weeklySnapshot(accountID string, resetIn time.Duration, percentage int) model.AccountQuotaSnapshot {
	family := "gemini"
	reset := time.Now().Add(resetIn).Unix()
	fiveHourReset := time.Now().Add(4 * time.Hour).Unix()
	return model.AccountQuotaSnapshot{
		AccountID: accountID,
		FetchedAt: time.Now().UnixMilli(),
		Models: []model.ModelQuotaInfo{
			{
				ID:                    "gemini-weekly",
				Family:                &family,
				Window:                model.QuotaWindowWeekly,
				Percentage:            percentage,
				RemainingFraction:     float64(percentage) / 100.0,
				ResetTimeEpochSeconds: &reset,
				IsExhausted:           percentage <= 0,
			},
			{
				ID:                    "gemini-5h",
				Family:                &family,
				Window:                model.QuotaWindowFiveHour,
				Percentage:            100,
				RemainingFraction:     1.0,
				ResetTimeEpochSeconds: &fiveHourReset,
				IsExhausted:           false,
			},
		},
	}
}

func newPoolWithStores(t *testing.T, accounts []model.AccountInfo, relay model.AccountPoolRelayConfig, quotas map[string]model.AccountQuotaSnapshot) (*pool.AccountPool, *store.AccountStore) {
	t.Helper()
	dir := t.TempDir()
	paths := store.NewAppDataPaths(dir)
	as, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("init account store: %v", err)
	}
	if err := as.SaveAccounts(accounts); err != nil {
		t.Fatalf("save accounts: %v", err)
	}
	cs, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("init config store: %v", err)
	}
	cfg := cs.Get()
	cfg.AccountPoolRelayConfig = relay
	if err := cs.Save(cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	qs := store.NewQuotaStore(paths)
	if len(quotas) > 0 {
		_ = qs.Save(context.Background(), &model.QuotaSnapshotStoreFile{
			Version:   1,
			Snapshots: quotas,
		})
	}

	return pool.NewAccountPool(as, pool.WithConfigStore(cs), pool.WithQuotaStore(qs)), as
}

// relay 关闭或仅有一个账号时，直接使用宿主主号，绝不切号。
func TestRelayDisabledOrSingleAccount_NoRelay(t *testing.T) {
	primary := createTestAccount("acc_primary", "primary@test.com", true, false, model.AccountStatusActive)
	backup := createTestAccount("acc_backup", "backup@test.com", false, false, model.AccountStatusActive)

	p, _ := newPoolWithStores(t, []model.AccountInfo{primary, backup}, model.AccountPoolRelayConfig{
		Enabled:             false,
		Strategy:            model.StrategyFailoverRelay,
		CandidateMinPercent: 5,
	}, nil)

	dec, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{
		ModelID:       "gemini-2.5-pro",
		HostAccountID: primary.ID,
	})
	if err != nil || dec == nil || dec.SelectedAccount == nil {
		t.Fatalf("select failed: %v", err)
	}
	if dec.SelectedAccount.ID != primary.ID || dec.IsRelayed {
		t.Fatalf("expected primary without relay, got %s relayed=%v", dec.SelectedAccount.ID, dec.IsRelayed)
	}
}

func TestGetRankedBackupCandidates_PreviewOrderingAndFilters(t *testing.T) {
	host := createTestAccount("host", "host@test.com", true, false, model.AccountStatusActive)
	early := createTestAccount("early", "early@test.com", false, false, model.AccountStatusActive)
	early.AddedAt = time.Now().Add(-2 * time.Hour).Unix()
	late := createTestAccount("late", "late@test.com", false, false, model.AccountStatusActive)
	late.AddedAt = time.Now().Add(-time.Hour).Unix()
	excluded := createTestAccount("excluded", "excluded@test.com", false, false, model.AccountStatusActive)
	restricted := createTestAccount("restricted", "restricted@test.com", false, false, model.AccountStatusActive)
	restricted.GeminiStatus = model.ProviderStatusRestricted
	restricted.ClaudeStatus = model.ProviderStatusRestricted

	pool, _ := newPoolWithStores(
		t,
		[]model.AccountInfo{host, late, early, excluded, restricted},
		model.AccountPoolRelayConfig{
			Enabled:             true,
			Strategy:            model.StrategyFailoverRelay,
			CandidateMinPercent: 5,
			ExcludedAccountIDs:  []string{excluded.ID},
		},
		map[string]model.AccountQuotaSnapshot{
			host.ID:       weeklySnapshot(host.ID, 24*time.Hour, 80),
			early.ID:      weeklySnapshot(early.ID, 2*time.Hour, 50),
			late.ID:       weeklySnapshot(late.ID, 8*time.Hour, 50),
			excluded.ID:   weeklySnapshot(excluded.ID, time.Hour, 50),
			restricted.ID: weeklySnapshot(restricted.ID, time.Hour, 50),
		},
	)

	got := pool.GetRankedBackupCandidates(host.ID, "gemini-2.5-pro")
	if len(got) != 2 || got[0].ID != early.ID || got[1].ID != late.ID {
		t.Fatalf("expected early, late candidates; got %+v", ids(got))
	}

	if claudeGot := pool.GetRankedBackupCandidates(host.ID, "claude-3-7-sonnet"); len(claudeGot) != 0 {
		t.Fatalf("expected no claude candidates without claude quota groups, got %+v", ids(claudeGot))
	}
}

func TestGetRankedBackupCandidates_RelayDisabledReturnsEmpty(t *testing.T) {
	host := createTestAccount("host", "host@test.com", true, false, model.AccountStatusActive)
	backup := createTestAccount("backup", "backup@test.com", false, false, model.AccountStatusActive)
	pool, _ := newPoolWithStores(
		t,
		[]model.AccountInfo{host, backup},
		model.AccountPoolRelayConfig{Enabled: false, CandidateMinPercent: 5},
		map[string]model.AccountQuotaSnapshot{
			host.ID:   weeklySnapshot(host.ID, time.Hour, 50),
			backup.ID: weeklySnapshot(backup.ID, time.Hour, 50),
		},
	)

	if got := pool.GetRankedBackupCandidates(host.ID, "gemini-2.5-pro"); len(got) != 0 {
		t.Fatalf("expected no preview when relay disabled, got %+v", ids(got))
	}
}

func ids(accounts []model.AccountInfo) []string {
	result := make([]string, len(accounts))
	for i, account := range accounts {
		result[i] = account.ID
	}
	return result
}

// 429 冷却必须按模型族隔离，且不污染另一模型族。
func TestCooldown_429FamilyIsolation(t *testing.T) {
	acc := createTestAccount("acc_1", "a1@test.com", true, false, model.AccountStatusActive)
	p, _ := newPoolWithStores(t, []model.AccountInfo{acc}, model.AccountPoolRelayConfig{
		Enabled:                  true,
		Strategy:                 model.StrategyFailoverRelay,
		CandidateMinPercent:      5,
		RateLimitCooldownSeconds: 60,
	}, nil)

	p.ReportRelayResult(acc.ID, &model.RelayResult{
		AccountID:  acc.ID,
		StatusCode: 429,
		IsSuccess:  false,
		ModelID:    "claude-3-7-sonnet",
	}, "claude-3-7-sonnet")

	if !p.GetCooldownTracker().IsCoolingDown(acc.ID, "claude") {
		t.Fatalf("expected claude family to be cooling down")
	}
	if p.GetCooldownTracker().IsCoolingDown(acc.ID, "gemini") {
		t.Fatalf("gemini family must not be affected by claude 429")
	}
}

// Sticky 辅助任务（标题生成/联网搜索/终端分类器/上下文压缩）不得占用新的会话绑定。
func TestSticky_AuxiliaryTaskDoesNotOccupyBinding(t *testing.T) {
	selector := pool.NewStickySessionAccountSelector()
	acc1 := createTestAccount("aux_acc1", "aux1@test.com", false, false, model.AccountStatusActive)
	acc2 := createTestAccount("aux_acc2", "aux2@test.com", false, false, model.AccountStatusActive)

	dec, err := selector.SelectAccount(context.Background(), []model.AccountInfo{acc1, acc2}, nil, model.AccountDecisionContext{
		ModelID:         "gemini-2.5-pro",
		SessionID:       "aux_sess",
		IsAuxiliaryTask: true,
	})
	if err != nil || dec == nil || dec.SelectedAccount == nil {
		t.Fatalf("auxiliary select failed: %v", err)
	}
	if _, ok := selector.GetBoundAccount("aux_sess", "gemini"); ok {
		t.Fatalf("auxiliary task must not create a sticky binding")
	}
}

// 账号池持有的 QuotaStore 必须能读到轮询器后续写入的最新快照。
func TestQuotaStore_ReloadsLatestSnapshot(t *testing.T) {
	dir := t.TempDir()
	paths := store.NewAppDataPaths(dir)
	as, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("init account store: %v", err)
	}

	qs := store.NewQuotaStore(paths)
	if _, err := qs.GetAllSnapshots(context.Background()); err != nil {
		t.Fatalf("initial read failed: %v", err)
	}

	// 模拟 QuotaPoller 在账号池创建之后写入新快照。
	snap := weeklySnapshot("acc_live", 3*24*time.Hour, 42)
	if err := as.SaveQuotaSnapshot("acc_live", snap); err != nil {
		t.Fatalf("save quota: %v", err)
	}

	all, err := qs.GetAllSnapshots(context.Background())
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	got, ok := all["acc_live"]
	if !ok || got.AccountID != "acc_live" {
		t.Fatalf("expected freshly written snapshot, got %+v", all)
	}
}

// 验证 CooldownTracker.Clear() 清空冷却、版本锁并重置断路器
func TestCooldownTracker_Clear(t *testing.T) {
	ct := pool.NewCooldownTracker()
	cb := pool.NewAccountCircuitBreaker()
	ct.SetCircuitBreaker(cb)

	ct.Record429("acc_test", "gemini", 10*time.Minute, 12345)
	cb.RecordFailure("acc_test", "gemini", 500)

	if !ct.IsCoolingDown("acc_test", "gemini") {
		t.Fatalf("expected acc_test to be cooling down")
	}

	ct.Clear()

	if ct.IsCoolingDown("acc_test", "gemini") {
		t.Fatalf("expected cooldown to be cleared")
	}
}

// 验证 ResetToHostActive() 恢复主号原生服务并清空代跑与断路器
func TestAccountPool_ResetToHostActive(t *testing.T) {
	host := createTestAccount("acc_host", "host@test.com", true, false, model.AccountStatusActive)
	backup := createTestAccount("acc_backup", "backup@test.com", false, false, model.AccountStatusActive)

	p, _ := newPoolWithStores(t, []model.AccountInfo{host, backup}, model.AccountPoolRelayConfig{
		Enabled:  true,
		Strategy: model.StrategyFailoverRelay,
	}, nil)

	p.MarkCooldown(host.ID, 10*time.Minute, "gemini")
	p.ReportRelayResult(host.ID, &model.RelayResult{
		AccountID:  host.ID,
		StatusCode: 429,
		IsSuccess:  false,
		ModelID:    "gemini-2.5-pro",
	}, "gemini")

	p.ResetToHostActive()

	if len(p.GetHostServingAccounts()) != 0 {
		t.Fatalf("expected empty host serving accounts, got %+v", p.GetHostServingAccounts())
	}
	if len(p.GetActiveRelayAssignments()) != 0 {
		t.Fatalf("expected empty relay assignments, got %+v", p.GetActiveRelayAssignments())
	}
	if len(p.GetSessionServingAccounts()) != 0 {
		t.Fatalf("expected empty session serving accounts, got %+v", p.GetSessionServingAccounts())
	}
	if p.GetCooldownTracker().IsCoolingDown(host.ID, "gemini") {
		t.Fatalf("expected host cooldown cleared")
	}
}

// 验证 ResolvePreflightNoAccountReason 快速预检诊断分类
func TestAccountPool_ResolvePreflightNoAccountReason(t *testing.T) {
	// 1. 无账号
	emptyPool, _ := newPoolWithStores(t, []model.AccountInfo{}, model.AccountPoolRelayConfig{
		Enabled: true,
	}, nil)
	if r := emptyPool.ResolvePreflightNoAccountReason("gemini", "gemini-2.5-pro"); r != model.PreflightNoAccountReasonNoAccounts {
		t.Fatalf("expected NO_ACCOUNTS, got %s", r)
	}

	// 2. Claude 受限
	claudeRestricted := createTestAccount("acc_claude", "claude@test.com", true, false, model.AccountStatusActive)
	claudeRestricted.ClaudeStatus = model.ProviderStatusRestricted
	claudePool, _ := newPoolWithStores(t, []model.AccountInfo{claudeRestricted}, model.AccountPoolRelayConfig{
		Enabled: true,
	}, nil)
	if r := claudePool.ResolvePreflightNoAccountReason("claude", "claude-3-5-sonnet"); r != model.PreflightNoAccountReasonClaudeRestricted {
		t.Fatalf("expected CLAUDE_RESTRICTED, got %s", r)
	}

	// 3. 真正耗尽 (0%)
	exhausted := createTestAccount("acc_ex", "ex@test.com", true, false, model.AccountStatusActive)
	exPool, _ := newPoolWithStores(t, []model.AccountInfo{exhausted}, model.AccountPoolRelayConfig{
		Enabled: true,
	}, map[string]model.AccountQuotaSnapshot{
		exhausted.ID: weeklySnapshot(exhausted.ID, time.Hour, 0),
	})
	if r := exPool.ResolvePreflightNoAccountReason("gemini", "gemini-2.5-pro"); r != model.PreflightNoAccountReasonAllTrulyExhausted {
		t.Fatalf("expected ALL_TRULY_EXHAUSTED, got %s", r)
	}

	// 4. 全部限流中 (429)
	healthy := createTestAccount("acc_rl", "rl@test.com", true, false, model.AccountStatusActive)
	rlPool, _ := newPoolWithStores(t, []model.AccountInfo{healthy}, model.AccountPoolRelayConfig{
		Enabled: true,
	}, map[string]model.AccountQuotaSnapshot{
		healthy.ID: weeklySnapshot(healthy.ID, time.Hour, 80),
	})
	rlPool.MarkCooldown(healthy.ID, 10*time.Minute, "gemini")
	if r := rlPool.ResolvePreflightNoAccountReason("gemini", "gemini-2.5-pro"); r != model.PreflightNoAccountReasonAllRateLimited {
		t.Fatalf("expected ALL_RATE_LIMITED, got %s", r)
	}

	// 5. 低于安全水位阈值
	belowPool, _ := newPoolWithStores(t, []model.AccountInfo{healthy}, model.AccountPoolRelayConfig{
		Enabled:             true,
		CandidateMinPercent: 90,
	}, map[string]model.AccountQuotaSnapshot{
		healthy.ID: weeklySnapshot(healthy.ID, time.Hour, 80),
	})
	if r := belowPool.ResolvePreflightNoAccountReason("gemini", "gemini-2.5-pro"); r != model.PreflightNoAccountReasonAllBelowThreshold {
		t.Fatalf("expected ALL_BELOW_THRESHOLD, got %s", r)
	}
}

// 验证 CheckAndRestoreHostRelay 主动恢复健康宿主
func TestAccountPool_CheckAndRestoreHostRelay(t *testing.T) {
	host := createTestAccount("acc_host", "host@test.com", true, false, model.AccountStatusActive)
	backup := createTestAccount("acc_backup", "backup@test.com", false, false, model.AccountStatusActive)

	p, _ := newPoolWithStores(t, []model.AccountInfo{host, backup}, model.AccountPoolRelayConfig{
		Enabled:             true,
		Strategy:            model.StrategyFailoverRelay,
		CandidateMinPercent: 10,
	}, map[string]model.AccountQuotaSnapshot{
		host.ID:   weeklySnapshot(host.ID, 24*time.Hour, 90),
		backup.ID: weeklySnapshot(backup.ID, 24*time.Hour, 80),
	})

	// 模拟建立代跑
	dec, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{
		ModelID:       "gemini-2.5-pro",
		HostAccountID: host.ID,
	})
	if err != nil || dec == nil {
		t.Fatalf("select account: %v", err)
	}

	// 宿主健康时主动检查应维持主号
	p.CheckAndRestoreHostRelay()
	if len(p.GetHostServingAccounts()) != 0 {
		t.Fatalf("expected no serving relay when host healthy, got %+v", p.GetHostServingAccounts())
	}
}

// 验证 GetTopRelayBackupAccounts 在不同策略下返回最优待命号
func TestAccountPool_GetTopRelayBackupAccounts(t *testing.T) {
	host := createTestAccount("acc_host", "host@test.com", true, false, model.AccountStatusActive)
	b1 := createTestAccount("acc_b1", "b1@test.com", false, false, model.AccountStatusActive)
	b1.AddedAt = 1000
	b2 := createTestAccount("acc_b2", "b2@test.com", false, false, model.AccountStatusActive)
	b2.AddedAt = 2000

	p, _ := newPoolWithStores(t, []model.AccountInfo{host, b1, b2}, model.AccountPoolRelayConfig{
		Enabled:             true,
		Strategy:            model.StrategyFailoverRelay,
		CandidateMinPercent: 5,
	}, map[string]model.AccountQuotaSnapshot{
		host.ID: weeklySnapshot(host.ID, 24*time.Hour, 90),
		b1.ID:   weeklySnapshot(b1.ID, 2*time.Hour, 80),
		b2.ID:   weeklySnapshot(b2.ID, 8*time.Hour, 70),
	})

	// 1. 无代跑时，预览返回排在首位的候选号 b1
	backups := p.GetTopRelayBackupAccounts(host.ID, "gemini-2.5-pro")
	if len(backups) != 1 || backups[0].ID != b1.ID {
		t.Fatalf("expected b1 as standby, got %+v", ids(backups))
	}

	// 2. 模拟 b1 正在 serving 时，预览应跳过 b1 并返回 b2
	p.ReportRelayResult(host.ID, &model.RelayResult{
		AccountID:  host.ID,
		StatusCode: 429,
		IsSuccess:  false,
		ModelID:    "gemini-2.5-pro",
	}, "gemini")
	// 触发一次选号以建立代跑
	_, _ = p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{
		ModelID:       "gemini-2.5-pro",
		HostAccountID: host.ID,
	})

	backupsAfterServing := p.GetTopRelayBackupAccounts(host.ID, "gemini-2.5-pro")
	if len(backupsAfterServing) != 1 || backupsAfterServing[0].ID != b2.ID {
		t.Fatalf("expected b2 as standby when b1 is serving, got %+v", ids(backupsAfterServing))
	}
}
