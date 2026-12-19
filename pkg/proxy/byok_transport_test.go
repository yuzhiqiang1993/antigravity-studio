package proxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
)

func TestBYOKTransportOfficialOpenAIProviderUsesEffectiveEndpoint(t *testing.T) {
	strPtr := func(v string) *string { return &v }
	for _, tc := range []struct {
		name     string
		provider model.Provider
		want     bool
	}{
		{
			name:     "base url official openai",
			provider: model.Provider{BaseURL: "https://api.openai.com/v1"},
			want:     true,
		},
		{
			name: "generate endpoint overrides official base url to relay",
			provider: model.Provider{
				BaseURL:          "https://api.openai.com/v1",
				GenerateEndpoint: strPtr("https://relay.example.com/v1/responses"),
			},
			want: false,
		},
		{
			name: "generate endpoint overrides relay base url to official openai",
			provider: model.Provider{
				BaseURL:          "https://relay.example.com/v1",
				GenerateEndpoint: strPtr("https://api.openai.com/v1/responses"),
			},
			want: true,
		},
		{
			name: "relative generate endpoint without scheme falls back to base url",
			provider: model.Provider{
				BaseURL:          "https://api.openai.com/v1",
				GenerateEndpoint: strPtr("/v1/responses"),
			},
			want: true,
		},
		{
			name:     "non https official host rejected",
			provider: model.Provider{BaseURL: "http://api.openai.com/v1"},
			want:     false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := isOfficialOpenAIProvider(tc.provider); got != tc.want {
				t.Fatalf("isOfficialOpenAIProvider(%+v) = %v, want %v", tc.provider, got, tc.want)
			}
		})
	}
}

func TestBYOKTransportHeaderSanitizationAndVendorAffinity(t *testing.T) {
	sendAndCapture := func(t *testing.T, pipe *byokPipeline, inbound *http.Request, targetURL string, provider model.Provider, sessionID string, isAux bool) http.Header {
		t.Helper()
		var captured http.Header
		client := &http.Client{Transport: recoveryRoundTripper(func(req *http.Request) (*http.Response, error) {
			captured = req.Header.Clone()
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{}`)),
			}, nil
		})}
		outReq, err := http.NewRequest(http.MethodPost, targetURL, strings.NewReader(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		pipe.client, pipe.route = client, &byok.BYOKRoute{Provider: provider}
		pipe.in.r, pipe.in.prepared.sessionID, pipe.in.isAuxTask = inbound, sessionID, isAux
		resp, sendErr := pipe.sendBYOKUpstreamRequest(outReq, false)
		if sendErr != nil {
			t.Fatalf("sendBYOKUpstreamRequest failed: %v", sendErr)
		}
		_ = resp.Body.Close()
		return captured
	}

	t.Run("strips hop-by-hop proxy and gateway internal headers", func(t *testing.T) {
		inbound := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		for k, v := range map[string]string{
			"Connection":                     "Keep-Alive, X-Custom-Hop",
			"X-Custom-Hop":                   "secret-hop",
			"Proxy-Authorization":            "Basic secret",
			"Transfer-Encoding":              "chunked",
			"TE":                             "trailers",
			"X-Forwarded-For":                "10.0.0.1",
			"X-Forwarded-Proto":              "https",
			"X-Forwarded-Port":               "8443",
			"Forwarded":                      "for=10.0.0.1",
			"X-Real-Ip":                      "10.0.0.1",
			"X-Antigravity-Tool-Loss-Policy": "strict",
			"X-Antigravity-Client":           "Antigravity IDE",
			"X-Antigravity-Session-Id":       "sess-secret",
			"X-Subagent":                     "true",
			"X-Subagent-Type":                "research",
			"X-Subagent-Role":                "explorer",
			"X-Antigravity-Subagent":         "true",
			"X-Antigravity-Subagent-Role":    "explorer",
			"X-Is-Subagent":                  "true",
			"X-Session-Id":                   "sess-secret",
			"X-Studio-Request-Purpose":       "prompt_optimize",
			"X-Custom-Keep":                  "keep-val",
		} {
			inbound.Header.Set(k, v)
		}

		got := sendAndCapture(t, &byokPipeline{}, inbound, "https://upstream.example.com/v1/chat/completions",
			model.Provider{ID: "p1", BaseURL: "https://upstream.example.com/v1"}, "s1", false)

		for _, forbidden := range []string{
			"Connection", "X-Custom-Hop", "Proxy-Authorization", "Transfer-Encoding", "TE",
			"X-Forwarded-For", "X-Forwarded-Proto", "X-Forwarded-Port", "Forwarded", "X-Real-Ip",
			"X-Antigravity-Tool-Loss-Policy", "X-Antigravity-Client", "X-Antigravity-Session-Id",
			"X-Subagent", "X-Subagent-Type", "X-Subagent-Role", "X-Antigravity-Subagent",
			"X-Antigravity-Subagent-Role", "X-Is-Subagent", "X-Session-Id", "X-Studio-Request-Purpose",
		} {
			if val := got.Get(forbidden); val != "" {
				t.Fatalf("forbidden header %s leaked to BYOK upstream: %q", forbidden, val)
			}
		}
		if got.Get("X-Custom-Keep") != "keep-val" {
			t.Fatalf("expected X-Custom-Keep preserved, got %q", got.Get("X-Custom-Keep"))
		}
	})

	t.Run("vendor affinity uses actual req URL and respects inbound headers", func(t *testing.T) {
		inbound := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		// BaseURL 为中转站，但实际 req.URL 指向 api.x.ai -> 必须按 req.URL 注入 x-grok-conv-id
		gotXAI := sendAndCapture(t, &byokPipeline{}, inbound, "https://api.x.ai/v1/chat/completions",
			model.Provider{ID: "p-xai", BaseURL: "https://relay.example.com/v1"}, "sess-1", false)
		if !strings.HasPrefix(gotXAI.Get("x-grok-conv-id"), "agy-studio-") {
			t.Fatalf("expected x-grok-conv-id from req.URL, got %q", gotXAI.Get("x-grok-conv-id"))
		}

		// BaseURL 为 api.x.ai，但实际 req.URL 指向中转站 -> 不注入 x-grok-conv-id
		gotRelay := sendAndCapture(t, &byokPipeline{}, inbound, "https://relay.example.com/v1/chat/completions",
			model.Provider{ID: "p-xai", BaseURL: "https://api.x.ai/v1"}, "sess-1", false)
		if gotRelay.Get("x-grok-conv-id") != "" {
			t.Fatalf("leaked x-grok-conv-id to non-xai req.URL: %q", gotRelay.Get("x-grok-conv-id"))
		}

		// 客户端入站头已有 x-grok-conv-id / x-opencode-session 时不得覆盖
		inboundGrok := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		inboundGrok.Header.Set("x-grok-conv-id", "client-grok-id")
		gotGrokKeep := sendAndCapture(t, &byokPipeline{}, inboundGrok, "https://api.x.ai/v1/chat/completions",
			model.Provider{ID: "p-xai", BaseURL: "https://api.x.ai/v1"}, "sess-1", false)
		if gotGrokKeep.Get("x-grok-conv-id") != "client-grok-id" {
			t.Fatalf("overwrote inbound x-grok-conv-id: got %q", gotGrokKeep.Get("x-grok-conv-id"))
		}

		inboundOC := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		inboundOC.Header.Set("x-opencode-session", "client-oc-id")
		gotOCKeep := sendAndCapture(t, &byokPipeline{}, inboundOC, "https://go.opencode.ai/v1/chat/completions",
			model.Provider{ID: "p-oc", BaseURL: "https://go.opencode.ai/v1"}, "", false)
		if gotOCKeep.Get("x-opencode-session") != "client-oc-id" {
			t.Fatalf("overwrote inbound x-opencode-session: got %q", gotOCKeep.Get("x-opencode-session"))
		}
	})

	t.Run("opencode anonymous session stays stable across retries for same request", func(t *testing.T) {
		provider := model.Provider{ID: "p-oc", BaseURL: "https://opencode.ai/zen/v1"}
		target := "https://opencode.ai/zen/v1/chat/completions"

		r1 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		pipe := &byokPipeline{}
		first := sendAndCapture(t, pipe, r1, target, provider, "", false).Get("x-opencode-session")
		retry := sendAndCapture(t, pipe, r1, target, provider, "", false).Get("x-opencode-session")
		if first == "" || first != retry {
			t.Fatalf("same request retry drifted x-opencode-session: %q vs %q", first, retry)
		}

		r2 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		other := sendAndCapture(t, &byokPipeline{}, r2, target, provider, "", false).Get("x-opencode-session")
		if other == "" || other == first {
			t.Fatalf("distinct requests collided on x-opencode-session: %q vs %q", first, other)
		}

		rWithID := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		rWithID.Header.Set("X-Request-Id", "req-abc-123")
		withID1 := sendAndCapture(t, &byokPipeline{}, rWithID, target, provider, "", false).Get("x-opencode-session")
		withID2 := sendAndCapture(t, &byokPipeline{}, rWithID, target, provider, "", false).Get("x-opencode-session")
		if !strings.HasPrefix(withID1, "agy-studio-") || withID1 != withID2 {
			t.Fatalf("X-Request-Id derived x-opencode-session unstable: %q vs %q", withID1, withID2)
		}
	})
}

func TestBYOKTransportSessionPromptCacheKey(t *testing.T) {
	base := providerPromptCacheKey("p1", "gpt-5.4")
	if got := providerSessionPromptCacheKey("p1", "gpt-5.4", ""); got != base {
		t.Fatalf("empty session key = %q, want %q", got, base)
	}
	s1 := providerSessionPromptCacheKey("p1", "gpt-5.4", "sess-alpha")
	s2 := providerSessionPromptCacheKey("p1", "gpt-5.4", "sess-beta")
	if s1 == base || s1 == s2 || strings.Contains(s1, "sess-alpha") {
		t.Fatalf("unexpected session prompt cache keys: base=%q s1=%q s2=%q", base, s1, s2)
	}
}
