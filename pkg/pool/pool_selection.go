package pool

import (
	"context"
	"fmt"
	"log"
	"slices"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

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

func cloneSelectedDecision(decision *model.AccountSelectionDecision) *model.AccountSelectionDecision {
	if decision != nil {
		decision.SelectedAccount = cloneSelectedAccountPtr(decision.SelectedAccount)
	}
	return decision
}

func cloneSelectedAccountPtr(acc *model.AccountInfo) *model.AccountInfo {
	if acc == nil {
		return nil
	}
	cp := store.SnapshotAccount(*acc)
	return &cp
}

// SelectAccountWithContext Clean Architecture 标准调度决策核心入口
func (p *AccountPool) SelectAccountWithContext(
	ctx context.Context,
	dCtx model.AccountDecisionContext,
) (*model.AccountSelectionDecision, error) {
	decision, err := p.selectAccountWithContext(ctx, dCtx)
	if decision != nil && decision.SelectedAccount != nil &&
		(decision.Strategy == model.StrategyStickySession || decision.Strategy == model.StrategyRoundRobin || decision.IsRelayed) {
		p.ScheduleRuntimeStateSave()
	}
	return cloneSelectedDecision(decision), err
}

func (p *AccountPool) selectAccountWithContext(
	ctx context.Context,
	dCtx model.AccountDecisionContext,
) (*model.AccountSelectionDecision, error) {
	p.mu.RLock()
	accStore := p.accountStore
	p.mu.RUnlock()

	if accStore == nil {
		return nil, fmt.Errorf("account store is nil")
	}

	allAccounts := accStore.AccountsSnapshotReadOnly()
	if len(allAccounts) == 0 {
		return nil, nil
	}
	if host, disabled := p.disabledHostAccount(allAccounts, dCtx); disabled {
		return disabledHostDecision(host)
	}
	quotas := p.getQuotas()
	parentID := dCtx.ParentSessionID
	if parentID == "" && dCtx.SessionID != "" {
		parentID = p.resolveParentSessionID(dCtx.SessionID)
	}
	isSubagent := dCtx.IsSubagent || parentID != ""
	dCtx.IsSubagent, dCtx.ParentSessionID = isSubagent, parentID
	if len(dCtx.PoolAccountIDs) == 0 {
		dCtx.PoolAccountIDs = accountIDs(allAccounts)
	}
	effectiveSessionID := dCtx.SessionID
	if isSubagent && parentID != "" {
		effectiveSessionID = parentID
	}

	p.selectorMu.Lock()
	defer p.selectorMu.Unlock()

	pipe := p.prepareSelectionPipeline(allAccounts, quotas, &dCtx, false)
	if pipe.err != nil || pipe.decision != nil || len(pipe.candidates) == 0 {
		return pipe.decision, pipe.err
	}
	host := pipe.host
	family := pipe.family
	minPercent := pipe.minPercent
	selectorStrategy := pipe.activeStrategy
	candidates := pipe.candidates

	// 仅 STICKY_SESSION 对主会话复用绑定；ROUND_ROBIN 仅子代理跟随父会话，
	// 主会话必须每次参与 SWRR，绝不能被粘性绑定劫持。
	useStickyAffinity := selectorStrategy == model.StrategyStickySession
	followParentForRoundRobin := selectorStrategy == model.StrategyRoundRobin && isSubagent

	// 2. 粘性会话复用检测（含子代理继承父绑定）
	preserveSticky := false
	bindings, _ := p.selectors.Get(model.StrategyStickySession).(selectorSessionBindings)
	if bindings != nil && effectiveSessionID != "" && (useStickyAffinity || followParentForRoundRobin) {
		lookupID := effectiveSessionID
		isInherited := false
		if isSubagent && parentID != "" {
			if _, ok := bindings.GetBoundAccount(parentID, family); ok {
				lookupID = parentID
				isInherited = true
			}
		}

		if boundID, ok := bindings.GetBoundAccount(lookupID, family); ok {
			matchedBound := false
			for _, c := range candidates {
				if c.ID == boundID {
					matchedBound = true
					reservation, admitted := p.circuitBreaker.AcquireLease(c.ID, family)
					if admitted {
						reason := "Reused sticky session binding"
						if isInherited {
							reason = "Inherited parent sticky session binding: " + lookupID
						}
						if pipe.dispatchActive {
							reason = formatModelDispatchReason(reason, pipe.dispatchComment, selectorStrategy)
						}
						return &model.AccountSelectionDecision{
							SelectedAccount: &c,
							Strategy:        selectorStrategy,
							IsRelayed:       IsRelayedAccount(&c, host),
							Reason:          reason,
							Reservation:     reservation,
						}, nil
					}
					break
				}
			}
			if !matchedBound {
				preserveSticky = p.isAccountStickyEligibleExceptModel(
					boundID, allAccounts, quotas, dCtx, pipe.relayCfg, family, minPercent, strategyAllowsRelaxed(selectorStrategy),
				)
			}
		}
	}

	return p.electAndReserve(ctx, pipe, quotas, dCtx, preserveSticky, nil), nil
}

// SelectControlPlaneAccount 控制面请求（loadCodeAssist / fetchUserInfo 等）的出口账号选择。
//   - relay 关闭或单账号时直接使用宿主主号；
//   - 宿主主号被限流时，优先复用当前故障转移代跑账号；
//   - 否则保持宿主主号，不参与轮询切号。
func (p *AccountPool) SelectControlPlaneAccount(dCtx model.AccountDecisionContext) (*model.AccountInfo, bool) {
	acc, relayed := p.selectControlPlaneAccount(dCtx)
	return cloneSelectedAccountPtr(acc), relayed
}

func (p *AccountPool) selectControlPlaneAccount(dCtx model.AccountDecisionContext) (*model.AccountInfo, bool) {
	p.mu.RLock()
	accStore := p.accountStore
	p.mu.RUnlock()
	if accStore == nil {
		return nil, false
	}

	allAccounts := accStore.AccountsSnapshotReadOnly()
	if len(allAccounts) == 0 {
		return nil, false
	}
	if host, disabled := p.disabledHostAccount(allAccounts, dCtx); disabled {
		return host, false
	}

	host := resolveSelectionHost(allAccounts, dCtx)
	if host == nil {
		return nil, false
	}

	quotas := p.getQuotas()
	p.selectorMu.Lock()
	defer p.selectorMu.Unlock()
	cfg := p.getRelayConfigForAccounts(allAccounts)
	if !cfg.Enabled {
		p.selectors.ClearAll()
		return resolveDisabledHost(allAccounts, dCtx), false
	}
	if len(allAccounts) < 2 {
		return host, false
	}

	minPercent := effectiveCandidateMinPercent(cfg.CandidateMinPercent)
	p.cooldownTracker.CleanRecovered(quotas, minPercent)

	// 宿主主号未受限时保持主号，不切换。
	hostBlocked := p.cooldownTracker.IsCoolingDown(host.ID) ||
		!p.circuitBreaker.CanAcquireLease(host.ID, "gemini", true) ||
		!p.circuitBreaker.CanAcquireLease(host.ID, "claude", true)
	if !hostBlocked {
		return host, false
	}

	family := ResolveQuotaFamily(dCtx.ModelID)

	effectiveStrategy := effectivePoolStrategy(cfg, p.GetStrategy())
	p.syncBindingStrategyForDispatch(effectiveStrategy, isModelDispatchEnabled(cfg))

	// 控制面模型可能未指定，按当前策略优先，再按注册顺序尝试其它 serving 能力。
	servingID := p.selectors.FindServingAccount(effectiveStrategy, host.ID, family, "gemini", "claude", "default")
	if servingID != "" {
		for i := range allAccounts {
			if allAccounts[i].ID == servingID {
				return &allAccounts[i], true
			}
		}
	}

	return host, false
}

// prioritizeHostCandidate 将 effective host 移到候选首位。
// 宿主主号优先加入健康池，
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

// filterCandidatesWithKnownQuota 在已有配额数据时，剔除尚未拿到快照的账号。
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
// 排除失败账号、清理其会话绑定，再交给当前策略重新选举。
func (p *AccountPool) SelectNextAfterFailure(
	ctx context.Context,
	failedAccountID string,
	dCtx model.AccountDecisionContext,
) (*model.AccountSelectionDecision, error) {
	decision, err := p.selectNextAfterFailure(ctx, failedAccountID, dCtx)
	if decision != nil && decision.SelectedAccount != nil {
		p.ScheduleRuntimeStateSave()
	}
	return cloneSelectedDecision(decision), err
}

func (p *AccountPool) selectNextAfterFailure(
	ctx context.Context,
	failedAccountID string,
	dCtx model.AccountDecisionContext,
) (*model.AccountSelectionDecision, error) {
	if _, disabled := p.disabledHostAccount(nil, model.AccountDecisionContext{}); disabled {
		return nil, nil
	}
	if failedAccountID != "" {
		dCtx.FailedAccountIDs = append(slices.Clone(dCtx.FailedAccountIDs), failedAccountID)
	}
	p.mu.RLock()
	accStore := p.accountStore
	p.mu.RUnlock()

	if accStore == nil {
		return nil, fmt.Errorf("account store is nil")
	}
	allAccounts := accStore.AccountsSnapshotReadOnly()
	if len(allAccounts) == 0 {
		return nil, nil
	}

	quotas := p.getQuotas()
	if dCtx.ParentSessionID == "" && dCtx.SessionID != "" {
		dCtx.ParentSessionID = p.resolveParentSessionID(dCtx.SessionID)
	}
	dCtx.IsSubagent = dCtx.IsSubagent || dCtx.ParentSessionID != ""
	dCtx.PoolAccountIDs = accountIDs(allAccounts)

	p.selectorMu.Lock()
	defer p.selectorMu.Unlock()

	pipe := p.prepareSelectionPipeline(allAccounts, quotas, &dCtx, true)
	if pipe.err != nil || pipe.decision != nil || len(pipe.candidates) == 0 {
		return pipe.decision, pipe.err
	}
	family := pipe.family
	minPercent := pipe.minPercent
	selectorStrategy := pipe.activeStrategy
	candidates := pipe.candidates

	preserveSticky := false
	if bindings, ok := p.selectors.Get(model.StrategyStickySession).(selectorSessionBindings); ok && dCtx.SessionID != "" {
		effectiveSessionID := dCtx.SessionID
		if dCtx.IsSubagent && dCtx.ParentSessionID != "" {
			effectiveSessionID = dCtx.ParentSessionID
		}
		if boundID, boundOK := bindings.GetBoundAccount(effectiveSessionID, family); boundOK && boundID != failedAccountID {
			if findAccountByID(candidates, boundID) == nil {
				preserveSticky = p.isAccountStickyEligibleExceptModel(
					boundID, allAccounts, quotas, dCtx, pipe.relayCfg, family, minPercent, strategyAllowsRelaxed(selectorStrategy),
				)
			}
		}
	}

	return p.electAndReserve(ctx, pipe, quotas, dCtx, preserveSticky, &failedAccountID), nil
}

// electAndReserve runs under selectorMu. A retry, even with an empty failed ID,
// must use the retry selector and must never reserve a failed candidate.
func (p *AccountPool) electAndReserve(ctx context.Context, pipe selectionPipelineResult, quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext, preserveSticky bool, retryID *string,
) *model.AccountSelectionDecision {
	strategy := pipe.activeStrategy
	selector := p.activeSelector(strategy)
	p.setSelectorThreshold(model.StrategyStickySession, pipe.minPercent)
	p.setSelectorThreshold(strategy, pipe.minPercent)
	dCtx.ModelID = pipe.routingID
	dCtx.PreserveStickyOnModelMismatch = preserveSticky
	candidates := pipe.candidates
	for len(candidates) > 0 {
		var decision *model.AccountSelectionDecision
		var err error
		if retryID == nil {
			decision, err = selector.SelectAccount(ctx, candidates, quotas, dCtx)
		} else {
			decision, err = selector.SelectNextAfterFailure(ctx, *retryID, candidates, quotas, dCtx)
		}
		if err != nil || decision == nil || decision.SelectedAccount == nil {
			if retryID == nil {
				log.Printf("[AccountPool] selector %s returned no decision (err=%v); aborting election", strategy, err)
			}
			return nil
		}
		id := decision.SelectedAccount.ID
		if (retryID == nil || !accountFailed(id, dCtx)) && p.reserveDecision(decision, pipe.family) {
			decision.Strategy = strategy
			if pipe.dispatchActive {
				decision.Reason = formatModelDispatchReason(decision.Reason, pipe.dispatchComment, strategy)
			}
			return decision
		}
		remaining := accountsWithoutID(candidates, id)
		if retryID != nil && len(remaining) == len(candidates) {
			return nil
		}
		candidates = remaining
	}
	return nil
}
