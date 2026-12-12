package network

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	hostLaunchProxyProbeTimeout = 150 * time.Millisecond

	HostLaunchProxyStatusInjected    = "injected"
	HostLaunchProxyStatusDisabled    = "disabled"
	HostLaunchProxyStatusDirect      = "direct"
	HostLaunchProxyStatusAuthSkipped = "auth_skipped"
	HostLaunchProxyStatusUnavailable = "unavailable"
	HostLaunchProxyStatusExcluded    = "excluded"
)

// ApplyHostLaunchProxyExclusions 按用户的单项排除规则过滤即将透传的 HTTP / HTTPS 代理地址。
func ApplyHostLaunchProxyExclusions(targets HostLaunchProxyTargets, excludeHTTP, excludeHTTPS bool) HostLaunchProxyTargets {
	if targets.Status != HostLaunchProxyStatusInjected {
		return targets
	}
	if excludeHTTP {
		targets.HTTPProxyURL = ""
	}
	if excludeHTTPS {
		targets.HTTPSProxyURL = ""
	}
	if strings.TrimSpace(targets.HTTPProxyURL) == "" && strings.TrimSpace(targets.HTTPSProxyURL) == "" {
		targets.Status = HostLaunchProxyStatusExcluded
	}
	return targets
}

// HostLaunchProxyTargets 表示按协议真实解析并探活通过的宿主启动代理地址。
// HTTP 与 HTTPS 分别解析，兼容 Surge / v2rayN / 企业代理等分端口或单协议开启场景。
type HostLaunchProxyTargets struct {
	HTTPProxyURL  string
	HTTPSProxyURL string
	Status        string
}

type nativeLaunchProxyEndpoints struct {
	httpEndpoint  *model.NetworkProxyEndpoint
	httpsEndpoint *model.NetworkProxyEndpoint
}

// ResolveHostLaunchProxyTargets 实时解析并探活当前可透传给宿主的 HTTP / HTTPS 代理地址。
//
// 安全防线：
//  1. 直连模式（direct）直接跳过；
//  2. 带账号密码的手动代理或环境代理直接跳过，避免暴露凭据或触发 407；
//  3. auto / system 模式直接读取本机实时系统代理（绝不回退到默认配置端口，也不使用 http.ProxyFromEnvironment 旧缓存）；
//  4. 仅选用非自环的标准 HTTP 代理端口（跳过 socks5/ftp），并对 HTTP / HTTPS 独立执行快速 TCP 探活。
func ResolveHostLaunchProxyTargets(ctx context.Context, cfg model.OutboundProxyConfig, actualProxyPort int) HostLaunchProxyTargets {
	return resolveHostLaunchProxyTargets(
		ctx,
		cfg,
		environmentMapForProxy(),
		actualProxyPort,
		detectNativeLaunchProxyEndpoints,
		probeProxyEndpointReachable,
	)
}

func resolveHostLaunchProxyTargets(
	ctx context.Context,
	cfg model.OutboundProxyConfig,
	environment map[string]string,
	actualProxyPort int,
	nativeProvider func() nativeLaunchProxyEndpoints,
	dialProbe func(context.Context, string) bool,
) HostLaunchProxyTargets {
	if cfg.Mode == model.OutboundProxyModeDirect {
		return HostLaunchProxyTargets{Status: HostLaunchProxyStatusDirect}
	}
	if cfg.Mode == model.OutboundProxyModeManual && hasProxyAuth(cfg.Auth) {
		return HostLaunchProxyTargets{Status: HostLaunchProxyStatusAuthSkipped}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return HostLaunchProxyTargets{Status: HostLaunchProxyStatusUnavailable}
	}
	if dialProbe == nil {
		dialProbe = probeProxyEndpointReachable
	}

	candidates := hostLaunchProxyCandidates(cfg, environment, nativeProvider)
	probeCache := map[string]bool{}
	pickReachable := func(ep *model.NetworkProxyEndpoint) string {
		if ep == nil || ep.Protocol != model.OutboundProxyProtocolHTTP {
			return ""
		}
		host := strings.TrimSpace(ep.Host)
		if host == "" || ep.Port < 1 || ep.Port > 65535 || isSelfProxy(*ep, actualProxyPort) {
			return ""
		}
		addr := net.JoinHostPort(host, strconv.Itoa(ep.Port))
		ok, seen := probeCache[addr]
		if !seen {
			ok = dialProbe(ctx, addr)
			probeCache[addr] = ok
		}
		if !ok {
			return ""
		}
		return "http://" + addr
	}

	httpURL := pickReachable(candidates.httpEndpoint)
	httpsURL := pickReachable(candidates.httpsEndpoint)
	if httpURL == "" && httpsURL == "" {
		return HostLaunchProxyTargets{Status: HostLaunchProxyStatusUnavailable}
	}
	return HostLaunchProxyTargets{
		HTTPProxyURL:  httpURL,
		HTTPSProxyURL: httpsURL,
		Status:        HostLaunchProxyStatusInjected,
	}
}

// 每种协议至多一个候选。auto 仅在两个系统端点都缺失时回退环境变量，探活失败不切换来源。
func hostLaunchProxyCandidates(
	cfg model.OutboundProxyConfig,
	environment map[string]string,
	nativeProvider func() nativeLaunchProxyEndpoints,
) nativeLaunchProxyEndpoints {
	if cfg.Mode == model.OutboundProxyModeManual {
		ep := &model.NetworkProxyEndpoint{Protocol: cfg.Protocol, Host: cfg.Host, Port: cfg.Port}
		return nativeLaunchProxyEndpoints{httpEndpoint: ep, httpsEndpoint: ep}
	}
	var native nativeLaunchProxyEndpoints
	if nativeProvider != nil {
		native = nativeProvider()
	}
	if cfg.Mode == model.OutboundProxyModeSystem || native.httpEndpoint != nil || native.httpsEndpoint != nil {
		return native
	}
	req, _ := http.NewRequest(http.MethodGet, DefaultCloudCodeBaseURL, nil)
	if noProxyBypass(req, environment) {
		return nativeLaunchProxyEndpoints{}
	}
	return nativeLaunchProxyEndpoints{
		httpEndpoint:  parseEnvHTTPProxy(environment, "HTTP_PROXY", "http_proxy"),
		httpsEndpoint: parseEnvHTTPProxy(environment, "HTTPS_PROXY", "https_proxy"),
	}
}

func detectNativeLaunchProxyEndpoints() nativeLaunchProxyEndpoints {
	switch runtime.GOOS {
	case "darwin":
		return parseMacLaunchProxyEndpoints(nativeProxyCommandOutput())
	case "windows":
		return parseWindowsLaunchProxyEndpoints(nativeProxyCommandOutput())
	case "linux":
		return parseLinuxLaunchProxyEndpoints(nativeProxyCommandOutput())
	default:
		return nativeLaunchProxyEndpoints{}
	}
}

func parseMacLaunchProxyEndpoints(output string) nativeLaunchProxyEndpoints {
	return parseMacProxySettings(output).launch
}

func parseWindowsLaunchProxyEndpoints(output string) nativeLaunchProxyEndpoints {
	raw := windowsProxyServer(output)
	if raw == "" {
		return nativeLaunchProxyEndpoints{}
	}
	if !strings.Contains(raw, "=") {
		ep := parseWindowsProxyValue(raw, model.OutboundProxyProtocolHTTP)
		if ep == nil || ep.Protocol != model.OutboundProxyProtocolHTTP {
			return nativeLaunchProxyEndpoints{}
		}
		copyEp := *ep
		return nativeLaunchProxyEndpoints{httpEndpoint: ep, httpsEndpoint: &copyEp}
	}
	var out nativeLaunchProxyEndpoints
	for _, part := range strings.Split(raw, ";") {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "http":
			if ep := parseWindowsProxyValue(value, model.OutboundProxyProtocolHTTP); ep != nil && ep.Protocol == model.OutboundProxyProtocolHTTP {
				out.httpEndpoint = ep
			}
		case "https":
			if ep := parseWindowsProxyValue(value, model.OutboundProxyProtocolHTTP); ep != nil && ep.Protocol == model.OutboundProxyProtocolHTTP {
				out.httpsEndpoint = ep
			}
		}
	}
	return out
}

func parseLinuxLaunchProxyEndpoints(output string) nativeLaunchProxyEndpoints {
	if settings := parseLinuxProxySettings(output); settings != nil {
		return settings.launch
	}
	return nativeLaunchProxyEndpoints{}
}

func parseEnvHTTPProxy(environment map[string]string, keys ...string) *model.NetworkProxyEndpoint {
	for _, key := range keys {
		raw := strings.TrimSpace(environment[key])
		if raw == "" {
			continue
		}
		if !strings.Contains(raw, "://") {
			raw = "http://" + raw
		}
		parsed, err := url.Parse(raw)
		if err != nil || parsed.User != nil {
			continue
		}
		lowerScheme := strings.ToLower(parsed.Scheme)
		if lowerScheme != "http" && lowerScheme != "https" {
			continue
		}
		host := strings.TrimSpace(parsed.Hostname())
		if host == "" {
			continue
		}
		portText := parsed.Port()
		if portText == "" {
			portText = "8080"
		}
		port, err := strconv.Atoi(portText)
		if err != nil || port < 1 || port > 65535 {
			continue
		}
		return &model.NetworkProxyEndpoint{Protocol: model.OutboundProxyProtocolHTTP, Host: host, Port: port}
	}
	return nil
}

func hasProxyAuth(auth *model.ProxyAuth) bool {
	if auth == nil {
		return false
	}
	return strings.TrimSpace(auth.Username) != "" || strings.TrimSpace(auth.Password) != ""
}

func probeProxyEndpointReachable(ctx context.Context, addr string) bool {
	probeCtx, cancel := context.WithTimeout(ctx, hostLaunchProxyProbeTimeout)
	defer cancel()
	conn, err := (&net.Dialer{Timeout: hostLaunchProxyProbeTimeout}).DialContext(probeCtx, "tcp", addr)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}
