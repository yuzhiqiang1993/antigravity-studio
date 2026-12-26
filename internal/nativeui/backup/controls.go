package backup

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

func surface() s.Color { return kit.Colors().Surface }
func low() s.Color     { return kit.Colors().Low }
func variant() s.Color { return kit.Colors().VariantText }
func primaryInk() s.Color {
	t := ui.Current().Theme()
	if t.Accent == kit.Colors().Primary {
		return t.AccentText
	}
	return s.Hex("#ffffff")
}
func motionEnabled() bool { return !ui.Current().Preferences().ReduceMotion }

// MyGo 的减少动态默认仍保留颜色和透明度动画。旧版也会关闭这两项。
func transition(ms time.Duration, ease ui.Easing) s.Attr {
	return s.When(motionEnabled, ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: ms, Ease: ease}}))
}

var (
	standard       = ui.CubicBezier(.4, 0, .2, 1)
	easeOut        = ui.CubicBezier(0, 0, .2, 1)
	emphasis       = ui.CubicBezier(.2, 0, 0, 1)
	feedback       = transition(150*time.Millisecond, standard)
	noMotion       = s.When(func() bool { return !motionEnabled() }, ui.Animate(nil))
	rowFeedback    = transition(100*time.Millisecond, standard)
	switchFeedback = transition(200*time.Millisecond, easeOut)
	sheenFeedback  = transition(700*time.Millisecond, easeOut)
	secondary      = s.Of(s.FontSize(12), s.LineHeight(1.333), s.TextColor(s.LightDark(s.Hex("#475569"), s.Hex("#94a3b8"))))
	sectionTitle   = s.Of(secondary, s.FontWeight(s.Semibold))
	fieldTitle     = s.Of(s.FontSize(12), s.LineHeight(1.333), s.FontWeight(s.Semibold))
	hintStyle      = s.Of(secondary, s.FontSize(11), s.LineHeight(1.625))
	formCard       = s.Of(s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.7)), s.Background(low), s.Padding(14), s.Gap(10), s.FontSize(12))
	success        = s.LightDark(s.Hex("#065f46"), s.Hex("#10b981"))
	warningColor   = s.LightDark(s.Hex("#92400e"), s.Hex("#f59e0b"))
	inputStyle     = s.Of(s.MinWidth(0), s.Height(36), s.FontSize(13), s.Padding(0, 10), s.Radius(8), s.BorderWidth(1), s.Background(surface),
		s.BorderColor(s.Palette.Border.Alpha(.65)), s.Focused(s.BorderColor(s.Palette.Accent), s.Shadow(s.BoxShadow{Spread: 1, Color: s.Palette.Accent.Alpha(.2)})), feedback, noMotion)
)

func dot(size int, color s.Color) {
	ui.Box().Style(s.Width(size), s.Height(size), s.Radius(99), s.Background(color), s.NoShrink(true))
}

func loadingIcon() {
	ui.Show(motionEnabled, func() {
		spin := ui.Loop(time.Second, ui.Linear)
		kit.Icon("loader-circle", 16).Style(ui.LivePose(func() s.Transform { return s.Transform{Rotate: spin.Get() * 360} }))
	}, func() { kit.Icon("loader-circle", 16) })
}

func lockIcon(encrypted bool, size int) {
	if encrypted {
		kit.Icon("lock", size).Style(s.TextColor(kit.TitleColor))
	} else {
		kit.Icon("lock-open", size).Style(s.TextColor(s.Palette.TextMuted))
	}
}

func syncIcon()   { kit.Icon("refresh-cw", 14) }
func folderIcon() { kit.Icon("folder-open", 14) }

func button(label string, primary bool, icon, click func()) ui.Element {
	return busyButton(func() string { return label }, primary, icon, nil, click)
}

func busyButton(label func() string, primary bool, icon func(), busy func() bool, click func()) ui.Element {
	btn := ui.ButtonBase().Group().Label(label).OnClick(click)
	return btn.Style(s.Cursor(s.CursorPointer), s.Height(32), s.Radius(8), s.Gap(6), s.Padding(0, 12), s.FontSize(12), s.FontWeight(s.Semibold),
		s.MaxWidth(s.Fill), s.Disabled(s.Opacity(.4)), s.When(motionEnabled, s.Pressed(s.Scale(.98))), feedback, s.Dynamic(func() s.Attr {
			c := kit.Colors()
			if primary {
				return s.Of(s.Background(c.Primary), s.TextColor(primaryInk()), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, .05)}),
					s.Hover(s.Background(c.Primary.Mix(s.Hex("#ffffff"), .05))), s.Pressed(s.Background(c.Primary.Mix(s.Hex("#000000"), .05))))
			}
			return s.Of(s.BorderWidth(1), s.BorderColor(c.Border), s.TextColor(s.Palette.Text), s.Hover(s.Background(c.Card), s.BorderColor(c.VariantText.Alpha(.55))), s.Pressed(s.Background(c.Highest)))
		})).Children(func() {
		draw := func() {
			if icon != nil {
				ui.Box().Style(s.NoShrink(true), s.When(motionEnabled,
					ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: emphasis}}),
					s.GroupHover(s.Y(-1), s.Scale(1.08)),
					s.GroupPressed(s.Y(0), s.Scale(.9), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 70 * time.Millisecond, Ease: emphasis}}))), s.When(func() bool { return motionEnabled() && btn.FocusVisible() }, s.Y(-1), s.Scale(1.08))).Children(icon)
			}
		}
		if busy != nil {
			ui.Show(busy, loadingIcon, draw)
		} else {
			draw()
		}
		ui.Text(label).Style(s.SingleLine(true)).Tooltip(label)
	})
}

func textButton(label string, click func()) ui.Element {
	return ui.ButtonBase().Label(label).OnClick(click).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(kit.TitleColor), s.Cursor(s.CursorPointer), s.Hover(s.Underline(true)), s.Pressed(s.Opacity(.75)), s.MaxWidth(s.Fill)).Children(func() {
		ui.Text(label).Style(s.SingleLine(true))
	})
}

func switchTrack(value *ui.Signal[bool]) {
	ui.Row().Style(s.Width(32), s.Height(18), s.NoShrink(true), s.Radius(9), s.Padding(0, 2), switchFeedback,
		s.Background(func() s.Color {
			c := kit.Colors()
			if value.Get() {
				return c.Primary
			}
			return c.Highest
		}),
		s.When(func() bool { return !value.Get() }, s.Shadow(s.BoxShadow{Inset: true, Spread: 1, Color: outline.Alpha(.42)}))).Children(func() {
		ui.Box().Style(s.Width(14), s.Height(14), s.Radius(7), s.Background(outline), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, .12)}),
			s.Dynamic(func() s.Attr {
				if value.Get() {
					return s.Of(s.X(14), s.Background(primaryInk()))
				}
				return s.Attr{}
			}), s.When(motionEnabled, s.GroupPressed(s.ScaleX(1.25))), switchFeedback)
	})
}

func toggle(value *ui.Signal[bool], title, detail string) ui.Element {
	return ui.SwitchBase(value).Group().Label(title).Style(s.Cursor(s.CursorPointer), s.Width(s.Fill), s.Gap(12), s.Disabled(s.Opacity(.5))).Children(func() {
		ui.Column().Style(cell(1), s.Gap(1)).Children(func() {
			ui.Text(title).Style(s.FontSize(12), s.FontWeight(s.Medium), s.LineHeight(1.5))
			if detail != "" {
				ui.Text(detail).Style(hintStyle)
			}
		})
		switchTrack(value)
	})
}

func checkbox(value *ui.Signal[bool], title string) ui.Element {
	return ui.CheckboxBase(value).Group().Label(title).Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Box().Style(s.Width(16), s.Height(16), s.NoShrink(true), s.Radius(4), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1),
			s.BorderColor(s.Palette.Border.Alpha(.9)), s.Dynamic(func() s.Attr {
				if value.Get() {
					c := kit.Colors()
					return s.Of(s.Background(c.Primary), s.BorderColor(c.Primary))
				}
				return s.Attr{}
			}),
			s.GroupHover(s.BorderColor(s.Palette.Accent)), s.When(motionEnabled, s.GroupPressed(s.Scale(.9))), feedback).Children(func() {
			ui.Show(value, func() { kit.Icon("check", 12).Style(s.TextColor(primaryInk)) })
		})
		ui.Text(title).Style(s.MinWidth(0), s.FontSize(12), s.FontWeight(s.Medium), s.LineHeight(1.333))
	})
}

var (
	outline     = s.LightDark(s.Hex("#94a3b8"), s.Hex("#64748b"))
	warningInk  = s.LightDark(s.Hex("#78350f"), s.Hex("#fde68a"))
	warningFill = s.LightDark(s.Hex("#fbf2de"), s.Hex("#2c1b0d"))
	successInk  = s.LightDark(s.Hex("#064e3b"), s.Hex("#a7f3d0"))
	successFill = s.LightDark(s.Hex("#eaf4ef"), s.Hex("#092925"))
	infoInk     = s.LightDark(s.Hex("#0c4a6e"), s.Hex("#bae6fd"))
	infoFill    = s.LightDark(s.Hex("#ebf5fb"), s.Hex("#0d293e"))
	errorInk    = s.LightDark(s.Hex("#7f1d1d"), s.Hex("#fecaca"))
	errorFill   = s.LightDark(s.Hex("#fdeeee"), s.Hex("#331318"))
)

func statusColors(color s.Color) (ink, fill s.Color) {
	switch color {
	case success:
		return successInk, successFill
	case warningColor:
		return warningInk, warningFill
	case s.Palette.Danger:
		return errorInk, errorFill
	case s.Palette.TextMuted:
		return s.Palette.Text, s.Palette.Border.Alpha(.25)
	default:
		return infoInk, infoFill
	}
}

func alert(text string, color s.Color) {
	role := ui.RoleStatus
	if color == s.Palette.Danger || color == warningColor {
		role = ui.RoleAlert
	}
	ink, fill := statusColors(color)
	ui.Row().Role(role).Style(s.Align(s.Start), s.Padding(8, 10), s.Gap(8), s.Radius(12), s.BorderWidth(1), s.BorderColor(ink.Alpha(.26)), s.Background(fill), s.TextColor(ink)).Children(func() {
		switch color {
		case s.Palette.Danger:
			kit.Icon("circle-alert", 14).Style(s.MarginTop(2))
		case success:
			kit.Icon("circle-check", 14).Style(s.MarginTop(2))
		case warningColor:
			kit.Icon("triangle-alert", 14).Style(s.MarginTop(2))
		default:
			kit.Icon("info", 14).Style(s.MarginTop(2))
		}
		ui.Text(text).Style(cell(1), s.FontSize(11), s.LineHeight(1.625), s.When(color == s.Palette.Danger, s.MaxLines(4))).Tooltip(text)
	})
}
