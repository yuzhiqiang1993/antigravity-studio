package kit

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	tabEase = ui.CubicBezier(.22, 1, .36, 1)
	// 浮层关闭时由 MyGo 立即归还焦点，退出画面不参与命中测试。
	dialogTransition = s.When(motionEnabled, s.Enter(s.Opacity(0), s.Scale(.97), s.Y(5)), s.Exit(s.Opacity(0), s.Scale(.985), s.Y(3)),
		ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: fast},
			ExitDuration: 125 * time.Millisecond, ExitEase: ui.CubicBezier(.4, 0, 1, 1)}))
	popoverTransition = s.When(motionEnabled, s.Enter(s.Opacity(0), s.Scale(.97), s.Y(-4)), s.Exit(s.Opacity(0), s.Scale(.985), s.Y(-2)),
		ui.Animate(&ui.Transition{Pose: true, Opacity: true, Flip: true, Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: fast},
			ExitDuration: 100 * time.Millisecond, ExitEase: ui.CubicBezier(.4, 0, 1, 1)}))
	toastTransition = s.When(motionEnabled, s.Enter(s.Opacity(0), s.Scale(.96), s.Y(10)), s.Exit(s.Opacity(0), s.Scale(.97), s.Y(6)),
		ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: ui.Animation{Duration: 190 * time.Millisecond, Ease: tabEase},
			ExitDuration: 130 * time.Millisecond, ExitEase: ui.CubicBezier(.4, 0, 1, 1)}))
)

func motionEnabled() bool { return !ui.Current().Preferences().ReduceMotion }

// MotionEnabled 返回当前窗口是否允许播放过渡与持续动效。
func MotionEnabled() bool { return motionEnabled() }

// Transition 构造受 ReduceMotion 约束的标准过渡动画属性。
func Transition(ms int, ease ui.Easing) s.Attr {
	return s.When(motionEnabled, ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: time.Duration(ms) * time.Millisecond, Ease: ease},
		Colors:    true, Pose: true, Opacity: true,
	}))
}

// SpinIcon 渲染带连续旋转动效的图标，自动联动 WindowHidden() 与 ReduceMotion 停帧，避免窗口隐藏后空转。
func SpinIcon(name string, size int, extra ...s.Attr) ui.Element {
	el := Icon(name, size).Style(SpinAttr())
	if len(extra) > 0 {
		el.Style(extra...)
	}
	return el
}

// VisibilityLoop 返回与 WindowHidden() 及 ReduceMotion 联动的 0→1 周期动画值，隐藏时真正停止驱动帧。
func VisibilityLoop(period time.Duration, ease ui.Easing) *ui.Animated {
	c := ui.Current()
	hidden := c.WindowHidden()
	if ease == nil {
		ease = ui.Linear
	}
	v := ui.NewAnimated(0, ui.Smooth)
	frames := []ui.Keyframe{{Value: 0}, {At: period, Value: 1, Ease: ease}}
	opts := ui.KeyframeOptions{Repeat: ui.RepeatForever}
	ui.Watch(func() bool { return !hidden.Get() && !c.Preferences().ReduceMotion }, func(on, _ bool) {
		if on {
			v.Play(frames, opts)
		} else {
			v.Stop()
			v.Jump(0)
		}
	})
	return v
}

// SpinAttr 为指定图标元素绑定受 WindowHidden() 与 ReduceMotion 约束的旋转属性。
func SpinAttr() s.Attr {
	c := ui.Current()
	hidden := c.WindowHidden()
	angle := ui.NewAnimated(0, ui.Smooth)
	frames := []ui.Keyframe{{Value: 0}, {At: time.Second, Value: 360, Ease: ui.Linear}}
	opts := ui.KeyframeOptions{Repeat: ui.RepeatForever}
	ui.Watch(func() bool { return !hidden.Get() && !c.Preferences().ReduceMotion }, func(on, _ bool) {
		if on {
			angle.Play(frames, opts)
		} else {
			angle.Stop()
			angle.Jump(0)
		}
	})
	return ui.LivePose(ui.AnimatedPose{Rotate: angle})
}

// PulseOpacity 返回受 WindowHidden() 与 ReduceMotion 约束的呼吸透明度动画属性。
func PulseOpacity(low float32, half time.Duration, ease ui.Easing) s.Attr {
	c := ui.Current()
	hidden := c.WindowHidden()
	if ease == nil {
		ease = ui.CubicBezier(.4, 0, .6, 1)
	}
	alpha := ui.NewAnimated(1, ui.Smooth)
	frames := []ui.Keyframe{
		{Value: 1},
		{At: half, Value: low, Ease: ease},
		{At: 2 * half, Value: 1, Ease: ease},
	}
	opts := ui.KeyframeOptions{Repeat: ui.RepeatForever}
	ui.Watch(func() bool { return !hidden.Get() && !c.Preferences().ReduceMotion }, func(on, _ bool) {
		if on {
			alpha.Play(frames, opts)
		} else {
			alpha.Stop()
			alpha.Jump(1)
		}
	})
	return ui.LiveOpacity(alpha)
}

// WatchMotion 让持续绘制的元素在窗口隐藏时停止续帧，恢复可见时主动重绘一次。
func WatchMotion(el ui.Element) func() bool {
	c := ui.Current()
	hidden := c.WindowHidden()
	var playing bool
	ui.Watch(func() bool { return !hidden.Get() && !c.Preferences().ReduceMotion }, func(on, _ bool) {
		playing = on
		el.Repaint()
	})
	return func() bool { return playing }
}

// MyGo 关闭浮层会立即释放其订阅，但仍会绘制退场帧。用窗口持有的绘制属性
// 在开启隐私时同步清除这些帧，包括已关闭但仍在淡出的浮层。
var overlayVisibility = make(map[*ui.Context]*ui.Animated)

func BindOverlayPrivacy(private *ui.Signal[bool]) {
	c := ui.Current()
	ui.Watch(private.Get, func(on, _ bool) {
		if on {
			return
		}
		visibility := ui.NewAnimated(1, ui.Smooth)
		overlayVisibility[c] = visibility
		ui.OnCleanup(func() {
			visibility.Jump(0)
			delete(overlayVisibility, c)
		})
	})
}

func overlayMotion(transition s.Attr) s.Attr {
	if visible := overlayVisibility[ui.Current()]; visible != nil {
		return s.Of(transition, ui.LiveOpacity(visible))
	}
	return transition
}

func DialogMotion() s.Attr  { return overlayMotion(dialogTransition) }
func PopoverMotion() s.Attr { return overlayMotion(popoverTransition) }
func ToastMotion() s.Attr   { return overlayMotion(toastTransition) }

// TabMotion 由页签容器持有，放在动态内容外。仅索引变化触发，首次挂载、刷新和缩放都静止。
func TabMotion(index func() int) s.Attr {
	x := ui.NewAnimated(0, ui.Animation{Duration: 260 * time.Millisecond, Ease: tabEase})
	opacity := ui.NewAnimated(1, ui.Smooth)
	first := true
	ui.Watch(index, func(next, prev int) {
		if first {
			first = false
			return
		}
		SlideTab(x, opacity, next > prev)
	})
	return s.Of(ui.LivePose(ui.AnimatedPose{X: x}), ui.LiveOpacity(opacity))
}

// SlideTab 也供同时处理密度和筛选动画的网格复用。连按时从当前帧转向。
func SlideTab(x, opacity *ui.Animated, forward bool) {
	dx := float32(14)
	if !forward {
		dx = -dx
	}
	if !ui.Untrack(x.Settled) || !ui.Untrack(opacity.Settled) {
		x.Play([]ui.Keyframe{{}, {At: 45 * time.Millisecond, Value: dx * .32, Ease: fast},
			{At: 205 * time.Millisecond, Value: 0, Ease: tabEase}})
		return
	}
	x.Jump(dx)
	opacity.Jump(.38)
	x.Set(0)
	opacity.Animate(1, ui.Animation{Duration: 180 * time.Millisecond, Ease: fast})
}

// TabContent 只替换内容，保留选中控件、动效进度与外部草稿。
func TabContent(index func() int, style s.Attr, render func(int)) {
	ui.Column().Style(style, TabMotion(index)).Children(func() { ui.DynamicOn(index, render) })
}

// 筛选、密度等同一视图内的变更只做轻微淡入，后台数据更新不应触发。
func ChangeFade[K comparable](value func() K) s.Attr {
	alpha := ui.NewAnimated(1, ui.Animation{Duration: 160 * time.Millisecond, Ease: fast})
	first := true
	ui.Watch(value, func(_, _ K) {
		if !first && ui.Untrack(alpha.Settled) {
			alpha.Jump(.74)
			alpha.Set(1)
		}
		first = false
	})
	return ui.LiveOpacity(alpha)
}

var segmentCurve = ui.CubicBezier(.16, 1, .3, 1)

// Segmented 的选中底板按真实选项边界绘制。改选时从当前呈现的几何位置续动，字体和窗口变化时直接定位。
func Segmented(selected *ui.Signal[int], labels ...string) *ui.ChoiceElement {
	bar := ui.Segmented(selected, labels...)
	bar.Style(s.Radius(12), s.Padding(4), s.Gap(0), s.FontSize(12), s.BorderColor(s.Palette.Border.Alpha(.8)), s.Background(func() s.Color {
		c := Colors()
		if ui.Current().Theme().Dark {
			return c.Lowest.Mix(c.Card, .18)
		}
		return c.Variant.Mix(c.Highest, .22)
	}))
	for i := range labels {
		bar.Choice(i).Style(s.Radius(8), s.Padding(4, 12), s.MinHeight(26), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.Cursor(s.CursorPointer),
			s.Checked(s.TextColor(s.Palette.Accent), s.Background(s.Transparent), s.Shadow(s.BoxShadow{}), s.FontWeight(s.Semibold)), feedback)
	}
	slidingSelection(bar.Element, selected, len(labels), bar.Choice, func(p *ui.Painter, pill ui.Rect) {
		t := p.Theme()
		fill, edge := t.Surface, t.Border.Mix(t.Accent, .24)
		if c, ok := paletteKey.Lookup(t); ok {
			fill = c.Lowest
			if t.Dark {
				fill = c.High.Mix(c.Primary, .18)
				edge = c.Border.Mix(c.Primary, .48)
			}
		}
		p.Shadow(pill, 8, 0, 2, 5, 0, s.RGBA(15, 23, 42, .09))
		p.Fill(pill, fill, 8)
		p.Border(pill, edge, 1, 8)
	})
	return bar
}

// TabUnderline 与分段控件共用位置插值，保留普通标签的下划线外观。
func TabUnderline(bar ui.Element, selected *ui.Signal[int], items []ui.Element) {
	slidingSelection(bar, selected, len(items), func(i int) ui.Element { return items[i] }, func(p *ui.Painter, r ui.Rect) {
		r.Y, r.H = r.Y+r.H-2, 2
		p.Fill(r, p.Theme().Accent, 1)
	})
}

func slidingSelection(bar ui.Element, selected *ui.Signal[int], count int, choice func(int) ui.Element, draw func(*ui.Painter, ui.Rect)) {
	ui.Watch(selected.Get, func(int, int) { bar.Repaint() })
	var from, to, shown ui.Rect
	var start time.Time
	last := -1
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		i := selected.Peek()
		if i < 0 || i >= count {
			last = -1
			return
		}
		target, parent := choice(i).LayoutBounds(), bar.LayoutBounds()
		target.X -= parent.X
		target.Y -= parent.Y
		if target.W <= 0 || target.H <= 0 {
			return
		}
		if last != i || target != to {
			from, to, start = shown, target, p.Now()
			if last < 0 || last == i || target.Y != from.Y {
				from = to
			}
			last = i
		}
		shown = to
		if p.ReduceMotion() {
			from = to
		} else if from != to {
			if d := p.Now().Sub(start); d < 240*time.Millisecond {
				u := segmentCurve(float32(d) / float32(240*time.Millisecond))
				shown = ui.Rect{X: from.X + (to.X-from.X)*u, Y: from.Y + (to.Y-from.Y)*u, W: from.W + (to.W-from.W)*u, H: from.H + (to.H-from.H)*u}
				p.RepaintNext()
			}
		}
		pill := shown
		pill.X += r.X
		pill.Y += r.Y
		draw(p, pill)
	})
}
