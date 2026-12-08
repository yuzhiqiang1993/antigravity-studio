package network

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func detectNativeSystemProxies() []model.NetworkProxyEndpoint {
	switch runtime.GOOS {
	case "darwin":
		return parseMacSystemProxies(runProxyCommand("/usr/sbin/scutil", "--proxy"))
	case "windows":
		return parseWindowsSystemProxies(runProxyCommand("reg", "query", `HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`))
	case "linux":
		return parseLinuxGSettingsProxies(runProxyCommand("gsettings", "list-recursively", "org.gnome.system.proxy"))
	default:
		return nil
	}
}

func runProxyCommand(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	HideCommandWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(bytes.TrimSpace(out)))
}

// parseMacSystemProxies 解析 `scutil --proxy`，启用项才作为系统代理候选。
func parseMacSystemProxies(output string) []model.NetworkProxyEndpoint {
	values := map[string]string{}
	for _, line := range strings.Split(output, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		values[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	var out []model.NetworkProxyEndpoint
	appendEndpoint := func(enableKey, hostKey, portKey string, protocol model.OutboundProxyProtocol) {
		if values[enableKey] != "1" {
			return
		}
		port, err := strconv.Atoi(values[portKey])
		if err != nil || port < 1 || port > 65535 {
			return
		}
		host := values[hostKey]
		if host != "" {
			out = append(out, model.NetworkProxyEndpoint{Protocol: protocol, Host: host, Port: port})
		}
	}
	appendEndpoint("HTTPEnable", "HTTPProxy", "HTTPPort", model.OutboundProxyProtocolHTTP)
	appendEndpoint("HTTPSEnable", "HTTPSProxy", "HTTPSPort", model.OutboundProxyProtocolHTTP)
	appendEndpoint("SOCKSEnable", "SOCKSProxy", "SOCKSPort", model.OutboundProxyProtocolSOCKS5)
	return dedupeEndpoints(out)
}

// parseWindowsSystemProxies 解析 reg query；支持统一代理、带协议前缀与分协议格式。
func parseWindowsSystemProxies(output string) []model.NetworkProxyEndpoint {
	values := parseWindowsRegValues(output)
	if values["ProxyEnable"] != "0x1" && values["ProxyEnable"] != "1" {
		return nil
	}
	raw := strings.TrimSpace(values["ProxyServer"])
	if raw == "" {
		return nil
	}
	var out []model.NetworkProxyEndpoint
	if !strings.Contains(raw, "=") {
		if endpoint := parseWindowsProxyValue(raw, model.OutboundProxyProtocolHTTP); endpoint != nil {
			out = append(out, *endpoint)
		}
		return out
	}
	for _, part := range strings.Split(raw, ";") {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		scheme := strings.ToLower(strings.TrimSpace(key))
		var protocol model.OutboundProxyProtocol
		switch {
		case scheme == "http" || scheme == "https":
			protocol = model.OutboundProxyProtocolHTTP
		case strings.HasPrefix(scheme, "socks"):
			protocol = model.OutboundProxyProtocolSOCKS5
		default:
			// 忽略 ftp 等非 HTTP/SOCKS 代理条目，防止把无关端口当成 HTTP 代理。
			continue
		}
		if endpoint := parseWindowsProxyValue(value, protocol); endpoint != nil {
			out = append(out, *endpoint)
		}
	}
	return dedupeEndpoints(out)
}

func parseWindowsRegValues(output string) map[string]string {
	values := map[string]string{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) >= 3 {
			values[fields[0]] = strings.Join(fields[2:], " ")
		}
	}
	return values
}

func parseWindowsProxyValue(raw string, defaultProtocol model.OutboundProxyProtocol) *model.NetworkProxyEndpoint {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	protocol := defaultProtocol
	if strings.Contains(trimmed, "://") {
		parsed, err := url.Parse(trimmed)
		if err != nil || parsed.User != nil {
			return nil
		}
		lowerScheme := strings.ToLower(parsed.Scheme)
		switch {
		case lowerScheme == "http" || lowerScheme == "https":
			protocol = model.OutboundProxyProtocolHTTP
		case strings.HasPrefix(lowerScheme, "socks"):
			protocol = model.OutboundProxyProtocolSOCKS5
		default:
			return nil
		}
		host := strings.TrimSpace(parsed.Hostname())
		port, err := strconv.Atoi(parsed.Port())
		if err != nil || host == "" || port < 1 || port > 65535 {
			return nil
		}
		return &model.NetworkProxyEndpoint{Protocol: protocol, Host: host, Port: port}
	}
	host, portText, err := net.SplitHostPort(trimmed)
	if err != nil {
		return nil
	}
	port, err := strconv.Atoi(portText)
	if err != nil || strings.TrimSpace(host) == "" || port < 1 || port > 65535 {
		return nil
	}
	return &model.NetworkProxyEndpoint{Protocol: protocol, Host: strings.TrimSpace(host), Port: port}
}

// parseLinuxGSettingsProxies 解析 `gsettings list-recursively org.gnome.system.proxy`。
// 仅在 mode 为 manual 时提取已配置的 HTTP / HTTPS / SOCKS 代理。
func parseLinuxGSettingsProxies(output string) []model.NetworkProxyEndpoint {
	if strings.TrimSpace(output) == "" {
		return nil
	}
	values := make(map[string]string)
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 3 {
			continue
		}
		key := fields[0] + " " + fields[1]
		val := strings.Trim(strings.Join(fields[2:], " "), "'\"")
		values[key] = strings.TrimSpace(val)
	}
	if values["org.gnome.system.proxy mode"] != "manual" {
		return nil
	}
	var out []model.NetworkProxyEndpoint
	appendEndpoint := func(schema string, protocol model.OutboundProxyProtocol) {
		host := values[schema+" host"]
		port, err := strconv.Atoi(values[schema+" port"])
		if err != nil || host == "" || port < 1 || port > 65535 {
			return
		}
		out = append(out, model.NetworkProxyEndpoint{Protocol: protocol, Host: host, Port: port})
	}
	appendEndpoint("org.gnome.system.proxy.http", model.OutboundProxyProtocolHTTP)
	appendEndpoint("org.gnome.system.proxy.https", model.OutboundProxyProtocolHTTP)
	appendEndpoint("org.gnome.system.proxy.socks", model.OutboundProxyProtocolSOCKS5)
	return dedupeEndpoints(out)
}

// InspectOutboundProxy 报告系统代理、环境代理与当前配置的生效路由。
// actualProxyPort 为 Studio 本地监听端口；匹配该端口的本机代理必须剔除，避免请求打回自身。
func InspectOutboundProxy(cfg model.OutboundProxyConfig, environment map[string]string, actualProxyPort int) model.OutboundProxyInspection {
	return inspectOutboundProxy(cfg, environment, actualProxyPort, detectNativeSystemProxiesCached)
}

// systemProxyCacheTTL 系统代理探测结果的缓存时长。
//
// 全局出站代理在每次请求时选路，若每次都执行 scutil / reg 子进程会显著拖慢请求。
// 系统代理设置变动对长连接影响很小，30s 足够及时。
const systemProxyCacheTTL = 30 * time.Second

type systemProxyDetectCall struct {
	done   chan struct{}
	result []model.NetworkProxyEndpoint
}

var (
	systemProxyCacheMu       sync.Mutex
	systemProxyCache         []model.NetworkProxyEndpoint
	systemProxyCacheTime     time.Time
	systemProxyDetectPending *systemProxyDetectCall
)

// InvalidateSystemProxyCache 立即清空系统代理探测缓存，用于用户切换代理或重试同步前强制重新读取。
func InvalidateSystemProxyCache() {
	systemProxyCacheMu.Lock()
	systemProxyCacheTime = time.Time{}
	systemProxyCacheMu.Unlock()
}

// detectNativeSystemProxiesCached 带 TTL 缓存与在途合并的系统代理探测，不在持锁期间执行外部子进程。
func detectNativeSystemProxiesCached() []model.NetworkProxyEndpoint {
	systemProxyCacheMu.Lock()
	if time.Since(systemProxyCacheTime) < systemProxyCacheTTL {
		cached := systemProxyCache
		systemProxyCacheMu.Unlock()
		return cached
	}
	if call := systemProxyDetectPending; call != nil {
		systemProxyCacheMu.Unlock()
		<-call.done
		return call.result
	}
	call := &systemProxyDetectCall{done: make(chan struct{})}
	systemProxyDetectPending = call
	systemProxyCacheMu.Unlock()

	detected := detectNativeSystemProxies()

	systemProxyCacheMu.Lock()
	systemProxyCache = detected
	systemProxyCacheTime = time.Now()
	call.result = detected
	systemProxyDetectPending = nil
	close(call.done)
	systemProxyCacheMu.Unlock()
	return detected
}

func inspectOutboundProxy(
	cfg model.OutboundProxyConfig,
	environment map[string]string,
	actualProxyPort int,
	nativeSystemProxyProvider func() []model.NetworkProxyEndpoint,
) model.OutboundProxyInspection {
	req, _ := http.NewRequest(http.MethodGet, DefaultCloudCodeBaseURL, nil)
	systemProxies := excludeSelfProxy(detectSystemProxies(req, environment, nativeSystemProxyProvider), actualProxyPort)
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
	host := strings.Trim(strings.ToLower(strings.TrimSpace(endpoint.Host)), "[]")
	if host == "127.0.0.1" || host == "localhost" || host == "::1" || host == "0.0.0.0" || host == "::" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsUnspecified())
}

func detectSystemProxies(
	req *http.Request,
	environment map[string]string,
	nativeSystemProxyProvider func() []model.NetworkProxyEndpoint,
) []model.NetworkProxyEndpoint {
	native := nativeSystemProxyProvider()
	if len(native) > 0 {
		return native
	}
	out := []model.NetworkProxyEndpoint{}
	if req != nil {
		if proxyURL, err := http.ProxyFromEnvironment(req); err == nil && proxyURL != nil {
			out = append(out, endpointFromURL(proxyURL))
		}
	}
	return dedupeEndpoints(out)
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
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	if ip != nil && (ip.IsLoopback() || ip.IsUnspecified()) {
		return true
	}
	raw := environment["NO_PROXY"]
	if strings.TrimSpace(raw) == "" {
		raw = environment["no_proxy"]
	}
	port := req.URL.Port()
	if port == "" {
		switch req.URL.Scheme {
		case "http":
			port = "80"
		case "https":
			port = "443"
		}
	}
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.ToLower(strings.TrimSpace(entry))
		if entry == "" {
			continue
		}
		if entry == "*" {
			return true
		}
		if _, block, err := net.ParseCIDR(entry); err == nil {
			if ip != nil && block.Contains(ip) {
				return true
			}
			continue
		}
		entryHost, entryPort := entry, ""
		if h, p, err := net.SplitHostPort(entry); err == nil {
			entryHost, entryPort = h, p
		}
		entryHost = strings.Trim(entryHost, "[]")
		if entryHost == "" || isNonASCII(entryHost) || (entryPort != "" && entryPort != port) {
			continue
		}
		if entryIP := net.ParseIP(entryHost); entryIP != nil {
			if entryIP.Equal(ip) {
				return true
			}
			continue
		}
		if ip != nil {
			continue
		}
		if strings.HasPrefix(entryHost, ".") {
			if strings.HasSuffix(host, entryHost) {
				return true
			}
			continue
		}
		if host == entryHost || strings.HasSuffix(host, "."+entryHost) {
			return true
		}
	}
	return false
}

func isNonASCII(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] >= 0x80 {
			return true
		}
	}
	return false
}

func resolveEnvironmentProxy(environment map[string]string) *model.NetworkProxyEndpoint {
	keys := []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"}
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
		if err != nil || numericPort < 1 || numericPort > 65535 {
			continue
		}
		protocol := model.OutboundProxyProtocolHTTP
		if strings.HasPrefix(strings.ToLower(parsed.Scheme), "socks") {
			protocol = model.OutboundProxyProtocolSOCKS5
		}
		return &model.NetworkProxyEndpoint{Protocol: protocol, Host: parsed.Hostname(), Port: numericPort}
	}
	return nil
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
		if strings.TrimSpace(cfg.Host) != "" && cfg.Port >= 1 && cfg.Port <= 65535 {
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
func resolveGlobalProxyURL(req *http.Request, cfg model.OutboundProxyConfig, gatewayPort int) *url.URL {
	pick := func(endpoint model.NetworkProxyEndpoint) *url.URL {
		if isSelfProxy(endpoint, gatewayPort) {
			return nil
		}
		return ProxyURL(model.AccountProxyConfig{
			Enabled:  true,
			Protocol: endpoint.Protocol,
			Host:     endpoint.Host,
			Port:     endpoint.Port,
			Username: authUsername(cfg.Auth),
			Password: authPassword(cfg.Auth),
		})
	}

	switch cfg.Mode {
	case model.OutboundProxyModeDirect:
		return nil
	case model.OutboundProxyModeManual:
		if strings.TrimSpace(cfg.Host) == "" || cfg.Port < 1 || cfg.Port > 65535 {
			return nil
		}
		return pick(model.NetworkProxyEndpoint{Protocol: cfg.Protocol, Host: cfg.Host, Port: cfg.Port})
	case model.OutboundProxyModeSystem:
		for _, endpoint := range detectSystemProxies(req, nil, detectNativeSystemProxiesCached) {
			if proxyURL := pick(endpoint); proxyURL != nil {
				return proxyURL
			}
		}
		return nil
	default: // auto
		for _, endpoint := range detectSystemProxies(req, nil, detectNativeSystemProxiesCached) {
			if proxyURL := pick(endpoint); proxyURL != nil {
				return proxyURL
			}
		}
		// 走到这里说明没有原生系统代理，且 Go 未对环境代理返回路由（含 NO_PROXY 命中）。
		// 环境代理回退同样必须遵守 NO_PROXY，否则本应直连的地址会被送到代理。
		environment := environmentMapForProxy()
		if noProxyBypass(req, environment) {
			return nil
		}
		if envProxy := resolveEnvironmentProxy(environment); envProxy != nil {
			return pick(*envProxy)
		}
		return nil
	}
}

func authUsername(auth *model.ProxyAuth) *string {
	if auth == nil {
		return nil
	}
	return &auth.Username
}

func authPassword(auth *model.ProxyAuth) *string {
	if auth == nil {
		return nil
	}
	return &auth.Password
}

// environmentMapForProxy 快照当前进程环境变量（只读）。
func environmentMapForProxy() map[string]string {
	env := os.Environ()
	out := make(map[string]string, len(env))
	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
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
		if strings.TrimSpace(cfg.Host) == "" || cfg.Port < 1 || cfg.Port > 65535 {
			return "手动代理未配置有效的主机与端口，且已关闭直连回退"
		}
		return "手动代理指向 Studio 本地监听端口，已被剔除，且已关闭直连回退；请改用其他代理端口"
	default:
		return ""
	}
}
