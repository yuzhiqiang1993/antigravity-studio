package usage

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// The caller holds queryMu; date filtering deliberately remains after reconciliation.
func (r *UsageRepository) aggregateUsageStatsLocked(work usageWork, start, end int64, loc *time.Location, kind string, filters *model.UsageFilter, pricing *store.PricingCatalog) (*model.UsageStats, error) {
	defer r.touchUsageRawLocked()
	host, _, _ := r.loadDiskCacheEntries()
	r.mu.RLock()
	cacheErr := r.cacheLoadErr
	r.mu.RUnlock()
	if cacheErr != nil {
		return nil, cacheErr
	}
	activity, err := r.loadActivityEntries(work, start, end, host)
	if err != nil {
		return nil, err
	}
	filteredHost, err := work.filterUsageHostEntries(host, activity, start, end)
	if err != nil {
		return nil, err
	}
	entries, excluded, err := work.reconcileUsageEntries(filteredHost, activity)
	if err != nil {
		return nil, err
	}
	return r.aggregateUsageEntries(work, entries, excluded, start, end, loc, kind, newUsageFilterMatcher(filters), pricing, r.GetExchangeRate())
}

func emptyUsageStats(rate float64, revision string) *model.UsageStats {
	return &model.UsageStats{CnyRate: rate, PricingRevision: revision,
		DailyBuckets: []model.DailyUsageBucket{}, ModelBuckets: []model.UsageModelBucket{},
		SourceBuckets: []model.UsageSourceBucket{}, SessionBuckets: []model.UsageSessionBucket{},
		ProjectBuckets: []model.UsageProjectBucket{}, AvailableModels: []model.UsageModelFilterOption{}}
}

type cachedPricingLookup struct {
	rate         store.ModelPricingRate
	key          string
	overrideKey  string
	fromOverride bool
	ok           bool
}

// zeroTokenPlaceholder 判定未解析占位符或未知模型且无 Token 消耗的脏记录。
func zeroTokenPlaceholder(modelID string, totalTokens int64) bool {
	if totalTokens > 0 {
		return false
	}
	clean := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(modelID)), "MODELS/")
	return strings.HasPrefix(clean, "MODEL_PLACEHOLDER_") || clean == "" || clean == "UNKNOWN"
}

func (r *UsageRepository) resolvedEntryPricingKeys(entry ParsedEntry) []string {
	if len(entry.PricingKeys) > 0 {
		return entry.PricingKeys
	}
	officialKeys := r.identities.ResolveModelIdentity(entry.ModelID).OfficialKeys
	if entry.RawModelID == "" {
		return officialKeys
	}
	keys := make([]string, 0, 1+len(officialKeys))
	keys = append(keys, entry.RawModelID)
	for _, k := range officialKeys {
		if k != entry.RawModelID {
			keys = append(keys, k)
		}
	}
	return keys
}

func entryOverrideKeys(entry ParsedEntry) []string {
	targetKey := entry.PricingTargetKey
	if targetKey == "" {
		targetKey = entry.ModelID
	}
	if entry.PricingResponseKey != "" && entry.PricingResponseKey != targetKey {
		return []string{entry.PricingResponseKey, targetKey}
	}
	if targetKey == "" {
		return nil
	}
	return []string{targetKey}
}

// estimateUsageCost 按条目自带的定价键或模型标识查找单价；身份不确定时仅应用用户显式计费覆盖，不自动猜测目录价。
func (r *UsageRepository) estimateUsageCost(entry ParsedEntry, lookupPriceKeys, lookupOverrideKeys func([]string) cachedPricingLookup) store.PricingEstimate {
	var res cachedPricingLookup
	if entry.IdentityUncertain {
		res = lookupOverrideKeys(entryOverrideKeys(entry))
	} else {
		res = lookupPriceKeys(r.resolvedEntryPricingKeys(entry))
	}
	if !res.ok {
		return store.PricingEstimate{}
	}
	est := store.EstimateCostWithRate(res.rate, res.key, true, entry.Input, entry.Output, entry.CacheRead, entry.CacheWrite, entry.Reasoning)
	est.FromOverride = res.fromOverride
	est.OverrideKey = res.overrideKey
	return est
}

func compareUsageTokensDescID(aTokens int64, aID string, bTokens int64, bID string) int {
	if c := cmp.Compare(bTokens, aTokens); c != 0 {
		return c
	}
	return cmp.Compare(aID, bID)
}

func memoizePricingLookup(resolve func([]string) cachedPricingLookup) func([]string) cachedPricingLookup {
	cache := map[string]cachedPricingLookup{}
	return func(keys []string) cachedPricingLookup {
		if len(keys) == 0 {
			return cachedPricingLookup{}
		}
		sig := strings.Join(keys, "\x00")
		if res, exists := cache[sig]; exists {
			return res
		}
		res := resolve(keys)
		cache[sig] = res
		return res
	}
}

func usagePriceLookup(pricing *store.PricingCatalog) func([]string) cachedPricingLookup {
	return memoizePricingLookup(func(keys []string) cachedPricingLookup {
		rate, matchedKey, overrideKey, fromOverride, ok := pricing.LookupRateWithKeys(keys)
		return cachedPricingLookup{rate: rate, key: matchedKey, overrideKey: overrideKey, fromOverride: fromOverride, ok: ok}
	})
}

func usageOverrideLookup(pricing *store.PricingCatalog) func([]string) cachedPricingLookup {
	return memoizePricingLookup(func(keys []string) cachedPricingLookup {
		rate, matchedKey, overrideKey, ok := pricing.LookupOverrideWithKeys(keys)
		return cachedPricingLookup{rate: rate, key: matchedKey, overrideKey: overrideKey, fromOverride: ok, ok: ok}
	})
}

func (r *UsageRepository) aggregateUsageEntries(work usageWork, entries, excluded []ParsedEntry, start, end int64, loc *time.Location, kind string, matcher *usageFilterMatcher, pricing *store.PricingCatalog, cnyRate float64) (*model.UsageStats, error) {
	stats := emptyUsageStats(cnyRate, pricing.Revision())
	models := map[string]*model.UsageModelBucket{}
	sources := map[string]*model.UsageSourceBucket{}
	candidates := map[string]*model.UsageModelFilterOption{}
	days := map[usageTimeBucketKey]*model.DailyUsageBucket{}
	sessions := map[usageConvKey]*usageSessionAgg{}
	var reportedCacheRead int64
	lookupPriceKeys := usagePriceLookup(pricing)
	lookupOverrideKeys := usageOverrideLookup(pricing)
	calendar := newUsageCalendar(kind, start, loc)
	inRange := func(entry ParsedEntry) bool {
		return entry.EpochMillis >= start && entry.EpochMillis <= end && matcher.matchSource(entry.AppSource)
	}
	for i, entry := range excluded {
		if err := work.checkpoint(i, usageAggregationBatch); err != nil {
			return nil, err
		}
		if inRange(entry) && matcher.matchModel(entry.ModelID+entry.ServiceTierSuffix) {
			stats.ExcludedCalls++
			stats.ExcludedTokens += entry.TotalTokens
		}
	}
	for i, entry := range entries {
		if err := work.checkpoint(i, usageAggregationBatch); err != nil {
			return nil, err
		}
		if !inRange(entry) {
			continue
		}
		if entry.ModelID == "" {
			info := r.identities.ResolveModelIdentity(entry.RawModelID)
			entry.ModelID, entry.DisplayName = info.CanonicalID, info.DisplayName
		}
		// 屏蔽未解析占位符/未知模型且没有任何 Token 消耗的脏数据（通常为流读取中断 unexpected EOF 或异常占位）
		if zeroTokenPlaceholder(entry.ModelID, entry.TotalTokens) {
			continue
		}
		// 与宿主按真实模型和响应去重后，才按服务档拆分统计与自定义计价。
		if entry.ServiceTierSuffix != "" {
			entry.ModelID += entry.ServiceTierSuffix
			entry.DisplayName += " Fast"
			if entry.ServiceTierSuffix == model.BYOKUnconfirmedFastSuffix {
				entry.DisplayName += " (?)"
			}
		}
		candidate := candidates[entry.ModelID]
		if candidate == nil {
			candidate = &model.UsageModelFilterOption{ID: entry.ModelID, DisplayName: entry.DisplayName}
			candidates[entry.ModelID] = candidate
		}
		candidate.CallCount++
		candidate.TotalTokens += entry.TotalTokens
		if !matcher.matchModel(entry.ModelID) {
			continue
		}
		estimate := r.estimateUsageCost(entry, lookupPriceKeys, lookupOverrideKeys)
		uncertain := entry.IdentityUncertain || entry.UsageIncomplete || entry.TimeEstimated
		costUncertain := (entry.IdentityUncertain && !estimate.FromOverride) || entry.UsageIncomplete || entry.TimeEstimated
		unpriced := !estimate.Complete || entry.Unattributed > 0
		addUsageTotals(stats, entry, estimate, uncertain, costUncertain, unpriced)
		addUsageCacheCoverage(stats, &reportedCacheRead, entry)
		if key, ok := entry.convKey(); ok {
			addUsageSession(sessions, key, entry, estimate, costUncertain, unpriced)
		}
		addUsageModel(models, entry, estimate, uncertain, costUncertain, unpriced)
		addUsageSource(sources, entry, estimate)
		addUsageTime(days, calendar.key(time.UnixMilli(entry.EpochMillis).In(loc)), entry, estimate)
	}
	stats.TotalConversations = int64(len(sessions))
	stats.SessionBuckets = finalizeUsageSessions(sessions)
	stats.CostLowerBound = stats.CostLowerBound || stats.ExcludedCalls > 0
	finalizeUsageCacheCoverage(stats, reportedCacheRead)
	finalizeUsageDimensions(stats, models, sources, candidates)
	calendar.appendBuckets(stats, days, start, end, loc, kind)
	return stats, work.ctx.Err()
}

func finalizeUsageDimensions(
	stats *model.UsageStats,
	models map[string]*model.UsageModelBucket,
	sources map[string]*model.UsageSourceBucket,
	candidates map[string]*model.UsageModelFilterOption,
) {
	for _, mb := range models {
		if mb.TotalTokens <= 0 {
			continue
		}
		mb.PricingStatus = "complete"
		if !mb.PricingMatched {
			mb.PricingStatus = "unpriced"
		} else if mb.CostLowerBound {
			mb.PricingStatus = "partial"
		}
		stats.ModelBuckets = append(stats.ModelBuckets, *mb)
	}
	for _, sb := range sources {
		stats.SourceBuckets = append(stats.SourceBuckets, *sb)
	}
	for _, option := range candidates {
		if zeroTokenPlaceholder(option.ID, option.TotalTokens) {
			continue
		}
		stats.AvailableModels = append(stats.AvailableModels, *option)
	}
	slices.SortFunc(stats.ModelBuckets, func(a, b model.UsageModelBucket) int {
		return compareUsageTokensDescID(a.TotalTokens, a.ID, b.TotalTokens, b.ID)
	})
	slices.SortFunc(stats.SourceBuckets, func(a, b model.UsageSourceBucket) int {
		return compareUsageTokensDescID(a.TotalTokens, a.ID, b.TotalTokens, b.ID)
	})
	slices.SortFunc(stats.SessionBuckets, func(a, b model.UsageSessionBucket) int {
		return compareUsageTokensDescID(a.TotalTokens, a.ID, b.TotalTokens, b.ID)
	})
	slices.SortFunc(stats.AvailableModels, func(a, b model.UsageModelFilterOption) int {
		return compareUsageTokensDescID(a.TotalTokens, a.ID, b.TotalTokens, b.ID)
	})
}

type usageFilterMatcher struct {
	allowAllSources bool
	sources         map[string]bool
	allowAllModels  bool
	models          map[string]bool
}

func newUsageFilterMatcher(filters *model.UsageFilter) *usageFilterMatcher {
	m := &usageFilterMatcher{
		allowAllSources: true,
		sources:         map[string]bool{},
		allowAllModels:  true,
		models:          map[string]bool{},
	}
	if filters == nil {
		return m
	}
	allSources := false
	for _, raw := range filters.Sources {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if strings.EqualFold(raw, "all") {
			allSources = true
			continue
		}
		m.sources[normalizeSource(raw)] = true
	}
	m.allowAllSources = allSources || len(m.sources) == 0

	allModels := false
	addModel := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		if strings.EqualFold(raw, "all") {
			allModels = true
			return
		}
		m.models[usageModelFilterKey(raw)] = true
	}
	addModel(filters.Model)
	for _, raw := range filters.Models {
		addModel(raw)
	}
	m.allowAllModels = allModels || len(m.models) == 0
	return m
}
func (m *usageFilterMatcher) matchSource(source string) bool {
	return m == nil || m.allowAllSources || m.sources[normalizeSource(source)]
}
func (m *usageFilterMatcher) matchModel(id string) bool {
	return m == nil || m.allowAllModels || m.models[usageModelFilterKey(id)]
}

func normalizeSource(source string) string {
	switch source {
	case "standalone", "ide", "cli", "vscode":
		return source
	case "":
		return "ide"
	}
	source = strings.ToLower(strings.TrimSpace(source))
	switch source {
	case "app", "antigravity app", "antigravity 2.0":
		return "standalone"
	case "", "antigravity ide":
		return "ide"
	case "antigravity cli":
		return "cli"
	case "vs code":
		return "vscode"
	default:
		return source
	}
}
func usageSourceDisplayName(source string) (string, bool) {
	switch normalizeSource(source) {
	case "standalone":
		return model.HostDisplayName(model.HostTypeApp), true
	case "ide":
		return model.HostDisplayName(model.HostTypeIDE), true
	case "cli":
		return model.HostDisplayName(model.HostTypeCLI), true
	case "vscode":
		return model.HostDisplayName(model.HostTypeVSCode), true
	default:
		return source, false
	}
}
