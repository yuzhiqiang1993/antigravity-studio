package proxy

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 测试从 Gemini 风格与 OpenAI 风格请求体中准确提取参数与推理配置
func TestExtractParameterOverrides(t *testing.T) {
	geminiBody := []byte(`{
		"generationConfig": {
			"temperature": 0.7,
			"maxOutputTokens": 2048,
			"topP": 0.95,
			"topK": 40,
			"thinkingConfig": {
				"thinkingBudget": 4096,
				"thinkingLevel": "high"
			}
		},
		"extra_body": {
			"custom_flag": true,
			"temperature": 9.9
		}
	}`)

	overrides := extractParameterOverrides(geminiBody)
	if overrides.Temperature == nil || *overrides.Temperature != 0.7 {
		t.Errorf("Temperature = %v, want 0.7", overrides.Temperature)
	}
	if overrides.MaxTokens == nil || *overrides.MaxTokens != 2048 {
		t.Errorf("MaxTokens = %v, want 2048", overrides.MaxTokens)
	}
	if overrides.TopP == nil || *overrides.TopP != 0.95 {
		t.Errorf("TopP = %v, want 0.95", overrides.TopP)
	}
	if overrides.TopK == nil || *overrides.TopK != 40 {
		t.Errorf("TopK = %v, want 40", overrides.TopK)
	}
	if overrides.ReasoningBudget == nil || *overrides.ReasoningBudget != 4096 {
		t.Errorf("ReasoningBudget = %v, want 4096", overrides.ReasoningBudget)
	}
	if overrides.ReasoningLevel == nil || *overrides.ReasoningLevel != model.ReasoningLevelHigh {
		t.Errorf("ReasoningLevel = %v, want high", overrides.ReasoningLevel)
	}
	if overrides.ExtraBody == nil || overrides.ExtraBody["custom_flag"] != true {
		t.Errorf("ExtraBody custom_flag missing")
	}
}

// 测试 OpenAI 风格的参数提取
func TestExtractParameterOverridesOpenAI(t *testing.T) {
	openaiBody := []byte(`{
		"temperature": 0.2,
		"max_tokens": 1024,
		"top_p": 0.8,
		"reasoning_effort": "low"
	}`)

	overrides := extractParameterOverrides(openaiBody)
	if overrides.Temperature == nil || *overrides.Temperature != 0.2 {
		t.Errorf("Temperature = %v, want 0.2", overrides.Temperature)
	}
	if overrides.MaxTokens == nil || *overrides.MaxTokens != 1024 {
		t.Errorf("MaxTokens = %v, want 1024", overrides.MaxTokens)
	}
	if overrides.TopP == nil || *overrides.TopP != 0.8 {
		t.Errorf("TopP = %v, want 0.8", overrides.TopP)
	}
	if overrides.ReasoningLevel == nil || *overrides.ReasoningLevel != model.ReasoningLevelLow {
		t.Errorf("ReasoningLevel = %v, want low", overrides.ReasoningLevel)
	}
}

// 测试 applyParamOverrides 针对 Anthropic 协议的参数重写与 thinking 注入
func TestApplyParamOverridesAnthropic(t *testing.T) {
	diag := model.NewDiagnosticCollector()
	base := []byte(`{"model":"claude","messages":[]}`)
	maxTok := 4096
	temp := 0.5
	exec := &ResolvedExecution{
		Provider: model.Provider{
			Protocol: model.ProtocolAnthropicMessages,
		},
		MaxTokens:        &maxTok,
		Temperature:      &temp,
		ReasoningMapping: &model.ReasoningMapping{Kind: "budget_tokens", Value: 2048},
		ExtraBody:        map[string]any{"custom_header": "val"},
	}

	result := applyParamOverrides(base, exec, diag)
	resStr := string(result)
	// thinking 启用时不得写入 temperature
	if contains(resStr, `"temperature"`) {
		t.Errorf("Anthropic 启用 thinking 时不得写入 temperature: %s", resStr)
	}
	if !contains(resStr, `"max_tokens":4096`) {
		t.Errorf("缺少 max_tokens: %s", resStr)
	}
	if !contains(resStr, `"budget_tokens":2048`) {
		t.Errorf("缺少 thinking.budget_tokens: %s", resStr)
	}
	if !contains(resStr, `"custom_header":"val"`) {
		t.Errorf("缺少 extra_body 字段: %s", resStr)
	}
}

func contains(s, substr string) bool {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
