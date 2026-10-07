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

    @Test
    fun testFiveHourQuotaAsGatekeeperOnlyNotRankingCriterion() {
        val nowSec = System.currentTimeMillis() / 1000L
        // 账号 A: 5h 额度满满 (100%)，但周额度还要 10 天后才清零
        val accFull5h = createAccount("acc-full-5h", "full5h@example.com")
        val snapFull5h = createSnapshot(
            account = accFull5h,
            pct5h = 100,
            pctWeekly = 90,
            weeklyResetTime = "2026-10-17T10:00:00Z",
            weeklyResetEpochSeconds = nowSec + 86400 * 10
        )

        // 账号 B: 5h 额度只有 20% (满足 >= 5% 门槛)，但周额度 2 小时后就清零！
        val accExpiringWeekly = createAccount("acc-expiring-weekly", "expiring@example.com")
        val snapExpiringWeekly = createSnapshot(
            account = accExpiringWeekly,
            pct5h = 20,
            pctWeekly = 85,
            weeklyResetTime = "2026-10-07T12:00:00Z",
            weeklyResetEpochSeconds = nowSec + 7200
        )

        val quotas = mapOf(
            accFull5h.id to snapFull5h,
            accExpiringWeekly.id to snapExpiringWeekly
        )

        val context = AccountSelectionContext(
            allAccounts = listOf(accFull5h, accExpiringWeekly),
            effectiveHost = accFull5h,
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
        assertEquals(
            accExpiringWeekly.id,
            selected.id,
            "5 小时额度只作为前置准入门槛，只要满足健康门槛，必须严格按照周额度重置时间进行选举，周额度更早清零的账号胜出"
        )
    }

    @Test
    fun testExcludesAccountWithExhaustedFiveHourQuotaEvenIfWeeklyResetIsSoonest() {
        val nowSec = System.currentTimeMillis() / 1000L
        // 账号 A: 周额度 30 分钟后清零，但 5 小时额度已经耗尽 (0%)，无法发请求
        val accExhausted5h = createAccount("acc-exhausted-5h", "exhausted@example.com")
        val snapExhausted5h = createSnapshot(
            account = accExhausted5h,
            pct5h = 0,
            pctWeekly = 80,
            weeklyResetTime = "2026-10-07T10:30:00Z",
            weeklyResetEpochSeconds = nowSec + 1800
        )

        // 账号 B: 5h 额度健康 (80%)，周额度 5 小时后清零
        val accHealthy5h = createAccount("acc-healthy-5h", "healthy@example.com")
        val snapHealthy5h = createSnapshot(
            account = accHealthy5h,
            pct5h = 80,
            pctWeekly = 70,
            weeklyResetTime = "2026-10-07T15:00:00Z",
            weeklyResetEpochSeconds = nowSec + 18000
        )

        val quotas = mapOf(
            accExhausted5h.id to snapExhausted5h,
            accHealthy5h.id to snapHealthy5h
        )

        val context = AccountSelectionContext(
            allAccounts = listOf(accExhausted5h, accHealthy5h),
            effectiveHost = accHealthy5h,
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
        assertEquals(
            accHealthy5h.id,
            selected.id,
            "5 小时额度耗尽的账号无法满足准入门槛，不能被选举"
        )
    }

    @Test
    fun testFiveHourQuotaLowDoesNotDisqualifyExpiringWeeklyCandidate() {
        val nowSec = System.currentTimeMillis() / 1000L
        // 账号 A: 5h 额度充裕 (100%)，周额度 10 天后才清零
        val accFull = createAccount("acc-full", "full@example.com")
        val snapFull = createSnapshot(
            account = accFull,
            pct5h = 100,
            pctWeekly = 90,
            weeklyResetTime = "2026-10-17T10:00:00Z",
            weeklyResetEpochSeconds = nowSec + 86400 * 10
        )

        // 账号 B: 5h 额度仅剩 10%（低于系统默认 20% 换号安全线，但 >0% 具备发请求能力），周额度 1 小时后清零！
        val accLow5hExpiring = createAccount("acc-low-5h", "low5h@example.com")
        val snapLow5hExpiring = createSnapshot(
            account = accLow5hExpiring,
            pct5h = 10,
            pctWeekly = 15,
            weeklyResetTime = "2026-10-07T11:00:00Z",
            weeklyResetEpochSeconds = nowSec + 3600
        )

        val quotas = mapOf(
            accFull.id to snapFull,
            accLow5hExpiring.id to snapLow5hExpiring
        )

        val context = AccountSelectionContext(
            allAccounts = listOf(accFull, accLow5hExpiring),
            effectiveHost = accFull,
            config = AccountPoolRelayConfig(
                enabled = true,
                strategy = AccountPoolRelayStrategy.RESET_FIRST,
                candidateMinPercent = 20 // 换号安全线设置为 20%
            ),
            quotas = quotas,
            modelId = "gemini-2.5-pro",
            sessionId = null,
            effectiveCooldownMs = 60000L
        )

        val selected = selector.selectAccount(context, cooldownTracker, evaluator)
        assertNotNull(selected)
        assertEquals(
            accLow5hExpiring.id,
            selected.id,
            "重置优先模式下，5小时额度仅作为能发请求的必要条件门槛，即使低于20%安全线，临期即将清零账号也必须被优先选举抢跑"
        )
    }

    @Test
    fun testSecondaryRankingWhenWeeklyResetTimesIdentical() {
        val nowSec = System.currentTimeMillis() / 1000L
        val sameWeeklyReset = nowSec + 3600

        // 账号 A: 周额度清零时间相同，剩余 20%
        val accLowerFrac = createAccount("acc-lower", "lower@example.com")
        val snapLowerFrac = createSnapshot(
            account = accLowerFrac,
            pct5h = 80,
            pctWeekly = 20,
            weeklyResetTime = "2026-10-07T11:00:00Z",
            weeklyResetEpochSeconds = sameWeeklyReset
        )

        // 账号 B: 周额度清零时间相同，剩余 80% (更多余量，优先抢跑消耗)
        val accHigherFrac = createAccount("acc-higher", "higher@example.com")
        val snapHigherFrac = createSnapshot(
            account = accHigherFrac,
            pct5h = 80,
            pctWeekly = 80,
            weeklyResetTime = "2026-10-07T11:00:00Z",
            weeklyResetEpochSeconds = sameWeeklyReset
        )

        val quotas = mapOf(
            accLowerFrac.id to snapLowerFrac,
            accHigherFrac.id to snapHigherFrac
        )

        val context = AccountSelectionContext(
            allAccounts = listOf(accLowerFrac, accHigherFrac),
            effectiveHost = accLowerFrac,
            config = AccountPoolRelayConfig(
                enabled = true,
                strategy = AccountPoolRelayStrategy.RESET_FIRST,
                candidateMinPercent = 20
            ),
            quotas = quotas,
            modelId = "gemini-2.5-pro",
            sessionId = null,
            effectiveCooldownMs = 60000L
        )

        val selected = selector.selectAccount(context, cooldownTracker, evaluator)
        assertNotNull(selected)
        assertEquals(
            accHigherFrac.id,
            selected.id,
            "当周额度重置时间完全一致时，二级选举必须优先调度剩余余量更高的账号以最大化利用配额"
        )
    }
}
