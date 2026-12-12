package byok

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
)

// ApplyParamOverrides 把生效执行参数写回上游请求体
// 各协议的参数写回规则：
//   - Anthropic：thinking 开启时丢弃 temperature/top_p，预算下限 1024，
//     budget == -1 降级为 adaptive，disabled 显式写 type=disabled；
//   - Gemini：generationConfig.thinkingConfig 需先按目标模型样式分流
//     （Gemini 3 用 thinkingLevel、2.5 Flash 用 thinkingBudget 并钳位）；
//   - OpenAI Chat Completions：temperature/max_tokens/top_p + reasoning_effort；
//   - OpenAI Responses：temperature/max_output_tokens/top_p + reasoning.effort。
func ApplyParamOverrides(upstreamBody []byte, exec *codec.ResolvedExecution, diag *model.DiagnosticCollector) []byte {
	if exec == nil {
		return upstreamBody
	}
	exec.Diagnostics = diag

	var rawRoot map[string]json.RawMessage
	if err := json.Unmarshal(upstreamBody, &rawRoot); err != nil || rawRoot == nil {
		return upstreamBody
	}

	preservedRaw := make(map[string]json.RawMessage, 4)
	root := make(map[string]any, len(rawRoot))
	for k, rawVal := range rawRoot {
		if IsHeavyConversationField(k) {
			preservedRaw[k] = rawVal
			continue
		}
		var v any
		if err := json.Unmarshal(rawVal, &v); err != nil {
			return upstreamBody
		}
		root[k] = v
	}

	mergeExtraBody(root, exec.ExtraBody)
	if exec.Variant.Fast {
		// 直通请求可能还保留客户端的扩展参数包装，避免重复声明付费档。
		for _, key := range []string{"extra_body", "extraBody"} {
			extra, _ := root[key].(map[string]any)
			if _, ok := extra["service_tier"]; ok {
				delete(extra, "service_tier")
				if len(extra) == 0 {
					delete(root, key)
				}
			}
		}
	}

	switch exec.Provider.Protocol {
	case model.ProtocolAnthropicMessages:
		applyAnthropicParams(root, exec, diag)
	case model.ProtocolGeminiGenerateContent:
		applyGeminiParams(root, exec, exec.TargetUpstreamModelID, diag)
	case model.ProtocolOpenAIResponses:
		applyOpenAIResponsesParams(root, exec)
		exec.ApplyOpenAIServiceTier(root)
	default: // model.ProtocolOpenAIChatCompletions
		applyOpenAIChatParams(root, exec)
		exec.ApplyOpenAIServiceTier(root)
	}

	out := make(map[string]any, len(root)+len(preservedRaw))
	for k, v := range root {
		out[k] = v
	}
	for k, rawVal := range preservedRaw {
		out[k] = rawVal
	}
	marshaled, err := json.Marshal(out)
	if err != nil {
		return upstreamBody
	}
	return marshaled
}

// mergeExtraBody 合并自定义扩展字段。
//
// 受协议保护的键已在 sanitizeExtraBody 阶段剔除，这里只做深合并，
// 避免 extra_body 的对象值整块覆盖适配器产出的嵌套结构。
func mergeExtraBody(root map[string]any, extra map[string]any) {
	for k, v := range extra {
		if model.IsControlledExtraBodyKey(k) {
			continue
		}
		if child, ok := v.(map[string]any); ok {
			if existing, ok2 := root[k].(map[string]any); ok2 {
				root[k] = mergeJSONObject(existing, child)
				continue
			}
		}
		root[k] = v
	}
}

// mergeJSONObject 递归合并两个 JSON 对象。
func mergeJSONObject(parent, child map[string]any) map[string]any {
	merged := make(map[string]any, len(parent)+len(child))
	for k, v := range parent {
		merged[k] = v
	}
	for k, v := range child {
		if childObj, ok := v.(map[string]any); ok {
			if parentObj, ok2 := merged[k].(map[string]any); ok2 {
				merged[k] = mergeJSONObject(parentObj, childObj)
				continue
			}
		}
		merged[k] = v
	}
	return merged
}

// applyAnthropicParams Anthropic 协议参数写回。
func applyAnthropicParams(root map[string]any, exec *codec.ResolvedExecution, diag *model.DiagnosticCollector) {
	// budget 下限 1024；-1 视为自适应
	budget, hasBudget := anthropicEffectiveBudget(exec, diag)
	hasThinking := hasBudget || exec.ReasoningMapping != nil &&
		!strings.EqualFold(exec.ReasoningMapping.Kind, "disabled")

	// hasThinking 时丢弃 temperature/top_p（Anthropic 会报错），并记录诊断
	if !hasThinking {
		if exec.Temperature != nil {
			root["temperature"] = *exec.Temperature
		}
		if exec.TopP != nil {
			root["top_p"] = *exec.TopP
		}
	} else if exec.Temperature != nil || exec.TopP != nil {
		diag.RecordWarning(model.DiagnosticAnthropicSamplingStripped,
			"Anthropic 开启 thinking 时清洗了 temperature/top_p 采样参数",
			model.ProtocolAnthropicMessages)
	}

	// max_tokens 由预算推导，必须大于 budget
	root["max_tokens"] = anthropicMaxTokens(exec, budget)

	if exec.ReasoningMapping != nil {
		switch strings.ToLower(strings.TrimSpace(exec.ReasoningMapping.Kind)) {
		case "disabled":
			root["thinking"] = map[string]any{"type": "disabled"}
		case "budget_tokens":
			// budget == -1 时降级为 adaptive
			if !hasBudget || *budget == -1 {
				root["thinking"] = map[string]any{"type": "adaptive"}
			} else {
				root["thinking"] = map[string]any{
					"type":          "enabled",
					"budget_tokens": *budget,
				}
			}
		case "adaptive":
			root["thinking"] = map[string]any{"type": "adaptive"}
		case "effort":
			if effort, ok := exec.ReasoningMapping.MappingValueAsString(); ok {
				root["thinking"] = map[string]any{"type": "adaptive"}
				root["output_config"] = map[string]any{"effort": effort}
			}
		}
	}
}

// anthropicEffectiveBudget 取出钳位后的思考预算。
//
// 无预算或预算为 -1 时返回 false，交由调用方走自适应分支。
func anthropicEffectiveBudget(exec *codec.ResolvedExecution, diag *model.DiagnosticCollector) (*int, bool) {
	raw := exec.EffectiveBudget
	if raw == nil && exec.ReasoningMapping != nil {
		if v, ok := exec.ReasoningMapping.MappingValueAsInt(); ok {
			raw = &v
		}
	}
	if raw == nil || *raw == -1 {
		return nil, false
	}
	if *raw < 1024 {
		clamped := 1024
		diag.RecordWarning(model.DiagnosticClaudeBudgetClamped,
			fmt.Sprintf("Claude 思考预算低于 1024 被钳位至 1024 (原值 %d)", *raw),
			model.ProtocolAnthropicMessages)
		return &clamped, true
	}
	return raw, true
}

// anthropicMaxTokens 推导 Anthropic max_tokens。
func anthropicMaxTokens(exec *codec.ResolvedExecution, budget *int) int {
	requested := 4096
	if exec.MaxTokens != nil {
		requested = *exec.MaxTokens
	}
	if budget != nil && *budget > 0 && requested <= *budget {
		return *budget + 4096
	}
	if budget != nil && *budget > 0 {
		if requested < *budget+1 {
			return *budget + 1
		}
	}
	return requested
}

// applyGeminiParams Gemini 协议参数写回。
func applyGeminiParams(root map[string]any, exec *codec.ResolvedExecution, targetModel string, diag *model.DiagnosticCollector) {
	gen, _ := root["generationConfig"].(map[string]any)
	if gen == nil {
		gen = make(map[string]any)
		root["generationConfig"] = gen
	}

	if exec.Temperature != nil {
		gen["temperature"] = *exec.Temperature
	}
	if exec.MaxTokens != nil {
		gen["maxOutputTokens"] = *exec.MaxTokens
	}
	if exec.TopP != nil {
		gen["topP"] = *exec.TopP
	}
	if exec.TopK != nil {
		gen["topK"] = *exec.TopK
	}

	thinking := buildGeminiThinkingConfig(exec, targetModel, diag)
	if thinking != nil {
		gen["thinkingConfig"] = thinking
	}
}

// buildGeminiThinkingConfig 按目标模型思考样式生成 thinkingConfig。
//
// 样式分流是关键：Gemini 3 系列只认 thinkingLevel，
// Gemini 2.5 Flash 只认 thinkingBudget（且需钳位），
// 其它模型原样写 thinkingBudget 不做钳位。
func buildGeminiThinkingConfig(exec *codec.ResolvedExecution, targetModel string, diag *model.DiagnosticCollector) map[string]any {
	style := model.ResolveThinkingStyle(targetModel)

	if exec.ReasoningMapping != nil {
		switch strings.ToLower(strings.TrimSpace(exec.ReasoningMapping.Kind)) {
		case "disabled":
			return geminiDisabledThinking(style, exec)
		case "budget_tokens":
			raw, ok := exec.ReasoningMapping.MappingValueAsInt()
			if !ok {
				raw = 0
				if exec.EffectiveBudget != nil {
					raw = *exec.EffectiveBudget
				}
			}
			return geminiThinkingByBudget(style, raw, exec, diag)
		case "native_level":
			rawLevel := "medium"
			if v, ok := exec.ReasoningMapping.MappingValueAsString(); ok {
				rawLevel = v
			}
			return geminiThinkingByLevelString(style, rawLevel, exec)
		}
	}

	// 无映射时回落请求显式预算 / 档位
	if exec.EffectiveBudget != nil {
		return geminiThinkingByBudget(style, *exec.EffectiveBudget, exec, diag)
	}
	if exec.FinalReasoningLevel != nil {
		return geminiThinkingByLevel(style, *exec.FinalReasoningLevel, exec)
	}
	if exec.IncludeThoughts != nil {
		return geminiThinkingByIncludeThoughts(style, *exec.IncludeThoughts)
	}
	return nil
}

// geminiDisabledThinking 关闭思考。
func geminiDisabledThinking(style model.ThinkingStyle, exec *codec.ResolvedExecution) map[string]any {
	cfg := map[string]any{}
	switch style {
	case model.ThinkingStyleLevel:
		cfg["thinkingLevel"] = "OFF"
	case model.ThinkingStyleBudget, model.ThinkingStyleNone:
		cfg["thinkingBudget"] = 0
	}
	setIncludeThoughts(cfg, exec.IncludeThoughts)
	return cfg
}

// geminiThinkingByBudget 预算型写入。
func geminiThinkingByBudget(style model.ThinkingStyle, budget int, exec *codec.ResolvedExecution, diag *model.DiagnosticCollector) map[string]any {
	cfg := map[string]any{}
	switch style {
	case model.ThinkingStyleLevel:
		// LEVEL 样式下把预算梯度反算成档位
		cfg["thinkingLevel"] = model.BudgetToThinkingLevel(budget)
		setIncludeThoughtsDefault(cfg, exec.IncludeThoughts, true)
	case model.ThinkingStyleBudget:
		// BUDGET 样式下钳位，越界时记录 GEMINI_BUDGET_CLAMPED 诊断
		clamped := model.ClampGeminiThinkingBudget(budget)
		if clamped != budget {
			diag.RecordWarning(model.DiagnosticGeminiBudgetClamped,
				fmt.Sprintf("Gemini 模型 %s 思考预算由 %d 钳位至 %d",
					exec.TargetUpstreamModelID, budget, clamped),
				model.ProtocolGeminiGenerateContent)
		}
		cfg["thinkingBudget"] = clamped
		setIncludeThoughts(cfg, exec.IncludeThoughts)
	default: // ThinkingStyleNone
		cfg["thinkingBudget"] = budget
		setIncludeThoughts(cfg, exec.IncludeThoughts)
	}
	return cfg
}

// geminiThinkingByLevelString 档位字符串写入。
func geminiThinkingByLevelString(style model.ThinkingStyle, rawLevel string, exec *codec.ResolvedExecution) map[string]any {
	cfg := map[string]any{}
	switch style {
	case model.ThinkingStyleLevel:
		cfg["thinkingLevel"] = model.NormalizeThinkingLevelString(rawLevel)
		setIncludeThoughtsDefault(cfg, exec.IncludeThoughts, true)
	case model.ThinkingStyleBudget:
		cfg["thinkingBudget"] = model.LevelStringToBudget(rawLevel)
		setIncludeThoughts(cfg, exec.IncludeThoughts)
	default: // ThinkingStyleNone
		cfg["thinkingLevel"] = rawLevel
		setIncludeThoughts(cfg, exec.IncludeThoughts)
	}
	return cfg
}

// geminiThinkingByLevel 推理档位写入。
func geminiThinkingByLevel(style model.ThinkingStyle, level model.ReasoningLevel, exec *codec.ResolvedExecution) map[string]any {
	cfg := map[string]any{}
	switch style {
	case model.ThinkingStyleLevel:
		normalized := model.NormalizeThinkingLevel(level)
		cfg["thinkingLevel"] = normalized
		setIncludeThoughtsDefault(cfg, exec.IncludeThoughts, normalized != "OFF")
	case model.ThinkingStyleBudget:
		cfg["thinkingBudget"] = model.ReasoningLevelToBudget(level)
		setIncludeThoughts(cfg, exec.IncludeThoughts)
	default: // ThinkingStyleNone
		cfg["thinkingLevel"] = string(level)
		setIncludeThoughts(cfg, exec.IncludeThoughts)
	}
	return cfg
}

// geminiThinkingByIncludeThoughts 仅声明思考回传。
func geminiThinkingByIncludeThoughts(style model.ThinkingStyle, include bool) map[string]any {
	cfg := map[string]any{}
	switch style {
	case model.ThinkingStyleLevel:
		if include {
			cfg["thinkingLevel"] = "HIGH"
		} else {
			cfg["thinkingLevel"] = "OFF"
		}
	}
	cfg["includeThoughts"] = include
	return cfg
}

// setIncludeThoughts 按需写 includeThoughts。
func setIncludeThoughts(cfg map[string]any, include *bool) {
	if include != nil {
		cfg["includeThoughts"] = *include
	}
}

// setIncludeThoughtsDefault 写入 includeThoughts，缺省时使用 fallback 兜底值
// （LEVEL 样式分支传 true，directLevel 分支传 level != "OFF"）。
func setIncludeThoughtsDefault(cfg map[string]any, include *bool, fallback bool) {
	if include != nil {
		cfg["includeThoughts"] = *include
		return
	}
	cfg["includeThoughts"] = fallback
}

// applyOpenAIChatParams OpenAI Chat Completions 协议参数写回。
func applyOpenAIChatParams(root map[string]any, exec *codec.ResolvedExecution) {
	if exec.Temperature != nil {
		root["temperature"] = *exec.Temperature
	}
	if exec.MaxTokens != nil {
		root["max_tokens"] = *exec.MaxTokens
	}
	if exec.TopP != nil {
		root["top_p"] = *exec.TopP
	}
	if exec.ReasoningMapping != nil {
		switch strings.ToLower(strings.TrimSpace(exec.ReasoningMapping.Kind)) {
		case "effort":
			if effort, ok := exec.ReasoningMapping.MappingValueAsString(); ok {
				root["reasoning_effort"] = effort
			}
		case "disabled":
			root["reasoning_effort"] = "none"
		}
	}
}

// applyOpenAIResponsesParams OpenAI Responses 协议参数写回。
//
// 该协议的推理档位嵌在 reasoning.effort 里，且 max_tokens 字段名为 max_output_tokens。
func applyOpenAIResponsesParams(root map[string]any, exec *codec.ResolvedExecution) {
	if exec.Temperature != nil {
		root["temperature"] = *exec.Temperature
	}
	if exec.MaxTokens != nil {
		root["max_output_tokens"] = *exec.MaxTokens
	}
	if exec.TopP != nil {
		root["top_p"] = *exec.TopP
	}
	if exec.ReasoningMapping != nil {
		kind := strings.ToLower(strings.TrimSpace(exec.ReasoningMapping.Kind))
		if kind == "effort" {
			if effort, ok := exec.ReasoningMapping.MappingValueAsString(); ok {
				root["reasoning"] = map[string]any{"effort": effort}
			}
		}
		// disabled 与其它 kind 均不写 reasoning 字段
	}
}

// IsHeavyConversationField 判定请求顶层是否为大体积历史或工具定义字段。
func IsHeavyConversationField(key string) bool {
	switch key {
	case "messages", "contents", "input", "tools", "system", "systemInstruction", "system_instruction":
		return true
	default:
		return false
	}
}
