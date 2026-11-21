package proxy

func (o *DefaultStreamObserver) mergeUsageSnapshot(next *NeutralUsage) {
	if o.usage == nil {
		o.usage = &NeutralUsage{}
	}
	// Usage frames are cumulative snapshots. Explicit zero replaces an older value;
	// absent fields preserve message_start input and later message_delta output.
	merge := func(dst **int64, src *int64) {
		if src != nil {
			v := *src
			if v < 0 {
				o.usageInvalid = true
				v = 0
			}
			*dst = &v
		}
	}
	merge(&o.usage.InputTokens, next.InputTokens)
	merge(&o.usage.OutputTokens, next.OutputTokens)
	merge(&o.usage.CacheReadTokens, next.CacheReadTokens)
	merge(&o.usage.CacheWriteTokens, next.CacheWriteTokens)
	merge(&o.usage.ReasoningTokens, next.ReasoningTokens)
	merge(&o.usage.TotalTokens, next.TotalTokens)
	o.usage.InputExcludesCache = next.InputExcludesCache
	o.usage.OutputExcludesReasoning = next.OutputExcludesReasoning
	value := func(p *int64) int {
		if p == nil {
			return 0
		}
		return int(*p)
	}
	previousComponents := o.inputTokens + o.outputTokens + o.cacheReadTokens + o.cacheWriteTokens + o.reasoningTokens
	o.inputTokens = value(o.usage.InputTokens)
	o.outputTokens = value(o.usage.OutputTokens)
	o.cacheReadTokens = value(o.usage.CacheReadTokens)
	o.cacheWriteTokens = value(o.usage.CacheWriteTokens)
	o.reasoningTokens = value(o.usage.ReasoningTokens)
	// Recheck the merged snapshot: later fields can resolve partial-frame conflicts.
	// Malformed or lost data remains sticky in usageInvalid.
	o.usageInconsistent = false
	// Only the accounting view is exclusive. NeutralUsage and downstream wire
	// retain the original protocol's inclusive/exclusive definitions.
	if o.usageProtocol != "anthropic" {
		if o.cacheReadTokens > o.inputTokens {
			o.usageInconsistent = true
		}
		o.inputTokens = max(0, o.inputTokens-o.cacheReadTokens)
	}
	if o.usageProtocol == "openai" || o.usageProtocol == "responses" {
		if o.reasoningTokens > o.outputTokens {
			o.usageInconsistent = true
		}
		o.outputTokens = max(0, o.outputTokens-o.reasoningTokens)
	}
	o.totalTokens = o.inputTokens + o.outputTokens + o.cacheReadTokens + o.cacheWriteTokens + o.reasoningTokens
	// A missing total cannot erase an unexplained gap. Retire the old explicit
	// total only when valid cumulative components advance beyond it; otherwise
	// keep it until the components reconcile or a new explicit total replaces it.
	if next.TotalTokens == nil && o.usage.TotalTokens != nil && !o.usageInconsistent &&
		o.totalTokens > previousComponents && o.totalTokens > value(o.usage.TotalTokens) {
		o.usage.TotalTokens = nil
	}
	if o.usage.TotalTokens != nil {
		if value(o.usage.TotalTokens) != o.totalTokens {
			o.usageInconsistent = true
		}
		o.totalTokens = value(o.usage.TotalTokens)
	}
	if o.onContext != nil && !o.usageInvalid {
		ctxTokens := int64(o.inputTokens) + int64(o.cacheReadTokens) + int64(o.cacheWriteTokens)
		if ctxTokens > 0 {
			o.onContext(ctxTokens)
		}
	}
}
