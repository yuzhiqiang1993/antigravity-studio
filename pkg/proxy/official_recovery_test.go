package proxy

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func newOfficialRecoverySandbox(t *testing.T, strategy model.AccountSelectionStrategy) *Server {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root)
	paths := store.NewAppDataPaths(root)
	config, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	var fixture []model.AccountInfo
	for _, id := range []string{"primary", "backup"} {
		fixture = append(fixture, model.AccountInfo{
			ID: id, IsActive: id == "primary", Status: model.AccountStatusActive,
			Profile: model.AccountProfile{Email: id + "@example.invalid"},
			Tokens:  model.OAuthTokens{AccessToken: id + "-token", RefreshToken: id + "-refresh", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()},
		})
	}
	if err := accounts.SaveAccounts(fixture); err != nil {
		t.Fatal(err)
	}
	family, reset := "claude", time.Now().Add(time.Hour).Unix()
	for _, account := range fixture {
		if err := accounts.SaveQuotaSnapshot(account.ID, model.AccountQuotaSnapshot{
			AccountID: account.ID, FetchedAt: time.Now().UnixMilli(),
			Models: []model.ModelQuotaInfo{
				{ID: "claude-sonnet-4", Family: &family, Window: model.QuotaWindowUnknown},
				{ID: "claude-weekly", Family: &family, Window: model.QuotaWindowWeekly, Percentage: 80, RemainingFraction: .8, ResetTimeEpochSeconds: &reset},
				{ID: "claude-5h", Family: &family, Window: model.QuotaWindowFiveHour, Percentage: 80, RemainingFraction: .8, ResetTimeEpochSeconds: &reset},
			},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := config.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig = model.AccountPoolRelayConfig{
			Enabled: true, Strategy: strategy, CandidateMinPercent: 5,
			ExcludedAccountIDs: []string{"backup"},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Avoid NewServer's default pricing catalog lookup outside the sandbox.
	return &Server{
		configStore: config, accountStore: accounts,
		accountPool: pool.NewAccountPool(accounts, pool.WithConfigStore(config)),
		refreshAccessToken: func(context.Context, string, *model.AccountInfo, *network.Registry) (string, int64, error) {
			return "", 0, errors.New("fixture refresh failure; OAuth must not be called")
		},
	}
}

func runOfficialRecoveryRequest(t *testing.T, server *Server, path, incoming string) *httptest.ResponseRecorder {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	body := `{"model":"claude-sonnet-4","contents":[{"role":"user","parts":[{"text":"hello"}]}]}`
	if strings.Contains(path, "loadCodeAssist") {
		body = `{}`
	}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer "+incoming)
	req.Header.Set("X-Antigravity-Client", "Zed")
	req.Header.Set("X-Session-Id", t.Name())
	recorder := httptest.NewRecorder()
	server.handleOfficialRequest(recorder, req)
	return recorder
}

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
	t.Run("response ID safety", func(t *testing.T) {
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
	})
	t.Run("responses nonstream explicit status", func(t *testing.T) {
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
	})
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

func TestUsageActivityForwarding(t *testing.T) {
	anthropicStream := "data: " + `{"type":"message_start","message":{"id":"msg-upstream","model":"priced-model","usage":{"input_tokens":70,"output_tokens":0,"cache_read_input_tokens":30,"cache_creation_input_tokens":5}}}` + "\n\n" +
		"data: " + `{"type":"message_delta","usage":{"output_tokens":20}}` + "\n\n" +
		"data: " + `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":40}}` + "\n\n" +
		"data: " + `{"type":"message_stop"}` + "\n\n"
	chat := `{"id":"chat-upstream","model":"priced-model","choices":[{"message":{"content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":100,"completion_tokens":40,"prompt_tokens_details":{"cached_tokens":30},"completion_tokens_details":{"reasoning_tokens":10},"total_tokens":140}}`
	for _, tc := range []struct {
		name, protocol, path, payload string
		stream, official, retry       bool
		output, write, reasoning      int
		upstreamModel                 string
		firstText                     bool
	}{
		{"byok chat passthrough", model.ProtocolOpenAIChatCompletions, "/v1/chat/completions", chat, false, false, false, 30, 0, 10, "priced-model", false},
		{"byok chat converted", model.ProtocolOpenAIChatCompletions, "/v1beta/models/custom:generateContent", chat, false, false, false, 30, 0, 10, "priced-model", false},
		{"byok vendor price", model.ProtocolOpenAIChatCompletions, "/v1/chat/completions", chat, false, false, false, 30, 0, 10, "vendor/priced-model", false},
		{"byok unknown vendor stays unpriced", model.ProtocolOpenAIChatCompletions, "/v1/chat/completions", chat, false, false, false, 30, 0, 10, "unknown-vendor/priced-model", false},
		{"byok stream converted", model.ProtocolOpenAIChatCompletions, "/v1beta/models/custom:streamGenerateContent", "data: " + chat + "\n\ndata: [DONE]\n\n", true, false, false, 30, 0, 10, "priced-model", false},
		{
			"byok chat stream text",
			model.ProtocolOpenAIChatCompletions, "/v1/chat/completions",
			"data: " + `{"id":"chat-upstream","model":"priced-model","choices":[{"delta":{"content":"hello"}}]}` + "\n\n" +
				"data: " + `{"id":"chat-upstream","model":"priced-model","choices":[{"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":100,"completion_tokens":40,"prompt_tokens_details":{"cached_tokens":30},"completion_tokens_details":{"reasoning_tokens":10},"total_tokens":140}}` + "\n\ndata: [DONE]\n\n",
			true, false, false, 30, 0, 10, "priced-model", true,
		},
		{"byok anthropic stream passthrough", model.ProtocolAnthropicMessages, "/v1/messages", anthropicStream, true, false, false, 40, 5, 0, "priced-model", false},
		{"byok anthropic stream converted", model.ProtocolAnthropicMessages, "/v1/chat/completions", anthropicStream, true, false, false, 40, 5, 0, "priced-model", false},
		{"byok anthropic converted", model.ProtocolAnthropicMessages, "/v1/chat/completions", `{"id":"msg-upstream","type":"message","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":70,"output_tokens":40,"cache_read_input_tokens":30,"cache_creation_input_tokens":5}}`, false, false, false, 40, 5, 0, "priced-model", false},
		{"byok gemini converted", model.ProtocolGeminiGenerateContent, "/v1/chat/completions", `{"responseId":"gemini-upstream","candidates":[{"content":{"parts":[{"text":"ok"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":30,"cachedContentTokenCount":30,"thoughtsTokenCount":10}}`, false, false, false, 30, 0, 10, "priced-model", false},
		{"byok responses converted", model.ProtocolOpenAIResponses, "/v1/chat/completions", `{"id":"resp-upstream","object":"response","status":"completed","output":[],"usage":{"input_tokens":100,"output_tokens":40,"input_tokens_details":{"cached_tokens":30},"output_tokens_details":{"reasoning_tokens":10}}}`, false, false, false, 30, 0, 10, "priced-model", false},
		{"official", "", "/v1internal:generateContent", `{"responseId":"official-upstream","response":{"candidates":[{"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":30,"cachedContentTokenCount":30,"thoughtsTokenCount":10}}}`, false, true, false, 30, 0, 10, "claude-sonnet-4", false},
		{"official metadata-only stream", "", "/v1internal:streamGenerateContent", "data: " + `{"responseId":"official-upstream","response":{"candidates":[{"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":30,"cachedContentTokenCount":30,"thoughtsTokenCount":10}}}` + "\n\ndata: [DONE]\n\n", true, true, false, 30, 0, 10, "claude-sonnet-4", false},
		{"official retry", "", "/v1internal:generateContent", `{"responseId":"final-attempt","response":{"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":30,"cachedContentTokenCount":30,"thoughtsTokenCount":10}}}`, false, true, true, 30, 0, 10, "claude-sonnet-4", false},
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
			s.SetPricingCatalog(store.NewPricingCatalogFromJSON([]byte(`{"priced-model":{"input":1,"output":2,"cache_read":0.1,"cache_write":3,"reasoning":4},"vendor/priced-model":{"input":10,"output":20,"cache_read":1,"reasoning":40},"canonical-model":{"input":0,"output":0,"cache_read":0,"cache_write":0,"reasoning":0},"claude-sonnet-4":{"input":1,"output":2,"cache_read":0.1,"reasoning":4}}`)))
			if err := s.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.ActivityPersistenceEnabled = true
				if !tc.official {
					binding, canonical := "binding", "canonical-model"
					cfg.Providers = []model.Provider{{ID: "provider", Name: "Fixture", Protocol: tc.protocol, BaseURL: "https://upstream.invalid", Enabled: true}}
					cfg.ProviderModelBindings = []model.ProviderModelBinding{{BindingID: binding, ProviderConfigID: "provider", ProviderModelID: tc.upstreamModel, CanonicalModelID: &canonical, Enabled: true}}
					cfg.ModelRouteVariants = []model.ModelRouteVariant{{VariantID: "custom", CatalogModelID: "custom", RuntimeModelID: "custom", BindingID: &binding, Kind: model.ModelVariantDirect, Enabled: true}}
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			attempts := 0
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(*http.Request) (*http.Response, error) {
				attempts++
				status, payload := 200, tc.payload
				if tc.retry && attempts == 1 {
					status, payload = 503, `{"usageMetadata":{"promptTokenCount":12,"candidatesTokenCount":3}}`
				}
				contentType := "application/json"
				if tc.stream {
					contentType = "text/event-stream"
				}
				return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {contentType}}, Body: io.NopCloser(strings.NewReader(payload))}, nil
			})}
			w := httptest.NewRecorder()
			if tc.official {
				w = runOfficialRecoveryRequest(t, s, tc.path, "primary-token")
			} else {
				r := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(fmt.Sprintf(`{"model":"custom","stream":%v,"messages":[{"role":"user","content":"hello"}]}`, tc.stream)))
				s.handleChatCompletions(w, r)
			}
			if w.Code != 200 {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			downstream := DetectDownstreamProtocol(tc.path)
			if tc.official || !NeedsConversion(downstream, tc.protocol) {
				if w.Body.String() != tc.payload {
					t.Fatal("passthrough wire changed")
				}
			} else {
				var baseline string
				if tc.stream {
					recorder := httptest.NewRecorder()
					if _, err := ConvertStream(recorder, strings.NewReader(tc.payload), tc.protocol, downstream, false, "custom", nil); err != nil {
						t.Fatal(err)
					}
					baseline = recorder.Body.String()
				} else {
					payload, _, err := ConvertNonStream([]byte(tc.payload), tc.protocol, downstream, false, "custom")
					if err != nil {
						t.Fatal(err)
					}
					baseline = string(payload)
				}
				got, want := wireUsageSnapshots(t, w.Body.String(), tc.stream), wireUsageSnapshots(t, baseline, tc.stream)
				if len(want) == 0 || !reflect.DeepEqual(got, want) {
					t.Fatalf("accounting modified wire usage: got %v, baseline %v", got, want)
				}
			}
			deadline := time.Now().Add(3 * time.Second)
			for {
				page, err := activity.QueryLogs(1, 20, "", "", 0)
				if err != nil {
					t.Fatal(err)
				}
				var entry *model.ActivityLog
				for i := range page.Items {
					if page.Items[i].StatusCode == 200 {
						entry = &page.Items[i]
						break
					}
				}
				if entry != nil {
					if (!tc.stream || tc.name == "official metadata-only stream") && entry.FirstTokenMs != nil {
						t.Fatalf("unobserved first token = %d ms, want nil", *entry.FirstTokenMs)
					}
					if entry.InputTokens == nil || *entry.InputTokens != 70 || entry.OutputTokens == nil || *entry.OutputTokens != tc.output || entry.CacheReadTokens == nil || *entry.CacheReadTokens != 30 || entry.CacheWriteTokens == nil || *entry.CacheWriteTokens != tc.write || entry.ReasoningTokens == nil || *entry.ReasoningTokens != tc.reasoning {
						t.Fatalf("activity=%+v", entry)
					}
					// 压缩状态与重试次数必须真实落库；首文本只认正文文本帧。
					if entry.CompressionState == nil || *entry.CompressionState != "none" {
						t.Fatalf("compression_state=%v, want none", entry.CompressionState)
					}
					wantRetry := 0
					if tc.retry {
						wantRetry = 1
					}
					if entry.RetryCount != wantRetry {
						t.Fatalf("retry_count=%d, want %d", entry.RetryCount, wantRetry)
					}
					if tc.firstText {
						if entry.FirstTextMs == nil || *entry.FirstTextMs <= 0 {
							t.Fatalf("first_text_ms=%v, want >0", entry.FirstTextMs)
						}
					} else if entry.FirstTextMs != nil {
						t.Fatalf("unexpected first_text_ms=%d", *entry.FirstTextMs)
					}
					var meta map[string]any
					if entry.ExtraMetadataJSON == nil {
						t.Fatal("missing metadata")
					}
					if err := json.Unmarshal([]byte(*entry.ExtraMetadataJSON), &meta); err != nil {
						t.Fatal(err)
					}
					wantPrice := s.GetPricingCatalog().EstimateCost(tc.upstreamModel, 70, int64(tc.output), 30, int64(tc.write), int64(tc.reasoning))
					if wantPrice.Matched {
						if meta["pricing_key"] != tc.upstreamModel || meta["cost_usd"] != wantPrice.CostUSD {
							t.Fatalf("upstream price replaced by canonical/provider fallback: %v", meta)
						}
					} else if _, present := meta["cost_usd"]; present {
						t.Fatalf("unknown vendor borrowed a price: %v", meta)
					}
					if meta["usage_complete"] != !tc.retry || meta["pricing_matched"] != wantPrice.Matched || meta["cost_lower_bound"] != (tc.retry || !wantPrice.Complete) || meta["response_id"] == nil || meta["usage_semantics_version"] != float64(1) {
						t.Fatalf("metadata=%v", meta)
					}
					wantID := map[string]string{
						model.ProtocolOpenAIChatCompletions: "chat-upstream",
						model.ProtocolAnthropicMessages:     "msg-upstream",
						model.ProtocolGeminiGenerateContent: "gemini-upstream",
						model.ProtocolOpenAIResponses:       "resp-upstream",
						"":                                  "official-upstream",
					}[tc.protocol]
					if tc.retry {
						wantID = "final-attempt"
					}
					if meta["response_id"] != wantID {
						t.Fatalf("response ID must come from upstream, not the encoder: %v", meta)
					}
					if tc.retry && (attempts != 2 || meta["response_id"] != "final-attempt") {
						t.Fatalf("attempts=%d meta=%v", attempts, meta)
					}
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("no completed activity")
				}
				time.Sleep(20 * time.Millisecond)
			}
		})
	}
}

func TestUsagePricingMetadata(t *testing.T) {
	s := &Server{}
	s.SetPricingCatalog(store.NewPricingCatalogFromJSON([]byte(`{"full":{"input":1,"output":2,"cache_read":0.1,"cache_write":3,"reasoning":4},"partial":{"input":1},"free":{"input":0,"output":0,"cache_read":0,"cache_write":0,"reasoning":0}}`)))
	t.Run("observed total reconciliation", func(t *testing.T) {
		for _, total := range []int{140, 160} {
			body := fmt.Sprintf(`{"responseId":"upstream-id","response":{"candidates":[{"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":30,"cachedContentTokenCount":30,"thoughtsTokenCount":10,"totalTokenCount":%d}}}`, total)
			for _, stream := range []bool{false, true} {
				t.Run(fmt.Sprintf("total=%d/stream=%v", total, stream), func(t *testing.T) {
					var metrics *SSEMetrics
					if stream {
						// The first snapshot cannot yet account for the reported total.
						wire := "data: " + `{"usageMetadata":{"promptTokenCount":100,"totalTokenCount":140}}` + "\n\ndata: " + body + "\n\n"
						var err error
						metrics, err = StreamSSEThrough(httptest.NewRecorder(), strings.NewReader(wire), nil)
						if err != nil {
							t.Fatal(err)
						}
					} else {
						metrics = observeNonStreamUsage([]byte(body), nil)
					}
					complete := total == 140
					got := []int{metrics.InputTokens, metrics.OutputTokens, metrics.CacheReadTokens, metrics.CacheWriteTokens, metrics.ReasoningTokens, metrics.TotalTokens}
					if !reflect.DeepEqual(got, []int{70, 30, 30, 0, 10, total}) || metrics.UsageComplete != complete || metrics.ResponseError {
						t.Fatalf("metrics=%+v", metrics)
					}
					meta := s.activityUsageMetadata("full", metrics, true, true)
					if meta["usage_complete"] != complete || meta["cost_lower_bound"] != !complete || meta["pricing_matched"] != true || math.Abs(meta["cost_usd"].(float64)-0.000173) > 1e-12 {
						t.Fatalf("unattributed tokens must not be priced as known dimensions: %v", meta)
					}
				})
			}
		}
	})
	t.Run("partial frames retain explicit total", func(t *testing.T) {
		for _, tc := range []struct {
			name, usage                 string
			initialTotal, output, total int
			complete                    bool
		}{
			{"same output", `{"completion_tokens":40}`, 160, 40, 160, false},
			{"empty usage", `{}`, 160, 40, 160, false},
			{"partially explained", `{"completion_tokens":50}`, 160, 50, 160, false},
			{"components reach total", `{"completion_tokens":60}`, 160, 60, 160, true},
			{"components exceed total", `{"completion_tokens":70}`, 160, 70, 170, true},
			{"explicit replacement", `{"total_tokens":140}`, 160, 40, 140, true},
			{"explicit replacement still inconsistent", `{"total_tokens":150}`, 160, 40, 150, false},
			{"consistent total becomes stale", `{"completion_tokens":50}`, 140, 50, 150, true},
			{"underreported total with empty usage", `{}`, 130, 40, 130, false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				wire := fmt.Sprintf("data: {\"usage\":{\"prompt_tokens\":100,\"completion_tokens\":40,\"total_tokens\":%d}}\n\ndata: {\"usage\":%s}\n\ndata: [DONE]\n\n", tc.initialTotal, tc.usage)
				w := httptest.NewRecorder()
				metrics, err := StreamSSEThrough(w, strings.NewReader(wire), nil)
				if err != nil || metrics.ResponseError || w.Body.String() != wire {
					t.Fatalf("usage changed forwarding or response classification: metrics=%+v err=%v", metrics, err)
				}
				got := []int{metrics.InputTokens, metrics.OutputTokens, metrics.CacheReadTokens, metrics.CacheWriteTokens, metrics.ReasoningTokens, metrics.TotalTokens}
				if !reflect.DeepEqual(got, []int{100, tc.output, 0, 0, 0, tc.total}) || metrics.UsageComplete != tc.complete {
					t.Errorf("metrics=%+v; want output=%d total=%d complete=%v", metrics, tc.output, tc.total, tc.complete)
				}
				meta := s.activityUsageMetadata("full", metrics, true, false)
				cost := float64(100+2*tc.output) / 1e6
				if meta["usage_complete"] != tc.complete || meta["cost_lower_bound"] != !tc.complete || meta["pricing_matched"] != true || math.Abs(meta["cost_usd"].(float64)-cost) > 1e-12 {
					t.Fatalf("partial usage erased total evidence or changed component pricing: %v", meta)
				}
			})
		}
	})
	m := &SSEMetrics{InputTokens: 70, OutputTokens: 30, CacheReadTokens: 30, CacheWriteTokens: 5, ReasoningTokens: 10, UsageComplete: true, ResponseID: "upstream-id"}
	for _, tc := range []struct {
		key                      string
		complete, matched, lower bool
	}{
		{"full", true, true, false}, {"full", false, true, true}, {"partial", true, true, true}, {"missing", true, false, true}, {"free", true, true, false},
	} {
		t.Run(fmt.Sprintf("%s/%v", tc.key, tc.complete), func(t *testing.T) {
			meta := s.activityUsageMetadata(tc.key, m, tc.complete, false)
			if meta["usage_complete"] != tc.complete || meta["pricing_matched"] != tc.matched || meta["cost_lower_bound"] != tc.lower || meta["usage_semantics_version"] != 1 || meta["response_id"] != "upstream-id" {
				t.Fatalf("metadata=%v", meta)
			}
			if _, ok := meta["cost_usd"]; ok != tc.matched {
				t.Fatalf("unknown price presented as free: %v", meta)
			}
			if tc.key == "full" && math.Abs(meta["cost_usd"].(float64)-0.000188) > 1e-12 {
				t.Fatalf("exclusive dimensions or cache write priced incorrectly: %v", meta)
			}
			raw, _ := json.Marshal(meta)
			encoded := string(raw)
			entry := &model.ActivityLog{ExtraMetadataJSON: &encoded}
			applyOfficialActivityAttribution(entry, model.SessionAttribution{RequestedModelID: "requested", DecisionReason: "retained"})
			var merged map[string]any
			if err := json.Unmarshal([]byte(*entry.ExtraMetadataJSON), &merged); err != nil {
				t.Fatal(err)
			}
			if merged["response_id"] != "upstream-id" || merged["decision_reason"] != "retained" || merged["pricing_matched"] != tc.matched {
				t.Fatalf("attribution lost usage: %v", merged)
			}
		})
	}
}

func TestOfficialUnauthorizedPoolRecovery(t *testing.T) {
	for _, strategy := range []model.AccountSelectionStrategy{model.StrategyStickySession, model.StrategyRoundRobin} {
		for _, condition := range []string{"excluded", "cooldown", "restricted", "other-host", "eligible"} {
			t.Run(string(strategy)+"/"+condition, func(t *testing.T) {
				s := newOfficialRecoverySandbox(t, strategy)
				var otherHost atomic.Bool
				s.SetActiveHostEmailsProvider(func() []string {
					if otherHost.Load() {
						return []string{"backup@example.invalid"}
					}
					return nil
				})
				var attemptsMu sync.Mutex
				var attempts []string
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					attemptsMu.Lock()
					attempts = append(attempts, r.Header.Get("Authorization"))
					n := len(attempts)
					attemptsMu.Unlock()
					if n > 1 {
						_, _ = io.WriteString(w, `{"candidates":[]}`)
						return
					}
					if err := s.configStore.Update(func(cfg *model.AppConfig) error {
						if condition != "excluded" {
							cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
						}
						return nil
					}); err != nil {
						t.Error(err)
					}
					switch condition {
					case "cooldown":
						s.accountPool.MarkCooldown("backup", time.Hour, "claude")
					case "restricted":
						accounts := s.accountStore.GetAccounts()
						accounts[1].ClaudeStatus = model.ProviderStatusRestricted
						if err := s.accountStore.SaveAccounts(accounts); err != nil {
							t.Error(err)
						}
					case "other-host":
						otherHost.Store(true)
					}
					w.WriteHeader(http.StatusUnauthorized)
					_, _ = io.WriteString(w, `{"error":{"message":"expired fixture token"}}`)
				}))
				t.Cleanup(upstream.Close)
				t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)
				s.httpClient = upstream.Client()
				s.httpClient.Timeout = 3 * time.Second
				var refreshed []string
				s.refreshAccessToken = func(ctx context.Context, _ string, account *model.AccountInfo, _ *network.Registry) (string, int64, error) {
					if _, ok := ctx.Deadline(); !ok {
						t.Error("refresh lost request deadline")
					}
					refreshed = append(refreshed, account.ID)
					if account.ID == "primary" {
						return "", 0, errors.New("primary refresh failed")
					}
					return "backup-refreshed", time.Now().Add(time.Hour).Unix(), nil
				}
				response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
				wantStatus := http.StatusUnauthorized
				wantAttempts := []string{"Bearer primary-token"}
				if condition == "eligible" {
					wantStatus = http.StatusOK
					wantAttempts = append(wantAttempts, "Bearer backup-token")
				}
				attemptsMu.Lock()
				defer attemptsMu.Unlock()
				if response.Code != wantStatus || !reflect.DeepEqual(attempts, wantAttempts) {
					t.Errorf("status=%d attempts=%v; want %d %v", response.Code, attempts, wantStatus, wantAttempts)
				}
				if !reflect.DeepEqual(refreshed, []string{"primary"}) {
					t.Errorf("refreshed=%v; AI recovery must only refresh current account", refreshed)
				}
			})
		}
	}
}

func TestOfficialUnauthorizedRefreshRechecksEligibility(t *testing.T) {
	for _, strategy := range []model.AccountSelectionStrategy{model.StrategyStickySession, model.StrategyRoundRobin, model.StrategyFailoverRelay, model.StrategyResetFirst} {
		for _, condition := range []string{"eligible", "excluded", "cooldown", "restricted", "eligible-backup", "disabled-during-refresh", "strategy-changed"} {
			t.Run(string(strategy)+"/"+condition, func(t *testing.T) {
				s := newOfficialRecoverySandbox(t, strategy)
				var attempts []string
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Header.Get("Authorization") == "Bearer primary-token" {
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					_, _ = io.WriteString(w, `{"candidates":[]}`)
				}))
				t.Cleanup(upstream.Close)
				t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)
				transport := upstream.Client().Transport
				s.httpClient = &http.Client{Timeout: 3 * time.Second, Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
					attempts = append(attempts, r.Header.Get("Authorization"))
					return transport.RoundTrip(r)
				})}
				s.refreshAccessToken = func(_ context.Context, _ string, account *model.AccountInfo, _ *network.Registry) (string, int64, error) {
					if account.ID != "primary" {
						t.Errorf("unexpected refresh of %s", account.ID)
					}
					if err := s.configStore.Update(func(cfg *model.AppConfig) error {
						switch condition {
						case "excluded":
							cfg.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"primary", "backup"}
						case "eligible-backup":
							cfg.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"primary"}
						case "disabled-during-refresh":
							cfg.AccountPoolRelayConfig.Enabled = false
						case "strategy-changed":
							cfg.AccountPoolRelayConfig.Strategy = model.StrategyRoundRobin
							if strategy == model.StrategyRoundRobin {
								cfg.AccountPoolRelayConfig.Strategy = model.StrategyStickySession
							}
						}
						return nil
					}); err != nil {
						t.Fatal(err)
					}
					switch condition {
					case "cooldown":
						s.accountPool.MarkCooldown("primary", time.Hour, "claude")
					case "restricted":
						accounts := s.accountStore.GetAccounts()
						accounts[0].ClaudeStatus = model.ProviderStatusRestricted
						if err := s.accountStore.SaveAccounts(accounts); err != nil {
							t.Fatal(err)
						}
					}
					return "primary-refreshed", time.Now().Add(time.Hour).Unix(), nil
				}
				response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
				wantStatus := http.StatusUnauthorized
				wantAttempts := []string{"Bearer primary-token"}
				switch condition {
				case "eligible":
					wantStatus = http.StatusOK
					wantAttempts = append(wantAttempts, "Bearer primary-refreshed")
				case "eligible-backup":
					wantStatus = http.StatusOK
					wantAttempts = append(wantAttempts, "Bearer backup-token")
				}
				if response.Code != wantStatus || !reflect.DeepEqual(attempts, wantAttempts) {
					t.Fatalf("status=%d attempts=%v; want %d %v", response.Code, attempts, wantStatus, wantAttempts)
				}
			})
		}
	}
}

func TestOfficialDisabledHostCredentials(t *testing.T) {
	for _, entry := range []struct {
		path   string
		direct bool
	}{{"/v1internal:generateContent", false}, {"/v1internal:loadCodeAssist", false}, {"/v1internal:fetchAvailableModels", false}, {"/v1internal:fetchAvailableModels", true}} {
		for _, identity := range []string{"known token", "unknown token", "unknown token with current host", "host credentials", "expired token", "missing credentials", "host missing credentials"} {
			t.Run(fmt.Sprintf("%s/direct=%t/%s", entry.path, entry.direct, identity), func(t *testing.T) {
				s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
				if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.Enabled = false; return nil }); err != nil {
					t.Fatal(err)
				}
				incoming, wantToken, wantAccount := "backup-token", "backup-token", "backup"
				wantStatus := http.StatusOK
				var wantRefreshes []string
				switch identity {
				case "unknown token":
					incoming, wantToken, wantAccount = "untracked-host-token", "untracked-host-token", ""
				case "unknown token with current host":
					incoming, wantToken, wantAccount = "untracked-host-token", "untracked-host-token", ""
				case "host credentials":
					incoming = ""
				case "expired token":
					accounts := s.accountStore.GetAccounts()
					accounts[1].Tokens.ExpiryTimestamp = time.Now().Add(-time.Hour).Unix()
					if err := s.accountStore.SaveAccounts(accounts); err != nil {
						t.Fatal(err)
					}
					wantToken, wantRefreshes = "backup-refreshed", []string{"backup"}
				case "missing credentials", "host missing credentials":
					incoming, wantToken, wantAccount, wantStatus = "", "", "", http.StatusBadGateway
					if identity == "host missing credentials" {
						accounts := s.accountStore.GetAccounts()
						accounts[1].Tokens = model.OAuthTokens{}
						if err := s.accountStore.SaveAccounts(accounts); err != nil {
							t.Fatal(err)
						}
					}
				}
				if identity == "unknown token with current host" || identity == "host credentials" || identity == "host missing credentials" {
					s.SetHostActiveEmailProvider(func(string) string { return "backup@example.invalid" })
				}
				s.inFlightRegistry = NewInFlightRegistry()
				t.Cleanup(s.inFlightRegistry.Close)
				var refreshed []string
				s.refreshAccessToken = func(_ context.Context, _ string, acc *model.AccountInfo, _ *network.Registry) (string, int64, error) {
					refreshed = append(refreshed, acc.ID)
					return acc.ID + "-refreshed", time.Now().Add(time.Hour).Unix(), nil
				}
				attempts := 0
				transport := recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
					attempts++
					wantTimeout := network.APITimeout
					if strings.Contains(entry.path, "generateContent") {
						wantTimeout = network.GatewayTimeout
					}
					deadline, ok := r.Context().Deadline()
					if remaining := time.Until(deadline); !ok || remaining < wantTimeout-time.Second || remaining > wantTimeout {
						t.Fatalf("upstream timeout=%s (deadline present: %v), want %s", remaining, ok, wantTimeout)
					}
					if got := extractBearerToken(r.Header.Get("Authorization")); got != wantToken {
						t.Fatalf("upstream token=%q want=%q", got, wantToken)
					}
					if strings.Contains(entry.path, "generateContent") {
						sessions := s.inFlightRegistry.GetActiveSessions()
						if len(sessions) != 1 || sessions[0].AccountID != wantAccount || sessions[0].RoutingStrategy != "" || sessions[0].IsRelayed {
							t.Fatalf("host attribution=%+v want account=%q", sessions, wantAccount)
						}
						if identity == "unknown token with current host" {
							if sessions[0].HostAccountEmail != "backup@example.invalid" || sessions[0].DecisionReason != "Relay disabled; keep host account" {
								t.Fatalf("unknown token host display attribution=%+v", sessions[0])
							}
						}
					}
					return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"models":{}}`)), Request: r}, nil
				})
				s.clientRegistry = network.NewRegistry()
				t.Cleanup(s.clientRegistry.CloseAll)
				s.clientRegistry.GlobalAPIClient().Transport = transport
				s.clientRegistry.GetGatewayClient(nil).Transport = transport
				s.httpClient = s.buildHttpClientWithRegistry(s.clientRegistry)
				body := `{"metadata":{"ideType":"ANTIGRAVITY"}}`
				if strings.Contains(entry.path, "generateContent") {
					body = `{"model":"claude-sonnet-4"}`
				}
				req := httptest.NewRequest(http.MethodPost, entry.path, strings.NewReader(body))
				if incoming != "" {
					req.Header.Set("Authorization", "Bearer "+incoming)
				}
				req.Header.Set("X-Antigravity-Client", "Antigravity IDE")
				response := httptest.NewRecorder()
				if entry.direct {
					s.handleOfficialCatalogRequest(response, req, entry.path)
				} else {
					s.handleOfficialRequest(response, req)
				}
				wantAttempts := 1
				if wantStatus != 200 {
					wantAttempts = 0
				}
				if response.Code != wantStatus || attempts != wantAttempts || !reflect.DeepEqual(refreshed, wantRefreshes) {
					t.Fatalf("status=%d attempts=%d refreshes=%v; want %d/%d/%v", response.Code, attempts, refreshed, wantStatus, wantAttempts, wantRefreshes)
				}
				if wantStatus != 200 && !strings.Contains(response.Body.String(), "凭据") {
					t.Fatalf("missing explicit credential error: %s", response.Body.String())
				}
			})
		}
	}
}

func TestOfficialDisabledRetriesStayOnHost(t *testing.T) {
	for _, entry := range []struct {
		path   string
		direct bool
	}{{"/v1internal:generateContent", false}, {"/v1internal:loadCodeAssist", false}, {"/v1internal:fetchAvailableModels", false}, {"/v1internal:fetchAvailableModels", true}} {
		for _, failure := range []string{"401", "401 refresh failure", "401 repeated", "unknown 401", "unknown 401 with current host", "503", "expired 503", "transport"} {
			t.Run(fmt.Sprintf("%s/direct=%t/%s", entry.path, entry.direct, failure), func(t *testing.T) {
				s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
				if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.Enabled = false; return nil }); err != nil {
					t.Fatal(err)
				}
				if failure == "unknown 401 with current host" {
					s.SetHostActiveEmailProvider(func(string) string { return "backup@example.invalid" })
				}
				if failure == "expired 503" {
					accounts := s.accountStore.GetAccounts()
					accounts[1].Tokens.ExpiryTimestamp = time.Now().Add(-time.Hour).Unix()
					if err := s.accountStore.SaveAccounts(accounts); err != nil {
						t.Fatal(err)
					}
				}
				serving := pool.NewFailoverRelayAccountSelector()
				serving.SetServingAccount("backup", "claude", "primary")
				s.accountPool = pool.NewAccountPool(s.accountStore, pool.WithConfigStore(s.configStore), pool.WithSelector(serving))
				s.accountPool.MarkCooldown("backup", time.Hour)
				for range pool.FailuresToTrip {
					s.accountPool.GetCircuitBreaker().RecordFailure("backup", "claude", 503)
				}
				var refreshed []string
				s.refreshAccessToken = func(_ context.Context, _ string, acc *model.AccountInfo, _ *network.Registry) (string, int64, error) {
					refreshed = append(refreshed, acc.ID)
					if acc.ID != "backup" {
						t.Fatalf("disabled recovery switched to %s", acc.ID)
					}
					if failure == "401 refresh failure" {
						return "", 0, errors.New("isolated host refresh failure")
					}
					return "backup-refreshed", time.Now().Add(time.Hour).Unix(), nil
				}
				incoming, wantStatus := "backup-token", http.StatusOK
				want := []string{"backup-token", "backup-token"}
				var wantRefreshes []string
				switch failure {
				case "401", "401 repeated":
					want, wantRefreshes = []string{"backup-token", "backup-refreshed"}, []string{"backup"}
					if failure == "401 repeated" {
						wantStatus = http.StatusUnauthorized
					}
				case "401 refresh failure":
					want, wantRefreshes, wantStatus = []string{"backup-token"}, []string{"backup"}, http.StatusUnauthorized
				case "unknown 401", "unknown 401 with current host":
					incoming, want, wantStatus = "untracked-host-token", []string{"untracked-host-token"}, http.StatusUnauthorized
				case "expired 503":
					want, wantRefreshes = []string{"backup-refreshed", "backup-refreshed"}, []string{"backup"}
				}
				var attempts []string
				s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
					attempts = append(attempts, extractBearerToken(r.Header.Get("Authorization")))
					status := http.StatusOK
					if strings.Contains(failure, "401") && (len(attempts) == 1 || failure == "401 repeated") {
						status = http.StatusUnauthorized
					} else if len(attempts) == 1 {
						if failure == "transport" {
							return nil, errors.New("isolated host connection failure")
						}
						status = http.StatusServiceUnavailable
					}
					return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"models":{}}`)), Request: r}, nil
				})}
				req := httptest.NewRequest(http.MethodPost, entry.path, strings.NewReader(`{"model":"claude-sonnet-4"}`))
				req.Header.Set("Authorization", "Bearer "+incoming)
				req.Header.Set("X-Antigravity-Client", "Antigravity IDE")
				response := httptest.NewRecorder()
				if entry.direct {
					s.handleOfficialCatalogRequest(response, req, entry.path)
				} else {
					s.handleOfficialRequest(response, req)
				}
				if response.Code != wantStatus || !reflect.DeepEqual(attempts, want) || !reflect.DeepEqual(refreshed, wantRefreshes) {
					t.Fatalf("status=%d attempts=%v refreshes=%v; want %d/%v/%v", response.Code, attempts, refreshed, wantStatus, want, wantRefreshes)
				}
				if serving.GetServingAccount("backup", "claude") != "primary" {
					t.Fatal("disabled request touched generation serving assignments")
				}
				for _, id := range []string{"primary", "backup"} {
					if latency, rate := s.accountPool.GetTelemetry().GetEWMA(id); latency != pool.DefaultBaselineLatencyMs || rate != 1 {
						t.Fatalf("disabled request produced %s scheduling feedback: %g/%g", id, latency, rate)
					}
				}
			})
		}
	}
}

func TestOfficialRoutingStrategyReflectsRequestRelayMode(t *testing.T) {
	for _, mode := range []string{"disabled", "single", "pooled"} {
		t.Run(mode, func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
			if err := s.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.AccountPoolRelayConfig.Enabled = mode != "disabled"
				cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if mode == "single" {
				if err := s.accountStore.SaveAccounts(s.accountStore.GetAccounts()[:1]); err != nil {
					t.Fatal(err)
				}
			}
			s.inFlightRegistry = NewInFlightRegistry()
			t.Cleanup(s.inFlightRegistry.Close)
			want := ""
			if mode == "pooled" {
				want = model.StrategyRoundRobin
			}
			checks := 0
			checkAttribution := func() {
				checks++
				sessions := s.inFlightRegistry.GetActiveSessions()
				if len(sessions) != 1 || sessions[0].RoutingStrategy != want {
					t.Fatalf("in-flight sessions=%+v; want routing_strategy=%q", sessions, want)
				}
				if sessions[0].AccountID != "primary" || sessions[0].IsRelayed {
					t.Fatalf("fixture must serve on the host even when RR executes: %+v", sessions[0])
				}
			}
			s.onEvent = func(event model.TopologyEvent) {
				if event.Type == "request_start" || event.Type == "request_end" {
					checkAttribution()
				}
			}
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				checkAttribution()
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`)), Request: r}, nil
			})}
			response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
			if response.Code != http.StatusOK || checks != 3 {
				t.Fatalf("status=%d attribution checks=%d; want 200 and start/forward/end checks", response.Code, checks)
			}
			if s.configStore.Get().AccountPoolRelayConfig.Strategy != model.StrategyRoundRobin {
				t.Fatal("runtime attribution changed the saved scheduling strategy")
			}
		})
	}
}

func TestOfficialRetryExcludesRequestFailures(t *testing.T) {
	for _, tc := range []struct {
		name, failure string
		strategy      model.AccountSelectionStrategy
		want          []string
	}{
		{"multiple reselections", "503", model.StrategyFailoverRelay, []string{"primary-token", "backup-token", "reserve-token", "healthy-token"}},
		{"transport failover", "transport", model.StrategyFailoverRelay, []string{"primary-token", "backup-token"}},
		{"401 after refresh", "401", model.StrategyFailoverRelay, []string{"primary-token", "primary-refreshed", "backup-token"}},
		{"401 after refresh reset first", "401", model.StrategyResetFirst, []string{"primary-token", "primary-refreshed", "backup-token"}},
		{"relaxed sticky", "relaxed", model.StrategyStickySession, []string{"primary-token", "backup-token"}},
		{"relaxed round robin", "relaxed", model.StrategyRoundRobin, []string{"primary-token", "backup-token"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, tc.strategy)
			accounts := s.accountStore.GetAccounts()
			if tc.failure == "503" {
				for _, id := range []string{"reserve", "healthy"} {
					acc := accounts[1]
					acc.ID, acc.Profile.Email = id, id+"@example.invalid"
					acc.Tokens.AccessToken, acc.Tokens.RefreshToken = id+"-token", id+"-refresh"
					accounts = append(accounts, acc)
				}
				if err := s.accountStore.SaveAccounts(accounts); err != nil {
					t.Fatal(err)
				}
			}
			base, _ := s.accountStore.GetQuotaSnapshot("primary")
			var excluded []string
			for index, acc := range accounts {
				snap := base
				snap.AccountID = acc.ID
				snap.Models = append([]model.ModelQuotaInfo(nil), base.Models...)
				reset := time.Now().Add(time.Duration(index+1) * time.Hour).Unix()
				snap.Models[1].ResetTimeEpochSeconds = &reset
				if tc.failure == "relaxed" && acc.ID == "backup" {
					snap.Models[2].RemainingFraction, snap.Models[2].Percentage = .02, 2
				}
				if err := s.accountStore.SaveQuotaSnapshot(acc.ID, snap); err != nil {
					t.Fatal(err)
				}
				if acc.ID != "primary" {
					excluded = append(excluded, acc.ID)
				}
			}
			if err := s.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.AccountPoolRelayConfig.ExcludedAccountIDs = excluded
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			var refreshed []string
			if tc.failure == "401" {
				s.refreshAccessToken = func(_ context.Context, _ string, acc *model.AccountInfo, _ *network.Registry) (string, int64, error) {
					refreshed = append(refreshed, acc.ID)
					return acc.ID + "-refreshed", time.Now().Add(time.Hour).Unix(), nil
				}
			}
			var attempts []string
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
				attempts = append(attempts, token)
				if len(attempts) == 1 {
					if err := s.configStore.Update(func(cfg *model.AppConfig) error {
						cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
						return nil
					}); err != nil {
						t.Fatal(err)
					}
				}
				status := http.StatusOK
				switch {
				case tc.failure == "transport" && token == "primary-token":
					return nil, errors.New("isolated primary connection failure")
				case tc.failure == "503" && token != "healthy-token":
					status = http.StatusServiceUnavailable
				case (tc.failure == "401" || tc.failure == "relaxed") && strings.HasPrefix(token, "primary-"):
					status = http.StatusUnauthorized
				}
				return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`)), Request: r}, nil
			})}
			response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
			if response.Code != http.StatusOK || !reflect.DeepEqual(attempts, tc.want) {
				t.Fatalf("status=%d attempts=%v; want 200 %v", response.Code, attempts, tc.want)
			}
			if tc.failure == "401" && !reflect.DeepEqual(refreshed, []string{"primary"}) {
				t.Fatalf("401 refreshes=%v; each account may self-heal only once per request", refreshed)
			}
		})
	}
}

func TestOfficialInPlaceRetryAfterTransientFailure(t *testing.T) {
	for _, mode := range []string{"single", "disabled", "pool-exhausted"} {
		for _, failure := range []string{"503", "transport"} {
			t.Run(mode+"/"+failure, func(t *testing.T) {
				s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
				if mode == "single" {
					if err := s.accountStore.SaveAccounts(s.accountStore.GetAccounts()[:1]); err != nil {
						t.Fatal(err)
					}
				} else if mode == "disabled" {
					if err := s.configStore.Update(func(cfg *model.AppConfig) error {
						cfg.AccountPoolRelayConfig.Enabled = false
						return nil
					}); err != nil {
						t.Fatal(err)
					}
				}
				want := []string{"primary-token", "primary-token"}
				failures, servingID := 1, "primary"
				if mode == "pool-exhausted" {
					want = []string{"primary-token", "backup-token", "backup-token"}
					failures, servingID = 2, "backup"
				}
				var attempts []string
				s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
					attempts = append(attempts, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
					if mode == "pool-exhausted" && len(attempts) == 1 {
						if err := s.configStore.Update(func(cfg *model.AppConfig) error {
							cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
							return nil
						}); err != nil {
							t.Fatal(err)
						}
					}
					status := http.StatusOK
					if len(attempts) <= failures {
						if failure == "transport" {
							return nil, errors.New("isolated transient connection failure")
						}
						status = http.StatusServiceUnavailable
					}
					return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`)), Request: r}, nil
				})}
				response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
				if response.Code != http.StatusOK || !reflect.DeepEqual(attempts, want) {
					t.Fatalf("status=%d attempts=%v; want 200 %v", response.Code, attempts, want)
				}
				if state, failures, _ := s.accountPool.GetCircuitBreaker().GetState(servingID, "claude"); state != model.CircuitBreakerClosed || failures != 0 {
					t.Fatalf("recovered account breaker=%s failures=%d", state, failures)
				}
			})
		}
	}
}

func TestOfficialUnauthorizedAfterExhaustedPoolRetry(t *testing.T) {
	for _, outcome := range []string{"recovered", "still-unauthorized", "cooldown"} {
		t.Run(outcome, func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
			refreshes := 0
			s.refreshAccessToken = func(_ context.Context, _ string, acc *model.AccountInfo, _ *network.Registry) (string, int64, error) {
				refreshes++
				if acc.ID != "backup" {
					t.Fatalf("unexpected refresh account: %s", acc.ID)
				}
				if outcome == "cooldown" {
					s.accountPool.MarkCooldown(acc.ID, time.Hour, "claude")
				}
				return "backup-refreshed", time.Now().Add(time.Hour).Unix(), nil
			}
			var attempts []string
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
				attempts = append(attempts, token)
				status := http.StatusServiceUnavailable
				switch len(attempts) {
				case 1:
					if err := s.configStore.Update(func(cfg *model.AppConfig) error {
						cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
						return nil
					}); err != nil {
						t.Fatal(err)
					}
				case 2:
				case 3:
					status = http.StatusUnauthorized
				case 4:
					status = http.StatusOK
					if outcome == "still-unauthorized" {
						status = http.StatusUnauthorized
					}
				default:
					t.Errorf("unexpected extra attempt with token %q", token)
				}
				return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`)), Request: r}, nil
			})}
			response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
			wantStatus := http.StatusOK
			want := []string{"primary-token", "backup-token", "backup-token", "backup-refreshed"}
			if outcome != "recovered" {
				wantStatus = http.StatusUnauthorized
			}
			if outcome == "cooldown" {
				want = want[:3]
			}
			if response.Code != wantStatus || !reflect.DeepEqual(attempts, want) || refreshes != 1 {
				t.Fatalf("status=%d attempts=%v refreshes=%d; want %d %v and one refresh", response.Code, attempts, refreshes, wantStatus, want)
			}
		})
	}
}

type recoveryRoundTripper func(*http.Request) (*http.Response, error)

func (f recoveryRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOfficialPreflightReportsConfiguredThreshold(t *testing.T) {
	for _, threshold := range []int{0, 1, 2, 5} {
		t.Run(fmt.Sprint(threshold), func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyResetFirst)
			if err := s.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.AccountPoolRelayConfig.CandidateMinPercent = threshold
				cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{"primary", "backup"} {
				snap, _ := s.accountStore.GetQuotaSnapshot(id)
				for i := range snap.Models {
					if snap.Models[i].Window == model.QuotaWindowFiveHour {
						snap.Models[i].RemainingFraction = .01
						snap.Models[i].Percentage = 1
					}
				}
				if err := s.accountStore.SaveQuotaSnapshot(id, snap); err != nil {
					t.Fatal(err)
				}
			}
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(*http.Request) (*http.Response, error) {
				t.Error("preflight must not contact upstream")
				return nil, errors.New("unexpected upstream request")
			})}
			response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
			want := threshold
			if want < 1 {
				want = 5
			}
			if response.Code != http.StatusTooManyRequests || !strings.Contains(response.Body.String(), fmt.Sprintf("当前 %d%%", want)) {
				t.Fatalf("status=%d body=%s, want threshold=%d%%", response.Code, response.Body.String(), want)
			}
		})
	}
}

func TestOfficialPreflightPreservesActiveHosts(t *testing.T) {
	for _, blocked := range []bool{true, false} {
		t.Run(fmt.Sprint("backup-host-active=", blocked), func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
			if err := s.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"primary"}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			s.SetActiveHostEmailsProvider(func() []string {
				if blocked {
					return []string{"backup@example.invalid"}
				}
				return nil
			})
			var attempts []string
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, `{"candidates":[]}`)
			}))
			t.Cleanup(upstream.Close)
			t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)
			transport := upstream.Client().Transport
			s.httpClient = &http.Client{Timeout: 3 * time.Second, Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				attempts = append(attempts, r.Header.Get("Authorization"))
				return transport.RoundTrip(r)
			})}
			response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
			if blocked {
				if response.Code != http.StatusTooManyRequests || len(attempts) != 0 {
					t.Fatalf("preflight status=%d attempts=%v; must not drop ActiveHostIDs", response.Code, attempts)
				}
			} else if response.Code != http.StatusOK || !reflect.DeepEqual(attempts, []string{"Bearer backup-token"}) {
				t.Fatalf("legal backup status=%d attempts=%v", response.Code, attempts)
			}
		})
	}
}

type recoveryContextSelector struct {
	pool.AccountSelector
	contexts  []context.Context
	decisions []model.AccountDecisionContext
}

func (s *recoveryContextSelector) SelectAccount(ctx context.Context, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, dCtx model.AccountDecisionContext) (*model.AccountSelectionDecision, error) {
	s.contexts = append(s.contexts, ctx)
	s.decisions = append(s.decisions, dCtx)
	return s.AccountSelector.SelectAccount(ctx, accounts, quotas, dCtx)
}

func (s *recoveryContextSelector) SelectNextAfterFailure(ctx context.Context, failed string, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, dCtx model.AccountDecisionContext) (*model.AccountSelectionDecision, error) {
	s.contexts = append(s.contexts, ctx)
	s.decisions = append(s.decisions, dCtx)
	return s.AccountSelector.SelectNextAfterFailure(ctx, failed, accounts, quotas, dCtx)
}

func TestOfficialUnauthorizedRetryPreservesContext(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
	selector := &recoveryContextSelector{AccountSelector: pool.NewSWRRAccountSelector(pool.NewAccountTelemetryTracker(), pool.NewStickySessionAccountSelector())}
	s.accountPool = pool.NewAccountPool(s.accountStore, pool.WithConfigStore(s.configStore), pool.WithSelector(selector))
	s.parentSessionResolver = func(string) string { return "fixture-parent" }
	s.SetActiveHostEmailsProvider(func() []string { return []string{"primary@example.invalid"} })
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer primary-token" {
			if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil; return nil }); err != nil {
				t.Error(err)
			}
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{}`)
	}))
	t.Cleanup(upstream.Close)
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)
	s.httpClient = upstream.Client()
	s.httpClient.Timeout = 3 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(`{"model":"claude-sonnet-4","requestId":"checkpoint/fixture"}`)).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer primary-token")
	req.Header.Set("X-Antigravity-Client", "Zed")
	req.Header.Set("X-Session-Id", t.Name())
	req.Header.Set("X-Is-Subagent", "true")
	response := httptest.NewRecorder()
	s.handleOfficialRequest(response, req)
	if response.Code != http.StatusOK || len(selector.decisions) != 2 {
		t.Fatalf("status=%d decisions=%+v", response.Code, selector.decisions)
	}
	initial, retry := selector.decisions[0], selector.decisions[1]
	if !initial.IsAuxiliaryTask || !initial.IsSubagent || initial.HostAccountID != "primary" || initial.ParentSessionID != "fixture-parent" || len(initial.ActiveHostIDs) != 1 {
		t.Fatalf("incomplete fixture context: %+v", initial)
	}
	if len(initial.FailedAccountIDs) != 0 || len(retry.FailedAccountIDs) == 0 {
		t.Fatalf("failed account history: initial=%v retry=%v", initial.FailedAccountIDs, retry.FailedAccountIDs)
	}
	for _, id := range retry.FailedAccountIDs {
		if id != "primary" {
			t.Fatalf("unexpected failed account: %s", id)
		}
	}
	retry.FailedAccountIDs = nil
	if !reflect.DeepEqual(initial, retry) || selector.contexts[0] != ctx || selector.contexts[1] != ctx {
		t.Fatalf("retry lost request context or decision fields: initial=%+v retry=%+v", initial, retry)
	}
}

func TestOfficialUnauthorizedDirectAndControlPlane(t *testing.T) {
	for _, mode := range []string{"disabled", "single", "control-token-fallback", "control-alternate-refresh"} {
		for _, refreshOK := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/refresh=%t", mode, refreshOK), func(t *testing.T) {
				s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
				if mode == "disabled" {
					if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.Enabled = false; return nil }); err != nil {
						t.Fatal(err)
					}
				} else if mode == "single" {
					if err := s.accountStore.SaveAccounts(s.accountStore.GetAccounts()[:1]); err != nil {
						t.Fatal(err)
					}
				}
				var attempts []string
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					auth := r.Header.Get("Authorization")
					if auth == "Bearer host-token" || auth == "Bearer primary-token" && mode != "control-token-fallback" {
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					_, _ = io.WriteString(w, `{}`)
				}))
				t.Cleanup(upstream.Close)
				t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)
				transport := upstream.Client().Transport
				s.httpClient = &http.Client{Timeout: 3 * time.Second, Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
					attempts = append(attempts, r.Header.Get("Authorization"))
					return transport.RoundTrip(r)
				})}
				var refreshed []string
				s.refreshAccessToken = func(ctx context.Context, _ string, account *model.AccountInfo, _ *network.Registry) (string, int64, error) {
					if _, ok := ctx.Deadline(); !ok {
						t.Error("refresh lost request deadline")
					}
					refreshed = append(refreshed, account.ID)
					if refreshOK || account.ID == "backup" {
						return account.ID + "-refreshed", time.Now().Add(time.Hour).Unix(), nil
					}
					return "", 0, errors.New("fixture refresh failed")
				}
				path, incoming := "/v1internal:generateContent", "primary-token"
				if strings.HasPrefix(mode, "control-") {
					path, incoming = "/v1internal:loadCodeAssist", "host-token"
				}
				response := runOfficialRecoveryRequest(t, s, path, incoming)
				wantStatus := http.StatusOK
				wantAttempts := []string{"Bearer primary-token"}
				wantRefreshed := []string{"primary"}
				switch mode {
				case "control-token-fallback":
					wantAttempts = []string{"Bearer host-token", "Bearer primary-token"}
					wantRefreshed = nil
				case "control-alternate-refresh":
					wantAttempts = []string{"Bearer host-token", "Bearer primary-token"}
					if refreshOK {
						wantAttempts = append(wantAttempts, "Bearer primary-refreshed")
					} else {
						wantAttempts = append(wantAttempts, "Bearer backup-refreshed")
						wantRefreshed = append(wantRefreshed, "backup")
					}
				default:
					if refreshOK {
						wantAttempts = append(wantAttempts, "Bearer primary-refreshed")
					} else {
						wantStatus = http.StatusUnauthorized
					}
				}
				if response.Code != wantStatus || !reflect.DeepEqual(attempts, wantAttempts) || !reflect.DeepEqual(refreshed, wantRefreshed) {
					t.Fatalf("status=%d attempts=%v refreshed=%v; want %d %v %v", response.Code, attempts, refreshed, wantStatus, wantAttempts, wantRefreshed)
				}
			})
		}
	}
}

func TestControlPlaneForbiddenTokenFallback(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	var attempts []string
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		attempts = append(attempts, r.Header.Get("Authorization"))
		status := http.StatusOK
		if len(attempts) == 1 {
			status = http.StatusForbidden
		}
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{}`)), Request: r}, nil
	})}
	response := runOfficialRecoveryRequest(t, s, "/v1internal:loadCodeAssist", "host-token")
	if response.Code != 200 || !reflect.DeepEqual(attempts, []string{"Bearer host-token", "Bearer primary-token"}) {
		t.Fatalf("status=%d attempts=%v", response.Code, attempts)
	}
	if len(s.accountPool.GetActiveRelayAssignments()) != 0 {
		t.Fatal("control-plane auth fallback created a generation assignment")
	}
	if latency, rate := s.accountPool.GetTelemetry().GetEWMA("primary"); latency != pool.DefaultBaselineLatencyMs || rate != 1 {
		t.Fatalf("control-plane auth fallback recorded generation feedback: latency=%g rate=%g", latency, rate)
	}
}

func TestOfficialSelectedAccountCredentials(t *testing.T) {
	for _, retry := range []bool{false, true} {
		for _, mode := range []string{"empty", "placeholder", "refresh-success", "cancel-refresh"} {
			t.Run(fmt.Sprintf("retry=%t/%s", retry, mode), func(t *testing.T) {
				s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
				accounts := s.accountStore.GetAccounts()
				accounts[1].Tokens.AccessToken = ""
				if mode == "placeholder" {
					accounts[1].Tokens.AccessToken = "host:fixture"
				}
				if err := s.accountStore.SaveAccounts(accounts); err != nil {
					t.Fatal(err)
				}
				if !retry {
					if err := s.configStore.Update(func(cfg *model.AppConfig) error {
						cfg.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"primary"}
						return nil
					}); err != nil {
						t.Fatal(err)
					}
				}
				breaker := s.accountPool.GetCircuitBreaker()
				probe := !retry && mode == "placeholder"
				if probe {
					for range pool.FailuresToTrip {
						breaker.RecordFailure("backup", "claude", 503)
					}
					_, _, retryAt := breaker.GetState("backup", "claude")
					if wait := time.Until(retryAt); wait > 0 {
						time.Sleep(wait + time.Millisecond)
					}
				}
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				refreshes := 0
				s.refreshAccessToken = func(gotCtx context.Context, _ string, account *model.AccountInfo, _ *network.Registry) (string, int64, error) {
					refreshes++
					if gotCtx != ctx || account.ID != "backup" {
						t.Fatal("refresh lost selected account or request context")
					}
					switch mode {
					case "cancel-refresh":
						cancel()
						return "backup-refreshed", time.Now().Add(time.Hour).Unix(), nil
					case "refresh-success":
						return "backup-refreshed", time.Now().Add(time.Hour).Unix(), nil
					default:
						return "", 0, errors.New("fixture refresh failed")
					}
				}
				var attempts []string
				s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
					authorization := r.Header.Get("Authorization")
					attempts = append(attempts, authorization)
					status := http.StatusOK
					if retry && len(attempts) == 1 {
						if authorization != "Bearer primary-token" {
							t.Fatalf("first Authorization=%q", authorization)
						}
						if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil; return nil }); err != nil {
							t.Fatal(err)
						}
						status = http.StatusServiceUnavailable
					} else if authorization != "Bearer backup-refreshed" || mode != "refresh-success" {
						t.Errorf("selected backup borrowed incoming credentials: Authorization=%q mode=%s", authorization, mode)
					}
					return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{}`)), Request: r}, nil
				})}
				req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(`{"model":"claude-sonnet-4"}`)).WithContext(ctx)
				req.Header.Set("Authorization", "Bearer primary-token")
				response := httptest.NewRecorder()
				s.handleOfficialRequest(response, req)
				wantStatus, wantAttempts := http.StatusBadGateway, 0
				if retry {
					wantAttempts++
				}
				if mode == "refresh-success" {
					wantStatus = http.StatusOK
					wantAttempts++
				} else if mode == "cancel-refresh" {
					wantStatus = 499
				}
				if response.Code != wantStatus || len(attempts) != wantAttempts || refreshes != 1 {
					t.Fatalf("status=%d attempts=%v refreshes=%d; want %d attempts=%d refreshes=1", response.Code, attempts, refreshes, wantStatus, wantAttempts)
				}
				if mode != "refresh-success" && mode != "cancel-refresh" && !strings.Contains(response.Body.String(), "凭据") {
					t.Fatalf("missing explicit credential error: %s", response.Body.String())
				}
				if mode != "refresh-success" {
					if latency, rate := s.accountPool.GetTelemetry().GetEWMA("backup"); latency != pool.DefaultBaselineLatencyMs || rate != 1 {
						t.Fatalf("local credential failure fabricated backup feedback: latency=%g rate=%g", latency, rate)
					}
				}
				if probe {
					if state, _, _ := breaker.GetState("backup", "claude"); state != model.CircuitBreakerHalfOpen {
						t.Fatalf("credential failure changed breaker state: %s", state)
					}
					token, ok := breaker.AcquireLease("backup", "claude")
					if !ok {
						t.Fatal("credential failure leaked generation probe")
					}
					breaker.ReleaseLease(token.AccountID, token.SchedulingGroup, token.Generation)
				}
				wantRate := 1.0
				if retry {
					wantRate = .95
				}
				if _, rate := s.accountPool.GetTelemetry().GetEWMA("primary"); math.Abs(rate-wantRate) > 1e-9 {
					t.Fatalf("primary attribution changed: rate=%g want=%g", rate, wantRate)
				}
			})
		}
	}
}

func TestActivityPersistsCompressionAndFirstText(t *testing.T) {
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

	stream := "data: " + `{"candidates":[{"content":{"parts":[{"text":"Session title"}]}}]}` + "\n\n" +
		"data: " + `{"candidates":[{"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":5}}` + "\n\n" +
		"data: [DONE]\n\n"
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": {"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader(stream)),
		}, nil
	})}

	// checkpoint/... + 标题生成指令 → title_generation（CMP ContextCompressionDetector 同款判定）。
	body := `{"model":"claude-sonnet-4","requestId":"checkpoint/11111111-1111-1111-1111-111111111111","systemInstruction":{"parts":[{"text":"You are a conversation title generator."}]},"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`
	req := httptest.NewRequest(http.MethodPost, "/v1internal:streamGenerateContent?alt=sse", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer primary-token")
	req.Header.Set("X-Antigravity-Client", "Zed")
	req.Header.Set("Accept", "text/event-stream")
	s.handleOfficialRequest(httptest.NewRecorder(), req)

	deadline := time.Now().Add(3 * time.Second)
	for {
		page, err := activity.QueryLogs(1, 20, "", "", 0)
		if err != nil {
			t.Fatal(err)
		}
		for i := range page.Items {
			entry := &page.Items[i]
			if entry.StatusCode != 200 {
				continue
			}
			if entry.CompressionState == nil || *entry.CompressionState != "title_generation" {
				t.Fatalf("compression_state=%v, want title_generation", entry.CompressionState)
			}
			if entry.FirstTextMs == nil || *entry.FirstTextMs <= 0 {
				t.Fatalf("first_text_ms=%v, want >0", entry.FirstTextMs)
			}
			if entry.FirstTokenMs == nil || *entry.FirstTokenMs <= 0 {
				t.Fatalf("first_token_ms=%v, want >0", entry.FirstTokenMs)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("no completed activity")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestStreamObserverFirstText(t *testing.T) {
	frame := func(payload string) string { return "data: " + payload + "\n\n" }

	for _, tc := range []struct {
		name      string
		stream    string
		wantText  bool
		wantToken bool
	}{
		{
			name:      "openai reasoning is not text",
			stream:    frame(`{"choices":[{"delta":{"reasoning_content":"think"}}]}`),
			wantToken: true,
		},
		{
			name:      "openai content is text",
			stream:    frame(`{"choices":[{"delta":{"reasoning_content":"think"}}]}`) + frame(`{"choices":[{"delta":{"content":"hello"}}]}`),
			wantText:  true,
			wantToken: true,
		},
		{
			name:      "tool arguments are not text",
			stream:    frame(`{"choices":[{"delta":{"tool_calls":[{"id":"c1","function":{"name":"run_command","arguments":"{}"}}]}}]}`),
			wantToken: true,
		},
		{
			name:      "anthropic thinking is not text",
			stream:    frame(`{"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":"hmm"}}`),
			wantToken: true,
		},
		{
			name:      "anthropic text is text",
			stream:    frame(`{"type":"content_block_delta","delta":{"type":"text_delta","text":"hello"}}`),
			wantText:  true,
			wantToken: true,
		},
		{
			name:      "gemini thought part is not text",
			stream:    frame(`{"candidates":[{"content":{"parts":[{"text":"hmm","thought":true}]}}]}`),
			wantToken: true,
		},
		{
			name:      "gemini text part is text",
			stream:    frame(`{"candidates":[{"content":{"parts":[{"text":"hello"}]}}]}`),
			wantText:  true,
			wantToken: true,
		},
		{
			name:      "responses output text delta is text",
			stream:    frame(`{"type":"response.output_text.delta","delta":"hello"}`),
			wantText:  true,
			wantToken: true,
		},
		{
			name:      "responses reasoning delta is not text",
			stream:    frame(`{"type":"response.reasoning_text.delta","delta":"hmm"}`),
			wantToken: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obs := NewStreamObserver(nil)
			if err := obs.FeedBytes([]byte(tc.stream)); err != nil {
				t.Fatal(err)
			}
			metrics := obs.Finalize(100, http.StatusOK)
			if got := metrics.FirstTextMs > 0; got != tc.wantText {
				t.Fatalf("first_text_ms=%d, want text=%v", metrics.FirstTextMs, tc.wantText)
			}
			if got := metrics.FirstTokenMs > 0; got != tc.wantToken {
				t.Fatalf("first_token_ms=%d, want token=%v", metrics.FirstTokenMs, tc.wantToken)
			}
			if tc.wantText && metrics.FirstTextMs < metrics.FirstTokenMs {
				t.Fatalf("first_text_ms=%d before first_token_ms=%d", metrics.FirstTextMs, metrics.FirstTokenMs)
			}
		})
	}
}

func TestStreamObserverTTFTDetection(t *testing.T) {
	t.Run("Gemini ToolCall detects TTFT", func(t *testing.T) {
		reqStart := time.Now().Add(-500 * time.Millisecond) // 500ms 前发起请求
		obs := NewStreamObserverWithStartTime(reqStart, nil)
		toolCallChunk := `data: {"response":{"candidates":[{"content":{"parts":[{"functionCall":{"name":"edit_file","args":{"Path":"test.go"}}}]}}]}}` + "\n\n"
		if err := obs.FeedBytes([]byte(toolCallChunk)); err != nil {
			t.Fatal(err)
		}
		metrics := obs.Finalize(600, http.StatusOK)
		if metrics.FirstTokenMs < 450 {
			t.Fatalf("expected FirstTokenMs >= 450ms, got %dms", metrics.FirstTokenMs)
		}
	})

	t.Run("Anthropic content_block_delta detects TTFT", func(t *testing.T) {
		reqStart := time.Now().Add(-300 * time.Millisecond)
		obs := NewStreamObserverWithStartTime(reqStart, nil)
		anthropicChunk := `data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"hello world"}}` + "\n\n"
		if err := obs.FeedBytes([]byte(anthropicChunk)); err != nil {
			t.Fatal(err)
		}
		metrics := obs.Finalize(400, http.StatusOK)
		if metrics.FirstTokenMs < 250 {
			t.Fatalf("expected FirstTokenMs >= 250ms, got %dms", metrics.FirstTokenMs)
		}
	})

	t.Run("Fast buffered first chunk is bounded to at least 1ms", func(t *testing.T) {
		// 即便没有传 startTime，首块也至少被保底为 1ms，绝不产出 0ms
		obs := NewStreamObserver(nil)
		chunk := `data: {"choices":[{"delta":{"content":"hi"}}]}` + "\n\n"
		_ = obs.FeedBytes([]byte(chunk))
		metrics := obs.Finalize(50, http.StatusOK)
		if metrics.FirstTokenMs <= 0 {
			t.Fatalf("expected FirstTokenMs >= 1ms, got %dms", metrics.FirstTokenMs)
		}
	})
}

func TestStreamObserverGenerationTPSWithReasoningAndCalibration(t *testing.T) {
	t.Run("2-chunk thinking plus tool call preserves reasoning tokens and avoids false single_chunk or buffered_burst", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			reqStart := time.Now()
			obs := NewStreamObserverWithStartTime(reqStart, nil)
			time.Sleep(1000 * time.Millisecond)

			thoughtChunk1 := strings.Repeat("initial step ", 18) // ~78 est tokens > candidatesTokenCount(64), triggering bug without fix
			chunk1 := fmt.Sprintf(`data: {"response":{"candidates":[{"content":{"parts":[{"text":%q,"thought":true}]}}]}}`+"\n\n", thoughtChunk1)
			if err := obs.FeedBytes([]byte(chunk1)); err != nil {
				t.Fatal(err)
			}

			time.Sleep(2500 * time.Millisecond)
			thoughtChunk2 := strings.Repeat("detailed reasoning body ", 55) // ~440 est tokens in second chunk
			chunk2 := fmt.Sprintf(`data: {"response":{"candidates":[{"content":{"parts":[{"text":%q,"thought":true},{"functionCall":{"name":"read_file","args":{"Path":"a.go"}}}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":500,"candidatesTokenCount":64,"thoughtsTokenCount":500,"totalTokenCount":1064}}}`+"\n\n", thoughtChunk2)
			if err := obs.FeedBytes([]byte(chunk2)); err != nil {
				t.Fatal(err)
			}

			metrics := obs.Finalize(3600, http.StatusOK)
			if metrics.SpeedMetricsVersion != SpeedMetricsVersionGeneration {
				t.Fatalf("SpeedMetricsVersion = %d, want %d", metrics.SpeedMetricsVersion, SpeedMetricsVersionGeneration)
			}
			if metrics.SpeedUnmeasurableReason != nil {
				t.Fatalf("SpeedUnmeasurableReason = %q, want nil", *metrics.SpeedUnmeasurableReason)
			}
			if metrics.PerformanceOutputTokens != 564 {
				t.Fatalf("PerformanceOutputTokens = %d, want 564", metrics.PerformanceOutputTokens)
			}
			if metrics.TokensPerSecond == nil || *metrics.TokensPerSecond <= 150 {
				var got float64
				if metrics.TokensPerSecond != nil {
					got = *metrics.TokensPerSecond
				}
				t.Fatalf("TokensPerSecond = %.2f, expected > 150 including reasoning tokens", got)
			}
		})
	})

	t.Run("UTF-8 first chunk overestimation calibrates cleanly when multiple chunks span >= 150ms", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			reqStart := time.Now()
			obs := NewStreamObserverWithStartTime(reqStart, nil)
			time.Sleep(200 * time.Millisecond)

			// 60 个汉字占 180 字节 -> 本地 bytes/3 粗估 60 tokens，高于上游真实总数 50 tokens
			cjkChunk := fmt.Sprintf(`data: {"response":{"candidates":[{"content":{"parts":[{"text":%q}]}}]}}`+"\n\n", strings.Repeat("测", 60))
			if err := obs.FeedBytes([]byte(cjkChunk)); err != nil {
				t.Fatal(err)
			}

			time.Sleep(500 * time.Millisecond)
			tailChunk := `data: {"response":{"candidates":[{"content":{"parts":[{"text":"tail answer words here"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":50,"totalTokenCount":150}}}` + "\n\n"
			if err := obs.FeedBytes([]byte(tailChunk)); err != nil {
				t.Fatal(err)
			}

			metrics := obs.Finalize(800, http.StatusOK)
			if metrics.SpeedUnmeasurableReason != nil {
				t.Fatalf("SpeedUnmeasurableReason = %q, want nil", *metrics.SpeedUnmeasurableReason)
			}
			if metrics.TokensPerSecond == nil || *metrics.TokensPerSecond <= 0 {
				t.Fatalf("TokensPerSecond = %v, expected > 0", metrics.TokensPerSecond)
			}
		})
	})

	t.Run("Single chunk remains single_chunk", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			reqStart := time.Now()
			obs := NewStreamObserverWithStartTime(reqStart, nil)
			time.Sleep(300 * time.Millisecond)
			onlyChunk := `data: {"response":{"candidates":[{"content":{"parts":[{"functionCall":{"name":"run_command","args":{"CommandLine":"ls"}}}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":40,"thoughtsTokenCount":120,"totalTokenCount":260}}}` + "\n\n"
			if err := obs.FeedBytes([]byte(onlyChunk)); err != nil {
				t.Fatal(err)
			}
			metrics := obs.Finalize(400, http.StatusOK)
			if metrics.SpeedUnmeasurableReason == nil || *metrics.SpeedUnmeasurableReason != ReasonSingleChunk {
				t.Fatalf("SpeedUnmeasurableReason = %v, want %q", metrics.SpeedUnmeasurableReason, ReasonSingleChunk)
			}
			if metrics.TokensPerSecond != nil {
				t.Fatalf("TokensPerSecond = %v, want nil", metrics.TokensPerSecond)
			}
		})
	})
}

func TestProxyPricingCatalogAndSessionResolver(t *testing.T) {
	t.Cleanup(func() { SetDefaultParentSessionResolver(nil) })

	catalog := store.NewPricingCatalogFromJSON([]byte(`{"custom-model":{"input":5}}`))
	srv := NewServer(nil, nil, nil, nil, catalog, nil)
	if srv.GetPricingCatalog() != catalog {
		t.Fatalf("NewServer did not preserve pricingCatalog: got %v, want %v", srv.GetPricingCatalog(), catalog)
	}

	// 1. 默认解析支持 parent::child 格式
	if got := srv.resolveParentSessionID("parent-123::child-456"); got != "parent-123" {
		t.Fatalf("resolveParentSessionID default failed: got %q, want 'parent-123'", got)
	}
	if got := srv.resolveParentSessionID("simple-session"); got != "" {
		t.Fatalf("resolveParentSessionID default should return empty for non-subagent, got %q", got)
	}

	// 2. 自定义解析器注入
	srv.SetParentSessionResolver(func(sessionID string) string {
		if sessionID == "sub-001" {
			return "main-001"
		}
		return ""
	})
	if got := srv.resolveParentSessionID("sub-001"); got != "main-001" {
		t.Fatalf("resolveParentSessionID injected failed: got %q, want 'main-001'", got)
	}
	if got := resolveGlobalParentSession("sub-001"); got != "main-001" {
		t.Fatalf("resolveGlobalParentSession failed: got %q, want 'main-001'", got)
	}

	// 3. 自定义解析器未命中的 parent::child 格式，必须能够正确降级回退到默认解析
	if got := srv.resolveParentSessionID("parent-123::child-456"); got != "parent-123" {
		t.Fatalf("resolveParentSessionID fallback failed when injected: got %q, want 'parent-123'", got)
	}
	if got := resolveGlobalParentSession("parent-123::child-456"); got != "parent-123" {
		t.Fatalf("resolveGlobalParentSession fallback failed when injected: got %q, want 'parent-123'", got)
	}

	// 4. 重置为 nil 时正确恢复默认解析器
	srv.SetParentSessionResolver(nil)
	if got := srv.resolveParentSessionID("sub-001"); got != "" {
		t.Fatalf("resolveParentSessionID after reset should be empty, got %q", got)
	}
	if got := resolveGlobalParentSession("sub-001"); got != "" {
		t.Fatalf("resolveGlobalParentSession after reset should be empty, got %q", got)
	}
	if got := srv.resolveParentSessionID("parent-123::child-456"); got != "parent-123" {
		t.Fatalf("resolveParentSessionID default after reset failed: got %q, want 'parent-123'", got)
	}
}

func TestOfficialReactive413StripsHistoricalUserInlineMediaOnly(t *testing.T) {
	largeB64Old := strings.Repeat("A", 8192)
	largeB64Model := strings.Repeat("M", 8192)
	largeB64Latest := strings.Repeat("Z", 8192)

	var attempts atomic.Int32
	var secondAttemptBody string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		raw, _ := io.ReadAll(r.Body)
		bodyStr := string(raw)
		if n == 1 {
			if !strings.Contains(bodyStr, largeB64Old) {
				t.Errorf("first attempt unexpectedly modified body before 413")
			}
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			_, _ = io.WriteString(w, `{"error":{"code":413,"message":"Request Entity Too Large"}}`)
			return
		}
		secondAttemptBody = bodyStr
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"response":{"candidates":[{"content":{"role":"model","parts":[{"text":"recovered"}]}}]}}`)
	}))
	defer upstream.Close()
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)

	srv := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	srv.httpClient = upstream.Client()

	reqBody := fmt.Sprintf(`{
		"model":"claude-sonnet-4",
		"request":{
			"contents":[
				{"role":"user","parts":[{"text":"step 1"},{"inlineData":{"mimeType":"image/png","data":%q}}]},
				{"role":"model","parts":[{"text":"thinking","thought":true,"thoughtSignature":"sig-keep-123"},{"inlineData":{"mimeType":"image/png","data":%q}}]},
				{"role":"user","parts":[{"text":"latest turn"},{"inlineData":{"mimeType":"image/png","data":%q}}]}
			]
		}
	}`, largeB64Old, largeB64Model, largeB64Latest)

	req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(reqBody))
	req.Header.Set("Authorization", "Bearer primary-token")
	recorder := httptest.NewRecorder()
	srv.handleOfficialRequest(recorder, req)

	respBytes := recorder.Body.String()
	if recorder.Code != http.StatusOK || !strings.Contains(respBytes, "recovered") {
		t.Fatalf("status=%d body=%s", recorder.Code, respBytes)
	}
	if got := attempts.Load(); got != 2 {
		t.Fatalf("attempts = %d, want 2", got)
	}
	// 1. 早期 user 轮次的大体积 inlineData 已被剥离并替换为文本说明
	if strings.Contains(secondAttemptBody, largeB64Old) {
		t.Fatalf("historical user inlineData was not stripped on 413 retry")
	}
	if !strings.Contains(secondAttemptBody, "Historical inline media (image/png) omitted") {
		t.Fatalf("omission placeholder missing in retry body: %s", secondAttemptBody)
	}
	// 2. model 轮次的 thoughtSignature 与 inlineData 严禁被改动
	if !strings.Contains(secondAttemptBody, "sig-keep-123") || !strings.Contains(secondAttemptBody, largeB64Model) {
		t.Fatalf("model turn was altered during 413 strip")
	}
	// 3. 最新 user 轮次的 inlineData 保持完好
	if !strings.Contains(secondAttemptBody, largeB64Latest) {
		t.Fatalf("latest user turn inlineData was unexpectedly stripped")
	}
}

func TestOfficial429TriggersQuotaRefreshAndPreflightWaitsForTransientThaw(t *testing.T) {
	srv := newOfficialRecoverySandbox(t, model.StrategyResetFirst)
	if err := srv.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// 将 backup 设为 0% 耗尽，仅 primary 拥有 62% 健康配额
	snapBackup, _ := srv.accountStore.GetQuotaSnapshot("backup")
	for gi := range snapBackup.Groups {
		for bi := range snapBackup.Groups[gi].Buckets {
			snapBackup.Groups[gi].Buckets[bi].RemainingFraction = 0
			snapBackup.Groups[gi].Buckets[bi].Percentage = 0
			snapBackup.Groups[gi].Buckets[bi].IsExhausted = true
		}
	}
	for mi := range snapBackup.Models {
		snapBackup.Models[mi].RemainingFraction = 0
		snapBackup.Models[mi].Percentage = 0
		snapBackup.Models[mi].IsExhausted = true
	}
	if err := srv.accountStore.SaveQuotaSnapshot("backup", snapBackup); err != nil {
		t.Fatal(err)
	}

	var refreshedAccount atomic.Value
	srv.SetQuotaRefreshTrigger(func(accountID string, _ time.Time) {
		refreshedAccount.Store(accountID)
	})

	// 1. 首次请求收到上游 429 时，自动触发对应账号的配额刷新回调
	srv.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusTooManyRequests,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"error":{"code":429,"message":"Resource has been exhausted (e.g. check quota)."}}`)),
			Request:    r,
		}, nil
	})}
	resp1 := runOfficialRecoveryRequest(t, srv, "/v1internal:generateContent", "primary-token")
	if resp1.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d, want 429", resp1.Code)
	}
	if got, _ := refreshedAccount.Load().(string); got != "primary" {
		t.Fatalf("429 quota refresh triggered for %q, want primary", got)
	}

	// 2. 当有额度的 primary 仅处于短暂瞬时冷却（300ms）时，新请求预检应等待解冻后正常执行成功，而不是直接抛 429
	srv.accountPool.MarkCooldown("primary", 300*time.Millisecond, "claude")
	srv.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"candidates":[]}`)),
			Request:    r,
		}, nil
	})}
	resp2 := runOfficialRecoveryRequest(t, srv, "/v1internal:generateContent", "primary-token")
	if resp2.Code != http.StatusOK {
		t.Fatalf("expected request to succeed after short transient cooldown thaw, got status=%d body=%s", resp2.Code, resp2.Body.String())
	}
}

func TestOfficialPipeline_FailoverSwitchCap(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	paths := store.NewAppDataPaths(root)
	config, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := config.Update(func(c *model.AppConfig) error {
		c.AccountPoolRelayConfig.Enabled = true
		c.AccountPoolRelayConfig.Strategy = model.StrategyFailoverRelay
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{"acc-1", "acc-2", "acc-3", "acc-4", "acc-5", "acc-6"}
	var list []model.AccountInfo
	for i, id := range ids {
		list = append(list, model.AccountInfo{
			ID: id, IsActive: i == 0, Status: model.AccountStatusActive,
			AddedAt: int64(i + 1),
			Profile: model.AccountProfile{Email: id + "@example.invalid"},
			Tokens:  model.OAuthTokens{AccessToken: id + "-token", RefreshToken: id + "-refresh", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()},
		})
	}
	if err := accounts.SaveAccounts(list); err != nil {
		t.Fatal(err)
	}
	for i, id := range ids {
		resetAt := time.Now().Add(time.Duration(i+1) * time.Hour).Unix()
		if err := accounts.SaveQuotaSnapshot(id, model.AccountQuotaSnapshot{
			AccountID: id, FetchedAt: time.Now().UnixMilli(),
			Groups: []model.QuotaGroup{{ID: "claude", Family: "claude", Buckets: []model.ModelQuotaInfo{
				{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.8},
				{ID: "claude-w", Window: model.QuotaWindowWeekly, RemainingFraction: 0.8, ResetTimeEpochSeconds: &resetAt},
			}}},
			Models: []model.ModelQuotaInfo{{ID: "claude-sonnet-4", RemainingFraction: 0.8}},
		}); err != nil {
			t.Fatal(err)
		}
	}

	accountPool := pool.NewAccountPool(accounts, pool.WithConfigStore(config), pool.WithStrategy(model.StrategyFailoverRelay))
	srv := NewServer(config, accounts, nil, accountPool, nil, nil)

	var seenTokens []string
	srv.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		seenTokens = append(seenTokens, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		return &http.Response{
			StatusCode: http.StatusTooManyRequests,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"error":{"code":429,"details":[{"reason":"QUOTA_EXHAUSTED"}]}}`)),
			Request:    r,
		}, nil
	})}

	resp := runOfficialRecoveryRequest(t, srv, "/v1internal:generateContent", "acc-1-token")
	if resp.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d, want 429", resp.Code)
	}
	// 初始账号 + 最多 maxOfficialFailoverSwitches (3) 次跨号切换 = 4 个不同账号
	if len(seenTokens) != maxOfficialFailoverSwitches+1 {
		t.Fatalf("failover attempted %d accounts (%v), want %d", len(seenTokens), seenTokens, maxOfficialFailoverSwitches+1)
	}
}

func TestOfficialPipeline_HighContextRateLimitedMicroWaitPreservesCache(t *testing.T) {
	srv := newOfficialRecoverySandbox(t, model.StrategyStickySession)
	var seenTokens []string
	srv.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		seenTokens = append(seenTokens, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if len(seenTokens) == 1 {
			h := make(http.Header)
			h.Set("Retry-After", "1")
			return &http.Response{
				StatusCode: http.StatusTooManyRequests,
				Header:     h,
				Body:       io.NopCloser(strings.NewReader(`{"error":{"code":429,"message":"Rate limit exceeded, retry in 50ms","details":[{"reason":"RATE_LIMIT_EXCEEDED","retryDelay":"0.05s"}]}}`)),
				Request:    r,
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"candidates":[]}`)),
			Request:    r,
		}, nil
	})}

	largePrompt := strings.Repeat("context ", 5000) // > 32768 chars
	body := fmt.Sprintf(`{"model":"claude-sonnet-4","session_id":"sticky-cache-sess","contents":[{"role":"user","parts":[{"text":%q}]}]}`, largePrompt)
	req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer primary-token")
	rec := httptest.NewRecorder()
	srv.handleOfficialRequest(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want 200", rec.Code, rec.Body.String())
	}
	if len(seenTokens) != 2 || seenTokens[0] != "primary-token" || seenTokens[1] != "primary-token" {
		t.Fatalf("expected micro-wait retry on same primary account to preserve prompt cache, got tokens=%v", seenTokens)
	}
}
