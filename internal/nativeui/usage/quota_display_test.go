package usage

import (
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

func TestQuotaRulerUsesOneScaleAcrossTiers(t *testing.T) {
	pro := benchmark{tier: model.QuotaTierValueEstimate{TierKey: model.PlanTierPro}, low: 10.85, mid: 27.17, high: 30.86, mine: true}
	pro.window.Local = &model.QuotaWindowValueEstimate{EstimatedCostUSD: 30.53}
	ultra := benchmark{tier: model.QuotaTierValueEstimate{TierKey: model.PlanTierUltra5x}, low: 120, mid: 146, high: 151}
	_, high, mid, mine := pro.positions(ultra.high)
	low, _, _, _ := ultra.positions(ultra.high)
	if !(mid < mine && mine < high && high < low) {
		t.Errorf("misleading price positions: median %.2f mine %.2f pro max %.2f ultra min %.2f", mid, mine, high, low)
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
