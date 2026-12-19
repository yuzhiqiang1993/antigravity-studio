package quota

import (
	"sort"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// parseModelQuotas 保留所有对象型模型条目；无 quotaInfo 时不推断额度耗尽。
func parseModelQuotas(body string) []model.ModelQuotaInfo {
	root := quotaResponseObject(jsonwire.ParseObject([]byte(body)))
	modelsObj := root.Object("models")
	if modelsObj == nil {
		return nil
	}
	out := make([]model.ModelQuotaInfo, 0, len(modelsObj))
	agentOrder := parseAgentModelSortOrder(root)
	deprecatedIDs := parseDeprecatedModelIDsSet(root)
	for modelID, value := range modelsObj {
		obj := jsonwire.ViewObject(value)
		if obj == nil {
			continue
		}
		disabled, _ := obj.Bool("disabled")
		quotaObj := obj.Object("quotaInfo")
		fraction, percent := quotaRemaining(quotaObj)
		resetISO, resetEpoch := quotaResetTime(quotaObj)

		modelID = model.NormalizeModelID(modelID)
		rawDisplayName := obj.FirstString("displayName", "label")
		displayName := rawDisplayName
		if displayName == "" {
			displayName = modelID
		}
		tagTitle := obj.FirstString("tagTitle", "tag_title")
		tagDescription := obj.FirstString("tagDescription", "tag_description")
		recommended, hasRecommendation := obj.Bool("recommended")
		var recommendedPtr *bool
		if hasRecommendation {
			recommendedPtr = &recommended
		}
		isInternal := boolField(obj, "isInternal", "is_internal")
		isDeprecated := deprecatedIDs[modelID] ||
			boolField(obj, "isDeprecated", "is_deprecated", "deprecated") ||
			hasReplacementTarget(obj)
		var sortOrderPtr *int
		if order, hasOrder := agentOrder[modelID]; hasOrder {
			sortOrderPtr = &order
		}

		family := classifyFamily(modelID)
		if (family == "other" || family == "") && !isInternal && !isInternalModelIDPrefix(modelID) &&
			(sortOrderPtr != nil || recommended || tagTitle != "" || rawDisplayName != "" || disabled) {
			apiProvider := obj.FirstString("apiProvider", "api_provider")
			modelProvider := obj.FirstString("modelProvider", "model_provider")
			if metaFamily := classifyFamilyFromMetadata(displayName, apiProvider, modelProvider); metaFamily != "" {
				family = metaFamily
			}
		}

		window := model.QuotaWindowFiveHour
		if explicitWin := normalizeWindow(quotaObj.FirstString("refreshWindowLabel", "refresh_window_label", "window", "period", "interval")); explicitWin != "" {
			window = explicitWin
		}
		if quotaObj == nil {
			window = model.QuotaWindowUnknown
		}

		out = append(out, model.ModelQuotaInfo{
			ID:                    modelID,
			RuntimeModelID:        model.NormalizeModelID(obj.FirstString("model")),
			DisplayName:           displayName,
			Family:                strPtr(family),
			Window:                window,
			RemainingFraction:     clamp01(fraction),
			Percentage:            percent,
			ResetTimeIso:          resetISO,
			ResetTimeEpochSeconds: resetEpoch,
			IsExhausted:           quotaObj != nil && fraction <= 0,
			Disabled:              disabled,
			TagTitle:              tagTitle,
			TagDescription:        tagDescription,
			AgentSortOrder:        sortOrderPtr,
			IsInternal:            isInternal,
			IsDeprecated:          isDeprecated,
			IsRecommended:         recommendedPtr,
		})
	}
	return out
}

func boolField(obj jsonwire.Object, keys ...string) bool {
	value, _ := obj.Bool(keys...)
	return value
}

func replacementID(obj jsonwire.Object, key string) string {
	if replacement := obj.FirstString(key); replacement != "" {
		return replacement
	}
	return obj.Object(key).FirstString("replacement_catalog_model_id", "replacementCatalogModelId", "catalog_model_id", "catalogModelId")
}

func hasReplacementTarget(obj jsonwire.Object) bool {
	return obj.FirstString("replacementModelId", "replacement_model_id") != "" || replacementID(obj, "replacement") != ""
}

func parseDeprecatedModelIDsSet(root jsonwire.Object) map[string]bool {
	out := map[string]bool{}
	deprecated := root.Object("deprecatedModelIds")
	for oldID := range deprecated {
		normalized := model.NormalizeModelID(oldID)
		if normalized == "" {
			continue
		}
		replacement := replacementID(deprecated, oldID)
		if boolField(deprecated, oldID) || replacement != "" && model.NormalizeModelID(replacement) != normalized {
			out[normalized] = true
		}
	}
	return out
}

// parseAgentModelSortOrder 同一模型出现多次时，保留首次出现的序号。
func parseAgentModelSortOrder(root jsonwire.Object) map[string]int {
	out := make(map[string]int)
	for _, order := range root.Objects("agentModelSorts") {
		for _, group := range order.Objects("groups") {
			for _, raw := range group.Array("modelIds") {
				id, _ := jsonwire.String(raw)
				normalized := model.NormalizeModelID(id)
				if _, exists := out[normalized]; !exists && normalized != "" {
					out[normalized] = len(out)
				}
			}
		}
	}
	return out
}

// classifyFamilyFromMetadata 在模型 ID 未携带族前缀时，通过展示名称与官方 provider 元数据识别模型族。
func classifyFamilyFromMetadata(displayName, apiProvider, modelProvider string) string {
	lowerName := strings.ToLower(displayName)
	lowerAPI := strings.ToLower(apiProvider)
	lowerProvider := strings.ToLower(modelProvider)

	switch {
	case strings.Contains(lowerName, "claude"), strings.Contains(lowerName, "anthropic"),
		strings.Contains(lowerAPI, "anthropic"), strings.Contains(lowerProvider, "anthropic"):
		return "claude"
	case strings.Contains(lowerAPI, "openai"), strings.Contains(lowerProvider, "openai"):
		return "gpt"
	case strings.Contains(lowerName, "gemini"),
		strings.Contains(lowerAPI, "gemini"),
		strings.Contains(lowerProvider, "google"), strings.Contains(lowerAPI, "google"):
		return "gemini"
	default:
		return ""
	}
}

func isInternalModelIDPrefix(modelID string) bool {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	return strings.HasPrefix(lower, "tab_") || strings.HasPrefix(lower, "chat_") || strings.HasPrefix(lower, "internal_")
}

// classifyFamily 按模型 ID 归类到模型族（Claude / Gemini / 3P / Anthropic / GPT）。
func classifyFamily(raw string) string {
	lower := strings.ToLower(raw)
	switch {
	case strings.Contains(lower, "claude"), strings.Contains(lower, "anthropic"):
		return "claude"
	case strings.Contains(lower, "gemini"):
		return "gemini"
	case strings.Contains(lower, "gpt"), strings.Contains(lower, "openai"):
		return "gpt"
	case strings.Contains(lower, "3p"), strings.Contains(lower, "third"):
		return "3p"
	case strings.TrimSpace(raw) == "":
		return ""
	default:
		return "other"
	}
}

// familyLabel 返回模型族的展示标签。
func familyLabel(family string) string {
	switch family {
	case "claude":
		return "Claude"
	case "gemini":
		return "Gemini"
	case "gpt":
		return "GPT"
	case "3p":
		return "3P"
	case "other":
		return "Other"
	default:
		return family
	}
}

// normalizeWindow 把多种窗口表示归一化为标准窗口常量。
func normalizeWindow(raw string) model.QuotaWindow {
	lower := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case lower == "":
		return ""
	case strings.Contains(lower, "5"), strings.Contains(lower, "five"), strings.Contains(lower, "hour"):
		return model.QuotaWindowFiveHour
	case strings.Contains(lower, "week"), strings.Contains(lower, "7"):
		return model.QuotaWindowWeekly
	case strings.Contains(lower, "day"), strings.Contains(lower, "24"):
		return model.QuotaWindowDaily
	default:
		return ""
	}
}

func quotaWindowRank(w model.QuotaWindow) int {
	switch w {
	case model.QuotaWindowFiveHour:
		return 0
	case model.QuotaWindowWeekly:
		return 1
	case model.QuotaWindowDaily:
		return 2
	default:
		return 3
	}
}

// sortQuotaBuckets 归一化各分组内的窗口顺序：5h 在前，weekly 居中，daily 在后。
func sortQuotaBuckets(groups []model.QuotaGroup) {
	for i := range groups {
		buckets := groups[i].Buckets
		sort.SliceStable(buckets, func(a, b int) bool {
			return quotaWindowRank(buckets[a].Window) < quotaWindowRank(buckets[b].Window)
		})
		groups[i].Buckets = buckets
	}
}

// sortModelQuotaWindows 归一化模型池配额列表的窗口顺序。
func sortModelQuotaWindows(list []model.ModelQuotaInfo) {
	sort.SliceStable(list, func(a, b int) bool {
		if ra, rb := quotaWindowRank(list[a].Window), quotaWindowRank(list[b].Window); ra != rb {
			return ra < rb
		}
		return list[a].ID < list[b].ID
	})
}

// =========================================================================
// 通用取值辅助
// =========================================================================

// fractionOf 从配额对象中提取剩余比例（0.0 ~ 1.0）。
// 汇总保留越界比例，交由严格准入拒绝。整数百分比只用于展示，
// 即使同时收到两个字段也不能反推真实余量。
func quotaRemaining(obj jsonwire.Object) (float64, int) {
	fraction, hasFraction := obj.Float("remainingFraction", "remaining_fraction", "remaining", "fraction")
	if percentage, ok := obj.Float("percentage", "percent", "remainingPercent"); ok {
		if !hasFraction {
			fraction = percentage / 100
		}
		return fraction, clampPercent(int(percentage))
	}
	return fraction, clampPercent(int(clamp01(fraction)*100 + 0.5))
}

func quotaResetTime(obj jsonwire.Object) (*string, *int64) {
	var iso *string
	if text := obj.FirstString("resetTime", "reset_time", "resetsAt", "resetAt"); text != "" {
		iso = &text
	}
	if v, ok := obj.Float("resetTimeEpochSeconds", "resetTimeEpoch", "resetTimestamp"); ok {
		return iso, new(int64(v))
	}
	if iso != nil {
		if ts, err := time.Parse(time.RFC3339, *iso); err == nil {
			return iso, new(ts.Unix())
		}
	}
	return iso, nil
}

func clampRange[T ~int | ~float64](v, lo, hi T) T {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clamp01(v float64) float64 {
	return clampRange(v, 0, 1)
}

func clampPercent(v int) int {
	return clampRange(v, 0, 100)
}

func strPtr(s string) *string {
	return &s
}
