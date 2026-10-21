package model

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// DefaultGoProxyPort Go 版默认代理端口。
//
// 刻意与 CMP 版（8321 起）错开，便于两版同时运行、各自被 IDE 指向。
const DefaultGoProxyPort = 8345

// EffectiveGoProxyPort 返回 Go 版实际使用的代理端口。
func (c AppConfig) EffectiveGoProxyPort() int {
	if c.GoProxyPort > 0 {
		return c.GoProxyPort
	}
	return DefaultGoProxyPort
}

// AppConfig 对应 config.v2.json 权威规范
type AppConfig struct {
	SchemaVersion                   int                                `json:"schema_version"` // 固定为 2
	ProxyPort                       int                                `json:"proxy_port"`     // CMP 版端口，默认 8321
	GoProxyPort                     int                                `json:"go_proxy_port"`  // Go 版端口，默认 8345（与 CMP 并存）
	OutboundProxy                   OutboundProxyConfig                `json:"outbound_proxy"`
	Providers                       []Provider                         `json:"providers"`
	CanonicalModels                 []CanonicalModel                   `json:"canonical_models"`
	ProviderModelBindings           []ProviderModelBinding             `json:"provider_model_bindings"`
	ModelRouteVariants              []ModelRouteVariant                `json:"model_route_variants"`
	CompressionPolicyAssignments    []ModelCompressionPolicyAssignment `json:"compression_policy_assignments"`
	DisabledOfficialCatalogModelIDs []string                           `json:"disabled_official_catalog_model_ids"`
	CustomHostPaths                 map[string]string                  `json:"custom_host_paths"`
	AccountPoolRelayConfig          AccountPoolRelayConfig             `json:"account_pool_relay_config"`
	DefaultSwitchTarget             string                             `json:"default_switch_target"`
	LastSwitchApplyToIDE            *bool                              `json:"last_switch_apply_to_ide"`
	LastSwitchApplyToAppCLI         *bool                              `json:"last_switch_apply_to_app_cli"`
	Language                        string                             `json:"language"`
	ThemeMode                       string                             `json:"theme_mode"`
	ReduceMotion                    bool                               `json:"reduce_motion"`
	ThemePalette                    string                             `json:"theme_palette"`
	AutoCheckUpdate                 bool                               `json:"auto_check_update"`
	IncludePrerelease               bool                               `json:"include_prerelease"`
	IgnoredVersion                  *string                            `json:"ignored_version"`
	LastCheckUpdateTimestamp        int64                              `json:"last_check_update_timestamp"`
	DeveloperMode                   bool                               `json:"developer_mode"`
	ActivityAutoScroll              bool                               `json:"activity_auto_scroll"`
	CollectNonChatLogs              bool                               `json:"collect_non_chat_logs"`
	ActivityPersistenceEnabled      bool                               `json:"activity_persistence_enabled"`
	ActivityRetentionDays           int                                `json:"activity_retention_days"`
	QuotaAutoRefreshEnabled         bool                               `json:"quota_auto_refresh_enabled"`
	QuotaActiveIntervalSeconds      int                                `json:"quota_active_interval_seconds"`
	QuotaBackgroundIntervalSeconds  int                                `json:"quota_background_interval_seconds"`
	CustomPricingPath               *string                            `json:"custom_pricing_path"`
	AITitleModel                    string                             `json:"ai_title_model"`
	HasCompletedOnboarding          bool                               `json:"has_completed_onboarding"`
	SessionAutoRefreshSeconds       int                                `json:"session_auto_refresh_seconds"`
	WindowState                     WindowState                        `json:"window_state"`
	DesktopNotificationsEnabled     bool                               `json:"desktop_notifications_enabled"`
	SubagentModelPolicy             SubagentModelPolicy                `json:"subagent_model_policy"`
	ModelPresets                    []ModelPreset                      `json:"model_presets,omitempty"`
}

type OutboundProxyMode = string

const (
	OutboundProxyModeAuto   OutboundProxyMode = "auto"
	OutboundProxyModeDirect OutboundProxyMode = "direct"
	OutboundProxyModeSystem OutboundProxyMode = "system"
	OutboundProxyModeManual OutboundProxyMode = "manual"
)

type OutboundProxyProtocol = string

const (
	OutboundProxyProtocolHTTP   OutboundProxyProtocol = "http"
	OutboundProxyProtocolSOCKS5 OutboundProxyProtocol = "socks5"
)

type ProxyAuth struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type OutboundProxyConfig struct {
	Mode             OutboundProxyMode     `json:"mode"`
	Protocol         OutboundProxyProtocol `json:"protocol"`
	Host             string                `json:"host"`
	Port             int                   `json:"port"`
	FallbackToDirect bool                  `json:"fallback_to_direct"`
	Auth             *ProxyAuth            `json:"auth,omitempty"`
}

type OutboundProxyTestResult struct {
	Success          bool   `json:"success"`
	LatencyMs        int64  `json:"latency_ms"`
	StatusCode       int    `json:"status_code,omitempty"`
	Direct           bool   `json:"direct"`
	FellBackToDirect bool   `json:"fell_back_to_direct"`
	EndpointLabel    string `json:"endpoint_label,omitempty"`
	Error            string `json:"error,omitempty"`
}

// NetworkProxyEndpoint 系统/环境代理端点（对齐 CMP NetworkProxyEndpoint）。
type NetworkProxyEndpoint struct {
	Protocol OutboundProxyProtocol `json:"protocol"`
	Host     string                `json:"host"`
	Port     int                   `json:"port"`
}

// OutboundProxyInspection 出站代理路由检查结果（对齐 CMP OutboundProxyInspection）。
type OutboundProxyInspection struct {
	SystemProxies    []NetworkProxyEndpoint `json:"system_proxies"`
	EnvironmentProxy *NetworkProxyEndpoint  `json:"environment_proxy,omitempty"`
	EffectiveProxies []NetworkProxyEndpoint `json:"effective_proxies"`
	DirectEnabled    bool                   `json:"direct_enabled"`
}

type AccountPoolRelayConfig struct {
	Enabled                  bool                     `json:"enabled"`
	Strategy                 AccountSelectionStrategy `json:"strategy"`
	ExcludedAccountIDs       []string                 `json:"excluded_account_ids"`
	CandidateMinPercent      int                      `json:"candidate_min_percent"`
	RateLimitCooldownSeconds int                      `json:"rate_limit_cooldown_seconds"`
}

type WindowState struct {
	Width       int  `json:"width"`
	Height      int  `json:"height"`
	X           *int `json:"x"`
	Y           *int `json:"y"`
	IsMaximized bool `json:"is_maximized"`
}

// WindowStateConfig 兼容别名
type WindowStateConfig = WindowState

type SubagentModelMode = string

const (
	SubagentModelModeOfficialDefault SubagentModelMode = "official_default"
	SubagentModelModeInherit         SubagentModelMode = "inherit"
	SubagentModelModeCustom          SubagentModelMode = "custom"
)

type SubagentModelPolicy struct {
	Mode    SubagentModelMode `json:"mode"`
	ModelID *string           `json:"model_id"`
}

// AppSettings 前端应用偏好设置 DTO
type AppSettings struct {
	Language                   string `json:"language"`
	ThemeMode                  string `json:"theme_mode"`
	ThemePalette               string `json:"theme_palette"`
	ReduceMotion               bool   `json:"reduce_motion"`
	DefaultSwitchTarget        string `json:"default_switch_target"`
	AutoCheckUpdate            bool   `json:"auto_check_update"`
	DeveloperMode              bool   `json:"developer_mode"`
	AITitleModel               string `json:"ai_title_model"`
	ActivityRetentionDays      int    `json:"activity_retention_days"`
	QuotaActiveIntervalSeconds int    `json:"quota_active_interval_seconds"`
}

// GetAppDataDir 获取标准的应用配置存储目录（兼容老版本 CMP 目录并支持环境变量覆盖）
func GetAppDataDir() string {
	if cfgEnv := strings.TrimSpace(os.Getenv("ANTIGRAVITY_STUDIO_CONFIG_PATH")); cfgEnv != "" {
		if fi, err := os.Stat(cfgEnv); err == nil && fi.IsDir() {
			return cfgEnv
		}
		return filepath.Dir(cfgEnv)
	}
	if homeEnv := strings.TrimSpace(os.Getenv("ANTIGRAVITY_STUDIO_HOME")); homeEnv != "" {
		return homeEnv
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Antigravity Studio")
	case "windows":
		appData := os.Getenv("APPDATA")
		if strings.TrimSpace(appData) == "" {
			appData = filepath.Join(home, "AppData", "Roaming")
		}
		return filepath.Join(appData, "Antigravity Studio")
	default:
		configHome := os.Getenv("XDG_CONFIG_HOME")
		if strings.TrimSpace(configHome) == "" {
			configHome = filepath.Join(home, ".config")
		}
		return filepath.Join(configHome, "Antigravity Studio")
	}
}

// GetLegacyActivityDBPath 获取历史 activity_logs.db 的路径
func GetLegacyActivityDBPath() string {
	userHome, err := os.UserHomeDir()
	if err != nil {
		userHome = "."
	}
	appDataEnv := strings.TrimSpace(os.Getenv("ANTIGRAVITY_APP_DATA_DIR"))
	if appDataEnv != "" {
		if home := os.Getenv("HOME"); home != "" && !strings.HasPrefix(appDataEnv, home) && strings.HasSuffix(appDataEnv, filepath.Join(".gemini", "antigravity")) {
			return filepath.Join(userHome, ".gemini", "antigravity", "activity_logs.db")
		}
		return filepath.Join(appDataEnv, "activity_logs.db")
	}
	return filepath.Join(userHome, ".gemini", "antigravity", "activity_logs.db")
}
