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
	Tier            model.AccountTier
	IsPro           bool
	AICredits       *float64
}

// EffectiveUserTier 返回供上游特性分级接口使用的订阅层级标识（paidTier 优先，回退 currentTier）。
func (r loadCodeAssistResult) EffectiveUserTier() string {
	if tier := strings.TrimSpace(r.PaidTierID); tier != "" {
		return tier
	}
	return strings.TrimSpace(r.CurrentTierID)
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
		out.CurrentTierID = firstString(tierObj, "id", "tierId")
		out.TierName = firstString(tierObj, "name", "tierName", "displayName")
		if out.TierName == "" {
			out.TierName = out.CurrentTierID
		}
	}
	hasGoogleOneAICredits := false
	if tierObj, ok := root["paidTier"].(map[string]any); ok {
		out.PaidTierID = firstString(tierObj, "id", "tierId")
		out.PaidTierName = firstString(tierObj, "name", "tierName", "displayName")
		hasGoogleOneAICredits = hasPaidTierAICredits(tierObj)
	}
	if tiers, ok := root["ineligibleTiers"].([]any); ok {
		for _, raw := range tiers {
			tierObj, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			out.IneligibleTiers = append(out.IneligibleTiers, ineligibleTier{
				TierID:        firstString(tierObj, "tierId", "id"),
				ReasonCode:    jsonStringField(tierObj, "reasonCode"),
				ReasonMessage: jsonStringField(tierObj, "reasonMessage"),
			})
		}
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
		creditType := strings.ToUpper(jsonStringField(creditObj, "creditType"))
		if creditType == "GOOGLE_ONE_AI" || strings.Contains(creditType, "GOOGLE_ONE") {
			return true
		}
	}
	return false
}

// jsonStringField 读取字符串字段（去空白）。
func jsonStringField(obj map[string]any, key string) string {
	value, ok := obj[key].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(value)
}

// projectIDOf 兼容 project 的字符串与 {id} 两种形态。
func projectIDOf(raw any) string {
	switch value := raw.(type) {
	case string:
		return strings.TrimSpace(value)
	case map[string]any:
		return jsonStringField(value, "id")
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

// applyTierEvidence 把层级证据写入快照（含 403 快照，便于前端解释无可用层级的原因）。
func applyTierEvidence(snapshot *model.AccountQuotaSnapshot, parsed loadCodeAssistResult) {
	snapshot.CurrentTierID = parsed.CurrentTierID
	snapshot.PaidTierID = parsed.PaidTierID
	snapshot.PaidTierName = parsed.PaidTierName
	if len(parsed.IneligibleTiers) == 0 {
		return
	}
	tier := parsed.IneligibleTiers[0]
	snapshot.IneligibleTierID = tier.TierID
	snapshot.IneligibleReason = tier.ReasonCode
	snapshot.IneligibleMessage = tier.ReasonMessage
}
