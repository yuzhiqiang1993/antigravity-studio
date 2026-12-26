package control

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

// CLI 发送与服务端解码使用同一组请求结构，避免把内部配置直接传入控制面。
type controlRequest interface {
	loginRequest | codeRequest | poolRequest | deleteAccountRequest | accountProxyRequest |
		accountSwitchRequest | accountMetaRequest | quotaRefreshRequest | outboundProxyRequest |
		settingsRequest | officialModelsRequest | compressionRequest | issueDraftRequest | sessionSetRequest | accountCheckRequest | handoffRequest | maintenanceRequest |
		hostRequest | hostControlRequest | hostClearRequest | enableHUDRequest | experimentsRequest |
		model.ControlBYOKUpsertRequest | testModelRequest | toggleBindingRequest | removeProviderRequest |
		themePathRequest | themeInstallRequest | themeCommunityInstallRequest | themeActivateHostRequest |
		model.SaveThemePackDraftRequest | themePackRequest | model.ApplyThemeRequest |
		themeExportAppRequest | themeUninstallRequest |
		model.BrowserLaunchTarget | browserBindRequest | browserProfileCreateRequest |
		browserProfileUpdateRequest | browserProfileDeleteRequest | browserProfileCloseRequest |
		browserProfileClearCacheRequest | model.AddCustomBrowserRequest | browserCustomRemoveRequest |
		browserOpenRequest | browserRootRequest | browserLaunchURLsRequest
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
	Target  string    `json:"target"`
	Primary *bool     `json:"primary,omitempty"`
	Pinned  *bool     `json:"pinned,omitempty"`
	Tags    *[]string `json:"tags,omitempty"`
	Note    *string   `json:"note,omitempty"`
	Tier    *string   `json:"ultra_tier,omitempty"`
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
	Language            *string                `json:"language,omitempty"`
	TitleModel          *string                `json:"title_model,omitempty"`
	HUDOptimizeModel    *string                `json:"hud_optimize_model,omitempty"`
	Subagent            *subagentPolicyRequest `json:"subagent,omitempty"`
	Guardian            *guardianPolicyRequest `json:"guardian,omitempty"`
	HostPath            *hostPathRequest       `json:"host_path,omitempty"`
	CatalogHost         *string                `json:"catalog_host,omitempty"`
	CatalogAccount      *string                `json:"catalog_account,omitempty"`
	ClearCatalogAccount bool                   `json:"clear_catalog_account,omitempty"`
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

type enableHUDRequest struct {
	Host            string  `json:"host"`
	OptimizeModel   *string `json:"optimize_model,omitempty"`
	PetSize         *int    `json:"pet_size,omitempty"`
	PetSpeed        *int    `json:"pet_speed,omitempty"`
	PetStages       *[]int  `json:"pet_stages,omitempty"`
	ShowPet         *bool   `json:"show_pet,omitempty"`
	ResetPet        bool    `json:"reset_pet,omitempty"`
	ShowFileActions *bool   `json:"show_file_actions,omitempty"`
}

type experimentsRequest struct {
	Enabled   *bool           `json:"enabled,omitempty"`
	Overrides map[string]bool `json:"overrides"`
	Remove    []string        `json:"remove"`
	Replace   bool            `json:"replace"`
}

type testModelRequest struct {
	Target          string `json:"target"`
	CheckTools      bool   `json:"check_tools"`
	ToolProbeStream bool   `json:"tool_probe_stream,omitempty"`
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
