package nativeui

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/announcements"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/updates"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

var navigation = store.DefaultSidebar()
var navigationKeys = []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9, ui.KeyComma}

func (w *window) hiddenPages(order []string) []*route {
	var hidden []*route
	for _, id := range navigation {
		if r := w.lookup(id); r != nil && !slices.Contains(order, id) {
			hidden = append(hidden, r)
		}
	}
	return hidden
}

func (w *window) sidebarItems() []string {
	order := w.root.Sidebar.Get()
	items := make([]string, 0, len(order))
	for _, id := range order {
		if w.lookup(id) != nil {
			items = append(items, id)
		}
	}
	return items
}

var (
	decelerate = ui.CubicBezier(.2, 0, 0, 1)
	standard   = ui.CubicBezier(.4, 0, .2, 1)
	collapse   = ui.Animation{Duration: 280 * time.Millisecond, Ease: standard}
	colors     = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: decelerate}, Colors: true})
)

func (w *window) sidebar() {
	bar := kit.TitleBar()
	progress := ui.AnimateTo(func() float32 {
		if w.collapsed.Get() {
			return 1
		}
		return 0
	}, collapse)
	ui.Column().Style(s.Background(kit.SidebarColor), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.75)), s.NoShrink(true), s.Overflow(s.Clip),
		s.Dynamic(func() s.Attr {
			f := progress.Get()
			return s.Of(s.Width(228-136*f), s.Padding(0, 12+4*f, 16))
		})).Children(func() {
		ui.Row().DragWindow().Style(s.NoShrink(true), s.Height(func() s.Length { return s.Px(max(40, bar.Get().Height)) }))
		w.brand(progress)
		ui.Box().Style(s.Height(18), s.NoShrink(true))
		sideRule()
		ui.ScrollView().KeepScrollbars(true).Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.MinHeight(s.Fill), s.Width(s.Fill), s.PaddingTop(12)).Children(func() {
				ui.Column().Style(s.Gap(4), s.Width(s.Fill), s.NoShrink(true)).Children(func() {
					items := ui.NewMemoFunc(w.sidebarItems, slices.Equal[[]string])
					w.indicator(items)
					ui.Dynamic(func() {
						for _, id := range items.Get() {
							w.navItem(w.lookup(id), false, progress)
						}
					})
				})
				ui.Show(func() bool { return len(w.hiddenPages(w.root.Sidebar.Get())) > 0 }, func() {
					ui.Box().Style(s.Height(4), s.NoShrink(true))
					w.navItem(&route{id: "more", label: "sidebarMore", icon: "ellipsis"}, false, progress)
				})
				kit.Spacer()
				w.footer(progress)
			})
		})
		w.collapseHandle(bar, progress)
	})
}

func sideRule() {
	ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(s.Palette.Border.Alpha(.4)), s.NoShrink(true))
}

func (w *window) collapseHandle(bar ui.Reader[ui.TitleBar], progress *ui.Animated) {
	name := func() string {
		if w.collapsed.Get() {
			return w.label("sidebarExpand")()
		}
		return w.label("sidebarCollapse")()
	}
	ui.ButtonBase().Label(name).Tooltip(name).Style(s.Position(s.Absolute), s.Right(0), s.Top(func() s.Length { return s.Px(max(40, bar.Get().Height) + 9) }),
		s.Width(18), s.Height(26), s.Justify(s.Center), s.Align(s.Center), s.Radius(6, 0, 0, 6), s.BorderWidth(1, 0, 1, 1), s.BorderColor(s.Palette.Border),
		s.Background(func() s.Color { return kit.Colors().High.Alpha(.90) }), s.Hover(s.Background(s.Palette.Selection), s.BorderColor(s.Palette.Accent)), colors).
		OnClick(w.toggleSidebar).Children(func() { kit.Icon("chevron-left", 14).Style(s.Rotate(func() float32 { return progress.Get() * 180 })) })
}

func (w *window) toggleSidebar() { w.collapsed.Set(!w.collapsed.Peek()) }

// 单一指示块保留上次位置，离开主导航只淡出，快速切页从当前帧续动。
func (w *window) indicator(items ui.Reader[[]string]) {
	index := ui.NewMemo(func() int { return slices.Index(items.Get(), w.currentGroup()) })
	y := ui.NewAnimated(float32(max(0, index.Peek())*50), ui.Animation{Duration: 250 * time.Millisecond, Ease: decelerate})
	ui.Watch(index.Get, func(i, _ int) {
		if i >= 0 {
			y.Set(float32(i * 50))
		}
	})
	opacity := ui.AnimateTo(func() float32 {
		if index.Get() < 0 {
			return 0
		}
		if ui.Current().Theme().Dark {
			return .65
		}
		return .85
	}, ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.CubicBezier(0, 0, .58, 1)})
	ui.Box().IgnoreInput(true).AccessHidden(true).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(46), s.Radius(10),
		s.Background(func() s.Color { return kit.Colors().Container }), ui.LiveOpacity(opacity), ui.LivePose(ui.AnimatedPose{Y: y}))
}

func (w *window) navItem(r *route, small bool, progress *ui.Animated) {
	label := w.label(r.label)
	active := func() bool { return w.currentGroup() == r.id }
	h, icon, font := 46, 22, 14
	if small {
		h, icon, font = 36, 16, 13
	}
	btn := ui.ButtonBase().Label(label).Tooltip(func() string {
		if small || w.collapsed.Get() {
			return label()
		}
		return ""
	}).Style(s.Height(h), s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Start), s.Gap(12), s.Padding(0, 12),
		s.Radius(10), s.FontSize(font), s.FontWeight(s.Medium), s.TextColor(s.LightDark(s.Hex("#334155"), s.Hex("#cbd5e1"))), colors,
		s.Dynamic(func() s.Attr {
			if active() {
				return s.Of()
			}
			c := kit.Colors().Card
			if r.id != "settings" {
				c = c.Alpha(.5)
			}
			return s.Hover(s.Background(c))
		}), s.PaddingLeft(func() float32 { return 12 + 6.5*progress.Get() }),
		s.When(active, s.FontWeight(s.Semibold)), s.TextColor(func() s.Color {
			if active() {
				return kit.Colors().OnContainer
			}
			return s.LightDark(s.Hex("#334155"), s.Hex("#cbd5e1"))
		}))
	if r.id == "more" {
		btn.Menu(func(m *ui.Menu) {
			for _, page := range w.hiddenPages(w.root.Sidebar.Peek()) {
				m.Item(w.label(page.label)()).Checked(w.active.Peek().id == page.id).OnClick(func() { w.open(page.id) })
			}
		})
	} else {
		btn.OnClick(func() { w.open(r.id) })
	}
	if r.id == "settings" || r.id == "more" {
		btn.Style(s.Background(func() s.Color {
			if active() {
				return kit.Colors().Container
			}
			return s.Transparent
		}))
	}
	if !small {
		ui.Watch(active, func(selected, _ bool) {
			if selected {
				btn.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
			}
		})
	}
	hovered, focused, pressed := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
	btn.OnHover(hovered.Set).OnFocus(focused.Set).OnPress(pressed.Set).Children(func() {
		box := ui.Box().Style(s.Width(22), s.Height(22), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
		if small {
			box.Style(s.TextColor(kit.TitleColor))
		}
		if r.id == "settings" {
			box.Style(s.When(func() bool { return hovered.Get() || focused.Get() }, s.Rotate(24)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 260 * time.Millisecond, Ease: decelerate}, Pose: true}))
		}
		box.Children(func() {
			hot := func() bool { return (hovered.Get() || focused.Get()) && !pressed.Get() }
			kit.Icon(r.icon, icon).Style(s.When(hot, s.Scale(1.08), s.Y(-1)),
				ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: decelerate}, Pose: true}),
				s.When(pressed, s.Scale(.9), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 70 * time.Millisecond, Ease: decelerate}, Pose: true})))
		})
		ui.Text(label).Hidden(func() bool { return progress.Get() >= .5 }).Style(s.MinWidth(0), s.Shrink(1), s.SingleLine(true), s.LetterSpacing(-.35),
			ui.LiveOpacity(func() float32 { return max(0, 1-2*progress.Get()) }))
	})
}

func (w *window) footer(progress *ui.Animated) {
	ui.Column().Style(s.Gap(8), s.Padding(8, 0, 0), s.NoShrink(true)).Children(func() {
		if r := w.lookup("updates"); r != nil {
			ui.DynamicOn(w.identity, func(id identity) {
				p := kit.NewPage(w.svc, w.bus, id.lang, id.private, w.open)
				updates.Beacon(p, w.collapsed.Get, &w.prompts)
			})
		}
		sideRule()
		ui.Column().Style(s.Gap(2)).Children(func() {
			if w.lookup("announcements") != nil {
				ui.DynamicOn(w.identity, func(id identity) {
					p := kit.NewPage(w.svc, w.bus, id.lang, id.private, w.open)
					announcements.Sidebar(p, func() bool { return w.required.Get() || w.active.Get().id == "announcements" }, w.collapsed.Get)
				})
			}
			if r := w.lookup("guide"); r != nil {
				w.navItem(r, true, progress)
			}
			if r := w.lookup("network"); r != nil {
				w.networkEntry(r)
			}
		})
		sideRule()
		if r := w.lookup("settings"); r != nil {
			w.navItem(r, false, progress)
		}
	})
}

func (w *window) currentGroup() string {
	r := w.active.Get()
	id := r.id
	if r.parent != "" && !w.root.SidebarPinned(id) {
		id = r.parent
	}
	if slices.Contains(navigation, id) && !w.root.SidebarPinned(id) {
		return "more"
	}
	return id
}
