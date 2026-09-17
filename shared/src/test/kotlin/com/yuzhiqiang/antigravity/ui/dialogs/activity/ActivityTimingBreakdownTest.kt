package com.yuzhiqiang.antigravity.ui.dialogs.activity

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class ActivityTimingBreakdownTest {
    private val log = ActivityLog(
        id = "timing", method = "POST", path = "/generate",
        durationMs = 5_000L, firstTokenMs = 1_000L, lastTokenMs = 4_500L
    )

    @Test
    fun segmentsUseObservedDeliveryTimesAndSumToTotalDuration() {
        assertEquals(ActivityTimingBreakdown(1_000L, 3_500L, 500L), log.timingBreakdown())
        assertEquals(ActivityTimingBreakdown(5_000L, 0L, 0L),
            log.copy(firstTokenMs = 5_000L, lastTokenMs = 5_000L).timingBreakdown())
        assertEquals(ActivityTimingBreakdown(0L, 4_500L, 500L),
            log.copy(firstTokenMs = 0L).timingBreakdown())
    }

    @Test
    fun unavailableOrInconsistentObservationsDoNotProduceTimeline() {
        assertNull(log.copy(isPending = true).timingBreakdown())
        assertNull(log.copy(firstTokenMs = null).timingBreakdown())
        assertNull(log.copy(lastTokenMs = null).timingBreakdown())
        assertNull(log.copy(firstTokenMs = -1L).timingBreakdown())
        assertNull(log.copy(lastTokenMs = 999L).timingBreakdown())
        assertNull(log.copy(lastTokenMs = 5_001L).timingBreakdown())
        assertNull(log.copy(durationMs = 0L).timingBreakdown())
    }
}
