package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull

class ActivityScreenDataTest {

    @Test
    fun firstTokenSamplesExcludeFailedPendingAndMissingButKeepZero() {
        val success = ActivityLog(
            id = "success", method = "POST", path = "/generate",
            modelIdentity = ActivityModelIdentity(variantId = "model"),
            firstTokenMs = 1000L
        )
        val logs = listOf(success,
            success.copy(id = "failed", statusCode = 502, firstTokenMs = 3000L),
            success.copy(id = "pending", isPending = true, firstTokenMs = 2000L),
            success.copy(id = "nonstream", firstTokenMs = null),
            success.copy(id = "invalid", firstTokenMs = -1L))
        assertEquals(listOf(1000L), firstTokenSamples(logs))
        assertEquals(1000L, calculateActivityStatistics(logs).averageFirstTokenMs)
        assertEquals(1000L, calculateModelLatencyStats(logs).single().averageFirstTokenMs)
        val withZero = logs + success.copy(id = "zero", firstTokenMs = 0L)
        assertEquals(listOf(1000L, 0L), firstTokenSamples(withZero))
        assertEquals(500L, calculateActivityStatistics(withZero).averageFirstTokenMs)
        assertEquals(2, calculateModelLatencyStats(withZero).single().sampleCount)
        assertEquals(0L, calculateActivityStatistics(listOf(success.copy(firstTokenMs = 0L))).averageFirstTokenMs)
        assertNull(calculateActivityStatistics(emptyList()).averageFirstTokenMs)
    }

    @Test
    fun firstBytePercentilesKeepZero() {
        val success = ActivityLog(
            id = "success", method = "POST", path = "/generate",
            modelIdentity = ActivityModelIdentity(variantId = "model"),
            firstByteMs = 100L
        )
        val stat = calculateModelLatencyStats(
            listOf(success, success.copy(id = "zero", firstByteMs = 0L))
        ).single()

        assertEquals(0L, stat.p50FirstByteMs)
        assertEquals(100L, stat.p95FirstByteMs)
    }

    @Test
    fun firstBytePercentilesExcludeNegativeMissingFailedAndPending() {
        val success = ActivityLog(
            id = "success", method = "POST", path = "/generate",
            modelIdentity = ActivityModelIdentity(variantId = "model"),
            firstByteMs = 100L
        )
        val excludedLogs = listOf(
            success.copy(id = "negative", firstByteMs = -1L),
            success.copy(id = "missing", firstByteMs = null),
            success.copy(id = "failed", statusCode = 502, firstByteMs = 300L),
            success.copy(id = "pending", isPending = true, firstByteMs = 200L)
        )

        for (excluded in excludedLogs) {
            val stat = calculateModelLatencyStats(listOf(success, excluded)).single()
            assertEquals(100L, stat.p50FirstByteMs, excluded.id)
            assertEquals(100L, stat.p95FirstByteMs, excluded.id)
        }
    }

    @Test
    fun testCalculatePercentiles() {
        val longs = listOf(100L, 200L, 300L, 400L, 500L)
        assertEquals(300L, calculatePercentile(longs, 50.0))
        assertEquals(500L, calculatePercentile(longs, 95.0))
        assertEquals(0L, calculatePercentile(emptyList(), 50.0))

        val doubles = listOf(10.0, 20.0, 30.0, 40.0, 50.0)
        assertEquals(30.0, calculateDoublePercentile(doubles, 50.0))
        assertEquals(50.0, calculateDoublePercentile(doubles, 95.0))
        assertNull(calculateDoublePercentile(emptyList(), 50.0))
    }

    @Test
    fun testCalculateModelLatencyStatsWithSpeedAndStability() {
        val logs = listOf(
            ActivityLog(
                id = "1",
                method = "POST",
                path = "/v1/chat",
                modelIdentity = ActivityModelIdentity(variantId = "claude-3-7-sonnet"),
                statusCode = 200,
                durationMs = 4000L,
                firstByteMs = 600L,
                firstTokenMs = 1000L,
                lastTokenMs = 3500L,
                generationDurationMs = 2500L,
                outputTokens = 200L,
                tokensPerSecond = 500.0,
                timePerOutputTokenMs = 20.0,
                maxChunkGapMs = 300L,
                stallCount = 0,
                stallDurationMs = 0L,
                queueWaitMs = 20L
            ),
            ActivityLog(
                id = "2",
                method = "POST",
                path = "/v1/chat",
                modelIdentity = ActivityModelIdentity(variantId = "claude-3-7-sonnet"),
                statusCode = 200,
                durationMs = 6000L,
                firstByteMs = 900L,
                firstTokenMs = 2000L,
                lastTokenMs = 5000L,
                generationDurationMs = 3000L,
                outputTokens = 180L,
                tokensPerSecond = 300.0,
                timePerOutputTokenMs = 33.3,
                maxChunkGapMs = 2500L,
                stallCount = 1,
                stallDurationMs = 2500L,
                queueWaitMs = 80L
            ),
            ActivityLog(
                id = "failed",
                method = "POST",
                path = "/v1/chat",
                modelIdentity = ActivityModelIdentity(variantId = "claude-3-7-sonnet"),
                statusCode = 500,
                durationMs = 100L,
                firstByteMs = 50L,
                firstTokenMs = 60L,
                tokensPerSecond = 1000.0,
                stallCount = 3,
                queueWaitMs = 1L
            )
        )

        val stats = calculateModelLatencyStats(logs)
        assertEquals(1, stats.size)
        val stat = stats.first()
        assertEquals("claude-3-7-sonnet", stat.modelId)
        assertEquals(2, stat.sampleCount)
        assertEquals(600L, stat.p50FirstByteMs)
        assertEquals(900L, stat.p95FirstByteMs)
        assertEquals(1500L, stat.averageFirstTokenMs)
        assertEquals(1000L, stat.minFirstTokenMs)
        assertEquals(2000L, stat.maxFirstTokenMs)
        assertEquals(1000L, stat.p50FirstTokenMs)
        assertEquals(2000L, stat.p95FirstTokenMs)
        assertEquals(5000L, stat.averageDurationMs)
        assertEquals(4000L, stat.minDurationMs)
        assertEquals(6000L, stat.maxDurationMs)
        assertEquals(2, stat.throughputSampleCount)
        assertEquals(40.0, stat.averageTps)
        assertEquals(30.0, stat.minTps)
        assertEquals(50.0, stat.maxTps)
        assertEquals(1, stat.totalStallCount)
        assertEquals(2500L, stat.p95MaxChunkGapMs)
        assertEquals(50L, stat.averageQueueWaitMs)
        assertEquals(2, stat.completedCount)
        assertEquals(3, stat.totalRequests)
    }

    @Test
    fun testCalculateActivityStatistics() {
        val logs = listOf(
            ActivityLog(
                id = "1",
                method = "POST",
                path = "/v1/chat",
                statusCode = 200,
                durationMs = 3000L,
                firstTokenMs = 1000L,
                tokensPerSecond = 60.0,
                inputTokens = 1000L,
                cacheReadTokens = 800L,
                cacheWriteTokens = 0L,
                outputTokens = 120L
            ),
            ActivityLog(
                id = "2",
                method = "POST",
                path = "/v1/chat",
                statusCode = 500,
                durationMs = 1000L,
                firstTokenMs = 100L,
                tokensPerSecond = 1000.0,
                inputTokens = 500L,
                cacheReadTokens = 0L,
                cacheWriteTokens = 0L,
                outputTokens = 0L
            ),
            ActivityLog(
                id = "3",
                method = "POST",
                path = "/v1/chat",
                statusCode = 200,
                durationMs = 5000L,
                firstTokenMs = 2000L,
                tokensPerSecond = 40.0,
                inputTokens = 1000L,
                cacheReadTokens = 200L,
                cacheWriteTokens = 0L,
                outputTokens = 120L
            )
        )

        val stats = calculateActivityStatistics(logs)
        assertEquals(1, stats.failedCount)
        assertEquals(4000L, stats.averageDuration) // 失败请求不进入完成耗时样本
        assertEquals(1500L, stats.averageFirstTokenMs) // (1000 + 2000) / 2 = 1500
        assertEquals(32.0, stats.averageTps) // 忽略历史速率：(120 / 3 + 120 / 5) / 2 = 32
        assertNotNull(stats.overallCacheHitRate)
        // 总输入: (800+1000) + 500 + (200+1000) = 3500; 命中: 1000; 1000/3500 * 100 = 28.57%
        val hitRate = stats.overallCacheHitRate ?: 0.0
        assertEquals(28.57, kotlin.math.round(hitRate * 100) / 100.0)
    }

    @Test
    fun testCacheHitRateExcludesLogsWithUnknownPromptDimensions() {
        val stats = calculateActivityStatistics(
            listOf(
                ActivityLog(
                    id = "known",
                    method = "POST",
                    path = "/v1/chat",
                    inputTokens = 500L,
                    cacheReadTokens = 500L
                ),
                ActivityLog(
                    id = "unknown-cache",
                    method = "POST",
                    path = "/v1/chat",
                    inputTokens = 9_000L,
                    cacheReadTokens = null
                )
            )
        )

        assertEquals(50.0, stats.overallCacheHitRate)
    }

    @Test
    fun testExplicitZeroCacheReadProducesZeroHitRate() {
        val stats = calculateActivityStatistics(
            listOf(
                ActivityLog(
                    id = "zero-hit",
                    method = "POST",
                    path = "/v1/chat",
                    inputTokens = 1_000L,
                    cacheReadTokens = 0L
                )
            )
        )

        assertEquals(0.0, stats.overallCacheHitRate)
    }

    @Test
    fun testCalculateActivityStatisticsEmpty() {
        val stats = calculateActivityStatistics(emptyList())
        assertEquals(0, stats.failedCount)
        assertEquals(0L, stats.averageDuration)
        assertNull(stats.averageFirstTokenMs)
        assertNull(stats.averageTps)
        assertNull(stats.overallCacheHitRate)
    }
}
