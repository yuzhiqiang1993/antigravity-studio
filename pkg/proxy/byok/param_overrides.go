package byok

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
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

	root := jsonwire.ParseObject(upstreamBody)
	if root == nil {
		return upstreamBody
	}
	for key, value := range exec.ExtraBody {
		if model.IsControlledExtraBodyKey(key) || (root[key] != nil && isHeavyConversationField(key)) {
			continue
		}
		root[key] = mergeExtraField(root[key], value)
	}
	if exec.Variant.Fast {
		// 直通请求可能还保留客户端的扩展参数包装，避免重复声明付费档。
		for _, key := range []string{"extra_body", "extraBody"} {
			extra := root.Object(key)
			if _, ok := extra["service_tier"]; ok {
				delete(extra, "service_tier")
				if len(extra) == 0 {
					delete(root, key)
				} else {
					root[key], _ = json.Marshal(extra)
				}
			}
		}
	}

	var err error
	switch exec.Provider.Protocol {
	case model.ProtocolAnthropicMessages:
		err = applyAnthropicParams(root, exec, diag)
	case model.ProtocolGeminiGenerateContent:
		err = applyGeminiParams(root, exec, diag)
	default:
		err = applyOpenAIParams(root, exec)
	}
	if err != nil {
		return upstreamBody
	}
	marshaled, err := json.Marshal(root)
	if err != nil {
		return upstreamBody
	}
	return marshaled
}

// 自定义对象只覆盖同名叶子，未触及的字段和大整数保持原始 JSON。
func mergeExtraField(base, patch json.RawMessage) json.RawMessage {
	if len(base) == 0 || len(patch) == 0 || base[0] != '{' || patch[0] != '{' {
		return patch
	}
	fields := jsonwire.ViewObject(base)
	for key, value := range jsonwire.ViewObject(patch) {
		fields[key] = mergeExtraField(fields[key], value)
	}
	merged, _ := json.Marshal(fields)
	return merged
}

func applySampling(fields jsonwire.Object, exec *codec.ResolvedExecution, topPKey string) error {
	var err error
	if exec.Temperature != nil {
		fields["temperature"], err = json.Marshal(*exec.Temperature)
		if err != nil {
			return err
		}
	}
	if exec.TopP != nil {
		fields[topPKey], err = json.Marshal(*exec.TopP)
	}
	return err
}

type anthropicThinking struct {
	Budget *int   `json:"budget_tokens,omitempty"`
	Type   string `json:"type"`
}

func applyAnthropicParams(root jsonwire.Object, exec *codec.ResolvedExecution, diag *model.DiagnosticCollector) error {
	budget, hasBudget := anthropicEffectiveBudget(exec, diag)
	mapping := exec.ReasoningMapping
	hasThinking := hasBudget || mapping != nil && !strings.EqualFold(mapping.Kind, "disabled")
	if !hasThinking {
		if err := applySampling(root, exec, "top_p"); err != nil {
			return err
		}
	} else if exec.Temperature != nil || exec.TopP != nil {
		diag.RecordWarning(model.DiagnosticAnthropicSamplingStripped,
			"Anthropic 开启 thinking 时清洗了 temperature/top_p 采样参数", model.ProtocolAnthropicMessages)
	}
	effective := 0
	if hasBudget {
		effective = *budget
	}
	root["max_tokens"] = jsonwire.Scalar(model.AnthropicMaxTokens(exec.MaxTokens, effective))
	if mapping == nil {
		return nil
	}
	thinking := anthropicThinking{Type: "adaptive"}
	switch strings.ToLower(strings.TrimSpace(mapping.Kind)) {
	case "disabled":
		thinking.Type = "disabled"
	case "budget_tokens":
		if hasBudget {
			thinking = anthropicThinking{Type: "enabled", Budget: budget}
		}
	case "adaptive":
	case "effort":
		effort, ok := mapping.MappingValueAsString()
		if !ok {
			return nil
		}
		root["output_config"], _ = json.Marshal(map[string]string{"effort": effort})
	default:
		return nil
	}
	root["thinking"], _ = json.Marshal(thinking)
	return nil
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
	if *raw < model.AnthropicMinThinkingBudget {
		clamped := model.AnthropicMinThinkingBudget
		diag.RecordWarning(model.DiagnosticClaudeBudgetClamped,
			fmt.Sprintf("Claude 思考预算低于 %d 被钳位至 %d (原值 %d)", clamped, clamped, *raw),
			model.ProtocolAnthropicMessages)
		return &clamped, true
	}
	return raw, true
}

type geminiThinking struct {
	Include *bool   `json:"includeThoughts,omitempty"`
	Budget  *int    `json:"thinkingBudget,omitempty"`
	Level   *string `json:"thinkingLevel,omitempty"`
}

func applyGeminiParams(root jsonwire.Object, exec *codec.ResolvedExecution, diag *model.DiagnosticCollector) error {
	gen := root.Object("generationConfig")
	if gen == nil {
		gen = make(jsonwire.Object)
	}
	if err := applySampling(gen, exec, "topP"); err != nil {
		return err
	}
	if exec.MaxTokens != nil {
		gen["maxOutputTokens"] = jsonwire.Scalar(*exec.MaxTokens)
	}
	if exec.TopK != nil {
		gen["topK"] = jsonwire.Scalar(*exec.TopK)
	}
	if thinking := buildGeminiThinkingConfig(exec, exec.TargetUpstreamModelID, diag); thinking != nil {
		gen["thinkingConfig"], _ = json.Marshal(thinking)
	}
	raw, err := json.Marshal(gen)
	root["generationConfig"] = raw
	return err
}

// buildGeminiThinkingConfig 按目标模型思考样式生成 thinkingConfig。
//
// 样式分流是关键：Gemini 3 系列只认 thinkingLevel，
// Gemini 2.5 Flash 只认 thinkingBudget（且需钳位），
// 其它模型原样写 thinkingBudget 不做钳位。
func buildGeminiThinkingConfig(exec *codec.ResolvedExecution, targetModel string, diag *model.DiagnosticCollector) *geminiThinking {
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
func geminiDisabledThinking(style model.ThinkingStyle, exec *codec.ResolvedExecution) *geminiThinking {
	cfg := &geminiThinking{Include: exec.IncludeThoughts}
	switch style {
	case model.ThinkingStyleLevel:
		cfg.Level = new("OFF")
	case model.ThinkingStyleBudget, model.ThinkingStyleNone:
		cfg.Budget = new(0)
	}
	return cfg
}

// geminiThinkingByBudget 预算型写入。
func geminiThinkingByBudget(style model.ThinkingStyle, budget int, exec *codec.ResolvedExecution, diag *model.DiagnosticCollector) *geminiThinking {
	cfg := &geminiThinking{Include: exec.IncludeThoughts}
	switch style {
	case model.ThinkingStyleLevel:
		// LEVEL 样式下把预算梯度反算成档位
		cfg.Level = new(model.BudgetToThinkingLevel(budget))
		if cfg.Include == nil {
			cfg.Include = new(true)
		}
	case model.ThinkingStyleBudget:
		// BUDGET 样式下钳位，越界时记录 GEMINI_BUDGET_CLAMPED 诊断
		clamped := model.ClampGeminiThinkingBudget(budget)
		if clamped != budget {
			diag.RecordWarning(model.DiagnosticGeminiBudgetClamped,
				fmt.Sprintf("Gemini 模型 %s 思考预算由 %d 钳位至 %d",
					exec.TargetUpstreamModelID, budget, clamped),
				model.ProtocolGeminiGenerateContent)
		}
		cfg.Budget = new(clamped)
	default: // ThinkingStyleNone
		cfg.Budget = new(budget)
	}
	return cfg
}

// geminiThinkingByLevelString 档位字符串写入。
func geminiThinkingByLevelString(style model.ThinkingStyle, rawLevel string, exec *codec.ResolvedExecution) *geminiThinking {
	cfg := &geminiThinking{Include: exec.IncludeThoughts}
	switch style {
	case model.ThinkingStyleLevel:
		cfg.Level = new(model.NormalizeThinkingLevelString(rawLevel))
		if cfg.Include == nil {
			cfg.Include = new(true)
		}
	case model.ThinkingStyleBudget:
		cfg.Budget = new(model.LevelStringToBudget(rawLevel))
	default: // ThinkingStyleNone
		cfg.Level = new(rawLevel)
	}
	return cfg
}

// geminiThinkingByLevel 推理档位写入。
func geminiThinkingByLevel(style model.ThinkingStyle, level model.ReasoningLevel, exec *codec.ResolvedExecution) *geminiThinking {
	cfg := &geminiThinking{Include: exec.IncludeThoughts}
	switch style {
	case model.ThinkingStyleLevel:
		normalized := model.NormalizeThinkingLevel(level)
		cfg.Level = new(normalized)
		if cfg.Include == nil {
			cfg.Include = new(normalized != "OFF")
		}
	case model.ThinkingStyleBudget:
		cfg.Budget = new(model.ReasoningLevelToBudget(level))
	default: // ThinkingStyleNone
		cfg.Level = new(string(level))
	}
	return cfg
}

// geminiThinkingByIncludeThoughts 仅声明思考回传。
func geminiThinkingByIncludeThoughts(style model.ThinkingStyle, include bool) *geminiThinking {
	cfg := &geminiThinking{Include: &include}
	switch style {
	case model.ThinkingStyleLevel:
		if include {
			cfg.Level = new("HIGH")
		} else {
			cfg.Level = new("OFF")
		}
	}
	return cfg
}

// Chat 和 Responses 共用采样参数，最大输出与推理强度字段由协议决定。
func applyOpenAIParams(root jsonwire.Object, exec *codec.ResolvedExecution) error {
	if err := applySampling(root, exec, "top_p"); err != nil {
		return err
	}
	responses := exec.Provider.Protocol == model.ProtocolOpenAIResponses
	if exec.MaxTokens != nil {
		key := "max_tokens"
		if responses {
			key = "max_output_tokens"
		}
		root[key] = jsonwire.Scalar(*exec.MaxTokens)
	}
	if exec.Variant.Fast {
		root["service_tier"] = jsonwire.Scalar(model.OpenAIFastTier)
	}
	if mapping := exec.ReasoningMapping; mapping != nil {
		switch strings.ToLower(strings.TrimSpace(mapping.Kind)) {
		case "effort":
			if effort, ok := mapping.MappingValueAsString(); ok {
				if responses {
					root["reasoning"], _ = json.Marshal(map[string]string{"effort": effort})
				} else {
					root["reasoning_effort"] = jsonwire.Scalar(effort)
				}
			}
		case "disabled":
			if !responses {
				root["reasoning_effort"] = jsonwire.Scalar("none")
			}
		}
	}
	return nil
}

// isHeavyConversationField 判定请求顶层是否为大体积历史或工具定义字段。
func isHeavyConversationField(key string) bool {
	switch key {
	case "messages", "contents", "input", "tools", "system", "systemInstruction", "system_instruction":
		return true
	default:
		return false
	}
}
