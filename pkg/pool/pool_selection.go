package pool

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strings"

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
	if decision != nil && decision.SelectedAccount != nil {
		cp := store.SnapshotAccount(*decision.SelectedAccount)
		decision.SelectedAccount = &cp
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
	routingID := pipe.routingID
	family := pipe.family
	minPercent := pipe.minPercent
	selectorStrategy := pipe.selectorStrategy()
	candidates := pipe.candidates

	// 仅 STICKY_SESSION 对主会话复用绑定；ROUND_ROBIN 仅子代理跟随父会话，
	// 主会话必须每次参与 SWRR，绝不能被粘性绑定劫持（对齐 CMP）。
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

	// 3. 策略决策与 HALF_OPEN 单探针租约原子抢占
	selector := p.activeSelector(selectorStrategy)
	p.setSelectorThreshold(model.StrategyStickySession, minPercent)
	p.setSelectorThreshold(selectorStrategy, minPercent)

	var finalDecision *model.AccountSelectionDecision
	for len(candidates) > 0 {
		selectorCtx := dCtx
		selectorCtx.ModelID = routingID
		selectorCtx.PreserveStickyOnModelMismatch = preserveSticky
		decision, err := selector.SelectAccount(ctx, candidates, quotas, selectorCtx)
		if err != nil || decision == nil || decision.SelectedAccount == nil {
			// 策略违反契约（返回错误或无决策）时不能静默取第一个候选冒充策略投票：
			// 那会让策略实现的 bug 表现为「正常出号」，Strategy 字段却仍标注原策略，
			// 日志与归因都会失真。这里记录后交回上层走 nil / 预检诊断路径。
			log.Printf("[AccountPool] selector %s returned no decision (err=%v); aborting election", selectorStrategy, err)
			return nil, nil
		}

		chosenID := decision.SelectedAccount.ID
		if p.reserveDecision(decision, family) {
			decision.Strategy = selectorStrategy
			if pipe.dispatchActive {
				decision.Reason = formatModelDispatchReason(decision.Reason, pipe.dispatchComment, selectorStrategy)
			}
			finalDecision = decision
			break
		}

		// 选中账号处于 HALF_OPEN 且单探针已被并发抢占，剔除该账号并在剩余候选集中降级选择
		rem := make([]model.AccountInfo, 0, len(candidates)-1)
		for _, c := range candidates {
			if c.ID != chosenID {
				rem = append(rem, c)
			}
		}
		candidates = rem
	}

	if finalDecision == nil || finalDecision.SelectedAccount == nil {
		return nil, nil
	}

	return finalDecision, nil
}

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

func (r selectionPipelineResult) selectorStrategy() model.AccountSelectionStrategy {
	return r.activeStrategy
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

	host := ResolveHostAccount(allAccounts, *dCtx)
	if host == nil && dCtx.HostAccountID == "" && strings.TrimSpace(dCtx.HostAccountEmail) == "" {
		host = InferHostAccount(allAccounts)
	}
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
		if !isRetry {
			p.selectors.ClearAll()
			chosen := host
			if chosen == nil {
				chosen = &allAccounts[0]
			}
			if dispatchActive && !isAuxiliaryOrInternalModel(*dCtx) {
				if allowed, _ := singleAccountAllowedByModelPriority(*chosen, allAccounts, quotas, *dCtx, relayCfg); !allowed {
					return selectionPipelineResult{err: ErrRoutingDenied}
				}
			}
			reason := "Single account; scheduling admission enforced"
			if dispatchActive {
				_, comment := singleAccountAllowedByModelPriority(*chosen, allAccounts, quotas, *dCtx, relayCfg)
				reason = formatModelDispatchReason(reason, comment, activeStrategy)
			}
			decision := &model.AccountSelectionDecision{
				SelectedAccount: chosen,
				Strategy:        activeStrategy,
				IsRelayed:       false,
				Reason:          reason,
			}
			if accountFailed(chosen.ID, *dCtx) || !p.reserveDirectDecision(decision, dCtx.ModelID, quotas) {
				return selectionPipelineResult{err: ErrRoutingDenied}
			}
			return selectionPipelineResult{decision: decision}
		}
		if host != nil && !accountFailed(host.ID, *dCtx) {
			if dispatchActive && !isAuxiliaryOrInternalModel(*dCtx) {
				if allowed, _ := singleAccountAllowedByModelPriority(*host, allAccounts, quotas, *dCtx, relayCfg); !allowed {
					return selectionPipelineResult{err: ErrRoutingDenied}
				}
			}
			reason := "Single account; keep admitted host account"
			if dispatchActive {
				_, comment := singleAccountAllowedByModelPriority(*host, allAccounts, quotas, *dCtx, relayCfg)
				reason = formatModelDispatchReason(reason, comment, activeStrategy)
			}
			decision := &model.AccountSelectionDecision{
				SelectedAccount: host,
				Strategy:        activeStrategy,
				IsRelayed:       false,
				Reason:          reason,
			}
			if !p.reserveDirectDecision(decision, dCtx.ModelID, quotas) {
				return selectionPipelineResult{err: ErrRoutingDenied}
			}
			return selectionPipelineResult{decision: decision}
		}
		return selectionPipelineResult{}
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

	allowRelaxed := activeStrategy == model.StrategyStickySession || activeStrategy == model.StrategyRoundRobin
	candidates := filterEligibleCandidates(
		allAccounts,
		quotas,
		*dCtx,
		relayCfg,
		p.cooldownTracker,
		p.circuitBreaker,
		allowRelaxed,
		activeStrategy != model.StrategyResetFirst,
	)
	if allowRelaxed {
		candidates = filterCandidatesWithKnownQuota(candidates, quotas)
		candidates = prioritizeHostCandidate(candidates, dCtx.HostAccountID)
	}
	if len(candidates) == 0 {
		if allowRelaxed {
			if fallback := p.selectLastGaspFallback(host, allAccounts, quotas, family, relayCfg, *dCtx); fallback != nil {
				return selectionPipelineResult{decision: fallback}
			}
		}
		return selectionPipelineResult{}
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

// SelectControlPlaneAccount 控制面请求（loadCodeAssist / fetchUserInfo 等）的出口账号选择。
// 与 CMP getActiveServingAccountForControlPlane 对齐：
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

	host := ResolveHostAccount(allAccounts, dCtx)
	if host == nil && dCtx.HostAccountID == "" && strings.TrimSpace(dCtx.HostAccountEmail) == "" {
		host = InferHostAccount(allAccounts)
	}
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

// selectLastGaspFallback 绝境保底（榨干模式），与 CMP selectLastGaspFallbackAccount 对齐：
//  1. 优先宿主主号仍有 5h 余额且未被限流；
//  2. 否则在备用号中挑选 5h 剩余比例最大者；
//  3. 全池 5h 余额为零/全部限流时返回 nil，绝不强行使用耗尽账号。
func (p *AccountPool) selectLastGaspFallback(
	host *model.AccountInfo,
	allAccounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	family string,
	cfg model.AccountPoolRelayConfig,
	dCtx model.AccountDecisionContext,
) *model.AccountSelectionDecision {
	return p.selectLastGaspFallbackSubset(host, allAccounts, quotas, family, cfg, dCtx, nil)
}

func (p *AccountPool) selectLastGaspFallbackSubset(
	host *model.AccountInfo,
	allAccounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	family string,
	cfg model.AccountPoolRelayConfig,
	dCtx model.AccountDecisionContext,
	subsetIDs map[string]bool,
) *model.AccountSelectionDecision {
	// Exclude before any fallback candidate can acquire a half-open reservation.
	allAccounts = excludeFailedAccounts(allAccounts, dCtx)
	routingID, valid := routingModelID(allAccounts, quotas, dCtx.ModelID)
	if !valid {
		return nil
	}
	quotaFamily := ResolveQuotaFamily(routingID)
	hostID := ""
	if host != nil {
		hostID = host.ID
	}
	// 绝境保底沿用统一准入的 Stage 1–3 与排除名单，额度门槛放宽为「5h 仍有余量」。
	opts := AdmissionOptions{
		ModelID:            dCtx.ModelID,
		RoutingModelID:     routingID,
		QuotaFamily:        quotaFamily,
		HostAccountID:      hostID,
		ActiveHostMap:      buildActiveHostAccountMap(dCtx.ActiveHostIDs, true),
		ExcludedMap:        buildExcludedAccountMap(cfg.ExcludedAccountIDs),
		PoolQuotas:         quotas,
		Tracker:            p.cooldownTracker,
		Breaker:            p.circuitBreaker,
		ExcludeActiveHosts: true,
	}
	usableSnapshot := func(acc model.AccountInfo, requireRefresh bool) (*model.AccountQuotaSnapshot, bool) {
		if subsetIDs != nil && !subsetIDs[acc.ID] {
			return nil, false
		}
		if accountFailed(acc.ID, dCtx) {
			return nil, false
		}
		if requireRefresh && strings.TrimSpace(acc.Tokens.RefreshToken) == "" {
			return nil, false
		}
		res := EvaluateAccountAdmission(acc, opts)
		if !res.PassedStage3 || res.Rejection == AdmissionRejectedExcluded {
			return nil, false
		}
		return res.Snapshot, HasFiveHourQuotaRemaining(res.Snapshot, quotaFamily, false)
	}

	activeStrategy := effectivePoolStrategy(cfg, p.GetStrategy())

	if host != nil {
		if _, ok := usableSnapshot(*host, false); ok {
			decision := &model.AccountSelectionDecision{
				SelectedAccount: host,
				Strategy:        activeStrategy,
				IsRelayed:       false,
				Reason:          "Last-gasp fallback to host account with remaining 5h quota",
			}
			if p.reserveDecision(decision, quotaFamily) {
				return decision
			}
		}
	}

	type fallbackCandidate struct {
		account  model.AccountInfo
		fraction float64
	}
	var fallbackCandidates []fallbackCandidate
	for i := range allAccounts {
		acc := &allAccounts[i]
		if host != nil && acc.ID == host.ID {
			continue
		}
		snap, ok := usableSnapshot(*acc, true)
		if !ok {
			continue
		}
		frac := FiveHourFraction(snap, quotaFamily)
		if quotaFamily == model.QuotaGroupGeminiArgon && len(FamilyFiveHourQuotas(snap, quotaFamily)) == 0 {
			if w := FamilyWeeklyQuota(snap, quotaFamily); w != nil {
				frac = w.RemainingFraction
			}
		}
		fallbackCandidates = append(fallbackCandidates, fallbackCandidate{
			account:  *acc,
			fraction: frac,
		})
	}
	if len(fallbackCandidates) == 0 {
		return nil
	}

	// 备选按剩余额度比例从大到小稳定排序；若首选处于 HALF_OPEN 且单探针已被并发抢占，
	// 顺延尝试次优备用号，避免单次抢占失败导致绝境保底直接弃权。
	slices.SortStableFunc(fallbackCandidates, func(a, b fallbackCandidate) int {
		if a.fraction != b.fraction {
			if a.fraction > b.fraction {
				return -1
			}
			return 1
		}
		return strings.Compare(a.account.ID, b.account.ID)
	})

	for i := range fallbackCandidates {
		cand := &fallbackCandidates[i].account
		decision := &model.AccountSelectionDecision{
			SelectedAccount: cand,
			Strategy:        activeStrategy,
			IsRelayed:       true,
			Reason:          "Last-gasp fallback to backup with largest remaining 5h quota",
		}
		if p.reserveDecision(decision, quotaFamily) {
			return decision
		}
	}
	return nil
}

// prioritizeHostCandidate 将 effective host 移到候选首位。
// 对齐 CMP getHealthyRoutingPool：宿主主号优先加入健康池，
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
// 对齐 CMP getHealthyRoutingPool 的 hasFiveHourQuotaRemaining 语义；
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
// 与 CMP handle429AndSelectNext 对齐：排除失败账号、清理其会话绑定，再交给当前策略重新选举。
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
	routingID := pipe.routingID
	family := pipe.family
	minPercent := pipe.minPercent
	selectorStrategy := pipe.selectorStrategy()
	candidates := pipe.candidates

	preserveSticky := false
	if bindings, ok := p.selectors.Get(model.StrategyStickySession).(selectorSessionBindings); ok && dCtx.SessionID != "" {
		effectiveSessionID := dCtx.SessionID
		if dCtx.IsSubagent && dCtx.ParentSessionID != "" {
			effectiveSessionID = dCtx.ParentSessionID
		}
		if boundID, boundOK := bindings.GetBoundAccount(effectiveSessionID, family); boundOK && boundID != failedAccountID {
			inCandidates := false
			for _, c := range candidates {
				if c.ID == boundID {
					inCandidates = true
					break
				}
			}
			if !inCandidates {
				preserveSticky = p.isAccountStickyEligibleExceptModel(
					boundID, allAccounts, quotas, dCtx, pipe.relayCfg, family, minPercent, strategyAllowsRelaxed(selectorStrategy),
				)
			}
		}
	}

	selector := p.activeSelector(selectorStrategy)
	p.setSelectorThreshold(model.StrategyStickySession, minPercent)
	p.setSelectorThreshold(selectorStrategy, minPercent)

	for len(candidates) > 0 {
		selectorCtx := dCtx
		selectorCtx.ModelID = routingID
		selectorCtx.PreserveStickyOnModelMismatch = preserveSticky
		decision, err := selector.SelectNextAfterFailure(ctx, failedAccountID, candidates, quotas, selectorCtx)
		if err != nil || decision == nil || decision.SelectedAccount == nil {
			return nil, nil
		}
		chosenID := decision.SelectedAccount.ID
		if !accountFailed(chosenID, dCtx) && p.reserveDecision(decision, family) {
			decision.Strategy = selectorStrategy
			if pipe.dispatchActive {
				decision.Reason = formatModelDispatchReason(decision.Reason, pipe.dispatchComment, selectorStrategy)
			}
			return decision, nil
		}
		remaining := make([]model.AccountInfo, 0, len(candidates))
		for _, candidate := range candidates {
			if candidate.ID != chosenID {
				remaining = append(remaining, candidate)
			}
		}
		if len(remaining) == len(candidates) {
			return nil, nil
		}
		candidates = remaining
	}
	return nil, nil
}
