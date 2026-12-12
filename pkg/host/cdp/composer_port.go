package cdp

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type hudPortOwnerCacheEntry struct {
	owned     bool
	expiresAt time.Time
}

const (
	hudPortOwnerCacheTTL = 20 * time.Second
	hudPortOwnerCacheMax = 64
)

var (
	hudPortOwnerCacheMu sync.Mutex
	hudPortOwnerCache   = make(map[string]hudPortOwnerCacheEntry)
)

// ownsHostComposerPort 校验给定本地端口是否确由目标宿主的受信任语言服务或 App 主进程监听。
// Composer 端口由宿主动态分配，不能拿调试端口或任意本地预览端口代替。
func ownsHostComposerPort(ctx context.Context, hostType model.HostType, port int) bool {
	if port <= 0 {
		return false
	}
	key := fmt.Sprintf("%s:%d", hostType, port)
	now := time.Now()

	hudPortOwnerCacheMu.Lock()
	if entry, ok := hudPortOwnerCache[key]; ok && now.Before(entry.expiresAt) {
		hudPortOwnerCacheMu.Unlock()
		return entry.owned
	}
	hudPortOwnerCacheMu.Unlock()

	owned := ownsHostComposerPortWith(ctx, hostType, port, nil, nil)
	if ctx != nil && ctx.Err() != nil {
		return owned
	}

	hudPortOwnerCacheMu.Lock()
	if len(hudPortOwnerCache) >= hudPortOwnerCacheMax {
		for k, v := range hudPortOwnerCache {
			if !now.Before(v.expiresAt) {
				delete(hudPortOwnerCache, k)
			}
		}
		if len(hudPortOwnerCache) >= hudPortOwnerCacheMax {
			clear(hudPortOwnerCache)
		}
	}
	hudPortOwnerCache[key] = hudPortOwnerCacheEntry{
		owned:     owned,
		expiresAt: now.Add(hudPortOwnerCacheTTL),
	}
	hudPortOwnerCacheMu.Unlock()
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
