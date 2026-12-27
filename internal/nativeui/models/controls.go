package models

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

var (
	successDot  = s.LightDark(s.Hex("#065F46"), s.Hex("#34D399"))
	warningDot  = s.LightDark(s.Hex("#92400E"), s.Hex("#FBBF24"))
	easeOut     = ui.CubicBezier(0, 0, .2, 1)
	feedback    = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.CubicBezier(.4, 0, .2, 1)}})
	ease200     = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: easeOut}})
	center      = s.Of(s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
	subbar      = s.Of(kit.ToolbarStyle, s.Padding(2), s.NoShrink(true), s.Justify(s.SpaceBetween))
	activeBadge = s.Of(s.Dynamic(func() s.Attr {
		c := kit.Colors()
		if ui.Current().Theme().Dark {
			return s.Of(s.Background(c.Container.Mix(c.Card, .45)), s.TextColor(c.OnContainer))
		}
		return s.Of(s.Background(c.Container.Mix(c.Lowest, .24)), s.TextColor(c.OnContainer))
	}), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(.3)), s.Radius(5), s.Padding(2, 6), s.FontSize(11), s.FontWeight(s.Semibold), feedback)
	button  = s.Of(s.Height(32), s.Padding(0, 12), s.Gap(6), s.Radius(8), s.FontSize(12), s.FontWeight(s.Semibold), s.Pressed(s.Scale(.98)), s.Disabled(s.Opacity(.4)), feedback)
	primary = s.Of(s.Background(func() s.Color { return kit.Colors().Primary }), s.TextColor(s.Hex("#fff")), s.Hover(s.Opacity(.94)), s.Pressed(s.Opacity(.9)), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, .05)}))
	tonal   = s.Of(s.Dynamic(func() s.Attr {
		c := kit.Colors()
		return s.Of(s.Background(c.Container), s.TextColor(c.OnContainer), s.Hover(s.Background(c.Container.Mix(c.Primary, .10))), s.Pressed(s.Background(c.Container.Mix(c.Primary, .18))))
	}))
	outline     = s.Of(s.Background(s.Palette.Surface), s.TextColor(s.Palette.Text), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong)), s.Pressed(s.Background(s.Palette.SurfacePressed)), feedback)
	destructive = s.Of(s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(.55)), s.TextColor(s.Palette.Danger), s.Hover(s.Background(s.Palette.Danger.Alpha(.09))))
	ghost       = s.Of(s.Radius(6), s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfacePressed.Alpha(.55)), s.TextColor(s.Palette.Text)), s.Pressed(s.Scale(.96)), feedback)
)

func action(icon, label string, click func()) ui.Element {
	return ui.ButtonBase().Style(button).Label(label).OnClick(click).Children(func() {
		if icon == "loader-circle" {
			spinner(14)
		} else if icon != "" {
			kit.Icon(icon, 14)
		}
		ui.Text(label).Style(s.SingleLine(true))
	})
}

func spinner(size int) {
	spin := ui.Loop(time.Second, ui.Linear)
	kit.Icon("loader-circle", size).Style(ui.LivePose(func() s.Transform { return s.Transform{Rotate: 360 * spin.Get()} }))
}

func dot(color s.Color, size int) ui.Element {
	return ui.Box().Style(s.NoShrink(true), s.Width(size), s.Height(size), s.Radius(99), s.Background(color))
}

func emptyPanel(body func()) {
	ui.ScrollView().Scrollbars(false).Style(fill, s.MinHeight(0)).Children(func() {
		ui.Column().Style(kit.PanelStyle, s.Radius(16), s.Align(s.Center), s.Gap(12), s.Padding(48, 32), s.Background(func() s.Color { return kit.Colors().Surface })).Children(body)
	})
}

func (v *screen) skeleton() {
	progress := ui.Loop(1200*time.Millisecond, ui.Linear)
	ui.GridView([]int{1, 2, 3, 4, 5, 6}, func(i int) int { return i }, func(_ int, row ui.ListRow) {
		row.Element().Style(s.Padding(0))
		ui.Row().Style(kit.PanelStyle, s.Height(172), s.Padding(0, 20), s.Gap(16), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Percent(200)), s.Height(s.Fill),
				s.Dynamic(func() s.Attr {
					c := kit.Colors()
					return ui.GradientFill(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: c.Card, At: .25}, {Color: c.Highest, At: .5}, {Color: c.Card, At: .75}}})
				}),
				ui.LivePose(func() s.Transform { return s.Transform{XPercent: 50 - progress.Get()*150} }))
			ui.Box().Style(s.Width(36), s.Height(36), s.Radius(8), s.Background(s.Palette.SurfacePressed))
			ui.Column().Style(fill, s.Gap(6)).Children(func() {
				ui.Box().Style(s.Width(s.Percent(40)), s.Height(14), s.Radius(4), s.Background(s.Palette.SurfacePressed))
				ui.Box().Style(s.Width(s.Percent(70)), s.Height(10), s.Radius(4), s.Background(s.Palette.SurfacePressed))
			})
		})
	}).CellSize(286, 172).Label(v.T("commonLoading")).Style(fill, s.Padding(2, 0, 0, 0), s.Gap(12)).Scrollbars(false)
}

func (v *screen) toggle(id string, enabled bool, click func()) {
	state := ui.NewSignal(enabled)
	label := v.T("modelsDisabledDesc")
	if enabled {
		label = v.T("modelsEnabledDesc")
	}
	ui.SwitchBase(state).Group().Label(label).Tooltip(label).Disabled(v.saving).OnChange(func() {
		// 只有落盘成功且重新读到配置后才更新开关。
		state.Set(enabled)
		click()
	}).Children(func() { switchTrack(id, enabled, false) })
}

// 刷新目录会重建网格；匹配同一模型的轨道和滑块，让保存成功后的位移从原位置开始。
type switchID struct {
	id          string
	mini, thumb bool
}

func switchTrack(id string, on, mini bool) {
	w, h := 32, 18
	if mini {
		w, h = 18, 10
	}
	motion := func(thumb bool) s.Attr {
		return ui.Animate(&ui.Transition{Match: switchID{id, mini, thumb}, Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: easeOut}})
	}
	track := ui.Row().Style(s.Width(w), s.Height(h), s.Radius(99), s.Align(s.Center), motion(false))
	if on {
		track.Style(s.Background(func() s.Color { return kit.Colors().Primary }))
	} else {
		track.Style(s.Background(s.Palette.SurfacePressed), s.Shadow(s.BoxShadow{Inset: true, Spread: 1, Color: s.Palette.BorderStrong.Alpha(.42)}))
	}
	track.Children(func() {
		dot(s.Palette.BorderStrong, h-4).Style(s.Margin(0, 0, 0, 2), s.When(on, s.Background(s.Hex("#fff")), s.Margin(0, 0, 0, float32(w-h+2))),
			s.GroupPressed(s.ScaleX(1.25)), motion(true))
	})
}

// 旧版状态徽标与能力标签使用不同的浅色、深色令牌。
func tone(color s.Color) s.Attr {
	var bg, fg, border s.Color
	switch color {
	case s.Palette.Success:
		bg = s.LightDark(s.Hex("#e9f4ef"), s.Hex("#092923"))
		fg = s.LightDark(s.Hex("#064e3b"), s.Hex("#a7f3d0"))
		border = s.LightDark(s.Hex("#065f4647"), s.Hex("#10b98161"))
	case s.Palette.Warning:
		bg = s.LightDark(s.Hex("#fcf2de"), s.Hex("#2c1b0e"))
		fg = s.LightDark(s.Hex("#78350f"), s.Hex("#fde68a"))
		border = s.LightDark(s.Hex("#92400e4d"), s.Hex("#f59e0b66"))
	case s.Palette.Danger:
		bg = s.LightDark(s.Hex("#fdeeee"), s.Hex("#331318"))
		fg = s.LightDark(s.Hex("#7f1d1d"), s.Hex("#fecaca"))
		border = s.LightDark(s.Hex("#b91c1c4d"), s.Hex("#f871716b"))
	default:
		bg, fg, border = color.Alpha(.08), color, color.Alpha(.23)
	}
	return s.Of(s.Background(bg), s.BorderColor(border), s.TextColor(fg), s.Hover(s.Background(color.Alpha(.14))))
}

func featureTone(key string) s.Attr {
	var bg, fg s.Color
	switch key {
	case "modelsVision":
		bg = s.LightDark(s.Hex("#f0f6fa"), s.Hex("#0f1e36"))
		fg = s.LightDark(s.Hex("#075985"), s.Hex("#7dd3fc"))
	case "modelsTools":
		bg = s.LightDark(s.Hex("#f0f7f6"), s.Hex("#042f2e"))
		fg = s.LightDark(s.Hex("#115e59"), s.Hex("#5eead4"))
	case "modelsReasoningConfig":
		bg = s.LightDark(s.Hex("#f7f3fa"), s.Hex("#220d3d"))
		fg = s.LightDark(s.Hex("#6b21a8"), s.Hex("#d8b4fe"))
	default:
		return tone(s.Palette.Accent)
	}
	return s.Of(s.Background(bg), s.TextColor(fg), s.BorderColor(s.LightDark(s.Hex("#cbd5e1"), s.Hex("#334155"))))
}

func menuOptions(minWidth int, right bool) ui.PopoverMenuButtonOptions {
	align := s.Start
	if right {
		align = s.End
	}
	return ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: align, Offset: 4},
		Panel: s.Of(s.MinWidth(minWidth), s.MaxHeight(360), s.Radius(12), s.Padding(6, 4), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Shadow(s.BoxShadow{Y: 16, Blur: 36, Spread: -8, Color: s.RGBA(15, 23, 42, .22)}), s.Origin(0, 0), s.When(right, s.Origin(1, 0))),
		Item:  s.Of(s.Radius(8), s.Padding(6, 10), s.FontSize(12), s.MinHeight(28)), Separator: s.Margin(4, 0)}
}

func menuStyle(m *ui.Menu) {
	m.Style(s.Background(kit.Colors().High))
	if !ui.Current().Preferences().ReduceMotion {
		m.Style(s.Enter(s.Scale(.97), s.Opacity(0)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.CubicBezier(0, 0, .58, 1)}}))
	}
}

// 和 StudioDialogScaffold 一样，弹窗上下等量避开系统标题栏。
func dialogPanel(panel ui.Element, title string) ui.Element {
	window, titleBar := ui.Current().Size(), ui.Current().TitleBar()
	return panel.Label(title).Style(s.Radius(24), s.Padding(24), s.Gap(16), s.FontSize(13), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(func() s.Color { return kit.Colors().High }),
		s.Shadow(s.BoxShadow{Y: 25, Blur: 50, Spread: -12, Color: s.RGBA(0, 0, 0, .28)}, s.BoxShadow{Spread: 1, Color: s.Palette.Border.Alpha(.5)}),
		s.MaxWidth(func() s.Length { return s.Px(window.Get().Width * .92) }), s.MaxHeight(func() s.Length { return s.Px(window.Get().Height - 2*titleBar.Get().Height) }),
		s.When(func() bool { return !ui.Current().Preferences().ReduceMotion }, s.Enter(s.Scale(.96), s.Opacity(0)), ease200))
}
