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
	minPercent := model.EffectiveCandidateMinPercent(cfg.CandidateMinPercent)
	effectiveStrategy := effectivePoolStrategy(cfg, p.GetStrategy())
	allowRelaxed := strategyAllowsRelaxed(effectiveStrategy)

	opts := AdmissionOptions{
		ModelID: modelID, RoutingModelID: routingID, QuotaFamily: quotaFamily,
		ExcludedMap: excludedMap, PoolQuotas: quotas, Tracker: p.cooldownTracker,
		Breaker: p.circuitBreaker, MinPercent: minPercent, NowSec: time.Now().Unix(),
		StrictWeeklySelection: !allowRelaxed,
	}

	supported := make([]model.AccountInfo, 0, len(candidates))
	results := make([]AdmissionResult, 0, len(candidates))
	for _, acc := range candidates {
		res := EvaluateAccountAdmission(acc, opts)
		if res.Rejection == AdmissionRejectedProviderOrModel {
			continue
		}
		supported = append(supported, acc)
		results = append(results, res)
	}
	diag.ModelSupportedAccounts = len(supported)
	if len(supported) == 0 {
		diag.Reason = model.PreflightNoAccountReasonModelUnsupported
		return diag
	}

	diag.Reason = p.classifyPreflightRejections(supported, results, opts)
	if diag.Reason == model.PreflightNoAccountReasonAllCircuitBroken {
		diag.BreakerTransportInduced = p.allBlockedBreakersFromTransport(supported, quotaFamily)
	}
	return diag
}

func (p *AccountPool) allBlockedBreakersFromTransport(supported []model.AccountInfo, quotaFamily string) bool {
	if p.circuitBreaker == nil {
		return false
	}
	allTransport, hasBlocked := true, false
	for _, acc := range supported {
		if blocked, transportInduced := p.circuitBreaker.IsBlockedByTransportFailure(acc.ID, quotaFamily); blocked {
			hasBlocked = true
			if !transportInduced {
				allTransport = false
			}
		}
	}
	return hasBlocked && allTransport
}

type preflightBlocks struct {
	cooldown, breaker, modelRejected bool
}

func (p *AccountPool) inspectPreflightBlocks(id string, snap *model.AccountQuotaSnapshot, opts AdmissionOptions) preflightBlocks {
	routingID, _ := accountRoutingModelID(snap, opts.ModelID, opts.PoolQuotas)
	quotaScope := "quota/" + ResolveQuotaScope(snap, opts.ModelID, opts.PoolQuotas)
	var blocks preflightBlocks
	if tracker := p.cooldownTracker; tracker != nil {
		blocks.modelRejected = !passModelCooldown(id, snap, opts.ModelID, tracker, routingID)
		blocks.cooldown = tracker.IsCoolingDown(id, opts.QuotaFamily) || tracker.IsCoolingDown(id, quotaScope)
	}
	blocks.breaker = p.circuitBreaker != nil && !p.circuitBreaker.CanAcquireLease(id, opts.QuotaFamily, true)
	return blocks
}

func (p *AccountPool) classifyPreflightRejections(supported []model.AccountInfo, results []AdmissionResult, opts AdmissionOptions) string {
	var hasNonZero, providerRejected, hasSupported bool
	allBelowThreshold := true
	var anyCooldown, anyBreaker bool
	var eligible preflightBlocks
	for i := range supported {
		res := results[i]
		snap := res.Snapshot
		if IsQuotaZero(snap, opts.QuotaFamily) {
			continue
		}
		hasNonZero = true
		switch res.Rejection {
		case AdmissionRejectedProviderOrModel:
			providerRejected = true
			continue
		case AdmissionRejectedCredential:
			continue
		}
		hasSupported = true
		below := IsAccountBelowThreshold(snap, opts.QuotaFamily, opts.MinPercent)
		allBelowThreshold = allBelowThreshold && below
		if res.Rejection != AdmissionRejectedRoutingBlock {
			continue
		}

		blocks := p.inspectPreflightBlocks(supported[i].ID, snap, opts)
		anyCooldown = anyCooldown || blocks.cooldown
		anyBreaker = anyBreaker || blocks.breaker
		if below && (opts.StrictWeeklySelection || !HasFiveHourQuotaRemaining(snap, opts.QuotaFamily, false)) {
			continue
		}
		// 同一账号可同时被多处拦截，优先解释短冷却，其次才是熔断和模型拒绝。
		switch {
		case blocks.cooldown:
			eligible.cooldown = true
		case blocks.breaker:
			eligible.breaker = true
		case blocks.modelRejected:
			eligible.modelRejected = true
		default:
			eligible.cooldown = true
		}
	}

	switch {
	case !hasNonZero:
		return model.PreflightNoAccountReasonAllTrulyExhausted
	case eligible.cooldown:
		return model.PreflightNoAccountReasonAllRateLimited
	case eligible.breaker:
		return model.PreflightNoAccountReasonAllCircuitBroken
	case eligible.modelRejected:
		return model.PreflightNoAccountReasonModelUnsupported
	case hasSupported && allBelowThreshold:
		return model.PreflightNoAccountReasonAllBelowThreshold
	case anyCooldown:
		return model.PreflightNoAccountReasonAllRateLimited
	case anyBreaker:
		return model.PreflightNoAccountReasonAllCircuitBroken
	case providerRejected && !hasSupported:
		return model.PreflightNoAccountReasonModelUnsupported
	default:
		return model.PreflightNoAccountReasonGeneric
	}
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
	minPercent := model.EffectiveCandidateMinPercent(relayCfg.CandidateMinPercent)
	p.cooldownTracker.CleanRecovered(quotas, minPercent)

	effectiveStrategy := effectivePoolStrategy(relayCfg, p.GetStrategy())
	allowRelaxed := strategyAllowsRelaxed(effectiveStrategy)
	excludeActiveHosts := effectiveStrategy != model.StrategyResetFirst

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
	return group, true
}

// SelectBestEffortCircuitBrokenAccount 在常规选号与短等待后仍无可用号时执行软熔断兜底选举：
// 严格保留模型权限、凭据、宿主排他、真实配额门槛与全部 429/403 冷却约束，
// 仅当账号处于传输故障（502）导致的 OPEN 退避态时放行最优候选直通上游；已有半开探针在途时绝不绕过单探针门控。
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
	p.cooldownTracker.CleanRecovered(quotas, model.EffectiveCandidateMinPercent(relayCfg.CandidateMinPercent))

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
	if !passModelSupport(snap, dCtx.ModelID, quotas) {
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
		SelectedAccount: cloneSelectedAccountPtr(&acc),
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
	quotaFamily := ResolveQuotaFamily(routingID)
	allowRelaxed := strategyAllowsRelaxed(strategy)
	excludeActiveHosts := strategy != model.StrategyResetFirst

	opts := AdmissionOptions{
		ModelID: dCtx.ModelID, RoutingModelID: routingID, QuotaFamily: quotaFamily,
		HostAccountID: dCtx.HostAccountID, ActiveHostMap: buildActiveHostAccountMap(dCtx.ActiveHostIDs, excludeActiveHosts),
		ExcludedMap: buildExcludedAccountMap(relayCfg.ExcludedAccountIDs), PoolQuotas: quotas,
		MinPercent:         model.EffectiveCandidateMinPercent(relayCfg.CandidateMinPercent),
		ExcludeActiveHosts: excludeActiveHosts, StrictWeeklySelection: !allowRelaxed, SkipScopedRouting: true,
	}

	var healthyCandidates []model.AccountInfo
	var relaxedBackups []model.AccountInfo
	var relaxedHost []model.AccountInfo
	for _, acc := range allAccounts {
		res := EvaluateAccountAdmission(acc, opts)
		isRelaxed := !res.Eligible && allowRelaxed && res.Rejection == AdmissionRejectedQuota &&
			HasFiveHourQuotaRemaining(res.Snapshot, quotaFamily, false)
		if !res.Eligible && !isRelaxed {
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
	sorted := SortAccountsByResetPriority(poolCandidates, quotas, quotaFamily)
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
		SelectedAccount: cloneSelectedAccountPtr(&chosen),
		Strategy:        strategy,
		IsRelayed:       IsRelayedAccount(&chosen, host),
		ReasonCode:      model.ReasonCircuitBreakerSoftBypass,
		Reason:          "Circuit breaker soft-bypass; best-effort upstream attempt",
	}
}
