package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"unicode"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// disambiguateBYOKCatalogDisplayNames 仅在展示名与其他 BYOK 来源或官方目录冲突时，
// 在 Fast / 推理档位后缀前追加安全的供应商标识；不改动模型 ID、槽位或原始配置。
func disambiguateBYOKCatalogDisplayNames(records []byokVariantRecord, container map[string]any, excludeCustomKeys []string) {
	if len(records) == 0 {
		return
	}
	officialNames := collectOfficialCatalogDisplayNames(container, excludeCustomKeys)

	type parsedDisplay struct {
		base      string
		suffix    string
		sourceKey string
		provider  string
		full      string
	}
	parsed := make([]parsedDisplay, len(records))
	baseSources := make(map[string]map[string]struct{}, len(records))
	fullCount := make(map[string]int, len(records))
	for i, rec := range records {
		raw, _ := rec.entry["displayName"].(string)
		raw = strings.TrimSpace(raw)
		base, suffix := splitBYOKDisplaySuffix(raw, rec.variant.Fast)
		src := byokDisplaySourceKey(rec)
		parsed[i] = parsedDisplay{
			base:      base,
			suffix:    suffix,
			sourceKey: src,
			provider:  safeCatalogSourceLabel(rec.provider),
			full:      raw,
		}
		if baseKey := normalizeDisplayKey(base); baseKey != "" {
			if baseSources[baseKey] == nil {
				baseSources[baseKey] = make(map[string]struct{})
			}
			baseSources[baseKey][src] = struct{}{}
		}
		if fullKey := normalizeDisplayKey(raw); fullKey != "" {
			fullCount[fullKey]++
		}
	}

	conflicts := make([]bool, len(records))
	anyConflict := false
	for i, p := range parsed {
		baseKey := normalizeDisplayKey(p.base)
		fullKey := normalizeDisplayKey(p.full)
		fastBaseKey := normalizeDisplayKey(p.base + " Fast")
		if len(baseSources[baseKey]) > 1 || fullCount[fullKey] > 1 ||
			officialNames[fullKey] || officialNames[baseKey] || (records[i].variant.Fast && officialNames[fastBaseKey]) {
			conflicts[i] = true
			anyConflict = true
		}
	}
	if !anyConflict {
		return
	}

	// 第一轮：对冲突条目在后缀前追加安全供应商名称。
	candidateBase := make([]string, len(records))
	candBaseSources := make(map[string]map[string]struct{}, len(records))
	candFullCount := make(map[string]int, len(records))
	for i, p := range parsed {
		base := p.base
		if conflicts[i] && p.provider != "" {
			base = fmt.Sprintf("%s · %s", p.base, p.provider)
		}
		candidateBase[i] = base
		if baseKey := normalizeDisplayKey(base); baseKey != "" {
			if candBaseSources[baseKey] == nil {
				candBaseSources[baseKey] = make(map[string]struct{})
			}
			candBaseSources[baseKey][p.sourceKey] = struct{}{}
		}
		if fullKey := normalizeDisplayKey(base + p.suffix); fullKey != "" {
			candFullCount[fullKey]++
		}
	}

	// 第二轮：若同供应商名或与官方仍撞名，再追加稳定短哈希确保可区分。
	for i, p := range parsed {
		if !conflicts[i] {
			continue
		}
		base := candidateBase[i]
		baseKey := normalizeDisplayKey(base)
		fullKey := normalizeDisplayKey(base + p.suffix)
		fastBaseKey := normalizeDisplayKey(base + " Fast")
		stillConflicting := base == p.base || len(candBaseSources[baseKey]) > 1 || candFullCount[fullKey] > 1 ||
			officialNames[fullKey] || officialNames[baseKey] || (records[i].variant.Fast && officialNames[fastBaseKey])
		if stillConflicting {
			tag := shortCatalogSourceTag(records[i])
			if base == p.base {
				base = fmt.Sprintf("%s #%s", p.base, tag)
			} else {
				base = fmt.Sprintf("%s #%s", base, tag)
			}
		}
		records[i].entry["displayName"] = base + p.suffix
		if records[i].variant.Fast {
			records[i].groupDisplayName = base + " Fast"
		} else {
			records[i].groupDisplayName = base
		}
	}
}

func collectOfficialCatalogDisplayNames(container map[string]any, excludeCustomKeys []string) map[string]bool {
	out := make(map[string]bool)
	if container == nil {
		return out
	}
	excluded := make(map[string]bool, len(excludeCustomKeys))
	for _, k := range excludeCustomKeys {
		if k != "" {
			excluded[k] = true
		}
	}
	recordName := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		out[normalizeDisplayKey(raw)] = true
		if stripped := strings.TrimSpace(model.StripDisplayLevelSuffix(raw)); stripped != "" {
			out[normalizeDisplayKey(stripped)] = true
		}
	}
	switch models := container["models"].(type) {
	case map[string]any:
		for key, val := range models {
			if excluded[key] {
				continue
			}
			item, ok := val.(map[string]any)
			if !ok {
				continue
			}
			if excluded[catalogKeyOf(item)] {
				continue
			}
			if dn, _ := item["displayName"].(string); dn != "" {
				recordName(dn)
			}
		}
	case []any:
		for _, val := range models {
			item, ok := val.(map[string]any)
			if !ok {
				continue
			}
			if excluded[catalogKeyOf(item)] || excluded[catalogModelIDOf(item)] {
				continue
			}
			if dn, _ := item["displayName"].(string); dn != "" {
				recordName(dn)
			}
		}
	}
	if grouped, ok := container["groupedModels"].(map[string]any); ok {
		for _, val := range grouped {
			if item, ok := val.(map[string]any); ok {
				if dn, _ := item["displayName"].(string); dn != "" {
					recordName(dn)
				}
			}
		}
	}
	return out
}

func splitBYOKDisplaySuffix(displayName string, fast bool) (base, suffix string) {
	trimmed := strings.TrimSpace(displayName)
	if trimmed == "" {
		return "", ""
	}
	withoutLevel := strings.TrimSpace(model.StripDisplayLevelSuffix(trimmed))
	levelSuffix := ""
	if len(withoutLevel) < len(trimmed) && strings.HasPrefix(trimmed, withoutLevel) {
		levelSuffix = trimmed[len(withoutLevel):]
	}
	base = withoutLevel
	if fast && len(base) > len(" Fast") && strings.EqualFold(base[len(base)-len(" Fast"):], " Fast") {
		fastSuffix := base[len(base)-len(" Fast"):]
		base = strings.TrimSpace(base[:len(base)-len(" Fast")])
		return base, fastSuffix + levelSuffix
	}
	return base, levelSuffix
}

func byokDisplaySourceKey(rec byokVariantRecord) string {
	if id := strings.TrimSpace(rec.binding.BindingID); id != "" {
		return id
	}
	return strings.TrimSpace(rec.provider.ID) + "\x00" + strings.TrimSpace(rec.binding.ProviderModelID)
}

func safeCatalogSourceLabel(provider model.Provider) string {
	raw := strings.TrimSpace(provider.Name)
	if raw == "" {
		return ""
	}
	// 若用户误将完整 URL 填作供应商名称，仅保留主机名，避免暴露路径或凭据。
	if strings.Contains(raw, "://") {
		if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
			raw = u.Hostname()
		} else {
			return ""
		}
	}
	var b strings.Builder
	prevSpace := false
	for _, r := range raw {
		if unicode.IsControl(r) {
			continue
		}
		if unicode.IsSpace(r) {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		prevSpace = false
		b.WriteRune(r)
	}
	cleaned := strings.TrimSpace(b.String())
	if len([]rune(cleaned)) > 40 {
		cleaned = string([]rune(cleaned)[:40])
	}
	return cleaned
}

func shortCatalogSourceTag(rec byokVariantRecord) string {
	sum := sha256.Sum256([]byte(
		strings.TrimSpace(rec.provider.ID) + "\x00" +
			strings.TrimSpace(rec.binding.BindingID) + "\x00" +
			strings.TrimSpace(rec.binding.ProviderModelID),
	))
	return hex.EncodeToString(sum[:3])
}

func normalizeDisplayKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
