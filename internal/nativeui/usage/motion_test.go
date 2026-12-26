package usage

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 使用测试窗口的虚拟时钟，检查原生帧上的金额和柱高。第一次挂载即显示全值。
func TestUsageMotionAndReducedMotion(t *testing.T) {
	const first = "08:00"
	stats := func(cost, price float64) *snapshot {
		return &snapshot{query: query{period: "1d"}, UsageStats: &model.UsageStats{
			TotalCalls: 2, TotalTokens: 120, EstimatedCostUsd: cost, CnyRate: 7,
			DailyBuckets: []model.DailyUsageBucket{
				{Date: first, CallCount: 1, TotalTokens: 20, CostUsd: price},
				{Date: "09:00", CallCount: 1, TotalTokens: 100, CostUsd: 100},
			},
		}}
	}
	tt, d := mountContent(t, false, stats(120, 20), nil)
	if d.values["cost"] != 840 || d.plotHeights[first] != 20.4 {
		t.Fatalf("初次挂载显示异常 %v %v", d.values["cost"], d.plotHeights)
	}
	d.data.Set(stats(180, 80))
	tt.Advance(105 * time.Millisecond)
	if cost := d.values["cost"]; cost <= 840 || cost >= 1260 {
		t.Fatalf("金额未过渡 %v", cost)
	}
	if h := d.plotHeights[first]; h <= 20.4 || h >= 81.6 {
		t.Fatalf("柱高未过渡 %v", h)
	}
	tt.Advance(140 * time.Millisecond)
	if math.Abs(d.plotHeights[first]-81.6) > .01 || d.values["cost"] >= 1260 {
		t.Fatalf("柱高应先于金额落位 %v %v", d.values["cost"], d.plotHeights)
	}
	tt.Advance(200 * time.Millisecond)
	if d.values["cost"] != 1260 {
		t.Fatalf("金额未落位 %v", d.values["cost"])
	}
	tt.SetReduceMotion(true)
	d.data.Set(stats(120, 20))
	tt.Frame()
	if d.values["cost"] != 840 || d.plotHeights[first] != 20.4 {
		t.Fatal("减少动态时必须直接显示目标数值")
	}
}

func TestCollapsedSlotPointerReadout(t *testing.T) {
	var buckets []model.DailyUsageBucket
	for i := range 6 {
		b := model.DailyUsageBucket{Date: time.Date(2026, 1, 1, i, 0, 0, 0, time.UTC).Format("15:04")}
		if i == 0 || i == 5 {
			b.CallCount = 1
			b.TotalTokens = 20
			b.CostUsd = 1
		}
		buckets = append(buckets, b)
	}
	tt, d := mountContent(t, false, &snapshot{query: query{period: "1d"}, UsageStats: &model.UsageStats{DailyBuckets: buckets, TotalCalls: 2, TotalTokens: 40, EstimatedCostUsd: 2}}, nil)
	if !tt.HasText("05:00") {
		t.Fatal("并列峰值应显示较晚的时段")
	}
	var plot ui.Rect
	for _, element := range tt.AccessAll() {
		if element.Name == d.T("usageWbTrendHourlyTitle") && element.Bounds.H == chartHeight {
			plot = element.Bounds
		}
	}
	if plot.W <= axisLeft+axisRight {
		t.Fatal("没有找到原生趋势图")
	}
	middle := ui.Point{X: plot.X + axisLeft + (plot.W-axisLeft-axisRight)/2, Y: plot.Y + plotHeight/2}
	tt.MoveTo(middle)
	if !tt.HasText(d.T("usageWbTrendIdleGapTooltip", "range", "01–04", "count", "4")) {
		t.Fatalf("折叠槽悬停未命中 %q", tt.Texts())
	}
	tt.ClickAt(middle)
	if d.fold.Peek() || !tt.HasText(d.T("usageWbTrendFoldIdle")) {
		t.Fatal("点击折叠槽应展开全部时段")
	}
}
