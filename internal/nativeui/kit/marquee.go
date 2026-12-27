package kit

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Marquee 沿圆角卡片顺时针绘制严格内裁的光学流光边框。
// 直边使用硬件线性渐变填充，圆角使用精确子弧渐变描边，避免接缝、外溢和宽扁卡片角速度畸变。
func Marquee(p *ui.Painter, r ui.Rect, radius, beam float32, head, tail s.Color) {
	dark := p.Theme().Dark
	rawHead := p.Theme().Resolve(head)
	base := refineBeamColor(rawHead, dark)
	accent := derivePrismAccent(base, rawHead, p.Theme().Resolve(tail), dark)
	if p.ReduceMotion() {
		drawStaticRim(p, r, radius, base, accent, dark)
		return
	}
	rim := makePerimeter(r, radius, 0.9)
	if rim.length <= 0 {
		return
	}
	beamFrac := min(max(beam, 0.16), 0.52)
	period := int64(4600 * math.Sqrt(float64(rim.length)/960))
	ms := p.Now().UnixMilli()
	// 同屏多张不同色卡片按颜色稳定错开起始相位，避免机械齐步走且移动布局时不跳帧。
	phaseShift := float32((uint32(rawHead.R)*73+uint32(rawHead.G)*151+uint32(rawHead.B)*283)%1000) / 1000
	end := float32(math.Mod(float64(ms%period)/float64(period)+float64(phaseShift), 1))
	breath := float32(0.92 + 0.08*math.Cos(float64(ms%4000)*math.Pi/2000))
	drawActiveMarquee(p, r, radius, rim, base, accent, end, beamFrac, breath, dark)
	p.AnimationFrameRate(60)
}

func drawStaticRim(p *ui.Painter, r ui.Rect, radius float32, base, accent s.Color, dark bool) {
	p.Clip(r, radius, func() {
		topH := float32(1.5)
		p.FillGradient(
			ui.Rect{X: r.X, Y: r.Y, W: r.W, H: topH},
			ui.LinearGradient{Angle: 90, Oklab: true, Stops: []ui.GradientStop{
				{At: 0.08, Color: base.Alpha(0)},
				{At: 0.50, Color: accent.Alpha(pickAlpha(dark, 0.72, 0.86))},
				{At: 0.92, Color: base.Alpha(0)},
			}},
			0,
		)
	})
	p.Border(r, base.Alpha(pickAlpha(dark, 0.58, 0.70)), 1.4, radius)
}

func drawActiveMarquee(p *ui.Painter, r ui.Rect, radius float32, rim perimeter, base, accent s.Color, end, beamFrac, breath float32, dark bool) {
	white := s.Hex("#FFFFFF")
	beamLen := rim.length * beamFrac
	startDist := end*rim.length - beamLen
	peakPt := rim.pointAt(startDist + beamLen*0.88)
	inner1 := makePerimeter(r, radius, 2.0)
	inner2 := makePerimeter(r, radius, 3.8)
	core := makePerimeter(r, radius, 0.85)
	echoFrac := min(0.20, max(0.14, (1-beamFrac)*0.32))
	echoLen := rim.length * echoFrac
	echoStart := (end+0.5)*rim.length - echoLen

	p.Clip(r, radius, func() {
		washA := pickAlpha(dark, 0.085, 0.17) * breath
		washR := min(76, max(44, min(r.W, r.H)*0.78))
		p.FillRadialGradient(
			ui.Rect{X: peakPt.X - washR, Y: peakPt.Y - washR, W: 2 * washR, H: 2 * washR},
			ui.RadialGradient{Radius: washR, Oklab: true, Stops: []ui.GradientStop{
				{At: 0, Color: accent.Alpha(washA)},
				{At: 0.42, Color: base.Alpha(washA * 0.36)},
				{At: 1, Color: base.Alpha(0)},
			}},
			washR,
		)
		inner2.drawRibbon(p, startDist, beamLen, 5.2, func(q float32) s.Color {
			return base.Mix(accent, q).Alpha(pickAlpha(dark, 0.065, 0.11) * ribbonEnvelope(q))
		})
		inner1.drawRibbon(p, startDist, beamLen, 3.0, func(q float32) s.Color {
			return base.Mix(accent, q).Alpha(pickAlpha(dark, 0.14, 0.24) * ribbonEnvelope(q))
		})
		rim.drawRibbon(p, echoStart, echoLen, 1.35, func(q float32) s.Color {
			return base.Alpha(ribbonEnvelope(q) * pickAlpha(dark, 0.30, 0.36))
		})
		rimWidth := pickAlpha(dark, 1.9, 1.8)
		rim.drawRibbon(p, startDist, beamLen, rimWidth, func(q float32) s.Color {
			col := base.Mix(accent, max(0, (q-0.30)/0.60))
			if dark {
				col = col.Mix(white, coreEnvelope(q)*0.55)
			}
			return col.Alpha(ribbonEnvelope(q) * pickAlpha(dark, 0.96, 0.98))
		})
		core.drawRibbon(p, startDist, beamLen, 0.85, func(q float32) s.Color {
			ce := coreEnvelope(q)
			if ce <= 0 {
				return s.Transparent
			}
			if dark {
				return white.Alpha(ce * 0.90)
			}
			return accent.Mix(white, 0.55).Alpha(ce * 0.45)
		})
	})
}

func pickAlpha(dark bool, lightVal, darkVal float32) float32 {
	if dark {
		return darkVal
	}
	return lightVal
}

// ribbonEnvelope 丝滑光学丝带包络：长拖尾渐入，88% 处达峰，末端 12% 柔和归零。
func ribbonEnvelope(q float32) float32 {
	if q <= 0 || q >= 1 {
		return 0
	}
	const peak = float32(0.88)
	if q <= peak {
		t := q / peak
		return t * t * (0.35 + 0.65*t)
	}
	t := (1 - q) / (1 - peak)
	return t * t * (3 - 2*t)
}

// coreEnvelope 锋芒亮芯包络：仅点亮光带前 35% 中心丝线，替代突兀的胶囊或圆点头部。
func coreEnvelope(q float32) float32 {
	if q <= 0.56 || q >= 0.99 {
		return 0
	}
	const peak = float32(0.88)
	if q <= peak {
		t := (q - 0.56) / (peak - 0.56)
		return t * t
	}
	t := (0.99 - q) / (0.99 - peak)
	return t * t * (3 - 2*t)
}

type perimeter struct {
	x, y, u, v, a, w, h, arc, length float32
}

func makePerimeter(r ui.Rect, radius, inset float32) perimeter {
	x, y, u, v := r.X+inset, r.Y+inset, r.X+r.W-inset, r.Y+r.H-inset
	if u <= x || v <= y {
		return perimeter{}
	}
	a := max(0, min(radius-inset, min((u-x)/2, (v-y)/2)))
	w, h := max(0, u-x-2*a), max(0, v-y-2*a)
	arc := a * math.Pi / 2
	return perimeter{x, y, u, v, a, w, h, arc, 2 * (w + h + 2*arc)}
}

func (tr perimeter) pointAt(dist float32) ui.Point {
	d := float32(math.Mod(float64(dist), float64(tr.length)))
	if d < 0 {
		d += tr.length
	}
	if d <= tr.w {
		return ui.Point{X: tr.x + tr.a + d, Y: tr.y}
	}
	d -= tr.w
	if d <= tr.arc && tr.a > 0 {
		return cornerPoint(tr.u-tr.a, tr.y+tr.a, tr.a, -math.Pi/2+float64(d/tr.a))
	}
	d -= tr.arc
	if d <= tr.h {
		return ui.Point{X: tr.u, Y: tr.y + tr.a + d}
	}
	d -= tr.h
	if d <= tr.arc && tr.a > 0 {
		return cornerPoint(tr.u-tr.a, tr.v-tr.a, tr.a, float64(d/tr.a))
	}
	d -= tr.arc
	if d <= tr.w {
		return ui.Point{X: tr.u - tr.a - d, Y: tr.v}
	}
	d -= tr.w
	if d <= tr.arc && tr.a > 0 {
		return cornerPoint(tr.x+tr.a, tr.v-tr.a, tr.a, math.Pi/2+float64(d/tr.a))
	}
	d -= tr.arc
	if d <= tr.h {
		return ui.Point{X: tr.x, Y: tr.v - tr.a - d}
	}
	d -= tr.h
	if tr.a > 0 {
		return cornerPoint(tr.x+tr.a, tr.y+tr.a, tr.a, math.Pi+float64(d/tr.a))
	}
	return ui.Point{X: tr.x + tr.a, Y: tr.y}
}

func cornerPoint(cx, cy, r float32, angle float64) ui.Point {
	return ui.Point{X: cx + r*float32(math.Cos(angle)), Y: cy + r*float32(math.Sin(angle))}
}

func (tr perimeter) drawRibbon(p *ui.Painter, startDist, beamLen, width float32, colorAt func(q float32) s.Color) {
	if beamLen <= 0 || tr.length <= 0 {
		return
	}
	type segment struct {
		s0, s1 float32
		kind   int
	}
	c0 := tr.w
	c1 := c0 + tr.arc
	c2 := c1 + tr.h
	c3 := c2 + tr.arc
	c4 := c3 + tr.w
	c5 := c4 + tr.arc
	c6 := c5 + tr.h
	c7 := c6 + tr.arc
	segs := [8]segment{
		{0, c0, 0}, {c0, c1, 4}, {c1, c2, 1}, {c2, c3, 5},
		{c3, c4, 2}, {c4, c5, 6}, {c5, c6, 3}, {c6, c7, 7},
	}
	for _, shift := range [3]float32{-tr.length, 0, tr.length} {
		for _, sg := range segs {
			a0 := max(startDist, sg.s0+shift)
			a1 := min(startDist+beamLen, sg.s1+shift)
			if a1 <= a0+0.05 {
				continue
			}
			q0, q1 := (a0-startDist)/beamLen, (a1-startDist)/beamLen
			l0, l1 := a0-(sg.s0+shift), a1-(sg.s0+shift)
			if sg.kind < 4 {
				tr.drawStraight(p, sg.kind, l0, l1, width, q0, q1, colorAt)
			} else {
				tr.drawCorner(p, sg.kind-4, l0, l1, width, q0, q1, colorAt)
			}
		}
	}
}

func sampleRibbonStops(q0, q1 float32, count int, colorAt func(float32) s.Color) []ui.GradientStop {
	stops := make([]ui.GradientStop, count)
	for i := range count {
		t := float32(i) / float32(count-1)
		stops[i] = ui.GradientStop{At: t, Color: colorAt(q0 + (q1-q0)*t)}
	}
	return stops
}

func (tr perimeter) drawStraight(p *ui.Painter, side int, l0, l1, width, q0, q1 float32, colorAt func(float32) s.Color) {
	var rect ui.Rect
	var angle float32
	switch side {
	case 0:
		rect, angle = ui.Rect{X: tr.x + tr.a + l0, Y: tr.y - width/2, W: l1 - l0, H: width}, 90
	case 1:
		rect, angle = ui.Rect{X: tr.u - width/2, Y: tr.y + tr.a + l0, W: width, H: l1 - l0}, 180
	case 2:
		rect, angle = ui.Rect{X: tr.u - tr.a - l1, Y: tr.v - width/2, W: l1 - l0, H: width}, 270
	case 3:
		rect, angle = ui.Rect{X: tr.x - width/2, Y: tr.v - tr.a - l1, W: width, H: l1 - l0}, 0
	}
	p.FillGradient(rect, ui.LinearGradient{Angle: angle, Stops: sampleRibbonStops(q0, q1, 7, colorAt), Oklab: true}, 0)
}

func (tr perimeter) drawCorner(p *ui.Painter, corner int, l0, l1, width, q0, q1 float32, colorAt func(float32) s.Color) {
	if tr.a <= 0 {
		return
	}
	var cx, cy float32
	var baseAng float64
	switch corner {
	case 0:
		cx, cy, baseAng = tr.u-tr.a, tr.y+tr.a, -math.Pi/2
	case 1:
		cx, cy, baseAng = tr.u-tr.a, tr.v-tr.a, 0
	case 2:
		cx, cy, baseAng = tr.x+tr.a, tr.v-tr.a, math.Pi/2
	case 3:
		cx, cy, baseAng = tr.x+tr.a, tr.y+tr.a, math.Pi
	}
	ang0, ang1 := baseAng+float64(l0/tr.a), baseAng+float64(l1/tr.a)
	delta := ang1 - ang0
	if delta < 0.002 {
		return
	}
	k := float32(4.0 / 3.0 * math.Tan(delta/4))
	c0, s0 := float32(math.Cos(ang0)), float32(math.Sin(ang0))
	c1, s1 := float32(math.Cos(ang1)), float32(math.Sin(ang1))
	p0 := ui.Point{X: cx + tr.a*c0, Y: cy + tr.a*s0}
	p1 := ui.Point{X: cx + tr.a*c1, Y: cy + tr.a*s1}
	cp0 := ui.Point{X: p0.X - tr.a*k*s0, Y: p0.Y + tr.a*k*c0}
	cp1 := ui.Point{X: p1.X + tr.a*k*s1, Y: p1.Y - tr.a*k*c1}
	var path ui.Path
	path.MoveTo(p0.X, p0.Y).CubeTo(cp0.X, cp0.Y, cp1.X, cp1.Y, p1.X, p1.Y).Cap(ui.ButtCap)
	angle := float32(math.Atan2(float64(p1.X-p0.X), float64(-(p1.Y-p0.Y))) * 180 / math.Pi)
	p.StrokePathGradient(&path, width, ui.LinearGradient{Angle: angle, Stops: sampleRibbonStops(q0, q1, 5, colorAt), Oklab: true})
}

// refineBeamColor 在浅色模式下温和提纯会话色，避免白底上发灰发暗，同时保持原色相辨识度。
func refineBeamColor(c s.Color, dark bool) s.Color {
	if dark {
		return c
	}
	h, sat, l := rgbToHSL(c)
	sat = min(0.76, max(sat, sat*1.28+0.08))
	l = min(0.47, max(0.38, l))
	return hslToRGB(h, sat, l)
}

func derivePrismAccent(base, head, tail s.Color, dark bool) s.Color {
	if head.R != tail.R || head.G != tail.G || head.B != tail.B {
		return refineBeamColor(tail, dark)
	}
	h, sat, l := rgbToHSL(base)
	h = math.Mod(h+10.0/360.0+1, 1)
	sat = min(0.92, sat+0.06)
	if dark {
		l = min(0.82, l+0.05)
	} else {
		l = min(0.52, l+0.04)
	}
	return hslToRGB(h, sat, l)
}

func rgbToHSL(c s.Color) (h, sat, l float64) {
	rf, gf, bf := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	mx, mn := max(rf, max(gf, bf)), min(rf, min(gf, bf))
	l = (mx + mn) / 2
	if mx == mn {
		return 0, 0, l
	}
	d := mx - mn
	if l > 0.5 {
		sat = d / (2 - mx - mn)
	} else {
		sat = d / (mx + mn)
	}
	switch mx {
	case rf:
		h = (gf - bf) / d
		if gf < bf {
			h += 6
		}
	case gf:
		h = (bf-rf)/d + 2
	default:
		h = (rf-gf)/d + 4
	}
	return h / 6, sat, l
}

func hslToRGB(h, sat, l float64) s.Color {
	if sat == 0 {
		v := uint8(math.Round(l * 255))
		return s.RGB(v, v, v)
	}
	q := l * (1 + sat)
	if l >= 0.5 {
		q = l + sat - l*sat
	}
	p := 2*l - q
	return s.RGB(hueByte(p, q, h+1.0/3), hueByte(p, q, h), hueByte(p, q, h-1.0/3))
}

func hueByte(p, q, t float64) uint8 {
	if t < 0 {
		t++
	}
	if t > 1 {
		t--
	}
	var v float64
	switch {
	case t < 1.0/6:
		v = p + (q-p)*6*t
	case t < 0.5:
		v = q
	case t < 2.0/3:
		v = p + (q-p)*(2.0/3-t)*6
	default:
		v = p
	}
	return uint8(math.Round(v * 255))
}
