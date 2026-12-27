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

func tonalButton(c kit.Scheme) s.Attr {
	return s.Dynamic(func() s.Attr {
		strength := float32(.95)
		if ui.Current().Theme().Dark {
			strength = 1.10
		}
		return s.Of(s.Background(c.Container), s.TextColor(c.OnContainer),
			s.Hover(s.Background(brightness(c.Container, strength)), s.TextColor(brightness(c.OnContainer, strength))),
			s.Pressed(s.Background(brightness(c.Container, .90)), s.TextColor(brightness(c.OnContainer, .90))))
	})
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

func textButton() s.Attr {
	return s.Of(s.Height(30), s.Padding(0, 7), s.FontSize(13), s.Gap(5), s.TextColor(kit.TitleColor()),
		s.Hover(s.Background(kit.Colors().High)))
}

func smallAction(label string) ui.Element {
	return action(textButton(), nil).Label(label).Children(func() { ui.Text(label).Style(s.NoWrap(true)) })
}

func spinner(size int) {
	progress := ui.Loop(time.Second, ui.Linear)
	kit.Icon("loader-circle", size).Style(s.Rotate(func() float32 { return progress.Get() * 360 }))
}

func skillBox(box *ui.Signal[bool], name string) ui.Element {
	return kit.Checkbox(box, name).DimDisabled(false).Style(s.FontWeight(s.Medium), s.Disabled(s.Opacity(.45)))
}
