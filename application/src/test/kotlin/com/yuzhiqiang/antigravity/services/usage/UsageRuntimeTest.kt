package com.yuzhiqiang.antigravity.services.usage

import com.yuzhiqiang.antigravity.contracts.app.usage.UsageRepository
import com.yuzhiqiang.antigravity.domain.model.usage.CustomDateRange
import com.yuzhiqiang.antigravity.domain.model.usage.DeepUsageStats
import com.yuzhiqiang.antigravity.domain.model.usage.UsageTimeRange
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.*
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlin.test.*

class UsageRuntimeTest {
    @Test
    fun noScanCanPassAnIncompletePreparation() = runBlocking {
        val preparing = CompletableDeferred<Unit>()
        val prepared = CompletableDeferred<Unit>()
        var scans = 0
        val runtime = UsageRuntime(
            { preparing.complete(Unit); prepared.await() },
            { scans++; Result.success(DeepUsageStats()) },
            Dispatchers.Unconfined
        )
        try {
            runtime.setAutoRefreshInterval(0)
            runtime.start()
            withTimeout(3.seconds) { preparing.await() }
            val manual = async { runtime.refresh(true) }
            yield()
            assertEquals(0, scans)
            prepared.complete(Unit)
            withTimeout(3.seconds) { manual.await() }
            assertEquals(2, scans)
        } finally {
            prepared.complete(Unit)
            runtime.closeAndJoin()
        }
    }

    @Test
    fun backgroundFailureDoesNotTerminateFutureTicks() = runBlocking {
        val scheduled = Channel<Long>(Channel.UNLIMITED)
        val tick = Channel<Unit>()
        var scans = 0
        val runtime = UsageRuntime({}, {
            scans++
            if (scans == 1) Result.failure(IllegalStateException("read failed")) else Result.success(DeepUsageStats())
        }, Dispatchers.Unconfined, { scheduled.send(it); tick.receive() })
        try {
            runtime.start()
            withTimeout(3.seconds) { scheduled.receive() }
            assertEquals(1, scans)
            tick.send(Unit)
            withTimeout(3.seconds) { scheduled.receive() }
            assertEquals(2, scans)
        } finally {
            runtime.closeAndJoin()
        }
    }

    @Test
    fun startsOnceAfterPreparationAndIntervalChangesDoNotCreateExtraLoops() = runBlocking {
        val events = mutableListOf<String>()
        val scheduled = Channel<Long>(Channel.UNLIMITED)
        val tick = Channel<Unit>()
        val runtime = UsageRuntime(
            { events += "prepare" },
            { events += "scan:$it"; Result.success(DeepUsageStats()) },
            Dispatchers.Unconfined,
            { scheduled.send(it); tick.receive() }
        )
        try {
            assertTrue(events.isEmpty())
            assertEquals(60, runtime.autoRefreshInterval.value)
            runtime.start()
            runtime.start()
            assertEquals(60000L, withTimeout(3.seconds) { scheduled.receive() })
            assertEquals(listOf("prepare", "scan:false"), events)
            tick.send(Unit)
            assertEquals(60000L, withTimeout(3.seconds) { scheduled.receive() })
            assertEquals(listOf("prepare", "scan:false", "scan:false"), events)
            runtime.setAutoRefreshInterval(30)
            assertEquals(30000L, withTimeout(3.seconds) { scheduled.receive() })
            runtime.setAutoRefreshInterval(0)
            assertTrue(tick.trySend(Unit).isFailure)
            assertTrue(scheduled.tryReceive().isFailure)
            runtime.setAutoRefreshInterval(-10)
            assertEquals(0, runtime.autoRefreshInterval.value)
            runtime.closeAndJoin()
            runtime.closeAndJoin()
            runtime.start()
            runtime.setAutoRefreshInterval(10)
            assertEquals(0, runtime.autoRefreshInterval.value)
            assertEquals(3, events.size)
        } finally {
            runtime.closeAndJoin()
        }
    }

    @Test
    fun manualRefreshPreparesOnceWithoutStartingTimerAndRetriesFailedPreparation() = runBlocking {
        var preparations = 0
        val refreshes = mutableListOf<Boolean>()
        val runtime = UsageRuntime(
            { if (++preparations == 1) error("pricing failed") },
            { refreshes += it; Result.success(DeepUsageStats()) },
            Dispatchers.Unconfined,
            { error("Manual refresh must not start timer") }
        )
        try {
            assertEquals("pricing failed", runtime.refresh(true).exceptionOrNull()?.message)
            assertTrue(refreshes.isEmpty())
            assertTrue(runtime.refresh(true).isSuccess)
            assertTrue(runtime.refresh(false).isSuccess)
            assertEquals(2, preparations)
            assertEquals(listOf(true, false), refreshes)
        } finally {
            runtime.closeAndJoin()
        }
    }

    @Test
    fun closingWaitsForInFlightScanCleanupAndRejectsLaterRefresh() = runBlocking<Unit> {
        val entered = CompletableDeferred<Unit>()
        val cleaning = CompletableDeferred<Unit>()
        val releaseCleanup = CompletableDeferred<Unit>()
        val runtime = UsageRuntime({}, {
            entered.complete(Unit)
            try {
                awaitCancellation()
            } finally {
                withContext(NonCancellable) {
                    cleaning.complete(Unit)
                    releaseCleanup.await()
                }
            }
        }, Dispatchers.Unconfined)
        val refresh = async { runtime.refresh(true) }
        try {
            withTimeout(3.seconds) { entered.await() }
            val closing = async { runtime.closeAndJoin() }
            withTimeout(3.seconds) { cleaning.await() }
            assertFalse(closing.isCompleted)
            releaseCleanup.complete(Unit)
            withTimeout(3.seconds) { closing.await() }
            assertFailsWith<CancellationException> { refresh.await() }
            assertFailsWith<CancellationException> { runtime.refresh(true) }
        } finally {
            releaseCleanup.complete(Unit)
            runtime.closeAndJoin()
        }
    }

    @Test
    fun callerCancellationCancelsTheOwnedScan() = runBlocking {
        val entered = CompletableDeferred<Unit>()
        val cancelled = CompletableDeferred<Unit>()
        val runtime = UsageRuntime({}, {
            entered.complete(Unit)
            try { awaitCancellation() } finally { cancelled.complete(Unit) }
        }, Dispatchers.Unconfined)
        try {
            val caller = launch { runtime.refresh(true) }
            withTimeout(3.seconds) { entered.await() }
            caller.cancelAndJoin()
            withTimeout(3.seconds) { cancelled.await() }
        } finally {
            runtime.closeAndJoin()
        }
    }

    @Test
    fun serviceSharesRepositoryAndSavesPricingBeforeRecomputation() = runBlocking {
        val events = mutableListOf<String>()
        val repository = object : UsageRepository {
            override val usageStats = MutableStateFlow(DeepUsageStats())
            override val isRefreshing = MutableStateFlow(false)
            override val isInitialLoading = MutableStateFlow(true)
            override val selectedTimeRange = MutableStateFlow(UsageTimeRange.CALENDAR_TODAY)
            override val customDateRange = MutableStateFlow<CustomDateRange?>(null)
            override val selectedSources = MutableStateFlow(setOf("all"))
            override val selectedModel = MutableStateFlow<String?>("all")
            override suspend fun refresh(force: Boolean) = Result.success(usageStats.value)
            override suspend fun setTimeRange(timeRange: UsageTimeRange, customRange: CustomDateRange?) = Unit
            override suspend fun setSelectedSources(sources: Set<String>) { selectedSources.value = sources }
            override suspend fun setSelectedModel(model: String?) { selectedModel.value = model }
            override suspend fun recomputeStats() { events += "recompute" }
        }
        val runtime = UsageRuntime({ events += "prepare" }, repository::refresh, Dispatchers.Unconfined)
        var saveFailure = false
        val service = DefaultUsageService(repository, runtime) {
            if (saveFailure) error("save failed")
            events += "save:$it"
        }
        try {
            assertSame(repository.usageStats, service.usageStats)
            assertSame(repository.isRefreshing, service.isRefreshing)
            assertSame(repository.isInitialLoading, service.isInitialLoading)
            assertSame(repository.selectedTimeRange, service.selectedTimeRange)
            assertSame(repository.customDateRange, service.customDateRange)
            assertSame(repository.selectedSources, service.selectedSources)
            assertSame(repository.selectedModel, service.selectedModel)
            assertSame(runtime.autoRefreshInterval, service.autoRefreshInterval)
            service.updateCustomPricingPath("prices.json")
            assertEquals(listOf("prepare", "save:prices.json", "recompute"), events)
            saveFailure = true
            assertFailsWith<IllegalStateException> { service.updateCustomPricingPath(null) }
            assertEquals(3, events.size)
            service.setSelectedModel("test")
            assertEquals("test", repository.selectedModel.value)
            service.setAutoRefreshInterval(0)
            assertEquals(0, runtime.autoRefreshInterval.value)
        } finally {
            runtime.closeAndJoin()
        }
    }
}
