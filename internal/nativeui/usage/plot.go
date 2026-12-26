package usage

import (
	"math"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	axisLeft    = 46
	axisRight   = 18
	chartHeight = 134
	plotTop     = 10
	baseline    = 112
	plotHeight  = baseline - plotTop
)

type barRect struct{ x, w, cx, width float32 }

// 折叠的空窗独占短槽，绘制、悬停和点击都使用同一组实际边界。
func (g series) geometry(width float32) []barRect {
	width = max(1, width-axisLeft-axisRight)
	gaps := 0
	for _, b := range g.items {
		if b.gap != 0 {
			gaps++
		}
	}
	gapWidth := min(float32(36), max(26, width*.09), width/float32(gaps+1))
	step := (width - float32(gaps)*gapWidth) / float32(max(1, len(g.items)-gaps))
	rects := make([]barRect, len(g.items))
	x := float32(axisLeft)
	for i, b := range g.items {
		w, bar := step, max(5, min(20, step*.56))
		if b.gap != 0 {
			w, bar = gapWidth, max(1, gapWidth-4)
		}
		rects[i] = barRect{x, w, x + w/2, bar}
		x += w
	}
	return rects
}

func (d *dashboard) plot(title string, g series) {
	plot := ui.Box().Style(s.Width(s.Fill), s.Height(chartHeight), s.MarginTop(2), s.Cursor(s.CursorCrosshair)).Label(title).Focusable()
	highlight := func(i int) {
		if i != g.hover.Peek() {
			g.hover.Set(i)
			plot.Repaint()
		}
	}
	var lastWidth float32
	var rects []barRect
	layout := func(w float32) []barRect {
		if lastWidth != w || rects == nil {
			lastWidth = w
			rects = g.geometry(w)
		}
		return rects
	}
	plot.OnPointerMove(func(x, _ float32) {
		for i, r := range layout(plot.Bounds().W) {
			if x <= r.x+r.w {
				highlight(i)
				return
			}
		}
		highlight(len(g.items) - 1)
	}).OnHover(func(in bool) {
		if !in {
			highlight(-1)
		}
	}).OnClick(func() {
		if i := g.hover.Peek(); i >= 0 && g.items[i].gap > 0 {
			d.fold.Set(false)
		}
	}).OnKey(func(e ui.KeyEvent) bool {
		i := g.hover.Peek()
		if i < 0 {
			i = g.peak
		}
		switch e.Key {
		case ui.KeyLeft:
			highlight(max(0, i-1))
		case ui.KeyRight:
			highlight(min(len(g.items)-1, i+1))
		case ui.KeyHome:
			highlight(0)
		case ui.KeyEnd:
			highlight(len(g.items) - 1)
		case ui.KeyEscape:
			highlight(-1)
		default:
			return false
		}
		return true
	}).Tooltip(func() string {
		i := g.hover.Get()
		if i < 0 {
			return ""
		}
		b := g.items[i]
		if b.gap > 0 {
			return d.T("usageWbTrendIdleGapTooltip", "range", d.slotLabel(b, g.hourly, false), "count", strconv.Itoa(b.gap))
		}
		cost := g.money.cost(b.usd, g.lower)
		if g.metric == byCost && g.focus < 0 && b.usd == 0 && b.calls > 0 {
			return d.T("usageWbTrendUnpricedActiveDot")
		}
		if b.usd == 0 && g.lower && !b.idle() {
			cost = d.T("usageCostUnavailable")
		}
		return b.date + " · " + cost + " · " + number(b.tokens) + " " + d.T("usageWbLedgerColTokens") + " · " + d.calls(b.calls)
	})
	heights := d.animateBars(plot, g)
	plot.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= axisLeft+axisRight {
			return
		}
		d.axes(p, r, g)
		rects := layout(r.W)
		for i, b := range rects {
			g.paintBar(p, r, b, i, heights[i])
		}
		d.ticks(p, r, g, rects)
	})
}

func (d *dashboard) animateBars(plot ui.Element, g series) []float32 {
	old := d.plotHeights
	current := make(map[string]float64, len(g.items))
	d.plotHeights = current
	start, end := make([]float64, len(g.items)), make([]float64, len(g.items))
	heights := make([]float32, len(g.items))
	changed := false
	for i, b := range g.items {
		h := 2.
		if g.value(i) > 0 {
			h = max(5, plotHeight*g.value(i)/g.value(g.peak))
		}
		from, ok := old[b.date]
		if !ok {
			from = h
		}
		start[i], end[i], heights[i], current[b.date] = from, h, float32(h), h
		changed = changed || math.Abs(h-from) > .001
	}
	if changed && !ui.Current().Preferences().ReduceMotion {
		k := ui.Keyframes([]ui.Keyframe{{Value: 0}, {At: 220 * time.Millisecond, Value: 1, Ease: ui.CubicBezier(.22, 1, .36, 1)}})
		ui.Effect(func() {
			t := float64(k.Get())
			for i, b := range g.items {
				v := start[i] + t*(end[i]-start[i])
				current[b.date], heights[i] = v, float32(v)
			}
			plot.Repaint()
		})
	}
	return heights
}

func (d *dashboard) axes(p *ui.Painter, r ui.Rect, g series) {
	edge := r.X + r.W - axisRight
	for i := range 3 {
		y := r.Y + baseline - float32(i)*plotHeight/2
		if i == 0 {
			p.Line(r.X+axisLeft, y, edge, y, 1, s.Palette.Border.Alpha(.6))
		} else {
			for x := r.X + axisLeft; x < edge; x += 6 {
				p.Line(x, y, min(x+3, edge), y, 1, s.Palette.Border.Alpha(.35))
			}
		}
		value := float64(i) * g.value(g.peak) / 2
		n := int64(math.Round(value))
		text := strings.ReplaceAll(d.tokens(n), " ", "")
		if g.focus < 0 && g.metric == byCost {
			text = g.money.axis(value, g.lower)
		} else if g.focus < 0 && g.metric == byCalls {
			text = compact(n)
		}
		label := p.ShapeText(text, s.Of(mono, s.FontSize(10)), 0)
		if label.Width > axisLeft-6 {
			label = p.ShapeText(text, s.Of(mono, s.FontSize(max(7, float32(10*(axisLeft-6))/label.Width))), 0)
		}
		p.Text(label, r.X+axisLeft-6-label.Width, y-label.Height/2, s.Palette.TextMuted)
	}
}

func (g series) paintBar(p *ui.Painter, r ui.Rect, b barRect, i int, h float32) {
	x, y := r.X+b.cx, r.Y+baseline
	hovered := g.hover.Peek() == i
	if g.items[i].gap > 0 {
		box := ui.Rect{X: x - b.width/2, Y: y - 18, W: b.width, H: 16}
		opacity := float32(.6)
		if hovered {
			opacity = .95
		}
		p.StrokeDashed(box, s.Palette.Border.Alpha(opacity), 4, 1)
		for k := float32(2); k < box.W+14; k += 6 {
			a, z := max(0, k-14), min(k, box.W)
			p.StrokePolyline([][2]float32{{box.X + a, box.Y + 1 + k - a}, {box.X + z, box.Y + 1 + k - z}}, 1.2, s.Palette.Border.Alpha(.7))
		}
		for _, off := range []float32{-4, 1} {
			p.StrokePolyline([][2]float32{{x + off, y - 8}, {x + off + 3, y - 12}}, 1.2, s.Palette.TextMuted)
		}
		return
	}
	ink := p.Theme().Resolve(g.ink)
	if hovered {
		alpha := float32(.08)
		if p.Theme().Dark {
			alpha = .12
		}
		p.Fill(ui.Rect{X: r.X + b.x + 1, Y: r.Y + plotTop, W: max(2, b.w-2), H: plotHeight}, ink.Alpha(alpha), 4)
	}
	color := ink
	if g.value(i) <= 0 {
		color = s.Palette.Border.Alpha(.48)
	} else if !hovered && i != g.peak {
		color = ink.Mix(p.Theme().SurfaceHover, .46)
	}
	p.Fill(ui.Rect{X: x - b.width/2, Y: y - h, W: b.width, H: h}, color, min(5, b.width/2))
	if g.focus < 0 && g.metric == byCost && g.value(i) <= 0 && g.items[i].calls > 0 {
		p.Fill(ui.Rect{X: x - 2.5, Y: y - 5.5, W: 5, H: 5}, ink, 2.5)
	}
}

func (d *dashboard) ticks(p *ui.Painter, r ui.Rect, g series, rects []barRect) {
	last := len(rects) - 1
	width := r.W - axisLeft - axisRight
	stride := max(1, int(math.Ceil(float64(last)/max(1, math.Floor(float64(width)/46)-1))))
	all := len(rects) <= 9 || width >= float32(last)*46
	var shown []int
	for i, b := range rects {
		if !all && i != 0 && g.items[i].gap == 0 && ((last-i)%stride != 0 || float32(i)*width/float32(last) < 36.8) {
			continue
		}
		if n := len(shown); n > 0 && b.cx-rects[shown[n-1]].cx < 40 {
			if i == last && g.items[shown[n-1]].gap == 0 {
				shown[n-1] = i
			}
			continue
		}
		shown = append(shown, i)
	}
	for j, i := range shown {
		color, weight := s.Palette.TextMuted, s.Medium
		if i == g.hover.Peek() {
			color, weight = s.Palette.Accent, s.Bold
		}
		w := 2 * min(rects[i].cx, r.W-rects[i].cx)
		if j > 0 {
			w = min(w, rects[i].cx-rects[shown[j-1]].cx-2)
		}
		if j+1 < len(shown) {
			w = min(w, rects[shown[j+1]].cx-rects[i].cx-2)
		}
		label := p.ShapeText(d.slotLabel(g.items[i], g.hourly, true), s.Of(mono, s.FontSize(10), s.FontWeight(weight), s.SingleLine(true)), w)
		p.Text(label, r.X+rects[i].cx-label.Width/2, r.Y+chartHeight-label.Height-2, color)
	}
}
