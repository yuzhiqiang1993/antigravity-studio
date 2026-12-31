package catalogmgr

import (
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// SetOfficialCatalogAccount 选择官方目录账号；空字符串使用所选宿主当前登录账号。
func (s *Service) SetOfficialCatalogAccount(accountID string) error {
	accountID = strings.TrimSpace(accountID)
	if accountID != "" {
		found := false
		if s.Accounts != nil {
			accounts := s.Accounts.AccountsSnapshotReadOnly()
			for i := range accounts {
				a := &accounts[i]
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
	err := s.UpdateConfig(func(cfg *model.AppConfig) error {
		cfg.OfficialCatalogAccountID = accountID
		return nil
	})
	if err == nil {
		s.State.generation.Add(1)
		s.EmitHealth()
	}
	return err
}

// ObservedEmail 只读取匹配宿主，保留“未观察到”和“已退出登录”的差异。
func ObservedEmail(hosts []model.HostDetailedStatus, key string) (string, bool) {
	for _, h := range hosts {
		if h.IsRunning && (h.Type == key || (key == model.HostTypeVSCode && h.Type == model.HostTypeExtension)) {
			return strings.ToLower(strings.TrimSpace(model.StringOrEmpty(h.ActiveEmail))), true
		}
	}
	return "", false
}

// 与账号页 resolveAccountHostEmails 对齐：存在的 key（含空值）是权威状态，
// 仅缺 key 时读取对应运行中宿主的观测邮箱，不能把 app_cli 聚合身份分配给单个宿主。
func HostEmail(host string, emails map[string]string, hosts []model.HostDetailedStatus) string {
	host = model.NormalizeOfficialCatalogHostType(host)
	if host == "" {
		return ""
	}
	key := model.HostEmailKey(host)
	if email, present := emails[key]; present {
		return strings.ToLower(strings.TrimSpace(email))
	}
	email, _ := ObservedEmail(hosts, key)
	return email
}

func (s Resolver) Account(host string) (*model.AccountInfo, error) {
	id := ""
	if cfg := s.Config.ReadOnlySnapshot(); cfg != nil {
		id = cfg.OfficialCatalogAccountID
	}
	var hosts []model.HostDetailedStatus
	if id == "" {
		hosts = s.Hosts.ReadOnlyObserved()
	}
	account, err := s.readOnlyAccount(host, id, hosts)
	if err != nil {
		return nil, err
	}
	return new(store.SnapshotAccount(*account)), nil
}

func (s Resolver) readOnlyAccount(host, id string, hosts []model.HostDetailedStatus) (*model.AccountInfo, error) {
	email := ""
	if id == "" {
		email = HostEmail(host, s.ActiveEmails(), hosts)
		if email == "" {
			return nil, network.AccountAuthError("所选宿主当前未登录账号，请登录或选择已录入账号")
		}
	}
	if s.Accounts != nil {
		accounts := s.Accounts.AccountsSnapshotReadOnly()
		for i := range accounts {
			a := &accounts[i]
			if (id != "" && a.ID == id) || (id == "" && strings.EqualFold(strings.TrimSpace(a.Profile.Email), email)) {
				return a, nil
			}
		}
	}
	if id != "" {
		return nil, network.AccountAuthError("所选官方目录账号不存在，请重新选择")
	}
	return nil, network.AccountAuthError("所选宿主当前登录账号尚未录入，请先添加账号")
}

// Source 在 probe 锁内用于原子校验，只读取内存状态，不能探测宿主或执行 I/O。
func (s Resolver) Source() catalog.Source {
	pref, id := model.OfficialCatalogHostAuto, ""
	if cfg := s.Config.ReadOnlySnapshot(); cfg != nil {
		pref = model.NormalizeOfficialCatalogHostPreference(cfg.OfficialCatalogHost)
		id = cfg.OfficialCatalogAccountID
	}
	hosts := s.Hosts.ReadOnlyObserved()
	host := model.ResolveEffectiveOfficialCatalogHost(pref, hosts)
	if len(hosts) == 0 && pref != model.OfficialCatalogHostAuto {
		host = pref
	}
	source := catalog.Source{Host: host, Generation: s.State.generation.Load(), EditorBuild: s.Profiles.EditorBuild(host)}
	if a, err := s.readOnlyAccount(source.Host, id, hosts); err == nil {
		source.AccountID = a.ID
	}
	return source
}

// SetOfficialCatalogHost 更新模型配置中使用的官方宿主（auto/app/cli/extension/ide）。
func (s *Service) SetOfficialCatalogHost(host string) error {
	normalized := model.NormalizeOfficialCatalogHostPreference(host)
	err := s.UpdateConfig(func(cfg *model.AppConfig) error {
		cfg.OfficialCatalogHost = normalized
		return nil
	})
	if err == nil {
		s.State.generation.Add(1)
		s.EmitHealth()
	}
	return err
}
