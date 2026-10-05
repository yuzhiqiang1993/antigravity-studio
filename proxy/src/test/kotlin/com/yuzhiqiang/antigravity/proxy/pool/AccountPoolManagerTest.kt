package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.contracts.port.FakeConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.FakePoolAccountOperations
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.domain.model.proxy.RelayReason
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.ExperimentalForInheritanceCoroutinesApi
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.flow.FlowCollector
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Before
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class AccountPoolManagerTest {

    private lateinit var accountStore: FakePoolAccountOperations
    private lateinit var configStore: FakeConfigRepository
    private lateinit var poolManager: AccountPoolManager
    private var quotasProviderLambda: () -> Map<String, AccountQuotaSnapshot> = { emptyMap() }

    private class ServingAccountIdSnapshot(private val manager: AccountPoolManager) {
        val value: String? get() = manager.hostServingAccounts.value.values.firstOrNull()
    }
    private val AccountPoolManager.servingAccountId: ServingAccountIdSnapshot
        get() = ServingAccountIdSnapshot(this)

    @OptIn(ExperimentalForInheritanceCoroutinesApi::class)
    private val dynamicQuotaSnapshots = object : StateFlow<Map<String, AccountQuotaSnapshot>> {
        override val value: Map<String, AccountQuotaSnapshot> get() = quotasProviderLambda()
        override val replayCache: List<Map<String, AccountQuotaSnapshot>> get() = listOf(value)
        override suspend fun collect(collector: FlowCollector<Map<String, AccountQuotaSnapshot>>): Nothing {
            collector.emit(value)
            awaitCancellation()
        }
    }
    private var AccountPoolManager.quotasProvider: () -> Map<String, AccountQuotaSnapshot>
        get() = quotasProviderLambda
        set(value) { quotasProviderLambda = value }

    private var AccountPoolManager.ideActiveEmailProvider: (() -> String?)?
        get() = { accountStore.ideActiveEmail.value }
        set(value) { accountStore.updateIdeActiveEmail(value?.invoke()) }

    private var AccountPoolManager.appCliActiveEmailProvider: (() -> String?)?
        get() = { accountStore.appCliActiveEmail.value }
        set(value) { accountStore.updateAppCliActiveEmail(value?.invoke()) }

    private var AccountPoolManager.activeHostAccountsProvider: (() -> List<AccountInfo>)?
        get() = { accountStore.resolveActiveHostAccounts() }
        set(value) {
            val list = value?.invoke().orEmpty()
            accountStore.updateIdeActiveEmail(list.firstOrNull()?.email)
            accountStore.updateAppCliActiveEmail(list.drop(1).firstOrNull()?.email)
        }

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
        accountStore = FakePoolAccountOperations(
            accounts = listOf(accountA, accountB, accountC),
            activeAccount = accountA
        )
        configStore = FakeConfigRepository()

        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true
                )
            )
        )

        quotasProviderLambda = { emptyMap() }
        poolManager = AccountPoolManager(
            accountOperations = accountStore,
            configRepository = configStore,
            quotaSnapshots = dynamicQuotaSnapshots
        )
        poolManager.testCooldownMsOverride = 0L
    }

    @After
    fun tearDown() {
        runBlocking {
            poolManager.closeAndJoin(drainTimeoutMs = 10L)
        }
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

        // 遭遇 429 接力后，再次获取应直接返回接力的账号 B
        val currentServing = poolManager.getOrSelectServingAccount()
        assertNotNull(currentServing)
        assertEquals("acc_b", currentServing.id)
    }

    @Test
    fun test429RequiresNewHealthySnapshotBeforeRestoringHost() {
        val original = quota(accountA, 100)
        val quotas = mutableMapOf(accountA.id to original)
        poolManager.quotasProvider = { quotas }

        assertEquals(accountB.id, poolManager.handle429AndSelectNext(accountA.id, accountA.id)?.id)
        for (snapshot in listOf(
            original,
            original.copy(fetchedAt = 99),
            original.copy(fetchedAt = 101, isError = true),
            original.copy(fetchedAt = 101, isForbidden = true),
            original.copy(fetchedAt = 101, models = emptyList()),
            quota(accountA, 101, 0.0)
        )) {
            quotas[accountA.id] = snapshot
            assertEquals(accountB.id, poolManager.getOrSelectServingAccount(accountA)?.id)
        }

        quotas[accountA.id] = original.copy(fetchedAt = 101)
        assertTrue(poolManager.isAccountBelowThreshold(accountA.id), "阈值查询不应隐式清除耗尽状态")
        assertEquals(accountA.id, poolManager.getOrSelectServingAccount(accountA)?.id)
        assertNull(poolManager.servingAccountId.value)

        // 再次 429 必须记录最新失败版本，不能复用上一次恢复的快照。
        assertEquals(accountB.id, poolManager.handle429AndSelectNext(accountA.id, accountA.id)?.id)
        assertEquals(accountB.id, poolManager.getOrSelectServingAccount(accountA)?.id)
        quotas[accountA.id] = original.copy(fetchedAt = 102)
        assertEquals(accountA.id, poolManager.getOrSelectServingAccount(accountA)?.id)
    }

    @Test
    fun testRefreshedBackupReentersCandidatesAcrossThresholdConfigs() {
        for (minPercent in listOf(3, 5, 10)) {
            poolManager.resetToHostActive()
            configStore.saveConfig(configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(enabled = true, candidateMinPercent = minPercent)
            ))
            val quotas = mutableMapOf(
                accountA.id to quota(accountA, 100),
                accountB.id to quota(accountB, 100)
            )
            poolManager.quotasProvider = { quotas }
            assertEquals(accountB.id, poolManager.handle429AndSelectNext(accountA.id, accountA.id)?.id)
            assertEquals(accountC.id, poolManager.handle429AndSelectNext(accountB.id, accountA.id)?.id)
            assertFalse(poolManager.getRankedBackupCandidates(accountA.id).any { it.id == accountB.id })

            quotas[accountB.id] = quota(accountB, 101)
            assertTrue(poolManager.getRankedBackupCandidates(accountA.id).any { it.id == accountB.id })
            assertEquals(accountB.id, poolManager.handle429AndSelectNext(accountC.id, accountA.id)?.id)
            assertEquals(accountB.id, poolManager.getOrSelectServingAccount(accountA)?.id)
        }
    }

    @Test
    fun testMissingFailedSnapshotAutoRecoversWhenValidSnapshotArrives() {
        for (version in listOf(null, 0L, -1L)) {
            poolManager.resetToHostActive()
            val quotas = mutableMapOf<String, AccountQuotaSnapshot>()
            if (version != null) quotas[accountA.id] = quota(accountA, version)
            poolManager.quotasProvider = { quotas }
            assertEquals(accountB.id, poolManager.handle429AndSelectNext(accountA.id, accountA.id)?.id)

            // 拉取到健康有效的新快照，主号应自动自愈恢复服务
            quotas[accountA.id] = quota(accountA, 101)
            assertEquals(accountA.id, poolManager.getOrSelectServingAccount(accountA)?.id, "拉取到有效健康快照后应自动自愈恢复主号服务")
            assertNull(poolManager.servingAccountId.value)
        }
    }

    @Test
    fun test429RecoveryOnlyClearsRecoveredHostsRelay() {
        poolManager.ideActiveEmailProvider = { accountA.email }
        poolManager.appCliActiveEmailProvider = { accountB.email }
        val quotas = mutableMapOf(
            accountA.id to quota(accountA, 100),
            accountB.id to quota(accountB, 100),
            accountC.id to quota(accountC, 100)
        )
        poolManager.quotasProvider = { quotas }
        assertEquals(accountC.id, poolManager.handle429AndSelectNext(accountA.id, accountA.id)?.id)
        assertEquals(accountC.id, poolManager.handle429AndSelectNext(accountB.id, accountB.id)?.id)
        assertEquals(accountC.id, poolManager.getOrSelectServingAccount(clientSource = "Antigravity IDE")?.id)
        assertEquals(accountC.id, poolManager.getOrSelectServingAccount(clientSource = "Antigravity App")?.id)

        quotas[accountA.id] = quota(accountA, 101)
        assertEquals(accountA.id, poolManager.getOrSelectServingAccount(clientSource = "Antigravity IDE")?.id)
        assertEquals(accountC.id, poolManager.servingAccountId.value)
        assertEquals(accountC.id, poolManager.getOrSelectServingAccount(clientSource = "Antigravity App")?.id)
        quotas[accountB.id] = quota(accountB, 101)
        assertEquals(accountB.id, poolManager.getOrSelectServingAccount(clientSource = "Antigravity App")?.id)
        assertNull(poolManager.servingAccountId.value)
    }

    @Test
    fun testHealthyHostDoesNotClearOtherHostsRelayInEitherDirection() {
        poolManager.ideActiveEmailProvider = { accountA.email }
        poolManager.appCliActiveEmailProvider = { accountB.email }
        for ((lowHost, healthyHost, lowSource, healthySource) in listOf(
            listOf(accountA.id, accountB.id, "Antigravity IDE", "Antigravity App"),
            listOf(accountB.id, accountA.id, "Antigravity App", "Antigravity IDE")
        )) {
            poolManager.resetToHostActive()
            poolManager.quotasProvider = {
                listOf(accountA, accountB, accountC).associate { account ->
                    account.id to quota(account, 100, if (account.id == lowHost) 0.0 else 0.9)
                }
            }
            assertEquals(accountC.id, poolManager.getOrSelectServingAccount(clientSource = lowSource)?.id)
            val expectedRelays = mapOf(lowHost to accountC.id)
            assertEquals(expectedRelays, poolManager.hostServingAccounts.value)
            assertEquals(healthyHost, poolManager.getOrSelectServingAccount(clientSource = healthySource)?.id)
            assertEquals(expectedRelays, poolManager.hostServingAccounts.value, "健康宿主请求不能清除另一宿主的接力")
            assertEquals(accountC.id, poolManager.servingAccountId.value)
            assertEquals(accountC.id, poolManager.getOrSelectServingAccount(clientSource = lowSource)?.id)
            assertEquals(expectedRelays, poolManager.hostServingAccounts.value)
        }
    }

    @Test
    fun testRecoveringOneHostPreservesOtherHostsDistinctRelay() = runBlocking {
        val accountD = accountC.copy(id = "acc_d", profile = accountC.profile.copy(email = "d@example.com"))
        accountStore.upsertAccount(accountD)
        poolManager.ideActiveEmailProvider = { accountA.email }
        poolManager.appCliActiveEmailProvider = { accountB.email }
        val quotas = mutableMapOf(
            accountA.id to quota(accountA, 100, 0.0),
            accountB.id to quota(accountB, 100, 0.0),
            accountC.id to quota(accountC, 100, 0.9),
            accountD.id to quota(accountD, 100, 0.8)
        )
        poolManager.quotasProvider = { quotas }
        assertEquals(accountC.id, poolManager.getOrSelectServingAccount(clientSource = "Antigravity IDE")?.id)
        // 新宿主必须根据最新候选排序独立选 D，不能沿用全局最后服务的 C。
        quotas[accountC.id] = quota(accountC, 101, 0.7)
        assertEquals(accountD.id, poolManager.getOrSelectServingAccount(clientSource = "Antigravity App")?.id)
        assertEquals(accountC.id, poolManager.getOrSelectServingAccount(clientSource = "Antigravity IDE")?.id)
        assertEquals(mapOf(accountA.id to accountC.id, accountB.id to accountD.id), poolManager.hostServingAccounts.value)

        quotas[accountA.id] = quota(accountA, 101)
        assertEquals(accountA.id, poolManager.getOrSelectServingAccount(clientSource = "Antigravity IDE")?.id)
        assertEquals(mapOf(accountB.id to accountD.id), poolManager.hostServingAccounts.value)
        assertEquals(accountD.id, poolManager.servingAccountId.value)
        assertEquals(accountD.id, poolManager.getOrSelectServingAccount(clientSource = "Antigravity App")?.id)
        assertEquals(mapOf(accountB.id to accountD.id), poolManager.hostServingAccounts.value)
    }

    @Test
    fun testResetAndDisablingRelayClearAllHostMappings() {
        poolManager.ideActiveEmailProvider = { accountA.email }
        poolManager.appCliActiveEmailProvider = { accountB.email }
        poolManager.quotasProvider = {
            mapOf(accountA.id to quota(accountA, 100, 0.0), accountB.id to quota(accountB, 100, 0.0))
        }
        for (disableRelay in listOf(false, true)) {
            assertEquals(accountC.id, poolManager.getOrSelectServingAccount(clientSource = "Antigravity IDE")?.id)
            assertEquals(accountC.id, poolManager.getOrSelectServingAccount(clientSource = "Antigravity App")?.id)
            assertEquals(mapOf(accountA.id to accountC.id, accountB.id to accountC.id), poolManager.hostServingAccounts.value)
            if (disableRelay) {
                configStore.saveConfig(configStore.currentConfig.copy(
                    accountPoolRelayConfig = configStore.currentConfig.accountPoolRelayConfig.copy(enabled = false)
                ))
                assertEquals(accountA.id, poolManager.getOrSelectServingAccount(clientSource = "Antigravity IDE")?.id)
                assertEquals(accountB.id, poolManager.getOrSelectServingAccount(clientSource = "Antigravity App")?.id)
            } else {
                poolManager.resetToHostActive()
            }
            assertTrue(poolManager.hostServingAccounts.value.isEmpty())
            assertNull(poolManager.servingAccountId.value)
        }
    }

    private fun quota(account: AccountInfo, version: Long, remaining: Double = 0.9) = AccountQuotaSnapshot(
        accountId = account.id,
        email = account.email,
        fetchedAt = version,
        models = listOf(ModelQuotaInfo(
            id = "gemini-2.5-pro",
            displayName = "Gemini 2.5 Pro",
            family = "gemini",
            remainingFraction = remaining,
            percentage = (remaining * 100).toInt()
        ))
    )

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
                    candidateMinPercent = 5
                )
            )
        )

        val mockQuotas = mutableMapOf<String, AccountQuotaSnapshot>()
        poolManager.quotasProvider = { mockQuotas }

        // 账号 A 配额剩余 4% (低于默认 5% 临界值)
        mockQuotas["acc_a"] = AccountQuotaSnapshot(
            accountId = "acc_a",
            email = "alice@example.com",
            models = listOf(
                ModelQuotaInfo(
                    id = "gemini-2.5-pro",
                    displayName = "Gemini 2.5 Pro",
                    family = "gemini",
                    remainingFraction = 0.04
                )
            )
        )
        // 账号 B 配额充足 90%
        mockQuotas["acc_b"] = AccountQuotaSnapshot(
            accountId = "acc_b",
            email = "bob@example.com",
            models = listOf(
                ModelQuotaInfo(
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
        assertEquals(5, defaultConfig.candidateMinPercent, "默认候选号最低额度门槛应为 5%")
        assertEquals(5, defaultConfig.effectiveCandidateMinPercent, "有效候选号最低额度门槛默认应为 5%")
    }

    @Test
    fun testHostAccountRelaysBelowThresholdAndRespectsMinimum3PercentConfig() {
        // 1. 默认 5% 门槛下：主账号配额仅剩 3%（<= 5%），备用号 100%，应触发接力
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                    candidateMinPercent = 5
                )
            )
        )

        val mockQuotas = mutableMapOf(
            accountA.id to quota(accountA, 100, 0.03),
            accountB.id to quota(accountB, 100, 1.0)
        )
        poolManager.quotasProvider = { mockQuotas }

        val relayedServing = poolManager.getOrSelectServingAccount(accountA)
        assertEquals(accountB.id, relayedServing?.id, "默认 5% 门槛下，主账号 3% 应自动接力至健康备用号 B")

        // 2. 配置为最低 3% 门槛时：主账号配额为 4%（> 3%），继续由主账号原生服务
        poolManager.resetToHostActive()
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                    candidateMinPercent = 3
                )
            )
        )
        mockQuotas[accountA.id] = quota(accountA, 100, 0.04)
        val hostServing = poolManager.getOrSelectServingAccount(accountA)
        assertEquals(accountA.id, hostServing?.id, "3% 门槛下，主账号 4% 仍高于门槛，应由主账号自身服务")
    }

    @Test
    fun testBackupAccountOnlyActivatesWhenHostAccountBelowThresholdOr429() {
        // 开启自动接力与临界值 5%
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    candidateMinPercent = 5
                )
            )
        )

        val mockQuotas = mutableMapOf<String, AccountQuotaSnapshot>()
        poolManager.quotasProvider = { mockQuotas }

        // 1. 主账号 A 配额健康 (80%)，备用号 B 配额充足 (90%)
        mockQuotas["acc_a"] = AccountQuotaSnapshot(
            accountId = "acc_a",
            email = "alice@example.com",
            models = listOf(
                ModelQuotaInfo(
                    id = "gemini-2.5-pro",
                    displayName = "Gemini 2.5 Pro",
                    family = "gemini",
                    remainingFraction = 0.80,
                    percentage = 80
                )
            )
        )
        mockQuotas["acc_b"] = AccountQuotaSnapshot(
            accountId = "acc_b",
            email = "bob@example.com",
            models = listOf(
                ModelQuotaInfo(
                    id = "gemini-2.5-pro",
                    displayName = "Gemini 2.5 Pro",
                    family = "gemini",
                    remainingFraction = 0.90,
                    percentage = 90
                )
            )
        )

        // 主账号配额健康且未被限流：接力账号绝不生效，直接使用主账号！
        val servingWhenHealthy = poolManager.getOrSelectServingAccount()
        assertNotNull(servingWhenHealthy)
        assertEquals("acc_a", servingWhenHealthy.id, "主账号健康时必须由主账号响应，接力绝不能介入")
        assertNull(poolManager.servingAccountId.value, "主账号健康时 servingAccountId 必须为空，不打接力标记")

        // 2. 主账号 A 配额见底 (低于阈值 5%，如 3%)
        mockQuotas["acc_a"] = mockQuotas["acc_a"]!!.copy(
            models = listOf(
                mockQuotas["acc_a"]!!.models.first().copy(remainingFraction = 0.03, percentage = 3)
            )
        )

        // 主账号低于阈值：此时接力账号才被唤醒生效！
        val servingWhenLow = poolManager.getOrSelectServingAccount()
        assertNotNull(servingWhenLow)
        assertEquals("acc_b", servingWhenLow.id, "主账号低于阈值时，接力账号生效接管")
        assertEquals("acc_b", poolManager.servingAccountId.value, "接力生效后 servingAccountId 应指向接力账号")

        // 3. 主账号 A 配额恢复健康 (例如额度重置回 100%)
        mockQuotas["acc_a"] = mockQuotas["acc_a"]!!.copy(
            models = listOf(
                mockQuotas["acc_a"]!!.models.first().copy(remainingFraction = 1.0, percentage = 100)
            )
        )

        // 主账号恢复健康：自动解除接力，切回主账号服务！
        val servingWhenRestored = poolManager.getOrSelectServingAccount()
        assertNotNull(servingWhenRestored)
        assertEquals("acc_a", servingWhenRestored.id, "主账号恢复后自动恢复主账号服务")
        assertNull(poolManager.servingAccountId.value, "切回主账号后接力标记自动解除")
    }

    @Test
    fun testMultiHostClientSourceIsolationAndRelay() = runBlocking {
        // 配置提前换号阈值 5%
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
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

        val mockQuotas = mutableMapOf<String, AccountQuotaSnapshot>()
        poolManager.quotasProvider = { mockQuotas }

        mockQuotas["acc_a"] = AccountQuotaSnapshot(
            accountId = "acc_a",
            email = accountA.email,
            models = listOf(
                ModelQuotaInfo(
                    id = "gemini-2.5-pro",
                    displayName = "Gemini 2.5 Pro",
                    family = "gemini",
                    remainingFraction = 1.0,
                    percentage = 100
                )
            )
        )
        mockQuotas["acc_b"] = AccountQuotaSnapshot(
            accountId = "acc_b",
            email = accountB.email,
            models = listOf(
                ModelQuotaInfo(
                    id = "gemini-2.5-pro",
                    displayName = "Gemini 2.5 Pro",
                    family = "gemini",
                    remainingFraction = 0.03,
                    percentage = 3
                )
            )
        )
        mockQuotas["acc_c"] = AccountQuotaSnapshot(
            accountId = "acc_c",
            email = accountC.email,
            models = listOf(
                ModelQuotaInfo(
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

        // 2. IDE 发起请求: 对应宿主账号 accountA (额度 100%)，必须走 accountA 原生服务，且绝不能冲掉 App 的接力
        val ideServing = poolManager.getOrSelectServingAccount(clientSource = "Antigravity IDE")
        assertNotNull(ideServing)
        assertEquals("acc_a", ideServing.id, "IDE 账号额度充裕时必须走原生账号 accountA")

        // 3. App 再次发起后续请求: 依然稳定由 accountC 接力服务，未被 IDE 的健康请求冲掉
        val appServingAgain = poolManager.getOrSelectServingAccount(clientSource = "Antigravity App")
        assertNotNull(appServingAgain)
        assertEquals("acc_c", appServingAgain.id, "App 的后续请求必须持续稳定由接力账号响应")
    }

    @Test
    fun testHostAccountRelaysWhenWeeklyQuotaBelowThreshold() = runBlocking {
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    candidateMinPercent = 15
                )
            )
        )

        // 账号 A: 5小时额度 100%，但周额度见底 (3% ≤ 5%)
        val quotaA = AccountQuotaSnapshot(
            accountId = accountA.id,
            email = accountA.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "gemini-5h", displayName = "五小时额度", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 1.0, percentage = 100),
                        ModelQuotaInfo(id = "gemini-weekly", displayName = "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.03, percentage = 3)
                    )
                )
            )
        )

        // 账号 B: 5小时 100%，周额度 90%
        val quotaB = AccountQuotaSnapshot(
            accountId = accountB.id,
            email = accountB.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "gemini-5h", displayName = "五小时额度", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 1.0, percentage = 100),
                        ModelQuotaInfo(id = "gemini-weekly", displayName = "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.90, percentage = 90)
                    )
                )
            )
        )

        val quotas = mutableMapOf(accountA.id to quotaA, accountB.id to quotaB)
        poolManager.quotasProvider = { quotas }

        // 1. 验证账号 A 被正确识别为低于临界阈值
        assertTrue(poolManager.isAccountBelowThreshold(accountA.id), "周额度低于阈值时必须判定为低于阈值")

        // 2. 验证发起请求时自动切换到备用账号 B 接力服务
        val serving = poolManager.getOrSelectServingAccount(accountA)
        assertNotNull(serving)
        assertEquals(accountB.id, serving.id, "当主账号周额度不足时，应自动切换至备用账号 B 接力")
        assertEquals(accountB.id, poolManager.servingAccountId.value)
    }

    @Test
    fun testBackupAccountExcludedWhenWeeklyQuotaBelowCandidateMin() = runBlocking {
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    candidateMinPercent = 15
                )
            )
        )

        // 账号 A: 主账号额度见底
        val quotaA = AccountQuotaSnapshot(
            accountId = accountA.id,
            email = accountA.email,
            models = listOf(ModelQuotaInfo("gemini-2.5-pro", "Gemini 2.5 Pro", "gemini", remainingFraction = 0.02, percentage = 2))
        )

        // 备用账号 B: 5小时额度 100%，但周额度只有 5% (< 15% 候选门槛)
        val quotaB = AccountQuotaSnapshot(
            accountId = accountB.id,
            email = accountB.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "gemini-5h", displayName = "五小时额度", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 1.0, percentage = 100),
                        ModelQuotaInfo(id = "gemini-weekly", displayName = "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.05, percentage = 5)
                    )
                )
            )
        )

        // 备用账号 C: 5小时 90%，周额度 80% (充裕可用)
        val quotaC = AccountQuotaSnapshot(
            accountId = accountC.id,
            email = accountC.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "gemini-5h", displayName = "五小时额度", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 0.90, percentage = 90),
                        ModelQuotaInfo(id = "gemini-weekly", displayName = "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.80, percentage = 80)
                    )
                )
            )
        )

        poolManager.quotasProvider = { mapOf(accountA.id to quotaA, accountB.id to quotaB, accountC.id to quotaC) }

        // 接力应跳过周额度不足的账号 B，优先选择周额度充裕的账号 C
        val serving = poolManager.getOrSelectServingAccount(accountA)
        assertNotNull(serving)
        assertEquals(accountC.id, serving.id, "备用账号周额度低于门槛时应被排除，优先选择 C")
    }

    @Test
    fun testBackupAccountRankingPrioritizesWeeklyBottleneck() = runBlocking {
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    candidateMinPercent = 10
                )
            )
        )

        // 账号 B: 5小时 100%，周额度 30% -> 瓶颈短板 30%
        val quotaB = AccountQuotaSnapshot(
            accountId = accountB.id,
            email = accountB.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "gemini-5h", displayName = "五小时额度", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 1.0, percentage = 100),
                        ModelQuotaInfo(id = "gemini-weekly", displayName = "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.30, percentage = 30)
                    )
                )
            )
        )

        // 账号 C: 5小时 80%，周额度 80% -> 瓶颈短板 80%
        val quotaC = AccountQuotaSnapshot(
            accountId = accountC.id,
            email = accountC.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "gemini-5h", displayName = "五小时额度", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 0.80, percentage = 80),
                        ModelQuotaInfo(id = "gemini-weekly", displayName = "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.80, percentage = 80)
                    )
                )
            )
        )

        poolManager.quotasProvider = { mapOf(accountB.id to quotaB, accountC.id to quotaC) }

        val ranked = poolManager.getRankedBackupCandidates(accountA.id)
        assertEquals(2, ranked.size)
        assertEquals(accountC.id, ranked[0].id, "短板额度更高的账号 C 应排在前面")
        assertEquals(accountB.id, ranked[1].id, "短板额度更低的账号 B 应排在后面")
    }

    @Test
    fun testRestoreRequiresWeeklyQuotaRecovery() = runBlocking {
        val initialQuota = AccountQuotaSnapshot(
            accountId = accountA.id,
            email = accountA.email,
            fetchedAt = 100L,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "gemini-5h", displayName = "五小时额度", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 1.0, percentage = 100),
                        ModelQuotaInfo(id = "gemini-weekly", displayName = "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.90, percentage = 90)
                    )
                )
            )
        )
        val quotas = mutableMapOf(accountA.id to initialQuota, accountB.id to initialQuota.copy(accountId = accountB.id, email = accountB.email))
        poolManager.quotasProvider = { quotas }

        // 账号 A 遭遇 429 被标记耗尽
        poolManager.handle429AndSelectNext(accountA.id, accountA.id)
        assertEquals(accountB.id, poolManager.getOrSelectServingAccount(accountA)?.id)

        // 新快照 1: 5小时额度已重置为 100%，但周额度仍为 0% 耗尽 -> 不应解除耗尽
        quotas[accountA.id] = initialQuota.copy(
            fetchedAt = 101L,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "gemini-5h", displayName = "五小时额度", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 1.0, percentage = 100),
                        ModelQuotaInfo(id = "gemini-weekly", displayName = "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.0, percentage = 0, isExhausted = true)
                    )
                )
            )
        )
        assertEquals(accountB.id, poolManager.getOrSelectServingAccount(accountA)?.id, "周额度仍耗尽时不得解除接力")

        // 新快照 2: 周额度也已完全恢复健康 -> 自动解除耗尽，恢复主账号服务
        quotas[accountA.id] = initialQuota.copy(
            fetchedAt = 102L,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "gemini-5h", displayName = "五小时额度", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 1.0, percentage = 100),
                        ModelQuotaInfo(id = "gemini-weekly", displayName = "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.90, percentage = 90)
                    )
                )
            )
        )
        assertEquals(accountA.id, poolManager.getOrSelectServingAccount(accountA)?.id, "周额度恢复健康后应自动解除耗尽并恢复主账号")
    }

    @Test
    fun testModelPoolRoutingGeminiHealthyClaudeExhausted() = runBlocking {
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    candidateMinPercent = 15
                )
            )
        )

        // 账号 A: Gemini 充裕 (100%)，但 Claude 周额度耗尽 (0%)
        val quotaA = AccountQuotaSnapshot(
            accountId = accountA.id,
            email = accountA.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "gemini-5h", displayName = "五小时额度", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 1.0, percentage = 100),
                        ModelQuotaInfo(id = "gemini-weekly", displayName = "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 1.0, percentage = 100)
                    )
                ),
                QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "claude-5h", displayName = "五小时额度", family = "claude", window = QuotaWindow.FIVE_HOUR, remainingFraction = 1.0, percentage = 100),
                        ModelQuotaInfo(id = "claude-weekly", displayName = "周额度", family = "claude", window = QuotaWindow.WEEKLY, remainingFraction = 0.0, percentage = 0, isExhausted = true)
                    )
                )
            )
        )

        // 账号 B: Gemini 与 Claude 均充裕
        val quotaB = AccountQuotaSnapshot(
            accountId = accountB.id,
            email = accountB.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "gemini-5h", displayName = "五小时额度", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 1.0, percentage = 100),
                        ModelQuotaInfo(id = "gemini-weekly", displayName = "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 1.0, percentage = 100)
                    )
                ),
                QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "claude-5h", displayName = "五小时额度", family = "claude", window = QuotaWindow.FIVE_HOUR, remainingFraction = 1.0, percentage = 100),
                        ModelQuotaInfo(id = "claude-weekly", displayName = "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.8, percentage = 80)
                    )
                )
            )
        )

        poolManager.quotasProvider = { mapOf(accountA.id to quotaA, accountB.id to quotaB) }

        // 1. 发起 Gemini 请求: A 的 Gemini 额度完全健康，必须走原生主账号 A！
        val geminiServing = poolManager.getOrSelectServingAccount(accountA, modelId = "gemini-2.5-pro")
        assertEquals(accountA.id, geminiServing?.id, "Gemini 请求且主账号 Gemini 额度充足时，绝不应误触发接力")

        // 2. 发起 Claude 请求: A 的 Claude 周额度已见底，必须自动切换到接力账号 B！
        val claudeServing = poolManager.getOrSelectServingAccount(accountA, modelId = "claude-3-7-sonnet")
        assertEquals(accountB.id, claudeServing?.id, "Claude 请求且主账号 Claude 周额度耗尽时，应自动接力到 B")
    }

    @Test
    fun testModelPoolRoutingClaudeHealthyGeminiExhausted() = runBlocking {
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    candidateMinPercent = 15
                )
            )
        )

        // 账号 A: Claude 充裕 (100%)，但 Gemini 周额度低于阈值 (2% ≤ 5%)
        val quotaA = AccountQuotaSnapshot(
            accountId = accountA.id,
            email = accountA.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "gemini-5h", displayName = "五小时额度", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 1.0, percentage = 100),
                        ModelQuotaInfo(id = "gemini-weekly", displayName = "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.02, percentage = 2)
                    )
                ),
                QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "claude-5h", displayName = "五小时额度", family = "claude", window = QuotaWindow.FIVE_HOUR, remainingFraction = 1.0, percentage = 100),
                        ModelQuotaInfo(id = "claude-weekly", displayName = "周额度", family = "claude", window = QuotaWindow.WEEKLY, remainingFraction = 0.9, percentage = 90)
                    )
                )
            )
        )

        val quotaB = AccountQuotaSnapshot(
            accountId = accountB.id,
            email = accountB.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "gemini-5h", displayName = "五小时额度", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 1.0, percentage = 100),
                        ModelQuotaInfo(id = "gemini-weekly", displayName = "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.9, percentage = 90)
                    )
                )
            )
        )

        poolManager.quotasProvider = { mapOf(accountA.id to quotaA, accountB.id to quotaB) }

        // 发起 Claude (含 3P GPT) 请求: Claude 额度充裕，必须走账号 A
        val claudeServing = poolManager.getOrSelectServingAccount(accountA, modelId = "claude-3-5-sonnet")
        assertEquals(accountA.id, claudeServing?.id, "Claude 充裕时应走账号 A 原生服务")

        // 发起 Gemini Flash 请求: Gemini 周额度受限，切到账号 B
        val geminiServing = poolManager.getOrSelectServingAccount(accountA, modelId = "gemini-2.5-flash")
        assertEquals(accountB.id, geminiServing?.id, "Gemini 受限时应切到账号 B")
    }

    @Test
    fun testPriorityWeeklyOverFiveHourForSameFamily() {
        // 场景 1: 周额度受限 (3%)，5小时充裕 (100%) -> 优先命中周额度
        val snapshotWeeklyLow = AccountQuotaSnapshot(
            accountId = "acc_test",
            email = "test@example.com",
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "gemini-5h", displayName = "五小时额度", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 1.0, percentage = 100),
                        ModelQuotaInfo(id = "gemini-weekly", displayName = "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.03, percentage = 3)
                    )
                )
            )
        )
        val trigger1 = snapshotWeeklyLow.findBelowThresholdQuota(thresholdPercent = 5, targetFamily = "gemini")
        assertNotNull(trigger1)
        assertEquals(QuotaWindow.WEEKLY, trigger1.window, "周额度不满足时应优先命中周额度")

        // 场景 2: 周额度充裕 (100%)，5小时受限 (2%) -> 周额度满足后命中 5 小时额度
        val snapshotFiveHourLow = AccountQuotaSnapshot(
            accountId = "acc_test",
            email = "test@example.com",
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "gemini-5h", displayName = "五小时额度", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 0.02, percentage = 2),
                        ModelQuotaInfo(id = "gemini-weekly", displayName = "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 1.0, percentage = 100)
                    )
                )
            )
        )
        val trigger2 = snapshotFiveHourLow.findBelowThresholdQuota(thresholdPercent = 5, targetFamily = "gemini")
        assertNotNull(trigger2)
        assertEquals(QuotaWindow.FIVE_HOUR, trigger2.window, "周额度满足后才进一步检查并命中 5 小时额度")
    }

    @Test
    fun testBackupCandidatesSelectedForSpecificModelPool() = runBlocking {
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    candidateMinPercent = 15
                )
            )
        )

        // 账号 A: 主号 Claude 耗尽
        val quotaA = AccountQuotaSnapshot(
            accountId = accountA.id,
            email = accountA.email,
            groups = listOf(
                QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude",
                    buckets = listOf(ModelQuotaInfo("claude-weekly", "周额度", family = "claude", window = QuotaWindow.WEEKLY, remainingFraction = 0.0, percentage = 0, isExhausted = true))
                )
            )
        )

        // 备用号 B: Gemini 充裕 100%，但 Claude 周额度仅 5% (< 15% 门槛)
        val quotaB = AccountQuotaSnapshot(
            accountId = accountB.id,
            email = accountB.email,
            groups = listOf(
                QuotaGroup(family = "gemini", label = "Gemini", displayName = "Gemini", buckets = listOf(ModelQuotaInfo("gemini-5h", "五小时", family = "gemini", remainingFraction = 1.0, percentage = 100))),
                QuotaGroup(family = "claude", label = "Claude", displayName = "Claude", buckets = listOf(ModelQuotaInfo("claude-weekly", "周额度", family = "claude", window = QuotaWindow.WEEKLY, remainingFraction = 0.05, percentage = 5)))
            )
        )

        // 备用号 C: Gemini 仅 10%，但 Claude 周额度 80%、5小时 80% (充裕可用)
        val quotaC = AccountQuotaSnapshot(
            accountId = accountC.id,
            email = accountC.email,
            groups = listOf(
                QuotaGroup(family = "gemini", label = "Gemini", displayName = "Gemini", buckets = listOf(ModelQuotaInfo("gemini-5h", "五小时", family = "gemini", remainingFraction = 0.1, percentage = 10))),
                QuotaGroup(family = "claude", label = "Claude", displayName = "Claude", buckets = listOf(ModelQuotaInfo("claude-weekly", "周额度", family = "claude", window = QuotaWindow.WEEKLY, remainingFraction = 0.8, percentage = 80)))
            )
        )

        poolManager.quotasProvider = { mapOf(accountA.id to quotaA, accountB.id to quotaB, accountC.id to quotaC) }

        // 为 Claude 请求挑选备用号：应自动排除 Claude 不足的 B，选中 Claude 充裕的 C
        val serving = poolManager.getOrSelectServingAccount(accountA, modelId = "claude-3-7-sonnet")
        assertNotNull(serving)
        assertEquals(accountC.id, serving.id, "应精准根据 Claude 额度池选择合格候选号 C")
    }

    @Test
    fun testAntigravity20AndVsCodeClientSourceRecognition() = runBlocking {
        poolManager.ideActiveEmailProvider = { accountA.email }
        poolManager.appCliActiveEmailProvider = { accountB.email }

        // 1. Antigravity 2.0 桌面端来源应精准解析到 appCliActiveEmail (accountB)，绝不能降级到 IDE (accountA)
        val hostFromApp20 = poolManager.getEffectiveHostAccount(clientSource = "Antigravity 2.0")
        assertEquals(accountB.id, hostFromApp20?.id, "Antigravity 2.0 来源必须精准匹配到 App/CLI 宿主账号")

        // 2. VS Code 来源应精准解析到 appCliActiveEmail (accountB)
        val hostFromVsCode = poolManager.getEffectiveHostAccount(clientSource = "VS Code")
        assertEquals(accountB.id, hostFromVsCode?.id, "VS Code 来源必须精准匹配到 App/CLI 宿主账号")

        // 3. Antigravity IDE 来源应精准解析到 ideActiveEmail (accountA)
        val hostFromIde = poolManager.getEffectiveHostAccount(clientSource = "Antigravity IDE")
        assertEquals(accountA.id, hostFromIde?.id, "Antigravity IDE 来源必须精准匹配到 IDE 宿主账号")
    }

    @Test
    fun explicitClientAliasesKeepCredentialSlotsAndSpecificBrands() = runBlocking {
        poolManager.ideActiveEmailProvider = { accountA.email }
        poolManager.appCliActiveEmailProvider = { accountB.email }
        for (source in listOf("visual_studio_code", "VS Code", "Antigravity Extension", "agy", "Antigravity App")) {
            val detected = com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector.detect(source, null)
            assertEquals(accountB.id, poolManager.getEffectiveHostAccount(clientSource = detected)?.id, source)
        }
        for (source in listOf("IntelliJ IDEA", "Android Studio", "JetBrains", "Zed", "Xcode", "Cockpit Plugin")) {
            val detected = com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector.detect(source, null)
            assertEquals(accountA.id, poolManager.getEffectiveHostAccount(clientSource = detected)?.id, source)
        }
        val unknown = "company-client/1.0"
        assertEquals(unknown, com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector.detect(unknown, null))
        assertEquals(accountA.id, poolManager.getEffectiveHostAccount(hintAccount = accountA, clientSource = "VS Code")?.id)
    }

    @Test
    fun testNoModelIdRequestDoesNotClearSpecificFamilyRelay() = runBlocking {
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    candidateMinPercent = 15
                )
            )
        )

        // 账号 A: Claude 耗尽 (0%)，Gemini 充裕 (100%)
        val quotaA = AccountQuotaSnapshot(
            accountId = accountA.id,
            email = accountA.email,
            groups = listOf(
                QuotaGroup(family = "gemini", label = "Gemini", displayName = "Gemini", buckets = listOf(ModelQuotaInfo("gemini-5h", "五小时", family = "gemini", remainingFraction = 1.0, percentage = 100))),
                QuotaGroup(family = "claude", label = "Claude", displayName = "Claude", buckets = listOf(ModelQuotaInfo("claude-weekly", "周额度", family = "claude", window = QuotaWindow.WEEKLY, remainingFraction = 0.0, percentage = 0, isExhausted = true)))
            )
        )
        // 账号 B: Claude 充裕 (100%)
        val quotaB = AccountQuotaSnapshot(
            accountId = accountB.id,
            email = accountB.email,
            groups = listOf(
                QuotaGroup(family = "claude", label = "Claude", displayName = "Claude", buckets = listOf(ModelQuotaInfo("claude-weekly", "周额度", family = "claude", window = QuotaWindow.WEEKLY, remainingFraction = 1.0, percentage = 100)))
            )
        )

        poolManager.quotasProvider = { mapOf(accountA.id to quotaA, accountB.id to quotaB) }

        // 1. Claude 请求触发接力至账号 B
        val claudeServing = poolManager.getOrSelectServingAccount(accountA, modelId = "claude-3-7-sonnet")
        assertEquals(accountB.id, claudeServing?.id)
        assertEquals(accountB.id, poolManager.hostServingAccounts.value[accountA.id])

        // 2. 发送无 modelId 的请求 (如控制面或非生成请求): 绝不能把已建立的 Claude 模型族接力状态清空！
        val controlPlaneServing = poolManager.getActiveServingAccountForControlPlane(accountA)
        assertEquals(accountA.id, controlPlaneServing?.id, "控制面请求在未发生 429 时应始终使用原生主账号")

        // 3. 再次发起 Claude 请求: 账号 B 的接力必须依然稳固生效！
        val claudeServingAgain = poolManager.getOrSelectServingAccount(accountA, modelId = "claude-3-7-sonnet")
        assertEquals(accountB.id, claudeServingAgain?.id, "无 modelId 请求后，具体模型族接力必须稳固保持，绝不能被重置")
    }

    @Test
    fun testClaude429DoesNotAffectGeminiServingOnPrimaryAccount() = runBlocking {
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    candidateMinPercent = 15
                )
            )
        )

        // 账号 A: Gemini 额度 100% 充裕，Claude 额度也 100% (但将在调用 Claude 时突发 429)
        val quotaA = AccountQuotaSnapshot(
            accountId = accountA.id,
            email = accountA.email,
            groups = listOf(
                QuotaGroup(family = "gemini", label = "Gemini", displayName = "Gemini", buckets = listOf(ModelQuotaInfo("gemini-5h", "五小时", family = "gemini", remainingFraction = 1.0, percentage = 100))),
                QuotaGroup(family = "claude", label = "Claude", displayName = "Claude", buckets = listOf(ModelQuotaInfo("claude-weekly", "周额度", family = "claude", window = QuotaWindow.WEEKLY, remainingFraction = 1.0, percentage = 100)))
            )
        )
        // 账号 B: Gemini 与 Claude 均充裕
        val quotaB = AccountQuotaSnapshot(
            accountId = accountB.id,
            email = accountB.email,
            groups = listOf(
                QuotaGroup(family = "gemini", label = "Gemini", displayName = "Gemini", buckets = listOf(ModelQuotaInfo("gemini-5h", "五小时", family = "gemini", remainingFraction = 1.0, percentage = 100))),
                QuotaGroup(family = "claude", label = "Claude", displayName = "Claude", buckets = listOf(ModelQuotaInfo("claude-weekly", "周额度", family = "claude", window = QuotaWindow.WEEKLY, remainingFraction = 1.0, percentage = 100)))
            )
        )

        poolManager.quotasProvider = { mapOf(accountA.id to quotaA, accountB.id to quotaB) }

        // 1. Claude 调用遭遇 429 报错，故障转移切换到账号 B
        val nextAccount = poolManager.handle429AndSelectNext(
            failedAccountId = accountA.id,
            hostAccountId = accountA.id,
            modelId = "claude-3-7-sonnet"
        )
        assertEquals(accountB.id, nextAccount?.id, "Claude 遭遇 429 应自动接力到 B")

        // 2. 发起 Gemini 请求: 账号 A 的 Gemini 额度完全健康且未发生 Gemini 429，绝不能被误判为耗尽，必须坚守主账号 A 原生服务！
        val geminiServing = poolManager.getOrSelectServingAccount(accountA, modelId = "gemini-2.5-pro")
        assertEquals(accountA.id, geminiServing?.id, "Claude 遭遇 429 绝不能影响 Gemini，Gemini 必须坚守主账号 A 原生响应")

        // 3. 发起 Claude 请求: Claude 依然由接力账号 B 服务！
        val claudeServing = poolManager.getOrSelectServingAccount(accountA, modelId = "claude-3-7-sonnet")
        assertEquals(accountB.id, claudeServing?.id, "Claude 接力状态不受 Gemini 影响，继续由 B 接力")
    }

    @Test
    fun testRelayConfigCandidateMinPercentAndHostAccountIsolation() = runBlocking {
        // 1. 验证默认配置下 candidateMinPercent 为 5
        val defaultConfig = AccountPoolRelayConfig()
        assertEquals(5, defaultConfig.candidateMinPercent, "默认配置下候选最低额度门槛应当为 5%")
        assertEquals(AccountPoolRelayStrategy.FAILOVER_RELAY, defaultConfig.strategy)

        // 2. 验证配置持久化与策略变更
        val newConfig = defaultConfig.copy(
            strategy = AccountPoolRelayStrategy.ROUND_ROBIN,
            candidateMinPercent = 10
        )
        configStore.saveConfig(configStore.currentConfig.copy(accountPoolRelayConfig = newConfig))
        val persisted = configStore.currentConfig.accountPoolRelayConfig
        assertEquals(AccountPoolRelayStrategy.ROUND_ROBIN, persisted.strategy)
        assertEquals(10, persisted.candidateMinPercent)
        assertEquals(10, persisted.preemptiveThresholdPercent)

        // 3. 验证候选列表彻底隔离活跃宿主账号 (包括 activeHostAccounts 与 ideActiveEmail)
        poolManager.ideActiveEmailProvider = { accountA.email }
        val candidates = poolManager.getRankedBackupCandidates(hostAccountId = accountA.id)
        assertTrue(candidates.none { it.id == accountA.id }, "宿主主账号 A 必须被彻底排除出备用候选列表")
        assertTrue(candidates.any { it.id == accountB.id }, "备用账号 B 应当在候选列表中")
        assertTrue(candidates.any { it.id == accountC.id }, "备用账号 C 应当在候选列表中")

        // 4. 验证多宿主环境（IDE 宿主 A + App/CLI 宿主 B）同时被彻底隔离，候选池仅剩 C
        poolManager.activeHostAccountsProvider = { listOf(accountA, accountB) }
        val multiHostCandidates = poolManager.getRankedBackupCandidates()
        assertTrue(multiHostCandidates.none { it.id == accountA.id }, "IDE 活跃号 A 必须被隔离")
        assertTrue(multiHostCandidates.none { it.id == accountB.id }, "App/CLI 活跃号 B 必须被隔离")
        assertTrue(multiHostCandidates.any { it.id == accountC.id }, "仅备用账号 C 参与接力候选")
    }

    @Test
    fun testClaudeSessionDirectlyUsesHealthyHost() = runBlocking {
        val claudeAccountC = accountC.copy(claudeStatus = ClaudeStatus.AVAILABLE)
        accountStore.upsertAccount(claudeAccountC)

        val fullClaudeQuota = { acc: AccountInfo ->
            AccountQuotaSnapshot(
                accountId = acc.id,
                email = acc.email,
                groups = listOf(
                    QuotaGroup(
                        family = "claude",
                        label = "Claude",
                        displayName = "Claude",
                        buckets = listOf(
                            ModelQuotaInfo("claude-5h", "五小时", family = "claude", remainingFraction = 1.0, percentage = 100),
                            ModelQuotaInfo("claude-weekly", "周额度", family = "claude", window = QuotaWindow.WEEKLY, remainingFraction = 1.0, percentage = 100)
                        )
                    )
                )
            )
        }
        poolManager.quotasProvider = {
            mapOf(
                accountA.id to fullClaudeQuota(accountA),
                accountB.id to fullClaudeQuota(accountB),
                claudeAccountC.id to fullClaudeQuota(claudeAccountC)
            )
        }

        // 1. 发起 Claude 会话请求：主账号 A 配额健康，必须由主账号 A 原生承载，绝不假想让渡！
        val serving = poolManager.getOrSelectServingAccount(accountA, modelId = "claude-3-7-sonnet")
        assertNotNull(serving)
        assertEquals(accountA.id, serving.id, "主账号配额充足时，Claude 会话必须原生走主账号 A")

        // 2. 检查备用候选排序：备用号根据配额公平参与候选
        val ranked = poolManager.getRankedBackupCandidates(hostAccountId = accountA.id, modelId = "claude-3-7-sonnet")
        assertEquals(2, ranked.size)
        assertTrue(ranked.none { it.id == accountA.id }, "宿主主号 A 不参与备用号排序")
    }

    @Test
    fun testGeminiSessionUninfluencedByClaudeStatus() = runBlocking {
        val claudeAccountC = accountC.copy(claudeStatus = ClaudeStatus.AVAILABLE)
        accountStore.upsertAccount(claudeAccountC)

        fun createQuota(acc: AccountInfo, geminiPct: Int, claudePct: Int) = AccountQuotaSnapshot(
            accountId = acc.id,
            email = acc.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini",
                    buckets = listOf(
                        ModelQuotaInfo("gemini-5h", "五小时", family = "gemini", remainingFraction = geminiPct / 100.0, percentage = geminiPct),
                        ModelQuotaInfo("gemini-weekly", "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = geminiPct / 100.0, percentage = geminiPct)
                    )
                ),
                QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude",
                    buckets = listOf(
                        ModelQuotaInfo("claude-5h", "五小时", family = "claude", remainingFraction = claudePct / 100.0, percentage = claudePct),
                        ModelQuotaInfo("claude-weekly", "周额度", family = "claude", window = QuotaWindow.WEEKLY, remainingFraction = claudePct / 100.0, percentage = claudePct)
                    )
                )
            )
        )

        // 主号 A 的 Claude 配额耗尽 (0%)，但 Gemini 额度健康 (100%)
        poolManager.quotasProvider = {
            mapOf(
                accountA.id to createQuota(accountA, geminiPct = 100, claudePct = 0),
                accountB.id to createQuota(accountB, geminiPct = 90, claudePct = 100),
                claudeAccountC.id to createQuota(claudeAccountC, geminiPct = 50, claudePct = 100)
            )
        }

        // 1. 发起 Gemini 会话请求：宿主主账号 A 的 Gemini 额度健康，必须直接由宿主主账号 A 服务！
        val geminiServing = poolManager.getOrSelectServingAccount(accountA, modelId = "gemini-2.5-pro")
        assertNotNull(geminiServing)
        assertEquals(accountA.id, geminiServing.id, "Gemini 会话不受 Claude 耗尽影响，主账号健康时必须原生走主账号 A")

        // 2. 发起 Claude 会话请求：主账号 A 的 Claude 耗尽，自动接力到备用号 B (Gemini 90% + Claude 100%)
        val claudeServing = poolManager.getOrSelectServingAccount(accountA, modelId = "claude-3-7-sonnet")
        assertEquals(accountB.id, claudeServing?.id, "Claude 会话在主号 Claude 耗尽时自动接力到备用账号 B")

        // 3. 再次发起 Gemini 请求：依然稳定由主账号 A 服务，与 Claude 会话接力完全隔离
        val geminiServingAgain = poolManager.getOrSelectServingAccount(accountA, modelId = "gemini-2.5-flash")
        assertEquals(accountA.id, geminiServingAgain?.id, "Gemini 会话依然稳定由主账号 A 服务，与 Claude 会话接力完全隔离")
    }

    @Test
    fun testClaudeQuotaPenetrationDefectFixed() = runBlocking {
        // 账号 A: 仅有 Gemini 充裕配额，完全无任何 Claude 配额槽位（例如未开通 Claude 的免费账号）
        val geminiOnlyQuota = AccountQuotaSnapshot(
            accountId = accountA.id,
            email = accountA.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini",
                    buckets = listOf(
                        ModelQuotaInfo("gemini-5h", "五小时", family = "gemini", remainingFraction = 1.0, percentage = 100),
                        ModelQuotaInfo("gemini-weekly", "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 1.0, percentage = 100)
                    )
                )
            )
        )
        poolManager.quotasProvider = { mapOf(accountA.id to geminiOnlyQuota) }

        // 验证 Claude 额度判定修复：严禁穿透回退到 Gemini 判定为健康！
        assertTrue(poolManager.isAccountBelowThreshold(accountA.id, modelId = "claude-3-7-sonnet"), "无 Claude 配额的账号必须被判定为低于阈值/不可用")
        assertEquals(0.0, poolManager.getWeeklyFraction(accountA.id, "claude"), 0.001, "无 Claude 配额的账号周额度比例必须为 0.0，严禁穿透到 Gemini")
        assertEquals(0.0, poolManager.getFiveHourFraction(accountA.id, "claude"), 0.001, "无 Claude 配额的账号5小时额度比例必须为 0.0，严禁穿透到 Gemini")
        assertFalse(poolManager.hasFiveHourQuotaRemaining(accountA.id, "claude"), "无 Claude 配额的账号不得被判定为有 5 小时余量")
    }

    @Test
    fun test403ForbiddenRelaySwitchesAccount() = runBlocking {
        val quotaA = AccountQuotaSnapshot(
            accountId = accountA.id,
            email = accountA.email,
            groups = listOf(
                QuotaGroup(family = "claude", label = "Claude", displayName = "Claude", buckets = listOf(ModelQuotaInfo("claude-5h", "五小时", family = "claude", remainingFraction = 1.0, percentage = 100)))
            )
        )
        val quotaB = AccountQuotaSnapshot(
            accountId = accountB.id,
            email = accountB.email,
            groups = listOf(
                QuotaGroup(family = "claude", label = "Claude", displayName = "Claude", buckets = listOf(ModelQuotaInfo("claude-5h", "五小时", family = "claude", remainingFraction = 1.0, percentage = 100)))
            )
        )
        poolManager.quotasProvider = { mapOf(accountA.id to quotaA, accountB.id to quotaB) }

        // 遇到 403 权限不足，触发换号接力
        val next = poolManager.handle429AndSelectNext(
            failedAccountId = accountA.id,
            hostAccountId = accountA.id,
            reason = RelayReason.Forbidden,
            modelId = "claude-3-7-sonnet"
        )
        assertNotNull(next)
        assertEquals(accountB.id, next.id, "遭遇 403 权限受限时应正确接力至下一个健康账号")
    }

    @Test
    fun testLastGaspFallbackPrioritizesHostWithRemainingQuota() = runBlocking {
        val claudeAccountC = accountC.copy(claudeStatus = ClaudeStatus.AVAILABLE)
        accountStore.upsertAccount(claudeAccountC).getOrThrow()

        // accountA (宿主) 仍有 3% 的 5小时额度（低于 5% 健康阈值，处于榨干边缘）
        val quotaA = AccountQuotaSnapshot(
            accountId = accountA.id,
            email = accountA.email,
            groups = listOf(
                QuotaGroup(family = "claude", label = "Claude", displayName = "Claude", buckets = listOf(ModelQuotaInfo("claude-5h", "五小时", family = "claude", remainingFraction = 0.03, percentage = 3)))
            )
        )
        // claudeAccountC (备用号) 同样有 3% 的 5小时额度
        val quotaC = AccountQuotaSnapshot(
            accountId = claudeAccountC.id,
            email = claudeAccountC.email,
            groups = listOf(
                QuotaGroup(family = "claude", label = "Claude", displayName = "Claude", buckets = listOf(ModelQuotaInfo("claude-5h", "五小时", family = "claude", remainingFraction = 0.03, percentage = 3)))
            )
        )
        poolManager.quotasProvider = { mapOf(accountA.id to quotaA, claudeAccountC.id to quotaC) }

        // 在榨干模式下，针对 Claude 请求，宿主主号 A 仍有可用配额，优先使用主号 A 保底
        val fallback = poolManager.selectLastGaspFallbackAccount(accountA, "claude", "claude-3-7-sonnet")
        assertNotNull(fallback)
        assertEquals(accountA.id, fallback.id, "榨干模式下主号仍有余量时优先使用主号 A 保底")
    }

    @Test
    fun testClaudeRequestPrefersHostWhenQuotaHealthy() = runBlocking {
        configStore.saveConfig(configStore.currentConfig.copy(
            accountPoolRelayConfig = AccountPoolRelayConfig(
                enabled = true,
                strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                candidateMinPercent = 5
            )
        ))

        accountStore.updateClaudeStatus(accountA.id, ClaudeStatus.UNTESTED)
        accountStore.updateClaudeStatus(accountB.id, ClaudeStatus.AVAILABLE)
        accountStore.updateClaudeStatus(accountC.id, ClaudeStatus.UNTESTED)

        val dualQuota = { acc: AccountInfo ->
            AccountQuotaSnapshot(
                accountId = acc.id,
                email = acc.email,
                groups = listOf(
                    QuotaGroup(
                        family = "gemini",
                        label = "Gemini",
                        displayName = "Gemini",
                        buckets = listOf(
                            ModelQuotaInfo("gemini-5h", "五小时", family = "gemini", remainingFraction = 1.0, percentage = 100),
                            ModelQuotaInfo("gemini-weekly", "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 1.0, percentage = 100)
                        )
                    ),
                    QuotaGroup(
                        family = "claude",
                        label = "Claude",
                        displayName = "Claude",
                        buckets = listOf(
                            ModelQuotaInfo("claude-5h", "五小时", family = "claude", remainingFraction = 1.0, percentage = 100),
                            ModelQuotaInfo("claude-weekly", "周额度", family = "claude", window = QuotaWindow.WEEKLY, remainingFraction = 1.0, percentage = 100)
                        )
                    )
                )
            )
        }

        val quotas = mapOf(
            accountA.id to dualQuota(accountA),
            accountB.id to dualQuota(accountB),
            accountC.id to dualQuota(accountC)
        )
        poolManager.quotasProvider = { quotas }

        // 针对 Claude 请求，宿主 accountA 健康，必须直接走宿主 accountA 原生承载
        val claudeServing = poolManager.getOrSelectServingAccount(accountA, modelId = "claude-3-7-sonnet")
        assertEquals(accountA.id, claudeServing?.id, "Claude 会话在主号健康时直接由主账号承载")

        // 针对 Gemini 请求，宿主 accountA 健康，继续直连宿主 accountA
        val geminiServing = poolManager.getOrSelectServingAccount(accountA, modelId = "gemini-2.5-pro")
        assertEquals(accountA.id, geminiServing?.id, "Gemini 会话直连健康宿主主号")
    }

    @Test
    fun testHostAccountPromptlyRestoresToStandbyWhenQuotaRestored() = runBlocking {
        // 配置开启主备接力
        configStore.saveConfig(configStore.currentConfig.copy(
            accountPoolRelayConfig = AccountPoolRelayConfig(
                enabled = true,
                strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                candidateMinPercent = 5
            )
        ))

        // 初始状态：宿主账号 A 额度不足 (0%)，备用账号 B 充裕 (90%)
        val quotas = mutableMapOf(
            accountA.id to quota(accountA, 100, 0.0),
            accountB.id to quota(accountB, 100, 0.9)
        )
        poolManager.quotasProvider = { quotas }

        // 发起请求，触发接力代跑，接力出口落在 accountB
        val serving = poolManager.getOrSelectServingAccount(accountA)
        assertEquals(accountB.id, serving?.id, "主号额度耗尽时应由备用账号接力代跑")
        assertEquals(accountB.id, poolManager.servingAccountId.value, "接力状态应处于接力中")
        assertEquals(mapOf(accountA.id to accountB.id), poolManager.hostServingAccounts.value)

        // 此时即使不发起任何请求，只要主账号 A 配额拉取更新并恢复额度 (98%)
        quotas[accountA.id] = quota(accountA, 101, 0.98)

        // 模拟配额更新触发 checkAndRestoreHostRelay
        poolManager.checkAndRestoreHostRelay()

        // 验证：接力映射被立即清除，接力状态及时调整为待命中 (servingAccountId 为 null)
        assertNull(poolManager.servingAccountId.value, "主账号额度恢复后，接力状态应及时调整为待命中")
        assertTrue(poolManager.hostServingAccounts.value.isEmpty(), "主账号接力映射应被自动清除")

        // 验证：候补备用账号列表中不再包含接力代跑，而是选举出待命账号 B
        val topRelay = poolManager.getTopRelayBackupAccounts(accountA.id)
        assertEquals(1, topRelay.size)
        assertEquals(accountB.id, topRelay.first().id, "备用账号 B 应恢复为首选待命账号")
    }

    @Test
    fun testClaudeBackupRankingPrefersHighestRemainingQuota() = runBlocking {
        configStore.saveConfig(configStore.currentConfig.copy(
            accountPoolRelayConfig = AccountPoolRelayConfig(
                enabled = true,
                strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                candidateMinPercent = 5
            )
        ))

        accountStore.updateClaudeStatus(accountB.id, ClaudeStatus.RESTRICTED)
        accountStore.updateClaudeStatus(accountC.id, ClaudeStatus.UNTESTED)
        val accountD = AccountInfo(
            id = "acc_d",
            profile = AccountProfile(name = "User D", email = "d@example.com"),
            tokens = OAuthTokens(accessToken = "token_d", refreshToken = "refresh_d", expiryTimestamp = 9999999999L),
            claudeStatus = ClaudeStatus.AVAILABLE
        )
        accountStore.upsertAccount(accountD)

        fun makeQuota(acc: AccountInfo, pct: Int) = AccountQuotaSnapshot(
            accountId = acc.id,
            email = acc.email,
            groups = listOf(
                QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude",
                    buckets = listOf(
                        ModelQuotaInfo("claude-weekly", "周额度", family = "claude", window = QuotaWindow.WEEKLY, remainingFraction = pct / 100.0, percentage = pct),
                        ModelQuotaInfo("claude-5h", "五小时", family = "claude", window = QuotaWindow.FIVE_HOUR, remainingFraction = pct / 100.0, percentage = pct)
                    )
                )
            )
        )

        poolManager.quotasProvider = {
            mapOf(
                accountA.id to makeQuota(accountA, 100),
                accountB.id to makeQuota(accountB, 100),
                accountC.id to makeQuota(accountC, 60),
                accountD.id to makeQuota(accountD, 40)
            )
        }

        val candidates = poolManager.getRankedBackupCandidates(accountA.id, modelId = "claude-3-7-sonnet")
        assertEquals(3, candidates.size)
        // 验证排序：按额度多寡排序 acc_b (100%) > acc_c (60%) > acc_d (40%)
        assertEquals(accountB.id, candidates[0].id, "首选为额度最多的账号 B")
        assertEquals(accountC.id, candidates[1].id, "次选为额度第二多的账号 C")
        assertEquals(accountD.id, candidates[2].id, "末选为额度第三多的账号 D")
    }

    @Test
    fun testClaudeFailoverUsesHostWhenHealthyAndRelaysWhenExhausted() = runBlocking {
        configStore.saveConfig(configStore.currentConfig.copy(
            accountPoolRelayConfig = AccountPoolRelayConfig(
                enabled = true,
                strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                candidateMinPercent = 5
            )
        ))

        accountStore.updateClaudeStatus(accountA.id, ClaudeStatus.RESTRICTED)
        accountStore.updateClaudeStatus(accountB.id, ClaudeStatus.UNTESTED)

        fun makeQuota(acc: AccountInfo, pct: Int) = AccountQuotaSnapshot(
            accountId = acc.id,
            email = acc.email,
            groups = listOf(
                QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude",
                    buckets = listOf(
                        ModelQuotaInfo("claude-weekly", "周额度", family = "claude", window = QuotaWindow.WEEKLY, remainingFraction = pct / 100.0, percentage = pct),
                        ModelQuotaInfo("claude-5h", "五小时", family = "claude", window = QuotaWindow.FIVE_HOUR, remainingFraction = pct / 100.0, percentage = pct)
                    )
                )
            )
        )

        val quotas = mutableMapOf(
            accountA.id to makeQuota(accountA, 100),
            accountB.id to makeQuota(accountB, 90)
        )
        poolManager.quotasProvider = { quotas }

        // 宿主 A 额度 100%，即使标记为 RESTRICTED 依然直走宿主 A
        val serving = poolManager.getOrSelectServingAccount(accountA, modelId = "claude-3-7-sonnet")
        assertEquals(accountA.id, serving?.id, "宿主主号配额健康时直接使用宿主 A")

        // 当宿主 A 额度耗尽 (0%) 时，触发接力到备用账号 B
        quotas[accountA.id] = makeQuota(accountA, 0)
        val relayServing = poolManager.getOrSelectServingAccount(accountA, modelId = "claude-3-7-sonnet")
        assertEquals(accountB.id, relayServing?.id, "宿主主号耗尽时接力到备用账号 B")
    }

    @Test
    fun testClaudeHealthyRoutingPoolIncludesAllAccountsWithQuota() = runBlocking {
        accountStore.updateClaudeStatus(accountA.id, ClaudeStatus.UNTESTED)
        accountStore.updateClaudeStatus(accountB.id, ClaudeStatus.RESTRICTED)

        fun makeQuota(acc: AccountInfo) = AccountQuotaSnapshot(
            accountId = acc.id,
            email = acc.email,
            groups = listOf(
                QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude",
                    buckets = listOf(
                        ModelQuotaInfo("claude-weekly", "周额度", family = "claude", window = QuotaWindow.WEEKLY, remainingFraction = 1.0, percentage = 100),
                        ModelQuotaInfo("claude-5h", "五小时", family = "claude", window = QuotaWindow.FIVE_HOUR, remainingFraction = 1.0, percentage = 100)
                    )
                )
            )
        )

        poolManager.quotasProvider = {
            mapOf(
                accountA.id to makeQuota(accountA),
                accountB.id to makeQuota(accountB)
            )
        }

        val pool = poolManager.getHealthyRoutingPool(null, modelId = "claude-3-7-sonnet")
        assertTrue(pool.any { it.id == accountA.id }, "健康池应包含 UNTESTED 账号")
        assertTrue(pool.any { it.id == accountB.id }, "健康池应包含配额充足的 RESTRICTED 账号，不因探针状态先验排除")
    }

    @Test
    fun testHandle429With403ReasonMarksClaudeRestrictedAcrossLanguages() = runBlocking {
        accountStore.updateClaudeStatus(accountB.id, ClaudeStatus.UNTESTED)

        // 模拟 403 报错 reason: RelayReason.Forbidden
        poolManager.handle429AndSelectNext(
            failedAccountId = accountB.id,
            hostAccountId = accountA.id,
            reason = RelayReason.Forbidden,
            modelId = "claude-3-7-sonnet"
        )

        // 等待协程写入
        kotlinx.coroutines.delay(100.milliseconds)

        val updated = accountStore.currentAccounts().first { it.id == accountB.id }
        assertEquals(ClaudeStatus.RESTRICTED, updated.claudeStatus, "403 reason 应成功将账号标记为受限")
    }

    @Test
    fun test429CooldownPreservesRelayEvenWhenQuotasRefreshedHealthy() = runBlocking {
        poolManager.testCooldownMsOverride = 60_000L
        fun makeClaudeQuota(acc: AccountInfo, version: Long, percent: Int = 100) = AccountQuotaSnapshot(
            accountId = acc.id,
            email = acc.email,
            fetchedAt = version,
            groups = listOf(
                QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude",
                    buckets = listOf(
                        ModelQuotaInfo("claude-weekly", "周额度", family = "claude", window = QuotaWindow.WEEKLY, remainingFraction = percent / 100.0, percentage = percent),
                        ModelQuotaInfo("claude-5h", "五小时", family = "claude", window = QuotaWindow.FIVE_HOUR, remainingFraction = percent / 100.0, percentage = percent)
                    )
                )
            )
        )

        val quotas = mutableMapOf(
            accountA.id to makeClaudeQuota(accountA, 100L),
            accountB.id to makeClaudeQuota(accountB, 100L)
        )
        poolManager.quotasProvider = { quotas }

        // 账号 A 在 Claude 模型上遭遇 429 限流，接力给 B
        val next = poolManager.handle429AndSelectNext(
            failedAccountId = accountA.id,
            hostAccountId = accountA.id,
            modelId = "claude-3-7-sonnet"
        )
        assertEquals(accountB.id, next?.id)
        assertEquals(accountB.id, poolManager.getOrSelectServingAccount(accountA, modelId = "claude-3-7-sonnet")?.id)

        // 后台配额轮询立即拉取到新快照 (虽然额度依然健康 80%，且 fetchedAt > 100L)
        quotas[accountA.id] = makeClaudeQuota(accountA, 101L, percent = 80)

        // 触发恢复检测：由于处于 60s 限流冷静期，严禁解除接力！
        poolManager.checkAndRestoreHostRelay()

        // 账号 A 应继续由 B 接力服务，接力状态不得丢失
        assertEquals(accountB.id, poolManager.getOrSelectServingAccount(accountA, modelId = "claude-3-7-sonnet")?.id, "冷却期内即使配额快照刷新健康也不得提前解除接力")
        assertEquals(accountB.id, poolManager.hostServingAccounts.value[accountA.id], "接力映射必须持续保持")

        // 冷却期过后 (将冷却时间覆盖为 0L 模拟冷静期结束)
        poolManager.testCooldownMsOverride = 0L
        poolManager.checkAndRestoreHostRelay()

        // 此时主账号恢复原生服务
        assertEquals(accountA.id, poolManager.getOrSelectServingAccount(accountA, modelId = "claude-3-7-sonnet")?.id, "冷却期过后且配额健康时应正常恢复主账号服务")
        assertNull(poolManager.hostServingAccounts.value[accountA.id], "接力映射应被平滑解除")
    }

    @Test
    fun testResolveRelayReasonAccuratelyDistinguishesRateLimitAndThreshold() = runBlocking {
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    candidateMinPercent = 10
                )
            )
        )

        // 1. 账号遭遇 429 限流
        poolManager.testCooldownMsOverride = 60_000L
        poolManager.handle429AndSelectNext(accountA.id, accountA.id, modelId = "claude-3-7-sonnet")
        val rateLimitReason = poolManager.resolveRelayReason(accountA.id, "claude", "claude-3-7-sonnet")
        assertEquals(RelayReason.RateLimited, rateLimitReason, "429 限流状态必须返回遇到限流原因")

        // 2. 配额彻底耗尽 (0%)
        poolManager.testCooldownMsOverride = 0L
        poolManager.resetToHostActive()
        val exhaustedQuota = AccountQuotaSnapshot(
            accountId = accountA.id,
            email = accountA.email,
            fetchedAt = 100L,
            groups = listOf(
                QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "claude-5h", displayName = "五小时额度", family = "claude", window = QuotaWindow.FIVE_HOUR, remainingFraction = 0.0, percentage = 0, isExhausted = true)
                    )
                )
            )
        )
        poolManager.quotasProvider = { mapOf(accountA.id to exhaustedQuota) }
        val zeroQuotaReason = poolManager.resolveRelayReason(accountA.id, "claude", "claude-3-7-sonnet")
        assertEquals(RelayReason.Exhausted, zeroQuotaReason, "0% 配额耗尽时必须返回模型配额已耗尽")

        // 3. 配额低于阈值 (例如 5% <= 10%)
        val lowQuota = AccountQuotaSnapshot(
            accountId = accountA.id,
            email = accountA.email,
            fetchedAt = 100L,
            groups = listOf(
                QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "claude-5h", displayName = "五小时额度", family = "claude", window = QuotaWindow.FIVE_HOUR, remainingFraction = 0.05, percentage = 5)
                    )
                )
            )
        )
        poolManager.quotasProvider = { mapOf(accountA.id to lowQuota) }
        val thresholdReason = poolManager.resolveRelayReason(accountA.id, "claude", "claude-3-7-sonnet")
        assertEquals(RelayReason.BelowThreshold(10), thresholdReason, "低配额时必须正确返回达到阈值原因")
    }

    @Test
    fun testWhenAllAccountsExhaustedFiveHourQuotaGetOrSelectServingAccountReturnsNull() {
        fun makeExhaustedQuota(acc: AccountInfo, family: String) = AccountQuotaSnapshot(
            accountId = acc.id,
            email = acc.email,
            fetchedAt = 100L,
            groups = listOf(
                QuotaGroup(
                    family = family,
                    label = family.replaceFirstChar { it.uppercase() },
                    displayName = "$family 模型",
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "$family-5h",
                            displayName = "五小时额度",
                            family = family,
                            window = QuotaWindow.FIVE_HOUR,
                            remainingFraction = 0.0,
                            percentage = 0,
                            isExhausted = true
                        )
                    )
                )
            )
        )

        val quotas = mapOf(
            accountA.id to makeExhaustedQuota(accountA, "gemini"),
            accountB.id to makeExhaustedQuota(accountB, "gemini"),
            accountC.id to makeExhaustedQuota(accountC, "gemini")
        )
        poolManager.quotasProvider = { quotas }

        for (strategy in listOf(AccountPoolRelayStrategy.FAILOVER_RELAY, AccountPoolRelayStrategy.ROUND_ROBIN, AccountPoolRelayStrategy.STICKY_SESSION)) {
            configStore.saveConfig(configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = strategy
                )
            ))
            assertFalse(poolManager.hasAnyAccountWithFiveHourQuota("gemini", "gemini-2.5-pro"))
            val serving = poolManager.getOrSelectServingAccount(accountA, modelId = "gemini-2.5-pro")
            assertNull(serving, "策略 $strategy 下，当全池账号 5 小时额度见底时必须返回 null，严禁回退主号继续尝试")
        }
    }

    @Test
    fun testClaudeAllAccountsFiveHourQuotaExhaustedReturnsNull() {
        fun makeClaudeQuota(acc: AccountInfo, remainingPct: Int) = AccountQuotaSnapshot(
            accountId = acc.id,
            email = acc.email,
            fetchedAt = 100L,
            groups = listOf(
                QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude 模型",
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "claude-5h",
                            displayName = "五小时额度",
                            family = "claude",
                            window = QuotaWindow.FIVE_HOUR,
                            remainingFraction = remainingPct / 100.0,
                            percentage = remainingPct,
                            isExhausted = (remainingPct <= 0)
                        )
                    )
                )
            )
        )

        poolManager.quotasProvider = {
            mapOf(
                accountA.id to makeClaudeQuota(accountA, 0),
                accountB.id to makeClaudeQuota(accountB, 0),
                accountC.id to makeClaudeQuota(accountC, 0)
            )
        }

        assertFalse(poolManager.hasAnyAccountWithFiveHourQuota("claude", "claude-3-7-sonnet"))
        val serving = poolManager.getOrSelectServingAccount(accountA, modelId = "claude-3-7-sonnet")
        assertNull(serving, "Claude 模型全池 5 小时额度见底时，必须返回 null")
    }

    @Test
    fun testBackupCandidatesFilterOutExhaustedFiveHourQuotaAccounts() {
        fun makeGeminiQuota(acc: AccountInfo, pct: Int) = AccountQuotaSnapshot(
            accountId = acc.id,
            email = acc.email,
            fetchedAt = 100L,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini 模型",
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "gemini-5h",
                            displayName = "五小时额度",
                            family = "gemini",
                            window = QuotaWindow.FIVE_HOUR,
                            remainingFraction = pct / 100.0,
                            percentage = pct,
                            isExhausted = (pct <= 0)
                        )
                    )
                )
            )
        )

        // accountA 主号 0%
        // accountB 备选 0%
        // accountC 备选 50%
        poolManager.quotasProvider = {
            mapOf(
                accountA.id to makeGeminiQuota(accountA, 0),
                accountB.id to makeGeminiQuota(accountB, 0),
                accountC.id to makeGeminiQuota(accountC, 50)
            )
        }

        val candidates = poolManager.getRankedBackupCandidates(accountA.id, modelId = "gemini-2.5-pro")
        assertEquals(1, candidates.size, "已耗尽 5 小时额度的备用账号 B 必须被排除出候选列表")
        assertEquals(accountC.id, candidates[0].id)

        // 当 C 也耗尽时，候选池为空，handle429AndSelectNext 直接返回 null
        poolManager.quotasProvider = {
            mapOf(
                accountA.id to makeGeminiQuota(accountA, 0),
                accountB.id to makeGeminiQuota(accountB, 0),
                accountC.id to makeGeminiQuota(accountC, 0)
            )
        }
        val emptyCandidates = poolManager.getRankedBackupCandidates(accountA.id, modelId = "gemini-2.5-pro")
        assertTrue(emptyCandidates.isEmpty(), "所有备选账号 5 小时额度均耗尽时，候选列表必须为空")
        val next = poolManager.handle429AndSelectNext(accountA.id, modelId = "gemini-2.5-pro")
        assertNull(next, "无任何可用备用账号时，handle429AndSelectNext 必须果断返回 null")
    }

    @Test
    fun testGeminiAndClaudeQuotaExhaustionIndependent() {
        // accountA: Gemini 50%, Claude 0%
        // accountB: Gemini 80%, Claude 0%
        // accountC: Gemini 0%, Claude 0%
        fun makeDualQuota(acc: AccountInfo, geminiPct: Int, claudePct: Int) = AccountQuotaSnapshot(
            accountId = acc.id,
            email = acc.email,
            fetchedAt = 100L,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini 模型",
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "gemini-5h",
                            displayName = "五小时额度",
                            family = "gemini",
                            window = QuotaWindow.FIVE_HOUR,
                            remainingFraction = geminiPct / 100.0,
                            percentage = geminiPct,
                            isExhausted = (geminiPct <= 0)
                        )
                    )
                ),
                QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude 模型",
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "claude-5h",
                            displayName = "五小时额度",
                            family = "claude",
                            window = QuotaWindow.FIVE_HOUR,
                            remainingFraction = claudePct / 100.0,
                            percentage = claudePct,
                            isExhausted = (claudePct <= 0)
                        )
                    )
                )
            )
        )

        poolManager.quotasProvider = {
            mapOf(
                accountA.id to makeDualQuota(accountA, 50, 0),
                accountB.id to makeDualQuota(accountB, 80, 0),
                accountC.id to makeDualQuota(accountC, 0, 0)
            )
        }

        // Gemini 依然有可用账号
        assertTrue(poolManager.hasAnyAccountWithFiveHourQuota("gemini", "gemini-2.5-pro"))
        val geminiServing = poolManager.getOrSelectServingAccount(accountA, modelId = "gemini-2.5-pro")
        assertNotNull(geminiServing)

        // Claude 全池 5 小时额度见底
        assertFalse(poolManager.hasAnyAccountWithFiveHourQuota("claude", "claude-3-7-sonnet"))
        val claudeServing = poolManager.getOrSelectServingAccount(accountA, modelId = "claude-3-7-sonnet")
        assertNull(claudeServing, "Claude 全池见底时必须返回 null，不受 Gemini 额度影响")
    }

    @Test
    fun testWhenAllAccountsWeeklyQuotaSufficientButFiveHourExhaustedReturnsNull() {
        // 关键防御测试：所有账号的周额度均为 100%，但 5 小时额度彻底归零 (0%)
        // 系统必须严格以 5 小时额度见底为判定标准，严禁因周额度充足而误判为可用
        fun makeWeeklySufficientFiveHourExhaustedQuota(acc: AccountInfo, family: String) = AccountQuotaSnapshot(
            accountId = acc.id,
            email = acc.email,
            fetchedAt = 100L,
            groups = listOf(
                QuotaGroup(
                    family = family,
                    label = family.replaceFirstChar { it.uppercase() },
                    displayName = "$family 模型",
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "$family-5h",
                            displayName = "五小时额度",
                            family = family,
                            window = QuotaWindow.FIVE_HOUR,
                            remainingFraction = 0.0,
                            percentage = 0,
                            isExhausted = true
                        ),
                        ModelQuotaInfo(
                            id = "$family-weekly",
                            displayName = "周额度",
                            family = family,
                            window = QuotaWindow.WEEKLY,
                            remainingFraction = 1.0,
                            percentage = 100,
                            isExhausted = false
                        )
                    )
                )
            )
        )

        val quotas = mapOf(
            accountA.id to makeWeeklySufficientFiveHourExhaustedQuota(accountA, "gemini"),
            accountB.id to makeWeeklySufficientFiveHourExhaustedQuota(accountB, "gemini"),
            accountC.id to makeWeeklySufficientFiveHourExhaustedQuota(accountC, "gemini")
        )
        poolManager.quotasProvider = { quotas }

        for (strategy in listOf(AccountPoolRelayStrategy.FAILOVER_RELAY, AccountPoolRelayStrategy.ROUND_ROBIN, AccountPoolRelayStrategy.STICKY_SESSION)) {
            configStore.saveConfig(configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = strategy
                )
            ))
            assertFalse(
                poolManager.hasAnyAccountWithFiveHourQuota("gemini", "gemini-2.5-pro"),
                "周额度充足但 5 小时额度见底时，hasAnyAccountWithFiveHourQuota 必须果断返回 false"
            )
            val serving = poolManager.getOrSelectServingAccount(accountA, modelId = "gemini-2.5-pro")
            assertNull(serving, "策略 $strategy 下，周额度充足但 5 小时额度见底时必须果断返回 null，严禁发起网络请求")
        }

        val emptyCandidates = poolManager.getRankedBackupCandidates(accountA.id, modelId = "gemini-2.5-pro")
        assertTrue(emptyCandidates.isEmpty(), "周额度充足但 5 小时额度见底的账号绝不能作为接力候选")
        val next = poolManager.handle429AndSelectNext(accountA.id, modelId = "gemini-2.5-pro")
        assertNull(next, "全池 5 小时见底时 handle429AndSelectNext 必须果断返回 null")
    }

    @Test
    fun testGeminiSpecificModelFiveHourIsolationBetweenProAndFlash() {
        // 账号 A: Gemini 2.5 Pro 5 小时额度为 0%，Gemini 2.5 Flash 5 小时额度为 100%
        val quotaProExhaustedFlashFull = AccountQuotaSnapshot(
            accountId = accountA.id,
            email = accountA.email,
            fetchedAt = 100L,
            models = listOf(
                ModelQuotaInfo(
                    id = "gemini-2.5-pro",
                    displayName = "Gemini 2.5 Pro",
                    family = "gemini",
                    window = QuotaWindow.FIVE_HOUR,
                    remainingFraction = 0.0,
                    percentage = 0,
                    isExhausted = true
                ),
                ModelQuotaInfo(
                    id = "gemini-2.5-flash",
                    displayName = "Gemini 2.5 Flash",
                    family = "gemini",
                    window = QuotaWindow.FIVE_HOUR,
                    remainingFraction = 1.0,
                    percentage = 100,
                    isExhausted = false
                )
            )
        )
        poolManager.quotasProvider = { mapOf(accountA.id to quotaProExhaustedFlashFull) }

        // 请求 Pro 模型时：该账号 5 小时配额已见底
        assertFalse(
            poolManager.hasFiveHourQuotaRemaining(accountA.id, "gemini", "gemini-2.5-pro"),
            "请求 gemini-2.5-pro 时，严禁因 flash 额度充足而误判 pro 仍有额度"
        )
        assertFalse(
            poolManager.hasFiveHourQuotaRemaining(accountA.id, "gemini", "models/gemini-2.5-pro"),
            "带 models/ 前缀的请求 ID 同样必须正确匹配到 pro 耗尽状态"
        )

        // 请求 Flash 模型时：该账号 5 小时配额充裕
        assertTrue(
            poolManager.hasFiveHourQuotaRemaining(accountA.id, "gemini", "gemini-2.5-flash"),
            "请求 gemini-2.5-flash 时，必须正确识别 flash 仍有可用额度"
        )
        assertTrue(
            poolManager.hasFiveHourQuotaRemaining(accountA.id, "gemini", "models/gemini-2.5-flash"),
            "带 models/ 前缀的 flash 请求同样必须正确识别为可用"
        )
    }

    @Test
    fun claudeZeroQuotaInGroupsTriggersFailoverRelayEvenIfCatalogModelsHas100Pct() {
        val hostSnapshot = AccountQuotaSnapshot(
            accountId = accountA.id,
            email = accountA.email,
            models = listOf(
                ModelQuotaInfo(
                    id = "claude-3-7-sonnet",
                    displayName = "Claude 3.7 Sonnet",
                    family = "claude",
                    window = QuotaWindow.FIVE_HOUR,
                    remainingFraction = 1.0,
                    percentage = 100,
                    isExhausted = false
                )
            ),
            groups = listOf(
                QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude",
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "claude-5h",
                            displayName = "Claude 5小时配额",
                            family = "claude",
                            window = QuotaWindow.FIVE_HOUR,
                            remainingFraction = 0.0,
                            percentage = 0,
                            isExhausted = true
                        )
                    )
                )
            )
        )

        val backupSnapshot = AccountQuotaSnapshot(
            accountId = accountB.id,
            email = accountB.email,
            models = listOf(
                ModelQuotaInfo(
                    id = "claude-3-7-sonnet",
                    displayName = "Claude 3.7 Sonnet",
                    family = "claude",
                    window = QuotaWindow.FIVE_HOUR,
                    remainingFraction = 1.0,
                    percentage = 100,
                    isExhausted = false
                )
            ),
            groups = listOf(
                QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude",
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "claude-5h",
                            displayName = "Claude 5小时配额",
                            family = "claude",
                            window = QuotaWindow.FIVE_HOUR,
                            remainingFraction = 1.0,
                            percentage = 100,
                            isExhausted = false
                        )
                    )
                )
            )
        )

        poolManager.quotasProvider = {
            mapOf(
                accountA.id to hostSnapshot,
                accountB.id to backupSnapshot
            )
        }

        assertTrue(
            poolManager.isAccountBelowThreshold(accountA.id, "claude-3-7-sonnet"),
            "主号 Claude 额度降为 0% 时，isAccountBelowThreshold 必须返回 true"
        )
        assertFalse(
            poolManager.hasFiveHourQuotaRemaining(accountA.id, "claude", "claude-3-7-sonnet"),
            "主号 Claude 额度降为 0% 时，hasFiveHourQuotaRemaining 必须返回 false"
        )

        val selected = poolManager.getOrSelectServingAccount(
            hostAccount = accountA,
            modelId = "claude-3-7-sonnet"
        )
        assertNotNull(selected)
        assertEquals(accountB.id, selected.id, "主号 Claude 0% 时，智能接力必须选择健康的备用账号")
    }
}
