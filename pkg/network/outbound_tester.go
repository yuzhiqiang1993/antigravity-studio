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
	default:
		return nil
	}
}

func runProxyCommand(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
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

// parseWindowsSystemProxies 解析 reg query；支持统一代理与分协议格式。
func parseWindowsSystemProxies(output string) []model.NetworkProxyEndpoint {
	values := map[string]string{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) >= 3 {
			values[fields[0]] = fields[len(fields)-1]
		}
	}
	if values["ProxyEnable"] != "0x1" && values["ProxyEnable"] != "1" {
		return nil
	}
	raw := strings.TrimSpace(values["ProxyServer"])
	if raw == "" {
		return nil
	}
	parseEndpoint := func(value string, protocol model.OutboundProxyProtocol) *model.NetworkProxyEndpoint {
		raw := strings.TrimSpace(value)
		if strings.Contains(raw, "=") {
			_, raw, _ = strings.Cut(raw, "=")
			raw = strings.TrimSpace(raw)
		}
		host, portText, ok := strings.Cut(raw, ":")
		if !ok {
			return nil
		}
		port, err := strconv.Atoi(portText)
		if err != nil || host == "" || port < 1 || port > 65535 {
			return nil
		}
		return &model.NetworkProxyEndpoint{Protocol: protocol, Host: host, Port: port}
	}
	var out []model.NetworkProxyEndpoint
	if !strings.Contains(raw, "=") {
		if endpoint := parseEndpoint(raw, model.OutboundProxyProtocolHTTP); endpoint != nil {
			out = append(out, *endpoint)
		}
		return out
	}
	for _, part := range strings.Split(raw, ";") {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		protocol := model.OutboundProxyProtocolHTTP
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(key)), "socks") {
			protocol = model.OutboundProxyProtocolSOCKS5
		}
		if endpoint := parseEndpoint(value, protocol); endpoint != nil {
			out = append(out, *endpoint)
		}
	}
	return dedupeEndpoints(out)
}

// InspectOutboundProxy 报告系统代理、环境代理与当前配置的生效路由。
// 对齐 CMP PlatformNetworkConfig.inspectOutboundProxy 的纯路由判定，不发起网络请求。
// actualProxyPort 为 Studio 本地监听端口；匹配该端口的本机代理必须剔除，避免请求打回自身。
func InspectOutboundProxy(cfg model.OutboundProxyConfig, environment map[string]string, actualProxyPort int) model.OutboundProxyInspection {
	return inspectOutboundProxy(cfg, environment, actualProxyPort, detectNativeSystemProxiesCached)
}

// systemProxyCacheTTL 系统代理探测结果的缓存时长。
//
// 全局出站代理在每次请求时选路，若每次都执行 scutil / reg 子进程会显著拖慢请求。
// 系统代理设置变动对长连接影响很小，30s 足够及时。
const systemProxyCacheTTL = 30 * time.Second

var (
	systemProxyCacheMu   sync.Mutex
	systemProxyCache     []model.NetworkProxyEndpoint
	systemProxyCacheTime time.Time
)

// detectNativeSystemProxiesCached 带 TTL 缓存的系统代理探测。
func detectNativeSystemProxiesCached() []model.NetworkProxyEndpoint {
	systemProxyCacheMu.Lock()
	defer systemProxyCacheMu.Unlock()
	if time.Since(systemProxyCacheTime) < systemProxyCacheTTL {
		return systemProxyCache
	}
	detected := detectNativeSystemProxies()
	systemProxyCache = detected
	systemProxyCacheTime = time.Now()
	return detected
}

func inspectOutboundProxy(
	cfg model.OutboundProxyConfig,
	environment map[string]string,
	actualProxyPort int,
	nativeSystemProxyProvider func() []model.NetworkProxyEndpoint,
) model.OutboundProxyInspection {
	req, _ := http.NewRequest(http.MethodGet, "https://daily-cloudcode-pa.googleapis.com", nil)
	systemProxies := excludeSelfProxy(detectSystemProxies(req, environment, nativeSystemProxyProvider), actualProxyPort)
	environmentProxy := resolveEnvironmentProxy(environment)
	if environmentProxy != nil && isSelfProxy(*environmentProxy, actualProxyPort) {
		environmentProxy = nil
	}
	effective := effectiveProxies(cfg, systemProxies, environmentProxy)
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
// 与 CMP `PlatformNetworkConfig.selectProxies` 等价：
//   - auto   ：优先系统/环境代理，未探测到时返回 nil
//   - direct ：始终直连
//   - system ：仅系统代理
//   - manual ：指定代理，无效或指向自身时返回 nil
//
// 返回 nil 表示本次未命中显式代理。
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
		if envProxy := resolveEnvironmentProxy(environmentMapForProxy()); envProxy != nil {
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

// TestOutboundProxy 真实测试出站代理连通性与往返延迟。
// 1:1 对齐 CMP ConnectionTester.testOutboundProxy。
func TestOutboundProxy(ctx context.Context, cfg model.OutboundProxyConfig) *model.OutboundProxyTestResult {
	start := time.Now()
	testTarget := "https://daily-cloudcode-pa.googleapis.com/v1internal:listExperiments"

	switch cfg.Mode {
	case model.OutboundProxyModeDirect:
		// 强制直连探测
		res := testDirectRoute(ctx, testTarget)
		res.Direct = true
		res.FellBackToDirect = false
		return res

	case model.OutboundProxyModeManual:
		// 指定代理探测
		if strings.TrimSpace(cfg.Host) == "" || cfg.Port <= 0 {
			return &model.OutboundProxyTestResult{
				Success:          false,
				LatencyMs:        0,
				Direct:           false,
				FellBackToDirect: false,
				Error:            "出站代理未配置有效的主机与端口",
			}
		}

		proxyURL := ProxyURL(model.AccountProxyConfig{
			Enabled:  true,
			Protocol: cfg.Protocol,
			Host:     cfg.Host,
			Port:     cfg.Port,
			Username: authUsername(cfg.Auth),
			Password: authPassword(cfg.Auth),
		})

		res := testProxyRoute(ctx, testTarget, proxyURL)
		if res.Success {
			res.Direct = false
			res.FellBackToDirect = false
			res.EndpointLabel = fmt.Sprintf("%s://%s:%d", cfg.Protocol, cfg.Host, cfg.Port)
			return res
		}

		// 代理失败，若允许直连回退
		if cfg.FallbackToDirect {
			directRes := testDirectRoute(ctx, testTarget)
			if directRes.Success {
				directRes.FellBackToDirect = true
				directRes.Direct = true
				directRes.EndpointLabel = "直连 (代理失败自动回退)"
				return directRes
			}
		}

		res.Direct = false
		res.FellBackToDirect = false
		return res

	case model.OutboundProxyModeSystem:
		// 系统代理探测
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, testTarget, nil)
		sysProxy, err := http.ProxyFromEnvironment(req)
		if err != nil || sysProxy == nil {
			if cfg.FallbackToDirect {
				directRes := testDirectRoute(ctx, testTarget)
				directRes.FellBackToDirect = true
				directRes.Direct = true
				return directRes
			}
			return &model.OutboundProxyTestResult{
				Success:          false,
				LatencyMs:        time.Since(start).Milliseconds(),
				Direct:           false,
				FellBackToDirect: false,
				Error:            "未检测到系统环境变量代理，且未开启直连回退",
			}
		}

		res := testProxyRoute(ctx, testTarget, sysProxy)
		if res.Success {
			res.Direct = false
			res.FellBackToDirect = false
			res.EndpointLabel = sysProxy.String()
			return res
		}

		if cfg.FallbackToDirect {
			directRes := testDirectRoute(ctx, testTarget)
			if directRes.Success {
				directRes.FellBackToDirect = true
				directRes.Direct = true
				return directRes
			}
		}
		return res

	default: // model.OutboundProxyModeAuto
		// 自动探测：先测环境变量系统代理，若无或失败则回退直连
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, testTarget, nil)
		sysProxy, err := http.ProxyFromEnvironment(req)
		if err == nil && sysProxy != nil {
			res := testProxyRoute(ctx, testTarget, sysProxy)
			if res.Success {
				res.Direct = false
				res.FellBackToDirect = false
				res.EndpointLabel = sysProxy.String()
				return res
			}
		}

		// 回退直连
		directRes := testDirectRoute(ctx, testTarget)
		directRes.Direct = true
		directRes.FellBackToDirect = (sysProxy != nil)
		return directRes
	}
}

func testDirectRoute(ctx context.Context, target string) *model.OutboundProxyTestResult {
	start := time.Now()
	client := &http.Client{
		Timeout: 8 * time.Second,
		Transport: &http.Transport{
			Proxy: nil, // 强制不走代理
			DialContext: (&net.Dialer{
				Timeout:   5 * time.Second,
				KeepAlive: 15 * time.Second,
			}).DialContext,
			TLSHandshakeTimeout: 5 * time.Second,
		},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return &model.OutboundProxyTestResult{
			Success:   false,
			LatencyMs: 0,
			Error:     err.Error(),
		}
	}
	req.Header.Set("User-Agent", "antigravity/2.24.0")

	resp, err := client.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return &model.OutboundProxyTestResult{
			Success:   false,
			LatencyMs: latency,
			Error:     "直连失败: " + err.Error(),
		}
	}
	defer resp.Body.Close()

	// 只要能与官方建立握手（哪怕鉴权 401/403/404 也说明链路已通）
	return &model.OutboundProxyTestResult{
		Success:    true,
		LatencyMs:  latency,
		StatusCode: resp.StatusCode,
	}
}

func testProxyRoute(ctx context.Context, target string, proxyURL *url.URL) *model.OutboundProxyTestResult {
	start := time.Now()
	client := &http.Client{
		Timeout: 8 * time.Second,
		Transport: &http.Transport{
			Proxy: http.ProxyURL(proxyURL),
			DialContext: (&net.Dialer{
				Timeout:   5 * time.Second,
				KeepAlive: 15 * time.Second,
			}).DialContext,
			TLSHandshakeTimeout: 5 * time.Second,
		},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return &model.OutboundProxyTestResult{
			Success:   false,
			LatencyMs: 0,
			Error:     err.Error(),
		}
	}
	req.Header.Set("User-Agent", "antigravity/2.24.0")

	resp, err := client.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return &model.OutboundProxyTestResult{
			Success:   false,
			LatencyMs: latency,
			Error:     "代理连接失败: " + err.Error(),
		}
	}
	defer resp.Body.Close()

	return &model.OutboundProxyTestResult{
		Success:    true,
		LatencyMs:  latency,
		StatusCode: resp.StatusCode,
	}
}
