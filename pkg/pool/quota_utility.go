package pool

import (
	"cmp"
	"math"
	"slices"
	"sort"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	weeklyScoreBaselineSeconds   = 24 * 60 * 60
	fiveHourScoreBaselineSeconds = 60 * 60
	weeklyUrgentWindowSeconds    = 24 * 60 * 60
	fiveHourUrgentWindowSeconds  = 5 * 60 * 60
)

// WeeklyUrgencyScore 周配额紧迫分：剩余比例 * 100 * 86400 / max(距周重置秒数, 60)。
func WeeklyUrgencyScore(snap *model.AccountQuotaSnapshot, family string, nowSec int64) float64 {
	if !quotaSnapshotAvailable(snap) {
		return 0
	}
	return quotaUrgencyScore(FamilyWeeklyQuota(snap, family), nowSec, weeklyScoreBaselineSeconds)
}

// FiveHourUrgencyScore 5 小时窗口紧迫分：剩余比例 * 100 * 3600 / max(距 5h 重置秒数, 60)。
func FiveHourUrgencyScore(snap *model.AccountQuotaSnapshot, family string, nowSec int64) float64 {
	if !quotaSnapshotAvailable(snap) {
		return 0
	}
	return quotaUrgencyScore(pickLowestQuota(FamilyFiveHourQuotas(snap, family)), nowSec, fiveHourScoreBaselineSeconds)
}

func quotaUrgencyScore(quota *model.ModelQuotaInfo, nowSec int64, baselineSeconds float64) float64 {
	if quota == nil || QuotaExhausted(*quota) || !isFiniteFraction(quota.RemainingFraction) {
		return 0
	}
	sec := futureResetSeconds(quota, nowSec)
	if sec == nil {
		return 0
	}
	return quota.RemainingFraction * 100 * baselineSeconds / float64(max(*sec, 60))
}

// CombinedUrgencyScore 双窗口综合紧迫度：5h 紧迫分 + 周紧迫分 * 1.5。
func CombinedUrgencyScore(snap *model.AccountQuotaSnapshot, family string, nowSec int64) float64 {
	if !quotaSnapshotAvailable(snap) {
		return 0
	}
	weekly, fiveHour := ExtractFamilyQuotaInfo(snap, family)
	_, combined := windowUrgencyScores(weekly, fiveHour, nowSec)
	return combined
}

func windowUrgencyScores(weekly, fiveHour *model.ModelQuotaInfo, nowSec int64) (fiveHourScore, combinedScore float64) {
	fiveHourScore = quotaUrgencyScore(fiveHour, nowSec, fiveHourScoreBaselineSeconds)
	weeklyScore := quotaUrgencyScore(weekly, nowSec, weeklyScoreBaselineSeconds)
	return fiveHourScore, fiveHourScore + weeklyScore*WeeklyWeightMultiplier
}

// IsWeeklyUrgent 周配额是否高于阈值且处于 24 小时临期窗口。
func IsWeeklyUrgent(snap *model.AccountQuotaSnapshot, family string, thresholdPercent int, nowSec int64) bool {
	return quotaWindowUrgent(FamilyWeeklyQuota(snap, family), thresholdPercent, nowSec, weeklyUrgentWindowSeconds)
}

// IsFiveHourUrgent 5 小时配额是否高于阈值且处于滚动窗口临期区间。
func IsFiveHourUrgent(snap *model.AccountQuotaSnapshot, family string, thresholdPercent int, nowSec int64) bool {
	fiveHour := pickLowestQuota(FamilyFiveHourQuotas(snap, family))
	return quotaWindowUrgent(fiveHour, thresholdPercent, nowSec, fiveHourUrgentWindowSeconds)
}

func quotaWindowUrgent(quota *model.ModelQuotaInfo, thresholdPercent int, nowSec, windowSeconds int64) bool {
	if quota == nil || QuotaIsLow(*quota, thresholdPercent) {
		return false
	}
	sec := futureResetSeconds(quota, nowSec)
	return sec != nil && *sec <= windowSeconds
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
	fiveHours := FamilyFiveHourQuotas(snap, family)
	fiveHour := pickLowestQuota(fiveHours)
	available := quotaSnapshotAvailable(snap)
	m := accountUtilityMetrics{
		nearDeath:        !available || CredentialExpired(acc, snap) || quotaWindowsLow(weekly, fiveHour, thresholdPercent),
		weeklyResetSec:   futureResetSeconds(weekly, nowSec),
		fiveHourResetSec: futureResetSeconds(fiveHour, nowSec),
		fiveHourFraction: fiveHourFractionOf(fiveHours),
	}
	if available {
		_, m.combinedScore = windowUrgencyScores(weekly, fiveHour, nowSec)
	}
	if weekly == nil {
		m.weeklyFraction = m.fiveHourFraction
	} else if !weekly.IsExhausted {
		m.weeklyFraction = weekly.RemainingFraction
	}
	return m
}

func futureResetSeconds(quota *model.ModelQuotaInfo, nowSec int64) *int64 {
	sec := ResetSeconds(quota, nowSec)
	if sec == nil || *sec <= 0 {
		return nil
	}
	return sec
}

func resetSortValue(seconds *int64) int64 {
	if seconds == nil {
		return math.MaxInt64
	}
	return *seconds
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

	// 统一先比有效周重置时间，缺失或过期排最后，避免混用首要排序键破坏传递性。
	if c := cmp.Compare(resetSortValue(ma.weeklyResetSec), resetSortValue(mb.weeklyResetSec)); c != 0 {
		return c
	}

	if ma.combinedScore != mb.combinedScore {
		if ma.combinedScore > mb.combinedScore {
			return -1
		}
		return 1
	}

	if c := cmp.Compare(resetSortValue(ma.fiveHourResetSec), resetSortValue(mb.fiveHourResetSec)); c != 0 {
		return c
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

	if c := cmp.Compare(resetSortValue(ma.weeklyResetSec), resetSortValue(mb.weeklyResetSec)); c != 0 {
		return c
	}

	if ma.fiveHourFraction != mb.fiveHourFraction {
		if ma.fiveHourFraction > mb.fiveHourFraction {
			return -1
		}
		return 1
	}

	if c := cmp.Compare(resetSortValue(ma.fiveHourResetSec), resetSortValue(mb.fiveHourResetSec)); c != 0 {
		return c
	}

	if a.ID < b.ID {
		return -1
	}
	if a.ID > b.ID {
		return 1
	}
	return 0
}

// SortAccountsByUtility 优先非濒死账号，按有效周重置升序（缺失或过期最后）、
// 综合紧迫分降序、5h 重置升序及常规效用兜底排序；双方濒死时仅比较常规效用。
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
	sorted := slices.Clone(accounts)

	metrics := make(map[string]accountUtilityMetrics, len(sorted))
	for i := range sorted {
		var snap *model.AccountQuotaSnapshot
		if v, ok := quotas[sorted[i].ID]; ok {
			snap = &v
		}
		metrics[sorted[i].ID] = computeUtilityMetrics(sorted[i], snap, family, thresholdPercent, nowSec)
	}

	sort.SliceStable(sorted, func(i, j int) bool {
		return compareUtilityMetrics(sorted[i], sorted[j], metrics[sorted[i].ID], metrics[sorted[j].ID]) < 0
	})
	return sorted
}
