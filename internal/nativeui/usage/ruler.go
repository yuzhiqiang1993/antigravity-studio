package usage

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

// 标尺只比较同一档位。超出范围的本机值贴边标示，不改变社区实测的起止金额。
func (b benchmark) position(usd float64) float64 {
	return min(1, max(0, (usd-b.low)/(b.high-b.low)))
}

func (d *dashboard) mineLabel(b benchmark, m currency) string {
	usd := b.window.Local.EstimatedCostUSD
	amount := m.formatQuota(usd)
	label := d.T("quotaValueMinePinLabel", "value", "≈ "+amount)
	switch {
	case usd < b.low && amount != m.formatQuota(b.low):
		return label + " · " + d.T("quotaValueBelowRange")
	case usd > b.high && amount != m.formatQuota(b.high):
		return label + " · " + d.T("quotaValueAboveRange")
	}
	return label
}

func (d *dashboard) rulerTrack(b benchmark, m currency, tip string) {
	key := b.tier.TierKey
	ui.Column().Style(s.Gap(3)).Label(d.T("quotaValueColRuler")).Tooltip(tip).Children(func() {
		if b.single(m) {
			d.singlePrice(b, m)
			return
		}
		d.priceRange(b, m)
		row(func() {
			d.counter(key+"Low", m.convert(b.low), func(v float64) string {
				return d.T("quotaValueTickMin", "value", m.quotaAmount(v))
			}).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
			kit.Spacer()
			d.counter(key+"High", m.convert(b.high), func(v float64) string {
				return d.T("quotaValueTickMax", "value", m.quotaAmount(v))
			}).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
		})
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

var rulerMotion = ui.Animation{Duration: 300 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)}

func (d *dashboard) priceRange(b benchmark, m currency) {
	key := b.tier.TierKey
	ink := tierColor(key)
	median := tween(d.values, key+"Center", b.position(b.mid), rulerMotion)
	track := ui.Box().Style(s.Width(s.Fill), s.Height(14), s.When(b.mine, s.Height(40)))
	var mid, pin float32
	var label string
	var mine func() float64
	if b.mine {
		mine = tween(d.values, key+"MineX", b.position(b.window.Local.EstimatedCostUSD), rulerMotion)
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
		left, width, y := r.X+7, r.W-14, r.Y+r.H-7
		x := left + mid*width
		edge := p.Theme().Resolve(ink).Mix(p.Theme().Surface, .52)
		p.FillGradient(ui.Rect{X: left, Y: y - 3, W: width, H: 6}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: edge}, {At: .5, Color: ink}, {At: 1, Color: edge}}}, 3)
		for _, end := range []float32{left, left + width} {
			p.Fill(ui.Rect{X: end - 4, Y: y - 4, W: 8, H: 8}, ink, 4)
			p.Fill(ui.Rect{X: end - 2, Y: y - 2, W: 4, H: 4}, s.Palette.Surface, 2)
		}
		p.Fill(ui.Rect{X: x - 6, Y: y - 6, W: 12, H: 12}, s.Palette.Surface, 6)
		p.Fill(ui.Rect{X: x - 4, Y: y - 4, W: 8, H: 8}, ink, 4)
		if b.mine {
			paintPin(p, r, left+pin*width, label)
		}
	})
}

func paintPin(p *ui.Painter, r ui.Rect, x float32, text string) {
	label := p.ShapeText(text, s.Of(mono, s.FontSize(11), s.FontWeight(s.Semibold), s.SingleLine(true)), r.W-12)
	left := max(r.X, min(x-label.Width/2-6, r.X+r.W-label.Width-12))
	box := ui.Rect{X: left, Y: r.Y, W: label.Width + 12, H: 18}
	p.Fill(box, s.Palette.Accent.Alpha(.12), 4.5)
	p.Border(box, s.Palette.Accent.Alpha(.35), 1, 4.5)
	p.Text(label, box.X+6, box.Y+(18-label.Height)/2, s.Palette.Accent)
	// 菱形放在标尺上方，与中位数重合时仍能同时看到两个标记。
	y := r.Y + 23
	var path ui.Path
	path.MoveTo(x, y-4).LineTo(x+4, y).LineTo(x, y+4).LineTo(x-4, y).Close()
	p.FillPath(&path, s.Palette.Accent)
}
