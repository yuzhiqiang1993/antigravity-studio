package browsers

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

// StudioButton 和 studio-action-icon 使用两套节奏。减少动态时连颜色渐变也关闭。
var (
	secondary     = s.LightDark(s.Hex("#334155"), s.Hex("#cbd5e1"))
	statusOK      = s.Palette.Success
	statusWarning = s.Palette.Warning
	feedback      = transition(150, ui.CubicBezier(.4, 0, .2, 1))
	iconEase      = ui.CubicBezier(.2, 0, 0, 1)
	iconLift      = s.Of(s.Y(-1), s.Scale(1.08))
	iconMotion    = s.When(motionAllowed, transition(160, iconEase), s.GroupHover(iconLift),
		s.GroupPressed(s.Y(0), s.Scale(.9), transition(70, iconEase)))
	interactive = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Radius(8),
		s.MinWidth(0), s.Cursor(s.CursorPointer), s.Disabled(s.Opacity(.4)), s.When(motionAllowed, feedback))
	small    = s.Of(s.Height(34), s.FontSize(12.5), s.Padding(0, 12), s.Gap(6), s.Radius(9))
	xs       = s.Of(s.Height(26), s.FontSize(11.5), s.Padding(0, 9), s.Gap(4), s.Radius(7))
	outlined = s.Of(s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.62)), s.Background(s.Palette.Surface), s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong)), s.Pressed(s.Background(s.Palette.SurfacePressed)))
	neutral = s.Of(outlined, s.Background(s.Palette.Surface), s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong)))
	primary = kit.PrimaryFillStyle()
	tonal   = s.Dynamic(func() s.Attr {
		c := kit.Colors()
		ratio := 0.95
		if ui.Current().Theme().Dark {
			ratio = 1.1
		}
		return s.Of(s.Background(c.Container), s.TextColor(c.OnContainer), s.Hover(s.Background(brightness(c.Container, ratio))), s.Pressed(s.Background(brightness(c.Container, .9))))
	})
	textAction   = s.Of(s.TextColor(kit.TitleColor), s.Hover(s.Background(s.Palette.Accent.Alpha(.09))))
	destructive  = s.Of(s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(.48)), s.Background(s.Palette.Danger.Alpha(.05)), s.TextColor(s.Palette.Danger), s.Hover(s.Background(s.Palette.Danger.Alpha(.12)), s.BorderColor(s.Palette.Danger.Alpha(.7))))
	quietHover   = s.LightDark(s.Hex("#0000000d"), s.Hex("#ffffff1a"))
	mono         = s.Of(s.Font("monospace"), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0))
	caption      = s.Of(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(secondary), s.LineHeight(1.45))
	fieldStyle   = s.Of(s.Height(34), s.MinWidth(0), s.FontSize(12), s.Radius(9), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.55)), s.Background(s.Palette.Surface), s.Focused(s.BorderColor(s.Palette.Accent), s.Shadow(s.BoxShadow{Spread: 1, Color: s.Palette.Accent.Alpha(.18)})), s.When(motionAllowed, feedback))
	sectionStyle = s.Of(s.Gap(12), s.Padding(14), s.Radius(14), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.52)),
		s.Background(tableSurface(0)))
	tableCardStyle = s.Of(s.Width(s.Fill), s.Padding(0), s.Gap(0), s.Radius(14), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border.Alpha(.52)), s.Background(tableSurface(0)), s.Overflow(s.Clip))
	tableHeaderStyle = s.Of(s.Width(s.Fill), s.Height(34), s.Align(s.Center), s.Background(tableSurface(.34)),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.45)))
	rowStyle = s.Of(s.Gap(12), s.Padding(10, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.34)),
		s.Hover(s.Background(s.Palette.Accent.Alpha(.038))), s.When(motionAllowed, feedback))
	stripStyle = s.Of(s.Width(s.Fill), s.Padding(7, 12), s.Radius(11), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border.Alpha(.45)), s.Background(tableSurface(.30)))
	chipStyle = s.Of(interactive, s.Radius(99), s.Height(22), s.PaddingX(8), s.Gap(4), s.FontWeight(s.Medium), s.FontSize(10.5),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.55)), s.Background(s.Palette.Surface), s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed)))
	chipActive = s.Of(s.Background(s.Palette.Accent.Alpha(.13)), s.BorderColor(s.Palette.Accent.Alpha(.4)), s.TextColor(s.Palette.Accent),
		s.Hover(s.Background(s.Palette.Accent.Alpha(.16))))
)

func motionAllowed() bool { return !ui.Current().Preferences().ReduceMotion }

func tableSurface(mix float32) func() s.Color {
	return func() s.Color {
		c := kit.Colors()
		if mix == 0 {
			return c.Surface
		}
		return c.Surface.Mix(c.Variant, mix)
	}
}

func vDivider() {
	ui.Box().Style(s.Width(1), s.Height(14), s.NoShrink(true), s.Background(s.Palette.Border.Alpha(.50)))
}

func headerText(label string, alignEnd bool) {
	ui.Text(label).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted),
		s.SingleLine(true), s.When(alignEnd, s.TextAlign(s.End))).TooltipTruncated()
}

func transition(ms int, ease ui.Easing) s.Attr {
	return ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: time.Duration(ms) * time.Millisecond, Ease: ease}, Colors: true, Pose: true, Opacity: true})
}

func brightness(c s.Color, factor float64) s.Color {
	channel := func(v uint8) uint8 { return uint8(min(255, float64(v)*factor+.5)) }
	c.R, c.G, c.B = channel(c.R), channel(c.G), channel(c.B)
	return c
}

func action(label string, face s.Attr, icon func()) ui.Element {
	btn := ui.ButtonBase().Label(label).Group().Style(interactive, small, s.FontWeight(s.Semibold), s.When(motionAllowed, s.Pressed(s.Scale(.98))), face)
	return btn.Children(func() {
		if icon != nil {
			ui.Box().Style(s.NoShrink(true), iconMotion, s.When(func() bool { return motionAllowed() && btn.FocusVisible() }, iconLift)).Children(icon)
		}
		if label != "" {
			ui.Text(label).Style(s.MinWidth(0), s.SingleLine(true))
		}
	})
}

// 共享段选的默认最小高度为 26，sm 轨道需再减去 4px 内距和 1px 边框。
func compactSegments(bar *ui.ChoiceElement, labels []string, height int) {
	bar.Style(s.Height(height), s.MaxWidth(s.Fill), s.MinWidth(0), s.FontSize(12))
	for i, label := range labels {
		bar.Choice(i).Tooltip(label).Style(s.Shrink(1), s.MinWidth(0), s.MinHeight(0), s.Padding(0, 10), s.TextColor(secondary), feedback, s.When(func() bool { return !motionAllowed() }, ui.Animate(nil)))
	}
}

func tool(label string, size int, icon func()) ui.Element {
	return ui.ButtonBase().Label(label).Tooltip(label).Style(interactive, s.Width(size), s.Height(size), s.NoShrink(true),
		s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(quietHover), s.TextColor(s.Palette.Text)), s.Pressed(s.Background(s.Palette.SurfacePressed))).Children(icon)
}

func menuOptions(minWidth, maxHeight int, right bool) ui.PopoverMenuButtonOptions {
	align := s.Start
	if right {
		align = s.End
	}
	return ui.PopoverMenuButtonOptions{
		Placement: ui.Placement{Align: align, Offset: 4},
		Panel: s.Of(s.MinWidth(minWidth), s.MaxHeight(maxHeight), s.Radius(12), s.Padding(6, 4), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{Y: 16, Blur: 36, Spread: -8, Color: s.RGBA(15, 23, 42, .22)}),
			s.Origin(0, 0), s.When(right, s.Origin(1, 0))),
		Item: s.Of(s.Padding(6, 10), s.Radius(8), s.MinHeight(28), s.FontSize(12), s.FontWeight(s.Medium)),
	}
}

// MyGo 在构造菜单时只接受常量样式，每次打开时解析当前色板和动态偏好。
func menuSurface(menu *ui.Menu) {
	menu.Style(s.Background(kit.PopupSurface()))
	if motionAllowed() {
		menu.Style(s.Enter(s.Scale(.97), s.Opacity(0)), transition(150, ui.CubicBezier(0, 0, .58, 1)))
	}
}

func spin(icon ui.Element) {
	if motionAllowed() {
		loop := ui.Loop(time.Second, ui.Linear)
		icon.Style(ui.LivePose(func() s.Transform { return s.Transform{Rotate: 360 * loop.Get()} }))
	}
}

func (b *screen) submitAction(key string, face s.Attr, icon func()) ui.Element {
	btn := action(b.T(key), face, nil)
	btn.Children(func() {
		ui.Show(func() bool { return b.Busy(writeKey) }, func() {
			ui.Dynamic(func() { spin(kit.Icon("loader-circle", 16).Style(s.Order(-1))) })
		}, func() {
			if icon != nil {
				ui.Box().Style(s.Order(-1), iconMotion).Children(icon)
			}
		})
	})
	return btn
}

func columns(gap int, tracks s.TrackList, content func()) {
	box := ui.Box()
	width := box.Size()
	box.Style(s.Width(s.Fill), s.Gap(gap), s.Columns(func() s.TrackList {
		if w := width.Get().Width; w > 0 && w < 460 {
			return s.Repeat(1, s.Fr(1))
		}
		return tracks
	})).Children(content)
}

func (b *screen) brand(id, engine string, size int, running bool) {
	id = strings.ToLower(id)
	color := s.Palette.Accent
	glyph := func() { kit.Icon("globe", size) }
	switch {
	case strings.Contains(id, "chrome"):
		color, glyph = s.Hex("#1a73e8"), func() { kit.Icon("disc-3", size) }
	case strings.Contains(id, "edge"):
		color, glyph = s.Hex("#0078d4"), func() { kit.Icon("compass", size) }
	case strings.Contains(id, "brave"):
		color, glyph = s.Hex("#fb542b"), func() { kit.Icon("shield", size) }
	case engine == "gecko" || strings.Contains(id, "firefox") || strings.Contains(id, "zen") || strings.Contains(id, "librewolf"):
		color, glyph = s.Hex("#ff7139"), func() { kit.Icon("flame", size) }
	case strings.Contains(id, "vivaldi") || strings.Contains(id, "opera"):
		color, glyph = s.Hex("#ef3939"), func() { kit.Icon("disc-3", size) }
	case engine == "chromium" || strings.Contains(id, "chromium"):
		color, glyph = s.Hex("#4285f4"), func() { kit.Icon("disc-3", size) }
	}
	ui.Box().Style(s.TextColor(color), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
		s.When(size == 15, s.Width(28), s.Height(28), s.Radius(8), s.Background(color.Alpha(.12)), s.BorderWidth(1), s.BorderColor(color.Alpha(.24)))).Children(func() {
		glyph()
		if running {
			ui.Box().Style(s.Position(s.Absolute), s.Top(-4), s.Right(-4), s.Width(14), s.Height(14), s.Radius(7), s.BorderWidth(2),
				s.BorderColor(s.Palette.SurfaceHover), s.Background(statusOK)).Tooltip(b.T("browserRunningBadge"))
		}
	})
}
