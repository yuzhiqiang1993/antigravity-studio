package announcements

import (
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 只在首次展示重要提醒时编译。读取 MyGo 当前帧的背景并按 CSS saturate 矩阵着色。
var frost = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main
var Strength float
func Fragment(dst vec4, pos vec2) vec4 {
	c := backdropSample(pos)
	gray := dot(c.rgb, vec3(0.213, 0.715, 0.072))
	return vec4(clamp(c.rgb + Strength * (c.rgb - vec3(gray)), vec3(0), vec3(c.a)), c.a)
}`)
})

func scrim(backdrop ui.Element) {
	fx := frost()
	strength, values := fx.Uniform("Strength"), fx.NewValues()
	start := ui.Current().Now()
	curve := ui.CubicBezier(.2, 0, 0, 1)
	color := ui.NewMemo(primary)
	backdrop.Style(s.Enter(), s.Exit()).Draw(func(p *ui.Painter, r ui.Rect) {
		progress := float32(1)
		if !p.ReduceMotion() {
			progress = curve(min(1, float32(p.Now().Sub(start))/float32(180*time.Millisecond)))
			if progress < 1 {
				p.AnimationFrame()
			}
		}
		if !p.Preferences().ReduceTransparency {
			values.Float(strength, .8*progress)
			fx.Draw(p, r, shader.Options{BackdropBlur: 16 * progress, Values: values})
		}
		tint, glow := s.RGBA(15, 23, 42, .42), float32(.08)
		if p.Theme().Dark {
			tint, glow = s.RGBA(8, 12, 22, .72), .12
		}
		p.Fill(r, tint.Alpha(progress*progress), 0)
		p.FillRadialGradient(r, ui.RadialGradient{Center: ui.Point{X: .5, Y: .35}, Stops: []ui.GradientStop{
			{Color: color.Peek().Alpha(glow * progress)}, {At: .72, Color: s.Transparent},
		}}, 0)
	})
}

func (b *inbox) reminder(item model.StudioAnnouncement, backdrop, panel ui.Element, closePopup func()) {
	p := b.p
	label := p.T("announcementDialogTitle")
	window, bar := ui.Current().Size(), ui.Current().TitleBar()
	scrim(backdrop)
	panel.Label(label).Style(s.Width(600), s.MaxWidth(s.Percent(92)), s.MaxHeight(func() s.Length {
		h := window.Get().Height
		return s.Px(max(0, min(.82*h, h-2*bar.Get().Height)))
	}), s.Radius(24), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Overflow(s.Clip),
		s.Background(func() s.Color { return kit.Colors().High }),
		s.Shadow(s.BoxShadow{Y: 25, Blur: 50, Spread: -12, Color: s.RGBA(0, 0, 0, .28)},
			s.BoxShadow{Spread: 1, Color: s.Palette.Border.Alpha(.50)}),
		s.Enter(s.Scale(.96), s.Opacity(0)), transition(&ui.Transition{Pose: true, Opacity: true, Animation: easeOut}))
	ui.Row().Style(s.Align(s.Center), s.Padding(24, 24, 16), s.Gap(12), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.Size(36), s.NoShrink(true), s.Radius(8), s.Align(s.Center), s.Justify(s.Center),
			s.Background(func() s.Color { return primary().Alpha(.10) }), s.BorderWidth(1),
			s.BorderColor(func() s.Color { return primary().Alpha(.20) }), s.TextColor(kit.TitleColor)).Children(func() {
			kit.Icon("megaphone", 18)
		})
		ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontWeight(s.Bold), s.FontSize(16), s.LineHeight(1.25))
		ui.ButtonBase().Label(p.T("commonClose")).OnClick(closePopup).Style(s.Size(32), s.Cursor(s.CursorPointer),
			s.Radius(6), s.TextColor(tertiary), colors150,
			s.Hover(s.Background(s.LightDark(s.RGBA(0, 0, 0, .05), s.RGBA(255, 255, 255, .1))))).Children(func() { kit.Icon("x", 18) })
	})
	detail(p, item, nil, func() { b.mark(item) }, closePopup)
	ui.Row().Style(s.Align(s.Center), s.NoShrink(true), s.Gap(12), s.Justify(s.SpaceBetween), s.Padding(16, 24, 24)).Children(func() {
		ui.ButtonBase().Label(label+" →").Style(s.NoShrink(false), s.MinWidth(0), s.Gap(4), s.Cursor(s.CursorPointer),
			s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(kit.TitleColor), s.Hover(s.Underline(true))).OnClick(func() {
			b.selected.Set(item.ID)
			closePopup()
			p.Navigate("announcements")
		}).Children(func() {
			ui.Text(label).Style(s.SingleLine(true))
			kit.Icon("arrow-right", 13)
		})
		gotIt := p.T("commonGotIt")
		ui.ButtonBase().Label(gotIt).Style(primaryButton, s.Padding(0, 16)).OnClick(closePopup).
			Children(func() { ui.Text(gotIt) }).Focus()
	})
}
