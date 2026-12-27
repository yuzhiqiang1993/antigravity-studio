package usage

import (
	"image"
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

func TestLedgerRowHoverDoesNotBlinkText(t *testing.T) {
	const name = "grok/grok-4.7"
	stats := &snapshot{query: query{period: "today"}, UsageStats: &model.UsageStats{
		TotalCalls: 9, TotalTokens: 2823900, EstimatedCostUsd: 4.5, CnyRate: 7.2,
		ModelBuckets: []model.UsageModelBucket{
			{ID: "grok-4.7", DisplayName: name, Calls: 9, TotalTokens: 2823900, CostUsd: 4.5, PricingMatched: true},
		},
	}}
	tt, _ := mountContent(t, false, stats, nil)
	tt.Advance(500 * time.Millisecond)

	rowRect, ok := tt.Find(name)
	if !ok {
		t.Fatalf("未找到模型行 %q", name)
	}
	titleRect := ui.Rect{X: rowRect.X + 54, Y: rowRect.Y + 8, W: 140, H: 22}
	chevronRect := ui.Rect{X: rowRect.X + 10, Y: rowRect.Y + 8, W: 20, H: 22}
	inkPixels := func(img *image.RGBA, r ui.Rect) int {
		b := img.Bounds()
		x0, y0 := max(b.Min.X, int(r.X)), max(b.Min.Y, int(r.Y))
		x1, y1 := min(b.Max.X, int(math.Ceil(float64(r.X+r.W)))), min(b.Max.Y, int(math.Ceil(float64(r.Y+r.H))))
		ref := img.RGBAAt(int(rowRect.X+rowRect.W-36), int(rowRect.Y+rowRect.H-4))
		count := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				c := img.RGBAAt(x, y)
				dr, dg, db := int(c.R)-int(ref.R), int(c.G)-int(ref.G), int(c.B)-int(ref.B)
				if dr*dr+dg*dg+db*db > 25*25 {
					count++
				}
			}
		}
		return count
	}

	beforeTitle := inkPixels(tt.Image(), titleRect)
	beforeChevron := inkPixels(tt.Image(), chevronRect)
	if beforeTitle < 20 || beforeChevron < 8 {
		t.Fatalf("悬停前未检测到足够文字或箭头像素: title=%d chevron=%d", beforeTitle, beforeChevron)
	}
	tt.MoveTo(ui.Point{X: rowRect.X + rowRect.W/2, Y: rowRect.Y + rowRect.H/2})
	for step := range 12 {
		img := tt.Image()
		if ti, ci := inkPixels(img, titleRect), inkPixels(img, chevronRect); ti < beforeTitle/2 || ci < beforeChevron/2 {
			t.Fatalf("移入第 %d 帧闪烁消失: title=%d/%d chevron=%d/%d", step, ti, beforeTitle, ci, beforeChevron)
		}
		tt.Advance(16 * time.Millisecond)
	}
	tt.MoveTo(ui.Point{X: 2, Y: 2})
	for step := range 12 {
		img := tt.Image()
		if ti, ci := inkPixels(img, titleRect), inkPixels(img, chevronRect); ti < beforeTitle/2 || ci < beforeChevron/2 {
			t.Fatalf("移出第 %d 帧闪烁消失: title=%d/%d chevron=%d/%d", step, ti, beforeTitle, ci, beforeChevron)
		}
		tt.Advance(16 * time.Millisecond)
	}
}
