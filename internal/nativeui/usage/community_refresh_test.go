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
