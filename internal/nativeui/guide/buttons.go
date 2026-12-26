package guide

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

var (
	disclosure = s.Of(s.NoShrink(true), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut}}),
		s.Enter(s.Collapse(true)), s.Exit(s.Collapse(true)))
	wrap         = s.Of(s.Wrap(true), s.Justify(s.SpaceBetween))
	standard     = ui.CubicBezier(.4, 0, .2, 1)
	fast         = ui.CubicBezier(.2, 0, 0, 1)
	buttonMotion = transition(150, standard)
	easeOut      = ui.CubicBezier(0, 0, .2, 1)
	switchMotion = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: easeOut}, Pose: true})
	iconFeedback = s.Of(
		transition(160, fast),
		s.GroupHover(s.Y(-1), s.Scale(1.08)),
		s.GroupPressed(s.Y(0), s.Scale(.9), transition(70, fast)))
)

func iconMotion(button ui.Element) s.Attr {
	return s.Dynamic(func() s.Attr {
		if !moving() {
			return s.Attr{}
		}
		if button.FocusVisible() {
			return s.Of(iconFeedback, s.Y(-1), s.Scale(1.08))
		}
		return iconFeedback
	})
}

func moving() bool { return !ui.Current().Preferences().ReduceMotion }

func transition(ms time.Duration, ease ui.Easing) s.Attr {
	return ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: ms * time.Millisecond, Ease: ease},
		Colors: true, Pose: true, Opacity: true})
}

// 旧按钮使用 CSS brightness，直接缩放 sRGB 分量。
func brightness(c s.Color, factor float32) s.Color {
	adjust := func(v uint8) uint8 { return uint8(min(255, float32(v)*factor+.5)) }
	return s.RGB(adjust(c.R), adjust(c.G), adjust(c.B))
}

func action(face s.Attr, click func()) ui.Element {
	button := ui.ButtonBase().Group().DimDisabled(false)
	if click != nil {
		button.OnClick(click)
	}
	return button.Style(
		s.Height(32), s.Padding(0, 12), s.Gap(6), s.Radius(8), s.FontSize(12), s.FontWeight(s.Semibold),
		s.Cursor(s.CursorPointer), s.MaxWidth(s.Fill), s.When(moving, buttonMotion), s.Pressed(s.Scale(.98)), s.Disabled(s.Opacity(.4), s.Cursor(s.CursorNotAllowed)), face)
}

func primaryButton(c kit.Scheme) s.Attr {
	return s.Of(s.Background(c.Primary), s.TextColor(s.Palette.AccentText),
		s.Shadow(s.BoxShadow{Y: 1, Color: s.RGBA(0, 0, 0, .05)}),
		s.Hover(s.Background(brightness(c.Primary, 1.05))), s.Pressed(s.Background(brightness(c.Primary, .95))))
}

func tonalButton(c kit.Scheme, star bool) s.Attr {
	return s.Dynamic(func() s.Attr {
		dark := ui.Current().Theme().Dark
		bg, hover, strength := c.Container, c.Container, float32(.95)
		if dark {
			strength = 1.10
		}
		var border s.Attr
		if star {
			line := c.Primary.Alpha(.30)
			bg, hover = c.Lowest.Mix(bg, .76), c.Lowest.Mix(hover, .94)
			if dark {
				bg, hover = c.Card.Mix(c.Container, .55), c.Card.Mix(c.Container, .78)
				line = kit.TitleColor().Alpha(.38)
			}
			border = s.Of(s.BorderWidth(1), s.BorderColor(line))
		}
		return s.Of(border, s.Background(bg), s.TextColor(c.OnContainer),
			s.Hover(s.Background(brightness(hover, strength)), s.TextColor(brightness(c.OnContainer, strength))),
			s.Pressed(s.Background(brightness(hover, .90)), s.TextColor(brightness(c.OnContainer, .90))))
	})
}

func neutralButton(c kit.Scheme) s.Attr {
	return s.Of(s.Background(c.Card), s.TextColor(surfaceText(c)), s.BorderWidth(1), s.BorderColor(c.Border),
		s.Hover(s.Background(c.High), s.BorderColor(outline(c))), s.Pressed(s.Background(c.Highest)))
}

func surfaceText(c kit.Scheme) s.Color {
	switch c.Surface {
	case s.Hex("#fffafb"):
		return s.Hex("#1c1917")
	case s.Hex("#f6fbf8"):
		return s.Hex("#064e3b")
	}
	return s.Palette.Text
}

// 共用色板只暴露 outlineVariant。按内置色板的边框映射对应的 outline。
func outline(c kit.Scheme) s.Color {
	switch c.Border {
	case s.Hex("#cbd5e1"):
		return s.Hex("#94a3b8")
	case s.Hex("#475569"):
		return s.Hex("#64748b")
	case s.Hex("#e2d0d5"):
		return s.Hex("#a8a29e")
	case s.Hex("#5e2734"):
		return s.Hex("#883849")
	case s.Hex("#cbddd4"):
		return s.Hex("#5f947a")
	case s.Hex("#2b5740"):
		return s.Hex("#3d7d5c")
	case s.Hex("#354e7d"):
		return s.Hex("#4c6dab")
	}
	return c.Border.Mix(c.VariantText, .42)
}

func textButton() s.Attr {
	return s.Of(s.Height(26), s.Padding(0, 8), s.FontSize(11), s.Gap(4), s.TextColor(kit.TitleColor()),
		s.Hover(s.Background(kit.Colors().High)))
}

func smallAction(label string) ui.Element {
	return action(textButton(), nil).Label(label).Children(func() { ui.Text(label).Style(s.NoWrap(true)) })
}

func spinner(size int) {
	progress := ui.Loop(time.Second, ui.Linear)
	kit.Icon("loader-circle", size).Style(s.Rotate(func() float32 { return progress.Get() * 360 }))
}

func (g *guide) controlSwitch(enabled bool) ui.Element {
	c := kit.Colors()
	position := g.switchPosition.Get
	thumb := outline(c)
	return ui.SwitchBase(ui.NewSignal(enabled)).Group().Style(s.Width(38), s.Height(22), s.Radius(11), s.Cursor(s.CursorPointer),
		s.Background(func() s.Color { return c.Highest.Mix(c.Primary, position()) }),
		s.When(!enabled, s.Shadow(s.BoxShadow{Inset: true, Spread: 1, Color: thumb.Alpha(.42)}))).Children(func() {
		ui.Box().Style(s.Size(16), s.X(func() float32 { return 3 + 16*position() })).Children(func() {
			ui.Box().Style(s.Size(16), s.Radius(8), s.GroupPressed(s.ScaleX(1.25)), s.When(moving, switchMotion),
				s.Background(func() s.Color { return thumb.Mix(ui.Current().Theme().AccentText, position()) }),
				s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, .05)}))
		})
	})
}

func skillBox(box *ui.Signal[bool], name string) ui.Element {
	c := kit.Colors()
	return ui.CheckboxBase(box).Label(name).Group().DimDisabled(false).Style(s.Gap(8), s.MinWidth(0), s.Cursor(s.CursorPointer),
		s.Disabled(s.Opacity(.45))).Children(func() {
		ui.Box().Style(s.Size(16), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(4),
			s.BorderWidth(1), s.BorderColor(c.Border.Alpha(.9)), s.When(moving, buttonMotion), s.GroupPressed(s.Scale(.9)),
			s.Dynamic(func() s.Attr {
				if !box.Get() {
					return s.GroupHover(s.BorderColor(brightness(c.Border, 1.05).Alpha(.9)))
				}
				hover := brightness(c.Primary, 1.05)
				return s.Of(s.Background(c.Primary), s.BorderColor(c.Primary), s.GroupHover(s.Background(hover), s.BorderColor(hover)))
			})).Children(func() {
			ui.Show(box, func() { kit.Icon("check", 12).Style(s.TextColor(s.Palette.AccentText)) })
		})
		ui.Text(name).Style(s.MinWidth(0), s.FontWeight(s.Medium))
	})
}
