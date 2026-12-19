package byok

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
)

// 参数别名的优先级高于容器优先级。嵌套的思考配置只定位一次。
type requestPayload struct {
	root, payload, generation, thinking, reasoning jsonwire.Object
}

// ExtractParameterOverrides 从客户端请求体提取参数覆盖。
func ExtractParameterOverrides(body []byte) codec.RequestParameterOverrides {
	return ExtractParameterOverridesFromRoot(jsonwire.ParseObject(body), RequestWantsImageOutput(body))
}

// ExtractParameterOverridesFromRoot 复用请求级 JSON 对象，不修改其内容。
func ExtractParameterOverridesFromRoot(root jsonwire.Object, wantsImageOutput bool) codec.RequestParameterOverrides {
	if root == nil {
		return codec.RequestParameterOverrides{}
	}
	p := newRequestPayload(root)
	return codec.RequestParameterOverrides{
		Temperature:      p.firstFloat("temperature"),
		MaxTokens:        p.firstInt("maxOutputTokens", "max_output_tokens", "max_tokens"),
		TopP:             p.firstFloat("topP", "top_p"),
		TopK:             p.firstInt("topK", "top_k"),
		ExtraBody:        firstObject([]jsonwire.Object{p.payload, p.root}, "extraBody", "extra_body"),
		ReasoningLevel:   p.readReasoningLevel(),
		ReasoningBudget:  p.readReasoningBudget(),
		IncludeThoughts:  p.readIncludeThoughts(),
		WantsImageOutput: wantsImageOutput,
	}
}

func newRequestPayload(root jsonwire.Object) requestPayload {
	payload := root.Object("request")
	if payload == nil {
		payload = root
	}
	p := requestPayload{root: root, payload: payload}
	p.generation = firstObject([]jsonwire.Object{payload, root}, "generationConfig", "generation_config")
	p.thinking = firstObject(p.containers(), "thinkingConfig", "thinking_config")
	p.reasoning = firstObject(p.containers(), "reasoning")
	return p
}

func (p requestPayload) containers() []jsonwire.Object {
	return []jsonwire.Object{p.generation, p.payload, p.root}
}

func firstObject(sources []jsonwire.Object, keys ...string) jsonwire.Object {
	for _, key := range keys {
		for _, src := range sources {
			if obj := src.Object(key); obj != nil {
				return obj
			}
		}
	}
	return nil
}

func (p requestPayload) firstFloat(keys ...string) *float64 {
	for _, key := range keys {
		for _, src := range p.containers() {
			if v, ok := src.Float(key); ok {
				return &v
			}
		}
	}
	return nil
}

func (p requestPayload) firstInt(keys ...string) *int {
	for _, key := range keys {
		for _, src := range p.containers() {
			if v, ok := intOf(src[key]); ok {
				return &v
			}
		}
	}
	return nil
}

// firstRawValue 保留显式 null。出现不可解析的直接档位时应继续检查嵌套配置。
func (p requestPayload) firstRawValue(keys ...string) json.RawMessage {
	for _, key := range keys {
		for _, src := range p.containers() {
			if v, ok := src[key]; ok {
				return v
			}
		}
	}
	return nil
}

// readReasoningBudget 读取推理预算。
//
// 先在 generationConfig / payload / root 中直接取预算字段，
// 再回落到 thinkingConfig.thinkingBudget 嵌套结构。
func (p requestPayload) readReasoningBudget() *int {
	if direct := p.firstInt(
		"reasoningBudgetTokens", "reasoning_budget_tokens",
		"thinkingBudget", "thinking_budget",
		"budgetTokens", "budget_tokens",
	); direct != nil {
		return direct
	}

	thinking := p.thinking
	if thinking == nil {
		return nil
	}
	for _, key := range []string{"thinkingBudget", "thinking_budget", "budgetTokens", "budget_tokens"} {
		if v, ok := intOf(thinking[key]); ok {
			return &v
		}
	}
	return nil
}

// readReasoningLevel 读取推理档位。
//
// 取值顺序：generationConfig / payload / root 的档位字段，
// 再回落到 thinkingConfig.thinkingLevel 与 reasoning.effort。
func (p requestPayload) readReasoningLevel() *model.ReasoningLevel {
	value := p.firstRawValue(
		"reasoningLevel", "reasoning_level",
		"thinkingLevel", "thinking_level",
		"reasoning_effort", "defaultReasoningLevel", "default_reasoning_level",
	)

	if level := parseReasoningLevelValue(value); level != nil {
		return level
	}
	for _, key := range []string{"thinkingLevel", "thinking_level"} {
		if level := parseReasoningLevelValue(p.thinking[key]); level != nil {
			return level
		}
	}
	return parseReasoningLevelValue(p.reasoning["effort"])
}

// readIncludeThoughts 读取是否回传思考过程
// 解析顺序：payload -> root -> generationConfig 三层直接字段，
// 再回落 thinkingConfig，最后回落 reasoning.includeThoughts。
func (p requestPayload) readIncludeThoughts() *bool {
	for _, key := range []string{"includeThoughts", "include_thoughts"} {
		raw, present := p.payload[key]
		if !present {
			raw = p.root[key]
		}
		if v, ok := boolOf(raw); ok {
			return &v
		}
	}
	for _, src := range []jsonwire.Object{p.generation, p.thinking, p.reasoning} {
		for _, key := range []string{"includeThoughts", "include_thoughts"} {
			if v, ok := boolOf(src[key]); ok {
				return &v
			}
		}
	}
	return nil
}

// reasoningLevelValues 档位字面值 → ReasoningLevel 归一化表。
var reasoningLevelValues = map[string]model.ReasoningLevel{
	"off":      model.ReasoningLevelOff,
	"none":     model.ReasoningLevelOff,
	"disabled": model.ReasoningLevelOff,
	"low":      model.ReasoningLevelLow,
	"minimal":  model.ReasoningLevelLow,
	"medium":   model.ReasoningLevelMedium,
	"high":     model.ReasoningLevelHigh,
	"x_high":   model.ReasoningLevelXHigh,
	"xhigh":    model.ReasoningLevelXHigh,
	"max":      model.ReasoningLevelMax,
	"adaptive": model.ReasoningLevelAdaptive,
	"auto":     model.ReasoningLevelAuto,
}

// parseReasoningLevelValue 把原始值归一到推理档位（先转小写并把 '-' 替换为 '_'，使 "x-high" 与 "x_high" 等价）。
func parseReasoningLevelValue(raw json.RawMessage) *model.ReasoningLevel {
	s, ok := jsonwire.String(raw)
	if !ok {
		return nil
	}
	normalized := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "-", "_")
	if level, ok := reasoningLevelValues[normalized]; ok {
		return &level
	}
	return nil
}

// 兼容整数字面量、1.0 与以字符串传入的整数，拒绝有小数部分的值。
func intOf(raw json.RawMessage) (int, bool) {
	if number, ok := jsonwire.Number(raw); ok {
		v, err := number.Float64()
		return int(v), err == nil && v == float64(int(v))
	}
	if text, ok := jsonwire.String(raw); ok {
		n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
		return int(n), err == nil
	}
	return 0, false
}

func boolOf(raw json.RawMessage) (bool, bool) {
	switch string(raw) {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	if v, ok := jsonwire.String(raw); ok {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "1", "true", "yes", "on":
			return true, true
		case "0", "false", "no", "off":
			return false, true
		}
	}
	return false, false
}

// ResolveTopologyModelLabel 解析拓扑卡片展示用的模型名。
//
// 优先使用变体/绑定的 displayName，并按推理档位追加 (High) 等后缀，
// 避免中枢出现 byok-xxx-db498837 这类内部 ID。
func ResolveTopologyModelLabel(cfg model.AppConfig, requestedModelID string, body []byte, officialOccupiedOpt ...map[string]bool) string {
	wantsImage := RequestWantsImageOutput(body)
	route, ok := ResolveBYOKRouteWithIntent(cfg, requestedModelID, wantsImage, officialOccupiedOpt...)
	if !ok || route.Variant == nil || route.Binding == nil {
		return requestedModelID
	}

	base := strings.TrimSpace(route.Variant.DisplayName)
	if base == "" {
		base = strings.TrimSpace(route.Binding.DisplayName)
	}
	if base == "" {
		base = requestedModelID
	}

	exec, err := codec.ResolveExecution(cfg, route.Variant, ExtractParameterOverridesFromRoot(jsonwire.ParseObject(body), wantsImage))
	if err != nil || exec.FinalReasoningLevel == nil {
		return base
	}
	return model.FormatActivityModelLabel(base, *exec.FinalReasoningLevel)
}
