package pool

import (
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

var displayLevelTokens = []string{
	"thinking", "adaptive", "x-high", "x_high", "xhigh",
	"medium", "auto", "custom", "default", "high", "max", "low", "off", "minimal",
}

// isFamilyLevelModelID 判断输入标识是否仅为模型族/调度组名称而非具体模型。
func isFamilyLevelModelID(raw string) bool {
	norm := strings.ToLower(model.NormalizeModelID(raw))
	return norm == "" || norm == "gemini" || norm == "claude" || norm == model.QuotaGroupGeminiArgon
}

func isPlaceholderModelID(norm string) bool {
	return strings.HasPrefix(strings.ToUpper(norm), "MODEL_PLACEHOLDER_")
}

func cleanSeriesDisplayName(displayName, fallbackKey string) string {
	text := strings.TrimSpace(displayName)
	if text == "" {
		return fallbackKey
	}
	for {
		lower := strings.ToLower(text)
		changed := false
		for _, tok := range displayLevelTokens {
			paren := "(" + tok
			if idx := strings.LastIndex(lower, paren); idx >= 0 && strings.HasSuffix(lower, ")") {
				text = strings.TrimSpace(text[:idx])
				changed = true
				break
			}
			suffix := " " + tok
			if strings.HasSuffix(lower, suffix) {
				text = strings.TrimSpace(text[:len(text)-len(suffix)])
				changed = true
				break
			}
		}
		if !changed {
			break
		}
	}
	if text == "" {
		return fallbackKey
	}
	return text
}

func isNonTieredExactModel(rawID, displayName string) bool {
	disp := strings.TrimSpace(displayName)
	if disp == "" {
		return false
	}
	if !strings.EqualFold(disp, cleanSeriesDisplayName(disp, "")) {
		return false
	}
	norm := strings.ToLower(strings.TrimSpace(model.NormalizeModelID(rawID)))
	if norm == "" {
		return false
	}
	if strings.EqualFold(disp, norm) {
		return false
	}
	if isPlaceholderModelID(norm) {
		return true
	}
	return model.ModelSeriesKey(norm) == norm
}

func modelQuotaInfoFamily(q model.ModelQuotaInfo) string {
	if isArgonQuota(q) ||
		(q.RuntimeModelID != "" && ResolveQuotaFamily(q.RuntimeModelID) == model.QuotaGroupGeminiArgon) ||
		q.HasArgonIdentity() {
		return model.QuotaGroupGeminiArgon
	}
	if q.Family != nil && strings.TrimSpace(*q.Family) != "" {
		fam := strings.ToLower(strings.TrimSpace(*q.Family))
		if fam == model.QuotaGroupGeminiArgon {
			return model.QuotaGroupGeminiArgon
		}
		return ResolveModelFamily(fam)
	}
	return ResolveQuotaFamily(q.ID)
}

func resolveRequestedExactModelMeta(modelID string, poolQuotas ...map[string]model.AccountQuotaSnapshot) (quotaFamily, exactDisplayName string, ok bool) {
	id := model.NormalizeModelID(modelID)
	if id == "" || isFamilyLevelModelID(id) {
		return "", "", false
	}

	for _, qmap := range poolQuotas {
		for _, snap := range qmap {
			for _, q := range snap.Models {
				if !modelQuotaMatches(q, id) {
					continue
				}
				if !isNonTieredExactModel(q.ID, q.DisplayName) {
					return "", "", false
				}
				disp := strings.TrimSpace(q.DisplayName)
				fam := modelQuotaInfoFamily(q)
				if exactDisplayName != "" && (!strings.EqualFold(exactDisplayName, disp) || quotaFamily != fam) {
					return "", "", false
				}
				exactDisplayName = disp
				quotaFamily = fam
			}
		}
	}
	if exactDisplayName != "" && quotaFamily != "" {
		return quotaFamily, exactDisplayName, true
	}

	reg := store.DefaultOfficialIdentityRegistry()
	if reg == nil {
		return "", "", false
	}
	disp, found := reg.LookupExactModelDisplayName(id)
	if !found || !isNonTieredExactModel(id, disp) {
		return "", "", false
	}
	fam := ResolveQuotaFamily(id)
	if strings.Contains(strings.ToLower(disp), "argon") {
		fam = model.QuotaGroupGeminiArgon
	}
	return fam, disp, true
}

// ResolveAccountEquivalentModel 在目标账号快照缺少精确模型 ID 时，解析同模型族、同完整展示名且无推理档位后缀的
// 跨订阅层级同义变体（例如 Ultra 的 gemini-pro-orchestrator-argon/M681 与 Pro 的 gemini-pro-orchestrator-g1-pro/M668）。
// 若目标快照已存在精确匹配（含显式 Disabled）或带具体思考档位后缀，一律返回 false，绝不跨档位放宽权限。
func ResolveAccountEquivalentModel(
	snap *model.AccountQuotaSnapshot,
	modelID string,
	poolQuotas ...map[string]model.AccountQuotaSnapshot,
) (model.ModelQuotaInfo, bool) {
	if snap == nil || snap.IsForbidden || snap.IsError || len(snap.Models) == 0 {
		return model.ModelQuotaInfo{}, false
	}
	id := model.NormalizeModelID(modelID)
	if id == "" || isFamilyLevelModelID(id) {
		return model.ModelQuotaInfo{}, false
	}
	for _, q := range snap.Models {
		if modelQuotaMatches(q, id) {
			return model.ModelQuotaInfo{}, false
		}
	}

	reqFamily, reqDisplay, ok := resolveRequestedExactModelMeta(id, poolQuotas...)
	if !ok {
		return model.ModelQuotaInfo{}, false
	}

	var matched model.ModelQuotaInfo
	matchedID := ""
	for _, cand := range snap.Models {
		if cand.Disabled || !isNonTieredExactModel(cand.ID, cand.DisplayName) {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(cand.DisplayName), reqDisplay) {
			continue
		}
		if modelQuotaInfoFamily(cand) != reqFamily {
			continue
		}
		candID := model.NormalizeModelID(cand.ID)
		if candID == "" {
			continue
		}
		if matchedID != "" && !strings.EqualFold(matchedID, candID) {
			return model.ModelQuotaInfo{}, false
		}
		matched = cand
		matchedID = candID
	}
	if matchedID == "" {
		return model.ModelQuotaInfo{}, false
	}
	return matched, true
}
