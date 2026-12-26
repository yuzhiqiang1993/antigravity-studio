package sessions

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

func (v *screen) viewSwitch() {
	bar := kit.Segmented(&v.layout, v.T("sessionsViewFlat"), v.T("sessionsViewGrouped"))
	bar.Label(v.T("sessionsTitle")).Style(s.Height(32))
	for i, key := range []string{"sessionsViewFlatTooltip", "sessionsViewGroupedTooltip"} {
		bar.Choice(i).Style(segment, s.Padding(0, 10, 0, 29)).Tooltip(v.T(key)).Children(func() {
			var glyph ui.Element
			if i == 0 {
				glyph = kit.Icon("list", 13)
			} else {
				glyph = kit.Icon("list-tree", 13)
			}
			glyph.Style(s.Position(s.Absolute), s.Left(10), s.Top(4.5))
		})
	}
}

var segment = s.Of(s.MinHeight(0), s.Radius(8), s.Padding(0, 10), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(secondary), feedback,
	s.Hover(s.Background(s.Transparent), s.TextColor(s.Palette.Text)), s.Pressed(s.Background(s.Palette.Accent.Alpha(.06))),
	s.Dynamic(func() s.Attr {
		return s.Checked(s.Background(s.Transparent), s.Shadow(s.BoxShadow{}), s.TextColor(kit.TitleColor()), s.FontWeight(s.Semibold))
	}))

func (v *screen) facets() {
	ui.Row().Style(line, s.Padding(6, 16), s.FontSize(11.5)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.PaddingX(2), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted)).Hidden(func() bool { return v.compact(640) }).Children(func() {
			kit.Icon("laptop", 13)
			ui.Text(v.T("sessionsDimensionSource"))
		})
		scroll := ui.NewScrollState()
		ui.Box().Style(grow, s.Height(28)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(28), s.Overflow(s.ScrollX)).TrackScroll(scroll).Scrollbars(false).Children(v.sourceSwitch)
			ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(0), s.Width(18), s.Height(28), ui.GradientFill(ui.LinearGradient{Angle: 90, From: s.Palette.Surface, To: s.Palette.Surface.Alpha(0)})).Hidden(func() bool { return scroll.X() <= 2 })
			ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Right(0), s.Width(22), s.Height(28), ui.GradientFill(ui.LinearGradient{Angle: 90, From: s.Palette.Surface.Alpha(0), To: s.Palette.Surface})).Hidden(func() bool { return scroll.MaxX()-scroll.X() <= 2 })
		})
		ui.Dynamic(func() { v.storageSummary(false) })
		ui.Show(func() bool {
			return v.layout.Get() == 1 && len(v.grouped.Get()) > 0 && strings.TrimSpace(v.query.Get()) == ""
		}, v.expandButton)
		ui.Show(func() bool { return v.workspace.Get() != "" || v.source.Get() != 0 || v.query.Get() != "" }, func() {
			label := v.T("sessionsClearFilter")
			ui.ButtonBase().Style(iconAction).Label(label).Tooltip(label).OnClick(v.reset).Children(func() { kit.Icon("x", 13) })
		})
	})
}

func (v *screen) sourceSwitch() {
	labels := make([]string, len(hosts))
	for i, h := range hosts {
		labels[i] = v.hostName(h)
	}
	bar := kit.Segmented(&v.source, labels...)
	bar.Label(v.T("sessionsDimensionSource")).Style(s.Height(28), s.Padding(2), s.Gap(2), s.BorderWidth(0), s.Background(s.Transparent), s.Shadow(s.BoxShadow{}))
	for i, name := range labels {
		selected := func() bool { return v.source.Get() == i }
		hidden := func() bool { return i != 0 && !v.data.Get().hasSource[i] && !selected() }
		bar.Choice(i).Style(segment, s.Gap(10)).Hidden(hidden).Disabled(hidden).Label(name).OnClick(func() {
			if v.source.Peek() == i {
				v.source.Set(0)
			} else {
				v.source.Set(i)
			}
		}).Children(func() {
			ui.Text(func() string { return strconv.Itoa(v.shown.Get().facets[i]) }).Style(mono, s.FontSize(10), s.FixedLineHeight(10), s.FontWeight(s.Semibold), s.Padding(2, 6), s.Radius(8), s.TextColor(s.Palette.TextMuted), s.Background(func() s.Color { return variant().Alpha(.75) }),
				s.Dynamic(func() s.Attr {
					if selected() {
						return s.Of(s.TextColor(kit.TitleColor()), s.Background(kit.TitleColor().Alpha(.14)))
					}
					return s.Attr{}
				}), feedback)
		})
	}
}

func (v *screen) expandButton() {
	label := func() string {
		if v.hasCollapsed() {
			return v.T("sessionsExpandAll")
		}
		return v.T("sessionsCollapseAll")
	}
	ui.ButtonBase().Style(button, s.Height(28), s.FontSize(11.5), s.PaddingX(8), s.Gap(4)).Label(label).Tooltip(label).OnClick(func() {
		if v.hasCollapsed() {
			v.collapsed.Clear()
			return
		}
		for _, g := range v.grouped.Peek() {
			v.collapsed.Add(g.key)
		}
	}).Children(func() {
		kit.Icon("chevron-down", 13).Style(feedback, s.When(func() bool { return !v.hasCollapsed() }, s.Rotate(180)))
		ui.Text(label).Style(s.SingleLine(true)).Hidden(func() bool { return v.compact(600) })
	})
}
