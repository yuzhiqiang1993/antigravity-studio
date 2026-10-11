package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.domain.model.quota.AccountUrgencyDiagnosis
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class AccountUtilityComparatorTest {

    private val fixedNow = 1_700_000_000L

    private fun createAccount(
        id: String,
        email: String,
        claudeStatus: ClaudeStatus = ClaudeStatus.UNTESTED,
        status: AccountStatus = AccountStatus.STANDBY
    ): AccountInfo {
        return AccountInfo(
            id = id,
            profile = AccountProfile(name = id, email = email),
            tokens = OAuthTokens(accessToken = "token_$id", refreshToken = "refresh_$id", expiryTimestamp = 9999999999L),
            status = status,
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

        // 纯综合分排序：满额号 burn-rate 最高 (5min 内要用完 100%) → 最优先
        val diffFullVsSprint = comparator.compare(accFull, accSprint)
        assertTrue(diffFullVsSprint < 0, "满额号 (100%, 5m, 高burn-rate) 应排在冲刺号 (30%, 15m) 之前")

        val diffSprintVsAbundant = comparator.compare(accSprint, accAbundant)
        assertTrue(diffSprintVsAbundant < 0, "冲刺号 (30%, 15m) 应排在充裕号 (80%, 4h) 之前")

        val sorted = listOf(accAbundant, accSprint, accFull).sortedWith(comparator)
        assertEquals(listOf(accFull, accSprint, accAbundant), sorted)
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
    fun testClaudeSessionUniformlyUsesUrgencyScore() {
        val accUrgent = createAccount("urgent", "urgent@example.com", claudeStatus = ClaudeStatus.RESTRICTED)
        val accUntested = createAccount("untested", "untested@example.com", claudeStatus = ClaudeStatus.UNTESTED)
        val accAvailable = createAccount("available", "available@example.com", claudeStatus = ClaudeStatus.AVAILABLE)

        // accUrgent: 处于 5h 临期冲刺 (30%, 10m 后重置，紧迫度高)
        val snapUrgent = createSnapshot(accUrgent, fiveHourPct = 30, fiveHourResetSeconds = 10 * 60L, family = "claude")
        // accAvailable: 40% 配额，非临期 (3h 重置)
        val snapAvailable = createSnapshot(accAvailable, fiveHourPct = 40, fiveHourResetSeconds = 3 * 3600L, family = "claude")
        // accUntested: 60% 配额，非临期 (3h 重置)
        val snapUntested = createSnapshot(accUntested, fiveHourPct = 60, fiveHourResetSeconds = 3 * 3600L, family = "claude")

        val comparator = AccountUtilityComparator(
            quotas = mapOf(
                accUrgent.id to snapUrgent,
                accUntested.id to snapUntested,
                accAvailable.id to snapAvailable
            ),
            family = "claude",
            nowEpochSecondsProvider = { fixedNow }
        )

        val sorted = listOf(accUntested, accUrgent, accAvailable).sortedWith(comparator)
        assertEquals(
            listOf(accUrgent, accUntested, accAvailable),
            sorted,
            "Claude 会话统一按配额临期紧迫度冲刺优先 (Use-it-or-lose-it)，不受探针状态先验排他影响"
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
    fun testWeeklyResetTiedPrioritizesHigherFiveHourQuotaAccount() {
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

        // 周重置时间相同时，5h 滚动窗口内配额更充裕需冲刺消耗的账号优先
        val diff = comparator.compare(accHighFiveHour, accHighWeekly)
        assertTrue(diff < 0, "周重置时间相同时，5h 配额更充裕号 (80%) 优先于 (40%)")

        val sorted = listOf(accHighWeekly, accHighFiveHour).sortedWith(comparator)
        assertEquals(listOf(accHighFiveHour, accHighWeekly), sorted)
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
        assertTrue(comparator.compare(accWork, accFar) < 0, "179m/98% (9.12e-5) 紧迫得分高于 299m/100% (5.57e-5)")
        assertTrue(comparator.compare(accFar, accLowUrgent) < 0, "299m/100% (5.57e-5) 紧迫得分高于 173m/10% (0.96e-5)")
        assertTrue(comparator.compare(accLowUrgent, accUnactivated) < 0, "倒计时在走的号优先于未激活号（开辟新时钟）")

        // 验证整体排序（单调平滑递减）
        val inputList = listOf(accUnactivated, accFar, accLowUrgent, accWork, accXeon)
        val sorted = inputList.sortedWith(comparator)
        assertEquals(
            listOf(accXeon, accWork, accFar, accLowUrgent, accUnactivated),
            sorted,
            "多账号真实场景下，排序必须严格符合配额最大化利用的最优解"
        )
    }

    @Test
    fun testWeeklyExcessiveDepletionProtectionRemoved() {
        val accHollow = createAccount("hollow", "hollow@example.com")
        val accSolid = createAccount("solid", "solid@example.com")

        // accHollow: 5h 剩余 90%，周配额剩余 10% (4 天重置)；倒计时 60 分钟 (3600s)
        val snapHollow = createSnapshot(
            account = accHollow,
            fiveHourPct = 90,
            fiveHourResetSeconds = 60 * 60L,
            weeklyPct = 10,
            weeklyResetSeconds = 4 * 24 * 3600L
        )

        // accSolid: 5h 剩余 60%，周配额充裕 90% (4 天重置)；倒计时 60 分钟 (3600s)
        val snapSolid = createSnapshot(
            account = accSolid,
            fiveHourPct = 60,
            fiveHourResetSeconds = 60 * 60L,
            weeklyPct = 90,
            weeklyResetSeconds = 4 * 24 * 3600L
        )

        val comparator = AccountUtilityComparator(
            quotas = mapOf(accHollow.id to snapHollow, accSolid.id to snapSolid),
            family = "gemini",
            nowEpochSecondsProvider = { fixedNow }
        )

        // 彻底移除 13% 容量折算打折与打折惩罚：只要 5h 额度充裕且未耗尽，5h 90% 账号正常抢跑冲刺，优于 5h 60% 账号
        val diff = comparator.compare(accHollow, accSolid)
        assertTrue(diff < 0, "彻底移除 13% 容量折算打折：5h 90% 冲刺账号优先于 5h 60% 账号")

        val sorted = listOf(accSolid, accHollow).sortedWith(comparator)
        assertEquals(listOf(accHollow, accSolid), sorted)
    }

    @Test
    fun testNoDimensionalTruncationWhenWeeklyQuotaIsSufficient() {
        val accHigh5h = createAccount("high_5h", "high5h@example.com")
        val accLow5h = createAccount("low_5h", "low5h@example.com")

        // 两个账号周配额相近 (10% vs 12%)，未触发透支保护
        // 关键物理事实：周额度的 10% 对应绝对量往往相当于 5h 额度的 80%~100%，足以支撑 5h 消耗！
        // 此时 5h 紧迫度绝不能被周配额百分比粗暴截断为 10%！
        val snapHigh = createSnapshot(
            account = accHigh5h,
            fiveHourPct = 90,
            fiveHourResetSeconds = 60 * 60L,
            weeklyPct = 10,
            weeklyResetSeconds = 4 * 24 * 3600L
        )

        val snapLow = createSnapshot(
            account = accLow5h,
            fiveHourPct = 40,
            fiveHourResetSeconds = 60 * 60L,
            weeklyPct = 12,
            weeklyResetSeconds = 4 * 24 * 3600L
        )

        val comparator = AccountUtilityComparator(
            quotas = mapOf(accHigh5h.id to snapHigh, accLow5h.id to snapLow),
            family = "gemini",
            nowEpochSecondsProvider = { fixedNow }
        )

        // 5h 90% 的账号在 60 分钟内有更多 5h 配额待抢救，得分 0.90/3600 > 0.40/3600，胜出！
        val diff = comparator.compare(accHigh5h, accLow5h)
        assertTrue(diff < 0, "消除无量纲截断：周配额相近时，5h 90% 账号按真实 5h 配额抢跑，优先于 5h 40% 账号")

        val sorted = listOf(accLow5h, accHigh5h).sortedWith(comparator)
        assertEquals(listOf(accHigh5h, accLow5h), sorted)
    }

    @Test
    fun testWeeklyResetTimeTieBreakerWhenFiveHourStatusTied() {
        val accWeeklySooner = createAccount("sooner", "sooner@example.com")
        val accWeeklyLater = createAccount("later", "later@example.com")

        // 两个账号 5h 状态完全一致：98% 满额，还剩 173 分钟重置
        // 但 accWeeklySooner 离周重置仅剩 36 小时 (1.5 天)
        val snapSooner = createSnapshot(
            account = accWeeklySooner,
            fiveHourPct = 98,
            fiveHourResetSeconds = 173 * 60L,
            weeklyPct = 85,
            weeklyResetSeconds = 36 * 3600L
        )

        // accWeeklyLater 离周重置还有 144 小时 (6 天)
        val snapLater = createSnapshot(
            account = accWeeklyLater,
            fiveHourPct = 98,
            fiveHourResetSeconds = 173 * 60L,
            weeklyPct = 85,
            weeklyResetSeconds = 144 * 3600L
        )

        val comparator = AccountUtilityComparator(
            quotas = mapOf(accWeeklySooner.id to snapSooner, accWeeklyLater.id to snapLater),
            family = "gemini",
            nowEpochSecondsProvider = { fixedNow }
        )

        val diff = comparator.compare(accWeeklySooner, accWeeklyLater)
        assertTrue(diff < 0, "5h 得分打平时，周重置更早到来 (1.5天 vs 6天) 的账号优先抢救周配额")

        val sorted = listOf(accWeeklyLater, accWeeklySooner).sortedWith(comparator)
        assertEquals(listOf(accWeeklySooner, accWeeklyLater), sorted)
    }

    @Test
    fun testDynamicModelFamilySeparation() {
        val accClaudeDeadGeminiHealth = createAccount("acc1", "acc1@example.com", claudeStatus = ClaudeStatus.RATE_LIMITED)
        val accClaudeHealthGeminiUrgent = createAccount("acc2", "acc2@example.com", claudeStatus = ClaudeStatus.AVAILABLE)

        // acc1: Gemini 80% (4h 重置，非临期)；Claude 2% (10m 重置，濒死)
        val snap1 = createMultiFamilySnapshot(
            account = accClaudeDeadGeminiHealth,
            gemini5hPct = 80,
            gemini5hResetSeconds = 4 * 3600L,
            geminiWeeklyPct = 90,
            geminiWeeklyResetSeconds = 3 * 24 * 3600L,
            claude5hPct = 2,
            claude5hResetSeconds = 10 * 60L,
            claudeWeeklyPct = 2,
            claudeWeeklyResetSeconds = 3 * 24 * 3600L
        )

        // acc2: Gemini 90% (2h 重置，处于 3h 临期冲刺)；Claude 95% (4h 重置，健康充裕)
        val snap2 = createMultiFamilySnapshot(
            account = accClaudeHealthGeminiUrgent,
            gemini5hPct = 90,
            gemini5hResetSeconds = 2 * 3600L,
            geminiWeeklyPct = 90,
            geminiWeeklyResetSeconds = 3 * 24 * 3600L,
            claude5hPct = 95,
            claude5hResetSeconds = 4 * 3600L,
            claudeWeeklyPct = 95,
            claudeWeeklyResetSeconds = 3 * 24 * 3600L
        )

        val quotas = mapOf(accClaudeDeadGeminiHealth.id to snap1, accClaudeHealthGeminiUrgent.id to snap2)

        // 场景 1：当前请求为 Gemini 模型
        val geminiComparator = AccountUtilityComparator(
            quotas = quotas,
            family = "gemini",
            nowEpochSecondsProvider = { fixedNow }
        )
        // 在 Gemini 模式下：acc2 (Gemini 90%, 2h 临期) 必须优先于 acc1 (Gemini 80%, 4h)
        // 且 acc1 的 Claude 濒死绝对不能影响其参与 Gemini 调度！
        val diffGemini = geminiComparator.compare(accClaudeHealthGeminiUrgent, accClaudeDeadGeminiHealth)
        assertTrue(diffGemini < 0, "Gemini 请求下只看 Gemini：2h 临期号 (acc2) 优先于 4h 号 (acc1)，且不被 Claude 濒死误杀")

        // 场景 2：当前请求为 Claude 模型
        val claudeComparator = AccountUtilityComparator(
            quotas = quotas,
            family = "claude",
            nowEpochSecondsProvider = { fixedNow }
        )
        // 在 Claude 模式下：acc1 的 Claude 配额仅 2% 且 RATE_LIMITED，必须被严格排在最后！acc2 胜出
        val diffClaude = claudeComparator.compare(accClaudeHealthGeminiUrgent, accClaudeDeadGeminiHealth)
        assertTrue(diffClaude < 0, "Claude 请求下只看 Claude：Claude 濒死账号必须排在最后")
    }

    private fun createMultiFamilySnapshot(
        account: AccountInfo,
        gemini5hPct: Int,
        gemini5hResetSeconds: Long? = null,
        geminiWeeklyPct: Int? = null,
        geminiWeeklyResetSeconds: Long? = null,
        claude5hPct: Int? = null,
        claude5hResetSeconds: Long? = null,
        claudeWeeklyPct: Int? = null,
        claudeWeeklyResetSeconds: Long? = null
    ): AccountQuotaSnapshot {
        val groups = mutableListOf<QuotaGroup>()
        val geminiBuckets = mutableListOf<ModelQuotaInfo>()
        geminiBuckets.add(
            ModelQuotaInfo(
                id = "gemini-5h",
                displayName = "Gemini 5h",
                family = "gemini",
                window = QuotaWindow.FIVE_HOUR,
                remainingFraction = gemini5hPct / 100.0,
                percentage = gemini5hPct,
                resetTimeEpochSeconds = gemini5hResetSeconds?.let { fixedNow + it }
            )
        )
        if (geminiWeeklyPct != null) {
            geminiBuckets.add(
                ModelQuotaInfo(
                    id = "gemini-weekly",
                    displayName = "Gemini Weekly",
                    family = "gemini",
                    window = QuotaWindow.WEEKLY,
                    remainingFraction = geminiWeeklyPct / 100.0,
                    percentage = geminiWeeklyPct,
                    resetTimeEpochSeconds = geminiWeeklyResetSeconds?.let { fixedNow + it }
                )
            )
        }
        groups.add(QuotaGroup(family = "gemini", label = "Gemini", displayName = "Gemini Group", buckets = geminiBuckets))

        if (claude5hPct != null) {
            val claudeBuckets = mutableListOf<ModelQuotaInfo>()
            claudeBuckets.add(
                ModelQuotaInfo(
                    id = "claude-5h",
                    displayName = "Claude 5h",
                    family = "claude",
                    window = QuotaWindow.FIVE_HOUR,
                    remainingFraction = claude5hPct / 100.0,
                    percentage = claude5hPct,
                    resetTimeEpochSeconds = claude5hResetSeconds?.let { fixedNow + it }
                )
            )
            if (claudeWeeklyPct != null) {
                claudeBuckets.add(
                    ModelQuotaInfo(
                        id = "claude-weekly",
                        displayName = "Claude Weekly",
                        family = "claude",
                        window = QuotaWindow.WEEKLY,
                        remainingFraction = claudeWeeklyPct / 100.0,
                        percentage = claudeWeeklyPct,
                        resetTimeEpochSeconds = claudeWeeklyResetSeconds?.let { fixedNow + it }
                    )
                )
            }
            groups.add(QuotaGroup(family = "claude", label = "Claude", displayName = "Claude Group", buckets = claudeBuckets))
        }

        return AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            groups = groups
        )
    }

    @Test
    fun testAccountUrgencyDiagnose() {
        val nearDeathAcc = createAccount("acc_dead", "dead@test.com")
        val weeklySAcc = createAccount("acc_s", "s@test.com")
        val fiveHourAAcc = createAccount("acc_a", "a@test.com")
        val normalBAcc = createAccount("acc_b", "b@test.com")

        val quotas = mapOf(
            nearDeathAcc.id to createSnapshot(nearDeathAcc, fiveHourPct = 3, fiveHourResetSeconds = 3600),
            weeklySAcc.id to createSnapshot(weeklySAcc, fiveHourPct = 80, fiveHourResetSeconds = 10000, weeklyPct = 70, weeklyResetSeconds = 7200),
            fiveHourAAcc.id to createSnapshot(fiveHourAAcc, fiveHourPct = 60, fiveHourResetSeconds = 1800, weeklyPct = 90, weeklyResetSeconds = 200000),
            normalBAcc.id to createSnapshot(normalBAcc, fiveHourPct = 80, fiveHourResetSeconds = 30000, weeklyPct = 85, weeklyResetSeconds = 300000)
        )

        val comparator = AccountUtilityComparator(
            quotas = quotas,
            family = "gemini",
            nowEpochSecondsProvider = { fixedNow }
        )

        val deadDiag = comparator.diagnose(nearDeathAcc)
        assertEquals(AccountUrgencyDiagnosis.UrgencyTier.NEAR_DEATH, deadDiag.tier)
        assertTrue(deadDiag.isNearDeath)

        val sDiag = comparator.diagnose(weeklySAcc)
        assertEquals(AccountUrgencyDiagnosis.UrgencyTier.WEEKLY_URGENT, sDiag.tier)
        assertTrue(sDiag.isWeeklyUrgent)
        assertTrue(sDiag.weeklyScore > 0.0)

        val aDiag = comparator.diagnose(fiveHourAAcc)
        assertEquals(AccountUrgencyDiagnosis.UrgencyTier.FIVE_HOUR_SPRINT, aDiag.tier)
        assertTrue(aDiag.isFiveHourUrgent)
        assertTrue(aDiag.fiveHourScore > 0.0)
        // 开放式真实打分：打破人造天花板，真实展示物理紧迫度
        assertEquals("120.0", aDiag.formattedFiveHourScore())
        assertEquals("184.8", aDiag.formattedCombinedScore())
        assertEquals("184.8分", aDiag.primaryScoreSummary())

        val bDiag = comparator.diagnose(normalBAcc)
        assertEquals(AccountUrgencyDiagnosis.UrgencyTier.NORMAL, bDiag.tier)
        assertTrue(!bDiag.isNearDeath && !bDiag.isWeeklyUrgent && !bDiag.isFiveHourUrgent)
        assertEquals("9.6", bDiag.formattedFiveHourScore())
        assertEquals("52.8", bDiag.formattedCombinedScore())
        assertEquals("52.8分", bDiag.primaryScoreSummary())
    }

    @Test
    fun testExpiredAccountShowsCredentialExpiredBadgeInsteadOfBelowThreshold() {
        val expiredAcc = createAccount("acc_expired", "expired@test.com", status = AccountStatus.EXPIRED)
        // 失效账号仍保留上次成功拉取的历史配额快照，避免误判为"低于阈值"
        val snapshot = createSnapshot(
            account = expiredAcc,
            fiveHourPct = 100,
            fiveHourResetSeconds = 3600,
            weeklyPct = 99,
            weeklyResetSeconds = 90000
        ).copy(isError = true, errorMessage = "HTTP 401 Unauthorized: Access Token 已失效")

        val comparator = AccountUtilityComparator(
            quotas = mapOf(expiredAcc.id to snapshot),
            family = "gemini",
            nowEpochSecondsProvider = { fixedNow }
        )

        val diag = comparator.diagnose(expiredAcc)
        assertEquals(AccountUrgencyDiagnosis.UrgencyTier.NEAR_DEATH, diag.tier)
        assertTrue(diag.isCredentialExpired)
        assertEquals("账号失效", diag.unavailableBadgeText())
        assertEquals("Account Expired", diag.unavailableBadgeText(isEnglish = true))
        assertTrue(diag.description.contains("凭据"))
    }

    @Test
    fun testSnapshotUnauthorizedMessageAloneAlsoTriggersCredentialExpiredBadge() {
        val standbyAcc = createAccount("acc_401", "unauthorized@test.com")
        val snapshot = createSnapshot(
            account = standbyAcc,
            fiveHourPct = 100,
            fiveHourResetSeconds = 3600,
            weeklyPct = 99,
            weeklyResetSeconds = 90000
        ).copy(isError = true, errorMessage = "HTTP 401 Unauthorized: Access Token 已失效")

        val comparator = AccountUtilityComparator(
            quotas = mapOf(standbyAcc.id to snapshot),
            family = "gemini",
            nowEpochSecondsProvider = { fixedNow }
        )

        val diag = comparator.diagnose(standbyAcc)
        assertTrue(diag.isCredentialExpired)
        assertEquals("账号失效", diag.unavailableBadgeText())
    }

    @Test
    fun testLowQuotaAccountStillShowsBelowThresholdBadge() {
        val lowAcc = createAccount("acc_low", "low@test.com")
        val snapshot = createSnapshot(
            account = lowAcc,
            fiveHourPct = 3,
            fiveHourResetSeconds = 3600,
            weeklyPct = 80,
            weeklyResetSeconds = 90000
        )

        val comparator = AccountUtilityComparator(
            quotas = mapOf(lowAcc.id to snapshot),
            family = "gemini",
            nowEpochSecondsProvider = { fixedNow }
        )

        val diag = comparator.diagnose(lowAcc)
        assertEquals(AccountUrgencyDiagnosis.UrgencyTier.NEAR_DEATH, diag.tier)
        assertTrue(!diag.isCredentialExpired)
        assertEquals("低于阈值", diag.unavailableBadgeText())
    }

    @Test
    fun testEarliestWeeklyResetWinsRegardlessOfWeeklyQuotaPercentage() {
        val accYuhaochen = createAccount("yuhaochen", "demo057@lab.test")
        val accOther = createAccount("other", "other@example.com")

        // yuhaochen: 5h 配额 59% > 阈值，周配额 1%，周重置 2 天 17 小时 (65 小时 = 234000s，全场最早)
        val snapYuhaochen = createSnapshot(
            account = accYuhaochen,
            fiveHourPct = 59,
            fiveHourResetSeconds = 3 * 3600L,
            weeklyPct = 1,
            weeklyResetSeconds = 65 * 3600L
        )

        // other: 5h 配额 80%，周配额 100%，周重置 6 天 (518400s)
        val snapOther = createSnapshot(
            account = accOther,
            fiveHourPct = 80,
            fiveHourResetSeconds = 3 * 3600L,
            weeklyPct = 100,
            weeklyResetSeconds = 6 * 24 * 3600L
        )

        val comparator = AccountUtilityComparator(
            quotas = mapOf(accYuhaochen.id to snapYuhaochen, accOther.id to snapOther),
            family = "gemini",
            nowEpochSecondsProvider = { fixedNow }
        )

        val diff = comparator.compare(accYuhaochen, accOther)
        assertTrue(diff < 0, "周重置最早的账号 (yuhaochen) 必须优先于周重置更晚的账号 (other)")

        val diagYuhaochen = comparator.diagnose(accYuhaochen)
        assertTrue(diagYuhaochen.combinedScore > 50.0, "yuhaochen 不再被惩罚至 4.9 分，而是获得极具竞争力的紧迫分 (${diagYuhaochen.combinedScore})")

        val sorted = listOf(accOther, accYuhaochen).sortedWith(comparator)
        assertEquals(listOf(accYuhaochen, accOther), sorted)
    }

    @Test
    fun testEarliestWeeklyResetWinsEvenWhenOtherAccountHasShorterFiveHourReset() {
        val accYuhaochen = createAccount("yuhaochen", "demo057@lab.test")
        val accOtherSprint5h = createAccount("other_sprint_5h", "other_sprint@example.com")

        // yuhaochen: 5h 配额 59% > 阈值，周配额 1%，周重置 2 天 17 小时 (65 小时 = 234000s，全场最早)
        val snapYuhaochen = createSnapshot(
            account = accYuhaochen,
            fiveHourPct = 59,
            fiveHourResetSeconds = 3 * 3600L,
            weeklyPct = 1,
            weeklyResetSeconds = 65 * 3600L
        )

        // other_sprint_5h: 周重置 6 天 (518400s 远期)，但 5h 倒计时仅剩 15 分钟 (900s 冲刺，5h 得分高达 320分)
        val snapOtherSprint5h = createSnapshot(
            account = accOtherSprint5h,
            fiveHourPct = 80,
            fiveHourResetSeconds = 15 * 60L,
            weeklyPct = 100,
            weeklyResetSeconds = 6 * 24 * 3600L
        )

        val comparator = AccountUtilityComparator(
            quotas = mapOf(accYuhaochen.id to snapYuhaochen, accOtherSprint5h.id to snapOtherSprint5h),
            family = "gemini",
            nowEpochSecondsProvider = { fixedNow }
        )

        val diff = comparator.compare(accYuhaochen, accOtherSprint5h)
        assertTrue(diff < 0, "即使远期周账号拥有极短 5h 倒计时，周重置最早的账号 (yuhaochen) 依然必须优先消耗以避免周额度永久浪费")

        val sorted = listOf(accOtherSprint5h, accYuhaochen).sortedWith(comparator)
        assertEquals(listOf(accYuhaochen, accOtherSprint5h), sorted)
    }
}


