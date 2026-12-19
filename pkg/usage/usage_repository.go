package usage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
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
	ServiceTierSuffix                                                          string
	IdentityUncertain, UsageIncomplete, TimeEstimated                          bool
	EpochMillis                                                                int64
	Timestamp                                                                  string
	Input, Output, CacheRead, CacheWrite, Reasoning, Unattributed, TotalTokens int64
	FirstTokenMs, StreamDurationMs                                             int64
	// 活动日志按上报语义拆分缓存覆盖输入，防止缺报记录把命中率稀释为 0。
	CacheCoverageTracked                                        bool
	CacheReportedRead, CacheReportedInput, CacheUnreportedInput int64
	// Proven conflicts survive replacement; missing/uncertain observations may be corrected.
	UsageConflict, IdentityConflict bool
	ObservedModelID                 string // First certain canonical identity, not necessarily the winner's model.
	conversationTitle               string
}

type UsageRepository struct {
	sessions            *session.Reader
	identities          *store.OfficialIdentityRegistry
	incrementalGenMu    sync.Mutex
	incrementalGenCache map[string]incrementalGenState
	// Lock order: queryMu -> sessions.UsageScan -> mu. Queries, scans, idle cleanup
	// and Close share queryMu so only one full aggregation can run per repository.
	queryMu               sync.Mutex
	query                 usageQueryState
	activityStore         *store.ActivityStore
	mu                    sync.RWMutex
	paths                 *store.AppDataPaths
	pricingCatalog        *store.PricingCatalog
	sharedDB, roDB        *sql.DB
	diskCacheFileInfo     os.FileInfo
	diskCacheUpdatedAt    int64
	diskCacheVersion      int
	diskCacheMtimes       map[string]int64
	cachedEntries         []ParsedEntry
	cachedConvoCount      int
	cachedIdentityVersion uint64
	cacheLoadErr          error
	conversationRoots     []conversationScanRoot
	// Protected by sessions.UsageScan; coupled to this instance's source cache.
	scannedMtimes map[string]int64
	rateMu        sync.RWMutex
	rateMtime     time.Time
	rateCached    float64
}

func NewUsageRepository(sessions *session.Reader, paths *store.AppDataPaths, pricing *store.PricingCatalog, identities *store.OfficialIdentityRegistry) *UsageRepository {
	if paths == nil {
		paths = store.NewAppDataPaths()
	}
	if pricing == nil {
		pricing = store.NewPricingCatalog(paths, identities)
	}
	if identities == nil {
		identities = pricing.ModelIdentities()
	}
	return &UsageRepository{sessions: sessions, paths: paths, pricingCatalog: pricing, identities: identities}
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
func (r *UsageRepository) SetActivityStore(activity *store.ActivityStore) {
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
	r.query.activityVersion = activity.Version()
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
	r.clearIncrementalGenCache()
}

func (r *UsageRepository) Close() error {
	r.queryMu.Lock()
	defer r.queryMu.Unlock()
	r.query.closed = true
	r.stopUsageCleanupLocked()
	r.clearUsageQueriesLocked()
	r.query.fileInfo = nil
	r.activityStore = nil
	r.clearIncrementalGenCache()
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
	db, err := session.OpenReadOnlySQLite(path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	r.roDB = db
	return db, nil
}

const defaultUSDToCNYRate = 7.25

func (r *UsageRepository) GetExchangeRate() float64 {
	cacheFile := r.paths.ExchangeRateCacheFile()
	info, err := os.Stat(cacheFile)
	if err != nil {
		return defaultUSDToCNYRate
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
		var rate store.ExchangeRateCache
		if json.Unmarshal(data, &rate) == nil && rate.UsdToCny > 0 && !math.IsInf(rate.UsdToCny, 0) {
			r.rateMtime = info.ModTime()
			r.rateCached = rate.UsdToCny
			return rate.UsdToCny
		}
	}
	r.rateMtime = info.ModTime()
	r.rateCached = defaultUSDToCNYRate
	return defaultUSDToCNYRate
}

// GetUsageStats deliberately does not reuse the legacy summary: it has neither
// identity nor pricing revisions. All ranges use the same per-call aggregation.
func (r *UsageRepository) GetUsageStats(timeRange string, custom *model.CustomDateRange, filters *model.UsageFilter) (*model.UsageStats, error) {
	return r.GetUsageStatsWithPricing(timeRange, custom, filters, r.pricingCatalog.Snapshot())
}

// GetUsageStatsWithPricing binds the entire query to one immutable price revision.
func (r *UsageRepository) GetUsageStatsWithPricing(timeRange string, custom *model.CustomDateRange, filters *model.UsageFilter, pricing *store.PricingCatalog) (*model.UsageStats, error) {
	r.queryMu.Lock()
	defer r.queryMu.Unlock()
	if r.query.closed {
		return nil, errUsageRepositoryClosed
	}
	defer r.scheduleUsageCleanupLocked()
	r.clearUsageQueriesLocked()
	now := time.Now()
	start, end, valid := store.UsageTimeRange(timeRange, custom, now)
	if !valid {
		return emptyUsageStats(r.GetExchangeRate(), pricing.Revision()), nil
	}
	if _, _, err := r.scanHostConversationsLocked(); err != nil {
		return nil, fmt.Errorf("refresh usage cache: %w", err)
	}
	return r.aggregateUsageStatsLocked(start, end, now.Location(), timeRange, filters, pricing)
}

func (r *UsageRepository) applyCachedRawModelIdentity(entry *ParsedEntry) {
	info := r.identities.ResolveModelIdentity(entry.RawModelID)
	entry.ModelID, entry.DisplayName = info.CanonicalID, info.DisplayName
	if entry.IdentityConflict {
		entry.IdentityUncertain = true
	} else if store.IsPlaceholderOrEmpty(entry.RawModelID) && !info.Uncertain {
		entry.IdentityUncertain = false
	} else {
		entry.IdentityUncertain = entry.IdentityUncertain || info.Uncertain
	}
}

func (r *UsageRepository) loadDiskCacheEntries() ([]ParsedEntry, int, int64) {
	path := r.paths.DeepStatsCacheFile()
	fi, err := os.Stat(path)
	idVer := r.identities.IdentityRevision()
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
						r.applyCachedRawModelIdentity(&r.cachedEntries[i])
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
	entries := r.expandUsageCacheEntries(cache)
	r.cachedEntries, r.cachedConvoCount, r.diskCacheUpdatedAt = entries, len(cache.Conversations), cache.UpdatedAt
	r.cachedIdentityVersion = idVer
	r.diskCacheVersion = cache.Version
	if cache.Version == usageDiskCacheVersion && len(cache.ScannedMtimes) > 0 {
		r.diskCacheMtimes = maps.Clone(cache.ScannedMtimes)
	} else {
		r.diskCacheMtimes = nil
	}
	r.cacheLoadErr = nil
	r.diskCacheFileInfo = fi
	return entries, r.cachedConvoCount, r.diskCacheUpdatedAt
}

func (r *UsageRepository) expandUsageCacheEntries(cache UsageDiskCacheFile) []ParsedEntry {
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
					entry.RawModelID = store.FirstUsageString(obs.ResponseModelID, obs.RuntimeModelID, obs.RequestedModelID)
				}
				if entry.RawDisplayName == "" {
					entry.RawDisplayName = store.FirstUsageString(obs.DisplayName)
				}
				if entry.RawModelID == "" && obs.CanonicalModelID != nil {
					entry.ModelID = *obs.CanonicalModelID
					entry.IdentityUncertain = true
				}
			}
			if entry.RawModelID != "" {
				r.applyCachedRawModelIdentity(&entry)
			} else {
				if entry.ModelID == "" || entry.ModelID == "unknown" {
					info := r.identities.ResolveModelIdentity("")
					entry.ModelID, entry.DisplayName = info.CanonicalID, info.DisplayName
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
	return entries
}
