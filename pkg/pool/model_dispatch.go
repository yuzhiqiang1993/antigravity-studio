package pool

import (
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// isFamilyLevelModelID 判断输入标识是否仅为模型族/调度组名称而非具体模型。
func isFamilyLevelModelID(raw string) bool {
	norm := strings.ToLower(model.NormalizeModelID(raw))
	return norm == "" || norm == "gemini" || norm == "claude" || norm == model.QuotaGroupGeminiArgon
}

// isAuxiliaryOrInternalModel 判定请求是否属于后台辅助任务或内部非对话模型。
func isAuxiliaryOrInternalModel(dCtx model.AccountDecisionContext) bool {
	if dCtx.IsAuxiliaryTask {
		return true
	}
	lower := strings.ToLower(model.NormalizeModelID(dCtx.ModelID))
	return strings.HasPrefix(lower, "tab_") ||
		strings.HasPrefix(lower, "chat_") ||
		strings.HasPrefix(lower, "internal_")
}

// resolveEffectiveSeriesKey 将请求模型或占位符归约为逻辑模型系列键（如 claude-opus-4-6）。
func resolveEffectiveSeriesKey(rawModelID, routingModelID string, snap *model.AccountQuotaSnapshot) string {
	candidates := []string{routingModelID, rawModelID}
	if snap != nil {
		if resolved, ok := accountRoutingModelID(snap, rawModelID); ok && resolved != "" {
			candidates = append([]string{resolved}, candidates...)
		}
	}
	if reg := store.DefaultOfficialIdentityRegistry(); reg != nil {
		for _, cand := range candidates {
			if canon, ok := reg.LookupPlaceholder(cand); ok && canon != "" {
				if key := model.ModelSeriesKey(canon); key != "" {
					return key
				}
			}
			if canon, ok := reg.ResolveCanonicalID(cand); ok && canon != "" {
				if key := model.ModelSeriesKey(canon); key != "" {
					return key
				}
			}
		}
	}
	for _, cand := range candidates {
		norm := model.NormalizeModelID(cand)
		if norm == "" || isPlaceholderModelID(norm) {
			continue
		}
		if key := model.ModelSeriesKey(norm); key != "" {
			return key
		}
	}
	return model.ModelSeriesKey(rawModelID)
}

func resolveEffectiveSeriesKeyForPool(
	rawModelID string,
	routingModelID string,
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
) string {
	id := model.NormalizeModelID(rawModelID)
	var matchedSnap *model.AccountQuotaSnapshot
	if len(quotas) > 0 {
		for _, acc := range accounts {
			if s, ok := quotas[acc.ID]; ok {
				if _, matched := matchedRoutingModelID(&s, id, true); matched {
					cp := s
					matchedSnap = &cp
					break
				}
			}
		}
	}
	return resolveEffectiveSeriesKey(rawModelID, routingModelID, matchedSnap)
}

func isPlaceholderModelID(norm string) bool {
	return strings.HasPrefix(strings.ToUpper(norm), "MODEL_PLACEHOLDER_")
}

// resolvePreferredAccountsForModel 解析当前请求模型是否命中「模型优先账号」规则，
// 返回规范化后的优先账号 ID 集合与命中标记；模型族级探测与未配置模型返回 (_, false)。
func resolvePreferredAccountsForModel(
	allAccounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	rawModelID string,
	routingModelID string,
	cfg model.AccountPoolRelayConfig,
) (map[string]bool, bool) {
	if len(cfg.ModelPreferredAccounts) == 0 || isFamilyLevelModelID(rawModelID) {
		return nil, false
	}
	seriesKey := resolveEffectiveSeriesKeyForPool(rawModelID, routingModelID, allAccounts, quotas)
	if seriesKey == "" {
		return nil, false
	}
	ids := cfg.PreferredAccountsForModel(seriesKey)
	if len(ids) == 0 && len(quotas) > 0 {
		for _, acc := range allAccounts {
			snap, ok := quotas[acc.ID]
			if !ok {
				continue
			}
			if equiv, matched := ResolveAccountEquivalentModel(&snap, rawModelID, quotas); matched {
				if altKey := model.ModelSeriesKey(equiv.ID); altKey != "" && altKey != seriesKey {
					if altIDs := cfg.PreferredAccountsForModel(altKey); len(altIDs) > 0 {
						ids = altIDs
						break
					}
				}
			}
		}
	}
	if len(ids) == 0 {
		return nil, false
	}
	preferred := make(map[string]bool, len(ids))
	for _, id := range ids {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			preferred[trimmed] = true
		}
	}
	if len(preferred) == 0 {
		return nil, false
	}
	return preferred, true
}

func isModelDispatchEnabled(cfg model.AccountPoolRelayConfig) bool {
	return cfg.IsModelDispatchActive() || (cfg.Enabled && cfg.Strategy == model.StrategyModelDispatch)
}

func effectivePoolStrategy(cfg model.AccountPoolRelayConfig, runtimeFallback model.AccountSelectionStrategy) model.AccountSelectionStrategy {
	strategy := model.AccountSelectionStrategy(strings.ToUpper(strings.TrimSpace(string(cfg.Strategy))))
	if strategy == "" {
		strategy = model.AccountSelectionStrategy(strings.ToUpper(strings.TrimSpace(string(runtimeFallback))))
	}
	if strategy == model.StrategyModelDispatch {
		return cfg.EffectiveModelDispatchFallbackStrategy()
	}
	if strategy == "" {
		return model.StrategyFailoverRelay
	}
	return strategy
}

func strategyAllowsRelaxed(strategy model.AccountSelectionStrategy) bool {
	return strategy == model.StrategyStickySession || strategy == model.StrategyRoundRobin
}

func singleAccountAllowedByModelPriority(
	single model.AccountInfo,
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext,
	cfg model.AccountPoolRelayConfig,
) (allowed bool, comment string) {
	preferred, hasRule := resolvePreferredAccountsForModel(accounts, quotas, dCtx.ModelID, dCtx.ModelID, cfg)
	if !hasRule {
		return true, "unconfigured"
	}
	if preferred[single.ID] {
		return true, "preferred"
	}
	if isAuxiliaryOrInternalModel(dCtx) {
		return true, "auxiliary-fallback"
	}
	if cfg.AllowModelPriorityFallback() {
		return true, "fallback-borrow"
	}
	return false, "fallback-blocked"
}

// modelDispatchPlan 描述「模型优先账号」生效时的候选收窄结果与兜底路径：
//   - 若请求模型未配置优先账号，直接按基础 4 选 1 策略调度；
//   - 若模型已配置优先账号，优先从健康且具备资格的优先账号中选号；
//   - 优先账号均不可用时，按 ModelPriorityFallback 决定是否借用其他账号兜底。
type modelDispatchPlan struct {
	candidates    []model.AccountInfo
	fallback      *model.AccountSelectionDecision
	routingID     string
	family        string
	minPercent    int
	usedRule      bool
	reasonComment string
}

func (p *AccountPool) prepareModelDispatchPipeline(
	allAccounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext,
	relayCfg model.AccountPoolRelayConfig,
	baseStrategy model.AccountSelectionStrategy,
	host *model.AccountInfo,
	ignorePolicy bool,
) modelDispatchPlan {
	p.syncBindingStrategyForDispatch(baseStrategy, true)

	activePoolAccounts := excludeFailedAccounts(allAccounts, dCtx)
	if len(activePoolAccounts) == 0 {
		return modelDispatchPlan{}
	}

	routingID, valid := routingModelID(activePoolAccounts, quotas, dCtx.ModelID)
	if !valid {
		return modelDispatchPlan{}
	}

	family := ResolveQuotaFamily(routingID)
	minPercent := effectiveCandidateMinPercent(relayCfg.CandidateMinPercent)
	p.cooldownTracker.CleanRecovered(quotas, minPercent)

	allowRelaxed := strategyAllowsRelaxed(baseStrategy)
	excludeActiveHosts := baseStrategy != model.StrategyResetFirst

	var preferredMap map[string]bool
	var hasRule bool
	if !ignorePolicy {
		preferredMap, hasRule = resolvePreferredAccountsForModel(allAccounts, quotas, dCtx.ModelID, routingID, relayCfg)
	}

	plan := modelDispatchPlan{routingID: routingID, family: family, minPercent: minPercent, usedRule: hasRule}
	if !hasRule {
		plan.reasonComment = "unconfigured"
		if ignorePolicy {
			plan.reasonComment = "auxiliary-fallback"
		}
		plan.candidates, plan.fallback = p.baseSelectionCandidates(allAccounts, quotas, dCtx, relayCfg, baseStrategy, host, family)
		return plan
	}
	opts := selectionAdmissionOptions(dCtx, relayCfg, quotas, routingID, p.cooldownTracker, p.circuitBreaker, allowRelaxed, excludeActiveHosts)
	allowFallback := relayCfg.AllowModelPriorityFallback()
	plan.candidates, plan.reasonComment = preferredDispatchCandidates(activePoolAccounts, preferredMap, opts, allowFallback)
	if len(plan.candidates) != 0 || !allowRelaxed {
		return plan
	}
	plan.fallback = p.selectLastGaspFallbackSubset(host, allAccounts, quotas, family, relayCfg, dCtx, preferredMap)
	if plan.fallback != nil {
		plan.reasonComment = "preferred-lastgasp"
		return plan
	}
	if allowFallback {
		others := buildNonPreferredAccountSet(allAccounts, preferredMap)
		if len(others) > 0 {
			plan.fallback = p.selectLastGaspFallbackSubset(host, allAccounts, quotas, family, relayCfg, dCtx, others)
			if plan.fallback != nil {
				plan.reasonComment = "fallback"
			}
		}
	}
	return plan
}

func preferredDispatchCandidates(activePoolAccounts []model.AccountInfo, preferredMap map[string]bool, opts AdmissionOptions, allowFallback bool) ([]model.AccountInfo, string) {
	allowRelaxed := !opts.StrictWeeklySelection
	var preferredStrict, fallbackStrict []model.AccountInfo
	var preferredRelaxed, fallbackRelaxed []model.AccountInfo
	for _, acc := range activePoolAccounts {
		res := EvaluateAccountAdmission(acc, opts)
		isPref := preferredMap[acc.ID]
		if res.Eligible {
			if isPref {
				preferredStrict = append(preferredStrict, acc)
			} else {
				fallbackStrict = append(fallbackStrict, acc)
			}
		}
		if allowRelaxed && res.PassedStage3 && !opts.ExcludedMap[acc.ID] && HasFiveHourQuotaRemaining(res.Snapshot, opts.QuotaFamily, false) {
			if isPref {
				preferredRelaxed = append(preferredRelaxed, acc)
			} else {
				fallbackRelaxed = append(fallbackRelaxed, acc)
			}
		}
	}

	normalizeBucket := func(list []model.AccountInfo) []model.AccountInfo {
		if !allowRelaxed || len(list) == 0 {
			return list
		}
		list = filterCandidatesWithKnownQuota(list, opts.PoolQuotas)
		return prioritizeHostCandidate(list, opts.HostAccountID)
	}

	preferredStrict = normalizeBucket(preferredStrict)
	fallbackStrict = normalizeBucket(fallbackStrict)
	preferredRelaxed = normalizeBucket(preferredRelaxed)
	fallbackRelaxed = normalizeBucket(fallbackRelaxed)

	if len(preferredStrict) > 0 {
		return preferredStrict, "preferred"
	}
	if allowFallback && len(fallbackStrict) > 0 {
		return fallbackStrict, "fallback-borrow"
	}
	if len(preferredRelaxed) > 0 {
		return preferredRelaxed, "preferred-relaxed"
	}
	if allowFallback && len(fallbackRelaxed) > 0 {
		return fallbackRelaxed, "fallback-borrow"
	}
	return nil, "exhausted"
}

func buildNonPreferredAccountSet(allAccounts []model.AccountInfo, preferredMap map[string]bool) map[string]bool {
	out := make(map[string]bool, len(allAccounts))
	for _, acc := range allAccounts {
		if !preferredMap[acc.ID] {
			out[acc.ID] = true
		}
	}
	return out
}

func formatModelDispatchReason(baseReason string, comment string, strategy model.AccountSelectionStrategy) string {
	if comment == "" || comment == "unconfigured" || comment == "default" {
		return baseReason
	}
	var prefix string
	switch comment {
	case "preferred":
		prefix = "[模型优先账号 · 优先]"
	case "preferred-relaxed":
		prefix = "[模型优先账号 · 优先保底]"
	case "preferred-lastgasp":
		prefix = "[模型优先账号 · 优先末位]"
	case "fallback-borrow":
		prefix = "[模型优先账号 · 借用兜底]"
	case "auxiliary-fallback":
		prefix = "[模型优先账号 · 辅助兜底]"
	case "fallback":
		prefix = "[模型优先账号 · 末位兜底]"
	default:
		prefix = "[模型优先账号 · " + comment + "]"
	}
	if baseReason == "" {
		return prefix + " via " + string(strategy)
	}
	return prefix + " " + baseReason
}

// isAccountStickyEligibleExceptModel 判断现有粘性绑定账号是否仍在池中且除当前模型权限/优先规则外仍健康，
// 以避免同族跨模型请求误把其它模型上的有效粘性绑定抹除。
func (p *AccountPool) isAccountStickyEligibleExceptModel(
	accountID string,
	allAccounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext,
	relayCfg model.AccountPoolRelayConfig,
	family string,
	minPercent int,
	allowRelaxed bool,
) bool {
	if accountID == "" || accountFailed(accountID, dCtx) {
		return false
	}
	for _, acc := range allAccounts {
		if acc.ID != accountID {
			continue
		}
		if buildExcludedAccountMap(relayCfg.ExcludedAccountIDs)[acc.ID] {
			return false
		}
		snap := snapshotForAccount(quotas, acc.ID)
		if !passStage2Credential(acc, snap) {
			return false
		}
		if p.cooldownTracker != nil && p.cooldownTracker.IsCoolingDown(acc.ID, family) {
			return false
		}
		if p.circuitBreaker != nil && !p.circuitBreaker.CanAcquireLease(acc.ID, family, true) {
			return false
		}
		nowSec := time.Now().Unix()
		if allowRelaxed {
			return isEligibleForHealthyRoutingPool(snap, family, minPercent, nowSec) ||
				HasFiveHourQuotaRemaining(snap, family, false)
		}
		return IsEligibleForWeeklyResetSelection(snap, family, minPercent, nowSec)
	}
	return false
}
