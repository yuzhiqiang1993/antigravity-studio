package usage

type usageConvKey struct {
	source, id string
}

type usageRespKey struct {
	convID, respID string
}

func (entry *ParsedEntry) convKey() (usageConvKey, bool) {
	if entry.ConversationID == "" {
		return usageConvKey{}, false
	}
	return usageConvKey{source: usageScanSource(entry.AppSource), id: entry.ConversationID}, true
}

func (entry *ParsedEntry) respKey() (usageRespKey, bool) {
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
func (work usageWork) filterUsageHostEntries(host, activity []ParsedEntry, start, end int64) ([]ParsedEntry, error) {
	const smallHostBatch = 256
	if len(host) <= smallHostBatch {
		return host, nil
	}
	inRangeCount := 0
	for i := range host {
		if err := work.checkpoint(i, usageAggregationBatch); err != nil {
			return nil, err
		}
		if host[i].EpochMillis >= start && host[i].EpochMillis <= end {
			inRangeCount++
		}
	}
	if inRangeCount > len(host)/2 {
		return host, nil
	}
	if inRangeCount == 0 && len(activity) == 0 {
		return nil, nil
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
		if err := work.checkpoint(i, usageAggregationBatch); err != nil {
			return nil, err
		}
		if host[i].EpochMillis >= start && host[i].EpochMillis <= end {
			include(&host[i])
		}
	}
	for i := range activity {
		if err := work.checkpoint(i, usageAggregationBatch); err != nil {
			return nil, err
		}
		include(&activity[i])
	}
	if len(activeRespIDs) > 0 {
		for i := range host {
			if err := work.checkpoint(i, usageAggregationBatch); err != nil {
				return nil, err
			}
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
		if err := work.checkpoint(i, usageAggregationBatch); err != nil {
			return nil, err
		}
		entry := &host[i]
		if (entry.EpochMillis >= start && entry.EpochMillis <= end) ||
			entry.ConversationID == "" || activeConvs[entry.ConversationID] {
			filtered = append(filtered, *entry)
		}
	}
	return filtered, nil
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

func (work usageWork) buildReconcileHints(host, activity []ParsedEntry) (map[usageRespKey]bool, map[string]int, error) {
	activityRespConvs := make(map[usageRespKey]bool, len(activity))
	for i := range activity {
		if err := work.checkpoint(i, usageAggregationBatch); err != nil {
			return nil, nil, err
		}
		if key, ok := activity[i].respKey(); ok {
			activityRespConvs[key] = true
		}
	}
	hostConvCounts := make(map[string]int, 64)
	for i := range host {
		if err := work.checkpoint(i, usageAggregationBatch); err != nil {
			return nil, nil, err
		}
		if host[i].ConversationID != "" {
			hostConvCounts[host[i].ConversationID]++
		}
	}
	return activityRespConvs, hostConvCounts, nil
}

// Strong identities merge observations. Without a shared ID, the full host
// conversation is authoritative: log timestamps are request-start times, while
// host times may be response/completion times. Their min/max cannot prove that
// an unlinked log is a new call. Such logs are disclosed separately.
func (work usageWork) reconcileUsageEntries(host, activity []ParsedEntry) ([]ParsedEntry, []ParsedEntry, error) {
	totalCap := len(host) + len(activity)
	entries := make([]ParsedEntry, 0, totalCap)
	var excluded []ParsedEntry
	covered := make(map[usageConvKey]bool, 64) // value indicates host observations without a strong ID
	responses := make(map[usageRespKey]int, totalCap)
	hostByResp := make(map[string][]int, len(host))
	// 每条宿主记录最多新增一个索引。首项共用存储，限制切片容量以免追加时覆盖相邻记录。
	firstIndexes := make([]int, len(host))
	records := make(map[string]int, totalCap)
	evidence := make([]usageMergeEvidence, 0, totalCap)
	activityRespConvs, hostConvCounts, err := work.buildReconcileHints(host, activity)
	if err != nil {
		return nil, nil, err
	}
	responseIndex := func(key usageRespKey) (int, bool) {
		if key.respID == "" {
			return 0, false
		}
		index, exists := responses[key]
		return index, exists
	}
	// 两种来源共用响应/记录索引和冲突证据，来源特有的克隆和排除规则留在各自循环。
	merge := func(entry *ParsedEntry, respKey usageRespKey, index int, exists, preferOnTie bool) (int, bool) {
		if !exists && entry.RecordID != "" {
			index, exists = records[entry.RecordID]
		}
		if !exists {
			index = len(entries)
			entries = append(entries, *entry)
			evidence = append(evidence, usageMergeEvidence{})
		}
		evidence[index].observeEntry(&entries[index], *entry, exists, preferOnTie)
		if respKey.respID != "" {
			responses[respKey] = index
		}
		if entry.RecordID != "" {
			records[entry.RecordID] = index
		}
		return index, !exists
	}
	for i := range host {
		if err := work.checkpoint(i, usageAggregationBatch); err != nil {
			return nil, nil, err
		}
		entry := &host[i]
		convKey, hasConv := entry.convKey()
		respKey, hasResp := entry.respKey()
		if hasConv {
			covered[convKey] = covered[convKey] || !hasResp
		}
		index, exists := responseIndex(respKey)
		preferOnTie := false
		if hasResp && !exists {
			for j, candidate := range hostByResp[respKey.respID] {
				if err := work.checkpoint(j, usageAggregationBatch); err != nil {
					return nil, nil, err
				}
				if isClonedHostResponse(entries[candidate], *entry) {
					index, exists = candidate, true
					preferOnTie = preferClonedHostEntry(*entry, entries[candidate], respKey.respID, activityRespConvs, hostConvCounts)
					break
				}
			}
		}
		if at, added := merge(entry, respKey, index, exists, preferOnTie); added && hasResp {
			if existing := hostByResp[respKey.respID]; existing != nil {
				hostByResp[respKey.respID] = append(existing, at)
			} else {
				firstIndexes[at] = at
				hostByResp[respKey.respID] = firstIndexes[at : at+1 : at+1]
			}
		}
	}
	for i, entry := range activity {
		if err := work.checkpoint(i, usageAggregationBatch); err != nil {
			return nil, nil, err
		}
		convKey, hasConv := entry.convKey()
		respKey, hasResp := entry.respKey()
		index, exists := responseIndex(respKey)
		// 未匹配的活动记录遇到同一宿主会话时，双方都有强响应 ID 才能确认是独立请求。
		if weak, overlap := covered[convKey]; !exists && overlap && (!hasResp || weak) {
			excluded = append(excluded, entry)
			continue
		}
		entry.UsageIncomplete = entry.UsageIncomplete || !hasConv
		merge(&entry, respKey, index, exists, entry.ServiceTierSuffix != "")
	}
	for i, observed := range evidence {
		if err := work.checkpoint(i, usageAggregationBatch); err != nil {
			return nil, nil, err
		}
		observed.apply(&entries[i])
	}
	return entries, excluded, nil
}
