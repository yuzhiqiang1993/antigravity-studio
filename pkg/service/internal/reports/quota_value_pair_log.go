package reports

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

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

	sharedAccounts := detectSharedPoolAccountsFromIndex(accounts)
	var clusters []pairedQuotaCluster
	for gk, pts := range groups {
		isShared := sharedAccounts[accountFamilyKey(gk.account, gk.family)]
		for _, cl := range extractLogPairWindowClusters(gk, pts, isShared) {
			clusters = mergeSharedPoolPairCluster(clusters, cl)
		}
	}
	assignWeeklyRatioClusters(families, clusters, true)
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

// extractLogPairWindowClusters 按同一 (5h, 周) 窗口首尾净差提取周期样本，避免中间预扣微回升导致重复累加。
func extractLogPairWindowClusters(gk logPairGroupKey, pts []logPairPoint, isShared bool) []pairedQuotaCluster {
	if len(pts) < 2 {
		return nil
	}
	slices.SortFunc(pts, func(a, b logPairPoint) int { return cmp.Compare(a.snapMS, b.snapMS) })
	var out []pairedQuotaCluster
	start, end := pts[0], pts[0]
	hasValidEnd := false
	flush := func() {
		if !hasValidEnd {
			return
		}
		dh := quotaDelta(start.h, end.h)
		dw := quotaDelta(start.w, end.w)
		if dh > 0 && dw > 0 {
			out = append(out, pairedQuotaCluster{
				family: gk.family, tier: gk.tier,
				fiveReset: end.hReset, weekReset: end.wReset,
				sharedPool: isShared, accountID: gk.account,
				five: dh, week: dw,
				precise: isHighPrecisionFraction(start.w) || isHighPrecisionFraction(end.w),
			})
		}
		hasValidEnd = false
	}
	for _, pt := range pts[1:] {
		if pt.snapMS == end.snapMS {
			continue
		}
		if sameQuotaFiveHour(start.hReset, pt.hReset, start.snapMS, pt.snapMS, start.h) &&
			sameQuotaWeek(start.wReset, pt.wReset, start.snapMS, pt.snapMS, start.w) {
			dh := quotaDelta(start.h, pt.h)
			dw := quotaDelta(start.w, pt.w)
			if dh > 0 && dw > 0 {
				end = pt
				hasValidEnd = true
			} else if dh <= 0 || dw < 0 {
				start, end = pt, pt
				hasValidEnd = false
			}
			continue
		}
		flush()
		start, end = pt, pt
	}
	flush()
	return out
}
