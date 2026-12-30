package reports

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

type quotaCommitEvent struct {
	accountID   string
	hadInFlight bool
}

type resolvedSegmentLog struct {
	Row            store.OfficialWindowLogRow
	CanonicalID    string
	ReasoningLevel string
	PricingKeys    []string
	UsageComplete  bool
	SnapshotMS     int64
	Remaining      *float64
}

func filterNewFamilyLogs(
	rows []store.OfficialWindowLogRow,
	track quotaTrackSnapshot,
	planTier string,
	counted map[string]bool,
	snap *model.AccountQuotaSnapshot,
	identities *store.OfficialIdentityRegistry,
) []resolvedSegmentLog {
	if len(rows) == 0 {
		return nil
	}
	windowStartMS := int64(0)
	if track.ResetEpochSec > 0 {
		windowStartMS = track.ResetEpochSec*1000 - quotaWindowDurationMS(track.Window)
	}
	var matched []resolvedSegmentLog
	for _, row := range rows {
		if counted != nil && counted[row.ID] {
			continue
		}
		var meta quotaLogMetadata
		if row.ExtraMetadataJSON != "" && json.Unmarshal([]byte(row.ExtraMetadataJSON), &meta) != nil {
			meta = quotaLogMetadata{}
		}
		reset, remaining := meta.window(track.Window)
		// Ultra 手工纠偏不应使同一订阅的日志失效。真实升降档由采集器切段。
		if meta.PlanTier != "" && meta.PlanTier != planTier && !(model.IsUltraPlanTier(meta.PlanTier) && model.IsUltraPlanTier(planTier)) {
			continue
		}
		if meta.Family != "" && meta.Family != track.Family {
			continue
		}
		staleCachedSnapshot := isStalePreWindowMeta(meta.SnapshotSec, reset, row.Timestamp, windowStartMS)
		if !staleCachedSnapshot && reset > 0 && track.ResetEpochSec > 0 && math.Abs(float64(reset-track.ResetEpochSec)) > float64(quotaResetToleranceSec(track.Window)) {
			continue
		}
		if staleCachedSnapshot {
			remaining = nil
		}
		family, canonID, reasoningLevel, keys, complete := resolveOfficialLogModel(row, meta, snap, identities)
		if family != track.Family {
			continue
		}
		// 缺失用量的生成请求也要留下，否则同段其他调用会承担整段扣减。
		tokens := row.InputTokens + row.OutputTokens + row.CacheReadTokens + row.CacheWriteTokens + row.ReasoningTokens
		if row.TotalTokens > 0 && row.TotalTokens != tokens {
			complete = false
		}
		if (complete && tokens <= 0) || (!complete && !row.IsGeneration) {
			continue
		}
		matched = append(matched, resolvedSegmentLog{
			Row:            row,
			CanonicalID:    canonID,
			ReasoningLevel: reasoningLevel,
			PricingKeys:    keys,
			UsageComplete:  complete,
			SnapshotMS:     meta.SnapshotSec * 1000,
			Remaining:      remaining,
		})
	}
	return matched
}

// isStalePreWindowMeta 判断日志附带的配额快照是否为当前窗口开始前留下的过期缓存。
// 账号跨过重置边界尚未刷新前，新周期起步请求会带上旧周期 reset/remaining；
// 这类记录属于本周期真实用量，不应按不同周期过滤，只丢弃其过期快照余量。
func isStalePreWindowMeta(snapshotSec, resetSec, reqTSMS, windowStartMS int64) bool {
	if snapshotSec <= 0 {
		return false
	}
	if windowStartMS > 0 && snapshotSec*1000 < windowStartMS {
		return true
	}
	return resetSec > 0 && snapshotSec <= resetSec && resetSec <= reqTSMS/1000
}

func hasIncompleteUsage(logs []resolvedSegmentLog) bool {
	return slices.ContainsFunc(logs, func(log resolvedSegmentLog) bool { return !log.UsageComplete })
}

func detectSegmentDirtyReasons(
	prevCleanTS, fetchedAtMS int64,
	deltaF float64,
	logs []resolvedSegmentLog,
	persistenceEnabled bool,
	processStartedAtMS int64,
	lastPassthroughMS int64,
) []string {
	var reasons []string
	if !persistenceEnabled {
		reasons = append(reasons, dirtyReasonPersistenceDisabled)
	}
	if prevCleanTS > 0 && prevCleanTS < processStartedAtMS {
		reasons = append(reasons, dirtyReasonProcessRestartGap)
	}
	if lastPassthroughMS > 0 && lastPassthroughMS > prevCleanTS && lastPassthroughMS <= fetchedAtMS {
		reasons = append(reasons, dirtyReasonHostPassthrough)
	}
	if deltaF > 0 && len(logs) == 0 {
		reasons = append(reasons, dirtyReasonExternalConsumption)
	}
	if hasIncompleteUsage(logs) {
		reasons = append(reasons, dirtyReasonIncompleteUsage)
	}
	return reasons
}

// advancePostRestartCleanCursor 在进程重启后的首次空闲无扣减刷新时推进干净游标，
// 避免 7 天周窗口因重启前陈旧的 LastCleanTS 将重启后真实消耗整段判为 process_restart_gap。
func (s *QuotaValueService) advancePostRestartCleanCursor(
	ctx context.Context,
	rec *quotaledger.QuotaCapacityWindowRecord,
	snap *model.AccountQuotaSnapshot,
	track quotaTrackSnapshot,
	fetchedAtMS int64,
	fallbackEmail string,
	persistenceEnabled bool,
	lastPassthroughMS int64,
) bool {
	if !persistenceEnabled || rec.IsSpecialSubBucket || rec.StandbyFull || s.Activity == nil {
		return false
	}
	if rec.LastCleanTS <= 0 || rec.LastCleanTS >= s.processStartedAtMS || fetchedAtMS < s.processStartedAtMS {
		return false
	}
	if lastPassthroughMS > 0 && lastPassthroughMS > rec.LastCleanTS && lastPassthroughMS <= fetchedAtMS {
		return false
	}
	start := max(rec.LastCleanTS+1, rec.WindowStartTS)
	rows, err := s.Activity.QueryOfficialWindowLogs(ctx, rec.AccountID, fallbackEmail, start, fetchedAtMS)
	if err != nil {
		return false
	}
	if len(filterNewFamilyLogs(rows, track, rec.CapturedPlanTier, rec.CountedLogIDs, snap, s.Identities)) > 0 {
		return false
	}
	rec.LastCleanTS = fetchedAtMS
	return true
}

func markLogsCounted(rec *quotaledger.QuotaCapacityWindowRecord, logs []resolvedSegmentLog) {
	if len(logs) == 0 {
		return
	}
	if rec.CountedLogIDs == nil {
		rec.CountedLogIDs = make(map[string]bool, len(logs))
	}
	for _, item := range logs {
		rec.CountedLogIDs[item.Row.ID] = true
	}
}

func accumulateSegmentLogs(rec *quotaledger.QuotaCapacityWindowRecord, logs []resolvedSegmentLog, pricing, standard *store.PricingCatalog) {
	if len(logs) == 0 {
		return
	}
	if rec.CountedLogIDs == nil {
		rec.CountedLogIDs = make(map[string]bool, len(logs))
	}
	if rec.ModelBuckets == nil {
		rec.ModelBuckets = make(map[string]*quotaledger.QuotaModelContextBucket)
	}
	for _, item := range logs {
		row := item.Row
		rec.CountedLogIDs[row.ID] = true
		rec.ReqCount++
		if !item.UsageComplete {
			rec.IncompleteCalls++
		}
		est, ctxBucket := pricing.EstimateQuotaCall(
			standard, item.PricingKeys,
			row.InputTokens, row.OutputTokens, row.CacheReadTokens, row.CacheWriteTokens, row.ReasoningTokens,
		)
		tok := row.InputTokens + row.OutputTokens + row.CacheReadTokens + row.CacheWriteTokens + row.ReasoningTokens
		rec.PricedCostUSD += est.CostUSD
		rec.PricedTokens += est.PricedTokens
		rec.UnpricedTokens += tok - est.PricedTokens
		key := modelReasoningKey(item.CanonicalID, item.ReasoningLevel) + "|" + ctxBucket
		if est.Key != "" {
			key += "|" + est.Key
		}
		bucket := rec.ModelBuckets[key]
		if bucket == nil {
			bucket = &quotaledger.QuotaModelContextBucket{
				ModelID:        item.CanonicalID,
				ReasoningLevel: item.ReasoningLevel,
				ContextBucket:  ctxBucket,
				PricingKeys:    slices.Clone(item.PricingKeys),
			}
			rec.ModelBuckets[key] = bucket
		} else if len(bucket.PricingKeys) == 0 && len(item.PricingKeys) > 0 {
			bucket.PricingKeys = slices.Clone(item.PricingKeys)
		}
		bucket.ReqCount++
		bucket.InputTokens += row.InputTokens
		bucket.OutputTokens += row.OutputTokens
		bucket.CacheReadTokens += row.CacheReadTokens
		bucket.CacheWriteTokens += row.CacheWriteTokens
		bucket.ReasoningTokens += row.ReasoningTokens
		if est.Matched {
			bucket.MatchedAtCapture = true
		}
	}
}

func (s *QuotaValueService) buildCommunityUploadSample(
	rec quotaledger.QuotaCapacityWindowRecord,
	stdPricing *store.PricingCatalog,
) (quotaledger.QuotaCommunityUploadSample, bool) {
	var empty quotaledger.QuotaCommunityUploadSample
	if rec.IsSpecialSubBucket || stdPricing == nil {
		return empty, false
	}
	if rec.Family != "claude" && rec.Family != "gemini" {
		return empty, false
	}
	if rec.Window != model.QuotaWindowFiveHour && rec.Window != model.QuotaWindowWeekly {
		return empty, false
	}
	if hasDisqualifyingCommunityDirtyReason(rec.DirtyReasons) {
		return empty, false
	}
	// Ultra 5x/20x 严防混桶：未经人工确认且上游 ID 模糊（unambiguousUltra == false）一律禁止上报。
	if model.IsUltraPlanTier(rec.CapturedPlanTier) {
		if rec.CapturedTierSource != model.PlanTierSourceManual && !rec.UnambiguousUltra {
			return empty, false
		}
	}
	if rec.CapturedTierSource != model.PlanTierSourceManual && rec.CapturedTierSource != model.PlanTierSourceInferred {
		return empty, false
	}
	if !meetsCommunitySpanThreshold(rec) {
		return empty, false
	}
	totalDelta := rec.CleanDeltaFraction + rec.DirtyDeltaFraction
	if totalDelta <= 0 {
		return empty, false
	}
	cleanRatio := rec.CleanDeltaFraction / totalDelta
	if cleanRatio <= 0 {
		return empty, false
	}

	// 严格使用标准公共费率目录（ignoreOverrides=true）按 (model_id, context_bucket) 重算，
	// 防止用户自定义 PricingOverrides / CustomPricingPath 污染社区均值。
	metrics := repriceWindowRecord(rec, stdPricing, true, s.Identities)
	// 社区汇总无法区分下限和完整金额。旧台账中的残缺调用、公共费率缺失都只留在本机。
	if metrics.TotalTokens <= 0 || metrics.HasLowerBound || metrics.CostUSD <= 0 {
		return empty, false
	}
	fullCost := metrics.CostUSD / rec.CleanDeltaFraction
	fullTotalTokens := float64(metrics.TotalTokens) / rec.CleanDeltaFraction
	if !withinCommunityPhysicalBounds(rec.Window, fullCost, fullTotalTokens) {
		return empty, false
	}

	salt := quotaledger.LoadOrCreateQuotaBenchmarkSalt(s.Paths)
	if salt == "" {
		return empty, false
	}
	tol := quotaResetToleranceSec(rec.Window)
	normReset := rec.ResetEpochSec / tol * tol
	if normReset == 0 && rec.WindowStartTS > 0 {
		normReset = (rec.WindowStartTS / 1000) / tol * tol
	}
	sampleHash := computeSampleHash(salt, rec.AccountID, rec.Family, rec.Window, rec.BucketID, normReset)

	windowDayTS := quotaSampleTime(rec)
	if windowDayTS <= 0 {
		windowDayTS = s.now().UnixMilli()
	}
	dominantModel, dominantShare := dominantModelFromMetrics(metrics)
	cacheHit := 0.0
	if metrics.CacheHitRatio != nil {
		cacheHit = *metrics.CacheHitRatio
	}
	return quotaledger.QuotaCommunityUploadSample{
		SampleHash:           sampleHash,
		PlanTier:             rec.CapturedPlanTier,
		TierSource:           rec.CapturedTierSource,
		Family:               rec.Family,
		WindowType:           rec.Window,
		WindowDay:            time.UnixMilli(windowDayTS).UTC().Format("2006-01-02"),
		CleanDeltaFraction:   rec.CleanDeltaFraction,
		CleanRatio:           cleanRatio,
		RequestCount:         rec.ReqCount,
		FullCostUSD:          fullCost,
		FullTotalTokens:      fullTotalTokens,
		FullInputTokens:      float64(metrics.InputTokens) / rec.CleanDeltaFraction,
		FullOutputTokens:     float64(metrics.OutputTokens) / rec.CleanDeltaFraction,
		FullCacheReadTokens:  float64(metrics.CacheReadTokens) / rec.CleanDeltaFraction,
		FullCacheWriteTokens: float64(metrics.CacheWriteTokens) / rec.CleanDeltaFraction,
		FullReasoningTokens:  float64(metrics.ReasoningTokens) / rec.CleanDeltaFraction,
		CacheHitRatio:        cacheHit,
		PricingCoverageRatio: metrics.CoverageRatio,
		DominantModel:        dominantModel,
		DominantModelShare:   dominantShare,
		EnqueuedAtMS:         s.now().UnixMilli(),
	}, true
}

func meetsCommunitySpanThreshold(rec quotaledger.QuotaCapacityWindowRecord) bool {
	if rec.CleanDeltaFraction > 1.0 {
		return false
	}
	if rec.Window == model.QuotaWindowFiveHour {
		return rec.CleanDeltaFraction >= 0.15 && rec.ReqCount >= 5
	}
	if rec.ReqCount < 10 {
		return false
	}
	if model.IsUltraPlanTier(rec.CapturedPlanTier) && rec.IsHighPrecisionFraction {
		return rec.CleanDeltaFraction >= 0.08
	}
	return rec.CleanDeltaFraction >= 0.15
}

func hasDisqualifyingCommunityDirtyReason(reasons []string) bool {
	for _, r := range reasons {
		switch r {
		case dirtyReasonHostPassthrough, dirtyReasonPersistenceDisabled, dirtyReasonSharedQuotaPool, dirtyReasonIncompleteUsage:
			return true
		}
	}
	return false
}

func withinCommunityPhysicalBounds(window string, fullCost, fullTotalTokens float64) bool {
	if math.IsNaN(fullCost) || math.IsInf(fullCost, 0) || math.IsNaN(fullTotalTokens) || math.IsInf(fullTotalTokens, 0) || fullTotalTokens <= 0 {
		return false
	}
	if window == model.QuotaWindowWeekly {
		if fullCost < 0.10 || fullCost > 5000 || fullTotalTokens < 2e4 || fullTotalTokens > 5e10 {
			return false
		}
	} else {
		if fullCost < 0.05 || fullCost > 500 || fullTotalTokens < 1e4 || fullTotalTokens > 5e9 {
			return false
		}
	}
	impliedPerMillion := fullCost / (fullTotalTokens / 1e6)
	return impliedPerMillion >= 0.01 && impliedPerMillion <= 200
}

func dominantModelFromMetrics(metrics repricedWindowMetrics) (string, float64) {
	if len(metrics.ModelShares) == 0 {
		return "", 0
	}
	costByID := make(map[string]float64)
	tokByID := make(map[string]int64)
	for _, item := range metrics.ModelShares {
		costByID[item.ModelID] += item.CostUSD
		tokByID[item.ModelID] += item.Tokens
	}
	bestID := ""
	bestCost := -1.0
	var bestTok int64 = -1
	for mid, c := range costByID {
		t := tokByID[mid]
		if c > bestCost || (c == bestCost && (t > bestTok || (t == bestTok && mid < bestID))) {
			bestID, bestCost, bestTok = mid, c, t
		}
	}
	if !isSafeDominantModelID(bestID) {
		return "", 0
	}
	share := 0.0
	if metrics.CostUSD > 0 && bestCost > 0 {
		share = bestCost / metrics.CostUSD
	} else if metrics.TotalTokens > 0 {
		share = float64(bestTok) / float64(metrics.TotalTokens)
	}
	if share < 0 {
		share = 0
	} else if share > 1 {
		share = 1
	}
	return bestID, share
}

func uniqueAccountFallbackEmail(accounts []model.AccountInfo, targetID, targetEmail string) string {
	norm := strings.ToLower(strings.TrimSpace(targetEmail))
	if norm == "" {
		return ""
	}
	count := 0
	for i := range accounts {
		if strings.ToLower(strings.TrimSpace(accounts[i].Profile.Email)) == norm {
			count++
			if count > 1 {
				return ""
			}
		}
	}
	return strings.TrimSpace(targetEmail)
}

func appendUniqueReason(list []string, reason string) []string {
	if slices.Contains(list, reason) {
		return list
	}
	return append(list, reason)
}

func (s *QuotaValueService) hasOfficialInFlight(acc model.AccountInfo) bool {
	if s.hasInFlightOverride != nil {
		return s.hasInFlightOverride(acc.ID, acc.Profile.Email)
	}
	return s.Proxy.HasOfficialInFlightForAccount(acc.ID, acc.Profile.Email)
}

func (s *QuotaValueService) hasOfficialInFlightByID(accountID string) bool {
	if s == nil || s.Accounts == nil {
		return false
	}
	for _, acc := range s.Accounts.AccountsSnapshotReadOnly() {
		if acc.ID == accountID {
			return s.hasOfficialInFlight(acc)
		}
	}
	return s.hasOfficialInFlight(model.AccountInfo{ID: accountID})
}

func (s *QuotaValueService) currentPricingSnapshot() *store.PricingCatalog {
	if s == nil || s.Prices == nil {
		return nil
	}
	if snap := s.Prices.CurrentSnapshot(); snap != nil {
		return snap
	}
	snap, _ := s.Prices.Reload()
	return snap
}

func (s *QuotaValueService) standardPublicPricingSnapshot() *store.PricingCatalog {
	if s == nil || s.Prices == nil {
		return nil
	}
	return s.Prices.StandardPublicCatalogSnapshot()
}

func (s *QuotaValueService) isCommunityShareEnabled() bool {
	if s == nil || s.Config == nil {
		return true
	}
	snap := s.Config.ReadOnlySnapshot()
	if snap == nil {
		return true
	}
	return snap.IsCommunityQuotaBenchmarkShareEnabled()
}

func (s *QuotaValueService) isActivityPersistenceEnabled() bool {
	if s == nil || s.Config == nil {
		return true
	}
	snap := s.Config.ReadOnlySnapshot()
	if snap == nil {
		return true
	}
	return snap.ActivityPersistenceEnabled
}
