package service

import (
	"context"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service/internal/hostroute"
)

func updateObservedHosts(s *StudioService, hosts []model.HostDetailedStatus) {
	if s == nil || len(hosts) == 0 {
		return
	}
	s.hostSup.SetObserved(hosts)
	syncInstalledHostVersions(&s.hostSup)
}

func mergeObservedHosts(s *StudioService, changed []model.HostDetailedStatus) {
	if s == nil || len(changed) == 0 {
		return
	}
	s.hostSup.MergeObserved(changed)
	syncInstalledHostVersions(&s.hostSup)
}

func syncInstalledHostVersions(h *hostroute.HostSupervisor) {
	if h == nil {
		return
	}
	// 全量刷新与 watcher 增量通知可以交错；同步当前快照，而不是重放旧事件。
	h.WithObserved(network.SetInstalledCloudCodeHosts)
}

func detectLocalInstalledHosts(s *StudioService, ctx context.Context) []model.HostDetailedStatus {
	if s == nil || shouldSkipAutoBackgroundTasks() {
		return nil
	}
	var customPaths map[string]string
	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil {
			customPaths = snap.CustomHostPaths
		}
	}
	localHosts := host.DetectInstalledHostsLocal(ctx, customPaths)
	if len(localHosts) > 0 {
		updateObservedHosts(s, localHosts)
	}
	return localHosts
}

func effectiveOfficialCatalogHost(s *StudioService) model.HostType {
	if s == nil {
		return model.HostTypeApp
	}
	pref := model.OfficialCatalogHostAuto
	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil {
			pref = model.NormalizeOfficialCatalogHostPreference(snap.OfficialCatalogHost)
		}
	}
	hosts := s.hostSup.ObservedSnapshot()
	if len(hosts) == 0 {
		if localHosts := detectLocalInstalledHosts(s, s.operationContext()); len(localHosts) > 0 {
			hosts = localHosts
		}
	}
	return model.ResolveEffectiveOfficialCatalogHost(pref, hosts)
}

func resolveOfficialCloudCodeUserAgent(s *StudioService) string {
	if s == nil {
		return ""
	}
	pref := model.OfficialCatalogHostAuto
	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil {
			pref = model.NormalizeOfficialCatalogHostPreference(snap.OfficialCatalogHost)
		}
	}
	hosts := s.hostSup.ObservedSnapshot()
	if len(hosts) == 0 {
		hosts = detectLocalInstalledHosts(s, s.operationContext())
	}
	hostType := model.ResolveEffectiveOfficialCatalogHost(pref, hosts)

	installedVer := make(map[model.HostType]string, len(hosts))
	for _, h := range hosts {
		if !h.IsInstalled || strings.TrimSpace(h.Version) == "" {
			continue
		}
		norm := model.NormalizeOfficialCatalogHostType(h.Type)
		if norm != "" && installedVer[norm] == "" {
			installedVer[norm] = strings.TrimSpace(h.Version)
		}
	}

	if ver := installedVer[hostType]; ver != "" {
		if ua := network.CloudCodeUserAgentForHost(hostType, ver); ua != "" {
			return ua
		}
	}
	priority := model.OfficialCatalogHostPriority
	for _, cand := range priority {
		if ver := installedVer[cand]; ver != "" {
			if ua := network.CloudCodeUserAgentForHost(cand, ver); ua != "" {
				return ua
			}
		}
	}
	if ua := network.CloudCodeUserAgentForHost(hostType, ""); ua != "" {
		return ua
	}
	for _, cand := range priority {
		if ua := network.CloudCodeUserAgentForHost(cand, ""); ua != "" {
			return ua
		}
	}
	return ""
}
