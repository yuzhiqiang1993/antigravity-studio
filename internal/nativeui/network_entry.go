package nativeui

import (
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/announcements"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/network"
)

func (w *window) refresh() {
	w.networkMonitor.Refresh()
	announcements.Refresh(ui.Current())
	w.root.Do("refresh-hosts", func() error { w.svc.CheckHostVersions(true); return nil }, func() { w.bus.NotifyDesktopRefresh() })
}

func (w *window) probeOnFocus() { w.networkMonitor.ProbeOnFocus() }

func (w *window) networkEntry(r *route) {
	ui.DynamicOn(w.identity, func(id identity) {
		p := kit.NewPage(w.svc, w.bus, id.lang, id.private, w.open)
		p.Network = w.network
		w.networkMonitor = network.Sidebar(p, w.collapsed, func() {
			if w.required.Peek() || w.showingNetwork.Peek() {
				return
			}
			if w.active.Peek() == r {
				// 从网络路由切到了其他设置分段，再次点击时需要重新定位到网络。
				target := *r
				if p := w.currentPage; p != nil && p.BeforeLeave != nil {
					p.BeforeLeave(func() {
						if p == w.currentPage && !w.required.Peek() {
							w.active.Set(&target)
						}
					})
					return
				}
				w.active.Set(&target)
				return
			}
			w.open(r.id)
		})
	})
}
