package composer

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

// QuickSettings 与应用定制共用配置和编辑器，客户端状态由调度中枢提供。
func QuickSettings(p *kit.Page, open *ui.Signal[bool], hosts func(editPath func(string)), refresh func()) {
	c := newController(p)
	c.loadPreferences()
	c.quickDialog(open, hosts, refresh)
}

func (c *controller) quickDialog(open *ui.Signal[bool], hosts func(editPath func(string)), refresh func()) {
	section := ui.NewSignal(0)
	// 打开编辑器时换掉外层弹窗，关闭后回到原页签，避免叠加遮罩。
	ui.Show(func() bool { return c.dialog.Get() == "" }, func() {
		ui.Dialog(open, func(panel ui.Element) {
			title := c.T("composerHudDialogTitle")
			kit.StyleDialogPanel(panel, title, 864, .88)
			kit.DialogHeader(kit.DialogSpec{
				Title: title, Icon: "monitor", CloseLabel: c.T("commonClose"),
				OnClose:     func() { open.Set(false) },
				HeaderExtra: func() { ui.Show(func() bool { return section.Get() == 0 }, refresh) },
			})
			ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(14), s.Padding(0, 24, 20, 24)).Children(func() {
				kit.Segmented(section, c.T("composerHudDialogHostsSection"), c.T("composerHudDialogPrefsSection")).FillEqually().Label(title).Style(s.FontSize(13))
				motion := kit.TabMotion(section.Get)
				ui.DynamicOn(section.Get, func(tab int) {
					body := ui.ScrollView().ScrollbarStyle(kit.DialogScrollbar).Style(motion, s.MaxHeight(520), s.MinHeight(0), s.Gap(4))
					if tab == 0 {
						body.Children(func() { hosts(c.dialog.Set) })
						return
					}
					c.width = body.Size()
					body.Children(c.preferenceContent)
				})
			})
		})
	})
	ui.DialogFor(c.dialog, c.openDialog)
}
