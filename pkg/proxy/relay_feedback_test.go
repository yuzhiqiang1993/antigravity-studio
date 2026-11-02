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
		{"ambiguous", `{"error":{"status":"RESOURCE_EXHAUSTED","message":"rate limit exceeded"}}`, "", 429},
		{"quota", `{"error":{"details":[{"reason":"WEEKLY_QUOTA_EXHAUSTED"}]}}`, "quota_exhausted", 429},
		{"weekly message", `{"error":{"message":"Weekly quota exhausted"}}`, "quota_exhausted", 429},
		{"model denied", `{"error":{"message":"model not enabled"}}`, "", 403},
		{"revoked", `{"error":{"details":[{"reason":"CREDENTIALS_REVOKED"}]}}`, "account_unavailable", 401},
		{"unstructured", `weekly quota exhausted`, "", 429},
		{"oversized", strings.Repeat("x", 100000), "", 429},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}
			if got := relayFailureKind(resp); got != tc.want {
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

func TestArgonNoAccountFailsWithoutRelayOrModelFallback(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyStickySession)
	if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.Enabled = false; return nil }); err != nil {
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

func TestRelayDisabledOrdinaryRoutingDenialIsNotTokenPassthrough(t *testing.T) {
	for _, condition := range []string{"shared quota exhausted", "model denied", "account denied", "independent Argon exhausted", "no managed accounts", "model permission missing"} {
		t.Run(condition, func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyStickySession)
			if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.Enabled = false; return nil }); err != nil {
				t.Fatal(err)
			}
			shared := condition != "independent Argon exhausted"
			snapshot := proxyArgonQuota("primary", shared)
			if condition != "model permission missing" {
				snapshot.Models = append(snapshot.Models, model.ModelQuotaInfo{ID: "gemini-2.5-pro", Window: model.QuotaWindowUnknown})
			}
			if err := s.accountStore.SaveQuotaSnapshot("primary", snapshot); err != nil {
				t.Fatal(err)
			}
			switch condition {
			case "shared quota exhausted", "independent Argon exhausted":
				s.accountPool.BeginRelayAttempt("primary", "gemini-4-argon-high").Complete(&model.RelayResult{StatusCode: 429, FailureKind: "quota_exhausted"})
			case "model denied":
				s.accountPool.BeginRelayAttempt("primary", "gemini-2.5-pro").Complete(&model.RelayResult{StatusCode: 403})
			case "account denied":
				s.accountPool.BeginRelayAttempt("primary", "gemini-4-argon-high").Complete(&model.RelayResult{StatusCode: 403, FailureKind: "account_unavailable"})
			case "no managed accounts":
				if err := s.accountStore.SaveAccounts(nil); err != nil {
					t.Fatal(err)
				}
			}
			attempts := 0
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				attempts++
				if r.Header.Get("Authorization") != "Bearer primary-token" {
					t.Errorf("legacy incoming token changed: %s", r.Header.Get("Authorization"))
				}
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`)), Request: r}, nil
			})}
			req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(`{"model":"gemini-2.5-pro","contents":[{"role":"user","parts":[{"text":"hello"}]}]}`))
			req.Header.Set("Authorization", "Bearer primary-token")
			response := httptest.NewRecorder()
			s.handleOfficialRequest(response, req)
			allowed := condition == "independent Argon exhausted" || condition == "no managed accounts"
			if allowed {
				if attempts != 1 || response.Code != 200 {
					t.Fatalf("legacy/isolation compatibility changed: attempts=%d status=%d", attempts, response.Code)
				}
			} else if attempts != 0 || response.Code != 429 {
				t.Fatalf("managed denial leaked incoming token upstream: attempts=%d status=%d", attempts, response.Code)
			}
			if condition == "model permission missing" && !strings.Contains(response.Body.String(), "没有已确认支持模型 gemini-2.5-pro") {
				t.Fatalf("missing model permission reason: %s", response.Body.String())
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
