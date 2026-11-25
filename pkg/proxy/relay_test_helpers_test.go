package proxy

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
)

func TestMain(m *testing.M) {
	// 单测默认关闭跨号随机等待以加快并发与恢复矩阵回归速度；
	// 退避本身由 TestDefaultRelayFailoverDelayBehavior 专项验证。
	relayFailoverDelayFn = nil
	os.Exit(m.Run())
}

func TestDefaultRelayFailoverDelayBehavior(t *testing.T) {
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if defaultRelayFailoverDelay(cancelCtx) {
		t.Fatal("cancelled context must abort failover delay immediately")
	}

	start := time.Now()
	if !defaultRelayFailoverDelay(context.Background()) {
		t.Fatal("background failover delay should succeed")
	}
	elapsed := time.Since(start)
	if elapsed < 280*time.Millisecond || elapsed > 1200*time.Millisecond {
		t.Fatalf("failover delay elapsed %v, expected within [300ms, 1000ms] tolerance", elapsed)
	}
}

func TestRelayRejectsAmbiguousProjectBeforeSending(t *testing.T) {
	const path = "/v1beta/models/claude-sonnet-4:generateContent"
	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	var sent []string
	wantAuth := "Bearer primary-token"
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != path || r.Header.Get("Authorization") != wantAuth {
			t.Fatalf("unexpected upstream path or identity: %s", r.URL.Path)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		sent = append(sent, string(body))
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	})}
	send := func(raw string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(raw))
		r.Header.Set("Authorization", "Bearer primary-token")
		w := httptest.NewRecorder()
		s.handleOfficialRequest(w, r)
		return w
	}
	const escaped = `{"pro\u006aect":"host"}`
	if w := send(escaped); w.Code != http.StatusOK || len(sent) != 1 || sent[0] != escaped {
		t.Fatalf("same-account body changed: status=%d sent=%v", w.Code, sent)
	}
	if err := s.configStore.Update(func(c *model.AppConfig) error {
		c.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"primary"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	sent = nil
	wantAuth = "Bearer backup-token"
	for _, raw := range []string{escaped, `{"Project":"host"}`, `{"project":"one","project":"two"}`, `{"project":"host","PROJECT":null}`, `{"project":null}`, `{"project":{"id":"host"}}`, ``, `[]`, `null`, `{"incomplete":`, `{"model":"ok"} {}`, `{}!`} {
		if w := send(raw); w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "project") || len(sent) != 0 {
			t.Fatalf("ambiguous body %q: status=%d response=%s sent=%v", raw, w.Code, w.Body, sent)
		}
	}
	const nested = ` { "request" : {"project":"user-data"}, "text":"project" } `
	if w := send(nested); w.Code != http.StatusOK || len(sent) != 1 || sent[0] != nested {
		t.Fatalf("valid body without top-level project: status=%d sent=%v", w.Code, sent)
	}
}

func TestRelayedEnvelopeDoesNotTrustReplacedBody(t *testing.T) {
	p := &officialPipeline{
		isAiChat: true, finalRelayed: true, finalAccount: &model.AccountInfo{ID: "backup"},
		bodyBytes: []byte(`{"field":0}`),
	}
	if _, err := p.prepareRelayedUpstreamBody(""); err != nil {
		t.Fatal(err)
	}
	// Even a replacement with the same length must get a fresh project check.
	p.bodyBytes = []byte(`{"field":!}`)
	if b, err := p.prepareRelayedUpstreamBody(""); err == nil || b != nil {
		t.Fatalf("invalid replacement reused earlier validation: body=%q err=%v", b, err)
	}
	env, err := parseRelayedEnvelope([]byte(`{"project":"host"}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"", "\xff"} {
		if b, err := scopeRelayedUpstreamBody(env, "backup", target); err == nil || b != nil {
			t.Fatalf("unencodable or missing target project returned a body: %q", b)
		}
	}
}

func TestCrossAccountRelayProjectResolutionAndAbortOnMissingProject(t *testing.T) {
	t.Run("lazy loadCodeAssist resolves and persists target project", func(t *testing.T) {
		s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
		if err := s.configStore.Update(func(cfg *model.AppConfig) error {
			cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
			return nil
		}); err != nil {
			t.Fatal(err)
		}

		var sentProjects []string
		var seenBackupTraceHeader bool
		var loadCodeAssistCalls int
		s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
			if strings.Contains(r.URL.Path, "loadCodeAssist") {
				loadCodeAssistCalls++
				if r.Header.Get("Authorization") != "Bearer backup-token" {
					t.Fatalf("loadCodeAssist must use backup token, got %q", r.Header.Get("Authorization"))
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{"cloudaicompanionProject":{"id":"proj-backup-resolved"}}`)),
					Request:    r,
				}, nil
			}
			b, _ := io.ReadAll(r.Body)
			var env struct {
				Project string `json:"project"`
			}
			_ = json.Unmarshal(b, &env)
			sentProjects = append(sentProjects, extractBearerToken(r.Header.Get("Authorization"))+":"+env.Project)
			if extractBearerToken(r.Header.Get("Authorization")) == "backup-token" {
				for _, h := range []string{"traceparent", "tracestate", "X-Cloud-Trace-Context", "X-Request-Id", "X-Client-Data"} {
					if r.Header.Get(h) != "" {
						seenBackupTraceHeader = true
					}
				}
				return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`)), Request: r}, nil
			}
			return &http.Response{StatusCode: http.StatusTooManyRequests, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"error":{"message":"quota"}}`)), Request: r}, nil
		})}

		raw := `{"model":"claude-sonnet-4","project":"proj-host-primary","requestId":"agent/66b4c01e-cd5a-44ac-80d1-6056372d8607/1/377c22e7-75bd-404a-9603-698ecb32d5fa/1","request":{"sessionId":"123","contents":[{"role":"user","parts":[{"text":"hi"}]}]}}`
		req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(raw))
		req.Header.Set("Authorization", "Bearer primary-token")
		req.Header.Set("User-Agent", "antigravity/hub/2.34.0 (aidev_client)")
		req.Header.Set("traceparent", "00-11111111111111111111111111111111-2222222222222222-01")
		req.Header.Set("X-Client-Data", "secret-client-data")
		req.Header.Set("X-Cloud-Trace-Context", "trace-id")
		rec := httptest.NewRecorder()
		s.handleOfficialRequest(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if loadCodeAssistCalls != 1 {
			t.Fatalf("expected 1 loadCodeAssist call for backup project resolution, got %d", loadCodeAssistCalls)
		}
		if seenBackupTraceHeader {
			t.Fatal("cross-account relay must strip traceparent/x-client-data/x-cloud-trace-context")
		}
		if len(sentProjects) != 2 || sentProjects[0] != "primary-token:proj-host-primary" || sentProjects[1] != "backup-token:proj-backup-resolved" {
			t.Fatalf("unexpected project routing attempts: %v", sentProjects)
		}
		if got, err := s.accountStore.GetCloudCodeProjectID(model.AccountInfo{ID: "backup", Profile: model.AccountProfile{Email: "backup@example.invalid"}}); err != nil || got != "proj-backup-resolved" {
			t.Fatalf("persisted CloudCodeProjectID = %q, want proj-backup-resolved", got)
		}
	})

	t.Run("unresolved project/Forbidden terminates without probing other accounts", func(t *testing.T) {
		s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
		if err := s.configStore.Update(func(cfg *model.AppConfig) error {
			cfg.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"primary"}
			return nil
		}); err != nil {
			t.Fatal(err)
		}

		var calls int
		s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls != 1 || !strings.Contains(r.URL.Path, "loadCodeAssist") || r.Header.Get("Authorization") != "Bearer backup-token" {
				t.Errorf("unexpected upstream attempt %d: %s", calls, r.URL.Path)
			}
			if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil; return nil }); err != nil {
				t.Error(err)
			}
			return &http.Response{
				StatusCode: http.StatusForbidden,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{}`)),
				Request:    r,
			}, nil
		})}

		raw := `{"model":"claude-sonnet-4","project":"proj-host-primary","request":{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}}`
		req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(raw))
		req.Header.Set("Authorization", "Bearer primary-token")
		req.Header.Set("User-Agent", "antigravity/hub/2.34.0 (aidev_client)")
		rec := httptest.NewRecorder()
		s.handleOfficialRequest(rec, req)

		if rec.Code != http.StatusBadGateway || calls != 1 {
			t.Fatalf("unresolved 403 must stop without switching: status=%d calls=%d body=%s", rec.Code, calls, rec.Body.String())
		}
	})

	t.Run("unresolved project/invalid JSON falls back when healthy account exists or aborts at 502 alone", func(t *testing.T) {
		s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
		if err := s.configStore.Update(func(cfg *model.AppConfig) error {
			cfg.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"primary"}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		var calls int
		s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
			calls++
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`<html>portal</html>`)), Request: r}, nil
		})}
		raw := `{"model":"claude-sonnet-4","project":"proj-host-primary","request":{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}}`
		req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(raw))
		req.Header.Set("Authorization", "Bearer primary-token")
		req.Header.Set("User-Agent", "antigravity/hub/2.34.0 (aidev_client)")
		rec := httptest.NewRecorder()
		s.handleOfficialRequest(rec, req)
		if rec.Code != http.StatusBadGateway || calls != 1 {
			t.Fatalf("alone missing project expected 502 with 1 call, got status=%d calls=%d (%s)", rec.Code, calls, rec.Body.String())
		}

		// 若池内存在其他可用账号，绕开 project 解析失败的 backup 后正常完成请求。
		calls = 0
		s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
			calls++
			auth := r.Header.Get("Authorization")
			if strings.Contains(r.URL.Path, "loadCodeAssist") {
				if auth == "Bearer backup-token" {
					if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil; return nil }); err != nil {
						t.Error(err)
					}
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`<html>portal</html>`)), Request: r}, nil
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"cloudaicompanionProject":"proj-primary"}`)), Request: r}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`)), Request: r}, nil
		})}
		req2 := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(raw))
		req2.Header.Set("Authorization", "Bearer primary-token")
		req2.Header.Set("User-Agent", "antigravity/hub/2.34.0 (aidev_client)")
		rec2 := httptest.NewRecorder()
		s.handleOfficialRequest(rec2, req2)
		if rec2.Code != http.StatusOK || calls != 3 {
			t.Fatalf("expected failover recovery around empty-project backup, got status=%d calls=%d body=%s", rec2.Code, calls, rec2.Body.String())
		}
	})
}

func TestRelayedProjectFailureFeedback(t *testing.T) {
	const modelID = "claude-sonnet-4"
	for _, tc := range []struct {
		name            string
		status          int
		body            string
		wantBreakerCode int // 0: no new breaker feedback
		wantFailover    bool
	}{
		{"scope", 403, `{"error":{"message":"` + strings.Repeat("x", 220) + `","details":[{"reason":"ACCESS_TOKEN_SCOPE_INSUFFICIENT"}]}}`, 0, false},
		{"suspended", 403, `{"error":{"details":[{"reason":"TOS_VIOLATION"}]}}`, 0, true},
		{"bad gateway", 502, "bad gateway", 502, true},
		{"unavailable", 503, "unavailable", 503, true},
		{"transport", 0, "", 502, true},
		{"invalid JSON", 200, "<html>", 0, true},
		{"write conflict", 200, `{"cloudaicompanionProject":"stale"}`, 0, false},
		{"cancel", 0, "", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
			breaker := s.accountPool.GetCircuitBreaker()
			for range pool.FailuresToTrip - 1 {
				breaker.RecordFailure("backup", "claude", 500)
			}
			if err := s.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"primary"}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			backupCalls, primaryCalls := 0, 0
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				status, body := tc.status, tc.body
				if r.Header.Get("Authorization") == "Bearer backup-token" {
					backupCalls++
					if r.URL.Path != "/v1internal:loadCodeAssist" {
						t.Errorf("backup reached generation: %s", r.URL.Path)
					}
					// Make a healthy alternative available so stopping is distinguishable from an empty pool.
					if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil; return nil }); err != nil {
						t.Error(err)
					}
					switch tc.name {
					case "transport":
						return nil, io.ErrUnexpectedEOF
					case "cancel":
						cancel()
						return nil, context.Canceled
					case "write conflict":
						acc := s.accountStore.GetAccountByEmail("backup@example.invalid")
						if err := s.accountStore.UpdateCloudCodeProjectID(*acc, "newer"); err != nil {
							t.Error(err)
						}
					}
				} else {
					primaryCalls++
					status, body = 200, `{"candidates":[]}`
					if r.URL.Path == "/v1internal:loadCodeAssist" {
						body = `{"cloudaicompanionProject":"primary-project"}`
					}
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1internal:generateContent", strings.NewReader(`{"model":"claude-sonnet-4","project":"incoming"}`))
			req.Header.Set("Authorization", "Bearer primary-token")
			req.Header.Set("User-Agent", "antigravity/hub/2.34.0 (aidev_client)")
			w := httptest.NewRecorder()
			s.handleOfficialRequest(w, req)
			wantStatus := 502
			if tc.wantFailover {
				wantStatus = 200
			} else if tc.name == "cancel" {
				wantStatus = 499
			}
			if w.Code != wantStatus || backupCalls != 1 || (primaryCalls > 0) != tc.wantFailover {
				t.Fatalf("status=%d backup=%d primary=%d body=%s", w.Code, backupCalls, primaryCalls, w.Body.String())
			}
			state, failures, _ := breaker.GetState("backup", "claude")
			if tc.wantBreakerCode != 0 {
				if state != model.CircuitBreakerOpen || breaker.LastFailureCode("backup", "claude") != tc.wantBreakerCode {
					t.Fatalf("unexpected breaker: %s code=%d", state, breaker.LastFailureCode("backup", "claude"))
				}
			} else if state != model.CircuitBreakerClosed || failures != pool.FailuresToTrip-1 {
				t.Fatalf("unexpected breaker feedback: %s failures=%d", state, failures)
			}
			if breaker.CanSoftBypassTransportFailure("backup", "claude") != (tc.name == "transport") {
				t.Fatal("wrong transport soft-bypass eligibility")
			}
			acc := s.accountStore.GetAccountByEmail("backup@example.invalid")
			cooled := s.accountPool.GetCooldownTracker().IsCoolingDown("backup", "model/"+modelID)
			if (acc.Status == model.AccountStatusError) != (tc.name == "suspended") || cooled != (tc.name == "suspended") {
				t.Fatalf("account=%s model cooled=%v", acc.Status, cooled)
			}
		})
	}
}

func TestCrossTierRelayRewritesEquivalentOrchestratorWireModel(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	future5h := time.Now().Add(4 * time.Hour).Unix()
	futureWeekly := time.Now().Add(72 * time.Hour).Unix()

	ultraPrimary := model.AccountQuotaSnapshot{
		AccountID: "primary", Tier: model.TierUltra, IsPro: true, PaidTierID: "g1-ultra-lite-tier",
		Groups: []model.QuotaGroup{{
			ID: "gemini", Family: "gemini",
			Buckets: []model.ModelQuotaInfo{
				{ID: "gemini-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.9, ResetTimeEpochSeconds: &future5h},
				{ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.9, ResetTimeEpochSeconds: &futureWeekly},
			},
		}},
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-pro-orchestrator-argon", RuntimeModelID: "MODEL_PLACEHOLDER_M681", DisplayName: "Orchestrator (Argon)", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.9, ResetTimeEpochSeconds: &future5h},
		},
	}
	proBackup := model.AccountQuotaSnapshot{
		AccountID: "backup", Tier: model.TierPro, IsPro: true, PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{
			{
				ID: "gemini", Family: "gemini",
				Buckets: []model.ModelQuotaInfo{
					{ID: "gemini-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.9, ResetTimeEpochSeconds: &future5h},
					{ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.9, ResetTimeEpochSeconds: &futureWeekly},
				},
			},
			{
				ID: "gemini-argon", Family: "gemini", DisplayName: "Gemini 4 Argon",
				Buckets: []model.ModelQuotaInfo{
					{ID: "gemini-argon-wtu-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.85, ResetTimeEpochSeconds: &futureWeekly},
				},
			},
		},
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-pro-orchestrator-g1-pro", RuntimeModelID: "MODEL_PLACEHOLDER_M668", DisplayName: "Orchestrator (Argon)", Window: model.QuotaWindowWeekly, RemainingFraction: 0.85, ResetTimeEpochSeconds: &futureWeekly},
		},
	}
	if err := s.accountStore.SaveQuotaSnapshot("primary", ultraPrimary); err != nil {
		t.Fatal(err)
	}
	if err := s.accountStore.SaveQuotaSnapshot("backup", proBackup); err != nil {
		t.Fatal(err)
	}
	_ = s.accountStore.UpdateCloudCodeProjectID(model.AccountInfo{ID: "backup", Profile: model.AccountProfile{Email: "backup@example.invalid"}}, "proj-pro-backup")

	var attempts []string
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		var env struct {
			Model   string `json:"model"`
			Project string `json:"project"`
		}
		_ = json.Unmarshal(b, &env)
		auth := extractBearerToken(r.Header.Get("Authorization"))
		attempts = append(attempts, auth+":"+env.Project+":"+env.Model+":"+r.URL.Path)
		if auth == "primary-token" {
			return &http.Response{StatusCode: http.StatusTooManyRequests, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"error":{"message":"rate limit"}}`)), Request: r}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`)), Request: r}, nil
	})}

	raw := `{"model":"models/MODEL_PLACEHOLDER_M681","project":"proj-ultra-host","request":{"model":"MODEL_PLACEHOLDER_M681","contents":[{"role":"user","parts":[{"text":"hi"}]}]}}`
	req := httptest.NewRequest(http.MethodPost, "/v1beta/models/MODEL_PLACEHOLDER_M681:generateContent", strings.NewReader(raw))
	req.Header.Set("Authorization", "Bearer primary-token")
	req.Header.Set("User-Agent", "antigravity/hub/2.34.0 (aidev_client)")
	rec := httptest.NewRecorder()
	s.handleOfficialRequest(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	wantFirst := "primary-token:proj-ultra-host:models/MODEL_PLACEHOLDER_M681:/v1beta/models/MODEL_PLACEHOLDER_M681:generateContent"
	wantSecond := "backup-token:proj-pro-backup:models/MODEL_PLACEHOLDER_M668:/v1beta/models/MODEL_PLACEHOLDER_M668:generateContent"
	if len(attempts) != 2 || attempts[0] != wantFirst || attempts[1] != wantSecond {
		t.Fatalf("unexpected cross-tier model rewrite attempts: %v", attempts)
	}
}
