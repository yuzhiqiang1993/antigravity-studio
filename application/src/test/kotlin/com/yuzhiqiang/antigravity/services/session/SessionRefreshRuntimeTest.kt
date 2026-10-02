package com.yuzhiqiang.antigravity.services.session

import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.*
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.first
import kotlin.test.*

class SessionRefreshRuntimeTest {
    @Test
    fun explicitStartIsIdempotentAndChangingIntervalReplacesTheLoop() = runBlocking {
        val ticks = Channel<Unit>()
        val waits = Channel<Long>(Channel.UNLIMITED)
        var scans = 0
        val runtime = SessionRefreshRuntime(
            syncSessions = { scans++; Result.success(scans) },
            dispatcher = Dispatchers.Unconfined,
            waitForNext = { waits.send(it); ticks.receive() }
        )
        try {
            assertEquals(0, scans)
            assertTrue(waits.tryReceive().isFailure)
            runtime.start()
            runtime.start()
            assertEquals(60000L, withTimeout(3.seconds) { waits.receive() })
            assertTrue(waits.tryReceive().isFailure)
            ticks.send(Unit)
            withTimeout(3.seconds) { runtime.backgroundRefresh.first { it.revision == 1L } }
            assertEquals(1, scans)
            assertNull(runtime.backgroundRefresh.value.errorMessage)
            assertEquals(60000L, withTimeout(3.seconds) { waits.receive() })
            runtime.setAutoRefreshInterval(30)
            assertEquals(30000L, withTimeout(3.seconds) { waits.receive() })
            ticks.send(Unit)
            withTimeout(3.seconds) { runtime.backgroundRefresh.first { it.revision == 2L } }
            assertEquals(30000L, withTimeout(3.seconds) { waits.receive() })
            runtime.setAutoRefreshInterval(-10)
            assertEquals(0, runtime.autoRefreshInterval.value)
            assertTrue(ticks.trySend(Unit).isFailure)
            runtime.closeAndJoin()
            runtime.start()
            runtime.setAutoRefreshInterval(10)
            assertTrue(waits.tryReceive().isFailure)
            assertEquals(0, runtime.autoRefreshInterval.value)
            assertEquals(2, scans)
        } finally {
            runtime.closeAndJoin()
        }
    }

    @Test
    fun thrownAndReturnedFailuresPublishNewRevisionsAndLaterTicksRecover() = runBlocking {
        val ticks = Channel<Unit>()
        var scans = 0
        val runtime = SessionRefreshRuntime(
            syncSessions = {
                when (++scans) {
                    1 -> throw IllegalStateException("failed")
                    2 -> Result.failure(IllegalStateException("failed"))
                    else -> Result.success(0)
                }
            },
            dispatcher = Dispatchers.Unconfined,
            waitForNext = { ticks.receive() }
        )
        try {
            runtime.start()
            for (revision in 1L..3L) {
                withTimeout(3.seconds) { ticks.send(Unit) }
                val state = withTimeout(3.seconds) { runtime.backgroundRefresh.first { it.revision == revision } }
                assertEquals(if (revision < 3) "failed" else null, state.errorMessage)
            }
        } finally {
            runtime.closeAndJoin()
        }
    }

    @Test
    fun closingWaitsForScanCleanupAndDoesNotPublishCancelledResults() = runBlocking {
        val ticks = Channel<Unit>()
        val entered = CompletableDeferred<Unit>()
        val cleaning = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        val runtime = SessionRefreshRuntime(
            syncSessions = {
                try {
                    entered.complete(Unit)
                    awaitCancellation()
                } finally {
                    withContext(NonCancellable) { cleaning.complete(Unit); release.await() }
                }
            },
            dispatcher = Dispatchers.Unconfined,
            waitForNext = { ticks.receive() }
        )
        try {
            runtime.start()
            ticks.send(Unit)
            withTimeout(3.seconds) { entered.await() }
            val close = async { runtime.closeAndJoin() }
            withTimeout(3.seconds) { cleaning.await() }
            assertFalse(close.isCompleted)
            assertEquals(0L, runtime.backgroundRefresh.value.revision)
            release.complete(Unit)
            withTimeout(3.seconds) { close.await() }
            runtime.start()
            assertTrue(ticks.trySend(Unit).isFailure)
        } finally {
            release.complete(Unit)
            runtime.closeAndJoin()
        }
    }

    @Test
    fun intervalChangeCancelsInFlightScanWithoutPublishingFailure() = runBlocking {
        val ticks = Channel<Unit>()
        val cleaned = CompletableDeferred<Unit>()
        val runtime = SessionRefreshRuntime(
            syncSessions = {
                try { awaitCancellation() } finally { cleaned.complete(Unit) }
            },
            dispatcher = Dispatchers.Unconfined,
            waitForNext = { ticks.receive() }
        )
        try {
            runtime.start()
            ticks.send(Unit)
            runtime.setAutoRefreshInterval(0)
            withTimeout(3.seconds) { cleaned.await() }
            assertEquals(0L, runtime.backgroundRefresh.value.revision)
        } finally {
            runtime.closeAndJoin()
        }
    }
}
