package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auxiliary"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/assistance"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hud"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestOptimizePromptViaService(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	svc.hostEnv().Observe([]model.HostDetailedStatus{fixtureInstalledApp()})
	const selected = "gemini-3.8-flash-low"
	const alternative = "gemini-3.5-flash-lite"
	const prompt = "帮我查一下竞态问题并修掉"

	// 无文本与不支持 Bridge action 校验
	if _, err := svc.OptimizePrompt(model.PromptOptimizeRequest{Text: "   "}); err == nil {
		t.Fatal("expected OptimizePrompt on empty text to fail")
	}
	if _, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"invalid_op"}`); err == nil {
		t.Fatal("expected unknown bridge action to fail")
	}

	// 写入测试账号以验证 StudioService 凭据装配与官方通道调用
	err := svc.accountStore.SaveAccount(model.AccountInfo{
		ID:       "acc-opt-1",
		Status:   model.AccountStatusActive,
		IsActive: true,
		Profile: model.AccountProfile{
			Email: "opt@example.com",
		},
		Tokens: model.OAuthTokens{
			AccessToken:     "test-access-token",
			ExpiryTimestamp: time.Now().Add(time.Hour).UnixMilli(),
		},
	})
	if err != nil {
		t.Fatalf("SaveAccount: %v", err)
	}

	if err := svc.accountStore.SaveQuotaSnapshot("acc-opt-1", model.AccountQuotaSnapshot{
		AccountID: "acc-opt-1",
		Models: []model.ModelQuotaInfo{
			{ID: alternative, DisplayName: "Gemini 3.5 Flash Lite", RemainingFraction: 1},
			{ID: "gemini-2.5-flash-lite", DisplayName: "Gemini 3.5 Flash Lite", RemainingFraction: 1},
			{ID: selected, DisplayName: "Gemini 3.8 Flash (Low)", RemainingFraction: 1},
			{ID: "gemini-3.8-flash-high", DisplayName: "Gemini 3.8 Flash (High)", RemainingFraction: 1},
			{ID: "gemini-3.8-flash-tiered", RemainingFraction: 1},
			{ID: "gemini-4-carbon", Disabled: true, RemainingFraction: 1},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{OptimizeStyle: "coding", OptimizeModel: selected}); err != nil {
		t.Fatalf("SaveComposerConfig: %v", err)
	}

	var mu sync.Mutex
	var sentModels []string
	var projectLookups atomic.Int32
	takeSentModels := func() []string {
		mu.Lock()
		defer mu.Unlock()
		sent := sentModels
		sentModels = nil
		return sent
	}
	mockUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "loadCodeAssist") {
			projectLookups.Add(1)
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-optimize"}`)
			return
		}

		if auth := r.Header.Get("Authorization"); auth != "Bearer test-access-token" {
			t.Errorf("unexpected Authorization header: %q", auth)
		}
		body, err := io.ReadAll(r.Body)
		var payload struct {
			Model string `json:"model"`
		}
		if err != nil || json.Unmarshal(body, &payload) != nil || !strings.Contains(string(body), prompt) {
			t.Error("expected generation payload containing the original prompt")
		}
		mu.Lock()
		sentModels = append(sentModels, payload.Model)
		mu.Unlock()
		_, _ = w.Write([]byte(`{"response":{"candidates":[{"content":{"parts":[{"text":"优化后的编码任务提示词：请检查并发安全并提供修复补丁。"}]}}]}}`))
	}))
	defer mockUpstream.Close()

	const optimizeConvID = "11111111-1111-4111-8111-111111111111"
	optimizeCtx := assistance.WithHost(context.Background(), model.HostTypeIDE)
	res, err := svc.assist().OptimizeAt(optimizeCtx, model.PromptOptimizeRequest{
		Text: prompt, ConversationID: optimizeConvID,
	}, mockUpstream.URL)
	if err != nil {
		t.Fatalf("optimizePromptWithEndpoint: %v", err)
	}
	if sent := takeSentModels(); !slices.Equal(sent, []string{selected}) {
		t.Fatalf("models sent=%q, want only %q", sent, selected)
	}
	if res == nil {
		t.Fatal("missing optimization result")
	}
	requireAuxiliaryProjectOnDisk(t, paths, "opt@example.com", "proj-optimize")
	if res.Style != model.PromptOptimizeStyleConcise {
		t.Fatalf("Style=%q want concise", res.Style)
	}
	if res.ModelID != selected {
		t.Fatalf("ModelID=%q want %s", res.ModelID, selected)
	}
	if res.OptimizedText == "" || !strings.Contains(res.OptimizedText, "优化后的编码任务提示词") {
		t.Fatalf("unexpected OptimizedText: %+v", res)
	}

	// 官方直连也持久化，归属固定到发起宿主及会话；缺失 usage 不填零。
	var optimizePage model.ActivityLogPage
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		optimizePage, err = svc.activityStore.QueryLogsMulti(1, 20, "提示词优化", "", 0, &model.ActivityLogFilter{
			Sessions: []string{optimizeConvID}, Clients: []string{"ide"}, OnlyAiChat: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		if optimizePage.Total > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if optimizePage.Total != 1 || len(optimizePage.Items) != 1 {
		t.Fatalf("official optimize log count=%d", optimizePage.Total)
	}
	optRow := optimizePage.Items[0]
	if optRow.StatusCode != 200 || optRow.HasPayload || optRow.InputTokens != nil || optRow.TotalTokens != nil || optRow.FirstTokenMs != nil || optRow.TokensPerSecond != nil {
		t.Fatalf("unexpected optimize log: %+v", optRow)
	}
	if optRow.RoutedAccountEmail == nil || *optRow.RoutedAccountEmail != "opt@example.com" || optRow.ExtraMetadataJSON == nil || !strings.Contains(*optRow.ExtraMetadataJSON, "prompt_optimize_operation_id") {
		t.Fatalf("missing optimize attribution: %+v", optRow)
	}

	if metrics, agg, _ := hud.QueryGatewaySession(svc.hudDeps(), context.Background(), optimizeConvID, "concise", 0, "zh-CN"); metrics != nil || agg.RequestCount != 0 || agg.TotalTokens != 0 {
		t.Fatal("optimization polluted main HUD metrics")
	}

	// 非法路径穿越会话 ID 在提示词优化路径同样拦截
	if _, err := svc.assist().OptimizeAt(context.Background(), model.PromptOptimizeRequest{
		Text:           "hello",
		ConversationID: "../bad-conv",
	}, mockUpstream.URL); err == nil {
		t.Fatal("expected optimizePromptWithEndpoint with traversal ID to fail")
	}
	if sent := takeSentModels(); len(sent) != 0 {
		t.Fatalf("traversal ID reached upstream: %q", sent)
	}

	// 模拟未选模型的旧配置：即使标题模型及可用额度均存在，也不能代为选择。
	bindingID := "binding-deepseek"
	byok := newOptimizeTestProvider(t, "opt-provider", `{"data":[{"id":"deepseek-chat"}]}`)
	if result := svc.FetchProviderModels(byok); result.ErrorMessage != "" {
		t.Fatal(result.ErrorMessage)
	}
	if err := svc.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AITitleModel = "gemini-3.8-flash-high"
		cfg.ComposerHUD.OptimizeModel = ""
		cfg.OfficialCatalogAccountID = "acc-opt-1"
		cfg.Language = "zh-CN"
		cfg.Providers = []model.Provider{byok}
		cfg.ProviderModelBindings = []model.ProviderModelBinding{{
			BindingID: bindingID, ProviderConfigID: "opt-provider", ProviderModelID: "deepseek-chat", Enabled: true,
			Capabilities: model.ModelCapabilities{Roles: []string{"command"}},
		}}
		cfg.ModelRouteVariants = []model.ModelRouteVariant{
			{
				VariantID:      "v-byok",
				BindingID:      &bindingID,
				CatalogModelID: "byok-deepseek-fast",
				RuntimeModelID: "MODEL_PLACEHOLDER_M900",
				Kind:           model.ModelVariantReasoningVariant,
				DisplayName:    "DeepSeek Fast",
				Enabled:        true,
			},
			{
				VariantID:      "v-disabled",
				BindingID:      &bindingID,
				CatalogModelID: "byok-disabled",
				RuntimeModelID: "MODEL_PLACEHOLDER_M901",
				Kind:           model.ModelVariantReasoningVariant,
				DisplayName:    "Disabled",
				Enabled:        false,
			},
		}
		return nil
	}); err != nil {
		t.Fatalf("update config for optimize options: %v", err)
	}

	opts := svc.GetPromptOptimizeModelOptions()
	for _, id := range []string{selected, alternative, "gemini-3.8-flash-high"} {
		if !slices.ContainsFunc(opts, func(opt model.TitleModelOption) bool { return opt.ID == id }) {
			t.Fatalf("missing selectable model %q: %+v", id, opts)
		}
	}
	foundBYOK := false
	for _, opt := range opts {
		if opt.IsDefault {
			t.Fatalf("no official catalog role: unexpected default %+v", opt)
		}
		if opt.ID == "byok-disabled" || opt.ID == "gemini-3.8-flash-tiered" || opt.ID == "gemini-4-carbon" {
			t.Fatalf("excluded/disabled model should not be listed: %+v", opt)
		}
		if opt.ID == "byok-deepseek-fast" && opt.GroupName == "BYOK" {
			foundBYOK = true
		}
	}
	if !foundBYOK {
		t.Fatalf("expected enabled BYOK option in GetPromptOptimizeModelOptions, got %+v", opts)
	}

	_, err = svc.assist().OptimizeAt(context.Background(), model.PromptOptimizeRequest{Text: prompt}, mockUpstream.URL)
	if sent := takeSentModels(); err == nil || !strings.Contains(err.Error(), "选择") || len(sent) != 0 {
		t.Fatalf("no role: want prompt to choose before generation, err=%v models sent=%q", err, sent)
	}
	publishDefault := func(id string) {
		t.Helper()
		body := fmt.Sprintf(`{"models":{%q:{}},"commitMessageModelIds":[%q]}`, id, id)
		if _, err := svc.catalogProbe.ApplyRawCatalogForSource(body, nil, svc.catalogResolver().Source()); err != nil {
			t.Fatal(err)
		}
	}
	const firstDefault = "catalog-default-v1"
	publishDefault(firstDefault)
	for _, tc := range []struct{ name, saved, requested string }{
		{name: "conflicting_selectable_ids", saved: selected, requested: alternative},
		{name: "unlisted_request", requested: "gemini-not-in-catalog"},
		{name: "stale_saved_selection", saved: "gemini-not-in-catalog"},
		{name: "disabled_selection", saved: "gemini-4-carbon"},
		{name: "tier_alias", requested: "gemini-3.8-flash-tiered"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// 直接写入快照以覆盖曾经有效、执行时已不在清单中的配置。
			if err := svc.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.ComposerHUD.OptimizeModel = tc.saved
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			_, err := svc.assist().OptimizeAt(context.Background(), model.PromptOptimizeRequest{Text: prompt, ModelID: tc.requested}, mockUpstream.URL)
			if sent := takeSentModels(); err == nil || len(sent) != 0 {
				t.Fatalf("saved=%q requested=%q: err=%v, models sent=%q; want rejection before generation", tc.saved, tc.requested, err, sent)
			}
		})
	}

	wantSent := func(requested, want string) {
		t.Helper()
		res, err := svc.assist().OptimizeAt(context.Background(), model.PromptOptimizeRequest{Text: prompt, ModelID: requested}, mockUpstream.URL)
		if sent := takeSentModels(); err != nil || res == nil || res.ModelID != want || !slices.Equal(sent, []string{want}) {
			t.Fatalf("requested=%q want=%q: result=%+v err=%v models sent=%q", requested, want, res, err, sent)
		}
	}
	// 两个目录项同名；普通 HUD 请求不带 ModelID，必须使用设置中保存的确切 ID。
	for _, id := range []string{"gemini-2.5-flash-lite", alternative} {
		if err := svc.SaveComposerConfig(model.ComposerHUDConfig{OptimizeModel: id}); err != nil {
			t.Fatal(err)
		}
		wantSent("", id)
	}

	// 无已保存选择时，显式 RPC 的 concrete ID 可以作为本次选择。
	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{}); err != nil {
		t.Fatal(err)
	}
	wantSent(alternative, alternative)
	wantSent("", firstDefault)
	publishDefault(selected)
	wantSent("", selected)
	if got := projectLookups.Load(); got != 1 {
		t.Fatalf("repeated optimizations made %d project lookups, want 1", got)
	}
	_, err = svc.assist().OptimizeAt(context.Background(), model.PromptOptimizeRequest{Text: prompt, ModelID: firstDefault}, mockUpstream.URL)
	if sent := takeSentModels(); err == nil || len(sent) != 0 {
		t.Fatalf("delisted explicit ID: err=%v models sent=%q", err, sent)
	}
	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{OptimizeModel: selected}); err != nil {
		t.Fatal(err)
	}

	// 验证显式首选模型成功走主号解析 SSE；当主账号返回 429 时直接报错返回，不跨号扫描备用账号也不静默替换模型。
	if err := svc.accountStore.SaveAccount(model.AccountInfo{
		ID:     "acc-opt-2",
		Status: model.AccountStatusActive,
		Profile: model.AccountProfile{
			Email: "opt-backup@example.com",
		},
		Tokens: model.OAuthTokens{
			AccessToken:     "backup-access-token",
			ExpiryTimestamp: time.Now().Add(time.Hour).UnixMilli(),
		},
	}); err != nil {
		t.Fatalf("SaveAccount(acc-opt-2): %v", err)
	}
	if err := svc.accountStore.SaveQuotaSnapshot("acc-opt-2", model.AccountQuotaSnapshot{
		AccountID: "acc-opt-2", Models: []model.ModelQuotaInfo{{ID: selected, RemainingFraction: 1}, {ID: alternative, RemainingFraction: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, requested string
		primaryFails    bool
	}{
		{name: "primary_succeeds_with_selected_model_and_sse", requested: selected},
		{name: "single_account_429_does_not_failover_or_substitute", requested: selected, primaryFails: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "loadCodeAssist") {
					_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-service-single"}`)
					return
				}
				auth := r.Header.Get("Authorization")
				var body struct {
					Model string `json:"model"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("invalid upstream body: %v", err)
				}
				calls = append(calls, auth+"|"+body.Model)
				// 备用账号和其他模型即使可用，也绝不能在 429 后触发跨号扫池或静默换型。
				if tc.primaryFails && auth == "Bearer test-access-token" && body.Model == selected {
					w.WriteHeader(http.StatusTooManyRequests)
					_, _ = io.WriteString(w, `{"error":"RESOURCE_EXHAUSTED"}`)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, "data: {\"response\":{\"candidates\":[{\"finishReason\":\"STOP\",\"content\":{\"parts\":[{\"text\":\"已完成单账号提示词优化。\"}]}}]}}\n\n")
			}))
			res, err := svc.assist().OptimizeAt(context.Background(), model.PromptOptimizeRequest{
				Text: "检查单账号稳定边界", ModelID: tc.requested,
			}, upstream.URL)
			upstream.Close()
			if want := []string{"Bearer test-access-token|" + selected}; !slices.Equal(calls, want) {
				t.Fatalf("upstream calls=%v, want %v", calls, want)
			}
			if tc.primaryFails {
				if err == nil {
					t.Fatalf("primary account 429 must fail directly without cross-account failover; got success: %+v", res)
				}
			} else if err != nil || res == nil || res.ModelID != selected || res.OptimizedText != "已完成单账号提示词优化。" {
				t.Fatalf("unexpected primary result=%+v err=%v", res, err)
			}
		})
	}
}

func TestRecordPromptOptimizeAttemptBoundaries(t *testing.T) {
	svc, _ := newTestStudioServiceForCDP(t)
	svc.pricing.Catalog = store.NewPricingCatalogFromJSON([]byte(`{"gemini-3-flash":{"input":1,"output":2,"reasoning":2}}`))
	// 复用组合根的落盘通知入口，不启动 HUD worker 或连接真实宿主。
	persisted := make(chan struct{}, 1)
	svc.activityStore.SetRecordListener(func(row *model.ActivityLog) {
		NotifyActivityLogged(svc, row)
		persisted <- struct{}{}
	})
	t.Cleanup(func() { svc.activityStore.SetRecordListener(nil) })

	const secret = "private-prompt-token-and-upstream-url"
	for i, tc := range []struct {
		name      string
		status    int
		err       error
		source    string
		message   string
		usage     string
		tokens    map[string]int
		priced    bool
		cost      float64
		developer bool
	}{
		{name: "error", err: fmt.Errorf("upstream: %s", secret), source: "PROMPT_OPTIMIZE", message: "Prompt optimization failed; inspect the response in developer mode for details"},
		{name: "http_error", status: 429, err: fmt.Errorf("response: %s", secret), source: "UPSTREAM_RESPONSE", message: "Prompt optimization returned HTTP 429"},
		{name: "canceled", status: 499, err: fmt.Errorf("%s: %w", secret, context.Canceled), source: "REQUEST_CANCELLED", message: "Prompt optimization was canceled"},
		{name: "deadline", status: 504, err: fmt.Errorf("%s: %w", secret, context.DeadlineExceeded), source: "UPSTREAM_TIMEOUT", message: "Prompt optimization timed out"},
		{name: "network_timeout", err: &net.DNSError{Err: secret, Name: secret, IsTimeout: true}, source: "UPSTREAM_TIMEOUT", message: "Prompt optimization timed out"},
		{name: "missing_usage", status: 200},
		{name: "empty_usage", status: 200, usage: `{}`},
		{name: "total_only", status: 200, usage: `{"totalTokenCount":42}`, tokens: map[string]int{"total": 42}},
		{name: "explicit_zero", status: 200, usage: `{"promptTokenCount":0}`, tokens: map[string]int{"input": 0}, priced: true},
		{name: "developer_reasoning_only", status: 200, usage: `{"thoughtsTokenCount":7}`, tokens: map[string]int{"reasoning": 7}, priced: true, cost: 0.000014, developer: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := svc.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.ActivityPersistenceEnabled = true
				cfg.DeveloperMode = tc.developer
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			convID := fmt.Sprintf("11111111-1111-4111-8111-%012d", i)
			response := `{"response":{"candidates":[{"content":{"parts":[{"text":"` + secret + `"}]}}]`
			if tc.usage != "" {
				response += `,"usageMetadata":` + tc.usage
			}
			response += `}}`
			request := secret
			if tc.developer {
				request += strings.Repeat("r", 17*1024)
				response += strings.Repeat(" ", 17*1024)
			}
			svc.assist().RecordPromptAttempt(convID, "ide", tc.name, auxiliary.PromptOptimizeAttempt{
				StartedAt: time.Now(), DurationMs: 25, ModelID: "gemini-3-flash",
				Account:    &model.AccountInfo{ID: "mock-account", Profile: model.AccountProfile{Email: "mock@example.invalid"}},
				StatusCode: tc.status, Err: tc.err, RequestBody: []byte(request), ResponseBody: []byte(response),
			}, nil, "")
			select {
			case <-persisted:
			case <-time.After(3 * time.Second):
				t.Fatal("optimization was not recorded")
			}
			if len(svc.hud.PushCh()) != 0 {
				t.Fatal("optimization logs must not trigger a HUD push")
			}
			page, err := svc.activityStore.QueryLogsMulti(1, 1, "提示词优化", "", 0, &model.ActivityLogFilter{
				Sessions: []string{convID}, Clients: []string{"ide"}, OnlyAiChat: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			if page.Total != 1 || len(page.Items) != 1 {
				t.Fatalf("persisted optimization logs: total=%d items=%d, want one", page.Total, len(page.Items))
			}
			row := page.Items[0]
			if !row.IsOfficialPassthrough || row.StatusCode != tc.status {
				t.Fatalf("unexpected official attempt: %+v", row)
			}
			if tc.source != "" {
				if row.ErrorSource == nil || *row.ErrorSource != tc.source || row.ErrorMessage == nil || *row.ErrorMessage != tc.message {
					t.Fatalf("unexpected sanitized error: %+v", row)
				}
			} else if row.ErrorSource != nil || row.ErrorMessage != nil {
				t.Fatalf("successful attempt has error: %+v", row)
			}
			summary, err := json.Marshal(row)
			if err != nil || strings.Contains(string(summary), secret) {
				t.Fatalf("summary leaked raw details: %s err=%v", summary, err)
			}
			for key, got := range map[string]*int{
				"input": row.InputTokens, "output": row.OutputTokens, "cache_read": row.CacheReadTokens,
				"cache_write": row.CacheWriteTokens, "reasoning": row.ReasoningTokens, "total": row.TotalTokens,
			} {
				want, known := tc.tokens[key]
				if (got != nil) != known || (got != nil && *got != want) {
					t.Fatalf("%s=%v, want known=%v value=%d", key, got, known, want)
				}
			}
			var meta jsonwire.Object
			if row.ExtraMetadataJSON == nil {
				t.Fatal("missing usage metadata")
			}
			if err := json.Unmarshal([]byte(*row.ExtraMetadataJSON), &meta); err != nil {
				t.Fatal(err)
			}
			if string(meta["pricing_matched"]) != strconv.FormatBool(tc.priced) || meta.Text("prompt_optimize_operation_id") != tc.name {
				t.Fatalf("unexpected pricing/operation metadata: %v", meta)
			}
			if tc.priced {
				cost, ok := meta.Float("cost_usd")
				if !ok || math.Abs(cost-tc.cost) > 1e-12 {
					t.Fatalf("cost=%s, want %g", meta["cost_usd"], tc.cost)
				}
			} else {
				for _, key := range []string{"cost_usd", "savings_usd", "pricing_key", "pricing_revision"} {
					if _, exists := meta[key]; exists {
						t.Fatalf("unpriceable usage has %s: %v", key, meta)
					}
				}
				if string(meta["cost_lower_bound"]) != "true" || string(meta["usage_complete"]) != "false" {
					t.Fatalf("unknown usage marked complete: %v", meta)
				}
			}
			payload, err := svc.activityStore.GetPayload(row.ID)
			if err != nil {
				t.Fatal(err)
			}
			if row.HasPayload != tc.developer || (payload != nil) != tc.developer {
				t.Fatalf("developer=%v has_payload=%v payload=%+v", tc.developer, row.HasPayload, payload)
			}
			if tc.developer && (payload.RequestBody == nil || payload.ResponseBody == nil ||
				*payload.RequestBody != request[:16*1024] || *payload.ResponseBody != response[:16*1024]) {
				t.Fatal("developer payload must preserve only the first 16 KiB of each body")
			}
		})
	}
}

func TestPromptOptimizeHostIsolationFeedbackAndThrottle(t *testing.T) {
	svc, _ := newTestStudioServiceForCDP(t)
	const selected = "gemini-3.8-flash-low"

	hostEmail := "ide-host@example.com"
	otherEmail := "backup-pool@example.com"
	excludedEmail := "excluded-pool@example.com"
	nowExp := time.Now().Add(time.Hour).UnixMilli()

	weeklyReset := time.Now().Add(48 * time.Hour).Unix()
	geminiFam := "gemini"
	for _, acc := range []model.AccountInfo{
		{ID: "acc-backup", Status: model.AccountStatusActive, IsActive: true, Profile: model.AccountProfile{Email: otherEmail}, Tokens: model.OAuthTokens{AccessToken: "tok-backup", ExpiryTimestamp: nowExp}},
		{ID: "acc-host", Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: hostEmail}, Tokens: model.OAuthTokens{AccessToken: "tok-host", ExpiryTimestamp: nowExp}},
		{ID: "acc-excluded", Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: excludedEmail}, Tokens: model.OAuthTokens{AccessToken: "tok-excluded", ExpiryTimestamp: nowExp}},
	} {
		if err := svc.accountStore.SaveAccount(acc); err != nil {
			t.Fatal(err)
		}
		if err := svc.accountStore.SaveQuotaSnapshot(acc.ID, model.AccountQuotaSnapshot{
			AccountID: acc.ID,
			Models: []model.ModelQuotaInfo{
				{ID: selected, Family: &geminiFam, Window: model.QuotaWindowWeekly, RemainingFraction: 0.9, Percentage: 90, ResetTimeEpochSeconds: &weeklyReset},
			},
			Groups: []model.QuotaGroup{{
				ID: "gemini", Family: "gemini",
				Buckets: []model.ModelQuotaInfo{
					{ID: "gemini-weekly", Family: &geminiFam, Window: model.QuotaWindowWeekly, RemainingFraction: 0.9, Percentage: 90, ResetTimeEpochSeconds: &weeklyReset},
					{ID: "gemini-5h", Family: &geminiFam, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.9, Percentage: 90, ResetTimeEpochSeconds: &weeklyReset},
				},
			}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{OptimizeModel: selected}); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var authSeen []string
	statusMode := http.StatusOK
	errPayload := `{"error":{"code":429,"message":"RESOURCE_EXHAUSTED"}}`
	blockCh := make(chan struct{})
	close(blockCh)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "loadCodeAssist") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-guard"}`)
			return
		}
		mu.Lock()
		ch := blockCh
		code := statusMode
		body := errPayload
		authSeen = append(authSeen, r.Header.Get("Authorization"))
		mu.Unlock()
		<-ch
		if code != http.StatusOK {
			if code == http.StatusTooManyRequests {
				w.Header().Set("Retry-After", "25")
			}
			w.WriteHeader(code)
			_, _ = io.WriteString(w, body)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"response":{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"已安全改写提示词。"}]}}]}}`)
	}))
	defer upstream.Close()

	takeAuths := func() []string {
		mu.Lock()
		defer mu.Unlock()
		out := authSeen
		authSeen = nil
		return out
	}

	ideCtx := assistance.WithHost(context.Background(), model.HostTypeIDE)

	// 1a. 关闭调度 + 宿主运行中但未登录账号 -> 直接报错，绝不偷用 acc-backup
	svc.optimizeGuard.Cooldown = -1
	svc.hostEnv().Observe([]model.HostDetailedStatus{{Type: model.HostTypeIDE, IsInstalled: true, IsRunning: true, Version: "1.0.0", ActiveEmail: nil}})
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "优化这段描述"}, upstream.URL); err == nil || !strings.Contains(err.Error(), "未登录") {
		t.Fatalf("expected signed-out host rejection when relay disabled, got %v", err)
	}
	if got := takeAuths(); len(got) != 0 {
		t.Fatalf("signed-out host leaked upstream request: %v", got)
	}

	// 1b. 关闭调度 + 宿主登录未录入邮箱 -> 直接报错，绝不偷用其他号
	unlistedEmail := "outsider@example.com"
	svc.hostEnv().Observe([]model.HostDetailedStatus{{Type: model.HostTypeIDE, IsInstalled: true, IsRunning: true, Version: "1.0.0", ActiveEmail: &unlistedEmail}})
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "优化这段描述"}, upstream.URL); err == nil || !strings.Contains(err.Error(), unlistedEmail) {
		t.Fatalf("expected unimported host email rejection, got %v", err)
	}
	if got := takeAuths(); len(got) != 0 {
		t.Fatalf("unimported host leaked upstream request: %v", got)
	}

	// 1c. 关闭调度 + 宿主登录 ide-host@example.com -> 即使 acc-backup 是全局 IsActive 也严格只用 acc-host
	svc.hostEnv().Observe([]model.HostDetailedStatus{{Type: model.HostTypeIDE, IsInstalled: true, IsRunning: true, Version: "1.0.0", ActiveEmail: &hostEmail}})
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "优化这段描述"}, upstream.URL); err != nil {
		t.Fatalf("expected host account optimize to succeed, got %v", err)
	}
	if got := takeAuths(); !slices.Equal(got, []string{"Bearer tok-host"}) {
		t.Fatalf("expected strict host token Bearer tok-host, got %v", got)
	}

	// 直通请求仍须记录失败，但不得给账号池留下冷却。
	mu.Lock()
	statusMode = http.StatusTooManyRequests
	mu.Unlock()
	_, _ = svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "直通请求限流"}, upstream.URL)
	if got := takeAuths(); !slices.Equal(got, []string{"Bearer tok-host"}) {
		t.Fatalf("直通限流不得跨号重试，实际请求 %d 次", len(got))
	}
	tracker := svc.accountPool.GetCooldownTracker()
	if tracker.IsCoolingDown("acc-host", "gemini") || tracker.IsCoolingDown("acc-host", "quota/gemini") {
		t.Fatal("关闭调度时的限流写入了账号池")
	}
	mu.Lock()
	statusMode = http.StatusOK
	mu.Unlock()

	// 2a. 开启调度 + 首选宿主号 Token 过期但有 RefreshToken -> 优先续期宿主号而非因备用号未过期静默切号
	if err := svc.configStore.Update(func(c *model.AppConfig) error {
		c.AccountPoolRelayConfig.Enabled = true
		c.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"acc-excluded"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.accountStore.SaveAccount(model.AccountInfo{
		ID: "acc-host", Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: hostEmail},
		Tokens: model.OAuthTokens{AccessToken: "expired-host", RefreshToken: "refresh-host", ExpiryTimestamp: 1},
	}); err != nil {
		t.Fatal(err)
	}
	origTransport := svc.clientRegistry.GetAPIClient(&model.AccountInfo{ID: "acc-host"}).Transport
	svc.clientRegistry.GetAPIClient(&model.AccountInfo{ID: "acc-host"}).Transport = serviceRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() == auth.GoogleTokenURL {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"access_token":"tok-host-renewed","expires_in":3600}`)),
				Request:    req,
			}, nil
		}
		if origTransport != nil {
			return origTransport.RoundTrip(req)
		}
		return http.DefaultTransport.RoundTrip(req)
	})
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "测试宿主号优先续期"}, upstream.URL); err != nil {
		t.Fatalf("expected host refresh to succeed: %v", err)
	}
	if got := takeAuths(); !slices.Equal(got, []string{"Bearer tok-host-renewed"}) {
		t.Fatalf("expected renewed host token instead of silent backup switch, got %v", got)
	}

	// 2b. 上游 429 与 403(ToS) 回写账号池冷却，且开启调度下自动跳过冷却与排除账号
	mu.Lock()
	statusMode = http.StatusTooManyRequests
	mu.Unlock()
	_, _ = svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "触发429冷却"}, upstream.URL)
	_ = takeAuths()
	if !svc.accountPool.GetCooldownTracker().IsCoolingDown("acc-host", "gemini") && !svc.accountPool.GetCooldownTracker().IsCoolingDown("acc-host", "quota/gemini") {
		t.Fatal("expected acc-host to enter pool cooldown after 429")
	}

	mu.Lock()
	statusMode = http.StatusForbidden
	errPayload = `{"error":{"code":403,"status":"PERMISSION_DENIED","message":"tos_denied"}}`
	mu.Unlock()
	// 此时 acc-host 已冷却、acc-excluded 已排除，唯一可用的是 acc-backup；让 acc-backup 触发 403 ToS 封禁冷却
	_, _ = svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "触发403冷却"}, upstream.URL)
	if got := takeAuths(); !slices.Equal(got, []string{"Bearer tok-backup"}) {
		t.Fatalf("expected fallback to non-excluded acc-backup while acc-host cooled down, got %v", got)
	}
	if !svc.accountPool.GetCooldownTracker().IsCoolingDown("acc-backup") {
		t.Fatal("expected acc-backup to enter forbidden cooldown after 403 tos_denied")
	}

	// 全部候选均被排除或冷却时，不得向已封禁/已排除账号发包
	mu.Lock()
	statusMode = http.StatusOK
	mu.Unlock()
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "池耗尽检查"}, upstream.URL); err == nil {
		t.Fatal("expected error when all accounts are excluded or cooling down")
	}
	if got := takeAuths(); len(got) != 0 {
		t.Fatalf("excluded/cooling-down accounts must not be called: %v", got)
	}
	svc.accountPool.ClearCooldown("acc-host")
	svc.accountPool.ClearCooldown("acc-backup")

	// 2c. 跨族隔离：Claude 冷却不得误杀 Gemini 辅助请求
	svc.accountPool.MarkCooldown("acc-host", 5*time.Minute, "claude")
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "Claude 冷却不应影响 Gemini 优化"}, upstream.URL); err != nil {
		t.Fatalf("claude cooldown must not block gemini prompt optimization: %v", err)
	}
	if got := takeAuths(); !slices.Equal(got, []string{"Bearer tok-host-renewed"}) {
		t.Fatalf("expected gemini optimize to stay on acc-host during claude cooldown, got %v", got)
	}
	svc.accountPool.ClearCooldown("acc-host")

	// 2d. 调度策略对齐（RESET_FIRST）与同会话衍生跟随：
	// - 无 ConversationID（新会话首轮前）严格按 RESET_FIRST 选周重置最早的 acc-backup，不再私自回退 IDE 宿主号；
	// - 已有会话主请求在 acc-host（Claude 组）时，同会话的 Gemini 提示词优化跟随主会话账号 acc-host；
	// - 主会话账号的 Gemini 组不可用时，安全降级到合格的 acc-backup。
	earlierReset := time.Now().Add(6 * time.Hour).Unix()
	laterReset := time.Now().Add(72 * time.Hour).Unix()
	claudeFam := "claude"
	saveDualSnapshot := func(id string, claudeReset, geminiReset int64) {
		t.Helper()
		if err := svc.accountStore.SaveQuotaSnapshot(id, model.AccountQuotaSnapshot{
			AccountID: id,
			Models: []model.ModelQuotaInfo{
				{ID: "claude-sonnet-4", Family: &claudeFam, Window: model.QuotaWindowWeekly, RemainingFraction: 0.9, Percentage: 90, ResetTimeEpochSeconds: &claudeReset},
				{ID: selected, Family: &geminiFam, Window: model.QuotaWindowWeekly, RemainingFraction: 0.9, Percentage: 90, ResetTimeEpochSeconds: &geminiReset},
			},
			Groups: []model.QuotaGroup{
				{ID: "claude", Family: "claude", Buckets: []model.ModelQuotaInfo{
					{ID: "claude-weekly", Family: &claudeFam, Window: model.QuotaWindowWeekly, RemainingFraction: 0.9, Percentage: 90, ResetTimeEpochSeconds: &claudeReset},
					{ID: "claude-5h", Family: &claudeFam, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.9, Percentage: 90, ResetTimeEpochSeconds: &claudeReset},
				}},
				{ID: "gemini", Family: "gemini", Buckets: []model.ModelQuotaInfo{
					{ID: "gemini-weekly", Family: &geminiFam, Window: model.QuotaWindowWeekly, RemainingFraction: 0.9, Percentage: 90, ResetTimeEpochSeconds: &geminiReset},
					{ID: "gemini-5h", Family: &geminiFam, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.9, Percentage: 90, ResetTimeEpochSeconds: &geminiReset},
				}},
			},
		}); err != nil {
			t.Fatal(err)
		}
	}
	saveDualSnapshot("acc-host", earlierReset, laterReset)
	saveDualSnapshot("acc-backup", laterReset, earlierReset)
	if err := svc.configStore.Update(func(c *model.AppConfig) error {
		c.AccountPoolRelayConfig.Enabled = true
		c.AccountPoolRelayConfig.Strategy = model.StrategyResetFirst
		c.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"acc-excluded"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	svc.accountPool.SetStrategy(model.StrategyResetFirst)

	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "新会话首轮前重置优先选号"}, upstream.URL); err != nil {
		t.Fatalf("RESET_FIRST sessionless optimize failed: %v", err)
	}
	if got := takeAuths(); !slices.Equal(got, []string{"Bearer tok-backup"}) {
		t.Fatalf("RESET_FIRST sessionless optimize must follow pool strategy (acc-backup), got %v", got)
	}

	const convFollow = "33333333-3333-4333-8333-333333333333"
	primaryDecision, err := svc.accountPool.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{
		ModelID: "claude-sonnet-4", SessionID: convFollow, HostAccountID: "acc-host", HostAccountEmail: hostEmail,
	})
	if err != nil || primaryDecision == nil || primaryDecision.SelectedAccount == nil || primaryDecision.SelectedAccount.ID != "acc-host" {
		t.Fatalf("expected primary Claude session to pick acc-host under RESET_FIRST, got %+v err=%v", primaryDecision, err)
	}
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "已有会话跟随主账号优化", ConversationID: convFollow}, upstream.URL); err != nil {
		t.Fatalf("session-bound optimize failed: %v", err)
	}
	if got := takeAuths(); !slices.Equal(got, []string{"Bearer tok-host-renewed"}) {
		t.Fatalf("session-bound optimize must follow primary session account acc-host, got %v", got)
	}

	svc.accountPool.MarkCooldown("acc-host", 5*time.Minute, "gemini")
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "主账号辅助模型冷却时安全降级", ConversationID: convFollow}, upstream.URL); err != nil {
		t.Fatalf("fallback optimize failed when primary gemini cooled down: %v", err)
	}
	if got := takeAuths(); !slices.Equal(got, []string{"Bearer tok-backup"}) {
		t.Fatalf("expected fallback to acc-backup when primary gemini cooled down, got %v", got)
	}
	svc.accountPool.ClearCooldown("acc-host")

	if err := svc.configStore.Update(func(c *model.AppConfig) error {
		c.AccountPoolRelayConfig.Strategy = model.StrategyFailoverRelay
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	svc.accountPool.SetStrategy(model.StrategyFailoverRelay)

	// 3. 验证 HUD 官方直连 1.5s 冷却与最大 2 路并发门控
	svc.optimizeGuard.Cooldown = 200 * time.Millisecond
	const convThrottle = "22222222-2222-4222-8222-222222222222"
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "首次点击", ConversationID: convThrottle}, upstream.URL); err != nil {
		t.Fatalf("first HUD optimize failed: %v", err)
	}
	if _, err := svc.assist().OptimizeAt(ideCtx, model.PromptOptimizeRequest{Text: "立即连点", ConversationID: convThrottle}, upstream.URL); err == nil || !strings.Contains(err.Error(), "频繁") {
		t.Fatalf("expected rapid second HUD click to be throttled, got %v", err)
	}

	svc.optimizeGuard.Cooldown = -1
	gate := make(chan struct{})
	mu.Lock()
	blockCh = gate
	mu.Unlock()
	var wg sync.WaitGroup
	errs := make(chan error, 3)
	for i := range 3 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, err := svc.assist().OptimizeAt(context.Background(), model.PromptOptimizeRequest{
				Text: fmt.Sprintf("并发请求 %d", idx),
			}, upstream.URL)
			errs <- err
		}(i)
	}
	// 等待超额请求明确被拒后再放行，不能在第三个 goroutine 开始前就释放两个槽位。
	rejected := 0
	select {
	case err := <-errs:
		if err != nil && strings.Contains(err.Error(), "请求较多") {
			rejected++
		} else {
			t.Errorf("expected concurrency rejection, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("timeout while waiting for concurrency rejection")
	}
	close(gate)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil && strings.Contains(err.Error(), "请求较多") {
			rejected++
		}
	}
	if rejected != 1 {
		t.Fatalf("expected exactly 1 of 3 concurrent official requests rejected by concurrency cap, got %d", rejected)
	}
}
