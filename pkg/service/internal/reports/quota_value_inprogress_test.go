package reports

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

func (f *quotaValueTestFixture) insertRichOfficialLog(
	t *testing.T,
	id, accID, email, modelID string,
	tsMS, durMS, inTok, outTok, cacheRead, cacheWrite, reasoning int64,
) {
	t.Helper()
	total := inTok + outTok + cacheRead + cacheWrite + reasoning
	_, err := f.actStore.DB().Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, reasoning_tokens, total_tokens,
			model_id, is_official_passthrough, routed_account_id, host_account_email, extra_metadata_json
		) VALUES (?, ?, 'POST', '/v1/generateContent', 200, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, '{"usage_complete":true}')`,
		id, tsMS, durMS, inTok, outTok, cacheRead, cacheWrite, reasoning, total, modelID, accID, email,
	)
	if err != nil {
		t.Fatalf("insertRichOfficialLog %s: %v", id, err)
	}
}

func findTierReport(t *testing.T, report *model.QuotaValueEstimateReport, family, tierKey string) *model.QuotaTierValueEstimate {
	t.Helper()
	for i := range report.Families {
		if report.Families[i].Family != family {
			continue
		}
		for j := range report.Families[i].Tiers {
			if report.Families[i].Tiers[j].TierKey == tierKey {
				return &report.Families[i].Tiers[j]
			}
		}
	}
	t.Fatalf("tier %s/%s not found in report", family, tierKey)
	return nil
}

func TestActiveInProgressWindowsEstimateImmediatelyWithoutCommunityUpload(t *testing.T) {
	f := newQuotaValueFixture(t)
	saveTestAccount(t, f.accStore, "acc-live", "live@example.com", model.TierPro, "")

	t0 := f.nowMS
	reset5h := (t0 + 3*60*60*1000) / 1000
	resetWeekly := (t0 + weeklyWindowMS) / 1000

	snapStart := model.AccountQuotaSnapshot{
		AccountID:  "acc-live",
		Email:      "live@example.com",
		FetchedAt:  t0,
		PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{
			Family: "claude",
			Buckets: []model.ModelQuotaInfo{
				{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 1.0, ResetTimeEpochSeconds: &reset5h},
				{ID: "claude-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 1.0, ResetTimeEpochSeconds: &resetWeekly},
			},
		}},
	}
	_ = f.accStore.SaveQuotaSnapshot("acc-live", snapStart)
	_ = f.svc.ProcessAccountQuotaCommit(context.Background(), "acc-live")

	// 插入 2 条带全五维 Token 的官方请求：
	// 每条：input=50k ($0.15) + output=10k ($0.15) + cache_read=200k ($0.06) + cache_write=40k ($0.15) + reasoning=5k ($0.075, 按输出计费)
	// 先核对 PricingCatalog 实际公式：output+reasoning 共 15k -> 15k * $15/M = $0.225；单条 $0.585；2 条合计 $1.17，总 Token = 610,000。
	// 注意：prompt = input + cache_read + cache_write = 290k > 200k，会触发 >200k 档位，故意选 prompt=150k <= 200k 让手算精确直观：
	// 每条：input=50k ($0.15) + output=10k ($0.15) + cache_read=80k ($0.024) + cache_write=20k ($0.075) + reasoning=5k ($0.075)
	// 单条合计 $0.474，总 Token = 165,000；2 条合计 $0.948，总 Token = 330,000。
	for i := 0; i < 2; i++ {
		f.insertRichOfficialLog(
			t, fmt.Sprintf("active-req-%d", i), "acc-live", "live@example.com", "claude-sonnet-4-6",
			t0+int64(i+1)*10_000, 1_000, 50_000, 10_000, 80_000, 20_000, 5_000,
		)
	}

	// 1. 仅消耗 4%（< 5% 防噪门槛）：尚未封存也未达进行中实时门槛，不应出数。
	f.nowMS = t0 + 40_000
	snapTiny := snapStart
	snapTiny.FetchedAt = f.nowMS
	snapTiny.Groups = []model.QuotaGroup{{
		Family: "claude",
		Buckets: []model.ModelQuotaInfo{
			{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.96, ResetTimeEpochSeconds: &reset5h},
			{ID: "claude-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.97, ResetTimeEpochSeconds: &resetWeekly},
		},
	}}
	_ = f.accStore.SaveQuotaSnapshot("acc-live", snapTiny)
	_ = f.svc.ProcessAccountQuotaCommit(context.Background(), "acc-live")

	repTiny, err := f.svc.BuildReport(context.Background(), false)
	if err != nil {
		t.Fatalf("BuildReport tiny: %v", err)
	}
	proTiny := findTierReport(t, repTiny, "claude", model.PlanTierPro)
	if proTiny.FiveHour.Local.Status != "insufficient_data" || proTiny.Weekly.Local.Status != "insufficient_data" {
		t.Fatalf("expected <5%% active consumption to stay insufficient_data, got 5h=%+v weekly=%+v", proTiny.FiveHour.Local, proTiny.Weekly.Local)
	}

	// 2. 推进至 5h 干净消耗 20% (0.80)、weekly 干净消耗 10% (0.90)，未重置封存：
	//    追加 2 条同样请求，4 条累计 cost=$1.896, tokens=660,000：
	//    - 5h 推算满额：cost=$1.896/0.20 = $9.48，tokens=660,000/0.20 = 3,300,000
	//      (Input=1,000,000, Output=200,000, CacheRead=1,600,000, CacheWrite=400,000, Reasoning=100,000)
	//    - weekly 推算满额：cost=$1.896/0.10 = $18.96，tokens=660,000/0.10 = 6,600,000
	for i := 2; i < 4; i++ {
		f.insertRichOfficialLog(
			t, fmt.Sprintf("active-req-%d", i), "acc-live", "live@example.com", "claude-sonnet-4-6",
			f.nowMS+int64(i)*10_000, 1_000, 50_000, 10_000, 80_000, 20_000, 5_000,
		)
	}
	f.nowMS += 60_000
	snapMid := snapStart
	snapMid.FetchedAt = f.nowMS
	snapMid.Groups = []model.QuotaGroup{{
		Family: "claude",
		Buckets: []model.ModelQuotaInfo{
			{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.80, ResetTimeEpochSeconds: &reset5h},
			{ID: "claude-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.90, ResetTimeEpochSeconds: &resetWeekly},
		},
	}}
	_ = f.accStore.SaveQuotaSnapshot("acc-live", snapMid)
	_ = f.svc.ProcessAccountQuotaCommit(context.Background(), "acc-live")

	// 必须 0 已封存且 0 待上报社区样本（绝不提前上传社区池）。
	ledgerSnap := f.svc.Ledger.Snapshot()
	if len(ledgerSnap.SealedWindows) != 0 || len(ledgerSnap.PendingCommunitySamples) != 0 {
		t.Fatalf("active windows must not seal or enqueue community samples early: sealed=%d pending=%d",
			len(ledgerSnap.SealedWindows), len(ledgerSnap.PendingCommunitySamples))
	}

	repLive, err := f.svc.BuildReport(context.Background(), false)
	if err != nil {
		t.Fatalf("BuildReport live: %v", err)
	}
	proLive := findTierReport(t, repLive, "claude", model.PlanTierPro)

	fh := proLive.FiveHour.Local
	if fh == nil || fh.Status != "low_sample" || !fh.IncludesLiveWindow || fh.SampleWindowCount != 1 {
		t.Fatalf("expected active 5h local estimate immediately, got %+v", fh)
	}
	if math.Abs(fh.EstimatedCostUSD-9.48) > 1e-3 || math.Abs(fh.EstimatedTotalTokens-3_300_000) > 1 {
		t.Fatalf("5h active full projection mismatch: cost=%.4f tokens=%.1f", fh.EstimatedCostUSD, fh.EstimatedTotalTokens)
	}
	if fh.TokenBreakdown.Input != 1_000_000 || fh.TokenBreakdown.Output != 200_000 ||
		fh.TokenBreakdown.CacheRead != 1_600_000 || fh.TokenBreakdown.CacheWrite != 400_000 ||
		fh.TokenBreakdown.Reasoning != 100_000 || fh.TokenBreakdown.TotalTokens != 3_300_000 {
		t.Fatalf("5h active token_breakdown mismatch: %+v", fh.TokenBreakdown)
	}
	if len(fh.Samples) != 1 {
		t.Fatalf("expected 1 active 5h evidence sample, got %+v", fh.Samples)
	}
	fhSp := fh.Samples[0]
	if len(proLive.Accounts) != 1 || proLive.Accounts[0].CurrentFiveHour == nil || proLive.Accounts[0].CurrentWeekly == nil {
		t.Fatal("missing live windows")
	}
	for _, window := range []*model.QuotaWindowLiveSnapshot{proLive.Accounts[0].CurrentFiveHour, proLive.Accounts[0].CurrentWeekly} {
		if window.BucketID == "" || window.ObservedRequests != fhSp.RequestCount || window.ObservedTokens != fhSp.ObservedTokens {
			t.Fatalf("live attribution differs from ledger: %+v", window)
		}
	}
	if fhSp.AccountID != "acc-live" || fhSp.Email != "live@example.com" || fhSp.Source != "active" ||
		math.Abs(fhSp.ConsumedPercent-20.0) > 1e-4 || math.Abs(fhSp.ObservedCostUSD-1.896) > 1e-4 ||
		fhSp.ObservedTokens != 660_000 || math.Abs(fhSp.ProjectedFullCostUSD-9.48) > 1e-3 ||
		math.Abs(fhSp.ProjectedFullTokens-3_300_000) > 1 || fhSp.RequestCount != 4 || fhSp.ObservedAtMs != f.nowMS {
		t.Fatalf("unexpected active 5h sample evidence: %+v", fhSp)
	}

	wk := proLive.Weekly.Local
	if wk == nil || wk.Status != "low_sample" || !wk.IncludesLiveWindow || wk.SampleWindowCount != 1 {
		t.Fatalf("expected active weekly local estimate immediately, got %+v", wk)
	}
	if math.Abs(wk.EstimatedCostUSD-18.96) > 1e-3 || math.Abs(wk.EstimatedTotalTokens-6_600_000) > 1 {
		t.Fatalf("weekly active full projection mismatch: cost=%.4f tokens=%.1f", wk.EstimatedCostUSD, wk.EstimatedTotalTokens)
	}
	if wk.TokenBreakdown.Input != 2_000_000 || wk.TokenBreakdown.Output != 400_000 ||
		wk.TokenBreakdown.CacheRead != 3_200_000 || wk.TokenBreakdown.CacheWrite != 800_000 ||
		wk.TokenBreakdown.Reasoning != 200_000 || wk.TokenBreakdown.TotalTokens != 6_600_000 {
		t.Fatalf("weekly active token_breakdown mismatch: %+v", wk.TokenBreakdown)
	}
	if len(wk.Samples) != 1 {
		t.Fatalf("expected 1 active weekly evidence sample, got %+v", wk.Samples)
	}
	wkSp := wk.Samples[0]
	if wkSp.AccountID != "acc-live" || wkSp.Email != "live@example.com" || wkSp.Source != "active" ||
		math.Abs(wkSp.ConsumedPercent-10.0) > 1e-4 || math.Abs(wkSp.ObservedCostUSD-1.896) > 1e-4 ||
		wkSp.ObservedTokens != 660_000 || math.Abs(wkSp.ProjectedFullCostUSD-18.96) > 1e-3 ||
		math.Abs(wkSp.ProjectedFullTokens-6_600_000) > 1 || wkSp.RequestCount != 4 || wkSp.ObservedAtMs != f.nowMS {
		t.Fatalf("unexpected active weekly sample evidence: %+v", wkSp)
	}

	// 3. 当存在已封存周期（满额 $20，clean=0.50，weight=0.50）与进行中活跃周期（满额 $9.48，clean=0.20，weight=0.20*0.85=0.17）时：
	//    两者共同纳入本机估算，且活跃样本权重略低于已封存完整周期，加权中位数应更贴近已封存值。
	_ = f.svc.Ledger.Update(func(l *quotaledger.QuotaCapacityLedgerFile) bool {
		l.SealedWindows = []quotaledger.QuotaCapacityWindowRecord{{
			AccountID:          "acc-live",
			Family:             "claude",
			Window:             model.QuotaWindowFiveHour,
			BucketID:           "claude-5h",
			HasCleanOrigin:     true,
			CleanDeltaFraction: 0.50,
			BaseTier:           model.TierPro,
			PaidTierID:         "g1-pro-tier",
			CapturedPlanTier:   model.PlanTierPro,
			CapturedTierSource: model.PlanTierSourceInferred,
			ReqCount:           10,
			SealedAtMS:         f.nowMS,
			ModelBuckets: map[string]*quotaledger.QuotaModelContextBucket{
				"claude-sonnet-4-6|std": {
					ModelID:       "claude-sonnet-4-6",
					ContextBucket: store.PricingContextBucketStd,
					PricingKeys:   []string{"claude-sonnet-4-6", "anthropic/claude-sonnet-4-6"},
					ReqCount:      10,
					InputTokens:   2_000_000, // $6.00
					OutputTokens:  266_667,   // $4.00 -> $10 / 0.50 = $20.00
				},
			},
		}}
		return true
	})

	repBlended, err := f.svc.BuildReport(context.Background(), false)
	if err != nil {
		t.Fatalf("BuildReport blended: %v", err)
	}
	blended5h := findTierReport(t, repBlended, "claude", model.PlanTierPro).FiveHour.Local
	if blended5h == nil || blended5h.SampleWindowCount != 2 || !blended5h.IncludesLiveWindow {
		t.Fatalf("expected 2 blended samples with IncludesLiveWindow=true, got %+v", blended5h)
	}
	// weightedQuantile(p50): w=[0.17, 0.50], total=0.67, cdf=[0.12687, 0.62687] -> t=(0.5-0.12687)/0.5=0.74627 -> ~$17.33
	if blended5h.EstimatedCostUSD <= 15.0 || blended5h.EstimatedCostUSD >= 20.0 {
		t.Fatalf("expected sealed-heavier blended median between 15 and 20, got %.4f", blended5h.EstimatedCostUSD)
	}
	if len(blended5h.Samples) != 2 {
		t.Fatalf("expected 2 blended evidence samples, got %+v", blended5h.Samples)
	}
	if blended5h.Samples[0].Source != "active" || blended5h.Samples[1].Source != "sealed" {
		t.Fatalf("expected active sample ordered before sealed sample, got %+v", blended5h.Samples)
	}
	if math.Abs(blended5h.Samples[1].ConsumedPercent-50.0) > 1e-4 ||
		math.Abs(blended5h.Samples[1].ObservedCostUSD-10.0) > 0.02 ||
		blended5h.Samples[1].ObservedTokens != 2_266_667 ||
		math.Abs(blended5h.Samples[1].ProjectedFullCostUSD-20.0) > 0.05 ||
		blended5h.Samples[1].RequestCount != 10 {
		t.Fatalf("unexpected blended sealed sample: %+v", blended5h.Samples[1])
	}
}

func TestColdBackfillLiveEstimatesFirstLoadCapsConfidenceLowAndYieldsToActive(t *testing.T) {
	f := newQuotaValueFixture(t)
	saveTestAccount(t, f.accStore, "acc-cold-1", "cold1@example.com", model.TierPro, "")
	saveTestAccount(t, f.accStore, "acc-cold-2", "cold2@example.com", model.TierPro, "")

	t0 := f.nowMS
	reset5h := (t0 + 3*3600_000) / 1000
	resetWeekly := (t0 + 5*24*3600_000) / 1000

	// 两个账号刚升级进来，无已封存也无活跃台账干净段，但各有 40% 消耗及对应 activity_logs。
	for _, acc := range []struct{ id, email string }{
		{"acc-cold-1", "cold1@example.com"},
		{"acc-cold-2", "cold2@example.com"},
	} {
		_ = f.accStore.SaveQuotaSnapshot(acc.id, model.AccountQuotaSnapshot{
			AccountID:  acc.id,
			Email:      acc.email,
			FetchedAt:  t0,
			PaidTierID: "g1-pro-tier",
			Groups: []model.QuotaGroup{{
				Family: "claude",
				Buckets: []model.ModelQuotaInfo{
					{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.60, ResetTimeEpochSeconds: &reset5h},
					{ID: "claude-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.80, ResetTimeEpochSeconds: &resetWeekly},
				},
			}},
		})
		// 每号在窗口内发出 1 条日志：input=100k ($0.30) + output=20k ($0.30) + cache_read=50k ($0.015) = $0.615, tokens=170,000
		// 5h consumed=0.40 -> fullCost = $1.5375, fullTokens = 425,000 (Input=250k, Output=50k, CacheRead=125k)
		// weekly consumed=0.20 -> fullCost = $3.075, fullTokens = 850,000
		f.insertRichOfficialLog(
			t, acc.id+"-log-1", acc.id, acc.email, "claude-sonnet-4-6",
			t0-30*60_000, 1_000, 100_000, 20_000, 50_000, 0, 0,
		)
	}

	repCold, err := f.svc.BuildReport(context.Background(), false)
	if err != nil {
		t.Fatalf("BuildReport cold: %v", err)
	}
	proCold := findTierReport(t, repCold, "claude", model.PlanTierPro)
	fh := proCold.FiveHour.Local
	if fh == nil || !fh.IncludesLiveWindow || fh.SampleWindowCount != 2 {
		t.Fatalf("expected 2 cold backfill 5h samples, got %+v", fh)
	}
	// 即使 2 个冷态样本合计消耗 0.80 >= 0.60，冷态初估置信度也必须强制封顶为 low！
	if fh.Confidence != "low" || fh.ConfidenceReason != model.QuotaReasonBackfill {
		t.Fatalf("cold backfill confidence = %q (%s), want low due to backfill", fh.Confidence, fh.ConfidenceReason)
	}
	if math.Abs(fh.EstimatedCostUSD-1.5375) > 1e-4 || math.Abs(fh.EstimatedTotalTokens-425_000) > 1 {
		t.Fatalf("cold 5h projection mismatch: cost=%.4f tokens=%.1f", fh.EstimatedCostUSD, fh.EstimatedTotalTokens)
	}
	if fh.TokenBreakdown.Input != 250_000 || fh.TokenBreakdown.Output != 50_000 || fh.TokenBreakdown.CacheRead != 125_000 {
		t.Fatalf("cold 5h token_breakdown mismatch: %+v", fh.TokenBreakdown)
	}
	if len(fh.Samples) != 2 {
		t.Fatalf("expected 2 cold 5h evidence samples, got %+v", fh.Samples)
	}
	for i, want := range []struct{ id, email string }{{"acc-cold-1", "cold1@example.com"}, {"acc-cold-2", "cold2@example.com"}} {
		sp := fh.Samples[i]
		if sp.AccountID != want.id || sp.Email != want.email || sp.Source != "cold" ||
			math.Abs(sp.ConsumedPercent-40.0) > 1e-4 || math.Abs(sp.ObservedCostUSD-0.615) > 1e-4 ||
			sp.ObservedTokens != 170_000 || math.Abs(sp.ProjectedFullCostUSD-1.5375) > 1e-4 ||
			math.Abs(sp.ProjectedFullTokens-425_000) > 1 || sp.RequestCount != 1 || sp.ObservedAtMs != t0 {
			t.Fatalf("unexpected cold 5h sample[%d]: %+v", i, sp)
		}
	}
	wk := proCold.Weekly.Local
	if wk == nil || !wk.IncludesLiveWindow || wk.Confidence != "low" || math.Abs(wk.EstimatedCostUSD-3.075) > 1e-4 {
		t.Fatalf("unexpected cold weekly estimate: %+v", wk)
	}
	if len(wk.Samples) != 2 || wk.Samples[0].Source != "cold" || math.Abs(wk.Samples[0].ConsumedPercent-20.0) > 1e-4 ||
		math.Abs(wk.Samples[0].ProjectedFullCostUSD-3.075) > 1e-4 || math.Abs(wk.Samples[0].ProjectedFullTokens-850_000) > 1 {
		t.Fatalf("unexpected cold weekly samples: %+v", wk.Samples)
	}
	if f.svc.Ledger.PendingCommunityCount() != 0 {
		t.Fatalf("cold backfill must never enqueue community samples, got %d", f.svc.Ledger.PendingCommunityCount())
	}

	// 一旦有任意活跃台账干净段（例如 acc-cold-1 推进出满额 $10 的活跃记录），冷态样本必须让位，不混算！
	activeKey := quotaTrackKey("acc-cold-1", "claude", model.QuotaWindowFiveHour, "claude-5h")
	_ = f.svc.Ledger.Update(func(l *quotaledger.QuotaCapacityLedgerFile) bool {
		l.ActiveWindows[activeKey] = &quotaledger.QuotaCapacityWindowRecord{
			TrackKey:           activeKey,
			AccountID:          "acc-cold-1",
			Family:             "claude",
			Window:             model.QuotaWindowFiveHour,
			BucketID:           "claude-5h",
			ResetEpochSec:      reset5h,
			LastObservedTS:     t0,
			LatestFraction:     0.60,
			CleanDeltaFraction: 0.25,
			BaseTier:           model.TierPro,
			PaidTierID:         "g1-pro-tier",
			CapturedPlanTier:   model.PlanTierPro,
			CapturedTierSource: model.PlanTierSourceInferred,
			ReqCount:           3,
			ModelBuckets: map[string]*quotaledger.QuotaModelContextBucket{
				"claude-sonnet-4-6|std": {
					ModelID:       "claude-sonnet-4-6",
					ContextBucket: store.PricingContextBucketStd,
					PricingKeys:   []string{"claude-sonnet-4-6", "anthropic/claude-sonnet-4-6"},
					ReqCount:      3,
					InputTokens:   500_000, // $1.50
					OutputTokens:  66_667,  // $1.00 -> total $2.50 / 0.25 = $10.00
				},
			},
		}
		return true
	})

	repActiveWins, err := f.svc.BuildReport(context.Background(), false)
	if err != nil {
		t.Fatalf("BuildReport active overrides cold: %v", err)
	}
	proActive := findTierReport(t, repActiveWins, "claude", model.PlanTierPro)
	if proActive.FiveHour.Local.SampleWindowCount != 1 || math.Abs(proActive.FiveHour.Local.EstimatedCostUSD-10.0) > 0.02 {
		t.Fatalf("expected active sample ($10) to supersede cold backfill, got %+v", proActive.FiveHour.Local)
	}
	if len(proActive.FiveHour.Local.Samples) != 1 {
		t.Fatalf("expected 1 active evidence sample superseding cold, got %+v", proActive.FiveHour.Local.Samples)
	}
	actSp := proActive.FiveHour.Local.Samples[0]
	if actSp.AccountID != "acc-cold-1" || actSp.Email != "cold1@example.com" || actSp.Source != "active" ||
		math.Abs(actSp.ConsumedPercent-25.0) > 1e-4 || math.Abs(actSp.ObservedCostUSD-2.50) > 0.02 ||
		actSp.ObservedTokens != 566_667 || math.Abs(actSp.ProjectedFullCostUSD-10.0) > 0.02 ||
		actSp.RequestCount != 3 || actSp.ObservedAtMs != t0 {
		t.Fatalf("unexpected active superseding sample: %+v", actSp)
	}
}

func TestWindowSampleEvidencesSortingAllSamplesAndDeletedAccount(t *testing.T) {
	f := newQuotaValueFixture(t)
	saveTestAccount(t, f.accStore, "acc-a", "a@example.com", model.TierPro, "")
	saveTestAccount(t, f.accStore, "acc-b", "b@example.com", model.TierPro, "")

	t0 := f.nowMS
	reset5h := (t0 + 3*60*60*1000) / 1000
	for _, acc := range []struct{ id, email string }{{"acc-a", "a@example.com"}, {"acc-b", "b@example.com"}} {
		_ = f.accStore.SaveQuotaSnapshot(acc.id, model.AccountQuotaSnapshot{
			AccountID:  acc.id,
			Email:      acc.email,
			FetchedAt:  t0,
			PaidTierID: "g1-pro-tier",
			Groups: []model.QuotaGroup{{
				Family:  "claude",
				Buckets: []model.ModelQuotaInfo{{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.75, ResetTimeEpochSeconds: &reset5h}},
			}},
		})
	}

	makeSealed := func(accID string, sealedAtMS int64, delta float64) quotaledger.QuotaCapacityWindowRecord {
		return quotaledger.QuotaCapacityWindowRecord{
			AccountID:          accID,
			Family:             "claude",
			Window:             model.QuotaWindowFiveHour,
			BucketID:           "claude-5h",
			HasCleanOrigin:     true,
			CleanDeltaFraction: delta,
			BaseTier:           model.TierPro,
			PaidTierID:         "g1-pro-tier",
			CapturedPlanTier:   model.PlanTierPro,
			CapturedTierSource: model.PlanTierSourceInferred,
			ReqCount:           5,
			SealedAtMS:         sealedAtMS,
			ModelBuckets: map[string]*quotaledger.QuotaModelContextBucket{
				"claude-sonnet-4-6|std": {
					ModelID:       "claude-sonnet-4-6",
					ContextBucket: store.PricingContextBucketStd,
					PricingKeys:   []string{"claude-sonnet-4-6", "anthropic/claude-sonnet-4-6"},
					ReqCount:      5,
					InputTokens:   int64(math.Round(delta * 3_333_333)),
				},
			},
		}
	}

	activeKey := quotaTrackKey("acc-b", "claude", model.QuotaWindowFiveHour, "claude-5h")
	_ = f.svc.Ledger.Update(func(l *quotaledger.QuotaCapacityLedgerFile) bool {
		// 1 条进行中活跃样本（观测时间更早，也应因 Source 优先级排第 0 位）。
		l.ActiveWindows[activeKey] = &quotaledger.QuotaCapacityWindowRecord{
			TrackKey:           activeKey,
			AccountID:          "acc-b",
			Family:             "claude",
			Window:             model.QuotaWindowFiveHour,
			BucketID:           "claude-5h",
			ResetEpochSec:      reset5h,
			LastObservedTS:     t0 - 120_000,
			LatestFraction:     0.75,
			CleanDeltaFraction: 0.25,
			BaseTier:           model.TierPro,
			PaidTierID:         "g1-pro-tier",
			CapturedPlanTier:   model.PlanTierPro,
			CapturedTierSource: model.PlanTierSourceInferred,
			ReqCount:           4,
			ModelBuckets: map[string]*quotaledger.QuotaModelContextBucket{
				"claude-sonnet-4-6|std": {
					ModelID:       "claude-sonnet-4-6",
					ContextBucket: store.PricingContextBucketStd,
					PricingKeys:   []string{"claude-sonnet-4-6", "anthropic/claude-sonnet-4-6"},
					ReqCount:      4,
					InputTokens:   833_333,
				},
			},
		}
		// 15 条已封存样本：含同时间不同消耗、同时间同消耗不同 AccountID、以及已删除账号。
		sealed := []quotaledger.QuotaCapacityWindowRecord{
			makeSealed("acc-deleted", t0-10_000, 0.50),
			makeSealed("acc-b", t0-20_000, 0.40),
			makeSealed("acc-a", t0-20_000, 0.40),
			makeSealed("acc-a", t0-20_000, 0.70),
		}
		for i := 0; i < 11; i++ {
			sealed = append(sealed, makeSealed("acc-a", t0-int64(i+3)*60_000, 0.30))
		}
		l.SealedWindows = sealed
		return true
	})

	rep, err := f.svc.BuildReport(context.Background(), false)
	if err != nil {
		t.Fatalf("BuildReport: %v", err)
	}
	fh := findTierReport(t, rep, "claude", model.PlanTierPro).FiveHour.Local
	if fh == nil || fh.SampleWindowCount != 16 {
		t.Fatalf("expected SampleWindowCount=16, got %+v", fh)
	}
	if len(fh.Samples) != fh.SampleWindowCount {
		t.Fatalf("estimate used %d windows but only returned %d", fh.SampleWindowCount, len(fh.Samples))
	}
	// [0]: active acc-b
	if fh.Samples[0].Source != "active" || fh.Samples[0].AccountID != "acc-b" || fh.Samples[0].Email != "b@example.com" {
		t.Fatalf("expected active acc-b first, got %+v", fh.Samples[0])
	}
	// [1]: newest sealed acc-deleted (已删账号 Email 留空)
	if fh.Samples[1].Source != "sealed" || fh.Samples[1].AccountID != "acc-deleted" || fh.Samples[1].Email != "" {
		t.Fatalf("expected deleted sealed account second with empty email, got %+v", fh.Samples[1])
	}
	// [2]: t0-20_000 消耗 70% 排在 40% 之前
	if fh.Samples[2].AccountID != "acc-a" || math.Abs(fh.Samples[2].ConsumedPercent-70.0) > 1e-4 {
		t.Fatalf("expected higher consumed percent before lower at same timestamp, got %+v", fh.Samples[2])
	}
	// [3],[4]: t0-20_000 同 40% 按 AccountID 稳定排序 acc-a -> acc-b
	if fh.Samples[3].AccountID != "acc-a" || fh.Samples[4].AccountID != "acc-b" {
		t.Fatalf("expected stable AccountID order [acc-a, acc-b], got [%s, %s]", fh.Samples[3].AccountID, fh.Samples[4].AccountID)
	}
}

func TestCommunityBenchmarkMinMedianMaxAndLegacyCacheFallback(t *testing.T) {
	f := newQuotaValueFixture(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/quota-benchmarks/summary" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"schema_version": 1,
			"generated_at": 1760000500,
			"window_days": 60,
			"min_contributors": 1,
			"buckets": [
				{
					"plan_tier": "PRO",
					"family": "claude",
					"window_type": "5h",
					"status": "ready",
					"contributor_count": 8,
					"sample_count": 24,
					"cost_usd": {"min": 3.1, "p25": 4.2, "p50": 5.5, "p75": 6.8, "max": 9.4},
					"total_tokens": {"min": 8000000, "p25": 11000000, "p50": 14000000, "p75": 17000000, "max": 23000000}
				},
				{
					"plan_tier": "PRO",
					"family": "claude",
					"window_type": "weekly",
					"status": "ready",
					"contributor_count": 1,
					"sample_count": 2,
					"cost_usd": {"min": 42.0, "p25": 42.0, "p50": 42.0, "p75": 42.0, "max": 42.0},
					"total_tokens": {"min": 95000000, "p25": 95000000, "p50": 95000000, "p75": 95000000, "max": 95000000}
				},
				{
					"plan_tier": "PRO",
					"family": "gemini",
					"window_type": "5h",
					"status": "ready",
					"contributor_count": 5,
					"sample_count": 15,
					"cost_usd": {"p25": 12.0, "p50": 15.0, "p75": 18.0},
					"total_tokens": {"p25": 3000000, "p50": 4000000, "p75": 5000000}
				},
				{
					"plan_tier": "FREE",
					"family": "gemini",
					"window_type": "weekly",
					"status": "ready",
					"contributor_count": 2,
					"sample_count": 3,
					"cost_usd": {"p50": 6.5},
					"total_tokens": {"p50": 1200000}
				},
				{
					"plan_tier": "ULTRA_20X",
					"family": "claude",
					"window_type": "5h",
					"status": "collecting",
					"contributor_count": 0,
					"sample_count": 0
				}
			]
		}`))
	}))
	defer srv.Close()

	f.svc.APIBaseURL = func() string { return srv.URL }
	f.svc.HTTPTransport = srv.Client().Transport

	if err := f.svc.FetchCommunitySummary(context.Background(), true); err != nil {
		t.Fatalf("FetchCommunitySummary: %v", err)
	}

	// 验证落盘缓存往返保留 min/max 字段。
	reloaded, err := quotaledger.LoadQuotaCommunityBenchmarkCache(f.paths.QuotaCommunityBenchmarkPath())
	if err != nil || reloaded == nil || reloaded.Summary == nil || len(reloaded.Summary.Buckets) != 5 {
		t.Fatalf("reloaded cache invalid: err=%v cache=%+v", err, reloaded)
	}
	if reloaded.Summary.Buckets[0].CostUSD.Min != 3.1 || reloaded.Summary.Buckets[0].CostUSD.Max != 9.4 {
		t.Fatalf("persisted min/max lost: %+v", reloaded.Summary.Buckets[0].CostUSD)
	}

	report, err := f.svc.BuildReport(context.Background(), false)
	if err != nil {
		t.Fatalf("BuildReport: %v", err)
	}

	// 1. 新服务端多人桶：精确透传 min / p50 / max（同时保留 p25 / p75）。
	proClaude := findTierReport(t, report, "claude", model.PlanTierPro)
	c5h := proClaude.FiveHour.Community
	if c5h == nil || c5h.CostUSDMin == nil || c5h.CostUSDP50 == nil || c5h.CostUSDMax == nil ||
		*c5h.CostUSDMin != 3.1 || *c5h.CostUSDP25 != 4.2 || *c5h.CostUSDP50 != 5.5 || *c5h.CostUSDP75 != 6.8 || *c5h.CostUSDMax != 9.4 {
		t.Fatalf("unexpected PRO claude 5h community cost quantiles: %+v", c5h)
	}
	if c5h.TotalTokensMin == nil || c5h.TotalTokensP50 == nil || c5h.TotalTokensMax == nil ||
		*c5h.TotalTokensMin != 8_000_000 || *c5h.TotalTokensP50 != 14_000_000 || *c5h.TotalTokensMax != 23_000_000 {
		t.Fatalf("unexpected PRO claude 5h community token quantiles: %+v", c5h)
	}

	// 2. 单人桶：min == p50 == max。
	cWk := proClaude.Weekly.Community
	if cWk == nil || *cWk.CostUSDMin != 42.0 || *cWk.CostUSDP50 != 42.0 || *cWk.CostUSDMax != 42.0 {
		t.Fatalf("unexpected single-contributor weekly community quantiles: %+v", cWk)
	}

	// 3. 旧缓存缺失 min/max，仍然保留中位数和四分位数。
	proGem := findTierReport(t, report, "gemini", model.PlanTierPro).FiveHour.Community
	if proGem == nil || proGem.CostUSDMin != nil || *proGem.CostUSDP50 != 15.0 || proGem.CostUSDMax != nil ||
		*proGem.CostUSDP25 != 12 || *proGem.CostUSDP75 != 18 || proGem.TotalTokensMin != nil || proGem.TotalTokensMax != nil {
		t.Fatalf("legacy quartiles must not be presented as min/max: %+v", proGem)
	}

	// 4. 极简旧缓存仅有 p50。
	freeGem := findTierReport(t, report, "gemini", model.PlanTierFree).Weekly.Community
	if freeGem == nil || freeGem.CostUSDMin != nil || *freeGem.CostUSDP50 != 6.5 || freeGem.CostUSDMax != nil ||
		freeGem.TotalTokensMin != nil || freeGem.TotalTokensMax != nil || *freeGem.TotalTokensP50 != 1_200_000 {
		t.Fatalf("legacy p50-only fallback mismatch: %+v", freeGem)
	}

	// 5. collecting 桶不填充 min/p50/max。
	ultraColl := findTierReport(t, report, "claude", model.PlanTierUltra20x).FiveHour.Community
	if ultraColl == nil || ultraColl.Status != "collecting" || ultraColl.CostUSDMin != nil || ultraColl.CostUSDMax != nil || ultraColl.TotalTokensMin != nil || ultraColl.TotalTokensMax != nil {
		t.Fatalf("collecting bucket should omit quantile fields: %+v", ultraColl)
	}

	// 验证 JSON 编码字段名与契约一致。
	encoded, err := json.Marshal(c5h)
	if err != nil {
		t.Fatalf("marshal community estimate: %v", err)
	}
	var wire map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &wire); err != nil {
		t.Fatalf("unmarshal community estimate wire: %v", err)
	}
	for _, key := range []string{"cost_usd_min", "cost_usd_p50", "cost_usd_max", "total_tokens_min", "total_tokens_p50", "total_tokens_max"} {
		if _, ok := wire[key]; !ok {
			t.Fatalf("expected JSON key %q in %s", key, string(encoded))
		}
	}
}

func TestModelAndReasoningLevelBreakdownInEstimateAndSamples(t *testing.T) {
	f := newQuotaValueFixture(t)
	saveTestAccount(t, f.accStore, "acc-r", "reason@example.com", model.TierPro, "")

	t0 := f.nowMS
	reset5h := (t0 + 3*60*60*1000) / 1000
	_ = f.accStore.SaveQuotaSnapshot("acc-r", model.AccountQuotaSnapshot{
		AccountID:  "acc-r",
		Email:      "reason@example.com",
		FetchedAt:  t0,
		PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{
			Family: "gemini",
			Buckets: []model.ModelQuotaInfo{
				{ID: "gemini-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.60, ResetTimeEpochSeconds: &reset5h},
			},
		}},
	})

	// 写入两条同族不同推理等级的官方日志：
	// 1) gemini-3-pro-xhigh（通过模型后缀识别 x_high，高消耗占大头）
	// 2) gemini-3-pro 带 extra_metadata_json.reasoning_level="medium"（通过元数据识别 medium）
	f.insertRichOfficialLog(
		t, "log-r-xhigh", "acc-r", "reason@example.com", "gemini-3-pro-xhigh",
		t0-20*60_000, 1_000, 400_000, 100_000, 100_000, 0, 50_000,
	)
	if _, err := f.actStore.DB().Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, reasoning_tokens, total_tokens,
			model_id, is_official_passthrough, routed_account_id, host_account_email, extra_metadata_json
		) VALUES (?, ?, 'POST', '/v1internal:streamGenerateContent', 200, 800, 100000, 20000, 0, 0, 0, 120000, 'gemini-3-pro', 1, 'acc-r', 'reason@example.com', '{"usage_complete":true,"reasoning_level":"medium"}')`,
		"log-r-med", t0-10*60_000,
	); err != nil {
		t.Fatalf("insert log-r-med: %v", err)
	}

	rep, err := f.svc.BuildReport(context.Background(), false)
	if err != nil {
		t.Fatalf("BuildReport: %v", err)
	}
	proGem := findTierReport(t, rep, "gemini", model.PlanTierPro)
	fh := proGem.FiveHour.Local
	if fh == nil || len(fh.ModelMix) < 2 {
		t.Fatalf("expected >= 2 distinct (model, reasoning_level) entries in ModelMix, got %+v", fh)
	}
	seenLevels := make(map[string]bool)
	for _, m := range fh.ModelMix {
		seenLevels[m.ReasoningLevel] = true
		if strings.Contains(m.DisplayName, "(XHigh)") || strings.Contains(m.DisplayName, "(Medium)") {
			t.Fatalf("DisplayName should not duplicate reasoning suffix: %+v", m)
		}
	}
	if !seenLevels[model.ReasoningLevelXHigh] || !seenLevels[model.ReasoningLevelMedium] {
		t.Fatalf("expected both x_high and medium reasoning levels in ModelMix, got %+v", fh.ModelMix)
	}
	if len(fh.Samples) != 1 || len(fh.Samples[0].Models) < 2 {
		t.Fatalf("expected sample evidence with >= 2 model/reasoning entries, got %+v", fh.Samples)
	}
	if fh.Samples[0].Models[0].ReasoningLevel != model.ReasoningLevelXHigh {
		t.Fatalf("expected highest-cost sample model to be x_high, got %+v", fh.Samples[0].Models)
	}
}
