package hostroute

import (
	"context"
	"slices"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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

// SetObserved 以新切片发布观测结果，不修改在途请求读取的旧快照。
func (h *HostSupervisor) SetObserved(hosts []model.HostDetailedStatus) {
	cloned := slices.Clone(hosts)
	h.observedMu.Lock()
	h.observedHosts = cloned
	h.observedMu.Unlock()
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

// ObservedSnapshot 返回可独立修改的宿主状态列表。
func (h *HostSupervisor) ObservedSnapshot() []model.HostDetailedStatus {
	return slices.Clone(h.ReadOnlyObserved())
}

// ReadOnlyObserved 仅供内部查询。更新与增量合并均发布新切片，调用方不能修改返回值。
func (h *HostSupervisor) ReadOnlyObserved() []model.HostDetailedStatus {
	h.observedMu.RLock()
	defer h.observedMu.RUnlock()
	return h.observedHosts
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
