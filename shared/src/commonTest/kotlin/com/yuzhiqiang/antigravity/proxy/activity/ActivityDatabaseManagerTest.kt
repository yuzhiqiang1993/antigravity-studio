package com.yuzhiqiang.antigravity.proxy.activity

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.proxy.activity.db.ActivityDatabaseManager
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import java.io.File
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull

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
        }
        tempDir.deleteRecursively()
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

        // 等待后台批量写入 Worker 完成 (刷盘间隔为 500ms)
        delay(700)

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
        assertNull(deletedPayload, "主表修剪后，对应的 Payload 应被外键级联删除")

        // 验证未过期的日志依然存在
        val remainingPayload = ActivityDatabaseManager.getPayload("recent-log-1")
        assertNotNull(remainingPayload, "未过期的日志报文应依然保留")
    }
}
}

