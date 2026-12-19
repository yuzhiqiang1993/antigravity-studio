package account

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// 宿主活跃态防抖宽限期。
const hostActiveGracePeriod = 60 * time.Second

type hostAccountActivity struct {
	email string
	at    time.Time
}

// HostAccountSyncService 宿主账号同步与活跃态感知。
//
//   - 周期探测 IDE / App / CLI 的真实登录账号；
//   - 活跃态带 60s 宽限期，避免系统命令或网络抖动导致 UI 掉标闪烁；
//   - 自动把宿主已登录账号导入 Studio 账号池（含 refresh_token 补齐）；
//   - 切号事务通过 BeginSwitch / EndSwitch 暂停同步，PrepareForSwitch 仅失效旧证据。
type HostAccountSyncService struct {
	credentials     *SystemCredentials
	mu              sync.Mutex
	persistMu       sync.Mutex
	syncMu          host.ContextMutex
	syncBlockedErr  error // 由 mu 保护；Start/Stop 和 BeginSwitch 均不能解除。
	switching       bool  // 由 mu 保护；切号事务进行中阻止在途流量回写旧账号。
	accountStore    *store.AccountStore
	hostManager     *host.HostManager
	onQuotaRefresh  func(accountID string)
	onActiveChanged func(ideEmail, appCliEmail string)

	ideActiveEmail          string
	ideActiveAt             time.Time
	appCliActiveEmail       string
	appCliActiveAt          time.Time
	activeByHost            map[model.HostType]hostAccountActivity
	observedByHost          map[model.HostType]hostAccountActivity
	persistedObservedByHost map[model.HostType]hostAccountActivity
	observedStatePath       string
	generation              int64

	running bool
	cancel  context.CancelFunc
	done    chan struct{}
}

// NewHostAccountSyncService 创建宿主账号同步服务。
func NewHostAccountSyncService(
	credentials *SystemCredentials,
	accountStore *store.AccountStore,
	hostManager *host.HostManager,
	onQuotaRefresh func(accountID string),
	onActiveChanged ...func(ideEmail, appCliEmail string),
) *HostAccountSyncService {
	service := &HostAccountSyncService{
		credentials:    credentials,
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
		host.LogProbeError("sync host accounts", s.SyncContext(ctx))
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				host.LogProbeError("sync host accounts", s.SyncContext(ctx))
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
// 成功后必须调用 EndSwitch 或 EndSwitchCommitted；需同步切号结果时，应先结束切号事务再 SyncContext。
func (s *HostAccountSyncService) BeginSwitch(ctx context.Context, appCli, ide bool) error {
	if err := s.lockSync(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	s.switching = true
	s.mu.Unlock()
	s.PrepareForSwitch(appCli, ide)
	return nil
}

// EndSwitch 释放切号互斥并丢弃事务期间缓存的探测结果。
// 回滚不完整后持续拒绝同步，只有后续切号成功才解除；无参数兼容旧的成功调用。
func (s *HostAccountSyncService) EndSwitch(switchErrors ...error) {
	s.EndSwitchCommitted(errors.Join(switchErrors...) == nil, switchErrors...)
}

// EndSwitchCommitted 按主账号是否真实提交与切号错误结算同步阻塞状态。
func (s *HostAccountSyncService) EndSwitchCommitted(committed bool, switchErrors ...error) {
	defer s.syncMu.Unlock()
	switchErr := errors.Join(switchErrors...)
	s.mu.Lock()
	s.switching = false
	if errors.Is(switchErr, ErrSwitchRollbackIncomplete) {
		s.syncBlockedErr = switchErr
	} else if committed && switchErr == nil {
		s.syncBlockedErr = nil
	}
	s.mu.Unlock()
	s.hostManager.ClearLanguageServerPortCache()
	if s.hostManager != nil {
		s.hostManager.InvalidateDetectCache()
	}
}

func (s *HostAccountSyncService) lockSync(ctx context.Context) error {
	return s.syncMu.LockContext(ctx)
}

// PrepareForSwitch 在切号前失效旧探测证据。
// 仅保留旧 API 语义，不阻止新同步；完整切号事务应使用 BeginSwitch / EndSwitch。
func (s *HostAccountSyncService) PrepareForSwitch(appCli, ide bool) {
	if !appCli && !ide {
		return
	}
	s.mu.Lock()
	s.generation++
	s.hostManager.ClearLanguageServerPortCache()
	shouldPersist := false
	if appCli {
		s.appCliActiveEmail = ""
		s.appCliActiveAt = time.Time{}
		for _, hostType := range []model.HostType{model.HostTypeApp, model.HostTypeCLI, model.HostTypeVSCode} {
			delete(s.activeByHost, hostType)
			delete(s.observedByHost, hostType)
		}
		shouldPersist = s.clearPersistedObservedLocked(model.HostTypeApp, model.HostTypeCLI, model.HostTypeVSCode) || shouldPersist
	}
	if ide {
		s.ideActiveEmail = ""
		s.ideActiveAt = time.Time{}
		delete(s.observedByHost, model.HostTypeIDE)
		shouldPersist = s.clearPersistedObservedLocked(model.HostTypeIDE) || shouldPersist
	}
	s.mu.Unlock()
	if shouldPersist {
		s.persistObservedState()
	}
}

func normalizeObservedHostType(hostType model.HostType) model.HostType {
	if hostType == model.HostTypeExtension {
		return model.HostTypeVSCode
	}
	switch hostType {
	case model.HostTypeApp, model.HostTypeIDE, model.HostTypeCLI, model.HostTypeVSCode:
		return hostType
	default:
		return ""
	}
}

func (s *HostAccountSyncService) canonicalObservedHost(hostType model.HostType) (model.HostType, bool) {
	if s == nil {
		return "", false
	}
	hostType = normalizeObservedHostType(hostType)
	if hostType == "" {
		return "", false
	}
	return hostType, true
}

// ObservedHostEmail 返回由网关真实流量或切号事务观测到的宿主运行态邮箱。
func (s *HostAccountSyncService) ObservedHostEmail(hostType model.HostType) string {
	hostType, ok := s.canonicalObservedHost(hostType)
	if !ok {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.observedByHost[hostType].email
}

// RecordObservedHostEmail 记录本地网关或切号事务确认的宿主当前登录账号，
// 供无命令行 CSRF 令牌的新版宿主（如 Antigravity 2.34+）即时更新「当前登录」标记与默认目录账号。
func (s *HostAccountSyncService) RecordObservedHostEmail(hostType model.HostType, email string) {
	hostType, ok := s.canonicalObservedHost(hostType)
	email = strings.TrimSpace(email)
	if !ok || !model.IsValidAccountEmail(email) {
		return
	}
	now := time.Now()
	s.mu.Lock()
	if s.syncBlockedErr != nil || s.switching {
		s.mu.Unlock()
		return
	}
	if s.observedByHost == nil {
		s.observedByHost = make(map[model.HostType]hostAccountActivity)
	}
	if s.activeByHost == nil {
		s.activeByHost = make(map[model.HostType]hostAccountActivity)
	}
	prevObserved := s.observedByHost[hostType].email
	prevActive := s.activeByHost[hostType]
	prevIDE, prevAppCli := s.ideActiveEmail, s.appCliActiveEmail
	s.observedByHost[hostType] = hostAccountActivity{email: email, at: now}
	shouldPersist := s.recordPersistedObservedLocked(hostType, email, now)

	activeChanged := !strings.EqualFold(prevObserved, email)
	if hostType == model.HostTypeIDE {
		activeChanged = activeChanged || !strings.EqualFold(prevIDE, email) || now.Sub(s.ideActiveAt) > hostActiveGracePeriod
		s.ideActiveEmail = email
		s.ideActiveAt = now
	} else {
		activeChanged = activeChanged || !strings.EqualFold(prevActive.email, email) || now.Sub(prevActive.at) > hostActiveGracePeriod
		s.activeByHost[hostType] = hostAccountActivity{email: email, at: now}
		if hostType == model.HostTypeApp || (hostType == model.HostTypeCLI && s.activeByHost[model.HostTypeApp].email == "") {
			activeChanged = activeChanged || !strings.EqualFold(prevAppCli, email) || now.Sub(s.appCliActiveAt) > hostActiveGracePeriod
			s.appCliActiveEmail = email
			s.appCliActiveAt = now
		}
	}
	nextIDE, nextAppCli := s.ideActiveEmail, s.appCliActiveEmail
	onChanged := s.onActiveChanged
	hostManager := s.hostManager
	s.mu.Unlock()

	if shouldPersist {
		s.persistObservedState()
	}
	if activeChanged {
		if hostManager != nil {
			hostManager.InvalidateDetectCache()
		}
		if onChanged != nil {
			onChanged(nextIDE, nextAppCli)
		}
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
	host.LogProbeError("sync host accounts", s.SyncContext(context.Background()))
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

	s.mu.Lock()
	blockedErr := s.syncBlockedErr
	generation := s.generation
	s.mu.Unlock()
	if blockedErr != nil {
		return fmt.Errorf("宿主账号同步已暂停，须成功完成后续切号后恢复: %w", blockedErr)
	}
	if s.accountStore == nil {
		return nil
	}

	var hosts []model.HostDetailedStatus
	var detectErr error
	if s.hostManager != nil {
		hosts, detectErr = s.hostManager.DetectAllContext(ctx, 0)
		if detectErr != nil && !host.IsOnlyHostAccountProbeError(detectErr) {
			return fmt.Errorf("sync host accounts: %w", detectErr)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	hosts = s.reconcileObservedHosts(hosts)

	ideEvidence := s.credentials.detectIdeEvidence(ctx, hosts)
	appCliEvidence := s.credentials.detectAppCliEvidence(hosts)
	runtimeEmails := runtimeAccountEmails(hosts)
	if err := ctx.Err(); err != nil {
		return err
	}

	nextIDE, nextAppCli, activeChanged, validGen := s.applySyncedActiveState(generation, ideEvidence, appCliEvidence, runtimeEmails)
	if !validGen {
		return nil
	}
	s.importSyncedHostProfiles(ideEvidence, appCliEvidence, runtimeEmails)
	if activeChanged && s.onActiveChanged != nil {
		s.onActiveChanged(nextIDE, nextAppCli)
	}
	if detectErr != nil && !allRunningHostsHaveActiveEmail(hosts) {
		return fmt.Errorf("sync host accounts: %w", detectErr)
	}
	return nil
}

func (s *HostAccountSyncService) applySyncedActiveState(
	generation int64,
	ideEvidence HostAccountEvidence,
	appCliEvidence HostAccountEvidence,
	runtimeEmails map[model.HostType]string,
) (nextIDE, nextAppCli string, activeChanged, validGen bool) {
	now := time.Now()
	s.mu.Lock()
	if generation != s.generation {
		s.mu.Unlock()
		return "", "", false, false
	}
	wasIDEWithinGrace := s.ideActiveEmail != "" &&
		(s.ideActiveAt.IsZero() || now.Sub(s.ideActiveAt) <= hostActiveGracePeriod)
	wasAppCliWithinGrace := s.appCliActiveEmail != "" &&
		(s.appCliActiveAt.IsZero() || now.Sub(s.appCliActiveAt) <= hostActiveGracePeriod)
	previousIDE, previousAppCli := s.ideActiveEmail, s.appCliActiveEmail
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
	nextIDE, nextAppCli = s.ideActiveEmail, s.appCliActiveEmail
	s.mu.Unlock()
	activeChanged = activeChanged || previousIDE != nextIDE || previousAppCli != nextAppCli ||
		(!wasIDEWithinGrace && ideEvidence.RuntimeProfile != nil) ||
		(!wasAppCliWithinGrace && appCliEvidence.RuntimeProfile != nil)
	return nextIDE, nextAppCli, activeChanged, true
}

func (s *HostAccountSyncService) importSyncedHostProfiles(
	ideEvidence HostAccountEvidence,
	appCliEvidence HostAccountEvidence,
	runtimeEmails map[model.HostType]string,
) {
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
}

// reconcileObservedHosts 根据进程扫描结果清理已退出宿主的观测态，并在运行中宿主无 LS 邮箱时补全已观测邮箱。
func (s *HostAccountSyncService) reconcileObservedHosts(hosts []model.HostDetailedStatus) []model.HostDetailedStatus {
	if len(hosts) == 0 {
		return hosts
	}
	running := make(map[model.HostType]bool, len(hosts))
	for _, h := range hosts {
		ht := normalizeObservedHostType(h.Type)
		if ht != "" && h.IsRunning {
			running[ht] = true
		}
	}
	s.mu.Lock()
	for ht := range s.observedByHost {
		if !running[ht] {
			delete(s.observedByHost, ht)
		}
	}
	s.mu.Unlock()

	enriched := append([]model.HostDetailedStatus(nil), hosts...)
	for i := range enriched {
		h := &enriched[i]
		if !h.IsRunning {
			continue
		}
		ht := normalizeObservedHostType(h.Type)
		if ht == "" {
			continue
		}
		if h.ActiveEmail != nil && model.IsValidAccountEmail(*h.ActiveEmail) {
			continue
		}
		if email := s.FallbackRunningHostEmail(ht); model.IsValidAccountEmail(email) {
			emailCopy := email
			h.ActiveEmail = &emailCopy
		}
	}
	return enriched
}

func allRunningHostsHaveActiveEmail(hosts []model.HostDetailedStatus) bool {
	for _, h := range hosts {
		if h.IsRunning && (h.ActiveEmail == nil || !model.IsValidAccountEmail(*h.ActiveEmail)) {
			return false
		}
	}
	return true
}

func runtimeAccountEmails(hosts []model.HostDetailedStatus) map[model.HostType]string {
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
	return runtimeEmails
}
