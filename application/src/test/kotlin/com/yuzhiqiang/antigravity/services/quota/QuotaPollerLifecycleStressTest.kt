package com.yuzhiqiang.antigravity.services.quota

import com.yuzhiqiang.antigravity.contracts.port.AccountQuotaSource
import com.yuzhiqiang.antigravity.contracts.port.InMemoryQuotaSnapshotStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import kotlinx.coroutines.*
import org.junit.Test
import kotlin.test.*

class QuotaPollerLifecycleStressTest {

    private fun sampleAccount(id: String): AccountInfo {
        return AccountInfo(id, AccountProfile("$id@example.com"), OAuthTokens("", "", 0L))
    }

    private val stubQuotaSource = object : AccountQuotaSource {
        override suspend fun fetchActiveAccountQuota(activeAccount: AccountInfo): Result<AccountQuotaSnapshot> =
            Result.failure(IllegalStateException("No credentials"))

        override suspend fun fetchRemoteAccountQuota(account: AccountInfo): Result<AccountQuotaSnapshot> =
            Result.failure(IllegalStateException("No credentials"))
    }

    @Test
    fun testStopAndRestartDeferredLifecycle() {
        runBlocking {
            val store = InMemoryQuotaSnapshotStore()
            val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
            val poller = QuotaPoller(stubQuotaSource, scope, store)

            try {
                // 1. 初次落盘工作正常
                poller.refreshSingle(sampleAccount("acc-1"), false)
                poller.persistSnapshots().join()
                assertEquals(1, store.saveCount, "初次落盘应该完成保存")
                assertEquals(setOf("acc-1"), store.snapshots.keys)

                // 2. 调用 stop()
                poller.stop()

                // 3. 重新 start() 恢复轮询
                poller.start(
                    accountsProvider = { listOf(sampleAccount("acc-1"), sampleAccount("acc-2")) },
                    activeAccountsProvider = { emptyList() }
                )

                // 4. 再次更新快照并等待 persistSnapshots()
                poller.refreshSingle(sampleAccount("acc-2"), false)
                val persistJob = poller.persistSnapshots()
                persistJob.join()

                // 检验：persistSnapshots().join() 返回时，磁盘是否真的已经写入？
                val savedDirectly = store.snapshots.containsKey("acc-2")
                if (!savedDirectly) {
                    // 若未保存，等待 200ms 观察消费协程是否稍后才完成
                    delay(200)
                }

                assertTrue(
                    savedDirectly,
                    "restart 后的首次 persistSnapshots().join() 应确保数据已实际落盘"
                )
            } finally {
                poller.stop()
                scope.cancel()
            }
        }
    }

    @Test
    fun testStopFlushesPendingPersistence() {
        runBlocking {
            val store = InMemoryQuotaSnapshotStore()
            val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
            val poller = QuotaPoller(stubQuotaSource, scope, store)

            try {
                // 刷新账号，将保存请求送入 persistChannel（带有 100ms 延迟）
                poller.refreshSingle(sampleAccount("acc-pending"), false)

                // 立即调用 stop()（通常在 App 退出时发生）
                poller.stop()

                // 等待足够长的时间以确保没有任何后台线程在写入
                delay(200)

                val persisted = store.snapshots.containsKey("acc-pending")
                assertTrue(persisted, "stop() 应保障未落盘快照完成安全写入")
            } finally {
                poller.stop()
                scope.cancel()
            }
        }
    }

    @Test
    fun testIdempotentStopAndMultipleRestarts() {
        runBlocking {
            val store = InMemoryQuotaSnapshotStore()
            val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
            val poller = QuotaPoller(stubQuotaSource, scope, store)

            try {
                // 多次重复调用 stop()
                repeat(5) {
                    poller.stop()
                }

                // 多次调用 restart() / start()
                repeat(5) { i ->
                    poller.start(
                        accountsProvider = { listOf(sampleAccount("acc-$i")) },
                        activeAccountsProvider = { emptyList() }
                    )
                    poller.stop()
                }
            } finally {
                poller.stop()
                scope.cancel()
            }
        }
    }

    @Test
    fun testConcurrentFlushAndPersist() {
        runBlocking {
            val store = InMemoryQuotaSnapshotStore()
            val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
            val poller = QuotaPoller(stubQuotaSource, scope, store)

            try {
                coroutineScope {
                    (1..20).map { id ->
                        launch(Dispatchers.Default) {
                            poller.refreshSingle(sampleAccount("concurrent-$id"), false)
                            if (id % 2 == 0) {
                                poller.persistSnapshots().join()
                            } else {
                                poller.flush()
                            }
                        }
                    }
                }

                poller.flush()
                assertEquals(20, store.snapshots.size, "并发落盘导致快照丢失")
            } finally {
                poller.stop()
                scope.cancel()
            }
        }
    }

    @Test
    fun testMidPersistConcurrentRequestPrematureCompletion() {
        runBlocking {
            var saveDelay = 0L
            val delegateStore = InMemoryQuotaSnapshotStore()
            val store = object : com.yuzhiqiang.antigravity.contracts.port.QuotaSnapshotStore {
                override fun load() = delegateStore.load()
                override fun save(snapshots: Map<String, AccountQuotaSnapshot>): Result<Unit> {
                    if (saveDelay > 0) {
                        Thread.sleep(saveDelay)
                    }
                    return delegateStore.save(snapshots)
                }
            }
            val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
            val poller = QuotaPoller(stubQuotaSource, scope, store)

            try {
                saveDelay = 150L
                // 启动第一个请求并等待其进入 doPersist() 中的 store.save (延迟 150ms)
                poller.refreshSingle(sampleAccount("acc-batch1"), false)
                delay(120L)

                // 在第一个请求的 doPersist 正在执行期间，发起第二个快照写入
                poller.refreshSingle(sampleAccount("acc-late"), false)
                val lateJob = poller.persistSnapshots()
                lateJob.join()

                // 检验：lateJob 返回的一瞬间，acc-late 是否已经真的存盘了？
                val savedLate = delegateStore.snapshots.containsKey("acc-late")
                assertTrue(
                    savedLate,
                    "在 doPersist() 执行期间到达的 persistSnapshots() 请求应等待自身数据实际落盘后再返回"
                )
            } finally {
                poller.stop()
                scope.cancel()
            }
        }
    }

    @Test
    fun testFiftyPlusThreadsConcurrentWritesDuringSlowIoNoPrematureCompletion() {
        runBlocking {
            val delegateStore = InMemoryQuotaSnapshotStore()
            data class SaveRecord(
                val saveIndex: Int,
                val startMs: Long,
                val endMs: Long,
                val savedKeys: Set<String>
            )
            val saveRecords = java.util.concurrent.CopyOnWriteArrayList<SaveRecord>()
            val saveCounter = java.util.concurrent.atomic.AtomicInteger(0)
            val ioSleepMs = 200L
            val firstSaveStartedLatch = java.util.concurrent.CountDownLatch(1)

            val store = object : com.yuzhiqiang.antigravity.contracts.port.QuotaSnapshotStore {
                override fun load() = delegateStore.load()
                override fun save(snapshots: Map<String, AccountQuotaSnapshot>): Result<Unit> {
                    val index = saveCounter.incrementAndGet()
                    val start = System.currentTimeMillis()
                    if (index == 1) {
                        firstSaveStartedLatch.countDown()
                    }
                    Thread.sleep(ioSleepMs)
                    val result = delegateStore.save(snapshots)
                    val end = System.currentTimeMillis()
                    saveRecords.add(SaveRecord(index, start, end, snapshots.keys.toSet()))
                    return result
                }
            }

            val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
            val poller = QuotaPoller(stubQuotaSource, scope, store)

            try {
                // 1. 触发 Batch 1，启动慢速 I/O (200ms)
                poller.refreshSingle(sampleAccount("initial-batch-acc"), false)

                // 等待第一次 save 已经进入 Thread.sleep
                assertTrue(
                    firstSaveStartedLatch.await(2, java.util.concurrent.TimeUnit.SECONDS),
                    "第一个批次必须在 2 秒内进入 save() I/O"
                )

                // 2. 在第一次 save() 处于阻塞睡眠期间，并发启动 64 个工作协程写入并等待落盘
                val concurrency = 64
                val prematureFailures = java.util.concurrent.CopyOnWriteArrayList<String>()

                coroutineScope {
                    (1..concurrency).map { id ->
                        launch(Dispatchers.Default) {
                            val accId = "stress-acc-$id"
                            poller.refreshSingle(sampleAccount(accId), false)
                            val job = poller.persistSnapshots()
                            job.join()
                            val completedTime = System.currentTimeMillis()

                            // 验证 Oracle：当 job.join() 返回时，必须至少存在一次 save 记录满足：
                            // save.endMs <= completedTime + 100 (容忍时钟微小抖动) 并且 该 save 记录包含 accId！
                            // 如果在 completedTime 之前完成的所有 save 记录都不包含 accId，
                            // 则说明该 job 在自身数据真正落盘前被提前唤醒了！
                            val validSavesBeforeCompletion = saveRecords.filter { it.savedKeys.contains(accId) }
                            if (validSavesBeforeCompletion.isEmpty()) {
                                prematureFailures.add("$accId: join() returned at $completedTime but data was NEVER saved in any completed save!")
                            } else {
                                val earliestSaveWithKey = validSavesBeforeCompletion.minByOrNull { it.endMs }!!
                                if (earliestSaveWithKey.endMs > completedTime + 100) {
                                    prematureFailures.add("$accId: join() returned at $completedTime before save completed at ${earliestSaveWithKey.endMs}!")
                                }
                            }
                        }
                    }
                }

                // 最终必须没有任何提前唤醒
                assertTrue(
                    prematureFailures.isEmpty(),
                    "检测到提前唤醒缺陷 (Premature Completion): ${prematureFailures.take(5)}"
                )

                // 3. 验证数据零丢失
                // 所有 64 个 stress 账号 + 1 个 initial 账号必须全部在 store.snapshots 中
                assertEquals(
                    concurrency + 1,
                    delegateStore.snapshots.size,
                    "数据丢失：期望 ${concurrency + 1} 个快照，实际存盘 ${delegateStore.snapshots.size}"
                )
                (1..concurrency).forEach { id ->
                    assertTrue(
                        delegateStore.snapshots.containsKey("stress-acc-$id"),
                        "快照缺失：stress-acc-$id 未被保存"
                    )
                }
            } finally {
                poller.stop()
                scope.cancel()
            }
        }
    }

    @Test
    fun testExtremeStopRestartCycleWithConcurrentWriters() {
        runBlocking {
            val store = InMemoryQuotaSnapshotStore()
            val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
            val poller = QuotaPoller(stubQuotaSource, scope, store)

            try {
                val writerCount = 50
                val stopRestartCycles = 10
                val running = java.util.concurrent.atomic.AtomicBoolean(true)

                coroutineScope {
                    // 启动 50 个高并发写入者，持续写入
                    val writers = (1..writerCount).map { id ->
                        launch(Dispatchers.Default) {
                            var counter = 0
                            while (running.get()) {
                                counter++
                                poller.refreshSingle(sampleAccount("cycle-acc-$id-$counter"), false)
                                try {
                                    poller.persistSnapshots().join()
                                } catch (_: CancellationException) {
                                }
                                delay(5)
                            }
                        }
                    }

                    // 伴随高频 stop -> start 轮转
                    val lifecycleJob = launch(Dispatchers.Default) {
                        repeat(stopRestartCycles) {
                            delay(30)
                            poller.stop()
                            delay(20)
                            poller.start(
                                accountsProvider = { emptyList() },
                                activeAccountsProvider = { emptyList() }
                            )
                        }
                        running.set(false)
                    }

                    lifecycleJob.join()
                    writers.joinAll()
                }

                // 最终显式停机与校验
                poller.stop()
                assertTrue(store.saveCount > 0, "高频停机重启后保存次数应大于 0")
                assertTrue(store.snapshots.isNotEmpty(), "高频停机重启后应成功持久化快照")
            } finally {
                poller.stop()
                scope.cancel()
            }
        }
    }

    @Test
    fun testTwentyConsecutiveRestartsNoDeadlockAndDeferredWorks() {
        runBlocking {
            val store = InMemoryQuotaSnapshotStore()
            val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
            val poller = QuotaPoller(stubQuotaSource, scope, store)

            try {
                repeat(20) { iteration ->
                    poller.start(
                        accountsProvider = { listOf(sampleAccount("iter-$iteration")) },
                        activeAccountsProvider = { emptyList() }
                    )
                    poller.refreshSingle(sampleAccount("iter-$iteration"), false)
                    poller.persistSnapshots().join()
                    assertTrue(
                        store.snapshots.containsKey("iter-$iteration"),
                        "第 $iteration 次重启后持久化失败：快照未存盘"
                    )
                    poller.stop()
                }
            } finally {
                poller.stop()
                scope.cancel()
            }
        }
    }
}

