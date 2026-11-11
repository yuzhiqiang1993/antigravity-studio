package proxy

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

func TestBuildUpstreamURLPresets(t *testing.T) {
	strPtr := func(s string) *string { return &s }
	cases := []struct {
		name     string
		provider model.Provider
		stream   bool
		want     string
	}{
		{
			name:     "AI Studio 已含 v1beta",
			provider: model.Provider{Protocol: model.ProtocolGeminiGenerateContent, BaseURL: "https://generativelanguage.googleapis.com/v1beta"},
			stream:   true,
			want:     "https://generativelanguage.googleapis.com/v1beta/models/gemini-4-carbon:streamGenerateContent?alt=sse",
		},
		{
			name:     "Vertex 版本段位于路径中部",
			provider: model.Provider{Protocol: model.ProtocolGeminiGenerateContent, BaseURL: "https://aiplatform.googleapis.com/v1/publishers/google"},
			want:     "https://aiplatform.googleapis.com/v1/publishers/google/models/gemini-4-carbon:generateContent",
		},
		{
			name:     "无版本段补 v1beta",
			provider: model.Provider{Protocol: model.ProtocolGeminiGenerateContent, BaseURL: "https://gemini.example.com"},
			want:     "https://gemini.example.com/v1beta/models/gemini-4-carbon:generateContent",
		},
		{
			name: "Gemini 自定义端点流式切换 SSE",
			provider: model.Provider{
				Protocol:         model.ProtocolGeminiGenerateContent,
				BaseURL:          "https://aiplatform.googleapis.com/v1/publishers/google",
				GenerateEndpoint: strPtr("https://aiplatform.googleapis.com/v1/publishers/google/models/{model}:generateContent"),
			},
			stream: true,
			want:   "https://aiplatform.googleapis.com/v1/publishers/google/models/gemini-4-carbon:streamGenerateContent?alt=sse",
		},
		{
			name: "Gemini 自定义端点非流式保持原样",
			provider: model.Provider{
				Protocol:         model.ProtocolGeminiGenerateContent,
				BaseURL:          "https://generativelanguage.googleapis.com/v1beta",
				GenerateEndpoint: strPtr("https://generativelanguage.googleapis.com/v1beta/models/{model}:generateContent"),
			},
			want: "https://generativelanguage.googleapis.com/v1beta/models/gemini-4-carbon:generateContent",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BuildUpstreamURL(tc.provider, "gemini-4-carbon", tc.stream)
			if err != nil {
				t.Fatalf("BuildUpstreamURL error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestIsAPIVersionSegment(t *testing.T) {
	for _, seg := range []string{"v1", "v1beta", "v1beta1", "v4", "v1alpha"} {
		if !network.IsAPIVersionSegment(seg) {
			t.Errorf("%q 应识别为版本段", seg)
		}
	}
	for _, seg := range []string{"", "v", "vertex", "openai", "v1x", "api"} {
		if network.IsAPIVersionSegment(seg) {
			t.Errorf("%q 不应识别为版本段", seg)
		}
	}
}
