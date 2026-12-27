package activity

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

// 同一组的表头和记录共用一份列定义。断点取列表的实际内宽，和侧栏是否展开无关。
type tableLayout struct {
	cluster, timeline, detailed, date bool
	grid, route                       bool
	tier, action, carrier             int
	routeKey                          string
}

func carrierWidth(name string) float32 {
	var w float32
	for _, ch := range name {
		if ch > 127 {
			w += 1.7
		} else {
			w++
		}
	}
	return w
}

func byok(r *record) bool {
	return !r.IsOfficialPassthrough && (!pending(r.ActivityLog) || text(r.ProviderName) != "")
}

func (a *screen) layout(items []*record, cluster bool, w int) tableLayout {
	t := tableLayout{cluster: cluster, timeline: a.timeline.Get(), detailed: a.detailed.Get(), date: a.query.Get().TimeRange != "today", routeKey: "activityColAccount"}
	if t.detailed {
		return t
	}
	var provider, official bool
	var accountWidth, providerWidth float32
	for _, r := range items {
		if cluster && r.IsSubagent {
			t.action = 2
		} else if r.RetryCount > 0 || showStatus(r) || hasCheckpoint(r) {
			t.action = max(t.action, 1)
		}
		if byok(r) {
			provider = true
			providerWidth = max(providerWidth, carrierWidth(a.Mask(clean(text(r.ProviderName)))))
		} else {
			official = true
			if name := a.target(r.ActivityLog); name != missing {
				width := carrierWidth(name)
				if text(r.RoutedAccountID) != "" || text(r.RoutedAccountEmail) != "" || r.meta.Plan != "" {
					width += 5
				}
				accountWidth = max(accountWidth, width)
			}
		}
	}
	if provider {
		t.routeKey = "activityColProvider"
		if official {
			t.routeKey = "activityColRouteTarget"
			if providerWidth > 0 {
				providerWidth += 6
			}
		}
	}
	width := max(accountWidth, providerWidth)
	if width > 22 {
		t.carrier = 2
	} else if width > 12.5 || width == 0 && official {
		t.carrier = 1
	}
	if t.date {
		w -= 60
	}
	steps := [3]int{1120, 1340, 1560}
	t.grid, t.route = w >= 660, w >= 900
	if cluster {
		steps = [3]int{1020, 1280, 1520}
		t.grid, t.route = w >= 820, w >= 820
	}
	for _, step := range steps {
		if w >= step {
			t.tier++
		}
	}
	return t
}

func (t tableLayout) columns() s.Attr {
	i := t.tier
	tm := float32(64 + i*4)
	gap := [4]float32{8, 10, 14, 16}[i]
	metrics := [4][5]float32{{48, 54, 64, 46, 56}, {56, 62, 74, 52, 62}, {62, 68, 80, 56, 66}, {68, 74, 86, 60, 70}}[i]
	if t.cluster {
		tm += 18
		gap = [4]float32{8, 12, 14, 16}[i]
		metrics = [4][5]float32{{48, 54, 64, 46, 56}, {58, 64, 74, 54, 64}, {64, 70, 80, 58, 68}, {70, 76, 88, 62, 72}}[i]
	}
	if t.date {
		tm += 48
	}
	action := [3][4]float32{{102, 108, 114, 120}, {120, 128, 136, 142}, {156, 166, 174, 182}}[t.action][i]
	tracks := []s.Track{s.Fixed(tm), s.Fixed(action)}
	if !t.cluster {
		tracks = append(tracks, s.Fr([4]float32{1.22, 1.28, 1.35, 1.45}[i]))
	}
	if t.route {
		mdl, acc := t.routeTracks()
		tracks = append(tracks, mdl, acc)
	}
	for _, width := range metrics {
		tracks = append(tracks, s.Fixed(width))
	}
	return s.Of(s.Width(s.Fill), s.Columns(s.Tracks(tracks...)), s.GapX(gap), s.Align(s.Center), s.PaddingX(14))
}

func (t tableLayout) routeTracks() (s.Track, s.Track) {
	i := t.tier
	var modelWidth, accountWidth [4]float32
	if t.cluster {
		modelWidth = [3][4]float32{{1, 1, 1, 1}, {1.22, 1.32, 1, 1}, {1, 1.08, 1.12, 1.16}}[t.carrier]
		accountWidth = [3][4]float32{{108, 118, 128, 144}, {.85, .86, 210, 232}, {1.08, 1.08, 1.18, 1.2}}[t.carrier]
	} else {
		modelWidth = [3][4]float32{{1.12, 1.18, 1.15, 1.18}, {.96, 1, 1.05, 1.1}, {.92, .96, 1, 1.05}}[t.carrier]
		accountWidth = [3][4]float32{{108, 118, 128, 140}, {.9, .92, 198, 220}, {1.05, 1.12, 1.12, 1.18}}[t.carrier]
	}
	account := s.Fr(accountWidth[i])
	if accountWidth[i] > 2 {
		account = s.Fixed(accountWidth[i])
	}
	return s.Fr(modelWidth[i]), account
}

func (a *screen) tableHeader(t tableLayout) {
	ui.Box().Style(t.columns(), s.Height(29), s.FontSize(12), s.FontWeight(s.Semibold), s.Background(surfaceVariant(.34)), s.TextColor(s.Palette.TextMuted), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.45))).Children(func() {
		for _, key := range []string{"activityColTime", "activityColAction", "activityColSession", "activityColModel", t.routeKey} {
			if t.cluster && key == "activityColSession" || !t.route && (key == "activityColModel" || key == t.routeKey) {
				continue
			}
			ui.Text(a.T(key)).Style(s.SingleLine(true)).TooltipTruncated()
		}
		for _, key := range []string{"activityColTtft", "activityColDuration", "activityColRate", "activityColCache", "activityColContext"} {
			ui.Text(a.T(key)).Style(s.TextAlign(s.End), s.SingleLine(true)).TooltipTruncated()
		}
	})
}

func (a *screen) flatten(groups []group, w int) []listRow {
	var rows []listRow
	states := a.fold.Get()
	for _, g := range groups {
		n, fold := len(g.items), states[g.id]
		cluster := g.id.root != ""
		key := g.id.host + "\x00" + g.id.root
		if cluster {
			rows = append(rows, listRow{key: "h:" + key, id: g.id, title: g.title, count: n, top: true, subagent: g.subagent, inflight: g.inflight})
			if n > 1 && fold < 0 {
				continue
			}
		}
		visible, more := n, false
		if cluster && n > visibleCount {
			selected := a.selected.Get()
			more = !slices.ContainsFunc(g.items[visibleCount:], func(r *record) bool {
				return pending(r.ActivityLog) || selected != nil && selected.ID == r.ID
			})
			if more && fold <= 0 {
				visible = visibleCount
			}
		}
		t := a.layout(g.items[:visible], cluster, w)
		header := (cluster || t.timeline) && t.grid
		if header {
			rows = append(rows, listRow{key: "c:" + key, layout: t, id: g.id, header: true, top: !cluster, inflight: g.inflight})
		}
		for i, r := range g.items[:visible] {
			rows = append(rows, listRow{key: "r:" + r.ID, id: g.id, record: r, layout: t, top: !cluster && !header && i == 0, bottom: i == visible-1 && !more,
				first: i == 0, last: i == visible-1, inflight: g.inflight})
		}
		if more {
			rows = append(rows, listRow{key: "t:" + key, id: g.id, toggle: true, count: n - visibleCount, bottom: true, inflight: g.inflight})
		}
	}
	return rows
}

func (a *screen) results() {
	batch := ui.NewMemo(a.currentLogs)
	motion := a.listMotion(batch)
	groups := ui.NewMemoFunc(func() []group { return a.groups(batch.Get()) }, nil)
	empty := func() bool { return len(groups.Get()) == 0 }
	ui.Show(a.failed, func() { a.retry(a.refresh) })
	pane := ui.Column().Style(s.Width(s.Fill), s.MinHeight(0), s.Grow(1), s.PaddingRight(4))
	size := a.BodySize(pane)
	pane.Children(func() {
		rows := func() []listRow { return a.flatten(groups.Get(), int(size.Get().Width)-6) }
		a.list = ui.List(rows, func(r listRow) string { return r.key }, func(row listRow, _ ui.ListRow) { a.tableRow(row, motion) }).
			Label(a.T("activityPageTitle")).EstimatedRowHeight(46).KeepOffset(a.following).Style(s.Grow(1), s.MinHeight(0), ui.LiveOpacity(motion.fade))
		a.list.Hidden(empty).Scrollbars(false).TrackScroll(a.MainScroll)
		// List.Children 的空白区会按虚拟行的最小宽度测量。空态须独占列表外的整个内容宽度。
		ui.Show(empty, func() {
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() { ui.Dynamic(a.empty) })
		})
		a.loadingBar()
	})
}

func (a *screen) tableRow(row listRow, motion *listMotion) {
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
		return row.record != nil && !row.layout.timeline && row.record.ID == r.ID
	}
	top, bot := float32(0), float32(0)
	if row.top {
		top = 1
	}
	if row.bottom {
		bot = 1
	}
	box := ui.Column().Style(s.Width(s.Fill), s.Overflow(s.Clip), s.Radius(12*top, 12*top, 12*bot, 12*bot),
		s.BorderWidth(top, 1, bot, 1), s.BorderColor(s.Palette.Border.Alpha(.65)), s.Background(surfaceVariant(0)), feedback,
		s.When(row.top && row.bottom && !row.layout.timeline, s.BorderStyle(s.Dashed), s.Hover(s.BorderColor(s.Palette.Accent.Alpha(.45)))), s.When(row.inflight, s.BorderColor(s.Palette.Accent.Alpha(.40))), s.When(selected, s.BorderColor(s.Palette.Accent)),
		s.When(closed, s.Radius(12), s.BorderWidth(1)))
	box.Children(func() {
		switch {
		case isGroup:
			a.groupRow(row, closed)
		case row.header:
			a.tableHeader(row.layout)
		case row.toggle:
			a.expandRow(row)
		default:
			el := a.logRow(row)
			motion.enter(el, row.record.ID)
		}
	})
	if row.bottom || isGroup {
		ui.Box().Style(s.Height(10)).Hidden(func() bool { return !row.bottom && !closed() })
	}
}

func (a *screen) groupRow(row listRow, closed func() bool) {
	many := row.count > 1
	toggle := func() {
		if closed() {
			a.setFold(row.id, 0)
		} else {
			a.setFold(row.id, -1)
		}
	}
	bar := ui.Row().Group().Style(line, s.Height(39), s.PaddingX(14), s.Background(surfaceVariant(.34)), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.45)), s.When(closed, s.BorderWidth(0)), feedback)
	if many {
		bar.Style(s.Hover(s.Background(s.Palette.Border.Alpha(.19)))).OnClick(toggle)
	}
	bar.Children(func() {
		a.hostBadge(row.id.host, false)
		a.workspace(row.id.root)
		ui.Text("·").Style(s.TextColor(s.Palette.TextMuted), s.FontWeight(s.Bold))
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center)).Children(func() { a.sessionTitle(row.id.root, row.title, true) })
		kit.IconButton("list-filter", a.T("activityFilterSessionTitle"), func() { a.bySession(row.id.root) }).Style(s.Width(24), s.Height(24), s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)), feedback)
		if row.subagent {
			a.subagentBadge(false)
		}
		if many {
			count := a.T("activityClusterCount", "count", strconv.Itoa(row.count))
			ui.ButtonBase().Label(count).Style(quiet, mono, s.Height(22), s.NoShrink(true), s.Radius(11), s.PaddingX(10), s.Gap(4), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.65)), s.Background(surfaceVariant(0))).OnClick(toggle).Children(func() {
				ui.Text(count).Style(s.FontWeight(s.Semibold))
				kit.Icon("chevron-down", 12).Style(s.When(closed, s.Rotate(-90)), feedback)
			})
		}
	})
}

func (a *screen) expandRow(row listRow) {
	expanded := func() bool { return a.fold.Get()[row.id] > 0 }
	label := func() string {
		if expanded() {
			return a.T("activityClusterCollapse", "count", strconv.Itoa(visibleCount))
		}
		return a.T("activityClusterExpand", "count", strconv.Itoa(row.count))
	}
	ui.ButtonBase().Label(label).Style(quiet, s.Width(s.Fill), s.Height(36), s.Radius(0), s.FontWeight(s.Semibold), s.FontSize(12.5), s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(s.Palette.Border.Alpha(.42)), s.Background(surfaceVariant(.20)), s.Hover(s.Background(s.Palette.Border.Alpha(.2)), s.TextColor(s.Palette.Accent))).OnClick(func() {
		if expanded() {
			a.setFold(row.id, 0)
		} else {
			a.setFold(row.id, 1)
		}
	}).Children(func() { kit.Icon("chevron-down", 12).Style(s.When(expanded, s.Rotate(180)), feedback); ui.Text(label) })
}

func (a *screen) hostBadge(host string, short bool) {
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.FontWeight(s.Semibold), s.FontSize(12.5), s.TextColor(secondary), s.MaxWidth(230), s.NoShrink(short)).Children(func() {
		switch host {
		case a.T("usageSourceApp"):
			kit.Icon("app-window", 13)
			if short {
				host = "App"
			}
		case a.T("usageSourceCli"):
			kit.Icon("terminal", 13)
			if short {
				host = "CLI"
			}
		case a.T("usageSourceVsCode"):
			kit.Icon("braces", 13)
		default:
			kit.Icon("code-xml", 13)
			if short && host == a.T("usageSourceIde") {
				host = "IDE"
			}
		}
		ui.Text(host).Style(s.SingleLine(true)).TooltipTruncated()
	})
}

func (a *screen) sessionTitle(id, title string, group bool) {
	ui.DynamicOn(func() string { return cmp.Or(title, a.metadata.Get()[id].title) }, func(resolved string) { a.sessionButton(id, resolved, group) })
}

func (a *screen) sessionButton(id, title string, group bool) {
	label := a.session(title, "")
	item := ui.Row().Group().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0), s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(secondary))
	if group && (title != "" || a.Private) {
		item.Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
	}
	copied := func() bool { return a.copied.Get() == "session:"+id }
	if !a.Private && id != "" {
		item.Label(a.T("sessionsCopySessionId")).Role(ui.RoleButton).Focusable().OnClick(func() { a.feedbackCopy("session:"+id, a.sessionCopy(id)) }).Tooltip(func() string {
			if copied() {
				return a.T("activityPayloadCopied")
			}
			tip := label
			if ws := a.metadata.Get()[id].workspace; ws != "" {
				tip += "\n" + a.T("activitySessionProject", "project", ws)
			}
			return tip + "\n" + a.T("activityCopySessionHint", "id", clean(id))
		}).Style(s.Hover(s.TextColor(s.Palette.Accent)), s.Pressed(s.Opacity(.7)), feedback)
	} else {
		item.Tooltip(label)
	}
	item.Children(func() {
		if group {
			kit.Icon("message-square", 14).Style(s.TextColor(kit.TitleColor))
		}
		a.highlight(label).Style(s.SingleLine(true), s.MinWidth(0))
		if !a.Private && id != "" {
			ui.Show(copied, func() { kit.Icon("check", 12).Style(s.TextColor(success)) }, func() {
				kit.Icon("copy", 11).Style(s.Opacity(0), s.GroupHover(s.Opacity(.85)), s.GroupFocusWithin(s.Opacity(.85)), feedback)
			})
		}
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
