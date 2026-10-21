package host

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// AccountSwitchCoordinator 负责 1:1 对齐 CMP 的宿主切号事务协调与物理凭据注入
type AccountSwitchCoordinator struct {
	mu             sync.Mutex
	accountStore   *store.AccountStore
	processManager *ProcessManager
	// switchLock 跨进程切号排他锁，防止外部 Cockpit/VSCode 插件并发切号。
	// 1:1 对齐 Kotlin `CrossProcessAccountSwitchLock`。
	switchLock *CrossProcessAccountSwitchLock
}

// NewAccountSwitchCoordinator 为指定账号仓储创建独立协调器。
// 禁止用进程级 singleton 复用首个 store，否则测试与多实例会串账号。
func NewAccountSwitchCoordinator(accountStore *store.AccountStore) *AccountSwitchCoordinator {
	return &AccountSwitchCoordinator{
		accountStore:   accountStore,
		processManager: DefaultProcessManager,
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
	Path          string
	Existed       bool
	OriginalBytes []byte
}

// SwitchOriginalState 切号前的物理快照
type SwitchOriginalState struct {
	Files                 []FileSnapshot
	AccountStore          *store.AccountStore
	PreviousActiveID      string
	PreviousActiveFlags   map[string]bool
	PreviousAccountTokens map[string]model.OAuthTokens
	SystemCredential      *SystemCredentialSnapshot
}

func (s *SwitchOriginalState) Rollback() {
	for i := len(s.Files) - 1; i >= 0; i-- {
		snap := s.Files[i]
		if snap.Existed {
			_ = store.WriteFileAtomically(snap.Path, snap.OriginalBytes, true)
		} else {
			_ = os.Remove(snap.Path)
		}
	}
	if s.SystemCredential != nil {
		_ = DefaultSystemCredentialStore.Restore(context.Background(), s.SystemCredential)
	}
	if s.AccountStore != nil {
		_ = s.AccountStore.RestoreSwitchState(s.PreviousActiveID, s.PreviousActiveFlags, s.PreviousAccountTokens)
	}
}

// ExecuteSwitch 执行账号切换全流程事务（具备 4 阶段进度广播与原子回滚）
func (c *AccountSwitchCoordinator) ExecuteSwitch(
	req model.AccountSwitchRequest,
	onProgress func(phase string),
) (*model.AccountSwitchReport, error) {
	// 跨进程排他：与外部 Cockpit/VSCode 插件共享同一把锁
	if c.switchLock != nil {
		var report *model.AccountSwitchReport
		var switchErr error
		lockErr := c.switchLock.WithLock("antigravity-studio", func() error {
			report, switchErr = c.executeSwitchLocked(req, onProgress)
			return nil
		})
		if lockErr != nil {
			return nil, lockErr
		}
		return report, switchErr
	}
	return c.executeSwitchLocked(req, onProgress)
}

// executeSwitchLocked 在进程内互斥保护下执行切号事务。
func (c *AccountSwitchCoordinator) executeSwitchLocked(
	req model.AccountSwitchRequest,
	onProgress func(phase string),
) (*model.AccountSwitchReport, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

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

	// 阶段 1：预热与刷新 Token
	if onProgress != nil {
		onProgress("1/4 正在预热与续期目标账号 Token...")
	}
	if targetAccount.Tokens.RefreshToken != "" {
		newAccessToken, newExpiry, err := auth.GetDefaultOAuthManager().RefreshAccessToken(targetAccount.Tokens.RefreshToken)
		if err == nil && newAccessToken != "" {
			targetAccount.Tokens.AccessToken = newAccessToken
			targetAccount.Tokens.ExpiryTimestamp = newExpiry
			_ = c.accountStore.SaveAccount(*targetAccount)
		}
	}

	// 阶段 2：捕获原始物理快照
	snapshot := c.captureOriginalState(req.ApplyToIDE, req.ApplyToAppCli)
	snapshot.AccountStore = c.accountStore
	snapshot.PreviousActiveID = c.accountStore.GetActiveAccountID()
	snapshot.PreviousActiveFlags = make(map[string]bool)
	snapshot.PreviousAccountTokens = make(map[string]model.OAuthTokens)
	for _, account := range c.accountStore.GetAccounts() {
		snapshot.PreviousActiveFlags[account.ID] = account.IsActive
		snapshot.PreviousAccountTokens[account.ID] = account.Tokens
	}

	// 检查宿主当前是否运行中
	ideWasRunning := c.isHostRunning(model.HostTypeIDE)
	appWasRunning := c.isHostRunning(model.HostTypeApp)
	vsCodeWasRunning := c.isHostRunning(model.HostTypeVSCode) || c.isHostRunning(model.HostTypeExtension)
	report.IDEWasRunning = ideWasRunning
	report.AppWasRunning = appWasRunning

	var switchErr error
	defer func() {
		if switchErr != nil {
			snapshot.Rollback()
		}
	}()

	// 阶段 3：如果勾选了重启且正在运行，先终止宿主
	if onProgress != nil {
		onProgress("2/4 正在协调宿主生命周期...")
	}
	if req.ApplyToIDE && req.RestartIDE && ideWasRunning {
		if err := c.processManager.terminateHost(model.HostTypeIDE); err != nil {
			switchErr = fmt.Errorf("Antigravity IDE 退出失败，已取消切号: %w", err)
			report.OverallStatus = model.SwitchOverallError
			errMsg := switchErr.Error()
			report.ErrorMessage = &errMsg
			return report, switchErr
		}
	}
	if req.ApplyToAppCli && req.RestartApp {
		if appWasRunning {
			if err := c.processManager.terminateHost(model.HostTypeApp); err != nil {
				switchErr = fmt.Errorf("Antigravity App 退出失败，已取消切号: %w", err)
				report.OverallStatus = model.SwitchOverallError
				errMsg := switchErr.Error()
				report.ErrorMessage = &errMsg
				return report, switchErr
			}
		}
		if vsCodeWasRunning {
			_ = c.processManager.terminateHost(model.HostTypeExtension)
			_ = c.processManager.terminateHost(model.HostTypeVSCode)
		}
	}

	// 阶段 4：物理凭据写入事务
	if onProgress != nil {
		onProgress("3/4 正在物理写入目标账号凭据与系统存储...")
	}

	// 4.1 写入 IDE 状态数据库
	if req.ApplyToIDE {
		ideResult := c.injectIdeCredentials(*targetAccount)
		report.IDE = ideResult
		if ideResult.Status == model.SwitchTargetFailed {
			switchErr = fmt.Errorf("IDE 凭据写入失败: %v", ideResult.Message)
			report.OverallStatus = model.SwitchOverallError
			errMsg := switchErr.Error()
			report.ErrorMessage = &errMsg
			return report, switchErr
		}
	}

	// 4.2 写入 App & CLI 共享凭据与系统钥匙串
	if req.ApplyToAppCli {
		appCliResult := c.injectAppCliCredentials(*targetAccount)
		report.AppCli = appCliResult
		if appCliResult.Status == model.SwitchTargetFailed {
			switchErr = fmt.Errorf("App & CLI 凭据写入失败: %v", appCliResult.Message)
			report.OverallStatus = model.SwitchOverallError
			errMsg := switchErr.Error()
			report.ErrorMessage = &errMsg
			return report, switchErr
		}
	}

	// 阶段 5：拉起请求重启的宿主
	if onProgress != nil {
		onProgress("4/4 正在重新拉起目标宿主并确认生效...")
	}
	if req.ApplyToIDE && req.RestartIDE && ideWasRunning {
		time.Sleep(300 * time.Millisecond)
		if err := c.processManager.launchHost(model.HostTypeIDE); err != nil {
			switchErr = fmt.Errorf("Antigravity IDE 启动失败: %w", err)
			report.OverallStatus = model.SwitchOverallError
			errMsg := switchErr.Error()
			report.ErrorMessage = &errMsg
			return report, switchErr
		}
		if !c.waitUntilRunning(model.HostTypeIDE) {
			switchErr = fmt.Errorf("Antigravity IDE 启动后未进入运行状态")
			report.OverallStatus = model.SwitchOverallError
			errMsg := switchErr.Error()
			report.ErrorMessage = &errMsg
			return report, switchErr
		}
	}
	if req.ApplyToAppCli && req.RestartApp {
		if appWasRunning {
			time.Sleep(300 * time.Millisecond)
			if err := c.processManager.launchHost(model.HostTypeApp); err != nil {
				switchErr = fmt.Errorf("Antigravity App 启动失败: %w", err)
				report.OverallStatus = model.SwitchOverallError
				errMsg := switchErr.Error()
				report.ErrorMessage = &errMsg
				return report, switchErr
			}
			if !c.waitUntilRunning(model.HostTypeApp) {
				switchErr = fmt.Errorf("Antigravity App 启动后未进入运行状态")
				report.OverallStatus = model.SwitchOverallError
				errMsg := switchErr.Error()
				report.ErrorMessage = &errMsg
				return report, switchErr
			}
		}
		if vsCodeWasRunning {
			time.Sleep(300 * time.Millisecond)
			_ = c.processManager.launchHost(model.HostTypeExtension)
		}
	}

	// 阶段 6：真实轮询验证切号是否生效（对齐 KMP AccountSwitchVerifier）
	verifyCtx, cancel := context.WithTimeout(context.Background(), getSwitchVerifyTimeout()+500*time.Millisecond)
	defer cancel()

	verified := c.VerifySwitchTargets(verifyCtx, SwitchVerificationInput{
		TargetEmail:                  targetAccount.Profile.Email,
		ApplyToIDE:                   req.ApplyToIDE,
		ApplyToAppCli:                req.ApplyToAppCli,
		RestartIDE:                   req.RestartIDE,
		RestartApp:                   req.RestartApp,
		IDEWasRunning:                ideWasRunning,
		AppWasRunning:                appWasRunning,
		IDEUnavailable:               !c.isHostInstalled(model.HostTypeIDE),
		AppUnavailable:               !c.isHostInstalled(model.HostTypeApp),
		SharedCredentialsWritten:     req.ApplyToAppCli,
		SharedCredentialTokenMatches: c.verifySharedCredentialToken(*targetAccount),
	})
	verified.AppliedAccount = *targetAccount
	report = verified

	// 阶段 7：仅在验证成功后提交账号存储（App & CLI 为 KMP 提交条件）。
	if req.ApplyToAppCli {
		if err := c.accountStore.CommitSwitchedAccount(*targetAccount); err != nil {
			switchErr = fmt.Errorf("持久化切号状态失败: %w", err)
			report.OverallStatus = model.SwitchOverallError
			errMsg := switchErr.Error()
			report.ErrorMessage = &errMsg
			return report, switchErr
		}
		if stored, err := c.accountStore.GetAccount(context.Background(), targetAccount.Profile.Email); err == nil {
			report.AppliedAccount = *stored
		}
	}
	// 阶段 8：结算最终报告（FAILED 优先于 CONFIGURED）
	report.OverallStatus = model.SwitchOverallSuccess
	for _, target := range []model.AccountSwitchTargetResult{report.IDE, report.AppCli} {
		if target.Status == model.SwitchTargetFailed {
			report.OverallStatus = model.SwitchOverallError
			msg := buildVerificationError(report)
			report.ErrorMessage = &msg
			switchErr = fmt.Errorf("%s", msg)
			return report, switchErr
		}
		if target.Status == model.SwitchTargetConfigured ||
			target.Status == model.SwitchTargetPendingRestart {
			report.OverallStatus = model.SwitchOverallWarning
		}
	}

	return report, nil
}

// waitUntilRunning 在 8 秒内轮询宿主是否进入运行状态（对齐 KMP HOST_START_TIMEOUT_MS）。
func (c *AccountSwitchCoordinator) waitUntilRunning(hostType model.HostType) bool {
	deadline := time.Now().Add(8 * time.Second)
	for {
		if c.isHostRunning(hostType) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// verifySharedCredentialToken 校验共享凭据文件中的 access_token 是否与目标账号一致。
func (c *AccountSwitchCoordinator) verifySharedCredentialToken(acc model.AccountInfo) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	primary := filepath.Join(home, ".gemini", "oauth_creds.json")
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
		return "目标应用未确认账号切换结果"
	}
	return strings.Join(parts, "；")
}

// --------------------------------------------------------------------------
// 凭据注入细节实现
// --------------------------------------------------------------------------

func (c *AccountSwitchCoordinator) injectAppCliCredentials(acc model.AccountInfo) model.AccountSwitchTargetResult {
	home, err := os.UserHomeDir()
	if err != nil {
		msg := err.Error()
		return model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg}
	}

	if err := syncAppCliCredentialFiles(home, acc); err != nil {
		msg := err.Error()
		return model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg}
	}

	if err := writeJetskiStandaloneToken(home, acc); err != nil {
		msg := fmt.Sprintf("App 共享凭据兼容投影写入失败: %v", err)
		return model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg}
	}
	if appDb, err := ResolveStateDbPath(model.HostTypeApp); err == nil && fileExists(appDb) {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		err := NewSQLiteStateDbInjector().InjectOAuthCredentials(ctx, appDb, acc.Tokens, acc.Profile.Email)
		cancel()
		if err != nil {
			msg := fmt.Sprintf("App 运行态凭据库写入失败: %v", err)
			return model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg}
		}
	}

	primary := filepath.Join(home, ".gemini", "oauth_creds.json")
	email, readErr := readCredentialFileEmail(primary)
	if readErr != nil {
		msg := fmt.Sprintf("App & CLI 凭据写入后回读失败: %v", readErr)
		return model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg}
	}
	if !strings.EqualFold(email, acc.Profile.Email) {
		msg := fmt.Sprintf("App & CLI 凭据回读邮箱不匹配（期望 %s，实际 %s）", acc.Profile.Email, email)
		return model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg}
	}

	return model.AccountSwitchTargetResult{Status: model.SwitchTargetConfirmed, ActualEmail: &email}
}

// syncAppCliCredentialFiles 保留原凭据文件未知字段，仅同步账号相关字段。
func syncAppCliCredentialFiles(home string, acc model.AccountInfo) error {
	primary := filepath.Join(home, ".gemini", "oauth_creds.json")
	fields := make(map[string]any)
	if raw, err := os.ReadFile(primary); err == nil {
		_ = json.Unmarshal(raw, &fields)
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
	// 若 access_token 为空但持有 refresh_token，预先续期获得有效 Token 后再落盘（彻底杜绝 VS Code 启动读到空 Token 掉登录）
	if accessToken == "" && refreshToken != "" {
		newTok, newExp, err := auth.GetDefaultOAuthManager().RefreshAccessToken(refreshToken)
		if err == nil && newTok != "" {
			accessToken = newTok
			if newExp > 0 {
				expirySeconds = newExp
			}
		}
	}
	if accessToken == "" {
		if existing, ok := fields["access_token"].(string); ok && strings.TrimSpace(existing) != "" {
			accessToken = strings.TrimSpace(existing)
		}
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
	if tokenObj, ok := fields["token"].(map[string]any); ok && tokenObj != nil {
		tokenObj["access_token"] = accessToken
		tokenObj["refresh_token"] = refreshToken
		tokenObj["token_type"] = tokenType
		tokenObj["expiry_timestamp"] = expirySeconds
		if acc.Tokens.IDToken != nil && strings.TrimSpace(*acc.Tokens.IDToken) != "" {
			tokenObj["id_token"] = *acc.Tokens.IDToken
		} else {
			delete(tokenObj, "id_token")
		}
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
	for _, target := range appCliCredentialFiles(home) {
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return fmt.Errorf("创建凭据目录失败 %s: %w", filepath.Dir(target), err)
		}
		if err := store.WriteFileAtomically(target, data, true); err != nil {
			return fmt.Errorf("写入凭据文件失败 %s: %w", target, err)
		}
	}
	if err := DefaultSystemCredentialStore.Inject(context.Background(), acc); err != nil {
		return fmt.Errorf("写入系统级安全凭据失败: %w", err)
	}
	return nil
}

// SyncAppCliCredentialFilesForTest 暴露凭据文件同步给外部包测试。
func SyncAppCliCredentialFilesForTest(home string, acc model.AccountInfo) error {
	return syncAppCliCredentialFiles(home, acc)
}

// resolveJetskiStandaloneTokenFile 返回 App/CLI 兼容 token 投影路径。
func resolveJetskiStandaloneTokenFile(home string) string {
	dataDir := strings.TrimSpace(os.Getenv("ANTIGRAVITY_DATA_DIR"))
	if dataDir == "" {
		dataDir = strings.TrimSpace(os.Getenv("GEMINI_DATA_DIR"))
	}
	if dataDir == "" {
		dataDir = filepath.Join(home, ".gemini")
	}
	return filepath.Join(dataDir, "jetski-standalone-oauth-token")
}

// writeJetskiStandaloneToken 写入 App 读取的兼容 token 投影。
func writeJetskiStandaloneToken(home string, acc model.AccountInfo) error {
	expirySeconds := acc.Tokens.ExpiryTimestamp
	if expirySeconds > 100_000_000_000 {
		expirySeconds /= 1000
	}
	expiry := time.Unix(expirySeconds, 0).UTC().Format("2006-01-02T15:04:05.000Z")
	payload := map[string]any{
		"token": map[string]any{
			"access_token":  acc.Tokens.AccessToken,
			"token_type":    "Bearer",
			"refresh_token": acc.Tokens.RefreshToken,
			"expiry":        expiry,
		},
		"auth_method": "consumer",
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	target := resolveJetskiStandaloneTokenFile(home)
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return err
	}
	return store.WriteFileAtomically(target, data, true)
}

// appCliCredentialFiles 返回 App / CLI 共享凭据的全部落盘位置。
// 对齐 Kotlin OfficialCredentialsStore.resolveTargetFiles：
// 只写已存在的文件或父目录已存在的候选，避免凭空创建无关目录。
func appCliCredentialFiles(home string) []string {
	candidates := []string{
		filepath.Join(home, ".gemini", "oauth_creds.json"),
		filepath.Join(home, ".gemini", "oauth_credentials.json"),
		filepath.Join(home, ".gemini", "antigravity", "oauth_credentials.json"),
	}

	switch runtime.GOOS {
	case "darwin":
		candidates = append(candidates,
			filepath.Join(home, "Library", "Application Support", "Antigravity", "oauth_credentials.json"))
	case "windows":
		if appData := os.Getenv("APPDATA"); appData != "" {
			candidates = append(candidates, filepath.Join(appData, "Antigravity", "oauth_credentials.json"))
		}
	default:
		configHome := os.Getenv("XDG_CONFIG_HOME")
		if configHome == "" {
			configHome = filepath.Join(home, ".config")
		}
		candidates = append(candidates, filepath.Join(configHome, "Antigravity", "oauth_credentials.json"))
	}

	var out []string
	seen := make(map[string]bool)
	for _, path := range candidates {
		if seen[path] {
			continue
		}
		seen[path] = true
		// 主文件必写；其余仅当文件或父目录已存在时写入
		if fileExists(path) || dirExists(filepath.Dir(path)) {
			out = append(out, path)
		}
	}
	return out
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

func injectMacKeychain(account, secretData string) error {
	// security add-generic-password -s "gemini" -a "antigravity" -w "..." -U
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "security", "add-generic-password", "-s", "gemini", "-a", "antigravity", "-w", secretData, "-U")
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("security 命令执行失败: %w", err)
	}
	return nil
}

func (c *AccountSwitchCoordinator) injectIdeCredentials(acc model.AccountInfo) model.AccountSwitchTargetResult {
	dbFile := c.resolveIdeStateDbFile()
	if dbFile == "" || !fileExists(dbFile) {
		msg := "未检测到本地已安装的 Antigravity IDE 数据库，仅更新外部关联"
		return model.AccountSwitchTargetResult{
			Status:  model.SwitchTargetConfigured,
			Message: &msg,
		}
	}

	// 复用已对齐真实 protobuf 编码的注入器。
	// state.vscdb 的 userStatus / oauthToken 是 base64(protobuf topic)，
	// 直接写 JSON 会导致 IDE 完全读不出账号。
	injector := NewSQLiteStateDbInjector()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	if err := injector.InjectOAuthCredentials(ctx, dbFile, acc.Tokens, acc.Profile.Email); err != nil {
		msg := fmt.Sprintf("写入 IDE 凭据库失败: %v", err)
		return model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg}
	}

	// 回读验证：确认写入后 IDE 侧确实能解析出目标邮箱
	profile, readErr := injector.ReadProfile(ctx, dbFile)
	if readErr != nil || profile == nil || !strings.EqualFold(profile.Email, acc.Profile.Email) {
		msg := fmt.Sprintf("IDE 凭据写入后回读校验失败（期望 %s）", acc.Profile.Email)
		if readErr != nil {
			msg = fmt.Sprintf("IDE 凭据写入后回读校验失败: %v", readErr)
		}
		return model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg}
	}

	email := profile.Email
	return model.AccountSwitchTargetResult{
		Status:      model.SwitchTargetConfirmed,
		ActualEmail: &email,
	}
}

func (c *AccountSwitchCoordinator) captureOriginalState(applyToIDE, applyToAppCli bool) *SwitchOriginalState {
	var files []FileSnapshot

	home, _ := os.UserHomeDir()
	if applyToAppCli && home != "" {
		for _, credsFile := range appCliCredentialFiles(home) {
			files = append(files, captureFile(credsFile))
		}
		files = append(files, captureFile(resolveJetskiStandaloneTokenFile(home)))

		activeFile := filepath.Join(home, ".gemini", "antigravity", "active-account.json")
		files = append(files, captureFile(activeFile))
	}

	if applyToIDE {
		ideDb := c.resolveIdeStateDbFile()
		if ideDb != "" && fileExists(ideDb) {
			files = append(files, captureFile(ideDb))
		}
	}
	if applyToAppCli {
		if appDb, err := ResolveStateDbPath(model.HostTypeApp); err == nil && fileExists(appDb) {
			files = append(files, captureFile(appDb))
		}
	}

	var sysCred *SystemCredentialSnapshot
	if applyToAppCli {
		sysCred, _ = DefaultSystemCredentialStore.Capture(context.Background())
	}

	return &SwitchOriginalState{Files: files, SystemCredential: sysCred}
}

func captureFile(path string) FileSnapshot {
	existed := fileExists(path)
	var bytes []byte
	if existed {
		bytes, _ = os.ReadFile(path)
	}
	return FileSnapshot{
		Path:          path,
		Existed:       existed,
		OriginalBytes: bytes,
	}
}

func (c *AccountSwitchCoordinator) resolveIdeStateDbFile() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}

	var candidates []string
	if runtime.GOOS == "darwin" {
		candidates = []string{
			filepath.Join(home, "Library", "Application Support", "Antigravity IDE", "User", "globalStorage", "state.vscdb"),
			filepath.Join(home, "Library", "Application Support", "Code", "User", "globalStorage", "state.vscdb"),
		}
	} else if runtime.GOOS == "windows" {
		appData := os.Getenv("APPDATA")
		if appData != "" {
			candidates = []string{
				filepath.Join(appData, "Antigravity IDE", "User", "globalStorage", "state.vscdb"),
				filepath.Join(appData, "Code", "User", "globalStorage", "state.vscdb"),
			}
		}
	} else {
		candidates = []string{
			filepath.Join(home, ".config", "Antigravity IDE", "User", "globalStorage", "state.vscdb"),
			filepath.Join(home, ".config", "Code", "User", "globalStorage", "state.vscdb"),
		}
	}

	for _, cand := range candidates {
		if fileExists(cand) {
			return cand
		}
	}
	if len(candidates) > 0 {
		return candidates[0]
	}
	return ""
}

func (c *AccountSwitchCoordinator) isHostRunning(hostType model.HostType) bool {
	mgr := NewHostManager()
	pids := mgr.findHostPIDs(hostType)
	return len(pids) > 0
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}
