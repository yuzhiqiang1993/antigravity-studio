package relay

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 汇总按已保存的服务快照展示，草稿只影响候选列表。容量权重、阈值扣除、周窗口锁定交给 HUD 汇总。
func (v *page) poolSummary() {
	open := ui.NewSignal(false)
	title := v.T("accountsPoolQuotaOverview")
	anchor := kit.IconButton("chart-pie", title, func() { open.Set(!open.Peek()) }).Expanded(open).Tooltip(v.T("accountsPoolQuotaTooltip"))
	ui.Popover(anchor, open, func(panel ui.Element) {
		panel.Label(title).Style(kit.PopupPanelStyle(), s.Width(394), s.MaxWidth(s.Percent(94)),
			s.MaxHeight(func() s.Length { return s.Px(max(180, ui.Current().Size().Get().Height-100)) }), s.Gap(10), s.Padding(12, 14))
		ui.Row().Style(line, s.NoShrink(true)).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
			kit.Icon("circle-question-mark", 14).Style(s.TextColor(s.Palette.TextMuted)).Tooltip(v.T("accountsPoolQuotaKnownOnly"))
			kit.Spacer()
			ui.Show(func() bool { return v.live.Get().config.Enabled }, func() {
				ui.Text(v.T("accountsPoolQuotaStatusActive")).Style(badge, activeBadge, s.Radius(12))
			}, func() {
				ui.Text(v.T("accountsPoolQuotaStatusPaused")).Style(badge, neutralBadge, s.Radius(12))
			})
			kit.IconButtonSized("x", v.T("commonClose"), 15, func() { open.Set(false) }).Style(s.Size(28), s.NoShrink(true))
		})
		selected := ui.NewSignal(v.family.Peek())
		ui.ScrollView().Scrollbars(false).Style(s.Gap(12), s.MinHeight(0), s.MaxHeight(400)).Children(func() {
			ui.Dynamic(func() {
				live := v.live.Get()
				var families []model.ComposerHUDPoolFamily
				if live.quota != nil {
					families = live.quota.Families
				}
				family := selected.Get()
				if len(families) > 0 && !slices.ContainsFunc(families, func(f model.ComposerHUDPoolFamily) bool { return f.Family == family }) {
					family = families[0].Family
				}
				if len(families) > 0 {
					ui.Row().Style(outline, s.Background(variant), s.Radius(6), s.Padding(2)).Children(func() {
						for _, f := range families {
							label, dot := v.T("accountsWakeTargetGemini"), s.LightDark(s.Hex("#4285f4"), s.Hex("#818cf8"))
							if f.Family == "claude" {
								label, dot = v.T("accountsWakeTargetClaude"), s.LightDark(s.Hex("#d97757"), s.Hex("#fb923c"))
							}
							action(label, s.Of(plain, s.Grow(1), s.Basis(0), s.MinHeight(26), s.Padding(2, 6), s.Gap(4), s.When(family == f.Family, s.Background(s.Palette.Surface), s.TextColor(s.Palette.Text))),
								func() { selected.Set(f.Family) }, func() { ui.Box().Style(s.Size(6), s.Radius(3), s.Background(dot)) }).Checked(family == f.Family)
						}
					})
				}
				if !live.config.Enabled {
					ui.Text(v.T("accountsPoolQuotaPausedBanner")).Style(subtle, outline, neutralBadge, s.Padding(6, 10), s.Radius(8))
				}
				if len(families) == 0 {
					kit.Muted(v.T("accountsPoolNoQuotaSnapshot"))
				}
				for _, f := range families {
					if f.Family != family {
						continue
					}
					key := "accountsPoolQuotaSchedulableCount"
					if f.Available == 1 {
						key = "accountsPoolQuotaSchedulableSingle"
					}
					ui.Row().Style(line, s.Padding(8, 10), s.Background(variant), s.Radius(8), s.FontSize(11)).Children(func() {
						ui.Text(v.T("accountsPoolQuotaSampleCount", "count", strconv.Itoa(f.Members))).Style(flexText)
						if live.config.Enabled {
							ui.Text(v.T(key, "ready", strconv.Itoa(f.Available), "total", strconv.Itoa(f.Members))).Style(mono, s.TextColor(kit.TitleColor))
						}
					})
					v.windowSummary(v.T("accountsPoolQuotaFiveHourEffectiveLabel"), f.FiveHour)
					v.windowSummary(v.T("accountsPoolQuotaWeeklyFullLabel"), f.Weekly)
				}
				v.summaryMembers(family)
			})
		})
		ui.Row().Style(footer, topLine, s.Justify(s.SpaceBetween), s.Gap(4), s.Padding(8, 0, 0)).Children(func() {
			action(v.T("accountsPoolQuotaViewEstimatesLink"), plain, func() { open.Set(false); v.leave("usage") }, func() { kit.Icon("chevron-right", 12).Style(s.Order(1)) })
			action(v.T("accountsPoolQuotaConfigureMembersBtn"), s.Of(plain, s.Gap(4), s.TextColor(kit.TitleColor), s.FontWeight(s.Semibold)),
				func() { open.Set(false); v.tab.Set(poolTab) }, func() { kit.Icon("settings", 12) })
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 6, EdgeMargin: 10, SwallowOutside: true})
}

func (v *page) summaryMembers(family string) {
	members := v.savedMembers()
	ui.Text(v.T("accountsPoolQuotaMembersTitle", "count", strconv.Itoa(len(members)))).Style(topLine, s.Padding(10, 0, 0), small, s.FontSize(11), s.TextColor(secondary))
	if len(members) == 0 {
		return
	}
	ui.List(members, func(m member) string { return m.id }, func(m member, _ ui.ListRow) {
		ui.Row().Style(line, bottomLine, s.Padding(6, 10), s.Gap(6), s.FontSize(11), feedback, s.Hover(s.Background(s.Palette.Accent.Alpha(.08)))).Children(func() {
			ui.Box().Style(s.Size(6), s.Radius(3), s.Background(s.Palette.BorderStrong), s.When(m.host, s.Background(s.Palette.Accent)))
			v.accountName(m, mono)
			v.tierBadge(m, false)
			if !m.hasQuota {
				ui.Text(v.T("accountsPoolQuotaMemberUnsynced")).Style(subtle)
				return
			}
			q := m.gemini
			if family == "claude" {
				q = m.claude
			}
			for i, bucket := range []*model.ModelQuotaInfo{q.five, q.week} {
				key := "accountsPoolQuotaFiveHourLabel"
				if i == 1 {
					key = "accountsPoolQuotaWeeklyLabel"
				}
				ui.Text(v.T(key)+" "+v.quotaText(bucket, false)).Style(mono, s.FontSize(10.5), s.NoShrink(true)).Tooltip(v.quotaText(bucket, true))
			}
		})
	}).EstimatedRowHeight(32).Style(outline, s.Radius(8), s.MaxHeight(196), s.MinHeight(32)).Scrollbars(false)
}

func (v *page) savedMembers() []member {
	live := v.live.Get()
	excluded := make(map[string]bool, len(live.config.ExcludedAccountIDs))
	for _, id := range live.config.ExcludedAccountIDs {
		excluded[id] = true
	}
	var rows []member
	for _, m := range live.members {
		if m.issue == "" && !m.quotaError && !excluded[m.id] {
			rows = append(rows, m)
		}
	}
	slices.SortStableFunc(rows, compareMembers)
	return rows
}

func (v *page) windowSummary(label string, window *model.ComposerHUDPoolWindow) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Row().Style(line, s.Gap(4)).Children(func() {
			ui.Text(label).Style(flexText, s.FontSize(12), s.TextColor(secondary))
			if window == nil || window.Capacity <= 0 {
				kit.Muted("—")
				return
			}
			tip := v.T("accountsPoolQuotaRatioTooltip", "percent", fmt.Sprintf("%.2f", window.Remaining/window.Capacity*100))
			ui.Text(fmt.Sprintf("%.2f%%", window.Remaining)).Style(mono, s.FontWeight(s.Bold), s.FontSize(14), s.TextColor(kit.TitleColor)).Tooltip(tip)
			ui.Text(fmt.Sprintf("/ %g%%", window.Capacity)).Style(mono, subtle).Tooltip(tip)
		})
		if window != nil && window.Capacity > 0 {
			ui.ProgressBar(window.Remaining/window.Capacity).Label(label).Style(s.Height(6), s.Radius(3))
		}
	})
}

func (v *page) tierBadge(m member, large bool) {
	if large && (m.tier == "" || m.issue == "relayDialogStandbyInvalidToken") {
		return
	}
	pill := kit.DrawTierBadge(v.Page, m.tier, !large)
	if m.tier == model.TierUltra || model.IsUltraPlanTier(m.tier) {
		pill.Role(ui.RoleButton).Focusable().Label(kit.TierDisplayText(v.Page, m.tier))
		v.ultraMenu(m, pill)
	}
}

func (v *page) ultraMenu(m member, pill ui.Element) {
	key := "relay.tier." + m.id
	pill.Menu(func(menu *ui.Menu) {
		for _, opt := range []struct{ tier, label string }{
			{model.UltraTier5x, "accountsUltraTier5xOption"},
			{model.UltraTier20x, "accountsUltraTier20xOption"},
			{model.UltraTierAuto, "accountsUltraTierAutoOption"},
		} {
			menu.Item(v.T(opt.label)).Radio(opt.tier == m.ultraTier).OnClick(func() {
				if opt.tier == m.ultraTier {
					return
				}
				svc, id, tier := v.Svc, m.id, opt.tier
				failure := errors.New(v.T("accountsUltraTierSaveFailedNotice", "error", v.T("commonUnknownError")))
				v.Do(key, func() error {
					if err := svc.UpdateAccountUltraTier(id, tier); err != nil {
						return failure
					}
					return nil
				}, func() {
					notice := "accountsUltraTierSavedNotice"
					if tier == model.UltraTierAuto {
						notice = "accountsUltraTierResetAutoNotice"
					}
					v.Toast(v.T(notice, "email", v.displayEmail(m.email), "tier", tier))
					v.reload()
				})
			})
		}
	}).Tooltip(v.T("accountsTierUltraClickToSwitchHint")).Disabled(func() bool { return v.Busy(key) })
}

func (v *page) memberMenu(m member) {
	label := v.T("accountsMoreActionsTooltip")
	ui.ButtonBase().Label(label+" · "+v.displayEmail(m.email)).Tooltip(label).Style(s.Attach(s.AnchorEnd, s.AnchorEnd), s.Right(0), s.Size(20), s.Radius(5),
		s.Opacity(.58), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)), s.FocusVisible(s.Opacity(1)),
		s.Hover(s.Background(s.Palette.Accent.Alpha(.1))), feedback).Children(func() { kit.Icon("ellipsis", 14) }).Menu(func(menu *ui.Menu) {
		menu.Item(v.T("accountsWakeSingleTitle")).Disabled(!m.canWake).OnClick(func() { v.wake.openQuick(m) })
		menu.Item(v.T("claudeScreeningTitle")).Disabled(v.screen.locked()).OnClick(func() { v.screen.only(m.id) })
	})
}

func (b *screening) only(id string) {
	if b.locked() {
		return
	}
	svc, rounds, count := b.Svc, b.rounds.Peek()+1, len(b.modelIDs())
	b.command(func() error {
		current := svc.GetClaudeScreeningProgress()
		if current.IsRunning || current.FinishedCount > 0 {
			return nil
		}
		if _, ok := current.States[id]; !ok {
			current = svc.PrepareClaudeScreening(rounds, count)
		}
		if _, ok := current.States[id]; ok && !current.IsRunning {
			svc.SetAllClaudeScreeningSelected(false)
			svc.ToggleClaudeScreeningAccount(id, true)
		}
		return nil
	}, func() { b.filter.clear(); b.tab.Set(screenTab) })
}
