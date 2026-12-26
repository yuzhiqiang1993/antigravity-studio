package store

import (
	"maps"
	"slices"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func clonePtr[T comparable](v *T) *T {
	if v == nil {
		return nil
	}
	cp := *v
	return &cp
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
		b.Capabilities.Reasoning.Levels = maps.Clone(b.Capabilities.Reasoning.Levels)
		b.TokenLimits.ContextWindow = clonePtr(b.TokenLimits.ContextWindow)
		b.TokenLimits.InputTokenLimit = clonePtr(b.TokenLimits.InputTokenLimit)
		b.TokenLimits.OutputTokenLimit = clonePtr(b.TokenLimits.OutputTokenLimit)
		b.CompressionPolicy = clonePtr(b.CompressionPolicy)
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
	cfg.ComposerHUD.PoolSidebar = clonePtr(cfg.ComposerHUD.PoolSidebar)
	cfg.LastSwitchApplyToIDE = clonePtr(cfg.LastSwitchApplyToIDE)
	cfg.LastSwitchApplyToAppCLI = clonePtr(cfg.LastSwitchApplyToAppCLI)
	cfg.IgnoredVersion = clonePtr(cfg.IgnoredVersion)
	cfg.AutoDownloadUpdate = clonePtr(cfg.AutoDownloadUpdate)
	cfg.QuotaBackgroundAutoRefreshEnabled = clonePtr(cfg.QuotaBackgroundAutoRefreshEnabled)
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
	cfg.CommunityQuotaBenchmarkShareEnabled = clonePtr(cfg.CommunityQuotaBenchmarkShareEnabled)
	cfg.ModelPresets = slices.Clone(cfg.ModelPresets)
	cfg.ThemeProfile.WallpaperEnabled = clonePtr(cfg.ThemeProfile.WallpaperEnabled)
	cfg.ThemeProfile.WallpaperOpacity = clonePtr(cfg.ThemeProfile.WallpaperOpacity)
	cfg.ThemeProfile.DiscoverAppPlugins = clonePtr(cfg.ThemeProfile.DiscoverAppPlugins)
	cfg.ExternalBrowser = cloneExternalBrowserConfig(cfg.ExternalBrowser)
	return cfg
}

func cloneExternalBrowserConfig(src model.ExternalBrowserConfig) model.ExternalBrowserConfig {
	var managed []model.ManagedBrowserProfile
	if src.ManagedProfiles != nil {
		managed = make([]model.ManagedBrowserProfile, len(src.ManagedProfiles))
		for i, mp := range src.ManagedProfiles {
			mp.CustomProxy = clonePtr(mp.CustomProxy)
			mp.FingerprintOverride = clonePtr(mp.FingerprintOverride)
			managed[i] = mp
		}
	}
	return model.ExternalBrowserConfig{
		ProfilesRootDir: src.ProfilesRootDir,
		LaunchURLs:      slices.Clone(src.LaunchURLs),
		DefaultTarget:   clonePtr(src.DefaultTarget),
		CustomBrowsers:  slices.Clone(src.CustomBrowsers),
		ManagedProfiles: managed,
		AccountBindings: maps.Clone(src.AccountBindings),
	}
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
