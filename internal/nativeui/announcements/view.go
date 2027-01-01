package announcements

import (
	"reflect"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// View 可独立挂载；窗口已挂载公告侧栏时，复用同一份数据和同步定时器。
func View(p *kit.Page) {
	b := sidebars[ui.Current()]
	if b == nil || b.p.Svc != p.Svc || b.p.Lang != p.Lang || b.p.Private != p.Private {
		b = newInbox(p)
		b.start(nil)
	}
	b.page()
}

func (b *inbox) page() {
	window := ui.Current().Size()
	page := ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
	size := page.Size()
	opened := ui.NewSignal("")
	narrow := ui.NewMemo(func() bool {
		width := size.Get().Width
		return width < 600 || window.Get().Width < 768 && (b.active != nil || width < 680)
	})
	page.Children(func() {
		// 列表优先接收键盘焦点，标题栏始终排在上方。主窗的 24px 留白只属于标题栏。
		frame := ui.Row().Style(s.Order(1), s.Grow(1), s.MinHeight(0), s.Align(s.Stretch), s.Overflow(s.Clip),
			s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.65)), s.Margin(func() s.Edges {
				view, box, bounds := window.Get(), size.Get(), page.LayoutBounds()
				inset := min(24, max(0, view.Width-bounds.X-box.Width), bounds.X)
				bottom := min(12, max(0, view.Height-bounds.Y-box.Height))
				return s.Pad(-1, -inset, -bottom)
			}))
		frame.Children(func() {
			ui.Show(func() bool { return len(b.items.Get()) > 0 }, func() {
				ui.Show(narrow, func() {
					b.narrow(opened)
					ui.OnCleanup(func() { opened.Set("") })
				}, func() {
					b.rail(b.selected, nil)
					b.reader(nil)
				})
			}, b.empty)
		})
		b.header(size, func() {
			items, h, id := b.items.Peek(), b.prefs.Peek(), b.selected.Peek()
			start := 0
			if !narrow.Peek() || opened.Peek() != "" {
				start = slices.IndexFunc(items, func(a model.StudioAnnouncement) bool { return a.ID == id }) + 1
			}
			for i := range len(items) {
				item := items[(start+i)%len(items)]
				if h.unread(item) {
					b.selected.Set(item.ID)
					if narrow.Peek() {
						opened.Set(item.ID)
					}
					return
				}
			}
		})
	})
}

func (b *inbox) header(size ui.Reader[ui.Size], nextUnread func()) {
	p, c := b.p, ui.Current()
	bar, window := kit.TitleBar(), c.Size()
	unread := func() bool { return b.unread.Get() > 0 }
	mark := p.T("announcementMarkAllRead")
	count := func() string { return p.T("announcementUnreadCount", "count", strconv.Itoa(b.unread.Get())) }
	// 给刷新、间隔和未读按钮的图标与内边距留位。窄窗把批量操作收成图标。
	free := ui.NewMemo(func() float32 {
		title := c.ShapeText(p.T("announcementDialogTitle"), s.Of(s.FontSize(20), s.FontWeight(s.Bold), s.LetterSpacing(-.6)), 0)
		return size.Get().Width - bar.Get().Right - title.Width - 32 - 3*12 - 30
	})
	badgeStyle := s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.FontFeatures("tnum"))
	space := ui.NewMemo(func() float32 { return free.Get() - c.ShapeText(count(), badgeStyle, 0).Width })
	compact := ui.NewMemo(func() bool {
		button := c.ShapeText(mark, s.Of(s.FontSize(12), s.FontWeight(s.Medium)), 0)
		return button.Width+40+6 > space.Get()
	})
	p.Header("announcementDialogTitle", func() {
		ui.Show(unread, func() {
			ui.ButtonBase().Label(count).Tooltip(count).OnClick(nextUnread).Style(toolbarButton, s.Height(28), s.Radius(14), s.PaddingX(8), s.Gap(4),
				s.TextColor(rose), s.Background(rose.Alpha(.08)), s.Hover(s.Background(rose.Alpha(.15)), s.TextColor(rose))).Children(func() {
				ui.Text(func() string {
					if space.Get() < 32+6 {
						return strconv.Itoa(b.unread.Get())
					}
					return count()
				}).Style(badgeStyle, s.SingleLine(true))
				kit.Icon("arrow-down", 13)
			})
		}, func() {
			ui.Text(p.T("announcementDialogSubtitle")).Hidden(func() bool { return window.Get().Width < 640 || len(b.items.Get()) == 0 }).
				Style(s.SingleLine(true), s.MinWidth(0), s.FontSize(12), s.Y(3), s.TextColor(tertiary),
					s.MaxWidth(func() s.Length { return s.Px(max(0, free.Get())) }))
		})
	}, func() {
		ui.Row().Style(s.Height(59), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Show(unread, func() {
				ui.ButtonBase().Label(mark).Tooltip(func() string {
					if compact.Get() {
						return mark
					}
					return ""
				}).Style(toolbarButton, s.Padding(0, 10), s.Gap(6), s.When(compact, s.Padding(0), s.Width(32))).
					OnClick(func() { b.mark(b.items.Peek()...) }).Children(func() {
					kit.Icon("check-check", 14)
					ui.Text(mark).Hidden(compact).Style(s.SingleLine(true))
				})
			})
			tooltipTheme(nil).Children(func() {
				button := ui.ButtonBase().Label(p.T("commonRefresh")).Disabled(b.loading).
					Style(toolbarButton, s.Width(32), s.Disabled(s.Opacity(.5))).OnClick(func() { b.load(true, true) }).
					Children(func() { refreshIcon(15, b.loading.Get) })
				tooltip(button, p.T("announcementRefreshTooltip"), ui.SideBottom)
			})
		})
	})
}

func (b *inbox) empty() {
	p := b.p
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Justify(s.Center), s.Align(s.Center), s.PaddingX(24), s.TextAlign(s.Center)).Children(func() {
		ui.Show(b.loading, func() {
			ui.Row().Role(ui.RoleStatus).Style(s.Gap(8), kit.MutedStyle).Children(func() {
				kit.SpinIcon("refresh-cw", 16)
				ui.Text(p.T("commonLoading"))
			})
		}, func() {
			ui.Box().Style(s.Width(44), s.Height(44), s.Radius(16), s.Align(s.Center), s.Justify(s.Center),
				s.Background(lowSurface), s.TextColor(s.Palette.TextMuted), s.Margin(0, 0, 12, 0)).Children(func() {
				kit.Icon("megaphone", 20)
			})
			ui.Show(b.failed, func() {
				kit.Heading(p.T("commonFetchFailed"))
				kit.DialogOutlineButton(p.T("commonRetry"), "refresh-cw", func() { b.load(true, true) }).Style(s.MarginTop(10))
			}, func() {
				ui.Text(p.T("announcementEmptyTitle")).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.FixedLineHeight(20))
				ui.Text(p.T("announcementEmptyDesc")).Style(s.MaxWidth(ui.Current().ShapeText("0", s.FontSize(12), 0).Width*36), s.Margin(6, 0, 0, 0),
					s.FontSize(12), s.LineHeight(1.625), s.TextColor(tertiary))
			})
		})
	})
}

func (b *inbox) narrow(opened *ui.Signal[string]) {
	// 单栏时列表上的高亮不等于已读，只有打开了阅读面板才写入阅读记录。
	ui.Show(func() bool { return opened.Get() != "" && opened.Get() == b.selected.Get() }, func() {
		b.reader(func() { opened.Set("") })
	}, func() {
		b.rail(opened, func() { b.selected.Set(opened.Peek()) })
	})
}

func (b *inbox) rail(choice *ui.Signal[string], selectRow func()) {
	p, window := b.p, ui.Current().Size()
	rail := ui.Column().Style(s.MinWidth(0), s.MinHeight(0), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.55)))
	if selectRow == nil {
		rail.Style(s.NoShrink(true), s.Width(296), s.When(func() bool { return window.Get().Width >= 1024 }, s.Width(320)))
	} else {
		rail.Style(s.Grow(1))
	}
	rail.Children(func() {
		list := ui.List(b.items, func(item model.StudioAnnouncement) string { return item.ID }, b.row).
			Select(choice).SelectionColor(s.Transparent).EstimatedRowHeight(72).
			RowLabel(func(item model.StudioAnnouncement) string {
				title := plainText(p, item.Title)
				if b.prefs.Get().unread(item) {
					return title + " · " + p.T("announcementUnread")
				}
				return title
			}).Label(p.T("announcementDialogTitle")).Style(s.Grow(1), s.MinHeight(0))
		list.Scrollbars(false)
		if selectRow != nil {
			list.OnChange(selectRow)
		}
		ui.Watch(func() int {
			id := b.selected.Get()
			return slices.IndexFunc(b.items.Get(), func(a model.StudioAnnouncement) bool { return a.ID == id })
		}, func(index, _ int) {
			if index >= 0 {
				list.ScrollTo(index, 0)
			}
		})
	})
}

func (b *inbox) row(item model.StudioAnnouncement, _ ui.ListRow) {
	p := b.p
	unread := func() bool { return b.prefs.Get().unread(item) }
	selected := func() bool { return b.selected.Get() == item.ID }
	ui.Column().Style(s.Gap(6), s.Padding(14, 16, 14, 24), s.Cursor(s.CursorPointer),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.35)), colors150,
		s.Dynamic(func() s.Attr {
			c := kit.Colors()
			if selected() {
				return s.Background(c.Container.Alpha(.52))
			}
			return s.Of(s.Background(s.Transparent), s.Hover(s.Background(c.Card.Alpha(.55))))
		})).Children(func() {
		ui.Show(selected, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(10), s.Bottom(10), s.Width(3),
				s.Radius(0, 2, 2, 0), s.Background(primary))
		})
		ui.Show(unread, func() { unreadDot(p, 6).Style(s.Position(s.Absolute), s.Left(11), s.Top(20)) })
		metadata(p, item, true)
		title := plainText(p, item.Title)
		ui.Text(title).TooltipTruncated().Style(s.FontSize(13.5), s.MaxLines(2), s.LineHeight(1.375), s.MinWidth(0), wrapLongWords(title),
			s.FontWeight(s.Medium), s.TextColor(secondary), colors150,
			s.When(func() bool { return selected() || unread() }, s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text)))
	})
}

func (b *inbox) reader(back func()) {
	c := ui.Current()
	hidden, winActive := c.WindowHidden(), c.WindowActive()
	active := ui.NewMemoFunc(func() model.StudioAnnouncement {
		id := b.selected.Get()
		for _, item := range b.items.Get() {
			if item.ID == id {
				return item
			}
		}
		return model.StudioAnnouncement{}
	}, func(a, b model.StudioAnnouncement) bool { return reflect.DeepEqual(a, b) })
	ui.Watch(func() string {
		if item := active.Get(); !hidden.Get() && winActive.Get() && item.ID != "" {
			return token(item)
		}
		return ""
	}, func(key, _ string) {
		if key != "" {
			b.mark(active.Peek())
		}
	})
	if back != nil {
		ui.Shortcut(0, ui.KeyEscape, back)
	}
	ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(0), kit.ChangeFade(b.selected.Get)).Children(func() {
		ui.DynamicOn(active.Get, func(item model.StudioAnnouncement) {
			if item.ID != "" {
				detail(b.p, item, back, nil, nil)
			}
		})
	})
}
