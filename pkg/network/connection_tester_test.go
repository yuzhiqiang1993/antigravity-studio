package network

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestProbeGenerateURLUsesCustomEndpointAndGeminiNonStream(t *testing.T) {
	custom := "https://example.invalid/models/{model}:streamGenerateContent"
	provider := model.Provider{Protocol: model.ProtocolGeminiGenerateContent, GenerateEndpoint: &custom}
	got := probeGenerateURL(provider, "https://example.invalid/v1beta", "gemini-test", "/v1beta/models/gemini-test:generateContent", "/models/gemini-test:generateContent")
	want := "https://example.invalid/models/gemini-test:generateContent"
	if got != want {
		t.Fatalf("gemini custom endpoint = %q, want %q", got, want)
	}

	provider.Protocol = model.ProtocolOpenAIChatCompletions
	got = probeGenerateURL(provider, "https://example.invalid/v1", "gpt-test", "/v1/chat/completions", "/chat/completions")
	want = "https://example.invalid/models/gpt-test:streamGenerateContent"
	if got != want {
		t.Fatalf("non-gemini custom endpoint = %q, want %q", got, want)
	}

	provider.GenerateEndpoint = nil
	got = probeGenerateURL(provider, "https://example.invalid/v1", "gpt-test", "/v1/chat/completions", "/chat/completions")
	want = "https://example.invalid/v1/chat/completions"
	if got != want {
		t.Fatalf("versioned base = %q, want %q", got, want)
	}
}
