package quota

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

// ineligibleTier 上游给出的不可用层级及原因（如地区不支持免费层级）。
type ineligibleTier struct {
	TierID        string
	ReasonCode    string
	ReasonMessage string
	ValidationURL string
}

// loadCodeAssistResult loadCodeAssist 的解析结果。
type loadCodeAssistResult struct {
	ProjectID string
	TierName  string
	// CurrentTierID 产品当前层级 id（free-tier / standard-tier）。
	CurrentTierID string
	// PaidTierID/PaidTierName 当前生效的付费计划（g1-pro-tier = Google AI Pro）。
	PaidTierID   string
	PaidTierName string
	// IneligibleTiers 无可用层级时的原因列表。
	IneligibleTiers []ineligibleTier
	ValidationURL   string
	Tier            model.AccountTier
	IsPro           bool
	AICredits       *float64
}

// tryParseLoadCodeAssist 解析 loadCodeAssist 响应，提取项目 ID、订阅层级与 AI 积分。
//
// 层级判据要点：
//   - currentTier.id 是产品层级（free-tier / standard-tier），付费用户也可能仍是 free-tier；
//   - paidTier.id 才是订阅判据（g1-pro-tier = Google AI Pro）；
//   - 上游所有层级的 name 都可能叫 "Antigravity"，不能用名称判断套餐；
//   - allowedTiers 只是可用层级集合，不能当作当前层级。
func tryParseLoadCodeAssist(body string) (loadCodeAssistResult, bool) {
	out := loadCodeAssistResult{Tier: model.TierFree}

	var root jsonwire.Object
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		return out, false
	}
	root = quotaResponseObject(root)
	out.ProjectID = root.FirstString("cloudaicompanionProject")
	if out.ProjectID == "" {
		out.ProjectID = root.Object("cloudaicompanionProject").FirstString("id")
	}

	if tierObj := root.Object("currentTier"); tierObj != nil {
		out.CurrentTierID = tierObj.FirstString("id", "tierId")
		out.TierName = tierObj.FirstString("name", "tierName", "displayName")
		if out.TierName == "" {
			out.TierName = out.CurrentTierID
		}
	}
	hasGoogleOneAICredits := false
	if tierObj := root.Object("paidTier"); tierObj != nil {
		out.PaidTierID = tierObj.FirstString("id", "tierId")
		out.PaidTierName = tierObj.FirstString("name", "tierName", "displayName")
		hasGoogleOneAICredits = hasPaidTierAICredits(tierObj)
	}
	for _, tierObj := range root.Objects("ineligibleTiers") {
		out.IneligibleTiers = append(out.IneligibleTiers, ineligibleTier{
			TierID:        tierObj.FirstString("tierId", "id"),
			ReasonCode:    tierObj.FirstString("reasonCode"),
			ReasonMessage: tierObj.FirstString("reasonMessage", "validationErrorMessage"),
			ValidationURL: validationURLInObject(tierObj),
		})
	}
	if out.ValidationURL == "" {
		out.ValidationURL = firstValidationHTTPURL(root)
	}

	out.Tier = classifyAccountTier(out)
	if out.Tier == model.TierFree && hasGoogleOneAICredits {
		if _, known := model.TierFromEvidence(out.PaidTierID, out.PaidTierName); !known {
			out.Tier = model.TierPro
		}
	}
	out.IsPro = out.Tier == model.TierPro || out.Tier == model.TierUltra || out.Tier == model.TierEnterprise

	// Google One AI 积分
	if credits := root.Object("g1Credits"); credits != nil {
		if v, ok := credits.Float("remaining"); ok {
			out.AICredits = &v
		}
	} else if v, ok := root.Float("aiCredits"); ok {
		out.AICredits = &v
	}

	return out, true
}

func hasPaidTierAICredits(tierObj jsonwire.Object) bool {
	for _, creditObj := range tierObj.Objects("availableCredits") {
		creditType := strings.ToUpper(creditObj.FirstString("creditType"))
		if creditType == "GOOGLE_ONE_AI" || strings.Contains(creditType, "GOOGLE_ONE") {
			return true
		}
	}
	return false
}

// classifyAccountTier 先看付费计划，再看产品当前层级；两者都没有有效证据时为 FREE。
func classifyAccountTier(result loadCodeAssistResult) model.AccountTier {
	if tier, known := model.TierFromEvidence(result.PaidTierID, result.PaidTierName); known {
		return tier
	}
	if tier, known := model.TierFromEvidence(result.CurrentTierID, result.TierName); known {
		return tier
	}
	return model.TierFree
}

var validationURLKeys = []string{
	"validationUrl",
	"validation_url",
	"verifyUrl",
	"verify_url",
	"verificationUrl",
	"verification_url",
}

func normalizeValidationHTTPURL(raw string) string {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return ""
	}
	cleaned = strings.ReplaceAll(cleaned, `\u0026`, "&")
	cleaned = strings.ReplaceAll(cleaned, `\/`, "/")
	lower := strings.ToLower(cleaned)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return ""
	}
	if strings.ContainsAny(cleaned, " \t\r\n") {
		return ""
	}
	return cleaned
}

func firstValidationHTTPURL(obj jsonwire.Object) string {
	for _, key := range validationURLKeys {
		if url := normalizeValidationHTTPURL(obj.FirstString(key)); url != "" {
			return url
		}
	}
	return ""
}

func validationURLInObject(obj jsonwire.Object) string {
	if url := firstValidationHTTPURL(obj); url != "" {
		return url
	}
	for _, raw := range obj {
		if url := validationURLInValue(raw); url != "" {
			return url
		}
	}
	return ""
}

func validationURLInValue(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	switch raw[0] {
	case '{':
		return validationURLInObject(jsonwire.ViewObject(raw))
	case '[':
		for _, child := range jsonwire.Array(raw) {
			if url := validationURLInValue(child); url != "" {
				return url
			}
		}
	}
	return ""
}

func decodeJSONObjectWithPrefixFallback(body string) (jsonwire.Object, bool) {
	trimmed := strings.TrimSpace(body)
	first, last := strings.IndexByte(trimmed, '{'), strings.LastIndexByte(trimmed, '}')
	if first < 0 || last <= first {
		return nil, false
	}
	obj := jsonwire.ParseObject([]byte(trimmed[first : last+1]))
	return obj, obj != nil
}

func quotaErrorDetails(root jsonwire.Object) []jsonwire.Object {
	if nested := root.Object("error"); nested != nil {
		root = nested
	}
	return root.Objects("details")
}

func extractValidationURLFromDetailLinks(root jsonwire.Object) string {
	for _, detail := range quotaErrorDetails(root) {
		for _, link := range detail.Objects("links") {
			url := normalizeValidationHTTPURL(link.FirstString("url"))
			if url == "" || strings.Contains(strings.ToLower(url), "support.google.com") || strings.EqualFold(link.FirstString("description"), "learn more") {
				continue
			}
			return url
		}
	}
	return ""
}

var fallbackVerifyURLRegex = regexp.MustCompile(`(?i)https?://(?:accounts\.google\.com|g\.co/verify)/[^\s"'<>]+`)

func extractValidationURLFromErrorBody(body string) string {
	if root, ok := decodeJSONObjectWithPrefixFallback(body); ok {
		if url := validationURLInObject(root); url != "" {
			return url
		}
		if url := extractValidationURLFromDetailLinks(root); url != "" {
			return url
		}
	}
	if match := fallbackVerifyURLRegex.FindString(body); match != "" {
		return normalizeValidationHTTPURL(strings.TrimRight(match, `,}]".);>`))
	}
	return ""
}

func extractErrorReasonFromErrorBody(body string) string {
	if root, ok := decodeJSONObjectWithPrefixFallback(body); ok {
		for _, detail := range quotaErrorDetails(root) {
			if reason := strings.ToUpper(detail.FirstString("reason")); reason != "" {
				return reason
			}
		}
	}
	if model.IsAccountSuspendedMessage(body) {
		return "TOS_VIOLATION"
	}
	lower := strings.ToLower(body)
	if isUnsupportedLocationText(lower) {
		return "UNSUPPORTED_LOCATION"
	}
	if strings.Contains(lower, "validation_required") ||
		strings.Contains(lower, "verify your account") ||
		strings.Contains(lower, "g.co/verify/") {
		return "VALIDATION_REQUIRED"
	}
	if strings.Contains(lower, "age_verification_required") || strings.Contains(lower, "under_age") ||
		strings.Contains(lower, "age verification") {
		return "AGE_VERIFICATION_REQUIRED"
	}
	if strings.Contains(lower, "workspace_admin_disabled") || strings.Contains(lower, "enterprise_not_supported") {
		return "WORKSPACE_ADMIN_DISABLED"
	}
	if strings.Contains(lower, "subscription_required") || strings.Contains(lower, "does not have a valid license") {
		return "SUBSCRIPTION_REQUIRED"
	}
	return ""
}

func isUnsupportedLocationText(lower string) bool {
	if network.HasLocationUnsupportedPhrase(lower) {
		return true
	}
	for _, marker := range []string{"unsupported_location", "user_location_not_supported", "location_not_supported"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func ineligibleTierPriority(tier ineligibleTier) int {
	if model.IsAccountSuspendedMessage(tier.ReasonCode) || model.IsAccountSuspendedMessage(tier.ReasonMessage) {
		return 100
	}
	reason := strings.ToUpper(strings.TrimSpace(tier.ReasonCode))
	if reason == "VALIDATION_REQUIRED" {
		if tier.ValidationURL != "" {
			return 80
		}
		return 70
	}
	if tier.ValidationURL != "" {
		return 60
	}
	if isUnsupportedLocationText(strings.ToLower(reason + " " + tier.ReasonMessage)) {
		return 50
	}
	switch reason {
	case "SUBSCRIPTION_REQUIRED", "AGE_VERIFICATION_REQUIRED", "UNDER_AGE",
		"WORKSPACE_ADMIN_DISABLED", "ENTERPRISE_NOT_SUPPORTED", "CONSUMER_TERMS_NOT_ACCEPTED":
		return 40
	}
	return 10
}

func primaryIneligibleTier(tiers []ineligibleTier) (ineligibleTier, bool) {
	if len(tiers) == 0 {
		return ineligibleTier{}, false
	}
	best := tiers[0]
	bestScore := ineligibleTierPriority(best)
	for _, tier := range tiers[1:] {
		if score := ineligibleTierPriority(tier); score > bestScore {
			best, bestScore = tier, score
		}
	}
	return best, true
}

func (r loadCodeAssistResult) primaryIneligibleReason() string {
	tier, ok := primaryIneligibleTier(r.IneligibleTiers)
	if !ok {
		return ""
	}
	if reason := strings.TrimSpace(tier.ReasonMessage); reason != "" {
		return reason
	}
	return strings.TrimSpace(tier.ReasonCode)
}

// applyTierEvidence 把层级证据写入快照（含 403 快照，便于前端解释无可用层级的原因）。
func applyTierEvidence(snapshot *model.AccountQuotaSnapshot, parsed loadCodeAssistResult) {
	snapshot.CurrentTierID = parsed.CurrentTierID
	snapshot.PaidTierID = parsed.PaidTierID
	snapshot.PaidTierName = parsed.PaidTierName
	if tier, ok := primaryIneligibleTier(parsed.IneligibleTiers); ok {
		snapshot.IneligibleTierID = tier.TierID
		snapshot.IneligibleReason = tier.ReasonCode
		snapshot.IneligibleMessage = tier.ReasonMessage
		if tier.ValidationURL != "" {
			snapshot.ValidationURL = tier.ValidationURL
		}
	}
	if snapshot.ValidationURL == "" && parsed.ValidationURL != "" {
		snapshot.ValidationURL = parsed.ValidationURL
	}
}
