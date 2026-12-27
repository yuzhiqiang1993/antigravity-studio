package reports

import (
	"encoding/json"
	"math"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func sameQuotaWeek(reset int64, remaining float64, nextReset, endMS int64) bool {
	// 满额待用时上游可能省略重置时间。
	if reset == 0 {
		return remaining == 1
	}
	return reset > endMS/1000 && nextReset > endMS/1000 && math.Abs(float64(nextReset-reset)) <= float64(weeklyResetToleranceS)
}

// 5 小时窗口保留自己的周额度起点。周窗口可能早已开始，不能直接拿整周已用量来比。
func updateQuotaPair(rec *store.QuotaCapacityWindowRecord, snap *model.AccountQuotaSnapshot, atMS int64, clean bool) {
	if rec.Window != model.QuotaWindowFiveHour || rec.IsSpecialSubBucket {
		return
	}
	p := &rec.PairedUsage
	week := findPrimaryTrack(snap, rec.Family, model.QuotaWindowWeekly)
	if week == nil || (week.ResetEpochSec > 0 && week.ResetEpochSec <= atMS/1000) ||
		(rec.ResetEpochSec > 0 && rec.ResetEpochSec <= atMS/1000) {
		p.WeeklyBucketID = ""
		return
	}
	if clean && p.WeeklyBucketID == week.BucketID && sameQuotaWeek(p.WeeklyResetSec, p.WeeklyRemaining, week.ResetEpochSec, atMS) {
		fiveDelta := quotaDelta(p.FiveHourRemaining, rec.LatestFraction)
		weekDelta := quotaDelta(p.WeeklyRemaining, week.RemainingFraction)
		if fiveDelta > 0 && weekDelta == 0 {
			return // 周额度可能晚一次刷新才变化，保留共同起点。
		}
		if fiveDelta > 0 && weekDelta > 0 {
			p.PreciseWeekly = p.PreciseWeekly || isHighPrecisionFraction(p.WeeklyRemaining) || isHighPrecisionFraction(week.RemainingFraction)
			p.FiveHourDelta = quotaDelta(p.FiveHourDelta+fiveDelta, 0)
			p.WeeklyDelta = quotaDelta(p.WeeklyDelta+weekDelta, 0)
		}
	}
	p.FiveHourRemaining, p.WeeklyRemaining = rec.LatestFraction, week.RemainingFraction
	p.WeeklyBucketID, p.WeeklyResetSec = week.BucketID, week.ResetEpochSec
}

// 直接取 5 小时补算起点那条日志里的周余量，避免周回查从更早的请求开始。
func backfillWeeklyDelta(rec *store.QuotaCapacityWindowRecord, snap *model.AccountQuotaSnapshot, family string,
	part *store.QuotaLocalBackfill, logs []resolvedSegmentLog,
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
		if start <= 1 && start > week.RemainingFraction && sameQuotaWeek(meta.WeeklyReset, start, week.ResetEpochSec, part.ObservedAtMS) {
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

func backfillKey(rec *store.QuotaCapacityWindowRecord) quotaBackfillKey {
	p := rec.LocalBackfill
	return quotaBackfillKey{rec.AccountID, rec.Family, rec.CapturedPlanTier, rec.PaidTierID, p.StartMS, p.ObservedAtMS, p.ReqCount}
}

func applyWeeklyQuotaRatios(families []model.QuotaValueFamilyReport, ledger store.QuotaCapacityLedgerFile,
	pending map[string]*store.QuotaCapacityWindowRecord, accounts map[string]accountTierSnapshot, nowMS int64,
) {
	// 当次报告尚未落盘的补算段覆盖旧记录，只计一次。
	var fiveHours []*store.QuotaCapacityWindowRecord
	weeks := make(map[quotaBackfillKey]float64)
	collect := func(rec *store.QuotaCapacityWindowRecord) {
		if rec == nil || rec.IsSpecialSubBucket || rec.AccountID == "" {
			return
		}
		at := quotaSampleTime(*rec)
		if at <= 0 || at > nowMS || nowMS-at > localSampleMaxAgeDays*24*60*60*1000 {
			return
		}
		switch rec.Window {
		case model.QuotaWindowFiveHour:
			fiveHours = append(fiveHours, rec)
		case model.QuotaWindowWeekly:
			if validLocalBackfill(rec) {
				weeks[backfillKey(rec)] = rec.LocalBackfill.DeltaFraction
			}
		}
	}
	for i := range ledger.SealedWindows {
		collect(&ledger.SealedWindows[i])
	}
	for key, rec := range ledger.ActiveWindows {
		if pending[key] == nil {
			collect(rec)
		}
	}
	for _, rec := range pending {
		collect(rec)
	}

	// 按实际消耗加权。例如 5 小时用掉 50%、同期周额度用掉 12.5%，一周折合 4 份。
	type consumption struct{ five, week float64 }
	totals := make(map[string]consumption)
	for _, rec := range fiveHours {
		h, w := rec.PairedUsage.FiveHourDelta, rec.PairedUsage.WeeklyDelta
		if validLocalBackfill(rec) {
			delta := rec.LocalBackfill.WeeklyDelta
			if delta == 0 {
				delta = weeks[backfillKey(rec)]
			}
			if delta > 0 {
				h = quotaDelta(h+rec.LocalBackfill.DeltaFraction, 0)
				w = quotaDelta(w+delta, 0)
			}
		}
		precise := rec.PairedUsage.PreciseWeekly || isHighPrecisionFraction(w)
		if h < liveWindowMinDeltaFraction || h > 1 || w < liveMinDelta(model.QuotaWindowWeekly, precise) || w > 1 {
			continue
		}
		key := tierFamilyKey(rec.Family, resolveHistoricalSamplePlanTier(*rec, accounts))
		total := totals[key]
		totals[key] = consumption{total.five + h, total.week + w}
	}
	for _, family := range families {
		for i := range family.Tiers {
			tier := &family.Tiers[i]
			if total := totals[tierFamilyKey(family.Family, tier.TierKey)]; tier.FiveHourSupported && total.week > 0 {
				tier.FiveHourUnitsPerWeek = total.five / total.week
			}
		}
	}
}
