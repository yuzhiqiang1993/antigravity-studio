package com.yuzhiqiang.antigravity.proxy.server

/** 墙钟仅用于日志日期；排队、重试和交付始终共享同一个单调基准。 */
class RequestTiming(
    val wallTimeMs: Long = System.currentTimeMillis(),
    private val clockMs: () -> Long = ::monotonicTimeMs
) {
    val startTimeMs: Long = clockMs()

    fun nowMs(): Long = clockMs()

    fun elapsedMs(): Long = (nowMs() - startTimeMs).coerceAtLeast(0L)
}

internal fun monotonicTimeMs(): Long = System.nanoTime() / 1_000_000L
