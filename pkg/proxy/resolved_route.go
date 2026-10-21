package proxy

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 解析后路由的完整执行视图。
//
// 1:1 对齐 Kotlin `proxy/.../routing/RouteResolver.buildResolvedRoute` 的产出：
//   - 参数覆盖（temperature / maxTokens / topP / topK / extraBody）；
//   - 推理档位 → 协议映射的解析结果与最终预算；
//   - Anthropic 协议下由预算推导 max_tokens 的特殊规则；
//   - 生效的推理画像（供适配器写入上游请求）。
//
// 本模块让 Go 的 BYOK 转发真正消费 ReasoningProfile，而非只做"协议拼装"。

// RequestParameterOverrides 来自客户端请求的参数覆盖。
type RequestParameterOverrides struct {
	Temperature      *float64
	MaxTokens        *int
	TopP             *float64
	TopK             *int
	ExtraBody        map[string]any
	ReasoningLevel   *model.ReasoningLevel
	ReasoningBudget  *int
	IncludeThoughts  *bool
	WantsImageOutput bool
}

// ResolvedExecution 单次请求的最终执行参数。
type ResolvedExecution struct {
	Variant  model.ModelRouteVariant
	Binding  model.ProviderModelBinding
	Provider model.Provider

	// 最终生效的请求参数
	Temperature *float64
	MaxTokens   *int
	TopP        *float64
	TopK        *int
	ExtraBody   map[string]any
	// IncludeThoughts 是否回传思考过程（Gemini thinkingConfig.includeThoughts）。
	IncludeThoughts *bool

	// 推理解析结果
	FinalReasoningLevel *model.ReasoningLevel
	ReasoningMapping    *model.ReasoningMapping
	EffectiveBudget     *int
	ExecutionProfile    *model.ReasoningProfile

	// 目标上游模型 ID（已剥离上下文窗口后缀）
	TargetUpstreamModelID string

	// Diagnostics 记录本次转换中的有损改写（钳位、参数清洗等），
	// 回写 X-Antigravity-Diagnostics 响应头（1:1 对齐 CMP ConversionDiagnosticCollector）。
	Diagnostics *model.DiagnosticCollector
}

// ResolveExecution 在基础路由之上解析完整执行参数
// （1:1 对齐 Kotlin RouteResolver.buildResolvedRoute）。
func ResolveExecution(
	cfg model.AppConfig,
	variant *model.ModelRouteVariant,
	overrides RequestParameterOverrides,
) (*ResolvedExecution, error) {
	if variant == nil {
		return nil, fmt.Errorf("路由变体为空")
	}
	if !variant.Enabled {
		return nil, fmt.Errorf("模型路由变体已禁用: %s", variant.VariantID)
	}

	// 绑定与 Provider 链必须完整可用
	binding, err := findBindingForVariant(cfg, *variant)
	if err != nil {
		return nil, err
	}
	provider, err := findProviderForBinding(cfg, *binding)
	if err != nil {
		return nil, err
	}

	outputLimit := binding.TokenLimits.OutputTokenLimit

	// 1. 参数覆盖：剔除受协议保护的 extra_body 键
	finalExtra := sanitizeExtraBody(overrides.ExtraBody)

	// 2. 推理档位：请求显式指定优先，否则沿用变体配置
	configuredProfile := variant.ReasoningProfile
	finalLevel := overrides.ReasoningLevel
	if finalLevel == nil && configuredProfile != nil {
		finalLevel = configuredProfile.Level
	}
	requestedBudget := overrides.ReasoningBudget
	if requestedBudget == nil && configuredProfile != nil {
		requestedBudget = configuredProfile.BudgetTokens
	}

	// 3. 解析档位到协议映射
	reasoning := binding.Capabilities.Reasoning
	configuredMappings, err := model.ParseReasoningMappings(reasoning.Levels)
	if err != nil {
		return nil, err
	}

	mapping, err := resolveReasoningMappingFor(
		*provider, *binding, configuredProfile, finalLevel, requestedBudget, configuredMappings,
	)
	if err != nil {
		return nil, err
	}

	// 4. 最终预算：请求显式 > 映射隐含 > 配置画像
	effectiveBudget := requestedBudget
	if effectiveBudget == nil && mapping != nil {
		if v, ok := mapping.MappingValueAsInt(); ok {
			effectiveBudget = &v
		}
	}

	// 5. Anthropic + budget_tokens 时由预算推导 max_tokens
	effectiveMaxTokens := overrides.MaxTokens
	if effectiveMaxTokens == nil &&
		provider.Protocol == model.ProtocolAnthropicMessages &&
		mapping != nil && equalFold(mapping.Kind, "budget_tokens") {
		budget := 0
		if effectiveBudget != nil {
			budget = *effectiveBudget
		}
		generated := budget + 4096
		if outputLimit != nil {
			limit := int(*outputLimit)
			if limit < generated {
				generated = limit
			}
		}
		effectiveMaxTokens = &generated
	}

	// 6. 构造生效推理画像
	var executionProfile *model.ReasoningProfile
	if finalLevel != nil || mapping != nil || effectiveBudget != nil ||
		(configuredProfile != nil && configuredProfile.MinBudgetTokens != nil) {
		source := "ROUTE_SNAPSHOT"
		if configuredProfile != nil && configuredProfile.Source != "" {
			source = configuredProfile.Source
		}
		executionProfile = &model.ReasoningProfile{
			Level:           finalLevel,
			Mapping:         mapping,
			BudgetTokens:    effectiveBudget,
			MinBudgetTokens: minBudgetOf(configuredProfile),
			Source:          source,
		}
	}

	return &ResolvedExecution{
		Variant:               *variant,
		Binding:               *binding,
		Provider:              *provider,
		Temperature:           overrides.Temperature,
		MaxTokens:             effectiveMaxTokens,
		TopP:                  overrides.TopP,
		TopK:                  overrides.TopK,
		ExtraBody:             finalExtra,
		IncludeThoughts:       overrides.IncludeThoughts,
		FinalReasoningLevel:   finalLevel,
		ReasoningMapping:      mapping,
		EffectiveBudget:       effectiveBudget,
		ExecutionProfile:      executionProfile,
		TargetUpstreamModelID: model.StripContextWindowSuffix(binding.ProviderModelID),
	}, nil
}

// resolveReasoningMappingFor 完整的推理映射解析（1:1 对齐 Kotlin resolveReasoningMapping）。
func resolveReasoningMappingFor(
	provider model.Provider,
	binding model.ProviderModelBinding,
	configuredProfile *model.ReasoningProfile,
	reasoningLevel *model.ReasoningLevel,
	requestedBudget *int,
	configuredMappings map[model.ReasoningLevel]model.ReasoningMapping,
) (*model.ReasoningMapping, error) {
	reasoning := binding.Capabilities.Reasoning
	outputLimit := binding.TokenLimits.OutputTokenLimit

	// 明确不支持推理却请求了非 off 档位：直接报错
	if reasoning.Supported != nil && !*reasoning.Supported &&
		reasoningLevel != nil && *reasoningLevel != model.ReasoningLevelOff {
		return nil, fmt.Errorf("%s 不支持模型 %s 的推理", provider.Protocol, binding.ProviderModelID)
	}

	if reasoningLevel != nil {
		if *reasoningLevel != model.ReasoningLevelOff {
			hasCapability := (reasoning.Supported != nil && *reasoning.Supported) ||
				len(configuredMappings) > 0 ||
				reasoning.ThinkingBudget != nil ||
				reasoning.MinThinkingBudget != nil ||
				(configuredProfile != nil && configuredProfile.Mapping != nil) ||
				(configuredProfile != nil && configuredProfile.BudgetTokens != nil)
			if !hasCapability {
				return nil, fmt.Errorf("模型 %s 未声明推理能力", binding.ProviderModelID)
			}
		}

		level := *reasoningLevel

		// 变体自带的映射优先（档位需匹配，且协议要支持）
		if configuredProfile != nil && configuredProfile.Mapping != nil {
			profileMatches := configuredProfile.Level == nil || *configuredProfile.Level == level
			if profileMatches {
				if pm, ok := parseMappingValue(configuredProfile.Mapping); ok &&
					model.IsReasoningMappingSupported(provider.Protocol, pm, outputLimit) {
					mapping := pm
					return applyRequestedBudget(&mapping, provider, requestedBudget, outputLimit)
				}
			}
		}

		mapping := model.ResolveReasoningMapping(provider.Protocol, level, configuredMappings, outputLimit)
		if mapping == nil && level != model.ReasoningLevelOff && level != model.ReasoningLevelAuto {
			return nil, fmt.Errorf("%s 不支持推理档位 %s", provider.Protocol, model.ReasoningLevelLabel(level))
		}
		return applyRequestedBudget(mapping, provider, requestedBudget, outputLimit)
	}

	// 未指定档位：沿用画像映射或思考预算
	if configuredProfile != nil && configuredProfile.Mapping != nil {
		if pm, ok := parseMappingValue(configuredProfile.Mapping); ok &&
			model.IsReasoningMappingSupported(provider.Protocol, pm, outputLimit) {
			return &pm, nil
		}
	}
	budget := requestedBudget
	if budget == nil {
		budget = reasoning.ThinkingBudget
	}
	if budget != nil {
		if *budget == -1 && provider.Protocol == model.ProtocolAnthropicMessages {
			return &model.ReasoningMapping{Kind: "adaptive"}, nil
		}
		mapping := model.ReasoningMapping{Kind: "budget_tokens", Value: *budget}
		if model.IsReasoningMappingSupported(provider.Protocol, mapping, outputLimit) {
			return &mapping, nil
		}
	}
	return nil, nil
}

// applyRequestedBudget 把请求显式预算叠加到映射上
// （1:1 对齐 Kotlin 中 budget_tokens 分支）。
func applyRequestedBudget(
	mapping *model.ReasoningMapping,
	provider model.Provider,
	requestedBudget *int,
	outputTokenLimit *int64,
) (*model.ReasoningMapping, error) {
	if mapping == nil {
		return nil, nil
	}
	if !equalFold(mapping.Kind, "budget_tokens") || requestedBudget == nil {
		return mapping, nil
	}
	if *requestedBudget == -1 && provider.Protocol == model.ProtocolAnthropicMessages {
		return &model.ReasoningMapping{Kind: "adaptive"}, nil
	}
	candidate := model.ReasoningMapping{Kind: "budget_tokens", Value: *requestedBudget}
	if !model.IsReasoningMappingSupported(provider.Protocol, candidate, outputTokenLimit) {
		return nil, fmt.Errorf("推理预算 %d 不受 %s 支持", *requestedBudget, provider.Protocol)
	}
	return &candidate, nil
}

// sanitizeExtraBody 剔除受协议保护的键（1:1 对齐 withoutControlledExtraBody）。
func sanitizeExtraBody(extra map[string]any) map[string]any {
	if len(extra) == 0 {
		return nil
	}
	out := make(map[string]any, len(extra))
	for k, v := range extra {
		if model.IsControlledExtraBodyKey(k) {
			continue
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// findBindingForVariant 变体 → 绑定（1:1 对齐 findBinding 的失败语义）。
func findBindingForVariant(cfg model.AppConfig, variant model.ModelRouteVariant) (*model.ProviderModelBinding, error) {
	if variant.BindingID == nil {
		return nil, fmt.Errorf("模型路由变体未关联 Provider 模型绑定: %s", variant.VariantID)
	}
	for i := range cfg.ProviderModelBindings {
		if cfg.ProviderModelBindings[i].BindingID == *variant.BindingID {
			b := cfg.ProviderModelBindings[i]
			if !b.Enabled {
				return nil, fmt.Errorf("Provider 模型绑定已禁用: %s", b.BindingID)
			}
			return &b, nil
		}
	}
	return nil, fmt.Errorf("模型路由变体未关联 Provider 模型绑定: %s", variant.VariantID)
}

// findProviderForBinding 绑定 → Provider（1:1 对齐 buildResolvedRoute 的失败语义）。
func findProviderForBinding(cfg model.AppConfig, binding model.ProviderModelBinding) (*model.Provider, error) {
	for i := range cfg.Providers {
		if cfg.Providers[i].ID == binding.ProviderConfigID {
			p := cfg.Providers[i]
			if !p.Enabled {
				return nil, fmt.Errorf("服务商已禁用: %s", p.Name)
			}
			return &p, nil
		}
	}
	return nil, fmt.Errorf("服务商未配置: %s", binding.ProviderConfigID)
}

// parseMappingValue 把任意形态的映射值规约为 ReasoningMapping。
func parseMappingValue(raw any) (model.ReasoningMapping, bool) {
	switch v := raw.(type) {
	case model.ReasoningMapping:
		return v, true
	case *model.ReasoningMapping:
		if v != nil {
			return *v, true
		}
	case map[string]any:
		kind, _ := v["kind"].(string)
		if kind == "" {
			return model.ReasoningMapping{}, false
		}
		return model.ReasoningMapping{Kind: kind, Value: v["value"]}, true
	}
	return model.ReasoningMapping{}, false
}

func minBudgetOf(profile *model.ReasoningProfile) *int {
	if profile == nil {
		return nil
	}
	return profile.MinBudgetTokens
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if 'A' <= ca && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if 'A' <= cb && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

// applyParamOverrides 把生效执行参数写回上游请求体
// （1:1 对齐 Kotlin 各协议适配器的 buildBody 参数段）。
//
// CMP 的参数写回分散在四份适配器里，且各协议的字段名/嵌套/清洗规则都不同：
//   - Anthropic：thinking 开启时丢弃 temperature/top_p，预算下限 1024，
//     budget == -1 降级为 adaptive，disabled 显式写 type=disabled；
//   - Gemini：generationConfig.thinkingConfig 需先按目标模型样式分流
//     （Gemini 3 用 thinkingLevel、2.5 Flash 用 thinkingBudget 并钳位）；
//   - OpenAI Chat Completions：temperature/max_tokens/top_p + reasoning_effort；
//   - OpenAI Responses：temperature/max_output_tokens/top_p + reasoning.effort。
func applyParamOverrides(upstreamBody []byte, exec *ResolvedExecution, diag *model.DiagnosticCollector) []byte {
	if exec == nil {
		return upstreamBody
	}
	exec.Diagnostics = diag

	root, ok := decodeObject(upstreamBody)
	if !ok {
		return upstreamBody
	}

	mergeExtraBody(root, exec.ExtraBody)

	switch exec.Provider.Protocol {
	case model.ProtocolAnthropicMessages:
		applyAnthropicParams(root, exec, diag)
	case model.ProtocolGeminiGenerateContent:
		applyGeminiParams(root, exec, exec.TargetUpstreamModelID, diag)
	case model.ProtocolOpenAIResponses:
		applyOpenAIResponsesParams(root, exec)
	default: // model.ProtocolOpenAIChatCompletions
		applyOpenAIChatParams(root, exec)
	}

	marshaled, err := json.Marshal(root)
	if err != nil {
		return upstreamBody
	}
	return marshaled
}

// decodeObject 解析请求体为 JSON 对象，失败时返回 false（保持原样透传）。
func decodeObject(body []byte) (map[string]any, bool) {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, false
	}
	return root, true
}

// mergeExtraBody 合并自定义扩展字段（1:1 对齐 Kotlin mergeSafeExtraBody）。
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

// mergeJSONObject 递归合并两个 JSON 对象（1:1 对齐 Kotlin mergeJsonElement）。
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

// applyAnthropicParams Anthropic 协议参数写回
// （1:1 对齐 Kotlin AnthropicAdapter.buildBody 参数段）。
func applyAnthropicParams(root map[string]any, exec *ResolvedExecution, diag *model.DiagnosticCollector) {
	// CMP: budget 下限 1024；-1 视为自适应
	budget, hasBudget := anthropicEffectiveBudget(exec, diag)
	hasThinking := hasBudget || exec.ReasoningMapping != nil &&
		!strings.EqualFold(exec.ReasoningMapping.Kind, "disabled")

	// CMP: hasThinking 时丢弃 temperature/top_p（Anthropic 会报错），并记录诊断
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

	// CMP: max_tokens 由预算推导，必须大于 budget
	root["max_tokens"] = anthropicMaxTokens(exec, budget)

	if exec.ReasoningMapping != nil {
		switch strings.ToLower(strings.TrimSpace(exec.ReasoningMapping.Kind)) {
		case "disabled":
			root["thinking"] = map[string]any{"type": "disabled"}
		case "budget_tokens":
			// budget == -1 时 CMP 降级为 adaptive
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

// anthropicEffectiveBudget 取出钳位后的思考预算（1:1 对齐 Kotlin effectiveBudget）。
//
// 无预算或预算为 -1 时返回 false，交由调用方走自适应分支。
func anthropicEffectiveBudget(exec *ResolvedExecution, diag *model.DiagnosticCollector) (*int, bool) {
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

// anthropicMaxTokens 推导 Anthropic max_tokens
// （1:1 对齐 Kotlin max(requested, budget+1) / budget+4096 两段规则）。
func anthropicMaxTokens(exec *ResolvedExecution, budget *int) int {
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

// applyGeminiParams Gemini 协议参数写回
// （1:1 对齐 Kotlin GeminiAdapter.buildBody 的 generationConfig 段）。
func applyGeminiParams(root map[string]any, exec *ResolvedExecution, targetModel string, diag *model.DiagnosticCollector) {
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

// buildGeminiThinkingConfig 按目标模型思考样式生成 thinkingConfig
// （1:1 对齐 Kotlin GeminiAdapter.buildThinkingConfig）。
//
// 样式分流是关键：Gemini 3 系列只认 thinkingLevel，
// Gemini 2.5 Flash 只认 thinkingBudget（且需钳位），
// 其它模型原样写 thinkingBudget 不做钳位。
func buildGeminiThinkingConfig(exec *ResolvedExecution, targetModel string, diag *model.DiagnosticCollector) map[string]any {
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

// geminiDisabledThinking 关闭思考（1:1 对齐 Kotlin "disabled" 分支）。
func geminiDisabledThinking(style model.ThinkingStyle, exec *ResolvedExecution) map[string]any {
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

// geminiThinkingByBudget 预算型写入（1:1 对齐 Kotlin "budget_tokens" 分支）。
func geminiThinkingByBudget(style model.ThinkingStyle, budget int, exec *ResolvedExecution, diag *model.DiagnosticCollector) map[string]any {
	cfg := map[string]any{}
	switch style {
	case model.ThinkingStyleLevel:
		// CMP: LEVEL 样式下把预算梯度反算成档位
		cfg["thinkingLevel"] = model.BudgetToThinkingLevel(budget)
		setIncludeThoughtsDefault(cfg, exec.IncludeThoughts, true)
	case model.ThinkingStyleBudget:
		// CMP: BUDGET 样式下钳位，越界时记录 GEMINI_BUDGET_CLAMPED 诊断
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

// geminiThinkingByLevelString 档位字符串写入（1:1 对齐 Kotlin "native_level" 分支）。
func geminiThinkingByLevelString(style model.ThinkingStyle, rawLevel string, exec *ResolvedExecution) map[string]any {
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

// geminiThinkingByLevel 推理档位写入（1:1 对齐 Kotlin directLevel 分支）。
func geminiThinkingByLevel(style model.ThinkingStyle, level model.ReasoningLevel, exec *ResolvedExecution) map[string]any {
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

// geminiThinkingByIncludeThoughts 仅声明思考回传（1:1 对齐 Kotlin includeThoughts-only 分支）。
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

// setIncludeThoughts 按需写 includeThoughts（1:1 对齐 Kotlin includeThoughts?.let）。
func setIncludeThoughts(cfg map[string]any, include *bool) {
	if include != nil {
		cfg["includeThoughts"] = *include
	}
}

// setIncludeThoughtsDefault 写入 includeThoughts，缺省时使用 CMP 的兜底值。
//
// CMP 的 LEVEL 样式分支使用 `includeThoughts ?: true`，
// directLevel 分支使用 `includeThoughts ?: (level != "OFF")`。
func setIncludeThoughtsDefault(cfg map[string]any, include *bool, fallback bool) {
	if include != nil {
		cfg["includeThoughts"] = *include
		return
	}
	cfg["includeThoughts"] = fallback
}

// applyOpenAIChatParams OpenAI Chat Completions 协议参数写回
// （1:1 对齐 Kotlin OpenAiChatCompletionsCodec.buildBody 参数段）。
func applyOpenAIChatParams(root map[string]any, exec *ResolvedExecution) {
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

// applyOpenAIResponsesParams OpenAI Responses 协议参数写回
// （1:1 对齐 Kotlin OpenAiResponsesCodec.buildBody 参数段）。
//
// 该协议的推理档位嵌在 reasoning.effort 里，且 max_tokens 字段名为 max_output_tokens。
func applyOpenAIResponsesParams(root map[string]any, exec *ResolvedExecution) {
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
		// CMP: disabled 与其它 kind 均不写 reasoning 字段
	}
}
