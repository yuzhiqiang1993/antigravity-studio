package browsermgr

import (
	"cmp"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/browser"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// AccountEnvironment 仅供账号卡片展示名称、绑定及运行状态。无需读取系统 Profile、
// 统计目录体积或探测本机代理，完整环境只在配置和选择浏览器时读取。
func (s *Service) AccountEnvironment() model.BrowserEnvironmentSnapshot {
	root := s.profilesRoot()
	s.reconcileSharedProfiles(root)
	cfg := s.currentBrowserConfig()
	env := model.BrowserEnvironmentSnapshot{DefaultTarget: cfg.EffectiveDefaultTarget(), AccountBindings: cfg.AccountBindings}
	if len(cfg.ManagedProfiles) == 0 && len(cfg.AccountBindings) == 0 && env.DefaultTarget.BrowserID == "" {
		return env
	}
	env.Browsers = browser.DetectBrowsers(cfg.CustomBrowsers)
	if len(cfg.ManagedProfiles) == 0 {
		return env
	}
	names := make(map[string]string, len(env.Browsers))
	for _, b := range env.Browsers {
		names[b.ID] = b.Name
	}
	running := browser.RunningManagedProfileDirs(root, collectExternalProfileDirs(root, cfg.ManagedProfiles))
	env.ManagedProfiles = make([]model.ManagedBrowserProfileView, 0, len(cfg.ManagedProfiles))
	for _, mp := range cfg.ManagedProfiles {
		dir, _, err := browser.ResolveManagedProfileDir(root, mp)
		env.ManagedProfiles = append(env.ManagedProfiles, model.ManagedBrowserProfileView{
			ID: mp.ID, Name: mp.Name, BrowserName: cmp.Or(names[mp.BrowserID], mp.BrowserID, mp.SyncBrowserEngine, mp.SyncBrowserID),
			IsRunning: err == nil && browser.IsProfileDirRunning(running, dir),
		})
	}
	return env
}

// reconcileSharedProfiles 扫描共享根目录中尚未登记的独立 Profile 目录（含从 AccountDock 迁入的邮箱目录），
// 自动认领进托管列表，并仅对首次新发现的邮箱目录为当前未绑定的同邮箱 Studio 账号建立默认关联（绝不覆盖已有绑定）。
func (s *Service) reconcileSharedProfiles(rootDir string) {
	if strings.TrimSpace(rootDir) == "" || s.Config == nil {
		return
	}
	discovered := browser.DiscoverSharedProfiles(rootDir)
	if len(discovered) == 0 {
		return
	}
	cfg := s.currentBrowserConfig()
	newItems := findUnregisteredSharedProfiles(cfg, rootDir, discovered)
	if len(newItems) == 0 {
		return
	}
	emailToAccID := s.indexAccountsByEmail()
	now := nowMillis()
	_ = s.saveBrowserConfig(func(live *model.ExternalBrowserConfig) error {
		pending := findUnregisteredSharedProfiles(*live, rootDir, discovered)
		if len(pending) == 0 {
			return nil
		}
		usedIDs := indexManagedProfileIDs(live.ManagedProfiles)
		for _, item := range pending {
			id := item.DirName
			if usedIDs[id] {
				id = browser.GenerateManagedProfileID()
			}
			usedIDs[id] = true
			live.ManagedProfiles = append(live.ManagedProfiles, model.ManagedBrowserProfile{
				ID:            id,
				Name:          item.DisplayName,
				BrowserID:     item.BrowserID,
				ProxyMode:     model.BrowserProxyModeAccount,
				DirectoryPath: item.DirName,
				CreatedAt:     now,
				UpdatedAt:     now,
			})
			if item.IsEmailDir {
				bindUnboundAccountByEmail(live, emailToAccID, item.DirName, id)
			}
		}
		return nil
	})
}

func findUnregisteredSharedProfiles(
	cfg model.ExternalBrowserConfig,
	rootDir string,
	discovered []browser.DiscoveredSharedProfile,
) []browser.DiscoveredSharedProfile {
	knownPaths := make(map[string]bool, len(cfg.ManagedProfiles))
	for _, mp := range cfg.ManagedProfiles {
		if dirPath, _, err := browser.ResolveManagedProfileDir(rootDir, mp); err == nil {
			knownPaths[browser.NormalizeProfilePathKey(dirPath)] = true
		}
	}
	var out []browser.DiscoveredSharedProfile
	for _, item := range discovered {
		if knownPaths[browser.NormalizeProfilePathKey(item.DirPath)] {
			continue
		}
		out = append(out, item)
	}
	return out
}

func indexManagedProfileIDs(items []model.ManagedBrowserProfile) map[string]bool {
	used := make(map[string]bool, len(items))
	for _, item := range items {
		used[item.ID] = true
	}
	return used
}

func (s *Service) indexAccountsByEmail() map[string]string {
	result := make(map[string]string)
	if s.Accounts == nil {
		return result
	}
	for _, acc := range s.Accounts.AccountsSnapshotReadOnly() {
		email := browser.NormalizeManagedEmailDir(acc.Profile.Email)
		if email != "" {
			if _, exists := result[email]; !exists {
				result[email] = acc.ID
			}
		}
	}
	return result
}

func bindUnboundAccountByEmail(
	cfg *model.ExternalBrowserConfig,
	emailToAccID map[string]string,
	emailDirName string,
	profileID string,
) {
	accID := emailToAccID[strings.ToLower(strings.TrimSpace(emailDirName))]
	if accID == "" {
		return
	}
	if cfg.AccountBindings != nil {
		if _, alreadyBound := cfg.AccountBindings[accID]; alreadyBound {
			return
		}
	}
	if cfg.AccountBindings == nil {
		cfg.AccountBindings = make(map[string]model.BrowserLaunchTarget)
	}
	cfg.AccountBindings[accID] = model.BrowserLaunchTarget{
		Mode:      model.BrowserTargetManagedProfile,
		ProfileID: profileID,
	}
}

// SetLaunchURLs 设置主动拉起浏览器时默认打开的网址列表；传入空列表或单条默认 Google 首页时恢复缺省值。
func (s *Service) SetLaunchURLs(urls []string) error {
	norm, err := model.NormalizeBrowserLaunchURLs(urls)
	if err != nil {
		return err
	}
	if len(norm) == 1 && norm[0] == model.DefaultBrowserLaunchURL {
		norm = nil
	}
	return s.saveBrowserConfig(func(cfg *model.ExternalBrowserConfig) error {
		cfg.LaunchURLs = norm
		return nil
	})
}
