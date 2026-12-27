package kit

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	optionMotion = s.When(motionEnabled, ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: fast}, Colors: true, Pose: true,
	}))
	optionFocus = s.FocusVisible(s.Shadow(s.BoxShadow{Spread: 2, Color: s.Palette.Accent.Alpha(.48)}))
)

// SwitchTrack 只绘制状态。已有可点击的父控件负责焦点、键盘和读屏，避免嵌套交互。
func SwitchTrack(on func() bool) {
	ui.Box().IgnoreInput(true).Style(s.Width(34), s.Height(20), s.NoShrink(true), s.Radius(10),
		s.Background(s.Palette.SurfacePressed), s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong.Alpha(.65)),
		s.GroupHover(s.BorderColor(s.Palette.Accent)), optionMotion,
		s.Dynamic(func() s.Attr {
			color := Colors().Primary
			return s.When(on, s.Background(color), s.BorderColor(color))
		})).Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Top(2), s.Left(2), s.Size(14), s.Radius(7),
			s.Background(s.Palette.TextMuted), s.When(on, s.X(14), s.Background(s.Hex("#ffffff"))),
			s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, .14)}),
			s.When(motionEnabled, s.GroupPressed(s.ScaleX(1.14))), optionMotion)
	})
}

// Switch 表示单独启停、立即生效的操作。保存与确认由调用方处理。
func Switch(value *ui.Signal[bool], label string) ui.Element {
	return ui.SwitchBase(value).Label(label).Group().Style(s.Height(26), s.NoShrink(true), s.Align(s.Center),
		s.Radius(10), s.Cursor(s.CursorPointer), optionFocus).Children(func() { SwitchTrack(value.Get) })
}

func CheckMark(on func() bool) {
	ui.Box().IgnoreInput(true).Style(s.NoShrink(true), s.Size(16), s.Radius(5), s.Align(s.Center), s.Justify(s.Center),
		s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong), s.Background(s.Palette.Surface),
		s.GroupHover(s.BorderColor(s.Palette.Accent)), optionMotion,
		s.Dynamic(func() s.Attr {
			fill, ink := primaryButtonColors(ui.Current().Theme(), Colors().Primary)
			return s.Of(s.TextColor(ink), s.When(on, s.Background(fill), s.BorderColor(fill)))
		})).Children(func() {
		Icon("check", 12).Style(s.When(func() bool { return !on() }, s.Opacity(0)))
	})
}

// Checkbox 的标题也可点击。表格中只绘制勾选框时，调用方用 Label 提供可访问名称。
func Checkbox(value *ui.Signal[bool], label string) ui.Element {
	return ui.CheckboxBase(value).Label(label).Group().Style(s.Align(s.Center), s.Gap(7), s.MinWidth(0),
		s.Cursor(s.CursorPointer), s.Radius(5), optionFocus).Children(func() {
		CheckMark(value.Get)
		if label != "" {
			ui.Text(label).Style(s.MinWidth(0), s.LineHeight(1.42))
		}
	})
}

// CheckCard 让一整项成为单个勾选目标。卡片内不放其他按钮或输入框。
func CheckCard(value *ui.Signal[bool], title string) ui.Element {
	return ui.CheckboxBase(value).Label(title).Group().Style(optionCard, s.Gap(10), s.Padding(10, 12))
}

var optionCard = s.Of(s.MinWidth(0), s.Align(s.Center), s.Radius(10), s.BorderWidth(1),
	s.BorderColor(s.Palette.Border.Alpha(.7)), s.Background(func() s.Color { return Colors().Low }),
	s.Checked(s.Background(s.Palette.Accent.Alpha(.065)), s.BorderColor(s.Palette.Accent.Alpha(.34))),
	s.Hover(s.BorderColor(s.Palette.Accent.Alpha(.64))), s.Cursor(s.CursorPointer), optionFocus, optionMotion)

func SwitchTile(value *ui.Signal[bool], icon, title, detail string) ui.Element {
	return settingTile(ui.SwitchBase(value), icon, title, detail, func() { SwitchTrack(value.Get) })
}

func CheckTile(value *ui.Signal[bool], icon, title, detail string) ui.Element {
	return settingTile(ui.CheckboxBase(value), icon, title, detail, func() { CheckMark(value.Get) })
}

func settingTile(control ui.Element, icon, title, detail string, indicator func()) ui.Element {
	return control.Label(title).Group().Style(optionCard, s.Width(s.Fill), s.Padding(12, 14), s.Gap(12)).Children(func() {
		if icon != "" {
			Icon(icon, 16).Style(s.TextColor(s.Palette.TextMuted), s.AlignSelf(s.Start), s.MarginTop(2))
		}
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.AlignSelf(s.Start), s.Gap(3), s.LineHeight(1.4)).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Semibold))
			if detail != "" {
				ui.Text(detail).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			}
		})
		indicator()
	})
}
