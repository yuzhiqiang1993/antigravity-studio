package activity

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	success      = s.LightDark(s.Hex("#064e3b"), s.Hex("#a7f3d0"))
	warning      = s.LightDark(s.Hex("#78350f"), s.Hex("#fde68a"))
	negative     = s.LightDark(s.Hex("#7f1d1d"), s.Hex("#fecaca"))
	info         = s.LightDark(s.Hex("#075985"), s.Hex("#bae6fd"))
	standard     = ui.CubicBezier(.4, 0, .2, 1)
	gentle       = ui.CubicBezier(.42, 0, .58, 1)
	powerOut     = ui.CubicBezier(.22, 1, .36, 1)
	feedback     = s.When(motionEnabled, ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: standard}}))
	actionMotion = s.When(motionEnabled, s.GroupHover(s.Y(-1), s.Scale(1.08)), s.GroupFocusWithin(s.Y(-1), s.Scale(1.08)), s.GroupPressed(s.Scale(.9), s.Y(0), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 70 * time.Millisecond, Ease: ui.CubicBezier(.2, 0, 0, 1)}})),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.CubicBezier(.2, 0, 0, 1)}}))
)

func motionEnabled() bool { return !ui.Current().Preferences().ReduceMotion }

func (a *screen) scrollToTop(smooth bool) {
	if a.list == nil {
		return
	}
	if smooth {
		a.list.ScrollTo(0, s.Start, ui.Smooth)
		return
	}
	a.list.ScrollTo(0, s.Start)
}

// 对应 useSmoothListMotion。只有视图切换和由空到有时淡入整表，普通补全不会重播。
type logBatch struct{ logs []model.ActivityLog }
type logView struct {
	query              *model.ActivityQuery
	timeline, detailed bool
}

type listFrame struct {
	logView
	data *logBatch
}

type listMotion struct {
	fade  *ui.Animated
	added map[string]time.Duration
	at    time.Time
}

func (a *screen) listMotion(batch *ui.Memo[*logBatch]) *listMotion {
	m := &listMotion{fade: ui.NewAnimated(1, ui.Smooth)}
	var seen map[string]bool
	changed := false
	ui.Watch(func() listFrame {
		return listFrame{logView{a.query.Get(), a.timeline.Get(), a.detailed.Get()}, batch.Get()}
	}, func(v, prev listFrame) {
		changed = changed || prev.query != nil && v.logView != prev.logView
		m.added = nil
		if v.data == nil {
			seen = nil
			return
		}
		logs := v.data.logs
		if prev.query != nil && len(logs) > 0 && motionEnabled() {
			switch {
			case changed:
				if ui.Untrack(m.fade.Settled) {
					m.fade.Jump(.78)
					m.fade.Animate(1, ui.Animation{Duration: 160 * time.Millisecond, Ease: powerOut})
				}
			case len(seen) == 0:
				m.fade.Jump(.68)
				m.fade.Animate(1, ui.Animation{Duration: 180 * time.Millisecond, Ease: powerOut})
			default:
				m.added = headInsertions(logs, seen)
				m.at = ui.Current().Now()
			}
		}
		changed = false
		seen = make(map[string]bool, len(logs))
		for i := range logs {
			seen[logs[i].ID] = true
		}
	})
	return m
}

func headInsertions(logs []model.ActivityLog, seen map[string]bool) map[string]time.Duration {
	var added map[string]time.Duration
	for i, l := range logs {
		if seen[l.ID] {
			continue
		}
		if i >= 4 {
			return nil
		}
		if added == nil {
			added = make(map[string]time.Duration, 4)
		}
		added[l.ID] = time.Duration(len(added)) * 20 * time.Millisecond
	}
	return added
}

func (m *listMotion) enter(el ui.Element, id string) {
	if delay, ok := m.added[id]; ok && ui.Current().Now().Sub(m.at) < 180*time.Millisecond {
		delete(m.added, id)
		// 虚拟行随滚动回收，不能把每一次重新挂载都当成新日志进场。
		curve := ui.Animation{Duration: 180 * time.Millisecond, Delay: delay, Ease: powerOut}
		y, opacity := ui.NewAnimated(-4, curve), ui.NewAnimated(.2, curve)
		el.Style(ui.LivePose(ui.AnimatedPose{Y: y}), ui.LiveOpacity(opacity))
		y.Set(0)
		opacity.Set(1)
	}
}

func gentleDot(size int) {
	start := ui.Current().Now()
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.TextColor(kit.TitleColor)).Draw(func(p *ui.Painter, r ui.Rect) {
		opacity := float32(1)
		if !p.ReduceMotion() {
			t := float32(p.Now().Sub(start).Milliseconds()%2200) / 1100
			if t > 1 {
				t = 2 - t
			}
			opacity -= .55 * gentle(t)
			p.AnimationFrame()
		}
		p.Fill(ui.Rect{X: r.X - 4, Y: r.Y - 4, W: r.W + 8, H: r.H + 8}, s.Palette.Accent.Alpha(.16*opacity), 12)
		p.Fill(r, p.Theme().Resolve(s.Palette.Accent).Alpha(opacity), 8)
	})
}

func pendingDot() {
	start := ui.Current().Now()
	ui.Box().Style(s.Width(16), s.Height(16), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		mid := r.Center()
		t := float32(.55)
		if !p.ReduceMotion() {
			t = powerOut(min(1, float32(p.Now().Sub(start).Milliseconds()%1800)/1350))
			p.AnimationFrame()
		}
		half := 4.5 * (.78 + .87*t)
		p.Fill(ui.Rect{X: mid.X - half, Y: mid.Y - half, W: 2 * half, H: 2 * half}, s.Palette.Accent.Alpha(.7*(1-t)), 8)
		p.Fill(ui.Rect{X: mid.X - 3.5, Y: mid.Y - 3.5, W: 7, H: 7}, s.Palette.Accent, 4)
	})
}

func (a *screen) loadingBar() {
	slow := ui.NewSignal(false)
	ui.Watch(a.loading.Get, func(loading, _ bool) {
		slow.Set(false)
		if loading {
			ui.OnCleanup(ui.Current().After(150*time.Millisecond, func() { slow.Set(true) }))
		}
	})
	ui.Show(slow, func() {
		start := ui.Current().Now()
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(2), s.Background(s.Palette.Accent.Alpha(.14))).Draw(func(p *ui.Painter, r ui.Rect) {
			if p.ReduceMotion() {
				p.Fill(r, s.Palette.Accent.Alpha(.8), 1)
				return
			}
			t := standard(float32(p.Now().Sub(start).Milliseconds()%1100) / 1100)
			bar := r
			bar.W /= 3
			bar.X += bar.W * (4.2*t - 1)
			p.Fill(r.Intersect(bar), s.Palette.Accent.Alpha(.80), 1)
			p.AnimationFrame()
		})
	})
}

func (a *screen) skeleton() {
	ui.Column().Style(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.65)), s.Radius(12), s.Background(surfaceVariant(0)), s.Overflow(s.Clip)).Children(func() {
		ui.Text(a.T("activityLoadingLogs")).Style(kit.MutedStyle, s.FontWeight(s.Medium), s.Background(surfaceVariant(.34)), s.Padding(8, 16))
		start := ui.Current().Now()
		for range 6 {
			ui.Box().Style(s.Height(46), s.NoShrink(true), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.42))).Draw(func(p *ui.Painter, r ui.Rect) {
				phase := float32(0)
				if !p.ReduceMotion() {
					phase = 4 * float32(p.Now().Sub(start).Milliseconds()%1200) / 1200
					p.AnimationFrame()
				}
				block := func(x, w, h float32) {
					if x+w > r.W-16 {
						return
					}
					b := ui.Rect{X: r.X + x, Y: r.Y + (r.H-h)/2, W: w, H: h}
					p.Fill(b, s.Palette.Border.Alpha(.15), 7)
					p.Clip(b, 7, func() {
						for _, off := range []float32{1, 3, 5} {
							left := b.X + w*(off-phase)
							if left > b.X+w*1.5 || left < b.X-w*.5 {
								continue
							}
							for i := range 2 {
								lo, hi := s.Palette.Border.Alpha(0), s.Palette.Border.Alpha(.4)
								if i > 0 {
									lo, hi = hi, lo
								}
								p.FillGradient(ui.Rect{X: left + float32(i-1)*w/2, Y: b.Y, W: w / 2, H: h}, ui.LinearGradient{From: lo, To: hi, Angle: 90}, 0)
							}
						}
					})
				}
				block(16, 56, 14)
				block(84, 80, 20)
				if r.W > 420 {
					block(176, min(176, r.W-392), 14)
				}
				if r.W > 712 {
					block(364, 128, 14)
				}
				if r.W > 380 {
					block(r.W-200, 48, 14)
					block(r.W-136, 56, 14)
					block(r.W-64, 48, 16)
				}
			})
		}
	})
}
