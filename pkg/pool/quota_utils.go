package pool

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// WeeklyWeightMultiplier 与 CMP AccountUtilityComparator 保持一致：
// 综合紧迫度 = 5h 紧迫分 + 周紧迫分 * 1.5。
const WeeklyWeightMultiplier = 1.5

// FamilyWeeklyQuota 提取指定模型族的周配额槽位。
// 优先 Groups，其次 Models；多槽位取剩余最少者。独立 Argon 有 summary 时不从 Models 补窗口。
func FamilyWeeklyQuota(snap *model.AccountQuotaSnapshot, family string) *model.ModelQuotaInfo {
	return pickLowestQuota(familyWeeklyQuotas(snap, family))
}

func familyWeeklyQuotas(snap *model.AccountQuotaSnapshot, family string) []model.ModelQuotaInfo {
	if snap == nil {
		return nil
	}
	target := strings.ToLower(family)
	if target == model.QuotaGroupGeminiArgon && !hasIndependentArgonQuota(snap) {
		target = "gemini"
	}

	var candidates []model.ModelQuotaInfo
	for _, g := range snap.Groups {
		for _, b := range g.Buckets {
			if quotaBucketMatches(g, b, target) && b.Window == model.QuotaWindowWeekly {
				candidates = append(candidates, b)
			}
		}
	}
	if len(candidates) == 0 && (target != model.QuotaGroupGeminiArgon || len(snap.Groups) == 0) {
		for _, m := range snap.Models {
			if m.Window != model.QuotaWindowWeekly {
				continue
			}
			if modelFamilyMatches(m, target) {
				candidates = append(candidates, m)
			}
		}
	}
	return candidates
}

// FamilyFiveHourQuotas 提取指定模型族的全部 5 小时配额桶。
// 优先 Groups，其次 Models；返回全部桶供“全部达标”判断。独立 Argon 有 summary 时不从 Models 补窗口。
func FamilyFiveHourQuotas(snap *model.AccountQuotaSnapshot, family string) []model.ModelQuotaInfo {
	return dedupeQuota(familyFiveHourQuotas(snap, family))
}

func familyFiveHourQuotas(snap *model.AccountQuotaSnapshot, family string) []model.ModelQuotaInfo {
	if snap == nil {
		return nil
	}
	target := strings.ToLower(family)
	if target == model.QuotaGroupGeminiArgon && !hasIndependentArgonQuota(snap) {
		target = "gemini"
	}

	var result []model.ModelQuotaInfo
	for _, g := range snap.Groups {
		for _, b := range g.Buckets {
			if quotaBucketMatches(g, b, target) && b.Window == model.QuotaWindowFiveHour {
				result = append(result, b)
			}
		}
	}
	if len(result) == 0 && (target != model.QuotaGroupGeminiArgon || len(snap.Groups) == 0) {
		for _, m := range snap.Models {
			if m.Window != model.QuotaWindowFiveHour {
				continue
			}
			if modelFamilyMatches(m, target) {
				result = append(result, m)
			}
		}
	}
	return result
}

func modelFamilyMatches(q model.ModelQuotaInfo, target string) bool {
	if isArgonQuota(q) {
		return target == model.QuotaGroupGeminiArgon && !q.Disabled
	}
	if target == model.QuotaGroupGeminiArgon {
		return false
	}
	if q.Family != nil && strings.TrimSpace(*q.Family) != "" {
		return strings.EqualFold(*q.Family, target)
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

// pickLowestQuota 选取剩余比例最低的槽位（耗尽优先），与 CMP 的 minWith 语义一致。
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

// IsQuotaZero 判定账号在指定模型族上的配额是否真正清零 (0%，1:1 对齐 CMP AccountQuotaEvaluator.isQuotaZero)
func IsQuotaZero(snap *model.AccountQuotaSnapshot, family string) bool {
	if snap == nil || snap.IsForbidden || snap.IsError {
		return false
	}
	weekly := FamilyWeeklyQuota(snap, family)
	fiveHours := FamilyFiveHourQuotas(snap, family)
	if weekly == nil && len(fiveHours) == 0 {
		return true
	}
	isExhausted := func(q model.ModelQuotaInfo) bool {
		if family == model.QuotaGroupGeminiArgon {
			// Argon 路由使用实际余量，不能把取整为 0% 的非零余额误报为耗尽。
			return q.IsExhausted || q.RemainingFraction <= 0
		}
		return QuotaExhausted(q)
	}
	if weekly != nil && isExhausted(*weekly) {
		return true
	}
	for _, q := range fiveHours {
		if isExhausted(q) {
			return true
		}
	}
	return false
}

// IsAccountBelowThreshold 判定账号在指定模型族上的配额是否低于安全门槛（1:1 对齐 CMP AccountQuotaEvaluator.isAccountBelowThreshold）
func IsAccountBelowThreshold(snap *model.AccountQuotaSnapshot, family string, thresholdPercent int) bool {
	if snap == nil || snap.IsForbidden || snap.IsError {
		return false
	}
	if family == model.QuotaGroupGeminiArgon {
		return !eligibleArgonQuota(snap, effectiveCandidateMinPercent(thresholdPercent), time.Now().Unix())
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

// IsEligibleForWeeklyResetSelection 严格准入：要求目标模型族的完整配额证据。
//
// 判定口径（与单账号直通 passDirectModelRouting、健康池 isEligibleForHealthyRoutingPool 对齐）：
//   - 周桶必须存在、未耗尽、真实余量正数，且重置时间是有效未来时间；
//   - 5h 桶「存在则全部严格高于阈值」，但**不要求必须存在**。
//
// 为什么 5h 桶不再强制存在：上游降级响应或新模型未开 5h 限制时，快照可能只带周窗口。
// 旧实现对此直接返回 false，导致同一份快照下 Failover / Reset First 拒绝该账号，
// 而 Sticky / RR 与单账号直通都放行——表现为「账号池里有多个号却全部 429，
// 删到只剩一个反而能用」。这种随账号数反向退化的行为比一次额外 429 更难排查，
// 故此处以周桶作为唯一充分证据，5h 存在时仍作为额外下限参与校验。
func IsEligibleForWeeklyResetSelection(
	snap *model.AccountQuotaSnapshot,
	family string,
	thresholdPercent int,
	nowSec int64,
) bool {
	if family == model.QuotaGroupGeminiArgon {
		return eligibleArgonQuota(snap, effectiveCandidateMinPercent(thresholdPercent), nowSec)
	}
	if snap == nil || snap.IsForbidden || snap.IsError {
		return false
	}
	weekly := FamilyWeeklyQuota(snap, family)
	if weekly == nil || weekly.IsExhausted ||
		!isFiniteFraction(weekly.RemainingFraction) || weekly.RemainingFraction <= 0 ||
		weekly.ResetTimeEpochSeconds == nil ||
		*weekly.ResetTimeEpochSeconds <= 0 || *weekly.ResetTimeEpochSeconds <= nowSec {
		return false
	}
	// 5h 桶是可选的额外约束：有则必须全部达标，没有则以周桶为唯一依据。
	thresholdFraction := float64(effectiveCandidateMinPercent(thresholdPercent)) / 100.0
	for _, q := range FamilyFiveHourQuotas(snap, family) {
		if q.IsExhausted || !isFiniteFraction(q.RemainingFraction) || q.RemainingFraction <= thresholdFraction {
			return false
		}
	}
	return true
}

// isEligibleForHealthyRoutingPool 保留会话型策略的健康池准入，允许缺失快照或仅有单窗口。
func isEligibleForHealthyRoutingPool(
	snap *model.AccountQuotaSnapshot,
	family string,
	thresholdPercent int,
	nowSec int64,
) bool {
	if family == model.QuotaGroupGeminiArgon {
		return eligibleArgonQuota(snap, effectiveCandidateMinPercent(thresholdPercent), nowSec)
	}
	if snap == nil {
		return true
	}
	if snap.IsForbidden || snap.IsError {
		return false
	}

	weekly := FamilyWeeklyQuota(snap, family)
	fiveHours := FamilyFiveHourQuotas(snap, family)
	if weekly == nil && len(fiveHours) == 0 {
		return false
	}

	if weekly != nil {
		if QuotaExhausted(*weekly) || !isFiniteFraction(weekly.RemainingFraction) {
			return false
		}
		if weekly.ResetTimeEpochSeconds != nil {
			reset := *weekly.ResetTimeEpochSeconds
			if reset > 0 && reset <= nowSec {
				return false
			}
		}
	}

	if len(fiveHours) > 0 {
		for _, q := range fiveHours {
			frac := q.RemainingFraction
			if q.IsExhausted || q.Percentage <= thresholdPercent ||
				!isFiniteFraction(frac) || frac <= float64(thresholdPercent)/100.0 {
				return false
			}
		}
		return true
	}

	return weekly != nil
}

// HasFiveHourQuotaRemaining 与 CMP hasFiveHourQuotaRemaining 对齐：
// 限流账号直接不可用；周额度耗尽则不可用；5h 桶任一非零即可用。
func HasFiveHourQuotaRemaining(
	snap *model.AccountQuotaSnapshot,
	family string,
	isRateLimited bool,
) bool {
	if isRateLimited {
		return false
	}
	if family == model.QuotaGroupGeminiArgon {
		return eligibleArgonQuota(snap, 0, time.Now().Unix())
	}
	if snap == nil {
		return false
	}
	if snap.IsForbidden || snap.IsError {
		return false
	}

	if weekly := FamilyWeeklyQuota(snap, family); weekly != nil && QuotaExhausted(*weekly) {
		return false
	}

	fiveHours := FamilyFiveHourQuotas(snap, family)
	if len(fiveHours) > 0 {
		for _, q := range fiveHours {
			if !q.IsExhausted && q.Percentage > 0 && isFiniteFraction(q.RemainingFraction) && q.RemainingFraction > 0 {
				return true
			}
		}
		return false
	}

	if weekly := FamilyWeeklyQuota(snap, family); weekly != nil {
		return !QuotaExhausted(*weekly) && isFiniteFraction(weekly.RemainingFraction)
	}
	return true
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
	if family == model.QuotaGroupGeminiArgon {
		return !eligibleArgonQuota(snap, thresholdPercent, time.Now().Unix())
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
	fiveHourFraction := fiveHourFractionOf(fiveHours)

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
	} else if fiveHourFraction <= thresholdFraction+0.00001 && weekly == nil {
		return true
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

// WeeklyUrgencyScore 周配额紧迫分：剩余比例 * 100 * 86400 / max(距周重置秒数, 60)。
func WeeklyUrgencyScore(snap *model.AccountQuotaSnapshot, family string, nowSec int64) float64 {
	if snap == nil || snap.IsForbidden || snap.IsError {
		return 0
	}
	return quotaUrgencyScore(FamilyWeeklyQuota(snap, family), family, nowSec, 86400)
}

// FiveHourUrgencyScore 5 小时窗口紧迫分：剩余比例 * 100 * 3600 / max(距 5h 重置秒数, 60)。
func FiveHourUrgencyScore(snap *model.AccountQuotaSnapshot, family string, nowSec int64) float64 {
	if snap == nil || snap.IsForbidden || snap.IsError {
		return 0
	}
	return quotaUrgencyScore(pickLowestQuota(FamilyFiveHourQuotas(snap, family)), family, nowSec, 3600)
}

func quotaUrgencyScore(quota *model.ModelQuotaInfo, family string, nowSec int64, baselineSeconds float64) float64 {
	if quota == nil || quota.IsExhausted || !isFiniteFraction(quota.RemainingFraction) || quota.RemainingFraction <= 0 {
		return 0
	}
	// 与 IsQuotaZero 一致：Argon 不把取整为 0% 的非零余额视为耗尽。
	if family != model.QuotaGroupGeminiArgon && QuotaExhausted(*quota) {
		return 0
	}
	sec := ResetSeconds(quota, nowSec)
	if sec == nil || *sec <= 0 {
		return 0
	}
	return quota.RemainingFraction * 100 * baselineSeconds / float64(maxInt64(*sec, 60))
}

// CombinedUrgencyScore 双窗口综合紧迫度：5h 紧迫分 + 周紧迫分 * 1.5。
func CombinedUrgencyScore(snap *model.AccountQuotaSnapshot, family string, nowSec int64) float64 {
	return FiveHourUrgencyScore(snap, family, nowSec) + WeeklyUrgencyScore(snap, family, nowSec)*WeeklyWeightMultiplier
}

// IsWeeklyUrgent 周配额是否处于 24 小时临期窗口。
func IsWeeklyUrgent(snap *model.AccountQuotaSnapshot, family string, thresholdPercent int, nowSec int64) bool {
	weekly := FamilyWeeklyQuota(snap, family)
	if weekly == nil || QuotaExhausted(*weekly) {
		return false
	}
	sec := ResetSeconds(weekly, nowSec)
	return sec != nil && *sec >= 1 && *sec <= 86400
}

// IsFiveHourUrgent 5 小时配额是否处于滚动窗口临期区间。
func IsFiveHourUrgent(snap *model.AccountQuotaSnapshot, family string, thresholdPercent int, nowSec int64) bool {
	quota := pickLowestQuota(FamilyFiveHourQuotas(snap, family))
	if quota == nil || quota.IsExhausted {
		return false
	}
	if quota.Percentage <= thresholdPercent || quota.RemainingFraction <= float64(thresholdPercent)/100.0 {
		return false
	}
	sec := ResetSeconds(quota, nowSec)
	return sec != nil && *sec >= 1 && *sec <= 18000
}

// FiveHourFraction 返回 5h 桶中的最小剩余比例。
func FiveHourFraction(snap *model.AccountQuotaSnapshot, family string) float64 {
	return fiveHourFractionOf(FamilyFiveHourQuotas(snap, family))
}

func fiveHourFractionOf(fiveHours []model.ModelQuotaInfo) float64 {
	if len(fiveHours) == 0 {
		return 0
	}
	minFrac := 1.0
	first := true
	for _, q := range fiveHours {
		frac := q.RemainingFraction
		if q.IsExhausted {
			frac = 0
		}
		if !isFiniteFraction(frac) {
			frac = 0
		}
		if first || frac < minFrac {
			minFrac = frac
			first = false
		}
	}
	return minFrac
}

func isFiniteFraction(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 && v <= 1
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

type accountUtilityMetrics struct {
	nearDeath        bool
	weeklyResetSec   *int64
	fiveHourResetSec *int64
	combinedScore    float64
	weeklyFraction   float64
	fiveHourFraction float64
}

func computeUtilityMetrics(acc model.AccountInfo, snap *model.AccountQuotaSnapshot, family string, thresholdPercent int, nowSec int64) accountUtilityMetrics {
	weekly := FamilyWeeklyQuota(snap, family)
	fiveHour := pickLowestQuota(FamilyFiveHourQuotas(snap, family))

	m := accountUtilityMetrics{
		nearDeath:        IsNearDeath(acc, snap, family, thresholdPercent),
		combinedScore:    CombinedUrgencyScore(snap, family, nowSec),
		fiveHourFraction: FiveHourFraction(snap, family),
	}
	if weekly != nil {
		m.weeklyFraction = weekly.RemainingFraction
		if weekly.IsExhausted {
			m.weeklyFraction = 0
		}
		m.weeklyResetSec = ResetSeconds(weekly, nowSec)
		if m.weeklyResetSec != nil && *m.weeklyResetSec <= 0 {
			m.weeklyResetSec = nil
		}
	} else {
		m.weeklyFraction = m.fiveHourFraction
	}
	if fiveHour != nil {
		m.fiveHourResetSec = ResetSeconds(fiveHour, nowSec)
		if m.fiveHourResetSec != nil && *m.fiveHourResetSec <= 0 {
			m.fiveHourResetSec = nil
		}
	}
	return m
}

// CompareAccountUtility 与 CMP AccountUtilityComparator 对齐：
// 濒死置底 → 周重置更早优先 → 综合紧迫分更高优先 → 重置时间/余量平局。
//
// 这是对外的便捷入口，内部即时计算两侧指标；需要批量排序时应改用
// compareUtilityMetrics 配合预计算，避免在比较器里反复重算。
func CompareAccountUtility(
	a, b model.AccountInfo,
	snapA, snapB *model.AccountQuotaSnapshot,
	family string,
	thresholdPercent int,
	nowSec int64,
) int {
	ma := computeUtilityMetrics(a, snapA, family, thresholdPercent, nowSec)
	mb := computeUtilityMetrics(b, snapB, family, thresholdPercent, nowSec)
	return compareUtilityMetrics(a, b, ma, mb)
}

// compareUtilityMetrics 只做纯比较，不触发任何配额遍历，供排序预计算后复用。
func compareUtilityMetrics(a, b model.AccountInfo, ma, mb accountUtilityMetrics) int {
	if ma.nearDeath != mb.nearDeath {
		if ma.nearDeath {
			return 1
		}
		return -1
	}
	if ma.nearDeath && mb.nearDeath {
		return compareNormalUtility(a, b, ma, mb)
	}

	if ma.weeklyResetSec != nil && mb.weeklyResetSec != nil && *ma.weeklyResetSec != *mb.weeklyResetSec {
		if *ma.weeklyResetSec < *mb.weeklyResetSec {
			return -1
		}
		return 1
	}

	if ma.combinedScore != mb.combinedScore {
		if ma.combinedScore > mb.combinedScore {
			return -1
		}
		return 1
	}

	aWeeklyReset := int64(math.MaxInt64)
	if ma.weeklyResetSec != nil {
		aWeeklyReset = *ma.weeklyResetSec
	}
	bWeeklyReset := int64(math.MaxInt64)
	if mb.weeklyResetSec != nil {
		bWeeklyReset = *mb.weeklyResetSec
	}
	if aWeeklyReset != bWeeklyReset {
		if aWeeklyReset < bWeeklyReset {
			return -1
		}
		return 1
	}

	aFiveHourReset := int64(math.MaxInt64)
	if ma.fiveHourResetSec != nil {
		aFiveHourReset = *ma.fiveHourResetSec
	}
	bFiveHourReset := int64(math.MaxInt64)
	if mb.fiveHourResetSec != nil {
		bFiveHourReset = *mb.fiveHourResetSec
	}
	if aFiveHourReset != bFiveHourReset {
		if aFiveHourReset < bFiveHourReset {
			return -1
		}
		return 1
	}

	return compareNormalUtility(a, b, ma, mb)
}

func compareNormalUtility(a, b model.AccountInfo, ma, mb accountUtilityMetrics) int {
	if ma.weeklyFraction != mb.weeklyFraction {
		if ma.weeklyFraction > mb.weeklyFraction {
			return -1
		}
		return 1
	}

	aWeeklyReset := int64(math.MaxInt64)
	if ma.weeklyResetSec != nil {
		aWeeklyReset = *ma.weeklyResetSec
	}
	bWeeklyReset := int64(math.MaxInt64)
	if mb.weeklyResetSec != nil {
		bWeeklyReset = *mb.weeklyResetSec
	}
	if aWeeklyReset != bWeeklyReset {
		if aWeeklyReset < bWeeklyReset {
			return -1
		}
		return 1
	}

	if ma.fiveHourFraction != mb.fiveHourFraction {
		if ma.fiveHourFraction > mb.fiveHourFraction {
			return -1
		}
		return 1
	}

	aFiveHourReset := int64(math.MaxInt64)
	if ma.fiveHourResetSec != nil {
		aFiveHourReset = *ma.fiveHourResetSec
	}
	bFiveHourReset := int64(math.MaxInt64)
	if mb.fiveHourResetSec != nil {
		bFiveHourReset = *mb.fiveHourResetSec
	}
	if aFiveHourReset != bFiveHourReset {
		if aFiveHourReset < bFiveHourReset {
			return -1
		}
		return 1
	}

	if a.ID < b.ID {
		return -1
	}
	if a.ID > b.ID {
		return 1
	}
	return 0
}

// SortAccountsByUtility 按 CMP AccountUtilityComparator 对候选账号排序。
//
// 与 SortAccountsByResetPriority 一致：先为每个账号预算一次效用指标，再在比较器里
// 只用预算结果比较。旧实现把 computeUtilityMetrics 放进比较器，相当于 O(N log N)
// 次桶遍历与快照拷贝，账号数量上来后是纯浪费。
func SortAccountsByUtility(
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	family string,
	thresholdPercent int,
) []model.AccountInfo {
	if len(accounts) <= 1 {
		return accounts
	}
	nowSec := time.Now().Unix()
	sorted := make([]model.AccountInfo, len(accounts))
	copy(sorted, accounts)

	metrics := make(map[string]accountUtilityMetrics, len(sorted))
	for i := range sorted {
		var snap *model.AccountQuotaSnapshot
		if quotas != nil {
			if v, ok := quotas[sorted[i].ID]; ok {
				cp := v
				snap = &cp
			}
		}
		metrics[sorted[i].ID] = computeUtilityMetrics(sorted[i], snap, family, thresholdPercent, nowSec)
	}

	sort.SliceStable(sorted, func(i, j int) bool {
		return compareUtilityMetrics(sorted[i], sorted[j], metrics[sorted[i].ID], metrics[sorted[j].ID]) < 0
	})
	return sorted
}
