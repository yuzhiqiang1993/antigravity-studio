package proxy_test

import (
	"context"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
)

type sseCompatErrorReader struct{ err error }

func (r sseCompatErrorReader) Read([]byte) (int, error) { return 0, r.err }

func TestSSECompatTransportErrors(t *testing.T) {
	for _, readErr := range []error{io.ErrUnexpectedEOF, context.Canceled} {
		w := httptest.NewRecorder()
		metrics, err := proxy.ConvertStream(w, io.MultiReader(strings.NewReader("data: {\"type\":\"response.output_text.delta\",\"delta\":\"partial\"}\n\n"), sseCompatErrorReader{readErr}), model.ProtocolOpenAIResponses, proxy.DownstreamOpenAIResponses, false, "client", nil)
		if err == nil || !strings.Contains(err.Error(), readErr.Error()) || !metrics.ResponseError {
			t.Fatalf("transport failure: %v %+v", err, metrics)
		}
		wantErrorEvent := readErr != context.Canceled
		if strings.Contains(w.Body.String(), `"type":"error"`) != wantErrorEvent || strings.Contains(w.Body.String(), `"type":"response.completed"`) {
			t.Fatalf("transport error frame: %s", w.Body.String())
		}
	}
}

func TestSSECompatErrorPayloadWinsOverEvent(t *testing.T) {
	for _, protocol := range []string{model.ProtocolOpenAIResponses, model.ProtocolAnthropicMessages} {
		event := "response.completed"
		if protocol == model.ProtocolAnthropicMessages {
			event = "message_stop"
		}
		w := httptest.NewRecorder()
		_, err := proxy.ConvertStream(w, strings.NewReader("event: "+event+"\ndata: {\"error\":{\"message\":\"history rejected\"}}\n\n"), protocol, proxy.DownstreamOpenAIResponses, false, "client", nil)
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
			_, err := proxy.ConvertStream(w, strings.NewReader(tc.stream), tc.protocol, proxy.DownstreamOpenAIResponses, false, "client", nil)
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
			metrics, err := proxy.ConvertStream(w, strings.NewReader(tc.stream), model.ProtocolOpenAIResponses, proxy.DownstreamOpenAIResponses, false, "client", nil)
			if err == nil || !strings.Contains(err.Error(), tc.wantError) || metrics == nil || !metrics.ResponseError {
				t.Fatalf("failure: err=%v metrics=%+v", err, metrics)
			}
			var errorsSeen int
			for _, event := range conversionEvents(t, w.Body.String()) {
				if event["type"] == "error" {
					errorsSeen++
				}
				if event["type"] == "response.completed" {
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
	for _, downstream := range []proxy.DownstreamProtocol{proxy.DownstreamGemini, proxy.DownstreamOpenAIChat, proxy.DownstreamAnthropic, proxy.DownstreamOpenAIResponses} {
		t.Run(string(downstream), func(t *testing.T) {
			w := httptest.NewRecorder()
			_, err := proxy.ConvertStream(w, strings.NewReader("data: [DONE]\n\n"), model.ProtocolOpenAIResponses, downstream, downstream == proxy.DownstreamGemini, "client", nil)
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
