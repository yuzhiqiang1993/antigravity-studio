package control

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

// CLI 发送与服务端解码使用同一组请求结构，避免把内部配置直接传入控制面。
type controlRequest interface {
	loginRequest | codeRequest | poolRequest | deleteAccountRequest | accountProxyRequest |
		accountSwitchRequest | accountMetaRequest | quotaRefreshRequest | outboundProxyRequest |
		settingsRequest | officialModelsRequest | compressionRequest | issueDraftRequest | sessionSetRequest | accountCheckRequest | handoffRequest | maintenanceRequest |
		hostRequest | hostControlRequest | hostClearRequest | enableHUDRequest | experimentsRequest |
		model.ControlBYOKUpsertRequest | model.ControlBYOKModelUpdateRequest | testModelRequest | toggleBindingRequest | removeProviderRequest |
		themePathRequest | themeInstallRequest | themeCommunityInstallRequest | themeActivateHostRequest |
		model.SaveThemePackDraftRequest | themePackRequest | model.ApplyThemeRequest |
		themeExportAppRequest | themeUninstallRequest |
		model.BrowserLaunchTarget | browserBindRequest | browserProfileCreateRequest |
		browserProfileUpdateRequest | browserProfileDeleteRequest | browserProfileCloseRequest |
		browserProfileClearCacheRequest | model.AddCustomBrowserRequest | browserCustomRemoveRequest |
		browserOpenRequest | browserRootRequest | browserLaunchURLsRequest |
		accountTagRequest | confirmOnlyRequest | modelsSyncRequest | removeModelRequest |
		pricingSetRequest | gatewayPortRequest | nodeCheckActionRequest |
		syncScopeRequest | syncTargetControlRequest | syncExecuteControlRequest |
		syncArchiveExportControlRequest | syncArchiveInspectControlRequest | syncArchiveImportControlRequest |
		sessionGenerateTitleRequest | sessionMoveRequest | sessionDeleteRequest | workspaceImportRequest |
		updateActionRequest | systemPerfRequest
}

// 命令行构造和 HTTP 解码共用字段定义。指针区分零值和未提供的可选参数。
type loginRequest struct {
	OpenBrowser *bool `json:"open_browser"`
	WaitSeconds int   `json:"wait_seconds"`
}

type codeRequest struct {
	Input string `json:"input"`
}

type poolRequest struct {
	Exclude                  []string  `json:"exclude,omitempty"`
	Include                  []string  `json:"include,omitempty"`
	Enabled                  *bool     `json:"enabled,omitempty"`
	Strategy                 *string   `json:"strategy,omitempty"`
	CandidateMinPercent      *int      `json:"candidate_min_percent,omitempty"`
	RateLimitCooldownSeconds *int      `json:"rate_limit_cooldown_seconds,omitempty"`
	ExcludedAccountIDs       *[]string `json:"excluded_account_ids,omitempty"`
	ReplaceExcluded          bool      `json:"replace_excluded,omitempty"`
}

type deleteAccountRequest struct {
	Target  string `json:"target"`
	Confirm bool   `json:"confirm"`
}

type accountProxyRequest struct {
	TestBeforeSave bool   `json:"test_before_save,omitempty"`
	Target         string `json:"target"`
	Enabled        *bool  `json:"enabled,omitempty"`
	Protocol       string `json:"protocol,omitempty"`
	Host           string `json:"host,omitempty"`
	Port           int    `json:"port,omitempty"`
	Username       string `json:"username,omitempty"`
	Password       string `json:"password,omitempty"`
	PasswordEnv    string `json:"password_env,omitempty"`
}

type accountSwitchRequest struct {
	Confirm       bool   `json:"confirm"`
	Target        string `json:"target"`
	ApplyIDE      bool   `json:"apply_ide"`
	ApplyAppCLI   bool   `json:"apply_app_cli"`
	RestartIDE    bool   `json:"restart_ide"`
	RestartApp    bool   `json:"restart_app"`
	RestartVSCode bool   `json:"restart_vscode"`
}

type accountMetaRequest struct {
	Target   string    `json:"target"`
	Primary  *bool     `json:"primary,omitempty"`
	Pinned   *bool     `json:"pinned,omitempty"`
	Disabled *bool     `json:"disabled,omitempty"`
	Tags     *[]string `json:"tags,omitempty"`
	Note     *string   `json:"note,omitempty"`
	Tier     *string   `json:"ultra_tier,omitempty"`
}

type quotaRefreshRequest struct {
	All                bool   `json:"all,omitempty"`
	Target             string `json:"target,omitempty"`
	Enabled            *bool  `json:"enabled,omitempty"`
	ActiveSeconds      *int   `json:"active_seconds,omitempty"`
	BackgroundSeconds  *int   `json:"background_seconds,omitempty"`
	IdleRefreshEnabled *bool  `json:"idle_refresh_enabled,omitempty"`
	RefreshNow         bool   `json:"refresh_now"`
}

type outboundProxyRequest struct {
	TestBeforeSave bool   `json:"test_before_save,omitempty"`
	Mode           string `json:"mode,omitempty"`
	Protocol       string `json:"protocol,omitempty"`
	Host           string `json:"host,omitempty"`
	Port           int    `json:"port,omitempty"`
	Fallback       *bool  `json:"fallback_to_direct,omitempty"`
	Username       string `json:"username,omitempty"`
	Password       string `json:"password,omitempty"`
	PasswordEnv    string `json:"password_env,omitempty"`
	ClearAuth      bool   `json:"clear_auth"`
}

type settingsRequest struct {
	Preset                              *string                      `json:"preset,omitempty"`
	Language                            *string                      `json:"language,omitempty"`
	TitleModel                          *string                      `json:"title_model,omitempty"`
	HUDOptimizeModel                    *string                      `json:"hud_optimize_model,omitempty"`
	Subagent                            *subagentPolicyRequest       `json:"subagent,omitempty"`
	Guardian                            *guardianPolicyRequest       `json:"guardian,omitempty"`
	HostPath                            *hostPathRequest             `json:"host_path,omitempty"`
	CatalogHost                         *string                      `json:"catalog_host,omitempty"`
	CatalogAccount                      *string                      `json:"catalog_account,omitempty"`
	ClearCatalogAccount                 bool                         `json:"clear_catalog_account,omitempty"`
	ReduceMotion                        *bool                        `json:"reduce_motion,omitempty"`
	DesktopNotificationsEnabled         *bool                        `json:"desktop_notifications_enabled,omitempty"`
	AutoCheckUpdate                     *bool                        `json:"auto_check_update,omitempty"`
	AutoDownloadUpdate                  *bool                        `json:"auto_download_update,omitempty"`
	DeveloperMode                       *bool                        `json:"developer_mode,omitempty"`
	LightweightMode                     *bool                        `json:"lightweight_mode,omitempty"`
	SessionAutoRefreshSeconds           *int                         `json:"session_auto_refresh_seconds,omitempty"`
	ActivityAutoScroll                  *bool                        `json:"activity_auto_scroll,omitempty"`
	CollectNonChatLogs                  *bool                        `json:"collect_non_chat_logs,omitempty"`
	ActivityPersistenceEnabled          *bool                        `json:"activity_persistence_enabled,omitempty"`
	ActivityRetentionDays               *int                         `json:"activity_retention_days,omitempty"`
	CommunityQuotaBenchmarkShareEnabled *bool                        `json:"community_quota_benchmark_share_enabled,omitempty"`
	HostLaunchProxyEnvEnabled           *bool                        `json:"host_launch_proxy_env_enabled,omitempty"`
	CustomPricingPath                   *string                      `json:"custom_pricing_path,omitempty"`
	GlobalShowWindowShortcut            *string                      `json:"global_show_window_shortcut,omitempty"`
	GlobalToggleTrayShortcut            *string                      `json:"global_toggle_tray_shortcut,omitempty"`
	RetryGlobalShortcuts                bool                         `json:"retry_global_shortcuts,omitempty"`
	Tray                                *traySettingsRequest         `json:"tray,omitempty"`
	HostLaunchArgs                      *hostLaunchArgsRequest       `json:"host_launch_args,omitempty"`
	HostLaunchExclusions                *hostLaunchExclusionsRequest `json:"host_launch_excluded_injections,omitempty"`
	SidebarOrder                        *[]string                    `json:"sidebar_order,omitempty"`
	PinAccountManager                   *bool                        `json:"pin_account_manager,omitempty"`
}

type traySettingsRequest struct {
	ShowOnlyIcon       *bool   `json:"show_only_icon,omitempty"`
	Style              *string `json:"style,omitempty"`
	ShowActiveSessions *bool   `json:"show_active_sessions,omitempty"`
	ShowAvgDuration    *bool   `json:"show_avg_duration,omitempty"`
	ShowTPS            *bool   `json:"show_tps,omitempty"`
	ShowLatestModel    *bool   `json:"show_latest_model,omitempty"`
}

type hostLaunchArgsRequest struct {
	Host  string `json:"host"`
	Args  string `json:"args,omitempty"`
	Clear bool   `json:"clear,omitempty"`
}

type hostLaunchExclusionsRequest struct {
	Host     string   `json:"host"`
	Excluded []string `json:"excluded"`
}

type subagentPolicyRequest struct {
	Role      string                    `json:"role,omitempty"`
	Remove    bool                      `json:"remove,omitempty"`
	Mode      *string                   `json:"mode,omitempty"`
	ModelID   *string                   `json:"model_id,omitempty"`
	RoleRules *[]model.SubagentRoleRule `json:"role_rules,omitempty"`
}

type guardianPolicyRequest struct {
	Mode    *string `json:"mode,omitempty"`
	ModelID *string `json:"model_id,omitempty"`
}

type hostPathRequest struct {
	Host  string `json:"host"`
	Path  string `json:"path,omitempty"`
	Clear bool   `json:"clear"`
}

type officialModelsRequest struct {
	ModelIDs []string `json:"model_ids"`
	Enable   *bool    `json:"enable"`
}

type issueDraftRequest struct {
	ID    string `json:"id,omitempty"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Repo  string `json:"repo,omitempty"`
}

type compressionRequest struct {
	TargetType     string `json:"target_type"`
	TargetID       string `json:"target_id"`
	Enabled        *bool  `json:"enabled,omitempty"`
	MaxTokenLimit  *int64 `json:"max_token_limit,omitempty"`
	TokenThreshold *int64 `json:"token_threshold,omitempty"`
	Clear          bool   `json:"clear"`
}

type hostRequest struct {
	Host string `json:"host"`
}

type hostControlRequest struct {
	Host          string `json:"host"`
	Action        string `json:"action"` // start | restart | stop
	Confirm       bool   `json:"confirm"`
	SkipPreflight bool   `json:"skip_preflight"`
}

type hostClearRequest struct {
	Host    string `json:"host"`
	Confirm bool   `json:"confirm"`
}

type hudSidebarPatch struct {
	Enabled          *bool   `json:"enabled,omitempty"`
	Expanded         *bool   `json:"expanded,omitempty"`
	ShowPoolQuota    *bool   `json:"show_pool_quota,omitempty"`
	PoolFamily       *string `json:"pool_family,omitempty"`
	PoolWindow       *string `json:"pool_window,omitempty"`
	ShowPoolMembers  *bool   `json:"show_pool_members,omitempty"`
	ShowHostAccount  *bool   `json:"show_host_account,omitempty"`
	ShowAccountQuota *bool   `json:"show_account_quota,omitempty"`
}

type enableHUDRequest struct {
	Host                 string           `json:"host"`
	OptimizeModel        *string          `json:"optimize_model,omitempty"`
	OptimizeCustomPrompt *string          `json:"optimize_custom_prompt,omitempty"`
	OptimizeShortcut     *string          `json:"optimize_shortcut,omitempty"`
	OptimizeWorkspace    *bool            `json:"optimize_workspace,omitempty"`
	OptimizeRules        *bool            `json:"optimize_rules,omitempty"`
	OptimizeHistory      *bool            `json:"optimize_history,omitempty"`
	PromptPrediction     *bool            `json:"prompt_prediction,omitempty"`
	PredictionModel      *string          `json:"prediction_model,omitempty"`
	ShowPoolQuota        *bool            `json:"show_pool_quota,omitempty"`
	PoolSidebar          *hudSidebarPatch `json:"pool_sidebar,omitempty"`
	PetSize              *int             `json:"pet_size,omitempty"`
	PetSpeed             *int             `json:"pet_speed,omitempty"`
	PetStages            *[]int           `json:"pet_stages,omitempty"`
	ShowPet              *bool            `json:"show_pet,omitempty"`
	ResetPet             bool             `json:"reset_pet,omitempty"`
	ShowFileActions      *bool            `json:"show_file_actions,omitempty"`
}

type experimentsRequest struct {
	Enabled    *bool           `json:"enabled,omitempty"`
	Overrides  map[string]bool `json:"overrides"`
	Items      map[string]bool `json:"items,omitempty"`
	Remove     []string        `json:"remove"`
	Replace    bool            `json:"replace"`
	EnableAll  bool            `json:"enable_all,omitempty"`
	DisableAll bool            `json:"disable_all,omitempty"`
}

type testModelRequest struct {
	Target          string `json:"target"`
	CheckTools      bool   `json:"check_tools"`
	ToolProbeStream bool   `json:"tool_probe_stream,omitempty"`
	CheckFast       bool   `json:"check_fast,omitempty"`
	All             bool   `json:"all,omitempty"`
}

type toggleBindingRequest struct {
	BindingID string `json:"binding_id"`
}

type removeProviderRequest struct {
	ProviderID string `json:"provider_id"`
	Confirm    bool   `json:"confirm"`
}

type themePathRequest struct {
	Path string `json:"path"`
}

type themeInstallRequest struct {
	Path     string `json:"path"`
	Target   string `json:"target,omitempty"` // "host" | "studio"
	Apply    bool   `json:"apply,omitempty"`
	Activate bool   `json:"activate,omitempty"`
	Mode     string `json:"mode,omitempty"` // "" | "light" | "dark"
}

type themeCommunityInstallRequest struct {
	ThemeID  string `json:"theme_id"`
	Activate bool   `json:"activate,omitempty"`
	Mode     string `json:"mode,omitempty"` // "" | "light" | "dark"
}

type themeActivateHostRequest struct {
	Source string `json:"source,omitempty"` // "" | "antigravity_plugin" | "preset" | "pack"
	PackID string `json:"pack_id"`
	Mode   string `json:"mode,omitempty"` // "" | "light" | "dark"
}

type themePackRequest struct {
	Dir    string `json:"dir"`
	Output string `json:"output,omitempty"`
}

type themeExportAppRequest struct {
	Source string `json:"source,omitempty"`
	PackID string `json:"pack_id"`
}

type themeUninstallRequest struct {
	PackID  string `json:"pack_id"`
	Target  string `json:"target,omitempty"` // "" | "host" | "studio"
	Confirm bool   `json:"confirm"`
}

type browserBindRequest struct {
	Target           string                  `json:"target"`
	Mode             model.BrowserTargetMode `json:"mode"`
	ProfileID        string                  `json:"profile_id,omitempty"`
	BrowserID        string                  `json:"browser_id,omitempty"`
	ProfileDirectory string                  `json:"profile_directory,omitempty"`
}

type browserProfileCreateRequest struct {
	Name                string                            `json:"name"`
	BrowserID           string                            `json:"browser_id"`
	ProxyMode           model.BrowserProxyMode            `json:"proxy_mode,omitempty"`
	CustomProxy         *model.BrowserCustomProxy         `json:"custom_proxy,omitempty"`
	Region              string                            `json:"region,omitempty"`
	TimezoneMode        model.BrowserTimezoneMode         `json:"timezone_mode,omitempty"`
	Timezone            string                            `json:"timezone,omitempty"`
	Language            string                            `json:"language,omitempty"`
	FingerprintMode     model.BrowserFingerprintMode      `json:"fingerprint_mode,omitempty"`
	FingerprintSeed     string                            `json:"fingerprint_seed,omitempty"`
	FingerprintOverride *model.BrowserFingerprintOverride `json:"fingerprint_override,omitempty"`
	ExtraArgs           string                            `json:"extra_args,omitempty"`
	DirectoryPath       string                            `json:"directory_path,omitempty"`
	Note                string                            `json:"note,omitempty"`
	BindAccount         string                            `json:"bind_account,omitempty"`
}

type browserProfileUpdateRequest struct {
	ID                       string                            `json:"id"`
	BrowserID                string                            `json:"browser_id,omitempty"`
	Name                     string                            `json:"name,omitempty"`
	ProxyMode                model.BrowserProxyMode            `json:"proxy_mode,omitempty"`
	CustomProxy              *model.BrowserCustomProxy         `json:"custom_proxy,omitempty"`
	Region                   string                            `json:"region,omitempty"`
	TimezoneMode             model.BrowserTimezoneMode         `json:"timezone_mode,omitempty"`
	Timezone                 *string                           `json:"timezone,omitempty"`
	Language                 *string                           `json:"language,omitempty"`
	FingerprintMode          model.BrowserFingerprintMode      `json:"fingerprint_mode,omitempty"`
	FingerprintSeed          *string                           `json:"fingerprint_seed,omitempty"`
	FingerprintOverride      *model.BrowserFingerprintOverride `json:"fingerprint_override,omitempty"`
	ResetFingerprintOverride bool                              `json:"reset_fingerprint_override,omitempty"`
	ExtraArgs                *string                           `json:"extra_args,omitempty"`
	Note                     *string                           `json:"note,omitempty"`
	UpdateBinding            bool                              `json:"update_binding,omitempty"`
	BindAccount              string                            `json:"bind_account,omitempty"`
}

type browserProfileDeleteRequest struct {
	ProfileID string `json:"profile_id"`
	Confirm   bool   `json:"confirm"`
}

type browserProfileCloseRequest struct {
	ProfileID string `json:"profile_id,omitempty"`
	All       bool   `json:"all,omitempty"`
}

type browserProfileClearCacheRequest struct {
	ProfileID string `json:"profile_id"`
}

type browserCustomRemoveRequest struct {
	BrowserID string `json:"browser_id"`
}

type browserOpenRequest struct {
	URL            string                     `json:"url,omitempty"`
	URLs           []string                   `json:"urls,omitempty"`
	Target         string                     `json:"target,omitempty"`
	OverrideTarget *model.BrowserLaunchTarget `json:"override_target,omitempty"`
}

type browserRootRequest struct {
	Dir   string `json:"dir,omitempty"`
	Reset bool   `json:"reset,omitempty"`
}

type browserLaunchURLsRequest struct {
	URLs  []string `json:"urls,omitempty"`
	Reset bool     `json:"reset,omitempty"`
}
