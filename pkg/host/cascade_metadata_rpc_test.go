package host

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

	handler := NewConnectRPCHandler()
	endpoint := &ActiveLSEndpoint{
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
	if snap.LatestFirstTokenMs == nil || *snap.LatestFirstTokenMs != 500 {
		if snap.Turns[0].FirstTokenMs == nil || *snap.Turns[0].FirstTokenMs != 500 {
			t.Fatalf("expected first turn TTFT 500ms, got %v", snap.Turns[0].FirstTokenMs)
		}
	}
	if snap.LatestTPS == nil || math.Abs(*snap.LatestTPS-80.0) > 0.1 || !snap.TpsFallbackUsed {
		t.Fatalf("expected TPS backtrack=80.0 with TpsFallbackUsed=true, got tps=%v fallback=%v", snap.LatestTPS, snap.TpsFallbackUsed)
	}
	if snap.Status != "rate_limited" || !strings.Contains(snap.ErrorHint, "429") {
		t.Fatalf("expected rate_limited status with 429 hint, got status=%q hint=%q", snap.Status, snap.ErrorHint)
	}

	if _, err := handler.QueryCascadeGeneratorMetadata(context.Background(), "", "../bad-id"); err == nil {
		t.Fatal("expected invalid session id error")
	}
}
