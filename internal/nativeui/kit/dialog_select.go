package kit

import (
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PopupSurface 返回下拉列表与浮层菜单的统一底色：浅色纯白通透、深色高一阶悬浮。
func PopupSurface() s.Color {
	c := Colors()
	if ui.Current().Theme().Dark {
		return c.Card.Mix(c.High, .55)
	}
	return c.Lowest
}

// PopupPanelStyle 统一全站下拉列表与弹出菜单的面板圆角、边框、阴影和动效。
func PopupPanelStyle() s.Attr {
	return s.Of(
		s.Padding(6), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.85)),
		s.Background(PopupSurface),
		s.Shadow(
			s.BoxShadow{Y: 12, Blur: 32, Spread: -6, Color: s.RGBA(15, 23, 42, .20)},
			s.BoxShadow{Y: 2, Blur: 8, Spread: -2, Color: s.RGBA(15, 23, 42, .06)},
		),
		PopoverMotion(),
	)
}

// DropdownOptionStyle 统一选项行的柔和悬停/聚焦态与主题色选中态，避免高饱和硬底配黑字。
func DropdownOptionStyle() s.Attr {
	return s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(0, 10), s.Gap(8), s.Radius(8),
		s.FontSize(13), s.FontWeight(s.Regular), s.TextColor(s.Palette.Text), s.Cursor(s.CursorPointer),
		s.Dynamic(func() s.Attr {
			c := Colors()
			dark := ui.Current().Theme().Dark
			focusBg := ui.Current().Theme().Text.Alpha(.055)
			checkedBg := c.Container.Alpha(.72)
			if dark {
				focusBg = s.Hex("#ffffff").Alpha(.08)
				checkedBg = c.Container.Alpha(.58)
			}
			ink := TitleColor()
			return s.Of(
				s.Hover(s.Background(focusBg)),
				s.Focused(s.Background(focusBg)),
				s.FocusVisible(s.Background(focusBg), s.BorderColor(c.Primary), s.BorderWidth(1)),
				s.Checked(s.Background(checkedBg), s.TextColor(ink), s.FontWeight(s.Semibold)),
			)
		}),
		feedback,
	)
}

func SelectTriggerStyle(open func() bool) s.Attr {
	return s.Of(
		s.Height(34), s.MinWidth(96), s.FocusVisible(s.BorderColor(s.Palette.Accent)), s.Disabled(s.Opacity(.52), s.Cursor(s.CursorDefault)), s.MaxWidth(s.Fill), s.Padding(0, 10), s.Gap(8), s.Radius(9),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.85)), s.Background(PopupSurface),
		s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.Cursor(s.CursorPointer),
		s.Dynamic(func() s.Attr {
			c := Colors()
			if open() {
				return s.Of(s.BorderColor(c.Primary), s.Background(c.Container.Alpha(.24)))
			}
			return s.Hover(s.BorderColor(s.Palette.BorderStrong), s.Background(c.Low.Mix(c.Surface, .5)))
		}),
		feedback,
	)
}

func SelectChevron(open func() bool) {
	Icon("chevron-down", 14).Style(
		s.Dynamic(func() s.Attr {
			if open() {
				return s.Of(s.Rotate(180), s.TextColor(TitleColor()))
			}
			return s.TextColor(s.Palette.TextMuted)
		}),
		feedback,
	)
}

// DialogSelect 保留原生选择器的焦点、键盘查找和读屏语义。全站统一圆角浮层与柔和选中态，长目录自动滚动。
func DialogSelect[V ui.ListValue[string]](value *ui.Signal[string], options V, name func(string) string) ui.Element {
	labelOf := func(id string) string {
		if name == nil {
			return id
		}
		return name(id)
	}
	sel := ui.SelectBase(value)
	text := func() string { return labelOf(value.Get()) }
	width := sel.Trigger.Size()
	sel.Trigger.Value(text).Style(SelectTriggerStyle(sel.Open)).Children(func() {
		ui.Text(text).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
		SelectChevron(sel.Open)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(
			PopupPanelStyle(),
			s.Width(func() s.Length { return s.Px(min(ui.Current().Size().Get().Width-20, max(180, width.Get().Width))) }),
			s.MaxHeight(286),
		)
		sel.Items(options, func(id string, item ui.Element) {
			checked := func() bool { return value.Get() == id }
			item.FocusRing(false).Style(DropdownOptionStyle()).Children(func() {
				ui.Text(func() string { return labelOf(id) }).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
				Icon("check", 14).Style(s.TextColor(TitleColor), s.NoShrink(true), s.Opacity(0), s.When(checked, s.Opacity(1)))
			})
		}).RowHeight(34).ItemLabel(labelOf).Scrollbars(false)
	}, ui.Placement{Side: ui.SideBottom, Offset: 5, EdgeMargin: 10, SwallowOutside: true})
	return sel.Trigger
}

// DialogMultiSelect 提供与 DialogSelect 视觉一致的多选下拉框。
func DialogMultiSelect[V ui.ListValue[string]](selected *ui.Signal[[]string], options V, placeholder string) ui.Element {
	sel := ui.SelectBaseMultiple(selected)
	shown := func() string {
		if v := selected.Get(); len(v) > 0 {
			return strings.Join(v, ", ")
		}
		return placeholder
	}
	width := sel.Trigger.Size()
	sel.Trigger.Value(shown).Style(SelectTriggerStyle(sel.Open)).Children(func() {
		ui.Text(shown).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Dynamic(func() s.Attr {
			if len(selected.Get()) == 0 {
				return s.TextColor(s.Palette.TextMuted)
			}
			return s.Attr{}
		})).TooltipTruncated()
		SelectChevron(sel.Open)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(
			PopupPanelStyle(),
			s.Width(func() s.Length { return s.Px(min(ui.Current().Size().Get().Width-20, max(180, width.Get().Width))) }),
			s.MaxHeight(286),
		)
		sel.Items(options, func(id string, item ui.Element) {
			checked := func() bool { return slices.Contains(selected.Get(), id) }
			item.FocusRing(false).Style(DropdownOptionStyle()).Children(func() {
				ui.Text(id).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
				Icon("check", 14).Style(s.TextColor(TitleColor), s.NoShrink(true), s.Opacity(0), s.When(checked, s.Opacity(1)))
			})
		}).RowHeight(34).ItemLabel(func(id string) string { return id }).Scrollbars(false)
	}, ui.Placement{Side: ui.SideBottom, Offset: 5, EdgeMargin: 10, SwallowOutside: true})
	return sel.Trigger
}

// MenuOptions 只传常量样式，动态主题色由 MyGo 的色板令牌解析。
func MenuOptions(width, height int, right bool) ui.PopoverMenuButtonOptions {
	align := s.Start
	if right {
		align = s.End
	}
	return ui.PopoverMenuButtonOptions{
		Placement: ui.Placement{Align: align, Offset: 5, EdgeMargin: 10, SwallowOutside: true},
		Panel: s.Of(s.MinWidth(width), s.MaxHeight(height), s.Radius(12), s.Padding(5), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.85)),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 32, Spread: -6, Color: s.RGBA(15, 23, 42, .20)}, s.BoxShadow{Y: 2, Blur: 8, Spread: -2, Color: s.RGBA(15, 23, 42, .06)}), s.Origin(0, 0), s.When(right, s.Origin(1, 0))),
		Item: s.Of(s.Radius(8), s.Padding(7, 10), s.FontSize(13), s.MinHeight(32)), Separator: s.Margin(4, 0),
	}
}

func StyleMenu(m *ui.Menu) {
	m.Style(s.Background(PopupSurface()))
	if MotionEnabled() {
		m.Style(s.Enter(s.Scale(.97), s.Opacity(0)), ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: fast}}))
	}
}
