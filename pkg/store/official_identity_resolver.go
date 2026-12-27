package store

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	placeholderKeyRegex      = regexp.MustCompile(`(?i)^model_placeholder_m\d+$`)
	contextWindowTagRegex    = regexp.MustCompile(`(?i)\[(\d+(?:\.\d+)?)([km])\]`)
	contextWindowSuffixRegex = regexp.MustCompile(`(?i)\[(\d+(?:\.\d+)?)([km])\]$`)

	// 纯语法/词法级官方命名结构正则（绝不绑定任何具体型号或版本号）。
	officialGeminiGrammarRegex = regexp.MustCompile(`^gemini-(?:\d+(?:\.\d+)*-[a-z0-9]+|nano-banana-\d+(?:\.\d+)*|helium)(?:-[a-z0-9]+)*$`)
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
	return canonicalizeOfficialAlias(canon), true
}

// ResolveCanonicalDisplayName 返回规范模型 ID 的权威可读展示名；无注册名时退回纯算法派生。
func (r *OfficialIdentityRegistry) ResolveCanonicalDisplayName(canonicalID string) string {
	cleaned := canonicalizeOfficialAlias(strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(canonicalID))))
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
	// 明确的衍生后缀和唯一的展示名匹配优先，按发现顺序计价。
	var out []string
	if base, ok := strings.CutSuffix(cleaned, "-sonar"); ok && base != "" {
		out = append(out, base)
	}
	r.mu.RLock()
	disp := strings.TrimSpace(r.canonicalDisplayNames[cleaned])
	if disp != "" {
		out = appendUniqueString(out, r.pricingBaseByDisplayLocked(cleaned, disp))
	}
	if len(out) > 0 {
		r.mu.RUnlock()
		return out
	}
	if series := pricingSeriesHint(cleaned, disp); series != "" {
		out = r.pricingSeriesBasesLocked(cleaned, series)
	}
	r.mu.RUnlock()
	slices.Sort(out)
	return out
}

// 「模型名 (Orchestrator/Worker)」仅在基础展示名唯一时采用。
func (r *OfficialIdentityRegistry) pricingBaseByDisplayLocked(cleaned, disp string) string {
	base := strings.TrimSpace(displayRoleSuffixRegex.ReplaceAllString(disp, ""))
	if base == "" || strings.EqualFold(base, disp) {
		return ""
	}
	var matched string
	for id, name := range r.canonicalDisplayNames {
		if id == cleaned || !strings.EqualFold(strings.TrimSpace(name), base) {
			continue
		}
		if matched != "" {
			return ""
		}
		matched = id
	}
	return matched
}

func containsPricingRole(s string) bool {
	return strings.Contains(s, "orchestrator") || strings.Contains(s, "worker")
}

// 先取「Orchestrator/Worker (<Series>)」中的系列名，再尝试编排 ID 的末段。
func pricingSeriesHint(cleaned, disp string) string {
	if !containsPricingRole(cleaned) && !containsPricingRole(strings.ToLower(disp)) {
		return ""
	}
	if m := displayRolePrefixRegex.FindStringSubmatch(disp); len(m) == 2 {
		if hint := strings.ToLower(strings.TrimSpace(m[1])); hint != "" {
			return hint
		}
	}
	idx := strings.LastIndexByte(cleaned, '-')
	if idx < 0 {
		return ""
	}
	tail := cleaned[idx+1:]
	switch tail {
	case "pro", "flash", "lite", "ultra", "mini", "nano", "agy", "g1", "orchestrator", "worker":
		return ""
	}
	return tail
}

func (r *OfficialIdentityRegistry) pricingSeriesBasesLocked(cleaned, series string) []string {
	eligible := func(id string) bool {
		return id != "" && id != cleaned && !containsPricingRole(id) && !isQuotaSummaryBucketID(id)
	}
	var bases []string
	suffixID, suffixDisp := "-"+series, " "+series
	for id, name := range r.canonicalDisplayNames {
		if !eligible(id) {
			continue
		}
		if !strings.HasSuffix(id, suffixID) {
			display := strings.ToLower(strings.TrimSpace(name))
			if display != series && !strings.HasSuffix(display, suffixDisp) {
				continue
			}
		}
		bases = append(bases, id)
	}
	// 同后缀且已有展示名的 ID 已由上面的遍历覆盖，只补充其余规范 ID。
	for id, canonical := range r.aliases {
		if _, seen := r.canonicalDisplayNames[id]; !seen && id == canonical && strings.HasSuffix(id, suffixID) && eligible(id) {
			bases = append(bases, id)
		}
	}
	return bases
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
			lookupKey = canonicalizeOfficialAlias(canon)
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
		return canonicalizeOfficialAlias(canon), true
	}
	if _, ok := r.canonicalDisplayNames[rawLower]; ok {
		return canonicalizeOfficialAlias(rawLower), true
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
	cleaned := stripModelWrapperPrefix(raw)
	if cleaned == "" {
		return true
	}
	return placeholderKeyRegex.MatchString(cleaned)
}

func isPlaceholderOrInternal(raw string) bool {
	if IsPlaceholderOrEmpty(raw) {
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

func canonicalizeOfficialAlias(canonical string) string {
	if canonical == "gemini-4-helium" {
		return "gemini-helium"
	}
	return canonical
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
				return canonicalizeOfficialAlias(previous)
			}
			break
		}
	}
	return canonicalizeOfficialAlias(candidate)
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
	if m.HasFlag("isInternal", "is_internal") {
		return true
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
	if m.HasFlag("disabled") {
		return true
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
