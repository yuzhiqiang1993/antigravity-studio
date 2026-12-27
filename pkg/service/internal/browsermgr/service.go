package browsermgr

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/browser"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type pendingOAuthBind struct {
	state  string
	target model.BrowserLaunchTarget
}

// Coordinator 保存进程内与 OAuth 联动及指纹 CDP 守护协程的瞬时状态（零值安全，挂在 StudioService 上）。
type Coordinator struct {
	mu          sync.Mutex
	pendingBind *pendingOAuthBind
	daemons     *browser.FingerprintDaemonRegistry
}

// DaemonRegistry 返回（惰性初始化）独立浏览器 CDP 指纹守护注册表。
func (c *Coordinator) DaemonRegistry() *browser.FingerprintDaemonRegistry {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.daemons == nil {
		c.daemons = browser.NewFingerprintDaemonRegistry()
	}
	return c.daemons
}

// Close 优雅停止全部独立浏览器 CDP 指纹守护协程（仅断开守护通道，不强杀已打开的浏览器窗口）。
func (c *Coordinator) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	reg := c.daemons
	c.mu.Unlock()
	if reg != nil {
		reg.Close()
	}
}

// SetPendingOAuthBinding 只记录已用指定浏览器打开的这一轮授权。
func (c *Coordinator) SetPendingOAuthBinding(state string, target model.BrowserLaunchTarget) {
	if c == nil || state == "" {
		return
	}
	c.mu.Lock()
	c.pendingBind = &pendingOAuthBind{state: state, target: target}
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
func (c *Coordinator) ConsumePendingOAuthBinding(state string) (model.BrowserLaunchTarget, bool) {
	if c == nil {
		return model.BrowserLaunchTarget{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pendingBind == nil || c.pendingBind.state != state {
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

func (s *Service) defaultProfilesRoot() string {
	if s.Paths == nil {
		return ""
	}
	return s.Paths.BrowserProfilesDir()
}

func (s *Service) profilesRoot() string {
	cfg := s.currentBrowserConfig()
	if custom := strings.TrimSpace(cfg.ProfilesRootDir); custom != "" {
		return filepath.Clean(custom)
	}
	return s.defaultProfilesRoot()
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

// ListEnvironment 扫描本机浏览器、系统 Profile、托管独立环境及本机可用代理候选，并计算每个环境的生效代理状态。
func (s *Service) ListEnvironment() model.BrowserEnvironmentSnapshot {
	env, _ := s.Environment(context.Background(), true)
	for i, m := range env.ManagedProfiles {
		env.ManagedProfiles[i].DiskBytes = browser.ComputeDirSize(m.DirectoryPath)
	}
	return env
}

// Environment 读取浏览器元数据。选择器只要可启动目标，目录大小由展示它的调用方统计。
func (s *Service) Environment(ctx context.Context, details bool) (model.BrowserEnvironmentSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return model.BrowserEnvironmentSnapshot{}, err
	}
	rootDir := s.profilesRoot()
	s.reconcileSharedProfiles(rootDir)

	var appCfg model.AppConfig
	if s.Config != nil {
		appCfg = s.Config.Get()
	}
	return s.environment(ctx, details, rootDir, appCfg)
}

func (s *Service) environment(ctx context.Context, details bool, rootDir string, appCfg model.AppConfig) (model.BrowserEnvironmentSnapshot, error) {
	cfg := appCfg.ExternalBrowser
	var accounts []model.AccountInfo
	if details && s.Accounts != nil {
		accounts = s.Accounts.AccountsSnapshotReadOnly()
	}
	browsers, sysProfiles := browser.ScanEnvironment(cfg.CustomBrowsers)
	if err := ctx.Err(); err != nil {
		return model.BrowserEnvironmentSnapshot{}, err
	}
	extraDirs := collectExternalProfileDirs(rootDir, cfg.ManagedProfiles)
	running := browser.RunningManagedProfileDirs(rootDir, extraDirs)
	var proxyHints []model.LocalProxyHint
	if details && ctx.Err() == nil {
		proxyHints = browser.ScanLocalProxyHints(appCfg.OutboundProxy, accounts)
	}

	browserByID := make(map[string]model.DetectedBrowser, len(browsers))
	for _, b := range browsers {
		browserByID[b.ID] = b
	}
	accountsByID := make(map[string]model.AccountInfo, len(accounts))
	for _, acc := range accounts {
		accountsByID[acc.ID] = acc
	}

	boundByProfile, bindings := buildBindingIndexes(cfg.AccountBindings)
	managedViews := buildManagedProfileViews(
		ctx, details, cfg.ManagedProfiles, rootDir, browserByID, boundByProfile, accountsByID,
		appCfg.OutboundProxy, proxyHints, running,
	)

	return model.BrowserEnvironmentSnapshot{
		Browsers:               browsers,
		SystemProfiles:         sysProfiles,
		ManagedProfiles:        managedViews,
		DefaultTarget:          cfg.EffectiveDefaultTarget(),
		AccountBindings:        bindings,
		ProfilesRootDir:        rootDir,
		DefaultProfilesRootDir: s.defaultProfilesRoot(),
		LaunchURLs:             cfg.EffectiveLaunchURLs(),
		DefaultLaunchURLs:      []string{model.DefaultBrowserLaunchURL},
		LocalProxyHints:        proxyHints,
	}, ctx.Err()
}

func collectExternalProfileDirs(rootDir string, profiles []model.ManagedBrowserProfile) []string {
	var extras []string
	for _, mp := range profiles {
		dirPath, isExternal, err := browser.ResolveManagedProfileDir(rootDir, mp)
		if err == nil && isExternal {
			extras = append(extras, dirPath)
		}
	}
	return extras
}

func buildBindingIndexes(raw map[string]model.BrowserLaunchTarget) (map[string][]string, map[string]model.BrowserLaunchTarget) {
	boundByProfile := make(map[string][]string)
	bindings := make(map[string]model.BrowserLaunchTarget, len(raw))
	for accID, target := range raw {
		bindings[accID] = target
		if target.Mode == model.BrowserTargetManagedProfile && target.ProfileID != "" {
			boundByProfile[target.ProfileID] = append(boundByProfile[target.ProfileID], accID)
		}
	}
	for pid := range boundByProfile {
		slices.Sort(boundByProfile[pid])
	}
	return boundByProfile, bindings
}

// 选择器与管理页共享可用性判定。路径和代理等详情只用于管理页。
func managedProfileChoice(root string, mp model.ManagedBrowserProfile, b model.DetectedBrowser, running map[string]bool) (model.ManagedBrowserProfileView, string, bool) {
	dir, external, err := browser.ResolveManagedProfileDir(root, mp)
	usable := err == nil && browser.CheckManagedProfileDir(dir) == nil
	active := browser.IsProfileDirRunning(running, dir)
	relink := !b.Available && usable && !external && !active && canRelinkBrowser(mp, dir)
	if relink {
		b.Engine = mp.SyncBrowserEngine
	}
	view := model.ManagedBrowserProfileView{
		ID: mp.ID, Name: mp.Name, BrowserID: mp.BrowserID, BrowserEngine: b.Engine,
		BrowserName:      cmp.Or(b.Name, mp.BrowserID, mp.SyncBrowserEngine, mp.SyncBrowserID),
		BrowserAvailable: b.Available && usable, NeedsBrowser: relink, IsRunning: active,
	}
	if usable && (b.Engine == model.BrowserEngineChromium || b.Engine == "") {
		view.DetectedEmail = browser.DetectManagedProfileEmail(dir)
	}
	return view, dir, external
}

func buildManagedProfileViews(
	ctx context.Context, details bool,
	profiles []model.ManagedBrowserProfile,
	rootDir string,
	browserByID map[string]model.DetectedBrowser,
	boundByProfile map[string][]string,
	accountsByID map[string]model.AccountInfo,
	globalOutbound model.OutboundProxyConfig,
	proxyHints []model.LocalProxyHint,
	running map[string]bool,
) []model.ManagedBrowserProfileView {
	views := make([]model.ManagedBrowserProfileView, 0, len(profiles))
	for _, mp := range profiles {
		if ctx.Err() != nil {
			return nil
		}
		view, dirPath, isExternal := managedProfileChoice(rootDir, mp, browserByID[mp.BrowserID], running)
		if !details {
			views = append(views, view)
			continue
		}
		bound := boundByProfile[mp.ID]
		if bound == nil {
			bound = []string{}
		}
		view.DirectoryPath, view.IsExternalDir = dirPath, isExternal
		view.FolderName = filepath.Base(dirPath)
		view.BoundAccountIDs = bound
		view.ProxyMode = model.NormalizeBrowserProxyMode(mp.ProxyMode)
		if mp.CustomProxy != nil {
			cp := *mp.CustomProxy
			view.CustomProxy = &cp
		}
		var boundEmail string
		var accProxy *model.AccountProxyConfig
		if len(bound) == 1 {
			acc := accountsByID[bound[0]]
			accProxy, boundEmail = acc.ProxyConfig, acc.Profile.Email
		}
		proxyRes := browser.ResolveEffectiveProxy(view.BrowserEngine, mp.ProxyMode, mp.CustomProxy, accProxy, globalOutbound)
		view.EffectiveProxy, view.EffectiveProxyStatus, view.EffectiveProxyNote = proxyRes.ProxyURL, proxyRes.Status, proxyRes.Note
		hintTZ, hintRegion := "", ""
		if matched, ok := browser.MatchLocalProxyHint(proxyHints, proxyRes.Host, proxyRes.Port); ok {
			hintTZ, hintRegion = matched.Timezone, matched.Region
		}
		view.TimezoneMode = model.NormalizeBrowserTimezoneMode(mp.TimezoneMode)
		view.Timezone, view.Language = mp.Timezone, mp.Language
		view.EffectiveTimezone = browser.ResolveEffectiveTimezone(view.TimezoneMode, mp.Timezone, hintTZ, hintRegion)
		view.FingerprintMode = model.NormalizeBrowserFingerprintMode(mp.FingerprintMode)
		view.FingerprintSeed = mp.FingerprintSeed
		if mp.FingerprintOverride != nil {
			ov := *mp.FingerprintOverride
			view.FingerprintOverride = &ov
		}
		if view.FingerprintMode == model.BrowserFingerprintModeIsolated && (view.BrowserEngine == model.BrowserEngineChromium || view.BrowserEngine == "") {
			seed := browser.ResolveFingerprintSeed(mp.FingerprintSeed, boundEmail, dirPath, view.DetectedEmail, mp.ID)
			fp := browser.ApplyFingerprintOverride(browser.DeriveAccountFingerprint(seed), mp.FingerprintOverride)
			view.FingerprintID = fp.FingerprintID
			view.FingerprintSummary = browser.FormatFingerprintSummary(fp)
			customized := strings.TrimSpace(mp.FingerprintSeed) != "" || mp.FingerprintOverride != nil
			view.EffectiveFingerprint = browser.ToFingerprintView(fp, customized)
		}
		view.ExtraArgs, view.Note = mp.ExtraArgs, mp.Note
		view.CreatedAt, view.UpdatedAt = mp.CreatedAt, mp.UpdatedAt
		views = append(views, view)
	}
	return views
}

// OpenURL 统一按「覆盖目标 > 账号绑定 > 全局默认 > 系统默认」打开外链，按配置传入代理和时区。
func (s *Service) OpenURL(ctx context.Context, rawURL string, accountID string, override *model.BrowserLaunchTarget) (model.ExternalURLOpenResult, error) {
	return s.OpenURLs(ctx, []string{rawURL}, accountID, override)
}

// LaunchBrowserSession 主动拉起指定账号或 Profile 的独立浏览器窗口；未传 primaryURL 时按用户配置的启动网址列表打开（默认 Google 首页）。
func (s *Service) LaunchBrowserSession(ctx context.Context, accountID string, override *model.BrowserLaunchTarget, primaryURL string) (model.ExternalURLOpenResult, error) {
	if primary := strings.TrimSpace(primaryURL); primary != "" {
		return s.OpenURLs(ctx, []string{primary}, accountID, override)
	}
	return s.OpenURLs(ctx, s.currentBrowserConfig().EffectiveLaunchURLs(), accountID, override)
}

// OpenURLs 在同一浏览器窗口中打开一组 http/https 链接（首条为主页，后续作为附带标签页）。
func (s *Service) OpenURLs(ctx context.Context, urls []string, accountID string, override *model.BrowserLaunchTarget) (model.ExternalURLOpenResult, error) {
	var cleaned []string
	for _, raw := range urls {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) == 0 {
		cleaned = []string{model.DefaultBrowserLaunchURL}
	}
	var appCfg model.AppConfig
	if s.Config != nil {
		appCfg = s.Config.Get()
	}
	effectiveTarget := browser.ResolveEffectiveTarget(appCfg.ExternalBrowser, accountID, override)
	accountProxy, accountEmail := s.resolveAccountContextForLaunch(appCfg.ExternalBrowser, accountID, effectiveTarget)
	return browser.OpenURL(ctx, cleaned[0], browser.OpenOptions{
		Config:             appCfg.ExternalBrowser,
		ProfilesRoot:       s.profilesRoot(),
		AccountID:          accountID,
		AccountEmail:       accountEmail,
		AccountProxy:       accountProxy,
		GlobalOutbound:     appCfg.OutboundProxy,
		ExplicitTarget:     override,
		ExtraURLs:          cleaned[1:],
		FingerprintDaemons: s.Coord.DaemonRegistry(),
	})
}

func (s *Service) resolveAccountContextForLaunch(
	cfg model.ExternalBrowserConfig,
	accountID string,
	effectiveTarget model.BrowserLaunchTarget,
) (*model.AccountProxyConfig, string) {
	if s.Accounts == nil {
		return nil, ""
	}
	lookupID := strings.TrimSpace(accountID)
	// 从管理面板直接打开某托管环境时，若仅绑定了单个账号则自动继承该账号代理与邮箱指纹种子。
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
		return nil, ""
	}
	for _, acc := range s.Accounts.AccountsSnapshotReadOnly() {
		if acc.ID == lookupID {
			return acc.ProxyConfig, strings.TrimSpace(acc.Profile.Email)
		}
	}
	return nil, ""
}

// SetProfilesRootDir 设置自定义共享 Profile 根目录；传入空串恢复各平台默认中性目录。
func (s *Service) SetProfilesRootDir(rawDir string) error {
	trimmed := strings.TrimSpace(rawDir)
	if trimmed == "" {
		return s.saveBrowserConfig(func(cfg *model.ExternalBrowserConfig) error {
			cfg.ProfilesRootDir = ""
			return nil
		})
	}
	absDir, err := filepath.Abs(trimmed)
	if err != nil {
		return fmt.Errorf("invalid profiles directory: %w", err)
	}
	cleaned := filepath.Clean(absDir)
	if cleaned == filepath.Dir(cleaned) {
		return fmt.Errorf("refusing to use filesystem root as profiles directory")
	}
	if err := os.MkdirAll(cleaned, 0o700); err != nil {
		return fmt.Errorf("create profiles directory: %w", err)
	}
	defaultDir := s.defaultProfilesRoot()
	if defaultDir != "" && browser.NormalizeProfilePathKey(cleaned) == browser.NormalizeProfilePathKey(defaultDir) {
		cleaned = ""
	}
	return s.saveBrowserConfig(func(cfg *model.ExternalBrowserConfig) error {
		cfg.ProfilesRootDir = cleaned
		return nil
	})
}

// CloseAllManagedProfiles 一键优雅关闭所有正在运行的托管浏览器实例。
func (s *Service) CloseAllManagedProfiles() (int, error) {
	cfg := s.currentBrowserConfig()
	rootDir := s.profilesRoot()
	extraDirs := collectExternalProfileDirs(rootDir, cfg.ManagedProfiles)
	return browser.CloseAllManagedProfileDirs(rootDir, extraDirs)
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
		norm.NeedsConfirmation = false // 用户已在本机确认选择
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
