package byok

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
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
		{
			name: "Gemini 自定义端点带 query 流式切换 SSE",
			provider: model.Provider{
				Protocol:         model.ProtocolGeminiGenerateContent,
				BaseURL:          "https://generativelanguage.googleapis.com/v1beta",
				GenerateEndpoint: strPtr("https://generativelanguage.googleapis.com/v1beta/models/{model}:generateContent?key=secret-key"),
			},
			stream: true,
			want:   "https://generativelanguage.googleapis.com/v1beta/models/gemini-4-carbon:streamGenerateContent?alt=sse&key=secret-key",
		},
		{
			name: "Gemini 自定义流式端点带 query 非流式切回 generateContent",
			provider: model.Provider{
				Protocol:         model.ProtocolGeminiGenerateContent,
				BaseURL:          "https://generativelanguage.googleapis.com/v1beta",
				GenerateEndpoint: strPtr("https://generativelanguage.googleapis.com/v1beta/models/{model}:streamGenerateContent?alt=sse&key=secret-key"),
			},
			stream: false,
			want:   "https://generativelanguage.googleapis.com/v1beta/models/gemini-4-carbon:generateContent?key=secret-key",
		},
		{
			name: "Gemini 非标准路径保留服务商自定义参数",
			provider: model.Provider{
				Protocol:         model.ProtocolGeminiGenerateContent,
				GenerateEndpoint: strPtr("https://custom.example.invalid/proxy?alt=sse&foo=bar"),
			},
			want: "https://custom.example.invalid/proxy?alt=sse&foo=bar",
		},
		{
			name: "Gemini 自定义路径中部的方法名不触发流式改写",
			provider: model.Provider{
				Protocol:         model.ProtocolGeminiGenerateContent,
				GenerateEndpoint: strPtr("https://custom.example.invalid/m:streamGenerateContent/route?x=1"),
			},
			stream: true,
			want:   "https://custom.example.invalid/m:streamGenerateContent/route?x=1",
		},
		{
			name: "Gemini 无占位符完整端点带 query 流式切换 SSE",
			provider: model.Provider{
				Protocol:         model.ProtocolGeminiGenerateContent,
				BaseURL:          "https://generativelanguage.googleapis.com/v1beta",
				GenerateEndpoint: strPtr("https://generativelanguage.googleapis.com/v1beta/models/fixed-model:generateContent?key=secret-key"),
			},
			stream: true,
			want:   "https://generativelanguage.googleapis.com/v1beta/models/fixed-model:streamGenerateContent?alt=sse&key=secret-key",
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

func TestResolveBYOKRouteSkipsHiddenVariantWithoutEffectiveRuntimeID(t *testing.T) {
	bID := "b-1"
	cfg := model.AppConfig{
		ConfigRevision: 5,
		Providers:      []model.Provider{{ID: "p-1", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{{
			BindingID: bID, ProviderConfigID: "p-1", ProviderModelID: "upstream-m", Enabled: true,
		}},
		ModelRouteVariants: []model.ModelRouteVariant{{
			VariantID: "v-hidden", BindingID: &bID, CatalogModelID: "byok-hidden",
			RuntimeModelID: "MODEL_PLACEHOLDER_M900", Kind: model.ModelVariantDirect, Enabled: true,
		}},
		CustomRuntimeModelSlots: map[string]model.CustomRuntimeModelSlot{
			"MODEL_PLACEHOLDER_M900": {ProviderConfigID: "p-1", ProviderModelID: "upstream-m"},
		},
	}
	official := map[string]bool{"MODEL_PLACEHOLDER_M900": true}
	for _, reqID := range []string{"v-hidden", "byok-hidden", "MODEL_PLACEHOLDER_M900"} {
		if route, ok := ResolveBYOKRouteWithIntent(cfg, reqID, false, official); ok {
			t.Fatalf("hidden variant unexpectedly routed via %q: %+v", reqID, route)
		}
	}
}

func TestResolveBYOKRouteAcceptsLegacyXHighCatalogAlias(t *testing.T) {
	bID := "b-neon"
	lvXHigh := model.ReasoningLevelXHigh
	cfg := model.AppConfig{
		ConfigRevision: 5,
		Providers:      []model.Provider{{ID: "p-magpie", Protocol: model.ProtocolOpenAIResponses, Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{{
			BindingID: bID, ProviderConfigID: "p-magpie", ProviderModelID: "ai-studio/gemini-4-neon", Enabled: true,
		}},
		ModelRouteVariants: []model.ModelRouteVariant{{
			VariantID:        "variant-neon-x-high",
			BindingID:        &bID,
			CatalogModelID:   "byok-ai-studio-gemini-4-neon-668a7c76-xhigh",
			RuntimeModelID:   "MODEL_PLACEHOLDER_M906",
			Kind:             model.ModelVariantReasoningVariant,
			ReasoningProfile: &model.ReasoningProfile{Level: &lvXHigh},
			Enabled:          true,
		}},
		CustomRuntimeModelSlots: map[string]model.CustomRuntimeModelSlot{
			"MODEL_PLACEHOLDER_M906": {ProviderConfigID: "p-magpie", ProviderModelID: "ai-studio/gemini-4-neon", ReasoningLevel: lvXHigh},
		},
	}
	for _, reqID := range []string{
		"byok-ai-studio-gemini-4-neon-668a7c76-xhigh",
		"byok-ai-studio-gemini-4-neon-668a7c76-x-high",
		"byok-ai-studio-gemini-4-neon-668a7c76-x-high[1m]",
	} {
		route, ok := ResolveBYOKRouteWithIntent(cfg, reqID, false)
		if !ok || route == nil || route.ProviderModelID != "ai-studio/gemini-4-neon" || route.Variant == nil || route.Variant.CatalogModelID != "byok-ai-studio-gemini-4-neon-668a7c76-xhigh" {
			t.Fatalf("ResolveBYOKRouteWithIntent(%q) = (%+v, %v)", reqID, route, ok)
		}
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
