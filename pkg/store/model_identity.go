package store

import (
	"regexp"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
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
	var keys []string
	addKey := func(k string) {
		k = strings.TrimSpace(k)
		if k == "" {
			return
		}
		for _, existing := range keys {
			if existing == k {
				return
			}
		}
		keys = append(keys, k)
	}
	addOfficialWithVendor := func(id string) {
		addKey(id)
		if vendor := officialVendorPrefix(id); vendor != "" {
			addKey(vendor + "/" + id)
		}
	}
	addKey(rawModelID)
	if isOfficial {
		addOfficialWithVendor(canonicalID)
		for _, fb := range DefaultOfficialIdentityRegistry().PricingFallbackKeys(canonicalID) {
			addOfficialWithVendor(fb)
		}
		// 冷启动无目录缓存时，已知官方编排/安全审查别名沿用其底层模型计价键。
		lowerCanon := strings.ToLower(canonicalID)
		if base, ok := strings.CutSuffix(lowerCanon, "-sonar"); ok && base != "" {
			addOfficialWithVendor(base)
		}
		switch lowerCanon {
		case "gemini-flash-worker-agy":
			addOfficialWithVendor("gemini-4-hydrogen")
		case "gemini-pro-orchestrator-g1-pro":
			addOfficialWithVendor("gemini-4-argon")
		case "gemini-pro-orchestrator-neon":
			addOfficialWithVendor("gemini-4-neon")
		}
		if !strings.HasSuffix(lowerCanon, "-preview") && !strings.HasPrefix(lowerCanon, "tab_") && !strings.HasPrefix(lowerCanon, "chat_") {
			addOfficialWithVendor(canonicalID + "-preview")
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

func officialVendorPrefix(canonicalID string) string {
	lower := strings.ToLower(strings.TrimSpace(canonicalID))
	switch {
	case strings.HasPrefix(lower, "gemini-"):
		return "google"
	case strings.HasPrefix(lower, "claude-"):
		return "anthropic"
	case strings.HasPrefix(lower, "gpt-"):
		return "openai"
	default:
		return ""
	}
}

// BYOKUsagePriceKeys 生成 BYOK 调用的计价键列表，严格限定在服务商命名空间内。
func BYOKUsagePriceKeys(providerConfigID, providerModelID, responseModelID string) []string {
	provider := strings.TrimSpace(providerConfigID)
	providerModel := strings.TrimSpace(providerModelID)
	responseModel := strings.TrimSpace(responseModelID)
	if provider == "" {
		if providerModel != "" {
			return []string{providerModel}
		}
		return nil
	}
	var keys []string
	add := func(k string) {
		k = strings.TrimSpace(k)
		if k == "" {
			return
		}
		for _, existing := range keys {
			if existing == k {
				return
			}
		}
		keys = append(keys, k)
	}
	if responseModel != "" && responseModel != providerModel {
		add(provider + "/" + responseModel)
	}
	if providerModel != "" {
		add(provider + "/" + providerModel)
		if strings.Contains(providerModel, "/") {
			add(providerModel)
		}
	}
	return keys
}

// UsagePriceKeys 为代理流水与 HUD 等单条记录统一解析计价候选键。
func UsagePriceKeys(rawModelID string, isOfficial bool, identity *model.ActivityModelIdentity) []string {
	rawModelID = strings.TrimSpace(rawModelID)
	if !isOfficial && identity != nil {
		if provider := firstUsageString(identity.ProviderConfigID); provider != "" {
			providerModel := firstUsageString(identity.ProviderModelID, identity.RuntimeModelID, &rawModelID)
			responseModel := firstUsageString(identity.ResponseModelID)
			return BYOKUsagePriceKeys(provider, providerModel, responseModel)
		}
	}
	if isOfficial {
		var keys []string
		add := func(k string) {
			k = strings.TrimSpace(k)
			if k == "" {
				return
			}
			for _, existing := range keys {
				if existing == k {
					return
				}
			}
			keys = append(keys, k)
		}
		var candidates []string
		appendCand := func(v string) {
			v = strings.TrimSpace(v)
			if v == "" || isTruncatedResponseModelID(v) {
				return
			}
			for _, existing := range candidates {
				if existing == v {
					return
				}
			}
			candidates = append(candidates, v)
		}
		if identity != nil {
			for _, ptr := range []*string{
				identity.CanonicalModelID,
				identity.ResponseModelID,
				identity.ProviderModelID,
				identity.RuntimeModelID,
				identity.CatalogModelID,
			} {
				if ptr != nil {
					appendCand(*ptr)
				}
			}
		}
		appendCand(rawModelID)
		for _, cand := range candidates {
			add(cand)
		}
		for _, cand := range candidates {
			info := resolveModelIdentityCached(cand)
			if info.isOfficial {
				for _, k := range info.officialKeys {
					add(k)
				}
			}
		}
		if len(keys) == 0 && rawModelID != "" {
			add(rawModelID)
		}
		return keys
	}
	if rawModelID == "" {
		return nil
	}
	return []string{rawModelID}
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
