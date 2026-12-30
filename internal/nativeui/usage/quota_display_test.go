package usage

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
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
		ConfidenceReason: model.QuotaReasonLowerBound,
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
		ConfidenceReason: model.QuotaReasonTokenSpread,
		CostUSDP25:       new(98.07), CostUSDP75: new(128.31), EstimatedTotalTokens: 295804887,
		Samples: []model.QuotaWindowSampleEvidence{
			{AccountID: "a", ConsumedPercent: 16.85458, ProjectedFullCostUSD: 128.34, ProjectedFullTokens: 209236939},
			{AccountID: "b", ConsumedPercent: 14.66402, ProjectedFullCostUSD: 98.07, ProjectedFullTokens: 382702684},
		},
	}
	tier := model.QuotaTierValueEstimate{TierKey: model.PlanTierPro, AccountCount: 3, FiveHourSupported: true, FiveHourUnitsPerWeek: 3.91}
	tier.FiveHour.Local, tier.Weekly.Local = five, week
	report := &model.QuotaValueEstimateReport{CNYRate: 7.25, Families: []model.QuotaValueFamilyReport{{Family: "gemini", Tiers: []model.QuotaTierValueEstimate{tier}}}}
	tt, d := mountContent(t, true, &snapshot{UsageStats: &model.UsageStats{}}, report)
	d.currency.Set(0)
	click(t, tt, d.T("usageSubViewQuotaValue"))
	tt.Advance(time.Second)
	for _, want := range []string{"$30.53", "$113.17", "基本校准", "校准中", "部分用量缺失", "$30.05–$30.76", "$98.07–$128.34", "2.09 亿–3.83 亿", "样本合计 ≥ $71.58", "前 3 项", "0.5%"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q", want)
		}
	}
	if tt.HasText("共 5 个") || tt.HasExactText("≥") || tt.HasText("≥ $72") {
		t.Error("inflated bound or truncated model count")
	}
	for _, tc := range []struct{ target, want string }{
		{"校准中", "16.85% 和 14.66%"},
		{"校准中", "满额 Token"},
		{"基本校准", "部分请求的用量记录不完整"},
		{"3 个周期 · 含当前", "每个账号的额度周期单独计数"},
		{"中间 50% $30.05–$30.76", "加权"},
		{"样本范围 $98.07–$128.34", "分别按从低到高排列"},
		{"$113.17", "实际扣款"},
	} {
		if err := tt.Hover(tc.target); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if !tt.HasText(tc.want) {
			t.Errorf("hover %q did not explain %q", tc.target, tc.want)
		}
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

func TestQuotaConfidenceHintUsesLocalRecords(t *testing.T) {
	d := &dashboard{Page: &kit.Page{Lang: "zh-CN"}}
	w := &model.QuotaWindowValueEstimate{Confidence: "low"}
	for _, tc := range []struct {
		reason model.QuotaConfidenceReason
		want   string
	}{
		{model.QuotaReasonFewWindows, "可供比较的周期还少"},
		{model.QuotaReasonSmallSpan, "一小部分额度消耗"},
		{model.QuotaReasonConcentrated, "个别周期"},
		{model.QuotaReasonCostSpread, "满额金额相差较大"},
		{model.QuotaReasonTokenSpread, "满额 Token 数相差较大"},
		{model.QuotaReasonMissingInterval, "已跳过这些时段"},
		{model.QuotaReasonUnmatchedUsage, "找不到对应的用量记录"},
		{model.QuotaReasonBackfill, "历史日志补算"},
	} {
		w.ConfidenceReason = tc.reason
		if hint := d.confidenceHint(w); !strings.Contains(hint, tc.want) || strings.Contains(hint, "其他设备") {
			t.Errorf("reason %q: %s", tc.reason, hint)
		}
	}
	if hint := d.confidenceHint(&model.QuotaWindowValueEstimate{Confidence: "high"}); !strings.Contains(hint, "比较接近") {
		t.Errorf("high confidence: %s", hint)
	}
}

func TestQuotaConfidenceLocalizesObservedPercentages(t *testing.T) {
	w := &model.QuotaWindowValueEstimate{Confidence: "low", ConfidenceReason: model.QuotaReasonSmallSpan}
	for _, lang := range model.StudioLanguages() {
		d := &dashboard{Page: &kit.Page{Lang: lang}}
		w.Samples = []model.QuotaWindowSampleEvidence{{ConsumedPercent: 16.85458}}
		one := d.confidenceHint(w)
		w.Samples = append(w.Samples, model.QuotaWindowSampleEvidence{ConsumedPercent: 14.66402})
		pair := d.confidenceHint(w)
		if strings.Count(one, "%") != 1 || strings.Count(pair, "%") != 2 || strings.ContainsAny(one+pair, "{}") {
			t.Errorf("%s: %q / %q", lang, one, pair)
		}
		if lang == "es" && (!strings.Contains(pair, "16,85") || !strings.Contains(pair, "14,66")) {
			t.Errorf("Spanish decimal separator: %q", pair)
		}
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

func TestQuotaRulerLabelsZonesAndKeepsPinsInsideSegments(t *testing.T) {
	_, d := mountContent(t, true, &snapshot{UsageStats: &model.UsageStats{}}, nil)
	m := newMoney(7.25, 0)

	// 1. 满 4 人四分位模式：验证五段区间判定与段内几何约束（避免贴近 P25/P75 边界时视觉歧义）。
	core := benchmark{bounded: true, hasCore: true, mine: true, low: 10.01, p25: 15.93, mid: 27.58, p75: 29.97, high: 30.57}
	for _, tc := range []struct {
		usd       float64
		wantLabel string
		minX      float64
		maxX      float64
	}{
		{8.00, "我的 ≈ $8.00 · 低于最低", 0, 0},
		{15.80, "我的 ≈ $15.80 · 偏低 25%", .01, .23},
		{27.58, "我的 ≈ $27.58 · 中间 50%", .49, .51},
		{30.38, "我的 ≈ $30.38 · 偏高 25%", .78, .99},
		{30.571, "我的 ≈ $30.57 · 偏高 25%", .78, .99},
		{38.00, "我的 ≈ $38.00 · 高于最高", 1, 1},
	} {
		core.window.Local = &model.QuotaWindowValueEstimate{EstimatedCostUSD: tc.usd}
		if got := d.mineLabel(core, m); got != tc.wantLabel {
			t.Errorf("core %.3f label = %q, want %q", tc.usd, got, tc.wantLabel)
		}
		if x := core.minePosition(m); x < tc.minX || x > tc.maxX {
			t.Errorf("core %.3f pos = %.4f, want in [%.2f, %.2f]", tc.usd, x, tc.minX, tc.maxX)
		}
	}

	// 2. 不足 4 人的线性范围模式：直接按中位数与边界判定，不虚构四分位。
	linear := benchmark{bounded: true, mine: true, low: 10.85, mid: 22.00, high: 30.86}
	for _, tc := range []struct {
		usd  float64
		want string
	}{
		{8.00, "我的 ≈ $8.00 · 低于最低"},
		{15.00, "我的 ≈ $15.00 · 低于中位"},
		{22.20, "我的 ≈ $22.20 · 接近中位"},
		{28.00, "我的 ≈ $28.00 · 高于中位"},
		{38.00, "我的 ≈ $38.00 · 高于最高"},
	} {
		linear.window.Local = &model.QuotaWindowValueEstimate{EstimatedCostUSD: tc.usd}
		if got := d.mineLabel(linear, m); got != tc.want {
			t.Errorf("linear %.2f label = %q, want %q", tc.usd, got, tc.want)
		}
	}
}

func TestQuotaIncompleteUsageAndUnpricedTokensHaveDifferentHints(t *testing.T) {
	partial := &model.QuotaWindowValueEstimate{
		Status: "low_sample", Confidence: "low", SampleWindowCount: 1, EstimatedCostUSD: 9.12,
		ConfidenceReason: model.QuotaReasonLowerBound,
		CostLowerBound:   true, PricingCoverageRatio: .95,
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
	if err := tt.Hover(d.T("quotaValueMissingPrices")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText(d.T("quotaValueMissingPricesHint")) || tt.HasText(d.T("quotaValueMissingUsageHint")) {
		t.Fatal("the warning should explain the missing prices, not missing usage")
	}
}

func TestQuotaCommunityDisplaysTierBoundsAndSwitchesWindows(t *testing.T) {
	window := func(low, p25, mid, p75, high float64, count int) model.QuotaWindowDualEstimate {
		return model.QuotaWindowDualEstimate{Community: &model.QuotaCommunityWindowEstimate{
			Status: "ready", ContributorCount: count, SampleCount: count,
			CostUSDMin: &low, CostUSDP25: &p25, CostUSDP50: &mid, CostUSDP75: &p75, CostUSDMax: &high,
		}}
	}
	free := model.QuotaTierValueEstimate{TierKey: model.PlanTierFree, AccountCount: 1, FiveHourSupported: true, FiveHour: window(.71, .71, .71, .71, .71, 1)}
	pro := model.QuotaTierValueEstimate{TierKey: model.PlanTierPro, AccountCount: 2, FiveHourSupported: true,
		FiveHour: window(10.85, 15.93, 27.17, 29.97, 30.86, 45), Weekly: window(51.12, 110.20, 114.91, 120.16, 123.69, 22)}
	ultra := model.QuotaTierValueEstimate{TierKey: model.PlanTierUltra5x, FiveHourSupported: true, FiveHour: window(120, 130, 146, 149, 151, 3)}
	report := &model.QuotaValueEstimateReport{CNYRate: 7.25, Families: []model.QuotaValueFamilyReport{{Family: "gemini", Tiers: []model.QuotaTierValueEstimate{free, pro, ultra}}}}
	tt, d := mountContent(t, true, &snapshot{UsageStats: &model.UsageStats{}}, report)
	tt.Resize(1060, 920)
	click(t, tt, d.T("usageSubViewQuotaValue"))
	click(t, tt, d.T("usageWbCurrencyUsd"))
	tt.Advance(time.Second)
	for _, text := range []string{"偏低 25%", "中间 50%", "偏高 25%", "$10.85", "$15.93", "$29.97", "$30.86", "最低 $120.00", "最高 $151.00", "$0.71（单样本）"} {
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
	click(t, tt, "$30.86")
	if d.tier.Peek() != model.PlanTierPro {
		t.Error("clicking the endpoint must select Pro")
	}
	click(t, tt, d.T("quotaValueWindowWeeklyTab"))
	tt.Advance(time.Second)
	if !tt.HasExactText("$51.12") || !tt.HasExactText("$110.20") || !tt.HasExactText("$120.16") || !tt.HasExactText("$123.69") || tt.HasExactText("$30.86") {
		t.Error("ruler did not switch to weekly samples")
	}
	click(t, tt, d.T("usageWbCurrencyCny"))
	tt.Advance(time.Second)
	if !tt.HasExactText("¥370.62") || !tt.HasExactText("¥798.95") || !tt.HasExactText("¥871.16") || !tt.HasExactText("¥896.75") || tt.HasText("$123.69") {
		t.Error("endpoint amounts did not follow currency")
	}
}
