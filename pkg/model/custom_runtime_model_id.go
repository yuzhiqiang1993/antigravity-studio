package model

import (
	"fmt"
	"strconv"
	"strings"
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

// MigrateCustomRuntimeModelIDs 原地迁移旧版或冲突的槽位，返回配置是否改变；是否持久化由调用方决定。
func MigrateCustomRuntimeModelIDs(cfg *AppConfig, officialOccupiedOpt ...map[string]bool) bool {
	if cfg == nil || len(cfg.ModelRouteVariants) == 0 {
		return false
	}
	return migrateVariantRuntimeModelIDs(cfg.ModelRouteVariants, NormalizeModelIDSet(officialOccupiedOpt...))
}

// ResolveEffectiveRuntimeModelIDs 在不改动原切片的前提下返回各变体经冲突避让与槽位迁移后的生效运行期 ID。
func ResolveEffectiveRuntimeModelIDs(variants []ModelRouteVariant, officialOccupiedOpt ...map[string]bool) map[string]string {
	if len(variants) == 0 {
		return nil
	}
	copied := append([]ModelRouteVariant(nil), variants...)
	migrateVariantRuntimeModelIDs(copied, NormalizeModelIDSet(officialOccupiedOpt...))
	out := make(map[string]string, len(copied))
	for _, v := range copied {
		if v.VariantID != "" {
			out[v.VariantID] = EffectiveRuntimeModelID(v)
		}
	}
	return out
}

func migrateVariantRuntimeModelIDs(variants []ModelRouteVariant, officialOccupied map[string]bool) bool {
	occupied := NormalizeModelIDSet(officialOccupied)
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
		nextID, err := ResolveCustomRuntimeModelID(variantRuntimeSeed(variants[i]), "", occupied)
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

// IsReusableCustomRuntimeID 判断运行期模型 ID 在当前占用集下是否可直接沿用。
func IsReusableCustomRuntimeID(id string, occupied map[string]bool) bool {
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

// ResolveCustomRuntimeModelID 解析运行期模型 ID（优先保留合规存量，否则散列至高位段并动态避让）。
func ResolveCustomRuntimeModelID(seed, configured string, occupied map[string]bool) (string, error) {
	candidate := NormalizeModelID(configured)
	if IsReusableCustomRuntimeID(candidate, occupied) {
		occupied[candidate] = true
		return candidate, nil
	}
	hashed := hashedRuntimeModelID(seed)
	if !occupied[hashed] {
		occupied[hashed] = true
		return hashed, nil
	}
	return AllocateCustomRuntimeModelID(occupied)
}

// hashedRuntimeModelID 基于 FNV-1a 在首选高位段 [800, 1000) 内计算槽位。
func hashedRuntimeModelID(seed string) string {
	slotCount := uint32(customRuntimeIDPreferredEnd - customRuntimeIDPreferredStart)
	slot := customRuntimeIDPreferredStart + int(FNV1a32(seed)%slotCount)
	return fmt.Sprintf("%s%d", customRuntimeIDPrefix, slot)
}

// AllocateCustomRuntimeModelID 按高位倒序分配空闲槽位（999->800, 1650->1000, 799->51）。
func AllocateCustomRuntimeModelID(occupied map[string]bool) (string, error) {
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
