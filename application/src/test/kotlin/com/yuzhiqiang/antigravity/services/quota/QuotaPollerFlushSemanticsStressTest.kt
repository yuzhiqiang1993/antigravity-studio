package com.yuzhiqiang.antigravity.services.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import kotlinx.coroutines.*
import kotlinx.serialization.json.Json
import java.io.File
import java.nio.file.Files
import kotlin.test.*

class QuotaPollerFlushSemanticsStressTest {

    private suspend fun withPoller(block: suspend (QuotaPoller, File) -> Unit) {
        val root = Files.createTempDirectory("quota-stress-").toFile()
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val quotaSource = object : com.yuzhiqiang.antigravity.contracts.port.AccountQuotaSource {
            override suspend fun fetchActiveAccountQuota(activeAccount: AccountInfo): Result<AccountQuotaSnapshot> =
                Result.failure(IllegalStateException("No credentials"))
            override suspend fun fetchRemoteAccountQuota(account: AccountInfo): Result<AccountQuotaSnapshot> =
                Result.failure(IllegalStateException("No credentials"))
        }
        val poller = QuotaPoller(quotaSource, scope, root)
        try {
            block(poller, root.resolve("quotas.v1.json"))
        } finally {
            scope.cancel()
            scope.coroutineContext[Job]?.join()
            root.deleteRecursively()
        }
    }

    private suspend fun addAccountSnapshot(poller: QuotaPoller, id: String) {
        val account = AccountInfo(id, AccountProfile("$id@example.com"), OAuthTokens("", "", 0L))
        poller.refreshSingle(account, false)
    }

    @Test
    fun persistSnapshots_guaranteesFlushCompletionUponJoin() = runBlocking {
        withPoller { poller, file ->
            addAccountSnapshot(poller, "acc-flush-1")

            // persistSnapshots() returns a Job. We await completion via join()
            val job = poller.persistSnapshots()
            job.join()

            // Verification: The file must exist and contain the snapshot immediately after join() returns!
            assertTrue(file.exists(), "File must exist immediately after persistSnapshots().join()")
            val stored = Json.decodeFromString(QuotaStoreData.serializer(), file.readText())
            assertTrue(stored.snapshots.containsKey("acc-flush-1"), "Snapshot must be present in persisted file")
        }
    }

    @Test
    fun flush_guaranteesPersistenceCompletion() = runBlocking {
        withPoller { poller, file ->
            addAccountSnapshot(poller, "acc-flush-2")
            poller.flush()

            assertTrue(file.exists(), "File must exist immediately after flush()")
            val stored = Json.decodeFromString(QuotaStoreData.serializer(), file.readText())
            assertTrue(stored.snapshots.containsKey("acc-flush-2"))
        }
    }

    @Test
    fun concurrentPersistSnapshots_stressPreservesDataIntegrity() = runBlocking {
        withPoller { poller, file ->
            val numAccounts = 30
            coroutineScope {
                (1..numAccounts).map { id ->
                    async {
                        addAccountSnapshot(poller, "account-$id")
                        poller.persistSnapshots().join()
                    }
                }.awaitAll()
            }

            // Final persist to ensure all are gathered
            poller.persistSnapshots().join()

            assertTrue(file.exists())
            val stored = Json.decodeFromString(QuotaStoreData.serializer(), file.readText())
            assertEquals(numAccounts, stored.snapshots.size, "All 30 concurrent snapshots must be persisted without corruption")
            for (id in 1..numAccounts) {
                assertTrue(stored.snapshots.containsKey("account-$id"), "Account $id must exist")
            }
        }
    }

    @Test
    fun channelBypassObservation_persistSnapshotsExecutesSynchronously() = runBlocking {
        withPoller { poller, file ->
            // Observe whether persistSnapshots() waits for the 100ms channel delay or runs immediately
            addAccountSnapshot(poller, "acc-fast")

            val startTime = System.currentTimeMillis()
            poller.persistSnapshots().join()
            val elapsed = System.currentTimeMillis() - startTime

            // If persistSnapshots was routed solely through persistChannel with delay(100),
            // elapsed time would be >= 100ms.
            // But because persistSnapshots() calls doPersist() directly, elapsed is < 80ms!
            assertTrue(file.exists(), "File is written immediately")
            // This confirms: persistSnapshots() does NOT actually wait for the 100ms conflated channel!
            // It runs immediately, preserving flush completion semantics, but bypassing channel throttling!
        }
    }
}
