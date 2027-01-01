package tray

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type usageResult struct {
	period int
	stats  *model.UsageStats
	failed bool
}

// 切换区间时先清空旧读数，同一区间刷新失败则保留原值并标记。
func (v *trayView) loadUsage() {
	ctx := v.usageCtx
	if ctx == nil || ctx.Err() != nil {
		return
	}
	period := v.period.Peek()
	rangeID := [...]string{"today", "7d", "30d"}[period]
	if v.usage.Peek().period != period {
		v.usage.Set(usageResult{period: period})
	}
	var stats *model.UsageStats
	v.Load("usage", func() error {
		var err error
		stats, err = v.UsageStats(ctx, rangeID, nil, nil, model.UsageCached)
		return err
	}, func(err error) {
		if ctx.Err() != nil || period != v.period.Peek() {
			return
		}
		if err != nil {
			stats = v.usage.Peek().stats
		}
		v.usage.Set(usageResult{period, stats, err != nil})
	})
}

func compactCount(n int64) string {
	for i, unit := range [...]int64{1_000_000_000, 1_000_000, 1_000} {
		if n < unit {
			continue
		}
		x := float64(n) / float64(unit)
		precision := 10.
		if i == 0 {
			precision = 100
		}
		if x >= 100 {
			precision = 1
		}
		return strconv.FormatFloat(math.Round(x*precision)/precision, 'f', -1, 64) + [...]string{"B", "M", "K"}[i]
	}
	return strconv.FormatInt(n, 10)
}

func money(amount float64, symbol string, lower bool) string {
	if lower {
		symbol = "≥" + symbol
	}
	digits := i18n.NumberOptions{MinFractionDigits: 2, MaxFractionDigits: 2}
	if strings.HasSuffix(symbol, "$") && amount > 0 && amount < .01 {
		digits = i18n.NumberOptions{MaxFractionDigits: 4}
	}
	return symbol + i18n.FormatNumber("en-US", amount, digits)
}

func compactMoney(amount float64, symbol string, lower bool) string {
	if lower {
		symbol = "≥" + symbol
	}
	switch {
	case amount < .01:
		if amount > 0 && strings.HasSuffix(symbol, "$") {
			return symbol + strconv.FormatFloat(amount, 'g', 2, 64)
		}
		return symbol + "0"
	case amount < 1:
		return fmt.Sprintf("%s%.2f", symbol, math.Round(amount*100)/100)
	case amount < 10:
		return fmt.Sprintf("%s%.1f", symbol, math.Round(amount*10)/10)
	default:
		return symbol + i18n.FormatNumber("en-US", amount, i18n.NumberOptions{Integer: true})
	}
}

func (v *trayView) count(key string, n int64) string {
	return v.T(key, "count", i18n.FormatNumber(v.Lang, n, i18n.NumberOptions{}), "rawCount", strconv.FormatInt(n, 10))
}

func priced(b model.UsageModelBucket) bool {
	return b.PricingStatus != "unpriced" && (b.PricingMatched || b.CostUsd > 0)
}

func usagePrice(st *model.UsageStats) (matched, lower bool) {
	lower = st.CostLowerBound || st.UnpricedCalls > 0 || st.UnpricedTokens > 0 || st.UncertainCalls > 0
	return !lower || st.EstimatedCostUsd > 0 || st.TotalCalls > st.UnpricedCalls || slices.ContainsFunc(st.ModelBuckets, priced), lower
}

func (v *trayView) usagePanel() {
	expanded, metric := ui.NewSignal(""), ui.NewSignal(0)
	ui.Column().Style(trayCard, s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Gap(6)).Children(func() {
				kit.Icon("coins", 13).Style(s.TextColor(kit.TitleColor))
				ui.Text(v.T("trayUsageSummary")).Style(trayTitle)
			})
			ui.Text(func() string {
				st := v.usage.Get().stats
				if st == nil {
					return ""
				}
				return v.count("trayUsageSessionCount", st.TotalConversations)
			}).Style(trayCaption)
			traySegment(v.period, v.T("trayUsageTimeRangeAria"), v.T("trayRangeToday"), v.T("trayRange7d"), v.T("trayRange30d"))
		})
		ui.DynamicOn(v.usage.Get, func(result usageResult) {
			if result.failed {
				ui.Row().Style(s.Gap(6)).Children(func() {
					ui.Text(v.T("usageRefreshFailedNotice")).Style(trayCaption, s.TextColor(s.Palette.Danger))
					ui.Button(v.T("commonRefresh")).OnClick(v.loadUsage)
				})
			} else if result.stats == nil {
				ui.Text(v.T("trayUsageLoadingTrend")).Style(trayCaption)
			}
			if st := result.stats; st != nil {
				v.billing(st)
			}
		})
		ui.Show(func() bool { return v.usage.Get().stats != nil }, func() {
			v.tokens(func() [6]int64 {
				st := v.usage.Get().stats
				if st == nil {
					return [6]int64{}
				}
				return [6]int64{st.TotalInput + st.TotalCacheWrite, st.TotalCacheRead, st.TotalOutput + st.TotalReasoning, 0, st.TotalUnattributed, st.TotalTokens}
			}, false)
		})
	})
	ui.DynamicOn(v.usage.Get, func(result usageResult) {
		if result.stats == nil {
			return
		}
		st := result.stats
		v.trend(st, metric, result.period == 0)
	})
	ui.Show(func() bool { return v.usage.Get().stats != nil }, func() { v.modelRanking(expanded) })
}

func conversionRate(st *model.UsageStats) float64 {
	if st.CnyRate > 0 {
		return st.CnyRate
	}
	return 7.25
}

func (v *trayView) billing(st *model.UsageStats) {
	match, lower := usagePrice(st)
	ui.Row().Style(s.Wrap(true), s.Gap(6), s.Justify(s.SpaceBetween)).Children(func() {
		if match {
			ui.Text(money(st.EstimatedCostUsd*conversionRate(st), "¥", lower)).Style(trayMono, s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(kit.TitleColor))
			usd := money(st.EstimatedCostUsd, "$", lower)
			if st.EstimatedCostUsd*conversionRate(st) >= 1000 && st.EstimatedCostUsd >= 100 {
				usd = compactMoney(st.EstimatedCostUsd, "$", lower)
			}
			ui.Text("("+usd+")").Style(trayCaption, trayMono, s.FontSize(11))
		} else {
			ui.Text(v.T("usageCostUnavailable")).Style(trayTitle)
		}
		calls := compactCount(st.TotalCalls)
		if st.TotalCalls < 10000 {
			calls = i18n.FormatNumber(v.Lang, st.TotalCalls, i18n.NumberOptions{})
		}
		ui.Text(v.T("trayUsageRequestsShort") + " " + calls).Style(trayCaption).Tooltip(v.count("trayUsageTotalRequests", st.TotalCalls))
		hit := "—"
		if ratio := st.PromptCacheHitRatio; ratio != nil {
			hit = strconv.FormatFloat(math.Round(*ratio*1000)/10, 'f', 1, 64) + "%"
			if st.CacheHitRateIncomplete {
				hit = "≈" + hit
			}
		}
		ui.Text(v.T("topologyTickerCache")+" "+hit).Style(trayCaption, s.TextColor(trayPositive))
	})
}

func (v *trayView) tokens(read func() [6]int64, details bool) {
	keys := [...]string{"topologyTickerInput", "trayUsageHitShort", "topologyTickerOutput", "trayUsageReasoningShort", "usageWbDimUnattributed"}
	if details {
		keys[1] = "trayUsageModelCacheShort"
	}
	colors := [...]s.Color{s.Palette.Accent, s.LightDark(s.Hex("#c25720"), s.Hex("#fdba74")), trayPositive, s.LightDark(s.Hex("#7c3aed"), s.Hex("#c4b5fd")), trayMuted}
	amounts := ui.NewMemo(read)
	ui.Row().Style(s.Width(s.Fill), s.Height(6), s.Overflow(s.Clip), s.Background(trayText.Alpha(.07)), s.Radius(3)).Children(func() {
		for i, tone := range colors {
			ui.Box().Style(s.Height(s.Fill), s.Width(func() s.Length {
				a := amounts.Get()
				return s.Percent(float32(a[i]) * 100 / float32(max(1, a[5])))
			}), s.When(func() bool { return amounts.Get()[i] > 0 }, s.MinWidth(4)), s.Background(tone), trayFill)
		}
	})
	ui.Row().Style(s.Gap(5), s.Wrap(true), s.Justify(s.SpaceBetween)).Children(func() {
		if !details {
			ui.Text(func() string { return v.T("trayMetricTokens") + " " + compactCount(amounts.Get()[5]) }).Style(s.FontWeight(s.Semibold), s.FontSize(11))
		}
		for i, key := range keys {
			if i == 3 && !details {
				continue
			}
			ui.Row().Hidden(func() bool { return i == 4 && amounts.Get()[4] == 0 }).Style(s.Gap(3)).Children(func() {
				dot(colors[i])
				ui.Text(func() string { return v.T(key) + " " + compactCount(amounts.Get()[i]) }).Style(trayCaption)
			})
		}
	})
}

type usagePoint struct {
	model.DailyUsageBucket
	label string
}

func trendPoints(rows []model.DailyUsageBucket, today bool, now time.Time, lang string) []usagePoint {
	var points []usagePoint
	for _, b := range rows {
		label := b.Date
		if today {
			if at, err := time.Parse("2006-01-02 15:04 -0700", b.Date); err == nil {
				if at.After(now) {
					continue
				}
				label = at.Format("15:04")
			} else if at, err := time.Parse("15:04", b.Date); err == nil && at.Hour() > now.Hour() {
				continue
			}
		} else if at, err := time.Parse("2006-01-02", b.Date); err == nil {
			label = i18n.FormatDate(lang, at, i18n.DateOptions{Skeleton: "MMMd"})
		}
		points = append(points, usagePoint{b, label})
	}
	return points
}

func (v *trayView) trend(st *model.UsageStats, metric *ui.Signal[int], today bool) {
	items := trendPoints(st.DailyBuckets, today, time.Now(), v.Lang)
	rate := conversionRate(st)
	match, lower := usagePrice(st)
	selected := ui.NewSignal(-1)
	ui.Watch(metric.Get, func(int, int) { selected.Set(-1) })
	values := ui.NewMemoFunc(func() []float64 {
		key := metric.Get()
		out := make([]float64, len(items))
		for i, b := range items {
			out[i] = max(0, [...]float64{float64(b.TotalTokens), float64(b.CallCount), b.CostUsd * rate}[key])
		}
		return out
	}, slices.Equal)
	peak := ui.NewMemo(func() int {
		idx, hi := -1, 0.
		for i, n := range values.Get() {
			if n > 0 && n >= hi {
				idx, hi = i, n
			}
		}
		return idx
	})
	ui.Column().Style(trayCard, s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Gap(8), s.MinHeight(28)).Children(func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(4), s.Wrap(true), s.FontSize(11)).Children(func() {
				ui.Dynamic(func() {
					i := selected.Get()
					hover := i >= 0
					if !hover {
						i = peak.Get()
					}
					if i < 0 {
						ui.Text(v.T("trayUsageTrend")).Style(trayTitle)
						return
					}
					item := items[i]
					price := v.T("usageCostUnavailable")
					if match {
						price = compactMoney(item.CostUsd*rate, "¥", lower)
					}
					primary, secondary := compactCount(item.TotalTokens), price
					switch metric.Get() {
					case 1:
						primary = i18n.FormatNumber(v.Lang, item.CallCount, i18n.NumberOptions{})
					case 2:
						primary, secondary = price, primary
						if hover && match {
							primary = money(item.CostUsd*rate, "¥", lower)
						}
					}
					if hover {
						dot(kit.TitleColor())
					} else {
						dot(traySuccessDot)
						ui.Text(v.T("usageWbTrendPeak")).Style(trayCaption)
					}
					ui.Text(item.label).Style(trayMono, s.FontSize(11), s.FontWeight(s.Semibold), s.SingleLine(true))
					ui.Text(primary).Style(trayMono, s.FontSize(11), s.FontWeight(s.Bold), s.When(hover, s.TextColor(kit.TitleColor())))
					if hover && (item.CallCount > 0 || item.TotalTokens > 0) {
						ui.Text(secondary).Style(trayCaption, trayMono, s.FontSize(11))
					}
				})
			})
			traySegment(metric, v.T("trayUsageTrendMetricAria"), v.T("trayMetricTokens"), v.T("trayMetricCalls"), v.T("trayMetricCost"))
		})
		ui.DynamicOn(metric.Get, func(key int) {
			if len(items) == 0 || key == 2 && !match {
				msg := "trayUsageEmptyTrend"
				if key == 2 && !match {
					msg = "usageCostUnavailable"
				}
				ui.Column().Style(s.Height(62), s.Justify(s.Center), s.Align(s.Center)).Children(func() { ui.Text(v.T(msg)).Style(trayCaption) })
				return
			}
			v.trendPlot(items, values.Peek(), key, peak.Peek(), selected)
		})
	})
}

func (v *trayView) trendPlot(items []usagePoint, values []float64, key, peak int, selected *ui.Signal[int]) {
	xs := make([]float32, len(items))
	for i := range items {
		xs[i] = (float32(i) + .5) / float32(len(items))
	}
	high := max(1., slices.Max(values))
	if key == 1 {
		high = max(2, high)
	}
	if key == 2 && peak >= 0 {
		high = values[peak]
	}
	labels := [2]string{compactCount(int64(high)), "0"}
	if key == 2 {
		labels = [2]string{compactMoney(high, "¥", false), "¥0"}
		if high >= 1000 {
			labels[0] = "¥" + compactCount(int64(high))
		}
	}
	if peak < 0 {
		labels[0] = "—"
	}
	ui.Row().Style(s.Height(62), s.Gap(5), s.Padding(0, 6, 0, 0), s.Align(s.Stretch), trayMono, trayCaption, s.FontSize(9)).Children(func() {
		ui.Column().Style(s.Width(31), s.Justify(s.SpaceBetween), s.Align(s.End), s.Padding(0, 0, 9)).Children(func() { ui.Text(labels[0]); ui.Text(labels[1]) })
		ui.Column().Style(s.Grow(1), s.Padding(6, 0, 0), s.Gap(3)).Children(func() {
			area := ui.Box().Style(s.Height(41), s.Width(s.Fill))
			chart.Select(area, chart.Selection{Index: selected, Xs: func() []float32 { return xs }, Label: v.T("trayUsageTrend"), Describe: func(i int) string { return items[i].label + "  " + strconv.FormatFloat(values[i], 'f', -1, 64) }})
			ui.Effect(func() { selected.Get(); area.Repaint() })
			area.Draw(func(p *ui.Painter, r ui.Rect) {
				for _, y := range []float32{r.Y, r.Y + r.H/2} {
					for x := r.X; x < r.X+r.W; x += 4 {
						p.Line(x, y, x+2, y, 1, trayBorder.Alpha(.4))
					}
				}
				p.Line(r.X, r.Y+r.H, r.X+r.W, r.Y+r.H, 1, trayBorder.Alpha(.55))
				step := r.W / float32(len(items))
				w := min(13, max(2.5, step*.62))
				for i, n := range values {
					x := r.X + r.W*xs[i]
					tone := s.Palette.Accent.Alpha(.72)
					if i == peak {
						tone = traySuccessDot
					}
					if i == selected.Peek() {
						tone = s.Palette.Accent
						p.Fill(ui.Rect{X: x - step/2 + .5, Y: r.Y, W: step - 1, H: r.H}, tone.Alpha(.12), 3)
					}
					h := max(3.5, float32(n/high)*r.H)
					if n <= 0 {
						h, tone = 2, trayBorder.Alpha(.48)
					}
					p.Fill(ui.Rect{X: x - w/2, Y: r.Y + r.H - h, W: w, H: h}, tone, min(2.5, w/2))
				}
			})
			ui.Row().Style(s.Justify(s.SpaceBetween), s.When(len(items) == 1, s.Justify(s.Center))).Children(func() {
				n := min(4, len(items))
				for i := range n {
					j := int(math.Round(float64(i*(len(items)-1)) / float64(max(n-1, 1))))
					ui.Text(items[j].label).Style(s.SingleLine(true))
				}
			})
		})
	})
}

type usageRank struct {
	model.UsageModelBucket
	id          string
	rank        int
	rate, share float64
}

func (v *trayView) modelRanking(expanded *ui.Signal[string]) {
	buckets := ui.NewMemoFunc(func() []usageRank {
		st := v.usage.Get().stats
		if st == nil {
			return nil
		}
		var out []usageRank
		var highest int64
		for _, b := range st.ModelBuckets {
			if b.Calls <= 0 && b.TotalTokens <= 0 {
				continue
			}
			out = append(out, usageRank{UsageModelBucket: b, id: cmp.Or(b.ID, strconv.Itoa(len(out))), rank: len(out) + 1, rate: conversionRate(st)})
			highest = max(highest, b.TotalTokens)
		}
		for i, b := range out {
			if b.TotalTokens > 0 {
				out[i].share = max(5, 100*float64(b.TotalTokens)/float64(highest))
			}
		}
		return out
	}, slices.Equal)
	ui.Row().Style(s.Gap(5), s.Justify(s.SpaceBetween), s.Wrap(true), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Gap(6)).Children(func() {
			kit.Icon("chart-column", 13).Style(s.TextColor(kit.TitleColor))
			ui.Text(v.T("trayUsageTopModels")).Style(trayTitle)
		})
		ui.Text(func() string { return v.T("usageWbSessionModelCount", "count", strconv.Itoa(len(buckets.Get()))) }).Style(trayCaption)
	})
	ui.Show(func() bool { return len(buckets.Get()) > 0 }, func() {
		ui.ScrollView().Scrollbars(false).Style(trayLedger, s.Overflow(s.Scroll), s.MinHeight(0)).Children(func() {
			ui.ForStore(buckets, func(b usageRank) string { return b.id }, func(row *ui.Store[usageRank]) { v.modelRow(row, expanded) })
		})
	}, func() {
		ui.Column().Style(trayLedger, s.Grow(1), s.Justify(s.Center), s.Align(s.Center)).Children(func() { ui.Text(v.T("trayUsageEmptyModels")).Style(trayCaption) })
	})
}

func (v *trayView) modelRow(row *ui.Store[usageRank], expanded *ui.Signal[string]) {
	id := row.Peek().id
	name := func() string { return v.Mask(cmp.Or(row.Get().DisplayName, id, v.T("modelsUnknownName"))) }
	open := func() bool { return expanded.Get() == id }
	first := func() bool { return row.Get().rank == 1 }
	price := func(usd bool) string {
		b := row.Get()
		if !priced(b.UsageModelBucket) {
			return v.T("usageCostUnavailable")
		}
		lower := b.CostLowerBound || b.PricingStatus == "partial"
		if usd {
			return compactMoney(b.CostUsd, "$", lower)
		}
		return compactMoney(b.CostUsd*b.rate, "¥", lower)
	}
	ui.ButtonBase().Label(name).Expanded(open).OnClick(func() { toggleRow(expanded, id) }).Style(trayAction, s.Direction(s.Vertical), s.Align(s.Stretch),
		s.Radius(0), s.Width(s.Fill), s.Padding(6, 12), s.BorderColor(trayBorder.Alpha(.42)), s.BorderWidth(0, 0, 1, 0), s.When(open, s.Background(s.Palette.Accent.Alpha(.08)))).Children(func() {
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Text(func() string { return "#" + strconv.Itoa(row.Get().rank) }).Style(trayCaption, trayMono, s.Width(20), s.FontSize(11), s.FontWeight(s.Bold), s.Dynamic(func() s.Attr { return s.When(first(), s.TextColor(kit.TitleColor())) }))
			ui.Text(name).Style(trayLine, trayMono, s.FontWeight(s.Semibold)).TooltipTruncated()
			ui.Text(func() string { return compactCount(row.Get().TotalTokens) }).Style(trayCaption, trayMono).Tooltip(func() string { return v.count("trayUsageModelCalls", row.Get().Calls) })
			ui.Text(func() string { return price(false) }).Style(trayMono, s.FontWeight(s.Semibold), s.MinWidth(62), s.MaxWidth(100), s.TextAlign(s.End), s.SingleLine(true)).TooltipTruncated()
			trayDisclosure(open)
		})
		ui.Box().Hidden(func() bool { return row.Get().TotalTokens == 0 }).Style(s.Padding(0, 0, 0, 28)).Children(func() {
			ui.Box().Style(s.Height(2.5), s.Radius(2), s.Background(trayText.Alpha(.07))).Children(func() {
				ui.Box().Style(s.Height(2.5), s.Radius(2), s.Background(s.Palette.Accent.Alpha(.58)), s.When(first, s.Background(s.Palette.Accent)), trayFill, s.Width(func() s.Length { return s.Percent(float32(row.Get().share)) }))
			})
		})
	})
	trayDetail(open, 6, func() {
		ui.Row().Style(s.Gap(7), s.Wrap(true), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(func() string { return v.count("trayUsageModelCallsShort", row.Get().Calls) })
			ui.Text(func() string { return price(true) }).Hidden(func() bool { return !priced(row.Get().UsageModelBucket) }).Style(trayMono)
			ui.Text(func() string {
				b := row.Get()
				if b.CacheRead <= 0 {
					return ""
				}
				pct := math.Round(float64(b.CacheRead) * 100 / float64(b.Input+b.CacheWrite+b.CacheRead))
				return v.T("trayDispatchCacheBadge", "pct", fmt.Sprint(pct))
			}).Style(s.TextColor(trayPositive))
		})
		v.tokens(func() [6]int64 {
			b := row.Get()
			return [6]int64{b.Input + b.CacheWrite, b.CacheRead, b.Output, b.Reasoning, b.Unattributed, b.TotalTokens}
		}, true)
	})
}
