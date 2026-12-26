//go:build !studio_webview || mygo_nowebview

package tray

import (
	"cmp"
	"math"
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
					ui.Text(v.T("trayDispatchThresholdBadge", "pct", strconv.Itoa(model.EffectiveCandidateMinPercent(d.relay.CandidateMinPercent)))).Style(trayCaption)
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
							dot(s.Hex("#c2410c"))
							ui.Text("Claude").Style(trayFamilyName)
						} else {
							dot(s.Hex("#4338ca"))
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
		text, tone = poolRemaining(slot)+"%", s.LightDark(s.Hex("#065f46"), s.Hex("#10b981"))
		ratio := slot.Remaining / slot.Capacity
		if ratio < .30 {
			tone = s.Palette.Danger
		} else if ratio < .70 {
			tone = s.LightDark(s.Hex("#92400e"), s.Hex("#f59e0b"))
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
	if model.ResolveBaseAccountTier(acc, snapshot) == model.TierEnterprise {
		return model.TierEnterprise
	}
	plan, _, _ := model.ResolveEffectivePlanTier(acc, snapshot)
	return strings.ReplaceAll(plan, "_", " ")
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
		tierBadge(d.tier(*acc))
		q, found := d.quotas[acc.ID]
		text, tone := v.hostRemaining(*acc, &q, found)
		ui.Text(text).Style(trayCaption, s.TextColor(tone), s.SingleLine(true), s.MaxWidth(144)).TooltipTruncated()
	})
}

func tierBadge(tier string) {
	color := traySecondary
	switch tier {
	case model.TierPro:
		color = s.LightDark(s.Hex("#4338ca"), s.Hex("#818cf8"))
	case "ULTRA 5X":
		color = s.LightDark(s.Hex("#92400e"), s.Hex("#fbbf24"))
	case "ULTRA 20X":
		color = s.LightDark(s.Hex("#6b21a8"), s.Hex("#c084fc"))
	}
	ui.Text(tier).Style(s.TextColor(color), s.Background(color.Alpha(.12)), s.NoShrink(true), s.FontSize(10), s.FontWeight(s.Semibold), s.Padding(1, 5), s.Radius(5))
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
