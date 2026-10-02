package com.yuzhiqiang.antigravity.proxy

import com.yuzhiqiang.antigravity.domain.model.SpeedUnmeasurableReason
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.activity.ActivityStatisticsWorker
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import com.yuzhiqiang.antigravity.proxy.tokenizer.PerformanceTextBuffer
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlin.test.*

class ActivityStatisticsWorkerTest {
    @Test
    fun backgroundCountingDoesNotInventMissingFirstBatchObservation() = runBlocking {
        ActivityStatisticsWorker.flush()
        val id = ActivityRecorder.startActivity("POST", "/missing-first-batch",
            providerName = "test", isOfficialPassthrough = false)
        ActivityRecorder.finishActivity(id, 200, 1_000L,
            usage = NeutralUsage(outputTokens = 99), firstTokenMs = 200L, lastTokenMs = 800L,
            speedUnmeasurableReason = SpeedUnmeasurableReason.STATISTICS_PENDING)
        ActivityRecorder.completePerformanceAsync(id,
            PerformanceTextBuffer().apply { append("Hello, world!") }, null)
        withTimeout(10.seconds) { ActivityStatisticsWorker.flush() }
        val log = ActivityRecorder.logs.value.first { it.id == id }
        assertEquals(99L, log.outputTokens)
        assertNotNull(log.performanceOutputTokens)
        assertNull(log.tokensPerSecond)
        assertNull(log.timePerOutputTokenMs)
        assertEquals(SpeedUnmeasurableReason.MISSING_OBSERVATION, log.speedUnmeasurableReason)
    }

    @Test
    fun backgroundCountingDoesNotBlockCompletionAndPreservesUsage() = runBlocking {
        ActivityStatisticsWorker.flush()
        val entered = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        assertTrue(ActivityStatisticsWorker.submit { entered.complete(Unit); release.await() })
        withTimeout(5.seconds) { entered.await() }
        try {
            val id = ActivityRecorder.startActivity("POST", "/async-speed",
                providerName = "test", isOfficialPassthrough = false)
            ActivityRecorder.finishActivity(id, 200, 1_000L,
                usage = NeutralUsage(outputTokens = 99),
                firstTokenMs = 200L, lastTokenMs = 800L,
                speedUnmeasurableReason = SpeedUnmeasurableReason.STATISTICS_PENDING)
            val buffer = PerformanceTextBuffer().apply { append("Hello, world!") }
            val firstBatch = PerformanceTextBuffer().apply { append("Hello") }
            ActivityRecorder.completePerformanceAsync(id, buffer, firstBatch)
            val initial = ActivityRecorder.logs.value.first { it.id == id }
            assertFalse(initial.isPending)
            assertNull(initial.tokensPerSecond)
            assertEquals(99L, initial.outputTokens)
            release.complete(Unit)
            withTimeout(10.seconds) { ActivityStatisticsWorker.flush() }
            val final = ActivityRecorder.logs.value.first { it.id == id }
            assertEquals(buffer.countTokens(), final.performanceOutputTokens)
            val remainingTokens = requireNotNull(buffer.countTokens()) - requireNotNull(firstBatch.countTokens())
            assertEquals(remainingTokens * 1000.0 / 600.0, final.tokensPerSecond)
            assertEquals(600.0 / remainingTokens, final.timePerOutputTokenMs)
            assertEquals(200L, final.firstTokenMs)
            assertEquals(800L, final.lastTokenMs)
            assertEquals(99L, final.outputTokens)
            assertEquals(1_000L, final.durationMs)
            assertNull(final.speedUnmeasurableReason)
        } finally {
            release.complete(Unit)
            ActivityStatisticsWorker.flush()
        }
    }

    @Test
    fun saturatedQueueRejectsSpeedWorkWithoutDroppingUsage() = runBlocking {
        ActivityStatisticsWorker.flush()
        val entered = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        assertTrue(ActivityStatisticsWorker.submit { entered.complete(Unit); release.await() })
        withTimeout(5.seconds) { entered.await() }
        try {
            repeat(4) { assertTrue(ActivityStatisticsWorker.submit {}) }
            assertFalse(ActivityStatisticsWorker.submit {})
            val id = ActivityRecorder.startActivity("POST", "/overloaded-speed",
                providerName = "test", isOfficialPassthrough = false)
            ActivityRecorder.finishActivity(id, 200, 1_000L, usage = NeutralUsage(outputTokens = 99),
                speedUnmeasurableReason = SpeedUnmeasurableReason.STATISTICS_PENDING)
            ActivityRecorder.completePerformanceAsync(id, PerformanceTextBuffer().apply { append("Hello") }, null)
            val final = ActivityRecorder.logs.value.first { it.id == id }
            assertEquals(99L, final.outputTokens)
            assertNull(final.tokensPerSecond)
            assertEquals(SpeedUnmeasurableReason.STATISTICS_OVERLOADED, final.speedUnmeasurableReason)
        } finally {
            release.complete(Unit)
            ActivityStatisticsWorker.flush()
        }
    }
}
