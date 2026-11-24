package session

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type optimizeSupport uint8

const (
	optimizeUnknown optimizeSupport = iota
	optimizeSupported
	optimizeDenied
)

// 同一目录 ID 的额度身份可跨快照识别；是否支持该 ID 仍只看当前账号。
func optimizeIsArgon(modelID string, quotas map[string]model.AccountQuotaSnapshot) bool {
	if (model.ModelQuotaInfo{ID: modelID}).HasArgonIdentity() {
		return true
	}
	for _, snap := range quotas {
		if snap.IsForbidden || snap.IsError {
			continue
		}
		for _, m := range snap.Models {
			if strings.EqualFold(strings.TrimSpace(m.ID), modelID) && m.HasArgonIdentity() {
				return true
			}
		}
	}
	return false
}

func optimizeModelQuota(snap model.AccountQuotaSnapshot, modelID string, argon bool) (support optimizeSupport, remaining float64) {
	if snap.IsForbidden || snap.IsError {
		return optimizeDenied, 0
	}
	family := strings.ToLower(modelID)
	for _, m := range snap.Models {
		if argon && m.Disabled && strings.HasSuffix(strings.ToLower(strings.TrimSpace(m.ID)), "-disabled") && m.HasArgonIdentity() {
			return optimizeDenied, 0
		}
		if !strings.EqualFold(strings.TrimSpace(m.ID), modelID) {
			continue
		}
		if m.Disabled || m.IsExhausted || m.IsInternal || m.IsDeprecated {
			return optimizeDenied, 0
		}
		support = optimizeSupported
		if m.RemainingFraction > 0 && (remaining == 0 || m.RemainingFraction < remaining) {
			remaining = m.RemainingFraction
		}
		if m.Family != nil && strings.TrimSpace(*m.Family) != "" {
			family = strings.ToLower(strings.TrimSpace(*m.Family))
		}
	}

	// 第三方模型共用 Claude 汇总桶；无已知归属时只使用精确模型额度。
	var scope string
	switch {
	case argon:
		scope = "gemini"
		if snap.HasIndependentArgonQuota(model.ModelQuotaInfo.HasArgonIdentity) {
			scope = model.QuotaGroupGeminiArgon
		}
	case IsGeminiModel(family):
		scope = "gemini"
	case strings.Contains(family, "claude"), strings.Contains(family, "anthropic"), strings.Contains(family, "gpt"), strings.Contains(family, "openai"), strings.Contains(family, "3p"):
		scope = "claude"
	default:
		return support, remaining
	}
	for _, g := range snap.Groups {
		for _, b := range g.Buckets {
			if b.Disabled || !g.BucketMatchesScope(b, scope, model.ModelQuotaInfo.HasArgonIdentity) {
				continue
			}
			if b.IsExhausted || b.RemainingFraction <= 0 {
				return optimizeDenied, 0
			}
			if remaining <= 0 || b.RemainingFraction < remaining {
				remaining = b.RemainingFraction
			}
		}
	}
	return support, remaining
}

func selectUsableOptimizeAccounts(
	primary *model.AccountInfo,
	list []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	modelID string,
) []model.AccountInfo {
	type rankedAcc struct {
		acc          model.AccountInfo
		support      optimizeSupport
		tier         int
		activeScore  int
		quotaFrac    float64
		originalRank int
	}
	argon := optimizeIsArgon(modelID, quotas)
	seen := make(map[string]struct{}, len(list)+1)
	ranked := make([]rankedAcc, 0, len(list)+1)
	rank := 0
	add := func(acc *model.AccountInfo, isPrimary bool) {
		if !isUsableAccountToken(acc) || acc.Status == model.AccountStatusError {
			return
		}
		key := strings.TrimSpace(acc.ID)
		if key == "" {
			key = strings.TrimSpace(acc.Profile.Email) + "|" + strings.TrimSpace(acc.Tokens.AccessToken)
		}
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		rank++

		tier := 1
		frac := 0.5
		support := optimizeUnknown
		if snap, ok := quotas[acc.ID]; ok {
			var remaining float64
			support, remaining = optimizeModelQuota(snap, modelID, argon)
			if support == optimizeDenied {
				return
			}
			if remaining > 0 {
				tier = 0
				frac = remaining
			}
		}
		activeScore := 0
		if isPrimary {
			activeScore += 2
		}
		if acc.Status == model.AccountStatusActive || acc.IsActive {
			activeScore += 1
		}
		ranked = append(ranked, rankedAcc{
			acc:          *acc,
			support:      support,
			tier:         tier,
			activeScore:  activeScore,
			quotaFrac:    frac,
			originalRank: rank,
		})
	}

	if primary != nil {
		add(primary, true)
	}
	for i := range list {
		add(&list[i], false)
	}

	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].support != ranked[j].support {
			return ranked[i].support == optimizeSupported
		}
		if ranked[i].tier != ranked[j].tier {
			return ranked[i].tier < ranked[j].tier
		}
		if ranked[i].activeScore != ranked[j].activeScore {
			return ranked[i].activeScore > ranked[j].activeScore
		}
		if ranked[i].quotaFrac != ranked[j].quotaFrac {
			return ranked[i].quotaFrac > ranked[j].quotaFrac
		}
		return ranked[i].originalRank < ranked[j].originalRank
	})

	out := make([]model.AccountInfo, 0, len(ranked))
	for i := range ranked {
		out = append(out, ranked[i].acc)
	}
	return out
}

func isUsableAccountToken(account *model.AccountInfo) bool {
	if account == nil {
		return false
	}
	access := strings.TrimSpace(account.Tokens.AccessToken)
	if access == "" || strings.HasPrefix(access, "host:") || account.Tokens.ExpiryTimestamp < 0 {
		return false
	}
	expirySec := account.Tokens.ExpiryTimestamp
	if expirySec > 100_000_000_000 {
		expirySec /= 1000
	}
	if expirySec > 0 && expirySec <= time.Now().Unix() {
		return false
	}
	return true
}

// IsGeminiModel 判断模型是否属于 Gemini 系列。
func IsGeminiModel(modelID string) bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(modelID)), "gemini")
}

func isPlaceholderOptimizeID(id string) bool {
	lower := strings.ToLower(strings.TrimSpace(model.NormalizeModelID(id)))
	return lower == "" || strings.HasPrefix(lower, "model_placeholder_") || model.IsShortPlaceholderModelID(lower)
}

// IsExcludedOptimizeModel 判断模型 ID 是否应从提示词优化默认列表中排除（如内部/禁用/层级别名）。
func IsExcludedOptimizeModel(id string) bool {
	lower := strings.ToLower(strings.TrimSpace(model.NormalizeModelID(id)))
	if lower == "" || isPlaceholderOptimizeID(lower) || strings.Contains(lower, "argon") {
		return true
	}
	for _, prefix := range []string{"tab_", "chat_", "internal_", "byok-"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	for _, suffix := range []string{"-trial", "-disabled", "-tiered"} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	for _, kw := range []string{"checkpointer", "summarizer", "live", "-tiered-", "-disabled-"} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return model.HasNonTextTitleModality(lower)
}

// ScoreOptimizeModelCandidate 对候选优化模型按极速响应优先级打分（Gemini Flash 极速档优先于 High/Pro）。
func ScoreOptimizeModelCandidate(id string) int {
	lower := strings.ToLower(strings.TrimSpace(id))
	score := ExtractModelVersionScore(lower)
	tokens := strings.FieldsFunc(lower, func(r rune) bool {
		return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.')
	})
	var hasFlash, hasLite, hasPro, hasMinimal, hasLow, hasMedium, hasHigh, hasHeavy bool
	for _, tok := range tokens {
		switch tok {
		case "flash":
			hasFlash = true
		case "lite":
			hasLite = true
		case "pro":
			hasPro = true
		case "minimal":
			hasMinimal = true
		case "low":
			hasLow = true
		case "medium", "med":
			hasMedium = true
		case "high":
			hasHigh = true
		case "thinking", "max", "ultra":
			hasHeavy = true
		}
	}
	if hasFlash {
		score += 2000
	} else if hasLite {
		score += 1500
	} else if hasPro {
		score += 400
	}
	if hasFlash && hasLite {
		score += 45
	}
	if strings.Contains(lower, "gemini") {
		score += 300
	}
	// 提示词改写优先低思考/极速档位，减少高思考推理延迟。
	switch {
	case hasHeavy:
		score -= 120
	case hasHigh:
		score -= 80
	case hasMedium:
		score -= 20
	case hasMinimal:
		score += 60
	case hasLow:
		score += 40
	case !hasLite:
		score += 20
	}
	return score
}

var optimizeCandidateVersionRegex = regexp.MustCompile(`(\d+)(?:[._-](\d+))?`)

// ExtractModelVersionScore 从小写模型 ID 中提取主次版本号得分。
func ExtractModelVersionScore(lowerID string) int {
	matches := optimizeCandidateVersionRegex.FindAllStringSubmatch(lowerID, -1)
	best := 0
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		major, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		minor := 0
		if len(m) >= 3 && m[2] != "" {
			if parsedMinor, err := strconv.Atoi(m[2]); err == nil {
				minor = parsedMinor
			}
		}
		if val := major*100 + minor*10; val > best {
			best = val
		}
	}
	return best
}

var gemini3Or4AuxPattern = regexp.MustCompile(`(?i)(?:^|[/._-])gemini[-_]?[34](?:\D|$)`)

type auxiliaryThinkingResolveOpts struct {
	officialModels    []model.OfficialCatalogModel
	lookupPlaceholder func(string) (string, bool)
}

func auxiliaryThinkingConfig(
	modelID string,
	account *model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	opts ...auxiliaryThinkingResolveOpts,
) map[string]any {
	norm := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model.NormalizeModelID(modelID))), "models/")
	if norm == "" {
		return nil
	}
	var opt auxiliaryThinkingResolveOpts
	if len(opts) > 0 {
		opt = opts[0]
	}
	resolved := norm
	if opt.lookupPlaceholder != nil {
		if canon, ok := opt.lookupPlaceholder(norm); ok && strings.TrimSpace(canon) != "" {
			resolved = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(canon)), "models/")
		} else if strings.HasPrefix(norm, "model_placeholder_") {
			return nil
		}
	} else if strings.HasPrefix(norm, "model_placeholder_") {
		return nil
	}

	identifiers := collectAuxiliaryModelIdentifiers(norm, resolved, account, quotas, opt.lookupPlaceholder)
	if isCatalogFixedOrDisabledThinking(identifiers, opt.officialModels) {
		return nil
	}
	for _, id := range identifiers {
		if hasFixedThinkingTierIdentifier(id) {
			return nil
		}
	}
	if model.IsGemini25Flash(resolved) && !strings.Contains(resolved, "lite") {
		return map[string]any{"thinkingBudget": 0}
	}
	if gemini3Or4AuxPattern.MatchString(resolved) && !strings.Contains(resolved, "lite") {
		return map[string]any{"thinkingLevel": "LOW"}
	}
	return nil
}

func collectAuxiliaryModelIdentifiers(
	norm, resolved string,
	account *model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	lookupPlaceholder func(string) (string, bool),
) []string {
	identifiers := []string{norm}
	if resolved != norm {
		identifiers = append(identifiers, resolved)
	}
	if quotas == nil {
		return identifiers
	}
	collectFromSnap := func(snap model.AccountQuotaSnapshot) {
		for _, q := range snap.Models {
			qID := strings.ToLower(model.NormalizeModelID(q.ID))
			qRT := strings.ToLower(model.NormalizeModelID(q.RuntimeModelID))
			if qID != norm && qRT != norm && qID != resolved && qRT != resolved {
				continue
			}
			for _, extra := range []string{qID, qRT} {
				if extra == "" {
					continue
				}
				identifiers = append(identifiers, extra)
				if lookupPlaceholder != nil {
					if canon, ok := lookupPlaceholder(extra); ok && canon != "" {
						identifiers = append(identifiers, strings.TrimPrefix(strings.ToLower(strings.TrimSpace(canon)), "models/"))
					}
				}
			}
		}
	}
	if account != nil {
		if snap, ok := quotas[account.ID]; ok {
			collectFromSnap(snap)
		}
		return identifiers
	}
	for _, snap := range quotas {
		collectFromSnap(snap)
	}
	return identifiers
}

func isCatalogFixedOrDisabledThinking(identifiers []string, official []model.OfficialCatalogModel) bool {
	if len(official) == 0 {
		return false
	}
	matchSet := make(map[string]bool, len(identifiers))
	for _, id := range identifiers {
		if clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model.NormalizeModelID(id))), "models/"); clean != "" {
			matchSet[clean] = true
		}
	}
	for _, m := range official {
		matched := false
		for _, raw := range []string{m.CatalogModelID, m.CanonicalModelID, m.RuntimeModelID} {
			if clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model.NormalizeModelID(raw))), "models/"); clean != "" && matchSet[clean] {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		if !m.SupportsReasoning {
			return true
		}
		if m.ReasoningProfile != nil && m.ReasoningProfile.Level != nil {
			lvl := strings.ToLower(strings.TrimSpace(*m.ReasoningProfile.Level))
			if lvl != "" && lvl != "adaptive" {
				return true
			}
		}
	}
	return false
}

func hasFixedThinkingTierIdentifier(id string) bool {
	stripped := strings.TrimSpace(model.StripContextWindowSuffix(strings.ToLower(strings.TrimSpace(id))))
	if stripped == "" {
		stripped = strings.ToLower(strings.TrimSpace(id))
	}
	for _, suffix := range []string{
		"-low", "_low", "-minimal", "_minimal",
		"-medium", "_medium", "-mid", "_mid",
		"-high", "_high", "-xhigh", "_xhigh", "-x-high", "-x_high",
		"-max", "_max", "-tiered", "_tiered",
		"-off", "_off", "-none", "_none", "-disabled", "_disabled",
	} {
		if strings.HasSuffix(stripped, suffix) {
			return true
		}
	}
	return false
}
