package reports

import (
	"context"
	"math"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

const (
	localSampleMaxAgeDays = 90.0
	localDecayHalfLife    = 45.0
)

type evaluatedLocalSample struct {
	AccountID    string
	Email        string
	Source       string
	RequestCount int
	ObservedAtMs int64
	PlanTier     string
	Family       string
	Window       string
	CleanDelta   float64
	FullCostUSD  float64
	FullTokens   float64
	Weight       float64
	Metrics      repricedWindowMetrics
	IsLive       bool
	FallbackOnly bool
}

type accountTierSnapshot struct {
	Account          model.AccountInfo
	Snapshot         *model.AccountQuotaSnapshot
	BaseTier         model.AccountTier
	PlanTier         string
	TierSource       string
	UnambiguousUltra bool
}

// BuildReport 聚合本地台账实测估值、账号实时窗口进度与社区匿名汇总基准。
func (s *QuotaValueService) BuildReport(ctx context.Context, forceRefresh bool) (*model.QuotaValueEstimateReport, error) {
	if forceRefresh {
		s.RefreshSummaryOnDemand(ctx)
	}
	nowMS := s.now().UnixMilli()
	pricing := s.currentPricingSnapshot()
	cnyRate := 7.25
	if s.Prices != nil {
		cnyRate = s.Prices.USDToCNYRate()
	}

	var accounts []model.AccountInfo
	var quotas map[string]model.AccountQuotaSnapshot
	if s.Accounts != nil {
		accounts = s.Accounts.AccountsSnapshotReadOnly()
		quotas = s.Accounts.QuotasSnapshotReadOnly()
	}
	ledger := quotaledger.QuotaCapacityLedgerFile{}
	if s.Ledger != nil {
		ledger = s.Ledger.Snapshot()
	}

	windows := &quotaReportWindows{active: ledger.ActiveWindows}
	accIndex := buildAccountTierIndex(accounts, quotas)
	sharedAccounts := detectSharedPoolAccountsFromQuotas(quotas)
	localSamples, completedByAccFam, observedFiveHour, observedWeekly := s.evaluateSealedSamples(historyForReport(ledger, accIndex, nowMS), accIndex, sharedAccounts, pricing, nowMS)
	observeActiveAndSnapshotWindows(ledger.ActiveWindows, accIndex, observedFiveHour, observedWeekly)

	communityMeta, communityBuckets := s.buildCommunityProjection(observedFiveHour, observedWeekly)
	families := make([]model.QuotaValueFamilyReport, 0, 2)
	for _, family := range []string{"gemini", "claude"} {
		tiers := make([]model.QuotaTierValueEstimate, 0, len(model.AllPlanTiers))
		for _, tierKey := range model.AllPlanTiers {
			tiers = append(tiers, s.buildTierEstimate(
				ctx, family, tierKey, accounts, accIndex, sharedAccounts, windows,
				localSamples, completedByAccFam, observedFiveHour, observedWeekly,
				communityBuckets, pricing, nowMS,
			))
		}
		families = append(families, model.QuotaValueFamilyReport{Family: family, Tiers: tiers})
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.populateWeeklyQuotaRatios(ctx, families, ledger, windows.pending, accIndex, nowMS)
	if err := windows.save(s.Ledger); err != nil {
		return nil, err
	}
	return &model.QuotaValueEstimateReport{
		GeneratedAtMs: nowMS,
		CNYRate:       cnyRate,
		CommunityMeta: communityMeta,
		Families:      families,
	}, nil
}

func buildAccountTierIndex(accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot) map[string]accountTierSnapshot {
	out := make(map[string]accountTierSnapshot, len(accounts))
	for i := range accounts {
		acc := accounts[i]
		var snapPtr *model.AccountQuotaSnapshot
		if snap, ok := quotas[acc.ID]; ok {
			cp := snap
			snapPtr = &cp
		}
		planTier, source, unambiguous := model.ResolveEffectivePlanTier(acc, snapPtr)
		out[acc.ID] = accountTierSnapshot{
			Account:          acc,
			Snapshot:         snapPtr,
			BaseTier:         model.ResolveBaseAccountTier(acc, snapPtr),
			PlanTier:         planTier,
			TierSource:       source,
			UnambiguousUltra: unambiguous,
		}
	}
	return out
}

func tierFamilyKey(family, tier string) string {
	return family + "|" + tier
}

// 重启后可能很晚才发现旧周期已经结束，样本年龄以实际观测时间为准。
func quotaSampleTime(rec quotaledger.QuotaCapacityWindowRecord) int64 {
	if rec.LastCleanTS > 0 {
		return rec.LastCleanTS
	}
	if rec.LastObservedTS > 0 {
		return rec.LastObservedTS
	}
	return rec.SealedAtMS
}

func (s *QuotaValueService) evaluateSealedSamples(
	sealed []quotaledger.QuotaCapacityWindowRecord,
	accIndex map[string]accountTierSnapshot,
	sharedAccounts map[string]bool,
	pricing *store.PricingCatalog,
	nowMS int64,
) (
	samples []evaluatedLocalSample,
	completedByAccFam map[string]int,
	observedFiveHour map[string]bool,
	observedWeekly map[string]bool,
) {
	completedByAccFam = make(map[string]int)
	observedFiveHour = make(map[string]bool)
	observedWeekly = make(map[string]bool)
	sharedSealed := detectSharedPoolSealedIndices(sealed)

	for idx, rec := range sealed {
		if rec.IsSpecialSubBucket || (rec.Family != "claude" && rec.Family != "gemini") {
			continue
		}
		effectiveTier := resolveHistoricalSamplePlanTier(rec, accIndex)
		tfKey := tierFamilyKey(rec.Family, effectiveTier)
		if rec.Window == model.QuotaWindowFiveHour {
			observedFiveHour[tfKey] = true
		} else if rec.Window == model.QuotaWindowWeekly {
			observedWeekly[tfKey] = true
		}
		if isSharedPoolSealedRecord(rec, idx, sharedAccounts, sharedSealed) {
			continue
		}

		sampleTS := quotaSampleTime(rec)
		ageDays := float64(max(int64(0), nowMS-sampleTS)) / float64(24*60*60*1000)
		if ageDays > localSampleMaxAgeDays {
			continue
		}
		qualified := meetsLocalSampleThreshold(rec, effectiveTier)
		if rec.LocalBackfill != nil {
			if sp := s.historicalBackfill(rec, resolveSampleAccountEmail(rec.AccountID, accIndex), effectiveTier, pricing, nowMS); sp != nil {
				samples = append(samples, *sp)
				completedByAccFam[rec.AccountID+"|"+rec.Family]++
				continue
			}
		}
		if !qualified {
			continue
		}
		metrics := repriceWindowRecord(rec, pricing, false, s.Identities)
		if metrics.TotalTokens <= 0 || metrics.CoverageRatio < liveWindowMinCoverageRatio || metrics.CostUSD <= 0 {
			continue
		}
		completedByAccFam[rec.AccountID+"|"+rec.Family]++
		incompleteRatio := 0.0
		if rec.ReqCount > 0 {
			incompleteRatio = float64(rec.IncompleteCalls) / float64(rec.ReqCount)
		}
		quality := metrics.CoverageRatio * (1 - 0.5*incompleteRatio)
		if quality < 0.2 {
			quality = 0.2
		}
		weight := math.Min(rec.CleanDeltaFraction, 1.0) * quality * math.Exp2(-ageDays/localDecayHalfLife)
		if weight <= 0 {
			continue
		}
		observedAt := sampleTS
		if observedAt <= 0 {
			observedAt = nowMS
		}
		samples = append(samples, evaluatedLocalSample{
			AccountID:    rec.AccountID,
			Email:        resolveSampleAccountEmail(rec.AccountID, accIndex),
			Source:       quotaSampleSourceSealed,
			RequestCount: rec.ReqCount,
			ObservedAtMs: observedAt,
			PlanTier:     effectiveTier,
			Family:       rec.Family,
			Window:       rec.Window,
			CleanDelta:   rec.CleanDeltaFraction,
			FullCostUSD:  metrics.CostUSD / rec.CleanDeltaFraction,
			FullTokens:   float64(metrics.TotalTokens) / rec.CleanDeltaFraction,
			Weight:       weight,
			Metrics:      metrics,
		})
	}
	return samples, completedByAccFam, observedFiveHour, observedWeekly
}

// resolveHistoricalSamplePlanTier 实现 Ultra 手动纠偏动态重映射：
// 非 Ultra 严格冻结；Ultra 仅在同一 paid_tier_id 且用户手动设置了 UltraTier 时重映射。
func resolveHistoricalSamplePlanTier(rec quotaledger.QuotaCapacityWindowRecord, accIndex map[string]accountTierSnapshot) string {
	if rec.BaseTier != model.TierUltra {
		return rec.CapturedPlanTier
	}
	curr, ok := accIndex[rec.AccountID]
	if !ok || curr.BaseTier != model.TierUltra {
		return rec.CapturedPlanTier
	}
	currPaidID := ""
	if curr.Snapshot != nil {
		currPaidID = strings.TrimSpace(curr.Snapshot.PaidTierID)
	}
	if strings.TrimSpace(rec.PaidTierID) != currPaidID {
		return rec.CapturedPlanTier
	}
	if manual, valid := model.NormalizeUltraTier(curr.Account.UltraTier); valid && manual != model.UltraTierAuto {
		if manual == model.UltraTier20x {
			return model.PlanTierUltra20x
		}
		return model.PlanTierUltra5x
	}
	return rec.CapturedPlanTier
}

func meetsLocalSampleThreshold(rec quotaledger.QuotaCapacityWindowRecord, effectiveTier string) bool {
	if rec.CleanDeltaFraction <= 0 || rec.CleanDeltaFraction > 1.0 {
		return false
	}
	if rec.Window == model.QuotaWindowWeekly && model.IsUltraPlanTier(effectiveTier) {
		if rec.ReqCount < 5 {
			return false
		}
		if rec.IsHighPrecisionFraction {
			return rec.CleanDeltaFraction >= 0.05
		}
		return rec.CleanDeltaFraction >= 0.10
	}
	return rec.CleanDeltaFraction >= 0.10 && rec.ReqCount >= 3
}

func observeActiveAndSnapshotWindows(
	active map[string]*quotaledger.QuotaCapacityWindowRecord,
	accIndex map[string]accountTierSnapshot,
	observedFiveHour map[string]bool,
	observedWeekly map[string]bool,
) {
	for _, rec := range active {
		if rec == nil || rec.IsSpecialSubBucket {
			continue
		}
		tfKey := tierFamilyKey(rec.Family, resolveHistoricalSamplePlanTier(*rec, accIndex))
		if rec.Window == model.QuotaWindowFiveHour {
			observedFiveHour[tfKey] = true
		} else if rec.Window == model.QuotaWindowWeekly {
			observedWeekly[tfKey] = true
		}
	}
	for _, entry := range accIndex {
		if entry.Snapshot == nil || entry.Snapshot.IsError || entry.Snapshot.IsForbidden {
			continue
		}
		for _, track := range extractQuotaTracks(entry.Snapshot) {
			if track.IsSpecialSubBucket {
				continue
			}
			tfKey := tierFamilyKey(track.Family, entry.PlanTier)
			if track.Window == model.QuotaWindowFiveHour {
				observedFiveHour[tfKey] = true
			} else if track.Window == model.QuotaWindowWeekly {
				observedWeekly[tfKey] = true
			}
		}
	}
}

func (s *QuotaValueService) buildTierEstimate(
	ctx context.Context,
	family, tierKey string,
	accounts []model.AccountInfo,
	accIndex map[string]accountTierSnapshot,
	sharedAccounts map[string]bool,
	windows *quotaReportWindows,
	localSamples []evaluatedLocalSample,
	completedByAccFam map[string]int,
	observedFiveHour map[string]bool,
	observedWeekly map[string]bool,
	communityBuckets map[string]*model.QuotaCommunityWindowEstimate,
	pricing *store.PricingCatalog,
	nowMS int64,
) model.QuotaTierValueEstimate {
	tierAccounts := make([]model.QuotaAccountWindowSample, 0)
	var fiveHourActive, fiveHourCold []evaluatedLocalSample
	var weeklyActive, weeklyCold []evaluatedLocalSample
	unconfirmedUltra := 0
	for i := range accounts {
		info := accIndex[accounts[i].ID]
		if info.PlanTier != tierKey || !accountEligibleForFamily(info.Account, info.Snapshot, family) {
			continue
		}
		if model.IsUltraPlanTier(tierKey) && info.TierSource != model.PlanTierSourceManual && !info.UnambiguousUltra {
			unconfirmedUltra++
		}
		sharedPool := sharedAccounts[accountFamilyKey(info.Account.ID, family)]
		res := s.buildAccountLiveSample(ctx, family, accounts, accIndex, info, sharedPool, windows, completedByAccFam, pricing, nowMS)
		tierAccounts = append(tierAccounts, res.Account)
		appendLiveSampleByKind(res.FiveHour, &fiveHourActive, &fiveHourCold)
		appendLiveSampleByKind(res.Weekly, &weeklyActive, &weeklyCold)
	}

	tfKey := tierFamilyKey(family, tierKey)
	fiveHourSupported := observedFiveHour[tfKey] || !observedWeekly[tfKey]

	fiveHourLocal := aggregateLocalWindowSamples(
		mergeLocalWindowSamples(
			filterSamples(localSamples, family, tierKey, model.QuotaWindowFiveHour),
			fiveHourActive,
			fiveHourCold,
		),
		len(tierAccounts),
		s.Identities,
	)
	weeklyLocal := aggregateLocalWindowSamples(
		mergeLocalWindowSamples(
			filterSamples(localSamples, family, tierKey, model.QuotaWindowWeekly),
			weeklyActive,
			weeklyCold,
		),
		len(tierAccounts),
		s.Identities,
	)

	fiveHourComm := communityBuckets[communityBucketKey(tierKey, family, model.QuotaWindowFiveHour)]
	weeklyComm := communityBuckets[communityBucketKey(tierKey, family, model.QuotaWindowWeekly)]

	var fiveHourLocalPtr *model.QuotaWindowValueEstimate
	if fiveHourSupported {
		fiveHourLocalPtr = &fiveHourLocal
	}
	return model.QuotaTierValueEstimate{
		TierKey:               tierKey,
		AccountCount:          len(tierAccounts),
		UnconfirmedUltraCount: unconfirmedUltra,
		FiveHourSupported:     fiveHourSupported,
		FiveHour: model.QuotaWindowDualEstimate{
			Local:     fiveHourLocalPtr,
			Community: fiveHourComm,
		},
		Weekly: model.QuotaWindowDualEstimate{
			Local:     &weeklyLocal,
			Community: weeklyComm,
		},
		Accounts: tierAccounts,
	}
}

func accountEligibleForFamily(acc model.AccountInfo, snap *model.AccountQuotaSnapshot, family string) bool {
	if family != "claude" {
		return true
	}
	if acc.ClaudeStatus == model.ProviderStatusRestricted {
		return false
	}
	if snap != nil && !snap.IsError {
		for _, g := range snap.Groups {
			if groupMatchesQuotaFamily(g, "claude") {
				return true
			}
		}
		for _, m := range snap.Models {
			if modelMatchesQuotaFamily(m, "claude") {
				return true
			}
		}
		return false
	}
	return acc.Profile.Tier == model.TierPro || acc.Profile.Tier == model.TierUltra || acc.Profile.Tier == model.TierEnterprise
}

func filterSamples(all []evaluatedLocalSample, family, tierKey, window string) []evaluatedLocalSample {
	var out []evaluatedLocalSample
	for _, it := range all {
		if it.Family == family && it.PlanTier == tierKey && it.Window == window {
			out = append(out, it)
		}
	}
	return out
}

func aggregateLocalWindowSamples(
	samples []evaluatedLocalSample,
	accountCount int,
	identities *store.OfficialIdentityRegistry,
) model.QuotaWindowValueEstimate {
	if len(samples) == 0 {
		status := "insufficient_data"
		if accountCount == 0 {
			status = "no_accounts"
		}
		return model.QuotaWindowValueEstimate{
			Status:     status,
			Confidence: "none",
			ModelMix:   []model.QuotaValueModelShare{},
		}
	}
	filtered, disputed := filterQuotaOutliers(samples)
	acc := accumulateWeightedSamples(filtered)

	costP50 := weightedQuantile(acc.costVals, 0.50)
	tokP50 := weightedQuantile(acc.tokenVals, 0.50)
	var costP25Ptr, costP75Ptr, tokP25Ptr, tokP75Ptr *float64
	if len(filtered) >= 2 {
		c25, c75 := weightedQuantile(acc.costVals, 0.25), weightedQuantile(acc.costVals, 0.75)
		t25, t75 := weightedQuantile(acc.tokenVals, 0.25), weightedQuantile(acc.tokenVals, 0.75)
		costP25Ptr, costP75Ptr = &c25, &c75
		tokP25Ptr, tokP75Ptr = &t25, &t75
	}
	var cachePtr *float64
	if acc.sumCacheDen > 0 {
		v := acc.sumCacheNum / acc.sumCacheDen
		cachePtr = &v
	}

	includesLive, coldOnly := summarizeLiveSampleFlags(filtered)
	status, confidence := classifyLocalConfidence(len(filtered), acc.sumDelta)
	if coldOnly || disputed {
		confidence = "low"
	}
	breakdown := scaleTokenBreakdown(tokP50, acc.sumTotal, acc.sumIn, acc.sumOut, acc.sumCR, acc.sumCW, acc.sumReas)
	modelMix := buildLocalModelMix(acc.modelCosts, acc.modelTokens, acc.sumWeight, costP50, tokP50, identities)

	return model.QuotaWindowValueEstimate{
		Status:               status,
		Confidence:           confidence,
		SampleWindowCount:    len(filtered),
		IncludesLiveWindow:   includesLive,
		EstimatedCostUSD:     costP50,
		CostUSDP25:           costP25Ptr,
		CostUSDP75:           costP75Ptr,
		EstimatedTotalTokens: tokP50,
		TotalTokensP25:       tokP25Ptr,
		TotalTokensP75:       tokP75Ptr,
		PricingCoverageRatio: acc.sumCoverage / math.Max(acc.sumWeight, 1e-9),
		CostLowerBound:       acc.hasLowerBound,
		PromptCacheHitRatio:  cachePtr,
		TokenBreakdown:       breakdown,
		ModelMix:             modelMix,
		Samples:              buildWindowSampleEvidences(filtered, identities),
	}
}

// 双向剔除极端值。小样本不做截尾，避免把正常的模型组合差异当成异常。
func filterQuotaOutliers(samples []evaluatedLocalSample) (kept []evaluatedLocalSample, disputed bool) {
	if len(samples) < 5 {
		return samples, false
	}
	rawCosts := make([]float64, len(samples))
	for i, sp := range samples {
		rawCosts[i] = sp.FullCostUSD
	}
	med := medianFloat64(rawCosts)
	devs := make([]float64, len(rawCosts))
	for i, c := range rawCosts {
		devs[i] = math.Abs(c - med)
	}
	mad := medianFloat64(devs)
	// 1% 的额度步长在 10% 的观测跨度下可带来约 10% 的波动，避免误删接近中位数的记录。
	limit := math.Max(0.1*med, 3.5*1.4826*mad)
	kept = make([]evaluatedLocalSample, 0, len(samples))
	var keptWeight, rejectedWeight float64
	for _, sp := range samples {
		if sp.FullCostUSD >= 0.35*med && sp.FullCostUSD <= med/0.35 && (mad == 0 || math.Abs(sp.FullCostUSD-med) <= limit) {
			kept = append(kept, sp)
			keptWeight += sp.Weight
		} else {
			rejectedWeight += sp.Weight
		}
	}
	// 按条数识别的异常若占一半以上观测权重，保留所有样本交给加权中位数，并降低置信度。
	if rejectedWeight >= keptWeight {
		return samples, true
	}
	return kept, false
}

func classifyLocalConfidence(sampleCount int, sumDelta float64) (status, confidence string) {
	if sampleCount <= 0 {
		return "insufficient_data", "none"
	}
	avgDelta := sumDelta / float64(sampleCount)
	status = "ready"
	if sampleCount == 1 {
		status = "low_sample"
	}
	if avgDelta < 0.15 {
		return status, "low"
	}
	if sampleCount >= 5 && sumDelta >= 2.0 {
		return status, "high"
	}
	if sampleCount >= 2 && sumDelta >= 0.6 {
		return status, "medium"
	}
	return status, "low"
}
