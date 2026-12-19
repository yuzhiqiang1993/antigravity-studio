package proxy

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestUsageActivityForwarding(t *testing.T) {
	anthropicStream := "data: " + `{"type":"message_start","message":{"id":"msg-upstream","model":"priced-model","usage":{"input_tokens":70,"output_tokens":0,"cache_read_input_tokens":30,"cache_creation_input_tokens":5}}}` + "\n\n" +
		"data: " + `{"type":"message_delta","usage":{"output_tokens":20}}` + "\n\n" +
		"data: " + `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":40}}` + "\n\n" +
		"data: " + `{"type":"message_stop"}` + "\n\n"
	chat := `{"id":"chat-upstream","model":"priced-model","choices":[{"message":{"content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":100,"completion_tokens":40,"prompt_tokens_details":{"cached_tokens":30},"completion_tokens_details":{"reasoning_tokens":10},"total_tokens":140}}`
	for _, tc := range []usageForwardCase{
		{"byok chat passthrough", model.ProtocolOpenAIChatCompletions, "/v1/chat/completions", chat, false, false, false, 30, 0, 10, "priced-model", false},
		{"byok chat converted", model.ProtocolOpenAIChatCompletions, "/v1beta/models/custom:generateContent", chat, false, false, false, 30, 0, 10, "priced-model", false},
		{"byok vendor price", model.ProtocolOpenAIChatCompletions, "/v1/chat/completions", chat, false, false, false, 30, 0, 10, "vendor/priced-model", false},
		{"byok unknown vendor stays unpriced", model.ProtocolOpenAIChatCompletions, "/v1/chat/completions", chat, false, false, false, 30, 0, 10, "unknown-vendor/priced-model", false},
		{"byok stream converted", model.ProtocolOpenAIChatCompletions, "/v1beta/models/custom:streamGenerateContent", "data: " + `{"id":"chat-upstream","model":"priced-model","choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"ping","arguments":"{}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":100,"completion_tokens":40,"prompt_tokens_details":{"cached_tokens":30},"completion_tokens_details":{"reasoning_tokens":10},"total_tokens":140}}` + "\n\ndata: [DONE]\n\n", true, false, false, 30, 0, 10, "priced-model", false},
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
			activity, err := store.NewActivityStore(store.NewAppDataPaths(t.TempDir()), nil)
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
			downstream := codec.DetectDownstreamProtocol(tc.path)
			if tc.official || !codec.NeedsConversion(downstream, tc.protocol) {
				if w.Body.String() != tc.payload {
					t.Fatal("passthrough wire changed")
				}
			} else {
				var baseline string
				if tc.stream {
					recorder := httptest.NewRecorder()
					if _, err := sse.ConvertStream(recorder, strings.NewReader(tc.payload), tc.protocol, downstream, false, "custom", nil); err != nil {
						t.Fatal(err)
					}
					baseline = recorder.Body.String()
				} else {
					payload, _, err := sse.ConvertNonStream([]byte(tc.payload), tc.protocol, downstream, false, "custom")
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
			checkForwardedUsage(t, tc, s, activity, attempts)
		})
	}
}

type usageForwardCase struct {
	name, protocol, path, payload string
	stream, official, retry       bool
	output, write, reasoning      int
	upstreamModel                 string
	firstText                     bool
}

func checkForwardedUsage(t *testing.T, tc usageForwardCase, s *Server, activity *store.ActivityStore, attempts int) {
	t.Helper()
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
			var meta jsonwire.Object
			if entry.ExtraMetadataJSON == nil {
				t.Fatal("missing metadata")
			}
			if err := json.Unmarshal([]byte(*entry.ExtraMetadataJSON), &meta); err != nil {
				t.Fatal(err)
			}
			wantPrice := s.GetPricingCatalog().EstimateCost(tc.upstreamModel, 70, int64(tc.output), 30, int64(tc.write), int64(tc.reasoning))
			if wantPrice.Matched {
				if cost, ok := meta.Float("cost_usd"); !ok || meta.Text("pricing_key") != tc.upstreamModel || cost != wantPrice.CostUSD {
					t.Fatalf("upstream price replaced by canonical/provider fallback: %v", meta)
				}
			} else if _, present := meta["cost_usd"]; present {
				t.Fatalf("unknown vendor borrowed a price: %v", meta)
			}
			if string(meta["usage_complete"]) != strconv.FormatBool(!tc.retry) ||
				string(meta["pricing_matched"]) != strconv.FormatBool(wantPrice.Matched) ||
				string(meta["cost_lower_bound"]) != strconv.FormatBool(tc.retry || !wantPrice.Complete) ||
				!meta.Present("response_id") || string(meta["usage_semantics_version"]) != "1" {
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
			if meta.Text("response_id") != wantID {
				t.Fatalf("response ID must come from upstream, not the encoder: %v", meta)
			}
			if tc.retry && (attempts != 2 || meta.Text("response_id") != "final-attempt") {
				t.Fatalf("attempts=%d meta=%v", attempts, meta)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no completed activity")
		}
		time.Sleep(20 * time.Millisecond)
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
					var metrics *sse.SSEMetrics
					if stream {
						// The first snapshot cannot yet account for the reported total.
						wire := "data: " + `{"usageMetadata":{"promptTokenCount":100,"totalTokenCount":140}}` + "\n\ndata: " + body + "\n\n"
						var err error
						metrics, err = sse.StreamSSEThrough(httptest.NewRecorder(), strings.NewReader(wire), nil)
						if err != nil {
							t.Fatal(err)
						}
					} else {
						metrics = sse.ObserveNonStreamUsage([]byte(body), nil)
					}
					complete := total == 140
					got := []int{metrics.InputTokens, metrics.OutputTokens, metrics.CacheReadTokens, metrics.CacheWriteTokens, metrics.ReasoningTokens, metrics.TotalTokens}
					if !reflect.DeepEqual(got, []int{70, 30, 30, 0, 10, total}) || metrics.UsageComplete != complete || metrics.ResponseError {
						t.Fatalf("metrics=%+v", metrics)
					}
					meta := s.activityUsageMetadata("full", nil, metrics, true, true, requestctx.RequestPurposeInfo{})
					if meta.UsageComplete != complete || meta.CostLowerBound != !complete || meta.PricingMatched != true || meta.CostUSD == nil || math.Abs(*meta.CostUSD-0.000173) > 1e-12 {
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
				metrics, err := sse.StreamSSEThrough(w, strings.NewReader(wire), nil)
				if err != nil || metrics.ResponseError || w.Body.String() != wire {
					t.Fatalf("usage changed forwarding or response classification: metrics=%+v err=%v", metrics, err)
				}
				got := []int{metrics.InputTokens, metrics.OutputTokens, metrics.CacheReadTokens, metrics.CacheWriteTokens, metrics.ReasoningTokens, metrics.TotalTokens}
				if !reflect.DeepEqual(got, []int{100, tc.output, 0, 0, 0, tc.total}) || metrics.UsageComplete != tc.complete {
					t.Errorf("metrics=%+v; want output=%d total=%d complete=%v", metrics, tc.output, tc.total, tc.complete)
				}
				meta := s.activityUsageMetadata("full", nil, metrics, true, false, requestctx.RequestPurposeInfo{})
				cost := float64(100+2*tc.output) / 1e6
				if meta.UsageComplete != tc.complete || meta.CostLowerBound != !tc.complete || meta.PricingMatched != true || meta.CostUSD == nil || math.Abs(*meta.CostUSD-cost) > 1e-12 {
					t.Fatalf("partial usage erased total evidence or changed component pricing: %v", meta)
				}
			})
		}
	})
	m := &sse.SSEMetrics{InputTokens: 70, OutputTokens: 30, CacheReadTokens: 30, CacheWriteTokens: 5, ReasoningTokens: 10, UsageComplete: true, ResponseID: "upstream-id"}
	for _, tc := range []struct {
		key                      string
		complete, matched, lower bool
	}{
		{"full", true, true, false}, {"full", false, true, true}, {"partial", true, true, true}, {"missing", true, false, true}, {"free", true, true, false},
	} {
		t.Run(fmt.Sprintf("%s/%v", tc.key, tc.complete), func(t *testing.T) {
			meta := s.activityUsageMetadata(tc.key, nil, m, tc.complete, false, requestctx.RequestPurposeInfo{})
			if meta.UsageComplete != tc.complete || meta.PricingMatched != tc.matched || meta.CostLowerBound != tc.lower || meta.UsageSemanticsVersion != 1 || meta.ResponseID != "upstream-id" {
				t.Fatalf("metadata=%v", meta)
			}
			if (meta.CostUSD != nil) != tc.matched {
				t.Fatalf("unknown price presented as free: %v", meta)
			}
			if tc.key == "full" && (meta.CostUSD == nil || math.Abs(*meta.CostUSD-0.000188) > 1e-12) {
				t.Fatalf("exclusive dimensions or cache write priced incorrectly: %v", meta)
			}
			entry := &model.ActivityLog{IsOfficialPassthrough: true}
			meta.writeTo(entry, model.SessionAttribution{RequestedModelID: "requested", DecisionReason: "retained"})
			if entry.ExtraMetadataJSON == nil {
				t.Fatal("missing metadata")
			}
			var merged jsonwire.Object
			if err := json.Unmarshal([]byte(*entry.ExtraMetadataJSON), &merged); err != nil {
				t.Fatal(err)
			}
			matched, ok := merged.Bool("pricing_matched")
			if !ok || matched != tc.matched || merged.FirstString("response_id") != "upstream-id" || merged.FirstString("decision_reason") != "retained" ||
				string(merged["response_model_id"]) != `""` || string(merged["routing_strategy"]) != `""` || merged["relay_category"] != nil {
				t.Fatalf("attribution lost usage: %v", merged)
			}
		})
	}
}

// BenchmarkOfficialActivityMetadata 覆盖用量定价、请求用途和官方模型归属的最终日志编码。
func BenchmarkOfficialActivityMetadata(b *testing.B) {
	s := &Server{}
	s.SetPricingCatalog(store.NewPricingCatalogFromJSON([]byte(`{"claude-sonnet-4":{"input":1,"output":2,"cache_read":0.1,"reasoning":4}}`)))
	params := terminalActivityParams{
		Request: httptest.NewRequest(http.MethodPost, "/v1internal:streamGenerateContent", nil),
		ModelID: "claude-sonnet-4", IsOfficial: true, StatusCode: http.StatusOK, UsageComplete: true,
		Session:     requestSessionContext{SessionID: "test-session", Purpose: requestctx.RequestPurposeInfo{StepNumber: new(0), StepTitle: "Read project metadata"}},
		Attribution: model.SessionAttribution{RequestedModelID: "claude-sonnet-4", UpstreamModelID: "claude-sonnet-4", DecisionReason: "session affinity"},
		Metrics:     &sse.SSEMetrics{InputTokens: 70, OutputTokens: 30, CacheReadTokens: 30, ReasoningTokens: 10, ResponseID: "upstream-id", UsageComplete: true},
	}
	b.ReportAllocs()
	for b.Loop() {
		meta := s.terminalActivityMetadata(params)
		entry := buildTerminalActivityLog(params)
		meta.writeTo(entry, params.Attribution)
		if entry.ExtraMetadataJSON == nil {
			b.Fatal("missing metadata")
		}
	}
}
