package com.yuzhiqiang.antigravity.services.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import kotlinx.coroutines.*
import com.yuzhiqiang.antigravity.contracts.port.InMemoryQuotaSnapshotStore
import kotlin.test.*

class QuotaPollerFlushSemanticsStressTest {

    private suspend fun withPoller(block: suspend (QuotaPoller, InMemoryQuotaSnapshotStore) -> Unit) {
        val store = InMemoryQuotaSnapshotStore()
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val quotaSource = object : com.yuzhiqiang.antigravity.contracts.port.AccountQuotaSource {
            override suspend fun fetchActiveAccountQuota(activeAccount: AccountInfo): Result<AccountQuotaSnapshot> =
                Result.failure(IllegalStateException("No credentials"))
            override suspend fun fetchRemoteAccountQuota(account: AccountInfo): Result<AccountQuotaSnapshot> =
                Result.failure(IllegalStateException("No credentials"))
        }
        val poller = QuotaPoller(quotaSource, scope, store)
        try {
            block(poller, store)
        } finally {
            scope.cancel()
            scope.coroutineContext[Job]?.join()
        }
    }

    private suspend fun addAccountSnapshot(poller: QuotaPoller, id: String) {
        val account = AccountInfo(id, AccountProfile("$id@example.com"), OAuthTokens("", "", 0L))
        poller.refreshSingle(account, false)
    }

    @Test
    fun persistSnapshots_guaranteesFlushCompletionUponJoin() = runBlocking {
        withPoller { poller, store ->
            addAccountSnapshot(poller, "acc-flush-1")

            // 返回的 Job 完成时，持久化端口必须已经写入。
            val job = poller.persistSnapshots()
            job.join()

            // join 返回后立即检查替身，不添加延时掩盖异步写入。
            assertTrue(store.saveCount > 0, "File must exist immediately after persistSnapshots().join()")
            assertTrue(store.snapshots.containsKey("acc-flush-1"), "Snapshot must be present in persisted file")
        }
    }

    @Test
    fun flush_guaranteesPersistenceCompletion() = runBlocking {
        withPoller { poller, store ->
            addAccountSnapshot(poller, "acc-flush-2")
            poller.flush()

            assertTrue(store.saveCount > 0, "File must exist immediately after flush()")
            assertTrue(store.snapshots.containsKey("acc-flush-2"))
        }
    }

    @Test
    fun concurrentPersistSnapshots_stressPreservesDataIntegrity() = runBlocking {
        withPoller { poller, store ->
            val numAccounts = 30
            coroutineScope {
                (1..numAccounts).map { id ->
                    async {
                        addAccountSnapshot(poller, "account-$id")
                        poller.persistSnapshots().join()
                    }
                }.awaitAll()
            }

            // 等待最后一次持久化，确认并发更新全部汇聚。
            poller.persistSnapshots().join()

            assertTrue(store.saveCount > 0)
            assertEquals(numAccounts, store.snapshots.size, "All 30 concurrent snapshots must be persisted without corruption")
            for (id in 1..numAccounts) {
                assertTrue(store.snapshots.containsKey("account-$id"), "Account $id must exist")
            }
        }
    }

}
