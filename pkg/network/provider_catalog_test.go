package network

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func strPtr(s string) *string { return &s }

// 验证 OpenAI 形态响应解析与 Bearer 鉴权注入。
func TestFetchProviderModelsOpenAI(t *testing.T) {
	var gotAuth, gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"object":"list","data":[
			{"id":"gpt-4o","context_window":128000,"supports_vision":true},
			{"id":"o3-mini","max_tokens":100000}
		]}`))
	}))
	defer server.Close()

	result := FetchProviderModels(context.Background(), model.Provider{
		Protocol: model.ProtocolOpenAIChatCompletions,
		BaseURL:  server.URL + "/v1",
		APIKey:   strPtr("sk-test"),
	})
	if result.ErrorMessage != "" {
		t.Fatalf("拉取失败: %s", result.ErrorMessage)
	}
	if gotPath != "/v1/models" {
		t.Errorf("path = %q, want /v1/models", gotPath)
	}
	if gotAuth != "Bearer sk-test" {
		t.Errorf("auth = %q", gotAuth)
	}
	if len(result.Models) != 2 || result.Models[0].ID != "gpt-4o" {
		t.Fatalf("models = %+v", result.Models)
	}
	if result.Models[0].ContextWindow == nil || *result.Models[0].ContextWindow != 128000 {
		t.Errorf("context window 未解析: %+v", result.Models[0])
	}
	if result.Models[0].SupportsVision == nil || !*result.Models[0].SupportsVision {
		t.Errorf("vision 未解析: %+v", result.Models[0])
	}
}

// 验证 Anthropic 形态（x-api-key + display_name）。
func TestFetchProviderModelsAnthropic(t *testing.T) {
	var gotKey, gotVersion string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("x-api-key")
		gotVersion = r.Header.Get("anthropic-version")
		_, _ = w.Write([]byte(`{"data":[
			{"id":"claude-sonnet-4-5","display_name":"Claude Sonnet 4.5","type":"model"}
		],"has_more":false}`))
	}))
	defer server.Close()

	result := FetchProviderModels(context.Background(), model.Provider{
		Protocol: model.ProtocolAnthropicMessages,
		BaseURL:  server.URL,
		APIKey:   strPtr("sk-ant-test"),
	})
	if result.ErrorMessage != "" {
		t.Fatalf("拉取失败: %s", result.ErrorMessage)
	}
	if gotKey != "sk-ant-test" || gotVersion != "2023-06-01" {
		t.Errorf("鉴权头错误 key=%q version=%q", gotKey, gotVersion)
	}
	if len(result.Models) != 1 || result.Models[0].DisplayName != "Claude Sonnet 4.5" {
		t.Fatalf("models = %+v", result.Models)
	}
}

// 验证 Gemini 形态（models 数组 + models/ 前缀剥离 + 限额映射）。
func TestFetchProviderModelsGemini(t *testing.T) {
	var gotKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("x-goog-api-key")
		_, _ = w.Write([]byte(`{"models":[
			{"name":"models/gemini-2.5-flash","displayName":"Gemini 2.5 Flash","inputTokenLimit":1048576,"outputTokenLimit":65536},
			{"name":"models/gemini-2.5-pro","inputTokenLimit":2097152}
		]}`))
	}))
	defer server.Close()

	result := FetchProviderModels(context.Background(), model.Provider{
		Protocol: model.ProtocolGeminiGenerateContent,
		BaseURL:  server.URL + "/v1beta",
		APIKey:   strPtr("AIza-test"),
	})
	if result.ErrorMessage != "" {
		t.Fatalf("拉取失败: %s", result.ErrorMessage)
	}
	if gotKey != "AIza-test" {
		t.Errorf("x-goog-api-key = %q", gotKey)
	}
	if len(result.Models) != 2 {
		t.Fatalf("models = %+v", result.Models)
	}
	first := result.Models[0]
	if first.ID != "gemini-2.5-flash" {
		t.Errorf("id 未剥离 models/ 前缀: %q", first.ID)
	}
	if first.InputTokenLimit == nil || *first.InputTokenLimit != 1048576 {
		t.Errorf("inputTokenLimit 未解析: %+v", first)
	}
	if first.OutputTokenLimit == nil || *first.OutputTokenLimit != 65536 {
		t.Errorf("outputTokenLimit 未解析: %+v", first)
	}
}

// 验证多种包装形态：response 包装、对象映射、纯字符串数组。
func TestParseModelCatalogShapes(t *testing.T) {
	cases := []struct {
		name string
		body string
		want []string
	}{
		{"response 包装", `{"response":{"data":[{"id":"a"},{"id":"b"}]}}`, []string{"a", "b"}},
		{"models 对象映射（按 key 排序）", `{"models":{"gpt-4o":{},"claude-3":{}}}`, []string{"claude-3", "gpt-4o"}},
		{"字符串数组", `["m1","m2"]`, []string{"m1", "m2"}},
		{"单模型对象", `{"id":"solo","context_window":8192}`, []string{"solo"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			models := ParseModelCatalog([]byte(tc.body), model.ProtocolOpenAIChatCompletions)
			if len(models) != len(tc.want) {
				t.Fatalf("models = %+v, want %v", models, tc.want)
			}
			for i, id := range tc.want {
				if models[i].ID != id {
					t.Errorf("models[%d].ID = %q, want %q", i, models[i].ID, id)
				}
			}
		})
	}
}

// 上游非 2xx 时必须返回可读错误，而不是空列表冒充成功。
func TestFetchProviderModelsHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid api key"}}`))
	}))
	defer server.Close()

	result := FetchProviderModels(context.Background(), model.Provider{
		Protocol: model.ProtocolOpenAIChatCompletions,
		BaseURL:  server.URL,
		APIKey:   strPtr("bad"),
	})
	if result.ErrorMessage == "" {
		t.Fatal("401 应返回错误信息")
	}
	if result.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d", result.StatusCode)
	}
	if result.RawBody == "" {
		t.Error("应保留原始响应报文供排查")
	}
	if result.ErrorHint == "" {
		t.Error("401 应给出可操作提示")
	}
}

// 404 的提示应指向 Base URL 路径问题（这是最常见的配置错误）。
func TestCatalogErrorHint404(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer server.Close()

	result := FetchProviderModels(context.Background(), model.Provider{
		Protocol: model.ProtocolOpenAIChatCompletions,
		BaseURL:  server.URL + "/v1",
	})
	if result.ErrorHint == "" || !strings.Contains(result.ErrorHint, "Base URL") {
		t.Errorf("404 提示不够具体: %q", result.ErrorHint)
	}
}

// 自定义 models_endpoint 优先于 BaseURL 推导。
func TestResolveModelsEndpointPrefersCustom(t *testing.T) {
	custom := "https://gateway.example.com/custom/models"
	got := ResolveModelsEndpoint(model.Provider{
		BaseURL:        "https://api.example.com/v1",
		ModelsEndpoint: &custom,
	})
	if got != custom {
		t.Errorf("endpoint = %q, want %q", got, custom)
	}
}
