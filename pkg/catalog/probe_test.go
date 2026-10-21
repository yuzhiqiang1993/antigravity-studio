package catalog

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// officialCatalogFixture 构造一份贴近 Google 官方 fetchAvailableModels 真实响应结构的报文。
//
// 结构参考：`{response: {models: {...}, deprecatedModelIds: {...}, agentModelSorts: [...], tieredModelIds: {...}}}`
func officialCatalogFixture() string {
	return `{
	  "response": {
	    "defaultAgentModelId": "gemini-3.8-flash",
	    "endpoint": "https://daily-cloudcode-pa.googleapis.com/v1internal",
	    "deprecatedModelIds": {
	      "gemini-2.0-flash": {"replacement_catalog_model_id": "gemini-3.8-flash"}
	    },
	    "agentModelSorts": [
	      {
	        "groups": [
	          {"modelIds": ["gemini-3.8-flash", "claude-sonnet-4.6"]}
	        ]
	      }
	    ],
	    "tieredModelIds": {
	      "pro": ["gemini-3.1-pro"],
	      "flash": ["gemini-3.8-flash"]
	    },
	    "models": {
	      "gemini-3.8-flash": {
	        "displayName": "Gemini 3.8 Flash",
	        "model": "gemini-3-8-flash",
	        "vertexModelId": "gemini-3.8-flash-001",
	        "canonicalModelId": "gemini-3.8-flash",
	        "version": "3.8",
	        "apiProvider": "google",
	        "modelProvider": "Google DeepMind",
	        "thinkingBudget": 8192,
	        "minThinkingBudget": 1024,
	        "thinkingLevel": "high",
	        "maxTokens": 65536,
	        "maxContextWindow": 1048576,
	        "maxInputTokens": 1048576,
	        "outputTokenLimit": 65536,
	        "supportsImages": true,
	        "supportsTools": true,
	        "supportsThinking": true,
	        "recommended": true,
	        "quotaInfo": {"remainingFraction": 0.75, "resetTime": "2026-10-17T00:00:00Z"},
	        "tags": {"title": "极速推理", "description": "低延迟高吞吐"}
	      },
	      "gemini-3.1-pro": {
	        "displayName": "Gemini 3.1 Pro",
	        "model": "gemini-3-1-pro",
	        "vertexModelId": "gemini-3.1-pro-001",
	        "maxContextWindow": 2097152,
	        "supportsImages": true,
	        "supportsTools": true,
	        "supportsThinking": true,
	        "recommended": true
	      },
	      "claude-sonnet-4.6": {
	        "displayName": "Claude Sonnet 4.6",
	        "vertexModelId": "claude-sonnet-4-6-001",
	        "maxContextWindow": 200000,
	        "supportsImages": true,
	        "supportsTools": true,
	        "supportsThinking": false
	      },
	      "gemini-2.0-flash": {
	        "displayName": "Gemini 2.0 Flash (Legacy)",
	        "maxContextWindow": 1048576
	      }
	    }
	  }
	}`
}

// TestParseCatalogSnapshot_RealStructure 验证真实报文结构的完整解析。
func TestParseCatalogSnapshot_RealStructure(t *testing.T) {
	snapshot, err := ParseCatalogSnapshot(officialCatalogFixture())
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}

	if len(snapshot.Models) != 4 {
		t.Fatalf("期望解析出 4 个模型，实际 %d 个", len(snapshot.Models))
	}

	byID := map[string]model.OfficialCatalogModel{}
	for _, m := range snapshot.Models {
		byID[m.CatalogModelID] = m
	}

	flash, ok := byID["gemini-3.8-flash"]
	if !ok {
		t.Fatal("缺少 gemini-3.8-flash 模型")
	}

	// 基础字段
	if flash.DisplayName != "Gemini 3.8 Flash" {
		t.Errorf("DisplayName = %q，期望 %q", flash.DisplayName, "Gemini 3.8 Flash")
	}
	if flash.ProviderVendor != "Google DeepMind" {
		t.Errorf("ProviderVendor = %q，期望 %q", flash.ProviderVendor, "Google DeepMind")
	}
	if flash.CatalogAPIProvider != "google" {
		t.Errorf("CatalogAPIProvider = %q，期望 %q", flash.CatalogAPIProvider, "google")
	}

	// RuntimeModelID 保留原始格式（1:1 对齐 Kotlin normalizeModelId，不做格式转换）
	if flash.RuntimeModelID != "gemini-3-8-flash" {
		t.Errorf("RuntimeModelID = %q，期望 %q（应保留原始横杠格式）", flash.RuntimeModelID, "gemini-3-8-flash")
	}

	// token 限制：contextWindow 应取 maxContextWindow
	if flash.ContextWindow == nil || *flash.ContextWindow != 1048576 {
		t.Errorf("ContextWindow = %v，期望 1048576", flash.ContextWindow)
	}
	if flash.OutputTokenLimit == nil || *flash.OutputTokenLimit != 65536 {
		t.Errorf("OutputTokenLimit = %v，期望 65536", flash.OutputTokenLimit)
	}

	// 能力标志
	if !flash.SupportsVision || !flash.SupportsTools || !flash.SupportsReasoning {
		t.Errorf("能力标志错误: vision=%v tools=%v reasoning=%v",
			flash.SupportsVision, flash.SupportsTools, flash.SupportsReasoning)
	}

	// 思考推理等级
	if flash.ReasoningProfile == nil {
		t.Fatal("ReasoningProfile 不应为 nil")
	}
	if flash.ReasoningProfile.Level == nil || *flash.ReasoningProfile.Level != "High" {
		t.Errorf("ReasoningLevel = %v，期望 High", flash.ReasoningProfile.Level)
	}
	if flash.ReasoningProfile.BudgetTokens == nil || *flash.ReasoningProfile.BudgetTokens != 8192 {
		t.Errorf("BudgetTokens = %v，期望 8192", flash.ReasoningProfile.BudgetTokens)
	}

	// 配额信息
	if flash.QuotaInfo == nil || flash.QuotaInfo.RemainingFraction == nil {
		t.Fatal("QuotaInfo 解析失败")
	}
	if *flash.QuotaInfo.RemainingFraction != 0.75 {
		t.Errorf("RemainingFraction = %v，期望 0.75", *flash.QuotaInfo.RemainingFraction)
	}

	// 标签
	if flash.Tags == nil || flash.Tags.Title != "极速推理" {
		t.Errorf("Tags 解析失败: %+v", flash.Tags)
	}

	// 排序权重：flash 在 agentModelSorts 中排第 0 位
	if flash.AgentSortOrder == nil || *flash.AgentSortOrder != 0 {
		t.Errorf("AgentSortOrder = %v，期望 0", flash.AgentSortOrder)
	}

	// tier 分组
	if len(flash.TierGroupIDs) != 1 || flash.TierGroupIDs[0] != "flash" {
		t.Errorf("TierGroupIDs = %v，期望 [flash]", flash.TierGroupIDs)
	}

	// 身份解析状态
	if flash.IdentityResolution.Status != model.IdentityStatusResolved {
		t.Errorf("IdentityStatus = %q，期望 RESOLVED", flash.IdentityResolution.Status)
	}
	if flash.IdentityResolution.Confidence != model.IdentityConfidenceExact {
		t.Errorf("IdentityConfidence = %q，期望 EXACT", flash.IdentityResolution.Confidence)
	}
}

// TestParseCatalogSnapshot_DeprecatedReplacement 验证废弃模型的替换关系解析。
func TestParseCatalogSnapshot_DeprecatedReplacement(t *testing.T) {
	snapshot, err := ParseCatalogSnapshot(officialCatalogFixture())
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}

	byID := map[string]model.OfficialCatalogModel{}
	for _, m := range snapshot.Models {
		byID[m.CatalogModelID] = m
	}

	legacy, ok := byID["gemini-2.0-flash"]
	if !ok {
		t.Fatal("缺少 gemini-2.0-flash 模型")
	}
	if !legacy.IsDeprecated {
		t.Error("gemini-2.0-flash 应被标记为已废弃")
	}
	if legacy.ReplacementCatalogID != "gemini-3.8-flash" {
		t.Errorf("ReplacementCatalogID = %q，期望 gemini-3.8-flash", legacy.ReplacementCatalogID)
	}

	// 替换关系表
	found := false
	for _, r := range snapshot.Replacements {
		if r.CatalogModelID == "gemini-2.0-flash" && r.ReplacementCatalogID == "gemini-3.8-flash" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("Replacements 缺少 gemini-2.0-flash → gemini-3.8-flash 映射，实际: %+v", snapshot.Replacements)
	}
}

// TestParseCatalogSnapshot_RoleFallback 验证无 role 元数据时回退为 ["agent"]，存在元数据时严格隔离。
func TestParseCatalogSnapshot_RoleFallback(t *testing.T) {
	// 1. 无任何 role 元数据时，回退为 ["agent"]
	noRoleJSON := `{
	  "response": {
	    "models": {
	      "model-a": {"displayName": "Model A"},
	      "model-b": {"displayName": "Model B"}
	    }
	  }
	}`
	snapshot, err := ParseCatalogSnapshot(noRoleJSON)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}

	for _, m := range snapshot.Models {
		if len(m.Roles) == 0 {
			t.Errorf("模型 %s 的 Roles 不应为空（应回退为 [agent]）", m.CatalogModelID)
		}
		if len(m.Roles) == 1 && m.Roles[0] != "agent" {
			t.Errorf("模型 %s 的 Roles = %v，期望 [agent]", m.CatalogModelID, m.Roles)
		}
	}

	// 2. 存在 role 元数据（如 agentModelSorts）时，非 agent 模型不应被赋予 agent 角色
	withRoleSnap, err := ParseCatalogSnapshot(officialCatalogFixture())
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	byID := map[string]model.OfficialCatalogModel{}
	for _, m := range withRoleSnap.Models {
		byID[m.CatalogModelID] = m
	}

	if flash, ok := byID["gemini-3.8-flash"]; !ok || len(flash.Roles) == 0 || flash.Roles[0] != "agent" {
		t.Errorf("gemini-3.8-flash 应包含 agent 角色，实际: %v", flash.Roles)
	}
	if pro, ok := byID["gemini-3.1-pro"]; !ok || len(pro.Roles) != 0 {
		t.Errorf("gemini-3.1-pro 不在 agentModelSorts 中，Roles 应为空，实际: %v", pro.Roles)
	}
}

// TestParseCatalogSnapshot_EmptyAndMalformed 验证空报文与畸形报文的容错。
func TestParseCatalogSnapshot_EmptyAndMalformed(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"空字符串", ""},
		{"纯空白", "   \n\t  "},
		{"非法 JSON", "{not valid json"},
		{"缺少 models 字段", `{"response":{"foo":"bar"}}`},
		{"models 为空对象", `{"response":{"models":{}}}`},
		{"models 类型错误", `{"response":{"models":[]}}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snapshot, err := ParseCatalogSnapshot(tc.body)
			if err != nil {
				t.Fatalf("不应返回错误，实际: %v", err)
			}
			if len(snapshot.Models) != 0 {
				t.Errorf("期望空模型列表，实际 %d 个", len(snapshot.Models))
			}
		})
	}
}

// TestProbe_SetRawCatalog_FollowsLatestResponse 验证目录严格以最新报文为准：
// 属性随新报文更新，新报文中已不存在的模型（含灰度模型）立即下线，不做跨次保留。
func TestProbe_SetRawCatalog_FollowsLatestResponse(t *testing.T) {
	p := NewProbe()

	// 第一次：完整目录
	if err := p.SetRawCatalog(officialCatalogFixture(), nil); err != nil {
		t.Fatalf("首次写入失败: %v", err)
	}
	if len(p.Models()) != 4 {
		t.Fatalf("首次写入后期望 4 个模型，实际 %d 个", len(p.Models()))
	}

	// 第二次：只包含 2 个模型
	partial := `{
	  "response": {
	    "models": {
	      "gemini-3.8-flash": {"displayName": "Gemini 3.8 Flash (Updated)", "maxContextWindow": 2097152},
	      "gemini-3.1-pro": {"displayName": "Gemini 3.1 Pro"}
	    }
	  }
	}`
	if err := p.SetRawCatalog(partial, nil); err != nil {
		t.Fatalf("二次写入失败: %v", err)
	}

	byID := map[string]model.OfficialCatalogModel{}
	for _, m := range p.Models() {
		byID[m.CatalogModelID] = m
	}

	if len(byID) != 2 {
		t.Fatalf("期望仅保留最新报文的 2 个模型，实际 %d 个: %v", len(byID), byID)
	}

	// 已存在的模型应被更新
	flash, ok := byID["gemini-3.8-flash"]
	if !ok {
		t.Fatal("gemini-3.8-flash 应被保留")
	}
	if flash.DisplayName != "Gemini 3.8 Flash (Updated)" {
		t.Errorf("DisplayName 未更新: %q", flash.DisplayName)
	}
	if flash.ContextWindow == nil || *flash.ContextWindow != 2097152 {
		t.Errorf("ContextWindow 未更新: %v", flash.ContextWindow)
	}

	// 新报文中已消失的模型必须下线，不能残留
	if _, ok := byID["claude-sonnet-4.6"]; ok {
		t.Error("claude-sonnet-4.6 已不在最新报文中，应被移除")
	}
	if _, ok := byID["gemini-2.0-flash"]; ok {
		t.Error("gemini-2.0-flash 已不在最新报文中，应被移除")
	}
}

// TestProbe_SetRawCatalog_IgnoresEmptyResponse 验证上游异常的空目录不会冲掉已有目录。
func TestProbe_SetRawCatalog_IgnoresEmptyResponse(t *testing.T) {
	p := NewProbe()
	if err := p.SetRawCatalog(officialCatalogFixture(), nil); err != nil {
		t.Fatalf("首次写入失败: %v", err)
	}

	if err := p.SetRawCatalog(`{"response":{"models":{}}}`, nil); err != nil {
		t.Fatalf("空目录写入不应报错: %v", err)
	}

	if len(p.Models()) != 4 {
		t.Fatalf("空目录不应覆盖已有模型，实际剩余 %d 个", len(p.Models()))
	}
}

// TestProbe_SetRawCatalog_ExcludedModels 验证排除列表生效。
func TestProbe_SetRawCatalog_ExcludedModels(t *testing.T) {
	p := NewProbe()
	err := p.SetRawCatalog(officialCatalogFixture(), []string{"gemini-3.8-flash", "claude-sonnet-4.6"})
	if err != nil {
		t.Fatalf("写入失败: %v", err)
	}

	for _, m := range p.Models() {
		if m.CatalogModelID == "gemini-3.8-flash" || m.CatalogModelID == "claude-sonnet-4.6" {
			t.Errorf("模型 %s 应被排除", m.CatalogModelID)
		}
	}
	if len(p.Models()) != 2 {
		t.Errorf("期望剩余 2 个模型，实际 %d 个", len(p.Models()))
	}
}

// TestProbe_FetchOfficialModels_RealHTTPUpstream 用 httptest 假上游验证完整的真实拉取链路。
func TestProbe_FetchOfficialModels_RealHTTPUpstream(t *testing.T) {
	var loadCodeAssistCalls, fetchModelsCalls int
	var authHeader string

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader = r.Header.Get("Authorization")

		switch {
		case strings.HasSuffix(r.URL.Path, "/v1internal:loadCodeAssist"):
			loadCodeAssistCalls++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"test-project-12345"}`))

		case strings.HasSuffix(r.URL.Path, "/v1internal:fetchAvailableModels"):
			fetchModelsCalls++
			// 验证请求体携带了从 loadCodeAssist 取到的 projectId
			var reqBody map[string]any
			_ = json.NewDecoder(r.Body).Decode(&reqBody)
			if reqBody["project"] != "test-project-12345" {
				t.Errorf("fetchAvailableModels 请求体 project = %v，期望 test-project-12345", reqBody["project"])
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(officialCatalogFixture()))

		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	// 用环境变量把探针指向假上游
	t.Setenv(envCloudCodeURL, upstream.URL)

	p := NewProbe()
	result, err := p.FetchOfficialModels(FetchOptions{
		AccessToken:     "test-access-token",
		ExpiryTimestamp: 9999999999, // 未过期
	})
	if err != nil {
		t.Fatalf("拉取失败: %v", err)
	}

	if loadCodeAssistCalls != 1 {
		t.Errorf("loadCodeAssist 调用次数 = %d，期望 1", loadCodeAssistCalls)
	}
	if fetchModelsCalls != 1 {
		t.Errorf("fetchAvailableModels 调用次数 = %d，期望 1", fetchModelsCalls)
	}
	if authHeader != "Bearer test-access-token" {
		t.Errorf("Authorization = %q，期望 %q", authHeader, "Bearer test-access-token")
	}
	if result.ProjectID != "test-project-12345" {
		t.Errorf("ProjectID = %q，期望 test-project-12345", result.ProjectID)
	}
	if len(result.Models) != 4 {
		t.Errorf("模型数量 = %d，期望 4", len(result.Models))
	}
	if !p.HasData() {
		t.Error("探针应已缓存数据")
	}
}

// TestProbe_FetchOfficialModels_AutoRefreshOn401 验证 401 时自动续期重试。
func TestProbe_FetchOfficialModels_AutoRefreshOn401(t *testing.T) {
	attempt := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/v1internal:fetchAvailableModels") {
			attempt++
			// 第一次返回 401，第二次成功
			if attempt == 1 {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"token expired"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(officialCatalogFixture()))
			return
		}
		// loadCodeAssist 始终成功
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"cloudaicompanionProject":"p"}`))
	}))
	defer upstream.Close()

	t.Setenv(envCloudCodeURL, upstream.URL)

	refreshCalls := 0
	p := NewProbe()
	result, err := p.FetchOfficialModels(FetchOptions{
		AccessToken:     "expired-token",
		RefreshToken:    "valid-refresh-token",
		ExpiryTimestamp: 9999999999,
		TokenRefresh: func(refreshToken string) (string, error) {
			refreshCalls++
			if refreshToken != "valid-refresh-token" {
				t.Errorf("刷新回调收到 %q，期望 valid-refresh-token", refreshToken)
			}
			return "fresh-token", nil
		},
	})
	if err != nil {
		t.Fatalf("401 后自动续期应成功，实际错误: %v", err)
	}

	if refreshCalls != 1 {
		t.Errorf("Token 续期调用次数 = %d，期望 1", refreshCalls)
	}
	if !result.RefreshedIn {
		t.Error("RefreshedIn 应为 true")
	}
	if len(result.Models) != 4 {
		t.Errorf("模型数量 = %d，期望 4", len(result.Models))
	}
}

// TestProbe_FetchOfficialModels_PreemptiveRefresh 验证 token 即将过期时预检续期。
func TestProbe_FetchOfficialModels_PreemptiveRefresh(t *testing.T) {
	var usedToken string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		usedToken = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if strings.HasSuffix(r.URL.Path, "/v1internal:loadCodeAssist") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"p"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(officialCatalogFixture()))
	}))
	defer upstream.Close()

	t.Setenv(envCloudCodeURL, upstream.URL)

	p := NewProbe()
	_, err := p.FetchOfficialModels(FetchOptions{
		AccessToken:     "stale-token",
		RefreshToken:    "refresh-token",
		ExpiryTimestamp: 1, // 已过期
		TokenRefresh: func(string) (string, error) {
			return "preemptively-refreshed", nil
		},
	})
	if err != nil {
		t.Fatalf("预检续期应成功: %v", err)
	}
	if usedToken != "preemptively-refreshed" {
		t.Errorf("实际使用 token = %q，期望 preemptively-refreshed", usedToken)
	}
}

// TestProbe_FetchOfficialModels_NoCredentials 验证无凭据时明确报错而非伪造成功。
func TestProbe_FetchOfficialModels_NoCredentials(t *testing.T) {
	p := NewProbe()
	_, err := p.FetchOfficialModels(FetchOptions{})
	if err == nil {
		t.Fatal("无凭据时应返回错误，而非伪造成功")
	}
	if !strings.Contains(err.Error(), "凭据") {
		t.Errorf("错误信息应说明缺少凭据，实际: %v", err)
	}
}

// TestBuildModifiedCatalog_DisabledAndCustomInjection 验证注入改写链路。
func TestBuildModifiedCatalog_DisabledAndCustomInjection(t *testing.T) {
	reasoningSupported := true
	contextWindow := int64(128000)

	cfg := &model.AppConfig{
		DisabledOfficialCatalogModelIDs: []string{"gemini-3.1-pro"},
		ProviderModelBindings: []model.ProviderModelBinding{
			{
				BindingID:        "bind-1",
				ProviderConfigID: "prov-1",
				ProviderModelID:  "my-custom-model",
				DisplayName:      "我的自定义模型",
				ProviderVendor:   "MyVendor",
				Enabled:          true,
				Capabilities: model.ModelCapabilities{
					Tools:     true,
					Reasoning: model.ReasoningCapability{Supported: &reasoningSupported},
				},
				TokenLimits: model.ModelTokenLimits{ContextWindow: &contextWindow},
			},
		},
		Providers: []model.Provider{
			{ID: "prov-1", Name: "MyProvider", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{
				VariantID:      "variant-1",
				BindingID:      strPtrCatalog("bind-1"),
				CatalogModelID: "my-custom-model",
				RuntimeModelID: "my-custom-model",
				DisplayName:    "我的自定义模型",
				Kind:           model.ModelVariantDirect,
				Enabled:        true,
			},
		},
	}

	out, err := BuildModifiedCatalog(officialCatalogFixture(), cfg, 8323)
	if err != nil {
		t.Fatalf("注入改写失败: %v", err)
	}

	// 1. 被禁用的官方模型应从 models 字典中剔除
	//    （1:1 对齐 Kotlin `removeDisabledOfficialModels`：仅操作 models 键，不清理 tieredModelIds）
	var parsedForCheck map[string]any
	if err := json.Unmarshal([]byte(out), &parsedForCheck); err != nil {
		t.Fatalf("输出不是合法 JSON: %v", err)
	}
	resp, _ := parsedForCheck["response"].(map[string]any)
	if resp == nil {
		t.Fatal("输出缺少 response 节点")
	}
	modelsMap, _ := resp["models"].(map[string]any)
	if modelsMap == nil {
		t.Fatal("输出缺少 models 节点")
	}
	if _, stillThere := modelsMap["gemini-3.1-pro"]; stillThere {
		t.Error("被禁用的 gemini-3.1-pro 应已从 models 中剔除")
	}
	if _, ok := modelsMap["gemini-3.8-flash"]; !ok {
		t.Error("未禁用的 gemini-3.8-flash 应被保留")
	}

	// 2. 自定义虚拟模型应被注入
	if !strings.Contains(out, "我的自定义模型") {
		t.Error("自定义虚拟模型未被注入")
	}
	if !strings.Contains(out, `"my-custom-model"`) {
		t.Errorf("自定义模型 ID 未写入，实际输出片段:\n%s", out)
	}

	// 3. 官方 URL 应被重写为本地代理端口（夹具中故意保留一个官方 URL 以验证替换）
	if strings.Contains(out, "daily-cloudcode-pa.googleapis.com") {
		t.Error("官方 URL 未被重写为本地代理端口")
	}
	if !strings.Contains(out, "127.0.0.1:8323") {
		t.Errorf("未发现本地代理端口 127.0.0.1:8323，实际输出片段:\n%s", out)
	}

	// 4. 输出应为合法 JSON
	var parsed map[string]any
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("输出不是合法 JSON: %v", err)
	}
}

// TestBuildModifiedCatalog_EmptyBody 验证空报文的错误处理。
func TestBuildModifiedCatalog_EmptyBody(t *testing.T) {
	if _, err := BuildModifiedCatalog("", nil, 8323); err == nil {
		t.Error("空报文应返回错误")
	}
	if _, err := BuildModifiedCatalog("   ", nil, 8323); err == nil {
		t.Error("纯空白报文应返回错误")
	}
}

// TestNormalizeModelID_KotlinParity 验证归一化与 Kotlin `ModelIdentity.normalizeModelId` 完全一致：
// `value.trim().removePrefix("models/")` —— 仅去空白与命名空间前缀，保留大小写与原始格式。
func TestNormalizeModelID_KotlinParity(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"gemini-3.8-flash", "gemini-3.8-flash"},
		{"gemini-3-8-flash", "gemini-3-8-flash"},
		{"qwen3-6-plus", "qwen3-6-plus"},
		{"claude-sonnet-4.6", "claude-sonnet-4.6"},
		{"flash-thinking", "flash-thinking"},
		{"  gemini-3.8-flash  ", "gemini-3.8-flash"},
		{"models/gemini-3.8-flash", "gemini-3.8-flash"},
		{"models/claude-sonnet-4.6", "claude-sonnet-4.6"},
		{"", ""},
		{"   ", ""},
		{"gemini", "gemini"},
		// 大小写敏感：官方目录中的键大小写必须保留
		{"Gemini-3.8-Flash", "Gemini-3.8-Flash"},
	}

	for _, tc := range cases {
		got := model.NormalizeModelID(tc.in)
		if got != tc.want {
			t.Errorf("NormalizeModelID(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

func strPtrCatalog(s string) *string { return &s }
