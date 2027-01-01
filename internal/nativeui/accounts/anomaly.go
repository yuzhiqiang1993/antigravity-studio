package accounts

import (
	"cmp"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	defaultAppealURL      = "https://forms.gle/hGzM9MEUv2azZsrb9"
	countryAssociationURL = "https://policies.google.com/country-association-form"
	countryTermsURL       = "https://policies.google.com/terms"
	paymentProfileURL     = "https://payments.google.com/gp/w/home/settings"
	ageVerificationURL    = "https://myaccount.google.com/age-verification"
)

type anomalyLink struct{ labelKey, url string }

type anomalyView struct {
	icon, titleKey, suggestionKey string
	tone                          s.Color
	errorTone                     bool
	reasonCode, rawError          string
	actionURL, copyKey            string
	directVerify                  bool
	checkLinks                    []anomalyLink
}

func resolveAnomalyView(e *entry) anomalyView {
	q := e.quota
	reason := ""
	raw := strings.TrimSpace(value(e.LastErrorMessage))
	if q != nil {
		reason = strings.ToUpper(strings.TrimSpace(q.IneligibleReason))
		if msg := strings.TrimSpace(value(q.ErrorMessage)); msg != "" {
			raw = msg
		} else if msg := strings.TrimSpace(q.IneligibleMessage); msg != "" {
			raw = msg
		}
	}
	v := anomalyView{reasonCode: reason, rawError: raw, tone: s.Palette.Accent, copyKey: "accountsAnomalyCopyVerificationUrl"}
	switch e.issue {
	case "accountsBadgeSuspendedAccount":
		v.icon, v.titleKey, v.suggestionKey = "ban", "accountsAnomalySuspendedTitle", "accountsAnomalySuspendedSuggestion"
		v.tone, v.errorTone = bad, true
		v.actionURL, v.copyKey = defaultAppealURL, "accountsAnomalyCopyAppealUrl"
	case "accountsBadgeExpired":
		v.icon, v.titleKey, v.suggestionKey = "log-in", "accountsAnomalyExpiredTitle", "accountsAnomalyExpiredSuggestion"
		v.tone = warn
		v.rawError = cmp.Or(v.rawError, "HTTP 401 Unauthorized")
	case "accountsBadgeRegionUnsupported":
		v.icon, v.titleKey, v.suggestionKey = "triangle-alert", "accountsAnomalyRegionTitle", "accountsAnomalyRegionSuggestion"
		v.tone, v.errorTone = bad, true
		v.reasonCode = cmp.Or(v.reasonCode, "UNSUPPORTED_LOCATION")
		v.actionURL = countryAssociationURL
		v.checkLinks = []anomalyLink{
			{"accountsAnomalyCheckTermsRegion", countryTermsURL},
			{"accountsAnomalyCheckPaymentRegion", paymentProfileURL},
		}
	case "accountsBadgeNoLicense":
		v.icon, v.titleKey, v.suggestionKey = "triangle-alert", "accountsAnomalyNoLicenseTitle", "accountsAnomalyNoLicenseSuggestion"
		v.tone, v.errorTone = bad, true
		if strings.Contains(reason, "AGE") || strings.Contains(strings.ToUpper(v.rawError), "AGE_VERIFICATION") {
			v.checkLinks = []anomalyLink{{"accountsAnomalyAgeVerifyAction", ageVerificationURL}}
		}
	case "accountsBadgeRestricted":
		v.icon, v.titleKey, v.suggestionKey = "shield-alert", "accountsAnomalyRestrictedTitle", "accountsAnomalyRestrictedSuggestion"
		v.tone = warn
		if q != nil && trustedValidationLink(q.ValidationURL) {
			v.actionURL = strings.TrimSpace(q.ValidationURL)
			v.directVerify = true
		}
	default:
		v.icon, v.titleKey, v.suggestionKey = "circle-alert", "accountsAnomalyErrorTitle", "accountsAnomalyErrorSuggestion"
		v.tone = warn
	}
	return v
}

func (v *page) anomalyDialog(e *entry) {
	info := resolveAnomalyView(e)
	watcher := newUnlockWatcher(e)
	canWatch := !e.Disabled && e.issue == "accountsBadgeRestricted"
	var envChoice *browserChoice
	openTarget := func() *model.BrowserLaunchTarget {
		if envChoice != nil {
			return envChoice.target()
		}
		return nil
	}
	v.openDialog(sheetOptions{
		title:     v.T(info.titleKey),
		subtitle:  v.Mask(e.Profile.Email),
		icon:      info.icon,
		iconColor: info.tone,
		width:     540,
		footer: func(d *sheet) {
			d.anomalyFooter(e, info, watcher, canWatch, openTarget)
		},
	}, func(d *sheet) {
		if canWatch {
			watcher.attach(d)
		}
		hasLinks := info.actionURL != "" || len(info.checkLinks) > 0
		d.anomalyGuidanceCard(e, info, watcher, canWatch, openTarget)
		if hasLinks {
			ui.Column().Style(kit.DialogSoftCardStyle).Children(func() {
				envChoice = d.browserPicker(e, "browserQuickLinksEnvLabel", func() bool { return d.Busy("browser-open") }, false)
			})
		}
		if info.rawError != "" && !v.Private {
			d.rawErrorBox(info.rawError)
		}
	})
}

func (d *sheet) anomalyGuidanceCard(e *entry, info anomalyView, watcher *unlockWatcher, canWatch bool, target func() *model.BrowserLaunchTarget) {
	bannerTone := s.Palette.Accent
	if info.errorTone {
		bannerTone = bad
	}
	ui.Column().Style(kit.DialogBannerStyle(bannerTone)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(10)).Children(func() {
			ui.Box().Style(s.Size(24), s.NoShrink(true), s.Radius(12), s.Align(s.Center), s.Justify(s.Center),
				s.Background(bannerTone.Alpha(.14)), s.TextColor(bannerTone)).Children(func() { kit.Icon("sparkles", 13) })
			ui.Column().Style(stretch, s.Gap(4)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(6)).Children(func() {
					ui.Text(d.T("accountsAnomalySuggestionLabel")).Style(s.FontSize(12.5), s.FontWeight(s.Bold))
					if info.reasonCode != "" {
						ui.Text(info.reasonCode).Style(s.Padding(2, 6), s.Radius(4), s.Font("monospace"), s.FontSize(10),
							s.FontWeight(s.Medium), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.6)),
							s.Background(func() s.Color { return kit.Colors().Surface.Alpha(.8) }), s.TextColor(s.Palette.TextMuted))
					}
				})
				ui.Text(d.T(info.suggestionKey)).Style(s.FontSize(12), s.LineHeight(1.55), s.TextColor(s.Palette.TextMuted))
			})
		})
		if info.actionURL != "" {
			d.anomalyURLBar(e, info, watcher, canWatch, target)
		}
		if len(info.checkLinks) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
				for _, item := range info.checkLinks {
					kit.DialogOutlineButton(d.T(item.labelKey), "external-link", func() {
						d.openURL(item.url, e.ID, target())
					}).Style(s.Height(26), s.Padding(0, 10), s.FontSize(11), s.Background(func() s.Color { return kit.Colors().Surface.Alpha(.85) }))
				}
			})
		}
		if canWatch {
			watcher.statusBar()
		}
	})
}

func (d *sheet) anomalyURLBar(e *entry, info anomalyView, watcher *unlockWatcher, canWatch bool, target func() *model.BrowserLaunchTarget) {
	copied := ui.NewSignal(false)
	var reset func()
	ui.OnCleanup(func() {
		if reset != nil {
			reset()
		}
	})
	copyURL := func() {
		d.copy(info.actionURL, d.T("commonCopied"))
		copied.Set(true)
		if reset != nil {
			reset()
		}
		reset = ui.Current().After(2*time.Second, func() { copied.Set(false) })
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		if info.directVerify {
			ui.Text(d.T("accountsAnomalyDirectVerifyHint")).Style(s.FontSize(11), s.LineHeight(1.4), s.TextColor(s.Palette.TextMuted))
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(5, 6, 5, 10), s.Radius(8),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.55)),
			s.Background(func() s.Color { return kit.Colors().Surface.Alpha(.9) })).Children(func() {
			displayURL := info.actionURL
			if d.Private {
				displayURL = "https://••••"
			}
			ui.Text(displayURL).Style(stretch, s.Font("monospace"), s.FontSize(10.5), s.SingleLine(true), s.TextColor(kit.TitleColor)).Tooltip(displayURL)
			kit.DialogOutlineButton(d.T("accountsAnomalyOpenUrl"), "external-link", func() {
				var onOpened func()
				if info.directVerify && canWatch {
					onOpened = func() { watcher.start(false) }
				}
				d.openThen(info.actionURL, e.ID, target(), onOpened)
			}).Style(s.Height(26), s.Padding(0, 8), s.FontSize(11)).Disabled(func() bool { return d.Busy("browser-open") })
			ui.DynamicOn(copied.Get, func(done bool) {
				if done {
					kit.DialogOutlineButton(d.T("commonCopied"), "check", copyURL).Style(
						s.Height(26), s.Padding(0, 9), s.FontSize(11), s.BorderColor(good.Alpha(.45)),
						s.Background(good.Alpha(.12)), s.TextColor(good))
					return
				}
				kit.DialogPrimaryButton(d.T(info.copyKey), "copy", copyURL).Style(s.Height(26), s.Padding(0, 9), s.FontSize(11))
			})
		})
	})
}

func (d *sheet) rawErrorBox(raw string) {
	copied := ui.NewSignal(false)
	var reset func()
	ui.OnCleanup(func() {
		if reset != nil {
			reset()
		}
	})
	copyErr := func() {
		d.copy(raw, d.T("commonCopied"))
		copied.Set(true)
		if reset != nil {
			reset()
		}
		reset = ui.Current().After(2*time.Second, func() { copied.Set(false) })
	}
	ui.Column().Style(s.Width(s.Fill), s.Radius(10), s.Overflow(s.Clip), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border.Alpha(.55)), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.45) })).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(6, 12),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.4)),
			s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.72) })).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				kit.Icon("code", 13).Style(s.TextColor(s.Palette.TextMuted))
				ui.Text(d.T("accountsAnomalyRawErrorLabel")).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
			})
			ui.DynamicOn(copied.Get, func(done bool) {
				if done {
					kit.DialogOutlineButton(d.T("commonCopied"), "check", copyErr).Style(
						s.Height(24), s.Padding(0, 8), s.FontSize(10.5), s.BorderColor(good.Alpha(.45)),
						s.Background(good.Alpha(.12)), s.TextColor(good))
					return
				}
				kit.DialogOutlineButton(d.T("accountsAnomalyCopyError"), "copy", copyErr).Style(
					s.Height(24), s.Padding(0, 8), s.FontSize(10.5),
					s.Background(func() s.Color { return kit.Colors().Surface.Alpha(.85) }))
			})
		})
		ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill), s.MinHeight(56), s.MaxHeight(168), s.Padding(10, 12)).Children(func() {
			ui.Text(raw).Selectable().Style(s.Font("monospace"), s.FontSize(10.5), s.LineHeight(1.5))
		})
	})
}

func (d *sheet) anomalyFooter(e *entry, info anomalyView, watcher *unlockWatcher, canWatch bool, target func() *model.BrowserLaunchTarget) {
	switch {
	case e.issue == "accountsBadgeExpired":
		kit.DialogOutlineButton(d.T("accountsAnomalyAcknowledge"), "", d.close)
		kit.DialogPrimaryButton(d.T("accountsAnomalyReauthAction"), "log-in", func() { d.authorize(e, false) })
	case canWatch:
		kit.DialogOutlineButton(d.T("accountsAnomalyAcknowledge"), "", d.close)
		kit.DialogOutlineButton(d.T("accountsAnomalyWatchUnlockCheckNow"), "refresh-cw", watcher.check).Disabled(watcher.checking)
		ui.DynamicOn(watcher.watching.Get, func(on bool) {
			if on {
				kit.DialogPrimaryButton(d.T("accountsAnomalyWatchUnlockStop"), "square", watcher.toggle)
				return
			}
			kit.DialogPrimaryButton(d.T("accountsAnomalyWatchUnlockAction"), "radio", watcher.toggle)
		})
	case e.issue == "accountsBadgeSuspendedAccount":
		kit.DialogOutlineButton(d.T("accountsAnomalyRecheckSuspensionAction"), "refresh-cw", func() { d.check(e) }).Disabled(func() bool { return d.Busy("refresh:" + e.ID) })
		kit.DialogOutlineButton(d.T("accountsAnomalyAcknowledge"), "", d.close)
		kit.DialogPrimaryButton(d.T("accountsAnomalyAppealAction"), "external-link", func() { d.openURL(info.actionURL, e.ID, target()) })
	case e.issue == "accountsBadgeRegionUnsupported":
		kit.DialogOutlineButton(d.T("accountsAnomalySwitchProxyAction"), "network", func() { d.proxy(e) })
		kit.DialogOutlineButton(d.T("accountsAnomalyRefreshAccount"), "refresh-cw", func() { d.close(); d.refreshSingle(e) }).Disabled(func() bool { return d.Busy("refresh:" + e.ID) })
		kit.DialogOutlineButton(d.T("accountsAnomalyAcknowledge"), "", d.close)
		kit.DialogPrimaryButton(d.T("accountsAnomalyChangeRegionAction"), "external-link", func() { d.openURL(info.actionURL, e.ID, target()) })
	default:
		kit.DialogOutlineButton(d.T("accountsAnomalyRefreshAccount"), "refresh-cw", func() { d.close(); d.refreshSingle(e) }).Disabled(func() bool { return d.Busy("refresh:" + e.ID) })
		kit.DialogPrimaryButton(d.T("accountsAnomalyAcknowledge"), "", d.close)
	}
}
