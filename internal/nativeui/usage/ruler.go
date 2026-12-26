package usage

import (
	"math"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 标尺为每档分配固定的可视区间，区间内部按该档的社区最低价、最高价线性定位。
func (b benchmark) positions(weekly, single bool) (left, right, mid, mine float64) {
	slots := [4][2]float64{{5, 44}, {6, 60}, {17, 61}, {31, 63}}
	if weekly {
		slots = [4][2]float64{{5, 43}, {15, 52}, {27, 54}, {40, 54}}
	}
	slot := slots[max(0, slices.Index(model.AllPlanTiers, b.tier.TierKey))]
	left, right = slot[0], slot[0]+slot[1]
	mid = left + slot[1]/2
	if !single {
		mid = left + (b.mid-b.low)/(b.high-b.low)*slot[1]
	}
	if b.mine {
		local := b.window.Local.EstimatedCostUSD
		switch {
		case single:
			mine = mid
			if math.Abs(local-b.low) > 1e-6 {
				mine = max(5, min(95, mid+math.Copysign(12, local-b.low)))
			}
		case local < b.low:
			mine = max(2, left-3)
		case local > b.high:
			mine = min(98, right+3)
		default:
			mine = left + (local-b.low)/(b.high-b.low)*slot[1]
		}
	}
	return
}

var rulerMotion = ui.Animation{Duration: 300 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)}

func (d *dashboard) rulerTrack(b benchmark, weekly bool, m currency, tip string) {
	key := b.tier.TierKey
	single := b.single(m)
	left, right, mid, mine := b.positions(weekly, single)
	track := ui.Box().Style(s.Width(s.Fill), s.Height(54)).Label(d.T("quotaValueColRuler")).Tooltip(tip)
	ink := tierColor(key)
	x1 := tween(d.values, key+"Left", left, rulerMotion)
	x2 := tween(d.values, key+"Right", right, rulerMotion)
	xm := tween(d.values, key+"Center", mid, rulerMotion)
	xp := func() float64 { return 0 }
	price := xp
	if b.mine {
		xp = tween(d.values, key+"MineX", mine, rulerMotion)
		price = tween(d.values, key+"Mine", m.convert(b.window.Local.EstimatedCostUSD), counterMotion)
	}
	low := tween(d.values, key+"Start", m.convert(b.low), counterMotion)
	med := tween(d.values, key+"Median", m.convert(b.mid), counterMotion)
	high := tween(d.values, key+"End", m.convert(b.high), counterMotion)
	var from, to, center, pin float32
	var minLabel, maxLabel, midLabel, mineLabel string
	ui.Effect(func() {
		from, to, center, pin = float32(x1()/100), float32(x2()/100), float32(xm()/100), float32(xp()/100)
		minLabel = d.T("quotaValueTickMin", "value", m.amount(low()))
		maxLabel = d.T("quotaValueTickMax", "value", m.amount(high()))
		text := "quotaValueTickMid"
		if single && b.window.Community.ContributorCount <= 1 {
			text = "quotaValueSingleSampleTick"
		}
		midLabel = d.T(text, "value", m.amount(med()))
		mineLabel = d.T("quotaValueMinePinLabel", "value", m.amount(price()))
		track.Repaint()
	})
	track.Draw(func(p *ui.Painter, r ui.Rect) {
		y := r.Y + 29
		a, z, x := r.X+from*r.W, r.X+to*r.W, r.X+center*r.W
		p.Fill(ui.Rect{X: r.X, Y: y - 1, W: r.W, H: 2}, s.Palette.Border.Alpha(.65), 1)
		if !single {
			edge := p.Theme().Resolve(ink).Mix(p.Theme().Surface, .52)
			p.FillGradient(ui.Rect{X: a, Y: y - 3, W: z - a, H: 6}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: edge}, {At: .5, Color: ink}, {At: 1, Color: edge}}}, 3)
			for _, end := range []float32{a, z} {
				p.Fill(ui.Rect{X: end - 4, Y: y - 4, W: 8, H: 8}, ink, 4)
				p.Fill(ui.Rect{X: end - 2, Y: y - 2, W: 4, H: 4}, s.Palette.Surface, 2)
			}
		}
		p.Fill(ui.Rect{X: x - 6, Y: y - 6, W: 12, H: 12}, s.Palette.Surface, 6)
		p.Fill(ui.Rect{X: x - 4, Y: y - 4, W: 8, H: 8}, ink, 4)
		if b.mine {
			paintPin(p, r, r.X+pin*r.W, mineLabel)
		}
		labelStyle := s.Of(mono, s.FontSize(11.5), s.SingleLine(true))
		midText := p.ShapeText(midLabel, labelStyle, r.W)
		if single {
			p.Text(midText, max(r.X, min(x-midText.Width/2, r.X+r.W-midText.Width)), r.Y+37, s.Palette.TextMuted)
			return
		}
		l := p.ShapeText(minLabel, labelStyle, (z-a)/2-2)
		h := p.ShapeText(maxLabel, labelStyle, (z-a)/2-2)
		p.Text(l, a, r.Y+37, s.Palette.TextMuted)
		p.Text(h, z-h.Width, r.Y+37, s.Palette.TextMuted)
		if center-from >= .19 && to-center >= .19 && x-midText.Width/2 > a+l.Width+3 && x+midText.Width/2 < z-h.Width-3 {
			p.Text(midText, x-midText.Width/2, r.Y+37, s.Palette.TextMuted)
		}
	})
}

func paintPin(p *ui.Painter, r ui.Rect, x float32, text string) {
	label := p.ShapeText(text, s.Of(mono, s.FontSize(11), s.FontWeight(s.Semibold), s.SingleLine(true)), r.W-12)
	left := max(r.X, min(x-label.Width/2-6, r.X+r.W-label.Width-12))
	box := ui.Rect{X: left, Y: r.Y, W: label.Width + 12, H: 19}
	p.Fill(box, s.Palette.Accent.Alpha(.12), 4.5)
	p.Border(box, s.Palette.Accent.Alpha(.35), 1, 4.5)
	p.Text(label, box.X+6, box.Y+(19-label.Height)/2, s.Palette.Accent)
	y := r.Y + 29
	for _, size := range []float32{7, 4.5} {
		color := s.Palette.Surface
		if size < 7 {
			color = s.Palette.Accent
		}
		var path ui.Path
		path.MoveTo(x, y-size).LineTo(x+size, y).LineTo(x, y+size).LineTo(x-size, y).Close()
		p.FillPath(&path, color)
	}
}
