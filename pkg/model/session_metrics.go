package model

import (
	"math"
	"slices"
)

// MeanDurationMs 将有效样本的平均耗时四舍五入到毫秒，无样本时保持未知。
func MeanDurationMs(sum int64, count int) *int64 {
	if count == 0 {
		return nil
	}
	return new(int64(math.Round(float64(sum) / float64(count))))
}

// MedianSortedFloat64 返回升序样本的中位数，偶数个样本取中间两项的均值。
func MedianSortedFloat64(sorted []float64) *float64 {
	n := len(sorted)
	if n == 0 {
		return nil
	}
	mid := n / 2
	if n%2 == 1 {
		return new(sorted[mid])
	}
	return new((sorted[mid-1] + sorted[mid]) / 2)
}

// SessionMedianTPS 原地排序本次统计的速率样本，按会话 HUD 口径保留一位小数。
func SessionMedianTPS(samples []float64) *float64 {
	slices.Sort(samples)
	median := MedianSortedFloat64(samples)
	if median != nil {
		*median = math.Round(*median*10) / 10
	}
	return median
}
