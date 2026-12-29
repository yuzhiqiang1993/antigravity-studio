package proxy

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
)

func TestOfficialPreflightReportsConfiguredThreshold(t *testing.T) {
	for _, threshold := range []int{0, 1, 2, 5} {
		t.Run(fmt.Sprint(threshold), func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyResetFirst)
			if err := s.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.AccountPoolRelayConfig.CandidateMinPercent = threshold
				cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{"primary", "backup"} {
				snap, _ := s.accountStore.GetQuotaSnapshot(id)
				for i := range snap.Models {
					if snap.Models[i].Window == model.QuotaWindowFiveHour {
						snap.Models[i].RemainingFraction = .01
						snap.Models[i].Percentage = 1
					}
				}
				if err := s.accountStore.SaveQuotaSnapshot(id, snap); err != nil {
					t.Fatal(err)
				}
			}
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(*http.Request) (*http.Response, error) {
				t.Error("preflight must not contact upstream")
				return nil, errors.New("unexpected upstream request")
			})}
			response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
			want := threshold
			if want < 1 {
				want = 5
			}
			wantMsg := fmt.Sprintf("5 小时额度都未超过 %d%% 阈值", want)
			if response.Code != http.StatusTooManyRequests || !strings.Contains(response.Body.String(), wantMsg) {
				t.Fatalf("status=%d body=%s, want %q", response.Code, response.Body.String(), wantMsg)
			}
		})
	}
}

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

func TestTransportCircuitSoftBypassAndEarlyHalfOpenRelease(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// 仅 primary 拥有 gemini-4-carbon-high 权限，backup 显式 disabled
	family, reset := "gemini", time.Now().Add(time.Hour).Unix()
	for _, id := range []string{"primary", "backup"} {
		carbonEntry := model.ModelQuotaInfo{ID: "gemini-4-carbon-high", Family: &family, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.8, Percentage: 80}
		if id == "backup" {
			carbonEntry = model.ModelQuotaInfo{ID: "gemini-4-carbon-high", Family: &family, Disabled: true}
		}
		if err := s.accountStore.SaveQuotaSnapshot(id, model.AccountQuotaSnapshot{
			AccountID: id, FetchedAt: time.Now().UnixMilli(),
			Models: []model.ModelQuotaInfo{
				carbonEntry,
				{ID: "gemini-weekly", Family: &family, Window: model.QuotaWindowWeekly, RemainingFraction: 0.8, Percentage: 80, ResetTimeEpochSeconds: &reset},
				{ID: "gemini-5h", Family: &family, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.8, Percentage: 80, ResetTimeEpochSeconds: &reset},
			},
		}); err != nil {
			t.Fatal(err)
		}
	}

	sendCarbon := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"model":"gemini-4-carbon-high","contents":[{"role":"user","parts":[{"text":"hi"}]}]}`))
		req.Header.Set("Authorization", "Bearer primary-token")
		rec := httptest.NewRecorder()
		s.handleOfficialRequest(rec, req)
		return rec
	}

	// 1. 单次请求遭遇连接 unexpected EOF 原地重试失败时：最多记 1 次断路器失败（不自爆 OPEN），且报错精简明确
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(*http.Request) (*http.Response, error) {
		return nil, io.ErrUnexpectedEOF
	})}
	recEOF := sendCarbon("/v1internal:streamGenerateContent")
	if recEOF.Code != http.StatusBadGateway ||
		!strings.Contains(recEOF.Body.String(), "上游连接中断") ||
		strings.Contains(recEOF.Body.String(), "其余") ||
		strings.Contains(recEOF.Body.String(), "非 Studio") {
		t.Fatalf("unexpected transport error body: status=%d body=%s", recEOF.Code, recEOF.Body.String())
	}
	breaker := s.accountPool.GetCircuitBreaker()
	if state, failures, _ := breaker.GetState("primary", "gemini"); state != model.CircuitBreakerClosed || failures != 1 {
		t.Fatalf("in-place retries over-penalized breaker: state=%s failures=%d, want CLOSED/1", state, failures)
	}

	// 2. 即使传输故障累计触发 OPEN (upstream_transport)，下一条请求到达且网络恢复时应软熔断直通成功并主动治愈断路器，不抛 503
	for range pool.FailuresToTrip {
		breaker.RecordAttemptFailure("primary", "gemini", http.StatusBadGateway, "upstream_transport")
	}
	if state, _, _ := breaker.GetState("primary", "gemini"); state != model.CircuitBreakerOpen {
		t.Fatalf("expected OPEN before soft-bypass, got %s", state)
	}
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"candidates":[{"content":{"parts":[{"text":"ok"}]}}]}`)),
			Request:    r,
		}, nil
	})}
	recRecovered := sendCarbon("/v1internal:generateContent")
	if recRecovered.Code != http.StatusOK {
		t.Fatalf("soft-bypass failed to recover session: status=%d body=%s", recRecovered.Code, recRecovered.Body.String())
	}
	if state, failures, _ := breaker.GetState("primary", "gemini"); state != model.CircuitBreakerClosed || failures != 0 {
		t.Fatalf("soft-bypass success did not heal breaker: state=%s failures=%d", state, failures)
	}

	// 3. HALF_OPEN 探针流式收到首包即提前闭合断路器放行并发，且流尾偶发 unexpected EOF 不会重新跳闸 OPEN
	for range pool.FailuresToTrip {
		breaker.RecordFailure("primary", "gemini", http.StatusServiceUnavailable)
	}
	_, _, retryAt := breaker.GetState("primary", "gemini")
	if wait := time.Until(retryAt); wait > 0 {
		time.Sleep(wait + 5*time.Millisecond)
	}
	var midStreamConcurrentlyAdmitted atomic.Bool
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		firstChunk := "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"hello\"}]}}]}}\n\n"
		body := io.MultiReader(
			strings.NewReader(firstChunk),
			officialErrorReaderFunc(func([]byte) (int, error) {
				midStreamConcurrentlyAdmitted.Store(breaker.CanAcquireLease("primary", "gemini", true))
				return 0, io.ErrUnexpectedEOF
			}),
		)
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(body), Request: r}, nil
	})}
	recStream := sendCarbon("/v1internal:streamGenerateContent")
	if recStream.Code != http.StatusOK || !midStreamConcurrentlyAdmitted.Load() {
		t.Fatalf("expected HALF_OPEN to close on first stream chunk, status=%d midAdmitted=%v", recStream.Code, midStreamConcurrentlyAdmitted.Load())
	}
	if state, failures, _ := breaker.GetState("primary", "gemini"); state != model.CircuitBreakerClosed || failures != 1 {
		t.Fatalf("tail EOF after stream progress tripped breaker: state=%s failures=%d, want CLOSED/1", state, failures)
	}
}

func TestOfficialPreflightBelowThresholdMessageScopes(t *testing.T) {
	runGeminiReq := func(t *testing.T, s *Server, modelID string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent",
			strings.NewReader(fmt.Sprintf(`{"model":%q,"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`, modelID)))
		req.Header.Set("Authorization", "Bearer primary-token")
		rec := httptest.NewRecorder()
		s.handleOfficialRequest(rec, req)
		return rec
	}

	t.Run("partial-model-both-windows-low", func(t *testing.T) {
		s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
		if err := s.configStore.Update(func(cfg *model.AppConfig) error {
			cfg.AccountPoolRelayConfig.CandidateMinPercent = 5
			cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		var accounts []model.AccountInfo
		for i := range 6 {
			id := fmt.Sprintf("acc-%d", i)
			if i == 0 {
				id = "primary"
			}
			accounts = append(accounts, model.AccountInfo{
				ID: id, IsActive: i == 0, Status: model.AccountStatusActive,
				Profile: model.AccountProfile{Email: id + "@example.invalid"},
				Tokens:  model.OAuthTokens{AccessToken: id + "-token", RefreshToken: id + "-refresh", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()},
			})
		}
		if err := s.accountStore.SaveAccounts(accounts); err != nil {
			t.Fatal(err)
		}
		family, reset := "gemini", time.Now().Add(time.Hour).Unix()
		for i, acc := range accounts {
			neon := model.ModelQuotaInfo{ID: "gemini-4-neon-xhigh", Family: &family, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.02, Percentage: 2}
			if i >= 3 {
				neon = model.ModelQuotaInfo{ID: "gemini-4-neon-xhigh", Family: &family, Disabled: true}
			}
			if err := s.accountStore.SaveQuotaSnapshot(acc.ID, model.AccountQuotaSnapshot{
				AccountID: acc.ID, FetchedAt: time.Now().UnixMilli(),
				Models: []model.ModelQuotaInfo{
					neon,
					{ID: "gemini-weekly", Family: &family, Window: model.QuotaWindowWeekly, RemainingFraction: 0.01, Percentage: 1, ResetTimeEpochSeconds: &reset},
					{ID: "gemini-5h", Family: &family, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.02, Percentage: 2, ResetTimeEpochSeconds: &reset},
				},
			}); err != nil {
				t.Fatal(err)
			}
		}
		rec := runGeminiReq(t, s, "gemini-4-neon-xhigh")
		want := "账号池内支持 gemini-4-neon-xhigh 的 3 个账号，5 小时额度未超过 5% 且周额度未超过 5%，请检查。"
		if rec.Code != http.StatusTooManyRequests ||
			!strings.Contains(rec.Body.String(), want) ||
			strings.Contains(rec.Body.String(), "其余") ||
			strings.Contains(rec.Body.String(), "不支持此模型") {
			t.Fatalf("status=%d body=%s, want %q", rec.Code, rec.Body.String(), want)
		}
	})

	for _, tc := range []struct {
		name     string
		quotas   [2][2]float64 // [account][5h, weekly]
		split    bool
		wantText string
	}{
		{
			name:     "split-thresholds-at-exact-boundaries",
			split:    true,
			quotas:   [2][2]float64{{0.10, 0.08}, {0.12, 0.02}},
			wantText: "5 小时额度未超过 10% 或周额度未超过 2%",
		},
		{
			name:     "split-weekly-only",
			split:    true,
			quotas:   [2][2]float64{{0.20, 0.01}, {0.12, 0.02}},
			wantText: "周额度都未超过 2%",
		},
		{
			name:     "weekly-only-low",
			quotas:   [2][2]float64{{0.8, 0.02}, {0.7, 0.03}},
			wantText: "账号池内支持 gemini-4-neon-xhigh 的 2 个账号，周额度都未超过 5% 阈值，请检查。",
		},
		{
			name:     "either-window-low",
			quotas:   [2][2]float64{{0.02, 0.8}, {0.8, 0.02}},
			wantText: "账号池内支持 gemini-4-neon-xhigh 的 2 个账号，5 小时额度未超过 5% 或周额度未超过 5%，请检查。",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
			if err := s.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.AccountPoolRelayConfig.CandidateMinPercent = 5
				if tc.split {
					cfg.AccountPoolRelayConfig.SetQuotaThresholds(10, 2)
				}
				cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			family, reset := "gemini", time.Now().Add(time.Hour).Unix()
			for i, id := range []string{"primary", "backup"} {
				fh, wk := tc.quotas[i][0], tc.quotas[i][1]
				if err := s.accountStore.SaveQuotaSnapshot(id, model.AccountQuotaSnapshot{
					AccountID: id, FetchedAt: time.Now().UnixMilli(),
					Models: []model.ModelQuotaInfo{
						{ID: "gemini-4-neon-xhigh", Family: &family, Window: model.QuotaWindowFiveHour, RemainingFraction: fh, Percentage: int(fh * 100)},
						{ID: "gemini-5h", Family: &family, Window: model.QuotaWindowFiveHour, RemainingFraction: fh, Percentage: int(fh * 100), ResetTimeEpochSeconds: &reset},
						{ID: "gemini-weekly", Family: &family, Window: model.QuotaWindowWeekly, RemainingFraction: wk, Percentage: int(wk * 100), ResetTimeEpochSeconds: &reset},
					},
				}); err != nil {
					t.Fatal(err)
				}
			}
			rec := runGeminiReq(t, s, "gemini-4-neon-xhigh")
			if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), tc.wantText) {
				t.Fatalf("status=%d body=%s, want %q", rec.Code, rec.Body.String(), tc.wantText)
			}
		})
	}
}
