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
    fun testCachedServingAccountEvictedWhenExcludedLater() = runBlocking {
        val hostA = accountStore.currentAccounts().first { it.id == "acc_a" }
        val b = poolManager.handle429AndSelectNext("acc_a")
        assertEquals("acc_b", b?.id)
        assertEquals("acc_b", poolManager.getOrSelectServingAccount(hostAccount = hostA)?.id)

        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    excludedAccountIds = listOf("acc_b")
                )
            )
        )

        val candidate = poolManager.getOrSelectServingAccount(hostAccount = hostA)
        assertNotNull(candidate)
        assertEquals("acc_c", candidate.id)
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
        assertTrue(defaultConfig.enablePreemptiveRelay, "去 429 化后，接力模式默认直接绑定阈值接力")
        assertEquals(5, defaultConfig.preemptiveThresholdPercent, "默认触发阈值应为 5%")
    }

    @Test
    fun testBackupAccountOnlyActivatesWhenHostAccountBelowThresholdOr429() {
        // 开启自动接力与临界值 5%
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    enablePreemptiveRelay = true,
                    preemptiveThresholdPercent = 5,
                    candidateMinPercent = 10
                )
            )
        )

        val mockQuotas = mutableMapOf<String, com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot>()
        poolManager.quotasProvider = { mockQuotas }

        // 1. 主账号 A 配额健康 (80%)，备用号 B 配额充足 (90%)
        mockQuotas["acc_a"] = com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
            accountId = "acc_a",
            email = "alice@example.com",
            models = listOf(
                com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo(
                    id = "gemini-2.5-pro",
                    displayName = "Gemini 2.5 Pro",
                    family = "gemini",
                    remainingFraction = 0.80,
                    percentage = 80
                )
            )
        )
        mockQuotas["acc_b"] = com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
            accountId = "acc_b",
            email = "bob@example.com",
            models = listOf(
                com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo(
                    id = "gemini-2.5-pro",
                    displayName = "Gemini 2.5 Pro",
                    family = "gemini",
                    remainingFraction = 0.90,
                    percentage = 90
                )
            )
        )

        // 主账号配额健康且未被限流：替补账号绝不生效，直接使用主账号！
        val servingWhenHealthy = poolManager.getOrSelectServingAccount()
        assertNotNull(servingWhenHealthy)
        assertEquals("acc_a", servingWhenHealthy.id, "主账号健康时必须由主账号响应，替补绝不能介入")
        assertNull(poolManager.servingAccountId.value, "主账号健康时 servingAccountId 必须为空，不打替补标记")

        // 2. 主账号 A 配额见底 (低于阈值 5%，如 3%)
        mockQuotas["acc_a"] = mockQuotas["acc_a"]!!.copy(
            models = listOf(
                mockQuotas["acc_a"]!!.models.first().copy(remainingFraction = 0.03, percentage = 3)
            )
        )

        // 主账号低于阈值：此时替补账号才被唤醒生效！
        val servingWhenLow = poolManager.getOrSelectServingAccount()
        assertNotNull(servingWhenLow)
        assertEquals("acc_b", servingWhenLow.id, "主账号低于阈值时，替补账号生效接管")
        assertEquals("acc_b", poolManager.servingAccountId.value, "替补生效后 servingAccountId 应指向替补账号")

        // 3. 主账号 A 配额恢复健康 (例如额度重置回 100%)
        mockQuotas["acc_a"] = mockQuotas["acc_a"]!!.copy(
            models = listOf(
                mockQuotas["acc_a"]!!.models.first().copy(remainingFraction = 1.0, percentage = 100)
            )
        )

        // 主账号恢复健康：自动解除替补，切回主账号服务！
        val servingWhenRestored = poolManager.getOrSelectServingAccount()
        assertNotNull(servingWhenRestored)
        assertEquals("acc_a", servingWhenRestored.id, "主账号恢复后自动恢复主账号服务")
        assertNull(poolManager.servingAccountId.value, "切回主账号后替补标记自动解除")
    }

    @Test
    fun testMultiHostClientSourceIsolationAndRelay() = runBlocking {
        // 配置提前换号阈值 5%
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    enablePreemptiveRelay = true,
                    preemptiveThresholdPercent = 5,
                    candidateMinPercent = 15
                )
            )
        )

        // 模拟多宿主环境:
        // - IDE 活跃账号: accountA (额度 100%)
        // - App&CLI 活跃账号: accountB (额度见底 3%)
        // - 候选备用账号: accountC (额度 100%)
        poolManager.ideActiveEmailProvider = { accountA.email }
        poolManager.appCliActiveEmailProvider = { accountB.email }

        val mockQuotas = mutableMapOf<String, com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot>()
        poolManager.quotasProvider = { mockQuotas }

        mockQuotas["acc_a"] = com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
            accountId = "acc_a",
            email = accountA.email,
            models = listOf(
                com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo(
                    id = "gemini-2.5-pro",
                    displayName = "Gemini 2.5 Pro",
                    family = "gemini",
                    remainingFraction = 1.0,
                    percentage = 100
                )
            )
        )
        mockQuotas["acc_b"] = com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
            accountId = "acc_b",
            email = accountB.email,
            models = listOf(
                com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo(
                    id = "gemini-2.5-pro",
                    displayName = "Gemini 2.5 Pro",
                    family = "gemini",
                    remainingFraction = 0.03,
                    percentage = 3
                )
            )
        )
        mockQuotas["acc_c"] = com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
            accountId = "acc_c",
            email = accountC.email,
            models = listOf(
                com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo(
                    id = "gemini-2.5-pro",
                    displayName = "Gemini 2.5 Pro",
                    family = "gemini",
                    remainingFraction = 1.0,
                    percentage = 100
                )
            )
        )

        // 1. App 发起请求: 对应宿主账号 accountB (额度 3% ≤ 5%)，应自动切换至备用账号 accountC
        val appServing = poolManager.getOrSelectServingAccount(clientSource = "Antigravity App")
        assertNotNull(appServing)
        assertEquals("acc_c", appServing.id, "App 账号额度不足时必须自动切换至备用账号 accountC")
        assertEquals("acc_c", poolManager.servingAccountId.value)

        // 2. IDE 发起请求: 对应宿主账号 accountA (额度 100%)，必须走 accountA 原生服务，且绝不能冲掉 App 的替补
        val ideServing = poolManager.getOrSelectServingAccount(clientSource = "Antigravity IDE")
        assertNotNull(ideServing)
        assertEquals("acc_a", ideServing.id, "IDE 账号额度充裕时必须走原生账号 accountA")

        // 3. App 再次发起后续请求: 依然稳定由 accountC 替补服务，未被 IDE 的健康请求冲掉
        val appServingAgain = poolManager.getOrSelectServingAccount(clientSource = "Antigravity App")
        assertNotNull(appServingAgain)
        assertEquals("acc_c", appServingAgain.id, "App 的后续请求必须持续稳定由替补账号响应")
    }
}
