package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
)

type recoveryContextSelector struct {
	pool.AccountSelector
	contexts  []context.Context
	decisions []model.AccountDecisionContext
}

func (s *recoveryContextSelector) SelectAccount(ctx context.Context, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, dCtx model.AccountDecisionContext) (*model.AccountSelectionDecision, error) {
	s.contexts = append(s.contexts, ctx)
	s.decisions = append(s.decisions, dCtx)
	return s.AccountSelector.SelectAccount(ctx, accounts, quotas, dCtx)
}

func (s *recoveryContextSelector) SelectNextAfterFailure(ctx context.Context, failed string, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, dCtx model.AccountDecisionContext) (*model.AccountSelectionDecision, error) {
	s.contexts = append(s.contexts, ctx)
	s.decisions = append(s.decisions, dCtx)
	return s.AccountSelector.SelectNextAfterFailure(ctx, failed, accounts, quotas, dCtx)
}

func TestOfficialTransientRetryPreservesContext(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
	selector := &recoveryContextSelector{AccountSelector: pool.NewSWRRAccountSelector(pool.NewAccountTelemetryTracker(), pool.NewStickySessionAccountSelector())}
	s.accountPool = pool.NewAccountPool(s.accountStore, pool.WithConfigStore(s.configStore), pool.WithSelector(selector))
	s.parentSessionResolver = func(string) string { return "fixture-parent" }
	s.SetActiveHostEmailsProvider(func() []string { return []string{"primary@example.invalid"} })
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer primary-token" {
			if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil; return nil }); err != nil {
				t.Error(err)
			}
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, `{}`)
	}))
	t.Cleanup(upstream.Close)
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)
	s.httpClient = upstream.Client()
	s.httpClient.Timeout = 3 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(`{"model":"claude-sonnet-4","requestId":"checkpoint/fixture"}`)).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer primary-token")
	req.Header.Set("X-Antigravity-Client", "Zed")
	req.Header.Set("X-Session-Id", t.Name())
	req.Header.Set("X-Is-Subagent", "true")
	response := httptest.NewRecorder()
	s.handleOfficialRequest(response, req)
	if response.Code != http.StatusOK || len(selector.decisions) != 2 {
		t.Fatalf("status=%d decisions=%+v", response.Code, selector.decisions)
	}
	initial, retry := selector.decisions[0], selector.decisions[1]
	if !initial.IsAuxiliaryTask || !initial.IsSubagent || initial.HostAccountID != "primary" || initial.ParentSessionID != "fixture-parent" || len(initial.ActiveHostIDs) != 1 {
		t.Fatalf("incomplete fixture context: %+v", initial)
	}
	if len(initial.FailedAccountIDs) != 0 || len(retry.FailedAccountIDs) == 0 {
		t.Fatalf("failed account history: initial=%v retry=%v", initial.FailedAccountIDs, retry.FailedAccountIDs)
	}
	for _, id := range retry.FailedAccountIDs {
		if id != "primary" {
			t.Fatalf("unexpected failed account: %s", id)
		}
	}
	retry.FailedAccountIDs = nil
	if !reflect.DeepEqual(initial, retry) || selector.contexts[0] != ctx || selector.contexts[1] != ctx {
		t.Fatalf("retry lost request context or decision fields: initial=%+v retry=%+v", initial, retry)
	}
}

func TestOfficialUnauthorizedDirectAndControlPlane(t *testing.T) {
	for _, mode := range []string{"disabled", "single", "control-no-token-fallback", "control-no-alternate-refresh", "control-same-account-refresh"} {
		for _, refreshOK := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/refresh=%t", mode, refreshOK), func(t *testing.T) {
				s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
				if mode == "disabled" {
					if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.Enabled = false; return nil }); err != nil {
						t.Fatal(err)
					}
				} else if mode == "single" {
					if err := s.accountStore.SaveAccounts(s.accountStore.GetAccounts()[:1]); err != nil {
						t.Fatal(err)
					}
				}
				var attempts []string
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					auth := r.Header.Get("Authorization")
					if auth == "Bearer host-token" || auth == "Bearer primary-token" {
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					_, _ = io.WriteString(w, `{}`)
				}))
				t.Cleanup(upstream.Close)
				t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)
				transport := upstream.Client().Transport
				s.httpClient = &http.Client{Timeout: 3 * time.Second, Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
					attempts = append(attempts, r.Header.Get("Authorization"))
					return transport.RoundTrip(r)
				})}
				var refreshed []string
				s.refreshAccessToken = func(ctx context.Context, _ string, account *model.AccountInfo, _ *network.Registry) (model.OAuthTokens, error) {
					if _, ok := ctx.Deadline(); !ok {
						t.Error("refresh lost request deadline")
					}
					refreshed = append(refreshed, account.ID)
					if refreshOK {
						return model.OAuthTokens{AccessToken: account.ID + "-refreshed", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}, nil
					}
					return model.OAuthTokens{}, errors.New("fixture refresh failed")
				}
				path, incoming := "/v1internal:generateContent", "primary-token"
				switch mode {
				case "control-no-token-fallback", "control-no-alternate-refresh":
					path, incoming = "/v1internal:loadCodeAssist", "host-token"
				case "control-same-account-refresh":
					path, incoming = "/v1internal:loadCodeAssist", "primary-token"
				}
				response := runOfficialRecoveryRequest(t, s, path, incoming)
				wantStatus := http.StatusOK
				wantAttempts := []string{"Bearer primary-token"}
				wantRefreshed := []string{"primary"}
				switch mode {
				case "control-no-token-fallback", "control-no-alternate-refresh":
					// 控制面使用未知宿主 token 时绝不跨号借用池内 primary-token 或刷新 backup。
					wantStatus = http.StatusUnauthorized
					wantAttempts = []string{"Bearer host-token"}
					wantRefreshed = nil
				case "control-same-account-refresh":
					if refreshOK {
						wantAttempts = append(wantAttempts, "Bearer primary-refreshed")
					} else {
						wantStatus = http.StatusUnauthorized
					}
				default:
					if refreshOK {
						wantAttempts = append(wantAttempts, "Bearer primary-refreshed")
					} else {
						wantStatus = http.StatusUnauthorized
					}
				}
				if response.Code != wantStatus || !reflect.DeepEqual(attempts, wantAttempts) || !reflect.DeepEqual(refreshed, wantRefreshed) {
					t.Fatalf("status=%d attempts=%v refreshed=%v; want %d %v %v", response.Code, attempts, refreshed, wantStatus, wantAttempts, wantRefreshed)
				}
			})
		}
	}
}

func TestControlPlaneForbiddenTokenFallback(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	var attempts []string
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		attempts = append(attempts, r.Header.Get("Authorization"))
		status := http.StatusOK
		if len(attempts) == 1 {
			status = http.StatusForbidden
		}
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{}`)), Request: r}, nil
	})}
	response := runOfficialRecoveryRequest(t, s, "/v1internal:loadCodeAssist", "host-token")
	if response.Code != http.StatusForbidden || !reflect.DeepEqual(attempts, []string{"Bearer host-token"}) {
		t.Fatalf("status=%d attempts=%v, want 403 and no cross-account fallback", response.Code, attempts)
	}
	if len(s.accountPool.GetActiveRelayAssignments()) != 0 {
		t.Fatal("control-plane auth fallback created a generation assignment")
	}
	if latency, rate := s.accountPool.GetTelemetry().GetEWMA("primary"); latency != pool.DefaultBaselineLatencyMs || rate != 1 {
		t.Fatalf("control-plane auth fallback recorded generation feedback: latency=%g rate=%g", latency, rate)
	}
}

func TestOfficialSelectedAccountCredentials(t *testing.T) {
	for _, retry := range []bool{false, true} {
		for _, mode := range []string{"empty", "placeholder", "refresh-success", "cancel-refresh"} {
			t.Run(fmt.Sprintf("retry=%t/%s", retry, mode), func(t *testing.T) {
				s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
				accounts := s.accountStore.GetAccounts()
				accounts[1].Tokens.AccessToken = ""
				if mode == "placeholder" {
					accounts[1].Tokens.AccessToken = "host:fixture"
				}
				if err := s.accountStore.SaveAccounts(accounts); err != nil {
					t.Fatal(err)
				}
				if !retry {
					if err := s.configStore.Update(func(cfg *model.AppConfig) error {
						cfg.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"primary"}
						return nil
					}); err != nil {
						t.Fatal(err)
					}
				}
				breaker := s.accountPool.GetCircuitBreaker()
				probe := !retry && mode == "placeholder"
				if probe {
					for range pool.FailuresToTrip {
						breaker.RecordFailure("backup", "claude", 503)
					}
					_, _, retryAt := breaker.GetState("backup", "claude")
					if wait := time.Until(retryAt); wait > 0 {
						time.Sleep(wait + time.Millisecond)
					}
				}
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				refreshes := 0
				s.refreshAccessToken = func(gotCtx context.Context, _ string, account *model.AccountInfo, _ *network.Registry) (model.OAuthTokens, error) {
					refreshes++
					if gotCtx != ctx || account.ID != "backup" {
						t.Fatal("refresh lost selected account or request context")
					}
					switch mode {
					case "cancel-refresh":
						cancel()
						return model.OAuthTokens{AccessToken: "backup-refreshed", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}, nil
					case "refresh-success":
						return model.OAuthTokens{AccessToken: "backup-refreshed", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}, nil
					default:
						return model.OAuthTokens{}, errors.New("fixture refresh failed")
					}
				}
				var attempts []string
				s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
					authorization := r.Header.Get("Authorization")
					attempts = append(attempts, authorization)
					status := http.StatusOK
					if retry && len(attempts) == 1 {
						if authorization != "Bearer primary-token" {
							t.Fatalf("first Authorization=%q", authorization)
						}
						if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil; return nil }); err != nil {
							t.Fatal(err)
						}
						status = http.StatusServiceUnavailable
					} else if authorization != "Bearer backup-refreshed" || mode != "refresh-success" {
						t.Errorf("selected backup borrowed incoming credentials: Authorization=%q mode=%s", authorization, mode)
					}
					return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{}`)), Request: r}, nil
				})}
				req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(`{"model":"claude-sonnet-4"}`)).WithContext(ctx)
				req.Header.Set("Authorization", "Bearer primary-token")
				response := httptest.NewRecorder()
				s.handleOfficialRequest(response, req)
				wantStatus, wantAttempts := http.StatusBadGateway, 0
				if retry {
					wantAttempts++
				}
				if mode == "refresh-success" {
					wantStatus = http.StatusOK
					wantAttempts++
				} else if mode == "cancel-refresh" {
					wantStatus = 499
				}
				if response.Code != wantStatus || len(attempts) != wantAttempts || refreshes != 1 {
					t.Fatalf("status=%d attempts=%v refreshes=%d; want %d attempts=%d refreshes=1", response.Code, attempts, refreshes, wantStatus, wantAttempts)
				}
				if mode != "refresh-success" && mode != "cancel-refresh" && !strings.Contains(response.Body.String(), "凭据") {
					t.Fatalf("missing explicit credential error: %s", response.Body.String())
				}
				if mode != "refresh-success" {
					if latency, rate := s.accountPool.GetTelemetry().GetEWMA("backup"); latency != pool.DefaultBaselineLatencyMs || rate != 1 {
						t.Fatalf("local credential failure fabricated backup feedback: latency=%g rate=%g", latency, rate)
					}
				}
				if probe {
					if state, _, _ := breaker.GetState("backup", "claude"); state != model.CircuitBreakerHalfOpen {
						t.Fatalf("credential failure changed breaker state: %s", state)
					}
					token, ok := breaker.AcquireLease("backup", "claude")
					if !ok {
						t.Fatal("credential failure leaked generation probe")
					}
					breaker.ReleaseLease(token.AccountID, token.SchedulingGroup, token.Generation)
				}
				wantRate := 1.0
				if retry {
					wantRate = .95
				}
				if _, rate := s.accountPool.GetTelemetry().GetEWMA("primary"); math.Abs(rate-wantRate) > 1e-9 {
					t.Fatalf("primary attribution changed: rate=%g want=%g", rate, wantRate)
				}
			})
		}
	}
}
