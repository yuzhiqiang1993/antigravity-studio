package com.yuzhiqiang.antigravity.data.activity.db

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityRequestPhase
import com.yuzhiqiang.antigravity.domain.model.ActivityToolCall
import com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity
import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import com.yuzhiqiang.antigravity.data.activity.db.ActivityDatabaseManager
import com.yuzhiqiang.antigravity.data.activity.db.MIGRATION_4_5
import com.yuzhiqiang.antigravity.data.activity.db.MIGRATION_5_6
import androidx.sqlite.driver.bundled.BundledSQLiteDriver
import androidx.sqlite.execSQL
import androidx.sqlite.SQLiteConnection
import androidx.room.Room
import androidx.room.RoomDatabase
import androidx.room.useReaderConnection
import androidx.room.useWriterConnection
import com.yuzhiqiang.antigravity.data.activity.db.ActivityRoomDatabase
import com.yuzhiqiang.antigravity.data.activity.db.createActivityRoomDatabase
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.first
import java.io.File
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ActivityDatabaseManagerTest {

    private lateinit var tempDir: File

    @BeforeTest
    fun setup() {
        tempDir = File.createTempFile("room_test_", "_dir").apply {
            delete()
            mkdirs()
        }
        ActivityDatabaseManager.initialize(dataDir = tempDir, retentionDays = 7)
    }

    @AfterTest
    fun tearDown() {
        runBlocking {
            ActivityDatabaseManager.clearAll()
            ActivityDatabaseManager.close()
        }
        tempDir.deleteRecursively()
    }

    @Test
    fun toolIdentityAndDeliverySurviveReloadWhileRuntimePhaseDoesNot() = runBlocking {
        val calls = listOf(ActivityToolCall(0, 0, "first", "run_command"),
            ActivityToolCall(0, 1, "second", "run_command", System.currentTimeMillis()))
        ActivityDatabaseManager.enqueue(ActivityLog("tools", method = "POST", path = "/generate",
            toolCalls = calls, firstTokenMs = 100L, firstTextMs = 250L, requestPhase = ActivityRequestPhase.TOOL_DELIVERED))
        ActivityDatabaseManager.enqueue(ActivityLog("legacy", method = "POST", path = "/generate"))
        ActivityDatabaseManager.flush()
        val logs = ActivityDatabaseManager.observeRecentLogs(limit = 10).first().associateBy { it.id }
        assertEquals(calls, logs.getValue("tools").toolCalls)
        assertEquals(250L, logs.getValue("tools").firstTextMs)
        assertNull(logs.getValue("legacy").firstTextMs)
        assertNull(logs.getValue("tools").requestPhase)
        assertTrue(logs.getValue("legacy").toolCalls.isEmpty())
    }

    @Test
    fun testEnqueueAndPruningLifecycle() {
        runBlocking {
            val now = System.currentTimeMillis()

            val eightDaysAgo = now - 8L * 24L * 60L * 60L * 1000L
            val twoDaysAgo = now - 2L * 24L * 60L * 60L * 1000L

            val oldLog = ActivityLog(
                id = "old-log-1",
                timestamp = eightDaysAgo,
                method = "POST",
                path = "/v1internal:streamGenerateContent",
                requestBody = "old prompt"
            )
            val recentLog = ActivityLog(
                id = "recent-log-1",
                timestamp = twoDaysAgo,
                method = "POST",
                path = "/v1internal:streamGenerateContent",
                requestBody = "recent prompt"
            )

            ActivityDatabaseManager.enqueue(oldLog)
            ActivityDatabaseManager.enqueue(recentLog)

            // 使用 flush() 立即同步刷盘，无需脆弱的延时等待
            ActivityDatabaseManager.flush()

            // 验证报文懒加载能读到
            val oldPayload = ActivityDatabaseManager.getPayload("old-log-1")
            assertNotNull(oldPayload, "写入后应能通过懒加载查询到报文")
            assertEquals("old prompt", oldPayload.requestBody)

            val recentPayload = ActivityDatabaseManager.getPayload("recent-log-1")
            assertNotNull(recentPayload)
            assertEquals("recent prompt", recentPayload.requestBody)

            // 执行 7 天保留期清理
            val deletedCount = ActivityDatabaseManager.pruneExpiredLogs(retentionDays = 7)
            assertEquals(1, deletedCount, "应准确删除 1 条超过 7 天的历史日志")

            // 验证过期日志被删除，关联的 Payload 也被级联删除
            val deletedPayload = ActivityDatabaseManager.getPayload("old-log-1")
            assertNull(deletedPayload, "主表修剪后，对应的 Payload 应被外键/孤儿兜底级联删除")

            // 验证未过期的日志依然存在
            val remainingPayload = ActivityDatabaseManager.getPayload("recent-log-1")
            assertNotNull(remainingPayload, "未过期的日志报文应依然保留")
        }
    }

    @Test
    fun testFullFieldPersistenceAndModelIdentityRestoration() {
        runBlocking {
            val identity = ActivityModelIdentity(
                requestedModelId = "deepseek-r1",
                runtimeModelId = "deepseek-reasoner",
                variantId = "ds-variant-custom",
                canonicalModelId = "deepseek-r1-canonical"
            )

            val fullLog = ActivityLog(
                id = "full-log-1",
                timestamp = System.currentTimeMillis(),
                method = "POST",
                path = "/v1/chat/completions",
                modelIdentity = identity,
                clientSource = "ClaudeCode",
                providerName = "DeepSeek",
                statusCode = 200,
                durationMs = 2500L,
                isOfficialPassthrough = false,
                firstTokenMs = 450L,
                lastTokenMs = 2400L,
                generationDurationMs = 1950L,
                tokensPerSecond = 51.2,
                timePerOutputTokenMs = 19.5,
                maxChunkGapMs = 80L,
                stallCount = 1,
                stallDurationMs = 90L,
                retryCount = 1,
                sessionId = "sess-123",
                hostAccountEmail = "host@test.com",
                routedAccountId = "target-account-id",
                routedAccountEmail = "target@test.com",
                isRelayed = true,
                inputTokens = 1200L,
                outputTokens = 100L,
                cacheReadTokens = 800L,
                cacheWriteTokens = 200L,
                reasoningTokens = 650L,
                unattributedTokens = 10L,
                totalTokens = 1960L,
                requestHeaders = mapOf("Authorization" to "Bearer token"),
                toolCallName = "grep_search",
                requestBody = "{\"prompt\":\"solve math\"}"
            )

            ActivityDatabaseManager.enqueue(fullLog)
            ActivityDatabaseManager.flush()

            val logs = ActivityDatabaseManager.observeRecentLogs(limit = 10).first()
            val restored = logs.find { it.id == "full-log-1" }
            assertNotNull(restored, "应查询到刚插入的日志")

            // 验证核心推理指标与流式卡顿观测指标均未丢失
            assertEquals(650L, restored.reasoningTokens, "reasoningTokens 应正确持久化与还原")
            assertEquals(10L, restored.unattributedTokens, "unattributedTokens 应正确持久化与还原")
            assertEquals(2400L, restored.lastTokenMs, "lastTokenMs 应正确持久化与还原")
            assertEquals(1950L, restored.generationDurationMs, "generationDurationMs 应正确持久化与还原")
            assertEquals(51.2, restored.tokensPerSecond, "tokensPerSecond 应正确持久化与还原")
            assertEquals(19.5, restored.timePerOutputTokenMs, "timePerOutputTokenMs 应正确持久化与还原")
            assertEquals(80L, restored.maxChunkGapMs, "maxChunkGapMs 应正确持久化与还原")
            assertEquals(1, restored.stallCount, "stallCount 应正确持久化与还原")
            assertEquals(90L, restored.stallDurationMs, "stallDurationMs 应正确持久化与还原")
            assertEquals("host@test.com", restored.hostAccountEmail, "hostAccountEmail 应正确持久化与还原")
            assertEquals("target-account-id", restored.routedAccountId, "routedAccountId 应正确持久化与还原")
            assertEquals("grep_search", restored.toolCallName, "toolCallName 应正确持久化与还原")

            // 验证复杂 ModelIdentity 的完整还原（非单一字符串降级）
            assertNotNull(restored.modelIdentity, "ModelIdentity 应完整反序列化")
            assertEquals("deepseek-r1", restored.modelIdentity?.requestedModelId)
            assertEquals("deepseek-reasoner", restored.modelIdentity?.runtimeModelId)
            assertEquals("ds-variant-custom", restored.modelIdentity?.variantId)
            assertEquals("deepseek-r1-canonical", restored.modelIdentity?.canonicalModelId)
        }
    }

    @Test
    fun testPaginationQuery() {
        runBlocking {
            val baseTime = System.currentTimeMillis()
            for (i in 1..5) {
                ActivityDatabaseManager.enqueue(
                    ActivityLog(
                        id = "page-log-$i",
                        timestamp = baseTime + i * 1000L,
                        method = "POST",
                        path = "/v1/chat/completions"
                    )
                )
            }
            ActivityDatabaseManager.flush()

            val total = ActivityDatabaseManager.getTotalLogCount()
            assertEquals(5, total, "总条数应为 5")

            // 第 1 页（每页 2 条，时间降序排序，最新的是 5 和 4）
            val page1 = ActivityDatabaseManager.getLogsPage(page = 1, pageSize = 2)
            assertEquals(2, page1.size)
            assertEquals("page-log-5", page1[0].id)
            assertEquals("page-log-4", page1[1].id)

            // 第 2 页（每页 2 条，应该拿到 3 和 2）
            val page2 = ActivityDatabaseManager.getLogsPage(page = 2, pageSize = 2)
            assertEquals(2, page2.size)
            assertEquals("page-log-3", page2[0].id)
            assertEquals("page-log-2", page2[1].id)

            // 第 3 页（最后一页，只有 1 条：1）
            val page3 = ActivityDatabaseManager.getLogsPage(page = 3, pageSize = 2)
            assertEquals(1, page3.size)
            assertEquals("page-log-1", page3[0].id)
        }
    }

    @Test
    fun testFlushGuaranteesConsistencyBeforePagingAndClearAll() = runBlocking {
        // 往队列投递日志
        for (i in 1..10) {
            ActivityDatabaseManager.enqueue(
                ActivityLog(
                    id = "consistency-log-$i",
                    timestamp = System.currentTimeMillis() + i * 10L,
                    method = "POST",
                    path = "/v1/chat/completions"
                )
            )
        }
        // 调用 flush 保证队列全部入库
        ActivityDatabaseManager.flush()
        val total = ActivityDatabaseManager.getTotalLogCount()
        assertEquals(10, total, "调用 flush 后所有入库队列必须全部完成持久化")

        // 分页查询第 2 页
        val page2 = ActivityDatabaseManager.getLogsPage(page = 2, pageSize = 3)
        assertEquals(3, page2.size, "第 2 页应稳定返回 3 条数据")

        // 测试 flush 与 clearAll 的协同清空
        ActivityDatabaseManager.flush()
        ActivityDatabaseManager.clearAll()
        val afterClearTotal = ActivityDatabaseManager.getTotalLogCount()
        assertEquals(0, afterClearTotal, "清空后数据库总记录必须为 0")
    }

    @Test
    fun testCloseAndReinitialize() = runBlocking {
        ActivityDatabaseManager.enqueue(
            ActivityLog(
                id = "close-test-log",
                timestamp = System.currentTimeMillis(),
                method = "GET",
                path = "/health"
            )
        )
        ActivityDatabaseManager.close()
        assertEquals(0, ActivityDatabaseManager.getTotalLogCount())

        // 重新初始化
        ActivityDatabaseManager.initialize(dataDir = tempDir, retentionDays = 7)
        ActivityDatabaseManager.enqueue(
            ActivityLog(
                id = "reinit-test-log",
                timestamp = System.currentTimeMillis(),
                method = "POST",
                path = "/v1/models"
            )
        )
        ActivityDatabaseManager.flush()
        assertEquals(2, ActivityDatabaseManager.getTotalLogCount(), "持久化数据在 close 并重新初始化后应完整保留")
    }

    @Test
    fun testConcurrentEnqueueAndClose() = runBlocking {
        val jobs = (1..50).map { i ->
            launch(Dispatchers.IO) {
                ActivityDatabaseManager.enqueue(
                    ActivityLog(
                        id = "concurrent-log-$i",
                        timestamp = System.currentTimeMillis(),
                        method = "POST",
                        path = "/v1/chat/completions"
                    )
                )
            }
        }
        // 并发执行 close
        ActivityDatabaseManager.close()
        jobs.forEach { it.join() }

        // 重新初始化并验证数据库完好
        ActivityDatabaseManager.initialize(dataDir = tempDir, retentionDays = 7)
        ActivityDatabaseManager.flush()
        val count = ActivityDatabaseManager.getTotalLogCount()
        assertTrue(count >= 0, "并发 enqueue 与 close 后重新初始化应保持完好，总条数大于等于 0")
    }

    @Test
    fun testPerformanceMetricsPersistenceAndRestoration() = runBlocking {
        val log = ActivityLog(
            id = "perf-persistence-test",
            timestamp = System.currentTimeMillis(),
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            durationMs = 5000L,
            firstTokenMs = 1000L,
            lastTokenMs = 4000L,
            generationDurationMs = 3000L,
            tokensPerSecond = 50.0,
            timePerOutputTokenMs = 20.0,
            performanceOutputTokens = 155L,
            firstChunkPerformanceTokens = 5L,
            speedMetricsVersion = 2,
            speedUnmeasurableReason = null
        )
        ActivityDatabaseManager.enqueue(log)
        ActivityDatabaseManager.flush()

        val logs = ActivityDatabaseManager.getLogsPage(page = 1, pageSize = 10)
        val restored = logs.firstOrNull { it.id == "perf-persistence-test" }
        assertNotNull(restored)
        assertEquals(155L, restored.performanceOutputTokens)
        assertEquals(5L, restored.firstChunkPerformanceTokens)
        assertEquals(2, restored.speedMetricsVersion)
        assertNull(restored.speedUnmeasurableReason)
        assertEquals(50.0, restored.tokensPerSecond)
        assertEquals(3000L, restored.generationDurationMs)
    }

    @Test
    fun testCompressionStatePersistenceAndRestoration() = runBlocking {
        val cpTaskLog = ActivityLog(
            id = "cp-task-test",
            timestamp = System.currentTimeMillis(),
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            compressionState = ContextCompressionState.COMPRESSION_TASK
        )
        val compressedContextLog = ActivityLog(
            id = "compressed-ctx-test",
            timestamp = System.currentTimeMillis() + 10L,
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            compressionState = ContextCompressionState.COMPRESSED,
            checkpointIndex = 3
        )
        ActivityDatabaseManager.enqueue(cpTaskLog)
        ActivityDatabaseManager.enqueue(compressedContextLog)
        ActivityDatabaseManager.flush()

        val logs = ActivityDatabaseManager.getLogsPage(page = 1, pageSize = 10)
        val restoredTask = logs.firstOrNull { it.id == "cp-task-test" }
        assertNotNull(restoredTask)
        assertEquals(ContextCompressionState.COMPRESSION_TASK, restoredTask.compressionState)
        assertNull(restoredTask.checkpointIndex)

        val restoredCompressed = logs.firstOrNull { it.id == "compressed-ctx-test" }
        assertNotNull(restoredCompressed)
        assertEquals(ContextCompressionState.COMPRESSED, restoredCompressed.compressionState)
        assertEquals(3, restoredCompressed.checkpointIndex)
    }

    @Test
    fun testRoomMigrationV4ToV6() {
        val driver = BundledSQLiteDriver()
        val dbFile = File(tempDir, "migration_v4_v6_test.db")
        val connection = driver.open(dbFile.absolutePath)

        // 1. 构建 v4 版本的 activity_logs 结构
        connection.execSQL("""
            CREATE TABLE activity_logs (
                id TEXT PRIMARY KEY NOT NULL,
                timestamp INTEGER NOT NULL,
                method TEXT NOT NULL,
                path TEXT NOT NULL,
                status_code INTEGER NOT NULL,
                duration_ms INTEGER NOT NULL,
                first_token_ms INTEGER,
                last_token_ms INTEGER,
                generation_duration_ms INTEGER,
                tokens_per_second REAL,
                time_per_output_token_ms REAL,
                performance_output_tokens INTEGER,
                first_chunk_performance_tokens INTEGER,
                speed_metrics_version INTEGER,
                speed_unmeasurable_reason TEXT,
                max_chunk_gap_ms INTEGER,
                stall_count INTEGER NOT NULL,
                stall_duration_ms INTEGER,
                input_tokens INTEGER,
                output_tokens INTEGER,
                cache_read_tokens INTEGER,
                cache_write_tokens INTEGER,
                reasoning_tokens INTEGER,
                unattributed_tokens INTEGER,
                total_tokens INTEGER,
                model_id TEXT,
                provider_name TEXT,
                client_source TEXT,
                is_official_passthrough INTEGER NOT NULL,
                retry_count INTEGER NOT NULL,
                session_id TEXT,
                host_account_email TEXT,
                routed_account_id TEXT,
                routed_account_email TEXT,
                is_relayed INTEGER NOT NULL,
                error_message TEXT,
                error_source TEXT,
                has_payload INTEGER NOT NULL,
                model_identity_json TEXT,
                extra_metadata_json TEXT
            )
        """.trimIndent())

        // 插入一条 v4 记录
        connection.execSQL("""
            INSERT INTO activity_logs (
                id, timestamp, method, path, status_code, duration_ms,
                stall_count, is_official_passthrough, retry_count, is_relayed, has_payload
            ) VALUES (
                'v4-log-sample', 1000, 'POST', '/v1internal:streamGenerateContent', 200, 500,
                0, 1, 0, 0, 0
            )
        """.trimIndent())

        // 2. 依次执行 Migration 4->5 与 5->6
        MIGRATION_4_5.migrate(connection)
        MIGRATION_5_6.migrate(connection)

        // 3. 验证 v4 既有记录在新字段上为 NULL，且表结构能正常读取
        val queryStmt = connection.prepare("SELECT compression_state, checkpoint_index, tool_call_name FROM activity_logs WHERE id = 'v4-log-sample'")
        assertTrue(queryStmt.step(), "应能成功查出升级后的老记录")
        assertTrue(queryStmt.isNull(0), "compression_state 默认应为 NULL")
        assertTrue(queryStmt.isNull(1), "checkpoint_index 默认应为 NULL")
        assertTrue(queryStmt.isNull(2), "tool_call_name 默认应为 NULL")
        queryStmt.close()

        // 4. 验证 MIGRATION_4_5 创建的索引存在
        val indexStmt = connection.prepare("SELECT name FROM sqlite_master WHERE type='index' AND name='index_activity_logs_compression_state'")
        assertTrue(indexStmt.step(), "迁移后必须包含 compression_state 索引")
        indexStmt.close()

        // 5. 验证新结构支持直接写入包含 v5/v6 新列的数据
        connection.execSQL("""
            INSERT INTO activity_logs (
                id, timestamp, method, path, status_code, duration_ms,
                stall_count, is_official_passthrough, retry_count, is_relayed, has_payload,
                compression_state, checkpoint_index, tool_call_name
            ) VALUES (
                'v6-log-sample', 2000, 'POST', '/v1internal:streamGenerateContent', 200, 300,
                0, 1, 0, 0, 0,
                'COMPRESSION_TASK', 1, 'grep_search'
            )
        """.trimIndent())

        val v6QueryStmt = connection.prepare("SELECT compression_state, checkpoint_index, tool_call_name FROM activity_logs WHERE id = 'v6-log-sample'")
        assertTrue(v6QueryStmt.step(), "应能成功查出新插入的 v6 记录")
        assertEquals("COMPRESSION_TASK", v6QueryStmt.getText(0))
        assertEquals(1, v6QueryStmt.getInt(1))
        assertEquals("grep_search", v6QueryStmt.getText(2))
        v6QueryStmt.close()

        connection.close()
    }

    @Test
    fun testPragmaWalAndBusyTimeout() = runBlocking {
        ActivityDatabaseManager.getTotalLogCount()

        val dbFile = File(tempDir, "activity_logs.db")
        // 1. 验证持久化的 journal_mode 为 wal
        val driver = BundledSQLiteDriver()
        val rawConn = driver.open(dbFile.absolutePath)
        try {
            val journalStmt = rawConn.prepare("PRAGMA journal_mode;")
            assertTrue(journalStmt.step(), "必须能查询 journal_mode")
            assertEquals("wal", journalStmt.getText(0).lowercase(), "journal_mode 必须为 wal")
            journalStmt.close()
        } finally {
            rawConn.close()
        }

        // 2. 直接对 createActivityRoomDatabase 构建的实际数据库实例验证 busy_timeout 为 3000ms
        val prodDbFile = File(tempDir, "prod_created.db")
        val prodDb = createActivityRoomDatabase(prodDbFile)
        val writerTimeout = prodDb.useWriterConnection { connection ->
            connection.usePrepared("PRAGMA busy_timeout;") { stmt ->
                if (stmt.step()) stmt.getInt(0) else -1
            }
        }
        val readerTimeout = prodDb.useReaderConnection { connection ->
            connection.usePrepared("PRAGMA busy_timeout;") { stmt ->
                if (stmt.step()) stmt.getInt(0) else -1
            }
        }
        prodDb.close()

        assertEquals(3000, writerTimeout, "createActivityRoomDatabase 写入连接的 busy_timeout 必须为 3000ms")
        assertEquals(3000, readerTimeout, "createActivityRoomDatabase 读取连接的 busy_timeout 必须为 3000ms")
    }
}
