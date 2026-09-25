package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class AccountUtilityComparatorTest {

    private val fixedNow = 1_700_000_000L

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
        fiveHourPct: Int,
        fiveHourResetSeconds: Long? = null,
        weeklyPct: Int? = null,
        weeklyResetSeconds: Long? = null,
        family: String = "gemini"
    ): AccountQuotaSnapshot {
        val buckets = mutableListOf<ModelQuotaInfo>()

        val fiveHourResetEpoch = fiveHourResetSeconds?.let { fixedNow + it }
        buckets.add(
            ModelQuotaInfo(
                id = "$family-5h",
                displayName = "五小时额度",
                family = family,
                window = QuotaWindow.FIVE_HOUR,
                remainingFraction = fiveHourPct / 100.0,
                percentage = fiveHourPct,
                resetTimeEpochSeconds = fiveHourResetEpoch
            )
        )

        if (weeklyPct != null) {
            val weeklyResetEpoch = weeklyResetSeconds?.let { fixedNow + it }
            buckets.add(
                ModelQuotaInfo(
                    id = "$family-weekly",
                    displayName = "周额度",
                    family = family,
                    window = QuotaWindow.WEEKLY,
                    remainingFraction = weeklyPct / 100.0,
                    percentage = weeklyPct,
                    resetTimeEpochSeconds = weeklyResetEpoch
                )
            )
        }

        return AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            groups = listOf(
                QuotaGroup(
                    family = family,
                    label = family,
                    displayName = "$family Group",
                    buckets = buckets
                )
            )
        )
    }

    @Test
    fun testUrgentSprintAccountBeatsAbundantNonUrgentAccount() {
        val accSprint = createAccount("sprint", "sprint@example.com")
        val accAbundant = createAccount("abundant", "abundant@example.com")

        // 冲刺号：30% 且 15 分钟 (900s) 后重置
        val snapSprint = createSnapshot(accSprint, fiveHourPct = 30, fiveHourResetSeconds = 15 * 60L)
        // 充裕非临期号：80% 且 4 小时 (14400s) 后重置
        val snapAbundant = createSnapshot(accAbundant, fiveHourPct = 80, fiveHourResetSeconds = 4 * 3600L)

        val comparator = AccountUtilityComparator(
            quotas = mapOf(accSprint.id to snapSprint, accAbundant.id to snapAbundant),
            family = "gemini",
            nowEpochSecondsProvider = { fixedNow }
        )

        // comparator.compare(a, b) < 0 意味着 a 排在 b 之前
        val diff = comparator.compare(accSprint, accAbundant)
        assertTrue(diff < 0, "临期冲刺号 (30%, 15m) 必须优先于充裕非临期号 (80%, 4h)")

        val sorted = listOf(accAbundant, accSprint).sortedWith(comparator)
        assertEquals(listOf(accSprint, accAbundant), sorted)
    }

    @Test
    fun testFullQuotaAccountDoesNotEnterSprintQueue() {
        val accSprint = createAccount("sprint", "sprint@example.com")
        val accFull = createAccount("full", "full@example.com")
        val accAbundant = createAccount("abundant", "abundant@example.com")

        // 冲刺号：30% 且 15m 后重置
        val snapSprint = createSnapshot(accSprint, fiveHourPct = 30, fiveHourResetSeconds = 15 * 60L)
        // 满额号：100% 且 5m (300s) 后重置 (防满额抢跑 B1)
        val snapFull = createSnapshot(accFull, fiveHourPct = 100, fiveHourResetSeconds = 5 * 60L)
        // 充裕号：80% 且 4h 后重置
        val snapAbundant = createSnapshot(accAbundant, fiveHourPct = 80, fiveHourResetSeconds = 4 * 3600L)

        val comparator = AccountUtilityComparator(
            quotas = mapOf(
                accSprint.id to snapSprint,
                accFull.id to snapFull,
                accAbundant.id to snapAbundant
            ),
            family = "gemini",
            nowEpochSecondsProvider = { fixedNow }
        )

        // 冲刺号 (Tier 2) 应排在满额号 (Tier 3) 之前
        val diffSprintVsFull = comparator.compare(accSprint, accFull)
        assertTrue(diffSprintVsFull < 0, "临期冲刺号 (30%, 15m) 必须优先于满额账号 (100%, 5m)")

        // 在常规梯队中，满额号 (100%) 额度高于充裕号 (80%)
        val diffFullVsAbundant = comparator.compare(accFull, accAbundant)
        assertTrue(diffFullVsAbundant < 0, "满额账号 (100%) 在常规梯队中优先于充裕号 (80%)")

        val sorted = listOf(accAbundant, accSprint, accFull).sortedWith(comparator)
        assertEquals(listOf(accSprint, accFull, accAbundant), sorted)
    }

    @Test
    fun testNearDeathAccountInterceptedBySafetyRedlineAndRankedLast() {
        val accNearDeath = createAccount("near_death", "dead@example.com")
        val accAbundant = createAccount("abundant", "abundant@example.com")
        val accSprint = createAccount("sprint", "sprint@example.com")

        // 濒死号：2% 且 3m (180s) 后重置 (安全红线 B2: <= 5% 严禁派发避免长上下文暴毙)
        val snapDead = createSnapshot(accNearDeath, fiveHourPct = 2, fiveHourResetSeconds = 3 * 60L)
        // 充裕号：80% 且 4h 后重置
        val snapAbundant = createSnapshot(accAbundant, fiveHourPct = 80, fiveHourResetSeconds = 4 * 3600L)
        // 冲刺号：30% 且 15m 后重置
        val snapSprint = createSnapshot(accSprint, fiveHourPct = 30, fiveHourResetSeconds = 15 * 60L)

        val comparator = AccountUtilityComparator(
            quotas = mapOf(
                accNearDeath.id to snapDead,
                accAbundant.id to snapAbundant,
                accSprint.id to snapSprint
            ),
            family = "gemini",
            nowEpochSecondsProvider = { fixedNow }
        )

        val sorted = listOf(accNearDeath, accAbundant, accSprint).sortedWith(comparator)
        assertEquals(listOf(accSprint, accAbundant, accNearDeath), sorted, "濒死账号必须被安全红线拦截并排在最后")
    }

    @Test
    fun testWeeklyUrgentPrioritizedOverFiveHourUrgent() {
        val accWeeklyUrgent = createAccount("weekly", "weekly@example.com")
        val accFiveHourUrgent = createAccount("five_hour", "five_hour@example.com")

        // 周临期号：周配额剩余 50%，倒计时 2 小时 (7200s <= 12h)；5h 额度充裕 95%
        val snapWeekly = createSnapshot(
            account = accWeeklyUrgent,
            fiveHourPct = 95,
            fiveHourResetSeconds = 3 * 3600L,
            weeklyPct = 50,
            weeklyResetSeconds = 2 * 3600L
        )

        // 5小时临期冲刺号：周配额充裕 90% (倒计时 3 天)，5h 额度 30% 且倒计时 15 分钟 (900s <= 45m)
        val snapFiveHour = createSnapshot(
            account = accFiveHourUrgent,
            fiveHourPct = 30,
            fiveHourResetSeconds = 15 * 60L,
            weeklyPct = 90,
            weeklyResetSeconds = 3 * 24 * 3600L
        )

        val comparator = AccountUtilityComparator(
            quotas = mapOf(
                accWeeklyUrgent.id to snapWeekly,
                accFiveHourUrgent.id to snapFiveHour
            ),
            family = "gemini",
            nowEpochSecondsProvider = { fixedNow }
        )

        val diff = comparator.compare(accWeeklyUrgent, accFiveHourUrgent)
        assertTrue(diff < 0, "周配额稀缺度极高 (7天一刷)，周临期 (Tier 1) 必须压倒 5h 临期 (Tier 2)")

        val sorted = listOf(accFiveHourUrgent, accWeeklyUrgent).sortedWith(comparator)
        assertEquals(listOf(accWeeklyUrgent, accFiveHourUrgent), sorted)
    }

    @Test
    fun testClaudeRestrictedAccountStrictlyRelegated() {
        val accRestricted = createAccount("restricted", "restricted@example.com", claudeStatus = ClaudeStatus.RESTRICTED)
        val accUntested = createAccount("untested", "untested@example.com", claudeStatus = ClaudeStatus.UNTESTED)
        val accAvailable = createAccount("available", "available@example.com", claudeStatus = ClaudeStatus.AVAILABLE)

        // accRestricted 即使处于 5h 临期冲刺 (30%, 10m 后重置)，但被官方封禁 (RESTRICTED)
        val snapRestricted = createSnapshot(accRestricted, fiveHourPct = 30, fiveHourResetSeconds = 10 * 60L, family = "claude")
        // accAvailable: 40% 配额，非临期 (3h 重置)
        val snapAvailable = createSnapshot(accAvailable, fiveHourPct = 40, fiveHourResetSeconds = 3 * 3600L, family = "claude")
        // accUntested: 60% 配额，非临期 (3h 重置)
        val snapUntested = createSnapshot(accUntested, fiveHourPct = 60, fiveHourResetSeconds = 3 * 3600L, family = "claude")

        val comparator = AccountUtilityComparator(
            quotas = mapOf(
                accRestricted.id to snapRestricted,
                accUntested.id to snapUntested,
                accAvailable.id to snapAvailable
            ),
            family = "claude",
            nowEpochSecondsProvider = { fixedNow }
        )

        val sorted = listOf(accRestricted, accUntested, accAvailable).sortedWith(comparator)
        assertEquals(
            listOf(accAvailable, accUntested, accRestricted),
            sorted,
            "Claude 会话下 AVAILABLE > UNTESTED > RESTRICTED，受限账号必须严格后置"
        )
    }

    @Test
    fun testGhostCountdownExemptFromUrgentSprint() {
        val accGhost = createAccount("ghost", "ghost@example.com")
        val accNormal = createAccount("normal", "normal@example.com")

        // 幽灵倒计时号：30% 配额，但 resetTime 已过期 (倒计时 <= 0s，例如 -10s)
        val snapGhost = createSnapshot(accGhost, fiveHourPct = 30, fiveHourResetSeconds = -10L)
        // 普通号：60% 配额，倒计时正常 3h
        val snapNormal = createSnapshot(accNormal, fiveHourPct = 60, fiveHourResetSeconds = 3 * 3600L)

        val comparator = AccountUtilityComparator(
            quotas = mapOf(accGhost.id to snapGhost, accNormal.id to snapNormal),
            family = "gemini",
            nowEpochSecondsProvider = { fixedNow }
        )

        // 倒计时 <= 0s 判定为重置中，等待新快照拉取，不属于有效临期冲刺，回退到 Tier 3 常规比较 (60% > 30%)
        val diff = comparator.compare(accNormal, accGhost)
        assertTrue(diff < 0, "幽灵倒计时账号不应进入紧急冲刺梯队，应按常规余量排在 60% 账号之后")

        val sorted = listOf(accGhost, accNormal).sortedWith(comparator)
        assertEquals(listOf(accNormal, accGhost), sorted)
    }

    @Test
    fun testWeeklyQuotaHardCapPrioritizedOverFiveHourQuota() {
        val accHighWeekly = createAccount("high_weekly", "high_weekly@example.com")
        val accHighFiveHour = createAccount("high_five_hour", "high_5h@example.com")

        // 账号 A：周配额充裕 90% (非临期，3天重置)，但 5h 配额仅 40% (非临期，3h 重置)
        val snapA = createSnapshot(
            account = accHighWeekly,
            fiveHourPct = 40,
            fiveHourResetSeconds = 3 * 3600L,
            weeklyPct = 90,
            weeklyResetSeconds = 3 * 24 * 3600L
        )

        // 账号 B：周配额较低 60% (非临期，3天重置)，但 5h 配额充裕 80% (非临期，3h 重置)
        val snapB = createSnapshot(
            account = accHighFiveHour,
            fiveHourPct = 80,
            fiveHourResetSeconds = 3 * 3600L,
            weeklyPct = 60,
            weeklyResetSeconds = 3 * 24 * 3600L
        )

        val comparator = AccountUtilityComparator(
            quotas = mapOf(accHighWeekly.id to snapA, accHighFiveHour.id to snapB),
            family = "gemini",
            nowEpochSecondsProvider = { fixedNow }
        )

        // 周额度属于 7 天一刷的硬顶资源，常规排序下周额度高的必须优先于 5h 额度高的账号
        val diff = comparator.compare(accHighWeekly, accHighFiveHour)
        assertTrue(diff < 0, "常规梯队下周额度硬顶 (90%) 必须优先于 5h 额度充裕号 (60% 周额度)")

        val sorted = listOf(accHighFiveHour, accHighWeekly).sortedWith(comparator)
        assertEquals(listOf(accHighWeekly, accHighFiveHour), sorted)
    }

    @Test
    fun testRealWorldMultiAccountUrgencyRanking() {
        val accXeon = createAccount("xeon", "long.account.demo@lab.test")
        val accWork = createAccount("work", "demo039@lab.test")
        val accFar = createAccount("far", "demo040@lab.test")
        val accLowUrgent = createAccount("low_urgent", "demo041@lab.test")
        val accUnactivated = createAccount("unactivated", "demo042@lab.test")

        // 1. long.account.demo: 173 分钟 (10380s), 98% 满额
        val snapXeon = createSnapshot(accXeon, fiveHourPct = 98, fiveHourResetSeconds = 173 * 60L)
        // 2. yuzhiqiang.work: 179 分钟 (10740s), 98% 满额
        val snapWork = createSnapshot(accWork, fiveHourPct = 98, fiveHourResetSeconds = 179 * 60L)
        // 3. 临期低余量号 (173 分钟): 仅剩 10%
        val snapLowUrgent = createSnapshot(accLowUrgent, fiveHourPct = 10, fiveHourResetSeconds = 173 * 60L)
        // 4. 远期号 (299 分钟, 17940s > 180m): 100% 满额
        val snapFar = createSnapshot(accFar, fiveHourPct = 100, fiveHourResetSeconds = 299 * 60L)
        // 5. 全新未激活号: 100% 满额，无倒计时
        val snapUnactivated = createSnapshot(accUnactivated, fiveHourPct = 100, fiveHourResetSeconds = null)

        val comparator = AccountUtilityComparator(
            quotas = mapOf(
                accXeon.id to snapXeon,
                accWork.id to snapWork,
                accLowUrgent.id to snapLowUrgent,
                accFar.id to snapFar,
                accUnactivated.id to snapUnactivated
            ),
            family = "gemini",
            nowEpochSecondsProvider = { fixedNow }
        )

        // 验证两两比较
        assertTrue(comparator.compare(accXeon, accWork) < 0, "173m/98% 必须优先于 179m/98%")
        assertTrue(comparator.compare(accWork, accLowUrgent) < 0, "179m/98% 紧迫得分远高于 173m/10%")
        assertTrue(comparator.compare(accLowUrgent, accFar) < 0, "173m/10% 处于 3h 临期冲刺，优先于 299m 远期号")
        assertTrue(comparator.compare(accFar, accUnactivated) < 0, "远期 100% 满额号优先于未激活号（开辟新时钟）")

        // 验证整体排序
        val inputList = listOf(accUnactivated, accFar, accLowUrgent, accWork, accXeon)
        val sorted = inputList.sortedWith(comparator)
        assertEquals(
            listOf(accXeon, accWork, accLowUrgent, accFar, accUnactivated),
            sorted,
            "多账号真实场景下，排序必须严格符合配额最大化利用的最优解"
        )
    }
}

