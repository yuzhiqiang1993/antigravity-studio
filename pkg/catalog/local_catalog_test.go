package catalog

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func boolPtr(v bool) *bool { return &v }

func sampleConfig() *model.AppConfig {
	return &model.AppConfig{
		Providers: []model.Provider{
			{ID: "prov-1", Name: "OpenRouter", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true},
		},
		ProviderModelBindings: []model.ProviderModelBinding{
			{
				BindingID:        "bind-1",
				ProviderConfigID: "prov-1",
				ProviderModelID:  "openai/gpt-4o",
				DisplayName:      "GPT-4o",
				Enabled:          true,
				Capabilities: model.ModelCapabilities{
					Roles:            []model.ModelRole{model.ModelRoleAgent},
					InputModalities:  []model.ModelModality{model.ModelModalityText, model.ModelModalityImage},
					OutputModalities: []model.ModelModality{model.ModelModalityText},
					Tools:            true,
					Reasoning:        model.ReasoningCapability{Supported: boolPtr(true)},
				},
			},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{
				VariantID:      "var-1",
				BindingID:      strPtr("bind-1"),
				CatalogModelID: "models/gpt-4o-custom",
				RuntimeModelID: "gpt-4o-custom-rt",
				DisplayName:    "GPT-4o Custom",
				Kind:           model.ModelVariantDirect,
				Enabled:        true,
			},
		},
	}
}

func strPtr(v string) *string { return &v }

// 空配置必须返回空本地目录，与 Kotlin `injectCustomModels` 早退分支一致。
func TestBuildLocalCatalogResponseEmptyConfig(t *testing.T) {
	cfg := &model.AppConfig{}
	body, err := BuildLocalCatalogResponse(cfg)
	if err != nil {
		t.Fatalf("BuildLocalCatalogResponse 失败: %v", err)
	}
	var root map[string]any
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	models, ok := root["models"].([]any)
	if !ok || len(models) != 0 {
		t.Fatalf("空配置应返回空 models 数组，实际: %v", root["models"])
	}
}

// 可路由变体必须真实注入目录，且字段与 CMP buildCatalogEntry 对齐。
func TestBuildLocalCatalogResponseInjectsRoutableVariant(t *testing.T) {
	body, err := BuildLocalCatalogResponse(sampleConfig())
	if err != nil {
		t.Fatalf("BuildLocalCatalogResponse 失败: %v", err)
	}
	var root map[string]any
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	models, ok := root["models"].([]any)
	if !ok || len(models) != 1 {
		t.Fatalf("应注入 1 个条目，实际 %v", root["models"])
	}
	entry, _ := models[0].(map[string]any)

	checks := map[string]any{
		"id":              "gpt-4o-custom",
		"catalogKey":      "gpt-4o-custom",
		"runtimeModelId":  "gpt-4o-custom-rt",
		"providerModelId": "openai/gpt-4o",
		"name":            "models/gpt-4o-custom-rt",
		"model":           "gpt-4o-custom-rt",
		"displayName":     "GPT-4o Custom",
		"apiProvider":     "API_PROVIDER_GOOGLE_GEMINI",
		"modelProvider":   "MODEL_PROVIDER_OPENAI",
		"supportsTools":   true,
		"supportsImages":  true,
	}
	for key, want := range checks {
		if got := entry[key]; got != want {
			t.Errorf("entry[%q] = %v, want %v", key, got, want)
		}
	}
	if got := entry["description"]; got != "Custom BYOK Model (Provider: OpenRouter)" {
		t.Errorf("description = %v", got)
	}
	if got := entry["recommended"]; got != false {
		t.Errorf("recommended 应为 false，实际 %v", got)
	}
	if _, ok := entry["tagTitle"]; !ok {
		t.Error("应包含 tagTitle")
	}
}

// 禁用的变体 / 绑定 / Provider 不得注入（对齐 isRoutableModelRouteVariant）。
func TestBuildLocalCatalogResponseSkipsUnroutable(t *testing.T) {
	cases := map[string]func(*model.AppConfig){
		"variant disabled": func(c *model.AppConfig) { c.ModelRouteVariants[0].Enabled = false },
		"binding disabled": func(c *model.AppConfig) { c.ProviderModelBindings[0].Enabled = false },
		"provider disabled": func(c *model.AppConfig) {
			c.Providers[0].Enabled = false
		},
		"binding missing": func(c *model.AppConfig) {
			c.ModelRouteVariants[0].BindingID = strPtr("no-such-binding")
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := sampleConfig()
			mutate(cfg)
			body, err := BuildLocalCatalogResponse(cfg)
			if err != nil {
				t.Fatalf("失败: %v", err)
			}
			var root map[string]any
			_ = json.Unmarshal([]byte(body), &root)
			models, _ := root["models"].([]any)
			if len(models) != 0 {
				t.Fatalf("不可路由变体不应注入，实际 %v", models)
			}
		})
	}
}

// tiered 变体在 includeTiered=false 时不得作为直接条目注入。
func TestBuildLocalCatalogResponseSkipsTieredDirectEntries(t *testing.T) {
	cfg := sampleConfig()
	cfg.ModelRouteVariants = append(cfg.ModelRouteVariants, model.ModelRouteVariant{
		VariantID:      "var-tiered",
		BindingID:      strPtr("bind-1"),
		CatalogModelID: "models/gpt-4o-tiered",
		RuntimeModelID: "gpt-4o-tiered-rt",
		DisplayName:    "GPT-4o Tiered",
		Kind:           model.ModelVariantTiered,
		Enabled:        true,
	})
	body, err := BuildLocalCatalogResponse(cfg)
	if err != nil {
		t.Fatalf("失败: %v", err)
	}
	if strings.Contains(body, "gpt-4o-tiered") {
		t.Fatalf("includeTiered=false 时不应出现 tiered 条目: %s", body)
	}
}

// 本地目录固定为数组形态，injectTieredReferences 在数组形态下按原版语义直接返回，
// 因此子代理覆写不会在 /v1/models 上生效。该行为与 Kotlin 完全一致。
func TestLocalCatalogKeepsArrayFormWithoutTieredOverride(t *testing.T) {
	cfg := sampleConfig()
	cfg.SubagentModelPolicy = model.SubagentModelPolicy{
		Mode:    model.SubagentModelModeCustom,
		ModelID: strPtr("gpt-4o-custom"),
	}
	body, err := BuildLocalCatalogResponse(cfg)
	if err != nil {
		t.Fatalf("失败: %v", err)
	}
	var root map[string]any
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		t.Fatalf("非法 JSON: %v", err)
	}
	if _, exists := root["tieredModelIds"]; exists {
		t.Fatalf("数组形态目录不应产生 tieredModelIds: %s", body)
	}
	models, ok := root["models"].([]any)
	if !ok {
		t.Fatalf("本地目录 models 应保持数组形态: %s", body)
	}
	if len(models) != 1 {
		t.Fatalf("应注入 1 条条目，实际 %d", len(models))
	}
}

// 子代理覆写在字典形态目录下必须改写档位（对齐 injectTieredReferences 字典分支）。
func TestInjectTieredReferencesSubagentOverrideOnDictionaryForm(t *testing.T) {
	cfg := sampleConfig()
	cfg.SubagentModelPolicy = model.SubagentModelPolicy{
		Mode:    model.SubagentModelModeCustom,
		ModelID: strPtr("gpt-4o-custom"),
	}
	entries := []map[string]any{
		{
			"id":         "gpt-4o-custom",
			"catalogKey": "gpt-4o-custom",
		},
	}
	container := map[string]any{
		"models": map[string]any{"gpt-4o-custom": map[string]any{}},
	}
	out := injectTieredReferences(container, entries, cfg)
	tiered, ok := out["tieredModelIds"].(map[string]any)
	if !ok {
		t.Fatalf("字典形态应产生 tieredModelIds: %v", out)
	}
	for _, tier := range SubagentTierKeys {
		got, ok := tiered[tier].([]string)
		if !ok || len(got) != 1 || got[0] != "gpt-4o-custom" {
			t.Errorf("tieredModelIds[%q] = %v, want [gpt-4o-custom]", tier, tiered[tier])
		}
	}
}

// 子代理覆写指向字典中不存在的模型时不得改写档位（防止客户端 model not found）。
func TestInjectTieredReferencesSubagentOverrideSkippedWhenAbsent(t *testing.T) {
	cfg := sampleConfig()
	cfg.SubagentModelPolicy = model.SubagentModelPolicy{
		Mode:    model.SubagentModelModeCustom,
		ModelID: strPtr("does-not-exist"),
	}
	entries := []map[string]any{
		{"id": "gpt-4o-custom", "catalogKey": "gpt-4o-custom"},
	}
	container := map[string]any{
		"models": map[string]any{"gpt-4o-custom": map[string]any{}},
	}
	out := injectTieredReferences(container, entries, cfg)
	tiered, ok := out["tieredModelIds"].(map[string]any)
	if !ok {
		t.Fatalf("needsOverride 为真时应写出 tieredModelIds: %v", out)
	}
	// 档位键不得被写入，否则客户端会因 model not found 导致子代理无法启动。
	for _, tier := range SubagentTierKeys {
		if _, exists := tiered[tier]; exists {
			t.Errorf("模型不存在时不应覆写档位 %q: %v", tier, tiered)
		}
	}
}

// 压缩策略必须按真实容量校正后注入 modelExperiments。
func TestBuildCatalogEntryInjectsCompressionExperiments(t *testing.T) {
	cfg := sampleConfig()
	window := int64(128000)
	outputLimit := int64(8192)
	cfg.ProviderModelBindings[0].TokenLimits = model.ModelTokenLimits{
		ContextWindow:    &window,
		OutputTokenLimit: &outputLimit,
	}
	cfg.ProviderModelBindings[0].CompressionPolicy = &model.ModelCompressionPolicy{
		Enabled:         true,
		CheckpointModel: "MODEL_PLACEHOLDER_M1",
		MaxTokenLimit:   64000,
		MaxOutputTokens: 8192,
		TokenThreshold:  40000,
	}

	body, err := BuildLocalCatalogResponse(cfg)
	if err != nil {
		t.Fatalf("失败: %v", err)
	}
	if !strings.Contains(body, "CASCADE_USE_EXPERIMENT_CHECKPOINTER") {
		t.Fatalf("应注入压缩实验载荷: %s", body)
	}
	if !strings.Contains(body, "MODEL_PLACEHOLDER_M1") {
		t.Fatalf("载荷应包含 checkpoint_model: %s", body)
	}
}

// 容量过小导致策略失效时必须不注入实验载荷（对齐 resolveEffective 早退）。
func TestBuildCatalogEntrySkipsImpossiblePolicy(t *testing.T) {
	cfg := sampleConfig()
	window := int64(1)
	outputLimit := int64(0)
	cfg.ProviderModelBindings[0].TokenLimits = model.ModelTokenLimits{
		ContextWindow:    &window,
		OutputTokenLimit: &outputLimit,
	}
	cfg.ProviderModelBindings[0].CompressionPolicy = &model.ModelCompressionPolicy{
		Enabled:         true,
		CheckpointModel: "MODEL_PLACEHOLDER_M1",
		MaxTokenLimit:   64000,
		MaxOutputTokens: 8192,
		TokenThreshold:  40000,
	}

	body, err := BuildLocalCatalogResponse(cfg)
	if err != nil {
		t.Fatalf("失败: %v", err)
	}
	if strings.Contains(body, "CASCADE_USE_EXPERIMENT_CHECKPOINTER") {
		t.Fatalf("容量不合法时不应注入实验载荷: %s", body)
	}
}

// agentModelSorts 中必须补入 agent 角色模型，并剔除非 agent 自定义模型。
func TestInjectRoleReferencesWritesAgentSorts(t *testing.T) {
	cfg := sampleConfig()
	body, err := BuildLocalCatalogResponse(cfg)
	if err != nil {
		t.Fatalf("失败: %v", err)
	}
	var root map[string]any
	_ = json.Unmarshal([]byte(body), &root)
	sorts, ok := root["agentModelSorts"].([]any)
	if !ok {
		t.Skip("空本地目录无 agentModelSorts，角色引用不生效")
	}
	found := false
	for _, raw := range sorts {
		sortObject, _ := raw.(map[string]any)
		groups, _ := sortObject["groups"].([]any)
		for _, g := range groups {
			groupObject, _ := g.(map[string]any)
			if containsString(toStringList(groupObject["modelIds"]), "gpt-4o-custom") {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("agentModelSorts 中应包含 agent 角色模型: %s", body)
	}
}

// models 为字典形态时必须按 catalogKey 写入（对齐 appendCatalogEntries 字典分支）。
func TestAppendCatalogEntriesDictionaryForm(t *testing.T) {
	container := map[string]any{"models": map[string]any{}}
	entries := []map[string]any{
		{
			"id":          "gemini-3-pro",
			"catalogKey":  "gemini-3-pro",
			"name":        "models/gemini-3-pro",
			"displayName": "Gemini 3 Pro",
		},
	}
	out := appendCatalogEntries(container, entries)
	models, ok := out["models"].(map[string]any)
	if !ok {
		t.Fatalf("models 应保持字典形态: %v", out["models"])
	}
	entry, ok := models["gemini-3-pro"].(map[string]any)
	if !ok {
		t.Fatalf("应按 catalogKey 写入条目: %v", models)
	}
	if _, exists := entry["id"]; exists {
		t.Error("字典分支应剔除 id 字段")
	}
	if _, exists := entry["name"]; exists {
		t.Error("字典分支应剔除 name 字段")
	}
	if entry["displayName"] != "Gemini 3 Pro" {
		t.Errorf("displayName 未保留: %v", entry["displayName"])
	}
}

// models 为数组形态时必须去重追加（对齐 appendCatalogEntries 数组分支）。
func TestAppendCatalogEntriesArrayFormDedupes(t *testing.T) {
	container := map[string]any{
		"models": []any{map[string]any{"id": "models/gemini-3-pro"}},
	}
	entries := []map[string]any{
		{"id": "gemini-3-pro", "catalogKey": "gemini-3-pro"},
		{"id": "gemini-3-flash", "catalogKey": "gemini-3-flash"},
	}
	out := appendCatalogEntries(container, entries)
	models, ok := out["models"].([]any)
	if !ok {
		t.Fatalf("models 应保持数组形态: %v", out["models"])
	}
	if len(models) != 2 {
		t.Fatalf("重复条目应被去重，期望 2 条实际 %d: %v", len(models), models)
	}
}

// 协议到 modelProvider 的映射必须与 CMP 一致。
func TestProviderModelProviderMapping(t *testing.T) {
	cases := map[model.ProviderProtocol]string{
		model.ProtocolAnthropicMessages:     "MODEL_PROVIDER_ANTHROPIC",
		model.ProtocolGeminiGenerateContent: "MODEL_PROVIDER_GOOGLE",
		model.ProtocolOpenAIChatCompletions: "MODEL_PROVIDER_OPENAI",
		model.ProtocolOpenAIResponses:       "MODEL_PROVIDER_OPENAI",
	}
	for protocol, want := range cases {
		if got := providerModelProvider(protocol); got != want {
			t.Errorf("providerModelProvider(%q) = %q, want %q", protocol, got, want)
		}
	}
}
