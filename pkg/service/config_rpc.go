package service

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/settings"
)

func (s *StudioService) settings() *settings.Service {
	if s != nil && s.settingsSvc != nil {
		return s.settingsSvc
	}
	return s.buildSettingsService()
}

func (s *StudioService) buildSettingsService() *settings.Service {
	cfg := &settings.Service{
		Config: s.configStore, Accounts: s.accountStore, Relay: s.relay(), Prices: &s.pricing, Poller: s.quotaPoller,
		CDP: s.cdpManager, HUD: &s.hud, Probe: s.catalogProbe, Clients: s.clientRegistry, HasGateway: s.proxyServer != nil,
		Desktop: s.desktopHostBridge, Assistance: s.assist, PruneUsage: func() { s.usageReports().Prune() },
		OnCommunityShareChanged: func(enabled bool) {
			if s.reports.QuotaValue != nil {
				s.reports.QuotaValue.OnShareConfigChanged(enabled)
			}
		},
	}
	if s.eventBus != nil {
		cfg.NotifyConfigChanged = s.eventBus.NotifyConfigChanged
		cfg.OnLanguageChanged = func() {
			s.themeManager().SyncInstalledHostThemeLabels()
			s.eventBus.EmitThemesUpdated()
		}
	}
	return cfg
}

func (s *StudioService) updateConfig(mutator func(*model.AppConfig) error) (model.AppConfig, error) {
	return s.settings().Update(mutator)
}

func (s *StudioService) updateConfigWithAccounts(mutator func(*model.AppConfig, []model.AccountInfo) error) (model.AppConfig, error) {
	return s.settings().UpdateWithAccounts(mutator)
}

func (s *StudioService) updateConfigAndWakePoller(mutate func(*model.AppConfig) error) error {
	return s.settings().UpdateAndWakePoller(mutate)
}

// GetConfig 获取当前系统配置
func (s *StudioService) GetConfig() model.AppConfig {
	return s.settings().GetConfig()
}

// GetAppConfig 规范别名
func (s *StudioService) GetAppConfig() model.AppConfig {
	return s.GetConfig()
}

// SaveConfig 保存整份快照，拒绝覆盖快照读取后已经提交的字段级更新。
func (s *StudioService) SaveConfig(cfg model.AppConfig) error {
	return s.settings().SaveConfig(cfg)
}

// SetLightweightMode 切换轻量模式并持久化配置，同步通知桌面宿主销毁或恢复主窗口。
func (s *StudioService) SetLightweightMode(enabled bool) error {
	return s.settings().SetLightweightMode(enabled)
}

// SetActivityAutoScroll 持久化日志页自动滚动开关。
func (s *StudioService) SetActivityAutoScroll(enabled bool) error {
	return s.settings().SetActivityAutoScroll(enabled)
}

// UpdateSessionAutoRefresh 持久化会话页自动刷新周期（秒，0 表示关闭）。
func (s *StudioService) UpdateSessionAutoRefresh(seconds int) error {
	return s.settings().UpdateSessionAutoRefresh(seconds)
}

// GetAiTitleModelOptions 返回 AI 标题可选的模型（与提示词优化共用同一数据源与默认轻量模型规则）。
func (s *StudioService) GetAiTitleModelOptions() []model.TitleModelOption {
	return s.assist().GetPromptOptimizeModelOptions()
}

// UpdateAiTitleModel 更新会话 AI 标题使用的模型；传入空串表示恢复默认轻量模型。
func (s *StudioService) UpdateAiTitleModel(modelID string) error {
	return s.settings().UpdateAiTitleModel(modelID)
}

// UpdateLanguage 更新界面语言偏好
func (s *StudioService) UpdateLanguage(lang string) error {
	return s.settings().UpdateLanguage(lang)
}

// UpdateQuotaRefreshConfig 更新配额自动刷新配置并持久化至 config.v2.json
func (s *StudioService) UpdateQuotaRefreshConfig(enabled bool, activeSec int, bgSec int, backgroundEnabled bool) error {
	return s.settings().UpdateQuotaRefreshConfig(enabled, activeSec, bgSec, backgroundEnabled)
}

// DesktopSettingsProfileSnapshot 等仅供原生快捷场景使用，不注册控制面或 RPC 写入能力。
type DesktopSettingsProfileSnapshot = settings.ProfileSnapshot

func DesktopSettingsProfiles(s *StudioService) (*DesktopSettingsProfileSnapshot, error) {
	return s.settings().Profiles(s.gatewayPort())
}

func SaveDesktopSettingsProfile(s *StudioService, name string, preview *DesktopSettingsProfileSnapshot) error {
	return s.settings().SaveProfile(name, preview.Revision, preview.ConfigRevision, s.gatewayPort())
}

func DeleteDesktopSettingsProfile(s *StudioService, name string, preview *DesktopSettingsProfileSnapshot) error {
	return s.configStore.UpdateSettingsProfile(preview.Revision, name, nil)
}

func ApplyDesktopSettingsProfile(s *StudioService, name string, preview *DesktopSettingsProfileSnapshot) error {
	return s.settings().ApplyProfile(name, preview.Revision, preview.ConfigRevision, s.gatewayPort())
}
