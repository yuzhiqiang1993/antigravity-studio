package kit

import (
	"math"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	spotlightDuration       = 2600 * time.Millisecond
	spotlightReduceDuration = 1800 * time.Millisecond
)

var spotlightSeq atomic.Uint64

// SpotlightMark 描述一次跨页或页内定位到具体配置项的高亮请求。
type SpotlightMark struct {
	ID  string
	Seq uint64
	At  time.Time
}

// FocusSpotlight 标记需要自动滚动并视觉增强的目标配置项。
func (p *Page) FocusSpotlight(id string) {
	if p == nil || p.Spotlight == nil || p.Ctx.Err() != nil {
		return
	}
	if id == "" {
		p.Spotlight.Set(SpotlightMark{})
		return
	}
	p.Spotlight.Set(SpotlightMark{
		ID:  id,
		Seq: spotlightSeq.Add(1),
		At:  p.window.Now(),
	})
}

// ClearSpotlight 清除当前待定位或进行中的高亮标记。
func (p *Page) ClearSpotlight() { p.FocusSpotlight("") }

// BindSpotlight 将配置卡片或列表行绑定为定位锚点：命中时自动滚入视野居中，
// 并以柔和的背景色慢速呼吸闪烁提示目标位置。
func (p *Page) BindSpotlight(el ui.Element, id string, radius float32, _ bool) ui.Element {
	if p == nil || p.Spotlight == nil || id == "" {
		return el
	}
	win := ui.Current()
	hidden := win.WindowHidden()
	var (
		lastSeq   uint64
		start     time.Time
		active    bool
		cancelEnd func()
	)
	stopTimer := func() {
		if cancelEnd != nil {
			cancelEnd()
			cancelEnd = nil
		}
	}
	ui.OnCleanup(func() {
		active = false
		stopTimer()
	})
	ui.Watch(p.Spotlight.Get, func(mark, _ SpotlightMark) {
		if mark.ID != id || mark.Seq == 0 {
			if active {
				active = false
				stopTimer()
				el.Repaint()
			}
			return
		}
		if mark.Seq == lastSeq {
			return
		}
		now := win.Now()
		if !mark.At.IsZero() && now.Sub(mark.At) >= spotlightDuration {
			return
		}
		lastSeq = mark.Seq
		start = now
		active = true
		stopTimer()
		if win.Preferences().ReduceMotion {
			cancelEnd = win.After(spotlightReduceDuration, func() {
				cancelEnd = nil
				active = false
				el.Repaint()
			})
		}
		el.Repaint()
		p.Post(func() {
			if !active {
				return
			}
			opts := ui.ScrollIntoViewOptions{Align: s.Center, NearestContainer: true}
			if !win.Preferences().ReduceMotion {
				anim := ui.Smooth
				opts.Animation = &anim
			}
			el.ScrollIntoView(opts)
		})
	})
	el.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		if !active || r.W <= 0 || r.H <= 0 {
			return
		}
		alpha, keepGoing := spotlightAlpha(pt.Now().Sub(start), pt.ReduceMotion())
		if alpha <= 0 {
			active = false
			return
		}
		t := pt.Theme()
		peak := float32(.13)
		if t.Dark {
			peak = .19
		}
		pt.Fill(r, t.Accent.Alpha(peak*alpha), radius)
		if keepGoing && !hidden.Peek() {
			pt.AnimationFrameRate(60)
		}
	})
	return el
}

// spotlightAlpha 返回慢速两次呼吸闪烁的强度（0..1）：柔和亮起、慢回落、再亮一次后平滑消隐。
func spotlightAlpha(elapsed time.Duration, reduceMotion bool) (float32, bool) {
	if elapsed < 0 {
		elapsed = 0
	}
	if reduceMotion {
		if elapsed >= spotlightReduceDuration {
			return 0, false
		}
		return .75, false
	}
	if elapsed >= spotlightDuration {
		return 0, false
	}
	// 两次完整正弦慢呼吸（单次约 1.3s），第二次略柔和收尾。
	p := float64(elapsed) / float64(spotlightDuration)
	pulse := 0.5 - 0.5*math.Cos(4*math.Pi*p)
	decay := 1.0 - 0.25*p
	return float32(pulse * decay), true
}
