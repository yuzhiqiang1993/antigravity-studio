package pool

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// WeeklyWeightMultiplier
// 综合紧迫度 = 5h 紧迫分 + 周紧迫分 * 1.5。
const WeeklyWeightMultiplier = 1.5

// DisplayQuotaWindows 为展示选择两个窗口。仅在过滤禁用分组桶时复制快照，
// 仍按窗口回退到 Models。skipped 提醒账号页有被过滤的桶，不能据此认定达标。
// 诊断和调度需要原始桶，继续使用 FamilyWeeklyQuota 和 FamilyFiveHourQuotas。
func DisplayQuotaWindows(snap *model.AccountQuotaSnapshot, family string) (weekly, fiveHour *model.ModelQuotaInfo, skipped bool) {
	if snap == nil {
		return nil, nil, false
	}
	view := *snap
	disabled := func(q model.ModelQuotaInfo) bool {
		return q.Disabled && (q.Window == model.QuotaWindowFiveHour || q.Window == model.QuotaWindowWeekly)
	}
	family = strings.ToLower(family)
	for i, group := range snap.Groups {
		if !group.MatchesFamilyForUsage(family) || !slices.ContainsFunc(group.Buckets, disabled) {
			continue
		}
		if !skipped {
			view.Groups = slices.Clone(snap.Groups)
			skipped = true
		}
		view.Groups[i].Buckets = slices.DeleteFunc(slices.Clone(group.Buckets), disabled)
	}

	valid := func(q *model.ModelQuotaInfo) bool {
		left := q.DisplayRemaining()
		return left >= 0 && left <= 1
	}
	weekly = FamilyWeeklyQuota(&view, family)
	if weekly != nil && !valid(weekly) {
		weekly, skipped = nil, true
	}
	visitFiveHourBuckets(&view, family, func(q *model.ModelQuotaInfo) {
		if !valid(q) {
			skipped = true
			return
		}
		if fiveHour == nil || q.DisplayRemaining() < fiveHour.DisplayRemaining() {
			fiveHour = q
		} else if q.DisplayRemaining() == fiveHour.DisplayRemaining() {
			at, prev := q.ResetUnix(), fiveHour.ResetUnix()
			if at > 0 && (prev <= 0 || at < prev) {
				fiveHour = q
			}
		}
	})
	if fiveHour != nil {
		fiveHour = new(*fiveHour)
	}
	return weekly, fiveHour, skipped
}

// FamilyWeeklyQuota 提取指定模型族的周配额槽位。
// 优先 Groups，其次 Models；多槽位取剩余最少者。
func FamilyWeeklyQuota(snap *model.AccountQuotaSnapshot, family string) *model.ModelQuotaInfo {
	best := lowestWeeklyBucket(snap, family)
	if best == nil {
		return nil
	}
	out := *best
	return &out
}

// 选号内部仅借用快照里的桶，公开接口仍返回独立的值副本。
func lowestWeeklyBucket(snap *model.AccountQuotaSnapshot, family string) *model.ModelQuotaInfo {
	var best *model.ModelQuotaInfo
	visitFamilyWindow(snap, family, model.QuotaWindowWeekly, func(bucket *model.ModelQuotaInfo) {
		if best == nil || quotaLess(*bucket, *best) {
			best = bucket
		}
	})
	return best
}

// FamilyFiveHourQuotas 提取指定模型族的全部 5 小时配额桶。
// 优先 Groups，其次 Models；返回全部桶供“全部达标”判断。
func FamilyFiveHourQuotas(snap *model.AccountQuotaSnapshot, family string) []model.ModelQuotaInfo {
	var buckets []model.ModelQuotaInfo
	visitFiveHourBuckets(snap, family, func(q *model.ModelQuotaInfo) { buckets = append(buckets, *q) })
	return buckets
}

func visitFiveHourBuckets(snap *model.AccountQuotaSnapshot, family string, visit func(*model.ModelQuotaInfo)) {
	seen := make(map[string]bool)
	visitFamilyWindow(snap, family, model.QuotaWindowFiveHour, func(q *model.ModelQuotaInfo) {
		if !seen[q.ID] {
			seen[q.ID] = true
			visit(q)
		}
	})
}

func lowestFiveHourBucket(snap *model.AccountQuotaSnapshot, family string) *model.ModelQuotaInfo {
	var best *model.ModelQuotaInfo
	visitFiveHourBuckets(snap, family, func(q *model.ModelQuotaInfo) {
		if best == nil || quotaLess(*q, *best) {
			best = q
		}
	})
	return best
}

func familyWeeklyQuotas(snap *model.AccountQuotaSnapshot, family string) []model.ModelQuotaInfo {
	return familyWindowQuotas(snap, family, model.QuotaWindowWeekly)
}

func familyFiveHourQuotas(snap *model.AccountQuotaSnapshot, family string) []model.ModelQuotaInfo {
	return familyWindowQuotas(snap, family, model.QuotaWindowFiveHour)
}

func familyWindowQuotas(snap *model.AccountQuotaSnapshot, family string, window model.QuotaWindow) []model.ModelQuotaInfo {
	var candidates []model.ModelQuotaInfo
	visitFamilyWindow(snap, family, window, func(bucket *model.ModelQuotaInfo) {
		candidates = append(candidates, *bucket)
	})
	return candidates
}

// 按窗口独立回退。回调只读快照，保留原顺序供周桶取最小值和 5h 桶按 ID 保留首项。
func visitFamilyWindow(snap *model.AccountQuotaSnapshot, family string, window model.QuotaWindow, visit func(*model.ModelQuotaInfo)) {
	if snap == nil {
		return
	}
	target := strings.ToLower(family)
	found := false
	for _, g := range snap.Groups {
		if !g.MatchesFamilyForUsage(target) {
			continue
		}
		for i := range g.Buckets {
			if b := &g.Buckets[i]; b.Window == window {
				visit(b)
				found = true
			}
		}
	}
	if found {
		return
	}
	for i := range snap.Models {
		if b := &snap.Models[i]; b.Window == window && modelFamilyMatches(*b, target) {
			visit(b)
		}
	}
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

// QuotaExhausted 判定槽位展示口径是否耗尽（0%），与前端紧迫分零分判据保持一致。
func QuotaExhausted(q model.ModelQuotaInfo) bool {
	return q.IsExhausted || q.Percentage <= 0 || q.RemainingFraction <= 0
}

// 允许读取快照与实际存在可用窗口是两项独立条件。
func quotaSnapshotAvailable(snap *model.AccountQuotaSnapshot) bool {
	return snap != nil && !snap.IsForbidden && !snap.IsError
}

func candidateMinFraction(percent int) float64 {
	return float64(model.EffectiveCandidateMinPercent(percent)) / 100
}

func quotaAboveFraction(q model.ModelQuotaInfo, minimum float64) bool {
	return !q.Disabled && !q.IsExhausted && isFiniteFraction(q.RemainingFraction) && q.RemainingFraction > minimum
}

// QuotaIsLow 判定槽位是否低于阈值（含禁用或耗尽），统一使用真实 RemainingFraction。
func QuotaIsLow(q model.ModelQuotaInfo, thresholdPercent int) bool {
	return !quotaAboveFraction(q, candidateMinFraction(thresholdPercent))
}

// familyQuotaAbove 要求至少有一个真实窗口，代表周桶和全部 5h 桶均须严格高于下限。
func familyQuotaAbove(snap *model.AccountQuotaSnapshot, family string, weeklyMinimum, fiveHourMinimum float64) bool {
	weekly := lowestWeeklyBucket(snap, family)
	if weekly != nil && !quotaAboveFraction(*weekly, weeklyMinimum) {
		return false
	}
	found, healthy := weekly != nil, true
	visitFiveHourBuckets(snap, family, func(q *model.ModelQuotaInfo) {
		found = true
		if !quotaAboveFraction(*q, fiveHourMinimum) {
			healthy = false
		}
	})
	return found && healthy
}

// IsQuotaZero 按真实余量判定清零。没有有效快照时不作清零结论。
func IsQuotaZero(snap *model.AccountQuotaSnapshot, family string) bool {
	return quotaSnapshotAvailable(snap) && !familyQuotaAbove(snap, family, 0, 0)
}

// HasDepletedQuotaBucket 按真实 RemainingFraction 判定目标额度池是否已有未禁用的桶确认清零。
// 与严格准入同口径：展示取整为 0% 的正余额不算清零，仍需刷新确认。
func HasDepletedQuotaBucket(snap *model.AccountQuotaSnapshot, family string) bool {
	if !quotaSnapshotAvailable(snap) {
		return false
	}
	for _, q := range FamilyQuotaBuckets(snap, family) {
		if !q.Disabled && isFiniteFraction(q.RemainingFraction) && (q.IsExhausted || q.RemainingFraction <= 0) {
			return true
		}
	}
	return false
}

// FamilyQuotaBuckets 收集指定额度池（或 "default" 全局）的配额桶（保留 Disabled 状态供调用方按语义区分“禁用非清零”与“禁用不健康”）。
// 在 "default" 全局扫描时自动跳过无窗口、无重置时间且未耗尽的无 quotaInfo 占位模型条目。
func FamilyQuotaBuckets(snap *model.AccountQuotaSnapshot, family string) []model.ModelQuotaInfo {
	if snap == nil {
		return nil
	}
	var raw []model.ModelQuotaInfo
	if family == "default" {
		for _, g := range snap.Groups {
			raw = append(raw, g.Buckets...)
		}
		raw = append(raw, snap.Models...)
	} else {
		if weekly := FamilyWeeklyQuota(snap, family); weekly != nil {
			raw = append(raw, *weekly)
		}
		raw = append(raw, FamilyFiveHourQuotas(snap, family)...)
	}
	if family != "default" {
		return raw
	}
	out := make([]model.ModelQuotaInfo, 0, len(raw))
	for _, q := range raw {
		if q.Disabled || (q.Window == model.QuotaWindowUnknown && !q.IsExhausted && q.RemainingFraction <= 0 && q.ResetTimeEpochSeconds == nil) {
			continue
		}
		out = append(out, q)
	}
	return out
}

// IsAccountBelowThreshold 判定账号在指定模型族上的配额是否低于安全门槛
func IsAccountBelowThreshold(snap *model.AccountQuotaSnapshot, family string, thresholds model.QuotaThresholds) bool {
	return quotaSnapshotAvailable(snap) && !familyQuotaAbove(snap, family, candidateMinFraction(thresholds.Weekly), candidateMinFraction(thresholds.FiveHour))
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

// CredentialExpired 判定账号凭据是否失效（状态 EXPIRED 或配额快照呈现凭据失效特征）。
func CredentialExpired(acc model.AccountInfo, snap *model.AccountQuotaSnapshot) bool {
	if acc.Status == model.AccountStatusExpired {
		return true
	}
	if snap == nil || snap.ErrorMessage == nil {
		return false
	}
	return model.IsCredentialFailureMessage(*snap.ErrorMessage)
}

// HasUsableCredential 判定账号是否持有可用凭据。
func HasUsableCredential(acc model.AccountInfo) bool {
	return acc.Tokens.HasUsableAccessToken(time.Now()) || strings.TrimSpace(acc.Tokens.RefreshToken) != ""
}

// hasHealthyOrdinaryQuota 判定普通模型族（Gemini / Claude）是否存在健康的可用配额：
//   - 至少存在周桶或 5h 桶之一，不因缺失某一窗口或上游未下发/刚过期的 resetTime 拒之门外；
//   - 周桶与 5h 桶只要存在，均须未禁用、未耗尽且真实余量严格高于配置阈值。
func hasHealthyOrdinaryQuota(snap *model.AccountQuotaSnapshot, family string, thresholds model.QuotaThresholds) bool {
	return quotaSnapshotAvailable(snap) && familyQuotaAbove(snap, family, candidateMinFraction(thresholds.Weekly), candidateMinFraction(thresholds.FiveHour))
}

// IsEligibleForWeeklyResetSelection 严格策略（故障转移 / 重置优先）的配额准入。
//
// 仅校验证明存在健康的真实余量，不再因上游对未消耗满额桶省略 resetTime、
// 刚过重置时刻尚未刷新，或汇总接口降级仅剩 5h 窗口而阻断有额度的账号；
// 排序阶段仍严格优先具备有效未来重置时间的临期账号，无重置时间的满血账号自动作为顺位替补。
func IsEligibleForWeeklyResetSelection(
	snap *model.AccountQuotaSnapshot,
	family string,
	thresholds model.QuotaThresholds,
	_ int64,
) bool {
	return hasHealthyOrdinaryQuota(snap, family, thresholds)
}

// isEligibleForHealthyRoutingPool 保留会话型策略的健康池准入，允许冷启动无快照或仅有单窗口。
func isEligibleForHealthyRoutingPool(
	snap *model.AccountQuotaSnapshot,
	family string,
	thresholds model.QuotaThresholds,
	_ int64,
) bool {
	if snap == nil {
		return true
	}
	return hasHealthyOrdinaryQuota(snap, family, thresholds)
}

// HasFiveHourQuotaRemaining
// 限流账号直接不可用；周额度耗尽则不可用；5h 桶任一非零即可用。
func HasFiveHourQuotaRemaining(
	snap *model.AccountQuotaSnapshot,
	family string,
	isRateLimited bool,
) bool {
	if isRateLimited || !quotaSnapshotAvailable(snap) {
		return false
	}
	weekly := lowestWeeklyBucket(snap, family)
	if weekly != nil && !quotaAboveFraction(*weekly, 0) {
		return false
	}
	found, remaining := false, false
	visitFiveHourBuckets(snap, family, func(q *model.ModelQuotaInfo) {
		found = true
		remaining = remaining || quotaAboveFraction(*q, 0)
	})
	return remaining || !found && weekly != nil
}

// IsNearDeath 判定账号是否处于濒死状态（效用排序与 SWRR 加速的输入）。
// 判据只使用真实 RemainingFraction 与 IsExhausted：展示取整为 0% 的正余额
// 不算清零，阈值门槛与准入、冷却、恢复保持一致。
func IsNearDeath(
	acc model.AccountInfo,
	snap *model.AccountQuotaSnapshot,
	family string,
	thresholds model.QuotaThresholds,
) bool {
	if CredentialExpired(acc, snap) || !quotaSnapshotAvailable(snap) {
		return true
	}
	weekly, fiveHour := lowestWeeklyBucket(snap, family), lowestFiveHourBucket(snap, family)
	return quotaWindowsLow(weekly, fiveHour, thresholds)
}

// 效用排序和轮询加权看代表桶。严格准入仍需检查全部 5h 桶。
func quotaWindowsLow(weekly, fiveHour *model.ModelQuotaInfo, thresholds model.QuotaThresholds) bool {
	return weekly == nil && fiveHour == nil ||
		fiveHour != nil && QuotaIsLow(*fiveHour, thresholds.FiveHour) ||
		weekly != nil && QuotaIsLow(*weekly, thresholds.Weekly)
}

func allQuotaBalancesPositive(buckets []model.ModelQuotaInfo) bool {
	if len(buckets) == 0 {
		return false
	}
	for _, q := range buckets {
		if !quotaAboveFraction(q, 0) {
			return false
		}
	}
	return true
}
