package proxy_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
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
	activityStore, err := store.NewActivityStore(paths)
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
			route, ok := proxy.ResolveBYOKRoute(cfg, tc.requested)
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

func TestBYOKPromptOptimizeSingleActivity(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		usage     string
		wantTotal int
		wantCost  bool
		developer bool
	}{
		{"success", 200, `,"usage":{"prompt_tokens":11,"completion_tokens":7,"total_tokens":18}`, 18, true, false},
		{"missing usage", 200, "", -1, false, false},
		{"empty usage", 200, `,"usage":{}`, -1, false, false},
		{"total only", 200, `,"usage":{"total_tokens":18}`, 18, false, false},
		{"explicit zero", 200, `,"usage":{"prompt_tokens":0,"completion_tokens":0,"total_tokens":0}`, 0, true, false},
		{"error", 429, "", -1, false, false},
		{"developer error", 429, "", -1, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			status := tc.status
			const privateError = "private-optimize-prompt secret-test-key"
			logFile, err := os.CreateTemp(t.TempDir(), "proxy-log")
			if err != nil {
				t.Fatal(err)
			}
			defer logFile.Close()
			previousOutput := log.Writer()
			log.SetOutput(logFile)
			defer log.SetOutput(previousOutput)
			captured := make(chan http.Header, 1)
			release := make(chan struct{})
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				captured <- r.Header.Clone()
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				if status != http.StatusOK {
					_, _ = io.WriteString(w, `{"error":{"message":"`+privateError+`"}}`)
					return
				}
				_, _ = io.WriteString(w, `{"model":"provider-model","choices":[{"message":{"role":"assistant","content":"optimized prompt"},"finish_reason":"stop"}]`+tc.usage+`}`)
			}))
			defer upstream.Close()
			var releaseOnce sync.Once
			defer releaseOnce.Do(func() { close(release) })
			cfgStore, _, activityStore, server := newSandboxServer(t)
			configureProvider(t, cfgStore, model.ProtocolOpenAIChatCompletions, upstream.URL, "provider-model")
			server.SetPricingCatalog(store.NewPricingCatalogFromJSON([]byte(`{"provider-model":{"input":1,"output":2}}`)))
			if err := cfgStore.Update(func(cfg *model.AppConfig) error {
				cfg.DeveloperMode = tc.developer
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			port := startProxy(t, server)
			var attempts []session.PromptOptimizeAttempt
			done := make(chan error, 1)
			go func() {
				_, err := session.OptimizePrompt(context.Background(), session.PromptOptimizeRequest{
					Text: "improve this prompt " + strings.Repeat("x", 20*1024), ModelID: "studio-custom-model", ForceLocalProxy: true,
					ConversationID: "opt-conversation", ClientSource: "Antigravity IDE", OperationID: "opt-operation",
					LocalProxyBaseURL: proxyURL(port, ""),
					OnAttempt:         func(a session.PromptOptimizeAttempt) { attempts = append(attempts, a) },
				})
				done <- err
			}()
			select {
			case headers := <-captured:
				for _, key := range []string{"X-Session-Id", "X-Client-Source", "X-Studio-Request-Purpose", "X-Studio-Operation-Id"} {
					if headers.Get(key) != "" {
						t.Errorf("internal header leaked upstream: %s", key)
					}
				}
				if headers.Get("Authorization") != "Bearer test-key" {
					t.Errorf("provider authentication lost: %v", headers)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("optimization did not reach upstream")
			}
			pending := waitActivity(t, activityStore, func(item model.ActivityLog) bool { return item.StatusCode == 0 })
			assertPurpose := func(item model.ActivityLog) {
				t.Helper()
				if item.SessionID == nil || *item.SessionID != "opt-conversation" || item.ClientSource == nil || *item.ClientSource != "Antigravity IDE" || item.CompressionState == nil || *item.CompressionState != "prompt_optimize" || item.ExtraMetadataJSON == nil {
					t.Fatalf("incorrect optimization attribution: %+v", item)
				}
				var meta map[string]any
				if err := json.Unmarshal([]byte(*item.ExtraMetadataJSON), &meta); err != nil || meta["purpose_subtype"] != "prompt_optimize" || meta["prompt_optimize_operation_id"] != "opt-operation" {
					t.Fatalf("incorrect optimization metadata: %v, err=%v", meta, err)
				}
			}
			assertPurpose(pending)
			states := server.GetInFlightRegistry().GetActiveSessions()
			if len(states) != 1 || states[0].ActionKind != "prompt_optimize" || states[0].SessionID != "opt-conversation" {
				t.Fatalf("in-flight attribution: %+v", states)
			}
			releaseOnce.Do(func() { close(release) })
			select {
			case err := <-done:
				if (err != nil) != (status != http.StatusOK) {
					t.Fatalf("status=%d err=%v", status, err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("optimization did not complete")
			}
			if len(attempts) != 1 || !attempts[0].LocalProxy || attempts[0].StatusCode != status {
				t.Fatalf("callbacks: %+v", attempts)
			}
			final := waitActivity(t, activityStore, func(item model.ActivityLog) bool { return item.StatusCode == status })
			assertPurpose(final)
			page, err := activityStore.QueryLogs(1, 20, "", "", 0)
			if err != nil || len(page.Items) != 1 || final.ID != pending.ID {
				t.Fatalf("duplicate activity: items=%d err=%v", len(page.Items), err)
			}
			if tc.wantTotal < 0 {
				if final.TotalTokens != nil {
					t.Fatalf("unknown total filled: %+v", final)
				}
			} else if final.TotalTokens == nil || *final.TotalTokens != tc.wantTotal {
				t.Fatalf("unexpected tokens: %+v", final)
			}
			var meta map[string]any
			if err := json.Unmarshal([]byte(*final.ExtraMetadataJSON), &meta); err != nil {
				t.Fatal(err)
			}
			_, hasCost := meta["cost_usd"]
			_, hasSavings := meta["savings_usd"]
			if hasCost != tc.wantCost || hasSavings != tc.wantCost || meta["pricing_matched"] != tc.wantCost {
				t.Fatalf("unexpected pricing metadata: %v", meta)
			}
			if tc.name == "explicit zero" && (meta["cost_usd"] != float64(0) || meta["cost_lower_bound"] != false || final.InputTokens == nil || *final.InputTokens != 0 || final.OutputTokens == nil || *final.OutputTokens != 0) {
				t.Fatalf("explicit zero lost: row=%+v meta=%v", final, meta)
			}
			if status >= 400 && (final.ErrorSource == nil || *final.ErrorSource != "UPSTREAM_RESPONSE" || final.ErrorMessage == nil || strings.Contains(*final.ErrorMessage, privateError)) {
				t.Fatalf("unsafe or missing error summary: %+v", final)
			}
			logged, err := os.ReadFile(logFile.Name())
			if err != nil || strings.Contains(string(logged), privateError) {
				t.Fatalf("private upstream error reached process log: err=%v", err)
			}
			if final.HasPayload != tc.developer {
				t.Fatalf("unexpected payload presence: %v", final.HasPayload)
			}
			if tc.developer {
				payload, err := activityStore.GetPayload(final.ID)
				if err != nil || payload == nil || payload.RequestBody == nil || len(*payload.RequestBody) != 16*1024 {
					t.Fatalf("developer payload lost its bound: payload=%+v err=%v", payload, err)
				}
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
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		captured <- capturedRequest{r.URL.Path, r.Header.Get("Authorization"), fmt.Sprint(body["model"])}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"model\":\"provider-model\",\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n")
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
		identity.ResponseModelID == nil || *identity.ResponseModelID != "provider-model" {
		t.Fatalf("model identity = %+v", identity)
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
	metadataMetrics, _ := proxy.ConvertStreamWithStart(httptest.NewRecorder(), strings.NewReader(metadata), model.ProtocolOpenAIChatCompletions,
		proxy.DownstreamGemini, false, "studio-custom-model", time.Now().Add(-200*time.Millisecond), func(_ int, _ bool) { metadataChunks++ })
	if metadataChunks != 0 || metadataMetrics.FirstTokenMs != 0 {
		t.Fatalf("metadata-only first token = %d, callbacks = %d", metadataMetrics.FirstTokenMs, metadataChunks)
	}
	stream := metadata +
		"data: " + `{"choices":[{"delta":{"content":"ok"}}]}` + "\n\n" +
		"data: " + `{"choices":[{"finish_reason":"stop"}]}` + "\n\ndata: [DONE]\n\n"
	var firstChunks int
	start := time.Now().Add(-200 * time.Millisecond)
	metrics, err := proxy.ConvertStreamWithStart(httptest.NewRecorder(), strings.NewReader(stream), model.ProtocolOpenAIChatCompletions,
		proxy.DownstreamGemini, false, "studio-custom-model", start, func(_ int, isFirst bool) {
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
	if activity.TotalTokens == nil || *activity.TotalTokens != 8 {
		t.Fatalf("total tokens = %v, want 8", activity.TotalTokens)
	}
}

func TestBYOKRouteAvoidsOfficialRuntimeSlotCollision(t *testing.T) {
	const rawCatalog = `{"response":{"models":{
		"claude-sonnet-5-5-low":{"model":"MODEL_PLACEHOLDER_M403","displayName":"Claude Sonnet 5.5 (Low)"}
	}}}`
	officialOccupied := catalog.CollectOfficialRuntimeModelIDsFromRaw(rawCatalog)
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p-ds", Name: "DeepSeek", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{{
			BindingID: "b-ds", ProviderConfigID: "p-ds", ProviderModelID: "deepseek-v4.1-flash", Enabled: true,
		}},
		ModelRouteVariants: []model.ModelRouteVariant{{
			VariantID: "v-ds-low", BindingID: strPtr("b-ds"),
			CatalogModelID: "byok-deepseek-low", RuntimeModelID: "MODEL_PLACEHOLDER_M403",
			Kind: model.ModelVariantReasoningVariant, Enabled: true,
		}},
	}

	// 官方 M403 请求绝不能被遗留冲突 BYOK 配置劫持
	if route, ok := proxy.ResolveBYOKRouteWithIntent(cfg, "MODEL_PLACEHOLDER_M403", false, officialOccupied); ok {
		t.Fatalf("official runtime slot M403 hijacked by BYOK route: %+v", route)
	}

	// 按 catalog_model_id 或目录注入后的新运行期槽位均可精准命中同一 BYOK 变体
	modified, err := catalog.BuildModifiedCatalog(rawCatalog, &cfg, 8321, officialOccupied)
	if err != nil {
		t.Fatalf("BuildModifiedCatalog: %v", err)
	}
	var doc struct {
		Response struct {
			Models map[string]map[string]any `json:"models"`
		} `json:"response"`
	}
	if err := json.Unmarshal([]byte(modified), &doc); err != nil {
		t.Fatalf("decode modified catalog: %v", err)
	}
	injectedSlot, _ := doc.Response.Models["byok-deepseek-low"]["model"].(string)
	if injectedSlot == "" || injectedSlot == "MODEL_PLACEHOLDER_M403" {
		t.Fatalf("unexpected injected slot: %q", injectedSlot)
	}
	for _, reqID := range []string{"byok-deepseek-low", injectedSlot} {
		route, ok := proxy.ResolveBYOKRouteWithIntent(cfg, reqID, false, officialOccupied)
		if !ok || route.VariantID != "v-ds-low" || route.Variant.RuntimeModelID != injectedSlot {
			t.Fatalf("ResolveBYOKRouteWithIntent(%q) = (%+v, %v), want v-ds-low with slot %q", reqID, route, ok, injectedSlot)
		}
	}
}

func TestBYOKAdaptiveStripUnsupportedOptionalParameters(t *testing.T) {
	var upstreamCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callNum := upstreamCalls.Add(1)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, hasEffort := body["reasoning_effort"]; hasEffort {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"Unrecognized request argument supplied: reasoning_effort","type":"invalid_request_error"}}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"model":"provider-model","choices":[{"message":{"role":"assistant","content":"ok-call-%d"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":3,"total_tokens":8}}`, callNum)
	}))
	defer upstream.Close()

	cfgStore, _, _, server := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolOpenAIChatCompletions, upstream.URL, "provider-model")
	port := startProxy(t, server)

	reqPayload := `{"model":"studio-custom-model","reasoning_effort":"high","messages":[{"role":"user","content":"hi"}]}`

	// 第 1 次请求：触发上游 400 -> 自动剥离 reasoning_effort 并重试成功（共消耗 2 次上游调用）
	resp1, raw1 := requestJSON(t, http.MethodPost, proxyURL(port, "/v1/chat/completions"), reqPayload, nil)
	if resp1.StatusCode != http.StatusOK || !strings.Contains(string(raw1), "ok-call-2") {
		t.Fatalf("first request status=%d body=%s", resp1.StatusCode, raw1)
	}
	if got := upstreamCalls.Load(); got != 2 {
		t.Fatalf("upstream calls after first request = %d, want 2", got)
	}

	// 第 2 次请求：命中内存缓存，预先剥离 reasoning_effort，仅消耗 1 次上游调用直接成功
	resp2, raw2 := requestJSON(t, http.MethodPost, proxyURL(port, "/v1/chat/completions"), reqPayload, nil)
	if resp2.StatusCode != http.StatusOK || !strings.Contains(string(raw2), "ok-call-3") {
		t.Fatalf("second request status=%d body=%s", resp2.StatusCode, raw2)
	}
	if got := upstreamCalls.Load(); got != 3 {
		t.Fatalf("upstream calls after second request = %d, want 3", got)
	}
}

func TestBYOKReactive413StripsHistoricalInlineMedia(t *testing.T) {
	oldImage := "data:image/png;base64," + strings.Repeat("B", 8192)
	latestImage := "data:image/png;base64," + strings.Repeat("L", 8192)

	var calls atomic.Int32
	var retryRaw string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		b, _ := io.ReadAll(r.Body)
		if n == 1 {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			_, _ = io.WriteString(w, `{"error":{"message":"Request Entity Too Large"}}`)
			return
		}
		retryRaw = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"model":"provider-model","choices":[{"message":{"role":"assistant","content":"byok-413-ok"},"finish_reason":"stop"}]}`)
	}))
	defer upstream.Close()

	cfgStore, _, _, server := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolOpenAIChatCompletions, upstream.URL, "provider-model")
	port := startProxy(t, server)

	reqPayload := fmt.Sprintf(`{
		"model":"studio-custom-model",
		"messages":[
			{"role":"user","content":[{"type":"text","text":"old"},{"type":"image_url","image_url":{"url":%q}}]},
			{"role":"assistant","content":"ack"},
			{"role":"user","content":[{"type":"text","text":"new"},{"type":"image_url","image_url":{"url":%q}}]}
		]
	}`, oldImage, latestImage)

	resp, raw := requestJSON(t, http.MethodPost, proxyURL(port, "/v1/chat/completions"), reqPayload, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "byok-413-ok") {
		t.Fatalf("status=%d body=%s", resp.StatusCode, raw)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("upstream calls = %d, want 2", got)
	}
	if strings.Contains(retryRaw, oldImage) {
		t.Fatalf("old inline image was not stripped on BYOK 413 retry")
	}
	if !strings.Contains(retryRaw, latestImage) {
		t.Fatalf("latest inline image was unexpectedly stripped on BYOK 413 retry")
	}
}

func TestBYOKGeminiProtocolUnwrapsCloudCodeEnvelopeAndWrapsResponse(t *testing.T) {
	var gotPath string
	var gotAuthHeader string
	var gotAPIKeyHeader string
	var gotBody map[string]any

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuthHeader = r.Header.Get("Authorization")
		gotAPIKeyHeader = r.Header.Get("x-goog-api-key")
		rawReq, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(rawReq, &gotBody); err != nil {
			t.Fatalf("unmarshal upstream body: %v", err)
		}

		// 模拟 Vertex AI / Gemini 标准接口严格校验未知顶层字段
		for _, forbidden := range []string{
			"enabledCreditTypes", "project", "request", "requestId", "requestType", "userAgent", "model",
		} {
			if _, exists := gotBody[forbidden]; exists {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = fmt.Fprintf(w, `{"error":{"code":400,"message":"Invalid JSON payload received. Unknown name %q: Cannot find field.","status":"INVALID_ARGUMENT"}}`, forbidden)
				return
			}
		}

		if strings.HasSuffix(r.URL.Path, ":streamGenerateContent") {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"candidates\":[{\"content\":{\"role\":\"model\",\"parts\":[{\"thought\":true,\"text\":\"先思考\",\"thoughtSignature\":\"sig-stream-1\"},{\"text\":\"你好 Vertex\"}]}}],\"usageMetadata\":{\"promptTokenCount\":12,\"candidatesTokenCount\":8,\"totalTokenCount\":20},\"modelVersion\":\"gemini-2.5-pro\"}\n\n")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"candidates":[{"content":{"role":"model","parts":[{"thought":true,"text":"先思考","thoughtSignature":"sig-nonstream-1"},{"text":"你好 Vertex 非流式"}]}}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":6,"totalTokenCount":16},"modelVersion":"gemini-2.5-pro"}`)
	}))
	defer upstream.Close()

	cfgStore, _, _, server := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolGeminiGenerateContent, upstream.URL, "gemini-2.5-pro[1m]")
	port := startProxy(t, server)

	cloudCodeReq := `{
		"project": "cloudaicompanion-test",
		"model": "studio-custom-model",
		"requestId": "req-123",
		"requestType": "agent",
		"userAgent": "antigravity",
		"enabledCreditTypes": ["GOOGLE_ONE_AI"],
		"request": {
			"systemInstruction": {"parts": [{"text": "You are helpful"}]},
			"contents": [
				{"role": "user", "parts": [{"text": "帮我检查"}]},
				{"role": "model", "parts": [{"thought": true, "text": "旧思考", "thoughtSignature": "sig-history-1"}, {"text": "好的"}]},
				{"role": "user", "parts": [{"text": "继续"}]}
			],
			"generationConfig": {"temperature": 0.4}
		}
	}`
	headers := map[string]string{
		"Authorization": "Bearer ya29.host-cloudcode-oauth-token",
	}

	// 1. 验证 /v1internal:streamGenerateContent 流式请求解包与响应包装
	streamResp, streamRaw := requestJSON(
		t,
		http.MethodPost,
		proxyURL(port, "/v1internal:streamGenerateContent?alt=sse"),
		cloudCodeReq,
		headers,
	)
	if streamResp.StatusCode != http.StatusOK {
		t.Fatalf("stream status = %d, body = %s", streamResp.StatusCode, streamRaw)
	}
	if gotPath != "/v1beta/models/gemini-2.5-pro:streamGenerateContent" {
		t.Fatalf("upstream path = %q, want /v1beta/models/gemini-2.5-pro:streamGenerateContent", gotPath)
	}
	if gotAuthHeader != "" {
		t.Fatalf("host Authorization header leaked to Gemini API key upstream: %q", gotAuthHeader)
	}
	if gotAPIKeyHeader != "test-key" {
		t.Fatalf("x-goog-api-key = %q, want test-key", gotAPIKeyHeader)
	}
	rawBodyBytes, _ := json.Marshal(gotBody)
	if !strings.Contains(string(rawBodyBytes), `"thoughtSignature":"sig-history-1"`) {
		t.Fatalf("upstream request lost thoughtSignature: %s", rawBodyBytes)
	}
	if !strings.Contains(string(rawBodyBytes), `"systemInstruction"`) {
		t.Fatalf("upstream request lost systemInstruction: %s", rawBodyBytes)
	}
	streamText := string(streamRaw)
	if strings.Contains(streamText, "[DONE]") {
		t.Fatalf("/v1internal SSE stream must not emit [DONE]: %s", streamText)
	}
	if !strings.Contains(streamText, `"response":{"candidates"`) || !strings.Contains(streamText, `"thoughtSignature":"sig-stream-1"`) {
		t.Fatalf("/v1internal SSE stream not wrapped in Cloud Code response envelope or lost thoughtSignature: %s", streamText)
	}

	// 2. 验证 /v1internal:generateContent 非流式请求解包与响应包装
	nonStreamResp, nonStreamRaw := requestJSON(
		t,
		http.MethodPost,
		proxyURL(port, "/v1internal:generateContent"),
		cloudCodeReq,
		headers,
	)
	if nonStreamResp.StatusCode != http.StatusOK {
		t.Fatalf("non-stream status = %d, body = %s", nonStreamResp.StatusCode, nonStreamRaw)
	}
	var wrapped map[string]any
	if err := json.Unmarshal(nonStreamRaw, &wrapped); err != nil {
		t.Fatalf("unmarshal non-stream response: %v (raw=%s)", err, nonStreamRaw)
	}
	if _, ok := wrapped["response"].(map[string]any); !ok {
		t.Fatalf("non-stream /v1internal response missing top-level response envelope: %s", nonStreamRaw)
	}
	if !strings.Contains(string(nonStreamRaw), `"thoughtSignature":"sig-nonstream-1"`) {
		t.Fatalf("non-stream /v1internal response lost thoughtSignature: %s", nonStreamRaw)
	}
}

func TestBYOKGeminiInvalidThoughtSignatureRecoveryAndOwnSignaturePreservation(t *testing.T) {
	var upstreamCalls atomic.Int32
	var lastAcceptedBody string

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls.Add(1)
		rawBytes, _ := io.ReadAll(r.Body)
		rawStr := string(rawBytes)

		// 模拟 Vertex AI gemini-4-carbon 拒绝异源模型 (gemini-3.8-flash) 签发的 thoughtSignature
		if strings.Contains(rawStr, "foreign-flash-sig-1") {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"code":400,"message":"Invalid thought signature.","status":"INVALID_ARGUMENT"}}`)
			return
		}
		// 模拟 Gemini 3/4 要求历史 functionCall 必须携带有效签名或官方 skip 哨兵签名
		if strings.Contains(rawStr, `"functionCall"`) && !strings.Contains(rawStr, "c2tpcF90aG91Z2h0X3NpZ25hdHVyZV92YWxpZGF0b3I=") {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"code":400,"message":"Function call is missing a thought_signature.","status":"INVALID_ARGUMENT"}}`)
			return
		}

		lastAcceptedBody = rawStr
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"candidates\":[{\"content\":{\"role\":\"model\",\"parts\":[{\"thought\":true,\"text\":\"Carbon 原生思考\"},{\"functionCall\":{\"id\":\"call_c1\",\"name\":\"read_file\",\"args\":{\"Path\":\"go.mod\"}},\"thoughtSignature\":\"carbon-own-sig-2\"}]}}],\"usageMetadata\":{\"promptTokenCount\":15,\"candidatesTokenCount\":9,\"totalTokenCount\":24},\"modelVersion\":\"gemini-4-carbon\"}\n\n")
	}))
	defer upstream.Close()

	cfgStore, _, _, server := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolGeminiGenerateContent, upstream.URL, "gemini-4-carbon")
	port := startProxy(t, server)

	// 第 1 次请求：切到 gemini-4-carbon，携带旧模型 foreign-flash-sig-1 历史 -> 触发 400 自愈并原地重试成功（共 2 次上游调用）
	turn1Req := `{
		"project": "cloudaicompanion-test",
		"model": "studio-custom-model",
		"session_id": "104f95d5-f086-4235-94f1-6b4f4b257c91",
		"request": {
			"contents": [
				{"role": "user", "parts": [{"text": "之前的问题"}]},
				{"role": "model", "parts": [
					{"thought": true, "text": "Flash 的旧思考", "thoughtSignature": "foreign-flash-sig-1"},
					{"functionCall": {"id": "call_f1", "name": "read_file", "args": {"Path": "main.go"}}}
				]},
				{"role": "user", "parts": [
					{"functionResponse": {"id": "call_f1", "name": "read_file", "response": {"content": "package main"}}},
					{"text": "现在切到 Carbon 继续分析"}
				]}
			]
		}
	}`
	resp1, raw1 := requestJSON(t, http.MethodPost, proxyURL(port, "/v1internal:streamGenerateContent?alt=sse"), turn1Req, nil)
	if resp1.StatusCode != http.StatusOK || !strings.Contains(string(raw1), `"thoughtSignature":"carbon-own-sig-2"`) {
		t.Fatalf("turn 1 status=%d body=%s", resp1.StatusCode, raw1)
	}
	if got := upstreamCalls.Load(); got != 2 {
		t.Fatalf("turn 1 upstream calls = %d, want 2 (1 initial 400 + 1 sanitized retry)", got)
	}
	if strings.Contains(lastAcceptedBody, "Flash 的旧思考") || strings.Contains(lastAcceptedBody, "foreign-flash-sig-1") {
		t.Fatalf("turn 1 retry did not strip foreign thought/signature: %s", lastAcceptedBody)
	}
	if !strings.Contains(lastAcceptedBody, `"thoughtSignature":"c2tpcF90aG91Z2h0X3NpZ25hdHVyZV92YWxpZGF0b3I="`) {
		t.Fatalf("turn 1 retry did not inject skip sentinel signature on historical functionCall: %s", lastAcceptedBody)
	}

	// 第 2 次请求：客户端继续重发完整历史（含旧模型 foreign-flash-sig-1 与刚刚由 Carbon 签发的 carbon-own-sig-2）
	// 应无需重试（仅新增 1 次上游调用），主动清洗旧轮次且 100% 保留 Carbon 自己的思考与签名 carbon-own-sig-2
	turn2Req := `{
		"project": "cloudaicompanion-test",
		"model": "studio-custom-model",
		"session_id": "104f95d5-f086-4235-94f1-6b4f4b257c91",
		"request": {
			"contents": [
				{"role": "user", "parts": [{"text": "之前的问题"}]},
				{"role": "model", "parts": [
					{"thought": true, "text": "Flash 的旧思考", "thoughtSignature": "foreign-flash-sig-1"},
					{"functionCall": {"id": "call_f1", "name": "read_file", "args": {"Path": "main.go"}}}
				]},
				{"role": "user", "parts": [
					{"functionResponse": {"id": "call_f1", "name": "read_file", "response": {"content": "package main"}}},
					{"text": "现在切到 Carbon 继续分析"}
				]},
				{"role": "model", "parts": [
					{"thought": true, "text": "Carbon 原生思考"},
					{"functionCall": {"id": "call_c1", "name": "read_file", "args": {"Path": "go.mod"}}, "thoughtSignature": "carbon-own-sig-2"}
				]},
				{"role": "user", "parts": [
					{"functionResponse": {"id": "call_c1", "name": "read_file", "response": {"content": "module test"}}}
				]}
			]
		}
	}`
	resp2, raw2 := requestJSON(t, http.MethodPost, proxyURL(port, "/v1internal:streamGenerateContent?alt=sse"), turn2Req, nil)
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("turn 2 status=%d body=%s", resp2.StatusCode, raw2)
	}
	if got := upstreamCalls.Load(); got != 3 {
		t.Fatalf("turn 2 upstream calls = %d, want 3 (proactive sanitization without 400 retry)", got)
	}
	if !strings.Contains(lastAcceptedBody, "Carbon 原生思考") || !strings.Contains(lastAcceptedBody, `"thoughtSignature":"carbon-own-sig-2"`) {
		t.Fatalf("turn 2 lost Carbon's own thought or thoughtSignature: %s", lastAcceptedBody)
	}
}
