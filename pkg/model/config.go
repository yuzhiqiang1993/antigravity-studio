package model

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// DefaultGoProxyPort Go 版默认代理端口，与 CMP 版保持一致，便于版本替换。
const DefaultGoProxyPort = 8321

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
	ConfigRevision                  int64                              `json:"config_revision,omitempty"`
	ProxyPort                       int                                `json:"proxy_port"`    // CMP 版端口，默认 8321
	GoProxyPort                     int                                `json:"go_proxy_port"` // Go 版端口，默认 8321
	OutboundProxy                   OutboundProxyConfig                `json:"outbound_proxy"`
	Providers                       []Provider                         `json:"providers"`
	CanonicalModels                 []CanonicalModel                   `json:"canonical_models"`
	ProviderModelBindings           []ProviderModelBinding             `json:"provider_model_bindings"`
	ModelRouteVariants              []ModelRouteVariant                `json:"model_route_variants"`
	CompressionPolicyAssignments    []ModelCompressionPolicyAssignment `json:"compression_policy_assignments"`
	DisabledOfficialCatalogModelIDs []string                           `json:"disabled_official_catalog_model_ids"`
	OfficialCatalogHost             string                             `json:"official_catalog_host"`
	OfficialCatalogAccountID        string                             `json:"official_catalog_account_id"` // 空值使用所选宿主当前登录账号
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
	PricingOverrides                map[string]ModelPricingOverride    `json:"pricing_overrides,omitempty"`
	AITitleModel                    string                             `json:"ai_title_model"`
	HasCompletedOnboarding          bool                               `json:"has_completed_onboarding"`
	SessionAutoRefreshSeconds       int                                `json:"session_auto_refresh_seconds"`
	WindowState                     WindowState                        `json:"window_state"`
	DesktopNotificationsEnabled     bool                               `json:"desktop_notifications_enabled"`
	LightweightMode                 bool                               `json:"lightweight_mode"`
	TrayConfig                      TrayTitleConfig                    `json:"tray_config"`
	SubagentModelPolicy             SubagentModelPolicy                `json:"subagent_model_policy"`
	ComposerHUD                     ComposerHUDConfig                  `json:"composer_hud"`
	ModelPresets                    []ModelPreset                      `json:"model_presets,omitempty"`
}

// ModelPricingOverride 单模型用户自定义计价覆盖规则。
// Mode 支持：
//   - "alias": 复用费率目录中已有的参考键（AliasKey）
//   - "custom": 使用自定义美元 / 百万 Token 单价
//   - "free": 显式标记为免费（全维度 $0 且计为完整计价）
type ModelPricingOverride struct {
	Mode       string   `json:"mode"`
	AliasKey   string   `json:"alias_key,omitempty"`
	Input      *float64 `json:"input,omitempty"`
	Output     *float64 `json:"output,omitempty"`
	CacheRead  *float64 `json:"cache_read,omitempty"`
	CacheWrite *float64 `json:"cache_write,omitempty"`
	Reasoning  *float64 `json:"reasoning,omitempty"`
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
	Success    bool  `json:"success"`
	LatencyMs  int64 `json:"latency_ms"`
	StatusCode int   `json:"status_code,omitempty"`
	Direct     bool  `json:"direct"`
	// FellBackToDirect 代理不可用时直连探测可连通。仅用于诊断：运行时不会自动绕过已配置的代理。
	FellBackToDirect bool   `json:"fell_back_to_direct"`
	EndpointLabel    string `json:"endpoint_label,omitempty"`
	// SessionVerified 本次探测携带账号凭据并拿到了 Google 的 2xx 会话响应。
	SessionVerified bool `json:"session_verified"`
	// Warning 链路可用但未完成真实会话验证时的说明（未登录、凭据被拒等）。
	Warning string `json:"warning,omitempty"`
	Error   string `json:"error,omitempty"`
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
	ModelDispatchEnabled     bool                     `json:"model_dispatch_enabled"`
	Strategy                 AccountSelectionStrategy `json:"strategy"`
	ExcludedAccountIDs       []string                 `json:"excluded_account_ids"`
	CandidateMinPercent      int                      `json:"candidate_min_percent"`
	RateLimitCooldownSeconds int                      `json:"rate_limit_cooldown_seconds"`
	// ModelDispatchFallbackStrategy 保留仅用于读取旧版 strategy="MODEL_DISPATCH" 配置时的迁移，归一化后会清空。
	ModelDispatchFallbackStrategy AccountSelectionStrategy `json:"model_dispatch_fallback_strategy,omitempty"`
	// ModelPriorityFallback 控制「模型优先账号」生效时，优先账号额度不足或 429 冷却是否借用其他账号兜底（nil 默认开启）。
	ModelPriorityFallback *bool `json:"model_priority_fallback,omitempty"`
	// ModelPreferredAccounts 按逻辑模型系列（如 claude-opus-4-6）配置优先使用的账号 ID 列表。
	ModelPreferredAccounts map[string][]string `json:"model_preferred_accounts,omitempty"`
}

// IsModelDispatchActive 返回当前是否同时开启账号池调度总开关与「模型优先账号」独立开关。
func (c AccountPoolRelayConfig) IsModelDispatchActive() bool {
	return c.Enabled && c.ModelDispatchEnabled
}

// AllowModelPriorityFallback 返回优先账号不可用（额度不足或 429 冷却）时是否借用其他账号兜底（默认开启）。
func (c AccountPoolRelayConfig) AllowModelPriorityFallback() bool {
	return c.ModelPriorityFallback == nil || *c.ModelPriorityFallback
}

// EffectiveModelDispatchFallbackStrategy 返回「模型优先账号」关联的 4 选 1 调度策略（历史字段仅在迁移过渡期兜底）。
func (c AccountPoolRelayConfig) EffectiveModelDispatchFallbackStrategy() AccountSelectionStrategy {
	switch AccountSelectionStrategy(strings.ToUpper(strings.TrimSpace(string(c.Strategy)))) {
	case StrategyFailoverRelay, StrategyResetFirst, StrategyStickySession, StrategyRoundRobin:
		return AccountSelectionStrategy(strings.ToUpper(strings.TrimSpace(string(c.Strategy))))
	}
	switch AccountSelectionStrategy(strings.ToUpper(strings.TrimSpace(string(c.ModelDispatchFallbackStrategy)))) {
	case StrategyFailoverRelay, StrategyResetFirst, StrategyStickySession, StrategyRoundRobin:
		return AccountSelectionStrategy(strings.ToUpper(strings.TrimSpace(string(c.ModelDispatchFallbackStrategy))))
	default:
		return StrategyFailoverRelay
	}
}

// PreferredAccountsForModel 返回指定逻辑模型系列配置的优先账号 ID 列表（兼容未规范化的 key 写法）。
func (c AccountPoolRelayConfig) PreferredAccountsForModel(seriesKey string) []string {
	target := ModelSeriesKey(seriesKey)
	if target == "" || len(c.ModelPreferredAccounts) == 0 {
		return nil
	}
	if direct := c.ModelPreferredAccounts[target]; len(direct) > 0 {
		return direct
	}
	for rawKey, ids := range c.ModelPreferredAccounts {
		if ModelSeriesKey(rawKey) == target && len(ids) > 0 {
			return ids
		}
	}
	return nil
}

// HasModelDispatchRules 判断当前是否至少为一个模型配置了非空的优先账号规则。
func (c AccountPoolRelayConfig) HasModelDispatchRules() bool {
	for rawKey, accountIDs := range c.ModelPreferredAccounts {
		if ModelSeriesKey(rawKey) == "" {
			continue
		}
		for _, id := range accountIDs {
			if strings.TrimSpace(id) != "" {
				return true
			}
		}
	}
	return false
}

// NormalizeAccountPoolRelayConfig 将旧配置的缺省值与历史 MODEL_DISPATCH 策略迁移并转换为运行时规范值。
func NormalizeAccountPoolRelayConfig(cfg AccountPoolRelayConfig) (AccountPoolRelayConfig, error) {
	cfg.Strategy = AccountSelectionStrategy(strings.ToUpper(strings.TrimSpace(string(cfg.Strategy))))
	fallback := AccountSelectionStrategy(strings.ToUpper(strings.TrimSpace(string(cfg.ModelDispatchFallbackStrategy))))
	if fallback != "" {
		switch fallback {
		case StrategyFailoverRelay, StrategyResetFirst, StrategyStickySession, StrategyRoundRobin:
		default:
			return cfg, fmt.Errorf("unsupported model dispatch fallback strategy: %q", cfg.ModelDispatchFallbackStrategy)
		}
	}
	if cfg.Strategy == StrategyModelDispatch {
		cfg.ModelDispatchEnabled = cfg.HasModelDispatchRules()
		if fallback != "" {
			cfg.Strategy = fallback
		} else {
			cfg.Strategy = StrategyFailoverRelay
		}
	} else if cfg.Strategy == "" {
		cfg.Strategy = StrategyFailoverRelay
	}
	cfg.ModelDispatchFallbackStrategy = ""

	switch cfg.Strategy {
	case StrategyFailoverRelay, StrategyResetFirst, StrategyStickySession, StrategyRoundRobin:
	default:
		return cfg, fmt.Errorf("unsupported account pool strategy: %q", cfg.Strategy)
	}
	if cfg.CandidateMinPercent < 1 {
		cfg.CandidateMinPercent = 5
	}
	if cfg.CandidateMinPercent > 100 {
		return cfg, fmt.Errorf("candidate quota threshold must not exceed 100%%")
	}
	if cfg.RateLimitCooldownSeconds <= 0 {
		cfg.RateLimitCooldownSeconds = 60
	}
	if int64(cfg.RateLimitCooldownSeconds) > int64((1<<63-1)/time.Second) {
		return cfg, fmt.Errorf("rate limit cooldown exceeds the supported duration")
	}
	return NormalizeRelayConfigWithAccounts(cfg, nil), nil
}

// NormalizeRelayConfigWithAccounts 将账号标识（兼容旧邮箱）及按模型优先账号配置归一化。
func NormalizeRelayConfigWithAccounts(cfg AccountPoolRelayConfig, accounts []AccountInfo) AccountPoolRelayConfig {
	cfg.ExcludedAccountIDs = NormalizeRelayAccountIDs(cfg.ExcludedAccountIDs, accounts)
	cfg.ModelPreferredAccounts = normalizeModelPreferredAccounts(cfg.ModelPreferredAccounts, accounts)
	if cfg.ModelPriorityFallback != nil {
		v := *cfg.ModelPriorityFallback
		cfg.ModelPriorityFallback = &v
	}
	return cfg
}

// NormalizeRelayExcludedAccountIDs 兼容旧邮箱标识，但保留未知项，防止账号暂时缺席时丢失排除设置。
func NormalizeRelayExcludedAccountIDs(ids []string, accounts []AccountInfo) []string {
	return NormalizeRelayAccountIDs(ids, accounts)
}

// NormalizeRelayAccountIDs 将账号 ID 列表（兼容邮箱）去重并归一化，保留未知项防止账号暂时缺席时丢失配置。
func NormalizeRelayAccountIDs(ids []string, accounts []AccountInfo) []string {
	byEmail, knownIDs := buildAccountIdentityLookup(accounts)
	result := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, value := range ids {
		id := resolveRelayAccountID(value, byEmail, knownIDs)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		result = append(result, id)
	}
	return result
}

func buildAccountIdentityLookup(accounts []AccountInfo) (byEmail map[string]string, knownIDs map[string]bool) {
	byEmail = make(map[string]string, len(accounts))
	knownIDs = make(map[string]bool, len(accounts))
	for _, account := range accounts {
		knownIDs[account.ID] = true
		if email := strings.ToLower(strings.TrimSpace(account.Profile.Email)); email != "" {
			byEmail[email] = account.ID
		}
	}
	return byEmail, knownIDs
}

func resolveRelayAccountID(raw string, byEmail map[string]string, knownIDs map[string]bool) string {
	id := strings.TrimSpace(raw)
	if id == "" {
		return ""
	}
	if !knownIDs[id] {
		if accountID, ok := byEmail[strings.ToLower(id)]; ok {
			return accountID
		}
	}
	return id
}

func normalizeModelPreferredAccounts(src map[string][]string, accounts []AccountInfo) map[string][]string {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string][]string, len(src))
	keys := make([]string, 0, len(src))
	for k := range src {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, rawKey := range keys {
		seriesKey := ModelSeriesKey(rawKey)
		if seriesKey == "" {
			continue
		}
		merged := append([]string(nil), out[seriesKey]...)
		merged = append(merged, src[rawKey]...)
		cleaned := NormalizeRelayAccountIDs(merged, accounts)
		if len(cleaned) > 0 {
			out[seriesKey] = cleaned
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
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

// TrayTitleStyle 控制状态栏指标文字的排布风格
type TrayTitleStyle = string

const (
	// TrayTitleStyleCompact 极简紧凑风格 (例如: 1 · 1.25s · 45.2t/s · gemini-3.8-flash-high)
	TrayTitleStyleCompact TrayTitleStyle = "compact"
	// TrayTitleStyleLabeled 微标签紧凑风格 (例如: SES 1 · LAT 1.25s · TPS 45 · gemini-3.8-flash-high)
	TrayTitleStyleLabeled TrayTitleStyle = "labeled"
)

// TrayTitleConfig 控制 macOS 状态栏托盘标题与指标的显示策略
type TrayTitleConfig struct {
	ShowOnlyIcon       bool           `json:"show_only_icon"`       // 仅显示图标（关闭所有文字标题）
	ShowActiveSessions bool           `json:"show_active_sessions"` // 显示活跃会话数（默认 true）
	ShowAvgDuration    bool           `json:"show_avg_duration"`    // 显示今日平均耗时（如 1.25s）
	ShowTPS            bool           `json:"show_tps"`             // 显示今日平均 TPS（如 45.2t/s）
	ShowLatestModel    bool           `json:"show_latest_model"`    // 显示最新调用的模型名称（如 gemini-3.8-flash-high）
	Style              TrayTitleStyle `json:"style"`                // 排布风格：compact 或 labeled
}

// NormalizeTrayTitleConfig 规范化托盘配置并确保安全默认值
func NormalizeTrayTitleConfig(c TrayTitleConfig) TrayTitleConfig {
	if c.Style != TrayTitleStyleLabeled {
		c.Style = TrayTitleStyleCompact
	}
	// 当完全是初始零值时，默认开启活跃会话显示
	if !c.ShowOnlyIcon && !c.ShowActiveSessions && !c.ShowAvgDuration && !c.ShowTPS && !c.ShowLatestModel {
		c.ShowActiveSessions = true
	}
	return c
}
