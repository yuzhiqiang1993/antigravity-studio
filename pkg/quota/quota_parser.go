package quota

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type parsedQuotaBucket struct {
	groupID     string
	family      string
	displayName string
	bucket      model.ModelQuotaInfo
}

// parseQuotaSummaryGroups 解析 retrieveUserQuotaSummary 响应为配额分组。
//
// 1:1 对齐 Kotlin `parseQuotaSummaryGroups(responseText)`：
//   - 汇总中的 Claude / Anthropic / GPT / 3P 共享 claude 模型族，不改变模型目录分类；
//   - 每个分组内按 5h / weekly 窗口归一化。
func parseQuotaSummaryGroups(body string) []model.QuotaGroup {
	var root map[string]any
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		return nil
	}

	// 兼容 `{response:{...}}` 包装
	if nested, ok := root["response"].(map[string]any); ok {
		root = nested
	}

	container := root
	if nested, ok := container["quotaSummary"].(map[string]any); ok {
		container = nested
	}
	if nested, ok := container["groups"].(map[string]any); ok {
		container = nested
	}

	items := make([]parsedQuotaBucket, 0, 8)
	items = append(items, parseNestedSummaryGroupBuckets(container)...)
	items = append(items, parseKeyedFamilySummaryBuckets(container)...)
	items = append(items, parseFlatSummaryBuckets(container)...)

	byID := map[string]*model.QuotaGroup{}
	order := []string{}
	bucketIDs := make(map[string]bool)

	for _, item := range items {
		group, exists := byID[item.groupID]
		if !exists {
			label := familyLabel(item.family)
			displayName := item.displayName
			if item.groupID == model.QuotaGroupGeminiArgon {
				label = "Gemini Argon"
				if displayName == familyLabel(item.family) {
					displayName = label
				}
			}
			group = &model.QuotaGroup{
				ID:          item.groupID,
				Family:      item.family,
				Label:       label,
				DisplayName: displayName,
				Buckets:     []model.ModelQuotaInfo{},
			}
			byID[item.groupID] = group
			order = append(order, item.groupID)
		}
		bucket := item.bucket
		if bucket.ID == "" {
			bucket.ID = fmt.Sprintf("%s-%s-%d", item.groupID, bucket.Window, len(group.Buckets))
		}
		baseID := bucket.ID
		for suffix := 2; bucketIDs[item.groupID+":"+bucket.ID]; suffix++ {
			bucket.ID = fmt.Sprintf("%s#%d", baseID, suffix)
		}
		bucketIDs[item.groupID+":"+bucket.ID] = true
		group.Buckets = append(group.Buckets, bucket)
	}

	groups := make([]model.QuotaGroup, 0, len(order))
	for _, groupID := range order {
		groups = append(groups, *byID[groupID])
	}
	return groups
}

func buildSummaryBucketInfo(displayName, family string, obj map[string]any, fallbackWindow model.QuotaWindow) model.ModelQuotaInfo {
	window := quotaSummaryWindow(obj)
	if window == model.QuotaWindowUnknown {
		window = fallbackWindow
	}
	fraction := rawFractionOf(obj)
	return model.ModelQuotaInfo{
		ID:                    firstString(obj, "id", "bucketId", "bucket_id"),
		DisplayName:           displayName,
		Family:                strPtr(family),
		Window:                window,
		RemainingFraction:     fraction,
		Percentage:            percentOf(obj),
		ResetTimeIso:          resetTimeIsoOf(obj),
		ResetTimeEpochSeconds: resetEpochOf(obj),
		IsExhausted:           fraction <= 0,
	}
}

// parseNestedSummaryGroupBuckets 解析官方形态：groups[] 的族信息可能只出现在展示元数据或 bucket ID 中。
func parseNestedSummaryGroupBuckets(container map[string]any) []parsedQuotaBucket {
	groups, ok := container["groups"].([]any)
	if !ok {
		return nil
	}
	var out []parsedQuotaBucket
	for _, entry := range groups {
		obj, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		buckets, ok := obj["buckets"].([]any)
		if !ok {
			continue
		}
		groupMetadata := firstString(obj, "displayName", "label", "title") + " " + firstString(obj, "description") + " " + firstString(obj, "id", "name")
		metadata := groupMetadata
		for _, entry := range buckets {
			if bucket, ok := entry.(map[string]any); ok {
				metadata += " " + firstString(bucket, "bucketId", "bucket_id", "id")
			}
		}
		family := quotaSummaryFamily(metadata)
		if family == "other" || family == "" {
			continue
		}
		displayName := firstString(obj, "displayName", "label", "title")
		if displayName == "" {
			displayName = familyLabel(family)
		}
		for _, entry := range buckets {
			if bucket, ok := entry.(map[string]any); ok {
				// A sibling Argon bucket must not reclassify ordinary Gemini quota.
				bucketMetadata := groupMetadata + " " + firstString(bucket, "bucketId", "bucket_id", "id")
				out = append(out, parsedQuotaBucket{
					groupID:     quotaSummaryGroupID(family, bucketMetadata),
					family:      family,
					displayName: displayName,
					bucket:      buildSummaryBucketInfo(displayName, family, bucket, model.QuotaWindowUnknown),
				})
			}
		}
	}
	return out
}

// parseKeyedFamilySummaryBuckets 解析形态 A：`{ "claude": { "fiveHour": {...}, "weekly": {...} }, "gemini": {...} }`
func parseKeyedFamilySummaryBuckets(container map[string]any) []parsedQuotaBucket {
	var out []parsedQuotaBucket
	for key, value := range container {
		obj, ok := value.(map[string]any)
		if !ok {
			continue
		}
		family := quotaSummaryFamily(key)
		if family == "" {
			continue
		}
		groupID := quotaSummaryGroupID(family, key)
		label := familyLabel(family)
		for windowKey, windowValue := range obj {
			windowObj, ok := windowValue.(map[string]any)
			if !ok {
				continue
			}
			window := normalizeWindow(windowKey)
			if window == "" {
				continue
			}
			fraction := rawFractionOf(windowObj)
			out = append(out, parsedQuotaBucket{
				groupID:     groupID,
				family:      family,
				displayName: label,
				bucket: model.ModelQuotaInfo{
					ID:                    groupID + "-" + window,
					DisplayName:           label,
					Family:                strPtr(family),
					Window:                window,
					RemainingFraction:     fraction,
					Percentage:            percentOf(windowObj),
					ResetTimeIso:          resetTimeIsoOf(windowObj),
					ResetTimeEpochSeconds: resetEpochOf(windowObj),
					IsExhausted:           fraction <= 0,
				},
			})
		}
	}
	return out
}

// parseFlatSummaryBuckets 解析形态 B：`{ "buckets": [ {family, window, remainingFraction, ...}, ... ] }`
func parseFlatSummaryBuckets(container map[string]any) []parsedQuotaBucket {
	buckets, ok := container["buckets"].([]any)
	if !ok {
		return nil
	}
	var out []parsedQuotaBucket
	for _, entry := range buckets {
		obj, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		rawFamily := firstString(obj, "family", "modelFamily", "group", "id", "name", "bucketId", "bucket_id")
		family := quotaSummaryFamily(rawFamily)
		if family == "" {
			family = "other"
		}

		displayName := firstString(obj, "displayName", "label", "title")
		if displayName == "" {
			displayName = familyLabel(family)
		}
		// 保留旧 flat buckets 格式未声明窗口时的 5h 默认值。
		metadata := rawFamily + " " + displayName + " " + firstString(obj, "bucketId", "bucket_id", "id", "name")
		out = append(out, parsedQuotaBucket{
			groupID:     quotaSummaryGroupID(family, metadata),
			family:      family,
			displayName: displayName,
			bucket:      buildSummaryBucketInfo(displayName, family, obj, model.QuotaWindowFiveHour),
		})
	}
	return out
}

func quotaSummaryGroupID(family, metadata string) string {
	if family == "gemini" && strings.Contains(strings.ToLower(metadata), "argon") {
		return model.QuotaGroupGeminiArgon
	}
	return family
}

func quotaSummaryFamily(raw string) string {
	// 与 CMP 一致，Gemini 元数据优先；第三方共享配额只在汇总边界归入 Claude。
	if strings.Contains(strings.ToLower(raw), "gemini") {
		return "gemini"
	}
	family := classifyFamily(raw)
	if family == "gpt" || family == "3p" {
		return "claude"
	}
	return family
}

func quotaSummaryWindow(obj map[string]any) model.QuotaWindow {
	if window := normalizeWindow(firstString(obj, "window", "period", "interval")); window != "" {
		return window
	}
	// 不对 ID 使用数字子串推断，避免模型版本号被误认成配额窗口。
	id := strings.ToLower(firstString(obj, "bucketId", "bucket_id", "id"))
	switch {
	case strings.Contains(id, "weekly"):
		return model.QuotaWindowWeekly
	case strings.Contains(id, "5h"), strings.Contains(id, "fivehour"), strings.Contains(id, "five_hour"):
		return model.QuotaWindowFiveHour
	case strings.Contains(id, "daily"):
		return model.QuotaWindowDaily
	default:
		return model.QuotaWindowUnknown
	}
}

// parseModelQuotas 保留所有对象型模型条目；无 quotaInfo 时不推断额度耗尽。
// 未传 summary 时可按 Argon ID 识别周额度；传入 summary 时仅独立 Argon 组
// 证明独立周池，避免 Ultra 沿用普通 Gemini 池时臆断窗口。
func parseModelQuotas(body string, summaries ...[]model.QuotaGroup) []model.ModelQuotaInfo {
	var root map[string]any
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		return nil
	}
	if nested, ok := root["response"].(map[string]any); ok {
		root = nested
	}

	modelsObj, ok := root["models"].(map[string]any)
	if !ok {
		return nil
	}

	argonWeekly := len(summaries) == 0
	if len(summaries) > 0 {
		for _, group := range summaries[0] {
			if group.ID == model.QuotaGroupGeminiArgon {
				argonWeekly = true
				break
			}
		}
	}
	out := make([]model.ModelQuotaInfo, 0, len(modelsObj))
	agentOrder := parseAgentModelSortOrder(root)
	deprecatedIDs := parseDeprecatedModelIDsSet(root)
	for modelID, value := range modelsObj {
		obj, ok := value.(map[string]any)
		if !ok {
			continue
		}
		disabled, _ := obj["disabled"].(bool)
		quotaObj, hasQuota := obj["quotaInfo"].(map[string]any)

		modelID = model.NormalizeModelID(modelID)
		rawDisplayName := firstString(obj, "displayName", "label")
		displayName := rawDisplayName
		if displayName == "" {
			displayName = modelID
		}
		tagTitle := firstString(obj, "tagTitle", "tag_title")
		tagDescription := firstString(obj, "tagDescription", "tag_description")
		recommended := false
		var recommendedPtr *bool
		if recVal, hasRec := obj["recommended"].(bool); hasRec {
			recommended = recVal
			v := recVal
			recommendedPtr = &v
		}
		isInternal := boolField(obj, "isInternal", "is_internal")
		isDeprecated := deprecatedIDs[modelID] ||
			boolField(obj, "isDeprecated", "is_deprecated", "deprecated") ||
			hasReplacementTarget(obj)
		var sortOrderPtr *int
		if order, hasOrder := agentOrder[modelID]; hasOrder {
			v := order
			sortOrderPtr = &v
		}

		family := classifyFamily(modelID)
		if (family == "other" || family == "") && !isInternal && !isInternalModelIDPrefix(modelID) &&
			(sortOrderPtr != nil || recommended || tagTitle != "" || rawDisplayName != "" || disabled) {
			apiProvider := firstString(obj, "apiProvider", "api_provider")
			modelProvider := firstString(obj, "modelProvider", "model_provider")
			if metaFamily := classifyFamilyFromMetadata(displayName, apiProvider, modelProvider); metaFamily != "" {
				family = metaFamily
			}
		}

		window := model.QuotaWindowFiveHour
		if family == "gemini" && strings.Contains(strings.ToLower(modelID+" "+displayName), "argon") && argonWeekly {
			window = model.QuotaWindowWeekly
		}
		if !hasQuota {
			window = model.QuotaWindowUnknown
		}

		out = append(out, model.ModelQuotaInfo{
			ID:                    modelID,
			RuntimeModelID:        model.NormalizeModelID(firstString(obj, "model")),
			DisplayName:           displayName,
			Family:                strPtr(family),
			Window:                window,
			RemainingFraction:     fractionOf(quotaObj),
			Percentage:            percentOf(quotaObj),
			ResetTimeIso:          resetTimeIsoOf(quotaObj),
			ResetTimeEpochSeconds: resetEpochOf(quotaObj),
			IsExhausted:           hasQuota && fractionOf(quotaObj) <= 0,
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

func boolField(obj map[string]any, keys ...string) bool {
	for _, key := range keys {
		if v, ok := obj[key].(bool); ok {
			return v
		}
	}
	return false
}

func hasReplacementTarget(obj map[string]any) bool {
	if firstString(obj, "replacementModelId", "replacement_model_id") != "" {
		return true
	}
	switch v := obj["replacement"].(type) {
	case string:
		return strings.TrimSpace(v) != ""
	case map[string]any:
		return firstString(v, "replacement_catalog_model_id", "replacementCatalogModelId", "catalog_model_id", "catalogModelId") != ""
	default:
		return false
	}
}

func parseDeprecatedModelIDsSet(root map[string]any) map[string]bool {
	out := map[string]bool{}
	deprecated, ok := root["deprecatedModelIds"].(map[string]any)
	if !ok {
		return out
	}
	for oldID, value := range deprecated {
		normOld := model.NormalizeModelID(oldID)
		if normOld == "" {
			continue
		}
		switch v := value.(type) {
		case string:
			if strings.TrimSpace(v) != "" && model.NormalizeModelID(v) != normOld {
				out[normOld] = true
			}
		case map[string]any:
			repl := firstString(v, "replacement_catalog_model_id", "replacementCatalogModelId", "catalog_model_id", "catalogModelId")
			if repl != "" && model.NormalizeModelID(repl) != normOld {
				out[normOld] = true
			}
		case bool:
			if v {
				out[normOld] = true
			}
		}
	}
	return out
}

// parseAgentModelSortOrder 解析官方 agentModelSorts[].groups[].modelIds[] 的顺序索引。
func parseAgentModelSortOrder(root map[string]any) map[string]int {
	sorts, ok := root["agentModelSorts"].([]any)
	if !ok {
		return nil
	}
	out := make(map[string]int)
	idx := 0
	for _, sortEntry := range sorts {
		sortObj, ok := sortEntry.(map[string]any)
		if !ok {
			continue
		}
		groups, ok := sortObj["groups"].([]any)
		if !ok {
			continue
		}
		for _, groupEntry := range groups {
			groupObj, ok := groupEntry.(map[string]any)
			if !ok {
				continue
			}
			rawIDs, ok := groupObj["modelIds"].([]any)
			if !ok {
				continue
			}
			for _, rawID := range rawIDs {
				idStr, ok := rawID.(string)
				if !ok {
					continue
				}
				norm := model.NormalizeModelID(idStr)
				if norm == "" {
					continue
				}
				if _, exists := out[norm]; !exists {
					out[norm] = idx
					idx++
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
	case strings.Contains(lowerName, "gemini"), strings.Contains(lowerName, "argon"),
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

// classifyFamily 按模型 ID 归类到模型族。
//
// 1:1 对齐 Kotlin 的模型族鲁棒分类（Claude / Gemini / 3P / Anthropic / GPT）。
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

// sortQuotaBuckets 归一化各分组内的窗口顺序：5h 在前，weekly 居中，daily 在后。
func sortQuotaBuckets(groups []model.QuotaGroup) {
	rank := func(w model.QuotaWindow) int {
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
	for i := range groups {
		buckets := groups[i].Buckets
		sort.SliceStable(buckets, func(a, b int) bool {
			return rank(buckets[a].Window) < rank(buckets[b].Window)
		})
		groups[i].Buckets = buckets
	}
}

// sortModelQuotaWindows 归一化模型池配额列表的窗口顺序。
func sortModelQuotaWindows(list []model.ModelQuotaInfo) {
	rank := func(w model.QuotaWindow) int {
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
	sort.SliceStable(list, func(a, b int) bool {
		if rank(list[a].Window) != rank(list[b].Window) {
			return rank(list[a].Window) < rank(list[b].Window)
		}
		return list[a].ID < list[b].ID
	})
}

// =========================================================================
// 通用取值辅助
// =========================================================================

func firstString(obj map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := obj[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// fractionOf 从配额对象中提取剩余比例（0.0 ~ 1.0）。
func fractionOf(obj map[string]any) float64 {
	return clamp01(rawFractionOf(obj))
}

// 汇总保留越界比例，交由严格准入拒绝；缺失值按零处理，不能补成健康额度。
func rawFractionOf(obj map[string]any) float64 {
	for _, key := range []string{"remainingFraction", "remaining_fraction", "remaining", "fraction"} {
		if v, ok := obj[key].(float64); ok {
			return v
		}
	}
	for _, key := range []string{"percentage", "percent", "remainingPercent"} {
		if v, ok := obj[key].(float64); ok {
			return v / 100.0
		}
	}
	return 0
}

// percentOf 从配额对象中提取剩余百分比（0 ~ 100）。
func percentOf(obj map[string]any) int {
	for _, key := range []string{"percentage", "percent", "remainingPercent"} {
		if v, ok := obj[key].(float64); ok {
			return clampPercent(int(v))
		}
	}
	return clampPercent(int(fractionOf(obj)*100 + 0.5))
}

// resetTimeIsoOf 提取重置时间的 ISO 字符串。
func resetTimeIsoOf(obj map[string]any) *string {
	for _, key := range []string{"resetTime", "reset_time", "resetsAt", "resetAt"} {
		if v, ok := obj[key].(string); ok && strings.TrimSpace(v) != "" {
			s := strings.TrimSpace(v)
			return &s
		}
	}
	return nil
}

// resetEpochOf 提取重置时间的 Unix 秒。
func resetEpochOf(obj map[string]any) *int64 {
	for _, key := range []string{"resetTimeEpochSeconds", "resetTimeEpoch", "resetTimestamp"} {
		switch v := obj[key].(type) {
		case float64:
			i := int64(v)
			return &i
		case int64:
			return &v
		}
	}
	// 从 ISO 字符串解析
	if iso := resetTimeIsoOf(obj); iso != nil {
		if ts, err := time.Parse(time.RFC3339, *iso); err == nil {
			i := ts.Unix()
			return &i
		}
	}
	return nil
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampPercent(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func strPtr(s string) *string {
	return &s
}
