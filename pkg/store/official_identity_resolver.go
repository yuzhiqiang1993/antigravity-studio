package store

import (
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

var (
	placeholderKeyRegex      = regexp.MustCompile(`(?i)^model_placeholder_m\d+$`)
	contextWindowTagRegex    = regexp.MustCompile(`(?i)\[(\d+(?:\.\d+)?)([km])\]`)
	contextWindowSuffixRegex = regexp.MustCompile(`(?i)\[(\d+(?:\.\d+)?)([km])\]$`)

	// 纯语法/词法级官方命名结构正则（绝不绑定任何具体型号或版本号）。
	officialGeminiGrammarRegex = regexp.MustCompile(`^gemini-\d+(?:\.\d+)*-[a-z0-9]+(?:-[a-z0-9]+)*$`)
	officialClaudeGrammarRegex = regexp.MustCompile(`^claude-(?:opus|sonnet|haiku)-\d+(?:[.-]\d+)*(?:-[a-z0-9]+)*$`)
	officialGPTGrammarRegex    = regexp.MustCompile(`^gpt-(?:\d+[a-z]*(?:\.\d+)*|oss)(?:-[a-z0-9]+)*$`)
	officialInternalNameRegex  = regexp.MustCompile(`^(?:tab_(?:jump_)?[a-z0-9_]+|chat_\d+)$`)

	displayRoleSuffixRegex = regexp.MustCompile(`(?i)\s*\((?:orchestrator|worker)\)$`)
	displayRolePrefixRegex = regexp.MustCompile(`(?i)^(?:orchestrator|worker)\s*\(([^()]+)\)$`)
)

// LookupPlaceholder 查表还原官方占位符（如 MODEL_PLACEHOLDER_M*）对应的规范模型 ID。
func (r *OfficialIdentityRegistry) LookupPlaceholder(rawID string) (string, bool) {
	if r == nil {
		return "", false
	}
	ph, ok := normalizePlaceholderKey(rawID)
	if !ok {
		return "", false
	}
	r.mu.RLock()
	canon, exists := r.placeholders[ph]
	r.mu.RUnlock()
	if !exists || canon == "" {
		return "", false
	}
	return canon, true
}

// ResolveCanonicalID 查表将内部运行时别名（如 model_openai_*）或带标签标识还原为规范模型 ID。
func (r *OfficialIdentityRegistry) ResolveCanonicalID(rawID string) (string, bool) {
	cleaned := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(rawID)))
	if cleaned == "" {
		return "", false
	}
	return r.resolveAliasOrExact(cleaned)
}

// ResolveCanonicalDisplayName 返回规范模型 ID 的权威可读展示名；无注册名时退回纯算法派生。
func (r *OfficialIdentityRegistry) ResolveCanonicalDisplayName(canonicalID string) string {
	cleaned := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(canonicalID)))
	if cleaned == "" || cleaned == "unknown" {
		return "未知模型"
	}
	if r != nil {
		r.mu.RLock()
		disp := r.canonicalDisplayNames[cleaned]
		r.mu.RUnlock()
		if disp != "" {
			return disp
		}
	}
	return FormatOfficialDisplayName(cleaned)
}

// LookupExactModelDisplayName 查询无思考档位后缀的具体模型或占位符在注册表中已学习的权威展示名。
// 带 -low/-medium/-high/-xhigh 等推理档位后缀的模型返回 false，避免跨档位误判同义。
func (r *OfficialIdentityRegistry) LookupExactModelDisplayName(rawID string) (string, bool) {
	if r == nil {
		return "", false
	}
	cleaned := strings.TrimSpace(stripModelWrapperPrefix(rawID))
	if cleaned == "" {
		return "", false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	lookup := strings.ToLower(cleaned)
	if ph, ok := normalizePlaceholderKey(cleaned); ok {
		canon := r.placeholders[ph]
		if canon == "" {
			return "", false
		}
		lookup = canon
	} else if canon := r.aliases[lookup]; canon != "" {
		lookup = canon
	}
	if model.ModelSeriesKey(lookup) != lookup {
		return "", false
	}
	disp := strings.TrimSpace(r.canonicalDisplayNames[lookup])
	if disp == "" {
		return "", false
	}
	return disp, true
}

// PricingFallbackKeys 为官方内部编排/Worker/安全审查别名推导基础计价规范 ID（不改变统计归类身份）。
func (r *OfficialIdentityRegistry) PricingFallbackKeys(canonicalID string) []string {
	cleaned := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(canonicalID)))
	if cleaned == "" || r == nil {
		return nil
	}
	r.mu.RLock()
	disp := strings.TrimSpace(r.canonicalDisplayNames[cleaned])
	var out []string
	// 1. 剥离官方内部衍生功能后缀（如 -sonar 安全护栏变体沿用底层模型单价）。
	if base, ok := strings.CutSuffix(cleaned, "-sonar"); ok && base != "" {
		out = appendUniqueString(out, base)
	}
	// 2. 匹配「模型名 (Orchestrator/Worker)」尾部角色格式。
	if disp != "" {
		baseDisp := strings.TrimSpace(displayRoleSuffixRegex.ReplaceAllString(disp, ""))
		if baseDisp != "" && !strings.EqualFold(baseDisp, disp) {
			var matched string
			unique := true
			for otherID, otherDisp := range r.canonicalDisplayNames {
				if otherID != cleaned && strings.EqualFold(strings.TrimSpace(otherDisp), baseDisp) {
					if matched != "" && matched != otherID {
						unique = false
						break
					}
					matched = otherID
				}
			}
			if unique && matched != "" {
				out = appendUniqueString(out, matched)
			}
		}
	}
	// 3. 泛化匹配「Orchestrator/Worker (<Series>)」前置角色格式（如 Orchestrator (Neon) / Orchestrator (Argon)）
	// 或形如 gemini-pro-orchestrator-<series> 的编排 ID，自动关联同系列基础模型。
	if len(out) == 0 && (strings.Contains(strings.ToLower(cleaned+" "+disp), "orchestrator") || strings.Contains(strings.ToLower(cleaned+" "+disp), "worker")) {
		seriesHint := ""
		if m := displayRolePrefixRegex.FindStringSubmatch(disp); len(m) == 2 {
			seriesHint = strings.ToLower(strings.TrimSpace(m[1]))
		}
		if seriesHint == "" {
			if idx := strings.LastIndex(cleaned, "-"); idx >= 0 && idx+1 < len(cleaned) {
				tail := cleaned[idx+1:]
				switch tail {
				case "pro", "flash", "lite", "ultra", "mini", "nano", "agy", "g1", "orchestrator", "worker":
				default:
					seriesHint = tail
				}
			}
		}
		if seriesHint != "" {
			var seriesBases []string
			suffixID := "-" + seriesHint
			suffixDisp := " " + seriesHint
			for otherID, otherDisp := range r.canonicalDisplayNames {
				if otherID == cleaned || strings.Contains(otherID, "orchestrator") || strings.Contains(otherID, "worker") || isQuotaSummaryBucketID(otherID) {
					continue
				}
				lowerDisp := strings.ToLower(strings.TrimSpace(otherDisp))
				if strings.HasSuffix(otherID, suffixID) || strings.HasSuffix(lowerDisp, suffixDisp) || lowerDisp == seriesHint {
					seriesBases = appendUniqueString(seriesBases, otherID)
				}
			}
			for otherID := range r.aliases {
				if otherID == cleaned || strings.Contains(otherID, "orchestrator") || strings.Contains(otherID, "worker") || isQuotaSummaryBucketID(otherID) {
					continue
				}
				if strings.HasSuffix(otherID, suffixID) && r.aliases[otherID] == otherID {
					seriesBases = appendUniqueString(seriesBases, otherID)
				}
			}
			sort.Strings(seriesBases)
			for _, candidate := range seriesBases {
				out = appendUniqueString(out, candidate)
			}
		}
	}
	if len(out) == 0 && strings.Contains(strings.ToLower(cleaned+" "+disp), "orchestrator") {
		isArgon := strings.Contains(cleaned, "argon") || strings.Contains(strings.ToLower(disp), "argon") || r.modelFamilies[cleaned] == model.QuotaGroupGeminiArgon
		if isArgon {
			var argonBases []string
			for otherID, fam := range r.modelFamilies {
				if fam == model.QuotaGroupGeminiArgon && otherID != cleaned && !strings.Contains(otherID, "orchestrator") && !isQuotaSummaryBucketID(otherID) {
					argonBases = append(argonBases, otherID)
				}
			}
			for otherID, otherDisp := range r.canonicalDisplayNames {
				if otherID != cleaned && !strings.Contains(otherID, "orchestrator") && !isQuotaSummaryBucketID(otherID) && strings.Contains(strings.ToLower(otherDisp), "argon") {
					argonBases = appendUniqueString(argonBases, otherID)
				}
			}
			sort.Strings(argonBases)
			for _, candidate := range argonBases {
				out = appendUniqueString(out, candidate)
			}
		}
	}
	r.mu.RUnlock()
	return out
}

// ResolveModelContextWindow 查询真实上下文窗口；未收录且无容量后缀时返回 0。
func (r *OfficialIdentityRegistry) ResolveModelContextWindow(modelID string) int64 {
	cleaned := stripModelWrapperPrefix(modelID)
	if cleaned == "" {
		return 0
	}
	lower := strings.ToLower(cleaned)

	// 先查结构化显式容量后缀，若无再/或并行查注册表真实窗口（目录真实值优先）
	if r != nil {
		r.mu.RLock()
		if win := r.modelContextWindows[lower]; win > 0 {
			r.mu.RUnlock()
			return win
		}
		lookupKey := lower
		if ph, ok := normalizePlaceholderKey(cleaned); ok {
			if canon := r.placeholders[ph]; canon != "" {
				lookupKey = canon
			}
		} else if canon := r.aliases[lower]; canon != "" {
			lookupKey = canon
		} else {
			lookupKey = stripOfficialModelSuffixes(lower)
		}
		if win := r.modelContextWindows[lookupKey]; win > 0 {
			r.mu.RUnlock()
			return win
		}
		r.mu.RUnlock()
	}

	if parsed := parseContextWindowFromBracketTag(cleaned); parsed > 0 {
		return parsed
	}
	return 0
}

// IsArgonIdentifier 动态判断任意模型 ID / 占位符是否归属 Argon 配额池（零硬编码占位符）。
func (r *OfficialIdentityRegistry) IsArgonIdentifier(modelID string) bool {
	cleaned := stripModelWrapperPrefix(modelID)
	if cleaned == "" {
		return false
	}
	lower := strings.ToLower(cleaned)
	if strings.Contains(lower, "argon") {
		return true
	}
	if r == nil {
		return false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	if ph, ok := normalizePlaceholderKey(cleaned); ok {
		if canon := r.placeholders[ph]; canon != "" {
			if strings.Contains(strings.ToLower(canon), "argon") || r.modelFamilies[canon] == model.QuotaGroupGeminiArgon {
				return true
			}
		}
		return false
	}

	if canon := r.aliases[lower]; canon != "" {
		if strings.Contains(strings.ToLower(canon), "argon") || r.modelFamilies[canon] == model.QuotaGroupGeminiArgon {
			return true
		}
	}
	base := stripOfficialModelSuffixes(lower)
	if strings.Contains(base, "argon") || r.modelFamilies[base] == model.QuotaGroupGeminiArgon {
		return true
	}
	return false
}

// KnownArgonVariants 返回注册表中动态学习到的具体 Argon 非禁用变体列表（有序去重）。
func (r *OfficialIdentityRegistry) KnownArgonVariants() []string {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.argonVariants) == 0 {
		return nil
	}
	out := make([]string, 0, len(r.argonVariants))
	for v := range r.argonVariants {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// KnownArgonOrchestratorVariants 返回注册表中动态学习到的活跃 Argon 编排器变体列表（有序去重）。
func (r *OfficialIdentityRegistry) KnownArgonOrchestratorVariants() []string {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.argonOrchestratorVariants) == 0 {
		return nil
	}
	out := make([]string, 0, len(r.argonOrchestratorVariants))
	for v := range r.argonOrchestratorVariants {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// IsOfficialCanonical 判断规范 ID 是否已收录在动态官方注册表或匹配纯结构官方命名文法。
func (r *OfficialIdentityRegistry) IsOfficialCanonical(canonicalID string) bool {
	cleaned := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(canonicalID)))
	if cleaned == "" || cleaned == "unknown" || isPlaceholderOrInternal(cleaned) {
		return false
	}
	if r != nil {
		r.mu.RLock()
		_, inAliases := r.aliases[cleaned]
		_, inDisplay := r.canonicalDisplayNames[cleaned]
		_, inFamilies := r.modelFamilies[cleaned]
		_, inWin := r.modelContextWindows[cleaned]
		r.mu.RUnlock()
		if inAliases || inDisplay || inFamilies || inWin {
			return true
		}
	}
	return matchesOfficialGrammar(cleaned)
}

func (r *OfficialIdentityRegistry) resolveAliasOrExact(rawLower string) (string, bool) {
	if r == nil || rawLower == "" {
		return "", false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if canon, ok := r.aliases[rawLower]; ok && canon != "" {
		return canon, true
	}
	if _, ok := r.canonicalDisplayNames[rawLower]; ok {
		return rawLower, true
	}
	return "", false
}

func (r *OfficialIdentityRegistry) isKnownInternal(rawLower string) bool {
	if r == nil || rawLower == "" {
		return false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.internalIdentifiers[rawLower]
	return ok
}

// Snapshot 返回当前内存注册表的独立拷贝。
func (r *OfficialIdentityRegistry) Snapshot() OfficialIdentityCacheFile {
	if r == nil {
		return OfficialIdentityCacheFile{SchemaVersion: officialIdentityCacheSchemaVersion}
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.snapshotLocked()
}

func normalizePlaceholderKey(raw string) (string, bool) {
	cleaned := stripModelWrapperPrefix(raw)
	if cleaned == "" || !placeholderKeyRegex.MatchString(cleaned) {
		return "", false
	}
	return strings.ToUpper(cleaned), true
}

// IsPlaceholderOrEmpty 判断模型标识是否为空或官方占位符（如 MODEL_PLACEHOLDER_*）。
func IsPlaceholderOrEmpty(raw string) bool {
	return isPlaceholderOrEmpty(raw)
}

func isPlaceholderOrEmpty(raw string) bool {
	cleaned := stripModelWrapperPrefix(raw)
	if cleaned == "" {
		return true
	}
	return placeholderKeyRegex.MatchString(cleaned)
}

func isPlaceholderOrInternal(raw string) bool {
	if isPlaceholderOrEmpty(raw) {
		return true
	}
	lower := strings.ToLower(stripModelWrapperPrefix(raw))
	if lower == "unknown" {
		return true
	}
	for _, prefix := range []string{"byok-", "variant-", "binding-", "catalog-", "runtime-", "official-variant:", "official-binding:"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func stripOfficialModelSuffixes(raw string) string {
	candidate := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(raw)))
	for {
		previous := candidate
		candidate = strings.TrimSpace(contextWindowSuffixRegex.ReplaceAllString(candidate, ""))
		candidate = strings.TrimSuffix(candidate, "-disabled")
		candidate = strings.TrimSuffix(candidate, "-tiered")
		candidate = internalResponseSuffixRegex.ReplaceAllString(candidate, "")
		candidate = reasoningSuffixRegex2.ReplaceAllString(candidate, "")
		if candidate == previous || candidate == "" {
			if candidate == "" {
				return previous
			}
			break
		}
	}
	return candidate
}

func normalizeLearnedCanonical(raw string) string {
	cleaned := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(raw)))
	if cleaned == "" || isPlaceholderOrInternal(cleaned) {
		return ""
	}
	return stripOfficialModelSuffixes(cleaned)
}

func matchesOfficialGrammar(lowerCanonical string) bool {
	return officialGeminiGrammarRegex.MatchString(lowerCanonical) ||
		officialClaudeGrammarRegex.MatchString(lowerCanonical) ||
		officialGPTGrammarRegex.MatchString(lowerCanonical) ||
		officialInternalNameRegex.MatchString(lowerCanonical)
}

func inferFamilyFromCanonical(canonical string) string {
	lower := strings.ToLower(strings.TrimSpace(canonical))
	switch {
	case strings.Contains(lower, "argon"):
		return model.QuotaGroupGeminiArgon
	case strings.HasPrefix(lower, "gemini-"):
		return "gemini"
	case strings.HasPrefix(lower, "claude-"):
		return "claude"
	case strings.HasPrefix(lower, "gpt-"):
		return "openai"
	default:
		return ""
	}
}

func extractCatalogContextWindow(m model.OfficialCatalogModel) int64 {
	for _, ptr := range []*int64{m.ContextWindow, m.InputTokenLimit, m.MaxTokens} {
		if ptr != nil && *ptr > 0 {
			return *ptr
		}
	}
	return 0
}

func parseContextWindowFromBracketTag(raw string) int64 {
	matches := contextWindowTagRegex.FindAllStringSubmatch(raw, -1)
	if len(matches) == 0 {
		return 0
	}
	last := matches[len(matches)-1]
	val, err := strconv.ParseFloat(last[1], 64)
	if err != nil || val <= 0 || math.IsNaN(val) || math.IsInf(val, 0) {
		return 0
	}
	unit := strings.ToLower(last[2])
	var mult float64 = 1000
	if unit == "m" {
		mult = 1_000_000
	}
	res := int64(math.Round(val * mult))
	if res <= 0 {
		return 0
	}
	return res
}

func isCatalogModelInternal(m model.OfficialCatalogModel) bool {
	if m.RawExtra != nil {
		if v, ok := m.RawExtra["isInternal"].(bool); ok && v {
			return true
		}
		if v, ok := m.RawExtra["is_internal"].(bool); ok && v {
			return true
		}
	}
	for _, id := range []string{m.CatalogModelID, m.RuntimeModelID, m.CanonicalModelID} {
		lower := strings.ToLower(stripModelWrapperPrefix(id))
		if strings.HasPrefix(lower, "tab_") || strings.HasPrefix(lower, "chat_") || strings.HasPrefix(lower, "internal_") {
			return true
		}
	}
	return false
}

func isCatalogModelDisabled(m model.OfficialCatalogModel) bool {
	if m.IsDeprecated {
		return true
	}
	if m.RawExtra != nil {
		if v, ok := m.RawExtra["disabled"].(bool); ok && v {
			return true
		}
	}
	for _, id := range []string{m.CatalogModelID, m.RuntimeModelID} {
		if strings.HasSuffix(strings.ToLower(stripModelWrapperPrefix(id)), "-disabled") {
			return true
		}
	}
	return false
}

// IsTruncatedResponseModelID 判断是否为被截断的单字母档位后缀模型名（如 -h/-l/-m）。
func IsTruncatedResponseModelID(lowerOrCleaned string) bool {
	return isTruncatedResponseModelID(lowerOrCleaned)
}

func isTruncatedResponseModelID(lowerOrCleaned string) bool {
	lower := strings.ToLower(strings.TrimSpace(lowerOrCleaned))
	// 防止类似 "-h" / "-l" / "-m" 这种单字母截断后缀污染历史自愈学习
	if idx := strings.LastIndex(lower, "-"); idx > 0 && len(lower)-idx == 2 {
		suffix := lower[idx+1:]
		if suffix == "h" || suffix == "l" || suffix == "m" {
			return true
		}
	}
	return false
}

func collectNonEmptyStrings(values ...string) []string {
	var out []string
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func appendUniqueString(slice []string, item string) []string {
	if item == "" || slices.Contains(slice, item) {
		return slice
	}
	return append(slice, item)
}

func isQuotaSummaryBucketID(id string) bool {
	lower := strings.ToLower(strings.TrimSpace(id))
	return strings.HasSuffix(lower, "-weekly") || strings.HasSuffix(lower, "-5h") || strings.HasSuffix(lower, "-daily")
}

// IsOrchestratorOrWorkerModelID 判断模型标识是否为编排器或子代理 Worker 包装变体。
// 此类变体随宿主构建号（cl=）与订阅层级（如 Ultra vs Pro）分化，不作为基础推理档位集合的必选成员。
func IsOrchestratorOrWorkerModelID(raw string) bool {
	return isOrchestratorOrWorkerModelID(raw)
}

func isOrchestratorOrWorkerModelID(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(raw)))
	return strings.Contains(lower, "orchestrator") || strings.Contains(lower, "worker")
}

func isArgonOrchestratorModelID(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(raw)))
	return strings.Contains(lower, "argon") && isOrchestratorNonWorkerModelID(lower)
}

func isOrchestratorNonWorkerModelID(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(raw)))
	return strings.Contains(lower, "orchestrator") && !strings.Contains(lower, "worker")
}
