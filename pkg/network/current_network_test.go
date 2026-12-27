package network

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func startHealthyLocalGateway(t *testing.T) int {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	_, rawPort, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatalf("split gateway addr: %v", err)
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil {
		t.Fatalf("parse gateway port: %v", err)
	}
	return port
}

func newTestRegionCache(countries ...string) *AntigravityRegionCache {
	return &AntigravityRegionCache{
		lastAttempt: time.Now(),
		snapshot: model.AntigravityRegions{
			Countries: countries,
			CheckedAt: time.Now().UnixMilli(),
		},
	}
}

func TestCurrentNetworkSeparatesIPAndGoogleTermsRegions(t *testing.T) {
	gwPort := startHealthyLocalGateway(t)
	for _, tc := range []struct {
		name, trace          string
		agStatus             int
		wantCode, wantStatus string
	}{
		{"different regions", "ip=203.0.113.8\nloc=US\n", 401, "US", model.CurrentNetworkRegionMismatch},
		{"matching regions", "ip=2001:db8::8\nloc=CN\n", 401, "CN", model.CurrentNetworkRestricted},
		{"unknown public region", "ip=203.0.113.8\nloc=XX\n", 401, "", model.CurrentNetworkRestricted},
		{"portal response", "<html>loc=US</html>", 401, "", model.CurrentNetworkRestricted},
		{"rate limit takes precedence", "ip=203.0.113.8\nloc=US\n", 429, "US", model.CurrentNetworkDegraded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &http.Client{Transport: networkTestTransport(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
					t.Error("anonymous probe sent credentials")
				}
				code, body := http.StatusOK, ""
				switch r.URL.String() {
				case CloudflareTraceURL:
					body = tc.trace
				case GoogleTermsRegionURL:
					body = "Country version: China"
				case DefaultCloudCodeBaseURL + "/":
					code, body = tc.agStatus, `{"error":{"code":401}}`
				default:
					t.Errorf("unexpected URL %v", r.URL)
				}
				return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			res := NewRegistry().ProbeCurrentNetwork(t.Context(), CurrentNetworkOptions{
				Client: client, GatewayPort: gwPort, Regions: newTestRegionCache("United States"),
				OutboundConfig: model.OutboundProxyConfig{Mode: model.OutboundProxyModeDirect},
				AntigravityURL: DefaultCloudCodeBaseURL + "/", PublicRegionURL: CloudflareTraceURL,
			})
			if res.PublicRegionCode != tc.wantCode || res.Status != tc.wantStatus || res.Egress == nil ||
				res.Egress.RegionCode != "CN" || res.RegionStatus != model.RegionStatusUnlisted {
				t.Fatalf("unexpected probe result: %+v", res)
			}
		})
	}
}

func TestProbeCurrentNetwork(t *testing.T) {
	gwPort := startHealthyLocalGateway(t)

	t.Run("available when endpoint reachable, region listed and gateway healthy", func(t *testing.T) {
		agSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
				t.Fatalf("unexpected credentials leaked: auth=%q cookie=%q", r.Header.Get("Authorization"), r.Header.Get("Cookie"))
			}
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`<html><title>Error 404 (Not Found)!!1</title><a href="//www.google.com/">Google</a><p>That’s an error.</p></html>`))
		}))
		defer agSrv.Close()

		termsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<a>Country version:</a> United States</p>`))
		}))
		defer termsSrv.Close()

		res := NewRegistry().ProbeCurrentNetwork(context.Background(), CurrentNetworkOptions{
			Client:         agSrv.Client(),
			OutboundConfig: model.OutboundProxyConfig{Mode: model.OutboundProxyModeDirect},
			GatewayPort:    gwPort,
			Regions:        newTestRegionCache("United States", "Japan"),
			AntigravityURL: agSrv.URL,
			EgressURL:      termsSrv.URL,
		})
		if res.Status != model.CurrentNetworkAvailable ||
			res.AntigravityStatus != model.AntigravityReachable ||
			res.RegionStatus != model.RegionStatusListed ||
			!res.GatewayOK ||
			res.Egress == nil || res.Egress.RegionCode != "US" {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("restricted when endpoint reachable but region unlisted", func(t *testing.T) {
		agSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":401,"message":"unauthenticated"}}`))
		}))
		defer agSrv.Close()

		termsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<a>Country version:</a> Hong Kong</p>`))
		}))
		defer termsSrv.Close()

		res := NewRegistry().ProbeCurrentNetwork(context.Background(), CurrentNetworkOptions{
			Client:         agSrv.Client(),
			OutboundConfig: model.OutboundProxyConfig{Mode: model.OutboundProxyModeDirect},
			GatewayPort:    gwPort,
			Regions:        newTestRegionCache("United States", "Japan"),
			AntigravityURL: agSrv.URL,
			EgressURL:      termsSrv.URL,
		})
		if res.Status != model.CurrentNetworkRestricted ||
			res.AntigravityStatus != model.AntigravityReachable ||
			res.RegionStatus != model.RegionStatusUnlisted {
			t.Fatalf("expected restricted status, got %+v", res)
		}
	})

	t.Run("available when official region list is unavailable but service is reachable", func(t *testing.T) {
		agSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":401,"message":"unauthenticated"}}`))
		}))
		defer agSrv.Close()

		termsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<a>Country version:</a> United States</p>`))
		}))
		defer termsSrv.Close()

		res := NewRegistry().ProbeCurrentNetwork(context.Background(), CurrentNetworkOptions{
			Client:         agSrv.Client(),
			OutboundConfig: model.OutboundProxyConfig{Mode: model.OutboundProxyModeDirect},
			GatewayPort:    gwPort,
			Regions:        newTestRegionCache(),
			AntigravityURL: agSrv.URL,
			EgressURL:      termsSrv.URL,
		})
		if res.Status != model.CurrentNetworkAvailable ||
			res.AntigravityStatus != model.AntigravityReachable ||
			res.RegionStatus != model.RegionStatusUnknown {
			t.Fatalf("expected available without warning when region list missing, got %+v", res)
		}
	})

	t.Run("degraded when rate limited", func(t *testing.T) {
		agSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer agSrv.Close()

		termsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<a>Country version:</a> Japan</p>`))
		}))
		defer termsSrv.Close()

		res := NewRegistry().ProbeCurrentNetwork(context.Background(), CurrentNetworkOptions{
			Client:         agSrv.Client(),
			OutboundConfig: model.OutboundProxyConfig{Mode: model.OutboundProxyModeDirect},
			GatewayPort:    gwPort,
			Regions:        newTestRegionCache("Japan"),
			AntigravityURL: agSrv.URL,
			EgressURL:      termsSrv.URL,
		})
		if res.Status != model.CurrentNetworkDegraded || res.AntigravityStatus != model.AntigravityRateLimited {
			t.Fatalf("expected degraded on 429, got %+v", res)
		}
	})

	t.Run("unavailable on captive portal HTML or TLS certificate error", func(t *testing.T) {
		portalSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<html><body>Sign in to Wi-Fi</body></html>`))
		}))
		defer portalSrv.Close()

		res := NewRegistry().ProbeCurrentNetwork(context.Background(), CurrentNetworkOptions{
			Client:         portalSrv.Client(),
			OutboundConfig: model.OutboundProxyConfig{Mode: model.OutboundProxyModeDirect},
			GatewayPort:    gwPort,
			Regions:        newTestRegionCache("United States"),
			AntigravityURL: portalSrv.URL,
			EgressURL:      portalSrv.URL,
		})
		if res.Status != model.CurrentNetworkUnavailable || res.AntigravityStatus != model.AntigravityUnreachable {
			t.Fatalf("expected portal hijack to be unavailable, got %+v", res)
		}

		certClient := &http.Client{
			Transport: networkTestTransport(func(req *http.Request) (*http.Response, error) {
				return nil, x509.UnknownAuthorityError{}
			}),
		}
		certRes := NewRegistry().ProbeCurrentNetwork(context.Background(), CurrentNetworkOptions{
			Client:         certClient,
			OutboundConfig: model.OutboundProxyConfig{Mode: model.OutboundProxyModeDirect},
			GatewayPort:    gwPort,
			Regions:        newTestRegionCache("United States"),
			AntigravityURL: "https://example.invalid/",
			EgressURL:      "https://example.invalid/terms",
		})
		if certRes.Status != model.CurrentNetworkUnavailable || certRes.AntigravityStatus != model.AntigravityCertificate {
			t.Fatalf("expected certificate failure, got %+v", certRes)
		}
	})

	t.Run("blocked strict proxy does not leak external probes", func(t *testing.T) {
		touched := false
		client := &http.Client{
			Transport: networkTestTransport(func(req *http.Request) (*http.Response, error) {
				touched = true
				return nil, errors.New("should not dial")
			}),
		}
		res := NewRegistry().ProbeCurrentNetwork(context.Background(), CurrentNetworkOptions{
			Client: client,
			OutboundConfig: model.OutboundProxyConfig{
				Mode:             model.OutboundProxyModeManual,
				FallbackToDirect: false,
			},
			GatewayPort:     gwPort,
			PublicRegionURL: CloudflareTraceURL,
		})
		if touched {
			t.Fatal("blocked strict proxy must not send outbound probe requests")
		}
		if res.Status != model.CurrentNetworkUnavailable || res.AntigravityStatus != model.AntigravityBlocked || !res.GatewayOK {
			t.Fatalf("unexpected blocked status: %+v", res)
		}
	})
}
