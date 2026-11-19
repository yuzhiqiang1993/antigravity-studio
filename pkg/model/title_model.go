package model

import (
	"sort"
	"strings"
)

// 会话标题模型选项。
//
// 数据来源与模型页一致：官方 catalog（或缓存/配额快照） → 主 Agent 筛选 → 分组 → 仅保留 Gemini 文本模型。
// 不再内置任何硬编码模型回退列表；目录尚未同步时返回空切片。

// TitleModelOption 标题模型下拉项。
type TitleModelOption struct {
	ID           string `json:"id"`
	DisplayName  string `json:"display_name"`
	GroupName    string `json:"group_name"`
	VariantLabel string `json:"variant_label,omitempty"`
	IsDefault    bool   `json:"is_default,omitempty"` // 提示词优化未手选时实际使用的官方模型。
}

// titleVariantOrder 档位排序权重（1:1 对齐 CMP levelOrder）。
var titleVariantOrder = map[string]int{
	"High":     1,
	"Medium":   2,
	"Low":      3,
	"Thinking": 4,
	"Max":      5,
	"Default":  6,
}

// GroupedOfficialModel 官方模型分组（基础名 + 档位变体）。
type GroupedOfficialModel struct {
	BaseName string
	BaseItem OfficialCatalogModel
	Variants []OfficialModelVariant
}

// OfficialModelVariant 分组内的档位变体。
type OfficialModelVariant struct {
	Label string
	Model OfficialCatalogModel
}

// FilterMainAgentModels 主 Agent 模型筛选（1:1 对齐 CMP filterMainAgentModels）。
func FilterMainAgentModels(models []OfficialCatalogModel) []OfficialCatalogModel {
	hasAgentMetadata := false
	for _, m := range models {
		if len(m.Roles) > 0 {
			hasAgentMetadata = true
			break
		}
	}

	filtered := make([]OfficialCatalogModel, 0, len(models))
	for _, m := range models {
		if hasAgentMetadata {
			if !containsRole(m.Roles, "agent") || m.IsDeprecated || !m.IsRecommended {
				continue
			}
		} else if m.IsDeprecated {
			continue
		}
		filtered = append(filtered, m)
	}

	sort.SliceStable(filtered, func(i, j int) bool {
		left := int64(1<<62 - 1)
		right := int64(1<<62 - 1)
		if filtered[i].AgentSortOrder != nil {
			left = *filtered[i].AgentSortOrder
		}
		if filtered[j].AgentSortOrder != nil {
			right = *filtered[j].AgentSortOrder
		}
		if left != right {
			return left < right
		}
		return filtered[i].CatalogModelID < filtered[j].CatalogModelID
	})
	return filtered
}

// GroupOfficialModels 官方模型分组（按剥离档位后的 BaseName 与家族/供应商复合键聚合，防止跨家族同名碰撞）。
func GroupOfficialModels(models []OfficialCatalogModel) []GroupedOfficialModel {
	mainModels := FilterMainAgentModels(models)
	if len(mainModels) == 0 {
		return nil
	}

	groupOrder := make([]string, 0, len(mainModels))
	groupMap := make(map[string][]OfficialModelVariant, len(mainModels))
	baseItemMap := make(map[string]OfficialCatalogModel, len(mainModels))
	baseNameMap := make(map[string]string, len(mainModels))

	for _, m := range mainModels {
		rawName := strings.TrimSpace(m.DisplayName)
		if rawName == "" {
			rawName = m.CatalogModelID
		}
		baseName, variantLabel := SplitModelName(rawName)
		label := variantLabel
		if label == "" {
			if m.SupportsReasoning {
				label = "Thinking"
			} else {
				label = "Default"
			}
		}

		groupKey := baseName + "\x00" + officialModelFamilyKey(m)
		if _, ok := baseItemMap[groupKey]; !ok {
			baseItemMap[groupKey] = m
			baseNameMap[groupKey] = baseName
			groupOrder = append(groupOrder, groupKey)
		}
		groupMap[groupKey] = append(groupMap[groupKey], OfficialModelVariant{Label: label, Model: m})
	}

	groups := make([]GroupedOfficialModel, 0, len(groupOrder))
	for _, groupKey := range groupOrder {
		variants := groupMap[groupKey]
		sort.SliceStable(variants, func(i, j int) bool {
			left, leftOK := titleVariantOrder[variants[i].Label]
			right, rightOK := titleVariantOrder[variants[j].Label]
			if !leftOK {
				left = 99
			}
			if !rightOK {
				right = 99
			}
			return left < right
		})
		groups = append(groups, GroupedOfficialModel{
			BaseName: baseNameMap[groupKey],
			BaseItem: baseItemMap[groupKey],
			Variants: variants,
		})
	}
	return groups
}

func officialModelFamilyKey(m OfficialCatalogModel) string {
	vendor := strings.ToLower(strings.TrimSpace(m.ProviderVendor))
	vendor = strings.TrimPrefix(vendor, "model_provider_")
	if vendor == "" {
		api := strings.ToLower(strings.TrimSpace(m.CatalogAPIProvider))
		api = strings.TrimPrefix(api, "api_provider_")
		vendor = api
	}
	family := leadingModelFamilyToken(
		m.BaseModelID,
		m.CanonicalModelID,
		m.ProviderModelID,
		m.CatalogModelID,
		m.RuntimeModelID,
	)
	return vendor + "|" + family
}

func leadingModelFamilyToken(candidates ...string) string {
	for _, raw := range candidates {
		norm := NormalizeModelID(raw)
		if norm == "" || strings.HasPrefix(norm, "model_placeholder_") || IsShortPlaceholderModelID(norm) {
			continue
		}
		if idx := strings.Index(norm, "/models/"); idx >= 0 {
			norm = norm[idx+len("/models/"):]
		}
		parts := strings.FieldsFunc(norm, func(r rune) bool {
			return r == '-' || r == '_' || r == '/' || r == '.' || r == ' '
		})
		for _, part := range parts {
			if part != "" {
				return part
			}
		}
	}
	return ""
}

// IsShortPlaceholderModelID 判断规范化模型 ID 是否为简短占位符（如 m18）。
func IsShortPlaceholderModelID(norm string) bool {
	if len(norm) < 2 || norm[0] != 'm' {
		return false
	}
	for i := 1; i < len(norm); i++ {
		if norm[i] < '0' || norm[i] > '9' {
			return false
		}
	}
	return true
}

// SplitModelName 从 `Name (Variant)` 拆出基础名与档位标签。
func SplitModelName(rawName string) (baseName string, variantLabel string) {
	trimmed := strings.TrimSpace(rawName)
	if trimmed == "" {
		return "", ""
	}
	open := strings.LastIndex(trimmed, "(")
	if open < 0 || !strings.HasSuffix(trimmed, ")") {
		return trimmed, ""
	}
	base := strings.TrimSpace(trimmed[:open])
	label := strings.TrimSpace(trimmed[open+1 : len(trimmed)-1])
	if base == "" {
		return trimmed, ""
	}
	return base, label
}

// DeriveTitleModelOptions 由官方目录派生标题模型选项。
//
// 复用模型页的分组结果，仅保留适合文本标题生成的 Gemini 变体；目录尚未同步时返回空切片。
func DeriveTitleModelOptions(models []OfficialCatalogModel) []TitleModelOption {
	if len(models) == 0 {
		return []TitleModelOption{}
	}

	options := make([]TitleModelOption, 0, len(models))
	for _, group := range GroupOfficialModels(models) {
		if !isGeminiTitleGroup(group) {
			continue
		}
		for _, variant := range group.Variants {
			if HasNonTextTitleModality(variant.Model.CatalogModelID, variant.Model.DisplayName) {
				continue
			}
			displayName := strings.TrimSpace(variant.Model.DisplayName)
			if displayName == "" {
				if variant.Label != "" && variant.Label != "Default" {
					displayName = group.BaseName + " (" + variant.Label + ")"
				} else {
					displayName = group.BaseName
				}
			}
			options = append(options, TitleModelOption{
				ID:           variant.Model.CatalogModelID,
				DisplayName:  displayName,
				GroupName:    group.BaseName,
				VariantLabel: variant.Label,
			})
		}
	}

	if len(options) == 0 {
		return []TitleModelOption{}
	}
	return options
}

func isGeminiTitleGroup(group GroupedOfficialModel) bool {
	return strings.Contains(strings.ToLower(group.BaseName), "gemini") ||
		strings.Contains(strings.ToLower(group.BaseItem.CatalogModelID), "gemini") ||
		strings.Contains(strings.ToLower(group.BaseItem.CanonicalModelID), "gemini") ||
		strings.Contains(strings.ToLower(group.BaseItem.CatalogAPIProvider), "gemini")
}

// HasNonTextTitleModality 判断模型标识或名称是否包含图像/语音/视频/向量等非文本标题生成模态词。
func HasNonTextTitleModality(values ...string) bool {
	for _, raw := range values {
		tokens := strings.FieldsFunc(strings.ToLower(raw), func(r rune) bool {
			return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'))
		})
		for _, tok := range tokens {
			switch tok {
			case "image", "imagen", "tts", "veo", "embedding", "whisper", "audio", "speech", "video":
				return true
			}
		}
	}
	return false
}

func containsRole(roles []string, want string) bool {
	for _, role := range roles {
		if strings.EqualFold(strings.TrimSpace(role), want) {
			return true
		}
	}
	return false
}
