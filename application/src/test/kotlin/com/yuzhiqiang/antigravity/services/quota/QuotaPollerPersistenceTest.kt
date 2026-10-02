package com.yuzhiqiang.antigravity.services.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import kotlinx.coroutines.*
import com.yuzhiqiang.antigravity.contracts.port.InMemoryQuotaSnapshotStore
import kotlin.test.*

class QuotaPollerPersistenceTest {
    private suspend fun withPoller(block: suspend (QuotaPoller, InMemoryQuotaSnapshotStore) -> Unit) {
        val store = InMemoryQuotaSnapshotStore()
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val quotaSource = object : com.yuzhiqiang.antigravity.contracts.port.AccountQuotaSource {
            override suspend fun fetchActiveAccountQuota(activeAccount: AccountInfo): Result<com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot> =
                Result.failure(IllegalStateException("No credentials"))
            override suspend fun fetchRemoteAccountQuota(account: AccountInfo): Result<com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot> =
                Result.failure(IllegalStateException("No credentials"))
        }
        val poller = QuotaPoller(quotaSource, scope, store)
        try { block(poller, store) }
        finally {
            scope.cancel()
            scope.coroutineContext[Job]?.join()
        }
    }

    private suspend fun addSnapshot(poller: QuotaPoller, id: String) {
        // 空凭据在请求发送前返回失败；生成保底快照，不访问网络或真实账号。
        val account = AccountInfo(id, AccountProfile("$id@example.com"), OAuthTokens("", "", 0L))
        assertTrue(poller.refreshSingle(account, false).isFailure)
    }

    @Test
    fun identicalQueuedSnapshotsDoNotRewriteStore() = runBlocking {
        withPoller { poller, store ->
            addSnapshot(poller, "one")
            poller.persistSnapshots().join()
            val originalCount = store.saveCount
            val originalSnapshots = store.snapshots
            List(20) { poller.persistSnapshots() }.joinAll()
            assertEquals(originalCount, store.saveCount)
            assertEquals(originalSnapshots, store.snapshots)
        }
    }

    @Test
    fun changedSnapshotIsWrittenAndReloaded() = runBlocking {
        withPoller { poller, store ->
            addSnapshot(poller, "one")
            poller.persistSnapshots().join()
            addSnapshot(poller, "two")
            poller.persistSnapshots().join()
            assertEquals(setOf("one", "two"), store.snapshots.keys)
            assertEquals(poller.quotaSnapshots.value, store.snapshots)
        }
    }

    @Test
    fun failedWriteDoesNotSuppressSameSnapshotRetry() = runBlocking {
        withPoller { poller, store ->
            store.saveError = IllegalStateException("缓存写入失败")
            addSnapshot(poller, "one")
            poller.persistSnapshots().join()
            assertEquals(0, store.saveCount)
            store.saveError = null
            poller.persistSnapshots().join()
            assertEquals(1, store.saveCount)
            assertEquals(poller.quotaSnapshots.value, store.snapshots)
        }
    }

    @Test
    fun cancelledOwnerDoesNotLaunchPersistence() = runBlocking {
        val store = InMemoryQuotaSnapshotStore()
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val quotaSource = object : com.yuzhiqiang.antigravity.contracts.port.AccountQuotaSource {
            override suspend fun fetchActiveAccountQuota(activeAccount: AccountInfo): Result<com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot> =
                Result.failure(IllegalStateException("No credentials"))
            override suspend fun fetchRemoteAccountQuota(account: AccountInfo): Result<com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot> =
                Result.failure(IllegalStateException("No credentials"))
        }
        try {
            val poller = QuotaPoller(quotaSource, scope, store)
            scope.cancel()
            val write = poller.persistSnapshots()
            write.join()
            assertTrue(write.isCancelled)
            assertEquals(0, store.saveCount)
        } finally {
            scope.cancel()
        }
    }

    @Test
    fun concurrentUpdatesEventuallyPersistLatestMap() = runBlocking {
        withPoller { poller, store ->
            coroutineScope {
                (1..12).map { id -> async { addSnapshot(poller, "account$id"); poller.persistSnapshots().join() } }.awaitAll()
            }
            poller.persistSnapshots().join()
            assertEquals(12, store.snapshots.size)
            assertEquals(poller.quotaSnapshots.value, store.snapshots)
        }
    }
}
