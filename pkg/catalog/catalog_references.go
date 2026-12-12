package catalog

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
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

func mergeCatalogEntries(container map[string]any, entries []map[string]any, grouped ...byokModelGroup) map[string]any {
	updated := appendCatalogEntries(container, entries)
	updated = injectRoleReferences(updated, entries)
	updated = injectTieredReferences(updated, entries)
	return injectGroupedModels(updated, grouped)
}

// appendCatalogEntries 把条目合入目录容器。
func appendCatalogEntries(container map[string]any, entries []map[string]any) map[string]any {
	switch models := container["models"].(type) {
	case []any:
		existing := make(map[string]bool, len(models))
		for _, item := range models {
			if m, ok := item.(map[string]any); ok {
				if id := catalogModelIDOf(m); id != "" {
					existing[id] = true
				}
			}
		}
		var additions []any
		for _, e := range entries {
			if strings.HasSuffix(catalogKeyOf(e), "-tiered") {
				continue
			}
			if id := catalogModelIDOf(e); id != "" && existing[id] {
				continue
			}
			additions = append(additions, e)
		}
		out := cloneMap(container)
		out["models"] = append(append([]any{}, models...), additions...)
		return out

	case map[string]any:
		updated := cloneMap(models)
		for _, e := range entries {
			key := entryKeyOf(e)
			if key == "" {
				continue
			}
			trimmed := make(map[string]any, len(e))
			for k, v := range e {
				if k == "id" || k == "name" {
					continue
				}
				trimmed[k] = v
			}
			updated[key] = trimmed
		}
		out := cloneMap(container)
		out["models"] = updated
		return out

	default:
		out := cloneMap(container)
		var items []any
		for _, e := range entries {
			items = append(items, e)
		}
		out["models"] = items
		return out
	}
}

// injectRoleReferences 仅把 agent 角色条目写入排序分组。
func injectRoleReferences(container map[string]any, entries []map[string]any) map[string]any {
	out := cloneMap(container)

	agentIDs, nonAgentIDs := agentRoleIDs(entries)
	sorts, ok := out["agentModelSorts"].([]any)
	if !ok {
		return out
	}
	if len(agentIDs) == 0 {
		return out
	}

	for i, raw := range sorts {
		sortObject, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		groups, ok := sortObject["groups"].([]any)
		if !ok {
			continue
		}
		newGroups := make([]any, 0, len(groups))
		for _, g := range groups {
			groupObject, ok := g.(map[string]any)
			if !ok {
				newGroups = append(newGroups, g)
				continue
			}
			current := toStringList(groupObject["modelIds"])
			current = removeAllStrings(current, nonAgentIDs)
			for _, id := range agentIDs {
				if !slices.Contains(current, id) {
					current = append(current, id)
				}
			}
			newGroup := cloneMap(groupObject)
			newGroup["modelIds"] = current
			newGroups = append(newGroups, newGroup)
		}
		newSort := cloneMap(sortObject)
		newSort["groups"] = newGroups
		sorts[i] = newSort
	}

	out["agentModelSorts"] = sorts
	return out
}

// injectTieredReferences 写入自定义分层档位引用（不再篡改官方 flash/pro/flashLite 档位）。
func injectTieredReferences(container map[string]any, entries []map[string]any) map[string]any {
	if _, ok := container["models"].(map[string]any); !ok {
		return container
	}

	var tieredIDs []string
	for _, e := range entries {
		key := catalogKeyOf(e)
		if strings.HasSuffix(key, "-tiered") {
			if !slices.Contains(tieredIDs, key) {
				tieredIDs = append(tieredIDs, key)
			}
		}
	}

	if len(tieredIDs) == 0 {
		return container
	}

	out := cloneMap(container)
	current, _ := out["tieredModelIds"].(map[string]any)
	if current == nil {
		current = map[string]any{}
	} else {
		current = cloneMap(current)
	}

	existing := toStringList(current["custom"])
	for _, id := range tieredIDs {
		if !slices.Contains(existing, id) {
			existing = append(existing, id)
		}
	}
	current["custom"] = existing

	out["tieredModelIds"] = current
	return out
}

// injectGroupedModels 将多推理档位的 BYOK 变体写入宿主原生 groupedModels，
// 使模型选择器将其折叠为带思考强度子菜单的单行条目；不覆盖已存在的官方分组。
func injectGroupedModels(container map[string]any, groups []byokModelGroup) map[string]any {
	if len(groups) == 0 {
		return container
	}
	if _, ok := container["models"].(map[string]any); !ok {
		return container
	}

	out := cloneMap(container)
	grouped, _ := out["groupedModels"].(map[string]any)
	if grouped == nil {
		grouped = map[string]any{}
	} else {
		grouped = cloneMap(grouped)
	}

	added := false
	for _, group := range groups {
		if group.GroupKey == "" || len(group.Levels) < 2 {
			continue
		}
		if _, exists := grouped[group.GroupKey]; exists {
			continue
		}
		levels := make([]any, 0, len(group.Levels))
		for _, lv := range group.Levels {
			levels = append(levels, map[string]any{
				"thinkingSuffix":      lv.Suffix,
				"thinkingDisplayName": lv.DisplayName,
			})
		}
		entry := map[string]any{
			"displayName":             group.DisplayName,
			"supportedThinkingLevels": levels,
		}
		if group.DefaultSuffix != "" {
			entry["defaultThinkingSuffix"] = group.DefaultSuffix
		}
		grouped[group.GroupKey] = entry
		added = true
	}
	if !added {
		return container
	}

	out["groupedModels"] = grouped
	return out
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
				if dn, _ := rec.entry["displayName"].(string); dn != "" {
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
func catalogKeyOf(entry map[string]any) string {
	if v, ok := entry["catalogKey"].(string); ok {
		return v
	}
	return catalogModelIDOf(entry)
}

// catalogModelIDOf 返回条目的目录模型 ID。
func catalogModelIDOf(entry map[string]any) string {
	if v, ok := entry["id"].(string); ok {
		return model.NormalizeModelID(v)
	}
	return ""
}

// entryKeyOf 返回条目在 models 字典中的键。
func entryKeyOf(entry map[string]any) string {
	if v, ok := entry["catalogKey"].(string); ok && v != "" {
		return v
	}
	if v, ok := entry["id"].(string); ok && v != "" {
		return v
	}
	return catalogModelIDOf(entry)
}

func agentRoleIDs(entries []map[string]any) (agentIDs, otherIDs []string) {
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

func entryHasRole(entry map[string]any, role string) bool {
	for _, r := range toStringList(entry["roles"]) {
		if strings.EqualFold(r, role) {
			return true
		}
	}
	return false
}

func toStringList(v any) []string {
	switch raw := v.(type) {
	case []string:
		return append([]string{}, raw...)
	case []any:
		out := make([]string, 0, len(raw))
		for _, item := range raw {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func removeAllStrings(list []string, removals []string) []string {
	if len(removals) == 0 {
		return list
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if !slices.Contains(removals, item) {
			out = append(out, item)
		}
	}
	return out
}

func cloneMap(src map[string]any) map[string]any {
	if src == nil {
		return map[string]any{}
	}
	return maps.Clone(src)
}
