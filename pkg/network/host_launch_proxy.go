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

	var httpCandidates, httpsCandidates []model.NetworkProxyEndpoint
	switch cfg.Mode {
	case model.OutboundProxyModeManual:
		if cfg.Protocol == model.OutboundProxyProtocolHTTP && strings.TrimSpace(cfg.Host) != "" && cfg.Port >= 1 && cfg.Port <= 65535 {
			ep := model.NetworkProxyEndpoint{Protocol: model.OutboundProxyProtocolHTTP, Host: strings.TrimSpace(cfg.Host), Port: cfg.Port}
			httpCandidates = append(httpCandidates, ep)
			httpsCandidates = append(httpsCandidates, ep)
		}
	case model.OutboundProxyModeSystem:
		if nativeProvider != nil {
			native := nativeProvider()
			if native.httpEndpoint != nil {
				httpCandidates = append(httpCandidates, *native.httpEndpoint)
			}
			if native.httpsEndpoint != nil {
				httpsCandidates = append(httpsCandidates, *native.httpsEndpoint)
			}
		}
	default: // auto：优先实时原生系统代理，无系统代理时回退实时环境代理（遵守 NO_PROXY 与无认证约束）
		if nativeProvider != nil {
			native := nativeProvider()
			if native.httpEndpoint != nil {
				httpCandidates = append(httpCandidates, *native.httpEndpoint)
			}
			if native.httpsEndpoint != nil {
				httpsCandidates = append(httpsCandidates, *native.httpsEndpoint)
			}
		}
		if len(httpCandidates) == 0 && len(httpsCandidates) == 0 {
			req, _ := http.NewRequest(http.MethodGet, DefaultCloudCodeBaseURL, nil)
			if !noProxyBypass(req, environment) {
				if ep := parseEnvHTTPProxy(environment, "HTTP_PROXY", "http_proxy"); ep != nil {
					httpCandidates = append(httpCandidates, *ep)
				}
				if ep := parseEnvHTTPProxy(environment, "HTTPS_PROXY", "https_proxy"); ep != nil {
					httpsCandidates = append(httpsCandidates, *ep)
				}
			}
		}
	}

	probeCache := map[string]bool{}
	pickReachable := func(candidates []model.NetworkProxyEndpoint) string {
		for _, ep := range candidates {
			if ep.Protocol != model.OutboundProxyProtocolHTTP {
				continue
			}
			host := strings.TrimSpace(ep.Host)
			if host == "" || ep.Port < 1 || ep.Port > 65535 || isSelfProxy(ep, actualProxyPort) {
				continue
			}
			addr := net.JoinHostPort(host, strconv.Itoa(ep.Port))
			ok, seen := probeCache[addr]
			if !seen {
				ok = dialProbe(ctx, addr)
				probeCache[addr] = ok
			}
			if ok {
				return "http://" + addr
			}
		}
		return ""
	}

	httpURL := pickReachable(httpCandidates)
	httpsURL := pickReachable(httpsCandidates)
	if httpURL == "" && httpsURL == "" {
		return HostLaunchProxyTargets{Status: HostLaunchProxyStatusUnavailable}
	}
	return HostLaunchProxyTargets{
		HTTPProxyURL:  httpURL,
		HTTPSProxyURL: httpsURL,
		Status:        HostLaunchProxyStatusInjected,
	}
}

func detectNativeLaunchProxyEndpoints() nativeLaunchProxyEndpoints {
	switch runtime.GOOS {
	case "darwin":
		return parseMacLaunchProxyEndpoints(runProxyCommand("/usr/sbin/scutil", "--proxy"))
	case "windows":
		return parseWindowsLaunchProxyEndpoints(runProxyCommand("reg", "query", `HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`))
	case "linux":
		return parseLinuxLaunchProxyEndpoints(runProxyCommand("gsettings", "list-recursively", "org.gnome.system.proxy"))
	default:
		return nativeLaunchProxyEndpoints{}
	}
}

func parseMacLaunchProxyEndpoints(output string) nativeLaunchProxyEndpoints {
	values := map[string]string{}
	for _, line := range strings.Split(output, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if ok {
			values[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	readHTTP := func(enableKey, hostKey, portKey string) *model.NetworkProxyEndpoint {
		if values[enableKey] != "1" {
			return nil
		}
		host := strings.TrimSpace(values[hostKey])
		port, err := strconv.Atoi(values[portKey])
		if err != nil || host == "" || port < 1 || port > 65535 {
			return nil
		}
		return &model.NetworkProxyEndpoint{Protocol: model.OutboundProxyProtocolHTTP, Host: host, Port: port}
	}
	return nativeLaunchProxyEndpoints{
		httpEndpoint:  readHTTP("HTTPEnable", "HTTPProxy", "HTTPPort"),
		httpsEndpoint: readHTTP("HTTPSEnable", "HTTPSProxy", "HTTPSPort"),
	}
}

func parseWindowsLaunchProxyEndpoints(output string) nativeLaunchProxyEndpoints {
	values := parseWindowsRegValues(output)
	if values["ProxyEnable"] != "0x1" && values["ProxyEnable"] != "1" {
		return nativeLaunchProxyEndpoints{}
	}
	raw := strings.TrimSpace(values["ProxyServer"])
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
	if strings.TrimSpace(output) == "" {
		return nativeLaunchProxyEndpoints{}
	}
	values := map[string]string{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 3 {
			continue
		}
		key := fields[0] + " " + fields[1]
		values[key] = strings.TrimSpace(strings.Trim(strings.Join(fields[2:], " "), "'\""))
	}
	if values["org.gnome.system.proxy mode"] != "manual" {
		return nativeLaunchProxyEndpoints{}
	}
	readSchema := func(schema string) *model.NetworkProxyEndpoint {
		host := strings.TrimSpace(values[schema+" host"])
		port, err := strconv.Atoi(values[schema+" port"])
		if err != nil || host == "" || port < 1 || port > 65535 {
			return nil
		}
		return &model.NetworkProxyEndpoint{Protocol: model.OutboundProxyProtocolHTTP, Host: host, Port: port}
	}
	return nativeLaunchProxyEndpoints{
		httpEndpoint:  readSchema("org.gnome.system.proxy.http"),
		httpsEndpoint: readSchema("org.gnome.system.proxy.https"),
	}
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
