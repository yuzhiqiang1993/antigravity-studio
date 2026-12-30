package usage

import (
	"math"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

func (d *dashboard) currencySwitch() {
	label := d.T("usageWbCurrencyToggleTooltip")
	bg := s.Hex("#020617")
	ui.Row().Label(label).Role(ui.RoleRadioGroup).Tooltip(label).Style(s.Padding(2), s.Height(26), s.Radius(14),
		s.Background(s.LightDark(bg.Alpha(.22), bg.Alpha(.32))), s.BorderWidth(1), s.BorderColor(white.Alpha(.16)), s.NoShrink(true)).Children(func() {
		x := tween(d.values, "currencyX", float64(1-d.currency.Peek())*28, ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)})
		ui.Box().Style(s.Position(s.Absolute), s.Top(2), s.Left(2), s.Width(28), s.Height(20), s.Radius(11), s.BorderWidth(1), s.BorderColor(white.Alpha(.28)),
			ui.LivePose(func() s.Transform { return s.Transform{X: float32(x())} }),
			ui.GradientFill(ui.LinearGradient{Angle: 180, From: white.Alpha(.28), To: white.Alpha(.18)}), cardShadow)
		for i, symbol := range []string{"¥", "$"} {
			code := 1 - i
			ui.ButtonBase().Role(ui.RoleRadio).Label(d.T([...]string{"usageWbCurrencyCny", "usageWbCurrencyUsd"}[i])).Checked(func() bool { return d.currency.Get() == code }).OnClick(func() { d.currency.Set(code) }).
				Style(mono, s.Width(28), s.Height(20), s.Radius(10), s.Align(s.Center), s.Justify(s.Center), s.FontSize(11), s.FontWeight(s.Semibold),
					s.TextColor(white.Alpha(.58)), hoverMotion, s.Hover(s.TextColor(white.Alpha(.9))), s.Checked(s.TextColor(white), s.FontWeight(s.Bold))).
				Children(func() { ui.Text(symbol) })
		}
	})
}

func (d *dashboard) spotlight(v *snapshot, m currency) {
	matched, lower := coverage(v.UsageStats)
	priced := max(0, v.TotalCalls-v.UnpricedCalls)
	pct := 100.
	if v.TotalCalls > 0 {
		pct = math.Round(100 * float64(priced) / float64(v.TotalCalls))
	}
	var names []string
	first := -1
	for i, b := range v.ModelBuckets {
		if !modelPriced(b) && (b.TotalTokens > 0 || b.Calls > 0) {
			if first < 0 {
				first = i
			}
			names = append(names, d.modelName(b.DisplayName, b.ID))
		}
	}
	hint := d.T("usageWbCostCoverageTooltip", "priced", d.count(priced), "total", d.count(v.TotalCalls), "missing", d.count(v.UnpricedCalls))
	if lower && len(names) > 0 {
		models := strings.Join(names[:min(3, len(names))], d.T("usageListSeparator"))
		if len(names) > 3 {
			models += " +" + strconv.Itoa(len(names)-3)
		}
		hint = d.T("usageWbCostCoverageTooltipWithModels", "priced", d.count(priced), "total", d.count(v.TotalCalls), "missing", d.count(v.UnpricedCalls), "models", models)
	}
	hero(.9).Style(s.Padding(16), s.MinHeight(185), s.Gap(8), s.Grow(1), s.Basis(185)).Children(func() {
		wrap(func() {
			ui.Text(d.T("usageWbKnownCostBadge")).Style(s.FontWeight(s.Semibold), s.FontSize(12), s.TextColor(white.Alpha(.9))).Tooltip(hint)
			if matched && lower {
				d.counter("priced", pct, func(x float64) string { return "· " + d.T("usageWbPricingCoverageShort") + " " + fixed(x, 0) + "%" }).
					Style(s.FontSize(11), s.TextColor(white.Alpha(.75))).Tooltip(hint)
			}
			kit.Spacer()
			if first >= 0 {
				label := d.T("usageWbSetupPricingAction")
				action(label, func() { d.openEditor(v, v.ModelBuckets[first]) }).Tooltip(hint).Style(s.Height(26), s.Radius(14), s.TextColor(white),
					s.BorderWidth(1), s.BorderColor(white.Alpha(.3)), s.Background(white.Alpha(.18)), s.Hover(s.Background(white.Alpha(.28)))).
					Children(func() { kit.Icon("sliders-horizontal", 11); ui.Text(label) })
			}
			d.currencySwitch()
		})
		if !matched {
			ui.Text(d.T("usageCostUnavailable")).Style(s.FontSize(26), s.FontWeight(s.Bold))
			ui.Text(d.T("usageWbUnpricedGuideHint", "count", strconv.Itoa(max(1, len(names))))).Style(s.FontSize(12), s.TextColor(white.Alpha(.85)))
			return
		}
		prefix := approx(lower)
		ui.Column().Style(s.Gap(4)).Children(func() {
			d.counter("cost", m.convert(v.EstimatedCostUsd), func(n float64) string { return prefix + m.amount(n) }).Style(s.FontSize(30), s.FontWeight(s.Bold), s.LetterSpacing(-.75))
			wrap(func() {
				d.alternate("costAlt", m, v.EstimatedCostUsd, currency.amount)
				if v.TotalCalls > 0 && v.EstimatedCostUsd > 0 {
					ui.Text("·  " + d.T("usageWbAvgCallCost")).Style(s.TextColor(white.Alpha(.85)))
					d.counter("avgCost", m.convert(v.EstimatedCostUsd)/float64(v.TotalCalls), func(n float64) string { return prefix + m.average(n) }).Style(s.FontWeight(s.Semibold))
				}
			})
		})
		d.costFooter(v, m, pct, prefix)
	})
}

func (d *dashboard) alternate(key string, m currency, usd float64, format func(currency, float64) string) {
	other := m.opposite()
	label := d.T("usageWbCurrencyCny")
	if m.cny {
		label = d.T("usageWbCurrencyUsd")
	}
	action(label, func() { d.currency.Set(1 - d.currency.Peek()) }).Style(s.Padding(1, 4), s.Radius(4), s.FontSize(12), s.FontWeight(s.Medium),
		s.TextColor(white.Alpha(.85)), s.Hover(s.Background(white.Alpha(.14)), s.TextColor(white))).Tooltip(d.T("usageWbCurrencyToggleTooltip")).Children(func() {
		d.counter(key, other.convert(usd), func(n float64) string { return "≈" + format(other, n) })
	})
}

func (d *dashboard) costFooter(v *snapshot, m currency, pct float64, prefix string) {
	saved := v.EstimatedSavingsUsd
	ratio := pct / 100
	if saved > 0 {
		ratio = saved / (saved + v.EstimatedCostUsd)
	}
	width := ratio
	if saved > 0 {
		width = max(.06, min(.94, ratio))
	}
	progress := tween(d.values, "costProgress", width, progressMotion)
	ui.Column().Style(s.Gap(8), s.FontSize(11), s.PaddingTop(6)).Children(func() {
		ui.Row().Style(s.Gap(2), s.Height(8), s.Radius(4), s.Padding(2), s.Background(white.Alpha(.16))).Children(func() {
			ui.Box().Style(s.Width(func() s.Length { return s.Percent(100 * float32(progress())) }), s.Height(4), s.Radius(2), s.Background(white.Alpha(.92)))
			if saved > 0 {
				ui.Box().Style(s.Grow(1), s.Height(4), s.Radius(0, 2, 2, 0), s.Background(white.Alpha(.36)))
			}
		})
		ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
			ui.Text(d.T("usageWbCacheSavedLabel")).Style(s.TextColor(white.Alpha(.8)))
			if saved > 0 {
				d.counter("saved", m.convert(saved), func(x float64) string { return prefix + m.amount(x) }).Style(s.FontWeight(s.Bold))
				d.counter("saved%", ratio*100, func(x float64) string { return prefix + fixed(x, 1) + "%" }).Style(s.FontSize(10), s.Radius(10), s.Padding(1, 6),
					s.Background(white.Alpha(.14)), s.BorderWidth(1), s.BorderColor(white.Alpha(.22)))
				kit.Spacer()
				ui.Text(d.T("usageWbCostShareLabel")).Style(s.TextColor(white.Alpha(.8)))
				d.counter("cost%", max(.1, (1-ratio)*100), func(x float64) string { return prefix + fixed(x, 1) + "%" }).Style(s.FontWeight(s.Semibold))
			} else {
				ui.Text("—")
				kit.Spacer()
				ui.Text(d.T("usageWbPricingCoverageShort")).Style(s.TextColor(white.Alpha(.8)))
				d.counter("costCoverage", pct, func(n float64) string { return d.T("usageWbPricingPartialCoverage", "pct", fixed(n, 0)) }).Style(s.FontWeight(s.Semibold))
			}
		})
	})
}
