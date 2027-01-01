package accounts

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

func poolFamily(summary *model.ComposerHUDPoolQuota, tab int) *model.ComposerHUDPoolFamily {
	if summary != nil {
		for i := range summary.Families {
			if summary.Families[i].Family == []string{gemini, claude}[tab] {
				return &summary.Families[i]
			}
		}
	}
	return nil
}

func (v *page) poolLabel(summary *model.ComposerHUDPoolQuota, tab int) string {
	family := poolFamily(summary, tab)
	if family == nil {
		return v.T("accountsPoolQuotaOverview")
	}
	var values []string
	for i, w := range []*model.ComposerHUDPoolWindow{family.FiveHour, family.Weekly} {
		if w == nil || w.Capacity <= 0 {
			continue
		}
		key := []string{"accountsPoolQuotaFiveHourLabel", "accountsPoolQuotaWeeklyLabel"}[i]
		values = append(values, v.T(key)+" "+quotaPercent(w.Remaining/w.Capacity))
	}
	if len(values) == 0 {
		return v.T("accountsPoolQuotaOverview")
	}
	return strings.Join(values, "   ")
}

func capacity(value float64) string {
	return strconv.FormatFloat(math.Round(value*100)/100, 'f', -1, 64) + "%"
}

// 触发器的数字是以 Pro 为单位的累加净余量，色阶、进度和提示用真实容量占比。
func remainingCapacity(w *model.ComposerHUDPoolWindow) string {
	switch {
	case w == nil || w.Capacity <= 0:
		return "--"
	case !(w.Remaining > 0):
		return "0%"
	case w.Remaining >= w.Capacity:
		return capacity(w.Capacity)
	case w.Remaining < 1:
		return capacity(min(w.Capacity, max(.01, w.Remaining)))
	default:
		return capacity(min(math.Round(w.Remaining), max(1, math.Floor(w.Capacity-1e-9))))
	}
}

func (v *page) poolSummary(trigger ui.Element, open *ui.Signal[bool]) {
	ui.Popover(trigger, open, func(panel ui.Element) {
		panel.Scrollbars(false).Label(v.T("accountsPoolQuotaOverview")).Style(menuPanel, kit.PopoverMotion(), s.Width(384), s.Padding(14), s.Gap(12))
		tab := ui.NewSignal(v.tab.Peek())
		effective := ui.NewMemo(func() int {
			if d := v.data.Get(); d != nil && tab.Get() == 1 && poolFamily(d.pool, 1) == nil && poolFamily(d.pool, 0) != nil {
				return 0
			}
			return tab.Get()
		})
		ui.Dynamic(func() {
			if snap := v.data.Get(); snap != nil {
				v.poolHeading(snap, tab, effective.Peek(), v.poolState().enabled)
			}
		})
		ui.Column().Style(s.Gap(12), s.NoShrink(true), kit.TabMotion(effective.Get)).Children(func() {
			ui.Dynamic(func() {
				snap, index := v.data.Get(), effective.Get()
				if snap == nil {
					return
				}
				enabled := v.poolState().enabled
				if !enabled {
					ui.Text(v.T("accountsPoolQuotaPausedBanner")).Style(noticeStyle, s.FontSize(11), s.Padding(6, 10))
				}
				family := poolFamily(snap.pool, index)
				if family == nil {
					kit.Muted(v.T("accountsPoolNoQuotaSnapshot"))
					return
				}
				members := make([]*entry, 0, family.Members)
				for _, e := range snap.accounts {
					if e.inPool && (e.quota == nil || !e.quota.IsError) && (index == 0 || e.hasClaude) {
						members = append(members, e)
					}
				}
				v.poolBreakdown(family, members)
				for i, w := range []*model.ComposerHUDPoolWindow{family.FiveHour, family.Weekly} {
					threshold := []int{snap.pool.FiveHourThreshold, snap.pool.WeeklyThreshold}[i]
					if threshold == 0 {
						threshold = snap.pool.Threshold
					}
					v.poolWindow(i, w, threshold)
				}
				v.poolForecastCard(index)
				v.poolMembers(members, index, open)
			})
		})
		v.poolFooter(open, effective)
	}, ui.Placement{Align: s.End, Offset: 8})
}

func (v *page) poolHeading(d *snapshot, tab *ui.Signal[int], index int, enabled bool) {
	ui.Row().Style(line, s.Wrap(true)).Children(func() {
		ui.Text(v.T("accountsPoolQuotaOverview")).Style(s.FontSize(13), s.FontWeight(s.Bold))
		if poolFamily(d.pool, 0) != nil && poolFamily(d.pool, 1) != nil {
			bar := kit.Segmented(tab, "Gemini", "Claude")
			bar.Style(s.Height(26), s.Radius(6), s.Padding(2))
			for i, color := range []s.Color{proAccent, claudeBrand} {
				bar.Choice(i).Style(s.MinHeight(20), s.Height(20), s.Padding(0, 6), s.FontSize(11), s.Checked(s.TextColor(color)))
			}
		} else {
			ui.Row().Style(chipStyle, s.Height(22), s.Gap(4)).Children(func() {
				dot(6, []s.Color{proAccent, claudeBrand}[index])
				ui.Text([]string{"Gemini", "Claude"}[index])
			})
		}
		kit.Spacer()
		kit.Icon("circle-question-mark", 13).Label(v.T("accountsPoolQuotaKnownOnly")).Tooltip(v.T("accountsPoolQuotaKnownOnly"))
		key := "accountsPoolQuotaStatusPaused"
		if enabled {
			key = "accountsPoolQuotaStatusActive"
		}
		ui.Text(v.T(key)).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.Padding(2, 6), s.Radius(10), s.Background(s.Palette.Border.Alpha(.45)), s.When(enabled, s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.14))))
	})
}

var poolTiers = []string{"accountsTierUltra20x", "accountsTierUltra5x", "accountsTierEnterprise", "accountsTierPro", "accountsTierFree", ""}

func (v *page) poolBreakdown(family *model.ComposerHUDPoolFamily, members []*entry) {
	counts := map[string]int{}
	for _, e := range members {
		counts[e.tierLabel]++
	}
	var parts []string
	for _, key := range poolTiers {
		if key != "" && counts[key] > 0 {
			parts = append(parts, v.T("accountsPoolQuotaTierCountItem", "count", strconv.Itoa(counts[key]), "tier", v.T(key)))
		}
	}
	label := strings.Join(parts, v.T("accountsListSeparator"))
	if label == "" {
		label = v.T("accountsPoolQuotaSampleCount", "count", strconv.Itoa(family.Members))
	}
	if counts[""] > 0 {
		label += v.T("accountsPoolQuotaUnsyncedCount", "count", strconv.Itoa(counts[""]))
	}
	key, color := "accountsPoolQuotaSchedulableCount", good
	if family.Available == 0 {
		color = bad
	} else if family.Available < family.Members {
		color = warn
		if family.Available == 1 {
			key = "accountsPoolQuotaSchedulableSingle"
		}
	}
	ui.Row().Style(line, s.Padding(8, 10), s.Radius(8), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.62) }), s.FontSize(11)).Children(func() {
		ui.Text(label).Style(stretch, s.SingleLine(true)).Tooltip(label)
		ui.Text(v.T(key, "ready", strconv.Itoa(family.Available), "total", strconv.Itoa(family.Members))).Style(s.MaxWidth(s.Percent(64)), s.FontWeight(s.Semibold), s.TextColor(color))
	})
}

func (v *page) poolWindow(index int, w *model.ComposerHUDPoolWindow, threshold int) {
	label := v.T([]string{"accountsPoolQuotaFiveHourEffectiveLabel", "accountsPoolQuotaWeeklyFullLabel"}[index])
	ui.Column().Style(s.Gap(6)).Children(func() {
		if w == nil || w.Capacity <= 0 {
			ui.Row().Style(line).Children(func() { ui.Text(label).Style(stretch); kit.Muted("--") })
			if index == 0 {
				kit.Muted(v.T("accountsPoolQuotaFreeOnlyFiveHourHint"))
			}
			return
		}
		ratio := w.Remaining / w.Capacity
		color := quotaColor(ratio)
		ui.Row().Style(line, s.Gap(4)).Children(func() {
			ui.Text(label).Style(stretch, s.FontWeight(s.Medium), s.SingleLine(true))
			ui.Text(quotaPercent(ratio)).Style(s.FontSize(11), s.Font("monospace"), s.TextColor(s.Palette.TextMuted))
			ui.Text(remainingCapacity(w)).Style(s.FontSize(14), s.Font("monospace"), s.FontWeight(s.Bold), s.TextColor(color))
			ui.Text("/ "+capacity(w.Capacity)).Style(s.FontSize(11), s.Font("monospace"), s.TextColor(s.Palette.TextMuted))
		})
		key := "accountsPoolQuotaUnitHint"
		if threshold > 0 {
			key = "accountsPoolQuotaSchedulableUnitHint"
		}
		hint := v.T(key, "threshold", strconv.Itoa(threshold), "percent", strings.TrimSuffix(capacity(w.Capacity), "%"))
		ui.Box().Style(s.Height(6), s.Radius(3), s.Background(s.Palette.Border.Alpha(.5))).Label(label).Tooltip(hint).Children(func() {
			ui.Box().Style(s.Height(6), s.Width(s.Percent(float32(100*ratio))), s.Radius(3), s.Background(color))
		})
	})
}

func (v *page) poolFooter(open *ui.Signal[bool], effective ui.Reader[int]) {
	button := s.Of(toolStyle, s.FontSize(11.5), s.Padding(0, 8), s.Height(26), s.TextColor(kit.TitleColor), s.Hover(s.Background(s.Palette.Accent.Alpha(.08))))
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.ButtonBase().Style(button, s.Width(s.Fill), s.Justify(s.SpaceBetween)).Label(v.T("accountsPoolQuotaViewEstimatesLink")).OnClick(func() {
			family := []string{gemini, claude}[effective.Peek()]
			open.Set(false)
			v.OpenQuotaValue(family, "")
		}).Children(func() {
			ui.Text(v.T("accountsPoolQuotaViewEstimatesLink")).Style(stretch, s.SingleLine(true))
			kit.Icon("arrow-right", 12)
		})
		ui.Divider()
		kit.Toolbar(func() {
			ui.Show(func() bool {
				d := v.data.Get()
				if d == nil {
					return false
				}
				counts := tierCounts(d, v.tab.Get())
				return v.poolState().enabled && counts[poolTier] > 0 && counts[poolTier] < counts[allTiers]
			}, func() {
				ui.Button(func() string {
					if v.group.Get() == poolTier {
						return v.T("accountsPoolQuotaShowAllBtn")
					}
					return v.T("accountsPoolQuotaFilterPoolBtn")
				}).Style(s.FontSize(11)).OnClick(func() {
					open.Set(false)
					if v.group.Peek() == poolTier {
						v.group.Set(allTiers)
					} else {
						v.group.Set(poolTier)
					}
				})
			})
			kit.Spacer()
			ui.ButtonBase().Style(button, s.FontWeight(s.Semibold)).Label(v.T("accountsPoolQuotaConfigureMembersBtn")).OnClick(func() { open.Set(false); v.Navigate("relay") }).Children(func() { kit.Icon("settings", 12); ui.Text(v.T("accountsPoolQuotaConfigureMembersBtn")) })
		})
	})
}

func (v *page) poolMembers(members []*entry, tab int, open *ui.Signal[bool]) {
	slices.SortStableFunc(members, func(a, b *entry) int {
		return slices.Index(poolTiers, a.tierLabel) - slices.Index(poolTiers, b.tierLabel)
	})
	ui.Row().Style(line, s.FontSize(11), s.TextColor(s.Palette.TextMuted)).Children(func() {
		ui.Text(v.T("accountsPoolQuotaMembersTitle", "count", strconv.Itoa(len(members)))).Style(stretch, s.FontWeight(s.Semibold))
		ui.Text(v.T("accountsPoolQuotaMembersWeightHint")).Style(s.FontSize(10.5))
	})
	ui.List(members, func(e *entry) string { return e.ID }, func(e *entry, _ ui.ListRow) {
		w := e.windows[tab]
		ui.Row().Group().Style(line, s.Height(32), s.Padding(0, 6), s.Gap(6), s.FontSize(11), s.Hover(s.Background(s.Palette.Text.Alpha(.04)))).Children(func() {
			ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(func() s.Color {
				if v.sessionCount(e, []string{gemini, claude}[tab]) > 0 {
					return familyAccent(tab)
				}
				if w.depleted {
					return bad
				}
				if w.five == nil && w.week == nil {
					return s.Palette.TextMuted
				}
				if !w.eligible {
					return warn
				}
				return good
			}))
			email := v.Mask(e.Profile.Email)
			ui.ButtonBase().Label(email).Tooltip(email).Style(stretch, s.Justify(s.Start)).OnClick(func() { open.Set(false); v.details(e, tab) }).Children(func() { ui.Text(email).Style(stretch, s.SingleLine(true), s.Font("monospace")).TruncateMiddle() })
			if e.tierLabel != "" {
				v.tierBadge(e, true)
			}
			if w.five == nil && w.week == nil {
				kit.Muted(v.T("accountsPoolQuotaMemberUnsynced"))
				return
			}
			for i, b := range []*model.ModelQuotaInfo{w.five, w.week} {
				label := v.T([]string{"accountsPoolQuotaFiveHourLabel", "accountsPoolQuotaWeeklyLabel"}[i])
				text, color := "--", s.Palette.TextMuted
				if b != nil {
					text, color = quotaPercent(b.DisplayRemaining()), quotaColor(b.DisplayRemaining())
				}
				ui.Text(label).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				ui.Text(text).Style(s.Font("monospace"), s.TextColor(color), s.FontWeight(s.Semibold), s.NoShrink(true), s.When(i == 0 && w.week != nil && w.week.DisplayRemaining() == 0, s.Strikethrough(true), s.TextColor(s.Palette.TextMuted)))
			}
		})
	}).RowHeight(32).Style(s.MaxHeight(196), s.Width(s.Fill), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.55))).Scrollbars(false)
}

func (v *page) poolForecastFor(tab int) *model.QuotaPoolForecast {
	report := v.estimates.Get()
	if report == nil {
		return nil
	}
	want := []string{gemini, claude}[tab]
	for i := range report.Families {
		if report.Families[i].Family == want {
			return report.Families[i].PoolForecast
		}
	}
	return nil
}

func (v *page) poolForecastCard(tab int) {
	if v.Private {
		return
	}
	fc := v.poolForecastFor(tab)
	if fc == nil || (fc.RemainingFiveHourUSD == nil && fc.RemainingWeeklyUSD == nil) {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(5), s.Radius(8),
		s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.55) }), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.45))).Children(func() {
		ui.Row().Style(line, s.FontSize(11)).Children(func() {
			ui.Text(v.T("accountsPoolForecastTitle")).Style(stretch, s.FontWeight(s.Semibold))
			if fc.BurnRateUSDPerHour != nil {
				ui.Text(v.T("accountsPoolForecastBurnRate", "rate", formatPoolUSD(*fc.BurnRateUSDPerHour))).Style(s.Font("monospace"), s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
			}
		})
		ui.Row().Style(line, s.Gap(10), s.FontSize(11.5)).Children(func() {
			if fc.RemainingFiveHourUSD != nil {
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					ui.Text(v.T("accountsPoolQuotaFiveHourLabel")).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
					ui.Text("≈"+formatPoolUSD(*fc.RemainingFiveHourUSD)).Style(s.Font("monospace"), s.FontWeight(s.Bold), s.TextColor(kit.TitleColor))
				})
			}
			if fc.RemainingWeeklyUSD != nil {
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					ui.Text(v.T("accountsPoolQuotaWeeklyLabel")).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
					ui.Text("≈"+formatPoolUSD(*fc.RemainingWeeklyUSD)).Style(s.Font("monospace"), s.FontWeight(s.Bold), s.TextColor(kit.TitleColor))
				})
			}
			kit.Spacer()
			if fc.TotalPoolAccounts > 0 && fc.CoveredAccounts < fc.TotalPoolAccounts {
				ui.Text(v.T("accountsPoolForecastCoverage", "covered", strconv.Itoa(fc.CoveredAccounts), "total", strconv.Itoa(fc.TotalPoolAccounts))).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			}
		})
		if fc.FiveHourETASeconds != nil || fc.WeeklyETASeconds != nil {
			ui.Row().Style(line, s.Gap(8), s.FontSize(10.5), s.TextColor(s.Palette.TextMuted)).Children(func() {
				ui.Text(v.T("accountsPoolForecastEtaLabel")).Style(s.SingleLine(true))
				if fc.FiveHourETASeconds != nil {
					ui.Text(v.T("accountsPoolQuotaFiveHourLabel")+" "+formatPoolETA(*fc.FiveHourETASeconds)).Style(s.Font("monospace"), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
				}
				if fc.WeeklyETASeconds != nil {
					ui.Text(v.T("accountsPoolQuotaWeeklyLabel")+" "+formatPoolETA(*fc.WeeklyETASeconds)).Style(s.Font("monospace"), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
				}
			})
		}
	})
}
