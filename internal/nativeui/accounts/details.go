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
	v.open("accountsMenuQuota", func(d *sheet) {
		ui.Row().Style(line).Children(func() {
			ui.Text(v.Mask(e.Profile.Email)).Style(stretch, s.FontWeight(s.Semibold))
			if e.tierLabel != "" {
				ui.Badge(v.T(e.tierLabel))
			}
		})
		if e.login != "" {
			kit.Muted(v.T("accountsHostBadgeCurrent") + " · " + e.login)
		}
		if !v.Private {
			if e.Profile.Name != "" {
				ui.Text(e.Profile.Name)
			}
			if len(e.Tags) > 0 {
				kit.Muted(strings.Join(e.Tags, " · "))
			}
			if note := value(e.CustomNote); note != "" {
				ui.Text(note).Style(s.MaxLines(5))
			}
		}
		if e.issue != "" {
			d.issuePanel(e)
		}
		kit.Toolbar(func() {
			ui.Button(v.T("accountsAnomalyRefreshAccount")).OnClick(func() { v.refreshDialog(e) })
			ui.Button(v.T("accountsBrowserReauth")).OnClick(func() { v.authorize(e, false) })
			ui.Button(v.T("accountsCheckAvailabilityMenuLabel")).Disabled(func() bool { return v.Busy("refresh:" + e.ID) }).OnClick(func() { v.check(e) })
			if e.quota != nil && len(e.quota.BankedResets) > 0 {
				ui.Button(v.T("accountsBankedResetAction")).OnClick(func() { v.tickets(e) })
			}
		})
		ui.Text(func() string { return v.refreshTip(e) }).Style(s.TextColor(s.Palette.TextMuted))
		v.loadValues()
		if e.quota == nil {
			kit.Muted(v.T("accountsPoolNoQuotaSnapshot"))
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

func (d *sheet) windowDetails(e *entry, index int) {
	family := []string{gemini, claude}[index]
	status := []string{e.GeminiStatus, e.ClaudeStatus}[index]
	kit.Heading(d.T("accountsModelFamily", "label", []string{"Gemini", "Claude"}[index]) + " · " + d.providerLabel(status))
	list := service.ControlQuotaWindows(e.quota, family)
	if len(list) == 0 {
		kit.Muted(d.T("accountsNoQuotaData"))
		return
	}
	for _, q := range list {
		label := d.T("accountsQuotaFiveHour")
		if q.Window == model.QuotaWindowWeekly {
			label = d.T("accountsQuotaWeekly")
		}
		ui.Row().Style(line).Children(func() {
			ui.Text(label).Style(short)
			ui.Text(q.ID).Style(stretch, secondary).Tooltip(q.ID)
			if q.Disabled {
				ui.Text(d.T("accountsModelDisabled"))
				return
			}
			ui.Text(quotaPercent(remaining(&q))).Style(s.FontWeight(s.Semibold))
			if at := resetAt(&q); at > 0 {
				kit.Muted(time.Unix(at, 0).Format("2006/01/02 15:04:05"))
			} else {
				kit.Muted("—")
			}
		})
	}
	for _, b := range []*model.ModelQuotaInfo{e.windows[index].five, e.windows[index].week} {
		if b == nil {
			continue
		}
		ui.Dynamic(func() {
			if value := d.windowValue(activityKey{e.ID, family}, b); value != "" {
				label := "accountsQuotaFiveHourShort"
				if b.Window == model.QuotaWindowWeekly {
					label = "accountsQuotaWeeklyShort"
				}
				kit.Muted(d.T(label) + " · " + value)
			}
		})
	}
	if d.data.Peek().developer && !e.quota.IsError && !e.quota.IsForbidden {
		kit.Muted(d.scores(e.windows[index], d.clock.Peek()))
	}
}

func (d *sheet) modelDetails(q *model.AccountQuotaSnapshot) {
	kit.Heading(d.T("accountsCardViewFeatureModels"))
	if len(q.Models) == 0 {
		kit.Muted(d.T("accountsNoFeatureModels"))
		return
	}
	for _, m := range q.Models {
		if m.IsInternal || m.ID == "" {
			continue
		}
		ui.Row().Style(line).Children(func() {
			name := m.DisplayName
			if name == "" {
				name = m.ID
			}
			ui.Text(name).Style(stretch, short).Tooltip(m.ID)
			if m.Disabled || m.IsDeprecated {
				kit.Muted(d.T("accountsModelDisabled"))
				return
			}
			if m.IsExhausted {
				kit.Muted(d.T("accountsModelExhausted"))
				return
			}
			switch q.ModelAvailabilities[m.ID] {
			case model.ModelAvailabilityOperational:
				ui.Text(d.T("accountsModelAvailable")).Style(s.TextColor(s.Palette.Success))
			case model.ModelAvailabilityCongested, model.ModelAvailabilityHighTraffic:
				kit.Muted(d.providerLabel(model.ProviderStatusRateLimited))
			default:
				kit.Muted(d.T("accountsModelUnknown"))
			}
		})
	}
}

func (d *sheet) issuePanel(e *entry) {
	info := issueText(e.issue)
	ui.Text(d.T(e.issue)).Style(s.FontWeight(s.Semibold), s.TextColor(s.Palette.Danger))
	ui.Text(d.T(info[0]))
	kit.Muted(d.T(info[1]))
	if e.issue == "accountsBadgeRestricted" && e.quota != nil && trustedValidationLink(e.quota.ValidationURL) {
		d.verificationStatus(e)
		return
	}
	kit.Toolbar(func() {
		if e.issue == "accountsBadgeSuspendedAccount" {
			ui.Button(d.T("accountsAnomalyAppealAction")).OnClick(func() { d.openURL("https://forms.gle/hGzM9MEUv2azZsrb9", e.ID, nil) })
		}
		if e.quota != nil && trustedValidationLink(e.quota.ValidationURL) {
			ui.Button(d.T("accountsAnomalyOpenUrl")).OnClick(func() { d.openURL(e.quota.ValidationURL, e.ID, nil) })
			ui.Button(d.T("accountsAnomalyCopyVerificationUrl")).OnClick(func() { d.copy(e.quota.ValidationURL, d.T("commonCopied")) })
		}
		ui.Button(d.T("accountsQuickLinksMenu")).OnClick(func() { d.links(e) })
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
	v.open("accountsDebugApiTitle", func(d *sheet) {
		kit.Heading(v.Mask(e.Profile.Email))
		endpoints := []string{"loadCodeAssist", "retrieveUserQuotaSummary", "fetchAvailableModels", "streamGenerateContent"}
		hints := map[string]string{"loadCodeAssist": "accountsDebugApiHintLoadCodeAssist", "retrieveUserQuotaSummary": "accountsDebugApiHintRetrieveUserQuotaSummary", "fetchAvailableModels": "accountsDebugApiHintFetchAvailableModels", "streamGenerateContent": "accountsDebugApiHintStreamGenerateContent"}
		endpoint, modelID := ui.NewSignal(endpoints[0]), ui.NewSignal("")
		output := ui.NewSignal("")
		busy := func() bool { return v.Busy("debug") }
		ui.Select(endpoint, endpoints).Label(v.T("accountsDebugApiEndpoint")).Disabled(busy).OnChange(func() { output.Set("") })
		ui.Text(func() string { return v.T(hints[endpoint.Get()]) }).Style(s.TextColor(s.Palette.TextMuted))
		ui.Show(func() bool { return endpoint.Get() == "streamGenerateContent" }, func() {
			options := []string{""}
			if e.quota != nil {
				for _, m := range e.quota.Models {
					if !m.IsInternal && !m.Disabled && !m.IsDeprecated && m.ID != "" {
						options = append(options, m.ID)
					}
				}
			}
			ui.SelectNamed(modelID, options, func(id string) string {
				if id == "" {
					return v.T("accountsDebugApiAutoModel")
				}
				return id
			}).Label(v.T("accountsDebugApiModelSelect")).Disabled(busy)
		})
		ui.PrimaryButton(v.T("accountsDebugApiSend")).Disabled(busy).OnClick(func() {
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
				// 原始请求头、正文及错误可能含登录凭据，只投影调用阶段、HTTP 状态及耗时。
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
		})
		ui.Show(busy, func() { ui.ProgressBar(-1.0).Label(v.T("accountsDebugApiSending")) })
		ui.Text(output)
	})
}
