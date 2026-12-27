package composer

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

var (
	sliderStyle = s.Of(s.Height(24), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Disabled(s.Opacity(.45)), focusRing)
	trackMotion = s.Of(ui.Animate(&ui.Transition{Width: true, Animation: ui.Animation{Duration: 75 * time.Millisecond, Ease: easeOut}}), s.When(reduced, ui.Animate(nil)))
)

func sliderThumb(pct func() s.Length) {
	ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(pct), s.X(-8), s.Top(4), s.Width(16), s.Height(16), s.Radius(8),
		s.BorderWidth(2), s.BorderColor(primary), s.Background(white), s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, .10)}),
		s.GroupHover(s.Scale(1.15)), s.GroupPressed(s.Scale(1.25), s.Shadow(s.BoxShadow{Spread: 4, Color: s.Palette.Accent.Alpha(.20)})), transition(150, easeOut))
}

func (c *controller) petThresholds(d petDraft, defaults petValues) {
	disabled := func() bool { return !d.custom.Get() || c.saving() }
	ui.Column().Style(s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.55)), s.Padding(14, 0, 0, 0), s.Gap(10), s.NoShrink(true)).Children(func() {
		ui.Row().Style(kit.ToolbarStyle, s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(c.T("composerHudPetStagesLabel")).Style(s.FontSize(12.5), s.FontWeight(s.Semibold))
			title := func() string {
				if d.custom.Get() {
					return c.T("composerHudPetStagesSwitchDefault")
				}
				return c.T("composerHudPetStagesSwitchCustom")
			}
			ui.ButtonBase().Label(title).Style(textButton, s.FontSize(12), s.Height(26), s.FontWeight(s.Medium), s.Padding(0, 8), s.Background(s.Palette.Accent.Alpha(.08))).Disabled(c.saving).OnClick(func() {
				d.custom.Set(!d.custom.Peek())
				d.low.Set(float64(defaults.low))
				d.high.Set(float64(defaults.high))
			}).Children(func() { ui.Text(title) })
		})
		c.stageTrack(d, disabled)
		ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(8)).Children(func() {
			c.stageInput(c.T("composerHudPetStage2ThresholdLabel"), d.low, disabled)
			c.stageInput(c.T("composerHudPetStage3ThresholdLabel"), d.high, disabled)
		})
		ui.Text(c.T("composerHudPetStagesDesc")).Style(hintStyle, s.FontSize(11), s.LineHeight(1.45))
	})
}

func (c *controller) stageTrack(d petDraft, disabled func() bool) {
	labels := []string{c.T("composerHudPetStage1Label"), c.T("composerHudPetStage2Label"), c.T("composerHudPetStage3Label")}
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(24), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(10), s.Radius(5), s.Overflow(s.Clip), s.Background(s.Palette.SurfacePressed)).Children(func() {
				for i, tint := range []float32{.18, .46, .84} {
					ui.Box().Style(s.Height(10), s.Width(func() s.Length {
						limits := [4]float64{0, d.low.Get(), d.high.Get(), 100}
						return s.Percent(float32(limits[i+1] - limits[i]))
					}), s.Background(func() s.Color { return primary().Alpha(tint) }), s.When(i > 0, s.BorderColor(s.Palette.Surface), s.BorderWidth(0, 0, 0, 1)), trackMotion)
				}
			})
			// 两个滑块共用百分比坐标，各自接收离自己最近的按下事件，拖动中保留指针捕获。
			for i, n := range []*ui.Signal[float64]{d.low, d.high} {
				ui.SliderBase(n, 0, 100, ui.SliderOptions{Step: 1}).Group().Label(labels[i+1]).Disabled(disabled).Style(sliderStyle, s.Disabled(s.Opacity(.72), s.Cursor(s.CursorDefault)), s.Position(s.Absolute), s.Top(0), s.Left(0)).
					Tooltip(func() string { return fmt.Sprintf("%s · %.0f%%", labels[i+1], n.Get()) }).HitTest(func(x, y float32, r ui.Rect) bool {
					return ((x-r.X)*200 < r.W*float32(d.low.Peek()+d.high.Peek())) == (i == 0)
				}).OnChange(func() {
					if i == 0 {
						n.Set(max(1, min(n.Peek(), d.high.Peek()-1)))
					} else {
						n.Set(min(99, max(n.Peek(), d.low.Peek()+1)))
					}
				}).Children(func() { sliderThumb(func() s.Length { return s.Percent(float32(n.Get())) }) })
			}
		})
		ui.Box().Style(s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(4)).Children(func() {
			for i, label := range labels {
				ui.Text(func() string {
					limits := [4]float64{0, d.low.Get(), d.high.Get(), 100}
					return fmt.Sprintf("%s · %.0f–%.0f%%", label, limits[i], limits[i+1])
				}).Style(demoMuted, s.FontSize(11.5), s.When(func() bool { return d.stage.Get() == i }, s.TextColor(s.Palette.Accent), s.FontWeight(s.Semibold)), s.When(i == 1, s.TextAlign(s.Center)), s.When(i == 2, s.TextAlign(s.End)))
			}
		})
	})
}

func (c *controller) stageInput(label string, n *ui.Signal[float64], disabled func() bool) {
	ui.Row().Style(outline, s.BorderColor(s.Palette.Border.Alpha(.55)), s.Background(low), s.Padding(6, 10), s.Gap(4), s.Align(s.Center), s.FontSize(11.5)).Children(func() {
		ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.TextColor(secondary), s.FontWeight(s.Medium))
		text := ui.NewSignal("")
		format := func() { text.Set(strconv.Itoa(int(n.Peek()))) }
		ui.Watch(n.Get, func(_, _ float64) { format() })
		commit := func() {
			if val, err := strconv.ParseFloat(strings.TrimSpace(text.Peek()), 64); err == nil && !math.IsNaN(val) && !math.IsInf(val, 0) {
				n.Set(max(1, min(99, math.Round(val))))
			}
			format()
		}
		ui.TextInput(text).OnSubmit(func() { commit(); ui.Current().Blur() }).Label(label).Disabled(disabled).
			Style(s.Width(44), s.MinWidth(0), s.Height(22), s.MinHeight(0), s.Padding(2, 4), s.Font("monospace"), s.Background(surface), s.Radius(4), s.TextAlign(s.Center), s.FontWeight(s.Semibold), s.FontSize(12), s.Disabled(s.Opacity(.82), s.TextColor(s.Palette.TextMuted), s.Background(s.Transparent))).OnFocusLeave(commit).
			OnKey(func(k ui.KeyEvent) bool {
				if k.Mods != 0 || (k.Key != ui.KeyUp && k.Key != ui.KeyDown) {
					return false
				}
				commit()
				if k.Key == ui.KeyUp {
					n.Set(min(99, n.Peek()+1))
				} else {
					n.Set(max(1, n.Peek()-1))
				}
				return true
			})
		ui.Text("%").Style(demoMuted)
	})
}
