package sse

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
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
	if u, complete := ObserveResponseUsage([]byte("data: " + body)); u == nil || complete {
		t.Fatalf("truncated usage=%+v complete=%v", u, complete)
	}
}

func TestResponsesIncompleteUsage(t *testing.T) {
	const initial = `{"type":"response.in_progress","response":{"status":"in_progress","usage":{"input_tokens":12,"output_tokens":0,"total_tokens":12}}}`
	for _, tc := range []struct {
		name, response string
		output         int
		complete       bool
		failed         bool
	}{
		{"token limit", `{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"usage":{"input_tokens":12,"output_tokens":3,"total_tokens":15}}`, 3, true, false},
		{"filtered", `{"status":"incomplete","incomplete_details":{"reason":"content_filter"},"usage":{"input_tokens":12,"output_tokens":0,"total_tokens":12}}`, 0, true, false},
		{"missing final usage", `{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"}}`, 0, false, false},
		{"unknown reason", `{"status":"incomplete","incomplete_details":{"reason":"unknown"},"usage":{"input_tokens":12,"output_tokens":3,"total_tokens":15}}`, 3, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			terminal := `{"type":"response.incomplete","response":` + tc.response + `}`
			body := "data: " + initial + "\n\ndata: " + terminal + "\n\n"
			metrics, err := StreamSSEThrough(httptest.NewRecorder(), strings.NewReader(body), nil)
			if err != nil || metrics.ResponseError != tc.failed || metrics.UsageComplete != tc.complete ||
				metrics.InputTokens != 12 || metrics.OutputTokens != tc.output {
				t.Fatalf("stream metrics=%+v, error=%v", metrics, err)
			}
			metrics = ObserveNonStreamUsage([]byte(tc.response), nil)
			if metrics.ResponseError != tc.failed || metrics.UsageComplete != tc.complete || metrics.OutputTokens != tc.output {
				t.Fatalf("non-stream metrics=%+v", metrics)
			}
		})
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
			metrics, err := ConvertStream(w, io.TeeReader(strings.NewReader(tc.stream), observer), tc.protocol, codec.DownstreamGemini, false, "custom", nil)
			observer.Finalize(0, http.StatusOK)
			metrics = observer.ApplyUsage(metrics, err == nil)
			if err == nil || metrics.UsageComplete || metrics.InputTokens != 70 || metrics.OutputTokens != tc.output || metrics.ResponseID != tc.id {
				t.Fatalf("%s: metrics=%+v err=%v", tc.protocol, metrics, err)
			}
			if strings.Contains(w.Body.String(), `"finishReason":"STOP"`) {
				t.Fatal("truncated conversion emitted successful completion")
			}
		}
	})
	t.Run("response ID safety", checkResponseIDSafety)
	t.Run("nonstream bounded capture", func(t *testing.T) {
		for _, body := range []string{chat, strings.Repeat(" ", MaxResponseIdentityBytes) + chat} {
			var dst strings.Builder
			m, err := CopyResponseWithUsageObservation(&dst, strings.NewReader(body), nil)
			if err != nil || dst.String() != body {
				t.Fatal("copy changed response", err)
			}
			if m.UsageComplete != (len(body) <= MaxResponseIdentityBytes) {
				t.Fatalf("metrics=%+v", m)
			}
		}
	})
	t.Run("nonstream large base64 image response preserves usage model and image count", func(t *testing.T) {
		imgB64 := strings.Repeat("iVBORw0KGgoAAAANSUhEUg==", 8000) // ~192KB > 64KB
		body := `{"response":{"candidates":[{"content":{"role":"model","parts":[{"inlineData":{"mimeType":"image/png","data":"` + imgB64 + `"}},{"text":"rendered \"ok\" \\\\ done"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":120,"candidatesTokenCount":1290,"totalTokenCount":1410},"modelVersion":"gemini-nano-banana-3","responseId":"resp-img-01"}}`
		var dst strings.Builder
		var observedModel string
		m, err := CopyResponseWithUsageObservation(&dst, strings.NewReader(body), func(mid string) {
			observedModel = mid
		})
		if err != nil || dst.String() != body {
			t.Fatalf("copy altered response: err=%v len=%d want=%d", err, dst.Len(), len(body))
		}
		if !m.UsageComplete || m.InputTokens != 120 || m.OutputTokens != 1290 || m.TotalTokens != 1410 {
			t.Fatalf("unexpected usage metrics: %+v", m)
		}
		if observedModel != "gemini-nano-banana-3" || m.ResponseModelID != "gemini-nano-banana-3" || m.ResponseID != "resp-img-01" {
			t.Fatalf("unexpected response identity: model=%q metrics=%+v", observedModel, m)
		}
		if m.GeneratedImageCount != 1 || m.GeneratedImageMimeType != "image/png" {
			t.Fatalf("unexpected image metrics: count=%d mime=%q", m.GeneratedImageCount, m.GeneratedImageMimeType)
		}
		// 即使超过 64KB，ObserveResponseModel 也应正常识别模型与 blockReason。
		blocked := `{"response":{"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"image/jpeg","data":"` + imgB64 + `"}}]}}],"promptFeedback":{"blockReason":"SAFETY"},"modelVersion":"gemini-nano-banana-3"}}`
		var blockedModel string
		if !ObserveResponseModel([]byte(blocked), func(mid string) { blockedModel = mid }) || blockedModel != "gemini-nano-banana-3" {
			t.Fatalf("ObserveResponseModel failed on large JSON: model=%q", blockedModel)
		}
	})
}

func checkResponseIDSafety(t *testing.T) {
	for _, id := range []string{"upstream-id", strings.Repeat("x", maxUpstreamResponseIDBytes)} {
		body := `{"choices":[],"id":"` + id + `"}`
		if m := ObserveNonStreamUsage([]byte(body), nil); m.ResponseID != id {
			t.Fatalf("valid ID was lost: %q", m.ResponseID)
		}
	}
	for _, body := range []string{
		`{"id":"event-local","type":"response.output_item.added","item":{"id":"tool-id"}}`,
		`{"choices":[],"id":"bad\nid"}`,
		`{"choices":[],"id":"bad id"}`,
		`{"choices":[],"id":"` + strings.Repeat("x", 257) + `"}`,
	} {
		if m := ObserveNonStreamUsage([]byte(body), nil); m.ResponseID != "" {
			t.Fatalf("unsafe ID %q", m.ResponseID)
		}
	}
}

type usageErrorReader struct{}

func (usageErrorReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestObserverMultilinePayloadPreservesForwardedBytes(t *testing.T) {
	const wire = "data: {\"choices\":\r\n: keepalive\r\ndata: [{\"delta\":\r\ndata: {\"content\":\"中文\"}}]}\r\n\r\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\"!\"}}]}\n\ndata: [DONE]\n\n"
	for _, step := range []int{1, 17, len(wire)} {
		o := NewStreamObserver(nil)
		input := []byte(wire)
		for i := 0; i < len(input); i += step {
			if err := o.FeedBytes(input[i:min(i+step, len(input))]); err != nil {
				t.Fatal(err)
			}
		}
		if got := o.ApplyUsage(nil, true).OutputText; got != "中文!" || !o.streamCompleted || string(input) != wire {
			t.Fatalf("step %d: output=%q done=%v input changed=%v", step, got, o.streamCompleted, string(input) != wire)
		}
	}
}

func TestResponsesObserverTracksEachOutputPart(t *testing.T) {
	o := NewStreamObserver(nil)
	for _, event := range []string{
		`{"type":"response.output_text.delta","item_id":"m1","delta":"abc"}`,
		`{"type":"response.output_text.done","item_id":"m1","text":"abcdef"}`,
		`{"type":"response.output_item.done","item":{"type":"message","id":"m1","content":[{"type":"output_text","text":"abcdef"},{"type":"output_text","text":"def"}]}}`,
		`{"type":"response.completed","response":{"status":"completed","output":[{"type":"message","id":"m1","content":[{"text":"abcdef"},{"text":"def"}]},{"type":"message","id":"m2","content":[{"text":"def"}]}]}}`,
	} {
		o.FeedPayloadBytes([]byte(event))
	}
	if got := o.ApplyUsage(nil, true).OutputText; got != "abcdefdefdef" {
		t.Fatalf("分段快照重复或丢失: %q", got)
	}
	o.BeginContinuation()
	o.FeedPayloadBytes([]byte(`{"type":"response.output_text.done","item_id":"m1","text":"abcdef"}`))
	if got := o.ApplyUsage(nil, true).OutputText; got != "abcdef" {
		t.Fatalf("新一轮误用旧正文摘要: %q", got)
	}
}

func TestObserverStatusContinuationAndResponsesFallbacks(t *testing.T) {
	t.Run("non-completed status in response.completed does not mark streamCompleted", func(t *testing.T) {
		for _, status := range []string{"in_progress", "queued", "failed"} {
			obs := NewStreamObserver(nil)
			obs.FeedPayloadBytes([]byte(`{"type":"response.completed","response":{"id":"r1","status":"` + status + `","usage":{"input_tokens":5,"output_tokens":2,"total_tokens":7}}}`))
			if obs.streamCompleted || obs.usageComplete() {
				t.Fatalf("status=%s must not mark streamCompleted or usageComplete", status)
			}
		}
	})

	t.Run("BeginContinuation clears blocked tool calls text and resets lastChunkTime", func(t *testing.T) {
		obs := NewStreamObserver(nil)
		obs.FeedPayloadBytes([]byte(`{"choices":[{"delta":{"content":"draft","tool_calls":[{"index":0,"id":"t1","function":{"name":"forbidden","arguments":"{}"}}]}}]}`))
		obs.FeedPayloadBytes([]byte(`{"choices":[{"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":10,"completion_tokens":4,"total_tokens":14}}`))
		obs.lastChunkTime = time.Now().Add(-10 * time.Second)
		before := time.Now()
		obs.BeginContinuation()
		if len(obs.toolCalls) != 0 || obs.toolCallName != "" || obs.outputText.Len() != 0 {
			t.Fatalf("continuation leaked previous turn state: tools=%+v name=%q text=%q", obs.toolCalls, obs.toolCallName, obs.outputText.String())
		}
		if obs.lastChunkTime.Before(before) {
			t.Fatalf("lastChunkTime was not reset on BeginContinuation")
		}
		obs.FeedPayloadBytes([]byte(`{"choices":[{"delta":{"content":"clean"},"finish_reason":"stop"}],"usage":{"prompt_tokens":8,"completion_tokens":3,"total_tokens":11}}`))
		m := obs.ApplyUsage(nil, true)
		if len(m.ToolCalls) != 0 || m.ToolCallName != "" || m.OutputText != "clean" || m.TotalTokens != 25 {
			t.Fatalf("unexpected continuation metrics: %+v", m)
		}
	})

	t.Run("responses observer skips incomplete function_call and backfills text without duplication", func(t *testing.T) {
		obs := NewStreamObserver(nil)
		obs.FeedPayloadBytes([]byte(`{"type":"response.output_item.done","item":{"type":"function_call","id":"fc_inc","call_id":"c_inc","name":"partial_tool","status":"incomplete","arguments":"{"}}`))
		obs.FeedPayloadBytes([]byte(`{"type":"response.output_item.done","item":{"type":"function_call","id":"fc_prog","call_id":"c_prog","name":"prog_tool","status":"in_progress","arguments":"{"}}`))
		obs.FeedPayloadBytes([]byte(`{"type":"response.output_text.done","text":"hello done"}`))
		obs.FeedPayloadBytes([]byte(`{"type":"response.output_item.done","item":{"type":"message","content":[{"type":"output_text","text":"hello done"}]}}`))
		m := obs.ApplyUsage(nil, true)
		if len(m.ToolCalls) != 0 || m.ToolCallName != "" {
			t.Fatalf("incomplete/in_progress function_call polluted observer: %+v", m.ToolCalls)
		}
		if m.OutputText != "hello done" {
			t.Fatalf("fallback OutputText = %q, want %q", m.OutputText, "hello done")
		}

		// 有 delta 后不再被 done 事件重复拼接。
		obsDelta := NewStreamObserver(nil)
		obsDelta.FeedPayloadBytes([]byte(`{"type":"response.output_text.delta","delta":"streamed "}`))
		obsDelta.FeedPayloadBytes([]byte(`{"type":"response.output_text.delta","delta":"text"}`))
		obsDelta.FeedPayloadBytes([]byte(`{"type":"response.output_text.done","text":"streamed text"}`))
		obsDelta.FeedPayloadBytes([]byte(`{"type":"response.output_item.done","item":{"type":"message","content":[{"type":"output_text","text":"streamed text"}]}}`))
		if got := obsDelta.ApplyUsage(nil, true).OutputText; got != "streamed text" {
			t.Fatalf("delta + done duplicated OutputText: %q", got)
		}
	})
}
