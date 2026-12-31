package usage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const (
	usageLogBatch         = 1024
	usageAggregationBatch = 4096
	usageHistoricalTTL    = 5 * time.Minute
	usageDynamicTTL       = 10 * time.Second
	usageScanInterval     = 60 * time.Second
	usageRawIdle          = usageScanInterval // 一个扫描周期无人查阅即释放明细，保留汇总和增量检查点。
	usageSummaryIdle      = 5 * time.Minute
	usageQueryMaxEntries  = 8
	usageQueryMaxBytes    = 2 << 20
	// Conservatively includes entry/slice headers and allocator overhead. Payload
	// capacity and the owned key bytes are counted separately.
	usageQueryOverhead = 1024
)

var errUsageRepositoryClosed = errors.New("usage repository is closed")

type usageQueryEntry struct {
	key        string
	data       []byte
	expires    time.Time
	used       uint64
	bytes      int
	historical bool
}

// Protected by UsageRepository.queryMu. Only serialized summaries are retained:
// no caller-owned slices, raw-entry strings or price snapshots survive a query.
type usageQueryState struct {
	closed                  bool
	entries                 []usageQueryEntry
	bytes                   int
	sequence                uint64
	activityVersion         uint64
	activityPurgeEpoch      uint64
	identityVersion         uint64
	pricingRevision         string
	fileKnown               bool
	fileInfo                os.FileInfo
	lastScan, rawUsed, used time.Time
	timer                   *time.Timer
	generation              uint64
}

// usageWork 只在单次查询及它派生的读取任务内使用，不把页面上下文保存进仓储。
type usageWork struct {
	ctx   context.Context
	yield func(context.Context) error
}

func (w usageWork) checkpoint(index, batch int) error {
	if index == 0 || index%batch != 0 {
		return w.ctx.Err()
	}
	return w.pause()
}

func (w usageWork) pause() error {
	if err := w.ctx.Err(); err != nil {
		return err
	}
	if w.yield != nil {
		return w.yield(w.ctx)
	}
	runtime.Gosched()
	return w.ctx.Err()
}

// QueryUsageStatsWithPricing reuses bounded, short-lived summaries. Unlike the
// existing Get methods, ordinary misses may reuse committed host data for 60s.
// force clears all summaries before attempting a real scan; failures never cache
// a result. The supplied pricing revision is fixed for the entire query.
func (r *UsageRepository) QueryUsageStatsWithPricing(kind string, custom *model.CustomDateRange, filters *model.UsageFilter, pricing *store.PricingCatalog, force bool) (*model.UsageStats, error) {
	mode := model.UsageCached
	if force {
		mode = model.UsageManualRefresh
	}
	return r.QueryUsageStatsContext(context.Background(), kind, custom, filters, pricing, mode, nil)
}

// QueryUsageStatsContext 在未命中缓存时按调用方的后台预算执行，取消不发布半份扫描或汇总。
func (r *UsageRepository) QueryUsageStatsContext(ctx context.Context, kind string, custom *model.CustomDateRange, filters *model.UsageFilter, pricing *store.PricingCatalog, mode model.UsageRefresh, yield func(context.Context) error) (*model.UsageStats, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.queryMu.Lock()
	defer r.queryMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r.query.closed {
		return nil, errUsageRepositoryClosed
	}
	work := usageWork{ctx: ctx, yield: yield}
	r.invalidateChangedSourcesLocked()
	defer r.scheduleUsageCleanupLocked()
	if mode == model.UsageManualRefresh {
		r.clearUsageQueriesLocked()
	}
	if pricing == nil {
		r.clearUsageQueriesLocked()
		return nil, errors.New("usage pricing snapshot is required")
	}
	pricing = pricing.Snapshot()
	now := time.Now()
	r.expireUsageIdleLocked(now)
	r.query.used = now
	if revision := pricing.Revision(); r.query.pricingRevision != revision {
		r.clearUsageQueriesLocked()
		r.query.pricingRevision = revision
	}
	return r.queryUsageRangeLocked(work, kind, custom, filters, pricing, mode != model.UsageCached, now)
}

func (r *UsageRepository) invalidateChangedSourcesLocked() {
	if r.activityStore != nil {
		// 历史裁剪/清空需全量失效；常规新对话写入仅失效动态窗口，保留已完成的历史窗口汇总。
		purgeEpoch := r.activityStore.PurgeEpoch()
		version := r.activityStore.Version()
		if purgeEpoch != r.query.activityPurgeEpoch {
			r.clearUsageQueriesLocked()
			r.query.activityPurgeEpoch = purgeEpoch
			r.query.activityVersion = version
		} else if version != r.query.activityVersion {
			r.clearDynamicUsageQueriesLocked()
			r.query.activityVersion = version
		}
	}
	if idVer := r.identities.IdentityRevision(); idVer != r.query.identityVersion {
		r.clearUsageQueriesLocked()
		r.query.identityVersion = idVer
	}
}

func (r *UsageRepository) queryUsageRangeLocked(work usageWork, kind string, custom *model.CustomDateRange, filters *model.UsageFilter, pricing *store.PricingCatalog, force bool, now time.Time) (*model.UsageStats, error) {
	if err := r.checkUsageCacheFileLocked(); err != nil {
		return nil, err
	}
	start, end, valid := store.UsageTimeRange(kind, custom, now)
	if !valid {
		return emptyUsageStats(r.GetExchangeRate(), pricing.Revision()), nil
	}
	key, ttl := usageQueryKey(kind, custom, filters, pricing.Revision(), now, start, end)
	for i := 0; i < len(r.query.entries); {
		entry := &r.query.entries[i]
		if !now.Before(entry.expires) {
			r.removeUsageQueryLocked(i)
			continue
		}
		if entry.key == key {
			// 自动刷新只替换当前筛选项。宿主快照变更仍由文件检查统一失效。
			if force {
				r.removeUsageQueryLocked(i)
				break
			}
			var stats model.UsageStats
			if err := json.Unmarshal(entry.data, &stats); err != nil {
				r.removeUsageQueryLocked(i)
				break
			}
			r.query.sequence++
			entry.used = r.query.sequence
			// FX is presentation-only; changing it must not re-read all usage.
			stats.CnyRate = r.GetExchangeRate()
			return &stats, nil
		}
		i++
	}
	if force || r.query.lastScan.IsZero() || now.Sub(r.query.lastScan) >= usageScanInterval {
		if _, _, err := r.scanHostConversationsLocked(work); err != nil {
			return nil, fmt.Errorf("refresh usage cache: %w", err)
		}
	}
	if err := r.checkUsageCacheFileLocked(); err != nil {
		return nil, err
	}
	before := r.query.fileInfo
	stats, err := r.aggregateUsageStatsLocked(work, start, end, now.Location(), kind, filters, pricing)
	if err != nil {
		return nil, err
	}
	if err := r.checkUsageCacheFileLocked(); err != nil {
		return nil, err
	}
	if err := work.ctx.Err(); err != nil {
		return nil, err
	}
	// An external atomic writer may replace the source during aggregation. Return
	// the query's result, but do not label it as a summary of the newer file.
	if !r.query.lastScan.IsZero() && sameUsageCacheFile(before, r.query.fileInfo) {
		r.storeUsageQueryEntryLocked(key, stats, usageQueryExpiry(now, r.query.lastScan, ttl), ttl == usageHistoricalTTL)
	}
	return stats, nil
}

func usageQueryKey(kind string, custom *model.CustomDateRange, filters *model.UsageFilter, revision string, now time.Time, start, end int64) (string, time.Duration) {
	matcher := newUsageFilterMatcher(filters)
	var sources []string
	if !matcher.allowAllSources {
		for source := range matcher.sources {
			sources = append(sources, source)
		}
		slices.Sort(sources)
	}
	var models []string
	if !matcher.allowAllModels {
		for modelKey := range matcher.models {
			models = append(models, modelKey)
		}
		slices.Sort(models)
	}
	fixed := kind == "custom" && custom != nil && !custom.FollowNow && strings.TrimSpace(custom.EndDate) != ""
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	ttl := usageDynamicTTL
	if fixed && end < today.UnixMilli() {
		ttl = usageHistoricalTTL
	}
	if !fixed {
		end = 0
		if kind != "custom" {
			start = 0
		}
	}
	switch kind {
	case "1d", "24h":
		kind = "24h"
	case "today", "custom", "14d", "30d":
	default:
		kind = "7d"
	}
	zone, offset := now.Zone()
	// Calendar/zone changes invalidate even stable rolling-window keys. Actual
	// milliseconds are retained only for fixed bounds (and custom fixed starts).
	encoded, _ := json.Marshal(struct {
		Kind, Location, Zone, Day, Revision string
		Sources, Models                     []string
		Start, End                          int64
		Offset                              int
		Fixed                               bool
	}{
		Kind: kind, Models: models, Sources: sources,
		Location: now.Location().String(), Zone: zone, Offset: offset,
		Day: now.Format("2006-01-02"), Revision: revision,
		Start: start, End: end, Fixed: fixed,
	})
	return string(encoded), ttl
}

// Match the aggregator's EqualFold semantics, including non-ASCII model IDs.
func usageModelFilterKey(model string) string {
	return strings.Map(func(r rune) rune {
		canonical := r
		for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
			if next < canonical {
				canonical = next
			}
		}
		return canonical
	}, model)
}

// Reusing a recent scan must not add its age to another full historical TTL.
// Dynamic summaries likewise stop at the next scan deadline, rather than hiding
// host updates for an additional 10s after the 60s scan interval.
func usageQueryExpiry(now, lastScan time.Time, ttl time.Duration) time.Time {
	expires := now.Add(ttl)
	sourceTTL := usageScanInterval
	if ttl == usageHistoricalTTL {
		sourceTTL = ttl
	}
	if deadline := lastScan.Add(sourceTTL); !lastScan.IsZero() && deadline.Before(expires) {
		expires = deadline
	}
	return expires
}

func sameUsageCacheFile(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

// The committed cache is atomically replaced, so identity + mtime + size acts
// as its version without decoding it on a summary hit.
func (r *UsageRepository) checkUsageCacheFileLocked() error {
	info, err := os.Stat(r.paths.DeepStatsCacheFile())
	if err != nil && !os.IsNotExist(err) {
		r.clearUsageQueriesLocked()
		return fmt.Errorf("stat usage cache: %w", err)
	}
	if r.query.fileKnown && !sameUsageCacheFile(info, r.query.fileInfo) {
		r.clearUsageQueriesLocked()
	}
	if os.IsNotExist(err) {
		r.mu.RLock()
		hadCommittedFile := r.diskCacheFileInfo != nil
		r.mu.RUnlock()
		if r.query.fileInfo != nil || hadCommittedFile {
			// Missing raw data cannot be refreshed from an absent snapshot. This
			// also covers a cache first loaded by a legacy strong query.
			r.clearUsageQueriesLocked()
			r.query.lastScan = time.Time{}
		}
	}
	r.query.fileKnown, r.query.fileInfo = true, info
	return nil
}

func (r *UsageRepository) clearUsageQueriesLocked() {
	r.query.entries = nil
	r.query.bytes = 0
}

func (r *UsageRepository) clearDynamicUsageQueriesLocked() {
	for i := 0; i < len(r.query.entries); {
		if !r.query.entries[i].historical {
			r.removeUsageQueryLocked(i)
			continue
		}
		i++
	}
}

func (r *UsageRepository) removeUsageQueryLocked(i int) {
	entries := r.query.entries
	r.query.bytes -= entries[i].bytes
	last := len(entries) - 1
	entries[i] = entries[last]
	entries[last] = usageQueryEntry{}
	r.query.entries = entries[:last]
}

func (r *UsageRepository) storeUsageQueryLocked(key string, stats *model.UsageStats, expires time.Time) {
	r.storeUsageQueryEntryLocked(key, stats, expires, false)
}

func (r *UsageRepository) storeUsageQueryEntryLocked(key string, stats *model.UsageStats, expires time.Time, historical bool) {
	data, err := json.Marshal(stats)
	if err != nil {
		return
	}
	size := len(key) + cap(data) + usageQueryOverhead
	if size > usageQueryMaxBytes {
		return
	}
	for len(r.query.entries) >= usageQueryMaxEntries || r.query.bytes+size > usageQueryMaxBytes {
		oldest := 0
		for i := range r.query.entries {
			if r.query.entries[i].used < r.query.entries[oldest].used {
				oldest = i
			}
		}
		r.removeUsageQueryLocked(oldest)
	}
	r.query.sequence++
	r.query.entries = append(r.query.entries, usageQueryEntry{key, data, expires, r.query.sequence, size, historical})
	r.query.bytes += size
}

func (r *UsageRepository) touchUsageRawLocked() {
	r.mu.RLock()
	loaded := r.cachedEntries != nil
	r.mu.RUnlock()
	if loaded {
		r.query.rawUsed = time.Now()
	}
}

func (r *UsageRepository) expireUsageIdleLocked(now time.Time) {
	if !r.query.rawUsed.IsZero() && !now.Before(r.query.rawUsed.Add(usageRawIdle)) {
		r.mu.Lock()
		r.cachedEntries = nil
		r.mu.Unlock()
		r.query.rawUsed = time.Time{}
		// Keep file metadata and scannedMtimes: committed data can be reloaded
		// without reparsing unchanged conversations.
	}
	if !r.query.used.IsZero() && !now.Before(r.query.used.Add(usageSummaryIdle)) {
		r.clearUsageQueriesLocked()
	}
}

func (r *UsageRepository) stopUsageCleanupLocked() {
	r.query.generation++
	if r.query.timer != nil {
		r.query.timer.Stop()
		r.query.timer = nil
	}
}

func (r *UsageRepository) scheduleUsageCleanupLocked() {
	r.stopUsageCleanupLocked()
	if r.query.closed {
		return
	}
	var next time.Time
	if !r.query.rawUsed.IsZero() {
		next = r.query.rawUsed.Add(usageRawIdle)
	}
	if len(r.query.entries) > 0 {
		summary := r.query.used.Add(usageSummaryIdle)
		if next.IsZero() || summary.Before(next) {
			next = summary
		}
	}
	if next.IsZero() {
		return
	}
	generation := r.query.generation
	r.query.timer = time.AfterFunc(time.Until(next), func() { r.runUsageCleanup(generation) })
}

func (r *UsageRepository) runUsageCleanup(generation uint64) {
	r.queryMu.Lock()
	defer r.queryMu.Unlock()
	if r.query.closed || r.query.generation != generation {
		return
	}
	r.expireUsageIdleLocked(time.Now())
	r.scheduleUsageCleanupLocked()
}
