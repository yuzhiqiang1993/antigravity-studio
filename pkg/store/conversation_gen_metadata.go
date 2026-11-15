package store

import (
	"database/sql"
	"fmt"
	"hash/fnv"
	"strings"
	"sync"
)

// 重复响应整条选优，不能从不同快照拼接 token 分量制造一条不存在的调用。
func usageEntryQuality(entry ParsedEntry) int {
	quality := 0
	if !entry.UsageIncomplete {
		quality += 8
	}
	if !entry.IdentityUncertain && entry.ModelID != "" && entry.ModelID != "unknown" {
		quality += 4
	}
	if !entry.TimeEstimated {
		quality += 2
	}
	if entry.RawDisplayName != "" {
		quality++
	}
	return quality
}

func usageTokenCountsEqual(a, b ParsedEntry) bool {
	return a.Input == b.Input && a.Output == b.Output &&
		a.CacheRead == b.CacheRead && a.CacheWrite == b.CacheWrite &&
		a.Reasoning == b.Reasoning && a.Unattributed == b.Unattributed &&
		a.TotalTokens == b.TotalTokens
}

func observedModelID(entry ParsedEntry) string {
	if entry.ObservedModelID != "" {
		return entry.ObservedModelID
	}
	if !entry.IdentityUncertain && entry.ModelID != "unknown" {
		return entry.ModelID
	}
	return ""
}

type usageMergeEvidence struct {
	knownModelID                    string
	usageConflict, identityConflict bool
}

func (e *usageMergeEvidence) observe(winner *ParsedEntry, entry ParsedEntry, duplicate bool) {
	if duplicate {
		e.usageConflict = e.usageConflict || !usageTokenCountsEqual(*winner, entry)
		if usageEntryQuality(entry) > usageEntryQuality(*winner) {
			*winner = entry
		}
	}
	e.usageConflict = e.usageConflict || entry.UsageConflict
	e.identityConflict = e.identityConflict || entry.IdentityConflict
	// A losing observation can still prove a model conflict.
	if known := observedModelID(entry); known != "" {
		e.identityConflict = e.identityConflict || e.knownModelID != "" && e.knownModelID != known
		if e.knownModelID == "" {
			e.knownModelID = known
		}
	}
}

// Apply evidence after selection, so conflicts neither change candidate quality
// nor get overwritten by a later winner.
func (e usageMergeEvidence) apply(entry *ParsedEntry) {
	entry.UsageConflict = e.usageConflict
	entry.IdentityConflict = e.identityConflict
	entry.ObservedModelID = e.knownModelID
	entry.UsageIncomplete = entry.UsageIncomplete || e.usageConflict
	entry.IdentityUncertain = entry.IdentityUncertain || e.identityConflict
}

func mergeConversationUsage(genEntries, stepEntries []ParsedEntry) []ParsedEntry {
	combined := make([]ParsedEntry, 0, len(genEntries)+len(stepEntries))
	type responseEvidence struct {
		usageMergeEvidence
		index int
	}
	seen := make(map[string]responseEvidence)
	appendEntry := func(entry ParsedEntry) {
		id := strongUsageResponseID(entry.ResponseID)
		if id == "" {
			combined = append(combined, entry)
			return
		}
		evidence, exists := seen[id]
		if !exists {
			evidence.index = len(combined)
			combined = append(combined, entry)
		}
		evidence.observe(&combined[evidence.index], entry, exists)
		seen[id] = evidence
	}
	genHasWeakID := false
	for _, entry := range genEntries {
		genHasWeakID = genHasWeakID || strongUsageResponseID(entry.ResponseID) == ""
		appendEntry(entry)
	}
	ambiguousSteps := false
	for _, entry := range stepEntries {
		id := strongUsageResponseID(entry.ResponseID)
		_, matched := seen[id]
		if len(genEntries) > 0 && !matched && (id == "" || genHasWeakID) {
			// 无跨表关联时采用 gen_metadata 主源，不用 token/时间相似性猜测。
			// 这可能漏计独立 step，故保留主源也必须暴露不完整状态。
			ambiguousSteps = true
			continue
		}
		if id == "" {
			entry.UsageIncomplete = true
		}
		appendEntry(entry)
	}
	for _, evidence := range seen {
		evidence.apply(&combined[evidence.index])
	}
	if ambiguousSteps {
		for i := range combined {
			combined[i].UsageIncomplete = true
		}
	}
	return combined
}

type decodedGenMetadataRow struct {
	idx          int
	dataHash     uint64
	valid        bool
	topStepID    string
	baseEntry    ParsedEntry
	createdEpoch int64
	createdISO   string
}

type incrementalGenState struct {
	maxIdx int
	rows   []decodedGenMetadataRow
}

const maxIncrementalGenCacheSize = 32

var (
	incrementalGenMu    sync.Mutex
	incrementalGenCache = make(map[string]incrementalGenState)
)

func hashGenBlob(blob []byte) uint64 {
	h := fnv.New64a()
	_, _ = h.Write(blob)
	return h.Sum64()
}

func decodeGenMetadataRow(idx int, blob []byte) decodedGenMetadataRow {
	out := decodedGenMetadataRow{
		idx:      idx,
		dataHash: hashGenBlob(blob),
	}
	if len(blob) == 0 {
		return out
	}
	topFields, err := ReadProtoFields(blob)
	if err != nil {
		return out
	}
	if sf := FindProtoField(topFields, 4, wireLengthDelim); sf != nil && len(sf.Bytes) > 0 {
		out.topStepID = strings.TrimSpace(sf.AsString())
	}
	chatModelField := FindProtoField(topFields, 1, wireLengthDelim)
	if chatModelField == nil || len(chatModelField.Bytes) == 0 {
		return out
	}
	chatFields, err := ReadProtoFields(chatModelField.Bytes)
	if err != nil {
		return out
	}

	// chat_model field 4 = usage；缺失时保留调用，不能把缺失当作完整的零值。
	var usageFields []ProtoField
	var usageErr error
	if usageField := FindProtoField(chatFields, 4, wireLengthDelim); usageField != nil {
		usageFields, usageErr = ReadProtoFields(usageField.Bytes)
	}
	entry := readConversationUsage(usageFields)
	entry.UsageIncomplete = entry.UsageIncomplete || usageErr != nil
	if entry.ResponseID == "" {
		entry.ResponseID = fmt.Sprintf("cli-gen-%d", idx)
	}

	// 提取流式首字耗时 (field 11: TTFT Duration) 与流式生成耗时 (field 12: Stream Duration)
	if ttftField := FindProtoField(chatFields, 11, wireLengthDelim); ttftField != nil {
		entry.FirstTokenMs = parseDurationMillis(ttftField.Bytes)
	}
	if streamField := FindProtoField(chatFields, 12, wireLengthDelim); streamField != nil {
		entry.StreamDurationMs = parseDurationMillis(streamField.Bytes)
	}

	// 原始字段单独保存；缺失身份由 resolver 返回 unknown，不能默认 Flash。
	var modelID, dispName string
	if rf := FindProtoField(chatFields, 19, wireLengthDelim); rf != nil && len(rf.Bytes) > 0 {
		modelID = rf.AsString()
	}
	if df := FindProtoField(chatFields, 21, wireLengthDelim); df != nil && len(df.Bytes) > 0 {
		dispName = df.AsString()
	}
	if strings.TrimSpace(modelID) == "" {
		if runtimeModel := readStringMetadata(chatFields, "model_enum"); runtimeModel != "" {
			modelID = runtimeModel
		}
	}
	entry.RawModelID, entry.RawDisplayName = modelID, dispName
	entry.ModelID, entry.DisplayName = ResolveModelIdentity(modelID, dispName)
	entry.IdentityUncertain = usageIdentityUncertain(modelID)

	out.createdEpoch, out.createdISO = readCreatedAtTimestamp(chatFields)
	out.baseEntry = entry
	out.valid = true
	return out
}

func scanGenMetadataQuery(rows *sql.Rows) ([]decodedGenMetadataRow, error) {
	defer rows.Close()
	var result []decodedGenMetadataRow
	for rows.Next() {
		var idx int
		var blob []byte
		if err := rows.Scan(&idx, &blob); err != nil {
			continue
		}
		result = append(result, decodeGenMetadataRow(idx, blob))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func readGenMetadataRows(db *sql.DB, dbPath string) ([]decodedGenMetadataRow, error) {
	var rowCount, maxIdx int
	if err := db.QueryRow("SELECT COUNT(*), COALESCE(MAX(idx), -1) FROM gen_metadata").Scan(&rowCount, &maxIdx); err != nil {
		return nil, err
	}
	if rowCount == 0 || maxIdx < 0 {
		incrementalGenMu.Lock()
		delete(incrementalGenCache, dbPath)
		incrementalGenMu.Unlock()
		return nil, nil
	}

	incrementalGenMu.Lock()
	prev, hasPrev := incrementalGenCache[dbPath]
	incrementalGenMu.Unlock()

	if hasPrev && len(prev.rows) >= 2 && rowCount >= len(prev.rows) && maxIdx >= prev.maxIdx {
		anchorPos := len(prev.rows) - 2
		anchorRow := prev.rows[anchorPos]
		firstMatched := true
		if anchorPos > 0 {
			var firstBlob []byte
			if err := db.QueryRow("SELECT data FROM gen_metadata WHERE idx = ? LIMIT 1", prev.rows[0].idx).Scan(&firstBlob); err != nil || hashGenBlob(firstBlob) != prev.rows[0].dataHash {
				firstMatched = false
			}
		}
		if firstMatched {
			deltaQuery, err := db.Query("SELECT idx, data FROM gen_metadata WHERE idx >= ? ORDER BY idx ASC", anchorRow.idx)
			if err == nil {
				deltaRows, scanErr := scanGenMetadataQuery(deltaQuery)
				if scanErr == nil && len(deltaRows) > 0 &&
					deltaRows[0].idx == anchorRow.idx &&
					deltaRows[0].dataHash == anchorRow.dataHash &&
					anchorPos+len(deltaRows) == rowCount {
					merged := make([]decodedGenMetadataRow, 0, rowCount)
					merged = append(merged, prev.rows[:anchorPos]...)
					merged = append(merged, deltaRows...)
					saveIncrementalGenState(dbPath, incrementalGenState{
						maxIdx: merged[len(merged)-1].idx,
						rows:   merged,
					})
					return merged, nil
				}
			}
		}
	}

	fullQuery, err := db.Query("SELECT idx, data FROM gen_metadata ORDER BY idx ASC")
	if err != nil {
		return nil, err
	}
	allRows, err := scanGenMetadataQuery(fullQuery)
	if err != nil {
		return nil, err
	}
	if len(allRows) == rowCount && len(allRows) > 0 {
		saveIncrementalGenState(dbPath, incrementalGenState{
			maxIdx: allRows[len(allRows)-1].idx,
			rows:   allRows,
		})
	} else {
		incrementalGenMu.Lock()
		delete(incrementalGenCache, dbPath)
		incrementalGenMu.Unlock()
	}
	return allRows, nil
}

func saveIncrementalGenState(dbPath string, state incrementalGenState) {
	incrementalGenMu.Lock()
	defer incrementalGenMu.Unlock()
	if _, exists := incrementalGenCache[dbPath]; !exists && len(incrementalGenCache) >= maxIncrementalGenCacheSize {
		for k := range incrementalGenCache {
			delete(incrementalGenCache, k)
			break
		}
	}
	incrementalGenCache[dbPath] = state
}

func clearIncrementalGenCache() {
	incrementalGenMu.Lock()
	clear(incrementalGenCache)
	incrementalGenMu.Unlock()
}

// enrichConversationEntriesWithTranscript 当 SQLite 条目存在不完整记录时，
// 按强 ResponseID 从同会话 transcript.jsonl 优选补全（对齐 CMP UsageLogScanner.readFallbackTranscript）。
func enrichConversationEntriesWithTranscript(entries []ParsedEntry, dbPath, conversationID, appSource string) []ParsedEntry {
	needsFallback := false
	for _, entry := range entries {
		if (entry.UsageIncomplete || entry.IdentityUncertain || entry.TimeEstimated) && strongUsageResponseID(entry.ResponseID) != "" {
			needsFallback = true
			break
		}
	}
	if !needsFallback {
		return entries
	}
	fbEntries, _, ok := readFallbackTranscript(dbPath, conversationID, appSource)
	if !ok || len(fbEntries) == 0 {
		return entries
	}
	byID := make(map[string]ParsedEntry, len(fbEntries))
	for _, fb := range fbEntries {
		if id := strongUsageResponseID(fb.ResponseID); id != "" {
			if existing, exists := byID[id]; !exists || usageEntryQuality(fb) > usageEntryQuality(existing) {
				byID[id] = fb
			}
		}
	}
	if len(byID) == 0 {
		return entries
	}
	for i := range entries {
		id := strongUsageResponseID(entries[i].ResponseID)
		if id == "" {
			continue
		}
		fb, exists := byID[id]
		if !exists {
			continue
		}
		old := entries[i]
		usageConflict := old.UsageConflict || fb.UsageConflict || (!old.UsageIncomplete && !fb.UsageIncomplete && !usageTokenCountsEqual(old, fb))
		knownOld := observedModelID(old)
		knownFb := observedModelID(fb)
		identityConflict := old.IdentityConflict || fb.IdentityConflict || (knownOld != "" && knownFb != "" && knownOld != knownFb)
		winner := old
		if usageEntryQuality(fb) > usageEntryQuality(old) {
			winner = fb
		}
		if knownOld != "" {
			winner.ObservedModelID = knownOld
		} else if knownFb != "" {
			winner.ObservedModelID = knownFb
		}
		winner.UsageConflict = usageConflict
		winner.IdentityConflict = identityConflict
		winner.UsageIncomplete = winner.UsageIncomplete || usageConflict
		winner.IdentityUncertain = winner.IdentityUncertain || identityConflict
		entries[i] = winner
	}
	return entries
}
