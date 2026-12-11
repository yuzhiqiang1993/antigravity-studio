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

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
)

func TestBYOKResponseDelayedHeadersAndNonStreamErrorJSON(t *testing.T) {
	makeUpstreamHeaders := func() http.Header {
		h := make(http.Header)
		h.Set("Content-Type", "application/json")
		h.Set("Cache-Control", "public, max-age=3600")
		h.Set("ETag", `"upstream-etag-200"`)
		h.Set("Last-Modified", "Wed, 21 Oct 2025 07:28:00 GMT")
		h.Set("Content-Disposition", `attachment; filename="resp.json"`)
		h.Set("Content-Range", "bytes 0-99/100")
		h.Set("Content-Encoding", "gzip")
		h.Set("Content-Length", "123")
		h.Set("X-Accel-Buffering", "yes")
		h.Set("X-Request-Id", "req-upstream-1")
		return h
	}

	assertNoRepresentationHeaders := func(t *testing.T, h http.Header) {
		t.Helper()
		for _, key := range []string{
			"Cache-Control", "ETag", "Last-Modified", "Content-Disposition",
			"Content-Range", "Content-Encoding", "Content-Length", "X-Accel-Buffering",
		} {
			if got := h.Get(key); got != "" {
				t.Fatalf("leaked upstream representation header %s=%q", key, got)
			}
		}
	}

	for _, tc := range []struct {
		name       string
		downstream codec.DownstreamProtocol
		path       string
		checkJSON  func(t *testing.T, raw []byte)
	}{
		{
			name:       "gemini",
			downstream: codec.DownstreamGemini,
			path:       "/v1internal:generateContent",
			checkJSON: func(t *testing.T, raw []byte) {
				var doc struct {
					Error struct {
						Code    int    `json:"code"`
						Status  string `json:"status"`
						Message string `json:"message"`
					} `json:"error"`
				}
				if err := json.Unmarshal(raw, &doc); err != nil || doc.Error.Code != http.StatusBadGateway || doc.Error.Status != "UNAVAILABLE" || doc.Error.Message == "" {
					t.Fatalf("unexpected gemini error json: err=%v body=%s", err, raw)
				}
			},
		},
		{
			name:       "anthropic",
			downstream: codec.DownstreamAnthropic,
			path:       "/v1/messages",
			checkJSON: func(t *testing.T, raw []byte) {
				var doc struct {
					Type  string `json:"type"`
					Error struct {
						Type    string `json:"type"`
						Message string `json:"message"`
					} `json:"error"`
				}
				if err := json.Unmarshal(raw, &doc); err != nil || doc.Type != "error" || doc.Error.Type != "api_error" || doc.Error.Message == "" {
					t.Fatalf("unexpected anthropic error json: err=%v body=%s", err, raw)
				}
			},
		},
		{
			name:       "openai",
			downstream: codec.DownstreamOpenAIChat,
			path:       "/v1/chat/completions",
			checkJSON: func(t *testing.T, raw []byte) {
				var doc struct {
					Error struct {
						Type    string `json:"type"`
						Code    int    `json:"code"`
						Message string `json:"message"`
					} `json:"error"`
				}
				if err := json.Unmarshal(raw, &doc); err != nil || doc.Error.Type != "upstream_error" || doc.Error.Code != http.StatusBadGateway || doc.Error.Message == "" {
					t.Fatalf("unexpected openai error json: err=%v body=%s", err, raw)
				}
			},
		},
	} {
		t.Run("read failure/"+tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, tc.path, nil)
			p := &byokPipeline{
				server: &Server{},
				in:     byokForwardInput{w: w, r: r, requestedModelID: "m1"},
				route: &byok.BYOKRoute{
					VariantID: "v1",
					Provider:  model.Provider{Protocol: model.ProtocolOpenAIChatCompletions},
				},
				exec:            &codec.ResolvedExecution{TargetUpstreamModelID: "m1"},
				downstream:      tc.downstream,
				convertProtocol: true,
				diag:            model.NewDiagnosticCollector(),
			}
			p.deliverResponse(&http.Response{
				StatusCode: http.StatusOK,
				Header:     makeUpstreamHeaders(),
				Body:       io.NopCloser(errReader{err: io.ErrUnexpectedEOF}),
			})
			if w.Code != http.StatusBadGateway || p.result.statusCode != http.StatusBadGateway {
				t.Fatalf("status = %d / %d, want 502", w.Code, p.result.statusCode)
			}
			if ct := w.Header().Get("Content-Type"); ct != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", ct)
			}
			assertNoRepresentationHeaders(t, w.Header())
			tc.checkJSON(t, w.Body.Bytes())
		})

		t.Run("conversion failure/"+tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, tc.path, nil)
			p := &byokPipeline{
				server: &Server{},
				in:     byokForwardInput{w: w, r: r, requestedModelID: "m1"},
				route: &byok.BYOKRoute{
					VariantID: "v1",
					Provider:  model.Provider{Protocol: model.ProtocolOpenAIChatCompletions},
				},
				exec:            &codec.ResolvedExecution{TargetUpstreamModelID: "m1"},
				downstream:      tc.downstream,
				convertProtocol: true,
				diag:            model.NewDiagnosticCollector(),
			}
			p.deliverResponse(&http.Response{
				StatusCode: http.StatusOK,
				Header:     makeUpstreamHeaders(),
				Body:       io.NopCloser(strings.NewReader(`{not-valid-json`)),
			})
			if w.Code != http.StatusBadGateway || p.result.statusCode != http.StatusBadGateway {
				t.Fatalf("status = %d / %d, want 502", w.Code, p.result.statusCode)
			}
			if ct := w.Header().Get("Content-Type"); ct != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", ct)
			}
			assertNoRepresentationHeaders(t, w.Header())
			tc.checkJSON(t, w.Body.Bytes())
		})
	}

	t.Run("read canceled returns 499 with clean headers", func(t *testing.T) {
		w := httptest.NewRecorder()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		r := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", nil).WithContext(ctx)
		p := &byokPipeline{
			server: &Server{},
			in:     byokForwardInput{w: w, r: r, requestedModelID: "m1"},
			route: &byok.BYOKRoute{
				VariantID: "v1",
				Provider:  model.Provider{Protocol: model.ProtocolOpenAIChatCompletions},
			},
			exec:            &codec.ResolvedExecution{TargetUpstreamModelID: "m1"},
			downstream:      codec.DownstreamGemini,
			convertProtocol: true,
			diag:            model.NewDiagnosticCollector(),
		}
		p.deliverResponse(&http.Response{
			StatusCode: http.StatusOK,
			Header:     makeUpstreamHeaders(),
			Body:       io.NopCloser(errReader{err: context.Canceled}),
		})
		if w.Code != 499 || p.result.statusCode != 499 || w.Body.Len() != 0 {
			t.Fatalf("canceled status=%d/%d body=%q", w.Code, p.result.statusCode, w.Body.String())
		}
		assertNoRepresentationHeaders(t, w.Header())
		if ct := w.Header().Get("Content-Type"); ct != "" {
			t.Fatalf("499 should not leak Content-Type=%q", ct)
		}
	})

	t.Run("converted success keeps safe headers and strips representation headers", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", nil)
		p := &byokPipeline{
			server: &Server{},
			in:     byokForwardInput{w: w, r: r, requestedModelID: "m1"},
			route: &byok.BYOKRoute{
				VariantID: "v1",
				Provider:  model.Provider{Protocol: model.ProtocolOpenAIChatCompletions},
			},
			exec:            &codec.ResolvedExecution{TargetUpstreamModelID: "m1"},
			downstream:      codec.DownstreamGemini,
			convertProtocol: true,
			diag:            model.NewDiagnosticCollector(),
		}
		p.deliverResponse(&http.Response{
			StatusCode: http.StatusOK,
			Header:     makeUpstreamHeaders(),
			Body:       io.NopCloser(strings.NewReader(`{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)),
		})
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "ok") {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		assertNoRepresentationHeaders(t, w.Header())
		if got := w.Header().Get("X-Request-Id"); got != "req-upstream-1" {
			t.Fatalf("safe metadata header X-Request-Id = %q, want req-upstream-1", got)
		}
	})

	t.Run("passthrough preserves upstream headers", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		p := &byokPipeline{
			server: &Server{},
			in:     byokForwardInput{w: w, r: r, requestedModelID: "m1"},
			route: &byok.BYOKRoute{
				VariantID: "v1",
				Provider:  model.Provider{Protocol: model.ProtocolOpenAIChatCompletions},
			},
			exec:            &codec.ResolvedExecution{TargetUpstreamModelID: "m1"},
			downstream:      codec.DownstreamOpenAIChat,
			convertProtocol: false,
			diag:            model.NewDiagnosticCollector(),
		}
		h := makeUpstreamHeaders()
		h.Del("Content-Encoding")
		p.deliverResponse(&http.Response{
			StatusCode: http.StatusOK,
			Header:     h,
			Body:       io.NopCloser(strings.NewReader(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`)),
		})
		if w.Code != http.StatusOK || w.Header().Get("ETag") != `"upstream-etag-200"` || w.Header().Get("X-Request-Id") != "req-upstream-1" {
			t.Fatalf("passthrough headers mismatch: code=%d headers=%v", w.Code, w.Header())
		}
	})
}

func TestBYOKStreamHTTPErrorClearsAllRepresentationHeaders(t *testing.T) {
	w := httptest.NewRecorder()
	for k, v := range map[string]string{
		"Cache-Control":       "public, max-age=60",
		"ETag":                `"v1"`,
		"Last-Modified":       "Wed, 21 Oct 2025 07:28:00 GMT",
		"Content-Disposition": "inline",
		"Content-Range":       "bytes 0-1/2",
		"Content-Encoding":    "gzip",
		"Content-Length":      "99",
		"X-Accel-Buffering":   "no",
		"Content-Type":        "text/event-stream",
		"X-Request-Id":        "keep-me",
	} {
		w.Header().Set(k, v)
	}
	p := &byokPipeline{
		in:         byokForwardInput{w: w},
		downstream: codec.DownstreamGemini,
		diag:       model.NewDiagnosticCollector(),
	}
	_ = p.writeBYOKStreamHTTPError(http.StatusBadGateway, errors.New("boom"))
	if w.Code != http.StatusBadGateway || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("code=%d content-type=%q", w.Code, w.Header().Get("Content-Type"))
	}
	for _, key := range []string{
		"Cache-Control", "ETag", "Last-Modified", "Content-Disposition",
		"Content-Range", "Content-Encoding", "Content-Length", "X-Accel-Buffering",
	} {
		if got := w.Header().Get(key); got != "" {
			t.Fatalf("header %s was not cleared: %q", key, got)
		}
	}
	if w.Header().Get("X-Request-Id") != "keep-me" {
		t.Fatalf("expected non-representation header preserved")
	}
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }
