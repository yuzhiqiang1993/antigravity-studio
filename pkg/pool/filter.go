package pool

import (
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ResolveModelFamily 将模型名称标准化映射至模型族 ("claude" 或 "gemini")
func ResolveModelFamily(modelID string) string {
	lower := strings.ToLower(modelID)
	switch {
	case strings.Contains(lower, "claude") ||
		strings.Contains(lower, "anthropic") ||
		strings.Contains(lower, "gpt") ||
		strings.Contains(lower, "3p") ||
		strings.Contains(lower, "sonnet") ||
		strings.Contains(lower, "opus") ||
		strings.Contains(lower, "haiku"):
		return "claude"

	case strings.Contains(lower, "gemini") ||
		strings.Contains(lower, "gemma") ||
		strings.Contains(lower, "gecko"):
		return "gemini"

	default:
		return "gemini"
	}
}

// passModelSupport requires account-specific evidence for an exact official model.
// Family-only IDs are internal quota/dashboard queries, not concrete model permissions.
func passModelSupport(snap *model.AccountQuotaSnapshot, modelID string, poolQuotas ...map[string]model.AccountQuotaSnapshot) bool {
	id := model.NormalizeModelID(modelID)
	routingID, valid := accountRoutingModelID(snap, id)
	if !valid {
		return false
	}
	if ResolveQuotaFamily(routingID) == model.QuotaGroupGeminiArgon {
		return passArgonModelSupport(snap, id, poolQuotas...)
	}
	if id == "" || id == "claude" || id == "gemini" {
		return true
	}
	if snap == nil || snap.IsForbidden || snap.IsError {
		return false
	}
	found := false
	for _, q := range snap.Models {
		if !modelQuotaMatches(q, id) {
			continue
		}
		// Conflicting alias entries must not override an explicit denial.
		if q.Disabled {
			return false
		}
		found = true
	}
	return found
}

func modelQuotaMatches(q model.ModelQuotaInfo, id string) bool {
	return model.NormalizeModelID(q.ID) == id ||
		(q.RuntimeModelID != "" && model.NormalizeModelID(q.RuntimeModelID) == id)
}

// matchedRoutingModelID resolves only explicit account catalog/runtime identities.
// Conflicting mappings are rejected rather than choosing by map iteration order.
func matchedRoutingModelID(snap *model.AccountQuotaSnapshot, id string, includeDisabled bool) (string, bool) {
	resolved, found := "", false
	if snap != nil {
		for _, q := range snap.Models {
			if (!includeDisabled && q.Disabled) || !modelQuotaMatches(q, id) {
				continue
			}
			catalogID := model.NormalizeModelID(q.ID)
			if found && resolved != catalogID {
				return "", true
			}
			resolved, found = catalogID, true
		}
	}
	return resolved, found
}

func accountRoutingModelID(snap *model.AccountQuotaSnapshot, modelID string) (string, bool) {
	id := model.NormalizeModelID(modelID)
	if resolved, found := matchedRoutingModelID(snap, id, true); found {
		return resolved, resolved != ""
	}
	return id, true
}

func routingModelID(accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, modelID string) (string, bool) {
	id := model.NormalizeModelID(modelID)
	resolved, found := "", false
	for _, account := range accounts {
		snap, ok := quotas[account.ID]
		if !ok || !passStage2Credential(account, &snap) {
			continue
		}
		candidate, matches := matchedRoutingModelID(&snap, id, false)
		if !matches {
			continue
		}
		if candidate == "" || (found && candidate != resolved) {
			return "", false
		}
		resolved, found = candidate, true
	}
	if found {
		return resolved, true
	}
	return id, true
}

// FilterEligibleCandidates 执行四级过滤流水线并支持降级兜底。
func FilterEligibleCandidates(
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext,
	cfg model.AccountPoolRelayConfig,
	tracker *CooldownTracker,
	breaker *AccountCircuitBreaker,
) []model.AccountInfo {
	return filterEligibleCandidates(accounts, quotas, dCtx, cfg, tracker, breaker, true, true)
}

func accountFailed(accountID string, dCtx model.AccountDecisionContext) bool {
	return slices.Contains(dCtx.FailedAccountIDs, accountID)
}

func excludeFailedAccounts(accounts []model.AccountInfo, dCtx model.AccountDecisionContext) []model.AccountInfo {
	if len(dCtx.FailedAccountIDs) == 0 {
		return accounts
	}
	remaining := make([]model.AccountInfo, 0, len(accounts))
	for _, account := range accounts {
		if !accountFailed(account.ID, dCtx) {
			remaining = append(remaining, account)
		}
	}
	return remaining
}

// filterEligibleCandidates 按策略选择是否允许阈值降级与排除其它宿主活跃账号：
//   - STICKY_SESSION / ROUND_ROBIN：健康池枯竭后退守“5h 仍有剩余”的底池，并排除其它宿主账号；
//   - FAILOVER_RELAY：严格准入，排除其它宿主账号（CMP rankBackupCandidates）；
//   - RESET_FIRST：严格准入，但全池选举不排除其它宿主账号（CMP rankEligibleCandidates）。
func filterEligibleCandidates(
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext,
	cfg model.AccountPoolRelayConfig,
	tracker *CooldownTracker,
	breaker *AccountCircuitBreaker,
	allowRelaxed bool,
	excludeActiveHosts bool,
) []model.AccountInfo {
	// Request failures must not occupy the healthy tier and suppress usable relaxed candidates.
	accounts = excludeFailedAccounts(accounts, dCtx)
	if len(accounts) == 0 {
		return nil
	}

	routingID, valid := routingModelID(accounts, quotas, dCtx.ModelID)
	if !valid {
		return nil
	}
	quotaFamily := ResolveQuotaFamily(routingID)
	minPercent := effectiveCandidateMinPercent(cfg.CandidateMinPercent)

	excludedMap := make(map[string]bool, len(cfg.ExcludedAccountIDs))
	for _, id := range cfg.ExcludedAccountIDs {
		excludedMap[id] = true
	}

	// 其它宿主客户端（IDE / App-CLI）正在登录的账号：
	// Failover / Sticky / RR 不将其作为备用号；ResetFirst 全池选举时仍可参与。
	activeHostMap := make(map[string]bool, len(dCtx.ActiveHostIDs))
	if excludeActiveHosts {
		for _, id := range dCtx.ActiveHostIDs {
			activeHostMap[id] = true
		}
	}

	// 记录各阶段存活账号
	var stage3Pass []model.AccountInfo
	var stage4Pass []model.AccountInfo

	for _, acc := range accounts {
		if excludeActiveHosts && acc.ID != dCtx.HostAccountID && activeHostMap[acc.ID] {
			continue
		}

		var snap *model.AccountQuotaSnapshot
		if quotas != nil {
			if s, ok := quotas[acc.ID]; ok {
				snap = &s
			}
		}

		// Stage 1: Provider Match
		if !passStage1ProviderMatch(acc, snap, routingID) || !passModelSupport(snap, dCtx.ModelID, quotas) {
			continue
		}

		// Stage 2: Enabled & Credential
		if !passStage2Credential(acc, snap) {
			continue
		}

		// Stage 3: Cooldown & Breaker
		if !passScopedRouting(acc, snap, dCtx.ModelID, tracker, breaker, quotas) {
			continue
		}
		if allowRelaxed {
			stage3Pass = append(stage3Pass, acc)
		}

		// Stage 4: Excluded & Quota threshold（严格策略要求完整周/5h 配额证据）
		if !passStage4QuotaAndExcluded(acc, snap, quotaFamily, minPercent, excludedMap, !allowRelaxed) {
			continue
		}
		stage4Pass = append(stage4Pass, acc)
	}

	// 若 Stage 4 有合格账号，直接返回
	if len(stage4Pass) > 0 {
		return stage4Pass
	}

	// 严格策略不允许阈值降级，交由上层返回无可用账号。
	if !allowRelaxed {
		return nil
	}

	// === 降级阶梯（对齐 CMP getHealthyRoutingPool 的退守底池） ===
	// 放宽 5h 阈值至“仍有剩余”，但仍要求未冷却/未熔断、周额度未耗尽。
	var relaxed []model.AccountInfo
	for _, acc := range stage3Pass {
		var snap *model.AccountQuotaSnapshot
		if quotas != nil {
			if s, ok := quotas[acc.ID]; ok {
				snap = &s
			}
		}
		if excludedMap[acc.ID] {
			continue
		}
		if HasFiveHourQuotaRemaining(snap, quotaFamily, false) {
			relaxed = append(relaxed, acc)
		}
	}
	if len(relaxed) > 0 {
		return relaxed
	}

	// CMP 在健康池枯竭后不再无条件返回冷却/零额度账号；
	// 绝境保底由 AccountPool.selectLastGaspFallback 统一处理。
	return nil
}

func passStage1ProviderMatch(acc model.AccountInfo, snap *model.AccountQuotaSnapshot, modelID string) bool {
	family := ResolveModelFamily(modelID)
	quotaFamily := ResolveQuotaFamily(modelID)

	if family == "gemini" {
		// 对齐 CMP 与 rankedBackupCandidates：Gemini 受限账号不得参与普通 Gemini 模型调度
		// （Argon 独立配额池按独立规则判定，不直接受普通 Gemini 状态连带影响）。
		if quotaFamily != model.QuotaGroupGeminiArgon && acc.GeminiStatus == model.ProviderStatusRestricted {
			return false
		}
	}

	if family == "claude" {
		if acc.ClaudeStatus == model.ProviderStatusRestricted {
			return false
		}
		// Concrete requests use exact model evidence, not legacy tier/tag inference.
		if model.NormalizeModelID(modelID) != "claude" {
			return true
		}
		for _, tag := range acc.Tags {
			if strings.EqualFold(tag, "jio") {
				return false
			}
		}
		if snap != nil {
			if snap.ProChannelTier == model.ProChannelPromoGemini {
				return false
			}
			// 对齐 CMP：若账号配额组非空且完全没有任何 claude 组，则判定该账号无 Claude 权限
			if len(snap.Groups) > 0 {
				hasClaudeGroup := false
				for _, g := range snap.Groups {
					if strings.EqualFold(g.Family, "claude") {
						hasClaudeGroup = true
						break
					}
				}
				if !hasClaudeGroup {
					return false
				}
			}
		}
	}
	return true
}

func passStage2Credential(acc model.AccountInfo, snap *model.AccountQuotaSnapshot) bool {
	if acc.Status != model.AccountStatusActive && acc.Status != "" {
		return false
	}
	if snap != nil && (snap.IsForbidden || snap.IsError) {
		return false
	}
	if CredentialExpired(acc, snap) {
		return false
	}
	// 凭据有效性检验（对齐 CMP hasCredential）：持有有效 RefreshToken 或尚未过期的 AccessToken
	return HasUsableCredential(acc)
}

func passStage3CooldownAndBreaker(acc model.AccountInfo, family string, tracker *CooldownTracker, breaker *AccountCircuitBreaker) bool {
	if tracker != nil && tracker.IsCoolingDown(acc.ID, family) {
		return false
	}
	if breaker != nil && !breaker.CanAcquireLease(acc.ID, family, true) {
		return false
	}
	return true
}

func passStage4QuotaAndExcluded(
	acc model.AccountInfo,
	snap *model.AccountQuotaSnapshot,
	family string,
	minPercent int,
	excludedMap map[string]bool,
	strictWeeklySelection bool,
) bool {
	if excludedMap[acc.ID] {
		return false
	}

	if strictWeeklySelection {
		return IsEligibleForWeeklyResetSelection(snap, family, minPercent, time.Now().Unix())
	}
	return isEligibleForHealthyRoutingPool(snap, family, minPercent, time.Now().Unix())
}
