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
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var mark = kit.Glyph("studio")

var hostOrder = []string{model.HostTypeApp, model.HostTypeExtension, model.HostTypeIDE, model.HostTypeCLI}

type flight struct {
	id, kind string
	at       time.Time
}

type targetKey struct {
	host, source, owner, model string
	subagent, official         bool
}
type target struct {
	color   s.Color
	retired bool
	key     targetKey
	current record
	rows    []record
}

func groupTargets(rows []record) []target {
	index := make(map[targetKey]int)
	var out []target
	for _, r := range rows {
		k := targetKey{host: r.host, model: r.model, subagent: r.subagent, official: r.official, owner: r.account}
		if k.host == "" {
			k.source = r.source
		}
		if !r.official {
			k.owner = r.provider
		}
		if k.owner == "" {
			k.owner = r.id
		}
		if i, ok := index[k]; ok {
			out[i].rows = append(out[i].rows, r)
			if r.working() && !out[i].current.working() || r.alpha > out[i].current.alpha {
				out[i].current = r
			}
			continue
		}
		index[k] = len(out)
		out = append(out, target{key: k, current: r, rows: []record{r}})
	}

	return out
}

func (k targetKey) rank() int {
	i := slices.Index(hostOrder, k.host)
	if i < 0 {
		return len(hostOrder)
	}
	return i
}

func (d *dashboard) quota(badge string) string {
	parts := strings.Fields(badge)
	if len(parts) != 2 || !strings.HasSuffix(parts[1], "%") {
		return ""
	}
	v, err := strconv.ParseFloat(strings.TrimSuffix(parts[1], "%"), 64)
	if err != nil || !(v >= 0 && v <= 100) {
		return ""
	}
	key := "accountsPoolQuotaFiveHourLabel"
	if parts[0] != model.QuotaWindowFiveHour {
		key = "accountsPoolQuotaWeeklyLabel"
	}
	return fmt.Sprintf("%s %.2f%%", d.T(key), v)
}

func (r record) working() bool {
	return r.phase == model.PhaseDispatching || r.phase == model.PhaseThinking || r.phase == model.PhaseStreamingBack
}

type stageModel struct {
	groups []target
	colors map[string]s.Color
	byHost map[string]int
	count  int
}

func (d *dashboard) stageModel() stageModel {
	rows := d.live.Get()
	reduced := ui.Current().Preferences().ReduceMotion
	if exits := d.exits.Get(); len(exits) > 0 && !reduced {
		rows = append(slices.Clone(rows), exits...)
	}
	v := stageModel{groups: groupTargets(rows), colors: sessionColors(rows, ui.Current().Theme()), byHost: make(map[string]int), count: len(rows)}
	for i, g := range v.groups {
		v.groups[i].color = v.colors[g.current.id]
	}
	for _, r := range rows {
		v.byHost[r.host]++
	}
	return v
}

func (d *dashboard) topology(narrow bool) {
	data := d.visibleCards()
	cards := ui.NewMemoFunc(func() []target { return data.Get().groups }, nil)
	stage := ui.Row().Style(s.Width(s.Fill), s.Overflow(s.Clip), s.Padding(28, 24), s.Align(s.Center), s.MinHeight(380), s.Justify(s.Center))
	pins := anchors{stage: stage, targets: make(map[targetKey]ui.Element), tracks: make(map[string]*track)}
	if narrow {
		stage.Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(12), s.Padding(16))
	}
	size := d.BodySize(stage)
	stage.Children(func() {
		left := ui.Column().Style(s.Gap(8))
		if !narrow {
			left.Style(s.Grow(1), s.MinWidth(0), s.MaxWidth(652), s.Align(s.Start))
		}
		left.Children(func() {
			box := ui.Column().Style(s.Gap(8), s.Width(s.Fill))
			if !narrow {
				box.Style(s.MaxWidth(func() s.Length {
					w := size.Get().Width
					if w >= 1260 {
						return 380
					}
					if w < 980 {
						return 336
					}
					return 356
				}), s.Width(s.Percent(92)))
			}
			box.Children(func() { d.hostColumn(&pins) })
		})
		pins.gateway = d.gatewayNode(narrow)
		ui.DynamicOn(func() bool { return len(cards.Get()) == 0 }, func(idle bool) {
			right := ui.Column().Style(s.Gap(12))
			if !narrow {
				right.Style(s.Grow(1), s.MinWidth(0), s.MaxWidth(652), s.Align(s.End), s.When(!idle, moveCard))
			}
			right.Children(func() {
				box := ui.Column().Style(s.Gap(12), s.Width(s.Fill))
				if !narrow {
					box.Style(s.MaxWidth(func() s.Length {
						viewport := size.Get().Width + 292
						if idle {
							return s.Px(min(320, max(280, .2*viewport)))
						}
						return s.Px(min(420, max(336, .255*viewport)))
					}), s.Width(s.Percent(92)))
				}
				box.Children(func() {
					if idle {
						pins.idle = d.idleNode()
						return
					}
					ui.ForStore(cards, func(g target) targetKey { return g.key }, func(g *ui.Store[target]) {
						k := g.Peek().key
						ui.Column().Style(moveCard).Children(func() { pins.targets[k] = d.targetNode(g, k) })
						ui.OnCleanup(func() { delete(pins.targets, k) })
					})
				})
			})
		})
	})
	if !narrow {
		pins.connect(d, data)
	}
}

func (d *dashboard) idleNode() ui.Element {
	return ui.Column().Style(node, s.Width(s.Fill), s.MinHeight(106), s.Padding(5, 16), s.Gap(6), s.Align(s.Center), s.Justify(s.Center), s.Radius(16), s.BorderColor(s.Palette.Border.Alpha(.7)),
		s.Background(func() s.Color {
			if ui.Current().Theme().Dark {
				return kit.Colors().Card.Alpha(.82)
			}
			return kit.Colors().High.Alpha(.94)
		}),
		ui.LiveOpacity(ui.Keyframes([]ui.Keyframe{{Value: 0}, {At: 340 * time.Millisecond, Value: 1, Ease: power3}}))).Children(func() {
		ui.Show(func() bool { return d.hub.Get().running }, func() {
			ui.Row().Style(badge(s.Palette.Accent), s.Position(s.Absolute), s.Right(12), s.Top(10), s.Radius(10), s.FontSize(9), s.MaxWidth(s.Percent(40))).Children(func() { dot(s.Palette.Accent, 6); ui.Text(d.T("overviewIdleListening")).Style(s.SingleLine(true)) })
		})
		ui.Box().Style(s.Width(32), s.Height(32), s.Radius(16), s.Background(s.Palette.Accent.Alpha(.1)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(.28)), s.Align(s.Center), s.Justify(s.Center)).Children(func() { kit.Icon("route", 18).Style(s.TextColor(kit.TitleColor)) })
		ui.Text(func() string {
			h := d.hub.Get()
			if h.port == 0 {
				return d.T("topologyTickerLoading")
			}
			if !h.running {
				return d.T("topologyTickerStopped")
			}
			return d.T("routingIdleTitle")
		}).Style(strong, s.FontWeight(s.Bold))
		ui.Text(func() string {
			if !d.hub.Get().running {
				return d.T("overviewGatewayStoppedTooltip")
			}
			return d.T("routingIdleDesc")
		}).Style(s.FontSize(11), s.LineHeight(1.45), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
	})
}

func (d *dashboard) targetNode(g *ui.Store[target], key targetKey) ui.Element {
	item := g
	color := ui.NewMemo(func() s.Color { return item.Get().color })
	working := ui.NewMemo(func() bool { t := item.Get(); return !t.retired && t.current.working() && t.current.alpha >= 1 })
	visible := ui.NewAnimated(0, ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.CubicBezier(.61, 1, .88, 1)})
	appearing := true
	ui.Watch(func() float32 {
		t := item.Get()
		if t.retired {
			return 0
		}
		return t.current.alpha
	}, func(alpha, _ float32) {
		if appearing {
			appearing = false
			visible.Animate(alpha, ui.Animation{Duration: 340 * time.Millisecond, Ease: power3})
		} else if alpha == 0 {
			visible.Animate(0, ui.Animation{Duration: 200 * time.Millisecond, Ease: power2In})
		} else {
			visible.Set(alpha)
		}
	})
	n := ui.ButtonBase().Style(node, ui.LiveOpacity(visible), s.Direction(s.Vertical), s.Width(s.Fill), s.Height(94), s.Align(s.Stretch), s.Justify(s.Start), s.BorderWidth(1.2),
		s.Background(func() s.Color {
			if ui.Current().Theme().Dark {
				return kit.Colors().Card.Alpha(.92)
			}
			return kit.Colors().Low
		}),
		s.Dynamic(func() s.Attr {
			c := color.Get()
			dark := ui.Current().Theme().Dark
			if !working.Get() {
				switch item.Get().current.phase {
				case model.PhaseFailed, model.PhaseInterrupted, model.PhaseCancelled:
					return s.BorderColor(s.Palette.Danger.Alpha(.40))
				}
				return s.BorderColor(c.Alpha(pair(dark, .35, .55)))
			}
			return s.Of(
				s.BorderColor(c.Alpha(pair(dark, .28, .38))),
				s.Shadow(
					s.BoxShadow{Y: 6, Blur: 20, Spread: -6, Color: c.Alpha(pair(dark, .14, .22))},
					s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(15, 23, 42, pair(dark, .05, .34))},
				),
			)
		}), s.Dynamic(func() s.Attr { return s.Hover(s.BorderColor(color.Get())) }), s.Pressed(s.Scale(.985)),
		ui.LivePose(ui.AnimatedPose{Y: ui.Keyframes([]ui.Keyframe{{Value: 12}, {At: 340 * time.Millisecond, Value: 0, Ease: power3}})}), transition(300, ui.Linear))
	n.IgnoreInput(func() bool { return item.Get().retired }).AccessHidden(func() bool { return item.Get().retired }).Label(d.T("activityDetailTitle")).OnClick(func() { r := item.Peek().current; d.inspect.Set(&r) }).Children(func() {
		ui.Column().Style(s.Grow(1), s.Padding(8, 14, 6), s.Justify(s.Center), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Height(20), s.Gap(6)).Children(func() {
				name := func() string { return d.target(item.Get().current) }
				ui.Text(name).Style(strong, s.Grow(1), s.FontSize(13.5)).Tooltip(name)
				if key.official {
					d.tierBadge(key.owner)
				}
				if key.subagent {
					ui.Text(d.T("topologySubagentBadge")).Style(badge(s.Palette.Accent), s.SingleLine(true), s.FontSize(10.5))
				}
				status := func() string { return d.status(item.Get().current) }
				ui.Text(status).Style(s.Dynamic(func() s.Attr { return badge(item.Get().current.color()) }), s.SingleLine(true), s.MaxWidth(s.Percent(48)), s.FontWeight(s.Bold)).Tooltip(status)
			})
			label := func() string {
				r := item.Get().current
				return d.client(r) + " · " + d.display(cmp.Or(r.model, d.T("modelsUnknownName")))
			}
			ui.Text(label).Style(strong, s.FontSize(12), s.LineHeight(1.65), s.TextColor(kit.TitleColor)).Tooltip(label)
		})
		d.targetFooter(item, key.official)
	})
	playing := kit.WatchMotion(n)
	n.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if working.Peek() && (playing() || p.ReduceMotion()) {
			marquee(p, r, color.Peek())
		}
	})
	return n
}

func (d *dashboard) targetFooter(item *ui.Store[target], official bool) {
	ui.Row().Style(s.Height(28), s.Padding(0, 14), s.Gap(5), s.BorderWidth(1, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.7)), s.Radius(0, 0, 11, 11), mono, s.FontSize(11), s.TextColor(secondary),
		s.Background(func() s.Color {
			if ui.Current().Theme().Dark {
				return kit.Colors().Highest.Alpha(.36)
			}
			return kit.Colors().Variant.Alpha(.48)
		})).Tooltip(func() string { return item.Get().current.rate }).Children(func() {
		kit.Icon("clock", 11).Style(s.TextColor(s.Palette.TextMuted))
		ui.Text(func() string {
			rows := item.Get().rows
			var nowMs int64
			for _, r := range rows {
				if r.live {
					nowMs = d.clock.Get()
					break
				}
			}
			var duration int64
			for _, r := range rows {
				duration = max(duration, r.liveDuration(nowMs))
			}
			return strings.ReplaceAll(elapsed(duration), " ", "")
		})
		kit.Spacer()
		ui.Show(func() bool { return len(item.Get().rows) > 1 }, func() { ui.Text(func() string { return "×" + count(len(item.Get().rows)) }) })
		if official {
			ui.DynamicOn(func() string { return item.Get().current.quota }, func(raw string) {
				if val := d.quota(raw); val != "" {
					v, _ := strconv.ParseFloat(strings.TrimSuffix(strings.Fields(raw)[1], "%"), 64)
					c := success
					if v <= 20 {
						c = s.Palette.Danger
					} else if v <= 50 {
						c = s.Palette.Warning
					}
					ui.Text(val).Style(badge(c), s.FontSize(10), s.SingleLine(true))
				}
			})
		}
	})
}

var moveCard = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 320 * time.Millisecond, Ease: power3}, Position: true})

// 画面退场单独保留位置，避免把已结束的请求重新计入活跃数。重复快照不延后回收。
func (d *dashboard) visibleCards() *ui.Signal[stageModel] {
	ctx := ui.Current()
	shown := ui.NewSignalFunc(stageModel{}, nil)
	pending := make(map[targetKey]func())
	ui.WatchFunc(d.stageModel, func(v, _ stageModel) {
		order := make(map[targetKey]int)
		previous := shown.Peek().groups
		for i, g := range previous {
			order[g.key] = i + 1
		}
		next := v.groups
		slices.SortStableFunc(next, func(a, b target) int {
			return cmp.Or(cmp.Compare(a.key.rank(), b.key.rank()), cmp.Compare(cmp.Or(order[a.key], len(previous)+1), cmp.Or(order[b.key], len(previous)+1)), strings.Compare(a.key.owner, b.key.owner), strings.Compare(a.key.model, b.key.model))
		})
		live := make(map[targetKey]bool, len(next))
		for _, g := range next {
			live[g.key] = true
			if cancel := pending[g.key]; cancel != nil {
				cancel()
				delete(pending, g.key)
			}
		}
		if !ctx.Preferences().ReduceMotion {
			for i, g := range previous {
				k := g.key
				if live[k] {
					continue
				}
				g.retired = true
				next = slices.Insert(next, min(i, len(next)), g)
				if pending[k] != nil {
					continue
				}
				pending[k] = ctx.After(260*time.Millisecond, func() {
					delete(pending, k)
					state := shown.Peek()
					state.groups = slices.DeleteFunc(slices.Clone(state.groups), func(t target) bool { return t.key == k && t.retired })
					shown.Set(state)
				})
			}
		}
		v.groups = next
		shown.Set(v)
	}, nil)
	ui.OnCleanup(func() {
		for _, cancel := range pending {
			cancel()
		}
	})
	return shown
}
