package model

import (
	"regexp"
	"strings"
)

// 模型身份解析工具集。
//
// 1:1 对齐 Kotlin `core/model/.../domain/model/ModelIdentity.kt`。

// ReasoningLevelPriority 分层档位优选顺序（1:1 对齐 `ModelIdentity.REASONING_LEVEL_PRIORITY`）。
var ReasoningLevelPriority = []ReasoningLevel{
	ReasoningLevelHigh,
	ReasoningLevelMedium,
	ReasoningLevelLow,
	ReasoningLevelXHigh,
	ReasoningLevelMax,
	ReasoningLevelAdaptive,
	ReasoningLevelAuto,
	ReasoningLevelOff,
}

// reasoningLevelSuffixes 推理档位后缀表，顺序与 Kotlin `stripReasoningLevelSuffix` 完全一致。
var reasoningLevelSuffixes = []string{
	"-extra-low", "-adaptive", "-x-high", "-x_high", "-xhigh", "-medium",
	"-standard", "-minimal", "-thinking", "-direct", "-default", "-auto",
	"-high", "-max", "-low", "-off",
}

// EffectiveRuntimeModelID 返回变体的真实运行期模型 ID（1:1 对齐 `ModelIdentity.effectiveRuntimeModelId`）。
func EffectiveRuntimeModelID(variant ModelRouteVariant) string {
	return strings.TrimSpace(variant.RuntimeModelID)
}

// CatalogKey 返回变体在官方目录中的键（1:1 对齐 `ModelIdentity.catalogKey`）。
func CatalogKey(variant ModelRouteVariant) string {
	return NormalizeModelID(variant.CatalogModelID)
}

// StripReasoningLevelSuffix 去掉模型 ID 尾部的推理档位后缀（1:1 对齐 `ModelIdentity.stripReasoningLevelSuffix`）。
func StripReasoningLevelSuffix(value string) string {
	normalized := NormalizeModelID(value)
	for _, suffix := range reasoningLevelSuffixes {
		if strings.HasSuffix(normalized, suffix) {
			trimmed := strings.TrimSuffix(normalized, suffix)
			if trimmed != normalized {
				return trimmed
			}
		}
	}
	return normalized
}

// ModelFamilyBase 归约到模型族基名（1:1 对齐 `ModelIdentity.modelFamilyBase`）。
func ModelFamilyBase(value string) string {
	return strings.TrimSuffix(StripReasoningLevelSuffix(value), "-tiered")
}

// ModelSeriesKey 将模型标识归约为大小写无关的逻辑模型系列键，
// 去除命名空间前缀、上下文窗口后缀、@default 等标签后缀，并循环剥离推理档位后缀与 -tiered/-disabled 标记。
func ModelSeriesKey(value string) string {
	cur := strings.ToLower(StripContextWindowSuffix(NormalizeModelID(value)))
	if cur == "" {
		return ""
	}
	if at := strings.LastIndex(cur, "@"); at > 0 && !strings.Contains(cur[at:], "/") {
		if trimmed := strings.TrimSpace(cur[:at]); trimmed != "" {
			cur = trimmed
		}
	}
	for {
		next := cur
		if trimmed := strings.TrimSuffix(next, "-disabled"); trimmed != "" && trimmed != next {
			next = trimmed
		}
		if trimmed := strings.TrimSuffix(next, "-tiered"); trimmed != "" && trimmed != next {
			next = trimmed
		}
		if stripped := StripReasoningLevelSuffix(next); stripped != "" && stripped != next {
			next = stripped
		}
		if next == cur {
			return cur
		}
		cur = next
	}
}

// CatalogFamilyBase 归约变体到模型族基名（1:1 对齐 `ModelIdentity.catalogFamilyBase`）。
func CatalogFamilyBase(variant ModelRouteVariant) string {
	return ModelFamilyBase(CatalogKey(variant))
}

// StripDisplayLevelSuffix 去掉展示名尾部的推理档位标记（1:1 对齐 `ModelIdentity.stripDisplayLevelSuffix`）。
func StripDisplayLevelSuffix(displayName string) string {
	s := strings.TrimSpace(displayName)
	for {
		lower := strings.ToLower(s)
		matched := false
		for _, token := range []string{
			"thinking", "adaptive", "x-high", "x_high", "xhigh", "medium",
			"auto", "custom", "default", "high", "max", "low", "off",
		} {
			// 形如 " (High)" 或 " (thinking adaptive)" 的尾随括号
			for _, close := range []string{")"} {
				idx := strings.LastIndex(lower, "("+token)
				if idx >= 0 && strings.HasSuffix(lower, " "+close) {
					s = strings.TrimSpace(s[:idx])
					matched = true
					break
				}
			}
			if matched {
				break
			}
			// 形如 " High" 的尾随空格 + 档位词
			if strings.HasSuffix(lower, " "+token) {
				s = strings.TrimSpace(s[:len(s)-len(token)-1])
				matched = true
				break
			}
		}
		if !matched {
			return s
		}
	}
}

// SubagentModelPolicyOverridesCatalog 判断策略是否需要改写目录 tieredModelIds。
// 新版 Antigravity 子代理策略已迁移至网关请求入口按会话身份实时路由，目录层不再改写 tieredModelIds，
// 避免污染宿主 Sonar 安全监控等共用档位任务。
func (p SubagentModelPolicy) OverridesCatalog() bool {
	return false
}

// ResolveEffectiveCompressionPolicy 按真实容量约束校正压缩策略（1:1 对齐
// Kotlin `ModelCompressionPolicy.resolveEffective(capacity, outputTokenLimit)`）。
//
// 边界与 Kotlin 完全一致：容量 < 2 或输出上限 <= 0 时返回 nil，
// 校正后的 maxTokenLimit < 2、maxOutputTokens <= 0、tokenThreshold <= 0 同样返回 nil。
func ResolveEffectiveCompressionPolicy(policy *ModelCompressionPolicy, capacity *int64, outputTokenLimit *int64) *ModelCompressionPolicy {
	if policy == nil {
		return nil
	}
	effectiveCapacity := policy.MaxTokenLimit
	if capacity != nil {
		effectiveCapacity = *capacity
	}
	effectiveOutput := policy.MaxOutputTokens
	if outputTokenLimit != nil {
		effectiveOutput = *outputTokenLimit
	}
	if effectiveCapacity < 2 || effectiveOutput <= 0 {
		return nil
	}

	maxAllowedLimit := effectiveCapacity - effectiveOutput
	if maxAllowedLimit < 1 {
		maxAllowedLimit = 1
	}
	resolvedLimit := minI64(policy.MaxTokenLimit, maxAllowedLimit)
	resolvedLimit = minI64(resolvedLimit, effectiveCapacity)
	if resolvedLimit < 2 {
		return nil
	}

	resolvedOutput := minI64(policy.MaxOutputTokens, effectiveOutput)
	resolvedOutput = minI64(resolvedOutput, resolvedLimit-1)
	if resolvedOutput <= 0 {
		return nil
	}

	resolvedThreshold := minI64(policy.TokenThreshold, resolvedLimit-resolvedOutput)
	if resolvedThreshold <= 0 {
		return nil
	}

	resolved := *policy
	resolved.TokenThreshold = resolvedThreshold
	resolved.MaxTokenLimit = resolvedLimit
	resolved.MaxOutputTokens = resolvedOutput
	return &resolved
}

func minI64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

// EffectiveDisplayName 返回绑定的有效展示名（1:1 对齐 Kotlin `ProviderModelBinding.effectiveName`）。
func (b ProviderModelBinding) EffectiveDisplayName() string {
	if strings.TrimSpace(b.DisplayName) != "" {
		return b.DisplayName
	}
	return b.ProviderModelID
}

// contextWindowSuffixRegex 上下文窗口后缀正则（1:1 对齐 CMP CONTEXT_WINDOW_SUFFIX_REGEX）。
var contextWindowSuffixRegex = regexp.MustCompile(`(?i)\[\s*\d+(?:\.\d+)?[kmgt]?\s*\]`)

// StripContextWindowSuffix 去掉模型 ID 尾部的上下文窗口标记
// （1:1 对齐 Kotlin `ModelIdentity.stripContextWindowSuffix`）。
//
// 例："gpt-4o[128k]" -> "gpt-4o"；"claude[1m]" -> "claude"。
func StripContextWindowSuffix(modelID string) string {
	return strings.TrimSpace(contextWindowSuffixRegex.ReplaceAllString(modelID, ""))
}

// AcceptedIDs 返回变体可被请求命中的全部 ID 形式
// （1:1 对齐 Kotlin `ModelIdentity.acceptedIds`）。
//
// 依次纳入 variantId、runtimeModelId、catalogKey，并各自附上去掉
// 上下文窗口后缀的形式，保证 "[128k]" 之类的请求也能命中。
func AcceptedIDs(variant ModelRouteVariant) []string {
	var out []string
	appendUnique := func(id string) {
		normalized := NormalizeModelID(id)
		if normalized != "" && !containsStr(out, normalized) {
			out = append(out, normalized)
		}
		stripped := StripContextWindowSuffix(normalized)
		if stripped != "" && !containsStr(out, stripped) {
			out = append(out, stripped)
		}
	}
	appendUnique(variant.VariantID)
	appendUnique(EffectiveRuntimeModelID(variant))
	appendUnique(CatalogKey(variant))
	return out
}

func containsStr(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}
