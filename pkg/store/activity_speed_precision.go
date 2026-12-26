package store

import (
	"encoding/json"
	"math"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// IsActivityGenerationTpsValid 判断单条记录是否具备有效的 Version 5 流式输出速率样本。
func IsActivityGenerationTpsValid(version int, reason string, tps float64) bool {
	return version == model.SpeedMetricsVersionGeneration && strings.TrimSpace(reason) == "" && tps > 0 && !math.IsNaN(tps) && !math.IsInf(tps, 0)
}

// ParseActivitySpeedMeta 从 extra_metadata_json 提取速率精度标记与真实用量完整性标记。
func ParseActivitySpeedMeta(extraJSON string) (precision string, usageComplete *bool) {
	trimmed := strings.TrimSpace(extraJSON)
	if trimmed == "" {
		return "", nil
	}
	var meta struct {
		SpeedPrecision string `json:"speed_precision"`
		UsageComplete  *bool  `json:"usage_complete"`
	}
	if json.Unmarshal([]byte(trimmed), &meta) != nil {
		return "", nil
	}
	return strings.TrimSpace(meta.SpeedPrecision), meta.UsageComplete
}

// IsActivitySpeedEstimatedFromFields 判断有效 V5 速率样本是否属于成块交付估算（需展示 ≈ 前缀）。
// 新日志优先消费显式写入的 speed_precision；历史存量日志按确定性特征无损推导。
func IsActivitySpeedEstimatedFromFields(
	speedPrecision string,
	usageComplete *bool,
	reasoningTokens int,
	firstChunkTokens int,
	isOfficial bool,
	toolCallName string,
) bool {
	switch speedPrecision {
	case model.SpeedPrecisionExact:
		return false
	case model.SpeedPrecisionEstimated:
		return true
	}
	if usageComplete == nil || !*usageComplete {
		return true
	}
	if reasoningTokens > 0 {
		return true
	}
	if firstChunkTokens < 1 || firstChunkTokens > model.MaxExactFirstChunkTokens {
		return true
	}
	if isOfficial && strings.TrimSpace(toolCallName) != "" {
		return true
	}
	return false
}

// IsActivitySpeedEstimated 基于日志持久化字段判断有效 V5 速率样本是否为估算值。
func IsActivitySpeedEstimated(
	extraJSON string,
	reasoningTokens int,
	firstChunkTokens int,
	isOfficial bool,
	toolCallName string,
) bool {
	precision, usageComplete := ParseActivitySpeedMeta(extraJSON)
	return IsActivitySpeedEstimatedFromFields(precision, usageComplete, reasoningTokens, firstChunkTokens, isOfficial, toolCallName)
}

// ResolveActivityEndToEndTps 计算端到端有效速率：(output_tokens + reasoning_tokens) / duration_s。
// 显式标记 usage_complete=false 的记录不参与计算，防止字符估算或残缺用量混入对账口径。
func ResolveActivityEndToEndTps(outputTokens, reasoningTokens int, durationMs int64, extraJSON string) (float64, bool) {
	if durationMs <= 0 {
		return 0, false
	}
	_, usageComplete := ParseActivitySpeedMeta(extraJSON)
	return activityEndToEndTps(outputTokens, reasoningTokens, durationMs, usageComplete)
}

func activityEndToEndTps(outputTokens, reasoningTokens int, durationMs int64, usageComplete *bool) (float64, bool) {
	if durationMs <= 0 || (usageComplete != nil && !*usageComplete) {
		return 0, false
	}
	totalGenerated := max(0, outputTokens) + max(0, reasoningTokens)
	if totalGenerated <= 0 {
		return 0, false
	}
	tps := float64(totalGenerated) * 1000.0 / float64(durationMs)
	if math.IsNaN(tps) || math.IsInf(tps, 0) || tps <= 0 {
		return 0, false
	}
	return tps, true
}

// MedianSortedFloat64 计算已升序排列切片的标准数学中位数（P50）。
func MedianSortedFloat64(sorted []float64) *float64 {
	return model.MedianSortedFloat64(sorted)
}

// MedianFloat64 拷贝并排序样本后返回标准数学中位数（P50）。
func MedianFloat64(samples []float64) (float64, bool) {
	return medianFloat64InPlace(slices.Clone(samples))
}

func medianFloat64InPlace(samples []float64) (float64, bool) {
	slices.Sort(samples)
	p := MedianSortedFloat64(samples)
	if p == nil {
		return 0, false
	}
	return *p, true
}

// PrimarySplitP50Tps 在精确桶与估算桶之间选出样本量占优的主展示 P50 及其估算标记（同样本数时精确优先）。
func PrimarySplitP50Tps(exactP50 *float64, exactCount int, estP50 *float64, estCount int) (val *float64, isEstimated bool) {
	if exactCount > 0 && exactP50 != nil && (estCount == 0 || exactCount >= estCount) {
		return exactP50, false
	}
	if estCount > 0 && estP50 != nil {
		return estP50, true
	}
	return nil, false
}
