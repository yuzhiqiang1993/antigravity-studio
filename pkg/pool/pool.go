package pool

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// ErrRoutingDenied distinguishes a rejected managed account from absent managed accounts.
var ErrRoutingDenied = errors.New("managed account routing denied")

// Option 账号池构造函数可选配置项
type Option func(*AccountPool)

func WithConfigStore(cs *store.ConfigStore) Option {
	return func(p *AccountPool) {
		p.configStore = cs
	}
}

func WithQuotaStore(qs store.QuotaStore) Option {
	return func(p *AccountPool) {
		p.quotaStore = qs
	}
}

func WithStrategy(strategy model.AccountSelectionStrategy) Option {
	return func(p *AccountPool) {
		p.currentStrategy = strategy
	}
}

// WithSelector 注册或替换一个策略实现。
func WithSelector(selector AccountSelector) Option {
	return func(p *AccountPool) {
		p.selectors.Register(selector)
	}
}

// WithParentSessionResolver 注入宿主层父会话解析器；默认只识别 parent::child。
func WithParentSessionResolver(resolve func(string) string) Option {
	return func(p *AccountPool) {
		if resolve == nil {
			return
		}
		p.parentSessionResolver = func(sessionID string) string {
			if parentID := strings.TrimSpace(resolve(sessionID)); parentID != "" {
				return parentID
			}
			return defaultParentSessionResolver(sessionID)
		}
	}
}

// WithActiveHostIDsProvider 注入「其它宿主当前登录账号」的账号 ID 提供者。
//
// 仅用于 GetRankedBackupCandidates / GetTopRelayBackupAccounts 这类预览接口：
// 真实选号已由代理在 AccountDecisionContext.ActiveHostIDs 逐请求传入。预览若不排除
// 这些账号，会把实际不会被选中的账号显示成「可用备用」，与请求结果不一致。
func WithActiveHostIDsProvider(provider func() []string) Option {
	return func(p *AccountPool) {
		if provider == nil {
			return
		}
		p.activeHostIDsProvider = provider
	}
}

// AccountPool 账号池调度引擎统一外观门面类
type AccountPool struct {
	// selectorMu serializes in-memory selection/binding commits with strategy resets.
	// Store reads and host parent-session I/O must finish before taking it.
	selectorMu            sync.Mutex
	mu                    sync.RWMutex
	accountStore          *store.AccountStore
	configStore           *store.ConfigStore
	quotaStore            store.QuotaStore
	cooldownTracker       *CooldownTracker
	circuitBreaker        *AccountCircuitBreaker
	telemetryTracker      *AccountTelemetryTracker
	selectors             *selectorRegistry
	parentSessionResolver func(string) string
	// activeHostIDsProvider 仅供预览接口排除其它宿主登录账号；真实选号使用 dCtx.ActiveHostIDs。
	activeHostIDsProvider func() []string
	currentStrategy       model.AccountSelectionStrategy
	bindingStrategy       model.AccountSelectionStrategy
}

// NewAccountPool 创建并初始化统一账号池实例
func NewAccountPool(accountStore *store.AccountStore, opts ...Option) *AccountPool {
	telemetry := NewAccountTelemetryTracker()
	sticky := NewStickySessionAccountSelector()
	failover := NewFailoverRelayAccountSelector()
	resetFirst := NewResetFirstAccountSelector()
	swrr := NewSWRRAccountSelector(telemetry, sticky)

	p := &AccountPool{
		accountStore:          accountStore,
		cooldownTracker:       NewCooldownTracker(),
		circuitBreaker:        NewAccountCircuitBreaker(),
		telemetryTracker:      telemetry,
		selectors:             newSelectorRegistry(model.StrategyFailoverRelay, failover, resetFirst, sticky, swrr),
		parentSessionResolver: defaultParentSessionResolver,
		currentStrategy:       model.StrategyFailoverRelay,
	}

	p.cooldownTracker.SetCircuitBreaker(p.circuitBreaker)

	for _, opt := range opts {
		if opt != nil {
			opt(p)
		}
	}

	// Host parent lookup is performed by the pool before selectorMu, not inside a selector commit.
	registeredSticky := p.stickySelector()
	if registeredSWRR, ok := p.selectors.Get(model.StrategyRoundRobin).(*SWRRAccountSelector); ok {
		registeredSWRR.SetStickySelector(registeredSticky)
	}
	p.bindingStrategy = p.currentStrategy

	return p
}

// SetActiveHostIDsProvider 后置注入活跃宿主账号来源。
// 组合根先构造账号池、后构造宿主同步服务，因此预览用的提供者需要可延迟绑定。
func (p *AccountPool) SetActiveHostIDsProvider(provider func() []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.activeHostIDsProvider = provider
}

// SetConfigStore 动态注入全局偏好存储
func (p *AccountPool) SetConfigStore(cs *store.ConfigStore) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.configStore = cs
}

// SetQuotaStore 动态注入配额存储
func (p *AccountPool) SetQuotaStore(qs store.QuotaStore) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.quotaStore = qs
}

// SetStrategy 只应用运行时策略，不负责持久化。
// 有配置存储时，在应用锁内读取最新提交值，避免延迟的旧调用覆盖较新的策略。
func (p *AccountPool) SetStrategy(strategy model.AccountSelectionStrategy) {
	p.selectorMu.Lock()
	p.mu.Lock()
	if p.configStore != nil {
		strategy = p.configStore.GetRelayConfig().Strategy
	}
	changed := p.currentStrategy != strategy || p.bindingStrategy != strategy
	p.currentStrategy = strategy
	p.bindingStrategy = strategy
	p.mu.Unlock()

	if changed {
		p.selectors.ClearAll()
	}
	p.selectorMu.Unlock()
	if changed {
		// This reads stores and reacquires selectorMu; never call it while holding the commit lock.
		p.CheckAndRestoreHostRelay()
	}
}

// syncBindingStrategy 在每次选号前同步当前生效策略；
// 若策略与上次绑定时不同（例如配置文件被外部修改），清空旧策略的绑定。调用方须持有 selectorMu。
func (p *AccountPool) syncBindingStrategy(strategy model.AccountSelectionStrategy) {
	p.mu.Lock()
	// A request may observe a committed config before its delayed SetStrategy callback.
	// Publish both runtime views together so that callback cannot clear the new bindings again.
	p.currentStrategy = strategy
	if p.bindingStrategy == strategy {
		p.mu.Unlock()
		return
	}
	p.bindingStrategy = strategy
	p.mu.Unlock()

	p.selectors.ClearAll()
}

// GetStrategy 获取当前生效的账号调度策略
func (p *AccountPool) GetStrategy() model.AccountSelectionStrategy {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.currentStrategy
}

// GetCircuitBreaker 获取断路器组件
func (p *AccountPool) GetCircuitBreaker() *AccountCircuitBreaker {
	return p.circuitBreaker
}

// GetTelemetry 获取遥测追踪组件
func (p *AccountPool) GetTelemetry() *AccountTelemetryTracker {
	return p.telemetryTracker
}

// GetCooldownTracker 获取冷却追踪组件
func (p *AccountPool) GetCooldownTracker() *CooldownTracker {
	return p.cooldownTracker
}

// GetRankedBackupCandidates 返回指定模型族的备用候选预览，不改变当前服务账号与策略绑定。
// 对齐 CMP AccountPoolManager.getRankedBackupCandidates。
//
// 预览必须与真实选号口径一致：注入 activeHostIDsProvider 后，这里同样排除其它宿主
// 正在登录的账号（Reset First 例外由 rankedBackupCandidates 的调用方策略决定）。
func (p *AccountPool) GetRankedBackupCandidates(hostAccountID, modelID string) []model.AccountInfo {
	p.mu.RLock()
	accountStore := p.accountStore
	provider := p.activeHostIDsProvider
	p.mu.RUnlock()
	if accountStore == nil {
		return []model.AccountInfo{}
	}

	accounts := accountStore.GetAccounts()
	if len(accounts) == 0 {
		return []model.AccountInfo{}
	}
	cfg := p.getRelayConfigForAccounts(accounts)
	if !cfg.Enabled {
		return []model.AccountInfo{}
	}
	var activeHostIDs []string
	if provider != nil {
		activeHostIDs = provider()
	}
	quotas := p.getQuotas()
	return p.rankedBackupCandidates(hostAccountID, modelID, activeHostIDs, accounts, quotas, cfg)
}

func (p *AccountPool) rankedBackupCandidates(hostAccountID, modelID string, activeHostIDs []string, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, cfg model.AccountPoolRelayConfig) []model.AccountInfo {
	routingID, valid := routingModelID(accounts, quotas, modelID)
	if !valid {
		return nil
	}
	family := ResolveModelFamily(routingID)
	quotaFamily := ResolveQuotaFamily(routingID)
	minPercent := effectiveCandidateMinPercent(cfg.CandidateMinPercent)

	effectiveHost := ResolveHostAccount(accounts, model.AccountDecisionContext{
		HostAccountID: hostAccountID,
		ModelID:       modelID,
	})
	if effectiveHost == nil {
		effectiveHost = InferHostAccount(accounts)
	}

	excluded := make(map[string]bool, len(accounts))
	if effectiveHost != nil {
		excluded[effectiveHost.ID] = true
	}
	for _, accountID := range cfg.ExcludedAccountIDs {
		excluded[accountID] = true
	}
	// 其它宿主正在登录的账号不会被真实选号当作备用；预览也必须排除，
	// 否则界面会显示一个实际用不上的候选。当前主号自身不在排除之列。
	for _, accountID := range activeHostIDs {
		if effectiveHost == nil || accountID != effectiveHost.ID {
			excluded[accountID] = true
		}
	}
	eligible := make([]model.AccountInfo, 0, len(accounts))
	for _, account := range accounts {
		if excluded[account.ID] || !HasUsableCredential(account) {
			continue
		}
		snapshot, ok := quotas[account.ID]
		if !ok {
			continue
		}
		if snapshot.IsForbidden || snapshot.IsError || CredentialExpired(account, &snapshot) {
			continue
		}
		if !passScopedRouting(account, &snapshot, modelID, p.cooldownTracker, p.circuitBreaker) {
			continue
		}
		if !passStage1ProviderMatch(account, &snapshot, routingID) || !passModelSupport(&snapshot, modelID) {
			continue
		}
		if quotaFamily == model.QuotaGroupGeminiArgon && !passStage2Credential(account, &snapshot) {
			continue
		}
		if quotaFamily != model.QuotaGroupGeminiArgon && family == "gemini" && account.GeminiStatus == model.ProviderStatusRestricted {
			continue
		}
		if !IsEligibleForWeeklyResetSelection(&snapshot, quotaFamily, minPercent, time.Now().Unix()) {
			continue
		}
		eligible = append(eligible, account)
	}

	return SortAccountsByResetPriority(eligible, quotas, quotaFamily)
}

// accountIDs 提取账号池的全量会员 ID，供 selector 区分「账号已移除」与「无本模型权限」。
// 只取 ID，避免把整份账号快照复制进每次选号上下文。
func accountIDs(accounts []model.AccountInfo) []string {
	ids := make([]string, 0, len(accounts))
	for i := range accounts {
		ids = append(ids, accounts[i].ID)
	}
	return ids
}

func (p *AccountPool) stickySelector() *StickySessionAccountSelector {
	selector, _ := p.selectors.Get(model.StrategyStickySession).(*StickySessionAccountSelector)
	return selector
}

// GetStickySelector 获取粘性会话选择器组件
func (p *AccountPool) GetStickySelector() *StickySessionAccountSelector {
	return p.stickySelector()
}

// MarkCooldown 遇到 429 限流或网络异常时，将账号置入冷却队列（支持模型族隔离）
func (p *AccountPool) MarkCooldown(accountID string, duration time.Duration, family ...string) {
	p.selectorMu.Lock()
	defer p.selectorMu.Unlock()
	p.cooldownTracker.MarkCooldown(accountID, duration, family...)
	if duration > 0 {
		if bindings, ok := p.selectors.Get(model.StrategyStickySession).(selectorSessionBindings); ok {
			if len(family) > 0 && family[0] != "" {
				if scoped, ok := bindings.(interface{ InvalidateAccountFamily(string, string) }); ok {
					scoped.InvalidateAccountFamily(accountID, family[0])
				}
			} else {
				bindings.InvalidateAccount(accountID)
			}
		}
	}
}

// ClearCooldown 清除指定账号的冷却状态并重置断路器
func (p *AccountPool) ClearCooldown(accountID string) {
	p.cooldownTracker.ClearCooldown(accountID)
	p.circuitBreaker.Reset(accountID)
}

// GetAccountStatus 获取全部账号的当前状态
func (p *AccountPool) GetAccountStatus() []model.AccountInfo {
	if p.accountStore == nil {
		return []model.AccountInfo{}
	}
	return p.accountStore.GetAccounts()
}

// ReportRelayResult is the compatibility entry point. Upstream integrations should
// retain BeginRelayAttempt before I/O and complete that attempt instead.
func (p *AccountPool) ReportRelayResult(accountID string, result *model.RelayResult, modelOrFamily ...string) {
	if result == nil || accountID == "" {
		return
	}
	modelID := result.ModelID
	if modelID == "" {
		modelID = result.ModelName
	}
	if modelID == "" && len(modelOrFamily) > 0 {
		modelID = modelOrFamily[0]
	}
	if modelID == "" && strings.Contains(strings.ToLower(result.Error), "claude") {
		modelID = "claude"
	}
	p.BeginRelayAttempt(accountID, modelID).Complete(result)
}

// healthyCooldownFloorFraction smartCooldown 判定“配额整体健康”的真实余额下限。
// 固定为 5%，不随可配置的 CandidateMinPercent 变化：冷却时长是失败反馈参数，
// 不是准入门槛，二者口径分开才不会因用户调整候选阈值而改变退避行为。
const healthyCooldownFloorFraction = 0.05

// smartCooldown 根据实际额度余额计算冷却：
//  1. 若目标族存在已耗尽且带重置时间的配额桶，冷却延长至“重置时间 + 5 秒”（最少 10 秒）；
//  2. 若配额整体健康（真实余量 > healthyCooldownFloorFraction），冷却缩短至最多 15 秒；
//  3. 否则使用静态配置值。
//
// 判据一律使用真实 RemainingFraction 与 IsExhausted，不参考展示取整的 Percentage。
// The nonzero deadline freezes reset-based cooldowns before I/O; request duration must not extend them.
func smartCooldown(snap *model.AccountQuotaSnapshot, family string, configured time.Duration) (time.Duration, time.Time) {
	if snap == nil {
		return configured, time.Time{}
	}
	now := time.Now()
	nowSec := now.Unix()

	var buckets []model.ModelQuotaInfo
	if weekly := FamilyWeeklyQuota(snap, family); weekly != nil {
		buckets = append(buckets, *weekly)
	}
	buckets = append(buckets, FamilyFiveHourQuotas(snap, family)...)
	if len(buckets) == 0 {
		return configured, time.Time{}
	}

	var minResetSec int64 = -1
	for _, q := range buckets {
		if q.Disabled || !isFiniteFraction(q.RemainingFraction) || (!q.IsExhausted && q.RemainingFraction > 0) {
			continue
		}
		if sec := ResetSeconds(&q, nowSec); sec != nil && *sec > 0 {
			if minResetSec < 0 || *sec < minResetSec {
				minResetSec = *sec
			}
		}
	}
	if minResetSec > 0 {
		deadline := time.Unix(nowSec+minResetSec+5, 0)
		if minimum := now.Add(10 * time.Second); deadline.Before(minimum) {
			deadline = minimum
		}
		return deadline.Sub(now), deadline
	}

	healthy := true
	for _, q := range buckets {
		if q.Disabled || q.IsExhausted || !isFiniteFraction(q.RemainingFraction) || q.RemainingFraction <= healthyCooldownFloorFraction {
			healthy = false
			break
		}
	}
	if healthy && configured > 15*time.Second {
		return 15 * time.Second, time.Time{}
	}
	return configured, time.Time{}
}

func (p *AccountPool) getRelayConfig() model.AccountPoolRelayConfig {
	p.mu.RLock()
	cs := p.configStore
	currStrat := p.currentStrategy
	p.mu.RUnlock()

	if cs != nil {
		return cs.GetRelayConfig()
	}
	return model.AccountPoolRelayConfig{
		Enabled:                  true,
		Strategy:                 currStrat,
		ExcludedAccountIDs:       []string{},
		CandidateMinPercent:      5,
		RateLimitCooldownSeconds: 60,
	}
}

func (p *AccountPool) getRelayConfigForAccounts(accounts []model.AccountInfo) model.AccountPoolRelayConfig {
	cfg := p.getRelayConfig()
	cfg.ExcludedAccountIDs = model.NormalizeRelayExcludedAccountIDs(cfg.ExcludedAccountIDs, accounts)
	return cfg
}

func (p *AccountPool) getQuotas() map[string]model.AccountQuotaSnapshot {
	p.mu.RLock()
	qs := p.quotaStore
	as := p.accountStore
	p.mu.RUnlock()

	if qs != nil {
		if qMap, err := qs.GetAllSnapshots(context.Background()); err == nil {
			return qMap
		}
	}
	if as != nil {
		return as.GetQuotas()
	}
	return nil
}

// getQuotaSnapshot 读取单个账号的配额快照，供只需一个账号信息的调用点使用。
//
// 与 getQuotas 的复制全表相比，这里避免为了一次尝试复制整份快照映射。
// 配额仓储不可用时退回账号仓储的内存视图，与 getQuotas 的回退路径一致。
func (p *AccountPool) getQuotaSnapshot(accountID string) model.AccountQuotaSnapshot {
	p.mu.RLock()
	qs := p.quotaStore
	as := p.accountStore
	p.mu.RUnlock()

	if qs != nil {
		if snap, err := qs.GetSnapshot(context.Background(), accountID); err == nil && snap != nil {
			return *snap
		}
	}
	if as != nil {
		if snap, ok := as.GetQuotaSnapshot(accountID); ok {
			return snap
		}
	}
	return model.AccountQuotaSnapshot{}
}

func (p *AccountPool) activeSelector(strategy model.AccountSelectionStrategy) AccountSelector {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.selectors.Get(strategy)
}

func (p *AccountPool) setSelectorThreshold(strategy model.AccountSelectionStrategy, threshold int) {
	if selector, ok := p.selectors.Get(strategy).(selectorThresholdSetter); ok {
		selector.SetThresholdPercent(threshold)
	}
}

func (p *AccountPool) resolveParentSessionID(sessionID string) string {
	if p.parentSessionResolver == nil {
		return defaultParentSessionResolver(sessionID)
	}
	return strings.TrimSpace(p.parentSessionResolver(sessionID))
}

// disabledHostAccount checks the switch before any quota/parent lookup and serializes cleanup
// with in-flight selector commits. A disabled request never enters a selection strategy.
func (p *AccountPool) disabledHostAccount(accounts []model.AccountInfo, dCtx model.AccountDecisionContext) (*model.AccountInfo, bool) {
	p.selectorMu.Lock()
	defer p.selectorMu.Unlock()
	if p.getRelayConfig().Enabled {
		return nil, false
	}
	p.selectors.ClearAll()
	return resolveDisabledHost(accounts, dCtx), true
}

func disabledHostDecision(host *model.AccountInfo) (*model.AccountSelectionDecision, error) {
	if host == nil {
		return nil, ErrRoutingDenied
	}
	return &model.AccountSelectionDecision{
		SelectedAccount: host,
		Reason:          "Account scheduling disabled; use current host account",
	}, nil
}

// SelectAccount 兼容既有调用方方法签名 (sessionID, modelID) -> (*model.AccountInfo, isRelayed)
func (p *AccountPool) SelectAccount(sessionID string, modelID string) (*model.AccountInfo, bool) {
	dCtx := model.AccountDecisionContext{
		ModelID:   modelID,
		SessionID: sessionID,
	}

	decision, err := p.SelectAccountWithContext(context.Background(), dCtx)
	if err != nil || decision == nil || decision.SelectedAccount == nil {
		return nil, false
	}

	return decision.SelectedAccount, decision.IsRelayed
}

// SelectAccountWithContext Clean Architecture 标准调度决策核心入口
func (p *AccountPool) SelectAccountWithContext(
	ctx context.Context,
	dCtx model.AccountDecisionContext,
) (*model.AccountSelectionDecision, error) {
	p.mu.RLock()
	accStore := p.accountStore
	p.mu.RUnlock()

	if accStore == nil {
		return nil, fmt.Errorf("account store is nil")
	}

	allAccounts := accStore.GetAccounts()
	if len(allAccounts) == 0 {
		return nil, nil
	}
	if host, disabled := p.disabledHostAccount(allAccounts, dCtx); disabled {
		return disabledHostDecision(host)
	}
	quotas := p.getQuotas()
	parentID := dCtx.ParentSessionID
	if parentID == "" && dCtx.SessionID != "" {
		parentID = p.resolveParentSessionID(dCtx.SessionID)
	}
	isSubagent := dCtx.IsSubagent || parentID != ""
	dCtx.IsSubagent, dCtx.ParentSessionID = isSubagent, parentID
	effectiveSessionID := dCtx.SessionID
	if isSubagent && parentID != "" {
		effectiveSessionID = parentID
	}

	p.selectorMu.Lock()
	defer p.selectorMu.Unlock()
	// Read the latest in-memory config only after joining the commit lock.
	relayCfg := p.getRelayConfigForAccounts(allAccounts)
	if !relayCfg.Enabled {
		p.selectors.ClearAll()
		return disabledHostDecision(resolveDisabledHost(allAccounts, dCtx))
	}
	activeStrategy := p.activeStrategyForFallback(relayCfg)
	p.syncBindingStrategy(activeStrategy)

	// 解析宿主主号（effective host），并回填上下文供各选择器共享。
	host := ResolveHostAccount(allAccounts, dCtx)
	if host == nil && dCtx.HostAccountID == "" && strings.TrimSpace(dCtx.HostAccountEmail) == "" {
		// 无显式宿主信息时按 CMP 规则推断主号，避免 legacy 调用方被当作“无主号”。
		host = InferHostAccount(allAccounts)
	}
	if host != nil {
		if dCtx.HostAccountID == "" {
			dCtx.HostAccountID = host.ID
		}
		if dCtx.HostAccountEmail == "" {
			dCtx.HostAccountEmail = host.Profile.Email
		}
	}
	// 供 Failover 区分「账号已从池中移除」与「账号存在但无本模型权限」：
	// 候选集已按具体模型过滤，selector 看不到被过滤掉的账号。
	dCtx.PoolAccountIDs = accountIDs(allAccounts)

	// Enabled single-account routing still enforces permissions, quota, cooldown and probe ownership.
	if len(allAccounts) < 2 {
		p.selectors.ClearAll()
		chosen := host
		if chosen == nil {
			chosen = &allAccounts[0]
		}
		decision := &model.AccountSelectionDecision{
			SelectedAccount: chosen,
			Strategy:        activeStrategy,
			IsRelayed:       false,
			Reason:          "Single account; scheduling admission enforced",
		}
		if accountFailed(chosen.ID, dCtx) || !p.reserveDirectDecision(decision, dCtx.ModelID, quotas) {
			return nil, ErrRoutingDenied
		}
		return decision, nil
	}

	routingID, valid := routingModelID(excludeFailedAccounts(allAccounts, dCtx), quotas, dCtx.ModelID)
	if !valid {
		return nil, ErrRoutingDenied
	}
	family := ResolveQuotaFamily(routingID)
	minPercent := effectiveCandidateMinPercent(relayCfg.CandidateMinPercent)

	// 配额快照更新后自动解除已恢复健康的冷却与版本锁。
	p.cooldownTracker.CleanRecovered(quotas, minPercent)

	// 1. 四级过滤流水线与降级保底
	allowRelaxed := activeStrategy == model.StrategyStickySession || activeStrategy == model.StrategyRoundRobin
	candidates := filterEligibleCandidates(
		allAccounts,
		quotas,
		dCtx,
		relayCfg,
		p.cooldownTracker,
		p.circuitBreaker,
		allowRelaxed,
		activeStrategy != model.StrategyResetFirst,
	)
	if allowRelaxed {
		candidates = filterCandidatesWithKnownQuota(candidates, quotas)
		candidates = prioritizeHostCandidate(candidates, dCtx.HostAccountID)
	}

	if len(candidates) == 0 {
		// 仅 STICKY_SESSION / ROUND_ROBIN 使用绝境保底（对齐 CMP）。
		if allowRelaxed {
			if fallback := p.selectLastGaspFallback(host, allAccounts, quotas, family, relayCfg, dCtx); fallback != nil {
				return fallback, nil
			}
		}
		return nil, nil
	}

	// 仅 STICKY_SESSION 对主会话复用绑定；ROUND_ROBIN 仅子代理跟随父会话，
	// 主会话必须每次参与 SWRR，绝不能被粘性绑定劫持（对齐 CMP）。
	useStickyAffinity := activeStrategy == model.StrategyStickySession
	followParentForRoundRobin := activeStrategy == model.StrategyRoundRobin && isSubagent

	// 2. 粘性会话复用检测（含子代理继承父绑定）
	bindings, _ := p.selectors.Get(model.StrategyStickySession).(selectorSessionBindings)
	if bindings != nil && effectiveSessionID != "" && (useStickyAffinity || followParentForRoundRobin) {
		lookupID := effectiveSessionID
		isInherited := false
		if isSubagent && parentID != "" {
			if _, ok := bindings.GetBoundAccount(parentID, family); ok {
				lookupID = parentID
				isInherited = true
			}
		}

		if boundID, ok := bindings.GetBoundAccount(lookupID, family); ok {
			for _, c := range candidates {
				if c.ID == boundID {
					reservation, admitted := p.circuitBreaker.AcquireLease(c.ID, family)
					if admitted {
						reason := "Reused sticky session binding"
						if isInherited {
							reason = "Inherited parent sticky session binding: " + lookupID
						}
						return &model.AccountSelectionDecision{
							SelectedAccount: &c,
							Strategy:        activeStrategy,
							IsRelayed:       IsRelayedAccount(&c, host),
							Reason:          reason,
							Reservation:     reservation,
						}, nil
					}
					break
				}
			}
		}
	}

	// 3. 策略决策与 HALF_OPEN 单探针租约原子抢占
	selector := p.activeSelector(activeStrategy)
	p.setSelectorThreshold(model.StrategyStickySession, minPercent)
	p.setSelectorThreshold(activeStrategy, minPercent)

	var finalDecision *model.AccountSelectionDecision
	for len(candidates) > 0 {
		selectorCtx := dCtx
		selectorCtx.ModelID = routingID
		decision, err := selector.SelectAccount(ctx, candidates, quotas, selectorCtx)
		if err != nil || decision == nil || decision.SelectedAccount == nil {
			// 策略违反契约（返回错误或无决策）时不能静默取第一个候选冒充策略投票：
			// 那会让策略实现的 bug 表现为「正常出号」，Strategy 字段却仍标注原策略，
			// 日志与归因都会失真。这里记录后交回上层走 nil / 预检诊断路径。
			log.Printf("[AccountPool] selector %s returned no decision (err=%v); aborting election", activeStrategy, err)
			return nil, nil
		}

		chosenID := decision.SelectedAccount.ID
		if p.reserveDecision(decision, family) {
			finalDecision = decision
			break
		}

		// 选中账号处于 HALF_OPEN 且单探针已被并发抢占，剔除该账号并在剩余候选集中降级选择
		rem := make([]model.AccountInfo, 0, len(candidates)-1)
		for _, c := range candidates {
			if c.ID != chosenID {
				rem = append(rem, c)
			}
		}
		candidates = rem
	}

	if finalDecision == nil || finalDecision.SelectedAccount == nil {
		return nil, nil
	}

	return finalDecision, nil
}

// SelectControlPlaneAccount 控制面请求（loadCodeAssist / fetchUserInfo 等）的出口账号选择。
// 与 CMP getActiveServingAccountForControlPlane 对齐：
//   - relay 关闭或单账号时直接使用宿主主号；
//   - 宿主主号被限流时，优先复用当前故障转移代跑账号；
//   - 否则保持宿主主号，不参与轮询切号。
func (p *AccountPool) SelectControlPlaneAccount(dCtx model.AccountDecisionContext) (*model.AccountInfo, bool) {
	p.mu.RLock()
	accStore := p.accountStore
	p.mu.RUnlock()
	if accStore == nil {
		return nil, false
	}

	allAccounts := accStore.GetAccounts()
	if len(allAccounts) == 0 {
		return nil, false
	}
	if host, disabled := p.disabledHostAccount(allAccounts, dCtx); disabled {
		return host, false
	}

	host := ResolveHostAccount(allAccounts, dCtx)
	if host == nil && dCtx.HostAccountID == "" && strings.TrimSpace(dCtx.HostAccountEmail) == "" {
		host = InferHostAccount(allAccounts)
	}
	if host == nil {
		return nil, false
	}

	quotas := p.getQuotas()
	p.selectorMu.Lock()
	defer p.selectorMu.Unlock()
	cfg := p.getRelayConfigForAccounts(allAccounts)
	if !cfg.Enabled {
		p.selectors.ClearAll()
		return resolveDisabledHost(allAccounts, dCtx), false
	}
	if len(allAccounts) < 2 {
		return host, false
	}

	minPercent := effectiveCandidateMinPercent(cfg.CandidateMinPercent)
	p.cooldownTracker.CleanRecovered(quotas, minPercent)

	// 宿主主号未受限时保持主号，不切换。
	hostBlocked := p.cooldownTracker.IsCoolingDown(host.ID) ||
		!p.circuitBreaker.CanAcquireLease(host.ID, "gemini", true) ||
		!p.circuitBreaker.CanAcquireLease(host.ID, "claude", true)
	if !hostBlocked {
		return host, false
	}

	family := ResolveQuotaFamily(dCtx.ModelID)

	strategy := cfg.Strategy
	if strategy == "" {
		strategy = p.GetStrategy()
	}
	p.syncBindingStrategy(strategy)

	// 控制面模型可能未指定，按当前策略优先，再按注册顺序尝试其它 serving 能力。
	servingID := p.selectors.FindServingAccount(strategy, host.ID, family, "gemini", "claude", "default")
	if servingID != "" {
		for i := range allAccounts {
			if allAccounts[i].ID == servingID {
				return &allAccounts[i], true
			}
		}
	}

	return host, false
}

// selectLastGaspFallback 绝境保底（榨干模式），与 CMP selectLastGaspFallbackAccount 对齐：
//  1. 优先宿主主号仍有 5h 余额且未被限流；
//  2. 否则在备用号中挑选 5h 剩余比例最大者；
//  3. 全池 5h 余额为零/全部限流时返回 nil，绝不强行使用耗尽账号。
func (p *AccountPool) selectLastGaspFallback(
	host *model.AccountInfo,
	allAccounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	family string,
	cfg model.AccountPoolRelayConfig,
	dCtx model.AccountDecisionContext,
) *model.AccountSelectionDecision {
	// Exclude before any fallback candidate can acquire a half-open reservation.
	allAccounts = excludeFailedAccounts(allAccounts, dCtx)
	routingID, valid := routingModelID(allAccounts, quotas, dCtx.ModelID)
	if !valid {
		return nil
	}
	quotaFamily := ResolveQuotaFamily(routingID)
	excluded := make(map[string]bool, len(cfg.ExcludedAccountIDs))
	for _, id := range cfg.ExcludedAccountIDs {
		excluded[id] = true
	}

	isUsable := func(acc model.AccountInfo, requireRefresh bool) bool {
		if excluded[acc.ID] || accountFailed(acc.ID, dCtx) {
			return false
		}
		if (host == nil || acc.ID != host.ID) && slices.Contains(dCtx.ActiveHostIDs, acc.ID) {
			return false
		}
		if requireRefresh && strings.TrimSpace(acc.Tokens.RefreshToken) == "" {
			return false
		}
		var snap *model.AccountQuotaSnapshot
		if quotas != nil {
			if v, ok := quotas[acc.ID]; ok {
				cp := v
				snap = &cp
			}
		}
		if !passModelSupport(snap, dCtx.ModelID) ||
			!passStage1ProviderMatch(acc, snap, routingID) || !passStage2Credential(acc, snap) ||
			!passScopedRouting(acc, snap, dCtx.ModelID, p.cooldownTracker, p.circuitBreaker) {
			return false
		}
		return HasFiveHourQuotaRemaining(snap, quotaFamily, false)
	}

	if host != nil && isUsable(*host, false) {
		decision := &model.AccountSelectionDecision{
			SelectedAccount: host,
			Strategy:        p.activeStrategyForFallback(cfg),
			IsRelayed:       false,
			Reason:          "Last-gasp fallback to host account with remaining 5h quota",
		}
		if p.reserveDecision(decision, quotaFamily) {
			return decision
		}
	}

	type fallbackCandidate struct {
		account  model.AccountInfo
		fraction float64
	}
	var fallbackCandidates []fallbackCandidate
	for i := range allAccounts {
		acc := &allAccounts[i]
		if host != nil && acc.ID == host.ID {
			continue
		}
		if !isUsable(*acc, true) {
			continue
		}
		var snap *model.AccountQuotaSnapshot
		if quotas != nil {
			if v, ok := quotas[acc.ID]; ok {
				cp := v
				snap = &cp
			}
		}
		frac := FiveHourFraction(snap, quotaFamily)
		if quotaFamily == model.QuotaGroupGeminiArgon && len(FamilyFiveHourQuotas(snap, quotaFamily)) == 0 {
			if w := FamilyWeeklyQuota(snap, quotaFamily); w != nil {
				frac = w.RemainingFraction
			}
		}
		fallbackCandidates = append(fallbackCandidates, fallbackCandidate{
			account:  *acc,
			fraction: frac,
		})
	}
	if len(fallbackCandidates) == 0 {
		return nil
	}

	// 备选按剩余额度比例从大到小稳定排序；若首选处于 HALF_OPEN 且单探针已被并发抢占，
	// 顺延尝试次优备用号，避免单次抢占失败导致绝境保底直接弃权。
	slices.SortStableFunc(fallbackCandidates, func(a, b fallbackCandidate) int {
		if a.fraction != b.fraction {
			if a.fraction > b.fraction {
				return -1
			}
			return 1
		}
		return strings.Compare(a.account.ID, b.account.ID)
	})

	for i := range fallbackCandidates {
		cand := &fallbackCandidates[i].account
		decision := &model.AccountSelectionDecision{
			SelectedAccount: cand,
			Strategy:        p.activeStrategyForFallback(cfg),
			IsRelayed:       true,
			Reason:          "Last-gasp fallback to backup with largest remaining 5h quota",
		}
		if p.reserveDecision(decision, quotaFamily) {
			return decision
		}
	}
	return nil
}

// prioritizeHostCandidate 将 effective host 移到候选首位。
// 对齐 CMP getHealthyRoutingPool：宿主主号优先加入健康池，
// 从而在 SWRR / 效用比较完全平局时优先保持主号。
func prioritizeHostCandidate(candidates []model.AccountInfo, hostID string) []model.AccountInfo {
	if hostID == "" || len(candidates) <= 1 {
		return candidates
	}
	for i := range candidates {
		if candidates[i].ID != hostID {
			continue
		}
		if i == 0 {
			return candidates
		}
		out := make([]model.AccountInfo, 0, len(candidates))
		out = append(out, candidates[i])
		out = append(out, candidates[:i]...)
		out = append(out, candidates[i+1:]...)
		return out
	}
	return candidates
}

func (p *AccountPool) activeStrategyForFallback(cfg model.AccountPoolRelayConfig) model.AccountSelectionStrategy {
	if cfg.Strategy != "" {
		return cfg.Strategy
	}
	return p.GetStrategy()
}

// filterCandidatesWithKnownQuota 在已有配额数据时，剔除尚未拿到快照的账号。
// 对齐 CMP getHealthyRoutingPool 的 hasFiveHourQuotaRemaining 语义；
// 若全池完全没有配额数据，则保留候选，避免启动初期无号可用。
func filterCandidatesWithKnownQuota(candidates []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot) []model.AccountInfo {
	if len(quotas) == 0 {
		return candidates
	}
	filtered := make([]model.AccountInfo, 0, len(candidates))
	for _, acc := range candidates {
		if _, ok := quotas[acc.ID]; ok {
			filtered = append(filtered, acc)
		}
	}
	return filtered
}

// SelectNextAfterFailure 在账号遭遇 429/403/5xx 后重新选号。
// 与 CMP handle429AndSelectNext 对齐：排除失败账号、清理其会话绑定，再交给当前策略重新选举。
func (p *AccountPool) SelectNextAfterFailure(
	ctx context.Context,
	failedAccountID string,
	dCtx model.AccountDecisionContext,
) (*model.AccountSelectionDecision, error) {
	if _, disabled := p.disabledHostAccount(nil, model.AccountDecisionContext{}); disabled {
		return nil, nil
	}
	if failedAccountID != "" {
		dCtx.FailedAccountIDs = append(slices.Clone(dCtx.FailedAccountIDs), failedAccountID)
	}
	p.mu.RLock()
	accStore := p.accountStore
	p.mu.RUnlock()

	if accStore == nil {
		return nil, fmt.Errorf("account store is nil")
	}
	allAccounts := accStore.GetAccounts()
	if len(allAccounts) == 0 {
		return nil, nil
	}

	quotas := p.getQuotas()
	if dCtx.ParentSessionID == "" && dCtx.SessionID != "" {
		dCtx.ParentSessionID = p.resolveParentSessionID(dCtx.SessionID)
	}
	dCtx.IsSubagent = dCtx.IsSubagent || dCtx.ParentSessionID != ""

	p.selectorMu.Lock()
	defer p.selectorMu.Unlock()
	relayCfg := p.getRelayConfigForAccounts(allAccounts)
	if !relayCfg.Enabled {
		p.selectors.ClearAll()
		return nil, nil
	}
	activeStrategy := p.activeStrategyForFallback(relayCfg)
	p.syncBindingStrategy(activeStrategy)

	host := ResolveHostAccount(allAccounts, dCtx)
	if host == nil && dCtx.HostAccountID == "" && strings.TrimSpace(dCtx.HostAccountEmail) == "" {
		host = InferHostAccount(allAccounts)
	}
	if host != nil {
		if dCtx.HostAccountID == "" {
			dCtx.HostAccountID = host.ID
		}
		if dCtx.HostAccountEmail == "" {
			dCtx.HostAccountEmail = host.Profile.Email
		}
	}
	// 供 Failover 区分「账号已从池中移除」与「账号存在但无本模型权限」：
	// 候选集已按具体模型过滤，selector 看不到被过滤掉的账号。
	dCtx.PoolAccountIDs = accountIDs(allAccounts)

	if len(allAccounts) < 2 {
		if host != nil && !accountFailed(host.ID, dCtx) {
			decision := &model.AccountSelectionDecision{
				SelectedAccount: host,
				Strategy:        activeStrategy,
				IsRelayed:       false,
				Reason:          "Single account; keep admitted host account",
			}
			if !p.reserveDirectDecision(decision, dCtx.ModelID, quotas) {
				return nil, ErrRoutingDenied
			}
			return decision, nil
		}
		return nil, nil
	}

	routingID, valid := routingModelID(excludeFailedAccounts(allAccounts, dCtx), quotas, dCtx.ModelID)
	if !valid {
		return nil, ErrRoutingDenied
	}
	family := ResolveQuotaFamily(routingID)
	minPercent := effectiveCandidateMinPercent(relayCfg.CandidateMinPercent)
	p.cooldownTracker.CleanRecovered(quotas, minPercent)

	allowRelaxed := activeStrategy == model.StrategyStickySession || activeStrategy == model.StrategyRoundRobin
	candidates := filterEligibleCandidates(allAccounts, quotas, dCtx, relayCfg, p.cooldownTracker, p.circuitBreaker, allowRelaxed, activeStrategy != model.StrategyResetFirst)
	if allowRelaxed {
		candidates = filterCandidatesWithKnownQuota(candidates, quotas)
		candidates = prioritizeHostCandidate(candidates, dCtx.HostAccountID)
	}
	if len(candidates) == 0 {
		if allowRelaxed {
			fallback := p.selectLastGaspFallback(host, allAccounts, quotas, family, relayCfg, dCtx)
			if fallback != nil {
				return fallback, nil
			}
		}
		return nil, nil
	}

	selector := p.activeSelector(activeStrategy)
	p.setSelectorThreshold(model.StrategyStickySession, minPercent)
	p.setSelectorThreshold(activeStrategy, minPercent)

	for len(candidates) > 0 {
		selectorCtx := dCtx
		selectorCtx.ModelID = routingID
		decision, err := selector.SelectNextAfterFailure(ctx, failedAccountID, candidates, quotas, selectorCtx)
		if err != nil || decision == nil || decision.SelectedAccount == nil {
			return nil, nil
		}
		chosenID := decision.SelectedAccount.ID
		if !accountFailed(chosenID, dCtx) && p.reserveDecision(decision, family) {
			return decision, nil
		}
		remaining := make([]model.AccountInfo, 0, len(candidates))
		for _, candidate := range candidates {
			if candidate.ID != chosenID {
				remaining = append(remaining, candidate)
			}
		}
		if len(remaining) == len(candidates) {
			return nil, nil
		}
		candidates = remaining
	}
	return nil, nil
}

// ResetToHostActive 清空全部冷却、断路器、接力代跑与会话绑定，恢复由主账号原生服务（1:1 对齐 CMP AccountPoolManager.resetToHostActive）
func (p *AccountPool) ResetToHostActive() {
	p.selectorMu.Lock()
	defer p.selectorMu.Unlock()
	p.mu.RLock()
	cooldown := p.cooldownTracker
	telemetry := p.telemetryTracker
	p.mu.RUnlock()

	if cooldown != nil {
		cooldown.Clear()
	}
	p.selectors.ClearAll()
	if telemetry != nil {
		telemetry.ResetAll()
	}
}

// GetHostServingAccounts 返回宿主主号到当前代跑服务账号的映射（对齐 CMP hostServingAccounts）
func (p *AccountPool) GetHostServingAccounts() map[string]string {
	strategy := p.GetStrategy()
	if cfg := p.getRelayConfig(); cfg.Strategy != "" {
		strategy = cfg.Strategy
	}
	if state, ok := p.selectors.Get(strategy).(selectorServingReporter); ok {
		return state.GetHostServingAccounts()
	}
	return make(map[string]string)
}

// GetAllServingAccountIDs 返回当前承担代跑职责的全部服务账号 ID（对齐 CMP allServingAccountIds）
func (p *AccountPool) GetAllServingAccountIDs() []string {
	strategy := p.GetStrategy()
	if cfg := p.getRelayConfig(); cfg.Strategy != "" {
		strategy = cfg.Strategy
	}
	if state, ok := p.selectors.Get(strategy).(selectorServingReporter); ok {
		return state.GetAllServingAccountIDs()
	}
	return nil
}

// GetActiveRelayAssignments 返回结构化的活跃代跑绑定列表（对齐 CMP activeRelayAssignments）
func (p *AccountPool) GetActiveRelayAssignments() []model.RelayServingAssignment {
	strategy := p.GetStrategy()
	if cfg := p.getRelayConfig(); cfg.Strategy != "" {
		strategy = cfg.Strategy
	}
	if state, ok := p.selectors.Get(strategy).(selectorServingReporter); ok {
		return state.GetActiveRelayAssignments()
	}
	return nil
}

// AnnotateSuspendedReasons 为代跑绑定补齐宿主让位原因（1:1 对齐 CMP 卡片挂起标签的分层口径）。
// 只在接力策略生效时标注；故障转移区分限流冷却与额度锁，重置优先一律为临期让位。
func (p *AccountPool) AnnotateSuspendedReasons(assignments []model.RelayServingAssignment) []model.RelayServingAssignment {
	cfg := p.getRelayConfig()
	if !cfg.Enabled || len(assignments) == 0 {
		return assignments
	}
	isFailover := cfg.Strategy == model.StrategyFailoverRelay
	isResetFirst := cfg.Strategy == model.StrategyResetFirst
	if !isFailover && !isResetFirst {
		return assignments
	}
	quotas := p.getQuotas()
	threshold := cfg.CandidateMinPercent
	annotated := make([]model.RelayServingAssignment, 0, len(assignments))
	for _, a := range assignments {
		switch {
		case isResetFirst:
			a.SuspendedReason = model.SuspendedReasonPreemptive
		case p.cooldownTracker != nil && p.cooldownTracker.IsCoolingDown(a.HostAccountID, a.SchedulingGroup):
			a.SuspendedReason = model.SuspendedReasonRateLimited
		default:
			snap := snapshotForAccount(quotas, a.HostAccountID)
			quotaLocked := p.cooldownTracker != nil && p.cooldownTracker.HasQuotaExhaustionLock(
				a.HostAccountID, ResolveQuotaScope(snap, a.SchedulingGroup),
			)
			if quotaLocked || (snap != nil && IsAccountBelowThreshold(snap, a.SchedulingGroup, threshold)) {
				a.SuspendedReason = model.SuspendedReasonQuotaLow
			}
		}
		annotated = append(annotated, a)
	}
	return annotated
}

// GetSessionServingAccounts 返回会话隔离模式下各会话绑定的服务账号（对齐 CMP sessionServingAccounts）
func (p *AccountPool) GetSessionServingAccounts() map[string]string {
	if state, ok := p.selectors.Get(model.StrategyStickySession).(selectorSessionBindings); ok {
		return state.CurrentBindings()
	}
	return make(map[string]string)
}

// GetTopRelayBackupAccounts 返回指定模型的备用候选预览（1:1 对齐 CMP AccountPoolManager.getTopRelayBackupAccounts）
func (p *AccountPool) GetTopRelayBackupAccounts(hostAccountID, modelID string) []model.AccountInfo {
	if p.accountStore == nil {
		return nil
	}
	accounts := p.accountStore.GetAccounts()
	if len(accounts) == 0 {
		return nil
	}
	cfg := p.getRelayConfigForAccounts(accounts)
	if !cfg.Enabled {
		return nil
	}

	family := ResolveQuotaFamily(modelID)
	effectiveHost := ResolveHostAccount(accounts, model.AccountDecisionContext{
		HostAccountID: hostAccountID,
		ModelID:       modelID,
	})
	if effectiveHost == nil {
		effectiveHost = InferHostAccount(accounts)
	}
	var effectiveHostID string
	if effectiveHost != nil {
		effectiveHostID = effectiveHost.ID
	}

	strategy := cfg.Strategy
	if strategy == "" {
		strategy = p.GetStrategy()
	}

	servingID := p.selectors.FindServingAccount(strategy, effectiveHostID, family)
	switch strategy {
	case model.StrategyStickySession, model.StrategyRoundRobin:
		if family == model.QuotaGroupGeminiArgon {
			quotas := p.getQuotas()
			candidates := filterEligibleCandidates(accounts, quotas, model.AccountDecisionContext{HostAccountID: effectiveHostID, ModelID: modelID}, cfg, p.cooldownTracker, p.circuitBreaker, true, true)
			for _, candidate := range SortAccountsByUtility(candidates, quotas, family, effectiveCandidateMinPercent(cfg.CandidateMinPercent)) {
				if candidate.ID != effectiveHostID && candidate.ID != servingID {
					return []model.AccountInfo{candidate}
				}
			}
			return nil
		}
		candidates := p.GetRankedBackupCandidates(effectiveHostID, modelID)
		for _, c := range candidates {
			if c.ID != servingID {
				return []model.AccountInfo{c}
			}
		}
		return nil
	case model.StrategyResetFirst:
		quotas := p.getQuotas()
		dCtx := model.AccountDecisionContext{
			HostAccountID: effectiveHostID,
			ModelID:       modelID,
		}
		candidates := filterEligibleCandidates(
			accounts,
			quotas,
			dCtx,
			cfg,
			p.cooldownTracker,
			p.circuitBreaker,
			false,
			false,
		)
		sorted := SortAccountsByResetPriority(candidates, quotas, ResolveQuotaFamily(modelID))
		var standby *model.AccountInfo
		for i := range sorted {
			if sorted[i].ID != servingID && sorted[i].ID != effectiveHostID {
				standby = &sorted[i]
				break
			}
		}
		if standby == nil && family != model.QuotaGroupGeminiArgon {
			for i := range sorted {
				if sorted[i].ID != servingID {
					standby = &sorted[i]
					break
				}
			}
		}
		if standby != nil {
			return []model.AccountInfo{*standby}
		}
		return nil

	default:
		candidates := p.GetRankedBackupCandidates(effectiveHostID, modelID)
		for _, c := range candidates {
			if c.ID != servingID {
				return []model.AccountInfo{c}
			}
		}
		return nil
	}
}

// CheckAndRestoreHostRelay 主动检查并恢复宿主主号服务（1:1 对齐 CMP AccountPoolManager.checkAndRestoreHostRelay）
func (p *AccountPool) CheckAndRestoreHostRelay() {
	var accounts []model.AccountInfo
	if p.accountStore != nil {
		accounts = p.accountStore.GetAccounts()
	}
	if _, disabled := p.disabledHostAccount(accounts, model.AccountDecisionContext{}); disabled {
		return
	}
	if len(accounts) == 0 {
		return
	}
	quotas := p.getQuotas()
	p.selectorMu.Lock()
	defer p.selectorMu.Unlock()
	cfg := p.getRelayConfigForAccounts(accounts)
	if !cfg.Enabled {
		p.selectors.ClearAll()
		return
	}
	strategy := cfg.Strategy
	if strategy == "" {
		strategy = p.GetStrategy()
	}
	p.syncBindingStrategy(strategy)
	minPercent := effectiveCandidateMinPercent(cfg.CandidateMinPercent)

	// 1. 检查并清理 429 冷却与版本锁
	p.cooldownTracker.CleanRecovered(quotas, minPercent)

	excluded := make(map[string]bool)
	for _, id := range cfg.ExcludedAccountIDs {
		excluded[id] = true
	}

	nowSec := time.Now().Unix()
	p.selectors.ClearExcept(strategy)
	servingState, hasServingState := p.selectors.Get(strategy).(selectorServingEditor)

	switch strategy {
	case model.StrategyFailoverRelay:
		if !hasServingState {
			return
		}
		servingMap := servingState.GetServingMap()
		type targetKey struct {
			hostID string
			family string
		}
		targetMap := make(map[targetKey]string)
		for k, servingID := range servingMap {
			hostID := k
			family := "gemini"
			if idx := strings.Index(k, ":"); idx != -1 {
				hostID = k[:idx]
				family = k[idx+1:]
			}
			targetMap[targetKey{hostID: hostID, family: family}] = servingID
		}

		// 主动将当前宿主主号纳入检查集，以便在主号跌破阈值时主动进入故障转移选举
		effectiveHost := InferHostAccount(accounts)
		if effectiveHost != nil {
			for _, fam := range []string{"gemini", "claude", model.QuotaGroupGeminiArgon} {
				key := targetKey{hostID: effectiveHost.ID, family: fam}
				if _, exists := targetMap[key]; !exists {
					targetMap[key] = ""
				}
			}
		}

		for target, servingID := range targetMap {
			hostID := target.hostID
			family := target.family
			var hostAccount *model.AccountInfo
			for i := range accounts {
				if accounts[i].ID == hostID {
					hostAccount = &accounts[i]
					break
				}
			}
			if hostAccount == nil {
				servingState.SetServingAccount(hostID, family, "")
				continue
			}

			// 检查宿主是否恢复健康
			snap, hasSnap := quotas[hostID]
			canRestoreHost := false
			if hasSnap && !excluded[hostID] && HasUsableCredential(*hostAccount) && !CredentialExpired(*hostAccount, &snap) {
				if passScopedRouting(*hostAccount, &snap, family, p.cooldownTracker, p.circuitBreaker) && passArgonModelSupport(&snap, family) && passStage2Credential(*hostAccount, &snap) {
					canRestoreHost = IsEligibleForWeeklyResetSelection(&snap, family, minPercent, nowSec)
				}
			}

			if canRestoreHost {
				if servingID != "" {
					servingState.SetServingAccount(hostID, family, "")
				}
				continue
			}

			// 宿主未恢复，检查当前代跑号是否仍合格；若不合格或当前尚未指定代跑号，换下一个最优备用号
			var servingAccount *model.AccountInfo
			if servingID != "" {
				for i := range accounts {
					if accounts[i].ID == servingID {
						servingAccount = &accounts[i]
						break
					}
				}
			}
			servingEligible := false
			if servingAccount != nil && !excluded[servingID] && HasUsableCredential(*servingAccount) {
				sSnap, sHasSnap := quotas[servingID]
				if sHasSnap && !CredentialExpired(*servingAccount, &sSnap) {
					if passScopedRouting(*servingAccount, &sSnap, family, p.cooldownTracker, p.circuitBreaker) && passArgonModelSupport(&sSnap, family) && passStage2Credential(*servingAccount, &sSnap) {
						servingEligible = IsEligibleForWeeklyResetSelection(&sSnap, family, minPercent, nowSec)
					}
				}
			}

			if !servingEligible {
				backups := p.rankedBackupCandidates(hostID, family, nil, accounts, quotas, cfg)
				var nextServingID string
				for _, b := range backups {
					if b.ID != hostID && b.ID != servingID {
						nextServingID = b.ID
						break
					}
				}
				servingState.SetServingAccount(hostID, family, nextServingID)
			}
		}

	case model.StrategyResetFirst:
		if !hasServingState {
			return
		}
		servingMap := servingState.GetServingMap()
		type targetKey struct {
			hostID string
			family string
		}
		targetMap := make(map[targetKey]string)
		for k, servingID := range servingMap {
			hostID := k
			family := "gemini"
			if idx := strings.Index(k, ":"); idx != -1 {
				hostID = k[:idx]
				family = k[idx+1:]
			}
			targetMap[targetKey{hostID: hostID, family: family}] = servingID
		}

		// 1:1 对齐 CMP：不仅检查已有映射，还必须将宿主主账号纳入目标检查集，主动选举最优临期账号
		effectiveHost := InferHostAccount(accounts)
		if effectiveHost != nil {
			for _, fam := range []string{"gemini", "claude", model.QuotaGroupGeminiArgon} {
				key := targetKey{hostID: effectiveHost.ID, family: fam}
				if _, exists := targetMap[key]; !exists {
					targetMap[key] = ""
				}
			}
		}

		for target, servingID := range targetMap {
			hostID := target.hostID
			family := target.family
			dCtx := model.AccountDecisionContext{
				HostAccountID: hostID,
				ModelID:       family,
			}
			candidates := filterEligibleCandidates(
				accounts,
				quotas,
				dCtx,
				cfg,
				p.cooldownTracker,
				p.circuitBreaker,
				false,
				false,
			)
			if len(candidates) > 0 {
				sorted := SortAccountsByResetPriority(candidates, quotas, family)
				optimal := sorted[0]
				if optimal.ID == hostID {
					servingState.SetServingAccount(hostID, family, "")
				} else if optimal.ID != servingID {
					servingState.SetServingAccount(hostID, family, optimal.ID)
				}
			} else if servingID != "" {
				servingState.SetServingAccount(hostID, family, "")
			}
		}

	case model.StrategyRoundRobin, model.StrategyStickySession:
	}
}

// ResolvePreflightNoAccountReason 诊断预检无可用账号的深层根因（1:1 对齐 CMP AccountPoolManager.resolvePreflightNoAccountReason）
func (p *AccountPool) ResolvePreflightNoAccountReason(family, modelID string) string {
	if p.accountStore == nil {
		return model.PreflightNoAccountReasonNoAccounts
	}
	allAccounts := p.accountStore.GetAccounts()
	if len(allAccounts) == 0 {
		return model.PreflightNoAccountReasonNoAccounts
	}

	cfg := p.getRelayConfigForAccounts(allAccounts)
	excluded := make(map[string]bool)
	for _, id := range cfg.ExcludedAccountIDs {
		excluded[id] = true
	}

	var candidates []model.AccountInfo
	for _, acc := range allAccounts {
		if !excluded[acc.ID] && HasUsableCredential(acc) {
			candidates = append(candidates, acc)
		}
	}
	if len(candidates) == 0 {
		return model.PreflightNoAccountReasonNoAccounts
	}

	targetFamily := strings.ToLower(family)
	if targetFamily == "" {
		targetFamily = ResolveModelFamily(modelID)
	}
	if targetFamily == "" {
		targetFamily = "gemini"
	}

	if targetFamily == "claude" {
		allClaudeRestricted := true
		for _, acc := range candidates {
			if acc.ClaudeStatus != model.ProviderStatusRestricted {
				allClaudeRestricted = false
				break
			}
		}
		if allClaudeRestricted {
			return model.PreflightNoAccountReasonClaudeRestricted
		}
	}

	quotas := p.getQuotas()
	routingID, valid := routingModelID(candidates, quotas, modelID)
	if !valid {
		return model.PreflightNoAccountReasonModelUnsupported
	}
	supported := make([]model.AccountInfo, 0, len(candidates))
	for _, acc := range candidates {
		if passModelSupport(snapshotForAccount(quotas, acc.ID), modelID) {
			supported = append(supported, acc)
		}
	}
	if len(supported) == 0 {
		return model.PreflightNoAccountReasonModelUnsupported
	}
	candidates = supported
	quotaFamily := ResolveQuotaFamily(routingID)

	// 1. 检查是否所有候选账号额度真正耗尽（0%）
	allTrulyExhausted := true
	for _, acc := range candidates {
		snap, ok := quotas[acc.ID]
		if !ok || !IsQuotaZero(&snap, quotaFamily) {
			allTrulyExhausted = false
			break
		}
	}
	if allTrulyExhausted {
		return model.PreflightNoAccountReasonAllTrulyExhausted
	}

	// 2. 检查是否全部处于 429 冷却或熔断
	allRateLimited := true
	for _, acc := range candidates {
		if passScopedRouting(acc, snapshotForAccount(quotas, acc.ID), modelID, p.cooldownTracker, p.circuitBreaker) {
			allRateLimited = false
			break
		}
	}
	if allRateLimited {
		return model.PreflightNoAccountReasonAllRateLimited
	}

	// 3. 检查是否全部低于安全水位门槛
	minPercent := effectiveCandidateMinPercent(cfg.CandidateMinPercent)
	allBelowThreshold := true
	for _, acc := range candidates {
		snap, ok := quotas[acc.ID]
		if !ok || !IsAccountBelowThreshold(&snap, quotaFamily, minPercent) {
			allBelowThreshold = false
			break
		}
	}
	if allBelowThreshold {
		return model.PreflightNoAccountReasonAllBelowThreshold
	}

	return model.PreflightNoAccountReasonGeneric
}
