package proxy

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestObserveResponseUsage(t *testing.T) {
	body := `{"response":{"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":20,"cachedContentTokenCount":30,"totalTokenCount":120},"candidates":[{"finishReason":"STOP"}]}}`
	for _, wire := range []string{body, "[" + body + "]", "data: " + body + "\n\n"} {
		u, complete := ObserveResponseUsage([]byte(wire))
		if !complete || u == nil || u.InputTokens == nil || *u.InputTokens != 100 || u.CacheReadTokens == nil || *u.CacheReadTokens != 30 || u.OutputTokens == nil || *u.OutputTokens != 20 || u.TotalTokens == nil || *u.TotalTokens != 120 {
			t.Fatalf("raw usage=%+v complete=%v", u, complete)
		}
		if u.CacheWriteTokens != nil || u.ReasoningTokens != nil {
			t.Fatalf("unknown fields filled: %+v", u)
		}
	}
	for _, wire := range []string{`{}`, `[]`, "data: [DONE]\n\n", `{"usage":{"prompt_tokens":-1}}`, `{"usage":`} {
		if u, complete := ObserveResponseUsage([]byte(wire)); u != nil || complete {
			t.Fatalf("unexpected usage=%+v complete=%v for %q", u, complete, wire)
		}
	}
	u, complete := ObserveResponseUsage([]byte(`{"usageMetadata":{"promptTokenCount":0}}`))
	if complete || u == nil || u.InputTokens == nil || *u.InputTokens != 0 || u.OutputTokens != nil || u.TotalTokens != nil {
		t.Fatalf("partial zero usage=%+v complete=%v", u, complete)
	}
	// 已读到有效用量但末尾 SSE 边界缺失：保留字段，不能宣告完整。
	if u, complete := ObserveResponseUsage([]byte("data: " + body)); u == nil || complete {
		t.Fatalf("truncated usage=%+v complete=%v", u, complete)
	}
}

func TestPromptOptimizeActivityUnknownUsage(t *testing.T) {
	state := string(CompressionStatePromptOptimize)
	for _, body := range []string{`{}`, `{"usage":{"completion_tokens":0}}`} {
		for _, stream := range []bool{false, true} {
			metrics := observeNonStreamUsage([]byte(body), nil)
			if stream {
				var err error
				metrics, err = StreamSSEThrough(httptest.NewRecorder(), strings.NewReader("data: "+body+"\n\ndata: [DONE]\n\n"), nil)
				if err != nil {
					t.Fatal(err)
				}
			}
			row := &model.ActivityLog{CompressionState: &state}
			applyActivityMetrics(row, metrics)
			if row.InputTokens != nil || row.TotalTokens != nil || row.CacheReadTokens != nil || row.ReasoningTokens != nil {
				t.Fatalf("unknown usage filled: %+v", row)
			}
			if body == "{}" && row.OutputTokens != nil {
				t.Fatalf("unknown output filled: %+v", row)
			}
			if body != "{}" && (row.OutputTokens == nil || *row.OutputTokens != 0) {
				t.Fatal("explicit zero must be preserved")
			}
		}
	}
}

func TestUsageAccountingSnapshots(t *testing.T) {
	frame := func(payload string) string { return "data: " + payload + "\n\n" }
	chat := `{"id":"chat-upstream","choices":[],"usage":{"prompt_tokens":100,"completion_tokens":40,"prompt_tokens_details":{"cached_tokens":30},"completion_tokens_details":{"reasoning_tokens":10},"total_tokens":140}}`
	gemini := `{"responseId":"official-upstream","response":{"candidates":[{"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":30,"cachedContentTokenCount":30,"thoughtsTokenCount":10,"totalTokenCount":140}}}`
	anthropic := frame(`{"type":"message_start","message":{"id":"msg-upstream","usage":{"input_tokens":70,"output_tokens":0,"cache_read_input_tokens":30,"cache_creation_input_tokens":5}}}`) +
		frame(`{"type":"message_delta","usage":{"output_tokens":20}}`) + frame(`{"type":"message_delta","usage":{"output_tokens":40}}`) + frame(`{"type":"message_stop"}`)
	responses := `{"type":"response.completed","response":{"id":"resp-upstream","status":"completed","usage":{"input_tokens":100,"output_tokens":40,"input_tokens_details":{"cached_tokens":30},"output_tokens_details":{"reasoning_tokens":10},"total_tokens":140}}}`
	for _, tc := range []struct {
		name, stream, id                             string
		input, output, read, write, reasoning, total int
		complete, wantErr                            bool
	}{
		{"chat cumulative", frame(chat) + frame(chat) + frame("[DONE]"), "chat-upstream", 70, 30, 30, 0, 10, 140, true, false},
		{"official cumulative", frame(gemini) + frame(gemini), "official-upstream", 70, 30, 30, 0, 10, 140, true, false},
		{"unattributed total", frame(strings.Replace(chat, `"total_tokens":140`, `"total_tokens":160`, 1)) + frame("[DONE]"), "chat-upstream", 70, 30, 30, 0, 10, 160, false, false},
		{"partial total then complete", frame(`{"usageMetadata":{"promptTokenCount":100,"totalTokenCount":140}}`) + frame(gemini), "official-upstream", 70, 30, 30, 0, 10, 140, true, false},
		{"partial details then complete", frame(`{"usage":{"total_tokens":20,"prompt_tokens_details":{"cached_tokens":30},"completion_tokens_details":{"reasoning_tokens":10}}}`) + frame(chat) + frame("[DONE]"), "chat-upstream", 70, 30, 30, 0, 10, 140, true, false},
		{"invalid numbers remain incomplete", frame(`{"usage":{"prompt_tokens":1.5}}`) + frame(chat) + frame("[DONE]"), "chat-upstream", 70, 30, 30, 0, 10, 140, false, false},
		{"anthropic partial snapshots", anthropic, "msg-upstream", 70, 40, 30, 5, 0, 145, true, false},
		{"anthropic missing final usage", frame(`{"type":"message_start","message":{"id":"msg-upstream","usage":{"input_tokens":70,"output_tokens":0,"cache_read_input_tokens":30,"cache_creation_input_tokens":5}}}`) + frame(`{"type":"message_stop"}`), "msg-upstream", 70, 0, 30, 5, 0, 105, false, false},
		{"responses", frame(responses), "resp-upstream", 70, 30, 30, 0, 10, 140, true, false},
		{"explicit zero", frame(chat) + frame(`{"usage":{"prompt_tokens":0,"completion_tokens":0,"total_tokens":0,"prompt_tokens_details":{"cached_tokens":0},"completion_tokens_details":{"reasoning_tokens":0}}}`) + frame("[DONE]"), "chat-upstream", 0, 0, 0, 0, 0, 0, true, false},
		{"missing terminal", frame(chat), "chat-upstream", 70, 30, 30, 0, 10, 140, false, true},
		{"missing event boundary", "data: " + responses, "resp-upstream", 70, 30, 30, 0, 10, 140, false, false},
		{"incomplete response", frame(strings.ReplaceAll(responses, "completed", "incomplete")), "resp-upstream", 70, 30, 30, 0, 10, 140, false, false},
		{"no usage is not estimated", frame(`{"choices":[{"delta":{"content":"a long enough text to estimate tokens"}}]}`) + frame("[DONE]"), "", 0, 0, 0, 0, 0, 0, false, false},
		{"invalid cache", frame(`{"usage":{"prompt_tokens":2,"completion_tokens":0,"prompt_tokens_details":{"cached_tokens":3}}}`) + frame("[DONE]"), "", 0, 0, 3, 0, 0, 3, false, false},
		{"fractional usage", frame(`{"usage":{"prompt_tokens":1.5,"completion_tokens":2}}`) + frame("[DONE]"), "", 0, 0, 0, 0, 0, 0, false, false},
		{"anthropic DONE is not message_stop", strings.TrimSuffix(anthropic, frame(`{"type":"message_stop"}`)) + frame("[DONE]"), "msg-upstream", 70, 40, 30, 5, 0, 145, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			m, err := StreamSSEThrough(w, strings.NewReader(tc.stream), nil)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v", err)
			}
			got := []int{m.InputTokens, m.OutputTokens, m.CacheReadTokens, m.CacheWriteTokens, m.ReasoningTokens, m.TotalTokens}
			want := []int{tc.input, tc.output, tc.read, tc.write, tc.reasoning, tc.total}
			if !reflect.DeepEqual(got, want) || m.ResponseID != tc.id || m.UsageComplete != tc.complete {
				t.Fatalf("metrics = %+v, counts want %v", m, want)
			}
			if w.Body.String() != tc.stream {
				t.Fatal("observation changed wire bytes")
			}
			if m.ResponseError != (tc.name == "incomplete response") {
				t.Fatalf("usage observation changed response error classification: %+v", m)
			}
		})
	}
	t.Run("read failure retains observed usage", func(t *testing.T) {
		m, err := StreamSSEThrough(httptest.NewRecorder(), io.MultiReader(strings.NewReader(frame(chat)), usageErrorReader{}), nil)
		if !errors.Is(err, io.ErrUnexpectedEOF) || m.InputTokens != 70 || m.UsageComplete {
			t.Fatalf("metrics=%+v err=%v", m, err)
		}
	})
	t.Run("converted EOF retains upstream usage", func(t *testing.T) {
		for _, tc := range []struct {
			protocol, stream, id string
			output               int
		}{
			{model.ProtocolOpenAIChatCompletions, frame(chat), "chat-upstream", 30},
			{model.ProtocolAnthropicMessages, strings.TrimSuffix(anthropic, frame(`{"type":"message_stop"}`)), "msg-upstream", 40},
		} {
			observer := NewStreamObserver(nil)
			w := httptest.NewRecorder()
			metrics, err := ConvertStream(w, io.TeeReader(strings.NewReader(tc.stream), observer), tc.protocol, DownstreamGemini, false, "custom", nil)
			observer.Finalize(0, http.StatusOK)
			metrics = observer.applyUsage(metrics, err == nil)
			if err == nil || metrics.UsageComplete || metrics.InputTokens != 70 || metrics.OutputTokens != tc.output || metrics.ResponseID != tc.id {
				t.Fatalf("%s: metrics=%+v err=%v", tc.protocol, metrics, err)
			}
			if strings.Contains(w.Body.String(), `"finishReason":"STOP"`) {
				t.Fatal("truncated conversion emitted successful completion")
			}
		}
	})
	t.Run("response ID safety", checkResponseIDSafety)
	t.Run("responses nonstream explicit status", checkNonstreamResponseStatus)
	t.Run("Gemini policy refusal is not transport EOF", func(t *testing.T) {
		payload := `{"responseId":"blocked-upstream","promptFeedback":{"blockReason":"SAFETY"}}`
		chunks, err := DecodeGeminiChunk([]byte(payload))
		if err != nil || len(chunks) != 1 || chunks[0].Kind != NeutralChunkError || chunks[0].ErrStatus != 422 {
			t.Fatalf("neutral refusal contract: chunks=%+v err=%v", chunks, err)
		}
		for _, body := range []string{payload, `{"response":` + payload + `}`} {
			wire := frame(body)
			reader := &responseTransportReader{Reader: strings.NewReader(wire)}
			w := httptest.NewRecorder()
			m, err := StreamSSEThrough(w, reader, nil)
			if err != nil || reader.readErr != nil || !m.ResponseError || m.UsageComplete || m.ResponseID != "blocked-upstream" || w.Body.String() != wire {
				t.Fatalf("refusal misclassified or wire changed: metrics=%+v err=%v", m, err)
			}
		}
	})
	t.Run("nonstream bounded capture", func(t *testing.T) {
		for _, body := range []string{chat, strings.Repeat(" ", maxResponseIdentityBytes) + chat} {
			var dst strings.Builder
			m, err := copyResponseWithUsageObservation(&dst, strings.NewReader(body), nil)
			if err != nil || dst.String() != body {
				t.Fatal("copy changed response", err)
			}
			if m.UsageComplete != (len(body) <= maxResponseIdentityBytes) {
				t.Fatalf("metrics=%+v", m)
			}
		}
	})
}

func checkResponseIDSafety(t *testing.T) {
	for _, id := range []string{"upstream-id", strings.Repeat("x", maxUpstreamResponseIDBytes)} {
		body := `{"choices":[],"id":"` + id + `"}`
		if m := observeNonStreamUsage([]byte(body), nil); m.ResponseID != id {
			t.Fatalf("valid ID was lost: %q", m.ResponseID)
		}
	}
	for _, body := range []string{
		`{"id":"event-local","type":"response.output_item.added","item":{"id":"tool-id"}}`,
		`{"choices":[],"id":"bad\nid"}`,
		`{"choices":[],"id":"bad id"}`,
		`{"choices":[],"id":"` + strings.Repeat("x", 257) + `"}`,
	} {
		if m := observeNonStreamUsage([]byte(body), nil); m.ResponseID != "" {
			t.Fatalf("unsafe ID %q", m.ResponseID)
		}
	}
}

func checkNonstreamResponseStatus(t *testing.T) {
	for _, status := range []string{"completed", "in_progress", "queued", "cancelled", "incomplete", "failed", "", "unknown"} {
		for _, wrapped := range []bool{false, true} {
			body := fmt.Sprintf(`{"object":"response","id":"resp-upstream","status":%q,"usage":{"input_tokens":100,"output_tokens":40}}`, status)
			if wrapped {
				body = `{"response":` + body + `}`
			}
			m := observeNonStreamUsage([]byte(body), nil)
			meta := (&Server{}).activityUsageMetadata("model", m, true, false)
			if m.UsageComplete != (status == "completed") || meta["usage_complete"] != (status == "completed") || m.InputTokens != 100 || m.OutputTokens != 40 || m.ResponseID != "resp-upstream" {
				t.Fatalf("status=%q wrapped=%v: metrics=%+v metadata=%v", status, wrapped, m, meta)
			}
		}
	}
}

type usageErrorReader struct{}

func (usageErrorReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

// Compare with the unobserved converter, not the exclusive accounting view.
// This checks that logging leaves wire behavior alone without blessing legacy mappings.
func wireUsageSnapshots(t *testing.T, body string, stream bool) []map[string]any {
	t.Helper()
	payloads := []string{body}
	if stream {
		payloads = nil
		reader := bufio.NewReader(strings.NewReader(body))
		for {
			payload, _, done, err := readSSEEvent(reader)
			if errors.Is(err, io.EOF) || done {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			if payload != "" {
				payloads = append(payloads, payload)
			}
		}
	}
	var snapshots []map[string]any
	for _, payload := range payloads {
		var root map[string]any
		if err := json.Unmarshal([]byte(payload), &root); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"response", "message"} {
			if nested, ok := mapValue(root, key); ok {
				root = nested
			}
		}
		if usage, ok := mapValue(root, "usage", "usageMetadata"); ok {
			snapshots = append(snapshots, usage)
		}
	}
	return snapshots
}
