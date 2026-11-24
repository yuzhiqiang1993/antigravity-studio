package proxy

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestDetectIsSubagentIgnoresBackgroundMonitoringAndCompression(t *testing.T) {
	cases := []struct {
		name string
		body string
		want bool
	}{
		{
			name: "agent_monitoring containing subagent prompt keywords",
			body: `{"requestType":"agent_monitoring","requestId":"agent_monitoring/8a0298ef","request":{"contents":[{"role":"user","parts":[{"text":"You are a specialized agent. reply to your parent."}]}]}}`,
			want: false,
		},
		{
			name: "checkpoint compression containing subagent text",
			body: `{"requestId":"checkpoint/12345","request":{"contents":[{"role":"user","parts":[{"text":"Message from Parent Agent"}]}]}}`,
			want: false,
		},
		{
			name: "compacted conversation summary quoting parent marker",
			body: `{"requestId":"agent/779e8e26-9890-48c4-8416-9f87d834cff2/42","request":{"contents":[{"role":"user","parts":[{"text":"<CONTEXT_SUMMARY>\nRead Message from Parent Agent and pipeline coordinator rules\n</CONTEXT_SUMMARY>"}]}]}}`,
			want: false,
		},
		{
			name: "real agent subagent prompt",
			body: `{"requestId":"agent/779e8e26-9890-48c4-8416-9f87d834cff2/1","request":{"contents":[{"role":"user","parts":[{"text":"You are a specialized research agent. reply to your parent."}]}]}}`,
			want: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/v1internal:streamGenerateContent", strings.NewReader(tc.body))
			if got := requestctx.DetectIsSubagent(req, "", []byte(tc.body)); got != tc.want {
				t.Fatalf("DetectIsSubagent() = %v, want %v", got, tc.want)
			}
		})
	}

	t.Run("root session owning subagents directory is never flagged as subagent by body text", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		const rootConv = "conv-root-coordinator-01"
		if err := os.MkdirAll(filepath.Join(home, ".gemini", "antigravity", "brain", rootConv, ".system_generated", "subagents"), 0o755); err != nil {
			t.Fatal(err)
		}
		body := `{"request":{"contents":[{"role":"user","parts":[{"text":"Please check pipeline coordinator and message from parent agent"}]}]}}`
		req := httptest.NewRequest(http.MethodPost, "/v1internal:streamGenerateContent", strings.NewReader(body))
		if requestctx.DetectIsSubagent(req, rootConv, []byte(body)) {
			t.Fatal("expected root conversation owning subagents dir to return isSubagent=false")
		}
	})
}

func newSubagentPolicyTestEnv(t *testing.T) (*Server, *store.ConfigStore, *store.ActivityStore, map[string]string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root)
	paths := store.NewAppDataPaths(root)
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = actStore.Close() })

	acc := model.AccountInfo{
		ID:       "acc-1",
		IsActive: true,
		Status:   model.AccountStatusActive,
		Profile:  model.AccountProfile{Email: "user@example.invalid"},
		Tokens: model.OAuthTokens{
			AccessToken:     "official-token",
			RefreshToken:    "official-refresh",
			ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
		},
	}
	if err := accStore.SaveAccounts([]model.AccountInfo{acc}); err != nil {
		t.Fatal(err)
	}
	geminiFamily, argonFamily := "gemini", model.QuotaGroupGeminiArgon
	reset := time.Now().Add(time.Hour).Unix()
	if err := accStore.SaveQuotaSnapshot(acc.ID, model.AccountQuotaSnapshot{
		AccountID: acc.ID,
		FetchedAt: time.Now().UnixMilli(),
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-4-argon-medium", Family: &argonFamily, Window: model.QuotaWindowWeekly, Percentage: 80, RemainingFraction: 0.8, ResetTimeEpochSeconds: &reset},
			{ID: "gemini-3.5-flash-lite", Family: &geminiFamily, Window: model.QuotaWindowWeekly, Percentage: 80, RemainingFraction: 0.8, ResetTimeEpochSeconds: &reset},
			{ID: "gemini-3.8-flash-high", Family: &geminiFamily, Window: model.QuotaWindowWeekly, Percentage: 80, RemainingFraction: 0.8, ResetTimeEpochSeconds: &reset},
			{ID: "gemini-3.8-flash-tiered", Family: &geminiFamily, Window: model.QuotaWindowWeekly, Percentage: 80, RemainingFraction: 0.8, ResetTimeEpochSeconds: &reset},
			{ID: "gemini-3.8-flash-5h", Family: &geminiFamily, Window: model.QuotaWindowFiveHour, Percentage: 80, RemainingFraction: 0.8, ResetTimeEpochSeconds: &reset},
			{ID: "gemini-2.5-pro", Family: &geminiFamily, Window: model.QuotaWindowWeekly, Percentage: 80, RemainingFraction: 0.8, ResetTimeEpochSeconds: &reset},
			{ID: "gemini-3.1-flash-image", Family: &geminiFamily, Window: model.QuotaWindowWeekly, Percentage: 80, RemainingFraction: 0.8, ResetTimeEpochSeconds: &reset},
		},
	}); err != nil {
		t.Fatal(err)
	}

	probe := catalog.NewProbe()
	if err := probe.SetRawCatalog(`{"response":{"models":{
		"gemini-4-argon-medium":{"model":"MODEL_PLACEHOLDER_M418","displayName":"Gemini 4 Argon (Medium)","supportsThinking":true,"thinkingLevel":2},
		"gemini-3.8-flash-high":{"model":"MODEL_PLACEHOLDER_M318","displayName":"Gemini 3.8 Flash (High)","supportsThinking":true,"thinkingLevel":3},
		"gemini-3.8-flash-tiered":{"model":"MODEL_PLACEHOLDER_M322","displayName":"Gemini 3.8 Flash Tiered","supportsThinking":true,"thinkingLevel":3},
		"gemini-2.5-pro":{"model":"MODEL_GOOGLE_GEMINI_2_5_PRO","displayName":"Gemini 2.5 Pro","supportsThinking":true,"thinkingBudget":1024},
		"gemini-3.1-flash-image":{"model":"MODEL_PLACEHOLDER_M309","displayName":"Gemini 3.1 Flash Image","supportsImages":true}
	}}}`, nil); err != nil {
		t.Fatal(err)
	}

	parentMap := map[string]string{}
	srv := &Server{
		configStore:   cfgStore,
		accountStore:  accStore,
		activityStore: actStore,
		accountPool:   pool.NewAccountPool(accStore, pool.WithConfigStore(cfgStore)),
		catalogProbe:  probe,
		parentSessionResolver: func(sessionID string) string {
			return parentMap[sessionID]
		},
	}
	return srv, cfgStore, actStore, parentMap
}

func TestSubagentModelPolicyGatewayRoutingMatrix(t *testing.T) {
	srv, cfgStore, actStore, parentMap := newSubagentPolicyTestEnv(t)

	const (
		parentSID = "65a6f92e-483c-4acb-a655-d6a5260b6651"
		childSID  = "779e8e26-9890-48c4-8416-9f87d834cff2"
	)
	parentMap[childSID] = parentSID

	var officialBodies []map[string]any
	officialUpstream := captureSubagentUpstream(t, &officialBodies, `{"response":{"modelVersion":"upstream-official","candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]}}]}}`)
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", officialUpstream.URL)
	srv.httpClient = officialUpstream.Client()

	var byokBodies []map[string]any
	byokUpstream := captureSubagentUpstream(t, &byokBodies, `{"id":"chatcmpl-1","model":"deepseek-v3","choices":[{"index":0,"message":{"role":"assistant","content":"byok ok"},"finish_reason":"stop"}]}`)

	configureSubagentBYOK(t, cfgStore, byokUpstream.URL)

	sendCloudCode := cloudCodeSender(t, srv)

	// 1. Custom 官方模型（Argon Medium -> Flash High），同时验证思考档位从 MEDIUM 校准为 HIGH，且不误伤 agent_monitoring。
	flashTarget := "gemini-3.8-flash-high"
	if err := cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.SubagentModelPolicy = model.SubagentModelPolicy{Mode: model.SubagentModelModeCustom, ModelID: &flashTarget}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// 1a. 后台 agent_monitoring 携带子代理特征词：不得被重写
	rec := sendCloudCode("", "gemini-3.5-flash-lite", "agent_monitoring", "agent_monitoring/1", "thinkingLevel", "MINIMAL", "You are a specialized agent. reply to your parent.")
	if rec.Code != http.StatusOK || len(officialBodies) != 1 || officialBodies[0]["model"] != "gemini-3.5-flash-lite" {
		t.Fatalf("agent_monitoring was unexpectedly rewritten: code=%d bodies=%+v", rec.Code, officialBodies)
	}

	// 1b. 主会话请求：不得被重写，且记录主会话当前模型
	rec = sendCloudCode(parentSID, "gemini-4-argon-medium", "agent", "agent/"+parentSID+"/1", "thinkingLevel", "MEDIUM", "spawn subagent")
	if rec.Code != http.StatusOK || officialBodies[1]["model"] != "gemini-4-argon-medium" {
		t.Fatalf("parent session rewritten: code=%d body=%+v", rec.Code, officialBodies[1])
	}

	// 1c. 子代理请求（默认 inherit 携带父模型 Argon Medium）：网关实时重写为 gemini-3.8-flash-high 并校准 thinkingLevel=HIGH
	rec = sendCloudCode(childSID, "gemini-4-argon-medium", "agent", "agent/"+childSID+"/1", "thinkingLevel", "MEDIUM", "hello from subagent")
	if rec.Code != http.StatusOK || officialBodies[2]["model"] != "gemini-3.8-flash-high" {
		t.Fatalf("subagent official->official failed: code=%d body=%+v", rec.Code, officialBodies[2])
	}
	reqMap := officialBodies[2]["request"].(map[string]any)
	genMap := reqMap["generationConfig"].(map[string]any)
	tcMap := genMap["thinkingConfig"].(map[string]any)
	if tcMap["thinkingLevel"] != "HIGH" {
		t.Fatalf("expected thinkingLevel calibrated to HIGH, got %+v", tcMap)
	}

	// 1d. Custom 官方预算型模型（gemini-2.5-pro）：thinkingLevel 应切换为 thinkingBudget=1024
	pro25 := "gemini-2.5-pro"
	_ = cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.SubagentModelPolicy = model.SubagentModelPolicy{Mode: model.SubagentModelModeCustom, ModelID: &pro25}
		return nil
	})
	rec = sendCloudCode(childSID, "gemini-4-argon-medium", "agent", "agent/"+childSID+"/2", "thinkingLevel", "MEDIUM", "budget model test")
	tcPro := officialBodies[3]["request"].(map[string]any)["generationConfig"].(map[string]any)["thinkingConfig"].(map[string]any)
	if officialBodies[3]["model"] != "gemini-2.5-pro" || tcPro["thinkingLevel"] != nil || tcPro["thinkingBudget"] != float64(1024) {
		t.Fatalf("expected thinkingBudget=1024 without thinkingLevel, got model=%v tc=%+v", officialBodies[3]["model"], tcPro)
	}

	// 2. Custom BYOK 模型（主会话官方 Argon Medium -> 子代理不支持推理的 BYOK DeepSeek V3）：
	// 源模型遗留的 thinkingLevel 必须被剥离，否则 ResolveExecution 会因不支持推理返回 400。
	byokTarget := "byok-deepseek-v3"
	_ = cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.SubagentModelPolicy = model.SubagentModelPolicy{Mode: model.SubagentModelModeCustom, ModelID: &byokTarget}
		return nil
	})
	rec = sendCloudCode(childSID, "gemini-4-argon-medium", "agent", "agent/"+childSID+"/3", "thinkingLevel", "MEDIUM", "official to byok")
	if rec.Code != http.StatusOK || len(byokBodies) != 1 || byokBodies[0]["model"] != "deepseek-v3" {
		t.Fatalf("subagent official->BYOK failed: code=%d resp=%s byokBodies=%+v", rec.Code, rec.Body.String(), byokBodies)
	}

	// 3. 主会话 BYOK (byok-deepseek-v3) -> 子代理全局指定官方模型 (gemini-3.8-flash-high)：应留在官方链路
	_ = cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.SubagentModelPolicy = model.SubagentModelPolicy{Mode: model.SubagentModelModeCustom, ModelID: &flashTarget}
		return nil
	})
	rec = sendCloudCode(childSID, "byok-deepseek-v3", "agent", "agent/"+childSID+"/4", "thinkingBudget", -1, "byok to official")
	tcFromBYOK := officialBodies[4]["request"].(map[string]any)["generationConfig"].(map[string]any)["thinkingConfig"].(map[string]any)
	if rec.Code != http.StatusOK || officialBodies[4]["model"] != "gemini-3.8-flash-high" || tcFromBYOK["thinkingBudget"] != nil || tcFromBYOK["thinkingLevel"] != "HIGH" {
		t.Fatalf("subagent BYOK->official failed: code=%d body=%+v", rec.Code, officialBodies[4])
	}

	// 4. 目标模型已失效（已删除/禁用的 byok-* 或本地禁用的官方模型）：自动回退原请求模型，绝不把失效 byok ID 漏给官方上游
	deadBYOK := "byok-deleted-variant"
	_ = cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.SubagentModelPolicy = model.SubagentModelPolicy{Mode: model.SubagentModelModeCustom, ModelID: &deadBYOK}
		return nil
	})
	rec = sendCloudCode(childSID, "gemini-4-argon-medium", "agent", "agent/"+childSID+"/5", "thinkingLevel", "MEDIUM", "fallback test")
	if rec.Code != http.StatusOK || officialBodies[5]["model"] != "gemini-4-argon-medium" {
		t.Fatalf("expected fallback to original model on dead BYOK target, got code=%d body=%+v", rec.Code, officialBodies[5])
	}

	// 5. Inherit（跟随主模型）：子代理若因显式档位发来 gemini-3.8-flash-tiered，网关强制对齐回父会话的 gemini-4-argon-medium
	_ = cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.SubagentModelPolicy = model.SubagentModelPolicy{Mode: model.SubagentModelModeInherit}
		return nil
	})
	rec = sendCloudCode(childSID, "gemini-3.8-flash-tiered", "agent", "agent/"+childSID+"/6", "thinkingLevel", "HIGH", "inherit align test")
	tcInherit := officialBodies[6]["request"].(map[string]any)["generationConfig"].(map[string]any)["thinkingConfig"].(map[string]any)
	if rec.Code != http.StatusOK || officialBodies[6]["model"] != "gemini-4-argon-medium" || tcInherit["thinkingLevel"] != "MEDIUM" {
		t.Fatalf("inherit mode failed to align with parent model: code=%d body=%+v", rec.Code, officialBodies[6])
	}

	checkRewrittenSubagentLog(t, actStore, childSID)
}

func TestResolveOfficialThinkingSpecRegistryAndZeroHardcode(t *testing.T) {
	reg := store.NewOfficialIdentityRegistry("")
	t.Cleanup(store.SetDefaultOfficialIdentityRegistry(reg))

	reg.LearnFromCatalogModels([]model.OfficialCatalogModel{
		{
			CatalogModelID: "gemini-4-argon-medium",
			RuntimeModelID: "MODEL_PLACEHOLDER_M418",
			DisplayName:    "Gemini 4 Argon (Medium)",
		},
		{
			CatalogModelID: "gemini-3-flash",
			RuntimeModelID: "MODEL_PLACEHOLDER_M18",
			DisplayName:    "Gemini 3 Flash",
		},
		{
			CatalogModelID: "tab_jump_flash_lite_preview",
			RuntimeModelID: "MODEL_PLACEHOLDER_M28",
		},
		{
			CatalogModelID: "gemini-3.1-flash-image",
			RuntimeModelID: "MODEL_PLACEHOLDER_M21",
		},
	})

	// 1. 离线且无真实目录时，不再对具体型号硬编码预算或档位；未知或仅剥离出无档位规范基名的 ID 统一返回 keep。
	for _, id := range []string{"gemini-2.5-pro", "gpt-oss-120b", "gemini-2.5-flash", "gemini-3-flash", "unknown-future-model", "MODEL_PLACEHOLDER_M418"} {
		if spec := resolveOfficialThinkingSpec(id, nil); spec.mode != "keep" {
			t.Fatalf("offline %s spec = %+v, want keep", id, spec)
		}
	}

	// 2. 纯档位词缀、括号窗口剥离与结构化非推理前缀仍正常工作，且支持通过注册表展开非推理/内部占位符。
	cases := []struct {
		id    string
		mode  string
		level string
	}{
		{"custom-low", "level", "LOW"},
		{"custom-lite", "level", "LOW"},
		{"custom-medium", "level", "MEDIUM"},
		{"custom-high[1m]", "level", "HIGH"},
		{"custom-tiered", "level", "HIGH"},
		{"MODEL_PLACEHOLDER_M28", "none", ""},
		{"MODEL_PLACEHOLDER_M21", "none", ""},
		{"tab_jump_flash_lite_preview", "none", ""},
		{"chat_20706", "none", ""},
		{"custom-image", "none", ""},
	}
	for _, tc := range cases {
		spec := resolveOfficialThinkingSpec(tc.id, nil)
		if spec.mode != tc.mode || spec.level != tc.level {
			t.Fatalf("resolveOfficialThinkingSpec(%s) = %+v, want mode=%s level=%s", tc.id, spec, tc.mode, tc.level)
		}
	}

	// 3. 接入真实目录时，优先通过注册表展开或运行时 ID 匹配读取目录真实 ReasoningProfile。
	probe := catalog.NewProbe()
	if err := probe.SetRawCatalog(`{"models":{
		"gemini-3-flash":{"displayName":"Gemini 3 Flash","supportsThinking":true,"thinkingLevel":3},
		"gemini-4-argon-medium":{"model":"MODEL_PLACEHOLDER_M418","displayName":"Gemini 4 Argon (Medium)","supportsThinking":true,"thinkingLevel":2},
		"custom-budget-only":{"model":"MODEL_PLACEHOLDER_M777","displayName":"Budget Model","supportsThinking":true,"thinkingBudget":2048}
	}}`, nil); err != nil {
		t.Fatal(err)
	}
	reg.LearnFromCatalogModels(probe.IdentityModels())

	if spec := resolveOfficialThinkingSpec("MODEL_PLACEHOLDER_M18", nil, probe); spec.mode != "level" || spec.level != "HIGH" {
		t.Fatalf("catalog expanded M18 spec = %+v, want HIGH", spec)
	}
	if spec := resolveOfficialThinkingSpec("MODEL_PLACEHOLDER_M418", nil, probe); spec.mode != "level" || spec.level != "MEDIUM" {
		t.Fatalf("catalog M418 spec = %+v, want MEDIUM", spec)
	}
	if spec := resolveOfficialThinkingSpec("MODEL_PLACEHOLDER_M777", nil, probe); spec.mode != "budget" || spec.budget != 2048 {
		t.Fatalf("catalog expanded M777 spec = %+v, want budget=2048", spec)
	}
}

var _ = (*Server)(nil)

func configureSubagentBYOK(t *testing.T, cfgStore *store.ConfigStore, url string) {
	t.Helper()
	apiKey := "sk-test"
	bindingID := "b-ds"
	supportedFalse := false
	if err := cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.Providers = []model.Provider{{
			ID:       "p-ds",
			Name:     "DeepSeek",
			Protocol: model.ProtocolOpenAIChatCompletions,
			BaseURL:  url + "/v1",
			APIKey:   &apiKey,
			Enabled:  true,
		}}
		cfg.ProviderModelBindings = []model.ProviderModelBinding{{
			BindingID:        bindingID,
			ProviderConfigID: "p-ds",
			ProviderModelID:  "deepseek-v3",
			DisplayName:      "DeepSeek V3",
			Enabled:          true,
			Capabilities: model.ModelCapabilities{
				Roles:     []model.ModelRole{model.ModelRoleAgent},
				Reasoning: model.ReasoningCapability{Supported: &supportedFalse},
			},
		}}
		cfg.ModelRouteVariants = []model.ModelRouteVariant{{
			VariantID:      "v-ds",
			BindingID:      &bindingID,
			CatalogModelID: "byok-deepseek-v3",
			RuntimeModelID: "byok-deepseek-v3",
			DisplayName:    "DeepSeek V3",
			Kind:           model.ModelVariantDirect,
			Enabled:        true,
		}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

}

func checkRewrittenSubagentLog(t *testing.T, actStore *store.ActivityStore, childSID string) {
	t.Helper()
	// 验证活动日志归因：requested_model_id 保留宿主原始模型，model_id 为重写后模型
	foundByokRewriteLog := false
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !foundByokRewriteLog {
		page, err := actStore.QueryLogs(1, 20, childSID, "", 0)
		if err != nil {
			t.Fatalf("query subagent activity logs: %v", err)
		}
		for _, item := range page.Items {
			if !item.IsSubagent {
				t.Fatalf("expected subagent log IsSubagent=true: %+v", item)
			}
			if item.ModelID != nil && *item.ModelID == "byok-deepseek-v3" && item.ModelIdentityJSON != nil {
				if strings.Contains(*item.ModelIdentityJSON, `"requested_model_id":"gemini-4-argon-medium"`) {
					foundByokRewriteLog = true
				}
			}
		}
		if !foundByokRewriteLog {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if !foundByokRewriteLog {
		t.Fatalf("expected BYOK rewritten subagent log to preserve requested_model_id=gemini-4-argon-medium")
	}

}

func cloudCodeSender(t *testing.T, srv *Server) func(string, string, string, string, string, any, string) *httptest.ResponseRecorder {
	return func(sessionID, modelID, reqType, reqID, thinkingKey string, thinkingVal any, text string) *httptest.ResponseRecorder {
		t.Helper()
		tc := map[string]any{"includeThoughts": true}
		if thinkingKey != "" {
			tc[thinkingKey] = thinkingVal
		}
		payload := map[string]any{
			"project":     "aicode-consumers",
			"requestType": reqType,
			"requestId":   reqID,
			"model":       modelID,
			"request": map[string]any{
				"contents":         []any{map[string]any{"role": "user", "parts": []any{map[string]any{"text": text}}}},
				"generationConfig": map[string]any{"thinkingConfig": tc},
			},
		}
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(string(raw))).WithContext(context.Background())
		req.Header.Set("Authorization", "Bearer official-token")
		if sessionID != "" {
			req.Header.Set("X-Session-Id", sessionID)
		}
		rec := httptest.NewRecorder()
		srv.handleOfficialRequest(rec, req)
		return rec
	}
}

func captureSubagentUpstream(t *testing.T, bodies *[]map[string]any, response string) *httptest.Server {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var decoded map[string]any
		_ = json.Unmarshal(raw, &decoded)
		*bodies = append(*bodies, decoded)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(upstream.Close)
	return upstream
}

func TestSubagentRoleRulesPriorityAndFallback(t *testing.T) {
	srv, cfgStore, _, _ := newSubagentPolicyTestEnv(t)
	flashModel := "gemini-3.8-flash-high"
	proModel := "gemini-2.5-pro"
	disabledModel := "gemini-disabled-custom"
	if err := cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.DisabledOfficialCatalogModelIDs = []string{disabledModel}
		cfg.SubagentModelPolicy = model.SubagentModelPolicy{
			Mode:    model.SubagentModelModeCustom,
			ModelID: &flashModel,
			RoleRules: []model.SubagentRoleRule{
				{ID: "r1", Match: "role:research", Mode: model.SubagentModelModeInherit, Enabled: true},
				{ID: "r2", Match: "type:DeepInvestigatorWorkerL0", Mode: model.SubagentModelModeCustom, ModelID: &proModel, Enabled: true},
				{ID: "r3", Match: "role:browser", Mode: model.SubagentModelModeOfficialDefault, Enabled: true},
				{ID: "r4", Match: "type:BrokenCustom", Mode: model.SubagentModelModeCustom, ModelID: &disabledModel, Enabled: true},
			},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	srv.mainSessionModels.Record("main-conv-1", "gemini-4-argon-medium")
	srv.SetSubagentIdentityResolver(func(sessionID string) model.SubagentIdentity {
		switch sessionID {
		case "child-exact":
			return model.SubagentIdentity{IsSubagent: true, ParentSessionID: "main-conv-1", TypeName: "DeepInvestigatorWorkerL0", Role: "Deep Research"}
		case "child-bucket":
			return model.SubagentIdentity{IsSubagent: true, ParentSessionID: "main-conv-1", TypeName: "research", Role: "Repo Explorer"}
		case "child-browser":
			return model.SubagentIdentity{IsSubagent: true, ParentSessionID: "main-conv-1", TypeName: "browser", Role: "Browser"}
		case "child-broken":
			return model.SubagentIdentity{IsSubagent: true, ParentSessionID: "main-conv-1", TypeName: "BrokenCustom", Role: "Worker"}
		default:
			return model.SubagentIdentity{}
		}
	})

	cfg := cfgStore.Get()

	// 1. 精确 type 规则优先于 role:research 桶规则
	reqExact := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", nil)
	sessExact := srv.resolveRequestSessionContext(reqExact, nil, "/v1internal:generateContent", "child-exact", "gemini-3.8-flash-high")
	decExact := srv.resolveSubagentPolicyDecision(cfg, "gemini-3.8-flash-high", &sessExact)
	if !decExact.Applied || decExact.TargetModelID != "gemini-2.5-pro" || decExact.PolicyMatch != "type:DeepInvestigatorWorkerL0" {
		t.Fatalf("exact rule decision = %+v", decExact)
	}

	// 2. 命中 role:research -> 覆盖全局 custom，执行 inherit 跟随主会话模型
	sessBucket := srv.resolveRequestSessionContext(httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", nil), nil, "/v1internal:generateContent", "child-bucket", "gemini-3.8-flash-high")
	decBucket := srv.resolveSubagentPolicyDecision(cfg, "gemini-3.8-flash-high", &sessBucket)
	if !decBucket.Applied || decBucket.TargetModelID != "gemini-4-argon-medium" || decBucket.PolicyMatch != "role:research" {
		t.Fatalf("role bucket inherit decision = %+v", decBucket)
	}

	// 3. 命中 role:browser -> 显式 official_default 阻止继续下落至全局 custom
	sessBrowser := srv.resolveRequestSessionContext(httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", nil), nil, "/v1internal:generateContent", "child-browser", "gemini-2.5-pro")
	decBrowser := srv.resolveSubagentPolicyDecision(cfg, "gemini-2.5-pro", &sessBrowser)
	if decBrowser.Applied || decBrowser.PolicyMatch != "role:browser" {
		t.Fatalf("browser official_default must stop fallback: %+v", decBrowser)
	}

	// 4. 失效 custom 规则安全回退到全局 custom 兜底策略
	sessBroken := srv.resolveRequestSessionContext(httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", nil), nil, "/v1internal:generateContent", "child-broken", "gemini-2.5-pro")
	decBroken := srv.resolveSubagentPolicyDecision(cfg, "gemini-2.5-pro", &sessBroken)
	if !decBroken.Applied || decBroken.TargetModelID != "gemini-3.8-flash-high" || decBroken.PolicyMatch != "global:custom" {
		t.Fatalf("broken rule should fallback to global custom: %+v", decBroken)
	}
}
