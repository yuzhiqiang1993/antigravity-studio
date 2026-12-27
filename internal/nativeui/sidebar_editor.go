package nativeui

import (
	"slices"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

type sidebarLayoutEditor struct {
	*kit.Page
	pages map[string]route
}

// 只在本次编辑期间保留撤销栈，侧栏和页面内的固定按钮共用同一份本机偏好。
func sidebarEditor(p *kit.Page, pages []route) {
	e := &sidebarLayoutEditor{p, make(map[string]route)}
	for _, r := range pages {
		e.pages[r.id] = r
	}
	var history [][]string
	canUndo := ui.NewSignal(false)
	undoing := false
	ui.WatchFunc(p.Sidebar.Get, func(_, prev []string) {
		if prev != nil && !undoing {
			history = append(history, prev)
		}
		undoing = false
		canUndo.Set(len(history) > 0)
	}, slices.Equal[[]string])
	p.Header("sidebarCustomize", nil, func() {
		kit.DialogOutlineButton(p.T("navSettings"), "arrow-left", func() { p.Navigate("settings") })
		kit.DialogOutlineButton(p.T("sidebarUndo"), "undo-2", func() {
			if n := len(history); n > 0 {
				undoing = true
				previous := history[n-1]
				history = history[:n-1]
				p.SetSidebar(previous)
			}
		}).Disabled(func() bool { return !canUndo.Get() })
		kit.DialogOutlineButton(p.T("sidebarReset"), "rotate-ccw", func() { p.SetSidebar(kit.DefaultSidebar()) }).
			Disabled(func() bool { return slices.Equal(p.Sidebar.Get(), navigation) })
	})
	kit.Muted(p.T("sidebarHint"))
	scroll := ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(4, 0, 24), s.FontSize(13))
	size := p.BodySize(scroll)
	scroll.Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(18), s.Columns(s.Tracks(s.Fr(1))),
			s.When(func() bool { return size.Get().Width >= 690 }, s.Columns(s.Tracks(s.Fr(1.55), s.Fr(1))))).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(12)).Children(func() {
				e.visible(size)
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Start), s.TextColor(s.Palette.TextMuted)).Children(func() {
					kit.Icon("info", 15).Style(s.MarginTop(1))
					ui.Text(p.T("sidebarRecovery")).Style(s.FontSize(12), s.Grow(1), s.MinWidth(0), s.LineHeight(1.45))
				})
			})
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(16)).Children(func() {
				e.available()
				e.preview()
			})
		})
	})
}

var sidebarRowStyle = s.Of(s.Width(s.Fill), s.Align(s.Center), s.NoShrink(true), s.PaddingX(14), s.Gap(9),
	s.BorderWidth(1, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.62)),
	s.Hover(s.Background(s.Palette.Accent.Alpha(.045))))

func (e *sidebarLayoutEditor) panel(title string, count func() int, body func()) {
	ui.Column().Style(kit.DialogCardStyle, s.Gap(0), s.Padding(0), s.Overflow(s.Clip)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(13, 16), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.45) })).Children(func() {
			kit.Heading(e.T(title))
			kit.Spacer()
			ui.Text(func() string { return strconv.Itoa(count()) }).Style(kit.MutedStyle, s.FontWeight(s.Semibold))
		})
		body()
	})
}

const sidebarRowHeight = 52

func (e *sidebarLayoutEditor) visible(size ui.Reader[ui.Size]) {
	e.panel("sidebarVisible", func() int { return len(e.Sidebar.Get()) }, func() {
		ui.Row().Style(sidebarRowStyle, s.Height(sidebarRowHeight)).Children(func() {
			ui.Box().Style(s.Width(15))
			e.item("overview")
			kit.Spacer()
			kit.Icon("lock", 14).Style(s.TextColor(s.Palette.TextMuted))
			kit.Muted(e.T("sidebarFixed"))
		})
		// 把常驻首页留在列表外，拖动到顶部也不能越过它。
		items := func() []string { return e.Sidebar.Get()[1:] }
		ui.List(items, func(id string) string { return id }, e.row).
			Label(e.T("sidebarVisible")).RowHeight(sidebarRowHeight).
			MoveAnimation(ui.Animation{Duration: 180 * time.Millisecond, Ease: decelerate}).
			Reorder(func(rows []int, to int) {
				rest := ui.MoveItems(e.Sidebar.Peek()[1:], rows, to)
				e.SetSidebar(append([]string{"overview"}, rest...))
			}).Style(s.Width(s.Fill), s.Height(func() s.Length {
			height := float32(len(items()) * sidebarRowHeight)
			return s.Px(min(height, max(3*sidebarRowHeight, size.Get().Height-178)))
		}))
	})
}

func (e *sidebarLayoutEditor) item(id string) {
	r := e.pages[id]
	kit.Icon(r.icon, 18).Style(s.TextColor(s.Palette.TextMuted))
	ui.Text(e.T(r.label)).Style(s.MinWidth(0), s.Shrink(1), s.SingleLine(true), s.FontWeight(s.Medium)).TooltipTruncated()
	if index := slices.Index(navigation, id); index >= 0 {
		ui.Text(ui.ShortcutText(ui.Cmd, navigationKeys[index])).Style(kit.MutedStyle, s.NoShrink(true))
	}
}

func (e *sidebarLayoutEditor) row(id string, row ui.ListRow) {
	ui.Row().Style(sidebarRowStyle, s.Height(sidebarRowHeight), s.Cursor(s.CursorGrab)).Children(func() {
		ui.Row().Style(s.Width(15), s.Gap(-9), s.TextColor(s.Palette.TextMuted)).Children(func() {
			kit.Icon("ellipsis-vertical", 13)
			kit.Icon("ellipsis-vertical", 13)
		})
		e.item(id)
		kit.Spacer()
		label := e.T(e.pages[id].label)
		shift := func(delta int) {
			next := slices.Clone(e.Sidebar.Peek())
			i := slices.Index(next, id)
			if i > 0 && i+delta > 0 && i+delta < len(next) {
				next[i], next[i+delta] = next[i+delta], next[i]
				e.SetSidebar(next)
			}
		}
		ui.Row().Style(s.Gap(1), s.NoShrink(true), s.TextColor(s.Palette.Text)).Children(func() {
			kit.IconButton("chevron-up", e.T("sidebarUp")+" · "+label, func() { shift(-1) }).Disabled(func() bool { return row.Index() == 0 })
			kit.IconButton("chevron-down", e.T("sidebarDown")+" · "+label, func() { shift(1) }).Disabled(func() bool { return row.Index() == len(e.Sidebar.Get())-2 })
			kit.IconButton("minus", e.T("sidebarRemove")+" · "+label, func() { e.SetSidebarPinned(id, false) })
		})
	})
}

func (e *sidebarLayoutEditor) available() {
	options := kit.SidebarOptions()
	e.panel("sidebarAvailable", func() int { return len(options) - len(e.Sidebar.Get()) }, func() {
		for _, id := range options {
			r := e.pages[id]
			ui.Show(func() bool { return !e.SidebarPinned(id) }, func() {
				ui.Row().Style(sidebarRowStyle, s.MinHeight(58)).Children(func() {
					kit.Icon(r.icon, 18).Style(s.TextColor(s.Palette.TextMuted))
					ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(3)).Children(func() {
						ui.Text(e.T(r.label)).Style(s.FontWeight(s.Medium), s.SingleLine(true)).TooltipTruncated()
						if r.parent == "accounts" {
							kit.Muted(e.T("navAccounts"))
						} else {
							kit.Muted(e.T("sidebarMore"))
						}
					})
					kit.IconButton("plus", e.T("sidebarAdd")+" · "+e.T(r.label), func() { e.SetSidebarPinned(id, true) }).
						Style(s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.08)))
				})
			})
		}
		ui.Show(func() bool { return len(e.Sidebar.Get()) == len(options) }, func() {
			ui.Text(e.T("sidebarEmpty")).Style(kit.MutedStyle, s.Padding(16))
		})
	})
}

func (e *sidebarLayoutEditor) preview() {
	ui.Column().Style(kit.DialogSoftCardStyle, s.Padding(14)).Children(func() {
		ui.Text(e.T("sidebarQuickPreview")).Style(s.FontWeight(s.Semibold))
		ui.Show(func() bool { return e.SidebarPinned("passwords") && e.SidebarPinned("browsers") }, func() {
			kit.Muted(e.T("sidebarQuickEmpty"))
		}, func() {
			kit.Muted(e.T("sidebarQuickHint"))
			kit.Toolbar(func() {
				for _, id := range []string{"passwords", "browsers"} {
					ui.Show(func() bool { return !e.SidebarPinned(id) }, func() {
						r := e.pages[id]
						title := r.label
						if id == "passwords" {
							title = "vaultTitle"
						}
						kit.DialogOutlineButton(e.T(title), r.icon, func() { e.SetSidebarPinned(id, true) }).Tooltip(e.T("sidebarAdd"))
					})
				}
			})
		})
	})
}
