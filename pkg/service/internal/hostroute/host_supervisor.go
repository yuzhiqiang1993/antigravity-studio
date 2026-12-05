package hostroute

import (
	"context"
	"slices"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// HostSupervisor 收口宿主监测器、自动重放/对账句柄及最新观测到的宿主状态快照。
type HostSupervisor struct {
	Mu             sync.Mutex
	Watcher        *host.HostWatcher
	WatcherCancel  context.CancelFunc
	ReapplyDone    chan struct{}
	ReconcilerStop chan struct{}
	ReconcilerDone chan struct{}

	observedMu    sync.RWMutex
	observedHosts []model.HostDetailedStatus
}

// SetObserved 覆盖最新观测到的宿主状态快照，并返回克隆切片。
func (h *HostSupervisor) SetObserved(hosts []model.HostDetailedStatus) []model.HostDetailedStatus {
	cloned := slices.Clone(hosts)
	h.observedMu.Lock()
	h.observedHosts = cloned
	h.observedMu.Unlock()
	return cloned
}

// MergeObserved 将增量变化的宿主状态合并入当前观测快照。
func (h *HostSupervisor) MergeObserved(changed []model.HostDetailedStatus) {
	h.observedMu.Lock()
	merged := slices.Clone(h.observedHosts)
	for _, item := range changed {
		norm := model.NormalizeOfficialCatalogHostType(item.Type)
		if norm == "" {
			continue
		}
		replaced := false
		for i := range merged {
			if model.NormalizeOfficialCatalogHostType(merged[i].Type) == norm {
				merged[i] = item
				replaced = true
				break
			}
		}
		if !replaced {
			merged = append(merged, item)
		}
	}
	h.observedHosts = merged
	h.observedMu.Unlock()
}

// ObservedSnapshot 返回当前观测到的宿主状态快照副本。
func (h *HostSupervisor) ObservedSnapshot() []model.HostDetailedStatus {
	h.observedMu.RLock()
	defer h.observedMu.RUnlock()
	return slices.Clone(h.observedHosts)
}

// WithObserved 在读锁保护下只读访问当前观测到的宿主快照。
func (h *HostSupervisor) WithObserved(fn func([]model.HostDetailedStatus)) {
	if h == nil || fn == nil {
		return
	}
	h.observedMu.RLock()
	defer h.observedMu.RUnlock()
	fn(h.observedHosts)
}
