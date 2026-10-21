package proxy_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// diagnosticsFixture 组装一套会触发采样参数清洗的 Anthropic BYOK 配置。
func diagnosticsFixture(t *testing.T) func() (int, error) {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"content\":\"ok\"}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(upstream.Close)

	cfgStore, _, _, srv := newSandboxServer(t)
	outLimit := int64(16384)
	cfg := cfgStore.Get()
	cfg.Providers = []model.Provider{{
		ID: "p", Name: "Anthropic", Protocol: model.ProtocolAnthropicMessages,
		BaseURL: upstream.URL, APIKey: strPtr("k"), Enabled: true,
	}}
	cfg.ProviderModelBindings = []model.ProviderModelBinding{{
		BindingID: "b", ProviderConfigID: "p", ProviderModelID: "claude-x", Enabled: true,
		TokenLimits:  model.ModelTokenLimits{OutputTokenLimit: &outLimit},
		Capabilities: model.ModelCapabilities{Reasoning: model.ReasoningCapability{Supported: boolPtr(true)}},
	}}
	cfg.ModelRouteVariants = []model.ModelRouteVariant{{
		VariantID: "m", BindingID: strPtr("b"), CatalogModelID: "m",
		RuntimeModelID: "m", Enabled: true,
	}}
	if err := cfgStore.Save(cfg); err != nil {
		t.Fatalf("save: %v", err)
	}
	t.Cleanup(func() { _ = srv.Stop() })
	return func() (int, error) { return srv.Start(8520) }
}

// 端到端：开启 thinking 且带采样参数时，必须回写 X-Antigravity-Diagnostics。
func TestDiagnosticsHeaderEmittedWhenSamplingStripped(t *testing.T) {
	start := diagnosticsFixture(t)
	port, err := start()
	if err != nil {
		t.Fatalf("start: %v", err)
	}

	resp, err := http.Post(
		strings.NewReplacer("PORT", itoa(port)).Replace("http://127.0.0.1:PORT/v1/chat/completions"),
		"application/json",
		strings.NewReader(`{"model":"m","temperature":0.7,"top_p":0.9,"reasoning_effort":"high",`+
			`"messages":[{"role":"user","content":"hi"}]}`),
	)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	_, _ = io.ReadAll(resp.Body)

	header := resp.Header.Get("X-Antigravity-Diagnostics")
	if header == "" {
		t.Fatal("开启 thinking 且带采样参数时应回写诊断头")
	}
	if !strings.Contains(header, "ANTHROPIC_SAMPLING_STRIPPED") {
		t.Errorf("诊断头缺少采样清洗编码: %s", header)
	}
	if !strings.Contains(header, `"severity":"warning"`) {
		t.Errorf("诊断头缺少 warning 级别: %s", header)
	}
	if !strings.Contains(header, `"target_protocol":"anthropic_messages"`) {
		t.Errorf("诊断头缺少目标协议: %s", header)
	}
}

// 端到端：未开启 thinking 时清洗不会发生，因此不应回写诊断头。
func TestDiagnosticsHeaderAbsentWithoutThinking(t *testing.T) {
	start := diagnosticsFixture(t)
	port, err := start()
	if err != nil {
		t.Fatalf("start: %v", err)
	}

	resp, err := http.Post(
		strings.NewReplacer("PORT", itoa(port)).Replace("http://127.0.0.1:PORT/v1/chat/completions"),
		"application/json",
		strings.NewReader(`{"model":"m","temperature":0.7,"top_p":0.9,`+
			`"messages":[{"role":"user","content":"hi"}]}`),
	)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	_, _ = io.ReadAll(resp.Body)

	if header := resp.Header.Get("X-Antigravity-Diagnostics"); header != "" {
		t.Errorf("未开启 thinking 不应回写诊断头: %s", header)
	}
}

// 端到端：STRICT 策略下出现诊断必须以 422 拒绝请求。
func TestDiagnosticsStrictPolicyRejects(t *testing.T) {
	start := diagnosticsFixture(t)
	port, err := start()
	if err != nil {
		t.Fatalf("start: %v", err)
	}

	req, err := http.NewRequest(
		http.MethodPost,
		strings.NewReplacer("PORT", itoa(port)).Replace("http://127.0.0.1:PORT/v1/chat/completions"),
		strings.NewReader(`{"model":"m","temperature":0.7,"reasoning_effort":"high",`+
			`"messages":[{"role":"user","content":"hi"}]}`),
	)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Antigravity-Tool-Loss-Policy", "strict")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("STRICT 下应返回 422, got %d: %s", resp.StatusCode, string(body))
	}
	if !strings.Contains(string(body), "ANTHROPIC_SAMPLING_STRIPPED") {
		t.Errorf("拒绝信息应带上诊断编码: %s", string(body))
	}
}

// fetchAvailableModels 必须走目录合并管道：剔除禁用模型、注入 BYOK 自定义模型并重写官方地址，
// 而不只是把上游原始报文透传回去。
func TestFetchAvailableModelsInjectsCustomCatalog(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"response":{"models":{"gemini-3-flash":{"displayName":"Gemini 3 Flash"}}}}`)
	}))
	defer upstream.Close()

	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)

	cfgStore, _, _, srv := newSandboxServer(t)
	cfg := cfgStore.Get()
	cfg.DisabledOfficialCatalogModelIDs = []string{"gemini-3-flash"}
	cfg.Providers = []model.Provider{{
		ID: "p", Name: "Magpie", Protocol: model.ProtocolOpenAIResponses,
		BaseURL: "http://127.0.0.1:1", APIKey: strPtr("k"), Enabled: true,
	}}
	cfg.ProviderModelBindings = []model.ProviderModelBinding{{
		BindingID: "b", ProviderConfigID: "p", ProviderModelID: "gpt-6", Enabled: true,
		Capabilities: model.ModelCapabilities{Roles: []model.ModelRole{model.ModelRoleAgent}},
	}}
	cfg.ModelRouteVariants = []model.ModelRouteVariant{{
		VariantID: "v", BindingID: strPtr("b"), CatalogModelID: "byok-magpie-gpt-6",
		RuntimeModelID: "byok-magpie-gpt-6", DisplayName: "GPT-6", Enabled: true,
	}}
	if err := cfgStore.Save(cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	port, err := srv.Start(8521)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer srv.Stop()

	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/v1internal/abc123/v1internal:fetchAvailableModels", port),
		"application/json",
		strings.NewReader(`{"project":"proj-1"}`),
	)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body=%s", resp.StatusCode, string(raw))
	}
	text := string(raw)
	if strings.Contains(text, "gemini-3-flash") {
		t.Errorf("disabled official model must be removed: %s", text)
	}
	if !strings.Contains(text, `"catalogKey": "byok-magpie-gpt-6"`) {
		t.Errorf("expected BYOK custom model injected: %s", text)
	}
	if !strings.Contains(text, `"providerModelId": "gpt-6"`) {
		t.Errorf("expected provider model id in merged catalog: %s", text)
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	return string(buf[pos:])
}

func boolPtr(b bool) *bool { return &b }
