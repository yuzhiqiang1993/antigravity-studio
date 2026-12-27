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

type benchmark struct {
	tier                                 model.QuotaTierValueEstimate
	window                               model.QuotaWindowDualEstimate
	weeklyOnly, available, bounded, mine bool
	low, mid, high                       float64
}

func benchmarkRows(tiers []model.QuotaTierValueEstimate, weekly bool) ([]benchmark, float64) {
	var rows []benchmark
	var ceiling float64
	for _, t := range tiers {
		b := benchmark{tier: t, window: t.FiveHour, weeklyOnly: !weekly && !t.FiveHourSupported}
		if weekly || b.weeklyOnly {
			b.window = t.Weekly
		}
		if c := b.window.Community; c != nil && c.Status == "ready" && c.CostUSDP50 != nil {
			b.available = true
			b.mid = *c.CostUSDP50
			b.low, b.high = b.mid, b.mid
			if c.CostUSDMin != nil && c.CostUSDMax != nil && *c.CostUSDMin > 0 && *c.CostUSDMin <= b.mid && b.mid <= *c.CostUSDMax {
				b.low, b.high = *c.CostUSDMin, *c.CostUSDMax
				b.bounded = true
				b.mine = ready(b.window.Local)
			}
			if !b.weeklyOnly {
				ceiling = max(ceiling, b.high)
				if b.mine {
					ceiling = max(ceiling, b.window.Local.EstimatedCostUSD)
				}
			}
		}
		rows = append(rows, b)
	}
	return rows, ceiling
}

func tierColor(key string) s.Color {
	switch key {
	case model.PlanTierPro:
		return s.LightDark(s.Hex("#4f46e5"), s.Hex("#818cf8"))
	case model.PlanTierUltra5x:
		return s.LightDark(s.Hex("#b45309"), s.Hex("#fbbf24"))
	case model.PlanTierUltra20x:
		return s.LightDark(s.Hex("#7c3aed"), s.Hex("#c084fc"))
	default:
		return s.LightDark(s.Hex("#475569"), s.Hex("#cbd5e1"))
	}
}

func (d *dashboard) benchmarks(tiers []model.QuotaTierValueEstimate, selected string, meta model.QuotaValueCommunityMeta, m currency) {
	ui.Column().Style(card(), s.Padding(16), s.Gap(12), s.BorderColor(s.Palette.Border.Alpha(.75))).Children(func() {
		hasData := func(weekly bool) bool {
			rows, _ := benchmarkRows(tiers, weekly)
			for _, b := range rows {
				if b.available || b.window.Community != nil && b.window.Community.ContributorCount > 0 {
					return true
				}
			}
			return false
		}
		anyData := hasData(false) || hasData(true)
		wrap(func() {
			kit.Heading(d.T("quotaValueCommunityTitle"))
			ui.Dynamic(func() {
				if hasData(d.window.Get() == 1) {
					return
				}
				if !meta.Available || meta.OfflineFallback {
					kit.Muted(d.T("quotaValueCommunityOfflineDesc"))
				} else {
					kit.Muted(d.T("quotaValueCommunityNoData"))
				}
			})
			if !anyData {
				return
			}
			kit.Spacer()
			ui.Row().Style(s.Gap(6)).Hidden(func() bool { return ui.Current().Size().Get().Width < 640 }).Children(func() {
				ui.Box().Style(s.Width(8), s.Height(8), s.Rotate(45), s.Radius(1.5), s.Background(s.Palette.Accent))
				kit.Muted(d.T("quotaValueLegendMine"))
				dot(tierColor(model.PlanTierPro), 8)
				kit.Muted(d.T("quotaValueLegendMedian"))
			})
			smallGroup(d.window, d.T("quotaValueWindowFiveHourTab"), d.T("quotaValueWindowWeeklyTab")).Label(d.T("quotaValueCommunityTitle"))
		})
		motion := kit.TabMotion(d.window.Get)
		ui.Dynamic(func() {
			weekly := d.window.Get() == 1
			if !hasData(weekly) {
				return
			}
			rows, _ := benchmarkRows(tiers, weekly)
			ui.Column().Scrollbars(false).Style(s.Overflow(s.ScrollX), motion).Children(func() {
				ui.Column().Style(s.Width(660), s.MinWidth(s.Fill)).Children(func() {
					ui.Row().Style(s.Gap(16), s.Padding(0, 12, 8, 12), s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.BorderWidth(0, 0, 1, 0),
						s.BorderColor(s.Palette.Border.Alpha(.65))).Children(func() {
						cell(d.T("quotaValueColTier"), 106).Style(s.TextAlign(s.Start))
						ui.Text(d.T("quotaValueColRuler")).Style(s.Grow(1), s.SingleLine(true))
						cell(d.T("quotaValueColMedian"), 118)
						cell(d.T("quotaValueColMinMax"), 126)
						cell(d.T("quotaValueColUsers"), 62)
					})
					for _, b := range rows {
						d.benchmarkRow(b, selected, meta.MinContributors, weekly, m)
					}
				})
			})
		})
	})
}

func (d *dashboard) benchmarkRow(b benchmark, selected string, minimum int, weekly bool, m currency) {
	key := b.tier.TierKey
	name := tierName(d.Page, key)
	owned := b.tier.AccountCount > 0
	active := owned && selected == key
	c := b.window.Community
	ink := tierColor(key)
	line := ui.Row().Style(s.Gap(16), s.Align(s.Center), s.MinHeight(62), s.Padding(4, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.42)))
	if owned {
		tint := s.LightDark(ink.Alpha(.06), ink.Alpha(.12))
		line.Focusable().Role(ui.RoleButton).Label(name).Style(hover, s.Radius(8), s.When(active, s.Background(tint), s.BorderColor(s.Transparent))).
			OnClick(func() { d.tier.Set(key) })
	}
	line.Children(func() {
		if active {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(8), s.Bottom(8), s.Width(3), s.Radius(2), s.Background(ink))
		}
		ui.Column().Style(s.Width(106), s.Gap(4), s.Align(s.Start)).Children(func() {
			ui.Text(name).Style(s.FontWeight(s.Semibold), s.SingleLine(true), s.Padding(3, 8), s.TextColor(ink), s.Background(ink.Alpha(.12)), s.Radius(7))
			if active {
				ui.Text(d.T("quotaValueCurrentTierTag")).Style(s.TextColor(ink), s.FontSize(11.5), s.PaddingLeft(2))
			}
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			if b.available && !b.weeklyOnly {
				d.ruler(b, weekly, m)
				return
			}
			note := d.T("quotaValueCommunityNoData")
			if b.weeklyOnly {
				note = d.T("quotaValueWeeklyOnlyDesc")
			} else if c != nil && c.ContributorCount > 0 && minimum > 1 {
				note = d.T("quotaValueCommunityCollecting", "current", strconv.Itoa(c.ContributorCount), "min", strconv.Itoa(minimum))
			}
			row(func() {
				ui.Text(note).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(note)
				ui.Box().Style(s.Grow(1), s.BorderWidth(1, 0, 0, 0), s.BorderStyle(s.Dashed), s.BorderColor(s.Palette.Border))
			})
		})
		ui.Column().Style(s.Width(118), s.Gap(2), s.Align(s.End)).Children(func() {
			if !b.available {
				kit.Muted("—")
				return
			}
			d.counter(key+"Mid", m.convert(b.mid), func(n float64) string {
				if b.weeklyOnly {
					return m.amount(n)
				}
				return "≈ " + m.amount(n)
			}).Style(s.FontWeight(s.Semibold), s.FontSize(15))
			if b.weeklyOnly {
				kit.Muted(d.T("quotaValueWeeklyRefMedian"))
			} else if c.TotalTokensP50 != nil && *c.TotalTokensP50 > 0 {
				d.counter(key+"Tokens", *c.TotalTokensP50, func(n float64) string { return d.tokens(int64(math.Round(n))) + " " + d.T("quotaValueTokenUnit") }).
					Style(s.TextColor(s.Palette.TextMuted))
			}
		})
		if b.bounded && !b.weeklyOnly && !b.single(m) {
			low := tween(d.values, key+"Low", m.convert(b.low), counterMotion)
			high := tween(d.values, key+"High", m.convert(b.high), counterMotion)
			ui.Text(func() string { return m.amount(low()) + " – " + m.amount(high()) }).Style(mono, s.Width(126), s.TextAlign(s.End), s.FontSize(12.5),
				s.SingleLine(true)).Tooltip(m.format(b.low) + " – " + m.format(b.high))
		} else {
			cell("—", 126).Style(muted)
		}
		if c != nil && c.ContributorCount > 0 {
			d.counter(key+"Users", float64(c.ContributorCount), func(n float64) string { return d.T("quotaValueCommunityUsers", "count", fixed(n, 0)) }).
				Style(s.Width(62), s.TextAlign(s.End), s.FontSize(12.5), s.TextColor(s.Palette.TextMuted))
		} else {
			cell("—", 62).Style(muted)
		}
	})
}

func (b benchmark) single(m currency) bool {
	return b.high-b.low <= 1e-6 || m.format(b.low) == m.format(b.high)
}

func (d *dashboard) ruler(b benchmark, weekly bool, m currency) {
	c := b.window.Community
	tip := []string{d.T("quotaValueRulerTooltipMeta", "users", strconv.Itoa(c.ContributorCount), "samples", strconv.Itoa(c.SampleCount))}
	if b.bounded {
		tip = append(tip, d.T("quotaValueRulerTooltipRange", "min", m.format(b.low), "max", m.format(b.high), "mid", m.format(b.mid)))
	} else {
		tip = append(tip, d.T("quotaValueTickMid", "value", m.format(b.mid)))
	}
	if b.mine {
		own := m.format(b.window.Local.EstimatedCostUSD)
		if b.window.Local.CostLowerBound {
			own = "≥ " + own
		}
		tip = append(tip, d.T("quotaValueRulerTooltipMine", "value", own))
	}
	if c.TotalTokensP50 != nil {
		tip = append(tip, d.tokens(int64(math.Round(*c.TotalTokensP50)))+" "+d.T("quotaValueTokenUnit"))
	}
	if c.MedianCacheHitRatio != nil {
		tip = append(tip, d.T("quotaValueSpectrumTooltipCacheHit", "pct", decimal(*c.MedianCacheHitRatio*100, 1)))
	}
	if len(c.TopModels) != 0 {
		_, detail := d.mix(c.TopModels, m)
		tip = append(tip, detail)
	}
	d.rulerTrack(b, weekly, m, strings.Join(tip, "\n"))
}

func (d *dashboard) quotaFooter(meta model.QuotaValueCommunityMeta) {
	wrap(func() {
		kit.Muted(d.T("quotaValueFooterPrinciple"))
		if !meta.Available || meta.OfflineFallback {
			kit.Muted(d.T("quotaValueFooterOffline"))
		}
		if meta.FetchedAtMs > 0 {
			kit.Muted(stamp(meta.FetchedAtMs))
		}
		kit.Spacer()
		label := d.T("quotaValueShareOff")
		if meta.ShareEnabled {
			label = d.T("quotaValueShareOn")
		}
		action(label, func() {
			next := !meta.ShareEnabled
			title := d.T("quotaValueShareOff")
			if next {
				title = d.T("quotaValueShareOn")
			}
			d.Confirm(title, d.T("settingsCommunityQuotaShareDesc"), func() { d.saveSharing(next) })
		}).Style(s.TextColor(s.Palette.TextMuted), s.Padding(2, 4),
			s.FontSize(12)).Disabled(func() bool { return d.Busy("usage.share") || d.pending.Get() }).Tooltip(d.T("quotaValueShareToggleTooltip")).Children(func() {
			if meta.ShareEnabled {
				dot(s.Hex("#10b981"), 6)
			} else {
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.BorderWidth(1), s.BorderColor(s.Palette.TextMuted))
			}
			ui.Text(label)
		})
		kit.Muted("·")
		link := d.T("quotaValueShareSettingsLink")
		action(link, func() { d.Navigate("data") }).Style(s.TextColor(s.Palette.TextMuted), s.Padding(2, 4), s.FontSize(12)).
			Children(func() { kit.Icon("settings", 12); ui.Text(link) })
	})
}

func (d *dashboard) saveSharing(next bool) {
	svc := d.Svc
	d.Do("usage.share", func() error {
		cfg := svc.GetConfig()
		if cfg.IsCommunityQuotaBenchmarkShareEnabled() == next {
			return nil
		}
		cfg.CommunityQuotaBenchmarkShareEnabled = &next
		return svc.SaveConfig(cfg)
	}, func() {
		if next {
			d.Toast(d.T("quotaValueShareEnabledNotice"))
		} else {
			d.Toast(d.T("quotaValueShareDisabledNotice"))
		}
		d.load(false)
	})
}
