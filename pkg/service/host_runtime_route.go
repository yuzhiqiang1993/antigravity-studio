package service

import (
	"encoding/json"
	"log"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

const (
	hostGatewayRoutesSchemaVersion = 1
	hostLaunchBindGracePeriod      = 20 * time.Second
	hostTrafficBindGracePeriod     = 30 * time.Second
)

type hostGatewayRouteEntry struct {
	PIDs          []int     `json:"pids"`
	Port          int       `json:"port"`
	ObservedAt    time.Time `json:"-"`
	ObservedAtMs  int64     `json:"observed_at_ms,omitempty"`
	LaunchGraceTo time.Time `json:"-"`
}

type persistedHostGatewayRoutes struct {
	Version int                              `json:"version"`
	Hosts   map[string]hostGatewayRouteEntry `json:"hosts"`
}

type hostPendingRestartEntry struct {
	PIDs []int
}

// hostRuntimeRouteTracker 追踪四宿主当前的接管意愿、真实网关路由态与待重启状态。
// 零值安全，持独立细粒度锁，不阻塞网关热路径。
type hostRuntimeRouteTracker struct {
	mu        sync.Mutex
	persistMu sync.Mutex
	statePath string

	managed        map[model.HostType]bool
	routed         map[model.HostType]hostGatewayRouteEntry
	pendingRestart map[model.HostType]hostPendingRestartEntry
	lastKnownPIDs  map[model.HostType][]int
}

func (t *hostRuntimeRouteTracker) Init(statePath string, ownershipStore *host.HostOwnershipStore) {
	if t == nil {
		return
	}
	loaded := loadPersistedGatewayRoutes(strings.TrimSpace(statePath))
	initialManaged := readInitialManagedHosts(ownershipStore)

	t.mu.Lock()
	t.statePath = strings.TrimSpace(statePath)
	if t.managed == nil {
		t.managed = make(map[model.HostType]bool, 4)
	}
	for hostType, enabled := range initialManaged {
		if _, exists := t.managed[hostType]; !exists {
			t.managed[hostType] = enabled
		}
	}
	if len(loaded) > 0 {
		if t.routed == nil {
			t.routed = make(map[model.HostType]hostGatewayRouteEntry, len(loaded))
		}
		for hostType, entry := range loaded {
			if _, exists := t.routed[hostType]; !exists {
				t.routed[hostType] = entry
			}
		}
	}
	t.mu.Unlock()
}

// IsHostDirectPassthrough 判断已识别的规范宿主当前是否被用户断开接管（应走网关透明直通）。
func (t *hostRuntimeRouteTracker) IsHostDirectPassthrough(hostType model.HostType) bool {
	if t == nil {
		return false
	}
	norm := normalizeObservedHostType(hostType)
	if norm == "" {
		return false
	}
	t.mu.Lock()
	managed, known := t.managed[norm]
	t.mu.Unlock()
	return known && !managed
}

func (t *hostRuntimeRouteTracker) IsManaged(hostType model.HostType) bool {
	if t == nil {
		return false
	}
	norm := normalizeObservedHostType(hostType)
	if norm == "" {
		return false
	}
	t.mu.Lock()
	managed := t.managed[norm]
	t.mu.Unlock()
	return managed
}

func (t *hostRuntimeRouteTracker) SetManaged(hostType model.HostType, managed bool) {
	if t == nil {
		return
	}
	norm := normalizeObservedHostType(hostType)
	if norm == "" {
		return
	}
	t.mu.Lock()
	if t.managed == nil {
		t.managed = make(map[model.HostType]bool, 4)
	}
	t.managed[norm] = managed
	if !managed && t.pendingRestart != nil {
		delete(t.pendingRestart, norm)
	}
	t.mu.Unlock()
}

// ObserveGatewayTraffic 在网关收到某规范宿主的真实请求时记录该宿主正在经由本网关路由。
// 返回 clearedPending=true 表示该宿主此前处于“待重启生效”，现已被真实流量证实已连上。
func (t *hostRuntimeRouteTracker) ObserveGatewayTraffic(hostType model.HostType, port int) bool {
	if t == nil || port <= 0 {
		return false
	}
	norm := normalizeObservedHostType(hostType)
	if norm == "" || norm == model.HostTypeCLI {
		return false
	}
	now := time.Now()
	t.mu.Lock()
	if t.routed == nil {
		t.routed = make(map[model.HostType]hostGatewayRouteEntry, 4)
	}
	prev, existed := t.routed[norm]
	knownPIDs := cloneSortedPIDs(t.lastKnownPIDs[norm])
	nextPIDs := knownPIDs
	if len(nextPIDs) == 0 && existed && prev.Port == port {
		nextPIDs = cloneSortedPIDs(prev.PIDs)
	}
	changed := !existed || prev.Port != port || !slices.Equal(prev.PIDs, nextPIDs)
	t.routed[norm] = hostGatewayRouteEntry{
		PIDs:          nextPIDs,
		Port:          port,
		ObservedAt:    now,
		ObservedAtMs:  now.UnixMilli(),
		LaunchGraceTo: prev.LaunchGraceTo,
	}
	clearedPending := false
	if _, hasPending := t.pendingRestart[norm]; hasPending {
		delete(t.pendingRestart, norm)
		clearedPending = true
	}
	shouldPersist := changed && len(nextPIDs) > 0 && t.statePath != ""
	t.mu.Unlock()

	if shouldPersist {
		t.persist()
	}
	return clearedPending
}

func (t *hostRuntimeRouteTracker) RecordHotRPC(hostType model.HostType, managed bool, port int, runningPIDs []int) {
	if t == nil {
		return
	}
	norm := normalizeObservedHostType(hostType)
	if norm == "" || norm == model.HostTypeCLI {
		return
	}
	now := time.Now()
	pids := cloneSortedPIDs(runningPIDs)
	t.mu.Lock()
	if t.pendingRestart != nil {
		delete(t.pendingRestart, norm)
	}
	dirty := false
	if managed && port > 0 && len(pids) > 0 {
		if t.routed == nil {
			t.routed = make(map[model.HostType]hostGatewayRouteEntry, 4)
		}
		t.routed[norm] = hostGatewayRouteEntry{
			PIDs:         pids,
			Port:         port,
			ObservedAt:   now,
			ObservedAtMs: now.UnixMilli(),
		}
		dirty = true
	} else if !managed && t.routed != nil {
		if _, ok := t.routed[norm]; ok {
			delete(t.routed, norm)
			dirty = true
		}
	}
	shouldPersist := dirty && t.statePath != ""
	t.mu.Unlock()
	if shouldPersist {
		t.persist()
	}
}

func (t *hostRuntimeRouteTracker) RecordLaunched(hostType model.HostType, managed bool, port int) {
	if t == nil {
		return
	}
	norm := normalizeObservedHostType(hostType)
	if norm == "" || norm == model.HostTypeCLI {
		return
	}
	now := time.Now()
	t.mu.Lock()
	if t.pendingRestart != nil {
		delete(t.pendingRestart, norm)
	}
	dirty := false
	if managed && port > 0 {
		if t.routed == nil {
			t.routed = make(map[model.HostType]hostGatewayRouteEntry, 4)
		}
		t.routed[norm] = hostGatewayRouteEntry{
			Port:          port,
			ObservedAt:    now,
			ObservedAtMs:  now.UnixMilli(),
			LaunchGraceTo: now.Add(hostLaunchBindGracePeriod),
		}
		dirty = true
	} else if t.routed != nil {
		if _, ok := t.routed[norm]; ok {
			delete(t.routed, norm)
			dirty = true
		}
	}
	shouldPersist := dirty && t.statePath != ""
	t.mu.Unlock()
	if shouldPersist {
		t.persist()
	}
}

func (t *hostRuntimeRouteTracker) RecordStopped(hostType model.HostType) {
	if t == nil {
		return
	}
	norm := normalizeObservedHostType(hostType)
	if norm == "" {
		return
	}
	t.mu.Lock()
	if t.pendingRestart != nil {
		delete(t.pendingRestart, norm)
	}
	if t.lastKnownPIDs != nil {
		delete(t.lastKnownPIDs, norm)
	}
	dirty := false
	if t.routed != nil {
		if _, ok := t.routed[norm]; ok {
			delete(t.routed, norm)
			dirty = true
		}
	}
	shouldPersist := dirty && t.statePath != ""
	t.mu.Unlock()
	if shouldPersist {
		t.persist()
	}
}

func (t *hostRuntimeRouteTracker) MarkPendingRestart(hostType model.HostType, runningPIDs []int) {
	if t == nil {
		return
	}
	norm := normalizeObservedHostType(hostType)
	if norm == "" || norm == model.HostTypeCLI {
		return
	}
	t.mu.Lock()
	if t.pendingRestart == nil {
		t.pendingRestart = make(map[model.HostType]hostPendingRestartEntry, 4)
	}
	t.pendingRestart[norm] = hostPendingRestartEntry{PIDs: cloneSortedPIDs(runningPIDs)}
	t.mu.Unlock()
}

func (t *hostRuntimeRouteTracker) ClearPendingRestart(hostType model.HostType) {
	if t == nil {
		return
	}
	norm := normalizeObservedHostType(hostType)
	if norm == "" {
		return
	}
	t.mu.Lock()
	if t.pendingRestart != nil {
		delete(t.pendingRestart, norm)
	}
	t.mu.Unlock()
}

func (t *hostRuntimeRouteTracker) IsGatewayRouted(hostType model.HostType, port int, runningPIDs []int) bool {
	if t == nil {
		return false
	}
	norm := normalizeObservedHostType(hostType)
	if norm == "" || norm == model.HostTypeCLI {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.isGatewayRoutedLocked(norm, port, runningPIDs, time.Now())
}

func (t *hostRuntimeRouteTracker) isGatewayRoutedLocked(norm model.HostType, port int, runningPIDs []int, now time.Time) bool {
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
	if !rec.LaunchGraceTo.IsZero() && now.Before(rec.LaunchGraceTo) {
		return true
	}
	return !rec.ObservedAt.IsZero() && now.Sub(rec.ObservedAt) <= hostTrafficBindGracePeriod
}

// EnrichAndSync 用运行态路由证据校准并回填各宿主的 RuntimeRouteState / RestartRequired / PassthroughActive。
func (t *hostRuntimeRouteTracker) EnrichAndSync(hosts []model.HostDetailedStatus, port int) {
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

func (t *hostRuntimeRouteTracker) EnrichSingle(item *model.HostDetailedStatus, port int) {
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

func (t *hostRuntimeRouteTracker) enrichOneLocked(item *model.HostDetailedStatus, port int, now time.Time) bool {
	norm := normalizeObservedHostType(item.Type)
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

	if norm == model.HostTypeCLI {
		item.RestartRequired = false
		item.PassthroughActive = false
		if managed {
			item.RuntimeRouteState = model.HostRuntimeRouteManaged
		} else {
			item.RuntimeRouteState = model.HostRuntimeRouteDirect
		}
		return false
	}

	dirty := false
	pids := cloneSortedPIDs(item.PIDs)
	if !item.IsRunning || len(pids) == 0 {
		delete(t.lastKnownPIDs, norm)
		if t.pendingRestart != nil {
			delete(t.pendingRestart, norm)
		}
		if rec, ok := t.routed[norm]; ok {
			if rec.LaunchGraceTo.IsZero() || !now.Before(rec.LaunchGraceTo) {
				delete(t.routed, norm)
				dirty = true
			}
		}
		item.RestartRequired = false
		item.PassthroughActive = false
		if managed {
			item.RuntimeRouteState = model.HostRuntimeRouteManaged
		} else {
			item.RuntimeRouteState = model.HostRuntimeRouteDirect
		}
		return dirty
	}

	t.lastKnownPIDs[norm] = pids
	if rec, ok := t.routed[norm]; ok {
		inLaunchGrace := !rec.LaunchGraceTo.IsZero() && now.Before(rec.LaunchGraceTo)
		switch {
		case port > 0 && rec.Port != port:
			delete(t.routed, norm)
			dirty = true
		case len(rec.PIDs) == 0:
			if inLaunchGrace || (!rec.ObservedAt.IsZero() && now.Sub(rec.ObservedAt) <= hostTrafficBindGracePeriod) {
				rec.PIDs = pids
				rec.ObservedAtMs = rec.ObservedAt.UnixMilli()
				t.routed[norm] = rec
				dirty = true
			} else {
				delete(t.routed, norm)
				dirty = true
			}
		case !hasPIDIntersection(rec.PIDs, pids):
			if inLaunchGrace {
				rec.PIDs = pids
				rec.ObservedAtMs = rec.ObservedAt.UnixMilli()
				t.routed[norm] = rec
				dirty = true
			} else {
				delete(t.routed, norm)
				dirty = true
			}
		}
	}

	routedNow := t.isGatewayRoutedLocked(norm, port, pids, now)
	if !managed || routedNow {
		if t.pendingRestart != nil {
			delete(t.pendingRestart, norm)
		}
	}

	if managed {
		if _, pending := t.pendingRestart[norm]; pending {
			item.RuntimeRouteState = model.HostRuntimeRouteRestartRequired
			item.RestartRequired = true
			item.PassthroughActive = false
		} else {
			item.RuntimeRouteState = model.HostRuntimeRouteManaged
			item.RestartRequired = false
			item.PassthroughActive = false
		}
		return dirty
	}

	if routedNow {
		item.RuntimeRouteState = model.HostRuntimeRouteDirectPassthrough
		item.RestartRequired = false
		item.PassthroughActive = true
	} else {
		item.RuntimeRouteState = model.HostRuntimeRouteDirect
		item.RestartRequired = false
		item.PassthroughActive = false
	}
	return dirty
}

func (t *hostRuntimeRouteTracker) persist() {
	t.persistMu.Lock()
	defer t.persistMu.Unlock()

	t.mu.Lock()
	path := t.statePath
	if path == "" {
		t.mu.Unlock()
		return
	}
	payload := persistedHostGatewayRoutes{
		Version: hostGatewayRoutesSchemaVersion,
		Hosts:   make(map[string]hostGatewayRouteEntry, len(t.routed)),
	}
	for hostType, entry := range t.routed {
		if entry.Port <= 0 || len(entry.PIDs) == 0 {
			continue
		}
		payload.Hosts[string(hostType)] = hostGatewayRouteEntry{
			PIDs:         cloneSortedPIDs(entry.PIDs),
			Port:         entry.Port,
			ObservedAtMs: entry.ObservedAt.UnixMilli(),
		}
	}
	t.mu.Unlock()

	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return
	}
	if err := store.WriteFileAtomically(path, data, true); err != nil {
		log.Printf("[Host] 持久化宿主网关路由缓存失败: %v", err)
	}
}

func loadPersistedGatewayRoutes(path string) map[model.HostType]hostGatewayRouteEntry {
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return nil
	}
	var payload persistedHostGatewayRoutes
	if err := json.Unmarshal(raw, &payload); err != nil || len(payload.Hosts) == 0 {
		return nil
	}
	out := make(map[model.HostType]hostGatewayRouteEntry, len(payload.Hosts))
	for rawHost, entry := range payload.Hosts {
		norm := normalizeObservedHostType(model.HostType(rawHost))
		pids := cloneSortedPIDs(entry.PIDs)
		if norm == "" || norm == model.HostTypeCLI || entry.Port <= 0 || len(pids) == 0 {
			continue
		}
		observedAt := time.UnixMilli(entry.ObservedAtMs)
		if entry.ObservedAtMs <= 0 {
			observedAt = time.Now()
		}
		out[norm] = hostGatewayRouteEntry{
			PIDs:         pids,
			Port:         entry.Port,
			ObservedAt:   observedAt,
			ObservedAtMs: entry.ObservedAtMs,
		}
	}
	return out
}

func readInitialManagedHosts(ownershipStore *host.HostOwnershipStore) map[model.HostType]bool {
	if ownershipStore == nil {
		return nil
	}
	launch, _ := ownershipStore.ReadLaunchReceipt()
	ext, _ := ownershipStore.ReadExtensionReceipt()
	ide, _ := ownershipStore.ReadIdeReceipt()
	env, _ := ownershipStore.ReadEnvironmentReceipt()
	return map[model.HostType]bool{
		model.HostTypeApp:       (launch != nil && launch.AppEndpoint != "") || (env != nil && env.AppOwner),
		model.HostTypeIDE:       ide != nil || (launch != nil && launch.IdeEndpoint != "") || (env != nil && env.IdeOwner),
		model.HostTypeExtension: ext != nil || (env != nil && env.ExtensionOwner),
		model.HostTypeCLI:       (launch != nil && launch.CliEndpoint != "") || (env != nil && env.CliOwner),
	}
}

func cloneSortedPIDs(pids []int) []int {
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
