package catalog

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

type catalogHealthyBaseline struct {
	visibleCount int
}

func catalogBaselineKey(source Source) string {
	accountID := strings.TrimSpace(source.AccountID)
	if accountID == "" {
		return ""
	}
	return strings.TrimSpace(source.Host) + "|" + accountID
}

func countActiveOfficialModels(models []model.OfficialCatalogModel) int {
	activeCount := 0
	for _, m := range models {
		if m.IsDeprecated {
			continue
		}
		activeCount++
	}
	return activeCount
}

// validateCatalogCompleteness 拦截空目录或相对同源健康基线断崖萎缩的残缺响应，避免覆盖完整缓存。
func validateCatalogCompleteness(incoming []model.OfficialCatalogModel, baseline catalogHealthyBaseline, hasBaseline bool) error {
	activeCount := countActiveOfficialModels(incoming)
	if activeCount == 0 {
		return &network.UpstreamNodeError{
			Kind:          model.UpstreamHealthCatalogIncomplete,
			ExpectedCount: baseline.visibleCount,
			ObservedCount: activeCount,
			Detail:        "官方接口未返回可用的官方模型，当前代理节点可能受限或异常",
		}
	}
	if hasBaseline && baseline.visibleCount >= 4 &&
		activeCount*2 < baseline.visibleCount &&
		baseline.visibleCount-activeCount >= 3 {
		return &network.UpstreamNodeError{
			Kind:          model.UpstreamHealthCatalogIncomplete,
			ExpectedCount: baseline.visibleCount,
			ObservedCount: activeCount,
			Detail: fmt.Sprintf(
				"本次仅获取到 %d 个官方模型（上次健康快照为 %d 个），疑似当前代理节点地区受限或响应不完整",
				activeCount, baseline.visibleCount,
			),
		}
	}
	return nil
}

// extractLoadCodeAssistIneligibleLocation 检测 loadCodeAssist 在 200 响应中返回的地区不可用层级。
func extractLoadCodeAssistIneligibleLocation(body string) (string, bool) {
	var root map[string]any
	if err := json.Unmarshal([]byte(body), &root); err != nil || root == nil {
		return "", false
	}
	if nested, ok := root["response"].(map[string]any); ok && nested != nil {
		root = nested
	}
	// 已具备有效付费或当前层级时，不把其他不可用档位误判为地区阻断。
	for _, key := range []string{"paidTier", "currentTier"} {
		if tierObj, ok := root[key].(map[string]any); ok && len(tierObj) > 0 {
			for _, field := range []string{"id", "tierId"} {
				if id, ok := tierObj[field].(string); ok && strings.TrimSpace(id) != "" {
					return "", false
				}
			}
		}
	}
	tiers, ok := root["ineligibleTiers"].([]any)
	if !ok || len(tiers) == 0 {
		return "", false
	}
	for _, raw := range tiers {
		tierObj, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		code, _ := tierObj["reasonCode"].(string)
		msg, _ := tierObj["reasonMessage"].(string)
		if network.IsLocationUnsupportedText(code) || network.IsLocationUnsupportedText(msg) {
			reason := strings.TrimSpace(msg)
			if reason == "" {
				reason = strings.TrimSpace(code)
			}
			return reason, true
		}
	}
	return "", false
}
