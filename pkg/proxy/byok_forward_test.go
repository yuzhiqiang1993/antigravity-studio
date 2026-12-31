package proxy_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func strPtr(value string) *string { return &value }

func newSandboxServer(t *testing.T) (*store.ConfigStore, *store.AccountStore, *store.ActivityStore, *proxy.Server) {
	t.Helper()
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("config store: %v", err)
	}
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("account store: %v", err)
	}
	activityStore, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatalf("activity store: %v", err)
	}
	t.Cleanup(func() { _ = activityStore.Close() })
	accountPool := pool.NewAccountPool(accountStore)
	accountPool.SetConfigStore(cfgStore)
	return cfgStore, accountStore, activityStore, proxy.NewServer(cfgStore, accountStore, activityStore, accountPool, store.NewPricingCatalogFromJSON(nil), nil)
}

func startProxy(t *testing.T, server *proxy.Server) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve proxy port: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	actualPort, err := server.Start(port)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	t.Cleanup(func() { _ = server.Stop() })
	return actualPort
}

func proxyURL(port int, path string) string {
	return fmt.Sprintf("http://127.0.0.1:%d%s", port, path)
}

func requestJSON(t *testing.T, method, url, body string, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	raw, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if readErr != nil {
		t.Fatalf("read response: %v", readErr)
	}
	return resp, raw
}

func configureProvider(
	t *testing.T,
	cfgStore *store.ConfigStore,
	protocol model.ProviderProtocol,
	baseURL, providerModel string,
) {
	t.Helper()
	reasoningSupported := true
	outputLimit := int64(32768)
	cfg := cfgStore.Get()
	cfg.Providers = []model.Provider{{
		ID: "provider", Name: "Test Provider", Protocol: protocol,
		BaseURL: baseURL, APIKey: strPtr("test-key"), Enabled: true,
	}}
	cfg.ProviderModelBindings = []model.ProviderModelBinding{{
		BindingID: "binding", ProviderConfigID: "provider", ProviderModelID: providerModel,
		ProviderVendor: "test", DisplayName: "Provider Model", Enabled: true,
		TokenLimits:  model.ModelTokenLimits{OutputTokenLimit: &outputLimit},
		Capabilities: model.ModelCapabilities{Reasoning: model.ReasoningCapability{Supported: &reasoningSupported}},
	}}
	cfg.ModelRouteVariants = []model.ModelRouteVariant{{
		VariantID: "studio-custom-model", BindingID: strPtr("binding"),
		CatalogModelID: "studio-custom-model", RuntimeModelID: "studio-custom-model",
		DisplayName: "Studio Custom Model", Kind: model.ModelVariantDirect, Enabled: true,
	}}
	if err := cfgStore.Save(cfg); err != nil {
		t.Fatalf("save provider config: %v", err)
	}
}

func waitActivity(t *testing.T, activityStore *store.ActivityStore, matches func(model.ActivityLog) bool) model.ActivityLog {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		page, err := activityStore.QueryLogs(1, 20, "", "", 0)
		if err != nil {
			t.Fatalf("query activities: %v", err)
		}
		for _, item := range page.Items {
			if matches(item) {
				return item
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("timed out waiting for activity log")
	return model.ActivityLog{}
}

func TestBYOKRouteResolution(t *testing.T) {
	high, low := model.ReasoningLevelHigh, model.ReasoningLevelLow
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{
			{BindingID: "high-binding", ProviderConfigID: "p", ProviderModelID: "provider-high", Enabled: true},
			{BindingID: "low-binding", ProviderConfigID: "p", ProviderModelID: "provider-low", Enabled: true},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{
				VariantID: "family-tiered", CatalogModelID: "family-tiered", Kind: model.ModelVariantTiered, Enabled: true,
				TierMemberVariantIDs: []string{"family-low", "family-high"},
			},
			{
				VariantID: "family-low", BindingID: strPtr("low-binding"), CatalogModelID: "family-low",
				RuntimeModelID: "family-low-runtime", Kind: model.ModelVariantDirect, Enabled: true,
				ReasoningProfile: &model.ReasoningProfile{Level: &low},
			},
			{
				VariantID: "family-high", BindingID: strPtr("high-binding"), CatalogModelID: "family-high",
				RuntimeModelID: "family-high-runtime", Kind: model.ModelVariantDirect, Enabled: true,
				ReasoningProfile: &model.ReasoningProfile{Level: &high},
			},
			{VariantID: "disabled", BindingID: strPtr("high-binding"), CatalogModelID: "disabled", Enabled: false},
		},
	}

	for _, tc := range []struct {
		name, requested, wantVariant, wantProviderModel string
		wantOK                                          bool
	}{
		{"direct alias and context suffix", "family-high[128k]", "family-high", "provider-high", true},
		{"tier chooses highest routable member", "family-tiered", "family-high", "provider-high", true},
		{"disabled route", "disabled", "", "", false},
		{"unknown route", "missing", "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			route, ok := byok.ResolveBYOKRouteWithIntent(cfg, tc.requested, false)
			if ok != tc.wantOK {
				t.Fatalf("resolved = %v, want %v (route=%+v)", ok, tc.wantOK, route)
			}
			if !ok {
				return
			}
			if route.VariantID != tc.wantVariant || route.ProviderModelID != tc.wantProviderModel {
				t.Fatalf("route = %s/%s, want %s/%s", route.VariantID, route.ProviderModelID, tc.wantVariant, tc.wantProviderModel)
			}
		})
	}
}

func TestBYOKForwardingAndAttribution(t *testing.T) {
	type capturedRequest struct {
		path, auth, model string
	}
	captured := make(chan capturedRequest, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body jsonwire.Object
		_ = json.NewDecoder(r.Body).Decode(&body)
		captured <- capturedRequest{r.URL.Path, r.Header.Get("Authorization"), body.Text("model")}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"model\":\"provider-model-snapshot\",\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":11,\"completion_tokens\":7,\"total_tokens\":18}}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()

	cfgStore, _, activityStore, server := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolOpenAIChatCompletions, upstream.URL, "provider-model")
	port := startProxy(t, server)

	resp, raw := requestJSON(t, http.MethodPost, proxyURL(port, "/v1/chat/completions"),
		`{"model":"studio-custom-model","stream":true,"messages":[{"role":"user","content":"hi"}]}`, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "ok") {
		t.Fatalf("response = %d %s", resp.StatusCode, raw)
	}
	got := <-captured
	if got.path != "/chat/completions" || got.auth != "Bearer test-key" || got.model != "provider-model" {
		t.Fatalf("upstream request = %+v", got)
	}

	activity := waitActivity(t, activityStore, func(item model.ActivityLog) bool {
		return item.StatusCode == http.StatusOK && item.ModelIdentityJSON != nil
	})
	if activity.IsOfficialPassthrough || activity.ProviderName == nil || *activity.ProviderName != "Test Provider" {
		t.Fatalf("BYOK attribution = %+v", activity)
	}
	if activity.TotalTokens == nil || *activity.TotalTokens != 18 {
		t.Fatalf("total tokens = %v, want 18", activity.TotalTokens)
	}
	var identity model.ActivityModelIdentity
	if err := json.Unmarshal([]byte(*activity.ModelIdentityJSON), &identity); err != nil {
		t.Fatalf("decode model identity: %v", err)
	}
	if identity.RequestedModelID == nil || *identity.RequestedModelID != "studio-custom-model" ||
		identity.VariantID == nil || *identity.VariantID != "studio-custom-model" ||
		identity.ProviderModelID == nil || *identity.ProviderModelID != "provider-model" ||
		identity.UpstreamModelID == nil || *identity.UpstreamModelID != got.model ||
		identity.ResponseModelID == nil || *identity.ResponseModelID != "provider-model-snapshot" {
		t.Fatalf("model identity = %+v", identity)
	}
}

func TestCLIGatewayCompressionAndActivity(t *testing.T) {
	const ua = "antigravity/cli/1.5.30 (aidev_client; os_type=darwin; auth_method=gateway)"
	const endpoint = "/v1beta/models/studio-custom-model:streamGenerateContent"
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokens := 1000
		if calls.Add(1) == 1 {
			tokens = 90000
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: "+`{"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":%d,"completion_tokens":1,"prompt_tokens_details":{"cached_tokens":0}}}`+"\n\ndata: [DONE]\n\n", tokens)
	}))
	defer upstream.Close()
	cfg, _, activities, server := newSandboxServer(t)
	configureProvider(t, cfg, model.ProtocolOpenAIChatCompletions, upstream.URL, "provider-model")
	if err := cfg.Update(func(c *model.AppConfig) error {
		window, output := int64(256000), int64(128000)
		b := &c.ProviderModelBindings[0]
		b.TokenLimits = model.ModelTokenLimits{ContextWindow: &window, InputTokenLimit: &window, OutputTokenLimit: &output}
		b.CompressionPolicy = &model.ModelCompressionPolicy{Enabled: true, MaxTokenLimit: 90000, MaxOutputTokens: 16384, TokenThreshold: 50000}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	port := startProxy(t, server)
	for client, want := range map[string]int{ua: 218000, "other": 256000} {
		_, raw := requestJSON(t, http.MethodGet, proxyURL(port, "/v1beta/models"), "", map[string]string{"User-Agent": client})
		var got struct {
			Models []struct{ InputTokenLimit, OutputTokenLimit, ContextWindow int }
		}
		if json.Unmarshal(raw, &got) != nil || len(got.Models) != 1 || got.Models[0].InputTokenLimit != want ||
			got.Models[0].OutputTokenLimit != 128000 || got.Models[0].ContextWindow != 256000 {
			t.Fatalf("model limits for %q: %+v", client, got)
		}
	}
	const summary = "You have been working on the task ... Write a continuation summary. Wrap your response in <summary></summary> tags."
	for _, prompt := range []string{"<USER_REQUEST>" + summary + "</USER_REQUEST>", summary, "<CONTEXT_SUMMARY>ok</CONTEXT_SUMMARY>"} {
		body := fmt.Sprintf(`{"session_id":"gateway-session","contents":[{"role":"user","parts":[{"text":%q}]}]}`, prompt)
		resp, raw := requestJSON(t, http.MethodPost, proxyURL(port, endpoint), body, map[string]string{"User-Agent": ua})
		if resp.StatusCode != http.StatusOK || strings.Contains(string(raw), "[DONE]") || !strings.Contains(string(raw), "finishReason") {
			t.Fatalf("CLI expects only Gemini JSON frames: %d %s", resp.StatusCode, raw)
		}
	}
	row := waitActivity(t, activities, func(l model.ActivityLog) bool {
		return l.StatusCode == 200 && l.CompressionState != nil && *l.CompressionState == "compressed"
	})
	if row.ExtraMetadataJSON == nil || row.CacheReadTokens == nil || *row.CacheReadTokens != 0 {
		t.Fatalf("missing metrics: %+v", row)
	}
	meta := *row.ExtraMetadataJSON
	for _, field := range []string{`"context_limit":90000`, `"compression_before_tokens":90000`, `"compression_after_tokens":1000`, `"compression_before_estimated":true`, `"reset_reason":"history_reset"`} {
		if !strings.Contains(meta, field) {
			t.Fatalf("missing %s in %s", field, meta)
		}
	}
}

func TestBYOKPendingActivityHasRequestIdentity(t *testing.T) {
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
	}))
	defer upstream.Close()
	cfgStore, _, activityStore, server := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolOpenAIChatCompletions, upstream.URL, "provider-model")
	port := startProxy(t, server)
	result := make(chan error, 1)
	go func() {
		resp, err := http.Post(proxyURL(port, "/v1/chat/completions"), "application/json",
			strings.NewReader(`{"model":"studio-custom-model","messages":[{"role":"user","content":"hi"}]}`))
		if err == nil {
			defer resp.Body.Close()
			_, err = io.Copy(io.Discard, resp.Body)
		}
		result <- err
	}()
	released := false
	defer func() {
		if !released {
			close(release)
		}
	}()
	pending := waitActivity(t, activityStore, func(item model.ActivityLog) bool {
		return item.StatusCode == 0 && item.ModelID != nil && *item.ModelID == "studio-custom-model"
	})
	if pending.Path != "/v1/chat/completions" || pending.IsOfficialPassthrough ||
		pending.ProviderName == nil || *pending.ProviderName != "Test Provider" || pending.ModelIdentityJSON == nil {
		t.Fatalf("pending attribution = %+v", pending)
	}
	var identity model.ActivityModelIdentity
	if err := json.Unmarshal([]byte(*pending.ModelIdentityJSON), &identity); err != nil ||
		identity.DisplayName == nil || *identity.DisplayName != "Studio Custom Model" || identity.ResponseModelID != nil {
		t.Fatalf("pending identity = %+v, err = %v", identity, err)
	}
	close(release)
	released = true
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("BYOK request did not complete")
	}
}

func TestBYOKFirstTokenUsesHandlerStart(t *testing.T) {
	const headerDelay = 180 * time.Millisecond
	for _, tc := range []struct {
		name, path, body string
		stream, empty    bool
	}{
		{"passthrough stream", "/v1/chat/completions", `{"model":"studio-custom-model","stream":true,"messages":[{"role":"user","content":"hi"}]}`, true, false},
		{"converted stream", "/v1beta/models/studio-custom-model:streamGenerateContent", `{"model":"studio-custom-model","contents":[{"role":"user","parts":[{"text":"hi"}]}]}`, true, false},
		{"metadata-only stream", "/v1/chat/completions", `{"model":"studio-custom-model","stream":true,"messages":[{"role":"user","content":"hi"}]}`, true, true},
		{"non-stream", "/v1/chat/completions", `{"model":"studio-custom-model","messages":[{"role":"user","content":"hi"}]}`, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				timer := time.NewTimer(headerDelay)
				defer timer.Stop()
				select {
				case <-timer.C:
				case <-r.Context().Done():
					return
				}
				if tc.stream {
					w.Header().Set("Content-Type", "text/event-stream")
					if tc.empty {
						_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{}}]}\n\ndata: [DONE]\n\n")
					} else {
						_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\ndata: {\"choices\":[{\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
					}
				} else {
					w.Header().Set("Content-Type", "application/json")
					_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
				}
			}))
			defer upstream.Close()

			cfgStore, _, activityStore, server := newSandboxServer(t)
			configureProvider(t, cfgStore, model.ProtocolOpenAIChatCompletions, upstream.URL, "provider-model")
			port := startProxy(t, server)
			resp, raw := requestJSON(t, http.MethodPost, proxyURL(port, tc.path), tc.body, nil)
			if resp.StatusCode != http.StatusOK || (!tc.empty && !strings.Contains(string(raw), "ok")) {
				t.Fatalf("response = %d %s", resp.StatusCode, raw)
			}
			activity := waitActivity(t, activityStore, func(item model.ActivityLog) bool {
				return item.Path == tc.path && item.StatusCode == http.StatusOK
			})
			if tc.stream && !tc.empty {
				if activity.FirstTokenMs == nil {
					t.Fatal("stream first token missing")
				}
				if *activity.FirstTokenMs < headerDelay.Milliseconds()-40 || activity.LastTokenMs == nil ||
					*activity.LastTokenMs < *activity.FirstTokenMs || *activity.FirstTokenMs > activity.DurationMs {
					t.Fatalf("first/last/duration = %d/%v/%d ms", *activity.FirstTokenMs, activity.LastTokenMs, activity.DurationMs)
				}
			} else if activity.FirstTokenMs != nil {
				t.Fatalf("unobserved first token = %d ms, want nil", *activity.FirstTokenMs)
			}
		})
	}
}

func TestConvertedEmptyToolMetadataDoesNotStartTTFT(t *testing.T) {
	metadata := "data: " + `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1"}]}}]}` + "\n\n"
	var metadataChunks int
	metadataMetrics, _ := sse.ConvertStreamWithStart(httptest.NewRecorder(), strings.NewReader(metadata), model.ProtocolOpenAIChatCompletions,
		codec.DownstreamGemini, false, "studio-custom-model", time.Now().Add(-200*time.Millisecond), func(_ int, _ bool) { metadataChunks++ })
	if metadataChunks != 0 || metadataMetrics.FirstTokenMs != 0 {
		t.Fatalf("metadata-only first token = %d, callbacks = %d", metadataMetrics.FirstTokenMs, metadataChunks)
	}
	stream := metadata +
		"data: " + `{"choices":[{"delta":{"content":"ok"}}]}` + "\n\n" +
		"data: " + `{"choices":[{"finish_reason":"stop"}]}` + "\n\ndata: [DONE]\n\n"
	var firstChunks int
	start := time.Now().Add(-200 * time.Millisecond)
	metrics, err := sse.ConvertStreamWithStart(httptest.NewRecorder(), strings.NewReader(stream), model.ProtocolOpenAIChatCompletions,
		codec.DownstreamGemini, false, "studio-custom-model", start, func(_ int, isFirst bool) {
			if isFirst {
				firstChunks++
			}
		})
	if err != nil || firstChunks != 1 || metrics.FirstTokenMs < 190 {
		t.Fatalf("empty tool metadata recorded as first token: metrics=%+v firstChunks=%d err=%v", metrics, firstChunks, err)
	}
}

func TestOfficialForwardingRelayAndAttribution(t *testing.T) {
	type attempt struct{ path, auth string }
	attempts := make(chan attempt, 2)
	var count atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts <- attempt{r.URL.Path, r.Header.Get("Authorization")}
		if count.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":{"message":"rate limited"}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"modelVersion\":\"gemini-2.5-pro\",\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"relayed\"}]}}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"usageMetadata\":{\"promptTokenCount\":3,\"candidatesTokenCount\":5,\"totalTokenCount\":8}}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)

	cfgStore, accountStore, activityStore, server := newSandboxServer(t)
	expires := time.Now().Add(time.Hour).Unix()
	accounts := []model.AccountInfo{
		{ID: "primary", IsActive: true, Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: "primary@example.com"}, Tokens: model.OAuthTokens{AccessToken: "primary-token", ExpiryTimestamp: expires}},
		{ID: "backup", Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: "backup@example.com"}, Tokens: model.OAuthTokens{AccessToken: "backup-token", ExpiryTimestamp: expires}},
	}
	if err := accountStore.SaveAccounts(accounts); err != nil {
		t.Fatalf("save accounts: %v", err)
	}
	if err := accountStore.SetActiveAccountID("primary"); err != nil {
		t.Fatalf("set active account: %v", err)
	}
	family := "gemini"
	reset := time.Now().Add(time.Hour).Unix()
	for index, account := range accounts {
		percentage := 80 + index*10
		err := accountStore.SaveQuotaSnapshot(account.ID, model.AccountQuotaSnapshot{
			AccountID: account.ID, FetchedAt: time.Now().UnixMilli(),
			Models: []model.ModelQuotaInfo{
				{ID: "gemini-2.5-pro", Family: &family, Window: model.QuotaWindowUnknown},
				{ID: "gemini-weekly", Family: &family, Window: model.QuotaWindowWeekly, Percentage: percentage, RemainingFraction: float64(percentage) / 100, ResetTimeEpochSeconds: &reset},
				{ID: "gemini-5h", Family: &family, Window: model.QuotaWindowFiveHour, Percentage: percentage, RemainingFraction: float64(percentage) / 100, ResetTimeEpochSeconds: &reset},
			},
		})
		if err != nil {
			t.Fatalf("save quota for %s: %v", account.ID, err)
		}
	}
	cfg := cfgStore.Get()
	cfg.AccountPoolRelayConfig = model.AccountPoolRelayConfig{Enabled: true, Strategy: model.StrategyFailoverRelay, CandidateMinPercent: 0}
	if err := cfgStore.Save(cfg); err != nil {
		t.Fatalf("save relay config: %v", err)
	}
	port := startProxy(t, server)

	resp, raw := requestJSON(t, http.MethodPost,
		proxyURL(port, "/v1internal/project/v1/models/gemini-2.5-pro:streamGenerateContent"),
		`{"model":"gemini-2.5-pro","contents":[{"role":"user","parts":[{"text":"hi"}]}]}`, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "relayed") {
		t.Fatalf("response = %d %s", resp.StatusCode, raw)
	}
	first, second := <-attempts, <-attempts
	if first.auth != "Bearer primary-token" || second.auth != "Bearer backup-token" {
		t.Fatalf("auth attempts = [%s, %s]", first.auth, second.auth)
	}
	if !strings.Contains(first.path, "streamGenerateContent") || first.path != second.path {
		t.Fatalf("upstream paths = [%s, %s]", first.path, second.path)
	}

	activity := waitActivity(t, activityStore, func(item model.ActivityLog) bool {
		return item.IsOfficialPassthrough && item.StatusCode == http.StatusOK && item.RoutedAccountID != nil && *item.RoutedAccountID == "backup"
	})
	if !activity.IsRelayed || activity.RoutedAccountEmail == nil || *activity.RoutedAccountEmail != "backup@example.com" {
		t.Fatalf("official attribution = %+v", activity)
	}
	if activity.HostAccountEmail == nil || *activity.HostAccountEmail != "primary@example.com" {
		t.Fatalf("host account = %v, want primary@example.com", activity.HostAccountEmail)
	}
	if activity.RoutingStrategy == nil || *activity.RoutingStrategy != string(model.StrategyFailoverRelay) {
		t.Fatalf("routing strategy = %v", activity.RoutingStrategy)
	}
	var meta struct {
		Trace model.ActivityTrace `json:"request_trace"`
	}
	if activity.ExtraMetadataJSON == nil || json.Unmarshal([]byte(*activity.ExtraMetadataJSON), &meta) != nil || len(meta.Trace.Attempts) != 2 {
		t.Fatalf("missing relay trace: %+v", meta.Trace)
	}
	steps := meta.Trace.Attempts
	if steps[0].Status != 429 || steps[0].AccountID != "primary" || steps[1].Status != 200 || steps[1].AccountID != "backup" || steps[1].StartMs < steps[0].StartMs+steps[0].WaitMs || meta.Trace.SelectionMs == nil {
		t.Fatalf("incorrect relay trace: %+v", meta.Trace)
	}
	if activity.TotalTokens == nil || *activity.TotalTokens != 8 {
		t.Fatalf("total tokens = %v, want 8", activity.TotalTokens)
	}
}

func TestProxyServerRestartReopensInFlightRegistry(t *testing.T) {
	_, _, _, server := newSandboxServer(t)
	port := startProxy(t, server)

	if err := server.Stop(); err != nil {
		t.Fatalf("stop proxy: %v", err)
	}
	if _, err := server.Start(port); err != nil {
		t.Fatalf("restart proxy: %v", err)
	}

	reg := server.GetInFlightRegistry()
	reqID := reg.RegisterSessionWithParams(inflight.RegisterSessionParams{
		SessionID:  "sess-after-restart",
		Host:       "app",
		Email:      "user@example.com",
		ModelName:  "gemini-4-neon-xhigh",
		IsOfficial: true,
	})
	if got := reg.GetActiveSessions(); len(got) != 1 {
		t.Fatalf("expected 1 active session after restart, got %+v", got)
	}
	reg.CompleteSession(reqID, 12)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(reg.GetActiveSessions()) == 0 {
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatalf("retired session leaked after proxy restart: %+v", reg.GetActiveSessions())
}

func TestBYOKFastIsSelectedPerRequest(t *testing.T) {
	for _, protocol := range []string{model.ProtocolOpenAIChatCompletions, model.ProtocolOpenAIResponses} {
		t.Run(protocol, func(t *testing.T) {
			responses := protocol == model.ProtocolOpenAIResponses
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				var body jsonwire.Object
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				effort := body.Text("reasoning_effort")
				if responses {
					effort = body.Object("reasoning").Text("effort")
				}
				if effort != "high" || body.Text("model") != "gpt-5.4" || r.Header.Get("OpenAI-Service-Tier") != "" || body.Present("extra_body") {
					t.Errorf("wrong GPT request on call %d: %+v", n, body)
				}
				if (n == 1 && body.Present("service_tier")) || (n > 1 && body.Text("service_tier") != "priority") {
					t.Errorf("unexpected service tier on call %d: %v", n, body["service_tier"])
				}
				w.Header().Set("Content-Type", "application/json")
				switch n {
				case 2:
					http.Error(w, `{"error":{"message":"Unsupported parameter: temperature"}}`, 400)
				case 4:
					w.Header().Set("Content-Type", "text/event-stream")
					if responses {
						io.WriteString(w, `data: {"type":"response.created","response":{"id":"resp_1","service_tier":"priority"}}`+"\n\n")
						io.WriteString(w, `data: {"type":"response.output_text.delta","delta":"ok"}`+"\n\n")
						io.WriteString(w, `data: {"type":"response.completed","response":{"id":"resp_1","status":"completed","service_tier":"default"}}`+"\n\n")
					} else {
						io.WriteString(w, `data: {"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}],"service_tier":"fast"}`+"\n\ndata: [DONE]\n\n")
					}
				case 5:
					http.Error(w, `{"error":{"message":"Unsupported parameter: service_tier"}}`, 400)
				default:
					tier := ""
					if n == 3 {
						tier = `"service_tier":"priority",`
					}
					fmt.Fprintf(w, `{%s"model":"gpt-5.4","usage":{"input_tokens":1,"output_tokens":1}}`, tier)
				}
			}))
			defer upstream.Close()

			cfgStore, _, logs, server := newSandboxServer(t)
			provider := model.Provider{ID: "p", Name: "Test", Protocol: protocol, BaseURL: upstream.URL, Enabled: true}
			binding := model.ProviderModelBinding{
				BindingID: "gpt", ProviderModelID: "gpt-5.4", Enabled: true, ShowFast: true,
				Capabilities: model.ModelCapabilities{Reasoning: model.ReasoningCapability{Levels: map[string]jsonwire.Value{"high": `{"kind":"effort","value":"high"}`}}},
			}
			save := func(show bool) {
				t.Helper()
				binding.ShowFast = show
				if err := cfgStore.Update(func(cfg *model.AppConfig) error {
					cfg.Providers = []model.Provider{provider}
					sync, err := catalog.SynchronizeProviderModels(cfg, provider, []model.ProviderModelBinding{binding})
					if err != nil {
						return err
					}
					cfg.ProviderModelBindings, cfg.ModelRouteVariants = sync.ProviderModelBindings, sync.ModelRouteVariants
					cfg.CustomRuntimeModelSlots = sync.CustomRuntimeModelSlots
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			}
			save(true)
			cfg := cfgStore.Get()
			ordinary, fast := cfg.ModelRouteVariants[0], cfg.ModelRouteVariants[1]
			port := startProxy(t, server)
			path, body := "/v1/chat/completions", `{"model":%q,"temperature":0.2,"messages":[{"role":"user","content":"hi"}]}`
			if responses {
				path, body = "/v1/responses", `{"model":%q,"temperature":0.2,"input":"hi"}`
			}
			send := func(path, json string, headers map[string]string, status int, expected int32) {
				t.Helper()
				resp, raw := requestJSON(t, http.MethodPost, proxyURL(port, path), json, headers)
				if resp.StatusCode != status || calls.Load() != expected {
					t.Fatalf("status=%d upstream calls=%d, body=%s", resp.StatusCode, calls.Load(), raw)
				}
			}
			checkTier := func(id, want string) {
				t.Helper()
				waitActivity(t, logs, func(row model.ActivityLog) bool {
					var m model.ActivityModelIdentity
					return row.StatusCode == 200 && row.ModelIdentityJSON != nil && json.Unmarshal([]byte(*row.ModelIdentityJSON), &m) == nil &&
						m.RequestedModelID != nil && *m.RequestedModelID == id && m.RequestedServiceTier == "priority" && m.ResponseServiceTier == want
				})
			}
			send(path, fmt.Sprintf(body, ordinary.CatalogModelID), nil, 200, 1)
			fastBody := strings.Replace(body, `"temperature"`, `"extra_body":{"service_tier":"fast"},"temperature"`, 1)
			send(path, fmt.Sprintf(fastBody, fast.RuntimeModelID), map[string]string{"OpenAI-Service-Tier": "fast"}, 200, 3)
			checkTier(fast.RuntimeModelID, "priority")
			group := model.CatalogFamilyBase(fast) + "-tiered"
			envelope := fmt.Sprintf(`{"model":%q,"request":{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}}`, group)
			send("/v1internal:streamGenerateContent", envelope, nil, 200, 4)
			if responses {
				checkTier(group, "default")
			} else {
				checkTier(group, "fast")
			}
			send(path, fmt.Sprintf(body, fast.CatalogModelID), nil, 400, 5)
			send(path, fmt.Sprintf(body, fast.CatalogModelID), map[string]string{"OpenAI-Service-Tier": "default"}, 400, 5)
			send(path, fmt.Sprintf(`{"model":%q,"extra_body":{"service_tier":"flex"}}`, fast.CatalogModelID), nil, 400, 5)
			send(path, fmt.Sprintf(body, fast.CatalogModelID), nil, 200, 6)
			checkTier(fast.CatalogModelID, "")
			save(false)
			if _, ok := byok.ResolveBYOKRouteWithIntent(cfgStore.Get(), fast.RuntimeModelID, false); ok {
				t.Fatal("disabled Fast slot still resolves")
			}
		})
	}
}
