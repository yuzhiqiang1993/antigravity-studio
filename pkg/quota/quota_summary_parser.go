package quota

import (
	"encoding/json"
	"fmt"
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

type quotaSummaryPayload struct {
	Groups              []model.QuotaGroup
	BankedResets        []model.BankedQuotaReset
	ModelAvailabilities map[string]model.ModelAvailabilityState
}

func parseQuotaSummaryResponse(body string) quotaSummaryPayload {
	var root map[string]any
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		return quotaSummaryPayload{}
	}
	return parseQuotaSummaryObject(root)
}

func parseQuotaSummaryObject(root map[string]any) quotaSummaryPayload {
	root = quotaResponseObject(root)
	groups := parseQuotaSummaryGroups(root)
	if summary := nestedQuotaSummary(root); summary != nil {
		root = summary
	}
	return quotaSummaryPayload{
		Groups:              groups,
		BankedResets:        parseBankedQuotaResets(root),
		ModelAvailabilities: parseModelAvailabilities(root),
	}
}

func quotaResponseObject(root map[string]any) map[string]any {
	if nested, ok := root["response"].(map[string]any); ok {
		return nested
	}
	return root
}

func nestedQuotaSummary(root map[string]any) map[string]any {
	for _, key := range []string{"quotaSummary", "quota_summary"} {
		if nested, ok := root[key].(map[string]any); ok && nested != nil {
			return nested
		}
	}
	return nil
}

// parseQuotaSummaryGroups 归一化 5h / weekly 窗口，合并 Claude / Anthropic / GPT / 3P 模型族。
func parseQuotaSummaryGroups(container map[string]any) []model.QuotaGroup {
	// 保留分组与附属字段不同的旧包装规则：分组只下钻 quotaSummary。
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
			group = &model.QuotaGroup{
				ID:          item.groupID,
				Family:      item.family,
				Label:       label,
				DisplayName: item.displayName,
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
		ID:                    model.FirstTrimmedMapString(obj, "id", "bucketId", "bucket_id"),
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
		groupTitle := model.FirstTrimmedMapString(obj, "displayName", "label", "title")
		groupIdentity := groupTitle + " " + model.FirstTrimmedMapString(obj, "id", "name")
		groupMetadata := groupIdentity + " " + model.FirstTrimmedMapString(obj, "description")
		metadata := groupMetadata
		for _, entry := range buckets {
			if bucket, ok := entry.(map[string]any); ok {
				metadata += " " + model.FirstTrimmedMapString(bucket, "bucketId", "bucket_id", "id")
			}
		}
		family := quotaSummaryFamily(metadata)
		if family == "other" || family == "" {
			continue
		}
		displayName := groupTitle
		if displayName == "" {
			displayName = familyLabel(family)
		}
		for _, entry := range buckets {
			if bucket, ok := entry.(map[string]any); ok {
				out = append(out, parsedQuotaBucket{
					groupID:     family,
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
		groupID := family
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
		rawFamily := model.FirstTrimmedMapString(obj, "family", "modelFamily", "group", "id", "name", "bucketId", "bucket_id")
		family := quotaSummaryFamily(rawFamily)
		if family == "" {
			family = "other"
		}

		displayName := model.FirstTrimmedMapString(obj, "displayName", "label", "title")
		if displayName == "" {
			displayName = familyLabel(family)
		}
		// 保留旧 flat buckets 格式未声明窗口时的 5h 默认值。
		out = append(out, parsedQuotaBucket{
			groupID:     family,
			family:      family,
			displayName: displayName,
			bucket:      buildSummaryBucketInfo(displayName, family, obj, model.QuotaWindowFiveHour),
		})
	}
	return out
}

func quotaSummaryFamily(raw string) string {
	// Gemini 元数据优先；第三方共享配额只在汇总边界归入 Claude。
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
	if window := normalizeWindow(model.FirstTrimmedMapString(obj, "refreshWindowLabel", "refresh_window_label", "window", "period", "interval")); window != "" {
		return window
	}
	// 不对 ID 使用数字子串推断，避免模型版本号被误认成配额窗口。
	id := strings.ToLower(model.FirstTrimmedMapString(obj, "bucketId", "bucket_id", "id"))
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

// reconcileSummaryGroupsWithModels 防御上游汇总端点偶发返回无 resetTime 的 100% 默认满额（Fresh Default Drift）：
// 当汇总桶缺失重置时间且比例为 1，而同分组同窗口的具体模型桶已产生真实消耗并带有重置时间时，采用真实最低余量桶修正。
func reconcileSummaryGroupsWithModels(groups []model.QuotaGroup, models []model.ModelQuotaInfo) {
	if len(groups) == 0 || len(models) == 0 {
		return
	}
	nowSec := time.Now().Unix()
	for gi := range groups {
		group := &groups[gi]
		groupID := group.ID
		for bi := range group.Buckets {
			bucket := &group.Buckets[bi]
			if bucket.RemainingFraction < 1 || hasQuotaResetTime(*bucket) {
				continue
			}
			var matched *model.ModelQuotaInfo
			for mi := range models {
				m := &models[mi]
				if m.IsInternal || m.Disabled || m.RemainingFraction >= 1 || m.RemainingFraction < 0 || !hasQuotaResetTime(*m) {
					continue
				}
				if effectiveModelReconcileWindow(*m, nowSec) != bucket.Window {
					continue
				}
				rawFamily := ""
				if m.Family != nil {
					rawFamily = *m.Family
				}
				meta := rawFamily + " " + m.ID + " " + m.DisplayName
				if quotaSummaryFamily(meta) != groupID {
					continue
				}
				if matched == nil || m.RemainingFraction < matched.RemainingFraction {
					matched = m
				}
			}
			if matched != nil {
				bucket.RemainingFraction = matched.RemainingFraction
				bucket.Percentage = matched.Percentage
				bucket.ResetTimeIso = matched.ResetTimeIso
				bucket.ResetTimeEpochSeconds = matched.ResetTimeEpochSeconds
				bucket.IsExhausted = matched.IsExhausted
			}
		}
	}
}

func effectiveModelReconcileWindow(m model.ModelQuotaInfo, nowSec int64) model.QuotaWindow {
	epoch := m.ResetTimeEpochSeconds
	if epoch == nil && m.ResetTimeIso != nil && strings.TrimSpace(*m.ResetTimeIso) != "" {
		if ts, err := time.Parse(time.RFC3339, strings.TrimSpace(*m.ResetTimeIso)); err == nil {
			sec := ts.Unix()
			epoch = &sec
		}
	}
	if epoch != nil && *epoch > 0 {
		if *epoch-nowSec > 6*3600 {
			return model.QuotaWindowWeekly
		}
		return model.QuotaWindowFiveHour
	}
	return m.Window
}

func hasQuotaResetTime(info model.ModelQuotaInfo) bool {
	if info.ResetTimeEpochSeconds != nil && *info.ResetTimeEpochSeconds > 0 {
		return true
	}
	return info.ResetTimeIso != nil && strings.TrimSpace(*info.ResetTimeIso) != ""
}
