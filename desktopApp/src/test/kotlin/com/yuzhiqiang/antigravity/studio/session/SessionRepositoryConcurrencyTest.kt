package com.yuzhiqiang.antigravity.studio.session

import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.host.session.repository.SessionRepositoryImpl
import com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType
import com.yuzhiqiang.antigravity.domain.model.session.SessionSummary
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.first
import java.io.File
import java.nio.file.Files
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import kotlin.test.*

class SessionRepositoryConcurrencyTest {
    private fun summary(title: String) = SessionSummary(
        id = "session", title = title, sourceType = SessionSourceType.IDE,
        workspacePath = "", workspaceName = "", stepCount = 1,
        updatedAtEpochMillis = 1, createdAtEpochMillis = 1
    )

    @Test
    fun scanAndPinAreSerializedSoStaleScanCannotUndoPin() = runBlocking {
        val root = Files.createTempDirectory("session-race-").toFile()
        File(root, ".gemini/antigravity-ide").mkdirs()
        val scanned = CompletableDeferred<Unit>()
        val release = CountDownLatch(1)
        var blockScan = false
        val repository = SessionRepositoryImpl(
            DefaultAppDispatchers(io = Dispatchers.Unconfined), customUserHome = root,
            scanSource = {
                val result = listOf(summary("initial"))
                if (blockScan) {
                    scanned.complete(Unit)
                    check(release.await(5, TimeUnit.SECONDS))
                }
                result
            }
        )
        try {
            repository.syncSessions().getOrThrow()
            blockScan = true
            val scanning = async(Dispatchers.IO) { repository.syncSessions().getOrThrow() }
            withTimeout(3.seconds) { scanned.await() }
            val pin = async(start = CoroutineStart.UNDISPATCHED) { repository.togglePin("session").getOrThrow() }
            assertFalse(pin.isCompleted, "Pin must wait for the active scan")
            release.countDown()
            withTimeout(3.seconds) { scanning.await(); pin.await() }
            assertTrue(repository.sessionsFlow.first().single().isPinned)
        } finally {
            release.countDown()
            root.deleteRecursively()
        }
    }

    @Test
    fun cancelledBlockingScanDoesNotPublishItsResult() = runBlocking {
        val root = Files.createTempDirectory("session-cancel-").toFile()
        File(root, ".gemini/antigravity-ide").mkdirs()
        val scanned = CompletableDeferred<Unit>()
        val release = CountDownLatch(1)
        var blockScan = false
        val repository = SessionRepositoryImpl(DefaultAppDispatchers(), customUserHome = root, scanSource = {
            if (blockScan) {
                scanned.complete(Unit)
                check(release.await(5, TimeUnit.SECONDS))
                listOf(summary("stale"))
            } else listOf(summary("initial"))
        })
        try {
            repository.syncSessions().getOrThrow()
            blockScan = true
            val scanning = launch(Dispatchers.IO) { repository.syncSessions() }
            withTimeout(3.seconds) { scanned.await() }
            scanning.cancel()
            release.countDown()
            withTimeout(3.seconds) { scanning.join() }
            assertEquals("initial", repository.sessionsFlow.first().single().title)
        } finally {
            release.countDown()
            root.deleteRecursively()
        }
    }
}

