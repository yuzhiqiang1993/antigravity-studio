package com.yuzhiqiang.antigravity.services.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.contracts.port.InMemoryQuotaSnapshotStore
import kotlinx.coroutines.*
import java.net.SocketTimeoutException
import kotlin.test.*

class QuotaPollerDirtyStateTest {

    @Test
    fun testFailureResetsForbiddenDirtyState() = runBlocking {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

        var shouldFailWithTimeout = false
        val account = AccountInfo(
            id = "acc_forbidden",
            profile = AccountProfile("forbidden@example.com"),
            tokens = OAuthTokens("access", "refresh", 9999999L)
        )

        val quotaSource = object : com.yuzhiqiang.antigravity.contracts.port.AccountQuotaSource {
            override suspend fun fetchActiveAccountQuota(activeAccount: AccountInfo): Result<AccountQuotaSnapshot> =
                fetchRemoteAccountQuota(activeAccount)

            override suspend fun fetchRemoteAccountQuota(account: AccountInfo): Result<AccountQuotaSnapshot> {
                return if (shouldFailWithTimeout) {
                    Result.failure(SocketTimeoutException("Connect to cloudcode-pa.googleapis.com failed: timed out"))
                } else {
                    Result.success(
                        AccountQuotaSnapshot(
                            accountId = account.id,
                            email = account.email,
                            fetchedAt = System.currentTimeMillis(),
                            isForbidden = true,
                            isError = false,
                            errorMessage = """{"error":{"code":403,"details":[{"reason":"VALIDATION_REQUIRED"}]}}"""
                        )
                    )
                }
            }
        }

        val poller = QuotaPoller(quotaSource, scope, InMemoryQuotaSnapshotStore())
        try {
            // 1. 首次拉取成功得到 403 受限快照
            val res1 = poller.refreshSingle(account, false)
            assertTrue(res1.isSuccess)
            val snapshot1 = poller.quotaSnapshots.value[account.id]
            assertNotNull(snapshot1)
            assertTrue(snapshot1.isForbidden, "初始快照必须为受限/待验证")
            assertFalse(snapshot1.isError)

            // 2. 模拟后续轮询遭遇偶发网络超时
            shouldFailWithTimeout = true
            val res2 = poller.refreshSingle(account, false)
            assertTrue(res2.isFailure)

            // 3. 验证快照：isForbidden 必须被显式重置为 false，杜绝脏状态残留！
            val snapshot2 = poller.quotaSnapshots.value[account.id]
            assertNotNull(snapshot2)
            assertFalse(snapshot2.isForbidden, "网络超时等异常必须重置历史 isForbidden 为 false，严禁污染继承")
            assertTrue(snapshot2.isError, "快照必须标记为 isError = true")
            assertTrue(snapshot2.errorMessage?.contains("timed out") == true, "错误信息必须如实记录网络超时")
        } finally {
            scope.cancel()
        }
    }
    @Test
    fun cachedNetworkErrorIsSanitizedBeforePublishing() = runBlocking {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val cached = AccountQuotaSnapshot(
            accountId = "one",
            email = "one@example.com",
            isForbidden = true,
            errorMessage = "Connection timed out"
        )
        val store = InMemoryQuotaSnapshotStore(mapOf("one" to cached))
        val source = object : com.yuzhiqiang.antigravity.contracts.port.AccountQuotaSource {
            override suspend fun fetchActiveAccountQuota(activeAccount: AccountInfo): Result<AccountQuotaSnapshot> =
                error("读取缓存时不应刷新配额")
            override suspend fun fetchRemoteAccountQuota(account: AccountInfo): Result<AccountQuotaSnapshot> =
                error("读取缓存时不应刷新配额")
        }
        try {
            val poller = QuotaPoller(source, scope, store)
            assertEquals(cached.copy(isForbidden = false, isError = true), poller.quotaSnapshots.value["one"])
            assertEquals(0, store.saveCount)
        } finally {
            scope.cancel()
            scope.coroutineContext[Job]?.join()
        }
    }

    @Test
    fun cacheReadFailureStillAllowsRefreshingAndPersisting() = runBlocking {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val account = AccountInfo("one", AccountProfile("one@example.com"), OAuthTokens("", "", 0))
        val expected = AccountQuotaSnapshot(account.id, account.email)
        val store = InMemoryQuotaSnapshotStore().apply { loadError = IllegalStateException("缓存损坏") }
        val source = object : com.yuzhiqiang.antigravity.contracts.port.AccountQuotaSource {
            override suspend fun fetchActiveAccountQuota(activeAccount: AccountInfo) = Result.success(expected)
            override suspend fun fetchRemoteAccountQuota(account: AccountInfo) = Result.success(expected)
        }
        try {
            val poller = QuotaPoller(source, scope, store)
            assertTrue(poller.quotaSnapshots.value.isEmpty())
            assertTrue(poller.refreshSingle(account, false).isSuccess)
            poller.flush()
            assertEquals(mapOf(account.id to expected), store.snapshots)
        } finally {
            scope.cancel()
            scope.coroutineContext[Job]?.join()
        }
    }
}
