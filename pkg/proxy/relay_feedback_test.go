package proxy

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
)

func TestRelayFailureEvidenceAndBodyReplay(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		status           int
	}{
		{"ambiguous resource exhausted", `{"error":{"status":"RESOURCE_EXHAUSTED","message":"Resource has been exhausted (e.g. check quota)."}}`, "", 429},
		{"rate limited message", `{"error":{"status":"RESOURCE_EXHAUSTED","message":"rate limit exceeded"}}`, "rate_limited", 429},
		{"503 no capacity available", `{"error":{"code":503,"status":"UNAVAILABLE","message":"No capacity available for model gemini-4-argon-high on the server"}}`, "server_overloaded", 503},
		{"429 model capacity exceeded", `{"error":{"code":429,"status":"RESOURCE_EXHAUSTED","details":[{"reason":"MODEL_CAPACITY_EXCEEDED"}]}}`, "server_overloaded", 429},
		{"quota", `{"error":{"details":[{"reason":"WEEKLY_QUOTA_EXHAUSTED"}]}}`, "quota_exhausted", 429},
		{"weekly message", `{"error":{"message":"Weekly quota exhausted"}}`, "quota_exhausted", 429},
		{"model denied", `{"error":{"message":"model not enabled"}}`, "", 403},
		{"thinking level unsupported", `{"error":{"code":400,"status":"INVALID_ARGUMENT","message":"Thinking level is unsupported: THINKING_LEVEL_XHIGH"}}`, "model_unsupported", 400},
		{"generic model processing 400 stays unclassified", `{"error":{"code":400,"status":"INVALID_ARGUMENT","message":"The request could not be processed by the model"}}`, "", 400},
		{"revoked", `{"error":{"details":[{"reason":"CREDENTIALS_REVOKED"}]}}`, "account_unavailable", 401},
		{"tos violation array", `[{"error":{"code":403,"message":"This service has been disabled in this account for violation of Terms of Service.","details":[{"reason":"TOS_VIOLATION"}]}}]`, "account_unavailable", 403},
		{"project suspended", `{"error":{"code":403,"message":"Project has been suspended.","details":[{"reason":"PROJECT_SUSPENDED"}]}}`, "account_unavailable", 403},
		{"service disabled message", `{"error":{"code":403,"message":"service has been disabled in this account"}}`, "account_unavailable", 403},
		{"unstructured", `weekly quota exhausted`, "", 429},
		{"oversized", strings.Repeat("x", 100000), "", 429},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}
			if got := inspectRelayResponse(resp).FailureKind; got != tc.want {
				t.Fatalf("kind=%s want=%s", got, tc.want)
			}
			body, err := io.ReadAll(resp.Body)
			if err != nil || string(body) != tc.body {
				t.Fatal("classification consumed/corrupted forwarded body")
			}
			_ = resp.Body.Close()
		})
	}
}

func TestOfficialAttemptReportsOnce(t *testing.T) {
	for _, status := range []int{401, 403, 429, 503} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
			attempts := 0
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				attempts++
				return &http.Response{StatusCode: status, Header: http.Header{"Retry-After": []string{"0"}}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"fixture failure"}}`)), Request: r}, nil
			})}
			response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
			if response.Code != status {
				t.Fatalf("status=%d want=%d", response.Code, status)
			}
			_, rate := s.accountPool.GetTelemetry().GetEWMA("primary")
			if want := math.Pow(.95, float64(attempts)); math.Abs(rate-want) > 1e-9 {
				t.Fatalf("attempts=%d successRate=%g want=%g (duplicate or omitted feedback)", attempts, rate, want)
			}
			if status != 503 && attempts != 1 {
				t.Fatalf("unexpected attempts=%d", attempts)
			}
		})
	}
}

func TestControlPlane503RetryDoesNotLeaseGenerationProbe(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil; return nil }); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"primary", "backup"} {
		if err := s.accountStore.SaveQuotaSnapshot(id, proxyArgonQuota(id, true)); err != nil {
			t.Fatal(err)
		}
	}
	breaker := s.accountPool.GetCircuitBreaker()
	for range pool.FailuresToTrip {
		breaker.RecordFailure("backup", "gemini", 503)
	}
	_, _, retryAt := breaker.GetState("backup", "gemini")
	// Exercise the real OPEN -> HALF_OPEN transition without test-only mutators.
	if wait := time.Until(retryAt); wait > 0 {
		time.Sleep(wait + time.Millisecond)
	}
	if state, _, _ := breaker.GetState("backup", "gemini"); state != model.CircuitBreakerHalfOpen {
		t.Fatal("backup is not half-open")
	}
	attempts := 0
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		attempts++
		status := http.StatusOK
		if attempts == 1 {
			status = http.StatusServiceUnavailable
		}
		if r.Header.Get("Authorization") != "Bearer primary-token" {
			t.Errorf("control-plane retry changed Authorization: %q", r.Header.Get("Authorization"))
		}
		if attempts == 2 {
			assignments := s.accountPool.GetActiveRelayAssignments()
			if len(assignments) != 0 {
				t.Fatalf("control-plane 503 created a generation assignment: %+v", assignments)
			}
			if !breaker.CanAcquireLease("backup", "gemini", true) {
				t.Error("control-plane retry retained the generation probe")
			}
		}
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{}`)), Request: r}, nil
	})}
	response := runOfficialRecoveryRequest(t, s, "/v1internal:loadCodeAssist", "primary-token")
	if response.Code != 200 || attempts != 2 {
		t.Fatalf("status=%d attempts=%d", response.Code, attempts)
	}
	if state, _, _ := breaker.GetState("backup", "gemini"); state != model.CircuitBreakerHalfOpen {
		t.Fatalf("control response changed generation breaker state to %s", state)
	}
	token, ok := breaker.AcquireLease("backup", "gemini")
	if !ok {
		t.Fatal("control-plane retry leaked its probe reservation")
	}
	breaker.ReleaseLease(token.AccountID, token.SchedulingGroup, token.Generation)
	if latency, rate := s.accountPool.GetTelemetry().GetEWMA("backup", "gemini"); latency != pool.DefaultBaselineLatencyMs || rate != 1 {
		t.Fatal("control-plane response recorded generation telemetry")
	}
}

func TestControlPlaneRetriesPreserveGenerationServing(t *testing.T) {
	for _, status := range []int{429, 503} {
		for _, existing := range []bool{false, true} {
			t.Run(http.StatusText(status)+map[bool]string{false: "/empty", true: "/existing"}[existing], func(t *testing.T) {
				s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
				if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil; return nil }); err != nil {
					t.Fatal(err)
				}
				for _, id := range []string{"primary", "backup"} {
					if err := s.accountStore.SaveQuotaSnapshot(id, proxyArgonQuota(id, true)); err != nil {
						t.Fatal(err)
					}
				}
				if existing {
					decision, err := s.accountPool.SelectNextAfterFailure(context.Background(), "primary", model.AccountDecisionContext{HostAccountID: "primary"})
					if err != nil || decision == nil || decision.SelectedAccount == nil || decision.SelectedAccount.ID != "backup" {
						t.Fatalf("seed generation assignment: decision=%+v err=%v", decision, err)
					}
					s.accountPool.BeginRelayAttempt("backup", "", decision.Reservation).Cancel()
				}
				before := s.accountPool.GetActiveRelayAssignments()
				attempts := 0
				s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
					attempts++
					if got := r.Header.Get("Authorization"); got != "Bearer primary-token" {
						t.Errorf("attempt %d Authorization=%q", attempts, got)
					}
					if got := s.accountPool.GetActiveRelayAssignments(); !reflect.DeepEqual(got, before) {
						t.Fatalf("control-plane retry changed generation assignments: before=%+v after=%+v", before, got)
					}
					code := http.StatusOK
					if attempts == 1 {
						code = status
					}
					return &http.Response{StatusCode: code, Header: http.Header{"Retry-After": {"0"}}, Body: io.NopCloser(strings.NewReader(`{}`)), Request: r}, nil
				})}
				response := runOfficialRecoveryRequest(t, s, "/v1internal:loadCodeAssist", "primary-token")
				if response.Code != 200 || attempts != 2 {
					t.Fatalf("status=%d attempts=%d", response.Code, attempts)
				}
				for _, id := range []string{"primary", "backup"} {
					if latency, rate := s.accountPool.GetTelemetry().GetEWMA(id); latency != pool.DefaultBaselineLatencyMs || rate != 1 {
						t.Fatalf("control-plane response changed %s generation telemetry: latency=%g rate=%g", id, latency, rate)
					}
				}
			})
		}
	}
}

func TestOfficialSSEResponseFeedback(t *testing.T) {
	for _, tc := range []struct {
		name, payload string
		failed        bool
	}{
		{"success", `{"response":{"candidates":[{"finishReason":"STOP"}]}}`, false},
		{"error event", `{"error":{"code":503,"message":"fixture unavailable"}}`, true},
		{"embedded quota error", `{"error":{"code":429,"details":[{"reason":"QUOTA_EXHAUSTED"}]}}`, true},
		{"safety refusal", `{"response":{"promptFeedback":{"blockReason":"SAFETY"}}}`, true},
		{"candidate safety finish reason", `{"response":{"candidates":[{"finishReason":"SAFETY"}]}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
			wire := "data: " + tc.payload + "\n\n"
			attempts := 0
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				attempts++
				if got := r.Header.Get("Authorization"); got != "Bearer primary-token" {
					t.Errorf("Authorization=%q", got)
				}
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(wire)), Request: r}, nil
			})}
			response := runOfficialRecoveryRequest(t, s, "/v1internal:streamGenerateContent", "primary-token")
			if response.Code != 200 || response.Body.String() != wire || attempts != 1 {
				t.Fatalf("status=%d attempts=%d body=%q", response.Code, attempts, response.Body.String())
			}
			want := 1.0
			if tc.failed {
				want = .95
			}
			if _, rate := s.accountPool.GetTelemetry().GetEWMA("primary", "claude"); math.Abs(rate-want) > 1e-9 {
				t.Fatalf("success rate=%g want=%g", rate, want)
			}
			if s.accountPool.GetCooldownTracker().IsCoolingDown("primary") {
				t.Fatal("SSE response error was promoted to account/model/quota denial")
			}
			if state, failures, _ := s.accountPool.GetCircuitBreaker().GetState("primary", "claude"); state != model.CircuitBreakerClosed || failures != 0 {
				t.Fatalf("HTTP 200 SSE changed breaker: state=%s failures=%d", state, failures)
			}
		})
	}
}

type failedDownstreamWriter struct{ http.ResponseWriter }

func (failedDownstreamWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestOfficialTransportFeedback(t *testing.T) {
	for _, mode := range []string{"cancel-before-headers", "cancel-during-body", "downstream-write", "premature-eof", "upstream-read", "nonstream-read"} {
		t.Run(mode, func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			wire := "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"partial\"}]}}]}}\n\n"
			path := "/v1internal:streamGenerateContent"
			if mode == "nonstream-read" {
				path, wire = "/v1internal:generateContent", `{"candidates":[`
			}
			attempts := 0
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				attempts++
				if mode == "cancel-before-headers" {
					cancel()
					return nil, context.Canceled
				}
				var body io.Reader = strings.NewReader(wire)
				if mode == "cancel-during-body" {
					body = io.MultiReader(body, officialErrorReaderFunc(func([]byte) (int, error) {
						cancel()
						return 0, context.Canceled
					}))
				} else if mode == "upstream-read" || mode == "nonstream-read" {
					body = io.MultiReader(body, usageErrorReader{})
				}
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(body), Request: r}, nil
			})}
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"model":"claude-sonnet-4"}`)).WithContext(ctx)
			req.Header.Set("Authorization", "Bearer primary-token")
			response := httptest.NewRecorder()
			var writer http.ResponseWriter = response
			if mode == "downstream-write" {
				writer = failedDownstreamWriter{response}
			}
			s.handleOfficialRequest(writer, req)
			wantStatus, wantRate, wantFailures := 200, 1.0, 0
			if mode == "cancel-before-headers" {
				wantStatus = 499
			} else if mode == "premature-eof" || mode == "upstream-read" || mode == "nonstream-read" {
				wantRate, wantFailures = .95, 1
			}
			if response.Code != wantStatus || attempts != 1 {
				t.Fatalf("status=%d attempts=%d; want %d and no replay", response.Code, attempts, wantStatus)
			}
			if wantFailures > 0 && response.Body.String() != wire {
				t.Fatal("transport feedback changed the already delivered response")
			}
			if _, rate := s.accountPool.GetTelemetry().GetEWMA("primary", "claude"); math.Abs(rate-wantRate) > 1e-9 {
				t.Fatalf("success rate=%g want=%g", rate, wantRate)
			}
			if state, failures, _ := s.accountPool.GetCircuitBreaker().GetState("primary", "claude"); state != model.CircuitBreakerClosed || failures != wantFailures {
				t.Fatalf("breaker=%s failures=%d; want CLOSED/%d", state, failures, wantFailures)
			}
			if s.accountPool.GetCooldownTracker().IsCoolingDown("primary") {
				t.Fatal("transport failure became a model, quota or account denial")
			}
		})
	}
}

func TestOfficialTransportFailuresReportOnce(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	attempts := 0
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		attempts++
		return nil, errors.New("fixture connection lost")
	})}
	response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
	if response.Code != 502 {
		t.Fatalf("status=%d", response.Code)
	}
	_, rate := s.accountPool.GetTelemetry().GetEWMA("primary")
	if want := math.Pow(.95, float64(attempts)); math.Abs(rate-want) > 1e-9 {
		t.Fatalf("attempts=%d successRate=%g want=%g", attempts, rate, want)
	}
}

func proxyArgonQuota(id string, shared bool) model.AccountQuotaSnapshot {
	family, reset := "gemini", time.Now().Add(time.Hour).Unix()
	weekly := model.ModelQuotaInfo{ID: "gemini-weekly", Family: &family, Window: model.QuotaWindowWeekly, RemainingFraction: .8, Percentage: 80, ResetTimeEpochSeconds: &reset}
	five := weekly
	five.ID = "gemini-5h"
	five.Window = model.QuotaWindowFiveHour
	snap := model.AccountQuotaSnapshot{AccountID: id, FetchedAt: 100, Groups: []model.QuotaGroup{{Family: family, Buckets: []model.ModelQuotaInfo{weekly, five}}}}
	for _, id := range []string{"gemini-4-argon-high", "gemini-4-argon-medium", "gemini-4-argon-low"} {
		q := weekly
		q.ID = id
		snap.Models = append(snap.Models, q)
	}
	if !shared {
		weekly.ID = "gemini-argon-weekly"
		snap.Groups = append(snap.Groups, model.QuotaGroup{ID: model.QuotaGroupGeminiArgon, Family: family, Buckets: []model.ModelQuotaInfo{weekly}})
	}
	return snap
}

func runArgonFeedbackRequest(t *testing.T, s *Server) *httptest.ResponseRecorder {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(`{"model":"gemini-4-argon-high","contents":[{"role":"user","parts":[{"text":"hello"}]}]}`)).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer primary-token")
	recorder := httptest.NewRecorder()
	s.handleOfficialRequest(recorder, req)
	return recorder
}

func TestOfficialArgonFeedbackUsesAttemptStartSnapshot(t *testing.T) {
	for _, shared := range []bool{false, true} {
		t.Run(map[bool]string{false: "independent", true: "shared"}[shared], func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
			if err := s.accountStore.SaveQuotaSnapshot("primary", proxyArgonQuota("primary", shared)); err != nil {
				t.Fatal(err)
			}
			attempts := 0
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				attempts++
				fresh := proxyArgonQuota("primary", !shared)
				fresh.FetchedAt = 200
				if err := s.accountStore.SaveQuotaSnapshot("primary", fresh); err != nil {
					t.Fatal(err)
				}
				return &http.Response{StatusCode: 429, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"error":{"details":[{"reason":"QUOTA_EXHAUSTED"}]}}`)), Request: r}, nil
			})}
			response := runArgonFeedbackRequest(t, s)
			if response.Code != 429 || attempts != 1 {
				t.Fatalf("status=%d attempts=%d", response.Code, attempts)
			}
			want, other := "quota/gemini-argon", "quota/gemini"
			if shared {
				want, other = other, want
			}
			ct := s.accountPool.GetCooldownTracker()
			if !ct.IsCoolingDown("primary", want) || ct.IsCoolingDown("primary", other) {
				t.Fatal("feedback followed refreshed quota pool instead of attempt-start pool")
			}
			_, ordinary := s.accountPool.GetTelemetry().GetEWMA("primary", "gemini")
			_, argon := s.accountPool.GetTelemetry().GetEWMA("primary", model.QuotaGroupGeminiArgon)
			if ordinary != 1 || argon != .95 {
				t.Fatalf("group telemetry ordinary=%g argon=%g", ordinary, argon)
			}
		})
	}
}

func TestArgonEnabledSingleAccountRequiresModelPermission(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyStickySession)
	if err := s.accountStore.SaveAccounts(s.accountStore.GetAccounts()[:1]); err != nil {
		t.Fatal(err)
	}
	called := false
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		called = true
		return nil, errors.New("must not contact upstream")
	})}
	response := runArgonFeedbackRequest(t, s)
	if called || response.Code != 429 || !strings.Contains(response.Body.String(), "gemini-4-argon-high") {
		t.Fatalf("called=%t status=%d body=%s", called, response.Code, response.Body.String())
	}
}

func TestOfficialDisabledPassthroughIgnoresPoolState(t *testing.T) {
	for _, strategy := range []model.AccountSelectionStrategy{model.StrategyFailoverRelay, model.StrategyResetFirst, model.StrategyStickySession, model.StrategyRoundRobin} {
		for _, condition := range []string{"healthy quota", "missing quota", "zero quota", "unknown Argon"} {
			t.Run(string(strategy)+"/"+condition, func(t *testing.T) {
				s := newOfficialRecoverySandbox(t, strategy)
				if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.Enabled = false; return nil }); err != nil {
					t.Fatal(err)
				}
				snap, _ := s.accountStore.GetQuotaSnapshot("backup")
				if condition == "missing quota" {
					snap.Models, snap.Groups = nil, nil
				} else if condition == "zero quota" {
					snap.Models[2].RemainingFraction, snap.Models[2].Percentage, snap.Models[2].IsExhausted = 0, 0, true
				}
				if err := s.accountStore.SaveQuotaSnapshot("backup", snap); err != nil {
					t.Fatal(err)
				}
				s.accountPool.MarkCooldown("backup", time.Hour)
				breaker := s.accountPool.GetCircuitBreaker()
				for range pool.FailuresToTrip {
					breaker.RecordFailure("backup", "claude", 503)
				}
				_, _, retryAt := breaker.GetState("backup", "claude")
				s.inFlightRegistry = NewInFlightRegistry()
				t.Cleanup(s.inFlightRegistry.Close)
				attempts := 0
				s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
					attempts++
					if r.Header.Get("Authorization") != "Bearer backup-token" {
						t.Fatal("disabled forwarding borrowed the Studio primary token")
					}
					sessions := s.inFlightRegistry.GetActiveSessions()
					if len(sessions) != 1 || sessions[0].AccountID != "backup" || sessions[0].RoutingStrategy != "" || sessions[0].IsRelayed {
						t.Fatalf("disabled attribution=%+v", sessions)
					}
					return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`)), Request: r}, nil
				})}
				var response *httptest.ResponseRecorder
				if condition == "unknown Argon" {
					req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(`{"model":"gemini-4-argon-high"}`))
					req.Header.Set("Authorization", "Bearer backup-token")
					response = httptest.NewRecorder()
					s.handleOfficialRequest(response, req)
				} else {
					response = runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "backup-token")
				}
				if attempts != 1 || response.Code != 200 {
					t.Fatalf("attempts=%d status=%d body=%s", attempts, response.Code, response.Body.String())
				}
				if latency, rate := s.accountPool.GetTelemetry().GetEWMA("backup"); latency != pool.DefaultBaselineLatencyMs || rate != 1 {
					t.Fatalf("disabled request produced pool feedback: latency=%g rate=%g", latency, rate)
				}
				state, failures, after := breaker.GetState("backup", "claude")
				if state != model.CircuitBreakerOpen || failures != pool.FailuresToTrip || !after.Equal(retryAt) || !s.accountPool.GetCooldownTracker().IsCoolingDown("backup") {
					t.Fatal("disabled forwarding altered cooldown/breaker state")
				}
			})
		}
	}
}

func TestOfficialEnabledSingleAccountStillChecksAdmission(t *testing.T) {
	for _, condition := range []string{"cooldown", "breaker", "missing quota", "zero quota"} {
		t.Run(condition, func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
			if err := s.accountStore.SaveAccounts(s.accountStore.GetAccounts()[1:]); err != nil {
				t.Fatal(err)
			}
			snap, _ := s.accountStore.GetQuotaSnapshot("backup")
			switch condition {
			case "cooldown":
				s.accountPool.MarkCooldown("backup", time.Hour)
			case "breaker":
				for range pool.FailuresToTrip {
					s.accountPool.GetCircuitBreaker().RecordFailure("backup", "claude", 503)
				}
			case "missing quota":
				snap.Models, snap.Groups = nil, nil
			case "zero quota":
				snap.Models[2].RemainingFraction, snap.Models[2].Percentage = 0, 0
			}
			if err := s.accountStore.SaveQuotaSnapshot("backup", snap); err != nil {
				t.Fatal(err)
			}
			attempts := 0
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				attempts++
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{}`)), Request: r}, nil
			})}
			response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "backup-token")
			if response.Code != 429 || attempts != 0 {
				t.Fatalf("enabled single account bypassed %s: status=%d attempts=%d", condition, response.Code, attempts)
			}
		})
	}
}

func TestMissingBYOKRouteDoesNotFeedbackOrBindPool(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyStickySession)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"claude-sonnet-4","session_id":"no-route","messages":[{"role":"user","content":"hello"}]}`))
	recorder := httptest.NewRecorder()
	s.handleChatCompletions(recorder, req)
	if recorder.Code != 404 {
		t.Fatalf("status=%d", recorder.Code)
	}
	if len(s.accountPool.GetSessionServingAccounts()) != 0 {
		t.Fatal("missing BYOK route occupied a pool binding")
	}
	latency, rate := s.accountPool.GetTelemetry().GetEWMA("primary")
	if latency != 400 || rate != 1 {
		t.Fatal("local route error was reported as upstream account attempt")
	}
}

func TestContextOverflowAndRateLimitInspection(t *testing.T) {
	for _, tc := range []struct {
		name             string
		status           int
		headers          http.Header
		body             string
		wantKind         string
		wantContextLimit int64
		wantRetryAfterMs int64
	}{
		{
			name:             "gemini_input_token_count_exceeds",
			status:           400,
			body:             `{"error":{"code":400,"status":"INVALID_ARGUMENT","message":"The input token count (1200000) exceeds the maximum number of tokens allowed (1048576)."}}`,
			wantKind:         "context_overflow",
			wantContextLimit: 1048576,
		},
		{
			name:             "openai_maximum_context_length",
			status:           400,
			body:             `{"error":{"code":"context_length_exceeded","message":"This model's maximum context length is 128000 tokens. However, your messages resulted in 135000 tokens."}}`,
			wantKind:         "context_overflow",
			wantContextLimit: 128000,
		},
		{
			name:             "prompt_exceeds_maximum_context_length",
			status:           400,
			body:             `{"error":{"message":"prompt exceeds maximum context length of 65536 tokens"}}`,
			wantKind:         "context_overflow",
			wantContextLimit: 65536,
		},
		{
			name:             "max_tokens_exceeded",
			status:           400,
			body:             `{"error":{"message":"max_tokens exceeded (limit: 8192)"}}`,
			wantKind:         "context_overflow",
			wantContextLimit: 8192,
		},
		{
			name:             "anthropic_prompt_too_long",
			status:           400,
			body:             `{"error":{"type":"invalid_request_error","message":"prompt is too long: 210000 tokens > 200000 maximum"}}`,
			wantKind:         "context_overflow",
			wantContextLimit: 200000,
		},
		{
			name:             "context_window_exceeded_on_500",
			status:           500,
			body:             `{"error":{"message":"context window exceeds limit of 32,768 tokens"}}`,
			wantKind:         "context_overflow",
			wantContextLimit: 32768,
		},
		{
			name:     "context_capacity_too_long",
			status:   413,
			body:     `{"error":{"message":"context capacity is too long for this model"}}`,
			wantKind: "context_overflow",
		},
		{
			name:     "exclude_context_deadline_exceeded",
			status:   500,
			body:     `{"error":{"status":"DEADLINE_EXCEEDED","message":"context deadline exceeded while calling upstream"}}`,
			wantKind: "",
		},
		{
			name:     "exclude_deadline_exceeded",
			status:   500,
			body:     `{"error":{"message":"Request failed: deadline exceeded"}}`,
			wantKind: "",
		},
		{
			name:     "exclude_stream_idle_timeout",
			status:   400,
			body:     `{"error":{"message":"upstream stream idle timeout after 120s"}}`,
			wantKind: "",
		},
		{
			name:     "429_quota_exhausted_current_quota",
			status:   429,
			body:     `{"error":{"code":"insufficient_quota","message":"You exceeded your current quota, please check your plan."}}`,
			wantKind: "quota_exhausted",
		},
		{
			name:             "429_rate_limited_header_retry_after",
			status:           429,
			headers:          http.Header{"Retry-After": []string{"12"}},
			body:             `{"error":{"status":"RESOURCE_EXHAUSTED","message":"Resource has been exhausted."}}`,
			wantKind:         "rate_limited",
			wantRetryAfterMs: 12000,
		},
		{
			name:             "429_rate_limited_details_retry_delay",
			status:           429,
			body:             `{"error":{"status":"RESOURCE_EXHAUSTED","message":"Resource has been exhausted.","details":[{"reason":"RATE_LIMIT_EXHAUSTED","retryDelay":"15s"}]}}`,
			wantKind:         "rate_limited",
			wantRetryAfterMs: 15000,
		},
		{
			name:             "429_rate_limited_body_retry_in_seconds",
			status:           429,
			body:             `{"error":{"message":"Too many requests. Please retry in 3.5s."}}`,
			wantKind:         "rate_limited",
			wantRetryAfterMs: 3500,
		},
		{
			name:             "429_rate_limited_body_compound_retry_duration",
			status:           429,
			body:             `{"error":{"message":"Rate limit reached (RPM). Try again in 1m30s."}}`,
			wantKind:         "rate_limited",
			wantRetryAfterMs: 90000,
		},
		{
			name:     "429_httpmethod_does_not_false_match_tpm",
			status:   429,
			body:     `{"error":{"message":"httpmethod rejected"}}`,
			wantKind: "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := &http.Response{
				StatusCode: tc.status,
				Header:     tc.headers,
				Body:       io.NopCloser(strings.NewReader(tc.body)),
			}
			if resp.Header == nil {
				resp.Header = make(http.Header)
			}
			got := inspectRelayResponse(resp)
			if got.FailureKind != tc.wantKind || got.ContextLimit != tc.wantContextLimit || got.RetryAfterMs != tc.wantRetryAfterMs {
				t.Fatalf("got=%+v want=(kind=%q limit=%d retryMs=%d)", got, tc.wantKind, tc.wantContextLimit, tc.wantRetryAfterMs)
			}
			replayed, err := io.ReadAll(resp.Body)
			if err != nil || string(replayed) != tc.body {
				t.Fatalf("body replay corrupted: err=%v body=%q", err, string(replayed))
			}
			_ = resp.Body.Close()
		})
	}
}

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

func TestStickySessionModelUnsupportedFailoverAndIsolation(t *testing.T) {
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
			return &http.Response{
				StatusCode: http.StatusBadRequest,
				Header:     http.Header{"Content-Type": {"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"error":{"code":400,"status":"INVALID_ARGUMENT","message":"Thinking level is unsupported: THINKING_LEVEL_XHIGH"}}`)),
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

	send := func(sessionID, modelID string) *httptest.ResponseRecorder {
		body := `{"model":"` + modelID + `","session_id":"` + sessionID + `","contents":[{"role":"user","parts":[{"text":"hi"}]}]}`
		req := httptest.NewRequest(http.MethodPost, "/v1internal:streamGenerateContent", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer primary-token")
		rec := httptest.NewRecorder()
		s.handleOfficialRequest(rec, req)
		return rec
	}

	// 1. xhigh-session 命中 primary 报 400 Thinking level is unsupported，应自动切往 backup 成功。
	rec := send("xhigh-session", "gemini-4-hydrogen-xhigh")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected failover success, got status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !reflect.DeepEqual(seenAuths, []string{"Bearer primary-token", "Bearer backup-token"}) {
		t.Fatalf("seenAuths=%v, want [primary -> backup]", seenAuths)
	}
	if !reflect.DeepEqual(refreshedAccounts, []string{"primary"}) {
		t.Fatalf("refreshedAccounts=%v, want [primary]", refreshedAccounts)
	}

	// 2. primary 仅在 xhigh 单模型冷却，gemini 族与 high 档位健康、断路器零失败；兄弟会话绑定必须保留。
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
		t.Fatalf("xhigh-session binding = (%q, %v), want (backup, true)", bound, ok)
	}
	if bound, ok := sticky.GetBoundAccount("other-high-session", "gemini"); !ok || bound != "primary" {
		t.Fatalf("sibling session binding was broken: (%q, %v), want (primary, true)", bound, ok)
	}

	// 3. 当 backup 也对 xhigh 返回不支持后，预检应诊断为 MODEL_UNSUPPORTED 而非 ALL_RATE_LIMITED。
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusBadRequest,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"error":{"code":400,"status":"INVALID_ARGUMENT","message":"Thinking level is unsupported: THINKING_LEVEL_XHIGH"}}`)),
			Request:    r,
		}, nil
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

func TestServerOverloadedAndRetryableStreamPreflight(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyResetFirst)
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"primary", "backup"} {
		if err := s.accountStore.SaveQuotaSnapshot(id, proxyArgonQuota(id, false)); err != nil {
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
		if state, failures, _ := s.accountPool.GetCircuitBreaker().GetState(id, model.QuotaGroupGeminiArgon); state != model.CircuitBreakerClosed || failures != 0 {
			t.Fatalf("account %s breaker polluted: state=%s failures=%d", id, state, failures)
		}
		if s.accountPool.GetCooldownTracker().IsCoolingDown(id, model.QuotaGroupGeminiArgon) {
			t.Fatalf("account %s unexpectedly cooled down", id)
		}
		if _, rate := s.accountPool.GetTelemetry().GetEWMA(id, model.QuotaGroupGeminiArgon); rate != 1 {
			t.Fatalf("account %s EWMA penalized: %g", id, rate)
		}
	}

	// 2. 全池断路器处于熔断/单探针占满（非 429 冷却）时，流式预检返回真实 HTTP 503 + Retry-After，不伪装成 HTTP 200 或 429
	breaker := s.accountPool.GetCircuitBreaker()
	var leases []*model.RelayReservation
	for _, id := range []string{"primary", "backup"} {
		for range pool.FailuresToTrip {
			breaker.RecordFailure(id, model.QuotaGroupGeminiArgon, http.StatusServiceUnavailable)
		}
	}
	for _, id := range []string{"primary", "backup"} {
		_, _, retryAt := breaker.GetState(id, model.QuotaGroupGeminiArgon)
		if wait := time.Until(retryAt); wait > 0 {
			time.Sleep(wait + 5*time.Millisecond)
		}
		if lease, ok := breaker.AcquireLease(id, model.QuotaGroupGeminiArgon); ok && lease != nil {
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
	s.accountPool.MarkCooldown("primary", 30*time.Second, model.QuotaGroupGeminiArgon)
	s.accountPool.MarkCooldown("backup", 30*time.Second, model.QuotaGroupGeminiArgon)
	rec429 := sendStream()
	if rec429.Code != http.StatusTooManyRequests || rec429.Header().Get("Retry-After") == "" {
		t.Fatalf("transient 429 stream preflight: status=%d Retry-After=%q body=%s", rec429.Code, rec429.Header().Get("Retry-After"), rec429.Body.String())
	}

	// 4. 全池真正配额耗尽（0%）时，流式预检仍保留 HTTP 200 SSE 清晰错误帧以立即终止重试
	s.accountPool.ClearCooldown("primary")
	s.accountPool.ClearCooldown("backup")
	for _, id := range []string{"primary", "backup"} {
		snap := proxyArgonQuota(id, false)
		snap.Groups[1].Buckets[0].RemainingFraction = 0
		snap.Groups[1].Buckets[0].Percentage = 0
		snap.Groups[1].Buckets[0].IsExhausted = true
		if err := s.accountStore.SaveQuotaSnapshot(id, snap); err != nil {
			t.Fatal(err)
		}
	}
	recExhausted := sendStream()
	if recExhausted.Code != http.StatusOK || !strings.Contains(recExhausted.Body.String(), "额度已耗尽") {
		t.Fatalf("truly exhausted stream preflight: status=%d body=%s", recExhausted.Code, recExhausted.Body.String())
	}
}
