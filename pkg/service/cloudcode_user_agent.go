package service

import (
	"context"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func updateObservedHosts(s *StudioService, hosts []model.HostDetailedStatus) {
	if s == nil || len(hosts) == 0 {
		return
	}
	s.hostSup.SetObserved(hosts)
	syncInstalledHostVersions(s)
}

func mergeObservedHosts(s *StudioService, changed []model.HostDetailedStatus) {
	if s == nil || len(changed) == 0 {
		return
	}
	s.hostSup.MergeObserved(changed)
	syncInstalledHostVersions(s)
}

func syncInstalledHostVersions(s *StudioService) {
	// 全量刷新与 watcher 增量通知可以交错，同步当前快照，避免重放旧事件。
	s.hostSup.WithObserved(s.clientRegistry.Hosts().SetInstalledCloudCodeHosts)
}

func detectLocalInstalledHosts(s *StudioService, ctx context.Context) []model.HostDetailedStatus {
	if s == nil || !s.automaticTasks {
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
		if ua := s.clientRegistry.Hosts().CloudCodeUserAgentForHost(hostType, ver); ua != "" {
			return ua
		}
	}
	priority := model.OfficialCatalogHostPriority
	for _, cand := range priority {
		if ver := installedVer[cand]; ver != "" {
			if ua := s.clientRegistry.Hosts().CloudCodeUserAgentForHost(cand, ver); ua != "" {
				return ua
			}
		}
	}
	if ua := s.clientRegistry.Hosts().CloudCodeUserAgentForHost(hostType, ""); ua != "" {
		return ua
	}
	for _, cand := range priority {
		if ua := s.clientRegistry.Hosts().CloudCodeUserAgentForHost(cand, ""); ua != "" {
			return ua
		}
	}
	return ""
}
