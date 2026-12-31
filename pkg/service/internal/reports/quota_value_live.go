package reports

import (
	"context"
	"math"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

func modelReasoningKey(modelID, reasoningLevel string) string {
	return modelID + "|" + reasoningLevel
}

func splitModelReasoningKey(key string) (modelID, reasoningLevel string) {
	if idx := strings.LastIndex(key, "|"); idx >= 0 {
		return key[:idx], key[idx+1:]
	}
	return key, ""
}

func buildLocalModelMix(
	modelCosts, modelTokens map[string]float64,
	sumWeight, costP50, tokP50 float64,
	identities *store.OfficialIdentityRegistry,
) []model.QuotaValueModelShare {
	if sumWeight <= 0 || len(modelCosts) == 0 && len(modelTokens) == 0 {
		return []model.QuotaValueModelShare{}
	}
	keys := make(map[string]bool)
	for k := range modelCosts {
		keys[k] = true
	}
	for k := range modelTokens {
		keys[k] = true
	}
	out := make([]model.QuotaValueModelShare, 0, len(keys))
	for key := range keys {
		share := modelCosts[key] / sumWeight
		if share <= 0 && modelTokens[key] <= 0 {
			continue
		}
		mid, rLvl := splitModelReasoningKey(key)
		displayName, cleanLevel := resolveDisplayModelAndReasoning(mid, rLvl, identities)
		out = append(out, model.QuotaValueModelShare{
			ModelID:          mid,
			DisplayName:      displayName,
			ReasoningLevel:   cleanLevel,
			ShareRatio:       share,
			EstimatedCostUSD: costP50 * share,
			EstimatedTokens:  tokP50 * (modelTokens[key] / sumWeight),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ShareRatio != out[j].ShareRatio {
			return out[i].ShareRatio > out[j].ShareRatio
		}
		if out[i].ModelID != out[j].ModelID {
			return out[i].ModelID < out[j].ModelID
		}
		return out[i].ReasoningLevel < out[j].ReasoningLevel
	})
	if len(out) > 5 {
		out = out[:5]
	}
	return out
}

func buildSampleTopModels(
	metrics repricedWindowMetrics,
	identities *store.OfficialIdentityRegistry,
) []model.QuotaValueModelShare {
	if len(metrics.ModelShares) == 0 {
		return nil
	}
	out := make([]model.QuotaValueModelShare, 0, min(3, len(metrics.ModelShares)))
	for _, ms := range metrics.ModelShares {
		share := 0.0
		if metrics.CostUSD > 0 {
			share = ms.CostUSD / metrics.CostUSD
		}
		if share <= 0 && ms.Tokens <= 0 {
			continue
		}
		displayName, cleanLevel := resolveDisplayModelAndReasoning(ms.ModelID, ms.ReasoningLevel, identities)
		out = append(out, model.QuotaValueModelShare{
			ModelID:          ms.ModelID,
			DisplayName:      displayName,
			ReasoningLevel:   cleanLevel,
			ShareRatio:       share,
			EstimatedCostUSD: ms.CostUSD,
			EstimatedTokens:  float64(ms.Tokens),
		})
		if len(out) >= 3 {
			break
		}
	}
	return out
}

func resolveDisplayModelAndReasoning(
	modelID, reasoningLevel string,
	identities *store.OfficialIdentityRegistry,
) (displayName string, cleanLevel string) {
	baseID := model.StripReasoningSuffixFromModelID(modelID)
	displayName = resolveDisplayModelName(baseID, identities)
	cleanLevel = model.NormalizeQuotaReasoningLevel(reasoningLevel)
	if cleanLevel == "" {
		cleanLevel = model.InferReasoningLevelFromModelID(modelID)
	}
	// 若展示名本身带括号推理后缀（如 "Gemini Neon (XHigh)"），剥离括号避免界面重复显示等级。
	if idx := strings.LastIndex(displayName, "("); idx > 0 && strings.HasSuffix(displayName, ")") {
		inParen := displayName[idx+1 : len(displayName)-1]
		if parsed := model.NormalizeQuotaReasoningLevel(inParen); parsed != "" {
			if cleanLevel == "" {
				cleanLevel = parsed
			}
			displayName = strings.TrimSpace(displayName[:idx])
		}
	}
	return displayName, cleanLevel
}

func resolveDisplayModelName(modelID string, identities *store.OfficialIdentityRegistry) string {
	if identities != nil {
		if info := identities.ResolveModelIdentity(modelID); strings.TrimSpace(info.DisplayName) != "" {
			return info.DisplayName
		}
	}
	return modelID
}

func (s *QuotaValueService) buildAccountLiveSample(
	ctx context.Context,
	family string,
	allAccounts []model.AccountInfo,
	accIndex map[string]accountTierSnapshot,
	info accountTierSnapshot,
	sharedPool bool,
	windows *quotaReportWindows,
	completedByAccFam map[string]int,
	pricing *store.PricingCatalog,
	nowMS int64,
) accountLiveSampleResult {
	sample := model.QuotaAccountWindowSample{
		AccountID:            info.Account.ID,
		Email:                info.Account.Profile.Email,
		PlanTier:             info.PlanTier,
		TierSource:           info.TierSource,
		UnambiguousUltra:     info.UnambiguousUltra,
		CompletedWindowCount: completedByAccFam[info.Account.ID+"|"+family],
	}
	fallbackEmail := uniqueAccountFallbackEmail(allAccounts, info.Account.ID, info.Account.Profile.Email)
	fiveHourEval := s.buildLiveWindow(ctx, info, accIndex, family, model.QuotaWindowFiveHour, fallbackEmail, sharedPool, windows, pricing, nowMS)
	weeklyEval := s.buildLiveWindow(ctx, info, accIndex, family, model.QuotaWindowWeekly, fallbackEmail, sharedPool, windows, pricing, nowMS)
	sample.CurrentFiveHour = fiveHourEval.Snapshot
	sample.CurrentWeekly = weeklyEval.Snapshot
	return accountLiveSampleResult{
		Account:  sample,
		FiveHour: fiveHourEval.Sample,
		Weekly:   weeklyEval.Sample,
	}
}

func (s *QuotaValueService) buildLiveWindow(
	ctx context.Context,
	info accountTierSnapshot,
	accIndex map[string]accountTierSnapshot,
	family, window, fallbackEmail string,
	sharedPool bool,
	windows *quotaReportWindows,
	pricing *store.PricingCatalog,
	nowMS int64,
) liveWindowEvaluation {
	track := findPrimaryTrack(info.Snapshot, family, window)
	preferredBucketID := ""
	if track != nil {
		preferredBucketID = track.BucketID
	}
	rec := findActivePrimaryRecord(windows.active, info.Account.ID, family, window, preferredBucketID)
	if rec != nil && track != nil {
		if track.ResetEpochSec > 0 && rec.ResetEpochSec > 0 && math.Abs(float64(track.ResetEpochSec-rec.ResetEpochSec)) > float64(quotaResetToleranceSec(window)) {
			rec = nil
		} else if !rec.StandbyFull && track.RemainingFraction > rec.LatestFraction+0.02 {
			return liveWindowEvaluation{} // 同周期发生回升，等采集器切段后再估算。
		}
	}
	if (track != nil && track.ResetEpochSec > 0 && track.ResetEpochSec <= nowMS/1000) ||
		((track == nil || track.ResetEpochSec == 0) && rec != nil && rec.ResetEpochSec > 0 && rec.ResetEpochSec <= nowMS/1000) {
		return liveWindowEvaluation{}
	}
	isShared := sharedPool || (rec != nil && hasSharedQuotaPoolReason(rec.DirtyReasons))
	var current liveWindowEvaluation
	if rec != nil && !rec.StandbyFull {
		if resolveHistoricalSamplePlanTier(*rec, accIndex) != info.PlanTier ||
			(info.Snapshot != nil && rec.PaidTierID != "" && info.Snapshot.PaidTierID != "" && rec.PaidTierID != info.Snapshot.PaidTierID) {
			return current
		}
		email := resolveAccountEmailFromSnapshot(info)
		current = evaluateLiveRecord(rec, track, email, info.PlanTier, pricing, s.Identities, nowMS, quotaSampleSourceActive, false)
		if isShared {
			return excludeSharedPoolLiveEvaluation(current)
		}
		if rec.LocalBackfill != nil {
			return s.evaluateSavedBackfill(*rec, track, email, info.PlanTier, pricing, nowMS, current)
		}
		if shouldSkipLiveBackfill(rec, current) {
			return current
		}
	}
	if isShared {
		return sharedPoolTrackSnapshot(track)
	}
	if track == nil {
		return current
	}
	result := s.projectColdBackfillLive(ctx, info, *track, fallbackEmail, pricing, nowMS, rec, current)
	if result.Backfill != nil && !s.hasOfficialInFlight(info.Account) && s.isActivityPersistenceEnabled() {
		windows.remember(info, *track, rec, result.Backfill)
	}
	return result
}

func findPrimaryTrack(snap *model.AccountQuotaSnapshot, family, window string) *quotaTrackSnapshot {
	for _, tr := range extractQuotaTracks(snap) {
		if tr.Family == family && tr.Window == window && !tr.IsSpecialSubBucket {
			cp := tr
			return &cp
		}
	}
	return nil
}

func findActivePrimaryRecord(
	active map[string]*quotaledger.QuotaCapacityWindowRecord,
	accountID, family, window, preferredBucketID string,
) *quotaledger.QuotaCapacityWindowRecord {
	if len(active) == 0 {
		return nil
	}
	if preferredBucketID != "" {
		exact := active[quotaTrackKey(accountID, family, window, preferredBucketID)]
		if exact == nil || exact.IsSpecialSubBucket {
			return nil
		}
		return exact
	}
	var best *quotaledger.QuotaCapacityWindowRecord
	for _, rec := range active {
		if rec == nil || rec.AccountID != accountID || rec.Family != family || rec.Window != window || rec.IsSpecialSubBucket {
			continue
		}
		if best == nil || rec.LastObservedTS > best.LastObservedTS ||
			(rec.LastObservedTS == best.LastObservedTS && rec.TrackKey < best.TrackKey) {
			best = rec
		}
	}
	return best
}

func projectActiveRecordLive(
	rec *quotaledger.QuotaCapacityWindowRecord,
	track *quotaTrackSnapshot,
	planTier string,
	pricing *store.PricingCatalog,
	identities *store.OfficialIdentityRegistry,
) *model.QuotaWindowLiveSnapshot {
	return evaluateLiveRecord(rec, track, "", planTier, pricing, identities, 0, quotaSampleSourceActive, false).Snapshot
}

func evaluateLiveRecord(
	rec *quotaledger.QuotaCapacityWindowRecord,
	track *quotaTrackSnapshot,
	email, planTier string,
	pricing *store.PricingCatalog,
	identities *store.OfficialIdentityRegistry,
	nowMS int64,
	source string,
	legacy bool,
) liveWindowEvaluation {
	metrics := repriceWindowRecord(*rec, pricing, false, identities)
	latestFrac := rec.LatestFraction
	resetSec := rec.ResetEpochSec
	if track != nil {
		latestFrac = track.RemainingFraction
		if track.ResetEpochSec > 0 {
			resetSec = track.ResetEpochSec
		}
	}
	live := &model.QuotaWindowLiveSnapshot{
		BucketID:         rec.BucketID,
		ObservedRequests: rec.ReqCount,
		CanEstimatePace: source == quotaSampleSourceActive && !legacy && rec.HasCleanOrigin && rec.DirtyDeltaFraction == 0 &&
			len(rec.DirtyReasons) == 0 && rec.IncompleteCalls == 0 && meetsLocalSampleThreshold(*rec, planTier),
		ConsumedPercent:   quotaDelta(1, latestFrac) * 100,
		ObservedTokens:    metrics.TotalTokens,
		ObservedCostUSD:   metrics.CostUSD,
		PricingIncomplete: metrics.TotalTokens > 0 && (metrics.HasLowerBound || metrics.CoverageRatio < liveWindowMinCoverageRatio),
		IsColdBackfill:    source == quotaSampleSourceCold || !rec.HasCleanOrigin,
	}
	if !legacy {
		live.CleanConsumedPercent = rec.CleanDeltaFraction * 100
	}
	if resetSec > 0 {
		live.ResetAtEpochSec = &resetSec
	}
	live.Pending = liveEstimatePending(rec, metrics, legacy)
	if live.Pending != nil {
		return liveWindowEvaluation{Snapshot: live}
	}
	sample := buildLiveWindowSample(rec, email, planTier, source, legacy, metrics, nowMS)
	if sample != nil {
		live.ProjectedFullTokens = &sample.FullTokens
		live.ProjectedFullCostUSD = &sample.FullCostUSD
	}
	return liveWindowEvaluation{Snapshot: live, Sample: sample}
}

func (s *QuotaValueService) projectColdBackfillLive(
	ctx context.Context,
	info accountTierSnapshot,
	track quotaTrackSnapshot,
	fallbackEmail string,
	pricing *store.PricingCatalog,
	nowMS int64,
	rec *quotaledger.QuotaCapacityWindowRecord,
	current liveWindowEvaluation,
) liveWindowEvaluation {
	remaining := track.RemainingFraction
	if current.Snapshot == nil {
		current.Snapshot = &model.QuotaWindowLiveSnapshot{ConsumedPercent: quotaDelta(1, remaining) * 100, IsColdBackfill: true}
		if track.ResetEpochSec > 0 {
			current.Snapshot.ResetAtEpochSec = &track.ResetEpochSec
		}
	}
	if remaining >= 0.9999 || track.ResetEpochSec <= 0 || s.Activity == nil || info.Snapshot == nil || info.Snapshot.FetchedAt <= 0 {
		return current
	}
	endMS := info.Snapshot.FetchedAt
	if endMS < 100_000_000_000 {
		endMS *= 1000
	}
	windowStart := max(int64(0), track.ResetEpochSec*1000-quotaWindowDurationMS(track.Window))
	startMS := windowStart
	hasDirty := rec != nil && (rec.DirtyDeltaFraction > 0 || len(rec.DirtyReasons) > 0)
	if rec != nil && !rec.StandbyFull {
		if rec.LastCleanTS > endMS {
			return current
		}
		// 已有干净实时采样时锁到已结算游标，避免在途精度改变既有整数段入样资格；
		// 尚无干净记录或仅因重启记为脏段时，允许用最新快照做临时只读回查（不持久化）。
		if !hasDirty && rec.ReqCount > 0 && rec.LastCleanTS > 0 {
			endMS, remaining = rec.LastCleanTS, rec.LastCleanFraction
		}
		startMS = max(startMS, rec.WindowStartTS)
	}
	if startMS >= endMS || endMS > nowMS || remaining >= 0.9999 {
		return current
	}
	rows, err := s.Activity.QueryOfficialWindowLogs(ctx, info.Account.ID, fallbackEmail, startMS, endMS)
	if err != nil {
		return current
	}
	if current.Snapshot.ObservedTokens == 0 {
		current.Snapshot.Pending = &model.QuotaEstimateProgress{Reason: "no_matching_logs"}
	}
	logs := filterNewFamilyLogs(rows, track, info.PlanTier, nil, info.Snapshot, s.Identities)
	matched, delta, baselineMS := coldObservation(logs, startMS, endMS, remaining, track.Window)
	if hasIncompleteUsage(matched) {
		if current.Snapshot.ObservedTokens == 0 {
			current.Snapshot.Pending = &model.QuotaEstimateProgress{Reason: dirtyReasonIncompleteUsage}
		}
		return current
	}
	legacy := baselineMS == 0 && delta > 0
	if len(matched) == 0 || (legacy && (current.Sample != nil || startMS > windowStart)) {
		return current
	}
	if rec != nil && rec.ReqCount > 0 {
		if hasDirty {
			if current.Sample != nil || delta <= rec.CleanDeltaFraction || len(matched) <= rec.ReqCount {
				return current
			}
		} else if !extendsLiveObservation(rec, matched, delta) {
			return current
		}
	}
	// 先用全区间独立估算，再提取尚未采集的部分。
	temp := quotaledger.QuotaCapacityWindowRecord{
		AccountID: info.Account.ID, Family: track.Family, Window: track.Window, BucketID: track.BucketID,
		CleanDeltaFraction: delta, LastObservedTS: endMS,
		LastCleanFraction: remaining,
	}
	accumulateSegmentLogs(&temp, matched, pricing, nil)
	candidate := evaluateLiveRecord(&temp, &track, resolveAccountEmailFromSnapshot(info), info.PlanTier, pricing, s.Identities, nowMS, quotaSampleSourceCold, legacy)
	if candidate.Sample == nil && (current.Sample != nil || (legacy && current.Snapshot.ObservedTokens > 0)) {
		// 缺价时先展示原有样本，但要留下能配对的原始用量，补价后仍能重算。
		candidate = current
	} else if current.Sample != nil {
		// 有快照佐证的扩展区间保留原账号的入样资格，展示来源和权重仍按日志初估处理。
		candidate.Sample.FallbackOnly = false
	}
	if canPersistLiveBackfill(rec, matched, baselineMS, endMS, s.backfillMinTS(endMS)) {
		candidate.Backfill = localBackfillPart(rec, &temp, matched, baselineMS, pricing)
		if track.Window == model.QuotaWindowFiveHour && candidate.Backfill != nil && (rec == nil || rec.ReqCount == 0) {
			candidate.Backfill.WeeklyDelta = backfillWeeklyDelta(rec, info.Snapshot, track.Family, candidate.Backfill, matched)
		}
	}
	return candidate
}

func (s *QuotaValueService) buildCommunityProjection(
	observedFiveHour map[string]bool,
	observedWeekly map[string]bool,
) (model.QuotaValueCommunityMeta, map[string]*model.QuotaCommunityWindowEstimate) {
	baseEnabled := s.resolvedAPIBaseURL() != ""
	s.syncMu.Lock()
	cached := s.cachedBenchmark
	offlineFallback := s.offlineFallback
	s.syncMu.Unlock()

	meta := model.QuotaValueCommunityMeta{
		Enabled:         baseEnabled,
		ShareEnabled:    s.isCommunityShareEnabled(),
		OfflineFallback: offlineFallback,
		WindowDays:      7,
		MinContributors: 1,
		PendingUploads:  s.Ledger.PendingCommunityCount(),
	}
	buckets := make(map[string]*model.QuotaCommunityWindowEstimate)
	if !baseEnabled || cached == nil || cached.Summary == nil {
		return meta, buckets
	}

	meta.Available = true
	meta.FetchedAtMs = cached.FetchedAtMs
	meta.GeneratedAt = cached.Summary.GeneratedAt
	if cached.Summary.WindowDays > 0 {
		meta.WindowDays = cached.Summary.WindowDays
	}
	if cached.Summary.MinContributors > 0 {
		meta.MinContributors = cached.Summary.MinContributors
	}

	for _, b := range cached.Summary.Buckets {
		key := communityBucketKey(b.PlanTier, b.Family, b.WindowType)
		est := projectCommunityBucket(b, s.Identities)
		buckets[key] = est
		if b.Status == "ready" || b.SampleCount > 0 {
			tfKey := tierFamilyKey(b.Family, b.PlanTier)
			if b.WindowType == model.QuotaWindowFiveHour {
				observedFiveHour[tfKey] = true
			} else if b.WindowType == model.QuotaWindowWeekly {
				observedWeekly[tfKey] = true
			}
		}
	}
	return meta, buckets
}

func communityBucketKey(planTier, family, window string) string {
	return planTier + "|" + family + "|" + window
}

func projectCommunityBucket(b quotaledger.QuotaBenchmarkSummaryBucket, identities *store.OfficialIdentityRegistry) *model.QuotaCommunityWindowEstimate {
	est := &model.QuotaCommunityWindowEstimate{
		Status:           b.Status,
		ContributorCount: b.ContributorCount,
		SampleCount:      b.SampleCount,
		TopModels:        []model.QuotaValueModelShare{},
	}
	if b.Status != "ready" {
		return est
	}
	if b.CostUSD != nil {
		est.CostUSDMin, est.CostUSDMax = resolveQuantileBounds(b.CostUSD)
		p25, p50, p75 := b.CostUSD.P25, b.CostUSD.P50, b.CostUSD.P75
		est.CostUSDP25, est.CostUSDP50, est.CostUSDP75 = &p25, &p50, &p75
	}
	if b.TotalTokens != nil {
		est.TotalTokensMin, est.TotalTokensMax = resolveQuantileBounds(b.TotalTokens)
		p25, p50, p75 := b.TotalTokens.P25, b.TotalTokens.P50, b.TotalTokens.P75
		est.TotalTokensP25, est.TotalTokensP50, est.TotalTokensP75 = &p25, &p50, &p75
	}
	if b.MedianCacheHitRatio != nil {
		v := *b.MedianCacheHitRatio
		est.MedianCacheHitRatio = &v
	}
	if b.TokenRatio != nil {
		tr := model.QuotaValueTokenRatio{
			Input:      b.TokenRatio.Input,
			Output:     b.TokenRatio.Output,
			CacheRead:  b.TokenRatio.CacheRead,
			CacheWrite: b.TokenRatio.CacheWrite,
			Reasoning:  b.TokenRatio.Reasoning,
		}
		est.TokenRatio = &tr
		if est.TotalTokensP50 != nil && *est.TotalTokensP50 > 0 {
			tot := *est.TotalTokensP50
			est.TokenBreakdown = model.QuotaValueTokenBreakdown{
				TotalTokens: int64(math.Round(tot)),
				Input:       int64(math.Round(tot * tr.Input)),
				Output:      int64(math.Round(tot * tr.Output)),
				CacheRead:   int64(math.Round(tot * tr.CacheRead)),
				CacheWrite:  int64(math.Round(tot * tr.CacheWrite)),
				Reasoning:   int64(math.Round(tot * tr.Reasoning)),
			}
		}
	}
	for _, tm := range b.TopModels {
		est.TopModels = append(est.TopModels, model.QuotaValueModelShare{
			ModelID:     tm.ModelID,
			DisplayName: resolveDisplayModelName(tm.ModelID, identities),
			ShareRatio:  tm.Share,
		})
	}
	return est
}
