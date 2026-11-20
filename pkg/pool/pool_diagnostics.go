package pool

import (
	"sort"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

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
		accounts = accStore.GetAccounts()
	}
	quotas := p.getQuotas()
	cfg := p.getRelayConfigForAccounts(accounts)
	if cooldown != nil {
		cooldown.CleanRecovered(quotas, effectiveCandidateMinPercent(cfg.CandidateMinPercent))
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
		sort.Strings(out[accountID])
	}
	return out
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
		belowThreshold := snap != nil && IsAccountBelowThreshold(snap, quotaFamily, minPercent)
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
		if !belowThreshold || (allowRelaxed && HasFiveHourQuotaRemaining(snap, quotaFamily, false)) {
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
