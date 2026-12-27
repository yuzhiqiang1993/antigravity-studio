package sessions

import (
	"cmp"
	"path"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type listRow struct {
	key                            string
	item                           *entry
	group                          *group
	node                           *model.SessionSubagentNode
	first, last, grouped, lastNode bool
}

func (v *screen) rows() []listRow {
	r := v.shown.Get()
	out := make([]listRow, 0, len(r.items))
	trees := v.trees.Get()
	grouped := v.layout.Get() == 1
	appendRows := func(items []*entry) {
		for _, e := range items {
			out = append(out, listRow{key: e.ID, item: e, grouped: grouped, first: len(out) == 0})
			if tree := trees[e.ID]; tree != nil && tree.data != nil {
				agents := orderedAgents(tree.data)
				for i, node := range agents {
					out = append(out, listRow{key: "agent:" + e.ID + ":" + node.ID, node: node, lastNode: i == len(agents)-1})
				}
			}
		}
		if len(items) > 0 {
			out[len(out)-1].last = true
		}
	}
	if !grouped {
		appendRows(r.items)
		return out
	}
	search := strings.TrimSpace(v.query.Get()) != ""
	for i, g := range v.grouped.Get() {
		out = append(out, listRow{key: "group:" + g.key, group: g, first: i == 0})
		if search || !v.collapsed.Has(g.key) {
			appendRows(g.items)
		}
	}
	return out
}

func (v *screen) list(body ui.Element) {
	// 筛选后只保留结果中的选择，避免批量操作作用于不可见会话。
	ui.Watch(v.shown.Get, func(r, _ *results) {
		if v.selected.PeekLen() == 0 {
			return
		}
		var ids []string
		for _, e := range r.items {
			if v.selected.PeekHas(e.ID) {
				ids = append(ids, e.ID)
			}
		}
		v.selected.Replace(ids...)
	})
	ui.Show(func() bool { return len(v.shown.Get().items) > 0 }, func() {
		// 仅首屏、至多 14 行。经过一次实际布局后不再给回收重建的行播放入场。
		n := 0
		if !v.revealed {
			height := body.LayoutBounds().H
			if height <= 0 {
				height = ui.Current().Size().Peek().Height - 171
			}
			h := float32(70)
			if w := v.area.Peek().Width; w > 0 && w < 724 {
				h = 95
			}
			n = min(14, len(v.shown.Peek().items), max(1, int((height+48+h-1)/h)))
			ui.AfterFrame(func() { v.revealed = true })
		}
		list := ui.List(v.rows, func(row listRow) string { return row.key }, func(row listRow, r ui.ListRow) {
			if !v.revealed && n > 0 {
				if i := ui.Untrack(r.Index); i < n {
					r.Element().Style(enter(8, 100*time.Millisecond*time.Duration(i)/time.Duration(max(n-1, 1))))
				}
			}
			if row.group != nil {
				if !row.first {
					ui.Box().Style(s.Height(12))
				}
				v.groupRow(row.group)
				return
			}
			card := ui.Column().Style(ledgerEdge(row.first, row.last))
			if row.node != nil {
				card.Style(s.Background(agentSurface))
			}
			card.Children(func() {
				if row.node != nil {
					v.node(row.node, row.lastNode)
					if row.lastNode && !row.last {
						rowDivider()
					}
					return
				}
				v.sessionRow(row.item, row.grouped)
				if !row.last {
					ui.Show(func() bool {
						t := v.trees.Get()[row.item.ID]
						return t == nil || t.data == nil || len(t.data.Nodes) == 0
					}, rowDivider)
				}
			})
		}).EstimatedRowHeight(70).Label(v.T("sessionsTitle")).Style(s.Width(s.Fill), s.MinHeight(0), s.Padding(0, 4, 24, 0))
		list.Scrollbars(false)
		ui.Watch(v.layout.Get, func(int, int) { list.ScrollTo(0, s.Start) })
		ui.Watch(v.filter, func(f, prev filter) {
			if f != prev {
				list.ScrollTo(0, s.Start)
			}
		})
	}, v.emptyList)
}

func rowDivider() {
	ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(s.Palette.Border.Alpha(.42)))
}

func ledgerSurface() s.Color {
	c := kit.Colors()
	if ui.Current().Theme().Dark {
		return c.Surface.Mix(c.Card, .52)
	}
	return c.Surface
}

func ledgerEdge(first, last bool) s.Attr {
	var top, bottom float32
	if first {
		top = 1
	}
	if last {
		bottom = 1
	}
	return s.Of(s.Width(s.Fill), s.Background(ledgerSurface), s.BorderWidth(top, 1, bottom, 1), s.Radius(12*top, 12*top, 12*bottom, 12*bottom), s.BorderColor(s.Palette.Border.Alpha(.65)), s.Overflow(s.Clip), s.When(last, shadow))
}

func (v *screen) groupRow(g *group) {
	label, full := v.T("sessionsUncategorizedWorkspace"), g.key
	if full != "" {
		label = path.Base(full)
	}
	if v.Private && full != "" {
		label, full = "••••", ""
	}
	search := func() bool { return strings.TrimSpace(v.query.Get()) != "" }
	collapsed := func() bool { return !search() && v.collapsed.Has(g.key) }
	toggle := func() {
		if !search() {
			v.collapsed.Toggle(g.key)
		}
	}
	ui.Row().Style(line, ledgerEdge(true, false), s.When(collapsed, s.Radius(12), s.BorderWidth(1), shadow), s.Padding(8, 16), s.Cursor(s.CursorPointer), feedback,
		s.Background(func() s.Color { return surface().Mix(variant(), .32) }), s.Dynamic(func() s.Attr { return s.Hover(s.Background(surface().Mix(variant(), .52))) })).OnClick(toggle).Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Right(0), s.Height(1), s.Background(s.Palette.Border.Alpha(.45))).Hidden(collapsed)
		ui.ButtonBase().Style(iconAction, s.Width(18), s.Height(18)).Disabled(search).Label(func() string {
			if collapsed() {
				return v.T("sessionsGroupExpand")
			}
			return v.T("sessionsGroupCollapse")
		}).OnClick(toggle).Children(func() { kit.Icon("chevron-down", 14).Style(feedback, s.When(collapsed, s.Rotate(-90))) })
		ui.Show(&v.batch, func() { v.selectionBox(v.T("sessionsSelectGroup", "group", label), g.items) })
		kit.Icon("folder", 14).Style(s.TextColor(kit.TitleColor))
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true), s.MinWidth(0)).Tooltip(full)
		ui.Text(strconv.Itoa(len(g.items))).Style(mono, s.FontSize(10.5), s.FontWeight(s.Semibold), s.Radius(12), s.Background(variant), s.Padding(1, 6), s.TextColor(secondary))
		if g.size > 0 {
			ui.Text("· "+storage(g.size)).Style(mono, s.FontSize(11), s.TextColor(s.Palette.TextMuted)).Hidden(func() bool { return v.compact(564) })
		}
		kit.Spacer()
		if full != "" {
			ui.Row().Style(s.MaxWidth(s.Percent(50)), s.MinWidth(0), s.Align(s.Center), s.Gap(4)).Children(func() {
				if parent := path.Dir(full); parent != "/" && parent != "/Users" && parent != "." {
					ui.Text(parent).Style(mono, s.FontSize(11), s.MinWidth(0), s.TextColor(s.Palette.TextMuted)).Tooltip(full)
				}
				v.pathActions(full, 12)
			})
		}
	})
}

func (v *screen) selectionBox(label string, items []*entry) {
	checked := ui.NewSignal(false)
	ui.Watch(func() bool {
		for _, e := range items {
			if !v.selected.Has(e.ID) {
				return false
			}
		}
		return len(items) > 0
	}, func(all, _ bool) { checked.Set(all) })
	kit.Checkbox(checked, "").Label(label).Disabled(v.editing).OnChange(func() {
		for _, e := range items {
			v.selected.Set(e.ID, checked.Peek())
		}
	})
}

func (v *screen) title(e *entry) string {
	if v.Private {
		return v.T("sessionsDefaultTitle", "id", "••• "+strconv.Itoa(e.ordinal))
	}
	if e.Title == "" {
		return v.T("sessionsDefaultTitle", "id", shortID(e.ID))
	}
	return cmp.Or(displayTitle(safeText(e.Title), e.WorkspacePath), v.T("sessionsDevTaskTitle", "id", shortID(e.ID)))
}

func (v *screen) sessionRow(e *entry, grouped bool) {
	title := v.title(e)
	menu := func(m *ui.Menu) { v.menu(m, e) }
	hovered := ui.NewSignal(false)
	narrow := func() bool { return v.compact(724) }
	row := ui.Row().Style(line, s.Gap(12), s.Padding(10, 16), s.When(grouped, s.PaddingLeft(40)), s.MinHeight(69), s.When(narrow, s.MinHeight(94)), feedback,
		s.When(&v.batch, s.Cursor(s.CursorPointer)), s.Dynamic(func() s.Attr { return v.rowSurface(e) }),
		s.When(func() bool { return v.deleting.Get()[e.ID] }, s.Opacity(.6))).Group().PopoverMenu(menu)
	row.OnHover(func(over bool) { hovered.Set(over) }).OnClick(func() {
		if v.batch.Peek() && !v.Private && !v.editing() {
			v.selected.Toggle(e.ID)
		}
	}).Children(func() {
		ui.Show(&v.batch, func() { v.selectionBox(title, []*entry{e}) })
		ui.Column().Style(grow, s.Gap(6)).Children(func() {
			ui.Row().Style(line, s.Gap(12), s.Height(24)).Children(func() {
				v.headline(e, title)
				v.rowActions(e, menu, func() bool { return hovered.Get() || row.FocusWithin() })
				v.updatedTime(e)
			})
			ui.Row().Style(line, s.Gap(12), s.When(narrow, s.Direction(s.Vertical), s.Align(s.Start), s.Gap(6))).Children(func() {
				v.identity(e, grouped, narrow)
				v.telemetry(e, narrow)
			})
		})
	})
	flashRow(row, e.flash)
	ui.Show(func() bool { return v.trees.Get()[e.ID] != nil }, func() { v.agentPanel(e) })
}

func (v *screen) rowSurface(e *entry) s.Attr {
	c := kit.Colors()
	bg, hover := ledgerSurface(), c.Surface.Mix(c.Variant, .22)
	switch {
	case v.selected.Has(e.ID):
		bg, hover = c.Surface.Mix(c.Container, .32), c.Surface.Mix(c.Container, .42)
	case v.live.Get()[e.ID] != "":
		bg, hover = c.Surface.Mix(c.Primary, .05), c.Surface.Mix(c.Primary, .09)
	case e.IsAbnormal:
		warning := ui.Current().Theme().Resolve(warnFill)
		bg, hover = c.Surface.Mix(warning, .14), c.Surface.Mix(warning, .26)
	case v.batch.Get():
		hover = c.Surface.Mix(c.Variant, .38)
	}
	return s.Of(s.Background(bg), s.Hover(s.Background(hover)))
}

func (v *screen) headline(e *entry, title string) {
	ui.Row().Style(grow, s.Align(s.Center), s.Gap(8), s.Overflow(s.Clip)).Children(func() {
		if e.IsPinned {
			kit.Icon("pin", 13).Style(s.TextColor(kit.TitleColor)).Tooltip(v.T("sessionsPinned"))
		}
		ui.Text(title).Style(s.FontSize(13.5), s.LetterSpacing(-.0675), s.FontWeight(s.Semibold), s.SingleLine(true), s.MinWidth(0), s.TextColor(s.Palette.Text), feedback,
			s.Dynamic(func() s.Attr {
				if v.live.Get()[e.ID] != "" {
					return s.Of(s.TextColor(kit.TitleColor()), s.FontWeight(s.Bold))
				}
				return s.Attr{}
			})).Tooltip(func() string {
			if v.batch.Get() || v.Private {
				return title
			}
			return cmp.Or(safeText(e.Title), title) + "\n(" + v.T("sessionsDoubleClickRenameHint") + ")"
		}).OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 && !v.Private && !v.editing() && !v.batch.Peek() {
				v.open("rename", e)
			}
		})
		ui.DynamicOn(func() string { return v.live.Get()[e.ID] }, func(label string) {
			if label != "" {
				statusBadge(label, "streaming")
			}
		})
		if e.IsAbnormal {
			statusBadge(v.T("sessionsCleanupAbnormal"), "waiting")
		}
		if max(e.SubagentCount, e.ActiveSubagentCount) > 0 {
			v.agentButton(e)
		}
	})
}

func (v *screen) updatedTime(e *entry) {
	when := v.relative(e.UpdatedAtEpochMillis)
	tip := when
	if e.UpdatedAtEpochMillis > 0 {
		tip = v.T("sessionsUpdatedAt", "time", time.UnixMilli(e.UpdatedAtEpochMillis).Format("2006-01-02 15:04:05"))
	}
	ui.Text(when).Style(mono, s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.End), s.MinWidth(64), s.MaxWidth(120), s.NoShrink(true), s.MarginLeft(-6)).Tooltip(tip)
}

func (v *screen) agentButton(e *entry) {
	caption := v.count("sessionsSubagentBadge", max(e.SubagentCount, e.ActiveSubagentCount))
	expanded := func() bool { return v.trees.Get()[e.ID] != nil }
	ui.ButtonBase().Label(caption).Expanded(expanded).Style(s.Height(22), s.PaddingX(8), s.Radius(12), s.Gap(4), s.FontSize(11), s.FontWeight(s.Medium), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.6)), s.TextColor(secondary), feedback,
		s.Background(func() s.Color { return variant().Alpha(.5) }), s.Hover(s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.Text)), s.Pressed(s.Scale(.98)),
		s.When(expanded, s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.12)), s.TextColor(s.Palette.Accent))).OnClick(func() { v.toggleTree(e) }).Children(func() {
		kit.Icon("git-branch", 11)
		ui.Text(caption).Style(s.SingleLine(true))
		if e.ActiveSubagentCount > 0 {
			ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(success), pulse(.5, time.Second, standard))
			ui.Text(v.count("sessionsSubagentActiveSuffix", e.ActiveSubagentCount)).Style(s.SingleLine(true), s.TextColor(success))
		}
		kit.Icon("chevron-down", 11).Style(feedback, s.When(expanded, s.Rotate(180)))
	})
}
