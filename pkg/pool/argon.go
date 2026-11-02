package pool

import (
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ResolveQuotaFamily 返回调度/额度视图分组；模型族仍由 ResolveModelFamily 返回。
// 实际消耗的额度池还需结合账号快照调用 ResolveQuotaScope。
func ResolveQuotaFamily(modelID string) string {
	id := strings.ToLower(strings.TrimSpace(modelID))
	if strings.Contains(id, "argon") || isArgonPlaceholder(id) {
		return model.QuotaGroupGeminiArgon
	}
	return ResolveModelFamily(modelID)
}

func isArgonPlaceholder(id string) bool {
	return id == "model_placeholder_m417" || id == "model_placeholder_m418" || id == "model_placeholder_m419"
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

func passArgonModelSupport(snap *model.AccountQuotaSnapshot, modelID string) bool {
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
	// 仅模型族概览要求全部档位可用；具体模型/placeholder 必须有精确证据。
	for _, variant := range []string{"gemini-4-argon-high", "gemini-4-argon-medium", "gemini-4-argon-low"} {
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
	if !passModelSupport(snapshotForAccount(quotas, acc.ID), modelID) {
		return false
	}
	routingID, valid := accountRoutingModelID(&snap, modelID)
	if !valid {
		return false
	}
	if !passStage1ProviderMatch(*acc, &snap, routingID) || !passStage2Credential(*acc, &snap) ||
		!passScopedRouting(*acc, &snap, modelID, p.cooldownTracker, p.circuitBreaker) {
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
