package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
)

// SetMainWindow 设置关联的主窗口引用
func (s *StudioService) SetMainWindow(win *mygo.Window) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mainWindow = win
}

// SetWindowBackgroundColor 让窗口及 WebView 的底色跟随前端主题，避免缩放时露出默认底色。
func (s *StudioService) SetWindowBackgroundColor(color string) error {
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	if win == nil {
		return errors.New("main window is not initialized")
	}
	return win.SetBackgroundColor(color)
}

// SetApp 兼容桌面生命周期测试注入
func (s *StudioService) SetApp(app any) {}

// =========================================================================
// 1. 系统与生命周期管理 (System & App Lifecycle)
// =========================================================================

// GetAppInfo 返回应用运行时元数据信息
func (s *StudioService) GetAppInfo() model.AppInfo {
	actualPort := 0
	isRunning := false
	if s.proxyServer != nil {
		actualPort = s.proxyServer.GetActualPort()
		isRunning = s.proxyServer.IsRunning()
	}

	return model.AppInfo{
		Name:           "Antigravity Studio",
		Version:        model.AppVersion,
		BuildTime:      model.BuildTime,
		GoVersion:      runtime.Version(),
		Platform:       runtime.GOOS,
		Architecture:   runtime.GOARCH,
		DataDir:        s.paths.RootDir(),
		RuntimeDir:     s.paths.SharedRuntimeDir(),
		AppID:          "com.yuzhiqiang.antigravity.studio",
		ProxyPort:      actualPort,
		IsProxyRunning: isRunning,
		RepoURL:        model.UpdateRepositoryURL,
		ReleasesURL:    model.UpdateReleasesPageURL,
		IssuesURL:      model.UpdateIssuesURL,
	}
}

// OpenExternalURL 用系统默认浏览器打开外部链接。
//
// 仅放行 http/https，避免被当作任意命令执行入口。
func (s *StudioService) OpenExternalURL(target string) error {
	trimmed := strings.TrimSpace(target)
	if !strings.HasPrefix(trimmed, "http://") && !strings.HasPrefix(trimmed, "https://") {
		return fmt.Errorf("仅允许打开 http/https 链接: %s", trimmed)
	}
	return auth.OpenBrowserURL(context.Background(), trimmed)
}

var (
	mainHooksMu                sync.RWMutex
	showWindowHookForMain      func()
	hideWindowHookForMain      func()
	isWindowVisibleHookForMain func() bool
	openTrayPanelHookForMain   func()
	lightweightModeHookForMain func(enabled bool)
	quitBeforeApplication      func()
)

// SetWindowHooksForMain 由桌面组合根注入主窗口显隐控制逻辑（同步维护可见性标志、GC 档位与托盘浮窗收起）。
func SetWindowHooksForMain(onShow, onHide func()) {
	mainHooksMu.Lock()
	showWindowHookForMain = onShow
	hideWindowHookForMain = onHide
	mainHooksMu.Unlock()
}

// SetWindowVisibilityHookForMain 由桌面组合根注入主窗口实时可见性查询。
func SetWindowVisibilityHookForMain(fn func() bool) {
	mainHooksMu.Lock()
	isWindowVisibleHookForMain = fn
	mainHooksMu.Unlock()
}

// SetTrayPanelHookForMain 由桌面组合根注入唤起托盘主悬浮面板钩子。
func SetTrayPanelHookForMain(fn func()) {
	mainHooksMu.Lock()
	openTrayPanelHookForMain = fn
	mainHooksMu.Unlock()
}

// SetLightweightModeHookForMain 由桌面主入口注入轻量模式切换钩子。
func SetLightweightModeHookForMain(fn func(enabled bool)) {
	mainHooksMu.Lock()
	lightweightModeHookForMain = fn
	mainHooksMu.Unlock()
}

func currentLightweightModeHook() func(enabled bool) {
	mainHooksMu.RLock()
	fn := lightweightModeHookForMain
	mainHooksMu.RUnlock()
	return fn
}

// OpenTrayPanel 收起右键菜单并打开托盘主悬浮面板。
func (s *StudioService) OpenTrayPanel() {
	mainHooksMu.RLock()
	fn := openTrayPanelHookForMain
	mainHooksMu.RUnlock()
	if fn != nil {
		fn()
	}
}

func (s *StudioService) isMainWindowVisible() bool {
	mainHooksMu.RLock()
	fn := isWindowVisibleHookForMain
	mainHooksMu.RUnlock()
	if fn != nil {
		return fn()
	}
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	return win != nil && !win.IsDestroyed() && win.IsVisible()
}

// ShowWindow 呼出并聚焦主窗口
func (s *StudioService) ShowWindow() {
	mainHooksMu.RLock()
	fn := showWindowHookForMain
	mainHooksMu.RUnlock()
	if fn != nil {
		fn()
		return
	}
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	if win != nil {
		if win.IsMinimized() {
			win.Restore()
		}
		win.Show()
		win.Focus()
	}
	// 恢复前台 GC 口径（隐藏时被压到后台档位）
	ApplyGCProfile(false)
}

// OpenRelayConfigDialog 呼出主窗口并引导打开调度配置弹窗（可选目标标识，如 "model_dispatch"）。
func (s *StudioService) OpenRelayConfigDialog(targetMode string) {
	s.ShowWindow()
	if s.eventBus != nil {
		s.eventBus.EmitOpenRelayConfigDialog(targetMode)
	}
}

// HideWindow 最小化/隐藏主窗口至系统托盘，并执行内存修剪
func (s *StudioService) HideWindow() {
	mainHooksMu.RLock()
	fn := hideWindowHookForMain
	mainHooksMu.RUnlock()
	if fn != nil {
		fn()
		return
	}
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	if win != nil {
		win.Hide()
		ApplyGCProfile(true)
		go debug.FreeOSMemory()
	}
}

// SetQuitHookForMain 由桌面主入口注入退出前置钩子。
func SetQuitHookForMain(hook func()) {
	mainHooksMu.Lock()
	quitBeforeApplication = hook
	mainHooksMu.Unlock()
}

// QuitApp 退出应用（通过 MyGo App 退出循环）
func (s *StudioService) QuitApp() {
	mainHooksMu.RLock()
	hook := quitBeforeApplication
	mainHooksMu.RUnlock()
	if hook != nil {
		hook()
	}
	mygo.App.Quit()
}

// TriggerGC 手动触发垃圾回收与 OS 内存释放，返回详细前后释放数据
func (s *StudioService) TriggerGC() model.MemoryTrimStats {
	var mBefore, mAfter runtime.MemStats
	runtime.ReadMemStats(&mBefore)

	debug.FreeOSMemory()

	runtime.ReadMemStats(&mAfter)

	freed := uint64(0)
	if mBefore.Alloc > mAfter.Alloc {
		freed = mBefore.Alloc - mAfter.Alloc
	}

	return model.MemoryTrimStats{
		BeforeAllocBytes:  mBefore.Alloc,
		AfterAllocBytes:   mAfter.Alloc,
		FreedAllocBytes:   freed,
		SysBytes:          mAfter.Sys,
		HeapAllocBytes:    mAfter.HeapAlloc,
		HeapSysBytes:      mAfter.HeapSys,
		HeapReleasedBytes: mAfter.HeapReleased,
		NumGC:             mAfter.NumGC,
	}
}

// localProxyBaseURL 返回本地代理的基址（未启动时返回空串）。
func (s *StudioService) localProxyBaseURL() string {
	if s.proxyServer == nil {
		return ""
	}
	port := s.proxyServer.GetActualPort()
	if port <= 0 {
		return ""
	}
	return fmt.Sprintf("http://127.0.0.1:%d", port)
}

// gatewayPort 返回当前网关端口的唯一权威口径。
//
// 优先级：真实监听端口 > 配置端口（go_proxy_port）> 内置默认端口。
// Go 与 CMP 共用 8321 默认端口，方便沿用现有客户端端点完成版本切换。
func (s *StudioService) gatewayPort() int {
	if s.proxyServer != nil {
		if port := s.proxyServer.GetActualPort(); port > 0 {
			return port
		}
	}
	if s.configStore != nil {
		if port := s.configStore.Get().EffectiveGoProxyPort(); port > 0 {
			return port
		}
	}
	return model.DefaultGoProxyPort
}

// GetRuntimePerformanceSnapshot 返回前端性能页所需的真实 CPU/RSS/Go 运行时指标。
func (s *StudioService) GetRuntimePerformanceSnapshot() model.RuntimePerformanceSnapshot {
	return currentRuntimePerformanceSnapshot()
}

// =========================================================================
// 2. 配置与偏好设置 (Configuration & Preferences)
// =========================================================================

// GetConfig 获取当前系统配置
func (s *StudioService) GetConfig() model.AppConfig {
	cfg := s.configStore.Get()
	if s.accountStore != nil {
		cfg.AccountPoolRelayConfig = model.NormalizeRelayConfigWithAccounts(
			cfg.AccountPoolRelayConfig, s.accountStore.GetAccounts(),
		)
	}
	return cfg
}

// GetAppConfig 规范别名
func (s *StudioService) GetAppConfig() model.AppConfig {
	return s.GetConfig()
}

func (s *StudioService) updateConfig(mutator func(*model.AppConfig) error) (model.AppConfig, error) {
	return s.updateConfigWithAccounts(func(cfg *model.AppConfig, _ []model.AccountInfo) error {
		return mutator(cfg)
	})
}

func (s *StudioService) updateConfigWithAccounts(mutator func(*model.AppConfig, []model.AccountInfo) error) (model.AppConfig, error) {
	s.pricingMu.Lock()
	prevLang := ""
	if s.configStore != nil {
		prevLang = model.NormalizeHUDLanguage(s.configStore.Get().Language)
	}
	var accounts []model.AccountInfo
	if s.accountStore != nil {
		accounts = s.accountStore.GetAccounts()
	}
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		if err := mutator(cfg, accounts); err != nil {
			return err
		}
		relay, err := model.NormalizeAccountPoolRelayConfig(cfg.AccountPoolRelayConfig)
		if err != nil {
			return err
		}
		relay = model.NormalizeRelayConfigWithAccounts(relay, accounts)
		cfg.AccountPoolRelayConfig = relay
		return nil
	}); err != nil {
		s.pricingMu.Unlock()
		return model.AppConfig{}, err
	}
	committed := s.configStore.Get()
	nextLang := model.NormalizeHUDLanguage(committed.Language)
	// 与提交顺序一致地同步策略，覆盖 Composer 专用保存和全量 SaveConfig；不在 Update 回调内做副作用。
	if s.cdpManager != nil {
		s.cdpManager.SetHUDLanguage(nextLang)
		if s.cdpManager.SetAutoInjectionEnabled(model.NormalizeComposerHUDConfig(committed.ComposerHUD).AutoInject) {
			select {
			case s.cdpAutoWakeCh <- struct{}{}:
			default:
			}
		}
	}
	s.pricingMu.Unlock()
	if prevLang != "" && prevLang != nextLang {
		s.enqueueHUDPush("")
	}
	if s.eventBus != nil {
		s.eventBus.EmitConfigChanged(committed)
	}
	return committed, nil
}

const (
	relayDisableReasonNoAccounts    = "no_accounts"
	relayDisableReasonSingleAccount = "single_account"
	relayDisableReasonEmptyPool     = "empty_pool"
	relayDisableReasonHostOnlyPool  = "host_only_pool"
)

type relayPoolStatus struct {
	TotalCount      int
	PoolMemberCount int
	DisableReason   string
}

var ErrConfigConflict = errors.New("configuration changed; reload before saving")
var ErrRelayRequiresMultipleAccounts = errors.New("账号池至少需要 2 个账号才能开启账号调度，请先新增账号")
var ErrRelayPoolEmpty = errors.New("账号池中暂无可用账号，请至少保留有效账号或新增账号后再开启调度")
var ErrRelayHostOnlyPool = errors.New("账号池中只有当前宿主自己的账号，请再保留或新增至少 1 个其他账号后再开启调度")
var ErrModelDispatchRequiresRules = errors.New("开启「模型优先账号」前，请至少为 1 个模型配置优先账号")
var errRelayGuardNoChange = errors.New("relay guard no change")

func (s *StudioService) resolveCurrentHostAccountIDs(accounts []model.AccountInfo) map[string]bool {
	hostIDs := make(map[string]bool, 4)
	if s.hostAccountSync != nil {
		emails := s.hostAccountSync.ActiveHostEmails()
		emailSet := make(map[string]bool, len(emails))
		for _, raw := range emails {
			if normalized := strings.ToLower(strings.TrimSpace(raw)); normalized != "" {
				emailSet[normalized] = true
			}
		}
		if len(emailSet) > 0 {
			for i := range accounts {
				if email := strings.ToLower(strings.TrimSpace(accounts[i].Profile.Email)); email != "" && emailSet[email] {
					hostIDs[accounts[i].ID] = true
				}
			}
			return hostIDs
		}
	}
	for i := range accounts {
		if accounts[i].IsActive && accounts[i].Status != model.AccountStatusError && accounts[i].Status != model.AccountStatusExpired {
			hostIDs[accounts[i].ID] = true
		}
	}
	return hostIDs
}

func isAccountEligiblePoolMember(
	account model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	excludedMap map[string]bool,
) bool {
	if excludedMap[account.ID] {
		return false
	}
	if account.Status == model.AccountStatusExpired || account.Status == model.AccountStatusError {
		return false
	}
	if !pool.HasUsableCredential(account) {
		return false
	}
	if quotas != nil {
		if snap, ok := quotas[account.ID]; ok && (snap.IsForbidden || snap.IsError) {
			return false
		}
	}
	return true
}

func (s *StudioService) evaluateRelayPoolStatus(
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	relay model.AccountPoolRelayConfig,
) relayPoolStatus {
	normalizedExcluded := model.NormalizeRelayExcludedAccountIDs(relay.ExcludedAccountIDs, accounts)
	excludedMap := make(map[string]bool, len(normalizedExcluded))
	for _, id := range normalizedExcluded {
		excludedMap[id] = true
	}

	var members []model.AccountInfo
	for _, acc := range accounts {
		if isAccountEligiblePoolMember(acc, quotas, excludedMap) {
			members = append(members, acc)
		}
	}

	status := relayPoolStatus{
		TotalCount:      len(accounts),
		PoolMemberCount: len(members),
	}
	switch {
	case len(accounts) == 0:
		status.DisableReason = relayDisableReasonNoAccounts
	case len(accounts) < 2:
		status.DisableReason = relayDisableReasonSingleAccount
	case len(members) == 0:
		status.DisableReason = relayDisableReasonEmptyPool
	case len(members) == 1:
		hostIDs := s.resolveCurrentHostAccountIDs(accounts)
		if hostIDs[members[0].ID] {
			status.DisableReason = relayDisableReasonHostOnlyPool
		}
	}
	return status
}

func (s *StudioService) validateRelayConfigWithAccounts(accounts []model.AccountInfo, relay model.AccountPoolRelayConfig) error {
	normalized, err := model.NormalizeAccountPoolRelayConfig(relay)
	if err != nil {
		return err
	}
	normalized = model.NormalizeRelayConfigWithAccounts(normalized, accounts)
	if !normalized.Enabled {
		return nil
	}
	if normalized.ModelDispatchEnabled && !normalized.HasModelDispatchRules() {
		return ErrModelDispatchRequiresRules
	}
	if s.accountStore == nil {
		return nil
	}
	status := s.evaluateRelayPoolStatus(accounts, s.accountStore.GetQuotas(), normalized)
	switch status.DisableReason {
	case relayDisableReasonNoAccounts, relayDisableReasonSingleAccount:
		return ErrRelayRequiresMultipleAccounts
	case relayDisableReasonEmptyPool:
		return ErrRelayPoolEmpty
	case relayDisableReasonHostOnlyPool:
		return ErrRelayHostOnlyPool
	default:
		return nil
	}
}

// SaveConfig 保存整份快照，拒绝覆盖快照读取后已经提交的字段级更新。
func (s *StudioService) SaveConfig(cfg model.AppConfig) error {
	relayChanged := false
	previousOutbound := s.configStore.Get().OutboundProxy
	previousLightweight := s.configStore.Get().LightweightMode
	if _, err := s.updateConfigWithAccounts(func(current *model.AppConfig, accounts []model.AccountInfo) error {
		if cfg.ConfigRevision != current.ConfigRevision {
			return fmt.Errorf("%w (配置已更新，请重新加载后再保存)", ErrConfigConflict)
		}
		if err := s.validateRelayConfigWithAccounts(accounts, cfg.AccountPoolRelayConfig); err != nil {
			return err
		}
		if cfg.QuotaActiveIntervalSeconds != current.QuotaActiveIntervalSeconds || cfg.QuotaBackgroundIntervalSeconds != current.QuotaBackgroundIntervalSeconds {
			if err := validateQuotaRefreshIntervals(cfg.QuotaActiveIntervalSeconds, cfg.QuotaBackgroundIntervalSeconds); err != nil {
				return err
			}
		}
		relayChanged = !reflect.DeepEqual(current.AccountPoolRelayConfig, cfg.AccountPoolRelayConfig)
		cfg.AITitleModel = strings.TrimSpace(cfg.AITitleModel)
		// 只校验新选择的非空模型；旧型号下架不能阻止用户保存其他设置。
		if cfg.AITitleModel != "" && cfg.AITitleModel != strings.TrimSpace(current.AITitleModel) {
			if _, err := s.selectedAuxiliaryModelOption(*current, cfg.AITitleModel, auxiliaryPurposeSessionTitle); err != nil {
				return err
			}
		}
		if cfg.ComposerHUD != (model.ComposerHUDConfig{}) {
			cfg.ComposerHUD = model.NormalizeComposerHUDConfig(cfg.ComposerHUD)
		}
		*current = cfg
		return nil
	}); err != nil {
		return err
	}
	var pricingErr error
	if s.proxyServer != nil {
		_, pricingErr = s.pricingSnapshot()
	}
	if relayChanged {
		s.applyRelayConfig()
	}
	if previousOutbound != s.configStore.Get().OutboundProxy && s.clientRegistry != nil {
		// 出站代理目标切换后旧 Transport 仍持有指向旧代理的空闲连接，必须整体替换。
		s.clientRegistry.InvalidateGlobalPool()
	}
	if previousLightweight != s.configStore.Get().LightweightMode {
		if hook := currentLightweightModeHook(); hook != nil {
			hook(s.configStore.Get().LightweightMode)
		}
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
	s.pruneActivityLogsNow()
	if pricingErr != nil {
		return fmt.Errorf("configuration saved, but pricing is unavailable: %w", pricingErr)
	}
	return nil
}

// UpdateAppConfig 规范别名
func (s *StudioService) UpdateAppConfig(cfg model.AppConfig) error {
	return s.SaveConfig(cfg)
}

// SetLightweightMode 切换轻量模式并持久化配置，同步通知桌面宿主销毁或恢复主窗口。
func (s *StudioService) SetLightweightMode(enabled bool) error {
	prev := false
	if s.configStore != nil {
		prev = s.configStore.Get().LightweightMode
	}
	if _, err := s.updateConfig(func(cfg *model.AppConfig) error {
		cfg.LightweightMode = enabled
		return nil
	}); err != nil {
		return err
	}
	if prev != enabled || enabled {
		if hook := currentLightweightModeHook(); hook != nil {
			hook(enabled)
		}
	}
	return nil
}

// SetActivityAutoScroll 持久化日志页自动滚动开关
// （1:1 对齐 CMP DefaultActivityService.configureAutoScroll）。
func (s *StudioService) SetActivityAutoScroll(enabled bool) error {
	_, err := s.updateConfig(func(cfg *model.AppConfig) error {
		cfg.ActivityAutoScroll = enabled
		return nil
	})
	return err
}

// UpdateSessionAutoRefresh 持久化会话页自动刷新周期（秒，0 表示关闭）。
func (s *StudioService) UpdateSessionAutoRefresh(seconds int) error {
	if seconds < 0 {
		return fmt.Errorf("session auto refresh interval must be non-negative")
	}
	_, err := s.updateConfig(func(cfg *model.AppConfig) error {
		cfg.SessionAutoRefreshSeconds = seconds
		return nil
	})
	return err
}

// GetAiTitleModelOptions 返回 AI 标题可选的模型（与提示词优化共用同一数据源与默认轻量模型规则）。
func (s *StudioService) GetAiTitleModelOptions() []model.TitleModelOption {
	return s.auxiliaryModelOptionsFromConfig()
}

// UpdateAiTitleModel 更新会话 AI 标题使用的模型；传入空串表示恢复默认轻量模型。
func (s *StudioService) UpdateAiTitleModel(modelID string) error {
	trimmed := strings.TrimSpace(modelID)
	if trimmed != "" {
		var cfg model.AppConfig
		if s.configStore != nil {
			cfg = s.configStore.Get()
		}
		if _, err := s.selectedAuxiliaryModelOption(cfg, trimmed, auxiliaryPurposeSessionTitle); err != nil {
			return err
		}
	}
	_, err := s.updateConfig(func(cfg *model.AppConfig) error {
		cfg.AITitleModel = trimmed
		return nil
	})
	return err
}

// UpdateProxyPort 动态更新反向代理目标端口，热重启代理服务并广播事件
func (s *StudioService) UpdateProxyPort(desiredPort int) (int, error) {
	if _, err := s.updateConfig(func(cfg *model.AppConfig) error {
		// 只改 Go 版端口，避免踩踏 CMP 版的 proxy_port
		cfg.GoProxyPort = desiredPort
		return nil
	}); err != nil {
		return 0, fmt.Errorf("failed to save config: %w", err)
	}

	return s.RestartProxy(desiredPort)
}

// UpdateLanguage 更新界面语言偏好
func (s *StudioService) UpdateLanguage(lang string) error {
	_, err := s.updateConfig(func(cfg *model.AppConfig) error {
		cfg.Language = lang
		return nil
	})
	return err
}

// 两档均允许 1 秒到 24 小时，拒绝无效输入而不改写用户配置。
func validateQuotaRefreshIntervals(activeSec, bgSec int) error {
	const maxSeconds = 24 * 60 * 60
	if activeSec < 1 || activeSec > maxSeconds {
		return fmt.Errorf("quota active interval must be between 1 and %d seconds", maxSeconds)
	}
	if bgSec < 1 || bgSec > maxSeconds {
		return fmt.Errorf("quota background interval must be between 1 and %d seconds", maxSeconds)
	}
	return nil
}

// UpdateQuotaRefreshConfig 更新配额自动刷新配置并持久化至 config.v2.json
func (s *StudioService) UpdateQuotaRefreshConfig(enabled bool, activeSec int, bgSec int) error {
	if err := validateQuotaRefreshIntervals(activeSec, bgSec); err != nil {
		return err
	}
	if _, err := s.updateConfig(func(cfg *model.AppConfig) error {
		cfg.QuotaAutoRefreshEnabled = enabled
		cfg.QuotaActiveIntervalSeconds = activeSec
		cfg.QuotaBackgroundIntervalSeconds = bgSec
		return nil
	}); err != nil {
		return err
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
	return nil
}

// UpdateTheme 更新外观模式与 M3 配色方案
func (s *StudioService) UpdateTheme(theme string, palette string) error {
	_, err := s.updateConfig(func(cfg *model.AppConfig) error {
		if theme != "" {
			cfg.ThemeMode = theme
		}
		if palette != "" {
			cfg.ThemePalette = palette
		}
		return nil
	})
	return err
}

// SetRelayConfig 按读取时的配置版本更新调度策略，拒绝覆盖已提交的新配置。
func (s *StudioService) SetRelayConfig(config model.AccountPoolRelayConfig, expectedRevision int64) error {
	if _, err := s.updateConfigWithAccounts(func(cfg *model.AppConfig, accounts []model.AccountInfo) error {
		if expectedRevision != cfg.ConfigRevision {
			return fmt.Errorf("%w (配置已更新，请重新加载后再保存)", ErrConfigConflict)
		}
		if err := s.validateRelayConfigWithAccounts(accounts, config); err != nil {
			return err
		}
		cfg.AccountPoolRelayConfig = config
		return nil
	}); err != nil {
		return err
	}
	s.applyRelayConfig()
	return nil
}

// enforceRelayAccountCountGuard 当总账号不足、账号池为空或仅包含当前宿主自己时，自动关闭账号调度并清理代跑绑定。
func (s *StudioService) enforceRelayAccountCountGuard() {
	if s == nil || s.configStore == nil || s.accountStore == nil {
		return
	}
	disabledByGuard := false
	if _, err := s.updateConfigWithAccounts(func(cfg *model.AppConfig, accounts []model.AccountInfo) error {
		if !cfg.AccountPoolRelayConfig.Enabled {
			return errRelayGuardNoChange
		}
		status := s.evaluateRelayPoolStatus(accounts, s.accountStore.GetQuotas(), cfg.AccountPoolRelayConfig)
		emptyModelDispatch := cfg.AccountPoolRelayConfig.ModelDispatchEnabled && !cfg.AccountPoolRelayConfig.HasModelDispatchRules()
		if status.DisableReason == "" && !emptyModelDispatch {
			return errRelayGuardNoChange
		}
		if status.DisableReason != "" {
			cfg.AccountPoolRelayConfig.Enabled = false
		}
		if emptyModelDispatch {
			cfg.AccountPoolRelayConfig.ModelDispatchEnabled = false
		}
		disabledByGuard = true
		return nil
	}); err != nil && !errors.Is(err, errRelayGuardNoChange) {
		log.Printf("[RelayGuard] 自动关闭调度失败: %v", err)
		return
	}
	if disabledByGuard {
		s.applyRelayConfig()
	}
}

func (s *StudioService) applyRelayConfig() {
	if s.accountPool != nil {
		s.accountPool.SetStrategy(s.configStore.Get().AccountPoolRelayConfig.Strategy)
		s.accountPool.CheckAndRestoreHostRelay()
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountPoolServingChanged()
	}
}

// RevealInFileManager 在操作系统文件管理器中高亮定位文件或目录
func (s *StudioService) RevealInFileManager(targetPath string) error {
	if targetPath == "" {
		targetPath = s.paths.SharedRuntimeDir()
	}
	if runtime.GOOS == "darwin" {
		if _, err := os.Stat(targetPath); err == nil {
			return exec.Command("open", "-R", targetPath).Start()
		}
		return exec.Command("open", targetPath).Start()
	} else if runtime.GOOS == "windows" {
		return exec.Command("explorer.exe", fmt.Sprintf("/select,%s", targetPath)).Start()
	} else {
		info, err := os.Stat(targetPath)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			targetPath = filepath.Dir(targetPath)
		}
		cmd := exec.Command("xdg-open", targetPath)
		if err := cmd.Start(); err != nil {
			return err
		}
		go func() { _ = cmd.Wait() }()
		return nil
	}
}
