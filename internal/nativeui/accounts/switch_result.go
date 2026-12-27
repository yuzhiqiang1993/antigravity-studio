package accounts

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (d *sheet) finishSwitch(req model.AccountSwitchRequest, report *model.AccountSwitchReport) {
	var issues, mismatch []string
	var pending, cliMismatch bool
	if report.Targets["system"].Status == model.SwitchTargetFailed || report.Targets["shared_file"].Status == model.SwitchTargetFailed {
		issues = append(issues, d.T("accountsSwitchSharedFailed"))
	}
	for _, host := range []struct {
		key     string
		restart bool
	}{
		{model.HostTypeIDE, req.RestartIDE}, {model.HostTypeApp, req.RestartApp},
		{model.HostTypeExtension, req.RestartVSCode}, {model.HostTypeCLI, false},
	} {
		item := report.Targets[host.key]
		name := model.HostDisplayName(host.key)
		switch {
		case host.key == model.HostTypeApp && item.Status == model.SwitchTargetFailed && item.ActualEmail != nil:
			issues = append(issues, d.T("accountsSwitchAppMismatch"))
		case item.Status == model.SwitchTargetFailed || item.RollbackIncomplete:
			issues = append(issues, name+" · "+d.T("accountsHostSwitchFailed"))
		case item.Status == model.SwitchTargetPendingRestart:
			pending = true
			if host.restart {
				issues = append(issues, name+" · "+d.T("accountsSwitchAppPending"))
			} else if item.ActualEmail != nil && !strings.EqualFold(*item.ActualEmail, report.TargetEmail) {
				// 热切时只有明确读到其他账号才提示重试。无法确认进程归属不代表切号失败。
				if host.key == model.HostTypeCLI {
					cliMismatch = true
				} else {
					mismatch = append(mismatch, name)
				}
			}
		}
	}
	var hints []string
	if len(mismatch) > 0 {
		hints = append(hints, strings.Join(mismatch, " · ")+" · "+d.T("accountsSwitchHotReloadHint"))
	}
	if cliMismatch {
		hints = append(hints, d.T("accountsSwitchCliManualRestart"))
	}
	if report.PrimaryAccountUpdated && len(issues) == 0 && (report.OverallStatus == model.SwitchOverallSuccess || pending) {
		d.close()
		msg, tone := d.T("accountsHostSwitchSuccess"), good
		if len(hints) > 0 {
			msg, tone = strings.Join(hints, "\n"), warn
		}
		d.report(req.TargetAccountID, msg, tone, true)
		d.Toast(msg)
		return
	}
	issues = append(issues, hints...)
	msg := d.T("noticeSwitchPartial")
	if !report.PrimaryAccountUpdated {
		msg = d.T("accountsSwitchPrimaryNotUpdated")
	}
	d.report(req.TargetAccountID, msg, warn, true)
	if !d.current() {
		d.Toast(msg)
		return
	}
	d.openDialog(sheetOptions{
		title: d.T("accountsSwitchDialogTitle"), icon: "triangle-alert", iconColor: warn, width: 480,
		footer: func(r *sheet) { kit.DialogOutlineButton(r.T("commonClose"), "", r.close) },
	}, func(r *sheet) {
		ui.Column().Style(kit.DialogBannerStyle(warn)).Children(func() {
			ui.Text(msg).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(warn))
		})
		if len(issues) > 0 {
			ui.Column().Style(kit.DialogCardStyle, s.Gap(6)).Children(func() {
				for _, text := range issues {
					ui.Text(text).Style(s.FontSize(12.5), s.LineHeight(1.5))
				}
			})
		}
	})
}
