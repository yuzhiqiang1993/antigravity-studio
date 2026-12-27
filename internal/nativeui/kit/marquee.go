package kit

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Marquee 沿圆角卡片顺时针绘制流光。直边片段直接填充，只有跨圆角时才需要路径蒙版。
func Marquee(p *ui.Painter, r ui.Rect, radius, beam float32, head, tail s.Color) {
	if p.ReduceMotion() {
		p.Border(r, head, 1.6, radius)
		return
	}
	x, y, u, v := r.X+.8, r.Y+.8, r.X+r.W-.8, r.Y+r.H-.8
	a := radius - .8
	w, h := u-x-2*a, v-y-2*a
	if w <= 0 || h <= 0 {
		return
	}
	arc := a * math.Pi / 2
	length := 2 * (w + h + 2*arc)
	period := int64(5000 * math.Sqrt(float64(length)/960))
	ms := p.Now().UnixMilli()
	end := float32(ms%period) / float32(period)
	var path ui.Path
	built, round := false, true
	stroke := func(start, span, width float32, color s.Color) {
		if start < 0 {
			start++
		}
		pos, size := start*length, span*length
		cap := float32(0)
		if round {
			cap = width / 2
		}
		// 后半圈与前半圈中心对称，端点从左上圆角的切点算起。
		reverse := pos >= length/2
		if reverse {
			pos -= length / 2
		}
		if pos+size <= w {
			left, top := x+a+pos, y
			if reverse {
				left, top = u-a-pos-size, v
			}
			p.Fill(ui.Rect{X: left - cap, Y: top - width/2, W: size + 2*cap, H: width}, color, cap)
			return
		}
		pos -= w + arc
		if pos >= 0 && pos+size <= h {
			left, top := u, y+a+pos
			if reverse {
				left, top = x, v-a-pos-size
			}
			p.Fill(ui.Rect{X: left - width/2, Y: top - cap, W: width, H: size + 2*cap}, color, cap)
			return
		}
		if !built {
			built = true
			k := a * .55228475
			path.MoveTo(x+a, y).LineTo(u-a, y).CubeTo(u-a+k, y, u, y+a-k, u, y+a).
				LineTo(u, v-a).CubeTo(u, v-a+k, u-a+k, v, u-a, v).LineTo(x+a, v).CubeTo(x+a-k, v, x, v-a+k, x, v-a).
				LineTo(x, y+a).CubeTo(x, y+a-k, x+a-k, y, x+a, y).Close()
		}
		if round {
			path.Cap(ui.RoundCap)
		} else {
			path.Cap(ui.ButtCap)
		}
		if start+span > 1 {
			p.StrokePath(path.Trim(0, start+span-1), width, color)
		}
		p.StrokePath(path.Trim(start, min(1, start+span)), width, color)
	}
	stroke(end-beam*.72, beam*.72, 7, head.Alpha(.13))
	stroke(end-beam*.82, beam*.82, 4.2, head.Alpha(.28))
	white := s.Hex("#fff")
	for i := range 16 {
		round = i == 0 || i == 15
		q := float32(i+1) / 16
		color := tail.Mix(head, q).Mix(white, max(0, q-.8)*1.5)
		width := 1 + 1.28*float32(math.Pow(float64(q), 1.4))
		alpha := .12 + .88*float32(math.Pow(float64(q), 1.3))
		stroke(end-beam+beam*float32(i)/16, beam/16+.35/length, width, color.Alpha(alpha))
	}
	pulse := .5 - .5*float32(math.Cos(float64(ms%4000)*math.Pi/2000))
	d := 8 / length
	stroke(end-d, d, 6.4, head.Alpha(.22+.16*pulse))
	stroke(end-d, d, 3.2, head.Alpha(.55+.35*pulse))
	stroke(end-d, d, 2.2, head.Mix(white, .12*pulse))
	stroke(end-d, d, 1, white.Alpha(.92+.08*pulse))
	p.AnimationFrameRate(60)
}
