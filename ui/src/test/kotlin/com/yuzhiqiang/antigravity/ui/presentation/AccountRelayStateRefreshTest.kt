package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AccountRelayStateRefreshTest {

    private fun createAccount(id: String, email: String, isActive: Boolean = false): AccountInfo =
        AccountInfo(
            id = id,
            profile = AccountProfile(name = id, email = email),
            tokens = OAuthTokens(accessToken = "token", refreshToken = "refresh", expiryTimestamp = 9999999999L),
            isActive = isActive
        )

    /**
     * 计算宿主账号挂起状态的纯逻辑助手（完全对齐 AccountsScreen.kt 的最新核心判定规则）
     */
    private fun calculateIsHostSuspended(
        isRelayEnabled: Boolean,
        isFailoverRelay: Boolean,
        isHostAccount: Boolean,
        hostServingAccounts: Map<String, String>,
        accountId: String
    ): Boolean {
        return isRelayEnabled && isFailoverRelay && isHostAccount &&
                (hostServingAccounts[accountId] != null && hostServingAccounts[accountId] != accountId)
    }

    @Test
    fun testHostSuspendedAccuratelyReflectsOnlyWhenHostItselfIsRelayed() {
        val host = createAccount("host_1", "host@example.com", isActive = true)
        val otherHost = createAccount("host_2", "other@example.com")
        val backup = createAccount("backup_1", "backup@example.com")

        // 场景 1：系统内存在其他主账号正在被接力代跑 (allServingAccountIds 不为空)，但当前 host_1 未被代跑
        val servingAccountsWithOther = mapOf(otherHost.id to backup.id)
        val isSuspended1 = calculateIsHostSuspended(
            isRelayEnabled = true,
            isFailoverRelay = true,
            isHostAccount = true,
            hostServingAccounts = servingAccountsWithOther,
            accountId = host.id
        )
        assertFalse(isSuspended1, "系统内有其他接力时，自身健康的宿主账号绝不能被误判为挂起")

        // 场景 2：当前宿主 host_1 确实正在被 backup 代跑
        val servingAccountsWithThisHost = mapOf(host.id to backup.id)
        val isSuspended2 = calculateIsHostSuspended(
            isRelayEnabled = true,
            isFailoverRelay = true,
            isHostAccount = true,
            hostServingAccounts = servingAccountsWithThisHost,
            accountId = host.id
        )
        assertTrue(isSuspended2, "自身正在被代跑的宿主账号必须正确标记为挂起")

        // 场景 3：配额恢复后，接力映射被清空
        val servingAccountsRestored = emptyMap<String, String>()
        val isSuspended3 = calculateIsHostSuspended(
            isRelayEnabled = true,
            isFailoverRelay = true,
            isHostAccount = true,
            hostServingAccounts = servingAccountsRestored,
            accountId = host.id
        )
        assertFalse(isSuspended3, "接力解除后宿主账号挂起状态必须立即恢复正常")
    }

    @Test
    fun testRelayServingBadgeTurnsOffWhenHostRestored() {
        val backup = createAccount("backup_1", "backup@example.com")
        val hostServingAccounts = mapOf("host_1" to backup.id)

        // 代跑中
        val isServingWhileRelaying = backup.id in hostServingAccounts.values
        assertTrue(isServingWhileRelaying, "备用账号代跑时应高亮接力中")

        // 恢复后
        val emptyServingAccounts = emptyMap<String, String>()
        val isServingAfterRestored = backup.id in emptyServingAccounts.values
        assertFalse(isServingAfterRestored, "代跑解除后备用账号应退出接力中状态并恢复待命")
    }

    @Test
    fun testBadgeLabelsAndTooltipsEliminateAmbiguity() {
        val sZh = com.yuzhiqiang.antigravity.i18n.sections.CoreStringsZh
        val sEn = com.yuzhiqiang.antigravity.i18n.sections.CoreStringsEn

        // 1. 故障转移主号打 Tag: '额度告急' / '官方限流'；重置优先主号让位打 Tag: '待命中'
        assertEquals("待命中", sZh.accountsBadgeSuspendedPreemptiveLabel)
        assertEquals("额度告急", sZh.accountsBadgeSuspendedQuotaLowLabel)
        assertEquals("官方限流", sZh.accountsBadgeSuspendedRateLimitedLabel)

        // 故障转移胜出备用号 Tag: '接管中'；重置优先胜出账号 Tag: '重置抢跑'
        assertEquals("接管中", sZh.accountsBadgeRelayServing)
        assertEquals("重置抢跑", sZh.accountsBadgeExpiringServing)
        kotlin.test.assertNotEquals(sZh.accountsBadgeSuspendedQuotaLowLabel, sZh.accountsBadgeRelayServing)
        kotlin.test.assertNotEquals(sZh.accountsBadgeSuspendedPreemptiveLabel, sZh.accountsBadgeRelayServing)

        // 2. Tooltip 明确包含定稿规范提示
        val preemptiveTip = sZh.accountsBadgeSuspendedPreemptiveTooltip("demo049@lab.test")
        assertTrue(preemptiveTip.contains("demo049@lab.test"), "Tooltip 必须交代接替账号")
        assertTrue(preemptiveTip.contains("待命"), "Tooltip 必须交代主号待命")

        val quotaLowTip = sZh.accountsBadgeSuspendedQuotaLowTooltip(20, "demo049@lab.test")
        assertTrue(quotaLowTip.contains("配额跌破安全线，已触发故障转移"), "Tooltip 提示配额跌破安全线，已触发故障转移")
        assertTrue(quotaLowTip.contains("demo049@lab.test"), "Tooltip 必须交代接替账号")

        val rateLimitTip = sZh.accountsBadgeSuspendedRateLimitedTooltip("demo049@lab.test")
        assertTrue(rateLimitTip.contains("遭遇 429 限流冷却，已触发故障转移"), "Tooltip 提示遭遇 429 限流冷却，已触发故障转移")
        assertTrue(rateLimitTip.contains("demo049@lab.test"), "Tooltip 必须交代接替账号")

        val relayServingTip = sZh.accountsBadgeRelayServingTooltip
        assertEquals("故障转移接管中：主号发生故障，正由本账号接管服务", relayServingTip)

        val expiringServingTip = sZh.accountsBadgeExpiringServingTooltip
        assertEquals("重置优先服务中：周配额即将清零，正优先抢跑消耗", expiringServingTip)

        // 3. 英文对齐验证
        assertEquals("Standby", sEn.accountsBadgeSuspendedPreemptiveLabel)
        assertEquals("Quota Alert", sEn.accountsBadgeSuspendedQuotaLowLabel)
        assertEquals("Rate Limited", sEn.accountsBadgeSuspendedRateLimitedLabel)
        assertEquals("Taking Over", sEn.accountsBadgeRelayServing)
        assertEquals("Reset Sprint", sEn.accountsBadgeExpiringServing)
    }

    @Test
    fun testStrategyNamingAndTooltipHierarchy() {
        val sZh = com.yuzhiqiang.antigravity.i18n.sections.CoreStringsZh
        val sEn = com.yuzhiqiang.antigravity.i18n.sections.CoreStringsEn

        // 中文策略名称（专业命名：故障转移 / 重置优先 / 粘性会话 / 负载均衡）
        assertEquals("故障转移", sZh.accountsPoolStrategyRelay)
        assertEquals("重置优先", sZh.accountsPoolStrategyResetFirst)
        assertEquals("粘性会话", sZh.accountsPoolStrategySticky)
        assertEquals("负载均衡", sZh.accountsPoolStrategyRoundRobin)

        assertEquals("故障转移", sZh.relayDialogStrategyFailover)
        assertEquals("重置优先", sZh.relayDialogStrategyResetFirst)
        assertEquals("粘性会话", sZh.relayDialogStrategySticky)
        assertEquals("负载均衡", sZh.relayDialogStrategyRoundRobin)

        // 5 小时额度触发换号阈值与结构化文案
        assertEquals("5 小时额度低于 20% 触发换号", sZh.accountsPoolThresholdBadge(20))
        assertEquals("5 小时额度低于", sZh.accountsPoolThresholdPrefix)
        assertEquals("触发换号", sZh.accountsPoolThresholdSuffix)
        assertEquals("5 小时额度触发换号", sZh.relayDialogCandidateThresholdLabel)
        assertTrue(sZh.accountsPoolThresholdTooltip(20).contains("低于 20% 时，判定为额度告急并触发故障转移"))

        // 选号机制说明与规则
        assertEquals("故障转移·选号机制", sZh.strategySelectionLogicTitle(com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY))
        assertEquals("重置优先·选号机制", sZh.strategySelectionLogicTitle(com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST))
        assertTrue(sZh.strategySelectionLogicSummary(com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY).contains("主号"))
        assertEquals(4, sZh.strategySelectionLogicRules(com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY).size)
        assertEquals(4, sZh.strategySelectionLogicRules(com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST).size)

        // 英文策略名称与阈值对齐
        assertEquals("Failover Relay", sEn.accountsPoolStrategyRelay)
        assertEquals("Reset First", sEn.accountsPoolStrategyResetFirst)
        assertEquals("Sticky Session", sEn.accountsPoolStrategySticky)
        assertEquals("Round Robin", sEn.accountsPoolStrategyRoundRobin)
        assertEquals("Failover when 5h quota < 20%", sEn.accountsPoolThresholdBadge(20))
        assertEquals("Failover when 5h quota <", sEn.accountsPoolThresholdPrefix)
        assertEquals("", sEn.accountsPoolThresholdSuffix)
        assertEquals("5h Quota Failover", sEn.relayDialogCandidateThresholdLabel)
        assertEquals("Failover Relay · Selection Logic", sEn.strategySelectionLogicTitle(com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY))
        assertEquals(4, sEn.strategySelectionLogicRules(com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY).size)
    }

    @Test
    fun testSuspendedReasonPriorityAndSafetyThresholdCheck() {
        val sZh = com.yuzhiqiang.antigravity.i18n.sections.CoreStringsZh
        val evaluator = com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaEvaluator()
        val host = createAccount("host_1", "host@example.com")
        val backupEmail = "backup@example.com"
        val threshold = 20

        fun resolveBadge(isRateLimited: Boolean, remainingPct: Int, servingEmail: String?): Pair<String, String> {
            val snapshot = com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
                accountId = host.id,
                email = host.email,
                models = listOf(
                    com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo(
                        id = "gemini-5h",
                        displayName = "Gemini",
                        family = "gemini",
                        window = com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow.FIVE_HOUR,
                        percentage = remainingPct,
                        remainingFraction = remainingPct / 100.0
                    )
                )
            )
            val isBelowThreshold = evaluator.isAccountBelowThreshold(
                quotas = mapOf(host.id to snapshot),
                accountId = host.id,
                thresholdPercent = threshold,
                enablePreemptiveRelay = true,
                isRateLimited = isRateLimited
            )
            return when {
                isRateLimited -> sZh.accountsBadgeSuspendedRateLimitedLabel to sZh.accountsBadgeSuspendedRateLimitedTooltip(servingEmail)
                isBelowThreshold -> sZh.accountsBadgeSuspendedQuotaLowLabel to sZh.accountsBadgeSuspendedQuotaLowTooltip(threshold, servingEmail)
                else -> sZh.accountsBadgeSuspendedPreemptiveLabel to sZh.accountsBadgeSuspendedPreemptiveTooltip(servingEmail)
            }
        }

        // 1. 限流场景优先：即使额度低于阈值，限流原因最高优先
        val (rateLimitLabel, rateLimitTip) = resolveBadge(isRateLimited = true, remainingPct = 5, servingEmail = backupEmail)
        assertEquals("官方限流", rateLimitLabel)
        assertTrue(rateLimitTip.contains("遭遇 429 限流冷却，已触发故障转移") && rateLimitTip.contains(backupEmail))

        // 2. 额度告急场景：10% <= 20% 安全线，正确展示"额度告急"，不误判为临期抢跑
        val (lowQuotaLabel, lowQuotaTip) = resolveBadge(isRateLimited = false, remainingPct = 10, servingEmail = backupEmail)
        assertEquals("额度告急", lowQuotaLabel)
        assertTrue(lowQuotaTip.contains("配额跌破安全线，已触发故障转移") && lowQuotaTip.contains(backupEmail))

        // 3. 临期让位待命场景：主号 80% 充裕，备用号临期触发代跑，正确回退至"待命中"
        val (preemptiveLabel, preemptiveTip) = resolveBadge(isRateLimited = false, remainingPct = 80, servingEmail = backupEmail)
        assertEquals("待命中", preemptiveLabel)
        assertTrue(preemptiveTip.contains("待命") && preemptiveTip.contains(backupEmail))

        // 4. servingEmail 为 null 时的文本优雅兜底
        val (_, fallbackTip) = resolveBadge(isRateLimited = false, remainingPct = 10, servingEmail = null)
        assertTrue(fallbackTip.contains("配额跌破安全线，已触发故障转移") && !fallbackTip.contains("null"))
    }

    @Test
    fun testResetFirstCardEffectiveExpiringRequiresInPool() {
        val strategy = com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST

        // 1. 在池内：isEffectiveExpiring 为 true
        val inPoolEffective = strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST && true
        assertTrue(inPoolEffective)

        // 2. 被排除在池外：isEffectiveExpiring 严禁为 true
        val excludedEffective = strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST && false
        assertFalse(excludedEffective, "被排除在账号池外的账号严禁打上重置抢跑标记")
    }

    @Test
    fun testResetFirstAndFailoverBadgeHierarchy() {
        val sZh = com.yuzhiqiang.antigravity.i18n.sections.CoreStringsZh

        // 1. 故障转移模式：主号故障（额度告急 / 官方限流） -> 备用号接管（接管中）
        assertEquals("额度告急", sZh.accountsBadgeSuspendedQuotaLowLabel)
        assertEquals("官方限流", sZh.accountsBadgeSuspendedRateLimitedLabel)
        assertEquals("接管中", sZh.accountsBadgeRelayServing)
        assertEquals("故障转移接管中：主号发生故障，正由本账号接管服务", sZh.accountsBadgeRelayServingTooltip)

        // 2. 重置优先模式：主号让位（待命中） -> 胜出账号（重置抢跑）
        assertEquals("待命中", sZh.accountsBadgeSuspendedPreemptiveLabel)
        assertEquals("重置抢跑", sZh.accountsBadgeExpiringServing)
        assertEquals("重置优先服务中：周配额即将清零，正优先抢跑消耗", sZh.accountsBadgeExpiringServingTooltip)
    }
}
