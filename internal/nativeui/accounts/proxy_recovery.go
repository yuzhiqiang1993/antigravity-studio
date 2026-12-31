package accounts

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (v *page) proxyRiskCount(id string) int {
	return v.serving.Get().proxyRisk[id]
}

func (v *page) proxyRiskNotice() {
	ui.Show(func() bool { return len(v.serving.Get().proxyRisk) > 0 }, func() {
		ui.Row().Style(noticeStyle, s.BorderColor(warn.Alpha(.38)), s.Background(warn.Alpha(.08))).Children(func() {
			kit.Icon("triangle-alert", 14).Style(s.TextColor(warn), s.NoShrink(true))
			ui.Text(func() string {
				return v.T("accountsProxyRiskNotice", "count", strconv.Itoa(len(v.serving.Get().proxyRisk)))
			}).Style(stretch, s.SingleLine(true))
			ui.ButtonBase().Label(v.T("accountsProxyRiskFixAction")).Style(linkStyle, s.FontWeight(s.Semibold)).OnClick(func() {
				if first := v.firstProxyRiskEntry(); first != nil {
					v.proxy(first)
				}
			}).Children(func() { ui.Text(v.T("accountsProxyRiskFixAction")) })
			ui.ButtonBase().Label(v.T("accountsProxyOpenNodeCheck")).Style(linkStyle).OnClick(func() {
				v.Navigate("network")
			}).Children(func() { ui.Text(v.T("accountsProxyOpenNodeCheck")) })
		})
	})
}

func (v *page) firstProxyRiskEntry() *entry {
	d := v.data.Peek()
	if d == nil {
		return nil
	}
	risks := v.serving.Peek().proxyRisk
	for _, e := range d.accounts {
		if risks[e.ID] > 0 {
			return e
		}
	}
	return nil
}

func (v *page) proxyRecoveryDialog(e *entry, cfg model.AccountProxyConfig) {
	enabled := ui.NewSignal(cfg.Enabled)
	f := newProxyDraft(cfg)
	planSig := ui.NewSignal[*model.AccountProxyRecoveryPlan](nil)
	syncBrowser := ui.NewSignal(true)
	selectedRegion := ui.NewSignal("")
	v.loadProxyRecoveryPlan(e.ID, planSig)

	apply := func(d *sheet, test bool) {
		v.submitProxyRecovery(d, e, cfg, enabled, f, planSig, syncBrowser, selectedRegion, test)
	}
	v.openDialog(sheetOptions{
		title:         v.T("accountsProxyConfigTitle"),
		subtitle:      v.Mask(e.Profile.Email),
		icon:          "network",
		width:         560,
		footerBetween: true,
		footer: func(d *sheet) {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				kit.DialogOutlineButton(d.T("accountsProxyTestBtn"), "activity", func() { apply(d, true) }).Disabled(func() bool { return !enabled.Get() || d.Busy("proxy") })
				kit.DialogQuietButton(d.T("accountsProxyOpenNodeCheck"), "radio", func() { d.close(); d.Navigate("network") })
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				kit.DialogOutlineButton(d.T("commonCancel"), "", d.close)
				kit.DialogPrimaryButton(d.T("commonSave"), "save", func() { apply(d, false) }).Disabled(func() bool { return d.Busy("proxy") })
			})
		},
	}, func(d *sheet) {
		d.proxyRecoveryBanner(planSig)
		d.proxyCandidatePicker(planSig, enabled, f, selectedRegion)
		d.proxyManualFields(enabled, f, selectedRegion)
		d.proxySyncBrowserRow(planSig, enabled, syncBrowser)
	})
}

func (v *page) loadProxyRecoveryPlan(accountID string, target *ui.Signal[*model.AccountProxyRecoveryPlan]) {
	svc := v.Svc
	var plan model.AccountProxyRecoveryPlan
	v.Load("proxy-recovery:"+accountID, func() error {
		var err error
		plan, err = svc.GetAccountProxyRecoveryPlan(accountID)
		return err
	}, func(err error) {
		if err == nil {
			copied := plan
			target.Set(&copied)
		}
	})
}

func (v *page) submitProxyRecovery(
	d *sheet,
	e *entry,
	cfg model.AccountProxyConfig,
	enabled *ui.Signal[bool],
	f *proxyDraft,
	planSig *ui.Signal[*model.AccountProxyRecoveryPlan],
	syncBrowser *ui.Signal[bool],
	selectedRegion *ui.Signal[string],
	test bool,
) {
	var next *model.AccountProxyConfig
	if enabled.Peek() {
		var reason string
		next, reason = f.config()
		if reason != "" {
			d.Toast(d.T(reason))
			return
		}
	}
	if test {
		if next != nil {
			d.testProxy(e.ID, *next)
		}
		return
	}
	svc, id := v.Svc, e.ID
	if next == nil {
		saveInherit := func() {
			failure := errors.New(d.T("settingsConfigSaveFailed", "error", d.T("commonUnknownError")))
			d.Do("proxy", func() error {
				if svc.UpdateAccountProxyConfig(id, nil) != nil {
					return failure
				}
				return nil
			}, func() { d.saved(d.T("settingsConfigSaved")) })
		}
		if cfg.Enabled {
			d.Confirm(d.T("accountsProxyInheritGlobal"), d.Mask(e.Profile.Email), saveInherit)
		} else {
			saveInherit()
		}
		return
	}
	plan := planSig.Peek()
	wantSync := plan != nil && plan.BoundBrowserProfileID != "" && syncBrowser.Peek()
	req := model.ApplyAccountProxyFixRequest{
		AccountID:          id,
		Protocol:           next.Protocol,
		Host:               next.Host,
		Port:               next.Port,
		Username:           next.Username,
		Password:           next.Password,
		Region:             selectedRegion.Peek(),
		SyncBrowserProfile: wantSync,
	}
	var result model.ApplyAccountProxyFixResult
	failure := errors.New(d.T("settingsConfigSaveFailed", "error", d.T("commonUnknownError")))
	d.Do("proxy", func() error {
		var err error
		result, err = svc.ApplyAccountProxyFix(req)
		if err != nil {
			return failure
		}
		return nil
	}, func() {
		v.loadBrowsers()
		if result.BrowserSynced && result.BrowserProfileName != "" {
			d.saved(d.T("accountsProxyFixedWithBrowser", "name", result.BrowserProfileName))
			return
		}
		d.saved(d.T("settingsConfigSaved"))
	})
}

func (d *sheet) proxyRecoveryBanner(planSig *ui.Signal[*model.AccountProxyRecoveryPlan]) {
	ui.Show(func() bool {
		p := planSig.Get()
		return p != nil && p.ConsecutiveFailures > 0
	}, func() {
		ui.Row().Style(kit.DialogBannerStyle(warn), s.Align(s.Center), s.Gap(8)).Children(func() {
			kit.Icon("triangle-alert", 14).Style(s.TextColor(warn), s.NoShrink(true))
			ui.Text(func() string {
				if p := planSig.Get(); p != nil {
					return d.T("accountsProxyRecoveryBanner", "count", strconv.Itoa(p.ConsecutiveFailures))
				}
				return ""
			}).Style(stretch, s.FontSize(12), s.LineHeight(1.45))
		})
	})
}

func (d *sheet) proxyCandidatePicker(
	planSig *ui.Signal[*model.AccountProxyRecoveryPlan],
	enabled *ui.Signal[bool],
	f *proxyDraft,
	selectedRegion *ui.Signal[string],
) {
	ui.Show(func() bool {
		p := planSig.Get()
		return !d.Private && p != nil && len(p.Candidates) > 0
	}, func() {
		ui.Column().Style(kit.DialogSoftCardStyle, s.Gap(8)).Children(func() {
			ui.Text(d.T("accountsProxyCandidatesTitle")).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
			ui.Dynamic(func() {
				p := planSig.Get()
				if p == nil {
					return
				}
				limit := min(4, len(p.Candidates))
				ui.Row().Style(line, s.Wrap(true), s.Gap(6)).Children(func() {
					for _, cand := range p.Candidates[:limit] {
						d.proxyCandidateChip(cand, enabled, f, selectedRegion)
					}
				})
			})
		})
	})
}

func (d *sheet) proxyCandidateChip(
	cand model.AccountProxyRecoveryCandidate,
	enabled *ui.Signal[bool],
	f *proxyDraft,
	selectedRegion *ui.Signal[string],
) {
	parts := []string{fmt.Sprintf("%s %d", strings.ToUpper(cand.Protocol), cand.Port)}
	if cand.Region != "" {
		parts = append(parts, cand.Region)
	}
	if cand.LatencyMs > 0 {
		parts = append(parts, fmt.Sprintf("%dms", cand.LatencyMs))
	}
	if cand.Recommended {
		parts = append(parts, d.T("accountsProxyCandidateRecommended"))
	}
	label := strings.Join(parts, " · ")
	tip := cand.Label
	if cand.NodeName != "" {
		tip = cand.NodeName + " · " + tip
	}
	tone := s.Palette.Border.Alpha(.55)
	if cand.Recommended {
		tone = good.Alpha(.45)
	} else if !cand.Reachable {
		tone = warn.Alpha(.35)
	}
	ui.ButtonBase().Style(chipStyle, s.Height(26), s.Padding(0, 9), s.FontSize(11.5), s.BorderColor(tone),
		s.When(cand.Recommended, s.Background(good.Alpha(.08)), s.TextColor(good))).
		Label(label).Tooltip(tip).OnClick(func() {
		enabled.Set(true)
		f.protocol.Set(cand.Protocol)
		f.host.Set(cand.Host)
		f.port.Set(strconv.Itoa(cand.Port))
		f.addressChanged()
		selectedRegion.Set(cand.Region)
	}).Children(func() {
		if cand.Reachable {
			dot(6, good)
		} else {
			dot(6, warn)
		}
		ui.Text(label).Style(s.SingleLine(true))
	})
}

func (d *sheet) proxyManualFields(enabled *ui.Signal[bool], f *proxyDraft, selectedRegion *ui.Signal[string]) {
	ui.Column().Style(kit.DialogCardStyle).Children(func() {
		kit.Checkbox(enabled, d.T("accountsProxyCustomDedicated"))
		ui.Show(enabled, func() {
			onAddrEdit := func() {
				f.addressChanged()
				selectedRegion.Set("")
			}
			ui.Row().Style(line).Children(func() {
				kit.DialogSelect(f.protocol, []string{model.OutboundProxyProtocolHTTP, model.OutboundProxyProtocolSOCKS5}, strings.ToUpper).Label(d.T("accountsProxyConfigTitle")).OnChange(onAddrEdit)
				ui.TextInput(f.host).Password(func() bool { return d.Private || strings.Contains(f.host.Get(), "@") }).OnChange(onAddrEdit).Placeholder(d.T("accountsProxyHost")).Label(d.T("accountsProxyHost")).Style(stretch)
				ui.TextInput(f.port).Password(d.Private).OnChange(onAddrEdit).Placeholder(d.T("accountsProxyPort")).Label(d.T("accountsProxyPort")).Style(s.Width(100))
			})
			ui.Row().Style(line).Children(func() {
				ui.TextInput(f.user).Password(true).Label(d.T("accountsProxyUsername")).Placeholder(d.T("accountsProxyUsername")).Style(stretch)
				ui.TextInput(f.password).Password(true).Label(d.T("accountsProxyPassword")).Placeholder(d.T("accountsProxyPassword")).Style(stretch)
			})
		}, func() { kit.Muted(d.T("accountsProxyInheritGlobalDesc")) })
	})
}

func (d *sheet) proxySyncBrowserRow(
	planSig *ui.Signal[*model.AccountProxyRecoveryPlan],
	enabled *ui.Signal[bool],
	syncBrowser *ui.Signal[bool],
) {
	ui.Show(func() bool {
		p := planSig.Get()
		return enabled.Get() && p != nil && p.BoundBrowserProfileID != ""
	}, func() {
		ui.Row().Style(kit.DialogSoftCardStyle, s.Align(s.Center)).Children(func() {
			ui.Dynamic(func() {
				p := planSig.Get()
				if p == nil {
					return
				}
				name := p.BoundBrowserName
				if d.Private {
					name = d.T("browserTabManaged")
				}
				kit.Checkbox(syncBrowser, d.T("accountsProxySyncBrowserLabel", "name", name))
			})
		})
	})
}
