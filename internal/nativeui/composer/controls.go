package composer

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

var (
	standard     = ui.CubicBezier(.4, 0, .2, 1)
	easeOut      = ui.CubicBezier(0, 0, .2, 1)
	gentle       = ui.CubicBezier(.42, 0, .58, 1)
	feedback     = transition(150, standard)
	toggleMotion = transition(200, easeOut)
	iconMotion   = s.Of(s.GroupHover(s.Y(-1), s.Scale(1.08)), s.GroupFocusWithin(s.Y(-1), s.Scale(1.08)),
		s.GroupPressed(s.Y(0), s.Scale(.9), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 70 * time.Millisecond, Ease: ui.CubicBezier(.2, 0, 0, 1)}})),
		transition(160, ui.CubicBezier(.2, 0, 0, 1)), s.When(reduced, s.GroupHover(), s.GroupPressed(), s.GroupFocusWithin()))
	success    = s.LightDark(s.Hex("#065f46"), s.Hex("#10b981"))
	warning    = s.LightDark(s.Hex("#92400e"), s.Hex("#f59e0b"))
	info       = s.LightDark(s.Hex("#075985"), s.Hex("#38bdf8"))
	secondary  = s.LightDark(s.Hex("#334155"), s.Hex("#cbd5e1"))
	white      = s.Hex("#ffffff")
	fineShadow = s.Shadow(s.BoxShadow{Y: 1, Color: s.RGBA(0, 0, 0, .05)})
	focusRing  = s.FocusVisible(s.Shadow(s.BoxShadow{Spread: 2, Color: s.Palette.Accent.Alpha(.45)}))
	outline    = s.Of(s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8))
	card       = s.Of(outline, s.Radius(16), s.Background(surface), s.BorderColor(s.Palette.Border.Alpha(.85)), fineShadow)
	labelStyle = s.Of(s.FontSize(13), s.LineHeight(1.5), s.FontWeight(s.Semibold))
	hintStyle  = s.Of(s.FontSize(11.5), s.LineHeight(1.625), s.TextColor(s.Palette.TextMuted))
	compact    = s.Of(s.Height(26), s.Padding(0, 8), s.Gap(4), s.FontSize(11), s.Radius(8), s.FontWeight(s.Semibold),
		s.Cursor(s.CursorPointer), s.Pressed(s.Scale(.98)), s.Disabled(s.Opacity(.4)), focusRing, feedback)
	outlined      = s.Of(compact, outline, s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong)))
	primaryButton = s.Of(compact, s.Background(primary), s.TextColor(white), fineShadow, s.Dynamic(func() s.Attr {
		return s.Of(s.Hover(s.Background(primary().Mix(white, .05))), s.Pressed(s.Background(primary().Mix(s.Hex("#000"), .05))))
	}))
	textButton   = s.Of(compact, s.TextColor(kit.TitleColor), s.Hover(s.Background(s.Palette.SurfaceHover)))
	dangerButton = s.Of(compact, outline, s.BorderColor(s.Palette.Danger.Alpha(.55)), s.TextColor(s.Palette.Danger), s.Hover(s.Background(s.Palette.Danger.Alpha(.08))))
	pillStyle    = s.Of(outline, s.Radius(99), s.Padding(2, 8), s.FontSize(10.5), s.LineHeight(1.1), s.FontWeight(s.Medium),
		s.Background(low), s.BorderColor(s.Palette.Border.Alpha(.75)), s.TextColor(s.Palette.TextMuted))
)

func primary() s.Color { return kit.Colors().Primary }
func surface() s.Color { return kit.Colors().Surface }
func low() s.Color     { return kit.Colors().Low }
func reduced() bool    { return ui.Current().Preferences().ReduceMotion }

// 与全局减少动态设置一致，连 MyGo 默认保留的颜色、透明度过渡也关掉。
func transition(ms time.Duration, ease ui.Easing) s.Attr {
	return s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: ms * time.Millisecond, Ease: ease}}), s.When(reduced, ui.Animate(nil)))
}

func tooltipArea(ms time.Duration) ui.Element {
	return ui.Themed(func() *ui.Theme {
		t := *ui.Current().Theme()
		t.TooltipDelay, t.TooltipWarm = ms*time.Millisecond, -1
		return &t
	}).Style(s.Background(s.Transparent))
}

func tooltip(anchor ui.Element, text func() string) {
	ui.TooltipBase(anchor, text, func(tip ui.Element) {
		tip.Style(s.MaxWidth(380), s.Radius(8), s.Padding(6, 10), s.Background(s.Palette.Inverse), s.TextColor(s.Palette.InverseText),
			s.BorderWidth(1), s.BorderColor(white.Alpha(.14)), s.Enter(s.Opacity(0), s.Y(5), s.Scale(.92)), s.Exit(s.Opacity(0), s.Y(2.5), s.Scale(.94)),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)}, ExitDuration: 120 * time.Millisecond, ExitEase: ui.CubicBezier(.32, 0, .67, 0), Flip: true}), s.When(reduced, ui.Animate(nil)))
		ui.Text(text).Style(s.FontSize(12), s.FontWeight(s.Medium), s.LineHeight(1.625))
	})
}

func spin(icon ui.Element) {
	turn := ui.Keyframes([]ui.Keyframe{{Value: 0}, {At: time.Second, Value: 360, Ease: ui.Linear}}, ui.KeyframeOptions{Repeat: ui.RepeatForever})
	icon.Style(ui.LivePose(ui.AnimatedPose{Rotate: turn}))
}

func activeStyle() s.Attr {
	p := kit.Colors()
	bg, hover, border := p.Lowest.Mix(p.Container, .76), p.Lowest.Mix(p.Container, .94), p.Primary.Alpha(.30)
	if ui.Current().Theme().Dark {
		bg, hover, border = p.Card.Mix(p.Container, .55), p.Card.Mix(p.Container, .78), s.Palette.Accent.Alpha(.38)
	}
	return s.Of(s.Background(bg), s.BorderColor(border), s.TextColor(p.OnContainer), s.Hover(s.Background(hover)))
}

func switchControl(value *ui.Signal[bool], label string) ui.Element {
	return ui.SwitchBase(value).Label(label).Group().Style(s.Width(38), s.Height(22), s.Radius(11), s.Cursor(s.CursorPointer),
		s.Background(s.Palette.SurfacePressed), s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong.Alpha(.42)),
		s.Dynamic(func() s.Attr { return s.Checked(s.Background(primary()), s.BorderColor(primary())) }),
		s.Disabled(s.Opacity(.5)), focusRing, toggleMotion).Children(func() {
		ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Top(2), s.Left(2), s.Width(16), s.Height(16),
			s.Radius(8), s.Background(s.Palette.BorderStrong), s.When(value, s.X(16), s.Background(white)),
			s.GroupPressed(s.ScaleX(1.25)), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, .05)}), toggleMotion)
	})
}

func separator() {
	ui.Box().Style(s.Height(12), s.Width(1), s.Background(s.Palette.Border.Alpha(.8)), s.NoShrink(true))
}

func statusBadge(text string, color s.Color) { badge(text, color, false) }

func badge(text string, color s.Color, ping bool) ui.Element {
	return ui.Row().Style(outline, fineShadow, feedback, s.Align(s.Center), s.Radius(99), s.Gap(6), s.Padding(2, 8),
		s.TextColor(color), s.Background(color.Alpha(.09)), s.BorderColor(color.Alpha(.28))).Children(func() {
		var start time.Time
		ui.Box().Style(s.Width(8), s.Height(8), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
			alpha := float32(1)
			if ping && !p.ReduceMotion() {
				if start.IsZero() {
					start = p.Now()
				}
				t := float32(p.Now().Sub(start)%(2200*time.Millisecond)) / (1100 * float32(time.Millisecond))
				alpha -= .55 * gentle(min(t, 2-t))
				p.AnimationFrame()
			}
			p.Fill(r, color.Alpha(alpha), 4)
		})
		ui.Text(text).Style(s.SingleLine(true), s.FontSize(11), s.FontWeight(s.Semibold), s.LineHeight(1.5))
	})
}

func (c *controller) settingsChip(key, summary, kind string, active, enabled bool) ui.Element {
	chip := ui.ButtonBase().Label(c.T(key)).Style(outlined, s.Height(32), s.Gap(6), s.Radius(10), s.FontSize(12), s.Padding(0, 10),
		s.NoShrink(false), s.MaxWidth(s.Fill), s.TextColor(secondary), s.Background(low), s.Disabled(s.Opacity(.6))).
		Disabled(func() bool { return !enabled || c.saving() }).OnClick(func() { c.dialog.Set(kind) })
	if active {
		chip.Style(s.Dynamic(activeStyle))
	}
	return chip.Children(func() {
		kit.Icon("sliders-horizontal", 13)
		ui.Text(c.T(key)).Style(s.SingleLine(true))
		if summary != "" {
			ui.Box().Style(s.Width(1), s.Height(12), s.Background(s.Palette.Text.Alpha(.25)))
			ui.Text(summary).Style(s.SingleLine(true), s.Font("monospace"), s.FontSize(11), s.FontWeight(s.Medium), s.Opacity(.9)).Tooltip(summary)
		}
	})
}
