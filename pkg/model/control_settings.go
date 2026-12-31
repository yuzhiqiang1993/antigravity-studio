package model

// ControlTraySettingsInput 局部更新系统托盘显示配置。
type ControlTraySettingsInput struct {
	ShowOnlyIcon       *bool   `json:"show_only_icon,omitempty"`
	Style              *string `json:"style,omitempty"`
	ShowActiveSessions *bool   `json:"show_active_sessions,omitempty"`
	ShowAvgDuration    *bool   `json:"show_avg_duration,omitempty"`
	ShowTPS            *bool   `json:"show_tps,omitempty"`
	ShowLatestModel    *bool   `json:"show_latest_model,omitempty"`
}

// ControlHostLaunchArgsInput 设置或清除桌面宿主自定义启动参数。
type ControlHostLaunchArgsInput struct {
	Host  string `json:"host"`
	Args  string `json:"args,omitempty"`
	Clear bool   `json:"clear,omitempty"`
}

// ControlHostLaunchExclusionsInput 设置桌面宿主显式移除的自动注入项白名单。
type ControlHostLaunchExclusionsInput struct {
	Host     string   `json:"host"`
	Excluded []string `json:"excluded"`
}

// ControlGeneralSettingsInput 汇聚系统通用、外观动效、托盘、通知、日志、性能、场景预设、全局快捷键与宿主启动配置。
type ControlGeneralSettingsInput struct {
	Preset                              *string                           `json:"preset,omitempty"`
	ReduceMotion                        *bool                             `json:"reduce_motion,omitempty"`
	DesktopNotificationsEnabled         *bool                             `json:"desktop_notifications_enabled,omitempty"`
	AutoCheckUpdate                     *bool                             `json:"auto_check_update,omitempty"`
	AutoDownloadUpdate                  *bool                             `json:"auto_download_update,omitempty"`
	DeveloperMode                       *bool                             `json:"developer_mode,omitempty"`
	LightweightMode                     *bool                             `json:"lightweight_mode,omitempty"`
	GraphicsRenderMode                  *string                           `json:"graphics_render_mode,omitempty"`
	SessionAutoRefreshSeconds           *int                              `json:"session_auto_refresh_seconds,omitempty"`
	ActivityAutoScroll                  *bool                             `json:"activity_auto_scroll,omitempty"`
	CollectNonChatLogs                  *bool                             `json:"collect_non_chat_logs,omitempty"`
	ActivityPersistenceEnabled          *bool                             `json:"activity_persistence_enabled,omitempty"`
	ActivityRetentionDays               *int                              `json:"activity_retention_days,omitempty"`
	CommunityQuotaBenchmarkShareEnabled *bool                             `json:"community_quota_benchmark_share_enabled,omitempty"`
	HostLaunchProxyEnvEnabled           *bool                             `json:"host_launch_proxy_env_enabled,omitempty"`
	CustomPricingPath                   *string                           `json:"custom_pricing_path,omitempty"`
	GlobalShowWindowShortcut            *string                           `json:"global_show_window_shortcut,omitempty"`
	GlobalToggleTrayShortcut            *string                           `json:"global_toggle_tray_shortcut,omitempty"`
	RetryGlobalShortcuts                bool                              `json:"retry_global_shortcuts,omitempty"`
	Tray                                *ControlTraySettingsInput         `json:"tray,omitempty"`
	HostLaunchArgs                      *ControlHostLaunchArgsInput       `json:"host_launch_args,omitempty"`
	HostLaunchExclusions                *ControlHostLaunchExclusionsInput `json:"host_launch_excluded_injections,omitempty"`
}

// HasAny 判断是否指定了任意一项通用设置变更或重试操作。
func (in ControlGeneralSettingsInput) HasAny() bool {
	return in != (ControlGeneralSettingsInput{})
}

// ControlRelayConfigInput 未传字段保留原值，统一阈值和窗口阈值每次只能选择一种。
type ControlRelayConfigInput struct {
	Exclude                  []string  `json:"exclude,omitempty"`
	Include                  []string  `json:"include,omitempty"`
	Enabled                  *bool     `json:"enabled,omitempty"`
	Strategy                 *string   `json:"strategy,omitempty"`
	CandidateMinPercent      *int      `json:"candidate_min_percent,omitempty"`
	FiveHourMinPercent       *int      `json:"five_hour_min_percent,omitempty"`
	WeeklyMinPercent         *int      `json:"weekly_min_percent,omitempty"`
	RateLimitCooldownSeconds *int      `json:"rate_limit_cooldown_seconds,omitempty"`
	ExcludedAccountIDs       *[]string `json:"excluded_account_ids,omitempty"`
	ReplaceExcluded          bool      `json:"replace_excluded,omitempty"`
}
