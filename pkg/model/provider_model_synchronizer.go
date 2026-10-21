package model

import (
	"fmt"
	"sort"
	"strings"
)

// Provider ↔ Model 绑定与路由变体同步器。
//
// 1:1 对齐 Kotlin `core/model/.../domain/service/ProviderModelSynchronizer.kt`：
// 保存服务商时重建该服务商下的路由变体集合，保证 BYOK 模型可被
// 目录注入（CustomCatalogBuilder）与代理路由解析（RouteResolver）真实消费。
//
// 关键职责：
//   - 保留其它服务商的变体，剔除本服务商已删除绑定的变体；
//   - 按能力协商期望的推理档位集合，增量增删变体；
//   - 分配全局唯一的 variantId / catalogModelId / runtimeModelId。
//
// 本服务填补 Go 侧"ModelRouteVariants 只读不写"的空洞。

// 自定义模型 Runtime Model ID 槽位区间（1:1 对齐 ModelIdentity 常量）。
const (
	customRuntimeIDPrefix = "MODEL_PLACEHOLDER_M"
	customRuntimeIDStart  = 400
	customRuntimeIDEnd    = 600
)

// ProviderSyncResult 同步结果。
type ProviderSyncResult struct {
	ProviderModelBindings []ProviderModelBinding
	ModelRouteVariants    []ModelRouteVariant
}

// SynchronizeProviderModels 同步服务商与其选定绑定（1:1 对齐 Kotlin synchronize）。
func SynchronizeProviderModels(cfg *AppConfig, provider Provider, selectedBindings []ProviderModelBinding) (ProviderSyncResult, error) {
	currentBindings := make([]ProviderModelBinding, 0, len(cfg.ProviderModelBindings))
	for _, b := range cfg.ProviderModelBindings {
		if b.ProviderConfigID == provider.ID {
			currentBindings = append(currentBindings, b)
		}
	}
	currentBindingIDs := make(map[string]bool, len(currentBindings))
	for _, b := range currentBindings {
		currentBindingIDs[b.BindingID] = true
	}

	// 保留其它服务商的变体（本服务商的变体稍后整体重建）
	var retainedVariants []ModelRouteVariant
	for _, v := range cfg.ModelRouteVariants {
		if v.BindingID == nil || !currentBindingIDs[*v.BindingID] {
			retainedVariants = append(retainedVariants, v)
		}
	}

	occupiedRuntimeIDs := map[string]bool{}
	for _, v := range cfg.ModelRouteVariants {
		if v.BindingID == nil || !currentBindingIDs[*v.BindingID] {
			occupiedRuntimeIDs[EffectiveRuntimeModelID(v)] = true
		}
	}
	occupiedVariantIDs := make(map[string]bool, len(cfg.ModelRouteVariants))
	occupiedCatalogIDs := make(map[string]bool, len(cfg.ModelRouteVariants))
	for _, v := range cfg.ModelRouteVariants {
		occupiedVariantIDs[v.VariantID] = true
		occupiedCatalogIDs[v.CatalogModelID] = true
	}

	// 按 providerModelId 去重，保留首个
	selectedByProviderModelID := dedupeByProviderModelID(selectedBindings)

	// 预占被选中的存量绑定的 runtimeId，避免重建时槽位漂移
	selectedProviderModelIDs := make(map[string]bool, len(selectedByProviderModelID))
	for _, b := range selectedByProviderModelID {
		selectedProviderModelIDs[b.ProviderModelID] = true
	}
	for _, b := range currentBindings {
		if !selectedProviderModelIDs[b.ProviderModelID] {
			continue
		}
		for _, v := range cfg.ModelRouteVariants {
			if v.BindingID != nil && *v.BindingID == b.BindingID {
				occupiedRuntimeIDs[EffectiveRuntimeModelID(v)] = true
			}
		}
	}

	var synchronizedBindings []ProviderModelBinding
	synchronizedVariants := append([]ModelRouteVariant{}, retainedVariants...)

	for _, selected := range selectedByProviderModelID {
		var existingBinding *ProviderModelBinding
		for i := range currentBindings {
			if currentBindings[i].ProviderModelID == selected.ProviderModelID {
				existingBinding = &currentBindings[i]
				break
			}
		}

		var existingVariants []ModelRouteVariant
		if existingBinding != nil {
			for _, v := range cfg.ModelRouteVariants {
				if v.BindingID != nil && *v.BindingID == existingBinding.BindingID {
					existingVariants = append(existingVariants, v)
				}
			}
		}
		// 释放该绑定旧变体的 runtimeId，稍后按需重新分配
		for _, v := range existingVariants {
			delete(occupiedRuntimeIDs, EffectiveRuntimeModelID(v))
		}

		// 新绑定才需要主 runtimeId
		var primaryRuntimeID string
		if len(existingVariants) == 0 {
			id, err := resolveRuntimeModelID(
				provider.ID+"\x00"+selected.ProviderModelID,
				"",
				occupiedRuntimeIDs,
			)
			if err != nil {
				return ProviderSyncResult{}, err
			}
			primaryRuntimeID = id
		}

		bindingID := selected.BindingID
		if existingBinding != nil {
			bindingID = existingBinding.BindingID
		}
		syncBinding := selected
		syncBinding.BindingID = bindingID
		syncBinding.ProviderConfigID = provider.ID
		synchronizedBindings = append(synchronizedBindings, syncBinding)

		variants, err := synchronizeVariants(
			syncBinding, existingVariants, primaryRuntimeID,
			occupiedVariantIDs, occupiedCatalogIDs, occupiedRuntimeIDs,
		)
		if err != nil {
			return ProviderSyncResult{}, err
		}
		synchronizedVariants = append(synchronizedVariants, variants...)
	}

	// 其它服务商的绑定原样保留，本服务商的整体替换
	var bindings []ProviderModelBinding
	for _, b := range cfg.ProviderModelBindings {
		if b.ProviderConfigID != provider.ID {
			bindings = append(bindings, b)
		}
	}
	bindings = append(bindings, synchronizedBindings...)

	return ProviderSyncResult{
		ProviderModelBindings: bindings,
		ModelRouteVariants:    synchronizedVariants,
	}, nil
}

// synchronizeVariants 依据期望档位同步单绑定的变体集合。
func synchronizeVariants(
	binding ProviderModelBinding,
	existingVariants []ModelRouteVariant,
	primaryRuntimeID string,
	occupiedVariantIDs, occupiedCatalogIDs, occupiedRuntimeIDs map[string]bool,
) ([]ModelRouteVariant, error) {
	desired := desiredReasoningLevels(binding, existingVariants)

	// 无存量变体：按期望档位全量创建
	if len(existingVariants) == 0 {
		var out []ModelRouteVariant
		for idx, level := range desired {
			preferred := ""
			if idx == 0 {
				preferred = primaryRuntimeID
			}
			v, err := createVariant(binding, level, occupiedVariantIDs, occupiedCatalogIDs, occupiedRuntimeIDs, preferred)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	}

	// 有存量变体：保留仍被期望的，补齐新增档位
	desiredSet := make(map[string]bool, len(desired))
	for _, l := range desired {
		desiredSet[levelKeyOrEmpty(l)] = true
	}
	var retained []ModelRouteVariant
	for _, v := range existingVariants {
		key := ""
		if v.ReasoningProfile != nil && v.ReasoningProfile.Level != nil {
			key = levelKeyOrEmpty(v.ReasoningProfile.Level)
		}
		if desiredSet[key] {
			retained = append(retained, v)
		}
	}

	var out []ModelRouteVariant
	existingLevels := map[string]bool{}
	for _, v := range retained {
		key := ""
		if v.ReasoningProfile != nil && v.ReasoningProfile.Level != nil {
			key = levelKeyOrEmpty(v.ReasoningProfile.Level)
		}
		existingLevels[key] = true

		runtimeID, err := resolveRuntimeModelID(
			binding.BindingID+"\x00"+v.VariantID,
			EffectiveRuntimeModelID(v),
			occupiedRuntimeIDs,
		)
		if err != nil {
			return nil, err
		}
		occupiedRuntimeIDs[runtimeID] = true

		level := (*ReasoningLevel)(nil)
		if v.ReasoningProfile != nil {
			level = v.ReasoningProfile.Level
		}
		updated := v
		updated.BindingID = &binding.BindingID
		updated.RuntimeModelID = runtimeID
		updated.DisplayName = reasoningDisplayName(binding, level)
		updated.Kind = kindFor(level)
		updated.Enabled = binding.Enabled
		out = append(out, updated)
	}

	// 补齐期望但缺失的档位
	for _, level := range desired {
		if existingLevels[levelKeyOrEmpty(level)] {
			continue
		}
		v, err := createVariant(binding, level, occupiedVariantIDs, occupiedCatalogIDs, occupiedRuntimeIDs, "")
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// createVariant 创建单个路由变体。
func createVariant(
	binding ProviderModelBinding,
	level *ReasoningLevel,
	occupiedVariantIDs, occupiedCatalogIDs, occupiedRuntimeIDs map[string]bool,
	preferredRuntimeID string,
) (ModelRouteVariant, error) {
	variantID := createModelRouteVariantID(binding, occupiedVariantIDs, level)
	catalogModelID := createCatalogModelID(binding, occupiedCatalogIDs, level)

	runtimeID := strings.TrimSpace(preferredRuntimeID)
	if runtimeID == "" {
		id, err := allocateRuntimeModelID(occupiedRuntimeIDs)
		if err != nil {
			return ModelRouteVariant{}, err
		}
		runtimeID = id
	}
	occupiedRuntimeIDs[runtimeID] = true

	variant := ModelRouteVariant{
		VariantID:      variantID,
		BindingID:      &binding.BindingID,
		CatalogModelID: catalogModelID,
		RuntimeModelID: runtimeID,
		DisplayName:    reasoningDisplayName(binding, level),
		Kind:           kindFor(level),
		Enabled:        binding.Enabled,
	}
	if level != nil {
		src := IdentitySourceProviderCatalog()
		variant.ReasoningProfile = &ReasoningProfile{
			Level:  level,
			Source: src,
		}
	}
	return variant, nil
}

// IdentitySourceProviderCatalog 返回档位来源标识。
func IdentitySourceProviderCatalog() string { return "PROVIDER_CATALOG" }

// reasoningDisplayName 生成展示名（1:1 对齐 Kotlin reasoningDisplayName）。
func reasoningDisplayName(binding ProviderModelBinding, level *ReasoningLevel) string {
	base := strings.TrimSpace(binding.DisplayName)
	if base == "" {
		base = binding.ProviderModelID
	}
	if level == nil {
		return base
	}
	return fmt.Sprintf("%s (%s)", base, ReasoningLevelLabel(*level))
}

// ReasoningLevelLabel 返回档位的人类可读标签。
func ReasoningLevelLabel(level ReasoningLevel) string {
	switch level {
	case ReasoningLevelXHigh:
		return "Extra High"
	case ReasoningLevelOff:
		return "Off"
	default:
		return strings.ToUpper(string(level))
	}
}

// kindFor 按是否带档位决定变体类型。
func kindFor(level *ReasoningLevel) ModelVariantKind {
	if level == nil {
		return ModelVariantDirect
	}
	return ModelVariantReasoningVariant
}

// desiredReasoningLevels 依据能力协商期望档位集合
// （1:1 对齐 Kotlin desiredReasoningLevels 的优先级顺序）。
func desiredReasoningLevels(binding ProviderModelBinding, existingVariants []ModelRouteVariant) []*ReasoningLevel {
	reasoning := binding.Capabilities.Reasoning

	// 1. 能力表显式配置的档位优先（剔除 off）
	var configured []ReasoningLevel
	for raw := range reasoning.Levels {
		if level, ok := parseReasoningLevelKey(raw); ok && level != ReasoningLevelOff {
			configured = append(configured, level)
		}
	}
	if len(configured) == 0 {
		// 仅配置了 off 等被剔除项时，退化为"无档位直连"
		if len(reasoning.Levels) > 0 {
			return []*ReasoningLevel{nil}
		}
	}
	if len(configured) > 0 {
		sortReasoningLevels(configured)
		return toLevelPointers(configured)
	}

	// 2. 仅有思考预算：直连
	if reasoning.ThinkingBudget != nil || reasoning.MinThinkingBudget != nil {
		return []*ReasoningLevel{nil}
	}
	// 3. 明确不支持推理：直连
	if reasoning.Supported != nil && !*reasoning.Supported {
		return []*ReasoningLevel{nil}
	}
	// 4. 沿用存量变体的档位分布
	if len(existingVariants) > 0 {
		seen := map[string]bool{}
		var out []*ReasoningLevel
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
		return []*ReasoningLevel{nil}
	}
	// 6. 声明了档位表但不支持推理：直连
	if (reasoning.Supported != nil && !*reasoning.Supported) && len(reasoning.Levels) > 0 {
		return []*ReasoningLevel{nil}
	}
	// 7. 回退到协议默认档位
	return toLevelPointers(defaultReasoningLevels(bindingProtocolHint(binding)))
}

// bindingProtocolHint 目前 Go 的绑定不直接携带协议，默认按 Gemini 语义给出档位；
// 调用方（service 层）会用 Provider.Protocol 覆盖该默认值。
func bindingProtocolHint(_ ProviderModelBinding) ProviderProtocol {
	return ProtocolGeminiGenerateContent
}

// defaultReasoningLevels 协议默认档位（1:1 对齐 ReasoningMappingSupport.defaultLevels）。
func defaultReasoningLevels(protocol ProviderProtocol) []ReasoningLevel {
	switch protocol {
	case ProtocolGeminiGenerateContent:
		return []ReasoningLevel{ReasoningLevelLow, ReasoningLevelMedium, ReasoningLevelHigh}
	case ProtocolAnthropicMessages:
		return []ReasoningLevel{
			ReasoningLevelLow, ReasoningLevelMedium, ReasoningLevelHigh,
			ReasoningLevelXHigh, ReasoningLevelMax, ReasoningLevelAdaptive,
		}
	default:
		return []ReasoningLevel{
			ReasoningLevelLow, ReasoningLevelMedium, ReasoningLevelHigh,
			ReasoningLevelXHigh, ReasoningLevelMax,
		}
	}
}

// sortReasoningLevels 按 CMP REASONING_LEVEL_PRIORITY 排序。
func sortReasoningLevels(levels []ReasoningLevel) {
	priority := map[ReasoningLevel]int{
		ReasoningLevelHigh:     0,
		ReasoningLevelMedium:   1,
		ReasoningLevelLow:      2,
		ReasoningLevelXHigh:    3,
		ReasoningLevelMax:      4,
		ReasoningLevelAdaptive: 5,
		ReasoningLevelAuto:     6,
		ReasoningLevelOff:      7,
	}
	sort.SliceStable(levels, func(i, j int) bool {
		return priority[levels[i]] < priority[levels[j]]
	})
}

func toLevelPointers(levels []ReasoningLevel) []*ReasoningLevel {
	out := make([]*ReasoningLevel, 0, len(levels))
	for i := range levels {
		lv := levels[i]
		out = append(out, &lv)
	}
	return out
}

// parseReasoningLevelKey 解析能力表 key 为档位。
func parseReasoningLevelKey(raw string) (ReasoningLevel, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "off":
		return ReasoningLevelOff, true
	case "low":
		return ReasoningLevelLow, true
	case "medium":
		return ReasoningLevelMedium, true
	case "high":
		return ReasoningLevelHigh, true
	case "x_high", "xhigh":
		return ReasoningLevelXHigh, true
	case "max":
		return ReasoningLevelMax, true
	case "adaptive":
		return ReasoningLevelAdaptive, true
	case "auto":
		return ReasoningLevelAuto, true
	}
	return "", false
}

// levelKeyOrEmpty 档位的稳定键（与 parseReasoningLevelKey 对称）。
func levelKeyOrEmpty(level *ReasoningLevel) string {
	if level == nil {
		return ""
	}
	if *level == ReasoningLevelXHigh {
		return "x_high"
	}
	return string(*level)
}

// reasoningSlug 档位在 ID 中的短横线形式。
func reasoningSlug(level ReasoningLevel) string {
	if level == ReasoningLevelXHigh {
		return "x-high"
	}
	return string(level)
}

func dedupeByProviderModelID(bindings []ProviderModelBinding) []ProviderModelBinding {
	seen := map[string]bool{}
	var out []ProviderModelBinding
	for _, b := range bindings {
		if seen[b.ProviderModelID] {
			continue
		}
		seen[b.ProviderModelID] = true
		out = append(out, b)
	}
	return out
}

// createModelRouteVariantID 分配唯一变体 ID（1:1 对齐 ModelIdentity.createModelRouteVariantId）。
func createModelRouteVariantID(binding ProviderModelBinding, occupied map[string]bool, level *ReasoningLevel) string {
	levelSuffix := ""
	if level != nil {
		levelSuffix = "-" + reasoningSlug(*level)
	}
	return reserveUnique("variant-"+stableHash(binding.BindingID)+levelSuffix, occupied)
}

// createCatalogModelID 分配唯一目录模型 ID（1:1 对齐 ModelIdentity.createCatalogModelId）。
func createCatalogModelID(binding ProviderModelBinding, occupied map[string]bool, level *ReasoningLevel) string {
	readable := slugify(binding.ProviderModelID)
	if readable == "" {
		readable = "model"
	}
	levelSuffix := ""
	if level != nil {
		levelSuffix = "-" + reasoningSlug(*level)
	}
	seed := binding.ProviderConfigID + "\x00" + binding.ProviderModelID
	return reserveUnique("byok-"+readable+"-"+stableHash(seed)+levelSuffix, occupied)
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

// resolveRuntimeModelID 解析运行期模型 ID（1:1 对齐 ModelIdentity.resolveRuntimeModelId）。
func resolveRuntimeModelID(seed, configured string, occupied map[string]bool) (string, error) {
	candidate := strings.TrimSpace(configured)
	if candidate == "" {
		candidate = hashedRuntimeModelID(seed)
	}
	if !occupied[candidate] {
		occupied[candidate] = true
		return candidate, nil
	}
	return allocateRuntimeModelID(occupied)
}

// hashedRuntimeModelID 基于 FNV-1a 的槽位化 ID。
func hashedRuntimeModelID(seed string) string {
	slotCount := uint32(customRuntimeIDEnd - customRuntimeIDStart)
	slot := customRuntimeIDStart + int(fnv1a(seed)%slotCount)
	return fmt.Sprintf("%s%d", customRuntimeIDPrefix, slot)
}

// allocateRuntimeModelID 顺序分配空闲槽位（1:1 对齐 ModelIdentity.allocateRuntimeModelId）。
func allocateRuntimeModelID(occupied map[string]bool) (string, error) {
	for slot := customRuntimeIDStart; slot < customRuntimeIDEnd; slot++ {
		candidate := fmt.Sprintf("%s%d", customRuntimeIDPrefix, slot)
		if !occupied[candidate] {
			occupied[candidate] = true
			return candidate, nil
		}
	}
	return "", fmt.Errorf("自定义模型 Runtime Model ID 槽位已耗尽")
}

// stableHash 稳定 8 位十六进制摘要（1:1 对齐 ModelIdentity.stableHash）。
func stableHash(value string) string {
	return fmt.Sprintf("%08x", fnv1a(value))
}

// fnv1a 计算 FNV-1a 32 位散列（1:1 对齐 ModelIdentity.fnv1a）。
func fnv1a(value string) uint32 {
	const (
		offset32 = 2166136261
		prime32  = 16777619
	)
	hash := uint32(offset32)
	for i := 0; i < len(value); i++ {
		hash = (hash ^ uint32(value[i])) * prime32
	}
	return hash
}
