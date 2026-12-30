package usage

import (
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func tierName(p *kit.Page, key string) string {
	switch key {
	case model.PlanTierUltra20x:
		return p.T("accountsTierUltra20x")
	case model.PlanTierUltra5x:
		return p.T("accountsTierUltra5x")
	case model.PlanTierPro:
		return p.T("accountsTierPro")
	case model.PlanTierFree:
		return p.T("accountsTierFree")
	}
	return "—"
}

func (d *dashboard) familyName() string {
	if d.family.Peek() == 1 {
		return d.T("accountsWakeTargetClaude")
	}
	return d.T("accountsWakeTargetGemini")
}

func tiersFor(report *model.QuotaValueEstimateReport, index int) []model.QuotaTierValueEstimate {
	family := quotaFamilies[index]
	result := make([]model.QuotaTierValueEstimate, 0, len(model.AllPlanTiers))
	for _, key := range model.AllPlanTiers {
		item := model.QuotaTierValueEstimate{TierKey: key, FiveHourSupported: true}
		for _, f := range report.Families {
			if strings.EqualFold(f.Family, family) {
				for _, t := range f.Tiers {
					if t.TierKey == key {
						item = t
						break
					}
				}
				break
			}
		}
		result = append(result, item)
	}
	return result
}

func ready(w *model.QuotaWindowValueEstimate) bool {
	return w != nil && (w.Status == "ready" || w.Status == "low_sample")
}

// 仅用于选出默认展示的档位，金额和份数都以服务端实测结果为准。
func tierScore(t model.QuotaTierValueEstimate) int {
	score := min(t.AccountCount, 20) * 5
	switch t.TierKey {
	case model.PlanTierPro:
		score += 4
	case model.PlanTierUltra5x:
		score += 3
	case model.PlanTierUltra20x:
		score += 2
	default:
		score++
	}
	for i, w := range []*model.QuotaWindowValueEstimate{t.FiveHour.Local, t.Weekly.Local} {
		if w == nil || i == 0 && !t.FiveHourSupported {
			continue
		}
		score += 10 * w.SampleWindowCount
		switch w.Status {
		case "ready":
			score += 10000
		case "low_sample":
			score += 1000
		}
	}
	for _, a := range t.Accounts {
		if a.CurrentFiveHour != nil && a.CurrentFiveHour.ObservedTokens > 0 || a.CurrentWeekly != nil && a.CurrentWeekly.ObservedTokens > 0 {
			score += 50
		}
	}
	return score
}

func hasOwnedTier(tiers []model.QuotaTierValueEstimate) bool {
	return slices.ContainsFunc(tiers, func(t model.QuotaTierValueEstimate) bool { return t.AccountCount > 0 })
}

func pickTier(tiers []model.QuotaTierValueEstimate, selected string) *model.QuotaTierValueEstimate {
	hasAccounts := hasOwnedTier(tiers)
	var chosen *model.QuotaTierValueEstimate
	best := -1
	for i := range tiers {
		t := &tiers[i]
		if t.TierKey == selected {
			return t
		}
		if hasAccounts && t.AccountCount == 0 {
			continue
		}
		if score := tierScore(*t); score > best {
			chosen, best = t, score
		}
	}
	return chosen
}

var quotaFamilies = [...]string{"gemini", "claude"}

// QuotaEntry 在账号页展示当前池的本地估值，返回与点击入口一致的目标档位。
func QuotaEntry(p *kit.Page, report *model.QuotaValueEstimateReport, family int, preferredTier string) string {
	if family != 1 {
		family = 0
	}
	key, parts := entrySummary(p, report, family, preferredTier, defaultCurrency(p.Lang))
	quotaPill(p, p.T("quotaValueEntryLabel"), key, parts, func() { p.OpenQuotaValue(quotaFamilies[family], key) })
	return key
}

func entrySummary(p *kit.Page, report *model.QuotaValueEstimateReport, family int, preferred string, choice int) (string, []string) {
	if report == nil || !slices.ContainsFunc(report.Families, func(f model.QuotaValueFamilyReport) bool { return strings.EqualFold(f.Family, quotaFamilies[family]) }) {
		if preferred == "" {
			preferred = model.PlanTierPro
		}
		return preferred, nil
	}
	tiers := tiersFor(report, family)
	t := pickTier(tiers, preferred)
	if preferred != "" && t.AccountCount == 0 {
		t = pickTier(tiers, "")
	}
	m := newMoney(report.CNYRate, choice)
	var parts []string
	for i, w := range []*model.QuotaWindowValueEstimate{t.FiveHour.Local, t.Weekly.Local} {
		if !ready(w) || i == 0 && !t.FiveHourSupported {
			continue
		}
		label := p.T([...]string{"quotaValueEntryFiveHourShort", "quotaValueEntryWeeklyShort"}[i])
		parts = append(parts, label+" ≈"+m.formatQuota(w.EstimatedCostUSD))
	}
	return t.TierKey, parts
}

func (d *dashboard) quotaEntry() {
	ui.Dynamic(func() {
		if d.tab.Get() != 0 {
			return
		}
		report, family, choice := d.report.Get(), d.family.Get(), d.currency.Get()
		key, parts := entrySummary(d.Page, report, family, "", choice)
		if len(parts) == 0 {
			if other, values := entrySummary(d.Page, report, 1-family, "", choice); len(values) > 0 {
				family, key, parts = 1-family, other, values
			}
		}
		quotaPill(d.Page, d.T("quotaValueEntryViewAction"), key, parts, func() {
			d.family.Set(family)
			d.tier.Set(key)
			d.tab.Set(1)
		})
	})
}

func quotaPill(p *kit.Page, title, key string, parts []string, onClick func()) {
	c := kit.Colors()
	a, b := c.Container.Mix(c.Surface, .22), c.Container.Mix(c.Lowest, .64)
	if ui.Current().Theme().Dark {
		a, b = c.Container.Mix(c.Card, .44), c.Container.Mix(c.Card, .74)
	}
	contentWidth := func() float32 {
		if p.ContentWidth != nil {
			if w := p.ContentWidth(); w > 0 {
				return w
			}
		}
		return ui.Current().Size().Get().Width
	}
	hasParts := len(parts) > 0
	// 内容区较紧凑时优先保留估值数字、隐藏重复标题，避免把账号页页头顶成两行；完整说明始终在 Tooltip 可见。
	showTitle := func() bool { return !hasParts || contentWidth() >= 1120 }
	showDetail := func() bool { return contentWidth() >= 680 }
	showSecond := func() bool { return contentWidth() >= 960 }
	tip := title
	if hasParts {
		tip = title + " · " + tierName(p, key) + " " + strings.Join(parts, " · ") + "\n" + p.T("quotaValueEntryTooltip")
	} else {
		tip = title + "\n" + p.T("quotaValueEntryTooltip")
	}
	action(title, onClick).Group().Tooltip(tip).Style(s.Height(34),
		s.Gap(6), s.Radius(10), s.Padding(0, 10), s.FontSize(12), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(.3)),
		ui.GradientFill(ui.LinearGradient{Angle: 135, From: a, To: b}), cardShadow, s.Pressed(s.Scale(.98))).Children(func() {
		kit.Icon("gauge", 14)
		ui.Text(title).Style(s.SingleLine(true)).Hidden(func() bool { return !showTitle() })
		ui.Row().Style(s.Gap(5), s.FontSize(11.5), s.FontWeight(s.Medium)).Hidden(func() bool { return !showDetail() }).Children(func() {
			ui.Box().Style(s.Width(1), s.Height(14), s.Background(s.Palette.Accent.Alpha(.25))).Hidden(func() bool { return !showTitle() })
			if !hasParts {
				ui.Text(p.T("quotaValueEntryWindowHint")).Style(s.SingleLine(true))
				return
			}
			ui.Text(tierName(p, key)).Style(s.FontWeight(s.Semibold))
			ui.Text(parts[0]).Style(mono, s.SingleLine(true))
			if len(parts) > 1 {
				ui.Text("· "+parts[1]).Style(mono, s.SingleLine(true)).Hidden(func() bool { return !showSecond() })
			}
		})
		kit.Icon("chevron-right", 13).Style(s.Opacity(.75), s.GroupHover(s.X(2), s.Opacity(1)), hoverMotion)
	})
}

func (d *dashboard) quotaControls() {
	pools := kit.Segmented(d.family, "Gemini", "Claude")
	pools.Choice(0).Style(beforeIcon).Children(func() { dot(s.LightDark(s.Hex("#4285f4"), s.Hex("#818cf8")), 6) })
	pools.Choice(1).Style(beforeIcon).Children(func() { dot(s.LightDark(s.Hex("#d97757"), s.Hex("#fb923c")), 6) })
	pools.Label(d.T("quotaValuePoolAriaLabel")).OnChange(func() { d.tier.Set("") })
	ui.Dynamic(func() {
		report := d.report.Get()
		if report == nil {
			return
		}
		tiers := tiersFor(report, d.family.Get())
		var keys []string
		for i := len(tiers) - 1; i >= 0; i-- {
			t := tiers[i]
			if t.AccountCount == 0 {
				continue
			}
			keys = append(keys, t.TierKey)
		}
		if len(keys) > 0 {
			// 切档只更新选中项和文案，保留键盘焦点及正在移动的底板。
			selected := ui.NewSignal(-1)
			ui.Watch(d.tier.Get, func(key, _ string) {
				selected.Set(slices.Index(keys, pickTier(tiers, key).TierKey))
			})
			ui.Box().Style(s.Width(1), s.Height(16), s.Background(s.Palette.Border.Alpha(.75)))
			owned := kit.Segmented(selected, make([]string, len(keys))...)
			owned.Style(s.Background(s.Transparent), s.BorderWidth(0), s.Padding(2), s.Wrap(true))
			for i, key := range keys {
				name := tierName(d.Page, key)
				label := func() string {
					if selected.Get() == i {
						return d.T("quotaValueOwnedTierActive", "tier", name)
					}
					return name
				}
				owned.Choice(i).Label(label).Style(s.Padding(3, 10), s.Gap(0), s.Checked(s.TextColor(tierColor(key)))).
					Children(func() { ui.Text(label).Style(s.SingleLine(true)) })
			}
			owned.Label(d.T("quotaValueOwnedTiersAriaLabel")).OnChange(func() { d.tier.Set(keys[selected.Peek()]) })
		}
	})
}

func (d *dashboard) quota(report *model.QuotaValueEstimateReport) {
	tiers := tiersFor(report, d.family.Get())
	selected := pickTier(tiers, d.tier.Get())
	m := newMoney(report.CNYRate, d.currency.Get())
	if selected == nil {
		return
	}
	hero(.92).Style(s.Padding(16, 20), s.Gap(14)).Children(func() {
		ui.Row().Style(s.Gap(10), s.PaddingBottom(12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(white.Alpha(.14))).Children(func() {
			heading := d.T("quotaValueHeroTitleGeneric")
			if hasOwnedTier(tiers) {
				heading = d.T("quotaValueHeroTitleWithTier", "tier", tierName(d.Page, selected.TierKey))
			}
			ui.Text(heading).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.SingleLine(true)).Tooltip(heading)
			ui.Text(d.T("quotaValueHeroSubtitle", "family", d.familyName())).Style(s.TextColor(white.Alpha(.75)), s.SingleLine(true))
			kit.Spacer()
			d.currencySwitch()
		})
		ui.Box().Style(s.GapX(24), s.GapY(16), s.Columns(func() s.TrackList {
			if ui.Current().Size().Get().Width < 768 {
				return s.Tracks(s.Fr(1))
			}
			return s.Tracks(s.Fr(1), s.Fixed(1), s.Fr(1))
		})).Children(func() {
			for i, w := range []*model.QuotaWindowValueEstimate{selected.FiveHour.Local, selected.Weekly.Local} {
				if i == 1 {
					ui.Box().Style(s.Background(white.Alpha(.16)), s.Dynamic(func() s.Attr {
						if ui.Current().Size().Get().Width < 768 {
							return s.Height(1)
						}
						return s.Width(1)
					}))
				}
				ui.Column().Style(s.MinWidth(0), s.Gap(9), s.Justify(s.SpaceBetween)).Children(func() { d.localWindow(*selected, w, i == 1, m) })
			}
		})
	})
	if selected.FiveHourSupported && ready(selected.FiveHour.Local) || ready(selected.Weekly.Local) {
		ui.Row().Style(s.Gap(12), s.Wrap(true), s.Align(s.Stretch)).Children(func() {
			for i, w := range []*model.QuotaWindowValueEstimate{selected.FiveHour.Local, selected.Weekly.Local} {
				d.breakdownCard(*selected, w, i == 1, m)
			}
		})
	}
	d.benchmarks(tiers, selected.TierKey, report.CommunityMeta, m)
	d.quotaFooter(report.CommunityMeta)
}

func (d *dashboard) cycles(w *model.QuotaWindowValueEstimate) string {
	if w.IncludesLiveWindow && w.SampleWindowCount <= 1 {
		return d.T("quotaValueCycleLiveOnly")
	}
	key := "quotaValueCyclesCount"
	if w.IncludesLiveWindow {
		key = "quotaValueCyclesCountWithLive"
	}
	return d.T(key, "count", strconv.Itoa(w.SampleWindowCount))
}

func (d *dashboard) windowTitle(weekly bool) string {
	if weekly {
		return d.T("quotaValueWindowWeeklyFull")
	}
	return d.T("quotaValueWindowFiveHourFull")
}

func (d *dashboard) localWindow(t model.QuotaTierValueEstimate, w *model.QuotaWindowValueEstimate, weekly bool, m currency) {
	supported := weekly || t.FiveHourSupported
	show := supported && ready(w)
	key := d.windowTitle(weekly)
	wrap(func() {
		ui.Text(key).Style(s.FontWeight(s.Semibold), s.TextColor(white.Alpha(.9)))
		if !supported {
			kit.Spacer()
			ui.Text(d.T("quotaValueWeeklyOnlyShort")).Style(s.TextColor(white.Alpha(.65)))
		} else if show {
			d.confidenceLabel(w)
			kit.Spacer()
			ui.Text(d.cycles(w)).Style(s.TextColor(white.Alpha(.75))).Tooltip(d.T("quotaValueCyclesHint"))
		}
	})
	ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.Wrap(true)).Children(func() {
		if !show {
			ui.Text("—").Style(mono, s.FontSize(32), s.TextColor(white.Alpha(.45)), s.FontWeight(s.Bold))
		} else {
			ui.Row().Style(s.Gap(2), s.Align(s.Baseline)).Tooltip(d.T("quotaValueAmountHint")).Children(func() {
				ui.Text("≈").Style(mono, s.FontSize(22), s.TextColor(white.Alpha(.65)))
				d.counter(key+"amount", m.convert(w.EstimatedCostUSD), m.quotaAmount).Style(s.FontSize(34), s.LetterSpacing(-.85), s.FontWeight(s.Bold))
			})
		}
		// 只展示同一时段的双窗口扣减比，不能拿两个窗口的金额相除。
		if n := t.FiveHourUnitsPerWeek; weekly && t.FiveHourSupported && n > 0 && !math.IsInf(n, 0) {
			ratio := tween(d.values, "weeklyRatio", n, counterMotion)
			ui.Text(func() string {
				return d.T("quotaValueWeeklyFiveHourMultiple", "count", decimal(ratio(), 1))
			}).Focusable().Style(s.FontSize(12), s.FontFeatures("tnum"), s.SingleLine(true), s.Padding(5, 11), s.Radius(14),
				s.Background(white.Alpha(.16)), s.BorderWidth(1), s.BorderColor(white.Alpha(.28)), s.FontWeight(s.Semibold),
				s.TextColor(white)).Tooltip(d.T("quotaValueWeeklyFiveHourRatioTooltip", "pct", decimal(100/n, 1)))
		}
	})
	if !show {
		if !supported {
			ui.Text(d.T("quotaValueWeeklyOnlyDesc")).Style(s.TextColor(white.Alpha(.8)))
		} else {
			d.pendingWindow(t.Accounts, weekly, m)
		}
		return
	}
	wrap(func() {
		d.counter(key+"tokens", w.EstimatedTotalTokens, func(n float64) string { return d.tokens(int64(math.Round(n))) + " " + d.T("quotaValueTokenUnit") }).Style(s.TextColor(white.Alpha(.85))).Tooltip(d.count(int64(math.Round(w.EstimatedTotalTokens))))
		ui.Text("·").Style(s.TextColor(white.Alpha(.45)))
		d.alternate(key+"alt", m, w.EstimatedCostUSD, currency.quotaAmount)
		if w.CostLowerBound {
			label, hint := d.estimateWarning(w)
			ui.Text(label).Style(s.TextColor(s.Hex("#fde68a"))).Tooltip(hint)
		}
	})
	d.referenceRange(w, m)
}

type activity struct {
	count   int
	cost    float64
	tokens  int64
	pending *model.QuotaEstimateProgress
}

// 金额和 Token 可汇总，进度与门槛必须来自同一个账号。
func liveActivity(accounts []model.QuotaAccountWindowSample, weekly bool) activity {
	var result activity
	var unmatched *model.QuotaEstimateProgress
	best := -1.
	for _, acc := range accounts {
		live := acc.CurrentFiveHour
		if weekly {
			live = acc.CurrentWeekly
		}
		if live == nil {
			continue
		}
		if live.ObservedTokens <= 0 {
			if live.ConsumedPercent > 0 && unmatched == nil {
				unmatched = live.Pending
			}
			continue
		}
		result.count++
		result.cost += live.ObservedCostUSD
		result.tokens += live.ObservedTokens
		if p := live.Pending; p != nil {
			progress := 0.
			if p.RequiredPercent > 0 {
				progress = p.Percent / p.RequiredPercent
			}
			if progress > best {
				best, result.pending = progress, p
			}
		}
	}
	if result.count == 0 {
		result.pending = unmatched
	}
	return result
}

func (d *dashboard) pendingHint(p *model.QuotaEstimateProgress) string {
	if p == nil {
		return ""
	}
	pct := decimal(p.Percent, 2)
	if p.Percent > 0 && p.Percent < .01 {
		pct = "<0.01"
	} else if p.Percent < p.RequiredPercent && math.Round(p.Percent*100)/100 >= p.RequiredPercent {
		pct = decimal(max(0, p.RequiredPercent-.01), 2)
	}
	key := ""
	switch p.Reason {
	case "matched_usage":
		key = "quotaValueMatchedUsage"
	case "window_usage":
		key = "quotaValueWindowUsage"
	case "pricing_coverage":
		key = "quotaValuePricingProgress"
	case "zero_cost":
		return d.T("quotaValueZeroCost")
	case "quota_change":
		return d.T("quotaValueWaitingForChange")
	case "no_matching_logs":
		return d.T("quotaValueNoMatchingLogs")
	case "incomplete_usage":
		return d.T("quotaValueIncompleteInterval")
	case "shared_quota_pool":
		return d.T("quotaValueSharedPoolExcluded")
	default:
		return ""
	}
	return d.T(key, "pct", pct, "required", decimal(p.RequiredPercent, 2))
}

func (d *dashboard) pendingWindow(accounts []model.QuotaAccountWindowSample, weekly bool, m currency) {
	a := liveActivity(accounts, weekly)
	hint := d.pendingHint(a.pending)
	if a.count == 0 {
		if hint == "" {
			hint = d.T("quotaValueLocalEmptyHint")
		}
		ui.Text(hint).Style(s.TextColor(white.Alpha(.75)))
		return
	}
	amount := d.tokens(a.tokens) + " " + d.T("quotaValueTokenUnit")
	if a.cost > 0 {
		amount = "≈ " + m.formatQuota(a.cost)
	}
	text := d.T("quotaValueLocalRecordedSingle", "value", amount)
	if a.count > 1 {
		text = d.T("quotaValueLocalRecordedMulti", "value", amount, "count", strconv.Itoa(a.count))
		if hint != "" {
			hint = d.T("quotaValueOneAccountProgress", "detail", hint)
		}
	}
	if hint == "" {
		text = d.T("quotaValueLocalPendingFallback", "recorded", text)
	}
	ui.Text(text).Style(s.TextColor(white.Alpha(.85)))
	if hint != "" {
		ui.Text(hint).Style(s.TextColor(white.Alpha(.75)))
	}
}
