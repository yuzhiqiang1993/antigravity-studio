package store

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// The caller holds queryMu; date filtering deliberately remains after reconciliation.
func (r *UsageRepository) aggregateUsageStatsLocked(start, end int64, loc *time.Location, kind string, filters *model.UsageFilter, pricing *PricingCatalog) (*model.UsageStats, error) {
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

func usageTimeRange(kind string, custom *model.CustomDateRange, now time.Time) (int64, int64, bool) {
	end := now
	var start time.Time
	if kind == "custom" {
		if custom == nil {
			return 0, 0, false
		}
		var ok bool
		start, ok = parseFlexibleInstant(custom.StartDate, custom.StartTime, false, now.Location())
		if !ok {
			return 0, 0, false
		}
		if !custom.FollowNow && strings.TrimSpace(custom.EndDate) != "" {
			end, ok = parseFlexibleInstant(custom.EndDate, custom.EndTime, true, now.Location())
			if !ok {
				return 0, 0, false
			}
		}
	} else {
		switch kind {
		case "today":
			start = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		case "1d", "24h":
			start = now.Add(-24 * time.Hour)
		case "14d":
			start = now.AddDate(0, 0, -14)
		case "30d":
			start = now.AddDate(0, 0, -30)
		default:
			start = now.AddDate(0, 0, -7)
		}
	}
	return start.UnixMilli(), end.UnixMilli(), start.Before(end)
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
	source, convID, respID string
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
		source: usageScanSource(entry.AppSource),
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
	activeConvs := make(map[usageConvKey]bool, inRangeCount+len(activity))
	for i := range host {
		if host[i].EpochMillis >= start && host[i].EpochMillis <= end {
			if key, ok := makeUsageConvKey(host[i]); ok {
				activeConvs[key] = true
			}
		}
	}
	for i := range activity {
		if key, ok := makeUsageConvKey(activity[i]); ok {
			activeConvs[key] = true
		}
	}
	filtered := make([]ParsedEntry, 0, inRangeCount+len(activeConvs)*4)
	for i := range host {
		entry := host[i]
		if entry.EpochMillis >= start && entry.EpochMillis <= end {
			filtered = append(filtered, entry)
			continue
		}
		if key, ok := makeUsageConvKey(entry); !ok || activeConvs[key] {
			filtered = append(filtered, entry)
		}
	}
	return filtered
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
	records := make(map[string]int, totalCap)
	evidence := make([]usageMergeEvidence, 0, totalCap)
	add := func(entry ParsedEntry, respKey usageRespKey, hasResp bool) {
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
		evidence[index].observe(&entries[index], entry, exists)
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
		add(entry, respKey, hasResp)
	}
	for _, entry := range activity {
		convKey, hasConv := makeUsageConvKey(entry)
		respKey, hasResp := makeUsageRespKey(entry)
		if hasResp {
			if _, exists := responses[respKey]; exists {
				add(entry, respKey, true)
				continue
			}
			// Distinct strong IDs establish separate calls only if the host records
			// also have strong IDs; otherwise the same call may still be unlinked.
			weak, overlap := covered[convKey]
			if !overlap || !weak {
				add(entry, respKey, true)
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
		add(entry, respKey, hasResp)
	}
	for i, observed := range evidence {
		observed.apply(&entries[i])
	}
	return entries, excluded
}

type usageTimeBucketKey struct {
	year   int
	month  time.Month
	day    int
	hour   int
	offset int
}

type cachedPricingLookup struct {
	rate         ModelPricingRate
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
	officialKeys := officialUsagePriceKeysReadOnly(entry.ModelID)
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

// estimateUsageCost 按条目自带的定价键或模型标识查找单价；查不到时保持零值，不猜价格。
func estimateUsageCost(entry ParsedEntry, lookupKeys func([]string) cachedPricingLookup) PricingEstimate {
	res := lookupKeys(resolvedEntryPricingKeys(entry))
	if !res.ok {
		return PricingEstimate{}
	}
	est := estimateCostWithRate(res.rate, res.key, true, entry.Input, entry.Output, entry.CacheRead, entry.CacheWrite, entry.Reasoning)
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

func aggregateUsageEntries(entries, excluded []ParsedEntry, start, end int64, loc *time.Location, kind string, matcher *usageFilterMatcher, pricing *PricingCatalog, cnyRate float64) *model.UsageStats {
	stats := emptyUsageStats(cnyRate, pricing.Revision())
	models := map[string]*model.UsageModelBucket{}
	sources := map[string]*model.UsageSourceBucket{}
	candidates := map[string]*model.UsageModelFilterOption{}
	days := map[usageTimeBucketKey]*model.DailyUsageBucket{}
	conversations := map[usageConvKey]bool{}
	priceKeyLookups := map[string]cachedPricingLookup{}
	lookupPriceKeys := func(keys []string) cachedPricingLookup {
		if len(keys) == 0 {
			return cachedPricingLookup{}
		}
		sig := strings.Join(keys, "\x00")
		if res, exists := priceKeyLookups[sig]; exists {
			return res
		}
		rate, matchedKey, overrideKey, fromOverride, ok := pricing.LookupRateWithKeys(keys)
		res := cachedPricingLookup{
			rate:         rate,
			key:          matchedKey,
			overrideKey:  overrideKey,
			fromOverride: fromOverride,
			ok:           ok,
		}
		priceKeyLookups[sig] = res
		return res
	}
	// Rolling 24h includes a date in the label, so equal hours on two days never merge.
	hourly := kind == "today" || kind == "1d" || kind == "24h"
	dayStart := time.UnixMilli(start).In(loc)
	dayStart = time.Date(dayStart.Year(), dayStart.Month(), dayStart.Day(), 0, 0, 0, 0, loc)
	shortHours := kind == "today" && dayStart.AddDate(0, 0, 1).Sub(dayStart) == 24*time.Hour
	bucketKey := func(t time.Time) string {
		if shortHours {
			return t.Format("15:00")
		}
		if hourly {
			return t.Format("2006-01-02 15:00 -0700")
		}
		return t.Format("2006-01-02")
	}
	timeBucketKey := func(t time.Time) usageTimeBucketKey {
		if shortHours {
			return usageTimeBucketKey{hour: t.Hour()}
		}
		year, month, day := t.Date()
		if hourly {
			_, offset := t.Zone()
			return usageTimeBucketKey{year: year, month: month, day: day, hour: t.Hour(), offset: offset / 60}
		}
		return usageTimeBucketKey{year: year, month: month, day: day}
	}
	inRange := func(entry ParsedEntry) bool {
		return entry.EpochMillis >= start && entry.EpochMillis <= end && matcher.matchSource(entry.AppSource)
	}
	for _, entry := range excluded {
		if inRange(entry) && matcher.matchModel(entry.ModelID, entry.DisplayName) {
			stats.ExcludedCalls++
			stats.ExcludedTokens += entry.TotalTokens
		}
	}
	for _, entry := range entries {
		if !inRange(entry) {
			continue
		}
		if entry.ModelID == "" {
			info := resolveModelIdentityCached(entry.RawModelID)
			entry.ModelID, entry.DisplayName = info.canonicalID, info.displayName
		}
		// 屏蔽未解析占位符/未知模型且没有任何 Token 消耗的脏数据（通常为流读取中断 unexpected EOF 或异常占位）
		if zeroTokenPlaceholder(entry.ModelID, entry.TotalTokens) {
			continue
		}
		candidate := candidates[entry.ModelID]
		if candidate == nil {
			candidate = &model.UsageModelFilterOption{ID: entry.ModelID, DisplayName: entry.DisplayName}
			candidates[entry.ModelID] = candidate
		}
		candidate.CallCount++
		candidate.TotalTokens += entry.TotalTokens
		if !matcher.matchModel(entry.ModelID, entry.DisplayName) {
			continue
		}
		var estimate PricingEstimate
		if !entry.IdentityUncertain {
			estimate = estimateUsageCost(entry, lookupPriceKeys)
		}
		uncertain := entry.IdentityUncertain || entry.UsageIncomplete || entry.TimeEstimated
		unpriced := !estimate.Complete || entry.Unattributed > 0
		stats.TotalCalls++
		stats.TotalTokens += entry.TotalTokens
		stats.TotalInput += entry.Input
		stats.TotalOutput += entry.Output
		stats.TotalCacheRead += entry.CacheRead
		stats.TotalCacheWrite += entry.CacheWrite
		stats.TotalReasoning += entry.Reasoning
		stats.TotalUnattributed += entry.Unattributed
		stats.EstimatedCostUsd += estimate.CostUSD
		stats.EstimatedSavingsUsd += estimate.SavingsUSD
		stats.CostLowerBound = stats.CostLowerBound || unpriced || uncertain
		if uncertain {
			stats.UncertainCalls++
		}
		if unpriced {
			stats.UnpricedCalls++
			stats.UnpricedTokens += entry.TotalTokens
		}
		if key, ok := makeUsageConvKey(entry); ok {
			conversations[key] = true
		}
		mb := models[entry.ModelID]
		if mb == nil {
			mb = &model.UsageModelBucket{ID: entry.ModelID, DisplayName: entry.DisplayName}
			models[entry.ModelID] = mb
		}
		targetKey := entry.PricingTargetKey
		if targetKey == "" {
			targetKey = entry.ModelID
		}
		if mb.PricingTargetKey == "" && targetKey != "" {
			mb.PricingTargetKey = targetKey
		}
		if mb.PricingResponseKey == "" && entry.PricingResponseKey != "" {
			mb.PricingResponseKey = entry.PricingResponseKey
		}
		if mb.PricingMatchedKey == "" && estimate.Key != "" {
			mb.PricingMatchedKey = estimate.Key
		}
		if mb.PricingOverrideKey == "" && estimate.OverrideKey != "" {
			mb.PricingOverrideKey = estimate.OverrideKey
		}
		mb.Calls++
		mb.TotalTokens += entry.TotalTokens
		mb.Input += entry.Input
		mb.Output += entry.Output
		mb.CacheRead += entry.CacheRead
		mb.CacheWrite += entry.CacheWrite
		mb.Reasoning += entry.Reasoning
		mb.Unattributed += entry.Unattributed
		mb.CostUsd += estimate.CostUSD
		mb.SavingsUsd += estimate.SavingsUSD
		mb.PricingMatched = mb.PricingMatched || estimate.Matched
		mb.CostLowerBound = mb.CostLowerBound || unpriced || uncertain
		if unpriced {
			mb.UnpricedCalls++
			mb.UnpricedTokens += entry.TotalTokens
		}
		if uncertain {
			mb.UncertainCalls++
		}
		source := normalizeSource(entry.AppSource)
		sb := sources[source]
		if sb == nil {
			name, _ := usageSourceDisplayName(source)
			sb = &model.UsageSourceBucket{ID: source, DisplayName: name}
			sources[source] = sb
		}
		sb.Calls++
		sb.TotalTokens += entry.TotalTokens
		sb.CostUsd += estimate.CostUSD
		tKey := timeBucketKey(time.UnixMilli(entry.EpochMillis).In(loc))
		db := days[tKey]
		if db == nil {
			db = &model.DailyUsageBucket{}
			days[tKey] = db
		}
		db.CallCount++
		db.TotalTokens += entry.TotalTokens
		db.InputTokens += entry.Input
		db.OutputTokens += entry.Output
		db.CacheTokens += entry.CacheRead
		db.CacheWriteTokens += entry.CacheWrite
		db.ReasoningTokens += entry.Reasoning
		db.UnattributedTokens += entry.Unattributed
		db.CostUsd += estimate.CostUSD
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
	first, last := time.UnixMilli(start).In(loc), time.UnixMilli(end).In(loc)
	if hourly {
		first = first.Add(-time.Duration(first.Minute())*time.Minute - time.Duration(first.Second())*time.Second - time.Duration(first.Nanosecond()))
	} else {
		first = time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, loc)
	}
	if kind == "today" {
		last = time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1).Add(-time.Millisecond)
	}
	for t := first; !t.After(last); {
		key := bucketKey(t)
		if bucket := days[timeBucketKey(t)]; bucket != nil {
			bucket.Date = key
			stats.DailyBuckets = append(stats.DailyBuckets, *bucket)
		} else {
			stats.DailyBuckets = append(stats.DailyBuckets, model.DailyUsageBucket{Date: key})
		}
		if hourly {
			t = t.Add(time.Hour)
		} else {
			t = t.AddDate(0, 0, 1)
		}
	}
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
func (m *usageFilterMatcher) matchModel(id, display string) bool {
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
		return "Antigravity App", true
	case "ide":
		return "Antigravity IDE", true
	case "cli":
		return "Antigravity CLI", true
	case "vscode":
		return "VS Code", true
	default:
		return source, false
	}
}

func parseFlexibleInstant(dateText, timeText string, isEnd bool, loc *time.Location) (time.Time, bool) {
	dateText = strings.TrimSpace(dateText)
	if dateText == "" {
		return time.Time{}, false
	}
	normalized := strings.ReplaceAll(dateText, "/", "-")
	if t, err := time.Parse(time.RFC3339Nano, normalized); err == nil {
		return t.In(loc), true
	}
	date, err := time.ParseInLocation("2006-01-02", normalized, loc)
	if err != nil {
		return time.Time{}, false
	}
	timeText = strings.TrimSpace(timeText)
	if timeText != "" {
		clock, err := time.Parse("15:04", timeText)
		if err != nil {
			clock, err = time.Parse("15:04:05", timeText)
		}
		if err != nil {
			return time.Time{}, false
		}
		result := time.Date(date.Year(), date.Month(), date.Day(), clock.Hour(), clock.Minute(), clock.Second(), 0, loc)
		if isEnd {
			return result.Add(time.Minute - time.Nanosecond), true
		}
		return result, true
	}
	if isEnd {
		return date.AddDate(0, 0, 1).Add(-time.Nanosecond), true
	}
	return date, true
}
