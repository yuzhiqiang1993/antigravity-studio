package model

import "strings"

type HostType = string

// 宿主物理目录与环境变量是与官方客户端共用的存储契约。
const (
	GeminiDirName   = ".gemini"
	AppDataDirName  = "antigravity"
	IDEDataDirName  = "antigravity-ide"
	CLIDataDirName  = "antigravity-cli"
	AppDataDirEnv   = "ANTIGRAVITY_APP_DATA_DIR"
	CloudCodeURLEnv = "CLOUD_CODE_URL"
)

const (
	HostTypeIDE       HostType = "ide"
	HostTypeVSCode    HostType = "vscode"
	HostTypeCLI       HostType = "cli"
	HostTypeApp       HostType = "app"
	HostTypeExtension HostType = "extension"
)

// HostDisplayName 返回四类宿主面向用户的名称。未知标识原样返回。
func HostDisplayName(hostType HostType) string {
	switch hostType {
	case HostTypeApp:
		return "Antigravity App"
	case HostTypeIDE:
		return "Antigravity IDE"
	case HostTypeCLI:
		return "Antigravity CLI"
	case HostTypeExtension, HostTypeVSCode:
		return "VS Code"
	default:
		return string(hostType)
	}
}

type ClientIntegrationState = string

const (
	IntegrationManaged     ClientIntegrationState = "MANAGED"
	IntegrationDirect      ClientIntegrationState = "DIRECT"
	IntegrationUnavailable ClientIntegrationState = "UNAVAILABLE"
)

type ClientConfigurationState = string

const (
	ConfigStateNotEnabled  ClientConfigurationState = "NOT_ENABLED"
	ConfigStateMatched     ClientConfigurationState = "MATCHED"
	ConfigStateNotRunning  ClientConfigurationState = "NOT_RUNNING"
	ConfigStateNeedsUpdate ClientConfigurationState = "NEEDS_UPDATE"
	ConfigStateUnavailable ClientConfigurationState = "UNAVAILABLE"
)

// HostRuntimeRouteState 描述运行中宿主与本地网关的真实路由生效态。
type HostRuntimeRouteState = string

const (
	HostRuntimeRouteDirect            HostRuntimeRouteState = "direct"
	HostRuntimeRouteManaged           HostRuntimeRouteState = "managed"
	HostRuntimeRouteRestartRequired   HostRuntimeRouteState = "restart_required"
	HostRuntimeRouteDirectPassthrough HostRuntimeRouteState = "direct_passthrough"
)

// HostProxyToggleEffect 描述接入/断开宿主代理操作对当前运行实例的实际生效方式。
type HostProxyToggleEffect = string

const (
	HostToggleEffectHotRPC            HostProxyToggleEffect = "hot_rpc"
	HostToggleEffectHotManaged        HostProxyToggleEffect = "hot_managed"
	HostToggleEffectHotPassthrough    HostProxyToggleEffect = "hot_passthrough"
	HostToggleEffectDirect            HostProxyToggleEffect = "direct"
	HostToggleEffectConfiguredOffline HostProxyToggleEffect = "configured_offline"
	HostToggleEffectRestartRequired   HostProxyToggleEffect = "restart_required"
)

// HostProxyToggleResult 返回接入/断开操作后的即时生效结论，供界面区分热生效与重启引导。
type HostProxyToggleResult struct {
	HostType           HostType               `json:"host_type"`
	IntegrationState   ClientIntegrationState `json:"integration_state"`
	RuntimeRouteState  HostRuntimeRouteState  `json:"runtime_route_state"`
	Effect             HostProxyToggleEffect  `json:"effect"`
	RestartRequired    bool                   `json:"restart_required"`
	PassthroughActive  bool                   `json:"passthrough_active"`
	CanOneClickRestart bool                   `json:"can_one_click_restart"`
}

type HostDetailedStatus struct {
	Type        HostType `json:"type"`
	Name        string   `json:"name"`
	IsInstalled bool     `json:"is_installed"`
	IsRunning   bool     `json:"is_running"`
	PIDs        []int    `json:"pids"`
	// ActiveEmail 当前宿主实际登录的账号邮箱（从宿主凭据库真实读取）。
	// 为空表示无法判定或宿主未登录，前端不得据此推断其它账号处于登录态。
	ActiveEmail             *string                  `json:"active_email,omitempty"`
	IntegrationState        ClientIntegrationState   `json:"integration_state"`
	ConfigurationState      ClientConfigurationState `json:"configuration_state"`
	RuntimeRouteState       HostRuntimeRouteState    `json:"runtime_route_state,omitempty"`
	RestartRequired         bool                     `json:"restart_required,omitempty"`
	PassthroughActive       bool                     `json:"passthrough_active,omitempty"`
	ConfiguredEndpoint      *string                  `json:"configured_endpoint,omitempty"`
	ExternalEndpoint        *string                  `json:"external_endpoint,omitempty"`
	TargetEndpoint          string                   `json:"target_endpoint"`
	ConfigPath              *string                  `json:"config_path,omitempty"`
	CanEnable               bool                     `json:"can_enable"`
	CanDisable              bool                     `json:"can_disable"`
	CanLaunch               bool                     `json:"can_launch"`
	CustomPath              *string                  `json:"custom_path,omitempty"`
	InstallPath             string                   `json:"install_path"`
	Version                 string                   `json:"version"`
	LatestVersion           string                   `json:"latest_version,omitempty"`
	HasUpdate               bool                     `json:"has_update"`
	RolloutPercent          *int                     `json:"rollout_percent,omitempty"`
	VersionUpdateURL        string                   `json:"version_update_url,omitempty"`
	ProxyEndpoint           string                   `json:"proxy_endpoint"`
	LastCheckedAt           int64                    `json:"last_checked_at"`
	LocalGeminiApiKeyActive bool                     `json:"local_gemini_api_key_active,omitempty"`
	LocalGeminiApiKeySource string                   `json:"local_gemini_api_key_source,omitempty"`
}

// HostVersionInfo 宿主组件版本更新检测结果
type HostVersionInfo struct {
	HostKey        string `json:"host_key"`
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version,omitempty"`
	HasUpdate      bool   `json:"has_update"`
	ReleaseURL     string `json:"release_url,omitempty"`
	LastCheckedAt  int64  `json:"last_checked_at"`
	RolloutPercent *int   `json:"rollout_percent,omitempty"`
}

const OfficialCatalogHostAuto = "auto"

// OfficialCatalogHostPriority 定义官方目录与宿主请求参数的默认优先级：App > CLI > VS Code 扩展 > IDE。
var OfficialCatalogHostPriority = []HostType{
	HostTypeApp,
	HostTypeCLI,
	HostTypeExtension,
	HostTypeIDE,
}

// NormalizeCoreHostType 将宿主标识收成 app、ide、cli 或 extension。
// vscode 收成 extension。比较前会去掉首尾空白并忽略大小写。
func NormalizeCoreHostType(raw string) HostType {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case HostTypeApp:
		return HostTypeApp
	case HostTypeIDE:
		return HostTypeIDE
	case HostTypeCLI:
		return HostTypeCLI
	case HostTypeExtension, HostTypeVSCode:
		return HostTypeExtension
	default:
		return ""
	}
}

// NormalizeOfficialCatalogHostType 将宿主类型字符串归一化为四核心宿主之一（vscode 归并到 extension）。
func NormalizeOfficialCatalogHostType(raw string) HostType {
	if host := NormalizeCoreHostType(raw); host != "" {
		return host
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "antigravity app", "antigravity 2.0":
		return HostTypeApp
	case "antigravity cli":
		return HostTypeCLI
	case "vs code", "antigravity for vs code":
		return HostTypeExtension
	case "antigravity ide":
		return HostTypeIDE
	default:
		return ""
	}
}

// NormalizeOfficialCatalogHostPreference 归一化模型配置中的宿主选择值，非法或空值回退 "auto"。
func NormalizeOfficialCatalogHostPreference(raw string) string {
	if host := NormalizeOfficialCatalogHostType(raw); host != "" {
		return host
	}
	return OfficialCatalogHostAuto
}

// ResolveEffectiveOfficialCatalogHost 根据已安装与运行中宿主解析当前应生效的官方宿主：
//  1. 仅安装一个宿主时直接返回该宿主；
//  2. 安装多个宿主且用户手动指定了仍已安装的宿主时使用手动选择；
//  3. 自动模式下优先选择正在运行的宿主，多开或全未运行时按 App > CLI > VS Code 扩展 > IDE 取首项。
func ResolveEffectiveOfficialCatalogHost(preference string, hosts []HostDetailedStatus) HostType {
	installedSet := make(map[HostType]bool, len(OfficialCatalogHostPriority))
	runningSet := make(map[HostType]bool, len(OfficialCatalogHostPriority))
	for _, h := range hosts {
		key := NormalizeOfficialCatalogHostType(h.Type)
		if key == "" {
			continue
		}
		if h.IsInstalled {
			installedSet[key] = true
		}
		if h.IsRunning {
			runningSet[key] = true
		}
	}

	var installed []HostType
	for _, key := range OfficialCatalogHostPriority {
		if installedSet[key] {
			installed = append(installed, key)
		}
	}
	if len(installed) == 0 {
		return HostTypeApp
	}
	if len(installed) == 1 {
		return installed[0]
	}

	pref := NormalizeOfficialCatalogHostPreference(preference)
	if pref != OfficialCatalogHostAuto && installedSet[pref] {
		return pref
	}
	for _, key := range installed {
		if runningSet[key] {
			return key
		}
	}
	return installed[0]
}

// ParseParentSessionID 从约定格式（parent::child）的会话 ID 中提取父会话 ID。
func ParseParentSessionID(sessionID string) string {
	parent, _, found := strings.Cut(strings.TrimSpace(sessionID), "::")
	if !found {
		return ""
	}
	return strings.TrimSpace(parent)
}

// HostEmailKey 归一化宿主登录邮箱表中扩展与 VS Code 共用的键。
func HostEmailKey(hostType HostType) string {
	if hostType == HostTypeExtension {
		return HostTypeVSCode
	}
	return hostType
}
