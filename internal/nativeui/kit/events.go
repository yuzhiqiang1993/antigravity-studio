package kit

import (
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

// watch 只给可见视图接入通知，恢复时重新读取本地状态，避免在隐藏期积压消息。
func (p *Page) watch(sub service.DesktopEvents, resume func()) {
	hidden := p.window.WindowHidden()
	wasHidden := false
	ui.Effect(func() {
		if hidden.Get() {
			wasHidden = true
			return
		}
		ui.OnCleanup(p.bus.SubscribeDesktop(sub))
		if wasHidden && resume != nil {
			p.Post(resume)
		}
		wasHidden = false
	})
}

func (p *Page) On(events string, fn func()) {
	p.onChange(events, fn, fn)
}

// OnEventOnly 只响应可见期间的事件。用于恢复窗口时已有整页刷新覆盖的局部数据。
func (p *Page) OnEventOnly(events string, fn func()) {
	p.onChange(events, fn, nil)
}

func (p *Page) onChange(events string, fn, resume func()) {
	var pending atomic.Bool
	names := strings.Fields(events)
	p.watch(service.DesktopEvents{Changed: func(name string) {
		if slices.Contains(names, name) && pending.CompareAndSwap(false, true) {
			p.Post(func() { pending.Store(false); fn() })
		}
	}}, resume)
}

// 只合并完整快照和进度。增量日志与拓扑事件仍保序转发。
func latest[T []model.ActiveSessionNodeState | model.SessionDeleteProgress](p *Page, fn func(T)) func(T) {
	var mu sync.Mutex
	var value T
	queued := false
	return func(next T) {
		mu.Lock()
		value = next
		skip := queued
		queued = true
		mu.Unlock()
		if !skip {
			p.Post(func() {
				mu.Lock()
				snapshot := value
				var zero T
				value, queued = zero, false
				mu.Unlock()
				fn(snapshot)
			})
		}
	}
}

func (p *Page) OnSessions(fn func([]model.ActiveSessionNodeState)) {
	p.watch(service.DesktopEvents{Sessions: latest(p, fn)}, nil)
}

func (p *Page) OnSessionDelete(fn func(model.SessionDeleteProgress)) {
	p.watch(service.DesktopEvents{SessionDelete: latest(p, fn)}, nil)
}

func (p *Page) OnControlSummary(fn func(string)) {
	p.watch(service.DesktopEvents{ControlSummary: func(text string) { p.Post(func() { fn(text) }) }}, nil)
}

// 拓扑图只显示最后一次流光。同一请求的连续 token 可以覆盖，不能跨过开始和结束边界。
func (p *Page) OnTopology(fn func(model.TopologyEvent)) {
	var lock sync.Mutex
	var pending []model.TopologyEvent
	drain := func() {
		lock.Lock()
		batch := pending
		pending = nil
		lock.Unlock()
		if p.window.WindowHidden().Peek() {
			return
		}
		for _, event := range batch {
			fn(event)
		}
	}
	p.watch(service.DesktopEvents{Topology: func(event model.TopologyEvent) {
		lock.Lock()
		n := len(pending)
		if n > 0 && event.Type == "token_chunk" && pending[n-1].Type == event.Type && pending[n-1].RequestID == event.RequestID {
			pending[n-1] = event
		} else if n >= 256 && event.Type == "token_chunk" {
			// 拥塞时不再排入过时的粒子动画。请求生命周期、日志和真实流量均独立处理。
			lock.Unlock()
			return
		} else {
			pending = append(pending, event)
		}
		lock.Unlock()
		if n == 0 {
			p.Post(drain)
		}
	}}, nil)
}

func (p *Page) OnActivity(fn func(model.ActivityLog)) {
	p.watch(service.DesktopEvents{Activity: func(value model.ActivityLog) { p.Post(func() { fn(value) }) }}, nil)
}
