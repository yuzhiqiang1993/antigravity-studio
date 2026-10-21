package proxy_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// postCatalog 模拟宿主拉取目录：带宿主 token（代理优先透传）。
func postCatalog(port int, body string) (*http.Response, error) {
	req, err := http.NewRequest(
		http.MethodPost,
		fmt.Sprintf("http://127.0.0.1:%d/v1internal:fetchAvailableModels", port),
		strings.NewReader(body),
	)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer host-token")
	return http.DefaultClient.Do(req)
}

// 宿主拉取目录时，代理必须把本地 BYOK 变体注入进官方响应。
func TestOfficialCatalogInjectsCustomModels(t *testing.T) {
	var gotAuth string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"response":{"models":{"official-gemini":{"displayName":"Gemini"}}}}`)
	}))
	defer upstream.Close()

	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)

	cfgStore, _, _, srv := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolOpenAIChatCompletions, upstream.URL, "provider-model-1")

	port, err := srv.Start(8431)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer srv.Stop()

	resp, err := postCatalog(port, `{"metadata":{}}`)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, raw)
	}
	if gotAuth == "" {
		t.Error("上游请求缺少 Authorization")
	}
	text := string(raw)
	if !strings.Contains(text, "studio-custom-model") {
		t.Fatalf("目录未注入自定义模型: %s", text)
	}
	if !strings.Contains(text, "official-gemini") {
		t.Errorf("官方模型被意外丢弃: %s", text)
	}
	// 官方地址必须重写为本地代理，避免宿主绕过 Studio 直连
	if strings.Contains(text, "cloudcode-pa.googleapis.com") {
		t.Errorf("官方地址未重写为本地代理: %s", text)
	}
}

// 上游目录不可用时，只要有自定义模型就必须降级返回 200，保证宿主仍能看到 BYOK 模型。
func TestOfficialCatalogFallbackKeepsCustomModels(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `{"error":{"message":"boom"}}`)
	}))
	defer upstream.Close()
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)

	cfgStore, _, _, srv := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolOpenAIChatCompletions, upstream.URL, "provider-model-1")

	port, err := srv.Start(8432)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer srv.Stop()

	resp, err := postCatalog(port, `{}`)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("降级应返回 200，实际 %d: %s", resp.StatusCode, raw)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("降级响应不是合法 JSON: %v", err)
	}
	response, _ := parsed["response"].(map[string]any)
	if response == nil {
		t.Fatalf("降级响应缺少 response 信封: %s", raw)
	}
	if !strings.Contains(string(raw), "studio-custom-model") {
		t.Errorf("降级目录未包含自定义模型: %s", raw)
	}
}

// 没有自定义模型时不应伪造成功，需透传上游失败。
func TestOfficialCatalogWithoutCustomModelsReturnsError(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"error":{"message":"denied"}}`)
	}))
	defer upstream.Close()
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)

	cfgStore, _, _, srv := newSandboxServer(t)
	// 不配置任何 Provider/变体
	cfg := cfgStore.Get()
	cfg.Providers = nil
	cfg.ProviderModelBindings = nil
	cfg.ModelRouteVariants = nil
	if err := cfgStore.Save(cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	port, err := srv.Start(8433)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer srv.Stop()

	resp, err := postCatalog(port, `{}`)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		t.Errorf("无自定义模型时不应伪造 200")
	}
}
