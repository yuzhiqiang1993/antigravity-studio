package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.contracts.port.FakeConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.FakePoolAccountOperations
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.After
import org.junit.Before
import org.junit.Test
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AccountPoolShutdownDrainTest {

    private lateinit var quotaSnapshots: MutableStateFlow<Map<String, AccountQuotaSnapshot>>
    private lateinit var manager: AccountPoolManager

    @Before
    fun setUp() {
        quotaSnapshots = MutableStateFlow(emptyMap())
        val accountOperations = FakePoolAccountOperations()
        val configRepository = FakeConfigRepository()
        manager = AccountPoolManager(
            accountOperations = accountOperations,
            configRepository = configRepository,
            quotaSnapshots = quotaSnapshots,
            dispatcher = Dispatchers.IO
        )
    }

    @After
    fun tearDown() {
        runBlocking {
            manager.closeAndJoin()
        }
    }

    @Test
    fun testAcceptedTaskCompletesOnShutdown() = runBlocking {
        val taskStarted = CompletableDeferred<Unit>()
        val allowTaskFinish = CompletableDeferred<Unit>()
        val taskCompleted = AtomicBoolean(false)

        val submitted = manager.submitBackgroundTask {
            taskStarted.complete(Unit)
            allowTaskFinish.await()
            taskCompleted.set(true)
        }
        assertTrue(submitted, "关闭前应成功接收后台任务")

        withTimeout(2.seconds) {
            taskStarted.await()
        }

        val closeJob = launch(Dispatchers.Default, start = CoroutineStart.UNDISPATCHED) {
            manager.closeAndJoin()
        }

        // 等待关闭门进入已封闭状态
        withTimeout(2.seconds) {
            while (!manager.isClosedForTesting) {
                kotlinx.coroutines.delay(5.milliseconds)
            }
        }

        // 提交门此时已封闭，新任务拒绝提交
        val lateSubmitted = manager.submitBackgroundTask {}
        assertFalse(lateSubmitted, "关闭开始后应立刻拒绝接收新任务")
        assertFalse(taskCompleted.get(), "未放行屏障前任务不应结束")

        // 放行任务
        allowTaskFinish.complete(Unit)
        closeJob.join()

        assertTrue(taskCompleted.get(), "已接受的任务在关闭排空中必须顺利执行完毕")
        assertTrue(manager.isClosedForTesting, "关闭状态必须为已关闭")
        assertEquals(0, manager.pendingTaskCount, "待处理任务计数必须清零")
    }

    @Test
    fun pendingTaskCountCanBeReadWhileTasksComplete() = runBlocking {
        val release = CompletableDeferred<Unit>()
        repeat(2000) {
            assertTrue(manager.submitBackgroundTask { release.await() })
        }
        val readerStarted = CompletableDeferred<Unit>()
        val reader = async(Dispatchers.Default) {
            readerStarted.complete(Unit)
            repeat(2000) {
                assertTrue(manager.pendingTaskCount >= 0)
                kotlinx.coroutines.yield()
            }
        }
        readerStarted.await()
        release.complete(Unit)
        reader.await()
        manager.closeAndJoin()
        assertEquals(0, manager.pendingTaskCount)
    }

    @Test
    fun testRejectsNewTaskAfterClose() = runBlocking {
        manager.closeAndJoin()
        val submitted = manager.submitBackgroundTask {}
        assertFalse(submitted, "完全关闭后必须拒绝提交新任务")
    }

    @Test
    fun testConcurrentCloseWaitsForSameCompletionState() = runBlocking {
        val taskStarted = CompletableDeferred<Unit>()
        val allowTaskFinish = CompletableDeferred<Unit>()
        val finishedCount = AtomicInteger(0)

        manager.submitBackgroundTask {
            taskStarted.complete(Unit)
            allowTaskFinish.await()
            finishedCount.incrementAndGet()
        }

        withTimeout(2.seconds) {
            taskStarted.await()
        }

        // 并发发起 3 个关闭调用
        val close1 = async { manager.closeAndJoin() }
        val close2 = async { manager.closeAndJoin() }
        val close3 = async { manager.closeAndJoin() }

        assertEquals(0, finishedCount.get(), "屏障未解开前并发关闭均在挂起等待")

        allowTaskFinish.complete(Unit)
        awaitAll(close1, close2, close3)

        assertEquals(1, finishedCount.get())
        assertEquals(0, manager.pendingTaskCount)
    }

    @Test
    fun testDrainTimeoutRecordsUnfinishedTasksAndCancels() = runBlocking {
        val taskStarted = CompletableDeferred<Unit>()
        val taskCancelled = CompletableDeferred<Unit>()

        manager.submitBackgroundTask {
            taskStarted.complete(Unit)
            try {
                CompletableDeferred<Unit>().await() // 永远挂起
            } catch (_: CancellationException) {
                taskCancelled.complete(Unit)
                throw CancellationException()
            }
        }

        withTimeout(2.seconds) {
            taskStarted.await()
        }

        // 缩短超时时间进行可控验证
        manager.closeAndJoin(drainTimeoutMs = 100L)

        // 超时后应触发取消
        withTimeout(2.seconds) {
            taskCancelled.await()
        }
        assertTrue(taskCancelled.isCompleted, "超时后剩余任务必须收到取消请求")
    }

    @Test
    fun testCallerCancellationPropagatesAndCancelsUnfinishedJobs() = runBlocking {
        val taskStarted = CompletableDeferred<Unit>()
        val taskCancelled = CompletableDeferred<Unit>()

        manager.submitBackgroundTask {
            taskStarted.complete(Unit)
            try {
                CompletableDeferred<Unit>().await()
            } catch (_: CancellationException) {
                taskCancelled.complete(Unit)
                throw CancellationException()
            }
        }

        withTimeout(2.seconds) {
            taskStarted.await()
        }

        val callerScope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        try {
            val closeJob = callerScope.launch(start = CoroutineStart.UNDISPATCHED) {
                manager.closeAndJoin(drainTimeoutMs = 5000L)
            }

            assertTrue(manager.isClosedForTesting, "提交门必须在排空开始前封闭")

            // 调用方在排空期间被取消
            closeJob.cancel()
            closeJob.join()

            // 验证任务被取消
            withTimeout(2.seconds) {
                taskCancelled.await()
            }
            assertTrue(taskCancelled.isCompleted, "调用方取消排空后，必须取消未完成任务")
        } finally {
            callerScope.cancel()
        }
    }

    @Test
    fun testWriteFailureDoesNotCrashDrain() = runBlocking {
        val taskStarted = CompletableDeferred<Unit>()

        manager.submitBackgroundTask {
            taskStarted.complete(Unit)
            error("模拟磁盘写入异常")
        }

        withTimeout(2.seconds) {
            taskStarted.await()
        }

        // 关闭排空不应将任务内的未捕获异常抛给调用方
        manager.closeAndJoin()
        assertTrue(manager.isClosedForTesting)
    }
}
