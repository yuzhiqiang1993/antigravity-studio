package kit

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TabEnter 沿用 WebMotion 的 power2.out，首次显示和只改变窗口大小时不播放。
func TabEnter(forward bool) s.Attr {
	x := 14
	if !forward {
		x = -14
	}
	return s.Of(s.Enter(s.X(x), s.Opacity(0)), ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)}, Pose: true, Opacity: true,
	}))
}

var segmentCurve = ui.CubicBezier(.16, 1, .3, 1)

// Segmented 的选中底板按真实选项边界绘制。改选时从当前呈现的几何位置续动，字体和窗口变化时直接定位。
func Segmented(selected *ui.Signal[int], labels ...string) *ui.ChoiceElement {
	bar := ui.Segmented(selected, labels...)
	bar.Style(s.Radius(12), s.Padding(4), s.Gap(0), s.FontSize(12), s.BorderColor(s.Palette.Border.Alpha(.8)), s.Background(func() s.Color {
		c := Colors()
		if ui.Current().Theme().Dark {
			return c.Lowest.Mix(c.Card, .18)
		}
		return c.Variant.Mix(c.Highest, .22)
	}))
	for i := range labels {
		bar.Choice(i).Style(s.Radius(8), s.Padding(4, 12), s.MinHeight(26), s.FontWeight(s.Medium), s.Cursor(s.CursorPointer),
			s.Checked(s.TextColor(s.Palette.Accent), s.Background(s.Transparent), s.Shadow(s.BoxShadow{}), s.FontWeight(s.Semibold)), feedback)
	}
	ui.Watch(selected.Get, func(int, int) { bar.Repaint() })
	var from, to, shown ui.Rect
	var start time.Time
	last := -1
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		i := selected.Peek()
		if i < 0 || i >= len(labels) {
			last = -1
			return
		}
		target, parent := bar.Choice(i).LayoutBounds(), bar.LayoutBounds()
		target.X -= parent.X
		target.Y -= parent.Y
		if target.W <= 0 || target.H <= 0 {
			return
		}
		if last != i || target != to {
			from, to, start = shown, target, p.Now()
			if last < 0 || last == i {
				from = to
			}
			last = i
		}
		shown = to
		if from != to && !p.ReduceMotion() {
			if d := p.Now().Sub(start); d < 320*time.Millisecond {
				u := segmentCurve(float32(d) / float32(320*time.Millisecond))
				shown = ui.Rect{X: from.X + (to.X-from.X)*u, Y: from.Y + (to.Y-from.Y)*u, W: from.W + (to.W-from.W)*u, H: from.H + (to.H-from.H)*u}
				p.RepaintNext()
			}
		}
		pill := shown
		pill.X += r.X
		pill.Y += r.Y
		t := p.Theme()
		fill, edge := t.Surface, t.Border.Mix(t.Accent, .24)
		if c, ok := paletteKey.Lookup(t); ok {
			fill = c.Lowest
			if t.Dark {
				fill = c.High.Mix(c.Primary, .18)
				edge = c.Border.Mix(c.Primary, .48)
			}
		}
		p.Shadow(pill, 8, 0, 2, 5, 0, s.RGBA(15, 23, 42, .09))
		p.Fill(pill, fill, 8)
		p.Border(pill, edge, 1, 8)
	})
	return bar
}
