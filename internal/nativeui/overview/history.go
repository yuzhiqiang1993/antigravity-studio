package overview

import (
	"cmp"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type listView struct {
	mode        string
	group, full bool
	tier        int
}

func widthTier(width float32, group bool) int {
	breaks := [...]float32{900, 1120, 1340, 1560}
	if group {
		width -= 36
		breaks = [...]float32{820, 1020, 1280, 1520}
	}
	for i, w := range breaks {
		if width < w {
			return i
		}
	}
	return 4
}

// 保留已挂载的组与行。只给顶部新到的小批量记录做错峰动效，补全速率不应造成整组闪烁。
func (d *dashboard) history(groups *ui.Memo[[]cluster], v listView) {
	body := ui.Column().Style(s.Width(s.Fill), s.When(v.group, s.Padding(10, 16), s.Gap(10)), s.Enter(s.Opacity(.78)), transition(160, power2))
	fade := ui.NewAnimated(1, ui.Animation{Duration: 180 * time.Millisecond, Ease: power2})
	body.Style(ui.LiveOpacity(fade))
	var enter []string
	initialized := false
	ui.WatchFunc(func() []string {
		var ids []string
		for _, g := range groups.Get() {
			for _, row := range g.rows {
				ids = append(ids, row.id)
			}
		}
		return ids
	}, func(ids, old []string) {
		enter = nil
		if !initialized {
			initialized = true
			return
		}
		if len(old) == 0 {
			if len(ids) > 0 {
				fade.Jump(.68)
				fade.Set(1)
			}
			return
		}
		for i, id := range ids {
			if !slices.Contains(old, id) {
				if i >= 4 {
					enter = nil
					return
				}
				enter = append(enter, id)
			}
		}
	}, slices.Equal)
	motion := func(id string) s.Attr {
		i := slices.Index(enter, id)
		if i < 0 {
			return s.Attr{}
		}
		return s.Of(ui.LiveOpacity(enterValue(.2, 1, 180, i*20)), ui.LivePose(ui.AnimatedPose{Y: enterValue(-4, 0, 180, i*20)}))
	}
	body.Children(func() {
		ui.Show(func() bool { return len(groups.Get()) == 0 && !d.logsFailed.Get() }, func() {
			key := "dispatchTableEmpty"
			if v.mode == "errors" {
				key = "dispatchTableNoErrors"
			}
			ui.Text(d.T(key)).Style(s.Padding(24, 12), s.TextAlign(s.Center), s.TextColor(s.Palette.TextMuted), s.FontSize(12))
		})
		if !v.group {
			rows := ui.NewMemoFunc(func() []record {
				var rows []record
				for _, g := range groups.Get() {
					rows = append(rows, g.rows...)
				}
				return rows
			}, slices.Equal)
			d.historyRows(rows, v, motion)
			return
		}
		ui.ForStore(groups, func(g cluster) string { return g.key }, func(g *ui.Store[cluster]) {
			d.historyGroup(g, v, motion)
		})
	})
}

func (d *dashboard) historyGroup(g *ui.Store[cluster], v listView, motion func(string) s.Attr) {
	fold, more := ui.NewSignal(false), ui.NewSignal(false)
	rows := ui.NewMemoFunc(func() []record { return g.Get().rows }, slices.Equal)
	countRows := ui.NewMemo(func() int { return len(rows.Get()) })
	pending := func() bool { return slices.ContainsFunc(rows.Get(), func(r record) bool { return r.live }) }
	ui.Column().Style(node, s.Overflow(s.Clip), s.Width(s.Fill), s.Background(func() s.Color { return kit.Colors().Surface }), s.BorderColor(func() s.Color {
		c := kit.Colors()
		if pending() {
			return c.Border.Mix(ui.Current().Theme().Accent, .40)
		}
		return c.Border.Alpha(.65)
	}), transition(150, fastOutSlowIn)).Children(func() {
		d.groupHeading(rows, countRows, fold)
		ui.Show(func() bool { return !fold.Get() || countRows.Get() <= 1 }, func() {
			const limit = 5
			mustExpand := func() bool {
				return len(rows.Get()) > limit && slices.ContainsFunc(rows.Get()[limit:], func(r record) bool { return r.live })
			}
			visible := ui.NewMemoFunc(func() []record {
				all := rows.Get()
				if len(all) > limit && !more.Get() && !mustExpand() {
					return all[:limit]
				}
				return all
			}, slices.Equal)
			d.historyRows(visible, v, motion)
			ui.Show(func() bool { return countRows.Get() > limit && !mustExpand() }, func() {
				ui.ButtonBase().Style(s.Gap(6), s.Padding(8), s.FontSize(12.5), s.TextColor(secondary), s.Hover(s.Background(s.Palette.SurfaceHover)), feedback).OnClick(func() { more.Set(!more.Peek()) }).Children(func() {
					kit.Icon("chevron-down", 12).Style(s.When(more, s.Rotate(180)), transition(150, fastOutSlowIn))
					ui.Text(func() string {
						if more.Get() {
							return d.T("activityClusterCollapse", "count", count(limit))
						}
						return d.T("activityClusterExpand", "count", count(countRows.Get()-limit))
					})
				})
			})
		})
	})
}

var tableHead = s.Of(s.BorderWidth(0, 0, 1), s.BorderColor(s.Palette.Border.Alpha(.45)), s.Background(func() s.Color { c := kit.Colors(); return c.Surface.Mix(c.Variant, .34) }), s.FontWeight(s.Semibold))

func (d *dashboard) groupHeading(rows *ui.Memo[[]record], total *ui.Memo[int], fold *ui.Signal[bool]) {
	type heading struct {
		host, client, title string
		sub                 bool
	}
	id := ui.NewMemo(func() heading {
		items := rows.Get()
		r := items[0]
		for _, one := range items {
			if !one.subagent && !model.IsComposerAuxiliaryAction(one.kind) {
				r = one
				if !one.live {
					break
				}
			}
		}
		if r.title == "" {
			for _, one := range items {
				if one.title != "" {
					r.title = one.title
					break
				}
			}
		}
		return heading{r.host, d.client(r), d.title(r), r.subagent}
	})
	ui.DynamicOn(func() bool { return total.Get() > 1 }, func(multiple bool) {
		var row ui.Element
		if multiple {
			row = ui.ButtonBase().Label(func() string { return id.Get().title }).OnClick(func() { fold.Set(!fold.Peek()) }).Style(s.Hover(s.Background(s.Palette.SurfaceHover)), transition(150, fastOutSlowIn))
		} else {
			row = ui.Row()
		}
		row.Style(tableHead, s.Height(40), s.Padding(0, 14), s.Gap(7), s.Justify(s.Start), s.FontSize(12.5), s.TextColor(secondary)).Children(func() {
			ui.DynamicOn(func() string { return id.Get().host }, func(host string) {
				switch host {
				case model.HostTypeExtension:
					kit.Icon("braces", 13)
				case model.HostTypeIDE:
					kit.Icon("code-xml", 13)
				default:
					hostIcon(host, 13)
				}
			})
			ui.Text(func() string { return id.Get().client }).Style(s.SingleLine(true))
			ui.Text("·").Style(s.TextColor(s.Palette.TextMuted))
			kit.Icon("message-square", 13).Style(s.TextColor(kit.TitleColor))
			title := func() string { return id.Get().title }
			ui.Text(title).Style(strong, s.Grow(1), s.FontSize(13.5), s.TextColor(s.Palette.Text)).Tooltip(title)
			ui.Show(func() bool { return id.Get().sub }, func() { ui.Text(d.T("topologySubagentBadge")).Style(badge(s.Palette.Accent)) })
			if multiple {
				ui.Row().Style(badge(s.Palette.Accent), s.Radius(12), s.FontSize(12)).Children(func() {
					ui.Text(func() string { return d.T("activityClusterCount", "count", count(total.Get())) })
					kit.Icon("chevron-down", 12).Style(s.When(fold, s.Rotate(-90)), transition(150, fastOutSlowIn))
				})
			}
		})
	})
}

type tableLayout struct {
	listView
	target                string
	wideAction, hasStatus bool
	carrier               int
}

func (d *dashboard) historyRows(rows *ui.Memo[[]record], v listView, motion func(string) s.Attr) {
	layout := ui.NewMemo(func() tableLayout {
		official, byok, sub, status := false, false, false, false
		var email, provider float32
		for _, r := range rows.Get() {
			official = official || r.official
			byok = byok || !r.official
			sub = sub || r.subagent
			status = status || r.retries > 0 || !r.live && r.code != 200
			var width float32
			for _, c := range d.target(r) {
				if c > 127 {
					width += 1.7
				} else {
					width++
				}
			}
			if r.official {
				email = max(email, width+5)
			} else {
				provider = max(provider, width)
			}
		}
		key := "activityColAccount"
		if byok {
			key = "activityColProvider"
			if official {
				key = "activityColRouteTarget"
				provider += 6
			}
		}
		carrier := 1
		if width := max(email, provider); width <= 12.5 {
			carrier = 0
		} else if width > 22 {
			carrier = 2
		}
		return tableLayout{v, key, sub, status, carrier}
	})
	if !v.full && v.tier > 0 {
		ui.Show(func() bool { return len(rows.Get()) > 0 }, func() { ui.DynamicOn(layout.Get, func(l tableLayout) { d.compactRow(l, nil) }) })
	}
	ui.ForStore(rows, func(r record) string { return r.id }, func(item *ui.Store[record]) {
		button := ui.ButtonBase().Label(func() string {
			r := item.Get()
			return d.T("activityDetailTitle") + "  " + r.clock() + "  " + d.status(r)
		}).Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.BorderWidth(1, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.42)), motion(item.Peek().id),
			s.When(func() bool { return item.Get().live }, s.Background(s.Palette.Accent.Alpha(.055))), s.Hover(s.Background(s.Palette.Accent.Alpha(.10))), s.Pressed(s.Background(s.Palette.Accent.Alpha(.16))), transition(150, fastOutSlowIn))
		button.Tooltip(d.T("dispatchTableClickDetailHint")).OnClick(func() { r := item.Peek(); d.inspect.Set(&r) }).Children(func() {
			ui.Dynamic(func() {
				r, l := item.Get(), layout.Get()
				if v.full || v.tier == 0 {
					d.detailRow(r, l)
					return
				}
				d.compactRow(l, &r)
			})
		})
		if v.group {
			button.Draw(func(p *ui.Painter, b ui.Rect) {
				list := rows.Peek()
				r := item.Peek()
				if len(list) < 2 {
					return
				}
				start, end := b.Y, b.Y+b.H
				if list[0].id == r.id {
					start += 23
				}
				if list[len(list)-1].id == r.id {
					end = b.Y + 23
				}
				p.Line(b.X+20, start, b.X+20, end, 1, s.Palette.Border)
			})
		}
	})
}

func (l tableLayout) widths() ([7]int, int) {
	index := max(0, l.tier-1)
	w := [4][7]int{{76, 102, 48, 54, 64, 46, 56}, {80, 108, 58, 64, 74, 54, 64}, {84, 114, 64, 70, 80, 58, 68}, {88, 120, 70, 76, 88, 62, 72}}[index]
	gap := [4]int{8, 12, 14, 16}[index]
	if l.hasStatus {
		w[1] = [4]int{120, 128, 136, 142}[index]
	}
	if l.wideAction && l.group {
		w[1] = [4]int{156, 166, 174, 182}[index]
	}
	if !l.group {
		w[0] -= 14
		gap = min(gap, 10)
		if l.wideAction && !l.hasStatus {
			w[1] = max(w[1], 120)
		}
	}
	return w, gap
}

func (l tableLayout) routeColumns() (s.Attr, s.Attr) {
	i := l.tier - 1
	if l.carrier == 0 {
		return s.Grow(1), s.Width([4]int{108, 118, 128, 144}[i])
	}
	if l.carrier == 1 {
		if i >= 2 {
			return s.Grow(1), s.Width([2]int{210, 232}[i-2])
		}
		if l.group {
			return s.Grow([2]float32{1.22, 1.32}[i]), s.Grow([2]float32{.85, .86}[i])
		}
		return s.Grow([2]float32{.96, 1}[i]), s.Grow([2]float32{.9, .92}[i])
	}
	if !l.group {
		return s.Grow([4]float32{.92, .96, 1, 1.05}[i]), s.Grow([4]float32{1.05, 1.12, 1.12, 1.18}[i])
	}
	return s.Grow([4]float32{1, 1.08, 1.12, 1.16}[i]), s.Grow([4]float32{1.08, 1.08, 1.18, 1.2}[i])
}

func (d *dashboard) compactRow(l tableLayout, r *record) {
	w, gap := l.widths()
	modelCol, ownerCol := l.routeColumns()
	pad := 14
	if !l.group {
		pad = 16
	}
	bar := ui.Row().Style(s.Gap(gap), s.Padding(0, float32(pad)), s.MinHeight(46), s.Width(s.Fill))
	if r == nil {
		bar.Style(tableHead, s.MinHeight(29), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	}
	bar.Children(func() {
		if r == nil {
			label := func(key string) ui.Element {
				return ui.Text(d.T(key)).Style(s.SingleLine(true), s.MinWidth(0)).Tooltip(d.T(key))
			}
			label("activityColTime").Style(s.Width(w[0]))
			label("activityColAction").Style(s.Width(w[1]))
			if !l.group {
				label("activityColSession").Style(s.Grow(1.22))
			}
			label("activityColModel").Style(modelCol)
			label(l.target).Style(ownerCol)
			for i, key := range []string{"activityColTtft", "activityColDuration", "activityColRate", "activityColCache", "activityColContext"} {
				label(key).Style(s.Width(w[i+2]), s.TextAlign(s.End))
			}
			return
		}
		d.timeCell(*r, w[0], l.group)
		d.actionCell(*r, w[1])
		if !l.group {
			label := d.client(*r) + " · " + d.title(*r)
			ui.Text(label).Style(muted, s.Grow(1.22)).Tooltip(label)
		}
		d.modelCell(*r, modelCol)
		d.ownerCell(*r, ownerCol)
		d.metricCells(*r, w[2:])
	})
}

func (d *dashboard) timeCell(r record, w int, group bool) {
	ui.Row().Style(s.Width(w), s.Gap(5), s.NoShrink(true)).Children(func() {
		if group {
			statusDot(r, true)
		}
		ui.Text(r.clock()).Style(mono, s.FontSize(12.5), s.FontWeight(s.Semibold), s.SingleLine(true), s.When(r.live, s.TextColor(s.Palette.Accent))).Tooltip(r.clock())
	})
}

func (d *dashboard) actionCell(r record, w int) {
	ui.Row().Style(s.Width(w), s.Gap(6), s.MinWidth(0)).Children(func() {
		text := d.status(r)
		ui.Row().Style(badge(r.color()), s.Height(22), s.FontSize(12), s.MaxWidth(s.Fill), s.MinWidth(0)).Tooltip(text).Children(func() {
			switch {
			case r.failed:
				kit.Icon("circle-alert", 12)
			case r.subagent:
				kit.Icon("bot", 12)
			case r.status == "topologyTickerCancelled":
				kit.Icon("ban", 12)
			case r.kind == "retrying":
				kit.Icon("refresh-cw", 12)
			case !r.live:
				kit.Icon("circle-check", 12)
			default:
				kit.Icon("message-square", 12)
			}
			ui.Text(text).Style(s.SingleLine(true))
		})
		if r.live {
			statusDot(r, false)
		}
		if r.subagent {
			ui.Text(d.T("topologySubagentBadge")).Style(badge(s.Palette.Accent), s.SingleLine(true))
		}
	})
}

func (d *dashboard) modelCell(r record, width s.Attr) {
	name := d.display(cmp.Or(r.model, d.T("modelsUnknownName")))
	ui.Text(name).Style(strong, mono, width, s.TextColor(kit.TitleColor)).Tooltip(name)
}

func (d *dashboard) ownerCell(r record, width s.Attr) {
	ui.Row().Style(width, s.MinWidth(0), s.Gap(6)).Children(func() {
		text := d.target(r)
		ui.Text(text).Style(line, s.SingleLine(true), s.When(r.official, s.TextColor(success)), s.When(!r.official, s.FontWeight(s.Semibold))).Tooltip(text)
		if r.official {
			d.tierBadge(r.account)
		}
	})
}

func (d *dashboard) metricCells(r record, widths []int) {
	first, speed, context := "—", "—", "—"
	if r.ttft > 0 {
		first = shortTime(r.ttft)
	}
	if r.rate != "" {
		speed = roundedRate(r.rate) + "t/s"
	}
	if r.context > 0 {
		context = tokens(r.context)
	}
	for i, val := range []string{first, shortTime(r.duration), speed, r.cache(), context} {
		text := ui.Text(val).Style(line, mono, s.Width(widths[i]), s.TextAlign(s.End), s.FontWeight(s.Semibold)).Tooltip(val)
		if val == "—" {
			text.Style(s.TextColor(s.Palette.TextMuted))
			continue
		}
		switch i {
		case 0:
			text.Style(s.TextColor(success))
		case 1:
			text.Style(s.TextColor(kit.TitleColor))
		case 2:
			text.Tooltip(r.rate)
		case 3, 4:
			text.Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(secondary))
		}
	}
}

func (d *dashboard) detailRow(r record, l tableLayout) {
	ui.Column().Style(s.Padding(10, 14), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Gap(8)).Children(func() {
			d.timeCell(r, 84, l.group)
			d.actionCell(r, 128)
			if !l.group {
				title := d.client(r) + " · " + d.title(r)
				ui.Text(title).Style(strong, s.Grow(1)).Tooltip(title)
			} else {
				d.modelCell(r, s.Grow(1))
			}
			if l.tier > 0 {
				d.metricCells(r, []int{70, 70, 82, 58, 68})
			}
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			if !l.group {
				d.modelCell(r, s.Grow(1))
			}
			if l.full && r.official {
				ui.Text(d.route(r)).Style(badge(s.Palette.TextMuted), s.MaxWidth(s.Percent(30)), s.SingleLine(true))
			}
			d.ownerCell(r, s.Grow(1))
			if r.retries > 0 {
				ui.Text(d.T("activityRetryBadge", "count", count(r.retries))).Style(badge(s.Palette.Warning))
			}
			if l.full && r.input >= 0 {
				ui.Text(d.T("topologyTickerInput") + " " + tokens(int64(r.input))).Style(muted)
			}
			if l.full && r.output >= 0 {
				ui.Text(d.T("topologyTickerOutput") + " " + tokens(int64(r.output))).Style(muted)
			}
		})
		if l.tier == 0 {
			ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() { d.metricCells(r, []int{62, 62, 72, 54, 58}) })
		}
		if l.full && (r.official || r.issue != "") {
			msg := d.decision(r)
			if r.issue != "" {
				msg = d.T(r.issue)
			}
			ui.Text(msg).Style(muted).Tooltip(msg)
		}
	})
}
