package proxy

import (
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// limitBinding 构造带输入上限与白名单分词器的 OpenAI 绑定。
func limitBinding(limit int64, source model.TokenLimitSource, encoding string) model.ProviderModelBinding {
	return model.ProviderModelBinding{
		BindingID:        "b",
		ProviderConfigID: "p",
		ProviderModelID:  "gpt-4o",
		Enabled:          true,
		TokenLimits: model.ModelTokenLimits{
			InputTokenLimit:       &limit,
			InputTokenLimitSource: source,
		},
		Tokenizer: map[string]any{"encoding": encoding},
	}
}

// 估算超出输入上限时必须被拒绝。
func TestInputTokenBudgetRejectsOverflow(t *testing.T) {
	binding := limitBinding(64, model.TokenLimitSourceCatalog, "cl100k_base")
	provider := model.Provider{ID: "p", Protocol: model.ProtocolOpenAIChatCompletions}
	body := `{"messages":[{"role":"user","content":"` + strings.Repeat("a", 4000) + `"}]}`

	err := ValidateInputTokenBudget(provider, binding, decodeJSONObject([]byte(body)), nil)
	if err == nil {
		t.Fatal("超出输入上限应被拒绝")
	}
	if !strings.Contains(err.Error(), "超过模型输入上限") {
		t.Errorf("错误信息不符合 CMP 口径: %v", err)
	}
}

// 估算在保护余量之内时必须放行。
func TestInputTokenBudgetAllowsWithinLimit(t *testing.T) {
	binding := limitBinding(100000, model.TokenLimitSourceConfigured, "o200k_base")
	provider := model.Provider{ID: "p", Protocol: model.ProtocolOpenAIChatCompletions}
	body := `{"messages":[{"role":"user","content":"short question"}]}`
	if err := ValidateInputTokenBudget(provider, binding, decodeJSONObject([]byte(body)), nil); err != nil {
		t.Errorf("应放行: %v", err)
	}
}

// 非 OpenAI 协议必须直接放行（CMP 仅对 OpenAI 做预检）。
func TestInputTokenBudgetSkipsNonOpenAI(t *testing.T) {
	binding := limitBinding(8, model.TokenLimitSourceCatalog, "cl100k_base")
	body := `{"messages":[{"role":"user","content":"` + strings.Repeat("b", 4000) + `"}]}`
	for _, protocol := range []model.ProviderProtocol{
		model.ProtocolAnthropicMessages, model.ProtocolGeminiGenerateContent,
	} {
		provider := model.Provider{ID: "p", Protocol: protocol}
		if err := ValidateInputTokenBudget(provider, binding, decodeJSONObject([]byte(body)), nil); err != nil {
			t.Errorf("%s 应放行: %v", protocol, err)
		}
	}
}

// 未声明输入上限、来源不在白名单、分词器缺失或编码不受支持时都必须放行。
func TestInputTokenBudgetSkipsWhenGuardsMissing(t *testing.T) {
	provider := model.Provider{ID: "p", Protocol: model.ProtocolOpenAIChatCompletions}
	big := `{"messages":[{"role":"user","content":"` + strings.Repeat("c", 4000) + `"}]}`

	// 未声明上限
	noLimit := model.ProviderModelBinding{TokenLimits: model.ModelTokenLimits{}}
	if err := ValidateInputTokenBudget(provider, noLimit, decodeJSONObject([]byte(big)), nil); err != nil {
		t.Errorf("未声明上限应放行: %v", err)
	}
	// 来源为 estimated（不在白名单）
	estimated := limitBinding(8, model.TokenLimitSourceEstimated, "cl100k_base")
	if err := ValidateInputTokenBudget(provider, estimated, decodeJSONObject([]byte(big)), nil); err != nil {
		t.Errorf("非白名单来源应放行: %v", err)
	}
	// 缺少 tokenizer
	noTokenizer := limitBinding(8, model.TokenLimitSourceCatalog, "")
	noTokenizer.Tokenizer = nil
	if err := ValidateInputTokenBudget(provider, noTokenizer, decodeJSONObject([]byte(big)), nil); err != nil {
		t.Errorf("缺少 tokenizer 应放行: %v", err)
	}
	// 编码不受支持
	badEncoding := limitBinding(8, model.TokenLimitSourceCatalog, "gpt2")
	if err := ValidateInputTokenBudget(provider, badEncoding, decodeJSONObject([]byte(big)), nil); err != nil {
		t.Errorf("不受支持的编码应放行: %v", err)
	}
}

// 含图片内容时必须放行（无法按字符估算）。
func TestInputTokenBudgetSkipsImageContent(t *testing.T) {
	binding := limitBinding(8, model.TokenLimitSourceCatalog, "cl100k_base")
	provider := model.Provider{ID: "p", Protocol: model.ProtocolOpenAIChatCompletions}
	body := `{"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"https://x/y.png"}}]}]}`
	if err := ValidateInputTokenBudget(provider, binding, decodeJSONObject([]byte(body)), nil); err != nil {
		t.Errorf("含图片应放行: %v", err)
	}
}

// OpenAI Responses 协议同样要参与预检（CMP 覆盖 chat_completions 与 responses）。
func TestInputTokenBudgetAppliesToResponses(t *testing.T) {
	binding := limitBinding(32, model.TokenLimitSourceCatalog, "cl100k_base")
	provider := model.Provider{ID: "p", Protocol: model.ProtocolOpenAIResponses}
	body := `{"input":[{"role":"user","content":[{"type":"input_text","text":"` +
		strings.Repeat("d", 4000) + `"}]}]}`
	if err := ValidateInputTokenBudget(provider, binding, decodeJSONObject([]byte(body)), nil); err == nil {
		t.Error("Responses 协议超限也应被拒绝")
	}
}

// extra_body 的自定义字段会推高估算量，足以把原本合规的请求推过阈值。
func TestInputTokenBudgetCountsExtraBody(t *testing.T) {
	// CMP 的固定保护余量为 256 Token，因此阈值必须高于该值才能放行短请求
	binding := limitBinding(400, model.TokenLimitSourceCatalog, "cl100k_base")
	provider := model.Provider{ID: "p", Protocol: model.ProtocolOpenAIChatCompletions}
	body := `{"messages":[{"role":"user","content":"tiny"}]}`
	if err := ValidateInputTokenBudget(provider, binding, decodeJSONObject([]byte(body)), nil); err != nil {
		t.Fatalf("无 extra_body 时应放行: %v", err)
	}
	extra := map[string]any{"blob": strings.Repeat("z", 2000)}
	if err := ValidateInputTokenBudget(provider, binding, decodeJSONObject([]byte(body)), extra); err == nil {
		t.Error("extra_body 推高估算后应被拒绝")
	}
}

// 估算函数本身必须稳定：4 字符约 1 Token，固定 256 保护余量。
func TestEstimateInputTokensShape(t *testing.T) {
	// 仅一条短消息：3 (基础) + 4 (消息) + ~3 (字符)
	got := estimateInputTokens(decodeJSONObject([]byte(`{"messages":[{"role":"user","content":"hello"}]}`)))
	if got <= 0 || got > 20 {
		t.Errorf("短消息估算应落在 (0, 20]，实际 %d", got)
	}
	// 字符量线性增长：长度 4 倍的文本应得到约 4 倍 Token
	short := estimateInputTokens(decodeJSONObject([]byte(`{"messages":[{"role":"user","content":"` +
		strings.Repeat("a", 100) + `"}]}`)))
	long := estimateInputTokens(decodeJSONObject([]byte(`{"messages":[{"role":"user","content":"` +
		strings.Repeat("a", 400) + `"}]}`)))
	if long < short*3 {
		t.Errorf("估算未随字符量线性增长: short=%d long=%d", short, long)
	}
}
