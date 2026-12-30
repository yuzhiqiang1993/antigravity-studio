package usage

import (
	"math"
	"strconv"

	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (m currency) formatQuota(usd float64) string { return m.quotaAmount(m.convert(usd)) }

// 动画传入的是已经换算到当前币种的金额。
func (m currency) quotaAmount(value float64) string {
	if value > 0 && value < .01 {
		return m.symbol() + decimal(value, 4)
	}
	cents := int64(math.Round(value * 100))
	return m.symbol() + number(cents/100) + "." + strconv.FormatInt(100+cents%100, 10)[1:]
}

func (m currency) sampleAmount(usd float64, lower bool) string {
	value := m.convert(usd)
	if !lower {
		return m.quotaAmount(value)
	}
	// 仅已记录的金额可表示为下限，换汇后也不能向上取整。
	scale := 100.
	if value < .01 {
		scale = 10000
	}
	units := math.Round(value * scale)
	if units/scale > value {
		units--
	}
	return "≥ " + m.quotaAmount(units/scale)
}

func (d *dashboard) confidenceLabel(w *model.QuotaWindowValueEstimate) {
	var label string
	ink := white
	switch w.Confidence {
	case "high":
		label = d.T("quotaValueConfidenceHigh")
	case "medium":
		label = d.T("quotaValueConfidenceMedium")
	case "low":
		label = d.T("quotaValueConfidenceLow")
		ink = s.Hex("#fde68a")
	default:
		return
	}
	ui.Text(label).Focusable().Style(s.TextColor(ink), s.Background(ink.Alpha(.14)), s.FontSize(11), s.FontWeight(s.Semibold),
		s.Padding(3, 7), s.Radius(6)).Tooltip(d.confidenceHint(w))
}

func (d *dashboard) confidenceHint(w *model.QuotaWindowValueEstimate) string {
	reason := d.confidenceReason(w)
	percent := func(n float64) string {
		return i18n.FormatNumber(d.Lang, min(n, 100)/100, i18n.NumberOptions{Percent: true, MaxFractionDigits: 2})
	}
	samples := w.Samples
	switch {
	case len(samples) == 1 && samples[0].ConsumedPercent > 0:
		return d.T("quotaValueConfidenceOne", "used", percent(samples[0].ConsumedPercent)) + "\n" + reason
	case len(samples) == 2 && samples[0].ConsumedPercent > 0 && samples[1].ConsumedPercent > 0:
		return d.T("quotaValueConfidencePair", "first", percent(samples[0].ConsumedPercent), "second", percent(samples[1].ConsumedPercent)) + "\n" + reason
	default:
		return reason
	}
}

func (d *dashboard) confidenceReason(w *model.QuotaWindowValueEstimate) string {
	switch w.ConfidenceReason {
	case model.QuotaReasonFewWindows:
		return d.T("quotaValueConfidenceFewWindows")
	case model.QuotaReasonSmallSpan:
		return d.T("quotaValueConfidenceSmallSpan")
	case model.QuotaReasonConcentrated:
		return d.T("quotaValueConfidenceConcentrated")
	case model.QuotaReasonCostSpread:
		return d.T("quotaValueConfidenceCostSpread")
	case model.QuotaReasonTokenSpread:
		return d.T("quotaValueConfidenceTokenSpread")
	case model.QuotaReasonLowerBound:
		_, hint := d.estimateWarning(w)
		return hint
	case model.QuotaReasonMissingInterval:
		return d.T("quotaValueConfidenceMissingInterval")
	case model.QuotaReasonUnmatchedUsage:
		return d.T("quotaValueConfidenceUnmatchedUsage")
	case model.QuotaReasonBackfill:
		return d.T("quotaValueConfidenceBackfill")
	}
	if w.Confidence == "high" {
		return d.T("quotaValueConfidenceHighHint")
	}
	return d.T("quotaValueConfidenceHint")
}

func (d *dashboard) estimateWarning(w *model.QuotaWindowValueEstimate) (label, hint string) {
	if w.PricingCoverageRatio < 1 {
		return d.T("quotaValueMissingPrices"), d.T("quotaValueMissingPricesHint")
	}
	return d.T("quotaValueMissingUsage"), d.T("quotaValueMissingUsageHint")
}

func (d *dashboard) referenceRange(w *model.QuotaWindowValueEstimate, m currency) {
	var label, hint string
	var low, high, minTokens, maxTokens float64
	switch {
	case len(w.Samples) == 2:
		// 两条时直接对照各自的外推值，金额和 Token 的高低顺序可能相反。
		a, b := w.Samples[0], w.Samples[1]
		low, high = min(a.ProjectedFullCostUSD, b.ProjectedFullCostUSD), max(a.ProjectedFullCostUSD, b.ProjectedFullCostUSD)
		minTokens, maxTokens = min(a.ProjectedFullTokens, b.ProjectedFullTokens), max(a.ProjectedFullTokens, b.ProjectedFullTokens)
		label = d.T("quotaValueSampleRange")
		hint = d.T("quotaValueSampleRangeHint")
	case w.SampleWindowCount > 2 && w.CostUSDP25 != nil && w.CostUSDP75 != nil:
		low, high = *w.CostUSDP25, *w.CostUSDP75
		if w.TotalTokensP25 != nil && w.TotalTokensP75 != nil {
			minTokens, maxTokens = *w.TotalTokensP25, *w.TotalTokensP75
		}
		label = d.T("quotaValueMiddleHalf")
		hint = d.T("quotaValueMiddleHalfHint")
	default:
		return
	}
	wrap(func() {
		amount := m.formatQuota(low) + "–" + m.formatQuota(high)
		ui.Text(label + " " + amount).Style(s.TextColor(white.Alpha(.85))).Tooltip(hint)
		if minTokens > 0 {
			tokens := d.tokens(int64(math.Round(minTokens))) + "–" + d.tokens(int64(math.Round(maxTokens)))
			ui.Text("·  " + tokens + " " + d.T("quotaValueTokenUnit")).Style(s.TextColor(white.Alpha(.75))).Tooltip(hint)
		}
	})
}
