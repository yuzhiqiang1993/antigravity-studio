package quota

import (
	"encoding/json"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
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

// parseLoadCodeAssist 解析 loadCodeAssist 响应，提取项目 ID、订阅层级与 AI 积分。
//
// 层级判据要点：
//   - currentTier.id 是产品层级（free-tier / standard-tier），付费用户也可能仍是 free-tier；
//   - paidTier.id 才是订阅判据（g1-pro-tier = Google AI Pro）；
//   - 上游所有层级的 name 都可能叫 "Antigravity"，不能用名称判断套餐；
//   - allowedTiers 只是可用层级集合，不能当作当前层级。
func parseLoadCodeAssist(body string) loadCodeAssistResult {
	out, _ := tryParseLoadCodeAssist(body)
	return out
}

func tryParseLoadCodeAssist(body string) (loadCodeAssistResult, bool) {
	out := loadCodeAssistResult{Tier: model.TierFree}

	var root map[string]any
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		return out, false
	}
	if nested, ok := root["response"].(map[string]any); ok {
		root = nested
	}

	if v, ok := root["cloudaicompanionProject"].(string); ok {
		out.ProjectID = strings.TrimSpace(v)
	}
	if id := projectIDOf(root["cloudaicompanionProject"]); out.ProjectID == "" && id != "" {
		out.ProjectID = id
	}

	if tierObj, ok := root["currentTier"].(map[string]any); ok {
		out.CurrentTierID = model.FirstTrimmedMapString(tierObj, "id", "tierId")
		out.TierName = model.FirstTrimmedMapString(tierObj, "name", "tierName", "displayName")
		if out.TierName == "" {
			out.TierName = out.CurrentTierID
		}
	}
	hasGoogleOneAICredits := false
	if tierObj, ok := root["paidTier"].(map[string]any); ok {
		out.PaidTierID = model.FirstTrimmedMapString(tierObj, "id", "tierId")
		out.PaidTierName = model.FirstTrimmedMapString(tierObj, "name", "tierName", "displayName")
		hasGoogleOneAICredits = hasPaidTierAICredits(tierObj)
	}
	if tiers, ok := root["ineligibleTiers"].([]any); ok {
		for _, raw := range tiers {
			tierObj, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			out.IneligibleTiers = append(out.IneligibleTiers, ineligibleTier{
				TierID:        model.FirstTrimmedMapString(tierObj, "tierId", "id"),
				ReasonCode:    model.FirstTrimmedMapString(tierObj, "reasonCode"),
				ReasonMessage: model.FirstTrimmedMapString(tierObj, "reasonMessage", "validationErrorMessage"),
				ValidationURL: extractValidationURLFromAny(tierObj),
			})
		}
	}
	if out.ValidationURL == "" {
		out.ValidationURL = firstValidationHTTPURL(root)
	}

	out.Tier = classifyAccountTier(out)
	if out.Tier == model.TierFree && hasGoogleOneAICredits {
		if _, known := tierFromEvidence(out.PaidTierID, out.PaidTierName); !known {
			out.Tier = model.TierPro
		}
	}
	out.IsPro = out.Tier == model.TierPro || out.Tier == model.TierUltra || out.Tier == model.TierEnterprise

	// Google One AI 积分
	if credits, ok := root["g1Credits"].(map[string]any); ok {
		if v, ok := credits["remaining"].(float64); ok {
			out.AICredits = &v
		}
	} else if v, ok := root["aiCredits"].(float64); ok {
		out.AICredits = &v
	}

	return out, true
}

func hasPaidTierAICredits(tierObj map[string]any) bool {
	credits, ok := tierObj["availableCredits"].([]any)
	if !ok {
		return false
	}
	for _, raw := range credits {
		creditObj, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		creditType := strings.ToUpper(model.FirstTrimmedMapString(creditObj, "creditType"))
		if creditType == "GOOGLE_ONE_AI" || strings.Contains(creditType, "GOOGLE_ONE") {
			return true
		}
	}
	return false
}

// projectIDOf 兼容 project 的字符串与 {id} 两种形态。
func projectIDOf(raw any) string {
	switch value := raw.(type) {
	case string:
		return strings.TrimSpace(value)
	case map[string]any:
		return model.FirstTrimmedMapString(value, "id")
	default:
		return ""
	}
}

// classifyAccountTier 先看付费计划，再看产品当前层级；两者都没有有效证据时为 FREE。
func classifyAccountTier(result loadCodeAssistResult) model.AccountTier {
	if tier, known := tierFromEvidence(result.PaidTierID, result.PaidTierName); known {
		return tier
	}
	if tier, known := tierFromEvidence(result.CurrentTierID, result.TierName); known {
		return tier
	}
	return model.TierFree
}

// tierFromEvidence 根据层级 id / name 判定套餐；known=false 表示无法识别。
func tierFromEvidence(id, name string) (model.AccountTier, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	name = strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.Contains(id, "ultra"), strings.Contains(name, "ultra"):
		return model.TierUltra, true
	case strings.Contains(id, "enterprise"), strings.Contains(name, "enterprise"):
		return model.TierEnterprise, true
	case id == "g1-pro-tier", strings.Contains(id, "pro"), strings.Contains(id, "premium"), strings.Contains(name, "google ai pro"), strings.Contains(name, "ai premium"):
		return model.TierPro, true
	case id == "free-tier", strings.Contains(name, "starter"), strings.Contains(name, "free"):
		return model.TierFree, true
	case strings.Contains(id, "standard"), strings.Contains(id, "basic"):
		// 需要付费许可的 standard/basic 层级。
		return model.TierPro, true
	default:
		return model.TierFree, false
	}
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

func firstValidationHTTPURL(obj map[string]any) string {
	for _, key := range validationURLKeys {
		if url := normalizeValidationHTTPURL(model.FirstTrimmedMapString(obj, key)); url != "" {
			return url
		}
	}
	return ""
}

func extractValidationURLFromAny(node any) string {
	switch v := node.(type) {
	case map[string]any:
		if url := firstValidationHTTPURL(v); url != "" {
			return url
		}
		for _, child := range v {
			if url := extractValidationURLFromAny(child); url != "" {
				return url
			}
		}
	case []any:
		for _, child := range v {
			if url := extractValidationURLFromAny(child); url != "" {
				return url
			}
		}
	}
	return ""
}

func decodeJSONObjectWithPrefixFallback(body string) (map[string]any, bool) {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return nil, false
	}
	var root map[string]any
	if json.Unmarshal([]byte(trimmed), &root) == nil && root != nil {
		return root, true
	}
	firstBrace := strings.IndexByte(trimmed, '{')
	lastBrace := strings.LastIndexByte(trimmed, '}')
	if firstBrace >= 0 && lastBrace > firstBrace {
		if json.Unmarshal([]byte(trimmed[firstBrace:lastBrace+1]), &root) == nil && root != nil {
			return root, true
		}
	}
	return nil, false
}

func extractValidationURLFromDetailLinks(root map[string]any) string {
	container := root
	if errObj, ok := root["error"].(map[string]any); ok && errObj != nil {
		container = errObj
	}
	details, ok := container["details"].([]any)
	if !ok {
		return ""
	}
	for _, rawDetail := range details {
		detail, ok := rawDetail.(map[string]any)
		if !ok {
			continue
		}
		links, ok := detail["links"].([]any)
		if !ok {
			continue
		}
		for _, rawLink := range links {
			linkObj, ok := rawLink.(map[string]any)
			if !ok {
				continue
			}
			url := normalizeValidationHTTPURL(model.FirstTrimmedMapString(linkObj, "url"))
			if url == "" {
				continue
			}
			desc := model.FirstTrimmedMapString(linkObj, "description")
			if strings.Contains(strings.ToLower(url), "support.google.com") || strings.EqualFold(desc, "learn more") {
				continue
			}
			return url
		}
	}
	return ""
}

func extractValidationURLFromErrorBody(body string) string {
	root, ok := decodeJSONObjectWithPrefixFallback(body)
	if !ok {
		return ""
	}
	if url := extractValidationURLFromAny(root); url != "" {
		return url
	}
	return extractValidationURLFromDetailLinks(root)
}

func extractErrorReasonFromErrorBody(body string) string {
	if root, ok := decodeJSONObjectWithPrefixFallback(body); ok {
		container := root
		if errObj, ok := root["error"].(map[string]any); ok && errObj != nil {
			container = errObj
		}
		if details, ok := container["details"].([]any); ok {
			for _, rawDetail := range details {
				detail, ok := rawDetail.(map[string]any)
				if !ok {
					continue
				}
				if reason := strings.ToUpper(strings.TrimSpace(model.FirstTrimmedMapString(detail, "reason"))); reason != "" {
					return reason
				}
			}
		}
	}
	lower := strings.ToLower(body)
	for _, marker := range []string{
		"unsupported_location",
		"user_location_not_supported",
		"location_not_supported",
		"user location is not supported",
		"location is not supported",
		"not currently available in your location",
		"not available in your location",
	} {
		if strings.Contains(lower, marker) {
			return "UNSUPPORTED_LOCATION"
		}
	}
	return ""
}

func primaryIneligibleTier(tiers []ineligibleTier) (ineligibleTier, bool) {
	if len(tiers) == 0 {
		return ineligibleTier{}, false
	}
	for _, tier := range tiers {
		if tier.ValidationURL != "" {
			return tier, true
		}
	}
	return tiers[0], true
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
