package pool

import (
	"maps"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 只复制本次选择需要的内存状态。真实选举会推进轮询、变更 LRU、解冻和占用探针，
// 因此不能在原池上执行再回滚。副本不持有账号仓储、配置仓储或运行态保存路径。
func (p *AccountPool) previewState(cfg model.AccountPoolRelayConfig, d model.AccountDecisionContext) *AccountPool {
	q := NewAccountPool(nil, WithStrategy(cfg.Strategy), WithModelIdentities(p.identities))
	if !cfg.Enabled {
		return q
	}
	p.selectorMu.Lock()
	defer p.selectorMu.Unlock()

	ct := p.cooldownTracker
	ct.mu.RLock()
	q.cooldownTracker.cooldowns = maps.Clone(ct.cooldowns)
	q.cooldownTracker.exhaustedVersions = maps.Clone(ct.exhaustedVersions)
	ct.mu.RUnlock()
	p.circuitBreaker.copyForPreview(q.circuitBreaker)

	if cfg.Strategy == model.StrategyRoundRobin {
		tracker := p.telemetryTracker
		tracker.mu.RLock()
		for id, stat := range tracker.stats {
			q.telemetryTracker.stats[id] = new(*stat)
		}
		tracker.mu.RUnlock()
	}
	// 实际切换策略也会重置所有绑定及轮询权重。
	if p.bindingStrategy != cfg.Strategy {
		return q
	}
	switch original := p.selectors.Get(cfg.Strategy).(type) {
	case *FailoverRelayAccountSelector:
		q.selectors.Get(cfg.Strategy).(*FailoverRelayAccountSelector).serving = original.GetServingMap()
	case *SWRRAccountSelector:
		original.mu.Lock()
		q.selectors.Get(cfg.Strategy).(*SWRRAccountSelector).currentWeights = maps.Clone(original.currentWeights)
		original.mu.Unlock()
	}
	effective := d.SessionID
	if d.ParentSessionID != "" {
		effective = d.ParentSessionID
	}
	if effective != "" {
		if e := p.sessionAccounts.evictMap[effective]; e != nil {
			entry := e.Value.(*sessionAccountEntry)
			q.sessionAccounts.Record(effective, entry.family, entry.accountID)
		}
		if sticky := p.GetStickySelector(); sticky != nil {
			sticky.mu.Lock()
			for _, family := range []string{"gemini", "claude"} {
				if e := sticky.evictMap[sticky.makeKey(effective, family)]; e != nil {
					q.GetStickySelector().BindSession(effective, family, e.Value.(*lruItem).accountID)
				}
			}
			sticky.mu.Unlock()
		}
	}
	return q
}

func (cb *AccountCircuitBreaker) copyForPreview(dst *AccountCircuitBreaker) {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	for k, e := range cb.entries {
		e.mu.Lock()
		dst.entries[k] = &breakerEntry{
			state: e.state, lastFailureKind: e.lastFailureKind, lastFailureCode: e.lastFailureCode,
			nextRetryTime: e.nextRetryTime, lastFailureTime: e.lastFailureTime,
			halfOpenProbeLeased: e.halfOpenProbeLeased, probeLeaseTime: e.probeLeaseTime,
			generation: e.generation, consecutiveFailures: e.consecutiveFailures, tripCount: e.tripCount,
		}
		e.mu.Unlock()
	}
	dst.nextGeneration.Store(cb.nextGeneration.Load())
}
