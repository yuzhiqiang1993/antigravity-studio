package com.yuzhiqiang.antigravity.services.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import kotlinx.coroutines.*
import java.io.File
import java.net.SocketTimeoutException
import java.nio.file.Files
import kotlin.test.*

class QuotaPollerDirtyStateTest {

    @Test
    fun testFailureResetsForbiddenDirtyState() = runBlocking {
        val root = Files.createTempDirectory("quota-dirty-").toFile()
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

        val poller = QuotaPoller(quotaSource, scope, root)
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
            root.deleteRecursively()
        }
    }
}
