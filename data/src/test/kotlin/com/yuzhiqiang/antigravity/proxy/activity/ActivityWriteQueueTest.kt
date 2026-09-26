package com.yuzhiqiang.antigravity.proxy.activity

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.proxy.activity.db.ActivityDatabaseManager
import com.yuzhiqiang.antigravity.proxy.activity.db.ActivityDatabaseManager.WriteCommand
import kotlinx.coroutines.*
import kotlin.test.*

class ActivityWriteQueueTest {
    @Test
    fun logOverflowCannotEvictFlushBarrier() = runBlocking {
        val queue = ActivityDatabaseManager.createWriteChannel()
        val completion = CompletableDeferred<Unit>()
        val barrier = WriteCommand.Flush(completion)
        queue.send(barrier)
        val log = WriteCommand.Log(ActivityLog(id = "overflow", method = "GET", path = "/test"))
        repeat(1999) { assertTrue(queue.trySend(log).isSuccess) }
        repeat(5000) { assertTrue(queue.trySend(log).isFailure) }
        assertSame(barrier, queue.receive())
        completion.complete(Unit)
        withTimeout(1000) { completion.await() }
        queue.cancel()
    }

    @Test
    fun fullQueueSuspendsBarrierUntilSpaceIsAvailable() = runBlocking {
        val queue = ActivityDatabaseManager.createWriteChannel()
        val log = WriteCommand.Log(ActivityLog(id = "full", method = "GET", path = "/test"))
        repeat(2000) { queue.send(log) }
        val completion = CompletableDeferred<Unit>()
        val sender = launch(start = CoroutineStart.UNDISPATCHED) { queue.send(WriteCommand.Flush(completion)) }
        assertFalse(sender.isCompleted)
        queue.receive()
        withTimeout(1000) { sender.join() }
        repeat(1999) { assertIs<WriteCommand.Log>(queue.receive()) }
        assertIs<WriteCommand.Flush>(queue.receive()).completion.complete(Unit)
        withTimeout(1000) { completion.await() }
        queue.cancel()
    }

    @Test
    fun stoppingWriterFailsPendingBarriersInsteadOfHanging() = runBlocking {
        val queue = ActivityDatabaseManager.createWriteChannel()
        val completion = CompletableDeferred<Unit>()
        queue.send(WriteCommand.Flush(completion))
        queue.cancel()
        withTimeout(1000) {
            assertFailsWith<IllegalStateException> { completion.await() }
        }
        Unit
    }
}
