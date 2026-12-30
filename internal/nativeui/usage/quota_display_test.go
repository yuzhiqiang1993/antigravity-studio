package usage

import (
	"math"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestQuotaSampleAmountNeverRaisesLowerBound(t *testing.T) {
	for _, tc := range []struct {
		usd      float64
		currency int
		want     string
	}{
		{71.589, 0, "≥ $71.58"},
		{.29, 0, "≥ $0.29"},
		{.00899, 0, "≥ $0.0089"},
		{1.001, 1, "≥ ¥7.25"},
	} {
		if got := newMoney(7.25, tc.currency).sampleAmount(tc.usd, true); got != tc.want {
			t.Errorf("sample amount %s, want %s", got, tc.want)
		}
	}
}

func TestQuotaEstimateExplainsBoundsAndConfidence(t *testing.T) {
	five := &model.QuotaWindowValueEstimate{
		Status: "ready", Confidence: "medium", SampleWindowCount: 3, IncludesLiveWindow: true,
		EstimatedCostUSD: 30.5307, CostUSDP25: new(30.05), CostUSDP75: new(30.76),
		CostLowerBound: true, PricingCoverageRatio: 1, EstimatedTotalTokens: 88997437,
		TokenBreakdown: model.QuotaValueTokenBreakdown{Input: 6314791, CacheRead: 82232689, Output: 271810, Reasoning: 178146},
		ModelMix:       make([]model.QuotaValueModelShare, 5),
		Samples: []model.QuotaWindowSampleEvidence{
			{AccountID: "a", ObservedCostUSD: 28.889, CostLowerBound: true, ProjectedFullCostUSD: 30.004},
			{AccountID: "b", ObservedCostUSD: 21.63},
			{AccountID: "c", ObservedCostUSD: 21.07},
		},
	}
	week := &model.QuotaWindowValueEstimate{
		Status: "ready", Confidence: "low", SampleWindowCount: 2, EstimatedCostUSD: 113.1749,
		CostUSDP25: new(98.07), CostUSDP75: new(128.31), EstimatedTotalTokens: 295804887,
		Samples: []model.QuotaWindowSampleEvidence{
			{AccountID: "a", ProjectedFullCostUSD: 128.34, ProjectedFullTokens: 209236939},
			{AccountID: "b", ProjectedFullCostUSD: 98.07, ProjectedFullTokens: 382702684},
		},
	}
	tier := model.QuotaTierValueEstimate{TierKey: model.PlanTierPro, AccountCount: 3, FiveHourSupported: true, FiveHourUnitsPerWeek: 3.91}
	tier.FiveHour.Local, tier.Weekly.Local = five, week
	report := &model.QuotaValueEstimateReport{CNYRate: 7.25, Families: []model.QuotaValueFamilyReport{{Family: "gemini", Tiers: []model.QuotaTierValueEstimate{tier}}}}
	tt, d := mountContent(t, true, &snapshot{UsageStats: &model.UsageStats{}}, report)
	d.currency.Set(0)
	click(t, tt, d.T("usageSubViewQuotaValue"))
	tt.Advance(time.Second)
	for _, want := range []string{"$30.53", "$113.17", "可信度中等", "初估", "部分用量缺失", "$30.05–$30.76", "$98.07–$128.34", "2.09 亿–3.83 亿", "样本合计 ≥ $71.58", "前 3 项", "0.5%"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q", want)
		}
	}
	if tt.HasText("共 5 个") || tt.HasExactText("≥") || tt.HasText("≥ $72") {
		t.Error("inflated bound or truncated model count")
	}
	click(t, tt, d.T("quotaValueSamplesTitleFiveHour"))
	if !tt.HasText("≥ $28.88") || !tt.HasText("≈ $30.00") {
		t.Errorf("observed vs projected amounts: %q", tt.Texts())
	}
	click(t, tt, d.T("commonClose"))
	click(t, tt, d.T("usageWbCurrencyCny"))
	tt.Advance(time.Second)
	if !tt.HasExactText("¥221.35") || !tt.HasText("¥711.01–¥930.47") || !tt.HasExactText("≈$30.53") {
		t.Error("currency switch must update the range and preserve cents on the alternate amount")
	}
}

func TestQuotaRulerUsesEachTiersOwnRange(t *testing.T) {
	for _, b := range []benchmark{{low: .5, high: .7}, {low: 10.85, high: 30.86}, {low: 120, high: 151}} {
		if b.position(b.low) != 0 || b.position(b.high) != 1 || math.Abs(b.position((b.low+b.high)/2)-.5) > 1e-8 {
			t.Fatalf("tier does not use full width: %.2f–%.2f", b.low, b.high)
		}
		if b.position(b.low/2) != 0 || b.position(b.high*2) != 1 {
			t.Fatal("local estimate outside observed range must stay on the rail")
		}
	}
}

func TestQuotaRulerLabelsOutOfRangeEstimates(t *testing.T) {
	_, d := mountContent(t, true, &snapshot{UsageStats: &model.UsageStats{}}, nil)
	b := benchmark{low: 10.85, high: 30.86, mine: true}
	for _, tc := range []struct {
		usd  float64
		want string
	}{
		{8, "我的 ≈ $8.00 · 低于本档最低值"},
		{38, "我的 ≈ $38.00 · 高于本档最高值"},
		{30.861, "我的 ≈ $30.86"},
	} {
		b.window.Local = &model.QuotaWindowValueEstimate{EstimatedCostUSD: tc.usd}
		if got := d.mineLabel(b, newMoney(7.25, 0)); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

func TestQuotaIncompleteUsageAndUnpricedTokensHaveDifferentHints(t *testing.T) {
	partial := &model.QuotaWindowValueEstimate{
		Status: "low_sample", Confidence: "low", SampleWindowCount: 1, EstimatedCostUSD: 9.12,
		CostLowerBound: true, PricingCoverageRatio: .95,
	}
	tier := model.QuotaTierValueEstimate{
		TierKey: model.PlanTierPro, AccountCount: 1, FiveHourSupported: true,
		FiveHour: model.QuotaWindowDualEstimate{Local: partial},
		Accounts: []model.QuotaAccountWindowSample{{CurrentWeekly: &model.QuotaWindowLiveSnapshot{
			ConsumedPercent: 20, Pending: &model.QuotaEstimateProgress{Reason: "incomplete_usage"},
		}}},
	}
	report := &model.QuotaValueEstimateReport{Families: []model.QuotaValueFamilyReport{{Family: "gemini", Tiers: []model.QuotaTierValueEstimate{tier}}}}
	tt, d := mountContent(t, true, &snapshot{UsageStats: &model.UsageStats{}}, report)
	click(t, tt, d.T("usageSubViewQuotaValue"))
	if !tt.HasText(d.T("quotaValueMissingPrices")) || !tt.HasText(d.T("quotaValueIncompleteInterval")) {
		t.Fatal("missing price and excluded interval must have separate explanations")
	}
	if tt.HasText(d.T("quotaValueSampleRange")) || tt.HasText(d.T("quotaValueMiddleHalf")) {
		t.Fatal("one sample cannot provide a range")
	}
}

func TestQuotaCommunityDisplaysTierBoundsAndSwitchesWindows(t *testing.T) {
	window := func(low, mid, high float64, count int) model.QuotaWindowDualEstimate {
		return model.QuotaWindowDualEstimate{Community: &model.QuotaCommunityWindowEstimate{
			Status: "ready", ContributorCount: count, SampleCount: count, CostUSDMin: &low, CostUSDP50: &mid, CostUSDMax: &high,
		}}
	}
	free := model.QuotaTierValueEstimate{TierKey: model.PlanTierFree, AccountCount: 1, FiveHourSupported: true, FiveHour: window(.71, .71, .71, 1)}
	pro := model.QuotaTierValueEstimate{TierKey: model.PlanTierPro, AccountCount: 2, FiveHourSupported: true,
		FiveHour: window(10.85, 27.17, 30.86, 45), Weekly: window(51.12, 114.91, 123.69, 22)}
	ultra := model.QuotaTierValueEstimate{TierKey: model.PlanTierUltra5x, FiveHourSupported: true, FiveHour: window(120, 146, 151, 3)}
	report := &model.QuotaValueEstimateReport{CNYRate: 7.25, Families: []model.QuotaValueFamilyReport{{Family: "gemini", Tiers: []model.QuotaTierValueEstimate{free, pro, ultra}}}}
	tt, d := mountContent(t, true, &snapshot{UsageStats: &model.UsageStats{}}, report)
	tt.Resize(1060, 920)
	click(t, tt, d.T("usageSubViewQuotaValue"))
	click(t, tt, d.T("usageWbCurrencyUsd"))
	tt.Advance(time.Second)
	for _, text := range []string{"最低 $10.85", "最高 $30.86", "最低 $120.00", "最高 $151.00", "$0.71（单样本）"} {
		if !tt.HasExactText(text) {
			t.Errorf("missing %s", text)
		}
	}
	if tt.HasText("最低 $0.71") || tt.HasText("最高 $0.71") {
		t.Error("one observation is not an interval")
	}
	click(t, tt, "$0.71（单样本）")
	if d.tier.Peek() != model.PlanTierFree {
		t.Error("clicking the single observation must select Free")
	}
	click(t, tt, "最高 $30.86")
	if d.tier.Peek() != model.PlanTierPro {
		t.Error("clicking the endpoint must select Pro")
	}
	click(t, tt, d.T("quotaValueWindowWeeklyTab"))
	tt.Advance(time.Second)
	if !tt.HasExactText("最低 $51.12") || !tt.HasExactText("最高 $123.69") || tt.HasExactText("最高 $30.86") {
		t.Error("ruler did not switch to weekly samples")
	}
	click(t, tt, d.T("usageWbCurrencyCny"))
	tt.Advance(time.Second)
	if !tt.HasExactText("最低 ¥370.62") || !tt.HasExactText("最高 ¥896.75") || tt.HasText("最高 $") {
		t.Error("endpoint amounts did not follow currency")
	}
}
