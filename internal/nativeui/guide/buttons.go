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
		s.Height(32), s.Padding(0, 12), s.Gap(6), s.Radius(8), s.FontSize(12.5), s.FontWeight(s.Medium),
		s.Cursor(s.CursorPointer), s.MaxWidth(s.Fill), s.When(moving, buttonMotion), s.Pressed(s.Scale(.98)), s.Disabled(s.Opacity(.4), s.Cursor(s.CursorNotAllowed)), face)
}

func tonalButton(c kit.Scheme) s.Attr {
	return s.Dynamic(func() s.Attr {
		strength := float32(.95)
		if ui.Current().Theme().Dark {
			strength = 1.10
		}
		return s.Of(s.FontWeight(s.Semibold), s.Background(c.Container), s.TextColor(c.OnContainer),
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

// 辅助工具链接保持低视觉权重，避免与主动作和状态胶囊争夺注意力。
func mutedLinkButton() s.Attr {
	return s.Dynamic(func() s.Attr {
		hoverBg := ui.Current().Theme().Text.Alpha(.06)
		if ui.Current().Theme().Dark {
			hoverBg = s.Hex("#ffffff").Alpha(.08)
		}
		return s.Of(
			s.Height(28), s.Padding(0, 8), s.Radius(7), s.FontSize(12), s.FontWeight(s.Medium), s.Gap(5),
			s.TextColor(s.Palette.TextMuted),
			s.Hover(s.Background(hoverBg), s.TextColor(s.Palette.Text)),
		)
	})
}

// 待更新或待同步项使用克制的柔主题胶囊，区分于低频外链且不抢实心主按钮焦点。
func accentChipButton() s.Attr {
	return s.Dynamic(func() s.Attr {
		c := kit.Colors()
		bg, hover, border := c.Container.Alpha(.52), c.Container.Alpha(.82), c.Primary.Alpha(.20)
		if ui.Current().Theme().Dark {
			bg, hover, border = s.Palette.Accent.Alpha(.13), s.Palette.Accent.Alpha(.22), s.Palette.Accent.Alpha(.28)
		}
		ink := kit.TitleColor()
		return s.Of(
			s.Height(26), s.Padding(0, 9), s.Radius(7), s.FontSize(12), s.FontWeight(s.Medium), s.Gap(5),
			s.BorderWidth(1), s.BorderColor(border), s.Background(bg), s.TextColor(ink),
			s.Hover(s.Background(hover), s.TextColor(ink)),
		)
	})
}

func smallAction(label string) ui.Element {
	return action(mutedLinkButton(), nil).Label(label).Children(func() { ui.Text(label).Style(s.NoWrap(true)) })
}

func spinner(size int) {
	progress := ui.Loop(time.Second, ui.Linear)
	kit.Icon("loader-circle", size).Style(s.Rotate(func() float32 { return progress.Get() * 360 }))
}

func skillBox(box *ui.Signal[bool], name string) ui.Element {
	return kit.Checkbox(box, name).DimDisabled(false).Style(s.FontWeight(s.Medium), s.Disabled(s.Opacity(.45)))
}
