package requestctx

import (
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// BYOKRouteRef 描述上下文画像解析所需的 BYOK 路由轻量引用，避免 requestctx 依赖 byok 子包。
type BYOKRouteRef struct {
	VariantID string
	BindingID string
	Variant   *model.ModelRouteVariant
	Binding   *model.ProviderModelBinding
}

// ResolveModelContextLimit 按动态优先级从真实数据源解析模型上下文工作上限（方案 A 主口径）。
func ResolveModelContextLimit(
	modelCandidates []string,
	cfg *model.AppConfig,
	probe *catalog.Probe,
	byokRoutes ...BYOKRouteRef,
) int64 {
	return ResolveModelContextProfile(modelCandidates, cfg, probe, byokRoutes...).WorkingLimit
}

// ResolveModelContextProfile 按动态优先级解析方案 A 完整上下文画像。
func ResolveModelContextProfile(
	modelCandidates []string,
	cfg *model.AppConfig,
	probe *catalog.Probe,
	byokRoutes ...BYOKRouteRef,
) ModelContextProfile {
	var visibleModels, identityModels []model.OfficialCatalogModel
	if probe != nil {
		visibleModels, identityModels = probe.ModelsAndIdentityModels()
	}
	return ResolveModelContextProfileWithCatalogModels(modelCandidates, cfg, visibleModels, identityModels, byokRoutes...)
}

// ResolveModelContextProfileWithCatalogModels 使用预提取的目录模型切片解析上下文画像，避免批量查询时重复加锁与克隆。
func ResolveModelContextProfileWithCatalogModels(
	modelCandidates []string,
	cfg *model.AppConfig,
	visibleModels []model.OfficialCatalogModel,
	identityModels []model.OfficialCatalogModel,
	byokRoutes ...BYOKRouteRef,
) ModelContextProfile {
	hasExplicitBYOK := false
	for _, route := range byokRoutes {
		if route.Variant == nil && route.Binding == nil &&
			strings.TrimSpace(route.VariantID) == "" && strings.TrimSpace(route.BindingID) == "" {
			continue
		}
		hasExplicitBYOK = true
		if profile := resolveExplicitBYOKRouteProfile(cfg, route); profile.WorkingLimit > 0 {
			return profile
		}
	}
	if hasExplicitBYOK {
		return ModelContextProfile{}
	}

	var validCandidates []string
	for _, rawCandidate := range modelCandidates {
		if c := strings.TrimSpace(rawCandidate); c != "" {
			validCandidates = append(validCandidates, c)
		}
	}
	if len(validCandidates) == 0 {
		return ModelContextProfile{}
	}

	profile, fallbackOfficialBinding, matchedBYOK := resolveConfiguredBYOKProfile(cfg, validCandidates)
	if profile.WorkingLimit > 0 {
		return profile
	}
	if matchedBYOK {
		return ModelContextProfile{}
	}
	return resolveOfficialCandidateProfile(cfg, visibleModels, identityModels, validCandidates, fallbackOfficialBinding)
}

func resolveConfiguredBYOKProfile(
	cfg *model.AppConfig,
	validCandidates []string,
) (ModelContextProfile, *model.ProviderModelBinding, bool) {
	if cfg == nil {
		return ModelContextProfile{}, nil, false
	}
	bindingByID := make(map[string]model.ProviderModelBinding, len(cfg.ProviderModelBindings))
	for _, b := range cfg.ProviderModelBindings {
		if b.BindingID != "" {
			bindingByID[b.BindingID] = b
		}
	}

	var fallbackOfficialBinding *model.ProviderModelBinding
	matchedBYOK := false
	for _, c := range validCandidates {
		for i := range cfg.ModelRouteVariants {
			v := &cfg.ModelRouteVariants[i]
			if !variantMatchesCandidate(c, v) {
				continue
			}
			var boundPtr *model.ProviderModelBinding
			bindingID := ""
			if v.BindingID != nil {
				bindingID = *v.BindingID
				if b, ok := bindingByID[bindingID]; ok {
					bCopy := b
					boundPtr = &bCopy
				}
			}
			isOfficial := strings.EqualFold(v.VariantID, "official") || (boundPtr != nil && strings.EqualFold(boundPtr.Source, "official"))
			if !isOfficial {
				matchedBYOK = true
				if profile := resolveBYOKCompressionProfile(cfg, v, boundPtr, v.VariantID, bindingID); profile.WorkingLimit > 0 {
					return profile, nil, true
				}
			} else if fallbackOfficialBinding == nil && boundPtr != nil && tokenLimitsContextWindow(boundPtr.TokenLimits) > 0 {
				fallbackOfficialBinding = boundPtr
			}
		}

		for i := range cfg.ProviderModelBindings {
			b := &cfg.ProviderModelBindings[i]
			if matchesCandidate(c, b.BindingID) || matchesCandidate(c, b.ProviderModelID) || (b.CanonicalModelID != nil && matchesCandidate(c, *b.CanonicalModelID)) || matchesCandidate(c, b.DisplayName) {
				if !strings.EqualFold(b.Source, "official") {
					matchedBYOK = true
					if profile := resolveBYOKCompressionProfile(cfg, nil, b, "", b.BindingID); profile.WorkingLimit > 0 {
						return profile, nil, true
					}
				} else if fallbackOfficialBinding == nil && tokenLimitsContextWindow(b.TokenLimits) > 0 {
					bCopy := *b
					fallbackOfficialBinding = &bCopy
				}
			}
		}
	}
	return ModelContextProfile{}, fallbackOfficialBinding, matchedBYOK
}

func variantMatchesCandidate(c string, v *model.ModelRouteVariant) bool {
	for _, acc := range model.AcceptedIDs(*v) {
		if matchesCandidate(c, acc) {
			return true
		}
	}
	return matchesCandidate(c, v.VariantID) ||
		matchesCandidate(c, v.RuntimeModelID) ||
		matchesCandidate(c, v.CatalogModelID) ||
		matchesCandidate(c, v.DisplayName)
}

func resolveExplicitBYOKRouteProfile(cfg *model.AppConfig, route BYOKRouteRef) ModelContextProfile {
	variant := route.Variant
	binding := route.Binding
	if cfg != nil {
		if variant == nil && strings.TrimSpace(route.VariantID) != "" {
			for i := range cfg.ModelRouteVariants {
				if strings.EqualFold(cfg.ModelRouteVariants[i].VariantID, strings.TrimSpace(route.VariantID)) {
					vCopy := cfg.ModelRouteVariants[i]
					variant = &vCopy
					break
				}
			}
		}
		if binding == nil && strings.TrimSpace(route.BindingID) != "" {
			for i := range cfg.ProviderModelBindings {
				if strings.EqualFold(cfg.ProviderModelBindings[i].BindingID, strings.TrimSpace(route.BindingID)) {
					bCopy := cfg.ProviderModelBindings[i]
					binding = &bCopy
					break
				}
			}
		}
	}
	return resolveBYOKCompressionProfile(cfg, variant, binding, route.VariantID, route.BindingID)
}

func resolveBYOKCompressionProfile(
	cfg *model.AppConfig,
	variant *model.ModelRouteVariant,
	binding *model.ProviderModelBinding,
	variantID string,
	bindingID string,
) ModelContextProfile {
	var physicalLimit int64
	var outputLimit *int64
	var policy *model.ModelCompressionPolicy

	if binding != nil {
		physicalLimit = tokenLimitsContextWindow(binding.TokenLimits)
		outputLimit = tokenLimitsOutputWindow(binding.TokenLimits)
		if strings.TrimSpace(bindingID) == "" {
			bindingID = binding.BindingID
		}
		policy = binding.CompressionPolicy
	}
	if variant != nil && strings.TrimSpace(variantID) == "" {
		variantID = variant.VariantID
	}

	if cfg != nil {
		if assigned := findExactCompressionAssignment(cfg, model.CompressionTargetModelRoute, variantID); assigned != nil {
			policy = assigned
		} else if assigned := findExactCompressionAssignment(cfg, model.CompressionTargetProviderBinding, bindingID); assigned != nil {
			policy = assigned
		}
	}

	return resolvePolicyBounds(policy, physicalLimit, outputLimit, LimitKindCustomCompression)
}

func resolveOfficialProfile(
	cfg *model.AppConfig,
	physicalLimit int64,
	outputLimit *int64,
	catalogModel *model.OfficialCatalogModel,
	candidates []string,
) ModelContextProfile {
	var matchIDs []string
	if catalogModel != nil {
		matchIDs = append(matchIDs,
			catalogModel.CatalogModelID,
			catalogModel.RuntimeModelID,
			catalogModel.ProviderModelID,
			catalogModel.CanonicalModelID,
			catalogModel.BaseModelID,
		)
	}
	matchIDs = append(matchIDs, candidates...)

	if custom := findOfficialCompressionAssignment(cfg, matchIDs...); custom != nil {
		return resolvePolicyBounds(custom, physicalLimit, outputLimit, LimitKindCustomCompression)
	}
	if catalogModel != nil && catalogModel.CompressionPolicy != nil {
		return resolvePolicyBounds(catalogModel.CompressionPolicy, physicalLimit, outputLimit, LimitKindOfficialCompression)
	}
	// 仅同源目录能够确认官方模型没有压缩策略；绑定、身份仓和后缀只提供物理容量。
	return ModelContextProfile{
		WorkingLimitConfirmed: catalogModel != nil,
		WorkingLimit:          physicalLimit,
		PhysicalLimit:         physicalLimit,
		LimitKind:             LimitKindPhysical,
	}
}

func resolvePolicyBounds(policy *model.ModelCompressionPolicy, physicalLimit int64, outputLimit *int64, kind string) ModelContextProfile {
	if policy == nil || !policy.Enabled {
		if physicalLimit > 0 {
			return ModelContextProfile{
				WorkingLimitConfirmed: true,
				WorkingLimit:          physicalLimit,
				PhysicalLimit:         physicalLimit,
				LimitKind:             LimitKindPhysical,
			}
		}
		return ModelContextProfile{}
	}
	if physicalLimit > 0 {
		capLimit := physicalLimit
		if eff := model.ResolveEffectiveCompressionPolicy(policy, &capLimit, outputLimit); eff != nil && eff.MaxTokenLimit > 0 {
			return ModelContextProfile{
				WorkingLimitConfirmed: true,
				WorkingLimit:          eff.MaxTokenLimit,
				PhysicalLimit:         physicalLimit,
				CompressionThreshold:  eff.TokenThreshold,
				LimitKind:             kind,
			}
		}
		return ModelContextProfile{
			WorkingLimit:  physicalLimit,
			PhysicalLimit: physicalLimit,
			LimitKind:     LimitKindPhysical,
		}
	}
	if policy.MaxTokenLimit > 0 {
		threshold := min(max(policy.TokenThreshold, 0), policy.MaxTokenLimit)
		return ModelContextProfile{
			WorkingLimitConfirmed: true,
			WorkingLimit:          policy.MaxTokenLimit,
			CompressionThreshold:  threshold,
			LimitKind:             kind,
		}
	}
	return ModelContextProfile{}
}

func findExactCompressionAssignment(cfg *model.AppConfig, targetType, targetID string) *model.ModelCompressionPolicy {
	targetID = strings.TrimSpace(targetID)
	if cfg == nil || targetID == "" {
		return nil
	}
	for i := range cfg.CompressionPolicyAssignments {
		a := &cfg.CompressionPolicyAssignments[i]
		if a.TargetType == targetType && strings.EqualFold(strings.TrimSpace(a.TargetID), targetID) {
			p := a.Policy
			return &p
		}
	}
	return nil
}

func findOfficialCompressionAssignment(cfg *model.AppConfig, ids ...string) *model.ModelCompressionPolicy {
	if cfg == nil || len(cfg.CompressionPolicyAssignments) == 0 {
		return nil
	}
	var cleanIDs []string
	for _, raw := range ids {
		if s := strings.TrimSpace(raw); s != "" {
			cleanIDs = append(cleanIDs, s)
		}
	}
	if len(cleanIDs) == 0 {
		return nil
	}

	for tier, normalize := range []func(string) string{
		model.NormalizeModelID, model.ModelFamilyBase,
		func(id string) string { return model.ModelFamilyBase(model.StripContextWindowSuffix(id)) },
	} {
		for _, id := range cleanIDs {
			key := strings.ToLower(normalize(id))
			if tier != 0 && key == "" {
				continue
			}
			for _, a := range cfg.CompressionPolicyAssignments {
				if a.TargetType == model.CompressionTargetOfficialCatalog && strings.ToLower(normalize(a.TargetID)) == key {
					p := a.Policy
					return &p
				}
			}
		}
	}
	return nil
}

func officialCatalogContextLimit(m model.OfficialCatalogModel) int64 {
	if m.ContextWindow != nil && *m.ContextWindow > 0 {
		return *m.ContextWindow
	}
	if m.InputTokenLimit != nil && *m.InputTokenLimit > 0 {
		return *m.InputTokenLimit
	}
	if m.MaxTokens != nil && *m.MaxTokens > 0 {
		return *m.MaxTokens
	}
	return 0
}

func tokenLimitsContextWindow(limits model.ModelTokenLimits) int64 {
	if limits.ContextWindow != nil && *limits.ContextWindow > 0 {
		return *limits.ContextWindow
	}
	if limits.InputTokenLimit != nil && *limits.InputTokenLimit > 0 {
		return *limits.InputTokenLimit
	}
	return 0
}

func tokenLimitsOutputWindow(limits model.ModelTokenLimits) *int64 {
	if limits.OutputTokenLimit != nil && *limits.OutputTokenLimit > 0 {
		v := *limits.OutputTokenLimit
		return &v
	}
	return nil
}

// ResolveModelContextWindow 保持向后兼容签名，内部无数据源时返回 0（未知）。
func ResolveModelContextWindow(modelID string) int64 {
	return ResolveModelContextLimit([]string{modelID}, nil, nil)
}

func matchesCandidate(candidate, target string) bool {
	cNorm := strings.ToLower(model.NormalizeModelID(candidate))
	cStripped := strings.ToLower(model.StripContextWindowSuffix(model.NormalizeModelID(candidate)))
	t := strings.TrimSpace(target)
	if t == "" {
		return false
	}
	tNorm := strings.ToLower(model.NormalizeModelID(t))
	tStripped := strings.ToLower(model.StripContextWindowSuffix(model.NormalizeModelID(t)))
	return cNorm == tNorm || cNorm == tStripped || cStripped == tNorm || cStripped == tStripped
}

func resolveOfficialCandidateProfile(cfg *model.AppConfig, visibleModels, identityModels []model.OfficialCatalogModel, validCandidates []string, fallbackOfficialBinding *model.ProviderModelBinding) ModelContextProfile {
	if len(visibleModels) > 0 || len(identityModels) > 0 {
		for _, models := range [][]model.OfficialCatalogModel{visibleModels, identityModels} {
			for _, c := range validCandidates {
				for _, m := range models {
					if matchesCandidate(c, m.CatalogModelID) || matchesCandidate(c, m.RuntimeModelID) || matchesCandidate(c, m.ProviderModelID) ||
						matchesCandidate(c, m.CanonicalModelID) || matchesCandidate(c, m.BaseModelID) || matchesCandidate(c, m.DisplayName) {
						if physical := officialCatalogContextLimit(m); physical > 0 {
							mCopy := m
							return resolveOfficialProfile(cfg, physical, m.OutputTokenLimit, &mCopy, validCandidates)
						}
					}
				}
			}
		}
	}

	if fallbackOfficialBinding != nil {
		if physical := tokenLimitsContextWindow(fallbackOfficialBinding.TokenLimits); physical > 0 {
			return resolveOfficialProfile(cfg, physical, tokenLimitsOutputWindow(fallbackOfficialBinding.TokenLimits), nil, validCandidates)
		}
	}

	if reg := store.DefaultOfficialIdentityRegistry(); reg != nil {
		for _, c := range validCandidates {
			if physical := reg.ResolveModelContextWindow(c); physical > 0 {
				return resolveOfficialProfile(cfg, physical, nil, nil, validCandidates)
			}
		}
	}

	return ModelContextProfile{}
}
