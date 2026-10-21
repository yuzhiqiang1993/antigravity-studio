package proxy_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func strPtr(s string) *string { return &s }

// 真实 BYOK 转发端到端验证：路由解析 -> URL 组装 -> 鉴权注入 -> 模型改写 -> 流式透传 -> 日志落库
func TestBYOKRealForwardEndToEnd(t *testing.T) {
	var gotPath, gotAuth, gotModel string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel, _ = body["model"].(string)

		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"model\":\"provider-model-1\",\"choices\":[{\"delta\":{\"content\":\"real upstream payload\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"usage\":{\"prompt_tokens\":11,\"completion_tokens\":7,\"total_tokens\":18}}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()

	cfgStore, _, actStore, srv := newSandboxServer(t)

	apiKey := "sk-live-verify-key"
	cfg := cfgStore.Get()
	cfg.Providers = []model.Provider{{
		ID: "prov-1", Name: "Verify Provider",
		Protocol: model.ProtocolOpenAIChatCompletions,
		BaseURL:  upstream.URL,
		APIKey:   strPtr(apiKey),
		Enabled:  true,
	}}
	cfg.ProviderModelBindings = []model.ProviderModelBinding{{
		BindingID: "bind-1", ProviderConfigID: "prov-1",
		ProviderModelID: "provider-model-1", ProviderVendor: "verify",
		DisplayName: "Verify Model", Enabled: true,
	}}
	cfg.ModelRouteVariants = []model.ModelRouteVariant{{
		VariantID: "studio-custom-model", BindingID: strPtr("bind-1"),
		CatalogModelID: "studio-custom-model", RuntimeModelID: "studio-custom-model",
		DisplayName: "Studio Custom Model", Kind: model.ModelVariantDirect, Enabled: true,
	}}
	if err := cfgStore.Save(cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	port, err := srv.Start(8390)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer srv.Stop()

	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/v1/chat/completions", port),
		"application/json",
		strings.NewReader(`{"model":"studio-custom-model","stream":true,"messages":[{"role":"user","content":"hi"}]}`),
	)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, string(raw))
	}
	if gotPath != "/chat/completions" {
		t.Errorf("upstream path = %q, want /chat/completions", gotPath)
	}
	if gotAuth != "Bearer "+apiKey {
		t.Errorf("upstream auth = %q, want Bearer <apiKey>", gotAuth)
	}
	if gotModel != "provider-model-1" {
		t.Errorf("upstream model = %q, want provider-model-1 (body rewrite)", gotModel)
	}
	if !strings.Contains(string(raw), "real upstream payload") {
		t.Errorf("upstream SSE not relayed to client: %s", string(raw))
	}

	// 校验真实日志落库：状态码 / 模型 / Token 全部来自真实链路
	// ActivityStore 采用 500ms 批量异步刷盘，这里等待其完成真实写入
	var page model.ActivityLogPage
	for attempt := 0; attempt < 20; attempt++ {
		page, err = actStore.QueryLogs(1, 10, "", "", 0)
		if err == nil && page.Total > 0 && page.Items[0].StatusCode == http.StatusOK {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("query logs: %v", err)
	}
	if page.Total < 1 {
		t.Fatalf("no activity log persisted, total=%d", page.Total)
	}
	log := page.Items[0]
	if log.StatusCode != http.StatusOK {
		t.Errorf("log status = %d", log.StatusCode)
	}
	if log.ModelID == nil || *log.ModelID != "studio-custom-model" {
		t.Errorf("log model = %v", log.ModelID)
	}
	if log.TotalTokens == nil || *log.TotalTokens != 18 {
		t.Errorf("log total tokens = %v, want 18 (upstream usage)", log.TotalTokens)
	}
	if log.IsOfficialPassthrough {
		t.Error("BYOK log should not be marked as official passthrough")
	}
}

func TestBYOKTransportFailureIsAttributedToTransport(t *testing.T) {
	cfgStore, _, actStore, srv := newSandboxServer(t)
	cfg := cfgStore.Get()
	cfg.Providers = []model.Provider{{
		ID: "prov-transport", Name: "Transport Test",
		Protocol: model.ProtocolOpenAIChatCompletions,
		BaseURL:  "http://127.0.0.1:1",
		Enabled:  true,
	}}
	cfg.ProviderModelBindings = []model.ProviderModelBinding{{
		BindingID: "bind-transport", ProviderConfigID: "prov-transport",
		ProviderModelID: "test-model", Enabled: true,
	}}
	cfg.ModelRouteVariants = []model.ModelRouteVariant{{
		VariantID: "transport-model", BindingID: strPtr("bind-transport"),
		CatalogModelID: "transport-model", RuntimeModelID: "transport-model",
		Kind: model.ModelVariantDirect, Enabled: true,
	}}
	if err := cfgStore.Save(cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	port, err := srv.Start(0)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer srv.Stop()

	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/v1/chat/completions", port),
		"application/json",
		strings.NewReader(`{"model":"transport-model","messages":[{"role":"user","content":"test"}]}`),
	)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadGateway)
	}

	var page model.ActivityLogPage
	for attempt := 0; attempt < 20; attempt++ {
		page, err = actStore.QueryLogs(1, 10, "", "", 0)
		if err == nil && page.Total > 0 && page.Items[0].ErrorSource != nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("query logs: %v", err)
	}
	if page.Total == 0 || page.Items[0].ErrorSource == nil {
		t.Fatal("transport failure activity log was not persisted")
	}
	if got := *page.Items[0].ErrorSource; got != "UPSTREAM_TRANSPORT" {
		t.Fatalf("error source = %q, want UPSTREAM_TRANSPORT", got)
	}
	if page.Items[0].ErrorMessage == nil || !strings.Contains(*page.Items[0].ErrorMessage, "上游服务不可达") {
		t.Fatalf("error message = %v, want upstream transport error", page.Items[0].ErrorMessage)
	}
}

func newSandboxServer(t *testing.T) (*store.ConfigStore, *store.AccountStore, *store.ActivityStore, *proxy.Server) {
	t.Helper()
	root := t.TempDir()
	paths := store.NewAppDataPaths(root)
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("config store: %v", err)
	}
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("account store: %v", err)
	}
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("activity store: %v", err)
	}
	t.Cleanup(func() { _ = actStore.Close() })
	accPool := pool.NewAccountPool(accStore)
	accPool.SetConfigStore(cfgStore)
	return cfgStore, accStore, actStore, proxy.NewServer(cfgStore, accStore, actStore, accPool, nil)
}

// 验证官方透传的真实 429 切号接力：首个账号被限流后应切换至备用账号并成功
func TestOfficialPassthrough429Relay(t *testing.T) {
	var seenAuth []string
	attempt := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempt++
		seenAuth = append(seenAuth, r.Header.Get("Authorization"))
		if attempt == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":{"message":"rate limited"}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"relay succeeded\"}]}}]}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()

	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)

	cfgStore, accStore, actStore, srv := newSandboxServer(t)
	_ = actStore

	// 两个真实账号：主号（会被 429）与备用号（接力成功）
	if err := accStore.SaveAccounts([]model.AccountInfo{
		{
			ID: "acc-primary", IsActive: true, Status: model.AccountStatusActive,
			Profile: model.AccountProfile{Email: "primary@example.com"},
			Tokens:  model.OAuthTokens{AccessToken: "token-primary"},
		},
		{
			ID: "acc-backup", Status: model.AccountStatusActive,
			Profile: model.AccountProfile{Email: "backup@example.com"},
			Tokens:  model.OAuthTokens{AccessToken: "token-backup"},
		},
	}); err != nil {
		t.Fatalf("save accounts: %v", err)
	}
	if err := accStore.SetActiveAccountID("acc-primary"); err != nil {
		t.Fatalf("set active account: %v", err)
	}

	reset := time.Now().Add(24 * time.Hour).Unix()
	gemini := "gemini"
	_ = accStore.SaveQuotaSnapshot("acc-primary", model.AccountQuotaSnapshot{
		AccountID: "acc-primary",
		FetchedAt: time.Now().UnixMilli(),
		Models: []model.ModelQuotaInfo{
			{
				ID: "gemini-weekly", Family: &gemini, Window: model.QuotaWindowWeekly,
				Percentage: 80, RemainingFraction: 0.8, ResetTimeEpochSeconds: &reset,
			},
			{
				ID: "gemini-5h", Family: &gemini, Window: model.QuotaWindowFiveHour,
				Percentage: 80, RemainingFraction: 0.8, ResetTimeEpochSeconds: &reset,
			},
		},
	})
	_ = accStore.SaveQuotaSnapshot("acc-backup", model.AccountQuotaSnapshot{
		AccountID: "acc-backup",
		FetchedAt: time.Now().UnixMilli(),
		Models: []model.ModelQuotaInfo{
			{
				ID: "gemini-weekly", Family: &gemini, Window: model.QuotaWindowWeekly,
				Percentage: 90, RemainingFraction: 0.9, ResetTimeEpochSeconds: &reset,
			},
			{
				ID: "gemini-5h", Family: &gemini, Window: model.QuotaWindowFiveHour,
				Percentage: 90, RemainingFraction: 0.9, ResetTimeEpochSeconds: &reset,
			},
		},
	})

	cfg := cfgStore.Get()
	cfg.AccountPoolRelayConfig = model.AccountPoolRelayConfig{
		Enabled: true, Strategy: model.StrategyFailoverRelay, CandidateMinPercent: 0,
	}
	if err := cfgStore.Save(cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	port, err := srv.Start(8391)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer srv.Stop()

	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/v1internal/abc123/v1/models/gemini-2.5-pro:streamGenerateContent", port),
		"application/json",
		strings.NewReader(`{"model":"gemini-2.5-pro","contents":[]}`),
	)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body=%s", resp.StatusCode, string(raw))
	}
	if !strings.Contains(string(raw), "relay succeeded") {
		t.Errorf("expected relay to succeed on backup account, got: %s", string(raw))
	}
	if len(seenAuth) < 2 {
		t.Fatalf("expected at least 2 upstream attempts (429 then relay), got %d", len(seenAuth))
	}
	if seenAuth[0] != "Bearer token-primary" {
		t.Errorf("first attempt auth = %q, want primary token", seenAuth[0])
	}
	if seenAuth[1] != "Bearer token-backup" {
		t.Errorf("second attempt auth = %q, want backup token (real relay)", seenAuth[1])
	}
}

// 控制面请求（loadCodeAssist）不得走号池轮询切号：必须沿用宿主自带的合法 Token，
// 否则宿主重启后会因为收到池内过期账号凭据返回 401 而被踢回登录页。
func TestOfficialPassthroughControlPlaneKeepsHostToken(t *testing.T) {
	var seenAuth []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = append(seenAuth, r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-1"}`)
	}))
	defer upstream.Close()

	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)

	cfgStore, accStore, _, srv := newSandboxServer(t)

	// 池内包含多个账号：若控制面被误判为生成请求，SelectAccountWithContext 会改判为其它账号
	if err := accStore.SaveAccounts([]model.AccountInfo{
		{
			ID: "acc-host", IsActive: true, Status: model.AccountStatusActive,
			Profile: model.AccountProfile{Email: "host@example.com"},
			Tokens:  model.OAuthTokens{AccessToken: "token-host-live"},
		},
		{
			ID: "acc-relay", Status: model.AccountStatusActive,
			Profile: model.AccountProfile{Email: "relay@example.com"},
			Tokens:  model.OAuthTokens{AccessToken: "token-relay-expired"},
		},
	}); err != nil {
		t.Fatalf("save accounts: %v", err)
	}
	if err := accStore.SetActiveAccountID("acc-relay"); err != nil {
		t.Fatalf("set active account: %v", err)
	}
	cfg := cfgStore.Get()
	cfg.AccountPoolRelayConfig = model.AccountPoolRelayConfig{
		Enabled: true, Strategy: model.StrategyFailoverRelay, CandidateMinPercent: 0,
	}
	if err := cfgStore.Save(cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	port, err := srv.Start(8392)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer srv.Stop()

	req, err := http.NewRequest(
		http.MethodPost,
		fmt.Sprintf("http://127.0.0.1:%d/v1internal/abc123/v1internal:loadCodeAssist", port),
		strings.NewReader(`{"metadata":{"ideType":"ANTIGRAVITY"}}`),
	)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	// 宿主持有自身合法凭据：代理必须原样放行
	req.Header.Set("Authorization", "Bearer token-host-live")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body=%s", resp.StatusCode, string(raw))
	}
	if len(seenAuth) != 1 {
		t.Fatalf("expected exactly 1 upstream attempt, got %d (%v)", len(seenAuth), seenAuth)
	}
	if seenAuth[0] != "Bearer token-host-live" {
		t.Errorf("control plane auth = %q, want host token preserved", seenAuth[0])
	}
}
