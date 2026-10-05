package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityService
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.ProxySummaryMetrics
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import kotlin.test.*

class PerformanceAuditAdversarialTest {

    private fun log(id: Int, path: String = "/api/v1/chat") = ActivityLog(
        id = id.toString(),
        timestamp = 1000L + id,
        method = "POST",
        path = path,
        statusCode = 200,
        durationMs = 10
    )

    private class TestActivityService : ActivityService {
        override val config = MutableStateFlow(AppConfig())
        override val officialModels = MutableStateFlow<List<OfficialCatalogModel>>(emptyList())
        override val liveLogCapacity = 50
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

        override suspend fun setAutoScroll(enabled: Boolean) {
            config.value = config.value.copy(activityAutoScroll = enabled)
        }
        override fun togglePrivacyMode() { isPrivacyMode.value = !isPrivacyMode.value }
        override fun setPrivacyMode(enabled: Boolean) { isPrivacyMode.value = enabled }
        override suspend fun getLogsPage(page: Int, pageSize: Int): List<ActivityLog> = emptyList()
        override suspend fun clearAll() {
            liveLogs.value = emptyList()
            totalCount.value = 0
        }
        override suspend fun flush() = Unit
        override suspend fun getDatabaseFileSizeFormatted() = "0 B"
        override suspend fun configurePersistence(enabled: Boolean, retentionDays: Int) = Unit
        override suspend fun preloadInitialLogs(pageSize: Int) = Unit
    }

    // =========================================================================
    // Area 1: sample(100L) on service.liveLogs
    // =========================================================================

    @Test
    fun sample100L_withInitialValue_providesImmediateSnapshotAtT0() = runBlocking {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        try {
            val service = TestActivityService()
            // Upstream ALREADY has 5 logs
            val existingLogs = (1..5).map { log(it) }
            service.liveLogs.value = existingLogs
            service.totalCount.value = 5

            val delegate = ActivityDelegate(scope, service)

            // Empirically check value immediately at t=0
            val immediateValue = delegate.activityLogs.value
            assertEquals(5, immediateValue.size, "Initial value at t=0 immediately provides existing logs snapshot")

            // Wait 150ms for sample window to tick
            val sampledValue = withTimeout(2.seconds) {
                delegate.activityLogs.first { it.isNotEmpty() }
            }
            assertEquals(5, sampledValue.size, "After sample(100L) ticks, activityLogs emits the 5 logs")
        } finally {
            scope.cancel()
        }
    }

    @Test
    fun sample100L_doesNotDropLastLogCompletion_eventuallyEmitsFinalState() = runBlocking {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        try {
            val service = TestActivityService()
            val delegate = ActivityDelegate(scope, service)

            // Emit a rapid burst of 20 logs in <50ms
            for (i in 1..20) {
                service.liveLogs.value = (1..i).reversed().map { log(it) }
                service.totalCount.value = i
                delay(2.milliseconds) // 2ms interval (simulating high throughput burst)
            }

            // Upstream now stops (e.g., request ended, 20th log is the final completion)
            val lastEmittedId = service.liveLogs.value.first().id
            assertEquals("20", lastEmittedId)

            // Verify that sample(100L) does NOT drop the 20th log completion
            val finalEmitted = withTimeout(2.seconds) {
                delegate.activityLogs.first { it.firstOrNull()?.id == "20" }
            }
            assertEquals("20", finalEmitted.first().id)
            assertEquals(20, finalEmitted.size)
        } finally {
            scope.cancel()
        }
    }

}
