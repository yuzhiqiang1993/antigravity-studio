package proxy

import (
	"encoding/json"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// decodeBody 解析上游请求体，失败即终止用例。
func decodeBody(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		t.Fatalf("上游请求体不是合法 JSON: %v (%s)", err, string(body))
	}
	return root
}

func ip(v int) *int { return &v }

// Anthropic: 预算为 -1 时必须降级为 adaptive，而不是写出 enabled + budget_tokens=-1。
func TestApplyAnthropicBudgetMinusOneDegradesAdaptive(t *testing.T) {
	diag := model.NewDiagnosticCollector()
	budget := -1
	exec := &ResolvedExecution{
		Provider:         model.Provider{Protocol: model.ProtocolAnthropicMessages},
		ReasoningMapping: &model.ReasoningMapping{Kind: "budget_tokens", Value: -1},
		EffectiveBudget:  &budget,
	}
	root := decodeBody(t, applyParamOverrides([]byte(`{"model":"c","messages":[]}`), exec, diag))
	thinking, ok := root["thinking"].(map[string]any)
	if !ok {
		t.Fatalf("缺少 thinking: %v", root)
	}
	if thinking["type"] != "adaptive" {
		t.Errorf("type = %v, want adaptive", thinking["type"])
	}
	if _, bad := thinking["budget_tokens"]; bad {
		t.Errorf("adaptive 不得携带 budget_tokens: %v", thinking)
	}
}

// Anthropic: 关闭思考必须显式写 type=disabled（而非删除字段）。
func TestApplyAnthropicDisabledWritesExplicitType(t *testing.T) {
	diag := model.NewDiagnosticCollector()
	exec := &ResolvedExecution{
		Provider:         model.Provider{Protocol: model.ProtocolAnthropicMessages},
		ReasoningMapping: &model.ReasoningMapping{Kind: "disabled"},
	}
	root := decodeBody(t, applyParamOverrides(
		[]byte(`{"model":"c","messages":[],"thinking":{"type":"enabled","budget_tokens":4096}}`), exec, diag))
	thinking, ok := root["thinking"].(map[string]any)
	if !ok {
		t.Fatalf("缺少 thinking: %v", root)
	}
	if thinking["type"] != "disabled" {
		t.Errorf("type = %v, want disabled", thinking["type"])
	}
	if _, bad := thinking["budget_tokens"]; bad {
		t.Errorf("disabled 不得残留 budget_tokens: %v", thinking)
	}
}

// Anthropic: 开启思考时必须丢弃 temperature/top_p，且 max_tokens 必须大于预算。
func TestApplyAnthropicThinkingStripsSamplingAndRaisesMaxTokens(t *testing.T) {
	diag := model.NewDiagnosticCollector()
	temp, topP := 0.7, 0.9
	exec := &ResolvedExecution{
		Provider:         model.Provider{Protocol: model.ProtocolAnthropicMessages},
		Temperature:      &temp,
		TopP:             &topP,
		ReasoningMapping: &model.ReasoningMapping{Kind: "budget_tokens", Value: 4096},
	}
	root := decodeBody(t, applyParamOverrides([]byte(`{"model":"c","messages":[]}`), exec, diag))
	if _, bad := root["temperature"]; bad {
		t.Errorf("开启 thinking 时不得写 temperature: %v", root)
	}
	if _, bad := root["top_p"]; bad {
		t.Errorf("开启 thinking 时不得写 top_p: %v", root)
	}
	if got := root["thinking"].(map[string]any)["budget_tokens"]; got != float64(4096) {
		t.Errorf("budget_tokens = %v, want 4096", got)
	}
	mt, _ := root["max_tokens"].(float64)
	if int(mt) <= 4096 {
		t.Errorf("max_tokens = %v, 必须大于预算 4096", root["max_tokens"])
	}
}

// Anthropic: 低于 1024 的思考预算必须被钳位到 1024。
func TestApplyAnthropicBudgetClampedTo1024(t *testing.T) {
	diag := model.NewDiagnosticCollector()
	exec := &ResolvedExecution{
		Provider:         model.Provider{Protocol: model.ProtocolAnthropicMessages},
		ReasoningMapping: &model.ReasoningMapping{Kind: "budget_tokens", Value: 200},
	}
	root := decodeBody(t, applyParamOverrides([]byte(`{"model":"c","messages":[]}`), exec, diag))
	if got := root["thinking"].(map[string]any)["budget_tokens"]; got != float64(1024) {
		t.Errorf("budget_tokens = %v, want 1024 (钳位下限)", got)
	}
}

// Anthropic: effort 型映射必须写成 thinking=adaptive + output_config.effort。
func TestApplyAnthropicEffortMapping(t *testing.T) {
	diag := model.NewDiagnosticCollector()
	exec := &ResolvedExecution{
		Provider:         model.Provider{Protocol: model.ProtocolAnthropicMessages},
		ReasoningMapping: &model.ReasoningMapping{Kind: "effort", Value: "high"},
	}
	root := decodeBody(t, applyParamOverrides([]byte(`{"model":"c","messages":[]}`), exec, diag))
	if got := root["thinking"].(map[string]any)["type"]; got != "adaptive" {
		t.Errorf("thinking.type = %v, want adaptive", got)
	}
	outCfg, ok := root["output_config"].(map[string]any)
	if !ok || outCfg["effort"] != "high" {
		t.Errorf("output_config = %v, want effort=high", root["output_config"])
	}
}

// Gemini 3 系列必须用 thinkingLevel：native_level 档位被规整为大写档位。
func TestApplyGemini3UsesThinkingLevel(t *testing.T) {
	diag := model.NewDiagnosticCollector()
	exec := &ResolvedExecution{
		Provider:              model.Provider{Protocol: model.ProtocolGeminiGenerateContent},
		ReasoningMapping:      &model.ReasoningMapping{Kind: "native_level", Value: "high"},
		TargetUpstreamModelID: "gemini-3-pro",
	}
	root := decodeBody(t, applyParamOverrides([]byte(`{"contents":[]}`), exec, diag))
	tc, ok := root["generationConfig"].(map[string]any)["thinkingConfig"].(map[string]any)
	if !ok {
		t.Fatalf("缺少 thinkingConfig: %v", root)
	}
	if tc["thinkingLevel"] != "HIGH" {
		t.Errorf("thinkingLevel = %v, want HIGH", tc["thinkingLevel"])
	}
	if _, bad := tc["thinkingBudget"]; bad {
		t.Errorf("Gemini 3 不得使用 thinkingBudget: %v", tc)
	}
	// LEVEL 样式下 includeThoughts 默认 true
	if tc["includeThoughts"] != true {
		t.Errorf("includeThoughts = %v, want true (LEVEL 默认回传)", tc["includeThoughts"])
	}
}

// Gemini 2.5 Flash 必须用 thinkingBudget，并钳位到 [0, 24576]。
func TestApplyGemini25FlashBudgetClamped(t *testing.T) {
	diag := model.NewDiagnosticCollector()
	exec := &ResolvedExecution{
		Provider:              model.Provider{Protocol: model.ProtocolGeminiGenerateContent},
		ReasoningMapping:      &model.ReasoningMapping{Kind: "budget_tokens", Value: 999999},
		TargetUpstreamModelID: "gemini-2.5-flash",
	}
	root := decodeBody(t, applyParamOverrides([]byte(`{"contents":[]}`), exec, diag))
	tc, ok := root["generationConfig"].(map[string]any)["thinkingConfig"].(map[string]any)
	if !ok {
		t.Fatalf("缺少 thinkingConfig: %v", root)
	}
	if tc["thinkingBudget"] != float64(24576) {
		t.Errorf("thinkingBudget = %v, want 24576 (钳位上限)", tc["thinkingBudget"])
	}
	if _, bad := tc["thinkingLevel"]; bad {
		t.Errorf("2.5 Flash 不得使用 thinkingLevel: %v", tc)
	}
}

// Gemini 3 上收到 budget_tokens 时必须反算成档位，而不是直接下发 thinkingBudget。
func TestApplyGemini3BudgetConvertedToLevel(t *testing.T) {
	diag := model.NewDiagnosticCollector()
	exec := &ResolvedExecution{
		Provider:              model.Provider{Protocol: model.ProtocolGeminiGenerateContent},
		ReasoningMapping:      &model.ReasoningMapping{Kind: "budget_tokens", Value: 4096},
		TargetUpstreamModelID: "gemini-3-flash",
	}
	root := decodeBody(t, applyParamOverrides([]byte(`{"contents":[]}`), exec, diag))
	tc := root["generationConfig"].(map[string]any)["thinkingConfig"].(map[string]any)
	if tc["thinkingLevel"] != "MEDIUM" {
		t.Errorf("thinkingLevel = %v, want MEDIUM (budget 4096 梯度)", tc["thinkingLevel"])
	}
	if _, bad := tc["thinkingBudget"]; bad {
		t.Errorf("Gemini 3 不得使用 thinkingBudget: %v", tc)
	}
}

// Gemini 关闭思考：LEVEL 样式写 thinkingLevel=OFF，BUDGET 样式写 thinkingBudget=0。
func TestApplyGeminiDisabledPerStyle(t *testing.T) {
	diag := model.NewDiagnosticCollector()
	var tc map[string]any
	// LEVEL 样式（Gemini 3）：必须写 thinkingLevel=OFF，且不得出现 thinkingBudget
	levelExec := &ResolvedExecution{
		Provider:              model.Provider{Protocol: model.ProtocolGeminiGenerateContent},
		ReasoningMapping:      &model.ReasoningMapping{Kind: "disabled"},
		TargetUpstreamModelID: "gemini-3-pro",
	}
	tc = decodeBody(t, applyParamOverrides([]byte(`{"contents":[]}`), levelExec, diag))["generationConfig"].(map[string]any)["thinkingConfig"].(map[string]any)
	if tc["thinkingLevel"] != "OFF" {
		t.Errorf("Gemini 3 disabled 应写 thinkingLevel=OFF, got %v", tc["thinkingLevel"])
	}
	if _, bad := tc["thinkingBudget"]; bad {
		t.Errorf("Gemini 3 (LEVEL 样式) 不得写 thinkingBudget: %v", tc)
	}

	// BUDGET 样式（2.5 Flash）：必须写 thinkingBudget=0，且不得出现 thinkingLevel
	budgetExec := &ResolvedExecution{
		Provider:              model.Provider{Protocol: model.ProtocolGeminiGenerateContent},
		ReasoningMapping:      &model.ReasoningMapping{Kind: "disabled"},
		TargetUpstreamModelID: "gemini-2.5-flash",
	}
	tc = decodeBody(t, applyParamOverrides([]byte(`{"contents":[]}`), budgetExec, diag))["generationConfig"].(map[string]any)["thinkingConfig"].(map[string]any)
	if tc["thinkingBudget"] != float64(0) {
		t.Errorf("2.5 Flash disabled 应写 thinkingBudget=0, got %v", tc["thinkingBudget"])
	}
	if _, bad := tc["thinkingLevel"]; bad {
		t.Errorf("2.5 Flash (BUDGET 样式) 不得写 thinkingLevel: %v", tc)
	}
}

// OpenAI Responses 必须用嵌套 reasoning.effort 与 max_output_tokens。
func TestApplyOpenAIResponsesNestedEffort(t *testing.T) {
	diag := model.NewDiagnosticCollector()
	exec := &ResolvedExecution{
		Provider:         model.Provider{Protocol: model.ProtocolOpenAIResponses},
		MaxTokens:        ip(2048),
		ReasoningMapping: &model.ReasoningMapping{Kind: "effort", Value: "high"},
	}
	root := decodeBody(t, applyParamOverrides([]byte(`{"input":[]}`), exec, diag))
	reasoning, ok := root["reasoning"].(map[string]any)
	if !ok {
		t.Fatalf("Responses 必须嵌套 reasoning: %v", root)
	}
	if reasoning["effort"] != "high" {
		t.Errorf("reasoning.effort = %v, want high", reasoning["effort"])
	}
	if _, bad := root["reasoning_effort"]; bad {
		t.Errorf("Responses 不得使用扁平 reasoning_effort: %v", root)
	}
	if root["max_output_tokens"] != float64(2048) {
		t.Errorf("max_output_tokens = %v, want 2048", root["max_output_tokens"])
	}
	if _, bad := root["max_tokens"]; bad {
		t.Errorf("Responses 不得使用 max_tokens: %v", root)
	}
}

// OpenAI Chat Completions 必须用扁平 reasoning_effort，且 disabled 写 "none"。
func TestApplyOpenAIChatFlatEffortAndDisabledNone(t *testing.T) {
	diag := model.NewDiagnosticCollector()
	exec := &ResolvedExecution{
		Provider:         model.Provider{Protocol: model.ProtocolOpenAIChatCompletions},
		ReasoningMapping: &model.ReasoningMapping{Kind: "effort", Value: "low"},
	}
	root := decodeBody(t, applyParamOverrides([]byte(`{"messages":[]}`), exec, diag))
	if root["reasoning_effort"] != "low" {
		t.Errorf("reasoning_effort = %v, want low", root["reasoning_effort"])
	}

	exec.ReasoningMapping = &model.ReasoningMapping{Kind: "disabled"}
	root = decodeBody(t, applyParamOverrides([]byte(`{"messages":[]}`), exec, diag))
	if root["reasoning_effort"] != "none" {
		t.Errorf("disabled 应写 none, got %v", root["reasoning_effort"])
	}
}

// extra_body 必须深合并，不能用整块对象覆盖上游已有嵌套结构。
func TestApplyExtraBodyDeepMerge(t *testing.T) {
	diag := model.NewDiagnosticCollector()
	exec := &ResolvedExecution{
		Provider:  model.Provider{Protocol: model.ProtocolOpenAIChatCompletions},
		ExtraBody: map[string]any{"metadata": map[string]any{"trace": "abc"}},
	}
	root := decodeBody(t, applyParamOverrides(
		[]byte(`{"messages":[],"metadata":{"user":"u1"}}`), exec, diag))
	meta, ok := root["metadata"].(map[string]any)
	if !ok {
		t.Fatalf("metadata 丢失: %v", root)
	}
	if meta["user"] != "u1" || meta["trace"] != "abc" {
		t.Errorf("深合并失败，应同时保留 user 与 trace: %v", meta)
	}
}

// extra_body 中的受保护键不得二次写入（sanitize 与合并双重保险）。
func TestApplyExtraBodySkipsControlledKeys(t *testing.T) {
	diag := model.NewDiagnosticCollector()
	exec := &ResolvedExecution{
		Provider:  model.Provider{Protocol: model.ProtocolOpenAIChatCompletions},
		ExtraBody: map[string]any{"temperature": 9.9, "custom": "keep"},
	}
	root := decodeBody(t, applyParamOverrides([]byte(`{"messages":[]}`), exec, diag))
	if _, bad := root["temperature"]; bad {
		t.Errorf("受保护键 temperature 不得被 extra_body 写入: %v", root)
	}
	if root["custom"] != "keep" {
		t.Errorf("自定义键应保留: %v", root)
	}
}
