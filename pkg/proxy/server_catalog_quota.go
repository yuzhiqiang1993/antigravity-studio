package proxy

import (
	"math"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
)

// projectCatalogQuotaForRelay 在开启账号池调度时，使用账号池实时配额快照覆写下发给宿主的官方模型 quotaInfo。
//
// 避免官方目录缓存中冻结的旧耗尽 quotaInfo、单号耗尽但池内有可用号、或已过重置时刻的旧缓存
// 直接在宿主客户端发送前锁死输入框，同时不触碰 probe 原始缓存、不增加额外上游请求。
func (s *Server) projectCatalogQuotaForRelay(body string, cfg *model.AppConfig) string {
	if s == nil || s.accountStore == nil || cfg == nil || !cfg.AccountPoolRelayConfig.Enabled {
		return body
	}
	if strings.TrimSpace(body) == "" || !strings.Contains(body, `"quotaInfo"`) {
		return body
	}

	accounts := s.accountStore.AccountsSnapshotReadOnly()
	quotas := s.accountStore.QuotasSnapshotReadOnly()
	nowSec := time.Now().Unix()

	excludedAccounts := make(map[string]bool, len(cfg.AccountPoolRelayConfig.ExcludedAccountIDs))
	for _, id := range cfg.AccountPoolRelayConfig.ExcludedAccountIDs {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			excludedAccounts[trimmed] = true
		}
	}
	customModels := make(map[string]bool)
	for _, id := range catalog.ExcludedCustomModelIDs(cfg) {
		if norm := model.NormalizeModelID(id); norm != "" {
			customModels[norm] = true
		}
	}

	projected, err := catalog.ApplyCatalogQuotaOverrides(body, func(catalogID, runtimeID string, existing map[string]any) (catalog.CatalogQuotaInfoOverride, bool) {
		if customModels[model.NormalizeModelID(catalogID)] {
			return catalog.CatalogQuotaInfoOverride{}, false
		}
		return resolveRelayModelQuotaOverride(accounts, quotas, excludedAccounts, catalogID, runtimeID, existing, nowSec)
	})
	if err != nil || projected == "" {
		return body
	}
	return projected
}

func resolveRelayModelQuotaOverride(
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	excludedAccounts map[string]bool,
	catalogID string,
	runtimeID string,
	existing map[string]any,
	nowSec int64,
) (catalog.CatalogQuotaInfoOverride, bool) {
	lookupID := strings.TrimSpace(catalogID)
	if lookupID == "" {
		lookupID = strings.TrimSpace(runtimeID)
	}
	family := pool.ResolveModelFamily(lookupID)

	var (
		hasAvailable          bool
		bestFrac              float64
		bestResetISO          string
		bestResetEpoch        int64
		hasUnknownAccount     bool
		hasExpiredExhausted   bool
		confirmedExhausted    int
		earliestExhaustedSec  int64
		earliestExhaustedISO  string
	)

	for _, acc := range accounts {
		if excludedAccounts[acc.ID] {
			continue
		}
		snap, hasSnap := quotas[acc.ID]
		if !hasSnap {
			if pool.CanServeModelFamily(acc, nil, family) {
				hasUnknownAccount = true
			}
			continue
		}
		if !accountSupportsCatalogEntry(acc, &snap, catalogID, runtimeID, quotas) {
			continue
		}
		eval := evaluateAccountCatalogQuota(&snap, catalogID, runtimeID, family, quotas, nowSec)
		switch {
		case !eval.known:
			hasUnknownAccount = true
		case eval.available && eval.fraction > 0:
			if !hasAvailable || eval.fraction > bestFrac+1e-9 ||
				(math.Abs(eval.fraction-bestFrac) <= 1e-9 && eval.resetEpoch > bestResetEpoch) {
				hasAvailable = true
				bestFrac = eval.fraction
				bestResetISO = eval.resetISO
				bestResetEpoch = eval.resetEpoch
			}
		case eval.expiredExhausted:
			hasExpiredExhausted = true
		default:
			confirmedExhausted++
			if eval.resetEpoch > nowSec && (earliestExhaustedSec == 0 || eval.resetEpoch < earliestExhaustedSec) {
				earliestExhaustedSec = eval.resetEpoch
				earliestExhaustedISO = eval.resetISO
			}
		}
	}

	if hasAvailable && bestFrac > 0 {
		return catalog.CatalogQuotaInfoOverride{
			RemainingFraction: bestFrac,
			ResetTimeISO:      bestResetISO,
		}, true
	}
	if confirmedExhausted > 0 && !hasUnknownAccount && !hasExpiredExhausted {
		return catalog.CatalogQuotaInfoOverride{
			RemainingFraction: 0,
			ResetTimeISO:      earliestExhaustedISO,
		}, true
	}

	existingFrac, existingResetISO, existingResetEpoch := inspectRawCatalogQuotaInfo(existing)
	if hasExpiredExhausted || hasUnknownAccount {
		if existingFrac <= 0 {
			return catalog.CatalogQuotaInfoOverride{RemainingFraction: 1}, true
		}
		if existingResetEpoch > 0 && existingResetEpoch <= nowSec {
			return catalog.CatalogQuotaInfoOverride{RemainingFraction: existingFrac}, true
		}
		return catalog.CatalogQuotaInfoOverride{}, false
	}
	if existingFrac <= 0 && existingResetEpoch > 0 && existingResetEpoch <= nowSec && existingResetISO != "" {
		return catalog.CatalogQuotaInfoOverride{RemainingFraction: 1}, true
	}
	return catalog.CatalogQuotaInfoOverride{}, false
}

func accountSupportsCatalogEntry(
	acc model.AccountInfo,
	snap *model.AccountQuotaSnapshot,
	catalogID string,
	runtimeID string,
	quotas map[string]model.AccountQuotaSnapshot,
) bool {
	if catalogID != "" && pool.AccountSupportsModel(acc, snap, catalogID, quotas) {
		return true
	}
	if runtimeID != "" && runtimeID != catalogID && pool.AccountSupportsModel(acc, snap, runtimeID, quotas) {
		return true
	}
	return false
}

type accountCatalogQuotaEval struct {
	known            bool
	available        bool
	fraction         float64
	resetISO         string
	resetEpoch       int64
	expiredExhausted bool
}

func evaluateAccountCatalogQuota(
	snap *model.AccountQuotaSnapshot,
	catalogID string,
	runtimeID string,
	family string,
	poolQuotas map[string]model.AccountQuotaSnapshot,
	nowSec int64,
) accountCatalogQuotaEval {
	buckets := collectAccountEffectiveBuckets(snap, catalogID, runtimeID, family, poolQuotas)
	if len(buckets) == 0 {
		return accountCatalogQuotaEval{}
	}

	var (
		hasConfirmedExhausted bool
		latestExhaustedSec    int64
		latestExhaustedISO    string
		hasExpiredExhausted   bool
		hasPositive           bool
		minPositiveFrac       float64 = 2
		minPositiveResetISO   string
		minPositiveResetSec   int64
	)
	for _, b := range buckets {
		if b.Disabled {
			continue
		}
		resetSec, resetISO := quotaBucketResetTime(b)
		if b.IsExhausted || !isFiniteCatalogFraction(b.RemainingFraction) || b.RemainingFraction <= 0 {
			if resetSec > 0 && resetSec <= nowSec {
				hasExpiredExhausted = true
				continue
			}
			hasConfirmedExhausted = true
			if resetSec > nowSec && resetSec > latestExhaustedSec {
				latestExhaustedSec = resetSec
				latestExhaustedISO = resetISO
			}
			continue
		}
		hasPositive = true
		if b.RemainingFraction < minPositiveFrac {
			minPositiveFrac = b.RemainingFraction
			if resetSec > nowSec {
				minPositiveResetSec = resetSec
				minPositiveResetISO = resetISO
			} else {
				minPositiveResetSec = 0
				minPositiveResetISO = ""
			}
		}
	}

	if hasConfirmedExhausted {
		return accountCatalogQuotaEval{
			known:      true,
			available:  false,
			resetISO:   latestExhaustedISO,
			resetEpoch: latestExhaustedSec,
		}
	}
	if hasExpiredExhausted {
		return accountCatalogQuotaEval{
			known:            true,
			available:        false,
			expiredExhausted: true,
		}
	}
	if hasPositive {
		return accountCatalogQuotaEval{
			known:      true,
			available:  true,
			fraction:   minPositiveFrac,
			resetISO:   minPositiveResetISO,
			resetEpoch: minPositiveResetSec,
		}
	}
	return accountCatalogQuotaEval{}
}

func collectAccountEffectiveBuckets(
	snap *model.AccountQuotaSnapshot,
	catalogID string,
	runtimeID string,
	family string,
	poolQuotas map[string]model.AccountQuotaSnapshot,
) []model.ModelQuotaInfo {
	weekly, fiveHour := pool.ExtractFamilyQuotaInfo(snap, family)
	var buckets []model.ModelQuotaInfo
	if weekly != nil && !weekly.Disabled {
		buckets = append(buckets, *weekly)
	}
	if fiveHour != nil && !fiveHour.Disabled {
		buckets = append(buckets, *fiveHour)
	}
	if len(buckets) > 0 {
		return buckets
	}

	normCatalog := model.NormalizeModelID(catalogID)
	normRuntime := model.NormalizeModelID(runtimeID)
	appendKnownModelQuota := func(m model.ModelQuotaInfo) {
		if m.Disabled {
			return
		}
		if m.Window == model.QuotaWindowUnknown && !m.IsExhausted && m.RemainingFraction <= 0 &&
			m.ResetTimeEpochSeconds == nil && m.ResetTimeIso == nil {
			return
		}
		buckets = append(buckets, m)
	}
	for _, m := range snap.Models {
		mID := model.NormalizeModelID(m.ID)
		mRun := model.NormalizeModelID(m.RuntimeModelID)
		if (normCatalog != "" && (mID == normCatalog || mRun == normCatalog)) ||
			(normRuntime != "" && (mID == normRuntime || mRun == normRuntime)) {
			appendKnownModelQuota(m)
		}
	}
	if len(buckets) == 0 && normCatalog != "" {
		if equiv, ok := pool.ResolveAccountEquivalentModel(snap, normCatalog, poolQuotas); ok {
			appendKnownModelQuota(equiv)
		}
	}
	return buckets
}

func quotaBucketResetTime(q model.ModelQuotaInfo) (int64, string) {
	var sec int64
	var iso string
	if q.ResetTimeIso != nil {
		iso = strings.TrimSpace(*q.ResetTimeIso)
	}
	if q.ResetTimeEpochSeconds != nil && *q.ResetTimeEpochSeconds > 0 {
		sec = *q.ResetTimeEpochSeconds
	}
	if sec == 0 && iso != "" {
		if parsed, err := time.Parse(time.RFC3339, iso); err == nil {
			sec = parsed.Unix()
		}
	}
	if iso == "" && sec > 0 {
		iso = time.Unix(sec, 0).UTC().Format(time.RFC3339)
	}
	return sec, iso
}

func inspectRawCatalogQuotaInfo(quotaObj map[string]any) (frac float64, resetISO string, resetEpoch int64) {
	if quotaObj == nil {
		return 0, "", 0
	}
	for _, key := range []string{"remainingFraction", "remaining_fraction"} {
		if v, ok := quotaObj[key].(float64); ok && isFiniteCatalogFraction(v) {
			frac = v
			break
		}
	}
	for _, key := range []string{"resetTime", "reset_time"} {
		if v, ok := quotaObj[key].(string); ok && strings.TrimSpace(v) != "" {
			resetISO = strings.TrimSpace(v)
			if parsed, err := time.Parse(time.RFC3339, resetISO); err == nil {
				resetEpoch = parsed.Unix()
			}
			break
		}
	}
	if resetEpoch == 0 {
		for _, key := range []string{"resetTimeEpochSeconds", "resetTimeEpoch", "resetTimestamp"} {
			if v, ok := quotaObj[key].(float64); ok && v > 0 {
				resetEpoch = int64(v)
				break
			}
		}
	}
	return frac, resetISO, resetEpoch
}

func isFiniteCatalogFraction(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
