package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

const switchVerifyTimeout = 6 * time.Second

func getSwitchVerifyTimeout() time.Duration {
	return currentRuntimePolicy().switchVerifyTimeout
}

func getSwitchVerifyPollInterval() time.Duration {
	return currentRuntimePolicy().switchVerifyPollInterval
}

// ErrSwitchRollbackIncomplete 表示宿主凭据未完整恢复，自动同步须暂停至后续切号成功。
var ErrSwitchRollbackIncomplete = errors.New("切号回滚不完整")

// AccountSwitchCoordinator 串行协调各宿主的独立认证更新。
type AccountSwitchCoordinator struct {
	mu             contextMutex
	accountStore   *store.AccountStore
	processManager *ProcessManager
	hostManager    *HostManager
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
	credentialFiles      []string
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

type switchHostTargetSpec struct {
	key     string
	host    model.HostType
	apply   bool
	restart bool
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
	// 只有独立写入项的成功才能触发主账号提交，运行态/共享回退不重复计数。
	updated := false
	var rollbackErr, interruptErr error
	defer func() {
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
	initial, initialErr := c.switchHosts().scanHostsContext(ctx)
	if initialErr == nil {
		report.IDEWasRunning = req.ApplyToIDE && len(initial.pidsFor(model.HostTypeIDE)) > 0
		report.AppWasRunning = req.ApplyToAppCli && len(initial.pidsFor(model.HostTypeApp)) > 0
	}
	if err := ctx.Err(); err != nil {
		interruptErr = err
		return report, nil
	}

	// 先写一次共享凭据，再逐宿主停止 -> 原生 DB -> 重开，避免新进程读到旧共享认证。
	sharedWritten, sharedRollbackErr, err := c.applySharedSwitchCredentials(ctx, req, account, report)
	updated = updated || sharedWritten
	rollbackErr = errors.Join(rollbackErr, sharedRollbackErr)
	if err != nil {
		interruptErr = err
		return report, nil
	}
	shared := switchTargetUpdated(report.Targets["shared_file"]) || switchTargetUpdated(report.Targets["system"])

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
		targetWritten, targetRollbackErr, targetErr := c.processSwitchHostTarget(ctx, target, account, shared, initialErr, report, progress)
		updated = updated || targetWritten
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
	if updated {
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
		token, expiry, err := auth.GetDefaultOAuthManager().RefreshAccessTokenContext(ctx, account.Tokens.RefreshToken, &account, c.clientRegistry)
		if err == nil && strings.TrimSpace(token) != "" {
			account.Tokens.AccessToken, account.Tokens.ExpiryTimestamp = token, expiry
		}
	}
	if err := ctx.Err(); err != nil {
		return model.AccountInfo{}, err
	}
	token := strings.TrimSpace(account.Tokens.AccessToken)
	if token == "" || strings.HasPrefix(token, "host:") || expiryToSeconds(account.Tokens.ExpiryTimestamp) <= time.Now().Unix() {
		return model.AccountInfo{}, errors.New("此账号的登录信息不可用，请重新授权后再切换。本次未作更改。")
	}
	account.Tokens.AccessToken = token
	return account, nil
}

func initSwitchReport(account model.AccountInfo, req model.AccountSwitchRequest) *model.AccountSwitchReport {
	report := &model.AccountSwitchReport{
		TargetEmail:    account.Profile.Email,
		AppliedAccount: account,
		Targets:        make(map[string]model.AccountSwitchTargetResult, 6),
	}
	for _, key := range []string{"shared_file", "system", "ide", "app", "cli", "extension"} {
		requested := req.ApplyToAppCli
		if key == "ide" {
			requested = req.ApplyToIDE
		}
		if requested {
			report.Targets[key] = switchTargetResult(model.SwitchTargetFailed, "尚未执行此项认证更新")
		} else {
			report.Targets[key] = switchTargetResult(model.SwitchTargetNotRequested, "")
		}
	}
	return report
}

func (c *AccountSwitchCoordinator) applySharedSwitchCredentials(
	ctx context.Context,
	req model.AccountSwitchRequest,
	account model.AccountInfo,
	report *model.AccountSwitchReport,
) (bool, error, error) {
	if !req.ApplyToAppCli {
		return false, nil, nil
	}
	fileRes, fileWritten, fileRbErr := c.updateSwitchSharedFile(ctx, account)
	report.Targets["shared_file"] = fileRes
	if err := ctx.Err(); err != nil {
		return fileWritten, fileRbErr, err
	}
	sysRes, sysWritten, sysRbErr := updateSwitchSystemCredential(ctx, account)
	report.Targets["system"] = sysRes
	return fileWritten || sysWritten, errors.Join(fileRbErr, sysRbErr), nil
}

func (c *AccountSwitchCoordinator) processSwitchHostTarget(
	ctx context.Context,
	target switchHostTargetSpec,
	account model.AccountInfo,
	shared bool,
	initialErr error,
	report *model.AccountSwitchReport,
	progress func(string),
) (bool, error, error) {
	if err := ctx.Err(); err != nil {
		return false, nil, err
	}
	progress("3/4 正在处理 " + hostTypeLabel(target.host) + "...")
	processes, controlErr := c.processManager.findSwitchHostProcessesContext(ctx, target.host)
	scan, scanErr := c.switchHosts().scanHostsContext(ctx)
	running := len(processes) > 0 || (scanErr == nil && len(scan.pidsFor(target.host)) > 0)
	if target.host == model.HostTypeIDE {
		report.IDEWasRunning = report.IDEWasRunning || running
	} else if target.host == model.HostTypeApp {
		report.AppWasRunning = report.AppWasRunning || running
	}

	var notes []string
	if err := errors.Join(initialErr, scanErr, controlErr); err != nil {
		notes = append(notes, "进程状态/归属无法完全确认，未知进程未终止，请手动重新启动: "+err.Error())
	}
	var rollbackErr error
	stopped := false
	if target.restart && len(processes) > 0 {
		var stopErr error
		stopped, stopErr = c.processManager.terminateSwitchHostContext(ctx, target.host)
		if stopErr != nil {
			notes = append(notes, "自动停止未完全完成，请手动重新启动: "+stopErr.Error())
		}
		if stopped {
			rollbackErr = c.repairSharedCredentialsAfterHostStop(ctx, account, report)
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

	item := switchTargetResult(model.SwitchTargetNotAvailable, "此宿主无单独认证库")
	written := false
	if target.host == model.HostTypeIDE || target.host == model.HostTypeApp {
		item, written = c.updateSwitchStateDB(ctx, target.host, account)
	}
	// 不用共享回退掩盖原生 DB 的失败；缺失 DB 不算独立写入成功。
	if item.Status == model.SwitchTargetNotAvailable && shared {
		if running || initialErr != nil || scanErr != nil || controlErr != nil {
			item = switchTargetResult(model.SwitchTargetConfigured, "未写入单独认证库；共享认证已更新，运行账号尚未确认")
		} else {
			item = switchTargetResult(model.SwitchTargetNotAvailable, "未检测到运行宿主或单独认证库；共享认证已更新，未启动宿主")
		}
	}
	report.Targets[target.key] = item
	if err := ctx.Err(); err != nil {
		return written, rollbackErr, err
	}
	if stopped {
		// 仅重开本次确实安全停止的宿主；停止失败或未运行的应用不启动。
		if err := c.processManager.launchHostContext(ctx, target.host); err != nil {
			notes = append(notes, "启动失败，请手动重新启动: "+err.Error())
		}
	}
	if err := ctx.Err(); err != nil {
		return written, rollbackErr, err
	}
	if len(notes) > 0 && (shared || written) {
		if item.Status != model.SwitchTargetFailed {
			item.Status = model.SwitchTargetPendingRestart
		}
	} else if shared || written {
		item, notes = c.verifySwitchHostRuntime(ctx, target.host, account.Profile.Email, stopped, item, notes)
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

// verifySwitchHostRuntime 只认独立运行态证据，刚重启的宿主在 verifyCtx 窗口内轮询等待就绪。
func (c *AccountSwitchCoordinator) verifySwitchHostRuntime(
	ctx context.Context,
	hostType model.HostType,
	targetEmail string,
	stopped bool,
	item model.AccountSwitchTargetResult,
	notes []string,
) (model.AccountSwitchTargetResult, []string) {
	verifyCtx, cancel := context.WithTimeout(ctx, getSwitchVerifyTimeout())
	defer cancel()

	pollInterval := getSwitchVerifyPollInterval()
	var lastScanErr error
	var sawRunning bool
	for {
		current, err := c.switchHosts().scanHostsContext(verifyCtx)
		lastScanErr = err
		if err == nil && len(current.pidsFor(hostType)) > 0 {
			sawRunning = true
			email, probeErr := c.switchHosts().readHostActiveEmailContext(verifyCtx, hostType, current)
			if probeErr == nil && email != nil && strings.EqualFold(strings.TrimSpace(*email), targetEmail) && item.Status != model.SwitchTargetFailed {
				confirmed := switchTargetResult(model.SwitchTargetConfirmed, "已通过运行态确认此宿主使用目标账号")
				confirmed.ActualEmail = email
				return confirmed, notes
			}
		} else if err == nil && !stopped {
			// 宿主原本未运行且本次未启动，直接结束核验不等待。
			return item, notes
		}
		if verifyCtx.Err() != nil {
			break
		}
		timer := time.NewTimer(pollInterval)
		select {
		case <-verifyCtx.Done():
			timer.Stop()
		case <-timer.C:
		}
		if verifyCtx.Err() != nil {
			break
		}
	}

	var note string
	switch {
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

func switchTargetResult(status model.AccountSwitchTargetStatus, message string) model.AccountSwitchTargetResult {
	item := model.AccountSwitchTargetResult{Status: status}
	if message != "" {
		item.Message = &message
	}
	return item
}

func switchTargetUpdated(item model.AccountSwitchTargetResult) bool {
	return item.Status == model.SwitchTargetConfigured || item.Status == model.SwitchTargetConfirmed || item.Status == model.SwitchTargetPendingRestart
}

func summarizeSwitchTargets(targets map[string]model.AccountSwitchTargetResult, keys []string) model.AccountSwitchTargetResult {
	status := model.SwitchTargetFailed
	var messages []string
	for _, key := range keys {
		item := targets[key]
		if item.Status == model.SwitchTargetPendingRestart {
			status = model.SwitchTargetPendingRestart
		} else if switchTargetUpdated(item) && status != model.SwitchTargetPendingRestart {
			// 汇总不能把一个宿主的运行态确认扩张到全部应用。
			status = model.SwitchTargetConfigured
		}
		if warning := switchTargetWarning(key, item); warning != "" {
			messages = append(messages, warning)
		}
	}
	return switchTargetResult(status, strings.Join(messages, "；"))
}

// 认证存储的 CONFIGURED 已代表写入成功；宿主的 CONFIGURED 则仍缺少运行态证据。
func switchTargetWarning(key string, item model.AccountSwitchTargetResult) string {
	label := map[string]string{"shared_file": "共享认证文件", "system": "系统认证", "ide": "IDE", "app": "App", "cli": "CLI", "extension": "VS Code"}[key]
	switch item.Status {
	case model.SwitchTargetFailed:
		if item.Message != nil && strings.Contains(*item.Message, ErrSwitchRollbackIncomplete.Error()) {
			return label + "：更新失败且回滚不完整，请手动检查认证"
		}
		return label + "：更新失败，请查看该项详情"
	case model.SwitchTargetPendingRestart:
		return label + "：需手动重新启动或检查运行账号"
	case model.SwitchTargetConfigured:
		if key != "shared_file" && key != "system" {
			return label + "：运行账号尚未确认"
		}
	}
	return ""
}

func finalizeSwitchReport(report *model.AccountSwitchReport, updated bool, resultErr error) {
	var messages []string
	if !updated {
		messages = append(messages, "未能更新任何认证，主账号未更新")
	}
	for _, key := range []string{"shared_file", "system", "ide", "app", "cli", "extension"} {
		if warning := switchTargetWarning(key, report.Targets[key]); warning != "" {
			messages = append(messages, warning)
		}
	}
	if resultErr != nil {
		messages = append(messages, "切号已中断，已完成的外部认证更新保留："+resultErr.Error())
	}
	if report.ErrorMessage != nil {
		messages = append(messages, *report.ErrorMessage)
	}
	report.OverallStatus = model.SwitchOverallSuccess
	report.ErrorMessage = nil
	if len(messages) > 0 {
		report.OverallStatus = model.SwitchOverallWarning
		message := strings.Join(messages, "；")
		report.ErrorMessage = &message
	}
	if !updated {
		report.OverallStatus = model.SwitchOverallError
	}
}

func (c *AccountSwitchCoordinator) switchHosts() *HostManager {
	if c.hostManager != nil {
		return c.hostManager
	}
	return NewHostManager()
}
