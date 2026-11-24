package sse

import "github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"

// Speed Metrics Version 5 常量定义
const (
	SpeedMetricsVersionGeneration = 5
	MinPlausibleStreamDurationMs  = 150    // 毫秒：短于 150ms 视为缓冲倾泻 (buffered burst)
	MaxPlausibleStreamTPS         = 1200.0 // TPS 上限：高于 1200 视为物理不可信异常
	MinPlausibleChunkCount        = 2      // 最少有效 Chunk 数（至少首/尾两帧可形成时间跨度）
	StreamStallThresholdMs        = 2000   // 毫秒：两块间隔超 2s 判定为卡顿
)

// SpeedUnmeasurableReason 不可测原因常量
const (
	ReasonNonStreaming       = "non_streaming"
	ReasonInsufficientTokens = "insufficient_tokens"
	ReasonZeroDuration       = "zero_duration"
	ReasonMissingObservation = "missing_observation"
	ReasonSingleChunk        = "single_chunk"
	ReasonZeroTimeSpan       = "zero_time_span"
	ReasonBufferedBurst      = "buffered_burst"
)

// SpeedMetricsResult Version 5 速率指标计算结果
type SpeedMetricsResult struct {
	GenerationDurationMs *int64
	TokensPerSecond      *float64
	TimePerOutputTokenMs *float64
	SpeedMetricsVersion  int
	UnmeasurableReason   *string
}

// CalculateSpeedMetrics 计算 Version 5 标准速率指标
func CalculateSpeedMetrics(
	outputTokens int,
	firstChunkTokens int,
	firstTokenMs *int64,
	lastTokenMs *int64,
	durationMs int64,
	isStreaming bool,
	meaningfulChunkCount int,
) SpeedMetricsResult {
	unavail := func(reason string) SpeedMetricsResult {
		r := reason
		v5 := SpeedMetricsVersionGeneration
		return SpeedMetricsResult{
			SpeedMetricsVersion: v5,
			UnmeasurableReason:  &r,
		}
	}

	if !isStreaming {
		return unavail(ReasonNonStreaming)
	}
	if outputTokens <= 0 {
		return unavail(ReasonInsufficientTokens)
	}
	if durationMs <= 0 {
		return unavail(ReasonZeroDuration)
	}
	if firstTokenMs == nil || lastTokenMs == nil || firstChunkTokens < 0 ||
		*firstTokenMs < 0 || *lastTokenMs < *firstTokenMs || *lastTokenMs > durationMs {
		return unavail(ReasonMissingObservation)
	}
	if meaningfulChunkCount == 1 || firstChunkTokens >= outputTokens {
		return unavail(ReasonSingleChunk)
	}

	streamDurationMs := *lastTokenMs - *firstTokenMs
	if streamDurationMs == 0 {
		return unavail(ReasonZeroTimeSpan)
	}

	// 可信度过滤：跨度过短时，网络读包与调度抖动会严重放大 TPS
	if streamDurationMs < MinPlausibleStreamDurationMs {
		return unavail(ReasonBufferedBurst)
	}

	// 纯生成 Token 数（扣减首块）
	generatedTokens := outputTokens - firstChunkTokens
	if generatedTokens <= 0 {
		return unavail(ReasonSingleChunk)
	}

	// 可信度过滤：有效交付事件过少且承载较多 Token 时，无法区分真实生成与上游倾泻
	if meaningfulChunkCount < MinPlausibleChunkCount && generatedTokens > 10 {
		return unavail(ReasonBufferedBurst)
	}

	streamTPS := float64(generatedTokens) * 1000.0 / float64(streamDurationMs)
	if streamTPS <= 0.0 || streamTPS > MaxPlausibleStreamTPS {
		return unavail(ReasonBufferedBurst)
	}

	timePerToken := float64(streamDurationMs) / float64(generatedTokens)
	v5 := SpeedMetricsVersionGeneration

	return SpeedMetricsResult{
		GenerationDurationMs: &streamDurationMs,
		TokensPerSecond:      &streamTPS,
		TimePerOutputTokenMs: &timePerToken,
		SpeedMetricsVersion:  v5,
		UnmeasurableReason:   nil,
	}
}

// FillUsageMetrics 用上游真实 usage 填充指标；缺失时按字符数估算。
func FillUsageMetrics(metrics *SSEMetrics, usage *codec.NeutralUsage, outputChars int, durationMs int64) {
	if usage != nil {
		if usage.InputTokens != nil {
			metrics.InputTokens = int(*usage.InputTokens)
		}
		if usage.OutputTokens != nil {
			metrics.OutputTokens = int(*usage.OutputTokens)
		}
		if usage.CacheReadTokens != nil {
			metrics.CacheReadTokens = int(*usage.CacheReadTokens)
		}
		if usage.ReasoningTokens != nil {
			metrics.ReasoningTokens = int(*usage.ReasoningTokens)
		}
		if usage.TotalTokens != nil {
			metrics.TotalTokens = int(*usage.TotalTokens)
		}
	}
	if metrics.OutputTokens == 0 && outputChars > 0 {
		metrics.OutputTokens = max(outputChars/3, 1)
	}
	if metrics.TotalTokens == 0 {
		metrics.TotalTokens = metrics.InputTokens + metrics.OutputTokens
	}
	if durationMs > 0 && metrics.OutputTokens > 0 {
		metrics.TokensPerSecond = float64(metrics.OutputTokens) / (float64(durationMs) / 1000.0)
	}
}
