package service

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

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

type titleGenerationFlight struct {
	key    string
	done   chan struct{}
	titles []string
	err    error
}

type subagentMarkerCacheEntry struct {
	mtimeNano int64
	size      int64
	hasMarker bool
}

type cliHistoryRefCacheEntry struct {
	mtimeNano  int64
	size       int64
	sessionIDs []string
	invalid    bool
}

const maxTitleConcurrentRequests = 2

// sessionCoordinator 收口实例级会话标题缓存、状态引用缓存、Token 统计缓存与标题生成并发控制。
type sessionCoordinator struct {
	titleCacheMu sync.Mutex
	titleCache   map[string]cachedSessionTitle
	titleNowFunc func() time.Time

	workspaceStateMu    sync.RWMutex
	workspaceStateCache map[string]workspaceStateCacheEntry
	cliHistoryRefCache  map[string]cliHistoryRefCacheEntry

	subagentMarkerMu    sync.RWMutex
	subagentMarkerCache map[string]subagentMarkerCacheEntry

	tokenStatsMu     sync.Mutex
	tokenStatsVer    uint64
	tokenStatsLoaded bool
	tokenStatsCached map[string]store.SessionTokenStats

	titleRunMu          sync.Mutex
	titleInFlightSem    chan struct{}
	titleActiveSessions map[string]*titleGenerationFlight
}

func (c *sessionCoordinator) now() time.Time {
	if c.titleNowFunc != nil {
		return c.titleNowFunc()
	}
	return time.Now()
}

func (c *sessionCoordinator) invalidateTitles(sessionIDs ...string) {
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

func (c *sessionCoordinator) getWorkspaceState(key string) (workspaceStateCacheEntry, bool) {
	c.workspaceStateMu.RLock()
	defer c.workspaceStateMu.RUnlock()
	if c.workspaceStateCache == nil {
		return workspaceStateCacheEntry{}, false
	}
	entry, ok := c.workspaceStateCache[key]
	return entry, ok
}

func (c *sessionCoordinator) putWorkspaceState(key string, entry workspaceStateCacheEntry) {
	c.workspaceStateMu.Lock()
	if c.workspaceStateCache == nil {
		c.workspaceStateCache = make(map[string]workspaceStateCacheEntry)
	}
	if len(c.workspaceStateCache) > 4096 {
		clear(c.workspaceStateCache)
	}
	c.workspaceStateCache[key] = entry
	c.workspaceStateMu.Unlock()
}

func (c *sessionCoordinator) getCLIHistoryRefs(path string) (cliHistoryRefCacheEntry, bool) {
	c.workspaceStateMu.RLock()
	defer c.workspaceStateMu.RUnlock()
	if c.cliHistoryRefCache == nil {
		return cliHistoryRefCacheEntry{}, false
	}
	entry, ok := c.cliHistoryRefCache[path]
	return entry, ok
}

func (c *sessionCoordinator) putCLIHistoryRefs(path string, entry cliHistoryRefCacheEntry) {
	c.workspaceStateMu.Lock()
	if c.cliHistoryRefCache == nil {
		c.cliHistoryRefCache = make(map[string]cliHistoryRefCacheEntry)
	}
	if len(c.cliHistoryRefCache) > 32 {
		clear(c.cliHistoryRefCache)
	}
	c.cliHistoryRefCache[path] = entry
	c.workspaceStateMu.Unlock()
}

func (c *sessionCoordinator) clearWorkspaceState() {
	c.workspaceStateMu.Lock()
	if c.workspaceStateCache != nil {
		clear(c.workspaceStateCache)
	}
	if c.cliHistoryRefCache != nil {
		clear(c.cliHistoryRefCache)
	}
	c.workspaceStateMu.Unlock()
}

func (c *sessionCoordinator) transcriptHasSubagentMarker(path string) bool {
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

	hasMarker := transcriptHasSubagentMarkerFile(path)

	c.subagentMarkerMu.Lock()
	if c.subagentMarkerCache == nil {
		c.subagentMarkerCache = make(map[string]subagentMarkerCacheEntry)
	}
	if len(c.subagentMarkerCache) >= 2048 {
		clear(c.subagentMarkerCache)
	}
	c.subagentMarkerCache[path] = subagentMarkerCacheEntry{
		mtimeNano: mtimeNano,
		size:      size,
		hasMarker: hasMarker,
	}
	c.subagentMarkerMu.Unlock()
	return hasMarker
}

func (c *sessionCoordinator) querySessionTokenStats(activityStore *store.ActivityStore) map[string]store.SessionTokenStats {
	if activityStore == nil {
		return map[string]store.SessionTokenStats{}
	}
	ver := activityStore.Version()

	c.tokenStatsMu.Lock()
	if c.tokenStatsLoaded && c.tokenStatsVer == ver && c.tokenStatsCached != nil {
		cp := maps.Clone(c.tokenStatsCached)
		c.tokenStatsMu.Unlock()
		return cp
	}
	c.tokenStatsMu.Unlock()

	aggregated, err := activityStore.QuerySessionTokenStats()
	if err != nil {
		return map[string]store.SessionTokenStats{}
	}
	if aggregated == nil {
		aggregated = map[string]store.SessionTokenStats{}
	}

	c.tokenStatsMu.Lock()
	c.tokenStatsVer = ver
	c.tokenStatsLoaded = true
	c.tokenStatsCached = maps.Clone(aggregated)
	c.tokenStatsMu.Unlock()
	return aggregated
}

func (c *sessionCoordinator) runTitleGeneration(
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

func (c *sessionCoordinator) executeTitleFlight(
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

func (c *sessionCoordinator) trimMemory() {
	c.clearWorkspaceState()
	c.invalidateTitles()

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
