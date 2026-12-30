package reports

import (
	"context"
	"maps"
	"math"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

// 一次报告只提交一次新增的本机补算段，查询日志时不持有台账写锁。
type quotaReportWindows struct {
	active  map[string]*quotaledger.QuotaCapacityWindowRecord
	pending map[string]*quotaledger.QuotaCapacityWindowRecord
}

func (w *quotaReportWindows) remember(info accountTierSnapshot, track quotaTrackSnapshot, rec *quotaledger.QuotaCapacityWindowRecord, part *quotaledger.QuotaLocalBackfill) {
	key := quotaTrackKey(info.Account.ID, track.Family, track.Window, track.BucketID)
	if rec == nil {
		if w.active[key] != nil {
			return // 等采集器处理切窗，不能覆盖尚未封存的旧记录。
		}
		rec = newWindowRecord(key, info.Account.ID, info.Snapshot, track, part.ObservedAtMS, false,
			info.BaseTier, info.PlanTier, info.TierSource, info.UnambiguousUltra)
	}
	next := *rec
	next.LocalBackfill = part
	if w.pending == nil {
		w.pending = make(map[string]*quotaledger.QuotaCapacityWindowRecord)
	}
	w.pending[key] = &next
}

func (w *quotaReportWindows) save(ledger *quotaledger.QuotaCapacityLedgerStore) error {
	if len(w.pending) == 0 || ledger == nil {
		return nil
	}
	return ledger.Update(func(file *quotaledger.QuotaCapacityLedgerFile) bool {
		changed := false
		for key, next := range w.pending {
			current := file.ActiveWindows[key]
			if w.active[key] == nil {
				if current == nil {
					file.ActiveWindows[key] = next
					changed = true
				}
				continue
			}
			// 报告生成期间可能已经刷新、切窗或有另一份报告先写入。
			if current == nil || current.LocalBackfill != nil || current.LastObservedTS != next.LastObservedTS ||
				current.LastCleanTS != next.LastCleanTS || current.LastCleanFraction != next.LastCleanFraction ||
				current.ResetEpochSec != next.ResetEpochSec || current.WindowStartTS != next.WindowStartTS || current.BackfillMinTS != next.BackfillMinTS ||
				current.CapturedPlanTier != next.CapturedPlanTier || current.PaidTierID != next.PaidTierID ||
				current.CleanDeltaFraction != next.CleanDeltaFraction || current.DirtyDeltaFraction > 0 || len(current.DirtyReasons) > 0 {
				continue
			}
			current.LocalBackfill = next.LocalBackfill
			changed = true
		}
		return changed
	})
}

// 只保存早于已采集请求的用量。实时尾段的 ID 已由 extendsLiveObservation 完整核对。
func localBackfillPart(rec *quotaledger.QuotaCapacityWindowRecord, temp *quotaledger.QuotaCapacityWindowRecord,
	logs []resolvedSegmentLog, baselineMS int64, pricing *store.PricingCatalog,
) *quotaledger.QuotaLocalBackfill {
	if baselineMS <= 0 || baselineMS >= temp.LastObservedTS || temp.CleanDeltaFraction <= 0 || temp.CleanDeltaFraction > 1 {
		return nil
	}
	part := &quotaledger.QuotaLocalBackfill{
		StartMS: baselineMS, ObservedAtMS: temp.LastObservedTS,
		StartFraction: quotaDelta(temp.LastCleanFraction+temp.CleanDeltaFraction, 0),
		DeltaFraction: temp.CleanDeltaFraction,
	}
	if rec != nil && rec.ReqCount > 0 {
		part.DeltaFraction = quotaDelta(part.DeltaFraction, rec.CleanDeltaFraction)
		prefix := logs[:0]
		for _, entry := range logs {
			if !rec.CountedLogIDs[entry.Row.ID] {
				prefix = append(prefix, entry)
			}
		}
		temp = &quotaledger.QuotaCapacityWindowRecord{}
		accumulateSegmentLogs(temp, prefix, pricing, nil)
	}
	if part.DeltaFraction <= 0 || part.StartFraction > 1 || temp.ReqCount == 0 {
		return nil
	}
	part.ReqCount, part.IncompleteCalls, part.ModelBuckets = temp.ReqCount, temp.IncompleteCalls, temp.ModelBuckets
	return part
}

func validLocalBackfill(rec *quotaledger.QuotaCapacityWindowRecord) bool {
	p := rec.LocalBackfill
	if p == nil || p.StartMS <= 0 || p.ObservedAtMS <= p.StartMS || p.ObservedAtMS > rec.LastCleanTS ||
		p.StartMS < rec.WindowStartTS || p.ReqCount <= 0 || len(p.ModelBuckets) == 0 ||
		p.DeltaFraction <= 0 || p.StartFraction > 1 || p.StartFraction < p.DeltaFraction {
		return false
	}
	delta := quotaDelta(rec.CleanDeltaFraction+p.DeltaFraction, 0)
	// 未匹配扣减只用于核对首尾余量，不能进入本机估算分母。
	return delta <= 1 && delta <= p.StartFraction && math.Abs(p.StartFraction-delta-rec.DirtyDeltaFraction-rec.LastCleanFraction) <= 1e-6
}

// 仅在本机投影上合并，保留实时请求计数、计价桶以及社区样本的独立性。
func withLocalBackfill(rec quotaledger.QuotaCapacityWindowRecord) (quotaledger.QuotaCapacityWindowRecord, bool) {
	if !validLocalBackfill(&rec) {
		return rec, false
	}
	p := rec.LocalBackfill
	if rec.ReqCount == 0 {
		rec.LastCleanTS = p.ObservedAtMS
	}
	rec.CleanDeltaFraction = quotaDelta(rec.CleanDeltaFraction+p.DeltaFraction, 0)
	rec.HasPreciseCleanSegment = rec.HasPreciseCleanSegment || isHighPrecisionFraction(p.StartFraction) || isHighPrecisionFraction(p.DeltaFraction)
	rec.ReqCount += p.ReqCount
	rec.IncompleteCalls += p.IncompleteCalls
	buckets := maps.Clone(p.ModelBuckets)
	for key, bucket := range rec.ModelBuckets {
		buckets["active|"+key] = bucket
	}
	rec.ModelBuckets = buckets
	return rec, true
}

func (s *QuotaValueService) evaluateSavedBackfill(rec quotaledger.QuotaCapacityWindowRecord, track *quotaTrackSnapshot,
	email, planTier string, pricing *store.PricingCatalog, nowMS int64, current liveWindowEvaluation,
) liveWindowEvaluation {
	combined, ok := withLocalBackfill(rec)
	if !ok {
		return current
	}
	result := evaluateLiveRecord(&combined, track, email, planTier, pricing, s.Identities, nowMS, quotaSampleSourceCold, false)
	if current.Sample != nil {
		if result.Sample == nil {
			return current
		}
		result.Sample.FallbackOnly = false
	}
	return result
}

// 到期展示和实际封存共用同一判断，后续再按历史样本门槛筛选。
func hasQuotaWindowHistory(rec *quotaledger.QuotaCapacityWindowRecord) bool {
	return rec != nil && !rec.IsSpecialSubBucket && (rec.ReqCount > 0 || rec.LocalBackfill != nil)
}

// 上游重置后第一次刷新可能晚于截止时间。在报告快照里先按历史样本展示，实际封存仍由采集器负责。
func historyForReport(ledger quotaledger.QuotaCapacityLedgerFile, accounts map[string]accountTierSnapshot, nowMS int64) []quotaledger.QuotaCapacityWindowRecord {
	history := ledger.SealedWindows
	for _, rec := range ledger.ActiveWindows {
		if !hasQuotaWindowHistory(rec) || rec.ResetEpochSec <= 0 || rec.ResetEpochSec > nowMS/1000 {
			continue
		}
		track := findPrimaryTrack(accounts[rec.AccountID].Snapshot, rec.Family, rec.Window)
		if track != nil && track.ResetEpochSec > nowMS/1000 && track.ResetEpochSec-rec.ResetEpochSec <= quotaResetToleranceSec(rec.Window) {
			continue
		}
		history = append(history, *rec)
	}
	return history
}

// 已结束的补算记录保留原观测时间和初估权重，不能冒充完整实测周期。
func (s *QuotaValueService) historicalBackfill(rec quotaledger.QuotaCapacityWindowRecord, email, tier string, pricing *store.PricingCatalog, nowMS int64) *evaluatedLocalSample {
	combined, ok := withLocalBackfill(rec)
	if !ok {
		return nil
	}
	result := evaluateLiveRecord(&combined, nil, email, tier, pricing, s.Identities, nowMS, quotaSampleSourceCold, false)
	if sample := result.Sample; sample != nil {
		sample.IsLive = false
		ageDays := float64(max(int64(0), nowMS-sample.ObservedAtMs)) / (24 * 60 * 60 * 1000)
		sample.Weight *= math.Exp2(-ageDays / localDecayHalfLife)
	}
	return result.Sample
}

// 上次启动和宿主直通的时间只在进程内可见，随采集起点一起记录，重启后也不跨越已知中断。
func (s *QuotaValueService) backfillMinTS(endMS int64) int64 {
	var lower int64
	if s.processStartedAtMS < endMS {
		lower = s.processStartedAtMS
	}
	if direct := s.Proxy.LastHostDirectPassthroughMS(); direct <= endMS {
		lower = max(lower, direct)
	}
	return lower
}

// 首个有效快照到达时即尝试保存历史，用户不必先打开套餐估算页面。
func (s *QuotaValueService) captureInitialBackfill(ctx context.Context, rec *quotaledger.QuotaCapacityWindowRecord,
	acc model.AccountInfo, snap *model.AccountQuotaSnapshot, track quotaTrackSnapshot, fallbackEmail string, pricing *store.PricingCatalog, interrupted bool,
) {
	if rec.StandbyFull || rec.IsSpecialSubBucket || rec.HasCleanOrigin || track.ResetEpochSec <= rec.LastObservedTS/1000 {
		return
	}
	if interrupted {
		rec.BackfillMinTS = rec.LastObservedTS
		return
	}
	rec.BackfillMinTS = s.backfillMinTS(rec.LastObservedTS)
	info := accountTierSnapshot{Account: acc, Snapshot: snap, PlanTier: rec.CapturedPlanTier}
	result := s.projectColdBackfillLive(ctx, info, track, fallbackEmail, pricing, s.now().UnixMilli(), rec, liveWindowEvaluation{})
	rec.LocalBackfill = result.Backfill
}

// 仅确认缺失日志或中断的脏原因会阻断同周期回查；单纯重启空档允许本机低置信只读初估。
func hasDisqualifyingLiveDirtyReason(reasons []string) bool {
	for _, r := range reasons {
		switch r {
		case dirtyReasonExternalConsumption, dirtyReasonIncompleteUsage, dirtyReasonHostPassthrough,
			dirtyReasonPersistenceDisabled, dirtyReasonBankedResetInterrupt,
			dirtyReasonSharedQuotaPool:
			return true
		}
	}
	return false
}

func shouldSkipLiveBackfill(rec *quotaledger.QuotaCapacityWindowRecord, current liveWindowEvaluation) bool {
	if hasDisqualifyingLiveDirtyReason(rec.DirtyReasons) {
		return true
	}
	if rec.DirtyDeltaFraction > 0 && len(rec.DirtyReasons) == 0 {
		return true // 兼容无原因字段的历史脏记录，保守排除。
	}
	if rec.HasCleanOrigin && rec.DirtyDeltaFraction == 0 && len(rec.DirtyReasons) == 0 && rec.ReqCount > 0 {
		return true
	}
	if current.Sample != nil && rec.CleanDeltaFraction >= liveWindowMinDeltaFraction {
		return true
	}
	return false
}

func canPersistLiveBackfill(rec *quotaledger.QuotaCapacityWindowRecord, matched []resolvedSegmentLog, baselineMS, endMS, minTS int64) bool {
	if baselineMS <= 0 || baselineMS < minTS {
		return false
	}
	if rec == nil {
		return true
	}
	if rec.StandbyFull || rec.DirtyDeltaFraction > 0 || len(rec.DirtyReasons) > 0 ||
		rec.LastCleanTS <= 0 || rec.LastCleanTS != endMS || baselineMS < rec.BackfillMinTS {
		return false
	}
	return rec.ReqCount == 0 || strictlyBeforeCounted(rec, matched)
}

// 首次写入脏段（如重启或外部扣减）前，先以脏段发生前的干净游标抢救此前同周期历史补算段。
func (s *QuotaValueService) rescueBackfillBeforeDirty(ctx context.Context, rec *quotaledger.QuotaCapacityWindowRecord,
	snap *model.AccountQuotaSnapshot, track quotaTrackSnapshot, fallbackEmail string, pricing *store.PricingCatalog, persistenceEnabled bool,
) {
	if !persistenceEnabled || rec.LocalBackfill != nil || rec.DirtyDeltaFraction > 0 || len(rec.DirtyReasons) > 0 ||
		rec.StandbyFull || rec.HasCleanOrigin || rec.IsSpecialSubBucket || rec.LastCleanTS <= 0 || rec.LastCleanFraction >= 0.9999 {
		return
	}
	if snap == nil {
		return
	}
	snapCopy := *snap
	snapCopy.FetchedAt = rec.LastCleanTS
	trackCopy := track
	trackCopy.RemainingFraction = rec.LastCleanFraction
	info := accountTierSnapshot{
		Account:  model.AccountInfo{ID: rec.AccountID},
		Snapshot: &snapCopy,
		PlanTier: rec.CapturedPlanTier,
	}
	result := s.projectColdBackfillLive(ctx, info, trackCopy, fallbackEmail, pricing, s.now().UnixMilli(), rec, liveWindowEvaluation{})
	if result.Backfill != nil {
		rec.LocalBackfill = result.Backfill
	}
}
