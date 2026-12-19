package network

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 网络体检：分层探测 + 规则判定。
//
// 存在的理由是一个真实故障：系统 DNS 解析被本机网络代理（NetworkExtension
// 的 DNS proxy）拦截时，系统解析超时而直连 DNS 服务器正常。只看单条路径无法
// 得出这个结论，所以 system_dns 与 direct_dns 必须分开测。
const (
	diagnosisDNSTarget      = "www.googleapis.com"
	diagnosisTLSTarget      = DefaultCloudCodeHost + ":443"
	diagnosisProbeTimeout   = 4 * time.Second
	diagnosisGatewayTimeout = 2 * time.Second
	diagnosisDetailLimit    = 160
)

// 体检命中的规则 ID，与前端 i18n 一一对应。
const (
	IssueSystemDNSIntercepted = "system_dns_intercepted"
	IssueDNSMisconfigured     = "dns_misconfigured"
	IssueProxyReady           = "proxy_ready"
	IssueProxyRateLimited     = "proxy_rate_limited"
	IssueProxyUnreachable     = "proxy_unreachable"
	IssueNeedsProxy           = "needs_proxy"
	IssueNoOutbound           = "no_outbound"
	IssueGatewayDown          = "gateway_down"
)

// DiagnosisOptions 是体检的输入。
type DiagnosisOptions struct {
	// GatewayPort 是 Studio 本地网关端口，0 表示尚未启动。
	GatewayPort int
	// ProxiesConfigured 表示用户已配置出站代理，用于区分「需要代理」与「完全出不去」。
	ProxiesConfigured bool
	// ProxyClient 可选：走当前生效出站代理的匿名客户端，用于验证代理访问 Antigravity 是否正常。
	ProxyClient *http.Client
	// AntigravityURL 可选：覆盖官方端点地址（测试用）。
	AntigravityURL string
}

type checkOutcome struct {
	status  string
	latency time.Duration
	detail  string
}

func (o checkOutcome) failed() bool { return o.status == model.NetworkCheckFail }
func (o checkOutcome) ok() bool     { return o.status == model.NetworkCheckOK }

func (o checkOutcome) check(id string) model.NetworkCheck {
	return model.NetworkCheck{ID: id, Status: o.status, LatencyMs: o.latency.Milliseconds(), Detail: o.detail}
}

type probeSet struct {
	systemDNS     checkOutcome
	directDNS     checkOutcome
	directTLS     checkOutcome
	proxyOutbound checkOutcome
	gateway       checkOutcome
}

// Diagnose 执行一次网络体检，返回结论与全部探测明细。
func Diagnose(ctx context.Context, opts DiagnosisOptions) model.NetworkDiagnosis {
	var probes probeSet
	var wg sync.WaitGroup
	wg.Add(4)
	go func() { defer wg.Done(); probes.systemDNS = probeSystemDNS(ctx) }()
	go func() { defer wg.Done(); probes.directDNS = probeDirectDNS(ctx) }()
	go func() { defer wg.Done(); probes.directTLS = probeDirectTLS(ctx) }()
	go func() { defer wg.Done(); probes.gateway = probeGateway(ctx, opts.GatewayPort) }()
	if opts.ProxiesConfigured && opts.ProxyClient != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			probes.proxyOutbound = probeProxyOutbound(ctx, opts.ProxyClient, opts.AntigravityURL)
		}()
	}
	wg.Wait()
	return conclude(probes, opts.ProxiesConfigured, time.Now().UnixMilli())
}

// conclude 是纯判定逻辑：给定各层结果，得出唯一结论。
func conclude(probes probeSet, proxiesConfigured bool, now int64) model.NetworkDiagnosis {
	checks := []model.NetworkCheck{
		probes.systemDNS.check("system_dns"),
		probes.directDNS.check("direct_dns"),
		probes.directTLS.check("direct_tls"),
	}
	hasProxyProbe := probes.proxyOutbound.status != ""
	if hasProxyProbe {
		checks = append(checks, probes.proxyOutbound.check("proxy_outbound"))
	}
	checks = append(checks, probes.gateway.check("gateway"))

	diag := model.NetworkDiagnosis{
		Status:    model.NetworkCheckOK,
		Checks:    checks,
		CheckedAt: now,
	}

	switch {
	// 系统解析失败但直连 DNS 正常：解析请求被本机代理/过滤器拦掉了。
	case probes.systemDNS.failed() && probes.directDNS.ok():
		diag.Issue, diag.Status = IssueSystemDNSIntercepted, model.NetworkCheckFail
	// 系统解析失败、直连 DNS 也不可用，但直连 HTTPS 或代理能通：DNS 配置本身坏了。
	case probes.systemDNS.failed() && (probes.directTLS.ok() || probes.proxyOutbound.ok()):
		diag.Issue, diag.Status = IssueDNSMisconfigured, model.NetworkCheckFail
	// 直连出不去但已配代理且实测代理访问 Antigravity 正常：优先检查本地网关，均通则为健康代理环境。
	case probes.directTLS.failed() && proxiesConfigured && hasProxyProbe && probes.proxyOutbound.ok():
		if probes.gateway.failed() {
			diag.Issue, diag.Status = IssueGatewayDown, model.NetworkCheckFail
		} else {
			diag.Issue, diag.Status = IssueProxyReady, model.NetworkCheckOK
		}
	// 直连出不去且代理被限流（HTTP 429）。
	case probes.directTLS.failed() && proxiesConfigured && hasProxyProbe && probes.proxyOutbound.status == model.NetworkCheckWarn:
		diag.Issue, diag.Status = IssueProxyRateLimited, model.NetworkCheckWarn
	// 直连出不去且实测出站代理同样不可达。
	case probes.directTLS.failed() && proxiesConfigured && hasProxyProbe && probes.proxyOutbound.failed():
		diag.Issue, diag.Status = IssueProxyUnreachable, model.NetworkCheckFail
	// 直连出不去且已配代理（未提供代理实测结果时兜底提示）。
	case probes.directTLS.failed() && proxiesConfigured:
		diag.Issue, diag.Status = IssueNeedsProxy, model.NetworkCheckWarn
	// 直连出不去又没配代理：需要用户介入。
	case probes.directTLS.failed():
		diag.Issue, diag.Status = IssueNoOutbound, model.NetworkCheckFail
	// 直连可用但已配的出站代理自身不可达或被限流（运行时会走该代理）。
	case proxiesConfigured && hasProxyProbe && probes.proxyOutbound.failed():
		diag.Issue, diag.Status = IssueProxyUnreachable, model.NetworkCheckFail
	case proxiesConfigured && hasProxyProbe && probes.proxyOutbound.status == model.NetworkCheckWarn:
		diag.Issue, diag.Status = IssueProxyRateLimited, model.NetworkCheckWarn
	// 外网都正常但本地网关不可用：问题在 Studio 自身。
	case probes.gateway.failed():
		diag.Issue, diag.Status = IssueGatewayDown, model.NetworkCheckFail
	}
	return diag
}

// probeProxyOutbound 通过当前生效出站代理匿名探测官方 Antigravity 端点（不带账号凭据）。
func probeProxyOutbound(ctx context.Context, client *http.Client, targetURL string) checkOutcome {
	anonClient := *client
	anonClient.Jar = nil
	anonClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	target := strings.TrimSpace(targetURL)
	if target == "" {
		target = EffectiveCloudCodeBaseURL() + "/"
	}
	status, latencyMs, errDetail := probeAntigravityEndpoint(ctx, &anonClient, target)
	latency := time.Duration(latencyMs) * time.Millisecond
	switch status {
	case model.AntigravityReachable:
		return checkOutcome{status: model.NetworkCheckOK, latency: latency}
	case model.AntigravityRateLimited:
		return checkOutcome{status: model.NetworkCheckWarn, latency: latency, detail: errDetail}
	default:
		return checkOutcome{status: model.NetworkCheckFail, latency: latency, detail: errDetail}
	}
}

// probeSystemDNS 走操作系统解析守护（macOS 为 mDNSResponder）。
//
// 无 cgo 构建下 net.DefaultResolver 会绕过系统解析守护直接查询 resolv.conf 里的
// 服务器，恰好测不到「解析守护被拦截」这类故障，因此 macOS 显式使用 dscacheutil。
func probeSystemDNS(ctx context.Context) checkOutcome {
	ctx, cancel := context.WithTimeout(ctx, diagnosisProbeTimeout)
	defer cancel()
	start := time.Now()

	if runtime.GOOS == "darwin" {
		out, err := exec.CommandContext(ctx, "/usr/bin/dscacheutil", "-q", "host", "-a", "name", diagnosisDNSTarget).Output()
		latency := time.Since(start)
		if err != nil {
			return checkOutcome{status: model.NetworkCheckFail, latency: latency, detail: summarizeProbeError(err)}
		}
		if !strings.Contains(string(out), "ip_address:") && !strings.Contains(string(out), "ipv6_address:") {
			return checkOutcome{status: model.NetworkCheckFail, latency: latency, detail: "系统解析未返回地址"}
		}
		return checkOutcome{status: model.NetworkCheckOK, latency: latency}
	}

	_, err := net.DefaultResolver.LookupHost(ctx, diagnosisDNSTarget)
	latency := time.Since(start)
	if err != nil {
		return checkOutcome{status: model.NetworkCheckFail, latency: latency, detail: summarizeProbeError(err)}
	}
	return checkOutcome{status: model.NetworkCheckOK, latency: latency}
}

// probeDirectDNS 绕过系统解析守护，直接向配置的 DNS 服务器查询。
func probeDirectDNS(ctx context.Context) checkOutcome {
	server := configuredDNSServer()
	if server == "" {
		return checkOutcome{status: model.NetworkCheckSkip, detail: "未找到可用的 DNS 服务器配置"}
	}
	ctx, cancel := context.WithTimeout(ctx, diagnosisProbeTimeout)
	defer cancel()
	start := time.Now()

	resolver := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "udp", server)
		},
	}
	_, err := resolver.LookupHost(ctx, diagnosisDNSTarget)
	latency := time.Since(start)
	if err != nil {
		return checkOutcome{status: model.NetworkCheckFail, latency: latency, detail: summarizeProbeError(err)}
	}
	return checkOutcome{status: model.NetworkCheckOK, latency: latency}
}

// probeDirectTLS 不走任何代理，直连官方端点完成 TLS 握手。
func probeDirectTLS(ctx context.Context) checkOutcome {
	ctx, cancel := context.WithTimeout(ctx, diagnosisProbeTimeout)
	defer cancel()
	start := time.Now()

	host, _, err := net.SplitHostPort(diagnosisTLSTarget)
	if err != nil {
		return checkOutcome{status: model.NetworkCheckSkip, detail: err.Error()}
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", diagnosisTLSTarget)
	if err != nil {
		return checkOutcome{status: model.NetworkCheckFail, latency: time.Since(start), detail: summarizeProbeError(err)}
	}
	defer conn.Close()

	tlsConn := tls.Client(conn, &tls.Config{ServerName: host})
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		return checkOutcome{status: model.NetworkCheckFail, latency: time.Since(start), detail: summarizeProbeError(err)}
	}
	return checkOutcome{status: model.NetworkCheckOK, latency: time.Since(start)}
}

// probeGateway 检查本地网关是否在监听并能响应 /health。
func probeGateway(ctx context.Context, port int) checkOutcome {
	if port <= 0 {
		return checkOutcome{status: model.NetworkCheckFail, detail: "网关端口未就绪"}
	}
	ctx, cancel := context.WithTimeout(ctx, diagnosisGatewayTimeout)
	defer cancel()
	start := time.Now()

	client := &http.Client{
		Timeout:   diagnosisGatewayTimeout,
		Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, model.LoopbackHTTPURL(port)+model.GatewayHealthPath, nil)
	if err != nil {
		return checkOutcome{status: model.NetworkCheckFail, detail: err.Error()}
	}
	resp, err := client.Do(req)
	if err != nil {
		return checkOutcome{status: model.NetworkCheckFail, latency: time.Since(start), detail: summarizeProbeError(err)}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, model.GatewayHealthBodyBytes))
	latency := time.Since(start)
	if resp.StatusCode != http.StatusOK {
		return checkOutcome{status: model.NetworkCheckFail, latency: latency, detail: fmt.Sprintf("HTTP %d", resp.StatusCode)}
	}
	if !strings.Contains(string(body), `"status":"ok"`) {
		return checkOutcome{status: model.NetworkCheckWarn, latency: latency, detail: "健康检查响应异常"}
	}
	return checkOutcome{status: model.NetworkCheckOK, latency: latency}
}

// configuredDNSServer 从系统 resolver 配置中取第一个 DNS 服务器。
func configuredDNSServer() string {
	data, err := os.ReadFile("/etc/resolv.conf")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "nameserver" {
			server := strings.TrimSpace(fields[1])
			if ip := net.ParseIP(server); ip != nil {
				return net.JoinHostPort(server, "53")
			}
		}
	}
	return ""
}

// summarizeProbeError 保留可核对的原因，去掉可能很长的下层包装。
func summarizeProbeError(err error) string {
	text := strings.TrimSpace(err.Error())
	if len(text) > diagnosisDetailLimit {
		text = text[:diagnosisDetailLimit] + "…"
	}
	return text
}
