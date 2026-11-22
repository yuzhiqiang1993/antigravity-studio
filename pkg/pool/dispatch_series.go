package pool

import (
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

var (
	rawProviderAliasPattern = regexp.MustCompile(`^model_(?:google|openai|anthropic)_`)
	imageWordPattern        = regexp.MustCompile(`(?i)\bimage\b`)
	displayLevelTokens      = []string{
		"thinking", "adaptive", "x-high", "x_high", "xhigh",
		"medium", "auto", "custom", "default", "high", "max", "low", "off", "minimal",
	}
)

func isDispatchAuxOrInternalID(raw string) bool {
	lower := strings.ToLower(model.NormalizeModelID(raw))
	if lower == "" {
		return true
	}
	prefixes := []string{
		"tab_", "chat_", "internal_", "byok-", "variant-", "binding-",
		"catalog-", "runtime-", "checkpointer", "summarizer",
	}
	for _, prefix := range prefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func pickPreferredSeriesID(candidates ...string) string {
	fallback := ""
	for _, cand := range candidates {
		trimmed := strings.TrimSpace(cand)
		if trimmed == "" || isPlaceholderModelID(model.NormalizeModelID(trimmed)) || isDispatchAuxOrInternalID(trimmed) {
			continue
		}
		lower := strings.ToLower(model.NormalizeModelID(trimmed))
		if !rawProviderAliasPattern.MatchString(lower) {
			return trimmed
		}
		if fallback == "" {
			fallback = trimmed
		}
	}
	return fallback
}

func cleanSeriesDisplayName(displayName, fallbackKey string) string {
	text := strings.TrimSpace(displayName)
	if text == "" {
		return fallbackKey
	}
	for {
		lower := strings.ToLower(text)
		changed := false
		for _, tok := range displayLevelTokens {
			paren := "(" + tok
			if idx := strings.LastIndex(lower, paren); idx >= 0 && strings.HasSuffix(lower, ")") {
				text = strings.TrimSpace(text[:idx])
				changed = true
				break
			}
			suffix := " " + tok
			if strings.HasSuffix(lower, suffix) {
				text = strings.TrimSpace(text[:len(text)-len(suffix)])
				changed = true
				break
			}
		}
		if !changed {
			break
		}
	}
	if text == "" {
		return fallbackKey
	}
	return text
}

func inferDispatchFamily(seriesKey, hint string) string {
	lower := strings.ToLower(seriesKey + " " + hint)
	switch {
	case strings.Contains(lower, "claude"),
		strings.Contains(lower, "anthropic"),
		strings.Contains(lower, "sonnet"),
		strings.Contains(lower, "opus"),
		strings.Contains(lower, "haiku"):
		return "claude"
	case strings.Contains(lower, "gemini"),
		strings.Contains(lower, "gemma"),
		strings.Contains(lower, "gecko"),
		strings.Contains(lower, "google"),
		strings.Contains(lower, "vertex"):
		return "gemini"
	default:
		return "other"
	}
}

func isMainCatalogAgentModel(item model.OfficialCatalogModel, catalogHasRoles bool) bool {
	if item.IsDeprecated || !item.IsRecommended {
		return false
	}
	if len(item.Roles) > 0 {
		for _, role := range item.Roles {
			if role == "agent" {
				return true
			}
		}
		return false
	}
	if catalogHasRoles {
		return false
	}
	if item.AgentSortOrder != nil {
		return true
	}
	rawID := pickPreferredSeriesID(item.CatalogModelID, item.CanonicalModelID, item.BaseModelID, item.RuntimeModelID)
	lowerID := strings.ToLower(model.NormalizeModelID(rawID))
	return !isImageSeries(lowerID, item.DisplayName)
}

func isImageSeries(lowerID, displayName string) bool {
	return strings.Contains(lowerID, "-image") || strings.HasSuffix(lowerID, "_image") ||
		strings.Contains(lowerID, "imagen") || imageWordPattern.MatchString(displayName)
}

type dispatchSeriesEntry struct {
	seriesKey    string
	displayName  string
	family       string
	hasActive    bool
	hasDisabled  bool
	minSortOrder int64
	hasSortOrder bool
	aliases      map[string]struct{}
}

type dispatchSeriesIndex struct {
	byKey         map[string]*dispatchSeriesEntry
	aliasToSeries map[string]string
}

func (index dispatchSeriesIndex) ensureEntry(rawID, displayName string, sortOrder *int64, aliases []string, hint string) *dispatchSeriesEntry {
	key := model.ModelSeriesKey(rawID)
	if key == "" || isPlaceholderModelID(key) || isDispatchAuxOrInternalID(key) {
		return nil
	}
	entry, ok := index.byKey[key]
	if !ok {
		entry = &dispatchSeriesEntry{
			seriesKey:    key,
			displayName:  cleanSeriesDisplayName(displayName, key),
			family:       inferDispatchFamily(key, hint),
			minSortOrder: math.MaxInt64,
			aliases:      map[string]struct{}{key: {}},
		}
		index.byKey[key] = entry
	}
	if cleaned := cleanSeriesDisplayName(displayName, ""); cleaned != "" {
		if entry.displayName == entry.seriesKey || len(cleaned) < len(entry.displayName) {
			entry.displayName = cleaned
		}
	}
	if entry.family == "other" && hint != "" {
		if inferred := inferDispatchFamily(key, hint); inferred != "other" {
			entry.family = inferred
		}
	}
	if sortOrder != nil {
		if !entry.hasSortOrder || *sortOrder < entry.minSortOrder {
			entry.minSortOrder = *sortOrder
			entry.hasSortOrder = true
		}
	}
	for _, a := range aliases {
		if norm := model.NormalizeModelID(a); norm != "" {
			entry.aliases[norm] = struct{}{}
			index.aliasToSeries[strings.ToLower(norm)] = key
		}
	}
	return entry
}

func buildDispatchSeriesOptions(
	catalogModels []model.OfficialCatalogModel,
	quotas map[string]model.AccountQuotaSnapshot,
	existingConfiguredIDs []string,
) []model.DispatchModelSeriesOption {
	index := dispatchSeriesIndex{byKey: make(map[string]*dispatchSeriesEntry), aliasToSeries: make(map[string]string)}
	hasAnyAgentSort := false
	for _, snap := range quotas {
		if snapshotHasAgentSortOrder(&snap) {
			hasAnyAgentSort = true
			break
		}
	}

	catalogHasRoles, catalogKnown, catalogMain := catalogSeriesMembership(catalogModels)
	index.addQuotaSeries(quotas, hasAnyAgentSort, catalogKnown, catalogMain)
	index.addCatalogSeries(catalogModels, catalogHasRoles, hasAnyAgentSort)
	configuredKeys := map[string]bool{}
	for _, raw := range existingConfiguredIDs {
		if k := model.ModelSeriesKey(raw); k != "" {
			configuredKeys[k] = true
		}
	}

	// 3. 保留用户已保存但当前快照暂缺的系列（支持回显与清除）
	for _, configured := range existingConfiguredIDs {
		index.ensureEntry(configured, "", nil, nil, "")
	}

	return index.options(configuredKeys)
}

func catalogSeriesMembership(catalogModels []model.OfficialCatalogModel) (bool, map[string]bool, map[string]bool) {
	catalogHasRoles := false
	for _, item := range catalogModels {
		if len(item.Roles) > 0 {
			catalogHasRoles = true
			break
		}
	}
	catalogMainKeys := map[string]bool{}
	catalogKnownKeys := map[string]bool{}
	for _, item := range catalogModels {
		rawID := pickPreferredSeriesID(item.CatalogModelID, item.CanonicalModelID, item.BaseModelID, item.RuntimeModelID)
		key := model.ModelSeriesKey(rawID)
		if key == "" {
			continue
		}
		catalogKnownKeys[key] = true
		if isMainCatalogAgentModel(item, catalogHasRoles) {
			catalogMainKeys[key] = true
		}
	}

	return catalogHasRoles, catalogKnownKeys, catalogMainKeys
}

func (index dispatchSeriesIndex) addQuotaSeries(quotas map[string]model.AccountQuotaSnapshot, hasAnyAgentSort bool, catalogKnown, catalogMain map[string]bool) {
	// 1. 优先从真实账号配额快照提取各账号可选 Agent 模型
	for _, snap := range quotas {
		if len(snap.Models) == 0 {
			continue
		}
		snapHasSorts := snapshotHasAgentSortOrder(&snap)
		if hasAnyAgentSort && !snapHasSorts {
			continue
		}
		for _, m := range snap.Models {
			if m.IsInternal || m.IsDeprecated || (m.IsRecommended != nil && !*m.IsRecommended) {
				continue
			}
			if snapHasSorts && m.AgentSortOrder == nil {
				continue
			}
			primaryID := pickPreferredSeriesID(m.ID, m.RuntimeModelID)
			if primaryID == "" {
				continue
			}
			seriesKey := model.ModelSeriesKey(primaryID)
			if m.IsRecommended == nil && catalogKnown[seriesKey] && !catalogMain[seriesKey] {
				continue
			}
			if (m.Window == model.QuotaWindowWeekly || m.Window == model.QuotaWindowFiveHour || m.Window == model.QuotaWindowDaily) &&
				(strings.HasSuffix(primaryID, "-weekly") || strings.HasSuffix(primaryID, "-5h")) {
				continue
			}
			lowerID := strings.ToLower(model.NormalizeModelID(primaryID))
			if !snapHasSorts && isImageSeries(lowerID, m.DisplayName) {
				continue
			}
			if rawProviderAliasPattern.MatchString(lowerID) {
				continue
			}
			famHint := ""
			if m.Family != nil {
				famHint = *m.Family
			}
			var sortOrder *int64
			if m.AgentSortOrder != nil {
				v := int64(*m.AgentSortOrder)
				sortOrder = &v
			}
			entry := index.ensureEntry(primaryID, m.DisplayName, sortOrder, []string{m.ID, m.RuntimeModelID}, famHint)
			if entry == nil {
				continue
			}
			if m.Disabled {
				entry.hasDisabled = true
			} else {
				entry.hasActive = true
			}
		}
	}

}

func (index dispatchSeriesIndex) addCatalogSeries(catalogModels []model.OfficialCatalogModel, catalogHasRoles, hasAnyAgentSort bool) {
	// 2. 官方目录补充别名、排序与回退清单
	for _, item := range catalogModels {
		if !isMainCatalogAgentModel(item, catalogHasRoles) {
			continue
		}
		rawID := pickPreferredSeriesID(item.CatalogModelID, item.CanonicalModelID, item.BaseModelID, item.RuntimeModelID)
		if rawID == "" || rawProviderAliasPattern.MatchString(strings.ToLower(model.NormalizeModelID(rawID))) {
			continue
		}
		allIDs := []string{item.CatalogModelID, item.CanonicalModelID, item.BaseModelID, item.RuntimeModelID}
		hint := strings.TrimSpace(item.ProviderVendor + " " + item.CatalogAPIProvider)
		if hasAnyAgentSort {
			matched := ""
			for _, id := range allIDs {
				if norm := strings.ToLower(model.NormalizeModelID(id)); norm != "" {
					if k, ok := index.aliasToSeries[norm]; ok && index.byKey[k] != nil {
						matched = k
						break
					}
				}
				if k := model.ModelSeriesKey(id); k != "" && index.byKey[k] != nil {
					matched = k
					break
				}
			}
			if matched != "" {
				index.ensureEntry(matched, item.DisplayName, item.AgentSortOrder, allIDs, hint)
			}
			continue
		}
		if entry := index.ensureEntry(rawID, item.DisplayName, item.AgentSortOrder, allIDs, hint); entry != nil {
			entry.hasActive = true
		}
	}

}

func isEntryConfigured(entry *dispatchSeriesEntry, configuredKeys map[string]bool) bool {
	if configuredKeys[entry.seriesKey] {
		return true
	}
	for alias := range entry.aliases {
		if k := model.ModelSeriesKey(alias); k != "" && configuredKeys[k] {
			return true
		}
	}
	return false
}

func mergeEquivalentSeriesEntries(byKey map[string]*dispatchSeriesEntry, configuredKeys map[string]bool) []*dispatchSeriesEntry {
	entries := make([]*dispatchSeriesEntry, 0, len(byKey))
	for _, entry := range byKey {
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		ci, cj := configuredKeys[entries[i].seriesKey], configuredKeys[entries[j].seriesKey]
		if ci != cj {
			return ci
		}
		gi := strings.Contains(strings.ToLower(entries[i].seriesKey), "-g1-")
		gj := strings.Contains(strings.ToLower(entries[j].seriesKey), "-g1-")
		if gi != gj {
			return !gi
		}
		return entries[i].seriesKey < entries[j].seriesKey
	})

	merged := make([]*dispatchSeriesEntry, 0, len(entries))
	byDisplay := make(map[string]*dispatchSeriesEntry, len(entries))
	for _, entry := range entries {
		disp := strings.TrimSpace(entry.displayName)
		canMerge := entry.family != "other" && disp != "" && !strings.EqualFold(disp, entry.seriesKey)
		if !canMerge {
			merged = append(merged, entry)
			continue
		}
		mergeKey := entry.family + "\x00" + strings.ToLower(disp)
		primary, exists := byDisplay[mergeKey]
		if !exists {
			byDisplay[mergeKey] = entry
			merged = append(merged, entry)
			continue
		}
		primary.hasActive = primary.hasActive || entry.hasActive
		primary.hasDisabled = primary.hasDisabled || entry.hasDisabled
		if entry.hasSortOrder && (!primary.hasSortOrder || entry.minSortOrder < primary.minSortOrder) {
			primary.minSortOrder = entry.minSortOrder
			primary.hasSortOrder = true
		}
		primary.aliases[entry.seriesKey] = struct{}{}
		for alias := range entry.aliases {
			primary.aliases[alias] = struct{}{}
		}
	}
	return merged
}

func (index dispatchSeriesIndex) options(configuredKeys map[string]bool) []model.DispatchModelSeriesOption {
	entries := mergeEquivalentSeriesEntries(index.byKey, configuredKeys)
	out := make([]model.DispatchModelSeriesOption, 0, len(entries))
	for _, entry := range entries {
		if !entry.hasActive && !isEntryConfigured(entry, configuredKeys) {
			continue
		}
		aliases := make([]string, 0, len(entry.aliases))
		for a := range entry.aliases {
			aliases = append(aliases, a)
		}
		sort.Strings(aliases)
		var sortOrder *int64
		if entry.hasSortOrder {
			v := entry.minSortOrder
			sortOrder = &v
		}
		out = append(out, model.DispatchModelSeriesOption{
			SeriesKey:               entry.seriesKey,
			DisplayName:             entry.displayName,
			Family:                  entry.family,
			HasActiveAccountSupport: entry.hasActive,
			OnlyInDisabledSnapshots: !entry.hasActive && entry.hasDisabled,
			SortOrder:               sortOrder,
			Aliases:                 aliases,
		})
	}

	familyRank := func(f string) int {
		switch f {
		case "claude":
			return 0
		case "gemini":
			return 1
		default:
			return 2
		}
	}
	sort.Slice(out, func(i, j int) bool {
		oi, oj := int64(math.MaxInt64), int64(math.MaxInt64)
		if out[i].SortOrder != nil {
			oi = *out[i].SortOrder
		}
		if out[j].SortOrder != nil {
			oj = *out[j].SortOrder
		}
		if oi != oj {
			return oi < oj
		}
		if fi, fj := familyRank(out[i].Family), familyRank(out[j].Family); fi != fj {
			return fi < fj
		}
		return out[i].DisplayName < out[j].DisplayName
	})
	return out
}
