package overview

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

type facet struct {
	key, label string
	n          int
}

type cluster struct {
	key  string
	rows []record
}

func (d *dashboard) facetKey(r record) string {
	if r.official {
		if r.direct() {
			return "direct"
		}
		if r.strategy == "" {
			return ""
		}
		return "route:" + r.strategy
	}
	if d.Private {
		return "provider"
	}
	return "provider:" + r.provider
}

func (d *dashboard) facets(rows []record) []facet {
	all := []facet{{"all", d.T("dispatchTableFilterAll"), len(rows)}}
	issues := facet{"errors", d.T("dispatchTableFilterErrors"), 0}
	for _, r := range rows {
		if r.failed {
			issues.n++
		}
		key := d.facetKey(r)
		if key == "" {
			continue
		}
		i := slices.IndexFunc(all, func(f facet) bool { return f.key == key })
		if i >= 0 {
			all[i].n++
		} else {
			all = append(all, facet{key, d.route(r), 1})
		}
	}
	return append(all, issues)
}

func (d *dashboard) clusters(rows []record, mode string, group bool) []cluster {
	buckets := make(map[string]int)
	var out []cluster
	for _, r := range rows {
		if mode != "all" && !(mode == "errors" && r.failed) && d.facetKey(r) != mode {
			continue
		}
		key := "request:" + r.id
		if group && r.session != "" {
			root, _, _ := strings.Cut(cmp.Or(r.parent, r.session), "::")
			key = "session:" + root + "::" + cmp.Or(r.host, r.source)
		}
		if i, ok := buckets[key]; ok {
			out[i].rows = append(out[i].rows, r)
			continue
		}
		buckets[key] = len(out)
		out = append(out, cluster{key, []record{r}})
	}
	return out
}

func (d *dashboard) dispatches(size ui.Reader[ui.Size]) {
	open, full, group := ui.NewSignal(true), ui.NewSignal(d.Prefs.Density == "detailed"), ui.NewSignal(d.Prefs.OverviewListMode != "timeline")
	mode := ui.NewSignal("all")
	rows := ui.NewMemoFunc(func() []record {
		var recent []record
		for _, r := range d.feed.Get() {
			if r.kind == "agent_monitoring" || r.kind == "agent_review" {
				continue
			}
			recent = append(recent, r)
			if len(recent) == recentLimit {
				break
			}
		}
		return recent
	}, slices.Equal)
	filters := ui.NewMemoFunc(func() []facet { return d.facets(rows.Get()) }, slices.Equal)
	active := ui.NewMemo(func() string {
		key := mode.Get()
		if slices.ContainsFunc(filters.Get(), func(f facet) bool { return f.key == key }) {
			return key
		}
		return "all"
	})
	ui.Column().Style(s.BorderWidth(1, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.7)), s.Background(func() s.Color { return kit.Colors().Surface.Alpha(.96) })).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.GapX(10), s.GapY(8), s.Wrap(true), s.Padding(10, 16), s.When(open, s.BorderWidth(0, 0, 1), s.BorderColor(s.Palette.Border.Alpha(.7)))).Children(func() {
			ui.Text(d.T("dispatchTableTitle")).Style(strong, s.FontWeight(s.Bold), s.LetterSpacing(-.26))
			d.filterButtons(filters, active, size, func(k string) { mode.Set(k); open.Set(true) })
			kit.Spacer()
			d.viewActions(full, group, open)
		})
		ui.Show(d.logsFailed, func() { d.failure(func() { d.loadLogs(true) }) })
		ui.Show(open, func() {
			ui.Column().Style(reveal(250)).Children(func() {
				ui.DynamicOn(func() listView {
					return listView{active.Get(), group.Get(), full.Get(), widthTier(size.Get().Width, group.Get())}
				}, func(v listView) {
					groups := ui.NewMemoFunc(func() []cluster { return d.clusters(rows.Get(), v.mode, v.group) }, nil)
					d.history(groups, v)
				})
			})
		})
	})
}

func (d *dashboard) viewActions(full, group, open *ui.Signal[bool]) {
	ui.Row().Style(s.Gap(8), s.Wrap(true), s.MaxWidth(s.Fill)).Children(func() {
		label := func() string {
			density, layout := "activityDensityCompact", "activityModeCluster"
			if full.Get() {
				density = "activityDensityDetailed"
			}
			if !group.Get() {
				layout = "activityModeTimeline"
			}
			return d.T("activityViewLabel") + d.T(density) + " · " + d.T(layout)
		}
		selectMode := func(state *ui.Signal[bool], value bool) func() {
			return func() { state.Set(value); d.SaveListMode(full.Peek(), !group.Peek(), true) }
		}
		style := s.Of(button, s.Radius(12), s.Height(32), s.Gap(5), s.Background(func() s.Color { return kit.Colors().Surface }))
		ui.ButtonBase().Style(style).Label(label).Menu(func(m *ui.Menu) {
			m.Item(d.T("activityDensityCompact")).Checked(!full.Peek()).OnClick(selectMode(full, false))
			m.Item(d.T("activityDensityDetailed")).Checked(full.Peek()).OnClick(selectMode(full, true))
			m.Separator()
			m.Item(d.T("activityModeCluster")).Checked(group.Peek()).OnClick(selectMode(group, true))
			m.Item(d.T("activityModeTimeline")).Checked(!group.Peek()).OnClick(selectMode(group, false))
		}).Children(func() {
			kit.Icon("sliders-horizontal", 13)
			ui.Text(label).Style(s.SingleLine(true))
			kit.Icon("chevron-down", 12).Style(s.Opacity(.72))
		})
		separator(16)
		ui.ButtonBase().Style(style, s.TextColor(kit.TitleColor)).OnClick(func() { d.Navigate("activity") }).Children(func() { ui.Text(d.T("dispatchTableOpenAll")).Style(s.SingleLine(true)) })
		d.arrow(open, "dispatchTableExpand", "dispatchTableCollapse", 32)
	})
}

func (d *dashboard) filterButtons(filters *ui.Memo[[]facet], active *ui.Memo[string], size ui.Reader[ui.Size], selectKey func(string)) {
	ui.Dynamic(func() {
		list := filters.Get()
		if len(list) == 3 && (active.Peek() == "all" || active.Peek() == "errors") {
			d.filterSegments([]facet{list[0], list[2]}, active, selectKey)
			ui.Row().Style(s.Gap(4), s.Padding(2, 8), s.Background(s.Palette.SurfaceHover.Alpha(.48)), s.Radius(6), s.MaxWidth(180), s.TextColor(s.Palette.TextMuted)).Tooltip(d.T("dispatchTableCurrentStrategy", "strategy", list[1].label)).Children(func() {
				kit.Icon("git-branch", 11)
				ui.Text(list[1].label).Style(s.FontSize(11.5), s.SingleLine(true))
			})
			return
		}
		limit := 6
		if size.Get().Width < 900 {
			limit = 4
		}
		if len(list) <= limit {
			d.filterSegments(list, active, selectKey)
			return
		}
		visible := slices.Clone(list[:limit-2])
		more := slices.Clone(list[limit-2 : len(list)-1])
		if i := slices.IndexFunc(more, func(f facet) bool { return active.Get() == f.key }); i >= 0 {
			visible[len(visible)-1], more[i] = more[i], visible[len(visible)-1]
		}
		d.filterSegments(append(visible, list[len(list)-1]), active, selectKey)
		kit.IconButton("ellipsis", d.T("activityFilterButton"), nil).Menu(func(m *ui.Menu) {
			for _, f := range more {
				m.Item(f.label + "  " + count(f.n)).OnClick(func() { selectKey(f.key) })
			}
		})
	})
}

func (d *dashboard) filterSegments(list []facet, active *ui.Memo[string], selectKey func(string)) {
	labels := make([]string, len(list))
	index := 0
	for i, f := range list {
		labels[i] = f.label
		if f.key == active.Peek() {
			index = i
		}
	}
	choice := ui.NewSignal(index)
	ui.Watch(choice.Get, func(v, prev int) {
		if list[v].key != active.Peek() {
			selectKey(list[v].key)
		}
	})
	bar := kit.Segmented(choice, labels...)
	bar.Style(s.Height(32), s.Padding(4), s.Radius(12), s.Gap(0), s.MaxWidth(s.Fill), s.FontSize(12), s.Background(func() s.Color {
		if ui.Current().Theme().Dark {
			return kit.Colors().Lowest.Alpha(.8)
		}
		return kit.Colors().Variant.Alpha(.85)
	})).Label(d.T("dispatchTableTitle"))
	for i, f := range list {
		tab := bar.Choice(i)
		disabled := f.key == "errors" && f.n == 0
		tab.Style(s.MinHeight(22), s.Padding(0, 10), s.Gap(9), s.Radius(8), s.MaxWidth(144), s.MinWidth(0), s.NoShrink(false), s.FontWeight(s.Medium), s.TextColor(secondary),
			s.Disabled(s.Opacity(.4))).Disabled(func() bool { return disabled && choice.Get() != i })
		if f.key == "errors" && f.n > 0 {
			tab.Style(s.Checked(s.TextColor(s.Palette.Danger)))
		}
		if disabled {
			tab.Tooltip(d.T("dispatchTableNoErrors"))
		} else {
			tab.Tooltip(f.label)
		}
		tab.Children(func() {
			ui.Text(count(f.n)).Style(mono, s.FontSize(10), s.FontWeight(s.Semibold), s.Padding(1, 5), s.Radius(8), s.TextColor(s.Palette.TextMuted), s.Background(s.Palette.Border.Alpha(.18)), transition(150, fastOutSlowIn), s.When(func() bool { return choice.Get() == i }, s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.13))))
			if f.key == "errors" && f.n > 0 {
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.Danger), ui.LivePose(ui.AnimatedPose{Scale: ui.Keyframes([]ui.Keyframe{{Value: 1.25}, {At: 360 * time.Millisecond, Value: 1, Ease: ui.CubicBezier(.34, 1.56, .64, 1)}})}))
			}
		})
	}
}

func (d *dashboard) detailDialog(selected *record, panel ui.Element) {
	title := d.T("activityDetailTitle")
	// 详情打开期间保留最后一次命中的记录，退出最近列表后不会退回在途态。
	current := ui.NewSignal(*selected)
	ui.WatchFunc(d.feed.Get, func(rows, prev []record) {
		for _, r := range rows {
			if r.id == selected.id {
				current.Set(r)
				return
			}
		}
		if current.Peek().live {
			r := current.Peek()
			r.live = false
			r.action = ""
			r.status = "topologyTickerUnknownStatus"
			current.Set(r)
		}
	}, slices.Equal)
	closeDialog := func() { d.inspect.Set(nil) }
	kit.DialogScaffold(panel, kit.DialogSpec{
		Title:         title,
		Icon:          "activity",
		Width:         624,
		CloseLabel:    d.T("commonClose"),
		OnClose:       closeDialog,
		FooterBetween: true,
	}, func() {
		ui.Column().Style(kit.DialogCardStyle).Children(func() {
			ui.DynamicOn(current.Get, d.detailContent)
		})
	}, func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			if selected.session != "" && !d.Private && !sensitive.MatchString(selected.session) {
				kit.DialogOutlineButton(d.T("sessionsCopySessionId"), "copy", func() { d.copyText(selected.session, "sessionsIdCopied") })
			}
			kit.DialogOutlineButton(d.T("dispatchTableOpenAll"), "arrow-up-right", func() { closeDialog(); d.Navigate("activity") })
		})
		kit.DialogOutlineButton(d.T("commonClose"), "", closeDialog).Focus()
	})
}

func (d *dashboard) detailContent(r record) {
	ui.Row().Style(s.Gap(8)).Children(func() {
		ui.Text(d.status(r)).Style(strong, s.TextColor(r.color()))
		if r.code > 0 {
			ui.Badge(fmt.Sprintf("HTTP %d", r.code))
		}
		if r.subagent {
			ui.Badge(d.T("topologySubagentBadge"))
		}
		if r.at > 0 {
			kit.Spacer()
			kit.Muted(time.UnixMilli(r.at).Format("2006-01-02 15:04:05"))
		}
	})
	if r.issue != "" {
		ui.Text(d.T(r.issue)).Style(s.TextColor(s.Palette.Danger))
	}
	d.field("activityDetailClientSource", d.client(r))
	if r.session != "" || r.title != "" {
		d.field("activityDetailSessionTitle", d.title(r))
	}
	d.field("activityColModel", d.display(r.model))
	d.field("activityRequestModelId", d.display(r.requested))
	d.field("activityByokCalls", d.display(r.upstream))
	d.field("activityResponseModelId", d.display(r.response))
	if r.official {
		if r.hostAccount != "" {
			d.field("activityDetailHostAccount", d.account(r.hostAccount))
		}
		d.field("activityDetailRoutedAccount", d.target(r))
		d.field("activityDetailStrategy", d.route(r))
		d.field("activityDetailDecisionReason", d.decision(r))
	} else {
		d.field("activityDetailProvider", d.target(r))
	}
	if r.retries > 0 {
		d.field("activityRetryCount", count(r.retries))
	}
	ui.Divider()
	d.field("activityDetailDuration", elapsed(r.duration))
	if r.ttft > 0 {
		d.field("activityDetailFirstToken", firstTime(r.ttft))
	}
	if r.generation > 0 {
		d.field("activityDetailGenerationDuration", elapsed(r.generation))
	}
	d.field("activityColRate", r.rate)
	if r.context > 0 {
		d.field("activityDetailContextTokens", strconv.FormatInt(r.context, 10))
	}
	if r.total >= 0 {
		d.field("activityDetailTotalTokens", strconv.FormatInt(r.total, 10))
	}
	for _, v := range []struct {
		key string
		n   int
	}{{"activityDetailPromptTokens", r.input}, {"activityDetailCompletionTokens", r.output}, {"activityDetailReasoningTokens", r.reasoning}, {"activityDetailCacheReadTokens", r.read}, {"activityCacheWriteLabel", r.write}} {
		if v.n >= 0 {
			d.field(v.key, count(v.n))
		}
	}
	if c := r.cache(); c != "—" {
		d.field("activityDetailCacheHitRate", c)
	}
}

func (d *dashboard) field(key, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	ui.Row().Style(s.Gap(12), s.Align(s.Start)).Children(func() {
		ui.Text(d.T(key)).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.Width(168))
		ui.Text(value).Style(s.FontSize(13), s.Grow(1), s.MinWidth(0), s.BreakAll(true))
	})
}
