package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.contracts.port.FakeConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.FakePoolAccountOperations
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
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Before
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

class AccountPoolRelayStrategyTest {

    private lateinit var accountOperations: FakePoolAccountOperations
    private lateinit var configStore: FakeConfigRepository
    private lateinit var poolManager: AccountPoolManager
    private val parentMap = mutableMapOf<String, String>()
    private val quotaSnapshotsFlow = MutableStateFlow<Map<String, AccountQuotaSnapshot>>(emptyMap())
    private val weeklyResetEpochSeconds = System.currentTimeMillis() / 1000L + 7 * 86400L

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
            accountOperations = FakePoolAccountOperations(
                accounts = listOf(hostAccount, backup1, backup2),
                activeAccount = hostAccount
            )
            accountOperations.updateIdeActiveEmail(hostAccount.email)
            configStore = FakeConfigRepository()
            quotaSnapshotsFlow.value = emptyMap()

            poolManager = AccountPoolManager(
                accountOperations = accountOperations,
                configRepository = configStore,
                quotaSnapshots = quotaSnapshotsFlow,
                parentSessionQuery = { parentMap[it] }
            )
        }
    }

    @After
    fun tearDown() {
        runBlocking {
            poolManager.closeAndJoin()
        }
        parentMap.clear()
    }

    private fun mockSnapshot(accountId: String, percentage: Int, weeklyPercentage: Int? = 80): AccountQuotaSnapshot {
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
                    percentage = weeklyPercentage,
                    resetTimeEpochSeconds = weeklyResetEpochSeconds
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
                    candidateMinPercent = 5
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
    fun testFailoverTieBreaksEqualWeeklyResetByWeeklyRemaining() {
        // 配置为主备接力策略（阈值 5%）
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                    candidateMinPercent = 5
                )
            )
        }

        // 主号额度告急 (3% <= 5%)
        // Backup 1: 周额度 90%，5 小时额度 20%
        // Backup 2: 周额度 40%，5 小时额度 95%
        // 两个备用号重置时间相同，按周余量打平时 backup1 (90%) 应当胜出。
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
    fun testFailoverReturnsNoAccountWhenAllAccountsBelowThreshold() {
        // 全池账号额度均低于 5% 阈值
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                    candidateMinPercent = 5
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
        kotlin.test.assertNull(selected, "所有账号都低于准入阈值时，故障转移不放宽门槛")
    }

    @Test
    fun testFailoverReturnsNoAccountWhenNoBackupMeetsThreshold() {
        // 全池账号额度均低于 5% 阈值，且主账号 5 小时额度彻底耗尽 (0%)
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                    candidateMinPercent = 5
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
        kotlin.test.assertNull(selected, "备用号低于准入阈值时，不选择低额账号兜底")
    }

    @Test
    fun testHealthyRoutingPoolIncludesHostAndBackupsAboveThreshold() {
        // 配置为负载均衡策略，阈值 5%
        configStore.updateConfig {
            it.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    strategy = AccountPoolRelayStrategy.ROUND_ROBIN,
                    candidateMinPercent = 5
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
                    candidateMinPercent = 5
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
        parentMap[subagentSessionId] = parentSessionId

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

    @Test
    fun testCandidateThresholdFiltersLowQuotaAccountsAcrossAllStrategies() = runBlocking {
        // 宿主耗尽 (0%)，备用号 1 处于濒死区 (4% <= 默认门槛 5%)，备用号 2 健康充裕 (50%)
        val quotaHost = mockSnapshot(hostAccount.id, percentage = 0, weeklyPercentage = 80)
        val quotaBackup1 = mockSnapshot(backup1.id, percentage = 4, weeklyPercentage = 80)
        val quotaBackup2 = mockSnapshot(backup2.id, percentage = 50, weeklyPercentage = 80)
        poolManager.quotasProvider = { mapOf(hostAccount.id to quotaHost, backup1.id to quotaBackup1, backup2.id to quotaBackup2) }

        // 1. FAILOVER_RELAY：宿主耗尽，备用号 1 因低于 5% 门槛被排除，必须选备用号 2
        configStore.saveConfig(configStore.currentConfig.copy(accountPoolRelayConfig = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.FAILOVER_RELAY, candidateMinPercent = 5)))
        val failoverServing = poolManager.getOrSelectServingAccount(hostAccount, modelId = "gemini-2.5-pro")
        assertEquals(backup2.id, failoverServing?.id, "故障转移必须跳过低于门槛的 backup1 (4%)，选择合格的 backup2")

        // 2. STICKY_SESSION：新会话独占绑定，必须跳过低于 5% 门槛的 backup1，精准绑定 backup2
        configStore.saveConfig(configStore.currentConfig.copy(accountPoolRelayConfig = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.STICKY_SESSION, candidateMinPercent = 5)))
        val stickyServing = poolManager.getOrSelectServingAccount(hostAccount, sessionId = "session_thresh_1", modelId = "gemini-2.5-pro")
        assertEquals(backup2.id, stickyServing?.id, "会话隔离必须跳过低于门槛的 backup1 (4%)，精准绑定至 backup2 (50%)")

        // 3. ROUND_ROBIN：轮询池只应包含满足门槛的 backup2
        configStore.saveConfig(configStore.currentConfig.copy(accountPoolRelayConfig = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.ROUND_ROBIN, candidateMinPercent = 5)))
        for (i in 1..3) {
            val rrServing = poolManager.getOrSelectServingAccount(hostAccount, modelId = "gemini-2.5-pro")
            assertEquals(backup2.id, rrServing?.id, "负载均衡必须将低于门槛的 backup1 移出轮询队列，仅调度 backup2")
        }

        // 4. RESET_FIRST：全池竞价必须跳过低于 5% 门槛的 backup1，精准选出 backup2
        configStore.saveConfig(configStore.currentConfig.copy(accountPoolRelayConfig = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.RESET_FIRST, candidateMinPercent = 5)))
        val expiringServing = poolManager.getOrSelectServingAccount(hostAccount, modelId = "gemini-2.5-pro")
        assertEquals(backup2.id, expiringServing?.id, "重置优先必须跳过低于门槛的 backup1 (4%)，精准选出 backup2 (50%)")
    }

    @Test
    fun testFailoverDoesNotRelaxThresholdWhenNoStandbyQualifies() = runBlocking {
        // 极端场景：全池所有账号配额均低于 5% 门槛（宿主 0%，backup1 剩余 4%，backup2 剩余 2%）
        val quotaHost = mockSnapshot(hostAccount.id, percentage = 0, weeklyPercentage = 80)
        val quotaBackup1 = mockSnapshot(backup1.id, percentage = 4, weeklyPercentage = 80)
        val quotaBackup2 = mockSnapshot(backup2.id, percentage = 2, weeklyPercentage = 80)
        poolManager.quotasProvider = { mapOf(hostAccount.id to quotaHost, backup1.id to quotaBackup1, backup2.id to quotaBackup2) }

        // 1. 故障转移在没有合格备用号时返回无可用账号。
        configStore.saveConfig(configStore.currentConfig.copy(accountPoolRelayConfig = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.FAILOVER_RELAY, candidateMinPercent = 5)))
        val failoverServing = poolManager.getOrSelectServingAccount(hostAccount, modelId = "gemini-2.5-pro")
        kotlin.test.assertNull(failoverServing, "全池低于门槛时不放宽故障转移准入规则")

        // 2. 负载均衡与会话隔离也自适应退守使用非零账号，不抛空
        configStore.saveConfig(configStore.currentConfig.copy(accountPoolRelayConfig = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.ROUND_ROBIN, candidateMinPercent = 5)))
        val rrFallback = poolManager.getOrSelectServingAccount(hostAccount, modelId = "gemini-2.5-pro")
        assertNotNull(rrFallback, "负载均衡在全池见底时必须退守使用非零账号响应")
        assertTrue(rrFallback.id == backup1.id || rrFallback.id == backup2.id)

        // 3. backup2 恢复到阈值以上后，立即重新参与故障转移候选排序。
        val recoveredBackup2 = mockSnapshot(backup2.id, percentage = 100, weeklyPercentage = 80)
        poolManager.quotasProvider = { mapOf(hostAccount.id to quotaHost, backup1.id to quotaBackup1, backup2.id to recoveredBackup2) }

        configStore.saveConfig(configStore.currentConfig.copy(accountPoolRelayConfig = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.FAILOVER_RELAY, candidateMinPercent = 5)))
        // 触发健康检查与候选重算
        poolManager.checkAndRestoreHostRelay()
        val restoredServing = poolManager.getOrSelectServingAccount(hostAccount, modelId = "gemini-2.5-pro")
        assertEquals(backup2.id, restoredServing?.id, "账号恢复至阈值以上后应重新参与故障转移候选排序")
    }

    @Test
    fun testWeeklyExhaustedAccountIsSkippedWhenNoEligibleBackupExists() = runBlocking {
        val quotaHostWeeklyExhausted = mockSnapshot(hostAccount.id, percentage = 90, weeklyPercentage = 0)
        val quotaBackupLow = mockSnapshot(backup1.id, percentage = 4, weeklyPercentage = 4)
        val quotaBackup2Exhausted = mockSnapshot(backup2.id, percentage = 0, weeklyPercentage = 80)

        poolManager.quotasProvider = {
            mapOf(
                hostAccount.id to quotaHostWeeklyExhausted,
                backup1.id to quotaBackupLow,
                backup2.id to quotaBackup2Exhausted
            )
        }
        configStore.saveConfig(configStore.currentConfig.copy(accountPoolRelayConfig = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.FAILOVER_RELAY, candidateMinPercent = 5)))

        // 主号周额度为零，备用号也分别因低于 5h 门槛或 5h 耗尽而不合格。
        val selected = poolManager.getOrSelectServingAccount(hostAccount, modelId = "gemini-2.5-pro")
        kotlin.test.assertNull(selected, "无合格备用号时不选择周额度为零或低于 5h 门槛的账号")
    }
}
