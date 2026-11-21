package catalog

import (
	"maps"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func mergeCatalogEntries(container map[string]any, entries []map[string]any) map[string]any {
	updated := appendCatalogEntries(container, entries)
	return injectTieredReferences(injectRoleReferences(updated, entries), entries)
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
