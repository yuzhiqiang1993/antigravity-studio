package accounts

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (v *page) refreshTip(e *entry) string {
	r := v.refreshing.Get()[e.ID]
	var lines []string
	if e.quota != nil && e.quota.FetchedAt > 0 {
		lines = append(lines, v.T("accountsLastSyncTime", "time", time.UnixMilli(e.quota.FetchedAt).Format("2006/01/02 15:04:05")))
	}
	switch {
	case r.IsRefreshing:
		lines = append(lines, v.T("accountsRefreshingTooltip"))
	case !r.AutoRefreshEnabled:
		lines = append(lines, v.T("accountsQuotaRefreshManualHint"))
	case r.NextRefreshAt == 0:
		lines = append(lines, v.T("accountsQuotaRefreshPausedHint"))
	default:
		key := "accountsQuotaRefreshBackground"
		if r.IsActive {
			key = "accountsQuotaRefreshActive"
		}
		lines = append(lines, v.T(key, "interval", v.interval(r.IntervalSeconds)), v.T("accountsQuotaRefreshNext", "time", time.UnixMilli(r.NextRefreshAt).Format("15:04:05")))
	}
	if r.LastError != "" {
		lines = append(lines, v.T("accountsAnomalyErrorSummary"))
	}
	return strings.Join(lines, "\n")
}

func (v *page) refreshSettings() {
	cfg := v.data.Peek().refresh
	auto, idle := ui.NewSignal(cfg.enabled), ui.NewSignal(cfg.background)
	activeSec, idleSec := ui.NewSignal(float64(max(1, cfg.activeSec))), ui.NewSignal(float64(max(1, cfg.idleSec)))
	v.openDialog(sheetOptions{
		title:    v.T("quotaRefreshConfigTitle"),
		subtitle: v.T("quotaRefreshToggleHint"),
		icon:     "clock",
		width:    500,
		footer: func(d *sheet) {
			kit.DialogOutlineButton(v.T("commonCancel"), "", d.close)
			kit.DialogPrimaryButton(v.T("commonSave"), "save", func() {
				svc, on, bg, sec, delay := v.Svc, auto.Peek(), idle.Peek(), int(activeSec.Peek()), int(idleSec.Peek())
				v.Do("interval", func() error { return svc.UpdateQuotaRefreshConfig(on, sec, delay, bg) }, func() { d.saved(v.T("accountsQuotaRefreshConfigSaved")) })
			}).Disabled(func() bool { return v.Busy("interval") })
		},
	}, func(d *sheet) {
		ui.Column().Style(kit.DialogCardStyle).Children(func() {
			ui.Checkbox(auto, v.T("quotaRefreshAutoToggle"))
		})
		ui.Show(auto, func() {
			ui.Column().Style(kit.DialogCardStyle).Children(func() {
				kit.Toolbar(func() {
					ui.Text(v.T("quotaRefreshActiveTitle")).Style(stretch, s.FontWeight(s.Medium))
					ui.NumberInput(activeSec, 1, 86400, 1).Label(v.T("quotaRefreshActiveTitle")).Style(s.Width(134))
					kit.Muted(v.T("quotaRefreshUnitSecond"))
				})
				kit.Muted(v.T("quotaRefreshActiveSectionDesc"))
			})
			ui.Column().Style(kit.DialogCardStyle).Children(func() {
				kit.Toolbar(func() {
					ui.Checkbox(idle, v.T("quotaRefreshBackgroundTitle")).Style(stretch)
					ui.NumberInput(idleSec, 1, 86400, 1).Label(v.T("quotaRefreshBackgroundTitle")).Style(s.Width(134)).Disabled(func() bool { return !idle.Get() })
					kit.Muted(v.T("quotaRefreshUnitSecond"))
				})
				ui.Show(idle, func() { kit.Muted(v.T("quotaRefreshBackgroundSectionDesc")) }, func() { kit.Muted(v.T("quotaRefreshBackgroundOffHint")) })
			})
		})
	})
}

func (v *page) refreshDialog(e *entry) {
	title, hint, key, sub := "accountsRefreshConfirmBatchTitle", "accountsRefreshConfirmBatchCheckHint", "refresh", ""
	if e != nil {
		title, hint, key, sub = "accountsRefreshConfirmSingleTitle", "accountsRefreshConfirmSingleCheckHint", "refresh:"+e.ID, v.Mask(e.Profile.Email)
		if e.issue == "accountsBadgeSuspendedAccount" {
			hint = "accountsRefreshConfirmSuspendedCheckHint"
		}
	}
	suspended := e != nil && (e.IsSuspended() || e.issue == "accountsBadgeSuspendedAccount")
	selected := v.Prefs.RefreshBatchCheckAvailability
	if e != nil {
		selected = suspended || v.Prefs.RefreshSingleCheckAvailability
	}
	probe := ui.NewSignal(selected)
	skipped := ui.NewMemo(func() int {
		if e != nil {
			return 0
		}
		n := 0
		for _, a := range v.data.Get().accounts {
			q := a.quota
			if a.IsSuspended() || a.issue == "accountsBadgeSuspendedAccount" || expiredCredential(a.AccountInfo, q) || q != nil && q.IsForbidden && q.ErrorMessage == nil && q.IneligibleReason == "" && q.ValidationURL == "" {
				n++
			}
		}
		return n
	})
	disabled := func() bool { return e == nil && skipped.Get() == len(v.data.Get().accounts) }
	v.openDialog(sheetOptions{
		title:    v.T(title),
		subtitle: sub,
		icon:     "refresh-cw",
		width:    480,
		footer: func(d *sheet) {
			kit.DialogOutlineButton(v.T("commonCancel"), "", d.close)
			kit.DialogPrimaryButton(v.T("accountsRefreshConfirmSubmit"), "refresh-cw", func() {
				if e == nil {
					check := probe.Peek() && !disabled()
					if !disabled() && v.Prefs.RefreshBatchCheckAvailability != check {
						v.Prefs.RefreshBatchCheckAvailability = check
						v.SavePreferences()
					}
					d.refreshAll(check)
				} else {
					if !suspended && v.Prefs.RefreshSingleCheckAvailability != probe.Peek() {
						v.Prefs.RefreshSingleCheckAvailability = probe.Peek()
						v.SavePreferences()
					}
					d.refreshSingle(e.ID, probe.Peek())
				}
			}).Disabled(func() bool { return v.Busy(key) || v.Busy("refresh") })
		},
	}, func(d *sheet) {
		if e == nil {
			ui.Column().Style(kit.DialogSoftCardStyle).Children(func() {
				ui.Text(func() string {
					accounts := v.data.Get().accounts
					skip := skipped.Get()
					msg := "accountsRefreshConfirmBatchSubtitle"
					if skip == 0 {
						msg = "accountsRefreshConfirmBatchSubtitleNoSkip"
					} else if skip == len(accounts) {
						msg = "accountsRefreshConfirmBatchEmptySubtitle"
					}
					return v.T(msg, "refreshableCount", strconv.Itoa(len(accounts)-skip), "skippedCount", strconv.Itoa(skip))
				}).Style(s.FontSize(12.5), s.LineHeight(1.5))
			})
		}
		ui.ButtonBase().Role(ui.RoleCheckBox).Label(v.T("accountsRefreshConfirmCheckOption")).Checked(func() bool { return !disabled() && probe.Get() }).Disabled(disabled).
			Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Align(s.Stretch), s.Padding(12, 14), s.Gap(6), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.SurfaceHover), s.Disabled(s.Opacity(.55)), s.Checked(s.BorderColor(s.Palette.Accent.Alpha(.42)), s.Background(s.Palette.Accent.Alpha(.07))), feedback).
			OnClick(func() { probe.Set(!probe.Peek()) }).Children(func() {
			ui.Row().Style(line, s.FontSize(12.5)).Children(func() {
				ui.Box().Style(s.Size(16), s.Radius(4), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Justify(s.Center), s.Align(s.Center), s.When(func() bool { return probe.Get() && !disabled() }, s.Background(s.Palette.Accent))).Children(func() {
					kit.Icon("check", 12).Style(s.TextColor(s.Palette.AccentText)).Hidden(func() bool { return !probe.Get() || disabled() })
				})
				kit.Icon("shield-check", 14).Style(s.TextColor(s.Palette.Accent))
				ui.Text(v.T("accountsRefreshConfirmCheckOption")).Style(s.FontWeight(s.Medium))
			})
			ui.Text(v.T(hint)).Style(kit.MutedStyle, s.Margin(0, 0, 0, 24), s.LineHeight(1.45))
		})
		ui.Show(func() bool { return v.Busy(key) }, func() { ui.ProgressBar(-1.0).Label(v.T("accountsRefreshingTooltip")) })
	})
}

func (d *sheet) refreshAll(check bool) {
	svc, failed := d.Svc, errors.New(d.T("accountsQuotaFetchFailed"))
	var results map[string]model.QuotaRefreshResult
	d.Do("refresh", func() error {
		var err error
		results, err = svc.RefreshQuotasWithOptions(check)
		if err != nil && len(results) == 0 {
			return failed
		}
		return nil
	}, func() {
		success, skipped, failedCount := 0, 0, 0
		var failures []string
		probes := map[model.AvailabilityProbeStatus]int{}
		for _, r := range results {
			if r.ProbeExecuted {
				probes[r.ProbeStatus]++
			}
			switch {
			case r.Skipped:
				skipped++
			case r.Success:
				success++
			default:
				failedCount++
				failures = append(failures, d.Mask(r.Email))
			}
		}
		msg := "noticeQuotasRefreshSummary"
		if skipped > 0 {
			msg = "noticeQuotasRefreshSummaryWithSkipped"
		}
		if len(results) == 0 {
			msg = "noticeQuotasRefreshEmpty"
		}
		text := d.T(msg, "successCount", strconv.Itoa(success), "failedCount", strconv.Itoa(failedCount), "skippedCount", strconv.Itoa(skipped))
		if len(probes) > 0 {
			text += "\n" + d.T("accountsRefreshBatchProbeSummary", "availableCount", strconv.Itoa(probes[model.AvailabilityProbeAvailable]), "suspendedCount", strconv.Itoa(probes[model.AvailabilityProbeSuspended]), "restrictedCount", strconv.Itoa(probes[model.AvailabilityProbeRestricted]+probes[model.AvailabilityProbeVerificationRequired]+probes[model.AvailabilityProbeExpired]), "inconclusiveCount", strconv.Itoa(probes[model.AvailabilityProbeInconclusive]))
		}
		if len(failures) > 0 && d.current() {
			d.reload()
			d.openDialog(sheetOptions{
				title:     d.T("accountsRefreshConfirmBatchTitle"),
				icon:      "triangle-alert",
				iconColor: warn,
				width:     480,
				footer:    func(result *sheet) { kit.DialogOutlineButton(d.T("commonClose"), "", result.close) },
			}, func(result *sheet) {
				ui.Column().Style(kit.DialogSoftCardStyle).Children(func() { ui.Text(text).Style(s.FontSize(12.5), s.LineHeight(1.5)) })
				ui.Column().Style(kit.DialogBannerStyle(bad)).Children(func() {
					ui.Text(d.T("accountsQuotaFetchFailed")).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(bad))
					ui.Text(strings.Join(failures, "\n")).Style(s.Font("monospace"), s.FontSize(11.5), s.LineHeight(1.5))
				})
			})
		} else {
			d.saved(text)
		}
	})
}

func (d *sheet) refreshSingle(id string, check bool) {
	var result *model.QuotaRefreshResult
	svc, failed := d.Svc, errors.New(d.T("accountsQuotaFetchFailed"))
	d.Do("refresh:"+id, func() error {
		var err error
		result, err = svc.RefreshAccountQuotaWithOptions(id, check)
		if err != nil || result == nil {
			d.Post(func() { d.report(id, failed.Error(), bad, false) })
			return failed
		}
		return nil
	}, func() {
		msg := "noticeQuotaRefreshedSingle"
		switch {
		case !result.Success || result.Skipped:
			msg = "accountsQuotaFetchFailed"
		case result.ProbeStatus == model.AvailabilityProbeSuspended:
			msg = "accountsRefreshSingleProbeSuspendedNotice"
		case result.ProbeStatus == model.AvailabilityProbeRestricted:
			msg = "accountsRefreshSingleProbeRestrictedNotice"
		case result.ProbeStatus == model.AvailabilityProbeVerificationRequired:
			msg = "accountsRefreshSingleProbeVerificationNotice"
		case result.ProbeStatus == model.AvailabilityProbeExpired:
			msg = "accountsBadgeExpired"
		case result.ProbeStatus == model.AvailabilityProbeInconclusive:
			msg = "accountsRefreshSingleProbeInconclusiveNotice"
		}
		color := good
		if msg == "accountsQuotaFetchFailed" {
			color = bad
		} else if msg != "noticeQuotaRefreshedSingle" {
			color = warn
		}
		message := d.T(msg, "detail", d.T("commonUnknown"))
		d.report(id, message, color, false)
		d.saved(message)
	})
}

func (v *page) check(e *entry) {
	id, svc := e.ID, v.Svc
	failure := errors.New(v.T("accountsAvailabilityCheckFailedNotice", "error", v.T("commonUnknownError")))
	v.Confirm(v.T("accountsCheckAvailabilityMenuLabel"), v.Mask(e.Profile.Email)+"\n"+v.T("accountsRefreshConfirmSingleCheckHint"), func() {
		var result *model.AccountAvailabilityCheckResult
		v.Do("refresh:"+id, func() error {
			var err error
			result, err = svc.CheckAccountAvailability(id)
			if err != nil || result == nil {
				return failure
			}
			return nil
		}, func() {
			key := "accountsAvailabilityInconclusiveNotice"
			switch result.Status {
			case model.AvailabilityProbeAvailable:
				key = "accountsAvailabilityAvailableNotice"
			case model.AvailabilityProbeSuspended:
				key = "accountsAvailabilitySuspendedNotice"
			case model.AvailabilityProbeVerificationRequired:
				key = "accountsAvailabilityVerificationNotice"
			case model.AvailabilityProbeRestricted:
				key = "accountsAvailabilityRestrictedNotice"
			case model.AvailabilityProbeExpired:
				key = "accountsAvailabilityExpiredNotice"
			}
			if result.RestoredFromSuspension {
				key = "accountsAvailabilityRestoredNotice"
			}
			v.Toast(v.T(key, "email", v.Mask(e.Profile.Email), "modelId", result.ModelID, "detail", v.T("commonUnknown")))
			v.reload()
		})
	})
}

func ticketExpiry(t model.BankedQuotaReset) int64 {
	if t.ExpireTimeEpochSeconds > 0 {
		return t.ExpireTimeEpochSeconds
	}
	if at, err := time.Parse(time.RFC3339, t.ExpireTimeIso); err == nil {
		return at.Unix()
	}
	return 0
}

func validTicket(t model.BankedQuotaReset, now int64) bool {
	until := ticketExpiry(t)
	return t.ResetID != "" && t.RemainingCount > 0 && (until == 0 || until > now)
}

func (v *page) tickets(e *entry) {
	v.openDialog(sheetOptions{
		title:    v.T("accountsBankedResetModalTitle"),
		subtitle: v.Mask(e.Profile.Email),
		icon:     "ticket",
		width:    520,
		footer:   func(d *sheet) { kit.DialogOutlineButton(v.T("commonClose"), "", d.close) },
	}, func(d *sheet) {
		ui.Row().Style(kit.DialogSoftCardStyle, s.Align(s.Start)).Children(func() {
			kit.Icon("info", 14).Style(s.TextColor(s.Palette.Accent), s.MarginTop(2))
			ui.Text(v.T("accountsBankedResetModalDesc")).Style(stretch, s.FontSize(12), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted))
		})
		ui.Dynamic(func() {
			count := 0
			for _, current := range v.data.Get().accounts {
				if current.ID != e.ID || current.quota == nil {
					continue
				}
				for _, t := range current.quota.BankedResets {
					if !validTicket(t, v.clock.Peek()) {
						continue
					}
					count++
					ui.Row().Style(kit.DialogCardStyle, s.Align(s.Center)).Children(func() {
						ui.Column().Style(stretch, s.Gap(4)).Children(func() {
							if t.DisplayLabel != "" {
								ui.Text(t.DisplayLabel).Style(short, s.FontWeight(s.Semibold))
							}
							ui.Text(v.T("accountsBankedResetRemaining", "count", strconv.Itoa(t.RemainingCount))).Style(s.FontSize(12.5), s.TextColor(kit.TitleColor), s.FontWeight(s.Medium))
							if len(t.BucketIDs) > 0 {
								kit.Muted(v.T("accountsBankedResetScopeBuckets", "buckets", strings.Join(t.BucketIDs, ", ")))
							} else {
								kit.Muted(v.T("accountsBankedResetScopeAll"))
							}
							if exp := ticketExpiry(t); exp != 0 {
								kit.Muted(v.T("accountsBankedResetExpiresAt", "time", time.Unix(exp, 0).Format("2006/01/02 15:04")))
							} else {
								kit.Muted(v.T("accountsBankedResetNoExpiry"))
							}
						})
						if !t.Claimable {
							kit.Muted(v.T("accountsBankedResetIneligibleOther"))
							return
						}
						kit.DialogPrimaryButton(v.T("accountsBankedResetConfirmAction"), "ticket", func() { d.claim(current, t) }).Disabled(func() bool { return v.Busy("claim") || !validTicket(t, v.clock.Get()) })
					})
				}
			}
			if count == 0 {
				ui.Column().Style(kit.DialogSoftCardStyle, s.Align(s.Center), s.Padding(20, 16)).Children(func() {
					kit.Muted(v.T("accountsBankedResetEmpty"))
				})
			}
		})
	})
}

func (d *sheet) claim(e *entry, t model.BankedQuotaReset) {
	svc, id := d.Svc, e.ID
	if e.CloudCodeProjectID == "" {
		d.Toast(d.T("accountsBankedResetMissingProject"))
		return
	}
	detail := d.Mask(e.Profile.Email) + "\n" + d.T("accountsBankedResetConfirmSpareHint")
windows:
	for _, w := range e.windows {
		for _, q := range []*model.ModelQuotaInfo{w.five, w.week} {
			if remaining(q) > 0.20 && (len(t.BucketIDs) == 0 || slices.Contains(t.BucketIDs, q.ID)) {
				detail += "\n" + d.T("accountsBankedResetSpareWarning")
				break windows
			}
		}
	}
	failure := errors.New(d.T("accountsBankedResetFailed", "error", d.T("commonUnknownError")))
	d.Confirm(d.T("accountsBankedResetConfirmDialogTitle"), detail, func() {
		d.Do("claim", func() error {
			if !validTicket(t, time.Now().Unix()) {
				return failure
			}
			if _, err := svc.ClaimAccountBankedQuotaReset(id, t.ResetID); err != nil {
				return failure
			}
			return nil
		}, func() { d.saved(d.T("accountsBankedResetSuccess", "email", d.Mask(e.Profile.Email))) })
	})
}
