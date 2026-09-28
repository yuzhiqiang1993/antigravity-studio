package com.yuzhiqiang.antigravity.data.activity.db

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.data.activity.db.ActivityDatabaseManager
import kotlinx.coroutines.*
import java.io.File
import java.nio.file.Files
import kotlin.test.*

class ActivityWriteFailureTest {
    @Test
    fun failedWriterFailsFlushAndCanStillBeClosedAndReopened() = runBlocking {
        val root = Files.createTempDirectory("activity-write-failure-").toFile()
        try {
            val broken = File(root, "broken").apply { mkdirs() }
            File(broken, "activity_logs.db").mkdir()
            ActivityDatabaseManager.initialize(broken)
            ActivityDatabaseManager.enqueue(ActivityLog(id = "failed", method = "GET", path = "/test"))
            withTimeout(3000) {
                val failure = runCatching { ActivityDatabaseManager.flush() }.exceptionOrNull()
                assertNotNull(failure)
                assertFalse(failure is CancellationException)
                ActivityDatabaseManager.enqueue(ActivityLog(id = "failed-2", method = "GET", path = "/test"))
                val laterFailure = runCatching { ActivityDatabaseManager.flush() }.exceptionOrNull()
                assertNotNull(laterFailure)
                assertFalse(laterFailure is CancellationException)
                val closeFailure = runCatching { ActivityDatabaseManager.close() }.exceptionOrNull()
                assertFalse(closeFailure is TimeoutCancellationException)
            }
            ActivityDatabaseManager.initialize(File(root, "reopened"))
            ActivityDatabaseManager.enqueue(ActivityLog(id = "ok", method = "GET", path = "/test",
                timestamp = System.currentTimeMillis()))
            withTimeout(3000) { ActivityDatabaseManager.flush() }
            assertEquals(1, ActivityDatabaseManager.getTotalLogCount())
        } finally {
            runCatching { ActivityDatabaseManager.close() }
            root.deleteRecursively()
        }
    }
}
