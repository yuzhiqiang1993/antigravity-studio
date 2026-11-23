package proxy

import (
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// ResolveModelContextLimit 按动态优先级从真实数据源解析模型上下文工作上限（方案 A 主口径）：
// 1. 用户自定义压缩策略（max_token_limit，受模型物理窗口与保留输出上限约束）
// 2. 官方模型目录中的检查点工作上限（CASCADE_USE_EXPERIMENT_CHECKPOINTER.max_token_limit）
// 3. 模型真实物理上下文窗口（BYOK TokenLimits -> OfficialCatalog MaxTokens/ContextWindow -> 身份注册表）
// 4. 所有真实数据源均无记录时返回 0（未知），严禁硬编码或编造假数据。
func ResolveModelContextLimit(
	modelCandidates []string,
	cfg *model.AppConfig,
	probe *catalog.Probe,
	byokRoutes ...*BYOKRoute,
) int64 {
	return ResolveModelContextProfile(modelCandidates, cfg, probe, byokRoutes...).WorkingLimit
}

// ResolveModelContextProfile 按动态优先级解析方案 A 完整上下文画像（WorkingLimit / PhysicalLimit / CompressionThreshold / LimitKind）。
func ResolveModelContextProfile(
	modelCandidates []string,
	cfg *model.AppConfig,
	probe *catalog.Probe,
	byokRoutes ...*BYOKRoute,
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
	byokRoutes ...*BYOKRoute,
) ModelContextProfile {
	// 1. 优先查当次请求明确命中的 BYOKRoute.Binding；
	// 若明确走了 BYOK 路由但绑定自身未声明或未探测出上限（且未启用自定义压缩线），不得串读官方同名模型。
	hasExplicitBYOK := false
	for _, route := range byokRoutes {
		if route == nil {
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

	// 2. Pass 1：查本地 BYOK 配置变体与绑定（确保自定义的 BYOK 模型不会误穿到官方目录）
	var fallbackOfficialBinding *model.ProviderModelBinding
	if cfg != nil {
		bindingByID := make(map[string]model.ProviderModelBinding, len(cfg.ProviderModelBindings))
		for _, b := range cfg.ProviderModelBindings {
			if b.BindingID != "" {
				bindingByID[b.BindingID] = b
			}
		}

		matchedBYOK := false
		for _, c := range validCandidates {
			for i := range cfg.ModelRouteVariants {
				v := &cfg.ModelRouteVariants[i]
				variantMatched := false
				for _, acc := range model.AcceptedIDs(*v) {
					if matchesCandidate(c, acc) {
						variantMatched = true
						break
					}
				}
				if !variantMatched && (matchesCandidate(c, v.VariantID) || matchesCandidate(c, v.RuntimeModelID) || matchesCandidate(c, v.CatalogModelID) || matchesCandidate(c, v.DisplayName)) {
					variantMatched = true
				}
				if !variantMatched {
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
						return profile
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
							return profile
						}
					} else if fallbackOfficialBinding == nil && tokenLimitsContextWindow(b.TokenLimits) > 0 {
						bCopy := *b
						fallbackOfficialBinding = &bCopy
					}
				}
			}
		}
		if matchedBYOK {
			return ModelContextProfile{}
		}
	}

	return resolveOfficialCandidateProfile(cfg, visibleModels, identityModels, validCandidates, fallbackOfficialBinding)
}

func resolveExplicitBYOKRouteProfile(cfg *model.AppConfig, route *BYOKRoute) ModelContextProfile {
	if route == nil {
		return ModelContextProfile{}
	}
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
	return resolvePolicyBounds(nil, physicalLimit, outputLimit, LimitKindPhysical)
}

func resolvePolicyBounds(policy *model.ModelCompressionPolicy, physicalLimit int64, outputLimit *int64, kind string) ModelContextProfile {
	if policy == nil || !policy.Enabled {
		if physicalLimit > 0 {
			return ModelContextProfile{
				WorkingLimit:  physicalLimit,
				PhysicalLimit: physicalLimit,
				LimitKind:     LimitKindPhysical,
			}
		}
		return ModelContextProfile{}
	}
	if physicalLimit > 0 {
		capLimit := physicalLimit
		if eff := model.ResolveEffectiveCompressionPolicy(policy, &capLimit, outputLimit); eff != nil && eff.MaxTokenLimit > 0 {
			return ModelContextProfile{
				WorkingLimit:         eff.MaxTokenLimit,
				PhysicalLimit:        physicalLimit,
				CompressionThreshold: eff.TokenThreshold,
				LimitKind:            kind,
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
			WorkingLimit:         policy.MaxTokenLimit,
			CompressionThreshold: threshold,
			LimitKind:            kind,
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

	// 精确 ID 优先，其次同族，最后才剥离上下文后缀并按族匹配。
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
// 实际调用应使用 Server.ResolveModelContextLimit 或 ResolveModelContextLimit 并传入真实数据源。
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
	// 3. Pass 2：查真实官方模型目录快照 (OfficialCatalogProbe：可见模型与完整身份模型)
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

	// 3.5. Pass 2.5：若存在官方 source 的本地绑定兜底且目录暂无条目，仍应用官方压缩策略解析
	if fallbackOfficialBinding != nil {
		if physical := tokenLimitsContextWindow(fallbackOfficialBinding.TokenLimits); physical > 0 {
			return resolveOfficialProfile(cfg, physical, tokenLimitsOutputWindow(fallbackOfficialBinding.TokenLimits), nil, validCandidates)
		}
	}

	// 4. Pass 3：从运行时动态身份注册表解析官方占位符、别名或显式容量标签（例如 [1m]）
	if reg := store.DefaultOfficialIdentityRegistry(); reg != nil {
		for _, c := range validCandidates {
			if physical := reg.ResolveModelContextWindow(c); physical > 0 {
				return resolveOfficialProfile(cfg, physical, nil, nil, validCandidates)
			}
		}
	}

	return ModelContextProfile{}

}
