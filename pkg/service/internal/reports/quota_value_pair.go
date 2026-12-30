package reports

import (
	"context"
	"encoding/json"
	"math"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

const (
	pairPreciseMinWeeklyDelta    = 0.01
	pairLargeFiveHourDelta       = 0.20
	pairLargeRatioMinWeeklyDelta = 0.005
)

type pairSpanStatus uint8

const (
	pairSpanUpdate pairSpanStatus = iota
	pairSpanHold
	pairSpanReanchor
)

func normalizeEpochMS(ts int64) int64 {
	if ts > 0 && ts < 100_000_000_000 {
		return ts * 1000
	}
	return ts
}

func sameQuotaFiveHour(prevReset, nextReset, prevAnchorTS, atMS int64, prevRemaining float64) bool {
	if prevReset > 0 {
		return prevReset > atMS/1000 && nextReset > atMS/1000 &&
			math.Abs(float64(nextReset-prevReset)) <= float64(fiveHourResetToleranceS)
	}
	if prevRemaining < 0.9999 || nextReset <= atMS/1000 || prevAnchorTS <= 0 || atMS < prevAnchorTS {
		return false
	}
	return atMS-prevAnchorTS < fiveHourWindowMS &&
		nextReset*1000-fiveHourWindowMS >= prevAnchorTS-fiveHourResetToleranceS*1000
}

func sameQuotaWeek(prevReset, nextReset, prevAnchorTS, atMS int64, prevRemaining float64) bool {
	if prevReset > 0 {
		return prevReset > atMS/1000 && nextReset > atMS/1000 &&
			math.Abs(float64(nextReset-prevReset)) <= float64(weeklyResetToleranceS)
	}
	if prevRemaining < 0.9999 {
		return false
	}
	if nextReset == 0 {
		return true
	}
	if nextReset <= atMS/1000 {
		return false
	}
	if prevAnchorTS <= 0 {
		return true
	}
	return atMS >= prevAnchorTS && atMS-prevAnchorTS < weeklyWindowMS &&
		nextReset*1000-weeklyWindowMS >= prevAnchorTS-weeklyResetToleranceS*1000
}

func pairAnchorContext(rec *quotaledger.QuotaCapacityWindowRecord) (fiveReset, anchorTS int64) {
	p := rec.PairedUsage
	if p.AnchorTS > 0 {
		return p.FiveHourResetSec, p.AnchorTS
	}
	if rec.LastFullTS > 0 && p.FiveHourRemaining >= 0.9999 &&
		rec.CleanDeltaFraction == 0 && rec.DirtyDeltaFraction == 0 && p.FiveHourDelta == 0 {
		return 0, rec.LastFullTS
	}
	if !rec.StandbyFull && rec.ResetEpochSec > 0 {
		if rec.LastCleanTS > 0 {
			return rec.ResetEpochSec, rec.LastCleanTS
		}
		return rec.ResetEpochSec, rec.LastObservedTS
	}
	return 0, rec.LastFullTS
}

func pairSameSpan(
	rec *quotaledger.QuotaCapacityWindowRecord,
	fiveReset int64,
	week *quotaTrackSnapshot,
	atMS int64,
) bool {
	p := rec.PairedUsage
	if p.WeeklyBucketID == "" || week == nil || p.WeeklyBucketID != week.BucketID {
		return false
	}
	prevFiveReset, prevAnchorTS := pairAnchorContext(rec)
	if prevAnchorTS > 0 && atMS < prevAnchorTS {
		return false
	}
	return sameQuotaFiveHour(prevFiveReset, fiveReset, prevAnchorTS, atMS, p.FiveHourRemaining) &&
		sameQuotaWeek(p.WeeklyResetSec, week.ResetEpochSec, prevAnchorTS, atMS, p.WeeklyRemaining)
}

func pairSpanTotals(
	p quotaledger.QuotaPairedUsage,
	fiveFrac, weekFrac float64,
) (totalFive, totalWeek float64, status pairSpanStatus, precise bool) {
	startFive, startWeek := p.FiveHourRemaining, p.WeeklyRemaining
	baseFive, baseWeek := p.FiveHourDelta, p.WeeklyDelta
	if p.SpanActive {
		startFive, startWeek = p.SpanStartFiveHour, p.SpanStartWeekly
		baseFive, baseWeek = p.SpanBaseFiveHour, p.SpanBaseWeekly
	}
	dh := quotaDelta(startFive, fiveFrac)
	dw := quotaDelta(startWeek, weekFrac)
	if dh > 0 && dw > 0 {
		precise = p.PreciseWeekly || isHighPrecisionFraction(startWeek) || isHighPrecisionFraction(weekFrac)
		return quotaDelta(baseFive+dh, 0), quotaDelta(baseWeek+dw, 0), pairSpanUpdate, precise
	}
	if dh > 0 && dw == 0 {
		// 周额度可能晚一次刷新才变化，保留当前段起点等待下次配对。
		return baseFive, baseWeek, pairSpanHold, p.PreciseWeekly
	}
	// 5h 未扣减或上游预扣退还导致余量高于段起点时，重锚到最新余量避免永久偏差。
	return baseFive, baseWeek, pairSpanReanchor, p.PreciseWeekly
}

// 5 小时窗口保留自己的周额度起点。同期双窗口扣减只依赖上游快照，不依赖本机调用日志是否完整。
// 同一 (5h, 周) 重置周期内始终按首尾净差计算，自动冲抵上游并发预扣退还带来的微回升误差。
func updateQuotaPair(rec *quotaledger.QuotaCapacityWindowRecord, snap *model.AccountQuotaSnapshot, atMS int64) {
	if rec == nil || rec.Window != model.QuotaWindowFiveHour || rec.IsSpecialSubBucket {
		return
	}
	p := &rec.PairedUsage
	week := findPrimaryTrack(snap, rec.Family, model.QuotaWindowWeekly)
	if week == nil || (week.ResetEpochSec > 0 && week.ResetEpochSec <= atMS/1000) ||
		(rec.ResetEpochSec > 0 && rec.ResetEpochSec <= atMS/1000) {
		p.WeeklyBucketID = ""
		p.SpanActive = false
		return
	}
	if pairSameSpan(rec, rec.ResetEpochSec, week, atMS) {
		if !p.SpanActive {
			p.SpanStartFiveHour, p.SpanStartWeekly = p.FiveHourRemaining, p.WeeklyRemaining
			p.SpanBaseFiveHour, p.SpanBaseWeekly = p.FiveHourDelta, p.WeeklyDelta
			p.SpanActive = true
		}
		totalFive, totalWeek, status, precise := pairSpanTotals(*p, rec.LatestFraction, week.RemainingFraction)
		switch status {
		case pairSpanHold:
			return
		case pairSpanReanchor:
			p.SpanStartFiveHour, p.SpanStartWeekly = rec.LatestFraction, week.RemainingFraction
			p.FiveHourDelta, p.WeeklyDelta = p.SpanBaseFiveHour, p.SpanBaseWeekly
		case pairSpanUpdate:
			p.FiveHourDelta, p.WeeklyDelta = totalFive, totalWeek
			p.PreciseWeekly = precise
		}
		p.FiveHourRemaining, p.WeeklyRemaining = rec.LatestFraction, week.RemainingFraction
		p.FiveHourResetSec, p.WeeklyResetSec = rec.ResetEpochSec, week.ResetEpochSec
		p.WeeklyBucketID, p.AnchorTS = week.BucketID, atMS
		return
	}
	p.SpanStartFiveHour, p.SpanStartWeekly = rec.LatestFraction, week.RemainingFraction
	p.SpanBaseFiveHour, p.SpanBaseWeekly = p.FiveHourDelta, p.WeeklyDelta
	p.SpanActive = true
	p.FiveHourRemaining, p.WeeklyRemaining = rec.LatestFraction, week.RemainingFraction
	p.FiveHourResetSec, p.WeeklyResetSec = rec.ResetEpochSec, week.ResetEpochSec
	p.WeeklyBucketID, p.AnchorTS = week.BucketID, atMS
}

// 兼容升级前遗留或在途未落盘的活跃窗口，只读计算锚点到当前最新快照的净同期扣减。
func liveResolvedPairUsage(rec *quotaledger.QuotaCapacityWindowRecord, snap *model.AccountQuotaSnapshot) (float64, float64, bool) {
	if rec == nil || snap == nil || snap.IsError || snap.IsForbidden ||
		rec.Window != model.QuotaWindowFiveHour || rec.IsSpecialSubBucket {
		return rec.PairedUsage.FiveHourDelta, rec.PairedUsage.WeeklyDelta, rec.PairedUsage.PreciseWeekly
	}
	h, w, precise := rec.PairedUsage.FiveHourDelta, rec.PairedUsage.WeeklyDelta, rec.PairedUsage.PreciseWeekly
	snapMS := normalizeEpochMS(snap.FetchedAt)
	if snapMS <= 0 {
		return h, w, precise
	}
	five := findPrimaryTrack(snap, rec.Family, model.QuotaWindowFiveHour)
	week := findPrimaryTrack(snap, rec.Family, model.QuotaWindowWeekly)
	if five == nil || week == nil || five.BucketID != rec.BucketID {
		return h, w, precise
	}
	if (five.ResetEpochSec > 0 && five.ResetEpochSec <= snapMS/1000) ||
		(week.ResetEpochSec > 0 && week.ResetEpochSec <= snapMS/1000) {
		return h, w, precise
	}
	_, anchorTS := pairAnchorContext(rec)
	if anchorTS > 0 && snapMS <= anchorTS {
		return h, w, precise
	}
	if !pairSameSpan(rec, five.ResetEpochSec, week, snapMS) {
		return h, w, precise
	}
	totalFive, totalWeek, status, nextPrecise := pairSpanTotals(rec.PairedUsage, five.RemainingFraction, week.RemainingFraction)
	if status != pairSpanUpdate {
		return h, w, precise
	}
	return totalFive, totalWeek, nextPrecise
}

// 直接取 5 小时补算起点那条日志里的周余量，避免周回查从更早的请求开始。
func backfillWeeklyDelta(rec *quotaledger.QuotaCapacityWindowRecord, snap *model.AccountQuotaSnapshot, family string,
	part *quotaledger.QuotaLocalBackfill, logs []resolvedSegmentLog,
) float64 {
	// 回查旧游标时快照可能已经更新。只用该游标当时保存的周余量。
	var week *quotaTrackSnapshot
	if rec == nil {
		week = findPrimaryTrack(snap, family, model.QuotaWindowWeekly)
	} else {
		p := rec.PairedUsage
		if p.WeeklyBucketID == "" || rec.LastCleanTS != part.ObservedAtMS || p.FiveHourRemaining != rec.LastCleanFraction {
			return 0
		}
		week = &quotaTrackSnapshot{ResetEpochSec: p.WeeklyResetSec, RemainingFraction: p.WeeklyRemaining}
	}
	if week == nil || week.ResetEpochSec <= part.ObservedAtMS/1000 || week.ResetEpochSec*1000-weeklyWindowMS > part.StartMS {
		return 0
	}
	for _, log := range logs {
		if log.SnapshotMS != part.StartMS || log.Remaining == nil || quotaDelta(*log.Remaining, part.StartFraction) != 0 {
			continue
		}
		var meta quotaLogMetadata
		if json.Unmarshal([]byte(log.Row.ExtraMetadataJSON), &meta) != nil || meta.WeeklyRemaining == nil {
			continue
		}
		start := *meta.WeeklyRemaining
		if start <= 1 && start > week.RemainingFraction &&
			sameQuotaWeek(meta.WeeklyReset, week.ResetEpochSec, part.StartMS, part.ObservedAtMS, start) {
			return quotaDelta(start, week.RemainingFraction)
		}
	}
	return 0
}

// 旧台账没有同期周扣减，只接受账号、模型池、套餐及起止快照都相同的补算段。
type quotaBackfillKey struct {
	account, family, tier, paidID string
	startMS, endMS                int64
	requests                      int
}

func backfillKey(rec *quotaledger.QuotaCapacityWindowRecord) quotaBackfillKey {
	p := rec.LocalBackfill
	return quotaBackfillKey{rec.AccountID, rec.Family, rec.CapturedPlanTier, rec.PaidTierID, p.StartMS, p.ObservedAtMS, p.ReqCount}
}

type pairedQuotaSample struct {
	five, week float64
	precise    bool
}

type pairedQuotaCluster struct {
	family, tier string
	fiveReset    int64
	weekReset    int64
	sharedPool   bool
	accountID    string
	five, week   float64
	precise      bool
}

func meetsWeeklyRatioThreshold(five, week float64, precise bool) bool {
	if five < liveWindowMinDeltaFraction || week <= 0 {
		return false
	}
	if !precise {
		return week >= liveWindowMinDeltaFraction
	}
	return week >= pairPreciseMinWeeklyDelta || (five >= pairLargeFiveHourDelta && week >= pairLargeRatioMinWeeklyDelta)
}

func (s *QuotaValueService) populateWeeklyQuotaRatios(
	ctx context.Context,
	families []model.QuotaValueFamilyReport,
	ledger quotaledger.QuotaCapacityLedgerFile,
	pending map[string]*quotaledger.QuotaCapacityWindowRecord,
	accounts map[string]accountTierSnapshot,
	nowMS int64,
) {
	applyWeeklyQuotaRatios(families, ledger, pending, accounts, nowMS)
	s.applyLogWeeklyQuotaRatios(ctx, families, accounts, nowMS)
}

func applyWeeklyQuotaRatios(families []model.QuotaValueFamilyReport, ledger quotaledger.QuotaCapacityLedgerFile,
	pending map[string]*quotaledger.QuotaCapacityWindowRecord, accounts map[string]accountTierSnapshot, nowMS int64,
) {
	fiveHours, weeks := collectLedgerPairEntries(ledger, pending, nowMS)
	sharedAccounts := detectSharedPoolAccountsFromIndex(accounts)
	var clusters []pairedQuotaCluster
	for _, entry := range fiveHours {
		rec := entry.rec
		h, w, precise := rec.PairedUsage.FiveHourDelta, rec.PairedUsage.WeeklyDelta, rec.PairedUsage.PreciseWeekly
		if entry.active {
			h, w, precise = liveResolvedPairUsage(rec, accounts[rec.AccountID].Snapshot)
		}
		precise = precise || isHighPrecisionFraction(w)
		if validLocalBackfill(rec) {
			delta := rec.LocalBackfill.WeeklyDelta
			if delta == 0 {
				delta = weeks[backfillKey(rec)]
			}
			if delta > 0 {
				h = quotaDelta(h+rec.LocalBackfill.DeltaFraction, 0)
				w = quotaDelta(w+delta, 0)
				precise = precise || isHighPrecisionFraction(delta)
			}
		}
		if h <= 0 || h > 1 || w <= 0 || w > 1 {
			continue
		}
		cand := pairedQuotaCluster{
			family: rec.Family, tier: resolveHistoricalSamplePlanTier(*rec, accounts),
			fiveReset: rec.ResetEpochSec, weekReset: rec.PairedUsage.WeeklyResetSec,
			sharedPool: hasSharedQuotaPoolReason(rec.DirtyReasons) || sharedAccounts[accountFamilyKey(rec.AccountID, rec.Family)],
			accountID:  rec.AccountID, five: h, week: w, precise: precise,
		}
		clusters = mergeSharedPoolPairCluster(clusters, cand)
	}
	assignWeeklyRatioClusters(families, clusters, false)
}

type ledgerPairEntry struct {
	rec    *quotaledger.QuotaCapacityWindowRecord
	active bool
}

func collectLedgerPairEntries(
	ledger quotaledger.QuotaCapacityLedgerFile,
	pending map[string]*quotaledger.QuotaCapacityWindowRecord,
	nowMS int64,
) ([]ledgerPairEntry, map[quotaBackfillKey]float64) {
	var fiveHours []ledgerPairEntry
	weeks := make(map[quotaBackfillKey]float64)
	collect := func(rec *quotaledger.QuotaCapacityWindowRecord, active bool) {
		if rec == nil || rec.IsSpecialSubBucket || rec.AccountID == "" {
			return
		}
		at := quotaSampleTime(*rec)
		if at <= 0 || at > nowMS || nowMS-at > localSampleMaxAgeDays*24*60*60*1000 {
			return
		}
		switch rec.Window {
		case model.QuotaWindowFiveHour:
			fiveHours = append(fiveHours, ledgerPairEntry{rec: rec, active: active})
		case model.QuotaWindowWeekly:
			if validLocalBackfill(rec) {
				weeks[backfillKey(rec)] = rec.LocalBackfill.DeltaFraction
			}
		}
	}
	for i := range ledger.SealedWindows {
		collect(&ledger.SealedWindows[i], false)
	}
	for key, rec := range ledger.ActiveWindows {
		if pending[key] == nil {
			collect(rec, true)
		}
	}
	for _, rec := range pending {
		collect(rec, true)
	}
	return fiveHours, weeks
}

func mergeSharedPoolPairCluster(clusters []pairedQuotaCluster, cand pairedQuotaCluster) []pairedQuotaCluster {
	if cand.fiveReset > 0 && cand.weekReset > 0 {
		for i := range clusters {
			if !sameSharedPoolPairCycle(clusters[i], cand) {
				continue
			}
			if cand.five > clusters[i].five {
				clusters[i] = cand
			}
			return clusters
		}
	}
	return append(clusters, cand)
}

func assignWeeklyRatioClusters(families []model.QuotaValueFamilyReport, clusters []pairedQuotaCluster, onlyMissing bool) {
	byKey := make(map[string][]pairedQuotaSample)
	for _, cl := range clusters {
		key := tierFamilyKey(cl.family, cl.tier)
		byKey[key] = append(byKey[key], pairedQuotaSample{five: cl.five, week: cl.week, precise: cl.precise})
	}
	for _, family := range families {
		for i := range family.Tiers {
			tier := &family.Tiers[i]
			if !tier.FiveHourSupported || (onlyMissing && tier.FiveHourUnitsPerWeek > 0) {
				continue
			}
			if ratio := aggregateWeeklyRatioSamples(byKey[tierFamilyKey(family.Family, tier.TierKey)]); ratio > 0 {
				tier.FiveHourUnitsPerWeek = ratio
			}
		}
	}
}

func detectSharedPoolAccountsFromIndex(accounts map[string]accountTierSnapshot) map[string]bool {
	if len(accounts) < 2 {
		return nil
	}
	quotas := make(map[string]model.AccountQuotaSnapshot, len(accounts))
	for id, info := range accounts {
		if info.Snapshot != nil {
			quotas[id] = *info.Snapshot
		}
	}
	return detectSharedPoolAccountsFromQuotas(quotas)
}

func sameSharedPoolPairCycle(a, b pairedQuotaCluster) bool {
	if a.family != b.family || a.tier != b.tier || a.accountID == b.accountID {
		return false
	}
	if !a.sharedPool && !b.sharedPool {
		return false
	}
	return absInt64(a.fiveReset-b.fiveReset) <= sharedPoolResetToleranceSec &&
		absInt64(a.weekReset-b.weekReset) <= sharedPoolResetToleranceSec
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// aggregateWeeklyRatioSamples 先核验总扣减是否达门槛，在有效周期数 >= 3 时取加权中位数抑制在途瞬时预扣抖动；
// 周期数较少（< 3）时直接按总 5h 扣减除以总周扣减。
func aggregateWeeklyRatioSamples(samples []pairedQuotaSample) float64 {
	var sumFive, sumWeek float64
	precise := false
	for _, sp := range samples {
		sumFive += sp.five
		sumWeek += sp.week
		precise = precise || sp.precise
	}
	if !meetsWeeklyRatioThreshold(sumFive, sumWeek, precise) {
		return 0
	}
	ratios := make([]weightedValue, 0, len(samples))
	for _, sp := range samples {
		if sp.five >= 0.05 && sp.week > 0 {
			ratios = append(ratios, weightedValue{Value: sp.five / sp.week, Weight: sp.five})
		}
	}
	if len(ratios) >= 3 {
		return weightedQuantile(ratios, 0.50)
	}
	return sumFive / sumWeek
}
