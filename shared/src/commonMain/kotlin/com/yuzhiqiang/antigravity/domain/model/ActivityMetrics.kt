package com.yuzhiqiang.antigravity.domain.model

internal data class SpeedMetrics(
    val generationDurationMs: Long?,
    val tokensPerSecond: Double?,
    val timePerOutputTokenMs: Double?
)

/**
 * 端到端输出吞吐包含首字前等待，不代表模型解码速度。
 * generationDurationMs 暂沿用存储字段名，实际为本次计算使用的请求总耗时；
 * timePerOutputTokenMs 为端到端每输出 Token 平均耗时，不是生成阶段的 Token 间隔。
 */
internal fun calculateSpeedMetrics(
    outputTokens: Long?,
    durationMs: Long
): SpeedMetrics {
    val windowMs = durationMs.takeIf { it > 0L } ?: return SpeedMetrics(null, null, null)
    if (outputTokens == null || outputTokens <= 0L) {
        return SpeedMetrics(windowMs, null, null)
    }
    val tps = outputTokens.toDouble() / (windowMs / 1000.0)
    return SpeedMetrics(windowMs, tps, windowMs.toDouble() / outputTokens.toDouble())
}

/** 历史 TPS 可能使用首尾事件窗口，展示时只从原始用量与总耗时重算，绝不回写历史记录。 */
internal val ActivityLog.endToEndTokensPerSecond: Double?
    get() = calculateSpeedMetrics(outputTokens, durationMs).tokensPerSecond
        ?.takeIf { it.isFinite() && it > 0.0 }
