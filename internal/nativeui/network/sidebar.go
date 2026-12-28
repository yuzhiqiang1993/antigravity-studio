package network

import (
	"cmp"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// Sidebar 随主窗口挂载。浮窗、设置页与后台节点任务共用一个 Monitor 和一套事件订阅。
func Sidebar(p *kit.Page, collapsed *ui.Signal[bool], settings func()) *Monitor {
	m := newMonitor(p)
	m.subscribe()
	m.nodes.dialog()
	m.beacon(collapsed, settings)
	return m
}

type beaconState struct {
	code, main, sub, tip string
	color                s.Color
	busy                 bool
}

func (v *Monitor) beaconState() beaconState {
	cur, snapshot := v.current.Get(), v.nodes.current.Get()
	busy := running(snapshot.Stage)
	state := beaconState{color: s.Palette.TextMuted, busy: busy || v.probing.Get()}
	region, terms, ms := "", "", ""
	if cur != nil {
		code := strings.ToUpper(v.detail(cur.PublicRegionCode))
		if len(code) == 2 && code[0] >= 'A' && code[0] <= 'Z' && code[1] >= 'A' && code[1] <= 'Z' {
			state.code = code
			region = v.T("sidebarNetworkFieldEgress") + " " + v.region(code, "")
		}
		if e := cur.Egress; e != nil && e.Error == "" && !v.Private {
			terms = v.T("sidebarNetworkFieldTerms") + " " + v.region(e.RegionCode, e.CountryName)
		}
		ms = strings.ReplaceAll(latency(cur.AntigravityLatencyMs), " ", "")
	}
	hint := v.T("sidebarNetworkTooltipClickHint")
	switch {
	case busy:
		state.main = v.T("sidebarNetworkPillNodeCheckRunning", "done", strconv.Itoa(snapshot.Completed), "total", strconv.Itoa(snapshot.Total))
		state.tip = join(state.main, hint)
	case cur == nil || cur.Status == "":
		state.main = v.T("sidebarNetworkStatusUnknown")
		if state.busy {
			state.main = v.T("sidebarNetworkChecking")
		}
		state.tip = join(state.main, hint)
	case !cur.GatewayOK || cur.Status == model.CurrentNetworkUnavailable:
		key := "sidebarNetworkPillUnavailable"
		if !cur.GatewayOK {
			key = "sidebarNetworkPillGatewayDown"
		}
		state.color = s.Palette.Danger
		state.main, state.sub = v.T(key), state.code
		state.tip = join(region, state.main, hint)
	case cur.Status == model.CurrentNetworkAvailable:
		state.color = s.Palette.Success
		state.main, state.sub = cmp.Or(state.code, v.T("sidebarNetworkPillAvailable")), ms
		if state.code != "" && state.sub == "" {
			state.sub = v.T("sidebarNetworkPillAvailable")
		}
		state.tip = join(region, v.T("sidebarNetworkStatusAvailable"), ms, hint)
	default:
		state.color = s.Palette.Warning
		key := "sidebarNetworkPillUnconfirmed"
		switch {
		case cur.Status == model.CurrentNetworkRegionMismatch:
			key = "sidebarNetworkRegionMismatch"
		case cur.Status == model.CurrentNetworkRestricted:
			key = "sidebarNetworkPillRestricted"
		case cur.AntigravityStatus == model.AntigravityRateLimited:
			key = "sidebarNetworkPillRateLimited"
		}
		label := v.T(key)
		state.main, state.sub = label, ms
		if state.code != "" {
			state.main, state.sub = state.code, label
		}
		if cur.Status == model.CurrentNetworkDegraded {
			terms = ms
		}
		state.tip = join(region, terms, label, hint)
	}
	return state
}

func (v *Monitor) beacon(collapsed *ui.Signal[bool], settings func()) {
	open := ui.NewSignal(false)
	state := ui.NewMemo(v.beaconState)
	btn := ui.ButtonBase().Label(v.T("settingsNetwork")).Tooltip(func() string {
		if open.Get() {
			return ""
		}
		return state.Get().tip
	}).OnClick(func() {
		open.Set(!open.Peek())
		if open.Peek() {
			v.probe(followUp)
		}
	}).Style(s.Width(s.Fill), s.NoShrink(true), s.Height(36), s.Radius(10), s.Padding(0, 12), s.Gap(8), s.Align(s.Center), s.Justify(s.Start), s.Pressed(s.Scale(.99)), feedback,
		s.When(collapsed, s.Justify(s.Center), s.Padding(0), s.Pressed(s.Scale(.95))), s.Dynamic(func() s.Attr {
			color := state.Get().color
			if color == s.Palette.Danger || color == s.Palette.Warning {
				return s.Of(s.TextColor(color), s.Background(color.Alpha(.10)), s.Hover(s.Background(color.Alpha(.16))))
			}
			if open.Get() {
				return s.Of(s.Background(kit.Colors().Card), s.TextColor(s.Palette.Text))
			}
			return s.Of(s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(kit.Colors().Card.Alpha(.6)), s.TextColor(s.Palette.Text)))
		}))
	btn.Children(func() {
		ui.Show(collapsed, func() {
			ui.Dynamic(func() {
				b := state.Get()
				switch {
				case b.code != "":
					ui.Text(b.code).Style(s.Font("monospace"), s.FontSize(11), s.FontWeight(s.Bold), s.LetterSpacing(-.25))
				case b.busy:
					loader(15)
				default:
					kit.Icon("globe", 15)
				}
			})
			ui.Box().Style(s.Position(s.Absolute), s.Right(8), s.Top(6), s.Padding(2), s.Radius(8), s.Background(surface)).Children(func() { beaconDot(state) })
		}, func() {
			ui.Box().Style(s.Width(22), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.MarginRight(4)).Children(func() {
				ui.Show(func() bool { return state.Get().busy }, func() { loader(15) }, func() { beaconDot(state) })
			})
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6), s.FontSize(13), s.FontWeight(s.Medium)).Children(func() {
				ui.Text(func() string { return state.Get().main }).Style(s.MinWidth(0), s.SingleLine(true), s.When(func() bool { b := state.Get(); return b.code != "" && b.main == b.code }, s.FontSize(12.5), s.Font("monospace"), s.FontWeight(s.Semibold)), s.When(func() bool { return state.Get().color == s.Palette.Success }, s.TextColor(s.Palette.Text)))
				ui.Show(func() bool { return state.Get().sub != "" }, func() {
					ui.Text("·").Style(s.Opacity(.4))
					ui.Text(func() string { return state.Get().sub }).Style(s.FontSize(12), s.MinWidth(0), s.SingleLine(true), s.Opacity(.9))
				})
			})
			kit.Icon("chevron-right", 13).Style(s.Opacity(.5), s.When(open, s.Opacity(.9), s.X(2)), feedback)
		})
	})
	ui.Popover(btn, open, func(panel ui.Element) {
		v.popover(panel, open, func() { open.Set(false); settings() })
	}, ui.Placement{Side: ui.SideRight, Align: s.End, Offset: 10, EdgeMargin: 12})
}

func beaconDot(state *ui.Memo[beaconState]) {
	ui.DynamicOn(func() s.Color { return state.Get().color }, func(color s.Color) {
		el := ui.Box().Style(s.Size(8), s.Radius(4), s.Background(color))
		if color != s.Palette.Danger {
			return
		}
		start := ui.Current().Now()
		ease := ui.CubicBezier(.42, 0, .58, 1)
		el.Style(s.Background(s.Transparent)).Draw(func(p *ui.Painter, r ui.Rect) {
			alpha := float32(1)
			// 仅在进入异常状态时提示，持续离线不应让所有页面一直重绘。
			if age := p.Now().Sub(start); !p.ReduceMotion() && age < 4400*time.Millisecond {
				t := float32(age.Milliseconds()%2200) / 1100
				if t > 1 {
					t = 2 - t
				}
				alpha -= .55 * ease(t)
				p.AnimationFrame()
			}
			p.Fill(r, color.Alpha(alpha), 4)
		})
	})
}

func (v *Monitor) popover(panel ui.Element, open *ui.Signal[bool], settings func()) {
	size := ui.Current().Size()
	panel.Label(v.T("sidebarNetworkPopoverTitle")).Style(kit.PopoverMotion(), s.Width(348), s.MaxWidth(func() s.Length { return s.Px(size.Get().Width - 24) }), s.MaxHeight(func() s.Length { return s.Px(size.Get().Height - 24) }),
		s.Gap(0), s.Padding(0), s.Radius(16), s.Overflow(s.Clip), s.Background(func() s.Color { return kit.Colors().High }), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.FontSize(12),
		s.Shadow(s.BoxShadow{Y: 20, Blur: 50, Spread: -14, Color: s.RGBA(15, 23, 42, .24)}))
	v.popoverHeader(open)
	ui.Divider().Style(hairline)
	showNodes := func() { open.Set(false); v.nodes.openDefault() }
	ui.ScrollView().Scrollbars(false).Style(s.MinHeight(0), s.Padding(12, 14), s.Gap(12)).Children(func() {
		ui.Dynamic(v.metrics)
		ui.Dynamic(func() { v.diagnosisSummary(settings) })
		v.nodes.popoverSummary(showNodes)
	})
	ui.Divider().Style(hairline)
	ui.Column().Style(s.NoShrink(true), s.Padding(10, 14), s.Gap(8), s.Background(s.Palette.Surface), s.Radius(0, 0, 16, 16)).Children(func() {
		ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(8)).Children(func() {
			button := s.Of(outline, s.Width(s.Fill), s.Height(32), s.Padding(0, 8), s.TextColor(s.Palette.Text), s.Background(func() s.Color { return kit.Colors().High }))
			ui.Dynamic(func() {
				icon := "activity"
				if v.diagnosing.Get() {
					icon = "loader-circle"
				}
				action(icon, v.T("sidebarNetworkActionDiagnose"), button, func() { v.diagnose(false) }).Disabled(v.diagnosing)
			})
			ui.DynamicOn(func() bool { return running(v.nodes.current.Get().Stage) }, func(busy bool) {
				ui.Dynamic(func() {
					icon, key := "scan-line", "sidebarNetworkNodeCheckOpen"
					if busy {
						icon, key = "loader-circle", "nodeCheckResume"
					} else if v.nodes.report.Get() != nil {
						key = "nodeCheckView"
					}
					action(icon, v.T(key), button, showNodes)
				})
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			action("sparkles", v.T("browserAiAssistBtn"), plain, func() { v.CopyControlPrompt("network") }).Style(s.Height(24), s.Padding(0, 6), s.FontSize(11.5), s.TextColor(s.Palette.Accent))
			action("", v.T("sidebarNetworkActionSettings"), plain, settings).Style(s.Height(24), s.Padding(0, 6), s.FontSize(11.5)).Children(func() { kit.Icon("arrow-right", 12) })
		})
	})
}

func (v *Monitor) popoverHeader(open *ui.Signal[bool]) {
	ui.Row().Style(s.NoShrink(true), s.Wrap(true), s.Padding(10, 14), s.Gap(6), s.Align(s.Center)).Children(func() {
		ui.Dynamic(func() {
			key, color := overall(v.current.Get())
			icon := "wifi"
			if color == s.Palette.Warning {
				icon = "shield-alert"
			} else if color == s.Palette.Danger {
				icon = "wifi-off"
			}
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MaxWidth(s.Fill)).Children(func() {
				iconBox(icon, 24, 13)
				title := v.T("sidebarNetworkPopoverTitle")
				ui.Text(title).Style(s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Bold), s.LetterSpacing(-.3)).Tooltip(title)
			})
			ui.Row().Style(tone(color), s.Gap(4), s.Padding(3, 8), s.Align(s.Center), s.Radius(16), s.MaxWidth(s.Percent(56))).Children(func() {
				dot(6, color)
				ui.Text(v.T(key)).Style(s.SingleLine(true), s.FontSize(10), s.FontWeight(s.Semibold)).Tooltip(v.T(key))
			})
		})
		ui.Row().Style(s.MarginLeft(s.AutoMargin), s.Gap(2), s.Align(s.Center)).Children(func() {
			ui.Dynamic(func() {
				icon, key := "refresh-cw", "sidebarNetworkRetest"
				if v.probing.Get() {
					icon, key = "loader-circle", "sidebarNetworkRetesting"
				}
				action(icon, v.T(key), plain, v.Refresh).Disabled(v.probing).Style(s.FontSize(11), s.Padding(0, 6), s.Gap(4), s.TextColor(s.Palette.TextMuted))
			})
			kit.IconButton("x", v.T("commonClose"), func() { open.Set(false) }).Style(s.Size(22), s.TextColor(s.Palette.TextMuted))
		})
	})
}

func (v *Monitor) diagnosisSummary(settings func()) {
	if v.diagnosing.Get() {
		note("loader-circle", v.T("sidebarNetworkDiagRunning"), s.Palette.Accent)
		return
	}
	d := v.diag.Get()
	cur := v.current.Get()
	if d == nil || d.Status == model.NetworkCheckOK && cur != nil && (cur.Status == model.CurrentNetworkUnavailable || cur.Status == "") {
		return
	}
	issue := conclusionCopy(d)
	text := v.advice.Get()
	_, color := checkStatus(d.Status)
	ui.Column().Style(tile, tone(color), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Align(s.Start), s.Gap(6)).Children(func() {
			kit.Icon(checkIcon(d.Status), 14).Style(s.AlignSelf(s.Start), s.MarginTop(1))
			ui.Text(v.T(issue.title)).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.Grow(1), s.MinWidth(0))
			action("", v.T("sidebarNetworkDiagViewDetails"), plain, settings).Style(s.FontSize(11), s.Padding(0), s.Height(18), s.TextColor(color))
		})
		if issue.advice != "" {
			ui.Text(v.T(issue.advice)).Style(s.FontSize(11), s.LineHeight(1.5), s.MarginLeft(20))
		}
		if text != "" {
			ui.Row().Style(s.MarginLeft(20), s.Gap(5)).Children(func() { kit.Icon("sparkles", 11); ui.Text(text).Style(s.FontSize(11), s.Grow(1), s.MinWidth(0)) })
		}
		if command := diagnosisCommand(d); command != "" {
			v.commandRow(command, color)
		}
	})
}

func (n *nodeCheck) popoverSummary(show func()) {
	ui.Show(func() bool { return running(n.current.Get().Stage) }, func() {
		ui.ButtonBase().Label(n.T("nodeCheckResume")).OnClick(show).Style(tile, s.Width(s.Fill), s.Hover(s.BorderColor(s.Palette.Accent)), feedback).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() { n.progressBar(true) })
		})
	}, func() {
		ui.DynamicOn(n.report.Get, func(r *nodeReport) {
			if r == nil || len(r.ranked) == 0 {
				return
			}
			i := r.ranked[0]
			best := r.rows[i]
			label := n.T("sidebarNetworkNodeCheckBestSummary", "name", n.name(best.Name, best.Protocol, i))
			ui.ButtonBase().Label(n.T("sidebarNetworkNodeCheckView")).OnClick(show).Style(tile, s.Width(s.Fill), s.Align(s.Center), s.Hover(s.BorderColor(s.Palette.Accent)), feedback).Children(func() {
				kit.Icon("trophy", 13).Style(s.TextColor(kit.TitleColor))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					ui.Text(label).Style(smallTitle, s.SingleLine(true)).Tooltip(label)
					region := best.Region
					if n.Private {
						region = ""
					}
					if meta := join(region, latency(best.WorstMS)); meta != "" {
						ui.Text(meta).Style(hint, s.SingleLine(true))
					}
				})
				ui.Text(n.T("sidebarNetworkNodeCheckView")).Style(s.FontSize(11), s.TextColor(kit.TitleColor), s.FontWeight(s.Semibold))
			})
		})
	})
}
