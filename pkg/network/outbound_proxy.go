package network

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// InspectOutboundProxy 报告系统代理、环境代理与当前配置的生效路由。
// actualProxyPort 为 Studio 本地监听端口；匹配该端口的本机代理必须剔除，避免请求打回自身。
func (r *Registry) InspectOutboundProxy(cfg model.OutboundProxyConfig, environment map[string]string, actualProxyPort int) model.OutboundProxyInspection {
	return inspectOutboundProxy(cfg, environment, actualProxyPort, r.systemProxies)
}

func inspectOutboundProxy(
	cfg model.OutboundProxyConfig,
	environment map[string]string,
	actualProxyPort int,
	nativeSystemProxyProvider func() []model.NetworkProxyEndpoint,
) model.OutboundProxyInspection {
	req, _ := http.NewRequest(http.MethodGet, DefaultCloudCodeBaseURL, nil)
	systemProxies := excludeSelfProxy(detectSystemProxies(req, nativeSystemProxyProvider), actualProxyPort)
	environmentProxy := resolveEnvironmentProxy(environment)
	if environmentProxy != nil && isSelfProxy(*environmentProxy, actualProxyPort) {
		environmentProxy = nil
	}
	effectiveEnvironment := environmentProxy
	if effectiveEnvironment != nil && cfg.Mode == model.OutboundProxyModeAuto && noProxyBypass(req, environment) {
		// 命中 NO_PROXY 时环境代理对该目标不生效，不能在设置页或诊断里当作有效路由。
		effectiveEnvironment = nil
	}
	effective := effectiveProxies(cfg, systemProxies, effectiveEnvironment)
	return model.OutboundProxyInspection{
		SystemProxies:    systemProxies,
		EnvironmentProxy: environmentProxy,
		EffectiveProxies: effective,
		DirectEnabled: cfg.Mode == model.OutboundProxyModeDirect || cfg.Mode == model.OutboundProxyModeAuto ||
			((cfg.Mode == model.OutboundProxyModeSystem || cfg.Mode == model.OutboundProxyModeManual) && cfg.FallbackToDirect),
	}
}

func excludeSelfProxy(endpoints []model.NetworkProxyEndpoint, actualProxyPort int) []model.NetworkProxyEndpoint {
	out := make([]model.NetworkProxyEndpoint, 0, len(endpoints))
	for _, endpoint := range endpoints {
		if !isSelfProxy(endpoint, actualProxyPort) {
			out = append(out, endpoint)
		}
	}
	return out
}

func isSelfProxy(endpoint model.NetworkProxyEndpoint, actualProxyPort int) bool {
	if actualProxyPort < 1 || endpoint.Port != actualProxyPort {
		return false
	}
	return isLocalHost(strings.Trim(strings.TrimSpace(endpoint.Host), "[]"))
}

// 只按主机名和 IP 字面量判断，不做 DNS 解析，也不放行局域网地址。
func isLocalHost(host string) bool {
	if model.IsLoopbackHost(strings.ToLower(host)) {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsUnspecified())
}

func detectSystemProxies(
	req *http.Request,
	nativeSystemProxyProvider func() []model.NetworkProxyEndpoint,
) []model.NetworkProxyEndpoint {
	native := nativeSystemProxyProvider()
	if len(native) > 0 {
		return native
	}
	if req != nil {
		if proxyURL, err := http.ProxyFromEnvironment(req); err == nil && proxyURL != nil {
			return []model.NetworkProxyEndpoint{endpointFromURL(proxyURL)}
		}
	}
	return []model.NetworkProxyEndpoint{}
}

// noProxyBypass 判断请求目标是否命中 NO_PROXY，只用于环境变量代理回退。
//
// net/http 的 ProxyFromEnvironment 不认识 ALL_PROXY，因此本包仍需自行回退；
// 但回退必须同样遵守 NO_PROXY。非 ASCII 主机名或无法确定时不绕过，
// 宁可继续走代理，也不能错误地改为直连。
func noProxyBypass(req *http.Request, environment map[string]string) bool {
	if req == nil || req.URL == nil {
		return false
	}
	host := strings.ToLower(req.URL.Hostname())
	if host == "" || isNonASCII(host) {
		return false
	}
	if isLocalHost(host) {
		return true
	}
	raw := environment["NO_PROXY"]
	if strings.TrimSpace(raw) == "" {
		raw = environment["no_proxy"]
	}
	if raw == "" {
		return false
	}
	ip := net.ParseIP(host)
	port := req.URL.Port()
	if port == "" {
		switch req.URL.Scheme {
		case "http":
			port = "80"
		case "https":
			port = "443"
		}
	}
	for entry := range strings.SplitSeq(raw, ",") {
		if matchesNoProxyEntry(host, port, ip, strings.ToLower(strings.TrimSpace(entry))) {
			return true
		}
	}
	return false
}

func matchesNoProxyEntry(host, port string, ip net.IP, entry string) bool {
	if entry == "" {
		return false
	}
	if entry == "*" {
		return true
	}
	if strings.Contains(entry, "/") {
		if _, block, err := net.ParseCIDR(entry); err == nil {
			return ip != nil && block.Contains(ip)
		}
	}
	entryHost, entryPort := entry, ""
	if strings.Contains(entry, ":") {
		if h, p, err := net.SplitHostPort(entry); err == nil {
			entryHost, entryPort = h, p
		}
	}
	entryHost = strings.Trim(entryHost, "[]")
	if entryHost == "" || isNonASCII(entryHost) || (entryPort != "" && entryPort != port) {
		return false
	}
	if entryIP := net.ParseIP(entryHost); entryIP != nil {
		return entryIP.Equal(ip)
	}
	if ip != nil {
		return false
	}
	if strings.HasPrefix(entryHost, ".") {
		return strings.HasSuffix(host, entryHost)
	}
	return host == entryHost || strings.HasSuffix(host, "."+entryHost)
}

func isNonASCII(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] >= 0x80 {
			return true
		}
	}
	return false
}

func proxyEnvironmentKeys() [6]string {
	return [...]string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"}
}

func resolveEnvironmentProxyURL(environment map[string]string) *url.URL {
	keys := proxyEnvironmentKeys()
	for _, key := range keys {
		raw := strings.TrimSpace(environment[key])
		if raw == "" {
			continue
		}
		if !strings.Contains(raw, "://") {
			raw = "http://" + raw
		}
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Hostname() == "" {
			continue
		}
		port := parsed.Port()
		if port == "" {
			if strings.HasPrefix(strings.ToLower(parsed.Scheme), "socks") {
				port = "1080"
			} else {
				port = "8080"
			}
		}
		numericPort, err := strconv.Atoi(port)
		if err != nil || !model.ValidTCPPort(numericPort) {
			continue
		}
		scheme := "http"
		if strings.HasPrefix(strings.ToLower(parsed.Scheme), "socks") {
			scheme = "socks5"
		}
		return &url.URL{
			Scheme: scheme,
			User:   parsed.User,
			Host:   net.JoinHostPort(parsed.Hostname(), strconv.Itoa(numericPort)),
		}
	}
	return nil
}

func resolveEnvironmentProxy(environment map[string]string) *model.NetworkProxyEndpoint {
	proxyURL := resolveEnvironmentProxyURL(environment)
	if proxyURL == nil {
		return nil
	}
	endpoint := endpointFromURL(proxyURL)
	return &endpoint
}

func effectiveProxies(
	cfg model.OutboundProxyConfig,
	systemProxies []model.NetworkProxyEndpoint,
	environmentProxy *model.NetworkProxyEndpoint,
) []model.NetworkProxyEndpoint {
	var out []model.NetworkProxyEndpoint
	switch cfg.Mode {
	case model.OutboundProxyModeAuto:
		out = append(out, systemProxies...)
		if environmentProxy != nil {
			out = append(out, *environmentProxy)
		}
	case model.OutboundProxyModeSystem:
		out = append(out, systemProxies...)
	case model.OutboundProxyModeManual:
		if strings.TrimSpace(cfg.Host) != "" && model.ValidTCPPort(cfg.Port) {
			out = append(out, model.NetworkProxyEndpoint{Protocol: cfg.Protocol, Host: cfg.Host, Port: cfg.Port})
		}
	}
	return dedupeEndpoints(out)
}

func endpointFromURL(proxyURL *url.URL) model.NetworkProxyEndpoint {
	protocol := model.OutboundProxyProtocolHTTP
	if strings.HasPrefix(strings.ToLower(proxyURL.Scheme), "socks") {
		protocol = model.OutboundProxyProtocolSOCKS5
	}
	port, _ := strconv.Atoi(proxyURL.Port())
	if port == 0 {
		port = 8080
	}
	return model.NetworkProxyEndpoint{Protocol: protocol, Host: proxyURL.Hostname(), Port: port}
}

func dedupeEndpoints(items []model.NetworkProxyEndpoint) []model.NetworkProxyEndpoint {
	seen := make(map[string]struct{}, len(items))
	out := make([]model.NetworkProxyEndpoint, 0, len(items))
	for _, item := range items {
		key := fmt.Sprintf("%s|%s|%d", item.Protocol, strings.ToLower(item.Host), item.Port)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, item)
	}
	return out
}

// resolveGlobalProxyURL 按 Studio 全局出站代理配置为单次请求选路。
//
//   - auto   ：优先系统/环境代理，未探测到时返回 nil
//   - direct ：始终直连
//   - system ：仅系统代理
//   - manual ：指定代理，无效或指向自身时返回 nil
//
// 返回 nil 表示本次未命中显式代理，调用方按 direct / 直连回退策略决定是否放行。
func (r *Registry) resolveGlobalProxyURL(req *http.Request, cfg model.OutboundProxyConfig, gatewayPort int) *url.URL {
	pickEndpoint := func(endpoint model.NetworkProxyEndpoint, auth *model.ProxyAuth) *url.URL {
		if isSelfProxy(endpoint, gatewayPort) {
			return nil
		}
		proxy := model.AccountProxyConfig{
			Enabled:  true,
			Protocol: endpoint.Protocol,
			Host:     endpoint.Host,
			Port:     endpoint.Port,
		}
		if auth != nil {
			proxy.Username = &auth.Username
			proxy.Password = &auth.Password
		}
		return ProxyURL(proxy)
	}

	switch cfg.Mode {
	case model.OutboundProxyModeDirect:
		return nil
	case model.OutboundProxyModeManual:
		if strings.TrimSpace(cfg.Host) == "" || !model.ValidTCPPort(cfg.Port) {
			return nil
		}
		return pickEndpoint(model.NetworkProxyEndpoint{Protocol: cfg.Protocol, Host: cfg.Host, Port: cfg.Port}, cfg.Auth)
	}

	// 系统与环境代理绝不附带手动模式遗留的 cfg.Auth；环境代理保留自身 URL 中的 Userinfo。
	if native := r.systemProxies(); len(native) > 0 {
		for _, endpoint := range native {
			if proxyURL := pickEndpoint(endpoint, nil); proxyURL != nil {
				return proxyURL
			}
		}
	} else if req != nil {
		if proxyURL, err := http.ProxyFromEnvironment(req); err == nil && proxyURL != nil {
			if !isSelfProxy(endpointFromURL(proxyURL), gatewayPort) {
				return proxyURL
			}
		}
	}
	if cfg.Mode == model.OutboundProxyModeSystem {
		return nil
	}
	// auto 的额外环境代理回退也必须遵守 NO_PROXY。
	environment := environmentMapForProxy()
	if noProxyBypass(req, environment) {
		return nil
	}
	if envURL := resolveEnvironmentProxyURL(environment); envURL != nil && !isSelfProxy(endpointFromURL(envURL), gatewayPort) {
		return envURL
	}
	return nil
}

// InspectCurrentOutboundProxy 与网关、启动预览和节点检查使用相同的进程环境快照。
func (r *Registry) InspectCurrentOutboundProxy(cfg model.OutboundProxyConfig, port int) model.OutboundProxyInspection {
	return r.InspectOutboundProxy(cfg, environmentMapForProxy(), port)
}

// environmentMapForProxy 只收集代理地址与排除项，保持大小写优先级及同一环境快照。
func environmentMapForProxy() map[string]string {
	keys := proxyEnvironmentKeys()
	out := make(map[string]string, len(keys)+2)
	for _, entry := range os.Environ() {
		key, value, ok := strings.Cut(entry, "=")
		if ok && (key == "NO_PROXY" || key == "no_proxy" || slices.Contains(keys[:], key)) {
			out[key] = value
		}
	}
	return out
}

// strictRouteBlockedReason 返回「必须走代理但无可用代理」时的阻断原因。
// 与 inspectOutboundProxy 的 DirectEnabled 口径保持一致。
func strictRouteBlockedReason(cfg model.OutboundProxyConfig) string {
	if cfg.FallbackToDirect {
		return ""
	}
	switch cfg.Mode {
	case model.OutboundProxyModeSystem:
		return "未检测到可用的系统代理，且已关闭直连回退；请在系统中配置代理或开启直连回退"
	case model.OutboundProxyModeManual:
		if strings.TrimSpace(cfg.Host) == "" || !model.ValidTCPPort(cfg.Port) {
			return "手动代理未配置有效的主机与端口，且已关闭直连回退"
		}
		return "手动代理指向 Studio 本地监听端口，已被剔除，且已关闭直连回退；请改用其他代理端口"
	default:
		return ""
	}
}
