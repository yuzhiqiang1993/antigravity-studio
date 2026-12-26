package usage

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type currency struct {
	rate float64
	cny  bool
}

func newMoney(rate float64, choice int) currency {
	if rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		rate = 7.25
	}
	return currency{rate: rate, cny: choice == 1}
}

func (m currency) convert(usd float64) float64 {
	if m.cny {
		return usd * m.rate
	}
	return usd
}

func (m currency) opposite() currency {
	m.cny = !m.cny
	return m
}

func (m currency) symbol() string {
	if m.cny {
		return "¥"
	}
	return "$"
}

func (m currency) format(usd float64) string { return m.amount(m.convert(usd)) }

func (m currency) alternate(usd float64) string { return m.opposite().format(usd) }

func fixed(value float64, places int) string {
	factor := math.Pow10(places)
	return strconv.FormatFloat(math.Round(value*factor)/factor, 'f', places, 64)
}

func (m currency) amount(value float64) string {
	symbol := m.symbol()
	switch {
	case value <= 0 || m.cny && value < .01:
		return symbol + "0"
	case value < .01:
		return symbol + decimal(value, 1-int(math.Floor(math.Log10(value))))
	case value < 1:
		return symbol + fixed(value, 2)
	case value < 10:
		return symbol + fixed(value, 1)
	default:
		return symbol + number(int64(math.Round(value)))
	}
}

func (m currency) average(value float64) string {
	switch {
	case m.cny && value < .01:
		return "¥" + fixed(value, 3)
	case !m.cny && value < .001:
		return "$" + fixed(value, 4)
	case !m.cny && value < .1:
		return "$" + fixed(value, 3)
	default:
		return m.amount(value)
	}
}

func approx(lower bool) string {
	if lower {
		return "≈"
	}
	return ""
}

func (m currency) cost(usd float64, lower bool) string { return approx(lower) + m.format(usd) }

func (d *dashboard) tokens(n int64) string {
	if model.IsChineseLanguage(d.Lang) {
		if n >= 10000 {
			unit, divisor := "万", 1e4
			if d.Lang == "zh-TW" {
				unit = "萬"
			}
			if n >= 1e8 {
				unit, divisor = "亿", 1e8
				if d.Lang == "zh-TW" {
					unit = "億"
				}
			}
			return decimal(float64(n)/divisor, 2) + " " + unit
		}
	} else {
		for i, size := range [...]int64{1e9, 1e6, 1e3} {
			if n >= size {
				return fixed(float64(n)/float64(size), [...]int{2, 1, 1}[i]) + [...]string{"B", "M", "K"}[i]
			}
		}
	}
	return strconv.FormatInt(n, 10)
}

func (d *dashboard) count(n int64) string {
	return i18n.FormatNumber(d.Lang, n, i18n.NumberOptions{Integer: true})
}

func number(n int64) string {
	v := strconv.FormatInt(n, 10)
	for i := len(v) - 3; i > 0; i -= 3 {
		v = v[:i] + "," + v[i:]
	}
	return v
}

func decimal(v float64, precision int) string {
	return strings.TrimRight(strings.TrimRight(fixed(v, precision), "0"), ".")
}

func compact(n int64) string {
	for i, size := range [...]int64{1e9, 1e6, 1e3} {
		if n < size {
			continue
		}
		v := float64(n) / float64(size)
		label := decimal(v, [...]int{2, 1, 1}[i])
		if v >= 100 {
			label = fixed(v, 0)
		}
		return label + [...]string{"B", "M", "K"}[i]
	}
	return strconv.FormatInt(n, 10)
}

func share(ratio float64) string {
	if ratio <= 0 {
		return "0%"
	}
	if ratio < .001 {
		return "<0.1%"
	}
	return fixed(ratio*100, 1) + "%"
}

var (
	modelPrefix = regexp.MustCompile(`(?i)^(?:(?:(?:official-)?(?:variant|binding)|catalog|runtime):\s*|models/)+`)
	internalID  = regexp.MustCompile(`(?i)^(?:unknown$|(?:byok|variant|binding|catalog|runtime)-|model[_-]placeholder[_-]|chat_|internal_|checkpointer|summarizer)`)
	archivedID  = regexp.MustCompile(`(?i)^byok-(.+)-[0-9a-f]{8}(-.*)?$`)
)

func (d *dashboard) modelName(name, id string) string {
	for _, raw := range []string{name, id} {
		value := modelPrefix.ReplaceAllString(strings.TrimSpace(raw), "")
		if value != "" && !internalID.MatchString(value) {
			return d.Mask(value)
		}
	}
	if match := archivedID.FindStringSubmatch(id); match != nil {
		return d.Mask(match[1] + match[2])
	}
	return d.T("modelsUnknownName")
}

func modelPriced(b model.UsageModelBucket) bool {
	return b.PricingStatus != "unpriced" && (b.PricingMatched || b.CostUsd > 0)
}

func coverage(v *model.UsageStats) (matched, lower bool) {
	lower = v.CostLowerBound || v.UnpricedCalls > 0 || v.UnpricedTokens > 0 || v.UncertainCalls > 0
	matched = !lower || v.EstimatedCostUsd > 0 || v.TotalCalls > v.UnpricedCalls || slices.ContainsFunc(v.ModelBuckets, modelPriced)
	return matched, lower
}

type composition [6]int64

var dimKeys = [...]string{"usageWbDimInput", "usageWbDimCacheRead", "usageWbDimCacheWrite", "usageWbDimOutput", "usageWbDimReasoning", "usageWbDimUnattributed"}
var dimColors = [...]s.Color{
	s.LightDark(s.Hex("#0284c7"), s.Hex("#38bdf8")), s.LightDark(s.Hex("#059669"), s.Hex("#34d399")),
	s.LightDark(s.Hex("#0d9488"), s.Hex("#2dd4bf")), s.LightDark(s.Hex("#d97706"), s.Hex("#fbbf24")),
	s.LightDark(s.Hex("#7c3aed"), s.Hex("#a78bfa")), s.LightDark(s.Hex("#64748b"), s.Hex("#94a3b8")),
}

func totals(v *model.UsageStats) composition {
	return composition{v.TotalInput, v.TotalCacheRead, v.TotalCacheWrite, v.TotalOutput, v.TotalReasoning, v.TotalUnattributed}
}

func (c composition) total() int64 {
	var n int64
	for _, x := range c {
		n += max(0, x)
	}
	return n
}

func (d *dashboard) toggleDimension(i int) {
	if d.focus.Peek() == i {
		d.focus.Set(-1)
	} else {
		d.focus.Set(i)
	}
}

func (d *dashboard) tokenStrip(c composition, interactive bool) {
	height := 8
	if interactive {
		height = 10
	}
	ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Height(height), s.Gap(2), s.Radius(5), s.Overflow(s.Clip), s.Background(s.Palette.Text.Alpha(.07))).Children(func() {
		for i, n := range c {
			if n <= 0 {
				continue
			}
			color := dimColors[i]
			weight := float64(n) / float64(c.total())
			progress := func() float64 { return weight }
			if interactive {
				progress = tween(d.values, "strip"+dimKeys[i], weight, ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(.4, 0, .2, 1)})
			}
			r := ui.Box().Style(s.Height(s.Fill), s.Grow(func() float32 { return float32(progress()) }), s.MinWidth(4), s.Background(color))
			if !interactive {
				continue
			}
			label := d.T(dimKeys[i])
			r.Label(label).Tooltip(label+" · "+d.tokens(n)+" ("+share(float64(n)/float64(c.total()))+")").Role(ui.RoleButton).Focusable().Checked(func() bool { return d.focus.Get() == i }).OnClick(func() { d.toggleDimension(i) }).
				Style(s.Cursor(s.CursorPointer), s.When(func() bool { return d.focus.Get() >= 0 && d.focus.Get() != i }, s.Opacity(.25)),
					s.Hover(s.Background(color.Mix(white, .12))), s.Pressed(s.Scale(.97)),
					ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(.4, 0, .2, 1)}}))
		}
	})
}

func summaryColumns(count int) s.Attr {
	size := ui.Current().Size()
	return s.Columns(func() s.TrackList {
		if size.Get().Width < 640 {
			return s.Repeat(max(2, count/2), s.Fr(1))
		}
		return s.Repeat(count, s.Fr(1))
	})
}

func (d *dashboard) summary(v *snapshot) {
	ui.Column().Style(card(), s.Padding(16), s.Gap(12), s.MinHeight(188), s.Justify(s.SpaceBetween)).Children(func() {
		d.kpis(v.UsageStats)
		c := totals(v.UsageStats)
		ui.Column().Style(s.Gap(10), s.PaddingTop(12), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.55))).Children(func() {
			row(func() {
				d.tokenStrip(c, true)
				size := ui.Current().Size()
				ui.Text(d.T("usageWbDimensionFocusHint")).Style(muted, s.SingleLine(true)).Hidden(func() bool { return size.Get().Width < 1280 })
			})
			count := 4
			if c[2] > 0 {
				count++
			}
			if c[5] > 0 {
				count++
			}
			ui.Box().Style(summaryColumns(count), s.Gap(6)).Children(func() {
				for i, n := range c {
					if n > 0 || i != 2 && i != 5 {
						d.dimension(i, n, max(1, c.total(), v.TotalTokens))
					}
				}
			})
		})
	})
}

func (d *dashboard) dimension(i int, n, total int64) {
	label := d.T(dimKeys[i])
	color := dimColors[i]
	ratio := float64(n) / float64(total)
	hint := label + " · " + share(ratio) + " (" + d.T("usageWbDimensionFocusHint") + ")"
	if i == 5 {
		hint = d.T("usageUnattributedHint")
	}
	active := func() bool { return d.focus.Get() == i }
	ui.ButtonBase().Group().Label(label).Tooltip(hint).Disabled(n <= 0).Checked(active).OnClick(func() { d.toggleDimension(i) }).
		Style(s.Direction(s.Vertical), s.MinWidth(0), s.Align(s.Stretch), s.Gap(4), s.Padding(6, 8), s.Height(52), s.Radius(8), s.BorderWidth(1),
			s.BorderColor(s.Palette.Border.Alpha(.42)), hover,
			s.Disabled(s.Opacity(.55), s.BorderColor(s.Transparent)), s.Checked(s.Background(color.Alpha(.12)), s.BorderColor(color.Alpha(.48)))).Children(func() {
		ui.Row().Style(s.Gap(6)).Children(func() {
			dot(color, 8)
			ui.Text(label).Style(muted, s.FontWeight(s.Medium), s.SingleLine(true), s.GroupHover(s.TextColor(s.Palette.Text)), hoverMotion)
		})
		ui.Row().Style(s.Gap(3), s.Align(s.Baseline), s.Justify(s.SpaceBetween)).Children(func() {
			d.tokenCounter(dimKeys[i], n).Style(s.FontSize(11.5), s.FontWeight(s.Bold)).Tooltip(d.count(n))
			d.counter(dimKeys[i]+"%", ratio, share).Style(muted, s.NoShrink(true))
		})
	})
}

func (d *dashboard) tokenCounter(key string, n int64) ui.Element {
	return d.counter(key, float64(n), func(v float64) string { return d.tokens(int64(math.Round(v))) })
}

func (d *dashboard) kpis(v *model.UsageStats) {
	stat := func(label, tip string, value func(), subtitle func()) {
		ui.Column().Style(s.MinWidth(0), s.Gap(2)).Tooltip(tip).Children(func() {
			ui.Text(d.T(label)).Style(muted, s.FontWeight(s.Medium), s.SingleLine(true))
			ui.Row().Style(mono, s.FontSize(19), s.FontWeight(s.Bold), s.Height(26), s.Gap(4), s.Align(s.Baseline), s.LetterSpacing(-.45)).Children(value)
			ui.Row().Style(muted, s.Height(16)).Children(subtitle)
		})
	}
	ui.Box().Style(summaryColumns(4), s.Align(s.Start), s.Gap(14)).Children(func() {
		stat("usageKpiTotalTokensTitle", d.count(v.TotalTokens)+" "+d.T("usageWbLedgerColTokens"), func() { d.tokenCounter("total", v.TotalTokens) }, func() {
			if v.TotalCalls > 0 {
				d.counter("avgTokens", math.Round(float64(v.TotalTokens)/float64(v.TotalCalls)), func(n float64) string {
					return d.T("usageWbAvgTokensPerCall", "tokens", d.tokens(int64(math.Round(n))))
				})
			}
		})
		partial := v.CacheCoverageRatio != nil && *v.CacheCoverageRatio < 1
		tip := d.count(v.TotalCacheRead)
		if partial {
			tip = d.T("usageCacheCoverageTooltip", "reported", d.tokens(v.CacheReportedInput), "unreported", d.tokens(v.CacheUnreportedInput))
		}
		stat("usageWbCacheHitTitle", tip, func() {
			if v.PromptCacheHitRatio == nil {
				ui.Text("—")
				return
			}
			d.counter("hit", *v.PromptCacheHitRatio*100, func(n float64) string { return approx(v.CacheHitRateIncomplete) + fixed(n, 1) + "%" }).
				Style(s.When(*v.PromptCacheHitRatio > 0, s.TextColor(s.Palette.Success)))
		}, func() {
			if partial {
				d.counter("coverage", *v.CacheCoverageRatio*100, func(n float64) string { return d.T("usageCacheCoverageLabel", "pct", fixed(n, 1)) })
			} else if v.TotalCacheRead > 0 {
				d.counter("cache", float64(v.TotalCacheRead), func(n float64) string { return d.T("usageWbCacheHitSub", "tokens", d.tokens(int64(math.Round(n)))) })
			}
		})
		count := func(n float64) string { return d.count(int64(math.Round(n))) }
		stat("usageWbCallsAndSessions", d.count(v.TotalCalls)+" / "+d.count(v.TotalConversations), func() {
			d.counter("calls", float64(v.TotalCalls), count)
			if v.TotalConversations > 0 {
				d.counter("sessions", float64(v.TotalConversations), func(n float64) string { return "/ " + count(n) }).Style(s.FontSize(12),
					s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
			}
		}, func() {
			if v.TotalCalls > 0 && v.TotalConversations > 0 {
				d.counter("avgCalls", float64(v.TotalCalls)/float64(v.TotalConversations), func(n float64) string { return d.T("usageWbAvgCallsPerSession", "calls", decimal(n, 1)) })
			}
		})
		output := v.TotalOutput + v.TotalReasoning
		stat("usageWbEffectiveOutputShare", d.T("usageWbTotalOutputTooltip", "output", d.tokens(v.TotalOutput), "reasoning", d.tokens(v.TotalReasoning)), func() { d.tokenCounter("out", output) }, func() {
			d.counter("out%", float64(output)/float64(max(1, v.TotalTokens)), func(n float64) string { return d.T("usageWbEffectiveOutputRatio", "pct", share(n)) })
		})
	})
}
