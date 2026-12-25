package browsermgr

import (
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/browser"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// CreateManagedProfile 创建新的 Studio 托管独立 Profile，并按需立即绑定指定账号。
func (s *Service) CreateManagedProfile(req model.CreateManagedBrowserProfileRequest) (model.ManagedBrowserProfile, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return model.ManagedBrowserProfile{}, fmt.Errorf("profile name is required")
	}
	browserID := strings.TrimSpace(req.BrowserID)
	if browserID == "" {
		return model.ManagedBrowserProfile{}, fmt.Errorf("browser id is required")
	}

	cfgSnapshot := s.currentBrowserConfig()
	browsers := browser.DetectBrowsers(cfgSnapshot.CustomBrowsers)
	var chosen *model.DetectedBrowser
	for i := range browsers {
		if browsers[i].ID == browserID {
			chosen = &browsers[i]
			break
		}
	}
	if chosen == nil || !chosen.Available {
		return model.ManagedBrowserProfile{}, fmt.Errorf("browser %q is unavailable", browserID)
	}
	if !chosen.SupportsProfiles {
		return model.ManagedBrowserProfile{}, fmt.Errorf("browser %q does not support isolated profiles", chosen.Name)
	}

	profileID := browser.GenerateManagedProfileID()
	if _, err := browser.EnsureManagedProfileDir(s.profilesRoot(), profileID); err != nil {
		return model.ManagedBrowserProfile{}, err
	}

	now := nowMillis()
	created := model.ManagedBrowserProfile{
		ID:        profileID,
		Name:      name,
		BrowserID: browserID,
		ProxyMode: model.NormalizeBrowserProxyMode(req.ProxyMode),
		Note:      strings.TrimSpace(req.Note),
		CreatedAt: now,
		UpdatedAt: now,
	}
	bindAccID := strings.TrimSpace(req.BindAccountID)
	if err := s.saveBrowserConfig(func(cfg *model.ExternalBrowserConfig) error {
		cfg.ManagedProfiles = append(cfg.ManagedProfiles, created)
		if bindAccID != "" {
			if cfg.AccountBindings == nil {
				cfg.AccountBindings = make(map[string]model.BrowserLaunchTarget)
			}
			cfg.AccountBindings[bindAccID] = model.BrowserLaunchTarget{
				Mode:      model.BrowserTargetManagedProfile,
				ProfileID: created.ID,
			}
		}
		return nil
	}); err != nil {
		_ = browser.DeleteManagedProfileDir(s.profilesRoot(), profileID)
		return model.ManagedBrowserProfile{}, err
	}
	return created, nil
}

// UpdateManagedProfile 更新托管 Profile 名称、备注、代理策略以及可选的账号绑定关系（不修改锁定浏览器内核）。
func (s *Service) UpdateManagedProfile(req model.UpdateManagedBrowserProfileRequest) (model.ManagedBrowserProfile, error) {
	id := strings.TrimSpace(req.ID)
	name := strings.TrimSpace(req.Name)
	if id == "" || name == "" {
		return model.ManagedBrowserProfile{}, fmt.Errorf("profile id and name are required")
	}
	var updated model.ManagedBrowserProfile
	err := s.saveBrowserConfig(func(cfg *model.ExternalBrowserConfig) error {
		idx := -1
		for i := range cfg.ManagedProfiles {
			if cfg.ManagedProfiles[i].ID == id {
				idx = i
				break
			}
		}
		if idx < 0 {
			return fmt.Errorf("managed browser profile %q not found", id)
		}
		mp := cfg.ManagedProfiles[idx]
		mp.Name = name
		mp.ProxyMode = model.NormalizeBrowserProxyMode(req.ProxyMode)
		mp.Note = strings.TrimSpace(req.Note)
		mp.UpdatedAt = nowMillis()
		cfg.ManagedProfiles[idx] = mp
		updated = mp

		if req.UpdateBinding {
			bindAccID := strings.TrimSpace(req.BindAccountID)
			for accID, target := range cfg.AccountBindings {
				if target.Mode == model.BrowserTargetManagedProfile && target.ProfileID == id && accID != bindAccID {
					delete(cfg.AccountBindings, accID)
				}
			}
			if bindAccID != "" {
				if cfg.AccountBindings == nil {
					cfg.AccountBindings = make(map[string]model.BrowserLaunchTarget)
				}
				cfg.AccountBindings[bindAccID] = model.BrowserLaunchTarget{
					Mode:      model.BrowserTargetManagedProfile,
					ProfileID: id,
				}
			}
		}
		return nil
	})
	return updated, err
}

// DeleteManagedProfile 删除托管 Profile 目录及其配置引用（运行中时拒绝删除，防止损坏文件锁）。
func (s *Service) DeleteManagedProfile(profileID string) error {
	id := strings.TrimSpace(profileID)
	if !browser.IsValidManagedProfileID(id) {
		return fmt.Errorf("invalid managed browser profile id: %q", id)
	}
	rootDir := s.profilesRoot()
	if browser.RunningManagedProfileIDs(rootDir)[id] {
		return fmt.Errorf("profile is currently running; please close its browser window first")
	}
	if err := browser.DeleteManagedProfileDir(rootDir, id); err != nil {
		return err
	}
	return s.saveBrowserConfig(func(cfg *model.ExternalBrowserConfig) error {
		next := make([]model.ManagedBrowserProfile, 0, len(cfg.ManagedProfiles))
		for _, mp := range cfg.ManagedProfiles {
			if mp.ID != id {
				next = append(next, mp)
			}
		}
		cfg.ManagedProfiles = next
		if cfg.DefaultTarget != nil && cfg.DefaultTarget.Mode == model.BrowserTargetManagedProfile && cfg.DefaultTarget.ProfileID == id {
			cfg.DefaultTarget = nil
		}
		for accID, target := range cfg.AccountBindings {
			if target.Mode == model.BrowserTargetManagedProfile && target.ProfileID == id {
				delete(cfg.AccountBindings, accID)
			}
		}
		return nil
	})
}

// ClearManagedProfileCache 仅清理托管 Profile 缓存文件，保留 Cookies 与登录态。
func (s *Service) ClearManagedProfileCache(profileID string) (int64, error) {
	id := strings.TrimSpace(profileID)
	if !browser.IsValidManagedProfileID(id) {
		return 0, fmt.Errorf("invalid managed browser profile id: %q", id)
	}
	rootDir := s.profilesRoot()
	if browser.RunningManagedProfileIDs(rootDir)[id] {
		return 0, fmt.Errorf("profile is currently running; please close its browser window first")
	}
	return browser.ClearManagedProfileCache(rootDir, id)
}

// CloseManagedProfile 关闭指定托管 Profile 正在运行的浏览器主进程。
func (s *Service) CloseManagedProfile(profileID string) error {
	return browser.CloseManagedProfileInstance(s.profilesRoot(), strings.TrimSpace(profileID))
}

// AddCustomBrowser 手动登记本机浏览器可执行文件路径（支持可选额外启动参数）。
func (s *Service) AddCustomBrowser(req model.AddCustomBrowserRequest) (model.CustomBrowserEntry, error) {
	name := strings.TrimSpace(req.Name)
	exePath := strings.TrimSpace(req.ExecutablePath)
	extraArgs := strings.TrimSpace(req.ExtraArgs)
	if name == "" || exePath == "" {
		return model.CustomBrowserEntry{}, fmt.Errorf("browser name and executable path are required")
	}
	if _, err := model.ParseHostLaunchArgs(extraArgs); err != nil {
		return model.CustomBrowserEntry{}, fmt.Errorf("invalid extra launch args: %w", err)
	}
	entry := model.CustomBrowserEntry{
		ID:             browser.GenerateCustomBrowserID(),
		Name:           name,
		Engine:         model.NormalizeBrowserEngine(req.Engine),
		ExecutablePath: exePath,
		ExtraArgs:      extraArgs,
	}
	if err := s.saveBrowserConfig(func(cfg *model.ExternalBrowserConfig) error {
		cfg.CustomBrowsers = append(cfg.CustomBrowsers, entry)
		return nil
	}); err != nil {
		return model.CustomBrowserEntry{}, err
	}
	return entry, nil
}

// RemoveCustomBrowser 移除自定义浏览器条目并清理悬空的默认/账号引用（托管 Profile 保留记录但标记不可用）。
func (s *Service) RemoveCustomBrowser(browserID string) error {
	id := strings.TrimSpace(browserID)
	if id == "" {
		return fmt.Errorf("browser id is required")
	}
	return s.saveBrowserConfig(func(cfg *model.ExternalBrowserConfig) error {
		next := make([]model.CustomBrowserEntry, 0, len(cfg.CustomBrowsers))
		for _, item := range cfg.CustomBrowsers {
			if item.ID != id {
				next = append(next, item)
			}
		}
		cfg.CustomBrowsers = next
		if cfg.DefaultTarget != nil && cfg.DefaultTarget.BrowserID == id {
			cfg.DefaultTarget = nil
		}
		for accID, target := range cfg.AccountBindings {
			if target.BrowserID == id {
				delete(cfg.AccountBindings, accID)
			}
		}
		return nil
	})
}
