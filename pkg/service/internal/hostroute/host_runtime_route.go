package hostroute

import (
	"slices"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	hostLaunchBindGracePeriod  = 20 * time.Second
	hostTrafficBindGracePeriod = 30 * time.Second
)

type hostGatewayRouteEntry struct {
	PIDs          []int     `json:"pids"`
	Port          int       `json:"port"`
	ObservedAt    time.Time `json:"-"`
	ObservedAtMs  int64     `json:"observed_at_ms,omitempty"`
	LaunchGraceTo time.Time `json:"-"`
}

// RuntimeRouteTracker 追踪四宿主当前的接管意愿、真实网关路由态与待重启状态。
// 零值安全，持独立细粒度锁，不阻塞网关热路径。
type RuntimeRouteTracker struct {
	mu        sync.Mutex
	persistMu sync.Mutex
	statePath string

	managed        map[model.HostType]bool
	routed         map[model.HostType]hostGatewayRouteEntry
	pendingRestart map[model.HostType]bool
	lastKnownPIDs  map[model.HostType][]int
}

func (t *RuntimeRouteTracker) canonicalRouteHost(hostType model.HostType, rejectCLI bool) (model.HostType, bool) {
	if t == nil {
		return "", false
	}
	norm := model.NormalizeCoreHostType(string(hostType))
	if norm == "" || (rejectCLI && norm == model.HostTypeCLI) {
		return "", false
	}
	return norm, true
}

// IsHostDirectPassthrough 判断已识别的规范宿主当前是否被用户断开接管（应走网关透明直通）。
func (t *RuntimeRouteTracker) IsHostDirectPassthrough(hostType model.HostType) bool {
	norm, ok := t.canonicalRouteHost(hostType, false)
	if !ok {
		return false
	}
	t.mu.Lock()
	managed, known := t.managed[norm]
	t.mu.Unlock()
	return known && !managed
}

func (t *RuntimeRouteTracker) IsManaged(hostType model.HostType) bool {
	norm, ok := t.canonicalRouteHost(hostType, false)
	if !ok {
		return false
	}
	t.mu.Lock()
	managed := t.managed[norm]
	t.mu.Unlock()
	return managed
}

func (t *RuntimeRouteTracker) SetManaged(hostType model.HostType, managed bool) {
	norm, ok := t.canonicalRouteHost(hostType, false)
	if !ok {
		return
	}
	t.mu.Lock()
	if t.managed == nil {
		t.managed = make(map[model.HostType]bool, 4)
	}
	t.managed[norm] = managed
	if !managed {
		delete(t.pendingRestart, norm)
	}
	t.mu.Unlock()
}

// ObserveGatewayTraffic 在网关收到某规范宿主的真实请求时记录该宿主正在经由本网关路由。
// 返回 clearedPending=true 表示该宿主此前处于“待重启生效”，现已被真实流量证实已连上。
func (t *RuntimeRouteTracker) ObserveGatewayTraffic(hostType model.HostType, port int) bool {
	if port <= 0 {
		return false
	}
	norm, ok := t.canonicalRouteHost(hostType, true)
	if !ok {
		return false
	}
	now := time.Now()
	t.mu.Lock()
	prev, existed := t.routed[norm]
	nextPIDs := CloneSortedPIDs(t.lastKnownPIDs[norm])
	if len(nextPIDs) == 0 && existed && prev.Port == port {
		nextPIDs = CloneSortedPIDs(prev.PIDs)
	}
	changed := !existed || prev.Port != port || !slices.Equal(prev.PIDs, nextPIDs)
	t.setRouteLocked(norm, hostGatewayRouteEntry{
		PIDs: nextPIDs, Port: port, ObservedAt: now, LaunchGraceTo: prev.LaunchGraceTo,
	})
	clearedPending := t.pendingRestart[norm]
	delete(t.pendingRestart, norm)
	shouldPersist := changed && len(nextPIDs) > 0 && t.statePath != ""
	t.mu.Unlock()

	if shouldPersist {
		t.persist()
	}
	return clearedPending
}

func (t *RuntimeRouteTracker) setRouteLocked(norm model.HostType, entry hostGatewayRouteEntry) {
	if t.routed == nil {
		t.routed = make(map[model.HostType]hostGatewayRouteEntry, 4)
	}
	entry.ObservedAtMs = entry.ObservedAt.UnixMilli()
	t.routed[norm] = entry
}

func (t *RuntimeRouteTracker) removeRouteLocked(norm model.HostType) bool {
	_, existed := t.routed[norm]
	delete(t.routed, norm)
	return existed
}

func (t *RuntimeRouteTracker) RecordHotRPC(hostType model.HostType, managed bool, port int, runningPIDs []int) {
	norm, ok := t.canonicalRouteHost(hostType, true)
	if !ok {
		return
	}
	now := time.Now()
	pids := CloneSortedPIDs(runningPIDs)
	t.mu.Lock()
	delete(t.pendingRestart, norm)
	dirty := false
	if managed && port > 0 && len(pids) > 0 {
		t.setRouteLocked(norm, hostGatewayRouteEntry{PIDs: pids, Port: port, ObservedAt: now})
		dirty = true
	} else if !managed {
		dirty = t.removeRouteLocked(norm)
	}
	shouldPersist := dirty && t.statePath != ""
	t.mu.Unlock()
	if shouldPersist {
		t.persist()
	}
}

func (t *RuntimeRouteTracker) RecordLaunched(hostType model.HostType, managed bool, port int) {
	norm, ok := t.canonicalRouteHost(hostType, true)
	if !ok {
		return
	}
	now := time.Now()
	t.mu.Lock()
	delete(t.pendingRestart, norm)
	dirty := false
	if managed && port > 0 {
		t.setRouteLocked(norm, hostGatewayRouteEntry{
			Port: port, ObservedAt: now, LaunchGraceTo: now.Add(hostLaunchBindGracePeriod),
		})
		dirty = true
	} else {
		dirty = t.removeRouteLocked(norm)
	}
	shouldPersist := dirty && t.statePath != ""
	t.mu.Unlock()
	if shouldPersist {
		t.persist()
	}
}

func (t *RuntimeRouteTracker) RecordStopped(hostType model.HostType) {
	norm, ok := t.canonicalRouteHost(hostType, false)
	if !ok {
		return
	}
	t.mu.Lock()
	delete(t.pendingRestart, norm)
	delete(t.lastKnownPIDs, norm)
	dirty := t.removeRouteLocked(norm)
	shouldPersist := dirty && t.statePath != ""
	t.mu.Unlock()
	if shouldPersist {
		t.persist()
	}
}

func (t *RuntimeRouteTracker) MarkPendingRestart(hostType model.HostType) {
	norm, ok := t.canonicalRouteHost(hostType, true)
	if !ok {
		return
	}
	t.mu.Lock()
	if t.pendingRestart == nil {
		t.pendingRestart = make(map[model.HostType]bool, 4)
	}
	t.pendingRestart[norm] = true
	t.mu.Unlock()
}

func (t *RuntimeRouteTracker) ClearPendingRestart(hostType model.HostType) {
	norm, ok := t.canonicalRouteHost(hostType, false)
	if !ok {
		return
	}
	t.mu.Lock()
	delete(t.pendingRestart, norm)
	t.mu.Unlock()
}

func (t *RuntimeRouteTracker) IsGatewayRouted(hostType model.HostType, port int, runningPIDs []int) bool {
	norm, ok := t.canonicalRouteHost(hostType, true)
	if !ok {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.isGatewayRoutedLocked(norm, port, runningPIDs, time.Now())
}

func (t *RuntimeRouteTracker) isGatewayRoutedLocked(norm model.HostType, port int, runningPIDs []int, now time.Time) bool {
	rec, ok := t.routed[norm]
	if !ok || len(runningPIDs) == 0 {
		return false
	}
	if port > 0 && rec.Port != port {
		return false
	}
	if len(rec.PIDs) > 0 {
		return hasPIDIntersection(rec.PIDs, runningPIDs)
	}
	return rec.canBindPIDs(now)
}

func (rec hostGatewayRouteEntry) inLaunchGrace(now time.Time) bool {
	return !rec.LaunchGraceTo.IsZero() && now.Before(rec.LaunchGraceTo)
}

func (rec hostGatewayRouteEntry) canBindPIDs(now time.Time) bool {
	// 流量只能为尚未绑定 PID 的记录提供证据；跨进程重绑必须处于启动宽限期内。
	return rec.inLaunchGrace(now) || (len(rec.PIDs) == 0 && !rec.ObservedAt.IsZero() &&
		now.Sub(rec.ObservedAt) <= hostTrafficBindGracePeriod)
}

// EnrichAndSync 用运行态路由证据校准并回填各宿主的 RuntimeRouteState / RestartRequired / PassthroughActive。
func (t *RuntimeRouteTracker) EnrichAndSync(hosts []model.HostDetailedStatus, port int) {
	if t == nil || len(hosts) == 0 {
		return
	}
	now := time.Now()
	t.mu.Lock()
	dirty := false
	for i := range hosts {
		if t.enrichOneLocked(&hosts[i], port, now) {
			dirty = true
		}
	}
	shouldPersist := dirty && t.statePath != ""
	t.mu.Unlock()

	if shouldPersist {
		t.persist()
	}
}

func (t *RuntimeRouteTracker) EnrichSingle(item *model.HostDetailedStatus, port int) {
	if t == nil || item == nil {
		return
	}
	now := time.Now()
	t.mu.Lock()
	dirty := t.enrichOneLocked(item, port, now)
	shouldPersist := dirty && t.statePath != ""
	t.mu.Unlock()

	if shouldPersist {
		t.persist()
	}
}

func (t *RuntimeRouteTracker) enrichOneLocked(item *model.HostDetailedStatus, port int, now time.Time) bool {
	norm := model.NormalizeCoreHostType(string(item.Type))
	if norm == "" || !item.IsInstalled {
		return false
	}
	if t.managed == nil {
		t.managed = make(map[model.HostType]bool, 4)
	}
	if t.lastKnownPIDs == nil {
		t.lastKnownPIDs = make(map[model.HostType][]int, 4)
	}
	managed := item.IntegrationState == model.IntegrationManaged
	if item.IntegrationState == model.IntegrationManaged || item.IntegrationState == model.IntegrationDirect {
		t.managed[norm] = managed
	}

	item.RestartRequired = false
	item.PassthroughActive = false
	item.RuntimeRouteState = model.HostRuntimeRouteDirect
	if managed {
		item.RuntimeRouteState = model.HostRuntimeRouteManaged
	}
	if norm == model.HostTypeCLI {
		return false
	}

	pids := CloneSortedPIDs(item.PIDs)
	if !item.IsRunning || len(pids) == 0 {
		delete(t.lastKnownPIDs, norm)
		delete(t.pendingRestart, norm)
		if rec, ok := t.routed[norm]; ok && !rec.inLaunchGrace(now) {
			delete(t.routed, norm)
			return true
		}
		return false
	}

	t.lastKnownPIDs[norm] = pids
	routed, dirty := t.syncRunningRouteLocked(norm, port, pids, now)
	if !managed || routed {
		delete(t.pendingRestart, norm)
	}
	if managed && t.pendingRestart[norm] {
		item.RuntimeRouteState = model.HostRuntimeRouteRestartRequired
		item.RestartRequired = true
	} else if !managed && routed {
		item.RuntimeRouteState = model.HostRuntimeRouteDirectPassthrough
		item.PassthroughActive = true
	}
	return dirty
}

// syncRunningRouteLocked 核对非空运行进程列表，返回当前路由是否生效、是否需要落盘。
func (t *RuntimeRouteTracker) syncRunningRouteLocked(norm model.HostType, port int, pids []int, now time.Time) (routed, dirty bool) {
	rec, ok := t.routed[norm]
	if !ok {
		return false, false
	}
	if port > 0 && rec.Port != port {
		delete(t.routed, norm)
		return false, true
	}
	if hasPIDIntersection(rec.PIDs, pids) {
		return true, false
	}
	if !rec.canBindPIDs(now) {
		delete(t.routed, norm)
		return false, true
	}
	rec.PIDs = pids
	t.setRouteLocked(norm, rec)
	return true, true
}

func CloneSortedPIDs(pids []int) []int {
	if len(pids) == 0 {
		return nil
	}
	copied := make([]int, 0, len(pids))
	for _, pid := range pids {
		if pid > 0 {
			copied = append(copied, pid)
		}
	}
	if len(copied) == 0 {
		return nil
	}
	slices.Sort(copied)
	return slices.Compact(copied)
}

func hasPIDIntersection(a, b []int) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	for _, pid := range a {
		if slices.Contains(b, pid) {
			return true
		}
	}
	return false
}
