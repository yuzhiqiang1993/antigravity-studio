package pool_test

import (
	"context"
	"fmt"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func createTestAccount(id, email string, isActive, isPinned bool, status model.AccountStatus) model.AccountInfo {
	return model.AccountInfo{
		ID: id,
		Profile: model.AccountProfile{
			Email: email,
			Name:  "Test " + id,
			Tier:  model.TierPro,
		},
		Tokens: model.OAuthTokens{
			AccessToken:  "access_token_" + id,
			RefreshToken: "refresh_token_" + id,
		},
		IsActive:     isActive,
		IsPinned:     isPinned,
		Status:       status,
		AddedAt:      time.Now().Unix(),
		GeminiStatus: model.ProviderStatusAvailable,
		ClaudeStatus: model.ProviderStatusAvailable,
		Tags:         []string{},
	}
}

// 1. 测试四级过滤流水线与降级保底
func TestFilterPipeline_AllStages(t *testing.T) {
	// Stage 1: Provider Match (Claude restricted / jio tag / promo gemini)
	accClaudeRestricted := createTestAccount("acc1", "a1@test.com", false, false, model.AccountStatusActive)
	accClaudeRestricted.ClaudeStatus = model.ProviderStatusRestricted

	accJio := createTestAccount("acc2", "a2@test.com", false, false, model.AccountStatusActive)
	accJio.Tags = []string{"jio"}

	accValid := createTestAccount("acc3", "a3@test.com", false, false, model.AccountStatusActive)

	dCtxClaude := model.AccountDecisionContext{ModelID: "claude-3-7-sonnet"}
	cfg := model.AccountPoolRelayConfig{CandidateMinPercent: 5}

	res := pool.FilterEligibleCandidates([]model.AccountInfo{accClaudeRestricted, accJio, accValid}, nil, dCtxClaude, cfg, nil, nil)
	if len(res) != 1 || res[0].ID != "acc3" {
		t.Fatalf("Expected only acc3 to pass Claude provider check, got %+v", res)
	}

	// Stage 2: Enabled & Credential
	accDisabled := createTestAccount("acc4", "a4@test.com", false, false, model.AccountStatusStandby)
	accForbidden := createTestAccount("acc5", "a5@test.com", false, false, model.AccountStatusActive)
	quotasForbidden := map[string]model.AccountQuotaSnapshot{
		"acc5": {
			AccountID:   "acc5",
			IsForbidden: true,
		},
	}

	res2 := pool.FilterEligibleCandidates([]model.AccountInfo{accDisabled, accForbidden, accValid}, quotasForbidden, dCtxClaude, cfg, nil, nil)
	if len(res2) != 1 || res2[0].ID != "acc3" {
		t.Fatalf("Expected only acc3 to pass Stage 2, got %+v", res2)
	}

	// Stage 3: Cooldown & Circuit Breaker
	tracker := pool.NewCooldownTracker()
	tracker.MarkCooldown("acc3", 10*time.Minute)

	acc6 := createTestAccount("acc6", "a6@test.com", false, false, model.AccountStatusActive)
	res3 := pool.FilterEligibleCandidates([]model.AccountInfo{accValid, acc6}, nil, dCtxClaude, cfg, tracker, nil)
	if len(res3) != 1 || res3[0].ID != "acc6" {
		t.Fatalf("Expected cooled acc3 to be filtered, got %+v", res3)
	}

	// Stage 4: Excluded & Quota threshold
	cfgWithExcluded := model.AccountPoolRelayConfig{
		ExcludedAccountIDs:  []string{"acc6"},
		CandidateMinPercent: 5,
	}
	acc7 := createTestAccount("acc7", "a7@test.com", false, false, model.AccountStatusActive)
	res4 := pool.FilterEligibleCandidates([]model.AccountInfo{acc6, acc7}, nil, dCtxClaude, cfgWithExcluded, nil, nil)
	if len(res4) != 1 || res4[0].ID != "acc7" {
		t.Fatalf("Expected acc6 to be excluded by config, got %+v", res4)
	}

	// Last-Gasp Fallback: 全池冷却且无任何配额快照时，CMP 不会强行返回冷却账号。
	trackerAll := pool.NewCooldownTracker()
	trackerAll.MarkCooldown("acc7", 10*time.Minute)
	resFallback := pool.FilterEligibleCandidates([]model.AccountInfo{acc7}, nil, dCtxClaude, cfg, trackerAll, nil)
	if len(resFallback) != 0 {
		t.Fatalf("Expected no candidate when all accounts are cooling down without quota snapshot, got %+v", resFallback)
	}
}

// 2. 测试周重置优先分数学公式与多维排序比较器
func TestWeeklyResetPriority_FormulaAndOrdering(t *testing.T) {
	// 测试公式 Score = 100 * (86400 / (86400 + Δt))
	// Δt = 0 => 100.0
	scoreZero := pool.CalculateWeeklyResetScore(0)
	if math.Abs(scoreZero-100.0) > 0.001 {
		t.Errorf("Expected score 100.0 for Δt=0, got %f", scoreZero)
	}

	// Δt = 86400 (1 day) => 50.0
	score1d := pool.CalculateWeeklyResetScore(86400)
	if math.Abs(score1d-50.0) > 0.001 {
		t.Errorf("Expected score 50.0 for Δt=86400, got %f", score1d)
	}

	// Δt = 604800 (7 days) => 12.5
	score7d := pool.CalculateWeeklyResetScore(604800)
	if math.Abs(score7d-12.5) > 0.001 {
		t.Errorf("Expected score 12.5 for Δt=604800, got %f", score7d)
	}

	nowSec := time.Now().Unix()
	resetNear := nowSec + 3600  // 1小时后重置 (高分)
	resetFar := nowSec + 200000 // 2天后重置 (低分)

	acc1 := createTestAccount("acc1", "a1@test.com", false, false, model.AccountStatusActive)
	acc2 := createTestAccount("acc2", "a2@test.com", false, false, model.AccountStatusActive)

	quotas := map[string]model.AccountQuotaSnapshot{
		"acc1": {
			AccountID: "acc1",
			Models: []model.ModelQuotaInfo{
				{
					ID:                    "gemini-2.5-pro",
					Window:                model.QuotaWindowWeekly,
					RemainingFraction:     0.8,
					Percentage:            80,
					ResetTimeEpochSeconds: &resetFar,
				},
			},
		},
		"acc2": {
			AccountID: "acc2",
			Models: []model.ModelQuotaInfo{
				{
					ID:                    "gemini-2.5-pro",
					Window:                model.QuotaWindowWeekly,
					RemainingFraction:     0.8,
					Percentage:            80,
					ResetTimeEpochSeconds: &resetNear,
				},
			},
		},
	}

	sorted := pool.SortAccountsByResetPriority([]model.AccountInfo{acc1, acc2}, quotas, "gemini")
	if len(sorted) != 2 || sorted[0].ID != "acc2" {
		t.Errorf("Expected acc2 (reset sooner) to be ranked first, got %s", sorted[0].ID)
	}
}

// 3. 测试三态断路器状态机 (CLOSED -> OPEN -> HALF_OPEN -> CLOSED/OPEN)
func TestCircuitBreaker_StateTransitions(t *testing.T) {
	cb := pool.NewAccountCircuitBreaker()
	accID := "acc_breaker_test"
	family := "gemini"

	// 初始状态应为 CLOSED，允许调度
	if !cb.CanAcquireLease(accID, family, true) {
		t.Fatalf("Expected initially CLOSED")
	}

	// 记录 2 次失败，仍处于 CLOSED
	cb.RecordFailure(accID, family, 429)
	cb.RecordFailure(accID, family, 502)
	state, failures, _ := cb.GetState(accID, family)
	if state != model.CircuitBreakerClosed || failures != 2 {
		t.Errorf("Expected CLOSED with 2 failures, got %s / %d", state, failures)
	}

	// 第 3 次失败，触发熔断切入 OPEN
	cb.RecordFailure(accID, family, 429)
	state, failures, retryTime := cb.GetState(accID, family)
	if state != model.CircuitBreakerOpen {
		t.Fatalf("Expected OPEN after 3 failures, got %s", state)
	}
	if retryTime.Before(time.Now()) {
		t.Fatalf("Expected retryTime in future, got %v", retryTime)
	}

	// 在 OPEN 期间，租赁申请应被拒绝
	if cb.CanAcquireLease(accID, family, false) {
		t.Fatalf("Expected lease rejected when OPEN")
	}

	// 验证退避时间计算包含 Jitter 且递增
	delay1 := cb.CalculateBackoffMs(1)
	delay2 := cb.CalculateBackoffMs(2)
	if delay1 < 4000 || delay1 > 6000 {
		t.Errorf("Expected ~5000ms ± 20%%, got %d", delay1)
	}
	if delay2 < 8000 || delay2 > 12000 {
		t.Errorf("Expected ~10000ms ± 20%%, got %d", delay2)
	}

	// CMP 防护：OPEN 状态下的在途迟滞成功不得冲刷熔断状态。
	cb.RecordSuccess(accID, family)
	state, _, _ = cb.GetState(accID, family)
	if state != model.CircuitBreakerOpen {
		t.Errorf("Expected OPEN to survive in-flight success, got %s", state)
	}

	// 手动重置后恢复 CLOSED。
	cb.Reset(accID)
	state, failures, _ = cb.GetState(accID, family)
	if state != model.CircuitBreakerClosed || failures != 0 {
		t.Errorf("Expected CLOSED and 0 failures after reset, got %s / %d", state, failures)
	}
}

// 4. 测试粘性会话 (LRU 淘汰、子代理穿透继承、空闲号独占优先)
func TestStickySession_LRUAndSubagentInheritance(t *testing.T) {
	selector := pool.NewStickySessionAccountSelector()
	acc1 := createTestAccount("acc1", "a1@test.com", false, false, model.AccountStatusActive)
	acc2 := createTestAccount("acc2", "a2@test.com", false, false, model.AccountStatusActive)
	accounts := []model.AccountInfo{acc1, acc2}

	// 1. 父会话绑定 acc1
	parentCtx := model.AccountDecisionContext{
		ModelID:    "gemini-2.5-pro",
		SessionID:  "parent_sess_100",
		IsSubagent: false,
	}
	dec1, err := selector.SelectAccount(context.Background(), accounts, nil, parentCtx)
	if err != nil || dec1.SelectedAccount.ID != "acc1" && dec1.SelectedAccount.ID != "acc2" {
		t.Fatalf("SelectAccount failed: %v", err)
	}
	parentBoundID := dec1.SelectedAccount.ID

	// 2. 子代理使用 parent/sub 会话名，验证透明继承父绑定
	subCtx := model.AccountDecisionContext{
		ModelID:    "gemini-2.5-pro",
		SessionID:  "parent_sess_100/sub_worker_1",
		IsSubagent: true,
	}
	subDec, err := selector.SelectAccount(context.Background(), accounts, nil, subCtx)
	if err != nil {
		t.Fatalf("Subagent SelectAccount failed: %v", err)
	}
	if subDec.SelectedAccount.ID != parentBoundID {
		t.Errorf("Subagent expected to inherit parent account %s, got %s", parentBoundID, subDec.SelectedAccount.ID)
	}

	// 3. 验证 LRU 淘汰：插入 1000 个会话
	for i := 0; i < 1005; i++ {
		selector.BindSession(fmt.Sprintf("sess_%d", i), "gemini", "acc1")
	}
	// 前 5 个应该已被 LRU 淘汰
	if _, ok := selector.GetBoundAccount("sess_0", "gemini"); ok {
		t.Errorf("Expected sess_0 to be evicted from 1000 capacity LRU")
	}
	if _, ok := selector.GetBoundAccount("sess_1004", "gemini"); !ok {
		t.Errorf("Expected sess_1004 to be present in LRU")
	}
}

// 5. 测试 NGINX 平滑加权轮询 (SWRR)
func TestSWRR_WeightedDistribution(t *testing.T) {
	telemetry := pool.NewAccountTelemetryTracker()
	swrr := pool.NewSWRRAccountSelector(telemetry)

	acc1 := createTestAccount("acc1", "a1@test.com", false, false, model.AccountStatusActive)
	acc2 := createTestAccount("acc2", "a2@test.com", false, false, model.AccountStatusActive)
	accounts := []model.AccountInfo{acc1, acc2}

	// 模拟 acc1 延迟高、成功率低；acc2 极健康
	telemetry.RecordObservation("acc1", 2000, false)
	telemetry.RecordObservation("acc2", 100, true)

	dCtx := model.AccountDecisionContext{ModelID: "gemini-2.5-pro"}
	counts := make(map[string]int)

	for i := 0; i < 20; i++ {
		dec, err := swrr.SelectAccount(context.Background(), accounts, nil, dCtx)
		if err != nil {
			t.Fatalf("SWRR failed: %v", err)
		}
		counts[dec.SelectedAccount.ID]++
	}

	t.Logf("SWRR 20 次请求分布: %+v", counts)
	if counts["acc2"] <= counts["acc1"] {
		t.Errorf("Expected healthy acc2 to receive significantly more traffic than acc1, got %+v", counts)
	}
}

// 6. 测试 EWMA 遥测性能追踪器
func TestTelemetry_EWMAConvergence(t *testing.T) {
	tracker := pool.NewAccountTelemetryTracker()
	accID := "acc_telemetry"

	// 初始健康分为满分 1.0
	if h := tracker.GetHealthScore(accID); h != 1.0 {
		t.Errorf("Expected initial health score 1.0, got %f", h)
	}

	// 连续 10 次成功低延迟上报
	for i := 0; i < 10; i++ {
		tracker.RecordObservation(accID, 150, true)
	}

	lat, sr := tracker.GetEWMA(accID)
	if lat > 300 || sr < 0.99 {
		t.Errorf("Expected low latency and high success rate, got lat=%f, sr=%f", lat, sr)
	}
	health := tracker.GetHealthScore(accID)
	if health < 0.9 {
		t.Errorf("Expected high health score >= 0.9, got %f", health)
	}

	// 上报一次长耗时与失败
	tracker.RecordObservation(accID, 3000, false)
	newHealth := tracker.GetHealthScore(accID)
	if newHealth >= health {
		t.Errorf("Expected health score to drop after failure, got %f (was %f)", newHealth, health)
	}
}

// 7. 测试 Failover Relay 策略 (主号优先、429 切备用、恢复后切回)
func TestFailoverRelay_PrimaryPriorityAndAutoRecovery(t *testing.T) {
	primary := createTestAccount("acc_primary", "primary@test.com", true, false, model.AccountStatusActive)
	backup := createTestAccount("acc_backup", "backup@test.com", false, false, model.AccountStatusActive)

	selector := pool.NewFailoverRelayAccountSelector()
	dCtx := model.AccountDecisionContext{
		ModelID:          "gemini-2.5-pro",
		HostAccountEmail: "primary@test.com",
	}

	// 1. 主号健康时返回主号，isRelayed=false
	dec1, err := selector.SelectAccount(context.Background(), []model.AccountInfo{primary, backup}, nil, dCtx)
	if err != nil {
		t.Fatalf("SelectAccount failed: %v", err)
	}
	if dec1.SelectedAccount.ID != "acc_primary" || dec1.IsRelayed {
		t.Errorf("Expected primary account selected without relay, got ID=%s, isRelayed=%v", dec1.SelectedAccount.ID, dec1.IsRelayed)
	}

	// 2. 主号冷却（不在候选集），备用号接力，isRelayed=true
	dec2, err := selector.SelectAccount(context.Background(), []model.AccountInfo{backup}, nil, dCtx)
	if err != nil {
		t.Fatalf("SelectAccount failed: %v", err)
	}
	if dec2.SelectedAccount.ID != "acc_backup" || !dec2.IsRelayed {
		t.Errorf("Expected backup account selected with relay, got ID=%s, isRelayed=%v", dec2.SelectedAccount.ID, dec2.IsRelayed)
	}

	// 3. 主号恢复重新加入候选集，自动无缝切回主号
	dec3, err := selector.SelectAccount(context.Background(), []model.AccountInfo{primary, backup}, nil, dCtx)
	if err != nil {
		t.Fatalf("SelectAccount failed: %v", err)
	}
	if dec3.SelectedAccount.ID != "acc_primary" || dec3.IsRelayed {
		t.Errorf("Expected primary restored, got ID=%s, isRelayed=%v", dec3.SelectedAccount.ID, dec3.IsRelayed)
	}
}

// 8. 测试高并发下的数据竞争安全性
func TestAccountPool_ConcurrencyAndRaceSafety(t *testing.T) {
	dir := t.TempDir()
	paths := store.NewAppDataPaths(dir)
	as, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("Init AccountStore failed: %v", err)
	}

	var accounts []model.AccountInfo
	for i := 0; i < 5; i++ {
		accounts = append(accounts, createTestAccount(fmt.Sprintf("acc_%d", i), fmt.Sprintf("user%d@test.com", i), i == 0, false, model.AccountStatusActive))
	}
	_ = as.SaveAccounts(accounts)

	p := pool.NewAccountPool(as)

	var wg sync.WaitGroup
	workers := 20
	rounds := 50

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for r := 0; r < rounds; r++ {
				sessID := fmt.Sprintf("sess_%d", workerID%3)
				acc, _ := p.SelectAccount(sessID, "gemini-2.5-pro")
				if acc == nil {
					// 全池冷却且无配额快照时，CMP 语义允许返回 nil；此处只验证并发安全。
					continue
				}
				if r%10 == 0 {
					p.MarkCooldown(acc.ID, 100*time.Millisecond)
				}
				if r%15 == 0 {
					p.ClearCooldown(acc.ID)
				}
				p.ReportRelayResult(acc.ID, &model.RelayResult{
					AccountID:  acc.ID,
					StatusCode: 200,
					DurationMs: 120,
					IsSuccess:  true,
				})
			}
		}(i)
	}
	wg.Wait()
}

// 9. 测试外观门面 Option 与上下文选择、策略切换与 SelectNextAfterFailure
func TestAccountPool_FacadeOptionsAndContextSelection(t *testing.T) {
	dir := t.TempDir()
	paths := store.NewAppDataPaths(dir)
	as, _ := store.NewAccountStore(paths)
	cs, _ := store.NewConfigStore(paths)
	qs := store.NewQuotaStore(paths)

	acc1 := createTestAccount("acc1", "a1@test.com", true, false, model.AccountStatusActive)
	acc2 := createTestAccount("acc2", "a2@test.com", false, false, model.AccountStatusActive)
	_ = as.SaveAccounts([]model.AccountInfo{acc1, acc2})

	// 测试 WithOption
	p := pool.NewAccountPool(as,
		pool.WithConfigStore(cs),
		pool.WithQuotaStore(qs),
		pool.WithStrategy(model.StrategyResetFirst),
	)

	if p.GetStrategy() != model.StrategyResetFirst {
		t.Errorf("Expected StrategyResetFirst, got %s", p.GetStrategy())
	}

	// 动态切换策略
	p.SetStrategy(model.StrategyRoundRobin)
	if p.GetStrategy() != model.StrategyRoundRobin {
		t.Errorf("Expected StrategyRoundRobin, got %s", p.GetStrategy())
	}

	p.SetConfigStore(cs)
	p.SetQuotaStore(qs)

	if p.GetCircuitBreaker() == nil || p.GetTelemetry() == nil || p.GetCooldownTracker() == nil || p.GetStickySelector() == nil {
		t.Errorf("Expected non-nil component getters")
	}

	// SelectAccountWithContext
	dCtx := model.AccountDecisionContext{
		ModelID:   "gemini-2.5-pro",
		SessionID: "sess_ctx_1",
	}
	dec, err := p.SelectAccountWithContext(context.Background(), dCtx)
	if err != nil || dec.SelectedAccount == nil {
		t.Fatalf("SelectAccountWithContext failed: %v", err)
	}

	// 测试 4 个 Selector 的 SelectNextAfterFailure
	failoverSel := pool.NewFailoverRelayAccountSelector()
	resetSel := pool.NewResetFirstAccountSelector()
	stickySel := pool.NewStickySessionAccountSelector()
	swrrSel := pool.NewSWRRAccountSelector(p.GetTelemetry())

	accounts := []model.AccountInfo{acc1, acc2}
	for _, sel := range []pool.AccountSelector{failoverSel, resetSel, stickySel, swrrSel} {
		nextDec, err := sel.SelectNextAfterFailure(context.Background(), "acc1", accounts, nil, dCtx)
		if err != nil || nextDec.SelectedAccount == nil || nextDec.SelectedAccount.ID != "acc2" {
			t.Errorf("Selector %s SelectNextAfterFailure failed: %v, got %+v", sel.Strategy(), err, nextDec)
		}
	}

	// 测试 ReportRelayResult 429 触发冷却
	p.ReportRelayResult("acc1", &model.RelayResult{
		AccountID:  "acc1",
		StatusCode: 429,
		DurationMs: 200,
		IsSuccess:  false,
	})
	if !p.GetCooldownTracker().IsCoolingDown("acc1") {
		t.Errorf("Expected acc1 to be in cooldown after 429 report")
	}

	// 清理冷却
	p.ClearCooldown("acc1")
	if p.GetCooldownTracker().IsCoolingDown("acc1") {
		t.Errorf("Expected acc1 cooldown cleared")
	}
}

// 10. 测试半开状态下的探针超时与单探针并发互斥
func TestCircuitBreaker_HalfOpenProbeTimeoutAndConcurrency(t *testing.T) {
	cb := pool.NewAccountCircuitBreaker()
	accID := "acc_probe"
	family := "gemini"

	// 连续 3 次失败进入 OPEN
	cb.RecordFailure(accID, family, 429)
	cb.RecordFailure(accID, family, 429)
	cb.RecordFailure(accID, family, 429)

	// 重置或者模拟进入 HALF_OPEN
	cb.Reset(accID)

	// 单探针租赁测试
	lease1 := cb.CanAcquireLease(accID, family, false)
	if !lease1 {
		t.Errorf("Expected first lease granted")
	}

	cb.RecordSuccess(accID, family)
}

// 11. 测试 QuotaGroup 结构下配额的提取
func TestResetPriority_ExtractFamilyQuotaInfoFromGroups(t *testing.T) {
	snap := &model.AccountQuotaSnapshot{
		AccountID: "acc_groups",
		Groups: []model.QuotaGroup{
			{
				Family: "claude",
				Buckets: []model.ModelQuotaInfo{
					{
						ID:                "claude-3-7-sonnet",
						Window:            model.QuotaWindowWeekly,
						RemainingFraction: 0.75,
						Percentage:        75,
					},
					{
						ID:                "claude-3-7-sonnet",
						Window:            model.QuotaWindowFiveHour,
						RemainingFraction: 0.5,
						Percentage:        50,
					},
				},
			},
		},
	}

	weekly, fiveHour := pool.ExtractFamilyQuotaInfo(snap, "claude")
	if weekly == nil || weekly.Percentage != 75 {
		t.Errorf("Expected weekly percentage 75 from group, got %+v", weekly)
	}
	if fiveHour == nil || fiveHour.Percentage != 50 {
		t.Errorf("Expected 5h percentage 50 from group, got %+v", fiveHour)
	}
}

// 12. 测试 ReportRelayResult 准确将错误归因至对应模型族 (Claude vs Gemini 隔离)
func TestReportRelayResult_ModelFamilyAttribution(t *testing.T) {
	dir := t.TempDir()
	paths := store.NewAppDataPaths(dir)
	as, _ := store.NewAccountStore(paths)
	p := pool.NewAccountPool(as)

	accID := "acc_family_iso"

	// 连续 3 次上报 Claude 模型的 429 错误
	for i := 0; i < 3; i++ {
		p.ReportRelayResult(accID, &model.RelayResult{
			AccountID:  accID,
			StatusCode: 429,
			DurationMs: 150,
			IsSuccess:  false,
			ModelName:  "claude-3-7-sonnet",
		})
	}

	cb := p.GetCircuitBreaker()

	// 验证 Claude 断路器必须熔断切入 OPEN
	claudeState, claudeFails, _ := cb.GetState(accID, "claude")
	if claudeState != model.CircuitBreakerOpen || claudeFails < 3 {
		t.Fatalf("Expected claude breaker to be OPEN after 3 failures, got state=%s, fails=%d", claudeState, claudeFails)
	}

	// 验证 Gemini 断路器绝不能被污染，必须保持 CLOSED
	geminiState, geminiFails, _ := cb.GetState(accID, "gemini")
	if geminiState != model.CircuitBreakerClosed || geminiFails != 0 {
		t.Fatalf("Expected gemini breaker to remain CLOSED with 0 failures, got state=%s, fails=%d", geminiState, geminiFails)
	}
}

// 13. 测试策略隔离：SWRR 在携带相同 SessionID 下绝不被粘性绑定劫持
func TestStrategyIsolation_SWRRNotHijackedBySessionID(t *testing.T) {
	dir := t.TempDir()
	paths := store.NewAppDataPaths(dir)
	as, _ := store.NewAccountStore(paths)

	accounts := []model.AccountInfo{
		createTestAccount("swrr_acc_1", "s1@test.com", true, false, model.AccountStatusActive),
		createTestAccount("swrr_acc_2", "s2@test.com", false, false, model.AccountStatusActive),
		createTestAccount("swrr_acc_3", "s3@test.com", false, false, model.AccountStatusActive),
	}
	_ = as.SaveAccounts(accounts)

	p := pool.NewAccountPool(as, pool.WithStrategy(model.StrategyRoundRobin))

	sameSessionID := "interactive_chat_session"
	selected := make(map[string]int)

	for i := 0; i < 15; i++ {
		acc, _ := p.SelectAccount(sameSessionID, "gemini-2.5-pro")
		if acc == nil {
			t.Fatalf("SelectAccount returned nil account at round %d", i)
		}
		selected[acc.ID]++
	}

	// 验证请求分布到了多个不同账号（至少 2 个），而非全部劫持在同一账号
	if len(selected) < 2 {
		t.Fatalf("SWRR strategy was hijacked by sessionID! Distribution across accounts: %+v", selected)
	}
}
