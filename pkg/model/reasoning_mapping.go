package model

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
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
	Kind           string         `json:"kind"`
	Value          jsonwire.Value `json:"value,omitempty"`
	computedBudget bool
}

// BudgetMapping 用于在本地计算出的整数预算。既有适配器仅将配置中显式声明的
// 数字再写入原生 thinking 配置，本地预算仍通过 EffectiveBudget 参与钳位。
func BudgetMapping(budget int) ReasoningMapping {
	return ReasoningMapping{Kind: "budget_tokens", Value: jsonwire.Value(strconv.Itoa(budget)), computedBudget: true}
}

func (m ReasoningMapping) DeclaredBudget() (float64, bool) {
	if m.computedBudget {
		return 0, false
	}
	if n, ok := jsonwire.Number([]byte(m.Value)); ok {
		v, err := n.Float64()
		return v, err == nil
	}
	return 0, false
}

func (m ReasoningMapping) MappingValueAsString() (string, bool) {
	v, ok := m.Value.Text()
	if !ok || strings.TrimSpace(v) == "" {
		return "", false
	}
	return v, true
}

func (m ReasoningMapping) MappingValueAsInt() (int, bool) {
	if m.computedBudget {
		v, err := strconv.Atoi(string(m.Value))
		return v, err == nil
	}
	if n, ok := m.DeclaredBudget(); ok {
		return int(n), true
	}
	if text, ok := m.MappingValueAsString(); ok {
		var n int
		if _, err := fmt.Sscanf(strings.TrimSpace(text), "%d", &n); err == nil {
			return n, true
		}
	}
	return 0, false
}

// 配置中的 mapping 是开放字段。旧版不认识的非对象、额外字段仍可原样保存。
func (p *ReasoningProfile) ParsedMapping() (ReasoningMapping, bool) {
	if p == nil || p.Mapping == "" {
		return ReasoningMapping{}, false
	}
	m := mappingFromObject(jsonwire.ViewObject([]byte(p.Mapping)))
	return m, m.Kind != ""
}

func mappingFromObject(obj jsonwire.Object) ReasoningMapping {
	m := ReasoningMapping{Kind: obj.Text("kind")}
	if obj.Present("value") {
		m.Value = jsonwire.Value(obj["value"])
	}
	return m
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
			return &ReasoningMapping{Kind: "native_level", Value: jsonwire.Value(jsonwire.Scalar(protocolValue(level)))}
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
			return new(BudgetMapping(anthropicBudget(level)))
		}
	default: // openai_chat_completions / openai_responses
		switch level {
		case ReasoningLevelOff:
			return &ReasoningMapping{Kind: "disabled"}
		case ReasoningLevelAuto:
			return nil
		default:
			return &ReasoningMapping{Kind: "effort", Value: jsonwire.Value(jsonwire.Scalar(protocolValue(level)))}
		}
	}
}

// ParseCustomReasoningMapping 解析自定义思考值。OpenAI 始终按 effort 处理，
// 其他协议沿用桌面表单的预算下限，空值由调用方按清除或缺省处理。
func ParseCustomReasoningMapping(protocol ProviderProtocol, text string, out *int64) (ReasoningMapping, bool) {
	var m ReasoningMapping
	text = strings.TrimSpace(text)
	n, err := strconv.Atoi(text)
	switch {
	case protocol == ProtocolOpenAIChatCompletions || protocol == ProtocolOpenAIResponses:
		m = ReasoningMapping{Kind: "effort"}
	case err == nil:
		if n < AnthropicMinThinkingBudget {
			return m, false
		}
		m = BudgetMapping(n)
	case protocol == ProtocolAnthropicMessages && strings.EqualFold(text, "adaptive"):
		m.Kind = "adaptive"
	case protocol == ProtocolAnthropicMessages:
		m.Kind = "effort"
	default:
		m.Kind = "native_level"
	}
	if m.Kind == "effort" || m.Kind == "native_level" {
		m.Value = jsonwire.Value(jsonwire.Scalar(text))
	}
	return m, IsReasoningMappingSupported(protocol, m, out)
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

// SetLevelMappings 通过开放 JSON 字段的兼容编码写回思考映射，失败时保留原配置。
func (r *ReasoningCapability) SetLevelMappings(mappings map[ReasoningLevel]ReasoningMapping) error {
	data, err := json.Marshal(mappings)
	if err != nil {
		return err
	}
	var levels map[string]jsonwire.Value
	if err := json.Unmarshal(data, &levels); err != nil {
		return err
	}
	r.Levels = levels
	return nil
}

// ParseReasoningMappings 解析能力表里的档位映射。
//
// levels 的每个 value 形如 {"kind":"effort","value":"high"}，
// 无法识别或结构不符时显式报错，避免把脏配置静默吞掉。
func ParseReasoningMappings(levels map[string]jsonwire.Value) (map[ReasoningLevel]ReasoningMapping, error) {
	out := make(map[ReasoningLevel]ReasoningMapping, len(levels))
	for rawLevel, rawMapping := range levels {
		level, ok := ParseReasoningLevelKey(rawLevel)
		if !ok {
			return nil, fmt.Errorf("未知 reasoning level：%s", rawLevel)
		}
		obj := jsonwire.ViewObject([]byte(rawMapping))
		if obj == nil {
			return nil, fmt.Errorf("reasoning level %s 必须是对象", rawLevel)
		}
		for key := range obj {
			if key != "kind" && key != "value" {
				return nil, fmt.Errorf("reasoning level %s 包含未知字段 %s", rawLevel, key)
			}
		}
		_, ok = obj["kind"]
		if !ok {
			return nil, fmt.Errorf("reasoning level %s 缺少 kind", rawLevel)
		}
		mapping := mappingFromObject(obj)
		if strings.TrimSpace(mapping.Kind) == "" {
			return nil, fmt.Errorf("reasoning level %s 的 kind 必须是非空字符串", rawLevel)
		}
		out[level] = mapping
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
