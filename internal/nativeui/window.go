// Package nativeui 装配原生主窗口、视图作用域和桌面导航。
package nativeui

import (
	"slices"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/locale"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/network"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/updates"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type route struct {
	id, label, icon, parent string
	view                    func(*kit.Page)
}

type identity struct {
	lang    string
	private bool
}

type window struct {
	svc                                   *service.StudioService
	bus                                   *service.EventBus
	privacy                               *atomic.Bool
	active, modal                         *ui.Signal[*route]
	private, collapsed, required, upgrade *ui.Signal[bool]
	lang                                  *ui.Signal[string]
	routes                                []route
	root                                  *kit.Page
	network                               *ui.Signal[*model.CurrentNetworkStatus]
	showingNetwork                        *ui.Signal[bool]
	networkMonitor                        *network.Monitor
	destination                           kit.Destination
	browserTab                            bool
	dialogPage, currentPage               *kit.Page
	prompts                               updates.Prompts
}

func (w *window) identity() identity { return identity{w.lang.Get(), w.private.Get()} }
func (w *window) lookup(id string) *route {
	for i := range w.routes {
		if w.routes[i].id == id {
			return &w.routes[i]
		}
	}
	return nil
}

func mount(svc *service.StudioService, bus *service.EventBus, privacy *atomic.Bool, routes []route, prefs *store.DesktopPreferences) {
	cfg := svc.GetConfig()
	w := &window{svc: svc, bus: bus, privacy: privacy, routes: routes,
		active: ui.NewSignal(&routes[0]), modal: ui.NewSignal[*route](nil), private: ui.NewSignal(privacy.Load()),
		collapsed: ui.NewSignal(false), required: ui.NewSignal(false), upgrade: ui.NewSignal(false),
		lang: ui.NewSignal(model.NormalizeStudioLanguage(cfg.Language)), network: ui.NewSignal[*model.CurrentNetworkStatus](nil), showingNetwork: ui.NewSignal(false),
	}
	if !cfg.HasCompletedOnboarding {
		w.modal = ui.NewSignal(w.lookup("guide"))
	}
	w.root = kit.NewPage(svc, bus, w.lang.Peek(), false, w.open)
	if prefs != nil {
		w.root.Prefs = prefs
		for _, id := range prefs.SidebarOrder {
			if id == "passwords" || id == "browsers" || id == kit.AccountManager {
				w.browserTab = id == "browsers"
				break
			}
		}
		w.root.Sidebar = ui.NewSignalFunc(prefs.EffectiveSidebarOrder(), slices.Equal[[]string])
		// Load 只保留最后一个待执行任务。以串行任务上次成功写入的快照为基准，
		// 即使中间任务被合并，不同字段的改动和撤销也会一起提交。
		last := *prefs
		w.root.SavePreferences = func() {
			next := *prefs
			w.root.Load("preferences", func() error {
				err := store.UpdateDesktopPreferences(svc.GetAppInfo().DataDir, func(saved *store.DesktopPreferences) {
					mergeWindowPreferences(saved, last, next)
				})
				if err == nil {
					last = next
				}
				return err
			}, nil)
		}
	}
	kit.BindOverlayPrivacy(w.private)
	kit.MountToasts(w.lang.Get)
	kit.MountTooltips()
	kit.Ambient()
	kit.WindowTheme(w.root, svc.GetConfig)
	w.observe()
	w.observeActivation()
	w.shortcuts()
	frame := ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch))
	kit.BindDialogBlur(frame)
	frame.Children(func() {
		w.sidebar()
		area := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Overflow(s.Clip))
		area.Children(func() { w.workspace(area.Size()) })
	})
	w.dialogs()
}

func (w *window) workspace(size ui.Reader[ui.Size]) {
	// 动画由工作区持有，连续跳转不会把整页反复清空，也不保留旧页面。
	motion := ui.Animation{Duration: 180 * time.Millisecond, Ease: decelerate}
	y, opacity := ui.NewAnimated(0, motion), ui.NewAnimated(1, motion)
	ui.Watch(w.active.Get, func(dest, prev *route) {
		if prev == nil || dest.id == prev.id || !ui.Untrack(y.Settled) {
			return
		}
		y.Jump(8)
		opacity.Jump(.35)
		y.Set(0)
		opacity.Set(1)
	})
	ui.DynamicOn(w.active.Get, func(dest *route) {
		inset, bottom := float32(32), float32(12)
		switch dest.id {
		case "sessions", "activity":
			inset, bottom = 20, 8
		case "models", "usage", "backup", "announcements":
			inset = 24
		}
		full := ui.NewSignal(false)
		var last *kit.Page
		scale := ui.NewAnimated(1, motion)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12), s.Padding(0, inset, bottom), s.When(full, s.Padding(0), s.Gap(0)),
			ui.LivePose(ui.AnimatedPose{Y: y}), ui.LiveOpacity(opacity)).Children(func() {
			ui.DynamicOn(w.identity, func(id identity) {
				p := kit.NewPage(w.svc, w.bus, id.lang, id.private, w.open)
				prev := last
				last, w.currentPage = p, p
				p.PrivacyScale = scale
				p.ContentWidth = func() float32 { return max(0, size.Get().Width-2*inset) }
				p.SharePreferences(w.root)
				p.Destination, p.Jump = w.destination, w.jump
				w.destination.ComposerSetting = ""
				if target := p.ComposerSetting; target == "title" || target == "optimize" {
					p.Spotlight = ui.NewSignal(kit.SpotlightMark{ID: target, Seq: 1, At: ui.Current().Now()})
				}
				p.ComposerSetting = ""
				p.Network, p.NetworkVisible = w.network, w.showingNetwork
				p.NetworkView = func(section *kit.Page) { w.networkMonitor.View(section) }
				p.Fullscreen = full
				if prev != nil && prev.Lang == id.lang && prev.Private != id.private {
					// 脱敏立即生效，只让新内容和图标短暂过渡。
					if ui.Untrack(opacity.Settled) {
						opacity.Jump(.84)
						opacity.Set(1)
					}
					scale.Jump(.82)
					scale.Set(1)
					if prev.RebindPrivacy != nil {
						p.QuotaEntry, p.MainScroll = prev.QuotaEntry, prev.MainScroll
						prev.RebindPrivacy(p)
						return
					}
				}
				p.MainScroll = ui.NewScrollState()
				if dest.id == "customize" || dest.id == "composer" || dest.id == "experiments" {
					w.enhance(p, dest.id)
					return
				}
				dest.view(p)
			})
		})
	})
}

func (w *window) open(id string) { w.jump(id, kit.Destination{}) }

func (w *window) jump(id string, target kit.Destination) {
	if w.required.Peek() && id != "updates" {
		return
	}
	switch id {
	case "privacy":
		w.togglePrivacy()
		return
	case "dismiss":
		w.modal.Set(nil)
		return
	case "data":
		id, target.DataSettings = "settings", true
	case "browsers", "passwords":
		target.BrowserTab = id == "browsers"
		id = kit.AccountManager
	case kit.AccountManager:
		if w.active.Peek().id == id {
			return
		}
		target.BrowserTab = w.browserTab
	}
	r := w.lookup(id)
	if r == nil {
		return
	}
	switch id {
	case "relay", "updates", "guide":
		w.modal.Set(r)
	default:
		if p := w.currentPage; p != nil && p.BeforeLeave != nil && (w.active.Peek().id != id || target.BrowserTab != w.destination.BrowserTab) {
			p.BeforeLeave(func() {
				if p == w.currentPage && !w.required.Peek() {
					w.selectPage(r, target)
				}
			})
			return
		}
		w.selectPage(r, target)
	}
}

func (w *window) selectPage(r *route, target kit.Destination) {
	w.modal.Set(nil)
	if r.id == kit.AccountManager {
		w.browserTab = target.BrowserTab
	}
	if r == w.active.Peek() && w.destination != target {
		copy := *r
		r = &copy
	}
	w.destination = target
	w.active.Set(r)
}

func (w *window) label(key string) func() string {
	return func() string { return locale.Text(w.lang.Get(), key) }
}

func (w *window) observe() {
	root := w.root
	root.On("config_updated", func() { w.lang.Set(model.NormalizeStudioLanguage(w.svc.GetConfig().Language)) })
	check := func() {
		snapshot := w.svc.GetUpdateSnapshot()
		r := snapshot.Release
		available := r != nil && r.HasUpdate
		w.upgrade.Set(available)
		w.required.Set(available && r.Enforcement == model.UpdateEnforcementRequired)
		prompt := w.prompts.ShouldOpen(snapshot)
		if w.svc.ConsumePendingUpdateDialog() || prompt {
			w.open("updates")
		}
	}
	root.On("open_update_dialog update_available update_download_progress", check)
	root.Post(check)
}

// 初次挂载由页面读本地快照。只有离开后重新聚焦才同步宿主，复用后端的账号通知。
func (w *window) observeActivation() {
	c := ui.Current()
	w.root.OnControlSummary(func(text string) {
		if !w.private.Peek() && !c.WindowHidden().Peek() {
			w.root.Toast(text)
		}
	})
	var last, lastRetry time.Time
	var seen, retrying bool
	ui.Watch(c.WindowActive().Get, func(active, _ bool) {
		first := !seen
		seen = true
		if first || !active || c.WindowHidden().Peek() || w.networkMonitor == nil || c.Now().Sub(last) < 800*time.Millisecond {
			return
		}
		last = c.Now()
		w.probeOnFocus()
		var health model.UpstreamHealthStatus
		w.root.Load("activate", func() error {
			w.svc.SyncHostAccounts()
			w.svc.RefreshHosts()
			health = w.svc.GetUpstreamHealth()
			return nil
		}, func(error) {
			if c.WindowHidden().Peek() {
				return
			}
			w.bus.NotifyDesktopRefresh()
			if !c.WindowActive().Peek() || health.Status == "" || health.Status == model.UpstreamStatusHealthy || health.Kind == model.UpstreamHealthHealthy || retrying || c.Now().Sub(lastRetry) < 10*time.Second {
				return
			}
			lastRetry, retrying = c.Now(), true
			var next model.UpstreamHealthStatus
			w.root.Load("recover-catalog", func() error { next = w.svc.RetryUpstreamSync(); return nil }, func(error) {
				retrying = false
				if !c.WindowHidden().Peek() && next.Status == model.UpstreamStatusHealthy && next.LastCheckedAt >= health.LastCheckedAt {
					w.root.Toast(locale.Text(w.lang.Peek(), "upstreamHealthRecoveredNotice"))
				}
			})
		})
	})
}

func (w *window) shortcuts() {
	c := ui.Current()
	for i, key := range navigationKeys {
		ui.Shortcut(ui.Cmd, key, func() {
			if c.FocusTakesText() || w.modal.Peek() != nil {
				return
			}
			if i < len(navigation) {
				w.open(navigation[i])
			} else {
				w.open("settings")
			}
		})
	}
	ui.Shortcut(ui.Cmd, ui.KeyB, func() {
		if w.modal.Peek() == nil {
			w.toggleSidebar()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyR, func() {
		if w.modal.Peek() == nil {
			w.refresh()
		}
	})
	ui.Shortcut(ui.Cmd, ui.Key0, func() {
		if !c.FocusTakesText() {
			c.SetZoom(1)
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyMinus, func() {
		if !c.FocusTakesText() {
			c.SetZoom(max(.75, c.Zoom()-.1))
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyEqual, func() {
		if !c.FocusTakesText() {
			c.SetZoom(min(2, c.Zoom()+.1))
		}
	})
}

func (w *window) togglePrivacy() {
	on := !w.private.Peek()
	if on {
		ui.Current().CloseToast("")
	}
	w.privacy.Store(on)
	w.private.Set(on)
	w.bus.NotifyPrivacyChanged()
}
