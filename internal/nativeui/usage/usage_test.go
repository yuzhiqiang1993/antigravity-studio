package usage

import (
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 只挂载内容，不订阅事件或启动任务。样本数据仅用于内存中的控件交互。
func mountContent(t *testing.T, private bool, stats *snapshot, report *model.QuotaValueEstimateReport) (*ui.Tester, *dashboard) {
	t.Helper()
	var d *dashboard
	tt := ui.NewTester(func() {
		p := kit.NewPage(nil, nil, "zh-CN", private, nil)
		d = newDashboard(p)
		d.data = ui.NewSignal(stats)
		d.report = ui.NewSignal(report)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(d.content)
	}, 1080, 700)
	t.Cleanup(func() {
		defer tt.Close()
		if reads := tt.Untracked(); len(reads) != 0 {
			t.Errorf("untracked: %v", reads)
		}
	})
	return tt, d
}

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("%s: %v, %q", label, err, tt.Texts())
	}
	tt.Advance(200 * time.Millisecond)
}

func TestUsageSelectionAndPricingDraft(t *testing.T) {
	b := model.UsageModelBucket{ID: "aa", DisplayName: "Sample", Calls: 4, TotalTokens: 12, Input: 12, PricingStatus: "unpriced", PricingTargetKey: "route/group", PricingResponseKey: "route/model"}
	v := &snapshot{query: query{period: "1d"}, UsageStats: &model.UsageStats{
		TotalCalls: 4, TotalTokens: 12, TotalInput: 12, UnpricedCalls: 4, ModelBuckets: []model.UsageModelBucket{b},
		DailyBuckets: []model.DailyUsageBucket{{Date: "13:00", CallCount: 4, TotalTokens: 12, InputTokens: 12}},
	}}
	tt, d := mountContent(t, false, v, nil)
	for _, key := range []string{"usageSubViewOverview", "commonRefresh", "usageWbDimInput", "usageWbTrendHourlyTitle", "usageWbLedgerTabModel"} {
		r, ok := tt.Find(d.T(key))
		if !ok || r.X < 0 || r.X+r.W > 1080 || r.Y < 0 || r.Y+r.H > 700 {
			t.Errorf("%s outside content area", key)
		}
	}
	click(t, tt, d.T("usageWbDimInput"))
	if d.focus.Peek() != 0 || !tt.HasText(d.T("usageWbDimensionFocusActive", "label", d.T("usageWbDimInput"))) {
		t.Fatal("dimension not selected")
	}
	click(t, tt, d.T("usageTimeRangeCustom"))
	click(t, tt, d.T("usageFollowNowLabel"))
	click(t, tt, d.T("commonCancel"))
	click(t, tt, d.T("usageModelAll"))
	click(t, tt, d.T("usageFilterSelectMatched"))
	if !tt.HasText(d.T("usageFilterSelectedReset", "count", "1")) {
		t.Fatal("batch selection")
	}
	click(t, tt, d.T("commonCancel"))
	if len(d.selection.Peek().models) > 0 {
		t.Fatal("cancel committed selection")
	}
	click(t, tt, d.T("usageWbSetupPricingAction"))
	click(t, tt, d.T("usagePricingModeCustom"))
	click(t, tt, d.T("usagePricingSaveApply"))
	if !tt.HasText(d.T("usagePricingValidationCustomRequired")) {
		t.Fatal("empty rules must be rejected")
	}
	editor := d.edit.Peek()
	click(t, tt, d.T("usagePricingFieldInput"))
	if active, _ := tt.TextInputActive(); !active {
		t.Fatal("unit price field not focused")
	}
	tt.Type("0")
	click(t, tt, d.T("usagePricingScopeResponse", "key", "model"))
	click(t, tt, d.T("usagePricingModeFree"))
	click(t, tt, d.T("usagePricingScopeBinding", "key", "group"))
	payload, problem := editor.drafts[0].payload()
	if problem != "" || payload.Input == nil || *payload.Input != 0 || payload.Output != nil || editor.drafts[1].mode.Peek() != freeMode {
		t.Fatal("scope change lost rates or turned missing price into zero")
	}
}

func TestSampleIdentityAndPrivacy(t *testing.T) {
	const email = "someone@private.example"
	local := &model.QuotaWindowValueEstimate{Status: "low_sample", SampleWindowCount: 1, IncludesLiveWindow: true, EstimatedCostUSD: 12,
		Samples: []model.QuotaWindowSampleEvidence{{AccountID: "a", Email: email, ConsumedPercent: 25, ObservedCostUSD: 3, ProjectedFullCostUSD: 12}}}
	tier := model.QuotaTierValueEstimate{TierKey: model.PlanTierPro, AccountCount: 1, FiveHourSupported: true, FiveHourUnitsPerWeek: 4.8, FiveHour: model.QuotaWindowDualEstimate{Local: local}}
	report := &model.QuotaValueEstimateReport{Families: []model.QuotaValueFamilyReport{{Family: "gemini", Tiers: []model.QuotaTierValueEstimate{tier}}}}
	for _, private := range []bool{false, true} {
		t.Run(map[bool]string{true: "private", false: "normal"}[private], func(t *testing.T) {
			tt, d := mountContent(t, private, &snapshot{UsageStats: &model.UsageStats{}}, report)
			click(t, tt, d.T("quotaValueEntryViewAction"))
			if !tt.HasText(d.T("quotaValueWeeklyFiveHourMultiple", "count", "4.8")) {
				t.Fatal("paired ratio not rendered")
			}
			click(t, tt, d.T("quotaValueSamplesTitleFiveHour"))
			if tt.HasText("someone") || !tt.HasText("som***ne@private.example") {
				t.Fatalf("bad initial disclosure: %q", tt.Texts())
			}
			if private {
				if tt.HasText(d.T("quotaValueSamplesShowEmail")) || !tt.HasText(d.T("quotaValueSamplesPrivacyLockedTooltip")) {
					t.Fatal("email reveal available")
				}
				return
			}
			click(t, tt, d.T("quotaValueSamplesShowEmail"))
			if !tt.HasText(email) {
				t.Fatal("opt-in disclosure failed")
			}
			click(t, tt, d.T("commonClose"))
			click(t, tt, d.T("quotaValueSamplesTitleFiveHour"))
			if tt.HasText(email) {
				t.Fatal("email disclosure leaked to next dialog")
			}
		})
	}
}

func TestQuotaEntryDestination(t *testing.T) {
	pro := model.QuotaTierValueEstimate{TierKey: model.PlanTierPro, AccountCount: 1, FiveHourSupported: true}
	pro.Weekly.Local = &model.QuotaWindowValueEstimate{Status: "ready", EstimatedCostUSD: 20}
	free := model.QuotaTierValueEstimate{TierKey: model.PlanTierFree, AccountCount: 1}
	report := &model.QuotaValueEstimateReport{Families: []model.QuotaValueFamilyReport{{Family: "claude", Tiers: []model.QuotaTierValueEstimate{pro, free}}}}
	p := &kit.Page{Lang: "en-US"}
	if key, parts := entrySummary(p, report, 0, model.PlanTierFree, 0); key != model.PlanTierFree || len(parts) != 0 {
		t.Fatal("账号页不得跨池展示估值")
	}
	if key, parts := entrySummary(p, report, 1, model.PlanTierUltra20x, 0); key != model.PlanTierPro || len(parts) != 1 {
		t.Fatal("没有该档账号时应选择本池默认档位")
	}
	var target kit.Destination
	tt := ui.NewTester(func() {
		p.Jump = func(tab string, dest kit.Destination) {
			if tab != "usage" {
				t.Fatalf("跳转到了 %s", tab)
			}
			target = dest
		}
		QuotaEntry(p, report, 1, model.PlanTierFree)
	}, 800, 100)
	defer tt.Close()
	click(t, tt, p.T("quotaValueEntryLabel"))
	p.Destination = target
	d := newDashboard(p)
	if d.tab.Peek() != 1 || d.family.Peek() != 1 || d.tier.Peek() != model.PlanTierFree {
		t.Fatalf("入口没有保留模型池和档位 %+v", target)
	}
	if got := pickTier(tiersFor(report, 1), model.PlanTierUltra20x); got.TierKey != model.PlanTierUltra20x {
		t.Fatal("明确指定的档位被覆盖")
	}
}

func TestArchivedPricingResetConfirmation(t *testing.T) {
	v := &snapshot{UsageStats: &model.UsageStats{}, prices: map[string]model.ModelPricingOverride{"vendor/archive": {Mode: "free"}}}
	tt, d := mountContent(t, false, v, nil)
	click(t, tt, d.T("usagePricingOverridesCount", "count", "1"))
	click(t, tt, d.T("usagePricingConfigureBtn"))
	if !tt.HasText("vendor/archive") || !tt.HasText(d.T("usagePricingFreeDesc")) {
		t.Fatal("未选中原有规则")
	}
	click(t, tt, d.T("usagePricingResetDefault"))
	if !tt.HasText(d.T("commonConfirm")) {
		t.Fatal("恢复默认缺少确认")
	}
	click(t, tt, d.T("commonCancel"))
	if !tt.HasText(d.T("usagePricingFreeDesc")) || d.edit.Peek() == nil {
		t.Fatal("取消确认不应丢失草稿")
	}
}

func TestPriceEditorKeepsFilterAndShowsValidation(t *testing.T) {
	v := &snapshot{UsageStats: &model.UsageStats{}, prices: map[string]model.ModelPricingOverride{
		"archive-a": {Mode: "free"}, "archive-b": {Mode: "custom", Input: new(2.0)},
	}}
	tt, d := mountContent(t, false, v, nil)
	tt.Resize(860, 540)
	tt.Frame()
	click(t, tt, d.T("usagePricingOverridesCount", "count", "2"))
	tt.Type("archive-b")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(300 * time.Millisecond)
	if e := d.edit.Peek(); e == nil || e.drafts[0].key != "archive-b" {
		t.Fatal("未打开唯一匹配的计价规则")
	}
	click(t, tt, d.T("usagePricingFieldInput"))
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("-2")
	click(t, tt, d.T("usagePricingSaveApply"))
	warning, ok := tt.Find(d.T("usagePricingValidationNegative"))
	button, _ := tt.Find(d.T("usagePricingSaveApply"))
	if !ok || warning.Empty() || warning.Y+warning.H > button.Y || button.Y+button.H > 540 {
		t.Fatal("错误提示和提交操作必须同时可见", warning, button)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText(d.T("commonDiscardChanges")) {
		t.Fatal("意外关闭计价草稿未确认")
	}
	click(t, tt, d.T("commonCancel"))
	if d.edit.Peek() == nil || d.edit.Peek().drafts[0].rates[0].Peek() != "-2" {
		t.Fatal("取消后未保留输入")
	}
	click(t, tt, d.T("commonCancel"))
	if d.rules.Peek() == nil || !tt.HasText("archive-b") || tt.HasText("archive-a") {
		t.Fatal("取消编辑丢失规则筛选")
	}
}

func TestProjectToSession(t *testing.T) {
	v := &snapshot{UsageStats: &model.UsageStats{
		TotalCalls: 2, TotalTokens: 20, TotalConversations: 1,
		ProjectBuckets: []model.UsageProjectBucket{{Name: "sample-workspace", WorkspacePath: "demo", Calls: 2, TotalTokens: 20, SessionCount: 1}},
		SessionBuckets: []model.UsageSessionBucket{{ID: "s-1", Title: "example-session", WorkspacePath: "demo", Source: "ide", Calls: 2, TotalTokens: 20}},
	}}
	tt, d := mountContent(t, false, v, nil)
	var opened string
	d.Jump = func(tab string, target kit.Destination) {
		if tab != "sessions" {
			t.Fatalf("跳转到了 %s", tab)
		}
		opened = target.SessionID
	}
	click(t, tt, d.T("usageWbLedgerTabProject"))
	click(t, tt, "sample-workspace")
	if !tt.HasText(d.T("usageWbProjectTopSessions")) {
		t.Fatal("项目展开后缺少会话")
	}
	if err := tt.Focus(d.T("usageWbSessionOpenAction")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	click(t, tt, d.T("usageWbSessionOpenAction"))
	if opened != "s-1" {
		t.Fatal("项目会话没有传入目标 ID")
	}
	opened = ""
	click(t, tt, d.T("usageWbLedgerTabSession"))
	click(t, tt, d.T("usageWbSessionOpenAction"))
	if opened != "s-1" {
		t.Fatal("账本会话没有传入目标 ID")
	}
}

func TestPrivateLedgerAndRateBoundary(t *testing.T) {
	d := newDashboard(&kit.Page{Private: true, Lang: "en-US"})
	v := &snapshot{UsageStats: &model.UsageStats{
		SessionBuckets: []model.UsageSessionBucket{{ID: "secret-id", Title: "secret-title", WorkspaceName: "secret-name", WorkspacePath: "secret-path", Calls: 1}},
		ProjectBuckets: []model.UsageProjectBucket{{Name: "secret-name", WorkspacePath: "secret-path", Calls: 1}},
	}}
	for _, group := range []int{groupProject, groupSession} {
		e := d.entries(v, group)[0]
		if strings.Contains(e.title+e.detail, "secret") {
			t.Fatal("private label exposed")
		}
	}
	for _, invalid := range []string{"NaN", "+Inf", "-1", "1e999", ""} {
		if _, err := customRates([5]string{invalid}); err == "" {
			t.Fatalf("invalid rate %q accepted", invalid)
		}
	}
	inherited := candidateRates(model.PricingCatalogCandidate{HasOutput: true, Output: 2, HasReasoning: true, ReasoningFromOutput: true, Reasoning: 2})
	if inherited[1] != "2" || inherited[4] != "" {
		t.Fatal("linked reasoning must follow output after a rate change")
	}
}

func TestCommunitySingleContributorAndWeeklyOnly(t *testing.T) {
	low, p25, mid, p75, high := 4., 5., 6., 8., 9.
	community := &model.QuotaCommunityWindowEstimate{Status: "ready", ContributorCount: 1, SampleCount: 2, CostUSDMin: &low, CostUSDP25: &p25, CostUSDP50: &mid, CostUSDP75: &p75, CostUSDMax: &high}
	local := &model.QuotaWindowValueEstimate{Status: "ready", EstimatedCostUSD: 12}
	window := model.QuotaWindowDualEstimate{Local: local, Community: community}
	tiers := []model.QuotaTierValueEstimate{
		{TierKey: model.PlanTierFree, Weekly: window},
		{TierKey: model.PlanTierPro, FiveHourSupported: true, FiveHour: window},
	}
	rows := benchmarkRows(tiers, false)
	if !rows[0].weeklyOnly || !rows[1].available || !rows[1].bounded || rows[1].hasCore || !rows[1].mine || rows[1].low != low || rows[1].high != high {
		t.Fatal("单人样本和本机值应该可见，人数不足 4 人不应启用四分位区间，周额度不能冒充 5 小时额度")
	}
	community.ContributorCount = 4
	rows = benchmarkRows(tiers, false)
	if !rows[1].hasCore || rows[1].p25 != p25 || rows[1].p75 != p75 {
		t.Fatal("满 4 个匿名安装且四分位有序时应启用中间 50% 核心带")
	}
	community.CostUSDMin = nil
	rows = benchmarkRows(tiers, true)
	if !rows[0].available || rows[0].bounded || rows[0].hasCore || !rows[0].mine {
		t.Fatal("缺少边界时只能显示中位数，但仍应保留本机估算对照")
	}
}

func TestTrendAndPendingActivity(t *testing.T) {
	buckets := make([]model.DailyUsageBucket, 10)
	buckets[4].CallCount = 1
	buckets[5].TotalTokens = 1
	slots := foldIdle(plotData(buckets, "1d", time.Time{}))
	if len(slots) != 4 || slots[0].gap != 4 || slots[1].calls != 1 || slots[2].tokens != 1 || slots[3].gap != 4 {
		t.Fatalf("active unpriced records collapsed: %+v", slots)
	}
	accounts := []model.QuotaAccountWindowSample{
		{CurrentWeekly: &model.QuotaWindowLiveSnapshot{ObservedTokens: 1, Pending: &model.QuotaEstimateProgress{Percent: 20, RequiredPercent: 80}}},
		{CurrentWeekly: &model.QuotaWindowLiveSnapshot{ObservedTokens: 2, Pending: &model.QuotaEstimateProgress{Percent: 4, RequiredPercent: 5}}},
	}
	a := liveActivity(accounts, true)
	if a.tokens != 3 || a.pending != accounts[1].CurrentWeekly.Pending {
		t.Fatal("per-account thresholds mixed")
	}
}
