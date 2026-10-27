package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// ErrSwitchRollbackIncomplete 表示宿主凭据未完整恢复，自动同步须暂停至后续切号成功。
var ErrSwitchRollbackIncomplete = errors.New("切号回滚不完整")

// AccountSwitchCoordinator 负责 1:1 对齐 CMP 的宿主切号事务协调与物理凭据注入
type AccountSwitchCoordinator struct {
	mu             sync.Mutex
	accountStore   *store.AccountStore
	processManager *ProcessManager
	hostManager    *HostManager
	clientRegistry *network.Registry
	// switchLock 跨进程切号排他锁，防止外部 Cockpit/VSCode 插件并发切号。
	// 1:1 对齐 Kotlin `CrossProcessAccountSwitchLock`。
	switchLock *CrossProcessAccountSwitchLock
}

// NewAccountSwitchCoordinator 为指定账号仓储创建独立协调器。
// 禁止用进程级 singleton 复用首个 store，否则测试与多实例会串账号。
func NewAccountSwitchCoordinator(accountStore *store.AccountStore, registries ...*network.Registry) *AccountSwitchCoordinator {
	var registry *network.Registry
	if len(registries) > 0 {
		registry = registries[0]
	}
	hostManager := NewHostManager()
	DefaultProcessManager.customPathsMu.RLock()
	hostManager.SetCustomPaths(DefaultProcessManager.customPaths)
	DefaultProcessManager.customPathsMu.RUnlock()
	return &AccountSwitchCoordinator{
		clientRegistry: registry,
		accountStore:   accountStore,
		processManager: DefaultProcessManager,
		hostManager:    hostManager,
		switchLock:     NewCrossProcessAccountSwitchLock(""),
	}
}

// CrossProcessLockFile 返回跨进程切号锁文件路径（供诊断与测试断言）。
func (c *AccountSwitchCoordinator) CrossProcessLockFile() string {
	if c.switchLock == nil {
		return ""
	}
	return c.switchLock.LockFile()
}

// GetDefaultSwitchCoordinator 兼容旧调用，每次按传入 store 创建独立协调器。
func GetDefaultSwitchCoordinator(accountStore *store.AccountStore) *AccountSwitchCoordinator {
	return NewAccountSwitchCoordinator(accountStore)
}

// FileSnapshot 记录单个被修改文件的原始状态用于回滚
type FileSnapshot struct {
	Path           string
	Existed        bool
	OriginalBytes  []byte
	WriteAttempted bool
}

// SwitchOriginalState 切号前的物理快照
type SwitchOriginalState struct {
	Files                 []FileSnapshot
	AccountStore          *store.AccountStore
	PreviousActiveID      string
	PreviousActiveFlags   map[string]bool
	PreviousAccountTokens map[string]model.OAuthTokens
	SystemCredential      *SystemCredentialSnapshot
	SystemWriteAttempted  bool
	AccountWriteAttempted bool
	credentialStore       SystemCredentialStore
	credentialFiles       []string
	stateDatabases        []*stateDbCredentialSnapshot
}

func (s *SwitchOriginalState) Rollback() error {
	var failures []error
	for i := len(s.stateDatabases) - 1; i >= 0; i-- {
		snap := s.stateDatabases[i]
		if !snap.writeAttempted {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		err := snap.restore(ctx)
		cancel()
		if err != nil {
			failures = append(failures, fmt.Errorf("恢复数据库凭据 %s: %w", snap.path, err))
		}
	}
	for i := len(s.Files) - 1; i >= 0; i-- {
		snap := s.Files[i]
		if !snap.WriteAttempted {
			continue
		}
		var err error
		if snap.Existed {
			err = store.WriteFileAtomically(snap.Path, snap.OriginalBytes, true)
		} else {
			err = os.Remove(snap.Path)
			if errors.Is(err, os.ErrNotExist) {
				err = nil
			}
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("恢复文件 %s: %w", snap.Path, err))
		}
	}
	if s.SystemWriteAttempted {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := s.credentialStore.Restore(ctx, s.SystemCredential)
		cancel()
		if err != nil {
			failures = append(failures, fmt.Errorf("恢复系统凭据: %w", err))
		}
	}
	if s.AccountWriteAttempted && s.AccountStore != nil {
		if err := s.AccountStore.RestoreSwitchState(s.PreviousActiveID, s.PreviousActiveFlags, s.PreviousAccountTokens); err != nil {
			failures = append(failures, fmt.Errorf("恢复账号存储: %w", err))
		}
	}
	if err := errors.Join(failures...); err != nil {
		return fmt.Errorf("%w: %w", ErrSwitchRollbackIncomplete, err)
	}
	return nil
}

func (s *SwitchOriginalState) beforeFileWrite(path string) error {
	for i := range s.Files {
		if s.Files[i].Path == path {
			s.Files[i].WriteAttempted = true
			return nil
		}
	}
	return fmt.Errorf("拒绝写入未捕获快照的文件: %s", path)
}

func (s *SwitchOriginalState) beforeStateDbWrite(path string) error {
	for _, snapshot := range s.stateDatabases {
		if snapshot.path == path {
			snapshot.writeAttempted = true
			return nil
		}
	}
	return fmt.Errorf("拒绝写入未捕获快照的数据库: %s", path)
}

func (s *SwitchOriginalState) clear() {
	for i := range s.Files {
		clear(s.Files[i].OriginalBytes)
		s.Files[i].OriginalBytes = nil
	}
	for _, snapshot := range s.stateDatabases {
		for _, value := range snapshot.values {
			if blob, ok := value.([]byte); ok {
				clear(blob)
			}
		}
		clear(snapshot.values)
	}
	s.stateDatabases = nil
	s.SystemCredential.Clear()
	s.PreviousAccountTokens = nil
}

// ExecuteSwitch 执行账号切换全流程事务（具备 4 阶段进度广播与原子回滚）
func (c *AccountSwitchCoordinator) ExecuteSwitch(
	req model.AccountSwitchRequest,
	onProgress func(phase string),
) (*model.AccountSwitchReport, error) {
	return c.ExecuteSwitchContext(context.Background(), req, onProgress)
}

// ExecuteSwitchContext 接收 RPC/应用生命周期的取消信号；失败恢复不使用已取消的 ctx。
func (c *AccountSwitchCoordinator) ExecuteSwitchContext(ctx context.Context, req model.AccountSwitchRequest, onProgress func(string)) (*model.AccountSwitchReport, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// 新版 IDE 的 AGY 面板也使用共享认证；不能只更新原生 USS 状态。
	req.ApplyToAppCli = req.ApplyToAppCli || req.ApplyToIDE
	// 跨进程排他：与外部 Cockpit/VSCode 插件共享同一把锁
	if c.switchLock != nil {
		var report *model.AccountSwitchReport
		var switchErr error
		lockErr := c.switchLock.WithLock("antigravity-studio", func() error {
			report, switchErr = c.executeSwitchLocked(ctx, req, onProgress)
			return nil
		})
		if lockErr != nil {
			return nil, lockErr
		}
		return report, switchErr
	}
	return c.executeSwitchLocked(ctx, req, onProgress)
}

// executeSwitchLocked 在进程内互斥保护下执行切号事务。
func (c *AccountSwitchCoordinator) executeSwitchLocked(
	ctx context.Context,
	req model.AccountSwitchRequest,
	onProgress func(phase string),
) (result *model.AccountSwitchReport, resultErr error) {
	for !c.mu.TryLock() {
		if err := waitSwitchContext(ctx, 10*time.Millisecond); err != nil {
			return nil, err
		}
	}
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if !req.ApplyToIDE && !req.ApplyToAppCli {
		return nil, fmt.Errorf("至少选择一个账号生效目标 (IDE 或 App & CLI)")
	}

	// 1. 查找目标账号
	accounts := c.accountStore.GetAccounts()
	var targetAccount *model.AccountInfo
	for _, acc := range accounts {
		if acc.ID == req.TargetAccountID {
			targetCopy := acc
			targetAccount = &targetCopy
			break
		}
	}
	if targetAccount == nil {
		return nil, fmt.Errorf("目标账号不存在: %s", req.TargetAccountID)
	}

	report := &model.AccountSwitchReport{
		TargetEmail:    targetAccount.Profile.Email,
		AppliedAccount: *targetAccount,
		IDE: model.AccountSwitchTargetResult{
			Status: model.SwitchTargetNotRequested,
		},
		AppCli: model.AccountSwitchTargetResult{
			Status: model.SwitchTargetNotRequested,
		},
	}

	// 先确认所有快照可用，unsupported 不触发续期、宿主退出或写入。
	snapshot, err := c.captureOriginalStateContext(ctx, req.ApplyToIDE, req.ApplyToAppCli)
	if err != nil {
		report.OverallStatus = model.SwitchOverallError
		msg := fmt.Sprintf("无法备份原有登录信息，已取消切换，未作更改: %v", err)
		report.ErrorMessage = &msg
		return report, fmt.Errorf("无法备份原有登录信息，已取消切换，未作更改: %w", err)
	}
	defer snapshot.clear()
	defer func() {
		if resultErr != nil {
			if cancelErr := ctx.Err(); cancelErr != nil && !errors.Is(resultErr, cancelErr) {
				resultErr = errors.Join(resultErr, cancelErr)
			}
			if rollbackErr := snapshot.Rollback(); rollbackErr != nil {
				resultErr = errors.Join(resultErr, rollbackErr)
			}
			if result != nil {
				result.OverallStatus = model.SwitchOverallError
				msg := resultErr.Error()
				result.ErrorMessage = &msg
			}
		}
	}()
	if onProgress != nil {
		onProgress("1/4 正在检查账号登录信息...")
	}
	if err := ctx.Err(); err != nil {
		return report, err
	}
	if targetAccount.Tokens.RefreshToken != "" {
		newAccessToken, newExpiry, err := auth.GetDefaultOAuthManager().RefreshAccessTokenContext(ctx, targetAccount.Tokens.RefreshToken, targetAccount, c.clientRegistry)
		if err == nil && newAccessToken != "" {
			targetAccount.Tokens.AccessToken = newAccessToken
			targetAccount.Tokens.ExpiryTimestamp = newExpiry
		}
	}
	accessToken := strings.TrimSpace(targetAccount.Tokens.AccessToken)
	if accessToken == "" || strings.HasPrefix(accessToken, "host:") || expiryToSeconds(targetAccount.Tokens.ExpiryTimestamp) <= time.Now().Unix() {
		return report, fmt.Errorf("此账号的登录信息不可用，请重新授权后再切换。本次未作更改。")
	}
	snapshot.AccountStore = c.accountStore
	snapshot.PreviousActiveID = c.accountStore.GetActiveAccountID()
	snapshot.PreviousActiveFlags = make(map[string]bool)
	snapshot.PreviousAccountTokens = make(map[string]model.OAuthTokens)
	for _, account := range c.accountStore.GetAccounts() {
		snapshot.PreviousActiveFlags[account.ID] = account.IsActive
		snapshot.PreviousAccountTokens[account.ID] = account.Tokens
	}

	var switchErr error

	if err := ctx.Err(); err != nil {
		return report, err
	}
	var ideWasRunning, appWasRunning, vsCodeWasRunning bool
	if req.ApplyToIDE {
		ideWasRunning, err = c.isHostRunningContext(ctx, model.HostTypeIDE)
		if err != nil {
			return report, err
		}
	}
	if req.ApplyToAppCli {
		appWasRunning, err = c.isHostRunningContext(ctx, model.HostTypeApp)
		if err != nil {
			return report, err
		}
		if req.RestartVSCode {
			// 扩展重启会关闭整个 VS Code，必须单独征得用户同意。
			vsCodeWasRunning, err = c.isHostRunningContext(ctx, model.HostTypeVSCode)
			if err != nil {
				return report, err
			}
		}
	}
	report.IDEWasRunning, report.AppWasRunning = ideWasRunning, appWasRunning

	// 阶段 3：勾选重启时始终确认宿主已退出，不能漏掉孤立语言服务。
	if onProgress != nil {
		onProgress("2/4 正在检查应用运行状态...")
	}
	if req.ApplyToIDE && req.RestartIDE {
		stopped, err := c.processManager.terminateHostWithResultContext(ctx, model.HostTypeIDE)
		if err != nil {
			switchErr = fmt.Errorf("Antigravity IDE 退出失败，已取消切号: %w", err)
			report.OverallStatus = model.SwitchOverallError
			errMsg := switchErr.Error()
			report.ErrorMessage = &errMsg
			return report, switchErr
		}
		ideWasRunning = ideWasRunning || stopped
		report.IDEWasRunning = ideWasRunning
	}
	if req.ApplyToAppCli && req.RestartApp {
		stopped, err := c.processManager.terminateHostWithResultContext(ctx, model.HostTypeApp)
		if err != nil {
			switchErr = fmt.Errorf("Antigravity App 退出失败，已取消切号: %w", err)
			report.OverallStatus = model.SwitchOverallError
			errMsg := switchErr.Error()
			report.ErrorMessage = &errMsg
			return report, switchErr
		}
		appWasRunning = appWasRunning || stopped
		report.AppWasRunning = appWasRunning
	}
	if req.ApplyToAppCli && req.RestartVSCode {
		stopped, err := c.processManager.terminateHostWithResultContext(ctx, model.HostTypeExtension)
		if err != nil {
			return report, fmt.Errorf("VS Code/扩展退出失败，已取消切号: %w", err)
		}
		vsCodeWasRunning = vsCodeWasRunning || stopped
	}

	// 阶段 4：物理凭据写入事务
	if onProgress != nil {
		onProgress("3/4 正在更新登录信息...")
	}

	if err := ctx.Err(); err != nil {
		return report, err
	}
	// 4.1 写入 IDE 状态数据库
	if req.ApplyToIDE {
		ideResult := c.injectIdeCredentials(ctx, *targetAccount, snapshot)
		report.IDE = ideResult
		if ideResult.Status == model.SwitchTargetFailed {
			switchErr = fmt.Errorf("未能更新 IDE 的账号信息: %s", *ideResult.Message)
			report.OverallStatus = model.SwitchOverallError
			errMsg := switchErr.Error()
			report.ErrorMessage = &errMsg
			return report, switchErr
		}
	}

	// 4.2 写入 App & CLI 共享凭据与系统钥匙串
	if req.ApplyToAppCli {
		appCliResult := c.injectAppCliCredentials(ctx, *targetAccount, snapshot)
		report.AppCli = appCliResult
		if appCliResult.Status == model.SwitchTargetFailed {
			switchErr = fmt.Errorf("未能更新各应用共用的登录信息: %s", *appCliResult.Message)
			report.OverallStatus = model.SwitchOverallError
			errMsg := switchErr.Error()
			report.ErrorMessage = &errMsg
			return report, switchErr
		}
	}

	if err := ctx.Err(); err != nil {
		return report, err
	}
	// 阶段 5：拉起请求重启的宿主
	if onProgress != nil {
		onProgress("4/4 正在检查切换结果...")
	}
	if req.ApplyToIDE && req.RestartIDE && ideWasRunning {
		if err := waitSwitchContext(ctx, 300*time.Millisecond); err != nil {
			return report, err
		}
		if err := c.processManager.launchHostContext(ctx, model.HostTypeIDE); err != nil {
			switchErr = fmt.Errorf("Antigravity IDE 启动失败: %w", err)
			report.OverallStatus = model.SwitchOverallError
			errMsg := switchErr.Error()
			report.ErrorMessage = &errMsg
			return report, switchErr
		}
		if err := c.waitUntilRunningContext(ctx, model.HostTypeIDE); err != nil {
			switchErr = fmt.Errorf("Antigravity IDE 启动后未检测到运行进程，切号已中止: %w", err)
			report.OverallStatus = model.SwitchOverallError
			errMsg := switchErr.Error()
			report.ErrorMessage = &errMsg
			return report, switchErr
		}
	}
	if req.ApplyToAppCli && req.RestartApp {
		if appWasRunning {
			if err := waitSwitchContext(ctx, 300*time.Millisecond); err != nil {
				return report, err
			}
			if err := c.processManager.launchHostContext(ctx, model.HostTypeApp); err != nil {
				switchErr = fmt.Errorf("Antigravity App 启动失败: %w", err)
				report.OverallStatus = model.SwitchOverallError
				errMsg := switchErr.Error()
				report.ErrorMessage = &errMsg
				return report, switchErr
			}
			if err := c.waitUntilRunningContext(ctx, model.HostTypeApp); err != nil {
				switchErr = fmt.Errorf("Antigravity App 启动后未检测到运行进程，切号已中止: %w", err)
				report.OverallStatus = model.SwitchOverallError
				errMsg := switchErr.Error()
				report.ErrorMessage = &errMsg
				return report, switchErr
			}
		}
	}
	if req.ApplyToAppCli && req.RestartVSCode && vsCodeWasRunning {
		if err := waitSwitchContext(ctx, 300*time.Millisecond); err != nil {
			return report, err
		}
		if err := c.processManager.launchHostContext(ctx, model.HostTypeExtension); err != nil {
			return report, fmt.Errorf("VS Code/扩展启动失败: %w", err)
		}
	}

	// 阶段 6：真实轮询验证切号是否生效（对齐 KMP AccountSwitchVerifier）
	verifyCtx, cancel := context.WithTimeout(ctx, getSwitchVerifyTimeout()+500*time.Millisecond)
	defer cancel()

	verified, err := c.verifySwitchTargetsContext(verifyCtx, SwitchVerificationInput{
		TargetEmail:   targetAccount.Profile.Email,
		ApplyToIDE:    req.ApplyToIDE,
		ApplyToAppCli: req.ApplyToAppCli,
		RestartIDE:    req.RestartIDE,
		RestartApp:    req.RestartApp,
		IDEWasRunning: ideWasRunning,
		AppWasRunning: appWasRunning,

		SharedCredentialsWritten:     req.ApplyToAppCli,
		SharedCredentialTokenMatches: c.verifySharedCredentialToken(*targetAccount),
	})
	if verified != nil {
		verified.AppliedAccount = *targetAccount
		report = verified
	}
	if err != nil {
		return report, err
	}
	if err := ctx.Err(); err != nil {
		return report, err
	}
	return report, c.commitVerifiedSwitch(report, *targetAccount, req.ApplyToAppCli, snapshot)
}

func (c *AccountSwitchCoordinator) commitVerifiedSwitch(report *model.AccountSwitchReport, account model.AccountInfo, applyToAppCli bool, snapshot *SwitchOriginalState) error {
	// 必须先结算验证结果，失败时不得短暂发布活动账号。
	if err := validateSwitchReport(report); err != nil {
		return err
	}
	if applyToAppCli {
		// Store 在自身锁内补偿完整状态与账号文件，协调器不能重复做部分恢复。
		if err := c.accountStore.CommitSwitchedAccount(account); err != nil {
			return fmt.Errorf("持久化切号状态失败: %w", err)
		}
		if stored, err := c.accountStore.GetAccount(context.Background(), account.Profile.Email); err == nil {
			report.AppliedAccount = *stored
		}
	} else if original, ok := snapshot.PreviousAccountTokens[account.ID]; ok && original != account.Tokens {
		// IDE-only 仍保存成功续期的 Token，但不提前发布、不切换主账号。
		if err := c.accountStore.SaveAccount(account); err != nil {
			return fmt.Errorf("持久化续期凭据失败: %w", err)
		}
	}
	return nil
}

func validateSwitchReport(report *model.AccountSwitchReport) error {
	if report == nil {
		return errors.New("未收到切号结果，无法确认是否完成")
	}
	report.OverallStatus = model.SwitchOverallSuccess
	requested := false
	for _, target := range []model.AccountSwitchTargetResult{report.IDE, report.AppCli} {
		switch target.Status {
		case model.SwitchTargetNotRequested:
			continue
		case model.SwitchTargetConfirmed, model.SwitchTargetConfigured, model.SwitchTargetPendingRestart, model.SwitchTargetNotAvailable, model.SwitchTargetFailed:
			requested = true
		default:
			report.OverallStatus = model.SwitchOverallError
			message := "切换结果无法识别，请检查应用中的账号"
			report.ErrorMessage = &message
			return errors.New(message)
		}
		if target.Status == model.SwitchTargetFailed {
			report.OverallStatus = model.SwitchOverallError
			msg := buildVerificationError(report)
			report.ErrorMessage = &msg
			return errors.New(msg)
		}
		if target.Status == model.SwitchTargetConfigured ||
			target.Status == model.SwitchTargetPendingRestart ||
			target.Status == model.SwitchTargetNotAvailable {
			report.OverallStatus = model.SwitchOverallWarning
		}
	}

	if !requested {
		report.OverallStatus = model.SwitchOverallError
		message := "未收到应用的切换结果，请检查登录状态"
		report.ErrorMessage = &message
		return errors.New(message)
	}
	return nil
}

// 复用既有状态判定策略，但事务探测必须传播扫描/取消错误，不能使用旧的 bool API。
func (c *AccountSwitchCoordinator) verifySwitchTargetsContext(ctx context.Context, in SwitchVerificationInput) (*model.AccountSwitchReport, error) {
	start := time.Now()
	var report *model.AccountSwitchReport
	for {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		var ideObs, appObs HostAccountObservation
		var ideStatus, appStatus model.HostDetailedStatus
		var err error
		if in.ApplyToIDE {
			ideObs, ideStatus, err = c.observeSwitchTargetContext(ctx, model.HostTypeIDE)
			if err != nil {
				return report, err
			}
			in.IDEUnavailable = !ideStatus.IsInstalled
		}
		if in.ApplyToAppCli {
			appObs, appStatus, err = c.observeSwitchTargetContext(ctx, model.HostTypeApp)
			if err != nil {
				return report, err
			}
			in.AppUnavailable = !appStatus.IsInstalled
		}
		if err := ctx.Err(); err != nil {
			return report, err
		}
		report = c.buildSwitchReport(in, ideStatus.IsRunning, appStatus.IsRunning, ideObs, appObs)
		warm := time.Since(start) >= getSwitchConfiguredGrace()
		ideDone := !in.ApplyToIDE || !in.RestartIDE ||
			report.IDE.Status == model.SwitchTargetConfirmed || report.IDE.Status == model.SwitchTargetNotAvailable ||
			!ideStatus.IsRunning || (warm && report.IDE.Status == model.SwitchTargetConfigured)
		appDone := !in.ApplyToAppCli || !in.RestartApp || !appStatus.IsInstalled ||
			report.AppCli.Status == model.SwitchTargetConfirmed || !appStatus.IsRunning ||
			(warm && (report.AppCli.Status == model.SwitchTargetConfigured || report.AppCli.Status == model.SwitchTargetPendingRestart))
		if (ideDone && appDone) || time.Since(start) >= getSwitchVerifyTimeout() {
			return report, nil
		}
		if err := waitSwitchContext(ctx, getSwitchVerifyInterval()); err != nil {
			return report, err
		}
	}
}

func (c *AccountSwitchCoordinator) observeSwitchTargetContext(ctx context.Context, hostType model.HostType) (HostAccountObservation, model.HostDetailedStatus, error) {
	var obs HostAccountObservation
	status, err := c.switchHosts().DetectHostContext(ctx, hostType, 0)
	if err != nil {
		return obs, status, fmt.Errorf("切号验证探测 %s 失败: %w", hostType, err)
	}
	if status.IsRunning && status.ActiveEmail != nil {
		obs.RuntimeEmail = strings.TrimSpace(*status.ActiveEmail)
	}
	if hostType == model.HostTypeIDE {
		if db := c.resolveIdeStateDbFile(); db != "" && fileExists(db) {
			readCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			profile, err := NewSQLiteStateDbInjector().ReadProfile(readCtx, db)
			if err != nil {
				return obs, status, err
			}
			if profile != nil {
				obs.ConfiguredEmail = strings.TrimSpace(profile.Email)
			}
		}
		if obs.ConfiguredEmail == "" {
			obs.ConfiguredEmail = c.readAppCliConfiguredEmail()
		}
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			return obs, status, err
		}
		obs.ConfiguredEmail, err = readCredentialFileEmail(primaryAppCliCredentialFile(home))
		if err != nil {
			return obs, status, err
		}
	}
	return obs, status, ctx.Err()
}

func waitSwitchContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ctx.Err()
	}
}

// 扫描失败与启动超时分开返回，不能将未知进程状态视为未运行。
func (c *AccountSwitchCoordinator) waitUntilRunningContext(ctx context.Context, hostType model.HostType) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	for {
		running, err := c.isHostRunningContext(ctx, hostType)
		if err != nil {
			return err
		}
		if running {
			return nil
		}
		if err := waitSwitchContext(ctx, 100*time.Millisecond); err != nil {
			return err
		}
	}
}

// verifySharedCredentialToken 校验共享凭据文件中的 access_token 是否与目标账号一致。
func (c *AccountSwitchCoordinator) verifySharedCredentialToken(acc model.AccountInfo) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	primary := primaryAppCliCredentialFile(home)
	raw, err := os.ReadFile(primary)
	if err != nil {
		return false
	}
	var payload struct {
		AccessToken string `json:"access_token"`
		Token       struct {
			AccessToken string `json:"access_token"`
		} `json:"token"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return false
	}
	written := payload.AccessToken
	if written == "" {
		written = payload.Token.AccessToken
	}
	return written != "" && written == acc.Tokens.AccessToken
}

// buildVerificationError 汇总所有 FAILED 目标的错误消息。
func buildVerificationError(report *model.AccountSwitchReport) string {
	var parts []string
	for _, target := range []model.AccountSwitchTargetResult{report.IDE, report.AppCli} {
		if target.Status == model.SwitchTargetFailed && target.Message != nil {
			parts = append(parts, *target.Message)
		}
	}
	if len(parts) == 0 {
		return "未能在目标应用中确认账号切换结果"
	}
	return strings.Join(parts, "；")
}

// --------------------------------------------------------------------------
// 凭据注入细节实现
// --------------------------------------------------------------------------

func (c *AccountSwitchCoordinator) injectAppCliCredentials(ctx context.Context, acc model.AccountInfo, snapshot *SwitchOriginalState) model.AccountSwitchTargetResult {
	home, err := os.UserHomeDir()
	if err != nil {
		msg := err.Error()
		return model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg}
	}

	if err := writeAppCliCredentialFiles(ctx, home, acc, snapshot); err != nil {
		msg := err.Error()
		return model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg}
	}

	snapshot.SystemWriteAttempted = true
	if err := snapshot.credentialStore.Inject(ctx, acc); err != nil {
		msg := fmt.Sprintf("写入系统级安全凭据失败: %v", err)
		return model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg}
	}
	if err := ctx.Err(); err != nil {
		msg := err.Error()
		return model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg}
	}

	if appDb, err := ResolveStateDbPath(model.HostTypeApp); err == nil && fileExists(appDb) {
		if err := snapshot.beforeStateDbWrite(appDb); err != nil {
			msg := err.Error()
			return model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg}
		}
		ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		err := NewSQLiteStateDbInjector().InjectOAuthCredentials(ctx, appDb, acc.Tokens, acc.Profile.Email)
		cancel()
		if err != nil {
			msg := fmt.Sprintf("未能更新 App 保存的登录信息: %v", err)
			return model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg}
		}
	}

	primary := primaryAppCliCredentialFile(home)
	email, readErr := readCredentialFileEmail(primary)
	if readErr != nil {
		msg := fmt.Sprintf("登录信息已写入，但无法读取并核对: %v", readErr)
		return model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg}
	}
	if !strings.EqualFold(email, acc.Profile.Email) {
		msg := fmt.Sprintf("保存的账号与所选账号不一致（所选 %s，保存 %s）", acc.Profile.Email, email)
		return model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg}
	}

	return model.AccountSwitchTargetResult{Status: model.SwitchTargetConfirmed, ActualEmail: &email}
}

// syncAppCliCredentialFiles 仅同步文件，不隐式调用系统凭据后端。
func syncAppCliCredentialFiles(home string, acc model.AccountInfo) (err error) {
	snapshot := &SwitchOriginalState{credentialFiles: appCliCredentialFiles(home)}
	defer snapshot.clear()
	for _, path := range snapshot.credentialFiles {
		file, captureErr := captureFile(path)
		if captureErr != nil {
			return captureErr
		}
		snapshot.Files = append(snapshot.Files, file)
	}
	defer func() {
		if err != nil {
			if rollbackErr := snapshot.Rollback(); rollbackErr != nil {
				err = errors.Join(err, rollbackErr)
			}
		}
	}()
	return writeAppCliCredentialFiles(context.Background(), home, acc, snapshot)
}

func writeAppCliCredentialFiles(ctx context.Context, home string, acc model.AccountInfo, snapshot *SwitchOriginalState) error {
	for _, path := range snapshot.credentialFiles {
		if err := writeAppCliCredentialFile(ctx, path, acc, snapshot); err != nil {
			return err
		}
	}
	return nil
}

func writeAppCliCredentialFile(ctx context.Context, primary string, acc model.AccountInfo, snapshot *SwitchOriginalState) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fields := make(map[string]any)
	if raw, err := os.ReadFile(primary); err == nil {
		if err := json.Unmarshal(raw, &fields); err != nil {
			return fmt.Errorf("解析凭据文件失败 %s: %w", primary, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("读取凭据文件失败 %s: %w", primary, err)
	}
	if fields == nil {
		fields = make(map[string]any)
	}

	expirySeconds := acc.Tokens.ExpiryTimestamp
	if expirySeconds >= 10_000_000_000 {
		expirySeconds /= 1000
	}
	tokenType := strings.TrimSpace(acc.Tokens.TokenType)
	if tokenType == "" {
		tokenType = "Bearer"
	}

	accessToken := strings.TrimSpace(acc.Tokens.AccessToken)
	refreshToken := strings.TrimSpace(acc.Tokens.RefreshToken)
	// 续期由协调器统一完成；文件写入不能发起额外请求或借用旧账号的 Token。
	if accessToken == "" {
		return fmt.Errorf("目标账号缺少 access_token，请重新授权后再切换")
	}

	fields["access_token"] = accessToken
	fields["refresh_token"] = refreshToken
	fields["email"] = acc.Profile.Email
	fields["name"] = acc.Profile.Name
	fields["expiry_timestamp"] = expirySeconds
	fields["expiry_date"] = expirySeconds * 1000
	fields["token_type"] = tokenType
	if _, ok := fields["user_email"]; ok {
		fields["user_email"] = acc.Profile.Email
	}
	fields["antigravity_cockpit_active_email"] = acc.Profile.Email
	tokenObj, _ := fields["token"].(map[string]any)
	if tokenObj == nil {
		tokenObj = make(map[string]any)
	}
	fields["token"] = tokenObj
	fields["auth_method"] = "consumer"
	tokenObj["access_token"] = accessToken
	tokenObj["refresh_token"] = refreshToken
	tokenObj["token_type"] = tokenType
	tokenObj["expiry_timestamp"] = expirySeconds
	tokenObj["expiry"] = time.Unix(expirySeconds, 0).UTC().Format(time.RFC3339Nano)
	if acc.Tokens.IDToken != nil && strings.TrimSpace(*acc.Tokens.IDToken) != "" {
		tokenObj["id_token"] = *acc.Tokens.IDToken
	} else {
		delete(tokenObj, "id_token")
	}
	if acc.Tokens.IDToken != nil && strings.TrimSpace(*acc.Tokens.IDToken) != "" {
		fields["id_token"] = *acc.Tokens.IDToken
	} else {
		delete(fields, "id_token")
	}

	data, err := json.MarshalIndent(fields, "", "  ")
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(primary), 0700); err != nil {
		return fmt.Errorf("创建凭据目录失败 %s: %w", filepath.Dir(primary), err)
	}
	if err := snapshot.beforeFileWrite(primary); err != nil {
		return err
	}
	if err := store.WriteFileAtomically(primary, data, true); err != nil {
		return fmt.Errorf("写入凭据文件失败 %s: %w", primary, err)
	}
	return nil
}

// SyncAppCliCredentialFilesForTest 暴露凭据文件同步给外部包测试。
func SyncAppCliCredentialFilesForTest(home string, acc model.AccountInfo) error {
	return syncAppCliCredentialFiles(home, acc)
}

func customOAuthDataDir() string {
	if dir := strings.TrimSpace(os.Getenv("ANTIGRAVITY_DATA_DIR")); dir != "" {
		return dir
	}
	return strings.TrimSpace(os.Getenv("GEMINI_DATA_DIR"))
}

func primaryAppCliCredentialFile(home string) string {
	return resolveJetskiStandaloneTokenFile(home)
}

// resolveJetskiStandaloneTokenFile 返回 AGY 共享认证的文件回退路径。
func resolveJetskiStandaloneTokenFile(home string) string {
	dataDir := customOAuthDataDir()
	if dataDir == "" {
		dataDir = filepath.Join(home, ".gemini")
	}
	return filepath.Join(dataDir, "jetski-standalone-oauth-token")
}

// 只更新 Antigravity 已识别的文件凭据，不投影到通用 Gemini CLI OAuth 文件。
func appCliCredentialFiles(home string) []string {
	return []string{primaryAppCliCredentialFile(home)}
}

// readCredentialFileEmail 读取凭据文件中的账号邮箱，用于写入后校验。
func readCredentialFileEmail(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var payload struct {
		Email string `json:"email"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", err
	}
	return strings.TrimSpace(payload.Email), nil
}

func dirExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func (c *AccountSwitchCoordinator) injectIdeCredentials(ctx context.Context, acc model.AccountInfo, snapshot *SwitchOriginalState) model.AccountSwitchTargetResult {
	dbFile := c.resolveIdeStateDbFile()
	if dbFile == "" || !fileExists(dbFile) {
		msg := "未找到 IDE 单独保存的账号信息，将更新各应用共用的登录信息"
		return model.AccountSwitchTargetResult{
			Status:  model.SwitchTargetConfigured,
			Message: &msg,
		}
	}

	// 复用已对齐真实 protobuf 编码的注入器。
	// state.vscdb 的 userStatus / oauthToken 是 base64(protobuf topic)，
	// 直接写 JSON 会导致 IDE 完全读不出账号。
	injector := NewSQLiteStateDbInjector()
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	if err := snapshot.beforeStateDbWrite(dbFile); err != nil {
		msg := err.Error()
		return model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg}
	}
	if err := injector.InjectOAuthCredentials(ctx, dbFile, acc.Tokens, acc.Profile.Email); err != nil {
		msg := fmt.Sprintf("未能更新 IDE 保存的账号信息: %v", err)
		return model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg}
	}

	// 回读只确认原生配置已写入，不代表 AGY 面板的运行账号。
	profile, readErr := injector.ReadProfile(ctx, dbFile)
	if readErr != nil || profile == nil || !strings.EqualFold(profile.Email, acc.Profile.Email) {
		msg := fmt.Sprintf("无法确认 IDE 保存的账号是否为 %s", acc.Profile.Email)
		if readErr != nil {
			msg = fmt.Sprintf("无法核对 IDE 保存的账号信息: %v", readErr)
		}
		return model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg}
	}

	email := profile.Email
	return model.AccountSwitchTargetResult{
		Status:      model.SwitchTargetConfigured,
		ActualEmail: &email,
	}
}

func (c *AccountSwitchCoordinator) captureOriginalState(applyToIDE, applyToAppCli bool) (*SwitchOriginalState, error) {
	return c.captureOriginalStateContext(context.Background(), applyToIDE, applyToAppCli)
}

func (c *AccountSwitchCoordinator) captureOriginalStateContext(ctx context.Context, applyToIDE, applyToAppCli bool) (_ *SwitchOriginalState, err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	snapshot := &SwitchOriginalState{credentialStore: DefaultSystemCredentialStore}
	defer func() {
		if err != nil {
			snapshot.clear()
		}
	}()
	var paths, databasePaths []string
	if applyToAppCli {
		// Capture 同时是后端预检；unsupported/读取失败均不得降级为不存在。
		snapshot.SystemCredential, err = snapshot.credentialStore.Capture(ctx)
		if err != nil {
			return nil, err
		}
		if snapshot.SystemCredential == nil {
			return nil, errors.New("系统凭据后端未返回快照")
		}
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return nil, homeErr
		}
		snapshot.credentialFiles = appCliCredentialFiles(home)
		paths = append(paths, snapshot.credentialFiles...)
		paths = append(paths, filepath.Join(store.NewAppDataPaths().SharedRuntimeDir(), "active-account.json"))
		appDb, resolveErr := ResolveStateDbPath(model.HostTypeApp)
		if resolveErr != nil {
			return nil, resolveErr
		}
		databasePaths = append(databasePaths, appDb)
	}
	if applyToIDE {
		ideDb, resolveErr := ResolveStateDbPath(model.HostTypeIDE)
		if resolveErr != nil {
			return nil, resolveErr
		}
		databasePaths = append(databasePaths, ideDb)
	}
	seen := make(map[string]bool)
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if seen[path] {
			continue
		}
		seen[path] = true
		file, captureErr := captureFile(path)
		if captureErr != nil {
			return nil, captureErr
		}
		snapshot.Files = append(snapshot.Files, file)
	}
	for _, path := range databasePaths {
		captureCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		database, captureErr := captureStateDbCredentials(captureCtx, path)
		cancel()
		if captureErr != nil {
			return nil, fmt.Errorf("读取数据库凭据快照 %s: %w", path, captureErr)
		}
		if database != nil {
			snapshot.stateDatabases = append(snapshot.stateDatabases, database)
		}
	}
	return snapshot, nil
}

func captureFile(path string) (FileSnapshot, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return FileSnapshot{Path: path}, nil
	}
	if err != nil {
		return FileSnapshot{}, fmt.Errorf("检查凭据文件失败 %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return FileSnapshot{}, fmt.Errorf("凭据快照拒绝非普通文件: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return FileSnapshot{}, fmt.Errorf("读取凭据快照失败 %s: %w", path, err)
	}
	return FileSnapshot{Path: path, Existed: true, OriginalBytes: data}, nil
}

func (c *AccountSwitchCoordinator) resolveIdeStateDbFile() string {
	path, _ := ResolveStateDbPath(model.HostTypeIDE)
	return path
}

func (c *AccountSwitchCoordinator) switchHosts() *HostManager {
	if c.hostManager != nil {
		return c.hostManager
	}
	return NewHostManager()
}

func (c *AccountSwitchCoordinator) isHostRunningContext(ctx context.Context, hostType model.HostType) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	pids, err := c.switchHosts().FindHostPIDsContext(ctx, hostType)
	if err != nil {
		return false, fmt.Errorf("确认 %s 进程状态失败: %w", hostType, err)
	}
	return len(pids) > 0, ctx.Err()
}

func (c *AccountSwitchCoordinator) isHostRunning(hostType model.HostType) bool {
	running, err := c.isHostRunningContext(context.Background(), hostType)
	logProbeError("switch host running status", err)
	// 保留旧只读 API；未知时保守视为可能运行。事务必须使用有错误返回的版本。
	return running || err != nil
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}
