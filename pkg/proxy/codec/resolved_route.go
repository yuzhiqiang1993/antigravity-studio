package codec

import (
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 解析后路由的完整执行视图。
//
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
	ExtraBody        jsonwire.Object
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
	ExtraBody   jsonwire.Object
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
	// 回写 X-Antigravity-Diagnostics 响应头。
	Diagnostics *model.DiagnosticCollector
}

func (e *ResolvedExecution) ApplyOpenAIServiceTier(body map[string]any) {
	if e != nil && e.Variant.Fast {
		body["service_tier"] = model.OpenAIFastTier
	}
}

// ResolveExecution 在基础路由之上解析完整执行参数。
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

	binding, err := findBindingForVariant(cfg, *variant)
	if err != nil {
		return nil, err
	}
	provider, err := findProviderForBinding(cfg, *binding)
	if err != nil {
		return nil, err
	}

	finalExtra := sanitizeExtraBody(overrides.ExtraBody)

	configuredProfile := variant.ReasoningProfile
	finalLevel := overrides.ReasoningLevel
	if finalLevel == nil && configuredProfile != nil {
		finalLevel = configuredProfile.Level
	}
	requestedBudget := overrides.ReasoningBudget
	if requestedBudget == nil && configuredProfile != nil {
		requestedBudget = configuredProfile.BudgetTokens
	}

	configuredMappings, err := model.ParseReasoningMappings(binding.Capabilities.Reasoning.Levels)
	if err != nil {
		return nil, err
	}
	mapping, err := resolveReasoningMappingFor(
		*provider, *binding, configuredProfile, finalLevel, requestedBudget, configuredMappings,
	)
	if err != nil {
		return nil, err
	}

	effectiveBudget := resolveEffectiveBudget(requestedBudget, mapping)
	effectiveMaxTokens := deriveAnthropicMaxTokensFromBudget(
		overrides.MaxTokens, provider.Protocol, mapping, effectiveBudget, binding.TokenLimits.OutputTokenLimit,
	)
	executionProfile := buildExecutionReasoningProfile(configuredProfile, finalLevel, mapping, effectiveBudget)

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

func resolveEffectiveBudget(requestedBudget *int, mapping *model.ReasoningMapping) *int {
	if requestedBudget != nil {
		return requestedBudget
	}
	if mapping != nil {
		if v, ok := mapping.MappingValueAsInt(); ok {
			return &v
		}
	}
	return nil
}

func deriveAnthropicMaxTokensFromBudget(
	explicitMaxTokens *int,
	protocol string,
	mapping *model.ReasoningMapping,
	effectiveBudget *int,
	outputLimit *int64,
) *int {
	if explicitMaxTokens != nil || protocol != model.ProtocolAnthropicMessages ||
		mapping == nil || !strings.EqualFold(mapping.Kind, "budget_tokens") {
		return explicitMaxTokens
	}
	budget := 0
	if effectiveBudget != nil {
		budget = *effectiveBudget
	}
	generated := budget + model.AnthropicDefaultMaxTokens
	if outputLimit != nil {
		if limit := int(*outputLimit); limit < generated {
			generated = limit
		}
	}
	return &generated
}

func buildExecutionReasoningProfile(
	configuredProfile *model.ReasoningProfile,
	finalLevel *model.ReasoningLevel,
	mapping *model.ReasoningMapping,
	effectiveBudget *int,
) *model.ReasoningProfile {
	if finalLevel == nil && mapping == nil && effectiveBudget == nil &&
		(configuredProfile == nil || configuredProfile.MinBudgetTokens == nil) {
		return nil
	}
	source := "ROUTE_SNAPSHOT"
	if configuredProfile != nil && configuredProfile.Source != "" {
		source = configuredProfile.Source
	}
	return &model.ReasoningProfile{
		Level:           finalLevel,
		Mapping:         mapping,
		BudgetTokens:    effectiveBudget,
		MinBudgetTokens: minBudgetOf(configuredProfile),
		Source:          source,
	}
}

// resolveReasoningMappingFor 完整的推理映射解析。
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

// applyRequestedBudget 把请求显式预算叠加到映射上。
func applyRequestedBudget(
	mapping *model.ReasoningMapping,
	provider model.Provider,
	requestedBudget *int,
	outputTokenLimit *int64,
) (*model.ReasoningMapping, error) {
	if mapping == nil {
		return nil, nil
	}
	if !strings.EqualFold(mapping.Kind, "budget_tokens") || requestedBudget == nil {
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
func sanitizeExtraBody(extra jsonwire.Object) jsonwire.Object {
	if len(extra) == 0 {
		return nil
	}
	out := make(jsonwire.Object, len(extra))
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
