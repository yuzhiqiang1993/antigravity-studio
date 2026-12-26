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
	rootDir := s.profilesRoot()
	s.reconcileSharedProfiles(rootDir)

	var appCfg model.AppConfig
	if s.Config != nil {
		appCfg = s.Config.Get()
	}
	cfg := appCfg.ExternalBrowser
	var accounts []model.AccountInfo
	if s.Accounts != nil {
		accounts = s.Accounts.AccountsSnapshotReadOnly()
	}
	browsers, sysProfiles := browser.ScanEnvironment(cfg.CustomBrowsers)
	extraDirs := collectExternalProfileDirs(rootDir, cfg.ManagedProfiles)
	running := browser.RunningManagedProfileDirs(rootDir, extraDirs)
	proxyHints := browser.ScanLocalProxyHints(appCfg.OutboundProxy, accounts)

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
		cfg.ManagedProfiles, rootDir, browserByID, boundByProfile, accountsByID,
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
	}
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

func profileBrowserInfo(mp model.ManagedBrowserProfile, b model.DetectedBrowser, dir string, usable bool) (model.DetectedBrowser, bool) {
	if !b.Available && usable && canRelinkBrowser(mp, dir) {
		b.Engine = mp.SyncBrowserEngine
		return b, true
	}
	return b, false
}

func buildManagedProfileViews(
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
		dirPath, isExternal, dirErr := browser.ResolveManagedProfileDir(rootDir, mp)
		usableDir := dirErr == nil && browser.CheckManagedProfileDir(dirPath) == nil
		isRunning := browser.IsProfileDirRunning(running, dirPath)
		bInfo, needsBrowser := profileBrowserInfo(mp, browserByID[mp.BrowserID], dirPath, usableDir && !isExternal && !isRunning)
		bound := boundByProfile[mp.ID]
		if bound == nil {
			bound = []string{}
		}
		browserName := cmp.Or(bInfo.Name, mp.BrowserID, mp.SyncBrowserEngine, mp.SyncBrowserID)
		var detectedEmail string
		if usableDir && (bInfo.Engine == model.BrowserEngineChromium || bInfo.Engine == "") {
			detectedEmail = browser.DetectManagedProfileEmail(dirPath)
		}
		var customProxy *model.BrowserCustomProxy
		if mp.CustomProxy != nil {
			cp := *mp.CustomProxy
			customProxy = &cp
		}
		var boundEmail string
		var accProxy *model.AccountProxyConfig
		if len(bound) == 1 {
			acc := accountsByID[bound[0]]
			accProxy, boundEmail = acc.ProxyConfig, acc.Profile.Email
		}
		proxyRes := browser.ResolveEffectiveProxy(bInfo.Engine, mp.ProxyMode, mp.CustomProxy, accProxy, globalOutbound)
		hintTZ, hintRegion := "", ""
		if matched, ok := browser.MatchLocalProxyHint(proxyHints, proxyRes.Host, proxyRes.Port); ok {
			hintTZ, hintRegion = matched.Timezone, matched.Region
		}
		var fpOverride *model.BrowserFingerprintOverride
		if mp.FingerprintOverride != nil {
			ov := *mp.FingerprintOverride
			fpOverride = &ov
		}
		tzMode := model.NormalizeBrowserTimezoneMode(mp.TimezoneMode)
		fpMode := model.NormalizeBrowserFingerprintMode(mp.FingerprintMode)
		fpID, fpSummary := "", ""
		var effectiveFP *model.BrowserFingerprintView
		if fpMode == model.BrowserFingerprintModeIsolated && (bInfo.Engine == model.BrowserEngineChromium || bInfo.Engine == "") {
			seed := browser.ResolveFingerprintSeed(mp.FingerprintSeed, boundEmail, dirPath, detectedEmail, mp.ID)
			fp := browser.ApplyFingerprintOverride(browser.DeriveAccountFingerprint(seed), mp.FingerprintOverride)
			fpID = fp.FingerprintID
			fpSummary = browser.FormatFingerprintSummary(fp)
			customized := strings.TrimSpace(mp.FingerprintSeed) != "" || mp.FingerprintOverride != nil
			effectiveFP = browser.ToFingerprintView(fp, customized)
		}
		views = append(views, model.ManagedBrowserProfileView{
			ID:                   mp.ID,
			Name:                 mp.Name,
			BrowserID:            mp.BrowserID,
			BrowserName:          browserName,
			BrowserEngine:        bInfo.Engine,
			BrowserAvailable:     bInfo.Available && usableDir,
			NeedsBrowser:         needsBrowser,
			ProxyMode:            model.NormalizeBrowserProxyMode(mp.ProxyMode),
			CustomProxy:          customProxy,
			TimezoneMode:         tzMode,
			Timezone:             mp.Timezone,
			Language:             mp.Language,
			FingerprintMode:      fpMode,
			FingerprintSeed:      mp.FingerprintSeed,
			FingerprintOverride:  fpOverride,
			EffectiveFingerprint: effectiveFP,
			FingerprintID:        fpID,
			FingerprintSummary:   fpSummary,
			ExtraArgs:            mp.ExtraArgs,
			EffectiveProxy:       proxyRes.ProxyURL,
			EffectiveProxyStatus: proxyRes.Status,
			EffectiveProxyNote:   proxyRes.Note,
			EffectiveTimezone:    browser.ResolveEffectiveTimezone(tzMode, mp.Timezone, hintTZ, hintRegion),
			Note:                 mp.Note,
			DirectoryPath:        dirPath,
			FolderName:           filepath.Base(dirPath),
			IsExternalDir:        isExternal,
			DetectedEmail:        detectedEmail,
			DiskBytes:            browser.ComputeDirSize(dirPath),
			IsRunning:            isRunning,
			BoundAccountIDs:      bound,
			CreatedAt:            mp.CreatedAt,
			UpdatedAt:            mp.UpdatedAt,
		})
	}
	return views
}

// OpenURL 统一按「覆盖目标 > 账号绑定 > 全局默认 > 系统默认」打开外链，并执行代理防风控与时区透传。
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
	var accounts []model.AccountInfo
	if s.Accounts != nil {
		accounts = s.Accounts.AccountsSnapshotReadOnly()
	}
	effectiveTarget := browser.ResolveEffectiveTarget(appCfg.ExternalBrowser, accountID, override)
	accountProxy, accountEmail := s.resolveAccountContextForLaunch(appCfg.ExternalBrowser, accountID, effectiveTarget)
	var hints []model.LocalProxyHint
	if effectiveTarget.Mode == model.BrowserTargetManagedProfile {
		hints = browser.ScanLocalProxyHints(appCfg.OutboundProxy, accounts)
	}
	return browser.OpenURL(ctx, cleaned[0], browser.OpenOptions{
		Config:             appCfg.ExternalBrowser,
		ProfilesRoot:       s.profilesRoot(),
		AccountID:          accountID,
		AccountEmail:       accountEmail,
		AccountProxy:       accountProxy,
		GlobalOutbound:     appCfg.OutboundProxy,
		LocalProxyHints:    hints,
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
