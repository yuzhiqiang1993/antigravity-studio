package model

type HostType = string

const (
	HostTypeIDE       HostType = "ide"
	HostTypeCursor    HostType = "cursor"
	HostTypeVSCode    HostType = "vscode"
	HostTypeCLI       HostType = "cli"
	HostTypeApp       HostType = "app"
	HostTypeExtension HostType = "extension"
	HostTypeWindsurf  HostType = "windsurf"
	HostTypeTrae      HostType = "trae"
)

type ClientIntegrationState = string

const (
	IntegrationOfficial    ClientIntegrationState = "OFFICIAL"
	IntegrationManaged     ClientIntegrationState = "MANAGED"
	IntegrationDirect      ClientIntegrationState = "DIRECT"
	IntegrationExternal    ClientIntegrationState = "EXTERNAL"
	IntegrationMismatch    ClientIntegrationState = "MISMATCH"
	IntegrationConflict    ClientIntegrationState = "CONFLICT"
	IntegrationUnavailable ClientIntegrationState = "UNAVAILABLE"
)

type ClientConfigurationState = string

const (
	ConfigStateNotEnabled     ClientConfigurationState = "NOT_ENABLED"
	ConfigStateMatched        ClientConfigurationState = "MATCHED"
	ConfigStateNotRunning     ClientConfigurationState = "NOT_RUNNING"
	ConfigStateServiceStopped ClientConfigurationState = "SERVICE_STOPPED"
	ConfigStateNeedsUpdate    ClientConfigurationState = "NEEDS_UPDATE"
	ConfigStateUnavailable    ClientConfigurationState = "UNAVAILABLE"
)

type HostDetailedStatus struct {
	Type        HostType `json:"type"`
	Name        string   `json:"name"`
	IsInstalled bool     `json:"is_installed"`
	IsRunning   bool     `json:"is_running"`
	PIDs        []int    `json:"pids"`
	// ActiveEmail 当前宿主实际登录的账号邮箱（从宿主凭据库真实读取）。
	// 为空表示无法判定或宿主未登录，前端不得据此推断其它账号处于登录态。
	ActiveEmail        *string                  `json:"active_email,omitempty"`
	IntegrationState   ClientIntegrationState   `json:"integration_state"`
	ConfigurationState ClientConfigurationState `json:"configuration_state"`
	ConfiguredEndpoint *string                  `json:"configured_endpoint,omitempty"`
	ExternalEndpoint   *string                  `json:"external_endpoint,omitempty"`
	TargetEndpoint     string                   `json:"target_endpoint"`
	ConfigPath         *string                  `json:"config_path,omitempty"`
	CanEnable          bool                     `json:"can_enable"`
	CanDisable         bool                     `json:"can_disable"`
	CanLaunch          bool                     `json:"can_launch"`
	CustomPath         *string                  `json:"custom_path,omitempty"`
	InstallPath        string                   `json:"install_path"`
	Version            string                   `json:"version"`
	LatestVersion      string                   `json:"latest_version,omitempty"`
	HasUpdate          bool                     `json:"has_update"`
	RolloutPercent     *int                     `json:"rollout_percent,omitempty"`
	VersionUpdateURL   string                   `json:"version_update_url,omitempty"`
	ProxyEndpoint      string                   `json:"proxy_endpoint"`
	LastCheckedAt      int64                    `json:"last_checked_at"`
}

// HostVersionInfo 宿主组件版本更新检测结果（对齐 CMP HostVersionInfo）
type HostVersionInfo struct {
	HostKey        string `json:"host_key"`
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version,omitempty"`
	HasUpdate      bool   `json:"has_update"`
	ReleaseURL     string `json:"release_url,omitempty"`
	LastCheckedAt  int64  `json:"last_checked_at"`
	RolloutPercent *int   `json:"rollout_percent,omitempty"`
}

// IsStagedRollout 是否处于灰度发布阶段 (< 100%)
func (h HostVersionInfo) IsStagedRollout() bool {
	return h.RolloutPercent != nil && *h.RolloutPercent < 100
}

// HostInfo 进程级探测结构（对齐 HostInspector 契约）
type HostInfo struct {
	Type        HostType `json:"type"`
	PID         int      `json:"pid"`
	Executable  string   `json:"executable"`
	CommandLine string   `json:"command_line"`
	IsAlive     bool     `json:"is_alive"`
}
