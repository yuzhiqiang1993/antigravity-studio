package pool

import (
	"math"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// WeeklyWeightMultiplier
// 综合紧迫度 = 5h 紧迫分 + 周紧迫分 * 1.5。
const WeeklyWeightMultiplier = 1.5

// FamilyWeeklyQuota 提取指定模型族的周配额槽位。
// 优先 Groups，其次 Models；多槽位取剩余最少者。
func FamilyWeeklyQuota(snap *model.AccountQuotaSnapshot, family string) *model.ModelQuotaInfo {
	return pickLowestQuota(familyWindowQuotas(snap, family, model.QuotaWindowWeekly))
}

// FamilyFiveHourQuotas 提取指定模型族的全部 5 小时配额桶。
// 优先 Groups，其次 Models；返回全部桶供“全部达标”判断。
func FamilyFiveHourQuotas(snap *model.AccountQuotaSnapshot, family string) []model.ModelQuotaInfo {
	return dedupeQuota(familyWindowQuotas(snap, family, model.QuotaWindowFiveHour))
}

func familyWeeklyQuotas(snap *model.AccountQuotaSnapshot, family string) []model.ModelQuotaInfo {
	return familyWindowQuotas(snap, family, model.QuotaWindowWeekly)
}

func familyFiveHourQuotas(snap *model.AccountQuotaSnapshot, family string) []model.ModelQuotaInfo {
	return familyWindowQuotas(snap, family, model.QuotaWindowFiveHour)
}

func quotaGroupMatchesFamily(g model.QuotaGroup, target string) bool {
	if g.BucketMatchesScope(target) {
		return true
	}
	family := strings.ToLower(strings.TrimSpace(g.Family))
	if family == "" {
		family = strings.ToLower(strings.TrimSpace(g.ID))
	}
	return strings.HasPrefix(family, target+"-")
}

func familyWindowQuotas(snap *model.AccountQuotaSnapshot, family string, window model.QuotaWindow) []model.ModelQuotaInfo {
	if snap == nil {
		return nil
	}
	target := strings.ToLower(family)

	var candidates []model.ModelQuotaInfo
	for _, g := range snap.Groups {
		if !quotaGroupMatchesFamily(g, target) {
			continue
		}
		for _, b := range g.Buckets {
			if b.Window == window {
				candidates = append(candidates, b)
			}
		}
	}
	if len(candidates) == 0 {
		for _, m := range snap.Models {
			if m.Window != window {
				continue
			}
			if modelFamilyMatches(m, target) {
				candidates = append(candidates, m)
			}
		}
	}
	return candidates
}

func modelFamilyMatches(q model.ModelQuotaInfo, target string) bool {
	if q.Disabled {
		return false
	}
	if q.Family != nil && strings.TrimSpace(*q.Family) != "" {
		fam := strings.ToLower(strings.TrimSpace(*q.Family))
		return fam == target || strings.HasPrefix(fam, target+"-")
	}
	return strings.Contains(strings.ToLower(q.ID), target)
}

func dedupeQuota(items []model.ModelQuotaInfo) []model.ModelQuotaInfo {
	if len(items) <= 1 {
		return items
	}
	seen := make(map[string]bool, len(items))
	out := make([]model.ModelQuotaInfo, 0, len(items))
	for _, q := range items {
		if seen[q.ID] {
			continue
		}
		seen[q.ID] = true
		out = append(out, q)
	}
	return out
}

// pickLowestQuota 选取剩余比例最低的槽位（耗尽优先）。
func pickLowestQuota(items []model.ModelQuotaInfo) *model.ModelQuotaInfo {
	if len(items) == 0 {
		return nil
	}
	best := items[0]
	for _, q := range items[1:] {
		if quotaLess(q, best) {
			best = q
		}
	}
	return &best
}

func quotaLess(a, b model.ModelQuotaInfo) bool {
	af := a.RemainingFraction
	if a.IsExhausted {
		af = 0
	}
	bf := b.RemainingFraction
	if b.IsExhausted {
		bf = 0
	}
	if af != bf {
		return af < bf
	}
	ar, br := int64(math.MaxInt64), int64(math.MaxInt64)
	if a.ResetTimeEpochSeconds != nil {
		ar = *a.ResetTimeEpochSeconds
	}
	if b.ResetTimeEpochSeconds != nil {
		br = *b.ResetTimeEpochSeconds
	}
	return ar < br
}

// QuotaExhausted 判定槽位是否真正耗尽（0%）。
func QuotaExhausted(q model.ModelQuotaInfo) bool {
	return q.IsExhausted || q.Percentage <= 0 || q.RemainingFraction <= 0
}

// QuotaIsLow 判定槽位是否低于阈值（含耗尽）。
func QuotaIsLow(q model.ModelQuotaInfo, thresholdPercent int) bool {
	frac := q.RemainingFraction
	if q.IsExhausted {
		frac = 0
	}
	return q.IsExhausted || q.Percentage <= thresholdPercent ||
		math.IsNaN(frac) || math.IsInf(frac, 0) || frac < 0 || frac > 1 ||
		frac <= float64(thresholdPercent)/100.0
}

// IsQuotaZero 判定账号在指定模型族上的配额是否真正清零 (0%)
func IsQuotaZero(snap *model.AccountQuotaSnapshot, family string) bool {
	if snap == nil || snap.IsForbidden || snap.IsError {
		return false
	}
	weekly := FamilyWeeklyQuota(snap, family)
	fiveHours := FamilyFiveHourQuotas(snap, family)
	if weekly == nil && len(fiveHours) == 0 {
		return true
	}
	if weekly != nil && QuotaExhausted(*weekly) {
		return true
	}
	for _, q := range fiveHours {
		if QuotaExhausted(q) {
			return true
		}
	}
	return false
}

// HasDepletedQuotaBucket 按真实 RemainingFraction 判定目标额度池是否已有桶确认清零。
// 与严格准入同口径：展示取整为 0% 的正余额不算清零，仍需刷新确认。
func HasDepletedQuotaBucket(snap *model.AccountQuotaSnapshot, family string) bool {
	if snap == nil || snap.IsForbidden || snap.IsError {
		return false
	}
	buckets := FamilyFiveHourQuotas(snap, family)
	if weekly := FamilyWeeklyQuota(snap, family); weekly != nil {
		buckets = append(buckets, *weekly)
	}
	for _, q := range buckets {
		if !q.Disabled && (q.IsExhausted || q.RemainingFraction <= 0) {
			return true
		}
	}
	return false
}

// IsAccountBelowThreshold 判定账号在指定模型族上的配额是否低于安全门槛
func IsAccountBelowThreshold(snap *model.AccountQuotaSnapshot, family string, thresholdPercent int) bool {
	if snap == nil || snap.IsForbidden || snap.IsError {
		return false
	}
	weekly := FamilyWeeklyQuota(snap, family)
	fiveHours := FamilyFiveHourQuotas(snap, family)
	if weekly == nil && len(fiveHours) == 0 {
		return true
	}
	if weekly != nil && QuotaIsLow(*weekly, thresholdPercent) {
		return true
	}
	for _, q := range fiveHours {
		if QuotaIsLow(q, thresholdPercent) {
			return true
		}
	}
	return false
}

// ResetSeconds 返回距离重置的秒数；无有效未来重置时间返回 nil。
func ResetSeconds(q *model.ModelQuotaInfo, nowSec int64) *int64 {
	if q == nil || q.ResetTimeEpochSeconds == nil {
		return nil
	}
	sec := *q.ResetTimeEpochSeconds - nowSec
	if sec <= 0 {
		zero := int64(0)
		return &zero
	}
	return &sec
}

// CredentialExpired 判定账号凭据是否失效（状态 EXPIRED 或配额快照呈现 401 特征）。
func CredentialExpired(acc model.AccountInfo, snap *model.AccountQuotaSnapshot) bool {
	if acc.Status == model.AccountStatusExpired {
		return true
	}
	if snap == nil || snap.ErrorMessage == nil {
		return false
	}
	msg := strings.ToLower(*snap.ErrorMessage)
	for _, marker := range []string{"401", "unauthorized", "invalid_grant", "token expired", "token 已失效", "token revoked"} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

// HasUsableCredential 判定账号是否持有可用凭据。
func HasUsableCredential(acc model.AccountInfo) bool {
	nowSec := time.Now().Unix()
	access := strings.TrimSpace(acc.Tokens.AccessToken)
	hasValidAccess := access != "" && !strings.HasPrefix(access, "host:") &&
		(acc.Tokens.ExpiryTimestamp == 0 || acc.Tokens.ExpiryTimestamp > nowSec)
	hasRefresh := strings.TrimSpace(acc.Tokens.RefreshToken) != ""
	return hasValidAccess || hasRefresh
}

func effectiveCandidateMinPercent(percent int) int {
	if percent < 1 {
		return 5
	}
	return percent
}

// hasHealthyOrdinaryQuota 判定普通模型族（Gemini / Claude）是否存在健康的可用配额：
//   - 至少存在周桶或 5h 桶之一，不因缺失某一窗口或上游未下发/刚过期的 resetTime 拒之门外；
//   - 周桶若存在，必须未禁用、未耗尽且真实余量 > 0；
//   - 5h 桶若存在，必须全部未禁用、未耗尽且真实余量严格高于配置阈值。
func hasHealthyOrdinaryQuota(
	snap *model.AccountQuotaSnapshot,
	family string,
	thresholdPercent int,
) bool {
	if snap == nil || snap.IsForbidden || snap.IsError {
		return false
	}
	weekly := FamilyWeeklyQuota(snap, family)
	fiveHours := FamilyFiveHourQuotas(snap, family)
	if weekly == nil && len(fiveHours) == 0 {
		return false
	}
	if weekly != nil {
		if weekly.Disabled || weekly.IsExhausted ||
			!isFiniteFraction(weekly.RemainingFraction) || weekly.RemainingFraction <= 0 {
			return false
		}
	}
	thresholdFraction := float64(effectiveCandidateMinPercent(thresholdPercent)) / 100.0
	for _, q := range fiveHours {
		if q.Disabled || q.IsExhausted || !isFiniteFraction(q.RemainingFraction) || q.RemainingFraction <= thresholdFraction {
			return false
		}
	}
	return true
}

// IsEligibleForWeeklyResetSelection 严格策略（故障转移 / 重置优先）的配额准入。
//
// 仅校验证明存在健康的真实余量，不再因上游对未消耗满额桶省略 resetTime、
// 刚过重置时刻尚未刷新，或汇总接口降级仅剩 5h 窗口而阻断有额度的账号；
// 排序阶段仍严格优先具备有效未来重置时间的临期账号，无重置时间的满血账号自动作为顺位替补。
func IsEligibleForWeeklyResetSelection(
	snap *model.AccountQuotaSnapshot,
	family string,
	thresholdPercent int,
	_ int64,
) bool {
	return hasHealthyOrdinaryQuota(snap, family, thresholdPercent)
}

// isEligibleForHealthyRoutingPool 保留会话型策略的健康池准入，允许冷启动无快照或仅有单窗口。
func isEligibleForHealthyRoutingPool(
	snap *model.AccountQuotaSnapshot,
	family string,
	thresholdPercent int,
	_ int64,
) bool {
	if snap == nil {
		return true
	}
	return hasHealthyOrdinaryQuota(snap, family, thresholdPercent)
}

// HasFiveHourQuotaRemaining
// 限流账号直接不可用；周额度耗尽则不可用；5h 桶任一非零即可用。
func HasFiveHourQuotaRemaining(
	snap *model.AccountQuotaSnapshot,
	family string,
	isRateLimited bool,
) bool {
	if isRateLimited {
		return false
	}
	if snap == nil {
		return false
	}
	if snap.IsForbidden || snap.IsError {
		return false
	}

	if weekly := FamilyWeeklyQuota(snap, family); weekly != nil && (weekly.Disabled || QuotaExhausted(*weekly)) {
		return false
	}

	fiveHours := FamilyFiveHourQuotas(snap, family)
	if len(fiveHours) > 0 {
		for _, q := range fiveHours {
			if !q.Disabled && !q.IsExhausted && q.Percentage > 0 && isFiniteFraction(q.RemainingFraction) && q.RemainingFraction > 0 {
				return true
			}
		}
		return false
	}

	if weekly := FamilyWeeklyQuota(snap, family); weekly != nil {
		return !weekly.Disabled && !QuotaExhausted(*weekly) && isFiniteFraction(weekly.RemainingFraction)
	}
	return false
}

// IsNearDeath 判定账号是否处于濒死状态（效用排序与 SWRR 加速的输入）。
// 判据只使用真实 RemainingFraction 与 IsExhausted：展示取整为 0% 的正余额
// 不算濒死，与准入、冷却、恢复三处的口径保持一致。
func IsNearDeath(
	acc model.AccountInfo,
	snap *model.AccountQuotaSnapshot,
	family string,
	thresholdPercent int,
) bool {
	if CredentialExpired(acc, snap) {
		return true
	}
	if snap == nil || snap.IsForbidden || snap.IsError {
		return true
	}

	weekly := FamilyWeeklyQuota(snap, family)
	fiveHours := FamilyFiveHourQuotas(snap, family)
	if weekly == nil && len(fiveHours) == 0 {
		return true
	}

	thresholdFraction := float64(thresholdPercent) / 100.0

	if len(fiveHours) > 0 {
		minQuota := pickLowestQuota(fiveHours)
		if minQuota != nil {
			frac := minQuota.RemainingFraction
			if minQuota.IsExhausted {
				frac = 0
			}
			if !isFiniteFraction(frac) || minQuota.IsExhausted || frac <= thresholdFraction {
				return true
			}
		}
	}

	if weekly != nil {
		frac := weekly.RemainingFraction
		if weekly.IsExhausted {
			frac = 0
		}
		if !isFiniteFraction(frac) || weekly.IsExhausted || frac <= 0 {
			return true
		}
	}

	return false
}

func allQuotaBalancesPositive(buckets []model.ModelQuotaInfo) bool {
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
