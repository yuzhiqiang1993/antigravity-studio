package com.yuzhiqiang.antigravity.services.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import kotlinx.coroutines.*
import kotlinx.serialization.json.Json
import java.nio.file.Files
import java.nio.file.attribute.FileTime
import kotlin.test.*

class QuotaPollerPersistenceTest {
    private suspend fun withPoller(block: suspend (QuotaPoller, java.io.File) -> Unit) {
        val root = Files.createTempDirectory("quota-persist-").toFile()
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
        val quotaSource = object : com.yuzhiqiang.antigravity.contracts.port.AccountQuotaSource {
            override suspend fun fetchActiveAccountQuota(activeAccount: AccountInfo): Result<com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot> =
                Result.failure(IllegalStateException("No credentials"))
            override suspend fun fetchRemoteAccountQuota(account: AccountInfo): Result<com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot> =
                Result.failure(IllegalStateException("No credentials"))
        }
        val poller = QuotaPoller(quotaSource, scope, root)
        try { block(poller, root.resolve("quotas.v1.json")) }
        finally {
            scope.cancel()
            scope.coroutineContext[Job]?.join()
            root.deleteRecursively()
        }
    }

    private suspend fun addSnapshot(poller: QuotaPoller, id: String) {
        // 空凭据在请求发送前返回失败；生成保底快照，不访问网络或真实账号。
        val account = AccountInfo(id, AccountProfile("$id@example.com"), OAuthTokens("", "", 0L))
        assertTrue(poller.refreshSingle(account, false).isFailure)
    }

    @Test
    fun identicalQueuedSnapshotsDoNotRewriteFile() = runBlocking {
        withPoller { poller, file ->
            addSnapshot(poller, "one")
            poller.persistSnapshots().join()
            val sentinel = FileTime.fromMillis(1_000_000L)
            Files.setLastModifiedTime(file.toPath(), sentinel)
            val originalTime = Files.getLastModifiedTime(file.toPath())
            val bytes = file.readBytes()
            List(20) { poller.persistSnapshots() }.joinAll()
            assertEquals(originalTime, Files.getLastModifiedTime(file.toPath()))
            assertContentEquals(bytes, file.readBytes())
        }
    }

    @Test
    fun changedSnapshotIsWrittenAndReloaded() = runBlocking {
        withPoller { poller, file ->
            addSnapshot(poller, "one")
            poller.persistSnapshots().join()
            addSnapshot(poller, "two")
            poller.persistSnapshots().join()
            val stored = Json.decodeFromString(QuotaStoreData.serializer(), file.readText())
            assertEquals(setOf("one", "two"), stored.snapshots.keys)
            assertEquals(poller.quotaSnapshots.value, stored.snapshots)
        }
    }

    @Test
    fun failedWriteDoesNotSuppressSameSnapshotRetry() = runBlocking {
        withPoller { poller, file ->
            addSnapshot(poller, "one")
            assertTrue(file.mkdir()) // 目标为目录，原子写入必须失败。
            poller.persistSnapshots().join()
            assertTrue(file.isDirectory)
            assertTrue(file.delete())
            poller.persistSnapshots().join()
            assertTrue(file.isFile)
            assertEquals(poller.quotaSnapshots.value,
                Json.decodeFromString(QuotaStoreData.serializer(), file.readText()).snapshots)
        }
    }

    @Test
    fun cancelledOwnerDoesNotLaunchPersistence() = runBlocking {
        val root = Files.createTempDirectory("quota-cancel-").toFile()
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
        val quotaSource = object : com.yuzhiqiang.antigravity.contracts.port.AccountQuotaSource {
            override suspend fun fetchActiveAccountQuota(activeAccount: AccountInfo): Result<com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot> =
                Result.failure(IllegalStateException("No credentials"))
            override suspend fun fetchRemoteAccountQuota(account: AccountInfo): Result<com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot> =
                Result.failure(IllegalStateException("No credentials"))
        }
        try {
            val poller = QuotaPoller(quotaSource, scope, root)
            scope.cancel()
            val write = poller.persistSnapshots()
            write.join()
            assertTrue(write.isCancelled)
            assertFalse(root.resolve("quotas.v1.json").exists())
        } finally {
            scope.cancel()
            root.deleteRecursively()
        }
    }

    @Test
    fun concurrentUpdatesEventuallyPersistLatestMap() = runBlocking {
        withPoller { poller, file ->
            coroutineScope {
                (1..12).map { id -> async { addSnapshot(poller, "account$id"); poller.persistSnapshots().join() } }.awaitAll()
            }
            poller.persistSnapshots().join()
            val stored = Json.decodeFromString(QuotaStoreData.serializer(), file.readText())
            assertEquals(12, stored.snapshots.size)
            assertEquals(poller.quotaSnapshots.value, stored.snapshots)
        }
    }
}
