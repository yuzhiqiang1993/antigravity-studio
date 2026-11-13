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

// syncBindingStrategy 在每次选号前同步当前生效策略；
// 若策略与上次绑定时不同（例如配置文件被外部修改），清空旧策略的绑定。调用方须持有 selectorMu。
func (p *AccountPool) syncBindingStrategy(strategy model.AccountSelectionStrategy) {
	p.syncBindingStrategyForDispatch(strategy, false)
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

	pipe := p.prepareSelectionPipeline(allAccounts, quotas, &dCtx, false)
	if pipe.err != nil || pipe.decision != nil || len(pipe.candidates) == 0 {
		return pipe.decision, pipe.err
	}
	host := pipe.host
	routingID := pipe.routingID
	family := pipe.family
	minPercent := pipe.minPercent
	selectorStrategy := pipe.selectorStrategy()
	candidates := pipe.candidates

	// 仅 STICKY_SESSION 对主会话复用绑定；ROUND_ROBIN 仅子代理跟随父会话，
	// 主会话必须每次参与 SWRR，绝不能被粘性绑定劫持（对齐 CMP）。
	useStickyAffinity := selectorStrategy == model.StrategyStickySession
	followParentForRoundRobin := selectorStrategy == model.StrategyRoundRobin && isSubagent

	// 2. 粘性会话复用检测（含子代理继承父绑定）
	preserveSticky := false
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
			matchedBound := false
			for _, c := range candidates {
				if c.ID == boundID {
					matchedBound = true
					reservation, admitted := p.circuitBreaker.AcquireLease(c.ID, family)
					if admitted {
						reason := "Reused sticky session binding"
						if isInherited {
							reason = "Inherited parent sticky session binding: " + lookupID
						}
						if pipe.dispatchActive {
							reason = formatModelDispatchReason(reason, pipe.dispatchComment, selectorStrategy)
						}
						return &model.AccountSelectionDecision{
							SelectedAccount: &c,
							Strategy:        selectorStrategy,
							IsRelayed:       IsRelayedAccount(&c, host),
							Reason:          reason,
							Reservation:     reservation,
						}, nil
					}
					break
				}
			}
			if !matchedBound {
				preserveSticky = p.isAccountStickyEligibleExceptModel(
					boundID, allAccounts, quotas, dCtx, pipe.relayCfg, family, minPercent, strategyAllowsRelaxed(selectorStrategy),
				)
			}
		}
	}

	// 3. 策略决策与 HALF_OPEN 单探针租约原子抢占
	selector := p.activeSelector(selectorStrategy)
	p.setSelectorThreshold(model.StrategyStickySession, minPercent)
	p.setSelectorThreshold(selectorStrategy, minPercent)

	var finalDecision *model.AccountSelectionDecision
	for len(candidates) > 0 {
		selectorCtx := dCtx
		selectorCtx.ModelID = routingID
		selectorCtx.PreserveStickyOnModelMismatch = preserveSticky
		decision, err := selector.SelectAccount(ctx, candidates, quotas, selectorCtx)
		if err != nil || decision == nil || decision.SelectedAccount == nil {
			// 策略违反契约（返回错误或无决策）时不能静默取第一个候选冒充策略投票：
			// 那会让策略实现的 bug 表现为「正常出号」，Strategy 字段却仍标注原策略，
			// 日志与归因都会失真。这里记录后交回上层走 nil / 预检诊断路径。
			log.Printf("[AccountPool] selector %s returned no decision (err=%v); aborting election", selectorStrategy, err)
			return nil, nil
		}

		chosenID := decision.SelectedAccount.ID
		if p.reserveDecision(decision, family) {
			decision.Strategy = selectorStrategy
			if pipe.dispatchActive {
				decision.Reason = formatModelDispatchReason(decision.Reason, pipe.dispatchComment, selectorStrategy)
			}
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

type selectionPipelineResult struct {
	candidates      []model.AccountInfo
	host            *model.AccountInfo
	routingID       string
	family          string
	minPercent      int
	activeStrategy  model.AccountSelectionStrategy
	dispatchActive  bool
	dispatchComment string
	relayCfg        model.AccountPoolRelayConfig
	decision        *model.AccountSelectionDecision
	err             error
}

func (r selectionPipelineResult) selectorStrategy() model.AccountSelectionStrategy {
	return r.activeStrategy
}

// prepareSelectionPipeline 统一收敛初次选号与故障重选的配置提取、策略同步、宿主推断、单账号保护及候选过滤样板。
// 调用方必须已持有 p.selectorMu。
func (p *AccountPool) prepareSelectionPipeline(
	allAccounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	dCtx *model.AccountDecisionContext,
	isRetry bool,
) selectionPipelineResult {
	relayCfg := p.getRelayConfigForAccounts(allAccounts)
	if !relayCfg.Enabled {
		p.selectors.ClearAll()
		if isRetry {
			return selectionPipelineResult{}
		}
		decision, err := disabledHostDecision(resolveDisabledHost(allAccounts, *dCtx))
		return selectionPipelineResult{decision: decision, err: err}
	}
	activeStrategy := p.activeStrategyForFallback(relayCfg)
	dispatchActive := isModelDispatchEnabled(relayCfg)
	p.syncBindingStrategyForDispatch(activeStrategy, dispatchActive)

	host := ResolveHostAccount(allAccounts, *dCtx)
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
	dCtx.PoolAccountIDs = accountIDs(allAccounts)

	if len(allAccounts) < 2 {
		if !isRetry {
			p.selectors.ClearAll()
			chosen := host
			if chosen == nil {
				chosen = &allAccounts[0]
			}
			if dispatchActive && !isAuxiliaryOrInternalModel(*dCtx) {
				if allowed, _ := singleAccountAllowedByModelPriority(*chosen, allAccounts, quotas, *dCtx, relayCfg); !allowed {
					return selectionPipelineResult{err: ErrRoutingDenied}
				}
			}
			reason := "Single account; scheduling admission enforced"
			if dispatchActive {
				_, comment := singleAccountAllowedByModelPriority(*chosen, allAccounts, quotas, *dCtx, relayCfg)
				reason = formatModelDispatchReason(reason, comment, activeStrategy)
			}
			decision := &model.AccountSelectionDecision{
				SelectedAccount: chosen,
				Strategy:        activeStrategy,
				IsRelayed:       false,
				Reason:          reason,
			}
			if accountFailed(chosen.ID, *dCtx) || !p.reserveDirectDecision(decision, dCtx.ModelID, quotas) {
				return selectionPipelineResult{err: ErrRoutingDenied}
			}
			return selectionPipelineResult{decision: decision}
		}
		if host != nil && !accountFailed(host.ID, *dCtx) {
			if dispatchActive && !isAuxiliaryOrInternalModel(*dCtx) {
				if allowed, _ := singleAccountAllowedByModelPriority(*host, allAccounts, quotas, *dCtx, relayCfg); !allowed {
					return selectionPipelineResult{err: ErrRoutingDenied}
				}
			}
			reason := "Single account; keep admitted host account"
			if dispatchActive {
				_, comment := singleAccountAllowedByModelPriority(*host, allAccounts, quotas, *dCtx, relayCfg)
				reason = formatModelDispatchReason(reason, comment, activeStrategy)
			}
			decision := &model.AccountSelectionDecision{
				SelectedAccount: host,
				Strategy:        activeStrategy,
				IsRelayed:       false,
				Reason:          reason,
			}
			if !p.reserveDirectDecision(decision, dCtx.ModelID, quotas) {
				return selectionPipelineResult{err: ErrRoutingDenied}
			}
			return selectionPipelineResult{decision: decision}
		}
		return selectionPipelineResult{}
	}

	if dispatchActive {
		plan := p.prepareModelDispatchPipeline(allAccounts, quotas, *dCtx, relayCfg, activeStrategy, host, false)
		if plan.usedRule && len(plan.candidates) == 0 && plan.fallback == nil && isAuxiliaryOrInternalModel(*dCtx) {
			plan = p.prepareModelDispatchPipeline(allAccounts, quotas, *dCtx, relayCfg, activeStrategy, host, true)
		}
		if plan.fallback != nil {
			plan.fallback.Strategy = activeStrategy
			plan.fallback.Reason = formatModelDispatchReason(plan.fallback.Reason, plan.reasonComment, activeStrategy)
			return selectionPipelineResult{decision: plan.fallback}
		}
		if len(plan.candidates) == 0 {
			return selectionPipelineResult{}
		}
		return selectionPipelineResult{
			candidates:      plan.candidates,
			host:            host,
			routingID:       plan.routingID,
			family:          plan.family,
			minPercent:      plan.minPercent,
			activeStrategy:  activeStrategy,
			dispatchActive:  true,
			dispatchComment: plan.reasonComment,
			relayCfg:        relayCfg,
		}
	}

	routingID, valid := routingModelID(excludeFailedAccounts(allAccounts, *dCtx), quotas, dCtx.ModelID)
	if !valid {
		return selectionPipelineResult{err: ErrRoutingDenied}
	}
	family := ResolveQuotaFamily(routingID)
	minPercent := effectiveCandidateMinPercent(relayCfg.CandidateMinPercent)
	p.cooldownTracker.CleanRecovered(quotas, minPercent)

	allowRelaxed := activeStrategy == model.StrategyStickySession || activeStrategy == model.StrategyRoundRobin
	candidates := filterEligibleCandidates(
		allAccounts,
		quotas,
		*dCtx,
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
		if allowRelaxed {
			if fallback := p.selectLastGaspFallback(host, allAccounts, quotas, family, relayCfg, *dCtx); fallback != nil {
				return selectionPipelineResult{decision: fallback}
			}
		}
		return selectionPipelineResult{}
	}

	return selectionPipelineResult{
		candidates:     candidates,
		host:           host,
		routingID:      routingID,
		family:         family,
		minPercent:     minPercent,
		activeStrategy: activeStrategy,
		relayCfg:       relayCfg,
	}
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

	effectiveStrategy := effectivePoolStrategy(cfg, p.GetStrategy())
	p.syncBindingStrategyForDispatch(effectiveStrategy, isModelDispatchEnabled(cfg))

	// 控制面模型可能未指定，按当前策略优先，再按注册顺序尝试其它 serving 能力。
	servingID := p.selectors.FindServingAccount(effectiveStrategy, host.ID, family, "gemini", "claude", "default")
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
	return p.selectLastGaspFallbackSubset(host, allAccounts, quotas, family, cfg, dCtx, nil)
}

func (p *AccountPool) selectLastGaspFallbackSubset(
	host *model.AccountInfo,
	allAccounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	family string,
	cfg model.AccountPoolRelayConfig,
	dCtx model.AccountDecisionContext,
	subsetIDs map[string]bool,
) *model.AccountSelectionDecision {
	// Exclude before any fallback candidate can acquire a half-open reservation.
	allAccounts = excludeFailedAccounts(allAccounts, dCtx)
	routingID, valid := routingModelID(allAccounts, quotas, dCtx.ModelID)
	if !valid {
		return nil
	}
	quotaFamily := ResolveQuotaFamily(routingID)
	hostID := ""
	if host != nil {
		hostID = host.ID
	}
	// 绝境保底沿用统一准入的 Stage 1–3 与排除名单，额度门槛放宽为「5h 仍有余量」。
	opts := AdmissionOptions{
		ModelID:            dCtx.ModelID,
		RoutingModelID:     routingID,
		QuotaFamily:        quotaFamily,
		HostAccountID:      hostID,
		ActiveHostMap:      buildActiveHostAccountMap(dCtx.ActiveHostIDs, true),
		ExcludedMap:        buildExcludedAccountMap(cfg.ExcludedAccountIDs),
		PoolQuotas:         quotas,
		Tracker:            p.cooldownTracker,
		Breaker:            p.circuitBreaker,
		ExcludeActiveHosts: true,
	}
	usableSnapshot := func(acc model.AccountInfo, requireRefresh bool) (*model.AccountQuotaSnapshot, bool) {
		if subsetIDs != nil && !subsetIDs[acc.ID] {
			return nil, false
		}
		if accountFailed(acc.ID, dCtx) {
			return nil, false
		}
		if requireRefresh && strings.TrimSpace(acc.Tokens.RefreshToken) == "" {
			return nil, false
		}
		res := EvaluateAccountAdmission(acc, opts)
		if !res.PassedStage3 || res.Rejection == AdmissionRejectedExcluded {
			return nil, false
		}
		return res.Snapshot, HasFiveHourQuotaRemaining(res.Snapshot, quotaFamily, false)
	}

	activeStrategy := p.activeStrategyForFallback(cfg)

	if host != nil {
		if _, ok := usableSnapshot(*host, false); ok {
			decision := &model.AccountSelectionDecision{
				SelectedAccount: host,
				Strategy:        activeStrategy,
				IsRelayed:       false,
				Reason:          "Last-gasp fallback to host account with remaining 5h quota",
			}
			if p.reserveDecision(decision, quotaFamily) {
				return decision
			}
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
		snap, ok := usableSnapshot(*acc, true)
		if !ok {
			continue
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
			Strategy:        activeStrategy,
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
	return effectivePoolStrategy(cfg, p.GetStrategy())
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

	pipe := p.prepareSelectionPipeline(allAccounts, quotas, &dCtx, true)
	if pipe.err != nil || pipe.decision != nil || len(pipe.candidates) == 0 {
		return pipe.decision, pipe.err
	}
	routingID := pipe.routingID
	family := pipe.family
	minPercent := pipe.minPercent
	selectorStrategy := pipe.selectorStrategy()
	candidates := pipe.candidates

	preserveSticky := false
	if bindings, ok := p.selectors.Get(model.StrategyStickySession).(selectorSessionBindings); ok && dCtx.SessionID != "" {
		effectiveSessionID := dCtx.SessionID
		if dCtx.IsSubagent && dCtx.ParentSessionID != "" {
			effectiveSessionID = dCtx.ParentSessionID
		}
		if boundID, boundOK := bindings.GetBoundAccount(effectiveSessionID, family); boundOK && boundID != failedAccountID {
			inCandidates := false
			for _, c := range candidates {
				if c.ID == boundID {
					inCandidates = true
					break
				}
			}
			if !inCandidates {
				preserveSticky = p.isAccountStickyEligibleExceptModel(
					boundID, allAccounts, quotas, dCtx, pipe.relayCfg, family, minPercent, strategyAllowsRelaxed(selectorStrategy),
				)
			}
		}
	}

	selector := p.activeSelector(selectorStrategy)
	p.setSelectorThreshold(model.StrategyStickySession, minPercent)
	p.setSelectorThreshold(selectorStrategy, minPercent)

	for len(candidates) > 0 {
		selectorCtx := dCtx
		selectorCtx.ModelID = routingID
		selectorCtx.PreserveStickyOnModelMismatch = preserveSticky
		decision, err := selector.SelectNextAfterFailure(ctx, failedAccountID, candidates, quotas, selectorCtx)
		if err != nil || decision == nil || decision.SelectedAccount == nil {
			return nil, nil
		}
		chosenID := decision.SelectedAccount.ID
		if !accountFailed(chosenID, dCtx) && p.reserveDecision(decision, family) {
			decision.Strategy = selectorStrategy
			if pipe.dispatchActive {
				decision.Reason = formatModelDispatchReason(decision.Reason, pipe.dispatchComment, selectorStrategy)
			}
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
	strategy := effectivePoolStrategy(p.getRelayConfig(), p.GetStrategy())
	if state, ok := p.selectors.Get(strategy).(selectorServingReporter); ok {
		return state.GetHostServingAccounts()
	}
	return make(map[string]string)
}

// GetAllServingAccountIDs 返回当前承担代跑职责的全部服务账号 ID（对齐 CMP allServingAccountIds）
func (p *AccountPool) GetAllServingAccountIDs() []string {
	strategy := effectivePoolStrategy(p.getRelayConfig(), p.GetStrategy())
	if state, ok := p.selectors.Get(strategy).(selectorServingReporter); ok {
		return state.GetAllServingAccountIDs()
	}
	return nil
}

// GetActiveRelayAssignments 返回结构化的活跃代跑绑定列表（对齐 CMP activeRelayAssignments）
func (p *AccountPool) GetActiveRelayAssignments() []model.RelayServingAssignment {
	strategy := effectivePoolStrategy(p.getRelayConfig(), p.GetStrategy())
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
	effective := effectivePoolStrategy(cfg, p.GetStrategy())
	isFailover := effective == model.StrategyFailoverRelay
	isResetFirst := effective == model.StrategyResetFirst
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
	effectiveStrategy := effectivePoolStrategy(cfg, p.GetStrategy())
	dispatchActive := isModelDispatchEnabled(cfg)
	p.syncBindingStrategyForDispatch(effectiveStrategy, dispatchActive)
	minPercent := effectiveCandidateMinPercent(cfg.CandidateMinPercent)

	// 1. 检查并清理 429 冷却与版本锁
	p.cooldownTracker.CleanRecovered(quotas, minPercent)

	excludedMap := buildExcludedAccountMap(cfg.ExcludedAccountIDs)

	nowSec := time.Now().Unix()
	p.selectors.ClearExcept(effectiveStrategy)
	servingState, hasServingState := p.selectors.Get(effectiveStrategy).(selectorServingEditor)

	switch effectiveStrategy {
	case model.StrategyFailoverRelay:
		if !hasServingState {
			return
		}
		targetMap := buildRelayTargetMap(servingState.GetServingMap(), accounts)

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

			admissionOpts := AdmissionOptions{
				ModelID:               family,
				RoutingModelID:        family,
				QuotaFamily:           family,
				ExcludedMap:           excludedMap,
				PoolQuotas:            quotas,
				Tracker:               p.cooldownTracker,
				Breaker:               p.circuitBreaker,
				MinPercent:            minPercent,
				NowSec:                nowSec,
				StrictWeeklySelection: true,
				RequireSnapshot:       true,
			}

			// 检查宿主是否恢复健康
			canRestoreHost := EvaluateAccountAdmission(*hostAccount, admissionOpts).Eligible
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
			servingEligible := servingAccount != nil && EvaluateAccountAdmission(*servingAccount, admissionOpts).Eligible

			if !servingEligible {
				// 后台恢复必须与真实选号同口径：其它宿主正在登录的账号不会被选作备用号。
				p.mu.RLock()
				provider := p.activeHostIDsProvider
				p.mu.RUnlock()
				var activeHostIDs []string
				if provider != nil {
					activeHostIDs = provider()
				}
				backups := p.rankedBackupCandidates(hostID, family, activeHostIDs, accounts, quotas, cfg)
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
		targetMap := buildRelayTargetMap(servingState.GetServingMap(), accounts)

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
	excludedMap := buildExcludedAccountMap(cfg.ExcludedAccountIDs)

	var candidates []model.AccountInfo
	for _, acc := range allAccounts {
		if !excludedMap[acc.ID] && HasUsableCredential(acc) {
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
	quotaFamily := ResolveQuotaFamily(routingID)
	minPercent := effectiveCandidateMinPercent(cfg.CandidateMinPercent)
	effectiveStrategy := p.activeStrategyForFallback(cfg)
	dispatchActive := isModelDispatchEnabled(cfg)
	allowRelaxed := strategyAllowsRelaxed(effectiveStrategy)

	var preferredMap map[string]bool
	var hasPreferredRule bool
	if dispatchActive && !isAuxiliaryOrInternalModel(model.AccountDecisionContext{ModelID: modelID}) {
		preferredMap, hasPreferredRule = resolvePreferredAccountsForModel(allAccounts, quotas, modelID, routingID, cfg)
	}

	// 先通过统一准入评估器筛选出通过 Stage 1 (模型支持/厂商匹配) 的候选集合。
	opts := AdmissionOptions{
		ModelID:               modelID,
		RoutingModelID:        routingID,
		QuotaFamily:           quotaFamily,
		ExcludedMap:           excludedMap,
		PoolQuotas:            quotas,
		Tracker:               p.cooldownTracker,
		Breaker:               p.circuitBreaker,
		MinPercent:            minPercent,
		NowSec:                time.Now().Unix(),
		StrictWeeklySelection: !allowRelaxed,
	}

	supported := make([]model.AccountInfo, 0, len(candidates))
	results := make([]AdmissionResult, 0, len(candidates))
	for _, acc := range candidates {
		// 保持既有预检逻辑：支持度先按 passModelSupport 诊断。
		if !passModelSupport(snapshotForAccount(quotas, acc.ID), modelID, quotas) {
			continue
		}
		res := EvaluateAccountAdmission(acc, opts)
		supported = append(supported, acc)
		results = append(results, res)
	}
	if len(supported) == 0 {
		return model.PreflightNoAccountReasonModelUnsupported
	}

	policyRestrictedOtherAvailable := false
	if hasPreferredRule && !cfg.AllowModelPriorityFallback() {
		prefSupported := make([]model.AccountInfo, 0, len(supported))
		prefResults := make([]AdmissionResult, 0, len(results))
		for i := range supported {
			if preferredMap[supported[i].ID] {
				prefSupported = append(prefSupported, supported[i])
				prefResults = append(prefResults, results[i])
			} else {
				policyRestrictedOtherAvailable = true
			}
		}
		if len(prefSupported) == 0 {
			return model.PreflightNoAccountReasonPolicyRestricted
		}
		supported = prefSupported
		results = prefResults
	}

	// 1. 检查是否所有候选账号额度真正耗尽（0%）
	var nonZeroIndices []int
	for i := range supported {
		snap := results[i].Snapshot
		if snap == nil || !IsQuotaZero(snap, quotaFamily) {
			nonZeroIndices = append(nonZeroIndices, i)
		}
	}
	if len(nonZeroIndices) == 0 {
		if policyRestrictedOtherAvailable {
			return model.PreflightNoAccountReasonPolicyRestricted
		}
		return model.PreflightNoAccountReasonAllTrulyExhausted
	}

	// 2. 在仍有非零额度的账号中，区分「因 429 冷却/熔断暂不可用」与「全部低于安全门槛」
	hasUnblocked := false
	hasRateLimitedEligible := false
	allNonZeroBelowThreshold := true
	for _, idx := range nonZeroIndices {
		res := results[idx]
		snap := res.Snapshot
		belowThreshold := snap != nil && IsAccountBelowThreshold(snap, quotaFamily, minPercent)
		if !belowThreshold {
			allNonZeroBelowThreshold = false
		}
		// 若通过 Stage 3（未被冷却或熔断阻断），或者因 Stage 1/2 之外未被阻断
		if res.Rejection != AdmissionRejectedRoutingBlock && res.Rejection != AdmissionRejectedProviderOrModel && res.Rejection != AdmissionRejectedCredential {
			hasUnblocked = true
		} else if res.Rejection == AdmissionRejectedRoutingBlock && (!belowThreshold || (allowRelaxed && HasFiveHourQuotaRemaining(snap, quotaFamily, false))) {
			hasRateLimitedEligible = true
		}
	}
	if hasRateLimitedEligible {
		return model.PreflightNoAccountReasonAllRateLimited
	}
	if policyRestrictedOtherAvailable {
		return model.PreflightNoAccountReasonPolicyRestricted
	}
	if allNonZeroBelowThreshold {
		return model.PreflightNoAccountReasonAllBelowThreshold
	}
	if !hasUnblocked {
		return model.PreflightNoAccountReasonAllRateLimited
	}

	return model.PreflightNoAccountReasonGeneric
}

// TransientRateLimitWait 计算池中具备合格配额、仅因瞬时 429 冷却或断路器退避而暂不可用的候选账号最短解冻时长。
// 若所有合格账号均已耗尽、带配额版本锁或无可用候选，返回 0。
func (p *AccountPool) TransientRateLimitWait(dCtx model.AccountDecisionContext) time.Duration {
	p.mu.RLock()
	accStore := p.accountStore
	p.mu.RUnlock()
	if accStore == nil {
		return 0
	}

	rawAccounts := accStore.GetAccounts()
	allAccounts := excludeFailedAccounts(rawAccounts, dCtx)
	if len(allAccounts) == 0 {
		return 0
	}
	quotas := p.getQuotas()
	p.selectorMu.Lock()
	defer p.selectorMu.Unlock()

	relayCfg := p.getRelayConfigForAccounts(allAccounts)
	if !relayCfg.Enabled {
		return 0
	}
	routingID, valid := routingModelID(allAccounts, quotas, dCtx.ModelID)
	if !valid {
		return 0
	}
	quotaFamily := ResolveQuotaFamily(routingID)
	minPercent := effectiveCandidateMinPercent(relayCfg.CandidateMinPercent)
	p.cooldownTracker.CleanRecovered(quotas, minPercent)

	effectiveStrategy := p.activeStrategyForFallback(relayCfg)
	dispatchActive := isModelDispatchEnabled(relayCfg)
	allowRelaxed := strategyAllowsRelaxed(effectiveStrategy)
	excludeActiveHosts := effectiveStrategy != model.StrategyResetFirst

	var preferredMap map[string]bool
	var hasPreferredRule bool
	if dispatchActive && !isAuxiliaryOrInternalModel(dCtx) {
		preferredMap, hasPreferredRule = resolvePreferredAccountsForModel(rawAccounts, quotas, dCtx.ModelID, routingID, relayCfg)
	}

	// Stage 3 由下方逐项计算剩余冷却/退避时长，故准入评估跳过它。
	opts := AdmissionOptions{
		ModelID:               dCtx.ModelID,
		RoutingModelID:        routingID,
		QuotaFamily:           quotaFamily,
		HostAccountID:         dCtx.HostAccountID,
		ActiveHostMap:         buildActiveHostAccountMap(dCtx.ActiveHostIDs, excludeActiveHosts),
		ExcludedMap:           buildExcludedAccountMap(relayCfg.ExcludedAccountIDs),
		PoolQuotas:            quotas,
		MinPercent:            minPercent,
		ExcludeActiveHosts:    excludeActiveHosts,
		StrictWeeklySelection: !allowRelaxed,
		SkipScopedRouting:     true,
	}

	var minWait time.Duration
	for _, acc := range allAccounts {
		if hasPreferredRule && !relayCfg.AllowModelPriorityFallback() && !preferredMap[acc.ID] {
			continue
		}
		res := EvaluateAccountAdmission(acc, opts)
		snap := res.Snapshot
		eligibleQuota := res.Eligible
		if !eligibleQuota && allowRelaxed && res.Rejection == AdmissionRejectedQuota {
			eligibleQuota = HasFiveHourQuotaRemaining(snap, quotaFamily, false)
		}
		if !eligibleQuota {
			continue
		}
		// 排除带配额耗尽锁或 403 模型长冷却的账号
		if p.cooldownTracker != nil {
			if p.cooldownTracker.IsCoolingDown(acc.ID, "quota/"+ResolveQuotaScope(snap, dCtx.ModelID)) || !passModelCooldown(acc.ID, snap, dCtx.ModelID, p.cooldownTracker) {
				continue
			}
		}
		accRoutingID, ok := accountRoutingModelID(snap, dCtx.ModelID)
		if !ok {
			continue
		}
		group := ResolveQuotaFamily(accRoutingID)
		if group == model.QuotaGroupGeminiArgon && model.NormalizeModelID(dCtx.ModelID) == group && p.cooldownTracker != nil {
			variants := ResolveKnownArgonVariantIDs(quotas)
			variantBlocked := len(variants) == 0
			for _, variant := range variants {
				if p.cooldownTracker.IsCoolingDown(acc.ID, modelCooldownScope(variant)) {
					variantBlocked = true
					break
				}
			}
			if variantBlocked {
				continue
			}
		}

		var cdWait, cbWait time.Duration
		if p.cooldownTracker != nil {
			var cdOK bool
			cdWait, cdOK = p.cooldownTracker.RemainingTransientCooldown(acc.ID, group)
			if !cdOK {
				continue
			}
		}
		if p.circuitBreaker != nil {
			var cbOK bool
			cbWait, cbOK = p.circuitBreaker.RemainingOpenWait(acc.ID, group)
			if !cbOK {
				continue
			}
		}
		wait := max(cdWait, cbWait)
		if wait > 0 && (minWait == 0 || wait < minWait) {
			minWait = wait
		}
	}
	return minWait
}

// relayTarget 是后台恢复巡检的单个检查目标（宿主主号 + 调度分组）。
type relayTarget struct {
	hostID string
	family string
}

// buildRelayTargetMap 把已有代跑映射展开为检查目标，并主动纳入当前宿主主号的各调度分组，
// 以便主号跌破阈值时进入选举、恢复资格时切回主号。
func buildRelayTargetMap(servingMap map[string]string, accounts []model.AccountInfo) map[relayTarget]string {
	targetMap := make(map[relayTarget]string, len(servingMap)+3)
	for k, servingID := range servingMap {
		hostID, family := splitServingKey(k)
		targetMap[relayTarget{hostID: hostID, family: family}] = servingID
	}
	if effectiveHost := InferHostAccount(accounts); effectiveHost != nil {
		for _, fam := range []string{"gemini", "claude", model.QuotaGroupGeminiArgon} {
			key := relayTarget{hostID: effectiveHost.ID, family: fam}
			if _, exists := targetMap[key]; !exists {
				targetMap[key] = ""
			}
		}
	}
	return targetMap
}
