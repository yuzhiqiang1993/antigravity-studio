package activity

import (
	"cmp"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

func (a *screen) layout(items []*record, cluster bool, w int) kit.LogTableLayout {
	metrics := make([]kit.LogRowMetrics, len(items))
	for i, r := range items {
		metrics[i] = r.layoutMetrics
	}
	return kit.ComputeLogTableLayout(metrics, cluster, a.query.Get().TimeRange != "today", w)
}

func (a *screen) flatten(groups []group, w int) []listRow {
	var rows []listRow
	states := a.fold.Get()
	timeline := a.timeline.Get()
	for _, g := range groups {
		n, fold := len(g.items), states[g.id]
		cluster := g.id.root != ""
		key := g.id.host + "\x00" + g.id.root
		if cluster {
			rows = append(rows, listRow{key: "h:" + key, id: g.id, title: g.title, count: n, timeline: timeline, top: true, subagent: g.subagent, inflight: g.inflight})
			if n > 1 && fold < 0 {
				continue
			}
		}
		visible, more := n, false
		if cluster && n > kit.LogGroupLimit {
			selected := a.selected.Get()
			more = !slices.ContainsFunc(g.items[kit.LogGroupLimit:], func(r *record) bool {
				return pending(r.ActivityLog) || selected != nil && selected.ID == r.ID
			})
			if more && fold <= 0 {
				visible = kit.LogGroupLimit
			}
		}
		t := a.layout(g.items[:visible], cluster, w)
		header := (cluster || timeline) && t.Grid
		if header {
			rows = append(rows, listRow{key: "c:" + key, layout: t, id: g.id, timeline: timeline, header: true, top: !cluster, inflight: g.inflight})
		}
		for i, r := range g.items[:visible] {
			rows = append(rows, listRow{key: "r:" + r.ID, id: g.id, record: r, layout: t, timeline: timeline, top: !cluster && !header && i == 0, bottom: i == visible-1 && !more,
				first: i == 0, last: i == visible-1, inflight: g.inflight})
		}
		if more {
			rows = append(rows, listRow{key: "t:" + key, id: g.id, timeline: timeline, toggle: true, count: n - kit.LogGroupLimit, bottom: true, inflight: g.inflight})
		}
	}
	return rows
}

func (a *screen) results() {
	a.runPendingClock()
	batch := a.logBatches()
	motion := a.listMotion(batch)
	groups := ui.NewMemoFunc(func() []group { return a.groups(batch.Get()) }, nil)
	empty := func() bool { return len(groups.Get()) == 0 }
	ui.Show(a.failed, func() { a.retry(a.refresh) })
	pane := ui.Column().Style(s.Width(s.Fill), s.MinHeight(0), s.Grow(1), s.PaddingRight(4))
	size := a.BodySize(pane)
	pane.Children(func() {
		// 列布局只在跨过断点时变化。精确宽度仅用于首次挂载时估算账号列，
		// 不参与行身份比较，避免侧栏收放期间每帧重建整个列表。
		width := ui.NewMemo(func() int { return int(size.Get().Width) - 6 })
		rows := ui.NewMemoFunc(func() []listRow { return a.flatten(groups.Get(), width.Get()) }, slices.Equal)
		a.list = ui.List(rows, func(r listRow) string { return r.key }, func(row listRow, _ ui.ListRow) {
			a.tableRow(row, motion, float32(width.Peek()))
		}).
			Header(func(row listRow) bool { return row.timeline && row.header }).
			Label(a.T("activityPageTitle")).EstimatedRowHeight(46).KeepOffset(a.following).Style(s.Grow(1), s.MinHeight(0), ui.LiveOpacity(motion.fade))
		a.list.Hidden(empty).Scrollbars(false).TrackScroll(a.MainScroll)
		// List.Children 的空白区会按虚拟行的最小宽度测量。空态须独占列表外的整个内容宽度。
		ui.Show(empty, func() {
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() { ui.Dynamic(a.empty) })
		})
		a.loadingBar()
	})
}

func (a *screen) tableRow(row listRow, motion *listMotion, width float32) {
	isGroup := row.top && row.id.root != ""
	closed := func() bool { return isGroup && row.count > 1 && a.fold.Get()[row.id] < 0 }
	selected := func() bool {
		r := a.selected.Get()
		if r == nil {
			return false
		}
		if row.id.root != "" {
			return a.selectedGroup.Get() == row.id
		}
		return row.record != nil && !row.timeline && row.record.ID == r.ID
	}
	box := ui.Column().Style(kit.LogFrame(row.top, row.bottom), feedback,
		s.When(row.top && row.bottom && !row.timeline, s.BorderStyle(s.Dashed), s.Hover(s.BorderColor(s.Palette.Accent.Alpha(.45)))), s.When(row.inflight, s.BorderColor(s.Palette.Accent.Alpha(.40))), s.When(selected, s.BorderColor(s.Palette.Accent)),
		s.When(closed, s.Radius(12), s.BorderWidth(1)))
	box.Children(func() {
		switch {
		case isGroup:
			a.groupRow(row, closed)
		case row.header:
			kit.LogTableHeader(a.Page, row.layout)
		case row.toggle:
			a.expandRow(row)
		default:
			el := a.logRow(row, width)
			motion.enter(el, row.record.ID)
		}
	})
	if row.bottom || isGroup {
		ui.Box().Style(s.Height(10)).Hidden(func() bool { return !row.bottom && !closed() })
	}
}

func (a *screen) groupRow(row listRow, closed func() bool) {
	hostKey := ""
	switch row.id.host {
	case a.T("usageSourceApp"):
		hostKey = "app"
	case a.T("usageSourceCli"):
		hostKey = "cli"
	case a.T("usageSourceVsCode"):
		hostKey = "extension"
	default:
		hostKey = "ide"
	}
	kit.LogGroupHeader(a.Page, kit.LogGroupHeaderSpec{
		HostKey: hostKey, HostName: row.id.host, Title: row.title, Count: row.count, Subagent: row.subagent,
		Closed: closed,
		OnToggle: func() {
			if closed() {
				a.setFold(row.id, 0)
			} else {
				a.setFold(row.id, -1)
			}
		},
		RenderWorkspace: func() { a.workspace(row.id.root) },
		RenderTitle:     func() { a.sessionTitle(row.id.root, row.title, true) },
		RenderActions: func() {
			kit.IconButtonSized("list-filter", a.T("activityFilterSessionTitle"), 14, func() { a.bySession(row.id.root) }).Style(s.Size(26), s.TextColor(s.Palette.TextMuted), s.GroupHover(s.TextColor(s.Palette.Accent)), s.Focused(s.TextColor(s.Palette.Accent)))
		},
	})
}

func (a *screen) expandRow(row listRow) {
	expanded := func() bool { return a.fold.Get()[row.id] > 0 }
	kit.LogExpandButton(a.Page, expanded, func() int { return row.count }, kit.LogGroupLimit, func() {
		if expanded() {
			a.setFold(row.id, 0)
		} else {
			a.setFold(row.id, 1)
		}
	})
}

func (a *screen) sessionTitle(id, title string, group bool) {
	ui.DynamicOn(func() string { return cmp.Or(title, a.metadata.Get()[id].title) }, func(resolved string) { a.sessionButton(id, resolved, group) })
}

func (a *screen) sessionButton(id, title string, group bool) {
	kit.LogSessionTitle(a.Page, id, kit.LogSessionName(a.Page, title), group, kit.SessionActions{
		Highlight: a.highlight,
		Workspace: func() string { return a.metadata.Get()[id].workspace },
		Copy:      func() { a.feedbackCopy("session:"+id, a.sessionCopy(id)) },
		Copied:    func() bool { return a.copied.Get() == "session:"+id },
	})
}

func (a *screen) feedbackCopy(key, raw string) {
	if raw == "" {
		a.Toast(a.T("commonCopyEmpty"))
		return
	}
	ctx := ui.Current()
	kit.WriteClipboardThen(ctx, raw, func(err error) {
		if a.Ctx.Err() != nil {
			return
		}
		if a.cancelCopy != nil {
			a.cancelCopy()
			a.cancelCopy = nil
			a.copied.Set("")
		}
		if err != nil {
			a.Toast(a.T("commonCopyFailed"))
			return
		}
		a.Toast(a.T("commonCopied"))
		if key != "" {
			a.copied.Set(key)
			a.cancelCopy = ctx.After(1500*time.Millisecond, func() { a.copied.Set(""); a.cancelCopy = nil })
		}
	})
}

func (a *screen) highlight(label string) ui.Element {
	term := strings.TrimSpace(a.query.Peek().Search)
	if term != "" {
		runes := []rune(label)
		from, span := []rune(strings.ToLower(label)), []rune(strings.ToLower(term))
		for i := 0; i+len(span) <= len(from); i++ {
			if slices.Equal(from[i:i+len(span)], span) {
				return ui.Spans([]ui.Span{{Text: string(runes[:i])}, {Text: string(runes[i : i+len(span)]), Style: s.Of(s.TextBackground(warning.Alpha(.14)), s.TextColor(warning))}, {Text: string(runes[i+len(span):])}}).Label(label)
			}
		}
	}
	return ui.Text(label)
}
