package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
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
	queryMu              sync.Mutex
	query                usageQueryState
	activityStore        *ActivityStore
	mu                   sync.RWMutex
	paths                *AppDataPaths
	pricingCatalog       *PricingCatalog
	sharedDB, roDB       *sql.DB
	diskCacheFileModTime time.Time
	diskCacheFileSize    int64
	diskCacheFileInfo    os.FileInfo
	diskCacheUpdatedAt   int64
	diskCacheVersion     int
	diskCacheMtimes      map[string]int64
	cachedEntries         []ParsedEntry
	cachedConvoCount      int
	cachedIdentityVersion uint64
	cacheLoadErr          error
	conversationRoots    []conversationScanRoot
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

func firstUsageString(values ...*string) string {
	for _, value := range values {
		if value != nil && strings.TrimSpace(*value) != "" {
			return strings.TrimSpace(*value)
		}
	}
	return ""
}

func cloneUsageMtimes(src map[string]int64) map[string]int64 {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]int64, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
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
						info := resolveModelIdentityCached(r.cachedEntries[i].RawModelID)
						r.cachedEntries[i].ModelID, r.cachedEntries[i].DisplayName = info.canonicalID, info.displayName
						if r.cachedEntries[i].IdentityConflict {
							r.cachedEntries[i].IdentityUncertain = true
						} else if isPlaceholderOrEmpty(r.cachedEntries[i].RawModelID) && !info.uncertain {
							r.cachedEntries[i].IdentityUncertain = false
						} else {
							r.cachedEntries[i].IdentityUncertain = r.cachedEntries[i].IdentityUncertain || info.uncertain
						}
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
				info := resolveModelIdentityCached(entry.RawModelID)
				entry.ModelID, entry.DisplayName = info.canonicalID, info.displayName
				if entry.IdentityConflict {
					entry.IdentityUncertain = true
				} else if isPlaceholderOrEmpty(entry.RawModelID) && !info.uncertain {
					entry.IdentityUncertain = false
				} else {
					entry.IdentityUncertain = entry.IdentityUncertain || info.uncertain
				}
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
		r.diskCacheMtimes = cloneUsageMtimes(cache.ScannedMtimes)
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
		if !official && provider != "" {
			// A BYOK binding does not acquire another provider's price just because its model name matches.
			entry.PricingKeys = append(entry.PricingKeys, provider+"/"+providerModel)
			if strings.Contains(providerModel, "/") {
				entry.PricingKeys = append(entry.PricingKeys, providerModel)
			}
		} else {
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
	type responseEvidence struct {
		knownModelID                    string
		usageConflict, identityConflict bool
	}
	evidence := make([]responseEvidence, 0, totalCap)
	add := func(entry ParsedEntry, respKey usageRespKey, hasResp bool) {
		index, exists := 0, false
		if hasResp {
			index, exists = responses[respKey]
		}
		if !exists && entry.RecordID != "" {
			index, exists = records[entry.RecordID]
		}
		if exists {
			old := entries[index]
			evidence[index].usageConflict = evidence[index].usageConflict || !usageTokenCountsEqual(old, entry)
			if usageEntryQuality(entry) > usageEntryQuality(old) {
				entries[index] = entry
			}
		} else {
			index = len(entries)
			entries = append(entries, entry)
			evidence = append(evidence, responseEvidence{})
		}
		observed := &evidence[index]
		observed.usageConflict = observed.usageConflict || entry.UsageConflict
		observed.identityConflict = observed.identityConflict || entry.IdentityConflict
		known := entry.ObservedModelID
		if known == "" && !entry.IdentityUncertain && entry.ModelID != "unknown" {
			known = entry.ModelID
		}
		if known != "" {
			observed.identityConflict = observed.identityConflict || observed.knownModelID != "" && observed.knownModelID != known
			if observed.knownModelID == "" {
				observed.knownModelID = known
			}
		}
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
	// Do not lower candidate quality with intermediate conflict flags, or discard
	// proven conflicts when a more complete observation replaces the winner.
	for i, observed := range evidence {
		entries[i].UsageConflict = observed.usageConflict
		entries[i].IdentityConflict = observed.identityConflict
		entries[i].ObservedModelID = observed.knownModelID
		entries[i].UsageIncomplete = entries[i].UsageIncomplete || observed.usageConflict
		entries[i].IdentityUncertain = entries[i].IdentityUncertain || observed.identityConflict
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
	rate ModelPricingRate
	key  string
	ok   bool
}

// zeroTokenPlaceholder 判定未解析占位符或未知模型且无 Token 消耗的脏记录。
func zeroTokenPlaceholder(modelID string, totalTokens int64) bool {
	if totalTokens > 0 {
		return false
	}
	clean := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(modelID)), "MODELS/")
	return strings.HasPrefix(clean, "MODEL_PLACEHOLDER_") || clean == "" || clean == "UNKNOWN"
}

// estimateUsageCost 按条目自带的定价键或模型标识查找单价；查不到时保持零值，不猜价格。
func estimateUsageCost(entry ParsedEntry, lookupPrice func(string) cachedPricingLookup) PricingEstimate {
	cost := func(res cachedPricingLookup) PricingEstimate {
		return estimateCostWithRate(res.rate, res.key, true, entry.Input, entry.Output, entry.CacheRead, entry.CacheWrite, entry.Reasoning)
	}
	if keys := entry.PricingKeys; len(keys) > 0 {
		for _, key := range keys {
			if res := lookupPrice(key); res.ok {
				return cost(res)
			}
		}
		return PricingEstimate{}
	}
	if res := lookupPrice(entry.RawModelID); res.ok {
		return cost(res)
	}
	for _, key := range officialUsagePriceKeysReadOnly(entry.ModelID) {
		if res := lookupPrice(key); res.ok {
			return cost(res)
		}
	}
	return PricingEstimate{}
}

func aggregateUsageEntries(entries, excluded []ParsedEntry, start, end int64, loc *time.Location, kind string, matcher *usageFilterMatcher, pricing *PricingCatalog, cnyRate float64) *model.UsageStats {
	stats := emptyUsageStats(cnyRate, pricing.Revision())
	models := map[string]*model.UsageModelBucket{}
	sources := map[string]*model.UsageSourceBucket{}
	candidates := map[string]*model.UsageModelFilterOption{}
	days := map[usageTimeBucketKey]*model.DailyUsageBucket{}
	conversations := map[usageConvKey]bool{}
	priceLookups := map[string]cachedPricingLookup{}
	lookupPrice := func(key string) cachedPricingLookup {
		if res, exists := priceLookups[key]; exists {
			return res
		}
		pricing.mu.RLock()
		rate, matchedKey, ok := pricing.lookupPricingKeyLocked(key)
		pricing.mu.RUnlock()
		res := cachedPricingLookup{rate: rate, key: matchedKey, ok: ok}
		priceLookups[key] = res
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
			estimate = estimateUsageCost(entry, lookupPrice)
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
	sort.Slice(stats.ModelBuckets, func(i, j int) bool {
		a, b := stats.ModelBuckets[i], stats.ModelBuckets[j]
		if a.TotalTokens == b.TotalTokens {
			return a.ID < b.ID
		}
		return a.TotalTokens > b.TotalTokens
	})
	sort.Slice(stats.SourceBuckets, func(i, j int) bool {
		a, b := stats.SourceBuckets[i], stats.SourceBuckets[j]
		if a.TotalTokens == b.TotalTokens {
			return a.ID < b.ID
		}
		return a.TotalTokens > b.TotalTokens
	})
	sort.Slice(stats.AvailableModels, func(i, j int) bool {
		a, b := stats.AvailableModels[i], stats.AvailableModels[j]
		if a.TotalTokens == b.TotalTokens {
			return a.ID < b.ID
		}
		return a.TotalTokens > b.TotalTokens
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
