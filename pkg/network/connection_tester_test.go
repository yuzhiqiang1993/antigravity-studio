package network

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestBuildProviderUpstreamURLUsesCustomEndpointAndGeminiNonStream(t *testing.T) {
	custom := "https://example.invalid/models/{model}:streamGenerateContent"
	provider := model.Provider{ID: "p", Protocol: model.ProtocolGeminiGenerateContent, BaseURL: "https://example.invalid/v1beta", GenerateEndpoint: &custom}
	got, err := BuildProviderUpstreamURL(provider, "gemini-test", false)
	want := "https://example.invalid/models/gemini-test:generateContent"
	if err != nil || got != want {
		t.Fatalf("gemini custom endpoint = %q (%v), want %q", got, err, want)
	}

	provider.Protocol = model.ProtocolOpenAIChatCompletions
	provider.BaseURL = "https://example.invalid/v1"
	got, err = BuildProviderUpstreamURL(provider, "gpt-test", false)
	want = "https://example.invalid/models/gpt-test:streamGenerateContent"
	if err != nil || got != want {
		t.Fatalf("non-gemini custom endpoint = %q (%v), want %q", got, err, want)
	}

	provider.GenerateEndpoint = nil
	got, err = BuildProviderUpstreamURL(provider, "gpt-test", false)
	want = "https://example.invalid/v1/chat/completions"
	if err != nil || got != want {
		t.Fatalf("versioned base = %q (%v), want %q", got, err, want)
	}

	provider.BaseURL = "https://example.invalid"
	got, err = BuildProviderUpstreamURL(provider, "gpt-test", false)
	if err != nil || got != "https://example.invalid/chat/completions" {
		t.Fatalf("root base = %q (%v)", got, err)
	}

	provider.BaseURL = "https://example.invalid/v1/chat/completions"
	got, err = BuildProviderUpstreamURL(provider, "gpt-test", false)
	if err != nil || got != "https://example.invalid/v1/chat/completions" {
		t.Fatalf("full path base = %q (%v)", got, err)
	}

	explicitV1 := "https://example.invalid/v1"
	provider.BaseURL = explicitV1
	provider.GenerateEndpoint = &explicitV1
	got, err = BuildProviderUpstreamURL(provider, "gpt-test", false)
	if err != nil || got != "https://example.invalid/v1/chat/completions" {
		t.Fatalf("explicit v1 endpoint = %q (%v)", got, err)
	}
}
