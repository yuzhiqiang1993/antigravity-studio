package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Before
import org.junit.Test
import java.io.File
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class AccountPoolManagerTest {

    private lateinit var tempDir: File
    private lateinit var accountStore: AccountStore
    private lateinit var configStore: ConfigStore
    private lateinit var poolManager: AccountPoolManager

    private val accountA = AccountInfo(
        id = "acc_a",
        profile = AccountProfile(name = "Alice", email = "alice@example.com"),
        tokens = OAuthTokens(accessToken = "token_a", refreshToken = "refresh_a", expiryTimestamp = 9999999999L)
    )

    private val accountB = AccountInfo(
        id = "acc_b",
        profile = AccountProfile(name = "Bob", email = "bob@example.com"),
        tokens = OAuthTokens(accessToken = "token_b", refreshToken = "refresh_b", expiryTimestamp = 9999999999L)
    )

    private val accountC = AccountInfo(
        id = "acc_c",
        profile = AccountProfile(name = "Charlie", email = "charlie@example.com"),
        tokens = OAuthTokens(accessToken = "token_c", refreshToken = "refresh_c", expiryTimestamp = 9999999999L)
    )

    @Before
    fun setUp() = runBlocking {
        tempDir = File.createTempFile("account_pool_test_", "")
        tempDir.delete()
        tempDir.mkdirs()

        accountStore = AccountStore(customRootDir = tempDir)
        configStore = ConfigStore(customRootDir = tempDir)

        // 插入账号 A, B, C 并将 A 设为主账号
        accountStore.upsertAccount(accountA)
        accountStore.upsertAccount(accountB)
        accountStore.upsertAccount(accountC)
        accountStore.setActiveAccount(accountA.id)

        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    defaultCooldownMinutes = 15
                )
            )
        )

        poolManager = AccountPoolManager(accountStore, configStore)
    }

    @After
    fun tearDown() {
        tempDir.deleteRecursively()
    }

    @Test
    fun testDefaultSelectsActiveHostAccount() {
        val serving = poolManager.getOrSelectServingAccount()
        assertNotNull(serving)
        assertEquals("acc_a", serving.id)
    }

    @Test
    fun testHandle429SwitchesToNextAccountAndBroadcastsEvent() = runBlocking {
        // 主账号遭遇 429
        val next = poolManager.handle429AndSelectNext("acc_a")
        assertNotNull(next)
        assertEquals("acc_b", next.id)
        assertTrue(poolManager.isAccountInCooldown("acc_a"))

        // 再次获取应直接返回接力的账号 B，而不是已冷却的账号 A
        val currentServing = poolManager.getOrSelectServingAccount()
        assertNotNull(currentServing)
        assertEquals("acc_b", currentServing.id)
    }

    @Test
    fun testMultipleFailuresCascadesThroughPool() {
        poolManager.handle429AndSelectNext("acc_a")
        val third = poolManager.handle429AndSelectNext("acc_b")
        assertNotNull(third)
        assertEquals("acc_c", third.id)

        // 全部耗尽后返回 null
        val exhausted = poolManager.handle429AndSelectNext("acc_c")
        assertNull(exhausted)
    }

    @Test
    fun testExcludedAccountNotSelected() = runBlocking {
        // 将账号 B 排除在接力池之外
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    excludedAccountIds = listOf("acc_b")
                )
            )
        )

        // 账号 A 429 后应直接跳过 B，接力至 C
        val next = poolManager.handle429AndSelectNext("acc_a")
        assertNotNull(next)
        assertEquals("acc_c", next.id)
    }

    @Test
    fun testForceServingAccountImmediately() {
        // 手动立即切换至账号 C
        poolManager.forceServingAccount("acc_c")
        val serving = poolManager.getOrSelectServingAccount()
        assertNotNull(serving)
        assertEquals("acc_c", serving.id)
    }

    @Test
    fun testRelayDisabledFallsBackToActiveHost() = runBlocking {
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(enabled = false)
            )
        )

        val serving = poolManager.getOrSelectServingAccount()
        assertNotNull(serving)
        assertEquals("acc_a", serving.id)
    }

    @Test
    fun testPreemptiveRelayWhenQuotaBelowThreshold() = runBlocking {
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    enablePreemptiveRelay = true,
                    preemptiveThresholdPercent = 5
                )
            )
        )

        val mockQuotas = mutableMapOf<String, com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot>()
        poolManager.quotasProvider = { mockQuotas }

        // 账号 A 配额剩余 4% (低于默认 5% 临界值)
        mockQuotas["acc_a"] = com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
            accountId = "acc_a",
            email = "alice@example.com",
            models = listOf(
                com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo(
                    id = "gemini-2.5-pro",
                    displayName = "Gemini 2.5 Pro",
                    family = "gemini",
                    remainingFraction = 0.04
                )
            )
        )
        // 账号 B 配额充足 90%
        mockQuotas["acc_b"] = com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
            accountId = "acc_b",
            email = "bob@example.com",
            models = listOf(
                com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo(
                    id = "gemini-2.5-pro",
                    displayName = "Gemini 2.5 Pro",
                    family = "gemini",
                    remainingFraction = 0.90
                )
            )
        )

        // 未触发 429 报错，仅因配额低于临界值，自动平滑交接给账号 B
        val serving = poolManager.getOrSelectServingAccount()
        assertNotNull(serving)
        assertEquals("acc_b", serving.id)

        // 随着使用，账号 B 的配额也降至 3% (低于临界值)，自动继续接力给账号 C
        mockQuotas["acc_b"] = mockQuotas["acc_b"]!!.copy(
            models = listOf(
                mockQuotas["acc_b"]!!.models.first().copy(remainingFraction = 0.03, percentage = 3)
            )
        )
        val nextServing = poolManager.getOrSelectServingAccount()
        assertNotNull(nextServing)
        assertEquals("acc_c", nextServing.id)
    }

    @Test
    fun testDefaultConfigurationIsDisabled() {
        val defaultConfig = AccountPoolRelayConfig()
        assertFalse(defaultConfig.enabled, "自动接力总开关默认应为关闭")
        assertFalse(defaultConfig.enablePreemptiveRelay, "临界值提前接力默认应为关闭")
    }
}
