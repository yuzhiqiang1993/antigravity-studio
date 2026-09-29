package com.yuzhiqiang.antigravity.domain.model.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

class QuotaCapacityBenchmarkTest {

    @Test
    fun testClaudeProCapacityCalculation() {
        val group = QuotaGroup(
            family = "claude",
            label = "Claude",
            displayName = "Claude 模型",
            buckets = listOf(
                ModelQuotaInfo(
                    id = "claude-five_hour",
                    displayName = "五小时额度",
                    family = "claude",
                    window = QuotaWindow.FIVE_HOUR,
                    remainingFraction = 0.8,
                    percentage = 80
                ),
                ModelQuotaInfo(
                    id = "claude-weekly",
                    displayName = "周额度",
                    family = "claude",
                    window = QuotaWindow.WEEKLY,
                    remainingFraction = 0.9,
                    percentage = 90
                )
            )
        )

        val report = QuotaCapacityBenchmark.estimateCapacity(group, AccountTier.PRO)

        assertEquals("claude", report.family)
        assertEquals(AccountTier.PRO, report.tier)
        assertEquals("Claude 3.7 Sonnet", report.benchmarkModelName)

        // 5 小时额度检验
        val fiveHour = report.fiveHourEstimate
        assertNotNull(fiveHour)
        assertEquals(400_000L, fiveHour.totalTokens)
        assertEquals(320_000L, fiveHour.remainingTokens)
        assertEquals(2.16, fiveHour.totalCostUsd, 0.001)
        assertEquals(1.728, fiveHour.remainingCostUsd, 0.001)

        // 周额度检验
        val weekly = report.weeklyEstimate
        assertNotNull(weekly)
        // 400_000 / 0.13 = 3076923
        assertEquals(3_076_923L, weekly.totalTokens)
        assertEquals((3_076_923L * 0.9).toLong(), weekly.remainingTokens)
        assertTrue(weekly.totalCostUsd > 16.0)

        // 紧凑文案
        val summary = report.compactSummary()
        assertTrue(summary.contains("320k"))
        assertTrue(summary.contains("$1.73"))

        val zhSummary = report.compactSummary(isChinese = true)
        assertTrue(zhSummary.contains("32 万"))
        assertTrue(zhSummary.contains("$1.73"))
    }

    @Test
    fun testGeminiUltraCapacityCalculation() {
        val group = QuotaGroup(
            family = "gemini",
            label = "Gemini",
            displayName = "Gemini 模型",
            buckets = listOf(
                ModelQuotaInfo(
                    id = "gemini-five_hour",
                    displayName = "五小时额度",
                    family = "gemini",
                    window = QuotaWindow.FIVE_HOUR,
                    remainingFraction = 0.5,
                    percentage = 50
                )
            )
        )

        val report = QuotaCapacityBenchmark.estimateCapacity(group, AccountTier.ULTRA)

        assertEquals("gemini", report.family)
        assertEquals(AccountTier.ULTRA, report.tier)
        // Ultra 是 3 倍: 2M * 3 = 6M Tokens
        val fiveHour = report.fiveHourEstimate
        assertNotNull(fiveHour)
        assertEquals(6_000_000L, fiveHour.totalTokens)
        assertEquals(3_000_000L, fiveHour.remainingTokens)
        // 单价 $2/M: 6M * 2.0 = $12.0
        assertEquals(12.0, fiveHour.totalCostUsd, 0.001)
        assertEquals(6.0, fiveHour.remainingCostUsd, 0.001)

        val summary = report.compactSummary()
        assertTrue(summary.contains("3.0M") || summary.contains("3M"))
        assertTrue(summary.contains("$6.00"))
    }

    @Test
    fun testCompactTokenFormatBoundaries() {
        assertEquals("0", FamilyCapacityReport.formatTokensCompact(0L))
        assertEquals("500", FamilyCapacityReport.formatTokensCompact(500L))
        assertEquals("1.5k", FamilyCapacityReport.formatTokensCompact(1500L))
        assertEquals("50k", FamilyCapacityReport.formatTokensCompact(50_000L))
        assertEquals("400k", FamilyCapacityReport.formatTokensCompact(400_000L))
        assertEquals("1.25M", FamilyCapacityReport.formatTokensCompact(1_250_000L))
        assertEquals("15.4M", FamilyCapacityReport.formatTokensCompact(15_384_615L))

        // 中文单位测试
        assertEquals("32 万", FamilyCapacityReport.formatTokensCompact(320_000L, isChinese = true))
        assertEquals("154 万", FamilyCapacityReport.formatTokensCompact(1_540_000L, isChinese = true))
        assertEquals("200 万", FamilyCapacityReport.formatTokensCompact(2_000_000L, isChinese = true))
        assertEquals("1538.46 万", FamilyCapacityReport.formatTokensCompact(15_384_615L, isChinese = true))
    }
}
