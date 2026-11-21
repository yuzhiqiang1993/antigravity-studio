package service

import (
	"context"
	"slices"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// hostSupervisor 收口宿主监测器、自动重放/对账句柄及最新观测到的宿主状态快照。
type hostSupervisor struct {
	mu             sync.Mutex
	watcher        *host.HostWatcher
	watcherCancel  context.CancelFunc
	reapplyDone    chan struct{}
	reconcilerStop chan struct{}
	reconcilerDone chan struct{}

	observedMu    sync.RWMutex
	observedHosts []model.HostDetailedStatus
}

func (h *hostSupervisor) setObserved(hosts []model.HostDetailedStatus) []model.HostDetailedStatus {
	cloned := slices.Clone(hosts)
	h.observedMu.Lock()
	h.observedHosts = cloned
	h.observedMu.Unlock()
	return cloned
}

func (h *hostSupervisor) mergeObserved(changed []model.HostDetailedStatus) {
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

func (h *hostSupervisor) observedSnapshot() []model.HostDetailedStatus {
	h.observedMu.RLock()
	defer h.observedMu.RUnlock()
	return slices.Clone(h.observedHosts)
}
