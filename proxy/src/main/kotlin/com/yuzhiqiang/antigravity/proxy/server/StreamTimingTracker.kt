package com.yuzhiqiang.antigravity.proxy.server

internal const val STREAM_STALL_THRESHOLD_MS = 2_000L

internal data class StreamTimingSnapshot(
    val firstTokenMs: Long?,
    val lastTokenMs: Long?,
    val maxChunkGapMs: Long?,
    val stallCount: Int,
    val stallDurationMs: Long?,
    val meaningfulEventCount: Int = 0,
    val firstTextMs: Long? = null
)

/** 统一采集 BYOK 与官方透传流的有效内容间隔和卡顿指标。 */
internal class StreamTimingTracker(
    private val requestStartTimeMs: Long,
    private val stallThresholdMs: Long = STREAM_STALL_THRESHOLD_MS
) {
    private var delivered: StreamTimingSnapshot? = null
    private var firstTokenMs: Long? = null
    private var lastTokenMs: Long? = null
    private var lastMeaningfulAtMs: Long? = null
    private var maxChunkGapMs: Long? = null
    private var meaningfulEventCount = 0
    private var stallCount = 0
    private var stallDurationMs = 0L

    /** 返回当前内容耗时及它是否为首个有效内容事件。 */
    fun recordMeaningfulContent(atMs: Long): Pair<Long, Boolean> {
        val elapsedMs = elapsed(atMs)
        val isFirst = firstTokenMs == null
        if (isFirst) {
            firstTokenMs = elapsedMs
        } else {
            val gapMs = maxOf(0L, atMs - (lastMeaningfulAtMs ?: atMs))
            maxChunkGapMs = maxOf(maxChunkGapMs ?: 0L, gapMs)
            if (gapMs >= stallThresholdMs) {
                stallCount++
                stallDurationMs += gapMs
            }
        }
        meaningfulEventCount++
        lastMeaningfulAtMs = atMs
        lastTokenMs = elapsedMs
        return elapsedMs to isFirst
    }

    fun snapshot(): StreamTimingSnapshot = StreamTimingSnapshot(
        firstTokenMs = firstTokenMs,
        lastTokenMs = lastTokenMs,
        maxChunkGapMs = maxChunkGapMs.takeIf { meaningfulEventCount >= 2 },
        stallCount = stallCount,
        stallDurationMs = stallDurationMs.takeIf { meaningfulEventCount >= 2 },
        meaningfulEventCount = meaningfulEventCount
    )

    /** 仅在对应内容成功写出后公开候选指标，失败写入不能制造已交付首字。 */
    fun recordDelivery(atMs: Long, deliversBufferedContent: Boolean = false, deliversText: Boolean = false) {
        val observed = snapshot()
        if (observed.meaningfulEventCount == 0 ||
            !deliversBufferedContent && observed.meaningfulEventCount == (delivered?.meaningfulEventCount ?: 0)) return
        val resolvedFirstTokenMs = delivered?.firstTokenMs
            ?: if (deliversBufferedContent) (observed.firstTokenMs ?: elapsed(atMs)) else elapsed(atMs)
        delivered = observed.copy(
            firstTokenMs = resolvedFirstTokenMs,
            lastTokenMs = elapsed(atMs),
            firstTextMs = delivered?.firstTextMs ?: elapsed(atMs).takeIf { deliversText }
        )
    }

    fun deliveredSnapshot(): StreamTimingSnapshot = delivered
        ?: StreamTimingSnapshot(null, null, null, 0, null, 0)

    private fun elapsed(atMs: Long): Long = maxOf(0L, atMs - requestStartTimeMs)
}
