package usage

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

var (
	white          = s.Hex("#fff")
	mono           = s.Of(s.Font("monospace"), s.FontFeatures("tnum"))
	muted          = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	cardShadow     = s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, .05)})
	beforeIcon     = s.Of(s.Reverse(true), s.Gap(6), s.Align(s.Center))
	hoverMotion    = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.CubicBezier(.4, 0, .2, 1)}})
	hover          = s.Of(s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.Text.Alpha(.035))), s.Pressed(s.Scale(.98)), hoverMotion)
	easeOut        = ui.CubicBezier(0, 0, .2, 1)
	progressMotion = ui.Animation{Duration: 300 * time.Millisecond, Ease: easeOut}
	counterMotion  = ui.Animation{Duration: 420 * time.Millisecond, Ease: func(t float32) float32 { u := 1 - t; return 1 - u*u*u }}
)

func card() s.Attr {
	c := kit.Colors()
	bg := c.Lowest
	if ui.Current().Theme().Dark {
		bg = c.Card.Alpha(.86)
	}
	return s.Of(s.Radius(16), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(bg), s.Padding(14), s.Gap(8), cardShadow)
}

func hero(center float32) ui.Element {
	c := kit.Colors()
	ink := s.Hex("#020617")
	a, b := c.OnContainer.Mix(c.Primary, .16), c.OnContainer.Mix(ink, .06)
	rim, glow, stop := c.Primary.Alpha(.28), ui.Current().Theme().Accent.Alpha(.28), float32(.58)
	if ui.Current().Theme().Dark {
		a, b = c.Container.Mix(ink, .16), c.Container.Mix(c.Low, .48)
		rim, glow, stop = ui.Current().Theme().Accent.Alpha(.32), ui.Current().Theme().Accent.Alpha(.24), .56
	}
	return ui.Column().Style(card(), s.BorderColor(rim), s.TextColor(white), s.Overflow(s.Clip), s.Justify(s.SpaceBetween),
		ui.GradientFill(ui.LinearGradient{Angle: 135, From: a, To: b})).Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), ui.GradientFill(ui.RadialGradient{
			Center: ui.Point{X: center, Y: .1}, Stops: []ui.GradientStop{{At: 0, Color: glow}, {At: stop, Color: glow.Alpha(0)}},
		}))
	})
}

func dot(color s.Color, size int) {
	ui.Box().Style(s.Width(size), s.Height(size), s.Radius(size), s.NoShrink(true), s.Background(color))
}

func smallGroup(selected *ui.Signal[int], labels ...string) *ui.ChoiceElement {
	group := kit.Segmented(selected, labels...)
	group.Style(s.Padding(2), s.Radius(8), s.FontSize(11), s.Background(kit.Colors().Variant), s.BorderColor(s.Palette.Border.Alpha(.7)))
	for i := range labels {
		group.Choice(i).Style(s.Padding(2, 8), s.Height(21), s.MinHeight(21), s.FontSize(11), s.Radius(6), s.FontWeight(s.Semibold), hoverMotion)
	}
	return group
}

func action(label string, onClick func()) ui.Element {
	return ui.ButtonBase().Label(label).OnClick(onClick).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.FontSize(11),
		s.FontWeight(s.Semibold), s.Padding(4, 10), s.Radius(8), s.TextColor(kit.TitleColor), hover, s.Pressed(s.Scale(.97)))
}

// 分支因快照切换而重建。只记上帧显示数值，动画随原生节点销毁，新数据从当前值接续。
func tween(values map[string]float64, key string, target float64, motion ui.Animation) func() float64 {
	from, ok := values[key]
	if !ok || math.Abs(from-target) < 1e-9 || ui.Current().Preferences().ReduceMotion {
		values[key] = target
		return func() float64 { return target }
	}
	progress := ui.Keyframes([]ui.Keyframe{{Value: 0}, {At: motion.Duration, Value: 1, Ease: motion.Ease}})
	return func() float64 {
		t := progress.Get()
		value := target
		if t < 1 {
			value = from + (target-from)*float64(t)
		}
		values[key] = value
		return value
	}
}

func (d *dashboard) counter(key string, target float64, format func(float64) string) ui.Element {
	value := tween(d.values, key, target, counterMotion)
	return ui.Text(func() string { return format(value()) }).Style(mono, s.SingleLine(true))
}

func (d *dashboard) refreshButton(key string) {
	btn := ui.ButtonBase().Style(s.Width(32), s.Height(32), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Surface.Alpha(.8)),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8), hover,
		s.Hover(s.TextColor(s.Palette.Accent), s.BorderColor(s.Palette.Accent)), s.When(d.pending, s.TextColor(s.Palette.Accent), s.BorderColor(s.Palette.Accent)))
	btn.Label(d.T("commonRefresh")).Tooltip(d.T(key)).Disabled(d.pending).OnClick(func() { d.load(true) }).Children(func() { d.refreshIcon(14) })
}

func (d *dashboard) refreshIcon(size int) {
	ui.DynamicOn(d.pending.Get, func(busy bool) {
		icon := kit.Icon("refresh-cw", size)
		if busy {
			spin := ui.Loop(time.Second, ui.Linear)
			icon.Style(ui.LivePose(func() s.Transform { return s.Transform{Rotate: 360 * spin.Get()} }))
		}
	})
}

func (d *dashboard) dialogTitle(title, subtitle string, icon func(), closePanel func()) {
	row(func() {
		ui.Box().Style(s.Width(36), s.Height(36), s.Align(s.Center), s.Justify(s.Center), s.Radius(9), s.TextColor(s.Palette.Accent),
			s.Background(s.Palette.Accent.Alpha(.1)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(.24))).Children(icon)
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Bold))
			if subtitle != "" {
				kit.Muted(subtitle)
			}
		})
		kit.IconButton("x", d.T("commonClose"), closePanel)
	})
}

func skeleton(tab int) {
	if tab == 1 {
		var pulse s.Attr
		if !ui.Current().Preferences().ReduceMotion {
			cycle := ui.Keyframes([]ui.Keyframe{{Value: 1}, {At: time.Second, Value: .5, Ease: ui.CubicBezier(.4, 0, .6, 1)}}, ui.KeyframeOptions{Repeat: ui.RepeatForever, Alternate: true})
			pulse = ui.LiveOpacity(cycle)
		}
		for _, height := range []int{228, 312} {
			ui.Box().Style(card(), s.Background(s.Palette.Surface), s.Height(height), pulse)
		}
		return
	}
	var sweep s.Attr
	if !ui.Current().Preferences().ReduceMotion {
		k := ui.Loop(1400*time.Millisecond, ui.Linear)
		sweep = s.Dynamic(func() s.Attr { return s.TranslatePercent(200*k.Get()-100, 0) })
	}
	bone := func(width s.Length, height int) {
		ui.Box().Style(s.Width(width), s.Height(height), s.Radius(min(8, height/2)), s.Background(s.Palette.Border.Alpha(.42)), s.Overflow(s.Clip)).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), sweep,
				ui.GradientFill(ui.LinearGradient{Angle: 100, Stops: []ui.GradientStop{{At: .2, Color: white.Alpha(0)}, {At: .5, Color: white.Alpha(.5)}, {At: .8, Color: white.Alpha(0)}}}))
		})
	}
	size := ui.Current().Size()
	columns := func(left, right float32) s.Attr {
		return s.Columns(func() s.TrackList {
			if size.Get().Width < 1024 {
				return s.Tracks(s.Fr(1))
			}
			return s.Tracks(s.Fr(left), s.Fr(right))
		})
	}
	base := s.Of(card(), s.Padding(16), s.Gap(12), s.BorderColor(s.Palette.Border.Alpha(.7)))
	ui.Box().Style(columns(5, 7), s.Gap(16)).Children(func() {
		ui.Column().Style(base, s.Padding(20), s.Gap(16), s.Background(kit.Colors().Card.Mix(kit.Colors().Primary, .14))).Children(func() {
			row(func() { bone(84, 12); kit.Spacer(); bone(62, 24) })
			ui.Column().Style(s.Gap(8)).Children(func() { bone(140, 30); bone(180, 11) })
			bone(s.Fill, 10)
			ui.Box().Style(s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(8)).Children(func() {
				for range 3 {
					bone(s.Percent(80), 24)
				}
			})
		})
		ui.Column().Style(base, s.Padding(20), s.Gap(16)).Children(func() {
			ui.Box().Style(summaryColumns(4), s.Gap(16), s.PaddingBottom(16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.4))).Children(func() {
				for range 4 {
					ui.Column().Style(s.Gap(8)).Children(func() { bone(66, 11); bone(88, 22) })
				}
			})
			bone(s.Fill, 10)
			ui.Box().Style(s.Columns(s.Repeat(5, s.Fr(1))), s.Gap(8)).Children(func() {
				for range 5 {
					ui.Column().Style(s.Gap(6)).Children(func() { bone(s.Percent(70), 10); bone(s.Percent(85), 14) })
				}
			})
		})
	})
	ui.Box().Style(columns(7, 5), s.Gap(16)).Children(func() {
		ui.Column().Style(base).Children(func() {
			row(func() { bone(120, 15); kit.Spacer(); bone(116, 24) })
			for range 6 {
				ui.Row().Style(s.Gap(12), s.PaddingY(6)).Children(func() {
					bone(20, 12)
					bone(s.Percent(28), 13)
					bone(s.Percent(22), 8)
					bone(s.Percent(14), 12)
					bone(s.Percent(14), 12)
				})
			}
		})
		ui.Column().Style(s.Gap(16)).Children(func() {
			ui.Column().Style(base).Children(func() {
				row(func() { bone(90, 14); kit.Spacer(); bone(104, 22) })
				ui.Box().Style(s.Columns(s.Repeat(10, s.Fr(1))), s.Align(s.End), s.Gap(8), s.Height(134)).Children(func() {
					for i := range 10 {
						bone(s.Fill, 118*(28+i*29%66)/100)
					}
				})
			})
			ui.Column().Style(base, s.Gap(10)).Children(func() {
				row(func() { bone(96, 14); kit.Spacer(); bone(56, 11) })
				for range 4 {
					ui.Row().Style(s.Gap(12), s.PaddingY(4)).Children(func() { bone(96, 12); bone(s.Percent(38), 8); bone(46, 12) })
				}
			})
		})
	})
}
