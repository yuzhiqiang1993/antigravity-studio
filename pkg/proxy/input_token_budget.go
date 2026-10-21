package proxy

import (
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// OpenAI 输入 Token 本地预检。
//
// 1:1 对齐 Kotlin `proxy/.../routing/RouteResolver.validateInputTokenBudget`。
//
// 目的：在请求真正发往上游前，用字符长度粗估输入 Token 是否超出模型声明的
// 输入上限，避免上游返回难以归因的上下文超限错误。这是一道**前置闸门**，
// 命中时以 400 拒绝（CMP 走 RouteResolutionException(400)）。
//
// 注意 CMP 的启用条件相当严格，任一条不满足都直接放行：
//   - 协议必须是 OpenAI Chat Completions 或 Responses；
//   - binding 必须声明了 inputTokenLimit，且来源为 CATALOG 或 CONFIGURED；
//   - binding 必须带 tokenizer.encoding，且为 cl100k_base / o200k_base；
//   - 请求中不得包含图片内容（图片无法按字符估算）。

// inputBudgetProtectedHeadroomTokens 估算值的固定保护余量
// （1:1 对齐 Kotlin maxOf(256L, tokens * 5% / 100) 中的 256 下限）。
const inputBudgetProtectedHeadroomTokens int64 = 256

// ValidateInputTokenBudget 校验请求估算 Token 是否超出模型输入上限。
//
// 返回的 error 非 nil 表示必须以 400 拒绝该请求；nil 表示放行。
func ValidateInputTokenBudget(
	provider model.Provider,
	binding model.ProviderModelBinding,
	root map[string]any,
	extraBody map[string]any,
) error {
	if provider.Protocol != model.ProtocolOpenAIChatCompletions &&
		provider.Protocol != model.ProtocolOpenAIResponses {
		return nil
	}
	limit := binding.TokenLimits.InputTokenLimit
	if limit == nil {
		return nil
	}
	if binding.TokenLimits.InputTokenLimitSource != model.TokenLimitSourceCatalog &&
		binding.TokenLimits.InputTokenLimitSource != model.TokenLimitSourceConfigured {
		return nil
	}
	if !bindingSupportsTokenEstimate(binding) {
		return nil
	}
	// 含图片内容时无法按字符估算，直接放行交由上游判定
	if bodyHasImageContent(root) {
		return nil
	}

	tokens := estimateInputTokens(root)
	for k, v := range extraBody {
		tokens += 8 + estimateText(k) + estimateJSONValue(v)
	}

	protectedTokens := tokens + maxOfInt64(inputBudgetProtectedHeadroomTokens, tokens*5/100)
	if protectedTokens <= *limit {
		return nil
	}
	return fmt.Errorf(
		"本地 Token 预检拒绝请求：估算 %d Token 超过模型输入上限 %d",
		protectedTokens, *limit,
	)
}

// bindingSupportsTokenEstimate 判定绑定的分词器是否可用于本地估算
// （1:1 对齐 Kotlin 的 encoding 白名单判断）。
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

// bodyHasImageContent 判定请求体是否包含图片内容
// （1:1 对齐 Kotlin 对 messages.contents 中出现 Image 的检查）。
//
// OpenAI 多模态图片出现在 content 数组元素的 image_url 字段中；
// Responses 协议则用 input_image。这里同时覆盖两种形态。
func bodyHasImageContent(root map[string]any) bool {
	for _, key := range []string{"messages", "input"} {
		list, ok := root[key].([]any)
		if !ok {
			continue
		}
		for _, item := range list {
			msg, ok := item.(map[string]any)
			if !ok {
				continue
			}
			content, ok := msg["content"].([]any)
			if !ok {
				continue
			}
			for _, part := range content {
				block, ok := part.(map[string]any)
				if !ok {
					continue
				}
				for _, imageKey := range []string{"image_url", "input_image", "imageUrl"} {
					if _, exists := block[imageKey]; exists {
						return true
					}
				}
			}
		}
	}
	return false
}

// estimateInputTokens 按 CMP 口径估算请求输入 Token。
//
// CMP 的估算式（对 OpenAI 协议）：
//
//	tokens = 3
//	tokens += 4 + estimate(systemPrompt)      // system 或 instructions
//	messages: tokens += 4 + 各 content 估算
//	tools:   tokens += 8 + estimate(name) + estimate(description) + estimateJson(parameters)
//
// 其中 Thinking 在 Responses 协议下记 0，其余记 8 + estimate(text)。
func estimateInputTokens(root map[string]any) int64 {
	tokens := int64(3)

	if s, ok := stringOf(root["instructions"]); ok && s != "" {
		tokens += 4 + estimateText(s)
	}
	if s, ok := stringOf(root["system"]); ok && s != "" {
		tokens += 4 + estimateText(s)
	}

	for _, key := range []string{"messages", "input"} {
		list, ok := root[key].([]any)
		if !ok {
			continue
		}
		for _, item := range list {
			msg, ok := item.(map[string]any)
			if !ok {
				continue
			}
			tokens += 4
			tokens += estimateMessageContent(msg)
		}
	}

	if tools, ok := root["tools"].([]any); ok {
		for _, item := range tools {
			tool, ok := item.(map[string]any)
			if !ok {
				continue
			}
			tokens += 8
			tokens += estimateText(stringField(tool, "name"))
			tokens += estimateText(stringField(tool, "description"))
			// tools 的 schema 可能嵌在 function / parameters / input_schema 中
			if fn, ok := tool["function"].(map[string]any); ok {
				tokens += estimateText(stringField(fn, "name"))
				tokens += estimateText(stringField(fn, "description"))
				if params, ok := fn["parameters"]; ok {
					tokens += estimateJSONValue(params)
				}
			}
		}
	}

	return tokens
}

// estimateMessageContent 估算单条消息内容的 Token 量。
func estimateMessageContent(msg map[string]any) int64 {
	var tokens int64
	switch content := msg["content"].(type) {
	case string:
		tokens += estimateText(content)
	case []any:
		for _, part := range content {
			block, ok := part.(map[string]any)
			if !ok {
				continue
			}
			switch {
			case hasAnyKey(block, "image_url", "input_image", "imageUrl"):
				// 图片内容无法按字符估算，贡献 0
			case block["type"] == "thinking" || block["type"] == "reasoning":
				tokens += 8 + estimateText(stringField(block, "thinking"))
			default:
				tokens += estimateText(stringField(block, "text"))
			}
		}
	}
	return tokens
}

// estimateText 按 4 字符约等于 1 Token 估算
// （1:1 对齐 Kotlin `(text.length + 3L) / 4L`）。
func estimateText(text string) int64 {
	if text == "" {
		return 0
	}
	return (int64(len(text)) + 3) / 4
}

// estimateJSONValue 按 CMP 口径递归估算 JSON 值的 Token 量。
//
// CMP: 每个字符串按 content.length + 2 计，对象与数组各加 2。
func estimateJSONValue(v any) int64 {
	switch val := v.(type) {
	case string:
		return int64(len(val)) + 2
	case map[string]any:
		total := int64(2)
		for k, item := range val {
			total += int64(len(k)) + 2 + estimateJSONValue(item)
		}
		return total
	case []any:
		total := int64(2)
		for _, item := range val {
			total += estimateJSONValue(item)
		}
		return total
	}
	return 0
}

// stringField 读取对象的字符串字段，缺失时返回空串。
func stringField(obj map[string]any, key string) string {
	if s, ok := stringOf(obj[key]); ok {
		return s
	}
	return ""
}

// hasAnyKey 判定对象是否包含任一给定键。
func hasAnyKey(obj map[string]any, keys ...string) bool {
	for _, k := range keys {
		if _, ok := obj[k]; ok {
			return true
		}
	}
	return false
}

// maxOfInt64 取两个 int64 的较大值（Go 1.21+ 已有内建 max，这里为可读性保留薄封装）。
func maxOfInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
