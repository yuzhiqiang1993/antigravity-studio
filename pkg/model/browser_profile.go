package model

import (
	"fmt"
	"strings"
)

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
	Mode             BrowserTargetMode `json:"mode"`
	ProfileID        string            `json:"profile_id,omitempty"`
	BrowserID        string            `json:"browser_id,omitempty"`
	ProfileDirectory string            `json:"profile_directory,omitempty"`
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
	ID            string              `json:"id"`
	Name          string              `json:"name"`
	BrowserID     string              `json:"browser_id"`
	ProxyMode     BrowserProxyMode    `json:"proxy_mode"`
	CustomProxy   *BrowserCustomProxy `json:"custom_proxy,omitempty"`
	DirectoryPath string              `json:"directory_path,omitempty"`
	Note          string              `json:"note,omitempty"`
	CreatedAt     int64               `json:"created_at"`
	UpdatedAt     int64               `json:"updated_at"`
}

// ExternalBrowserConfig 持久化于本机 config.v2.json（绝不参与跨设备加密同步）。
type ExternalBrowserConfig struct {
	ProfilesRootDir string                         `json:"profiles_root_dir,omitempty"`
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
}

// ManagedBrowserProfileView 面向前端展示的托管 Profile 视图（附带实时运行态与绑定账号）。
type ManagedBrowserProfileView struct {
	ID               string              `json:"id"`
	Name             string              `json:"name"`
	BrowserID        string              `json:"browser_id"`
	BrowserName      string              `json:"browser_name"`
	BrowserEngine    BrowserEngine       `json:"browser_engine"`
	BrowserAvailable bool                `json:"browser_available"`
	ProxyMode        BrowserProxyMode    `json:"proxy_mode"`
	CustomProxy      *BrowserCustomProxy `json:"custom_proxy,omitempty"`
	Note             string              `json:"note,omitempty"`
	DirectoryPath    string              `json:"directory_path"`
	DiskBytes        int64               `json:"disk_bytes"`
	IsRunning        bool                `json:"is_running"`
	BoundAccountIDs  []string            `json:"bound_account_ids"`
	CreatedAt        int64               `json:"created_at"`
	UpdatedAt        int64               `json:"updated_at"`
}

// BrowserEnvironmentSnapshot 返回给前端的浏览器与 Profile 完整快照。
type BrowserEnvironmentSnapshot struct {
	Browsers               []DetectedBrowser              `json:"browsers"`
	SystemProfiles         []SystemBrowserProfile         `json:"system_profiles"`
	ManagedProfiles        []ManagedBrowserProfileView    `json:"managed_profiles"`
	DefaultTarget          BrowserLaunchTarget            `json:"default_target"`
	AccountBindings        map[string]BrowserLaunchTarget `json:"account_bindings"`
	ProfilesRootDir        string                         `json:"profiles_root_dir"`
	DefaultProfilesRootDir string                         `json:"default_profiles_root_dir"`
}

// CreateManagedBrowserProfileRequest 创建托管独立 Profile 的请求参数。
type CreateManagedBrowserProfileRequest struct {
	Name          string              `json:"name"`
	BrowserID     string              `json:"browser_id"`
	ProxyMode     BrowserProxyMode    `json:"proxy_mode"`
	CustomProxy   *BrowserCustomProxy `json:"custom_proxy,omitempty"`
	Note          string              `json:"note,omitempty"`
	BindAccountID string              `json:"bind_account_id,omitempty"`
}

// UpdateManagedBrowserProfileRequest 更新托管独立 Profile 的请求参数。
type UpdateManagedBrowserProfileRequest struct {
	ID            string              `json:"id"`
	Name          string              `json:"name"`
	ProxyMode     BrowserProxyMode    `json:"proxy_mode"`
	CustomProxy   *BrowserCustomProxy `json:"custom_proxy,omitempty"`
	Note          string              `json:"note,omitempty"`
	UpdateBinding bool                `json:"update_binding,omitempty"`
	BindAccountID string              `json:"bind_account_id,omitempty"`
}

// AddCustomBrowserRequest 手动登记本机浏览器可执行路径的请求参数。
type AddCustomBrowserRequest struct {
	Name           string        `json:"name"`
	Engine         BrowserEngine `json:"engine"`
	ExecutablePath string        `json:"executable_path"`
	ExtraArgs      string        `json:"extra_args,omitempty"`
}

// ExternalURLOpenResult 描述一次外链打开的执行结果（含失效回退与代理透传信息）。
type ExternalURLOpenResult struct {
	Opened             bool   `json:"opened"`
	UsedFallback       bool   `json:"used_fallback,omitempty"`
	FallbackReason     string `json:"fallback_reason,omitempty"`
	ResolvedLabel      string `json:"resolved_label,omitempty"`
	ProxyApplied       string `json:"proxy_applied,omitempty"`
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

// NormalizeBrowserCustomProxy 校验并规范化托管环境的无认证专属代理配置。
func NormalizeBrowserCustomProxy(raw *BrowserCustomProxy) (*BrowserCustomProxy, error) {
	if raw == nil {
		return nil, fmt.Errorf("custom proxy configuration is required")
	}
	host := strings.TrimSpace(raw.Host)
	if host == "" || strings.ContainsAny(host, " \t\r\n/@\\") {
		return nil, fmt.Errorf("invalid custom proxy host: %q", raw.Host)
	}
	if raw.Port < 1 || raw.Port > 65535 {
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
	case BrowserTargetSystemProfile:
		if out.BrowserID == "" {
			return BrowserLaunchTarget{}, fmt.Errorf("browser id is required for system profile target")
		}
		return BrowserLaunchTarget{
			Mode:             BrowserTargetSystemProfile,
			BrowserID:        out.BrowserID,
			ProfileDirectory: out.ProfileDirectory,
		}, nil
	case BrowserTargetCustomBrowser:
		if out.BrowserID == "" {
			return BrowserLaunchTarget{}, fmt.Errorf("browser id is required for custom browser target")
		}
		return BrowserLaunchTarget{
			Mode:             BrowserTargetCustomBrowser,
			BrowserID:        out.BrowserID,
			ProfileDirectory: out.ProfileDirectory,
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
