package kit

import (
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestMaskedAccountIdentity(t *testing.T) {
	p := &Page{Private: true}
	for raw, want := range map[string]string{
		"team.alpha001@example.test → team.alpha002@example.test": "team***001@example.test → team***002@example.test",
		"someone@example.test": "som***ne@example.test",
		"alice@example.test":   "al***ce@example.test",
		"abc@example.test":     "a***c@example.test",
		"ab@example.test":      "a***@example.test",
		"a@example.test":       "***@example.test",
	} {
		if got := p.Mask(raw); got != want || p.Mask(got) != want {
			t.Errorf("mask(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestTaskLifetime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var p *Page
		svc := &service.StudioService{}
		tt := ui.NewTester(func() { p = NewPage(svc, nil, "en-US", false, nil) }, 240, 120)
		tt.Frame()
		var calls atomic.Int32
		var rendered int
		wait := make(chan struct{})
		work := func() error { calls.Add(1); <-wait; return nil }
		for i := 1; i <= 4; i++ {
			p.Load("filter", work, func(error) { rendered = i })
		}
		for range 3 {
			p.Do("save", work, nil)
		}
		synctest.Wait()
		if calls.Load() != 2 {
			t.Fatal("写操作重入或读操作未合并")
		}
		close(wait)
		synctest.Wait()
		tt.Frame()
		synctest.Wait()
		tt.Frame()
		if calls.Load() != 3 || rendered != 4 || p.Busy("save") {
			t.Fatalf("调用 %d 次，最终渲染 %d", calls.Load(), rendered)
		}
		p.Load("late", func() error { return nil }, func(error) { t.Error("已卸载的页面收到响应") })
		tt.Close()
		synctest.Wait()
		if p.Ctx.Err() == nil {
			t.Fatal("页面上下文没有关闭")
		}
	})
}

func TestDesktopEventVisibilityAndProgress(t *testing.T) {
	bus := service.NewEventBus()
	var n, refresh, configs int
	var last model.SessionDeleteProgress
	var summary string
	tt := ui.NewTester(func() {
		p := NewPage(nil, bus, "zh-CN", false, nil)
		p.OnSessionDelete(func(p model.SessionDeleteProgress) { n++; last = p })
		p.OnControlSummary(func(text string) { summary = SafeMessage(text) })
		p.On("desktop_refresh", func() { refresh++ })
		p.On("config_updated", func() { configs++ })
	}, 320, 200)
	defer tt.Close()
	tt.Frame()
	for i := 1; i <= 1000; i++ {
		bus.EmitSessionDeleteProgress(model.SessionDeleteProgress{Completed: i, Total: 1000})
	}
	bus.NotifyDesktopRefresh()
	bus.EmitExternalControlAction(model.ExternalControlActionEvent{Summary: "更新成功", Detail: "详情不应进入通知"})
	tt.Frame()
	if n != 1 || last.Completed != 1000 || refresh != 1 || configs != 0 || summary != "更新成功" {
		t.Fatalf("事件串扰或遗漏终态 %d %v %d %d %s", n, last, refresh, configs, summary)
	}
	tt.SetWindowHidden(true)
	bus.EmitExternalControlAction(model.ExternalControlActionEvent{Summary: "后台操作"})
	bus.EmitSessionDeleteProgress(model.SessionDeleteProgress{Completed: 2, Total: 2})
	tt.Frame()
	if n != 1 || summary != "更新成功" {
		t.Fatal("隐藏期间接收了进度或提示")
	}
	for _, txt := range []string{"错误 Bearer test-only", `{"refresh_token":"sample"}`, "http://demo:sample@example.test/"} {
		if SafeMessage(txt) != "[REDACTED]" {
			t.Error("错误提示未隐藏凭据信息")
		}
	}
}

func TestTopologyBurstPreservesBoundaries(t *testing.T) {
	bus := service.NewEventBus()
	var events []model.TopologyEvent
	tt := ui.NewTester(func() {
		p := NewPage(nil, bus, "en-US", false, nil)
		p.OnTopology(func(e model.TopologyEvent) { events = append(events, e) })
	}, 320, 240)
	defer tt.Close()
	emit := func(id, kind string, count int) {
		bus.EmitTopologyEvent(model.TopologyEvent{RequestID: id, Type: kind, Tokens: count})
	}
	emit("a", "request_start", 0)
	for i := 1; i <= 1000; i++ {
		emit("a", "token_chunk", i)
	}
	emit("b", "token_chunk", 9)
	emit("a", "request_end", 1000)
	tt.Frame()
	if len(events) != 4 || events[0].Type != "request_start" || events[1].Tokens != 1000 || events[2].RequestID != "b" || events[3].Type != "request_end" {
		t.Fatalf("丢失相邻请求或起止事件，收到 %d 条", len(events))
	}
}

// 测量一个绘制帧前 1,000 次同请求的 token 动画事件，窗口无外部通信。
func BenchmarkTopologyBurst(b *testing.B) {
	bus := service.NewEventBus()
	count := 0
	tt := ui.NewTester(func() {
		p := NewPage(nil, bus, "zh-CN", false, nil)
		for range 14 {
			p.On("account_list_updated config_updated", func() {})
		}
		p.OnTopology(func(e model.TopologyEvent) { count++ })
		p.OnSessions(func(s []model.ActiveSessionNodeState) {})
	}, 1080, 680)
	defer tt.Close()
	tt.Frame()
	e := model.TopologyEvent{Type: "token_chunk", RequestID: "test"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for range 1000 {
			bus.EmitTopologyEvent(e)
		}
		tt.Frame()
	}
	b.ReportMetric(float64(count)/float64(b.N), "callbacks/burst")
}
