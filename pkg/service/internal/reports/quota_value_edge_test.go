package reports

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

func TestDiscreteStepFlatRefreshesDoNotDropAccumulatedLogs(t *testing.T) {
	f := newQuotaValueFixture(t)
	saveTestAccount(t, f.accStore, "acc-step", "step@example.com", model.TierPro, "")

	t0 := f.nowMS
	resetSec := (t0 + fiveHourWindowMS) / 1000
	baseSnap := model.AccountQuotaSnapshot{
		AccountID:  "acc-step",
		Email:      "step@example.com",
		FetchedAt:  t0,
		PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{
			Family:  "claude",
			Buckets: []model.ModelQuotaInfo{{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 1.0, ResetTimeEpochSeconds: &resetSec}},
		}},
	}
	_ = f.accStore.SaveQuotaSnapshot("acc-step", baseSnap)
	_ = f.svc.ProcessAccountQuotaCommit(context.Background(), "acc-step")

	// t0+1m 发起一批请求，但离散步长未跌破 100%，随后连续 15 分钟内多次刷新余量保持 1.0。
	f.insertOfficialLog(t, "early-step-req-1", "acc-step", "step@example.com", "claude-sonnet-4-6", t0+60_000, 2_000, 100_000, 20_000, 0)
	f.insertOfficialLog(t, "early-step-req-2", "acc-step", "step@example.com", "claude-sonnet-4-6", t0+120_000, 2_000, 100_000, 20_000, 0)

	for min := int64(2); min <= 15; min += 2 {
		f.nowMS = t0 + min*60_000
		flat := baseSnap
		flat.FetchedAt = f.nowMS
		_ = f.accStore.SaveQuotaSnapshot("acc-step", flat)
		_ = f.svc.ProcessAccountQuotaCommit(context.Background(), "acc-step")
	}

	// 第 16 分钟离散步长终于从 1.00 跳变到 0.80：必须完整归集第 1~2 分钟的 2 条早期请求，不得误标外部偷跑！
	f.nowMS = t0 + 16*60_000
	dropSnap := baseSnap
	dropSnap.FetchedAt = f.nowMS
	dropSnap.Groups = []model.QuotaGroup{{
		Family:  "claude",
		Buckets: []model.ModelQuotaInfo{{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.80, ResetTimeEpochSeconds: &resetSec}},
	}}
	_ = f.accStore.SaveQuotaSnapshot("acc-step", dropSnap)
	_ = f.svc.ProcessAccountQuotaCommit(context.Background(), "acc-step")

	key := quotaTrackKey("acc-step", "claude", model.QuotaWindowFiveHour, "claude-5h")
	rec := f.svc.Ledger.Snapshot().ActiveWindows[key]
	if rec == nil || rec.ReqCount != 2 || math.Abs(rec.CleanDeltaFraction-0.20) > 1e-6 || rec.DirtyDeltaFraction != 0 {
		t.Fatalf("expected 2 accumulated logs and clean=0.20 dirty=0 after flat refreshes, got %+v", rec)
	}
}

func TestRetryAfter429CooldownAndRecovery(t *testing.T) {
	f := newQuotaValueFixture(t)
	var postCalls atomic.Int32
	var getCalls atomic.Int32
	var force429 atomic.Bool
	force429.Store(true)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/quota-benchmarks/samples":
			postCalls.Add(1)
			if force429.Load() {
				w.Header().Set("Retry-After", "3600")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true,"accepted":3,"duplicates":0,"rejected":0}`))
		case "/api/v1/quota-benchmarks/summary":
			getCalls.Add(1)
			if force429.Load() {
				w.Header().Set("Retry-After", "1800")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"schema_version":1,"generated_at":1760000000,"window_days":60,"min_contributors":5,"buckets":[]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	f.svc.APIBaseURL = func() string { return srv.URL }
	f.svc.HTTPTransport = srv.Client().Transport

	_ = f.svc.Ledger.Update(func(l *quotaledger.QuotaCapacityLedgerFile) bool {
		for i := 0; i < 3; i++ {
			l.PendingCommunitySamples = append(l.PendingCommunitySamples, quotaledger.QuotaCommunityUploadSample{
				SampleHash:         fmt.Sprintf("%064x", i+1),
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
			})
		}
		return true
	})

	// 1. 首次上报与拉取触发 429 并记录 Retry-After 冷却。
	if err := f.svc.FlushPendingCommunitySamples(context.Background()); err == nil {
		t.Fatal("expected error on 429 upload")
	}
	if err := f.svc.FetchCommunitySummary(context.Background(), true); err == nil {
		t.Fatal("expected error on 429 summary")
	}
	if postCalls.Load() != 1 || getCalls.Load() != 1 {
		t.Fatalf("unexpected initial call counts: post=%d get=%d", postCalls.Load(), getCalls.Load())
	}

	// 2. 冷却期内（推进 20 分钟 < 60 分钟 / 30 分钟）：重复 flush / wake / summary 均被跳过。
	f.nowMS += 20 * 60 * 1000
	f.svc.maybeWakeUploadWorker()
	select {
	case <-f.svc.uploadWakeCh:
		t.Fatal("expected maybeWakeUploadWorker to stay silent during 429 cooldown")
	default:
	}
	if err := f.svc.FlushPendingCommunitySamples(context.Background()); err != nil {
		t.Fatalf("expected silent skip during upload cooldown, got %v", err)
	}
	if err := f.svc.FetchCommunitySummary(context.Background(), true); err != nil {
		t.Fatalf("expected silent skip during summary cooldown, got %v", err)
	}
	if postCalls.Load() != 1 || getCalls.Load() != 1 {
		t.Fatalf("expected no requests during cooldown, got post=%d get=%d", postCalls.Load(), getCalls.Load())
	}

	// 3. 冷却过期后（再推进 45 分钟，总计 65 分钟 > 3600s），两端恢复成功。
	force429.Store(false)
	f.nowMS += 45 * 60 * 1000
	if err := f.svc.FetchCommunitySummary(context.Background(), true); err != nil {
		t.Fatalf("expected summary recovery after cooldown: %v", err)
	}
	if err := f.svc.FlushPendingCommunitySamples(context.Background()); err != nil {
		t.Fatalf("expected upload recovery after cooldown: %v", err)
	}
	if postCalls.Load() != 2 || getCalls.Load() != 2 || f.svc.Ledger.PendingCommunityCount() != 0 {
		t.Fatalf("expected recovery post=2 get=2 pending=0, got post=%d get=%d pending=%d",
			postCalls.Load(), getCalls.Load(), f.svc.Ledger.PendingCommunityCount())
	}
}

func TestWeightedQuantileMidpointCDFAndZeroMADOutlierFilter(t *testing.T) {
	// 偶数等权样本：[10, 20] P50=15；[10, 20, 30, 40] P25=15, P50=25, P75=35。
	pair := []weightedValue{{10, 1}, {20, 1}}
	if got := weightedQuantile(pair, 0.50); math.Abs(got-15.0) > 1e-6 {
		t.Fatalf("pair P50 = %.4f, want 15.0", got)
	}
	quad := []weightedValue{{10, 1}, {20, 1}, {30, 1}, {40, 1}}
	for _, tc := range []struct{ q, want float64 }{{0.25, 15}, {0.50, 25}, {0.75, 35}} {
		if got := weightedQuantile(quad, tc.q); math.Abs(got-tc.want) > 1e-6 {
			t.Fatalf("quad P%.0f = %.4f, want %.4f", tc.q*100, got, tc.want)
		}
	}
	// 不等权样本：w=[1, 3]，cdf=[0.125, 0.625] -> P50 位于 [0.125, 0.625] 的 0.75 处 = 10 + 0.75*10 = 17.5。
	skewed := []weightedValue{{10, 1}, {20, 3}}
	if got := weightedQuantile(skewed, 0.50); math.Abs(got-17.5) > 1e-6 {
		t.Fatalf("skewed P50 = %.4f, want 17.5", got)
	}

	// MAD 为零时保留合理的波动，排除极高和极低的金额。
	samples := []evaluatedLocalSample{
		{FullCostUSD: 2.0, Weight: 1},
		{FullCostUSD: 9.5, Weight: 1},
		{FullCostUSD: 9.9, Weight: 1},
		{FullCostUSD: 10.0, Weight: 1},
		{FullCostUSD: 10.0, Weight: 1},
		{FullCostUSD: 10.0, Weight: 1},
		{FullCostUSD: 10.0, Weight: 1},
	}
	for _, values := range [][]evaluatedLocalSample{samples, append(samples, evaluatedLocalSample{FullCostUSD: 90, Weight: 1})} {
		kept, disputed := filterQuotaOutliers(values)
		if disputed || len(kept) != 6 || kept[0].FullCostUSD != 9.5 || kept[5].FullCostUSD != 10 {
			t.Fatalf("zero or small MAD: wanted only 9.5, 9.9 and the four 10s, got %+v", kept)
		}
	}

	// Dominant model 首字符正则校验对齐服务端。
	if !isSafeDominantModelID("claude-sonnet-4-6") || isSafeDominantModelID("-bad-start") || isSafeDominantModelID("/leading-slash") {
		t.Fatal("isSafeDominantModelID leading character validation mismatch")
	}
}

func TestLiveWindowExactBucketLookupAndStaleResetFallback(t *testing.T) {
	f := newQuotaValueFixture(t)
	saveTestAccount(t, f.accStore, "acc-live", "live@example.com", model.TierPro, "")

	oldReset := (f.nowMS + 3600_000) / 1000
	newReset := oldReset + fiveHourWindowMS/1000

	// 台账里仍是上一轮旧窗口的 active 记录（已消耗 50%，ObservedCostUSD 较高），
	// 但 quotas 快照已跨入新窗口（newReset > oldReset + tol，余量 0.90），collector 尚未落盘。
	oldKey := quotaTrackKey("acc-live", "claude", model.QuotaWindowFiveHour, "claude-5h")
	_ = f.svc.Ledger.Update(func(l *quotaledger.QuotaCapacityLedgerFile) bool {
		l.ActiveWindows[oldKey] = &quotaledger.QuotaCapacityWindowRecord{
			TrackKey:           oldKey,
			AccountID:          "acc-live",
			Family:             "claude",
			Window:             model.QuotaWindowFiveHour,
			BucketID:           "claude-5h",
			ResetEpochSec:      oldReset,
			LastObservedTS:     f.nowMS - 600_000,
			LatestFraction:     0.50,
			CleanDeltaFraction: 0.50,
			ReqCount:           10,
			ModelBuckets: map[string]*quotaledger.QuotaModelContextBucket{
				"claude-sonnet-4-6|std": {
					ModelID:       "claude-sonnet-4-6",
					ContextBucket: store.PricingContextBucketStd,
					PricingKeys:   []string{"claude-sonnet-4-6", "anthropic/claude-sonnet-4-6"},
					ReqCount:      10,
					InputTokens:   500_000,
				},
			},
		}
		return true
	})

	_ = f.accStore.SaveQuotaSnapshot("acc-live", model.AccountQuotaSnapshot{
		AccountID:  "acc-live",
		Email:      "live@example.com",
		FetchedAt:  f.nowMS,
		PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{
			Family:  "claude",
			Buckets: []model.ModelQuotaInfo{{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.90, ResetTimeEpochSeconds: &newReset}},
		}},
	})

	report, err := f.svc.BuildReport(context.Background(), false)
	if err != nil {
		t.Fatalf("BuildReport: %v", err)
	}
	var live *model.QuotaWindowLiveSnapshot
	for _, fam := range report.Families {
		if fam.Family == "claude" {
			for _, tier := range fam.Tiers {
				if tier.TierKey == model.PlanTierPro && len(tier.Accounts) == 1 {
					live = tier.Accounts[0].CurrentFiveHour
				}
			}
		}
	}
	if live == nil || !live.IsColdBackfill || live.ObservedTokens != 0 || live.PricingIncomplete || math.Abs(live.ConsumedPercent-10.0) > 1e-4 {
		t.Fatalf("expected stale active record to fall back to cold backfill with PricingIncomplete=false for 0 tokens, got %+v", live)
	}

	// 活跃记录有外部扣减但本机 0 token 时，PricingIncomplete 与 SuspectedOffGateway 均必须为 false。
	dirtyOnly := projectActiveRecordLive(&quotaledger.QuotaCapacityWindowRecord{
		LatestFraction:     0.02,
		DirtyDeltaFraction: 0.98,
		DirtyReasons:       []string{dirtyReasonExternalConsumption},
	}, nil, model.PlanTierPro, f.svc.currentPricingSnapshot(), f.identities)
	if dirtyOnly == nil || dirtyOnly.ObservedTokens != 0 || dirtyOnly.PricingIncomplete || dirtyOnly.SuspectedOffGateway {
		t.Fatalf("expected 0-token dirty active window to keep PricingIncomplete=false and SuspectedOffGateway=false, got %+v", dirtyOnly)
	}
}

func TestExternalUsage60PercentAndLocal40PercentStillEstimatesAndUploads(t *testing.T) {
	f := newQuotaValueFixture(t)
	saveTestAccount(t, f.accStore, "acc-mixed", "mixed@example.com", model.TierPro, "")

	t0 := f.nowMS
	reset1 := (t0 + fiveHourWindowMS) / 1000

	// 1. 账号先处于满额状态，随后在别处用掉 60%（1.0 -> 0.40，本机 0 请求），
	// 再在本机干净消耗 40%（0.40 -> 0.00，6 条请求，共 $3.60）。
	snapFull := model.AccountQuotaSnapshot{
		AccountID:  "acc-mixed",
		Email:      "mixed@example.com",
		FetchedAt:  t0,
		PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{
			Family:  "claude",
			Buckets: []model.ModelQuotaInfo{{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 1.0, ResetTimeEpochSeconds: &reset1}},
		}},
	}
	_ = f.accStore.SaveQuotaSnapshot("acc-mixed", snapFull)
	_ = f.svc.ProcessAccountQuotaCommit(context.Background(), "acc-mixed")

	f.nowMS = t0 + 60_000
	snapAfterExternal := snapFull
	snapAfterExternal.FetchedAt = f.nowMS
	snapAfterExternal.Groups = []model.QuotaGroup{{
		Family:  "claude",
		Buckets: []model.ModelQuotaInfo{{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.40, ResetTimeEpochSeconds: &reset1}},
	}}
	_ = f.accStore.SaveQuotaSnapshot("acc-mixed", snapAfterExternal)
	_ = f.svc.ProcessAccountQuotaCommit(context.Background(), "acc-mixed")

	// 本机 6 条请求，每条 100k input ($0.30) + 20k output ($0.30) = $0.60，总计 $3.60。
	// 对应本机干净消耗 0.40 -> 推算满额 = $3.60 / 0.40 = $9.00。
	for i := 0; i < 6; i++ {
		f.insertOfficialLog(t, fmt.Sprintf("mix-req-%d", i), "acc-mixed", "mixed@example.com", "claude-sonnet-4-6", f.nowMS+int64(i+1)*1000, 500, 100_000, 20_000, 0)
	}
	f.nowMS += 60_000
	snapAfterLocal := snapAfterExternal
	snapAfterLocal.FetchedAt = f.nowMS
	snapAfterLocal.Groups = []model.QuotaGroup{{
		Family:  "claude",
		Buckets: []model.ModelQuotaInfo{{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.0, ResetTimeEpochSeconds: &reset1}},
	}}
	_ = f.accStore.SaveQuotaSnapshot("acc-mixed", snapAfterLocal)
	_ = f.svc.ProcessAccountQuotaCommit(context.Background(), "acc-mixed")

	// 活跃态报告：精确显示本机 40% 与推算满额 $9.00，不报 SuspectedOffGateway。
	liveReport, err := f.svc.BuildReport(context.Background(), false)
	if err != nil {
		t.Fatalf("BuildReport live: %v", err)
	}
	var live *model.QuotaWindowLiveSnapshot
	for _, fam := range liveReport.Families {
		if fam.Family == "claude" {
			for _, tier := range fam.Tiers {
				if tier.TierKey == model.PlanTierPro && len(tier.Accounts) == 1 {
					live = tier.Accounts[0].CurrentFiveHour
				}
			}
		}
	}
	if live == nil || live.SuspectedOffGateway {
		t.Fatalf("expected live snapshot with SuspectedOffGateway=false, got %+v", live)
	}
	if math.Abs(live.CleanConsumedPercent-40.0) > 1e-4 || live.ProjectedFullCostUSD == nil || math.Abs(*live.ProjectedFullCostUSD-9.0) > 1e-3 {
		t.Fatalf("expected CleanConsumedPercent=40 and ProjectedFullCostUSD=9.0, got %+v", live)
	}

	// 2. 切窗封存（模拟提前重置回弹，也会带上 dirtyReasonBankedResetInterrupt，但依然有效）。
	f.nowMS += 60_000
	snapRebound := snapAfterLocal
	snapRebound.FetchedAt = f.nowMS
	snapRebound.Groups = []model.QuotaGroup{{
		Family:  "claude",
		Buckets: []model.ModelQuotaInfo{{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 1.0, ResetTimeEpochSeconds: &reset1}},
	}}
	_ = f.accStore.SaveQuotaSnapshot("acc-mixed", snapRebound)
	_ = f.svc.ProcessAccountQuotaCommit(context.Background(), "acc-mixed")

	// 本地估算正常入样，按本机 40% 精准推算满额 $9.00。
	sealedReport, err := f.svc.BuildReport(context.Background(), false)
	if err != nil {
		t.Fatalf("BuildReport sealed: %v", err)
	}
	var proLocal *model.QuotaWindowValueEstimate
	for _, fam := range sealedReport.Families {
		if fam.Family == "claude" {
			for _, tier := range fam.Tiers {
				if tier.TierKey == model.PlanTierPro {
					proLocal = tier.FiveHour.Local
				}
			}
		}
	}
	if proLocal == nil || proLocal.SampleWindowCount != 1 || math.Abs(proLocal.EstimatedCostUSD-9.0) > 1e-3 {
		t.Fatalf("expected 1 local sample at $9.00 despite 60%% external usage, got %+v", proLocal)
	}

	// 社区样本同样正常入队（cleanRatio=0.40、含 dirtyReasonBankedResetInterrupt 不拦截）。
	pending := f.svc.Ledger.Snapshot().PendingCommunitySamples
	if len(pending) != 1 || math.Abs(pending[0].FullCostUSD-9.0) > 1e-3 || math.Abs(pending[0].CleanRatio-0.40) > 1e-4 {
		t.Fatalf("expected 1 community sample at $9.00 (cleanRatio=0.40), got %+v", pending)
	}

	// 3. 冷起点（HasCleanOrigin=false）进入且本机干净用掉 40% 也允许社区上报；
	// 但本机通道异常（host_passthrough / persistence_disabled）仍必须拦截。
	coldRec := quotaledger.QuotaCapacityWindowRecord{
		AccountID:          "acc-mixed",
		Family:             "claude",
		Window:             model.QuotaWindowFiveHour,
		BucketID:           "claude-5h",
		HasCleanOrigin:     false,
		CleanDeltaFraction: 0.40,
		DirtyDeltaFraction: 0.0,
		CapturedPlanTier:   model.PlanTierPro,
		CapturedTierSource: model.PlanTierSourceInferred,
		ReqCount:           6,
		SealedAtMS:         f.nowMS,
		ModelBuckets: map[string]*quotaledger.QuotaModelContextBucket{
			"claude-sonnet-4-6|std": {
				ModelID:       "claude-sonnet-4-6",
				ContextBucket: store.PricingContextBucketStd,
				PricingKeys:   []string{"claude-sonnet-4-6", "anthropic/claude-sonnet-4-6"},
				ReqCount:      6,
				InputTokens:   600_000,
				OutputTokens:  120_000,
			},
		},
	}
	stdPricing := f.svc.standardPublicPricingSnapshot()
	if sample, ok := f.svc.buildCommunityUploadSample(coldRec, stdPricing); !ok || math.Abs(sample.FullCostUSD-9.0) > 1e-3 {
		t.Fatalf("expected cold-origin clean sample to upload at $9.00, got ok=%v sample=%+v", ok, sample)
	}
	for _, badReason := range []string{dirtyReasonHostPassthrough, dirtyReasonPersistenceDisabled} {
		badRec := coldRec
		badRec.DirtyReasons = []string{badReason}
		if _, ok := f.svc.buildCommunityUploadSample(badRec, stdPricing); ok {
			t.Fatalf("expected community upload blocked for %s", badReason)
		}
	}
}
