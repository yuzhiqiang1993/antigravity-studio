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

// ResolvedModelIdentity 表示缓存后的模型身份解析结果（供用量聚合等下游读取）。
type ResolvedModelIdentity struct {
	revision     uint64
	CanonicalID  string
	DisplayName  string
	Uncertain    bool
	OfficialKeys []string
	IsOfficial   bool
}

// FirstUsageString 返回首个非空去空白字符串指针的内容。
func FirstUsageString(values ...*string) string {
	for _, value := range values {
		if value != nil {
			if trimmed := strings.TrimSpace(*value); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}

// ResolveModelIdentity 不以展示名推断身份；全部解析依赖动态注册表与纯结构语法规则。
func ResolveModelIdentity(rawModelID, rawDisplayName string) (canonicalID, displayName string) {
	info := ResolveModelIdentityCached(rawModelID)
	return info.CanonicalID, info.DisplayName
}

func appendUniqueTrimmedKey(slice []string, item string) []string {
	return appendUniqueString(slice, strings.TrimSpace(item))
}

// ResolveModelIdentityCached 返回带有版本缓存的完整模型身份解析结果。
func ResolveModelIdentityCached(rawModelID string) ResolvedModelIdentity {
	rev := UsageIdentityRevision()
	if len(rawModelID) <= 256 {
		if cached, ok := resolvedModelIdentityCache.Load(rawModelID); ok {
			if info, ok := cached.(ResolvedModelIdentity); ok && info.revision == rev {
				return info
			}
		}
	}
	canonicalID, displayName, isOfficial := computeModelIdentity(rawModelID)
	uncertain := canonicalID == "unknown" || IsPlaceholderOrEmpty(canonicalID)
	var keys []string
	addOfficialWithVendor := func(id string) {
		keys = appendUniqueTrimmedKey(keys, id)
		if vendor := officialVendorPrefix(id); vendor != "" {
			keys = appendUniqueTrimmedKey(keys, vendor+"/"+id)
		}
	}
	keys = appendUniqueTrimmedKey(keys, rawModelID)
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
		case "gemini-pro-orchestrator-g1-pro", "gemini-pro-orchestrator-argon":
			addOfficialWithVendor("gemini-4-argon")
		case "gemini-pro-orchestrator":
			addOfficialWithVendor("gemini-4-carbon")
		case "gemini-pro-orchestrator-neon":
			addOfficialWithVendor("gemini-4-neon")
		}
		if !strings.HasSuffix(lowerCanon, "-preview") && !strings.HasPrefix(lowerCanon, "tab_") && !strings.HasPrefix(lowerCanon, "chat_") {
			addOfficialWithVendor(canonicalID + "-preview")
		}
		// 官方直连命名空间暂未收录的新型号（如 gemini-nano-banana-3），在直连键之后按确定顺序
		// 回退到 Google Vertex 及主流原价聚合目录镜像；一旦直连目录收录则自动优先命中直连键。
		if vendor := officialVendorPrefix(canonicalID); vendor != "" && !strings.HasPrefix(lowerCanon, "tab_") && !strings.HasPrefix(lowerCanon, "chat_") {
			if vendor == "google" {
				keys = appendUniqueTrimmedKey(keys, "google-vertex/"+canonicalID)
			}
			keys = appendUniqueTrimmedKey(keys, "vercel/"+vendor+"/"+canonicalID)
			keys = appendUniqueTrimmedKey(keys, "openrouter/"+vendor+"/"+canonicalID)
		}
	}
	info := ResolvedModelIdentity{
		revision:     rev,
		CanonicalID:  canonicalID,
		DisplayName:  displayName,
		Uncertain:    uncertain,
		OfficialKeys: keys,
		IsOfficial:   isOfficial,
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
	if responseModel != "" && responseModel != providerModel {
		keys = appendUniqueTrimmedKey(keys, provider+"/"+responseModel)
	}
	if providerModel != "" {
		keys = appendUniqueTrimmedKey(keys, provider+"/"+providerModel)
		if strings.Contains(providerModel, "/") {
			keys = appendUniqueTrimmedKey(keys, providerModel)
		}
	}
	return keys
}

// UsagePriceKeys 为代理流水与 HUD 等单条记录统一解析计价候选键。
func UsagePriceKeys(rawModelID string, isOfficial bool, identity *model.ActivityModelIdentity) []string {
	rawModelID = strings.TrimSpace(rawModelID)
	if !isOfficial && identity != nil {
		if provider := FirstUsageString(identity.ProviderConfigID); provider != "" {
			providerModel := FirstUsageString(identity.ProviderModelID, identity.RuntimeModelID, &rawModelID)
			responseModel := FirstUsageString(identity.ResponseModelID)
			keys := BYOKUsagePriceKeys(provider, providerModel, responseModel)
			if suffix := identity.BYOKPriceSuffix(); suffix != "" {
				for i := range keys {
					keys[i] += suffix
				}
			}
			return keys
		}
	}
	if isOfficial {
		var keys, candidates []string
		appendCand := func(v string) {
			v = strings.TrimSpace(v)
			if v == "" || IsTruncatedResponseModelID(v) {
				return
			}
			candidates = appendUniqueString(candidates, v)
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
			keys = appendUniqueTrimmedKey(keys, cand)
		}
		for _, cand := range candidates {
			info := ResolveModelIdentityCached(cand)
			if info.IsOfficial {
				for _, k := range info.OfficialKeys {
					keys = appendUniqueTrimmedKey(keys, k)
				}
			}
		}
		if len(keys) == 0 && rawModelID != "" {
			keys = appendUniqueTrimmedKey(keys, rawModelID)
		}
		return keys
	}
	if rawModelID == "" {
		return nil
	}
	return []string{rawModelID}
}

// UsageIdentityUncertain 判断模型 ID 是否为未知或占位符。
func UsageIdentityUncertain(rawID string) bool {
	return ResolveModelIdentityCached(rawID).Uncertain
}

// OfficialUsagePriceKeysReadOnly 返回已知官方模型的候选计价键（只读缓存）。
func OfficialUsagePriceKeysReadOnly(rawID string) []string {
	return ResolveModelIdentityCached(rawID).OfficialKeys
}

// IsKnownOfficialModelIdentity 判断模型 ID 是否已被识别为官方模型。
func IsKnownOfficialModelIdentity(rawID string) bool {
	return ResolveModelIdentityCached(rawID).IsOfficial
}
