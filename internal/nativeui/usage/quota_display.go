package usage

import (
	"math"
	"strconv"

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

func (d *dashboard) confidenceLabel(confidence string) {
	var label string
	ink := white
	switch confidence {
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
	ui.Text(label).Style(s.TextColor(ink), s.Background(ink.Alpha(.14)), s.FontSize(11), s.FontWeight(s.Semibold), s.Padding(3, 7), s.Radius(6)).Tooltip(d.T("quotaValueConfidenceHint"))
}

func (d *dashboard) estimateWarning(w *model.QuotaWindowValueEstimate) string {
	if w.PricingCoverageRatio < 1 {
		return d.T("quotaValueMissingPrices")
	}
	return d.T("quotaValueMissingUsage")
}

func (d *dashboard) referenceRange(w *model.QuotaWindowValueEstimate, m currency) {
	var label string
	var low, high, minTokens, maxTokens float64
	switch {
	case len(w.Samples) == 2:
		// 两条时直接对照各自的外推值，金额和 Token 的高低顺序可能相反。
		a, b := w.Samples[0], w.Samples[1]
		low, high = min(a.ProjectedFullCostUSD, b.ProjectedFullCostUSD), max(a.ProjectedFullCostUSD, b.ProjectedFullCostUSD)
		minTokens, maxTokens = min(a.ProjectedFullTokens, b.ProjectedFullTokens), max(a.ProjectedFullTokens, b.ProjectedFullTokens)
		label = d.T("quotaValueSampleRange")
	case w.SampleWindowCount > 2 && w.CostUSDP25 != nil && w.CostUSDP75 != nil:
		low, high = *w.CostUSDP25, *w.CostUSDP75
		if w.TotalTokensP25 != nil && w.TotalTokensP75 != nil {
			minTokens, maxTokens = *w.TotalTokensP25, *w.TotalTokensP75
		}
		label = d.T("quotaValueMiddleHalf")
	default:
		return
	}
	wrap(func() {
		amount := m.formatQuota(low) + "–" + m.formatQuota(high)
		ui.Text(label + " " + amount).Style(s.TextColor(white.Alpha(.85)))
		if minTokens > 0 {
			tokens := d.tokens(int64(math.Round(minTokens))) + "–" + d.tokens(int64(math.Round(maxTokens)))
			ui.Text("·  " + tokens + " " + d.T("quotaValueTokenUnit")).Style(s.TextColor(white.Alpha(.75)))
		}
	})
}
