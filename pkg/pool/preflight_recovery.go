package pool

import (
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// TransientRateLimitWait 计算池中具备合格配额、仅因瞬时 429 冷却或断路器退避而暂不可用的候选账号最短解冻时长。
// 若所有合格账号均已耗尽、带配额版本锁或无可用候选，返回 0。
func (p *AccountPool) TransientRateLimitWait(dCtx model.AccountDecisionContext) time.Duration {
	p.mu.RLock()
	accStore := p.accountStore
	p.mu.RUnlock()
	if accStore == nil {
		return 0
	}

	rawAccounts := accStore.AccountsSnapshotReadOnly()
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
	thresholds := relayCfg.QuotaThresholds()
	p.cooldownTracker.CleanRecovered(quotas, thresholds)

	strategy := effectivePoolStrategy(relayCfg, p.GetStrategy())
	opts := recoveryAdmissionOptions(p.identities, dCtx, routingID, quotas, relayCfg, strategy)

	var minWait time.Duration
	for _, acc := range allAccounts {
		wait := p.accountTransientRateLimitWait(acc, opts)
		if wait > 0 && (minWait == 0 || wait < minWait) {
			minWait = wait
		}
	}
	return minWait
}

// 短暂等待与软熔断共用准入范围。两者分别判断冷却和探针状态，因此跳过常规第三阶段。
func recoveryAdmissionOptions(
	identities *store.OfficialIdentityRegistry,
	dCtx model.AccountDecisionContext, routingID string, quotas map[string]model.AccountQuotaSnapshot,
	cfg model.AccountPoolRelayConfig, strategy model.AccountSelectionStrategy,
) AdmissionOptions {
	excludeActiveHosts := strategy != model.StrategyResetFirst
	return AdmissionOptions{
		Identities: identities,
		ModelID:    dCtx.ModelID, RoutingModelID: routingID, QuotaFamily: ResolveQuotaFamily(routingID),
		HostAccountID: dCtx.HostAccountID, ActiveHostMap: buildActiveHostAccountMap(dCtx.ActiveHostIDs, excludeActiveHosts),
		ExcludedMap: buildExcludedAccountMap(cfg.ExcludedAccountIDs), PoolQuotas: quotas,
		Thresholds:         cfg.QuotaThresholds(),
		ExcludeActiveHosts: excludeActiveHosts, StrictWeeklySelection: !strategyAllowsRelaxed(strategy), SkipScopedRouting: true,
	}
}

func eligibleForRecovery(res AdmissionResult, opts AdmissionOptions) bool {
	return res.Eligible || (!opts.StrictWeeklySelection && res.Rejection == AdmissionRejectedQuota &&
		HasFiveHourQuotaRemaining(res.Snapshot, opts.QuotaFamily, false))
}

func (p *AccountPool) accountTransientRateLimitWait(acc model.AccountInfo, opts AdmissionOptions) time.Duration {
	res := EvaluateAccountAdmission(acc, opts)
	if !eligibleForRecovery(res, opts) {
		return 0
	}
	snap, modelID, quotas := res.Snapshot, opts.ModelID, opts.PoolQuotas
	accRoutingID, ok := accountRoutingModelID(p.identities, snap, modelID, quotas)
	if !ok {
		return 0
	}
	// 排除带配额耗尽锁或 403 模型长冷却的账号
	if p.cooldownTracker != nil {
		if p.cooldownTracker.IsCoolingDown(acc.ID, "quota/"+ResolveQuotaScope(p.identities, snap, modelID, quotas)) ||
			!passModelCooldown(acc.ID, snap, modelID, p.cooldownTracker, accRoutingID) {
			return 0
		}
	}
	group := ResolveQuotaFamily(accRoutingID)

	var cdWait, cbWait time.Duration
	if p.cooldownTracker != nil {
		var cdOK bool
		cdWait, cdOK = p.cooldownTracker.RemainingTransientCooldown(acc.ID, group)
		if !cdOK {
			return 0
		}
	}
	if p.circuitBreaker != nil {
		var cbOK bool
		cbWait, cbOK = p.circuitBreaker.RemainingOpenWait(acc.ID, group)
		if !cbOK {
			return 0
		}
	}
	return max(cdWait, cbWait)
}

func (p *AccountPool) passCooldownWithoutBreaker(accID string, snap *model.AccountQuotaSnapshot, modelID string, quotas map[string]model.AccountQuotaSnapshot) (string, bool) {
	accRoutingID, ok := accountRoutingModelID(p.identities, snap, modelID, quotas)
	if !ok {
		return "", false
	}
	group := ResolveQuotaFamily(accRoutingID)
	if p.cooldownTracker == nil {
		return group, true
	}
	if p.cooldownTracker.IsCoolingDown(accID, group) ||
		p.cooldownTracker.IsCoolingDown(accID, "quota/"+ResolveQuotaScope(p.identities, snap, modelID, quotas)) ||
		!passModelCooldown(accID, snap, modelID, p.cooldownTracker, accRoutingID) {
		return "", false
	}
	return group, true
}

// SelectBestEffortCircuitBrokenAccount 在常规选号与短等待后仍无可用号时执行软熔断兜底选举：
// 严格保留模型权限、凭据、宿主排他、真实配额门槛与全部 429/403 冷却约束，
// 仅当账号处于传输故障（502）导致的 OPEN 退避态时放行最优候选直通上游；已有半开探针在途时绝不绕过单探针门控。
func (p *AccountPool) SelectBestEffortCircuitBrokenAccount(dCtx model.AccountDecisionContext) *model.AccountSelectionDecision {
	quotas := p.getQuotas()
	rawAccounts := p.lockSelectionAccounts()
	defer p.selectorMu.Unlock()
	return p.softBypassFromSnapshot(rawAccounts, quotas, dCtx, p.getRelayConfigForAccounts(rawAccounts))
}

func (p *AccountPool) softBypassFromSnapshot(rawAccounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, dCtx model.AccountDecisionContext, relayCfg model.AccountPoolRelayConfig) *model.AccountSelectionDecision {
	allAccounts := excludeFailedAccounts(rawAccounts, dCtx)
	if len(allAccounts) == 0 || !relayCfg.Enabled {
		return nil
	}
	effectiveStrategy := effectivePoolStrategy(relayCfg, p.GetStrategy())
	host := resolveSelectionHost(rawAccounts, dCtx)
	p.cooldownTracker.CleanRecovered(quotas, relayCfg.QuotaThresholds())

	if len(rawAccounts) < 2 {
		return p.selectSingleSoftBypassAccount(allAccounts[0], quotas, dCtx, effectiveStrategy, host)
	}
	return p.selectMultiSoftBypassAccount(allAccounts, quotas, dCtx, relayCfg, effectiveStrategy, host)
}

func (p *AccountPool) selectSingleSoftBypassAccount(
	acc model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext, strategy model.AccountSelectionStrategy, host *model.AccountInfo,
) *model.AccountSelectionDecision {
	snap := snapshotForAccount(quotas, acc.ID)
	if !passModelSupport(p.identities, snap, dCtx.ModelID, quotas) {
		return nil
	}
	group, ok := p.passCooldownWithoutBreaker(acc.ID, snap, dCtx.ModelID, quotas)
	if !ok || !passStage1ProviderMatch(acc, snap, dCtx.ModelID) || !passStage2Credential(acc, snap) {
		return nil
	}
	if snap != nil {
		if buckets := append(familyWeeklyQuotas(snap, group), familyFiveHourQuotas(snap, group)...); !allQuotaBalancesPositive(buckets) {
			return nil
		}
	}
	if p.circuitBreaker == nil || !p.circuitBreaker.CanSoftBypassTransportFailure(acc.ID, group) {
		return nil
	}
	return &model.AccountSelectionDecision{
		SelectedAccount: store.SnapshotAccountPtr(&acc),
		Strategy:        strategy,
		IsRelayed:       IsRelayedAccount(&acc, host),
		ReasonCode:      model.ReasonCircuitBreakerSoftBypass,
		Reason:          "Circuit breaker soft-bypass; best-effort upstream attempt",
	}
}

func (p *AccountPool) selectMultiSoftBypassAccount(
	allAccounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext, relayCfg model.AccountPoolRelayConfig, strategy model.AccountSelectionStrategy, host *model.AccountInfo,
) *model.AccountSelectionDecision {
	routingID, valid := routingModelID(allAccounts, quotas, dCtx.ModelID)
	if !valid {
		return nil
	}
	opts := recoveryAdmissionOptions(p.identities, dCtx, routingID, quotas, relayCfg, strategy)

	var healthyCandidates []model.AccountInfo
	var relaxedBackups []model.AccountInfo
	var relaxedHost []model.AccountInfo
	for _, acc := range allAccounts {
		res := EvaluateAccountAdmission(acc, opts)
		if !eligibleForRecovery(res, opts) {
			continue
		}
		group, ok := p.passCooldownWithoutBreaker(acc.ID, res.Snapshot, dCtx.ModelID, quotas)
		if !ok || p.circuitBreaker == nil || !p.circuitBreaker.CanSoftBypassTransportFailure(acc.ID, group) {
			continue
		}
		if res.Eligible {
			healthyCandidates = append(healthyCandidates, acc)
		} else if opts.HostAccountID != "" && acc.ID == opts.HostAccountID {
			relaxedHost = append(relaxedHost, acc)
		} else {
			relaxedBackups = append(relaxedBackups, acc)
		}
	}
	poolCandidates := healthyCandidates
	preferHost := len(healthyCandidates) > 0 && strategy != model.StrategyResetFirst
	if len(poolCandidates) == 0 {
		poolCandidates = relaxedBackups
		if len(poolCandidates) == 0 {
			poolCandidates = relaxedHost
		}
	}
	if len(poolCandidates) == 0 {
		return nil
	}
	sorted := SortAccountsByResetPriority(poolCandidates, quotas, opts.QuotaFamily)
	chosen := sorted[0]
	if host != nil && preferHost {
		for _, c := range poolCandidates {
			if c.ID == host.ID {
				chosen = c
				break
			}
		}
	}
	return &model.AccountSelectionDecision{
		SelectedAccount: store.SnapshotAccountPtr(&chosen),
		Strategy:        strategy,
		IsRelayed:       IsRelayedAccount(&chosen, host),
		ReasonCode:      model.ReasonCircuitBreakerSoftBypass,
		Reason:          "Circuit breaker soft-bypass; best-effort upstream attempt",
	}
}
