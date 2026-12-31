package usage

import (
	"context"
	"database/sql"
	"fmt"
	"hash/fnv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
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
	e.observeEntry(winner, entry, duplicate, false)
}

func (e *usageMergeEvidence) observeEntry(winner *ParsedEntry, entry ParsedEntry, duplicate, preferOnTie bool) {
	if duplicate {
		e.usageConflict = e.usageConflict || !usageTokenCountsEqual(*winner, entry)
		candQuality, winQuality := usageEntryQuality(entry), usageEntryQuality(*winner)
		if candQuality > winQuality || (candQuality == winQuality && preferOnTie) {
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

func mergeConversationUsage(ctx context.Context, genEntries, stepEntries []ParsedEntry) []ParsedEntry {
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
		if ctx.Err() != nil {
			return nil
		}
		genHasWeakID = genHasWeakID || strongUsageResponseID(entry.ResponseID) == ""
		appendEntry(entry)
	}
	ambiguousSteps := false
	for _, entry := range stepEntries {
		if ctx.Err() != nil {
			return nil
		}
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
		if ctx.Err() != nil {
			return nil
		}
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

func hashGenBlob(blob []byte) uint64 {
	h := fnv.New64a()
	_, _ = h.Write(blob)
	return h.Sum64()
}

func (r *UsageRepository) decodeGenMetadataRow(idx int, blob []byte) decodedGenMetadataRow {
	out := decodedGenMetadataRow{
		idx:      idx,
		dataHash: hashGenBlob(blob),
	}
	metadata, valid := session.DecodeGenMetadata(blob)
	if !valid {
		return out
	}
	out.topStepID = strings.TrimSpace(metadata.StepID)

	// 缺失 usage 时保留调用，不能把缺失当作完整的零值。
	usageFields, usageErr := model.ReadProtoFields(metadata.Usage)
	entry := readConversationUsage(usageFields)
	entry.UsageIncomplete = entry.UsageIncomplete || usageErr != nil
	if entry.ResponseID == "" {
		entry.ResponseID = fmt.Sprintf("cli-gen-%d", idx)
	}

	entry.FirstTokenMs = parseDurationMillis(metadata.FirstTokenDuration)
	entry.StreamDurationMs = parseDurationMillis(metadata.StreamingDuration)

	// 原始字段单独保存；缺失身份由 resolver 返回 unknown，不能默认 Flash。
	modelID, dispName := metadata.ModelID, metadata.DisplayName
	if strings.TrimSpace(modelID) == "" && metadata.ModelEnum != "" {
		modelID = metadata.ModelEnum
	}
	entry.RawModelID, entry.RawDisplayName = modelID, dispName
	info := r.identities.ResolveModelIdentity(modelID)
	entry.ModelID, entry.DisplayName, entry.IdentityUncertain = info.CanonicalID, info.DisplayName, info.Uncertain

	out.createdEpoch, out.createdISO = parseTimestampMessage(metadata.CreatedAt)
	out.baseEntry = entry
	out.valid = true
	return out
}

func (r *UsageRepository) scanGenMetadataQuery(ctx context.Context, rows *sql.Rows) ([]decodedGenMetadataRow, error) {
	defer rows.Close()
	var result []decodedGenMetadataRow
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var idx int
		var blob []byte
		if err := rows.Scan(&idx, &blob); err != nil {
			continue
		}
		result = append(result, r.decodeGenMetadataRow(idx, blob))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *UsageRepository) readGenMetadataRows(ctx context.Context, db *sql.DB, dbPath string) ([]decodedGenMetadataRow, error) {
	var rowCount, maxIdx int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*), COALESCE(MAX(idx), -1) FROM gen_metadata").Scan(&rowCount, &maxIdx); err != nil {
		return nil, err
	}
	if rowCount == 0 || maxIdx < 0 {
		r.incrementalGenMu.Lock()
		delete(r.incrementalGenCache, dbPath)
		r.incrementalGenMu.Unlock()
		return nil, nil
	}

	r.incrementalGenMu.Lock()
	prev, hasPrev := r.incrementalGenCache[dbPath]
	r.incrementalGenMu.Unlock()

	if hasPrev && len(prev.rows) >= 2 && rowCount >= len(prev.rows) && maxIdx >= prev.maxIdx {
		anchorPos := len(prev.rows) - 2
		anchorRow := prev.rows[anchorPos]
		firstMatched := true
		if anchorPos > 0 {
			var firstBlob []byte
			if err := db.QueryRowContext(ctx, "SELECT data FROM gen_metadata WHERE idx = ? LIMIT 1", prev.rows[0].idx).Scan(&firstBlob); err != nil || hashGenBlob(firstBlob) != prev.rows[0].dataHash {
				firstMatched = false
			}
		}
		if firstMatched {
			deltaQuery, err := db.QueryContext(ctx, "SELECT idx, data FROM gen_metadata WHERE idx >= ? ORDER BY idx ASC", anchorRow.idx)
			if err == nil {
				deltaRows, scanErr := r.scanGenMetadataQuery(ctx, deltaQuery)
				if scanErr == nil && ctx.Err() == nil && len(deltaRows) > 0 &&
					deltaRows[0].idx == anchorRow.idx &&
					deltaRows[0].dataHash == anchorRow.dataHash &&
					anchorPos+len(deltaRows) == rowCount {
					merged := make([]decodedGenMetadataRow, 0, rowCount)
					merged = append(merged, prev.rows[:anchorPos]...)
					merged = append(merged, deltaRows...)
					r.saveIncrementalGenState(dbPath, incrementalGenState{
						maxIdx: merged[len(merged)-1].idx,
						rows:   merged,
					})
					return merged, nil
				}
			}
		}
	}

	fullQuery, err := db.QueryContext(ctx, "SELECT idx, data FROM gen_metadata ORDER BY idx ASC")
	if err != nil {
		return nil, err
	}
	allRows, err := r.scanGenMetadataQuery(ctx, fullQuery)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(allRows) == rowCount && len(allRows) > 0 {
		r.saveIncrementalGenState(dbPath, incrementalGenState{
			maxIdx: allRows[len(allRows)-1].idx,
			rows:   allRows,
		})
	} else {
		r.incrementalGenMu.Lock()
		delete(r.incrementalGenCache, dbPath)
		r.incrementalGenMu.Unlock()
	}
	return allRows, nil
}

func (r *UsageRepository) saveIncrementalGenState(dbPath string, state incrementalGenState) {
	r.incrementalGenMu.Lock()
	defer r.incrementalGenMu.Unlock()
	if _, exists := r.incrementalGenCache[dbPath]; !exists && len(r.incrementalGenCache) >= maxIncrementalGenCacheSize {
		for k := range r.incrementalGenCache {
			delete(r.incrementalGenCache, k)
			break
		}
	}
	if r.incrementalGenCache == nil {
		r.incrementalGenCache = make(map[string]incrementalGenState)
	}
	r.incrementalGenCache[dbPath] = state
}

func (r *UsageRepository) clearIncrementalGenCache() {
	r.incrementalGenMu.Lock()
	clear(r.incrementalGenCache)
	r.incrementalGenMu.Unlock()
}

// enrichConversationEntriesWithTranscript 当 SQLite 条目存在不完整记录时，
// 按强 ResponseID 从同会话 transcript.jsonl 优选补全。
func (r *UsageRepository) enrichConversationEntriesWithTranscript(ctx context.Context, entries []ParsedEntry, dbPath, conversationID, appSource string) []ParsedEntry {
	needsFallback := false
	for _, entry := range entries {
		if ctx.Err() != nil {
			return nil
		}
		if (entry.UsageIncomplete || entry.IdentityUncertain || entry.TimeEstimated) && strongUsageResponseID(entry.ResponseID) != "" {
			needsFallback = true
			break
		}
	}
	if !needsFallback {
		return entries
	}
	fbEntries, _, ok := r.readFallbackTranscript(ctx, dbPath, conversationID, appSource)
	if !ok || len(fbEntries) == 0 {
		return entries
	}
	byID := make(map[string]ParsedEntry, len(fbEntries))
	for _, fb := range fbEntries {
		if ctx.Err() != nil {
			return nil
		}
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
		if ctx.Err() != nil {
			return nil
		}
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
