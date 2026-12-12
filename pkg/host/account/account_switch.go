package account

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// ErrSwitchRollbackIncomplete 表示宿主凭据未完整恢复，自动同步须暂停至后续切号成功。
var ErrSwitchRollbackIncomplete = errors.New("切号回滚不完整")

// AccountSwitchCoordinator 串行协调各宿主的独立认证更新。
type AccountSwitchCoordinator struct {
	mu             host.ContextMutex
	accountStore   *store.AccountStore
	processManager *host.ProcessManager
	hostManager    *host.HostManager
	oauthManager   *auth.OAuthFlowManager
	clientRegistry *network.Registry
	// switchLock 跨进程切号排他锁，防止外部 Cockpit/VSCode 插件并发切号。
	switchLock *CrossProcessAccountSwitchLock
}

// NewAccountSwitchCoordinator 为指定账号仓储创建独立协调器。
// 禁止用进程级 singleton 复用首个 store，否则测试与多实例会串账号。
func NewAccountSwitchCoordinator(accountStore *store.AccountStore, registries ...*network.Registry) *AccountSwitchCoordinator {
	var registry *network.Registry
	if len(registries) > 0 {
		registry = registries[0]
	}
	hostManager := host.NewHostManager()
	hostManager.SetCustomPaths(host.DefaultProcessManager.CustomPathsCopy())
	return &AccountSwitchCoordinator{
		clientRegistry: registry,
		accountStore:   accountStore,
		processManager: host.DefaultProcessManager,
		hostManager:    hostManager,
		oauthManager:   auth.NewOAuthFlowManager(registry),
		switchLock:     NewCrossProcessAccountSwitchLock(""),
	}
}

// SetOAuthManager 显式注入 OAuth 令牌续期管理器（nil 时自动回退）。
func (c *AccountSwitchCoordinator) SetOAuthManager(mgr *auth.OAuthFlowManager) {
	if c == nil {
		return
	}
	c.oauthManager = mgr
}

// SetProcessManager 显式注入进程管理器并同步自定义路径及接管仓储。
func (c *AccountSwitchCoordinator) SetProcessManager(pm *host.ProcessManager) {
	if c == nil || pm == nil {
		return
	}
	c.processManager = pm
	if c.hostManager != nil {
		c.hostManager.SetCustomPaths(pm.CustomPathsCopy())
	}
}

// SetOwnershipStore 显式注入宿主接管仓储。
func (c *AccountSwitchCoordinator) SetOwnershipStore(s *ownership.HostOwnershipStore) {
	if c == nil {
		return
	}
	if c.hostManager != nil {
		c.hostManager.SetOwnershipStore(s)
	}
}

func (c *AccountSwitchCoordinator) oauthFlowManager() *auth.OAuthFlowManager {
	if c != nil && c.oauthManager != nil {
		return c.oauthManager
	}
	return auth.GetDefaultOAuthManager()
}

// FileSnapshot 记录单个被修改文件的原始状态用于回滚
type FileSnapshot struct {
	Path           string
	Existed        bool
	OriginalBytes  []byte
	WriteAttempted bool
}

// SwitchOriginalState 只保存文件/系统认证的局部恢复状态，不保存主账号或数据库事务状态。
type SwitchOriginalState struct {
	Files                []FileSnapshot
	SystemCredential     *SystemCredentialSnapshot
	SystemWriteAttempted bool
	credentialStore      SystemCredentialStore
}

func (s *SwitchOriginalState) Rollback() error {
	var failures []error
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

func (s *SwitchOriginalState) clear() {
	for i := range s.Files {
		clear(s.Files[i].OriginalBytes)
		s.Files[i].OriginalBytes = nil
	}
	s.SystemCredential.Clear()
}

// ExecuteSwitch 尽力更新各项认证；失败只恢复对应项，不撤销其他已完成项。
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
		lockErr := c.switchLock.WithLockContext(ctx, "antigravity-studio", func() error {
			report, switchErr = c.executeSwitchLocked(ctx, req, onProgress)
			return nil
		})
		if lockErr != nil {
			return report, errors.Join(switchErr, lockErr)
		}
		return report, switchErr
	}
	return c.executeSwitchLocked(ctx, req, onProgress)
}

// executeSwitchLocked 保留互斥，但等待可取消；外部凭据不参与全局事务。
func (c *AccountSwitchCoordinator) executeSwitchLocked(ctx context.Context, req model.AccountSwitchRequest, onProgress func(string)) (report *model.AccountSwitchReport, resultErr error) {
	if err := c.mu.LockContext(ctx); err != nil {
		return nil, err
	}
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	progress := func(phase string) {
		if onProgress != nil {
			onProgress(phase)
		}
	}

	account, err := c.prepareSwitchAccount(ctx, req, progress)
	if err != nil {
		return nil, err
	}

	report = initSwitchReport(account, req)
	// 只有独立写入项仍处于有效状态时才能触发主账号提交，运行态/共享回退不重复计数。
	dbUpdated := false
	var rollbackErr, interruptErr error
	defer func() {
		updated := dbUpdated || sharedSwitchTargetsUpdated(report)
		report.IDE = report.Targets["ide"]
		if req.ApplyToAppCli {
			report.AppCli = summarizeSwitchTargets(report.Targets, []string{"shared_file", "system", "app", "cli", "extension"})
		} else {
			report.AppCli = switchTargetResult(model.SwitchTargetNotRequested, "")
		}
		finalizeSwitchReport(report, updated, interruptErr)
		resultErr = errors.Join(rollbackErr, interruptErr)
	}()

	progress("2/4 正在更新共享认证...")
	// 初始扫描仅用于报告，不能作为后续发信号的授权。
	initial, initialErr := c.switchHosts().ScanHostsContext(ctx)
	if initialErr == nil {
		report.IDEWasRunning = req.ApplyToIDE && len(initial.PidsFor(model.HostTypeIDE)) > 0
		report.AppWasRunning = req.ApplyToAppCli && len(initial.PidsFor(model.HostTypeApp)) > 0
	}
	if err := ctx.Err(); err != nil {
		interruptErr = err
		return report, nil
	}

	// 先写一次共享凭据，再逐宿主停止 -> 原生 DB -> 重开，避免新进程读到旧共享认证。
	sharedRollbackErr, err := c.applySharedSwitchCredentials(ctx, req, account, report)
	rollbackErr = errors.Join(rollbackErr, sharedRollbackErr)
	if err != nil {
		interruptErr = err
		return report, nil
	}

	progress("3/4 正在逐个处理宿主...")
	targets := []switchHostTargetSpec{
		{"ide", model.HostTypeIDE, req.ApplyToIDE, req.RestartIDE},
		{"app", model.HostTypeApp, req.ApplyToAppCli, req.RestartApp},
		{"extension", model.HostTypeExtension, req.ApplyToAppCli, req.RestartVSCode},
		{"cli", model.HostTypeCLI, req.ApplyToAppCli, false},
	}
	for _, target := range targets {
		if !target.apply {
			continue
		}
		targetWritten, targetRollbackErr, targetErr := c.processSwitchHostTarget(ctx, target, account, initialErr, report, progress)
		dbUpdated = dbUpdated || targetWritten
		rollbackErr = errors.Join(rollbackErr, targetRollbackErr)
		if targetErr != nil {
			interruptErr = targetErr
			return report, nil
		}
	}

	if err := ctx.Err(); err != nil {
		interruptErr = err
		return report, nil
	}
	progress("4/4 正在汇总结果并保存主账号...")
	if err := ctx.Err(); err != nil {
		interruptErr = err
		return report, nil
	}
	if dbUpdated || sharedSwitchTargetsUpdated(report) {
		c.commitSwitchedPrimaryAccount(ctx, account, report)
	}
	interruptErr = ctx.Err()
	return report, nil
}

func (c *AccountSwitchCoordinator) prepareSwitchAccount(ctx context.Context, req model.AccountSwitchRequest, progress func(string)) (model.AccountInfo, error) {
	if !req.ApplyToIDE && !req.ApplyToAppCli {
		return model.AccountInfo{}, errors.New("至少选择一个账号生效目标 (IDE 或 App & CLI)")
	}
	var account model.AccountInfo
	for _, candidate := range c.accountStore.GetAccounts() {
		if candidate.ID == req.TargetAccountID {
			account = candidate
			break
		}
	}
	if account.ID == "" {
		return model.AccountInfo{}, fmt.Errorf("目标账号不存在: %s", req.TargetAccountID)
	}
	progress("1/4 正在检查账号登录信息...")
	if err := ctx.Err(); err != nil {
		return model.AccountInfo{}, err
	}
	if !model.IsValidAccountEmail(account.Profile.Email) {
		return model.AccountInfo{}, errors.New("目标账号邮箱无效，请重新授权后再切换")
	}
	if account.Tokens.RefreshToken != "" {
		token, expiry, err := c.oauthFlowManager().RefreshAccessTokenContext(ctx, account.Tokens.RefreshToken, &account, c.clientRegistry)
		if err == nil && strings.TrimSpace(token) != "" {
			account.Tokens.AccessToken, account.Tokens.ExpiryTimestamp = token, expiry
		}
	}
	if err := ctx.Err(); err != nil {
		return model.AccountInfo{}, err
	}
	token := strings.TrimSpace(account.Tokens.AccessToken)
	if token == "" || strings.HasPrefix(token, "host:") || statedb.ExpiryToSeconds(account.Tokens.ExpiryTimestamp) <= time.Now().Unix() {
		return model.AccountInfo{}, errors.New("此账号的登录信息不可用，请重新授权后再切换。本次未作更改。")
	}
	account.Tokens.AccessToken = token
	return account, nil
}

func (c *AccountSwitchCoordinator) applySharedSwitchCredentials(
	ctx context.Context,
	req model.AccountSwitchRequest,
	account model.AccountInfo,
	report *model.AccountSwitchReport,
) (rollbackErr, interruptErr error) {
	if !req.ApplyToAppCli {
		return nil, nil
	}
	fileRes, _, fileRbErr := c.updateSwitchSharedFile(ctx, account)
	report.Targets["shared_file"] = fileRes
	if err := ctx.Err(); err != nil {
		return fileRbErr, err
	}
	sysRes, sysRbErr := updateSwitchSystemCredential(ctx, account)
	report.Targets["system"] = sysRes
	return errors.Join(fileRbErr, sysRbErr), nil
}

func (c *AccountSwitchCoordinator) commitSwitchedPrimaryAccount(ctx context.Context, account model.AccountInfo, report *model.AccountSwitchReport) {
	if err := c.accountStore.CommitSwitchedAccount(account); err != nil {
		message := "认证已部分完成，主账号未更新（外部认证不会回滚）: " + err.Error()
		report.ErrorMessage = &message
		return
	}
	report.PrimaryAccountUpdated = true
	if stored, err := c.accountStore.GetAccount(ctx, account.Profile.Email); err == nil {
		report.AppliedAccount = *stored
	}
}

func (c *AccountSwitchCoordinator) switchHosts() *host.HostManager {
	if c.hostManager != nil {
		return c.hostManager
	}
	return host.NewHostManager()
}
