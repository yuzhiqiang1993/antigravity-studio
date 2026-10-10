package com.yuzhiqiang.antigravity.domain.model.quota

import org.junit.Test
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AccountQuotaZeroEvaluationTest {

    private val evaluator = AccountQuotaEvaluator()

    @Test
    fun testWhenQuotaIsHealthyReturnsFalse() {
        // 5小时 80%，周额度 100%
        val snapshot = AccountQuotaSnapshot(
            accountId = "acc-healthy",
            email = "healthy@example.com",
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini",
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "gemini-5h",
                            displayName = "5小时额度",
                            family = "gemini",
                            window = QuotaWindow.FIVE_HOUR,
                            percentage = 80,
                            remainingFraction = 0.8,
                            isExhausted = false
                        ),
                        ModelQuotaInfo(
                            id = "gemini-weekly",
                            displayName = "周额度",
                            family = "gemini",
                            window = QuotaWindow.WEEKLY,
                            percentage = 100,
                            remainingFraction = 1.0,
                            isExhausted = false
                        )
                    )
                )
            )
        )
        val quotas = mapOf("acc-healthy" to snapshot)
        assertFalse(
            evaluator.isQuotaZero(quotas, "acc-healthy", "gemini", "gemini-2.5-pro"),
            "额度充裕时 isQuotaZero 必须返回 false"
        )
    }

    @Test
    fun testWhenFiveHourQuotaIsZeroReturnsTrue() {
        // 5小时 0%（耗尽），周额度 100%
        val snapshot = AccountQuotaSnapshot(
            accountId = "acc-5h-zero",
            email = "zero5h@example.com",
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini",
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "gemini-5h",
                            displayName = "5小时额度",
                            family = "gemini",
                            window = QuotaWindow.FIVE_HOUR,
                            percentage = 0,
                            remainingFraction = 0.0,
                            isExhausted = true
                        ),
                        ModelQuotaInfo(
                            id = "gemini-weekly",
                            displayName = "周额度",
                            family = "gemini",
                            window = QuotaWindow.WEEKLY,
                            percentage = 100,
                            remainingFraction = 1.0,
                            isExhausted = false
                        )
                    )
                )
            )
        )
        val quotas = mapOf("acc-5h-zero" to snapshot)
        assertTrue(
            evaluator.isQuotaZero(quotas, "acc-5h-zero", "gemini", "gemini-2.5-pro"),
            "5小时额度为 0 时 isQuotaZero 必须返回 true"
        )
    }

    @Test
    fun testWhenWeeklyQuotaIsZeroReturnsTrue() {
        // 5小时 100%，周额度 0%（耗尽）
        val snapshot = AccountQuotaSnapshot(
            accountId = "acc-weekly-zero",
            email = "zeroweekly@example.com",
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini",
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "gemini-5h",
                            displayName = "5小时额度",
                            family = "gemini",
                            window = QuotaWindow.FIVE_HOUR,
                            percentage = 100,
                            remainingFraction = 1.0,
                            isExhausted = false
                        ),
                        ModelQuotaInfo(
                            id = "gemini-weekly",
                            displayName = "周额度",
                            family = "gemini",
                            window = QuotaWindow.WEEKLY,
                            percentage = 0,
                            remainingFraction = 0.0,
                            isExhausted = true
                        )
                    )
                )
            )
        )
        val quotas = mapOf("acc-weekly-zero" to snapshot)
        assertTrue(
            evaluator.isQuotaZero(quotas, "acc-weekly-zero", "gemini", "gemini-2.5-pro"),
            "周额度为 0 时 isQuotaZero 必须返回 true"
        )
    }

    @Test
    fun testWhenQuotaBelowThresholdButNotZeroReturnsFalse() {
        // 5小时 10%（虽然低于20%门槛，但额度并未清零），周额度 50%
        val snapshot = AccountQuotaSnapshot(
            accountId = "acc-low",
            email = "low@example.com",
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini",
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "gemini-5h",
                            displayName = "5小时额度",
                            family = "gemini",
                            window = QuotaWindow.FIVE_HOUR,
                            percentage = 10,
                            remainingFraction = 0.1,
                            isExhausted = false
                        ),
                        ModelQuotaInfo(
                            id = "gemini-weekly",
                            displayName = "周额度",
                            family = "gemini",
                            window = QuotaWindow.WEEKLY,
                            percentage = 50,
                            remainingFraction = 0.5,
                            isExhausted = false
                        )
                    )
                )
            )
        )
        val quotas = mapOf("acc-low" to snapshot)
        assertFalse(
            evaluator.isQuotaZero(quotas, "acc-low", "gemini", "gemini-2.5-pro"),
            "额度为 10% 时尚未清零，isQuotaZero 必须返回 false"
        )
    }

    @Test
    fun testWhenNoSnapshotExistsReturnsFalse() {
        assertFalse(
            evaluator.isQuotaZero(emptyMap(), "acc-missing", "gemini"),
            "无快照时不应盲目断定额度清零"
        )
    }
}
