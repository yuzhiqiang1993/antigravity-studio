package proxy_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
)

type sseCompatErrorReader struct{ err error }

func (r sseCompatErrorReader) Read([]byte) (int, error) { return 0, r.err }

func TestSSECompatTransportErrors(t *testing.T) {
	for _, readErr := range []error{io.ErrUnexpectedEOF, context.Canceled} {
		w := httptest.NewRecorder()
		metrics, err := sse.ConvertStream(w, io.MultiReader(strings.NewReader("data: {\"type\":\"response.output_text.delta\",\"delta\":\"partial\"}\n\n"), sseCompatErrorReader{readErr}), model.ProtocolOpenAIResponses, codec.DownstreamOpenAIResponses, false, "client", nil)
		if err == nil || !strings.Contains(err.Error(), readErr.Error()) || !metrics.ResponseError {
			t.Fatalf("transport failure: %v %+v", err, metrics)
		}
		wantErrorEvent := readErr != context.Canceled
		if strings.Contains(w.Body.String(), `"type":"error"`) != wantErrorEvent || strings.Contains(w.Body.String(), `"type":"response.completed"`) {
			t.Fatalf("transport error frame: %s", w.Body.String())
		}
	}
}

func TestSSECompatStopsReadingAtEntireStreamTerminal(t *testing.T) {
	for _, tc := range []struct{ protocol, terminal string }{
		{model.ProtocolOpenAIResponses, "event: response.completed\ndata: {\"response\":{\"status\":\"completed\"}}\n\n"},
		{model.ProtocolAnthropicMessages, "event: message_stop\ndata: {}\n\n"},
		{model.ProtocolOpenAIChatCompletions, "data: [DONE]\n\n"},
	} {
		t.Run(tc.protocol, func(t *testing.T) {
			w := httptest.NewRecorder()
			upstream := io.MultiReader(strings.NewReader(tc.terminal), sseCompatErrorReader{io.ErrUnexpectedEOF})
			metrics, err := sse.ConvertStream(w, upstream, tc.protocol, codec.DownstreamGemini, false, "client", nil)
			if err != nil || metrics.ResponseError || !strings.Contains(w.Body.String(), `"finishReason":"STOP"`) {
				t.Fatalf("expected valid terminal frame to end stream: err=%v body=%s", err, w.Body.String())
			}
		})
	}
}

func TestSSECompatCandidateEndKeepsTrailingUsage(t *testing.T) {
	for _, tc := range []struct{ protocol, candidates, usage string }{
		{model.ProtocolOpenAIChatCompletions,
			"data: {\"choices\":[{\"index\":0,\"finish_reason\":\"stop\"}]}\n\n" +
				"data: {\"choices\":[{\"index\":1,\"delta\":{\"content\":\"other candidate\"},\"finish_reason\":\"stop\"}]}\n\n",
			"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":4,\"total_tokens\":7}}\n\ndata: [DONE]\n\n"},
		{model.ProtocolGeminiGenerateContent,
			"data: {\"candidates\":[{\"index\":0,\"finishReason\":\"STOP\"}]}\n\n" +
				"data: {\"candidates\":[{\"index\":1,\"content\":{\"parts\":[{\"text\":\"other candidate\"}]},\"finishReason\":\"STOP\"}]}\n\n",
			"data: {\"usageMetadata\":{\"promptTokenCount\":3,\"candidatesTokenCount\":4,\"totalTokenCount\":7}}\n\n"},
	} {
		t.Run(tc.protocol, func(t *testing.T) {
			w := httptest.NewRecorder()
			metrics, err := sse.ConvertStream(w, strings.NewReader(tc.candidates+tc.usage), tc.protocol, codec.DownstreamGemini, false, "client", nil)
			if err != nil || metrics.TotalTokens != 7 || !strings.Contains(w.Body.String(), "other candidate") {
				t.Fatalf("candidate finish lost subsequent events: err=%v metrics=%+v body=%s", err, metrics, w.Body.String())
			}
		})
	}
}

func TestSSECompatErrorPayloadWinsOverEvent(t *testing.T) {
	for _, protocol := range []string{model.ProtocolOpenAIResponses, model.ProtocolAnthropicMessages} {
		event := "response.completed"
		if protocol == model.ProtocolAnthropicMessages {
			event = "message_stop"
		}
		w := httptest.NewRecorder()
		_, err := sse.ConvertStream(w, strings.NewReader("event: "+event+"\ndata: {\"error\":{\"message\":\"history rejected\"}}\n\n"), protocol, codec.DownstreamOpenAIResponses, false, "client", nil)
		if err == nil || !strings.Contains(err.Error(), "history rejected") || strings.Contains(w.Body.String(), `"type":"response.completed"`) {
			t.Fatalf("error masked: err=%v body=%s", err, w.Body.String())
		}
	}
}

func TestSSECompatEventNames(t *testing.T) {
	for _, tc := range []struct {
		name, protocol, stream string
	}{
		{"Responses", model.ProtocolOpenAIResponses, "event: response.output_text.delta\ndata: {\"delta\":\"answer\"}\n\nevent: response.completed\ndata: {\"response\":{\"status\":\"completed\"}}\n\n"},
		{"Anthropic", model.ProtocolAnthropicMessages, "event: content_block_delta\ndata: {\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"answer\"}}\n\nevent: message_stop\ndata: {}\n\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			_, err := sse.ConvertStream(w, strings.NewReader(tc.stream), tc.protocol, codec.DownstreamOpenAIResponses, false, "client", nil)
			if err != nil || !strings.Contains(w.Body.String(), "answer") || !strings.Contains(w.Body.String(), `"type":"response.completed"`) {
				t.Fatalf("event-only stream: err=%v body=%s", err, w.Body.String())
			}
		})
	}
}

func TestSSECompatFailuresRemainFailures(t *testing.T) {
	for _, tc := range []struct {
		name, stream, wantError string
	}{
		{"empty", "", "data_events=0 decoded_events=0 saw_done=false"},
		{"bare DONE", "data: [DONE]\n\n", "saw_done=true"},
		{"truncated", "data: {\"type\":\"response.output_text.delta\",\"delta\":\"partial\"}\n\n", "data_events=1 decoded_events=1"},
		{"explicit type wins", "event: response.completed\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"partial\"}\n\n", "协议终止事件前结束"},
		{"empty explicit type", "event: response.completed\ndata: {\"type\":\"\"}\n\n", "协议终止事件前结束"},
		{"event does not leak across heartbeat", "event: response.completed\n\ndata: {}\n\n", "协议终止事件前结束"},
		{"message is not a protocol type", "event: message\ndata: {}\n\n", "协议终止事件前结束"},
		{"wrong protocol", "data: {\"choices\":[{\"delta\":{\"content\":\"answer\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", "Chat Completions choices"},
		{"untyped upstream error", "data: {\"error\":{\"message\":\"history rejected\",\"code\":400}}\n\n", "history rejected"},
		{"event cannot mask upstream error", "event: response.completed\ndata: {\"error\":{\"message\":\"history rejected\"}}\n\n", "history rejected"},
		{"typed failure", "data: {\"type\":\"response.failed\",\"response\":{\"error\":{\"message\":\"history rejected\"}}}\n\n", "history rejected"},
		{"invalid JSON", "data: {broken}\n\n", "不是合法 JSON"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			metrics, err := sse.ConvertStream(w, strings.NewReader(tc.stream), model.ProtocolOpenAIResponses, codec.DownstreamOpenAIResponses, false, "client", nil)
			if err == nil || !strings.Contains(err.Error(), tc.wantError) || metrics == nil || !metrics.ResponseError {
				t.Fatalf("failure: err=%v metrics=%+v", err, metrics)
			}
			var errorsSeen int
			for _, event := range conversionEvents(t, w.Body.String()) {
				if event.Text("type") == "error" {
					errorsSeen++
				}
				if event.Text("type") == "response.completed" {
					t.Fatalf("failed stream synthesized success: %s", w.Body.String())
				}
			}
			if errorsSeen != 1 {
				t.Fatalf("want one actionable error, got %d: %s", errorsSeen, w.Body.String())
			}
		})
	}
}

func TestSSECompatFailureAcrossDownstreams(t *testing.T) {
	for _, downstream := range []codec.DownstreamProtocol{codec.DownstreamGemini, codec.DownstreamOpenAIChat, codec.DownstreamAnthropic, codec.DownstreamOpenAIResponses} {
		t.Run(string(downstream), func(t *testing.T) {
			w := httptest.NewRecorder()
			_, err := sse.ConvertStream(w, strings.NewReader("data: [DONE]\n\n"), model.ProtocolOpenAIResponses, downstream, downstream == codec.DownstreamGemini, "client", nil)
			if err == nil || !strings.Contains(w.Body.String(), "协议终止事件前结束") {
				t.Fatalf("missing protocol error: err=%v body=%s", err, w.Body.String())
			}
			for _, marker := range []string{`"type":"response.completed"`, `"type":"message_stop"`, `"finish_reason":"stop"`, `"finishReason":"STOP"`} {
				if strings.Contains(w.Body.String(), marker) {
					t.Fatalf("failure must not synthesize success %q: %s", marker, w.Body.String())
				}
			}
		})
	}
}

func TestBYOKStreamHTTPDelivery(t *testing.T) {
	for _, tc := range []struct {
		name, payload, contentType string
		status                     int
	}{
		{"before first event", "", "application/json", http.StatusBadGateway},
		{"after text", "data: {\"type\":\"response.output_text.delta\",\"delta\":\"partial\"}\n\n", "text/event-stream", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				w.WriteHeader(http.StatusOK)
				_, _ = io.WriteString(w, tc.payload)
			}))
			defer upstream.Close()
			cfg, _, _, server := newSandboxServer(t)
			configureProvider(t, cfg, model.ProtocolOpenAIResponses, upstream.URL, "fixture-model")
			port := startProxy(t, server)
			const input = `{"model":"studio-custom-model","request":{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}}`
			resp, raw := requestJSON(t, http.MethodPost, proxyURL(port, "/v1internal:streamGenerateContent"), input, nil)
			if resp.StatusCode != tc.status || !strings.HasPrefix(resp.Header.Get("Content-Type"), tc.contentType) ||
				!strings.Contains(string(raw), `"error"`) || strings.Contains(string(raw), `"finishReason":"STOP"`) {
				t.Fatalf("status=%d content type=%q body=%s", resp.StatusCode, resp.Header.Get("Content-Type"), raw)
			}
		})
	}
}

func TestBYOKGeminiHonorsExplicitToolRestriction(t *testing.T) {
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"functionCallingConfig":{"mode":"NONE"}`) {
			t.Errorf("上游未收到工具限制: %s", body)
		}
		out := `{"candidates":[{"content":{"role":"model","parts":[{"functionCall":{"name":"lookup","id":"c1","args":{}}}]},"finishReason":"STOP"}]}`
		if r.URL.Query().Get("alt") == "sse" {
			w.Header().Set("Content-Type", "text/event-stream")
			out = "data: " + out + "\n\n"
		}
		_, _ = io.WriteString(w, out)
	}))
	defer upstream.Close()
	cfg, _, _, server := newSandboxServer(t)
	configureProvider(t, cfg, model.ProtocolGeminiGenerateContent, upstream.URL, "m")
	url := proxyURL(startProxy(t, server), "/v1/chat/completions")
	const body = `{"model":"studio-custom-model","messages":[{"role":"user","content":"hello"}],"tools":[{"type":"function","function":{"name":"lookup"}}],"tool_choice":`
	for _, tail := range []string{`"none"}`, `"none","stream":true,"session_id":"fixture"}`} {
		resp, raw := requestJSON(t, http.MethodPost, url, body+tail, nil)
		if resp.StatusCode != http.StatusBadGateway || strings.Contains(string(raw), `"tool_calls"`) || !strings.Contains(string(raw), `"error"`) {
			t.Fatalf("禁用工具被下发: %d %s", resp.StatusCode, raw)
		}
	}
	resp, raw := requestJSON(t, http.MethodPost, url, body+`{"type":"function","function":{"name":"unknown"}}}`, nil)
	if resp.StatusCode != http.StatusUnprocessableEntity || calls.Load() != 2 || !strings.Contains(string(raw), `"error"`) {
		t.Fatalf("无合法工具时应在本地拒绝: %d %s calls=%d", resp.StatusCode, raw, calls.Load())
	}
}

func TestBYOKResponsesIncompleteDelivery(t *testing.T) {
	for _, tc := range []struct{ reason, finish string }{
		{"max_output_tokens", "MAX_TOKENS"},
		{"content_filter", "SAFETY"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, `data: {"type":"response.output_text.delta","delta":"partial answer"}`+"\n\n"+
					`data: {"type":"response.output_item.done","item":{"id":"fc_1","call_id":"call_1","type":"function_call","name":"forbidden","arguments":"{}"}}`+"\n\n"+
					"event: response.incomplete\ndata: "+`{"response":{"status":"incomplete","incomplete_details":{"reason":"`+tc.reason+`"},"usage":{"input_tokens":5,"output_tokens":3,"total_tokens":8}}}`+"\n\n")
			}))
			defer upstream.Close()
			cfg, _, _, server := newSandboxServer(t)
			configureProvider(t, cfg, model.ProtocolOpenAIResponses, upstream.URL, "fixture-model")
			port := startProxy(t, server)
			const input = `{"model":"studio-custom-model","session_id":"fixture","request":{"contents":[{"role":"user","parts":[{"text":"hello"}]}],"tools":[{"functionDeclarations":[{"name":"allowed"}]}],"toolConfig":{"functionCallingConfig":{"mode":"NONE"}}}}`
			resp, raw := requestJSON(t, http.MethodPost, proxyURL(port, "/v1internal:streamGenerateContent"), input, nil)
			body := string(raw)
			if resp.StatusCode != http.StatusOK || calls.Load() != 1 || !strings.Contains(body, `"finishReason":"`+tc.finish+`"`) ||
				!strings.Contains(body, "partial answer") || !strings.Contains(body, `"totalTokenCount":8`) ||
				strings.Contains(body, `"functionCall"`) || strings.Contains(body, `"error"`) {
				t.Fatalf("unexpected bounded response: status=%d attempts=%d body=%s", resp.StatusCode, calls.Load(), body)
			}
		})
	}
}

func TestSSEKeepAliveDuringSlowUpstream(t *testing.T) {
	t.Run("ConvertStream", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			pr, pw := io.Pipe()
			go func() {
				defer pw.Close()
				time.Sleep(40 * time.Second)
				_, _ = io.WriteString(pw, "data: {\"choices\":[{\"delta\":{\"content\":\"hello\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
			}()

			w := httptest.NewRecorder()
			_, err := sse.ConvertStream(w, pr, model.ProtocolOpenAIChatCompletions, codec.DownstreamOpenAIChat, false, "client-model", nil)
			if err != nil {
				t.Fatalf("ConvertStream error = %v", err)
			}
			got := w.Body.String()
			if strings.Count(got, ": keepalive\n\n") != 2 {
				t.Fatalf("ConvertStream output missing keepalive comment: %q", got)
			}
			if !strings.Contains(got, "hello") {
				t.Fatalf("ConvertStream output missing content: %q", got)
			}
		})
	})

	t.Run("StreamSSEThrough", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			pr, pw := io.Pipe()
			go func() {
				defer pw.Close()
				time.Sleep(40 * time.Second)
				_, _ = io.WriteString(pw, "data: {\"choices\":[{\"delta\":{\"content\":\"world\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
			}()

			w := httptest.NewRecorder()
			_, err := sse.StreamSSEThrough(w, pr, nil)
			if err != nil {
				t.Fatalf("StreamSSEThrough error = %v", err)
			}
			got := w.Body.String()
			if strings.Count(got, ": keepalive\n\n") != 2 {
				t.Fatalf("StreamSSEThrough output missing keepalive comment: %q", got)
			}
			if !strings.Contains(got, "world") {
				t.Fatalf("StreamSSEThrough output missing content: %q", got)
			}
		})
	})
}
