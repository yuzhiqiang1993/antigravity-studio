package models

import (
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type hostRunSnapshot struct {
	pids  map[int]struct{}
	types map[model.HostType]struct{}
}

var (
	pendingRestartMu sync.Mutex
	pendingRestarts  = map[*service.StudioService]map[string]hostRunSnapshot{}
)

func policyPendingKey(kind, id string) string {
	key := strings.TrimSpace(id)
	if kind != model.CompressionTargetProviderBinding {
		key = strings.ToLower(key)
	}
	return kind + "\x00" + key
}

func snapshotRunningHosts(hosts []model.HostDetailedStatus) hostRunSnapshot {
	snap := hostRunSnapshot{pids: map[int]struct{}{}, types: map[model.HostType]struct{}{}}
	for _, h := range hosts {
		if !h.IsRunning {
			continue
		}
		if len(h.PIDs) > 0 {
			for _, pid := range h.PIDs {
				if pid > 0 {
					snap.pids[pid] = struct{}{}
				}
			}
			continue
		}
		if h.Type != "" {
			snap.types[h.Type] = struct{}{}
		}
	}
	return snap
}

func (s hostRunSnapshot) empty() bool { return len(s.pids) == 0 && len(s.types) == 0 }

func (s hostRunSnapshot) overlaps(current hostRunSnapshot) bool {
	for pid := range s.pids {
		if _, ok := current.pids[pid]; ok {
			return true
		}
	}
	for ht := range s.types {
		if _, ok := current.types[ht]; ok {
			return true
		}
	}
	return false
}

func markPolicyPendingRestart(svc *service.StudioService, kind, id string, hosts []model.HostDetailedStatus) {
	if svc == nil || strings.TrimSpace(id) == "" {
		return
	}
	key, snap := policyPendingKey(kind, id), snapshotRunningHosts(hosts)
	pendingRestartMu.Lock()
	defer pendingRestartMu.Unlock()
	if snap.empty() {
		if entries := pendingRestarts[svc]; entries != nil {
			delete(entries, key)
			if len(entries) == 0 {
				delete(pendingRestarts, svc)
			}
		}
		return
	}
	if pendingRestarts[svc] == nil {
		pendingRestarts[svc] = map[string]hostRunSnapshot{}
	}
	pendingRestarts[svc][key] = snap
}

func reconcilePolicyPendingRestarts(svc *service.StudioService, hosts []model.HostDetailedStatus) map[string]bool {
	if svc == nil {
		return nil
	}
	current := snapshotRunningHosts(hosts)
	pendingRestartMu.Lock()
	defer pendingRestartMu.Unlock()
	entries := pendingRestarts[svc]
	if len(entries) == 0 {
		return nil
	}
	var active map[string]bool
	for key, saved := range entries {
		if !saved.overlaps(current) {
			delete(entries, key)
			continue
		}
		if active == nil {
			active = map[string]bool{}
		}
		active[key] = true
	}
	if len(entries) == 0 {
		delete(pendingRestarts, svc)
	}
	return active
}

func (v *screen) isPendingRestart(c *card) bool {
	if v.data == nil {
		return false
	}
	d := v.data.Peek()
	if d == nil || len(d.pendingRestart) == 0 {
		return false
	}
	if d.pendingRestart[policyPendingKey(c.target.kind, c.target.id)] {
		return true
	}
	for _, id := range c.ids {
		if d.pendingRestart[policyPendingKey(c.target.kind, id)] {
			return true
		}
	}
	return false
}
