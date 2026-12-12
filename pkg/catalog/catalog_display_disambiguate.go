package catalog

import (
	"crypto/sha256"
	"encoding/hex"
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
	official := collectOfficialCatalogDisplayNames(container, excludeCustomKeys)
	type display struct {
		base, suffix, full, source string
		candidate                  string
		conflict                   bool
	}
	names := make([]display, len(records))
	uses := make(displayNameUses, len(records))
	for i, rec := range records {
		raw, _ := rec.entry["displayName"].(string)
		raw = strings.TrimSpace(raw)
		base, suffix := splitBYOKDisplaySuffix(raw, rec.variant.Fast)
		source := byokDisplaySourceKey(rec)
		names[i] = display{base: base, suffix: suffix, full: raw, source: source}
		uses.add(base, raw, source)
	}

	// 只有冲突的名称才追加供应商。第二轮仍需计入未改名的条目。
	anyConflict := false
	for i := range names {
		p := &names[i]
		if uses.conflicts(p.base, p.full, records[i].variant.Fast, official) {
			p.conflict = true
			anyConflict = true
		}
	}
	if !anyConflict {
		return
	}

	clear(uses)
	for i := range names {
		p := &names[i]
		p.candidate = p.base
		if p.conflict {
			if label := safeCatalogSourceLabel(records[i].provider); label != "" {
				p.candidate += " · " + label
			}
		}
		uses.add(p.candidate, p.candidate+p.suffix, p.source)
	}
	for i, p := range names {
		if !p.conflict {
			continue
		}
		base := p.candidate
		fast := records[i].variant.Fast
		if base == p.base || uses.conflicts(base, base+p.suffix, fast, official) {
			base += " #" + shortCatalogSourceTag(records[i])
		}
		records[i].entry["displayName"] = base + p.suffix
		if fast {
			base += " Fast"
		}
		records[i].groupDisplayName = base
	}
}

// 同一来源可以共用基础名，但完整名必须唯一。
type displayNameUses map[string]struct {
	source          string
	multipleSources bool
	fullCount       int
}

func (uses displayNameUses) add(base, full, source string) {
	if key := normalizeDisplayKey(base); key != "" {
		item := uses[key]
		if item.source != "" && item.source != source {
			item.multipleSources = true
		}
		item.source = source
		uses[key] = item
	}
	if key := normalizeDisplayKey(full); key != "" {
		item := uses[key]
		item.fullCount++
		uses[key] = item
	}
}

func (uses displayNameUses) conflicts(base, full string, fast bool, official map[string]bool) bool {
	baseKey, fullKey := normalizeDisplayKey(base), normalizeDisplayKey(full)
	return uses[baseKey].multipleSources || uses[fullKey].fullCount > 1 ||
		official[fullKey] || official[baseKey] || (fast && official[normalizeDisplayKey(base+" Fast")])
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
