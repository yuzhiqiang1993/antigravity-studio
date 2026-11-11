package store

import (
	"regexp"
	"strings"
	"sync"
)

var (
	internalResponseSuffixRegex = regexp.MustCompile(`(?i)-(?:control|safety(?:-[a-z0-9]+)*|exp(?:-[a-z0-9]+)*|n)$`)
	reasoningSuffixRegex2       = regexp.MustCompile(`(?i)-(?:extra-low|adaptive|x-high|x_high|xhigh|medium|standard|minimal|thinking|direct|default|auto|high|max|low|off)$`)
	resolvedModelIdentityCache  sync.Map
)

type resolvedModelIdentity struct {
	revision     uint64
	canonicalID  string
	displayName  string
	uncertain    bool
	officialKeys []string
	isOfficial   bool
}

// ResolveModelIdentity 不以展示名推断身份；全部解析依赖动态注册表与纯结构语法规则。
func ResolveModelIdentity(rawModelID, rawDisplayName string) (canonicalID, displayName string) {
	info := resolveModelIdentityCached(rawModelID)
	return info.canonicalID, info.displayName
}

func resolveModelIdentityCached(rawModelID string) resolvedModelIdentity {
	rev := UsageIdentityRevision()
	if len(rawModelID) <= 256 {
		if cached, ok := resolvedModelIdentityCache.Load(rawModelID); ok {
			if info, ok := cached.(resolvedModelIdentity); ok && info.revision == rev {
				return info
			}
		}
	}
	canonicalID, displayName, isOfficial := computeModelIdentity(rawModelID)
	uncertain := canonicalID == "unknown" || isPlaceholderOrEmpty(canonicalID)
	keys := []string{rawModelID}
	if canonicalID != rawModelID {
		keys = append(keys, canonicalID)
	}
	if isOfficial {
		switch {
		case strings.HasPrefix(canonicalID, "gemini-"):
			keys = append(keys, "google/"+canonicalID)
		case strings.HasPrefix(canonicalID, "claude-"):
			keys = append(keys, "anthropic/"+canonicalID)
		case strings.HasPrefix(canonicalID, "gpt-"):
			keys = append(keys, "openai/"+canonicalID)
		}
	}
	info := resolvedModelIdentity{
		revision:     rev,
		canonicalID:  canonicalID,
		displayName:  displayName,
		uncertain:    uncertain,
		officialKeys: keys,
		isOfficial:   isOfficial,
	}
	if len(rawModelID) <= 256 {
		resolvedModelIdentityCache.Store(rawModelID, info)
	}
	return info
}

func computeModelIdentity(rawModelID string) (canonicalID, displayName string, isOfficial bool) {
	id := strings.TrimSpace(rawModelID)
	if id == "" || strings.EqualFold(id, "unknown") {
		return "unknown", "未知模型", false
	}

	reg := DefaultOfficialIdentityRegistry()
	if placeholderKeyRegex.MatchString(strings.TrimPrefix(strings.ToLower(id), "models/")) {
		if canon, ok := reg.LookupPlaceholder(id); ok {
			return canon, reg.ResolveCanonicalDisplayName(canon), true
		}
		return id, id, false
	}

	candidate := strings.ToLower(id)
	// models/ 是官方资源前缀；任意服务商命名空间（包括 BYOK）必须保留。
	candidate = strings.TrimPrefix(candidate, "models/")
	if strings.Contains(candidate, "/") {
		return id, id, false
	}

	// 仅当动态注册表精确命中官方全名（如上游下发含 trial 的正式模型或内部 ID）时才视作官方。
	if canon, ok := reg.resolveAliasOrExact(candidate); ok {
		return canon, reg.ResolveCanonicalDisplayName(canon), true
	}
	if strings.Contains(candidate, "trial") {
		return id, id, false
	}

	base := stripOfficialModelSuffixes(candidate)
	if reg.IsOfficialCanonical(base) {
		return base, reg.ResolveCanonicalDisplayName(base), true
	}
	return id, id, false
}

func usageIdentityUncertain(rawID string) bool {
	return resolveModelIdentityCached(rawID).uncertain
}

func officialUsagePriceKeysReadOnly(rawID string) []string {
	return resolveModelIdentityCached(rawID).officialKeys
}

func isKnownOfficialModelIdentity(rawID string) bool {
	return resolveModelIdentityCached(rawID).isOfficial
}
