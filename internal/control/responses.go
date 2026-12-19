package control

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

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

type hudResponse struct {
	Config         model.ComposerHUDConfig `json:"config"`
	Hosts          []model.HostCDPStatus   `json:"hosts"`
	PendingRestart *[]string               `json:"pending_restart_hosts,omitempty"`
}

type experimentsResponse struct {
	Config model.HostExperimentsConfig `json:"config"`
	Status model.HostExperimentsStatus `json:"status"`
}
