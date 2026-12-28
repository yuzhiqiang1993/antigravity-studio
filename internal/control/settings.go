package control

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// 控制面只读回可配置字段。压缩提示词、宿主路径和提供商凭据不进入摘要。
type settingsSummary struct {
	Revision                            int64                           `json:"revision"`
	Language                            string                          `json:"language"`
	ThemeMode                           string                          `json:"theme_mode"`
	ThemePalette                        string                          `json:"theme_palette"`
	ReduceMotion                        bool                            `json:"reduce_motion"`
	DesktopNotificationsEnabled         bool                            `json:"desktop_notifications_enabled"`
	AutoCheckUpdate                     bool                            `json:"auto_check_update"`
	AutoDownloadUpdate                  bool                            `json:"auto_download_update"`
	IgnoredVersion                      string                          `json:"ignored_version,omitempty"`
	DeveloperMode                       bool                            `json:"developer_mode"`
	LightweightMode                     bool                            `json:"lightweight_mode"`
	SessionAutoRefreshSeconds           int                             `json:"session_auto_refresh_seconds"`
	ActivityAutoScroll                  bool                            `json:"activity_auto_scroll"`
	CollectNonChatLogs                  bool                            `json:"collect_non_chat_logs"`
	ActivityPersistenceEnabled          bool                            `json:"activity_persistence_enabled"`
	ActivityRetentionDays               int                             `json:"activity_retention_days"`
	CommunityQuotaBenchmarkShareEnabled bool                            `json:"community_quota_benchmark_share_enabled"`
	HostLaunchProxyEnvEnabled           bool                            `json:"host_launch_proxy_env_enabled"`
	HostLaunchExcludedInjections        map[string][]string             `json:"host_launch_excluded_injections,omitempty"`
	HasCustomHostLaunchArgs             map[string]bool                 `json:"has_custom_host_launch_args,omitempty"`
	HasCustomPricingPath                bool                            `json:"has_custom_pricing_path"`
	PricingOverridesCount               int                             `json:"pricing_overrides_count"`
	Tray                                model.TrayTitleConfig           `json:"tray"`
	GlobalShowWindowShortcut            string                          `json:"global_show_window_shortcut,omitempty"`
	GlobalToggleTrayShortcut            string                          `json:"global_toggle_tray_shortcut,omitempty"`
	GlobalShortcuts                     *model.GlobalShortcutsStatus    `json:"global_shortcuts,omitempty"`
	SidebarOrder                        []string                        `json:"sidebar_order,omitempty"`
	PasswordBookPinned                  bool                            `json:"password_book_pinned,omitempty"`
	TitleModel                          string                          `json:"title_model"`
	HUDModel                            string                          `json:"hud_optimize_model"`
	HUDPredictionEnabled                bool                            `json:"hud_prediction_enabled"`
	HUDPredictionModel                  string                          `json:"hud_prediction_model,omitempty"`
	Subagent                            model.SubagentModelPolicy       `json:"subagent"`
	Guardian                            model.PolicyGuardianModelPolicy `json:"guardian"`
	CatalogHost                         string                          `json:"catalog_host"`
	CatalogAccount                      string                          `json:"catalog_account"`
	Outbound                            outboundSummary                 `json:"outbound_proxy"`
	QuotaEnabled                        bool                            `json:"quota_auto_refresh_enabled"`
	ActiveSeconds                       int                             `json:"active_seconds"`
	BackgroundSeconds                   int                             `json:"background_seconds"`
	IdleEnabled                         bool                            `json:"idle_refresh_enabled"`
	Compression                         []compressionSummary            `json:"compression"`
}

type compressionSummary struct {
	TargetType     string `json:"target_type"`
	TargetID       string `json:"target_id"`
	Enabled        bool   `json:"enabled"`
	MaxTokenLimit  int64  `json:"max_token_limit,omitempty"`
	TokenThreshold int64  `json:"token_threshold"`
}

func summarizeSettings(c model.AppConfig, dataDir string, shortcuts *model.GlobalShortcutsStatus) settingsSummary {
	st := settingsSummary{
		Revision: c.ConfigRevision, Language: c.Language, ThemeMode: c.ThemeMode, ThemePalette: c.ThemePalette,
		ReduceMotion: c.ReduceMotion, DesktopNotificationsEnabled: c.DesktopNotificationsEnabled,
		AutoCheckUpdate: c.AutoCheckUpdate, AutoDownloadUpdate: c.IsAutoDownloadUpdateEnabled(),
		IgnoredVersion: model.StringOrEmpty(c.IgnoredVersion), DeveloperMode: c.DeveloperMode,
		LightweightMode: c.LightweightMode, SessionAutoRefreshSeconds: c.SessionAutoRefreshSeconds,
		ActivityAutoScroll: c.ActivityAutoScroll, CollectNonChatLogs: c.CollectNonChatLogs,
		ActivityPersistenceEnabled: c.ActivityPersistenceEnabled, ActivityRetentionDays: c.ActivityRetentionDays,
		CommunityQuotaBenchmarkShareEnabled: c.IsCommunityQuotaBenchmarkShareEnabled(),
		HostLaunchProxyEnvEnabled:           c.IsHostLaunchProxyEnvEnabled(),
		HostLaunchExcludedInjections:        c.HostLaunchExcludedInjections,
		HasCustomPricingPath:                c.CustomPricingPath != nil && strings.TrimSpace(*c.CustomPricingPath) != "",
		PricingOverridesCount:               len(c.PricingOverrides),
		Tray:                                model.NormalizeTrayTitleConfig(c.TrayConfig),
		GlobalShowWindowShortcut:            c.GlobalShowWindowShortcut,
		GlobalToggleTrayShortcut:            c.GlobalToggleTrayShortcut,
		GlobalShortcuts:                     shortcuts,
		TitleModel:                          c.AITitleModel, HUDModel: c.ComposerHUD.OptimizeModel,
		HUDPredictionEnabled: !c.ComposerHUD.DisablePromptPrediction, HUDPredictionModel: c.ComposerHUD.PredictionModel,
		Subagent: c.SubagentModelPolicy, Guardian: c.PolicyGuardianModelPolicy,
		CatalogHost: c.OfficialCatalogHost, CatalogAccount: c.OfficialCatalogAccountID,
		Outbound: redactOutbound(c.OutboundProxy), QuotaEnabled: c.QuotaAutoRefreshEnabled,
		ActiveSeconds: c.QuotaActiveIntervalSeconds, BackgroundSeconds: c.QuotaBackgroundIntervalSeconds,
		IdleEnabled: c.QuotaBackgroundAutoRefreshEnabled == nil || *c.QuotaBackgroundAutoRefreshEnabled,
		Compression: make([]compressionSummary, 0, len(c.CompressionPolicyAssignments)),
	}
	if len(c.CustomHostLaunchArgs) > 0 {
		st.HasCustomHostLaunchArgs = make(map[string]bool, len(c.CustomHostLaunchArgs))
		for k, v := range c.CustomHostLaunchArgs {
			if strings.TrimSpace(v) != "" {
				st.HasCustomHostLaunchArgs[k] = true
			}
		}
	}
	for _, v := range c.CompressionPolicyAssignments {
		st.Compression = append(st.Compression, compressionSummary{
			TargetType: v.TargetType, TargetID: v.TargetID, Enabled: v.Policy.Enabled,
			MaxTokenLimit: v.Policy.MaxTokenLimit, TokenThreshold: v.Policy.TokenThreshold,
		})
	}
	if strings.TrimSpace(dataDir) != "" {
		if prefs, err := store.LoadDesktopPreferences(dataDir); err == nil {
			st.SidebarOrder = effectiveControlSidebarOrder(prefs)
			st.PasswordBookPinned = slices.Contains(st.SidebarOrder, "accountManager")
		}
	}
	return st
}

func (s *Server) currentSettingsSummary() settingsSummary {
	shortcuts := s.studioService.GetGlobalShortcutsStatus()
	return summarizeSettings(s.studioService.GetConfig(), s.dataDir, &shortcuts)
}

func (s *Server) handleSettingsGet(w http.ResponseWriter, _ *http.Request) {
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(s.currentSettingsSummary())})
}

func buildGeneralSettingsInput(req settingsRequest) (service.ControlGeneralSettingsInput, bool) {
	in := service.ControlGeneralSettingsInput{
		Preset:                              req.Preset,
		ReduceMotion:                        req.ReduceMotion,
		DesktopNotificationsEnabled:         req.DesktopNotificationsEnabled,
		AutoCheckUpdate:                     req.AutoCheckUpdate,
		AutoDownloadUpdate:                  req.AutoDownloadUpdate,
		DeveloperMode:                       req.DeveloperMode,
		LightweightMode:                     req.LightweightMode,
		SessionAutoRefreshSeconds:           req.SessionAutoRefreshSeconds,
		ActivityAutoScroll:                  req.ActivityAutoScroll,
		CollectNonChatLogs:                  req.CollectNonChatLogs,
		ActivityPersistenceEnabled:          req.ActivityPersistenceEnabled,
		ActivityRetentionDays:               req.ActivityRetentionDays,
		CommunityQuotaBenchmarkShareEnabled: req.CommunityQuotaBenchmarkShareEnabled,
		HostLaunchProxyEnvEnabled:           req.HostLaunchProxyEnvEnabled,
		CustomPricingPath:                   req.CustomPricingPath,
		GlobalShowWindowShortcut:            req.GlobalShowWindowShortcut,
		GlobalToggleTrayShortcut:            req.GlobalToggleTrayShortcut,
		RetryGlobalShortcuts:                req.RetryGlobalShortcuts,
	}
	if req.Tray != nil {
		in.Tray = &service.ControlTraySettingsInput{
			ShowOnlyIcon:       req.Tray.ShowOnlyIcon,
			Style:              req.Tray.Style,
			ShowActiveSessions: req.Tray.ShowActiveSessions,
			ShowAvgDuration:    req.Tray.ShowAvgDuration,
			ShowTPS:            req.Tray.ShowTPS,
			ShowLatestModel:    req.Tray.ShowLatestModel,
		}
	}
	if req.HostLaunchArgs != nil {
		in.HostLaunchArgs = &service.ControlHostLaunchArgsInput{
			Host: req.HostLaunchArgs.Host, Args: req.HostLaunchArgs.Args, Clear: req.HostLaunchArgs.Clear,
		}
	}
	if req.HostLaunchExclusions != nil {
		in.HostLaunchExclusions = &service.ControlHostLaunchExclusionsInput{
			Host: req.HostLaunchExclusions.Host, Excluded: req.HostLaunchExclusions.Excluded,
		}
	}
	hasAny := in.Preset != nil || in.ReduceMotion != nil || in.DesktopNotificationsEnabled != nil ||
		in.AutoCheckUpdate != nil || in.AutoDownloadUpdate != nil ||
		in.DeveloperMode != nil || in.LightweightMode != nil ||
		in.SessionAutoRefreshSeconds != nil || in.ActivityAutoScroll != nil ||
		in.CollectNonChatLogs != nil || in.ActivityPersistenceEnabled != nil ||
		in.ActivityRetentionDays != nil || in.CommunityQuotaBenchmarkShareEnabled != nil ||
		in.HostLaunchProxyEnvEnabled != nil || in.CustomPricingPath != nil ||
		in.GlobalShowWindowShortcut != nil || in.GlobalToggleTrayShortcut != nil ||
		in.RetryGlobalShortcuts || in.Tray != nil ||
		in.HostLaunchArgs != nil || in.HostLaunchExclusions != nil
	return in, hasAny
}

var controlSidebarAllowed = []string{"overview", "accounts", "models", "customize", "sessions", "usage", "activity", "backup", "accountManager"}

func effectiveControlSidebarOrder(prefs store.DesktopPreferences) []string {
	order := []string{"overview"}
	found := false
	for _, raw := range prefs.SidebarOrder {
		id := raw
		if id == "passwords" || id == "browsers" {
			id = "accountManager"
		}
		if slices.Contains(controlSidebarAllowed, id) {
			found = true
			if !slices.Contains(order, id) {
				order = append(order, id)
			}
		}
	}
	if found {
		return order
	}
	order = []string{"overview", "accounts", "models", "customize", "sessions", "usage", "activity", "backup"}
	if prefs.PasswordBookPinned {
		order = slices.Insert(order, 2, "accountManager")
	}
	return order
}

func (s *Server) applySidebarPreferences(order *[]string, pinAccountManager *bool) error {
	if strings.TrimSpace(s.dataDir) == "" {
		return fmt.Errorf("未找到桌面偏好存储目录")
	}
	if order != nil {
		for _, id := range *order {
			if !slices.Contains(controlSidebarAllowed, strings.TrimSpace(id)) {
				return fmt.Errorf("不支持的侧栏项 %q，可选：%s", id, strings.Join(controlSidebarAllowed, ", "))
			}
		}
	}
	return store.UpdateDesktopPreferences(s.dataDir, func(p *store.DesktopPreferences) {
		next := effectiveControlSidebarOrder(*p)
		if order != nil {
			clean := []string{"overview"}
			for _, raw := range *order {
				id := strings.TrimSpace(raw)
				if !slices.Contains(clean, id) {
					clean = append(clean, id)
				}
			}
			next = clean
		}
		if pinAccountManager != nil {
			idx := slices.Index(next, "accountManager")
			if *pinAccountManager && idx < 0 {
				at := len(next)
				if accIdx := slices.Index(next, "accounts"); accIdx >= 0 {
					at = accIdx + 1
				}
				next = slices.Insert(next, at, "accountManager")
			} else if !*pinAccountManager && idx >= 0 {
				next = slices.Delete(next, idx, idx+1)
			}
		}
		p.SidebarOrder = next
		p.PasswordBookPinned = slices.Contains(next, "accountManager")
	})
}
