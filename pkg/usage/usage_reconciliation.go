package usage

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

// 先保留可能与查询窗口内记录关联的整段会话，最终的日期过滤在对账后进行。
func filterUsageHostEntries(host, activity []ParsedEntry, start, end int64) []ParsedEntry {
	const smallHostBatch = 256
	if len(host) <= smallHostBatch {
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
	include := func(entry *ParsedEntry) {
		if entry.ConversationID != "" {
			activeConvs[entry.ConversationID] = true
		}
		if id := strongUsageResponseID(entry.ResponseID); id != "" {
			activeRespIDs[id] = true
		}
	}
	for i := range host {
		if host[i].EpochMillis >= start && host[i].EpochMillis <= end {
			include(&host[i])
		}
	}
	for i := range activity {
		include(&activity[i])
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
		entry := &host[i]
		if (entry.EpochMillis >= start && entry.EpochMillis <= end) ||
			entry.ConversationID == "" || activeConvs[entry.ConversationID] {
			filtered = append(filtered, *entry)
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
