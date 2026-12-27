package usage

import (
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var reasoningKeys = map[string]string{
	"x_high": "quotaValueReasoningXHigh", "max": "quotaValueReasoningMax", "high": "quotaValueReasoningHigh",
	"medium": "quotaValueReasoningMedium", "low": "quotaValueReasoningLow", "adaptive": "quotaValueReasoningAdaptive",
	"thinking": "quotaValueReasoningThinking", "off": "quotaValueReasoningOff",
}

func (d *dashboard) mix(models []model.QuotaValueModelShare, m currency) (string, string) {
	var labels, details []string
	for i, b := range models {
		name := d.modelName(b.DisplayName, b.ModelID)
		if key := reasoningKeys[model.NormalizeQuotaReasoningLevel(b.ReasoningLevel)]; key != "" {
			name += " · " + d.T(key)
		}
		name += "  " + modelPercent(b.ShareRatio)
		if i < 3 {
			labels = append(labels, name)
		}
		if b.EstimatedCostUSD > 0 {
			name += "  ≈ " + m.format(b.EstimatedCostUSD)
		}
		if b.EstimatedTokens > 0 {
			name += "  " + d.tokens(int64(math.Round(b.EstimatedTokens))) + " " + d.T("quotaValueTokenUnit")
		}
		details = append(details, name)
	}
	if len(models) > 3 {
		labels = append(labels, "+"+strconv.Itoa(len(models)-3))
	}
	return strings.Join(labels, "    "), strings.Join(details, "\n")
}

type sampleList struct {
	rows                 []model.QuotaWindowSampleEvidence
	indices              []int
	title, meta, summary string
	money                currency
	lower                bool
}

func maskedEmail(email string) string {
	local, domain, ok := strings.Cut(strings.TrimSpace(email), "@")
	if !ok || local == "" || domain == "" || strings.Contains(domain, "@") {
		return "***"
	}
	name := []rune(local)
	masked := string(name[0]) + "***"
	if len(name) >= 3 {
		masked += string(name[len(name)-1])
	}
	return masked + "@" + string([]rune(domain)[0]) + "***"
}

func (d *dashboard) sampleButton(rows []model.QuotaWindowSampleEvidence, weekly bool, m currency, context string) {
	items := &sampleList{rows: rows, money: m, title: d.T("quotaValueSamplesTitleFiveHour")}
	if weekly {
		items.title = d.T("quotaValueSamplesTitleWeekly")
	}
	accounts := make(map[string]int)
	var amount float64
	var tokens int64
	low, high := 100., 0.
	var ratios []string
	for i, r := range rows {
		key := "id:" + r.AccountID
		if r.AccountID == "" {
			key = "email:" + strings.ToLower(strings.TrimSpace(r.Email))
			if key == "email:" {
				key = "#" + strconv.Itoa(i)
			}
		}
		if accounts[key] == 0 {
			accounts[key] = len(accounts) + 1
		}
		items.indices = append(items.indices, accounts[key])
		amount += r.ObservedCostUSD
		tokens += r.ObservedTokens
		items.lower = items.lower || r.CostLowerBound
		pct := min(100, max(0, r.ConsumedPercent))
		low, high = min(low, pct), max(high, pct)
		if len(rows) <= 3 {
			ratios = append(ratios, decimal(pct, 2)+"%")
		}
	}
	accountsN, samplesN := strconv.Itoa(len(accounts)), strconv.Itoa(len(rows))
	items.meta = d.T("quotaValueSamplesMeta", "accounts", accountsN, "samples", samplesN)
	if len(accounts) == 1 {
		items.meta = d.T("quotaValueSamplesMetaOneAccount", "samples", samplesN)
	}
	if len(rows) == 1 {
		items.meta = d.T("quotaValueSamplesMetaOneSample")
	}
	used := strings.Join(ratios, " / ")
	if len(rows) > 3 {
		used = decimal(low, 2) + "%–" + decimal(high, 2) + "%"
	}
	prefix := "≈ "
	if items.lower {
		prefix = "≥ "
	}
	observed := prefix + m.format(amount)
	if amount == 0 {
		observed = d.tokens(tokens) + " " + d.T("quotaValueTokenUnit")
	}
	accountLabel := d.T("quotaValueSamplesAccountCount", "count", accountsN)
	if len(accounts) == 1 {
		accountLabel = d.T("quotaValueSamplesAccountCountOne")
	}
	usedLabel := d.T("quotaValueSamplesSummaryUsedMulti", "list", used)
	if len(rows) == 1 {
		usedLabel = d.T("quotaValueSamplesSummaryUsedSingle", "pct", decimal(low, 2))
	}
	if len(rows) > 3 {
		usedLabel += " · " + d.T("quotaValueSamplesSummarySampleCount", "count", samplesN)
	}
	items.summary = accountLabel + " · " + usedLabel + " · " + d.T("quotaValueSamplesSummaryObserved", "value", observed)
	label := items.title
	items.title = context + " · " + label
	ui.ButtonBase().Group().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3), s.PaddingTop(10), s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(s.Palette.Border.Alpha(.5)), s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer), hoverMotion,
		s.Hover(s.TextColor(s.Palette.Text)), s.Pressed(s.Scale(.99))).Label(label).Tooltip(items.summary).OnClick(func() { d.samples.Set(items) }).Children(func() {
		ui.Text(items.summary).Style(s.Grow(1), s.SingleLine(true))
		ui.Text(d.T("quotaValueSamplesToggleOpen")).Style(s.TextColor(s.Palette.Accent), s.FontWeight(s.Medium))
		kit.Icon("chevron-right", 14).Style(s.TextColor(s.Palette.Accent), s.GroupHover(s.X(2)), hoverMotion)
	})
}

func (d *dashboard) sampleDialog(items *sampleList, panel ui.Element) {
	panel.Label(items.title).Style(kit.DialogMotion(), s.Width(960), s.MaxWidth(s.Percent(96)), s.Height(min(620, 148+len(items.rows)*92)), s.MaxHeight(s.Percent(86)),
		s.Padding(24), s.Radius(24), s.Gap(16), s.FontSize(13))
	show := ui.NewSignal(false)
	wrap(func() {
		ui.Column().Style(s.Grow(1), s.Basis(172), s.Gap(4)).Children(func() { kit.Heading(items.title); kit.Muted(items.meta) })
		if d.Private {
			kit.Muted(d.T("quotaValueSamplesPrivacyLockedTooltip"))
		} else {
			ui.Dynamic(func() {
				reveal := show.Get()
				label := d.T("quotaValueSamplesShowEmail")
				if reveal {
					label = d.T("quotaValueSamplesHideEmail")
				}
				action(label, func() { show.Set(!reveal) }).Style(s.FontSize(13), s.Height(32), s.TextColor(s.Palette.TextMuted)).Children(func() {
					if reveal {
						kit.Icon("eye-off", 15)
					} else {
						kit.Icon("eye", 15)
					}
					ui.Text(label)
				})
			})
		}
		kit.IconButton("x", d.T("commonClose"), func() { d.samples.Set(nil) })
	})
	ui.Column().Scrollbars(false).Style(s.Overflow(s.ScrollX), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.MinWidth(s.Fill), s.Width(780), s.Grow(1)).Children(func() {
			ui.Row().Style(s.Gap(12), s.Padding(0, 12, 10, 0), s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(s.Palette.Border.Alpha(.7))).Children(func() {
				ui.Text(d.T("quotaValueSamplesAccount")).Style(s.Grow(1), s.SingleLine(true))
				ui.Text(d.T("quotaValueSamplesModels")).Style(s.Grow(1), s.SingleLine(true))
				cell(d.T("quotaValueSamplesRatio"), 92)
				cell(d.T("quotaValueSamplesObserved"), 120)
				cell(d.T("quotaValueSamplesProjected"), 120)
			})
			ids := make([]int, len(items.rows))
			for i := range ids {
				ids[i] = i
			}
			ui.List(ids, func(i int) int { return i }, func(i int, _ ui.ListRow) { d.sampleRow(items, i, show) }).EstimatedRowHeight(92).Label(items.title).Style(s.Grow(1)).Scrollbars(false)
		})
	})
	if items.lower {
		kit.Muted(d.T("quotaValueSamplesLowerBound"))
	}
}

func (m currency) sampleAmount(usd float64, lower bool) string {
	value := m.convert(usd)
	whole := int64(math.Round(value * 100))
	text := number(whole/100) + "." + strconv.FormatInt(100+whole%100, 10)[1:]
	if value > 0 && value < .01 {
		text = decimal(value, 4)
	}
	if lower {
		return "≥ " + m.symbol() + text
	}
	return m.symbol() + text
}

func (d *dashboard) sampleRow(items *sampleList, i int, show *ui.Signal[bool]) {
	r := items.rows[i]
	account := func() string {
		mail := strings.TrimSpace(r.Email)
		if mail == "" {
			mail = d.T("quotaValueSamplesRemovedAccount")
		} else if d.Private || !show.Get() {
			mail = maskedEmail(mail)
		}
		return "#" + strconv.Itoa(items.indices[i]) + "  " + mail
	}
	amount := func(usd float64, n int64, projected bool) {
		ui.Column().Style(s.Width(120), s.Gap(4)).Children(func() {
			cell(items.money.sampleAmount(usd, r.CostLowerBound), 120).Style(mono, s.FontWeight(s.Medium), s.When(projected, s.FontSize(15), s.FontWeight(s.Bold)))
			cell(d.tokens(n)+" "+d.T("quotaValueTokenUnit"), 120).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Tooltip(number(n))
		})
	}
	ui.Row().Style(s.Gap(12), s.Padding(16, 12, 16, 0), s.Align(s.Start)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Text(account).Style(s.SingleLine(true), s.FontWeight(s.Medium)).Tooltip(account)
			meta := d.T("usageFilterCallCount", "count", strconv.Itoa(r.RequestCount), "rawCount", strconv.Itoa(r.RequestCount))
			if date := stamp(r.ObservedAtMs); date != "" {
				meta = date + " · " + meta
			}
			kit.Muted(meta)
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			if len(r.Models) == 0 {
				kit.Muted("—")
			}
			for j, part := range r.Models {
				_, tip := d.mix([]model.QuotaValueModelShare{part}, items.money)
				ui.Column().Tooltip(tip).Children(func() { d.modelShare("", part, j, false) })
			}
		})
		pct := min(100, max(0, r.ConsumedPercent))
		ui.Column().Style(s.Width(92), s.Gap(8)).Children(func() {
			cell(decimal(pct, 2)+"%", 92).Style(mono, s.FontWeight(s.Semibold))
			row(func() { fillBar(func() float64 { return pct / 100 }, s.Palette.Accent) })
		})
		amount(r.ObservedCostUSD, r.ObservedTokens, false)
		amount(r.ProjectedFullCostUSD, int64(math.Round(r.ProjectedFullTokens)), true)
	})
	rule()
}
