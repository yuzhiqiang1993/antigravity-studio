package accountmgr

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/account"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hostroute"
)

func ActiveEmails(sync *account.HostAccountSyncService) map[string]string {
	if sync != nil {
		return sync.ActiveHostEmails()
	}
	return map[string]string{"ide": "", "app_cli": "", "app": "", "cli": "", "vscode": ""}
}

// SyncHostAuthorization 只在账号页主动请求时验证宿主凭据，不加入后台同步。
func (s *Service) SyncHostAuthorization(accountID string) error {
	ctx, release, ok := s.Tasks.AcquireForeground()
	if !ok {
		return context.Canceled
	}
	defer release()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := s.HostSync.SyncHostAuthorization(ctx, accountID, s.OAuth); err != nil {
		return err
	}
	s.emitMutation()
	s.RefreshAfterSignIn(&model.AccountInfo{ID: accountID})
	return nil
}

// SyncHostAccounts 立即触发一次宿主账号同步。
func (s *Service) SyncHostAccounts() []model.AccountInfo {
	if s.HostSync != nil {
		if err := s.HostSync.SyncContext(s.Tasks.OperationContext()); err != nil {
			log.Printf("[Host] sync accounts: %v", err)
		}
	}
	s.EnforceRelay()
	accounts := s.Accounts.AccountsSnapshotReadOnly()
	if s.Pool != nil {
		s.Pool.CheckAndRestoreHostRelay()
	}
	if s.Events != nil {
		s.Events.EmitAccountListChanged(accounts)
		s.Events.EmitAccountPoolServingChanged()
	}
	return ListForIPC(accounts)
}

// SwitchAccount 逐项更新认证并处理宿主，单项失败不撤销其他已完成项。
func (s *Service) SwitchAccount(req model.AccountSwitchRequest) (*model.AccountSwitchReport, error) {
	// Close waits for in-flight updates and any item-local recovery before releasing the app lock.
	ctx, release, ok := s.Tasks.AcquireForeground()
	if !ok {
		return nil, context.Canceled
	}
	defer release()

	hostroute.SyncLaunchConfig(s.Processes, s.Config)
	report, err := func() (report *model.AccountSwitchReport, switchErr error) {
		if s.HostSync != nil {
			// 先暂停并发导入，校验通过后再失效宿主身份，避免切号被拦截时清空运行态。
			if err := s.HostSync.BeginSwitch(ctx, false, false); err != nil {
				return nil, err
			}
			defer func() {
				s.HostSync.EndSwitchCommitted(report != nil && report.PrimaryAccountUpdated, switchErr)
			}()
		}
		coordinator := account.NewAccountSwitchCoordinator(s.Accounts, s.Clients, s.OAuth, s.Processes, s.Ownership, s.Credentials)
		if s.HostSync != nil {
			coordinator.BeforeApply = s.HostSync.PrepareForSwitch
		}
		return coordinator.ExecuteSwitchContext(ctx, req, nil)
	}()
	if report != nil {
		projected := *report
		projected.AppliedAccount = ForIPC(report.AppliedAccount)
		report = &projected
	}

	if err == nil && s.HostSync != nil {
		if report != nil && report.PrimaryAccountUpdated {
			appliedEmail := strings.TrimSpace(report.AppliedAccount.Profile.Email)
			if model.IsValidAccountEmail(appliedEmail) {
				if req.ApplyToAppCli && report.Targets[model.HostTypeApp].Status == model.SwitchTargetConfirmed {
					s.HostSync.RecordObservedHostEmail(model.HostTypeApp, appliedEmail)
				}
				if req.ApplyToIDE && report.Targets[model.HostTypeIDE].Status == model.SwitchTargetConfirmed {
					s.HostSync.RecordObservedHostEmail(model.HostTypeIDE, appliedEmail)
				}
			}
		}
		if syncErr := s.HostSync.SyncContext(ctx); syncErr != nil {
			log.Printf("[Host] sync after switch: %v", syncErr)
		}
	}
	if ctx.Err() != nil {
		return report, err
	}
	if err == nil || (report != nil && report.PrimaryAccountUpdated && errors.Is(err, account.ErrSwitchRollbackIncomplete)) {
		s.HostChanged()
	}
	rpcErr := err
	if report != nil && errors.Is(err, account.ErrSwitchRollbackIncomplete) {
		rpcErr = nil
	}
	s.EnforceRelay()
	if s.Pool != nil {
		s.Pool.CheckAndRestoreHostRelay()
	}
	if s.Events != nil {
		s.Events.EmitAccountListChanged(s.Accounts.AccountsSnapshotReadOnly())
		s.Events.EmitHostActiveEmailsChanged(ActiveEmails(s.HostSync))
		s.Events.EmitAccountPoolServingChanged()
	}
	s.notifySwitchResult(report, rpcErr)
	return report, rpcErr
}

// notifySwitchResult 在开启桌面通知时汇报切号结果。
//
// 只显示简短结果，文件和进程细节不进入桌面通知。
func (s *Service) notifySwitchResult(report *model.AccountSwitchReport, err error) {
	if errors.Is(err, account.ErrMissingAICodeScope) {
		s.Notify(account.ErrMissingAICodeScope.Error())
		return
	}
	if err != nil {
		s.Notify("账号切换失败，请重试")
		return
	}
	if report == nil {
		return
	}
	if report.Targets["shared_file"].Status == model.SwitchTargetFailed && report.Targets["system"].Status != model.SwitchTargetConfigured {
		s.Notify("共享登录信息未生效，请退出 Antigravity App，检查系统凭据和文件访问权限后重试")
		return
	}
	if report.OverallStatus == model.SwitchOverallError {
		s.Notify("账号切换失败，请重试")
		return
	}
	if !report.PrimaryAccountUpdated {
		s.Notify("切号未完成，部分登录信息已更新，请重试")
		return
	}
	if report.OverallStatus == model.SwitchOverallWarning {
		app := report.Targets[model.HostTypeApp]
		switch {
		case app.Status == model.SwitchTargetFailed && app.ActualEmail != nil:
			s.Notify("Antigravity App 重启后仍在使用其他账号，请在应用内核对登录状态")
		case app.Status == model.SwitchTargetPendingRestart:
			s.Notify("尚未确认 Antigravity App 已切换，请在应用内核对账号，必要时重启应用")
		default:
			s.Notify("Studio 主账号已更新，部分应用的登录状态尚未确认，请在启动或重启后核对账号")
		}
		return
	}
	s.Notify("账号已切换，启动或重启应用后生效")
}
