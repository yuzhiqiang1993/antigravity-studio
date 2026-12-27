package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// DialogSelect 保留原生选择器的焦点、键盘查找和读屏语义。长目录在菜单内滚动。
func DialogSelect[V ui.ListValue[string]](value *ui.Signal[string], options V, name func(string) string) ui.Element {
	sel := ui.SelectBase(value)
	text := func() string { return name(value.Get()) }
	width := sel.Trigger.Size()
	sel.Trigger.Value(text).Style(s.Height(34), s.MinWidth(112), s.Padding(0, 10), s.Gap(8), s.Radius(9),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(func() s.Color { return Colors().Surface }),
		s.FontSize(13), s.TextColor(s.Palette.Text), s.Cursor(s.CursorPointer), s.Hover(s.BorderColor(s.Palette.BorderStrong)),
		s.When(sel.Open, s.BorderColor(s.Palette.Accent)), feedback).Children(func() {
		ui.Text(text).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
		Icon("chevron-down", 14).Style(s.TextColor(s.Palette.TextMuted), s.When(sel.Open, s.Rotate(180)), feedback)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(s.Width(func() s.Length { return s.Px(max(200, width.Get().Width)) }), s.MaxHeight(268), s.Padding(5),
			s.Radius(12), s.Background(func() s.Color { return Colors().High }), s.BorderColor(s.Palette.Border), s.BorderWidth(1),
			s.Shadow(s.BoxShadow{Y: 10, Blur: 28, Spread: -6, Color: s.RGBA(5, 15, 32, .22)}), PopoverMotion())
		sel.Items(options, func(id string, item ui.Element) {
			item.Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(0, 9), s.Gap(8), s.Radius(7),
				s.FontSize(13), s.TextColor(s.Palette.Text), s.Cursor(s.CursorPointer),
				s.Focused(s.Background(s.Palette.Text.Alpha(.07))),
				s.Checked(s.Background(s.Palette.Accent.Alpha(.12)), s.FontWeight(s.Semibold))).Children(func() {
				Icon("check", 14).Style(s.TextColor(TitleColor), s.Opacity(0), s.When(func() bool { return value.Get() == id }, s.Opacity(1)))
				ui.Text(func() string { return name(id) }).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
			})
		}).RowHeight(32).ItemLabel(name).ScrollbarStyle(DialogScrollbar).KeepScrollbars(true)
	}, ui.Placement{Side: ui.SideBottom, Offset: 5, EdgeMargin: 10, SwallowOutside: true})
	return sel.Trigger
}
