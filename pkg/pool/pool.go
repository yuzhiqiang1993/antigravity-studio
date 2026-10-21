package pool

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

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

// AccountPool 账号池调度引擎统一外观门面类
type AccountPool struct {
	mu                 sync.RWMutex
	accountStore       *store.AccountStore
	configStore        *store.ConfigStore
	quotaStore         store.QuotaStore
	cooldownTracker    *CooldownTracker
	circuitBreaker     *AccountCircuitBreaker
	telemetryTracker   *AccountTelemetryTracker
	stickySelector     *StickySessionAccountSelector
	failoverSelector   *FailoverRelayAccountSelector
	resetFirstSelector *ResetFirstAccountSelector
	swrrSelector       *SWRRAccountSelector
	selectors          map[model.AccountSelectionStrategy]AccountSelector
	currentStrategy    model.AccountSelectionStrategy
	bindingStrategy    model.AccountSelectionStrategy
}

// NewAccountPool 创建并初始化统一账号池实例
func NewAccountPool(accountStore *store.AccountStore, opts ...Option) *AccountPool {
	telemetry := NewAccountTelemetryTracker()
	sticky := NewStickySessionAccountSelector()
	failover := NewFailoverRelayAccountSelector()
	resetFirst := NewResetFirstAccountSelector()
	swrr := NewSWRRAccountSelector(telemetry, sticky)

	p := &AccountPool{
		accountStore:       accountStore,
		cooldownTracker:    NewCooldownTracker(),
		circuitBreaker:     NewAccountCircuitBreaker(),
		telemetryTracker:   telemetry,
		stickySelector:     sticky,
		failoverSelector:   failover,
		resetFirstSelector: resetFirst,
		swrrSelector:       swrr,
		selectors: map[model.AccountSelectionStrategy]AccountSelector{
			model.StrategyFailoverRelay: failover,
			model.StrategyResetFirst:    resetFirst,
			model.StrategyStickySession: sticky,
			model.StrategyRoundRobin:    swrr,
		},
		currentStrategy: model.StrategyFailoverRelay,
	}

	p.cooldownTracker.SetCircuitBreaker(p.circuitBreaker)

	for _, opt := range opts {
		if opt != nil {
			opt(p)
		}
	}

	p.bindingStrategy = p.currentStrategy

	return p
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

// SetStrategy 动态切换账号调度策略。
// 与 CMP syncBindingStrategy 对齐：策略变更时清空旧策略遗留的代跑与会话绑定，并重新仲裁接力。
func (p *AccountPool) SetStrategy(strategy model.AccountSelectionStrategy) {
	p.mu.Lock()
	changed := p.currentStrategy != strategy || p.bindingStrategy != strategy
	p.currentStrategy = strategy
	p.bindingStrategy = strategy
	cs := p.configStore
	p.mu.Unlock()

	if cs != nil {
		cfg := cs.Get()
		if cfg.AccountPoolRelayConfig.Strategy != strategy {
			cfg.AccountPoolRelayConfig.Strategy = strategy
			_ = cs.Save(cfg)
		}
	}

	if changed {
		p.failoverSelector.Clear()
		p.resetFirstSelector.Clear()
		p.stickySelector.Clear()
		p.CheckAndRestoreHostRelay()
	}
}

// syncBindingStrategy 在每次选号前同步当前生效策略；
// 若策略与上次绑定时不同（例如配置文件被外部修改），清空旧策略的绑定。
func (p *AccountPool) syncBindingStrategy(strategy model.AccountSelectionStrategy) {
	p.mu.Lock()
	if p.bindingStrategy == strategy {
		p.mu.Unlock()
		return
	}
	p.bindingStrategy = strategy
	p.mu.Unlock()

	p.failoverSelector.Clear()
	p.resetFirstSelector.Clear()
	p.stickySelector.Clear()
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
func (p *AccountPool) GetRankedBackupCandidates(hostAccountID, modelID string) []model.AccountInfo {
	p.mu.RLock()
	accountStore := p.accountStore
	cooldownTracker := p.cooldownTracker
	circuitBreaker := p.circuitBreaker
	p.mu.RUnlock()
	if accountStore == nil {
		return []model.AccountInfo{}
	}

	accounts := accountStore.GetAccounts()
	if len(accounts) == 0 {
		return []model.AccountInfo{}
	}
	cfg := p.getRelayConfig()
	if !cfg.Enabled {
		return []model.AccountInfo{}
	}
	quotas := p.getQuotas()
	family := ResolveModelFamily(modelID)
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
		if !passStage3CooldownAndBreaker(account, family, cooldownTracker, circuitBreaker) {
			continue
		}
		if !passStage1ProviderMatch(account, &snapshot, family) {
			continue
		}
		if family == "gemini" && account.GeminiStatus == model.ProviderStatusRestricted {
			continue
		}
		if !IsEligibleForWeeklyResetSelection(&snapshot, family, minPercent, time.Now().Unix()) {
			continue
		}
		eligible = append(eligible, account)
	}

	sort.SliceStable(eligible, func(i, j int) bool {
		leftSnapshot := quotas[eligible[i].ID]
		rightSnapshot := quotas[eligible[j].ID]
		leftReset := int64(math.MaxInt64)
		rightReset := int64(math.MaxInt64)
		if weekly := FamilyWeeklyQuota(&leftSnapshot, family); weekly != nil && weekly.ResetTimeEpochSeconds != nil {
			leftReset = *weekly.ResetTimeEpochSeconds
		}
		if weekly := FamilyWeeklyQuota(&rightSnapshot, family); weekly != nil && weekly.ResetTimeEpochSeconds != nil {
			rightReset = *weekly.ResetTimeEpochSeconds
		}
		if leftReset != rightReset {
			return leftReset < rightReset
		}
		if eligible[i].AddedAt != eligible[j].AddedAt {
			return eligible[i].AddedAt < eligible[j].AddedAt
		}
		return eligible[i].ID < eligible[j].ID
	})
	return eligible
}

// GetStickySelector 获取粘性会话选择器组件
func (p *AccountPool) GetStickySelector() *StickySessionAccountSelector {
	return p.stickySelector
}

// MarkCooldown 遇到 429 限流或网络异常时，将账号置入冷却队列（支持模型族隔离）
func (p *AccountPool) MarkCooldown(accountID string, duration time.Duration, family ...string) {
	p.cooldownTracker.MarkCooldown(accountID, duration, family...)
	if duration > 0 {
		p.stickySelector.InvalidateAccount(accountID)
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

// ReportRelayResult 上报代理中继执行结果，闭环反馈至断路器、EWMA 遥测与冷却追踪。
//
// 与 CMP 对齐：
//   - 429：按配额快照计算智能冷却，并写入配额版本锁；
//   - 403：至少 30 分钟长冷却；Claude 族同时标记账号 RESTRICTED；
//   - 5xx/401：仅交由断路器指数退避，不污染配额耗尽锁。
func (p *AccountPool) ReportRelayResult(accountID string, result *model.RelayResult, modelOrFamily ...string) {
	if result == nil || accountID == "" {
		return
	}

	p.telemetryTracker.RecordObservation(accountID, result.DurationMs, result.IsSuccess)

	// 解析模型族归属：优先从 result.ModelName，其次从 result.ModelID，再次从额外参数，最后检查 error 文本
	family := "gemini"
	if result.ModelName != "" {
		family = ResolveModelFamily(result.ModelName)
	} else if result.ModelID != "" {
		family = ResolveModelFamily(result.ModelID)
	} else if len(modelOrFamily) > 0 && modelOrFamily[0] != "" {
		family = ResolveModelFamily(modelOrFamily[0])
	} else if strings.Contains(strings.ToLower(result.Error), "claude") {
		family = "claude"
	}

	if result.IsSuccess {
		p.circuitBreaker.RecordSuccess(accountID, family)
		return
	}

	cfg := p.getRelayConfig()
	configured := time.Duration(cfg.RateLimitCooldownSeconds) * time.Second
	if configured <= 0 {
		configured = 60 * time.Second
	}

	switch result.StatusCode {
	case 429:
		quotas := p.getQuotas()
		var snap *model.AccountQuotaSnapshot
		if quotas != nil {
			if v, ok := quotas[accountID]; ok {
				cp := v
				snap = &cp
			}
		}
		cooldown := smartCooldown(snap, family, configured)
		fetchedAt := int64(0)
		if snap != nil {
			fetchedAt = snap.FetchedAt
		}
		p.cooldownTracker.Record429(accountID, family, cooldown, fetchedAt)
		p.circuitBreaker.RecordFailure(accountID, family, 429)

	case 403:
		cooldown := configured
		if cooldown < 30*time.Minute {
			cooldown = 30 * time.Minute
		}
		p.cooldownTracker.RecordForbidden(accountID, family, cooldown)
		p.circuitBreaker.RecordFailure(accountID, family, 403)

		// Claude 权限受限：同步账号状态，避免后续继续参与 Claude 调度。
		if family == "claude" && p.accountStore != nil {
			_ = p.accountStore.UpdateClaudeStatus(accountID, model.ProviderStatusRestricted)
		}

	default:
		p.circuitBreaker.RecordFailure(accountID, family, result.StatusCode)
	}
}

// smartCooldown 与 CMP calculateSmartCooldownMs 对齐：
//  1. 若目标族存在已耗尽且带重置时间的配额桶，冷却延长至“重置时间 + 5 秒”（最少 10 秒）；
//  2. 若配额整体健康（>5%），冷却缩短至最多 15 秒；
//  3. 否则使用静态配置值。
func smartCooldown(snap *model.AccountQuotaSnapshot, family string, configured time.Duration) time.Duration {
	if snap == nil {
		return configured
	}
	nowSec := time.Now().Unix()

	var buckets []model.ModelQuotaInfo
	if weekly := FamilyWeeklyQuota(snap, family); weekly != nil {
		buckets = append(buckets, *weekly)
	}
	buckets = append(buckets, FamilyFiveHourQuotas(snap, family)...)
	if len(buckets) == 0 {
		return configured
	}

	var minResetSec int64 = -1
	for _, q := range buckets {
		if !QuotaExhausted(q) && q.Percentage > 0 {
			continue
		}
		if sec := ResetSeconds(&q, nowSec); sec != nil && *sec > 0 {
			if minResetSec < 0 || *sec < minResetSec {
				minResetSec = *sec
			}
		}
	}
	if minResetSec > 0 {
		d := time.Duration(minResetSec+5) * time.Second
		if d < 10*time.Second {
			d = 10 * time.Second
		}
		return d
	}

	healthy := true
	for _, q := range buckets {
		if q.IsExhausted || q.Percentage <= 5 {
			healthy = false
			break
		}
	}
	if healthy && configured > 15*time.Second {
		return 15 * time.Second
	}
	return configured
}

func (p *AccountPool) getRelayConfig() model.AccountPoolRelayConfig {
	p.mu.RLock()
	cs := p.configStore
	currStrat := p.currentStrategy
	p.mu.RUnlock()

	if cs != nil {
		cfg := cs.Get()
		return cfg.AccountPoolRelayConfig
	}
	return model.AccountPoolRelayConfig{
		Enabled:                  true,
		Strategy:                 currStrat,
		ExcludedAccountIDs:       []string{},
		CandidateMinPercent:      5,
		RateLimitCooldownSeconds: 60,
	}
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

func (p *AccountPool) activeSelector(strategy model.AccountSelectionStrategy) AccountSelector {
	p.mu.RLock()
	defer p.mu.RUnlock()
	selector, ok := p.selectors[strategy]
	if !ok {
		return p.selectors[model.StrategyFailoverRelay]
	}
	return selector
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
	baseStrategy := p.currentStrategy
	p.mu.RUnlock()

	if accStore == nil {
		return nil, fmt.Errorf("account store is nil")
	}

	allAccounts := accStore.GetAccounts()
	if len(allAccounts) == 0 {
		return nil, nil
	}

	relayCfg := p.getRelayConfig()
	activeStrategy := baseStrategy
	if relayCfg.Strategy != "" {
		activeStrategy = relayCfg.Strategy
	}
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

	// 对齐 CMP isRelayEnabled：开关关闭或仅有一个账号时，直接由宿主主号/唯一账号服务，绝不切号。
	if !relayCfg.Enabled || len(allAccounts) < 2 {
		p.failoverSelector.Clear()
		p.resetFirstSelector.Clear()
		p.stickySelector.Clear()
		chosen := host
		if chosen == nil {
			chosen = &allAccounts[0]
		}
		return &model.AccountSelectionDecision{
			SelectedAccount: chosen,
			Strategy:        activeStrategy,
			IsRelayed:       false,
			Reason:          "Relay disabled or single account",
		}, nil
	}

	quotas := p.getQuotas()
	family := ResolveModelFamily(dCtx.ModelID)
	minPercent := effectiveCandidateMinPercent(relayCfg.CandidateMinPercent)

	// 配额快照更新后自动解除已恢复健康的冷却与版本锁。
	p.cooldownTracker.CleanRecovered(quotas, minPercent)

	allCandidatesBlockedByCooldownOrBreaker := true
	for _, account := range allAccounts {
		if passStage3CooldownAndBreaker(account, family, p.cooldownTracker, p.circuitBreaker) {
			allCandidatesBlockedByCooldownOrBreaker = false
			break
		}
	}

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

	// 原子抢占 HALF_OPEN 单探针租约的辅助闭包
	acquireLeaseIfHalfOpen := func(accountID string) bool {
		if p.circuitBreaker == nil {
			return true
		}
		st, _, _ := p.circuitBreaker.GetState(accountID, family)
		if st == model.CircuitBreakerHalfOpen {
			return p.circuitBreaker.CanAcquireLease(accountID, family, false)
		}
		return true
	}

	parentID := dCtx.ParentSessionID
	if parentID == "" && dCtx.SessionID != "" {
		parentID = resolveParentSessionID(dCtx.SessionID)
	}
	isSubagent := dCtx.IsSubagent || parentID != ""
	effectiveSessionID := dCtx.SessionID
	if isSubagent && parentID != "" {
		effectiveSessionID = parentID
	}

	// 仅 STICKY_SESSION 对主会话复用绑定；ROUND_ROBIN 仅子代理跟随父会话，
	// 主会话必须每次参与 SWRR，绝不能被粘性绑定劫持（对齐 CMP）。
	useStickyAffinity := activeStrategy == model.StrategyStickySession
	followParentForRoundRobin := activeStrategy == model.StrategyRoundRobin && isSubagent

	// 2. 粘性会话复用检测（含子代理继承父绑定）
	if effectiveSessionID != "" && (useStickyAffinity || followParentForRoundRobin) {
		lookupID := effectiveSessionID
		isInherited := false
		if isSubagent && parentID != "" {
			if _, ok := p.stickySelector.GetBoundAccount(parentID, family); ok {
				lookupID = parentID
				isInherited = true
			}
		}

		if boundID, ok := p.stickySelector.GetBoundAccount(lookupID, family); ok {
			for _, c := range candidates {
				if c.ID == boundID {
					if acquireLeaseIfHalfOpen(c.ID) {
						reason := "Reused sticky session binding"
						if isInherited {
							reason = "Inherited parent sticky session binding: " + lookupID
						}
						return &model.AccountSelectionDecision{
							SelectedAccount: &c,
							Strategy:        activeStrategy,
							IsRelayed:       IsRelayedAccount(&c, host),
							Reason:          reason,
						}, nil
					}
					break
				}
			}
		}
	}

	// 3. 策略决策与 HALF_OPEN 单探针租约原子抢占
	selector := p.activeSelector(activeStrategy)
	p.stickySelector.SetThresholdPercent(minPercent)
	if activeStrategy == model.StrategyRoundRobin {
		p.swrrSelector.SetThresholdPercent(minPercent)
	}

	var finalDecision *model.AccountSelectionDecision
	for len(candidates) > 0 {
		decision, err := selector.SelectAccount(ctx, candidates, quotas, dCtx)
		if err != nil || decision == nil || decision.SelectedAccount == nil {
			// 兜底降级
			chosen := &candidates[0]
			if acquireLeaseIfHalfOpen(chosen.ID) {
				finalDecision = &model.AccountSelectionDecision{
					SelectedAccount: chosen,
					Strategy:        activeStrategy,
					IsRelayed:       IsRelayedAccount(chosen, host),
					Reason:          "Fallback to first eligible candidate",
				}
				break
			}
			candidates = candidates[1:]
			continue
		}

		chosenID := decision.SelectedAccount.ID
		if acquireLeaseIfHalfOpen(chosenID) {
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
	if allCandidatesBlockedByCooldownOrBreaker {
		finalDecision.IsRelayed = true
		finalDecision.Reason = "Last-gasp fallback while all accounts are cooling down or circuit-open"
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

	host := ResolveHostAccount(allAccounts, dCtx)
	if host == nil && dCtx.HostAccountID == "" && strings.TrimSpace(dCtx.HostAccountEmail) == "" {
		host = InferHostAccount(allAccounts)
	}
	if host == nil {
		return nil, false
	}

	cfg := p.getRelayConfig()
	if !cfg.Enabled || len(allAccounts) < 2 {
		return host, false
	}

	minPercent := effectiveCandidateMinPercent(cfg.CandidateMinPercent)
	p.cooldownTracker.CleanRecovered(p.getQuotas(), minPercent)

	// 宿主主号未受限时保持主号，不切换。
	hostBlocked := p.cooldownTracker.IsCoolingDown(host.ID) ||
		!p.circuitBreaker.CanAcquireLease(host.ID, "gemini", true) ||
		!p.circuitBreaker.CanAcquireLease(host.ID, "claude", true)
	if !hostBlocked {
		return host, false
	}

	family := ResolveModelFamily(dCtx.ModelID)

	strategy := cfg.Strategy
	if strategy == "" {
		strategy = p.GetStrategy()
	}
	p.syncBindingStrategy(strategy)

	var servingID string
	if strategy == model.StrategyResetFirst {
		servingID = p.resetFirstSelector.GetServingAccount(host.ID, family)
	} else {
		servingID = p.failoverSelector.GetServingAccount(host.ID, family)
	}
	if servingID == "" {
		// 控制面模型可能未指定，依次尝试常见模型族 Key，并兼容另一策略的映射。
		for _, f := range []string{"gemini", "claude", "default"} {
			if servingID = p.failoverSelector.GetServingAccount(host.ID, f); servingID != "" {
				break
			}
			if servingID = p.resetFirstSelector.GetServingAccount(host.ID, f); servingID != "" {
				break
			}
		}
	}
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
	excluded := make(map[string]bool, len(cfg.ExcludedAccountIDs))
	for _, id := range cfg.ExcludedAccountIDs {
		excluded[id] = true
	}

	isUsable := func(acc model.AccountInfo, requireRefresh bool) bool {
		if excluded[acc.ID] {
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
		if CredentialExpired(acc, snap) || !HasUsableCredential(acc) {
			return false
		}
		rateLimited := p.cooldownTracker.IsCoolingDown(acc.ID, family) ||
			!p.circuitBreaker.CanAcquireLease(acc.ID, family, true)
		return HasFiveHourQuotaRemaining(snap, family, rateLimited)
	}

	if host != nil && isUsable(*host, false) {
		return &model.AccountSelectionDecision{
			SelectedAccount: host,
			Strategy:        p.activeStrategyForFallback(cfg),
			IsRelayed:       false,
			Reason:          "Last-gasp fallback to host account with remaining 5h quota",
		}
	}

	var best *model.AccountInfo
	bestFraction := -1.0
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
		frac := FiveHourFraction(snap, family)
		if frac > bestFraction {
			bestFraction = frac
			best = acc
		}
	}
	if best == nil {
		return nil
	}

	return &model.AccountSelectionDecision{
		SelectedAccount: best,
		Strategy:        p.activeStrategyForFallback(cfg),
		IsRelayed:       true,
		Reason:          "Last-gasp fallback to backup with largest remaining 5h quota",
	}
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
	p.mu.RLock()
	accStore := p.accountStore
	baseStrategy := p.currentStrategy
	p.mu.RUnlock()

	if accStore == nil {
		return nil, fmt.Errorf("account store is nil")
	}
	allAccounts := accStore.GetAccounts()
	if len(allAccounts) == 0 {
		return nil, nil
	}

	relayCfg := p.getRelayConfig()
	activeStrategy := baseStrategy
	if relayCfg.Strategy != "" {
		activeStrategy = relayCfg.Strategy
	}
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

	if !relayCfg.Enabled || len(allAccounts) < 2 {
		if host != nil && host.ID != failedAccountID {
			return &model.AccountSelectionDecision{
				SelectedAccount: host,
				Strategy:        activeStrategy,
				IsRelayed:       false,
				Reason:          "Relay disabled; keep host account",
			}, nil
		}
		return nil, nil
	}

	quotas := p.getQuotas()
	family := ResolveModelFamily(dCtx.ModelID)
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
			if fallback != nil && fallback.SelectedAccount != nil && fallback.SelectedAccount.ID != failedAccountID {
				return fallback, nil
			}
		}
		return nil, nil
	}

	selector := p.activeSelector(activeStrategy)
	p.stickySelector.SetThresholdPercent(minPercent)
	if activeStrategy == model.StrategyRoundRobin {
		p.swrrSelector.SetThresholdPercent(minPercent)
	}

	decision, err := selector.SelectNextAfterFailure(ctx, failedAccountID, candidates, quotas, dCtx)
	if err != nil || decision == nil || decision.SelectedAccount == nil {
		return nil, nil
	}
	if decision.SelectedAccount.ID == failedAccountID {
		return nil, nil
	}
	return decision, nil
}

// ResetToHostActive 清空全部冷却、断路器、接力代跑与会话绑定，恢复由主账号原生服务（1:1 对齐 CMP AccountPoolManager.resetToHostActive）
func (p *AccountPool) ResetToHostActive() {
	p.mu.Lock()
	cooldown := p.cooldownTracker
	failover := p.failoverSelector
	resetFirst := p.resetFirstSelector
	sticky := p.stickySelector
	telemetry := p.telemetryTracker
	p.mu.Unlock()

	if cooldown != nil {
		cooldown.Clear()
	}
	if failover != nil {
		failover.Clear()
	}
	if resetFirst != nil {
		resetFirst.Clear()
	}
	if sticky != nil {
		sticky.Clear()
	}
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
	switch strategy {
	case model.StrategyResetFirst:
		if p.resetFirstSelector != nil {
			return p.resetFirstSelector.GetHostServingAccounts()
		}
	case model.StrategyFailoverRelay:
		if p.failoverSelector != nil {
			return p.failoverSelector.GetHostServingAccounts()
		}
	}
	return make(map[string]string)
}

// GetAllServingAccountIDs 返回当前承担代跑职责的全部服务账号 ID（对齐 CMP allServingAccountIds）
func (p *AccountPool) GetAllServingAccountIDs() []string {
	strategy := p.GetStrategy()
	if cfg := p.getRelayConfig(); cfg.Strategy != "" {
		strategy = cfg.Strategy
	}
	switch strategy {
	case model.StrategyResetFirst:
		if p.resetFirstSelector != nil {
			return p.resetFirstSelector.GetAllServingAccountIDs()
		}
	case model.StrategyFailoverRelay:
		if p.failoverSelector != nil {
			return p.failoverSelector.GetAllServingAccountIDs()
		}
	}
	return nil
}

// GetActiveRelayAssignments 返回结构化的活跃代跑绑定列表（对齐 CMP activeRelayAssignments）
func (p *AccountPool) GetActiveRelayAssignments() []model.RelayServingAssignment {
	strategy := p.GetStrategy()
	if cfg := p.getRelayConfig(); cfg.Strategy != "" {
		strategy = cfg.Strategy
	}
	switch strategy {
	case model.StrategyResetFirst:
		if p.resetFirstSelector != nil {
			return p.resetFirstSelector.GetActiveRelayAssignments()
		}
	case model.StrategyFailoverRelay:
		if p.failoverSelector != nil {
			return p.failoverSelector.GetActiveRelayAssignments()
		}
	}
	return nil
}

// GetSessionServingAccounts 返回会话隔离模式下各会话绑定的服务账号（对齐 CMP sessionServingAccounts）
func (p *AccountPool) GetSessionServingAccounts() map[string]string {
	if p.stickySelector != nil {
		return p.stickySelector.CurrentBindings()
	}
	return make(map[string]string)
}

// GetTopRelayBackupAccounts 返回指定模型的备用候选预览（1:1 对齐 CMP AccountPoolManager.getTopRelayBackupAccounts）
func (p *AccountPool) GetTopRelayBackupAccounts(hostAccountID, modelID string) []model.AccountInfo {
	cfg := p.getRelayConfig()
	if !cfg.Enabled || p.accountStore == nil {
		return nil
	}
	accounts := p.accountStore.GetAccounts()
	if len(accounts) == 0 {
		return nil
	}

	family := ResolveModelFamily(modelID)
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

	var servingID string
	switch strategy {
	case model.StrategyResetFirst:
		if p.resetFirstSelector != nil && effectiveHostID != "" {
			servingID = p.resetFirstSelector.GetServingAccount(effectiveHostID, family)
		}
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
		sorted := SortAccountsByResetPriority(candidates, quotas, family)
		var standby *model.AccountInfo
		for i := range sorted {
			if sorted[i].ID != servingID && sorted[i].ID != effectiveHostID {
				standby = &sorted[i]
				break
			}
		}
		if standby == nil {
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
		if p.failoverSelector != nil && effectiveHostID != "" {
			servingID = p.failoverSelector.GetServingAccount(effectiveHostID, family)
		}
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
	cfg := p.getRelayConfig()
	strategy := cfg.Strategy
	if strategy == "" {
		strategy = p.GetStrategy()
	}
	p.syncBindingStrategy(strategy)
	if !cfg.Enabled || p.accountStore == nil {
		return
	}

	accounts := p.accountStore.GetAccounts()
	if len(accounts) == 0 {
		return
	}
	quotas := p.getQuotas()
	minPercent := effectiveCandidateMinPercent(cfg.CandidateMinPercent)

	// 1. 检查并清理 429 冷却与版本锁
	p.cooldownTracker.CleanRecovered(quotas, minPercent)

	excluded := make(map[string]bool)
	for _, id := range cfg.ExcludedAccountIDs {
		excluded[id] = true
	}

	nowSec := time.Now().Unix()

	switch strategy {
	case model.StrategyFailoverRelay:
		if p.resetFirstSelector != nil {
			p.resetFirstSelector.Clear()
		}
		if p.stickySelector != nil {
			p.stickySelector.Clear()
		}
		if p.failoverSelector == nil {
			return
		}
		servingMap := p.failoverSelector.GetServingMap()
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
			for _, fam := range []string{"gemini", "claude"} {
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
				p.failoverSelector.SetServingAccount(hostID, family, "")
				continue
			}

			// 检查宿主是否恢复健康
			snap, hasSnap := quotas[hostID]
			canRestoreHost := false
			if hasSnap && !excluded[hostID] && HasUsableCredential(*hostAccount) && !CredentialExpired(*hostAccount, &snap) {
				if passStage3CooldownAndBreaker(*hostAccount, family, p.cooldownTracker, p.circuitBreaker) {
					canRestoreHost = IsEligibleForWeeklyResetSelection(&snap, family, minPercent, nowSec)
				}
			}

			if canRestoreHost {
				if servingID != "" {
					p.failoverSelector.SetServingAccount(hostID, family, "")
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
					if passStage3CooldownAndBreaker(*servingAccount, family, p.cooldownTracker, p.circuitBreaker) {
						servingEligible = IsEligibleForWeeklyResetSelection(&sSnap, family, minPercent, nowSec)
					}
				}
			}

			if !servingEligible {
				backups := p.GetRankedBackupCandidates(hostID, family)
				var nextServingID string
				for _, b := range backups {
					if b.ID != hostID && b.ID != servingID {
						nextServingID = b.ID
						break
					}
				}
				p.failoverSelector.SetServingAccount(hostID, family, nextServingID)
			}
		}

	case model.StrategyResetFirst:
		if p.failoverSelector != nil {
			p.failoverSelector.Clear()
		}
		if p.stickySelector != nil {
			p.stickySelector.Clear()
		}
		if p.resetFirstSelector == nil {
			return
		}
		servingMap := p.resetFirstSelector.GetServingMap()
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
			for _, fam := range []string{"gemini", "claude"} {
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
					p.resetFirstSelector.SetServingAccount(hostID, family, "")
				} else if optimal.ID != servingID {
					p.resetFirstSelector.SetServingAccount(hostID, family, optimal.ID)
				}
			} else if servingID != "" {
				p.resetFirstSelector.SetServingAccount(hostID, family, "")
			}
		}

	case model.StrategyRoundRobin, model.StrategyStickySession:
		if p.failoverSelector != nil {
			p.failoverSelector.Clear()
		}
		if p.resetFirstSelector != nil {
			p.resetFirstSelector.Clear()
		}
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

	cfg := p.getRelayConfig()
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

	// 1. 检查是否所有候选账号额度真正耗尽（0%）
	allTrulyExhausted := true
	for _, acc := range candidates {
		snap, ok := quotas[acc.ID]
		if !ok || !IsQuotaZero(&snap, targetFamily) {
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
		if passStage3CooldownAndBreaker(acc, targetFamily, p.cooldownTracker, p.circuitBreaker) {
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
		if !ok || !IsAccountBelowThreshold(&snap, targetFamily, minPercent) {
			allBelowThreshold = false
			break
		}
	}
	if allBelowThreshold {
		return model.PreflightNoAccountReasonAllBelowThreshold
	}

	return model.PreflightNoAccountReasonGeneric
}
