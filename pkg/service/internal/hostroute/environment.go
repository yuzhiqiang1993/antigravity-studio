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
	installedVer := installedVersions(hosts)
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

func installedVersions(hosts []model.HostDetailedStatus) map[model.HostType]string {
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

	return installedVer
}

// LoadCachedVersions 仅从磁盘确认安装信息，版本已变化的宿主不复用旧构建标记。
func (s *Environment) LoadCachedVersions(reg *store.OfficialIdentityRegistry) {
	hosts := s.DetectLocal(s.Tasks.OperationContext())
	if len(hosts) == 0 && s.Supervisor != nil {
		hosts = s.Supervisor.ReadOnlyObserved()
	}
	versions := installedVersions(hosts)
	if reg == nil || s.Clients == nil {
		return
	}
	profiles := s.Clients.Hosts()
	if ver, cl := reg.CloudCodeHostBuild(); ver != "" || cl != "" {
		if app := versions[model.HostTypeApp]; app == "" || app == ver {
			profiles.AdvanceCloudCodeHostBuild(ver, cl)
		}
	}
	for key, entry := range reg.CloudCodeHostBuilds() {
		current := versions[key]
		if entry.InstalledVersion != "" {
			if current != "" && entry.InstalledVersion == current {
				profiles.RestoreEditorHub(key, entry.InstalledVersion, entry.Subclient, entry.Version, entry.BuildCL)
			}
			continue
		}
		if current != "" && entry.Version != current {
			continue
		}
		profiles.AdvanceHostBuildProfile(key, entry.Subclient, entry.Version, entry.BuildCL)
	}
}
