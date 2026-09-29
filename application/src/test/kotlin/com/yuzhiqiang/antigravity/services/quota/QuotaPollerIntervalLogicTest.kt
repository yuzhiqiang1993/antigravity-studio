package com.yuzhiqiang.antigravity.services.quota

import com.yuzhiqiang.antigravity.contracts.port.AccountQuotaSource
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import kotlinx.coroutines.*
import java.nio.file.Files
import java.util.concurrent.atomic.AtomicInteger
import kotlin.test.Test
import kotlin.test.assertEquals

class QuotaPollerIntervalLogicTest {

    private class CountingQuotaSource : AccountQuotaSource {
        val activeFetchCount = AtomicInteger(0)
        val remoteFetchCount = AtomicInteger(0)

        override suspend fun fetchActiveAccountQuota(activeAccount: AccountInfo): Result<AccountQuotaSnapshot> {
            activeFetchCount.incrementAndGet()
            return Result.success(AccountQuotaSnapshot(activeAccount.id, activeAccount.email))
        }

        override suspend fun fetchRemoteAccountQuota(account: AccountInfo): Result<AccountQuotaSnapshot> {
            remoteFetchCount.incrementAndGet()
            return Result.success(AccountQuotaSnapshot(account.id, account.email))
        }
    }

    private fun createAccount(id: String, isActive: Boolean): AccountInfo =
        AccountInfo(
            id = id,
            profile = AccountProfile(email = "$id@example.com"),
            tokens = OAuthTokens(accessToken = "at", refreshToken = "rt", expiryTimestamp = 2000000000L),
            isActive = isActive
        )

    @Test
    fun testWhenAutoRefreshDisabledNothingIsPolled() = runBlocking {
        val root = Files.createTempDirectory("quota-test-disabled-").toFile()
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val quotaSource = CountingQuotaSource()
        val poller = QuotaPoller(quotaSource, scope, root)

        val activeAccount = createAccount("active_1", isActive = true)
        val bgAccount = createAccount("bg_1", isActive = false)

        val config = AppConfig(
            quotaAutoRefreshEnabled = false,
            quotaActiveIntervalSeconds = 0,
            quotaBackgroundIntervalSeconds = 0
        )

        try {
            poller.start(
                accountsProvider = { listOf(activeAccount, bgAccount) },
                activeAccountsProvider = { listOf(activeAccount) },
                configProvider = { config }
            )
            delay(200)
            assertEquals(0, quotaSource.activeFetchCount.get(), "自动刷新关闭时，不应轮询活跃账号")
            assertEquals(0, quotaSource.remoteFetchCount.get(), "自动刷新关闭时，不应轮询后台账号")
        } finally {
            poller.stop()
            scope.cancel()
            root.deleteRecursively()
        }
    }

    @Test
    fun testWhenActiveIsNeverRefreshOnlyBackgroundIsPolled() = runBlocking {
        val root = Files.createTempDirectory("quota-test-active-never-").toFile()
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val quotaSource = CountingQuotaSource()
        val poller = QuotaPoller(quotaSource, scope, root)

        val activeAccount = createAccount("active_1", isActive = true)
        val bgAccount = createAccount("bg_1", isActive = false)

        val config = AppConfig(
            quotaAutoRefreshEnabled = true,
            quotaActiveIntervalSeconds = 0, // 活跃账号不刷新
            quotaBackgroundIntervalSeconds = 1 // 后台账号刷新
        )

        try {
            poller.start(
                accountsProvider = { listOf(activeAccount, bgAccount) },
                activeAccountsProvider = { listOf(activeAccount) },
                configProvider = { config }
            )
            delay(300)
            assertEquals(0, quotaSource.activeFetchCount.get(), "活跃账号配置为不刷新时，不得自动轮询")
            assertEquals(1, quotaSource.remoteFetchCount.get(), "后台账号配置为有效间隔时，应正常轮询")
        } finally {
            poller.stop()
            scope.cancel()
            root.deleteRecursively()
        }
    }

    @Test
    fun testWhenBackgroundIsNeverRefreshOnlyActiveIsPolled() = runBlocking {
        val root = Files.createTempDirectory("quota-test-bg-never-").toFile()
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val quotaSource = CountingQuotaSource()
        val poller = QuotaPoller(quotaSource, scope, root)

        val activeAccount = createAccount("active_1", isActive = true)
        val bgAccount = createAccount("bg_1", isActive = false)

        val config = AppConfig(
            quotaAutoRefreshEnabled = true,
            quotaActiveIntervalSeconds = 1, // 活跃账号刷新
            quotaBackgroundIntervalSeconds = 0 // 后台账号不刷新
        )

        try {
            poller.start(
                accountsProvider = { listOf(activeAccount, bgAccount) },
                activeAccountsProvider = { listOf(activeAccount) },
                configProvider = { config }
            )
            delay(300)
            assertEquals(1, quotaSource.activeFetchCount.get(), "活跃账号配置为有效间隔时，应正常轮询")
            assertEquals(0, quotaSource.remoteFetchCount.get(), "后台账号配置为不刷新时，不得自动轮询")
        } finally {
            poller.stop()
            scope.cancel()
            root.deleteRecursively()
        }
    }
}
