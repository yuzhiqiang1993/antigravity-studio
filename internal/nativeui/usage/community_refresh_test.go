package usage

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestCommunityRefreshOnlyWhileVisible(t *testing.T) {
	var d *dashboard
	var requests []context.Context
	tt := ui.NewTester(func() {
		d = newDashboard(kit.NewPage(nil, nil, "zh-CN", false, nil))
		d.watchCommunity(func(ctx context.Context) { requests = append(requests, ctx) })
	}, 1080, 700)
	defer tt.Close()
	setCache := func(stamp int64) {
		d.report.Set(&model.QuotaValueEstimateReport{CommunityMeta: model.QuotaValueCommunityMeta{
			Enabled: true, FetchedAtMs: stamp,
		}})
		tt.Frame()
	}
	check := func(after time.Duration, want int) {
		t.Helper()
		tt.Advance(after)
		if len(requests) != want {
			t.Fatalf("刷新次数 %d，预期 %d", len(requests), want)
		}
	}
	setCache(0)
	check(time.Hour, 0)
	d.tab.Set(1)
	check(0, 1)
	stamp := tt.Now().UnixMilli()
	setCache(stamp)
	check(14*time.Minute, 1)
	setCache(stamp) // 账号刷新不改变社区缓存时间。
	check(time.Minute, 2)
	check(15*time.Minute, 3) // 失败时没有新时间戳，仍须继续定时刷新。
	tt.SetWindowHidden(true)
	tt.Frame()
	check(time.Hour, 3)
	if requests[2].Err() == nil {
		t.Fatal("隐藏窗口未取消请求")
	}
	tt.SetWindowHidden(false)
	check(0, 4)
	setCache(tt.Now().UnixMilli())
	d.tab.Set(0)
	check(5*time.Minute, 4)
	d.tab.Set(1)
	check(9*time.Minute, 4)
	check(time.Minute, 5)
	d.tab.Set(0)
	tt.Frame()
	check(time.Hour, 5)
	if requests[4].Err() == nil {
		t.Fatal("离开估值页未取消请求")
	}
}

func TestUsageRefreshFollowsVisibleSelection(t *testing.T) {
	var d *dashboard
	var requests []context.Context
	var modes []model.UsageRefresh
	tt := ui.NewTester(func() {
		d = newDashboard(kit.NewPage(nil, nil, "zh-CN", false, nil))
		d.interval.Set("5")
		d.watchStats(func(mode model.UsageRefresh) {
			requests = append(requests, d.statsCtx)
			modes = append(modes, mode)
			d.pending.Set(true)
		})
	}, 1080, 700)
	defer tt.Close()
	check := func(after time.Duration, want int) {
		t.Helper()
		tt.Advance(after)
		if len(requests) != want {
			t.Fatalf("请求数 %d，期望 %d", len(requests), want)
		}
	}
	check(time.Minute, 1)
	d.pending.Set(false)
	tt.Frame()
	check(4*time.Second, 1)
	check(time.Second, 2)
	if modes[0] != model.UsageCached || modes[1] != model.UsageAutoRefresh {
		t.Fatal(modes)
	}
	d.change(query{period: "7d"})
	check(0, 3)
	if requests[1].Err() == nil || requests[2].Err() != nil {
		t.Fatal("筛选未取消上个区间")
	}
	tt.SetWindowHidden(true)
	tt.Frame()
	d.pending.Set(false)
	check(time.Hour, 3)
	if requests[2].Err() == nil {
		t.Fatal("隐藏后查询仍在继续")
	}
	tt.SetWindowHidden(false)
	check(0, 4)
	d.tab.Set(1)
	tt.Frame()
	check(time.Hour, 4)
	if requests[3].Err() == nil {
		t.Fatal("离开总览后查询仍在继续")
	}
	d.tab.Set(0)
	check(0, 5)
	d.interval.Set("0")
	d.pending.Set(false)
	tt.Frame()
	check(time.Hour, 5)
}
