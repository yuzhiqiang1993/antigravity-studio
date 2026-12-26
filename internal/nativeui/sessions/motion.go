package sessions

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	menuEnter   = s.Of(s.Enter(s.Opacity(0), s.Scale(.97)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.CubicBezier(0, 0, .58, 1)}, Pose: true, Opacity: true}))
	timerMotion = ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: flashEase}})
	standard    = ui.CubicBezier(.4, 0, .2, 1)
	entrance    = ui.CubicBezier(.22, 1, .36, 1)
	flashEase   = ui.CubicBezier(.2, 0, 0, 1)
	feedback    = s.When(func() bool { return !ui.Current().Preferences().ReduceMotion }, ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: standard}, Colors: true, Pose: true, Opacity: true}))
)

func enter(y float32, delay time.Duration) s.Attr {
	end := 260 * time.Millisecond
	options := ui.KeyframeOptions{Delay: delay}
	opacity := ui.Keyframes([]ui.Keyframe{{Value: 0}, {At: end, Value: 1, Ease: entrance}}, options)
	shift := ui.Keyframes([]ui.Keyframe{{Value: y}, {At: end, Value: 0, Ease: entrance}}, options)
	return s.Of(ui.LiveOpacity(opacity), ui.LivePose(ui.AnimatedPose{Y: shift}))
}

func pop(value func() string, scale float32) s.Attr {
	x := ui.NewAnimated(1, ui.Animation{Duration: 360 * time.Millisecond, Ease: ui.CubicBezier(.34, 1.56, .64, 1)})
	initial := true
	ui.Watch(value, func(now, _ string) {
		if initial {
			initial = false
			return
		}
		if now != "" {
			x.Jump(scale)
			x.Set(1)
		}
	})
	return ui.LivePose(ui.AnimatedPose{Scale: x})
}

func spin() s.Attr {
	angle := ui.Keyframes([]ui.Keyframe{{Value: 0}, {At: time.Second, Value: 360, Ease: ui.Linear}}, ui.KeyframeOptions{Repeat: ui.RepeatForever})
	return ui.LivePose(ui.AnimatedPose{Rotate: angle})
}

func pulse(low float32, half time.Duration, ease ui.Easing) s.Attr {
	alpha := ui.Keyframes([]ui.Keyframe{{Value: 1}, {At: half, Value: low, Ease: ease}, {At: 2 * half, Value: 1, Ease: ease}}, ui.KeyframeOptions{Repeat: ui.RepeatForever})
	return ui.LiveOpacity(alpha)
}

func progressTrack(color s.Color, bottom bool) {
	start := ui.Current().Now()
	bar := ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Height(2), s.Overflow(s.Clip))
	if bottom {
		bar.Style(s.Bottom(0), s.Height(3), s.Background(color.Alpha(.14)))
	} else {
		bar.Style(s.Top(0))
	}
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Clip(r, 0, func() {
			if !p.ReduceMotion() {
				const period = 1100 * time.Millisecond
				x := standard(float32(p.Now().Sub(start)%period) / float32(period))
				r.W /= 3
				r.X += r.W * (4.2*x - 1)
				p.AnimationFrame()
			}
			p.Fill(r, color, 1.5)
		})
	})
}

// 时间戳只与上一批真实数据比较，筛选、滚动和重建行都不能重新触发高亮。
func markUpdates(prev, next *catalog, now time.Time) {
	if len(prev.items) == 0 {
		return
	}
	old := make(map[string]*entry, len(prev.items))
	for _, e := range prev.items {
		old[e.ID] = e
	}
	for _, e := range next.items {
		if before := old[e.ID]; before != nil && e.UpdatedAtEpochMillis > before.UpdatedAtEpochMillis {
			e.flash = now
			e.previousRatio = before.ratio()
		}
	}
}

func flashRow(row ui.Element, start time.Time) {
	if start.IsZero() {
		return
	}
	row.DrawOver(func(p *ui.Painter, r ui.Rect) {
		const duration = 900 * time.Millisecond
		d := p.Now().Sub(start)
		if p.ReduceMotion() || d >= duration {
			return
		}
		alpha := .45 * (1 - flashEase(float32(d)/float32(duration)))
		p.Border(r, s.Palette.Accent.Alpha(alpha), 2, 0)
		p.AnimationFrame()
	})
}
