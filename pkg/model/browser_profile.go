package model

import (
	"fmt"
	"net/url"
	"strings"
)

// DefaultBrowserLaunchURL 是主动拉起浏览器且用户未自定义启动网址时的默认首页。
const DefaultBrowserLaunchURL = "https://www.google.com/"

const MaxBrowserLaunchURLs = 8

// BrowserEngine 标识浏览器的内核家族，用于决定 Profile 扫描与启动参数规则。
type BrowserEngine = string

const (
	BrowserEngineChromium BrowserEngine = "chromium"
	BrowserEngineGecko    BrowserEngine = "gecko"
	BrowserEngineGeneric  BrowserEngine = "generic"
)

// BrowserProxyMode 控制 Studio 托管独立 Profile 启动时的代理透传策略（仅 Chromium 无认证代理生效）。
type BrowserProxyMode = string

const (
	BrowserProxyModeSystem  BrowserProxyMode = "system"
	BrowserProxyModeAccount BrowserProxyMode = "account"
	BrowserProxyModeGlobal  BrowserProxyMode = "global"
	BrowserProxyModeCustom  BrowserProxyMode = "custom"
)

// BrowserTimezoneMode 控制托管 Chromium Profile 的时区对齐策略。
type BrowserTimezoneMode = string

const (
	BrowserTimezoneModeAuto   BrowserTimezoneMode = "auto"
	BrowserTimezoneModeSystem BrowserTimezoneMode = "system"
	BrowserTimezoneModeCustom BrowserTimezoneMode = "custom"
)

// BrowserFingerprintMode 控制托管 Chromium Profile 的确定性指纹与 CDP 时区隔离策略。
type BrowserFingerprintMode = string

const (
	BrowserFingerprintModeIsolated BrowserFingerprintMode = "isolated"
	BrowserFingerprintModeOff      BrowserFingerprintMode = "off"
)

// BrowserFingerprintView 描述当前托管 Chromium 环境生效的完整模拟硬件参数（供前端与 AI 控制面直接读取核验）。
type BrowserFingerprintView struct {
	FingerprintID       string `json:"fingerprint_id"`
	HardwareConcurrency int    `json:"hardware_concurrency"`
	DeviceMemory        int    `json:"device_memory"`
	WebGLVendor         string `json:"webgl_vendor"`
	WebGLRenderer       string `json:"webgl_renderer"`
	WebGLShortName      string `json:"webgl_short_name"`
	WindowWidth         int    `json:"window_width"`
	WindowHeight        int    `json:"window_height"`
	IsCustomized        bool   `json:"is_customized,omitempty"`
}

// BrowserFingerprintOverride 允许对确定性派生的模拟硬件参数做按字段覆写（零值表示继续使用自动派生值）。
type BrowserFingerprintOverride struct {
	HardwareConcurrency int    `json:"hardware_concurrency,omitempty"`
	DeviceMemory        int    `json:"device_memory,omitempty"`
	WebGLVendor         string `json:"webgl_vendor,omitempty"`
	WebGLRenderer       string `json:"webgl_renderer,omitempty"`
	WindowWidth         int    `json:"window_width,omitempty"`
	WindowHeight        int    `json:"window_height,omitempty"`
}

// BrowserProxyStatus 描述托管 Profile 解析后的有效代理健康状态。
type BrowserProxyStatus = string

const (
	BrowserProxyStatusOK               BrowserProxyStatus = "ok"
	BrowserProxyStatusSystem           BrowserProxyStatus = "system"
	BrowserProxyStatusMissing          BrowserProxyStatus = "missing"
	BrowserProxyStatusAuthUnsupported  BrowserProxyStatus = "auth_unsupported"
	BrowserProxyStatusGeckoUnsupported BrowserProxyStatus = "gecko_unsupported"
)

// LocalProxyHint 描述本机只读发现的无账密代理候选（供前端快捷填入与外部 AI 自动配置使用，绝不含凭据）。
type LocalProxyHint struct {
	Label     string                `json:"label"`
	Source    string                `json:"source"` // clash_listener | account_proxy | global_proxy | env_proxy | local_port
	Protocol  OutboundProxyProtocol `json:"protocol"`
	Host      string                `json:"host"`
	Port      int                   `json:"port"`
	Region    string                `json:"region,omitempty"`
	Timezone  string                `json:"timezone,omitempty"`
	Reachable bool                  `json:"reachable"`
}

// BrowserCustomProxy 描述托管浏览器环境的无认证专属代理（命令行不承载账密）。
type BrowserCustomProxy struct {
	Protocol OutboundProxyProtocol `json:"protocol"`
	Host     string                `json:"host"`
	Port     int                   `json:"port"`
}

// BrowserTargetMode 标识外链打开方式的目标类型。
type BrowserTargetMode = string

const (
	BrowserTargetSystemDefault  BrowserTargetMode = "system_default"
	BrowserTargetManagedProfile BrowserTargetMode = "managed_profile"
	BrowserTargetSystemProfile  BrowserTargetMode = "system_profile"
	BrowserTargetCustomBrowser  BrowserTargetMode = "custom_browser"
)

// BrowserLaunchTarget 描述一处外链打开目标（全局默认、账号绑定或单次临时选择均共用此结构）。
type BrowserLaunchTarget struct {
	Mode              BrowserTargetMode `json:"mode"`
	ProfileID         string            `json:"profile_id,omitempty"`
	BrowserID         string            `json:"browser_id,omitempty"`
	ProfileDirectory  string            `json:"profile_directory,omitempty"`
	NeedsConfirmation bool              `json:"needs_confirmation,omitempty"` // 跨设备恢复的本机 Profile 须重新确认
}

// CustomBrowserEntry 描述用户手动添加的本机浏览器可执行路径。
type CustomBrowserEntry struct {
	ID             string        `json:"id"`
	Name           string        `json:"name"`
	Engine         BrowserEngine `json:"engine"`
	ExecutablePath string        `json:"executable_path"`
	ExtraArgs      string        `json:"extra_args,omitempty"`
}

// ManagedBrowserProfile 描述由 Studio 创建并托管的独立隔离浏览器 Profile 元数据。
// 创建时锁定 BrowserID，避免不同 Chromium 浏览器混用同一目录导致加密 Cookie 失效。
type ManagedBrowserProfile struct {
	ID                  string                      `json:"id"`
	SyncID              string                      `json:"sync_id,omitempty"`         // 跨设备关联标识，不参与目录解析
	SyncBrowserID       string                      `json:"sync_browser_id,omitempty"` // 来源自定义浏览器 ID，仅用于同步
	SyncBrowserEngine   BrowserEngine               `json:"sync_browser_engine,omitempty"`
	Name                string                      `json:"name"`
	BrowserID           string                      `json:"browser_id"`
	ProxyMode           BrowserProxyMode            `json:"proxy_mode"`
	CustomProxy         *BrowserCustomProxy         `json:"custom_proxy,omitempty"`
	TimezoneMode        BrowserTimezoneMode         `json:"timezone_mode,omitempty"`
	Timezone            string                      `json:"timezone,omitempty"`
	Language            string                      `json:"language,omitempty"`
	FingerprintMode     BrowserFingerprintMode      `json:"fingerprint_mode,omitempty"`
	FingerprintSeed     string                      `json:"fingerprint_seed,omitempty"`
	FingerprintOverride *BrowserFingerprintOverride `json:"fingerprint_override,omitempty"`
	ExtraArgs           string                      `json:"extra_args,omitempty"`
	DirectoryPath       string                      `json:"directory_path,omitempty"`
	Note                string                      `json:"note,omitempty"`
	CreatedAt           int64                       `json:"created_at"`
	UpdatedAt           int64                       `json:"updated_at"`
}

// ExternalBrowserConfig 持久化于本机。备份只按账号提取勾选的浏览器配置，路径和启动参数始终留在本机。
type ExternalBrowserConfig struct {
	ProfilesRootDir string                         `json:"profiles_root_dir,omitempty"`
	LaunchURLs      []string                       `json:"launch_urls,omitempty"`
	DefaultTarget   *BrowserLaunchTarget           `json:"default_target,omitempty"`
	CustomBrowsers  []CustomBrowserEntry           `json:"custom_browsers,omitempty"`
	ManagedProfiles []ManagedBrowserProfile        `json:"managed_profiles,omitempty"`
	AccountBindings map[string]BrowserLaunchTarget `json:"account_bindings,omitempty"`
}

// DetectedBrowser 表示当前机器上检测到的浏览器或用户手动登记的浏览器。
type DetectedBrowser struct {
	ID               string        `json:"id"`
	Name             string        `json:"name"`
	Engine           BrowserEngine `json:"engine"`
	ExecutablePath   string        `json:"executable_path"`
	ExtraArgs        string        `json:"extra_args,omitempty"`
	SupportsProfiles bool          `json:"supports_profiles"`
	IsCustom         bool          `json:"is_custom"`
	Available        bool          `json:"available"`
	IsRunning        bool          `json:"is_running,omitempty"`
	ProfileCount     int           `json:"profile_count"`
}

// SystemBrowserProfile 表示自动扫描到的本机既有浏览器 Profile（只读引用，禁止物理删除）。
type SystemBrowserProfile struct {
	BrowserID        string        `json:"browser_id"`
	BrowserName      string        `json:"browser_name"`
	Engine           BrowserEngine `json:"engine"`
	ProfileDirectory string        `json:"profile_directory"`
	DisplayName      string        `json:"display_name"`
	DetectedEmail    string        `json:"detected_email,omitempty"`
	IsDefault        bool          `json:"is_default,omitempty"`
	IsRunning        bool          `json:"is_running,omitempty"`
}

// ManagedBrowserProfileView 面向前端展示的托管 Profile 视图（附带实时运行态、生效代理与绑定账号）。
type ManagedBrowserProfileView struct {
	ID                   string                      `json:"id"`
	Name                 string                      `json:"name"`
	BrowserID            string                      `json:"browser_id"`
	BrowserName          string                      `json:"browser_name"`
	BrowserEngine        BrowserEngine               `json:"browser_engine"`
	BrowserAvailable     bool                        `json:"browser_available"`
	NeedsBrowser         bool                        `json:"needs_browser,omitempty"` // 恢复的空环境等待关联本机浏览器
	ProxyMode            BrowserProxyMode            `json:"proxy_mode"`
	CustomProxy          *BrowserCustomProxy         `json:"custom_proxy,omitempty"`
	TimezoneMode         BrowserTimezoneMode         `json:"timezone_mode"`
	Timezone             string                      `json:"timezone,omitempty"`
	Language             string                      `json:"language,omitempty"`
	FingerprintMode      BrowserFingerprintMode      `json:"fingerprint_mode"`
	FingerprintSeed      string                      `json:"fingerprint_seed,omitempty"`
	FingerprintOverride  *BrowserFingerprintOverride `json:"fingerprint_override,omitempty"`
	EffectiveFingerprint *BrowserFingerprintView     `json:"effective_fingerprint,omitempty"`
	FingerprintID        string                      `json:"fingerprint_id,omitempty"`
	FingerprintSummary   string                      `json:"fingerprint_summary,omitempty"`
	ExtraArgs            string                      `json:"extra_args,omitempty"`
	EffectiveProxy       string                      `json:"effective_proxy,omitempty"`
	EffectiveProxyStatus BrowserProxyStatus          `json:"effective_proxy_status"`
	EffectiveProxyNote   string                      `json:"effective_proxy_note,omitempty"`
	EffectiveTimezone    string                      `json:"effective_timezone,omitempty"`
	Note                 string                      `json:"note,omitempty"`
	DirectoryPath        string                      `json:"directory_path"`
	FolderName           string                      `json:"folder_name,omitempty"`
	IsExternalDir        bool                        `json:"is_external_dir,omitempty"`
	DetectedEmail        string                      `json:"detected_email,omitempty"`
	DiskBytes            int64                       `json:"disk_bytes"`
	IsRunning            bool                        `json:"is_running"`
	BoundAccountIDs      []string                    `json:"bound_account_ids"`
	CreatedAt            int64                       `json:"created_at"`
	UpdatedAt            int64                       `json:"updated_at"`
}

// BrowserEnvironmentSnapshot 返回给前端与本地控制面的浏览器与 Profile 完整快照。
type BrowserEnvironmentSnapshot struct {
	Browsers               []DetectedBrowser              `json:"browsers"`
	SystemProfiles         []SystemBrowserProfile         `json:"system_profiles"`
	ManagedProfiles        []ManagedBrowserProfileView    `json:"managed_profiles"`
	DefaultTarget          BrowserLaunchTarget            `json:"default_target"`
	DefaultTargetRunning   bool                           `json:"default_target_running,omitempty"`
	RunningInstanceCount   int                            `json:"running_instance_count,omitempty"`
	AccountBindings        map[string]BrowserLaunchTarget `json:"account_bindings"`
	ProfilesRootDir        string                         `json:"profiles_root_dir"`
	DefaultProfilesRootDir string                         `json:"default_profiles_root_dir"`
	LaunchURLs             []string                       `json:"launch_urls"`
	DefaultLaunchURLs      []string                       `json:"default_launch_urls"`
	LocalProxyHints        []LocalProxyHint               `json:"local_proxy_hints,omitempty"`
}

// CreateManagedBrowserProfileRequest 创建托管独立 Profile 的请求参数。
type CreateManagedBrowserProfileRequest struct {
	Name                string                      `json:"name"`
	BrowserID           string                      `json:"browser_id"`
	ProxyMode           BrowserProxyMode            `json:"proxy_mode"`
	CustomProxy         *BrowserCustomProxy         `json:"custom_proxy,omitempty"`
	TimezoneMode        BrowserTimezoneMode         `json:"timezone_mode,omitempty"`
	Timezone            string                      `json:"timezone,omitempty"`
	Language            string                      `json:"language,omitempty"`
	FingerprintMode     BrowserFingerprintMode      `json:"fingerprint_mode,omitempty"`
	FingerprintSeed     string                      `json:"fingerprint_seed,omitempty"`
	FingerprintOverride *BrowserFingerprintOverride `json:"fingerprint_override,omitempty"`
	ExtraArgs           string                      `json:"extra_args,omitempty"`
	DirectoryPath       string                      `json:"directory_path,omitempty"`
	Note                string                      `json:"note,omitempty"`
	BindAccountID       string                      `json:"bind_account_id,omitempty"`
}

// UpdateManagedBrowserProfileRequest 更新托管独立 Profile 的请求参数。
type UpdateManagedBrowserProfileRequest struct {
	ID                  string                      `json:"id"`
	BrowserID           string                      `json:"browser_id,omitempty"` // 仅允许为恢复后待关联的空环境选定本机浏览器
	Name                string                      `json:"name"`
	ProxyMode           BrowserProxyMode            `json:"proxy_mode"`
	CustomProxy         *BrowserCustomProxy         `json:"custom_proxy,omitempty"`
	TimezoneMode        BrowserTimezoneMode         `json:"timezone_mode,omitempty"`
	Timezone            string                      `json:"timezone,omitempty"`
	Language            string                      `json:"language,omitempty"`
	FingerprintMode     BrowserFingerprintMode      `json:"fingerprint_mode,omitempty"`
	FingerprintSeed     string                      `json:"fingerprint_seed,omitempty"`
	FingerprintOverride *BrowserFingerprintOverride `json:"fingerprint_override,omitempty"`
	ExtraArgs           string                      `json:"extra_args,omitempty"`
	Note                string                      `json:"note,omitempty"`
	UpdateBinding       bool                        `json:"update_binding,omitempty"`
	BindAccountID       string                      `json:"bind_account_id,omitempty"`
}

// AddCustomBrowserRequest 手动登记本机浏览器可执行路径的请求参数。
type AddCustomBrowserRequest struct {
	Name           string        `json:"name"`
	Engine         BrowserEngine `json:"engine"`
	ExecutablePath string        `json:"executable_path"`
	ExtraArgs      string        `json:"extra_args,omitempty"`
}

// ExternalURLOpenResult 描述一次外链打开的执行结果（含失效回退、代理与时区透传信息）。
type ExternalURLOpenResult struct {
	Opened             bool   `json:"opened"`
	UsedFallback       bool   `json:"used_fallback,omitempty"`
	FallbackReason     string `json:"fallback_reason,omitempty"`
	ResolvedLabel      string `json:"resolved_label,omitempty"`
	ProxyApplied       string `json:"proxy_applied,omitempty"`
	TimezoneApplied    string `json:"timezone_applied,omitempty"`
	FingerprintID      string `json:"fingerprint_id,omitempty"`
	ProxySkippedReason string `json:"proxy_skipped_reason,omitempty"`
}

// StartOAuthBrowserOptions 控制 OAuth 启动时的浏览器目标与授权后自动绑定行为。
type StartOAuthBrowserOptions struct {
	OpenBrowser     bool                 `json:"open_browser"`
	Target          *BrowserLaunchTarget `json:"target,omitempty"`
	AutoBindAccount bool                 `json:"auto_bind_account,omitempty"`
}

// NormalizeBrowserEngine 规范化浏览器内核类型。
func NormalizeBrowserEngine(raw string) BrowserEngine {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case BrowserEngineChromium:
		return BrowserEngineChromium
	case BrowserEngineGecko, "firefox":
		return BrowserEngineGecko
	default:
		return BrowserEngineGeneric
	}
}

// NormalizeBrowserProxyMode 规范化托管 Profile 的代理透传模式，未知值回退为 account。
func NormalizeBrowserProxyMode(raw string) BrowserProxyMode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case BrowserProxyModeSystem:
		return BrowserProxyModeSystem
	case BrowserProxyModeGlobal:
		return BrowserProxyModeGlobal
	case BrowserProxyModeCustom:
		return BrowserProxyModeCustom
	default:
		return BrowserProxyModeAccount
	}
}

// NormalizeBrowserTimezoneMode 规范化托管 Profile 的时区对齐策略，默认 auto（走代理时自动按地区对齐）。
func NormalizeBrowserTimezoneMode(raw string) BrowserTimezoneMode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case BrowserTimezoneModeSystem:
		return BrowserTimezoneModeSystem
	case BrowserTimezoneModeCustom:
		return BrowserTimezoneModeCustom
	default:
		return BrowserTimezoneModeAuto
	}
}

// NormalizeBrowserFingerprintMode 规范化托管 Chromium Profile 的确定性指纹隔离模式，默认 isolated。
func NormalizeBrowserFingerprintMode(raw string) BrowserFingerprintMode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case BrowserFingerprintModeOff, "none", "disabled":
		return BrowserFingerprintModeOff
	default:
		return BrowserFingerprintModeIsolated
	}
}

// ValidateBrowserFingerprintSeed 校验可选自定义指纹种子（留空表示自动按邮箱或目录派生）。
func ValidateBrowserFingerprintSeed(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if len(trimmed) > 128 || strings.ContainsAny(trimmed, "\x00\r\n") {
		return "", fmt.Errorf("invalid fingerprint seed")
	}
	return trimmed, nil
}

// NormalizeBrowserFingerprintOverride 校验并规整模拟硬件自定义覆写；全部为空时返回 nil。
func NormalizeBrowserFingerprintOverride(raw *BrowserFingerprintOverride) (*BrowserFingerprintOverride, error) {
	if raw == nil {
		return nil, nil
	}
	out := BrowserFingerprintOverride{
		HardwareConcurrency: raw.HardwareConcurrency,
		DeviceMemory:        raw.DeviceMemory,
		WebGLVendor:         strings.TrimSpace(raw.WebGLVendor),
		WebGLRenderer:       strings.TrimSpace(raw.WebGLRenderer),
		WindowWidth:         raw.WindowWidth,
		WindowHeight:        raw.WindowHeight,
	}
	if out.HardwareConcurrency != 0 && (out.HardwareConcurrency < 2 || out.HardwareConcurrency > 64) {
		return nil, fmt.Errorf("hardware_concurrency must be between 2 and 64")
	}
	if out.DeviceMemory != 0 && (out.DeviceMemory < 2 || out.DeviceMemory > 128) {
		return nil, fmt.Errorf("device_memory must be between 2 and 128")
	}
	if len(out.WebGLVendor) > 128 || strings.ContainsAny(out.WebGLVendor, "\x00\r\n") {
		return nil, fmt.Errorf("invalid webgl_vendor")
	}
	if len(out.WebGLRenderer) > 256 || strings.ContainsAny(out.WebGLRenderer, "\x00\r\n") {
		return nil, fmt.Errorf("invalid webgl_renderer")
	}
	if (out.WindowWidth != 0 && (out.WindowWidth < 640 || out.WindowWidth > 3840)) ||
		(out.WindowHeight != 0 && (out.WindowHeight < 480 || out.WindowHeight > 2160)) {
		return nil, fmt.Errorf("window size out of supported range")
	}
	if out.HardwareConcurrency == 0 && out.DeviceMemory == 0 &&
		out.WebGLVendor == "" && out.WebGLRenderer == "" &&
		out.WindowWidth == 0 && out.WindowHeight == 0 {
		return nil, nil
	}
	return &out, nil
}

// ValidateBrowserTimezone 校验 IANA 时区名（仅允许常见安全字符，防参数注入）。
func ValidateBrowserTimezone(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("timezone is required in custom timezone mode")
	}
	if len(trimmed) > 64 {
		return "", fmt.Errorf("invalid timezone: %q", raw)
	}
	for i := 0; i < len(trimmed); i++ {
		ch := trimmed[i]
		ok := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') ||
			ch == '/' || ch == '_' || ch == '-' || ch == '+'
		if !ok {
			return "", fmt.Errorf("invalid timezone: %q", raw)
		}
	}
	return trimmed, nil
}

// ValidateBrowserLanguage 校验浏览器语言标签（如 en-US、zh-CN；空字符串表示跟随系统）。
func ValidateBrowserLanguage(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if len(trimmed) > 32 {
		return "", fmt.Errorf("invalid language tag: %q", raw)
	}
	for i := 0; i < len(trimmed); i++ {
		ch := trimmed[i]
		ok := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_'
		if !ok {
			return "", fmt.Errorf("invalid language tag: %q", raw)
		}
	}
	return trimmed, nil
}

// NormalizeBrowserCustomProxy 校验并规范化托管环境的无认证专属代理配置。
func NormalizeBrowserCustomProxy(raw *BrowserCustomProxy) (*BrowserCustomProxy, error) {
	if raw == nil {
		return nil, fmt.Errorf("custom proxy configuration is required")
	}
	host := strings.TrimSpace(raw.Host)
	if host == "" || strings.ContainsAny(host, " \t\r\n/@\\") {
		return nil, fmt.Errorf("invalid custom proxy host: %q", raw.Host)
	}
	if !ValidTCPPort(raw.Port) {
		return nil, fmt.Errorf("invalid custom proxy port: %d", raw.Port)
	}
	proto := strings.ToLower(strings.TrimSpace(string(raw.Protocol)))
	if proto != OutboundProxyProtocolSOCKS5 {
		proto = OutboundProxyProtocolHTTP
	}
	return &BrowserCustomProxy{Protocol: proto, Host: host, Port: raw.Port}, nil
}

// NormalizeBrowserLaunchTarget 校验并归一化外链打开目标。
func NormalizeBrowserLaunchTarget(target BrowserLaunchTarget) (BrowserLaunchTarget, error) {
	out := BrowserLaunchTarget{
		Mode:             BrowserTargetMode(strings.ToLower(strings.TrimSpace(string(target.Mode)))),
		ProfileID:        strings.TrimSpace(target.ProfileID),
		BrowserID:        strings.TrimSpace(target.BrowserID),
		ProfileDirectory: strings.TrimSpace(target.ProfileDirectory),
	}
	switch out.Mode {
	case "", BrowserTargetSystemDefault:
		return BrowserLaunchTarget{Mode: BrowserTargetSystemDefault}, nil
	case BrowserTargetManagedProfile:
		if out.ProfileID == "" {
			return BrowserLaunchTarget{}, fmt.Errorf("managed browser profile id is required")
		}
		return BrowserLaunchTarget{Mode: BrowserTargetManagedProfile, ProfileID: out.ProfileID}, nil
	case BrowserTargetSystemProfile, BrowserTargetCustomBrowser:
		if out.BrowserID == "" {
			return BrowserLaunchTarget{}, fmt.Errorf("browser id is required for %s target", out.Mode)
		}
		return BrowserLaunchTarget{
			Mode:              out.Mode,
			BrowserID:         out.BrowserID,
			ProfileDirectory:  out.ProfileDirectory,
			NeedsConfirmation: target.NeedsConfirmation,
		}, nil
	default:
		return BrowserLaunchTarget{}, fmt.Errorf("unsupported browser target mode: %q", target.Mode)
	}
}

// DefaultBrowserLaunchTarget 返回全局外链打开目标（缺省为系统默认浏览器）。
func (c ExternalBrowserConfig) EffectiveDefaultTarget() BrowserLaunchTarget {
	if c.DefaultTarget == nil {
		return BrowserLaunchTarget{Mode: BrowserTargetSystemDefault}
	}
	norm, err := NormalizeBrowserLaunchTarget(*c.DefaultTarget)
	if err != nil {
		return BrowserLaunchTarget{Mode: BrowserTargetSystemDefault}
	}
	return norm
}

// EffectiveLaunchURLs 返回主动拉起浏览器窗口时实际打开的网址列表（未配置时默认打开 Google 首页）。
func (c ExternalBrowserConfig) EffectiveLaunchURLs() []string {
	if norm, err := NormalizeBrowserLaunchURLs(c.LaunchURLs); err == nil && len(norm) > 0 {
		return norm
	}
	return []string{DefaultBrowserLaunchURL}
}

// NormalizeBrowserLaunchURLs 校验并归一化启动网址列表（仅允许 http/https，去重，最多 8 条）。
func NormalizeBrowserLaunchURLs(raw []string) ([]string, error) {
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		parsed, err := url.Parse(trimmed)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || strings.TrimSpace(parsed.Host) == "" {
			return nil, fmt.Errorf("invalid launch url (must be http/https): %q", trimmed)
		}
		if seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		out = append(out, trimmed)
		if len(out) > MaxBrowserLaunchURLs {
			return nil, fmt.Errorf("too many launch urls (max %d)", MaxBrowserLaunchURLs)
		}
	}
	return out, nil
}
