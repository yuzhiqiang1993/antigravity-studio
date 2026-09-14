package com.yuzhiqiang.antigravity.domain.model

/**
 * 速率指标口径版本：
 * 1 (或 null): 早期旧版启发式口径（包含 100ms 阈值、2000 TPS 上限、整请求耗时兜底、固定减 1 等）
 * 2: Artificial Analysis 权威标准口径（使用 (Total Tokens - First Chunk Tokens) / (t_final - t_first)，在短时工具调用下易除零爆炸）
 * 3: vLLM 官方标准口径（基于 Per-Request Metrics 规范，整体输出吞吐率 = Total Output Tokens / Duration，
 *    零魔法值门禁，首末内容差仅作为参考 generationDurationMs，天然杜绝微小时间差除零爆炸，支持 P50 聚合）
 */
const val SPEED_METRICS_VERSION_LEGACY = 1
const val SPEED_METRICS_VERSION_AA = 2
const val SPEED_METRICS_VERSION_VLLM = 3
// 同一吞吐公式，但使用供应商原生 Token；不得与标准分词计数混合聚合。
const val SPEED_METRICS_VERSION_NATIVE = 4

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
}

data class SpeedMetrics(
    val generationDurationMs: Long?,
    val tokensPerSecond: Double?,
    val timePerOutputTokenMs: Double?,
    val speedMetricsVersion: Int? = SPEED_METRICS_VERSION_VLLM,
    val unmeasurableReason: String? = null
)

/**
 * 严格按照 vLLM 官方 Per-Request Metrics 规范计算 Overall Output Token Throughput（整体输出吞吐率）：
 * tokens_per_second = Total Output Tokens / (Duration in seconds)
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
    if (outputTokens == null || outputTokens <= 0L) {
        return SpeedMetrics(null, null, null, SPEED_METRICS_VERSION_VLLM, SpeedUnmeasurableReason.INSUFFICIENT_TOKENS)
    }
    if (durationMs == null || durationMs <= 0L) {
        return SpeedMetrics(null, null, null, SPEED_METRICS_VERSION_VLLM, SpeedUnmeasurableReason.ZERO_DURATION)
    }

    val streamDurationMs = if (isStreaming && firstTokenMs != null && lastTokenMs != null && lastTokenMs >= firstTokenMs) {
        lastTokenMs - firstTokenMs
    } else {
        null
    }

    val tps = outputTokens.toDouble() / (durationMs.toDouble() / 1000.0)
    if (!tps.isFinite() || tps <= 0.0) {
        return SpeedMetrics(streamDurationMs, null, null, SPEED_METRICS_VERSION_VLLM, SpeedUnmeasurableReason.ZERO_DURATION)
    }

    return SpeedMetrics(
        generationDurationMs = streamDurationMs,
        tokensPerSecond = tps,
        timePerOutputTokenMs = durationMs.toDouble() / outputTokens.toDouble(),
        speedMetricsVersion = SPEED_METRICS_VERSION_VLLM
    )
}

/** 优先标准分词，其次原生计数；历史记录按同一版本单独回退。 */
fun throughputSamples(logs: List<ActivityLog>): List<Double> {
    val groups = logs.filter {
        !it.isPending && it.statusCode in 200..399 && it.speedUnmeasurableReason == null &&
            it.tokensPerSecond?.let { speed -> speed.isFinite() && speed > 0.0 } == true
    }.groupBy { it.speedMetricsVersion ?: SPEED_METRICS_VERSION_LEGACY }
    return listOf(SPEED_METRICS_VERSION_VLLM, SPEED_METRICS_VERSION_NATIVE,
        SPEED_METRICS_VERSION_AA, SPEED_METRICS_VERSION_LEGACY)
        .firstNotNullOfOrNull { version -> groups[version]?.mapNotNull { it.tokensPerSecond } }
        .orEmpty()
}
