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
		model.ControlOAuthStatus | model.AccountPoolRelayConfig | model.OutboundProxyConfig |
		model.ControlAccountSummary | *model.OutboundProxyTestResult | *model.AccountSwitchReport |
		model.ComposerHUDConfig | model.SubagentModelPolicy | model.PolicyGuardianModelPolicy |
		service.ControlQuotaRefreshResult |
		[]model.ControlHostSummary |
		[]model.ControlBYOKProviderSummary | *model.ControlBYOKUpsertResult | *model.TestModelResult |
		model.ThemeValidationReport | model.ThemePackActionResult | model.ThemeExportToAppResult |
		model.ThemeActivateHostResult | model.CommunityThemeCatalog |
		map[string]string | map[string]bool | officialModelsResponse | issueDraftResponse | []map[string]string
}

func responseData[T controlResponse](value T) json.RawMessage {
	raw, _ := json.Marshal(value)
	return raw
}

type issueDraftResponse struct {
	URL       string `json:"url"`
	IssuesURL string `json:"issues_url"`
}

type pingResponse struct {
	Product   string `json:"product"`
	Version   string `json:"version"`
	ProxyPort int    `json:"proxy_port"`
	Running   bool   `json:"is_proxy_running"`
}

type accountsResponse struct {
	Accounts []model.ControlAccountSummary `json:"accounts"`
	Relay    model.AccountPoolRelayConfig  `json:"relay_config"`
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
	Config         model.ComposerHUDConfig `json:"config"`
	Hosts          []model.HostCDPStatus   `json:"hosts"`
	PendingRestart *[]string               `json:"pending_restart_hosts,omitempty"`
}

type experimentsResponse struct {
	Config model.HostExperimentsConfig `json:"config"`
	Status model.HostExperimentsStatus `json:"status"`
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

type themeInstallResponse struct {
	model.ThemePackActionResult
	Activated *model.ThemeActivateHostResult `json:"activated,omitempty"`
}

type themeUninstallResponse struct {
	PackID  string `json:"pack_id"`
	Target  string `json:"target,omitempty"`
	Removed bool   `json:"removed"`
}
