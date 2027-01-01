package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	PanelStyle   = s.Of(s.Width(s.Fill), s.Padding(16), s.Gap(10), s.Background(s.Palette.Surface), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	ToolbarStyle = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true))
	MutedStyle   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	HeadingStyle = s.Of(s.FontSize(15), s.FontWeight(s.Semibold))
)

// MyGo 的加载圈在绘制时自行安排下一帧，窗口隐藏时停止绘制。
func Spinner() ui.Element { return ui.Spinner().Hidden(ui.Current().WindowHidden().Get) }

func Panel(body func())   { ui.Column().Style(PanelStyle).Children(body) }
func Toolbar(body func()) { ui.Row().Style(ToolbarStyle).Children(body) }
func Spacer()             { ui.Box().Style(s.Grow(1)) }
func Divider() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border.Alpha(.5)))
}
func Heading(text string) { ui.Text(text).Style(HeadingStyle) }
func Muted(text string)   { ui.Text(text).Style(MutedStyle) }

// StatusBadge 渲染标准圆角语义状态徽章（浅底+淡框+前景色）。
func StatusBadge(text string, tone s.Color) ui.Element {
	return ui.Text(text).Style(
		s.FontSize(11), s.FontWeight(s.Semibold), s.SingleLine(true),
		s.Padding(2, 8), s.Radius(99), s.BorderWidth(1), StatusTone(tone),
	)
}
func Empty(title, detail string) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(36, 16), s.Align(s.Center), s.Gap(8)).Children(func() {
		Heading(title)
		if detail != "" {
			Muted(detail)
		}
	})
}

func (p *Page) mountConfirmation() {
	ui.DialogFor(p.confirm, func(item *confirmation, panel ui.Element) {
		dismiss := func() { p.confirm.Set(nil) }
		icon, tone := "info", s.Palette.Accent
		if item.dangerLabel != "" {
			icon, tone = "triangle-alert", s.Palette.Danger
		}
		DialogScaffold(panel, DialogSpec{
			Title:      item.title,
			Icon:       icon,
			IconColor:  tone,
			Width:      448,
			CloseLabel: p.T("commonClose"),
			OnClose:    dismiss,
		}, func() {
			if item.detail != "" {
				ui.Text(item.detail).Selectable().Style(s.Width(s.Fill), s.FontSize(13), s.LineHeight(1.55), s.TextColor(s.Palette.Text))
			}
		}, func() {
			DialogOutlineButton(p.T("commonCancel"), "", dismiss).Focus()
			run := func() { dismiss(); item.run() }
			if item.dangerLabel != "" {
				DialogDangerButton(item.dangerLabel, "", run)
			} else {
				DialogPrimaryButton(p.T("commonConfirm"), "", run)
			}
		})
	})
}
