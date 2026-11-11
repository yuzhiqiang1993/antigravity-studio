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
// 不含任何硬编码模型列表；若快照与注册表均未发现具体变体，返回 nil。
func ResolveKnownArgonVariantIDs(quotas ...map[string]model.AccountQuotaSnapshot) []string {
	reg := store.DefaultOfficialIdentityRegistry()
	seen := make(map[string]struct{})
	var out []string
	add := func(raw string) {
		norm := strings.TrimSpace(model.NormalizeModelID(raw))
		lower := strings.ToLower(norm)
		if norm == "" || lower == model.QuotaGroupGeminiArgon ||
			strings.HasSuffix(lower, "-disabled") ||
			strings.HasSuffix(lower, "-weekly") ||
			strings.HasSuffix(lower, "-5h") {
			return
		}
		if _, exists := seen[lower]; exists {
			return
		}
		seen[lower] = struct{}{}
		out = append(out, norm)
	}

	for _, variant := range reg.KnownArgonVariants() {
		add(variant)
	}
	for _, qmap := range quotas {
		for _, snap := range qmap {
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
				if norm == "" || q.Disabled || bucketIDs[lower] {
					continue
				}
				if isArgonQuota(q) ||
					(q.RuntimeModelID != "" && ResolveQuotaFamily(q.RuntimeModelID) == model.QuotaGroupGeminiArgon) ||
					(q.Family != nil && strings.EqualFold(*q.Family, model.QuotaGroupGeminiArgon)) {
					add(norm)
				}
			}
		}
	}
	sort.Strings(out)
	return out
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
	if strings.EqualFold(g.ID, model.QuotaGroupGeminiArgon) || isArgonQuota(q) {
		return family == model.QuotaGroupGeminiArgon
	}
	return family != model.QuotaGroupGeminiArgon && strings.EqualFold(g.Family, family)
}

func hasIndependentArgonQuota(snap *model.AccountQuotaSnapshot) bool {
	if snap == nil {
		return false
	}
	for _, g := range snap.Groups {
		if strings.EqualFold(g.ID, model.QuotaGroupGeminiArgon) {
			return true
		}
		for _, q := range g.Buckets {
			if isArgonQuota(q) {
				return true
			}
		}
	}
	// 现有 summary 优先；只有 Models 的旧快照才按周槽推断独立池。
	if len(snap.Groups) > 0 {
		return false
	}
	for _, q := range snap.Models {
		if isArgonQuota(q) && q.Window == model.QuotaWindowWeekly {
			return true
		}
	}
	return false
}

func passArgonModelSupport(snap *model.AccountQuotaSnapshot, modelID string, poolQuotas ...map[string]model.AccountQuotaSnapshot) bool {
	routingID, valid := accountRoutingModelID(snap, modelID)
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
	found, usable := false, false
	for _, q := range snap.Models {
		// 上游的 disabled 占位条目表示该账号尚未开放 Argon。
		if isArgonQuota(q) && q.Disabled && strings.HasSuffix(strings.ToLower(q.ID), "-disabled") {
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
		return false
	}
	// 仅模型族概览要求全部已知变体可用；为空时不盲目放行模糊组请求，具体模型/placeholder 必须有精确证据。
	variants := resolveArgonVariantsForScope(snap, poolQuotas...)
	if len(variants) == 0 {
		return false
	}
	for _, variant := range variants {
		if !passArgonModelSupport(snap, variant) {
			return false
		}
	}
	return true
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
	routingID, valid := accountRoutingModelID(&snap, modelID)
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
	if len(buckets) == 0 {
		return false
	}
	for _, q := range buckets {
		if q.Disabled || q.IsExhausted || !isFiniteFraction(q.RemainingFraction) || q.RemainingFraction <= 0 {
			return false
		}
	}
	return true
}
