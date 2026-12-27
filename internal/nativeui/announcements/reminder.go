package announcements

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (b *inbox) reminder(item model.StudioAnnouncement, panel ui.Element, closePopup func()) {
	p := b.p
	label := p.T("announcementDialogTitle")
	kit.StyleDialogPanel(panel, label, 600, .82)
	kit.DialogHeader(kit.DialogSpec{Title: label, Icon: "megaphone", CloseLabel: p.T("commonClose"), OnClose: closePopup})
	detail(p, item, nil, func() { b.mark(item) }, closePopup)
	kit.DialogFooter(true, func() {
		ui.ButtonBase().Label(label+" →").Style(s.NoShrink(false), s.MinWidth(0), s.Gap(4), s.Cursor(s.CursorPointer),
			s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(kit.TitleColor), s.Hover(s.Underline(true))).OnClick(func() {
			b.selected.Set(item.ID)
			closePopup()
			p.Navigate("announcements")
		}).Children(func() {
			ui.Text(label).Style(s.SingleLine(true))
			kit.Icon("arrow-right", 13)
		})
		kit.DialogPrimaryButton(p.T("commonGotIt"), "", closePopup).Focus()
	})
}
