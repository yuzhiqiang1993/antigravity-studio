package syncmgr

import (
	"context"
	"errors"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/syncvault"
)

// PasswordBookStore 解耦 syncmgr 与密码本实现包，保持单向依赖边界。
type PasswordBookStore interface {
	InspectFile() (exists bool, requiresMaster bool, err error)
	ExportEntries(ctx context.Context, master string, includeSecrets bool, profileKeyFn func(model.BrowserLaunchTarget) string) ([]model.PasswordBookBackupEntry, error)
	MergeEntries(ctx context.Context, master string, incoming []model.PasswordBookBackupEntry, includeSecrets bool, resolveAccountID func(email string) string, resolveProfile func(model.PasswordBookBackupEntry) model.BrowserLaunchTarget) (added, updated int, err error)
}

func (s *Coordinator) inspectPasswordBookStatus(ctx context.Context, cfg model.ExternalBrowserConfig) (exists, locked bool, count int) {
	if s.PasswordBook == nil {
		return false, false, 0
	}
	ex, reqMaster, err := s.PasswordBook.InspectFile()
	if err != nil || !ex {
		return false, false, 0
	}
	if reqMaster {
		return true, true, 0
	}
	entries, err := s.PasswordBook.ExportEntries(ctx, "", false, browserProfileKeyResolver(cfg))
	if err != nil {
		return true, true, 0
	}
	return true, false, len(entries)
}

func (s *Coordinator) readPasswordBookForSync(ctx context.Context, master string, includeSecrets bool, cfg model.ExternalBrowserConfig, required bool) ([]model.PasswordBookBackupEntry, bool, error) {
	if s.PasswordBook == nil {
		return nil, false, nil
	}
	exists, reqMaster, err := s.PasswordBook.InspectFile()
	if err != nil {
		if required {
			return nil, false, errors.New("无法读取本机密码本文件，请检查文件状态")
		}
		return nil, false, nil
	}
	if !exists {
		return nil, false, nil
	}
	if reqMaster && strings.TrimSpace(master) == "" {
		if required {
			return nil, true, errors.New("本机密码本已启用主密码保护，请提供密码本主密码后再操作")
		}
		return nil, true, nil
	}
	entries, err := s.PasswordBook.ExportEntries(ctx, master, includeSecrets, browserProfileKeyResolver(cfg))
	if err != nil {
		if required {
			return nil, reqMaster, errors.New("解锁本机密码本失败，请核对密码本主密码或本机钥匙串权限")
		}
		return nil, true, nil
	}
	return entries, false, nil
}

func (s *Coordinator) applyPasswordBookToLocal(ctx context.Context, master string, incoming []model.PasswordBookBackupEntry, includeSecrets bool) (added, updated int, err error) {
	if s.PasswordBook == nil || len(incoming) == 0 {
		return 0, 0, nil
	}
	clean := syncvault.SanitizePasswordBookEntries(incoming, includeSecrets)
	if len(clean) == 0 {
		return 0, 0, nil
	}
	var accounts []model.AccountInfo
	if s.Accounts != nil {
		accounts = s.Accounts.AccountsSnapshotReadOnly()
	}
	accByEmail := make(map[string]string, len(accounts))
	for _, acc := range accounts {
		if email := strings.ToLower(strings.TrimSpace(acc.Profile.Email)); email != "" {
			accByEmail[email] = acc.ID
		}
	}
	var browserCfg model.ExternalBrowserConfig
	if s.Config != nil {
		browserCfg = s.Config.Get().ExternalBrowser
	}
	profileByKey := make(map[string]string, len(browserCfg.ManagedProfiles))
	for _, mp := range browserCfg.ManagedProfiles {
		profileByKey[syncvault.BrowserProfileKey(mp)] = mp.ID
	}
	resolveAcc := func(email string) string {
		return accByEmail[strings.ToLower(strings.TrimSpace(email))]
	}
	resolveProf := func(item model.PasswordBookBackupEntry) model.BrowserLaunchTarget {
		switch item.ProfileMode {
		case model.BrowserTargetManagedProfile:
			if pid := profileByKey[strings.TrimSpace(item.ProfileKey)]; pid != "" {
				return model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: pid}
			}
		case model.BrowserTargetSystemProfile, model.BrowserTargetCustomBrowser:
			if item.ProfileBrowserID != "" {
				return model.BrowserLaunchTarget{
					Mode:              item.ProfileMode,
					BrowserID:         item.ProfileBrowserID,
					ProfileDirectory:  item.ProfileDirectory,
					NeedsConfirmation: true,
				}
			}
		}
		return model.BrowserLaunchTarget{}
	}
	added, updated, err = s.PasswordBook.MergeEntries(ctx, master, clean, includeSecrets, resolveAcc, resolveProf)
	if err != nil {
		return 0, 0, errors.New("合并写入本机密码本失败，请核对密码本主密码或系统钥匙串权限")
	}
	return added, updated, nil
}

func browserProfileKeyResolver(cfg model.ExternalBrowserConfig) func(model.BrowserLaunchTarget) string {
	byID := make(map[string]string, len(cfg.ManagedProfiles))
	for _, mp := range cfg.ManagedProfiles {
		byID[mp.ID] = syncvault.BrowserProfileKey(mp)
	}
	return func(target model.BrowserLaunchTarget) string {
		if target.Mode != model.BrowserTargetManagedProfile {
			return ""
		}
		return byID[target.ProfileID]
	}
}
