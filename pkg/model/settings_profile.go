package model

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
	"unicode"
)

var (
	ErrProfileInvalid   = errors.New("invalid settings profile")
	ErrProfileReference = errors.New("settings profile references a missing or changed model")
	ErrProfileProxy     = errors.New("settings profile proxy endpoint or authorization changed")
)

// SettingsProfile 只保存本机场景允许切换的字段。模型仅保存稳定引用与开关，
// 不复制服务商、认证、浏览器、账号凭据、日志保留策略或本机控制面设置。
type SettingsProfile struct {
	Outbound         ProfileOutbound          `json:"outbound"`
	Relay            AccountPoolRelayConfig   `json:"relay"`
	Providers        map[string]ProfileSwitch `json:"providers,omitempty"`
	Bindings         map[string]ProfileSwitch `json:"bindings,omitempty"`
	Variants         map[string]ProfileSwitch `json:"variants,omitempty"`
	DisabledOfficial []string                 `json:"disabled_official,omitempty"`
	HostProxyEnv     bool                     `json:"host_proxy_env"`
	Lightweight      bool                     `json:"lightweight"`
	ReduceMotion     bool                     `json:"reduce_motion"`
	Notifications    bool                     `json:"notifications"`
	SessionRefresh   int                      `json:"session_refresh"`
}

type ProfileOutbound struct {
	Mode         string `json:"mode"`
	Protocol     string `json:"protocol,omitempty"`
	Host         string `json:"host,omitempty"`
	Port         int    `json:"port,omitempty"`
	Fallback     bool   `json:"fallback"`
	RequiresAuth bool   `json:"requires_auth,omitempty"`
}

// Valid 只接受主机名或 IP，拒绝把含认证的 URL 当成普通地址写入方案。
func (out ProfileOutbound) Valid() bool {
	switch out.Mode {
	case OutboundProxyModeDirect, OutboundProxyModeAuto, OutboundProxyModeSystem:
		return out.Protocol == "" && out.Host == "" && out.Port == 0 && !out.RequiresAuth
	case OutboundProxyModeManual:
		if !ValidTCPPort(out.Port) || (out.Protocol != OutboundProxyProtocolHTTP && out.Protocol != OutboundProxyProtocolSOCKS5) {
			return false
		}
		if out.Host == "" || strings.ContainsAny(out.Host, "/@?#%\\") ||
			strings.IndexFunc(out.Host, unicode.IsSpace) >= 0 || strings.IndexFunc(out.Host, unicode.IsControl) >= 0 {
			return false
		}
		if strings.ContainsAny(out.Host, ":[]") {
			addr, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(out.Host, "["), "]"))
			return err == nil && addr.Is6() && strings.HasPrefix(out.Host, "[") == strings.HasSuffix(out.Host, "]")
		}
		return true
	default:
		return false
	}
}

type ProfileSwitch struct {
	Parent  string `json:"parent,omitempty"`
	Model   string `json:"model,omitempty"`
	Enabled bool   `json:"enabled"`
}

func CaptureSettingsProfile(c *AppConfig) SettingsProfile {
	proxy := c.OutboundProxy
	out := ProfileOutbound{Mode: proxy.Mode, Fallback: proxy.FallbackToDirect}
	if proxy.Mode == OutboundProxyModeManual {
		out.Host, out.Port, out.Protocol = proxy.Host, proxy.Port, proxy.Protocol
		out.RequiresAuth = proxy.Auth != nil
	}
	p := SettingsProfile{
		Outbound: out, Relay: c.AccountPoolRelayConfig, HostProxyEnv: c.IsHostLaunchProxyEnvEnabled(),
		Lightweight: c.LightweightMode, ReduceMotion: c.ReduceMotion, Notifications: c.DesktopNotificationsEnabled,
		SessionRefresh: c.SessionAutoRefreshSeconds, DisabledOfficial: slices.Clone(c.DisabledOfficialCatalogModelIDs),
		Providers: make(map[string]ProfileSwitch), Bindings: make(map[string]ProfileSwitch), Variants: make(map[string]ProfileSwitch),
	}
	p.Relay.ExcludedAccountIDs = slices.Clone(c.AccountPoolRelayConfig.ExcludedAccountIDs)
	for _, v := range c.Providers {
		p.Providers[v.ID] = ProfileSwitch{Parent: string(v.Protocol), Enabled: v.Enabled}
	}
	for _, v := range c.ProviderModelBindings {
		p.Bindings[v.BindingID] = ProfileSwitch{Parent: v.ProviderConfigID, Model: v.ProviderModelID, Enabled: v.Enabled}
	}
	for _, v := range c.ModelRouteVariants {
		p.Variants[v.VariantID] = ProfileSwitch{Parent: StringOrEmpty(v.BindingID), Model: v.CatalogModelID, Enabled: v.Enabled}
	}
	return p
}

// 恢复时只处理保存过的标识。新增模型保留现状，失效或改绑的引用阻止整次应用。
func compatibleSwitches(saved, current map[string]ProfileSwitch) bool {
	for id, want := range saved {
		got, ok := current[id]
		if !ok || got.Parent != want.Parent || got.Model != want.Model || id == "" {
			return false
		}
	}
	return true
}

func (p SettingsProfile) CheckReferences(now SettingsProfile, cur OutboundProxyConfig) error {
	if !p.Outbound.Valid() {
		return ErrProfileProxy
	}
	if p.SessionRefresh < 0 {
		return ErrProfileInvalid
	}
	if !compatibleSwitches(p.Providers, now.Providers) || !compatibleSwitches(p.Bindings, now.Bindings) || !compatibleSwitches(p.Variants, now.Variants) {
		return ErrProfileReference
	}
	out := p.Outbound
	if out.Mode == OutboundProxyModeManual {
		if out.RequiresAuth != (cur.Auth != nil) || cur.Auth != nil && (out.Protocol != cur.Protocol || !strings.EqualFold(out.Host, cur.Host) || out.Port != cur.Port) {
			return ErrProfileProxy
		}
	}
	return nil
}

// ApplyTo 修改配置仓储提供的独立草稿。手动代理认证只能用于仍指向原地址的配置。
func (p SettingsProfile) ApplyTo(c *AppConfig) error {
	if err := p.CheckReferences(CaptureSettingsProfile(c), c.OutboundProxy); err != nil {
		return err
	}
	c.OutboundProxy.Mode, c.OutboundProxy.FallbackToDirect = p.Outbound.Mode, p.Outbound.Fallback
	if p.Outbound.Mode == OutboundProxyModeManual {
		c.OutboundProxy.Host, c.OutboundProxy.Port, c.OutboundProxy.Protocol = p.Outbound.Host, p.Outbound.Port, p.Outbound.Protocol
	}
	if c.IsHostLaunchProxyEnvEnabled() != p.HostProxyEnv {
		c.HostLaunchProxyEnvEnabled = new(p.HostProxyEnv)
	}
	c.AccountPoolRelayConfig = p.Relay
	c.AccountPoolRelayConfig.ExcludedAccountIDs = slices.Clone(p.Relay.ExcludedAccountIDs)
	c.LightweightMode, c.ReduceMotion, c.DesktopNotificationsEnabled, c.SessionAutoRefreshSeconds = p.Lightweight, p.ReduceMotion, p.Notifications, p.SessionRefresh
	c.DisabledOfficialCatalogModelIDs = slices.Clone(p.DisabledOfficial)
	for i, v := range c.Providers {
		if flag, ok := p.Providers[v.ID]; ok {
			c.Providers[i].Enabled = flag.Enabled
		}
	}
	for i, v := range c.ProviderModelBindings {
		if flag, ok := p.Bindings[v.BindingID]; ok {
			c.ProviderModelBindings[i].Enabled = flag.Enabled
		}
	}
	for i, v := range c.ModelRouteVariants {
		if flag, ok := p.Variants[v.VariantID]; ok {
			c.ModelRouteVariants[i].Enabled = flag.Enabled
		}
	}
	return nil
}

// SettingsProfiles 的版本取自本机文件内容，手动替换文件也会使旧预览失效。
type SettingsProfiles struct {
	Revision [32]byte                   `json:"-"`
	Profiles map[string]SettingsProfile `json:"profiles"`
}

var (
	ErrProfileConflict = errors.New("settings profiles changed since preview")
	ErrProfileName     = errors.New("invalid or conflicting settings profile name")
)

func ValidProfileName(name string) bool {
	return name != "" && name == strings.TrimSpace(name) && len([]rune(name)) <= 48 && strings.IndexFunc(name, unicode.IsControl) < 0
}

func (b SettingsProfiles) MatchingName(name string) string {
	for key := range b.Profiles {
		if strings.EqualFold(key, name) {
			return key
		}
	}
	return ""
}
