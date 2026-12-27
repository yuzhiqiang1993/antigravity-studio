package overview

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

// 仅轮播本页实际观察到的请求。启动时读到的历史记录不会重新进入调度条。
func (d *dashboard) ticker() {
	ctx := ui.Current()
	hidden := ctx.WindowHidden()
	mountedAt := ctx.Now().UnixMilli()
	collapsed, hover := ui.NewSignal(false), ui.NewSignal(false)
	current, waiting := ui.NewSignal(record{}), ui.NewSignal(0)
	var queue []string
	var cancel func()
	var advance func()
	schedule := func(delay time.Duration) {
		if cancel != nil {
			cancel()
		}
		cancel = ctx.After(delay, func() { cancel = nil; advance() })
	}
	advance = func() {
		if hidden.Peek() || hover.Peek() || collapsed.Peek() {
			return
		}
		rows := d.feed.Peek()
		if current.Peek().live && len(queue) > 0 {
			queue = append(queue, current.Peek().id)
		}
		for len(queue) > 0 {
			id := queue[0]
			queue = queue[1:]
			if i := slices.IndexFunc(rows, func(r record) bool { return r.id == id }); i >= 0 {
				current.Set(rows[i])
				waiting.Set(len(queue))
				if len(queue) > 0 {
					schedule(1450 * time.Millisecond)
				} else if !rows[i].live {
					schedule(2400 * time.Millisecond)
				}
				return
			}
		}
		waiting.Set(0)
		if !current.Peek().live {
			current.Set(record{})
		}
	}
	ui.WatchFunc(d.feed.Get, func(rows, prev []record) {
		showing := current.Peek()
		old := make(map[string]bool, len(prev))
		for _, r := range prev {
			old[r.id] = true
		}
		found := false
		for i := len(rows) - 1; i >= 0; i-- {
			r := rows[i]
			if r.id == showing.id {
				found = true
				current.Set(r)
				if showing.live && !r.live {
					schedule(2400 * time.Millisecond)
				}
			} else if !old[r.id] && (r.live || r.at+r.duration >= mountedAt) && !slices.Contains(queue, r.id) {
				queue = append(queue, r.id)
			}
		}
		if len(queue) > 8 {
			queue = queue[len(queue)-8:]
		}
		if !found {
			current.Set(record{})
		}
		waiting.Set(len(queue))
		if current.Peek().id == "" && len(queue) > 0 {
			advance()
		} else if len(queue) > 0 && cancel == nil {
			schedule(1450 * time.Millisecond)
		}
	}, slices.Equal)
	ui.Watch(func() bool { return hidden.Get() || hover.Get() || collapsed.Get() }, func(paused, was bool) {
		if !paused && was && cancel == nil {
			if current.Peek().id == "" {
				advance()
			} else if waiting.Peek() > 0 || !current.Peek().live {
				schedule(1450 * time.Millisecond)
			}
		}
	})
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	d.tickerBar(current, waiting, collapsed, hover)
}

func (d *dashboard) tickerBar(current *ui.Signal[record], waiting *ui.Signal[int], collapsed, hover *ui.Signal[bool]) {
	ui.Show(collapsed, func() {
		ui.Row().Style(s.Justify(s.End), s.Padding(0, 24)).Children(func() {
			ui.ButtonBase().Style(button, s.Height(24), s.Radius(6, 6, 0, 0)).OnClick(func() { collapsed.Set(false) }).Children(func() { ui.Text(d.T("topologyTickerExpand")); kit.Icon("chevron-down", 12).Style(s.Rotate(180)) })
		})
	}, func() {
		bar := ui.Row()
		size := bar.Size()
		compact := ui.NewMemo(func() bool { w := size.Get().Width; return w > 0 && w < 900 })
		bar.Style(s.Height(66), s.When(compact, s.Height(94)), s.Gap(8), s.Padding(0, 24), s.Align(s.Center), s.BorderWidth(1, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.6)), s.Overflow(s.Clip),
			s.Background(func() s.Color {
				if ui.Current().Theme().Dark {
					return kit.Colors().Card.Alpha(.85)
				}
				return kit.Colors().Low.Alpha(.5)
			}),
			s.Enter(s.Opacity(0), s.Collapse(true)), s.Exit(s.Opacity(0), s.Collapse(true)), transition(300, fastOutSlowIn)).OnHover(hover.Set).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.FontSize(12)).Children(func() {
				// 同请求的速率与统计更新只替换内容，不重复播放入场。
				ui.DynamicOn(func() string { return current.Get().id }, func(id string) {
					if id == "" {
						d.tickerIdle()
						return
					}
					ui.DynamicOn(compact.Get, func(small bool) {
						lines := 2
						if small {
							lines = 3
						}
						for i := range lines {
							ui.Row().Style(tickerMotion(i), s.Height(22), s.Gap(8)).Children(func() {
								ui.Dynamic(func() {
									r := current.Get()
									if r.id != id {
										return
									}
									if i == 0 {
										d.tickerHeading(r, waiting.Get(), small)
									} else if i == 1 {
										d.tickerRoute(r, small)
									} else {
										d.tickerUsage(r, true)
									}
								})
							})
						}
					})
				})
			})
			ui.ButtonBase().Label(d.T("topologyTickerCollapse")).Tooltip(d.T("topologyTickerCollapse")).Style(s.Width(28), s.Height(28), s.Radius(8), s.TextColor(s.Palette.TextMuted), feedback, s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text))).OnClick(func() { collapsed.Set(true); hover.Set(false) }).Children(func() { kit.Icon("chevron-down", 14) })
		})
	})
}

var power2In = ui.CubicBezier(.55, .085, .68, .53)

func tickerMotion(index int) s.Attr {
	return s.Dynamic(func() s.Attr {
		if ui.Current().Preferences().ReduceMotion {
			return s.Attr{}
		}
		return s.Of(s.Enter(s.Y(6), s.Opacity(0)), s.Exit(s.Y(-5), s.Opacity(0)), ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 300 * time.Millisecond, Delay: time.Duration(100+index*45) * time.Millisecond, Ease: power3},
			ExitDuration: 160 * time.Millisecond, ExitDelay: -1, ExitEase: power2In}))
	})
}

func (d *dashboard) tickerIdle() {
	ui.Row().Style(tickerMotion(0), s.Gap(10)).Children(func() {
		kit.Icon("git-branch", 14).Style(s.TextColor(kit.TitleColor))
		ui.Text(d.T("topologyTickerLatestDispatch")).Style(s.FontWeight(s.Bold))
		ui.Dynamic(func() {
			key, color := "topologyTickerGatewayReady", s.Palette.Success
			if d.hub.Get().port == 0 {
				key, color = "topologyTickerLoading", s.Palette.TextMuted
			} else if !d.hub.Get().running {
				key, color = "topologyTickerStopped", s.Palette.TextMuted
			}
			dot(color, 8)
			ui.Text(d.T(key)).Style(s.TextColor(secondary), s.FontSize(12.5), s.SingleLine(true))
		})
	})
}

func (d *dashboard) tickerHeading(r record, n int, small bool) {
	key := "topologyTickerLatestDispatch"
	if !r.official {
		key = "topologyTickerLatestCall"
	}
	kit.Icon("git-branch", 14).Style(s.TextColor(kit.TitleColor))
	ui.Text(d.T(key)).Style(s.FontWeight(s.Bold), s.SingleLine(true))
	name := d.client(r)
	if small && r.host != "" {
		name = d.hostShortName(r.host)
	}
	if r.subagent {
		name += d.T("topologyTickerSubagentSuffix")
	}
	label := d.display(cmp.Or(r.model, d.T("modelsUnknownName")))
	ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Tooltip(d.T("topologyTickerSessionFrom") + name + " · " + label).Children(func() {
		if !small {
			ui.Text(d.T("topologyTickerSessionFrom")).Style(s.TextColor(secondary), s.SingleLine(true))
		}
		ui.Text(name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
		ui.Text("·").Style(s.TextColor(secondary))
		ui.Text(label).Style(mono, s.FontWeight(s.Bold), s.SingleLine(true), s.TextColor(kit.TitleColor))
	})
	if n > 0 {
		ui.Text(d.T("topologyTickerQueued")+" "+count(n)).Style(s.TextColor(secondary), s.SingleLine(true)).Tooltip(d.T("topologyTickerQueueHint", "count", count(n)))
	}
	ui.ButtonBase().Style(badge(r.color()), s.Height(22), s.Gap(6), s.FontSize(12), s.Padding(0, 8), s.Radius(6), s.MaxWidth(s.Percent(26)), feedback, s.Hover(s.Background(r.color().Alpha(.16)))).
		Tooltip(d.T("dispatchTableClickDetailHint")).OnClick(func() { d.inspect.Set(&r) }).Children(func() {
		statusDot(r, false)
		ui.Text(d.status(r)).Style(s.SingleLine(true), s.FontWeight(s.Bold))
	})
	ui.Row().Style(s.Gap(4), s.TextColor(secondary)).Children(func() { kit.Icon("clock", 12); ui.Text(r.clock()).Style(mono, s.FontWeight(s.Semibold)) })
}

func (d *dashboard) tickerRoute(r record, small bool) {
	strategy := d.route(r)
	if r.official {
		if !small {
			ui.Text(d.T("topologyTickerRoute")).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		}
	} else {
		strategy = d.T("topologyTickerThirdPartyService")
	}
	msg := d.decision(r)
	if r.issue != "" {
		msg = d.T(r.issue)
	}
	ui.Text(strategy).Style(line, s.FontSize(12), s.MaxWidth(s.Percent(22)), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6), s.Padding(2, 8), s.FontWeight(s.Semibold), s.Background(s.Palette.SurfaceHover.Alpha(.55))).Tooltip(strategy + "\n" + msg)
	if modelName := cmp.Or(r.response, r.upstream); modelName != "" {
		key := "modelsRouteSent"
		if r.response != "" {
			key = "modelsRouteResponse"
		}
		label := d.T(key) + " " + d.display(modelName)
		if small {
			label = d.display(modelName)
		}
		ui.Text(label).Style(mono, s.SingleLine(true), s.MaxWidth(s.Percent(24)), s.Padding(2, 8), s.BorderWidth(1), s.Radius(6), s.BorderColor(s.Palette.Border), s.TextColor(secondary)).Tooltip(label)
	}
	ui.Text(msg).Style(s.Grow(1), s.MinWidth(0), s.TextColor(secondary), s.SingleLine(true)).Tooltip(msg)
	if !small {
		d.tickerUsage(r, false)
	}
}

func (d *dashboard) tickerUsage(r record, small bool) {
	ui.Row().Style(mono, s.Gap(10), s.MaxWidth(s.Percent(55)), s.When(small, s.MaxWidth(s.Fill)), s.MinWidth(0), s.FontWeight(s.Semibold)).Children(func() {
		key := "topologyTickerDuration"
		if r.live {
			key = "topologyTickerElapsed"
		}
		metric := func(k, val string) { text := d.T(k) + " " + val; ui.Text(text).Style(s.SingleLine(true)).Tooltip(text) }
		metric(key, shortTime(r.duration))
		if r.ttft > 0 {
			metric("activityMetricFirstToken", shortTime(r.ttft))
		}
		if r.rate != "" {
			text := d.T("topologyTickerTokenRate", "rate", roundedRate(r.rate))
			ui.Text(text).Style(s.TextColor(kit.TitleColor), s.SingleLine(true)).Tooltip(r.rate)
		}
		if r.context > 0 {
			metric("trayDispatchContextShort", tokens(r.context))
		}
		if r.input > 0 {
			metric("topologyTickerInput", tokens(int64(r.input)))
		}
		if r.output > 0 {
			metric("topologyTickerOutput", tokens(int64(r.output)))
		}
		if r.cache() != "—" {
			metric("topologyTickerCache", r.cache())
		}
	})
}

func shortTime(ms int64) string {
	if ms < 0 {
		return "—"
	}
	if ms < 1000 {
		return fmt.Sprintf("%dms", ms)
	}
	return strings.ReplaceAll(elapsed(ms), " ", "")
}

func roundedRate(raw string) string {
	v, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimPrefix(raw, "≈"), " t/s"), 64)
	if err != nil {
		return raw
	}
	prefix := ""
	if strings.HasPrefix(raw, "≈") {
		prefix = "≈"
	}
	return prefix + fmt.Sprintf("%.0f", math.Round(v))
}

var gentleEase = ui.CubicBezier(.42, 0, .58, 1)

func statusDot(r record, ring bool) {
	size := 6
	if ring {
		size = 12
	}
	dot := ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true))
	var playing func() bool
	if r.live {
		playing = kit.WatchMotion(dot)
	}
	dot.Draw(func(p *ui.Painter, b ui.Rect) {
		x, y := b.X+b.W/2, b.Y+b.H/2
		c := r.color()
		a := float32(1)
		radius := float32(3)
		if ring {
			radius = 4.5
		}
		if r.live {
			if ring {
				p.Fill(circle(x, y, 7), c.Alpha(.12), 7)
			}
			if playing() && !p.ReduceMotion() {
				ms := p.Now().UnixMilli()
				q := 2 * cycle(ms, 2200)
				if q > 1 {
					q = 2 - q
				}
				a = 1 - .55*gentleEase(q)
				if ring {
					t := power2(min(1, cycle(ms, 1800)/.75))
					rad := 6 * (.78 + .87*t)
					p.Fill(circle(x, y, rad), c.Alpha(.7*(1-t)), rad)
				}
				p.AnimationFrameRate(30)
			}
		}
		p.Fill(circle(x, y, radius), c.Alpha(a), radius)
	})
}
