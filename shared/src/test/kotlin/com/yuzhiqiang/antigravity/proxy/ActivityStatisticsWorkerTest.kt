package com.yuzhiqiang.antigravity.proxy

import com.yuzhiqiang.antigravity.domain.model.SpeedUnmeasurableReason
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.activity.ActivityStatisticsWorker
import com.yuzhiqiang.antigravity.proxy.model.NeutralUsage
import com.yuzhiqiang.antigravity.proxy.tokenizer.PerformanceTextBuffer
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlin.test.*

class ActivityStatisticsWorkerTest {
    @Test
    fun backgroundCountingDoesNotBlockCompletionAndPreservesUsage() = runBlocking {
        ActivityStatisticsWorker.flush()
        val entered = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        assertTrue(ActivityStatisticsWorker.submit { entered.complete(Unit); release.await() })
        withTimeout(5_000L) { entered.await() }
        try {
            val id = ActivityRecorder.startActivity("POST", "/async-speed",
                providerName = "test", isOfficialPassthrough = false)
            ActivityRecorder.finishActivity(id, 200, 1_000L,
                usage = NeutralUsage(outputTokens = 99),
                speedUnmeasurableReason = SpeedUnmeasurableReason.STATISTICS_PENDING)
            val buffer = PerformanceTextBuffer().apply { append("Hello, world!") }
            ActivityRecorder.completePerformanceAsync(id, buffer, null)
            val initial = ActivityRecorder.logs.value.first { it.id == id }
            assertFalse(initial.isPending)
            assertNull(initial.tokensPerSecond)
            assertEquals(99L, initial.outputTokens)
            release.complete(Unit)
            withTimeout(10_000L) { ActivityStatisticsWorker.flush() }
            val final = ActivityRecorder.logs.value.first { it.id == id }
            assertEquals(buffer.countTokens(), final.performanceOutputTokens)
            assertEquals(final.performanceOutputTokens?.toDouble(), final.tokensPerSecond)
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
        withTimeout(5_000L) { entered.await() }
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
