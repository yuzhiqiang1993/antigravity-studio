package com.yuzhiqiang.antigravity.data.activity

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ProxySummaryMetrics
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.activity.db.ActivityDatabaseManager
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.runBlocking
import java.io.File
import java.nio.file.Files
import kotlin.test.*

class ActivityRepositoryTest {

    private lateinit var tempDir: File
    private lateinit var repository: DefaultActivityRepository
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    @BeforeTest
    fun setUp() {
        tempDir = Files.createTempDirectory("activity-repo-test-").toFile()
        val dbDir = File(tempDir, "db").apply { mkdirs() }
        ActivityRecorder.clear()
        ActivityDatabaseManager.initialize(dataDir = dbDir, retentionDays = 7)
        repository = DefaultActivityRepository(scope = scope)
    }

    @AfterTest
    fun tearDown() {
        runBlocking {
            repository.close()
        }
        scope.cancel()
        tempDir.deleteRecursively()
    }

    @Test
    fun testPrivacyModeToggle() {
        assertFalse(repository.isPrivacyMode.value)
        repository.togglePrivacyMode()
        assertTrue(repository.isPrivacyMode.value)
        repository.setPrivacyMode(false)
        assertFalse(repository.isPrivacyMode.value)
    }

    @Test
    fun testRecordAndGetLogsPage() = runBlocking {
        val now = System.currentTimeMillis()
        val log1 = ActivityLog(
            id = "repo-log-1",
            timestamp = now,
            method = "POST",
            path = "/v1/chat/completions",
            statusCode = 200,
            durationMs = 150L
        )
        val log2 = ActivityLog(
            id = "repo-log-2",
            timestamp = now + 1000L,
            method = "POST",
            path = "/v1/chat/completions",
            statusCode = 500,
            durationMs = 250L
        )
        repository.recordLog(log1)
        repository.recordLog(log2)
        repository.flush()

        val paged = repository.getLogsPage(1, 10)
        assertEquals(2, paged.size)
        // Descending order by timestamp
        assertEquals("repo-log-2", paged[0].id)
        assertEquals("repo-log-1", paged[1].id)
    }

    @Test
    fun testClearAllFlushesAndClears() = runBlocking {
        val log = ActivityLog(
            id = "repo-log-clear",
            timestamp = System.currentTimeMillis(),
            method = "GET",
            path = "/test",
            statusCode = 200,
            durationMs = 50L
        )
        repository.recordLog(log)
        repository.clearAll()

        val paged = repository.getLogsPage(1, 10)
        assertTrue(paged.isEmpty())
        assertTrue(repository.liveLogs.value.isEmpty())
    }

    @Test
    fun testDatabaseFileSizeFormatted() = runBlocking {
        val sizeFormatted = repository.getDatabaseFileSizeFormatted()
        assertNotNull(sizeFormatted)
        assertTrue(sizeFormatted.isNotEmpty())
    }

    @Test
    fun testProxySummaryMetricsAggregation() = runBlocking {
        assertEquals(0, repository.proxySummaryMetrics.value.totalRequests)
        assertEquals("100%", repository.proxySummaryMetrics.value.successRateText)

        val log = ActivityLog(
            id = "log-metric-1",
            timestamp = System.currentTimeMillis(),
            method = "POST",
            path = "/v1/chat/completions",
            statusCode = 200,
            durationMs = 200L
        )
        ActivityRecorder.preloadLogs(listOf(log))

        // 等待 300ms 防抖更新
        var waited = 0
        while (repository.proxySummaryMetrics.value.totalRequests != 1 && waited < 2000) {
            kotlinx.coroutines.delay(50)
            waited += 50
        }
        val metrics = repository.proxySummaryMetrics.value
        assertEquals(1, metrics.totalRequests)
        assertEquals("100%", metrics.successRateText)
        assertEquals("200 ms", metrics.avgLatencyText)

        // 清空验证
        repository.clearAll()
        waited = 0
        while (repository.proxySummaryMetrics.value.totalRequests != 0 && waited < 2000) {
            kotlinx.coroutines.delay(50)
            waited += 50
        }
        assertEquals(0, repository.proxySummaryMetrics.value.totalRequests)
    }
}
