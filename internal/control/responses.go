package control

import (
	"encoding/json"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

// 仅允许对外响应类型进入 data。账号和服务商使用控制面摘要，不能返回含凭据的内部对象。
type controlResponse interface {
	pingResponse | accountsResponse | hostToggleResponse | hostControlResponse | clearKeyResponse |
		hudResponse | experimentsResponse | themesListResponse | themeApplyResponse | themeUninstallResponse |
		themeInstallResponse | model.ControlStatusSnapshot | model.ControlDoctorReport |
		model.ControlOAuthStatus | model.AccountPoolRelayConfig | outboundSummary |
		model.ControlAccountSummary | *model.OutboundProxyTestResult | accountSwitchSummary |
		model.ComposerHUDConfig | model.SubagentModelPolicy | model.PolicyGuardianModelPolicy |
		service.ControlQuotaRefreshResult | settingsSummary | failureResponse | modelsListResponse |
		usageResponse | sessionsResponse | accountCheckResponse | handoffResponse | maintenanceResponse | verifyResponse |
		[]model.ControlHostSummary |
		[]model.ControlBYOKProviderSummary | *model.ControlBYOKUpsertResult | *model.TestModelResult |
		model.ControlBYOKModelSummary | []model.ModelTestResult | []model.DiscoveredModelInfo |
		model.ThemeValidationReport | model.ThemePackActionResult | model.ThemeExportToAppResult |
		model.ThemeActivateHostResult | model.CommunityThemeCatalog | model.EditableThemePack |
		model.BrowserEnvironmentSnapshot | model.ManagedBrowserProfile | model.ExternalURLOpenResult |
		model.CustomBrowserEntry | []service.ControlCandidateResult | []service.ControlVaultEntrySummary |
		vaultTrackingUpdateResponse | browserCloseResponse | browserClearCacheResponse |
		service.ControlAvailabilitySummary | *model.RevokeRefreshTokenResult |
		accountWakeResponse | accountClaudeScreenResponse | activityLogsControlResponse |
		map[string]string | map[string]bool | officialModelsResponse | issueDraftResponse | []map[string]string |
		accountTagsResponse | accountCleanResponse | hostLaunchPreviewResponse | modelsSyncResponse |
		pricingResponse | networkStatusResponse | gatewayPortResponse | nodeCheckControlResponse |
		syncStatusResponse | syncTargetTestResponse | syncExecuteResponse |
		syncArchiveExportResponse | syncArchiveInspectResponse | syncArchiveImportResponse |
		quotaValueControlResponse | latencyControlResponse |
		sessionSubagentsResponse | sessionTitlesResponse | sessionMoveResponse | sessionDeleteResponse | workspaceImportResponse |
		announcementsControlResponse | updateControlResponse | activityClearResponse | systemPerfResponse |
		model.ReleaseChangelogEntry | model.ReleaseChangelogListResult | controlInstallStatus
}

func responseData[T controlResponse](value T) json.RawMessage {
	raw, _ := json.Marshal(value)
	return raw
}

type accountSwitchSummary struct {
	OverallStatus         model.AccountSwitchOverallStatus `json:"overallStatus"`
	PrimaryAccountUpdated bool                             `json:"primaryAccountUpdated"`
	TargetEmail           string                           `json:"targetEmail"`
	Targets               map[string]switchTargetSummary   `json:"targets"`
}

type switchTargetSummary struct {
	Status             model.AccountSwitchTargetStatus `json:"status"`
	RollbackIncomplete bool                            `json:"rollback_incomplete,omitempty"`
}

type outboundSummary struct {
	Mode             string `json:"mode"`
	Protocol         string `json:"protocol"`
	Host             string `json:"host"`
	Port             int    `json:"port"`
	HasAuth          bool   `json:"has_auth"`
	FallbackToDirect bool   `json:"fallback_to_direct"`
}

type issueDraftResponse struct {
	Title     string `json:"title"`
	Body      string `json:"body"`
	URL       string `json:"url"`
	IssuesURL string `json:"issues_url"`
}

// 旧版本会忽略新的写入条件，不能只按产品版本判断是否支持。
const controlProtocol = 3

type pingResponse struct {
	Protocol  int    `json:"control_protocol"`
	Product   string `json:"product"`
	Version   string `json:"version"`
	ProxyPort int    `json:"proxy_port"`
	Running   bool   `json:"is_proxy_running"`
}

type accountsResponse struct {
	Accounts   []model.ControlAccountSummary `json:"accounts"`
	Relay      model.AccountPoolRelayConfig  `json:"relay_config"`
	CustomTags []string                      `json:"custom_tags,omitempty"`
	PoolQuota  *model.ComposerHUDPoolQuota   `json:"pool_quota,omitempty"`
}

type hostToggleResponse struct {
	Results []model.HostProxyToggleResult `json:"results"`
	Hosts   *[]model.ControlHostSummary   `json:"hosts,omitempty"`
}

type hostControlResponse struct {
	Result    *model.HostControlResult         `json:"result,omitempty"`
	Preflight *model.HostLaunchPreflightResult `json:"preflight"`
}

type clearKeyResponse struct {
	Host    string `json:"host"`
	Cleared bool   `json:"cleared"`
}

type officialModelsResponse struct {
	ModelIDs []string `json:"model_ids"`
	Enabled  bool     `json:"enabled"`
}

type hudResponse struct {
	Pet            *hudPetSummary          `json:"pet,omitempty"`
	Config         model.ComposerHUDConfig `json:"config"`
	Hosts          []model.HostCDPStatus   `json:"hosts"`
	PendingRestart *[]string               `json:"pending_restart_hosts,omitempty"`
}

type experimentCatalogEntry struct {
	model.HostExperimentCatalogItem
	Enabled bool `json:"enabled"`
}

type experimentsResponse struct {
	Config  model.HostExperimentsConfig `json:"config"`
	Status  model.HostExperimentsStatus `json:"status"`
	Catalog []experimentCatalogEntry    `json:"catalog,omitempty"`
}

type themesListResponse struct {
	ThemeMode    string                     `json:"theme_mode"`
	ThemePalette string                     `json:"theme_palette"`
	ThemeProfile model.ThemeProfileConfig   `json:"theme_profile"`
	Catalog      model.ThemeCatalogSnapshot `json:"catalog"`
}

type themeApplyResponse struct {
	ThemeMode    string                   `json:"theme_mode"`
	ThemePalette string                   `json:"theme_palette"`
	ThemeProfile model.ThemeProfileConfig `json:"theme_profile"`
}

type browserCloseResponse struct {
	ProfileID   string `json:"profile_id,omitempty"`
	ClosedCount int    `json:"closed_count"`
}

type browserClearCacheResponse struct {
	ProfileID  string `json:"profile_id"`
	FreedBytes int64  `json:"freed_bytes"`
}

type themeInstallResponse struct {
	model.ThemePackActionResult
	Activated *model.ThemeActivateHostResult `json:"activated,omitempty"`
}

type themeUninstallResponse struct {
	PackID  string `json:"pack_id"`
	Target  string `json:"target,omitempty"`
	Removed bool   `json:"removed"`
}
