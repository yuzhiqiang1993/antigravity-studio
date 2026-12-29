package reports

import (
	"fmt"
	"math"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

func TestPostRestartIdleFlatRefreshAdvancesWeeklyCleanCursor(t *testing.T) {
	t.Run("idle flat refresh after restart unlocks clean weekly accounting and upload", func(t *testing.T) {
		f := newQuotaValueFixture(t)
		const id, email = "week-clean", "weekclean@example.org"
		saveTestAccount(t, f.accStore, id, email, model.TierPro, "")

		base := f.nowMS
		resetW := base/1000 + 6*86400
		commit := func(ts int64, rem float64, reset int64) {
			t.Helper()
			f.nowMS = ts
			snap := model.AccountQuotaSnapshot{
				AccountID: id, FetchedAt: ts, PaidTierID: "g1-pro-tier",
				Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{{
					ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: rem, ResetTimeEpochSeconds: &reset,
				}}}},
			}
			if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
				t.Fatal(err)
			}
			if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
				t.Fatal(err)
			}
		}

		// 重启前建窗（非 StandbyFull：带明确周 reset，满额 1.0）。
		commit(base, 1.0, resetW)

		// 应用重启，随后先发生一次空闲无扣减刷新（余量仍 1.0，期间 0 条未计数请求）。
		f.nowMS = base + 60_000
		f.reloadQuotaReport(t)
		commit(base+120_000, 1.0, resetW)

		key := quotaTrackKey(id, "gemini", model.QuotaWindowWeekly, "gemini-weekly")
		if rec := f.svc.Ledger.Snapshot().ActiveWindows[key]; rec == nil || rec.LastCleanTS != base+120_000 {
			t.Fatalf("expected post-restart idle refresh to advance LastCleanTS to %d, got %+v", base+120_000, rec)
		}

		// 重启后真实消耗 20% 周额度（10 条请求，每条 100k 输入 = $0.20，合计 $2.00 -> 满额 $10.00）。
		for i := range 10 {
			f.insertOfficialLog(t, fmt.Sprintf("wk-req-%d", i), id, email, "gemini-3-pro", base+130_000+int64(i)*1000, 500, 100_000, 0, 0)
		}
		commit(base+180_000, 0.80123456, resetW)

		rec := f.svc.Ledger.Snapshot().ActiveWindows[key]
		if rec == nil || rec.DirtyDeltaFraction != 0 || len(rec.DirtyReasons) != 0 || math.Abs(rec.CleanDeltaFraction-(1-0.80123456)) > 1e-6 || rec.ReqCount != 10 {
			t.Fatalf("expected clean weekly segment without process_restart_gap, got %+v", rec)
		}

		// 周重置封存后应正常进入社区待上报队列。
		nextReset := resetW + 7*86400
		commit((resetW+60)*1000, 1.0, nextReset)

		pending := f.svc.Ledger.Snapshot().PendingCommunitySamples
		if len(pending) != 1 || pending[0].WindowType != model.QuotaWindowWeekly || pending[0].RequestCount != 10 {
			t.Fatalf("expected 1 weekly community sample enqueued on rollover, got %+v", pending)
		}
	})

	t.Run("uncounted pre-restart log blocks cursor advance", func(t *testing.T) {
		f := newQuotaValueFixture(t)
		const id, email = "week-prelog", "weekprelog@example.org"
		saveTestAccount(t, f.accStore, id, email, model.TierPro, "")

		base := f.nowMS
		resetW := base/1000 + 6*86400
		saveAndCommit := func(ts int64, rem float64) {
			t.Helper()
			f.nowMS = ts
			snap := model.AccountQuotaSnapshot{
				AccountID: id, FetchedAt: ts, PaidTierID: "g1-pro-tier",
				Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{{
					ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: rem, ResetTimeEpochSeconds: &resetW,
				}}}},
			}
			_ = f.accStore.SaveQuotaSnapshot(id, snap)
			if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
				t.Fatal(err)
			}
		}

		saveAndCommit(base, 1.0)
		// 重启前已有未结算日志（离散步长未跌破 1.0）。
		f.insertOfficialLog(t, "pre-restart-call", id, email, "gemini-3-pro", base+20_000, 500, 100_000, 0, 0)

		f.nowMS = base + 60_000
		f.reloadQuotaReport(t)
		saveAndCommit(base+120_000, 1.0)

		key := quotaTrackKey(id, "gemini", model.QuotaWindowWeekly, "gemini-weekly")
		if rec := f.svc.Ledger.Snapshot().ActiveWindows[key]; rec == nil || rec.LastCleanTS != base {
			t.Fatalf("must not advance LastCleanTS when pre-restart uncounted logs exist, got %+v", rec)
		}
	})

	t.Run("drop relative to prior micro-rebound blocks cursor advance", func(t *testing.T) {
		f := newQuotaValueFixture(t)
		const id, email = "week-drift", "weekdrift@example.org"
		saveTestAccount(t, f.accStore, id, email, model.TierPro, "")

		base := f.nowMS
		resetW := base/1000 + 6*86400
		saveAndCommit := func(ts int64, rem float64) {
			t.Helper()
			f.nowMS = ts
			snap := model.AccountQuotaSnapshot{
				AccountID: id, FetchedAt: ts, PaidTierID: "g1-pro-tier",
				Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{{
					ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: rem, ResetTimeEpochSeconds: &resetW,
				}}}},
			}
			_ = f.accStore.SaveQuotaSnapshot(id, snap)
			if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
				t.Fatal(err)
			}
		}

		saveAndCommit(base, 0.7439096)
		// 重启前微涨到 0.7510（< +0.02 不切段）。
		saveAndCommit(base+30_000, 0.7510123)

		f.nowMS = base + 60_000
		f.reloadQuotaReport(t)
		// 重启后相对 LatestFraction (0.7510) 回落到 0.7450（虽仍高于 LastCleanFraction 0.7439）。
		saveAndCommit(base+120_000, 0.7450123)

		key := quotaTrackKey(id, "gemini", model.QuotaWindowWeekly, "gemini-weekly")
		if rec := f.svc.Ledger.Snapshot().ActiveWindows[key]; rec == nil || rec.LastCleanTS != base {
			t.Fatalf("must not advance LastCleanTS when fraction dropped below prev LatestFraction, got %+v", rec)
		}
	})
}

func TestSharedQuotaPoolAccountsExcludedFromLocalAndCommunity(t *testing.T) {
	f := newQuotaValueFixture(t)
	saveTestAccount(t, f.accStore, "acc-shared-a", "shared-a@example.org", model.TierPro, "")
	saveTestAccount(t, f.accStore, "acc-shared-b", "shared-b@example.org", model.TierPro, "")
	saveTestAccount(t, f.accStore, "acc-solo", "solo@example.org", model.TierPro, "")

	now := f.nowMS
	reset5hSolo := now/1000 + 3*3600
	reset5hShared := now/1000 + 4*3600
	resetWkShared := now/1000 + 5*86400
	resetWkSolo := now/1000 + 6*86400

	// 1. 写入两条实时快照碰撞：shared-a 与 shared-b 在 gemini/weekly 上高精度余量与重置秒数精确一致（差 1s）。
	resetWkPeer := resetWkShared + 1
	_ = f.accStore.SaveQuotaSnapshot("acc-shared-a", model.AccountQuotaSnapshot{
		AccountID: "acc-shared-a", FetchedAt: now, PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{
			{ID: "gemini-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 1.0, ResetTimeEpochSeconds: &reset5hShared},
			{ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.97177464, ResetTimeEpochSeconds: &resetWkShared},
		}}},
	})
	_ = f.accStore.SaveQuotaSnapshot("acc-shared-b", model.AccountQuotaSnapshot{
		AccountID: "acc-shared-b", FetchedAt: now, PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{
			{ID: "gemini-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 1.0, ResetTimeEpochSeconds: &reset5hShared},
			{ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.97177464, ResetTimeEpochSeconds: &resetWkPeer},
		}}},
	})
	_ = f.accStore.SaveQuotaSnapshot("acc-solo", model.AccountQuotaSnapshot{
		AccountID: "acc-solo", FetchedAt: now, PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{
			{ID: "gemini-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.80123456, ResetTimeEpochSeconds: &reset5hSolo},
			{ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.74546164, ResetTimeEpochSeconds: &resetWkSolo},
		}}},
	})

	// 2. 注入历史已封存的被稀释 5h 样本（acc-shared-a，消耗 46.06%，仅计入本号 $4.55 -> 虚假满额 $9.88），
	// 以及独立账号 acc-solo 的正常活跃 5h 样本（消耗 20%，实耗 $6.00 -> 真实满额 $30.00）。
	soloKey := quotaTrackKey("acc-solo", "gemini", model.QuotaWindowFiveHour, "gemini-5h")
	sharedActiveKey := quotaTrackKey("acc-shared-a", "gemini", model.QuotaWindowWeekly, "gemini-weekly")
	if err := f.svc.Ledger.Update(func(l *quotaledger.QuotaCapacityLedgerFile) bool {
		l.SealedWindows = append(l.SealedWindows, quotaledger.QuotaCapacityWindowRecord{
			TrackKey:  quotaTrackKey("acc-shared-a", "gemini", model.QuotaWindowFiveHour, "gemini-5h"),
			AccountID: "acc-shared-a", Family: "gemini", Window: model.QuotaWindowFiveHour, BucketID: "gemini-5h",
			ResetEpochSec: reset5hShared - 18000, LastObservedTS: now - 3600_000, LastCleanTS: now - 3600_000,
			LastCleanFraction: 0.0089976, LatestFraction: 0.0089976, CleanDeltaFraction: 0.4605717,
			BaseTier: model.TierPro, PaidTierID: "g1-pro-tier", CapturedPlanTier: model.PlanTierPro,
			CapturedTierSource: model.PlanTierSourceInferred, ReqCount: 19, SealedAtMS: now - 3600_000,
			ModelBuckets: map[string]*quotaledger.QuotaModelContextBucket{
				"diluted": {ModelID: "gemini-3-pro", PricingKeys: []string{"google/gemini-3-pro"}, InputTokens: 2_275_000, ContextBucket: store.PricingContextBucketStd},
			},
		})
		l.ActiveWindows[soloKey] = &quotaledger.QuotaCapacityWindowRecord{
			TrackKey: soloKey, AccountID: "acc-solo", Family: "gemini", Window: model.QuotaWindowFiveHour, BucketID: "gemini-5h",
			ResetEpochSec: reset5hSolo, LastObservedTS: now, LastCleanTS: now,
			LastCleanFraction: 0.80123456, LatestFraction: 0.80123456, CleanDeltaFraction: 0.20,
			BaseTier: model.TierPro, PaidTierID: "g1-pro-tier", CapturedPlanTier: model.PlanTierPro,
			CapturedTierSource: model.PlanTierSourceInferred, ReqCount: 10,
			ModelBuckets: map[string]*quotaledger.QuotaModelContextBucket{
				"solo": {ModelID: "gemini-3-pro", PricingKeys: []string{"google/gemini-3-pro"}, InputTokens: 3_000_000, ContextBucket: store.PricingContextBucketStd},
			},
		}
		l.ActiveWindows[sharedActiveKey] = &quotaledger.QuotaCapacityWindowRecord{
			TrackKey: sharedActiveKey, AccountID: "acc-shared-a", Family: "gemini", Window: model.QuotaWindowWeekly, BucketID: "gemini-weekly",
			ResetEpochSec: resetWkShared, LastObservedTS: now - 10_000, LastCleanTS: now - 10_000,
			LastCleanFraction: 0.97177464, LatestFraction: 0.97177464, CleanDeltaFraction: 0.30,
			BaseTier: model.TierPro, PaidTierID: "g1-pro-tier", CapturedPlanTier: model.PlanTierPro,
			CapturedTierSource: model.PlanTierSourceInferred, ReqCount: 15,
			ModelBuckets: map[string]*quotaledger.QuotaModelContextBucket{
				"shared-wk": {ModelID: "gemini-3-pro", PricingKeys: []string{"google/gemini-3-pro"}, InputTokens: 1_500_000, ContextBucket: store.PricingContextBucketStd},
			},
		}
		return true
	}); err != nil {
		t.Fatal(err)
	}

	pro := f.quotaPro(t)
	if pro.FiveHour.Local.SampleWindowCount != 1 || math.Abs(pro.FiveHour.Local.EstimatedCostUSD-30.0) > 1e-4 {
		t.Fatalf("expected shared-pool diluted sample excluded leaving only solo $30, got %+v", pro.FiveHour.Local)
	}
	if pro.Weekly.Local.SampleWindowCount != 0 {
		t.Fatalf("expected shared-pool weekly active sample excluded, got %+v", pro.Weekly.Local)
	}
	for _, acc := range pro.Accounts {
		if acc.AccountID == "acc-shared-a" {
			if acc.CurrentWeekly == nil || acc.CurrentWeekly.ProjectedFullCostUSD != nil || acc.CurrentWeekly.Pending == nil || acc.CurrentWeekly.Pending.Reason != dirtyReasonSharedQuotaPool {
				t.Fatalf("expected shared-pool pending reason on acc-shared-a, got %+v", acc.CurrentWeekly)
			}
		}
	}

	// 3. 采集器在提交碰撞快照后应给活跃记录持久化打标，且随后封存时禁止进入社区上报队列。
	f.nowMS = now + 10_000
	_ = f.accStore.SaveQuotaSnapshot("acc-shared-a", model.AccountQuotaSnapshot{
		AccountID: "acc-shared-a", FetchedAt: f.nowMS, PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{
			{ID: "gemini-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 1.0, ResetTimeEpochSeconds: &reset5hShared},
			{ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.97177464, ResetTimeEpochSeconds: &resetWkShared},
		}}},
	})
	if err := f.svc.ProcessAccountQuotaCommit(t.Context(), "acc-shared-a"); err != nil {
		t.Fatal(err)
	}
	if rec := f.svc.Ledger.Snapshot().ActiveWindows[sharedActiveKey]; rec == nil || !hasSharedQuotaPoolReason(rec.DirtyReasons) {
		t.Fatalf("expected collector to tag shared_quota_pool on active record, got %+v", rec)
	}

	// 推进到下周重置封存：虽满足 clean=0.30 / req=15，但因带 shared_quota_pool 必须拒绝入队社区。
	nextWk := resetWkShared + 7*86400
	f.nowMS = (resetWkShared + 60) * 1000
	_ = f.accStore.SaveQuotaSnapshot("acc-shared-a", model.AccountQuotaSnapshot{
		AccountID: "acc-shared-a", FetchedAt: f.nowMS, PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{
			{ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 1.0, ResetTimeEpochSeconds: &nextWk},
		}}},
	})
	if err := f.svc.ProcessAccountQuotaCommit(t.Context(), "acc-shared-a"); err != nil {
		t.Fatal(err)
	}
	if f.svc.Ledger.PendingCommunityCount() != 0 {
		t.Fatalf("shared-pool sealed window must never enter community queue: %+v", f.svc.Ledger.Snapshot().PendingCommunitySamples)
	}
}

func TestSharedQuotaPoolIgnoresCoarseFractionsAndCatchesSealedCollisions(t *testing.T) {
	reset := int64(1799044062)
	// 粗精度百分比（0.80 / 0.855）即便 reset 完全相同也绝不能误判共享池。
	quotas := map[string]model.AccountQuotaSnapshot{
		"a": {AccountID: "a", Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{
			{ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.80, ResetTimeEpochSeconds: &reset},
			{ID: "gemini-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.855, ResetTimeEpochSeconds: &reset},
		}}}},
		"b": {AccountID: "b", Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{
			{ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.80, ResetTimeEpochSeconds: &reset},
			{ID: "gemini-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.855, ResetTimeEpochSeconds: &reset},
		}}}},
	}
	if shared := detectSharedPoolAccountsFromQuotas(quotas); len(shared) != 0 {
		t.Fatalf("coarse fractions must not trigger shared-pool detection: %+v", shared)
	}

	// 历史已封存记录即使实时快照已重置或账号已删除，只要同周期高精度余量撞车仍会被识别。
	sealed := []quotaledger.QuotaCapacityWindowRecord{
		{AccountID: "old-a", Family: "gemini", Window: model.QuotaWindowFiveHour, ResetEpochSec: reset, LatestFraction: 0.36396506, LastCleanFraction: 0.36396506},
		{AccountID: "old-b", Family: "gemini", Window: model.QuotaWindowFiveHour, ResetEpochSec: reset, LatestFraction: 0.36396506, LastCleanFraction: 0.36396506},
		{AccountID: "solo", Family: "gemini", Window: model.QuotaWindowFiveHour, ResetEpochSec: reset, LatestFraction: 0.51234567, LastCleanFraction: 0.51234567},
	}
	flagged := detectSharedPoolSealedIndices(sealed)
	if !flagged[0] || !flagged[1] || flagged[2] {
		t.Fatalf("unexpected sealed collision flags: %+v", flagged)
	}
}
