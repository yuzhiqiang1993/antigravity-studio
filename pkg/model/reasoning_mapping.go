package model

import (
	"fmt"
	"strings"
)

// 推理档位 → 协议映射解析：
//   - 把抽象的推理档位（low/medium/high...）翻译为具体协议参数
//     （OpenAI effort / Gemini native_level / Anthropic budget_tokens）；
//   - 校验映射对目标协议是否受支持，不受支持时明确报错而非静默降级；
//   - 显式指定的 budget 优先于档位隐含的默认预算。
//
// 本模块填补 Go 侧"有 ReasoningProfile 字段却从不参与路由"的空洞。

const (
	AnthropicMinThinkingBudget = 1024
	AnthropicDefaultMaxTokens  = 4096
)

// AnthropicMaxTokens 在显式预算挤满输出上限时为正文预留默认的输出空间。
func AnthropicMaxTokens(requested *int, budget int) int {
	limit := AnthropicDefaultMaxTokens
	if requested != nil {
		limit = *requested
	}
	if budget > 0 && limit <= budget {
		return budget + AnthropicDefaultMaxTokens
	}
	return limit
}

// ReasoningMapping 单条推理映射。
type ReasoningMapping struct {
	Kind  string `json:"kind"`
	Value any    `json:"value,omitempty"`
}

// MappingValueAsString 取字符串型映射值。
func (m ReasoningMapping) MappingValueAsString() (string, bool) {
	switch v := m.Value.(type) {
	case string:
		if strings.TrimSpace(v) == "" {
			return "", false
		}
		return v, true
	}
	return "", false
}

// MappingValueAsInt 取整型映射值。
func (m ReasoningMapping) MappingValueAsInt() (int, bool) {
	switch v := m.Value.(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	case float64:
		return int(v), true
	case string:
		var n int
		if _, err := fmt.Sscanf(strings.TrimSpace(v), "%d", &n); err == nil {
			return n, true
		}
	}
	return 0, false
}

// ProtocolValue 返回档位在协议中的字面值。
func protocolValue(level ReasoningLevel) string {
	if level == ReasoningLevelXHigh {
		return "xhigh"
	}
	return string(level)
}

// anthropicBudget 返回档位对应的 Anthropic 思考预算。
func anthropicBudget(level ReasoningLevel) int {
	switch level {
	case ReasoningLevelLow:
		return AnthropicMinThinkingBudget
	case ReasoningLevelMedium:
		return 4096
	case ReasoningLevelHigh:
		return 8192
	case ReasoningLevelXHigh:
		return 16384
	case ReasoningLevelMax:
		return 32768
	default:
		return AnthropicMinThinkingBudget
	}
}

// DefaultReasoningMapping 返回协议默认映射。
func DefaultReasoningMapping(protocol ProviderProtocol, level ReasoningLevel) *ReasoningMapping {
	switch protocol {
	case ProtocolGeminiGenerateContent:
		switch level {
		case ReasoningLevelOff:
			return &ReasoningMapping{Kind: "disabled"}
		case ReasoningLevelAuto:
			return nil
		default:
			return &ReasoningMapping{Kind: "native_level", Value: protocolValue(level)}
		}
	case ProtocolAnthropicMessages:
		switch level {
		case ReasoningLevelOff:
			return &ReasoningMapping{Kind: "disabled"}
		case ReasoningLevelAuto:
			return nil
		case ReasoningLevelAdaptive:
			return &ReasoningMapping{Kind: "adaptive"}
		default:
			return &ReasoningMapping{Kind: "budget_tokens", Value: anthropicBudget(level)}
		}
	default: // openai_chat_completions / openai_responses
		switch level {
		case ReasoningLevelOff:
			return &ReasoningMapping{Kind: "disabled"}
		case ReasoningLevelAuto:
			return nil
		default:
			return &ReasoningMapping{Kind: "effort", Value: protocolValue(level)}
		}
	}
}

// IsReasoningMappingSupported 校验映射是否被协议支持。
func IsReasoningMappingSupported(protocol ProviderProtocol, mapping ReasoningMapping, outputTokenLimit *int64) bool {
	kind := strings.ToLower(strings.TrimSpace(mapping.Kind))
	switch protocol {
	case ProtocolOpenAIChatCompletions, ProtocolOpenAIResponses:
		switch kind {
		case "disabled":
			return true
		case "effort":
			_, ok := mapping.MappingValueAsString()
			return ok
		}
		return false

	case ProtocolGeminiGenerateContent:
		switch kind {
		case "disabled":
			return true
		case "native_level":
			_, ok := mapping.MappingValueAsString()
			return ok
		case "budget_tokens":
			budget, ok := mapping.MappingValueAsInt()
			if !ok {
				return true
			}
			return budget >= -1
		}
		return false

	case ProtocolAnthropicMessages:
		switch kind {
		case "adaptive", "disabled":
			return true
		case "effort":
			_, ok := mapping.MappingValueAsString()
			return ok
		case "budget_tokens":
			budget, ok := mapping.MappingValueAsInt()
			if !ok {
				return false
			}
			if !(budget >= AnthropicMinThinkingBudget || budget == -1) {
				return false
			}
			// 预算必须严格小于输出上限
			if outputTokenLimit != nil && int64(budget) >= *outputTokenLimit {
				return false
			}
			return true
		}
		return false
	}
	return false
}

// ParseReasoningMappings 解析能力表里的档位映射。
//
// levels 的每个 value 形如 {"kind":"effort","value":"high"}，
// 无法识别或结构不符时显式报错，避免把脏配置静默吞掉。
func ParseReasoningMappings(levels map[string]any) (map[ReasoningLevel]ReasoningMapping, error) {
	out := make(map[ReasoningLevel]ReasoningMapping, len(levels))
	for rawLevel, rawMapping := range levels {
		level, ok := ParseReasoningLevelKey(rawLevel)
		if !ok {
			return nil, fmt.Errorf("未知 reasoning level：%s", rawLevel)
		}
		obj, ok := rawMapping.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("reasoning level %s 必须是对象", rawLevel)
		}
		for key := range obj {
			if key != "kind" && key != "value" {
				return nil, fmt.Errorf("reasoning level %s 包含未知字段 %s", rawLevel, key)
			}
		}
		kindRaw, ok := obj["kind"]
		if !ok {
			return nil, fmt.Errorf("reasoning level %s 缺少 kind", rawLevel)
		}
		kind, ok := kindRaw.(string)
		if !ok || strings.TrimSpace(kind) == "" {
			return nil, fmt.Errorf("reasoning level %s 的 kind 必须是非空字符串", rawLevel)
		}
		out[level] = ReasoningMapping{Kind: kind, Value: obj["value"]}
	}
	return out, nil
}

// ResolveReasoningMapping 按协议与档位解析最终映射。
func ResolveReasoningMapping(
	protocol ProviderProtocol,
	level ReasoningLevel,
	configured map[ReasoningLevel]ReasoningMapping,
	outputTokenLimit *int64,
) *ReasoningMapping {
	if cm, ok := configured[level]; ok && IsReasoningMappingSupported(protocol, cm, outputTokenLimit) {
		return &cm
	}
	if suggested := DefaultReasoningMapping(protocol, level); suggested != nil {
		if IsReasoningMappingSupported(protocol, *suggested, outputTokenLimit) {
			return suggested
		}
	}
	return nil
}

// controlledExtraBodyKeys 不得由 extra_body 覆盖的协议控制字段。
var controlledExtraBodyKeys = map[string]bool{
	"model": true, "messages": true, "contents": true, "input": true, "instructions": true,
	"stream": true, "temperature": true, "max_tokens": true, "max_output_tokens": true,
	"top_p": true, "top_k": true, "reasoning": true, "reasoning_effort": true,
	"reasoning_budget_tokens": true, "thinking": true, "thinkingconfig": true,
	"thinking_config": true, "thinking_level": true, "thinkinglevel": true,
	"thinkingbudget": true, "thinking_budget": true, "includethoughts": true,
	"include_thoughts": true, "generationconfig": true, "generation_config": true,
	"output_config": true, "tools": true, "functions": true, "authorization": true,
	"api-key": true, "x-api-key": true,
}

// IsControlledExtraBodyKey 判定 extra_body 键是否受协议保护（不得被客户端覆盖）。
func IsControlledExtraBodyKey(key string) bool {
	return controlledExtraBodyKeys[strings.ToLower(strings.TrimSpace(key))]
}

// ParseReasoningLevelKey 解析能力表 key 为档位。
func ParseReasoningLevelKey(raw string) (ReasoningLevel, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "off":
		return ReasoningLevelOff, true
	case "low":
		return ReasoningLevelLow, true
	case "medium":
		return ReasoningLevelMedium, true
	case "high":
		return ReasoningLevelHigh, true
	case "x_high", "xhigh":
		return ReasoningLevelXHigh, true
	case "max":
		return ReasoningLevelMax, true
	case "adaptive":
		return ReasoningLevelAdaptive, true
	case "auto":
		return ReasoningLevelAuto, true
	}
	return "", false
}
