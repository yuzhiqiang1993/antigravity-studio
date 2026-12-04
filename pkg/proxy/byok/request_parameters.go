package byok

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
)

// 客户端请求参数提取。
//
// firstFloat / firstInt / firstObject / firstElement 按「外层遍历 key，内层遍历对象」顺序解析，
// 因此 key 的优先级高于容器优先级。

// requestPayload 请求体三层视图。
//
// `val request = root.objectValue("request") ?: root`，
// generationConfig 依次从 payload 与 root 中查找。
type requestPayload struct {
	root             map[string]any
	payload          map[string]any
	generationConfig map[string]any
}

// ExtractParameterOverrides 从客户端请求体提取参数覆盖。
func ExtractParameterOverrides(body []byte) codec.RequestParameterOverrides {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return codec.RequestParameterOverrides{}
	}

	return ExtractParameterOverridesFromRoot(root, RequestWantsImageOutput(body))
}

// ExtractParameterOverridesFromRoot 复用请求级 JSON 对象，不修改其内容。
func ExtractParameterOverridesFromRoot(root map[string]any, wantsImageOutput bool) codec.RequestParameterOverrides {
	if root == nil {
		return codec.RequestParameterOverrides{}
	}
	p := newRequestPayload(root)
	return codec.RequestParameterOverrides{
		Temperature:      p.firstFloat("temperature"),
		MaxTokens:        p.firstInt("maxOutputTokens", "max_output_tokens", "max_tokens"),
		TopP:             p.firstFloat("topP", "top_p"),
		TopK:             p.firstInt("topK", "top_k"),
		ExtraBody:        p.readExtraBody(),
		ReasoningLevel:   p.readReasoningLevel(),
		ReasoningBudget:  p.readReasoningBudget(),
		IncludeThoughts:  p.readIncludeThoughts(),
		WantsImageOutput: wantsImageOutput,
	}
}

// newRequestPayload 定位 payload 与 generationConfig 两层容器。
func newRequestPayload(root map[string]any) requestPayload {
	payload := root
	if req, ok := root["request"].(map[string]any); ok {
		payload = req
	}

	// generationConfig = firstObject(payload, root, "generationConfig", "generation_config")
	// 即 key 优先：先看 "generationConfig"，两个容器都没命中才看 "generation_config"。
	var generation map[string]any
	for _, key := range []string{"generationConfig", "generation_config"} {
		for _, src := range []map[string]any{payload, root} {
			if gc, ok := src[key].(map[string]any); ok {
				generation = gc
				break
			}
		}
		if generation != nil {
			break
		}
	}
	return requestPayload{root: root, payload: payload, generationConfig: generation}
}

// containers 取值容器顺序：generationConfig -> payload -> root。
//
// request, root, ...) 调用点位一致。
func (p requestPayload) containers() []map[string]any {
	return []map[string]any{p.generationConfig, p.payload, p.root}
}

// visitFirst 按「外层 key、内层容器」顺序返回首个解析成功的值。缺键跳过。
func visitFirst[T any](p requestPayload, keys []string, parse func(any) (T, bool)) (T, bool) {
	var zero T
	for _, key := range keys {
		for _, src := range p.containers() {
			if src == nil {
				continue
			}
			raw, present := src[key]
			if !present {
				continue
			}
			if value, ok := parse(raw); ok {
				return value, true
			}
		}
	}
	return zero, false
}

// firstFloat 按「外层 key、内层容器」顺序取首个可解析的浮点值。
func (p requestPayload) firstFloat(keys ...string) *float64 {
	value, ok := visitFirst(p, keys, floatOf)
	if !ok {
		return nil
	}
	return &value
}

// firstInt 按「外层 key、内层容器」顺序取首个可解析的整数值。
func (p requestPayload) firstInt(keys ...string) *int {
	value, ok := visitFirst(p, keys, intOf)
	if !ok {
		return nil
	}
	return &value
}

// firstObjectValue 按「外层 key、内层容器」顺序取首个对象值。
func (p requestPayload) firstObjectValue(keys ...string) map[string]any {
	value, _ := visitFirst(p, keys, func(raw any) (map[string]any, bool) {
		object, ok := raw.(map[string]any)
		return object, ok
	})
	return value
}

// firstRawValue 按「外层 key、内层容器」顺序取首个出现的值。
func (p requestPayload) firstRawValue(keys ...string) (any, bool) {
	return visitFirst(p, keys, func(raw any) (any, bool) {
		return raw, true
	})
}

// readExtraBody 读取 extra_body / extraBody。
//
// firstElement(payload, root, "extraBody", "extra_body")?.jsonObjectOrNull()
func (p requestPayload) readExtraBody() map[string]any {
	for _, key := range []string{"extraBody", "extra_body"} {
		for _, src := range []map[string]any{p.payload, p.root} {
			if src == nil {
				continue
			}
			if m, ok := src[key].(map[string]any); ok {
				return m
			}
		}
	}
	return nil
}

// thinkingConfig 保留字段与容器的查找优先级，以及类型化 nil 对象的回退。
func (p requestPayload) thinkingConfig() map[string]any {
	thinking := p.firstObjectValue("thinkingConfig", "thinking_config")
	if thinking == nil {
		thinking, _ = p.generationConfig["thinkingConfig"].(map[string]any)
	}
	if thinking == nil {
		thinking, _ = p.generationConfig["thinking_config"].(map[string]any)
	}
	return thinking
}

// readReasoningBudget 读取推理预算。
//
// 先在 payload / root / generationConfig 中直接取预算字段，
// 再回落到 thinkingConfig.thinkingBudget 嵌套结构。
func (p requestPayload) readReasoningBudget() *int {
	if direct := p.firstInt(
		"reasoningBudgetTokens", "reasoning_budget_tokens",
		"thinkingBudget", "thinking_budget",
		"budgetTokens", "budget_tokens",
	); direct != nil {
		return direct
	}

	thinking := p.thinkingConfig()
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
	value, hit := p.firstRawValue(
		"reasoningLevel", "reasoning_level",
		"thinkingLevel", "thinking_level",
		"reasoning_effort", "defaultReasoningLevel", "default_reasoning_level",
	)

	thinking := p.thinkingConfig()

	if hit {
		if level := parseReasoningLevelValue(value); level != nil {
			return level
		}
	}
	// 直接字段未命中或不可解析时，继续回落 thinkingConfig.thinkingLevel
	if thinking != nil {
		for _, key := range []string{"thinkingLevel", "thinking_level"} {
			if level := parseReasoningLevelValue(thinking[key]); level != nil {
				return level
			}
		}
	}
	// reasoning.effort 作为最后兜底
	if reasoning := p.firstObjectValue("reasoning"); reasoning != nil {
		if level := parseReasoningLevelValue(reasoning["effort"]); level != nil {
			return level
		}
	}
	return nil
}

// readIncludeThoughts 读取是否回传思考过程
// 解析顺序：payload -> root -> generationConfig 三层直接字段，
// 再回落 thinkingConfig，最后回落 reasoning.includeThoughts。
func (p requestPayload) readIncludeThoughts() *bool {
	if v, ok := boolOf(payloadOrRoot(p.payload, p.root, "includeThoughts")); ok {
		return &v
	}
	if v, ok := boolOf(payloadOrRoot(p.payload, p.root, "include_thoughts")); ok {
		return &v
	}
	if v, ok := boolOf(p.generationConfig["includeThoughts"]); ok {
		return &v
	}
	if v, ok := boolOf(p.generationConfig["include_thoughts"]); ok {
		return &v
	}

	thinking := p.thinkingConfig()
	if thinking != nil {
		for _, key := range []string{"includeThoughts", "include_thoughts"} {
			if v, ok := boolOf(thinking[key]); ok {
				return &v
			}
		}
	}

	if reasoning := p.firstObjectValue("reasoning"); reasoning != nil {
		for _, key := range []string{"includeThoughts", "include_thoughts"} {
			if v, ok := boolOf(reasoning[key]); ok {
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
func parseReasoningLevelValue(raw any) *model.ReasoningLevel {
	s, ok := stringOf(raw)
	if !ok {
		return nil
	}
	normalized := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "-", "_")
	if level, ok := reasoningLevelValues[normalized]; ok {
		return &level
	}
	return nil
}

// floatOf 按 kotlinx floatOrNull 语义解析浮点：仅接受 JSON 数字字面量。
func floatOf(raw any) (float64, bool) {
	switch v := raw.(type) {
	case float64:
		return v, true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	}
	return 0, false
}

// intOf 严格解析整数字面量（0.5 解析失败返回 nil，"8192" 字符串形式可成功解析）。
func intOf(raw any) (int, bool) {
	switch v := raw.(type) {
	case float64:
		if v == float64(int(v)) {
			return int(v), true
		}
	case json.Number:
		n, err := v.Int64()
		return int(n), err == nil
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return 0, false
		}
		n, err := strconv.ParseInt(trimmed, 10, 64)
		if err != nil {
			return 0, false
		}
		return int(n), true
	}
	return 0, false
}

// payloadOrRoot 在 payload 与 root 两层中按键取值（优先 payload，回落 root）。
func payloadOrRoot(payload, root map[string]any, key string) any {
	if payload != nil {
		if v, ok := payload[key]; ok {
			return v
		}
	}
	if root != nil {
		if v, ok := root[key]; ok {
			return v
		}
	}
	return nil
}

// boolOf 解析布尔值：除布尔字面量外，
// 还接受 1/0、true/false、yes/no、on/off 四组宽松字符串。
func boolOf(raw any) (bool, bool) {
	switch v := raw.(type) {
	case bool:
		return v, true
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "1", "true", "yes", "on":
			return true, true
		case "0", "false", "no", "off":
			return false, true
		}
	}
	return false, false
}

// stringOf 按 kotlinx contentOrNull 语义取字符串内容（JsonNull 视作缺失）。
func stringOf(raw any) (string, bool) {
	switch v := raw.(type) {
	case string:
		return v, true
	case json.Number:
		return v.String(), true
	case bool:
		return strconv.FormatBool(v), true
	}
	return "", false
}

// ResolveTopologyModelLabel 解析拓扑卡片展示用的模型名。
//
// 优先使用变体/绑定的 displayName，并按推理档位追加 (High) 等后缀，
// 避免中枢出现 byok-xxx-db498837 这类内部 ID。
func ResolveTopologyModelLabel(cfg model.AppConfig, requestedModelID string, body []byte, officialOccupiedOpt ...map[string]bool) string {
	route, ok := ResolveBYOKRouteWithIntent(cfg, requestedModelID, RequestWantsImageOutput(body), officialOccupiedOpt...)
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

	exec, err := codec.ResolveExecution(cfg, route.Variant, ExtractParameterOverrides(body))
	if err != nil || exec.FinalReasoningLevel == nil {
		return base
	}
	level := *exec.FinalReasoningLevel
	if level == "" || level == model.ReasoningLevelOff {
		return base
	}
	label := model.ActivityReasoningLevelLabel(level)
	if label == "" || strings.Contains(strings.ToLower(base), strings.ToLower(label)) {
		return base
	}
	return model.StripDisplayLevelSuffix(base) + " (" + label + ")"
}
