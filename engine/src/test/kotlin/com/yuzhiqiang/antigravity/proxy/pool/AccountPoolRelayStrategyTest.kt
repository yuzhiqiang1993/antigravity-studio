package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.services.auth.HostActiveStateHolder
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Before
import org.junit.Test
import java.io.File
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

class AccountPoolRelayStrategyTest {

    private lateinit var tempDir: File
    private lateinit var accountStore: AccountStore
    private lateinit var configStore: ConfigStore
    private lateinit var poolManager: AccountPoolManager
    private val quotaSnapshotsFlow = MutableStateFlow<Map<String, AccountQuotaSnapshot>>(emptyMap())
    private val hostActiveState = HostActiveStateHolder()

    private var AccountPoolManager.quotasProvider: () -> Map<String, AccountQuotaSnapshot>
        get() = { quotaSnapshotsFlow.value }
        set(value) { quotaSnapshotsFlow.value = value() }

    private val hostAccount = AccountInfo(
        id = "acc_host",
        profile = AccountProfile(name = "Host User", email = "host@example.com", tier = AccountTier.PRO),
        tokens = OAuthTokens(accessToken = "token_host", refreshToken = "refresh_host", expiryTimestamp = 9999999999L),
        isActive = true
    )

    private val backup1 = AccountInfo(
        id = "acc_backup1",
        profile = AccountProfile(name = "Backup 1", email = "backup1@example.com", tier = AccountTier.PRO),
        tokens = OAuthTokens(accessToken = "token_backup1", refreshToken = "refresh_backup1", expiryTimestamp = 9999999999L)
    )

    private val backup2 = AccountInfo(
        id = "acc_backup2",
        profile = AccountProfile(name = "Backup 2", email = "backup2@example.com", tier = AccountTier.PRO),
        tokens = OAuthTokens(accessToken = "token_backup2", refreshToken = "refresh_backup2", expiryTimestamp = 9999999999L)
    )

    @Before
    fun setUp() {
        runBlocking {
            tempDir = File.createTempFile("relay_strategy_test_", "")
            tempDir.delete()
            tempDir.mkdirs()

            accountStore = AccountStore(customRootDir = tempDir)
            configStore = ConfigStore(customRootDir = tempDir)

            accountStore.upsertAccount(hostAccount)
            accountStore.upsertAccount(backup1)
            accountStore.upsertAccount(backup2)

            hostActiveState.updateIdeActiveEmail(hostAccount.email)
            quotaSnapshotsFlow.value = emptyMap()

            poolManager = AccountPoolManager(
                accountStore = accountStore,
                configStore = configStore,
                googleAuthService = GoogleAuthService(),
                quotaSnapshots = quotaSnapshotsFlow,
                hostActiveState = hostActiveState,
                parentSessionQuery = { com.yuzhiqiang.antigravity.session.data.source.ParentSessionResolver.resolveCached(it) }
            )
        }
    }

    @After
    fun tearDown() {
        runBlocking {
            poolManager.closeAndJoin()
        }
        tempDir.deleteRecursively()
    }

    private fun mockSnapshot(accountId: String, percentage: Int, weeklyPercentage: Int? = null): AccountQuotaSnapshot {
        val family = "gemini"
        val buckets = mutableListOf(
            ModelQuotaInfo(
                id = "$family-5h",
                displayName = "五小时额度",
                family = family,
                window = QuotaWindow.FIVE_HOUR,
                remainingFraction = percentage / 100.0,
                percentage = percentage
            )
        )
        if (weeklyPercentage != null) {
            buckets.add(
                ModelQuotaInfo(
                    id = "$family-weekly",
                    displayName = "周额度",
                    family = family,
                    window = QuotaWindow.WEEKLY,
                    remainingFraction = weeklyPercentage / 100.0,
                    percentage = weeklyPercentage
                )
            )
        }
        return AccountQuotaSnapshot(
            accountId = accountId,
            email = "$accountId@example.com",
            tier = AccountTier.PRO,
            isPro = true,
            groups = listOf(
                QuotaGroup(
                    family = family,
                    label = "Gemini",
                    displayName = "Gemini",
                    buckets = buckets
                )
            ),
            fetchedAt = System.currentTimeMillis()
        )
    }

    @Test
    fun testRoundRobinDistributesFromFirstRequestEvenWhenHostIsHealthy() {
        // 配置为负载均衡策略，主号配额 100% 充足
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.ROUND_ROBIN,
                    candidateMinPercent = 15
                )
            )
        }

        poolManager.quotasProvider = {
            mapOf(
                hostAccount.id to mockSnapshot(hostAccount.id, 100),
                backup1.id to mockSnapshot(backup1.id, 90),
                backup2.id to mockSnapshot(backup2.id, 80)
            )
        }

        val requestedIds = mutableListOf<String>()
        repeat(6) {
            val account = poolManager.getOrSelectServingAccount(
                hostAccount = hostAccount,
                modelId = "gemini-2.5-pro"
            )
            assertNotNull(account)
            requestedIds.add(account.id)
        }

        // 验证：6 笔请求在 host, backup1, backup2 之间平滑轮询（每个账号均被分发到 2 次）
        assertEquals(2, requestedIds.count { it == hostAccount.id })
        assertEquals(2, requestedIds.count { it == backup1.id })
        assertEquals(2, requestedIds.count { it == backup2.id })
    }

    @Test
    fun testStickySessionBindsPerSessionFromFirstRequest() {
        // 配置为会话隔离策略
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.STICKY_SESSION,
                    candidateMinPercent = 15
                )
            )
        }

        poolManager.quotasProvider = {
            mapOf(
                hostAccount.id to mockSnapshot(hostAccount.id, 100),
                backup1.id to mockSnapshot(backup1.id, 95),
                backup2.id to mockSnapshot(backup2.id, 90)
            )
        }

        // Session 1 首次请求
        val accSession1Req1 = poolManager.getOrSelectServingAccount(
            hostAccount = hostAccount,
            modelId = "gemini-2.5-pro",
            sessionId = "session-1"
        )
        assertNotNull(accSession1Req1)

        // Session 1 后续多次请求，应当严格锁定在同一账号
        val accSession1Req2 = poolManager.getOrSelectServingAccount(
            hostAccount = hostAccount,
            modelId = "gemini-2.5-pro",
            sessionId = "session-1"
        )
        assertEquals(accSession1Req1.id, accSession1Req2?.id)

        // Session 2 首次请求，应分配新账号
        val accSession2Req1 = poolManager.getOrSelectServingAccount(
            hostAccount = hostAccount,
            modelId = "gemini-2.5-pro",
            sessionId = "session-2"
        )
        assertNotNull(accSession2Req1)
        assertNotEquals(accSession1Req1.id, accSession2Req1.id)

        // Session 2 后续请求，依然粘性绑定该账号
        val accSession2Req2 = poolManager.getOrSelectServingAccount(
            hostAccount = hostAccount,
            modelId = "gemini-2.5-pro",
            sessionId = "session-2"
        )
        assertEquals(accSession2Req1.id, accSession2Req2?.id)
    }

    @Test
    fun testFailoverRelayUsesHostUntilThresholdReached() {
        // 配置为主备接力策略（阈值 5%）
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                    enablePreemptiveRelay = true,
                    preemptiveThresholdPercent = 5,
                    candidateMinPercent = 15
                )
            )
        }

        // 1. 主号健康 (80% > 5%) -> 严格走主号
        poolManager.quotasProvider = {
            mapOf(
                hostAccount.id to mockSnapshot(hostAccount.id, 80),
                backup1.id to mockSnapshot(backup1.id, 90)
            )
        }
        val acc1 = poolManager.getOrSelectServingAccount(
            hostAccount = hostAccount,
            modelId = "gemini-2.5-pro"
        )
        assertEquals(hostAccount.id, acc1?.id)

        // 2. 主号告急 (3% <= 5%) -> 自动切至高余量备用号
        poolManager.quotasProvider = {
            mapOf(
                hostAccount.id to mockSnapshot(hostAccount.id, 3),
                backup1.id to mockSnapshot(backup1.id, 90)
            )
        }
        val acc2 = poolManager.getOrSelectServingAccount(
            hostAccount = hostAccount,
            modelId = "gemini-2.5-pro"
        )
        assertEquals(backup1.id, acc2?.id)
    }

    @Test
    fun testWeeklyQuotaPreferredOverFiveHourQuota() {
        // 配置为主备接力策略（阈值 5%）
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                    enablePreemptiveRelay = true,
                    preemptiveThresholdPercent = 5
                )
            )
        }

        // 主号额度告急 (3% <= 5%)
        // Backup 1: 周额度 90%，5 小时额度 20%
        // Backup 2: 周额度 40%，5 小时额度 95%
        // 核心规则：周额度不可再生硬顶优先，backup1 (周额度 90%) 应当胜出
        poolManager.quotasProvider = {
            mapOf(
                hostAccount.id to mockSnapshot(hostAccount.id, percentage = 3, weeklyPercentage = 3),
                backup1.id to mockSnapshot(backup1.id, percentage = 20, weeklyPercentage = 90),
                backup2.id to mockSnapshot(backup2.id, percentage = 95, weeklyPercentage = 40)
            )
        }

        val selected = poolManager.getOrSelectServingAccount(
            hostAccount = hostAccount,
            modelId = "gemini-2.5-pro"
        )
        assertNotNull(selected)
        assertEquals(backup1.id, selected.id, "周额度 90% 的 backup1 应当优先于周额度 40% 的 backup2")
    }

    @Test
    fun testLastGaspModePrefersHostWhenAllAccountsBelowThreshold() {
        // 全池账号额度均低于 5% 阈值
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                    enablePreemptiveRelay = true,
                    preemptiveThresholdPercent = 5
                )
            )
        }

        // 主号 5h 剩余 3%（> 0%，仍有可用额度）
        // 备用号 1 和 2 也只有 2% 和 1%
        poolManager.quotasProvider = {
            mapOf(
                hostAccount.id to mockSnapshot(hostAccount.id, percentage = 3, weeklyPercentage = 2),
                backup1.id to mockSnapshot(backup1.id, percentage = 2, weeklyPercentage = 2),
                backup2.id to mockSnapshot(backup2.id, percentage = 1, weeklyPercentage = 1)
            )
        }

        val selected = poolManager.getOrSelectServingAccount(
            hostAccount = hostAccount,
            modelId = "gemini-2.5-pro"
        )
        assertNotNull(selected)
        // 榨干模式首要原则：没有任何健康账号时，优先使用主号剩余的 5 小时额度
        assertEquals(hostAccount.id, selected.id)
    }

    @Test
    fun testLastGaspModeFallsBackToBackupWhenHostIsFullyExhausted() {
        // 全池账号额度均低于 5% 阈值，且主账号 5 小时额度彻底耗尽 (0%)
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                    enablePreemptiveRelay = true,
                    preemptiveThresholdPercent = 5
                )
            )
        }

        // 主号 5h 剩余 0%（已耗尽）
        // Backup 1 5h 剩余 4%（>0%）
        // Backup 2 5h 剩余 1%（>0%）
        poolManager.quotasProvider = {
            mapOf(
                hostAccount.id to mockSnapshot(hostAccount.id, percentage = 0, weeklyPercentage = 0),
                backup1.id to mockSnapshot(backup1.id, percentage = 4, weeklyPercentage = 2),
                backup2.id to mockSnapshot(backup2.id, percentage = 1, weeklyPercentage = 1)
            )
        }

        val selected = poolManager.getOrSelectServingAccount(
            hostAccount = hostAccount,
            modelId = "gemini-2.5-pro"
        )
        assertNotNull(selected)
        // 榨干模式兜底原则：主号 0 额度时，调度 5 小时额度最大的备用账号顶上
        assertEquals(backup1.id, selected.id)
    }

    @Test
    fun testHealthyRoutingPoolIncludesHostAndBackupsAboveThreshold() {
        // 配置为负载均衡策略，阈值 5%
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.ROUND_ROBIN,
                    enablePreemptiveRelay = true,
                    preemptiveThresholdPercent = 5
                )
            )
        }

        // 主号 50% (>5%)，Backup 1 60% (>5%)，Backup 2 3% (<=5% 低于红线)
        poolManager.quotasProvider = {
            mapOf(
                hostAccount.id to mockSnapshot(hostAccount.id, percentage = 50),
                backup1.id to mockSnapshot(backup1.id, percentage = 60),
                backup2.id to mockSnapshot(backup2.id, percentage = 3)
            )
        }

        val pool = poolManager.getHealthyRoutingPool(hostAccount, "gemini-2.5-pro")
        assertEquals(2, pool.size)
        assertTrue(pool.any { it.id == hostAccount.id }, "健康宿主主号应当参与平滑分流池")
        assertTrue(pool.any { it.id == backup1.id }, "高于阈值的备用号应当在池中")
        assertTrue(pool.none { it.id == backup2.id }, "低于阈值的备用号不应在健康路由池中")
    }

    @Test
    fun testRoundRobinAndStickyDoNotPolluteHostServingAccounts() {
        // 1. 负载均衡模式：分发请求后，hostServingAccounts 必须保持为空，不能标记主号挂起
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.ROUND_ROBIN
                )
            )
        }
        poolManager.quotasProvider = {
            mapOf(
                hostAccount.id to mockSnapshot(hostAccount.id, 100),
                backup1.id to mockSnapshot(backup1.id, 100)
            )
        }
        poolManager.getOrSelectServingAccount(hostAccount = hostAccount, modelId = "gemini-2.5-pro")
        assertTrue(poolManager.hostServingAccounts.value.isEmpty(), "负载均衡模式下严禁将主号标记为接力代跑/挂起")

        // 2. 会话隔离模式：分配会话后，hostServingAccounts 为空，而 sessionServingAccounts 正确记录会话绑定
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.STICKY_SESSION
                )
            )
        }
        val accSession1 = poolManager.getOrSelectServingAccount(
            hostAccount = hostAccount,
            modelId = "gemini-2.5-pro",
            sessionId = "session-alpha"
        )
        assertNotNull(accSession1)
        assertTrue(poolManager.hostServingAccounts.value.isEmpty(), "会话隔离模式下严禁将主号标记为接力代跑/挂起")
        assertEquals(accSession1.id, poolManager.sessionServingAccounts.value["session-alpha:gemini"])
    }

    @Test
    fun testSwitchingStrategyClearsOutdatedRelayAndSessionState() {
        // 先在主备接力模式下制造一次接力代跑
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                    enablePreemptiveRelay = true,
                    preemptiveThresholdPercent = 5
                )
            )
        }
        poolManager.quotasProvider = {
            mapOf(
                hostAccount.id to mockSnapshot(hostAccount.id, 0),
                backup1.id to mockSnapshot(backup1.id, 90)
            )
        }
        val serving = poolManager.getOrSelectServingAccount(hostAccount = hostAccount, modelId = "gemini-2.5-pro")
        assertEquals(backup1.id, serving?.id)
        assertEquals(backup1.id, poolManager.hostServingAccounts.value[hostAccount.id])

        // 切换到会话隔离模式并执行 checkAndRestoreHostRelay
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = it.accountPoolRelayConfig.copy(
                    strategy = AccountPoolRelayStrategy.STICKY_SESSION
                )
            )
        }
        poolManager.checkAndRestoreHostRelay()
        assertTrue(poolManager.hostServingAccounts.value.isEmpty(), "切换策略后历史接力映射必须被安全清除")
    }

    @Test
    fun testDisablingRelayClearsOutdatedRelayAndSessionState() {
        // 1. 在会话隔离模式下为会话绑定账号
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.STICKY_SESSION
                )
            )
        }
        poolManager.quotasProvider = {
            mapOf(hostAccount.id to mockSnapshot(hostAccount.id, 100))
        }
        val serving = poolManager.getOrSelectServingAccount(hostAccount = hostAccount, sessionId = "session-test")
        assertNotNull(serving)
        assertFalse(poolManager.sessionServingAccounts.value.isEmpty(), "会话隔离应建立有效绑定")

        // 2. 停用调度策略
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = it.accountPoolRelayConfig.copy(enabled = false)
            )
        }
        poolManager.checkAndRestoreHostRelay()
        assertTrue(poolManager.sessionServingAccounts.value.isEmpty(), "停用调度后会话绑定映射必须被安全清除")
        assertTrue(poolManager.hostServingAccounts.value.isEmpty(), "停用调度后接力代跑映射必须保持为空")
    }

    @Test
    fun testStickySessionWithoutSessionIdDoesNotCreateBinding() {
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.STICKY_SESSION
                )
            )
        }
        poolManager.quotasProvider = {
            mapOf(hostAccount.id to mockSnapshot(hostAccount.id, 100))
        }

        // 无 sessionId，即使带有 clientSource = "Antigravity 2.0"，绝不创建绑定
        val serving = poolManager.getOrSelectServingAccount(
            hostAccount = hostAccount,
            clientSource = "Antigravity 2.0",
            sessionId = null
        )
        assertNotNull(serving)
        assertTrue(poolManager.sessionServingAccounts.value.isEmpty(), "无会话ID的请求严禁退化生成伪会话绑定")
    }

    @Test
    fun testStickySessionAuxiliaryTaskDoesNotPolluteSessionBindings() {
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.STICKY_SESSION
                )
            )
        }
        poolManager.quotasProvider = {
            mapOf(hostAccount.id to mockSnapshot(hostAccount.id, 100))
        }

        // 1. 未绑定会话时的后台辅助任务（如临时标题生成），不会产生新的独立会话绑定
        val serving = poolManager.getOrSelectServingAccount(
            hostAccount = hostAccount,
            sessionId = "temp-uuid-title-gen",
            isAuxiliaryTask = true
        )
        assertNotNull(serving)
        assertTrue(poolManager.sessionServingAccounts.value.isEmpty(), "后台辅助任务严禁创建独立会话绑定")

        // 2. 正常会话绑定后，该会话发起的辅助任务（如搜索/终端判断）应直接复用已绑定的账号
        val realSessionAccount = poolManager.getOrSelectServingAccount(
            hostAccount = hostAccount,
            sessionId = "real-session-1",
            isAuxiliaryTask = false
        )
        assertNotNull(realSessionAccount)
        assertEquals(1, poolManager.sessionServingAccounts.value.size)

        val auxSessionAccount = poolManager.getOrSelectServingAccount(
            hostAccount = hostAccount,
            sessionId = "real-session-1",
            isAuxiliaryTask = true
        )
        assertEquals(realSessionAccount.id, auxSessionAccount?.id, "辅助任务应无缝复用所属会话已绑定的账号")
        assertEquals(1, poolManager.sessionServingAccounts.value.size)
    }

    @Test
    fun testStickySessionSubagentInheritsParentAccount() {
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.STICKY_SESSION
                )
            )
        }
        poolManager.quotasProvider = {
            mapOf(
                hostAccount.id to mockSnapshot(hostAccount.id, 100),
                backup1.id to mockSnapshot(backup1.id, 100),
                backup2.id to mockSnapshot(backup2.id, 100)
            )
        }

        val parentSessionId = "parent-task-session-123"
        val subagentSessionId = "subagent-worker-456"

        // 注册父子会话关系
        com.yuzhiqiang.antigravity.session.data.source.ParentSessionResolver.registerParent(
            childSessionId = subagentSessionId,
            parentSessionId = parentSessionId
        )

        // 1. 父会话发起请求，分配账号
        val parentServing = poolManager.getOrSelectServingAccount(
            hostAccount = hostAccount,
            sessionId = parentSessionId,
            modelId = "gemini-2.5-pro"
        )
        assertNotNull(parentServing)

        // 2. 子代理发起请求，应自动继承父会话绑定的账号
        val subagentServing = poolManager.getOrSelectServingAccount(
            hostAccount = hostAccount,
            sessionId = subagentSessionId,
            modelId = "gemini-2.5-pro"
        )
        assertNotNull(subagentServing)
        assertEquals(parentServing.id, subagentServing.id, "子代理会话必须优先继承宿主父会话的绑定账号")

        // 验证父会话在映射表中正确记录绑定，而子代理穿透后不在映射表中产生冗余独立条目
        assertEquals(parentServing.id, poolManager.sessionServingAccounts.value["$parentSessionId:gemini"])
        kotlin.test.assertNull(poolManager.sessionServingAccounts.value["$subagentSessionId:gemini"], "子代理会话穿透为父会话维度，严禁在映射表中产生冗余独立条目")
    }
}
