package overview

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 用实际尺寸的内缩圆角路径截取弧长。跨越起点时拆开两段，流光宽度和速度与旧版一致。
func marquee(p *ui.Painter, r ui.Rect, c s.Color) {
	head := c
	if !p.Theme().Dark {
		head = c.Mix(s.Hex("#000"), .3)
	}
	if p.ReduceMotion() {
		p.Border(r, head, 1.6, 12)
		return
	}
	const radius = 11.2
	const k = radius * .55228475
	x, y, u, v := r.X+.8, r.Y+.8, r.X+r.W-.8, r.Y+r.H-.8
	if u-x < 2*radius || v-y < 2*radius {
		return
	}
	path := new(ui.Path).MoveTo(x+radius, y).LineTo(u-radius, y).CubeTo(u-radius+k, y, u, y+radius-k, u, y+radius).
		LineTo(u, v-radius).CubeTo(u, v-radius+k, u-radius+k, v, u-radius, v).LineTo(x+radius, v).CubeTo(x+radius-k, v, x, v-radius+k, x, v-radius).
		LineTo(x, y+radius).CubeTo(x, y+radius-k, x+radius-k, y, x+radius, y).Close().Cap(ui.RoundCap)
	perimeter := 2*(u-x+v-y-4*radius) + 2*math.Pi*radius
	period := int64(5000 * math.Sqrt(float64(perimeter)/960))
	ms := p.Now().UnixMilli()
	end := cycle(ms, period)
	stroke := func(start, length, width float32, color s.Color) {
		if start < 0 {
			start++
		}
		if start+length > 1 {
			p.StrokePath(path.Trim(0, start+length-1), width, color)
		}
		p.StrokePath(path.Trim(start, min(1, start+length)), width, color)
	}
	const beam = .34
	stroke(end-beam, beam, 7, head.Alpha(.13))
	stroke(end-beam*.82, beam*.82, 4.2, head.Alpha(.28))
	white := s.Hex("#fff")
	tail := c.Alpha(pair(p.Theme().Dark, .85, .55))
	for i := range 16 {
		q := float32(i+1) / 16
		color := tail.Mix(head, q)
		if q > .8 {
			color = head.Mix(white, (q-.8)*1.5)
		}
		width := 1 + 1.28*float32(math.Pow(float64(q), 1.4))
		alpha := .12 + .88*float32(math.Pow(float64(q), 1.3))
		if i == 1 {
			path.Cap(ui.ButtCap)
		} else if i == 15 {
			path.Cap(ui.RoundCap)
		}
		stroke(end-beam+beam*float32(i)/16, beam/16+.35/perimeter, width, color.Alpha(alpha))
	}
	pulse := .5 - .5*float32(math.Cos(float64(cycle(ms, 4000))*2*math.Pi))
	highlight := func(width float32, c s.Color) { stroke(end-8/perimeter, 8/perimeter, width, c) }
	highlight(6.4, head.Alpha(.22+.16*pulse))
	highlight(3.2, head.Alpha(.55+.35*pulse))
	highlight(2.2, head.Mix(white, .12*pulse))
	highlight(1, white.Alpha(.92+.08*pulse))
	p.AnimationFrameRate(60)
}
