package activity

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (a *screen) splitTooltip(exact float64, n int, estimate float64, m int) string {
	return fmt.Sprintf("%s  %s (%d)\n%s  %s (%d)", a.T("activitySplitP50ExactLabel"), rate(exact, false), n, a.T("activitySplitP50EstimatedLabel"), rate(estimate, true), m)
}

func (a *screen) latencyDialog(panel ui.Element) {
	title := a.T("activityModelLatencyDialogTitle")
	dialogLayout(panel.Label(title), 840, 700)
	panel.Style(s.Gap(12))
	data := ui.NewSignal[*model.ModelLatencyOverview](nil)
	failed := ui.NewSignal(false)
	q, svc := *a.query.Peek(), a.Svc
	load := func() {
		var res *model.ModelLatencyOverview
		a.Load("activity.stats", func() error {
			var err error
			res, err = svc.GetModelLatencyStats(&q)
			return err
		}, func(err error) {
			if !a.latency.Peek() {
				return
			}
			if err != nil || res == nil {
				failed.Set(true)
				return
			}
			data.Set(res)
		})
	}
	load()
	kit.Toolbar(func() {
		ui.Box().Style(s.Width(36), s.Height(36), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), active).Children(func() { kit.Icon("timer", 18) })
		ui.Column().Style(s.Grow(1), s.Gap(4), s.MinWidth(0)).Children(func() {
			kit.Heading(title)
			ui.Text(a.T("activityModelLatencyDialogSubtitle")).Style(kit.MutedStyle, s.SingleLine(true)).TooltipTruncated()
		})
		kit.IconButton("refresh-cw", a.T("commonRefresh"), func() {
			data.Set(nil)
			failed.Set(false)
			load()
		}).Disabled(func() bool { return data.Get() == nil && !failed.Get() })
		kit.IconButton("x", a.T("commonClose"), func() { a.latency.Set(false) })
	})
	ui.Dynamic(func() {
		switch report := data.Get(); {
		case failed.Get():
			a.retry(func() { failed.Set(false); load() })
			kit.Spacer()
		case report == nil:
			kit.Empty(a.T("commonLoading"), "")
			kit.Spacer()
		case len(report.Models) == 0:
			kit.Empty(a.T("activityModelLatencyEmpty"), a.T("activityModelLatencyEmptyDesc"))
			kit.Spacer()
		default:
			a.latencyReport(report)
		}
	})
	kit.Toolbar(func() {
		ui.Text(a.T("activityModelLatencyFooterLegend")).Style(s.Grow(1), s.FontSize(11), s.SingleLine(true), s.TextColor(s.Palette.TextMuted)).TooltipTruncated()
		ui.PrimaryButton(a.T("commonClose")).Style(dialogPrimary).OnClick(func() { a.latency.Set(false) })
	})
}

type stat = model.ModelLatencyStat

func (a *screen) modelName(v *stat) string {
	return a.Mask(clean(cmp.Or(text(v.DisplayName), v.ModelID, missing)))
}

func modelSpeed(v *stat) (float64, bool) {
	if speed, approx := primary(value(v.ExactP50Tps), v.ExactSampleCount, value(v.EstimatedP50Tps), v.EstimatedSampleCount); speed > 0 {
		return speed, approx
	}
	if v.ThroughputSampleCount < 1 {
		return 0, false
	}
	return cmp.Or(value(v.P50Tps), value(v.AverageTps)), false
}

func metric(v *stat, by int) float64 {
	switch by {
	case 0:
		return float64(v.TotalRequests)
	case 1:
		if v.SampleCount > 0 {
			return float64(v.AverageFirstTokenMs)
		}
	case 2:
		speed, _ := modelSpeed(v)
		return speed
	case 3:
		if v.CompletedCount > 0 {
			return float64(v.AverageDurationMs)
		}
	}
	return 0
}

func displayMetric(v *stat, by int) string {
	switch by {
	case 0:
		return fmt.Sprintf("%d / %d", v.CompletedCount, v.TotalRequests)
	case 2:
		return rate(modelSpeed(v))
	}
	return duration(metric(v, by))
}

func rank(items []*stat, by int) []*stat {
	rows := slices.Clone(items)
	score := func(v *stat) float64 {
		val := metric(v, by)
		if val <= 0 || math.IsNaN(val) {
			return math.Inf(1)
		}
		if by == 0 || by == 2 {
			return -val
		}
		return val
	}
	slices.SortStableFunc(rows, func(x, y *stat) int {
		if c := cmp.Compare(score(x), score(y)); c != 0 {
			return c
		}
		return cmp.Compare(y.TotalRequests, x.TotalRequests)
	})
	return rows
}

func (a *screen) latencyReport(report *model.ModelLatencyOverview) {
	all := report.Models
	options := make([]option, len(all))
	for i := range all {
		options[i] = option{all[i].ModelID, a.modelName(&all[i]), int64(all[i].TotalRequests), ui.NewSignal(true)}
	}
	filter := ui.NewSignal("")
	view, by := ui.NewSignal(0), ui.NewSignal(0)
	selected := ui.NewMemoFunc(func() []*stat {
		var rows []*stat
		for i, it := range options {
			if it.checked.Get() && matchesOption(it, filter.Get(), a.Private) {
				rows = append(rows, &all[i])
			}
		}
		return rows
	}, nil)
	ui.Watch(func() int { return len(selected.Get()) }, func(n, _ int) {
		if n == 0 || n < 2 && view.Peek() == 1 {
			view.Set(0)
		}
	})
	ui.DynamicOnFunc(selected.Get, func(rows []*stat) { a.latencySummary(report, rows) }, nil)
	kit.Toolbar(func() {
		ui.SearchField(filter).Placeholder(a.T("activityModelLatencyFilterSearch")).Style(s.MinWidth(120), s.Grow(1), s.MaxWidth(240), s.Height(30), s.FontSize(12))
		a.modelPicker(options, filter)
		kit.Spacer()
		sort := kit.Segmented(by, a.T("activityModelLatencySortRequests"), a.T("activityModelLatencySortTtft"), a.T("activityModelLatencySortTps"), a.T("activityModelLatencySortDuration"))
		sort.Style(s.Padding(2), s.Height(30), s.FontSize(11))
		for i, key := range sortHints {
			sort.Choice(i).Tooltip(a.T(key)).Style(s.Padding(0, 8), s.MinHeight(22))
		}
		sort.Disabled(func() bool { return view.Get() == 2 })
	})
	ui.Row().Style(line, s.NoShrink(true)).Children(func() {
		ui.Text(func() string {
			return a.T("activityModelLatencyFilterSelectedModels", "selected", strconv.Itoa(len(selected.Get())), "total", strconv.Itoa(len(all)))
		}).Style(kit.MutedStyle, s.SingleLine(true), s.Grow(1))
		choices := kit.Segmented(view, a.T("activityModelLatencyViewCards"), a.T("activityModelLatencyViewCompare"), a.T("activityModelLatencyViewBest"))
		choices.Style(s.Height(28), s.Padding(2), s.FontSize(11))
		for i := range 3 {
			choices.Choice(i).Style(s.MinHeight(22), s.Padding(0, 8))
		}
		choices.Choice(1).Disabled(func() bool { return len(selected.Get()) < 2 }).Tooltip(a.T("activityModelLatencyViewCompareHint"))
		choices.Choice(2).Disabled(func() bool { return len(selected.Get()) == 0 }).Tooltip(a.T("activityModelLatencyViewBestHint"))
	})
	ui.DynamicOn(view.Get, func(mode int) {
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.When(motionEnabled, s.Enter(s.Y(8), s.Opacity(0)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.CubicBezier(.2, 0, 0, 1)}}))).Children(func() {
			ui.Dynamic(func() {
				rows := selected.Get()
				if len(rows) == 0 {
					kit.Empty(a.T("activityModelLatencyFilterEmpty"), a.T("activityModelLatencyFilterEmptyDesc"))
					return
				}
				switch mode {
				case 2:
					a.best(rows)
				case 1:
					a.comparison(rank(rows, by.Get()))
				default:
					a.ranking(rows, by)
				}
			})
		})
	})
}

func (a *screen) modelPicker(options []option, filter *ui.Signal[string]) {
	selectAll := func() {
		for _, it := range options {
			it.checked.Set(true)
		}
		filter.Set("")
	}
	clearAll := func() {
		for _, it := range options {
			it.checked.Set(false)
		}
	}
	if len(options) <= 3 {
		for _, it := range options {
			ui.Row().Style(s.Gap(4), s.Align(s.Center), s.MaxWidth(115)).Children(func() {
				ui.Checkbox(it.checked, "").Label(it.label)
				ui.Text(it.label).Style(s.SingleLine(true), s.FontSize(12)).TooltipTruncated().OnClick(func() { it.checked.Set(!it.checked.Peek()) })
			})
		}
		ui.Button(a.T("activityModelLatencyFilterSelectAll")).Style(quiet, s.Height(24)).OnClick(selectAll)
		ui.Button(a.T("activityModelLatencyFilterClear")).Style(quiet, s.Height(24)).OnClick(clearAll)
		return
	}
	open := ui.NewSignal(false)
	trigger := ui.ButtonBase().Style(control, s.Height(30), s.Radius(8), s.When(open, active)).Label(a.T("activityFilterModels")).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
		kit.Icon("funnel", 12)
		ui.Text(func() string {
			n := checkedCount(options)
			if n == len(options) {
				return a.T("activityModelLatencyFilterAllModels", "count", strconv.Itoa(n))
			}
			return a.T("activityModelLatencyFilterSelectedModels", "selected", strconv.Itoa(n), "total", strconv.Itoa(len(options)))
		})
		kit.Icon("chevron-down", 12).Style(s.When(open, s.Rotate(180)), feedback)
	})
	ui.Popover(trigger, open, func(panel ui.Element) {
		panel.Style(s.Width(296), s.Height(280), s.Padding(8), s.Gap(6), s.Radius(12), s.Background(surfaceVariant(0)))
		find := ui.NewSignal("")
		ui.SearchField(find).Placeholder(a.T("activityModelLatencyFilterSearch")).Style(s.Width(s.Fill), s.Height(30))
		kit.Toolbar(func() {
			ui.Button(a.T("activityModelLatencyFilterSelectAll")).Style(quiet, s.Height(24)).OnClick(selectAll)
			kit.Spacer()
			ui.Button(a.T("activityModelLatencyFilterClear")).Style(quiet, s.Height(24)).OnClick(clearAll)
		})
		a.optionList(options, find, a.T("activityFilterModels"))
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start})
}

func (a *screen) latencySummary(report *model.ModelLatencyOverview, rows []*stat) {
	exact, n, est, m := value(report.OverallExactP50Tps), report.OverallExactTpsSamples, value(report.OverallEstimatedP50Tps), report.OverallEstimatedTpsSamples
	first, dur := float64(value(report.OverallAvgTtft)), float64(report.OverallAvgDuration)
	if len(rows) < len(report.Models) {
		var firstMs, totalMs int64
		var exactSet, estSet []float64
		fn, dn := 0, 0
		n, m = 0, 0
		for _, v := range rows {
			firstMs += v.AverageFirstTokenMs * int64(v.SampleCount)
			totalMs += v.AverageDurationMs * int64(v.CompletedCount)
			fn += v.SampleCount
			dn += v.CompletedCount
			if value(v.ExactP50Tps) > 0 && v.ExactSampleCount > 0 {
				exactSet = append(exactSet, *v.ExactP50Tps)
				n += v.ExactSampleCount
			}
			if value(v.EstimatedP50Tps) > 0 && v.EstimatedSampleCount > 0 {
				estSet = append(estSet, *v.EstimatedP50Tps)
				m += v.EstimatedSampleCount
			}
		}
		first, dur = float64(firstMs)/float64(max(fn, 1)), float64(totalMs)/float64(max(dn, 1))
		slices.Sort(exactSet)
		slices.Sort(estSet)
		exact, est = value(model.MedianSortedFloat64(exactSet)), value(model.MedianSortedFloat64(estSet))
	}
	speed := rate(primary(exact, n, est, m))
	if n+m == 0 && len(rows) == len(report.Models) {
		speed = rate(value(report.OverallAvgTps), false)
	}
	ui.Row().Style(line, s.Padding(10, 16), s.Gap(20), s.Background(surfaceVariant(.36)), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.5)), s.Radius(12)).Children(func() {
		for i, label := range []string{"activityModelLatencyOverallAvgTps", "activityModelLatencyOverallAvg", "activityModelLatencyOverallAvgDuration"} {
			if i > 0 {
				rule(28)
			}
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text(a.T(label)).Style(kit.MutedStyle, s.FontSize(11), s.SingleLine(true)).TooltipTruncated()
				ui.Text([]string{speed, duration(first), duration(dur)}[i]).Style(mono, s.FontSize(18), s.FontWeight(s.Bold), s.SingleLine(true), s.When(i == 0, s.TextColor(s.Palette.Accent), s.FontSize(20))).Tooltip(a.splitTooltip(exact, n, est, m))
			})
		}
	})
}

func (a *screen) metricHint(v *stat, i int) string {
	switch i {
	case 0:
		return a.T("activityModelLatencyCompletedCalls", "completed", strconv.Itoa(v.CompletedCount), "total", strconv.Itoa(v.TotalRequests))
	case 1:
		return timeRange(v.MinFirstTokenMs, v.MaxFirstTokenMs, v.P50FirstTokenMs, v.P95FirstTokenMs, v.SampleCount)
	case 2:
		return a.splitTooltip(value(v.ExactP50Tps), v.ExactSampleCount, value(v.EstimatedP50Tps), v.EstimatedSampleCount) + "\n" + rate(value(v.MinTps), false) + " – " + rate(value(v.MaxTps), false)
	default:
		return timeRange(v.MinDurationMs, v.MaxDurationMs, v.P50DurationMs, v.P95DurationMs, v.CompletedCount) + "\n" + a.T("activityDetailStallDetected", "count", strconv.Itoa(v.TotalStallCount))
	}
}

func timeRange(lo, hi, p50, p95 int64, n int) string {
	if n == 0 {
		return missing
	}
	return fmt.Sprintf("%s – %s  (%d)\nP50  %s    P95  %s", duration(float64(lo)), duration(float64(hi)), n, duration(float64(p50)), duration(float64(p95)))
}
