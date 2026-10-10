package com.yuzhiqiang.antigravity.domain.model.quota

import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

class AccountQuotaClaudeEvaluationTest {

    private val evaluator = AccountQuotaEvaluator()

    @Test
    fun claudeGroupsZeroQuotaOverridesCatalogStaticModelQuota() {
        val staticCatalogModel = ModelQuotaInfo(
            id = "claude-3-7-sonnet",
            displayName = "Claude 3.7 Sonnet",
            family = "claude",
            remainingFraction = 1.0
        )

        val realClaudeFiveHourBucket = ModelQuotaInfo(
            id = "claude-5h",
            displayName = "Claude 5小时配额",
            family = "claude",
            remainingFraction = 0.0
        )

        val realClaudeWeeklyBucket = ModelQuotaInfo(
            id = "claude-weekly",
            displayName = "Claude 周配额",
            family = "claude",
            window = QuotaWindow.WEEKLY,
            remainingFraction = 0.5
        )

        val snapshot = AccountQuotaSnapshot(
            accountId = "acc-1",
            email = "user@example.com",
            models = listOf(staticCatalogModel),
            groups = listOf(
                QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude",
                    buckets = listOf(realClaudeFiveHourBucket, realClaudeWeeklyBucket)
                )
            )
        )

        val primaryClaude = snapshot.claudeQuota()
        assertNotNull(primaryClaude)
        assertEquals(0, primaryClaude.percentage)
        assertEquals(0.0, primaryClaude.remainingFraction)
        assertTrue(primaryClaude.isExhausted)

        val fiveHourQuotas = snapshot.fiveHourQuotasForFamily("claude", "claude-3-7-sonnet")
        assertEquals(1, fiveHourQuotas.size)
        val extracted = fiveHourQuotas.first()
        assertEquals(0, extracted.percentage)
        assertEquals(0.0, extracted.remainingFraction)
        assertTrue(extracted.isExhausted)

        val quotas = mapOf("acc-1" to snapshot)
        val hasRemaining = evaluator.hasFiveHourQuotaRemaining(
            quotas = quotas,
            accountId = "acc-1",
            family = "claude",
            modelId = "claude-3-7-sonnet"
        )
        assertFalse(hasRemaining, "Claude 5h 配额为 0% 时，hasFiveHourQuotaRemaining 必须返回 false")

        val isBelow = evaluator.isAccountBelowThreshold(
            quotas = quotas,
            accountId = "acc-1",
            thresholdPercent = 5,
            enablePreemptiveRelay = true,
            isRateLimited = false,
            modelId = "claude-3-7-sonnet"
        )
        assertTrue(isBelow, "Claude 5h 配额为 0% 时，isAccountBelowThreshold 必须返回 true")
    }

    @Test
    fun resolveModelFamilyRecognizesClaudeAliases() {
        for ((family, models) in mapOf(
            "claude" to listOf("claude-3-7-sonnet", "sonnet-3.7", "models/sonnet-3-5", "opus-4", "haiku-3.5", "anthropic.claude-v2"),
            "gemini" to listOf("gemini-2.5-pro", "gemini-2.5-flash")
        )) {
            models.forEach { assertEquals(family, AccountQuotaSnapshot.resolveModelFamily(it), it) }
        }
    }

    @Test
    fun accountWithOnlyWeeklyQuotaNotKilledPrematurely() {
        val weeklyBucket = ModelQuotaInfo(
            id = "claude-weekly",
            displayName = "Claude 周配额",
            family = "claude",
            window = QuotaWindow.WEEKLY,
            remainingFraction = 0.8
        )

        val snapshot = AccountQuotaSnapshot(
            accountId = "acc-weekly-only",
            email = "weekly@example.com",
            groups = listOf(
                QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude",
                    buckets = listOf(weeklyBucket)
                )
            )
        )

        val quotas = mapOf("acc-weekly-only" to snapshot)
        val hasRemaining = evaluator.hasFiveHourQuotaRemaining(
            quotas = quotas,
            accountId = "acc-weekly-only",
            family = "claude",
            modelId = "claude-3-7-sonnet"
        )
        assertTrue(hasRemaining, "仅周配额但余量充裕时，不可被 hasFiveHourQuotaRemaining 误杀为 false")

        val capacity = evaluator.getEffectiveCapacity(
            quotas = quotas,
            accountId = "acc-weekly-only",
            family = "claude",
            modelId = "claude-3-7-sonnet"
        )
        assertTrue(capacity > 0.0, "有效容量应基于周配额正常计算")
    }

    @Test
    fun accountWithOnlyFiveHourQuotaEligibleForWeeklyResetSelection() {
        val fiveHourBucket = ModelQuotaInfo(
            id = "claude-5h",
            displayName = "Claude 5小时配额",
            family = "claude",
            window = QuotaWindow.FIVE_HOUR,
            remainingFraction = 0.85
        )

        val snapshot = AccountQuotaSnapshot(
            accountId = "acc-5h-only",
            email = "fivehour@example.com",
            groups = listOf(
                QuotaGroup(
                    family = "claude",
                    label = "Claude",
                    displayName = "Claude",
                    buckets = listOf(fiveHourBucket)
                )
            )
        )

        val eligible = evaluator.isEligibleForWeeklyResetSelection(
            snapshot = snapshot,
            family = "claude",
            thresholdPercent = 5,
            nowEpochSeconds = System.currentTimeMillis() / 1000L,
            modelId = "claude-3-7-sonnet"
        )
        assertTrue(eligible, "仅有健康 5 小时配额（无周配额）的 Claude 账号必须能通过选号准入判定，严禁被误杀")
    }
}
