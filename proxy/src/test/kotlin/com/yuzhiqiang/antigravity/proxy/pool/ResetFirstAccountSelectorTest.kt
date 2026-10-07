package com.yuzhiqiang.antigravity.proxy.pool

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
import org.junit.Before
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull

class ResetFirstAccountSelectorTest {

    private lateinit var selector: ResetFirstAccountSelector
    private lateinit var cooldownTracker: AccountCooldownTracker
    private lateinit var evaluator: AccountQuotaEvaluator

    private fun createAccount(
        id: String,
        email: String,
        claudeStatus: ClaudeStatus = ClaudeStatus.UNTESTED
    ): AccountInfo {
        return AccountInfo(
            id = id,
            profile = AccountProfile(name = id, email = email),
            tokens = OAuthTokens(accessToken = "token_$id", refreshToken = "refresh_$id", expiryTimestamp = 9999999999L),
            claudeStatus = claudeStatus
        )
    }

    private fun createSnapshot(
        account: AccountInfo,
        pct5h: Int = 90,
        pctWeekly: Int = 80,
        weeklyResetTime: String = "2026-10-14T10:00:00Z",
        weeklyResetEpochSeconds: Long = System.currentTimeMillis() / 1000L + 86400 * 7,
        family: String = "gemini"
    ): AccountQuotaSnapshot {
        return AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            groups = listOf(
                QuotaGroup(
                    family = family,
                    label = family,
                    displayName = family,
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "$family-5h",
                            displayName = "五小时额度",
                            family = family,
                            window = QuotaWindow.FIVE_HOUR,
                            remainingFraction = pct5h / 100.0,
                            percentage = pct5h,
                            resetTimeEpochSeconds = System.currentTimeMillis() / 1000L + 7200,
                            resetTimeIso = "2026-10-07T14:00:00Z"
                        ),
                        ModelQuotaInfo(
                            id = "$family-weekly",
                            displayName = "周额度",
                            family = family,
                            window = QuotaWindow.WEEKLY,
                            remainingFraction = pctWeekly / 100.0,
                            percentage = pctWeekly,
                            resetTimeEpochSeconds = weeklyResetEpochSeconds,
                            resetTimeIso = weeklyResetTime
                        )
                    )
                )
            )
        )
    }

    private val hostAccount = createAccount("host-1", "host@example.com")
    private val backupExpiringSoon = createAccount("backup-urgent", "urgent@example.com")
    private val backupFarAway = createAccount("backup-far", "far@example.com")

    @Before
    fun setUp() {
        selector = ResetFirstAccountSelector()
        cooldownTracker = AccountCooldownTracker()
        evaluator = AccountQuotaEvaluator()
    }

    @Test
    fun testSelectsAccountExpiringSoonestEvenIfHostIsHealthy() {
        val nowSec = System.currentTimeMillis() / 1000L
        // 主号：周额度 80%，但还剩 5 天才重置
        val hostSnapshot = createSnapshot(
            account = hostAccount,
            pct5h = 90,
            pctWeekly = 80,
            weeklyResetTime = "2026-10-12T10:00:00Z", // 5天后
            weeklyResetEpochSeconds = nowSec + 86400 * 5
        )

        // 备用号：周额度 85%，但距离重置只剩 2 小时！
        val urgentSnapshot = createSnapshot(
            account = backupExpiringSoon,
            pct5h = 90,
            pctWeekly = 85,
            weeklyResetTime = "2026-10-07T12:00:00Z", // 2小时后
            weeklyResetEpochSeconds = nowSec + 7200
        )

        val quotas = mapOf(
            hostAccount.id to hostSnapshot,
            backupExpiringSoon.id to urgentSnapshot
        )

        val context = AccountSelectionContext(
            allAccounts = listOf(hostAccount, backupExpiringSoon),
            effectiveHost = hostAccount,
            config = AccountPoolRelayConfig(
                enabled = true,
                strategy = AccountPoolRelayStrategy.RESET_FIRST,
                candidateMinPercent = 5
            ),
            quotas = quotas,
            modelId = "gemini-2.5-pro",
            sessionId = null,
            effectiveCooldownMs = 60000L
        )

        val selected = selector.selectAccount(context, cooldownTracker, evaluator)
        assertNotNull(selected)
        assertEquals(backupExpiringSoon.id, selected.id, "重置优先策略下，周配额最快清零的账号必须被优先调度以防浪费")
        assertEquals(backupExpiringSoon.id, selector.getHostServingAccount(hostAccount.id, "gemini"))
    }

    @Test
    fun testSelectsHostIfHostIsTheMostUrgent() {
        val nowSec = System.currentTimeMillis() / 1000L
        // 主号即将清零，备用号还很远
        val hostSnapshot = createSnapshot(
            account = hostAccount,
            pct5h = 90,
            pctWeekly = 80,
            weeklyResetTime = "2026-10-07T11:00:00Z", // 1小时后
            weeklyResetEpochSeconds = nowSec + 3600
        )

        val farSnapshot = createSnapshot(
            account = backupFarAway,
            pct5h = 90,
            pctWeekly = 90,
            weeklyResetTime = "2026-10-14T10:00:00Z", // 7天后
            weeklyResetEpochSeconds = nowSec + 86400 * 7
        )

        val quotas = mapOf(
            hostAccount.id to hostSnapshot,
            backupFarAway.id to farSnapshot
        )

        val context = AccountSelectionContext(
            allAccounts = listOf(hostAccount, backupFarAway),
            effectiveHost = hostAccount,
            config = AccountPoolRelayConfig(
                enabled = true,
                strategy = AccountPoolRelayStrategy.RESET_FIRST,
                candidateMinPercent = 5
            ),
            quotas = quotas,
            modelId = "gemini-2.5-pro",
            sessionId = null,
            effectiveCooldownMs = 60000L
        )

        val selected = selector.selectAccount(context, cooldownTracker, evaluator)
        assertNotNull(selected)
        assertEquals(hostAccount.id, selected.id, "当主号本身是最急迫临期账号时，必须选主号，且不建立代跑映射")
        assertNull(selector.getHostServingAccount(hostAccount.id, "gemini"))
    }
}
