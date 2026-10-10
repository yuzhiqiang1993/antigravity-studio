package com.yuzhiqiang.antigravity.domain.model.proxy

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class NeutralUsageNormalizerTest {

    @Test
    fun keepsReportedTotalGapAsUnattributedTokens() {
        val usage = normalizedNeutralUsage(
            inputTokens = 10,
            outputTokens = 5,
            reportedTotalTokens = 20
        )

        assertEquals(10L, usage?.inputTokens)
        assertEquals(5L, usage?.outputTokens)
        assertEquals(5L, usage?.unattributedTokens)
        assertEquals(20L, usage?.totalTokens)
        assertConserved(usage)
    }

    @Test
    fun turnsTotalOnlyUsageIntoUnattributedTokens() {
        val usage = normalizedNeutralUsage(reportedTotalTokens = 42)

        assertEquals(42L, usage?.unattributedTokens)
        assertEquals(42L, usage?.totalTokens)
        assertConserved(usage)
    }

    @Test
    fun ignoresNegativeComponentsAndNeverLetsReportedTotalReduceKnownUsage() {
        val usage = normalizedNeutralUsage(
            inputTokens = -10,
            outputTokens = 8,
            cacheReadTokens = 4,
            reportedTotalTokens = 5
        )

        assertNull(usage?.inputTokens)
        assertEquals(8L, usage?.outputTokens)
        assertEquals(4L, usage?.cacheReadTokens)
        assertNull(usage?.unattributedTokens)
        assertEquals(12L, usage?.totalTokens)
        assertConserved(usage)
    }

    @Test
    fun mergeNonZeroHandlesNulls() {
        val u = NeutralUsage(inputTokens = 10L, outputTokens = 5L, totalTokens = 15L)
        assertNull(null.mergeNonZero(null))
        assertEquals(u, null.mergeNonZero(u))
        assertEquals(u, u.mergeNonZero(null))
    }

    @Test
    fun mergeNonZeroNeverErasesPositiveValuesWithZeroOrNull() {
        val base = NeutralUsage(
            inputTokens = 100L,
            outputTokens = 0L,
            cacheReadTokens = 50L,
            cacheWriteTokens = 20L,
            reasoningTokens = 30L,
            totalTokens = 200L
        )
        val update = NeutralUsage(
            inputTokens = 0L,
            outputTokens = 45L,
            cacheReadTokens = 0L,
            cacheWriteTokens = null,
            reasoningTokens = 0L
        )
        val merged = base.mergeNonZero(update)

        assertEquals(100L, merged?.inputTokens, "已有的 inputTokens 不应被后到的 0 抹除")
        assertEquals(45L, merged?.outputTokens, "后到的非零 outputTokens 应覆盖已有值")
        assertEquals(50L, merged?.cacheReadTokens, "已有的 cacheReadTokens 不应被 0 抹除")
        assertEquals(20L, merged?.cacheWriteTokens, "已有的 cacheWriteTokens 不应被 null 抹除")
        assertEquals(30L, merged?.reasoningTokens, "已有的 reasoningTokens 不应被 0 抹除")
        assertEquals(245L, merged?.totalTokens)
        assertConserved(merged)
    }

    @Test
    fun mergeNonZeroOverwritesExistingWithNewPositiveValues() {
        val base = NeutralUsage(
            inputTokens = 50L,
            outputTokens = 10L,
            totalTokens = 60L
        )
        val update = NeutralUsage(
            inputTokens = 60L,
            outputTokens = 25L
        )
        val merged = base.mergeNonZero(update)

        assertEquals(60L, merged?.inputTokens, "后到的非零 inputTokens 应覆盖已有值")
        assertEquals(25L, merged?.outputTokens, "后到的非零 outputTokens 应覆盖已有值")
        assertEquals(85L, merged?.totalTokens)
        assertConserved(merged)
    }

    @Test
    fun mergeNonZeroPreservesReportedTotalGapAndUnattributedTokens() {
        val base = normalizedNeutralUsage(
            inputTokens = 10L,
            outputTokens = 5L,
            reportedTotalTokens = 30L
        )
        assertEquals(15L, base?.unattributedTokens)
        assertEquals(30L, base?.totalTokens)

        val update = NeutralUsage(outputTokens = 12L)
        val merged = base.mergeNonZero(update)

        assertEquals(10L, merged?.inputTokens)
        assertEquals(12L, merged?.outputTokens)
        assertEquals(15L, merged?.unattributedTokens)
        assertEquals(37L, merged?.totalTokens)
        assertConserved(merged)
    }

    private fun assertConserved(usage: NeutralUsage?) {
        val components = (usage?.inputTokens ?: 0L) +
                (usage?.outputTokens ?: 0L) +
                (usage?.cacheReadTokens ?: 0L) +
                (usage?.cacheWriteTokens ?: 0L) +
                (usage?.reasoningTokens ?: 0L) +
                (usage?.unattributedTokens ?: 0L)
        assertEquals(components, usage?.totalTokens)
    }
}

