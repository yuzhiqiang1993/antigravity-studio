package settings

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

// SelectBase 保留原生焦点、键盘查找和选中语义。分组标题只影响菜单显示，不参与选值。
func picker(value *ui.Signal[string], label, icon string, ids []string, name func(string) string, sources map[string]string, width, height float32) ui.Element {
	sel := ui.SelectBase(value)
	text := func() string { return name(value.Get()) }
	model := icon == "bot" || icon == "sparkles"
	sel.Trigger.Label(label).Value(text).Tooltip(text).Style(fieldStyle, s.Gap(6), s.Cursor(s.CursorPointer), s.FontWeight(s.Medium),
		s.Pressed(s.Opacity(.9)), s.Hover(s.BorderColor(s.Palette.BorderStrong)), s.Dynamic(func() s.Attr {
			c := kit.Colors()
			if !sel.Open() {
				if model {
					return s.Background(c.Variant.Alpha(.55))
				}
				return s.Background(c.Card.Alpha(.8))
			}
			if model {
				return s.Of(s.Background(c.High), s.BorderColor(c.Primary))
			}
			return s.Of(s.Background(c.Container), s.BorderColor(c.Primary), s.TextColor(c.OnContainer), s.FontWeight(s.Semibold))
		})).Children(func() {
		if icon != "" {
			kit.Icon(icon, 12).Style(s.TextColor(s.Palette.Accent))
		}
		ui.Text(text).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.When(model, s.Font("monospace"), s.FontSize(11)))
		kit.Icon("chevron-down", 13).Style(s.Opacity(.7), s.When(sel.Open, s.Rotate(180)), kit.Transition(200, ui.CubicBezier(.4, 0, .2, 1)))
	})
	sel.Popup(func(panel ui.Element) {
		menuStyle(panel, width, height)
		itemName := func(id string) string {
			if source := sources[id]; source != "" && len(ids) <= 50 {
				return strings.TrimPrefix(name(id), "["+source+"] ")
			}
			return name(id)
		}
		draw := func(id string, item ui.Element) {
			item.FocusRing(false).Label(itemName(id)).Tooltip(name(id)).Style(kit.DropdownOptionStyle(), s.MinHeight(32), s.Padding(6, 10), s.FontSize(12.5)).Children(func() {
				ui.Text(itemName(id)).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
				kit.Icon("check", 13).Style(s.TextColor(kit.TitleColor), s.NoShrink(true), s.Opacity(0), s.When(func() bool { return value.Get() == id }, s.Opacity(1)))
			})
		}
		if len(ids) > 50 {
			// 大目录使用原生虚拟列表，每项保留完整来源，避免跨供应商同名模型混淆。
			sel.Items(ids, draw).ItemLabel(name).Scrollbars(false)
			return
		}
		order := []string{}
		bySource := make(map[string][]string)
		for _, id := range ids {
			group := sources[id]
			if len(bySource[group]) == 0 {
				order = append(order, group)
			}
			bySource[group] = append(bySource[group], id)
		}
		panel.Scrollbars(false).Style(s.Overflow(s.Scroll))
		for i, source := range order {
			if i > 0 {
				divider()
			}
			if source != "" {
				ui.Text(source).Style(caption, s.FontSize(11), s.Padding(6, 8), s.FontWeight(s.Semibold), s.SingleLine(true))
			}
			for _, id := range bySource[source] {
				draw(id, sel.Item(id))
			}
		}
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4, EdgeMargin: 8, SwallowOutside: true})
	return sel.Trigger
}

func menuStyle(panel ui.Element, width, height float32) {
	panel.Style(kit.PopupPanelStyle(), s.Width(width), s.MaxHeight(height), s.Origin(1, 0))
}
