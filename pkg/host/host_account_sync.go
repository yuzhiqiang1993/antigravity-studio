package host

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// 宿主活跃态防抖宽限期，对齐 Kotlin DefaultHostAccountService。
const hostActiveGracePeriod = 60 * time.Second

// legacyCredentialRepairInterval 历史凭据自愈的最小检查间隔。
// 该修复只针对旧版本写坏的数据，修好即永久生效，无需跟随 5s 同步节奏。
const legacyCredentialRepairInterval = 10 * time.Minute

var (
	legacyCredentialRepairMu sync.Mutex
	legacyCredentialRepairAt time.Time
)

// shouldCheckLegacyCredentialRepair 判断本轮同步是否需要执行历史凭据自愈。
func shouldCheckLegacyCredentialRepair() bool {
	legacyCredentialRepairMu.Lock()
	defer legacyCredentialRepairMu.Unlock()
	now := time.Now()
	if !legacyCredentialRepairAt.IsZero() && now.Sub(legacyCredentialRepairAt) < legacyCredentialRepairInterval {
		return false
	}
	legacyCredentialRepairAt = now
	return true
}

// fileStamp 文件戳（mtime + size）。
// SQLite WAL 模式下写入可能只落到 -wal，因此 state.vscdb 的戳必须同时覆盖 db 与 -wal。
type fileStamp struct {
	modNano int64
	size    int64
}

func stampOf(path string) fileStamp {
	fi, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{modNano: fi.ModTime().UnixNano(), size: fi.Size()}
}

// stateDbProfileEntry 缓存 state.vscdb 的账号解析结果。
// 5s 账号同步会反复读同一份凭据库，文件未变时没必要重复打开 SQLite。
type stateDbProfileEntry struct {
	db      fileStamp
	wal     fileStamp
	profile *model.AccountProfile
}

var stateDbProfileCache sync.Map // dbPath -> stateDbProfileEntry

// appCliCredentialEntry 缓存 App/CLI 共享凭据的解析结果。
type appCliCredentialEntry struct {
	stamp   fileStamp
	profile *model.AccountProfile
}

var appCliCredentialCache sync.Map // path -> appCliCredentialEntry

// cloneAccountProfile 返回只读副本，避免调用方意外改写缓存中的实例。
func cloneAccountProfile(profile *model.AccountProfile) *model.AccountProfile {
	if profile == nil {
		return nil
	}
	copied := *profile
	return &copied
}

type hostAccountActivity struct {
	email string
	at    time.Time
}

// HostAccountSyncService 宿主账号同步与活跃态感知。
//
// 对齐 Kotlin DefaultHostAccountService：
//   - 周期探测 IDE / App / CLI 的真实登录账号；
//   - 活跃态带 60s 宽限期，避免系统命令或网络抖动导致 UI 掉标闪烁；
//   - 自动把宿主已登录账号导入 Studio 账号池（含 refresh_token 补齐）；
//   - 切号事务通过 BeginSwitch / EndSwitch 暂停同步，PrepareForSwitch 仅失效旧证据。
type HostAccountSyncService struct {
	mu              sync.Mutex
	syncMu          sync.Mutex
	syncBlockedErr  error // 由 syncMu 保护；Start/Stop 和 BeginSwitch 均不能解除。
	accountStore    *store.AccountStore
	hostManager     *HostManager
	onQuotaRefresh  func(accountID string)
	onActiveChanged func(ideEmail, appCliEmail string)

	ideActiveEmail    string
	ideActiveAt       time.Time
	appCliActiveEmail string
	appCliActiveAt    time.Time
	activeByHost      map[model.HostType]hostAccountActivity
	generation        int64

	running bool
	cancel  context.CancelFunc
	done    chan struct{}
}

// NewHostAccountSyncService 创建宿主账号同步服务。
func NewHostAccountSyncService(
	accountStore *store.AccountStore,
	hostManager *HostManager,
	onQuotaRefresh func(accountID string),
	onActiveChanged ...func(ideEmail, appCliEmail string),
) *HostAccountSyncService {
	service := &HostAccountSyncService{
		accountStore:   accountStore,
		hostManager:    hostManager,
		onQuotaRefresh: onQuotaRefresh,
	}
	if len(onActiveChanged) > 0 {
		service.onActiveChanged = onActiveChanged[0]
	}
	return service
}

// Start 启动后台周期同步。
func (s *HostAccountSyncService) Start(interval time.Duration) {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	done := make(chan struct{})
	s.done = done
	s.running = true
	s.mu.Unlock()

	go func() {
		defer func() {
			s.mu.Lock()
			s.running = false
			s.cancel = nil
			close(done)
			s.mu.Unlock()
		}()
		// 启动即同步一次；停止时同时取消在途探测和同步锁等待。
		logProbeError("sync host accounts", s.SyncContext(ctx))
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				logProbeError("sync host accounts", s.SyncContext(ctx))
			}
		}
	}()
}

// Stop 停止后台同步。
func (s *HostAccountSyncService) Stop() {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return
	}
	cancel := s.cancel
	done := s.done
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

// BeginSwitch 等待本轮同步完成，并在切号及回滚期间阻止新的同步。
// 成功后必须调用 EndSwitch；需同步切号结果时，应先 EndSwitch 再 SyncContext。
func (s *HostAccountSyncService) BeginSwitch(ctx context.Context, appCli, ide bool) error {
	if err := s.lockSync(ctx); err != nil {
		return err
	}
	s.PrepareForSwitch(appCli, ide)
	return nil
}

// EndSwitch 释放切号互斥并丢弃事务期间缓存的探测结果。
// 回滚不完整后持续拒绝同步，只有后续切号成功才解除；无参数兼容旧的成功调用。
func (s *HostAccountSyncService) EndSwitch(switchErrors ...error) {
	defer s.syncMu.Unlock()
	switchErr := errors.Join(switchErrors...)
	if errors.Is(switchErr, ErrSwitchRollbackIncomplete) {
		s.syncBlockedErr = switchErr
	} else if switchErr == nil {
		s.syncBlockedErr = nil
	}
	clearLanguageServerPortCache()
	if s.hostManager != nil {
		s.hostManager.InvalidateDetectCache()
	}
}

func (s *HostAccountSyncService) lockSync(ctx context.Context) error {
	for !s.syncMu.TryLock() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err := ctx.Err(); err != nil {
		s.syncMu.Unlock()
		return err
	}
	return nil
}

// PrepareForSwitch 在切号前失效旧探测证据（对齐 KMP prepareForSwitch）。
// 仅保留旧 API 语义，不阻止新同步；完整切号事务应使用 BeginSwitch / EndSwitch。
func (s *HostAccountSyncService) PrepareForSwitch(appCli, ide bool) {
	if !appCli && !ide {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.generation++
	clearLanguageServerPortCache()
	if appCli {
		s.appCliActiveEmail = ""
		s.appCliActiveAt = time.Time{}
		for _, hostType := range []model.HostType{model.HostTypeApp, model.HostTypeCLI, model.HostTypeVSCode} {
			delete(s.activeByHost, hostType)
		}
	}
	if ide {
		s.ideActiveEmail = ""
		s.ideActiveAt = time.Time{}
	}
}

// ActiveEmails 返回当前（含宽限期）的宿主活跃邮箱。
func (s *HostAccountSyncService) ActiveEmails() (ideEmail, appCliEmail string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activeEmailsLocked(time.Now())
}

func (s *HostAccountSyncService) activeEmailsLocked(now time.Time) (ideEmail, appCliEmail string) {
	ideEmail = s.ideActiveEmail
	appCliEmail = s.appCliActiveEmail
	if ideEmail != "" && !s.ideActiveAt.IsZero() && now.Sub(s.ideActiveAt) > hostActiveGracePeriod {
		ideEmail = ""
	}
	if appCliEmail != "" && !s.appCliActiveAt.IsZero() && now.Sub(s.appCliActiveAt) > hostActiveGracePeriod {
		appCliEmail = ""
	}
	return ideEmail, appCliEmail
}

// ActiveHostEmails 按实际宿主提供运行态邮箱；app_cli 仅保留为旧界面的聚合别名。
func (s *HostAccountSyncService) ActiveHostEmails() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	ide, appCli := s.activeEmailsLocked(now)
	result := map[string]string{"ide": ide, "app_cli": appCli, "app": "", "cli": "", "vscode": ""}
	for hostType, activity := range s.activeByHost {
		if now.Sub(activity.at) <= hostActiveGracePeriod {
			result[hostType] = activity.email
		}
	}
	return result
}

// Sync 保留旧调用方式；需要感知取消或扫描失败的调用方应使用 SyncContext。
func (s *HostAccountSyncService) Sync() {
	logProbeError("sync host accounts", s.SyncContext(context.Background()))
}

// SyncContext 执行一次宿主账号同步。探测失败时不导入静态凭据、不刷新活跃态。
func (s *HostAccountSyncService) SyncContext(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.lockSync(ctx); err != nil {
		return err
	}
	defer s.syncMu.Unlock()
	if s.syncBlockedErr != nil {
		return fmt.Errorf("宿主账号同步已暂停，须成功完成后续切号后恢复: %w", s.syncBlockedErr)
	}
	if s.accountStore == nil {
		return nil
	}

	s.mu.Lock()
	generation := s.generation
	s.mu.Unlock()

	var hosts []model.HostDetailedStatus
	if s.hostManager != nil {
		var err error
		hosts, err = s.hostManager.DetectAllContext(ctx, 0)
		if err != nil {
			return fmt.Errorf("sync host accounts: %w", err)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	ideEvidence := detectIdeEvidence(ctx, hosts)
	appCliEvidence := detectAppCliEvidence(hosts)
	runtimeEmails := make(map[model.HostType]string)
	for _, h := range hosts {
		hostType := h.Type
		if hostType == model.HostTypeExtension {
			hostType = model.HostTypeVSCode
		}
		if (hostType == model.HostTypeApp || hostType == model.HostTypeCLI || hostType == model.HostTypeVSCode) &&
			h.IsRunning && h.ActiveEmail != nil && model.IsValidAccountEmail(*h.ActiveEmail) {
			email := strings.TrimSpace(*h.ActiveEmail)
			if previous, seen := runtimeEmails[hostType]; seen && !strings.EqualFold(previous, email) {
				runtimeEmails[hostType] = ""
			} else if !seen {
				runtimeEmails[hostType] = email
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	now := time.Now()
	s.mu.Lock()
	if generation != s.generation {
		s.mu.Unlock()
		return nil
	}
	wasIDEWithinGrace := s.ideActiveEmail != "" &&
		(s.ideActiveAt.IsZero() || now.Sub(s.ideActiveAt) <= hostActiveGracePeriod)
	wasAppCliWithinGrace := s.appCliActiveEmail != "" &&
		(s.appCliActiveAt.IsZero() || now.Sub(s.appCliActiveAt) <= hostActiveGracePeriod)
	// 活跃态更新（带 60s 宽限期防抖）
	previousIDE, previousAppCli := s.ideActiveEmail, s.appCliActiveEmail
	activeChanged := false
	if s.activeByHost == nil {
		s.activeByHost = make(map[model.HostType]hostAccountActivity)
	}
	for _, hostType := range []model.HostType{model.HostTypeApp, model.HostTypeCLI, model.HostTypeVSCode} {
		previous := s.activeByHost[hostType]
		next := previous
		if email := runtimeEmails[hostType]; email != "" {
			next = hostAccountActivity{email: email, at: now}
		} else if now.Sub(previous.at) > hostActiveGracePeriod {
			next = hostAccountActivity{}
		}
		restored := next.email != "" && runtimeEmails[hostType] != "" && now.Sub(previous.at) > hostActiveGracePeriod
		activeChanged = activeChanged || previous.email != next.email || restored
		s.activeByHost[hostType] = next
	}
	if ideEvidence.RuntimeProfile != nil {
		s.ideActiveAt = now
		s.ideActiveEmail = strings.TrimSpace(ideEvidence.RuntimeProfile.Email)
	} else if !wasIDEWithinGrace &&
		(s.ideActiveAt.IsZero() || now.Sub(s.ideActiveAt) > hostActiveGracePeriod) {
		s.ideActiveEmail = ""
	}
	if appCliEvidence.RuntimeProfile != nil {
		s.appCliActiveAt = now
		s.appCliActiveEmail = strings.TrimSpace(appCliEvidence.RuntimeProfile.Email)
	} else if !wasAppCliWithinGrace &&
		(s.appCliActiveAt.IsZero() || now.Sub(s.appCliActiveAt) > hostActiveGracePeriod) {
		s.appCliActiveEmail = ""
	}
	nextIDE, nextAppCli := s.ideActiveEmail, s.appCliActiveEmail
	s.mu.Unlock()
	activeChanged = activeChanged || previousIDE != nextIDE || previousAppCli != nextAppCli ||
		(!wasIDEWithinGrace && ideEvidence.RuntimeProfile != nil) ||
		(!wasAppCliWithinGrace && appCliEvidence.RuntimeProfile != nil)

	// 自动导入宿主账号（对齐 KMP syncHostAccounts）
	if profile := ideEvidence.Profile(); profile != nil {
		s.importHostProfile(*profile, ideEvidence.RuntimeProfile != nil)
	}
	if profile := appCliEvidence.Profile(); profile != nil {
		// App 与 CLI 共用一份凭据；优先采用能确认运行态的 App，其次 CLI。
		s.importHostProfile(*profile, appCliEvidence.RuntimeProfile != nil)
	}
	for _, hostType := range []model.HostType{model.HostTypeApp, model.HostTypeCLI, model.HostTypeVSCode} {
		email := runtimeEmails[hostType]
		if email == "" {
			continue
		}
		if profile := ideEvidence.Profile(); profile != nil && strings.EqualFold(profile.Email, email) {
			continue
		}
		if profile := appCliEvidence.Profile(); profile != nil && strings.EqualFold(profile.Email, email) {
			continue
		}
		s.importHostProfile(model.AccountProfile{Email: email}, true)
	}
	if activeChanged && s.onActiveChanged != nil {
		s.onActiveChanged(nextIDE, nextAppCli)
	}
	return nil
}

// HostAccountEvidence 保存单个宿主生态的账号证据。
// RuntimeProfile 只来自运行态接口；Profile 为运行态优先、静态配置兜底的导入来源。
type HostAccountEvidence struct {
	RuntimeProfile    *model.AccountProfile
	ConfiguredProfile *model.AccountProfile
}

// Profile 返回用于导入账号池的证据，运行态优先。
func (e HostAccountEvidence) Profile() *model.AccountProfile {
	if e.RuntimeProfile != nil {
		return e.RuntimeProfile
	}
	return e.ConfiguredProfile
}

func detectIdeEvidence(ctx context.Context, hosts []model.HostDetailedStatus) HostAccountEvidence {
	evidence := HostAccountEvidence{}
	for _, h := range hosts {
		if h.Type != model.HostTypeIDE || !h.IsRunning || h.ActiveEmail == nil {
			continue
		}
		email := strings.TrimSpace(*h.ActiveEmail)
		if model.IsValidAccountEmail(email) {
			evidence.RuntimeProfile = &model.AccountProfile{
				Email: email,
				Name:  hostDisplayName(email),
				Tier:  model.TierPro,
			}
		}
		break
	}
	if profile := readStateDbProfile(ctx, model.HostTypeIDE); profile != nil {
		evidence.ConfiguredProfile = profile
		if evidence.RuntimeProfile == nil {
			for _, h := range hosts {
				if h.Type == model.HostTypeIDE && h.IsRunning {
					evidence.RuntimeProfile = profile
					break
				}
			}
		}
	}
	return evidence
}

func detectAppCliEvidence(hosts []model.HostDetailedStatus) HostAccountEvidence {
	evidence := HostAccountEvidence{}
	var cliProfile *model.AccountProfile
	for _, h := range hosts {
		if (h.Type != model.HostTypeApp && h.Type != model.HostTypeCLI) ||
			!h.IsRunning || h.ActiveEmail == nil {
			continue
		}
		email := strings.TrimSpace(*h.ActiveEmail)
		if !model.IsValidAccountEmail(email) {
			continue
		}
		profile := &model.AccountProfile{
			Email: email,
			Name:  hostDisplayName(email),
			Tier:  model.TierPro,
		}
		if h.Type == model.HostTypeApp {
			evidence.RuntimeProfile = profile
			break
		}
		if cliProfile == nil {
			cliProfile = profile
		}
	}
	if evidence.RuntimeProfile == nil {
		evidence.RuntimeProfile = cliProfile
	}
	if profile := readAppCliCredentialProfile(); profile != nil {
		evidence.ConfiguredProfile = profile
	} else if home, err := os.UserHomeDir(); err == nil {
		if profile := readAppCliCredentialProfileFromPath(resolveJetskiStandaloneTokenFile(home)); profile != nil {
			evidence.ConfiguredProfile = profile
		}
	}
	return evidence
}

// readStateDbProfile 读取 IDE state.vscdb 中的静态账号配置。
func readStateDbProfile(ctx context.Context, hostType model.HostType) *model.AccountProfile {
	dbPath, err := ResolveStateDbPath(hostType)
	if err != nil || !fileExists(dbPath) {
		return nil
	}

	dbStamp := stampOf(dbPath)
	walStamp := stampOf(dbPath + "-wal")
	if cached, ok := stateDbProfileCache.Load(dbPath); ok {
		entry := cached.(stateDbProfileEntry)
		if entry.db == dbStamp && entry.wal == walStamp {
			return cloneAccountProfile(entry.profile)
		}
	}

	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	profile, err := NewSQLiteStateDbInjector().ReadProfile(ctx, dbPath)
	if err != nil || profile == nil || !model.IsValidAccountEmail(profile.Email) {
		// 读失败不写缓存，避免一次瞬时失败被固化。
		return nil
	}
	profile.Email = strings.TrimSpace(profile.Email)
	stateDbProfileCache.Store(dbPath, stateDbProfileEntry{
		db:      dbStamp,
		wal:     walStamp,
		profile: cloneAccountProfile(profile),
	})
	return profile
}

// readAppCliCredentialProfile 读取 App/CLI 共享凭据中的静态账号配置。
func readAppCliCredentialProfile() *model.AccountProfile {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	for _, path := range appCliCredentialFiles(home) {
		if profile := readAppCliCredentialProfileFromPath(path); profile != nil {
			return profile
		}
	}
	return nil
}

// readAppCliCredentialProfileFromPath 读取指定共享凭据文件（测试与自定义数据目录使用）。
// 文件未变化时直接返回缓存结果，避免 5s 同步反复读取与解析 JSON。
func readAppCliCredentialProfileFromPath(path string) *model.AccountProfile {
	stamp := stampOf(path)
	if cached, ok := appCliCredentialCache.Load(path); ok {
		entry := cached.(appCliCredentialEntry)
		if entry.stamp == stamp {
			return cloneAccountProfile(entry.profile)
		}
	}

	profile := parseAppCliCredentialProfile(path)
	if profile != nil {
		appCliCredentialCache.Store(path, appCliCredentialEntry{
			stamp:   stamp,
			profile: cloneAccountProfile(profile),
		})
	}
	return profile
}

func parseAppCliCredentialProfile(path string) *model.AccountProfile {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var root map[string]any
	if json.Unmarshal(raw, &root) != nil {
		return nil
	}
	tokenObj, _ := root["token"].(map[string]any)
	email := stringField(root, "email", "user_email", "antigravity_cockpit_active_email")
	if email == "" && tokenObj != nil {
		email = stringField(tokenObj, "email", "user_email")
	}
	accessToken := stringField(root, "access_token")
	if accessToken == "" && tokenObj != nil {
		accessToken = stringField(tokenObj, "access_token")
	}
	idToken := stringField(root, "id_token")
	if idToken == "" && tokenObj != nil {
		idToken = stringField(tokenObj, "id_token")
	}
	if !model.IsValidAccountEmail(email) {
		if profile := profileFromCredentialToken(accessToken); profile != nil {
			email = profile.Email
		} else if profile := profileFromCredentialToken(idToken); profile != nil {
			email = profile.Email
		} else {
			return nil
		}
	}
	name := stringField(root, "name")
	if name == "" && tokenObj != nil {
		name = stringField(tokenObj, "name")
	}
	if name == "" {
		if profile := profileFromCredentialToken(idToken); profile != nil {
			name = profile.Name
		}
	}
	if name == "" {
		name = hostDisplayName(email)
	}
	tier := model.TierPro
	if rawTier, ok := root["tier"].(string); ok {
		tier = normalizeAccountTier(rawTier, model.TierPro)
	}
	return &model.AccountProfile{Email: email, Name: name, Tier: tier}
}

// importHostProfile 将宿主账号资料导入 Studio 账号池。
func (s *HostAccountSyncService) importHostProfile(profile model.AccountProfile, isActive bool) {
	email := strings.TrimSpace(profile.Email)
	if !model.IsValidAccountEmail(email) {
		return
	}
	if strings.TrimSpace(profile.Name) == "" {
		profile.Name = hostDisplayName(email)
	}
	if profile.Tier == "" {
		profile.Tier = model.TierPro
	}
	s.importHostAccount(email, profile.Name, profile.AvatarURL, profile.Tier, isActive)
}

// importHostAccount 将宿主登录账号导入 Studio 账号池。
// 已存在时补齐缺失凭据；资料字段由 SaveAccount 的认证导入合并规则统一处理。
func (s *HostAccountSyncService) importHostAccount(
	email string,
	name string,
	avatarURL string,
	tier model.AccountTier,
	isActive bool,
) {
	email = strings.TrimSpace(email)
	if !model.IsValidAccountEmail(email) {
		return
	}

	accounts := s.accountStore.GetAccounts()
	var existing *model.AccountInfo
	for i := range accounts {
		if strings.EqualFold(strings.TrimSpace(accounts[i].Profile.Email), email) {
			existing = &accounts[i]
			break
		}
	}

	refreshToken := ""
	if existing != nil {
		refreshToken = strings.TrimSpace(existing.Tokens.RefreshToken)
	}
	if refreshToken == "" {
		refreshToken = findAvailableRefreshToken(email)
	}

	accessToken := ""
	expiryTimestamp := time.Now().Unix() + 3600
	if existing != nil {
		existingAccess := strings.TrimSpace(existing.Tokens.AccessToken)
		if existingAccess != "" && !strings.HasPrefix(existingAccess, "host:") {
			accessToken = existing.Tokens.AccessToken
			expiryTimestamp = existing.Tokens.ExpiryTimestamp
		}
	}
	if refreshToken == "" {
		if ideTokens := findStateDbOAuthTokens(email); ideTokens != nil {
			if strings.TrimSpace(ideTokens.RefreshToken) != "" {
				refreshToken = strings.TrimSpace(ideTokens.RefreshToken)
			}
			if accessToken == "" && strings.TrimSpace(ideTokens.AccessToken) != "" {
				accessToken = strings.TrimSpace(ideTokens.AccessToken)
				expiryTimestamp = ideTokens.ExpiryTimestamp
			}
		}
	}
	if refreshToken == "" {
		accessToken = "host:" + auth.NewAccountID(email)
	} else if accessToken == "" {
		expiryTimestamp = 0
	}

	needsQuotaRefresh := existing == nil || (strings.TrimSpace(existing.Tokens.RefreshToken) == "" && refreshToken != "")

	incoming := model.AccountInfo{
		ID:      auth.NewAccountID(email),
		Profile: model.AccountProfile{Email: email, Name: name, AvatarURL: avatarURL, Tier: tier},
		Tokens: model.OAuthTokens{
			AccessToken:     accessToken,
			RefreshToken:    refreshToken,
			ExpiryTimestamp: expiryTimestamp,
			TokenType:       "Bearer",
		},
		// 宿主观察不能覆盖用户主动选择的 Studio 主账号。
		IsActive: existing != nil && existing.IsActive,
		Status:   model.AccountStatusActive,
	}
	if err := s.accountStore.ImportAuthenticatedAccount(incoming); err == nil && needsQuotaRefresh && refreshToken != "" && s.onQuotaRefresh != nil {
		stored, lookupErr := s.accountStore.GetAccount(context.Background(), email)
		id := incoming.ID
		if lookupErr == nil {
			id = stored.ID
		}
		go s.onQuotaRefresh(id)
	}
}

// hostDisplayName 宿主未提供姓名时用邮箱前缀兜底。
func hostDisplayName(email string) string {
	if idx := strings.Index(email, "@"); idx > 0 {
		return email[:idx]
	}
	return email
}

// findAvailableRefreshToken 在 App/CLI 共享凭据文件中查找指定邮箱的 refresh_token。
// 对齐 Kotlin HostAccountDetector.findAvailableRefreshToken。
func findAvailableRefreshToken(email string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	target := strings.ToLower(strings.TrimSpace(email))
	dataDir := strings.TrimSpace(os.Getenv("ANTIGRAVITY_DATA_DIR"))
	if dataDir == "" {
		dataDir = strings.TrimSpace(os.Getenv("GEMINI_DATA_DIR"))
	}

	for _, path := range appCliCredentialFiles(home) {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var root map[string]any
		if err := json.Unmarshal(raw, &root); err != nil {
			continue
		}
		fileEmail := stringField(root, "email", "user_email", "antigravity_cockpit_active_email")
		tokenObj, _ := root["token"].(map[string]any)
		refresh := stringField(root, "refresh_token")
		if refresh == "" && tokenObj != nil {
			refresh = stringField(tokenObj, "refresh_token")
		}
		if refresh == "" {
			continue
		}
		if strings.EqualFold(fileEmail, target) {
			return refresh
		}
		if fileEmail == "" {
			if profile := profileFromCredentialToken(stringField(root, "access_token")); profile != nil &&
				strings.EqualFold(profile.Email, target) {
				return refresh
			}
			if tokenObj != nil {
				if profile := profileFromCredentialToken(stringField(tokenObj, "access_token")); profile != nil &&
					strings.EqualFold(profile.Email, target) {
					return refresh
				}
			}
		}
		// 凭据文件可能内嵌多账号文本，交给解析器识别
		for _, entry := range auth.Parse(refresh) {
			if strings.EqualFold(entry.Email, target) {
				return refresh
			}
		}
	}

	// 回退到 App/CLI 的 jetski 独立凭据
	jetski := filepath.Join(home, ".gemini", "jetski-standalone-oauth-token")
	if dataDir != "" {
		jetski = filepath.Join(dataDir, "jetski-standalone-oauth-token")
	}
	if raw, err := os.ReadFile(jetski); err == nil {
		var root map[string]any
		if json.Unmarshal(raw, &root) == nil {
			fileEmail := stringField(root, "email", "user_email")
			tokenObj, _ := root["token"].(map[string]any)
			refresh := stringField(root, "refresh_token")
			if refresh == "" && tokenObj != nil {
				refresh = stringField(tokenObj, "refresh_token")
			}
			if refresh != "" && fileEmail != "" && strings.EqualFold(fileEmail, target) {
				return refresh
			}
		}
	}
	return ""
}

// profileFromCredentialToken 从 JWT access/id token 中解析邮箱，用于缺少显式 email 的凭据文件。
func profileFromCredentialToken(token string) *model.AccountProfile {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return nil
	}
	payload := parts[1]
	switch len(payload) % 4 {
	case 2:
		payload += "=="
	case 3:
		payload += "="
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(payload, "="))
	if err != nil {
		return nil
	}
	var claims map[string]any
	if json.Unmarshal(decoded, &claims) != nil {
		return nil
	}
	email, _ := claims["email"].(string)
	if !model.IsValidAccountEmail(email) {
		return nil
	}
	name, _ := claims["name"].(string)
	return &model.AccountProfile{Email: strings.TrimSpace(email), Name: strings.TrimSpace(name)}
}

// stringField 按顺序取第一个非空字符串字段。
func stringField(obj map[string]any, keys ...string) string {
	for _, key := range keys {
		if v, ok := obj[key].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// findStateDbOAuthTokens 尝试从 IDE state.vscdb 中提取指定邮箱的有效 OAuth Tokens。
func findStateDbOAuthTokens(email string) *model.OAuthTokens {
	dbPath, err := ResolveStateDbPath(model.HostTypeIDE)
	if err != nil || !fileExists(dbPath) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	injector := NewSQLiteStateDbInjector()
	profile, err := injector.ReadProfile(ctx, dbPath)
	if err != nil || profile == nil || !strings.EqualFold(strings.TrimSpace(profile.Email), strings.TrimSpace(email)) {
		return nil
	}
	tokens, err := injector.ReadOAuthTokens(ctx, dbPath)
	if err != nil || tokens == nil {
		return nil
	}
	return tokens
}
