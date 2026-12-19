package sessionstate

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type catalogScanFlight struct {
	done       chan struct{}
	result     []model.SessionItem
	incomplete bool
}

type titleGenerationFlight struct {
	key    string
	done   chan struct{}
	titles []string
	err    error
}

type tokenStatsFlight struct {
	ver    uint64
	done   chan struct{}
	result map[string]store.SessionTokenStats
	ok     bool
}

type subagentMarkerCacheEntry struct {
	mtimeNano int64
	size      int64
	hasMarker bool
}

const (
	maxTitleConcurrentRequests   = 2
	sessionTitlePositiveCacheTTL = 5 * time.Second
	sessionTitleNegativeCacheTTL = 2 * time.Second
	sessionTitleMaxCacheEntries  = 2048
	maxSubagentMarkerCacheSize   = 16384
)

type cachedSessionTitle struct {
	title     string
	expiresAt time.Time
}

// SessionCoordinator 收口实例级会话标题缓存、状态引用缓存、Token 统计缓存与标题生成并发控制。
type SessionCoordinator struct {
	readerOnce sync.Once
	reader     *session.Reader

	titleCacheMu sync.Mutex
	titleCache   map[string]cachedSessionTitle
	TitleNowFunc func() time.Time

	StateRefCache      statedb.StateRefCache
	CLIHistoryRefCache session.CLIHistoryRefCache

	subagentMarkerMu    sync.RWMutex
	subagentMarkerCache map[string]subagentMarkerCacheEntry

	tokenStatsMu     sync.Mutex
	tokenStatsVer    uint64
	tokenStatsLoaded bool
	tokenStatsCached map[string]store.SessionTokenStats
	tokenStatsFlight *tokenStatsFlight

	titleRunMu          sync.Mutex
	titleInFlightSem    chan struct{}
	titleActiveSessions map[string]*titleGenerationFlight

	catalogMu     sync.Mutex
	catalogFlight *catalogScanFlight
}

// Reader 在同一服务的列表、标题解析和 HUD 之间共享读取状态。
func (c *SessionCoordinator) Reader() *session.Reader {
	c.readerOnce.Do(func() { c.reader = session.NewReader() })
	return c.reader
}

// RunCatalogScanCoalesced 合并同一服务实例上并发的在途目录扫描，避免多路调用叠加读盘；
// 不缓存已完成结果，确保串行调用始终反映最新磁盘状态。
func (c *SessionCoordinator) RunCatalogScanCoalesced(fn func() ([]model.SessionItem, bool)) ([]model.SessionItem, bool) {
	if c == nil {
		return fn()
	}
	c.catalogMu.Lock()
	if f := c.catalogFlight; f != nil {
		c.catalogMu.Unlock()
		<-f.done
		return f.result, f.incomplete
	}
	f := &catalogScanFlight{done: make(chan struct{})}
	c.catalogFlight = f
	c.catalogMu.Unlock()

	defer func() {
		c.catalogMu.Lock()
		if c.catalogFlight == f {
			c.catalogFlight = nil
		}
		c.catalogMu.Unlock()
		close(f.done)
	}()

	res, incomplete := fn()
	f.result = res
	f.incomplete = incomplete
	return res, incomplete
}

func (c *SessionCoordinator) Now() time.Time {
	if c.TitleNowFunc != nil {
		return c.TitleNowFunc()
	}
	return time.Now()
}

func (c *SessionCoordinator) InvalidateTitles(sessionIDs ...string) {
	c.titleCacheMu.Lock()
	defer c.titleCacheMu.Unlock()
	if c.titleCache == nil {
		return
	}
	if len(sessionIDs) == 0 {
		clear(c.titleCache)
		return
	}
	for _, id := range sessionIDs {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			delete(c.titleCache, trimmed)
		}
	}
}

func (c *SessionCoordinator) ClearWorkspaceState() {
	c.StateRefCache.Clear()
	c.CLIHistoryRefCache.Clear()
}

func (c *SessionCoordinator) TranscriptHasSubagentMarker(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() || fi.Size() <= 0 {
		return false
	}
	mtimeNano := fi.ModTime().UnixNano()
	size := fi.Size()

	c.subagentMarkerMu.RLock()
	if c.subagentMarkerCache != nil {
		if cached, ok := c.subagentMarkerCache[path]; ok && cached.mtimeNano == mtimeNano && cached.size == size {
			c.subagentMarkerMu.RUnlock()
			return cached.hasMarker
		}
	}
	c.subagentMarkerMu.RUnlock()

	hasMarker := session.TranscriptHasSubagentMarkerFile(path)

	c.subagentMarkerMu.Lock()
	if c.subagentMarkerCache == nil {
		c.subagentMarkerCache = make(map[string]subagentMarkerCacheEntry)
	}
	if _, exists := c.subagentMarkerCache[path]; !exists && len(c.subagentMarkerCache) >= maxSubagentMarkerCacheSize {
		evict := max(1, len(c.subagentMarkerCache)/8)
		for k := range c.subagentMarkerCache {
			delete(c.subagentMarkerCache, k)
			evict--
			if evict <= 0 {
				break
			}
		}
	}
	c.subagentMarkerCache[path] = subagentMarkerCacheEntry{
		mtimeNano: mtimeNano,
		size:      size,
		hasMarker: hasMarker,
	}
	c.subagentMarkerMu.Unlock()
	return hasMarker
}

func (c *SessionCoordinator) QuerySessionTokenStats(activityStore *store.ActivityStore) map[string]store.SessionTokenStats {
	if activityStore == nil {
		return map[string]store.SessionTokenStats{}
	}
	for {
		ver := activityStore.Version()

		c.tokenStatsMu.Lock()
		if c.tokenStatsLoaded && c.tokenStatsVer == ver && c.tokenStatsCached != nil {
			cp := maps.Clone(c.tokenStatsCached)
			c.tokenStatsMu.Unlock()
			return cp
		}
		if f := c.tokenStatsFlight; f != nil {
			c.tokenStatsMu.Unlock()
			<-f.done
			if f.ok && f.ver == ver {
				return maps.Clone(f.result)
			}
			continue
		}
		f := &tokenStatsFlight{ver: ver, done: make(chan struct{})}
		c.tokenStatsFlight = f
		c.tokenStatsMu.Unlock()

		aggregated, err := activityStore.QuerySessionTokenStats()
		if err == nil && aggregated == nil {
			aggregated = map[string]store.SessionTokenStats{}
		}

		c.tokenStatsMu.Lock()
		if err == nil {
			f.result = aggregated
			f.ok = true
			c.tokenStatsVer = ver
			c.tokenStatsLoaded = true
			c.tokenStatsCached = maps.Clone(aggregated)
		}
		if c.tokenStatsFlight == f {
			c.tokenStatsFlight = nil
		}
		c.tokenStatsMu.Unlock()
		close(f.done)

		if err != nil {
			return map[string]store.SessionTokenStats{}
		}
		return aggregated
	}
}

func (c *SessionCoordinator) RunTitleGeneration(
	ctx context.Context,
	sessionID string,
	requestKey string,
	fn func() ([]string, error),
) ([]string, error) {
	trimmed := strings.TrimSpace(sessionID)
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		c.titleRunMu.Lock()
		if c.titleInFlightSem == nil {
			c.titleInFlightSem = make(chan struct{}, maxTitleConcurrentRequests)
		}
		if c.titleActiveSessions == nil {
			c.titleActiveSessions = make(map[string]*titleGenerationFlight)
		}
		if trimmed != "" {
			if active := c.titleActiveSessions[trimmed]; active != nil {
				sameKey := requestKey != "" && active.key == requestKey
				c.titleRunMu.Unlock()
				select {
				case <-active.done:
					if sameKey && shouldReuseTitleFlightResult(ctx, active.err) {
						return slices.Clone(active.titles), active.err
					}
					continue
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
		}
		flight := &titleGenerationFlight{key: requestKey, done: make(chan struct{})}
		if trimmed != "" {
			c.titleActiveSessions[trimmed] = flight
		}
		sem := c.titleInFlightSem
		c.titleRunMu.Unlock()
		return c.executeTitleFlight(ctx, trimmed, sem, flight, fn)
	}
}

func shouldReuseTitleFlightResult(ctx context.Context, flightErr error) bool {
	if flightErr == nil || ctx.Err() != nil {
		return true
	}
	return !errors.Is(flightErr, context.Canceled) && !errors.Is(flightErr, context.DeadlineExceeded)
}

func (c *SessionCoordinator) executeTitleFlight(
	ctx context.Context,
	sessionID string,
	sem chan struct{},
	flight *titleGenerationFlight,
	fn func() ([]string, error),
) ([]string, error) {
	finish := func(titles []string, err error) ([]string, error) {
		flight.titles = slices.Clone(titles)
		flight.err = err
		c.titleRunMu.Lock()
		if sessionID != "" && c.titleActiveSessions[sessionID] == flight {
			delete(c.titleActiveSessions, sessionID)
		}
		close(flight.done)
		c.titleRunMu.Unlock()
		return slices.Clone(titles), err
	}

	select {
	case sem <- struct{}{}:
	case <-ctx.Done():
		return finish(nil, ctx.Err())
	}

	releasedSem := false
	releaseSem := func() {
		if !releasedSem {
			releasedSem = true
			<-sem
		}
	}
	defer func() {
		releaseSem()
		if r := recover(); r != nil {
			_, _ = finish(nil, fmt.Errorf("panic: %v", r))
			panic(r)
		}
	}()

	titles, err := fn()
	releaseSem()
	return finish(titles, err)
}

func (c *SessionCoordinator) TrimMemory() {
	c.ClearWorkspaceState()
	c.InvalidateTitles()

	c.subagentMarkerMu.Lock()
	if c.subagentMarkerCache != nil {
		clear(c.subagentMarkerCache)
	}
	c.subagentMarkerMu.Unlock()

	c.tokenStatsMu.Lock()
	c.tokenStatsLoaded = false
	c.tokenStatsCached = nil
	c.tokenStatsMu.Unlock()
}

// CollectUncachedTitleIDs 收集尚未命中有效期缓存的会话 ID，已命中的直接写入 result。
func (c *SessionCoordinator) CollectUncachedTitleIDs(requests, result map[string]string, now time.Time) []string {
	uncached := make([]string, 0, len(requests))
	seen := make(map[string]bool, len(requests))

	c.titleCacheMu.Lock()
	defer c.titleCacheMu.Unlock()
	if c.titleCache == nil {
		c.titleCache = make(map[string]cachedSessionTitle)
	}
	for id := range requests {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if entry, ok := c.titleCache[id]; ok && now.Before(entry.expiresAt) {
			if entry.title != "" {
				result[id] = entry.title
			}
			continue
		}
		uncached = append(uncached, id)
	}
	return uncached
}

// GetCachedTitle 查询单条仍在有效期内的会话标题缓存。
func (c *SessionCoordinator) GetCachedTitle(id string, now time.Time) (string, bool) {
	c.titleCacheMu.Lock()
	defer c.titleCacheMu.Unlock()
	if entry, ok := c.titleCache[id]; ok && now.Before(entry.expiresAt) {
		return entry.title, true
	}
	return "", false
}

// StoreCachedSessionTitles 将批量查询到的会话标题写入短时正/负向缓存。
func (c *SessionCoordinator) StoreCachedSessionTitles(ids []string, titles map[string]string, now time.Time) {
	c.titleCacheMu.Lock()
	defer c.titleCacheMu.Unlock()
	if c.titleCache == nil {
		c.titleCache = make(map[string]cachedSessionTitle)
	}
	if len(c.titleCache) > sessionTitleMaxCacheEntries {
		for k, entry := range c.titleCache {
			if !now.Before(entry.expiresAt) {
				delete(c.titleCache, k)
			}
		}
		if len(c.titleCache) > sessionTitleMaxCacheEntries {
			clear(c.titleCache)
		}
	}
	for _, id := range ids {
		title := strings.TrimSpace(titles[id])
		ttl := sessionTitleNegativeCacheTTL
		if title != "" {
			ttl = sessionTitlePositiveCacheTTL
		}
		c.titleCache[id] = cachedSessionTitle{
			title:     title,
			expiresAt: now.Add(ttl),
		}
	}
}
