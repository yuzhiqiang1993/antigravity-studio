package model

import (
	"sort"
	"strings"
)

// 会话标题模型选项。
//
// 数据来源与模型页一致：官方 catalog → 主 Agent 筛选 → 分组 → 仅保留 Gemini。
// 这里不维护静态可用清单，仅在目录尚未就绪时回退到 CMP 的官方默认项。

// TitleModelOption 标题模型下拉项。
type TitleModelOption struct {
	ID           string `json:"id"`
	DisplayName  string `json:"display_name"`
	GroupName    string `json:"group_name"`
	VariantLabel string `json:"variant_label,omitempty"`
}

// OfficialGeminiTitleFallbackOptions CMP `DEFAULT_OFFICIAL_GEMINI_TITLE_OPTIONS` 的等价兜底。
var OfficialGeminiTitleFallbackOptions = []TitleModelOption{
	{ID: "gemini-3.8-flash-high", DisplayName: "Gemini 3.8 Flash (High)", GroupName: "Gemini 3.8 Flash", VariantLabel: "High"},
	{ID: "gemini-3.8-flash-medium", DisplayName: "Gemini 3.8 Flash (Medium)", GroupName: "Gemini 3.8 Flash", VariantLabel: "Medium"},
	{ID: "gemini-3.8-flash-low", DisplayName: "Gemini 3.8 Flash (Low)", GroupName: "Gemini 3.8 Flash", VariantLabel: "Low"},
	{ID: "gemini-3.7-flash-high", DisplayName: "Gemini 3.7 Flash (High)", GroupName: "Gemini 3.7 Flash", VariantLabel: "High"},
	{ID: "gemini-3.7-flash-medium", DisplayName: "Gemini 3.7 Flash (Medium)", GroupName: "Gemini 3.7 Flash", VariantLabel: "Medium"},
	{ID: "gemini-3.7-flash-low", DisplayName: "Gemini 3.7 Flash (Low)", GroupName: "Gemini 3.7 Flash", VariantLabel: "Low"},
	{ID: "gemini-3.6-flash-high", DisplayName: "Gemini 3.6 Flash (High)", GroupName: "Gemini 3.6 Flash", VariantLabel: "High"},
	{ID: "gemini-3.6-flash-medium", DisplayName: "Gemini 3.6 Flash (Medium)", GroupName: "Gemini 3.6 Flash", VariantLabel: "Medium"},
	{ID: "gemini-3.6-flash-low", DisplayName: "Gemini 3.6 Flash (Low)", GroupName: "Gemini 3.6 Flash", VariantLabel: "Low"},
	{ID: "gemini-3.1-pro-high", DisplayName: "Gemini 3.1 Pro (High)", GroupName: "Gemini 3.1 Pro", VariantLabel: "High"},
	{ID: "gemini-3.1-pro-low", DisplayName: "Gemini 3.1 Pro (Low)", GroupName: "Gemini 3.1 Pro", VariantLabel: "Low"},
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

// GroupOfficialModels 官方模型分组（1:1 对齐 CMP groupOfficialModels）。
func GroupOfficialModels(models []OfficialCatalogModel) []GroupedOfficialModel {
	mainModels := FilterMainAgentModels(models)
	if len(mainModels) == 0 {
		return nil
	}

	groupOrder := make([]string, 0, len(mainModels))
	groupMap := make(map[string][]OfficialModelVariant, len(mainModels))
	baseItemMap := make(map[string]OfficialCatalogModel, len(mainModels))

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

		if _, ok := baseItemMap[baseName]; !ok {
			baseItemMap[baseName] = m
			groupOrder = append(groupOrder, baseName)
		}
		groupMap[baseName] = append(groupMap[baseName], OfficialModelVariant{Label: label, Model: m})
	}

	groups := make([]GroupedOfficialModel, 0, len(groupOrder))
	for _, baseName := range groupOrder {
		variants := groupMap[baseName]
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
			BaseName: baseName,
			BaseItem: baseItemMap[baseName],
			Variants: variants,
		})
	}
	return groups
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
// 与 CMP `resolveOfficialGeminiTitleOptions` 一致：复用模型页的分组结果，
// 只保留 Gemini 系列；目录为空时回退到官方默认项。
func DeriveTitleModelOptions(models []OfficialCatalogModel) []TitleModelOption {
	if len(models) == 0 {
		return OfficialGeminiTitleFallbackOptions
	}

	options := make([]TitleModelOption, 0, len(models))
	for _, group := range GroupOfficialModels(models) {
		if !strings.Contains(strings.ToLower(group.BaseName), "gemini") &&
			!strings.Contains(strings.ToLower(group.BaseItem.CatalogModelID), "gemini") {
			continue
		}
		for _, variant := range group.Variants {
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
		return OfficialGeminiTitleFallbackOptions
	}
	return options
}

func containsRole(roles []string, want string) bool {
	for _, role := range roles {
		if strings.EqualFold(strings.TrimSpace(role), want) {
			return true
		}
	}
	return false
}
