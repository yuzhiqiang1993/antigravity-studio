package pool

import (
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type selectionPipelineResult struct {
	candidates     []model.AccountInfo
	host           *model.AccountInfo
	routingID      string
	family         string
	thresholds     model.QuotaThresholds
	activeStrategy model.AccountSelectionStrategy
	relayCfg       model.AccountPoolRelayConfig
	decision       *model.AccountSelectionDecision
	err            error
}

func effectivePoolStrategy(cfg model.AccountPoolRelayConfig, runtimeFallback model.AccountSelectionStrategy) model.AccountSelectionStrategy {
	strategy := model.AccountSelectionStrategy(strings.ToUpper(strings.TrimSpace(string(cfg.Strategy))))
	if strategy == "" {
		strategy = model.AccountSelectionStrategy(strings.ToUpper(strings.TrimSpace(string(runtimeFallback))))
	}
	if strategy == "" {
		return model.StrategyFailoverRelay
	}
	return strategy
}

func strategyAllowsRelaxed(strategy model.AccountSelectionStrategy) bool {
	return strategy == model.StrategyStickySession || strategy == model.StrategyRoundRobin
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
		p.clearRuntimeSelectorsLocked()
		if isRetry {
			return selectionPipelineResult{}
		}
		decision, err := disabledHostDecision(resolveDisabledHost(allAccounts, *dCtx))
		return selectionPipelineResult{decision: decision, err: err}
	}
	activeStrategy := effectivePoolStrategy(relayCfg, p.GetStrategy())
	p.syncBindingStrategy(activeStrategy)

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
		return p.selectSingleAccount(allAccounts, quotas, *dCtx, activeStrategy, host, isRetry)
	}

	relaxed := strategyAllowsRelaxed(activeStrategy)
	remaining, opts, valid := prepareCandidateAdmission(
		p.identities,
		allAccounts, quotas, *dCtx, relayCfg, p.cooldownTracker, p.circuitBreaker, relaxed, activeStrategy != model.StrategyResetFirst,
	)
	if !valid {
		return selectionPipelineResult{err: ErrRoutingDenied}
	}
	p.cooldownTracker.CleanRecovered(quotas, opts.Thresholds)
	candidates := admittedCandidates(remaining, opts)
	if relaxed {
		candidates = prioritizeKnownCandidates(candidates, quotas, dCtx.HostAccountID)
	}
	if len(candidates) == 0 {
		if !relaxed {
			return selectionPipelineResult{}
		}
		return selectionPipelineResult{decision: p.selectLastGaspFallback(host, remaining, opts, activeStrategy, *dCtx)}
	}

	return selectionPipelineResult{
		candidates:     candidates,
		host:           host,
		routingID:      opts.RoutingModelID,
		family:         opts.QuotaFamily,
		thresholds:     opts.Thresholds,
		activeStrategy: activeStrategy,
		relayCfg:       relayCfg,
	}
}

func (p *AccountPool) selectSingleAccount(accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext, strategy model.AccountSelectionStrategy, host *model.AccountInfo, retry bool,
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
		p.clearRuntimeSelectorsLocked()
		if chosen == nil {
			chosen = &accounts[0]
		}
	}
	decision := &model.AccountSelectionDecision{SelectedAccount: chosen, Strategy: strategy, ReasonCode: reasonCode, Reason: reason}
	if accountFailed(chosen.ID, dCtx) || !p.reserveDirectDecision(decision, dCtx.ModelID, quotas) {
		return selectionPipelineResult{err: ErrRoutingDenied}
	}
	return selectionPipelineResult{decision: decision}
}

// isAccountStickyEligibleExceptModel 判断现有粘性绑定账号是否仍在池中且仅因当前模型权限（或单模型冷却）
// 未入选本次候选集，以避免同族跨模型请求误把其它模型上的有效粘性绑定抹除。
func (p *AccountPool) isAccountStickyEligibleExceptModel(
	accountID string,
	allAccounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext,
	relayCfg model.AccountPoolRelayConfig,
	family string,
	thresholds model.QuotaThresholds,
	allowRelaxed bool,
) bool {
	if accountID == "" || accountFailed(accountID, dCtx) {
		return false
	}
	excludedMap := buildExcludedAccountMap(relayCfg.ExcludedAccountIDs)
	for _, acc := range allAccounts {
		if acc.ID != accountID {
			continue
		}
		if excludedMap[acc.ID] {
			return false
		}
		snap := snapshotForAccount(quotas, acc.ID)
		if !passStage2Credential(acc, snap) {
			return false
		}
		if p.cooldownTracker != nil && (p.cooldownTracker.IsCoolingDown(acc.ID, family) ||
			p.cooldownTracker.IsCoolingDown(acc.ID, "quota/"+ResolveQuotaScope(p.identities, snap, dCtx.ModelID, quotas))) {
			return false
		}
		if p.circuitBreaker != nil && !p.circuitBreaker.CanAcquireLease(acc.ID, family, true) {
			return false
		}
		// 若该账号本身支持当前模型且未命中单模型冷却，却不在候选集中，
		// 说明其因配额阈值、降级阶梯或其它宿主排他落选，而非模型权限不匹配。
		accRoutingID, _ := accountRoutingModelID(p.identities, snap, dCtx.ModelID, quotas)
		if passModelSupport(p.identities, snap, dCtx.ModelID, quotas) &&
			passModelCooldown(acc.ID, snap, dCtx.ModelID, p.cooldownTracker, accRoutingID) {
			return false
		}
		nowSec := time.Now().Unix()
		if allowRelaxed {
			return isEligibleForHealthyRoutingPool(snap, family, thresholds, nowSec) ||
				HasFiveHourQuotaRemaining(snap, family, false)
		}
		return IsEligibleForWeeklyResetSelection(snap, family, thresholds, nowSec)
	}
	return false
}
