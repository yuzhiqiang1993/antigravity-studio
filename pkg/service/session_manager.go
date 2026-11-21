package service

import (
	"strings"
	"sync"
	"time"
)

// sessionCoordinator 收口实例级会话标题缓存与工作区状态缓存（替代包级全局缓存，接入内存修剪）。
type sessionCoordinator struct {
	titleCacheMu sync.Mutex
	titleCache   map[string]cachedSessionTitle
	titleNowFunc func() time.Time

	workspaceStateMu    sync.RWMutex
	workspaceStateCache map[string]workspaceStateCacheEntry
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

func (c *sessionCoordinator) getWorkspaceState(path string) (workspaceStateCacheEntry, bool) {
	c.workspaceStateMu.RLock()
	defer c.workspaceStateMu.RUnlock()
	if c.workspaceStateCache == nil {
		return workspaceStateCacheEntry{}, false
	}
	entry, ok := c.workspaceStateCache[path]
	return entry, ok
}

func (c *sessionCoordinator) putWorkspaceState(path string, entry workspaceStateCacheEntry) {
	c.workspaceStateMu.Lock()
	if c.workspaceStateCache == nil {
		c.workspaceStateCache = make(map[string]workspaceStateCacheEntry)
	}
	if len(c.workspaceStateCache) > 4096 {
		clear(c.workspaceStateCache)
	}
	c.workspaceStateCache[path] = entry
	c.workspaceStateMu.Unlock()
}

func (c *sessionCoordinator) clearWorkspaceState() {
	c.workspaceStateMu.Lock()
	if c.workspaceStateCache != nil {
		clear(c.workspaceStateCache)
	}
	c.workspaceStateMu.Unlock()
}

func (c *sessionCoordinator) trimMemory() {
	c.clearWorkspaceState()
	c.invalidateTitles()
}
