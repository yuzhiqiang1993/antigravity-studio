package usage

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

type benchmarkZone int

const (
	zoneNone benchmarkZone = iota
	zoneBelow
	zoneLow
	zoneCore
	zoneHigh
	zoneAbove
	zoneBelowMid
	zoneNearMid
	zoneAboveMid
)

type coreLayout struct {
	leftTail, rightTail     bool
	coreStart, mid, coreEnd float64
}

func clampRatio(v float64) float64 {
	return min(1, max(0, v))
}

func (b benchmark) showCore(m currency) bool {
	if !b.hasCore || b.single(m) || m.formatQuota(b.p25) == m.formatQuota(b.p75) {
		return false
	}
	leftTail := b.p25 > b.low && m.formatQuota(b.p25) != m.formatQuota(b.low)
	rightTail := b.high > b.p75 && m.formatQuota(b.high) != m.formatQuota(b.p75)
	return leftTail || rightTail
}

func (b benchmark) coreLayout(m currency) coreLayout {
	leftTail := b.p25 > b.low && m.formatQuota(b.p25) != m.formatQuota(b.low)
	rightTail := b.high > b.p75 && m.formatQuota(b.high) != m.formatQuota(b.p75)
	switch {
	case leftTail && rightTail:
		return coreLayout{leftTail: true, rightTail: true, coreStart: .25, mid: .5, coreEnd: .75}
	case leftTail:
		return coreLayout{leftTail: true, coreStart: .25, mid: .625, coreEnd: 1}
	default:
		return coreLayout{rightTail: true, coreStart: 0, mid: .375, coreEnd: .75}
	}
}

// 线性标尺用于少于 4 个安装的桶；超界本机值贴边标示，不改变社区起止金额。
func (b benchmark) position(usd float64) float64 {
	if b.high-b.low <= 1e-9 {
		return .5
	}
	return clampRatio((usd - b.low) / (b.high - b.low))
}

func (b benchmark) mineZone(m currency) benchmarkZone {
	if !b.mine || b.window.Local == nil {
		return zoneNone
	}
	usd := b.window.Local.EstimatedCostUSD
	amt := m.formatQuota(usd)
	if b.showCore(m) {
		segs := b.coreLayout(m)
		switch {
		case usd < b.low && amt != m.formatQuota(b.low):
			return zoneBelow
		case usd > b.high && amt != m.formatQuota(b.high):
			return zoneAbove
		case segs.leftTail && usd < b.p25 && amt != m.formatQuota(b.p25):
			return zoneLow
		case segs.rightTail && usd > b.p75 && amt != m.formatQuota(b.p75):
			return zoneHigh
		default:
			return zoneCore
		}
	}
	if b.bounded && !b.single(m) {
		switch {
		case usd < b.low && amt != m.formatQuota(b.low):
			return zoneBelow
		case usd > b.high && amt != m.formatQuota(b.high):
			return zoneAbove
		}
	}
	if amt == m.formatQuota(b.mid) || (b.mid > 0 && math.Abs(usd-b.mid) <= b.mid*.03) {
		return zoneNearMid
	}
	if usd < b.mid {
		return zoneBelowMid
	}
	return zoneAboveMid
}

// 分位标尺按 25% / 50% / 25% 分配三段，把落点严格约束在对应区段内，避免紧邻分界线时误判归属。
func (b benchmark) minePosition(m currency) float64 {
	if !b.mine || b.window.Local == nil {
		return .5
	}
	usd := b.window.Local.EstimatedCostUSD
	if !b.showCore(m) {
		return b.position(usd)
	}
	segs := b.coreLayout(m)
	switch b.mineZone(m) {
	case zoneBelow:
		return 0
	case zoneAbove:
		return 1
	case zoneLow:
		t := clampRatio((usd - b.low) / max(1e-9, b.p25-b.low))
		return segs.coreStart * (.06 + .82*t)
	case zoneHigh:
		t := clampRatio((usd - b.p75) / max(1e-9, b.high-b.p75))
		return segs.coreEnd + (1-segs.coreEnd)*(.12+.82*t)
	default:
		lo, hi := segs.coreStart+.035, segs.coreEnd-.035
		if m.formatQuota(usd) == m.formatQuota(b.mid) {
			return segs.mid
		}
		if usd < b.mid && b.mid > b.p25 {
			t := clampRatio((usd - b.p25) / (b.mid - b.p25))
			return lo + (segs.mid-lo)*t
		}
		if usd > b.mid && b.p75 > b.mid {
			t := clampRatio((usd - b.mid) / (b.p75 - b.mid))
			return segs.mid + (hi-segs.mid)*t
		}
		return segs.mid
	}
}

func (d *dashboard) zoneText(zone benchmarkZone) string {
	switch zone {
	case zoneBelow:
		return d.T("quotaValueBelowRange")
	case zoneLow:
		return d.T("quotaValueZoneLower")
	case zoneCore:
		return d.T("quotaValueMiddleHalf")
	case zoneHigh:
		return d.T("quotaValueZoneUpper")
	case zoneAbove:
		return d.T("quotaValueAboveRange")
	case zoneBelowMid:
		return d.T("quotaValueZoneBelowMid")
	case zoneNearMid:
		return d.T("quotaValueZoneNearMid")
	case zoneAboveMid:
		return d.T("quotaValueZoneAboveMid")
	default:
		return ""
	}
}

func (d *dashboard) mineLabel(b benchmark, m currency) string {
	usd := b.window.Local.EstimatedCostUSD
	label := d.T("quotaValueMinePinLabel", "value", "≈ "+m.formatQuota(usd))
	if zone := d.zoneText(b.mineZone(m)); zone != "" {
		return label + " · " + zone
	}
	return label
}

func (d *dashboard) rulerTrack(b benchmark, m currency, tip string) {
	label := d.T("quotaValueColRuler")
	if b.mine {
		label = d.mineLabel(b, m)
	}
	ui.Column().Style(s.Gap(4)).Label(label).Tooltip(tip).Children(func() {
		if !b.bounded || b.single(m) {
			d.singlePrice(b, m)
			return
		}
		d.priceRange(b, m)
		d.rulerTicks(b, m)
	})
}

// 单个观测值、相同价格和旧缓存只有中位数时，都不画虚构的区间。
func (d *dashboard) singlePrice(b benchmark, m currency) {
	key := "quotaValueTickMid"
	if b.window.Community.SampleCount == 1 {
		key = "quotaValueSingleSampleTick"
	}
	line := func() { ui.Box().Style(s.Grow(1), s.Height(1), s.Background(s.Palette.Border.Alpha(.7))) }
	row(func() {
		line()
		dot(tierColor(b.tier.TierKey), 8)
		ui.Text(d.T(key, "value", m.formatQuota(b.mid))).Style(mono, s.TextColor(s.Palette.TextMuted))
		line()
	})
	if b.mine {
		ui.Text(d.mineLabel(b, m)).Style(mono, s.FontSize(11), s.TextAlign(s.Center), s.TextColor(s.Palette.Accent))
	}
}

func (d *dashboard) rulerTicks(b benchmark, m currency) {
	key := b.tier.TierKey
	if !b.showCore(m) {
		ui.Row().Style(s.Align(s.Center), s.Padding(0, 8), s.Gap(8)).Children(func() {
			d.counter(key+"Low", m.convert(b.low), func(v float64) string {
				return d.T("quotaValueTickMin", "value", m.quotaAmount(v))
			}).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
			kit.Spacer()
			d.counter(key+"High", m.convert(b.high), func(v float64) string {
				return d.T("quotaValueTickMax", "value", m.quotaAmount(v))
			}).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
		})
		return
	}
	segs := b.coreLayout(m)
	var tracks s.TrackList
	switch {
	case segs.leftTail && segs.rightTail:
		tracks = s.Tracks(s.Fr(1), s.Fr(2), s.Fr(1))
	case segs.leftTail:
		tracks = s.Tracks(s.Fr(1), s.Fr(3))
	default:
		tracks = s.Tracks(s.Fr(3), s.Fr(1))
	}
	ui.Box().Style(s.Padding(0, 8), s.Columns(tracks), s.FontSize(11)).Children(func() {
		if segs.leftTail {
			d.counter(key+"Low", m.convert(b.low), m.quotaAmount).Style(s.TextAlign(s.Start), s.TextColor(s.Palette.TextMuted.Alpha(.85)), s.SingleLine(true))
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(0, 2)).Children(func() {
			d.counter(key+"P25", m.convert(b.p25), m.quotaAmount).Style(s.TextColor(s.Palette.Text.Alpha(.72)), s.SingleLine(true))
			kit.Spacer()
			d.counter(key+"P75", m.convert(b.p75), m.quotaAmount).Style(s.TextColor(s.Palette.Text.Alpha(.72)), s.SingleLine(true))
		})
		if segs.rightTail {
			d.counter(key+"High", m.convert(b.high), m.quotaAmount).Style(s.TextAlign(s.End), s.TextColor(s.Palette.TextMuted.Alpha(.85)), s.SingleLine(true))
		}
	})
}

var rulerMotion = ui.Animation{Duration: 300 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)}

func (d *dashboard) priceRange(b benchmark, m currency) {
	key := b.tier.TierKey
	ink := tierColor(key)
	core := b.showCore(m)
	segs := coreLayout{}
	targetMid := b.position(b.mid)
	if core {
		segs = b.coreLayout(m)
		targetMid = segs.mid
	}
	zone := b.mineZone(m)
	median := tween(d.values, key+"Center", targetMid, rulerMotion)
	track := ui.Box().Style(s.Width(s.Fill), s.Height(18), s.When(b.mine, s.Height(44)))
	var mid, pin float32
	var label string
	var mine func() float64
	if b.mine {
		mine = tween(d.values, key+"MineX", b.minePosition(m), rulerMotion)
		label = d.mineLabel(b, m)
	}
	ui.Effect(func() {
		mid = float32(median())
		if b.mine {
			pin = float32(mine())
		}
		track.Repaint()
	})
	track.Draw(func(p *ui.Painter, r ui.Rect) {
		left, width, y := r.X+8, r.W-16, r.Y+r.H-9
		if core {
			drawCoreTrack(p, left, width, y, ink, segs, zone)
		} else {
			drawLinearTrack(p, left, width, y, ink, mid)
		}
		if b.mine {
			paintPin(p, r, left+pin*width, y, label)
		}
	})
}

func drawCoreTrack(p *ui.Painter, left, width, y float32, ink s.Color, segs coreLayout, zone benchmarkZone) {
	const gap = float32(4)
	base := p.Theme().Resolve(ink)
	tailColor := base.Alpha(.20)
	if p.Theme().Dark {
		tailColor = base.Alpha(.24)
	}
	c1 := left + float32(segs.coreStart)*width
	c2 := left + float32(segs.coreEnd)*width
	if segs.leftTail {
		box := ui.Rect{X: left, Y: y - 3, W: max(2, c1-gap/2-left), H: 6}
		drawTailSegment(p, box, tailColor, zone == zoneLow)
		c1 += gap / 2
	}
	if segs.rightTail {
		rx := c2 + gap/2
		box := ui.Rect{X: rx, Y: y - 3, W: max(2, left+width-rx), H: 6}
		drawTailSegment(p, box, tailColor, zone == zoneHigh)
		c2 -= gap / 2
	}
	coreBox := ui.Rect{X: c1, Y: y - 5, W: max(4, c2-c1), H: 10}
	soft := base.Alpha(.82)
	p.FillGradient(coreBox, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: soft}, {At: .5, Color: base}, {At: 1, Color: soft}}}, 5)
	drawMedianTick(p, left+float32(segs.mid)*width, y, ink)
}

func drawTailSegment(p *ui.Painter, box ui.Rect, fill s.Color, active bool) {
	if active {
		p.Fill(box, s.Palette.Accent.Alpha(.22), 3)
		p.Border(box, s.Palette.Accent.Alpha(.55), 1, 3)
		return
	}
	p.Fill(box, fill, 3)
}

func drawLinearTrack(p *ui.Painter, left, width, y float32, ink s.Color, mid float32) {
	edge := p.Theme().Resolve(ink).Mix(p.Theme().Surface, .52)
	p.FillGradient(ui.Rect{X: left, Y: y - 3, W: width, H: 6}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: edge}, {At: .5, Color: ink}, {At: 1, Color: edge}}}, 3)
	for _, end := range []float32{left, left + width} {
		p.Fill(ui.Rect{X: end - 4, Y: y - 4, W: 8, H: 8}, ink, 4)
		p.Fill(ui.Rect{X: end - 2, Y: y - 2, W: 4, H: 4}, s.Palette.Surface, 2)
	}
	drawMedianTick(p, left+mid*width, y, ink)
}

func drawMedianTick(p *ui.Painter, x, y float32, ink s.Color) {
	p.Fill(ui.Rect{X: x - 2.25, Y: y - 8, W: 4.5, H: 16}, s.Palette.Surface, 2.25)
	p.Fill(ui.Rect{X: x - 1.25, Y: y - 7, W: 2.5, H: 14}, ink, 1.25)
}

func paintPin(p *ui.Painter, r ui.Rect, x, y float32, text string) {
	label := p.ShapeText(text, s.Of(mono, s.FontSize(11), s.FontWeight(s.Semibold), s.SingleLine(true)), r.W-16)
	boxW := label.Width + 12
	minLeft, maxLeft := r.X+8, r.X+r.W-8-boxW
	if maxLeft < minLeft {
		minLeft, maxLeft = r.X, r.X+r.W-boxW
	}
	left := max(minLeft, min(x-boxW/2, maxLeft))
	box := ui.Rect{X: left, Y: r.Y, W: boxW, H: 19}
	p.Fill(box, s.Palette.Accent.Alpha(.12), 5)
	p.Border(box, s.Palette.Accent.Alpha(.38), 1, 5)
	p.Text(label, box.X+6, box.Y+(19-label.Height)/2, s.Palette.Accent)
	// 垂直引线直指轨道中心，轨道上以双层白边菱形清晰定位，避免与中位竖线或段边混淆。
	p.Fill(ui.Rect{X: x - .75, Y: box.Y + box.H, W: 1.5, H: max(0, y-5-(box.Y+box.H))}, s.Palette.Accent.Alpha(.72), .75)
	for _, size := range []float32{6.5, 4.5} {
		color := s.Palette.Surface
		if size < 6 {
			color = s.Palette.Accent
		}
		var path ui.Path
		path.MoveTo(x, y-size).LineTo(x+size, y).LineTo(x, y+size).LineTo(x-size, y).Close()
		p.FillPath(&path, color)
	}
}
