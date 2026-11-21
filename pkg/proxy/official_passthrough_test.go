package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
)

func TestOfficialDisabledHostCredentials(t *testing.T) {
	for _, entry := range []struct {
		path   string
		direct bool
	}{{"/v1internal:generateContent", false}, {"/v1internal:loadCodeAssist", false}, {"/v1internal:fetchAvailableModels", false}, {"/v1internal:fetchAvailableModels", true}} {
		for _, identity := range []string{"known token", "unknown token", "unknown token with current host", "host credentials", "expired token", "missing credentials", "host missing credentials"} {
			t.Run(fmt.Sprintf("%s/direct=%t/%s", entry.path, entry.direct, identity), func(t *testing.T) {
				s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
				if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.Enabled = false; return nil }); err != nil {
					t.Fatal(err)
				}
				incoming, wantToken, wantAccount := "backup-token", "backup-token", "backup"
				wantStatus := http.StatusOK
				var wantRefreshes []string
				switch identity {
				case "unknown token":
					incoming, wantToken, wantAccount = "untracked-host-token", "untracked-host-token", ""
				case "unknown token with current host":
					incoming, wantToken, wantAccount = "untracked-host-token", "untracked-host-token", ""
				case "host credentials":
					incoming = ""
				case "expired token":
					accounts := s.accountStore.GetAccounts()
					accounts[1].Tokens.ExpiryTimestamp = time.Now().Add(-time.Hour).Unix()
					if err := s.accountStore.SaveAccounts(accounts); err != nil {
						t.Fatal(err)
					}
					wantToken, wantRefreshes = "backup-refreshed", []string{"backup"}
				case "missing credentials", "host missing credentials":
					incoming, wantToken, wantAccount, wantStatus = "", "", "", http.StatusBadGateway
					if identity == "host missing credentials" {
						accounts := s.accountStore.GetAccounts()
						accounts[1].Tokens = model.OAuthTokens{}
						if err := s.accountStore.SaveAccounts(accounts); err != nil {
							t.Fatal(err)
						}
					}
				}
				if identity == "unknown token with current host" || identity == "host credentials" || identity == "host missing credentials" {
					s.SetHostActiveEmailProvider(func(string) string { return "backup@example.invalid" })
				}
				s.inFlightRegistry = NewInFlightRegistry()
				t.Cleanup(s.inFlightRegistry.Close)
				var refreshed []string
				s.refreshAccessToken = func(_ context.Context, _ string, acc *model.AccountInfo, _ *network.Registry) (string, int64, error) {
					refreshed = append(refreshed, acc.ID)
					return acc.ID + "-refreshed", time.Now().Add(time.Hour).Unix(), nil
				}
				attempts := 0
				transport := recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
					attempts++
					wantTimeout := network.APITimeout
					if strings.Contains(entry.path, "generateContent") {
						wantTimeout = network.GatewayTimeout
					}
					deadline, ok := r.Context().Deadline()
					if remaining := time.Until(deadline); !ok || remaining < wantTimeout-time.Second || remaining > wantTimeout {
						t.Fatalf("upstream timeout=%s (deadline present: %v), want %s", remaining, ok, wantTimeout)
					}
					if got := extractBearerToken(r.Header.Get("Authorization")); got != wantToken {
						t.Fatalf("upstream token=%q want=%q", got, wantToken)
					}
					if strings.Contains(entry.path, "generateContent") {
						sessions := s.inFlightRegistry.GetActiveSessions()
						if len(sessions) != 1 || sessions[0].AccountID != wantAccount || sessions[0].RoutingStrategy != "" || sessions[0].IsRelayed {
							t.Fatalf("host attribution=%+v want account=%q", sessions, wantAccount)
						}
						if identity == "unknown token with current host" {
							if sessions[0].HostAccountEmail != "backup@example.invalid" || sessions[0].DecisionReason != "Relay disabled; keep host account" {
								t.Fatalf("unknown token host display attribution=%+v", sessions[0])
							}
						}
					}
					return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"models":{}}`)), Request: r}, nil
				})
				s.clientRegistry = network.NewRegistry()
				t.Cleanup(s.clientRegistry.CloseAll)
				s.clientRegistry.GlobalAPIClient().Transport = transport
				s.clientRegistry.GetGatewayClient(nil).Transport = transport
				s.httpClient = s.buildHttpClientWithRegistry(s.clientRegistry)
				body := `{"metadata":{"ideType":"ANTIGRAVITY"}}`
				if strings.Contains(entry.path, "generateContent") {
					body = `{"model":"claude-sonnet-4"}`
				}
				req := httptest.NewRequest(http.MethodPost, entry.path, strings.NewReader(body))
				if incoming != "" {
					req.Header.Set("Authorization", "Bearer "+incoming)
				}
				req.Header.Set("X-Antigravity-Client", "Antigravity IDE")
				response := httptest.NewRecorder()
				if entry.direct {
					s.handleOfficialCatalogRequest(response, req, entry.path)
				} else {
					s.handleOfficialRequest(response, req)
				}
				wantAttempts := 1
				if wantStatus != 200 {
					wantAttempts = 0
				}
				if response.Code != wantStatus || attempts != wantAttempts || !reflect.DeepEqual(refreshed, wantRefreshes) {
					t.Fatalf("status=%d attempts=%d refreshes=%v; want %d/%d/%v", response.Code, attempts, refreshed, wantStatus, wantAttempts, wantRefreshes)
				}
				if wantStatus != 200 && !strings.Contains(response.Body.String(), "凭据") {
					t.Fatalf("missing explicit credential error: %s", response.Body.String())
				}
			})
		}
	}
}

func TestOfficialDisabledRetriesStayOnHost(t *testing.T) {
	for _, entry := range []struct {
		path   string
		direct bool
	}{{"/v1internal:generateContent", false}, {"/v1internal:loadCodeAssist", false}, {"/v1internal:fetchAvailableModels", false}, {"/v1internal:fetchAvailableModels", true}} {
		for _, failure := range []string{"401", "401 refresh failure", "401 repeated", "unknown 401", "unknown 401 with current host", "503", "expired 503", "transport"} {
			t.Run(fmt.Sprintf("%s/direct=%t/%s", entry.path, entry.direct, failure), func(t *testing.T) {
				s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
				if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.Enabled = false; return nil }); err != nil {
					t.Fatal(err)
				}
				if failure == "unknown 401 with current host" {
					s.SetHostActiveEmailProvider(func(string) string { return "backup@example.invalid" })
				}
				if failure == "expired 503" {
					accounts := s.accountStore.GetAccounts()
					accounts[1].Tokens.ExpiryTimestamp = time.Now().Add(-time.Hour).Unix()
					if err := s.accountStore.SaveAccounts(accounts); err != nil {
						t.Fatal(err)
					}
				}
				serving := pool.NewFailoverRelayAccountSelector()
				serving.SetServingAccount("backup", "claude", "primary")
				s.accountPool = pool.NewAccountPool(s.accountStore, pool.WithConfigStore(s.configStore), pool.WithSelector(serving))
				s.accountPool.MarkCooldown("backup", time.Hour)
				for range pool.FailuresToTrip {
					s.accountPool.GetCircuitBreaker().RecordFailure("backup", "claude", 503)
				}
				var refreshed []string
				s.refreshAccessToken = func(_ context.Context, _ string, acc *model.AccountInfo, _ *network.Registry) (string, int64, error) {
					refreshed = append(refreshed, acc.ID)
					if acc.ID != "backup" {
						t.Fatalf("disabled recovery switched to %s", acc.ID)
					}
					if failure == "401 refresh failure" {
						return "", 0, errors.New("isolated host refresh failure")
					}
					return "backup-refreshed", time.Now().Add(time.Hour).Unix(), nil
				}
				incoming, wantStatus := "backup-token", http.StatusOK
				want := []string{"backup-token", "backup-token"}
				var wantRefreshes []string
				switch failure {
				case "401", "401 repeated":
					want, wantRefreshes = []string{"backup-token", "backup-refreshed"}, []string{"backup"}
					if failure == "401 repeated" {
						wantStatus = http.StatusUnauthorized
					}
				case "401 refresh failure":
					want, wantRefreshes, wantStatus = []string{"backup-token"}, []string{"backup"}, http.StatusUnauthorized
				case "unknown 401", "unknown 401 with current host":
					incoming, want, wantStatus = "untracked-host-token", []string{"untracked-host-token"}, http.StatusUnauthorized
				case "expired 503":
					want, wantRefreshes = []string{"backup-refreshed", "backup-refreshed"}, []string{"backup"}
				}
				var attempts []string
				s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
					attempts = append(attempts, extractBearerToken(r.Header.Get("Authorization")))
					status := http.StatusOK
					if strings.Contains(failure, "401") && (len(attempts) == 1 || failure == "401 repeated") {
						status = http.StatusUnauthorized
					} else if len(attempts) == 1 {
						if failure == "transport" {
							return nil, errors.New("isolated host connection failure")
						}
						status = http.StatusServiceUnavailable
					}
					return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"models":{}}`)), Request: r}, nil
				})}
				req := httptest.NewRequest(http.MethodPost, entry.path, strings.NewReader(`{"model":"claude-sonnet-4"}`))
				req.Header.Set("Authorization", "Bearer "+incoming)
				req.Header.Set("X-Antigravity-Client", "Antigravity IDE")
				response := httptest.NewRecorder()
				if entry.direct {
					s.handleOfficialCatalogRequest(response, req, entry.path)
				} else {
					s.handleOfficialRequest(response, req)
				}
				if response.Code != wantStatus || !reflect.DeepEqual(attempts, want) || !reflect.DeepEqual(refreshed, wantRefreshes) {
					t.Fatalf("status=%d attempts=%v refreshes=%v; want %d/%v/%v", response.Code, attempts, refreshed, wantStatus, want, wantRefreshes)
				}
				if serving.GetServingAccount("backup", "claude") != "primary" {
					t.Fatal("disabled request touched generation serving assignments")
				}
				for _, id := range []string{"primary", "backup"} {
					if latency, rate := s.accountPool.GetTelemetry().GetEWMA(id); latency != pool.DefaultBaselineLatencyMs || rate != 1 {
						t.Fatalf("disabled request produced %s scheduling feedback: %g/%g", id, latency, rate)
					}
				}
			})
		}
	}
}

func TestOfficialRoutingStrategyReflectsRequestRelayMode(t *testing.T) {
	for _, mode := range []string{"disabled", "single", "pooled"} {
		t.Run(mode, func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
			if err := s.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.AccountPoolRelayConfig.Enabled = mode != "disabled"
				cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if mode == "single" {
				if err := s.accountStore.SaveAccounts(s.accountStore.GetAccounts()[:1]); err != nil {
					t.Fatal(err)
				}
			}
			s.inFlightRegistry = NewInFlightRegistry()
			t.Cleanup(s.inFlightRegistry.Close)
			want := ""
			if mode == "pooled" {
				want = model.StrategyRoundRobin
			}
			checks := 0
			checkAttribution := func() {
				checks++
				sessions := s.inFlightRegistry.GetActiveSessions()
				if len(sessions) != 1 || sessions[0].RoutingStrategy != want {
					t.Fatalf("in-flight sessions=%+v; want routing_strategy=%q", sessions, want)
				}
				if sessions[0].AccountID != "primary" || sessions[0].IsRelayed {
					t.Fatalf("fixture must serve on the host even when RR executes: %+v", sessions[0])
				}
			}
			s.onEvent = func(event model.TopologyEvent) {
				if event.Type == "request_start" || event.Type == "request_end" {
					checkAttribution()
				}
			}
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				checkAttribution()
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`)), Request: r}, nil
			})}
			response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
			if response.Code != http.StatusOK || checks != 3 {
				t.Fatalf("status=%d attribution checks=%d; want 200 and start/forward/end checks", response.Code, checks)
			}
			if s.configStore.Get().AccountPoolRelayConfig.Strategy != model.StrategyRoundRobin {
				t.Fatal("runtime attribution changed the saved scheduling strategy")
			}
		})
	}
}
