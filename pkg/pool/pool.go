package pool

import (
	"context"
	"errors"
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
		if strategy == model.StrategyModelDispatch {
			strategy = model.StrategyFailoverRelay
		}
		p.currentStrategy = strategy
	}
}

// WithSelector 注册或替换一个策略实现。
func WithSelector(selector AccountSelector) Option {
	return func(p *AccountPool) {
		p.selectors.Register(selector)
	}
}

// WithRuntimeStatePath 配置账号池运行时调度状态（长冷却、版本锁与粘性映射）的持久化文件路径。
func WithRuntimeStatePath(filePath string) Option {
	return func(p *AccountPool) {
		p.runtimeStatePath = strings.TrimSpace(filePath)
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
			return model.ParseParentSessionID(sessionID)
		}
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
	bindingModelDispatch  bool
	runtimeStatePath      string
	runtimeSaveMu         sync.Mutex
	lastSavedStateDigest  []byte
	saveTimerMu           sync.Mutex
	saveTimer             *time.Timer
	closed                bool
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
		parentSessionResolver: model.ParseParentSessionID,
		currentStrategy:       model.StrategyFailoverRelay,
	}

	p.cooldownTracker.SetCircuitBreaker(p.circuitBreaker)

	for _, opt := range opts {
		if opt != nil {
			opt(p)
		}
	}

	// Host parent lookup is performed by the pool before selectorMu, not inside a selector commit.
	registeredSticky := p.GetStickySelector()
	if registeredSWRR, ok := p.selectors.Get(model.StrategyRoundRobin).(*SWRRAccountSelector); ok {
		registeredSWRR.SetStickySelector(registeredSticky)
	}
	p.bindingStrategy = p.currentStrategy
	p.LoadRuntimeState()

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

// SetStrategy 只应用运行时策略，不负责持久化。
// 有配置存储时，在应用锁内读取最新提交值，避免延迟的旧调用覆盖较新的策略。
func (p *AccountPool) SetStrategy(strategy model.AccountSelectionStrategy) {
	p.selectorMu.Lock()
	p.mu.Lock()
	modelDispatch := false
	if p.configStore != nil {
		relayCfg := p.configStore.GetRelayConfig()
		modelDispatch = isModelDispatchEnabled(relayCfg)
		strategy = effectivePoolStrategy(relayCfg, strategy)
	} else if strategy == model.StrategyModelDispatch {
		modelDispatch = true
		strategy = model.StrategyFailoverRelay
	}
	changed := p.currentStrategy != strategy || p.bindingStrategy != strategy || p.bindingModelDispatch != modelDispatch
	p.currentStrategy = strategy
	p.bindingStrategy = strategy
	p.bindingModelDispatch = modelDispatch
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

func (p *AccountPool) syncBindingStrategyForDispatch(strategy model.AccountSelectionStrategy, modelDispatch bool) {
	p.mu.Lock()
	// A request may observe a committed config before its delayed SetStrategy callback.
	// Publish both runtime views together so that callback cannot clear the new bindings again.
	p.currentStrategy = strategy
	if p.bindingStrategy == strategy && p.bindingModelDispatch == modelDispatch {
		p.mu.Unlock()
		return
	}
	p.bindingStrategy = strategy
	p.bindingModelDispatch = modelDispatch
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

// accountIDs 提取账号池的全量会员 ID，供 selector 区分「账号已移除」与「无本模型权限」。
// 只取 ID，避免把整份账号快照复制进每次选号上下文。
func accountIDs(accounts []model.AccountInfo) []string {
	ids := make([]string, 0, len(accounts))
	for i := range accounts {
		ids = append(ids, accounts[i].ID)
	}
	return ids
}

// GetStickySelector 获取粘性会话选择器组件
func (p *AccountPool) GetStickySelector() *StickySessionAccountSelector {
	selector, _ := p.selectors.Get(model.StrategyStickySession).(*StickySessionAccountSelector)
	return selector
}

// MarkCooldown 遇到 429 限流或网络异常时，将账号置入冷却队列（支持模型族隔离）
func (p *AccountPool) MarkCooldown(accountID string, duration time.Duration, family ...string) {
	p.selectorMu.Lock()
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
	p.selectorMu.Unlock()
	if duration >= minPersistedCooldownRemaining {
		p.ScheduleRuntimeStateSave()
	}
}

// ClearCooldown 清除指定账号的冷却状态并重置断路器
func (p *AccountPool) ClearCooldown(accountID string) {
	p.cooldownTracker.ClearCooldown(accountID)
	p.circuitBreaker.Reset(accountID)
	p.ScheduleRuntimeStateSave()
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
	return model.NormalizeRelayConfigWithAccounts(cfg, accounts)
}

func (p *AccountPool) getAccountsReadOnly() []model.AccountInfo {
	p.mu.RLock()
	as := p.accountStore
	p.mu.RUnlock()
	if as == nil {
		return nil
	}
	return as.AccountsSnapshotReadOnly()
}

func (p *AccountPool) getQuotas() map[string]model.AccountQuotaSnapshot {
	p.mu.RLock()
	qs := p.quotaStore
	as := p.accountStore
	p.mu.RUnlock()

	if qs != nil {
		if ro, ok := qs.(interface {
			GetAllSnapshotsReadOnly(context.Context) (map[string]model.AccountQuotaSnapshot, error)
		}); ok {
			if qMap, err := ro.GetAllSnapshotsReadOnly(context.Background()); err == nil {
				return qMap
			}
		}
		if qMap, err := qs.GetAllSnapshots(context.Background()); err == nil {
			return qMap
		}
	}
	if as != nil {
		return as.QuotasSnapshotReadOnly()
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
		return model.ParseParentSessionID(sessionID)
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
		ReasonCode:      model.ReasonPoolDisabledUseHost,
		Reason:          "Account scheduling disabled; use current host account",
	}, nil
}
