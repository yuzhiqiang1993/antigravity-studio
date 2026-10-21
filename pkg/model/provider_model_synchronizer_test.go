package model

import (
	"strings"
	"testing"
)

func boolp(v bool) *bool { return &v }

func bindp(v string) *string { return &v }

// FNV-1a 必须与 Kotlin 一致（决定 ID 稳定性，直接影响已持久化配置的兼容）。
func TestFnv1aMatchesKotlin(t *testing.T) {
	// 已知值：空串 -> offset basis；"a" -> 0xe40c292c
	if got := fnv1a(""); got != 2166136261 {
		t.Errorf("fnv1a(\"\") = %d, want 2166136261", got)
	}
	if got := fnv1a("a"); got != 0xe40c292c {
		t.Errorf("fnv1a(\"a\") = %#x, want 0xe40c292c", got)
	}
	// "foobar" -> 0xbf9cf968
	if got := fnv1a("foobar"); got != 0xbf9cf968 {
		t.Errorf("fnv1a(\"foobar\") = %#x, want 0xbf9cf968", got)
	}
}

// stableHash 输出固定 8 位十六进制（前导零补齐）。
func TestStableHashPadded(t *testing.T) {
	h := stableHash("x")
	if len(h) != 8 {
		t.Fatalf("stableHash 长度 = %d, want 8 (%q)", len(h), h)
	}
	for i := 0; i < 8; i++ {
		c := h[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			t.Fatalf("非十六进制字符: %q", h)
		}
	}
}

// slugify 必须把任意模型 ID 归约为小写短横线形式。
func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"openai/gpt-4o":     "openai-gpt-4o",
		"Gemini_2.5_Pro":    "gemini-2-5-pro",
		"claude-3.7-sonnet": "claude-3-7-sonnet",
		"  spaced  ":        "spaced",
		"///":               "",
		"a__b":              "a-b",
		"中文模型":              "", // 纯非 ASCII -> 空串；由调用方兜底为 model
	}
	for in, want := range cases {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

// reserveUnique 必须保持既有 ID 不变并为冲突追加序号后缀。
func TestReserveUnique(t *testing.T) {
	occupied := map[string]bool{}
	if got := reserveUnique("x", occupied); got != "x" {
		t.Errorf("首个 = %q, want x", got)
	}
	if got := reserveUnique("x", occupied); got != "x-1" {
		t.Errorf("冲突 = %q, want x-1", got)
	}
	if got := reserveUnique("x", occupied); got != "x-2" {
		t.Errorf("二次冲突 = %q, want x-2", got)
	}
	if len(occupied) != 3 {
		t.Errorf("应占用 3 个槽位，实际 %d", len(occupied))
	}
}

// 档位键解析必须覆盖全部档位并与 CMP levelKey 对称。
func TestParseReasoningLevelKey(t *testing.T) {
	cases := map[string]ReasoningLevel{
		"off": ReasoningLevelOff, "low": ReasoningLevelLow, "medium": ReasoningLevelMedium,
		"high": ReasoningLevelHigh, "x_high": ReasoningLevelXHigh, "xhigh": ReasoningLevelXHigh,
		"max": ReasoningLevelMax, "adaptive": ReasoningLevelAdaptive, "auto": ReasoningLevelAuto,
		"HIGH": ReasoningLevelHigh, " High ": ReasoningLevelHigh,
	}
	for in, want := range cases {
		got, ok := parseReasoningLevelKey(in)
		if !ok || got != want {
			t.Errorf("parseReasoningLevelKey(%q) = %q,%v want %q", in, got, ok, want)
		}
	}
	if _, ok := parseReasoningLevelKey("bogus"); ok {
		t.Error("未知档位应解析失败")
	}
	// x_high 的稳定键必须回归 x_high（保证往返一致）
	if got := levelKeyOrEmpty(&[]ReasoningLevel{ReasoningLevelXHigh}[0]); got != "x_high" {
		t.Errorf("x_high 键 = %q, want x_high", got)
	}
}

// 协议默认档位集合必须与 Kotlin defaultLevels 一致。
func TestDefaultReasoningLevels(t *testing.T) {
	gemini := defaultReasoningLevels(ProtocolGeminiGenerateContent)
	if len(gemini) != 3 || gemini[0] != ReasoningLevelLow || gemini[2] != ReasoningLevelHigh {
		t.Errorf("gemini 默认档位错误: %v", gemini)
	}
	anthropic := defaultReasoningLevels(ProtocolAnthropicMessages)
	if len(anthropic) != 6 {
		t.Errorf("anthropic 应有 6 档，实际 %d: %v", len(anthropic), anthropic)
	}
	openai := defaultReasoningLevels(ProtocolOpenAIChatCompletions)
	if len(openai) != 5 {
		t.Errorf("openai 应有 5 档，实际 %d: %v", len(openai), openai)
	}
}

// 档位排序必须遵循 CMP REASONING_LEVEL_PRIORITY。
func TestSortReasoningLevels(t *testing.T) {
	in := []ReasoningLevel{ReasoningLevelAuto, ReasoningLevelOff, ReasoningLevelLow, ReasoningLevelHigh}
	sortReasoningLevels(in)
	want := []ReasoningLevel{ReasoningLevelHigh, ReasoningLevelLow, ReasoningLevelAuto, ReasoningLevelOff}
	for i := range want {
		if in[i] != want[i] {
			t.Fatalf("排序结果 = %v, want %v", in, want)
		}
	}
}

// 期望档位协商：显式配置的 levels 优先且剔除 off。
func TestDesiredReasoningLevelsFromCapabilities(t *testing.T) {
	b := ProviderModelBinding{
		Capabilities: ModelCapabilities{
			Reasoning: ReasoningCapability{
				Levels: map[string]any{"high": map[string]any{}, "off": map[string]any{}},
			},
		},
	}
	got := desiredReasoningLevels(b, nil)
	if len(got) != 1 || *got[0] != ReasoningLevelHigh {
		t.Fatalf("应只保留 high，实际 %v", got)
	}
}

// 仅配置了 off 时必须退化为直连（无档位）。
func TestDesiredReasoningLevelsOnlyOff(t *testing.T) {
	b := ProviderModelBinding{
		Capabilities: ModelCapabilities{
			Reasoning: ReasoningCapability{Levels: map[string]any{"off": map[string]any{}}},
		},
	}
	got := desiredReasoningLevels(b, nil)
	if len(got) != 1 || got[0] != nil {
		t.Fatalf("仅 off 应退化为直连，实际 %v", got)
	}
}

// 明确不支持推理时必须直连。
func TestDesiredReasoningLevelsUnsupported(t *testing.T) {
	b := ProviderModelBinding{
		Capabilities: ModelCapabilities{
			Reasoning: ReasoningCapability{Supported: boolp(false)},
		},
	}
	got := desiredReasoningLevels(b, nil)
	if len(got) != 1 || got[0] != nil {
		t.Fatalf("不支持推理应直连，实际 %v", got)
	}
}

// 完全未声明推理能力时必须直连。
func TestDesiredReasoningLevelsUndeclared(t *testing.T) {
	b := ProviderModelBinding{}
	got := desiredReasoningLevels(b, nil)
	if len(got) != 1 || got[0] != nil {
		t.Fatalf("未声明应直连，实际 %v", got)
	}
}

// 有存量变体时应沿用其档位分布。
func TestDesiredReasoningLevelsInheritsExisting(t *testing.T) {
	b := ProviderModelBinding{
		Capabilities: ModelCapabilities{
			Reasoning: ReasoningCapability{Supported: boolp(true)},
		},
	}
	existing := []ModelRouteVariant{
		{ReasoningProfile: &ReasoningProfile{Level: &[]ReasoningLevel{ReasoningLevelHigh}[0]}},
		{ReasoningProfile: &ReasoningProfile{Level: &[]ReasoningLevel{ReasoningLevelLow}[0]}},
	}
	got := desiredReasoningLevels(b, existing)
	if len(got) != 2 {
		t.Fatalf("应沿用 2 个档位，实际 %v", got)
	}
	if *got[0] != ReasoningLevelHigh || *got[1] != ReasoningLevelLow {
		t.Errorf("沿用顺序错误: %v", got)
	}
}

// 端到端：为新 Provider 保存绑定必须生成可路由的变体，且 ID 全局唯一。
func TestSynchronizeProviderModelsCreatesVariants(t *testing.T) {
	cfg := AppConfig{
		Providers: []Provider{{ID: "prov-1", Name: "Magpie", Protocol: ProtocolGeminiGenerateContent, Enabled: true}},
		ProviderModelBindings: []ProviderModelBinding{{
			BindingID:        "bind-1",
			ProviderConfigID: "prov-1",
			ProviderModelID:  "gemini-2.5-pro",
			DisplayName:      "Gemini 2.5 Pro",
			Enabled:          true,
			TokenLimits:      ModelTokenLimits{ContextWindow: intp(128000)},
			Capabilities: ModelCapabilities{
				Reasoning: ReasoningCapability{Levels: map[string]any{
					"low": map[string]any{}, "high": map[string]any{},
				}},
			},
		}},
	}

	result, err := SynchronizeProviderModels(&cfg, cfg.Providers[0], cfg.ProviderModelBindings)
	if err != nil {
		t.Fatalf("同步失败: %v", err)
	}

	if len(result.ProviderModelBindings) != 1 {
		t.Fatalf("应有 1 个绑定，实际 %d", len(result.ProviderModelBindings))
	}
	if result.ProviderModelBindings[0].ProviderConfigID != "prov-1" {
		t.Error("绑定的 providerConfigId 未被修正")
	}

	if len(result.ModelRouteVariants) != 2 {
		t.Fatalf("应按 low/high 生成 2 个变体，实际 %d: %+v", len(result.ModelRouteVariants), result.ModelRouteVariants)
	}

	// ID 唯一性
	seenVariant := map[string]bool{}
	seenCatalog := map[string]bool{}
	seenRuntime := map[string]bool{}
	for _, v := range result.ModelRouteVariants {
		if seenVariant[v.VariantID] {
			t.Errorf("variantId 重复: %s", v.VariantID)
		}
		seenVariant[v.VariantID] = true

		if seenCatalog[v.CatalogModelID] {
			t.Errorf("catalogModelId 重复: %s", v.CatalogModelID)
		}
		seenCatalog[v.CatalogModelID] = true

		rt := EffectiveRuntimeModelID(v)
		if seenRuntime[rt] {
			t.Errorf("runtimeModelId 重复: %s", rt)
		}
		seenRuntime[rt] = true

		if !strings.HasPrefix(v.CatalogModelID, "byok-") {
			t.Errorf("catalogModelId 应以 byok- 开头: %s", v.CatalogModelID)
		}
		if v.BindingID == nil || *v.BindingID != "bind-1" {
			t.Error("变体未关联绑定")
		}
		if !v.Enabled {
			t.Error("变体应继承绑定的启用态")
		}
		if v.RuntimeModelID == "" {
			t.Error("runtimeModelId 不应为空")
		}
		if v.ReasoningProfile == nil || v.ReasoningProfile.Level == nil {
			t.Errorf("应携带档位: %+v", v)
		}
	}

	// 展示名带档位标签
	for _, v := range result.ModelRouteVariants {
		if v.ReasoningProfile != nil && v.ReasoningProfile.Level != nil && !strings.Contains(v.DisplayName, "(") {
			t.Errorf("带档位变体展示名应含档位标签: %s", v.DisplayName)
		}
	}
}

// 其它服务商的变体必须在同步后被完整保留。
func TestSynchronizeProviderModelsRetainsOtherProviders(t *testing.T) {
	cfg := AppConfig{
		Providers: []Provider{
			{ID: "prov-1", Protocol: ProtocolGeminiGenerateContent, Enabled: true},
			{ID: "prov-2", Protocol: ProtocolOpenAIChatCompletions, Enabled: true},
		},
		ProviderModelBindings: []ProviderModelBinding{
			{BindingID: "b1", ProviderConfigID: "prov-1", ProviderModelID: "m1", Enabled: true},
			{BindingID: "b2", ProviderConfigID: "prov-2", ProviderModelID: "m2", Enabled: true},
		},
		ModelRouteVariants: []ModelRouteVariant{
			{VariantID: "v-other", BindingID: bindp("b2"), CatalogModelID: "c-other", RuntimeModelID: "r-other", Enabled: true},
		},
	}
	// 只同步 prov-1，且不选任何绑定（删除该 Provider 全部绑定）
	result, err := SynchronizeProviderModels(&cfg, cfg.Providers[0], nil)
	if err != nil {
		t.Fatalf("同步失败: %v", err)
	}
	retained := false
	for _, v := range result.ModelRouteVariants {
		if v.VariantID == "v-other" {
			retained = true
		}
	}
	if !retained {
		t.Fatal("其它服务商的变体未被保留")
	}
	for _, b := range result.ProviderModelBindings {
		if b.ProviderConfigID == "prov-1" {
			t.Error("未选中的 Provider 绑定应被移除")
		}
	}
}

// 重复绑定必须按 providerModelId 去重。
func TestSynchronizeProviderModelsDedupesBindings(t *testing.T) {
	cfg := AppConfig{
		Providers: []Provider{{ID: "p", Protocol: ProtocolGeminiGenerateContent}},
	}
	selected := []ProviderModelBinding{
		{BindingID: "b1", ProviderConfigID: "p", ProviderModelID: "same", Enabled: true},
		{BindingID: "b2", ProviderConfigID: "p", ProviderModelID: "same", Enabled: true},
		{BindingID: "b3", ProviderConfigID: "p", ProviderModelID: "other", Enabled: true},
	}
	result, err := SynchronizeProviderModels(&cfg, cfg.Providers[0], selected)
	if err != nil {
		t.Fatalf("同步失败: %v", err)
	}
	if len(result.ProviderModelBindings) != 2 {
		t.Fatalf("应去重为 2 个绑定，实际 %d", len(result.ProviderModelBindings))
	}
	if result.ProviderModelBindings[0].BindingID != "b1" {
		t.Errorf("应保留首个 bindingId，实际 %s", result.ProviderModelBindings[0].BindingID)
	}
}

// 增量同步：有存量变体时沿用其档位分布，不擅自扩展到协议默认集合
// （1:1 对齐 Kotlin desiredReasoningLevels 的分支顺序）。
func TestSynchronizeProviderModelsInheritsExistingLevels(t *testing.T) {
	cfg := AppConfig{
		Providers: []Provider{{ID: "p", Protocol: ProtocolGeminiGenerateContent}},
		ProviderModelBindings: []ProviderModelBinding{{
			BindingID: "b1", ProviderConfigID: "p", ProviderModelID: "m1", Enabled: true,
			Capabilities: ModelCapabilities{Reasoning: ReasoningCapability{Supported: boolp(true)}},
		}},
		ModelRouteVariants: []ModelRouteVariant{
			{
				VariantID: "v-low", BindingID: bindp("b1"),
				CatalogModelID: "c-low", RuntimeModelID: "r-low",
				ReasoningProfile: &ReasoningProfile{Level: &[]ReasoningLevel{ReasoningLevelLow}[0]},
				Enabled:          true,
			},
		},
	}
	result, err := SynchronizeProviderModels(&cfg, cfg.Providers[0], cfg.ProviderModelBindings)
	if err != nil {
		t.Fatalf("同步失败: %v", err)
	}

	levels := map[string]bool{}
	for _, v := range result.ModelRouteVariants {
		if v.ReasoningProfile != nil && v.ReasoningProfile.Level != nil {
			levels[string(*v.ReasoningProfile.Level)] = true
		}
	}
	if len(levels) != 1 || !levels[string(ReasoningLevelLow)] {
		t.Fatalf("有存量变体时应只沿用 low，实际 %v", levels)
	}
	// 存量变体必须被保留而非重建
	if result.ModelRouteVariants[0].VariantID != "v-low" {
		t.Errorf("既有 variantId 应被保留，实际 %s", result.ModelRouteVariants[0].VariantID)
	}
}

// 无存量变体且未配置档位时，必须回落到协议默认档位集合。
func TestSynchronizeProviderModelsFallsBackToProtocolDefaults(t *testing.T) {
	cfg := AppConfig{
		Providers: []Provider{{ID: "p", Protocol: ProtocolGeminiGenerateContent}},
		ProviderModelBindings: []ProviderModelBinding{{
			BindingID: "b1", ProviderConfigID: "p", ProviderModelID: "m1", Enabled: true,
			Capabilities: ModelCapabilities{Reasoning: ReasoningCapability{Supported: boolp(true)}},
		}},
	}
	result, err := SynchronizeProviderModels(&cfg, cfg.Providers[0], cfg.ProviderModelBindings)
	if err != nil {
		t.Fatalf("同步失败: %v", err)
	}

	levels := map[string]bool{}
	for _, v := range result.ModelRouteVariants {
		if v.ReasoningProfile != nil && v.ReasoningProfile.Level != nil {
			levels[string(*v.ReasoningProfile.Level)] = true
		}
	}
	// gemini 默认 low/medium/high
	for _, want := range []ReasoningLevel{ReasoningLevelLow, ReasoningLevelMedium, ReasoningLevelHigh} {
		if !levels[string(want)] {
			t.Errorf("缺少默认档位 %s，实际 %v", want, levels)
		}
	}
}

func intp(v int64) *int64 { return &v }
