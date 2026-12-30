package model

import (
	"regexp"
	"slices"
	"strings"
)

// 模型身份解析工具集。

// ReasoningLevelPriority 统一模型目录与 BYOK 选路的档位顺序。
// 目录对未知档位保留原始的零权重，路由优选则仅接受已知档位。
func ReasoningLevelPriority(level ReasoningLevel) (int, bool) {
	switch level {
	case ReasoningLevelHigh:
		return 0, true
	case ReasoningLevelMedium:
		return 1, true
	case ReasoningLevelLow:
		return 2, true
	case ReasoningLevelXHigh:
		return 3, true
	case ReasoningLevelMax:
		return 4, true
	case ReasoningLevelAdaptive:
		return 5, true
	case ReasoningLevelAuto:
		return 6, true
	case ReasoningLevelOff:
		return 7, true
	default:
		return 0, false
	}
}

// reasoningLevelSuffixes 推理档位后缀表（长前缀优先，避免误截短后缀）。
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
		if trimmed, ok := strings.CutSuffix(normalized, suffix); ok && trimmed != normalized {
			return trimmed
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

// 括号与空格形式都可作为展示后缀；多词档位须整体匹配。
const displayLevelToken = `extra[ _-]high|x[ _-]?high|thinking|adaptive|medium|auto|custom|default|high|max|low|off|minimal`

var displayLevelSuffix = regexp.MustCompile(`(?i) (?:\((?:` + displayLevelToken + `)\)|(?:` + displayLevelToken + `))$`)

// StripDisplayLevelSuffix 去掉展示名尾部的推理档位标记。
func StripDisplayLevelSuffix(displayName string) string {
	name := strings.TrimSpace(displayName)
	for {
		loc := displayLevelSuffix.FindStringIndex(name)
		if loc == nil {
			return name
		}
		name = strings.TrimSpace(name[:loc[0]])
	}
}

// ResolveEffectiveCompressionPolicy 按真实容量约束校正压缩策略。
//
// 主模型最大输出从物理窗口扣除，摘要输出从工作上限内预留。未知物理窗口时不重复扣减工作上限。
func ResolveEffectiveCompressionPolicy(policy *ModelCompressionPolicy, capacity *int64, outputTokenLimit *int64) *ModelCompressionPolicy {
	if policy == nil {
		return nil
	}
	plannerOutput := policy.MaxOutputTokens
	if outputTokenLimit != nil {
		plannerOutput = *outputTokenLimit
	}
	if plannerOutput <= 0 || policy.MaxOutputTokens <= 0 {
		return nil
	}

	resolvedLimit := policy.MaxTokenLimit
	if capacity != nil {
		if *capacity <= plannerOutput {
			return nil
		}
		resolvedLimit = min(resolvedLimit, *capacity-plannerOutput)
	}
	if resolvedLimit < 2 {
		return nil
	}

	resolvedOutput := min(policy.MaxOutputTokens, plannerOutput, resolvedLimit-1)

	resolvedThreshold := min(policy.TokenThreshold, resolvedLimit-resolvedOutput)
	if resolvedThreshold <= 0 {
		return nil
	}

	resolved := *policy
	resolved.TokenThreshold = resolvedThreshold
	resolved.MaxTokenLimit = resolvedLimit
	resolved.MaxOutputTokens = resolvedOutput
	return &resolved
}

// DefaultBYOKCompressionPolicy 生成自定义模型的默认检查点压缩策略。
// 对齐官方主力模型的同步压缩、模型回报 Token 计数（缺失时宿主自动回退本地估算）与摘要重试参数。
func DefaultBYOKCompressionPolicy(contextWindow, outputTokenLimit *int64) ModelCompressionPolicy {
	limit := int64(256_000)
	hasWindow := contextWindow != nil && *contextWindow > 0
	if hasWindow {
		limit = max((*contextWindow*50)/100, 4)
	}
	output := int64(16_384)
	if outputTokenLimit != nil && *outputTokenLimit > 0 {
		output = min(*outputTokenLimit, int64(16_384))
	}
	output = max(min(output, max(limit/2, 1)), 1)
	threshold := max(min((limit*54)/100, limit-output), 1)
	policy := ModelCompressionPolicy{
		Enabled:                     true,
		Strategy:                    "CHECKPOINT_STRATEGY_SAME_MODEL",
		MaxOverheadRatio:            "0.30",
		MovingWindowSize:            "1",
		UseLastPlannerModel:         true,
		IsSync:                      true,
		UseModelReportedTokenCount:  true,
		MaxUserRequests:             10,
		IncludeLastUserMessage:      false,
		IncludeConversationLog:      true,
		IncludeRunningTaskSnapshots: true,
		IncludeSubagentSnapshots:    true,
		IncludeArtifactSnapshots:    true,
		RetryConfig: CustomModelCheckpointRetryConfig{
			MaxRetries:             4,
			InitialSleepDurationMs: 1000,
			ExponentialMultiplier:  2,
			IncludeErrorFeedback:   false,
		},
		TokenThreshold:  threshold,
		MaxTokenLimit:   limit,
		MaxOutputTokens: output,
	}
	if hasWindow {
		if resolved := ResolveEffectiveCompressionPolicy(&policy, contextWindow, outputTokenLimit); resolved != nil {
			return *resolved
		}
	}
	return policy
}

// CLIGatewayWindow 仅用于 agy 的 Gemini REST 目录。CLI 1.5.30 不读取该目录里的
// Checkpointer 实验，而从 inputTokenLimit 扣除输出预留，工作窗口最多 256K。
// 只缩小宿主看到的输入预算，不扩大物理窗口，也不改变生成输出上限。
func (limits ModelTokenLimits) CLIGatewayWindow(configured int64) (input, working int64) {
	if limits.InputTokenLimit != nil {
		input = *limits.InputTokenLimit
	}
	if cap := limits.ContextWindow; cap != nil && *cap > 0 && (input <= 0 || *cap < input) {
		input = *cap
	}
	if limits.OutputTokenLimit == nil || *limits.OutputTokenLimit <= 0 || input <= *limits.OutputTokenLimit {
		return 0, 0
	}
	reserve := *limits.OutputTokenLimit
	// CLI 对超过 40K 的窗口至少预留 40K，小窗口回退为实际最大输出。
	if input > 40_000 {
		reserve = max(reserve, 40_000)
	}
	working = min(input-reserve, 256_000)
	if configured > 0 && configured < working {
		working = configured
		input = working + reserve
	}
	return input, working
}

var gptModelID = regexp.MustCompile(`(?i)^(?:models/)?(?:openai/)?gpt-[0-9]`)
var nonChatGPTModelID = regexp.MustCompile(`(?i)-(?:audio|realtime|transcribe|tts|image|embeddings?)(?:-|$)`)

// CanOfferFast 只筛选可申请 Fast 的 GPT 对话模型。是否实际加速取决于服务商的回报。
func (b ProviderModelBinding) CanOfferFast(protocol ProviderProtocol) bool {
	if protocol != ProtocolOpenAIChatCompletions && protocol != ProtocolOpenAIResponses {
		return false
	}
	id := StripContextWindowSuffix(b.ProviderModelID)
	return b.Source != "official" && gptModelID.MatchString(id) && !nonChatGPTModelID.MatchString(id) &&
		(len(b.Capabilities.OutputModalities) == 0 || slices.Contains(b.Capabilities.OutputModalities, "text")) &&
		(len(b.Capabilities.Roles) == 0 || slices.Contains(b.Capabilities.Roles, ModelRoleAgent))
}

// EffectiveDisplayName 返回绑定的有效展示名。
func (b ProviderModelBinding) EffectiveDisplayName() string {
	if strings.TrimSpace(b.DisplayName) != "" {
		return b.DisplayName
	}
	return b.ProviderModelID
}

// contextWindowSuffixRegex 上下文窗口后缀正则。
var contextWindowSuffixRegex = regexp.MustCompile(`(?i)\[\s*\d+(?:\.\d+)?[kmgt]?\s*\]`)

// StripContextWindowSuffix 去掉模型 ID 尾部的上下文窗口标记。
//
// 例："gpt-4o[128k]" -> "gpt-4o"；"claude[1m]" -> "claude"。
func StripContextWindowSuffix(modelID string) string {
	if strings.Contains(modelID, "[") {
		modelID = contextWindowSuffixRegex.ReplaceAllString(modelID, "")
	}
	return strings.TrimSpace(modelID)
}

// AcceptedIDs 返回变体可被请求命中的全部 ID 形式。
//
// 依次纳入 variantId、runtimeModelId、catalogKey，并各自附上去掉
// 上下文窗口后缀的形式，保证 "[128k]" 之类的请求也能命中。
// 对已统一为 "-xhigh" 的 x_high 变体额外兼容历史 "-x-high" 目录别名。
func AcceptedIDs(variant ModelRouteVariant) []string {
	var out []string
	appendUnique := func(id string) {
		normalized := NormalizeModelID(id)
		if normalized != "" && !slices.Contains(out, normalized) {
			out = append(out, normalized)
		}
		stripped := StripContextWindowSuffix(normalized)
		if stripped != "" && !slices.Contains(out, stripped) {
			out = append(out, stripped)
		}
	}
	appendUnique(variant.VariantID)
	appendUnique(EffectiveRuntimeModelID(variant))
	catalogKey := CatalogKey(variant)
	appendUnique(catalogKey)
	if legacy := legacyXHighCatalogAlias(variant, catalogKey); legacy != "" {
		appendUnique(legacy)
	}
	return out
}

func legacyXHighCatalogAlias(variant ModelRouteVariant, catalogKey string) string {
	if variant.ReasoningProfile == nil || variant.ReasoningProfile.Level == nil || *variant.ReasoningProfile.Level != ReasoningLevelXHigh {
		return ""
	}
	if prefix, ok := strings.CutSuffix(catalogKey, "-xhigh"); ok && prefix != "" {
		return prefix + "-x-high"
	}
	return ""
}

// MigrateLegacyXHighCatalogID 将历史 x_high 变体的 "-x-high" 目录后缀规约为官方一致的 "-xhigh"。
func MigrateLegacyXHighCatalogID(catalogModelID string) (string, bool) {
	if prefix, ok := strings.CutSuffix(catalogModelID, "-x-high"); ok && prefix != "" {
		return prefix + "-xhigh", true
	}
	return catalogModelID, false
}

// MigrateLegacyXHighCatalogIDs 将配置中存量 x_high 变体的 "-x-high" 目录 ID 无冲突迁移为 "-xhigh"，
// 保持原有 VariantID 与 RuntimeModelID 槽位不变，并同步更新配置中的旧目录 ID 引用。
func MigrateLegacyXHighCatalogIDs(cfg *AppConfig) bool {
	if cfg == nil || len(cfg.ModelRouteVariants) == 0 {
		return false
	}
	occupied := make(map[string]bool, len(cfg.ModelRouteVariants))
	for _, v := range cfg.ModelRouteVariants {
		if norm := NormalizeModelID(v.CatalogModelID); norm != "" {
			occupied[norm] = true
		}
	}

	var updated []ModelRouteVariant
	var renamed map[string]string
	for i, v := range cfg.ModelRouteVariants {
		if v.Kind == ModelVariantTiered || v.ReasoningProfile == nil || v.ReasoningProfile.Level == nil || *v.ReasoningProfile.Level != ReasoningLevelXHigh {
			continue
		}
		next, ok := MigrateLegacyXHighCatalogID(v.CatalogModelID)
		if !ok {
			continue
		}
		nextNorm := NormalizeModelID(next)
		if nextNorm == "" || occupied[nextNorm] {
			continue
		}
		if updated == nil {
			updated = slices.Clone(cfg.ModelRouteVariants)
			renamed = make(map[string]string)
		}
		oldNorm := NormalizeModelID(v.CatalogModelID)
		updated[i].CatalogModelID = next
		occupied[nextNorm] = true
		if oldNorm != "" {
			renamed[oldNorm] = next
		}
	}
	if updated == nil {
		return false
	}
	cfg.ModelRouteVariants = updated
	remapLegacyXHighCatalogReferences(cfg, renamed)
	return true
}

func remapLegacyXHighCatalogReferences(cfg *AppConfig, renamed map[string]string) {
	remap := func(raw string) (string, bool) {
		if next, ok := renamed[NormalizeModelID(raw)]; ok {
			return next, true
		}
		return raw, false
	}
	if next, ok := remap(cfg.AITitleModel); ok {
		cfg.AITitleModel = next
	}
	if next, ok := remap(cfg.ComposerHUD.OptimizeModel); ok {
		cfg.ComposerHUD.OptimizeModel = next
	}
	if cfg.SubagentModelPolicy.ModelID != nil {
		if next, ok := remap(*cfg.SubagentModelPolicy.ModelID); ok {
			cfg.SubagentModelPolicy.ModelID = &next
		}
	}
	if len(cfg.SubagentModelPolicy.RoleRules) > 0 {
		var rules []SubagentRoleRule
		for i, rule := range cfg.SubagentModelPolicy.RoleRules {
			if rule.ModelID == nil {
				continue
			}
			if next, ok := remap(*rule.ModelID); ok {
				if rules == nil {
					rules = slices.Clone(cfg.SubagentModelPolicy.RoleRules)
				}
				rules[i].ModelID = &next
			}
		}
		if rules != nil {
			cfg.SubagentModelPolicy.RoleRules = rules
		}
	}
	if cfg.PolicyGuardianModelPolicy.ModelID != nil {
		if next, ok := remap(*cfg.PolicyGuardianModelPolicy.ModelID); ok {
			cfg.PolicyGuardianModelPolicy.ModelID = &next
		}
	}
	if len(cfg.CompressionPolicyAssignments) > 0 {
		var assignments []ModelCompressionPolicyAssignment
		for i, item := range cfg.CompressionPolicyAssignments {
			if next, ok := remap(item.Policy.CheckpointModel); ok {
				if assignments == nil {
					assignments = slices.Clone(cfg.CompressionPolicyAssignments)
				}
				assignments[i].Policy.CheckpointModel = next
			}
		}
		if assignments != nil {
			cfg.CompressionPolicyAssignments = assignments
		}
	}
}

// ReasoningLevelLabel 返回档位的人类可读标签。
func ReasoningLevelLabel(level ReasoningLevel) string {
	switch level {
	case ReasoningLevelXHigh:
		return "Extra High"
	case ReasoningLevelOff:
		return "Off"
	default:
		return strings.ToUpper(string(level))
	}
}

// RepairLegacyZeroedCompressionPolicy 修复 v1.28.0 前端保存 BYOK 压缩预设时
// 将默认快照、滑动窗口与重试字段覆盖为零值/false 的存量脏数据，保留用户的上限与阈值设定。
func RepairLegacyZeroedCompressionPolicy(p *ModelCompressionPolicy) bool {
	if p == nil || !p.Enabled {
		return false
	}
	if strings.TrimSpace(p.MaxOverheadRatio) != "0.0" ||
		strings.TrimSpace(p.MovingWindowSize) != "0.0" ||
		p.MaxUserRequests != 0 ||
		p.IncludeConversationLog ||
		p.IncludeRunningTaskSnapshots ||
		p.IncludeSubagentSnapshots ||
		p.IncludeArtifactSnapshots ||
		p.RetryConfig.InitialSleepDurationMs != 0 ||
		p.RetryConfig.ExponentialMultiplier > 1 {
		return false
	}
	p.MaxOverheadRatio = "0.30"
	p.MovingWindowSize = "1"
	p.MaxUserRequests = 10
	p.IncludeConversationLog = true
	p.IncludeRunningTaskSnapshots = true
	p.IncludeSubagentSnapshots = true
	p.IncludeArtifactSnapshots = true
	p.IsSync = true
	p.UseModelReportedTokenCount = true
	p.RetryConfig.MaxRetries = 4
	p.RetryConfig.InitialSleepDurationMs = 1000
	p.RetryConfig.ExponentialMultiplier = 2
	p.UseLastPlannerModel = true
	if strings.TrimSpace(p.Strategy) == "" {
		p.Strategy = "CHECKPOINT_STRATEGY_SAME_MODEL"
	}
	return true
}

// MigrateZeroedCompressionPolicies 扫描配置中的压缩策略指派与绑定内嵌策略，
// 自动恢复被 v1.28.0 前端预设保存清零的默认字段。
func MigrateZeroedCompressionPolicies(cfg *AppConfig) bool {
	if cfg == nil {
		return false
	}
	changed := false
	for i := range cfg.CompressionPolicyAssignments {
		if RepairLegacyZeroedCompressionPolicy(&cfg.CompressionPolicyAssignments[i].Policy) {
			changed = true
		}
	}
	for i := range cfg.ProviderModelBindings {
		if cfg.ProviderModelBindings[i].CompressionPolicy == nil {
			continue
		}
		cp := *cfg.ProviderModelBindings[i].CompressionPolicy
		if RepairLegacyZeroedCompressionPolicy(&cp) {
			cfg.ProviderModelBindings[i].CompressionPolicy = &cp
			changed = true
		}
	}
	return changed
}
