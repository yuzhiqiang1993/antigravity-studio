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
			name += "  ≈ " + m.formatQuota(b.EstimatedCostUSD)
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
	rows        []model.QuotaWindowSampleEvidence
	indices     []int
	title, meta string
	money       currency
	lower       bool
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
	observed := m.sampleAmount(amount, items.lower)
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
	scope := accountLabel + " · " + usedLabel
	total := d.T("quotaValueSamplesSummaryObserved", "value", observed)
	label := items.title
	items.title = context + " · " + label
	ui.ButtonBase().Group().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3), s.PaddingTop(10), s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(s.Palette.Border.Alpha(.5)), s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer), hoverMotion,
		s.Hover(s.TextColor(s.Palette.Text)), s.Pressed(s.Scale(.99))).Label(label).Tooltip(scope + " · " + total).OnClick(func() { d.samples.Set(items) }).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Wrap(true), s.GapX(10), s.GapY(3)).Children(func() {
			ui.Text(scope)
			ui.Text(total).Style(s.SingleLine(true), s.FontWeight(s.Medium))
		})
		ui.Text(d.T("quotaValueSamplesToggleOpen")).Style(s.TextColor(s.Palette.Accent), s.FontWeight(s.Medium), s.SingleLine(true), s.NoShrink(true))
		kit.Icon("chevron-right", 14).Style(s.TextColor(s.Palette.Accent), s.GroupHover(s.X(2)), hoverMotion)
	})
}

func (d *dashboard) sampleDialog(items *sampleList, panel ui.Element) {
	kit.StyleDialogPanel(panel, items.title, 960, .86).Style(kit.DialogInset, s.Height(min(620, 186+len(items.rows)*92)), s.Gap(12))
	show := ui.NewSignal(false)
	kit.DialogHeading(kit.DialogSpec{Title: items.title, Subtitle: items.meta, Icon: "gauge", CloseLabel: d.T("commonClose"), OnClose: func() { d.samples.Set(nil) }, HeaderExtra: func() {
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
	}})
	ui.Column().Scrollbars(false).Style(s.Overflow(s.ScrollX), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.MinWidth(s.Fill), s.Width(650), s.Grow(1), s.MinHeight(0)).Children(func() {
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
	ui.Row().Style(kit.DialogActions).Children(func() {
		if items.lower {
			ui.Text(d.T("quotaValueSamplesLowerBound")).Style(muted, s.Grow(1), s.MinWidth(0), s.MaxLines(2)).TooltipTruncated()
		}
		kit.DialogOutlineButton(d.T("commonClose"), "", func() { d.samples.Set(nil) })
	})
}

func (d *dashboard) sampleRow(items *sampleList, i int, show *ui.Signal[bool]) {
	r := items.rows[i]
	account := func() string {
		mail := strings.TrimSpace(r.Email)
		if mail == "" {
			mail = d.T("quotaValueSamplesRemovedAccount")
		} else if d.Private || !show.Get() {
			mail = kit.MaskEmail(mail)
		}
		return "#" + strconv.Itoa(items.indices[i]) + "  " + mail
	}
	amount := func(usd float64, n int64, projected bool) {
		text := items.money.sampleAmount(usd, r.CostLowerBound && !projected)
		if projected {
			text = "≈ " + text
		}
		ui.Column().Style(s.Width(120), s.Gap(4)).Children(func() {
			cell(text, 120).Style(mono, s.FontWeight(s.Medium), s.When(projected, s.FontSize(15), s.FontWeight(s.Bold)))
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
