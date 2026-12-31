package control

import (
	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// CLI 发送与服务端解码使用同一组请求结构，避免把内部配置直接传入控制面。
type controlRequest interface {
	wire.LoginRequest | wire.CodeRequest | wire.PoolRequest | wire.DeleteAccountRequest | wire.AccountProxyRequest |
		wire.AccountSwitchRequest | wire.AccountMetaRequest | wire.QuotaRefreshRequest | outboundProxyRequest |
		wire.SettingsRequest | officialModelsRequest | compressionRequest | issueDraftRequest | sessionSetRequest | wire.AccountCheckRequest | handoffRequest | maintenanceRequest |
		hostRequest | hostControlRequest | hostClearRequest | wire.EnableHUDRequest | wire.ExperimentsRequest |
		model.ControlBYOKUpsertRequest | model.ControlBYOKModelUpdateRequest | testModelRequest | toggleBindingRequest | removeProviderRequest | fetchProviderRequest |
		themePathRequest | themeInstallRequest | themeCommunityInstallRequest | themeActivateHostRequest |
		model.SaveThemePackDraftRequest | themePackRequest | model.ApplyThemeRequest |
		themeExportAppRequest | themeUninstallRequest |
		model.BrowserLaunchTarget | browserBindRequest | browserProfileCreateRequest |
		browserProfileUpdateRequest | browserProfileDeleteRequest | browserProfileCloseRequest |
		browserProfileClearCacheRequest | model.AddCustomBrowserRequest | browserCustomRemoveRequest |
		browserOpenRequest | browserRootRequest | browserLaunchURLsRequest | browserCandidatesRequest |
		vaultTrackingListRequest | vaultTrackingUpdateRequest |
		wire.AccountTagRequest | confirmOnlyRequest | wire.AccountAvailabilityRequest | wire.AccountClaimResetRequest |
		wire.AccountRevokeRequest | wire.AccountWakeRequest | wire.AccountClaudeScreenRequest |
		modelsSyncRequest | removeModelRequest |
		pricingSetRequest | gatewayPortRequest | nodeCheckActionRequest |
		syncScopeRequest | syncTargetControlRequest | syncExecuteControlRequest |
		syncArchiveExportControlRequest | syncArchiveInspectControlRequest | syncArchiveImportControlRequest |
		sessionGenerateTitleRequest | sessionMoveRequest | sessionDeleteRequest | workspaceImportRequest |
		updateActionRequest | systemPerfRequest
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

type testModelRequest struct {
	Target          string `json:"target"`
	VariantID       string `json:"variant_id,omitempty"`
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
	ProfileID     string                     `json:"profile_id,omitempty"`
	Target        *model.BrowserLaunchTarget `json:"target,omitempty"`
	All           bool                       `json:"all,omitempty"`
	IncludeSystem bool                       `json:"include_system,omitempty"`
	Confirm       bool                       `json:"confirm,omitempty"`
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
