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

        // 1. 废除主号'代跑中'与'接力中'，改为'让位抢跑' / '已由备号接替' / '限流避让中'
        assertEquals("让位抢跑", sZh.accountsBadgeSuspendedPreemptiveLabel)
        assertEquals("已由备号接替", sZh.accountsBadgeSuspendedQuotaLowLabel)
        assertEquals("限流避让中", sZh.accountsBadgeSuspendedRateLimitedLabel)

        // 备用号高亮保持'正在接力'，与主号明确区分
        assertEquals("正在接力", sZh.accountsBadgeRelayServing)
        kotlin.test.assertNotEquals(sZh.accountsBadgeSuspendedQuotaLowLabel, sZh.accountsBadgeRelayServing)
        kotlin.test.assertNotEquals(sZh.accountsBadgeSuspendedPreemptiveLabel, sZh.accountsBadgeRelayServing)

        // 2. Tooltip 明确包含原由、接替账号与自动切回机制
        val preemptiveTip = sZh.accountsBadgeSuspendedPreemptiveTooltip("demo049@lab.test")
        assertTrue(preemptiveTip.contains("demo049@lab.test"), "Tooltip 必须交代接替账号")
        assertTrue(preemptiveTip.contains("优先消耗即将清零的周额度"), "Tooltip 必须交代主号原由")
        assertTrue(preemptiveTip.contains("稍后自动恢复") || preemptiveTip.contains("自动切回"), "Tooltip 必须交代自动切回机制")

        val quotaLowTip = sZh.accountsBadgeSuspendedQuotaLowTooltip(20, "demo049@lab.test")
        assertTrue(quotaLowTip.contains("低于 20% 安全线"), "Tooltip 必须交代安全线原由")
        assertTrue(quotaLowTip.contains("由备用号 (demo049@lab.test) 接替服务"), "Tooltip 必须交代接替账号")
        assertTrue(quotaLowTip.contains("自动切回"), "Tooltip 必须交代恢复机制")

        val rateLimitTip = sZh.accountsBadgeSuspendedRateLimitedTooltip("demo049@lab.test")
        assertTrue(rateLimitTip.contains("官方限流"), "Tooltip 必须交代限流原由")
        assertTrue(rateLimitTip.contains("demo049@lab.test"), "Tooltip 必须交代接替账号")
        assertTrue(rateLimitTip.contains("自动切回"), "Tooltip 必须交代恢复机制")

        val relayServingTip = sZh.accountsBadgeRelayServingTooltip
        assertTrue(relayServingTip.contains("正在接替主号服务"), "备用号 Tooltip 必须明确受助方")

        // 3. 英文对齐验证
        assertEquals("Yielding to Expiring", sEn.accountsBadgeSuspendedPreemptiveLabel)
        assertEquals("Relayed by Standby", sEn.accountsBadgeSuspendedQuotaLowLabel)
        assertEquals("Cooling Down", sEn.accountsBadgeSuspendedRateLimitedLabel)
        assertEquals("Relaying", sEn.accountsBadgeRelayServing)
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

        // 安全线微标
        assertEquals("换号安全线 20%", sZh.accountsPoolThresholdBadge(20))
        assertEquals("换号安全线", sZh.relayDialogCandidateThresholdLabel)
        assertTrue(sZh.accountsPoolThresholdTooltip(20).contains("低于 20% 时，自动触发备用号接力"))

        // 英文策略名称对齐
        assertEquals("Failover Relay", sEn.accountsPoolStrategyRelay)
        assertEquals("Reset First", sEn.accountsPoolStrategyResetFirst)
        assertEquals("Sticky Session", sEn.accountsPoolStrategySticky)
        assertEquals("Round Robin", sEn.accountsPoolStrategyRoundRobin)
        assertEquals("Safety Line 20%", sEn.accountsPoolThresholdBadge(20))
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
        assertEquals("限流避让中", rateLimitLabel)
        assertTrue(rateLimitTip.contains("官方限流") && rateLimitTip.contains(backupEmail))

        // 2. 额度告急场景：10% <= 20% 安全线，正确展示"已由备号接替"，不误判为临期抢跑
        val (lowQuotaLabel, lowQuotaTip) = resolveBadge(isRateLimited = false, remainingPct = 10, servingEmail = backupEmail)
        assertEquals("已由备号接替", lowQuotaLabel)
        assertTrue(lowQuotaTip.contains("低于 20% 安全线") && lowQuotaTip.contains(backupEmail))

        // 3. 临期让位抢跑场景：主号 80% 充裕，备用号临期触发代跑，正确回退至"让位抢跑"
        val (preemptiveLabel, preemptiveTip) = resolveBadge(isRateLimited = false, remainingPct = 80, servingEmail = backupEmail)
        assertEquals("让位抢跑", preemptiveLabel)
        assertTrue(preemptiveTip.contains("优先消耗即将清零的周额度") && preemptiveTip.contains(backupEmail))

        // 4. servingEmail 为 null 时的文本优雅兜底
        val (_, fallbackTip) = resolveBadge(isRateLimited = false, remainingPct = 10, servingEmail = null)
        assertTrue(fallbackTip.contains("当前由备用号接替服务") && !fallbackTip.contains("null"))
    }
}
