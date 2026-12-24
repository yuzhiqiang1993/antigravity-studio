package catalog

import (
	"fmt"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ProviderSyncResult 是替换指定服务商绑定和变体后的完整列表。
type ProviderSyncResult struct {
	ProviderModelBindings   []model.ProviderModelBinding
	ModelRouteVariants      []model.ModelRouteVariant
	CustomRuntimeModelSlots map[string]model.CustomRuntimeModelSlot
}

// SynchronizeProviderModels 根据配置快照、所选绑定和已知的官方占用集计算新列表，不修改输入。
func SynchronizeProviderModels(
	cfg *model.AppConfig,
	provider model.Provider,
	selectedBindings []model.ProviderModelBinding,
	officialOccupiedOpt ...map[string]bool,
) (ProviderSyncResult, error) {
	var currentBindings, bindings []model.ProviderModelBinding
	currentBindingIDs := make(map[string]bool)
	for _, b := range cfg.ProviderModelBindings {
		if b.ProviderConfigID == provider.ID {
			currentBindings = append(currentBindings, b)
			currentBindingIDs[b.BindingID] = true
		} else {
			bindings = append(bindings, b)
		}
	}

	variantsByBinding := make(map[string][]model.ModelRouteVariant)
	synchronizedVariants := []model.ModelRouteVariant{}
	runtimeSlots := model.NewCustomRuntimeModelAllocator(cfg, officialOccupiedOpt...)
	occupiedVariantIDs := make(map[string]bool, len(cfg.ModelRouteVariants))
	occupiedCatalogIDs := make(map[string]bool, len(cfg.ModelRouteVariants))
	for _, v := range cfg.ModelRouteVariants {
		occupiedVariantIDs[v.VariantID] = true
		occupiedCatalogIDs[v.CatalogModelID] = true
		if v.BindingID != nil && currentBindingIDs[*v.BindingID] {
			variantsByBinding[*v.BindingID] = append(variantsByBinding[*v.BindingID], v)
			continue
		}
		synchronizedVariants = append(synchronizedVariants, v)
	}

	selectedBindings = dedupeByProviderModelID(selectedBindings)

	for _, selected := range selectedBindings {
		var existingVariants []model.ModelRouteVariant
		for _, current := range currentBindings {
			if current.ProviderModelID == selected.ProviderModelID {
				selected.BindingID = current.BindingID
				existingVariants = variantsByBinding[current.BindingID]
				break
			}
		}
		selected.ProviderConfigID = provider.ID
		if selected.ShowFast && !selected.CanOfferFast(provider.Protocol) {
			return ProviderSyncResult{}, fmt.Errorf("模型 %q 的 Fast 版本仅适用于 OpenAI Chat 或 Responses 协议的 GPT 对话模型", selected.ProviderModelID)
		}
		bindings = append(bindings, selected)

		variants, err := synchronizeVariants(
			provider.Protocol, selected, existingVariants,
			occupiedVariantIDs, occupiedCatalogIDs, runtimeSlots,
		)
		if err != nil {
			return ProviderSyncResult{}, err
		}
		synchronizedVariants = append(synchronizedVariants, variants...)
	}

	return ProviderSyncResult{
		ProviderModelBindings:   bindings,
		ModelRouteVariants:      synchronizedVariants,
		CustomRuntimeModelSlots: runtimeSlots.Slots,
	}, nil
}

// synchronizeVariants 依据期望档位同步单绑定的变体集合。
func synchronizeVariants(
	protocol model.ProviderProtocol,
	binding model.ProviderModelBinding,
	existingVariants []model.ModelRouteVariant,
	occupiedVariantIDs, occupiedCatalogIDs map[string]bool,
	runtimeSlots *model.CustomRuntimeModelAllocator,
) ([]model.ModelRouteVariant, error) {
	desired := desiredReasoningLevels(protocol, binding, existingVariants)

	var out []model.ModelRouteVariant
	// 普通版始终优先。每个速度组独立保留其原有 ID、顺序和推理配置。
	for _, fast := range []bool{false, true} {
		if fast && !binding.ShowFast {
			continue
		}
		missing := make(map[string]bool, len(desired))
		for _, level := range desired {
			missing[levelKeyOrEmpty(level)] = true
		}
		for _, v := range existingVariants {
			if v.Fast != fast {
				continue
			}
			var level *model.ReasoningLevel
			if v.ReasoningProfile != nil {
				level = v.ReasoningProfile.Level
			}
			key := levelKeyOrEmpty(level)
			if !missing[key] {
				continue
			}
			delete(missing, key)
			v.BindingID = &binding.BindingID
			if level != nil && *level == model.ReasoningLevelXHigh {
				if next, ok := model.MigrateLegacyXHighCatalogID(v.CatalogModelID); ok && !occupiedCatalogIDs[next] {
					v.CatalogModelID = next
					occupiedCatalogIDs[next] = true
				}
			}
			v.DisplayName = reasoningDisplayName(binding, level, fast)
			v.Kind = kindFor(level)
			v.Enabled = binding.Enabled
			runtimeID, err := runtimeSlots.Assign(binding, v, binding.BindingID+"\x00"+v.VariantID)
			if err != nil {
				return nil, err
			}
			v.RuntimeModelID = runtimeID
			out = append(out, v)
		}
		for _, level := range desired {
			if !missing[levelKeyOrEmpty(level)] {
				continue
			}
			seed := ""
			if len(existingVariants) == 0 && len(out) == 0 {
				seed = binding.ProviderConfigID + "\x00" + binding.ProviderModelID
			}
			v, err := createVariant(binding, level, fast, occupiedVariantIDs, occupiedCatalogIDs, runtimeSlots, seed)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
	}
	return out, nil
}

// createVariant 创建单个路由变体。
func createVariant(
	binding model.ProviderModelBinding,
	level *model.ReasoningLevel,
	fast bool,
	occupiedVariantIDs, occupiedCatalogIDs map[string]bool,
	runtimeSlots *model.CustomRuntimeModelAllocator,
	seed string,
) (model.ModelRouteVariant, error) {
	// 推理后缀必须位于 ID 末尾，宿主据此前缀将普通版和 Fast 分成两组。
	suffix := ""
	if fast {
		suffix = "-fast"
	}
	if level != nil {
		suffix += "-" + reasoningSlug(*level)
	}
	variantID := reserveUnique("variant-"+stableHash(binding.BindingID)+suffix, occupiedVariantIDs)
	catalogModelID := createCatalogModelID(binding, occupiedCatalogIDs, suffix)

	variant := model.ModelRouteVariant{
		VariantID:      variantID,
		BindingID:      &binding.BindingID,
		CatalogModelID: catalogModelID,
		DisplayName:    reasoningDisplayName(binding, level, fast),
		Fast:           fast,
		Kind:           kindFor(level),
		Enabled:        binding.Enabled,
	}
	if level != nil {
		variant.ReasoningProfile = &model.ReasoningProfile{
			Level:  level,
			Source: identitySourceProviderCatalog,
		}
	}
	runtimeID, err := runtimeSlots.Assign(binding, variant, seed)
	if err != nil {
		return model.ModelRouteVariant{}, err
	}
	variant.RuntimeModelID = runtimeID
	return variant, nil
}

const identitySourceProviderCatalog = "PROVIDER_CATALOG"

// reasoningDisplayName 生成展示名。
func reasoningDisplayName(binding model.ProviderModelBinding, level *model.ReasoningLevel, fast bool) string {
	base := strings.TrimSpace(binding.EffectiveDisplayName())
	if fast {
		base += " Fast"
	}
	if level == nil {
		return base
	}
	return fmt.Sprintf("%s (%s)", base, model.ReasoningLevelLabel(*level))
}

// kindFor 按是否带档位决定变体类型。
func kindFor(level *model.ReasoningLevel) model.ModelVariantKind {
	if level == nil {
		return model.ModelVariantDirect
	}
	return model.ModelVariantReasoningVariant
}

// desiredReasoningLevels 依据能力协商期望档位集合。
func desiredReasoningLevels(protocol model.ProviderProtocol, binding model.ProviderModelBinding, existingVariants []model.ModelRouteVariant) []*model.ReasoningLevel {
	reasoning := binding.Capabilities.Reasoning

	// 1. 能力表显式配置的档位优先（剔除 off）
	var configured []model.ReasoningLevel
	seenLevels := make(map[model.ReasoningLevel]bool)
	for raw := range reasoning.Levels {
		if level, ok := model.ParseReasoningLevelKey(raw); ok && level != model.ReasoningLevelOff && !seenLevels[level] {
			configured = append(configured, level)
			seenLevels[level] = true
		}
	}
	if len(configured) == 0 {
		// 仅配置了 off 等被剔除项时，退化为"无档位直连"
		if len(reasoning.Levels) > 0 {
			return []*model.ReasoningLevel{nil}
		}
	}
	if len(configured) > 0 {
		sortReasoningLevels(configured)
		return toLevelPointers(configured)
	}

	// 2. 仅有思考预算：直连
	if reasoning.ThinkingBudget != nil || reasoning.MinThinkingBudget != nil {
		return []*model.ReasoningLevel{nil}
	}
	// 3. 明确不支持推理：直连
	if reasoning.Supported != nil && !*reasoning.Supported {
		return []*model.ReasoningLevel{nil}
	}
	// 4. 沿用存量变体的档位分布
	if len(existingVariants) > 0 {
		seen := map[string]bool{}
		var out []*model.ReasoningLevel
		for _, v := range existingVariants {
			if v.ReasoningProfile == nil || v.ReasoningProfile.Level == nil {
				if !seen[""] {
					seen[""] = true
					out = append(out, nil)
				}
				continue
			}
			lv := *v.ReasoningProfile.Level
			if !seen[string(lv)] {
				seen[string(lv)] = true
				out = append(out, &lv)
			}
		}
		return out
	}
	// 5. 完全未声明推理能力：直连
	if reasoning.Supported == nil && len(reasoning.Levels) == 0 {
		return []*model.ReasoningLevel{nil}
	}
	// 6. 声明了档位表但不支持推理：直连
	if (reasoning.Supported != nil && !*reasoning.Supported) && len(reasoning.Levels) > 0 {
		return []*model.ReasoningLevel{nil}
	}
	// 7. 回退到协议默认档位
	return toLevelPointers(defaultReasoningLevels(protocol))
}

// defaultReasoningLevels 协议默认档位（1:1 对齐 ReasoningMappingSupport.defaultLevels）。
func defaultReasoningLevels(protocol model.ProviderProtocol) []model.ReasoningLevel {
	switch protocol {
	case model.ProtocolGeminiGenerateContent:
		return []model.ReasoningLevel{model.ReasoningLevelLow, model.ReasoningLevelMedium, model.ReasoningLevelHigh}
	case model.ProtocolAnthropicMessages:
		return []model.ReasoningLevel{
			model.ReasoningLevelLow, model.ReasoningLevelMedium, model.ReasoningLevelHigh,
			model.ReasoningLevelXHigh, model.ReasoningLevelMax, model.ReasoningLevelAdaptive,
		}
	default:
		return []model.ReasoningLevel{
			model.ReasoningLevelLow, model.ReasoningLevelMedium, model.ReasoningLevelHigh,
			model.ReasoningLevelXHigh, model.ReasoningLevelMax,
		}
	}
}

// sortReasoningLevels 按 ReasoningLevelPriority 排序。
func sortReasoningLevels(levels []model.ReasoningLevel) {
	slices.SortStableFunc(levels, func(a, b model.ReasoningLevel) int {
		left, _ := model.ReasoningLevelPriority(a)
		right, _ := model.ReasoningLevelPriority(b)
		return left - right
	})
}

func toLevelPointers(levels []model.ReasoningLevel) []*model.ReasoningLevel {
	out := make([]*model.ReasoningLevel, 0, len(levels))
	for i := range levels {
		lv := levels[i]
		out = append(out, &lv)
	}
	return out
}

// levelKeyOrEmpty 档位的稳定键（与 model.ParseReasoningLevelKey 对称）。
func levelKeyOrEmpty(level *model.ReasoningLevel) string {
	if level == nil {
		return ""
	}
	if *level == model.ReasoningLevelXHigh {
		return "x_high"
	}
	return string(*level)
}

// reasoningSlug 档位在 ID 中的后缀形式（x_high 对齐官方目录的 xhigh）。
func reasoningSlug(level model.ReasoningLevel) string {
	if level == model.ReasoningLevelXHigh {
		return "xhigh"
	}
	return string(level)
}

func dedupeByProviderModelID(bindings []model.ProviderModelBinding) []model.ProviderModelBinding {
	seen := map[string]bool{}
	var out []model.ProviderModelBinding
	for _, b := range bindings {
		if seen[b.ProviderModelID] {
			continue
		}
		seen[b.ProviderModelID] = true
		out = append(out, b)
	}
	return out
}

// createCatalogModelID 分配唯一目录模型 ID（1:1 对齐 ModelIdentity.createCatalogModelId）。
func createCatalogModelID(binding model.ProviderModelBinding, occupied map[string]bool, suffix string) string {
	readable := slugify(binding.ProviderModelID)
	if readable == "" {
		readable = "model"
	}
	seed := binding.ProviderConfigID + "\x00" + binding.ProviderModelID
	return reserveUnique("byok-"+readable+"-"+stableHash(seed)+suffix, occupied)
}

// slugify 把模型 ID 规约为小写短横线形式。
func slugify(value string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(value) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevDash = false
		default:
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

// reserveUnique 唯一化命名（1:1 对齐 ModelIdentity.reserveUnique）。
func reserveUnique(base string, occupied map[string]bool) string {
	candidate := base
	suffix := 1
	for occupied[candidate] {
		candidate = fmt.Sprintf("%s-%d", base, suffix)
		suffix++
	}
	occupied[candidate] = true
	return candidate
}

// stableHash 稳定 8 位十六进制摘要（1:1 对齐 ModelIdentity.stableHash）。
func stableHash(value string) string {
	return fmt.Sprintf("%08x", model.FNV1a32(value))
}
