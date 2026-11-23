package pool

import (
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ResolvePreflightNoAccountReason 诊断预检无可用账号的深层根因
func (p *AccountPool) ResolvePreflightNoAccountReason(family, modelID string) string {
	if p.accountStore == nil {
		return model.PreflightNoAccountReasonNoAccounts
	}
	allAccounts := p.accountStore.AccountsSnapshotReadOnly()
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
	effectiveStrategy := effectivePoolStrategy(cfg, p.GetStrategy())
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

	return p.classifyPreflightRejections(supported, results, opts, policyRestrictedOtherAvailable)
}

func (p *AccountPool) classifyPreflightRejections(supported []model.AccountInfo, results []AdmissionResult, opts AdmissionOptions, policyRestrictedOtherAvailable bool) string {
	quotaFamily, modelID := opts.QuotaFamily, opts.ModelID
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

	// 2. 在仍有非零额度的账号中，区分「模型级拒绝冷却」「429 冷却」「断路器熔断」与「全部低于安全门槛」
	hasRateLimitedEligible := false
	hasCircuitBrokenEligible := false
	hasModelRejectedEligible := false
	hasAnyCooldownBlock := false
	hasAnyBreakerBlock := false
	allNonZeroBelowThreshold := true
	for _, idx := range nonZeroIndices {
		acc := supported[idx]
		res := results[idx]
		snap := res.Snapshot
		belowThreshold := snap != nil && IsAccountBelowThreshold(snap, quotaFamily, opts.MinPercent)
		if !belowThreshold {
			allNonZeroBelowThreshold = false
		}
		if res.Rejection != AdmissionRejectedRoutingBlock {
			continue
		}
		quotaScope := "quota/" + ResolveQuotaScope(snap, modelID)
		modelBlocked := p.cooldownTracker != nil && !passModelCooldown(acc.ID, snap, modelID, p.cooldownTracker)
		cooldownBlocked := p.cooldownTracker != nil &&
			(p.cooldownTracker.IsCoolingDown(acc.ID, quotaFamily) || p.cooldownTracker.IsCoolingDown(acc.ID, quotaScope))
		breakerBlocked := p.circuitBreaker != nil && !p.circuitBreaker.CanAcquireLease(acc.ID, quotaFamily, true)
		if cooldownBlocked {
			hasAnyCooldownBlock = true
		}
		if breakerBlocked {
			hasAnyBreakerBlock = true
		}
		if !belowThreshold || (!opts.StrictWeeklySelection && HasFiveHourQuotaRemaining(snap, quotaFamily, false)) {
			switch {
			case cooldownBlocked:
				hasRateLimitedEligible = true
			case breakerBlocked:
				hasCircuitBrokenEligible = true
			case modelBlocked:
				hasModelRejectedEligible = true
			default:
				hasRateLimitedEligible = true
			}
		}
	}
	if hasRateLimitedEligible {
		return model.PreflightNoAccountReasonAllRateLimited
	}
	if hasCircuitBrokenEligible {
		return model.PreflightNoAccountReasonAllCircuitBroken
	}
	if hasModelRejectedEligible {
		return model.PreflightNoAccountReasonModelUnsupported
	}
	if policyRestrictedOtherAvailable {
		return model.PreflightNoAccountReasonPolicyRestricted
	}
	if allNonZeroBelowThreshold {
		return model.PreflightNoAccountReasonAllBelowThreshold
	}
	if hasAnyCooldownBlock {
		return model.PreflightNoAccountReasonAllRateLimited
	}
	if hasAnyBreakerBlock {
		return model.PreflightNoAccountReasonAllCircuitBroken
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
	quotaFamily := ResolveQuotaFamily(routingID)
	minPercent := effectiveCandidateMinPercent(relayCfg.CandidateMinPercent)
	p.cooldownTracker.CleanRecovered(quotas, minPercent)

	effectiveStrategy := effectivePoolStrategy(relayCfg, p.GetStrategy())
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
