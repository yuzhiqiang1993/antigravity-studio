package proxy

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
)

func TestProviderToolProbeRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		protocol, path, firstChoice, secondChoice, firstReply, replay, resultID, reply string
	}{
		{
			model.ProtocolOpenAIChatCompletions, "/v1/chat/completions", `"tool_choice":"required"`, `"tool_choice":"none"`,
			`{"choices":[{"message":{"content":null,"reasoning_content":"same-origin reason","tool_calls":[{"id":"call_one","type":"function","function":{"name":"studio_read_sample","arguments":"{\"mode\":\"sample\"}"}}]},"finish_reason":"tool_calls"}]}`,
			`"reasoning_content":"same-origin reason"`, `"tool_call_id":"call_one"`,
			`{"choices":[{"message":{"content":%q},"finish_reason":"stop"}]}`,
		},
		{
			model.ProtocolOpenAIResponses, "/v1/responses", `"tool_choice":"required"`, `"tool_choice":"none"`,
			`{"status":"completed","output":[{"type":"reasoning","id":"rs_one","encrypted_content":"fixture"},{"type":"function_call","call_id":"call_one","name":"studio_read_sample","arguments":"{\"mode\":\"sample\"}"}]}`,
			`"encrypted_content":"fixture"`, `"call_id":"call_one","output":`,
			`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":%q}]}]}`,
		},
		{
			model.ProtocolAnthropicMessages, "/v1/messages", `"tool_choice":{"type":"any"}`, `"tool_choice":{"type":"none"}`,
			`{"content":[{"type":"thinking","thinking":"fixture","signature":"native-signature"},{"type":"tool_use","id":"call_one","name":"studio_read_sample","input":{"mode":"sample"}}],"stop_reason":"tool_use"}`,
			`"signature":"native-signature"`, `"tool_use_id":"call_one"`,
			`{"content":[{"type":"text","text":%q}],"stop_reason":"end_turn"}`,
		},
		{
			model.ProtocolGeminiGenerateContent, "/v1beta/models/probe-model:generateContent",
			`"toolConfig":{"functionCallingConfig":{"mode":"ANY"}}`, `"toolConfig":{"functionCallingConfig":{"mode":"NONE"}}`,
			`{"candidates":[{"content":{"role":"model","parts":[{"functionCall":{"name":"studio_read_sample","args":{"mode":"sample"}},"thoughtSignature":"native-signature"}]},"finishReason":"STOP"}]}`,
			`"functionCall":{"name":"studio_read_sample","args":{"mode":"sample"}},"thoughtSignature":"native-signature"`, `"functionResponse":{"name":"studio_read_sample","response":`,
			`{"candidates":[{"content":{"role":"model","parts":[{"text":%q}]},"finishReason":"STOP"}]}`,
		},
	} {
		t.Run(tc.protocol, func(t *testing.T) {
			var calls atomic.Int32
			samplePattern := regexp.MustCompile(`"([a-f0-9]{24})"`)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != tc.path || r.Header.Get("X-Probe") != "fixture" || r.Header.Get("Accept-Encoding") != "identity" {
					t.Errorf("unexpected request %s %s, header %q accept-encoding %q", r.Method, r.URL.Path, r.Header.Get("X-Probe"), r.Header.Get("Accept-Encoding"))
				}
				raw, _ := io.ReadAll(r.Body)
				body := string(raw)
				switch calls.Add(1) {
				case 1:
					if !strings.Contains(body, tc.firstChoice) || !strings.Contains(body, `"name":"studio_read_sample"`) || !strings.Contains(body, "4096") || samplePattern.Match(raw) {
						t.Errorf("unexpected first request: %s", raw)
					}
					if !strings.Contains(body, `"enum":["sample"]`) || !strings.Contains(body, `"description":"Required test mode. Must be \"sample\"."`) {
						t.Errorf("missing mode enum/description constraint: %s", raw)
					}
					if tc.protocol == model.ProtocolGeminiGenerateContent && !strings.Contains(body, `"parameters":{"properties":{"mode":{"description":"Required test mode. Must be \"sample\".","enum":["sample"],"type":"string"}},"required":["mode"],"type":"object"}`) {
						t.Errorf("missing required Gemini string parameter: %s", raw)
					}
					_, _ = io.WriteString(w, tc.firstReply)
				case 2:
					if !strings.Contains(body, tc.secondChoice) || !strings.Contains(body, tc.replay) || !strings.Contains(body, tc.resultID) {
						t.Errorf("unexpected continuation: %s", raw)
					}
					match := samplePattern.FindStringSubmatch(body)
					if len(match) != 2 {
						t.Errorf("missing tool sample: %s", raw)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					_, _ = fmt.Fprintf(w, tc.reply, match[1])
				default:
					t.Error("probe sent more than two requests")
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer server.Close()
			provider := model.Provider{Protocol: tc.protocol, BaseURL: server.URL, Headers: map[string]string{"X-Probe": "fixture"}}
			if tc.protocol == model.ProtocolGeminiGenerateContent {
				endpoint := server.URL + "/v1beta/models/{model}:streamGenerateContent?alt=sse"
				provider.GenerateEndpoint = &endpoint
			} else {
				provider.BaseURL += "/v1"
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			res := TestProviderToolsWithStream(ctx, provider, "probe-model", toolProbeClients(t, server.Client()), false)
			if res.Status != "success" || res.StatusCode != 200 || calls.Load() != 2 {
				t.Fatalf("result=%+v calls=%d", res, calls.Load())
			}
		})
	}
}

func TestProviderToolProbeReportsFailedStage(t *testing.T) {
	for _, tc := range []struct {
		name, protocol, firstReply, errorText string
		calls, status                         int
	}{
		{"text only", model.ProtocolOpenAIChatCompletions, `{"choices":[{"message":{"content":"OK"},"finish_reason":"stop"}]}`, "第 1 轮", 1, 200},
		{"wrong args", model.ProtocolOpenAIChatCompletions, `{"choices":[{"message":{"tool_calls":[{"id":"call_one","function":{"name":"studio_read_sample","arguments":"{\"extra\":true}"}}]},"finish_reason":"tool_calls"}]}`, "参数必须是", 1, 200},
		{"Responses missing status", model.ProtocolOpenAIResponses, `{"output":[{"type":"function_call","call_id":"call_one","name":"studio_read_sample","arguments":"{\"mode\":\"sample\"}"}]}`, "第 1 轮工具调用: Responses 上游未明确标记为已完成", 1, 200},
		{"wrong result", model.ProtocolOpenAIChatCompletions, `{"choices":[{"message":{"tool_calls":[{"id":"call_one","function":{"name":"studio_read_sample","arguments":"{\"mode\":\"sample\"}"}}]},"finish_reason":"tool_calls"}]}`, "第 2 轮", 2, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					_, _ = io.WriteString(w, tc.firstReply)
					return
				}
				_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"different"},"finish_reason":"stop"}]}`)
			}))
			defer server.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			result := TestProviderToolsWithStream(ctx, model.Provider{Protocol: tc.protocol, BaseURL: server.URL}, "test-model", toolProbeClients(t, server.Client()), false)
			if result.Status != "error" || result.StatusCode != tc.status || !strings.Contains(result.Error, tc.errorText) || int(calls.Load()) != tc.calls {
				t.Fatalf("result=%+v calls=%d", result, calls.Load())
			}
		})
	}
}

func TestToolProbeAnswerRequiresOneCompletedCandidate(t *testing.T) {
	for _, tc := range []struct {
		name, protocol, response, wantError string
	}{
		{
			"Chat truncated candidate and empty stop", model.ProtocolOpenAIChatCompletions,
			`{"choices":[{"index":0,"message":{"content":"abc123"},"finish_reason":"length"},{"index":1,"message":{"content":""},"finish_reason":"stop"}]}`,
			"唯一的生成候选",
		},
		{
			"Gemini truncated candidate and empty stop", model.ProtocolGeminiGenerateContent,
			`{"candidates":[{"content":{"parts":[{"text":"abc123"}]},"finishReason":"MAX_TOKENS"},{"finishReason":"STOP"}]}`,
			"唯一的生成候选",
		},
		{
			"Chat segmented answer", model.ProtocolOpenAIChatCompletions,
			`{"choices":[{"message":{"content":[{"type":"text","text":"abc"},{"type":"text","text":"123"}]},"finish_reason":"stop"}]}`,
			"",
		},
		{
			"Gemini segmented answer", model.ProtocolGeminiGenerateContent,
			`{"candidates":[{"content":{"parts":[{"text":"abc"},{"text":"123"}]},"finishReason":"STOP"}]}`,
			"",
		},
		{
			"Chat calls a tool again", model.ProtocolOpenAIChatCompletions,
			`{"choices":[{"message":{"content":"abc123","tool_calls":[{"id":"call_again","function":{"name":"studio_read_sample","arguments":"{\"mode\":\"sample\"}"}}]},"finish_reason":"stop"}]}`,
			"再次调用了工具",
		},
		{
			"Gemini calls a tool again", model.ProtocolGeminiGenerateContent,
			`{"candidates":[{"content":{"parts":[{"text":"abc123"},{"functionCall":{"name":"studio_read_sample","args":{"mode":"sample"}}}]},"finishReason":"STOP"}]}`,
			"再次调用了工具",
		},
		{
			"Responses missing status", model.ProtocolOpenAIResponses,
			`{"output":[{"type":"message","content":[{"type":"output_text","text":"abc123"}]}]}`,
			"未明确标记为已完成",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			adapter, ok := codec.LookupProtocolAdapter(tc.protocol)
			if !ok {
				t.Fatalf("missing protocol adapter %q", tc.protocol)
			}
			err := checkToolProbeAnswer(adapter, tc.protocol, []byte(tc.response), "abc123")
			if tc.wantError == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("error = %v, want %q", err, tc.wantError)
			}
		})
	}
}

func TestProviderToolProbeDoesNotForwardResultOnRedirect(t *testing.T) {
	var forwards atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		forwards.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer target.Close()
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			_, _ = io.WriteString(w, `{"choices":[{"message":{"tool_calls":[{"id":"call_one","function":{"name":"studio_read_sample","arguments":"{\"mode\":\"sample\"}"}}]},"finish_reason":"tool_calls"}]}`)
			return
		}
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer upstream.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	res := TestProviderToolsWithStream(ctx, model.Provider{BaseURL: upstream.URL, Protocol: model.ProtocolOpenAIChatCompletions}, "probe-model", toolProbeClients(t, upstream.Client()), false)
	if res.StatusCode != http.StatusTemporaryRedirect || res.Status != "error" || forwards.Load() != 0 {
		t.Fatalf("result=%+v redirected requests=%d", res, forwards.Load())
	}
}

func TestToolProbeAnswerAllowsWrappedSample(t *testing.T) {
	adapter, ok := codec.LookupProtocolAdapter(model.ProtocolOpenAIChatCompletions)
	if !ok {
		t.Fatal("missing OpenAI chat adapter")
	}
	wrapped := `{"choices":[{"message":{"content":"The tool returned ` + "`abc123`" + `."},"finish_reason":"stop"}]}`
	if err := checkToolProbeAnswer(adapter, model.ProtocolOpenAIChatCompletions, []byte(wrapped), "abc123"); err != nil {
		t.Fatalf("expected wrapped sample to pass, got %v", err)
	}
}

func TestProviderToolProbeFallbackToAutoOnBadRequest(t *testing.T) {
	var calls atomic.Int32
	samplePattern := regexp.MustCompile(`"([a-f0-9]{24})"`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body := string(raw)
		switch calls.Add(1) {
		case 1:
			if !strings.Contains(body, `"tool_choice":"required"`) {
				t.Errorf("first attempt should use required tool_choice: %s", body)
			}
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"Thinking may not be enabled when tool_choice forces tool use"}}`)
		case 2:
			if strings.Contains(body, `"tool_choice":"required"`) {
				t.Errorf("fallback attempt should not use required tool_choice: %s", body)
			}
			_, _ = io.WriteString(w, `{"choices":[{"message":{"tool_calls":[{"id":"call_one","type":"function","function":{"name":"studio_read_sample","arguments":"{\"mode\":\"sample\"}"}}]},"finish_reason":"tool_calls"}]}`)
		case 3:
			match := samplePattern.FindStringSubmatch(body)
			if len(match) != 2 {
				t.Errorf("missing sample in second turn: %s", body)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":"value: %s."},"finish_reason":"stop"}]}`, match[1])
		default:
			t.Error("unexpected extra request")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()

	res := TestProviderToolsWithStream(t.Context(), model.Provider{Protocol: model.ProtocolOpenAIChatCompletions, BaseURL: server.URL + "/v1"}, "reasoning-model", toolProbeClients(t, server.Client()), false)
	if res.Status != "success" || res.StatusCode != 200 || calls.Load() != 3 {
		t.Fatalf("result=%+v calls=%d", res, calls.Load())
	}
}

func TestProviderToolProbeDecompressesGzipResponse(t *testing.T) {
	var calls atomic.Int32
	samplePattern := regexp.MustCompile(`"([a-f0-9]{24})"`)
	writeGzip := func(w http.ResponseWriter, payload string) {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		_, _ = io.WriteString(gz, payload)
		_ = gz.Close()
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(buf.Bytes())
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if calls.Add(1) == 1 {
			writeGzip(w, `{"choices":[{"message":{"tool_calls":[{"id":"call_gz","type":"function","function":{"name":"studio_read_sample","arguments":"{\"mode\":\"sample\"}"}}]},"finish_reason":"tool_calls"}]}`)
			return
		}
		match := samplePattern.FindStringSubmatch(string(raw))
		if len(match) != 2 {
			t.Errorf("missing sample in second turn: %s", raw)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		writeGzip(w, fmt.Sprintf(`{"choices":[{"message":{"content":%q},"finish_reason":"stop"}]}`, match[1]))
	}))
	defer server.Close()

	res := TestProviderToolsWithStream(t.Context(), model.Provider{Protocol: model.ProtocolOpenAIChatCompletions, BaseURL: server.URL + "/v1"}, "probe-model", toolProbeClients(t, server.Client()), false)
	if res.Status != "success" || res.StatusCode != 200 || calls.Load() != 2 {
		t.Fatalf("result=%+v calls=%d", res, calls.Load())
	}
}

func TestProviderToolProbeSanitizesUpstreamErrorSummary(t *testing.T) {
	longTail := strings.Repeat("x", 260)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = fmt.Fprintf(w, `{"error":{"message":"invalid key sk-proj-secret123456 and AIzaSyD1234567890abcd via Bearer tok-secret-999 at https://api.example.com/v1?key=topsecret&foo=1 %s"}}`, longTail)
	}))
	defer server.Close()

	res := TestProviderToolsWithStream(t.Context(), model.Provider{Protocol: model.ProtocolOpenAIChatCompletions, BaseURL: server.URL + "/v1"}, "probe-model", toolProbeClients(t, server.Client()), false)
	if res.Status != "error" || res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("result=%+v", res)
	}
	for _, secret := range []string{"sk-proj-secret123456", "AIzaSyD1234567890abcd", "tok-secret-999", "topsecret", "foo=1"} {
		if strings.Contains(res.Error, secret) {
			t.Fatalf("error leaked secret %q: %s", secret, res.Error)
		}
	}
	for _, marker := range []string{"HTTP 401:", "sk-[REDACTED]", "AIza[REDACTED]", "Bearer [REDACTED]", "https://api.example.com/v1?[REDACTED]", "…"} {
		if !strings.Contains(res.Error, marker) {
			t.Fatalf("error missing expected marker %q: %s", marker, res.Error)
		}
	}
}

func TestToolProbeGeminiEndpoint(t *testing.T) {
	for _, tc := range []struct {
		name     string
		endpoint string
		stream   bool
		want     string
	}{
		{
			name:     "non-stream strips stray alt=sse without suffix conversion",
			endpoint: "https://generativelanguage.googleapis.com/v1beta/models/m:generateContent?alt=sse&key=keep",
			stream:   false,
			want:     "https://generativelanguage.googleapis.com/v1beta/models/m:generateContent?key=keep",
		},
		{
			name:     "stream skips alt=sse for custom path without streamGenerateContent",
			endpoint: "https://custom.example.invalid/proxy/gemini?foo=bar",
			stream:   true,
			want:     "https://custom.example.invalid/proxy/gemini?foo=bar",
		},
		{
			name:     "stream converts generateContent and preserves query",
			endpoint: "https://generativelanguage.googleapis.com/v1beta/models/m:generateContent?foo=bar",
			stream:   true,
			want:     "https://generativelanguage.googleapis.com/v1beta/models/m:streamGenerateContent?alt=sse&foo=bar",
		},
		{
			name:     "non-stream probe drops SSE even on a custom path",
			endpoint: "https://custom.example.invalid/proxy?alt=sse&foo=bar",
			want:     "https://custom.example.invalid/proxy?foo=bar",
		},
		{
			name:     "stream probe recognizes a method inside a custom path",
			endpoint: "https://custom.example.invalid/m:streamGenerateContent/route?x=1",
			stream:   true,
			want:     "https://custom.example.invalid/m:streamGenerateContent/route?alt=sse&x=1",
		},
		{
			name:     "preserve escaped model path and repeated query parameters",
			endpoint: "https://custom.example.invalid/models/a%2Fb:generateContent?x=1&x=2",
			stream:   true,
			want:     "https://custom.example.invalid/models/a%2Fb:streamGenerateContent?alt=sse&x=1&x=2",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := model.Provider{Protocol: model.ProtocolGeminiGenerateContent, GenerateEndpoint: &tc.endpoint}
			got, err := byok.BuildToolProbeURL(provider, "probe-model", tc.stream)
			if err != nil || got != tc.want {
				t.Fatalf("got=(%q, %v), want %q", got, err, tc.want)
			}
		})
	}
}

func toolProbeClients(t *testing.T, base *http.Client) *network.Registry {
	t.Helper()
	clients := network.NewRegistry()
	t.Cleanup(clients.Close)
	clients.GlobalAPIClient().Transport = base.Transport
	return clients
}
