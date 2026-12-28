package kit

import (
	"slices"
	"strings"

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
				s.Checked(s.Background(checkedBg), s.TextColor(ink), s.FontWeight(s.Semibold)),
			)
		}),
		feedback,
	)
}

func selectTriggerStyle(open func() bool) s.Attr {
	return s.Of(
		s.Height(34), s.MinWidth(96), s.MaxWidth(s.Fill), s.Padding(0, 10), s.Gap(8), s.Radius(9),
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

func selectChevron(open func() bool) {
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
	sel.Trigger.Value(text).Style(selectTriggerStyle(sel.Open)).Children(func() {
		ui.Text(text).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
		selectChevron(sel.Open)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(
			PopupPanelStyle(),
			s.Width(func() s.Length { return s.Px(max(148, width.Get().Width)) }),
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
	sel.Trigger.Value(shown).Style(selectTriggerStyle(sel.Open)).Children(func() {
		ui.Text(shown).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Dynamic(func() s.Attr {
			if len(selected.Get()) == 0 {
				return s.TextColor(s.Palette.TextMuted)
			}
			return s.Attr{}
		})).TooltipTruncated()
		selectChevron(sel.Open)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(
			PopupPanelStyle(),
			s.Width(func() s.Length { return s.Px(max(180, width.Get().Width)) }),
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
