package activity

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
	columnKeys  = []string{"activityModelLatencyColCalls", "activityModelLatencyColAvgTtft", "activityModelLatencyColAvgTps", "activityModelLatencyColAvgDuration"}
	sortHints   = []string{"activityModelLatencySortRequestsTitle", "activityModelLatencySortTtftTitle", "activityModelLatencySortTpsTitle", "activityModelLatencySortDurationTitle"}
	metricOrder = []int{1, 2, 3, 0}
	rankGrid    = s.Of(s.Columns(s.Tracks(s.Fr(1.95), s.Fr(.95), s.Fr(1.05), s.Fr(.95), s.Fixed(74))), s.Align(s.Center), s.Gap(12), s.PaddingX(14), s.Width(s.Fill))
)

func (a *screen) ranking(rows []*stat, by *ui.Signal[int]) {
	var maxima, bests [4]float64
	for _, v := range rows {
		for i := range maxima {
			x := metric(v, i)
			maxima[i] = max(maxima[i], x)
			if x > 0 && (bests[i] == 0 || (i == 0 || i == 2) && x > bests[i] || (i == 1 || i == 3) && x < bests[i]) {
				bests[i] = x
			}
		}
	}
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Radius(12), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.65))).Children(func() {
		ui.Box().Style(rankGrid, s.Height(34), s.FontSize(11), s.FontWeight(s.Semibold), s.Background(surfaceVariant(.34)), s.TextColor(s.Palette.TextMuted), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.5))).Children(func() {
			ui.Text(a.T("activityModelLatencyColModel")).Style(s.SingleLine(true))
			for _, i := range metricOrder {
				label := a.T(columnKeys[i])
				ui.ButtonBase().Label(label).Style(quiet, s.FontSize(11), s.FontWeight(s.Semibold), s.Justify(s.End), s.Height(26), s.MinWidth(0), s.Gap(3), s.When(func() bool { return by.Get() == i }, s.TextColor(s.Palette.Accent))).Tooltip(a.T(sortHints[i])).OnClick(func() { by.Set(i) }).Children(func() {
					ui.Text(label).Style(s.MinWidth(0), s.SingleLine(true))
					ui.Show(func() bool { return by.Get() == i }, func() {
						if i == 0 || i == 2 {
							kit.Icon("arrow-down", 12)
						} else {
							kit.Icon("arrow-up", 12)
						}
					}, func() { kit.Icon("arrow-down-up", 12).Style(s.Opacity(.5)) })
				})
			}
		})
		ui.List(func() []*stat { return rank(rows, by.Get()) }, func(v *stat) string { return v.ModelID }, func(v *stat, row ui.ListRow) {
			ui.Box().Style(rankGrid, s.Height(60), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.4)), s.Hover(s.Background(s.Palette.Accent.Alpha(.06))), feedback).Children(func() {
				ui.Row().Style(s.MinWidth(0), s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Text(func() string { return strconv.Itoa(row.Index() + 1) }).Style(mono, s.FontSize(11), s.FontWeight(s.Bold), s.Radius(6), s.TextAlign(s.Center), s.Width(20), s.NoShrink(true), s.PaddingY(3), s.Background(surfaceVariant(.75)), s.TextColor(s.Palette.TextMuted), s.When(func() bool { return row.Index() < 3 }, active))
					ui.Text(a.modelName(v)).Style(s.SingleLine(true), s.MinWidth(0), s.FontWeight(s.Semibold), s.FontSize(13)).Tooltip(a.modelName(v))
				})
				for _, i := range metricOrder {
					a.rankValue(v, i, maxima[i], bests[i])
				}
			})
		}).Style(s.Grow(1), s.MinHeight(0)).Label(a.T("activityModelLatencyViewCards")).Scrollbars(false)
	})
}

func (a *screen) rankValue(v *stat, i int, maximum, best float64) {
	x := metric(v, i)
	color := s.Palette.Accent
	if x == best && x > 0 {
		color = success
	}
	value, note := displayMetric(v, i), ""
	if i == 0 {
		color = s.Palette.Text
		if v.CompletedCount == v.TotalRequests {
			value = strconv.Itoa(v.CompletedCount)
		}
		if v.TotalRequests > 0 {
			note = fmt.Sprintf("%.0f%%", 100*float64(v.CompletedCount)/float64(v.TotalRequests))
		}
	} else if i == 2 {
		if v.ExactSampleCount > 0 {
			note = a.T("activityModelLatencyExactSamples", "count", strconv.Itoa(v.ExactSampleCount))
		}
		if v.EstimatedSampleCount > 0 {
			note = strings.TrimSpace(note + "  " + a.T("activityModelLatencyEstimatedSamples", "count", strconv.Itoa(v.EstimatedSampleCount)))
		}
	} else {
		note, _, _ = strings.Cut(a.metricHint(v, i), "\n")
	}
	ui.Column().Style(s.MinWidth(0), s.Gap(4)).Tooltip(a.metricHint(v, i)).Children(func() {
		ui.Text(value).Style(metricStyle, s.TextColor(color), s.When(i == 2, s.FontWeight(s.Bold), s.FontSize(14)))
		if i != 0 {
			barMetric(x, maximum, color)
		}
		if note != "" && note != missing {
			ui.Text(note).Style(mono, kit.MutedStyle, s.FontSize(11), s.TextAlign(s.End), s.SingleLine(true))
		}
	})
}

func barMetric(value, maximum float64, color s.Color) {
	ui.Row().Style(s.Height(3), s.Radius(2), s.Background(s.Palette.Border.Alpha(.4))).Children(func() {
		if maximum > 0 && value > 0 {
			ui.Box().Style(s.Width(s.Percent(float32(100*value/maximum))), s.Height(3), s.Radius(2), s.Background(color), s.When(kit.MotionEnabled, ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 300 * time.Millisecond, Ease: standard}, Size: true})))
		}
	})
}

func (a *screen) comparison(rows []*stat) {
	var maxima [4]float64
	for _, v := range rows {
		for i := range maxima {
			maxima[i] = max(maxima[i], metric(v, i))
		}
	}
	ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.5)), s.Radius(12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(124), s.NoShrink(true), s.Background(surfaceVariant(.36))).Children(func() {
				ui.Text(a.T("activityModelLatencyColModel")).Style(s.Height(38), s.Padding(10), s.FontWeight(s.Bold), s.SingleLine(true))
				for _, i := range metricOrder {
					ui.Row().Style(s.Height(76), s.Align(s.Center), s.Gap(5), s.PaddingX(8)).Children(func() {
						switch i {
						case 1:
							kit.Icon("zap", 12)
						case 2:
							kit.Icon("gauge", 12)
						case 3:
							kit.Icon("clock", 12)
						default:
							kit.Icon("activity", 12)
						}
						ui.Text(a.T(columnKeys[i])).Style(s.FontWeight(s.Medium), s.FontSize(11), s.MaxLines(3)).TooltipTruncated()
					})
				}
			})
			ui.Row().Scrollbars(false).Style(s.Grow(1), s.MinWidth(0), s.Overflow(s.ScrollX)).Children(func() {
				for _, v := range rows {
					ui.Column().Style(s.Grow(1), s.Width(176), s.MinWidth(176), s.BorderWidth(0, 0, 0, 1), s.BorderColor(s.Palette.Border.Alpha(.45)), s.Hover(s.Background(s.Palette.Accent.Alpha(.06))), feedback).Children(func() {
						ui.Text(a.modelName(v)).Style(s.Height(38), s.Padding(10), s.SingleLine(true), s.FontWeight(s.Semibold), s.TextColor(kit.TitleColor)).Tooltip(a.modelName(v))
						for _, i := range metricOrder {
							hint := a.metricHint(v, i)
							ui.Column().Style(s.Height(76), s.Padding(8, 10), s.Gap(4), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.45))).Tooltip(hint).Children(func() {
								ui.Text(displayMetric(v, i)).Style(mono, s.FontWeight(s.Bold), s.FontSize(15), s.TextColor(kit.TitleColor), s.SingleLine(true))
								barMetric(metric(v, i), maxima[i], s.Palette.Accent)
								ui.Text(hint).Style(kit.MutedStyle, s.FontSize(11), s.MaxLines(2))
							})
						}
					})
				}
			})
		})
	})
}

func (a *screen) best(rows []*stat) {
	frame := ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0))
	size := frame.Size()
	frame.Children(func() {
		ui.Box().Style(s.Gap(12), s.Columns(func() s.TrackList {
			if size.Get().Width >= 576 {
				return s.Repeat(3, s.Fr(1))
			}
			return s.Repeat(1, s.Fr(1))
		})).Children(func() {
			for i, key := range []string{"activityModelLatencyBestFastestTtft", "activityModelLatencyBestFastestTps", "activityModelLatencyBestShortestDur"} {
				by := i + 1
				ranked := rank(rows, by)
				winner := ranked[0]
				best := metric(winner, by)
				ui.Column().Style(s.MinWidth(0), s.Gap(12), s.Padding(16), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(12), s.Background(surfaceVariant(.28)), s.Hover(s.BorderColor(s.Palette.Accent.Alpha(.65))), feedback).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6), s.TextColor(kit.TitleColor)).Children(func() {
						switch i {
						case 0:
							kit.Icon("zap", 16)
						case 1:
							kit.Icon("gauge", 16)
						default:
							kit.Icon("clock", 16)
						}
						ui.Text(a.T(key)).Style(s.FontWeight(s.Semibold), s.FontSize(11), s.SingleLine(true)).TooltipTruncated()
					})
					if best <= 0 {
						kit.Muted(missing)
						return
					}
					ui.Text(displayMetric(winner, by)).Style(mono, s.FontSize(24), s.FontWeight(s.Bold), s.SingleLine(true), s.TextColor(success)).Tooltip(a.metricHint(winner, by))
					ui.Text(a.modelName(winner)).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true)).Tooltip(a.modelName(winner))
					separator()
					if len(ranked) < 2 || metric(ranked[1], by) <= 0 {
						kit.Muted(a.T("activityModelLatencyBestSingle"))
						return
					}
					delta := math.Abs(best - metric(ranked[1], by))
					gap := duration(delta)
					if by == 2 {
						gap = rate(delta, false)
					}
					label := a.T("activityModelLatencyBestLead", "delta", gap)
					if delta == 0 {
						label = a.T("activityModelLatencyBestTie")
					}
					kit.Muted(label)
					ui.Text(a.modelName(ranked[1])+"  ·  "+displayMetric(ranked[1], by)).Style(kit.MutedStyle, mono, s.FontSize(11), s.SingleLine(true)).TooltipTruncated()
				})
			}
		})
	})
}
