package com.yuzhiqiang.antigravity.domain.model

internal const val MIN_REASONABLE_STREAM_DURATION_MS = 100L

internal data class SpeedMetrics(
    val generationDurationMs: Long?,
    val tokensPerSecond: Double?,
    val timePerOutputTokenMs: Double?
)

/**
 * 严格、健壮且符合直觉的大模型输出速率 (Tokens Per Second, TPS) 计算：
 * 1. 优先使用流式生成区间（遵循 Artificial Analysis / vLLM 官方标准规范）：
 *    当存在真实的流式物理时间跨度 (lastTokenMs - firstTokenMs >= 100ms) 时：
 *    TPS = (Total Output Tokens - First Chunk Tokens) / (t_final - t_first)
 *    首包 Token 作为计时起点锚点从分子中精准扣除。
 *
 * 2. 单包突发响应（Single-Chunk Burst）与非流式响应兜底：
 *    当首尾时间无差或流式跨度 < 100ms 时，整个响应在单包内完成，此时以整请求总耗时 durationMs 为分母：
 *    TPS = Total Output Tokens / (durationMs / 1000.0)
 *    既杜绝了将断连数十毫秒当成生成时间除出 397/727 t/s 的伪速率，又保障了任意有效请求均具备真实、可信的 TPS。
 */
internal fun calculateSpeedMetrics(
    outputTokens: Long?,
    firstChunkTokens: Long? = null,
    firstTokenMs: Long?,
    lastTokenMs: Long?,
    durationMs: Long? = null
): SpeedMetrics {
    if (outputTokens == null || outputTokens <= 0L) {
        return SpeedMetrics(null, null, null)
    }

    // 分支 1：具备有效流式生成时间区间
    if (firstTokenMs != null && lastTokenMs != null) {
        val streamDurationMs = lastTokenMs - firstTokenMs
        if (streamDurationMs >= MIN_REASONABLE_STREAM_DURATION_MS) {
            val firstTokens = (firstChunkTokens ?: 1L).coerceAtLeast(1L)
            val deltaTokens = outputTokens - firstTokens
            if (deltaTokens > 0L) {
                val tps = deltaTokens.toDouble() / (streamDurationMs / 1000.0)
                if (tps.isFinite() && tps > 0.0) {
                    val tpot = streamDurationMs.toDouble() / deltaTokens.toDouble()
                    return SpeedMetrics(streamDurationMs, tps, tpot)
                }
            }
        }
    }

    // 分支 2：单包突发响应或非流式响应，以整请求实际耗时 durationMs 计算真实有效 TPS
    if (durationMs != null && durationMs > 0L) {
        val tps = outputTokens.toDouble() / (durationMs / 1000.0)
        if (tps.isFinite() && tps > 0.0) {
            val tpot = durationMs.toDouble() / outputTokens.toDouble()
            return SpeedMetrics(durationMs, tps, tpot)
        }
    }

    return SpeedMetrics(null, null, null)
}
