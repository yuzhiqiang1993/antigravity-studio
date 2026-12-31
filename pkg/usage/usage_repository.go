package usage

import (
	"context"
	"database/sql"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"fmt"
	"io"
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
	diskUncertain                                                              bool // 原始证据，不含当前模型目录的推断。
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
	decodedSnapshot       bool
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
	work := usageWork{ctx: context.Background()}
	if _, _, err := r.scanHostConversationsLocked(work); err != nil {
		return nil, fmt.Errorf("refresh usage cache: %w", err)
	}
	return r.aggregateUsageStatsLocked(work, start, end, now.Location(), timeRange, filters, pricing)
}

func (r *UsageRepository) applyCachedRawModelIdentity(entry *ParsedEntry) {
	info := r.identities.ResolveModelIdentity(entry.RawModelID)
	entry.ModelID, entry.DisplayName = info.CanonicalID, info.DisplayName
	if !entry.IdentityConflict && entry.ObservedModelID != "" {
		if obsInfo := r.identities.ResolveModelIdentity(entry.ObservedModelID); !obsInfo.Uncertain && obsInfo.IsOfficial {
			entry.ObservedModelID = obsInfo.CanonicalID
		}
	}
	if entry.IdentityConflict {
		entry.IdentityUncertain = true
	} else if store.IsPlaceholderOrEmpty(entry.RawModelID) && !info.Uncertain {
		entry.IdentityUncertain = false
	} else {
		entry.IdentityUncertain = entry.IdentityUncertain || info.Uncertain
	}
}

// 调用方以 queryMu 串行化快照。读盘解码和批次等待不持有 mu，完整解码后再发布。
func (r *UsageRepository) loadDiskCacheEntries(work usageWork) ([]ParsedEntry, error) {
	path := r.paths.DeepStatsCacheFile()
	fi, err := os.Stat(path)
	idVer := r.identities.IdentityRevision()
	r.mu.Lock()
	// 模型目录与会话扫描并行启动。磁盘文件未变且保留了原始证据时，
	// 只更新模型身份，不为同一份明细再分配一次解码结果。
	sameFile := err == nil && r.cachedEntries != nil && sameUsageCacheFile(fi, r.diskCacheFileInfo)
	if os.IsNotExist(err) || sameFile && (r.cachedIdentityVersion == idVer || r.decodedSnapshot) {
		defer r.mu.Unlock()
		if r.cachedEntries != nil && r.cachedIdentityVersion != idVer {
			for i := range r.cachedEntries {
				e := &r.cachedEntries[i]
				if e.RawModelID == "" {
					continue
				}
				if r.decodedSnapshot {
					e.IdentityUncertain = e.diskUncertain
				}
				r.applyCachedRawModelIdentity(e)
			}
			r.cachedIdentityVersion = idVer
		}
		return r.cachedEntries, nil
	}
	r.mu.Unlock()
	if err != nil {
		return nil, fmt.Errorf("stat usage cache: %w", err)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	cache, entries, count, err := r.readUsageCache(work, file, fi.Size())
	if ctxErr := work.ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if err != nil {
		return nil, fmt.Errorf("decode usage cache: %w", err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cachedEntries, r.cachedConvoCount, r.diskCacheUpdatedAt = entries, count, cache.UpdatedAt
	r.cachedIdentityVersion = idVer
	r.decodedSnapshot = true
	r.diskCacheVersion = cache.Version
	if cache.Version == usageDiskCacheVersion && len(cache.ScannedMtimes) > 0 {
		r.diskCacheMtimes = maps.Clone(cache.ScannedMtimes)
	} else {
		r.diskCacheMtimes = nil
	}
	r.diskCacheFileInfo = fi
	return entries, nil
}

// 启动预热的明细可能有数十 MiB。复用单个会话的解码缓冲，直接生成只读明细。
func (r *UsageRepository) readUsageCache(work usageWork, file io.Reader, size int64) (UsageDiskCacheFile, []ParsedEntry, int, error) {
	var meta UsageDiskCacheFile
	count := 0
	entries := []ParsedEntry{}
	conversations := jsonv2.UnmarshalFromFunc(func(in *jsontext.Decoder, _ *[]RawConversation) error {
		token, err := in.ReadToken()
		if err != nil {
			return err
		}
		count = 0
		entries = entries[:0]
		if token.Kind() == 'n' {
			return nil
		}
		if token.Kind() != '[' {
			return fmt.Errorf("expected an array of conversations")
		}
		var conv RawConversation
		for in.PeekKind() != ']' {
			if err := work.checkpoint(count, 128); err != nil {
				return err
			}
			if err := jsonv2.UnmarshalDecode(in, &conv); err != nil {
				return err
			}
			if cap(entries) == 0 && len(conv.Entries) > 0 {
				// 常见每条约 0.5 KiB。仅预分配容量，过大或稀疏文件仍按实际条数增长。
				entries = make([]ParsedEntry, 0, min(size/512, 1<<17))
			}
			entries = r.appendUsageEntries(entries, conv)
			count++
			clear(conv.Entries)
			conv = RawConversation{Entries: conv.Entries[:0]}
		}
		_, err = in.ReadToken()
		return err
	})
	// 保留原字段规则，跳过 v1 的整份预读校验。完整解码并检查 EOF 后才发布。
	err := jsonv2.UnmarshalRead(file, &meta, json.DefaultOptionsV1(), json.ReportErrorsWithLegacySemantics(false), jsonv2.WithUnmarshalers(conversations))
	if err != nil {
		return UsageDiskCacheFile{}, nil, 0, err
	}
	// 兼容 version 位于 conversations 之后的旧文件。
	if meta.Version < usageDiskCacheVersion {
		for i := range entries {
			if err := work.checkpoint(i, usageAggregationBatch); err != nil {
				return UsageDiskCacheFile{}, nil, 0, err
			}
			entries[i].UsageIncomplete = true
		}
	}
	return meta, entries, count, nil
}

func (r *UsageRepository) appendUsageEntries(entries []ParsedEntry, conv RawConversation) []ParsedEntry {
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
			entry.diskUncertain = entry.IdentityUncertain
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
		normalizeUsageCounts(&entry)
		entries = append(entries, entry)
	}
	return entries
}
