package reports

import (
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

const (
	liveWindowMinDeltaFraction = 0.05
	livePreciseWeeklyMinDelta  = 0.02
	liveWindowMinCoverageRatio = 0.80
	liveActiveWeightFactor     = 0.85
	liveColdWeightFactor       = 0.60

	quotaSampleSourceSealed = "sealed"
	quotaSampleSourceActive = "active"
	quotaSampleSourceCold   = "cold"
)

type liveWindowEvaluation struct {
	Snapshot *model.QuotaWindowLiveSnapshot
	Sample   *evaluatedLocalSample
	Backfill *quotaledger.QuotaLocalBackfill
}

type accountLiveSampleResult struct {
	Account  model.QuotaAccountWindowSample
	FiveHour *evaluatedLocalSample
	Weekly   *evaluatedLocalSample
}

func liveMinDelta(window string, precise bool) float64 {
	if window == model.QuotaWindowWeekly && precise {
		return livePreciseWeeklyMinDelta
	}
	return liveWindowMinDeltaFraction
}

// 进度提示和本机入样共用一次判断。只有能配对起止余量的精细周样本才降低门槛。
func liveEstimatePending(rec *quotaledger.QuotaCapacityWindowRecord, metrics repricedWindowMetrics, legacy bool) *model.QuotaEstimateProgress {
	switch {
	case hasSharedQuotaPoolReason(rec.DirtyReasons):
		return &model.QuotaEstimateProgress{Reason: dirtyReasonSharedQuotaPool}
	case rec.ReqCount == 0 && slices.Contains(rec.DirtyReasons, dirtyReasonIncompleteUsage):
		return &model.QuotaEstimateProgress{Reason: dirtyReasonIncompleteUsage}
	case rec.ReqCount <= 0 || metrics.TotalTokens <= 0:
		return &model.QuotaEstimateProgress{Reason: "no_matching_logs"}
	case metrics.CoverageRatio < liveWindowMinCoverageRatio:
		return &model.QuotaEstimateProgress{Reason: "pricing_coverage", Percent: metrics.CoverageRatio * 100, RequiredPercent: liveWindowMinCoverageRatio * 100}
	case metrics.CostUSD <= 0:
		return &model.QuotaEstimateProgress{Reason: "zero_cost"}
	case rec.CleanDeltaFraction <= 0 || rec.CleanDeltaFraction > 1:
		return &model.QuotaEstimateProgress{Reason: "quota_change"}
	}
	// 旧台账没有分段精度标记，只从能归属到本机调用的扣减和末次结算余量推断。
	precise := rec.HasPreciseCleanSegment || isHighPrecisionFraction(rec.CleanDeltaFraction) ||
		(rec.DirtyDeltaFraction == 0 && isHighPrecisionFraction(rec.LastCleanFraction))
	minimum := liveMinDelta(rec.Window, !legacy && precise)
	reason := "matched_usage"
	if legacy {
		reason = "window_usage"
	}
	if rec.CleanDeltaFraction < minimum {
		return &model.QuotaEstimateProgress{Reason: reason, Percent: rec.CleanDeltaFraction * 100, RequiredPercent: minimum * 100}
	}
	return nil
}

// 活跃台账和回查日志共用本机估算，均不写入社区待发队列。
func buildLiveWindowSample(
	rec *quotaledger.QuotaCapacityWindowRecord,
	email, planTier, source string,
	legacy bool,
	metrics repricedWindowMetrics,
	nowMS int64,
) *evaluatedLocalSample {
	if rec.StandbyFull || rec.IsSpecialSubBucket || (rec.Family != "claude" && rec.Family != "gemini") ||
		(rec.Window != model.QuotaWindowFiveHour && rec.Window != model.QuotaWindowWeekly) {
		return nil
	}
	observedAt := quotaSampleTime(*rec)
	if observedAt <= 0 {
		observedAt = nowMS
	}
	if float64(nowMS-observedAt) > localSampleMaxAgeDays*24*60*60*1000 {
		return nil
	}
	factor := liveActiveWeightFactor
	if source == quotaSampleSourceCold {
		factor = liveColdWeightFactor
	}
	incompleteRatio := float64(rec.IncompleteCalls) / float64(rec.ReqCount)
	quality := math.Max(0.2, metrics.CoverageRatio*(1-0.5*incompleteRatio))
	return &evaluatedLocalSample{
		AccountID:    rec.AccountID,
		Email:        email,
		Source:       source,
		RequestCount: rec.ReqCount,
		ObservedAtMs: observedAt,
		PlanTier:     planTier,
		Family:       rec.Family,
		Window:       rec.Window,
		CleanDelta:   rec.CleanDeltaFraction,
		FullCostUSD:  metrics.CostUSD / rec.CleanDeltaFraction,
		FullTokens:   float64(metrics.TotalTokens) / rec.CleanDeltaFraction,
		Weight:       rec.CleanDeltaFraction * factor * quality,
		Metrics:      metrics,
		IsLive:       true,
		FallbackOnly: source == quotaSampleSourceCold && legacy,
	}
}

// mergeLocalWindowSamples 组合同一窗口的本机估算样本：
// 已封存样本与进行中活跃台账样本直接共同参与估算；冷态回填仅在两者皆空时兜底初估。
func mergeLocalWindowSamples(sealed, liveActive, liveCold []evaluatedLocalSample) []evaluatedLocalSample {
	// 历史初估与当前初估遵循相同优先级，优先使用有独立实测依据的周期。
	for i := range sealed {
		appendLiveSampleByKind(&sealed[i], &liveActive, &liveCold)
	}
	if len(liveActive) > 0 {
		return liveActive
	}
	return liveCold
}

func appendLiveSampleByKind(sample *evaluatedLocalSample, active, cold *[]evaluatedLocalSample) {
	if sample == nil {
		return
	}
	if sample.FallbackOnly {
		*cold = append(*cold, *sample)
		return
	}
	*active = append(*active, *sample)
}

func resolveAccountEmailFromSnapshot(info accountTierSnapshot) string {
	if email := strings.TrimSpace(info.Account.Profile.Email); email != "" {
		return email
	}
	if info.Snapshot != nil {
		if email := strings.TrimSpace(info.Snapshot.Email); email != "" {
			return email
		}
	}
	return ""
}

func resolveSampleAccountEmail(accountID string, accIndex map[string]accountTierSnapshot) string {
	entry, ok := accIndex[accountID]
	if !ok {
		return ""
	}
	return resolveAccountEmailFromSnapshot(entry)
}

func sampleSourcePriority(source string) int {
	switch source {
	case quotaSampleSourceActive:
		return 0
	case quotaSampleSourceCold:
		return 1
	case quotaSampleSourceSealed:
		return 2
	default:
		return 3
	}
}

func buildWindowSampleEvidences(
	filtered []evaluatedLocalSample,
	identities *store.OfficialIdentityRegistry,
) []model.QuotaWindowSampleEvidence {
	if len(filtered) == 0 {
		return nil
	}
	out := make([]model.QuotaWindowSampleEvidence, 0, len(filtered))
	for _, sp := range filtered {
		out = append(out, model.QuotaWindowSampleEvidence{
			AccountID:            sp.AccountID,
			Email:                sp.Email,
			Source:               sp.Source,
			ConsumedPercent:      sp.CleanDelta * 100,
			ObservedCostUSD:      sp.Metrics.CostUSD,
			ObservedTokens:       sp.Metrics.TotalTokens,
			ProjectedFullCostUSD: sp.FullCostUSD,
			ProjectedFullTokens:  sp.FullTokens,
			RequestCount:         sp.RequestCount,
			CostLowerBound:       sp.Metrics.HasLowerBound,
			ObservedAtMs:         sp.ObservedAtMs,
			Models:               buildSampleTopModels(sp.Metrics, identities),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		pi, pj := sampleSourcePriority(out[i].Source), sampleSourcePriority(out[j].Source)
		if pi != pj {
			return pi < pj
		}
		if out[i].ObservedAtMs != out[j].ObservedAtMs {
			return out[i].ObservedAtMs > out[j].ObservedAtMs
		}
		if out[i].ConsumedPercent != out[j].ConsumedPercent {
			return out[i].ConsumedPercent > out[j].ConsumedPercent
		}
		if out[i].AccountID != out[j].AccountID {
			return out[i].AccountID < out[j].AccountID
		}
		return out[i].ProjectedFullCostUSD > out[j].ProjectedFullCostUSD
	})
	return out
}

// 旧缓存只有分位数时只展示中位数，不能把四分位数当成极值。
func resolveQuantileBounds(q *quotaledger.QuotaBenchmarkQuantiles) (*float64, *float64) {
	if q.Min <= 0 || q.Min > q.P50 || q.P50 > q.Max {
		return nil, nil
	}
	return &q.Min, &q.Max
}

// 冷启动时优先配对日志中的同周期快照。终态记录的快照可能晚于请求开始，
// 此时该请求本身可能已扣额，不能再拿它当作起点之后的用量。
func coldObservation(logs []resolvedSegmentLog, startMS, endMS int64, remaining float64, window string) (matched []resolvedSegmentLog, delta float64, baselineMS int64) {
	// 长请求的开始时间和日志携带的快照时间未必同序。遇回升时只取最后一次回升以后的记录。
	sort.SliceStable(logs, func(i, j int) bool { return logs[i].SnapshotMS < logs[j].SnapshotMS })
	var baseline, last float64
	hasSnapshot, hasLegacy, rebound := false, false, false
	for _, log := range logs {
		if log.Remaining == nil {
			hasLegacy = true
			continue
		}
		// 窗口重置初期的调用可能仍携带上一周期的缓存快照，不能当作本周期起点或阻断旧日志回退。
		if log.SnapshotMS > 0 && log.SnapshotMS < startMS {
			continue
		}
		hasSnapshot = true
		// 日志只精确到秒，不能把末次快照所在的同一秒当作起点。
		if log.SnapshotMS <= 0 || log.SnapshotMS/1000 >= endMS/1000 || *log.Remaining < 0 || *log.Remaining > 1 {
			continue
		}
		if baselineMS == 0 || *log.Remaining > last+0.02 {
			rebound = baselineMS != 0
			baselineMS, baseline = log.SnapshotMS, *log.Remaining
		}
		last = *log.Remaining
	}
	if !hasSnapshot {
		return logs, quotaDelta(1, remaining), 0
	}
	if baselineMS == 0 {
		// 升级前已有旧日志、升级后仅带最新一份快照时，允许回退整窗低置信初估（不持久化）。
		if hasLegacy && quotaDelta(1, remaining) >= liveWindowMinDeltaFraction {
			return logs, quotaDelta(1, remaining), 0
		}
		return logs, 0, 0
	}
	if remaining > last+0.02 {
		return logs, 0, 0
	}
	delta = max(0, quotaDelta(baseline, remaining))
	// 升级前的旧日志可能没有余量。仅当配对段不足且确有更早的旧请求时，才尝试整窗低置信初估。
	minimum := liveMinDelta(window, isHighPrecisionFraction(remaining) || isHighPrecisionFraction(delta))
	if !rebound && delta > 0 && delta < minimum && quotaDelta(1, remaining) >= liveWindowMinDeltaFraction {
		for _, log := range logs {
			if log.Remaining == nil && log.Row.CompletedAtMS() < baselineMS {
				return logs, quotaDelta(1, remaining), 0
			}
		}
	}
	matched = logs[:0]
	for _, log := range logs {
		if log.Row.Timestamp >= baselineMS {
			matched = append(matched, log)
		}
	}
	if len(matched) == 0 {
		return logs, 0, 0 // 有用量但快照太晚，等待下次变动。
	}
	return matched, delta, baselineMS
}

// 回查必须完整覆盖台账，且确实找到了更早的调用。仅换用更大的分母不能产生样本。
func extendsLiveObservation(rec *quotaledger.QuotaCapacityWindowRecord, logs []resolvedSegmentLog, delta float64) bool {
	if delta <= rec.CleanDeltaFraction || len(logs) <= rec.ReqCount || len(rec.CountedLogIDs) != rec.ReqCount {
		return false
	}
	var covered int
	var firstCounted, earliestExtra int64
	for _, log := range logs {
		completed := log.Row.CompletedAtMS()
		if rec.CountedLogIDs[log.Row.ID] {
			covered++
			if firstCounted == 0 || completed < firstCounted {
				firstCounted = completed
			}
		} else if earliestExtra == 0 || completed < earliestExtra {
			earliestExtra = completed
		}
	}
	return covered == rec.ReqCount && earliestExtra > 0 && earliestExtra < firstCounted
}

// 持久化补算段拆分 prefix 时，要求所有未计数请求严格早于已计数区间，避免并发交错重叠。
func strictlyBeforeCounted(rec *quotaledger.QuotaCapacityWindowRecord, logs []resolvedSegmentLog) bool {
	if rec == nil || rec.ReqCount == 0 {
		return true
	}
	if len(rec.CountedLogIDs) != rec.ReqCount {
		return false
	}
	var covered int
	var firstCounted, lastExtra int64
	for _, log := range logs {
		completed := log.Row.CompletedAtMS()
		if rec.CountedLogIDs[log.Row.ID] {
			covered++
			if firstCounted == 0 || completed < firstCounted {
				firstCounted = completed
			}
		} else if completed > lastExtra {
			lastExtra = completed
		}
	}
	return covered == rec.ReqCount && lastExtra > 0 && lastExtra < firstCounted
}

type weightedSampleAccumulator struct {
	costVals          []weightedValue
	tokenVals         []weightedValue
	sumDelta          float64
	sumWeight         float64
	sumSquaredWeights float64
	limitedWeight     float64
	gapReason         model.QuotaConfidenceReason
	includesLive      bool
	sumCoverage       float64
	sumCacheNum       float64
	sumCacheDen       float64
	hasLowerBound     bool
	sumIn             float64
	sumOut            float64
	sumCR             float64
	sumCW             float64
	sumReas           float64
	sumTotal          float64
	modelCosts        map[string]float64
	modelTokens       map[string]float64
}

func accumulateWeightedSamples(filtered []evaluatedLocalSample) weightedSampleAccumulator {
	acc := weightedSampleAccumulator{
		costVals:    make([]weightedValue, len(filtered)),
		tokenVals:   make([]weightedValue, len(filtered)),
		modelCosts:  make(map[string]float64),
		modelTokens: make(map[string]float64),
	}
	for i, sp := range filtered {
		acc.costVals[i] = weightedValue{Value: sp.FullCostUSD, Weight: sp.Weight}
		acc.tokenVals[i] = weightedValue{Value: sp.FullTokens, Weight: sp.Weight}
		acc.sumDelta += sp.CleanDelta
		acc.sumWeight += sp.Weight
		acc.sumSquaredWeights += sp.Weight * sp.Weight
		acc.includesLive = acc.includesLive || sp.IsLive
		if sp.Source == quotaSampleSourceCold || sp.Metrics.HasLowerBound || sp.Metrics.GapReason != "" {
			acc.limitedWeight += sp.Weight
		}
		if acc.gapReason == "" || sp.Metrics.GapReason == model.QuotaReasonUnmatchedUsage {
			acc.gapReason = sp.Metrics.GapReason
		}
		acc.sumCoverage += sp.Metrics.CoverageRatio * sp.Weight
		if sp.Metrics.HasLowerBound {
			acc.hasLowerBound = true
		}
		if sp.Metrics.CacheHitRatio != nil {
			acc.sumCacheNum += *sp.Metrics.CacheHitRatio * sp.Weight
			acc.sumCacheDen += sp.Weight
		}
		if tot := float64(sp.Metrics.TotalTokens); tot > 0 {
			acc.sumIn += (float64(sp.Metrics.InputTokens) / tot) * sp.Weight
			acc.sumOut += (float64(sp.Metrics.OutputTokens) / tot) * sp.Weight
			acc.sumCR += (float64(sp.Metrics.CacheReadTokens) / tot) * sp.Weight
			acc.sumCW += (float64(sp.Metrics.CacheWriteTokens) / tot) * sp.Weight
			acc.sumReas += (float64(sp.Metrics.ReasoningTokens) / tot) * sp.Weight
			acc.sumTotal += sp.Weight
		}
		for _, ms := range sp.Metrics.ModelShares {
			mk := modelReasoningKey(ms.ModelID, ms.ReasoningLevel)
			if sp.Metrics.CostUSD > 0 {
				acc.modelCosts[mk] += (ms.CostUSD / sp.Metrics.CostUSD) * sp.Weight
			}
			if sp.Metrics.TotalTokens > 0 {
				acc.modelTokens[mk] += (float64(ms.Tokens) / float64(sp.Metrics.TotalTokens)) * sp.Weight
			}
		}
	}
	return acc
}
