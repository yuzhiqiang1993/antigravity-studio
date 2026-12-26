package updates

import (
	"math"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

func percentText(f float64) string { return strconv.Itoa(int(math.Round(f*100))) + "%" }

func (v *screen) transferLabel(compact bool) string {
	d := v.download.Get()
	if connecting(d) {
		return v.T("updateBeaconConnecting")
	}
	amount, speed := bytesText(d.BytesDownloaded), speedText(d.SpeedBytesPerSec)
	if f := ratio(d); f >= 0 {
		if compact {
			return percentText(f) + " · " + speed
		}
		total := bytesText(d.TotalBytes)
		_, unit, _ := strings.Cut(total, " ")
		amount = strings.TrimSuffix(amount, " "+unit) + "/" + total
	}
	if compact {
		return amount + " · " + speed
	}
	return speed + " · " + amount
}

func (v *screen) downloadingBeacon(version string) {
	title := v.T("updateBeaconDownloading", "version", version)
	ui.ButtonBase().Label(title).OnClick(v.openDialog).Style(beaconCard, beaconClick, activeBadge, primaryHover).Children(func() {
		ui.Row().Style(beaconHeading).Children(func() {
			kit.Icon("download", 14)
			ui.Text(title).Style(beaconText, s.Grow(1))
			ui.Show(func() bool { return ratio(v.download.Get()) >= 0 }, func() {
				ui.Text(func() string { return percentText(ratio(v.download.Get())) }).Style(mono, s.NoShrink(true), s.FontSize(11))
			})
		})
		v.progressBar(func() s.Color { return primaryColor().Alpha(.18) })
		ui.Text(func() string { return v.transferLabel(false) }).TooltipTruncated().Style(beaconMeta)
	})
}

func (v *screen) progressRing() {
	// 原版 34px 环，已知进度至少画 8%，未知时旋转 28% 的圆弧。
	progress := ui.AnimateTo(func() float32 {
		if f := ratio(v.download.Get()); f >= 0 {
			return float32(max(.08, f))
		}
		return .28
	}, ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.CubicBezier(0, 0, .58, 1)})
	ui.Box().Style(s.Size(34), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ring := ui.ProgressBar(func() float64 { return ratio(v.download.Get()) }).Label(v.T("updateDialogDownloading")).Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0), s.MinWidth(0), s.Size(34), s.Background(s.Transparent))
		ui.Watch(progress.Get, func(float32, float32) { ring.Repaint() })
		color := ui.NewMemo(primaryColor)
		start := ui.Current().Now()
		ring.Draw(func(p *ui.Painter, r ui.Rect) {
			const period = 800 * time.Millisecond
			angle := -math.Pi / 2
			if ratio(v.download.Peek()) < 0 && !p.ReduceMotion() {
				angle += 2 * math.Pi * float64(p.Now().Sub(start)%period) / float64(period)
				p.AnimationFrame()
			}
			x, y := r.X+r.W/2, r.Y+r.H/2
			var track ui.Path
			p.StrokePath(track.Circle(x, y, 14), 2.2, s.Palette.Border.Alpha(.45))
			f := float64(progress.Peek())
			var arc [65][2]float32
			n := int(math.Ceil(f * 64))
			for i := 0; i <= n; i++ {
				sin, cos := math.Sincos(angle + 2*math.Pi*f*float64(i)/float64(n))
				arc[i] = [2]float32{x + 14*float32(cos), y + 14*float32(sin)}
			}
			p.StrokePolyline(arc[:n+1], 2.2, color.Peek())
		})
		kit.Icon("download", 14)
	})
}
