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

// parseQuotaSummaryGroups 解析 retrieveUserQuotaSummary 响应为配额分组。
//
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
		groupTitle := firstString(obj, "displayName", "label", "title")
		groupIdentity := groupTitle + " " + firstString(obj, "id", "name")
		groupMetadata := groupIdentity + " " + firstString(obj, "description")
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
		displayName := groupTitle
		if displayName == "" {
			displayName = familyLabel(family)
		}
		for _, entry := range buckets {
			if bucket, ok := entry.(map[string]any); ok {
				// description 中的模型列举和同组其它 Argon 桶都不得将普通共享 Gemini 桶改判为独立 Argon 池。
				bucketID := firstString(bucket, "bucketId", "bucket_id", "id")
				bucketMetadata := groupIdentity + " " + bucketID
				if groupTitle != "" && !strings.Contains(strings.ToLower(groupTitle), "argon") &&
					bucketID != "" && !strings.Contains(strings.ToLower(bucketID), "argon") {
					bucketMetadata = groupTitle + " " + bucketID
				}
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
	if window := normalizeWindow(firstString(obj, "refreshWindowLabel", "refresh_window_label", "window", "period", "interval")); window != "" {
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

// reconcileSummaryGroupsWithModels 防御上游汇总端点偶发返回无 resetTime 的 100% 默认满额（Fresh Default Drift）：
// 当汇总桶缺失重置时间且比例为 1，而同分组同窗口的具体模型桶已产生真实消耗并带有重置时间时，采用真实最低余量桶修正。
func reconcileSummaryGroupsWithModels(groups []model.QuotaGroup, models []model.ModelQuotaInfo) {
	if len(groups) == 0 || len(models) == 0 {
		return
	}
	nowSec := time.Now().Unix()
	hasIndependentArgon := false
	for i := range groups {
		if groups[i].IsIndependentArgonGroup(nil) {
			hasIndependentArgon = true
			break
		}
	}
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
				if effectiveModelReconcileWindow(*m, *group, nowSec) != bucket.Window {
					continue
				}
				rawFamily := ""
				if m.Family != nil {
					rawFamily = *m.Family
				}
				meta := rawFamily + " " + m.ID + " " + m.DisplayName
				targetGroupID := quotaSummaryGroupID(quotaSummaryFamily(meta), meta)
				if targetGroupID == model.QuotaGroupGeminiArgon && !hasIndependentArgon {
					targetGroupID = "gemini"
				}
				if targetGroupID != groupID {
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

func effectiveModelReconcileWindow(m model.ModelQuotaInfo, group model.QuotaGroup, nowSec int64) model.QuotaWindow {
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
		if group.IsIndependentArgonGroup(nil) && !groupHasWindow(group, model.QuotaWindowFiveHour) && m.Window == model.QuotaWindowWeekly {
			return model.QuotaWindowWeekly
		}
		return model.QuotaWindowFiveHour
	}
	return m.Window
}

func groupHasWindow(group model.QuotaGroup, window model.QuotaWindow) bool {
	for _, b := range group.Buckets {
		if b.Window == window {
			return true
		}
	}
	return false
}

func hasQuotaResetTime(info model.ModelQuotaInfo) bool {
	if info.ResetTimeEpochSeconds != nil && *info.ResetTimeEpochSeconds > 0 {
		return true
	}
	return info.ResetTimeIso != nil && strings.TrimSpace(*info.ResetTimeIso) != ""
}
