package pool

import (
	"slices"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ResetToHostActive 清空全部冷却、断路器、接力代跑与会话绑定，恢复由主账号原生服务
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

// GetHostServingAccounts 返回宿主主号到当前代跑服务账号的映射
func (p *AccountPool) GetHostServingAccounts() map[string]string {
	strategy := effectivePoolStrategy(p.getRelayConfig(), p.GetStrategy())
	if state, ok := p.selectors.Get(strategy).(selectorServingReporter); ok {
		return state.GetHostServingAccounts()
	}
	return make(map[string]string)
}

// GetAllServingAccountIDs 返回当前承担代跑职责的全部服务账号 ID
func (p *AccountPool) GetAllServingAccountIDs() []string {
	strategy := effectivePoolStrategy(p.getRelayConfig(), p.GetStrategy())
	if state, ok := p.selectors.Get(strategy).(selectorServingReporter); ok {
		return state.GetAllServingAccountIDs()
	}
	return nil
}

// GetActiveRelayAssignments 返回结构化的活跃代跑绑定列表
func (p *AccountPool) GetActiveRelayAssignments() []model.RelayServingAssignment {
	strategy := effectivePoolStrategy(p.getRelayConfig(), p.GetStrategy())
	if state, ok := p.selectors.Get(strategy).(selectorServingReporter); ok {
		return state.GetActiveRelayAssignments()
	}
	return nil
}

// GetProxyRiskAccounts 返回连续上游传输故障达到风险阈值的账号映射（账号 ID -> 连续失败次数）。
func (p *AccountPool) GetProxyRiskAccounts() map[string]int {
	if p == nil {
		return map[string]int{}
	}
	p.mu.RLock()
	telemetry := p.telemetryTracker
	p.mu.RUnlock()
	if telemetry == nil {
		return map[string]int{}
	}
	return telemetry.ProxyRiskAccounts()
}

// ClearProxyRisk 清除指定账号的代理传输故障风险标记。
func (p *AccountPool) ClearProxyRisk(accountID string) {
	if p == nil || accountID == "" {
		return
	}
	p.mu.RLock()
	telemetry := p.telemetryTracker
	p.mu.RUnlock()
	if telemetry != nil {
		telemetry.ResetFailureSignal(accountID)
	}
}

// GetCooldownScopesByAccount 返回各账号当前有效的 429 冷却、配额版本锁或断路器熔断作用域集合。
func (p *AccountPool) GetCooldownScopesByAccount() map[string][]string {
	out := make(map[string][]string)
	if p == nil {
		return out
	}
	p.mu.RLock()
	accStore := p.accountStore
	cooldown := p.cooldownTracker
	breaker := p.circuitBreaker
	p.mu.RUnlock()

	var accounts []model.AccountInfo
	if accStore != nil {
		accounts = accStore.AccountsSnapshotReadOnly()
	}
	quotas := p.getQuotas()
	cfg := p.getRelayConfigForAccounts(accounts)
	if cooldown != nil {
		cooldown.CleanRecovered(quotas, cfg.QuotaThresholds())
	}

	now := time.Now()
	for _, src := range []map[string][]string{
		cooldown.ActiveScopesByAccount(now),
		breaker.BlockedFamiliesByAccount(now),
	} {
		for accountID, scopes := range src {
			for _, scope := range scopes {
				appendUniqueScope(out, accountID, scope)
			}
		}
	}
	for accountID := range out {
		slices.Sort(out[accountID])
	}
	return out
}

// AnnotateSuspendedReasons 为代跑绑定补齐宿主让位原因。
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
	threshold := cfg.QuotaThresholds()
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
				a.HostAccountID, ResolveQuotaScope(p.identities, snap, a.SchedulingGroup),
			)
			if quotaLocked || (snap != nil && IsAccountBelowThreshold(snap, a.SchedulingGroup, threshold)) {
				a.SuspendedReason = model.SuspendedReasonQuotaLow
			}
		}
		annotated = append(annotated, a)
	}
	return annotated
}

// GetSessionServingAccounts 返回会话隔离模式下各会话绑定的服务账号
func (p *AccountPool) GetSessionServingAccounts() map[string]string {
	if state, ok := p.selectors.Get(model.StrategyStickySession).(selectorSessionBindings); ok {
		return state.CurrentBindings()
	}
	return make(map[string]string)
}
