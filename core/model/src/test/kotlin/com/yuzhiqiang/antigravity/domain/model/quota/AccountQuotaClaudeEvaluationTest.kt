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
        // 模拟真实场景：
        // 官方 models 列表给 claude-3-7-sonnet 默认赋 1.0 (100%)，
        // 而官方 groups 真实返回 Claude 5h 额度已降至 0% (已耗尽)。
        val staticCatalogModel = ModelQuotaInfo(
            id = "claude-3-7-sonnet",
            displayName = "Claude 3.7 Sonnet",
            family = "claude",
            window = QuotaWindow.FIVE_HOUR,
            remainingFraction = 1.0,
            percentage = 100,
            isExhausted = false
        )

        val realClaudeFiveHourBucket = ModelQuotaInfo(
            id = "claude-5h",
            displayName = "Claude 5小时配额",
            family = "claude",
            window = QuotaWindow.FIVE_HOUR,
            remainingFraction = 0.0,
            percentage = 0,
            isExhausted = true
        )

        val realClaudeWeeklyBucket = ModelQuotaInfo(
            id = "claude-weekly",
            displayName = "Claude 周配额",
            family = "claude",
            window = QuotaWindow.WEEKLY,
            remainingFraction = 0.5,
            percentage = 50,
            isExhausted = false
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

        // 1. claudeQuota() 必须从 groups 提取真实的 0% 配额
        val primaryClaude = snapshot.claudeQuota()
        assertNotNull(primaryClaude)
        assertEquals(0, primaryClaude.percentage)
        assertEquals(0.0, primaryClaude.remainingFraction)
        assertTrue(primaryClaude.isExhausted)

        // 2. 指定 specificModelId 为 claude-3-7-sonnet 时，fiveHourQuotasForFamily 绝不能返回 models 里的 1.0
        val fiveHourQuotas = snapshot.fiveHourQuotasForFamily("claude", "claude-3-7-sonnet")
        assertEquals(1, fiveHourQuotas.size)
        val extracted = fiveHourQuotas.first()
        assertEquals(0, extracted.percentage)
        assertEquals(0.0, extracted.remainingFraction)
        assertTrue(extracted.isExhausted)

        // 3. AccountQuotaEvaluator 判定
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
        assertEquals("claude", AccountQuotaSnapshot.resolveModelFamily("claude-3-7-sonnet"))
        assertEquals("claude", AccountQuotaSnapshot.resolveModelFamily("sonnet-3.7"))
        assertEquals("claude", AccountQuotaSnapshot.resolveModelFamily("models/sonnet-3-5"))
        assertEquals("claude", AccountQuotaSnapshot.resolveModelFamily("opus-4"))
        assertEquals("claude", AccountQuotaSnapshot.resolveModelFamily("haiku-3.5"))
        assertEquals("claude", AccountQuotaSnapshot.resolveModelFamily("anthropic.claude-v2"))
        assertEquals("gemini", AccountQuotaSnapshot.resolveModelFamily("gemini-2.5-pro"))
        assertEquals("gemini", AccountQuotaSnapshot.resolveModelFamily("gemini-2.5-flash"))
    }

    @Test
    fun accountWithOnlyWeeklyQuotaNotKilledPrematurely() {
        // 账号仅有周额度（无 5 小时槽位）
        val weeklyBucket = ModelQuotaInfo(
            id = "claude-weekly",
            displayName = "Claude 周配额",
            family = "claude",
            window = QuotaWindow.WEEKLY,
            remainingFraction = 0.8,
            percentage = 80,
            isExhausted = false
        )

        val snapshot = AccountQuotaSnapshot(
            accountId = "acc-weekly-only",
            email = "weekly@example.com",
            models = emptyList(),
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
}
