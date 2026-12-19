package network

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ProxyURL 组装账号专属代理 URL，含可选的 Basic 鉴权。
func ProxyURL(cfg model.AccountProxyConfig) *url.URL {
	scheme := "http"
	if cfg.Protocol == model.OutboundProxyProtocolSOCKS5 {
		scheme = "socks5"
	}
	host := strings.Trim(strings.TrimSpace(cfg.Host), "[]")
	hostPort := net.JoinHostPort(host, strconv.Itoa(cfg.Port))

	userInfo := ""
	if cfg.Username != nil {
		if trimmedUser := strings.TrimSpace(*cfg.Username); trimmedUser != "" {
			userInfo = url.UserPassword(trimmedUser, derefOr(cfg.Password, "")).String() + "@"
		}
	}

	raw := fmt.Sprintf("%s://%s%s", scheme, userInfo, hostPort)
	parsed, err := url.Parse(raw)
	if err != nil {
		parsed = &url.URL{Scheme: scheme, Host: hostPort}
	}
	return parsed
}

// IsValidProxyConfig 判定专属代理配置是否可用（enabled && host 合法非空 && 端口在 1..65535）。
func IsValidProxyConfig(cfg model.AccountProxyConfig) bool {
	host := strings.TrimSpace(cfg.Host)
	return cfg.Enabled &&
		host != "" &&
		!strings.Contains(host, "://") &&
		!strings.Contains(host, "/") &&
		model.ValidTCPPort(cfg.Port)
}

// UsesGlobalOutboundRoute 表示账号没有可用的专属出站代理，请求走全局出站。
func UsesGlobalOutboundRoute(account *model.AccountInfo) bool {
	if account == nil || account.ProxyConfig == nil {
		return true
	}
	return !IsValidProxyConfig(*account.ProxyConfig)
}

// IsSelfProxyEndpoint 判断指定主机与端口是否指向 Studio 本地监听端口。
func IsSelfProxyEndpoint(host string, port int, gatewayPort int) bool {
	return isSelfProxy(model.NetworkProxyEndpoint{Host: host, Port: port}, gatewayPort)
}

// CacheKey 生成代理配置的缓存键（凭据取 SHA-256 摘要，不落明文；host 统一小写）。
func CacheKey(cfg model.AccountProxyConfig) string {
	authPart := ""
	if cfg.Username != nil && strings.TrimSpace(*cfg.Username) != "" {
		credential := url.UserPassword(*cfg.Username, derefOr(cfg.Password, "")).String()
		sum := sha256.Sum256([]byte(credential))
		authPart = hex.EncodeToString(sum[:]) + "@"
	}
	host := strings.ToLower(strings.TrimSpace(cfg.Host))
	return fmt.Sprintf("%s://%s%s:%d", cfg.Protocol, authPart, host, cfg.Port)
}

func accountProxyConfig(account *model.AccountInfo) *model.AccountProxyConfig {
	if account == nil {
		return nil
	}
	return account.ProxyConfig
}

func derefOr(v *string, fallback string) string {
	if v == nil {
		return fallback
	}
	return *v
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
	// UserAgent 由调用方按当前宿主提供，缺失时不向官方发包。
	UserAgent string
}

const (
	// outboundProbePath Cloud Code 会话引导端点：宿主与网关都靠它加载模型与套餐。
	outboundProbePath = CloudCodeLoadCodeAssistPath
	// outboundProbeBody 与网关控制面请求保持一致的会话引导请求体。
	outboundProbeBody = `{"metadata":{"ideType":"ANTIGRAVITY"}}`
	// outboundProbeTimeout 单条路由的探测超时。
	outboundProbeTimeout = 8 * time.Second
	// outboundProbeMaxBody 探测响应读取上限。
	outboundProbeMaxBody = 64 << 10
	// outboundProbeSnippetLimit 失败响应摘要的最大字符数。
	outboundProbeSnippetLimit = 200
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
		target = DefaultCloudCodeBaseURL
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
		FailureKind:     outcome.failureKind,
	}
	if result.Success && strings.TrimSpace(probe.BaseURL) == "" {
		detectOutboundProxyEgressRegion(ctx, proxyURL, result)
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

func detectOutboundProxyEgressRegion(ctx context.Context, proxyURL *url.URL, result *model.OutboundProxyTestResult) {
	if result == nil {
		return
	}
	egressCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	client := outboundProbeClient(proxyURL)
	if tr, ok := client.Transport.(*http.Transport); ok {
		defer tr.CloseIdleConnections()
	}
	egress := DetectEgressRegion(egressCtx, client)
	if egress != nil && egress.Error == "" {
		result.RegionCode = egress.RegionCode
		result.CountryName = egress.CountryName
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
	failureKind     model.UpstreamHealthKind
}

// probeOutboundSession 对指定出口发起一次真实 Cloud Code 会话请求。
func probeOutboundSession(ctx context.Context, proxyURL *url.URL, target string, probe OutboundProbe) outboundProbeOutcome {
	start := time.Now()
	client := outboundProbeClient(proxyURL)
	if tr, ok := client.Transport.(*http.Transport); ok {
		defer tr.CloseIdleConnections()
	}

	token := strings.TrimSpace(probe.AccessToken)
	userAgent, uaErr := ResolveCloudCodeUserAgentStrict(func() string { return probe.UserAgent })
	if uaErr != nil {
		return outboundProbeOutcome{err: uaErr.Error()}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(outboundProbeBody))
	if err != nil {
		return outboundProbeOutcome{err: "构造探测请求失败: " + err.Error()}
	}
	req.Header.Set(model.HeaderContentType, model.ContentTypeJSON)
	req.Header.Set(model.HeaderUserAgent, userAgent)
	if token != "" {
		req.Header.Set(model.HeaderAuthorization, model.BearerPrefix+token)
	}

	resp, err := client.Do(req)
	outcome := outboundProbeOutcome{latency: time.Since(start).Milliseconds()}
	if err != nil {
		outcome.failureKind, _ = ClassifyUpstreamError(err)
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
			outcome.failureKind = model.UpstreamHealthProxyIntercepted
			outcome.err = fmt.Sprintf("Google 服务返回了非 JSON 响应（HTTP %d），链路可能被代理或中间设备劫持", resp.StatusCode)
			return outcome
		}
		outcome.sessionVerified = token != ""
		if token == "" {
			outcome.warning = "未使用账号会话，仅验证到 Google 服务可达；登录或激活账号后可验证完整会话"
		}
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		if !validJSON {
			outcome.failureKind = model.UpstreamHealthProxyIntercepted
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
		outcome.failureKind = model.UpstreamHealthProxyIntercepted
		outcome.err = "代理要求身份认证（HTTP 407）；请在手动代理中填写用户名与密码"
	default:
		if IsLocationUnsupportedText(string(body)) {
			outcome.failureKind = model.UpstreamHealthLocationUnsupported
		}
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
	via := ""
	if proxyURL != nil {
		via = "（经代理 " + proxyURL.Scheme + "://" + proxyURL.Host + "）"
	}
	switch TransportFailureOf(err) {
	case TransportTimeout:
		return "连接超时" + via + "，请检查网络或代理是否可用"
	case TransportProxy:
		return "无法连接代理服务器" + via + "，请确认代理已启动且端口正确: " + text
	case TransportSOCKS:
		return "SOCKS5 代理握手失败" + via + "，请检查协议与认证配置: " + text
	case TransportDNS:
		return "域名解析失败" + via + "，请检查 DNS 或代理设置"
	case TransportRefused:
		return "连接被拒绝" + via + "，请确认目标地址与端口可访问"
	case TransportCertificate:
		return "TLS 证书校验失败" + via + "，链路可能存在中间人拦截: " + text
	case TransportInterrupted:
		return "连接被对端中断（EOF）" + via + "，代理或网络可能不稳定"
	}
	return "网络探测失败" + via + ": " + text
}
