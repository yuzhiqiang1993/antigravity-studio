package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull

class PoolQuotaAggregatorTest {

    private fun createDummyAccount(id: String, email: String = "user$id@test.com"): AccountInfo {
        return AccountInfo(
            id = id,
            profile = AccountProfile(email = email, name = id, tier = AccountTier.PRO),
            tokens = OAuthTokens(accessToken = "token", refreshToken = "refresh", expiryTimestamp = 0L)
        )
    }

    private fun createSnapshot(
        accountId: String,
        gemini5h: Int,
        geminiWeekly: Int,
        claude5h: Int? = null,
        claudeWeekly: Int? = null,
        isForbidden: Boolean = false,
        isError: Boolean = false
    ): AccountQuotaSnapshot {
        val groups = mutableListOf<QuotaGroup>()

        groups.add(
            QuotaGroup(
                family = "gemini",
                label = "Gemini",
                displayName = "Gemini 模型",
                buckets = listOf(
                    ModelQuotaInfo(id = "gemini-5h", displayName = "5小时", window = QuotaWindow.FIVE_HOUR, percentage = gemini5h),
                    ModelQuotaInfo(id = "gemini-weekly", displayName = "周额度", window = QuotaWindow.WEEKLY, percentage = geminiWeekly)
                )
            )
        )

        if (claude5h != null && claudeWeekly != null) {
            groups.add(
                QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude 模型",
                    buckets = listOf(
                        ModelQuotaInfo(id = "claude-5h", displayName = "5小时", window = QuotaWindow.FIVE_HOUR, percentage = claude5h),
                        ModelQuotaInfo(id = "claude-weekly", displayName = "周额度", window = QuotaWindow.WEEKLY, percentage = claudeWeekly)
                    )
                )
            )
        }

        return AccountQuotaSnapshot(
            accountId = accountId,
            email = "user$accountId@test.com",
            groups = groups,
            isForbidden = isForbidden,
            isError = isError
        )
    }

    @Test
    fun test16AccountsFullQuota() {
        val accounts = (1..16).map { createDummyAccount("$it") }
        val quotas = accounts.associate { it.id to createSnapshot(it.id, 100, 100, 100, 100) }

        val summaries = PoolQuotaAggregator.calculate(accounts, quotas)
        val gemini = summaries.firstOrNull { it.family == "gemini" }
        val claude = summaries.firstOrNull { it.family == "claude" }

        assertNotNull(gemini)
        assertNotNull(gemini.fiveHour)
        assertEquals(1600, gemini.fiveHour.maxPercentSum)
        assertEquals(1600, gemini.fiveHour.remainingPercentSum)
        assertEquals(100, gemini.fiveHour.overallPercentage)
        assertEquals(16, gemini.fiveHour.validAccountCount)

        assertNotNull(claude)
        assertNotNull(claude.weekly)
        assertEquals(1600, claude.weekly.maxPercentSum)
        assertEquals(1600, claude.weekly.remainingPercentSum)
        assertEquals(100, claude.weekly.overallPercentage)
    }

    @Test
    fun testPartialQuotaSumAndExhausted() {
        val a1 = createDummyAccount("1")
        val a2 = createDummyAccount("2")
        val accounts = listOf(a1, a2)

        // a1: 5h 98%, weekly 43%
        // a2: 5h 0%, weekly 71%
        val quotas = mapOf(
            "1" to createSnapshot("1", 98, 43),
            "2" to createSnapshot("2", 0, 71)
        )

        val summaries = PoolQuotaAggregator.calculate(accounts, quotas)
        val gemini = summaries.first { it.family == "gemini" }
        val fiveHour = gemini.fiveHour
        val weekly = gemini.weekly

        assertNotNull(fiveHour)
        assertNotNull(weekly)

        // 5h: 98 + 0 = 98 / 200 => 49%
        assertEquals(98, fiveHour.remainingPercentSum)
        assertEquals(200, fiveHour.maxPercentSum)
        assertEquals(49, fiveHour.overallPercentage)
        assertEquals(1, fiveHour.exhaustedAccountCount)

        // weekly: 43 + 71 = 114 / 200 => 57%
        assertEquals(114, weekly.remainingPercentSum)
        assertEquals(200, weekly.maxPercentSum)
        assertEquals(57, weekly.overallPercentage)
        assertEquals(0, weekly.exhaustedAccountCount)
    }

    @Test
    fun testAsymmetricClaudeQuota() {
        // 4 个账号，但只有 2 个账号开通了 Claude
        val accounts = (1..4).map { createDummyAccount("$it") }
        val quotas = mapOf(
            "1" to createSnapshot("1", 100, 100, 100, 50),
            "2" to createSnapshot("2", 100, 100, 80, 50),
            "3" to createSnapshot("3", 100, 100), // 无 Claude
            "4" to createSnapshot("4", 100, 100)  // 无 Claude
        )

        val summaries = PoolQuotaAggregator.calculate(accounts, quotas)
        val gemini = summaries.first { it.family == "gemini" }
        val claude = summaries.first { it.family == "claude" }

        // Gemini 分母应该为 400%
        assertEquals(400, gemini.fiveHour?.maxPercentSum)
        assertEquals(400, gemini.fiveHour?.remainingPercentSum)

        // Claude 分母只计算 2 个支持的账号 => 200%，而不是 400%！
        assertNotNull(claude.fiveHour)
        assertEquals(200, claude.fiveHour.maxPercentSum)
        assertEquals(180, claude.fiveHour.remainingPercentSum) // 100 + 80
        assertEquals(90, claude.fiveHour.overallPercentage)
        assertEquals(2, claude.fiveHour.validAccountCount)

        assertNotNull(claude.weekly)
        assertEquals(200, claude.weekly.maxPercentSum)
        assertEquals(100, claude.weekly.remainingPercentSum) // 50 + 50
        assertEquals(50, claude.weekly.overallPercentage)
    }

    @Test
    fun testEmptyAccounts() {
        val summaries = PoolQuotaAggregator.calculate(emptyList(), emptyMap())
        assertEquals(0, summaries.size)
    }

    @Test
    fun testUnknownAndFailedSnapshotsDoNotInflateAverage() {
        val accounts = (1..4).map { createDummyAccount("$it") }
        val quotas = mapOf(
            "1" to createSnapshot("1", 60, 40),
            "3" to createSnapshot("3", 100, 100, isForbidden = true),
            "4" to createSnapshot("4", 100, 100, isError = true)
        )

        val gemini = PoolQuotaAggregator.calculate(accounts, quotas).single()
        assertEquals(60, gemini.fiveHour?.overallPercentage)
        assertEquals(40, gemini.weekly?.overallPercentage)
        assertEquals(1, gemini.fiveHour?.validAccountCount)
        assertEquals(1, gemini.weekly?.validAccountCount)
        assertEquals(0, gemini.fiveHour?.exhaustedAccountCount)
        assertEquals(emptyList(), PoolQuotaAggregator.calculate(accounts, emptyMap()))
    }

    @Test
    fun testExcludedAccountsAreNotIncludedInAverage() {
        val accounts = listOf(createDummyAccount("1"), createDummyAccount("2"))
        val quotas = mapOf(
            "1" to createSnapshot("1", 20, 30),
            "2" to createSnapshot("2", 100, 100)
        )

        val gemini = PoolQuotaAggregator.calculate(accounts, quotas, setOf("2")).single()
        assertEquals(20, gemini.fiveHour?.overallPercentage)
        assertEquals(1, gemini.fiveHour?.validAccountCount)
    }

    @Test
    fun testMissingWindowIsNotCopiedFromAnotherWindow() {
        val account = createDummyAccount("1")
        val snapshot = AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini",
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "gemini-weekly",
                            displayName = "周额度",
                            window = QuotaWindow.WEEKLY,
                            percentage = 42
                        )
                    )
                )
            )
        )

        val gemini = PoolQuotaAggregator.calculate(listOf(account), mapOf(account.id to snapshot)).single()
        assertNull(gemini.fiveHour)
        assertEquals(42, gemini.weekly?.overallPercentage)
        assertEquals(1, gemini.weekly?.validAccountCount)
    }

    @Test
    fun testEffectiveCapacityWithWeeklyExhaustedGating() {
        val a1 = createDummyAccount("1")
        val a2 = createDummyAccount("2")
        val accounts = listOf(a1, a2)

        // a1: Claude 5h 94%, weekly 0% (被周额度耗尽锁死)
        // a2: Claude 5h 59%, weekly 17% (周额度 > 0，实打实输出 59%)
        val quotas = mapOf(
            "1" to createSnapshot("1", 100, 100, claude5h = 94, claudeWeekly = 0),
            "2" to createSnapshot("2", 100, 100, claude5h = 59, claudeWeekly = 17)
        )

        val summaries = PoolQuotaAggregator.calculate(accounts, quotas)
        val claude = summaries.first { it.family == "claude" }

        // 1. 原始 5h 窗口保持纯净: (94 + 59) / 2 = 76.5% => 77%
        assertEquals(77, claude.fiveHour?.overallPercentage)
        assertEquals(153, claude.fiveHour?.remainingPercentSum)
        assertEquals(0, claude.fiveHour?.exhaustedAccountCount)

        // 2. 原始周额度窗口保持纯净: (0 + 17) / 2 = 8.5% => 9%
        assertEquals(9, claude.weekly?.overallPercentage)
        assertEquals(1, claude.weekly?.exhaustedAccountCount)

        // 3. 有效可调度容量: a1 贡献 0% (被锁死), a2 贡献 59% (不受 17% 截断)
        // (0 + 59) / 200 => 29.5% => 30%
        val effective = claude.effectiveCapacity
        assertNotNull(effective)
        assertEquals(30, effective.overallPercentage)
        assertEquals(59, effective.remainingPercentSum)
        assertEquals(200, effective.maxPercentSum)
        assertEquals(2, effective.validAccountCount)
        assertEquals(1, effective.exhaustedAccountCount)
    }
}
