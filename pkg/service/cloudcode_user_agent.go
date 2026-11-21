package service

import (
	"context"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

// cloudCodeUserAgentProvider 动态读取进程级官方宿主 UA。
// 配额刷新、模型目录与账号唤醒共用内置下限及后台远端版本更新。
func cloudCodeUserAgentProvider() func() string {
	return network.DefaultCloudCodeHostUserAgent
}

// updateCloudCodeHostVersion 使用远端 App 正式版本前移 UA 声明版本。
// 冷启动、网络失败、其他宿主版本及低版本都保持内置下限或当前更高值。
func updateCloudCodeHostVersion(hostKey, latestVersion string) bool {
	return hostKey == "app" && network.AdvanceCloudCodeHostVersion(latestVersion)
}

func (s *StudioService) updateObservedHosts(hosts []model.HostDetailedStatus) {
	if s == nil || len(hosts) == 0 {
		return
	}
	cloned := s.hostSup.setObserved(hosts)
	seedHostVersionsFromStatuses(cloned)
}

func (s *StudioService) mergeObservedHosts(changed []model.HostDetailedStatus) {
	if s == nil || len(changed) == 0 {
		return
	}
	s.hostSup.mergeObserved(changed)
	seedHostVersionsFromStatuses(changed)
}

func seedHostVersionsFromStatuses(hosts []model.HostDetailedStatus) {
	for _, h := range hosts {
		if !h.IsInstalled || strings.TrimSpace(h.Version) == "" {
			continue
		}
		network.AdvanceHostBuildProfile(h.Type, "", h.Version, "")
	}
}

func (s *StudioService) observedHostsSnapshot() []model.HostDetailedStatus {
	if s == nil {
		return nil
	}
	return s.hostSup.observedSnapshot()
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
		if s.hostManager == nil {
			if pref != model.OfficialCatalogHostAuto {
				return pref
			}
			return model.HostTypeApp
		}
		ctx, cancel := context.WithTimeout(s.operationContext(), 3*time.Second)
		detected, err := s.hostManager.DetectAllContext(ctx, s.gatewayPort())
		cancel()
		if err == nil && len(detected) > 0 {
			s.updateObservedHosts(detected)
			hosts = detected
		}
	}
	return model.ResolveEffectiveOfficialCatalogHost(pref, hosts)
}

func (s *StudioService) resolveOfficialCloudCodeUserAgent() string {
	hostType := s.effectiveOfficialCatalogHost()
	detectedVersion := ""
	for _, h := range s.observedHostsSnapshot() {
		if model.NormalizeOfficialCatalogHostType(h.Type) == hostType && h.IsInstalled {
			detectedVersion = h.Version
			break
		}
	}
	return network.CloudCodeUserAgentForHost(hostType, detectedVersion)
}
