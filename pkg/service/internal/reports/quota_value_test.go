package reports

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/pricebook"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

const testPricingCatalogJSON = `{
	"anthropic": {
		"models": {
			"claude-sonnet-4-6": {
				"cost": {
					"input": 3.0,
					"output": 15.0,
					"cache_read": 0.3,
					"cache_write": 3.75,
					"context_over_200k": {
						"input": 6.0,
						"output": 22.5,
						"cache_read": 0.6,
						"cache_write": 7.5
					}
				}
			}
		}
	},
	"google": {
		"models": {
			"gemini-3-pro": {
				"cost": {
					"input": 2.0,
					"output": 12.0,
					"cache_read": 0.2,
					"context_over_200k": {
						"input": 4.0,
						"output": 18.0,
						"cache_read": 0.4
					}
				}
			}
		}
	}
}`

type quotaValueTestFixture struct {
	paths      *store.AppDataPaths
	cfgStore   *store.ConfigStore
	accStore   *store.AccountStore
	actStore   *store.ActivityStore
	pricing    *pricebook.Coordinator
	identities *store.OfficialIdentityRegistry
	proxySrv   *proxy.Server
	svc        *QuotaValueService
	nowMS      int64
	inFlight   map[string]bool
}

func newQuotaValueFixture(t *testing.T) *quotaValueTestFixture {
	t.Helper()
	paths := store.NewAppDataPaths(t.TempDir())
	if err := os.WriteFile(paths.PricingCatalogFile(), []byte(testPricingCatalogJSON), 0o600); err != nil {
		t.Fatalf("write pricing catalog: %v", err)
	}
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	identities := store.NewOfficialIdentityRegistry("")
	actStore, err := store.NewActivityStore(paths, identities)
	if err != nil {
		t.Fatalf("NewActivityStore: %v", err)
	}
	t.Cleanup(func() { actStore.Close() })

	catalog := store.NewPricingCatalog(paths, identities)
	pb := &pricebook.Coordinator{
		Catalog:    catalog,
		Config:     cfgStore,
		Paths:      paths,
		Identities: identities,
	}
	if _, err := pb.Reload(); err != nil {
		t.Fatalf("pricebook Reload: %v", err)
	}
	proxySrv := proxy.NewServer(cfgStore, accStore, actStore, nil, catalog, nil)
	t.Cleanup(func() { _ = proxySrv.Stop() })

	f := &quotaValueTestFixture{
		paths:      paths,
		cfgStore:   cfgStore,
		accStore:   accStore,
		actStore:   actStore,
		pricing:    pb,
		identities: identities,
		proxySrv:   proxySrv,
		nowMS:      1_760_000_000_000,
		inFlight:   make(map[string]bool),
	}
	var tasks lifecycle.Group
	f.svc = NewQuotaValueService(QuotaValueDeps{
		Accounts:           accStore,
		Activity:           actStore,
		Config:             cfgStore,
		Prices:             pb,
		Proxy:              proxySrv,
		Identities:         identities,
		Paths:              paths,
		Tasks:              &tasks,
		AppVersion:         "0.18.0",
		settleDelay:        time.Millisecond,
		processStartedAtMS: f.nowMS - 3_600_000,
		nowFunc:            func() time.Time { return time.UnixMilli(f.nowMS) },
		APIBaseURL:         func() string { return "" },
	})
	f.svc.hasInFlightOverride = func(accountID, _ string) bool {
		return f.inFlight[accountID]
	}
	return f
}

func (f *quotaValueTestFixture) insertOfficialLog(t *testing.T, id, accID, email, modelID string, tsMS, durMS, inTok, outTok, cacheRead int64) {
	t.Helper()
	total := inTok + outTok + cacheRead
	_, err := f.actStore.DB().Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, reasoning_tokens, total_tokens,
			model_id, is_official_passthrough, routed_account_id, host_account_email, extra_metadata_json
		) VALUES (?, ?, 'POST', '/v1/generateContent', 200, ?, ?, ?, ?, 0, 0, ?, ?, 1, ?, ?, '{"usage_complete":true}')`,
		id, tsMS, durMS, inTok, outTok, cacheRead, total, modelID, accID, email,
	)
	if err != nil {
		t.Fatalf("insertOfficialLog %s: %v", id, err)
	}
}

func saveTestAccount(t *testing.T, accStore *store.AccountStore, id, email string, tier model.AccountTier, ultra model.UltraTier) {
	t.Helper()
	err := accStore.SaveAccount(model.AccountInfo{
		ID:        id,
		Status:    model.AccountStatusActive,
		UltraTier: ultra,
		Profile:   model.AccountProfile{Email: email, Tier: tier},
		Tokens:    model.OAuthTokens{AccessToken: "tok-" + id, ExpiryTimestamp: time.Now().Add(time.Hour).Unix()},
	})
	if err != nil {
		t.Fatalf("SaveAccount %s: %v", id, err)
	}
}

func TestMultiBucketIsolationDoesNotCrossSubtract(t *testing.T) {
	f := newQuotaValueFixture(t)
	saveTestAccount(t, f.accStore, "acc-multi", "multi@example.com", model.TierPro, "")

	resetMain := (f.nowMS + weeklyWindowMS) / 1000
	resetArgon := resetMain - 3600

	snap1 := model.AccountQuotaSnapshot{
		AccountID:  "acc-multi",
		Email:      "multi@example.com",
		FetchedAt:  f.nowMS,
		PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{
			Family: "gemini",
			Buckets: []model.ModelQuotaInfo{
				{ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 1.0, ResetTimeEpochSeconds: &resetMain},
				{ID: "gemini-argon-wtu-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 1.0, ResetTimeEpochSeconds: &resetArgon},
			},
		}},
	}
	_ = f.accStore.SaveQuotaSnapshot("acc-multi", snap1)
	_ = f.svc.ProcessAccountQuotaCommit(context.Background(), "acc-multi")

	for i := 0; i < 3; i++ {
		f.insertOfficialLog(t, fmt.Sprintf("gem-%d", i), "acc-multi", "multi@example.com", "gemini-3-pro", f.nowMS+int64(i+1)*1000, 1000, 100_000, 20_000, 0)
	}
	f.nowMS += 60_000
	snap2 := snap1
	snap2.FetchedAt = f.nowMS
	snap2.Groups = []model.QuotaGroup{{
		Family: "gemini",
		Buckets: []model.ModelQuotaInfo{
			{ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.80, ResetTimeEpochSeconds: &resetMain},
			{ID: "gemini-argon-wtu-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.20, ResetTimeEpochSeconds: &resetArgon},
		},
	}}
	_ = f.accStore.SaveQuotaSnapshot("acc-multi", snap2)
	_ = f.svc.ProcessAccountQuotaCommit(context.Background(), "acc-multi")

	ledger := f.svc.Ledger.Snapshot()
	mainRec := ledger.ActiveWindows[quotaTrackKey("acc-multi", "gemini", model.QuotaWindowWeekly, "gemini-weekly")]
	argonRec := ledger.ActiveWindows[quotaTrackKey("acc-multi", "gemini", model.QuotaWindowWeekly, "gemini-argon-wtu-weekly")]
	if mainRec == nil || argonRec == nil {
		t.Fatalf("expected isolated active tracks for both buckets, got %+v", ledger.ActiveWindows)
	}
	if math.Abs(mainRec.CleanDeltaFraction-0.20) > 1e-6 {
		t.Fatalf("main bucket CleanDeltaFraction = %.4f, want 0.20 (must not subtract argon bucket)", mainRec.CleanDeltaFraction)
	}
	if mainRec.IsSpecialSubBucket || !argonRec.IsSpecialSubBucket {
		t.Fatalf("unexpected special sub-bucket flags: main=%v argon=%v", mainRec.IsSpecialSubBucket, argonRec.IsSpecialSubBucket)
	}
}

func TestCleanCutLongRequestCompletionAndExternalDirtyIsolation(t *testing.T) {
	f := newQuotaValueFixture(t)
	saveTestAccount(t, f.accStore, "acc-clean", "clean@example.com", model.TierPro, "")

	t0 := f.nowMS
	resetSec := (t0 + fiveHourWindowMS) / 1000
	standby := model.AccountQuotaSnapshot{
		AccountID:  "acc-clean",
		Email:      "clean@example.com",
		FetchedAt:  t0,
		PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{
			Family:  "claude",
			Buckets: []model.ModelQuotaInfo{{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 1.0}},
		}},
	}
	_ = f.accStore.SaveQuotaSnapshot("acc-clean", standby)
	_ = f.svc.ProcessAccountQuotaCommit(context.Background(), "acc-clean")

	// 窗口开始前已完结的旧请求（不可误捞）+ 跨刷新的 3 分钟长流式请求（t0+10s 开始，t0+190s 完成）。
	f.insertOfficialLog(t, "old-win-req", "acc-clean", "clean@example.com", "claude-sonnet-4-6", t0-120_000, 10_000, 50_000, 10_000, 0)
	f.insertOfficialLog(t, "long-req-1", "acc-clean", "clean@example.com", "claude-sonnet-4-6", t0+10_000, 180_000, 100_000, 20_000, 0)
	f.inFlight["acc-clean"] = true

	f.nowMS = t0 + 60_000
	midSnap := standby
	midSnap.FetchedAt = f.nowMS
	midSnap.Groups = []model.QuotaGroup{{
		Family:  "claude",
		Buckets: []model.ModelQuotaInfo{{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.90, ResetTimeEpochSeconds: &resetSec}},
	}}
	_ = f.accStore.SaveQuotaSnapshot("acc-clean", midSnap)
	_ = f.svc.ProcessAccountQuotaCommit(context.Background(), "acc-clean")

	key := quotaTrackKey("acc-clean", "claude", model.QuotaWindowFiveHour, "claude-5h")
	if rec := f.svc.Ledger.Snapshot().ActiveWindows[key]; rec.CleanDeltaFraction != 0 {
		t.Fatalf("expected CleanDeltaFraction=0 while in-flight, got %.4f", rec.CleanDeltaFraction)
	}

	// 长请求在 t0+190s 结束，t0+200s Clean Cut 到达（扣减 25%）。
	f.inFlight["acc-clean"] = false
	f.nowMS = t0 + 200_000
	cut1 := midSnap
	cut1.FetchedAt = f.nowMS
	cut1.Groups = []model.QuotaGroup{{
		Family:  "claude",
		Buckets: []model.ModelQuotaInfo{{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.75, ResetTimeEpochSeconds: &resetSec}},
	}}
	_ = f.accStore.SaveQuotaSnapshot("acc-clean", cut1)
	_ = f.svc.ProcessAccountQuotaCommit(context.Background(), "acc-clean")

	// 外部手机偷跑 20%（本机 0 新请求）。
	f.nowMS = t0 + 500_000
	dirtySnap := cut1
	dirtySnap.FetchedAt = f.nowMS
	dirtySnap.Groups = []model.QuotaGroup{{
		Family:  "claude",
		Buckets: []model.ModelQuotaInfo{{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.55, ResetTimeEpochSeconds: &resetSec}},
	}}
	_ = f.accStore.SaveQuotaSnapshot("acc-clean", dirtySnap)
	_ = f.svc.ProcessAccountQuotaCommit(context.Background(), "acc-clean")

	// 后半段本地正常消耗 30%（2 条请求）。
	f.insertOfficialLog(t, "clean-req-2", "acc-clean", "clean@example.com", "claude-sonnet-4-6", t0+510_000, 5_000, 100_000, 20_000, 0)
	f.insertOfficialLog(t, "clean-req-3", "acc-clean", "clean@example.com", "claude-sonnet-4-6", t0+520_000, 5_000, 100_000, 20_000, 0)
	f.nowMS = t0 + 560_000
	cut2 := dirtySnap
	cut2.FetchedAt = f.nowMS
	cut2.Groups = []model.QuotaGroup{{
		Family:  "claude",
		Buckets: []model.ModelQuotaInfo{{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.25, ResetTimeEpochSeconds: &resetSec}},
	}}
	_ = f.accStore.SaveQuotaSnapshot("acc-clean", cut2)
	_ = f.svc.ProcessAccountQuotaCommit(context.Background(), "acc-clean")

	rec := f.svc.Ledger.Snapshot().ActiveWindows[key]
	if !rec.HasCleanOrigin || rec.ReqCount != 3 {
		t.Fatalf("expected HasCleanOrigin=true and ReqCount=3 (excluding old-win-req), got %+v", rec)
	}
	if math.Abs(rec.CleanDeltaFraction-0.55) > 1e-6 || math.Abs(rec.DirtyDeltaFraction-0.20) > 1e-6 {
		t.Fatalf("expected clean=0.55 dirty=0.20, got clean=%.4f dirty=%.4f reasons=%v",
			rec.CleanDeltaFraction, rec.DirtyDeltaFraction, rec.DirtyReasons)
	}
	if rec.CountedLogIDs["old-win-req"] || !rec.CountedLogIDs["long-req-1"] {
		t.Fatalf("unexpected counted log IDs: %+v", rec.CountedLogIDs)
	}
}

func TestCommunityUploadGatesAmbiguousUltraAndStandardPricingIsolation(t *testing.T) {
	f := newQuotaValueFixture(t)
	saveTestAccount(t, f.accStore, "acc-ambig", "ambig@example.com", model.TierUltra, "")
	saveTestAccount(t, f.accStore, "acc-manual", "manual@example.com", model.TierUltra, model.UltraTier20x)

	// 用户把 claude-sonnet-4-6 覆写为免费 $0，社区样本必须按标准公共目录重算（不受用户覆盖影响）。
	zero := 0.0
	if err := f.cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.PricingOverrides = map[string]model.ModelPricingOverride{
			"claude-sonnet-4-6": {Mode: "custom", Input: &zero, Output: &zero, CacheRead: &zero, CacheWrite: &zero},
		}
		return nil
	}); err != nil {
		t.Fatalf("cfgStore.Update: %v", err)
	}
	if _, err := f.pricing.Reload(); err != nil {
		t.Fatalf("pricing.Reload: %v", err)
	}

	runCompleteCycle := func(accID, email string) {
		t0 := f.nowMS
		reset1 := (t0 + fiveHourWindowMS) / 1000
		snapFull := model.AccountQuotaSnapshot{
			AccountID:    accID,
			Email:        email,
			FetchedAt:    t0,
			PaidTierID:   "g1-ultra-tier",
			PaidTierName: "Google AI Ultra",
			Groups: []model.QuotaGroup{{
				Family:  "claude",
				Buckets: []model.ModelQuotaInfo{{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 1.0}},
			}},
		}
		_ = f.accStore.SaveQuotaSnapshot(accID, snapFull)
		_ = f.svc.ProcessAccountQuotaCommit(context.Background(), accID)

		// 50 条各 10k 输入的普通请求（聚合总输入 500k > 200k）：std 桶重算绝不能误触发 >200k 翻倍。
		for i := 0; i < 50; i++ {
			f.insertOfficialLog(t, fmt.Sprintf("%s-req-%d", accID, i), accID, email, "claude-sonnet-4-6", t0+int64(i+1)*1000, 500, 10_000, 2_000, 0)
		}
		f.nowMS = t0 + 100_000
		snapBurn := snapFull
		snapBurn.FetchedAt = f.nowMS
		snapBurn.Groups = []model.QuotaGroup{{
			Family:  "claude",
			Buckets: []model.ModelQuotaInfo{{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.50, ResetTimeEpochSeconds: &reset1}},
		}}
		_ = f.accStore.SaveQuotaSnapshot(accID, snapBurn)
		_ = f.svc.ProcessAccountQuotaCommit(context.Background(), accID)

		// 重置切窗封存旧窗口。
		f.nowMS = t0 + fiveHourWindowMS + 60_000
		reset2 := reset1 + fiveHourWindowMS/1000
		snapReset := snapBurn
		snapReset.FetchedAt = f.nowMS
		snapReset.Groups = []model.QuotaGroup{{
			Family:  "claude",
			Buckets: []model.ModelQuotaInfo{{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 1.0, ResetTimeEpochSeconds: &reset2}},
		}}
		_ = f.accStore.SaveQuotaSnapshot(accID, snapReset)
		_ = f.svc.ProcessAccountQuotaCommit(context.Background(), accID)
	}

	runCompleteCycle("acc-ambig", "ambig@example.com")
	runCompleteCycle("acc-manual", "manual@example.com")

	pending := f.svc.Ledger.Snapshot().PendingCommunitySamples
	if len(pending) != 1 {
		t.Fatalf("expected exactly 1 pending sample (ambiguous ultra blocked, manual ultra allowed), got %d: %+v", len(pending), pending)
	}
	sp := pending[0]
	if sp.PlanTier != model.PlanTierUltra20x || sp.TierSource != model.PlanTierSourceManual {
		t.Fatalf("unexpected sample tier/source: %+v", sp)
	}
	// 50 * (10k * $3/M + 2k * $15/M) = 50 * ($0.03 + $0.03) = $3.00；消耗 0.50 -> 满额 $6.00。
	// 若错用用户 $0 覆盖价会是 0（被拦截），若错用聚合 500k 触发 >200k 阶梯会是 $10.50。
	if math.Abs(sp.FullCostUSD-6.0) > 1e-4 {
		t.Fatalf("community FullCostUSD = %.4f, want 6.0000 (standard rate, no >200k doubling)", sp.FullCostUSD)
	}
}

func TestEstimatorWeightedMedianOutliersTierThresholdsUltraRemapAndFreeFiveHour(t *testing.T) {
	f := newQuotaValueFixture(t)
	saveTestAccount(t, f.accStore, "acc-pro", "pro@example.com", model.TierPro, "")
	saveTestAccount(t, f.accStore, "acc-ultra", "ultra@example.com", model.TierUltra, model.UltraTier20x)
	saveTestAccount(t, f.accStore, "acc-free", "free@example.com", model.TierFree, "")

	resetSec := (f.nowMS + weeklyWindowMS) / 1000
	_ = f.accStore.SaveQuotaSnapshot("acc-ultra", model.AccountQuotaSnapshot{
		AccountID:  "acc-ultra",
		Email:      "ultra@example.com",
		FetchedAt:  f.nowMS,
		PaidTierID: "g1-ultra-tier",
		Groups: []model.QuotaGroup{{
			Family:  "claude",
			Buckets: []model.ModelQuotaInfo{{ID: "claude-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.94, ResetTimeEpochSeconds: &resetSec}},
		}},
	})
	// Free 账号仅观测到 weekly 桶，从未有 5h 桶。
	_ = f.accStore.SaveQuotaSnapshot("acc-free", model.AccountQuotaSnapshot{
		AccountID:     "acc-free",
		Email:         "free@example.com",
		FetchedAt:     f.nowMS,
		CurrentTierID: "free-tier",
		Groups: []model.QuotaGroup{{
			Family:  "gemini",
			Buckets: []model.ModelQuotaInfo{{ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.80, ResetTimeEpochSeconds: &resetSec}},
		}},
	})

	makeSealed := func(accID, fam, win string, baseTier model.AccountTier, paidID, capturedTier string, cleanDelta float64, highPrec bool, reqs int, inputTok int64) quotaledger.QuotaCapacityWindowRecord {
		return quotaledger.QuotaCapacityWindowRecord{
			AccountID:               accID,
			Family:                  fam,
			Window:                  win,
			BucketID:                fam + "-" + win,
			HasCleanOrigin:          true,
			CleanDeltaFraction:      cleanDelta,
			IsHighPrecisionFraction: highPrec,
			BaseTier:                baseTier,
			PaidTierID:              paidID,
			CapturedPlanTier:        capturedTier,
			CapturedTierSource:      model.PlanTierSourceInferred,
			ReqCount:                reqs,
			SealedAtMS:              f.nowMS - 3_600_000,
			ModelBuckets: map[string]*quotaledger.QuotaModelContextBucket{
				"claude-sonnet-4-6|std": {
					ModelID:       "claude-sonnet-4-6",
					ContextBucket: store.PricingContextBucketStd,
					PricingKeys:   []string{"claude-sonnet-4-6", "anthropic/claude-sonnet-4-6"},
					ReqCount:      reqs,
					InputTokens:   inputTok,
				},
			},
		}
	}

	// 5 个 PRO 5h 样本：4 个正常（满额约 $10），1 个极端低谷离群（满额 $1，应被 N>=5 低侧过滤剔除）。
	// 1 个 ULTRA 高精度 6% weekly 样本（原采集时归为 ULTRA_5X，但同 paid_tier_id 且用户手动改 20x -> 应动态重映射至 ULTRA_20X！）。
	// 1 个 ULTRA 整数步长 6% weekly 样本（非高精度 -> 不满足 >= 10% 门槛，被拒）。
	_ = f.svc.Ledger.Update(func(l *quotaledger.QuotaCapacityLedgerFile) bool {
		l.SealedWindows = []quotaledger.QuotaCapacityWindowRecord{
			makeSealed("acc-pro", "claude", model.QuotaWindowFiveHour, model.TierPro, "g1-pro-tier", model.PlanTierPro, 0.50, false, 10, 1_666_667),        // $5/0.5 = $10
			makeSealed("acc-pro", "claude", model.QuotaWindowFiveHour, model.TierPro, "g1-pro-tier", model.PlanTierPro, 0.50, false, 10, 1_666_667),        // $10
			makeSealed("acc-pro", "claude", model.QuotaWindowFiveHour, model.TierPro, "g1-pro-tier", model.PlanTierPro, 0.50, false, 10, 1_666_667),        // $10
			makeSealed("acc-pro", "claude", model.QuotaWindowFiveHour, model.TierPro, "g1-pro-tier", model.PlanTierPro, 0.50, false, 10, 1_666_667),        // $10
			makeSealed("acc-pro", "claude", model.QuotaWindowFiveHour, model.TierPro, "g1-pro-tier", model.PlanTierPro, 0.50, false, 10, 166_667),          // $0.5/0.5 = $1 outlier
			makeSealed("acc-ultra", "claude", model.QuotaWindowWeekly, model.TierUltra, "g1-ultra-tier", model.PlanTierUltra5x, 0.06, true, 6, 1_000_000),  // $3/0.06 = $50 -> remaps to ULTRA_20X
			makeSealed("acc-ultra", "claude", model.QuotaWindowWeekly, model.TierUltra, "g1-ultra-tier", model.PlanTierUltra5x, 0.06, false, 6, 1_000_000), // 离散 6% 被拒
		}
		return true
	})

	report, err := f.svc.BuildReport(context.Background(), false)
	if err != nil {
		t.Fatalf("BuildReport: %v", err)
	}
	if len(report.Families) != 2 || report.Families[0].Family != "gemini" || report.Families[1].Family != "claude" {
		t.Fatalf("expected families ordered [gemini, claude], got %+v", report.Families)
	}
	if report.CommunityMeta.MinContributors != 1 {
		t.Fatalf("default CommunityMeta.MinContributors = %d, want 1", report.CommunityMeta.MinContributors)
	}
	if !report.CommunityMeta.ShareEnabled {
		t.Fatal("default CommunityMeta.ShareEnabled = false, want true")
	}

	var proClaude, ultra20Claude, freeGemini *model.QuotaTierValueEstimate
	for i := range report.Families {
		fam := &report.Families[i]
		for j := range fam.Tiers {
			tier := &fam.Tiers[j]
			if fam.Family == "claude" && tier.TierKey == model.PlanTierPro {
				proClaude = tier
			}
			if fam.Family == "claude" && tier.TierKey == model.PlanTierUltra20x {
				ultra20Claude = tier
			}
			if fam.Family == "gemini" && tier.TierKey == model.PlanTierFree {
				freeGemini = tier
			}
		}
	}
	if proClaude == nil || proClaude.FiveHour.Local == nil {
		t.Fatal("missing PRO claude 5h estimate")
	}
	if proClaude.FiveHour.Local.SampleWindowCount != 4 || math.Abs(proClaude.FiveHour.Local.EstimatedCostUSD-10.0) > 0.05 {
		t.Fatalf("expected 4 kept PRO samples at ~$10 after outlier filter, got %+v", proClaude.FiveHour.Local)
	}
	if len(proClaude.FiveHour.Local.Samples) != 4 {
		t.Fatalf("expected 4 non-outlier PRO samples in evidence list, got %+v", proClaude.FiveHour.Local.Samples)
	}
	for i, sp := range proClaude.FiveHour.Local.Samples {
		if sp.AccountID != "acc-pro" || sp.Email != "pro@example.com" || sp.Source != "sealed" ||
			math.Abs(sp.ConsumedPercent-50.0) > 1e-4 || math.Abs(sp.ObservedCostUSD-5.0) > 0.02 ||
			sp.ObservedTokens != 1_666_667 || math.Abs(sp.ProjectedFullCostUSD-10.0) > 0.05 ||
			math.Abs(sp.ProjectedFullTokens-3_333_334) > 2 || sp.RequestCount != 10 || sp.ObservedAtMs != f.nowMS-3_600_000 {
			t.Fatalf("unexpected PRO sealed sample[%d]: %+v", i, sp)
		}
	}
	if ultra20Claude == nil || ultra20Claude.Weekly.Local == nil || ultra20Claude.Weekly.Local.SampleWindowCount != 1 {
		t.Fatalf("expected 1 remapped high-precision ULTRA_20X weekly sample, got %+v", ultra20Claude)
	}
	if math.Abs(ultra20Claude.Weekly.Local.EstimatedCostUSD-50.0) > 0.05 || ultra20Claude.Weekly.Local.Confidence != "low" {
		t.Fatalf("unexpected ULTRA_20X weekly estimate: %+v", ultra20Claude.Weekly.Local)
	}
	if len(ultra20Claude.Weekly.Local.Samples) != 1 {
		t.Fatalf("expected 1 ULTRA_20X weekly evidence sample, got %+v", ultra20Claude.Weekly.Local.Samples)
	}
	uSp := ultra20Claude.Weekly.Local.Samples[0]
	if uSp.AccountID != "acc-ultra" || uSp.Email != "ultra@example.com" || uSp.Source != "sealed" ||
		math.Abs(uSp.ConsumedPercent-6.0) > 1e-4 || math.Abs(uSp.ObservedCostUSD-3.0) > 0.02 ||
		uSp.ObservedTokens != 1_000_000 || math.Abs(uSp.ProjectedFullCostUSD-50.0) > 0.05 ||
		math.Abs(uSp.ProjectedFullTokens-1_000_000.0/0.06) > 2 || uSp.RequestCount != 6 {
		t.Fatalf("unexpected ULTRA_20X sealed sample: %+v", uSp)
	}
	if freeGemini == nil || freeGemini.FiveHourSupported {
		t.Fatalf("expected FREE gemini without any 5h bucket to set FiveHourSupported=false, got %+v", freeGemini)
	}

	// 动态观测到 Free 5h 桶后，FiveHourSupported 自动变为 true（绝不硬编码 FREE 无 5h）。
	_ = f.accStore.SaveQuotaSnapshot("acc-free", model.AccountQuotaSnapshot{
		AccountID:     "acc-free",
		Email:         "free@example.com",
		FetchedAt:     f.nowMS,
		CurrentTierID: "free-tier",
		Groups: []model.QuotaGroup{{
			Family: "gemini",
			Buckets: []model.ModelQuotaInfo{
				{ID: "gemini-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.90, ResetTimeEpochSeconds: &resetSec},
				{ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.80, ResetTimeEpochSeconds: &resetSec},
			},
		}},
	})
	report2, _ := f.svc.BuildReport(context.Background(), false)
	for _, fam := range report2.Families {
		if fam.Family == "gemini" {
			for _, tier := range fam.Tiers {
				if tier.TierKey == model.PlanTierFree && !tier.FiveHourSupported {
					t.Fatal("expected FREE gemini with observed 5h bucket to dynamically enable FiveHourSupported=true")
				}
			}
		}
	}
}

func TestShareToggleDisablesUploadsWhileAllowingReadOnlySummaryAndETag304(t *testing.T) {
	f := newQuotaValueFixture(t)

	var postCalls atomic.Int32
	var getCalls atomic.Int32
	var notModifiedHits atomic.Int32
	var serverFailing atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if serverFailing.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		switch r.URL.Path {
		case "/api/v1/quota-benchmarks/samples":
			postCalls.Add(1)
			var payload communitySampleUploadRequest
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if payload.SchemaVersion != 1 || len(payload.Samples) == 0 {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true,"accepted":1,"duplicates":0,"rejected":0}`))
		case "/api/v1/quota-benchmarks/summary":
			getCalls.Add(1)
			const etag = `"qbench-v1"`
			if r.Header.Get("If-None-Match") == etag {
				notModifiedHits.Add(1)
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("ETag", etag)
			_, _ = w.Write([]byte(`{
				"schema_version": 1,
				"generated_at": 1760000000,
				"window_days": 60,
				"min_contributors": 1,
				"buckets": [
					{
						"plan_tier": "PRO",
						"family": "gemini",
						"window_type": "5h",
						"status": "ready",
						"contributor_count": 1,
						"sample_count": 1,
						"cost_usd": {"p25": 19.0, "p50": 19.0, "p75": 19.0},
						"total_tokens": {"p25": 5000000, "p50": 5000000, "p75": 5000000}
					},
					{
						"plan_tier": "PRO",
						"family": "claude",
						"window_type": "5h",
						"status": "ready",
						"contributor_count": 12,
						"sample_count": 48,
						"cost_usd": {"p25": 4.0, "p50": 5.5, "p75": 7.0},
						"total_tokens": {"p25": 10000000, "p50": 14000000, "p75": 18000000},
						"token_ratio": {"input": 0.15, "output": 0.05, "cache_read": 0.80, "cache_write": 0, "reasoning": 0},
						"median_cache_hit_ratio": 0.84,
						"top_models": [{"model_id": "claude-sonnet-4-6", "share": 0.7}]
					}
				]
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	f.svc.APIBaseURL = func() string { return srv.URL }
	f.svc.HTTPTransport = srv.Client().Transport

	// 1. 先塞一条待发样本并关闭开关 -> 必须立刻清空队列且零 POST 请求。
	_ = f.svc.Ledger.Update(func(l *quotaledger.QuotaCapacityLedgerFile) bool {
		l.PendingCommunitySamples = []quotaledger.QuotaCommunityUploadSample{{
			SampleHash:         "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			PlanTier:           model.PlanTierPro,
			TierSource:         model.PlanTierSourceInferred,
			Family:             "claude",
			WindowType:         model.QuotaWindowFiveHour,
			WindowDay:          "2026-12-24",
			CleanDeltaFraction: 0.5,
			CleanRatio:         1.0,
			RequestCount:       10,
			FullCostUSD:        5.0,
			FullTotalTokens:    1_000_000,
			EnqueuedAtMS:       f.nowMS,
		}}
		return true
	})
	disabled := false
	_ = f.cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.CommunityQuotaBenchmarkShareEnabled = &disabled
		return nil
	})
	f.svc.OnShareConfigChanged(false)
	if f.svc.Ledger.PendingCommunityCount() != 0 {
		t.Fatal("disabling share should clear pending community samples immediately")
	}
	if err := f.svc.FlushPendingCommunitySamples(context.Background()); err != nil {
		t.Fatalf("FlushPendingCommunitySamples when disabled: %v", err)
	}
	if postCalls.Load() != 0 {
		t.Fatalf("expected 0 POST calls when share disabled, got %d", postCalls.Load())
	}

	// 2. 关闭开关时仍允许只读拉取社区汇总，且二次手动拉取命中 ETag 304。
	if err := f.svc.FetchCommunitySummary(context.Background(), true); err != nil {
		t.Fatalf("first FetchCommunitySummary: %v", err)
	}
	if err := f.svc.FetchCommunitySummary(context.Background(), true); err != nil {
		t.Fatalf("second FetchCommunitySummary: %v", err)
	}
	if getCalls.Load() != 2 || notModifiedHits.Load() != 1 {
		t.Fatalf("expected 2 GETs and 1 304 hit, got gets=%d 304=%d", getCalls.Load(), notModifiedHits.Load())
	}

	// 3. 服务端故障时离线回退保留本地缓存并标注 OfflineFallback=true。
	serverFailing.Store(true)
	_ = f.svc.FetchCommunitySummary(context.Background(), true)
	report, err := f.svc.BuildReport(context.Background(), false)
	if err != nil {
		t.Fatalf("BuildReport offline: %v", err)
	}
	if !report.CommunityMeta.Available || !report.CommunityMeta.OfflineFallback || report.CommunityMeta.ShareEnabled || report.CommunityMeta.MinContributors != 1 {
		t.Fatalf("unexpected offline community meta: %+v", report.CommunityMeta)
	}
	var proComm, geminiSingleComm *model.QuotaCommunityWindowEstimate
	for _, fam := range report.Families {
		for _, tier := range fam.Tiers {
			if fam.Family == "claude" && tier.TierKey == model.PlanTierPro {
				proComm = tier.FiveHour.Community
			}
			if fam.Family == "gemini" && tier.TierKey == model.PlanTierPro {
				geminiSingleComm = tier.FiveHour.Community
			}
		}
	}
	if proComm == nil || proComm.Status != "ready" || proComm.CostUSDP50 == nil || *proComm.CostUSDP50 != 5.5 {
		t.Fatalf("expected cached PRO claude 5h community estimate=5.5, got %+v", proComm)
	}
	if geminiSingleComm == nil || geminiSingleComm.Status != "ready" || geminiSingleComm.ContributorCount != 1 || geminiSingleComm.CostUSDP50 == nil || *geminiSingleComm.CostUSDP50 != 19.0 {
		t.Fatalf("expected 1-contributor PRO gemini 5h community bucket to be ready without client gate, got %+v", geminiSingleComm)
	}

	// 4. 重新开启开关并恢复服务端 -> 成功 POST 上报并清空队列。
	serverFailing.Store(false)
	enabled := true
	_ = f.cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.CommunityQuotaBenchmarkShareEnabled = &enabled
		return nil
	})
	_ = f.svc.Ledger.Update(func(l *quotaledger.QuotaCapacityLedgerFile) bool {
		l.PendingCommunitySamples = []quotaledger.QuotaCommunityUploadSample{{
			SampleHash:         "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789",
			PlanTier:           model.PlanTierPro,
			TierSource:         model.PlanTierSourceInferred,
			Family:             "claude",
			WindowType:         model.QuotaWindowFiveHour,
			WindowDay:          "2026-12-24",
			CleanDeltaFraction: 0.5,
			CleanRatio:         1.0,
			RequestCount:       10,
			FullCostUSD:        5.0,
			FullTotalTokens:    1_000_000,
			EnqueuedAtMS:       f.nowMS,
		}}
		return true
	})
	if err := f.svc.FlushPendingCommunitySamples(context.Background()); err != nil {
		t.Fatalf("FlushPendingCommunitySamples when enabled: %v", err)
	}
	if postCalls.Load() != 1 || f.svc.Ledger.PendingCommunityCount() != 0 {
		t.Fatalf("expected 1 POST and 0 remaining pending, got posts=%d pending=%d", postCalls.Load(), f.svc.Ledger.PendingCommunityCount())
	}
}
