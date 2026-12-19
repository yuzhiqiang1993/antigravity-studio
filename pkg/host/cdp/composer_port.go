package cdp

import (
	"context"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type hudPortOwnerCacheEntry struct {
	owned     bool
	expiresAt time.Time
}

const (
	hudPortOwnerCacheTTL = 20 * time.Second
	hudPortOwnerCacheMax = 64
)

type composerPortKey struct {
	host model.HostType
	port int
}

type composerPortOwners struct {
	mu      sync.Mutex
	entries map[composerPortKey]hudPortOwnerCacheEntry
}

// ownsHostComposerPort 校验给定本地端口是否确由目标宿主的受信任语言服务或 App 主进程监听。
// Composer 端口由宿主动态分配，不能拿调试端口或任意本地预览端口代替。
func (c *composerPortOwners) ownsHostComposerPort(ctx context.Context, hostType model.HostType, port int) bool {
	if port <= 0 {
		return false
	}
	key := composerPortKey{host: hostType, port: port}
	now := time.Now()

	c.mu.Lock()
	if entry, ok := c.entries[key]; ok && now.Before(entry.expiresAt) {
		c.mu.Unlock()
		return entry.owned
	}
	c.mu.Unlock()

	owned := ownsHostComposerPortWith(ctx, hostType, port, nil, nil)
	if ctx != nil && ctx.Err() != nil {
		return owned
	}

	c.mu.Lock()
	if len(c.entries) >= hudPortOwnerCacheMax {
		for k, v := range c.entries {
			if !now.Before(v.expiresAt) {
				delete(c.entries, k)
			}
		}
		if len(c.entries) >= hudPortOwnerCacheMax {
			clear(c.entries)
		}
	}
	if c.entries == nil {
		c.entries = make(map[composerPortKey]hudPortOwnerCacheEntry)
	}
	c.entries[key] = hudPortOwnerCacheEntry{
		owned:     owned,
		expiresAt: now.Add(hudPortOwnerCacheTTL),
	}
	c.mu.Unlock()
	return owned
}

func ownsHostComposerPortWith(
	ctx context.Context,
	hostType model.HostType,
	port int,
	scan func(context.Context) ([]host.ProcessSnapshot, error),
	findPorts func(context.Context, int) ([]int, error),
) bool {
	if scan == nil {
		scan = host.NewProcessProbe().ScanProcesses
	}
	if findPorts == nil {
		findPorts = host.DiscoverListeningPorts
	}
	processes, err := scan(ctx)
	if err != nil {
		return false
	}
	for _, p := range host.ResolveProcessAncestry(processes) {
		if !host.IsTrustedComposerOwner(hostType, p) {
			continue
		}
		if ports, err := findPorts(ctx, p.PID); err == nil && host.ContainsPort(ports, port) {
			return true
		}
	}
	return false
}
