package accounts

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func issueText(issue string) [2]string {
	switch issue {
	case "accountsBadgeExpired":
		return [2]string{"accountsAnomalyExpiredSummary", "accountsAnomalyExpiredSuggestion"}
	case "accountsBadgeRestricted":
		return [2]string{"accountsAnomalyRestrictedSummary", "accountsAnomalyRestrictedSuggestion"}
	case "accountsBadgeSuspendedAccount":
		return [2]string{"accountsAnomalySuspendedSummary", "accountsAnomalySuspendedSuggestion"}
	case "accountsBadgeNoLicense":
		return [2]string{"accountsAnomalyNoLicenseSummary", "accountsAnomalyNoLicenseSuggestion"}
	case "accountsBadgeRegionUnsupported":
		return [2]string{"accountsAnomalyRegionSummary", "accountsAnomalyRegionSuggestion"}
	default:
		return [2]string{"accountsAnomalyErrorSummary", "accountsAnomalyErrorSuggestion"}
	}
}

func (v *page) providerLabel(status string) string {
	switch status {
	case model.ProviderStatusAvailable:
		return v.T("claudeScreeningStatusAvailable")
	case model.ProviderStatusRateLimited:
		return v.T("claudeScreeningStatusRateLimited")
	case model.ProviderStatusRestricted:
		return v.T("claudeScreeningStatusRestricted")
	default:
		return v.T("claudeScreeningStatusUntested")
	}
}

func scoreText(score float64) string {
	if score < 0 {
		return "—"
	}
	return fmt.Sprintf("%.1f", score)
}

func (v *page) scores(w windows, now int64) string {
	return fmt.Sprintf("%s %s   %s %s   %s %s", v.T("accountsFiveHourUrgencyScore"), scoreText(score(w.five, now, 3600)), v.T("accountsWeeklyUrgencyScore"), scoreText(score(w.week, now, 86400)), v.T("accountsCombinedUrgencyScore"), scoreText(w.urgency(now)))
}

func (v *page) details(e *entry, tab int) {
	v.openDialog(sheetOptions{
		title:    v.T("accountsMenuQuota"),
		subtitle: v.Mask(e.Profile.Email),
		icon:     "gauge",
		width:    640,
		footer: func(d *sheet) {
			busy := func() bool { return v.Busy("refresh:"+e.ID) || v.refreshing.Get()[e.ID].IsRefreshing }
			size := ui.Current().Size()
			ui.DynamicOn(func() bool { return size.Get().Width < 680 }, func(narrow bool) {
				secondaryAction := func(key, icon string, click func()) ui.Element {
					if narrow {
						return kit.IconButton(icon, v.T(key), click)
					}
					return kit.DialogQuietButton(v.T(key), icon, click)
				}
				secondaryAction("accountsBrowserReauth", "log-in", func() { v.authorize(e, false) })
				secondaryAction("accountsCheckAvailabilityMenuLabel", "shield-check", func() { v.check(e) }).Disabled(busy)
				if e.quota != nil && len(e.quota.BankedResets) > 0 {
					secondaryAction("accountsBankedResetAction", "ticket", func() { v.tickets(e) })
				}
			})
			kit.Spacer()
			kit.DialogOutlineButton(v.T("commonClose"), "", d.close)
			kit.DialogPrimaryButton(v.T("accountsAnomalyRefreshAccount"), "refresh-cw", func() { d.close(); v.refreshSingle(e) }).Disabled(busy)
		},
	}, func(d *sheet) {
		d.profileSummaryCard(e)
		if e.issue != "" {
			info := resolveAnomalyView(e)
			ui.Row().Style(kit.DialogBannerStyle(info.tone), s.Align(s.Center)).Children(func() {
				kit.Icon(info.icon, 16).Style(s.TextColor(info.tone))
				ui.Column().Style(stretch, s.Gap(2)).Children(func() {
					ui.Text(v.T(info.titleKey)).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(info.tone))
					ui.Text(v.T(issueText(e.issue)[0])).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.MaxLines(2))
				})
				kit.DialogOutlineButton(v.T("accountsAnomalyViewDetails"), "", func() { v.anomalyDialog(e) }).Style(s.Height(26), s.Padding(0, 10), s.FontSize(11))
			})
		}
		ui.Show(func() bool { return v.refreshTip(e) != "" }, func() {
			ui.Row().Style(kit.DialogSoftCardStyle, s.Align(s.Start), s.Gap(8)).Children(func() {
				kit.Icon("clock", 14).Style(s.TextColor(s.Palette.TextMuted), s.MarginTop(2))
				ui.Text(func() string { return v.refreshTip(e) }).Style(stretch, s.FontSize(11.5), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted))
			})
		})
		v.loadValues()
		if e.quota == nil {
			ui.Column().Style(kit.DialogSoftCardStyle, s.Align(s.Center), s.Padding(20, 16)).Children(func() {
				kit.Muted(v.T("accountsPoolNoQuotaSnapshot"))
			})
			return
		}
		for _, index := range []int{tab, 1 - tab} {
			d.windowDetails(e, index)
		}
		if v.data.Peek().developer {
			kit.Muted(v.T("accountsQuotaUrgencyHint"))
		}
		d.modelDetails(e.quota)
	})
}

func (d *sheet) profileSummaryCard(e *entry) {
	hasMeta := e.tierLabel != "" || e.login != "" || !d.Private && (e.Profile.Name != "" || len(e.Tags) > 0 || value(e.CustomNote) != "")
	if !hasMeta {
		return
	}
	ui.Column().Style(kit.DialogSoftCardStyle).Children(func() {
		ui.Row().Style(line, s.Wrap(true)).Children(func() {
			if !d.Private && e.Profile.Name != "" {
				ui.Text(e.Profile.Name).Style(s.MaxWidth(s.Fill), short, s.FontWeight(s.Semibold)).TruncateMiddle().TooltipTruncated()
			}
			if e.tierLabel != "" {
				d.tierBadge(e, false)
			}
			if e.login != "" {
				ui.Text(d.T("accountsHostBadgeCurrent")+" · "+e.login).Style(s.Padding(2, 8), s.Radius(99), s.FontSize(10.5),
					s.FontWeight(s.Medium), s.Background(s.Palette.Accent.Alpha(.12)), s.TextColor(kit.TitleColor))
			}
		})
		if !d.Private && len(e.Tags) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
				for _, tag := range e.Tags {
					ui.Text(tag).Style(s.Padding(2, 8), s.Radius(99), s.FontSize(11), s.BorderWidth(1),
						s.BorderColor(s.Palette.Border.Alpha(.55)), s.Background(func() s.Color { return kit.Colors().Surface }),
						s.TextColor(s.Palette.TextMuted), s.MaxWidth(s.Fill), s.SingleLine(true)).TruncateMiddle().TooltipTruncated()
				}
			})
		}
		if note := value(e.CustomNote); !d.Private && note != "" {
			ui.Text(note).Style(s.FontSize(12), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted), s.MaxLines(4)).TooltipTruncated()
		}
	})
}

func (d *sheet) windowDetails(e *entry, index int) {
	family := []string{gemini, claude}[index]
	status := []string{e.GeminiStatus, e.ClaudeStatus}[index]
	tone := s.Palette.TextMuted
	if status == model.ProviderStatusAvailable {
		tone = good
	} else if status == model.ProviderStatusRestricted {
		tone = bad
	} else if status == model.ProviderStatusRateLimited {
		tone = warn
	}
	ui.Column().Style(kit.DialogCardStyle).Children(func() {
		ui.Row().Style(line).Children(func() {
			dot(8, familyAccent(index))
			ui.Text(d.T("accountsModelFamily", "label", []string{"Gemini", "Claude"}[index])).Style(stretch, s.FontSize(13.5), s.FontWeight(s.Semibold))
			ui.Text(d.providerLabel(status)).Style(s.Padding(2, 8), s.Radius(99), s.FontSize(11), s.FontWeight(s.Medium),
				s.Background(tone.Alpha(.12)), s.TextColor(tone))
		})
		list := service.ControlQuotaWindows(e.quota, family)
		if len(list) == 0 {
			kit.Muted(d.T("accountsNoQuotaData"))
			return
		}
		for _, q := range list {
			d.windowRow(q)
			d.showPace(d.windowPace(e, activityKey{e.ID, family}, &q))
		}
		for _, b := range []*model.ModelQuotaInfo{e.windows[index].five, e.windows[index].week} {
			if b == nil {
				continue
			}
			ui.Dynamic(func() {
				if val := d.windowValue(activityKey{e.ID, family}, b); val != "" {
					label := "accountsQuotaFiveHourShort"
					if b.Window == model.QuotaWindowWeekly {
						label = "accountsQuotaWeeklyShort"
					}
					kit.Muted(d.T(label) + " · " + val)
				}
			})
		}
		if d.data.Peek().developer && !e.quota.IsError && !e.quota.IsForbidden {
			kit.Muted(d.scores(e.windows[index], d.clock.Peek()))
		}
	})
}

func (d *sheet) windowRow(q model.ModelQuotaInfo) {
	label := d.T("accountsQuotaFiveHour")
	if q.Window == model.QuotaWindowWeekly {
		label = d.T("accountsQuotaWeekly")
	}
	rem := q.DisplayRemaining()
	barColor := quotaColor(rem)
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Row().Style(line).Children(func() {
			ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Medium))
			ui.Text(q.ID).Style(stretch, secondary, s.Font("monospace"), s.FontSize(11)).Tooltip(q.ID)
			if q.Disabled {
				kit.Muted(d.T("accountsModelDisabled"))
				return
			}
			ui.Text(quotaPercent(rem)).Style(s.Font("monospace"), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(barColor))
			if at := q.ResetUnix(); at > 0 {
				kit.Muted(time.Unix(at, 0).Format("01/02 15:04"))
			} else {
				kit.Muted("—")
			}
		})
		if !q.Disabled {
			ui.Box().Style(s.Width(s.Fill), s.Height(5), s.Radius(3), s.Overflow(s.Clip),
				s.Background(s.Palette.Border.Alpha(.35))).Children(func() {
				ui.Box().Style(s.Height(5), s.Radius(3), s.Width(s.Percent(float32(max(0, min(1, rem))*100))), s.Background(barColor))
			})
		}
	})
}

func (d *sheet) modelDetails(q *model.AccountQuotaSnapshot) {
	ui.Column().Style(kit.DialogCardStyle).Children(func() {
		ui.Text(d.T("accountsCardViewFeatureModels")).Style(s.FontSize(13.5), s.FontWeight(s.Semibold))
		if len(q.Models) == 0 {
			kit.Muted(d.T("accountsNoFeatureModels"))
			return
		}
		for _, m := range q.Models {
			if m.IsInternal || m.ID == "" {
				continue
			}
			statusText, statusColor := d.T("accountsModelUnknown"), s.Palette.TextMuted
			switch {
			case m.Disabled || m.IsDeprecated:
				statusText = d.T("accountsModelDisabled")
			case m.IsExhausted:
				statusText, statusColor = d.T("accountsModelExhausted"), warn
			case q.ModelAvailabilities[m.ID] == model.ModelAvailabilityOperational:
				statusText, statusColor = d.T("accountsModelAvailable"), good
			case q.ModelAvailabilities[m.ID] == model.ModelAvailabilityCongested || q.ModelAvailabilities[m.ID] == model.ModelAvailabilityHighTraffic:
				statusText, statusColor = d.providerLabel(model.ProviderStatusRateLimited), warn
			}
			ui.Row().Style(line, s.Padding(4, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.28))).Children(func() {
				name := m.DisplayName
				if name == "" {
					name = m.ID
				}
				ui.Text(name).Style(stretch, short, s.FontSize(12.5)).TruncateMiddle().Tooltip(m.ID)
				ui.Text(statusText).Style(s.Padding(2, 7), s.Radius(99), s.FontSize(10.5), s.FontWeight(s.Medium),
					s.Background(statusColor.Alpha(.11)), s.TextColor(statusColor))
			})
		}
	})
}

func trustedValidationLink(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "accounts.google.com" || host == "myaccount.google.com" || host == "g.co" && strings.HasPrefix(u.Path, "/verify/")
}

func (v *page) debug(e *entry) {
	endpoints := []string{"loadCodeAssist", "retrieveUserQuotaSummary", "fetchAvailableModels", "streamGenerateContent"}
	hints := map[string]string{"loadCodeAssist": "accountsDebugApiHintLoadCodeAssist", "retrieveUserQuotaSummary": "accountsDebugApiHintRetrieveUserQuotaSummary", "fetchAvailableModels": "accountsDebugApiHintFetchAvailableModels", "streamGenerateContent": "accountsDebugApiHintStreamGenerateContent"}
	endpoint, modelID := ui.NewSignal(endpoints[0]), ui.NewSignal("")
	output := ui.NewSignal("")
	busy := func() bool { return v.Busy("debug") }
	send := func() {
		svc, id, ep, mid := v.Svc, e.ID, endpoint.Peek(), modelID.Peek()
		var trace []string
		failure := errors.New(v.T("accountsDebugApiFailed"))
		mismatch := errors.New(v.T("accountsDebugApiAccountMismatch"))
		failed, complete := v.T("accountsDebugApiFailed"), v.T("accountsDebugApiComplete")
		output.Set("")
		v.Do("debug", func() error {
			result, err := svc.DebugAccountAPI(id, ep, mid)
			if err != nil || result == nil {
				return failure
			}
			if result.AccountID != id || result.Endpoint != ep {
				return mismatch
			}
			for _, attempt := range result.Attempts {
				trace = append(trace, fmt.Sprintf("%s  %s  ·  HTTP %d  ·  %d ms", attempt.Method, attempt.Endpoint, attempt.StatusCode, attempt.DurationMs))
			}
			if result.Error != "" {
				trace = append(trace, failed)
			} else {
				trace = append(trace, complete)
			}
			return nil
		}, func() { output.Set(strings.Join(trace, "\n")) })
	}
	v.openDialog(sheetOptions{
		title:    v.T("accountsDebugApiTitle"),
		subtitle: v.Mask(e.Profile.Email),
		icon:     "braces",
		width:    560,
		footer: func(d *sheet) {
			kit.DialogOutlineButton(v.T("commonClose"), "", d.close)
			kit.DialogPrimaryButton(v.T("accountsDebugApiSend"), "send", send).Disabled(busy)
		},
	}, func(d *sheet) {
		ui.Column().Style(kit.DialogCardStyle).Children(func() {
			kit.DialogSelect(endpoint, endpoints, nil).Label(v.T("accountsDebugApiEndpoint")).Disabled(busy).OnChange(func() { output.Set("") })
			ui.Text(func() string { return v.T(hints[endpoint.Get()]) }).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Show(func() bool { return endpoint.Get() == "streamGenerateContent" }, func() {
				options := []string{""}
				if e.quota != nil {
					for _, m := range e.quota.Models {
						if !m.IsInternal && !m.Disabled && !m.IsDeprecated && m.ID != "" {
							options = append(options, m.ID)
						}
					}
				}
				kit.DialogSelect(modelID, options, func(id string) string {
					if id == "" {
						return v.T("accountsDebugApiAutoModel")
					}
					return id
				}).Label(v.T("accountsDebugApiModelSelect")).Disabled(busy)
			})
		})
		ui.Show(busy, func() { ui.ProgressBar(-1.0).Label(v.T("accountsDebugApiSending")) })
		ui.Show(func() bool { return output.Get() != "" }, func() {
			ui.Column().Style(kit.DialogSoftCardStyle).Children(func() {
				ui.Text(output).Selectable().Style(s.Font("monospace"), s.FontSize(11.5), s.LineHeight(1.55))
			})
		})
	})
}
