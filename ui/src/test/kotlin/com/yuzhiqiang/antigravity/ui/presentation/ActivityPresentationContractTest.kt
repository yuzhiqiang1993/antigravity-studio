package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityService
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.ProxySummaryMetrics
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import kotlin.test.*

class ActivityPresentationContractTest {
    private suspend fun withPage(test: suspend (FakeActivityService, ActivityViewModel) -> Unit) {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        val service = FakeActivityService()
        try {
            test(service, ActivityViewModel(service, scope))
        } finally {
            scope.coroutineContext[Job]!!.cancelAndJoin()
            UiEventBus.dismissNotice()
        }
    }

    @Test
    fun pageSharesInjectedStreamsAndWritesThroughContract() = runBlocking {
        withPage { service, page ->
            assertSame(service.config, page.config)
            assertSame(service.officialModels, page.officialModels)
            assertSame(service.proxySummaryMetrics, page.proxySummaryMetrics)
            assertSame(service.isPrivacyMode, page.isPrivacyMode)
            service.officialModels.value = listOf(OfficialCatalogModel("test-model", displayName = "Test"))
            assertEquals("test-model", page.officialModels.value.single().catalogModelId)
            page.togglePrivacyMode()
            assertTrue(service.isPrivacyMode.value)
            page.setAutoScroll(false).join()
            assertFalse(page.config.value.activityAutoScroll)
        }
    }

    @Test
    fun pagingUsesContractCapacityAndMergesLiveUpdatesWithoutDuplicates() = runBlocking {
        withPage { service, page ->
            // The fake holds only two live records, not the engine's current cache size.
            service.history = (6 downTo 1).map { log(it) }
            service.liveLogs.value = service.history.take(service.liveLogCapacity)
            service.totalCount.value = 6
            page.setPageSize(4)
            val first = withTimeout(3.seconds) { page.activityLogs.first { it.size == 4 } }
            assertEquals(listOf("6", "5", "4", "3"), first.map { it.id })
            service.liveLogs.value = listOf(log(7), log(6))
            val updated = withTimeout(3.seconds) { page.activityLogs.first { it.firstOrNull()?.id == "7" } }
            assertEquals(listOf("7", "6", "5", "4"), updated.map { it.id })
            page.setPage(2)
            val second = withTimeout(3.seconds) { page.activityLogs.first { it.map(ActivityLog::id) == listOf("2", "1") } }
            assertEquals(2, second.size)
            page.clearLogs()
            withTimeout(3.seconds) { service.totalCount.first { it == 0 } }
            withTimeout(3.seconds) { page.activityLogs.first { it.isEmpty() } }
        }
    }

    @Test
    fun settingCommandsStayOrderedAcrossSuspendingServiceCalls() = runBlocking {
        withPage { service, page ->
            val entered = CompletableDeferred<Unit>()
            val release = CompletableDeferred<Unit>()
            service.beforeWrite = { enabled ->
                if (enabled) {
                    entered.complete(Unit)
                    release.await()
                }
            }
            val first = page.setAutoScroll(true)
            withTimeout(3.seconds) { entered.await() }
            val second = page.setAutoScroll(false)
            assertTrue(service.writes.isEmpty())
            release.complete(Unit)
            withTimeout(3.seconds) { joinAll(first, second) }
            assertEquals(listOf(true, false), service.writes)
            assertFalse(page.config.value.activityAutoScroll)
        }
    }

    @Test
    fun failedSettingDoesNotChangeStateAndCancellationIsNotAnErrorNotice() = runBlocking {
        withPage { service, page ->
            val original = page.config.value
            service.beforeWrite = { error("save failed") }
            page.setAutoScroll(!original.activityAutoScroll).join()
            assertEquals(original, page.config.value)
            assertEquals("save failed", UiEventBus.notice.value?.message)
            assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
            UiEventBus.dismissNotice()
            service.beforeWrite = { throw CancellationException("cancelled") }
            val job = page.setAutoScroll(!original.activityAutoScroll)
            job.join()
            assertTrue(job.isCancelled)
            assertNull(UiEventBus.notice.value)
            assertEquals(original, page.config.value)
        }
    }

    @Test
    fun costsRefreshWhenPricesChangeWithoutANewRequest() = runBlocking {
        withPage { service, page ->
            service.liveLogs.value = listOf(log(1))
            val old = withTimeout(3.seconds) { page.activityCosts.first { it["1"]?.costUsd == 1.0 } }
            assertEquals(1.0, old["1"]?.costUsd)
            service.pricingRevisions.value = 2L
            val updated = withTimeout(3.seconds) { page.activityCosts.first { it["1"]?.costUsd == 2.0 } }
            assertEquals(2.0, updated["1"]?.costUsd)
            service.liveLogs.value = emptyList()
            withTimeout(3.seconds) { page.activityCosts.first { it.isEmpty() } }
        }
    }

    private fun log(id: Int) = ActivityLog(
        id = id.toString(), timestamp = id.toLong(), method = "POST", path = "/test",
        statusCode = 200, durationMs = 1
    )

    private class FakeActivityService : ActivityService {
        override val pricingRevisions = MutableStateFlow(1L)
        override suspend fun estimateCosts(logs: List<ActivityLog>) = logs.associate {
            it.id to com.yuzhiqiang.antigravity.domain.model.ActivityCostEstimate(pricingRevisions.value.toDouble())
        }
        override val config = MutableStateFlow(AppConfig())
        override val officialModels = MutableStateFlow<List<OfficialCatalogModel>>(emptyList())
        override val liveLogCapacity = 2
        override val liveLogs = MutableStateFlow<List<ActivityLog>>(emptyList())
        override val requestLogs = liveLogs
        override val executionStates = MutableStateFlow<Map<String, com.yuzhiqiang.antigravity.domain.model.ActivityExecutionState>>(emptyMap())
        override val totalCount = MutableStateFlow(0)
        override val proxySummaryMetrics = MutableStateFlow(ProxySummaryMetrics())
        override val isPrivacyMode = MutableStateFlow(false)
        override val activeServingAccountIds = MutableStateFlow<Set<String>>(emptySet())
        override val activeSessionIds = MutableStateFlow<Set<String>>(emptySet())
        override val uncertainSessionAccounts = MutableStateFlow<Map<String, Set<String>>>(emptyMap())
        override val accountLastActiveTime = MutableStateFlow<Map<String, Long>>(emptyMap())
        override val activeAccountStartTimes = MutableStateFlow<Map<String, Long>>(emptyMap())
        var history: List<ActivityLog> = emptyList()
        val writes = mutableListOf<Boolean>()
        var beforeWrite: suspend (Boolean) -> Unit = {}

        override suspend fun setAutoScroll(enabled: Boolean) {
            beforeWrite(enabled)
            writes += enabled
            config.value = config.value.copy(activityAutoScroll = enabled)
        }

        override fun togglePrivacyMode() = setPrivacyMode(!isPrivacyMode.value)
        override fun setPrivacyMode(enabled: Boolean) { isPrivacyMode.value = enabled }
        override suspend fun getLogsPage(page: Int, pageSize: Int) = history.drop((page - 1) * pageSize).take(pageSize)
        override suspend fun clearAll() {
            history = emptyList()
            liveLogs.value = emptyList()
            totalCount.value = 0
        }
        override suspend fun flush() = Unit
        override suspend fun getDatabaseFileSizeFormatted() = "0 B"
        override suspend fun configurePersistence(enabled: Boolean, retentionDays: Int) = Unit
        override suspend fun preloadInitialLogs(pageSize: Int) = Unit
    }
}
