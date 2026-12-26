package sse

import (
	"math"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
)

// SSEMetrics 流式性能指标结构体
type SSEMetrics struct {
	UpstreamUsage               *codec.NeutralUsage
	UsageReports                int // 有实际用量回报的上游轮数，同一轮的流式快照只计一次。
	lastTurnContext             *int64
	HistoryReplay               *codec.HistoryReplayReceipt
	ResponsesReasoning          []codec.ResponsesReasoningBundle
	ResponseError               bool
	ResponseID                  string
	ServiceTier                 string
	ResponseModelID             string
	Generations                 []model.GenerationUsage
	UsageComplete               bool
	FirstTokenMs                int64
	FirstTextMs                 int64
	LastTokenMs                 int64
	TotalTokens                 int
	TokensPerSecond             float64
	GenerationDurationMs        int64
	TimePerOutputTokenMs        *float64
	PerformanceOutputTokens     int
	FirstChunkPerformanceTokens int
	SpeedMetricsVersion         int
	SpeedPrecision              string
	SpeedUnmeasurableReason     *string
	MaxChunkGapMs               int64
	StallCount                  int
	StallDurationMs             int64
	InputTokens                 int
	OutputTokens                int
	CacheReadTokens             int
	CacheWriteTokens            int
	ReasoningTokens             int
	ToolCallName                string
	ToolCalls                   []model.ActivityToolCall
	ThoughtSignatures           []string
	OutputText                  string
	GeneratedImageCount         int
	GeneratedImageMimeType      string
}

// Speed Metrics Version 5 常量定义
const (
	SpeedMetricsVersionGeneration = model.SpeedMetricsVersionGeneration
	MinPlausibleStreamDurationMs  = 150                            // 毫秒：短于 150ms 视为缓冲倾泻 (buffered burst)
	MaxPlausibleStreamTPS         = 1200.0                         // TPS 上限：高于 1200 视为物理不可信异常
	MinPlausibleChunkCount        = 2                              // 最少有效 Chunk 数（至少首/尾两帧可形成时间跨度）
	StreamStallThresholdMs        = 2000                           // 毫秒：两块间隔超 2s 判定为卡顿
	MaxExactFirstChunkTokens      = model.MaxExactFirstChunkTokens // 首块估算 Token 上限：超出视为成块交付估算

	SpeedPrecisionExact     = model.SpeedPrecisionExact
	SpeedPrecisionEstimated = model.SpeedPrecisionEstimated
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
	SpeedPrecision       string
	UnmeasurableReason   *string
}

// StreamSpeedInputs 流式测速校准后的分子、首块与精度判定
type StreamSpeedInputs struct {
	OutTokens        int
	FirstChunkTokens int
	Precision        string
}

// ResolveStreamSpeedInputs 根据流内分片特征与上游真实用量，决定首字后测速窗口的 Token 分子、首块扣减与精度级别。
func ResolveStreamSpeedInputs(
	hasTrustedUsage bool,
	outputTokens int,
	reasoningTokens int,
	performanceTokens int,
	firstChunkTokens int,
	meaningfulChunkCount int,
	sawThinkingChunk bool,
	sawBatchedToolChunk bool,
) StreamSpeedInputs {
	calibrateFirstChunk := func(totalOut, firstEst int) int {
		if meaningfulChunkCount >= 2 && firstEst > 0 && performanceTokens > firstEst {
			calibrated := max(int(math.Round(float64(totalOut)*float64(firstEst)/float64(performanceTokens))), 1)
			if totalOut > 1 {
				calibrated = min(calibrated, totalOut-1)
			}
			return calibrated
		}
		return firstEst
	}

	if hasTrustedUsage {
		if sawThinkingChunk {
			if realWindow := outputTokens + reasoningTokens; realWindow > 0 {
				return StreamSpeedInputs{
					OutTokens:        realWindow,
					FirstChunkTokens: calibrateFirstChunk(realWindow, firstChunkTokens),
					Precision:        SpeedPrecisionEstimated,
				}
			}
		} else if outputTokens > 0 {
			// 流内无思考分片时，首字前的隐藏推理不计入首字后解码速率窗口。
			if !sawBatchedToolChunk && firstChunkTokens >= 1 && firstChunkTokens <= MaxExactFirstChunkTokens {
				exactFirst := firstChunkTokens
				if meaningfulChunkCount >= 2 {
					exactFirst = 1
				}
				return StreamSpeedInputs{
					OutTokens:        outputTokens,
					FirstChunkTokens: exactFirst,
					Precision:        SpeedPrecisionExact,
				}
			}
			return StreamSpeedInputs{
				OutTokens:        outputTokens,
				FirstChunkTokens: calibrateFirstChunk(outputTokens, firstChunkTokens),
				Precision:        SpeedPrecisionEstimated,
			}
		}
	}

	return StreamSpeedInputs{
		OutTokens:        performanceTokens,
		FirstChunkTokens: firstChunkTokens,
		Precision:        SpeedPrecisionEstimated,
	}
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
	precisionOpt ...string,
) SpeedMetricsResult {
	precision := SpeedPrecisionEstimated
	if len(precisionOpt) > 0 && precisionOpt[0] != "" {
		precision = precisionOpt[0]
	}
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
	if meaningfulChunkCount == 1 {
		return unavail(ReasonSingleChunk)
	}
	if precision == SpeedPrecisionExact && outputTokens <= 1 {
		return unavail(ReasonInsufficientTokens)
	}
	if firstChunkTokens >= outputTokens {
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

	// 纯生成 Token 数（精确逐 Token 流扣首 Token 1；估算流扣首块估算量）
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
		SpeedPrecision:       precision,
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

// Finalize 最终计算流式指标，生成 model.StreamMetrics
func (o *DefaultStreamObserver) Finalize(durationMs int64, statusCode int) *model.StreamMetrics {
	o.finishEvents()

	hasTrustedUsage := o.hasUpstreamUsage && !o.usageInvalid && !o.usageInconsistent && o.hasFinalUsage()
	outputTokens, reasoningTokens := o.outputTokens, o.reasoningTokens
	if prev := o.previousTurns; prev != nil {
		hasTrustedUsage = hasTrustedUsage && prev.UsageComplete
		outputTokens += prev.OutputTokens
		reasoningTokens += prev.ReasoningTokens
	}
	speedInputs := ResolveStreamSpeedInputs(
		hasTrustedUsage,
		outputTokens,
		reasoningTokens,
		o.performanceTokens,
		o.firstChunkTokens,
		o.meaningfulChunkCount,
		o.sawThinkingChunk,
		o.sawBatchedToolChunk,
	)

	metrics := CalculateSpeedMetrics(
		speedInputs.OutTokens,
		speedInputs.FirstChunkTokens,
		o.firstTokenMs,
		o.lastTokenMs,
		durationMs,
		true,
		o.meaningfulChunkCount,
		speedInputs.Precision,
	)

	total := o.totalTokens
	if total == 0 {
		total = o.inputTokens + o.outputTokens + o.cacheReadTokens + o.cacheWriteTokens + o.reasoningTokens
	}

	inputTokens := o.inputTokens
	if prev := o.previousTurns; prev != nil {
		inputTokens += prev.InputTokens
		total += prev.TotalTokens
	}
	millis := func(value *int64) int64 {
		if value == nil {
			return 0
		}
		return *value
	}
	return &model.StreamMetrics{
		FirstTokenMs:                millis(o.firstTokenMs),
		FirstTextMs:                 millis(o.firstTextMs),
		LastTokenMs:                 millis(o.lastTokenMs),
		GenerationDurationMs:        millis(metrics.GenerationDurationMs),
		TokensPerSecond:             metrics.TokensPerSecond,
		TimePerOutputTokenMs:        metrics.TimePerOutputTokenMs,
		PerformanceOutputTokens:     speedInputs.OutTokens,
		FirstChunkPerformanceTokens: speedInputs.FirstChunkTokens,
		SpeedMetricsVersion:         metrics.SpeedMetricsVersion,
		SpeedPrecision:              metrics.SpeedPrecision,
		SpeedUnmeasurableReason:     metrics.UnmeasurableReason,
		MaxChunkGapMs:               o.maxChunkGapMs,
		StallCount:                  o.stallCount,
		StallDurationMs:             o.stallDurationMs,
		InputTokens:                 inputTokens,
		OutputTokens:                outputTokens,
		TotalTokens:                 total,
	}
}
