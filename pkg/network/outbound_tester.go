package network

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	cmd := exec.CommandContext(ctx, name, args...)
	hideCommandWindow(cmd)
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

// OutboundProbe 真实会话探测所需的上下文。
//
// 一次真实的 Cloud Code 会话（loadCodeAssist）会依次经过 DNS、代理隧道、TLS、
// HTTP/2 与 Google 鉴权链路，比单纯的 TCP 握手更能证明链路真的可用。
type OutboundProbe struct {
	// BaseURL 官方 Cloud Code 服务基地址（与运行时 ANTIGRAVITY_CLOUD_CODE_URL 一致）。
	BaseURL string
	// AccessToken 主账号 access token；为空时退化为未鉴权的可达性探测。
	AccessToken string
	// UserAgent 请求 UA；为空时使用默认 CloudCode UA。
	UserAgent string
}

const (
	// outboundProbePath Cloud Code 会话引导端点：宿主与网关都靠它加载模型与套餐。
	outboundProbePath = "/v1internal:loadCodeAssist"
	// outboundProbeBody 与网关控制面请求保持一致的会话引导请求体。
	outboundProbeBody = `{"metadata":{"ideType":"ANTIGRAVITY"}}`
	// outboundProbeTimeout 单条路由的探测超时。
	outboundProbeTimeout = 8 * time.Second
	// outboundProbeMaxBody 探测响应读取上限。
	outboundProbeMaxBody = 64 << 10
	// outboundProbeSnippetLimit 失败响应摘要的最大字符数。
	outboundProbeSnippetLimit = 200
	// defaultOutboundProbeBaseURL 官方默认地址。
	defaultOutboundProbeBaseURL = "https://daily-cloudcode-pa.googleapis.com"
)

// TestOutboundProxy 用一次真实的 Cloud Code 会话验证出站代理链路。
//
// 判定口径：
//   - 2xx 且响应是合法 JSON 对象：链路可用；携带账号凭据时即真实会话验证通过；
//   - 401/403 且响应是合法 JSON：链路可达，但账号凭据无效或被拒（网络本身没问题）；
//   - 其它状态码、非 JSON 响应或传输错误：链路不可用，返回可操作的诊断信息。
//
// 探测复用运行时选路（resolveGlobalProxyURL），确保测到的就是实际会走的出口；
// 代理失败后的直连补测仅用于诊断，且严格受直连回退开关约束，不会在用户禁止直连时泄露流量。
func TestOutboundProxy(ctx context.Context, cfg model.OutboundProxyConfig, probe OutboundProbe, gatewayPort int) *model.OutboundProxyTestResult {
	target := strings.TrimRight(strings.TrimSpace(probe.BaseURL), "/")
	if target == "" {
		target = defaultOutboundProbeBaseURL
	}
	target += outboundProbePath

	probeReq, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return &model.OutboundProxyTestResult{Error: "构造探测请求失败: " + err.Error()}
	}
	proxyURL := resolveGlobalProxyURL(probeReq, cfg, gatewayPort)
	if proxyURL == nil {
		if reason := strictRouteBlockedReason(cfg); reason != "" {
			return &model.OutboundProxyTestResult{Error: reason}
		}
	}

	outcome := probeOutboundSession(ctx, proxyURL, target, probe)
	result := &model.OutboundProxyTestResult{
		Success:         outcome.err == "",
		LatencyMs:       outcome.latency,
		StatusCode:      outcome.status,
		Direct:          proxyURL == nil,
		EndpointLabel:   outboundRouteLabel(proxyURL),
		SessionVerified: outcome.sessionVerified,
		Warning:         outcome.warning,
		Error:           outcome.err,
	}
	if result.Success || proxyURL == nil || !directDiagnosticAllowed(cfg) {
		return result
	}

	// 代理不可用时补测直连，只用于告诉用户「代理坏了、直连还好」。
	// 运行时不具备自动回退能力，因此不能把这条结果当成测试通过。
	direct := probeOutboundSession(ctx, nil, target, probe)
	if direct.err == "" {
		result.FellBackToDirect = true
		result.Error += "；直连可连通，但运行时会继续走已配置的代理，请修复代理或切换为直连模式"
	} else {
		result.Error += "；直连同样不可用：" + direct.err
	}
	return result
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

// directDiagnosticAllowed 判断是否允许为诊断补测直连。
//
// system/manual 关闭直连回退意味着用户明确禁止绕过代理，此时绝不能直连发出账号凭据。
func directDiagnosticAllowed(cfg model.OutboundProxyConfig) bool {
	return cfg.Mode == model.OutboundProxyModeAuto || cfg.FallbackToDirect
}

// outboundRouteLabel 生成可展示的出口标签（不包含代理凭据）。
func outboundRouteLabel(proxyURL *url.URL) string {
	if proxyURL == nil {
		return "直连"
	}
	return proxyURL.Scheme + "://" + proxyURL.Host
}

// outboundProbeOutcome 单条路由的探测结论。
//
// err 为空表示链路可用；warning 非空表示链路可用但会话未验证通过。
type outboundProbeOutcome struct {
	status          int
	latency         int64
	sessionVerified bool
	warning         string
	err             string
}

// probeOutboundSession 对指定出口发起一次真实 Cloud Code 会话请求。
func probeOutboundSession(ctx context.Context, proxyURL *url.URL, target string, probe OutboundProbe) outboundProbeOutcome {
	start := time.Now()
	client := outboundProbeClient(proxyURL)

	token := strings.TrimSpace(probe.AccessToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(outboundProbeBody))
	if err != nil {
		return outboundProbeOutcome{err: "构造探测请求失败: " + err.Error()}
	}
	userAgent := strings.TrimSpace(probe.UserAgent)
	if userAgent == "" {
		userAgent = CloudCodeUserAgent("", "")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := client.Do(req)
	outcome := outboundProbeOutcome{latency: time.Since(start).Milliseconds()}
	if err != nil {
		outcome.err = describeOutboundError(err, proxyURL)
		return outcome
	}
	defer resp.Body.Close()

	outcome.status = resp.StatusCode
	body, _ := io.ReadAll(io.LimitReader(resp.Body, outboundProbeMaxBody))
	validJSON := isJSONObject(body)

	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		if !validJSON {
			outcome.err = fmt.Sprintf("Google 服务返回了非 JSON 响应（HTTP %d），链路可能被代理或中间设备劫持", resp.StatusCode)
			return outcome
		}
		outcome.sessionVerified = token != ""
		if token == "" {
			outcome.warning = "未使用账号会话，仅验证到 Google 服务可达；登录或激活账号后可验证完整会话"
		}
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		if !validJSON {
			outcome.err = fmt.Sprintf("Google 服务返回了非 JSON 响应（HTTP %d），链路可能被代理或中间设备劫持", resp.StatusCode)
			return outcome
		}
		if token == "" {
			outcome.warning = fmt.Sprintf("未使用账号会话，仅验证到服务可达（HTTP %d）；登录或激活账号后可验证真实会话", resp.StatusCode)
			return outcome
		}
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			outcome.warning = "账号凭据被拒绝（HTTP 401），请在账号页重新授权该账号"
		case http.StatusForbidden:
			outcome.warning = "该账号无权访问（HTTP 403），请检查账号地区与许可"
		default:
			outcome.warning = "请求被限流（HTTP 429），链路本身可用，请稍后重试"
		}
	case resp.StatusCode == http.StatusProxyAuthRequired:
		outcome.err = "代理要求身份认证（HTTP 407）；请在手动代理中填写用户名与密码"
	default:
		outcome.err = fmt.Sprintf("Google 服务返回 HTTP %d%s", resp.StatusCode, outboundBodySnippet(body, token))
	}
	return outcome
}

// outboundProbeClient 为单条出口构造独立客户端，避免复用连接池掩盖代理故障。
func outboundProbeClient(proxyURL *url.URL) *http.Client {
	transport := &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 6 * time.Second, KeepAlive: 15 * time.Second}).DialContext,
		TLSHandshakeTimeout:   6 * time.Second,
		ResponseHeaderTimeout: outboundProbeTimeout,
		ForceAttemptHTTP2:     true,
	}
	if proxyURL != nil {
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	return &http.Client{Timeout: outboundProbeTimeout, Transport: transport}
}

// isJSONObject 校验响应是否为 JSON 对象。
//
// 门户劫持、企业网关拦截页通常是 HTML，必须在解析前拦下，否则会被误判为成功。
func isJSONObject(body []byte) bool {
	var root map[string]any
	if len(bytes.TrimSpace(body)) == 0 {
		return false
	}
	if json.Unmarshal(body, &root) != nil {
		return false
	}
	return root != nil
}

// outboundBodySnippet 截取失败响应摘要，并抹掉可能被回显的凭据。
func outboundBodySnippet(body []byte, token string) string {
	text := strings.Join(strings.Fields(string(body)), " ")
	if token != "" {
		text = strings.ReplaceAll(text, token, "[REDACTED]")
	}
	runes := []rune(text)
	if len(runes) > outboundProbeSnippetLimit {
		text = string(runes[:outboundProbeSnippetLimit]) + "…"
	}
	if text == "" {
		return ""
	}
	return "：" + text
}

// describeOutboundError 把底层传输错误翻译成可操作的诊断信息。
func describeOutboundError(err error, proxyURL *url.URL) string {
	text := strings.TrimSpace(err.Error())
	lower := strings.ToLower(text)
	via := ""
	if proxyURL != nil {
		via = "（经代理 " + proxyURL.Scheme + "://" + proxyURL.Host + "）"
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded) || strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline exceeded"):
		return "连接超时" + via + "，请检查网络或代理是否可用"
	case strings.Contains(lower, "proxyconnect"):
		return "无法连接代理服务器" + via + "，请确认代理已启动且端口正确: " + text
	case strings.Contains(lower, "socks"):
		return "SOCKS5 代理握手失败" + via + "，请检查协议与认证配置: " + text
	case strings.Contains(lower, "no such host"):
		return "域名解析失败" + via + "，请检查 DNS 或代理设置"
	case strings.Contains(lower, "connection refused"):
		return "连接被拒绝" + via + "，请确认目标地址与端口可访问"
	case strings.Contains(lower, "certificate") || strings.Contains(lower, "x509"):
		return "TLS 证书校验失败" + via + "，链路可能存在中间人拦截: " + text
	case strings.Contains(lower, "eof"):
		return "连接被对端中断（EOF）" + via + "，代理或网络可能不稳定"
	}
	return "网络探测失败" + via + ": " + text
}
