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

func Panel(body func())   { ui.Column().Style(PanelStyle).Children(body) }
func Toolbar(body func()) { ui.Row().Style(ToolbarStyle).Children(body) }
func Spacer()             { ui.Box().Style(s.Grow(1)) }
func Heading(text string) { ui.Text(text).Style(HeadingStyle) }
func Muted(text string)   { ui.Text(text).Style(MutedStyle) }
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
		panel.Label(item.title).Style(s.Width(430), s.Gap(16))
		Heading(item.title)
		if item.detail != "" {
			ui.Text(item.detail)
		}
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button(p.T("commonCancel")).OnClick(func() { p.confirm.Set(nil) }).Focus()
			ui.PrimaryButton(p.T("commonConfirm")).OnClick(func() { p.confirm.Set(nil); item.run() })
		})
	})
}
