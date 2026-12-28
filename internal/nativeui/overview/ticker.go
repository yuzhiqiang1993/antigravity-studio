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
		ui.Row().Style(s.Justify(s.End), s.Padding(0, 16)).Children(func() {
			ui.ButtonBase().Style(button, s.Height(24), s.Radius(6, 6, 0, 0)).OnClick(func() { collapsed.Set(false) }).Children(func() { ui.Text(d.T("topologyTickerExpand")); kit.Icon("chevron-down", 12).Style(s.Rotate(180)) })
		})
	}, func() {
		bar := ui.Row()
		size := bar.Size()
		compact := ui.NewMemo(func() bool { w := size.Get().Width; return w > 0 && w < 880 })
		bar.Style(s.Height(74), s.When(compact, s.Height(100)), s.Gap(12), s.Padding(0, 16), s.Align(s.Center), s.BorderWidth(1, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.6)), s.Overflow(s.Clip),
			s.Background(func() s.Color {
				if ui.Current().Theme().Dark {
					return kit.Colors().Card.Alpha(.85)
				}
				return kit.Colors().Low.Alpha(.5)
			}),
			s.Enter(s.Opacity(0), s.Collapse(true)), s.Exit(s.Opacity(0), s.Collapse(true)), transition(300, fastOutSlowIn)).OnHover(hover.Set).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.FontSize(12)).Children(func() {
				// 同请求的速率与统计更新只替换内容，不重复播放入场。
				ui.DynamicOn(func() string { return current.Get().id }, func(id string) {
					if id == "" {
						d.tickerIdle()
						return
					}
					ui.DynamicOn(compact.Get, func(small bool) {
						if small {
							d.tickerCompact(current, waiting, id)
							return
						}
						d.tickerWide(current, waiting, id)
					})
				})
			})
			ui.ButtonBase().Label(d.T("topologyTickerCollapse")).Tooltip(d.T("topologyTickerCollapse")).Style(s.Width(32), s.Height(32), s.Radius(8), s.NoShrink(true), s.TextColor(s.Palette.TextMuted), feedback, s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text))).OnClick(func() { collapsed.Set(true); hover.Set(false) }).Children(func() { kit.Icon("chevron-down", 14) })
		})
	})
}

func (d *dashboard) tickerWide(current *ui.Signal[record], waiting *ui.Signal[int], id string) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
		ui.Row().Style(tickerMotion(0), s.Width(s.Fill), s.Height(22), s.Align(s.Center), s.Gap(16)).Children(func() {
			ui.Dynamic(func() {
				if r := current.Get(); r.id == id {
					d.tickerPrimary(r, false)
					d.tickerMeta(r, waiting.Get())
				}
			})
		})
		ui.Row().Style(tickerMotion(1), s.Width(s.Fill), s.Height(21), s.Align(s.Center), s.Gap(16)).Children(func() {
			ui.Dynamic(func() {
				if r := current.Get(); r.id == id {
					d.tickerRoute(r)
					d.tickerUsage(r, false)
				}
			})
		})
	})
}

func (d *dashboard) tickerCompact(current *ui.Signal[record], waiting *ui.Signal[int], id string) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		for i := range 3 {
			h := 21
			if i == 0 {
				h = 22
			}
			ui.Row().Style(tickerMotion(i), s.Width(s.Fill), s.Height(h), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Dynamic(func() {
					r := current.Get()
					if r.id != id {
						return
					}
					switch i {
					case 0:
						d.tickerPrimary(r, true)
						d.tickerMeta(r, waiting.Get())
					case 1:
						d.tickerRoute(r)
					default:
						d.tickerUsage(r, true)
					}
				})
			})
		}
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
	ui.Row().Style(tickerMotion(0), s.Align(s.Center), s.Gap(10)).Children(func() {
		kit.Icon("git-branch", 14).Style(s.TextColor(kit.TitleColor))
		ui.Text(d.T("topologyTickerLatestDispatch")).Style(s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
		ui.Dynamic(func() {
			key, color := "topologyTickerGatewayReady", s.Palette.Success
			if d.hub.Get().port == 0 {
				key, color = "topologyTickerLoading", s.Palette.TextMuted
			} else if !d.hub.Get().running {
				key, color = "topologyTickerStopped", s.Palette.TextMuted
			}
			dot(color, 7)
			ui.Text(d.T(key)).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12.5), s.SingleLine(true))
		})
	})
}

func (d *dashboard) tickerPrimary(r record, small bool) {
	ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
		tone := r.color()
		ui.ButtonBase().Style(badge(tone), s.Height(22), s.Gap(6), s.FontSize(12), s.Padding(0, 8), s.Radius(6), s.NoShrink(true), s.MaxWidth(156), feedback, s.Hover(s.Background(tone.Alpha(.16)))).
			Tooltip(d.T("dispatchTableClickDetailHint")).OnClick(func() { d.inspect.Set(&r) }).Children(func() {
			statusDot(r, false)
			ui.Text(d.status(r)).Style(s.SingleLine(true), s.FontWeight(s.Semibold))
		})
		name := d.client(r)
		if small && r.host != "" {
			name = d.hostShortName(r.host)
		}
		if r.subagent {
			name += d.T("topologyTickerSubagentSuffix")
		}
		modelLabel := d.display(cmp.Or(r.model, d.T("modelsUnknownName")))
		actualRaw := cmp.Or(r.response, r.upstream)
		actualLabel := ""
		actualTip := ""
		if actualRaw != "" && actualRaw != r.model {
			key := "modelsRouteSent"
			if r.response != "" {
				key = "modelsRouteResponse"
			}
			actualLabel = d.display(actualRaw)
			actualTip = " · " + d.T(key) + " " + actualLabel
		}
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6)).Tooltip(name + " · " + modelLabel + actualTip).Children(func() {
			ui.Text(name).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.SingleLine(true), s.NoShrink(true))
			ui.Text("·").Style(s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			ui.Text(modelLabel).Style(mono, s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(kit.TitleColor), s.SingleLine(true), s.MinWidth(0))
			if actualLabel != "" {
				ui.Text("→").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				ui.Text(actualLabel).Style(mono, s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0))
			}
		})
	})
}

func (d *dashboard) tickerMeta(r record, n int) {
	ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(8)).Children(func() {
		if n > 0 {
			ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Tooltip(d.T("topologyTickerQueueHint", "count", count(n))).Children(func() {
				ui.Text(d.T("topologyTickerQueued")).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				ui.Text(count(n)).Style(mono, s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(secondary), s.SingleLine(true))
			})
			ui.Text("·").Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true), s.TextColor(s.Palette.TextMuted)).Children(func() {
			kit.Icon("clock", 12)
			ui.Text(r.clock()).Style(mono, s.FontSize(11.5), s.FontWeight(s.Medium), s.SingleLine(true))
		})
	})
}

func (d *dashboard) tickerRoute(r record) {
	strategy := d.route(r)
	if !r.official {
		strategy = d.T("topologyTickerThirdPartyService")
	}
	msg := d.decision(r)
	isIssue := false
	if r.issue != "" {
		msg = d.T(r.issue)
		isIssue = true
	}
	ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Height(20), s.Padding(0, 7), s.Radius(5), s.Align(s.Center), s.NoShrink(true), s.MaxWidth(160),
			s.Background(func() s.Color {
				if ui.Current().Theme().Dark {
					return kit.Colors().High.Alpha(.78)
				}
				return kit.Colors().Highest.Alpha(.55)
			})).Tooltip(strategy + "\n" + msg).Children(func() {
			ui.Text(strategy).Style(line, s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(secondary))
		})
		msgColor := s.Palette.TextMuted
		if isIssue {
			msgColor = s.Palette.Danger
		}
		ui.Text(msg).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(msgColor), s.SingleLine(true)).Tooltip(msg)
	})
}

func (d *dashboard) tickerUsage(r record, small bool) {
	var extra []string
	if r.input > 0 {
		extra = append(extra, d.T("topologyTickerInput")+" "+kit.FormatTokenWithCompact(d.Lang, int64(r.input)))
	}
	if r.output > 0 {
		extra = append(extra, d.T("topologyTickerOutput")+" "+kit.FormatTokenWithCompact(d.Lang, int64(r.output)))
	}
	ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(12), s.MinWidth(0), s.When(small, s.NoShrink(false), s.Width(s.Fill))).Tooltip(strings.Join(extra, " · ")).Children(func() {
		key := "topologyTickerDuration"
		if r.live {
			key = "topologyTickerElapsed"
		}
		metric := func(k, val, tip string) {
			if tip == "" {
				tip = val
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Tooltip(d.T(k) + " " + tip).Children(func() {
				ui.Text(d.T(k)).Style(s.FontSize(11.5), s.FontWeight(s.Regular), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				ui.Text(val).Style(mono, s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.SingleLine(true))
			})
		}
		if r.live {
			label := d.T(key)
			ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Tooltip(func() string {
				return label + " " + kit.FormatDurationWithCompact(d.Lang, r.liveDuration(d.clock.Get()))
			}).Children(func() {
				ui.Text(label).Style(s.FontSize(11.5), s.FontWeight(s.Regular), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				ui.Text(func() string { return shortTime(r.liveDuration(d.clock.Get())) }).Style(mono, s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.SingleLine(true))
			})
		} else {
			metric(key, shortTime(r.duration), kit.FormatDurationWithCompact(d.Lang, r.duration))
		}
		if r.ttft > 0 {
			metric("activityMetricFirstToken", shortTime(r.ttft), kit.FormatDurationWithCompact(d.Lang, r.ttft))
		}
		if r.rate != "" {
			text := d.T("topologyTickerTokenRate", "rate", roundedRate(r.rate))
			ui.Text(text).Style(s.FontFeatures("tnum"), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(kit.TitleColor), s.SingleLine(true), s.NoShrink(true)).Tooltip(r.rate)
		}
		if c := r.cache(); c != "—" {
			metric("topologyTickerCache", c, "")
		}
		if r.context > 0 {
			metric("trayDispatchContextShort", kit.FormatCompactTokens(d.Lang, r.context), kit.FormatTokenWithCompact(d.Lang, r.context))
		} else {
			if r.input > 0 {
				metric("topologyTickerInput", kit.FormatCompactTokens(d.Lang, int64(r.input)), kit.FormatTokenWithCompact(d.Lang, int64(r.input)))
			}
			if r.output > 0 {
				metric("topologyTickerOutput", kit.FormatCompactTokens(d.Lang, int64(r.output)), kit.FormatTokenWithCompact(d.Lang, int64(r.output)))
			}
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
