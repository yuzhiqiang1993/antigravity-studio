package byok

import (
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// BYOKRoute 解析后的自备模型（BYOK）执行路由
type BYOKRoute struct {
	VariantID        string
	BindingID        string
	ProviderModelID  string
	CanonicalModelID string
	DisplayName      string
	Provider         model.Provider

	// Variant / Binding 携带完整路由上下文，供 ResolveExecution
	// 进一步解析推理映射与参数覆盖。
	Variant *model.ModelRouteVariant
	Binding *model.ProviderModelBinding
}

// ResolveBYOKRouteWithIntent 在解析时额外考虑生图意图：
// wantsImageOutput 为 true 时，未命中任何显式变体可重定向到已配置的 BYOK 生图模型。
func ResolveBYOKRouteWithIntent(
	cfg model.AppConfig,
	requestedModelID string,
	wantsImageOutput bool,
	officialOccupiedOpt ...map[string]bool,
) (*BYOKRoute, bool) {
	if requestedModelID == "" || len(cfg.ModelRouteVariants) == 0 || len(cfg.ProviderModelBindings) == 0 || len(cfg.Providers) == 0 {
		return nil, false
	}

	index := routeIndex{
		variants:   cfg.ModelRouteVariants,
		bindings:   make(map[string]*model.ProviderModelBinding, len(cfg.ProviderModelBindings)),
		providers:  make(map[string]*model.Provider, len(cfg.Providers)),
		runtimeIDs: model.ResolveEffectiveRuntimeModelIDs(&cfg, officialOccupiedOpt...),
	}
	for i := range cfg.ProviderModelBindings {
		binding := &cfg.ProviderModelBindings[i]
		index.bindings[binding.BindingID] = binding
	}
	for i := range cfg.Providers {
		provider := &cfg.Providers[i]
		index.providers[provider.ID] = provider
	}

	normalized := model.NormalizeModelID(requestedModelID)
	stripped := model.StripContextWindowSuffix(normalized)
	_, reserved := cfg.CustomRuntimeModelSlots[stripped]
	if matched := index.explicitVariant(normalized, stripped, reserved); matched != nil {
		if !matched.Enabled {
			return nil, false
		}
		if matched.Kind == model.ModelVariantTiered {
			matched = index.tierMember(matched, model.CatalogFamilyBase(*matched))
		}
		return index.buildRoute(matched)
	}

	// 已发放的槽位或分层请求不得回退到其他生图模型。
	if reserved {
		return nil, false
	}
	for _, id := range []string{normalized, stripped} {
		if family, ok := strings.CutSuffix(id, "-tiered"); ok {
			return index.buildRoute(index.tierMember(nil, family))
		}
	}
	if wantsImageOutput || IsOfficialImageModelID(normalized) {
		return index.buildRoute(index.imageVariant())
	}
	return nil, false
}

// routeIndex 仅在本次解析中引用配置。返回的路由仍持有变体与绑定的值副本。
type routeIndex struct {
	variants   []model.ModelRouteVariant
	bindings   map[string]*model.ProviderModelBinding
	providers  map[string]*model.Provider
	runtimeIDs map[string]string
}

func (r *routeIndex) explicitVariant(normalized, stripped string, reserved bool) *model.ModelRouteVariant {
	for i, candidate := range r.variants {
		runtimeID := r.runtimeIDs[candidate.VariantID]
		if reserved && runtimeID != stripped {
			continue
		}
		if candidate.Kind != model.ModelVariantTiered {
			if runtimeID == "" {
				continue
			}
			candidate.RuntimeModelID = runtimeID
		}
		for _, accepted := range model.AcceptedIDs(candidate) {
			if accepted == normalized || accepted == stripped {
				return &r.variants[i]
			}
		}
	}
	return nil
}

// 显式成员列表只从列出的变体中选择。没有列表或使用合成的 -tiered 请求时才按族名匹配。
func (r *routeIndex) tierMember(parent *model.ModelRouteVariant, family string) *model.ModelRouteVariant {
	var candidates []*model.ModelRouteVariant
	for i := range r.variants {
		v := &r.variants[i]
		if parent != nil && v.VariantID == parent.VariantID {
			continue
		}
		if parent != nil && len(parent.TierMemberVariantIDs) > 0 {
			if !slices.Contains(parent.TierMemberVariantIDs, v.VariantID) {
				continue
			}
		} else if model.CatalogFamilyBase(*v) != family {
			continue
		}
		if r.activeBinding(v) != nil {
			candidates = append(candidates, v)
		}
	}
	return preferredVariant(candidates)
}

func (r *routeIndex) imageVariant() *model.ModelRouteVariant {
	for i := range r.variants {
		v := &r.variants[i]
		if v.Fast {
			continue
		}
		binding := r.activeBinding(v)
		if binding != nil && (slices.Contains(binding.Capabilities.Roles, model.ModelRoleImageGeneration) ||
			slices.Contains(binding.Capabilities.OutputModalities, model.ModelModalityImage)) {
			return v
		}
	}
	return nil
}

func (r *routeIndex) activeBinding(v *model.ModelRouteVariant) *model.ProviderModelBinding {
	if v == nil || !v.Enabled || v.Kind == model.ModelVariantTiered || v.BindingID == nil || r.runtimeIDs[v.VariantID] == "" {
		return nil
	}
	binding := r.bindings[*v.BindingID]
	if binding == nil || !binding.Enabled {
		return nil
	}
	if provider := r.providers[binding.ProviderConfigID]; provider == nil || !provider.Enabled {
		return nil
	}
	return binding
}

// preferredVariant 按推理档位优先级优选候选。
func preferredVariant(candidates []*model.ModelRouteVariant) *model.ModelRouteVariant {
	if len(candidates) == 0 {
		return nil
	}
	best, bestRank := candidates[0], -1
	for _, candidate := range candidates {
		profile := candidate.ReasoningProfile
		if profile == nil || profile.Level == nil {
			continue
		}
		rank, known := model.ReasoningLevelPriority(*profile.Level)
		if known && (bestRank < 0 || rank < bestRank) {
			best, bestRank = candidate, rank
			if rank == 0 {
				break
			}
		}
	}
	return best
}

func (r *routeIndex) buildRoute(selected *model.ModelRouteVariant) (*BYOKRoute, bool) {
	active := r.activeBinding(selected)
	if active == nil {
		return nil, false
	}
	variant := *selected
	variant.RuntimeModelID = r.runtimeIDs[variant.VariantID]
	binding := *active
	provider := *r.providers[binding.ProviderConfigID]
	if variant.Fast && (!binding.ShowFast || !binding.CanOfferFast(provider.Protocol)) {
		return nil, false
	}

	canonical := ""
	if binding.CanonicalModelID != nil {
		canonical = *binding.CanonicalModelID
	}

	display := variant.DisplayName
	if display == "" {
		display = binding.DisplayName
	}

	return &BYOKRoute{
		VariantID:        variant.VariantID,
		BindingID:        binding.BindingID,
		ProviderModelID:  binding.ProviderModelID,
		CanonicalModelID: canonical,
		DisplayName:      display,
		Provider:         provider,
		Variant:          &variant,
		Binding:          &binding,
	}, true
}
