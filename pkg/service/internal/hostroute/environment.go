package hostroute

import (
	"context"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// Environment 在同一宿主观测结果上解析官方目录来源、版本以及 User-Agent。
type Environment struct {
	Automatic  bool
	Manager    *host.HostManager
	Config     *store.ConfigStore
	Clients    *network.Registry
	Supervisor *HostSupervisor
	Tasks      *lifecycle.Group
}

func (s *Environment) Observe(hosts []model.HostDetailedStatus) {
	if s == nil || len(hosts) == 0 {
		return
	}
	s.Supervisor.SetObserved(hosts)
	s.syncVersions()
}

func (s *Environment) Merge(changed []model.HostDetailedStatus) {
	if s == nil || len(changed) == 0 {
		return
	}
	s.Supervisor.MergeObserved(changed)
	s.syncVersions()
}

func (s *Environment) syncVersions() {
	// 全量刷新与 watcher 增量通知可以交错，同步当前快照，避免重放旧事件。
	s.Supervisor.WithObserved(s.Clients.Hosts().SetInstalledCloudCodeHosts)
}

func (s *Environment) DetectLocal(ctx context.Context) []model.HostDetailedStatus {
	if s == nil || !s.Automatic {
		return nil
	}
	var customPaths map[string]string
	if snap := s.Config.ReadOnlySnapshot(); snap != nil {
		customPaths = snap.CustomHostPaths
	}
	localHosts := s.Manager.DetectInstalledHostsLocal(ctx, customPaths)
	if len(localHosts) > 0 {
		s.Observe(localHosts)
	}
	return localHosts
}

func (s *Environment) catalogHosts() (model.HostType, []model.HostDetailedStatus) {
	pref := model.OfficialCatalogHostAuto
	if cfg := s.Config.ReadOnlySnapshot(); cfg != nil {
		pref = cfg.OfficialCatalogHost
	}
	hosts := s.Supervisor.ReadOnlyObserved()
	if len(hosts) == 0 {
		hosts = s.DetectLocal(s.Tasks.OperationContext())
	}
	return model.ResolveEffectiveOfficialCatalogHost(pref, hosts), hosts
}

func (s *Environment) CatalogHost() model.HostType {
	if s == nil {
		return model.HostTypeApp
	}
	selected, _ := s.catalogHosts()
	return selected
}

func (s *Environment) UserAgent() string {
	if s == nil {
		return ""
	}
	hostType, hosts := s.catalogHosts()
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
		if ua := s.Clients.Hosts().CloudCodeUserAgentForHost(hostType, ver); ua != "" {
			return ua
		}
	}
	priority := model.OfficialCatalogHostPriority()
	for _, cand := range priority {
		if ver := installedVer[cand]; ver != "" {
			if ua := s.Clients.Hosts().CloudCodeUserAgentForHost(cand, ver); ua != "" {
				return ua
			}
		}
	}
	if ua := s.Clients.Hosts().CloudCodeUserAgentForHost(hostType, ""); ua != "" {
		return ua
	}
	for _, cand := range priority {
		if ua := s.Clients.Hosts().CloudCodeUserAgentForHost(cand, ""); ua != "" {
			return ua
		}
	}
	return ""
}
