package com.yuzhiqiang.antigravity.data.activity

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.contracts.port.FakeLiveActivityBuffer
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.withTimeout
import java.io.File
import java.nio.file.Files
import kotlin.test.*

class ActivityRepositoryTest {

    private lateinit var tempDir: File
    private lateinit var repository: DefaultActivityRepository
    private lateinit var liveBuffer: FakeLiveActivityBuffer
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    @BeforeTest
    fun setUp() {
        tempDir = Files.createTempDirectory("activity-repo-test-").toFile()
        val dbDir = File(tempDir, "db").apply { mkdirs() }
        liveBuffer = FakeLiveActivityBuffer()
        repository = DefaultActivityRepository(scope = scope, dataDir = dbDir, liveActivityBuffer = liveBuffer)
        repository.initialize()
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
    fun disablingPersistenceStopsNewWritesAndCanBeReenabled() = runBlocking {
        fun log(id: String) = ActivityLog(id = id, method = "GET", path = "/test", timestamp = System.currentTimeMillis())
        repository.recordLog(log("accepted"))
        repository.configurePersistence(enabled = false, retentionDays = 7)
        repository.recordLog(log("disabled"))
        liveBuffer.emitLog(log("disabled-sink"))
        repository.flush()
        assertEquals(listOf("accepted"), repository.getLogsPage(1, 100).map { it.id })
        repository.configurePersistence(enabled = true, retentionDays = 7)
        repository.recordLog(log("reenabled"))
        repository.flush()
        assertEquals(setOf("accepted", "reenabled"), repository.getLogsPage(1, 100).map { it.id }.toSet())
    }

    @Test
    fun shorterRetentionPrunesExistingRecordsImmediately() = runBlocking {
        repository.recordLog(ActivityLog(id = "expired", method = "GET", path = "/test",
            timestamp = System.currentTimeMillis() - 2 * 86_400_000L))
        repository.flush()
        assertEquals(1, repository.getLogsPage(1, 10).size)
        repository.configurePersistence(enabled = true, retentionDays = 1)
        assertTrue(repository.getLogsPage(1, 10).isEmpty())
    }

    @Test
    fun periodicPruningAndCloseReleaseOnlyRepositoryJobs() = runBlocking {
        repository.close()
        liveBuffer = FakeLiveActivityBuffer()
        repository = DefaultActivityRepository(scope = scope, dataDir = File(tempDir, "periodic"), pruneIntervalMs = 25, liveActivityBuffer = liveBuffer)
        repository.configurePersistence(enabled = true, retentionDays = 1)
        repository.recordLog(ActivityLog(id = "expired", method = "GET", path = "/test",
            timestamp = System.currentTimeMillis() - 2 * 86_400_000L))
        repository.flush()
        withTimeout(3.seconds) {
            while (repository.getLogsPage(1, 10).isNotEmpty()) delay(25.milliseconds)
        }
        assertTrue(scope.coroutineContext[Job]!!.children.any())
        repository.close()
        assertTrue(scope.coroutineContext[Job]!!.isActive)
        assertFalse(scope.coroutineContext[Job]!!.children.any())
        assertFailsWith<IllegalStateException> { repository.configurePersistence(true, 7) }
        Unit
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
        liveBuffer.preload(listOf(log))

        // 等待 300ms 防抖更新
        var waited = 0
        while (repository.proxySummaryMetrics.value.totalRequests != 1 && waited < 2000) {
            delay(50.milliseconds)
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
            delay(50.milliseconds)
            waited += 50
        }
        assertEquals(0, repository.proxySummaryMetrics.value.totalRequests)
    }

    @Test
    fun flushImmediatelyRefreshesProxySummaryMetrics() = runBlocking {
        val log = ActivityLog(
            id = "flush-test-log",
            method = "POST",
            path = "/v1/chat/completions",
            statusCode = 200,
            durationMs = 120L
        )
        liveBuffer.emitLog(log)
        // 显式触发 flush，应立即刷新 metrics，无需等待 300ms
        repository.flush()
        val metrics = repository.proxySummaryMetrics.value
        assertEquals(1, metrics.totalRequests)
        assertEquals("120 ms", metrics.avgLatencyText)
    }
}
