package tray

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
)

// Inter 仅嵌入 Medium 字形，轻调文本明度以保持窄栏中品牌名和模型名的视觉层次。
var trayFamilyName = s.Of(s.FontSize(11.5), s.FontWeight(s.Regular), s.TextColor(trayText.Alpha(.89)), s.Y(-.5))

func (v *trayView) scheduleCard(d *trayData, note *ui.Signal[bool]) {
	ui.Column().Style(trayCard, s.NoShrink(true)).Children(func() {
		if !d.loaded {
			ui.Text(v.T("topologyTickerLoading")).Style(trayCaption)
			return
		}
		enabled := d.relay.Enabled && d.RelayPoolDisabledReason == ""
		title, label, description := v.T("trayDispatchSchedulingTitle"), v.T("trayDispatchDisabledBadge"), v.T("trayDispatchDisabledSummary")
		if enabled {
			label = model.SelectionStrategyLabel(d.relay.Strategy, v.Lang)
			for _, strategy := range trayStrategies {
				if strategy.key == d.relay.Strategy {
					description = v.T(strategy.description)
				}
			}
		}
		ui.Row().Style(s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(5)).Children(func() {
			ui.Row().Style(s.Gap(6)).Children(func() {
				kit.Icon("layers", 13).Style(s.TextColor(kit.TitleColor))
				ui.Text(title).Style(trayTitle)
				if enabled {
					ui.Text("· " + v.T("trayDispatchPoolCountLabel", "count", strconv.Itoa(d.RelayPoolCount))).Style(trayCaption)
				}
			})
			ui.Row().Style(s.Gap(6)).Children(func() {
				if enabled {
					thresholds := d.relay.QuotaThresholds()
					badge := v.T("trayDispatchThresholdBadge", "pct", strconv.Itoa(thresholds.FiveHour))
					if thresholds.FiveHour != thresholds.Weekly {
						badge = v.T("accountsPoolThresholdPair", "five", strconv.Itoa(thresholds.FiveHour), "weekly", strconv.Itoa(thresholds.Weekly))
					}
					ui.Text(badge).Style(trayCaption)
				}
				if !enabled {
					ui.Text(label).Style(trayCaption, s.Padding(2, 8), s.Radius(12), s.Background(trayBorder.Alpha(.45))).Tooltip(description)
					return
				}
				ui.ButtonBase().Label(label).Expanded(note).Tooltip(v.T("trayDispatchStrategyNoteToggle", "summary", description)).
					OnClick(func() { note.Set(!note.Peek()) }).Style(trayAction, s.Padding(2, 8), s.MinHeight(20.5), s.Gap(2), s.Radius(14), s.FontSize(11),
					s.Background(func() s.Color { c := kit.Colors(); return c.Surface.Mix(c.Primary, .14) }), s.TextColor(kit.TitleColor), s.FontWeight(s.Semibold)).Children(func() {
					ui.Text(label)
					kit.Icon("info", 11).Style(s.Opacity(.75))
				})
			})
		})
		if enabled && d.pool != nil && len(d.pool.Families) > 0 {
			ui.Column().Style(s.Gap(4), s.Padding(2, 0, 0)).Children(func() {
				for i, family := range d.pool.Families {
					if i > 0 {
						ui.Box().Style(s.Height(1), s.Background(trayBorder.Alpha(.32)))
					}
					ui.Row().Style(s.Gap(6), s.MinHeight(17.25)).Children(func() {
						if family.Family == "claude" {
							dot(s.LightDark(s.Hex("#c2410c"), s.Hex("#fb923c")))
							ui.Text("Claude").Style(trayFamilyName)
						} else {
							dot(s.LightDark(s.Hex("#4338ca"), s.Hex("#818cf8")))
							ui.Text("Gemini").Style(trayFamilyName)
						}
						ui.Spacer()
						ui.Row().Style(s.Gap(12)).Children(func() {
							v.poolWindow("trayDispatchFiveHourPrefix", family.FiveHour)
							v.poolWindow("trayDispatchWeeklyPrefix", family.Weekly)
						})
					})
				}
			})
		} else {
			v.hostQuota(d)
		}
		ui.Show(note, func() {
			ui.Text(description).Style(trayCaption, s.Padding(4, 0, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(trayBorder.Alpha(.32)))
		})
	})
}

func (v *trayView) poolWindow(key string, slot *model.ComposerHUDPoolWindow) {
	text, tone := "—", s.Palette.TextMuted
	if slot != nil && slot.Capacity > 0 {
		text, tone = poolRemaining(slot)+"%", s.Palette.Success
		ratio := slot.Remaining / slot.Capacity
		if ratio < .30 {
			tone = s.Palette.Danger
		} else if ratio < .70 {
			tone = s.Palette.Warning
		}
	}
	ui.Row().Style(s.Gap(4), s.Y(-.5)).Children(func() {
		ui.Text(v.T(key)).Style(trayCaption, s.Font("system-ui"))
		ui.Text(text).Style(trayMono, s.LetterSpacing(-.18), s.TextColor(tone), s.FontWeight(s.Semibold))
	})
}

// 池余量以 1 Pro = 100% 累加。保留微小正值，避免舍入后虚报已满。
func poolRemaining(slot *model.ComposerHUDPoolWindow) string {
	left := slot.Remaining
	switch {
	case left <= 0:
		return "0"
	case left >= slot.Capacity:
		left = slot.Capacity
	case left < 1:
		left = max(.01, left)
	default:
		left = min(math.Round(left), max(1, math.Ceil(slot.Capacity)-1))
	}
	return strconv.FormatFloat(math.Round(left*100)/100, 'f', -1, 64)
}

func (d *trayData) host() *model.AccountInfo {
	for _, name := range []string{"ide", "app", "vscode", "cli", "app_cli"} {
		if acc := pool.ResolveHostAccount(d.accounts, model.AccountDecisionContext{HostAccountEmail: d.emails[name]}); acc != nil {
			return acc
		}
	}
	for i := range d.accounts {
		if d.accounts[i].IsActive || len(d.accounts) == 1 {
			return &d.accounts[i]
		}
	}
	return nil
}

func (d *trayData) tier(acc model.AccountInfo) string {
	var snapshot *model.AccountQuotaSnapshot
	if q, ok := d.quotas[acc.ID]; ok {
		snapshot = &q
	}
	return cmp.Or(kit.ResolveAccountTierKey(acc, snapshot), model.TierFree)
}

func (v *trayView) hostQuota(d *trayData) {
	ui.Row().Style(s.Gap(6), s.MinHeight(19)).Children(func() {
		acc := d.host()
		if acc == nil {
			dot(trayMuted)
			ui.Text(v.T("trayDispatchNoHostAccount")).Style(trayCaption)
			return
		}
		dot(s.Palette.Accent)
		ui.Text(v.Mask(cmp.Or(acc.Profile.Email, acc.ID))).Style(trayLine, trayTitle, s.FontSize(11.5)).TooltipTruncated()
		if acc.Disabled {
			ui.Text(v.T("accountsDisabled")).Style(trayCaption, s.SingleLine(true)).Tooltip(v.T("accountsDisabledTooltip"))
		} else if slices.Contains(d.relay.ExcludedAccountIDs, acc.ID) {
			ui.Text(v.T("relayDialogStandbyExcluded")).Style(trayCaption, s.SingleLine(true)).Tooltip(v.T("accountsPoolExcludedTooltip"))
		}
		kit.DrawTierBadge(v.Page, d.tier(*acc), true)
		q, found := d.quotas[acc.ID]
		text, tone := v.hostRemaining(*acc, &q, found)
		ui.Text(text).Style(trayCaption, s.TextColor(tone), s.SingleLine(true), s.MaxWidth(144)).TooltipTruncated()
	})
}

func (v *trayView) hostRemaining(acc model.AccountInfo, q *model.AccountQuotaSnapshot, found bool) (string, s.Color) {
	switch {
	case !acc.HasUsableCredential || acc.Status == model.AccountStatusExpired:
		return v.T("trayDispatchCredentialExpired"), s.Palette.Danger
	case q.IsForbidden:
		return v.T("trayDispatchForbidden403"), s.Palette.Danger
	case !found:
		return v.T("trayDispatchPendingFetch"), trayMuted
	}
	week, five := pool.ExtractFamilyQuotaInfo(q, representativeFamily(acc))
	var parts []string
	lowest := 100
	for i, slot := range []*model.ModelQuotaInfo{five, week} {
		if slot == nil || slot.Disabled {
			continue
		}
		pct := 0
		if !slot.IsExhausted && slot.RemainingFraction > 0 {
			pct = max(1, int(math.Round(min(slot.RemainingFraction, 1)*100)))
		}
		lowest = min(lowest, pct)
		key := [...]string{"trayDispatchFiveHourPrefix", "trayDispatchWeeklyPrefix"}[i]
		parts = append(parts, v.T(key)+" "+strconv.Itoa(pct)+"%")
	}
	if len(parts) == 0 && q.IsError {
		return v.T("trayDispatchFetchError"), s.Palette.Warning
	}
	tone := traySecondary
	if lowest <= 5 {
		tone = s.Palette.Danger
	} else if lowest <= 15 {
		tone = s.Palette.Warning
	}
	return cmp.Or(strings.Join(parts, " · "), "—"), tone
}
