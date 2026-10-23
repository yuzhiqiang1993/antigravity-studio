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
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func newOfficialRecoverySandbox(t *testing.T, strategy model.AccountSelectionStrategy) *Server {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root)
	paths := store.NewAppDataPaths(root)
	config, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	var fixture []model.AccountInfo
	for _, id := range []string{"primary", "backup"} {
		fixture = append(fixture, model.AccountInfo{
			ID: id, IsActive: id == "primary", Status: model.AccountStatusActive,
			Profile: model.AccountProfile{Email: id + "@example.invalid"},
			Tokens:  model.OAuthTokens{AccessToken: id + "-token", RefreshToken: id + "-refresh", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()},
		})
	}
	if err := accounts.SaveAccounts(fixture); err != nil {
		t.Fatal(err)
	}
	family, reset := "claude", time.Now().Add(time.Hour).Unix()
	for _, account := range fixture {
		if err := accounts.SaveQuotaSnapshot(account.ID, model.AccountQuotaSnapshot{
			AccountID: account.ID, FetchedAt: time.Now().UnixMilli(),
			Models: []model.ModelQuotaInfo{
				{ID: "claude-weekly", Family: &family, Window: model.QuotaWindowWeekly, Percentage: 80, RemainingFraction: .8, ResetTimeEpochSeconds: &reset},
				{ID: "claude-5h", Family: &family, Window: model.QuotaWindowFiveHour, Percentage: 80, RemainingFraction: .8, ResetTimeEpochSeconds: &reset},
			},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := config.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig = model.AccountPoolRelayConfig{
			Enabled: true, Strategy: strategy, CandidateMinPercent: 5,
			ExcludedAccountIDs: []string{"backup"},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Avoid NewServer's default pricing catalog lookup outside the sandbox.
	return &Server{
		configStore: config, accountStore: accounts,
		accountPool: pool.NewAccountPool(accounts, pool.WithConfigStore(config)),
		refreshAccessToken: func(string, *model.AccountInfo, *network.Registry) (string, int64, error) {
			return "", 0, errors.New("fixture refresh failure; OAuth must not be called")
		},
	}
}

func runOfficialRecoveryRequest(t *testing.T, server *Server, path, incoming string) *httptest.ResponseRecorder {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	body := `{"model":"claude-sonnet-4","contents":[{"role":"user","parts":[{"text":"hello"}]}]}`
	if strings.Contains(path, "loadCodeAssist") {
		body = `{}`
	}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer "+incoming)
	req.Header.Set("X-Antigravity-Client", "Zed")
	req.Header.Set("X-Session-Id", t.Name())
	recorder := httptest.NewRecorder()
	server.handleOfficialRequest(recorder, req)
	return recorder
}

func TestOfficialUnauthorizedPoolRecovery(t *testing.T) {
	for _, strategy := range []model.AccountSelectionStrategy{model.StrategyStickySession, model.StrategyRoundRobin} {
		for _, condition := range []string{"excluded", "cooldown", "restricted", "other-host", "eligible"} {
			t.Run(string(strategy)+"/"+condition, func(t *testing.T) {
				s := newOfficialRecoverySandbox(t, strategy)
				var otherHost atomic.Bool
				s.SetActiveHostEmailsProvider(func() []string {
					if otherHost.Load() {
						return []string{"backup@example.invalid"}
					}
					return nil
				})
				var attemptsMu sync.Mutex
				var attempts []string
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					attemptsMu.Lock()
					attempts = append(attempts, r.Header.Get("Authorization"))
					n := len(attempts)
					attemptsMu.Unlock()
					if n > 1 {
						_, _ = io.WriteString(w, `{"candidates":[]}`)
						return
					}
					if err := s.configStore.Update(func(cfg *model.AppConfig) error {
						if condition != "excluded" {
							cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
						}
						return nil
					}); err != nil {
						t.Error(err)
					}
					switch condition {
					case "cooldown":
						s.accountPool.MarkCooldown("backup", time.Hour, "claude")
					case "restricted":
						accounts := s.accountStore.GetAccounts()
						accounts[1].ClaudeStatus = model.ProviderStatusRestricted
						if err := s.accountStore.SaveAccounts(accounts); err != nil {
							t.Error(err)
						}
					case "other-host":
						otherHost.Store(true)
					}
					w.WriteHeader(http.StatusUnauthorized)
					_, _ = io.WriteString(w, `{"error":{"message":"expired fixture token"}}`)
				}))
				t.Cleanup(upstream.Close)
				t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)
				s.httpClient = upstream.Client()
				s.httpClient.Timeout = 3 * time.Second
				var refreshed []string
				s.refreshAccessToken = func(_ string, account *model.AccountInfo, _ *network.Registry) (string, int64, error) {
					refreshed = append(refreshed, account.ID)
					if account.ID == "primary" {
						return "", 0, errors.New("primary refresh failed")
					}
					return "backup-refreshed", time.Now().Add(time.Hour).Unix(), nil
				}
				response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
				wantStatus := http.StatusUnauthorized
				wantAttempts := []string{"Bearer primary-token"}
				if condition == "eligible" {
					wantStatus = http.StatusOK
					wantAttempts = append(wantAttempts, "Bearer backup-token")
				}
				attemptsMu.Lock()
				defer attemptsMu.Unlock()
				if response.Code != wantStatus || !reflect.DeepEqual(attempts, wantAttempts) {
					t.Errorf("status=%d attempts=%v; want %d %v", response.Code, attempts, wantStatus, wantAttempts)
				}
				if !reflect.DeepEqual(refreshed, []string{"primary"}) {
					t.Errorf("refreshed=%v; AI recovery must only refresh current account", refreshed)
				}
			})
		}
	}
}

func TestOfficialUnauthorizedRefreshRechecksEligibility(t *testing.T) {
	for _, strategy := range []model.AccountSelectionStrategy{model.StrategyStickySession, model.StrategyRoundRobin, model.StrategyFailoverRelay, model.StrategyResetFirst} {
		for _, condition := range []string{"eligible", "excluded", "cooldown", "restricted", "eligible-backup", "disabled-during-refresh"} {
			t.Run(string(strategy)+"/"+condition, func(t *testing.T) {
				s := newOfficialRecoverySandbox(t, strategy)
				var attempts []string
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Header.Get("Authorization") == "Bearer primary-token" {
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					_, _ = io.WriteString(w, `{"candidates":[]}`)
				}))
				t.Cleanup(upstream.Close)
				t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)
				transport := upstream.Client().Transport
				s.httpClient = &http.Client{Timeout: 3 * time.Second, Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
					attempts = append(attempts, r.Header.Get("Authorization"))
					return transport.RoundTrip(r)
				})}
				s.refreshAccessToken = func(_ string, account *model.AccountInfo, _ *network.Registry) (string, int64, error) {
					if account.ID != "primary" {
						t.Errorf("unexpected refresh of %s", account.ID)
					}
					if err := s.configStore.Update(func(cfg *model.AppConfig) error {
						switch condition {
						case "excluded":
							cfg.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"primary", "backup"}
						case "eligible-backup":
							cfg.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"primary"}
						case "disabled-during-refresh":
							cfg.AccountPoolRelayConfig.Enabled = false
						}
						return nil
					}); err != nil {
						t.Fatal(err)
					}
					switch condition {
					case "cooldown":
						s.accountPool.MarkCooldown("primary", time.Hour, "claude")
					case "restricted":
						accounts := s.accountStore.GetAccounts()
						accounts[0].ClaudeStatus = model.ProviderStatusRestricted
						if err := s.accountStore.SaveAccounts(accounts); err != nil {
							t.Fatal(err)
						}
					}
					return "primary-refreshed", time.Now().Add(time.Hour).Unix(), nil
				}
				response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
				wantStatus := http.StatusUnauthorized
				wantAttempts := []string{"Bearer primary-token"}
				switch condition {
				case "eligible":
					wantStatus = http.StatusOK
					wantAttempts = append(wantAttempts, "Bearer primary-refreshed")
				case "eligible-backup":
					wantStatus = http.StatusOK
					wantAttempts = append(wantAttempts, "Bearer backup-token")
				}
				if response.Code != wantStatus || !reflect.DeepEqual(attempts, wantAttempts) {
					t.Fatalf("status=%d attempts=%v; want %d %v", response.Code, attempts, wantStatus, wantAttempts)
				}
			})
		}
	}
}

type recoveryRoundTripper func(*http.Request) (*http.Response, error)

func (f recoveryRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOfficialPreflightPreservesActiveHosts(t *testing.T) {
	for _, blocked := range []bool{true, false} {
		t.Run(fmt.Sprint("backup-host-active=", blocked), func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
			if err := s.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"primary"}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			s.SetActiveHostEmailsProvider(func() []string {
				if blocked {
					return []string{"backup@example.invalid"}
				}
				return nil
			})
			var attempts []string
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, `{"candidates":[]}`)
			}))
			t.Cleanup(upstream.Close)
			t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)
			transport := upstream.Client().Transport
			s.httpClient = &http.Client{Timeout: 3 * time.Second, Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				attempts = append(attempts, r.Header.Get("Authorization"))
				return transport.RoundTrip(r)
			})}
			response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
			if blocked {
				if response.Code != http.StatusTooManyRequests || len(attempts) != 0 {
					t.Fatalf("preflight status=%d attempts=%v; must not drop ActiveHostIDs", response.Code, attempts)
				}
			} else if response.Code != http.StatusOK || !reflect.DeepEqual(attempts, []string{"Bearer backup-token"}) {
				t.Fatalf("legal backup status=%d attempts=%v", response.Code, attempts)
			}
		})
	}
}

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

func TestOfficialUnauthorizedRetryPreservesContext(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
	selector := &recoveryContextSelector{AccountSelector: pool.NewSWRRAccountSelector(pool.NewAccountTelemetryTracker(), pool.NewStickySessionAccountSelector())}
	s.accountPool = pool.NewAccountPool(s.accountStore, pool.WithConfigStore(s.configStore), pool.WithSelector(selector))
	s.SetActiveHostEmailsProvider(func() []string { return []string{"primary@example.invalid"} })
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer primary-token" {
			if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil; return nil }); err != nil {
				t.Error(err)
			}
			w.WriteHeader(http.StatusUnauthorized)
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
	if !initial.IsAuxiliaryTask || !initial.IsSubagent || initial.HostAccountID != "primary" || len(initial.ActiveHostIDs) != 1 {
		t.Fatalf("incomplete fixture context: %+v", initial)
	}
	if !reflect.DeepEqual(initial, retry) || selector.contexts[0] != ctx || selector.contexts[1] != ctx {
		t.Fatalf("retry lost request context or decision fields: initial=%+v retry=%+v", initial, retry)
	}
}

func TestOfficialUnauthorizedDirectAndControlPlane(t *testing.T) {
	for _, mode := range []string{"disabled", "single", "control-token-fallback", "control-alternate-refresh"} {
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
					if auth == "Bearer host-token" || auth == "Bearer primary-token" && mode != "control-token-fallback" {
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
				s.refreshAccessToken = func(_ string, account *model.AccountInfo, _ *network.Registry) (string, int64, error) {
					refreshed = append(refreshed, account.ID)
					if refreshOK || account.ID == "backup" {
						return account.ID + "-refreshed", time.Now().Add(time.Hour).Unix(), nil
					}
					return "", 0, errors.New("fixture refresh failed")
				}
				path, incoming := "/v1internal:generateContent", "primary-token"
				if strings.HasPrefix(mode, "control-") {
					path, incoming = "/v1internal:loadCodeAssist", "host-token"
				}
				response := runOfficialRecoveryRequest(t, s, path, incoming)
				wantStatus := http.StatusOK
				wantAttempts := []string{"Bearer primary-token"}
				wantRefreshed := []string{"primary"}
				switch mode {
				case "control-token-fallback":
					wantAttempts = []string{"Bearer host-token", "Bearer primary-token"}
					wantRefreshed = nil
				case "control-alternate-refresh":
					wantAttempts = []string{"Bearer host-token", "Bearer primary-token"}
					if refreshOK {
						wantAttempts = append(wantAttempts, "Bearer primary-refreshed")
					} else {
						wantAttempts = append(wantAttempts, "Bearer backup-refreshed")
						wantRefreshed = append(wantRefreshed, "backup")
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
