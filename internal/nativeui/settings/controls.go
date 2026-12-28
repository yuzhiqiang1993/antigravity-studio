package settings

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func primary() s.Color     { return kit.Colors().Primary }
func surface() s.Color     { return kit.Colors().Surface }
func variantText() s.Color { return kit.Colors().VariantText }
func motionEnabled() bool  { return !ui.Current().Preferences().ReduceMotion }

func transition(ms int, curve ui.Easing) s.Attr {
	return s.When(motionEnabled, ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: time.Duration(ms) * time.Millisecond, Ease: curve}, Colors: true, Pose: true, Opacity: true}))
}

var (
	feedback   = transition(150, ui.CubicBezier(.4, 0, .2, 1))
	tileMotion = transition(200, ui.CubicBezier(.22, 1, .36, 1))
	line       = s.Of(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(s.Palette.Border.Alpha(.55)))
	frame      = s.Of(s.Width(s.Fill), s.MinWidth(0), s.Radius(16), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.75)), s.Background(surface))
	caption    = s.Of(s.FontSize(12), s.LineHeight(1.375), s.TextColor(variantText))
	fieldStyle = s.Of(s.Height(32), s.MaxWidth(s.Fill), s.FontSize(12), s.Padding(0, 10), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.65)), s.Background(surface), s.Focused(s.BorderColor(s.Palette.Accent)), feedback)
	outline    = s.Of(s.Height(32), s.Gap(6), s.Radius(8), s.Padding(0, 12), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.75)), s.Background(surface),
		s.Dynamic(func() s.Attr { return s.Hover(s.BorderColor(s.Palette.Accent), s.TextColor(kit.TitleColor())) }), s.Pressed(s.Scale(.98)), feedback)
	filled = s.Of(s.Height(32), s.Gap(4), s.Padding(0, 14), s.Radius(8), s.FontWeight(s.Semibold), s.FontSize(12), kit.PrimaryFillStyle(), s.Pressed(s.Scale(.98)), feedback)
)

// 只同步控件值。配置事件和保存回读都不销毁控件，OnChange 只提交用户操作。
func follow[T comparable](read func() T) *ui.Signal[T] {
	var zero T
	v := ui.NewSignal(zero)
	ui.Watch(read, func(next, _ T) { v.Set(next) })
	return v
}

func button(icon, label string, style s.Attr, click func()) ui.Element {
	return ui.ButtonBase().Label(label).Style(style, s.Cursor(s.CursorPointer), s.MaxWidth(s.Fill)).OnClick(click).Children(func() {
		if icon != "" {
			kit.Icon(icon, 13)
		}
		ui.Text(label).Style(s.SingleLine(true))
	})
}

func iconBox(name string, box, size int) {
	ui.Box().Style(s.Size(box), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(8), s.Background(func() s.Color { return primary().Alpha(.10) }), s.TextColor(s.Palette.Accent)).Children(func() { kit.Icon(name, size) })
}

func divider() { ui.Box().Style(line, s.MarginY(4)) }

// 断点使用滚动区的实际内容宽度，跟随侧栏折叠与窗口缩放。
func (e *editor) grid(gap, two, four int, children func()) ui.Element {
	size := e.size
	return ui.Box().Style(s.Width(s.Fill), s.Gap(gap), s.Columns(func() s.TrackList {
		width := size.Get().Width
		n := 1
		if four > 0 && width >= float32(four) {
			n = 4
		} else if width >= float32(two) {
			n = 2
		}
		return s.Repeat(n, s.Fr(1))
	})).Children(children)
}

func (e *editor) panel(icon, title, subtitle string, padding, gap int, trailing, body func()) {
	ui.Column().Style(frame).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(14, 20), s.Wrap(true), s.GapX(16), s.GapY(8), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.GapX(10), s.GapY(2), s.MaxWidth(s.Fill)).Children(func() {
				iconBox(icon, 24, 15)
				ui.Text(e.T(title)).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.LetterSpacing(-.35))
				if subtitle != "" {
					ui.Text(e.T(subtitle)).Style(caption)
				}
			})
			if trailing != nil {
				ui.Row().Style(s.MarginLeft(s.AutoMargin), s.Align(s.Center), s.Wrap(true), s.Gap(6), s.MaxWidth(s.Fill)).Children(trailing)
			}
		})
		ui.Box().Style(line)
		ui.Column().Style(s.Width(s.Fill), s.Gap(gap), s.Padding(padding)).Children(body)
	})
}

func textPair(title, detail string) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
		ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.LineHeight(1.375))
		if detail != "" {
			ui.Text(detail).Style(caption)
		}
	})
}

func row(title, detail string, controls func()) { settingRow("", title, detail, controls) }

func settingRow(icon, title, detail string, controls func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.GapX(16), s.GapY(10), s.Wrap(true)).Children(func() {
		ui.Row().Style(s.Basis(200), s.Grow(1), s.Align(s.Center), s.Gap(12)).Children(func() {
			if icon != "" {
				kit.Icon(icon, 16).Style(s.TextColor(s.Palette.Accent))
			}
			textPair(title, detail)
		})
		ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.MaxWidth(s.Fill), s.MarginLeft(s.AutoMargin), s.Justify(s.End), s.Gap(8)).Children(controls)
	})
}

func tile(icon, title, detail string, controls func()) {
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Radius(10), s.Padding(12, 14), s.Justify(s.Center),
		s.Background(func() s.Color { return kit.Colors().Low })).Children(func() {
		settingRow(icon, title, detail, controls)
	})
}

func (e *editor) flag(icon, key, desc string, ptr func(*model.AppConfig) *bool) {
	value := follow(func() bool { return *ptr(e.preview()) })
	kit.SwitchTile(value, icon, e.T(key), e.T(desc)).Disabled(e.locked).OnChange(func() {
		e.submit(field(e.preview(), ptr, value.Peek()))
	})
}

func (e *editor) segments(label string, current func() string, values, labels []string, choose func(string)) *ui.ChoiceElement {
	v := follow(func() int { return max(0, slices.Index(values, current())) })
	control := kit.Segmented(v, labels...)
	control.Label(label).Style(s.MaxWidth(s.Fill), s.Padding(4), s.Wrap(true), s.Gap(0)).Disabled(e.locked).DimDisabled(false).OnChange(func() { choose(values[v.Peek()]) })
	for i := range labels {
		control.Choice(i).Style(s.MinHeight(22), s.Height(22), s.Padding(0, 10), s.FontSize(12))
	}
	return control
}
