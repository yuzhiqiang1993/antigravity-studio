package accounts

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (v *page) runtimeLabel(e *entry, family string) (string, bool) {
	if e.Disabled {
		return "", false
	}
	activity := v.serving.Get()
	for _, a := range activity.assignments {
		group := a.SchedulingGroup
		if group == "" {
			group = a.Family
		}
		if !strings.EqualFold(group, family) {
			continue
		}
		if a.ServingAccountID == a.HostAccountID || a.HostAccountID != e.ID && a.ServingAccountID != e.ID {
			continue
		}
		strategy := v.relayStrategy(a, family)
		if strategy == "" {
			continue
		}
		if a.ServingAccountID == e.ID {
			if strategy == model.StrategyResetFirst {
				return v.T("accountsBadgeExpiringServing"), true
			}
			return v.T("accountsBadgeRelayServing"), true
		}
		if a.HostAccountID == e.ID && a.ServingAccountID != e.ID {
			switch a.SuspendedReason {
			case model.SuspendedReasonRateLimited:
				return v.T("accountsBadgeSuspendedRateLimitedLabel"), false
			case model.SuspendedReasonQuotaLow:
				return v.T("accountsBadgeSuspendedQuotaLowLabel"), false
			case model.SuspendedReasonPreemptive:
				return v.T("accountsBadgeSuspendedPreemptiveLabel"), false
			default:
				return v.T("accountsBadgeSuspendedFailoverLabel"), false
			}
		}
	}
	if scopes := activity.cooldown[e.ID]; slices.Contains(scopes, family) || slices.Contains(scopes, "*") {
		return v.T("accountsBadgeSuspendedRateLimitedLabel"), false
	}
	for _, row := range v.sessionsFor(e, family) {
		if row.strategy == model.StrategyRoundRobin || row.strategy == "SWRR" {
			return v.T("accountsBadgeRoundRobinPool"), true
		}
	}
	if e.NeedsAICodeReauth {
		return v.T("accountsBrowserReauth"), false
	}
	if family == claude {
		return v.providerLabel(e.ClaudeStatus), e.ClaudeStatus == model.ProviderStatusAvailable
	}
	if e.GeminiStatus == model.ProviderStatusRestricted || e.GeminiStatus == model.ProviderStatusRateLimited {
		return v.providerLabel(e.GeminiStatus), false
	}
	return "", false
}

// 保留的接力关系只有在当前族、主号与承载账号同时匹配在途请求时才有运行徽章。
func (v *page) relayStrategy(a model.RelayServingAssignment, family string) string {
	d := v.data.Get()
	if d == nil {
		return ""
	}
	var serving *entry
	var host string
	for _, e := range d.accounts {
		switch e.ID {
		case a.HostAccountID:
			host = norm(e.Profile.Email)
		case a.ServingAccountID:
			serving = e
		}
	}
	if host != "" && serving != nil {
		for _, row := range v.sessionsFor(serving, family) {
			if row.host == host && (row.strategy == model.StrategyFailoverRelay || row.strategy == model.StrategyResetFirst) {
				return row.strategy
			}
		}
	}
	return ""
}

func (v *page) sessionBadge(bound []accountSession) {
	count := strconv.Itoa(len(bound))
	label := v.T("accountsBadgeSessionBound", "count", count)
	tip := v.T("accountsBadgeSessionBoundTooltip", "count", count)
	if !v.Private {
		if len(bound) == 1 {
			tip = cmp.Or(bound[0].title, bound[0].id)
		} else {
			for _, row := range bound[:min(5, len(bound))] {
				title := []rune(cmp.Or(row.title, row.id))
				tip += "\n• " + string(title[:min(30, len(title))])
			}
			if len(bound) > 5 {
				tip += "\n" + v.T("accountsBadgeSessionBoundMore", "count", count)
			}
		}
	}
	ui.ButtonBase().Style(s.Height(18), s.Gap(4), s.Radius(9), s.Padding(0, 6), s.FontWeight(s.Semibold), s.FontSize(10), s.MinWidth(0), s.Shrink(1),
		s.TextColor(func() s.Color { return kit.Colors().VariantText }), s.Background(func() s.Color { return kit.Colors().SecondaryContainer.Alpha(.6) }),
		s.Hover(s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.12))), feedback).Label(label).Tooltip(tip + "\n" + v.T("accountsClickToViewSession")).OnClick(func() { v.OpenSession(bound[0].id) }).Children(func() {
		kit.Icon("link-2", 10)
		ui.Text(label).Style(s.SingleLine(true))
	})
}

// 只展示快照返回的真实模型。
func visibleFeatureModel(m model.ModelQuotaInfo, family string, orderedModels bool) bool {
	id := norm(m.ID)
	if id == "" || m.IsInternal || m.IsDeprecated || strings.HasSuffix(id, "-weekly") || strings.HasSuffix(id, "-5h") || strings.HasSuffix(id, "-tiered") || strings.HasPrefix(id, "model_placeholder_") || orderedModels && m.AgentSortOrder == nil {
		return false
	}
	group := norm(value(m.Family))
	if group == "gpt" || group == "3p" {
		group = claude
	}
	return group == family || group == "" && strings.Contains(id, family)
}

// 同名思考档位合并，一个可用档位即可保留该项。
func modelNames(q *model.AccountQuotaSnapshot, family string) ([]string, int) {
	var ordered []string
	available := map[string]bool{}
	orderedModels := slices.ContainsFunc(q.Models, func(m model.ModelQuotaInfo) bool { return m.AgentSortOrder != nil })
	for _, m := range q.Models {
		if !visibleFeatureModel(m, family, orderedModels) {
			continue
		}
		id := norm(m.ID)
		name := model.StripDisplayLevelSuffix(m.DisplayName)
		if name == "" || name == m.ID {
			name = model.CapabilityModelBaseKey(id)
		}
		if name == "" {
			continue
		}
		if _, exists := available[name]; !exists {
			ordered = append(ordered, name)
		}
		available[name] = available[name] || !m.Disabled && !strings.HasSuffix(id, "-disabled")
	}
	var names []string
	for _, name := range ordered {
		if available[name] {
			names = append(names, name)
		}
	}
	return names, len(ordered) - len(names)
}

func (v *page) identity(e *entry, pref preferences) {
	ui.Row().Style(line, s.Height(24), s.Gap(6)).Children(func() {
		if e.IsPinned {
			kit.Icon("pin", 12).Style(s.TextColor(s.Palette.Accent)).Tooltip(v.T("accountsUnpinAccount"))
		}
		if !pref.runtime {
			ui.DynamicOn(v.tab.Get, func(tab int) { v.statusDot(e, tab) })
		}
		email := cmp.Or(e.Profile.Email, e.ID)
		text := s.Of(s.SingleLine(true), s.MinWidth(0), s.Shrink(1), s.FontWeight(s.Semibold), s.FontSize(14), s.When(pref.compact, s.FontSize(13)))
		ui.Row().Style(stretch).Children(func() {
			ui.Show(v.batch, func() { v.batchCardCheck(e, v.Mask(email), text) }, func() { v.emailButton(email, text) })
		})
		if e.Disabled {
			ui.Text(v.T(disabledKey)).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.Padding(2, 6), s.Radius(5),
				s.SingleLine(true), s.MaxWidth(104), kit.StatusTone(warn), s.BorderWidth(1)).Tooltip(v.T("accountsDisabledTooltip"))
		}
		if e.login != "" {
			key := "accountsHostBadgeCurrent"
			if pref.compact || len([]rune(v.T(key))) > 12 {
				key = "accountsHostBadgeCurrentShort"
			}
			ui.Row().Style(s.Height(20), s.Radius(4), s.Padding(0, 6), s.BorderWidth(1), s.BorderColor(good.Alpha(.32)), s.Background(good.Alpha(.10)), s.NoShrink(true)).Tooltip(e.login).Children(func() {
				ui.Text(v.T(key)).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(good), s.LetterSpacing(.25), s.SingleLine(true))
			})
		}
		if pref.tier && e.tierLabel != "" && e.issue != "accountsBadgeExpired" {
			v.tierBadge(e, pref.compact)
		}
	})
}

// 同前缀的账号常靠 @ 前的尾号区分。先缩短用户名中段，再省略过长的域名。
func accountAddress(display string, text s.Attr) {
	user, domain, ok := strings.Cut(display, "@")
	ui.Row().Style(s.MinWidth(0), s.Shrink(1), s.Gap(0), s.Align(s.Center)).Children(func() {
		ui.Text(user).Style(text).TruncateMiddle()
		if ok {
			ui.Text("@"+domain).Style(text, s.Shrink(.65), s.TextColor(s.Palette.TextMuted), s.FontWeight(s.Medium))
		}
	})
}

func (v *page) emailButton(email string, text s.Attr) {
	copied := ui.NewSignal(false)
	c := ui.Current()
	var cancel func()
	disposed := false
	ui.OnCleanup(func() {
		disposed = true
		if cancel != nil {
			cancel()
		}
	})
	display := v.Mask(email)
	ui.ButtonBase().Group().Label(display).Tooltip(v.T("accountsEmailTooltip", "email", display)).Style(s.Shrink(1), s.MinWidth(0), s.MaxWidth(s.Fill), s.Gap(4), s.Padding(2, 4), s.Margin(0, 0, 0, -4), s.Radius(6),
		s.Hover(s.Background(s.Palette.Text.Alpha(.06))), s.FocusVisible(s.Background(s.Palette.Text.Alpha(.06))), feedback).OnClick(func() {
		if email == "" {
			v.Toast(v.T("commonCopyEmpty"))
			return
		}
		kit.WriteClipboardThen(c, email, func(err error) {
			if disposed {
				return
			}
			if err != nil {
				v.Toast(v.T("commonCopyFailed"))
				return
			}
			v.Toast(v.T("accountsEmailCopiedNotice"))
			copied.Set(true)
			if cancel != nil {
				cancel()
			}
			cancel = c.After(1200*time.Millisecond, func() { copied.Set(false) })
		})
	}).Children(func() {
		accountAddress(display, text)
		ui.Show(copied, func() { kit.Icon("check", 12).Style(s.TextColor(good)) }, func() {
			kit.Icon("copy", 12).Style(s.TextColor(s.Palette.TextMuted), s.Opacity(0), s.GroupHover(s.Opacity(.85)), s.GroupFocusWithin(s.Opacity(.85)), feedback)
		})
	})
}

func (v *page) status(e *entry, tab int, compact bool) {
	family := []string{"Gemini", "Claude"}[tab]
	label := v.T("accountsModelFamily", "label", family)
	w := e.windows[tab]
	ui.Row().Style(line, s.Gap(6), s.Height(24)).Children(func() {
		ui.ButtonBase().Style(s.MinWidth(0), s.Shrink(1), s.TextColor(s.Palette.Text), s.Hover(s.TextColor(s.Palette.Accent)), s.When(kit.MotionEnabled, s.Pressed(s.Scale(.98))), feedback).
			Label(v.T("accountsAnomalyViewDetails")).Tooltip(v.T("accountsAnomalyViewMoreHint")).OnClick(func() { v.details(e, tab) }).Children(func() {
			ui.Text(label).Style(s.SingleLine(true), s.FontSize(14), s.When(compact, s.FontSize(12.5)), s.FontWeight(s.Bold), s.When(w.five == nil && w.week == nil, s.TextColor(s.Palette.TextMuted)))
		})
		ui.Box().Style(s.MarginLeft(4), s.NoShrink(true)).Children(func() { v.statusDot(e, tab) })
		kit.Spacer()
		ui.Dynamic(func() {
			if bound := v.boundSessions(e, strings.ToLower(family)); len(bound) > 0 {
				v.sessionBadge(bound)
			}
			name, active := v.runtimeLabel(e, strings.ToLower(family))
			if name == "" {
				return
			}
			color := warn
			if active {
				color = kit.TitleColor()
			}
			ui.Row().Style(s.Height(18), s.Gap(4), s.MaxWidth(s.Percent(52)), s.Radius(9), s.Padding(0, 6), s.BorderWidth(1), s.TextColor(color), s.Background(color.Alpha(.08)), s.BorderColor(color.Alpha(.3))).Tooltip(name).Children(func() {
				if active {
					dot(5, color)
				}
				ui.Text(name).Style(s.SingleLine(true), s.FontWeight(s.Semibold), s.FontSize(10))
			})
		})
	})
}

func (v *page) statusDot(e *entry, tab int) {
	w := e.windows[tab]
	state := ui.NewMemo(func() string {
		if e.issue != "" {
			return e.issue
		}
		if e.Disabled {
			return "accountsDisabled"
		}
		if v.sessionCount(e, []string{gemini, claude}[tab]) > 0 {
			return "accountsModelUsing"
		}
		if w.five == nil && w.week == nil || v.refreshing.Get()[e.ID].LastError != "" {
			return "accountsModelUnknown"
		}
		for _, b := range []*model.ModelQuotaInfo{w.five, w.week} {
			if at := b.ResetUnix(); at > 0 && at <= v.clock.Get() {
				return "accountsModelUnknown"
			}
		}
		if w.depleted {
			return "accountsModelExhausted"
		}
		return "accountsModelAvailable"
	})
	ui.DynamicOn(state.Get, func(key string) {
		color := s.Palette.TextMuted
		switch key {
		case "accountsModelUsing":
			color = familyAccent(tab)
		case "accountsModelAvailable":
			color = good
		case disabledKey:
			color = warn
		default:
			if e.issue != "" {
				color = bad
			}
		}
		button := ui.Box()
		if tab == 1 {
			button.Role(ui.RoleButton).Focusable().OnClick(func() { v.openJob(true, e.ID) }).Style(s.Cursor(s.CursorPointer), s.When(kit.MotionEnabled, s.Hover(s.Scale(1.05)), s.Pressed(s.Scale(.95))), feedback)
		}
		label := []string{"Gemini", "Claude"}[tab] + " · " + v.T(key)
		button.Style(s.Width(20), s.Height(20), s.NoShrink(true)).Label(label).Tooltip(label).Draw(func(p *ui.Painter, r ui.Rect) {
			paintStatus(p, r, color, key == "accountsModelUsing")
		})
	})
}

func (v *page) features(e *entry, tab int, pref preferences) {
	if pref.features == "accountsCardViewFeatureHidden" || e.quota == nil {
		return
	}
	names, restricted := modelNames(e.quota, []string{gemini, claude}[tab])
	all := pref.features == "accountsCardViewFeatureAll"
	if len(names)+restricted == 0 && !all {
		return
	}
	ui.Row().Style(line, s.Wrap(true), s.Padding(2, 0, 0, 0), s.GapX(6), s.GapY(4)).Children(func() {
		chip := func(label, tip string, color s.Color) {
			ui.ButtonBase().Style(chipStyle, s.Height(22), s.Padding(0, 8), s.MaxWidth(s.Fill), s.When(all, s.Height(21), s.Padding(0, 6)), s.FontSize(11)).Label(label).Tooltip(tip).OnClick(func() { v.details(e, tab) }).Children(func() {
				dot(6, color)
				ui.Text(label).Style(s.SingleLine(true))
			})
		}
		if all {
			for _, name := range names {
				chip(name, name, good)
			}
			if len(names)+restricted == 0 {
				kit.Muted(v.T("accountsNoFeatureModels"))
				return
			}
			if restricted == 0 {
				return
			}
		}
		count := strconv.Itoa(len(names))
		label, color := v.T("accountsFeatureSummaryAvailable", "count", count), good
		if restricted > 0 {
			label, color = v.T("accountsFeatureSummaryMixed", "ok", count, "issue", strconv.Itoa(restricted)), warn
			if len(names) == 0 || all {
				label, color = v.T("accountsFeatureSummaryUnavailable", "count", strconv.Itoa(restricted)), bad
			}
		}
		chip(label, strings.Join(append([]string{label}, names...), "\n"), color)
	})
}

func (v *page) assets(e *entry, pref preferences) {
	hasProxy := pref.proxy && !v.Private && e.ProxyConfig != nil && e.ProxyConfig.Enabled
	count := ui.NewMemo(func() int {
		if !pref.tickets || e.quota == nil {
			return -1
		}
		active, claimable := 0, 0
		for _, ticket := range e.quota.BankedResets {
			if validTicket(ticket, v.clock.Get()) {
				active += ticket.RemainingCount
				if ticket.Claimable {
					claimable += ticket.RemainingCount
				}
			}
		}
		if active == 0 {
			return -1
		}
		return claimable
	})
	ui.Show(func() bool { return hasProxy || count.Get() >= 0 || v.proxyRiskCount(e.ID) > 0 }, func() {
		ui.Row().Style(line, s.Wrap(true), s.Gap(6)).Children(func() {
			style := s.Of(chipStyle, s.Height(19), s.Gap(4), s.Radius(6), s.Padding(0, 6), s.FontSize(10.5), s.FontWeight(s.Semibold))
			ui.Show(func() bool { return v.proxyRiskCount(e.ID) > 0 }, func() {
				label := func() string { return v.T("accountsProxyRiskBadge", "count", strconv.Itoa(v.proxyRiskCount(e.ID))) }
				ui.ButtonBase().Style(style, s.TextColor(warn), s.Background(warn.Alpha(.10)), s.BorderColor(warn.Alpha(.34))).Label(label).Tooltip(v.T("accountsProxyRiskFixAction")).OnClick(func() { v.proxy(e) }).Children(func() { kit.Icon("triangle-alert", 11); ui.Text(label) })
			})
			ui.Show(func() bool { return count.Get() >= 0 }, func() {
				label := func() string { return v.T("accountsBankedResetBadge", "count", strconv.Itoa(count.Get())) }
				ui.ButtonBase().Style(style, s.TextColor(warn), s.Background(warn.Alpha(.07)), s.BorderColor(warn.Alpha(.25))).Label(label).Tooltip(v.T("accountsBankedResetAction")).OnClick(func() { v.tickets(e) }).Children(func() { kit.Icon("ticket", 11); ui.Text(label) })
			})
			if hasProxy {
				label := fmt.Sprintf("%s %d", strings.ToUpper(e.ProxyConfig.Protocol), e.ProxyConfig.Port)
				ui.ButtonBase().Style(style, s.TextColor(kit.TitleColor), s.Background(func() s.Color { return kit.Colors().Container.Alpha(.75) }), s.BorderColor(s.Palette.Accent.Alpha(.25))).Label(v.T("accountsProxyConfigTitle")).Tooltip(v.T("accountsProxyConfigTitle")).OnClick(func() { v.proxy(e) }).Children(func() { kit.Icon("network", 11); ui.Text(label) })
			}
		})
	})
	if v.Private || pref.note == "accountsCardViewNoteHidden" {
		return
	}
	note := oneLine(value(e.CustomNote))
	if note == "" {
		if pref.note != "accountsCardViewNoteAlways" {
			return
		}
		note = v.T("accountsBeltEmptyNotePlaceholder")
	}
	ui.ButtonBase().Style(chipStyle, s.Justify(s.Start), s.Width(s.Fill), s.Height(27), s.Padding(0, 10), s.FontSize(11.5), s.TextColor(s.Palette.TextMuted),
		s.When(pref.compact, s.Height(24), s.FontSize(11)), s.Hover(s.TextColor(s.Palette.Text), s.BorderColor(s.Palette.TextMuted))).Label(note).Tooltip(note).OnClick(func() { v.editTags(e) }).Children(func() { ui.Text(note).Style(stretch, s.SingleLine(true)) })
}

func (v *page) tagChips(e *entry, compact bool) {
	limit := 3
	if compact {
		limit = 2
	}
	ui.Row().Style(line, s.Gap(6), s.Overflow(s.Clip)).Children(func() {
		for _, tag := range e.Tags[:min(limit, len(e.Tags))] {
			ui.ButtonBase().Style(chipStyle, s.Height(21), s.MaxWidth(112), s.Shrink(1), s.MinWidth(0), s.Padding(0, 6), s.Gap(2), s.FontSize(11)).Label(tag).Tooltip(tag).OnClick(func() { v.editTags(e) }).Children(func() {
				ui.Text("#").Style(s.TextColor(s.Palette.Accent))
				ui.Text(oneLine(tag)).Style(s.SingleLine(true), s.MinWidth(0)).TruncateMiddle()
			})
		}
		if len(e.Tags) > limit {
			ui.Text(fmt.Sprintf("+%d", len(e.Tags)-limit)).Style(s.NoShrink(true), s.FontSize(11), s.Font("monospace"), s.TextColor(s.Palette.TextMuted)).Tooltip(strings.Join(e.Tags, " · "))
		}
	})
}

func (v *page) diagnostics(w windows, tab int) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.FontSize(11), s.TextColor(func() s.Color { return kit.Colors().VariantText })).Tooltip(v.T("accountsQuotaUrgencyHint")).Children(func() {
		ui.Divider()
		ui.Text(v.T("accountsQuotaDebugScores")).Style(s.FontSize(10), s.FontWeight(s.Medium))
		ui.Row().Style(line, s.Height(20)).Children(func() {
			for i, key := range []string{"accountsQuotaScoreGroup", "accountsWeeklyUrgencyScore", "accountsFiveHourUrgencyScore", "accountsCombinedUrgencyScore"} {
				ui.Text(v.T(key)).Style(stretch, s.SingleLine(true), s.When(i != 0, s.TextAlign(s.End))).Tooltip(v.T(key))
			}
		})
		ui.Row().Style(line, s.Height(20)).Children(func() {
			ui.Text([]string{"Gemini", "Claude"}[tab]).Style(stretch, s.FontWeight(s.Medium))
			for i := range 3 {
				ui.Text(func() string {
					now := v.clock.Get()
					value := []float64{score(w.week, now, 86400), score(w.five, now, 3600), w.urgency(now)}[i]
					return scoreText(value)
				}).Style(stretch, s.Font("monospace"), s.TextAlign(s.End), s.When(i == 2, s.FontWeight(s.Bold)))
			}
		})
	})
}
