package pool

import (
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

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
	activeStrategy := effectivePoolStrategy(relayCfg, p.GetStrategy())
	dispatchActive := isModelDispatchEnabled(relayCfg)
	p.syncBindingStrategyForDispatch(activeStrategy, dispatchActive)

	host := resolveSelectionHost(allAccounts, *dCtx)
	if host != nil {
		if dCtx.HostAccountID == "" {
			dCtx.HostAccountID = host.ID
		}
		if dCtx.HostAccountEmail == "" {
			dCtx.HostAccountEmail = host.Profile.Email
		}
	}
	if len(dCtx.PoolAccountIDs) == 0 {
		dCtx.PoolAccountIDs = accountIDs(allAccounts)
	}

	if len(allAccounts) < 2 {
		return p.selectSingleAccount(allAccounts, quotas, *dCtx, relayCfg, activeStrategy, host, isRetry)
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

	candidates, fallback := p.baseSelectionCandidates(allAccounts, quotas, *dCtx, relayCfg, activeStrategy, host, family)
	if len(candidates) == 0 {
		return selectionPipelineResult{decision: fallback}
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

func (p *AccountPool) selectSingleAccount(accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext, cfg model.AccountPoolRelayConfig, strategy model.AccountSelectionStrategy, host *model.AccountInfo, retry bool,
) selectionPipelineResult {
	chosen := host
	reasonCode := model.ReasonSingleAccountAdmitted
	reason := "Single account; scheduling admission enforced"
	if retry {
		if host == nil || accountFailed(host.ID, dCtx) {
			return selectionPipelineResult{}
		}
		reasonCode = model.ReasonSingleAccountKeepAdmitted
		reason = "Single account; keep admitted host account"
	} else {
		p.selectors.ClearAll()
		if chosen == nil {
			chosen = &accounts[0]
		}
	}
	if isModelDispatchEnabled(cfg) {
		allowed, comment := singleAccountAllowedByModelPriority(*chosen, accounts, quotas, dCtx, cfg)
		if !allowed {
			return selectionPipelineResult{err: ErrRoutingDenied}
		}
		reason = formatModelDispatchReason(reason, comment, strategy)
	}
	decision := &model.AccountSelectionDecision{SelectedAccount: chosen, Strategy: strategy, ReasonCode: reasonCode, Reason: reason}
	if accountFailed(chosen.ID, dCtx) || !p.reserveDirectDecision(decision, dCtx.ModelID, quotas) {
		return selectionPipelineResult{err: ErrRoutingDenied}
	}
	return selectionPipelineResult{decision: decision}
}

func (p *AccountPool) baseSelectionCandidates(accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext, cfg model.AccountPoolRelayConfig, strategy model.AccountSelectionStrategy, host *model.AccountInfo, family string,
) ([]model.AccountInfo, *model.AccountSelectionDecision) {
	relaxed := strategyAllowsRelaxed(strategy)
	candidates := filterEligibleCandidates(accounts, quotas, dCtx, cfg, p.cooldownTracker, p.circuitBreaker, relaxed, strategy != model.StrategyResetFirst)
	if relaxed {
		candidates = prioritizeHostCandidate(filterCandidatesWithKnownQuota(candidates, quotas), dCtx.HostAccountID)
		if len(candidates) == 0 {
			return nil, p.selectLastGaspFallback(host, accounts, quotas, family, cfg, dCtx)
		}
	}
	return candidates, nil
}
