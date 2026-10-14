package com.yuzhiqiang.antigravity.domain.model

/**
 * 速率指标口径版本：
 * 1 (或 null): 早期旧版启发式口径（包含 100ms 阈值、2000 TPS 上限、整请求耗时兜底、固定减 1 等）
 * 2: Artificial Analysis 权威标准口径（使用 (Total Tokens - First Chunk Tokens) / (t_final - t_first)，在短时工具调用下易除零爆炸）
 * 3/4: 历史端到端吞吐量，分别使用标准/原生 Token。
 * 5: 标准分词生成速率，扣除首批交付 Token，使用首尾有效内容的交付时间差。
 */
const val SPEED_METRICS_VERSION_VLLM = 3
// 同一吞吐公式，但使用供应商原生 Token；不得与标准分词计数混合聚合。
const val SPEED_METRICS_VERSION_NATIVE = 4
const val SPEED_METRICS_VERSION_GENERATION = 5

object SpeedUnmeasurableReason {
    const val STATISTICS_PENDING = "statistics_pending"
    const val STATISTICS_OVERLOADED = "statistics_overloaded"
    const val STATISTICS_FAILED = "statistics_failed"
    const val INSUFFICIENT_TOKENS = "insufficient_tokens"
    const val CONTENT_LIMIT_EXCEEDED = "content_limit_exceeded"
    const val OBSERVATION_LOST = "observation_lost"
    const val ZERO_DURATION = "zero_duration"
    const val SINGLE_CHUNK = "single_chunk"
    const val ZERO_TIME_SPAN = "zero_time_span"
    const val NON_STREAMING = "non_streaming"
    const val MISSING_OBSERVATION = "missing_observation"
    const val UNSUPPORTED_CONTENT = "unsupported_content"
    const val BUFFERED_BURST = "buffered_burst"
}

const val MIN_PLAUSIBLE_STREAM_DURATION_MS = 150L
const val MAX_PLAUSIBLE_STREAM_TPS = 1_200.0
const val MIN_PLAUSIBLE_CHUNK_COUNT = 3

data class SpeedMetrics(
    val generationDurationMs: Long?,
    val tokensPerSecond: Double?,
    val timePerOutputTokenMs: Double?,
    val speedMetricsVersion: Int? = SPEED_METRICS_VERSION_GENERATION,
    val unmeasurableReason: String? = null
)

/**
 * 基于交付观测的生成速率，排除首字等待及首批 Token，不使用整请求耗时兜底。
 * 供应商缓冲的响应无法还原服务端真实解码速度；单批交付不可测量。
 */
fun calculateSpeedMetrics(
    outputTokens: Long?,
    durationMs: Long?,
    firstTokenMs: Long? = null,
    lastTokenMs: Long? = null,
    isStreaming: Boolean = true,
    firstChunkTokens: Long? = null,
    meaningfulChunkCount: Int? = null
): SpeedMetrics {
    fun unavailable(reason: String) = SpeedMetrics(null, null, null, unmeasurableReason = reason)
    if (!isStreaming) return unavailable(SpeedUnmeasurableReason.NON_STREAMING)
    if (outputTokens == null || outputTokens <= 0L) {
        return unavailable(SpeedUnmeasurableReason.INSUFFICIENT_TOKENS)
    }
    if (durationMs == null || durationMs <= 0L) {
        return unavailable(SpeedUnmeasurableReason.ZERO_DURATION)
    }
    if (firstTokenMs == null || lastTokenMs == null || firstChunkTokens == null ||
        firstTokenMs < 0L || lastTokenMs < firstTokenMs || lastTokenMs > durationMs || firstChunkTokens < 0L) {
        return unavailable(SpeedUnmeasurableReason.MISSING_OBSERVATION)
    }
    if (meaningfulChunkCount == 1 || firstChunkTokens >= outputTokens) {
        return unavailable(SpeedUnmeasurableReason.SINGLE_CHUNK)
    }
    val streamDurationMs = lastTokenMs - firstTokenMs
    if (streamDurationMs == 0L) return unavailable(SpeedUnmeasurableReason.ZERO_TIME_SPAN)
    // 可信度过滤：跨度过短时，读包与调度抖动足以显著放大客户端观测速率。
    if (streamDurationMs < MIN_PLAUSIBLE_STREAM_DURATION_MS) {
        return unavailable(SpeedUnmeasurableReason.BUFFERED_BURST)
    }
    // 可信度过滤：有效交付事件过少且承载较多 Token 时，无法区分真实生成与上游集中倾泻。
    if (meaningfulChunkCount != null && meaningfulChunkCount < MIN_PLAUSIBLE_CHUNK_COUNT && (outputTokens - firstChunkTokens) > 10L) {
        return unavailable(SpeedUnmeasurableReason.BUFFERED_BURST)
    }

    val generatedTokens = outputTokens - firstChunkTokens
    if (generatedTokens <= 0L) return unavailable(SpeedUnmeasurableReason.SINGLE_CHUNK)

    val streamTps = generatedTokens.toDouble() * 1000.0 / streamDurationMs
    // 异常尖峰过滤：这是当前经验上限，不代表模型或硬件不可突破的物理极限。
    if (!streamTps.isFinite() || streamTps <= 0.0 || streamTps > MAX_PLAUSIBLE_STREAM_TPS) {
        return unavailable(SpeedUnmeasurableReason.BUFFERED_BURST)
    }

    return SpeedMetrics(
        generationDurationMs = streamDurationMs,
        tokensPerSecond = streamTps,
        timePerOutputTokenMs = streamDurationMs.toDouble() / generatedTokens
    )
}

/** 不把历史端到端吞吐量混入生成速率。 */
val ActivityLog.generationTokensPerSecond: Double?
    get() = tokensPerSecond?.takeIf {
        speedMetricsVersion == SPEED_METRICS_VERSION_GENERATION && speedUnmeasurableReason == null &&
            it.isFinite() && it > 0.0
    }

/**
 * 端到端输出吞吐率（outputTokens / durationMs * 1000.0）。
 * 用于列表、详情和汇总卡片的独立 E2E 指标，不混入纯生成速率统计。
 */
val ActivityLog.throughputTokensPerSecond: Double?
    get() {
        val tokens = outputTokens ?: return null
        if (tokens <= 0L || durationMs <= 0L) return null
        val tps = tokens.toDouble() * 1000.0 / durationMs
        return if (tps.isFinite() && tps > 0.0) tps else null
    }

/**
 * 提取已完成有效请求的纯生成速率样本（generationTokensPerSecond）。
 * 注意：历史保留函数名虽然包含 throughput，但其实际统计口径为 Token 生成速率而非端到端吞吐率；
 * 端到端吞吐率样本请参见 [e2eThroughputSamples]。
 */
fun throughputSamples(logs: List<ActivityLog>): List<Double> {
    return logs.filter {
        !it.isPending && it.statusCode in 200..399
    }.mapNotNull { it.generationTokensPerSecond }
}

/** 汇总卡片和模型统计统一使用同一批可比样本的算术平均值；P50 仅作为单独的分布指标展示。 */
fun averageGenerationTokensPerSecond(logs: List<ActivityLog>): Double? =
    throughputSamples(logs).takeIf { it.isNotEmpty() }?.average()

/** 端到端吞吐样本（仅统计已完成的成功请求且具备 throughputTokensPerSecond）。 */
fun e2eThroughputSamples(logs: List<ActivityLog>): List<Double> = logs.filter {
    !it.isPending && it.statusCode in 200..399
}.mapNotNull { it.throughputTokensPerSecond }

fun averageThroughputTokensPerSecond(logs: List<ActivityLog>): Double? =
    e2eThroughputSamples(logs).takeIf { it.isNotEmpty() }?.average()

/**
 * 判断已完成日志是否具备可信的流式生成速率且存在实质的流式生成交付跨度。
 * 排除工具/命令调用，仅对具备有效首字且流式交付时间跨度达标的文本生成返回 true。
 */
val ActivityLog.hasSubstantialGenerationStream: Boolean
    get() {
        if (!toolCallName.isNullOrBlank()) return false
        val speed = generationTokensPerSecond ?: return false
        val ttft = firstTokenMs?.takeIf { it >= 0L } ?: return false
        val streamDuration = generationDurationMs
            ?: lastTokenMs?.takeIf { it >= ttft }?.let { it - ttft }
            ?: (durationMs - ttft)
        return streamDuration >= MIN_PLAUSIBLE_STREAM_DURATION_MS
    }

/**
 * 判断已完成日志的首字耗时相对于总耗时是否冗余（例如持续吐字交付时间极短、无有效流式交付、或首字耗时与总耗时极其接近）。
 */
val ActivityLog.isFirstTokenRedundant: Boolean
    get() {
        val ttft = firstTokenMs?.takeIf { it >= 0L } ?: return true
        if (!toolCallName.isNullOrBlank()) return true
        if (hasSubstantialGenerationStream) return false
        val deliveryMs = generationDurationMs
            ?: lastTokenMs?.takeIf { it >= ttft }?.let { it - ttft }
            ?: maxOf(0L, durationMs - ttft)
        val closeToTotal = (durationMs - ttft) <= MIN_PLAUSIBLE_STREAM_DURATION_MS
        val isExtremelyShortDelivery = deliveryMs < MIN_PLAUSIBLE_STREAM_DURATION_MS
        val isNonStreamingOrBurst = speedUnmeasurableReason in listOf(
            SpeedUnmeasurableReason.NON_STREAMING,
            SpeedUnmeasurableReason.SINGLE_CHUNK,
            SpeedUnmeasurableReason.ZERO_TIME_SPAN,
            SpeedUnmeasurableReason.BUFFERED_BURST
        )
        return isExtremelyShortDelivery || closeToTotal || isNonStreamingOrBurst
    }

