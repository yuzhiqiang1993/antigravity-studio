package usage

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (d *dashboard) breakdownCard(t model.QuotaTierValueEstimate, w *model.QuotaWindowValueEstimate, weekly bool, m currency) {
	supported := weekly || t.FiveHourSupported
	title := d.windowTitle(weekly)
	ui.Column().Style(card(), s.Padding(16), s.BorderColor(s.Palette.Border.Alpha(.75)), s.Gap(12), s.Grow(1), s.Basis(435)).Children(func() {
		row(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Semibold))
			if !supported {
				kit.Spacer()
				kit.Muted(d.T("quotaValueWeeklyOnlyShort"))
			}
		})
		if !supported || !ready(w) {
			msg := d.T("quotaValueLocalEmptyHint")
			if !supported {
				msg = d.T("quotaValueWeeklyOnlyDesc")
			}
			ui.Box().Style(s.Justify(s.Center), s.Align(s.Center), s.Grow(1), s.Basis(80)).Children(func() { kit.Muted(msg) })
			return
		}
		d.spectrum(title, w)
		if len(w.ModelMix) > 0 {
			_, tip := d.mix(w.ModelMix, m)
			ui.Column().Style(s.Gap(6)).Tooltip(tip).Label(d.T("quotaValueModelsAriaLabel")).Children(func() {
				row(func() {
					kit.Muted(d.T("quotaValueModelsHeading"))
					kit.Spacer()
					if len(w.ModelMix) > 3 {
						kit.Muted(d.T("quotaValueModelsTotalCount", "count", strconv.Itoa(len(w.ModelMix))))
					}
				})
				for i, b := range w.ModelMix[:min(3, len(w.ModelMix))] {
					d.modelShare(title, b, i, true)
				}
			})
		}
		if len(w.Samples) > 0 {
			ui.Column().Style(s.Grow(1), s.Basis(34), s.Justify(s.End)).Children(func() { d.sampleButton(w.Samples, weekly, m, tierName(d.Page, t.TierKey)+" · "+d.familyName()) })
		}
	})
}

// 与旧版一致，非空分项至少显示 1%，余数优先补给小数部分最大的分项。
func splitPercent(parts [3]int64, total int64) (pct [3]int) {
	var fractions [3]float64
	remaining := 100
	for i, n := range parts {
		if n <= 0 {
			continue
		}
		exact := 100 * float64(n) / float64(total)
		pct[i] = max(1, int(exact))
		remaining -= pct[i]
		fractions[i] = exact - math.Floor(exact)
	}
	indices := []int{0, 1, 2}
	slices.SortStableFunc(indices, func(a, b int) int {
		if remaining < 0 {
			return cmp.Compare(pct[b], pct[a])
		}
		return cmp.Compare(fractions[b], fractions[a])
	})
	for _, i := range indices {
		if remaining > 0 && parts[i] > 0 {
			pct[i]++
			remaining--
		} else if remaining < 0 && pct[i] > 1 {
			pct[i]--
			remaining++
		}
	}
	return pct
}

func (d *dashboard) spectrum(title string, w *model.QuotaWindowValueEstimate) {
	b := w.TokenBreakdown
	parts := [3]int64{b.Input, b.CacheRead + b.CacheWrite, b.Output + b.Reasoning}
	total := parts[0] + parts[1] + parts[2]
	if total <= 0 {
		return
	}
	pct := splitPercent(parts, total)
	labels := []string{d.T("quotaValueSpectrumInput"), d.T("quotaValueSpectrumCache"), d.T("quotaValueSpectrumOutput")}
	tips := []string{labels[0] + " · " + d.tokens(b.Input) + " (" + strconv.Itoa(pct[0]) + "%)", d.T("quotaValueSpectrumTooltipCacheDetail", "read", d.tokens(b.CacheRead), "write", d.tokens(b.CacheWrite)), d.T("quotaValueSpectrumTooltipOutputDetail", "output", d.tokens(b.Output), "reasoning", d.tokens(b.Reasoning)), d.T("quotaValueSpectrumTooltipPricedShare", "pct", fixed(w.PricingCoverageRatio*100, 0))}
	if w.PromptCacheHitRatio != nil {
		tips = append(tips, d.T("quotaValueSpectrumTooltipCacheHit", "pct", fixed(*w.PromptCacheHitRatio*100, 1)))
	}
	colors := []s.Color{dimColors[0], dimColors[1], dimColors[3]}
	ui.Column().Style(s.Gap(10)).Children(func() {
		ui.Row().Style(s.Height(10), s.Radius(5), s.Gap(2), s.Overflow(s.Clip), s.Background(s.Palette.Text.Alpha(.07))).Label(title).
			Tooltip(strings.Join(tips, "\n")).Children(func() {
			for i, n := range parts {
				if n == 0 {
					continue
				}
				fraction := tween(d.values, title+labels[i]+"Ratio", float64(n)/float64(total), progressMotion)
				ui.Box().Style(s.Height(s.Fill), s.MinWidth(5), s.Grow(func() float32 { return float32(fraction()) }), s.Background(colors[i]))
			}
		})
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			for i, n := range parts {
				ui.Column().Style(s.Grow(1), s.Basis(104), s.Radius(12), s.Padding(8, 12), s.Background(kit.Colors().Variant.Alpha(.6)), s.Gap(4)).Tooltip(tips[i]).Children(func() {
					ui.Row().Style(s.Gap(6), s.TextColor(s.Palette.TextMuted)).Children(func() {
						dot(colors[i], 8)
						ui.Text(labels[i]).Style(s.Grow(1), s.SingleLine(true))
						d.counter(title+labels[i]+"%", float64(pct[i]), func(n float64) string { return fixed(n, 0) + "%" })
					})
					d.tokenCounter(title+labels[i], n).Style(s.FontSize(14), s.FontWeight(s.Bold)).Tooltip(number(n))
				})
			}
		})
	})
}

func modelPercent(ratio float64) string {
	if ratio > 0 && ratio < .01 {
		return "<1%"
	}
	return fixed(max(0, min(100, ratio*100)), 0) + "%"
}

func (d *dashboard) modelShare(title string, b model.QuotaValueModelShare, i int, bar bool) {
	level := model.NormalizeQuotaReasoningLevel(b.ReasoningLevel)
	name := d.modelName(b.DisplayName, b.ModelID)
	ui.Row().Style(s.Gap(6), s.FontSize(13)).Children(func() {
		ui.Text(name).Style(s.FontWeight(s.Medium), s.SingleLine(true), s.When(i == 0, s.FontWeight(s.Semibold)))
		if k := reasoningKeys[level]; k != "" {
			ink := s.Palette.TextMuted
			switch level {
			case "x_high", "max":
				ink = s.LightDark(s.Hex("#5b21b6"), s.Hex("#c4b5fd"))
			case "high":
				ink = s.Palette.Accent
			case "medium":
				ink = s.LightDark(s.Hex("#0f766e"), s.Hex("#5eead4"))
			}
			ui.Text(d.T(k)).Style(s.FontSize(12), s.TextColor(ink), s.NoShrink(true))
		}
		kit.Spacer()
		if bar {
			fill := tween(d.values, title+"Model"+strconv.Itoa(i), b.ShareRatio, progressMotion)
			ui.Row().Style(s.Width(64)).Children(func() { fillBar(fill, s.Palette.Accent.Alpha(.8)) })
		}
		ui.Text(modelPercent(b.ShareRatio)).Style(mono, s.TextAlign(s.End), s.Width(36), s.FontSize(12), s.When(i > 0, s.TextColor(s.Palette.TextMuted)),
			s.When(i == 0, s.FontWeight(s.Semibold)))
	})
}
