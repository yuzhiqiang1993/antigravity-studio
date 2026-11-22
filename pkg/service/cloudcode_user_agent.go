package service

import (
	"context"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

func (s *StudioService) updateObservedHosts(hosts []model.HostDetailedStatus) {
	if s == nil || len(hosts) == 0 {
		return
	}
	s.hostSup.setObserved(hosts)
	s.syncInstalledHostVersions()
}

func (s *StudioService) mergeObservedHosts(changed []model.HostDetailedStatus) {
	if s == nil || len(changed) == 0 {
		return
	}
	s.hostSup.mergeObserved(changed)
	s.syncInstalledHostVersions()
}

func (s *StudioService) syncInstalledHostVersions() {
	// 全量刷新与 watcher 增量通知可以交错；同步当前快照，而不是重放旧事件。
	s.hostSup.observedMu.RLock()
	defer s.hostSup.observedMu.RUnlock()
	network.SetInstalledCloudCodeHosts(s.hostSup.observedHosts)
}

func (s *StudioService) observedHostsSnapshot() []model.HostDetailedStatus {
	if s == nil {
		return nil
	}
	return s.hostSup.observedSnapshot()
}

func (s *StudioService) detectLocalInstalledHosts(ctx context.Context) []model.HostDetailedStatus {
	if s == nil || shouldSkipAutoBackgroundTasks() {
		return nil
	}
	var customPaths map[string]string
	if s.configStore != nil {
		customPaths = s.configStore.Get().CustomHostPaths
	}
	localHosts := host.DetectInstalledHostsLocal(ctx, customPaths)
	if len(localHosts) > 0 {
		s.updateObservedHosts(localHosts)
	}
	return localHosts
}

func (s *StudioService) effectiveOfficialCatalogHost() model.HostType {
	if s == nil {
		return model.HostTypeApp
	}
	pref := model.OfficialCatalogHostAuto
	if s.configStore != nil {
		pref = model.NormalizeOfficialCatalogHostPreference(s.configStore.Get().OfficialCatalogHost)
	}
	hosts := s.observedHostsSnapshot()
	if len(hosts) == 0 {
		if localHosts := s.detectLocalInstalledHosts(s.operationContext()); len(localHosts) > 0 {
			hosts = localHosts
		}
	}
	return model.ResolveEffectiveOfficialCatalogHost(pref, hosts)
}

func (s *StudioService) resolveOfficialCloudCodeUserAgent() string {
	if s == nil {
		return ""
	}
	pref := model.OfficialCatalogHostAuto
	if s.configStore != nil {
		pref = model.NormalizeOfficialCatalogHostPreference(s.configStore.Get().OfficialCatalogHost)
	}
	hosts := s.observedHostsSnapshot()
	if len(hosts) == 0 {
		hosts = s.detectLocalInstalledHosts(s.operationContext())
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
