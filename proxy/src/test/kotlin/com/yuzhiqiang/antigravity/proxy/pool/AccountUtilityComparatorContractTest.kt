package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import kotlin.random.Random
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class AccountUtilityComparatorContractTest {
    private val now = 1_700_000_000L

    private fun account(id: String) = AccountInfo(
        id = id,
        profile = AccountProfile(email = "$id@example.invalid"),
        tokens = OAuthTokens("test", "test", 0L)
    )

    private fun snapshot(
        account: AccountInfo,
        weekly: Double,
        fiveHour: Double = 0.5,
        fiveHourSeconds: Long? = 3600L,
        weeklySeconds: Long = 4 * 86400L
    ) = AccountQuotaSnapshot(
        accountId = account.id,
        email = account.email,
        models = listOf(
            ModelQuotaInfo(
                id = "gemini-pro", displayName = "Gemini", family = "gemini",
                remainingFraction = fiveHour, resetTimeEpochSeconds = fiveHourSeconds?.let { now + it }
            ),
            ModelQuotaInfo(
                id = "gemini-weekly", displayName = "Gemini weekly", family = "gemini",
                window = QuotaWindow.WEEKLY, remainingFraction = weekly,
                resetTimeEpochSeconds = now + weeklySeconds
            )
        )
    )

    private fun comparator(quotas: Map<String, AccountQuotaSnapshot>) =
        AccountUtilityComparator(quotas, family = "gemini", nowEpochSecondsProvider = { now })

    private fun permutations(accounts: List<AccountInfo>): List<List<AccountInfo>> =
        if (accounts.isEmpty()) listOf(emptyList())
        else accounts.flatMap { first -> permutations(accounts.filter { it != first }).map { listOf(first) + it } }

    @Test
    fun threeAccountWeeklyProtectionCycleHasOneOrderForEveryInputPermutation() {
        val accounts = listOf("A", "B", "C").map(::account)
        val quotas = accounts.mapIndexed { index, acc ->
            acc.id to snapshot(acc, weekly = listOf(0.4, 0.55, 0.7)[index], fiveHourSeconds = (index + 1) * 3600L)
        }.toMap()
        val cmp = comparator(quotas)
        // 移除 20% 固定硬分档后，按连续双窗口综合紧迫度得分排序，对任意排列输入结果唯一确定，彻底消除循环。
        for (input in permutations(accounts)) {
            assertEquals(listOf("A", "B", "C"), input.sortedWith(cmp).map { it.id })
        }
    }

    @Test
    fun smallWeeklyFractionDifferencesDoNotCreateApproximateEqualityCycle() {
        val accounts = listOf("A", "B", "C").map(::account)
        val quotas = accounts.mapIndexed { index, acc ->
            acc.id to snapshot(
                acc, weekly = listOf(0.5000, 0.5008, 0.5016)[index],
                fiveHourSeconds = null, weeklySeconds = (index + 2) * 86400L
            )
        }.toMap()
        val cmp = comparator(quotas)
        for (input in permutations(accounts)) {
            assertEquals(listOf("C", "B", "A"), input.sortedWith(cmp).map { it.id })
        }
    }

    @Test
    fun continuousCombinedScoreRewardsUrgencyWithoutArtificialBands() {
        // 彻底消除硬分档后：只要周配额充裕 (>= 13%)，不再因跨 0.2/0.4/0.6/0.8 档位压制 60s 临期冲刺账号
        for (boundary in listOf(0.2, 0.4, 0.6, 0.8)) {
            val urgentLower = account("lower")
            val nonUrgentHigher = account("higher")
            val cmp = comparator(mapOf(
                urgentLower.id to snapshot(urgentLower, Math.nextDown(boundary), fiveHourSeconds = 60),
                nonUrgentHigher.id to snapshot(nonUrgentHigher, boundary, fiveHourSeconds = 18000)
            ))
            assertTrue(cmp.compare(urgentLower, nonUrgentHigher) < 0, "周配额充裕 (>=13%) 时不设 20% 硬分档，60s 临期账号必须优先于 18000s 账号")
        }
        val urgent = account("urgent")
        val full = account("full")
        val cmp = comparator(mapOf(
            urgent.id to snapshot(urgent, 0.8, fiveHourSeconds = 60),
            full.id to snapshot(full, 1.0, fiveHourSeconds = 18000)
        ))
        assertTrue(cmp.compare(urgent, full) < 0, "80%与100%均充裕，由紧迫度决定")
    }

    @Test
    fun weeklyUrgencyStillPrecedesFiveHourBudgetProtection() {
        val early = account("early")
        val abundant = account("abundant")
        val cmp = comparator(mapOf(
            early.id to snapshot(early, 0.49, fiveHour = 1.0, fiveHourSeconds = null, weeklySeconds = 150 * 60L),
            abundant.id to snapshot(abundant, 0.72, fiveHour = 1.0, fiveHourSeconds = null, weeklySeconds = 194 * 60L)
        ))
        assertTrue(cmp.compare(abundant, early) < 0, "周临期仍按剩余量/时间，不改为最早时间")
    }

    @Test
    fun clockIsCapturedOnceEvenWhenSourceCrossesResetBoundaries() {
        var reads = 0
        val a = account("a")
        val b = account("b")
        val cmp = AccountUtilityComparator(
            mapOf(a.id to snapshot(a, 0.5, fiveHourSeconds = 1), b.id to snapshot(b, 0.5, fiveHourSeconds = 10)),
            family = "gemini",
            nowEpochSecondsProvider = { now + reads++ * 86400L }
        )
        repeat(10) {
            assertTrue(cmp.compare(a, b) < 0)
            assertTrue(cmp.compare(b, a) > 0)
            assertEquals(0, cmp.compare(a, a))
        }
        assertEquals(1, reads, "同一比较器不能在各次比较中重新取时钟")
    }

    @Test
    fun comparatorIsAntisymmetricTransitiveAndPermutationIndependentAcrossTiers() {
        val random = Random(20260926)
        val accounts = (0 until 30).map { account("account-$it") }
        val quotas = accounts.mapIndexed { index, acc ->
            acc.id to snapshot(
                acc,
                weekly = listOf(0.02, 0.1, 0.1999, 0.2, 0.3999, 0.4, 0.5000, 0.5008, 0.5016, 0.6, 0.8, 1.0).random(random),
                fiveHour = listOf(0.0, 0.05, 0.06, 0.5, 0.9, 1.0).random(random),
                fiveHourSeconds = listOf(null, -1L, 1L, 60L, 1800L, 3600L, 18000L, 18001L).random(random),
                weeklySeconds = listOf(-1L, 60L, 86400L, 86401L, 4 * 86400L).random(random)
            ).copy(isError = index == 0, isForbidden = index == 1)
        }.toMap() - accounts.last().id
        val cmp = comparator(quotas)
        for (a in accounts) {
            assertEquals(0, cmp.compare(a, a))
            for (b in accounts) {
                assertEquals(-cmp.compare(b, a).coerceIn(-1, 1), cmp.compare(a, b).coerceIn(-1, 1))
                for (c in accounts) {
                    if (cmp.compare(a, b) <= 0 && cmp.compare(b, c) <= 0) {
                        assertTrue(cmp.compare(a, c) <= 0, "传递性失败：${a.id}, ${b.id}, ${c.id}")
                    }
                }
            }
        }
        val expected = accounts.sortedWith(cmp)
        repeat(40) { assertEquals(expected, accounts.shuffled(random).sortedWith(cmp)) }
    }
}
