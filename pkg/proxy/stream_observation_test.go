package proxy

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/sse"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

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

	// checkpoint/... + 标题生成指令 → title_generation。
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
			obs := sse.NewStreamObserver(nil)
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
		obs := sse.NewStreamObserverWithStartTime(reqStart, nil)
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
		obs := sse.NewStreamObserverWithStartTime(reqStart, nil)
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
		obs := sse.NewStreamObserver(nil)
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
			obs := sse.NewStreamObserverWithStartTime(reqStart, nil)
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
			if metrics.SpeedMetricsVersion != sse.SpeedMetricsVersionGeneration {
				t.Fatalf("SpeedMetricsVersion = %d, want %d", metrics.SpeedMetricsVersion, sse.SpeedMetricsVersionGeneration)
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
			if metrics.SpeedPrecision != model.SpeedPrecisionEstimated {
				t.Fatalf("SpeedPrecision = %q, want %q", metrics.SpeedPrecision, model.SpeedPrecisionEstimated)
			}
		})
	})

	t.Run("Per-token stream uses exact (output-1)/window formula and excludes pre-first-token hidden reasoning", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			reqStart := time.Now()
			obs := sse.NewStreamObserverWithStartTime(reqStart, nil)
			time.Sleep(1200 * time.Millisecond)

			for i := range 5 {
				chunk := fmt.Sprintf(`data: {"choices":[{"delta":{"content":"t%d"}}]}`, i) + "\n\n"
				if err := obs.FeedBytes([]byte(chunk)); err != nil {
					t.Fatal(err)
				}
				if i < 4 {
					time.Sleep(250 * time.Millisecond)
				}
			}
			usageChunk := `data: {"choices":[],"usage":{"prompt_tokens":100,"completion_tokens":601,"completion_tokens_details":{"reasoning_tokens":500}}}` + "\n\n"
			if err := obs.FeedBytes([]byte(usageChunk)); err != nil {
				t.Fatal(err)
			}

			// OpenAI completion_tokens(601) includes reasoning_tokens(500) -> visible outputTokens = 101;
			// stream window = 4 * 250ms = 1000ms; hidden reasoning (500) was NOT streamed -> exact = (101 - 1) * 1000 / 1000 = 100.0 t/s
			metrics := obs.Finalize(2300, http.StatusOK)
			if metrics.SpeedPrecision != model.SpeedPrecisionExact {
				t.Fatalf("SpeedPrecision = %q, want %q", metrics.SpeedPrecision, model.SpeedPrecisionExact)
			}
			if metrics.TokensPerSecond == nil || math.Abs(*metrics.TokensPerSecond-100.0) > 0.01 {
				t.Fatalf("TokensPerSecond = %v, want 100.0", metrics.TokensPerSecond)
			}
		})
	})

	t.Run("Single output token marks insufficient_tokens instead of zero or inflated TPS", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			reqStart := time.Now()
			obs := sse.NewStreamObserverWithStartTime(reqStart, nil)
			time.Sleep(200 * time.Millisecond)
			_ = obs.FeedBytes([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"a\"}}]}\n\n"))
			time.Sleep(200 * time.Millisecond)
			_ = obs.FeedBytes([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"b\"}}],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":1}}\n\n"))
			metrics := obs.Finalize(500, http.StatusOK)
			if metrics.TokensPerSecond != nil {
				t.Fatalf("TokensPerSecond = %v, want nil", metrics.TokensPerSecond)
			}
			if metrics.SpeedUnmeasurableReason == nil || *metrics.SpeedUnmeasurableReason != sse.ReasonInsufficientTokens {
				t.Fatalf("SpeedUnmeasurableReason = %v, want %q", metrics.SpeedUnmeasurableReason, sse.ReasonInsufficientTokens)
			}
		})
	})

	t.Run("UTF-8 first chunk overestimation calibrates cleanly when multiple chunks span >= 150ms", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			reqStart := time.Now()
			obs := sse.NewStreamObserverWithStartTime(reqStart, nil)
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
			obs := sse.NewStreamObserverWithStartTime(reqStart, nil)
			time.Sleep(300 * time.Millisecond)
			onlyChunk := `data: {"response":{"candidates":[{"content":{"parts":[{"functionCall":{"name":"run_command","args":{"CommandLine":"ls"}}}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":40,"thoughtsTokenCount":120,"totalTokenCount":260}}}` + "\n\n"
			if err := obs.FeedBytes([]byte(onlyChunk)); err != nil {
				t.Fatal(err)
			}
			metrics := obs.Finalize(400, http.StatusOK)
			if metrics.SpeedUnmeasurableReason == nil || *metrics.SpeedUnmeasurableReason != sse.ReasonSingleChunk {
				t.Fatalf("SpeedUnmeasurableReason = %v, want %q", metrics.SpeedUnmeasurableReason, sse.ReasonSingleChunk)
			}
			if metrics.TokensPerSecond != nil {
				t.Fatalf("TokensPerSecond = %v, want nil", metrics.TokensPerSecond)
			}
		})
	})
}

func TestProxyPricingCatalogAndSessionResolver(t *testing.T) {
	t.Cleanup(func() { requestctx.SetDefaultParentSessionResolver(nil) })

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
	if got := requestctx.ResolveGlobalParentSession("sub-001"); got != "" {
		t.Fatalf("instance SetParentSessionResolver leaked to global resolver: got %q, want empty", got)
	}

	// 3. 自定义解析器未命中的 parent::child 格式，必须能够正确降级回退到默认解析
	if got := srv.resolveParentSessionID("parent-123::child-456"); got != "parent-123" {
		t.Fatalf("resolveParentSessionID fallback failed when injected: got %q, want 'parent-123'", got)
	}
	if got := requestctx.ResolveGlobalParentSession("parent-123::child-456"); got != "parent-123" {
		t.Fatalf("ResolveGlobalParentSession fallback failed: got %q, want 'parent-123'", got)
	}

	// 4. 重置为 nil 时正确恢复默认解析器
	srv.SetParentSessionResolver(nil)
	if got := srv.resolveParentSessionID("sub-001"); got != "" {
		t.Fatalf("resolveParentSessionID after reset should be empty, got %q", got)
	}
	if got := requestctx.ResolveGlobalParentSession("sub-001"); got != "" {
		t.Fatalf("ResolveGlobalParentSession after reset should be empty, got %q", got)
	}
	if got := srv.resolveParentSessionID("parent-123::child-456"); got != "parent-123" {
		t.Fatalf("resolveParentSessionID default after reset failed: got %q, want 'parent-123'", got)
	}
}
