package usage

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// The caller holds queryMu; date filtering deliberately remains after reconciliation.
func (r *UsageRepository) aggregateUsageStatsLocked(start, end int64, loc *time.Location, kind string, filters *model.UsageFilter, pricing *store.PricingCatalog) (*model.UsageStats, error) {
	defer r.touchUsageRawLocked()
	host, _, _ := r.loadDiskCacheEntries()
	r.mu.RLock()
	cacheErr := r.cacheLoadErr
	r.mu.RUnlock()
	if cacheErr != nil {
		return nil, cacheErr
	}
	activity, err := r.loadActivityEntries(start, end, host)
	if err != nil {
		return nil, err
	}
	filteredHost := filterUsageHostEntries(host, activity, start, end)
	entries, excluded := reconcileUsageEntries(filteredHost, activity)
	return aggregateUsageEntries(entries, excluded, start, end, loc, kind, newUsageFilterMatcher(filters), pricing, r.GetExchangeRate()), nil
}

func emptyUsageStats(rate float64, revision string) *model.UsageStats {
	return &model.UsageStats{CnyRate: rate, PricingRevision: revision,
		DailyBuckets: []model.DailyUsageBucket{}, ModelBuckets: []model.UsageModelBucket{},
		SourceBuckets: []model.UsageSourceBucket{}, AvailableModels: []model.UsageModelFilterOption{}}
}

type usageConvKey struct {
	source, id string
}

type usageRespKey struct {
	convID, respID string
}

func makeUsageConvKey(entry ParsedEntry) (usageConvKey, bool) {
	if entry.ConversationID == "" {
		return usageConvKey{}, false
	}
	return usageConvKey{source: usageScanSource(entry.AppSource), id: entry.ConversationID}, true
}

func makeUsageRespKey(entry ParsedEntry) (usageRespKey, bool) {
	id := strongUsageResponseID(entry.ResponseID)
	if id == "" || entry.ConversationID == "" {
		return usageRespKey{}, false
	}
	return usageRespKey{
		convID: entry.ConversationID,
		respID: id,
	}, true
}

func filterUsageHostEntries(host, activity []ParsedEntry, start, end int64) []ParsedEntry {
	if len(host) <= 256 {
		return host
	}
	inRangeCount := 0
	for i := range host {
		if host[i].EpochMillis >= start && host[i].EpochMillis <= end {
			inRangeCount++
		}
	}
	if inRangeCount > len(host)/2 {
		return host
	}
	if inRangeCount == 0 && len(activity) == 0 {
		return nil
	}
	activeConvs := make(map[string]bool, inRangeCount+len(activity))
	activeRespIDs := make(map[string]bool, inRangeCount+len(activity))
	for i := range host {
		if host[i].EpochMillis >= start && host[i].EpochMillis <= end {
			if host[i].ConversationID != "" {
				activeConvs[host[i].ConversationID] = true
			}
			if id := strongUsageResponseID(host[i].ResponseID); id != "" {
				activeRespIDs[id] = true
			}
		}
	}
	for i := range activity {
		if activity[i].ConversationID != "" {
			activeConvs[activity[i].ConversationID] = true
		}
		if id := strongUsageResponseID(activity[i].ResponseID); id != "" {
			activeRespIDs[id] = true
		}
	}
	if len(activeRespIDs) > 0 {
		for i := range host {
			if host[i].ConversationID == "" {
				continue
			}
			if id := strongUsageResponseID(host[i].ResponseID); id != "" && activeRespIDs[id] {
				activeConvs[host[i].ConversationID] = true
			}
		}
	}
	filtered := make([]ParsedEntry, 0, inRangeCount+len(activeConvs)*4)
	for i := range host {
		entry := host[i]
		if entry.EpochMillis >= start && entry.EpochMillis <= end {
			filtered = append(filtered, entry)
			continue
		}
		if entry.ConversationID == "" || activeConvs[entry.ConversationID] {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

func isClonedHostResponse(a, b ParsedEntry) bool {
	if a.ConversationID == "" || b.ConversationID == "" || a.ConversationID == b.ConversationID {
		return false
	}
	idA := strongUsageResponseID(a.ResponseID)
	if idA == "" || idA != strongUsageResponseID(b.ResponseID) {
		return false
	}
	if !usageTokenCountsEqual(a, b) {
		return false
	}
	if !a.TimeEstimated && !b.TimeEstimated && a.EpochMillis != b.EpochMillis {
		return false
	}
	knownA, knownB := observedModelID(a), observedModelID(b)
	return knownA == "" || knownB == "" || knownA == knownB
}

func preferClonedHostEntry(candidate, current ParsedEntry, respID string, activityRespConvs map[usageRespKey]bool, hostConvCounts map[string]int) bool {
	candActivity := activityRespConvs[usageRespKey{convID: candidate.ConversationID, respID: respID}]
	currActivity := activityRespConvs[usageRespKey{convID: current.ConversationID, respID: respID}]
	if candActivity != currActivity {
		return candActivity
	}
	candCount := hostConvCounts[candidate.ConversationID]
	currCount := hostConvCounts[current.ConversationID]
	if candCount != currCount {
		return candCount > currCount
	}
	return candidate.ConversationID < current.ConversationID
}

func buildReconcileHints(host, activity []ParsedEntry) (map[usageRespKey]bool, map[string]int) {
	activityRespConvs := make(map[usageRespKey]bool, len(activity))
	for i := range activity {
		if key, ok := makeUsageRespKey(activity[i]); ok {
			activityRespConvs[key] = true
		}
	}
	hostConvCounts := make(map[string]int, 64)
	for i := range host {
		if host[i].ConversationID != "" {
			hostConvCounts[host[i].ConversationID]++
		}
	}
	return activityRespConvs, hostConvCounts
}

// Strong identities merge observations. Without a shared ID, the full host
// conversation is authoritative: log timestamps are request-start times, while
// host times may be response/completion times. Their min/max cannot prove that
// an unlinked log is a new call. Such logs are disclosed separately.
func reconcileUsageEntries(host, activity []ParsedEntry) ([]ParsedEntry, []ParsedEntry) {
	totalCap := len(host) + len(activity)
	entries := make([]ParsedEntry, 0, totalCap)
	var excluded []ParsedEntry
	covered := make(map[usageConvKey]bool, 64) // value indicates host observations without a strong ID
	responses := make(map[usageRespKey]int, totalCap)
	hostByResp := make(map[string][]int, len(host))
	records := make(map[string]int, totalCap)
	evidence := make([]usageMergeEvidence, 0, totalCap)
	activityRespConvs, hostConvCounts := buildReconcileHints(host, activity)
	observeAt := func(index int, entry ParsedEntry, exists, preferOnTie bool, respKey usageRespKey, hasResp bool) {
		evidence[index].observeEntry(&entries[index], entry, exists, preferOnTie)
		if hasResp {
			responses[respKey] = index
		}
		if entry.RecordID != "" {
			records[entry.RecordID] = index
		}
	}
	for _, entry := range host {
		convKey, hasConv := makeUsageConvKey(entry)
		respKey, hasResp := makeUsageRespKey(entry)
		if hasConv {
			covered[convKey] = covered[convKey] || !hasResp
		}
		index, exists, preferOnTie := 0, false, false
		if hasResp {
			index, exists = responses[respKey]
			if !exists {
				for _, candIdx := range hostByResp[respKey.respID] {
					if isClonedHostResponse(entries[candIdx], entry) {
						index, exists = candIdx, true
						preferOnTie = preferClonedHostEntry(entry, entries[candIdx], respKey.respID, activityRespConvs, hostConvCounts)
						break
					}
				}
			}
		}
		if !exists && entry.RecordID != "" {
			index, exists = records[entry.RecordID]
		}
		if !exists {
			index = len(entries)
			entries = append(entries, entry)
			evidence = append(evidence, usageMergeEvidence{})
			if hasResp {
				hostByResp[respKey.respID] = append(hostByResp[respKey.respID], index)
			}
		}
		observeAt(index, entry, exists, preferOnTie, respKey, hasResp)
	}
	for _, entry := range activity {
		convKey, hasConv := makeUsageConvKey(entry)
		respKey, hasResp := makeUsageRespKey(entry)
		addActivity := func() {
			index, exists := 0, false
			if hasResp {
				index, exists = responses[respKey]
			}
			if !exists && entry.RecordID != "" {
				index, exists = records[entry.RecordID]
			}
			if !exists {
				index = len(entries)
				entries = append(entries, entry)
				evidence = append(evidence, usageMergeEvidence{})
			}
			observeAt(index, entry, exists, entry.ServiceTierSuffix != "", respKey, hasResp)
		}
		if hasResp {
			if _, exists := responses[respKey]; exists {
				addActivity()
				continue
			}
			// Distinct strong IDs establish separate calls only if the host records
			// also have strong IDs; otherwise the same call may still be unlinked.
			weak, overlap := covered[convKey]
			if !overlap || !weak {
				addActivity()
				continue
			}
		}
		if hasConv {
			if _, exists := covered[convKey]; exists {
				excluded = append(excluded, entry)
				continue
			}
		}
		entry.UsageIncomplete = entry.UsageIncomplete || !hasConv
		addActivity()
	}
	for i, observed := range evidence {
		observed.apply(&entries[i])
	}
	return entries, excluded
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

func resolvedEntryPricingKeys(entry ParsedEntry) []string {
	if len(entry.PricingKeys) > 0 {
		return entry.PricingKeys
	}
	officialKeys := store.OfficialUsagePriceKeysReadOnly(entry.ModelID)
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
func estimateUsageCost(entry ParsedEntry, lookupPriceKeys, lookupOverrideKeys func([]string) cachedPricingLookup) store.PricingEstimate {
	var res cachedPricingLookup
	if entry.IdentityUncertain {
		res = lookupOverrideKeys(entryOverrideKeys(entry))
	} else {
		res = lookupPriceKeys(resolvedEntryPricingKeys(entry))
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

func aggregateUsageEntries(entries, excluded []ParsedEntry, start, end int64, loc *time.Location, kind string, matcher *usageFilterMatcher, pricing *store.PricingCatalog, cnyRate float64) *model.UsageStats {
	stats := emptyUsageStats(cnyRate, pricing.Revision())
	models := map[string]*model.UsageModelBucket{}
	sources := map[string]*model.UsageSourceBucket{}
	candidates := map[string]*model.UsageModelFilterOption{}
	days := map[usageTimeBucketKey]*model.DailyUsageBucket{}
	conversations := map[usageConvKey]bool{}
	lookupPriceKeys := usagePriceLookup(pricing)
	lookupOverrideKeys := usageOverrideLookup(pricing)
	calendar := newUsageCalendar(kind, start, loc)
	inRange := func(entry ParsedEntry) bool {
		return entry.EpochMillis >= start && entry.EpochMillis <= end && matcher.matchSource(entry.AppSource)
	}
	for _, entry := range excluded {
		if inRange(entry) && matcher.matchModel(entry.ModelID+entry.ServiceTierSuffix) {
			stats.ExcludedCalls++
			stats.ExcludedTokens += entry.TotalTokens
		}
	}
	for _, entry := range entries {
		if !inRange(entry) {
			continue
		}
		if entry.ModelID == "" {
			info := store.ResolveModelIdentityCached(entry.RawModelID)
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
			if entry.ServiceTierSuffix == "#fast-unconfirmed" {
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
		estimate := estimateUsageCost(entry, lookupPriceKeys, lookupOverrideKeys)
		uncertain := entry.IdentityUncertain || entry.UsageIncomplete || entry.TimeEstimated
		costUncertain := (entry.IdentityUncertain && !estimate.FromOverride) || entry.UsageIncomplete || entry.TimeEstimated
		unpriced := !estimate.Complete || entry.Unattributed > 0
		addUsageTotals(stats, entry, estimate, uncertain, costUncertain, unpriced)
		if key, ok := makeUsageConvKey(entry); ok {
			conversations[key] = true
		}
		addUsageModel(models, entry, estimate, uncertain, costUncertain, unpriced)
		addUsageSource(sources, entry, estimate)
		addUsageTime(days, calendar.key(time.UnixMilli(entry.EpochMillis).In(loc)), entry, estimate)
	}
	stats.TotalConversations = int64(len(conversations))
	stats.CostLowerBound = stats.CostLowerBound || stats.ExcludedCalls > 0
	stats.CacheHitRateIncomplete = stats.UncertainCalls > 0 || stats.TotalUnattributed > 0 || stats.ExcludedCalls > 0
	if denominator := stats.TotalInput + stats.TotalCacheRead + stats.TotalCacheWrite; denominator > 0 {
		ratio := float64(stats.TotalCacheRead) / float64(denominator)
		stats.PromptCacheHitRatio = &ratio
	}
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
	slices.SortFunc(stats.AvailableModels, func(a, b model.UsageModelFilterOption) int {
		return compareUsageTokensDescID(a.TotalTokens, a.ID, b.TotalTokens, b.ID)
	})
	calendar.appendBuckets(stats, days, start, end, loc, kind)
	return stats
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
