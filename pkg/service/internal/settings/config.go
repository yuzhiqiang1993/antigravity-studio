package settings

import (
	"fmt"
	"reflect"
	"runtime"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/relay"
)

// GetConfig 获取当前系统配置
func (s *Service) GetConfig() model.AppConfig {
	cfg := s.Config.Get()
	if s.Accounts != nil {
		cfg.AccountPoolRelayConfig = model.NormalizeRelayConfigWithAccounts(
			cfg.AccountPoolRelayConfig, s.Accounts.AccountsSnapshotReadOnly(),
		)
	}
	return cfg
}

func (s *Service) Update(mutator func(*model.AppConfig) error) (model.AppConfig, error) {
	return s.UpdateWithAccounts(func(cfg *model.AppConfig, _ []model.AccountInfo) error {
		return mutator(cfg)
	})
}

// UpdateWithAccounts 串行提交草稿，mutator 只能读取已发布的账号切片。
func (s *Service) UpdateWithAccounts(mutator func(*model.AppConfig, []model.AccountInfo) error) (model.AppConfig, error) {
	s.Prices.CommitMu.Lock()
	prevLang := ""
	prevThemeMode := ""
	prev := s.Config.ReadOnlySnapshot()
	if prev != nil {
		prevLang = model.NormalizeStudioLanguage(prev.Language)
		prevThemeMode = model.NormalizeThemeMode(prev.ThemeMode)
	}
	var accounts []model.AccountInfo
	if s.Accounts != nil {
		accounts = s.Accounts.AccountsSnapshotReadOnly()
	}
	if err := s.Config.Update(func(cfg *model.AppConfig) error {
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
		s.Prices.CommitMu.Unlock()
		return model.AppConfig{}, err
	}
	committed := s.Config.Get()
	nextLang := model.NormalizeStudioLanguage(committed.Language)
	nextThemeMode := model.NormalizeThemeMode(committed.ThemeMode)
	// 与提交顺序一致地同步策略与配置广播，覆盖 Composer 专用保存、槽位对账和全量 SaveConfig；不在 Update 回调内做副作用。
	if s.CDP != nil {
		s.CDP.SetHUDLanguage(nextLang)
		s.CDP.SyncHUDConfig(&committed)
		if s.CDP.SetAutoInjectionEnabled(model.NormalizeComposerHUDConfig(committed.ComposerHUD).AutoInject) {
			s.HUD.WakeAutoInject()
		}
	}
	predictionChanged := prev != nil && (prev.ComposerHUD.DisablePromptPrediction != committed.ComposerHUD.DisablePromptPrediction ||
		prev.ComposerHUD.PredictionModel != committed.ComposerHUD.PredictionModel ||
		(committed.ComposerHUD.PredictionModel == "" && prev.ComposerHUD.OptimizeModel != committed.ComposerHUD.OptimizeModel))
	if predictionChanged && s.Assistance != nil {
		s.Assistance().Guard.CancelPredictions()
	}
	if s.NotifyConfigChanged != nil {
		s.NotifyConfigChanged()
	}
	s.Prices.CommitMu.Unlock()
	if prevThemeMode != "" && prevThemeMode != nextThemeMode {
		if hook := s.Desktop().SetThemeMode; hook != nil {
			hook(nextThemeMode)
		}
	}
	languageChanged := prevLang != "" && prevLang != nextLang
	if languageChanged || predictionChanged || (prev != nil && (prev.ReduceMotion != committed.ReduceMotion ||
		prev.ComposerHUD.HideOctopus != committed.ComposerHUD.HideOctopus ||
		prev.ComposerHUD.HideFileActions != committed.ComposerHUD.HideFileActions ||
		prev.ThemeProfile.IsDiscoverAppPluginsEnabled() != committed.ThemeProfile.IsDiscoverAppPluginsEnabled())) {
		s.HUD.EnqueuePush(s.CDP, "")
	}
	if languageChanged && s.OnLanguageChanged != nil {
		s.OnLanguageChanged()
	}
	if prev != nil && prev.IsCommunityQuotaBenchmarkShareEnabled() != committed.IsCommunityQuotaBenchmarkShareEnabled() && s.OnCommunityShareChanged != nil {
		s.OnCommunityShareChanged(committed.IsCommunityQuotaBenchmarkShareEnabled())
	}
	return committed, nil
}

// SaveConfig 保存整份快照，拒绝覆盖快照读取后已经提交的字段级更新。
func (s *Service) SaveConfig(cfg model.AppConfig) error {
	var changed savedConfigChanges
	previousOutbound := s.Config.GetOutboundProxy()
	if _, err := s.UpdateWithAccounts(func(current *model.AppConfig, accounts []model.AccountInfo) error {
		if cfg.ConfigRevision != current.ConfigRevision {
			return fmt.Errorf("%w (配置已更新，请重新加载后再保存)", relay.ErrConfigConflict)
		}
		if err := s.Relay.Validate(accounts, cfg.AccountPoolRelayConfig); err != nil {
			return err
		}
		if err := s.normalizeAndValidateConfig(current, &cfg); err != nil {
			return err
		}
		changed.retention = cfg.ActivityRetentionDays != current.ActivityRetentionDays
		changed.lightweight = cfg.LightweightMode != current.LightweightMode
		changed.localControl = cfg.IsLocalControlEnabled() != current.IsLocalControlEnabled()
		changed.shortcuts = cfg.GlobalShowWindowShortcut != current.GlobalShowWindowShortcut ||
			cfg.GlobalToggleTrayShortcut != current.GlobalToggleTrayShortcut
		if changed.lightweight && cfg.LightweightMode {
			if err := s.requireLightweightTray(); err != nil {
				return err
			}
		}
		changed.relay = !reflect.DeepEqual(current.AccountPoolRelayConfig, cfg.AccountPoolRelayConfig)
		if !reflect.DeepEqual(cfg.ModelRouteVariants, current.ModelRouteVariants) ||
			!reflect.DeepEqual(cfg.ProviderModelBindings, current.ProviderModelBindings) ||
			!reflect.DeepEqual(cfg.Providers, current.Providers) {
			if officialIDs := s.Probe.OfficialRuntimeModelIDs(); len(officialIDs) != 0 {
				if _, err := model.MigrateCustomRuntimeModelIDs(&cfg, officialIDs); err != nil {
					return err
				}
			}
		}
		*current = cfg
		return nil
	}); err != nil {
		return err
	}
	return s.applySavedConfigEffects(previousOutbound, changed)
}

func (s *Service) normalizeAndValidateConfig(current, cfg *model.AppConfig) error {
	if cfg.QuotaActiveIntervalSeconds != current.QuotaActiveIntervalSeconds || cfg.QuotaBackgroundIntervalSeconds != current.QuotaBackgroundIntervalSeconds {
		if err := validateQuotaRefreshIntervals(cfg.QuotaActiveIntervalSeconds, cfg.QuotaBackgroundIntervalSeconds); err != nil {
			return err
		}
	}
	cfg.AITitleModel = strings.TrimSpace(cfg.AITitleModel)
	// 只校验新选择的非空模型；旧型号下架不能阻止用户保存其他设置。
	if cfg.AITitleModel != "" && cfg.AITitleModel != strings.TrimSpace(current.AITitleModel) {
		if _, err := s.Assistance().SelectTitle(*current, cfg.AITitleModel); err != nil {
			return err
		}
	}
	if !reflect.DeepEqual(cfg.ComposerHUD, model.ComposerHUDConfig{}) {
		cfg.ComposerHUD = model.NormalizeComposerHUDConfig(cfg.ComposerHUD)
	}
	winShortcut, trayShortcut, err := model.NormalizeGlobalShortcutPair(cfg.GlobalShowWindowShortcut, cfg.GlobalToggleTrayShortcut, runtime.GOOS)
	if err != nil {
		return err
	}
	cfg.GlobalShowWindowShortcut, cfg.GlobalToggleTrayShortcut = winShortcut, trayShortcut
	if strings.TrimSpace(cfg.GraphicsRenderMode) != "" {
		mode, ok := model.NormalizeGraphicsRenderMode(cfg.GraphicsRenderMode)
		if !ok {
			return fmt.Errorf("不支持的图形渲染模式 %q，仅支持 auto、no_partial 或 software", cfg.GraphicsRenderMode)
		}
		if mode == model.GraphicsRenderModeNoPartial && runtime.GOOS != "windows" && current.EffectiveGraphicsRenderMode() != model.GraphicsRenderModeNoPartial {
			return fmt.Errorf("关闭局部刷新（no_partial）仅在 Windows 生效，当前系统请使用 auto 或 software")
		}
		if mode == model.GraphicsRenderModeAuto {
			cfg.GraphicsRenderMode = ""
		} else {
			cfg.GraphicsRenderMode = mode
		}
	}
	normalizedLaunchArgs, err := model.NormalizeCustomHostLaunchArgs(cfg.CustomHostLaunchArgs)
	if err != nil {
		return err
	}
	cfg.CustomHostLaunchArgs = normalizedLaunchArgs
	cfg.HostLaunchExcludedInjections = model.NormalizeHostLaunchExcludedInjections(cfg.HostLaunchExcludedInjections)
	normalizedExperiments, err := model.NormalizeHostExperimentsConfig(cfg.HostExperiments)
	if err != nil {
		return err
	}
	cfg.HostExperiments = normalizedExperiments
	cfg.ThemeProfile = model.NormalizeThemeProfileConfig(cfg.ThemeProfile)
	cfg.CustomRuntimeModelSlots = current.CustomRuntimeModelSlots
	cfg.ExternalBrowser = current.ExternalBrowser
	return nil
}

type savedConfigChanges struct {
	relay, lightweight, localControl, shortcuts, retention bool
}

func (s *Service) applySavedConfigEffects(previousOutbound model.OutboundProxyConfig, changed savedConfigChanges) error {
	var pricingErr error
	if s.HasGateway {
		_, pricingErr = s.Prices.Reload()
	}
	if changed.relay {
		s.Relay.Apply()
	}
	if !previousOutbound.Equal(s.Config.GetOutboundProxy()) && s.Clients != nil {
		// 出站代理目标切换后旧 Transport 仍持有指向旧代理的空闲连接，必须整体替换。
		s.Clients.InvalidateGlobalPool()
	}
	if changed.lightweight && !s.Config.GetLightweightMode() {
		// 通过保存配置开启轻量模式仅持久化关窗释放偏好，不立刻销毁当前主窗口；
		// 关闭偏好时若主窗口正处于轻量销毁态则恢复显示。即时销毁由托盘入口 SetLightweightMode 触发。
		if hook := s.Desktop().SetLightweightMode; hook != nil {
			hook(false)
		}
	}
	if changed.localControl {
		if hook := s.Desktop().SetLocalControlEnabled; hook != nil {
			_ = hook(s.Config.ReadOnlySnapshot().IsLocalControlEnabled())
		}
	}
	if changed.shortcuts {
		if hook := s.Desktop().SyncGlobalShortcuts; hook != nil {
			snap := s.Config.ReadOnlySnapshot()
			hook(snap.GlobalShowWindowShortcut, snap.GlobalToggleTrayShortcut, model.NormalizeStudioLanguage(snap.Language))
		}
	}
	if s.Poller != nil {
		s.Poller.Wake()
	}
	// 启动和定时维护负责日常裁剪。仅保留周期变更需要额外触发清理。
	if changed.retention {
		s.PruneUsage()
	}
	if pricingErr != nil {
		return fmt.Errorf("configuration saved, but pricing is unavailable: %w", pricingErr)
	}
	return nil
}

func (s *Service) requireLightweightTray() error {
	available := s.Desktop().IsTrayAvailable
	if available == nil || !available() {
		return fmt.Errorf("系统托盘不可用，无法开启轻量模式")
	}
	return nil
}

// SetLightweightMode 切换轻量模式并持久化配置，同步通知桌面宿主销毁或恢复主窗口。
func (s *Service) SetLightweightMode(enabled bool) error {
	return s.UpdateDesktopSettings(true, func(c *model.AppConfig) error {
		c.LightweightMode = enabled
		return nil
	})
}

// UpdateDesktopSettings 将控制面或托盘请求的窗口切换与其余设置一起保存。
// 未指定轻量模式时不碰窗口。显式开启时，即使偏好已保存也要收起当前窗口。
func (s *Service) UpdateDesktopSettings(applyWindow bool, patch func(*model.AppConfig) error) error {
	switchWindow := false
	if _, err := s.Update(func(cfg *model.AppConfig) error {
		previous := cfg.LightweightMode
		if err := patch(cfg); err != nil {
			return err
		}
		if !applyWindow {
			return nil
		}
		switchWindow = previous != cfg.LightweightMode || cfg.LightweightMode
		if cfg.LightweightMode {
			return s.requireLightweightTray()
		}
		return nil
	}); err != nil {
		return err
	}
	if switchWindow {
		if hook := s.Desktop().SetLightweightMode; hook != nil {
			hook(s.Config.GetLightweightMode())
		}
	}
	return nil
}

// SetActivityAutoScroll 持久化日志页自动滚动开关。
func (s *Service) SetActivityAutoScroll(enabled bool) error {
	_, err := s.Update(func(cfg *model.AppConfig) error {
		cfg.ActivityAutoScroll = enabled
		return nil
	})
	return err
}

// UpdateSessionAutoRefresh 持久化会话页自动刷新周期（秒，0 表示关闭）。
func (s *Service) UpdateSessionAutoRefresh(seconds int) error {
	if seconds < 0 {
		return fmt.Errorf("session auto refresh interval must be non-negative")
	}
	_, err := s.Update(func(cfg *model.AppConfig) error {
		cfg.SessionAutoRefreshSeconds = seconds
		return nil
	})
	return err
}

// UpdateAiTitleModel 更新会话 AI 标题使用的模型；传入空串表示恢复默认轻量模型。
func (s *Service) UpdateAiTitleModel(modelID string) error {
	trimmed := strings.TrimSpace(modelID)
	if trimmed != "" {
		var cfg model.AppConfig
		if s.Config != nil {
			cfg = *s.Config.ReadOnlySnapshot()
		}
		if _, err := s.Assistance().SelectTitle(cfg, trimmed); err != nil {
			return err
		}
	}
	_, err := s.Update(func(cfg *model.AppConfig) error {
		cfg.AITitleModel = trimmed
		return nil
	})
	return err
}

// UpdateLanguage 更新界面语言偏好
func (s *Service) UpdateLanguage(lang string) error {
	_, err := s.Update(func(cfg *model.AppConfig) error {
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
func (s *Service) UpdateQuotaRefreshConfig(enabled bool, activeSec int, bgSec int, backgroundEnabled bool) error {
	if err := validateQuotaRefreshIntervals(activeSec, bgSec); err != nil {
		return err
	}
	return s.UpdateAndWakePoller(func(cfg *model.AppConfig) error {
		cfg.QuotaAutoRefreshEnabled = enabled
		cfg.QuotaBackgroundAutoRefreshEnabled = &backgroundEnabled
		cfg.QuotaActiveIntervalSeconds = activeSec
		cfg.QuotaBackgroundIntervalSeconds = bgSec
		return nil
	})
}

func (s *Service) UpdateAndWakePoller(mutate func(*model.AppConfig) error) error {
	if _, err := s.Update(mutate); err != nil {
		return err
	}
	if s.Poller != nil {
		s.Poller.Wake()
	}
	return nil
}
