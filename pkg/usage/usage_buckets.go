package usage

import (
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func addUsageTotals(stats *model.UsageStats, entry ParsedEntry, estimate store.PricingEstimate, uncertain, costUncertain, unpriced bool) {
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
	stats.CostLowerBound = stats.CostLowerBound || unpriced || costUncertain
	if uncertain {
		stats.UncertainCalls++
	}
	if unpriced {
		stats.UnpricedCalls++
		stats.UnpricedTokens += entry.TotalTokens
	}
}

func addUsageCacheCoverage(stats *model.UsageStats, reportedCacheRead *int64, entry ParsedEntry) {
	if entry.CacheCoverageTracked {
		*reportedCacheRead += entry.CacheReportedRead
		stats.CacheReportedInput += entry.CacheReportedInput
		stats.CacheUnreportedInput += entry.CacheUnreportedInput
		return
	}
	*reportedCacheRead += entry.CacheRead
	stats.CacheReportedInput += entry.Input + entry.CacheRead + entry.CacheWrite
}

func finalizeUsageCacheCoverage(stats *model.UsageStats, reportedCacheRead int64) {
	stats.CacheHitRateIncomplete = stats.UncertainCalls > 0 || stats.TotalUnattributed > 0 || stats.ExcludedCalls > 0 || stats.CacheUnreportedInput > 0
	if stats.CacheReportedInput > 0 {
		ratio := float64(reportedCacheRead) / float64(stats.CacheReportedInput)
		stats.PromptCacheHitRatio = &ratio
	}
	if totalCacheInput := stats.CacheReportedInput + stats.CacheUnreportedInput; totalCacheInput > 0 {
		coverage := float64(stats.CacheReportedInput) / float64(totalCacheInput)
		stats.CacheCoverageRatio = &coverage
	}
}

func addUsageModel(models map[string]*model.UsageModelBucket, entry ParsedEntry, estimate store.PricingEstimate, uncertain, costUncertain, unpriced bool) {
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
	mb.CostLowerBound = mb.CostLowerBound || unpriced || costUncertain
	if unpriced {
		mb.UnpricedCalls++
		mb.UnpricedTokens += entry.TotalTokens
	}
	if uncertain {
		mb.UncertainCalls++
	}
}

func addUsageSource(sources map[string]*model.UsageSourceBucket, entry ParsedEntry, estimate store.PricingEstimate) {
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
}

func addUsageTime(days map[usageTimeBucketKey]*model.DailyUsageBucket, tKey usageTimeBucketKey, entry ParsedEntry, estimate store.PricingEstimate) {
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
