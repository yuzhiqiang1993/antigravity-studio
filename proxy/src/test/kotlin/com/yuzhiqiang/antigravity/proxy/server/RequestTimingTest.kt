package com.yuzhiqiang.antigravity.proxy.server

import kotlin.test.Test
import kotlin.test.assertEquals

class RequestTimingTest {
    @Test
    fun wallClockDateDoesNotAffectElapsedOrStreamTiming() {
        var mono = 100L
        val beforeJump = RequestTiming(wallTimeMs = 9_000L, clockMs = { mono })
        val afterJump = RequestTiming(wallTimeMs = -9_000L, clockMs = { mono })
        mono = 150L
        assertEquals(50L, beforeJump.elapsedMs())
        assertEquals(beforeJump.elapsedMs(), afterJump.elapsedMs())
        assertEquals(9_000L, beforeJump.wallTimeMs)
        val tracker = StreamTimingTracker(beforeJump.startTimeMs)
        tracker.recordMeaningfulContent(beforeJump.nowMs())
        assertEquals(50L, tracker.snapshot().firstTokenMs)
    }

    @Test
    fun requestBaselineIncludesQueueRetriesAndDelivery() {
        var mono = 1_000L
        val timing = RequestTiming(wallTimeMs = 0L, clockMs = { mono })
        mono += 200L // 许可前等待。
        assertEquals(200L, timing.elapsedMs())
        mono += 300L // 失败尝试与重试等待。
        val finalAttempt = StreamTimingTracker(timing.startTimeMs)
        mono += 100L
        finalAttempt.recordMeaningfulContent(timing.nowMs())
        mono += 400L // 下游交付。
        assertEquals(600L, finalAttempt.snapshot().firstTokenMs)
        assertEquals(1_000L, timing.elapsedMs())
    }
}
