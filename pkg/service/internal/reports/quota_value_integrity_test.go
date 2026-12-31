package reports

import (
	"fmt"
	"math"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

func (f *quotaValueTestFixture) commitGeminiQuota(t *testing.T, id string, reset int64, remaining float64) {
	t.Helper()
	snap := model.AccountQuotaSnapshot{
		AccountID: id, FetchedAt: f.nowMS, PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{{
			ID: "gemini-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: remaining, ResetTimeEpochSeconds: &reset,
		}}}},
	}
	if err := f.accStore.SaveQuotaSnapshot(id, snap); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.ProcessAccountQuotaCommit(t.Context(), id); err != nil {
		t.Fatal(err)
	}
}

func TestQuotaCommunityRequiresCompleteUsageAndPublicPricing(t *testing.T) {
	f := newQuotaValueFixture(t)
	prices := f.svc.standardPublicPricingSnapshot()
	rec := quotaledger.QuotaCapacityWindowRecord{
		AccountID: "pro", Family: "gemini", Window: model.QuotaWindowFiveHour,
		CapturedPlanTier: model.PlanTierPro, CapturedTierSource: model.PlanTierSourceInferred,
		ReqCount: 10, CleanDeltaFraction: .2, SealedAtMS: f.nowMS,
		ModelBuckets: map[string]*quotaledger.QuotaModelContextBucket{
			"known": {ModelID: "gemini-3-pro", PricingKeys: []string{"google/gemini-3-pro"}, ReqCount: 10, InputTokens: 1_000_000},
		},
	}
	if s, ok := f.svc.buildCommunityUploadSample(rec, prices); !ok || s.FullCostUSD != 10 {
		t.Fatalf("expected fully priced sample at $10, got %+v", s)
	}
	// 旧版台账可能保留了只有部分用量的请求，即使每个已知 Token 都有价格。
	rec.IncompleteCalls = 1
	if _, ok := f.svc.buildCommunityUploadSample(rec, prices); ok {
		t.Error("incomplete calls passed community admission")
	}
	rec.IncompleteCalls = 0
	rec.DirtyReasons = []string{dirtyReasonIncompleteUsage}
	if _, ok := f.svc.buildCommunityUploadSample(rec, prices); ok {
		t.Error("window with missing usage passed community admission")
	}
	rec.DirtyReasons = nil
	rec.ReqCount++
	rec.ModelBuckets["unknown"] = &quotaledger.QuotaModelContextBucket{ModelID: "unknown", ReqCount: 1, OutputTokens: 10_000}
	if _, ok := f.svc.buildCommunityUploadSample(rec, prices); ok {
		t.Error("partially priced sample passed community admission")
	}
}

func TestQuotaIsolatesIncompleteIntervals(t *testing.T) {
	const id, email, mid = "usage", "usage@example.org", "gemini-3-pro"
	for _, tc := range []struct {
		name  string
		input int64
		cold  bool
	}{
		{"missing", 0, false},
		{"partial", 120_000, false},
		{"backfill", 0, true},
		{"partial backfill", 120_000, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newQuotaValueFixture(t)
			saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
			reset := (f.nowMS + fiveHourWindowMS) / 1000
			if !tc.cold {
				f.commitGeminiQuota(t, id, reset, 1)
			}
			// 五条完整请求和五条缺失用量的请求共享一次扣减，无法单独归属。
			for i := range 10 {
				key := fmt.Sprintf("req-%d", i)
				at := f.nowMS + int64(i+1)*1000
				if i < 5 {
					f.insertOfficialLog(t, key, id, email, mid, at, 200, 120_000, 30_000, 0)
					continue
				}
				f.insertOfficialLog(t, key, id, email, mid, at, 200, tc.input, 0, 0)
				meta := fmt.Sprintf(`{"usage_complete":false,"quota_snapshot_at":%d,"quota_5h_remaining":1}`, f.nowMS/1000)
				if _, err := f.actStore.DB().Exec("UPDATE activity_logs SET extra_metadata_json=? WHERE id=?", meta, key); err != nil {
					t.Fatal(err)
				}
			}
			f.nowMS += 60_000
			f.commitGeminiQuota(t, id, reset, .8)
			tier := f.quotaPro(t)
			if w := tier.FiveHour.Local; w.SampleWindowCount != 0 {
				t.Errorf("incomplete interval counted as $%.2f", w.EstimatedCostUSD)
			}
			if p := tier.Accounts[0].CurrentFiveHour.Pending; p == nil || p.Reason != "incomplete_usage" {
				t.Errorf("missing reason for unusable interval: %+v", p)
			}
			// 有效区间独立入样，非生成请求、明确的零用量和其他模型池的缺失记录不影响估值。
			for i := range 5 {
				f.insertOfficialLog(t, fmt.Sprintf("ok-%d", i), id, email, mid, f.nowMS+1000, 500, 120_000, 30_000, 0)
			}
			f.insertOfficialLog(t, "zero", id, email, mid, f.nowMS+1000, 500, 0, 0, 0)
			f.insertOfficialLog(t, "other", id, email, "claude-sonnet-4-6", f.nowMS+1000, 500, 0, 0, 0)
			f.insertOfficialLog(t, "check", id, email, mid, f.nowMS+1000, 500, 0, 0, 0)
			if _, err := f.actStore.DB().Exec(`UPDATE activity_logs SET extra_metadata_json='{"usage_complete":false}',
				path=CASE WHEN id='check' THEN '/v1internal:countTokens' ELSE path END WHERE id IN ('other','check')`); err != nil {
				t.Fatal(err)
			}
			f.nowMS += 60_000
			f.commitGeminiQuota(t, id, reset, .7)
			w := f.quotaPro(t).FiveHour.Local
			if len(w.Samples) != 1 || w.Samples[0].RequestCount != 5 || math.Abs(w.EstimatedCostUSD-30) > 1e-6 || w.Samples[0].ConsumedPercent != 10 {
				t.Fatalf("want only complete 10%% interval, got %+v", w.Samples)
			}
		})
	}
}

func TestQuotaOutliersRespectObservationWeight(t *testing.T) {
	sample := func(full, delta float64) evaluatedLocalSample {
		return evaluatedLocalSample{FullCostUSD: full, FullTokens: full * 500_000, CleanDelta: delta, Weight: delta * liveActiveWeightFactor}
	}
	short := []evaluatedLocalSample{sample(20, .05), sample(20.1, .05), sample(20.2, .05)}
	long := []evaluatedLocalSample{sample(30, .95), sample(30.1, .95)}
	// 第五条刚好触发异常过滤。三条短记录仅占总观测权重的 7.3%。
	for _, rows := range [][]evaluatedLocalSample{append(short, long...), append(long, short...)} {
		w := aggregateLocalWindowSamples(rows, len(rows), nil)
		if w.SampleWindowCount != 5 || math.Abs(w.EstimatedCostUSD-30.04210526) > 1e-6 || w.Confidence != "low" || w.ConfidenceReason != model.QuotaReasonCostSpread {
			t.Errorf("dropped long observations or hid disagreement: n=%d full=%.4f confidence=%s", w.SampleWindowCount, w.EstimatedCostUSD, w.Confidence)
		}
	}
	// 多数权重和多数记录一致时，仍剔除两侧的异常值。
	rows := []evaluatedLocalSample{sample(1, .05), sample(30, .8), sample(30.1, .7), sample(30.2, .9), sample(300, .1)}
	if w := aggregateLocalWindowSamples(rows, len(rows), nil); w.SampleWindowCount != 3 || math.Abs(w.EstimatedCostUSD-30.1) > .1 {
		t.Fatalf("failed to filter light outliers: n=%d full=%.4f", w.SampleWindowCount, w.EstimatedCostUSD)
	}
}

func TestQuotaConfidenceReflectsSampleQuality(t *testing.T) {
	f := newQuotaValueFixture(t)
	// 五个窗口累计消耗 250%，已知 Token 都能计价。
	records := make([]quotaledger.QuotaCapacityWindowRecord, 5)
	for i := range records {
		records[i] = quotaledger.QuotaCapacityWindowRecord{
			AccountID: "a", Family: "gemini", Window: model.QuotaWindowFiveHour, CapturedPlanTier: model.PlanTierPro,
			CleanDeltaFraction: .5, ReqCount: 10, SealedAtMS: f.nowMS - int64(i)*fiveHourWindowMS,
			ModelBuckets: map[string]*quotaledger.QuotaModelContextBucket{
				"known": {ModelID: "gemini-3-pro", PricingKeys: []string{"google/gemini-3-pro"}, InputTokens: 1_000_000, ReqCount: 10},
			},
		}
	}
	check := func(want string, reason model.QuotaConfidenceReason) {
		t.Helper()
		samples, _, _, _ := f.svc.evaluateSealedSamples(records, nil, nil, f.svc.currentPricingSnapshot(), f.nowMS)
		w := aggregateLocalWindowSamples(samples, 1, nil)
		if w.ConfidenceReason != reason {
			t.Errorf("reason = %q, want %q", w.ConfidenceReason, reason)
		}
		if w.Confidence != want || w.EstimatedCostUSD != 4 || w.SampleWindowCount != 5 || w.PricingCoverageRatio != 1 {
			t.Errorf("want %s at $4 with full pricing coverage, got %s at $%.2f coverage=%.2f", want, w.Confidence, w.EstimatedCostUSD, w.PricingCoverageRatio)
		}
	}
	check("high", "")
	records[0].IncompleteCalls = 1
	check("medium", model.QuotaReasonLowerBound)
	for i := range records {
		records[i].IncompleteCalls = 10
	}
	check("low", model.QuotaReasonLowerBound)
	// 仅重启跳过的空白段不污染干净段，干净段充分收敛时不应永久锁死在校准中。
	for i := range records {
		records[i].IncompleteCalls = 0
		records[i].DirtyDeltaFraction = .35
		records[i].DirtyReasons = []string{dirtyReasonProcessRestartGap}
	}
	check("high", "")
	// 真正的未匹配外部消耗或残缺记录仍须降级为低置信度。
	for dirty, reason := range map[string]model.QuotaConfidenceReason{
		dirtyReasonExternalConsumption: model.QuotaReasonUnmatchedUsage,
		dirtyReasonIncompleteUsage:     model.QuotaReasonMissingInterval,
	} {
		for i := range records {
			records[i].IncompleteCalls = 0
			records[i].DirtyDeltaFraction = .35
			records[i].DirtyReasons = []string{dirtyReasonProcessRestartGap, dirty}
		}
		check("low", reason)
	}
}

func TestQuotaConfidenceReflectsDispersionAndWeight(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		cost, tokens, weights []float64
		want                  string
		reason                model.QuotaConfidenceReason
	}{
		{"one window", []float64{30}, nil, nil, "low", model.QuotaReasonFewWindows},
		{"similar", []float64{29, 30, 31}, nil, nil, "medium", model.QuotaReasonFewWindows},
		{"different prices", []float64{15, 30, 45}, nil, nil, "low", model.QuotaReasonCostSpread},
		{"different token mixes", []float64{30, 30, 30}, []float64{1e6, 3e6, 5e6}, nil, "low", model.QuotaReasonTokenSpread},
		{"one dominant sample", []float64{30, 30, 30}, nil, []float64{.9, .05, .05}, "low", model.QuotaReasonConcentrated},
		{"small spans", []float64{98.07, 128.34}, nil, []float64{.1466, .1685}, "low", model.QuotaReasonSmallSpan},
		{"weekly spread", []float64{128.34, 98.07}, []float64{382702684, 209236939}, []float64{.1685, .1466}, "low", model.QuotaReasonTokenSpread},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := make([]evaluatedLocalSample, len(tc.cost))
			for i, usd := range tc.cost {
				delta, tokens := .5, 3e6
				if tc.weights != nil {
					delta = tc.weights[i]
				}
				if tc.tokens != nil {
					tokens = tc.tokens[i]
				}
				rows[i] = evaluatedLocalSample{FullCostUSD: usd, FullTokens: tokens, Weight: delta, CleanDelta: delta}
			}
			w := aggregateLocalWindowSamples(rows, len(rows), nil)
			if w.Confidence != tc.want || w.ConfidenceReason != tc.reason {
				t.Errorf("confidence = %q (%s), want %q (%s)", w.Confidence, w.ConfidenceReason, tc.want, tc.reason)
			}
		})
	}
}

func TestQuotaExpiredWindowRemainsVisibleUntilSealed(t *testing.T) {
	const id, email = "expiry", "expiry@example.org"
	f := newQuotaValueFixture(t)
	saveTestAccount(t, f.accStore, id, email, model.TierPro, "")
	reset := (f.nowMS + fiveHourWindowMS) / 1000
	f.commitGeminiQuota(t, id, reset, 1)
	for i := range 5 {
		f.insertOfficialLog(t, fmt.Sprintf("r%d", i), id, email, "gemini-3-pro", f.nowMS+1000, 500, 120_000, 30_000, 0)
	}
	f.nowMS += 60_000
	f.commitGeminiQuota(t, id, reset, .8)
	check := func(live bool) {
		t.Helper()
		w := f.quotaPro(t).FiveHour.Local
		if len(w.Samples) != 1 || w.IncludesLiveWindow != live || math.Abs(w.EstimatedCostUSD-15) > 1e-6 {
			t.Fatalf("want one $15 sample (live=%t), got n=%d live=%t $%.2f", live, len(w.Samples), w.IncludesLiveWindow, w.EstimatedCostUSD)
		}
	}
	check(true)
	f.nowMS = reset * 1000
	check(false)
	f.nowMS += 60_000
	check(false)
	if l := f.svc.Ledger.Snapshot(); len(l.SealedWindows) != 0 || len(l.PendingCommunitySamples) != 0 {
		t.Fatal("reading the report must not seal or upload a window")
	}
	f.commitGeminiQuota(t, id, reset+fiveHourWindowMS/1000, 1)
	check(false)
	if l := f.svc.Ledger.Snapshot(); len(l.SealedWindows) != 1 || len(l.PendingCommunitySamples) != 1 {
		t.Fatal("expected exactly one sealed sample and one upload after refresh")
	}
}
