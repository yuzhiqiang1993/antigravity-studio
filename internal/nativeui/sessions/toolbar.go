package sessions

import (
	"cmp"
	"math"
	"path"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

var (
	secondary = s.LightDark(s.Hex("#334155"), s.Hex("#CBD5E1"))
	mono      = s.Of(s.Font("monospace"), s.SingleLine(true))
	button    = s.Of(s.Height(32), s.PaddingX(10), s.Gap(6), s.Radius(8), s.FontSize(12), s.FontWeight(s.Medium),
		s.TextColor(secondary), s.Background(high), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.75)),
		s.Dynamic(func() s.Attr { return s.Hover(s.Background(high().Mix(ui.Current().Theme().Text, .05))) }),
		s.Pressed(s.Scale(.98)), s.Disabled(s.Opacity(.45)), feedback)
	iconAction = s.Of(s.Width(22), s.Height(22), s.Radius(4), s.TextColor(s.Palette.TextMuted),
		s.Hover(s.TextColor(s.Palette.Text), s.Background(s.Palette.SurfacePressed.Alpha(.58))), s.Pressed(s.Scale(.95)), s.Disabled(s.Opacity(.45)), feedback)
	shadow = s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, .05)})
)

func chosen(active func() bool) s.Attr {
	return s.Dynamic(func() s.Attr {
		if !active() {
			return s.Attr{}
		}
		return s.Of(s.TextColor(kit.TitleColor()), s.BorderColor(s.Palette.Accent.Alpha(.5)), s.Background(high().Mix(container(), .55)), s.Hover(s.Background(s.Palette.Accent.Alpha(.14))))
	})
}

func high() s.Color      { return kit.Colors().High }
func variant() s.Color   { return kit.Colors().Variant }
func surface() s.Color   { return kit.Colors().Surface }
func container() s.Color { return kit.Colors().Container }

func (v *screen) badges() {
	count := ui.NewMemo(func() string {
		shown, total := len(v.shown.Get().items), len(v.data.Get().items)
		if shown != total {
			return strconv.Itoa(shown) + " / " + strconv.Itoa(total)
		}
		return strconv.Itoa(total)
	})
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text(count).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.FixedLineHeight(20), s.Padding(2, 10), s.Radius(14),
			s.Background(s.Palette.Accent.Alpha(.10)), s.TextColor(kit.TitleColor), pop(count.Get, 1.16))
		ui.Dynamic(func() { v.storageSummary(true) })
	})
}

func (v *screen) storageSummary(badge bool) {
	c, r := v.data.Get(), v.shown.Get()
	if c.size <= 0 {
		return
	}
	count, total := strconv.Itoa(len(r.items)), strconv.Itoa(len(c.items))
	size, all := storage(r.size), storage(c.size)
	tip := v.T("sessionsTotalStorageTooltip", "count", total, "size", all)
	text, share := all, ""
	if !badge {
		text = v.T("sessionsCurrentListStorage", "size", all)
	}
	if count != total {
		tip = v.T("sessionsFilteredStorageTooltip", "filteredCount", count, "filteredSize", size, "totalCount", total, "totalSize", all)
		text = size + " / " + all
		if !badge {
			text = v.T("sessionsFilteredListStorage", "size", size)
			if r.size > 0 {
				n := 100 * float64(r.size) / float64(c.size)
				share = "· " + strconv.Itoa(int(math.Round(n))) + "%"
				if n < 1 {
					share = "· <1%"
				}
			}
		}
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(4, 8), s.FontSize(11.5), s.TextColor(secondary),
		s.When(badge, s.Padding(2, 10), s.Height(22), s.FontSize(12), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.6)), s.Background(s.Palette.SurfaceHover.Alpha(.75)))).Tooltip(tip).Children(func() {
		kit.Icon("hard-drive", 12).Style(s.TextColor(s.Palette.TextMuted))
		ui.Text(text).Style(mono)
		if share != "" {
			ui.Text(share).Style(mono, s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Opacity(.75))
		}
	})
}

func (v *screen) importButton() {
	label := v.T("sessionsImportWorkspaceAction")
	ui.ButtonBase().Label(label).Style(button, s.FontWeight(s.Semibold), s.PaddingX(12), s.BorderWidth(0), s.Background(container), s.TextColor(func() s.Color { return kit.Colors().OnContainer }),
		s.Dynamic(func() s.Attr {
			c := kit.Colors()
			return s.Of(s.Hover(s.Background(c.Container.Mix(c.Primary, .10))), s.Pressed(s.Background(c.Container.Mix(c.Primary, .18))))
		})).
		Disabled(func() bool { return v.Private || v.editing() }).OnClick(func() { v.open("import") }).Children(func() {
		kit.Icon("folder-plus", 14)
		ui.Text(label).Style(s.SingleLine(true))
	})
}

func (v *screen) compact(width float32) bool {
	w := v.area.Get().Width
	return w > 0 && w < width
}

func (v *screen) controls() {
	panel := ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Background(s.Palette.Surface), s.Radius(16), s.BorderWidth(1), s.BorderColor(s.Palette.Border), shadow)
	v.area = panel.Size()
	panel.Children(func() {
		ui.Row().Style(kit.ToolbarStyle, s.Padding(10, 16), s.Gap(10)).Children(func() {
			ui.Row().Style(grow, s.Width(360), s.MinWidth(260), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
				key := v.T("sessionsSearchPlaceholder")
				input := v.query
				if v.Private {
					// 深链接仍参与过滤，禁用的输入框不能展示或复制会话 ID。
					input = ui.NewSignal("")
				}
				ui.SearchField(input).Label(key).Placeholder(key).Disabled(v.Private).Style(grow, s.Width(120), s.MinWidth(104), s.MaxWidth(280), s.Height(32), s.FontSize(12), s.Radius(8), s.Background(high), s.BorderColor(s.Palette.Border.Alpha(.75)), s.Focused(s.BorderColor(s.Palette.Accent)), feedback)
				v.projects()
				v.quickFilter()
			})
			ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(8)).Children(func() {
				v.sortButton()
				v.viewSwitch()
				v.batchButton()
				v.refreshControls()
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border.Alpha(.42)))
		v.facets()
		ui.Show(func() bool { return v.data.Get().incomplete }, func() {
			ui.Row().Style(line, s.Padding(0, 16, 8)).Children(func() {
				ui.Text(v.T("sessionsSourceIncompleteNotice")).Style(kit.MutedStyle, grow)
				v.retry()
			})
		})
	})
}

func (v *screen) projects() {
	open := ui.NewSignal(false)
	label := func() string {
		if key := v.workspace.Get(); key != "" {
			return path.Base(key) + " (" + strconv.Itoa(v.data.Get().counts[key]) + ")"
		}
		return v.T("sessionsAllProjects")
	}
	anchor := ui.ButtonBase().Style(button, chosen(func() bool { return v.workspace.Get() != "" })).Label(label).
		Tooltip(func() string { return cmp.Or(v.workspace.Get(), v.T("sessionsSearchWorkspacePlaceholder")) }).Disabled(v.Private).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
		kit.Icon("folder", 14)
		ui.Text(label).Style(s.SingleLine(true), s.MaxWidth(180))
		kit.Icon("chevron-down", 12).Style(s.Opacity(.7))
	})
	ui.Popover(anchor, open, func(panel ui.Element) {
		panel.Style(s.Width(280), s.MaxHeight(360), s.Radius(12), s.Padding(4), s.Gap(2), s.Background(high), kit.PopoverMotion())
		query := ui.NewSignal("")
		ui.Row().Style(line, divider, s.Padding(4, 6, 8)).Children(func() {
			ui.SearchField(query).Label(v.T("sessionsSearchWorkspacePlaceholder")).Placeholder(v.T("sessionsSearchWorkspacePlaceholder")).Style(grow, s.Height(28), s.FontSize(11), s.Radius(6)).Focus()
		})
		pick := func(key string) { v.workspace.Set(key); open.Set(false) }
		v.projectOption("", &v.workspace, "", pick)
		v.projectList(query, &v.workspace, "", pick)
	}, ui.Placement{Align: s.Start})
}

func (v *screen) projectList(query, selection *ui.Signal[string], current string, pick func(string)) {
	paths := ui.NewMemoFunc(func() []string {
		text := strings.ToLower(cleanPath(query.Get()))
		var keys []string
		for _, key := range v.data.Get().workspaces {
			if strings.Contains(strings.ToLower(key), text) {
				keys = append(keys, key)
			}
		}
		return keys
	}, nil)
	moving := selection != &v.workspace
	if moving {
		ui.Row().Style(line, s.FontSize(11), s.TextColor(secondary)).Children(func() {
			ui.Text(v.T("sessionsMoveExisting")).Style(grow, s.FontWeight(s.Semibold))
			ui.Text(func() string { return strconv.Itoa(len(paths.Get())) })
		})
	}
	list := ui.List(paths.Get, func(key string) string { return key }, func(key string, _ ui.ListRow) { v.projectOption(key, selection, current, pick) }).
		Label(v.T("sessionsMoveExisting")).EstimatedRowHeight(41).Style(s.Width(s.Fill), s.MinHeight(40), s.Height(func() float32 { return float32(min(264, 41*max(1, len(paths.Get())))) })).
		Children(func() { ui.Text(v.T("activityFilterNoMatches")).Style(kit.MutedStyle, s.Padding(10)) }).Scrollbars(false)
	if moving {
		list.Style(s.Background(s.Palette.Surface), s.Padding(4), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.6)), s.Height(func() float32 { return float32(min(260, 10+50*max(1, len(paths.Get())))) }))
	}
}

func (v *screen) projectOption(key string, selection *ui.Signal[string], current string, pick func(string)) {
	name, label := path.Base(key), key
	if key == "" {
		name = v.T("sessionsAllProjects")
		label = name
	}
	moving := selection != &v.workspace
	selected := func() bool { return selection.Get() == key }
	ui.ButtonBase().Label(label).Tooltip(key).OnClick(func() { pick(key) }).Style(line, s.Padding(6, 10), s.Radius(7), s.FontSize(12), s.TextColor(s.Palette.Text), s.Justify(s.Start),
		s.Hover(s.Background(s.Palette.SurfacePressed.Alpha(.58))), s.When(selected, s.Background(s.Palette.Accent.Alpha(.09)), s.TextColor(s.Palette.Accent)), feedback).Children(func() {
		if moving {
			ui.Box().Style(s.Width(28), s.Height(28), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Background(s.Palette.Accent.Alpha(.08))).Children(func() { kit.Icon("folder", 14).Style(s.TextColor(kit.TitleColor)) })
		} else {
			kit.Icon("check", 13).Style(s.When(func() bool { return !selected() }, s.Opacity(0)))
		}
		ui.Column().Style(grow, s.Gap(2)).Children(func() {
			ui.Text(name).Style(s.FontWeight(s.Medium), s.SingleLine(true))
			if key != "" {
				ui.Text(key).Style(mono, s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			}
		})
		if moving && key == current {
			ui.Text(v.T("sessionsMoveCurrent")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		}
		ui.Text(func() string {
			c := v.data.Get()
			if key == "" {
				return strconv.Itoa(len(c.items))
			}
			return strconv.Itoa(c.counts[key])
		}).Style(mono, s.FontSize(11), s.When(moving, s.Padding(2, 8), s.FontSize(10), s.Background(s.Palette.SurfacePressed), s.Radius(10)))
		if moving {
			ui.Show(selected, func() { kit.Icon("check", 14).Style(s.TextColor(s.Palette.Accent)) })
		}
	})
}

func (v *screen) quickFilter() {
	active := func() bool { return v.rule.Get().active() }
	label := v.T("sessionsQuickFilter")
	ui.Row().Children(func() {
		ui.ButtonBase().Style(button, chosen(active), s.When(active, s.FontWeight(s.Semibold), s.Radius(8, 0, 0, 8), s.BorderWidth(1, 0, 1, 1))).
			Label(label).Tooltip(v.T("sessionsQuickFilterTooltip")).OnClick(func() { v.open("cleanup") }).Children(func() {
			kit.Icon("funnel", 13)
			ui.Text(label).Style(s.SingleLine(true)).Hidden(func() bool { return v.compact(860) })
		})
		ui.Show(active, func() {
			ui.ButtonBase().Label(v.T("sessionsClearFilter")).Tooltip(v.T("sessionsClearFilter")).Style(button, chosen(active), s.Width(24), s.Padding(0), s.Radius(0, 8, 8, 0)).OnClick(func() { v.rule.Set(cleanupRule{}) }).Children(func() { kit.Icon("x", 12) })
		})
	})
}

func dropdown(width int) ui.PopoverMenuButtonOptions {
	return ui.PopoverMenuButtonOptions{
		Placement: ui.Placement{Align: s.End, Offset: 4},
		Panel: s.Of(s.MinWidth(width), s.Padding(5), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.85)),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 32, Spread: -6, Color: s.RGBA(15, 23, 42, .20)}, s.BoxShadow{Y: 2, Blur: 8, Spread: -2, Color: s.RGBA(15, 23, 42, .06)})),
		Item: s.Of(s.Padding(7, 10), s.Radius(8), s.FontSize(12.5)),
	}
}

func (v *screen) sortButton() {
	tip := func() string { return v.T("sessionsSortTooltip", "sort", v.T(v.order.Get())) }
	ui.ButtonBase().Label(tip).Tooltip(tip).Style(button, chosen(func() bool { return v.order.Get() != sortKeys[0] })).Children(func() {
		kit.Icon("arrow-down-up", 13)
		ui.Text(func() string { return v.T(v.order.Get()) }).Style(s.SingleLine(true))
		kit.Icon("chevron-down", 12).Style(s.Opacity(.7))
	}).PopoverMenuButton(func(m *ui.Menu) {
		m.Style(s.Background(kit.PopupSurface()))
		if !ui.Current().Preferences().ReduceMotion {
			m.Style(menuEnter)
		}
		for _, key := range sortKeys {
			m.Item(v.T(key)).Checked(key == v.order.Peek()).OnClick(func() { v.order.Set(key) })
		}
	}, dropdown(160))
}

func (v *screen) batchButton() {
	label := func() string {
		if v.batch.Get() {
			return v.T("sessionsBatchModeExit")
		}
		return v.T("sessionsBatchMode")
	}
	ui.ButtonBase().Label(label).Tooltip(label).Style(button, chosen(v.batch.Get), s.When(&v.batch, s.FontWeight(s.Semibold))).Disabled(func() bool { return v.Private || v.editing() }).
		OnClick(func() { v.batch.Set(!v.batch.Peek()); v.selected.Clear() }).Children(func() {
		ui.Show(&v.batch, func() { kit.Icon("x", 14) }, func() { kit.Icon("square-check-big", 13) })
		ui.Text(func() string {
			if v.batch.Get() && v.selected.Len() > 0 {
				return label() + " (" + strconv.Itoa(v.selected.Len()) + ")"
			}
			return label()
		}).Style(s.SingleLine(true))
	})
}

func (v *screen) refreshControls() {
	format := func(n int) string {
		if n <= 0 {
			return v.T("sessionsAutoRefreshOff")
		}
		return v.T("sessionsAutoRefreshSeconds", "seconds", strconv.Itoa(n))
	}
	ui.Row().Style(s.Align(s.Center), s.Height(32), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.75)), s.Background(high)).Children(func() {
		ui.ButtonBase().Label(v.T("sessionsRefresh")).Tooltip(v.T("sessionsRefresh")).Style(iconAction, s.Height(30), s.Width(32), s.Radius(8, 0, 0, 8), s.TextColor(secondary)).
			Disabled(func() bool { return v.loading.Get() || v.editing() }).OnClick(v.reload).Children(func() {
			ui.Show(&v.loading, func() { kit.Icon("refresh-cw", 14).Style(s.TextColor(kit.TitleColor), spin()) }, func() { kit.Icon("refresh-cw", 14) })
		})
		ui.Box().Style(s.Width(1), s.Height(16), s.Background(s.Palette.Border.Alpha(.6)))
		ui.ButtonBase().Group().Style(iconAction, s.Width(s.Auto), s.Height(30), s.Radius(0, 8, 8, 0), s.PaddingX(8), s.Gap(4), s.TextColor(func() s.Color {
			if v.interval.Get() > 0 {
				return kit.TitleColor()
			}
			return s.Palette.TextMuted
		})).
			Label(func() string { return format(v.interval.Get()) }).Disabled(func() bool { return v.Busy(intervalKey) }).Tooltip(func() string {
			if v.interval.Get() == 0 {
				return v.T("sessionsAutoRefreshInactive")
			}
			return v.T("sessionsAutoRefreshActive", "seconds", strconv.Itoa(v.interval.Get()))
		}).Children(func() {
			kit.Icon("timer", 13).Style(s.When(func() bool { return !ui.Current().Preferences().ReduceMotion }, s.GroupHover(s.Y(-1), s.Scale(1.08)), s.GroupPressed(s.Y(0), s.Scale(.9)), timerMotion))
			ui.Show(func() bool { return v.interval.Get() > 0 }, func() {
				ui.Text(func() string { return format(v.interval.Get()) }).Style(mono, s.FontSize(12), s.FontWeight(s.Semibold))
			})
			kit.Icon("chevron-down", 11).Style(s.Opacity(.7))
		}).PopoverMenuButton(func(m *ui.Menu) {
			m.Style(s.Background(kit.PopupSurface()))
			if !ui.Current().Preferences().ReduceMotion {
				m.Style(menuEnter)
			}
			for _, n := range []int{0, 10, 30, 60, 300} {
				m.Item(format(n)).Checked(n == v.interval.Peek()).OnClick(func() {
					if n == v.interval.Peek() {
						return
					}
					svc := v.Svc
					v.Do(intervalKey, func() error { return svc.UpdateSessionAutoRefresh(n) }, func() { v.interval.Set(n) })
				})
			}
		}, dropdown(140))
	})
}
