package reports

import (
	"cmp"
	"context"
	"encoding/json"
	"math"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

const (
	pairPreciseMinWeeklyDelta    = 0.01
	pairLargeFiveHourDelta       = 0.20
	pairLargeRatioMinWeeklyDelta = 0.005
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

func pairStepDelta(
	rec *quotaledger.QuotaCapacityWindowRecord,
	fiveFrac float64,
	fiveReset int64,
	week *quotaTrackSnapshot,
	atMS int64,
) (fiveDelta, weekDelta float64, holdAnchor, precise bool) {
	p := rec.PairedUsage
	if p.WeeklyBucketID == "" || week == nil || p.WeeklyBucketID != week.BucketID {
		return 0, 0, false, false
	}
	prevFiveReset, prevAnchorTS := pairAnchorContext(rec)
	if prevAnchorTS > 0 && atMS < prevAnchorTS {
		return 0, 0, false, false
	}
	if !sameQuotaFiveHour(prevFiveReset, fiveReset, prevAnchorTS, atMS, p.FiveHourRemaining) ||
		!sameQuotaWeek(p.WeeklyResetSec, week.ResetEpochSec, prevAnchorTS, atMS, p.WeeklyRemaining) {
		return 0, 0, false, false
	}
	fiveDelta = quotaDelta(p.FiveHourRemaining, fiveFrac)
	weekDelta = quotaDelta(p.WeeklyRemaining, week.RemainingFraction)
	if fiveDelta > 0 && weekDelta == 0 {
		return 0, 0, true, false // 周额度可能晚一次刷新才变化，保留共同起点。
	}
	if fiveDelta > 0 && weekDelta > 0 {
		precise = isHighPrecisionFraction(p.WeeklyRemaining) || isHighPrecisionFraction(week.RemainingFraction)
		return fiveDelta, weekDelta, false, precise
	}
	return 0, 0, false, false
}

// 5 小时窗口保留自己的周额度起点。同期双窗口扣减只依赖上游快照，不依赖本机调用日志是否完整。
func updateQuotaPair(rec *quotaledger.QuotaCapacityWindowRecord, snap *model.AccountQuotaSnapshot, atMS int64) {
	if rec == nil || rec.Window != model.QuotaWindowFiveHour || rec.IsSpecialSubBucket {
		return
	}
	p := &rec.PairedUsage
	week := findPrimaryTrack(snap, rec.Family, model.QuotaWindowWeekly)
	if week == nil || (week.ResetEpochSec > 0 && week.ResetEpochSec <= atMS/1000) ||
		(rec.ResetEpochSec > 0 && rec.ResetEpochSec <= atMS/1000) {
		p.WeeklyBucketID = ""
		return
	}
	fiveDelta, weekDelta, holdAnchor, precise := pairStepDelta(rec, rec.LatestFraction, rec.ResetEpochSec, week, atMS)
	if holdAnchor {
		return
	}
	if fiveDelta > 0 && weekDelta > 0 {
		p.PreciseWeekly = p.PreciseWeekly || precise
		p.FiveHourDelta = quotaDelta(p.FiveHourDelta+fiveDelta, 0)
		p.WeeklyDelta = quotaDelta(p.WeeklyDelta+weekDelta, 0)
	}
	p.FiveHourRemaining, p.WeeklyRemaining = rec.LatestFraction, week.RemainingFraction
	p.FiveHourResetSec, p.WeeklyResetSec = rec.ResetEpochSec, week.ResetEpochSec
	p.WeeklyBucketID, p.AnchorTS = week.BucketID, atMS
}

// 兼容升级前遗留或在途未落盘的活跃窗口，只读补齐锚点到当前最新快照的同期扣减。
func liveUnsettledPairDelta(rec *quotaledger.QuotaCapacityWindowRecord, snap *model.AccountQuotaSnapshot) (float64, float64, bool) {
	if rec == nil || snap == nil || snap.IsError || snap.IsForbidden ||
		rec.Window != model.QuotaWindowFiveHour || rec.IsSpecialSubBucket {
		return 0, 0, false
	}
	snapMS := normalizeEpochMS(snap.FetchedAt)
	if snapMS <= 0 {
		return 0, 0, false
	}
	five := findPrimaryTrack(snap, rec.Family, model.QuotaWindowFiveHour)
	week := findPrimaryTrack(snap, rec.Family, model.QuotaWindowWeekly)
	if five == nil || week == nil || five.BucketID != rec.BucketID {
		return 0, 0, false
	}
	if (five.ResetEpochSec > 0 && five.ResetEpochSec <= snapMS/1000) ||
		(week.ResetEpochSec > 0 && week.ResetEpochSec <= snapMS/1000) {
		return 0, 0, false
	}
	_, anchorTS := pairAnchorContext(rec)
	if anchorTS > 0 && snapMS <= anchorTS {
		return 0, 0, false
	}
	h, w, _, precise := pairStepDelta(rec, five.RemainingFraction, five.ResetEpochSec, week, snapMS)
	return h, w, precise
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

type pairedQuotaTotal struct {
	five, week float64
	precise    bool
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
	type pairEntry struct {
		rec    *quotaledger.QuotaCapacityWindowRecord
		active bool
	}
	var fiveHours []pairEntry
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
			fiveHours = append(fiveHours, pairEntry{rec: rec, active: active})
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

	// 按实际消耗加权合并同期扣减，最终在 (模型池, 套餐档位) 汇总后再判断门槛。
	totals := make(map[string]pairedQuotaTotal)
	for _, entry := range fiveHours {
		rec := entry.rec
		h, w := rec.PairedUsage.FiveHourDelta, rec.PairedUsage.WeeklyDelta
		precise := rec.PairedUsage.PreciseWeekly || isHighPrecisionFraction(w)
		if entry.active {
			if lh, lw, lp := liveUnsettledPairDelta(rec, accounts[rec.AccountID].Snapshot); lh > 0 && lw > 0 {
				h = quotaDelta(h+lh, 0)
				w = quotaDelta(w+lw, 0)
				precise = precise || lp
			}
		}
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
		key := tierFamilyKey(rec.Family, resolveHistoricalSamplePlanTier(*rec, accounts))
		total := totals[key]
		totals[key] = pairedQuotaTotal{five: total.five + h, week: total.week + w, precise: total.precise || precise}
	}
	for _, family := range families {
		for i := range family.Tiers {
			tier := &family.Tiers[i]
			total := totals[tierFamilyKey(family.Family, tier.TierKey)]
			if tier.FiveHourSupported && meetsWeeklyRatioThreshold(total.five, total.week, total.precise) {
				tier.FiveHourUnitsPerWeek = total.five / total.week
			}
		}
	}
}

type logPairGroupKey struct {
	account, family, tier string
}

type logPairPoint struct {
	snapMS int64
	h, w   float64
	hReset int64
	wReset int64
}

func (s *QuotaValueService) applyLogWeeklyQuotaRatios(
	ctx context.Context,
	families []model.QuotaValueFamilyReport,
	accounts map[string]accountTierSnapshot,
	nowMS int64,
) {
	if s.Activity == nil {
		return
	}
	needed := make(map[string]bool)
	for _, family := range families {
		for _, tier := range family.Tiers {
			if tier.FiveHourSupported && tier.AccountCount > 0 && tier.FiveHourUnitsPerWeek == 0 {
				needed[tierFamilyKey(family.Family, tier.TierKey)] = true
			}
		}
	}
	if len(needed) == 0 {
		return
	}
	minTSMS := max(int64(0), nowMS-int64(localSampleMaxAgeDays)*24*60*60*1000)
	rows, err := s.Activity.QueryOfficialPairedQuotaLogs(ctx, minTSMS, nowMS)
	if err != nil || len(rows) == 0 {
		return
	}
	groups := collectLogPairGroups(rows, accounts, needed, minTSMS, nowMS)
	appendLiveSnapshotsToLogPairs(groups, accounts, needed, minTSMS, nowMS)

	totals := make(map[string]pairedQuotaTotal)
	for gk, pts := range groups {
		h, w, precise := accumulateLogPairPoints(pts)
		if h <= 0 || w <= 0 {
			continue
		}
		key := tierFamilyKey(gk.family, gk.tier)
		total := totals[key]
		totals[key] = pairedQuotaTotal{five: total.five + h, week: total.week + w, precise: total.precise || precise}
	}
	for _, family := range families {
		for i := range family.Tiers {
			tier := &family.Tiers[i]
			if !tier.FiveHourSupported || tier.FiveHourUnitsPerWeek > 0 {
				continue
			}
			total := totals[tierFamilyKey(family.Family, tier.TierKey)]
			if meetsWeeklyRatioThreshold(total.five, total.week, total.precise) {
				tier.FiveHourUnitsPerWeek = total.five / total.week
			}
		}
	}
}

func collectLogPairGroups(
	rows []store.OfficialPairedQuotaRow,
	accounts map[string]accountTierSnapshot,
	needed map[string]bool,
	minTSMS, nowMS int64,
) map[logPairGroupKey][]logPairPoint {
	groups := make(map[logPairGroupKey][]logPairPoint)
	for _, row := range rows {
		var meta quotaLogMetadata
		if json.Unmarshal([]byte(row.ExtraMetadataJSON), &meta) != nil {
			continue
		}
		if (meta.Family != "gemini" && meta.Family != "claude") ||
			meta.FiveHourRemaining == nil || meta.WeeklyRemaining == nil {
			continue
		}
		h, w := *meta.FiveHourRemaining, *meta.WeeklyRemaining
		snapMS := meta.SnapshotSec * 1000
		if h < 0 || h > 1 || w < 0 || w > 1 || meta.SnapshotSec <= 0 || snapMS < minTSMS || snapMS > nowMS ||
			meta.FiveHourReset <= meta.SnapshotSec || meta.WeeklyReset <= meta.SnapshotSec ||
			snapMS < meta.FiveHourReset*1000-fiveHourWindowMS || snapMS < meta.WeeklyReset*1000-weeklyWindowMS {
			continue
		}
		tier := meta.PlanTier
		if info, ok := accounts[row.AccountID]; ok {
			if tier == "" || (model.IsUltraPlanTier(tier) && info.BaseTier == model.TierUltra) {
				tier = info.PlanTier
			}
		}
		if !needed[tierFamilyKey(meta.Family, tier)] {
			continue
		}
		accKey := strings.TrimSpace(row.AccountID)
		if accKey == "" {
			if email := strings.TrimSpace(row.HostEmail); email != "" {
				accKey = "email:" + email
			}
		}
		if accKey == "" {
			continue
		}
		gk := logPairGroupKey{account: accKey, family: meta.Family, tier: tier}
		groups[gk] = append(groups[gk], logPairPoint{snapMS: snapMS, h: h, w: w, hReset: meta.FiveHourReset, wReset: meta.WeeklyReset})
	}
	return groups
}

func appendLiveSnapshotsToLogPairs(
	groups map[logPairGroupKey][]logPairPoint,
	accounts map[string]accountTierSnapshot,
	needed map[string]bool,
	minTSMS, nowMS int64,
) {
	for id, info := range accounts {
		snap := info.Snapshot
		if snap == nil || snap.IsError || snap.IsForbidden {
			continue
		}
		snapMS := normalizeEpochMS(snap.FetchedAt)
		if snapMS < minTSMS || snapMS > nowMS {
			continue
		}
		for _, family := range []string{"gemini", "claude"} {
			if !needed[tierFamilyKey(family, info.PlanTier)] {
				continue
			}
			five := findPrimaryTrack(snap, family, model.QuotaWindowFiveHour)
			week := findPrimaryTrack(snap, family, model.QuotaWindowWeekly)
			if five == nil || week == nil || five.ResetEpochSec <= snapMS/1000 || week.ResetEpochSec <= snapMS/1000 {
				continue
			}
			gk := logPairGroupKey{account: id, family: family, tier: info.PlanTier}
			groups[gk] = append(groups[gk], logPairPoint{
				snapMS: snapMS, h: five.RemainingFraction, w: week.RemainingFraction,
				hReset: five.ResetEpochSec, wReset: week.ResetEpochSec,
			})
		}
	}
}

func accumulateLogPairPoints(pts []logPairPoint) (fiveTotal, weekTotal float64, precise bool) {
	if len(pts) < 2 {
		return 0, 0, false
	}
	slices.SortFunc(pts, func(a, b logPairPoint) int { return cmp.Compare(a.snapMS, b.snapMS) })
	anchor := pts[0]
	for _, pt := range pts[1:] {
		if pt.snapMS == anchor.snapMS {
			continue
		}
		if sameQuotaFiveHour(anchor.hReset, pt.hReset, anchor.snapMS, pt.snapMS, anchor.h) &&
			sameQuotaWeek(anchor.wReset, pt.wReset, anchor.snapMS, pt.snapMS, anchor.w) {
			dh := quotaDelta(anchor.h, pt.h)
			dw := quotaDelta(anchor.w, pt.w)
			if dh > 0 && dw == 0 {
				continue
			}
			if dh > 0 && dw > 0 {
				fiveTotal = quotaDelta(fiveTotal+dh, 0)
				weekTotal = quotaDelta(weekTotal+dw, 0)
				precise = precise || isHighPrecisionFraction(anchor.w) || isHighPrecisionFraction(pt.w)
			}
		}
		anchor = pt
	}
	return fiveTotal, weekTotal, precise
}
