package sessionrpc

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
)

func TestQueryCascadeGeneratorMetadataFromEndpoint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/exa.language_server_pb.LanguageServerService/GetCascadeTrajectoryGeneratorMetadata" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("X-Codeium-Csrf-Token") != "secret-csrf" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req struct {
			CascadeID               string `json:"cascadeId"`
			GeneratorMetadataOffset int    `json:"generatorMetadataOffset"`
			IncludeMessages         bool   `json:"includeMessages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if req.IncludeMessages {
			t.Fatalf("expected includeMessages=false")
		}

		w.Header().Set("Content-Type", "application/json")
		switch req.GeneratorMetadataOffset {
		case 0:
			_, _ = w.Write([]byte(`{
				"generatorMetadata": [
					{
						"chatModel": {
							"responseModel": "claude-sonnet-4-6",
							"usage": {
								"inputTokens": "1000",
								"cacheReadTokens": 2000,
								"cacheWriteTokens": "500",
								"outputTokens": "160",
								"thinkingOutputTokens": 40,
								"responseOutputTokens": "120"
							},
							"chatStartMetadata": {
								"contextWindowMetadata": {
									"estimatedTokensUsed": 3500,
									"maxContextTokens": "200000"
								}
							},
							"timeToFirstToken": "0.500s",
							"streamingDuration": "2.000s"
						}
					},
					{
						"chatModel": {
							"model": "claude-sonnet-4-6",
							"usage": {
								"inputTokens": 4200,
								"cacheReadTokens": 800,
								"outputTokens": 0
							},
							"retryInfos": [
								{
									"error": {
										"shortError": "429 RESOURCE_EXHAUSTED: quota limit reached"
									}
								}
							]
						}
					}
				]
			}`))
		default:
			_, _ = w.Write([]byte(`{"generatorMetadata": []}`))
		}
	}))
	defer srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse server URL: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}

	handler := NewClient(host.NewConnectRPCHandler())
	endpoint := &host.ActiveLSEndpoint{
		PID:       1234,
		Port:      port,
		Protocol:  "http",
		CSRFToken: "secret-csrf",
	}

	snap, err := handler.queryCascadeGeneratorMetadataFromEndpoint(context.Background(), endpoint, "conv-rpc-001")
	if err != nil {
		t.Fatalf("queryCascadeGeneratorMetadataFromEndpoint: %v", err)
	}
	if snap == nil {
		t.Fatal("expected non-nil snapshot")
	}
	if len(snap.Turns) != 2 || snap.StepCount != 2 {
		t.Fatalf("expected 2 turns/steps, got turns=%d steps=%d", len(snap.Turns), snap.StepCount)
	}
	if snap.LatestModelID != "claude-sonnet-4-6" {
		t.Fatalf("LatestModelID=%q want claude-sonnet-4-6", snap.LatestModelID)
	}
	if snap.LatestContextTokens != 5000 || snap.MaxContextTokens != 200000 {
		t.Fatalf("unexpected context tokens=%d max=%d", snap.LatestContextTokens, snap.MaxContextTokens)
	}
	if snap.LatestFirstTokenMs == nil || *snap.LatestFirstTokenMs != 500 || !snap.FirstTokenFallbackUsed {
		t.Fatalf("expected TTFT session avg fallback=500ms with FirstTokenFallbackUsed=true, got ttft=%v fallback=%v", snap.LatestFirstTokenMs, snap.FirstTokenFallbackUsed)
	}
	if snap.LatestDurationMs == nil || *snap.LatestDurationMs != 2500 || !snap.DurationFallbackUsed {
		t.Fatalf("expected Duration session avg fallback=2500ms with DurationFallbackUsed=true, got dur=%v fallback=%v", snap.LatestDurationMs, snap.DurationFallbackUsed)
	}
	if snap.LatestTPS == nil || math.Abs(*snap.LatestTPS-80.0) > 0.1 || !snap.TpsFallbackUsed {
		t.Fatalf("expected TPS backtrack=80.0 with TpsFallbackUsed=true, got tps=%v fallback=%v", snap.LatestTPS, snap.TpsFallbackUsed)
	}
	if snap.Status != "rate_limited" || !strings.Contains(snap.ErrorHint, "429") {
		t.Fatalf("expected rate_limited status with 429 hint, got status=%q hint=%q", snap.Status, snap.ErrorHint)
	}

	// 验证多轮均值兜底：两条有效步长求平均，最新步缺失时按整个会话均值回填
	multi := buildCascadeGeneratorSnapshot("conv-rpc-avg", []rawCascadeGeneratorEntry{
		{
			ChatModel: &rawCascadeChatModel{
				Model:             "gemini-4-hydrogen",
				Usage:             &rawCascadeUsage{InputTokens: 1000, OutputTokens: 200},
				TimeToFirstToken:  json.RawMessage(`"0.400s"`),
				StreamingDuration: json.RawMessage(`"2.000s"`),
			},
		},
		{
			ChatModel: &rawCascadeChatModel{
				Model:             "gemini-4-hydrogen",
				Usage:             &rawCascadeUsage{InputTokens: 1200, OutputTokens: 300},
				TimeToFirstToken:  json.RawMessage(`"0.800s"`),
				StreamingDuration: json.RawMessage(`"2.000s"`),
			},
		},
		{
			ChatModel: &rawCascadeChatModel{
				Model: "gemini-4-hydrogen",
				Usage: &rawCascadeUsage{InputTokens: 1500, OutputTokens: 10},
			},
		},
	})
	if multi.LatestFirstTokenMs == nil || *multi.LatestFirstTokenMs != 600 || !multi.FirstTokenFallbackUsed {
		t.Fatalf("expected multi-turn avg TTFT=600ms, got %v (fallback=%v)", multi.LatestFirstTokenMs, multi.FirstTokenFallbackUsed)
	}
	if multi.LatestDurationMs == nil || *multi.LatestDurationMs != 2600 || !multi.DurationFallbackUsed {
		t.Fatalf("expected multi-turn avg Duration=2600ms, got %v (fallback=%v)", multi.LatestDurationMs, multi.DurationFallbackUsed)
	}
	if multi.LatestTPS == nil || math.Abs(*multi.LatestTPS-125.0) > 0.1 || !multi.TpsFallbackUsed {
		t.Fatalf("expected multi-turn avg TPS=125.0, got %v (fallback=%v)", multi.LatestTPS, multi.TpsFallbackUsed)
	}

	if _, err := handler.QueryCascadeGeneratorMetadata(context.Background(), "", "../bad-id"); err == nil {
		t.Fatal("expected invalid session id error")
	}
}

func TestClassifyHUDErrorStatusAndShortStreamFilter(t *testing.T) {
	cases := []struct {
		code int
		src  string
		msg  string
		want string
	}{
		{429, "", "rate limit reached", "rate_limited"},
		{200, "", "429 RESOURCE_EXHAUSTED: quota limit reached", "rate_limited"},
		{500, "", "context deadline exceeded while awaiting headers", "network_error"},
		{400, "", "prompt is too long: 215000 tokens > 200000 maximum", "context_overflow"},
		{403, "", "insufficient_quota on billing account", "auth_error"},
		{200, "", "insufficient quota for model", "quota_exhausted"},
		{503, "", "upstream overloaded", "service_unavailable"},
		{499, "", "request canceled by caller", "canceled"},
	}
	for _, tc := range cases {
		if got := ClassifyHUDErrorStatus(tc.code, tc.src, tc.msg); got != tc.want {
			t.Fatalf("ClassifyHUDErrorStatus(%d, %q, %q) = %q, want %q", tc.code, tc.src, tc.msg, got, tc.want)
		}
	}

	// < 250ms 的极短流不得污染有效均值
	snap := buildCascadeGeneratorSnapshot("conv-short-burst", []rawCascadeGeneratorEntry{
		{
			ChatModel: &rawCascadeChatModel{
				Model:             "gemini-4-hydrogen",
				Usage:             &rawCascadeUsage{InputTokens: 1000, OutputTokens: 200},
				TimeToFirstToken:  json.RawMessage(`"0.500s"`),
				StreamingDuration: json.RawMessage(`"2.000s"`),
			},
		},
		{
			ChatModel: &rawCascadeChatModel{
				Model:             "gemini-4-hydrogen",
				Usage:             &rawCascadeUsage{InputTokens: 1200, OutputTokens: 50},
				TimeToFirstToken:  json.RawMessage(`"0.300s"`),
				StreamingDuration: json.RawMessage(`"0.080s"`),
			},
		},
	})
	if snap.LatestTPS == nil || math.Abs(*snap.LatestTPS-100.0) > 0.1 || !snap.TpsFallbackUsed {
		t.Fatalf("expected <250ms burst turn excluded from TPS and fallback to valid turn 100.0, got tps=%v fallback=%v", snap.LatestTPS, snap.TpsFallbackUsed)
	}
}

func TestCascadeContextWindowDoesNotCarryAcrossModels(t *testing.T) {
	entries := []rawCascadeGeneratorEntry{
		{ChatModel: &rawCascadeChatModel{Model: "previous", ChatStartMetadata: &rawCascadeChatStartMeta{
			ContextWindowMetadata: &rawCascadeContextWindowMeta{MaxContextTokens: 1048576, EstimatedTokensUsed: 90000},
		}}},
		{ChatModel: &rawCascadeChatModel{Model: "current", Usage: &rawCascadeUsage{InputTokens: 76600}}},
	}
	snapshot := buildCascadeGeneratorSnapshot("conversation", entries)
	if snapshot.MaxContextTokens != 0 || snapshot.EstimatedTokensUsed != 0 || snapshot.LatestContextTokens != 76600 {
		t.Fatalf("换模型后仍含旧窗口或用量：%+v", snapshot)
	}
}
