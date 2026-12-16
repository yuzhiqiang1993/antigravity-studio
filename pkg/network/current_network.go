package network

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"golang.org/x/text/language"
)

const (
	CloudflareTraceURL            = "https://www.cloudflare.com/cdn-cgi/trace"
	currentNetworkProbeTimeout    = 6 * time.Second
	maxAnonymousCloudCodeBodySize = 32 << 10
)

var googleAnonymousNotFoundTitle = regexp.MustCompile(`(?is)<title>\s*(?:error\s+)?404[^<]*</title>`)

// CurrentNetworkOptions 控制当前全局出站与 Antigravity 可用性的匿名快速探测。
type CurrentNetworkOptions struct {
	Client          *http.Client
	OutboundConfig  model.OutboundProxyConfig
	GatewayPort     int
	Regions         *AntigravityRegionCache
	AntigravityURL  string
	EgressURL       string
	PublicRegionURL string // 留空时不发起公网 IP 地区探测。
}

// ValidAnonymousCloudCodeResponse 校验未鉴权访问 Google CloudCode 端点时的合法响应形态。
// 防止代理门户劫持页或错误中间件返回的 HTML 被误判为官方服务可达。
func ValidAnonymousCloudCodeResponse(status int, body []byte) bool {
	if status == http.StatusNoContent {
		return len(strings.TrimSpace(string(body))) == 0
	}
	if status < 200 || status >= 500 || status == http.StatusTooManyRequests ||
		(status >= 300 && status != http.StatusBadRequest && status != http.StatusUnauthorized &&
			status != http.StatusForbidden && status != http.StatusNotFound) {
		return false
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(body, &object) == nil && len(object) > 0 {
		if status >= 200 && status < 300 {
			return true
		}
		var rejection struct {
			Code int `json:"code"`
		}
		return json.Unmarshal(object["error"], &rejection) == nil && rejection.Code == status
	}
	lower := strings.ToLower(string(body))
	return status == http.StatusNotFound && googleAnonymousNotFoundTitle.Match(body) &&
		strings.Contains(lower, "google.com") &&
		(strings.Contains(lower, "not found") ||
			strings.Contains(lower, "not be found") ||
			strings.Contains(lower, "that's an error") ||
			strings.Contains(lower, "that’s an error"))
}

// ProbeCurrentNetwork 并发执行匿名快速探测，汇聚 Antigravity 可达性、出口地区与本地网关健康。
func ProbeCurrentNetwork(ctx context.Context, opts CurrentNetworkOptions) model.CurrentNetworkStatus {
	if ctx == nil {
		ctx = context.Background()
	}
	cfg := opts.OutboundConfig
	if cfg.Mode == "" {
		cfg.Mode = model.OutboundProxyModeAuto
	}

	out := model.CurrentNetworkStatus{
		ProxyMode:        cfg.Mode,
		OutboundEndpoint: EffectiveOutboundEndpointLabel(cfg, opts.GatewayPort),
		RegionStatus:     model.RegionStatusUnknown,
	}

	// 严格代理模式下缺少有效代理时，只查本地网关，绝不绕过策略发外网探测。
	if out.OutboundEndpoint == "blocked" {
		gw := probeGateway(ctx, opts.GatewayPort)
		out.GatewayOK = gw.ok()
		if !out.GatewayOK {
			out.GatewayDetail = gw.detail
		}
		out.AntigravityStatus = model.AntigravityBlocked
		out.AntigravityError = strictRouteBlockedReason(cfg)
		out.Status = model.CurrentNetworkUnavailable
		out.CheckedAt = time.Now().UnixMilli()
		return out
	}

	client := opts.Client
	cleanup := func() {}
	if client == nil {
		client, cleanup = newAutoProxyClient(currentNetworkProbeTimeout)
	}
	defer cleanup()

	anonClient := *client
	anonClient.Jar = nil
	anonClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	agURL := strings.TrimSpace(opts.AntigravityURL)
	if agURL == "" {
		agURL = EffectiveCloudCodeBaseURL() + "/"
	}
	egressURL := strings.TrimSpace(opts.EgressURL)
	if egressURL == "" {
		egressURL = defaultGoogleTermsRegionURL
	}

	var (
		agStatus  string
		agLatency int64
		agErr     string
		egress    *model.EgressRegionResult
		regions   model.AntigravityRegions
		gw        checkOutcome
		wg        sync.WaitGroup
	)
	wg.Add(3)
	go func() {
		defer wg.Done()
		agStatus, agLatency, agErr = probeAntigravityEndpoint(ctx, &anonClient, agURL)
	}()
	go func() {
		defer wg.Done()
		egress = detectEgressRegionFromURL(ctx, &anonClient, egressURL)
	}()
	go func() {
		defer wg.Done()
		gw = probeGateway(ctx, opts.GatewayPort)
	}()
	if opts.PublicRegionURL != "" {
		wg.Go(func() { out.PublicRegionCode = probePublicRegion(ctx, &anonClient, opts.PublicRegionURL) })
	}
	if opts.Regions != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			regions = opts.Regions.Get(ctx, &anonClient, false)
		}()
	}
	wg.Wait()

	out.AntigravityStatus = agStatus
	out.AntigravityLatencyMs = agLatency
	out.AntigravityError = agErr
	out.Egress = egress
	out.GatewayOK = gw.ok()
	if !out.GatewayOK {
		out.GatewayDetail = gw.detail
	}
	if egress != nil && egress.Error == "" {
		out.RegionStatus = MatchAntigravityRegion(egress.RegionCode, egress.CountryName, regions.Countries)
	}
	out.Status = concludeCurrentNetworkStatus(out)
	out.CheckedAt = time.Now().UnixMilli()
	return out
}

// 只接受带公网地址的 Cloudflare Trace 结果。地址仅用于校验，不进入日志或 IPC。
func probePublicRegion(ctx context.Context, client *http.Client, target string) string {
	ctx, cancel := context.WithTimeout(ctx, currentNetworkProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return ""
	}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	const maxBytes = 4096
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil || len(body) > maxBytes {
		return ""
	}
	var ip netip.Addr
	var code string
	for line := range strings.SplitSeq(string(body), "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		switch key {
		case "ip":
			ip, _ = netip.ParseAddr(value)
		case "loc":
			code = value
		}
	}
	region, err := language.ParseRegion(code)
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || len(code) != 2 || err != nil || !region.IsCountry() {
		return ""
	}
	return region.String()
}

func probeAntigravityEndpoint(ctx context.Context, client *http.Client, targetURL string) (string, int64, string) {
	probeCtx, cancel := context.WithTimeout(ctx, currentNetworkProbeTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return model.AntigravityUnreachable, 0, summarizeProbeError(err)
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("User-Agent", "Mozilla/5.0 AntigravityStudio-NetworkCheck")

	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		if isTLSCertificateError(err) {
			return model.AntigravityCertificate, latency, summarizeProbeError(err)
		}
		return model.AntigravityUnreachable, latency, summarizeProbeError(err)
	}
	defer resp.Body.Close()

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxAnonymousCloudCodeBodySize+1))
	latency = time.Since(start).Milliseconds()
	if resp.StatusCode == http.StatusTooManyRequests {
		return model.AntigravityRateLimited, latency, "HTTP 429"
	}
	if readErr != nil {
		return model.AntigravityUnreachable, latency, summarizeProbeError(readErr)
	}
	if len(body) > maxAnonymousCloudCodeBodySize || !ValidAnonymousCloudCodeResponse(resp.StatusCode, body) {
		return model.AntigravityUnreachable, latency, http.StatusText(resp.StatusCode)
	}
	return model.AntigravityReachable, latency, ""
}

func isTLSCertificateError(err error) bool {
	if err == nil {
		return false
	}
	var unknownAuth x509.UnknownAuthorityError
	var hostErr x509.HostnameError
	var invalidErr x509.CertificateInvalidError
	var sysRootsErr x509.SystemRootsError
	if errors.As(err, &unknownAuth) || errors.As(err, &hostErr) ||
		errors.As(err, &invalidErr) || errors.As(err, &sysRootsErr) {
		return true
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "x509:") || strings.Contains(lower, "certificate")
}

func concludeCurrentNetworkStatus(out model.CurrentNetworkStatus) string {
	if !out.GatewayOK {
		return model.CurrentNetworkUnavailable
	}
	switch out.AntigravityStatus {
	case model.AntigravityBlocked, model.AntigravityCertificate, model.AntigravityUnreachable:
		return model.CurrentNetworkUnavailable
	case model.AntigravityRateLimited:
		return model.CurrentNetworkDegraded
	}
	if out.PublicRegionCode != "" && out.Egress != nil && out.Egress.RegionCode != "" && out.Egress.RegionCode != out.PublicRegionCode {
		return model.CurrentNetworkRegionMismatch
	}
	switch out.RegionStatus {
	case model.RegionStatusUnlisted:
		return model.CurrentNetworkRestricted
	case model.RegionStatusListed:
		return model.CurrentNetworkAvailable
	default:
		return model.CurrentNetworkDegraded
	}
}
