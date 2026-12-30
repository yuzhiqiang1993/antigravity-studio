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
	tier                                          model.QuotaTierValueEstimate
	window                                        model.QuotaWindowDualEstimate
	weeklyOnly, available, bounded, hasCore, mine bool
	low, p25, mid, p75, high                      float64
}

func benchmarkRows(tiers []model.QuotaTierValueEstimate, weekly bool) []benchmark {
	rows := make([]benchmark, 0, len(tiers))
	for _, t := range tiers {
		b := benchmark{tier: t, window: t.FiveHour, weeklyOnly: !weekly && !t.FiveHourSupported}
		if weekly || b.weeklyOnly {
			b.window = t.Weekly
		}
		if c := b.window.Community; c != nil && c.Status == "ready" && c.CostUSDP50 != nil {
			b.available = true
			b.mid = *c.CostUSDP50
			b.low, b.high = b.mid, b.mid
			b.mine = ready(b.window.Local) && b.window.Local.EstimatedCostUSD > 0
			if c.CostUSDMin != nil && c.CostUSDMax != nil && *c.CostUSDMin > 0 && *c.CostUSDMin <= b.mid && b.mid <= *c.CostUSDMax {
				b.low, b.high = *c.CostUSDMin, *c.CostUSDMax
				b.bounded = true
				if c.ContributorCount >= 4 && c.CostUSDP25 != nil && c.CostUSDP75 != nil {
					p25, p75 := *c.CostUSDP25, *c.CostUSDP75
					if b.low <= p25 && p25 <= b.mid && b.mid <= p75 && p75 <= b.high && p75 > p25 && (p25 > b.low || b.high > p75) {
						b.p25, b.p75 = p25, p75
						b.hasCore = true
					}
				}
			}
		}
		rows = append(rows, b)
	}
	return rows
}

func hasCoreBenchmarks(rows []benchmark, m currency) bool {
	for _, b := range rows {
		if b.available && !b.weeklyOnly && b.showCore(m) {
			return true
		}
	}
	return false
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
			for _, b := range benchmarkRows(tiers, weekly) {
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
			ui.Dynamic(func() {
				rows := benchmarkRows(tiers, d.window.Get() == 1)
				d.benchmarkLegend(hasCoreBenchmarks(rows, m))
			})
			smallGroup(d.window, d.T("quotaValueWindowFiveHourTab"), d.T("quotaValueWindowWeeklyTab")).Label(d.T("quotaValueCommunityTitle"))
		})
		motion := kit.TabMotion(d.window.Get)
		ui.Dynamic(func() {
			weekly := d.window.Get() == 1
			if !hasData(weekly) {
				return
			}
			rows := benchmarkRows(tiers, weekly)
			anyCore := hasCoreBenchmarks(rows, m)
			ui.Column().Scrollbars(false).Style(s.Overflow(s.ScrollX), motion).Children(func() {
				ui.Column().Style(s.Width(640), s.MinWidth(s.Fill)).Children(func() {
					d.benchmarkHeader(anyCore)
					for _, b := range rows {
						d.benchmarkRow(b, selected, meta.MinContributors, m)
					}
				})
			})
		})
	})
}

func (d *dashboard) benchmarkLegend(showCore bool) {
	ink := tierColor(model.PlanTierPro)
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Hidden(func() bool { return ui.Current().Size().Get().Width < 680 }).Children(func() {
		if showCore {
			ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(12), s.Height(6), s.Radius(3), s.Background(ink))
				kit.Muted(d.T("quotaValueMiddleHalf"))
			})
		}
		ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(2.5), s.Height(10), s.Radius(1.25), s.Background(ink))
			kit.Muted(d.T("quotaValueLegendMedian"))
		})
		ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(8), s.Height(8), s.Rotate(45), s.Radius(1.5), s.Background(s.Palette.Accent))
			kit.Muted(d.T("quotaValueLegendMine"))
		})
	})
}

func (d *dashboard) benchmarkHeader(anyCore bool) {
	ruler := d.T("quotaValueColRuler")
	ui.Row().Style(s.Gap(16), s.Padding(0, 12, 8, 12), s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border.Alpha(.65))).Children(func() {
		cell(d.T("quotaValueColTier"), 106).Style(s.TextAlign(s.Start))
		if anyCore {
			ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Padding(0, 8), s.Columns(s.Tracks(s.Fr(1), s.Fr(2), s.Fr(1)))).Tooltip(ruler).Children(func() {
				ui.Text(d.T("quotaValueZoneLower")).Style(s.TextAlign(s.Center), s.SingleLine(true))
				ui.Text(d.T("quotaValueMiddleHalf")).Style(s.TextAlign(s.Center), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text.Alpha(.8)), s.SingleLine(true))
				ui.Text(d.T("quotaValueZoneUpper")).Style(s.TextAlign(s.Center), s.SingleLine(true))
			})
		} else {
			ui.Text(ruler).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(ruler)
		}
		cell(d.T("quotaValueColMedian"), 118)
		cell(d.T("quotaValueColUsers"), 80)
	})
}

func (d *dashboard) benchmarkRow(b benchmark, selected string, minimum int, m currency) {
	key := b.tier.TierKey
	name := tierName(d.Page, key)
	owned := b.tier.AccountCount > 0
	active := owned && selected == key
	c := b.window.Community
	ink := tierColor(key)
	line := ui.Row().Style(s.Gap(16), s.Align(s.Center), s.MinHeight(68), s.Padding(6, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.42)))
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
				d.ruler(b, m)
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
					return m.quotaAmount(n)
				}
				return "≈ " + m.quotaAmount(n)
			}).Style(s.FontWeight(s.Semibold), s.FontSize(15))
			if b.weeklyOnly {
				kit.Muted(d.T("quotaValueWeeklyRefMedian"))
			} else if c.TotalTokensP50 != nil && *c.TotalTokensP50 > 0 {
				d.counter(key+"Tokens", *c.TotalTokensP50, func(n float64) string { return d.tokens(int64(math.Round(n))) + " " + d.T("quotaValueTokenUnit") }).
					Style(s.TextColor(s.Palette.TextMuted))
			}
		})
		if c != nil && c.ContributorCount > 0 {
			d.counter(key+"Users", float64(c.ContributorCount), func(n float64) string { return fixed(n, 0) }).
				Style(s.Width(80), s.TextAlign(s.End), s.FontSize(12.5), s.TextColor(s.Palette.TextMuted))
		} else {
			cell("—", 80).Style(muted)
		}
	})
}

func (b benchmark) single(m currency) bool {
	return b.high-b.low <= 1e-6 || m.formatQuota(b.low) == m.formatQuota(b.high)
}

func (d *dashboard) ruler(b benchmark, m currency) {
	c := b.window.Community
	tip := []string{d.T("quotaValueRulerTooltipMeta", "users", strconv.Itoa(c.ContributorCount), "samples", strconv.Itoa(c.SampleCount))}
	switch {
	case b.showCore(m):
		tip = append(tip,
			d.T("quotaValueRulerTooltipCore", "p25", m.formatQuota(b.p25), "p75", m.formatQuota(b.p75), "mid", m.formatQuota(b.mid)),
			d.T("quotaValueRulerTooltipFullRange", "min", m.formatQuota(b.low), "max", m.formatQuota(b.high)),
		)
	case b.bounded && !b.single(m):
		tip = append(tip, d.T("quotaValueRulerTooltipRange", "min", m.formatQuota(b.low), "max", m.formatQuota(b.high), "mid", m.formatQuota(b.mid)))
	default:
		tip = append(tip, d.T("quotaValueTickMid", "value", m.formatQuota(b.mid)))
	}
	if b.mine {
		tip = append(tip, d.mineLabel(b, m))
		if b.window.Local.CostLowerBound {
			_, hint := d.estimateWarning(b.window.Local)
			tip = append(tip, hint)
		}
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
	d.rulerTrack(b, m, strings.Join(tip, "\n"))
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
