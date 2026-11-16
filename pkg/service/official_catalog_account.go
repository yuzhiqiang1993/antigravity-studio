package service

import (
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// SetOfficialCatalogAccount 选择官方目录账号；空字符串使用所选宿主当前登录账号。
func (s *StudioService) SetOfficialCatalogAccount(accountID string) error {
	accountID = strings.TrimSpace(accountID)
	if accountID != "" {
		found := false
		if s.accountStore != nil {
			for _, a := range s.accountStore.GetAccounts() {
				if a.ID == accountID {
					found = true
					break
				}
			}
		}
		if !found {
			return fmt.Errorf("所选官方目录账号不存在，请重新选择")
		}
	}
	err := s.updateConfigAndWakePoller(func(cfg *model.AppConfig) error {
		cfg.OfficialCatalogAccountID = accountID
		return nil
	})
	if err == nil {
		s.officialCatalogGeneration.Add(1)
	}
	return err
}

// 与账号页 resolveAccountHostEmails 对齐：存在的 key（含空值）是权威状态，
// 仅缺 key 时读取对应运行中宿主的观测邮箱，不能把 app_cli 聚合身份分配给单个宿主。
func officialCatalogHostEmail(host string, emails map[string]string, hosts []model.HostDetailedStatus) string {
	host = model.NormalizeOfficialCatalogHostType(host)
	if host == "" {
		return ""
	}
	key := host
	if key == model.HostTypeExtension {
		key = model.HostTypeVSCode
	}
	if email, present := emails[key]; present {
		return strings.ToLower(strings.TrimSpace(email))
	}
	for _, observed := range hosts {
		if observed.IsRunning && (observed.Type == key || (key == model.HostTypeVSCode && observed.Type == model.HostTypeExtension)) {
			if observed.ActiveEmail == nil {
				return ""
			}
			return strings.ToLower(strings.TrimSpace(*observed.ActiveEmail))
		}
	}
	return ""
}

func (s *StudioService) resolveOfficialCatalogAccount(host string) (*model.AccountInfo, error) {
	id := ""
	if s.configStore != nil {
		id = s.configStore.Get().OfficialCatalogAccountID
	}
	email := ""
	if id == "" {
		email = officialCatalogHostEmail(host, s.GetHostActiveEmails(), s.observedHostsSnapshot())
		if email == "" {
			return nil, fmt.Errorf("所选宿主当前未登录账号，请登录或选择已录入账号")
		}
	}
	if s.accountStore != nil {
		for _, a := range s.accountStore.GetAccounts() {
			if (id != "" && a.ID == id) || (id == "" && strings.EqualFold(strings.TrimSpace(a.Profile.Email), email)) {
				return &a, nil
			}
		}
	}
	if id != "" {
		return nil, fmt.Errorf("所选官方目录账号不存在，请重新选择")
	}
	return nil, fmt.Errorf("所选宿主当前登录账号尚未录入，请先添加账号")
}

// officialCatalogSource 在 probe 锁内用于原子校验，只读取内存状态，不能探测宿主或执行 I/O。
func (s *StudioService) officialCatalogSource() catalog.Source {
	pref := model.OfficialCatalogHostAuto
	if s.configStore != nil {
		pref = model.NormalizeOfficialCatalogHostPreference(s.configStore.Get().OfficialCatalogHost)
	}
	hosts := s.observedHostsSnapshot()
	host := model.ResolveEffectiveOfficialCatalogHost(pref, hosts)
	if len(hosts) == 0 && pref != model.OfficialCatalogHostAuto {
		host = pref
	}
	source := catalog.Source{Host: host, Generation: s.officialCatalogGeneration.Load()}
	if a, err := s.resolveOfficialCatalogAccount(source.Host); err == nil {
		source.AccountID = a.ID
	}
	return source
}
