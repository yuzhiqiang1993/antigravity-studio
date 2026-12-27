package proxy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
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
				{ID: "claude-sonnet-4", Family: &family, Window: model.QuotaWindowUnknown},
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
		refreshAccessToken: func(context.Context, string, *model.AccountInfo, *network.Registry) (model.OAuthTokens, error) {
			return model.OAuthTokens{}, errors.New("fixture refresh failure; OAuth must not be called")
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
				s.refreshAccessToken = func(ctx context.Context, _ string, account *model.AccountInfo, _ *network.Registry) (model.OAuthTokens, error) {
					if _, ok := ctx.Deadline(); !ok {
						t.Error("refresh lost request deadline")
					}
					refreshed = append(refreshed, account.ID)
					if account.ID == "primary" {
						return model.OAuthTokens{}, errors.New("primary refresh failed")
					}
					return model.OAuthTokens{AccessToken: "backup-refreshed", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}, nil
				}
				response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
				wantStatus := http.StatusUnauthorized
				wantAttempts := []string{"Bearer primary-token"}
				if condition == "eligible" {
					wantStatus = http.StatusOK
					wantAttempts = []string{"Bearer primary-token", "Bearer backup-token"}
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
		for _, condition := range []string{"eligible", "excluded", "cooldown", "restricted", "eligible-backup", "disabled-account", "disabled-during-refresh", "strategy-changed"} {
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
				s.refreshAccessToken = func(_ context.Context, _ string, account *model.AccountInfo, _ *network.Registry) (model.OAuthTokens, error) {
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
						case "strategy-changed":
							cfg.AccountPoolRelayConfig.Strategy = model.StrategyRoundRobin
							if strategy == model.StrategyRoundRobin {
								cfg.AccountPoolRelayConfig.Strategy = model.StrategyStickySession
							}
						}
						return nil
					}); err != nil {
						t.Fatal(err)
					}
					switch condition {
					case "disabled-account":
						if err := s.accountStore.SetAccountDisabled("primary", true); err != nil {
							t.Fatal(err)
						}
					case "cooldown":
						s.accountPool.MarkCooldown("primary", time.Hour, "claude")
					case "restricted":
						accounts := s.accountStore.GetAccounts()
						accounts[0].ClaudeStatus = model.ProviderStatusRestricted
						if err := s.accountStore.SaveAccounts(accounts); err != nil {
							t.Fatal(err)
						}
					}
					return model.OAuthTokens{AccessToken: "primary-refreshed", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}, nil
				}
				response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
				wantStatus := http.StatusUnauthorized
				wantAttempts := []string{"Bearer primary-token"}
				switch condition {
				case "eligible":
					wantStatus = http.StatusOK
					wantAttempts = append(wantAttempts, "Bearer primary-refreshed")

				}
				if response.Code != wantStatus || !reflect.DeepEqual(attempts, wantAttempts) {
					t.Fatalf("status=%d attempts=%v; want %d %v", response.Code, attempts, wantStatus, wantAttempts)
				}
			})
		}
	}
}

func TestOfficialRetryExcludesRequestFailures(t *testing.T) {
	for _, tc := range []struct {
		name, failure string
		strategy      model.AccountSelectionStrategy
		want          []string
	}{
		{"multiple reselections", "503", model.StrategyFailoverRelay, []string{"primary-token", "backup-token", "healthy-token"}},
		{"transport failover", "transport", model.StrategyFailoverRelay, []string{"primary-token", "backup-token"}},
		{"401 after refresh", "401", model.StrategyFailoverRelay, []string{"primary-token", "primary-refreshed"}},
		{"401 after refresh reset first", "401", model.StrategyResetFirst, []string{"primary-token", "primary-refreshed"}},
		{"relaxed sticky", "relaxed", model.StrategyStickySession, []string{"primary-token", "backup-token"}},
		{"relaxed round robin", "relaxed", model.StrategyRoundRobin, []string{"primary-token", "backup-token"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, tc.strategy)
			accounts := s.accountStore.GetAccounts()
			if tc.failure == "503" {
				for _, id := range []string{"healthy"} {
					acc := accounts[1]
					acc.ID, acc.Profile.Email = id, id+"@example.invalid"
					acc.Tokens.AccessToken, acc.Tokens.RefreshToken = id+"-token", id+"-refresh"
					accounts = append(accounts, acc)
				}
				if err := s.accountStore.SaveAccounts(accounts); err != nil {
					t.Fatal(err)
				}
			}
			base, _ := s.accountStore.GetQuotaSnapshot("primary")
			var excluded []string
			for index, acc := range accounts {
				snap := base
				snap.AccountID = acc.ID
				snap.Models = append([]model.ModelQuotaInfo(nil), base.Models...)
				reset := time.Now().Add(time.Duration(index+1) * time.Hour).Unix()
				snap.Models[1].ResetTimeEpochSeconds = &reset
				if tc.failure == "relaxed" && acc.ID == "backup" {
					snap.Models[2].RemainingFraction, snap.Models[2].Percentage = .02, 2
				}
				if err := s.accountStore.SaveQuotaSnapshot(acc.ID, snap); err != nil {
					t.Fatal(err)
				}
				if acc.ID != "primary" {
					excluded = append(excluded, acc.ID)
				}
			}
			if err := s.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.AccountPoolRelayConfig.ExcludedAccountIDs = excluded
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			var refreshed []string
			if tc.failure == "401" {
				s.refreshAccessToken = func(_ context.Context, _ string, acc *model.AccountInfo, _ *network.Registry) (model.OAuthTokens, error) {
					refreshed = append(refreshed, acc.ID)
					return model.OAuthTokens{AccessToken: acc.ID + "-refreshed", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}, nil
				}
			}
			var attempts []string
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
				attempts = append(attempts, token)
				if len(attempts) == 1 {
					if err := s.configStore.Update(func(cfg *model.AppConfig) error {
						cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
						return nil
					}); err != nil {
						t.Fatal(err)
					}
				}
				status := http.StatusOK
				switch {
				case tc.failure == "transport" && token == "primary-token":
					return nil, errors.New("isolated primary connection failure")
				case tc.failure == "503" && token != "healthy-token":
					status = http.StatusServiceUnavailable
				case tc.failure == "relaxed" && token == "primary-token":
					status = http.StatusServiceUnavailable
				case tc.failure == "401" && strings.HasPrefix(token, "primary-"):
					status = http.StatusUnauthorized
				}
				return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`)), Request: r}, nil
			})}
			response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
			wantStatus := http.StatusOK
			if tc.failure == "401" {
				wantStatus = http.StatusUnauthorized
			}
			if response.Code != wantStatus || !reflect.DeepEqual(attempts, tc.want) {
				t.Fatalf("status=%d attempts=%v; want %d %v", response.Code, attempts, wantStatus, tc.want)
			}
			if tc.failure == "401" && !reflect.DeepEqual(refreshed, []string{"primary"}) {
				t.Fatalf("401 refreshes=%v; each account may self-heal only once per request", refreshed)
			}
		})
	}
}

func TestOfficialInPlaceRetryAfterTransientFailure(t *testing.T) {
	for _, mode := range []string{"single", "disabled", "pool-exhausted"} {
		for _, failure := range []string{"503", "transport"} {
			t.Run(mode+"/"+failure, func(t *testing.T) {
				s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
				if mode == "single" {
					if err := s.accountStore.SaveAccounts(s.accountStore.GetAccounts()[:1]); err != nil {
						t.Fatal(err)
					}
				} else if mode == "disabled" {
					if err := s.configStore.Update(func(cfg *model.AppConfig) error {
						cfg.AccountPoolRelayConfig.Enabled = false
						return nil
					}); err != nil {
						t.Fatal(err)
					}
				}
				want := []string{"primary-token", "primary-token"}
				failures, servingID := 1, "primary"
				if mode == "pool-exhausted" {
					want = []string{"primary-token", "backup-token", "backup-token"}
					failures, servingID = 2, "backup"
				}
				var attempts []string
				s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
					attempts = append(attempts, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
					if mode == "pool-exhausted" && len(attempts) == 1 {
						if err := s.configStore.Update(func(cfg *model.AppConfig) error {
							cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
							return nil
						}); err != nil {
							t.Fatal(err)
						}
					}
					status := http.StatusOK
					if len(attempts) <= failures {
						if failure == "transport" {
							return nil, errors.New("isolated transient connection failure")
						}
						status = http.StatusServiceUnavailable
					}
					return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`)), Request: r}, nil
				})}
				response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
				if response.Code != http.StatusOK || !reflect.DeepEqual(attempts, want) {
					t.Fatalf("status=%d attempts=%v; want 200 %v", response.Code, attempts, want)
				}
				if state, failures, _ := s.accountPool.GetCircuitBreaker().GetState(servingID, "claude"); state != model.CircuitBreakerClosed || failures != 0 {
					t.Fatalf("recovered account breaker=%s failures=%d", state, failures)
				}
			})
		}
	}
}

func TestOfficialUnauthorizedAfterExhaustedPoolRetry(t *testing.T) {
	for _, outcome := range []string{"recovered", "still-unauthorized", "cooldown"} {
		t.Run(outcome, func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
			refreshes := 0
			s.refreshAccessToken = func(_ context.Context, _ string, acc *model.AccountInfo, _ *network.Registry) (model.OAuthTokens, error) {
				refreshes++
				if acc.ID != "backup" {
					t.Fatalf("unexpected refresh account: %s", acc.ID)
				}
				if outcome == "cooldown" {
					s.accountPool.MarkCooldown(acc.ID, time.Hour, "claude")
				}
				return model.OAuthTokens{AccessToken: "backup-refreshed", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}, nil
			}
			var attempts []string
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
				attempts = append(attempts, token)
				status := http.StatusServiceUnavailable
				switch len(attempts) {
				case 1:
					if err := s.configStore.Update(func(cfg *model.AppConfig) error {
						cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
						return nil
					}); err != nil {
						t.Fatal(err)
					}
				case 2:
				case 3:
					status = http.StatusUnauthorized
				case 4:
					status = http.StatusOK
					if outcome == "still-unauthorized" {
						status = http.StatusUnauthorized
					}
				default:
					t.Errorf("unexpected extra attempt with token %q", token)
				}
				return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`)), Request: r}, nil
			})}
			response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
			wantStatus := http.StatusOK
			want := []string{"primary-token", "backup-token", "backup-token", "backup-refreshed"}
			if outcome != "recovered" {
				wantStatus = http.StatusUnauthorized
			}
			if outcome == "cooldown" {
				want = want[:3]
			}
			if response.Code != wantStatus || !reflect.DeepEqual(attempts, want) || refreshes != 1 {
				t.Fatalf("status=%d attempts=%v refreshes=%d; want %d %v and one refresh", response.Code, attempts, refreshes, wantStatus, want)
			}
		})
	}
}

type recoveryRoundTripper func(*http.Request) (*http.Response, error)

func (f recoveryRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
