package proxy

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func bp(v bool) *bool { return &v }

// extra_body 受保护键必须被剔除，其余原样保留。
func TestSanitizeExtraBody(t *testing.T) {
	if got := sanitizeExtraBody(nil); got != nil {
		t.Error("nil 应保持 nil")
	}
	if got := sanitizeExtraBody(map[string]any{}); got != nil {
		t.Error("空映射应返回 nil")
	}

	in := map[string]any{
		"temperature":  1.0,
		"max_tokens":   10,
		"MODEL":        "x",
		"messages":     []any{},
		"thinking":     map[string]any{},
		"X-API-Key":    "k",
		"custom_field": "keep",
		"metadata":     map[string]any{"a": 1},
	}
	got := sanitizeExtraBody(in)
	if _, ok := got["custom_field"]; !ok {
		t.Error("自定义字段应保留")
	}
	if _, ok := got["metadata"]; !ok {
		t.Error("metadata 应保留")
	}
	for _, protected := range []string{"temperature", "max_tokens", "MODEL", "messages", "thinking", "X-API-Key"} {
		if _, ok := got[protected]; ok {
			t.Errorf("受保护键 %q 应被剔除", protected)
		}
	}
	if len(got) != 2 {
		t.Errorf("应只剩 2 个键，实际 %d: %v", len(got), got)
	}
}

// 协议默认映射必须与 CMP 一致。
func TestDefaultReasoningMapping(t *testing.T) {
	cases := []struct {
		protocol model.ProviderProtocol
		level    model.ReasoningLevel
		wantKind string
		wantNil  bool
		wantVal  any
	}{
		{model.ProtocolOpenAIChatCompletions, model.ReasoningLevelHigh, "effort", false, "high"},
		{model.ProtocolOpenAIChatCompletions, model.ReasoningLevelOff, "disabled", false, nil},
		{model.ProtocolOpenAIChatCompletions, model.ReasoningLevelAuto, "", true, nil},
		{model.ProtocolOpenAIResponses, model.ReasoningLevelXHigh, "effort", false, "xhigh"},
		{model.ProtocolGeminiGenerateContent, model.ReasoningLevelHigh, "native_level", false, "high"},
		{model.ProtocolGeminiGenerateContent, model.ReasoningLevelXHigh, "native_level", false, "xhigh"},
		{model.ProtocolGeminiGenerateContent, model.ReasoningLevelOff, "disabled", false, nil},
		{model.ProtocolGeminiGenerateContent, model.ReasoningLevelAuto, "", true, nil},
		{model.ProtocolAnthropicMessages, model.ReasoningLevelLow, "budget_tokens", false, 1024},
		{model.ProtocolAnthropicMessages, model.ReasoningLevelMedium, "budget_tokens", false, 4096},
		{model.ProtocolAnthropicMessages, model.ReasoningLevelHigh, "budget_tokens", false, 8192},
		{model.ProtocolAnthropicMessages, model.ReasoningLevelXHigh, "budget_tokens", false, 16384},
		{model.ProtocolAnthropicMessages, model.ReasoningLevelMax, "budget_tokens", false, 32768},
		{model.ProtocolAnthropicMessages, model.ReasoningLevelAdaptive, "adaptive", false, nil},
		{model.ProtocolAnthropicMessages, model.ReasoningLevelOff, "disabled", false, nil},
	}
	for _, c := range cases {
		got := model.DefaultReasoningMapping(c.protocol, c.level)
		if c.wantNil {
			if got != nil {
				t.Errorf("%s/%s 应为 nil，实际 %+v", c.protocol, c.level, got)
			}
			continue
		}
		if got == nil {
			t.Errorf("%s/%s 应返回映射", c.protocol, c.level)
			continue
		}
		if got.Kind != c.wantKind {
			t.Errorf("%s/%s kind = %q, want %q", c.protocol, c.level, got.Kind, c.wantKind)
		}
		if c.wantVal != nil && got.Value != c.wantVal {
			t.Errorf("%s/%s value = %v, want %v", c.protocol, c.level, got.Value, c.wantVal)
		}
	}
}

// 协议支持性判定必须与 CMP 一致（尤其 Anthropic 的 1024 下限与输出上限约束）。
func TestIsReasoningMappingSupported(t *testing.T) {
	limit8192 := int64(8192)

	cases := []struct {
		name     string
		protocol model.ProviderProtocol
		mapping  model.ReasoningMapping
		limit    *int64
		want     bool
	}{
		{"openai disabled", model.ProtocolOpenAIChatCompletions, model.ReasoningMapping{Kind: "disabled"}, nil, true},
		{"openai effort", model.ProtocolOpenAIChatCompletions, model.ReasoningMapping{Kind: "effort", Value: "high"}, nil, true},
		{"openai effort empty", model.ProtocolOpenAIChatCompletions, model.ReasoningMapping{Kind: "effort", Value: ""}, nil, false},
		{"openai budget unsupported", model.ProtocolOpenAIChatCompletions, model.ReasoningMapping{Kind: "budget_tokens", Value: 1024}, nil, false},
		{"gemini native", model.ProtocolGeminiGenerateContent, model.ReasoningMapping{Kind: "native_level", Value: "high"}, nil, true},
		{"gemini budget ok", model.ProtocolGeminiGenerateContent, model.ReasoningMapping{Kind: "budget_tokens", Value: 2048}, nil, true},
		{"gemini budget -1", model.ProtocolGeminiGenerateContent, model.ReasoningMapping{Kind: "budget_tokens", Value: -1}, nil, true},
		{"gemini budget below -1", model.ProtocolGeminiGenerateContent, model.ReasoningMapping{Kind: "budget_tokens", Value: -5}, nil, false},
		{"anthropic adaptive", model.ProtocolAnthropicMessages, model.ReasoningMapping{Kind: "adaptive"}, nil, true},
		{"anthropic budget 1024", model.ProtocolAnthropicMessages, model.ReasoningMapping{Kind: "budget_tokens", Value: 1024}, nil, true},
		{"anthropic budget 512", model.ProtocolAnthropicMessages, model.ReasoningMapping{Kind: "budget_tokens", Value: 512}, nil, false},
		{"anthropic budget -1", model.ProtocolAnthropicMessages, model.ReasoningMapping{Kind: "budget_tokens", Value: -1}, nil, true},
		{"anthropic budget equals limit", model.ProtocolAnthropicMessages, model.ReasoningMapping{Kind: "budget_tokens", Value: 8192}, &limit8192, false},
		{"anthropic budget below limit", model.ProtocolAnthropicMessages, model.ReasoningMapping{Kind: "budget_tokens", Value: 4096}, &limit8192, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := model.IsReasoningMappingSupported(c.protocol, c.mapping, c.limit); got != c.want {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

// 档位解析：配置优先于协议默认值。
func TestResolveReasoningMapping(t *testing.T) {
	configured := map[model.ReasoningLevel]model.ReasoningMapping{
		model.ReasoningLevelHigh: {Kind: "effort", Value: "xhigh"},
	}
	got := model.ResolveReasoningMapping(model.ProtocolOpenAIChatCompletions, model.ReasoningLevelHigh, configured, nil)
	if got == nil || got.Value != "xhigh" {
		t.Fatalf("应优先使用配置映射，实际 %+v", got)
	}
	// 未配置档位回落到协议默认
	got2 := model.ResolveReasoningMapping(model.ProtocolOpenAIChatCompletions, model.ReasoningLevelLow, configured, nil)
	if got2 == nil || got2.Value != "low" {
		t.Fatalf("未配置档位应回落到默认，实际 %+v", got2)
	}
}

// 能力表解析失败必须显式报错。
func TestParseReasoningMappingsErrors(t *testing.T) {
	if _, err := model.ParseReasoningMappings(map[string]any{"bogus": map[string]any{"kind": "effort"}}); err == nil {
		t.Error("未知档位应报错")
	}
	if _, err := model.ParseReasoningMappings(map[string]any{"high": "not-object"}); err == nil {
		t.Error("非对象值应报错")
	}
	if _, err := model.ParseReasoningMappings(map[string]any{"high": map[string]any{"value": "x"}}); err == nil {
		t.Error("缺少 kind 应报错")
	}
	if _, err := model.ParseReasoningMappings(map[string]any{"high": map[string]any{"kind": ""}}); err == nil {
		t.Error("空 kind 应报错")
	}
	if _, err := model.ParseReasoningMappings(map[string]any{"high": map[string]any{"kind": "effort", "bogus": 1}}); err == nil {
		t.Error("未知字段应报错")
	}
	ok, err := model.ParseReasoningMappings(map[string]any{"high": map[string]any{"kind": "effort", "value": "high"}})
	if err != nil {
		t.Fatalf("合法配置应解析成功: %v", err)
	}
	if ok[model.ReasoningLevelHigh].Kind != "effort" {
		t.Error("解析结果不正确")
	}
}

// 端到端：OpenAI 协议 + high 档位应解析出 effort 映射。
func TestResolveExecutionOpenAIEffort(t *testing.T) {
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Name: "OpenAI", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{{
			BindingID: "b", ProviderConfigID: "p", Enabled: true, ProviderModelID: "gpt-4o",
			Capabilities: model.ModelCapabilities{
				Reasoning: model.ReasoningCapability{Supported: bp(true)},
			},
		}},
		ModelRouteVariants: []model.ModelRouteVariant{{
			VariantID: "v", BindingID: sptr("b"), CatalogModelID: "gpt-4o", Enabled: true,
		}},
	}

	high := model.ReasoningLevelHigh
	exec, err := ResolveExecution(cfg, &cfg.ModelRouteVariants[0], RequestParameterOverrides{
		ReasoningLevel: &high,
	})
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if exec.ReasoningMapping == nil || exec.ReasoningMapping.Kind != "effort" {
		t.Fatalf("应解析为 effort，实际 %+v", exec.ReasoningMapping)
	}
	if exec.ExecutionProfile == nil {
		t.Fatal("应生成推理画像")
	}
	if exec.ExecutionProfile.Level == nil || *exec.ExecutionProfile.Level != model.ReasoningLevelHigh {
		t.Error("画像档位应为 high")
	}
	if exec.TargetUpstreamModelID != "gpt-4o" {
		t.Errorf("目标模型 = %q", exec.TargetUpstreamModelID)
	}
}

// 端到端：Anthropic + budget_tokens 必须由预算推导 max_tokens。
func TestResolveExecutionAnthropicBudgetDerivesMaxTokens(t *testing.T) {
	outLimit := int64(16384)
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Name: "Anthropic", Protocol: model.ProtocolAnthropicMessages, Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{{
			BindingID: "b", ProviderConfigID: "p", Enabled: true, ProviderModelID: "claude-3-7-sonnet",
			TokenLimits: model.ModelTokenLimits{OutputTokenLimit: &outLimit},
			Capabilities: model.ModelCapabilities{
				Reasoning: model.ReasoningCapability{Supported: bp(true)},
			},
		}},
		ModelRouteVariants: []model.ModelRouteVariant{{
			VariantID: "v", BindingID: sptr("b"), CatalogModelID: "claude", Enabled: true,
		}},
	}

	high := model.ReasoningLevelHigh
	exec, err := ResolveExecution(cfg, &cfg.ModelRouteVariants[0], RequestParameterOverrides{
		ReasoningLevel: &high,
	})
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if exec.ReasoningMapping == nil || exec.ReasoningMapping.Kind != "budget_tokens" {
		t.Fatalf("应为 budget_tokens，实际 %+v", exec.ReasoningMapping)
	}
	// budget=8192 -> maxTokens = min(8192+4096, 16384) = 12288
	if exec.MaxTokens == nil || *exec.MaxTokens != 12288 {
		t.Errorf("MaxTokens = %v, want 12288", exec.MaxTokens)
	}
}

// 显式指定 max_tokens 时不得被预算推导覆盖。
func TestResolveExecutionRespectsExplicitMaxTokens(t *testing.T) {
	outLimit := int64(16384)
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Protocol: model.ProtocolAnthropicMessages, Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{{
			BindingID: "b", ProviderConfigID: "p", Enabled: true, ProviderModelID: "claude",
			TokenLimits:  model.ModelTokenLimits{OutputTokenLimit: &outLimit},
			Capabilities: model.ModelCapabilities{Reasoning: model.ReasoningCapability{Supported: bp(true)}},
		}},
		ModelRouteVariants: []model.ModelRouteVariant{{VariantID: "v", BindingID: sptr("b"), CatalogModelID: "c", Enabled: true}},
	}
	explicit := 777
	high := model.ReasoningLevelHigh
	exec, err := ResolveExecution(cfg, &cfg.ModelRouteVariants[0], RequestParameterOverrides{
		ReasoningLevel: &high,
		MaxTokens:      &explicit,
	})
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if exec.MaxTokens == nil || *exec.MaxTokens != 777 {
		t.Errorf("显式 maxTokens 应被保留，实际 %v", exec.MaxTokens)
	}
}

// 禁用/未绑定/Provider 缺失必须显式报错。
func TestResolveExecutionRejectsInvalidChain(t *testing.T) {
	bindings := []model.ProviderModelBinding{{
		BindingID: "b", ProviderConfigID: "p", Enabled: false, ProviderModelID: "m",
	}}

	// 禁用绑定
	cfg1 := model.AppConfig{
		Providers:             []model.Provider{{ID: "p", Enabled: true}},
		ProviderModelBindings: bindings,
		ModelRouteVariants:    []model.ModelRouteVariant{{VariantID: "v", BindingID: sptr("b"), Enabled: true}},
	}
	if _, err := ResolveExecution(cfg1, &cfg1.ModelRouteVariants[0], RequestParameterOverrides{}); err == nil {
		t.Error("禁用绑定应报错")
	}

	// Provider 未配置
	cfg2 := model.AppConfig{
		Providers:             []model.Provider{},
		ProviderModelBindings: []model.ProviderModelBinding{{BindingID: "b", ProviderConfigID: "missing", Enabled: true}},
		ModelRouteVariants:    []model.ModelRouteVariant{{VariantID: "v", BindingID: sptr("b"), Enabled: true}},
	}
	if _, err := ResolveExecution(cfg2, &cfg2.ModelRouteVariants[0], RequestParameterOverrides{}); err == nil {
		t.Error("Provider 未配置应报错")
	}

	// Provider 已禁用
	cfg3 := model.AppConfig{
		Providers:             []model.Provider{{ID: "p", Enabled: false, Name: "P"}},
		ProviderModelBindings: []model.ProviderModelBinding{{BindingID: "b", ProviderConfigID: "p", Enabled: true}},
		ModelRouteVariants:    []model.ModelRouteVariant{{VariantID: "v", BindingID: sptr("b"), Enabled: true}},
	}
	if _, err := ResolveExecution(cfg3, &cfg3.ModelRouteVariants[0], RequestParameterOverrides{}); err == nil {
		t.Error("禁用 Provider 应报错")
	}

	// 禁用变体
	cfg4 := model.AppConfig{
		Providers:             []model.Provider{{ID: "p", Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{{BindingID: "b", ProviderConfigID: "p", Enabled: true}},
		ModelRouteVariants:    []model.ModelRouteVariant{{VariantID: "v", BindingID: sptr("b"), Enabled: false}},
	}
	if _, err := ResolveExecution(cfg4, &cfg4.ModelRouteVariants[0], RequestParameterOverrides{}); err == nil {
		t.Error("禁用变体应报错")
	}
}

// 明确不支持推理却请求非 off 档位必须报错。
func TestResolveExecutionRejectsUnsupportedReasoning(t *testing.T) {
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{{
			BindingID: "b", ProviderConfigID: "p", Enabled: true, ProviderModelID: "m",
			Capabilities: model.ModelCapabilities{
				Reasoning: model.ReasoningCapability{Supported: bp(false)},
			},
		}},
		ModelRouteVariants: []model.ModelRouteVariant{{VariantID: "v", BindingID: sptr("b"), Enabled: true}},
	}
	high := model.ReasoningLevelHigh
	if _, err := ResolveExecution(cfg, &cfg.ModelRouteVariants[0], RequestParameterOverrides{ReasoningLevel: &high}); err == nil {
		t.Error("不支持推理却请求 high 应报错")
	}
	// off 档位必须放行
	off := model.ReasoningLevelOff
	if _, err := ResolveExecution(cfg, &cfg.ModelRouteVariants[0], RequestParameterOverrides{ReasoningLevel: &off}); err != nil {
		t.Fatalf("off 档位应放行: %v", err)
	}
}

// 未声明推理能力却请求档位必须报错（防止配置缺失被静默吞掉）。
func TestResolveExecutionRejectsUndeclaredReasoning(t *testing.T) {
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{{
			BindingID: "b", ProviderConfigID: "p", Enabled: true, ProviderModelID: "m",
		}},
		ModelRouteVariants: []model.ModelRouteVariant{{VariantID: "v", BindingID: sptr("b"), Enabled: true}},
	}
	high := model.ReasoningLevelHigh
	if _, err := ResolveExecution(cfg, &cfg.ModelRouteVariants[0], RequestParameterOverrides{ReasoningLevel: &high}); err == nil {
		t.Error("未声明推理能力却请求档位应报错")
	}
}
