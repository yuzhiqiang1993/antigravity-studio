package requestctx

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// OpenAI 输入 Token 本地预检。
//
// 目的：在请求真正发往上游前，用字符长度粗估输入 Token 是否超出模型声明的
// 输入上限，避免上游返回难以归因的上下文超限错误。这是一道**前置闸门**，
// 命中时以 400 拒绝。
//
// 启用条件（任一条不满足都直接放行）：
//   - 协议必须是 OpenAI Chat Completions 或 Responses；
//   - binding 必须声明了 inputTokenLimit，且来源为 CATALOG 或 CONFIGURED；
//   - binding 必须带 tokenizer.encoding，且为 cl100k_base / o200k_base；
//   - 请求中不得包含图片内容（图片无法按字符估算）。

// inputBudgetProtectedHeadroomTokens 估算值的固定保护余量。
const inputBudgetProtectedHeadroomTokens int64 = 256

// needsInputTokenBudgetCheck 判断当前 Provider 与模型绑定是否启用了本地输入 Token 预算闸门。
func needsInputTokenBudgetCheck(provider model.Provider, binding model.ProviderModelBinding) bool {
	if provider.Protocol != model.ProtocolOpenAIChatCompletions &&
		provider.Protocol != model.ProtocolOpenAIResponses {
		return false
	}
	if binding.TokenLimits.InputTokenLimit == nil {
		return false
	}
	if binding.TokenLimits.InputTokenLimitSource != model.TokenLimitSourceCatalog &&
		binding.TokenLimits.InputTokenLimitSource != model.TokenLimitSourceConfigured {
		return false
	}
	return bindingSupportsTokenEstimate(binding)
}

// ValidateInputTokenBudget 校验请求估算 Token 是否超出模型输入上限。
//
// 返回的 error 非 nil 表示必须以 400 拒绝该请求；nil 表示放行。
func ValidateInputTokenBudget(
	provider model.Provider,
	binding model.ProviderModelBinding,
	root, extraBody jsonwire.Object,
) error {
	if !needsInputTokenBudgetCheck(provider, binding) {
		return nil
	}
	limit := binding.TokenLimits.InputTokenLimit
	tokens, hasImage := estimateInputTokens(root)
	if hasImage {
		return nil
	}
	for k, v := range extraBody {
		tokens += 8 + estimateText(k) + estimateJSONValue(v)
	}

	protectedTokens := tokens + max(inputBudgetProtectedHeadroomTokens, tokens*5/100)
	if protectedTokens <= *limit {
		return nil
	}
	return fmt.Errorf(
		"本地 Token 预检拒绝请求：估算 %d Token 超过模型输入上限 %d",
		protectedTokens, *limit,
	)
}

// bindingSupportsTokenEstimate 判定绑定的分词器是否可用于本地估算。
func bindingSupportsTokenEstimate(binding model.ProviderModelBinding) bool {
	tokenizer, ok := binding.Tokenizer.(map[string]any)
	if !ok {
		return false
	}
	raw, ok := tokenizer["encoding"].(string)
	if !ok {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "cl100k_base", "o200k_base":
		return true
	}
	return false
}

// estimateInputTokens 一次扫描同时识别图片和文本。图片无法按字符估算，
// 无论 image_url、input_image、imageUrl 的值是否为 null，均交给上游判定。
func estimateInputTokens(root jsonwire.Object) (tokens int64, hasImage bool) {
	tokens = 3
	for _, key := range []string{"instructions", "system"} {
		if s, ok := root.String(key); ok && s != "" {
			tokens += 4 + estimateText(s)
		}
	}
	for _, key := range []string{"messages", "input"} {
		for _, msg := range root.Objects(key) {
			tokens += 4
			if text, ok := msg.String("content"); ok {
				tokens += estimateText(text)
				continue
			}
			for _, block := range msg.Objects("content") {
				if block["image_url"] != nil || block["input_image"] != nil || block["imageUrl"] != nil {
					return 0, true
				}
				switch kind, _ := block.String("type"); kind {
				case "thinking", "reasoning":
					tokens += 8 + estimateText(block.FirstString("thinking"))
				default:
					tokens += estimateText(block.FirstString("text"))
				}
			}
		}
	}
	for _, tool := range root.Objects("tools") {
		tokens += 8 + estimateText(tool.FirstString("name")) + estimateText(tool.FirstString("description"))
		if fn := tool.Object("function"); fn != nil {
			tokens += estimateText(fn.FirstString("name")) + estimateText(fn.FirstString("description")) + estimateJSONValue(fn["parameters"])
		}
	}
	return tokens, false
}

// estimateText 按 4 字符约等于 1 Token 估算。
func estimateText(text string) int64 {
	if text == "" {
		return 0
	}
	return (int64(len(text)) + 3) / 4
}

// estimateJSONValue 递归估算 JSON 值的 Token 量。
//
// 每个字符串按 content.length + 2 计，对象与数组各加 2。
func estimateJSONValue(raw json.RawMessage) int64 {
	if len(raw) == 0 {
		return 0
	}
	switch raw[0] {
	case '"':
		value, _ := jsonwire.String(raw)
		return int64(len(value)) + 2
	case '{':
		total := int64(2)
		for key, value := range jsonwire.ViewObject(raw) {
			total += int64(len(key)) + 2 + estimateJSONValue(value)
		}
		return total
	case '[':
		total := int64(2)
		for _, value := range jsonwire.Array(raw) {
			total += estimateJSONValue(value)
		}
		return total
	}
	return 0
}
