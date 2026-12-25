package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strings"
	"unicode"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// disambiguateBYOKCatalogDisplayNames 为所有带有效供应商名称的 BYOK 目录条目
// 在模型名（含 Fast）之后、推理档位之前统一追加安全的供应商标识（若名称末尾已带相同标识则不重复追加）；
// 如追加后仍与其他 BYOK 来源或官方目录冲突，再追加短来源标签；不改动模型 ID、槽位或原始配置。
func disambiguateBYOKCatalogDisplayNames(records []byokVariantRecord, doc catalogDocument, excludeCustomKeys []string) {
	if len(records) == 0 {
		return
	}
	official := collectOfficialCatalogDisplayNames(doc, excludeCustomKeys)
	type display struct {
		candidate, suffix string
	}
	names := make([]display, len(records))
	uses := make(displayNameUses, len(records))
	for i, rec := range records {
		raw := strings.TrimSpace(rec.entry.Text("displayName"))
		base := strings.TrimSpace(model.StripDisplayLevelSuffix(raw))
		suffix := strings.TrimPrefix(raw, base)
		label := safeCatalogSourceLabel(rec.provider.Name)
		source := byokDisplaySourceKey(rec)
		candidate := appendBYOKSourceLabel(base, label, rec.variant.Fast)
		names[i] = display{candidate: candidate, suffix: suffix}
		uses.add(candidate, candidate+suffix, source)
	}

	for i, p := range names {
		base := p.candidate
		if uses.conflicts(base, base+p.suffix, official) {
			base += " #" + shortCatalogSourceTag(records[i])
		}
		records[i].entry["displayName"] = jsonwire.Scalar(base + p.suffix)
		records[i].groupDisplayName = base
	}
}

func appendBYOKSourceLabel(base, label string, fast bool) string {
	if base == "" || label == "" {
		return base
	}
	if fast {
		base = strings.TrimSuffix(base, " Fast")
	}
	if strings.EqualFold(base, label) {
		if fast {
			return base + " Fast"
		}
		return base
	}
	if i := strings.LastIndex(base, "·"); i >= 0 && strings.EqualFold(strings.TrimSpace(base[i+len("·"):]), label) {
		base = strings.TrimSpace(base[:i])
	}
	if fast {
		base += " Fast"
	}
	return base + " · " + label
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

func (uses displayNameUses) conflicts(base, full string, official map[string]bool) bool {
	baseKey, fullKey := normalizeDisplayKey(base), normalizeDisplayKey(full)
	return uses[baseKey].multipleSources || uses[fullKey].fullCount > 1 ||
		official[fullKey] || official[baseKey]
}

func collectOfficialCatalogDisplayNames(doc catalogDocument, excludeCustomKeys []string) map[string]bool {
	out := make(map[string]bool)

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
	doc.visitModels(func(key string, item jsonwire.Object) {
		if excluded[catalogKeyOf(item)] {
			return
		}
		if doc.models != nil && excluded[key] || doc.list != nil && excluded[catalogModelIDOf(item)] {
			return
		}
		recordName(item.Text("displayName"))
	})
	for _, raw := range doc.response.Object("groupedModels") {
		recordName(jsonwire.ViewObject(raw).Text("displayName"))
	}
	return out
}

func byokDisplaySourceKey(rec byokVariantRecord) string {
	if id := strings.TrimSpace(rec.binding.BindingID); id != "" {
		return id
	}
	return strings.TrimSpace(rec.provider.ID) + "\x00" + strings.TrimSpace(rec.binding.ProviderModelID)
}

func safeCatalogSourceLabel(name string) string {
	raw := strings.TrimSpace(name)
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
