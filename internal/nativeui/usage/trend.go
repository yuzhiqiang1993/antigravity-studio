package usage

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type slot struct {
	label, date   string
	calls, tokens int64
	usd           float64
	dims          composition
	gap           int
}

func (b slot) idle() bool { return b.calls == 0 && b.tokens == 0 }

func (b slot) value(metric, focus int) float64 {
	if focus >= 0 {
		return float64(b.dims[focus])
	}
	switch metric {
	case byCost:
		return b.usd
	case byCalls:
		return float64(b.calls)
	}
	return float64(b.tokens)
}

// 服务端已按时间排序。夏令时切换时相同小时的 UTC 偏移不同，不能按标签重排。
func plotData(buckets []model.DailyUsageBucket, period string, now time.Time) []slot {
	width := 1
	if period != "today" && period != "1d" && period != "24h" {
		width = max(1, (len(buckets)+59)/60)
	}
	var slots []slot
	for i, b := range buckets {
		fields := strings.Fields(b.Date)
		label := b.Date
		if len(fields) > 1 {
			label = fields[1]
		} else if len(label) == 10 {
			label = label[5:]
		}
		if period == "today" {
			if dt, err := time.Parse("2006-01-02 15:04 -0700", b.Date); err == nil {
				if dt.After(now) {
					continue
				}
			} else if dt, err := time.Parse("15:04", b.Date); err == nil && dt.Hour() > now.Hour() {
				continue
			}
		}
		if i%width == 0 || len(slots) == 0 {
			slots = append(slots, slot{label: label, date: b.Date})
		}
		entry := &slots[len(slots)-1]
		if i%width != 0 {
			entry.date = buckets[i-i%width].Date + "~" + b.Date
		}
		entry.tokens += b.TotalTokens
		entry.calls += b.CallCount
		entry.usd += b.CostUsd
		for j, n := range (composition{b.InputTokens, b.CacheTokens, b.CacheWriteTokens, b.OutputTokens, b.ReasoningTokens, b.UnattributedTokens}) {
			entry.dims[j] += n
		}
	}
	return slots
}

func foldIdle(slots []slot) []slot {
	var folded []slot
	for i := 0; i < len(slots); {
		end := i
		for end < len(slots) && slots[end].idle() {
			end++
		}
		if end-i >= 4 && end-i < len(slots) {
			folded = append(folded, slot{gap: end - i, date: slots[i].date + " – " + slots[end-1].date})
			i = end
		} else {
			end = max(i+1, end)
			folded = append(folded, slots[i:end]...)
			i = end
		}
	}
	return folded
}

func (d *dashboard) metricNames() []string {
	return []string{d.T("usageWbSortCost"), d.T("usageWbSortTokens"), d.T("usageWbSortCalls")}
}

func (d *dashboard) shortDate(raw string) string {
	dt, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return raw
	}
	return i18n.FormatDate(d.Lang, dt, i18n.DateOptions{Skeleton: "MMMd"})
}

func (d *dashboard) clock(raw string, hourly, axis bool) string {
	if hourly {
		for v := range strings.FieldsSeq(raw) {
			if strings.Contains(v, ":") {
				if len(v) == 4 {
					return "0" + v
				}
				return v
			}
		}
		return raw
	}
	parts := strings.Split(raw, "~")
	for i, part := range parts {
		if dt, err := time.Parse(time.DateOnly, part); axis && err == nil {
			parts[i] = dt.Format("1/2")
		} else {
			parts[i] = d.shortDate(part)
		}
	}
	return strings.Join(parts, "–")
}

func (d *dashboard) slotLabel(item slot, hourly, axis bool) string {
	if item.gap == 0 {
		return d.clock(item.date, hourly, axis)
	}
	a, b, _ := strings.Cut(item.date, " – ")
	a, b = d.clock(a, hourly, false), d.clock(b, hourly, false)
	if hourly && len(a) >= 2 && len(b) >= 2 {
		return a[:2] + "–" + b[:2]
	}
	return a + "–" + b
}

func (m currency) axis(n float64, lower bool) string {
	symbol := approx(lower) + m.symbol()
	switch {
	case n <= 0:
		return m.symbol() + "0"
	case m.cny && n >= 1e4:
		return symbol + fixed(n/1000, 0) + "K"
	case n >= 1e3:
		return symbol + decimal(n/1000, 1) + "K"
	case n >= 100:
		return symbol + fixed(n, 0)
	case n >= 1:
		return symbol + decimal(n, 1)
	default:
		return symbol + fixed(n, 2)
	}
}

type series struct {
	items               []slot
	metric, focus, peak int
	hourly, lower       bool
	money               currency
	ink                 s.Color
	hover               *ui.Signal[int]
}

func (g series) value(i int) float64 {
	n := g.items[i].value(g.metric, g.focus)
	if g.metric == byCost && g.focus < 0 {
		return g.money.convert(n)
	}
	return n
}

func (d *dashboard) calls(n int64) string {
	return d.T("usageWbCallsBrief", "count", d.count(n), "rawCount", strconv.FormatInt(n, 10))
}

func (d *dashboard) trend(v *snapshot, m currency) {
	data := plotData(v.DailyBuckets, v.period, time.Now())
	folded := foldIdle(data)
	matched, lower := coverage(v.UsageStats)
	hourly := v.period == "today" || v.period == "1d" || v.period == "24h"
	title := d.T("usageWbTrendDailyTitle")
	if hourly {
		title = d.T("usageWbTrendHourlyTitle")
	}
	ui.Column().Style(card(), s.Gap(4)).Children(func() {
		active := ui.NewSignal(-1)
		ui.Watch(func() int {
			if d.focus.Get() >= 0 {
				return -1
			}
			if !matched && d.metric.Get() == byCost && !d.manualCost.Get() {
				return byTokens
			}
			return d.metric.Get()
		}, func(next, _ int) { active.Set(next) })
		row(func() {
			ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.SingleLine(true), s.Grow(1)).Tooltip(title)
			smallGroup(active, d.metricNames()...).Label(title).OnChange(func() {
				d.metric.Set(active.Peek())
				d.manualCost.Set(active.Peek() == byCost)
				d.focus.Set(-1)
			})
		})
		ui.Dynamic(func() {
			g := series{items: data, metric: active.Get(), focus: d.focus.Get(), hourly: hourly, lower: lower, money: m, ink: kit.Colors().Primary, hover: ui.NewSignal(-1)}
			if g.focus >= 0 {
				g.metric = byTokens
				g.ink = dimColors[g.focus]
			}
			if d.fold.Get() {
				g.items = folded
			}
			if g.metric == byCost && !matched && g.focus < 0 {
				ui.Column().Style(s.Height(140), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
					kit.Muted(d.T("usageWbTrendUnpricedEmpty"))
					ui.Button(d.T("usageWbTrendSwitchToTokens")).Style(s.TextColor(kit.TitleColor()), s.FontSize(12), s.BorderColor(s.Palette.Accent.Alpha(.35))).
						OnClick(func() { d.metric.Set(byTokens); d.manualCost.Set(false) })
				})
				return
			}
			for i := range g.items {
				if g.value(i) >= g.value(g.peak) {
					g.peak = i
				}
			}
			ui.Row().Style(s.Gap(8), s.MinHeight(22), s.FontSize(11)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Grow(1), s.MinWidth(0)).Children(func() { ui.Dynamic(func() { d.readout(g) }) })
				if len(folded) != len(data) {
					d.foldButton()
				}
			})
			if len(g.items) == 0 {
				ui.Box().Style(s.Height(134), s.Justify(s.Center), s.Align(s.Center)).Children(func() { kit.Muted(d.T("usageTrendChartEmpty")) })
				return
			}
			d.plot(title, g)
		})
	})
}

func (d *dashboard) foldButton() {
	collapsed := d.fold.Peek()
	label := d.T("usageWbTrendFoldIdle")
	if collapsed {
		label = d.T("usageWbTrendExpandAll")
	}
	action(label, func() { d.fold.Set(!collapsed) }).Style(s.TextColor(s.Palette.TextMuted), s.Padding(2, 8), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border.Alpha(.75)), s.Background(kit.Colors().Low)).Children(func() {
		if collapsed {
			kit.Icon("unfold-horizontal", 11)
		} else {
			kit.Icon("fold-horizontal", 11)
		}
		ui.Text(label)
	})
}

func (d *dashboard) readout(g series) {
	i := g.hover.Get()
	if i < 0 && g.focus >= 0 {
		text := d.T("usageWbDimensionFocusActive", "label", d.T(dimKeys[g.focus]))
		action(d.T("usageWbDimensionFocusClear"), func() { d.focus.Set(-1) }).Style(s.TextColor(g.ink), s.Radius(12), s.Background(g.ink.Alpha(.12)),
			s.BorderWidth(1), s.BorderColor(g.ink.Alpha(.4)), s.Padding(2, 8)).Children(func() { ui.Text(text).Style(s.SingleLine(true)).Tooltip(text); kit.Icon("x", 10) })
		return
	}
	if len(g.items) == 0 || i < 0 && g.value(g.peak) <= 0 {
		ui.Text(d.T("usageTrendChartEmpty")).Style(muted, s.SingleLine(true))
		return
	}
	format := func(n float64) string {
		if g.focus < 0 && g.metric == byCost {
			return g.money.axis(n, g.lower)
		}
		if g.focus < 0 && g.metric == byCalls {
			return d.calls(int64(math.Round(n)))
		}
		return d.tokens(int64(math.Round(n)))
	}
	if i < 0 {
		dot(g.ink, 6)
		ui.Text(d.T("usageWbTrendPeak")).Style(muted)
		ui.Text(d.slotLabel(g.items[g.peak], g.hourly, false)).Style(mono, s.FontWeight(s.Semibold))
		ui.Text("·").Style(muted)
		d.counter("peak"+strconv.Itoa(g.metric), g.value(g.peak), format).Style(s.FontWeight(s.Bold))
		return
	}
	b := g.items[i]
	clock := d.slotLabel(b, g.hourly, false)
	if b.gap > 0 {
		hint := d.T("usageWbTrendIdleGapTooltip", "range", clock, "count", strconv.Itoa(b.gap))
		ui.Text(hint).Style(muted, s.SingleLine(true)).Tooltip(hint)
		return
	}
	dot(g.ink, 6)
	ui.Text(clock).Style(mono, s.FontWeight(s.Semibold), s.NoShrink(true))
	ui.Text("·").Style(muted)
	ui.Text(format(g.value(i))).Style(mono, s.TextColor(g.ink), s.FontWeight(s.Bold), s.NoShrink(true))
	ui.Text("· "+d.tokens(b.tokens)+" · "+d.calls(b.calls)).Style(mono, muted, s.SingleLine(true))
}
