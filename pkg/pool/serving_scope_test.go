package pool

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// TestOnlyWeeklyBucketStrictAdmission 覆盖「上游只返回周窗口」时的准入一致性。
//
// 旧实现要求 5h 桶必须存在，于是同一份只有周桶的快照下：
//   - Failover / Reset First 拒绝该账号；
//   - Sticky / RR 放行，单账号直通也放行。
//
// 结果是账号池里有多个号却全部拒绝，删到只剩一个反而能用。此用例固定修复后的口径：
// 周桶本身是充分证据，5h 桶存在时才作为额外的严格下限。
func TestOnlyWeeklyBucketStrictAdmission(t *testing.T) {
	acc := relayTestAccount("only-weekly", true)
	snap := relayTestQuota(acc.ID, "gemini", .8, .8)
	// 只保留周桶，模拟上游缺少 5h 窗口的快照。
	snap.Groups[0].Buckets = snap.Groups[0].Buckets[:1]
	quotas := map[string]model.AccountQuotaSnapshot{acc.ID: snap}
	now := time.Now().Unix()

	if !IsEligibleForWeeklyResetSelection(&snap, "gemini", (model.AccountPoolRelayConfig{CandidateMinPercent: 5}).QuotaThresholds(), now) {
		t.Fatal("weekly-only snapshot must satisfy strict admission")
	}
	if !isEligibleForHealthyRoutingPool(&snap, "gemini", (model.AccountPoolRelayConfig{CandidateMinPercent: 5}).QuotaThresholds(), now) {
		t.Fatal("weekly-only snapshot must satisfy healthy pool admission")
	}
	if !NewAccountPool(nil).passDirectModelRouting(&acc, "gemini", quotas) {
		t.Fatal("weekly-only snapshot must satisfy single-account direct routing")
	}
}

// TestOnlyWeeklyBucketKeepsFiveHourThreshold 确认放宽不等于放弃 5h 校验：
// 5h 桶存在但低于阈值时，严格准入仍须拒绝。
func TestOnlyWeeklyBucketKeepsFiveHourThreshold(t *testing.T) {
	snap := relayTestQuota("account", "gemini", .8, .04)
	if IsEligibleForWeeklyResetSelection(&snap, "gemini", (model.AccountPoolRelayConfig{CandidateMinPercent: 5}).QuotaThresholds(), time.Now().Unix()) {
		t.Fatal("five-hour bucket below threshold must still reject strict admission")
	}
}

// TestWeeklyBucketEnforcesThreshold 确认周额度与 5h 额度共用真实余量阈值门槛：
// 周额度 <= 阈值时严格准入与健康池均拒绝，且濒死判定为 true。
func TestWeeklyBucketEnforcesThreshold(t *testing.T) {
	acc := relayTestAccount("account", true)
	now := time.Now().Unix()
	for _, tc := range []struct {
		name      string
		weekly    float64
		threshold int
		eligible  bool
	}{
		{"weekly equals threshold", .03, 3, false},
		{"weekly above threshold", .0301, 3, true},
		{"weekly below default fallback", .04, 0, false},
		{"weekly above default fallback", .051, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap := relayTestQuota(acc.ID, "gemini", tc.weekly, .98)
			if got := IsEligibleForWeeklyResetSelection(&snap, "gemini", (model.AccountPoolRelayConfig{CandidateMinPercent: tc.threshold}).QuotaThresholds(), now); got != tc.eligible {
				t.Fatalf("strict admission=%t, want %t", got, tc.eligible)
			}
			if got := isEligibleForHealthyRoutingPool(&snap, "gemini", (model.AccountPoolRelayConfig{CandidateMinPercent: tc.threshold}).QuotaThresholds(), now); got != tc.eligible {
				t.Fatalf("healthy admission=%t, want %t", got, tc.eligible)
			}
			if got := IsNearDeath(acc, &snap, "gemini", (model.AccountPoolRelayConfig{CandidateMinPercent: tc.threshold}).QuotaThresholds()); got == tc.eligible {
				t.Fatalf("nearDeath=%t, want %t", got, !tc.eligible)
			}
		})
	}
}

// TestRelaxedTierPrefersBackupAndUsesRealFractions 验证宽松策略降级阶梯、预检与低额度判据统一使用真实余量并优先保护宿主主号。
func TestRelaxedTierPrefersBackupAndUsesRealFractions(t *testing.T) {
	host, backup := relayTestAccount("host", true), relayTestAccount("backup", false)
	// 主号周额度 3%（高于备用号的 0.4%），但两者均低于默认 5% 阈值；备用号展示百分比取整为 0%。
	hostSnap := relayTestQuota(host.ID, "gemini", .03, .98)
	backupSnap := relayTestQuota(backup.ID, "gemini", .004, .98)
	backupSnap.Groups[0].Buckets[0].Percentage = 0

	for _, strategy := range []model.AccountSelectionStrategy{model.StrategyStickySession, model.StrategyRoundRobin} {
		t.Run(string(strategy), func(t *testing.T) {
			quotas := map[string]model.AccountQuotaSnapshot{host.ID: hostSnap, backup.ID: backupSnap}
			p := NewAccountPool(relayTestStore(t, []model.AccountInfo{host, backup}, quotas), WithStrategy(strategy))
			if sticky, ok := p.selectors.Get(model.StrategyStickySession).(*StickySessionAccountSelector); ok {
				sticky.BindSession("sess-1", "gemini", host.ID)
			}
			dCtx := model.AccountDecisionContext{HostAccountID: host.ID, ModelID: "gemini", SessionID: "sess-1"}
			got, err := p.SelectAccountWithContext(context.Background(), dCtx)
			if err != nil || got == nil || got.SelectedAccount.ID != backup.ID || !got.IsRelayed {
				t.Fatalf("relaxed tier must prefer positive backup over low-quota host: %+v err=%v", got, err)
			}
			p.BeginRelayAttempt(backup.ID, "gemini", got.Reservation).Cancel()

			// 备用号冷却不可用后，仍可兜底回退仍有正余额的宿主主号。
			p.MarkCooldown(backup.ID, time.Minute, "gemini")
			got, err = p.SelectAccountWithContext(context.Background(), dCtx)
			if err != nil || got == nil || got.SelectedAccount.ID != host.ID || got.IsRelayed {
				t.Fatalf("relaxed tier must fall back to positive host when backups unavailable: %+v err=%v", got, err)
			}
			p.BeginRelayAttempt(host.ID, "gemini", got.Reservation).Cancel()
		})
	}

	// 真实余量 3.4%（展示取整 3%）高于 3% 阈值：瞬时 429 冷却下预检必须报 ALL_RATE_LIMITED 而非 ALL_BELOW_THRESHOLD。
	roundedSnap := relayTestQuota(host.ID, "gemini", .034, .98)
	roundedSnap.Groups[0].Buckets[0].Percentage = 3
	as := relayTestStore(t, []model.AccountInfo{host}, map[string]model.AccountQuotaSnapshot{host.ID: roundedSnap})
	p := NewAccountPool(as)
	p.SetStrategy(model.StrategyFailoverRelay)
	p.MarkCooldown(host.ID, time.Minute, "gemini")
	opts := AdmissionOptions{
		ModelID: "gemini", RoutingModelID: "gemini", QuotaFamily: "gemini",
		PoolQuotas: map[string]model.AccountQuotaSnapshot{host.ID: roundedSnap},
		Tracker:    p.cooldownTracker, Breaker: p.circuitBreaker, Thresholds: model.QuotaThresholds{FiveHour: 3, Weekly: 3}, StrictWeeklySelection: true,
	}
	res := EvaluateAccountAdmission(host, opts)
	if reason := p.classifyPreflightRejections([]model.AccountInfo{host}, []AdmissionResult{res}, opts); reason != model.PreflightNoAccountReasonAllRateLimited {
		t.Fatalf("preflight reason=%q, want %q", reason, model.PreflightNoAccountReasonAllRateLimited)
	}

	// 真实余量 0.4%（展示取整 0%）在严格策略下因低于阈值被拒，预检应报 ALL_BELOW_THRESHOLD 而非 ALL_TRULY_EXHAUSTED。
	if IsQuotaZero(&backupSnap, "gemini") {
		t.Fatal("positive fractional quota 0.4% must not be classified as truly zero")
	}
	lowOpts := opts
	lowOpts.PoolQuotas = map[string]model.AccountQuotaSnapshot{backup.ID: backupSnap}
	lowOpts.Tracker = nil
	lowRes := EvaluateAccountAdmission(backup, lowOpts)
	if reason := p.classifyPreflightRejections([]model.AccountInfo{backup}, []AdmissionResult{lowRes}, lowOpts); reason != model.PreflightNoAccountReasonAllBelowThreshold {
		t.Fatalf("preflight reason=%q, want %q", reason, model.PreflightNoAccountReasonAllBelowThreshold)
	}
}

// TestStickyPreservationAndSoftBypassLayering 验证跨模型权限保留绑定不反锁，且软熔断严格区分健康层与降级层。
func TestStickyPreservationAndSoftBypassLayering(t *testing.T) {
	const pro, flash = "gemini-pro-only", "gemini-flash-only"
	host, backup := relayTestAccount("host", true), relayTestAccount("backup", false)
	hostSnap := relayTestQuota(host.ID, "gemini", .03, .98)
	hostSnap.Models = []model.ModelQuotaInfo{{ID: pro}}
	backupSnap := relayTestQuota(backup.ID, "gemini", .03, .98)
	backupSnap.Models = []model.ModelQuotaInfo{{ID: flash}}

	quotas := map[string]model.AccountQuotaSnapshot{host.ID: hostSnap, backup.ID: backupSnap}
	p := NewAccountPool(relayTestStore(t, []model.AccountInfo{host, backup}, quotas), WithStrategy(model.StrategyStickySession))
	sticky := p.selectors.Get(model.StrategyStickySession).(*StickySessionAccountSelector)
	sticky.BindSession("sess-cross", "gemini", host.ID)

	// 跨模型请求命中 flash（host 不支持）：应临时借用 backup，不得覆写 sess-cross -> host 的主模型绑定。
	got, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{
		HostAccountID: host.ID, ModelID: flash, SessionID: "sess-cross",
	})
	if err != nil || got == nil || got.SelectedAccount.ID != backup.ID || got.ReasonCode != model.ReasonStickyTempModelPermission {
		t.Fatalf("cross-model request must temporarily borrow backup: %+v err=%v", got, err)
	}
	p.BeginRelayAttempt(backup.ID, flash, got.Reservation).Cancel()
	if boundID, ok := sticky.GetBoundAccount("sess-cross", "gemini"); !ok || boundID != host.ID {
		t.Fatalf("cross-model request must preserve host binding, got %q ok=%t", boundID, ok)
	}

	// 同模型降级场景下（两者均支持 pro），host 跌破阈值且有 backup 接手时应解除旧绑定并改绑至 backup。
	backupSnap.Models = []model.ModelQuotaInfo{{ID: pro}, {ID: flash}}
	if err := p.accountStore.SaveQuotaSnapshot(backup.ID, backupSnap); err != nil {
		t.Fatal(err)
	}
	got, err = p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{
		HostAccountID: host.ID, ModelID: pro, SessionID: "sess-cross",
	})
	if err != nil || got == nil || got.SelectedAccount.ID != backup.ID || got.ReasonCode == model.ReasonStickyTempModelPermission {
		t.Fatalf("same-model relaxed takeover must rebind to backup: %+v err=%v", got, err)
	}
	p.BeginRelayAttempt(backup.ID, pro, got.Reservation).Cancel()
	if boundID, ok := sticky.GetBoundAccount("sess-cross", "gemini"); !ok || boundID != backup.ID {
		t.Fatalf("same-model relaxed takeover must update binding to backup, got %q ok=%t", boundID, ok)
	}

	// 软熔断兜底：host（周 3% 降级）与 backup（周 80% 健康）均因传输故障 OPEN 时，必须优先健康 backup 而非低额度 host。
	healthyBackup := relayTestQuota(backup.ID, "gemini", .8, .8)
	healthyBackup.Models = []model.ModelQuotaInfo{{ID: pro}}
	if err := p.accountStore.SaveQuotaSnapshot(backup.ID, healthyBackup); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{host.ID, backup.ID} {
		for i := 0; i < 3; i++ {
			p.circuitBreaker.RecordAttemptFailure(id, "gemini", 502, "upstream_transport")
		}
	}
	soft := p.SelectBestEffortCircuitBrokenAccount(model.AccountDecisionContext{HostAccountID: host.ID, ModelID: pro})
	if soft == nil || soft.SelectedAccount.ID != backup.ID {
		t.Fatalf("soft bypass must prefer healthy backup over low-quota host: %+v", soft)
	}

	// 两者均处于降级区且传输熔断 OPEN 时，同样应优先备用号而非低额度宿主主号。
	if err := p.accountStore.SaveQuotaSnapshot(backup.ID, backupSnap); err != nil {
		t.Fatal(err)
	}
	soft = p.SelectBestEffortCircuitBrokenAccount(model.AccountDecisionContext{HostAccountID: host.ID, ModelID: pro})
	if soft == nil || soft.SelectedAccount.ID != backup.ID {
		t.Fatalf("soft bypass in relaxed tier must prefer backup over host: %+v", soft)
	}
}

// TestFailoverKeepsServingAcrossModelScopedPermissions 覆盖同模型族内不同模型交替请求。
//
// serving 映射的粒度是模型族，而候选集按具体模型过滤。旧实现只要 serving 账号
// 不在本次候选集里就清除映射，导致「补全用 flash、对话用 pro」这类正常用法
// 每次请求都翻转代跑号，破坏故障转移的稳定性和 Prompt Cache 亲和。
func TestFailoverKeepsServingAcrossModelScopedPermissions(t *testing.T) {
	const flash, pro = "gemini-flash-test", "gemini-pro-test"
	host, serving := relayTestAccount("host", true), relayTestAccount("serving", false)
	other := relayTestAccount("other", false)

	// serving 只有 pro 权限；other 只有 flash 权限；宿主无 gemini 额度。
	servingSnap := relayTestQuota(serving.ID, "gemini", .8, .8)
	servingSnap.Models = []model.ModelQuotaInfo{{ID: pro}}
	otherSnap := relayTestQuota(other.ID, "gemini", .8, .8)
	otherSnap.Models = []model.ModelQuotaInfo{{ID: flash}}
	quotas := map[string]model.AccountQuotaSnapshot{
		host.ID:    relayTestQuota(host.ID, "gemini", 0, .8),
		serving.ID: servingSnap,
		other.ID:   otherSnap,
	}

	p := NewAccountPool(relayTestStore(t, []model.AccountInfo{host, serving, other}, quotas))
	baseCtx := model.AccountDecisionContext{HostAccountID: host.ID}

	// 首次 pro 请求建立 serving 映射。
	proDecision, err := p.SelectAccountWithContext(context.Background(), withDecisionModel(baseCtx, pro))
	if err != nil || proDecision == nil || proDecision.SelectedAccount.ID != serving.ID {
		t.Fatalf("pro selection=%+v err=%v, want %s", proDecision, err, serving.ID)
	}
	p.BeginRelayAttempt(serving.ID, pro, proDecision.Reservation).Cancel()
	if got := p.selectors.FindServingAccount(model.StrategyFailoverRelay, host.ID, "gemini"); got != serving.ID {
		t.Fatalf("serving mapping=%q, want %q", got, serving.ID)
	}

	// flash 请求：serving 无该模型权限，应临时另选且保留映射。
	flashDecision, err := p.SelectAccountWithContext(context.Background(), withDecisionModel(baseCtx, flash))
	if err != nil || flashDecision == nil || flashDecision.SelectedAccount.ID != other.ID {
		t.Fatalf("flash selection=%+v err=%v, want %s", flashDecision, err, other.ID)
	}
	p.BeginRelayAttempt(other.ID, flash, flashDecision.Reservation).Cancel()
	if !strings.Contains(flashDecision.Reason, "mapping preserved") {
		t.Fatalf("temporary decision reason=%q, want an explicit preservation note", flashDecision.Reason)
	}
	if got := p.selectors.FindServingAccount(model.StrategyFailoverRelay, host.ID, "gemini"); got != serving.ID {
		t.Fatalf("serving mapping after flash=%q, want unchanged %q", got, serving.ID)
	}

	// 再次 pro 请求应回到原 serving，而不是被 flash 的结果带偏。
	again, err := p.SelectAccountWithContext(context.Background(), withDecisionModel(baseCtx, pro))
	if err != nil || again == nil || again.SelectedAccount.ID != serving.ID {
		t.Fatalf("second pro selection=%+v err=%v, want %s", again, err, serving.ID)
	}
	p.BeginRelayAttempt(serving.ID, pro, again.Reservation).Cancel()
}

// TestFailoverClearsServingForRemovedAccount 确认放宽不等于保留僵尸映射：
// 账号被移出池后，映射必须清除，而不是因为「不在候选集」被误判为「无权限」。
func TestFailoverClearsServingForRemovedAccount(t *testing.T) {
	const pro = "gemini-pro-test"
	host, serving := relayTestAccount("host", true), relayTestAccount("serving", false)
	servingSnap := relayTestQuota(serving.ID, "gemini", .8, .8)
	servingSnap.Models = []model.ModelQuotaInfo{{ID: pro}}
	quotas := map[string]model.AccountQuotaSnapshot{
		host.ID:    relayTestQuota(host.ID, "gemini", 0, .8),
		serving.ID: servingSnap,
	}
	p := NewAccountPool(relayTestStore(t, []model.AccountInfo{host, serving}, quotas))
	baseCtx := model.AccountDecisionContext{HostAccountID: host.ID}

	first, err := p.SelectAccountWithContext(context.Background(), withDecisionModel(baseCtx, pro))
	if err != nil || first == nil || first.SelectedAccount.ID != serving.ID {
		t.Fatalf("initial selection=%+v err=%v", first, err)
	}
	p.BeginRelayAttempt(serving.ID, pro, first.Reservation).Cancel()

	if err := p.accountStore.DeleteAccount(serving.ID); err != nil {
		t.Fatal(err)
	}
	// 删号后池内只剩宿主，单账号分支会因宿主无额度返回 ErrRoutingDenied；
	// 这里只关心映射是否被清除，不要求本次请求成功。
	if _, err := p.SelectAccountWithContext(context.Background(), withDecisionModel(baseCtx, pro)); err != nil && !errors.Is(err, ErrRoutingDenied) {
		t.Fatal(err)
	}
	if got := p.selectors.FindServingAccount(model.StrategyFailoverRelay, host.ID, "gemini"); got == serving.ID {
		t.Fatalf("serving mapping kept a removed account: %q", got)
	}
}

func withDecisionModel(dCtx model.AccountDecisionContext, modelID string) model.AccountDecisionContext {
	dCtx.ModelID = modelID
	return dCtx
}

// TestRankedBackupCandidatesExcludeActiveHosts 覆盖预览与真实选号的口径一致性。
//
// 其它宿主正在登录的账号不会被真实选号当作备用；预览若不排除，
// 界面会显示一个实际用不上的候选。
func TestRankedBackupCandidatesExcludeActiveHosts(t *testing.T) {
	host, activeHost, backup := relayTestAccount("host", true), relayTestAccount("active-host", false), relayTestAccount("backup", false)
	quotas := map[string]model.AccountQuotaSnapshot{
		host.ID:       relayTestQuota(host.ID, "gemini", 0, .8),
		activeHost.ID: relayTestQuota(activeHost.ID, "gemini", .9, .9),
		backup.ID:     relayTestQuota(backup.ID, "gemini", .8, .8),
	}
	p := NewAccountPool(relayTestStore(t, []model.AccountInfo{host, activeHost, backup}, quotas))

	// 未注入提供者时保持原有行为：两个备用号都出现在预览里。
	if preview := p.GetRankedBackupCandidates(host.ID, "gemini"); len(preview) != 2 {
		t.Fatalf("preview without provider=%d accounts, want 2", len(preview))
	}

	p.SetActiveHostIDsProvider(func() []string { return []string{activeHost.ID} })
	preview := p.GetRankedBackupCandidates(host.ID, "gemini")
	if len(preview) != 1 || preview[0].ID != backup.ID {
		t.Fatalf("preview with provider=%+v, want only %s", preview, backup.ID)
	}

	// 后台恢复留存的代跑绑定也必须排除其它宿主登录账号。
	p.CheckAndRestoreHostRelay()
	if serving := p.selectors.FindServingAccount(model.StrategyFailoverRelay, host.ID, "gemini"); serving != backup.ID {
		t.Fatalf("background restore bound %q, want %q", serving, backup.ID)
	}
}

// 重置优先采用全池选举，其他策略预览时排除已登录其他宿主的账号。
func TestTopRelayPreviewActiveHostsByStrategy(t *testing.T) {
	host, active, backup := relayTestAccount("host", true), relayTestAccount("active-host", false), relayTestAccount("backup", false)
	quotas := map[string]model.AccountQuotaSnapshot{
		host.ID:   geminiModelTestQuota(host.ID, .8, time.Hour),
		active.ID: geminiModelTestQuota(active.ID, .8, 2*time.Hour),
		backup.ID: geminiModelTestQuota(backup.ID, .8, 3*time.Hour),
	}
	for _, strategy := range []model.AccountSelectionStrategy{
		model.StrategyStickySession, model.StrategyRoundRobin, model.StrategyFailoverRelay, model.StrategyResetFirst,
	} {
		p := NewAccountPool(relayTestStore(t, []model.AccountInfo{host, active, backup}, quotas), WithStrategy(strategy))
		p.SetActiveHostIDsProvider(func() []string { return []string{active.ID} })
		want := backup.ID
		if strategy == model.StrategyResetFirst {
			want = active.ID
		}
		if got := p.GetTopRelayBackupAccounts(host.ID, testGeminiModel); len(got) != 1 || got[0].ID != want {
			t.Fatalf("%s preview=%+v, want only %s", strategy, got, want)
		}
	}
}

// TestFullQuotaWithoutResetTimeAdmittedAndRankedBehindActiveReset 覆盖上游对未消耗满额 Claude 桶
// 省略 resetTime 时的调度行为：
//   - RESET_FIRST / FAILOVER_RELAY 必须放行满血无 resetTime 账号，不能形成永久死锁；
//   - 当池内同时存在已开窗且有未来周重置时间的健康号时，RESET_FIRST 仍严格优先临期号；
//   - 临期号 5h 耗尽后无缝接力至满血无 resetTime 账号。
func TestFullQuotaWithoutResetTimeAdmittedAndRankedBehindActiveReset(t *testing.T) {
	const opus = "claude-opus-5-5-high"
	for _, strategy := range []model.AccountSelectionStrategy{model.StrategyResetFirst, model.StrategyFailoverRelay} {
		t.Run(string(strategy), func(t *testing.T) {
			activeReset := relayTestAccount("active-reset", false)
			freshFull := relayTestAccount("fresh-full", true)
			exhausted := relayTestAccount("exhausted", false)

			snapActive := relayTestQuota(activeReset.ID, "claude", 0.99, 1.0)
			snapActive.Groups[0].Buckets[1].ResetTimeEpochSeconds = nil
			snapActive.Models = []model.ModelQuotaInfo{{ID: opus}}

			snapFresh := relayTestQuota(freshFull.ID, "claude", 1.0, 1.0)
			snapFresh.Groups[0].Buckets[0].ResetTimeEpochSeconds = nil
			snapFresh.Groups[0].Buckets[1].ResetTimeEpochSeconds = nil
			snapFresh.Models = []model.ModelQuotaInfo{{ID: opus}}

			snapExhausted := relayTestQuota(exhausted.ID, "claude", 0.5, 0.0)
			snapExhausted.Models = []model.ModelQuotaInfo{{ID: opus}}

			quotas := map[string]model.AccountQuotaSnapshot{
				activeReset.ID: snapActive,
				freshFull.ID:   snapFresh,
				exhausted.ID:   snapExhausted,
			}
			p := NewAccountPool(relayTestStore(t, []model.AccountInfo{exhausted, freshFull, activeReset}, quotas), WithStrategy(strategy))
			dCtx := model.AccountDecisionContext{HostAccountID: exhausted.ID, ModelID: opus}

			first, err := p.SelectAccountWithContext(context.Background(), dCtx)
			if err != nil || first == nil || first.SelectedAccount == nil {
				t.Fatalf("selection failed: %+v err=%v", first, err)
			}
			if first.SelectedAccount.ID != activeReset.ID {
				t.Fatalf("first=%s, want active-reset %s ahead of fresh-full", first.SelectedAccount.ID, activeReset.ID)
			}

			// 临期号 5h 用尽后，必须无缝接力给满血无 resetTime 账号。
			snapActive.Groups[0].Buckets[1].RemainingFraction = 0
			snapActive.Groups[0].Buckets[1].Percentage = 0
			snapActive.Groups[0].Buckets[1].IsExhausted = true
			if err := p.accountStore.SaveQuotaSnapshot(activeReset.ID, snapActive); err != nil {
				t.Fatal(err)
			}

			second, err := p.SelectAccountWithContext(context.Background(), dCtx)
			if err != nil || second == nil || second.SelectedAccount == nil || second.SelectedAccount.ID != freshFull.ID {
				t.Fatalf("fallback to fresh full account failed: %+v err=%v", second, err)
			}
		})
	}
}

// TestPreflightIgnoresRestrictedAccountWhenDiagnosingQuotaOrCooldown 确认池内混有
// ClaudeStatus=RESTRICTED 且满血快照的账号时，不会污染 ModelSupportedAccounts 或误报 MODEL_UNSUPPORTED。
func TestPreflightIgnoresRestrictedAccountWhenDiagnosingQuotaOrCooldown(t *testing.T) {
	const opus = "claude-opus-5-5-high"
	usable := relayTestAccount("usable", true)
	restricted := relayTestAccount("restricted", false)
	restricted.ClaudeStatus = model.ProviderStatusRestricted

	snapExhausted := relayTestQuota(usable.ID, "claude", 0.5, 0.0)
	snapExhausted.Models = []model.ModelQuotaInfo{{ID: opus}}

	snapRestricted := relayTestQuota(restricted.ID, "claude", 1.0, 1.0)
	snapRestricted.Groups[0].Buckets[0].ResetTimeEpochSeconds = nil
	snapRestricted.Groups[0].Buckets[1].ResetTimeEpochSeconds = nil
	snapRestricted.Models = []model.ModelQuotaInfo{{ID: opus}}

	p := NewAccountPool(
		relayTestStore(t, []model.AccountInfo{usable, restricted}, map[string]model.AccountQuotaSnapshot{
			usable.ID:     snapExhausted,
			restricted.ID: snapRestricted,
		}),
		WithStrategy(model.StrategyResetFirst),
	)

	diag := p.DiagnosePreflight("claude", opus)
	if diag.Reason != model.PreflightNoAccountReasonAllTrulyExhausted {
		t.Fatalf("preflight reason = %q, want %q", diag.Reason, model.PreflightNoAccountReasonAllTrulyExhausted)
	}
	if diag.ModelSupportedAccounts != 1 {
		t.Fatalf("ModelSupportedAccounts = %d, want 1 (excluding RESTRICTED account)", diag.ModelSupportedAccounts)
	}
}
