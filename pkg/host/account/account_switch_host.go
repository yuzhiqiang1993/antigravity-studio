package account

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

const (
	switchVerifyTimeout      = 6 * time.Second
	appRestartVerifyTimeout  = 15 * time.Second
	switchVerifyPollInterval = 400 * time.Millisecond
)

type switchHostTargetSpec struct {
	key     string
	host    model.HostType
	apply   bool
	restart bool
}

func (c *AccountSwitchCoordinator) processSwitchHostTarget(
	ctx context.Context,
	target switchHostTargetSpec,
	account model.AccountInfo,
	initialErr error,
	report *model.AccountSwitchReport,
	progress func(string),
) (bool, error, error) {
	if err := ctx.Err(); err != nil {
		return false, nil, err
	}
	progress("3/4 正在处理 " + host.HostTypeLabel(target.host) + "...")
	processes, controlErr := c.processManager.FindSwitchHostProcessesContext(ctx, target.host)
	scan, scanErr := c.hostManager.ScanHostsContext(ctx)
	running := len(processes) > 0 || (scanErr == nil && len(scan.PidsFor(target.host)) > 0)
	if target.host == model.HostTypeIDE {
		report.IDEWasRunning = report.IDEWasRunning || running
	} else if target.host == model.HostTypeApp {
		report.AppWasRunning = report.AppWasRunning || running
	}

	var notes []string
	discoveryErr := errors.Join(initialErr, scanErr, controlErr)
	if discoveryErr != nil {
		notes = append(notes, "进程状态/归属无法完全确认，未知进程未终止，请手动重新启动: "+discoveryErr.Error())
	}
	var rollbackErr error
	stopped := false
	if target.restart && len(processes) > 0 {
		var stopErr error
		stopped, stopErr = c.processManager.TerminateSwitchHostContext(ctx, target.host)
		if stopErr != nil {
			notes = append(notes, "自动停止未完全完成，请手动重新启动: "+stopErr.Error())
		}
		if stopped {
			rollbackErr = c.repairSharedCredentialsAfterHostStop(ctx, account, report, target.host == model.HostTypeApp)
		}
	} else if running {
		if target.host == model.HostTypeCLI {
			notes = append(notes, "CLI 未终止，请在终端手动重新启动")
		} else {
			notes = append(notes, "未确认重启此运行宿主，未自动重启，请手动重新启动")
		}
	}
	if err := ctx.Err(); err != nil {
		return false, rollbackErr, err
	}

	shared := sharedSwitchTargetsUpdated(report)
	item, written := c.applySwitchHostCredentials(ctx, target.host, account, shared, running || discoveryErr != nil)
	report.Targets[target.key] = item
	if err := ctx.Err(); err != nil {
		return written, rollbackErr, err
	}
	var appStorageBefore time.Time
	var appLaunched bool
	if stopped {
		if target.host == model.HostTypeApp {
			_, appStorageBefore = c.credentials.readAppStorageEmailWithTime()
		}
		// 仅重开本次确实安全停止的宿主；停止失败或未运行的应用不启动。
		if err := c.processManager.LaunchHostContext(ctx, target.host); err != nil {
			notes = append(notes, "启动失败，请手动重新启动: "+err.Error())
		} else {
			appLaunched = target.host == model.HostTypeApp
		}
	}
	if err := ctx.Err(); err != nil {
		return written, rollbackErr, err
	}
	if (shared || written) && item.Status != model.SwitchTargetFailed {
		if len(notes) > 0 && !appLaunched {
			item.Status = model.SwitchTargetPendingRestart
		} else {
			item, notes = c.verifySwitchHostRuntime(ctx, target.host, account.Profile.Email, stopped, appStorageBefore, item, notes)
		}
	}
	if len(notes) > 0 {
		if item.Message != nil {
			notes = append([]string{*item.Message}, notes...)
		}
		message := strings.Join(notes, "；")
		item.Message = &message
	}
	report.Targets[target.key] = item
	return written, rollbackErr, nil
}

func (c *AccountSwitchCoordinator) applySwitchHostCredentials(
	ctx context.Context, hostType model.HostType, account model.AccountInfo, shared, runningOrUnknown bool,
) (model.AccountSwitchTargetResult, bool) {
	item := switchTargetResult(model.SwitchTargetNotAvailable, "此宿主无单独认证库")
	written := false
	if hostType == model.HostTypeIDE || hostType == model.HostTypeApp {
		item, written = c.updateSwitchStateDB(ctx, hostType, account)
	}
	// 不用共享回退掩盖原生 DB 的失败；缺失 DB 不算独立写入成功。
	if item.Status == model.SwitchTargetNotAvailable && shared {
		if runningOrUnknown {
			item = switchTargetResult(model.SwitchTargetConfigured, "未写入单独认证库；共享认证已更新，运行账号尚未确认")
		} else {
			item = switchTargetResult(model.SwitchTargetNotAvailable, "未检测到运行宿主或单独认证库；共享认证已更新，未启动宿主")
		}
	}
	return item, written
}

// verifySwitchHostRuntime 只认独立运行态证据，刚重启的宿主在 verifyCtx 窗口内轮询等待就绪。
func (c *AccountSwitchCoordinator) verifySwitchHostRuntime(
	ctx context.Context,
	hostType model.HostType,
	targetEmail string,
	stopped bool,
	appStorageBefore time.Time,
	item model.AccountSwitchTargetResult,
	notes []string,
) (model.AccountSwitchTargetResult, []string) {
	timeout := switchVerifyTimeout
	restartedApp := stopped && hostType == model.HostTypeApp
	if restartedApp {
		timeout = appRestartVerifyTimeout
	}
	verifyCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	pollInterval := switchVerifyPollInterval
	var lastScanErr error
	var sawRunning bool
	var mismatch *string
	for {
		current, err := c.hostManager.ScanHostsContext(verifyCtx)
		lastScanErr = err
		if err == nil && len(current.PidsFor(hostType)) > 0 {
			sawRunning = true
			email, probeErr := c.hostManager.ReadHostActiveEmailContext(verifyCtx, hostType, current)
			// 直连 App 可能不提供语言服务邮箱。只认重开后由 App 自己更新的登录记录。
			if restartedApp && (probeErr != nil || email == nil) {
				if observed, changed := c.credentials.readAppStorageEmailWithTime(); observed != "" && changed.After(appStorageBefore) {
					email, probeErr = &observed, nil
				}
			}
			if probeErr == nil && email != nil {
				if strings.EqualFold(strings.TrimSpace(*email), targetEmail) {
					confirmed := switchTargetResult(model.SwitchTargetConfirmed, "已通过运行态确认此宿主使用目标账号")
					confirmed.ActualEmail = email
					return confirmed, notes
				}
				mismatch = email
			}
		} else if err == nil && !stopped {
			// 宿主原本未运行且本次未启动，直接结束核验不等待。
			return item, notes
		}
		if verifyCtx.Err() != nil {
			break
		}
		if !network.SleepContext(verifyCtx, pollInterval) {
			break
		}
		if verifyCtx.Err() != nil {
			break
		}
	}

	var note string
	switch {
	case restartedApp && mismatch != nil:
		failed := switchTargetResult(model.SwitchTargetFailed, "App 重启后仍在使用其他账号，请在应用内核对登录状态")
		failed.ActualEmail = mismatch
		return failed, notes
	case sawRunning:
		note = "运行账号尚未确认，请检查账号并在必要时手动重新启动"
	case lastScanErr != nil:
		note = "无法复核运行状态，请手动重新启动: " + lastScanErr.Error()
	case stopped:
		note = "重开后尚未检测到运行进程，请检查或手动重新启动"
	}
	if note != "" {
		notes = append(notes, note)
		if item.Status != model.SwitchTargetFailed {
			item.Status = model.SwitchTargetPendingRestart
		}
	}
	return item, notes
}
