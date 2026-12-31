package proxy_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
)

func TestStreamingCompletionAndCancellation(t *testing.T) {
	t.Run("completed stream emits terminal event and usage", func(t *testing.T) {
		upstream := strings.NewReader("data: {\"model\":\"upstream-model\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hello\"}}]}\n\n" +
			"data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":2,\"completion_tokens\":3,\"total_tokens\":5}}\n\n" +
			"data: [DONE]\n\n")
		recorder := httptest.NewRecorder()
		metrics, err := sse.ConvertStream(recorder, upstream, model.ProtocolOpenAIChatCompletions, codec.DownstreamOpenAIResponses, false, "client-model", nil)
		if err != nil {
			t.Fatalf("convert stream: %v", err)
		}
		body := recorder.Body.String()
		if !strings.Contains(body, "response.output_text.delta") || !strings.Contains(body, "response.completed") || !strings.Contains(body, "hello") {
			t.Fatalf("incomplete downstream stream: %s", body)
		}
		if metrics == nil || metrics.TotalTokens != 5 {
			t.Fatalf("metrics = %+v, want total tokens 5", metrics)
		}
	})

	t.Run("stream completion follows upstream protocol semantics", func(t *testing.T) {
		cases := []struct {
			name     string
			protocol model.ProviderProtocol
			stream   string
			wantErr  bool
		}{
			{
				name:     "OpenAI finish reason permits EOF",
				protocol: model.ProtocolOpenAIChatCompletions,
				stream: "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n" +
					"data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n",
			},
			{
				name:     "Gemini finish reason permits EOF",
				protocol: model.ProtocolGeminiGenerateContent,
				stream:   "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"ok\"}]},\"finishReason\":\"STOP\"}]}\n\n",
			},
			{
				name:     "Anthropic message stop permits EOF",
				protocol: model.ProtocolAnthropicMessages,
				stream: "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"ok\"}}\n\n" +
					"data: {\"type\":\"message_stop\"}\n\n",
			},
			{
				name:     "Responses completed permits EOF",
				protocol: model.ProtocolOpenAIResponses,
				stream: "data: {\"type\":\"response.output_text.delta\",\"delta\":\"ok\"}\n\n" +
					"data: {\"type\":\"response.completed\",\"response\":{\"usage\":{\"input_tokens\":1,\"output_tokens\":1,\"total_tokens\":2}}}\n\n",
			},
			{
				name:     "bare EOF after OpenAI delta is truncated",
				protocol: model.ProtocolOpenAIChatCompletions,
				stream:   "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n",
				wantErr:  true,
			},
			{
				name:     "Anthropic stop reason still requires message stop",
				protocol: model.ProtocolAnthropicMessages,
				stream: "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"partial\"}}\n\n" +
					"data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\n",
				wantErr: true,
			},
			{
				name:     "bare EOF after Responses delta is truncated",
				protocol: model.ProtocolOpenAIResponses,
				stream:   "data: {\"type\":\"response.output_text.delta\",\"delta\":\"partial\"}\n\n",
				wantErr:  true,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				recorder := httptest.NewRecorder()
				_, err := sse.ConvertStream(
					recorder,
					strings.NewReader(tc.stream),
					tc.protocol,
					codec.DownstreamOpenAIResponses,
					false,
					"client-model",
					nil,
				)
				if tc.wantErr {
					if err == nil || !strings.Contains(err.Error(), "协议终止事件前结束") {
						t.Fatalf("truncated stream error = %v", err)
					}
					if strings.Contains(recorder.Body.String(), `"type":"response.completed"`) {
						t.Fatalf("truncated stream synthesized success: %s", recorder.Body.String())
					}
					return
				}
				if err != nil {
					t.Fatalf("complete stream error: %v", err)
				}
				if !strings.Contains(recorder.Body.String(), `"type":"response.completed"`) {
					t.Fatalf("complete stream missing terminal event: %s", recorder.Body.String())
				}
			})
		}
	})

	t.Run("client cancellation reaches upstream and activity attribution", checkStreamCancellation)
}

func checkStreamCancellation(t *testing.T) {
	started := make(chan struct{})
	cancelled := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"model\":\"provider-model\",\"choices\":[{\"delta\":{\"content\":\"first\"}}]}\n\n")
		w.(http.Flusher).Flush()
		close(started)
		select {
		case <-r.Context().Done():
			close(cancelled)
		case <-time.After(5 * time.Second):
		}
	}))
	defer upstream.Close()

	cfgStore, _, activityStore, server := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolOpenAIChatCompletions, upstream.URL, "provider-model")
	port := startProxy(t, server)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, proxyURL(port, "/v1/chat/completions"),
		strings.NewReader(`{"model":"studio-custom-model","stream":true,"messages":[{"role":"user","content":"hi"}]}`))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("start streaming request: %v", err)
	}
	line, readErr := bufio.NewReader(resp.Body).ReadString('\n')
	if readErr != nil || !strings.Contains(line, "first") {
		t.Fatalf("first frame = %q, err=%v", line, readErr)
	}
	<-started
	cancel()
	_ = resp.Body.Close()
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("upstream request was not cancelled")
	}

	activity := waitActivity(t, activityStore, func(item model.ActivityLog) bool {
		return item.ErrorSource != nil && *item.ErrorSource == "REQUEST_CANCELLED"
	})
	if activity.ErrorMessage == nil || *activity.ErrorMessage == "" {
		t.Fatalf("cancellation activity = %+v", activity)
	}
}

type countingFlushingWriter struct {
	header  http.Header
	written int
}

func (w *countingFlushingWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *countingFlushingWriter) Write(data []byte) (int, error) {
	w.written += len(data)
	return len(data), nil
}

func (*countingFlushingWriter) WriteHeader(int) {}
func (*countingFlushingWriter) Flush()          {}

type repeatingXReader struct{}

func (repeatingXReader) Read(buffer []byte) (int, error) {
	for index := range buffer {
		buffer[index] = 'x'
	}
	return len(buffer), nil
}

func TestSSEObservationAndConversionBounds(t *testing.T) {
	t.Run("observer drops oversized event statistics without interrupting passthrough", func(t *testing.T) {
		const oversized = (16 << 20) + 1
		prefix := `data: {"choices":[{"delta":{"content":"`
		suffix := "\"}}]}\n\n" +
			"data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n" +
			"data: [DONE]\n\n"
		writer := &countingFlushingWriter{}
		observedChunks := 0
		metrics, err := sse.StreamSSEThrough(
			writer,
			io.MultiReader(
				strings.NewReader(prefix),
				io.LimitReader(repeatingXReader{}, oversized),
				strings.NewReader(suffix),
			),
			func(_ int, _ bool) { observedChunks++ },
		)
		if err != nil {
			t.Fatalf("passthrough: %v", err)
		}
		if writer.written != len(prefix)+oversized+len(suffix) {
			t.Fatalf("forwarded bytes = %d, want %d", writer.written, len(prefix)+oversized+len(suffix))
		}
		if observedChunks != 1 || metrics == nil || metrics.PerformanceOutputTokens < 1 {
			t.Fatalf("observer counted oversized event: chunks=%d metrics=%+v", observedChunks, metrics)
		}
	})

	t.Run("conversion rejects oversized SSE line as upstream protocol", func(t *testing.T) {
		const oversized = (8 << 20) + 1
		writer := &countingFlushingWriter{}
		_, err := sse.ConvertStream(
			writer,
			io.MultiReader(
				strings.NewReader("data: "),
				io.LimitReader(repeatingXReader{}, oversized),
				strings.NewReader("\n\n"),
			),
			model.ProtocolOpenAIChatCompletions,
			codec.DownstreamOpenAIResponses,
			false,
			"client-model",
			nil,
		)
		if err == nil || !strings.Contains(err.Error(), "SSE 单行超过") {
			t.Fatalf("oversized line error = %v", err)
		}
		if strings.Contains(fmt.Sprint(err), "DOWNSTREAM_TRANSPORT") {
			t.Fatalf("oversized line misclassified as downstream transport: %v", err)
		}
	})

	t.Run("conversion rejects oversized SSE event as upstream protocol", func(t *testing.T) {
		const linePayload = 6 << 20
		writer := &countingFlushingWriter{}
		_, err := sse.ConvertStream(
			writer,
			io.MultiReader(
				strings.NewReader("data: "), io.LimitReader(repeatingXReader{}, linePayload), strings.NewReader("\n"),
				strings.NewReader("data: "), io.LimitReader(repeatingXReader{}, linePayload), strings.NewReader("\n"),
				strings.NewReader("data: "), io.LimitReader(repeatingXReader{}, linePayload), strings.NewReader("\n\n"),
			),
			model.ProtocolOpenAIChatCompletions,
			codec.DownstreamOpenAIResponses,
			false,
			"client-model",
			nil,
		)
		if err == nil || !strings.Contains(err.Error(), "SSE 单事件超过") {
			t.Fatalf("oversized event error = %v", err)
		}
	})
}

func TestCriticalInputRejections(t *testing.T) {
	t.Run("input token budget rejects before upstream", func(t *testing.T) {
		var upstreamHit atomic.Bool
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			upstreamHit.Store(true)
			w.WriteHeader(http.StatusOK)
		}))
		defer upstream.Close()
		cfgStore, _, _, server := newSandboxServer(t)
		configureProvider(t, cfgStore, model.ProtocolOpenAIChatCompletions, upstream.URL, "provider-model")
		limit := int64(64)
		cfg := cfgStore.Get()
		cfg.ProviderModelBindings[0].TokenLimits.InputTokenLimit = &limit
		cfg.ProviderModelBindings[0].TokenLimits.InputTokenLimitSource = model.TokenLimitSourceCatalog
		cfg.ProviderModelBindings[0].Tokenizer = jsonwire.Value(`{"encoding":"cl100k_base"}`)
		if err := cfgStore.Save(cfg); err != nil {
			t.Fatalf("save token limit: %v", err)
		}
		port := startProxy(t, server)
		body := `{"model":"studio-custom-model","messages":[{"role":"user","content":"` + strings.Repeat("x", 4000) + `"}]}`
		resp, raw := requestJSON(t, http.MethodPost, proxyURL(port, "/v1/chat/completions"), body, nil)
		if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), "Token") {
			t.Fatalf("response = %d %s", resp.StatusCode, raw)
		}
		if upstreamHit.Load() {
			t.Fatal("token-overflow request reached upstream")
		}
	})

	t.Run("request body exceeds explicit 256 MiB limit", func(t *testing.T) {
		_, _, _, server := newSandboxServer(t)
		port := startProxy(t, server)
		const oversized = (256 << 20) + 1
		req, err := http.NewRequest(http.MethodPost, proxyURL(port, "/v1/chat/completions"), io.LimitReader(repeatingXReader{}, oversized))
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.ContentLength = oversized
		resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
		if err != nil {
			t.Fatalf("send oversized request: %v", err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, want 413", resp.StatusCode)
		}
	})

	t.Run("strict conversion-loss policy rejects before upstream", func(t *testing.T) {
		var upstreamHit atomic.Bool
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			upstreamHit.Store(true)
			w.WriteHeader(http.StatusOK)
		}))
		defer upstream.Close()
		cfgStore, _, _, server := newSandboxServer(t)
		configureProvider(t, cfgStore, model.ProtocolAnthropicMessages, upstream.URL, "claude-upstream")
		port := startProxy(t, server)
		resp, raw := requestJSON(t, http.MethodPost, proxyURL(port, "/v1/chat/completions"),
			`{"model":"studio-custom-model","temperature":0.7,"reasoning_effort":"high","messages":[{"role":"user","content":"hi"}]}`,
			map[string]string{"X-Antigravity-Tool-Loss-Policy": "strict"})
		if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(raw), "ANTHROPIC_SAMPLING_STRIPPED") {
			t.Fatalf("response = %d %s", resp.StatusCode, raw)
		}
		if upstreamHit.Load() {
			t.Fatal("strictly rejected request reached upstream")
		}
	})
}

func TestSecurityMiddleware(t *testing.T) {
	_, _, _, server := newSandboxServer(t)
	port := startProxy(t, server)
	url := proxyURL(port, "/health")

	for _, tc := range []struct {
		name, method, host, origin, hop string
		wantStatus                      int
		wantOrigin                      string
	}{
		{"local client", http.MethodGet, "", "", "", http.StatusOK, "*"},
		{"foreign host", http.MethodGet, "evil.example.com", "", "", http.StatusForbidden, ""},
		{"foreign origin", http.MethodGet, "", "https://evil.example.com", "", http.StatusForbidden, ""},
		{"null origin rejected", http.MethodGet, "", "null", "", http.StatusForbidden, ""},
		{"loop detected", http.MethodGet, "", "", "2", http.StatusTooManyRequests, ""},
		{"trusted origin", http.MethodGet, "", "http://localhost:5173", "", http.StatusOK, "http://localhost:5173"},
		{"trusted preflight", http.MethodOptions, "", "http://127.0.0.1:5173", "", http.StatusOK, "http://127.0.0.1:5173"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(tc.method, url, nil)
			if err != nil {
				t.Fatalf("new request: %v", err)
			}
			// 内部用途头不能绕过 Host / Origin / 防自环安全边界。
			req.Header.Set("X-Studio-Request-Purpose", "prompt_optimize")
			req.Header.Set("X-Studio-Operation-Id", "operation")
			if tc.host != "" {
				req.Host = tc.host
			}
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.hop != "" {
				req.Header.Set("X-Antigravity-Proxy-Hop", tc.hop)
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("request: %v", err)
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.wantStatus)
			}
			if got := resp.Header.Get("Access-Control-Allow-Origin"); got != tc.wantOrigin {
				t.Fatalf("allow origin = %q, want %q", got, tc.wantOrigin)
			}
			if tc.method == http.MethodOptions && !strings.Contains(resp.Header.Get("Access-Control-Allow-Methods"), "POST") {
				t.Fatal("preflight response does not allow POST")
			}
		})
	}
}

func TestActivityHeaderRedactionAndTransientDelivery(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"model":"provider-model","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`)
	}))
	defer upstream.Close()

	t.Run("developer mode redacts API key headers from persisted payload", func(t *testing.T) {
		cfgStore, _, activityStore, server := newSandboxServer(t)
		configureProvider(t, cfgStore, model.ProtocolOpenAIChatCompletions, upstream.URL, "provider-model")
		if err := cfgStore.Update(func(cfg *model.AppConfig) error {
			cfg.DeveloperMode = true
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		port := startProxy(t, server)
		secrets := map[string]string{
			"Authorization":  "Bearer secret-bearer-val",
			"X-Api-Key":      "secret-anthropic-val",
			"Api-Key":        "secret-azure-val",
			"X-Goog-Api-Key": "secret-gemini-val",
			"X-Auth-Token":   "secret-auth-val",
			"X-Trace-Id":     "safe-trace-123",
		}
		resp, _ := requestJSON(t, http.MethodPost, proxyURL(port, "/v1/chat/completions"),
			`{"model":"studio-custom-model","messages":[{"role":"user","content":"hi"}]}`, secrets)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200", resp.StatusCode)
		}
		final := waitActivity(t, activityStore, func(item model.ActivityLog) bool { return item.StatusCode == http.StatusOK })
		payload, err := activityStore.GetPayload(final.ID)
		if err != nil || payload == nil || payload.RequestHeadersJSON == nil {
			t.Fatalf("missing developer payload: payload=%+v err=%v", payload, err)
		}
		rawHeaders := *payload.RequestHeadersJSON
		for name, val := range secrets {
			if name == "X-Trace-Id" {
				if !strings.Contains(rawHeaders, val) {
					t.Fatalf("expected safe header %q in %s", val, rawHeaders)
				}
				continue
			}
			if strings.Contains(rawHeaders, val) {
				t.Fatalf("secret header %s=%q leaked into persisted headers: %s", name, val, rawHeaders)
			}
		}
	})

	t.Run("disabled persistence skips SQLite writes while notifying live listener", func(t *testing.T) {
		cfgStore, _, activityStore, server := newSandboxServer(t)
		configureProvider(t, cfgStore, model.ProtocolOpenAIChatCompletions, upstream.URL, "provider-model")
		if err := cfgStore.Update(func(cfg *model.AppConfig) error {
			cfg.ActivityPersistenceEnabled = false
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		var mu sync.Mutex
		var observedCodes []int
		done := make(chan struct{})
		activityStore.SetRecordListener(func(record *model.ActivityLog) {
			if record == nil {
				return
			}
			mu.Lock()
			observedCodes = append(observedCodes, record.StatusCode)
			complete := len(observedCodes) >= 2 && record.StatusCode == http.StatusOK
			mu.Unlock()
			if complete {
				select {
				case <-done:
				default:
					close(done)
				}
			}
		})
		t.Cleanup(func() { activityStore.SetRecordListener(nil) })

		port := startProxy(t, server)
		resp, _ := requestJSON(t, http.MethodPost, proxyURL(port, "/v1/chat/completions"),
			`{"model":"studio-custom-model","messages":[{"role":"user","content":"hi"}]}`, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200", resp.StatusCode)
		}
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			mu.Lock()
			defer mu.Unlock()
			t.Fatalf("timed out waiting for transient listener notifications, got codes=%v", observedCodes)
		}
		rows, err := activityStore.ListRecent(10)
		if err != nil || len(rows) != 0 {
			t.Fatalf("expected 0 persisted SQLite rows when persistence disabled, got len=%d err=%v", len(rows), err)
		}
	})
}

func TestBYOKStripsInboundCredentialsAndSetsLoopGuard(t *testing.T) {
	var gotHeaders http.Header
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeaders = r.Header.Clone()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"model":"provider-model","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`)
	}))
	defer upstream.Close()

	cfgStore, _, _, server := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolOpenAIChatCompletions, upstream.URL, "provider-model")
	// 清空 Provider APIKey，验证即使上游无独立 Key 也绝不透传入站 OAuth / 跨协议 Key / Cookie。
	if err := cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.Providers[0].APIKey = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	port := startProxy(t, server)
	resp, raw := requestJSON(t, http.MethodPost, proxyURL(port, "/v1/chat/completions"),
		`{"model":"studio-custom-model","messages":[{"role":"user","content":"hi"}]}`,
		map[string]string{
			"Authorization":  "Bearer ya29.official-oauth-secret",
			"X-Api-Key":      "sk-ant-inbound-secret",
			"X-Goog-Api-Key": "AIza-inbound-secret",
			"Cookie":         "session=top-secret-cookie",
		})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, raw)
	}
	for _, forbidden := range []string{"Authorization", "X-Api-Key", "X-Goog-Api-Key", "Cookie"} {
		if v := gotHeaders.Get(forbidden); v != "" {
			t.Fatalf("inbound credential header %s leaked to BYOK upstream: %q", forbidden, v)
		}
	}
	if got := gotHeaders.Get("X-Antigravity-Proxy-Hop"); got != "1" {
		t.Fatalf("local BYOK upstream X-Antigravity-Proxy-Hop = %q, want 1", got)
	}
}
