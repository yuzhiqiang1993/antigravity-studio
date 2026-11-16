package service

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// WakeAccount 真实向上游发送 streamGenerateContent 请求唤醒并探测指定账号会话
func (s *StudioService) WakeAccount(accountID string, targetModel string, prompt string) (*auth.AccountWakeResult, error) {
	accounts := s.accountStore.GetAccounts()
	var target *model.AccountInfo
	for i := range accounts {
		if accounts[i].ID == accountID {
			target = &accounts[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("account not found: %s", accountID)
	}

	token := target.Tokens.AccessToken
	if token == "" || (target.Tokens.ExpiryTimestamp > 0 && target.Tokens.ExpiryTimestamp <= time.Now().Unix()+60) {
		if target.Tokens.RefreshToken != "" {
			refreshed, err := s.refreshAccountToken(target.Tokens.RefreshToken)
			if err == nil && refreshed != "" {
				token = refreshed
			}
		}
	}

	return auth.WakeAccount(target, token, targetModel, prompt, s.clientRegistry)
}

// QuickWakeAccount 快捷唤醒指定单账号（支持 targets 并发探测与独立生命周期）。
func (s *StudioService) QuickWakeAccount(accountID string, targets []model.AccountWakeTarget, prompt string) (*model.AccountWakeItemState, error) {
	s.lifecycleMu.Lock()
	closed := s.closed
	s.lifecycleMu.Unlock()
	if closed {
		return nil, fmt.Errorf("服务已关闭")
	}
	if s.accountWake == nil {
		return nil, fmt.Errorf("账号唤醒服务未初始化")
	}
	return s.accountWake.WakeSingle(s.operationContext(), accountID, targets, prompt)
}

// StopQuickWakeAccount 中止指定单账号的快捷唤醒任务。
func (s *StudioService) StopQuickWakeAccount(accountID string) error {
	if s.accountWake == nil {
		return nil
	}
	s.accountWake.StopSingle(accountID)
	return nil
}

// PrepareAccountWake 初始化账号唤醒选择态与进度快照。
func (s *StudioService) PrepareAccountWake(accounts []model.AccountWakeSelectionAccount) model.AccountWakeProgress {
	if s.accountWake == nil {
		return model.AccountWakeProgress{States: map[string]model.AccountWakeItemState{}}
	}
	all := s.accountStore.GetAccounts()
	if len(accounts) == 0 {
		return s.accountWake.Prepare(all)
	}
	wanted := make(map[string]bool, len(accounts))
	for _, account := range accounts {
		wanted[account.AccountID] = true
	}
	filtered := make([]model.AccountInfo, 0, len(accounts))
	for _, account := range all {
		if wanted[account.ID] {
			filtered = append(filtered, account)
		}
	}
	return s.accountWake.Prepare(filtered)
}

// SetAccountWakeSelection 设置唤醒账号的选中态；传空 accountIDs 表示全选或全不选。
func (s *StudioService) SetAccountWakeSelection(accountIDs []string, selected bool) model.AccountWakeProgress {
	if s.accountWake == nil {
		return model.AccountWakeProgress{States: map[string]model.AccountWakeItemState{}}
	}
	return s.accountWake.SetSelected(accountIDs, selected)
}

// StartAccountWake 启动后端托管的批量账号唤醒任务。
func (s *StudioService) StartAccountWake(req model.AccountWakeRequest) error {
	s.lifecycleMu.Lock()
	closed := s.closed
	ctx := s.lifecycleCtx
	s.lifecycleMu.Unlock()
	if closed {
		return fmt.Errorf("服务已关闭")
	}
	if s.accountWake == nil {
		return fmt.Errorf("账号唤醒服务未初始化")
	}
	return s.accountWake.Start(ctx, req)
}

// StopAccountWake 中止当前批量唤醒任务。
func (s *StudioService) StopAccountWake() model.AccountWakeProgress {
	if s.accountWake == nil {
		return model.AccountWakeProgress{States: map[string]model.AccountWakeItemState{}}
	}
	return s.accountWake.Stop()
}

// GetAccountWakeProgress 返回当前批量唤醒进度。
func (s *StudioService) GetAccountWakeProgress() model.AccountWakeProgress {
	if s.accountWake == nil {
		return model.AccountWakeProgress{States: map[string]model.AccountWakeItemState{}}
	}
	return s.accountWake.GetProgress()
}

// GetAvailableClaudeModels 获取候选 Claude 官方模型（1:1 对齐 CMP getAvailableClaudeModels）
func (s *StudioService) GetAvailableClaudeModels() []auth.ClaudeModelOption {
	if s.claudeScreening == nil {
		return nil
	}
	officialModels := s.catalogProbe.Models()
	models := auth.ExtractClaudeModels(officialModels)
	s.claudeScreening.SetAvailableModels(models)
	return models
}

// PrepareClaudeScreening 初始化 Claude 批量筛查进度状态（1:1 对齐 CMP prepareScreening）
func (s *StudioService) PrepareClaudeScreening(defaultRounds, modelCount int) auth.ClaudeScreeningProgress {
	if s.claudeScreening == nil {
		return auth.ClaudeScreeningProgress{}
	}
	models := s.GetAvailableClaudeModels()
	if modelCount <= 0 {
		modelCount = len(models)
	}
	s.claudeScreening.PrepareScreening(s.accountStore.GetAccounts(), defaultRounds, modelCount)
	return s.claudeScreening.GetProgress()
}

// ToggleClaudeScreeningAccount 切换筛查单个账号的选中态
func (s *StudioService) ToggleClaudeScreeningAccount(accountID string, isSelected bool) {
	if s.claudeScreening != nil {
		s.claudeScreening.ToggleAccountSelection(accountID, isSelected)
	}
}

// SetAllClaudeScreeningSelected 批量切换筛查账号全选/全不选
func (s *StudioService) SetAllClaudeScreeningSelected(selected bool) {
	if s.claudeScreening != nil {
		s.claudeScreening.SetAllSelected(selected)
	}
}

// StartClaudeScreening 启动 Claude 批量发信筛查
func (s *StudioService) StartClaudeScreening(modelIDs []string, rounds, concurrency int) error {
	s.lifecycleMu.Lock()
	closed := s.closed
	ctx := s.lifecycleCtx
	s.lifecycleMu.Unlock()
	if closed {
		return fmt.Errorf("服务已关闭")
	}
	if s.claudeScreening == nil {
		return fmt.Errorf("筛查服务未初始化")
	}
	allOptions := s.GetAvailableClaudeModels()
	var selectedOptions []auth.ClaudeModelOption
	if len(modelIDs) > 0 {
		lookup := make(map[string]bool, len(modelIDs))
		for _, id := range modelIDs {
			lookup[id] = true
		}
		for _, opt := range allOptions {
			if lookup[opt.ID] {
				selectedOptions = append(selectedOptions, opt)
			}
		}
	} else {
		selectedOptions = allOptions
	}

	opts := auth.ScreeningOptions{
		Models:      selectedOptions,
		Rounds:      rounds,
		Concurrency: concurrency,
	}

	if ctx == nil {
		ctx = context.Background()
	}
	return s.claudeScreening.StartScreening(ctx, s.accountStore.GetAccounts(), opts)
}

// StopClaudeScreening 中止正在进行的 Claude 筛查
func (s *StudioService) StopClaudeScreening() {
	if s.claudeScreening != nil {
		s.claudeScreening.StopScreening()
	}
}

// ApplyClaudeScreeningResults 将筛查出的状态结果批量持久化回写账号库
func (s *StudioService) ApplyClaudeScreeningResults() (int, error) {
	if s.claudeScreening == nil {
		return 0, fmt.Errorf("筛查服务未初始化")
	}
	count, err := s.claudeScreening.ApplyScreeningResults()
	if count > 0 && s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
	}
	return count, err
}

// GetClaudeScreeningProgress 查询当前 Claude 筛查的实时进度
func (s *StudioService) GetClaudeScreeningProgress() auth.ClaudeScreeningProgress {
	if s.claudeScreening == nil {
		return auth.ClaudeScreeningProgress{}
	}
	return s.claudeScreening.GetProgress()
}

// GetHostActiveEmails 返回宿主当前（含 60s 宽限期）的活跃登录邮箱。
func (s *StudioService) GetHostActiveEmails() map[string]string {
	if s.hostAccountSync != nil {
		return s.hostAccountSync.ActiveHostEmails()
	}
	return map[string]string{"ide": "", "app_cli": "", "app": "", "cli": "", "vscode": ""}
}

// SyncHostAccounts 立即触发一次宿主账号同步（对齐 KMP syncHostAccounts）。
func (s *StudioService) SyncHostAccounts() []model.AccountInfo {
	if s.hostAccountSync != nil {
		if err := s.hostAccountSync.SyncContext(s.operationContext()); err != nil {
			log.Printf("[Host] sync accounts: %v", err)
		}
	}
	s.enforceRelayAccountCountGuard()
	accounts := s.accountStore.GetAccounts()
	if s.accountPool != nil {
		s.accountPool.CheckAndRestoreHostRelay()
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(accounts)
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return accountsForIPC(accounts)
}

// SwitchAccount 逐项更新认证并处理宿主，单项失败不撤销其他已完成项。
func (s *StudioService) SwitchAccount(req model.AccountSwitchRequest) (*model.AccountSwitchReport, error) {
	s.lifecycleMu.Lock()
	if s.closed {
		s.lifecycleMu.Unlock()
		return nil, context.Canceled
	}
	if s.lifecycleCtx == nil {
		s.lifecycleCtx, s.lifecycleCancel = context.WithCancel(context.Background())
	}
	ctx := s.lifecycleCtx
	// Close waits for in-flight updates and any item-local recovery before releasing the app lock.
	s.backgroundWG.Add(1)
	s.lifecycleMu.Unlock()
	defer s.backgroundWG.Done()

	if s.configStore != nil {
		host.DefaultProcessManager.SetCustomPaths(s.configStore.Get().CustomHostPaths)
	}
	report, err := func() (report *model.AccountSwitchReport, switchErr error) {
		if s.hostAccountSync != nil {
			if err := s.hostAccountSync.BeginSwitch(ctx, req.ApplyToAppCli || req.ApplyToIDE, req.ApplyToIDE); err != nil {
				return nil, err
			}
			defer func() { s.hostAccountSync.EndSwitch(switchErr) }()
		}
		coordinator := host.NewAccountSwitchCoordinator(s.accountStore, s.clientRegistry)
		return coordinator.ExecuteSwitchContext(ctx, req, func(phase string) {
			if s.eventBus != nil && ctx.Err() == nil {
				s.eventBus.Emit("account_switch_progress", map[string]any{"phase": phase})
			}
		})
	}()
	if report != nil {
		projected := *report
		projected.AppliedAccount = accountForIPC(report.AppliedAccount)
		report = &projected
	}

	if err == nil && s.hostAccountSync != nil {
		if syncErr := s.hostAccountSync.SyncContext(ctx); syncErr != nil {
			log.Printf("[Host] sync after switch: %v", syncErr)
		}
	}
	if ctx.Err() != nil {
		return report, err
	}
	if err == nil {
		s.handleHostActiveAccountChanged()
	}
	s.enforceRelayAccountCountGuard()
	if s.accountPool != nil {
		s.accountPool.CheckAndRestoreHostRelay()
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.Emit(EventHostActiveEmailsChanged, s.GetHostActiveEmails())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	s.notifySwitchResult(report, err)
	return report, err
}

// notifySwitchResult 在开启桌面通知时汇报切号结果。
//
// 只显示简短结果，文件和进程细节不进入桌面通知。
func (s *StudioService) notifySwitchResult(report *model.AccountSwitchReport, err error) {
	if err != nil {
		s.notifyDesktop("账号切换失败，请重试")
		return
	}
	if report == nil {
		return
	}
	if report.OverallStatus == model.SwitchOverallError {
		s.notifyDesktop("账号切换失败，请重试")
		return
	}
	if !report.PrimaryAccountUpdated {
		s.notifyDesktop("切号未完成，部分登录信息已更新，请重试")
		return
	}
	for _, target := range report.Targets {
		if target.Status == model.SwitchTargetFailed {
			s.notifyDesktop("账号已切换，部分应用更新未完成。启动或重启后请确认账号")
			return
		}
	}
	s.notifyDesktop("账号已切换，启动或重启应用后生效")
}

// GetQuotas 获取所有账号配额快照
func (s *StudioService) GetQuotas() map[string]model.AccountQuotaSnapshot {
	return s.accountStore.GetQuotas()
}

// GetQuotaRefreshStates 获取后台调度的真实倒计时和在途状态，不请求上游。
func (s *StudioService) GetQuotaRefreshStates() map[string]model.QuotaRefreshState {
	if s.quotaPoller == nil {
		return map[string]model.QuotaRefreshState{}
	}
	return s.quotaPoller.RefreshStates()
}

// RefreshQuotas 向 Google 官方上游真实拉取所有账号的最新配额。
func (s *StudioService) RefreshQuotas() (map[string]model.QuotaRefreshResult, error) {
	return s.quotaService.RefreshAll(s.operationContext())
}

// RefreshAccountQuota 单独向 Google 官方上游真实拉取指定账号的最新配额。
func (s *StudioService) RefreshAccountQuota(accountID string) (*model.QuotaRefreshResult, error) {
	return s.quotaService.RefreshAccount(s.operationContext(), accountID)
}

// refreshAccountToken 用 refreshToken 换取新的 accessToken，并回写到账号存储。
//
// 供 `SyncOfficialModels` 与代理链路的 401 自动续期复用。
func (s *StudioService) refreshAccountToken(refreshToken string) (string, error) {
	return s.refreshAccountTokenContext(s.operationContext(), refreshToken)
}

func (s *StudioService) refreshAccountTokenContext(ctx context.Context, refreshToken string) (string, error) {
	var acc *model.AccountInfo
	if s.accountStore != nil {
		for _, a := range s.accountStore.GetAccounts() {
			if a.Tokens.RefreshToken == refreshToken {
				copyA := a
				acc = &copyA
				break
			}
		}
	}
	accessToken, expiresAt, err := auth.GetDefaultOAuthManager().RefreshAccessTokenContext(ctx, refreshToken, acc, s.clientRegistry)
	if err != nil {
		return "", err
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	// 回写新 token 到对应账号
	accounts := s.accountStore.GetAccounts()
	for i := range accounts {
		if accounts[i].Tokens.RefreshToken == refreshToken {
			accounts[i].Tokens.AccessToken = accessToken
			accounts[i].Tokens.ExpiryTimestamp = expiresAt
			if saveErr := s.accountStore.SaveAccount(accounts[i]); saveErr == nil && s.eventBus != nil {
				s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
			}
			break
		}
	}
	return accessToken, nil
}
