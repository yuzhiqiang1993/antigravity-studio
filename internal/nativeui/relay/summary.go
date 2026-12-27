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
	anchor := kit.IconButton("chart-pie", title, func() { open.Set(!open.Peek()) }).Tooltip(v.T("accountsPoolQuotaTooltip"))
	ui.Popover(anchor, open, func(panel ui.Element) {
		panel.Label(title).Style(s.Width(384), s.MaxWidth(s.Percent(94)),
			s.MaxHeight(func() s.Length { return s.Px(max(180, ui.Current().Size().Get().Height-84)) }), s.Radius(12), s.Gap(12), s.Padding(14),
			s.Background(func() s.Color { return kit.Colors().High }),
			s.Origin(1, 0), s.When(fullMotion, s.Enter(s.Scale(.97), s.Opacity(0))), transition(150, ui.CubicBezier(0, 0, .58, 1)))
		selected := ui.NewSignal(v.family.Peek())
		ui.ScrollView().Scrollbars(false).Style(s.Gap(12), s.MinHeight(0), s.MaxHeight(440)).Children(func() {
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
				ui.Row().Style(line, s.Wrap(true)).Children(func() {
					ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold))
					if len(families) > 0 {
						ui.Row().Style(outline, s.Background(variant), s.Radius(6), s.Padding(2)).Children(func() {
							for _, f := range families {
								label, dot := v.T("accountsWakeTargetGemini"), s.Hex("#4285f4")
								if f.Family == "claude" {
									label, dot = v.T("accountsWakeTargetClaude"), s.Hex("#d97757")
								}
								action(label, s.Of(plain, s.Padding(2, 6), s.Gap(4), s.When(family == f.Family, s.Background(s.Palette.Surface), s.TextColor(s.Palette.Text))),
									func() { selected.Set(f.Family) }, func() { ui.Box().Style(s.Size(6), s.Radius(3), s.Background(dot)) }).Checked(family == f.Family)
							}
						})
					}
					kit.Spacer()
					kit.Icon("circle-question-mark", 13).Style(s.TextColor(s.Palette.TextMuted)).Tooltip(v.T("accountsPoolQuotaKnownOnly"))
					if live.config.Enabled {
						ui.Text(v.T("accountsPoolQuotaStatusActive")).Style(badge, activeBadge, s.Radius(12))
					} else {
						ui.Text(v.T("accountsPoolQuotaStatusPaused")).Style(badge, neutralBadge, s.Radius(12))
					}
				})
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
		action(v.T("accountsPoolQuotaViewEstimatesLink"), s.Of(plain, s.TextColor(kit.TitleColor), s.Justify(s.SpaceBetween)),
			func() { open.Set(false); v.leave("usage") }, func() { kit.Icon("chevron-right", 12).Style(s.Order(1)) })
		ui.Row().Style(footer, topLine, s.Padding(8, 0, 0)).Children(func() {
			action(v.T("accountsPoolQuotaConfigureMembersBtn"), s.Of(plain, s.Gap(4), s.TextColor(kit.TitleColor), s.FontWeight(s.Semibold)),
				func() { open.Set(false); v.tab.Set(poolTab) }, func() { kit.Icon("settings", 12) })
		})
	}, ui.Placement{Align: s.End, Offset: 8})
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

// 与账号卡共用后端高阶模型归属，徽章仅用于展示，不影响调度或额度准入。
func (v *page) tierBadge(m member, large bool) {
	if large && (m.tier == "accountsTierGroupUnknown" || m.issue == "relayDialogStandbyInvalidToken") {
		return
	}
	label := v.T(m.tier)
	ultra := m.tier == "accountsTierUltra" || m.tier == "accountsTierUltra5x" || m.tier == "accountsTierUltra20x"
	var pill ui.Element
	if ultra {
		pill = ui.ButtonBase().Label(label)
		v.ultraMenu(m, pill)
	} else {
		pill = ui.Row()
	}
	pill.Group().Style(tierLook(m), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Height(19), s.Padding(0, 6.5), s.FontSize(10.5), s.FontWeight(s.Bold), s.LetterSpacing(.15),
		s.BorderWidth(1), s.Radius(5), s.Overflow(s.Clip), s.When(large, s.Height(20), s.FontSize(11), s.Padding(0, 7)), s.When(ultra, s.FontSize(10),
			s.LetterSpacing(.6)), s.When(ultra && large, s.FontSize(10.5), s.Height(21), s.Padding(0, 8))).Children(func() {
		if ultra || m.advanced {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.TranslatePercent(-72, 0), s.Skew(-24, 0), s.Width(s.Percent(140)), s.Height(s.Fill),
				ui.GradientFill(tierSheen), s.When(fullMotion, s.GroupHover(s.TranslatePercent(103, 0))), transition(700, easeOut))
		}
		ui.Text(label).Style(s.SingleLine(true))
	})
}

var tierSheen = ui.LinearGradient{Angle: 114, Stops: []ui.GradientStop{{Color: s.Transparent}, {At: .5, Color: s.Hex("#fff6cc66")}, {At: 1, Color: s.Transparent}}}

func tierSurface(start, end, text, edge, nightStart, nightEnd, nightText, nightEdge string) s.Attr {
	pair := func(day, night string) s.Color { return s.LightDark(s.Hex(day), s.Hex(night)) }
	return s.Of(ui.GradientFill(ui.LinearGradient{Angle: 135, From: pair(start, nightStart), To: pair(end, nightEnd)}), s.TextColor(pair(text, nightText)),
		s.BorderColor(pair(edge, nightEdge)), s.Shadow(s.BoxShadow{Y: 1, Inset: true, Color: s.Hex("#ffffff52")}, s.BoxShadow{Y: 1, Blur: 3, Color: s.Hex("#0f172a17")}))
}

var (
	ultraGold   = tierSurface("#181411", "#422f15", "#fde68a", "#d9a441e0", "#14100b", "#473214", "#fef08a", "#fbbf24d1")
	ultraViolet = tierSurface("#130b24", "#6d28d9", "#f5d0fe", "#c084fce0", "#10091e", "#7c3aed", "#fae8ff", "#d8b4fed9")
	paidPro     = tierSurface("#f6f8ff", "#ced9ff", "#3730a3", "#6366f185", "#39367a", "#23214f", "#c7d2fe", "#818cf885")
	advancedPro = tierSurface("#fffdf5", "#ecc978", "#714708", "#b47c1c9e", "#483715", "#37260e", "#fde08d", "#f5bc4c8f")
	geminiPro   = tierSurface("#f8fafc", "#d5e0eb", "#243b53", "#647d9880", "#475569", "#1e293b", "#e2e8f0", "#94a3b86b")
	enterprise  = tierSurface("#f0f9ff", "#bae6fd", "#075985", "#0284c76b", "#0c4a6e", "#082f49", "#bae6fd", "#38bdf870")
)

func tierLook(m member) s.Attr {
	switch m.tier {
	case "accountsTierUltra20x":
		return ultraViolet
	case "accountsTierUltra5x", "accountsTierUltra":
		return ultraGold
	case "accountsTierEnterprise":
		return enterprise
	case "accountsTierPro":
		if m.advanced {
			return advancedPro
		}
		if m.geminiOnly {
			return geminiPro
		}
		return paidPro
	default:
		return neutralBadge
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
		s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)), s.FocusVisible(s.Opacity(1)),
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
