package catalog

import (
	"encoding/json"
	"math"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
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
// 无变动时直接返回原 body。resolve 只在本次调用期间读取 existing，不得保存其索引。
func ApplyCatalogQuotaOverrides(
	body string,
	resolve func(catalogModelID, runtimeModelID string, existing jsonwire.Object) (CatalogQuotaInfoOverride, bool),
) (string, error) {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" || resolve == nil || !strings.Contains(trimmed, `"quotaInfo"`) {
		return body, nil
	}

	doc, err := openCatalog([]byte(trimmed))
	if err != nil {
		return body, err
	}
	if len(doc.models) == 0 {
		return body, nil
	}
	dirty := false
	item, existing := make(jsonwire.Object), make(jsonwire.Object)
	for catalogID, raw := range doc.models {
		span, ok := item.ReadViewAt(raw, "quotaInfo")
		if !ok {
			continue
		}
		if disabled, _ := item.Bool("disabled"); disabled || !existing.ReadView(span.Raw) {
			continue
		}
		runtimeID := item.Text("model")
		if strings.TrimSpace(runtimeID) == "" {
			runtimeID = item.Text("runtimeModelId")
		}
		override, changed := resolve(catalogID, runtimeID, existing)
		if !changed {
			continue
		}
		if override.Omit {
			delete(item, "quotaInfo")
			doc.models[catalogID] = catalogJSON(item)
		} else {
			if !applyQuotaInfoMapOverride(existing, override) {
				continue
			}
			// 保留其余字段的原始片段，不为每个模型重新编码图标与能力信息。
			quota := catalogJSON(existing)
			updated := make(json.RawMessage, 0, len(raw)-len(span.Raw)+len(quota))
			updated = append(updated, raw[:span.Start]...)
			updated = append(updated, quota...)
			doc.models[catalogID] = append(updated, raw[span.End:]...)
		}
		dirty = true
	}
	if !dirty {
		return body, nil
	}
	return doc.renderQuotas(len(trimmed))
}

func applyQuotaInfoMapOverride(quotaObj jsonwire.Object, override CatalogQuotaInfoOverride) bool {
	nextFrac := override.RemainingFraction
	if math.IsNaN(nextFrac) || math.IsInf(nextFrac, 0) || nextFrac < 0 {
		nextFrac = 0
	} else if nextFrac > 1 {
		nextFrac = 1
	}
	nextReset := strings.TrimSpace(override.ResetTimeISO)

	changed := false
	if curFrac, hasFrac := quotaObj.Float("remainingFraction"); !hasFrac || math.Abs(curFrac-nextFrac) > 1e-9 {
		quotaObj["remainingFraction"], _ = json.Marshal(nextFrac)
		changed = true
	}
	if nextReset != "" {
		if curReset, hasReset := quotaObj.String("resetTime"); !hasReset || strings.TrimSpace(curReset) != nextReset {
			quotaObj["resetTime"] = jsonwire.Scalar(nextReset)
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
