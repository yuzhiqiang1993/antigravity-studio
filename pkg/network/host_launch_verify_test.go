package network

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestVerifyHostLaunchProxyChecksLoopbackProxyAndOAuth(t *testing.T) {
	ctx := context.Background()
	targets := HostLaunchProxyTargets{
		HTTPProxyURL:  "http://127.0.0.1:6152",
		HTTPSProxyURL: "http://127.0.0.1:6153",
		Status:        HostLaunchProxyStatusInjected,
	}

	var probedProxy string
	var probedOAuthProxy string
	checks := verifyHostLaunchProxy(
		ctx,
		targets,
		"localhost,127.0.0.1,::1,*.local",
		"http://127.0.0.1:8321",
		OutboundProbe{UserAgent: fixtureUserAgent(), BaseURL: "https://daily-cloudcode-pa.googleapis.com"},
		"https://accounts.google.com/.well-known/openid-configuration",
		func(context.Context, string) bool { return true },
		func(_ context.Context, proxyURL *url.URL, _ string, _ OutboundProbe) outboundProbeOutcome {
			if proxyURL != nil {
				probedProxy = proxyURL.String()
			}
			return outboundProbeOutcome{status: http.StatusOK, latency: 120, sessionVerified: true}
		},
		func(_ context.Context, proxyURL *url.URL, _ string) (int64, error) {
			if proxyURL != nil {
				probedOAuthProxy = proxyURL.String()
			}
			return 85, nil
		},
	)

	if len(checks) != 3 {
		t.Fatalf("expected 3 checks, got %d", len(checks))
	}
	for _, c := range checks {
		if c.Status != "ok" {
			t.Fatalf("check %s expected ok, got %+v", c.ID, c)
		}
	}
	if probedProxy != "http://127.0.0.1:6153" || probedOAuthProxy != "http://127.0.0.1:6153" {
		t.Fatalf("expected HTTPS proxy 6153 for probes, got session=%q oauth=%q", probedProxy, probedOAuthProxy)
	}
}

func TestVerifyHostLaunchProxyDetectsUnreachableGatewayAndBadOAuth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"issuer":"https://accounts.google.com","token_endpoint":"https://oauth2.googleapis.com/token"}`))
	}))
	defer srv.Close()

	if _, err := probeOAuthEndpoint(context.Background(), nil, srv.URL); err != nil {
		t.Fatalf("expected valid discovery JSON to pass, got err: %v", err)
	}

	hijacked := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`<html>captive portal</html>`))
	}))
	defer hijacked.Close()

	if _, err := probeOAuthEndpoint(context.Background(), nil, hijacked.URL); err == nil {
		t.Fatal("expected hijacked OAuth response without token_endpoint to fail")
	}

	// 网关未监听应给出 warn 而不是假绿。
	loopbackWarn := verifyLoopbackAndGatewayCheck(
		context.Background(),
		"localhost,127.0.0.1,::1",
		"http://127.0.0.1:8321",
		func(context.Context, string) bool { return false },
	)
	if loopbackWarn.Status != "warn" {
		t.Fatalf("expected warn when gateway is down, got %+v", loopbackWarn)
	}
}
