package catalog

import (
	"encoding/json"
	"math"
	"strings"
)

// CatalogQuotaInfoOverride 描述投影到宿主官方目录模型条目的实时配额信息。
type CatalogQuotaInfoOverride struct {
	RemainingFraction float64
	ResetTimeISO      string
	Omit              bool // 缺少有效配额证据时省略 quotaInfo，避免空对象被解释为零额度。
}

var quotaAliasKeysToClean = []string{
	"remaining_fraction",
	"reset_time",
	"resetTimeEpochSeconds",
	"resetTimeEpoch",
	"resetTimestamp",
}

// ApplyCatalogQuotaOverrides 仅对报文中原本包含 quotaInfo 的非禁用模型执行配额投影覆写。
// 当所有模型均无需变更时直接返回原 body，不执行不必要的重序列化。
func ApplyCatalogQuotaOverrides(
	body string,
	resolve func(catalogModelID, runtimeModelID string, existing map[string]any) (CatalogQuotaInfoOverride, bool),
) (string, error) {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" || resolve == nil || !strings.Contains(trimmed, `"quotaInfo"`) {
		return body, nil
	}

	var root map[string]any
	if err := json.Unmarshal([]byte(trimmed), &root); err != nil {
		return body, err
	}
	response := responseRoot(root)
	models, ok := response["models"].(map[string]any)
	if !ok || len(models) == 0 {
		return body, nil
	}

	dirty := false
	for catalogID, rawVal := range models {
		item, ok := rawVal.(map[string]any)
		if !ok {
			continue
		}
		if disabled, _ := item["disabled"].(bool); disabled {
			continue
		}
		existing, ok := item["quotaInfo"].(map[string]any)
		if !ok {
			continue
		}
		runtimeID, _ := item["model"].(string)
		if strings.TrimSpace(runtimeID) == "" {
			runtimeID, _ = item["runtimeModelId"].(string)
		}
		override, changed := resolve(catalogID, runtimeID, existing)
		if !changed {
			continue
		}
		if override.Omit {
			delete(item, "quotaInfo")
			dirty = true
		} else if applyQuotaInfoMapOverride(existing, override) {
			dirty = true
		}
	}
	if !dirty {
		return body, nil
	}
	return marshalIndent(root)
}

func applyQuotaInfoMapOverride(quotaObj map[string]any, override CatalogQuotaInfoOverride) bool {
	nextFrac := override.RemainingFraction
	if math.IsNaN(nextFrac) || math.IsInf(nextFrac, 0) || nextFrac < 0 {
		nextFrac = 0
	} else if nextFrac > 1 {
		nextFrac = 1
	}
	nextReset := strings.TrimSpace(override.ResetTimeISO)

	changed := false
	if curFrac, hasFrac := quotaObj["remainingFraction"].(float64); !hasFrac || math.Abs(curFrac-nextFrac) > 1e-9 {
		quotaObj["remainingFraction"] = nextFrac
		changed = true
	}
	if nextReset != "" {
		if curReset, hasReset := quotaObj["resetTime"].(string); !hasReset || strings.TrimSpace(curReset) != nextReset {
			quotaObj["resetTime"] = nextReset
			changed = true
		}
	} else if _, hasReset := quotaObj["resetTime"]; hasReset {
		delete(quotaObj, "resetTime")
		changed = true
	}
	for _, aliasKey := range quotaAliasKeysToClean {
		if _, exists := quotaObj[aliasKey]; exists {
			delete(quotaObj, aliasKey)
			changed = true
		}
	}
	return changed
}
