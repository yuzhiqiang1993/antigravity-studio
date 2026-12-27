package overview

import (
	"cmp"
	"math"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (d *dashboard) gatewayNode(narrow bool) ui.Element {
	box := ui.Column().Style(node, s.Width(176), s.MinHeight(268), s.NoShrink(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(12, 10), s.Gap(8), s.Radius(20), s.BorderWidth(1.2),
		s.Dynamic(func() s.Attr {
			t, c := ui.Current().Theme(), kit.Colors()
			border := c.Border.Alpha(.75)
			if d.hub.Get().running {
				border = c.Border.Mix(t.Accent, pair(t.Dark, .25, .3))
			}
			if t.Dark {
				return s.Of(s.Background(c.Low.Alpha(.96)), s.BorderColor(border), s.Shadow(s.BoxShadow{Y: 12, Blur: 28, Spread: -10, Color: s.RGBA(0, 0, 0, .45)}))
			}
			return s.Of(s.Background(c.High.Alpha(.96)), s.BorderColor(border), s.Shadow(s.BoxShadow{Y: 10, Blur: 24, Spread: -10, Color: s.RGBA(15, 23, 42, .12)}))
		}))
	if narrow {
		box.Style(s.Width(s.Fill))
	}
	box.Children(func() {
		d.hubVisual()
		type endpoint struct {
			port    int
			running bool
		}
		ui.DynamicOn(func() endpoint { h := d.hub.Get(); return endpoint{h.port, h.running} }, func(h endpoint) {
			if !model.ValidGoProxyPort(h.port) {
				kit.Muted(d.T("topologyTickerLoading"))
				return
			}
			tip, color := d.T("overviewGatewayStoppedTooltip"), s.Palette.TextMuted
			if h.running {
				tip, color = d.T("overviewGatewayRunningTooltip", "port", count(h.port)), s.LightDark(s.Hex("#047857"), s.Hex("#34d399"))
			}
			ui.ButtonBase().Style(button, s.Height(27), s.Padding(0, 10), s.Radius(6), s.Gap(6), s.TextColor(s.Palette.Text), s.Background(func() s.Color {
				if ui.Current().Theme().Dark {
					return kit.Colors().Lowest
				}
				return kit.Colors().Variant
			})).
				Label(tip).Tooltip(tip).OnClick(func() { d.copyText(model.LoopbackHTTPURL(h.port), "overviewProxyAddressCopied") }).Children(func() {
				dot(color, 6)
				ui.Text(model.LoopbackAddress(h.port)).Style(mono, s.FontSize(11), s.LetterSpacing(-.32), s.SingleLine(true))
			})
			if !h.running {
				ui.PrimaryButton(d.T("commonRetry")).Style(compact).Disabled(func() bool { return d.Busy("gateway") }).OnClick(func() { d.retryGateway(h.port) })
				ui.Button(d.T("upstreamHealthOpenNetwork")).Style(compact, s.MaxWidth(s.Fill)).OnClick(func() { d.Navigate("network") })
			}
		})
		d.metrics()
	})
	return box
}

func (d *dashboard) metrics() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Box().Style(s.Height(1), ui.GradientFill(hairline(90)))
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Position(s.Absolute), s.Left(s.Percent(50)), ui.GradientFill(hairline(180)))
			ui.Row().Style(s.Gap(10)).Children(func() {
				d.metric("topologyGatewayActiveSessions", func() string { return count(len(d.live.Get())) }, "sessions", d.T("topologyGatewayActiveUnit"))
				d.metric("topologyGatewayPoolStrategy", func() string { return cmp.Or(d.hub.Get().strategy, "—") }, "relay", "")
			})
			ui.Row().Style(s.Gap(10)).Children(func() {
				d.metric("topologyGatewayTodayRequests", d.today, "activity", d.T("topologyGatewayTodayRequestsUnit"))
				d.metric("topologyGatewayAvgLatency", func() string { return cmp.Or(d.hub.Get().latency, "—") }, "usage", "")
			})
		})
	})
}

func hairline(angle float32) ui.LinearGradient {
	return ui.LinearGradient{Angle: angle, Stops: []ui.GradientStop{{Color: s.Transparent}, {At: .5, Color: s.Palette.Border}, {At: 1, Color: s.Transparent}}}
}

func (d *dashboard) today() string {
	v := strconv.FormatInt(d.hub.Get().today, 10)
	sep := ","
	switch d.Lang {
	case "ru":
		sep = " "
	case "es", "pt-BR", "id", "vi":
		sep = "."
	}
	for i := len(v) - 3; i > 0; i -= 3 {
		v = v[:i] + sep + v[i:]
	}
	return v
}

func (d *dashboard) metric(key string, value func() string, route, unit string) {
	title := d.T(key)
	ui.ButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical), s.Align(s.Start), s.Gap(2), s.Radius(5), feedback, s.Hover(s.Background(s.Palette.SurfaceHover))).
		Label(title).Tooltip(func() string {
		if route == "usage" || route == "activity" {
			return d.T(key+"Tooltip") + "  " + value()
		}
		return title + "  " + value()
	}).OnClick(func() { d.Navigate(route) }).Children(func() {
		ui.Text(title).Style(muted, s.Width(s.Fill), s.FontSize(10), s.FontWeight(s.Medium), s.LineHeight(1.6), s.TextColor(secondary))
		ui.Row().Style(s.Gap(2), s.Width(s.Fill), s.Height(20)).Children(func() {
			v := ui.Text(func() string {
				if route == "usage" {
					return strings.TrimSuffix(value(), " s")
				}
				return value()
			}).Style(strong, s.FontSize(14), s.FontFeatures("tnum"))
			switch route {
			case "usage":
				v.Style(mono, s.TextColor(success))
				ui.Show(func() bool { return strings.HasSuffix(value(), " s") }, func() { ui.Text("s").Style(muted, s.FontSize(10.5)) })
			case "sessions":
				v.Style(s.TextColor(func() s.Color {
					if len(d.live.Get()) > 0 {
						return kit.TitleColor()
					}
					return s.Palette.Text
				}))
			}
			if unit != "" {
				ui.Text(unit).Style(muted, s.FontSize(10.5))
			}
		})
	})
}

func (d *dashboard) retryGateway(port int) {
	d.Confirm(d.T("settingsLocalProxyTitle"), d.T("settingsPort")+"  "+count(port)+"\n"+d.T("settingsPortDescription"), func() {
		svc := d.Svc
		d.Do("gateway", func() error {
			if svc.GetSummary().IsRunning {
				return nil
			}
			_, err := svc.RestartProxy(port)
			return safeError(err)
		}, d.loadOverview)
	})
}

// 两个轨道的亮度在 400ms 内交接。只请求绘制帧，切换状态或隐藏窗口时不保留后台计时器。
func (d *dashboard) hubVisual() {
	var last, blast time.Time
	var work, idle float32
	icon := ui.Box().Label(d.T("topologyGatewayHubContentDesc")).Style(s.Width(90), s.Height(90), s.NoShrink(true), s.Hover(s.Scale(1.04)), transition(75, fastOutSlowIn))
	ui.Watch(func() int64 { return d.hub.Get().today }, func(next, prev int64) {
		if next > prev && d.hub.Peek().running {
			blast = d.now()
			icon.Repaint()
		}
	})
	playing := kit.WatchMotion(icon)
	var idleSince time.Time
	type orbit struct{ work, idle float32 }
	var target orbit
	ui.Watch(func() orbit {
		if !d.hub.Get().running {
			return orbit{}
		}
		if len(d.live.Get()) > 0 {
			return orbit{work: 1}
		}
		return orbit{idle: 1}
	}, func(next, _ orbit) {
		// 待机后可能很久都没绘制，从状态切换时开始计时。
		target, last = next, d.now()
		if next.idle > 0 {
			idleSince = last
		}
		icon.Repaint()
	})
	icon.Draw(func(p *ui.Painter, r ui.Rect) {
		c := p.Theme().Accent
		x, y := r.X+r.W/2, r.Y+r.H/2
		if !playing() || p.ReduceMotion() {
			p.Icon(mark, ui.Rect{X: x - 30, Y: y - 29, W: 60, H: 60}, c)
			return
		}
		now := p.Now()
		t := now.UnixMilli()
		step := min(1, float32(now.Sub(last).Seconds())/.4)
		last = now
		advance := func(v, to float32) float32 { return v + max(-step, min(to-v, step)) }
		work, idle = advance(work, target.work), advance(idle, target.idle)
		if work > 0 {
			workingOrbit(p, x, y, t, c.Alpha(work))
		}
		// 待命轨道走完一圈即停，避免指针静止时持续唤醒窗口。
		const lap = 6 * time.Second
		age := now.Sub(idleSince)
		if idle > 0 {
			idleOrbit(p, x, y, min(age, lap).Milliseconds(), c.Alpha(idle))
		}
		elapsed := float32(now.Sub(blast).Seconds() / .65)
		if elapsed >= 0 && elapsed < 1 {
			q := fastOutSlowIn(elapsed)
			p.StrokePath(new(ui.Path).Circle(x, y, 26+26*q), 2.2-1.2*q, c.Alpha(.65*(1-elapsed)*pair(p.Theme().Dark, .65, .85)))
		}
		drawMark(p, x, y+1, t, work, c)
		if work > 0 || elapsed < 1 || work != target.work || idle != target.idle {
			p.AnimationFrameRate(30)
		} else if idle > 0 && age < lap {
			p.AnimationFrameRate(15)
		}
	})
}

func cycle(ms, period int64) float32 { return float32(ms%period) / float32(period) }
func pair(dark bool, light, night float32) float32 {
	if dark {
		return night
	}
	return light
}

func workingOrbit(p *ui.Painter, x, y float32, t int64, color s.Color) {
	for _, offset := range [...]int64{0, 900} {
		q := fastOutSlowIn(cycle(t+offset, 1800))
		radius := 30 + 17*q + .6
		p.Border(circle(x, y, radius), color.Alpha(.35*(1-q)), 1.2, radius)
	}
	p.Transform(ui.Rotation(cycle(t, 2700)*360).Around(x, y), func() {
		path := new(ui.Path).Circle(x, y, 40).Cap(ui.RoundCap)
		p.StrokePath(path.Trim(0, 75.0/360), 1.8, color.Alpha(.8))
		p.StrokePath(path.Trim(.5, 210.0/360), 1.8, color.Alpha(.3))
	})
}

func idleOrbit(p *ui.Painter, x, y float32, t int64, c s.Color) {
	b := fastOutSlowIn(1 - float32(math.Abs(float64(2*cycle(t, 4200)-1))))
	radius, alpha := 34+5*b, .24+.12*b
	if p.Hovered() {
		radius += 4
		alpha += .08
	}
	p.FillRadialGradient(ui.Rect{X: x - radius, Y: y - radius, W: 2 * radius, H: 2 * radius}, ui.RadialGradient{Radius: radius, Stops: []ui.GradientStop{{Color: c.Alpha(alpha)}, {At: 1, Color: c.Alpha(0)}}}, radius)
	p.StrokePath(new(ui.Path).Circle(x, y, 40).Dash(0, 4, 8), 1, c.Alpha(pair(p.Theme().Dark, .12, .18)))
	p.Transform(ui.Rotation(cycle(t, 6000)*360).Around(x, y), func() {
		for i, r := range [...]float32{1.8, 1.4, 1.1, .8} {
			sn, cs := math.Sincos(-float64(i) * 8 * math.Pi / 180)
			at := circle(x+40*float32(cs), y+40*float32(sn), r)
			p.Fill(at, c.Alpha([...]float32{1, .45, .25, .10}[i]), r)
		}
		p.Fill(circle(x+40, y, 3.5), c.Alpha(.22), 3.5)
	})
}

// 沿旧版图标 1024×1024 坐标中的四个分区切片，根部保持固定，分支分别摆动。
func drawMark(p *ui.Painter, x, y float32, t int64, work float32, c s.Color) {
	r := ui.Rect{X: x - 30, Y: y - 30, W: 60, H: 60}
	paint := func() { p.Icon(mark, r, c) }
	if work == 0 {
		paint()
		return
	}
	const scale = 60.0 / 1024
	base := r.X + 540*scale
	p.Clip(ui.Rect{X: r.X, Y: r.Y, W: 540 * scale, H: 60}, 0, paint)
	p.Clip(ui.Rect{X: base, Y: r.Y + 520*scale, W: 484 * scale, H: 60 * scale}, 0, paint)
	for _, arm := range [...]struct {
		period       int64
		phase, angle float64
		points       []ui.Point
	}{
		{2200, 0, 8, []ui.Point{{X: 540}, {X: 1024}, {X: 1024, Y: 350}, {X: 700, Y: 350}, {X: 540, Y: 455}}},
		{1900, 1.4, 6, []ui.Point{{X: 540, Y: 455}, {X: 700, Y: 350}, {X: 1024, Y: 350}, {X: 1024, Y: 520}, {X: 540, Y: 520}}},
		{2400, 2.8, 7, []ui.Point{{X: 540, Y: 580}, {X: 1024, Y: 580}, {X: 1024, Y: 720}, {X: 650, Y: 720}, {X: 540, Y: 660}}},
		{2100, 4.2, 8, []ui.Point{{X: 540, Y: 660}, {X: 650, Y: 720}, {X: 1024, Y: 720}, {X: 1024, Y: 1024}, {X: 540, Y: 1024}}},
	} {
		var clip ui.Path
		for j, pt := range arm.points {
			xx, yy := r.X+pt.X*scale, r.Y+pt.Y*scale
			if j == 0 {
				clip.MoveTo(xx, yy)
			} else {
				clip.LineTo(xx, yy)
			}
		}
		swing := float32(math.Sin(float64(cycle(t-t%32, arm.period))*2*math.Pi+arm.phase)*arm.angle) * work
		p.Transform(ui.Skewing(0, swing).Around(base, y), func() { p.ClipPath(clip.Close(), paint) })
	}
}
