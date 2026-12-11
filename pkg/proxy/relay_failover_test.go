package proxy

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
)

func TestContextOverflowSkipsFailoverAndProtectsCircuitBreaker(t *testing.T) {
	for _, status := range []int{400, 429, 500} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
			if err := s.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
				return nil
			}); err != nil {
				t.Fatal(err)
			}

			overflowBody := `{"error":{"status":"INVALID_ARGUMENT","message":"The input token count (1200000) exceeds the maximum number of tokens allowed (1048576)."}}`
			attempts := 0
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				attempts++
				return &http.Response{
					StatusCode: status,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(overflowBody)),
					Request:    r,
				}, nil
			})}

			recorder := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
			if attempts != 1 {
				t.Fatalf("context_overflow triggered %d attempts (must not failover or retry)", attempts)
			}
			if recorder.Code != status || strings.TrimSpace(recorder.Body.String()) != overflowBody {
				t.Fatalf("unexpected client response status=%d body=%q", recorder.Code, recorder.Body.String())
			}
			state, failures, _ := s.accountPool.GetCircuitBreaker().GetState("primary", "claude")
			if state != model.CircuitBreakerClosed || failures != 0 {
				t.Fatalf("breaker polluted by context_overflow: state=%s failures=%d", state, failures)
			}
			_, rate := s.accountPool.GetTelemetry().GetEWMA("primary", "claude")
			if rate != 1 {
				t.Fatalf("telemetry penalized by context_overflow: rate=%g", rate)
			}
			acc, err := s.accountStore.GetAccount(context.Background(), "primary")
			if err != nil || acc == nil || acc.Status != model.AccountStatusActive {
				t.Fatalf("account status altered by context_overflow: %+v err=%v", acc, err)
			}
		})
	}
}

func TestDeadlineExceededStillAllowsFailover(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	var authHeaders []string
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		authHeaders = append(authHeaders, r.Header.Get("Authorization"))
		if len(authHeaders) == 1 {
			return &http.Response{
				StatusCode: 500,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"error":{"status":"DEADLINE_EXCEEDED","message":"context deadline exceeded"}}`)),
				Request:    r,
			}, nil
		}
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
			Request:    r,
		}, nil
	})}

	recorder := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
	if recorder.Code != 200 || len(authHeaders) != 2 {
		t.Fatalf("deadline exceeded failed to failover: status=%d auths=%v", recorder.Code, authHeaders)
	}
	if authHeaders[0] == authHeaders[1] {
		t.Fatalf("expected failover to different account, got same auth=%v", authHeaders)
	}
}

func Test429QuotaExhaustedSkipsInPlaceRetryAndRateLimitedHonorsDelay(t *testing.T) {
	t.Run("quota_exhausted_skips_useless_inplace_retry", func(t *testing.T) {
		s := newOfficialRecoverySandbox(t, model.StrategyStickySession)
		attempts := 0
		s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
			attempts++
			return &http.Response{
				StatusCode: 429,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"error":{"status":"RESOURCE_EXHAUSTED","details":[{"reason":"QUOTA_EXHAUSTED"}]}}`)),
				Request:    r,
			}, nil
		})}
		recorder := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
		if recorder.Code != 429 || attempts != 1 {
			t.Fatalf("quota_exhausted retried uselessly: status=%d attempts=%d", recorder.Code, attempts)
		}
	})

	t.Run("rate_limited_long_delay_skips_inplace_retry_and_sets_cooldown", func(t *testing.T) {
		s := newOfficialRecoverySandbox(t, model.StrategyStickySession)
		attempts := 0
		s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
			attempts++
			return &http.Response{
				StatusCode: 429,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"Too many requests. Please retry in 45s."}}`)),
				Request:    r,
			}, nil
		})}
		recorder := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
		if recorder.Code != 429 || attempts != 1 {
			t.Fatalf("long rate_limited retried prematurely: status=%d attempts=%d", recorder.Code, attempts)
		}
		until, ok := s.accountPool.GetCooldownTracker().GetThawTime("primary", "claude")
		if !ok || until.Before(time.Now().Add(35*time.Second)) {
			t.Fatalf("expected ~45s cooldown on primary honoring body retry hint, got ok=%v until=%v", ok, until)
		}
	})

	t.Run("rate_limited_short_delay_retries_and_recovers", func(t *testing.T) {
		s := newOfficialRecoverySandbox(t, model.StrategyStickySession)
		attempts := 0
		s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
			attempts++
			if attempts == 1 {
				return &http.Response{
					StatusCode: 429,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"Too many requests. Please retry in 20ms."}}`)),
					Request:    r,
				}, nil
			}
			return &http.Response{
				StatusCode: 200,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{}`)),
				Request:    r,
			}, nil
		})}
		recorder := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
		if recorder.Code != 200 || attempts != 2 {
			t.Fatalf("short rate_limited failed to recover: status=%d attempts=%d", recorder.Code, attempts)
		}
	})
}

func TestClientCancellation499ProtectsCircuitBreaker(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	ctx, cancel := context.WithCancel(context.Background())
	attempts := 0
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		attempts++
		cancel()
		return nil, context.Canceled
	})}

	req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent",
		strings.NewReader(`{"model":"claude-sonnet-4","contents":[{"role":"user","parts":[{"text":"hello"}]}]}`)).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer primary-token")
	req.Header.Set("X-Antigravity-Client", "Zed")
	recorder := httptest.NewRecorder()
	s.handleOfficialRequest(recorder, req)

	if recorder.Code != 499 || attempts != 1 {
		t.Fatalf("status=%d attempts=%d want status=499 attempts=1", recorder.Code, attempts)
	}
	state, failures, _ := s.accountPool.GetCircuitBreaker().GetState("primary", "claude")
	if state != model.CircuitBreakerClosed || failures != 0 {
		t.Fatalf("breaker polluted by 499 cancel: state=%s failures=%d", state, failures)
	}
	if latency, rate := s.accountPool.GetTelemetry().GetEWMA("primary", "claude"); rate != 1 {
		t.Fatalf("telemetry penalized by 499 cancel: latency=%g rate=%g", latency, rate)
	}
}

func TestStickySessionModelUnsupportedStopsAndIsolatesFeedback(t *testing.T) {
	s := newStickyModelSandbox(t)

	// 同步运行时策略后再预置粘性绑定，模拟运行中同账号已有另一条使用普通 Gemini 档位的健康会话。
	s.accountPool.SetStrategy(model.StrategyStickySession)
	sticky := s.accountPool.GetStickySelector()
	sticky.BindSession("other-high-session", "gemini", "primary")
	sticky.BindSession("xhigh-session", "gemini", "primary")

	var refreshedAccounts []string
	s.quotaRefreshTrigger = func(accountID string, _ time.Time) {
		refreshedAccounts = append(refreshedAccounts, accountID)
	}

	var seenAuths []string
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		auth := r.Header.Get("Authorization")
		seenAuths = append(seenAuths, auth)
		if auth == "Bearer primary-token" {
			return unsupportedThinkingResponse(r), nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader("data: {\"candidates\":[{\"finishReason\":\"STOP\",\"content\":{\"parts\":[{\"text\":\"ok\"}]}}]}\n\n")),
			Request:    r,
		}, nil
	})}

	send := func(sessionID, modelID string) *httptest.ResponseRecorder {
		body := `{"model":"` + modelID + `","session_id":"` + sessionID + `","contents":[{"role":"user","parts":[{"text":"hi"}]}]}`
		req := httptest.NewRequest(http.MethodPost, "/v1internal:streamGenerateContent", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer primary-token")
		rec := httptest.NewRecorder()
		s.handleOfficialRequest(rec, req)
		return rec
	}

	// 1. 当前请求优先由 primary 尝试；遭遇 model_unsupported 时自动跨号转移至具备能力的 backup 返回 200。
	rec := send("xhigh-session", "gemini-4-hydrogen-xhigh")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"text":"ok"`) {
		t.Fatalf("expected failover recovery on model_unsupported, got status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !reflect.DeepEqual(seenAuths, []string{"Bearer primary-token", "Bearer backup-token"}) {
		t.Fatalf("unexpected failover auth sequence: %v", seenAuths)
	}
	if !reflect.DeepEqual(refreshedAccounts, []string{"primary"}) {
		t.Fatalf("refreshedAccounts=%v, want [primary]", refreshedAccounts)
	}

	// 2. primary 仅在 xhigh 单模型冷却，gemini 族与 high 档位健康、断路器零失败；xhigh 会话已切换至 backup，兄弟会话绑定保留。
	tracker := s.accountPool.GetCooldownTracker()
	if !tracker.IsCoolingDown("primary", "model/gemini-4-hydrogen-xhigh") {
		t.Fatal("primary should be cooled down for model/gemini-4-hydrogen-xhigh")
	}
	if tracker.IsCoolingDown("primary", "gemini") || tracker.IsCoolingDown("primary", "model/gemini-4-hydrogen-high") {
		t.Fatal("model_unsupported polluted family or sibling model cooldown")
	}
	if state, failures, _ := s.accountPool.GetCircuitBreaker().GetState("primary", "gemini"); state != model.CircuitBreakerClosed || failures != 0 {
		t.Fatalf("breaker polluted: state=%s failures=%d", state, failures)
	}
	if bound, ok := sticky.GetBoundAccount("xhigh-session", "gemini"); !ok || bound != "backup" {
		t.Fatalf("xhigh-session binding after failover = (%q, %v), want (backup, true)", bound, ok)
	}
	if bound, ok := sticky.GetBoundAccount("other-high-session", "gemini"); !ok || bound != "primary" {
		t.Fatalf("sibling session binding was broken: (%q, %v), want (primary, true)", bound, ok)
	}

	// 3. 当 backup 也对 xhigh 返回不支持后，预检应诊断为 MODEL_UNSUPPORTED 而非 ALL_RATE_LIMITED。
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		return unsupportedThinkingResponse(r), nil
	})}
	rec = send("xhigh-session", "gemini-4-hydrogen-xhigh")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected passthrough 400 when all accounts reject xhigh, got %d", rec.Code)
	}
	if reason := s.accountPool.ResolvePreflightNoAccountReason("gemini", "gemini-4-hydrogen-xhigh"); reason != model.PreflightNoAccountReasonModelUnsupported {
		t.Fatalf("preflight reason = %q, want %q", reason, model.PreflightNoAccountReasonModelUnsupported)
	}
	// 但同池的 high 档位仍可正常选号使用 primary。
	seenAuths = nil
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		seenAuths = append(seenAuths, r.Header.Get("Authorization"))
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"candidates":[]}`)),
			Request:    r,
		}, nil
	})}
	rec = send("other-high-session", "gemini-4-hydrogen-high")
	if rec.Code != http.StatusOK || !reflect.DeepEqual(seenAuths, []string{"Bearer primary-token"}) {
		t.Fatalf("sibling high request failed: status=%d auths=%v", rec.Code, seenAuths)
	}

	// 4. 泛化 400（The request could not be processed by the model）不得触发换号或冷却。
	seenAuths = nil
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		seenAuths = append(seenAuths, r.Header.Get("Authorization"))
		return &http.Response{
			StatusCode: http.StatusBadRequest,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"error":{"code":400,"status":"INVALID_ARGUMENT","message":"The request could not be processed by the model"}}`)),
			Request:    r,
		}, nil
	})}
	rec = send("other-high-session", "gemini-4-hydrogen-high")
	if rec.Code != http.StatusBadRequest || len(seenAuths) != 1 || tracker.IsCoolingDown("primary", "model/gemini-4-hydrogen-high") {
		t.Fatalf("generic 400 unexpectedly retried or cooled down: status=%d auths=%v", rec.Code, seenAuths)
	}
}

func newStickyModelSandbox(t *testing.T) *Server {
	t.Helper()
	s := newOfficialRecoverySandbox(t, model.StrategyStickySession)
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	geminiFamily, reset := "gemini", time.Now().Add(time.Hour).Unix()
	for _, id := range []string{"primary", "backup"} {
		if err := s.accountStore.SaveQuotaSnapshot(id, model.AccountQuotaSnapshot{
			AccountID: id, FetchedAt: time.Now().UnixMilli(),
			Models: []model.ModelQuotaInfo{
				{ID: "gemini-4-hydrogen-xhigh", RuntimeModelID: "MODEL_PLACEHOLDER_M528", Family: &geminiFamily, Window: model.QuotaWindowUnknown},
				{ID: "gemini-4-hydrogen-high", RuntimeModelID: "MODEL_PLACEHOLDER_M527", Family: &geminiFamily, Window: model.QuotaWindowUnknown},
				{ID: "gemini-weekly", Family: &geminiFamily, Window: model.QuotaWindowWeekly, Percentage: 80, RemainingFraction: .8, ResetTimeEpochSeconds: &reset},
				{ID: "gemini-5h", Family: &geminiFamily, Window: model.QuotaWindowFiveHour, Percentage: 80, RemainingFraction: .8, ResetTimeEpochSeconds: &reset},
			},
		}); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func unsupportedThinkingResponse(r *http.Request) *http.Response {
	return &http.Response{

		StatusCode: http.StatusBadRequest,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"error":{"code":400,"status":"INVALID_ARGUMENT","message":"Thinking level is unsupported: THINKING_LEVEL_XHIGH"}}`)),
		Request:    r,
	}
}

func TestServerOverloadedAndRetryableStreamPreflight(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyResetFirst)
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"primary", "backup"} {
		if err := s.accountStore.SaveQuotaSnapshot(id, proxyGeminiQuota(id)); err != nil {
			t.Fatal(err)
		}
	}

	var seenAuths []string
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		seenAuths = append(seenAuths, r.Header.Get("Authorization"))
		return &http.Response{
			StatusCode: http.StatusServiceUnavailable,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"error":{"code":503,"status":"UNAVAILABLE","message":"No capacity available for model gemini-4-argon-high on the server"}}`)),
			Request:    r,
		}, nil
	})}

	sendStream := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1internal:streamGenerateContent",
			strings.NewReader(`{"model":"gemini-4-argon-high","contents":[{"role":"user","parts":[{"text":"hello"}]}]}`))
		req.Header.Set("Authorization", "Bearer primary-token")
		req.Header.Set("Accept", "text/event-stream")
		rec := httptest.NewRecorder()
		s.handleOfficialRequest(rec, req)
		return rec
	}

	// 1. 服务端 503 算力不足：仅有限次原地重试，不横扫备用号、不污染断路器/冷却/EWMA，并透传真实 503
	rec := sendStream()
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d, want 503 (body=%s)", rec.Code, rec.Body.String())
	}
	if len(seenAuths) != maxServerOverloadedRetries+1 {
		t.Fatalf("attempts=%d, want %d (auths=%v)", len(seenAuths), maxServerOverloadedRetries+1, seenAuths)
	}
	for i := 1; i < len(seenAuths); i++ {
		if seenAuths[i] != seenAuths[0] {
			t.Fatalf("server_overloaded unexpectedly swept backup accounts: %v", seenAuths)
		}
	}
	for _, id := range []string{"primary", "backup"} {
		if state, failures, _ := s.accountPool.GetCircuitBreaker().GetState(id, "gemini"); state != model.CircuitBreakerClosed || failures != 0 {
			t.Fatalf("account %s breaker polluted: state=%s failures=%d", id, state, failures)
		}
		if s.accountPool.GetCooldownTracker().IsCoolingDown(id, "gemini") {
			t.Fatalf("account %s unexpectedly cooled down", id)
		}
		if _, rate := s.accountPool.GetTelemetry().GetEWMA(id, "gemini"); rate != 1 {
			t.Fatalf("account %s EWMA penalized: %g", id, rate)
		}
	}

	// 2. 全池断路器处于熔断/单探针占满（非 429 冷却）时，流式预检返回真实 HTTP 503 + Retry-After，不伪装成 HTTP 200 或 429
	breaker := s.accountPool.GetCircuitBreaker()
	var leases []*model.RelayReservation
	for _, id := range []string{"primary", "backup"} {
		for range pool.FailuresToTrip {
			breaker.RecordFailure(id, "gemini", http.StatusServiceUnavailable)
		}
	}
	for _, id := range []string{"primary", "backup"} {
		_, _, retryAt := breaker.GetState(id, "gemini")
		if wait := time.Until(retryAt); wait > 0 {
			time.Sleep(wait + 5*time.Millisecond)
		}
		if lease, ok := breaker.AcquireLease(id, "gemini"); ok && lease != nil {
			leases = append(leases, lease)
		}
	}
	rec503 := sendStream()
	for _, lease := range leases {
		breaker.ReleaseLease(lease.AccountID, lease.SchedulingGroup, lease.Generation)
	}
	if rec503.Code != http.StatusServiceUnavailable || rec503.Header().Get("Retry-After") == "" || !strings.Contains(rec503.Body.String(), "熔断保护中") {
		t.Fatalf("circuit-broken stream preflight: status=%d Retry-After=%q body=%s", rec503.Code, rec503.Header().Get("Retry-After"), rec503.Body.String())
	}

	// 3. 全池仅处于瞬时 429 冷却（无配额耗尽锁）时，流式预检返回真实 HTTP 429 + Retry-After
	s.accountPool.ClearCooldown("primary")
	s.accountPool.ClearCooldown("backup")
	s.accountPool.MarkCooldown("primary", 30*time.Second, "gemini")
	s.accountPool.MarkCooldown("backup", 30*time.Second, "gemini")
	rec429 := sendStream()
	if rec429.Code != http.StatusTooManyRequests || rec429.Header().Get("Retry-After") == "" {
		t.Fatalf("transient 429 stream preflight: status=%d Retry-After=%q body=%s", rec429.Code, rec429.Header().Get("Retry-After"), rec429.Body.String())
	}

	// 4. 全池真正配额耗尽（0%）时，流式预检仍保留 HTTP 200 SSE 清晰错误帧以立即终止重试
	s.accountPool.ClearCooldown("primary")
	s.accountPool.ClearCooldown("backup")
	for _, id := range []string{"primary", "backup"} {
		snap := proxyGeminiQuota(id)
		for bi := range snap.Groups[0].Buckets {
			snap.Groups[0].Buckets[bi].RemainingFraction = 0
			snap.Groups[0].Buckets[bi].Percentage = 0
			snap.Groups[0].Buckets[bi].IsExhausted = true
		}
		if err := s.accountStore.SaveQuotaSnapshot(id, snap); err != nil {
			t.Fatal(err)
		}
	}
	recExhausted := sendStream()
	if recExhausted.Code != http.StatusOK || !strings.Contains(recExhausted.Body.String(), "额度已耗尽") {
		t.Fatalf("truly exhausted stream preflight: status=%d body=%s", recExhausted.Code, recExhausted.Body.String())
	}
	if strings.Contains(recExhausted.Body.String(), `"code":429`) ||
		strings.Contains(recExhausted.Body.String(), "RESOURCE_EXHAUSTED") ||
		!strings.Contains(recExhausted.Body.String(), `"finishReason":"OTHER"`) {
		t.Fatalf("terminal preflight still looks retryable: %s", recExhausted.Body.String())
	}
}

func TestLocationUnsupportedFailoverAndDirectHostEquivalentModelRewrite(t *testing.T) {
	// 1. [P1-4] HTTP 400/403 "User location is not supported for the API use." 触发排除当前号跨号接力重试并施加短冷却、清理粘性绑定
	s := newStickyModelSandbox(t)
	s.accountPool.SetStrategy(model.StrategyStickySession)
	s.accountPool.GetStickySelector().BindSession("loc-sess", "gemini", "primary")
	var seenAuths []string
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		auth := r.Header.Get("Authorization")
		seenAuths = append(seenAuths, auth)
		if auth == "Bearer primary-token" {
			return &http.Response{
				StatusCode: http.StatusForbidden,
				Header:     http.Header{"Content-Type": {"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"error":{"code":403,"status":"PERMISSION_DENIED","message":"User location is not supported for the API use."}}`)),
				Request:    r,
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader("data: {\"candidates\":[{\"finishReason\":\"STOP\",\"content\":{\"parts\":[{\"text\":\"ok\"}]}}]}\n\n")),
			Request:    r,
		}, nil
	})}
	req := httptest.NewRequest(http.MethodPost, "/v1internal:streamGenerateContent", strings.NewReader(`{"model":"gemini-4-hydrogen-high","session_id":"loc-sess","contents":[{"role":"user","parts":[{"text":"hi"}]}]}`))
	req.Header.Set("Authorization", "Bearer primary-token")
	rec := httptest.NewRecorder()
	s.handleOfficialRequest(rec, req)
	if rec.Code != http.StatusOK || !reflect.DeepEqual(seenAuths, []string{"Bearer primary-token", "Bearer backup-token"}) {
		t.Fatalf("location_unsupported failover failed: status=%d auths=%v body=%s", rec.Code, seenAuths, rec.Body.String())
	}
	if !s.accountPool.GetCooldownTracker().IsCoolingDown("primary", "gemini") {
		t.Fatal("expected primary short account cooldown after location_unsupported")
	}
	if bound, ok := s.accountPool.GetStickySelector().GetBoundAccount("loc-sess", "gemini"); !ok || bound != "backup" {
		t.Fatalf("sticky binding after location_unsupported = (%q, %v), want (backup, true)", bound, ok)
	}

	// 2. [P2-4] 开启调度且选中当前宿主主号自身（!isCrossAccountRelay）时，仍对跨套餐同义模型执行请求体与 URL 改写，且保持主号 project 不变
	s2 := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	primarySnap, _ := s2.accountStore.GetQuotaSnapshot("primary")
	backupSnap, _ := s2.accountStore.GetQuotaSnapshot("backup")
	claudeFam := "claude"
	primarySnap.Models = append(primarySnap.Models, model.ModelQuotaInfo{
		ID: "claude-sonnet-4-6-pro-id", DisplayName: "Claude Sonnet 4.6", Family: &claudeFam, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.9,
	})
	backupSnap.Models = append(backupSnap.Models, model.ModelQuotaInfo{
		ID: "claude-sonnet-4-6-ultra-id", DisplayName: "Claude Sonnet 4.6", Family: &claudeFam, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.9,
	})
	_ = s2.accountStore.SaveQuotaSnapshot("primary", primarySnap)
	_ = s2.accountStore.SaveQuotaSnapshot("backup", backupSnap)

	var seenPath, seenBody string
	s2.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		seenPath = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		seenBody = string(b)
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`)), Request: r}, nil
	})}
	req2 := httptest.NewRequest(http.MethodPost, "/v1beta/models/claude-sonnet-4-6-ultra-id:generateContent", strings.NewReader(`{"project":"host-own-proj","model":"models/claude-sonnet-4-6-ultra-id","request":{"model":"claude-sonnet-4-6-ultra-id","sessionId":"host-sess"}}`))
	req2.Header.Set("Authorization", "Bearer primary-token")
	rec2 := httptest.NewRecorder()
	s2.handleOfficialRequest(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("same-host equivalent model request failed: status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	if seenPath != "/v1beta/models/claude-sonnet-4-6-pro-id:generateContent" {
		t.Fatalf("seenPath = %q, want rewritten primary model path", seenPath)
	}
	if !strings.Contains(seenBody, `"project":"host-own-proj"`) || !strings.Contains(seenBody, `"sessionId":"host-sess"`) ||
		!strings.Contains(seenBody, `"models/claude-sonnet-4-6-pro-id"`) || strings.Contains(seenBody, "claude-sonnet-4-6-ultra-id") {
		t.Fatalf("unexpected rewritten body on host self selection: %s", seenBody)
	}
}
