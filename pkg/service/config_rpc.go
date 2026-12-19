package service

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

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
	s.pricing.CommitMu.Lock()
	prevLang := ""
	prevThemeMode := ""
	if s.configStore != nil {
		prev := s.configStore.Get()
		prevLang = model.NormalizeHUDLanguage(prev.Language)
		prevThemeMode = model.NormalizeThemeMode(prev.ThemeMode)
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
		s.pricing.CommitMu.Unlock()
		return model.AppConfig{}, err
	}
	committed := s.configStore.Get()
	nextLang := model.NormalizeHUDLanguage(committed.Language)
	nextThemeMode := model.NormalizeThemeMode(committed.ThemeMode)
	// 与提交顺序一致地同步策略与配置广播，覆盖 Composer 专用保存、槽位对账和全量 SaveConfig；不在 Update 回调内做副作用。
	if s.cdpManager != nil {
		s.cdpManager.SetHUDLanguage(nextLang)
		if s.cdpManager.SetAutoInjectionEnabled(model.NormalizeComposerHUDConfig(committed.ComposerHUD).AutoInject) {
			s.hud.WakeAutoInject()
		}
	}
	if s.eventBus != nil {
		s.eventBus.EmitConfigChanged(committed)
	}
	s.pricing.CommitMu.Unlock()
	if prevThemeMode != "" && prevThemeMode != nextThemeMode {
		if hook := s.desktopHostBridge().SetThemeMode; hook != nil {
			hook(nextThemeMode)
		}
	}
	if prevLang != "" && prevLang != nextLang {
		s.hud.EnqueuePush(s.cdpManager, "")
	}
	return committed, nil
}

// SaveConfig 保存整份快照，拒绝覆盖快照读取后已经提交的字段级更新。
func (s *StudioService) SaveConfig(cfg model.AppConfig) error {
	relayChanged := false
	previousOutbound := s.configStore.GetOutboundProxy()
	lightweightChanged := false
	localControlChanged := false
	if _, err := s.updateConfigWithAccounts(func(current *model.AppConfig, accounts []model.AccountInfo) error {
		if cfg.ConfigRevision != current.ConfigRevision {
			return fmt.Errorf("%w (配置已更新，请重新加载后再保存)", ErrConfigConflict)
		}
		if err := s.relay().Validate(accounts, cfg.AccountPoolRelayConfig); err != nil {
			return err
		}
		if cfg.QuotaActiveIntervalSeconds != current.QuotaActiveIntervalSeconds || cfg.QuotaBackgroundIntervalSeconds != current.QuotaBackgroundIntervalSeconds {
			if err := validateQuotaRefreshIntervals(cfg.QuotaActiveIntervalSeconds, cfg.QuotaBackgroundIntervalSeconds); err != nil {
				return err
			}
		}
		lightweightChanged = cfg.LightweightMode != current.LightweightMode
		localControlChanged = cfg.IsLocalControlEnabled() != current.IsLocalControlEnabled()
		if lightweightChanged && cfg.LightweightMode {
			if err := s.requireLightweightTray(); err != nil {
				return err
			}
		}
		relayChanged = !reflect.DeepEqual(current.AccountPoolRelayConfig, cfg.AccountPoolRelayConfig)
		cfg.AITitleModel = strings.TrimSpace(cfg.AITitleModel)
		// 只校验新选择的非空模型；旧型号下架不能阻止用户保存其他设置。
		if cfg.AITitleModel != "" && cfg.AITitleModel != strings.TrimSpace(current.AITitleModel) {
			if _, err := selectedAuxiliaryModelOption(s, *current, cfg.AITitleModel, auxiliaryPurposeSessionTitle); err != nil {
				return err
			}
		}
		if cfg.ComposerHUD != (model.ComposerHUDConfig{}) {
			cfg.ComposerHUD = model.NormalizeComposerHUDConfig(cfg.ComposerHUD)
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
		cfg.CustomRuntimeModelSlots = current.CustomRuntimeModelSlots
		if !reflect.DeepEqual(cfg.ModelRouteVariants, current.ModelRouteVariants) ||
			!reflect.DeepEqual(cfg.ProviderModelBindings, current.ProviderModelBindings) ||
			!reflect.DeepEqual(cfg.Providers, current.Providers) {
			if officialIDs := s.catalogProbe.OfficialRuntimeModelIDs(); len(officialIDs) != 0 {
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
	var pricingErr error
	if s.proxyServer != nil {
		_, pricingErr = s.pricing.Reload()
	}
	if relayChanged {
		s.relay().Apply()
	}
	if !previousOutbound.Equal(s.configStore.GetOutboundProxy()) && s.clientRegistry != nil {
		// 出站代理目标切换后旧 Transport 仍持有指向旧代理的空闲连接，必须整体替换。
		s.clientRegistry.InvalidateGlobalPool()
	}
	if lightweightChanged && !s.configStore.GetLightweightMode() {
		// 通过保存配置开启轻量模式仅持久化关窗释放偏好，不立刻销毁当前主窗口；
		// 关闭偏好时若主窗口正处于轻量销毁态则恢复显示。即时销毁由托盘入口 SetLightweightMode 触发。
		if hook := s.desktopHostBridge().SetLightweightMode; hook != nil {
			hook(false)
		}
	}
	if localControlChanged {
		if hook := s.desktopHostBridge().SetLocalControlEnabled; hook != nil {
			_ = hook(s.configStore.Get().IsLocalControlEnabled())
		}
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
	s.usageReports().Prune()
	if pricingErr != nil {
		return fmt.Errorf("configuration saved, but pricing is unavailable: %w", pricingErr)
	}
	return nil
}

func (s *StudioService) requireLightweightTray() error {
	available := s.desktopHostBridge().IsTrayAvailable
	if available == nil || !available() {
		return fmt.Errorf("系统托盘不可用，无法开启轻量模式")
	}
	return nil
}

// SetLightweightMode 切换轻量模式并持久化配置，同步通知桌面宿主销毁或恢复主窗口。
func (s *StudioService) SetLightweightMode(enabled bool) error {
	prev := false
	if enabled {
		if err := s.requireLightweightTray(); err != nil {
			return err
		}
	}
	if _, err := s.updateConfig(func(cfg *model.AppConfig) error {
		prev = cfg.LightweightMode
		cfg.LightweightMode = enabled
		return nil
	}); err != nil {
		return err
	}
	if prev != enabled || enabled {
		if hook := s.desktopHostBridge().SetLightweightMode; hook != nil {
			hook(s.configStore.GetLightweightMode())
		}
	}
	return nil
}

// SetActivityAutoScroll 持久化日志页自动滚动开关。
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
	return auxiliaryModelOptionsFromConfig(s)
}

// UpdateAiTitleModel 更新会话 AI 标题使用的模型；传入空串表示恢复默认轻量模型。
func (s *StudioService) UpdateAiTitleModel(modelID string) error {
	trimmed := strings.TrimSpace(modelID)
	if trimmed != "" {
		var cfg model.AppConfig
		if s.configStore != nil {
			cfg = s.configStore.Get()
		}
		if _, err := selectedAuxiliaryModelOption(s, cfg, trimmed, auxiliaryPurposeSessionTitle); err != nil {
			return err
		}
	}
	_, err := s.updateConfig(func(cfg *model.AppConfig) error {
		cfg.AITitleModel = trimmed
		return nil
	})
	return err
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
	return s.updateConfigAndWakePoller(func(cfg *model.AppConfig) error {
		cfg.QuotaAutoRefreshEnabled = enabled
		cfg.QuotaActiveIntervalSeconds = activeSec
		cfg.QuotaBackgroundIntervalSeconds = bgSec
		return nil
	})
}

func (s *StudioService) updateConfigAndWakePoller(mutate func(*model.AppConfig) error) error {
	if _, err := s.updateConfig(mutate); err != nil {
		return err
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
	return nil
}
