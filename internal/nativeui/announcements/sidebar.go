package announcements

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 同一窗口的侧栏与页面共用阅读状态。只在 UI 线程访问，卸载时解除关联。
var sidebars = make(map[*ui.Context]*inbox)

// Refresh 立即绕过缓存重新拉取当前窗口的公告列表。
func Refresh(c *ui.Context) {
	if b := sidebars[c]; b != nil && !c.WindowHidden().Peek() {
		b.load(true, false)
	}
}

// Sidebar 由窗口在公告导航项位置挂载。active 和 compact 分别读取当前路由和侧栏折叠状态。
func Sidebar(p *kit.Page, active, compact func() bool) {
	c := ui.Current()
	b := newInbox(p)
	sidebars[c] = b
	ui.OnCleanup(func() {
		if sidebars[c] == b {
			delete(sidebars, c)
		}
	})
	b.start(active)
	b.entry(active, compact)
	b.important(active)
}

func (b *inbox) entry(active, compact func() bool) {
	p := b.p
	hasUnread := func() bool { return b.unread.Get() > 0 }
	title := p.T("announcementEntryTitle")
	tooltipTheme(compact).Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
		button := ui.ButtonBase().Label(title).OnClick(func() { p.Navigate("announcements") }).Style(
			s.Width(s.Fill), s.Height(36), s.Radius(10), s.PaddingX(12), s.FontSize(13), s.FontWeight(s.Medium),
			s.Direction(s.Vertical), s.Align(s.Stretch), s.Cursor(s.CursorPointer), colors150,
			s.Dynamic(func() s.Attr { return entryStyle(active(), compact()) }),
		).Children(func() {
			ui.Show(compact, func() {
				kit.Icon("megaphone", 15)
				ui.Show(hasUnread, func() {
					unreadDot(p, 8).Style(s.Position(s.Absolute), s.Top(8), s.Right(10),
						s.Shadow(func() s.BoxShadow { return s.BoxShadow{Spread: 2, Color: kit.Colors().Surface} }))
				})
			}, func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Row().Style(s.MinWidth(0), s.Grow(1), s.Gap(12), s.Align(s.Center)).Children(func() {
						ui.Box().Style(s.Width(22), s.NoShrink(true), s.Align(s.Center)).Children(func() { kit.Icon("megaphone", 16) })
						ui.Text(title).Style(s.SingleLine(true), s.FixedLineHeight(13))
					})
					ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
						ui.Show(hasUnread, func() { unreadDot(p, 8) })
						kit.Icon("chevron-right", 13).Style(s.Opacity(.5), s.When(active, s.X(2), s.Opacity(.9)),
							transition(&ui.Transition{Animation: standard, Pose: true}))
					})
				})
			})
		})
		tooltip(button, p.T("announcementEntryTooltip"), ui.SideRight)
	})
}

func entryStyle(active, compact bool) s.Attr {
	c := kit.Colors()
	var layout, face s.Attr
	scale := .99
	if compact {
		layout, scale = s.Of(s.Align(s.Center), s.Padding(0)), .95
	}
	if active {
		face = s.Of(s.Background(c.Container), s.TextColor(c.OnContainer), s.FontWeight(s.Semibold))
		if !compact {
			face = s.Of(face, shadowXS)
		}
	} else {
		face = s.Of(s.Background(s.Transparent), s.TextColor(secondary),
			s.Hover(s.Background(c.Card.Alpha(.6)), s.TextColor(s.Palette.Text)))
	}
	return s.Of(layout, s.Pressed(s.Scale(scale)), face)
}

func pendingImportant(items []model.StudioAnnouncement, h history) []model.StudioAnnouncement {
	var pending []model.StudioAnnouncement
	for _, item := range items {
		if item.Level == "important" && h.unread(item) && !slices.Contains(h.Popped, token(item)) {
			pending = append(pending, item)
		}
	}
	return pending
}

func (b *inbox) important(active func() bool) {
	hidden := ui.Current().WindowHidden()
	visible := ui.NewSignal(false)
	var shown model.StudioAnnouncement
	closePopup := func() { visible.Set(false) }
	ui.Watch(visible.Get, func(open, wasOpen bool) {
		if wasOpen && !open {
			b.mark(shown)
			shown = model.StudioAnnouncement{}
		}
	})
	// 服务端撤回、替换公告或窗口切到强制升级时，撤销旧详情中的操作。
	ui.Watch(func() bool {
		if !visible.Get() {
			return false
		}
		return active() || !slices.ContainsFunc(b.items.Get(), func(item model.StudioAnnouncement) bool {
			return item.ID == shown.ID && item.UpdatedAt == shown.UpdatedAt && item.Level == "important"
		})
	}, func(stale, _ bool) {
		if stale {
			closePopup()
		}
	})
	ui.Watch(func() string {
		if active() || !b.onboarded.Get() || hidden.Get() || visible.Get() {
			return ""
		}
		pending := pendingImportant(b.items.Get(), b.prefs.Get())
		if len(pending) == 0 {
			return ""
		}
		return token(pending[0])
	}, func(key, _ string) {
		if key == "" {
			return
		}
		h := b.prefs.Peek()
		pending := pendingImportant(b.items.Peek(), h)
		if len(pending) == 0 || token(pending[0]) != key {
			return
		}
		// 同批仅弹第一条，其余仍在列表显示未读。
		h.Popped = remember(h.Popped, pending)
		b.update(h)
		shown = pending[0]
		visible.Set(true)
	})
	ui.Dialog(visible, func(panel ui.Element) {
		b.reminder(shown, panel, closePopup)
	})
}
