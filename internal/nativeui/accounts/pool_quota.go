package accounts

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type poolQuotaRow struct {
	title   string
	values  [2]string
	primary bool
}

// 悬停、读屏和展开面板共用一份数据。只在显示时舍入，不能从已取整的按钮数字倒推预留量。
func (v *page) poolQuotaRows(summary *model.ComposerHUDPoolQuota, family *model.ComposerHUDPoolFamily, enabled, detailed bool) []poolQuotaRow {
	actual := poolQuotaRow{title: v.T("accountsPoolQuotaActual")}
	floor := poolQuotaRow{title: v.T("accountsPoolQuotaPerAccount")}
	reserved := poolQuotaRow{title: v.T("accountsPoolQuotaReserved")}
	blocked := poolQuotaRow{title: v.T("accountsPoolQuotaWeeklyBlocked")}
	net := poolQuotaRow{title: v.T("accountsPoolQuotaNet"), primary: true}
	if !enabled {
		net.title = v.T("accountsPoolQuotaPreview")
	}
	limit := poolQuotaRow{title: v.T("accountsPoolQuotaCapacity")}
	ratio := poolQuotaRow{title: v.T("accountsPoolQuotaRatio")}
	for i, w := range []*model.ComposerHUDPoolWindow{family.FiveHour, family.Weekly} {
		if w == nil {
			continue
		}
		actual.values[i] = poolAmount(w.ActualRemaining())
		floor.values[i] = strconv.Itoa(poolThreshold(summary, i)) + "%"
		reserved.values[i] = poolAmount(w.Reserved)
		if w.WeeklyBlocked > 0 {
			blocked.values[i] = poolAmount(w.WeeklyBlocked)
		}
		net.values[i] = poolAmount(w.Remaining)
		limit.values[i] = capacity(w.Capacity)
		if w.Capacity > 0 {
			ratio.values[i] = quotaPercent(w.Remaining / w.Capacity)
		}
	}
	rows := make([]poolQuotaRow, 0, 7)
	rows = append(rows, actual)
	if enabled {
		rows = append(rows, floor)
	}
	rows = append(rows, reserved)
	if blocked.values[0] != "" {
		rows = append(rows, blocked)
	}
	rows = append(rows, net)
	if detailed {
		rows = append(rows, limit, ratio)
	}
	return rows
}

func poolThreshold(summary *model.ComposerHUDPoolQuota, i int) int {
	if t := [2]int{summary.FiveHourThreshold, summary.WeeklyThreshold}[i]; t > 0 {
		return t
	}
	return summary.Threshold
}

func poolBalanceColor(w *model.ComposerHUDPoolWindow) s.Color {
	if w.Capacity <= 0 {
		return bad
	}
	return quotaColor(w.Remaining / w.Capacity)
}

func poolAmount(n float64) string {
	if n > 0 && n < .01 {
		return "<0.01%"
	}
	return capacity(n)
}

func (v *page) poolLabel(summary *model.ComposerHUDPoolQuota, tab int) string {
	family := poolFamily(summary, tab)
	if family == nil {
		return v.T("accountsPoolQuotaOverview")
	}
	rows := v.poolQuotaRows(summary, family, summary.Threshold > 0, true)
	var lines []string
	for i, key := range []string{"accountsPoolQuotaFiveHourLabel", "accountsPoolQuotaWeeklyLabel"} {
		if [2]*model.ComposerHUDPoolWindow{family.FiveHour, family.Weekly}[i] == nil {
			continue
		}
		parts := []string{v.T(key)}
		for _, row := range rows {
			if value := row.values[i]; value != "" {
				parts = append(parts, row.title+" "+value)
			}
		}
		lines = append(lines, strings.Join(parts, " · "))
	}
	if len(lines) == 0 {
		return v.T("accountsPoolQuotaOverview")
	}
	return strings.Join(lines, "\n")
}

func (v *page) poolQuotaTooltip(trigger ui.Element, open *ui.Signal[bool], enabled func() bool) {
	hint := func() string {
		if !enabled() {
			return v.T("accountsPoolQuotaTooltipDisabled")
		}
		return v.T("accountsPoolQuotaTooltip")
	}
	trigger.TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 8})
	ui.TooltipBase(trigger, func() string {
		if open.Get() {
			return ""
		}
		if d := v.data.Get(); d != nil && poolFamily(d.pool, v.tab.Get()) != nil {
			return hint() + "\n" + v.poolLabel(d.pool, v.tab.Get())
		}
		return hint()
	}, func(tip ui.Element) {
		tip.Style(kit.TooltipSurfaceStyle(), s.Direction(s.Vertical), s.Align(s.Stretch), s.Width(364), s.Padding(12, 14), s.Gap(8))
		ui.Dynamic(func() {
			d, tab := v.data.Get(), v.tab.Get()
			if d == nil {
				return
			}
			if f := poolFamily(d.pool, tab); f != nil {
				ui.Row().Style(line, s.FontSize(12), s.FontWeight(s.Semibold)).Children(func() {
					dot(8, familyAccent(tab))
					ui.Text([]string{"Gemini", "Claude"}[tab]+" · "+v.T("accountsPoolQuotaOverview")).Style(stretch, s.TextColor(kit.TitleColor))
				})
				v.poolQuotaTable(d.pool, f, enabled(), false)
			}
			ui.Text(hint()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
	})
}

func (v *page) poolQuotaTable(summary *model.ComposerHUDPoolQuota, family *model.ComposerHUDPoolFamily, enabled, detailed bool) {
	rows := v.poolQuotaRows(summary, family, enabled, detailed)
	windows := [2]*model.ComposerHUDPoolWindow{family.FiveHour, family.Weekly}
	labels := [2]string{v.T("accountsPoolQuotaFiveHourEffectiveLabel"), v.T("accountsPoolQuotaWeeklyFullLabel")}
	cell := s.Of(stretch, s.TextAlign(s.End))
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.FontSize(12)).Children(func() {
		ui.Row().Style(line, s.FontWeight(s.Semibold), s.TextColor(kit.TitleColor)).Children(func() {
			kit.Spacer()
			for _, label := range labels {
				ui.Text(label).Style(cell)
			}
		})
		for _, row := range rows {
			if row.primary {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border.Alpha(.6)))
			}
			ui.Row().Style(line).Children(func() {
				label := ui.Text(row.title).Style(stretch, s.TextColor(s.Palette.TextMuted))
				if row.primary {
					label.Style(s.TextColor(kit.TitleColor), s.FontWeight(s.Semibold))
				}
				for col, value := range row.values {
					if value == "" {
						value = "—"
					}
					text := ui.Text(value).Style(cell, s.Font("monospace"), s.FontWeight(s.Medium), s.SingleLine(true))
					if w := windows[col]; row.primary && w != nil {
						text.Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(poolBalanceColor(w)))
					}
				}
			})
		}
		if detailed {
			ui.Row().Style(line).Children(func() {
				kit.Spacer()
				for i, w := range windows {
					v.poolMeter(labels[i], w, poolThreshold(summary, i))
				}
			})
		}
		if family.FiveHour == nil {
			kit.Muted(v.T("accountsPoolQuotaFreeOnlyFiveHourHint"))
		}
	})
}

func (v *page) poolMeter(label string, w *model.ComposerHUDPoolWindow, threshold int) {
	if w == nil || w.Capacity <= 0 {
		kit.Spacer()
		return
	}
	key := "accountsPoolQuotaUnitHint"
	if threshold > 0 {
		key = "accountsPoolQuotaSchedulableUnitHint"
	}
	hint := v.T(key, "threshold", strconv.Itoa(threshold), "percent", strings.TrimSuffix(capacity(w.Capacity), "%"))
	ratio := w.Remaining / w.Capacity
	ui.Box().Style(stretch, s.Height(6), s.Radius(3), s.Background(s.Palette.Border.Alpha(.5))).Label(label).Tooltip(hint).Children(func() {
		ui.Box().Style(s.Height(6), s.Width(s.Percent(float32(100*ratio))), s.Radius(3), s.Background(quotaColor(ratio)))
	})
}
