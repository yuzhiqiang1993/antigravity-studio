package browsermgr

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/browser"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const defaultTestBrowserURL = "https://accounts.google.com/"

type pendingOAuthBind struct {
	target model.BrowserLaunchTarget
}

// Coordinator 保存进程内与 OAuth 联动的瞬时状态（零值安全，挂在 StudioService 上）。
type Coordinator struct {
	mu          sync.Mutex
	pendingBind *pendingOAuthBind
}

// SetPendingOAuthBinding 记录下一次 OAuth 成功入库后需要自动绑定给新账号的浏览器目标。
func (c *Coordinator) SetPendingOAuthBinding(target model.BrowserLaunchTarget) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.pendingBind = &pendingOAuthBind{target: target}
	c.mu.Unlock()
}

// ClearPendingOAuthBinding 清理尚未消费的 OAuth 自动绑定状态。
func (c *Coordinator) ClearPendingOAuthBinding() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.pendingBind = nil
	c.mu.Unlock()
}

// ConsumePendingOAuthBinding 取出并清空待自动绑定的目标。
func (c *Coordinator) ConsumePendingOAuthBinding() (model.BrowserLaunchTarget, bool) {
	if c == nil {
		return model.BrowserLaunchTarget{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pendingBind == nil {
		return model.BrowserLaunchTarget{}, false
	}
	t := c.pendingBind.target
	c.pendingBind = nil
	return t, true
}

// Service 编排浏览器探测、托管 Profile CRUD、账号绑定和统一外链打开。
type Service struct {
	Config       *store.ConfigStore
	Accounts     *store.AccountStore
	Paths        *store.AppDataPaths
	Coord        *Coordinator
	UpdateConfig func(func(*model.AppConfig) error) (model.AppConfig, error)
}

func (s *Service) profilesRoot() string {
	if s.Paths == nil {
		return ""
	}
	return s.Paths.BrowserProfilesDir()
}

func (s *Service) currentBrowserConfig() model.ExternalBrowserConfig {
	if s.Config == nil {
		return model.ExternalBrowserConfig{}
	}
	return s.Config.Get().ExternalBrowser
}

func (s *Service) saveBrowserConfig(mutate func(*model.ExternalBrowserConfig) error) error {
	if s.UpdateConfig != nil {
		_, err := s.UpdateConfig(func(cfg *model.AppConfig) error {
			return mutate(&cfg.ExternalBrowser)
		})
		return err
	}
	if s.Config == nil {
		return fmt.Errorf("config store is not initialized")
	}
	return s.Config.Update(func(cfg *model.AppConfig) error {
		return mutate(&cfg.ExternalBrowser)
	})
}

// ListEnvironment 扫描本机浏览器与系统 Profile，并组装所有托管 Profile 视图（含运行态与磁盘占用）。
func (s *Service) ListEnvironment() model.BrowserEnvironmentSnapshot {
	cfg := s.currentBrowserConfig()
	rootDir := s.profilesRoot()
	browsers, sysProfiles := browser.ScanEnvironment(cfg.CustomBrowsers)
	running := browser.RunningManagedProfileIDs(rootDir)

	browserByID := make(map[string]model.DetectedBrowser, len(browsers))
	for _, b := range browsers {
		browserByID[b.ID] = b
	}

	boundByProfile := make(map[string][]string)
	bindings := make(map[string]model.BrowserLaunchTarget, len(cfg.AccountBindings))
	for accID, target := range cfg.AccountBindings {
		bindings[accID] = target
		if target.Mode == model.BrowserTargetManagedProfile && target.ProfileID != "" {
			boundByProfile[target.ProfileID] = append(boundByProfile[target.ProfileID], accID)
		}
	}
	for pid := range boundByProfile {
		slices.Sort(boundByProfile[pid])
	}

	managedViews := make([]model.ManagedBrowserProfileView, 0, len(cfg.ManagedProfiles))
	for _, mp := range cfg.ManagedProfiles {
		bInfo := browserByID[mp.BrowserID]
		dirPath, _ := browser.SafeManagedProfileDir(rootDir, mp.ID)
		bound := boundByProfile[mp.ID]
		if bound == nil {
			bound = []string{}
		}
		browserName := bInfo.Name
		if browserName == "" {
			browserName = mp.BrowserID
		}
		managedViews = append(managedViews, model.ManagedBrowserProfileView{
			ID:               mp.ID,
			Name:             mp.Name,
			BrowserID:        mp.BrowserID,
			BrowserName:      browserName,
			BrowserEngine:    bInfo.Engine,
			BrowserAvailable: bInfo.Available,
			ProxyMode:        model.NormalizeBrowserProxyMode(mp.ProxyMode),
			Note:             mp.Note,
			DirectoryPath:    dirPath,
			DiskBytes:        browser.ComputeDirSize(dirPath),
			IsRunning:        running[mp.ID],
			BoundAccountIDs:  bound,
			CreatedAt:        mp.CreatedAt,
			UpdatedAt:        mp.UpdatedAt,
		})
	}

	return model.BrowserEnvironmentSnapshot{
		Browsers:        browsers,
		SystemProfiles:  sysProfiles,
		ManagedProfiles: managedViews,
		DefaultTarget:   cfg.EffectiveDefaultTarget(),
		AccountBindings: bindings,
		ProfilesRootDir: rootDir,
	}
}

// OpenURL 统一按「覆盖目标 > 账号绑定 > 全局默认 > 系统默认」打开外链，并自动解析代理透传。
func (s *Service) OpenURL(ctx context.Context, rawURL string, accountID string, override *model.BrowserLaunchTarget) (model.ExternalURLOpenResult, error) {
	if strings.TrimSpace(rawURL) == "" {
		rawURL = defaultTestBrowserURL
	}
	var appCfg model.AppConfig
	if s.Config != nil {
		appCfg = s.Config.Get()
	}
	effectiveTarget := browser.ResolveEffectiveTarget(appCfg.ExternalBrowser, accountID, override)
	accountProxy := s.resolveAccountProxyForLaunch(appCfg.ExternalBrowser, accountID, effectiveTarget)
	return browser.OpenURL(ctx, rawURL, browser.OpenOptions{
		Config:         appCfg.ExternalBrowser,
		ProfilesRoot:   s.profilesRoot(),
		AccountID:      accountID,
		AccountProxy:   accountProxy,
		GlobalOutbound: appCfg.OutboundProxy,
		ExplicitTarget: override,
	})
}

func (s *Service) resolveAccountProxyForLaunch(
	cfg model.ExternalBrowserConfig,
	accountID string,
	effectiveTarget model.BrowserLaunchTarget,
) *model.AccountProxyConfig {
	if s.Accounts == nil {
		return nil
	}
	lookupID := strings.TrimSpace(accountID)
	// 从管理面板直接打开某托管环境时，若仅绑定了单个账号则自动继承该账号代理。
	if lookupID == "" && effectiveTarget.Mode == model.BrowserTargetManagedProfile && effectiveTarget.ProfileID != "" {
		var matched []string
		for accID, target := range cfg.AccountBindings {
			if target.Mode == model.BrowserTargetManagedProfile && target.ProfileID == effectiveTarget.ProfileID {
				matched = append(matched, accID)
			}
		}
		if len(matched) == 1 {
			lookupID = matched[0]
		}
	}
	if lookupID == "" {
		return nil
	}
	for _, acc := range s.Accounts.AccountsSnapshotReadOnly() {
		if acc.ID == lookupID {
			return acc.ProxyConfig
		}
	}
	return nil
}

// SetDefaultTarget 设置全局默认外链浏览器目标。
func (s *Service) SetDefaultTarget(target model.BrowserLaunchTarget) error {
	norm, err := model.NormalizeBrowserLaunchTarget(target)
	if err != nil {
		return err
	}
	return s.saveBrowserConfig(func(cfg *model.ExternalBrowserConfig) error {
		if norm.Mode == model.BrowserTargetSystemDefault {
			cfg.DefaultTarget = nil
			return nil
		}
		if err := validateTargetExists(*cfg, norm); err != nil {
			return err
		}
		cp := norm
		cfg.DefaultTarget = &cp
		return nil
	})
}

// BindAccountTarget 绑定指定账号的外链浏览器目标；传入 system_default 表示解除绑定并恢复跟随全局。
func (s *Service) BindAccountTarget(accountID string, target model.BrowserLaunchTarget) error {
	trimmedID := strings.TrimSpace(accountID)
	if trimmedID == "" {
		return fmt.Errorf("account id is required")
	}
	norm, err := model.NormalizeBrowserLaunchTarget(target)
	if err != nil {
		return err
	}
	return s.saveBrowserConfig(func(cfg *model.ExternalBrowserConfig) error {
		if norm.Mode == model.BrowserTargetSystemDefault {
			if cfg.AccountBindings != nil {
				delete(cfg.AccountBindings, trimmedID)
			}
			return nil
		}
		if err := validateTargetExists(*cfg, norm); err != nil {
			return err
		}
		if cfg.AccountBindings == nil {
			cfg.AccountBindings = make(map[string]model.BrowserLaunchTarget)
		}
		cfg.AccountBindings[trimmedID] = norm
		return nil
	})
}

// UnbindAccount 删除账号时仅解除浏览器绑定，不删除托管目录本身。
func (s *Service) UnbindAccount(accountID string) {
	trimmedID := strings.TrimSpace(accountID)
	if trimmedID == "" {
		return
	}
	_ = s.saveBrowserConfig(func(cfg *model.ExternalBrowserConfig) error {
		if cfg.AccountBindings == nil {
			return nil
		}
		if _, ok := cfg.AccountBindings[trimmedID]; !ok {
			return nil
		}
		delete(cfg.AccountBindings, trimmedID)
		return nil
	})
}

func validateTargetExists(cfg model.ExternalBrowserConfig, target model.BrowserLaunchTarget) error {
	if target.Mode != model.BrowserTargetManagedProfile {
		return nil
	}
	for _, mp := range cfg.ManagedProfiles {
		if mp.ID == target.ProfileID {
			return nil
		}
	}
	return fmt.Errorf("managed browser profile %q does not exist", target.ProfileID)
}

func nowMillis() int64 {
	return time.Now().UnixMilli()
}
