package relay

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

// 旧版 Tailwind 的默认过渡和 ease-out。减少动态时连同颜色反馈一起立即落到目标态。
var (
	ease         = ui.CubicBezier(.4, 0, .2, 1)
	easeOut      = ui.CubicBezier(0, 0, .2, 1)
	feedback     = transition(150, ease)
	switchMotion = transition(200, easeOut)
	actionEase   = ui.CubicBezier(.2, 0, 0, 1)
	actionIcon   = s.When(fullMotion, ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: actionEase}}),
		s.GroupHover(s.Y(-1), s.Scale(1.08)), s.GroupFocusWithin(s.Y(-1), s.Scale(1.08)), s.GroupPressed(s.Y(0), s.Scale(.9),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 70 * time.Millisecond, Ease: actionEase}})))
	wakeButton   = s.Of(s.Height(36), s.Radius(12), s.Padding(0, 14), s.FontSize(12.5))
	wakeFooter   = s.Of(footer, topLine, s.Padding(14, 0, 0), s.Gap(8))
	bottomLine   = s.Of(s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.45)))
	topLine      = s.Of(s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.45)))
	outline      = s.Of(s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.65)), s.Radius(12))
	primary      = func() s.Color { return kit.Colors().Primary }
	low          = func() s.Color { return kit.Colors().Low }
	variant      = func() s.Color { return kit.Colors().Variant }
	secondary    = s.LightDark(s.Hex("#334155"), s.Hex("#cbd5e1"))
	small        = s.Of(s.FontSize(12), s.FontWeight(s.Semibold))
	mono         = s.Of(s.Font("monospace"), s.FontFeatures("tnum"))
	badge        = s.Of(s.BorderWidth(1), s.Radius(4), s.Padding(1, 6), s.FontSize(10), s.FixedLineHeight(15), s.FontWeight(s.Semibold), s.SingleLine(true), s.NoShrink(true))
	neutralBadge = s.Of(s.Background(func() s.Color { return variant().Alpha(.78) }), s.TextColor(secondary), s.BorderColor(s.Palette.Border.Alpha(.82)))
	activeBadge  = s.Dynamic(activeStyle)
	successBadge = badgeTone("#eaf4ef", "#092922", "#064e3b", "#a7f3d0", "#065f4647", "#10b98161")
	warningBadge = badgeTone("#fbf2de", "#392709", "#78350f", "#fde68a", "#92400e4d", "#f59e0b61")
	errorBadge   = badgeTone("#fdeded", "#3f1519", "#7f1d1d", "#fecaca", "#b91c1c4d", "#f8717161")
	field        = s.Of(s.Height(28), s.MinWidth(0), s.FontSize(12), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Padding(0, 10),
		s.Gap(6), s.FocusWithin(s.BorderColor(s.Palette.Accent)), feedback)
	plain = s.Of(s.Cursor(s.CursorPointer), s.Radius(6), s.FontSize(11), s.FontWeight(s.Medium), s.Padding(4, 8), s.TextColor(secondary),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Pressed(s.Background(s.Palette.SurfacePressed)), feedback)
	outlined = s.Of(small, s.Cursor(s.CursorPointer), s.Gap(6), s.Height(32), s.Padding(0, 12), s.Radius(8), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong)), s.Pressed(s.Scale(.98)),
		s.Disabled(s.Opacity(.40)), feedback)
	filled = s.Of(outlined, s.BorderWidth(0), s.Background(primary), s.TextColor(s.Hex("#ffffff")), s.Dynamic(func() s.Attr {
		c := primary()
		return s.Of(s.Hover(s.Background(c.Mix(s.Hex("#fff"), .055))), s.Pressed(s.Background(c.Mix(s.Hex("#000"), .05))))
	}), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.Hex("#0000000d")}))
	destructive = s.Of(filled, s.Background(s.Hex("#b91c1c")), s.Hover(s.Background(s.Hex("#cb2222"))), s.Pressed(s.Background(s.Hex("#991b1b"))))
	footer      = s.Of(line, s.NoShrink(true), s.Wrap(true), s.Gap(10), s.Justify(s.End))
)

func badgeTone(bg, night, fg, text, border, edge string) s.Attr {
	return s.Of(s.Background(s.LightDark(s.Hex(bg), s.Hex(night))), s.TextColor(s.LightDark(s.Hex(fg), s.Hex(text))), s.BorderColor(s.LightDark(s.Hex(border), s.Hex(edge))))
}

func fullMotion() bool { return !ui.Current().Preferences().ReduceMotion }

func transition(ms time.Duration, curve ui.Easing) s.Attr {
	return s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: ms * time.Millisecond, Ease: curve}}), s.When(func() bool { return !fullMotion() }, ui.Animate(nil)))
}

func compact() bool { return ui.Current().Size().Get().Width < 768 }

func action(label string, style s.Attr, click func(), icon func()) ui.Element {
	return ui.ButtonBase().Label(label).Group().OnClick(click).Style(style).Children(func() {
		if icon != nil {
			icon()
		}
		ui.Text(label).Style(s.SingleLine(true))
	})
}

func mark(checked func() bool, size int) {
	ui.Box().Style(s.Size(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(4), s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong),
		s.When(checked, s.Background(s.Palette.Accent), s.BorderColor(s.Palette.Accent)), s.GroupPressed(s.Scale(.9)), feedback).Children(func() {
		ui.Show(checked, func() { kit.Icon("check", size-3).Style(s.TextColor(s.Hex("#fff"))) })
	})
}

// 与服务端确认过的选择态同步。异步写入失败时控件不能停留在未提交的状态。
func checkbox(label string, selected, disabled func() bool, change func(bool)) ui.Element {
	value := ui.NewSignal(false)
	ui.Watch(selected, func(on, _ bool) { value.Set(on) })
	return ui.CheckboxBase(value).Style(s.Cursor(s.CursorPointer)).Group().Label(label).Disabled(disabled).OnChange(func() {
		change(value.Peek())
		value.Set(selected())
	})
}

func progressBar(label string, ratio func() float32, height int, curve ui.Easing) {
	amount := ui.AnimateTo(ratio, ui.Animation{Duration: 300 * time.Millisecond, Ease: curve})
	ui.ProgressBar(func() float64 { return float64(amount.Get()) }).Label(label).Style(s.Height(height), s.Radius(8), s.Background(func() s.Color { return kit.Colors().Highest }))
}

func activeStyle() s.Attr {
	return s.Of(s.Background(kit.Colors().Container.Alpha(.76)), s.TextColor(kit.TitleColor()), s.BorderColor(s.Palette.Accent.Alpha(.3)))
}

// 旧版 animate-spin 使用 1 秒线性循环。MyGo 在偏好减少动态或视图卸载时停止。
func spinner(size int) ui.Element {
	rotation := ui.Keyframes([]ui.Keyframe{{Value: 0}, {At: time.Second, Value: 360, Ease: ui.Linear}}, ui.KeyframeOptions{Repeat: ui.RepeatForever})
	return kit.Icon("loader-circle", size).Style(ui.LivePose(ui.AnimatedPose{Rotate: rotation}))
}
