package browser

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const localProxyDialTimeout = 300 * time.Millisecond

// EffectiveProxyResolution 表示一次托管 Profile 代理决议的完整结果。
type EffectiveProxyResolution struct {
	ProxyURL   string
	Protocol   model.OutboundProxyProtocol
	Host       string
	Port       int
	Status     model.BrowserProxyStatus
	Note       string
	IsLoopback bool
}

// ResolveEffectiveProxy 解析托管 Profile 的生效代理配置：
//   - 未配置代理（system / 账号未启用专属代理 / 全局未开启手动代理）默认视为不需要代理，直接放行跟随系统网络，不打扰普通用户；
//   - 已明确配置代理时，若含账密或内核不支持命令行代理透传，标记异常并在启动时提示，防止用户误以为已走代理而裸连。
func ResolveEffectiveProxy(
	engine model.BrowserEngine,
	mode model.BrowserProxyMode,
	customProxy *model.BrowserCustomProxy,
	accountProxy *model.AccountProxyConfig,
	globalOutbound model.OutboundProxyConfig,
) EffectiveProxyResolution {
	normMode := model.NormalizeBrowserProxyMode(mode)
	if normMode == model.BrowserProxyModeSystem {
		return EffectiveProxyResolution{Status: model.BrowserProxyStatusSystem}
	}
	var res EffectiveProxyResolution
	switch normMode {
	case model.BrowserProxyModeAccount:
		res = resolveAccountProxyResolution(accountProxy)
	case model.BrowserProxyModeGlobal:
		res = resolveGlobalProxyResolution(globalOutbound)
	case model.BrowserProxyModeCustom:
		res = resolveCustomProxyResolution(customProxy)
	default:
		return EffectiveProxyResolution{Status: model.BrowserProxyStatusSystem}
	}
	if res.Status == model.BrowserProxyStatusSystem {
		return res
	}
	if engine != "" && engine != model.BrowserEngineChromium {
		return EffectiveProxyResolution{
			Status: model.BrowserProxyStatusGeckoUnsupported,
			Note:   "当前浏览器不支持启动时指定代理，请改用 Chrome/Edge 等 Chromium 内核，或把代理改为「跟随系统」",
		}
	}
	return res
}

func resolveAccountProxyResolution(cfg *model.AccountProxyConfig) EffectiveProxyResolution {
	// 账号本身未配置专属代理时，默认不需要代理，直接走系统网络。
	if cfg == nil || !cfg.Enabled || strings.TrimSpace(cfg.Host) == "" || cfg.Port <= 0 {
		return EffectiveProxyResolution{Status: model.BrowserProxyStatusSystem}
	}
	hasUser := cfg.Username != nil && strings.TrimSpace(*cfg.Username) != ""
	hasPass := cfg.Password != nil && *cfg.Password != ""
	if hasUser || hasPass {
		return EffectiveProxyResolution{
			Status: model.BrowserProxyStatusAuthUnsupported,
			Note:   "该账号代理带用户名密码，Chromium 启动参数无法传入；请改用本地无账密代理端口，或把代理改为「跟随系统」",
		}
	}
	return okProxyResolution(cfg.Protocol, strings.TrimSpace(cfg.Host), cfg.Port)
}

func resolveGlobalProxyResolution(cfg model.OutboundProxyConfig) EffectiveProxyResolution {
	// 全局未启用手动代理时，默认跟随系统网络。
	if cfg.Mode != model.OutboundProxyModeManual || strings.TrimSpace(cfg.Host) == "" || cfg.Port <= 0 {
		return EffectiveProxyResolution{Status: model.BrowserProxyStatusSystem}
	}
	if cfg.Auth != nil && (strings.TrimSpace(cfg.Auth.Username) != "" || cfg.Auth.Password != "") {
		return EffectiveProxyResolution{
			Status: model.BrowserProxyStatusAuthUnsupported,
			Note:   "全局代理带用户名密码，Chromium 启动参数无法传入；请改用本地无账密代理端口，或把代理改为「跟随系统」",
		}
	}
	return okProxyResolution(cfg.Protocol, strings.TrimSpace(cfg.Host), cfg.Port)
}

func resolveCustomProxyResolution(cfg *model.BrowserCustomProxy) EffectiveProxyResolution {
	norm, err := model.NormalizeBrowserCustomProxy(cfg)
	if err != nil {
		return EffectiveProxyResolution{
			Status: model.BrowserProxyStatusMissing,
			Note:   "自定义代理没填完整，请补全主机和端口，或改回「跟随系统」",
		}
	}
	return okProxyResolution(norm.Protocol, norm.Host, norm.Port)
}

func okProxyResolution(rawProto model.OutboundProxyProtocol, host string, port int) EffectiveProxyResolution {
	proto := strings.ToLower(strings.TrimSpace(string(rawProto)))
	if proto != model.OutboundProxyProtocolSOCKS5 {
		proto = model.OutboundProxyProtocolHTTP
	}
	return EffectiveProxyResolution{
		ProxyURL:   fmt.Sprintf("%s://%s:%d", proto, host, port),
		Protocol:   proto,
		Host:       host,
		Port:       port,
		Status:     model.BrowserProxyStatusOK,
		IsLoopback: isLoopbackProxyHost(host),
	}
}

func isLoopbackProxyHost(host string) bool {
	lower := strings.ToLower(strings.TrimSpace(host))
	if lower == "localhost" || lower == "127.0.0.1" || lower == "::1" {
		return true
	}
	ip := net.ParseIP(lower)
	return ip != nil && ip.IsLoopback()
}

// CheckLocalProxyReachable 在拉起浏览器前校验本机已配置的代理端口是否已监听，防止代理软件未开导致空窗或走错网络。
func CheckLocalProxyReachable(host string, port int) error {
	if !isLoopbackProxyHost(host) || port <= 0 {
		return nil
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	conn, err := net.DialTimeout("tcp", addr, localProxyDialTimeout)
	if err != nil {
		return fmt.Errorf("本地代理 %s 连不上，已暂停打开浏览器，请先启动代理软件", addr)
	}
	_ = conn.Close()
	return nil
}

// TimezoneForRegion 根据国家/地区码映射默认 IANA 时区。
func TimezoneForRegion(region string) string {
	if preset, err := model.ResolveBrowserRegionPreset(region); err == nil {
		return preset.Timezone
	}
	return ""
}

// ResolveEffectiveTimezone 结合时区策略、手填时区与代理地区/推荐时区，决定传给 Chromium 的 --timezone 值。
func ResolveEffectiveTimezone(mode model.BrowserTimezoneMode, customTZ, hintTZ, regionCode string) string {
	switch model.NormalizeBrowserTimezoneMode(mode) {
	case model.BrowserTimezoneModeSystem:
		return ""
	case model.BrowserTimezoneModeCustom:
		if valid, err := model.ValidateBrowserTimezone(customTZ); err == nil {
			return valid
		}
		return ""
	default:
		if strings.TrimSpace(hintTZ) != "" {
			return strings.TrimSpace(hintTZ)
		}
		return TimezoneForRegion(regionCode)
	}
}
