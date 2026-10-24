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
	canonicalID  string
	displayName  string
	uncertain    bool
	officialKeys []string
}

// 只允许已确认的官方模型去掉路由/思考后缀，不能把任意 BYOK ID 当作模型别名。
var usageOfficialModels = map[string]string{
	"gemini-1.5-flash": "Gemini 1.5 Flash", "gemini-1.5-pro": "Gemini 1.5 Pro",
	"gemini-2.0-flash": "Gemini 2.0 Flash", "gemini-2.5-flash": "Gemini 2.5 Flash",
	"gemini-2.5-pro": "Gemini 2.5 Pro", "gemini-3-pro": "Gemini 3 Pro",
	"gemini-3-flash": "Gemini 3 Flash", "gemini-3.1-pro": "Gemini 3.1 Pro",
	"gemini-3.6-flash": "Gemini 3.6 Flash", "gemini-3.7-flash": "Gemini 3.7 Flash",
	"gemini-3.8-flash": "Gemini 3.8 Flash", "gemini-4-argon": "Gemini 4 Argon",
	"gemini-3.5-flash-lite": "Gemini 3.5 Flash Lite", "claude-opus-5-5": "Claude Opus 5.5",
	"claude-sonnet-4": "Claude Sonnet 4", "claude-opus-4": "Claude Opus 4",
	"claude-opus-4-1": "Claude Opus 4.1", "claude-sonnet-4-5": "Claude Sonnet 4.5",
	"claude-haiku-4-5": "Claude Haiku 4.5", "claude-opus-4-5": "Claude Opus 4.5",
	"claude-sonnet-4-6": "Claude Sonnet 4.6", "claude-opus-4-6": "Claude Opus 4.6",
	"gpt-4o": "GPT-4o", "gpt-4o-mini": "GPT-4o mini", "gpt-4.1": "GPT-4.1",
	"gpt-4.1-mini": "GPT-4.1 mini", "gpt-4.1-nano": "GPT-4.1 nano",
	"gpt-5": "GPT-5", "gpt-5-mini": "GPT-5 mini", "gpt-5-nano": "GPT-5 nano",
	"gpt-5.1": "GPT-5.1", "gpt-5.2": "GPT-5.2",
}

var usagePlaceholderModels = map[string]string{
	"MODEL_PLACEHOLDER_M50":  "gemini-1.5-flash",
	"MODEL_PLACEHOLDER_M298": "gemini-3.7-flash",
	"MODEL_PLACEHOLDER_M300": "gemini-3.7-flash",
	"MODEL_PLACEHOLDER_M26":  "claude-opus-4-6",
	"MODEL_PLACEHOLDER_M77":  "claude-opus-4-6",
	// 官方目录确认的具体代号；未知占位符不能借用这些模型。
	"MODEL_PLACEHOLDER_M198": "gemini-3.5-flash-lite",
	"MODEL_PLACEHOLDER_M318": "gemini-3.8-flash",
	"MODEL_PLACEHOLDER_M319": "gemini-3.8-flash",
	"MODEL_PLACEHOLDER_M320": "gemini-3.8-flash",
	"MODEL_PLACEHOLDER_M322": "gemini-3.8-flash",
	"MODEL_PLACEHOLDER_M400": "claude-opus-5-5",
	"MODEL_PLACEHOLDER_M401": "claude-opus-5-5",
	"MODEL_PLACEHOLDER_M402": "claude-opus-5-5",
	// 这些代号只确认属于 Argon，不能据此推断 High/Medium/Low。
	"MODEL_PLACEHOLDER_M417": "gemini-4-argon",
	"MODEL_PLACEHOLDER_M418": "gemini-4-argon",
	"MODEL_PLACEHOLDER_M419": "gemini-4-argon",
}

// ResolveModelIdentity 不以展示名推断身份；只有明确确认的代号/响应别名才合并。
// 展示名由 canonical ID 确定，避免同一分组随扫描顺序保留冲突的 Trial 名称。
func ResolveModelIdentity(rawModelID, rawDisplayName string) (canonicalID, displayName string) {
	info := resolveModelIdentityCached(rawModelID)
	return info.canonicalID, info.displayName
}

func resolveModelIdentityCached(rawModelID string) resolvedModelIdentity {
	if len(rawModelID) <= 256 {
		if cached, ok := resolvedModelIdentityCache.Load(rawModelID); ok {
			return cached.(resolvedModelIdentity)
		}
	}
	canonicalID, displayName := computeModelIdentity(rawModelID)
	uncertain := canonicalID == "unknown" || strings.HasPrefix(strings.TrimPrefix(strings.ToUpper(canonicalID), "MODELS/"), "MODEL_PLACEHOLDER_")
	keys := []string{rawModelID}
	if canonicalID != rawModelID {
		keys = append(keys, canonicalID)
	}
	if _, known := usageOfficialModels[canonicalID]; known {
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
		canonicalID:  canonicalID,
		displayName:  displayName,
		uncertain:    uncertain,
		officialKeys: keys,
	}
	if len(rawModelID) <= 256 {
		resolvedModelIdentityCache.Store(rawModelID, info)
	}
	return info
}

func computeModelIdentity(rawModelID string) (canonicalID, displayName string) {
	id := strings.TrimSpace(rawModelID)
	if id == "" || strings.EqualFold(id, "unknown") {
		return "unknown", "未知模型"
	}
	if canonical, ok := usagePlaceholderModels[strings.TrimPrefix(strings.ToUpper(id), "MODELS/")]; ok {
		return canonical, usageOfficialModels[canonical]
	}

	candidate := strings.ToLower(id)
	// 官方 High/Medium 请求的响应身份为这个精确别名；不是通用 Trial 后缀规则。
	if strings.TrimPrefix(candidate, "models/") == "gemini-4-argon-trial" {
		return "gemini-4-argon", usageOfficialModels["gemini-4-argon"]
	}
	if strings.Contains(candidate, "trial") {
		return id, id
	}
	// models/ 是官方资源前缀；任意服务商命名空间（包括 BYOK）必须保留。
	candidate = strings.TrimPrefix(candidate, "models/")
	for {
		if name, ok := usageOfficialModels[candidate]; ok {
			return candidate, name
		}
		previous := candidate
		candidate = strings.TrimSuffix(candidate, "-tiered")
		candidate = internalResponseSuffixRegex.ReplaceAllString(candidate, "")
		candidate = reasoningSuffixRegex2.ReplaceAllString(candidate, "")
		if candidate == previous {
			break
		}
	}
	return id, id
}

func usageIdentityUncertain(rawID string) bool {
	return resolveModelIdentityCached(rawID).uncertain
}

func officialUsagePriceKeysReadOnly(rawID string) []string {
	return resolveModelIdentityCached(rawID).officialKeys
}
