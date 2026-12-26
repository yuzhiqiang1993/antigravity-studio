package nativeui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

// 105° 的光带只穿过标志本身。正方形向右平移一个边长，在渐变轴上平移 cos(15°)/(cos(15°)+sin(15°))。
func brandMark(parent ui.Element) {
	fill := s.Of(s.Width(s.Fill), s.Height(s.Fill), s.NoShrink(true))
	kit.Icon("studio", 36).Style(fill, s.TextColor(s.Palette.Accent))
	light := kit.Icon("studio", 36).IgnoreInput(true).AccessHidden(true).Style(fill, s.Position(s.Absolute), s.Top(0), s.Left(0), s.TextColor(s.Hex("#ffffff")))
	frames := func(d time.Duration) []ui.Keyframe { return []ui.Keyframe{{}, {At: d, Value: 1}} }
	phase := ui.Keyframes(frames(1080*time.Millisecond), ui.KeyframeOptions{Delay: 260 * time.Millisecond})
	parent.OnHover(func(over bool) {
		if over {
			phase.Jump(0)
			phase.Play(frames(760 * time.Millisecond))
		}
	})
	ui.Effect(func() {
		f := phase.Get()
		center := float32(.5) + (-1.4+2.8*standard(f))*.78867513
		a := float32(.92 * .90)
		if f < .16 {
			a *= standard(f / .16)
		} else if f > .72 {
			a *= 1 - standard((f-.72)/.28)
		}
		light.Mask(ui.Mask{Image: ui.LinearGradient{Angle: 105, Stops: []ui.GradientStop{
			{At: center - .12, Color: s.Transparent}, {At: center, Color: s.RGBA(255, 255, 255, a)}, {At: center + .12, Color: s.Transparent},
		}}})
	})
}

// 相同字形上叠加两端的色标，保留真正的文本布局与无障碍名称。
func brandTitle() {
	const title = "Antigravity Studio"
	style := s.Of(s.SingleLine(true), s.FontWeight(s.Bold), s.FontSize(15), s.LetterSpacing(-.375))
	ui.Box().Style(s.NoShrink(true)).Children(func() {
		ui.Text(title).Style(style, s.TextColor(func() s.Color { return kit.Colors().BrandMiddle }))
		for i, color := range []s.Attr{s.TextColor(kit.TitleColor), s.TextColor(s.Palette.Text)} {
			angle := float32(90 + 180*i)
			ui.Text(title).IgnoreInput(true).AccessHidden(true).Style(style, color, s.Position(s.Absolute), s.Top(0), s.Left(0)).Mask(ui.Mask{Image: ui.LinearGradient{Angle: angle, From: s.Hex("#fff"), To: s.Transparent, End: .5}})
		}
	})
}

func (w *window) brand(progress *ui.Animated) {
	fade := ui.AnimateTo(func() float32 {
		if w.collapsed.Get() {
			return 0
		}
		return 1
	}, ui.Animation{Duration: 180 * time.Millisecond, Ease: standard})
	ui.Column().DragWindow().Style(s.Width(s.Fill), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		side := func() s.Length { return s.Px(64 - 20*progress.Get()) }
		button := ui.ButtonBase().Label(w.label("sidebarExpand")).Disabled(func() bool { return !w.collapsed.Get() }).OnClick(w.toggleSidebar).
			Style(s.Width(side), s.Height(side), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
				s.Disabled(s.Opacity(1)), s.When(w.collapsed, s.Hover(s.Scale(1.05)), s.Cursor(s.CursorPointer)),
				ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.CubicBezier(0, 0, .58, 1)}, Pose: true}))
		button.Children(func() { brandMark(button) })
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip), s.NoShrink(true), ui.LiveOpacity(fade),
			s.Dynamic(func() s.Attr {
				f := 1 - progress.Get()
				return s.Of(s.Height(30*f), s.Padding(8*f, 0, 0), s.Scale(.85+.15*f))
			})).Children(brandTitle)
	})
}
