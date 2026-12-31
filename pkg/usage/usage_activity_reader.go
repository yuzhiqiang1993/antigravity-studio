package usage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func (r *UsageRepository) loadActivityEntries(work usageWork, start, end int64, host []ParsedEntry) ([]ParsedEntry, error) {
	db, err := r.getDB()
	if err != nil || db == nil {
		return nil, err
	}
	// Both reads must see the same log snapshot, including when a writer replaces
	// a record between the range read and the related-response lookup.
	tx, err := db.BeginTx(work.ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("begin usage log snapshot: %w", err)
	}
	defer tx.Rollback()
	const selectLogs = `SELECT id, timestamp, coalesce(session_id,''), coalesce(client_source,''),
			coalesce(model_id,''), coalesce(model_identity_json,''), coalesce(extra_metadata_json,''),
			input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, reasoning_tokens,
			unattributed_tokens, total_tokens, is_official_passthrough
			FROM activity_logs WHERE (input_tokens IS NOT NULL OR output_tokens IS NOT NULL OR total_tokens IS NOT NULL)
			AND %s ORDER BY timestamp, id`
	read := func(rows *sql.Rows, queryErr error, related map[usageRespKey]bool) ([]ParsedEntry, error) {
		if queryErr != nil {
			return nil, fmt.Errorf("read usage logs: %w", queryErr)
		}
		return r.readUsageActivityRows(work, rows, related)
	}
	rows, err := tx.QueryContext(work.ctx, fmt.Sprintf(selectLogs, "timestamp >= ? AND timestamp <= ?"), start, end)
	entries, err := read(rows, err, nil)
	if err != nil {
		return nil, err
	}
	// Only responses that could contribute to this range need their out-of-range
	// observations. Keep source + conversation + strong response identity intact.
	related := make(map[usageRespKey]bool)
	sessions := make(map[string]bool)
	seed := func(entry *ParsedEntry) {
		if entry.EpochMillis < start || entry.EpochMillis > end {
			return
		}
		if key, ok := entry.respKey(); ok {
			related[key] = true
			sessions[entry.ConversationID] = true
		}
	}
	for _, group := range [][]ParsedEntry{host, entries} {
		for i := range group {
			if err := work.checkpoint(i, usageAggregationBatch); err != nil {
				return nil, err
			}
			seed(&group[i])
		}
	}
	if len(related) == 0 {
		return entries, nil
	}
	ids := make([]string, 0, len(sessions))
	for id := range sessions {
		ids = append(ids, id)
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	// The session index bounds the lookup; stream and discard unrelated rows
	// instead of retaining or decoding every historical log into ParsedEntry.
	rows, err = tx.QueryContext(work.ctx, fmt.Sprintf(selectLogs, "session_id IN (SELECT value FROM json_each(?)) AND (timestamp < ? OR timestamp > ?)"), string(encoded), start, end)
	outside, err := read(rows, err, related)
	if err != nil {
		return nil, err
	}
	entries = append(entries, outside...)
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].EpochMillis != entries[j].EpochMillis {
			return entries[i].EpochMillis < entries[j].EpochMillis
		}
		return entries[i].RecordID < entries[j].RecordID
	})
	return entries, nil
}

// Counts from legacy logs remain visible, but without the semantics marker they
// cannot assert completeness. Missing dimensions are not inferred from price.
func (r *UsageRepository) readUsageActivityRows(work usageWork, rows *sql.Rows, related map[usageRespKey]bool) ([]ParsedEntry, error) {
	defer rows.Close()
	var entries []ParsedEntry
	identityCache := make(map[string]model.ActivityModelIdentity)
	// 关联查询会丢弃大量无关记录，按实际读取行数计入预算。
	for i := 0; rows.Next(); i++ {
		if err := work.checkpoint(i, usageLogBatch); err != nil {
			return nil, err
		}
		var entry ParsedEntry
		var identityJSON, metadataJSON string
		var input, output, cacheRead, cacheWrite, reasoning, unattributed, total sql.NullInt64
		var official bool
		if err := rows.Scan(&entry.RecordID, &entry.EpochMillis, &entry.ConversationID, &entry.AppSource,
			&entry.RawModelID, &identityJSON, &metadataJSON, &input, &output, &cacheRead, &cacheWrite,
			&reasoning, &unattributed, &total, &official); err != nil {
			return nil, err
		}
		entry.RecordID = "activity:" + entry.RecordID

		entry.AppSource = normalizeSource(entry.AppSource)
		entry.Input, entry.Output, entry.CacheRead, entry.CacheWrite = input.Int64, output.Int64, cacheRead.Int64, cacheWrite.Int64
		entry.Reasoning, entry.Unattributed, entry.TotalTokens = reasoning.Int64, unattributed.Int64, total.Int64
		if related != nil && (metadataJSON == "" || !strings.Contains(metadataJSON, "response_id")) {
			continue
		}
		var metadata struct {
			ResponseID            string `json:"response_id"`
			UsageComplete         bool   `json:"usage_complete"`
			UsageSemanticsVersion int    `json:"usage_semantics_version"`
		}
		if metadataJSON != "" {
			_ = json.Unmarshal([]byte(metadataJSON), &metadata)
		}
		entry.ResponseID = metadata.ResponseID
		if related != nil {
			if key, ok := entry.respKey(); !ok || !related[key] {
				continue
			}
		}
		entry.UsageIncomplete = metadata.UsageSemanticsVersion != 1 || !metadata.UsageComplete || !input.Valid || !output.Valid
		var identity model.ActivityModelIdentity
		if identityJSON != "" {
			if cached, ok := identityCache[identityJSON]; ok {
				identity = cached
			} else {
				if json.Unmarshal([]byte(identityJSON), &identity) != nil {
					entry.IdentityUncertain = true
				} else {
					identityCache[identityJSON] = identity
				}
			}
		}
		entry.RawDisplayName = store.FirstUsageString(identity.DisplayName)
		actual := store.FirstUsageString(identity.ResponseModelID, identity.ProviderModelID, identity.RuntimeModelID, identity.CatalogModelID, &entry.RawModelID)
		canonical := store.FirstUsageString(identity.CanonicalModelID)
		info := r.identities.ResolveModelIdentity(store.FirstUsageString(&canonical, &actual))
		entry.ModelID, entry.DisplayName = info.CanonicalID, info.DisplayName
		if canonical != "" {
			// A response contradicting a known snapshot must not silently change billing identity.
			if response := store.FirstUsageString(identity.ResponseModelID); response != "" {
				resolved := r.identities.ResolveModelIdentity(response)
				if !store.IsTruncatedResponseModelID(resolved.CanonicalID) && resolved.IsOfficial && resolved.CanonicalID != entry.ModelID {
					entry.IdentityUncertain = true
				}
			}
		}
		entry.IdentityUncertain = entry.IdentityUncertain || info.Uncertain
		// pricing_key records the historical lookup result, not an authoritative
		// model identity. Resolve today's aliases from the executed identity instead.
		provider := store.FirstUsageString(identity.ProviderConfigID)
		providerModel := store.FirstUsageString(identity.ProviderModelID, identity.RuntimeModelID, &entry.RawModelID)
		responseModel := store.FirstUsageString(identity.ResponseModelID)
		if !official && provider != "" {
			// A BYOK binding does not acquire another provider's price just because its model name matches.
			entry.ServiceTierSuffix = identity.BYOKPriceSuffix()
			entry.PricingKeys = r.identities.UsagePriceKeys(entry.RawModelID, false, &identity)
			if providerModel != "" {
				entry.PricingTargetKey = provider + "/" + providerModel + entry.ServiceTierSuffix
			}
			if responseModel != "" && responseModel != providerModel {
				entry.PricingResponseKey = provider + "/" + responseModel + entry.ServiceTierSuffix
			}
		} else {
			entry.PricingTargetKey = entry.ModelID
			entry.PricingKeys = append(entry.PricingKeys, actual, entry.RawModelID)
			entry.PricingKeys = append(entry.PricingKeys, r.identities.ResolveModelIdentity(entry.ModelID).OfficialKeys...)
		}
		normalizeUsageCounts(&entry)
		applyActivityCacheCoverage(&entry, identity, input, cacheRead, cacheWrite)
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func applyActivityCacheCoverage(entry *ParsedEntry, identity model.ActivityModelIdentity, input, cacheRead, cacheWrite sql.NullInt64) {
	entry.CacheCoverageTracked = true
	if reportedRead, reportedInput, unreportedInput, _, ok := identity.GenerationCacheCoverage(); ok {
		entry.CacheReportedRead = reportedRead
		entry.CacheReportedInput = reportedInput
		entry.CacheUnreportedInput = unreportedInput
		return
	}
	entryInput := entry.Input + entry.CacheRead + entry.CacheWrite
	if input.Valid && cacheRead.Valid && input.Int64 >= 0 && cacheRead.Int64 >= 0 && (!cacheWrite.Valid || cacheWrite.Int64 >= 0) {
		entry.CacheReportedRead = entry.CacheRead
		entry.CacheReportedInput = entryInput
	} else {
		entry.CacheUnreportedInput = entryInput
	}
}

func addUsageDimension(sum, value *int64, incomplete *bool) {
	if *value < 0 || *value > math.MaxInt64-*sum {
		*value = 0
		*incomplete = true
	}
	*sum += *value
}

func normalizeUsageCounts(entry *ParsedEntry) {
	var sum int64
	addUsageDimension(&sum, &entry.Input, &entry.UsageIncomplete)
	addUsageDimension(&sum, &entry.Output, &entry.UsageIncomplete)
	addUsageDimension(&sum, &entry.CacheRead, &entry.UsageIncomplete)
	addUsageDimension(&sum, &entry.CacheWrite, &entry.UsageIncomplete)
	addUsageDimension(&sum, &entry.Reasoning, &entry.UsageIncomplete)
	addUsageDimension(&sum, &entry.Unattributed, &entry.UsageIncomplete)
	if entry.TotalTokens > sum {
		entry.Unattributed += entry.TotalTokens - sum
		sum = entry.TotalTokens
	} else if entry.TotalTokens < 0 || entry.TotalTokens > 0 && entry.TotalTokens < sum {
		entry.UsageIncomplete = true
	}
	entry.TotalTokens = sum
	entry.UsageIncomplete = entry.UsageIncomplete || entry.Unattributed > 0
}
