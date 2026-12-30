package model

import (
	"fmt"
	"strings"
	"time"
)

// EffectiveGoProxyPort 返回 Go 版实际使用的代理端口。
func (c AppConfig) EffectiveGoProxyPort() int {
	if ValidGoProxyPort(c.GoProxyPort) {
		return c.GoProxyPort
	}
	return DefaultGoProxyPort
}

// IsHostLaunchProxyEnvEnabled 返回从 Studio 启动宿主时是否透传代理环境变量。
// 未显式配置（nil）时默认开启，兼容老版本 config.v2.json 平滑生效。
func (c AppConfig) IsHostLaunchProxyEnvEnabled() bool {
	return c.HostLaunchProxyEnvEnabled == nil || *c.HostLaunchProxyEnvEnabled
}

// IsLocalControlEnabled 返回是否启用本机 AI / CLI 控制面。
// 未显式配置（nil）时默认开启，仅允许本机持有 0600 令牌文件的客户端访问。
func (c AppConfig) IsLocalControlEnabled() bool {
	return c.LocalControlEnabled == nil || *c.LocalControlEnabled
}

// IsAutoDownloadUpdateEnabled 返回发现新版本后是否在后台自动预下载（支持自动安装的平台）。
// 未显式配置（nil）时默认开启，兼容老版本 config.v2.json 平滑生效。
func (c AppConfig) IsAutoDownloadUpdateEnabled() bool {
	return c.AutoDownloadUpdate == nil || *c.AutoDownloadUpdate
}

// IsCommunityQuotaBenchmarkShareEnabled 返回是否匿名贡献已脱敏的套餐额度窗口统计。
// 未显式配置（nil）时默认开启；关闭后立即停止上报并清空待发队列，但仍允许只读拉取社区汇总。
func (c AppConfig) IsCommunityQuotaBenchmarkShareEnabled() bool {
	return c.CommunityQuotaBenchmarkShareEnabled == nil || *c.CommunityQuotaBenchmarkShareEnabled
}

// NormalizeThemeMode 将应用主题模式归一为 "light" / "dark" / "system"；
// 缺省或非法值回退默认深色 "dark"，与配置默认值及前端主题存储保持一致。
func NormalizeThemeMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "light":
		return "light"
	case "system":
		return "system"
	default:
		return "dark"
	}
}

// AppConfig 对应 config.v2.json 权威规范
type AppConfig struct {
	SchemaVersion                   int                                `json:"schema_version"` // 固定为 2
	ConfigRevision                  int64                              `json:"config_revision,omitempty"`
	ProxyPort                       int                                `json:"proxy_port"`    // 兼容保留的旧代理端口字段，默认 8321
	GoProxyPort                     int                                `json:"go_proxy_port"` // 本地代理网关端口，默认 8321
	OutboundProxy                   OutboundProxyConfig                `json:"outbound_proxy"`
	Providers                       []Provider                         `json:"providers"`
	CanonicalModels                 []CanonicalModel                   `json:"canonical_models"`
	ProviderModelBindings           []ProviderModelBinding             `json:"provider_model_bindings"`
	ModelRouteVariants              []ModelRouteVariant                `json:"model_route_variants"`
	CustomRuntimeModelSlots         map[string]CustomRuntimeModelSlot  `json:"custom_runtime_model_slots,omitempty"`
	CompressionPolicyAssignments    []ModelCompressionPolicyAssignment `json:"compression_policy_assignments"`
	DisabledOfficialCatalogModelIDs []string                           `json:"disabled_official_catalog_model_ids"`
	OfficialCatalogHost             string                             `json:"official_catalog_host"`
	OfficialCatalogAccountID        string                             `json:"official_catalog_account_id"` // 空值使用所选宿主当前登录账号
	CustomHostPaths                 map[string]string                  `json:"custom_host_paths"`
	CustomHostLaunchArgs            map[string]string                  `json:"custom_host_launch_args,omitempty"`
	AccountPoolRelayConfig          AccountPoolRelayConfig             `json:"account_pool_relay_config"`
	DefaultSwitchTarget             string                             `json:"default_switch_target"`
	LastSwitchApplyToIDE            *bool                              `json:"last_switch_apply_to_ide"`
	LastSwitchApplyToAppCLI         *bool                              `json:"last_switch_apply_to_app_cli"`
	Language                        string                             `json:"language"`
	ThemeMode                       string                             `json:"theme_mode"`
	ReduceMotion                    bool                               `json:"reduce_motion"`
	ThemePalette                    string                             `json:"theme_palette"`
	ThemeProfile                    ThemeProfileConfig                 `json:"theme_profile,omitempty"`
	AutoCheckUpdate                 bool                               `json:"auto_check_update"`
	AutoDownloadUpdate              *bool                              `json:"auto_download_update,omitempty"`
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
	GraphicsRenderMode              string                             `json:"graphics_render_mode,omitempty"`
	TrayConfig                      TrayTitleConfig                    `json:"tray_config"`
	GlobalShowWindowShortcut        string                             `json:"global_show_window_shortcut,omitempty"`
	GlobalToggleTrayShortcut        string                             `json:"global_toggle_tray_shortcut,omitempty"`
	SubagentModelPolicy             SubagentModelPolicy                `json:"subagent_model_policy"`
	PolicyGuardianModelPolicy       PolicyGuardianModelPolicy          `json:"policy_guardian_model_policy"`
	ComposerHUD                     ComposerHUDConfig                  `json:"composer_hud"`
	HostExperiments                 HostExperimentsConfig              `json:"host_experiments,omitempty"`
	// QuotaBackgroundAutoRefreshEnabled 控制闲置账号定时刷新，旧配置未指定时默认开启。
	QuotaBackgroundAutoRefreshEnabled *bool `json:"quota_background_auto_refresh_enabled,omitempty"`
	// HostLaunchProxyEnvEnabled 控制通过 Studio 启动或重启桌面宿主时，是否将当前可达的无认证 HTTP 出站代理透传到子进程环境变量；nil 视为默认开启。
	HostLaunchProxyEnvEnabled *bool `json:"host_launch_proxy_env_enabled,omitempty"`
	// HostLaunchExcludedInjections 记录各桌面宿主被用户显式移除的自动注入项（按归一化宿主 key 分组，仅接受可移除项 ID）。
	HostLaunchExcludedInjections map[string][]string `json:"host_launch_excluded_injections,omitempty"`
	// LocalControlEnabled 控制是否开启仅供本机访问的 AI / CLI 控制面（nil 默认开启）。
	LocalControlEnabled *bool `json:"local_control_enabled,omitempty"`
	// CommunityQuotaBenchmarkShareEnabled 控制是否匿名贡献已脱敏的套餐额度窗口统计，默认开启（nil -> true）。
	CommunityQuotaBenchmarkShareEnabled *bool                 `json:"community_quota_benchmark_share_enabled,omitempty"`
	ModelPresets                        []ModelPreset         `json:"model_presets,omitempty"`
	ExternalBrowser                     ExternalBrowserConfig `json:"external_browser,omitempty"`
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

// Equal 按值比较出站代理配置（避免 Auth 指针地址变化误判为配置变更）。
func (c OutboundProxyConfig) Equal(other OutboundProxyConfig) bool {
	if c.Mode != other.Mode ||
		c.Protocol != other.Protocol ||
		c.Host != other.Host ||
		c.Port != other.Port ||
		c.FallbackToDirect != other.FallbackToDirect {
		return false
	}
	if (c.Auth == nil) != (other.Auth == nil) {
		return false
	}
	if c.Auth != nil && *c.Auth != *other.Auth {
		return false
	}
	return true
}

type OutboundProxyTestResult struct {
	FailureKind UpstreamHealthKind `json:"-"` // 本机健康监测使用，RPC 只发布原有探测结果。
	Success     bool               `json:"success"`
	LatencyMs   int64              `json:"latency_ms"`
	StatusCode  int                `json:"status_code,omitempty"`
	Direct      bool               `json:"direct"`
	// FellBackToDirect 代理不可用时直连探测可连通。仅用于诊断：运行时不会自动绕过已配置的代理。
	FellBackToDirect bool   `json:"fell_back_to_direct"`
	EndpointLabel    string `json:"endpoint_label,omitempty"`
	// SessionVerified 本次探测携带账号凭据并拿到了 Google 的 2xx 会话响应。
	SessionVerified bool `json:"session_verified"`
	// Warning 链路可用但未完成真实会话验证时的说明（未登录、凭据被拒等）。
	Warning string `json:"warning,omitempty"`
	Error   string `json:"error,omitempty"`
	// RegionCode 与 CountryName 为当前代理出口 IP 经 Google 条款页判定的国家/地区。
	RegionCode  string `json:"region_code,omitempty"`
	CountryName string `json:"country_name,omitempty"`
}

// EgressRegionResult 描述通过 Google 条款页探测到的当前出站代理出口国家/地区。
type EgressRegionResult struct {
	RegionCode  string `json:"region_code"`
	CountryName string `json:"country_name"`
	CheckedAt   int64  `json:"checked_at"`
	Error       string `json:"error,omitempty"`
}

// AntigravityRegions 是官方地理可用性名单及最近一次成功获取时间。
type AntigravityRegions struct {
	Countries []string `json:"countries"`
	CheckedAt int64    `json:"checked_at"`
	Error     string   `json:"error,omitempty"`
}

// NetworkProxyEndpoint 系统/环境代理端点。
type NetworkProxyEndpoint struct {
	Protocol OutboundProxyProtocol `json:"protocol"`
	Host     string                `json:"host"`
	Port     int                   `json:"port"`
}

// OutboundProxyInspection 出站代理路由检查结果。
type OutboundProxyInspection struct {
	SystemProxies    []NetworkProxyEndpoint `json:"system_proxies"`
	EnvironmentProxy *NetworkProxyEndpoint  `json:"environment_proxy,omitempty"`
	EffectiveProxies []NetworkProxyEndpoint `json:"effective_proxies"`
	DirectEnabled    bool                   `json:"direct_enabled"`
}

const (
	DefaultQuotaActiveIntervalSeconds     = 60
	DefaultQuotaBackgroundIntervalSeconds = 1800
	DefaultCandidateMinPercent            = 5
	DefaultRateLimitCooldownSeconds       = 60
)

type AccountPoolRelayConfig struct {
	Enabled                  bool                     `json:"enabled"`
	Strategy                 AccountSelectionStrategy `json:"strategy"`
	ExcludedAccountIDs       []string                 `json:"excluded_account_ids"`
	CandidateMinPercent      int                      `json:"candidate_min_percent"`
	FiveHourMinPercent       int                      `json:"five_hour_min_percent,omitempty"`
	WeeklyMinPercent         int                      `json:"weekly_min_percent,omitempty"`
	RateLimitCooldownSeconds int                      `json:"rate_limit_cooldown_seconds"`
}

// DefaultAccountPoolRelayConfig 用于新配置；读取旧配置时保留显式关闭的调度开关。
func DefaultAccountPoolRelayConfig() AccountPoolRelayConfig {
	return AccountPoolRelayConfig{
		Enabled:                  true,
		Strategy:                 StrategyFailoverRelay,
		ExcludedAccountIDs:       []string{},
		CandidateMinPercent:      DefaultCandidateMinPercent,
		RateLimitCooldownSeconds: DefaultRateLimitCooldownSeconds,
	}
}

// EffectiveCandidateMinPercent 只回填旧配置缺失的下限，超过 100 的输入仍由配置校验拒绝。
func EffectiveCandidateMinPercent(percent int) int {
	if percent < 1 {
		return DefaultCandidateMinPercent
	}
	return percent
}

// QuotaThresholds 在读取配置时解析一次，两项都是百分数。
type QuotaThresholds struct {
	FiveHour int
	Weekly   int
}

func (t QuotaThresholds) ForWindow(window QuotaWindow) int {
	if window == QuotaWindowWeekly {
		return t.Weekly
	}
	return t.FiveHour
}

func (cfg AccountPoolRelayConfig) QuotaThresholds() QuotaThresholds {
	base := EffectiveCandidateMinPercent(cfg.CandidateMinPercent)
	t := QuotaThresholds{FiveHour: base, Weekly: base}
	if cfg.FiveHourMinPercent > 0 {
		t.FiveHour = cfg.FiveHourMinPercent
	}
	if cfg.WeeklyMinPercent > 0 {
		t.Weekly = cfg.WeeklyMinPercent
	}
	return t
}

// SetQuotaThresholds 两个窗口使用相同门槛时，仍写旧版统一阈值。
func (cfg *AccountPoolRelayConfig) SetQuotaThresholds(fiveHour, weekly int) {
	if fiveHour == weekly {
		cfg.CandidateMinPercent = fiveHour
		fiveHour, weekly = 0, 0
	}
	cfg.FiveHourMinPercent, cfg.WeeklyMinPercent = fiveHour, weekly
}

// NormalizeAccountPoolRelayConfig 将旧配置的缺省值归一化为运行时规范值。
func NormalizeAccountPoolRelayConfig(cfg AccountPoolRelayConfig) (AccountPoolRelayConfig, error) {
	cfg.Strategy = AccountSelectionStrategy(strings.ToUpper(strings.TrimSpace(string(cfg.Strategy))))
	if cfg.Strategy == "" {
		cfg.Strategy = StrategyFailoverRelay
	}

	switch cfg.Strategy {
	case StrategyFailoverRelay, StrategyResetFirst, StrategyStickySession, StrategyRoundRobin:
	default:
		return cfg, fmt.Errorf("unsupported account pool strategy: %q", cfg.Strategy)
	}
	cfg.CandidateMinPercent = EffectiveCandidateMinPercent(cfg.CandidateMinPercent)
	if cfg.CandidateMinPercent > 100 {
		return cfg, fmt.Errorf("candidate quota threshold must not exceed 100%%")
	}
	if cfg.FiveHourMinPercent < 0 || cfg.FiveHourMinPercent > 100 || cfg.WeeklyMinPercent < 0 || cfg.WeeklyMinPercent > 100 {
		return cfg, fmt.Errorf("window quota thresholds must be 1–100%% or 0 to inherit")
	}
	if cfg.RateLimitCooldownSeconds <= 0 {
		cfg.RateLimitCooldownSeconds = DefaultRateLimitCooldownSeconds
	}
	if int64(cfg.RateLimitCooldownSeconds) > int64((1<<63-1)/time.Second) {
		return cfg, fmt.Errorf("rate limit cooldown exceeds the supported duration")
	}
	return NormalizeRelayConfigWithAccounts(cfg, nil), nil
}

// NormalizeRelayConfigWithAccounts 将排除账号标识（兼容旧邮箱）归一化。
func NormalizeRelayConfigWithAccounts(cfg AccountPoolRelayConfig, accounts []AccountInfo) AccountPoolRelayConfig {
	cfg.ExcludedAccountIDs = NormalizeRelayAccountIDs(cfg.ExcludedAccountIDs, accounts)
	return cfg
}

// NormalizeRelayExcludedAccountIDs 兼容旧邮箱标识，但保留未知项，防止账号暂时缺席时丢失排除设置。
func NormalizeRelayExcludedAccountIDs(ids []string, accounts []AccountInfo) []string {
	return NormalizeRelayAccountIDs(ids, accounts)
}

// NormalizeRelayAccountIDs 将账号 ID 列表（兼容邮箱）去重并归一化，保留未知项防止账号暂时缺席时丢失配置。
func NormalizeRelayAccountIDs(ids []string, accounts []AccountInfo) []string {
	// 空列表仍序列化为 []，无需为每次选号构建全量邮箱索引。
	if len(ids) == 0 {
		return []string{}
	}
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

type WindowState struct {
	Width       int  `json:"width"`
	Height      int  `json:"height"`
	X           *int `json:"x"`
	Y           *int `json:"y"`
	IsMaximized bool `json:"is_maximized"`
}

type SubagentModelMode = string

const (
	SubagentModelModeOfficialDefault SubagentModelMode = "official_default"
	SubagentModelModeInherit         SubagentModelMode = "inherit"
	SubagentModelModeCustom          SubagentModelMode = "custom"
)

type SubagentRoleRule struct {
	ID      string            `json:"id"`
	Match   string            `json:"match"`
	Label   string            `json:"label,omitempty"`
	Mode    SubagentModelMode `json:"mode"`
	ModelID *string           `json:"model_id,omitempty"`
	Enabled bool              `json:"enabled"`
}

type SubagentModelPolicy struct {
	Mode      SubagentModelMode  `json:"mode"`
	ModelID   *string            `json:"model_id"`
	RoleRules []SubagentRoleRule `json:"role_rules,omitempty"`
}

// PolicyGuardianModelPolicy 控制工具调用安全审查（PolicyGuardian）的模型路由策略。
// 独立于子代理策略，默认 official_default 保留宿主原生审查模型；
// 支持 inherit（跟随主会话模型）与 custom（指定模型），BYOK 失败时自动回退官方模型。
type PolicyGuardianModelPolicy struct {
	Mode    SubagentModelMode `json:"mode"`
	ModelID *string           `json:"model_id"`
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

const (
	GraphicsRenderModeAuto      = "auto"
	GraphicsRenderModeNoPartial = "no_partial"
	GraphicsRenderModeSoftware  = "software"
)

// NormalizeGraphicsRenderMode 规范化图形渲染模式；空值与 auto 均视为默认硬件加速。
func NormalizeGraphicsRenderMode(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", GraphicsRenderModeAuto:
		return GraphicsRenderModeAuto, true
	case GraphicsRenderModeNoPartial:
		return GraphicsRenderModeNoPartial, true
	case GraphicsRenderModeSoftware:
		return GraphicsRenderModeSoftware, true
	default:
		return GraphicsRenderModeAuto, false
	}
}

// EffectiveGraphicsRenderModeForOS 返回指定系统上实际可生效的图形渲染模式。
// 关闭局部刷新（MYGO_PARTIAL=0）仅在 Windows D3D11 上支持启动前动态生效，其他平台回退为自动。
func EffectiveGraphicsRenderModeForOS(raw, goos string) string {
	mode, _ := NormalizeGraphicsRenderMode(raw)
	if mode == GraphicsRenderModeNoPartial && goos != "windows" {
		return GraphicsRenderModeAuto
	}
	return mode
}

// EffectiveGraphicsRenderMode 返回规范化后的图形渲染模式配置值。
func (c AppConfig) EffectiveGraphicsRenderMode() string {
	mode, _ := NormalizeGraphicsRenderMode(c.GraphicsRenderMode)
	return mode
}
