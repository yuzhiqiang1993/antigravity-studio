package store

import (
	"maps"
	"slices"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func clonePtr[T any](v *T) *T {
	if v == nil {
		return nil
	}
	cp := *v
	return &cp
}

func cloneAnyValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		if val == nil {
			return nil
		}
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = cloneAnyValue(item)
		}
		return out
	case []any:
		if val == nil {
			return nil
		}
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = cloneAnyValue(item)
		}
		return out
	case []string:
		return slices.Clone(val)
	default:
		return val
	}
}

func cloneProviders(src []model.Provider) []model.Provider {
	if src == nil {
		return nil
	}
	providers := make([]model.Provider, len(src))
	for i, p := range src {
		p.ModelsEndpoint = clonePtr(p.ModelsEndpoint)
		p.GenerateEndpoint = clonePtr(p.GenerateEndpoint)
		p.APIKey = clonePtr(p.APIKey)
		p.Headers = maps.Clone(p.Headers)
		p.HeaderOverrides = maps.Clone(p.HeaderOverrides)
		p.CredentialsFile = clonePtr(p.CredentialsFile)
		p.GCPProjectID = clonePtr(p.GCPProjectID)
		p.GCPLocation = clonePtr(p.GCPLocation)
		providers[i] = p
	}
	return providers
}

func cloneCanonicalModels(src []model.CanonicalModel) []model.CanonicalModel {
	if src == nil {
		return nil
	}
	models := make([]model.CanonicalModel, len(src))
	for i, m := range src {
		m.BaseModelID = clonePtr(m.BaseModelID)
		m.Version = clonePtr(m.Version)
		m.PricingAliases = slices.Clone(m.PricingAliases)
		models[i] = m
	}
	return models
}

func cloneProviderModelBindings(src []model.ProviderModelBinding) []model.ProviderModelBinding {
	if src == nil {
		return nil
	}
	bindings := make([]model.ProviderModelBinding, len(src))
	for i, b := range src {
		b.CanonicalModelID = clonePtr(b.CanonicalModelID)
		b.Capabilities.Roles = slices.Clone(b.Capabilities.Roles)
		b.Capabilities.InputModalities = slices.Clone(b.Capabilities.InputModalities)
		b.Capabilities.OutputModalities = slices.Clone(b.Capabilities.OutputModalities)
		b.Capabilities.InputMimeTypes = slices.Clone(b.Capabilities.InputMimeTypes)
		b.Capabilities.Reasoning.Supported = clonePtr(b.Capabilities.Reasoning.Supported)
		b.Capabilities.Reasoning.ThinkingBudget = clonePtr(b.Capabilities.Reasoning.ThinkingBudget)
		b.Capabilities.Reasoning.MinThinkingBudget = clonePtr(b.Capabilities.Reasoning.MinThinkingBudget)
		b.Capabilities.Reasoning.Type = clonePtr(b.Capabilities.Reasoning.Type)
		if b.Capabilities.Reasoning.Levels != nil {
			levels := make(map[string]any, len(b.Capabilities.Reasoning.Levels))
			for k, v := range b.Capabilities.Reasoning.Levels {
				levels[k] = cloneAnyValue(v)
			}
			b.Capabilities.Reasoning.Levels = levels
		}
		b.TokenLimits.ContextWindow = clonePtr(b.TokenLimits.ContextWindow)
		b.TokenLimits.InputTokenLimit = clonePtr(b.TokenLimits.InputTokenLimit)
		b.TokenLimits.OutputTokenLimit = clonePtr(b.TokenLimits.OutputTokenLimit)
		b.CompressionPolicy = clonePtr(b.CompressionPolicy)
		b.Tokenizer = cloneAnyValue(b.Tokenizer)
		bindings[i] = b
	}
	return bindings
}

func cloneModelRouteVariants(src []model.ModelRouteVariant) []model.ModelRouteVariant {
	if src == nil {
		return nil
	}
	variants := make([]model.ModelRouteVariant, len(src))
	for i, v := range src {
		v.BindingID = clonePtr(v.BindingID)
		v.TierMemberVariantIDs = slices.Clone(v.TierMemberVariantIDs)
		if v.ReasoningProfile != nil {
			rp := *v.ReasoningProfile
			rp.Level = clonePtr(rp.Level)
			rp.Mapping = cloneAnyValue(rp.Mapping)
			rp.BudgetTokens = clonePtr(rp.BudgetTokens)
			rp.MinBudgetTokens = clonePtr(rp.MinBudgetTokens)
			v.ReasoningProfile = &rp
		}
		variants[i] = v
	}
	return variants
}

func clonePricingOverrides(src map[string]model.ModelPricingOverride) map[string]model.ModelPricingOverride {
	if src == nil {
		return nil
	}
	overrides := make(map[string]model.ModelPricingOverride, len(src))
	for k, ov := range src {
		ov.Input = clonePtr(ov.Input)
		ov.Output = clonePtr(ov.Output)
		ov.CacheRead = clonePtr(ov.CacheRead)
		ov.CacheWrite = clonePtr(ov.CacheWrite)
		ov.Reasoning = clonePtr(ov.Reasoning)
		overrides[k] = ov
	}
	return overrides
}

func cloneAppConfigStruct(cfg model.AppConfig) model.AppConfig {
	cfg.CustomRuntimeModelSlots = maps.Clone(cfg.CustomRuntimeModelSlots)
	cfg.OutboundProxy.Auth = clonePtr(cfg.OutboundProxy.Auth)
	cfg.Providers = cloneProviders(cfg.Providers)
	cfg.CanonicalModels = cloneCanonicalModels(cfg.CanonicalModels)
	cfg.ProviderModelBindings = cloneProviderModelBindings(cfg.ProviderModelBindings)
	cfg.ModelRouteVariants = cloneModelRouteVariants(cfg.ModelRouteVariants)
	cfg.CompressionPolicyAssignments = slices.Clone(cfg.CompressionPolicyAssignments)
	cfg.DisabledOfficialCatalogModelIDs = slices.Clone(cfg.DisabledOfficialCatalogModelIDs)
	cfg.CustomHostPaths = maps.Clone(cfg.CustomHostPaths)
	cfg.CustomHostLaunchArgs = maps.Clone(cfg.CustomHostLaunchArgs)
	cfg.AccountPoolRelayConfig = cloneAccountPoolRelayConfig(cfg.AccountPoolRelayConfig)
	cfg.LastSwitchApplyToIDE = clonePtr(cfg.LastSwitchApplyToIDE)
	cfg.LastSwitchApplyToAppCLI = clonePtr(cfg.LastSwitchApplyToAppCLI)
	cfg.IgnoredVersion = clonePtr(cfg.IgnoredVersion)
	cfg.CustomPricingPath = clonePtr(cfg.CustomPricingPath)
	cfg.PricingOverrides = clonePricingOverrides(cfg.PricingOverrides)
	cfg.WindowState.X = clonePtr(cfg.WindowState.X)
	cfg.WindowState.Y = clonePtr(cfg.WindowState.Y)
	cfg.SubagentModelPolicy.ModelID = clonePtr(cfg.SubagentModelPolicy.ModelID)
	if cfg.SubagentModelPolicy.RoleRules != nil {
		rules := make([]model.SubagentRoleRule, len(cfg.SubagentModelPolicy.RoleRules))
		for i, r := range cfg.SubagentModelPolicy.RoleRules {
			r.ModelID = clonePtr(r.ModelID)
			rules[i] = r
		}
		cfg.SubagentModelPolicy.RoleRules = rules
	}
	cfg.PolicyGuardianModelPolicy.ModelID = clonePtr(cfg.PolicyGuardianModelPolicy.ModelID)
	cfg.HostExperiments.Overrides = maps.Clone(cfg.HostExperiments.Overrides)
	cfg.HostLaunchProxyEnvEnabled = clonePtr(cfg.HostLaunchProxyEnvEnabled)
	cfg.HostLaunchExcludedInjections = cloneStringSliceMap(cfg.HostLaunchExcludedInjections)
	cfg.LocalControlEnabled = clonePtr(cfg.LocalControlEnabled)
	cfg.ModelPresets = slices.Clone(cfg.ModelPresets)
	return cfg
}

func cloneStringSliceMap(src map[string][]string) map[string][]string {
	if src == nil {
		return nil
	}
	out := make(map[string][]string, len(src))
	for k, list := range src {
		out[k] = slices.Clone(list)
	}
	return out
}
