package hostroute

import (
	"encoding/json"
	"log"
	"os"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

const hostGatewayRoutesSchemaVersion = 1

type persistedHostGatewayRoutes struct {
	Version int                              `json:"version"`
	Hosts   map[string]hostGatewayRouteEntry `json:"hosts"`
}

func (t *RuntimeRouteTracker) Init(statePath string, ownershipStore *ownership.HostOwnershipStore) {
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

func (t *RuntimeRouteTracker) persist() {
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
			PIDs:         CloneSortedPIDs(entry.PIDs),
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
		norm := model.NormalizeCoreHostType(rawHost)
		pids := CloneSortedPIDs(entry.PIDs)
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

func readInitialManagedHosts(ownershipStore *ownership.HostOwnershipStore) map[model.HostType]bool {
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
