package service

import (
	"context"
	"fmt"
	"maps"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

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
	titleActiveSessions map[string]bool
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

func (c *sessionCoordinator) acquireTitleSlot(ctx context.Context, sessionID string) (func(), error) {
	trimmed := strings.TrimSpace(sessionID)
	c.titleRunMu.Lock()
	if c.titleInFlightSem == nil {
		c.titleInFlightSem = make(chan struct{}, maxTitleConcurrentRequests)
	}
	if c.titleActiveSessions == nil {
		c.titleActiveSessions = make(map[string]bool)
	}
	if trimmed != "" && c.titleActiveSessions[trimmed] {
		c.titleRunMu.Unlock()
		return nil, fmt.Errorf("会话 %s 正在生成标题，请稍候", trimmed)
	}
	if trimmed != "" {
		c.titleActiveSessions[trimmed] = true
	}
	sem := c.titleInFlightSem
	c.titleRunMu.Unlock()

	releaseSession := func() {
		if trimmed == "" {
			return
		}
		c.titleRunMu.Lock()
		delete(c.titleActiveSessions, trimmed)
		c.titleRunMu.Unlock()
	}

	select {
	case sem <- struct{}{}:
		return func() {
			<-sem
			releaseSession()
		}, nil
	case <-ctx.Done():
		releaseSession()
		return nil, ctx.Err()
	}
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
