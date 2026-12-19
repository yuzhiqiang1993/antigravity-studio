package accountmgr

import (
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// app_cli 是展示用聚合值，不是任何一个宿主的凭据来源。
func proxyHostActiveEmail(emails map[string]string, clientSource string) string {
	hostType := model.NormalizeOfficialCatalogHostType(clientSource)
	if hostType == "" {
		return ""
	}
	if hostType == model.HostTypeExtension {
		hostType = model.HostTypeVSCode
	}
	return strings.TrimSpace(emails[hostType])
}

func (s *Service) ProxyHostEmail(clientSource string) string {
	return proxyHostActiveEmail(s.HostSync.ActiveHostEmails(), clientSource)
}

// HostEmails 按固定次序保留四个独立宿主的登录状态，包括未登录的空位。
func (s *Service) HostEmails() []string {
	emails := s.HostSync.ActiveHostEmails()
	return []string{emails[model.HostTypeIDE], emails[model.HostTypeApp], emails[model.HostTypeCLI], emails[model.HostTypeVSCode]}
}

// HostIDs 使备用候选预览与网关的账户证据一致，按宿主顺序去重。
func (s *Service) HostIDs() []string {
	emails := s.HostEmails()
	accounts := s.Accounts.AccountsSnapshotReadOnly()
	var ids []string
	seen := make(map[string]bool, len(emails))
	for _, email := range emails {
		email = strings.TrimSpace(email)
		if email == "" {
			continue
		}
		for i := range accounts {
			a := &accounts[i]
			if a.ID != "" && !seen[a.ID] && strings.EqualFold(a.Profile.Email, email) {
				seen[a.ID] = true
				ids = append(ids, a.ID)
			}
		}
	}
	return ids
}
