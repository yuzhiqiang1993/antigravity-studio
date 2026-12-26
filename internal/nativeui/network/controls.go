package network

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

func primary() s.Color     { return kit.Colors().Primary }
func surface() s.Color     { return kit.Colors().Surface }
func low() s.Color         { return kit.Colors().Low }
func variantText() s.Color { return kit.Colors().VariantText }
func motionEnabled() bool  { return !ui.Current().Preferences().ReduceMotion }

func transition(ms int, curve ui.Easing) s.Attr {
	return s.When(motionEnabled, ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: time.Duration(ms) * time.Millisecond, Ease: curve}, Colors: true, Pose: true, Opacity: true}))
}

var (
	standard   = ui.CubicBezier(.4, 0, .2, 1)
	feedback   = transition(150, standard)
	cardEnter  = s.Of(s.When(motionEnabled, s.Enter(s.Y(12), s.Scale(.98), s.Opacity(0))), transition(240, ui.CubicBezier(.2, 0, 0, 1)))
	hairline   = s.Of(s.Height(1), s.NoShrink(true), s.Background(s.Palette.Border.Alpha(.55)))
	caption    = s.Of(s.FontSize(12), s.LineHeight(1.625), s.TextColor(variantText))
	hint       = s.Of(caption, s.FontSize(11))
	smallTitle = s.Of(s.FontWeight(s.Semibold), s.FontSize(12), s.TextColor(s.Palette.Text))
	plain      = s.Of(s.TextColor(kit.TitleColor), s.Hover(s.Background(s.Palette.Accent.Alpha(.08))))
	outline    = s.Of(s.Background(surface), s.TextColor(s.Palette.TextMuted), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.75)), s.Hover(s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.Accent)))
	filled     = s.Of(s.Background(primary), s.TextColor(s.Hex("#ffffff")), s.Hover(s.Opacity(.9)))
	tile       = s.Of(s.MinWidth(0), s.Radius(12), s.Padding(10, 12), s.Gap(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.7)), s.Background(low))
	field      = s.Of(s.Height(30), s.MinWidth(0), s.Padding(0, 8), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.45) }), s.FontSize(12), s.Focused(s.BorderColor(s.Palette.Accent)), feedback)
)

func grid(threshold, gap int, body func()) {
	area := ui.Box().Style(s.Width(s.Fill), s.Gap(gap))
	size := area.Size()
	area.Style(s.Columns(func() s.TrackList {
		if size.Get().Width < float32(threshold) {
			return s.Repeat(1, s.Fr(1))
		}
		return s.Repeat(2, s.Fr(1))
	})).Children(body)
}

func iconBox(icon string, box, size int) {
	ui.Box().Style(s.Size(box), s.NoShrink(true), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Background(func() s.Color { return primary().Alpha(.10) }), s.TextColor(kit.TitleColor)).Children(func() { kit.Icon(icon, size) })
}

func panel(icon, title string, size int, trailing, body func()) {
	top, gap := 20, 8
	if size == 18 {
		top, gap = 16, 12
	}
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Radius(16), s.Background(surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.75))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(14, 20), s.GapX(16), s.GapY(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Row().Style(s.MaxWidth(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				iconBox(icon, 24, size)
				ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.LetterSpacing(-.35))
			})
			if trailing != nil {
				ui.Row().Style(s.MarginLeft(s.AutoMargin), s.MaxWidth(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(8)).Children(trailing)
			}
		})
		ui.Divider().Style(hairline)
		ui.Column().Style(s.Width(s.Fill), s.Padding(top, 20, 20), s.Gap(gap)).Children(body)
	})
}

func loader(size int) {
	hidden := ui.Current().WindowHidden()
	ui.Show(func() bool { return !hidden.Get() && motionEnabled() }, func() {
		turn := ui.Loop(time.Second, ui.Linear)
		kit.Icon("loader-circle", size).Style(ui.LivePose(func() s.Transform { return s.Transform{Rotate: 360 * turn.Get()} }))
	}, func() { kit.Icon("loader-circle", size) })
}

func action(icon, label string, style s.Attr, click func()) ui.Element {
	return ui.ButtonBase().Label(label).OnClick(click).Style(s.Height(28), s.MaxWidth(s.Fill), s.FontSize(12), s.FontWeight(s.Semibold), s.Radius(8), s.Gap(6), s.Padding(0, 12), s.Pressed(s.Scale(.98)), s.Disabled(s.Opacity(.5)), feedback, style).Children(func() {
		if icon == "loader-circle" {
			loader(12)
		} else if icon != "" {
			kit.Icon(icon, 12)
		}
		ui.Text(label).Style(s.SingleLine(true))
	})
}

func dot(size int, color s.Color) {
	ui.Box().Style(s.Size(size), s.NoShrink(true), s.Radius(20), s.Background(color))
}

// 沿用 WebView 的状态容器文字色，让浅色底上的小字与状态点分别着色。
func statusText(color s.Color) s.Color {
	switch color {
	case s.Palette.Success:
		return s.LightDark(s.Hex("#064e3b"), s.Hex("#a7f3d0"))
	case s.Palette.Warning:
		return s.LightDark(s.Hex("#78350f"), s.Hex("#fde68a"))
	case s.Palette.Danger:
		return s.LightDark(s.Hex("#7f1d1d"), s.Hex("#fecaca"))
	default:
		return color
	}
}

func tone(color s.Color) s.Attr {
	return s.Of(s.BorderWidth(1), s.BorderColor(color.Alpha(.27)), s.Background(color.Alpha(.09)), s.TextColor(statusText(color)))
}

func badge(label string, color s.Color) {
	ui.Text(label).Style(tone(color), s.Padding(2, 8), s.Radius(20), s.FontSize(10.5), s.FontWeight(s.Semibold), s.SingleLine(true), s.MaxWidth(s.Fill))
}

func note(icon, text string, color s.Color) {
	ui.Row().Style(tile, tone(color), s.Align(s.Center)).Children(func() {
		if icon == "loader-circle" {
			loader(14)
		} else {
			kit.Icon(icon, 14)
		}
		ui.Text(text).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11.5), s.LineHeight(1.45))
	})
}

func dialogHeader(icon, title, subtitle string, open *ui.Signal[bool], closeLabel string) {
	ui.Row().Style(s.Gap(12), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		iconBox(icon, 36, 20)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Bold))
			ui.Text(subtitle).Style(caption, s.LineHeight(1.375), s.MaxLines(3))
		})
		kit.IconButton("x", closeLabel, func() { open.Set(false) })
	})
}

func toggle(value *ui.Signal[bool], title string, wide bool, disabled func() bool, change func()) {
	w, h, d, x := 38, 22, 16, 3
	if wide {
		w, h, d, x = 44, 24, 20, 2
	}
	motion := transition(200, ui.CubicBezier(0, 0, .2, 1))
	ui.SwitchBase(value).Label(title).Group().Disabled(disabled).OnChange(change).Style(s.Width(w), s.Height(h), s.Radius(12), s.Align(s.Center), s.Background(func() s.Color {
		if value.Get() {
			return primary()
		}
		return kit.Colors().Highest
	}), motion).Children(func() {
		ui.Box().Style(s.Size(d), s.Radius(10), s.X(x), s.Background(s.Palette.BorderStrong), s.When(wide, s.Background(s.Hex("#ffffff"))), s.When(value, s.X(w-x-d), s.Background(s.Hex("#ffffff"))), s.GroupPressed(s.ScaleX(1.18)), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, .08)}), motion)
	})
}
