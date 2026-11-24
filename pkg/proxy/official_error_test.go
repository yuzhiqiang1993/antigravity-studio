package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/sse"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestOfficialErrorActivity(t *testing.T) {
	longMessage := strings.Repeat("错", 400)
	for _, tc := range []struct {
		name, path, body, want, wantFailureKind string
		retry                                   bool
	}{
		{"google error", "/v1internal:generateContent", `{"error":{"code":400,"message":"具体错误","status":"SECRET_STATUS","details":[{"secret":"SECRET_DETAIL"}]},"other":"SECRET_OTHER"}`, "具体错误", "", false},
		{"stream path with JSON error", "/v1internal:streamGenerateContent", `{"error":{"message":"stream error"}}`, "stream error", "", false},
		{"stream path with thinking level unsupported", "/v1internal:streamGenerateContent", `{"error":{"code":400,"status":"INVALID_ARGUMENT","message":"Thinking level is unsupported: THINKING_LEVEL_XHIGH"}}`, "Thinking level is unsupported: THINKING_LEVEL_XHIGH", "model_unsupported", false},
		{"long unicode message", "/v1internal:generateContent", `{"error":{"message":"` + longMessage + `"}}`, strings.Repeat("错", 341), "", false},
		{"oversized body", "/v1internal:generateContent", `{"error":{"message":"small"},"other":"` + strings.Repeat("x", maxOfficialErrorBodyBytes) + `"}`, "上游返回状态码 400", "", false},
		{"malformed JSON", "/v1internal:generateContent", `{"error":{"message":"secret"}`, "上游返回状态码 400", "", false},
		{"wrong structure", "/v1internal:generateContent", `{"message":"secret","error":{"message":{"text":"secret"}}}`, "上游返回状态码 400", "", false},
		{"empty message", "/v1internal:generateContent", `{"error":{"message":" \n "}}`, "上游返回状态码 400", "", false},
		{"invalid UTF-8", "/v1internal:generateContent", "{\"error\":{\"message\":\"" + string([]byte{0xff}) + "\"}}", "上游返回状态码 400", "", false},
		{"control characters", "/v1internal:generateContent", `{"error":{"message":"first\nsecond\u0000third"}}`, "first second third", "", false},
		{"final retry only", "/v1internal:generateContent", `{"error":{"message":"final error"}}`, "final error", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
			s.accountPool = nil
			activity, err := store.NewActivityStore(store.NewAppDataPaths(t.TempDir()))
			if err != nil {
				t.Fatal(err)
			}
			defer activity.Close()
			s.activityStore = activity
			if err := s.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.ActivityPersistenceEnabled = true
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			attempts := 0
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(*http.Request) (*http.Response, error) {
				attempts++
				status, body := http.StatusBadRequest, tc.body
				if tc.retry && attempts == 1 {
					status, body = http.StatusServiceUnavailable, `{"error":{"message":"earlier error"}}`
				}
				return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}, "X-Secret": {"header-secret"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			w := runOfficialRecoveryRequest(t, s, tc.path, "primary-token")
			if w.Code != http.StatusBadRequest || w.Body.String() != tc.body || w.Header().Get("X-Secret") != "header-secret" {
				t.Fatalf("passthrough: status=%d body matches=%v header=%q", w.Code, w.Body.String() == tc.body, w.Header().Get("X-Secret"))
			}
			wantAttempts := 1
			if tc.retry {
				wantAttempts = 2
			}
			if attempts != wantAttempts {
				t.Fatalf("attempts=%d want %d", attempts, wantAttempts)
			}
			deadline := time.Now().Add(3 * time.Second)
			for {
				page, err := activity.QueryLogs(1, 20, "", "", 0)
				if err != nil {
					t.Fatal(err)
				}
				for _, entry := range page.Items {
					if entry.StatusCode != http.StatusBadRequest {
						continue
					}
					if entry.ErrorMessage == nil || *entry.ErrorMessage != tc.want || !utf8.ValidString(*entry.ErrorMessage) || len(*entry.ErrorMessage) > maxOfficialErrorMessageBytes {
						t.Fatalf("error message = %v, want %q", entry.ErrorMessage, tc.want)
					}
					if entry.ErrorSource == nil || *entry.ErrorSource != "UPSTREAM_RESPONSE" || entry.RetryCount != wantAttempts-1 {
						t.Fatalf("source/retries: %+v", entry)
					}
					var meta map[string]any
					if entry.ExtraMetadataJSON != nil {
						_ = json.Unmarshal([]byte(*entry.ExtraMetadataJSON), &meta)
					}
					gotKind, _ := meta["failure_kind"].(string)
					if gotKind != tc.wantFailureKind {
						t.Fatalf("failure_kind = %q, want %q (meta=%v)", gotKind, tc.wantFailureKind, meta)
					}
					return
				}
				if time.Now().After(deadline) {
					t.Fatal("no completed activity")
				}
				time.Sleep(20 * time.Millisecond)
			}
		})
	}
}

func TestOfficialCatalogReadFailureReturnsBadGateway(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for _, direct := range []bool{false, true} {
			name := "disabled"
			if enabled {
				name = "enabled"
			}
			if direct {
				name += "/catalog-request"
			} else {
				name += "/official-handler"
			}
			t.Run(name, func(t *testing.T) {
				s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
				if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.Enabled = enabled; return nil }); err != nil {
					t.Fatal(err)
				}
				attempts := 0
				s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
					attempts++
					body := io.MultiReader(strings.NewReader(`{"models":{"partial":{"displayName":"partial-catalog"}}}`),
						officialErrorReaderFunc(func([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }))
					return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(body), Request: r}, nil
				})}
				probe := catalog.NewProbeWithHTTPDoer(s.httpClient)
				const cached = `{"models":{"cached":{"displayName":"cached-catalog"}}}`
				if err := probe.SetRawCatalog(cached, nil); err != nil {
					t.Fatal(err)
				}
				s.SetCatalogProbe(probe)
				const path = "/v1internal:fetchAvailableModels"
				req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
				req.Header.Set("Authorization", "Bearer backup-token")
				response := httptest.NewRecorder()
				if direct {
					s.handleOfficialCatalogRequest(response, req, path)
				} else {
					s.handleOfficialRequest(response, req)
				}
				body := response.Body.String()
				if response.Code != http.StatusBadGateway || attempts != 1 || !strings.Contains(body, io.ErrUnexpectedEOF.Error()) ||
					strings.Contains(body, "cached-catalog") || strings.Contains(body, "partial-catalog") {
					t.Fatalf("status=%d attempts=%d body=%q; want explicit 502 without partial/cached success", response.Code, attempts, body)
				}
				if probe.RawBody() != cached {
					t.Fatal("failed response overwrote the cached catalog")
				}
			})
		}
	}
}

type officialErrorReadFailure struct{ read bool }

func (r *officialErrorReadFailure) Read(p []byte) (int, error) {
	if !r.read {
		r.read = true
		return copy(p, `{"error":{"message":"incomplete"}}`), nil
	}
	return 0, errOfficialFixtureRead
}

var errOfficialFixtureRead = errors.New("upstream read failure")

type officialErrorReaderFunc func([]byte) (int, error)

func (f officialErrorReaderFunc) Read(p []byte) (int, error) { return f(p) }

func TestOfficialErrorCaptureStreaming(t *testing.T) {
	w := httptest.NewRecorder()
	reads := 0
	capture := &officialErrorCapture{reader: officialErrorReaderFunc(func(p []byte) (int, error) {
		reads++
		switch reads {
		case 1:
			return copy(p, `{"error":`), nil
		case 2:
			if w.Body.String() != `{"error":` || !w.Flushed {
				t.Fatal("first chunk was not flushed before the next upstream read")
			}
			return copy(p, `{"message":"stream failure"}}`), nil
		default:
			return 0, io.EOF
		}
	})}
	_, err := sse.StreamSSEThroughWithStart(w, capture, time.Now(), nil)
	if !errors.Is(err, sse.ErrIncompleteSSE) || w.Body.String() != `{"error":{"message":"stream failure"}}` || capture.message() != "stream failure" {
		t.Fatalf("body=%q error=%v message=%q", w.Body.String(), err, capture.message())
	}
}

func TestOfficialErrorCaptureCancellation(t *testing.T) {
	capture := &officialErrorCapture{reader: officialErrorReaderFunc(func([]byte) (int, error) {
		return 0, context.Canceled
	})}
	transport := &responseTransportReader{Reader: capture}
	_, err := sse.StreamSSEThroughWithStart(httptest.NewRecorder(), transport, time.Now(), nil)
	if !errors.Is(err, context.Canceled) || transport.errorSource(err) != "UPSTREAM_TRANSPORT" || capture.message() != "" {
		t.Fatalf("error=%v source=%q message=%q", err, transport.errorSource(err), capture.message())
	}
}

func TestOfficialErrorCaptureReadFailure(t *testing.T) {
	capture := &officialErrorCapture{reader: &officialErrorReadFailure{}}
	buf := make([]byte, 128)
	n, err := capture.Read(buf)
	if err != nil || string(buf[:n]) != `{"error":{"message":"incomplete"}}` {
		t.Fatalf("first read: %q, %v", buf[:n], err)
	}
	_, err = capture.Read(buf)
	if !errors.Is(err, errOfficialFixtureRead) || capture.message() != "" {
		t.Fatalf("error=%v message=%q", err, capture.message())
	}
}

type trackingReadCloser struct {
	readFn func([]byte) (int, error)
	closed bool
}

func (r *trackingReadCloser) Read(p []byte) (int, error) {
	return r.readFn(p)
}

func (r *trackingReadCloser) Close() error {
	r.closed = true
	return nil
}

type failingResponseWriter struct {
	header http.Header
}

func (w *failingResponseWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *failingResponseWriter) WriteHeader(int) {}

func (w *failingResponseWriter) Write([]byte) (int, error) {
	return 0, errors.New("downstream broken pipe")
}

func TestStreamSSEThroughCloseDelegationAndEOFTail(t *testing.T) {
	rc := &trackingReadCloser{
		readFn: func(p []byte) (int, error) {
			return copy(p, "data: {\"candidates\":[{\"finishReason\":\"STOP\",\"content\":{\"parts\":[{\"text\":\"ok\"}]}}]}\n\n"), io.EOF
		},
	}
	capture := &officialErrorCapture{reader: rc}
	transport := &responseTransportReader{Reader: capture}

	w := httptest.NewRecorder()
	metrics, err := sse.StreamSSEThroughWithStart(w, transport, time.Now(), nil)
	if err != nil || metrics == nil || !strings.Contains(w.Body.String(), `"ok"`) || metrics.OutputText != "ok" {
		t.Fatalf("unexpected result on single-read EOF tail: err=%v body=%q metrics=%+v", err, w.Body.String(), metrics)
	}

	rcFail := &trackingReadCloser{
		readFn: func(p []byte) (int, error) {
			return copy(p, "data: {\"candidates\":[]}\n\n"), nil
		},
	}
	captureFail := &officialErrorCapture{reader: rcFail}
	transportFail := &responseTransportReader{Reader: captureFail}
	_, err = sse.StreamSSEThroughWithStart(&failingResponseWriter{}, transportFail, time.Now(), nil)
	if err == nil || !rcFail.closed {
		t.Fatalf("err=%v closed=%v; want downstream error and underlying Close() called", err, rcFail.closed)
	}
}

func TestPrependResponseBodyPreservesCloser(t *testing.T) {
	rc := &trackingReadCloser{
		readFn: func(p []byte) (int, error) {
			return copy(p, "tail"), io.EOF
		},
	}
	resp := &http.Response{Body: rc}
	prependResponseBody(resp, []byte("head-"))
	all, err := io.ReadAll(resp.Body)
	if err != nil || string(all) != "head-tail" {
		t.Fatalf("read=%q err=%v; want head-tail", string(all), err)
	}
	if err := resp.Body.Close(); err != nil || !rc.closed {
		t.Fatalf("close err=%v closed=%v; want underlying Close() called", err, rc.closed)
	}
}

func TestOfficialModelDispatchRoutingAndPreflightError(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	borrowFalse := false
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig = model.AccountPoolRelayConfig{
			Enabled:               true,
			ModelDispatchEnabled:  true,
			Strategy:              model.StrategyFailoverRelay,
			CandidateMinPercent:   5,
			ModelPriorityFallback: &borrowFalse,
			ModelPreferredAccounts: map[string][]string{
				"claude-sonnet-4": {"backup"},
			},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	var seenAuths []string
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(req *http.Request) (*http.Response, error) {
		seenAuths = append(seenAuths, req.Header.Get("Authorization"))
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"candidates":[]}`)),
		}, nil
	})}

	// 1. 即使请求带 primary-token，模型优先账号规则应将 claude-sonnet-4 优先路由至 backup
	okResp := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
	if okResp.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", okResp.Code, okResp.Body.String())
	}
	if len(seenAuths) != 1 || seenAuths[0] != "Bearer backup-token" {
		t.Fatalf("seenAuths=%v, want [Bearer backup-token]", seenAuths)
	}

	// 2. 优先账号设为 primary 但已从可用账号池排除，且关闭借用其他账号时，预检直接返回 429 并提示「模型优先账号」
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"primary"}
		cfg.AccountPoolRelayConfig.ModelPreferredAccounts = map[string][]string{
			"claude-sonnet-4": {"primary"},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	denyResp := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
	if denyResp.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on policy restriction, got %d body=%s", denyResp.Code, denyResp.Body.String())
	}
	if !strings.Contains(denyResp.Body.String(), "模型优先账号") || !strings.Contains(denyResp.Body.String(), "claude-sonnet-4") {
		t.Fatalf("unexpected preflight error body: %s", denyResp.Body.String())
	}
}
