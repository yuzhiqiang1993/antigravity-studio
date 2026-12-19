package service

import (
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// SetOfficialCatalogAccount 选择官方目录账号；空字符串使用所选宿主当前登录账号。
func (s *StudioService) SetOfficialCatalogAccount(accountID string) error {
	accountID = strings.TrimSpace(accountID)
	if accountID != "" {
		found := false
		if s.accountStore != nil {
			for _, a := range s.accountStore.AccountsSnapshotReadOnly() {
				if a.ID == accountID {
					found = true
					break
				}
			}
		}
		if !found {
			return network.AccountAuthError("所选官方目录账号不存在，请重新选择")
		}
	}
	err := updateConfigAndWakePoller(s, func(cfg *model.AppConfig) error {
		cfg.OfficialCatalogAccountID = accountID
		return nil
	})
	if err == nil {
		s.catalogState.generation.Add(1)
		emitUpstreamHealthSnapshot(s)
	}
	return err
}

func hostEmailMapKey(host string) string {
	if host == model.HostTypeExtension {
		return model.HostTypeVSCode
	}
	return host
}

func runningHostUsesEmailKey(hostType, key string) bool {
	return hostType == key || (key == model.HostTypeVSCode && hostType == model.HostTypeExtension)
}

func loweredHostEmail(email *string) string {
	if email == nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(*email))
}

// 与账号页 resolveAccountHostEmails 对齐：存在的 key（含空值）是权威状态，
// 仅缺 key 时读取对应运行中宿主的观测邮箱，不能把 app_cli 聚合身份分配给单个宿主。
func officialCatalogHostEmail(host string, emails map[string]string, hosts []model.HostDetailedStatus) string {
	host = model.NormalizeOfficialCatalogHostType(host)
	if host == "" {
		return ""
	}
	key := hostEmailMapKey(host)
	if email, present := emails[key]; present {
		return strings.ToLower(strings.TrimSpace(email))
	}
	for _, observed := range hosts {
		if observed.IsRunning && runningHostUsesEmailKey(observed.Type, key) {
			return loweredHostEmail(observed.ActiveEmail)
		}
	}
	return ""
}

func resolveOfficialCatalogAccount(s *StudioService, host string) (*model.AccountInfo, error) {
	return resolveOfficialCatalogAccountWithHosts(s, host, nil)
}

func resolveOfficialCatalogAccountWithHosts(s *StudioService, host string, hosts []model.HostDetailedStatus) (*model.AccountInfo, error) {
	id := ""
	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil {
			id = snap.OfficialCatalogAccountID
		}
	}
	email := ""
	if id == "" {
		if hosts == nil {
			hosts = s.hostSup.ObservedSnapshot()
		}
		email = officialCatalogHostEmail(host, s.GetHostActiveEmails(), hosts)
		if email == "" {
			return nil, network.AccountAuthError("所选宿主当前未登录账号，请登录或选择已录入账号")
		}
	}
	if s.accountStore != nil {
		for _, a := range s.accountStore.AccountsSnapshotReadOnly() {
			if (id != "" && a.ID == id) || (id == "" && strings.EqualFold(strings.TrimSpace(a.Profile.Email), email)) {
				cp := store.SnapshotAccount(a)
				return &cp, nil
			}
		}
	}
	if id != "" {
		return nil, network.AccountAuthError("所选官方目录账号不存在，请重新选择")
	}
	return nil, network.AccountAuthError("所选宿主当前登录账号尚未录入，请先添加账号")
}

// officialCatalogSource 在 probe 锁内用于原子校验，只读取内存状态，不能探测宿主或执行 I/O。
func officialCatalogSource(s *StudioService) catalog.Source {
	pref := model.OfficialCatalogHostAuto
	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil {
			pref = model.NormalizeOfficialCatalogHostPreference(snap.OfficialCatalogHost)
		}
	}
	hosts := s.hostSup.ObservedSnapshot()
	host := model.ResolveEffectiveOfficialCatalogHost(pref, hosts)
	if len(hosts) == 0 && pref != model.OfficialCatalogHostAuto {
		host = pref
	}
	source := catalog.Source{Host: host, Generation: s.catalogState.generation.Load()}
	if a, err := resolveOfficialCatalogAccountWithHosts(s, source.Host, hosts); err == nil {
		source.AccountID = a.ID
	}
	return source
}
