package reports

import (
	"math"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/relay"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

const (
	poolBurnLookbackMS     = int64(6 * time.Hour / time.Millisecond)
	poolBurnMinSpanMS      = int64(10 * time.Minute / time.Millisecond)
	poolBurnMinRateUSDHour = 0.01
	poolMaxFiveHourETASec  = int64(7 * 24 * 3600)
	poolMaxWeeklyETASec    = int64(30 * 24 * 3600)
)

func (s *QuotaValueService) populatePoolForecasts(
	families []model.QuotaValueFamilyReport,
	accounts []model.AccountInfo,
	accIndex map[string]accountTierSnapshot,
	ledger quotaledger.QuotaCapacityLedgerFile,
	nowMS int64,
) {
	excluded := s.excludedPoolAccountSet()
	for i := range families {
		families[i].PoolForecast = computeFamilyPoolForecast(&families[i], accounts, accIndex, excluded, ledger, nowMS)
	}
}

func (s *QuotaValueService) excludedPoolAccountSet() map[string]bool {
	out := make(map[string]bool)
	if s == nil || s.Config == nil {
		return out
	}
	cfg := s.Config.ReadOnlySnapshot()
	if cfg == nil {
		return out
	}
	for _, raw := range cfg.AccountPoolRelayConfig.ExcludedAccountIDs {
		if key := strings.ToLower(strings.TrimSpace(raw)); key != "" {
			out[key] = true
		}
	}
	return out
}

func computeFamilyPoolForecast(
	familyReport *model.QuotaValueFamilyReport,
	accounts []model.AccountInfo,
	accIndex map[string]accountTierSnapshot,
	excluded map[string]bool,
	ledger quotaledger.QuotaCapacityLedgerFile,
	nowMS int64,
) *model.QuotaPoolForecast {
	if familyReport == nil {
		return nil
	}
	fiveBench, weekBench := indexTierWindowBenchmarks(familyReport.Tiers)
	poolIDs := make(map[string]bool)
	var remFive, remWeek float64
	var hasFive, hasWeek bool
	covered := 0

	for _, acc := range accounts {
		info := accIndex[acc.ID]
		if !isPoolMemberForForecast(acc, info.Snapshot, excluded) {
			continue
		}
		fiveFrac, hasFiveTrack, weekFrac, hasWeekTrack := familyRemainingFractions(info.Snapshot, familyReport.Family)
		if !hasFiveTrack && !hasWeekTrack {
			continue
		}
		poolIDs[acc.ID] = true
		// 周额度见底时 5h 实际无法继续消费，避免高估池内可用算力。
		if hasWeekTrack && weekFrac <= 0 {
			fiveFrac = 0
		}
		accCovered := false
		if hasFiveTrack {
			if usd, ok := fiveBench[info.PlanTier]; ok && usd > 0 {
				remFive += fiveFrac * usd
				hasFive = true
				accCovered = true
			}
		}
		if hasWeekTrack {
			if usd, ok := weekBench[info.PlanTier]; ok && usd > 0 {
				remWeek += weekFrac * usd
				hasWeek = true
				accCovered = true
			}
		}
		if accCovered {
			covered++
		}
	}
	if !hasFive && !hasWeek {
		return nil
	}
	forecast := &model.QuotaPoolForecast{
		CoveredAccounts:   covered,
		TotalPoolAccounts: len(poolIDs),
	}
	if hasFive {
		v := roundMoney2(remFive)
		forecast.RemainingFiveHourUSD = &v
	}
	if hasWeek {
		v := roundMoney2(remWeek)
		forecast.RemainingWeeklyUSD = &v
	}
	if rate, ok := computePoolBurnRateUSDPerHour(familyReport.Family, poolIDs, ledger, nowMS); ok {
		r := roundMoney2(rate)
		forecast.BurnRateUSDPerHour = &r
		if hasFive && remFive > 0 {
			if eta := int64(math.Round((remFive / rate) * 3600)); eta > 0 && eta <= poolMaxFiveHourETASec {
				forecast.FiveHourETASeconds = &eta
			}
		}
		if hasWeek && remWeek > 0 {
			if eta := int64(math.Round((remWeek / rate) * 3600)); eta > 0 && eta <= poolMaxWeeklyETASec {
				forecast.WeeklyETASeconds = &eta
			}
		}
	}
	return forecast
}

func isPoolMemberForForecast(acc model.AccountInfo, snap *model.AccountQuotaSnapshot, excluded map[string]bool) bool {
	if excluded[strings.ToLower(strings.TrimSpace(acc.ID))] ||
		excluded[strings.ToLower(strings.TrimSpace(acc.Profile.Email))] {
		return false
	}
	if !acc.HasRefreshToken && strings.TrimSpace(acc.Tokens.RefreshToken) != "" {
		acc.HasRefreshToken = true
	}
	if !acc.HasUsableCredential && (acc.HasRefreshToken || strings.TrimSpace(acc.Tokens.AccessToken) != "") {
		acc.HasUsableCredential = true
	}
	return relay.EligibleMember(acc, snap)
}

func indexTierWindowBenchmarks(tiers []model.QuotaTierValueEstimate) (five, week map[string]float64) {
	five = make(map[string]float64, len(tiers))
	week = make(map[string]float64, len(tiers))
	for _, t := range tiers {
		if usd, ok := resolveBenchmarkFullUSD(t.FiveHour); ok {
			five[t.TierKey] = usd
		}
		if usd, ok := resolveBenchmarkFullUSD(t.Weekly); ok {
			week[t.TierKey] = usd
		}
	}
	return five, week
}

func resolveBenchmarkFullUSD(dual model.QuotaWindowDualEstimate) (float64, bool) {
	if dual.Local != nil && dual.Local.EstimatedCostUSD > 0 && !math.IsNaN(dual.Local.EstimatedCostUSD) && !math.IsInf(dual.Local.EstimatedCostUSD, 0) {
		return dual.Local.EstimatedCostUSD, true
	}
	if dual.Community != nil && dual.Community.CostUSDP50 != nil && *dual.Community.CostUSDP50 > 0 {
		return *dual.Community.CostUSDP50, true
	}
	return 0, false
}

func familyRemainingFractions(snap *model.AccountQuotaSnapshot, family string) (five float64, hasFive bool, week float64, hasWeek bool) {
	for _, tr := range extractQuotaTracks(snap) {
		if tr.Family != family || tr.IsSpecialSubBucket {
			continue
		}
		switch tr.Window {
		case model.QuotaWindowFiveHour:
			if !hasFive || tr.RemainingFraction < five {
				five, hasFive = tr.RemainingFraction, true
			}
		case model.QuotaWindowWeekly:
			if !hasWeek || tr.RemainingFraction < week {
				week, hasWeek = tr.RemainingFraction, true
			}
		}
	}
	return five, hasFive, week, hasWeek
}

func computePoolBurnRateUSDPerHour(
	family string,
	poolIDs map[string]bool,
	ledger quotaledger.QuotaCapacityLedgerFile,
	nowMS int64,
) (float64, bool) {
	if len(poolIDs) == 0 || nowMS <= 0 {
		return 0, false
	}
	cutoffMS := nowMS - poolBurnLookbackMS
	type windowSample struct {
		startMS int64
		endMS   int64
		costUSD float64
		isFive  bool
	}
	byAccount := make(map[string]windowSample)
	consider := func(rec quotaledger.QuotaCapacityWindowRecord) {
		if rec.Family != family || rec.IsSpecialSubBucket || !poolIDs[rec.AccountID] {
			return
		}
		if rec.PricedCostUSD <= 0 || rec.WindowStartTS <= 0 {
			return
		}
		endMS := rec.LastObservedTS
		if rec.LastCleanTS > endMS {
			endMS = rec.LastCleanTS
		}
		if endMS < cutoffMS || endMS <= rec.WindowStartTS {
			return
		}
		startMS := max(rec.WindowStartTS, cutoffMS)
		if endMS-startMS < poolBurnMinSpanMS {
			return
		}
		isFive := rec.Window == model.QuotaWindowFiveHour
		if prev, exists := byAccount[rec.AccountID]; exists && prev.isFive && !isFive {
			return
		}
		byAccount[rec.AccountID] = windowSample{
			startMS: startMS,
			endMS:   endMS,
			costUSD: rec.PricedCostUSD,
			isFive:  isFive,
		}
	}
	for _, rec := range ledger.ActiveWindows {
		if rec != nil {
			consider(*rec)
		}
	}
	for _, rec := range ledger.SealedWindows {
		consider(rec)
	}
	if len(byAccount) == 0 {
		return 0, false
	}
	var totalCost float64
	var minStart, maxEnd int64
	for _, sample := range byAccount {
		totalCost += sample.costUSD
		if minStart == 0 || sample.startMS < minStart {
			minStart = sample.startMS
		}
		if sample.endMS > maxEnd {
			maxEnd = sample.endMS
		}
	}
	spanMS := maxEnd - minStart
	if spanMS < poolBurnMinSpanMS || totalCost <= 0 {
		return 0, false
	}
	hours := float64(spanMS) / float64(time.Hour/time.Millisecond)
	rate := totalCost / hours
	if rate < poolBurnMinRateUSDHour || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return 0, false
	}
	return rate, true
}

func roundMoney2(v float64) float64 {
	return math.Round(v*100) / 100
}
