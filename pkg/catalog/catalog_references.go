package catalog

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type byokModelGroupLevel struct {
	Suffix      string
	DisplayName string
	Order       int
	DefaultRank int
}

type byokModelGroup struct {
	GroupKey      string
	DisplayName   string
	Levels        []byokModelGroupLevel
	DefaultSuffix string
}

func (doc *catalogDocument) mergeEntries(entries []jsonwire.Object, groups []byokModelGroup) {
	if doc.models != nil {
		for _, entry := range entries {
			key := entryKeyOf(entry)
			if key != "" {
				delete(entry, "id")
				delete(entry, "name")
				doc.models[key] = catalogJSON(entry)
			}
		}
		injectTieredReferences(doc.response, entries)
		injectGroupedModels(doc.response, groups)
	} else if doc.list != nil {
		existing := make(map[string]bool, len(doc.list))
		doc.visitModels(func(_ string, item jsonwire.Object) { existing[catalogModelIDOf(item)] = true })
		for _, entry := range entries {
			if strings.HasSuffix(catalogKeyOf(entry), "-tiered") {
				continue
			}
			if id := catalogModelIDOf(entry); id != "" && existing[id] {
				continue
			}
			doc.list = append(doc.list, catalogJSON(entry))
		}
	} else {
		for _, entry := range entries {
			doc.list = append(doc.list, catalogJSON(entry))
		}
	}
	agent, others := agentRoleIDs(entries)
	if len(agent) == 0 {
		return
	}
	editSortGroups(doc.response, func(group jsonwire.Object) {
		current := toStringList(group["modelIds"])
		current = slices.DeleteFunc(current, func(id string) bool { return slices.Contains(others, id) })
		group["modelIds"] = catalogJSON(appendMissingIDs(current, agent))
	})
}

func appendMissingIDs(current, incoming []string) []string {
	seen := make(map[string]bool, len(current)+len(incoming))
	for _, id := range current {
		seen[id] = true
	}
	for _, id := range incoming {
		if !seen[id] {
			current = append(current, id)
			seen[id] = true
		}
	}
	return current
}

// 保留未识别的排序方案、分组和条目，只回写可识别分组中的模型引用。
func editSortGroups(response jsonwire.Object, edit func(jsonwire.Object)) {
	sorts := response.Array("agentModelSorts")
	if len(sorts) == 0 {
		return
	}
	for i, raw := range sorts {
		entry := jsonwire.ViewObject(raw)
		groups := entry.Array("groups")
		if len(groups) == 0 {
			continue
		}
		for j, value := range groups {
			group := jsonwire.ViewObject(value)
			if group == nil {
				continue
			}
			edit(group)
			groups[j] = catalogJSON(group)
		}
		entry["groups"] = catalogJSON(groups)
		sorts[i] = catalogJSON(entry)
	}
	response["agentModelSorts"] = catalogJSON(sorts)
}

// 自定义档位只写 custom，不修改官方 flash / pro 等分组。
func injectTieredReferences(response jsonwire.Object, entries []jsonwire.Object) {
	var tiered []string
	for _, entry := range entries {
		if key := catalogKeyOf(entry); strings.HasSuffix(key, "-tiered") {
			tiered = append(tiered, key)
		}
	}
	if len(tiered) == 0 {
		return
	}
	tiers := objectOrEmpty(response["tieredModelIds"])
	tiers["custom"] = catalogJSON(appendMissingIDs(toStringList(tiers["custom"]), tiered))
	response["tieredModelIds"] = catalogJSON(tiers)
}

// 多思考档位折叠为一个宿主分组，不覆盖已有的官方声明。
func injectGroupedModels(response jsonwire.Object, groups []byokModelGroup) {
	if len(groups) == 0 {
		return
	}
	grouped := objectOrEmpty(response["groupedModels"])
	initial := len(grouped)
	for _, group := range groups {
		if group.GroupKey == "" || len(group.Levels) < 2 {
			continue
		}
		if _, exists := grouped[group.GroupKey]; exists {
			continue
		}
		levels := make([]map[string]string, 0, len(group.Levels))
		for _, lv := range group.Levels {
			levels = append(levels, map[string]string{"thinkingSuffix": lv.Suffix, "thinkingDisplayName": lv.DisplayName})
		}
		entry := jsonwire.Object{"displayName": jsonwire.Scalar(group.DisplayName), "supportedThinkingLevels": catalogJSON(levels)}
		if group.DefaultSuffix != "" {
			entry["defaultThinkingSuffix"] = jsonwire.Scalar(group.DefaultSuffix)
		}
		grouped[group.GroupKey] = catalogJSON(entry)
	}
	if len(grouped) > initial {
		response["groupedModels"] = catalogJSON(grouped)
	}
}

func buildBYOKGroupedModels(records []byokVariantRecord) []byokModelGroup {
	type groupKeyID struct {
		bindingID string
		groupKey  string
	}
	type groupBuilder struct {
		groupKey    string
		displayName string
		seenSuffix  map[string]bool
		levels      []byokModelGroupLevel
	}

	order := make([]groupKeyID, 0)
	builders := make(map[groupKeyID]*groupBuilder)
	for _, rec := range records {
		catalogKey := catalogKeyOf(rec.entry)
		if catalogKey == "" || strings.HasSuffix(catalogKey, "-tiered") || !entryHasRole(rec.entry, "agent") {
			continue
		}
		groupKey, suffix, level, ok := extractBYOKGroupKeyAndSuffix(rec.variant, catalogKey)
		if !ok {
			continue
		}
		id := groupKeyID{bindingID: rec.binding.BindingID, groupKey: groupKey}
		b, exists := builders[id]
		if !exists {
			baseName := strings.TrimSpace(rec.groupDisplayName)
			if baseName == "" {
				baseName = strings.TrimSpace(model.StripDisplayLevelSuffix(rec.binding.EffectiveDisplayName()))
				if rec.variant.Fast {
					baseName += " Fast"
				}
			}
			if baseName == "" {
				if dn, _ := rec.entry.String("displayName"); dn != "" {
					baseName = strings.TrimSpace(model.StripDisplayLevelSuffix(dn))
				}
			}
			if baseName == "" {
				baseName = groupKey
			}
			b = &groupBuilder{
				groupKey:    groupKey,
				displayName: baseName,
				seenSuffix:  make(map[string]bool),
			}
			builders[id] = b
			order = append(order, id)
		}
		if b.seenSuffix[suffix] {
			continue
		}
		b.seenSuffix[suffix] = true
		b.levels = append(b.levels, byokModelGroupLevel{
			Suffix:      suffix,
			DisplayName: thinkingLevelDisplayName(level, suffix),
			Order:       thinkingLevelSortOrder(level, suffix),
			DefaultRank: thinkingLevelDefaultRank(level, suffix),
		})
	}

	groups := make([]byokModelGroup, 0, len(order))
	for _, id := range order {
		b := builders[id]
		if len(b.levels) < 2 {
			continue
		}
		slices.SortFunc(b.levels, func(a, c byokModelGroupLevel) int {
			if diff := cmp.Compare(a.Order, c.Order); diff != 0 {
				return diff
			}
			return cmp.Compare(a.Suffix, c.Suffix)
		})
		defaultLevel := b.levels[0]
		for _, lv := range b.levels[1:] {
			if lv.DefaultRank < defaultLevel.DefaultRank {
				defaultLevel = lv
			}
		}
		groups = append(groups, byokModelGroup{
			GroupKey:      b.groupKey,
			DisplayName:   b.displayName,
			Levels:        b.levels,
			DefaultSuffix: defaultLevel.Suffix,
		})
	}
	return groups
}

func extractBYOKGroupKeyAndSuffix(variant model.ModelRouteVariant, catalogKey string) (string, string, model.ReasoningLevel, bool) {
	if variant.ReasoningProfile != nil && variant.ReasoningProfile.Level != nil {
		lv := *variant.ReasoningProfile.Level
		slug := reasoningSlug(lv)
		if prefix, ok := strings.CutSuffix(catalogKey, "-"+slug); ok && prefix != "" {
			return prefix, slug, lv, true
		}
	}
	stripped := model.StripReasoningLevelSuffix(catalogKey)
	if stripped == "" || stripped == catalogKey || !strings.HasPrefix(catalogKey, stripped+"-") {
		return "", "", "", false
	}
	suffix := strings.TrimPrefix(catalogKey, stripped+"-")
	if suffix == "" {
		return "", "", "", false
	}
	lv, _ := model.ParseReasoningLevelKey(suffix)
	return stripped, suffix, lv, true
}

func thinkingLevelDisplayName(level model.ReasoningLevel, suffix string) string {
	switch level {
	case model.ReasoningLevelOff:
		return "Off"
	case model.ReasoningLevelLow:
		return "Low"
	case model.ReasoningLevelMedium:
		return "Medium"
	case model.ReasoningLevelHigh:
		return "High"
	case model.ReasoningLevelXHigh:
		return "Extra High"
	case model.ReasoningLevelMax:
		return "Max"
	case model.ReasoningLevelAdaptive:
		return "Adaptive"
	case model.ReasoningLevelAuto:
		return "Auto"
	}
	if label := strings.TrimSpace(model.ReasoningLevelLabel(level)); label != "" && level != "" {
		return label
	}
	if len(suffix) == 0 {
		return ""
	}
	return strings.ToUpper(suffix[:1]) + suffix[1:]
}

func thinkingLevelSortOrder(level model.ReasoningLevel, suffix string) int {
	switch level {
	case model.ReasoningLevelOff:
		return 0
	case model.ReasoningLevelLow:
		return 1
	case model.ReasoningLevelMedium:
		return 2
	case model.ReasoningLevelHigh:
		return 3
	case model.ReasoningLevelXHigh:
		return 4
	case model.ReasoningLevelMax:
		return 5
	case model.ReasoningLevelAdaptive:
		return 6
	case model.ReasoningLevelAuto:
		return 7
	}
	if suffix == "minimal" || suffix == "extra-low" {
		return 0
	}
	return 8
}

func thinkingLevelDefaultRank(level model.ReasoningLevel, _ string) int {
	switch level {
	case model.ReasoningLevelMedium:
		return 0
	case model.ReasoningLevelHigh:
		return 1
	case model.ReasoningLevelLow:
		return 2
	case model.ReasoningLevelXHigh:
		return 3
	case model.ReasoningLevelMax:
		return 4
	case model.ReasoningLevelAdaptive:
		return 5
	case model.ReasoningLevelAuto:
		return 6
	case model.ReasoningLevelOff:
		return 7
	default:
		return 8
	}
}

// catalogKeyOf 返回条目的 catalogKey，优先 catalogKey 字段。
func catalogKeyOf(entry jsonwire.Object) string {
	if v, ok := entry.String("catalogKey"); ok {
		return v
	}
	return catalogModelIDOf(entry)
}

// catalogModelIDOf 返回条目的目录模型 ID。
func catalogModelIDOf(entry jsonwire.Object) string {
	if v, ok := entry.String("id"); ok {
		return model.NormalizeModelID(v)
	}
	return ""
}

// entryKeyOf 返回条目在 models 字典中的键。
func entryKeyOf(entry jsonwire.Object) string {
	if v, ok := entry.String("catalogKey"); ok && v != "" {
		return v
	}
	if v, ok := entry.String("id"); ok && v != "" {
		return v
	}
	return catalogModelIDOf(entry)
}

func agentRoleIDs(entries []jsonwire.Object) (agentIDs, otherIDs []string) {
	for _, entry := range entries {
		if strings.HasSuffix(catalogKeyOf(entry), "-tiered") {
			continue
		}
		id := entryKeyOf(entry)
		if id == "" {
			continue
		}
		if entryHasRole(entry, "agent") {
			agentIDs = append(agentIDs, id)
		} else {
			otherIDs = append(otherIDs, id)
		}
	}
	return agentIDs, otherIDs
}

func entryHasRole(entry jsonwire.Object, role string) bool {
	for _, r := range toStringList(entry["roles"]) {
		if strings.EqualFold(r, role) {
			return true
		}
	}
	return false
}

func toStringList(raw json.RawMessage) []string {
	items := jsonwire.Array(raw)
	if items == nil {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, value := range items {
		if text, ok := jsonwire.String(value); ok {
			out = append(out, text)
		}
	}
	return out
}
