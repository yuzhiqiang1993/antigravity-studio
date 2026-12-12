package nodecheck

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

const (
	exitURL        = "https://api64.ipify.org/"
	transferURL    = "https://speed.cloudflare.com/__down?bytes=2097152"
	transferBytes  = 2 << 20
	probeRounds    = 10
	transferRounds = 2

	// 建连、握手、短请求与完整传输的时限分别生效。
	probeDialTimeout      = 5 * time.Second
	probeHandshakeTimeout = 5 * time.Second
	probeHeaderTimeout    = 5 * time.Second
	probeQuickTimeout     = 5 * time.Second
	probeRequestTimeout   = 15 * time.Second
	probeIdleTimeout      = 15 * time.Second
	probeTCPKeepAlive     = 15 * time.Second

	maxReachBodyBytes = 32 << 10
	maxExitBodyBytes  = 64
)

var reachURLs = [...]string{network.DefaultCloudCodeBaseURL + "/", "https://cloudcode-pa.googleapis.com/"}

// Probe has no account or token dependency. Its connection pool belongs to one fixed local route.
type Probe struct {
	client          *http.Client
	transport       *http.Transport
	cancel          context.CancelFunc
	auxiliaryStatus string
}

func NewProbe(endpoint string, gatewayPort int) (*Probe, error) {
	u, err := url.Parse(endpoint)
	if err != nil || !validProbeProxy(u, gatewayPort) {
		return nil, errors.New("invalid_local_proxy")
	}
	p := anonymousProbe()
	p.transport.Proxy = http.ProxyURL(u)
	p.transport.DialContext = (&net.Dialer{Timeout: probeDialTimeout, KeepAlive: probeTCPKeepAlive}).DialContext
	return p, nil
}

func newNodeProbe(ctx context.Context, node Node, gateway int, directAllowed func() bool) (*Probe, error) {
	if node.Endpoint != "" {
		return NewProbe(node.Endpoint, gateway)
	}
	if node.dial == nil {
		return nil, errors.New("missing node route")
	}
	p := anonymousProbe()
	if node.Protocol == "direct" {
		if directAllowed == nil || !directAllowed() {
			return nil, errors.New("direct_blocked")
		}
		p.client.Transport = anonymousTransport{next: p.transport, directAllowed: directAllowed}
	}
	// net/http 可在请求取消后继续尝试拨号。把它绑定到本次候选的生命周期。
	life, cancel := context.WithCancel(ctx)
	p.cancel = cancel
	p.transport.DialContext = func(parent context.Context, network, target string) (net.Conn, error) {
		dialCtx, stop := context.WithTimeout(parent, probeDialTimeout)
		defer stop()
		if life.Err() != nil {
			return nil, life.Err()
		}
		unbind := context.AfterFunc(life, stop)
		defer unbind()
		return node.dial(dialCtx, network, target)
	}
	return p, nil
}

func anonymousProbe() *Probe {
	tr := &http.Transport{
		TLSHandshakeTimeout:   probeHandshakeTimeout,
		ResponseHeaderTimeout: probeHeaderTimeout,
		ForceAttemptHTTP2:     true,
		DisableCompression:    true,
		MaxConnsPerHost:       1,
		IdleConnTimeout:       probeIdleTimeout,
	}
	return &Probe{transport: tr, client: &http.Client{
		Transport: anonymousTransport{next: tr}, Timeout: probeRequestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func validProbeProxy(u *url.URL, gatewayPort int) bool {
	if u == nil || (u.Scheme != "http" && u.Scheme != "socks5") || u.Opaque != "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 || port == gatewayPort || ip == nil || !ip.IsLoopback() {
		return false
	}
	return u.Scheme == "http" || u.User == nil
}

type anonymousTransport struct {
	next          http.RoundTripper
	directAllowed func() bool
}

func (t anonymousTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if !allowedProbeTarget(r.URL) || r.Method != http.MethodGet || (t.directAllowed != nil && !t.directAllowed()) {
		return nil, errors.New("probe_target_blocked")
	}
	clean := r.Clone(r.Context())
	clean.Header = make(http.Header)
	clean.Header.Set("Accept-Encoding", "identity")
	clean.Header.Set("Accept-Language", "en-US,en;q=0.9")
	clean.Header.Set("User-Agent", "Mozilla/5.0 AntigravityStudio-NetworkCheck")
	return t.next.RoundTrip(clean)
}

func allowedProbeTarget(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" {
		return false
	}
	for _, target := range reachURLs {
		if u.String() == target {
			return true
		}
	}
	return u.String() == exitURL || u.String() == transferURL || u.String() == "https://policies.google.com/terms?hl=en" || u.String() == "https://antigravity.google/docs/faq/"
}

func (p *Probe) Close() {
	if p.cancel != nil {
		p.cancel()
	}
	p.closeIdle()
}

func (p *Probe) closeIdle() {
	if p.transport != nil {
		p.transport.CloseIdleConnections()
	}
}

// Reach uses the same daily endpoint as the runtime. The older host is only a reference.
func (p *Probe) Reach(ctx context.Context) (int64, string) {
	ms, failure := p.reachOne(ctx, reachURLs[0])
	if failure == "" && ctx.Err() == nil {
		_, p.auxiliaryStatus = p.reachOne(ctx, reachURLs[1])
	}
	return ms, failure
}

func probeFailure(err error) string {
	if errors.Is(err, errNodeCertificate) || nativeCertificateError(err, nil) == errNodeCertificate {
		return "certificate"
	}
	return "unreachable"
}

func (p *Probe) reachOne(ctx context.Context, target string) (int64, string) {
	ctx, cancel := context.WithTimeout(ctx, probeQuickTimeout)
	defer cancel()
	start := time.Now()
	resp, err := p.get(ctx, target)
	if err != nil {
		return time.Since(start).Milliseconds(), probeFailure(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReachBodyBytes+1))
	ms := time.Since(start).Milliseconds()
	if resp.StatusCode == http.StatusTooManyRequests {
		return ms, "rate_limited"
	}
	if err != nil || len(body) > maxReachBodyBytes || !validAnonymousResponse(resp.StatusCode, body) {
		return ms, "unreachable"
	}
	return ms, ""
}

var googleNotFoundTitle = regexp.MustCompile(`(?is)<title>\s*(?:error\s+)?404[^<]*</title>`)

func validAnonymousResponse(status int, body []byte) bool {
	if status == http.StatusNoContent {
		return len(strings.TrimSpace(string(body))) == 0
	}
	if status < 200 || status >= 500 || status == 429 || (status >= 300 && status != 400 && status != 401 && status != 403 && status != 404) {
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
	return status == 404 && googleNotFoundTitle.Match(body) && strings.Contains(lower, "google.com") &&
		(strings.Contains(lower, "not found") || strings.Contains(lower, "not be found") || strings.Contains(lower, "that's an error") || strings.Contains(lower, "that’s an error"))
}

func (p *Probe) get(ctx context.Context, target string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	return p.client.Do(req)
}

// Exit returns an opaque task-local digest. Raw addresses never leave this function.
func (p *Probe) Exit(ctx context.Context, key []byte) string {
	if len(key) < 16 {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, probeQuickTimeout)
	defer cancel()
	resp, err := p.get(ctx, exitURL)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxExitBodyBytes+1))
	if err != nil || resp.StatusCode != http.StatusOK || len(body) > maxExitBodyBytes {
		return ""
	}
	ip := net.ParseIP(strings.TrimSpace(string(body)))
	if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return ""
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(ip.String()))
	return hex.EncodeToString(mac.Sum(nil))
}

func (p *Probe) Region(ctx context.Context) (code, country string, limited bool) {
	client := *p.client
	client.Jar = nil
	client.Transport = statusObserver{next: p.client.Transport, limited: &limited}
	result := network.DetectEgressRegion(ctx, &client)
	if result == nil || result.Error != "" {
		return "", "", limited
	}
	return result.RegionCode, result.CountryName, limited
}

type statusObserver struct {
	next    http.RoundTripper
	limited *bool
}

func (t statusObserver) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(r)
	if resp != nil && resp.StatusCode == 429 {
		*t.limited = true
	}
	return resp, err
}
