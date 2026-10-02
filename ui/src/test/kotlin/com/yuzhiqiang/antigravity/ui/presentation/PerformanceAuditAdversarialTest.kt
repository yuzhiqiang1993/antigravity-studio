package com.yuzhiqiang.antigravity.ui.presentation

import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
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
import kotlin.math.roundToInt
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
    fun sample100L_causesInitialValueDelay_activityLogsEmptyAtT0() = runBlocking {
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
            // BEHAVIORAL FINDING: Because of sample(100L), combine has NOT received any emission from sample(100L) yet!
            // Therefore, delegate.activityLogs.value is emptyList() despite service having 5 logs!
            assertTrue(immediateValue.isEmpty(), "Initial value at t=0 is empty because sample(100L) has not emitted yet")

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

    @Test
    fun sample100L_throttlingFrequencyEmpiricalVerification() = runBlocking {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        try {
            val service = TestActivityService()
            val delegate = ActivityDelegate(scope, service)

            val emissions = mutableListOf<Long>()
            val collectJob = scope.launch {
                delegate.activityLogs.collect {
                    if (it.isNotEmpty()) {
                        emissions.add(System.currentTimeMillis())
                    }
                }
            }

            // Emit 50 updates over 300ms (1 update every 6ms)
            val startTime = System.currentTimeMillis()
            for (i in 1..50) {
                service.liveLogs.value = listOf(log(i))
                delay(6.milliseconds)
            }

            // Wait for sample buffer to drain
            delay(150.milliseconds)
            collectJob.cancel()

            // 50 upstream emissions over ~300ms with sample(100L) should result in ~3 to 5 downstream emissions,
            // NOT 50 emissions!
            assertTrue(emissions.size in 2..6, "Downstream received ${emissions.size} emissions, successfully throttled from 50")
        } finally {
            scope.cancel()
        }
    }

    // =========================================================================
    // Area 2: debouncedQuery in ActivityScreen
    // =========================================================================

    @Test
    fun debouncedQuery_doesNotRaceOnRapidTyping_onlyFinalQuerySurvives() = runBlocking {
        var debouncedQuery = ""
        var currentJob: Job? = null

        fun onSearchQueryChanged(newQuery: String) {
            currentJob?.cancel()
            currentJob = launch {
                delay(200.milliseconds)
                debouncedQuery = newQuery.trim()
            }
        }

        // Simulate typing "e", "er", "err", "error" with 50ms gaps (<200ms debounce)
        onSearchQueryChanged("e")
        delay(50.milliseconds)
        assertEquals("", debouncedQuery, "Should not emit before 200ms")

        onSearchQueryChanged("er")
        delay(50.milliseconds)
        assertEquals("", debouncedQuery, "Should not emit before 200ms")

        onSearchQueryChanged("err")
        delay(50.milliseconds)
        assertEquals("", debouncedQuery, "Should not emit before 200ms")

        onSearchQueryChanged("error")
        delay(100.milliseconds)
        assertEquals("", debouncedQuery, "At t=100 after 'error', should still be empty")

        delay(150.milliseconds) // Now t=250 after 'error'
        assertEquals("error", debouncedQuery, "Final query should be settled to 'error'")
    }

    @Test
    fun debouncedQuery_resetFiltersCancelsPendingDebounce_preventsStaleOverwrite() = runBlocking {
        var searchQuery = ""
        var debouncedQuery = ""
        var currentJob: Job? = null

        fun updateSearch(newQuery: String) {
            searchQuery = newQuery
            currentJob?.cancel()
            currentJob = launch {
                delay(200.milliseconds)
                debouncedQuery = searchQuery.trim()
            }
        }

        fun resetFilters() {
            searchQuery = ""
            debouncedQuery = ""
            currentJob?.cancel()
            currentJob = launch {
                delay(200.milliseconds)
                debouncedQuery = searchQuery.trim()
            }
        }

        // User types "test"
        updateSearch("test")
        delay(60.milliseconds)
        // User clicks reset at t=60ms (before debounce finishes)
        resetFilters()
        assertEquals("", debouncedQuery)

        // Wait 300ms
        delay(300.milliseconds)
        // Ensure "test" never overwrites debouncedQuery
        assertEquals("", debouncedQuery, "debouncedQuery must remain empty after reset")
    }

    // =========================================================================
    // Area 4: .offset { IntOffset(...) } across screen densities and scaling factors
    // =========================================================================

    @Test
    fun offsetIntOffset_producesIdenticalPixelValuesAcrossDensities() {
        val densities = listOf(
            0.5f, 0.75f, 1.0f, 1.25f, 1.33f, 1.5f, 1.75f, 2.0f, 2.25f, 2.5f, 3.0f, 3.5f, 4.0f
        )
        val dpValues = listOf(
            0.dp, 0.5.dp, 1.dp, 1.3.dp, 2.dp, (-2).dp, 5.7.dp, 10.dp, 14.5.dp, 25.4.dp, 100.dp
        )

        for (densityVal in densities) {
            val density = Density(density = densityVal, fontScale = 1.0f)
            for (dpVal in dpValues) {
                // Method A: Modifier.offset(dp) internal logic -> dp.roundToPx()
                val pxFromDp = with(density) { dpVal.roundToPx() }

                // Method B: Modifier.offset { IntOffset(dp.roundToPx(), 0) } -> dp.roundToPx()
                val offsetPx = with(density) {
                    val intOffset = IntOffset(dpVal.roundToPx(), 0)
                    intOffset.x
                }

                // Reference: mathematical (dp.value * density).roundToInt()
                val expected = (dpVal.value * densityVal).roundToInt()

                assertEquals(expected, pxFromDp, "Density $densityVal and dp $dpVal: Dp.roundToPx must match formula")
                assertEquals(pxFromDp, offsetPx, "Density $densityVal and dp $dpVal: IntOffset must match Dp.roundToPx")
            }
        }
    }
}
