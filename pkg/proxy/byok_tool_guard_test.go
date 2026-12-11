package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/sse"
)

func TestVendorCacheAffinityHeadersAndAuxIsolation(t *testing.T) {
	xai := model.Provider{ID: "p-xai", BaseURL: "https://api.x.ai/v1"}
	h1 := make(http.Header)
	applyVendorCacheAffinityHeaders(h1, xai, "raw-secret-session", false)
	convID := h1.Get("x-grok-conv-id")
	if !strings.HasPrefix(convID, "agy-studio-") || strings.Contains(convID, "raw-secret-session") {
		t.Fatalf("expected hashed x-grok-conv-id, got %q", convID)
	}
	if h1.Get("X-Session-Id") != "" {
		t.Fatalf("must never leak X-Session-Id")
	}

	// 辅助任务必须彻底隔离，不发送会话亲和头
	hAux := make(http.Header)
	applyVendorCacheAffinityHeaders(hAux, xai, "raw-secret-session", true)
	if hAux.Get("x-grok-conv-id") != "" {
		t.Fatalf("aux task leaked x-grok-conv-id: %q", hAux.Get("x-grok-conv-id"))
	}

	// OpenCode Go 即使无 sessionID 也应注入单次匿名会话标识；已有自定义头时不覆盖
	oc := model.Provider{ID: "p-oc", BaseURL: "https://opencode.ai/zen/v1"}
	hOC := make(http.Header)
	applyVendorCacheAffinityHeaders(hOC, oc, "", false)
	if !strings.HasPrefix(hOC.Get("x-opencode-session"), "agy-studio-") {
		t.Fatalf("expected x-opencode-session, got %q", hOC.Get("x-opencode-session"))
	}
	ocCustom := model.Provider{
		ID:      "p-oc2",
		BaseURL: "https://go.opencode.ai/v1",
		Headers: map[string]string{"X-Opencode-Session": "custom-val"},
	}
	hCustom := make(http.Header)
	applyVendorCacheAffinityHeaders(hCustom, ocCustom, "s1", false)
	if hCustom.Get("x-opencode-session") != "" {
		t.Fatalf("must not overwrite user-configured custom header")
	}
}

// 记录每次显式提交，捕获续发路径在 SSE 帧之间插入 http.Error 的回归。
type guardResponseRecorder struct {
	*httptest.ResponseRecorder
	commits int
}

func (w *guardResponseRecorder) WriteHeader(status int) {
	w.commits++
	w.ResponseRecorder.WriteHeader(status)
}

func TestToolGuardContinuationDelivery(t *testing.T) {
	for _, stream := range []bool{false, true} {
		for _, mode := range []string{"success", "transport", "cancel", "upstream"} {
			t.Run(fmt.Sprintf("stream=%t/%s", stream, mode), func(t *testing.T) {
				w := &guardResponseRecorder{ResponseRecorder: httptest.NewRecorder()}
				r := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", nil)
				ctx, cancel := context.WithCancel(r.Context())
				defer cancel()
				nextBody := `{"choices":[{"message":{"role":"assistant","content":"fixed"},"finish_reason":"stop"}],"usage":{"prompt_tokens":7,"completion_tokens":3,"total_tokens":10}}`
				firstBody := `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"t","function":{"name":"forbidden","arguments":"{}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":11,"completion_tokens":2,"total_tokens":13}}`
				if stream {
					firstBody = "data: " + `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"t","function":{"name":"forbidden","arguments":"{}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":11,"completion_tokens":2,"total_tokens":13}}` + "\n\ndata: [DONE]\n\n"
					nextBody = "data: " + `{"choices":[{"delta":{"content":"fixed"},"finish_reason":"stop"}],"usage":{"prompt_tokens":7,"completion_tokens":3,"total_tokens":10}}` + "\n\ndata: [DONE]\n\n"
				}
				sends := 0
				p := byokPipeline{
					server: &Server{}, in: byokForwardInput{w: w, r: r.WithContext(ctx), stream: stream, start: time.Now()},
					offeredTools: map[string]struct{}{}, neutralReq: &codec.NeutralRequest{TargetModelID: "model", Stream: stream},
					upstreamURL: "http://upstream.invalid", route: &byok.BYOKRoute{Provider: model.Provider{Protocol: model.ProtocolOpenAIChatCompletions}},
					downstream: codec.DownstreamGemini, diag: model.NewDiagnosticCollector(), exec: &codec.ResolvedExecution{},
					client: &http.Client{Transport: recoveryRoundTripper(func(*http.Request) (*http.Response, error) {
						sends++
						switch mode {
						case "cancel":
							cancel()
							return nil, context.Canceled
						case "transport":
							return nil, errors.New("connection interrupted")
						case "upstream":
							return &http.Response{StatusCode: 429, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("rate limited"))}, nil
						}
						return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(nextBody))}, nil
					})},
				}
				status, m := p.deliverConvertedResponse(&http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(firstBody))}, stream)
				if sends != 1 || w.commits != 1 || status != w.Code {
					t.Fatalf("sends=%d commits=%d status=%d/%d body=%s", sends, w.commits, status, w.Code, w.Body.String())
				}
				if mode == "success" {
					if status != 200 || !m.UsageComplete || m.InputTokens != 18 || m.OutputTokens != 5 || m.TotalTokens != 23 || m.UpstreamUsage == nil || m.UpstreamUsage.InputTokens == nil || *m.UpstreamUsage.InputTokens != 18 || !strings.Contains(w.Body.String(), `"totalTokenCount":23`) || !strings.Contains(w.Body.String(), "fixed") || strings.Contains(w.Body.String(), "forbidden") {
						t.Fatalf("metrics=%+v body=%s", m, w.Body.String())
					}
					return
				}
				wantSource := map[string]string{"cancel": "REQUEST_CANCELLED", "transport": "UPSTREAM_TRANSPORT", "upstream": "UPSTREAM_RESPONSE"}[mode]
				if p.result.errorSource == nil || *p.result.errorSource != wantSource || !m.ResponseError || m.UsageComplete || m.TotalTokens != 13 {
					t.Fatalf("source=%v metrics=%+v body=%s", p.result.errorSource, m, w.Body.String())
				}
				if stream && mode != "cancel" {
					body := w.Body.String()
					if status != http.StatusBadGateway || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") ||
						!json.Valid(w.Body.Bytes()) || strings.Contains(body, "data: ") || strings.Count(body, `"error"`) != 1 {
						t.Fatalf("expected one HTTP error before streaming: status=%d body=%s", status, body)
					}
				}
				if mode == "cancel" && status != 499 || !stream && mode == "transport" && strings.Count(w.Body.String(), "connection interrupted") != 1 {
					t.Fatalf("status=%d body=%s", status, w.Body.String())
				}
			})
		}
	}
}

func TestBYOKConvertedStreamFailureStatus(t *testing.T) {
	const metadata = "data: {\"type\":\"response.created\",\"response\":{\"id\":\"fixture\",\"model\":\"fixture-model\"}}\n\n"
	const text = "data: {\"type\":\"response.output_text.delta\",\"delta\":\"partial answer\"}\n\n"
	const upstreamError = "data: {\"type\":\"error\",\"error\":{\"code\":429,\"message\":\"fixture limited\"}}\n\n"
	for _, tc := range []struct {
		name, payload string
		readErr       error
		status        int
		source        string
	}{
		{name: "EOF", status: 502, source: "UPSTREAM_PROTOCOL"},
		{name: "metadata then EOF", payload: metadata, status: 502, source: "UPSTREAM_PROTOCOL"},
		{name: "invalid SSE data", payload: "data: {\n\n", status: 502, source: "UPSTREAM_PROTOCOL"},
		{name: "upstream error event", payload: upstreamError, status: 429, source: "UPSTREAM_PROTOCOL"},
		{name: "upstream read timeout", readErr: context.DeadlineExceeded, status: 504, source: "UPSTREAM_TRANSPORT"},
		{name: "cancel before data", readErr: context.Canceled, status: 499, source: "REQUEST_CANCELLED"},
		{name: "EOF after data", payload: text, status: 200, source: "UPSTREAM_PROTOCOL"},
		{name: "error event after data", payload: text + upstreamError, status: 200, source: "UPSTREAM_PROTOCOL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &guardResponseRecorder{ResponseRecorder: httptest.NewRecorder()}
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("ETag", "stream-representation")
			var body io.Reader = strings.NewReader(tc.payload)
			if tc.readErr != nil {
				body = io.MultiReader(body, failingSSEReader{tc.readErr})
			}
			r := httptest.NewRequest(http.MethodPost, "/v1internal:streamGenerateContent", nil)
			p := byokPipeline{
				server: &Server{}, in: byokForwardInput{w: w, r: r, stream: true, start: time.Now()},
				route:      &byok.BYOKRoute{Provider: model.Provider{Protocol: model.ProtocolOpenAIResponses}},
				downstream: codec.DownstreamGemini,
			}
			status, metrics := p.deliverConvertedStreamWithToolGuard(&http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(body)})
			if w.commits != 1 || status != tc.status || w.Code != tc.status || !metrics.ResponseError || metrics.UsageComplete ||
				p.result.errorSource == nil || *p.result.errorSource != tc.source {
				t.Fatalf("commits=%d status=%d/%d source=%v metrics=%+v body=%s", w.commits, status, w.Code, p.result.errorSource, metrics, w.Body.String())
			}
			wire := w.Body.String()
			switch status {
			case 499:
				if wire != "" {
					t.Fatalf("canceled request wrote body %q", wire)
				}
			case 200:
				if !strings.Contains(wire, "partial answer") || strings.Count(wire, `"error"`) != 1 || strings.Contains(wire, `"finishReason":"STOP"`) || w.Header().Get("Content-Type") != "text/event-stream" {
					t.Fatalf("unexpected committed SSE: %s", wire)
				}
			default:
				var payload struct {
					Error struct{ Code int }
				}
				if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil || payload.Error.Code != status ||
					w.Header().Get("Content-Type") != "application/json" || w.Header().Get("ETag") != "" {
					t.Fatalf("unexpected uncommitted response: %s, %v", wire, err)
				}
			}
		})
	}
}

func TestBYOKConvertedStreamFailureAfterKeepAlive(t *testing.T) {
	restore := sse.SetSSEKeepAliveIntervalForTest(time.Millisecond)
	defer restore()
	body, upstream := io.Pipe()
	recorder := &keepAliveRecorder{ResponseRecorder: httptest.NewRecorder(), flushed: make(chan struct{}, 1)}
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	go func() {
		select {
		case <-recorder.flushed:
		case <-timer.C:
		}
		_ = upstream.CloseWithError(io.ErrUnexpectedEOF)
	}()
	defer body.Close()
	p := byokPipeline{
		server: &Server{}, in: byokForwardInput{w: recorder, r: httptest.NewRequest(http.MethodPost, "/v1internal:streamGenerateContent", nil), stream: true},
		route: &byok.BYOKRoute{Provider: model.Provider{Protocol: model.ProtocolOpenAIResponses}}, downstream: codec.DownstreamGemini,
	}
	status, metrics := p.deliverConvertedStreamWithToolGuard(&http.Response{StatusCode: http.StatusOK, Body: body})
	wire := recorder.Body.String()
	if status != http.StatusOK || !metrics.ResponseError || !strings.HasPrefix(wire, ": keepalive\n\n") || strings.Count(wire, `"error"`) != 1 {
		t.Fatalf("expected committed SSE error after keepalive, status=%d body=%s", status, wire)
	}
}

type keepAliveRecorder struct {
	*httptest.ResponseRecorder
	flushed chan struct{}
}

func (w *keepAliveRecorder) Flush() {
	w.ResponseRecorder.Flush()
	select {
	case w.flushed <- struct{}{}:
	default:
	}
}

type failingSSEReader struct{ err error }

func (r failingSSEReader) Read([]byte) (int, error) { return 0, r.err }
