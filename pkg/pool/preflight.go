package pool

import (
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// PreflightDiagnosis 汇总预检无号根因及池内模型支持度上下文，供网关精准生成免误导错误说明。
type PreflightDiagnosis struct {
	Reason                  string
	TotalUsableAccounts     int
	ModelSupportedAccounts  int
	BreakerTransportInduced bool
}

// ResolvePreflightNoAccountReason 诊断预检无可用账号的深层根因
func (p *AccountPool) ResolvePreflightNoAccountReason(family, modelID string) string {
	return p.DiagnosePreflight(family, modelID).Reason
}

// DiagnosePreflight 返回无号根因、池内有效账号数、拥有当前模型权限的账号数及熔断触发类型。
func (p *AccountPool) DiagnosePreflight(family, modelID string) PreflightDiagnosis {
	if p.accountStore == nil {
		return PreflightDiagnosis{Reason: model.PreflightNoAccountReasonNoAccounts}
	}
	allAccounts := p.accountStore.AccountsSnapshotReadOnly()
	if len(allAccounts) == 0 {
		return PreflightDiagnosis{Reason: model.PreflightNoAccountReasonNoAccounts}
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
		return PreflightDiagnosis{Reason: model.PreflightNoAccountReasonNoAccounts}
	}
	diag := PreflightDiagnosis{TotalUsableAccounts: len(candidates)}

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
			diag.Reason = model.PreflightNoAccountReasonClaudeRestricted
			return diag
		}
	}

	quotas := p.getQuotas()
	routingID, valid := routingModelID(candidates, quotas, modelID)
	if !valid {
		diag.Reason = model.PreflightNoAccountReasonModelUnsupported
		return diag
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

	opts := AdmissionOptions{
		ModelID: modelID, RoutingModelID: routingID, QuotaFamily: quotaFamily,
		ExcludedMap: excludedMap, PoolQuotas: quotas, Tracker: p.cooldownTracker,
		Breaker: p.circuitBreaker, MinPercent: minPercent, NowSec: time.Now().Unix(),
		StrictWeeklySelection: !allowRelaxed,
	}

	supported := make([]model.AccountInfo, 0, len(candidates))
	results := make([]AdmissionResult, 0, len(candidates))
	for _, acc := range candidates {
		if !passModelSupport(snapshotForAccount(quotas, acc.ID), modelID, quotas) {
			continue
		}
		supported = append(supported, acc)
		results = append(results, EvaluateAccountAdmission(acc, opts))
	}
	diag.ModelSupportedAccounts = len(supported)
	if len(supported) == 0 {
		diag.Reason = model.PreflightNoAccountReasonModelUnsupported
		return diag
	}

	policyRestrictedOtherAvailable := false
	if hasPreferredRule && !cfg.AllowModelPriorityFallback() {
		var ok bool
		supported, results, policyRestrictedOtherAvailable, ok = filterPreferredPreflightCandidates(supported, results, preferredMap)
		if !ok {
			diag.Reason = model.PreflightNoAccountReasonPolicyRestricted
			return diag
		}
	}

	diag.Reason = p.classifyPreflightRejections(supported, results, opts, policyRestrictedOtherAvailable)
	if diag.Reason == model.PreflightNoAccountReasonAllCircuitBroken {
		diag.BreakerTransportInduced = p.allBlockedBreakersFromTransport(supported, quotaFamily)
	}
	return diag
}

func filterPreferredPreflightCandidates(
	supported []model.AccountInfo,
	results []AdmissionResult,
	preferredMap map[string]bool,
) ([]model.AccountInfo, []AdmissionResult, bool, bool) {
	prefSupported := make([]model.AccountInfo, 0, len(supported))
	prefResults := make([]AdmissionResult, 0, len(results))
	restrictedOther := false
	for i := range supported {
		if preferredMap[supported[i].ID] {
			prefSupported = append(prefSupported, supported[i])
			prefResults = append(prefResults, results[i])
		} else {
			restrictedOther = true
		}
	}
	if len(prefSupported) == 0 {
		return nil, nil, restrictedOther, false
	}
	return prefSupported, prefResults, restrictedOther, true
}

func (p *AccountPool) allBlockedBreakersFromTransport(supported []model.AccountInfo, quotaFamily string) bool {
	if p.circuitBreaker == nil {
		return false
	}
	allTransport, hasBlocked := true, false
	for _, acc := range supported {
		if !p.circuitBreaker.CanAcquireLease(acc.ID, quotaFamily, true) {
			hasBlocked = true
			if p.circuitBreaker.LastFailureCode(acc.ID, quotaFamily) != 502 {
				allTransport = false
			}
		}
	}
	return hasBlocked && allTransport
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

	// 2. 在仍有非零额度的账号中，区分「模型级拒绝冷却」「429 冷却」「断路器熔断」「低于安全门槛」与「提供商/模型不支持」
	hasRateLimitedEligible := false
	hasCircuitBrokenEligible := false
	hasModelRejectedEligible := false
	hasAnyCooldownBlock := false
	hasAnyBreakerBlock := false
	hasProviderOrModelRejected := false
	hasSupportedNonZeroCandidate := false
	allNonZeroBelowThreshold := true
	for _, idx := range nonZeroIndices {
		acc := supported[idx]
		res := results[idx]
		if res.Rejection == AdmissionRejectedProviderOrModel {
			hasProviderOrModelRejected = true
			continue
		}
		hasSupportedNonZeroCandidate = true
		snap := res.Snapshot
		belowThreshold := snap != nil && IsAccountBelowThreshold(snap, quotaFamily, opts.MinPercent)
		if !belowThreshold {
			allNonZeroBelowThreshold = false
		}
		if res.Rejection != AdmissionRejectedRoutingBlock {
			continue
		}
		accRoutingID, _ := accountRoutingModelID(snap, modelID, opts.PoolQuotas)
		quotaScope := "quota/" + ResolveQuotaScope(snap, modelID, opts.PoolQuotas)
		modelBlocked := p.cooldownTracker != nil && !passModelCooldown(acc.ID, snap, modelID, p.cooldownTracker, accRoutingID)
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
	if hasSupportedNonZeroCandidate && allNonZeroBelowThreshold {
		return model.PreflightNoAccountReasonAllBelowThreshold
	}
	if hasAnyCooldownBlock {
		return model.PreflightNoAccountReasonAllRateLimited
	}
	if hasAnyBreakerBlock {
		return model.PreflightNoAccountReasonAllCircuitBroken
	}
	if hasProviderOrModelRejected {
		return model.PreflightNoAccountReasonModelUnsupported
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
		wait := p.accountTransientRateLimitWait(acc, opts, quotas, dCtx.ModelID, quotaFamily, allowRelaxed)
		if wait > 0 && (minWait == 0 || wait < minWait) {
			minWait = wait
		}
	}
	return minWait
}

func (p *AccountPool) accountTransientRateLimitWait(
	acc model.AccountInfo,
	opts AdmissionOptions,
	quotas map[string]model.AccountQuotaSnapshot,
	modelID, quotaFamily string,
	allowRelaxed bool,
) time.Duration {
	res := EvaluateAccountAdmission(acc, opts)
	snap := res.Snapshot
	eligibleQuota := res.Eligible
	if !eligibleQuota && allowRelaxed && res.Rejection == AdmissionRejectedQuota {
		eligibleQuota = HasFiveHourQuotaRemaining(snap, quotaFamily, false)
	}
	if !eligibleQuota {
		return 0
	}
	accRoutingID, ok := accountRoutingModelID(snap, modelID, quotas)
	if !ok {
		return 0
	}
	// 排除带配额耗尽锁或 403 模型长冷却的账号
	if p.cooldownTracker != nil {
		if p.cooldownTracker.IsCoolingDown(acc.ID, "quota/"+ResolveQuotaScope(snap, modelID, quotas)) ||
			!passModelCooldown(acc.ID, snap, modelID, p.cooldownTracker, accRoutingID) {
			return 0
		}
	}
	group := ResolveQuotaFamily(accRoutingID)
	if group == model.QuotaGroupGeminiArgon && model.NormalizeModelID(modelID) == group && p.cooldownTracker != nil {
		variants := ResolveKnownArgonVariantIDs(quotas)
		if len(variants) == 0 {
			return 0
		}
		for _, variant := range variants {
			if p.cooldownTracker.IsCoolingDown(acc.ID, modelCooldownScope(variant)) {
				return 0
			}
		}
	}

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
	accRoutingID, ok := accountRoutingModelID(snap, modelID, quotas)
	if !ok {
		return "", false
	}
	group := ResolveQuotaFamily(accRoutingID)
	if p.cooldownTracker == nil {
		return group, true
	}
	if p.cooldownTracker.IsCoolingDown(accID, group) ||
		p.cooldownTracker.IsCoolingDown(accID, "quota/"+ResolveQuotaScope(snap, modelID, quotas)) ||
		!passModelCooldown(accID, snap, modelID, p.cooldownTracker, accRoutingID) {
		return "", false
	}
	if group == model.QuotaGroupGeminiArgon && model.NormalizeModelID(modelID) == group {
		variants := ResolveKnownArgonVariantIDs(quotas)
		if len(variants) == 0 {
			return "", false
		}
		for _, variant := range variants {
			if p.cooldownTracker.IsCoolingDown(accID, modelCooldownScope(variant)) {
				return "", false
			}
		}
	}
	return group, true
}

// SelectBestEffortCircuitBrokenAccount 在常规选号与短等待后仍无可用号时执行软熔断兜底选举：
// 严格保留模型权限、凭据、宿主排他、优先策略、真实配额门槛与全部 429/403 冷却约束，
// 仅当账号唯一被断路器（OPEN / HALF_OPEN）拦住时放行最优候选直通上游，避免本地预检误阻断会话。
func (p *AccountPool) SelectBestEffortCircuitBrokenAccount(dCtx model.AccountDecisionContext) *model.AccountSelectionDecision {
	p.mu.RLock()
	accStore := p.accountStore
	p.mu.RUnlock()
	if accStore == nil {
		return nil
	}
	rawAccounts := accStore.AccountsSnapshotReadOnly()
	allAccounts := excludeFailedAccounts(rawAccounts, dCtx)
	if len(allAccounts) == 0 {
		return nil
	}
	quotas := p.getQuotas()
	p.selectorMu.Lock()
	defer p.selectorMu.Unlock()

	relayCfg := p.getRelayConfigForAccounts(rawAccounts)
	if !relayCfg.Enabled {
		return nil
	}
	effectiveStrategy := effectivePoolStrategy(relayCfg, p.GetStrategy())
	host := resolveSelectionHost(rawAccounts, dCtx)
	p.cooldownTracker.CleanRecovered(quotas, effectiveCandidateMinPercent(relayCfg.CandidateMinPercent))

	if len(rawAccounts) < 2 {
		return p.selectSingleSoftBypassAccount(allAccounts[0], rawAccounts, quotas, dCtx, relayCfg, effectiveStrategy, host)
	}
	return p.selectMultiSoftBypassAccount(allAccounts, rawAccounts, quotas, dCtx, relayCfg, effectiveStrategy, host)
}

func (p *AccountPool) selectSingleSoftBypassAccount(
	acc model.AccountInfo, rawAccounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext, cfg model.AccountPoolRelayConfig, strategy model.AccountSelectionStrategy, host *model.AccountInfo,
) *model.AccountSelectionDecision {
	if isModelDispatchEnabled(cfg) {
		if allowed, _ := singleAccountAllowedByModelPriority(acc, rawAccounts, quotas, dCtx, cfg); !allowed {
			return nil
		}
	}
	snap := snapshotForAccount(quotas, acc.ID)
	if !passModelSupport(snap, dCtx.ModelID, quotas) {
		return nil
	}
	group, ok := p.passCooldownWithoutBreaker(acc.ID, snap, dCtx.ModelID, quotas)
	if !ok || !passStage1ProviderMatch(acc, snap, dCtx.ModelID) || !passStage2Credential(acc, snap) {
		return nil
	}
	if snap != nil {
		if group == model.QuotaGroupGeminiArgon {
			if !eligibleArgonQuota(snap, 0, time.Now().Unix()) {
				return nil
			}
		} else if buckets := append(familyWeeklyQuotas(snap, group), familyFiveHourQuotas(snap, group)...); !allQuotaBalancesPositive(buckets) {
			return nil
		}
	}
	if p.circuitBreaker == nil || p.circuitBreaker.CanAcquireLease(acc.ID, group, true) ||
		p.circuitBreaker.LastFailureCode(acc.ID, group) != 502 {
		return nil
	}
	return &model.AccountSelectionDecision{
		SelectedAccount: cloneSelectedAccountPtr(&acc),
		Strategy:        strategy,
		IsRelayed:       IsRelayedAccount(&acc, host),
		ReasonCode:      model.ReasonCircuitBreakerSoftBypass,
		Reason:          "Circuit breaker soft-bypass; best-effort upstream attempt",
	}
}

func (p *AccountPool) selectMultiSoftBypassAccount(
	allAccounts, rawAccounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext, relayCfg model.AccountPoolRelayConfig, strategy model.AccountSelectionStrategy, host *model.AccountInfo,
) *model.AccountSelectionDecision {
	routingID, valid := routingModelID(allAccounts, quotas, dCtx.ModelID)
	if !valid {
		return nil
	}
	quotaFamily := ResolveQuotaFamily(routingID)
	allowRelaxed := strategyAllowsRelaxed(strategy)
	excludeActiveHosts := strategy != model.StrategyResetFirst

	var preferredMap map[string]bool
	var hasPreferredRule bool
	if isModelDispatchEnabled(relayCfg) && !isAuxiliaryOrInternalModel(dCtx) {
		preferredMap, hasPreferredRule = resolvePreferredAccountsForModel(rawAccounts, quotas, dCtx.ModelID, routingID, relayCfg)
	}
	opts := AdmissionOptions{
		ModelID: dCtx.ModelID, RoutingModelID: routingID, QuotaFamily: quotaFamily,
		HostAccountID: dCtx.HostAccountID, ActiveHostMap: buildActiveHostAccountMap(dCtx.ActiveHostIDs, excludeActiveHosts),
		ExcludedMap: buildExcludedAccountMap(relayCfg.ExcludedAccountIDs), PoolQuotas: quotas,
		MinPercent: effectiveCandidateMinPercent(relayCfg.CandidateMinPercent),
		ExcludeActiveHosts: excludeActiveHosts, StrictWeeklySelection: !allowRelaxed, SkipScopedRouting: true,
	}

	var prefPool, otherPool []model.AccountInfo
	for _, acc := range allAccounts {
		if hasPreferredRule && !relayCfg.AllowModelPriorityFallback() && !preferredMap[acc.ID] {
			continue
		}
		res := EvaluateAccountAdmission(acc, opts)
		eligible := res.Eligible || (allowRelaxed && res.Rejection == AdmissionRejectedQuota && HasFiveHourQuotaRemaining(res.Snapshot, quotaFamily, false))
		if !eligible {
			continue
		}
		group, ok := p.passCooldownWithoutBreaker(acc.ID, res.Snapshot, dCtx.ModelID, quotas)
		if !ok || p.circuitBreaker == nil || p.circuitBreaker.CanAcquireLease(acc.ID, group, true) ||
			p.circuitBreaker.LastFailureCode(acc.ID, group) != 502 {
			continue
		}
		if hasPreferredRule && preferredMap[acc.ID] {
			prefPool = append(prefPool, acc)
		} else {
			otherPool = append(otherPool, acc)
		}
	}
	poolCandidates := prefPool
	if len(poolCandidates) == 0 {
		poolCandidates = otherPool
	}
	if len(poolCandidates) == 0 {
		return nil
	}
	sorted := SortAccountsByResetPriority(poolCandidates, quotas, quotaFamily)
	chosen := sorted[0]
	if host != nil && strategy != model.StrategyResetFirst {
		for _, c := range poolCandidates {
			if c.ID == host.ID {
				chosen = c
				break
			}
		}
	}
	return &model.AccountSelectionDecision{
		SelectedAccount: cloneSelectedAccountPtr(&chosen),
		Strategy:        strategy,
		IsRelayed:       IsRelayedAccount(&chosen, host),
		ReasonCode:      model.ReasonCircuitBreakerSoftBypass,
		Reason:          "Circuit breaker soft-bypass; best-effort upstream attempt",
	}
}
