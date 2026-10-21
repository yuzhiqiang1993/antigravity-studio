package network

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// Base URL 已含版本段时不应再拼一次 /v1。
func TestJoinProviderPath(t *testing.T) {
	cases := []struct {
		base, versioned, plain, want string
	}{
		{"https://api.openai.com/v1", "/v1/chat/completions", "/chat/completions", "https://api.openai.com/v1/chat/completions"},
		{"https://gateway.example.com", "/v1/chat/completions", "/chat/completions", "https://gateway.example.com/v1/chat/completions"},
		{"https://api.anthropic.com/v1/", "/v1/messages", "/messages", "https://api.anthropic.com/v1/messages"},
		{"https://generativelanguage.googleapis.com/v1beta", "/v1beta/models/x:generateContent", "/models/x:generateContent", "https://generativelanguage.googleapis.com/v1beta/models/x:generateContent"},
	}
	for _, tc := range cases {
		if got := joinProviderPath(tc.base, tc.versioned, tc.plain); got != tc.want {
			t.Errorf("joinProviderPath(%q) = %q, want %q", tc.base, got, tc.want)
		}
	}
}

// 未保存的供应商也能直接探测：OpenAI 兼容端点。
func TestProviderModelInlineOpenAI(t *testing.T) {
	var gotPath, gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"OK"}}]}`))
	}))
	defer server.Close()

	result := TestProviderModel(context.Background(), model.Provider{
		Protocol: model.ProtocolOpenAIChatCompletions,
		BaseURL:  server.URL + "/v1",
		APIKey:   strPtr("sk-test"),
	}, "gpt-4o-mini")

	if result.Status != "success" {
		t.Fatalf("status = %s, error = %s", result.Status, result.Error)
	}
	if gotPath != "/v1/chat/completions" {
		t.Errorf("path = %q, want /v1/chat/completions（不应出现 /v1/v1）", gotPath)
	}
	if gotAuth != "Bearer sk-test" {
		t.Errorf("auth = %q", gotAuth)
	}
}

// Anthropic 协议使用 x-api-key 与 /messages 端点。
func TestProviderModelInlineAnthropic(t *testing.T) {
	var gotPath, gotKey, gotVersion string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-api-key")
		gotVersion = r.Header.Get("anthropic-version")
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"OK"}]}`))
	}))
	defer server.Close()

	result := TestProviderModel(context.Background(), model.Provider{
		Protocol: model.ProtocolAnthropicMessages,
		BaseURL:  server.URL + "/v1",
		APIKey:   strPtr("sk-ant"),
	}, "claude-3-5-sonnet")

	if result.Status != "success" {
		t.Fatalf("status = %s, error = %s", result.Status, result.Error)
	}
	if gotPath != "/v1/messages" || gotKey != "sk-ant" || gotVersion != "2023-06-01" {
		t.Errorf("path=%q key=%q version=%q", gotPath, gotKey, gotVersion)
	}
}

// 缺少 Base URL 时给出明确错误，而不是静默成功。
func TestProviderModelInlineMissingBaseURL(t *testing.T) {
	result := TestProviderModel(context.Background(), model.Provider{
		Protocol: model.ProtocolOpenAIChatCompletions,
	}, "gpt-4o")
	if result.Status != "error" || result.Error == "" {
		t.Fatalf("result = %+v", result)
	}
}
