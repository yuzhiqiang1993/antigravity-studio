package network

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	oauthDiscoveryProbeURL     = "https://accounts.google.com/.well-known/openid-configuration"
	oauthDiscoveryProbeTimeout = 5 * time.Second
	oauthDiscoveryMaxReadBytes = 16 << 10
)

// VerifyHostLaunchProxy 对即将注入宿主的代理与回环放行配置做端到端真实探测。
//
// 返回 3 项结果：
//  1. loopback_bypass：验证 OAuth 本地回调（localhost/127.0.0.1/::1）与本地网关均命中 NO_PROXY 直连，且本地网关端口可达；
//  2. proxy_tunnel：经由即将透传的代理端口执行真实 Cloud Code 会话验证（与出站代理「测试连接」同源）；
//  3. oauth_reachability：经由宿主实际出网路径验证 Google OAuth 认证服务可达，避免影响登录。
func VerifyHostLaunchProxy(
	ctx context.Context,
	targets HostLaunchProxyTargets,
	noProxy string,
	gatewayEndpoint string,
	probe OutboundProbe,
) []model.HostLaunchCheckItem {
	return verifyHostLaunchProxy(
		ctx,
		targets,
		noProxy,
		gatewayEndpoint,
		probe,
		oauthDiscoveryProbeURL,
		probeProxyEndpointReachable,
		probeOutboundSession,
		probeOAuthEndpoint,
	)
}

func verifyHostLaunchProxy(
	ctx context.Context,
	targets HostLaunchProxyTargets,
	noProxy string,
	gatewayEndpoint string,
	probe OutboundProbe,
	oauthURL string,
	tcpProbe func(context.Context, string) bool,
	sessionProbe func(context.Context, *url.URL, string, OutboundProbe) outboundProbeOutcome,
	oauthProbe func(context.Context, *url.URL, string) (int64, error),
) []model.HostLaunchCheckItem {
	if ctx == nil {
		ctx = context.Background()
	}
	loopbackCheck := verifyLoopbackAndGatewayCheck(ctx, noProxy, gatewayEndpoint, tcpProbe)

	var (
		proxyCheck model.HostLaunchCheckItem
		oauthCheck model.HostLaunchCheckItem
		wg         sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		proxyCheck = verifyLaunchProxyTunnelCheck(ctx, targets, probe, tcpProbe, sessionProbe)
	}()
	go func() {
		defer wg.Done()
		oauthCheck = verifyLaunchOAuthCheck(ctx, targets, oauthURL, oauthProbe)
	}()
	wg.Wait()

	return []model.HostLaunchCheckItem{loopbackCheck, proxyCheck, oauthCheck}
}

func verifyLoopbackAndGatewayCheck(
	ctx context.Context,
	noProxy string,
	gatewayEndpoint string,
	tcpProbe func(context.Context, string) bool,
) model.HostLaunchCheckItem {
	env := map[string]string{"NO_PROXY": noProxy, "no_proxy": noProxy}
	samples := []string{
		"http://localhost:43123/auth/callback",
		"http://127.0.0.1:43123/auth/callback",
		"http://[::1]:43123/auth/callback",
	}
	trimmedGateway := strings.TrimSpace(gatewayEndpoint)
	if trimmedGateway != "" {
		samples = append(samples, trimmedGateway)
	}
	for _, raw := range samples {
		req, err := http.NewRequest(http.MethodGet, raw, nil)
		if err != nil || !noProxyBypass(req, env) {
			return model.HostLaunchCheckItem{
				ID:      "loopback_bypass",
				Status:  "fail",
				Summary: "本机地址未放行",
				Detail:  fmt.Sprintf("%s 没命中 NO_PROXY，可能会拦住登录回调或本地网关", raw),
			}
		}
	}

	if trimmedGateway != "" {
		if parsed, err := url.Parse(trimmedGateway); err == nil && parsed.Host != "" {
			if tcpProbe != nil && !tcpProbe(ctx, parsed.Host) {
				return model.HostLaunchCheckItem{
					ID:      "loopback_bypass",
					Status:  "warn",
					Summary: "回环已放行 · 网关未启动",
					Detail:  fmt.Sprintf("本机地址不会走代理，但本地网关 %s 目前没在监听", parsed.Host),
				}
			}
			return model.HostLaunchCheckItem{
				ID:      "loopback_bypass",
				Status:  "ok",
				Summary: fmt.Sprintf("已放行 · 网关 %s 在线", parsed.Host),
				Detail:  "localhost、127.0.0.1 和 ::1 都走直连，不会干扰登录回调和本地网关",
			}
		}
	}
	return model.HostLaunchCheckItem{
		ID:      "loopback_bypass",
		Status:  "ok",
		Summary: "本机回环已放行",
		Detail:  "localhost、127.0.0.1 和 ::1 都走直连，不会绕进代理",
	}
}

func verifyLaunchProxyTunnelCheck(
	ctx context.Context,
	targets HostLaunchProxyTargets,
	probe OutboundProbe,
	tcpProbe func(context.Context, string) bool,
	sessionProbe func(context.Context, *url.URL, string, OutboundProbe) outboundProbeOutcome,
) model.HostLaunchCheckItem {
	switch targets.Status {
	case HostLaunchProxyStatusDisabled:
		return model.HostLaunchCheckItem{
			ID:      "proxy_tunnel",
			Status:  "skipped",
			Summary: "未开启透传",
			Detail:  "代理透传已关，启动时不注入代理变量",
		}
	case HostLaunchProxyStatusDirect:
		return model.HostLaunchCheckItem{
			ID:      "proxy_tunnel",
			Status:  "skipped",
			Summary: "当前为直连模式",
			Detail:  "出站代理设成了始终直连，启动时不注入代理变量",
		}
	case HostLaunchProxyStatusExcluded:
		return model.HostLaunchCheckItem{
			ID:      "proxy_tunnel",
			Status:  "skipped",
			Summary: "代理项已手动移除",
			Detail:  "HTTP_PROXY 和 HTTPS_PROXY 都已移除，启动时不注入代理变量",
		}
	case HostLaunchProxyStatusAuthSkipped:
		return model.HostLaunchCheckItem{
			ID:      "proxy_tunnel",
			Status:  "warn",
			Summary: "带密码的代理已跳过",
			Detail:  "手动代理含账号密码，为避免凭据写进环境变量，启动时不会注入",
		}
	case HostLaunchProxyStatusUnavailable:
		return model.HostLaunchCheckItem{
			ID:      "proxy_tunnel",
			Status:  "warn",
			Summary: "没检测到可用 HTTP 代理",
			Detail:  "当前没有连得上的无认证 HTTP 代理，启动时会自动跳过，不会写入死端口",
		}
	}

	primaryRaw := strings.TrimSpace(targets.HTTPSProxyURL)
	if primaryRaw == "" {
		primaryRaw = strings.TrimSpace(targets.HTTPProxyURL)
	}
	proxyURL, err := url.Parse(primaryRaw)
	if err != nil || proxyURL.Host == "" {
		return model.HostLaunchCheckItem{
			ID:      "proxy_tunnel",
			Status:  "fail",
			Summary: "代理地址格式无效",
			Detail:  fmt.Sprintf("解析不了代理地址 %q", primaryRaw),
		}
	}

	// 若 HTTP 与 HTTPS 为不同端口，额外核验 HTTP 端口同样可达。
	if targets.HTTPProxyURL != "" && targets.HTTPProxyURL != primaryRaw {
		if httpParsed, parseErr := url.Parse(targets.HTTPProxyURL); parseErr == nil && httpParsed.Host != "" {
			if tcpProbe != nil && !tcpProbe(ctx, httpParsed.Host) {
				return model.HostLaunchCheckItem{
					ID:      "proxy_tunnel",
					Status:  "fail",
					Summary: fmt.Sprintf("HTTP 代理 %s 连不上", targets.HTTPProxyURL),
					Detail:  "HTTP_PROXY 端口没响应，检查一下代理软件是否开着",
				}
			}
		}
	}

	target := strings.TrimRight(strings.TrimSpace(probe.BaseURL), "/")
	if target == "" {
		target = DefaultCloudCodeBaseURL
	}
	target += outboundProbePath

	outcome := sessionProbe(ctx, proxyURL, target, probe)
	if outcome.err != "" {
		return model.HostLaunchCheckItem{
			ID:        "proxy_tunnel",
			Status:    "fail",
			Summary:   fmt.Sprintf("经 %s 连不上上游", primaryRaw),
			Detail:    outcome.err,
			LatencyMs: outcome.latency,
		}
	}
	if outcome.warning != "" {
		return model.HostLaunchCheckItem{
			ID:        "proxy_tunnel",
			Status:    "ok",
			Summary:   fmt.Sprintf("%s 端口连通", primaryRaw),
			Detail:    outcome.warning,
			LatencyMs: outcome.latency,
		}
	}
	return model.HostLaunchCheckItem{
		ID:        "proxy_tunnel",
		Status:    "ok",
		Summary:   fmt.Sprintf("%s 连通正常", primaryRaw),
		Detail:    "经这个代理访问 Google Cloud Code 返回正常",
		LatencyMs: outcome.latency,
	}
}

func verifyLaunchOAuthCheck(
	ctx context.Context,
	targets HostLaunchProxyTargets,
	oauthURL string,
	oauthProbe func(context.Context, *url.URL, string) (int64, error),
) model.HostLaunchCheckItem {
	var proxyURL *url.URL
	routeLabel := "直连"
	if targets.Status == HostLaunchProxyStatusInjected {
		primaryRaw := strings.TrimSpace(targets.HTTPSProxyURL)
		if primaryRaw == "" {
			primaryRaw = strings.TrimSpace(targets.HTTPProxyURL)
		}
		if parsed, err := url.Parse(primaryRaw); err == nil && parsed.Host != "" {
			proxyURL = parsed
			routeLabel = primaryRaw
		}
	}

	latencyMs, err := oauthProbe(ctx, proxyURL, oauthURL)
	if err != nil {
		failSummary := "直连访问不了"
		if proxyURL != nil {
			failSummary = fmt.Sprintf("经 %s 访问不了", routeLabel)
		}
		return model.HostLaunchCheckItem{
			ID:        "oauth_reachability",
			Status:    "fail",
			Summary:   failSummary,
			Detail:    err.Error(),
			LatencyMs: latencyMs,
		}
	}
	okSummary := "直连可访问"
	if proxyURL != nil {
		okSummary = fmt.Sprintf("经 %s 可访问", routeLabel)
	}
	return model.HostLaunchCheckItem{
		ID:        "oauth_reachability",
		Status:    "ok",
		Summary:   okSummary,
		Detail:    "accounts.google.com 响应正常，账号登录和刷新 Token 没问题",
		LatencyMs: latencyMs,
	}
}

func probeOAuthEndpoint(ctx context.Context, proxyURL *url.URL, targetURL string) (int64, error) {
	probeCtx, cancel := context.WithTimeout(ctx, oauthDiscoveryProbeTimeout)
	defer cancel()

	start := time.Now()
	client := outboundProbeClient(proxyURL)
	client.Timeout = oauthDiscoveryProbeTimeout
	if tr, ok := client.Transport.(*http.Transport); ok {
		defer tr.CloseIdleConnections()
	}

	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return 0, fmt.Errorf("构造认证探测请求失败: %w", err)
	}
	resp, err := client.Do(req)
	latencyMs := time.Since(start).Milliseconds()
	if err != nil {
		return latencyMs, fmt.Errorf("%s", describeOutboundError(err, proxyURL))
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, oauthDiscoveryMaxReadBytes))
	if resp.StatusCode != http.StatusOK {
		return latencyMs, fmt.Errorf("accounts.google.com 返回 HTTP %d", resp.StatusCode)
	}
	if !strings.Contains(string(body), "token_endpoint") {
		return latencyMs, fmt.Errorf("accounts.google.com 返回内容异常，可能被拦截或劫持了")
	}
	return latencyMs, nil
}

// HostLaunchNoProxyPreview 返回与宿主启动一致的必保回环 NO_PROXY 字符串，供只读校验复用。
func HostLaunchNoProxyPreview(existingNoProxy string) string {
	required := []string{"localhost", "127.0.0.1", "::1", "*.local"}
	seen := make(map[string]struct{}, len(required)+4)
	entries := make([]string, 0, len(required)+4)
	add := func(raw string) {
		item := strings.TrimSpace(raw)
		if item == "" {
			return
		}
		lower := strings.ToLower(item)
		if _, ok := seen[lower]; ok {
			return
		}
		seen[lower] = struct{}{}
		entries = append(entries, item)
	}
	for _, r := range required {
		add(r)
	}
	for _, part := range strings.Split(existingNoProxy, ",") {
		add(part)
	}
	return strings.Join(entries, ",")
}

// LookupHostLaunchNoProxyEnv 读取当前进程已有的 NO_PROXY / no_proxy，拼接宿主启动实际使用的回环列表。
func LookupHostLaunchNoProxyEnv() string {
	env := environmentMapForProxy()
	combined := env["NO_PROXY"]
	if extra := env["no_proxy"]; extra != "" {
		if combined != "" {
			combined += "," + extra
		} else {
			combined = extra
		}
	}
	return HostLaunchNoProxyPreview(combined)
}

// ParseHostPortFromEndpoint 提取形如 http://127.0.0.1:8321 的 host:port，解析失败返回空串。
func ParseHostPortFromEndpoint(endpoint string) string {
	parsed, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || parsed.Host == "" {
		return ""
	}
	if _, _, err := net.SplitHostPort(parsed.Host); err != nil {
		return ""
	}
	return parsed.Host
}
