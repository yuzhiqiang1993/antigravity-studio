package accounts

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const googleThirdPartyAccessURL = "https://myaccount.google.com/connections"

type revokeDialogState struct {
	result  *model.RevokeRefreshTokenResult
	failed  bool
	errText string
}

func (v *page) resetRT(e *entry) {
	hasLocal := e.HasRefreshToken || e.HasUsableCredential
	state := ui.NewSignal(revokeDialogState{})
	var choice *browserChoice
	openTarget := func() *model.BrowserLaunchTarget {
		if choice != nil {
			return choice.target()
		}
		return nil
	}
	v.openDialog(sheetOptions{
		title:         v.T("accountsResetRTAction"),
		subtitle:      v.Mask(e.Profile.Email),
		icon:          "rotate-ccw",
		iconColor:     bad,
		width:         520,
		footerBetween: true,
		footer: func(d *sheet) {
			d.resetRTFooter(e, hasLocal, state, openTarget)
		},
	}, func(d *sheet) {
		ui.Dynamic(func() {
			st := state.Get()
			choice = nil
			d.resetRTBody(e, hasLocal, st)
			if !hasLocal || (st.result != nil && !st.result.RemoteRevoked) {
				ui.Column().Style(kit.DialogSoftCardStyle).Children(func() {
					choice = d.browserPicker(e, "browserQuickLinksEnvLabel", func() bool { return d.Busy("browser-open") }, false)
				})
			}
		})
	})
}

func (d *sheet) resetRTBody(e *entry, hasLocal bool, st revokeDialogState) {
	switch {
	case st.failed:
		d.resetRTBanner(bad, "circle-alert", "accountsResetRTFailedTitle", "accountsResetRTFailedDesc")
		if !d.Private && st.errText != "" {
			ui.Text(st.errText).Selectable().Style(kit.DialogSoftCardStyle, s.Font("monospace"), s.FontSize(11), s.LineHeight(1.45), s.TextColor(s.Palette.TextMuted))
		}
	case st.result != nil && st.result.RemoteRevoked:
		descKey := "accountsResetRTSuccessDesc"
		if !st.result.LocalCleared {
			descKey = "accountsResetRTSuccessNewerLocal"
		}
		d.resetRTBanner(good, "circle-check", "accountsResetRTSuccessTitle", descKey)
	case st.result != nil:
		d.resetRTBanner(warn, "shield-alert", "accountsResetRTAlreadyInvalidTitle", "accountsResetRTAlreadyInvalidDesc")
	case !hasLocal:
		d.resetRTBanner(warn, "shield-alert", "", "accountsResetRTNoLocalTokenDesc")
	default:
		ui.Column().Style(kit.DialogBannerStyle(warn)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(10)).Children(func() {
				kit.Icon("shield-alert", 16).Style(s.TextColor(warn), s.MarginTop(2))
				ui.Column().Style(stretch, s.Gap(6)).Children(func() {
					ui.Text(d.T("accountsResetRTConfirmDesc")).Style(s.FontSize(12.5), s.LineHeight(1.55))
					if e.login != "" {
						ui.Text(d.T("accountsResetRTHostWarning", "hosts", e.login)).Style(s.FontSize(12), s.LineHeight(1.45), s.TextColor(warn))
					}
				})
			})
		})
	}
}

func (d *sheet) resetRTBanner(tone s.Color, icon, titleKey, descKey string) {
	ui.Column().Style(kit.DialogBannerStyle(tone)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(10)).Children(func() {
			kit.Icon(icon, 16).Style(s.TextColor(tone), s.MarginTop(2))
			ui.Column().Style(stretch, s.Gap(4)).Children(func() {
				if titleKey != "" {
					ui.Text(d.T(titleKey)).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(tone))
				}
				ui.Text(d.T(descKey)).Style(s.FontSize(12), s.LineHeight(1.55), s.TextColor(s.Palette.TextMuted))
			})
		})
	})
}

func (d *sheet) resetRTFooter(e *entry, hasLocal bool, state *ui.Signal[revokeDialogState], target func() *model.BrowserLaunchTarget) {
	revoking := func() bool { return d.Busy("revoke:" + e.ID) }
	kit.DialogOutlineButton(d.T("accountsResetRTOpenGoogleAccess"), "external-link", func() {
		d.openURL(googleThirdPartyAccessURL, e.ID, target())
	}).Disabled(func() bool { return d.Busy("browser-open") || revoking() })
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MaxWidth(s.Fill), s.Wrap(true), s.Justify(s.End)).Children(func() {
		ui.Dynamic(func() {
			st := state.Get()
			if st.result != nil || !hasLocal {
				kit.DialogOutlineButton(d.T("commonClose"), "", d.close)
				kit.DialogPrimaryButton(d.T("accountsResetRTReauthNow"), "log-in", func() {
					d.authorize(d.latestEntry(e), false)
				})
				return
			}
			kit.DialogOutlineButton(d.T("commonCancel"), "", d.close).Disabled(revoking).AutoFocus()
			label := func() string {
				if revoking() {
					return d.T("accountsResetRTSubmitting")
				}
				if st.failed {
					return d.T("commonRetry")
				}
				return d.T("accountsResetRTConfirmBtn")
			}
			ui.ButtonBase().Label(label).Style(kit.DialogButtonStyle, s.FontWeight(s.Semibold), kit.DangerFillStyle(), s.MaxWidth(s.Fill)).Disabled(revoking).OnClick(func() {
				d.runResetRT(e, state)
			}).Children(func() {
				ui.Show(revoking, func() { kit.Spinner() }, func() { kit.Icon("rotate-ccw", 14) })
				ui.Text(label).Style(s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
			})
		})
	})
}

func (d *sheet) latestEntry(fallback *entry) *entry {
	if snap := d.data.Peek(); snap != nil {
		for _, item := range snap.accounts {
			if item.ID == fallback.ID {
				return item
			}
		}
	}
	return fallback
}

func (d *sheet) runResetRT(e *entry, state *ui.Signal[revokeDialogState]) {
	svc, id := d.Svc, e.ID
	var res *model.RevokeRefreshTokenResult
	var callErr error
	d.Do("revoke:"+id, func() error {
		res, callErr = svc.RevokeAccountRefreshToken(id)
		return nil
	}, func() {
		if callErr != nil {
			if d.current() {
				state.Set(revokeDialogState{failed: true, errText: kit.SafeMessage(callErr.Error())})
			} else {
				d.Error(callErr)
			}
			return
		}
		d.reload()
		if d.current() {
			state.Set(revokeDialogState{result: res})
			return
		}
		if res != nil && res.RemoteRevoked {
			d.Toast(d.T("accountsResetRTSuccessTitle"))
		} else {
			d.Toast(d.T("accountsResetRTAlreadyInvalidTitle"))
		}
	})
}
