package pool

import (
	"sort"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// ResolveQuotaFamily 返回调度/额度视图分组；模型族仍由 ResolveModelFamily 返回。
// 实际消耗的额度池还需结合账号快照调用 ResolveQuotaScope。
func ResolveQuotaFamily(modelID string) string {
	if store.DefaultOfficialIdentityRegistry().IsArgonIdentifier(modelID) {
		return model.QuotaGroupGeminiArgon
	}
	return ResolveModelFamily(modelID)
}

// ResolveKnownArgonVariantIDs 聚合全池快照与动态身份注册表中的已知可用 Argon 模型变体。
// 不含任何硬编码模型列表；当基础 Argon 变体缺席或全池已禁用时，回退纳入活跃的编排器 Argon 变体。
func ResolveKnownArgonVariantIDs(quotas ...map[string]model.AccountQuotaSnapshot) []string {
	reg := store.DefaultOfficialIdentityRegistry()
	disabledBases := collectPoolDisabledArgonBases(quotas...)
	snapBase, snapOrch := collectActiveSnapshotArgonVariants(disabledBases, quotas...)

	seen := make(map[string]struct{})
	seenOrch := make(map[string]struct{})
	var out, orchOut []string

	addBase := func(raw string, fromSnapshot bool) {
		norm := strings.TrimSpace(model.NormalizeModelID(raw))
		lower := strings.ToLower(norm)
		if norm == "" || lower == model.QuotaGroupGeminiArgon ||
			strings.HasSuffix(lower, "-disabled") ||
			strings.HasSuffix(lower, "-weekly") ||
			strings.HasSuffix(lower, "-5h") ||
			store.IsOrchestratorOrWorkerModelID(norm) {
			return
		}
		if !fromSnapshot && disabledBases[model.CapabilityModelBaseKey(norm)] {
			return
		}
		if _, exists := seen[lower]; !exists {
			seen[lower] = struct{}{}
			out = append(out, norm)
		}
	}
	addOrch := func(raw string, fromSnapshot bool) {
		norm := strings.TrimSpace(model.NormalizeModelID(raw))
		lower := strings.ToLower(norm)
		if norm == "" || lower == model.QuotaGroupGeminiArgon ||
			strings.HasSuffix(lower, "-disabled") ||
			strings.HasSuffix(lower, "-weekly") ||
			strings.HasSuffix(lower, "-5h") ||
			!strings.Contains(lower, "orchestrator") ||
			strings.Contains(lower, "worker") {
			return
		}
		if !fromSnapshot && disabledBases[model.CapabilityModelBaseKey(norm)] {
			return
		}
		if _, exists := seenOrch[lower]; !exists {
			seenOrch[lower] = struct{}{}
			orchOut = append(orchOut, norm)
		}
	}

	// 当池内快照明确不存在活跃基础 Argon、仅有活跃编排器 Argon 时，忽略注册表残留的历史基础变体直接回退编排器。
	skipStaleRegistryBase := len(snapBase) == 0 && len(snapOrch) > 0
	if !skipStaleRegistryBase {
		for _, variant := range reg.KnownArgonVariants() {
			addBase(variant, false)
		}
	}
	for _, orch := range reg.KnownArgonOrchestratorVariants() {
		addOrch(orch, false)
	}
	for _, v := range snapBase {
		addBase(v, true)
	}
	for _, o := range snapOrch {
		addOrch(o, true)
	}
	if len(out) > 0 {
		sort.Strings(out)
		return out
	}
	if len(orchOut) > 0 {
		sort.Strings(orchOut)
		return orchOut
	}
	return nil
}

func collectActiveSnapshotArgonVariants(
	disabledBases map[string]bool,
	quotas ...map[string]model.AccountQuotaSnapshot,
) (baseOut []string, orchOut []string) {
	for _, qmap := range quotas {
		for _, snap := range qmap {
			if snap.IsForbidden || snap.IsError {
				continue
			}
			bucketIDs := make(map[string]bool)
			for _, g := range snap.Groups {
				for _, b := range g.Buckets {
					if bid := strings.ToLower(strings.TrimSpace(model.NormalizeModelID(b.ID))); bid != "" {
						bucketIDs[bid] = true
					}
				}
			}
			for _, q := range snap.Models {
				norm := strings.TrimSpace(model.NormalizeModelID(q.ID))
				lower := strings.ToLower(norm)
				if norm == "" || q.Disabled || bucketIDs[lower] || disabledBases[model.CapabilityModelBaseKey(norm)] {
					continue
				}
				if isArgonQuota(q) ||
					(q.RuntimeModelID != "" && ResolveQuotaFamily(q.RuntimeModelID) == model.QuotaGroupGeminiArgon) ||
					(q.Family != nil && strings.EqualFold(*q.Family, model.QuotaGroupGeminiArgon)) ||
					q.HasArgonIdentity() {
					if store.IsOrchestratorOrWorkerModelID(norm) {
						orchOut = append(orchOut, norm)
					} else {
						baseOut = append(baseOut, norm)
					}
				}
			}
		}
	}
	return baseOut, orchOut
}

func collectPoolDisabledArgonBases(quotas ...map[string]model.AccountQuotaSnapshot) map[string]bool {
	hasAnyModels := false
	enabledBases := make(map[string]bool)
	disabledBases := make(map[string]bool)
	for _, qmap := range quotas {
		for _, snap := range qmap {
			if snap.IsForbidden || snap.IsError || len(snap.Models) == 0 {
				continue
			}
			hasAnyModels = true
			snapDisabled := make(map[string]bool)
			for _, q := range snap.Models {
				lower := strings.ToLower(strings.TrimSpace(model.NormalizeModelID(q.ID)))
				if q.Disabled && strings.HasSuffix(lower, "-disabled") {
					snapDisabled[model.CapabilityModelBaseKey(lower)] = true
				}
			}
			for _, q := range snap.Models {
				norm := strings.TrimSpace(model.NormalizeModelID(q.ID))
				if norm == "" {
					continue
				}
				base := model.CapabilityModelBaseKey(norm)
				if q.Disabled {
					if strings.HasSuffix(strings.ToLower(norm), "-disabled") {
						disabledBases[base] = true
					}
				} else if !snapDisabled[base] {
					enabledBases[base] = true
				}
			}
		}
	}
	if !hasAnyModels {
		return nil
	}
	for base := range enabledBases {
		delete(disabledBases, base)
	}
	return disabledBases
}

func resolveArgonVariantsForScope(snap *model.AccountQuotaSnapshot, poolQuotas ...map[string]model.AccountQuotaSnapshot) []string {
	if len(poolQuotas) > 0 {
		return ResolveKnownArgonVariantIDs(poolQuotas...)
	}
	if snap != nil {
		return ResolveKnownArgonVariantIDs(map[string]model.AccountQuotaSnapshot{snap.AccountID: *snap})
	}
	return ResolveKnownArgonVariantIDs()
}

func isArgonQuota(q model.ModelQuotaInfo) bool {
	return ResolveQuotaFamily(q.ID) == model.QuotaGroupGeminiArgon
}

func quotaBucketMatches(g model.QuotaGroup, q model.ModelQuotaInfo, family string) bool {
	return g.BucketMatchesScope(q, family, isArgonQuota)
}

func hasIndependentArgonQuota(snap *model.AccountQuotaSnapshot) bool {
	return snap.HasIndependentArgonQuota(isArgonQuota)
}

func isIndependentArgonPool(quotaFamily string, snap *model.AccountQuotaSnapshot) bool {
	return quotaFamily == model.QuotaGroupGeminiArgon && snap != nil && hasIndependentArgonQuota(snap)
}

func passArgonModelSupport(snap *model.AccountQuotaSnapshot, modelID string, poolQuotas ...map[string]model.AccountQuotaSnapshot) bool {
	routingID, valid := accountRoutingModelID(snap, modelID, poolQuotas...)
	if !valid {
		return false
	}
	if ResolveQuotaFamily(routingID) != model.QuotaGroupGeminiArgon {
		return true
	}
	if snap == nil || snap.IsForbidden || snap.IsError {
		return false
	}
	id := strings.ToLower(model.NormalizeModelID(modelID))
	targetBase := model.CapabilityModelBaseKey(routingID)
	if targetBase == "" {
		targetBase = model.CapabilityModelBaseKey(id)
	}
	found, usable := false, false
	for _, q := range snap.Models {
		// 仅同基础模型的 -disabled 哨兵否决该模型，不被同组其他已下线变体的 -disabled 条目连坐否决。
		if id != model.QuotaGroupGeminiArgon && isArgonQuota(q) && q.Disabled &&
			strings.HasSuffix(strings.ToLower(q.ID), "-disabled") &&
			model.CapabilityModelBaseKey(q.ID) == targetBase {
			return false
		}
		if !strings.EqualFold(model.NormalizeModelID(q.ID), id) &&
			(q.RuntimeModelID == "" || !strings.EqualFold(model.NormalizeModelID(q.RuntimeModelID), id)) {
			continue
		}
		found = true
		if q.Disabled || q.IsExhausted || !isFiniteFraction(q.RemainingFraction) || q.RemainingFraction <= 0 ||
			(q.Window != model.QuotaWindowWeekly && q.Window != model.QuotaWindowFiveHour) {
			return false
		}
		usable = true
	}
	if found {
		return usable
	}
	if id != model.QuotaGroupGeminiArgon {
		if equiv, ok := ResolveAccountEquivalentModel(snap, modelID, poolQuotas...); ok {
			return !equiv.Disabled && !equiv.IsExhausted && isFiniteFraction(equiv.RemainingFraction) &&
				equiv.RemainingFraction > 0 &&
				(equiv.Window == model.QuotaWindowWeekly || equiv.Window == model.QuotaWindowFiveHour)
		}
		return false
	}
	// 仅模型族概览要求全部已知基础变体可用；若已整体回退至编排器变体（跨套餐 ID 不同），命中任一可用编排器即可。
	return passArgonGroupVariants(snap, resolveArgonVariantsForScope(snap, poolQuotas...), poolQuotas...)
}

func passArgonGroupVariants(snap *model.AccountQuotaSnapshot, variants []string, poolQuotas ...map[string]model.AccountQuotaSnapshot) bool {
	if len(variants) == 0 {
		return false
	}
	allOrchestrator := true
	for _, v := range variants {
		if !store.IsOrchestratorOrWorkerModelID(v) {
			allOrchestrator = false
			break
		}
	}
	for _, variant := range variants {
		ok := passArgonModelSupport(snap, variant, poolQuotas...)
		if allOrchestrator && ok {
			return true
		}
		if !allOrchestrator && !ok {
			return false
		}
	}
	return !allOrchestrator
}

// Argon 缺少有效周槽或重置时间时等待刷新；独立池可以只有 weekly，共用池仍要求 5h。
func eligibleArgonQuota(snap *model.AccountQuotaSnapshot, thresholdPercent int, nowSec int64) bool {
	if snap == nil || snap.IsForbidden || snap.IsError {
		return false
	}
	weekly := FamilyWeeklyQuota(snap, model.QuotaGroupGeminiArgon)
	if weekly == nil || weekly.Disabled || weekly.IsExhausted || !isFiniteFraction(weekly.RemainingFraction) ||
		weekly.RemainingFraction <= 0 || weekly.ResetTimeEpochSeconds == nil || *weekly.ResetTimeEpochSeconds <= nowSec {
		return false
	}
	threshold := float64(thresholdPercent) / 100
	independent := hasIndependentArgonQuota(snap)
	if independent && weekly.RemainingFraction <= threshold {
		return false
	}
	fiveHours := FamilyFiveHourQuotas(snap, model.QuotaGroupGeminiArgon)
	if !independent && len(fiveHours) == 0 {
		return false
	}
	for _, q := range fiveHours {
		if q.Disabled || q.IsExhausted || !isFiniteFraction(q.RemainingFraction) || q.RemainingFraction <= threshold {
			return false
		}
	}
	return true
}

// Direct routing cannot bypass exact model permissions or scoped feedback.
func (p *AccountPool) passDirectModelRouting(acc *model.AccountInfo, modelID string, quotas map[string]model.AccountQuotaSnapshot) bool {
	if acc == nil {
		return false
	}
	p.cooldownTracker.CleanRecovered(quotas, 0)
	snap := quotas[acc.ID]
	if !passModelSupport(snapshotForAccount(quotas, acc.ID), modelID, quotas) {
		return false
	}
	routingID, valid := accountRoutingModelID(&snap, modelID, quotas)
	if !valid {
		return false
	}
	if !passStage1ProviderMatch(*acc, &snap, routingID) || !passStage2Credential(*acc, &snap) ||
		!passScopedRouting(*acc, &snap, modelID, p.cooldownTracker, p.circuitBreaker, quotas) {
		return false
	}
	group := ResolveQuotaFamily(routingID)
	if group == model.QuotaGroupGeminiArgon {
		return eligibleArgonQuota(&snap, 0, time.Now().Unix())
	}
	// Direct routing checks real balances, not rounded display percentages or pool thresholds.
	// Validate every relevant bucket before minimum selection/deduplication can hide invalid evidence.
	buckets := append(familyWeeklyQuotas(&snap, group), familyFiveHourQuotas(&snap, group)...)
	return allQuotaBalancesPositive(buckets)
}
