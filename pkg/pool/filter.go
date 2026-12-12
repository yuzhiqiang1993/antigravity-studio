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

// ResolveQuotaFamily 返回调度/额度视图分组，统一归约到模型族 ("gemini" 或 "claude")。
func ResolveQuotaFamily(modelID string) string {
	return ResolveModelFamily(modelID)
}

// passModelSupport requires account-specific evidence for an exact official model.
// Family-only IDs are internal quota/dashboard queries, not concrete model permissions.
func passModelSupport(snap *model.AccountQuotaSnapshot, modelID string, poolQuotas ...map[string]model.AccountQuotaSnapshot) bool {
	id := model.NormalizeModelID(modelID)
	routingID, valid := accountRoutingModelID(snap, id, poolQuotas...)
	if !valid {
		return false
	}
	if id == "" || id == "claude" || id == "gemini" {
		return true
	}
	if snap == nil || snap.IsForbidden || snap.IsError {
		return false
	}
	targetBase := model.CapabilityModelBaseKey(routingID)
	if targetBase == "" {
		targetBase = model.CapabilityModelBaseKey(id)
	}
	found := false
	for _, q := range snap.Models {
		if q.Disabled && targetBase != "" &&
			strings.HasSuffix(strings.ToLower(q.ID), "-disabled") &&
			model.CapabilityModelBaseKey(q.ID) == targetBase {
			return false
		}
		if !modelQuotaMatches(q, id) {
			continue
		}
		// Conflicting alias entries must not override an explicit denial.
		if q.Disabled {
			return false
		}
		found = true
	}
	if found {
		return true
	}
	_, ok := ResolveAccountEquivalentModel(snap, id, poolQuotas...)
	return ok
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

func accountRoutingModelID(snap *model.AccountQuotaSnapshot, modelID string, poolQuotas ...map[string]model.AccountQuotaSnapshot) (string, bool) {
	id := model.NormalizeModelID(modelID)
	if resolved, found := matchedRoutingModelID(snap, id, true); found {
		return resolved, resolved != ""
	}
	if equiv, ok := ResolveAccountEquivalentModel(snap, id, poolQuotas...); ok {
		if resolved := model.NormalizeModelID(equiv.ID); resolved != "" {
			return resolved, true
		}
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
//
// - FAILOVER_RELAY：严格准入，排除其它宿主账号；
// - RESET_FIRST：严格准入，但全池选举不排除其它宿主账号。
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
	remaining, opts, valid := prepareCandidateAdmission(accounts, quotas, dCtx, cfg, tracker, breaker, allowRelaxed, excludeActiveHosts)
	if !valid {
		return nil
	}
	return admittedCandidates(remaining, opts)
}

func admittedCandidates(accounts []model.AccountInfo, opts AdmissionOptions) []model.AccountInfo {
	allowRelaxed := !opts.StrictWeeklySelection
	// 记录各阶段存活账号
	var stage3Pass []model.AccountInfo
	var stage4Pass []model.AccountInfo

	for _, acc := range accounts {
		res := EvaluateAccountAdmission(acc, opts)
		if allowRelaxed && res.PassedStage3 {
			stage3Pass = append(stage3Pass, acc)
		}
		if res.Eligible {
			stage4Pass = append(stage4Pass, acc)
		}
	}

	// 若 Stage 4 有合格账号，直接返回
	if len(stage4Pass) > 0 {
		return stage4Pass
	}

	// 严格策略不允许阈值降级，交由上层返回无可用账号。
	if !allowRelaxed {
		return nil
	}

	// === 降级阶梯 ===
	// 放宽阈值至“仍有正余额”，但仍要求未冷却/未熔断、现存窗口未耗尽；
	// 存在可用备用号时优先返回备用号，避免过早把宿主主号榨干至 0% 触发客户端锁死。
	var relaxedBackups []model.AccountInfo
	var relaxedHost []model.AccountInfo
	for _, acc := range stage3Pass {
		if opts.ExcludedMap[acc.ID] {
			continue
		}
		if HasFiveHourQuotaRemaining(snapshotForAccount(opts.PoolQuotas, acc.ID), opts.QuotaFamily, false) {
			if opts.HostAccountID != "" && acc.ID == opts.HostAccountID {
				relaxedHost = append(relaxedHost, acc)
			} else {
				relaxedBackups = append(relaxedBackups, acc)
			}
		}
	}
	if len(relaxedBackups) > 0 {
		return relaxedBackups
	}
	if len(relaxedHost) > 0 {
		return relaxedHost
	}

	// 健康池枯竭后不再无条件返回冷却/零额度账号；
	// 绝境保底由 AccountPool.selectLastGaspFallback 统一处理。
	return nil
}

// CanServeModelFamily 判断账号凭据、状态与配额快照是否允许服务指定模型族（"gemini" 或 "claude"）。
func CanServeModelFamily(acc model.AccountInfo, snap *model.AccountQuotaSnapshot, family string) bool {
	return passStage2Credential(acc, snap) && passStage1ProviderMatch(acc, snap, family)
}

// AccountSupportsModel 判断账号在当前凭据与配额快照下是否具备指定官方模型的访问资格（不含额度门槛与冷却）。
func AccountSupportsModel(acc model.AccountInfo, snap *model.AccountQuotaSnapshot, modelID string, poolQuotas map[string]model.AccountQuotaSnapshot) bool {
	return passStage2Credential(acc, snap) &&
		passStage1ProviderMatch(acc, snap, modelID) &&
		passModelSupport(snap, modelID, poolQuotas)
}

func passStage1ProviderMatch(acc model.AccountInfo, snap *model.AccountQuotaSnapshot, modelID string) bool {
	family := ResolveModelFamily(modelID)

	if family == "gemini" {
		if acc.GeminiStatus == model.ProviderStatusRestricted {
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
			// 若账号配额组非空且完全没有任何 claude 组，则判定该账号无 Claude 权限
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
	// 凭据有效性检验：持有有效 RefreshToken 或尚未过期的 AccessToken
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

// 先剔除本次请求的失败账号，再解析模型映射，确保准入、策略选举和探针使用同一模型族。
func prepareCandidateAdmission(
	accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext, cfg model.AccountPoolRelayConfig,
	tracker *CooldownTracker, breaker *AccountCircuitBreaker, allowRelaxed, excludeActiveHosts bool,
) ([]model.AccountInfo, AdmissionOptions, bool) {
	remaining := excludeFailedAccounts(accounts, dCtx)
	routingID, valid := routingModelID(remaining, quotas, dCtx.ModelID)
	if !valid {
		return nil, AdmissionOptions{}, false
	}
	return remaining, AdmissionOptions{
		ModelID:               dCtx.ModelID,
		RoutingModelID:        routingID,
		QuotaFamily:           ResolveQuotaFamily(routingID),
		HostAccountID:         dCtx.HostAccountID,
		ActiveHostMap:         buildActiveHostAccountMap(dCtx.ActiveHostIDs, excludeActiveHosts),
		ExcludedMap:           buildExcludedAccountMap(cfg.ExcludedAccountIDs),
		PoolQuotas:            quotas,
		Tracker:               tracker,
		Breaker:               breaker,
		MinPercent:            effectiveCandidateMinPercent(cfg.CandidateMinPercent),
		NowSec:                time.Now().Unix(),
		ExcludeActiveHosts:    excludeActiveHosts,
		StrictWeeklySelection: !allowRelaxed,
	}, true
}

func accountsWithoutID(accounts []model.AccountInfo, id string) []model.AccountInfo {
	remaining := make([]model.AccountInfo, 0, len(accounts))
	for _, acc := range accounts {
		if acc.ID != id {
			remaining = append(remaining, acc)
		}
	}
	return remaining
}
