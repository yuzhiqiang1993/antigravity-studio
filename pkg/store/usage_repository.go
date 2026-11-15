package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	_ "modernc.org/sqlite"
)

// Version 13 preserves proven conflicts across host/log reconciliation.
// Older caches need a host rescan to recover discarded observation evidence.
const usageDiskCacheVersion = 13

type UsageDiskCacheFile struct {
	Version       int               `json:"version"`
	UpdatedAt     int64             `json:"updatedAt"`
	Conversations []RawConversation `json:"conversations"`
	ScannedMtimes map[string]int64  `json:"scannedMtimes,omitempty"`
}

type RawConversation struct {
	ConversationID string     `json:"conversationId"`
	Title          string     `json:"title"`
	AppSource      string     `json:"appSource"`
	Entries        []RawEntry `json:"entries"`
}

type RawEntry struct {
	ResponseID        string          `json:"responseId"`
	RecordID          string          `json:"recordId,omitempty"`
	RawModelID        string          `json:"rawModelId,omitempty"`
	RawDisplayName    string          `json:"rawDisplayName,omitempty"`
	IdentityUncertain bool            `json:"identityUncertain,omitempty"`
	UsageIncomplete   bool            `json:"usageIncomplete,omitempty"`
	UsageConflict     bool            `json:"usageConflict,omitempty"`
	IdentityConflict  bool            `json:"identityConflict,omitempty"`
	ObservedModelID   string          `json:"observedModelId,omitempty"`
	TimeEstimated     bool            `json:"timeEstimated,omitempty"`
	Input             int64           `json:"input"`
	Output            int64           `json:"output"`
	CacheRead         int64           `json:"cacheRead"`
	CacheWrite        int64           `json:"cacheWrite"`
	Reasoning         int64           `json:"reasoning"`
	Unattributed      int64           `json:"unattributed"`
	TotalTokens       int64           `json:"totalTokens"`
	FirstTokenMs      int64           `json:"firstTokenMs,omitempty"`
	StreamDurationMs  int64           `json:"streamDurationMs,omitempty"`
	Timestamp         string          `json:"timestamp"`
	EpochMillis       int64           `json:"epochMillis"`
	AppSource         string          `json:"appSource"`
	ModelObservation  *RawObservation `json:"modelObservation"`
}

type RawObservation struct {
	RequestedModelID *string `json:"requested_model_id,omitempty"`
	RuntimeModelID   *string `json:"runtime_model_id,omitempty"`
	ResponseModelID  *string `json:"response_model_id"`
	DisplayName      *string `json:"display_name"`
	CanonicalModelID *string `json:"canonical_model_id"`
}

// ParsedEntry keeps statistical identity separate from the source and price keys.
// Token dimensions are mutually exclusive; total includes unattributed tokens.
type ParsedEntry struct {
	ResponseID, RecordID, ConversationID, AppSource                            string
	ModelID, DisplayName, RawModelID, RawDisplayName                           string
	PricingKeys                                                                []string
	PricingTargetKey, PricingResponseKey                                       string
	IdentityUncertain, UsageIncomplete, TimeEstimated                          bool
	EpochMillis                                                                int64
	Timestamp                                                                  string
	Input, Output, CacheRead, CacheWrite, Reasoning, Unattributed, TotalTokens int64
	FirstTokenMs, StreamDurationMs                                             int64
	// Proven conflicts survive replacement; missing/uncertain observations may be corrected.
	UsageConflict, IdentityConflict bool
	ObservedModelID                 string // First certain canonical identity, not necessarily the winner's model.
	conversationTitle               string
}

type ExchangeRateCache struct {
	UsdToCny  float64 `json:"usdToCny"`
	UpdatedAt int64   `json:"updatedAt"`
}

type UsageRepository struct {
	// Lock order: queryMu -> scanGlobalMutex -> mu. Queries, scans, idle cleanup
	// and Close share queryMu so only one full aggregation can run per repository.
	queryMu               sync.Mutex
	query                 usageQueryState
	activityStore         *ActivityStore
	mu                    sync.RWMutex
	paths                 *AppDataPaths
	pricingCatalog        *PricingCatalog
	sharedDB, roDB        *sql.DB
	diskCacheFileModTime  time.Time
	diskCacheFileSize     int64
	diskCacheFileInfo     os.FileInfo
	diskCacheUpdatedAt    int64
	diskCacheVersion      int
	diskCacheMtimes       map[string]int64
	cachedEntries         []ParsedEntry
	cachedConvoCount      int
	cachedIdentityVersion uint64
	cacheLoadErr          error
	conversationRoots     []conversationScanRoot
	// Protected by scanGlobalMutex; coupled to this instance's source cache.
	scannedMtimes map[string]int64
	rateMu        sync.RWMutex
	rateMtime     time.Time
	rateCached    float64
}

func NewUsageRepository(paths *AppDataPaths, pricing *PricingCatalog) *UsageRepository {
	if paths == nil {
		paths = NewAppDataPaths()
	}
	if pricing == nil {
		pricing = NewPricingCatalog(paths)
	}
	return &UsageRepository{paths: paths, pricingCatalog: pricing}
}

func (r *UsageRepository) SetDB(db *sql.DB) {
	r.queryMu.Lock()
	defer r.queryMu.Unlock()
	if r.query.closed {
		return
	}
	r.mu.Lock()
	r.sharedDB = db
	r.mu.Unlock()
	r.activityStore = nil
	r.query.activityVersion = 0
	r.clearUsageQueriesLocked()
}

// SetActivityStore binds the shared database and its in-process change version.
func (r *UsageRepository) SetActivityStore(activity *ActivityStore) {
	if activity == nil {
		return
	}
	r.queryMu.Lock()
	defer r.queryMu.Unlock()
	if r.query.closed {
		return
	}
	r.mu.Lock()
	r.sharedDB = activity.DB()
	r.mu.Unlock()
	r.activityStore = activity
	r.clearUsageQueriesLocked()
	r.query.activityVersion = activity.activityVersion.Load()
}

// TrimMemory 清空内存中的全量解析条目与聚合查询缓存，保留磁盘增量扫描游标（scannedMtimes / diskCacheFileInfo）。
func (r *UsageRepository) TrimMemory() {
	if r == nil {
		return
	}
	r.queryMu.Lock()
	defer r.queryMu.Unlock()
	if r.query.closed {
		return
	}
	r.stopUsageCleanupLocked()
	r.clearUsageQueriesLocked()
	r.query.rawUsed = time.Time{}
	r.query.used = time.Time{}
	r.mu.Lock()
	r.cachedEntries = nil
	r.mu.Unlock()
	clearIncrementalGenCache()
}

func (r *UsageRepository) Close() error {
	r.queryMu.Lock()
	defer r.queryMu.Unlock()
	r.query.closed = true
	r.stopUsageCleanupLocked()
	r.clearUsageQueriesLocked()
	r.query.fileInfo = nil
	r.activityStore = nil
	clearIncrementalGenCache()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cachedEntries = nil
	r.diskCacheMtimes = nil
	if r.roDB != nil {
		err := r.roDB.Close()
		r.roDB = nil
		return err
	}
	return nil
}

func (r *UsageRepository) getDB() (*sql.DB, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sharedDB != nil {
		return r.sharedDB, nil
	}
	if r.roDB != nil {
		return r.roDB, nil
	}
	path := r.paths.ActivityDBPath()
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	fi, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if fi.Size() == 0 {
		return nil, nil
	}
	db, err := sql.Open("sqlite", usageReadOnlyDSN(path))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	r.roDB = db
	return db, nil
}

func usageReadOnlyDSN(path string) string {
	u := url.URL{
		Scheme:   "file",
		Path:     fileURIPath(path),
		RawQuery: "mode=ro&_pragma=busy_timeout(3000)&_pragma=query_only(true)",
	}
	return u.String()
}

// fileURIPath 把本机路径转换成 file URI 的 path 部分。
// Windows 盘符路径（C:\Users\...）如果直接塞进 url.URL.Path，盘符会被解析成 URI
// 的 authority，驱动报 "invalid uri authority: C:%5CUsers%5C..."；必须先转成
// 正斜杠并补上前导斜杠，得到 /C:/Users/... 这样的形式。
func fileURIPath(path string) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p
}

func (r *UsageRepository) GetExchangeRate() float64 {
	cacheFile := r.paths.ExchangeRateCacheFile()
	info, err := os.Stat(cacheFile)
	if err != nil {
		return 7.25
	}
	r.rateMu.RLock()
	if !r.rateMtime.IsZero() && r.rateMtime.Equal(info.ModTime()) && r.rateCached > 0 {
		rate := r.rateCached
		r.rateMu.RUnlock()
		return rate
	}
	r.rateMu.RUnlock()

	r.rateMu.Lock()
	defer r.rateMu.Unlock()
	if !r.rateMtime.IsZero() && r.rateMtime.Equal(info.ModTime()) && r.rateCached > 0 {
		return r.rateCached
	}
	if data, err := os.ReadFile(cacheFile); err == nil {
		var rate ExchangeRateCache
		if json.Unmarshal(data, &rate) == nil && rate.UsdToCny > 0 && !math.IsInf(rate.UsdToCny, 0) {
			r.rateMtime = info.ModTime()
			r.rateCached = rate.UsdToCny
			return rate.UsdToCny
		}
	}
	r.rateMtime = info.ModTime()
	r.rateCached = 7.25
	return 7.25
}

// GetUsageStats deliberately does not reuse the legacy summary: it has neither
// identity nor pricing revisions. All ranges use the same per-call aggregation.
func (r *UsageRepository) GetUsageStats(timeRange string, custom *model.CustomDateRange, filters *model.UsageFilter) (*model.UsageStats, error) {
	return r.GetUsageStatsWithPricing(timeRange, custom, filters, r.pricingCatalog.Snapshot())
}

// GetUsageStatsWithPricing binds the entire query to one immutable price revision.
func (r *UsageRepository) GetUsageStatsWithPricing(timeRange string, custom *model.CustomDateRange, filters *model.UsageFilter, pricing *PricingCatalog) (*model.UsageStats, error) {
	r.queryMu.Lock()
	defer r.queryMu.Unlock()
	if r.query.closed {
		return nil, errUsageRepositoryClosed
	}
	defer r.scheduleUsageCleanupLocked()
	r.clearUsageQueriesLocked()
	now := time.Now()
	start, end, valid := usageTimeRange(timeRange, custom, now)
	if !valid {
		return emptyUsageStats(r.GetExchangeRate(), pricing.Revision()), nil
	}
	if _, _, err := r.scanHostConversationsLocked(); err != nil {
		return nil, fmt.Errorf("refresh usage cache: %w", err)
	}
	return r.aggregateUsageStatsLocked(start, end, now.Location(), timeRange, filters, pricing)
}

func firstUsageString(values ...*string) string {
	for _, value := range values {
		if value != nil && strings.TrimSpace(*value) != "" {
			return strings.TrimSpace(*value)
		}
	}
	return ""
}

func applyCachedRawModelIdentity(entry *ParsedEntry) {
	info := resolveModelIdentityCached(entry.RawModelID)
	entry.ModelID, entry.DisplayName = info.canonicalID, info.displayName
	if entry.IdentityConflict {
		entry.IdentityUncertain = true
	} else if isPlaceholderOrEmpty(entry.RawModelID) && !info.uncertain {
		entry.IdentityUncertain = false
	} else {
		entry.IdentityUncertain = entry.IdentityUncertain || info.uncertain
	}
}

func (r *UsageRepository) loadDiskCacheEntries() ([]ParsedEntry, int, int64) {
	path := r.paths.DeepStatsCacheFile()
	fi, err := os.Stat(path)
	idVer := UsageIdentityRevision()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cachedEntries != nil && r.cachedIdentityVersion == idVer && err == nil && sameUsageCacheFile(fi, r.diskCacheFileInfo) {
		return r.cachedEntries, r.cachedConvoCount, r.diskCacheUpdatedAt
	}
	if err != nil {
		if os.IsNotExist(err) {
			r.cacheLoadErr = nil
			if r.cachedEntries != nil && r.cachedIdentityVersion != idVer {
				for i := range r.cachedEntries {
					if r.cachedEntries[i].RawModelID != "" {
						applyCachedRawModelIdentity(&r.cachedEntries[i])
					}
				}
				r.cachedIdentityVersion = idVer
			}
			return r.cachedEntries, r.cachedConvoCount, r.diskCacheUpdatedAt
		}
		r.cacheLoadErr = fmt.Errorf("stat usage cache: %w", err)
		return nil, 0, 0
	}
	rawBytes, err := os.ReadFile(path)
	if err != nil {
		r.cacheLoadErr = err
		return nil, 0, 0
	}
	var cache UsageDiskCacheFile
	if err := json.Unmarshal(rawBytes, &cache); err != nil {
		r.cacheLoadErr = fmt.Errorf("decode usage cache: %w", err)
		return nil, 0, 0
	}
	totalEntries := 0
	for _, conv := range cache.Conversations {
		totalEntries += len(conv.Entries)
	}
	entries := make([]ParsedEntry, 0, totalEntries)
	for _, conv := range cache.Conversations {
		convSource := normalizeSource(conv.AppSource)
		for i, raw := range conv.Entries {
			entry := ParsedEntry{ResponseID: raw.ResponseID, RecordID: raw.RecordID, ConversationID: conv.ConversationID,
				AppSource: raw.AppSource, RawModelID: raw.RawModelID, RawDisplayName: raw.RawDisplayName,
				IdentityUncertain: raw.IdentityUncertain || raw.IdentityConflict, UsageIncomplete: raw.UsageIncomplete || raw.UsageConflict, TimeEstimated: raw.TimeEstimated,
				UsageConflict: raw.UsageConflict, IdentityConflict: raw.IdentityConflict, ObservedModelID: raw.ObservedModelID,
				Input: raw.Input, Output: raw.Output, CacheRead: raw.CacheRead, CacheWrite: raw.CacheWrite,
				Reasoning: raw.Reasoning, Unattributed: raw.Unattributed, TotalTokens: raw.TotalTokens,
				FirstTokenMs: raw.FirstTokenMs, StreamDurationMs: raw.StreamDurationMs,
				EpochMillis: raw.EpochMillis, Timestamp: raw.Timestamp, conversationTitle: conv.Title}
			if entry.AppSource == "" {
				entry.AppSource = convSource
			} else {
				entry.AppSource = normalizeSource(entry.AppSource)
			}
			if entry.RecordID == "" {
				entry.RecordID = fmt.Sprintf("%s:%s:cache:%d", entry.AppSource, conv.ConversationID, i)
			}
			if entry.EpochMillis <= 0 {
				if t, err := time.Parse(time.RFC3339Nano, entry.Timestamp); err == nil {
					entry.EpochMillis = t.UnixMilli()
				}
			}
			if entry.EpochMillis <= 0 {
				entry.TimeEstimated = true
			}
			if raw.ModelObservation != nil {
				obs := raw.ModelObservation
				if entry.RawModelID == "" {
					entry.RawModelID = firstUsageString(obs.ResponseModelID, obs.RuntimeModelID, obs.RequestedModelID)
				}
				if entry.RawDisplayName == "" {
					entry.RawDisplayName = firstUsageString(obs.DisplayName)
				}
				if entry.RawModelID == "" && obs.CanonicalModelID != nil {
					entry.ModelID = *obs.CanonicalModelID
					entry.IdentityUncertain = true
				}
			}
			if entry.RawModelID != "" {
				applyCachedRawModelIdentity(&entry)
			} else {
				if entry.ModelID == "" || entry.ModelID == "unknown" {
					info := resolveModelIdentityCached("")
					entry.ModelID, entry.DisplayName = info.canonicalID, info.displayName
				} else {
					entry.ModelID = "unresolved:" + strings.TrimPrefix(entry.ModelID, "unresolved:")
					entry.DisplayName = entry.ModelID
				}
				entry.IdentityUncertain = true
			}
			if cache.Version < usageDiskCacheVersion {
				entry.UsageIncomplete = true
			}
			normalizeUsageCounts(&entry)
			entries = append(entries, entry)
		}
	}
	r.cachedEntries, r.cachedConvoCount, r.diskCacheUpdatedAt = entries, len(cache.Conversations), cache.UpdatedAt
	r.cachedIdentityVersion = idVer
	r.diskCacheVersion = cache.Version
	if cache.Version == usageDiskCacheVersion && len(cache.ScannedMtimes) > 0 {
		r.diskCacheMtimes = maps.Clone(cache.ScannedMtimes)
	} else {
		r.diskCacheMtimes = nil
	}
	r.diskCacheFileModTime, r.diskCacheFileSize, r.cacheLoadErr = fi.ModTime(), fi.Size(), nil
	r.diskCacheFileInfo = fi
	return entries, r.cachedConvoCount, r.diskCacheUpdatedAt
}

func (r *UsageRepository) loadActivityEntries(start, end int64, host []ParsedEntry) ([]ParsedEntry, error) {
	db, err := r.getDB()
	if err != nil || db == nil {
		return nil, err
	}
	// Both reads must see the same log snapshot, including when a writer replaces
	// a record between the range read and the related-response lookup.
	tx, err := db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("begin usage log snapshot: %w", err)
	}
	defer tx.Rollback()
	read := func(where string, related map[usageRespKey]bool, args ...any) ([]ParsedEntry, error) {
		rows, err := tx.Query(`SELECT id, timestamp, coalesce(session_id,''), coalesce(client_source,''),
			coalesce(model_id,''), coalesce(model_identity_json,''), coalesce(extra_metadata_json,''),
			input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, reasoning_tokens,
			unattributed_tokens, total_tokens, is_official_passthrough
			FROM activity_logs WHERE (input_tokens IS NOT NULL OR output_tokens IS NOT NULL OR total_tokens IS NOT NULL)
			AND `+where+` ORDER BY timestamp, id`, args...)
		if err != nil {
			return nil, fmt.Errorf("read usage logs: %w", err)
		}
		return readUsageActivityRows(rows, related)
	}
	entries, err := read("timestamp >= ? AND timestamp <= ?", nil, start, end)
	if err != nil {
		return nil, err
	}
	// Only responses that could contribute to this range need their out-of-range
	// observations. Keep source + conversation + strong response identity intact.
	related := make(map[usageRespKey]bool)
	sessions := make(map[string]bool)
	seed := func(entry ParsedEntry) {
		if entry.EpochMillis < start || entry.EpochMillis > end {
			return
		}
		if key, ok := makeUsageRespKey(entry); ok {
			related[key] = true
			sessions[entry.ConversationID] = true
		}
	}
	for _, entry := range host {
		seed(entry)
	}
	for _, entry := range entries {
		seed(entry)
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
	outside, err := read("session_id IN (SELECT value FROM json_each(?)) AND (timestamp < ? OR timestamp > ?)", related, string(encoded), start, end)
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
func readUsageActivityRows(rows *sql.Rows, related map[usageRespKey]bool) ([]ParsedEntry, error) {
	defer rows.Close()
	var entries []ParsedEntry
	identityCache := make(map[string]model.ActivityModelIdentity)
	for rows.Next() {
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
			if key, ok := makeUsageRespKey(entry); !ok || !related[key] {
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
		entry.RawDisplayName = firstUsageString(identity.DisplayName)
		actual := firstUsageString(identity.ResponseModelID, identity.ProviderModelID, identity.RuntimeModelID, identity.CatalogModelID, &entry.RawModelID)
		entry.ModelID, entry.DisplayName = ResolveModelIdentity(actual, entry.RawDisplayName)
		if canonical := firstUsageString(identity.CanonicalModelID); canonical != "" {
			entry.ModelID, entry.DisplayName = ResolveModelIdentity(canonical, "")
			// A response contradicting a known snapshot must not silently change billing identity.
			if response := firstUsageString(identity.ResponseModelID); response != "" {
				resolved, _ := ResolveModelIdentity(response, "")
				if !isTruncatedResponseModelID(resolved) && isKnownOfficialModelIdentity(resolved) && resolved != entry.ModelID {
					entry.IdentityUncertain = true
				}
			}
		}
		entry.IdentityUncertain = entry.IdentityUncertain || usageIdentityUncertain(entry.ModelID)
		// pricing_key records the historical lookup result, not an authoritative
		// model identity. Resolve today's aliases from the executed identity instead.
		provider := firstUsageString(identity.ProviderConfigID)
		providerModel := firstUsageString(identity.ProviderModelID, identity.RuntimeModelID, &entry.RawModelID)
		responseModel := firstUsageString(identity.ResponseModelID)
		if !official && provider != "" {
			// A BYOK binding does not acquire another provider's price just because its model name matches.
			entry.PricingKeys = BYOKUsagePriceKeys(provider, providerModel, responseModel)
			if providerModel != "" {
				entry.PricingTargetKey = provider + "/" + providerModel
			}
			if responseModel != "" && responseModel != providerModel {
				entry.PricingResponseKey = provider + "/" + responseModel
			}
		} else {
			entry.PricingTargetKey = entry.ModelID
			entry.PricingKeys = append(entry.PricingKeys, actual, entry.RawModelID)
			entry.PricingKeys = append(entry.PricingKeys, officialUsagePriceKeysReadOnly(entry.ModelID)...)
		}
		normalizeUsageCounts(&entry)
		entries = append(entries, entry)
	}
	return entries, rows.Err()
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

// OfficialUsagePriceKeys resolves only confirmed official aliases. BYOK requests
// must use their executed provider key, not this reference-price fallback.
func OfficialUsagePriceKeys(rawID string) []string {
	return append([]string(nil), officialUsagePriceKeysReadOnly(rawID)...)
}
