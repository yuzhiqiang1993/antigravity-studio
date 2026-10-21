package proxy_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// budgetFixture 组装一套带输入上限的 OpenAI BYOK 配置。
func budgetFixture(t *testing.T, upstreamURL string, limit int64, source model.TokenLimitSource) (*store.ConfigStore, func() (int, error), func() error) {
	t.Helper()
	cfgStore, _, _, srv := newSandboxServer(t)
	cfg := cfgStore.Get()
	cfg.Providers = []model.Provider{{
		ID: "p", Name: "OpenAI", Protocol: model.ProtocolOpenAIChatCompletions,
		BaseURL: upstreamURL, APIKey: strPtr("k"), Enabled: true,
	}}
	cfg.ProviderModelBindings = []model.ProviderModelBinding{{
		BindingID: "b", ProviderConfigID: "p", ProviderModelID: "gpt-4o", Enabled: true,
		TokenLimits: model.ModelTokenLimits{
			InputTokenLimit: &limit, InputTokenLimitSource: source,
		},
		Tokenizer: map[string]any{"encoding": "cl100k_base"},
	}}
	cfg.ModelRouteVariants = []model.ModelRouteVariant{{
		VariantID: "m", BindingID: strPtr("b"), CatalogModelID: "m",
		RuntimeModelID: "m", Enabled: true,
	}}
	if err := cfgStore.Save(cfg); err != nil {
		t.Fatalf("save: %v", err)
	}
	return cfgStore,
		func() (int, error) { return srv.Start(8490) },
		func() error { return srv.Stop() }
}

// 端到端：超限请求必须在到达上游前被 400 拒绝。
func TestInputTokenBudgetEndToEndRejectsBeforeUpstream(t *testing.T) {
	upstreamHit := false
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHit = true
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {}\n\n")
	}))
	defer upstream.Close()

	_, start, stop := budgetFixture(t, upstream.URL, 64, model.TokenLimitSourceCatalog)
	port, err := start()
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer stop()

	huge := strings.Repeat("x", 4000)
	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/v1/chat/completions", port),
		"application/json",
		strings.NewReader(`{"model":"m","messages":[{"role":"user","content":"`+huge+`"}]}`),
	)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want 400; body=%s", resp.StatusCode, string(body))
	}
	if upstreamHit {
		t.Error("超限请求不得到达上游")
	}
	if !strings.Contains(string(body), "Token") {
		t.Errorf("错误信息应说明 Token 预检: %s", string(body))
	}
}

// 端到端：来源非白名单时必须放行，不得误伤。
func TestInputTokenBudgetEndToEndAllowsNonWhitelistedSource(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()

	_, start, stop := budgetFixture(t, upstream.URL, 8, model.TokenLimitSourceEstimated)
	port, err := start()
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer stop()

	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/v1/chat/completions", port),
		"application/json",
		strings.NewReader(`{"model":"m","messages":[{"role":"user","content":"`+strings.Repeat("y", 4000)+`"}]}`),
	)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("非白名单来源必须放行，status = %d", resp.StatusCode)
	}
}
