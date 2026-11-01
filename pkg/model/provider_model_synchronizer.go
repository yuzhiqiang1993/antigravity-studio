package model

import (
	"fmt"
	"sort"
	"strconv"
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

// 自定义模型 Runtime Model ID 槽位规则：
//   - 宿主客户端 Protobuf Model 枚举预定义了连续占位符 MODEL_PLACEHOLDER_M0..MODEL_PLACEHOLDER_M1650；
//   - 官方模型从 M0 向上正序递增，BYOK 首选高位段 [800, 1000) 并从高位向低位（999 -> 800）倒序取号；
//   - 首选段占满或被官方占用时，依次溢出至 [1000, 1650]（1650 -> 1000）与 [51, 800)（799 -> 51），
//     并配合目录注入期的官方实时占用集动态避让，彻底消除与官方模型的枚举冲突。
const (
	customRuntimeIDPrefix         = "MODEL_PLACEHOLDER_M"
	customRuntimeIDPreferredStart = 800
	customRuntimeIDPreferredEnd   = 1000
	customRuntimeIDMinSlot        = 51
	customRuntimeIDMaxSlot        = 1650
)

// ProviderSyncResult 同步结果。
type ProviderSyncResult struct {
	ProviderModelBindings []ProviderModelBinding
	ModelRouteVariants    []ModelRouteVariant
}

// SynchronizeProviderModels 同步服务商与其选定绑定（1:1 对齐 Kotlin synchronize）。
func SynchronizeProviderModels(
	cfg *AppConfig,
	provider Provider,
	selectedBindings []ProviderModelBinding,
	officialOccupiedOpt ...map[string]bool,
) (ProviderSyncResult, error) {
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

	pinnedRuntimeIDs := normalizeIDSet(officialOccupiedOpt...)
	for _, v := range retainedVariants {
		if norm := NormalizeModelID(EffectiveRuntimeModelID(v)); norm != "" {
			pinnedRuntimeIDs[norm] = true
		}
	}
	occupiedRuntimeIDs := normalizeIDSet(pinnedRuntimeIDs)
	occupiedVariantIDs := make(map[string]bool, len(cfg.ModelRouteVariants))
	occupiedCatalogIDs := make(map[string]bool, len(cfg.ModelRouteVariants))
	for _, v := range cfg.ModelRouteVariants {
		occupiedVariantIDs[v.VariantID] = true
		occupiedCatalogIDs[v.CatalogModelID] = true
	}

	// 按 providerModelId 去重，保留首个
	selectedByProviderModelID := dedupeByProviderModelID(selectedBindings)

	// 预占被选中的存量绑定中仍合规的 runtimeId，避免重建时槽位漂移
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
				norm := NormalizeModelID(EffectiveRuntimeModelID(v))
				if isReusableCustomRuntimeID(norm, occupiedRuntimeIDs) {
					occupiedRuntimeIDs[norm] = true
				}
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
		// 释放该绑定旧变体的预占（官方与其它服务商占用的槽位绝不释放），稍后按需重新分配
		for _, v := range existingVariants {
			norm := NormalizeModelID(EffectiveRuntimeModelID(v))
			if !pinnedRuntimeIDs[norm] {
				delete(occupiedRuntimeIDs, norm)
			}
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
			provider.Protocol, syncBinding, existingVariants, primaryRuntimeID,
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
	protocol ProviderProtocol,
	binding ProviderModelBinding,
	existingVariants []ModelRouteVariant,
	primaryRuntimeID string,
	occupiedVariantIDs, occupiedCatalogIDs, occupiedRuntimeIDs map[string]bool,
) ([]ModelRouteVariant, error) {
	desired := desiredReasoningLevels(protocol, binding, existingVariants)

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
		occupiedRuntimeIDs[NormalizeModelID(runtimeID)] = true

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

	runtimeID := NormalizeModelID(preferredRuntimeID)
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
func desiredReasoningLevels(protocol ProviderProtocol, binding ProviderModelBinding, existingVariants []ModelRouteVariant) []*ReasoningLevel {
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
	return toLevelPointers(defaultReasoningLevels(protocol))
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

// MigrateCustomRuntimeModelIDs 幂等迁移配置中旧版或与官方冲突的自定义模型运行期槽位。
func MigrateCustomRuntimeModelIDs(cfg *AppConfig, officialOccupiedOpt ...map[string]bool) bool {
	if cfg == nil || len(cfg.ModelRouteVariants) == 0 {
		return false
	}
	return migrateVariantRuntimeModelIDs(cfg.ModelRouteVariants, normalizeIDSet(officialOccupiedOpt...))
}

// ResolveEffectiveRuntimeModelIDs 在不改动原切片的前提下返回各变体经冲突避让与槽位迁移后的生效运行期 ID。
func ResolveEffectiveRuntimeModelIDs(variants []ModelRouteVariant, officialOccupiedOpt ...map[string]bool) map[string]string {
	if len(variants) == 0 {
		return nil
	}
	copied := append([]ModelRouteVariant(nil), variants...)
	migrateVariantRuntimeModelIDs(copied, normalizeIDSet(officialOccupiedOpt...))
	out := make(map[string]string, len(copied))
	for _, v := range copied {
		if v.VariantID != "" {
			out[v.VariantID] = EffectiveRuntimeModelID(v)
		}
	}
	return out
}

func migrateVariantRuntimeModelIDs(variants []ModelRouteVariant, officialOccupied map[string]bool) bool {
	occupied := normalizeIDSet(officialOccupied)
	locked := make([]bool, len(variants))
	changed := false

	// 第一遍：锁定已在高位段 [800, 1650] 或显式非占位符且无冲突的变体槽位。
	for i := range variants {
		if variants[i].Kind == ModelVariantTiered {
			locked[i] = true
			continue
		}
		norm := NormalizeModelID(EffectiveRuntimeModelID(variants[i]))
		if norm == "" || occupied[norm] {
			continue
		}
		if slot, ok := parsePlaceholderSlot(norm); ok {
			if !isHighSlot(slot) {
				continue
			}
		}
		occupied[norm] = true
		locked[i] = true
		if variants[i].RuntimeModelID != norm {
			variants[i].RuntimeModelID = norm
			changed = true
		}
	}

	// 若高位段已全满，则保留低位溢出段 [51, 800) 内无冲突的合法槽位。
	if !hasAvailableHighSlot(occupied) {
		for i := range variants {
			if locked[i] {
				continue
			}
			norm := NormalizeModelID(EffectiveRuntimeModelID(variants[i]))
			if norm == "" || occupied[norm] {
				continue
			}
			if slot, ok := parsePlaceholderSlot(norm); ok && isValidPlaceholderSlot(slot) {
				occupied[norm] = true
				locked[i] = true
				if variants[i].RuntimeModelID != norm {
					variants[i].RuntimeModelID = norm
					changed = true
				}
			}
		}
	}

	// 第二遍：为旧低位（如 400..599）、越界、空值、重复或与官方撞号的变体重新分配槽位。
	for i := range variants {
		if locked[i] {
			continue
		}
		nextID, err := resolveRuntimeModelID(variantRuntimeSeed(variants[i]), "", occupied)
		if err != nil {
			continue
		}
		if variants[i].RuntimeModelID != nextID {
			variants[i].RuntimeModelID = nextID
			changed = true
		}
	}
	return changed
}

func variantRuntimeSeed(v ModelRouteVariant) string {
	if v.BindingID != nil && strings.TrimSpace(*v.BindingID) != "" {
		return strings.TrimSpace(*v.BindingID) + "\x00" + v.VariantID
	}
	return v.CatalogModelID + "\x00" + v.VariantID
}

func normalizeIDSet(sets ...map[string]bool) map[string]bool {
	out := make(map[string]bool)
	for _, s := range sets {
		for k, v := range s {
			if !v {
				continue
			}
			if norm := NormalizeModelID(k); norm != "" {
				out[norm] = true
			}
		}
	}
	return out
}

func parsePlaceholderSlot(id string) (int, bool) {
	norm := NormalizeModelID(id)
	if !strings.HasPrefix(norm, customRuntimeIDPrefix) {
		return 0, false
	}
	rawNum := strings.TrimPrefix(norm, customRuntimeIDPrefix)
	if rawNum == "" {
		return 0, false
	}
	slot, err := strconv.Atoi(rawNum)
	if err != nil || slot < 0 || strconv.Itoa(slot) != rawNum {
		return 0, false
	}
	return slot, true
}

func isHighSlot(slot int) bool {
	return slot >= customRuntimeIDPreferredStart && slot <= customRuntimeIDMaxSlot
}

func isValidPlaceholderSlot(slot int) bool {
	return slot >= customRuntimeIDMinSlot && slot <= customRuntimeIDMaxSlot
}

func hasAvailableHighSlot(occupied map[string]bool) bool {
	for slot := customRuntimeIDPreferredEnd - 1; slot >= customRuntimeIDPreferredStart; slot-- {
		if !occupied[fmt.Sprintf("%s%d", customRuntimeIDPrefix, slot)] {
			return true
		}
	}
	for slot := customRuntimeIDMaxSlot; slot >= customRuntimeIDPreferredEnd; slot-- {
		if !occupied[fmt.Sprintf("%s%d", customRuntimeIDPrefix, slot)] {
			return true
		}
	}
	return false
}

func isReusableCustomRuntimeID(id string, occupied map[string]bool) bool {
	norm := NormalizeModelID(id)
	if norm == "" || occupied[norm] {
		return false
	}
	slot, isPlaceholder := parsePlaceholderSlot(norm)
	if !isPlaceholder {
		return true
	}
	if isHighSlot(slot) {
		return true
	}
	return isValidPlaceholderSlot(slot) && !hasAvailableHighSlot(occupied)
}

// resolveRuntimeModelID 解析运行期模型 ID（优先保留合规存量，否则散列至高位段并动态避让）。
func resolveRuntimeModelID(seed, configured string, occupied map[string]bool) (string, error) {
	candidate := NormalizeModelID(configured)
	if isReusableCustomRuntimeID(candidate, occupied) {
		occupied[candidate] = true
		return candidate, nil
	}
	hashed := hashedRuntimeModelID(seed)
	if !occupied[hashed] {
		occupied[hashed] = true
		return hashed, nil
	}
	return allocateRuntimeModelID(occupied)
}

// hashedRuntimeModelID 基于 FNV-1a 在首选高位段 [800, 1000) 内计算槽位。
func hashedRuntimeModelID(seed string) string {
	slotCount := uint32(customRuntimeIDPreferredEnd - customRuntimeIDPreferredStart)
	slot := customRuntimeIDPreferredStart + int(fnv1a(seed)%slotCount)
	return fmt.Sprintf("%s%d", customRuntimeIDPrefix, slot)
}

// allocateRuntimeModelID 按高位倒序分配空闲槽位（999->800, 1650->1000, 799->51）。
func allocateRuntimeModelID(occupied map[string]bool) (string, error) {
	ranges := [][2]int{
		{customRuntimeIDPreferredEnd - 1, customRuntimeIDPreferredStart},
		{customRuntimeIDMaxSlot, customRuntimeIDPreferredEnd},
		{customRuntimeIDPreferredStart - 1, customRuntimeIDMinSlot},
	}
	for _, r := range ranges {
		for slot := r[0]; slot >= r[1]; slot-- {
			candidate := fmt.Sprintf("%s%d", customRuntimeIDPrefix, slot)
			if !occupied[candidate] {
				occupied[candidate] = true
				return candidate, nil
			}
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
