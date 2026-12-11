package model

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// 自定义模型 Runtime Model ID 槽位规则：
//   - 宿主客户端 Protobuf Model 枚举预定义了连续占位符 MODEL_PLACEHOLDER_M0..MODEL_PLACEHOLDER_M1650；
//   - 官方模型从 M0 向上正序递增，BYOK 首选高位段 [800, 1000) 并从高位向低位（999 -> 800）倒序取号；
//   - 首选段占满或被官方占用时，依次溢出至 [1000, 1650]（1650 -> 1000）与 [51, 800)（799 -> 51），
//     分配时避开调用方传入的官方占用集。
const (
	customRuntimeIDPrefix         = "MODEL_PLACEHOLDER_M"
	customRuntimeIDPreferredStart = 800
	customRuntimeIDPreferredEnd   = 1000
	customRuntimeIDMinSlot        = 51
	customRuntimeIDMaxSlot        = 1650
)

// CustomRuntimeModelSlot 保存运行期 ID 的逻辑归属。停用的槽位优先保留，避免旧会话误转，
// 仅在槽位紧张或耗尽时按最旧优先回收孤儿或已退役槽位。
type CustomRuntimeModelSlot struct {
	ProviderConfigID string         `json:"provider_config_id"`
	ProviderModelID  string         `json:"provider_model_id"`
	ReasoningLevel   ReasoningLevel `json:"reasoning_level,omitempty"`
	Retired          bool           `json:"retired,omitempty"`
	RetiredAt        int64          `json:"retired_at,omitempty"`
}

type runtimeSlotOwnerKey struct {
	providerConfigID string
	providerModelID  string
	reasoningLevel   ReasoningLevel
}

func (s CustomRuntimeModelSlot) ownerKey() runtimeSlotOwnerKey {
	return runtimeSlotOwnerKey{
		providerConfigID: s.ProviderConfigID,
		providerModelID:  s.ProviderModelID,
		reasoningLevel:   s.ReasoningLevel,
	}
}

// SameOwner 判断两个槽位是否属于同一逻辑模型变体（忽略退役标记与时间戳）。
func (s CustomRuntimeModelSlot) SameOwner(other CustomRuntimeModelSlot) bool {
	return s.ownerKey() == other.ownerKey()
}

// CustomRuntimeModelAllocator 使用同一份槽位归属执行旧配置迁移和服务商模型同步。
type CustomRuntimeModelAllocator struct {
	Slots           map[string]CustomRuntimeModelSlot
	occupied        map[string]bool
	official        map[string]bool
	activeProviders map[string]bool
	activeSlotIDs   map[string]bool
	available       map[runtimeSlotOwnerKey]string
	legacy          map[string]string
	assigned        map[string]bool
}

// NewCustomRuntimeModelAllocator 复制历史归属，并从存量变体回填可识别的槽位。
func NewCustomRuntimeModelAllocator(cfg *AppConfig, officialOccupiedOpt ...map[string]bool) *CustomRuntimeModelAllocator {
	now := time.Now().Unix()
	official := NormalizeModelIDSet(officialOccupiedOpt...)
	bindings := runtimeSlotBindings(cfg.ProviderModelBindings)
	activeProviders := collectActiveProviderIDs(cfg)
	activeSlotIDs, activeOwners := collectActiveVariantSlots(cfg.ModelRouteVariants, bindings, official)

	a := &CustomRuntimeModelAllocator{
		Slots:           maps.Clone(cfg.CustomRuntimeModelSlots),
		occupied:        NormalizeModelIDSet(official),
		official:        official,
		activeProviders: activeProviders,
		activeSlotIDs:   activeSlotIDs,
		available:       make(map[runtimeSlotOwnerKey]string),
		legacy:          make(map[string]string),
		assigned:        make(map[string]bool),
	}
	if a.Slots == nil {
		a.Slots = make(map[string]CustomRuntimeModelSlot)
	}
	for id, slot := range a.Slots {
		a.occupied[id] = true
		orphan := slot.ProviderConfigID != "" && !activeProviders[slot.ProviderConfigID] &&
			!activeSlotIDs[id] && !activeOwners[slot.ownerKey()]
		if official[id] || orphan {
			if !slot.Retired || slot.RetiredAt == 0 {
				slot.Retired = true
				if slot.RetiredAt == 0 {
					slot.RetiredAt = now
				}
				a.Slots[id] = slot
			}
		}
		if !slot.Retired {
			key := slot.ownerKey()
			if a.available[key] == "" || id < a.available[key] {
				a.available[key] = id
			}
		}
	}

	// 先预占稳定的高位槽，再迁移旧低位槽。已分配的溢出槽保留原位。
	for _, lowRange := range []bool{false, true} {
		for _, variant := range cfg.ModelRouteVariants {
			id := NormalizeModelID(variant.RuntimeModelID)
			slot, placeholder := parsePlaceholderSlot(id)
			if id == "" || variant.Kind == ModelVariantTiered || placeholder && !isValidPlaceholderSlot(slot) ||
				(placeholder && !isHighSlot(slot)) != lowRange {
				continue
			}
			if _, known := a.Slots[id]; known {
				continue
			}
			if a.occupied[id] && !official[id] {
				continue
			}
			retire := official[id] || lowRange && hasAvailableHighSlot(a.occupied)
			owner := CustomRuntimeModelSlot{}
			if placeholder {
				owner = runtimeSlotOwner(bindings[variantBindingID(variant)], variant)
			}
			if owner.ProviderConfigID != "" {
				key := owner.ownerKey()
				retire = retire || a.available[key] != ""
				if !retire {
					a.available[key] = id
				}
				owner.Retired = retire
				if retire {
					owner.RetiredAt = now
				}
				a.Slots[id] = owner
				a.occupied[id] = true
			} else if !retire {
				a.legacy[variant.VariantID] = id
				a.occupied[id] = true
			}
		}
	}
	return a
}

// Assign 优先恢复同一逻辑变体的可用槽位；新分配优先跳过历史槽位，仅在即将溢出官方区或耗尽时回收最旧孤儿/退役槽。
func (a *CustomRuntimeModelAllocator) Assign(binding ProviderModelBinding, variant ModelRouteVariant, seed string) (string, error) {
	owner := runtimeSlotOwner(binding, variant)
	id := a.legacy[variant.VariantID]
	if id == "" && owner.ProviderConfigID != "" {
		id = a.available[owner.ownerKey()]
	}
	if id != "" {
		if a.assigned[id] {
			return "", fmt.Errorf("自定义模型运行期槽位归属重复: %s", variant.VariantID)
		}
		a.assigned[id] = true
		return id, nil
	}
	id, err := a.allocateFreshOrReclaim(seed)
	if err != nil {
		return "", err
	}
	a.occupied[id] = true
	a.assigned[id] = true
	if owner.ProviderConfigID != "" {
		a.Slots[id] = owner
		a.available[owner.ownerKey()] = id
	} else {
		delete(a.Slots, id)
	}
	return id, nil
}

func (a *CustomRuntimeModelAllocator) allocateFreshOrReclaim(seed string) (string, error) {
	if seed != "" {
		if candidate := hashedRuntimeModelID(seed); !a.occupied[candidate] {
			return candidate, nil
		}
	}
	if candidate, ok := firstUnoccupiedSlot(a.occupied, [][2]int{
		{customRuntimeIDPreferredEnd - 1, customRuntimeIDPreferredStart},
		{customRuntimeIDMaxSlot, customRuntimeIDPreferredEnd},
	}); ok {
		return candidate, nil
	}
	// 高位段已满、即将溢出到 < 800 低位官方区之前，优先回收高位已删除 Provider 的孤儿槽。
	if candidate, ok := a.reclaimSlot(true, false); ok {
		return candidate, nil
	}
	if candidate, ok := firstUnoccupiedSlot(a.occupied, [][2]int{
		{customRuntimeIDPreferredStart - 1, customRuntimeIDMinSlot},
	}); ok {
		return candidate, nil
	}
	// 全量 1600 槽已占满：先回收最旧的孤儿槽，再作为最后防线回收最旧的未引用 Retired 槽位。
	if candidate, ok := a.reclaimSlot(false, false); ok {
		return candidate, nil
	}
	if candidate, ok := a.reclaimSlot(false, true); ok {
		return candidate, nil
	}
	return "", fmt.Errorf("自定义模型 Runtime Model ID 槽位已耗尽")
}

func (a *CustomRuntimeModelAllocator) reclaimSlot(highOnly bool, allowAnyRetired bool) (string, bool) {
	bestID := ""
	bestRank := 0
	bestSlotNum := 0
	var bestRetiredAt int64
	for id, slot := range a.Slots {
		if a.official[id] || a.assigned[id] || a.activeSlotIDs[id] {
			continue
		}
		slotNum, ok := parsePlaceholderSlot(id)
		if !ok || !isValidPlaceholderSlot(slotNum) {
			continue
		}
		if highOnly && !isHighSlot(slotNum) {
			continue
		}
		isOrphan := slot.ProviderConfigID != "" && !a.activeProviders[slot.ProviderConfigID]
		if !isOrphan && (!allowAnyRetired || !slot.Retired) {
			continue
		}
		rank := slotRangeRank(slotNum)
		if bestID == "" ||
			slot.RetiredAt < bestRetiredAt ||
			(slot.RetiredAt == bestRetiredAt && (rank < bestRank || (rank == bestRank && slotNum > bestSlotNum))) {
			bestID = id
			bestRetiredAt = slot.RetiredAt
			bestRank = rank
			bestSlotNum = slotNum
		}
	}
	if bestID == "" {
		return "", false
	}
	old := a.Slots[bestID]
	if !old.Retired && a.available[old.ownerKey()] == bestID {
		delete(a.available, old.ownerKey())
	}
	return bestID, true
}

func collectActiveProviderIDs(cfg *AppConfig) map[string]bool {
	active := make(map[string]bool, len(cfg.Providers))
	if len(cfg.Providers) > 0 {
		for _, p := range cfg.Providers {
			if p.ID != "" {
				active[p.ID] = true
			}
		}
		return active
	}
	for _, b := range cfg.ProviderModelBindings {
		if b.ProviderConfigID != "" {
			active[b.ProviderConfigID] = true
		}
	}
	return active
}

func collectActiveVariantSlots(
	variants []ModelRouteVariant,
	bindings map[string]ProviderModelBinding,
	official map[string]bool,
) (map[string]bool, map[runtimeSlotOwnerKey]bool) {
	slotIDs := make(map[string]bool, len(variants))
	owners := make(map[runtimeSlotOwnerKey]bool, len(variants))
	for _, v := range variants {
		if v.Kind == ModelVariantTiered {
			continue
		}
		if id := NormalizeModelID(v.RuntimeModelID); id != "" && !official[id] {
			slotIDs[id] = true
		}
		if owner := runtimeSlotOwner(bindings[variantBindingID(v)], v); owner.ProviderConfigID != "" {
			owners[owner.ownerKey()] = true
		}
	}
	return slotIDs, owners
}

func slotRangeRank(slot int) int {
	switch {
	case slot >= customRuntimeIDPreferredStart && slot < customRuntimeIDPreferredEnd:
		return 0
	case slot >= customRuntimeIDPreferredEnd && slot <= customRuntimeIDMaxSlot:
		return 1
	default:
		return 2
	}
}

// MergeProtectedCustomRuntimeSlots 在保留历史槽位防误删的前提下，放行合法退役与面向活跃变体的槽位回收。
func MergeProtectedCustomRuntimeSlots(existing map[string]CustomRuntimeModelSlot, cfg *AppConfig) map[string]CustomRuntimeModelSlot {
	slots := make(map[string]CustomRuntimeModelSlot, len(cfg.CustomRuntimeModelSlots)+len(existing))
	maps.Copy(slots, cfg.CustomRuntimeModelSlots)
	if len(existing) == 0 {
		return slots
	}
	bindings := runtimeSlotBindings(cfg.ProviderModelBindings)
	activeOwners := make(map[string]CustomRuntimeModelSlot, len(cfg.ModelRouteVariants))
	for _, v := range cfg.ModelRouteVariants {
		if v.Kind == ModelVariantTiered {
			continue
		}
		id := NormalizeModelID(v.RuntimeModelID)
		if id == "" {
			continue
		}
		if owner := runtimeSlotOwner(bindings[variantBindingID(v)], v); owner.ProviderConfigID != "" {
			activeOwners[id] = owner
		}
	}
	for id, old := range existing {
		next, exists := slots[id]
		if !exists {
			slots[id] = old
			continue
		}
		if next.SameOwner(old) {
			if old.Retired && !next.Retired {
				slots[id] = old
			} else if old.Retired && next.Retired && old.RetiredAt > 0 && next.RetiredAt == 0 {
				next.RetiredAt = old.RetiredAt
				slots[id] = next
			}
			continue
		}
		if !next.Retired && next.ProviderConfigID != "" {
			if owner, ok := activeOwners[id]; ok && next.SameOwner(owner) {
				continue
			}
		}
		slots[id] = old
	}
	return slots
}

// MigrateCustomRuntimeModelIDs 仅在所有分配成功后，一并更新变体 ID 和槽位归属。
func MigrateCustomRuntimeModelIDs(cfg *AppConfig, officialOccupiedOpt ...map[string]bool) (bool, error) {
	if cfg == nil || len(cfg.ModelRouteVariants) == 0 && len(cfg.CustomRuntimeModelSlots) == 0 {
		return false, nil
	}
	a := NewCustomRuntimeModelAllocator(cfg, officialOccupiedOpt...)
	bindings := runtimeSlotBindings(cfg.ProviderModelBindings)
	var updated []ModelRouteVariant
	for i, variant := range cfg.ModelRouteVariants {
		if variant.Kind == ModelVariantTiered {
			continue
		}
		id, err := a.Assign(bindings[variantBindingID(variant)], variant, variantRuntimeSeed(variant))
		if err != nil {
			return false, fmt.Errorf("分配自定义模型 %q 的运行期槽位: %w", variant.VariantID, err)
		}
		if variant.RuntimeModelID != id {
			if updated == nil {
				updated = slices.Clone(cfg.ModelRouteVariants)
			}
			updated[i].RuntimeModelID = id
		}
	}
	slotsChanged := !maps.Equal(cfg.CustomRuntimeModelSlots, a.Slots)
	if updated != nil {
		cfg.ModelRouteVariants = updated
	}
	if slotsChanged {
		cfg.CustomRuntimeModelSlots = a.Slots
	}
	return updated != nil || slotsChanged, nil
}

// ResolveEffectiveRuntimeModelIDs 返回可对宿主公布和接受的槽位。已落盘配置只使用已发放的 ID。
func ResolveEffectiveRuntimeModelIDs(cfg *AppConfig, officialOccupiedOpt ...map[string]bool) map[string]string {
	if len(cfg.ModelRouteVariants) == 0 {
		return nil
	}
	if cfg.ConfigRevision == 0 && len(cfg.CustomRuntimeModelSlots) == 0 {
		legacy := *cfg
		if _, err := MigrateCustomRuntimeModelIDs(&legacy, officialOccupiedOpt...); err == nil {
			cfg = &legacy
		}
	}
	out := make(map[string]string, len(cfg.ModelRouteVariants))
	official := NormalizeModelIDSet(officialOccupiedOpt...)
	seen := make(map[string]bool)
	bindings := runtimeSlotBindings(cfg.ProviderModelBindings)
	for _, v := range cfg.ModelRouteVariants {
		id := NormalizeModelID(v.RuntimeModelID)
		if id == "" || seen[id] || official[id] || v.Kind == ModelVariantTiered {
			continue
		}
		if slot, placeholder := parsePlaceholderSlot(id); placeholder && !isValidPlaceholderSlot(slot) {
			continue
		}
		owner := runtimeSlotOwner(bindings[variantBindingID(v)], v)
		if slot, ok := cfg.CustomRuntimeModelSlots[id]; ok && (slot.Retired || !slot.SameOwner(owner)) {
			continue
		}
		out[v.VariantID] = id
		seen[id] = true
	}
	return out
}

func runtimeSlotOwner(binding ProviderModelBinding, variant ModelRouteVariant) CustomRuntimeModelSlot {
	if binding.ProviderConfigID == "" || binding.ProviderModelID == "" {
		return CustomRuntimeModelSlot{}
	}
	var level ReasoningLevel
	if profile := variant.ReasoningProfile; profile != nil && profile.Level != nil {
		parsed, ok := ParseReasoningLevelKey(*profile.Level)
		if !ok {
			return CustomRuntimeModelSlot{}
		}
		level = parsed
	} else if variant.Kind == ModelVariantReasoningVariant {
		return CustomRuntimeModelSlot{}
	}
	return CustomRuntimeModelSlot{ProviderConfigID: binding.ProviderConfigID, ProviderModelID: binding.ProviderModelID, ReasoningLevel: level}
}

func variantBindingID(v ModelRouteVariant) string {
	if v.BindingID == nil {
		return ""
	}
	return *v.BindingID
}

func runtimeSlotBindings(bindings []ProviderModelBinding) map[string]ProviderModelBinding {
	byID := make(map[string]ProviderModelBinding, len(bindings))
	for _, b := range bindings {
		byID[b.BindingID] = b
	}
	return byID
}

func variantRuntimeSeed(v ModelRouteVariant) string {
	if v.BindingID != nil && strings.TrimSpace(*v.BindingID) != "" {
		return strings.TrimSpace(*v.BindingID) + "\x00" + v.VariantID
	}
	return v.CatalogModelID + "\x00" + v.VariantID
}

// NormalizeModelIDSet 归一化模型 ID 集合，过滤空值与 false 条目。
func NormalizeModelIDSet(sets ...map[string]bool) map[string]bool {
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
	rawNum, ok := strings.CutPrefix(norm, customRuntimeIDPrefix)
	if !ok || rawNum == "" {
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

// hashedRuntimeModelID 基于 FNV-1a 在首选高位段 [800, 1000) 内计算槽位。
func hashedRuntimeModelID(seed string) string {
	slotCount := uint32(customRuntimeIDPreferredEnd - customRuntimeIDPreferredStart)
	slot := customRuntimeIDPreferredStart + int(FNV1a32(seed)%slotCount)
	return fmt.Sprintf("%s%d", customRuntimeIDPrefix, slot)
}

func firstUnoccupiedSlot(occupied map[string]bool, ranges [][2]int) (string, bool) {
	for _, r := range ranges {
		for slot := r[0]; slot >= r[1]; slot-- {
			candidate := fmt.Sprintf("%s%d", customRuntimeIDPrefix, slot)
			if !occupied[candidate] {
				return candidate, true
			}
		}
	}
	return "", false
}

// FNV1a32 计算 FNV-1a 32 位散列（1:1 对齐 ModelIdentity.fnv1a）。
func FNV1a32(value string) uint32 {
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
