package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity
import com.yuzhiqiang.antigravity.i18n.sections.ActivityStringsZh
import com.yuzhiqiang.antigravity.i18n.sections.ActivityStringsEn
import androidx.compose.ui.unit.dp
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ActivityScreenDataTest {

    @Test
    fun e2eSummaryKeepsGenerationSamplesSeparateAndExcludesUnfinishedOrFailedRequests() {
        val single = ActivityLog(id = "single", method = "POST", path = "/generate",
            durationMs = 2_000L, outputTokens = 100L)
        val logs = listOf(single, single.copy(id = "failed", statusCode = 500),
            single.copy(id = "pending", isPending = true),
            single.copy(id = "zero", durationMs = 0L))
        val stats = calculateActivityStatistics(logs)
        assertNull(stats.averageTps)
        assertEquals(50.0, stats.averageE2eTps)
        val measured = single.copy(id = "measured", tokensPerSecond = 80.0,
            speedMetricsVersion = com.yuzhiqiang.antigravity.domain.model.SPEED_METRICS_VERSION_GENERATION)
        val mixed = calculateActivityStatistics(logs + measured)
        assertEquals(80.0, mixed.averageTps)
        assertEquals(50.0, mixed.averageE2eTps)
        assertNull(calculateActivityStatistics(emptyList()).averageE2eTps)
    }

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
    fun generationSpeedUsesAverageForSummaryAndKeepsP50Separate() {
        val identity = ActivityModelIdentity(variantId = "skewed-model")
        fun log(id: String, tps: Double) = ActivityLog(
            id = id,
            method = "POST",
            path = "/v1/chat",
            modelIdentity = identity,
            statusCode = 200,
            durationMs = 1_000L,
            tokensPerSecond = tps,
            speedMetricsVersion = com.yuzhiqiang.antigravity.domain.model.SPEED_METRICS_VERSION_GENERATION
        )
        val logs = listOf(log("10", 10.0), log("20", 20.0), log("100", 100.0))

        assertEquals(130.0 / 3.0, calculateActivityStatistics(logs).averageTps)
        val model = calculateModelLatencyStats(logs).single()
        assertEquals(130.0 / 3.0, model.averageTps)
        assertEquals(20.0, model.p50Tps)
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
                firstTokenMs = 1000L,
                lastTokenMs = 3500L,
                generationDurationMs = 2500L,
                outputTokens = 200L,
                tokensPerSecond = 500.0,
                speedMetricsVersion = com.yuzhiqiang.antigravity.domain.model.SPEED_METRICS_VERSION_GENERATION,
                timePerOutputTokenMs = 20.0,
                maxChunkGapMs = 300L,
                stallCount = 0,
                stallDurationMs = 0L
            ),
            ActivityLog(
                id = "2",
                method = "POST",
                path = "/v1/chat",
                modelIdentity = ActivityModelIdentity(variantId = "claude-3-7-sonnet"),
                statusCode = 200,
                durationMs = 6000L,
                firstTokenMs = 2000L,
                lastTokenMs = 5000L,
                generationDurationMs = 3000L,
                outputTokens = 180L,
                tokensPerSecond = 300.0,
                speedMetricsVersion = com.yuzhiqiang.antigravity.domain.model.SPEED_METRICS_VERSION_GENERATION,
                timePerOutputTokenMs = 33.3,
                maxChunkGapMs = 2500L,
                stallCount = 1,
                stallDurationMs = 2500L
            ),
            ActivityLog(
                id = "failed",
                method = "POST",
                path = "/v1/chat",
                modelIdentity = ActivityModelIdentity(variantId = "claude-3-7-sonnet"),
                statusCode = 500,
                durationMs = 100L,
                firstTokenMs = 60L,
                tokensPerSecond = 1000.0,
                stallCount = 3
            )
        )

        val stats = calculateModelLatencyStats(logs)
        assertEquals(1, stats.size)
        val stat = stats.first()
        assertEquals("claude-3-7-sonnet", stat.modelId)
        assertEquals(2, stat.sampleCount)
        assertEquals(1500L, stat.averageFirstTokenMs)
        assertEquals(1000L, stat.minFirstTokenMs)
        assertEquals(2000L, stat.maxFirstTokenMs)
        assertEquals(1000L, stat.p50FirstTokenMs)
        assertEquals(2000L, stat.p95FirstTokenMs)
        assertEquals(5000L, stat.averageDurationMs)
        assertEquals(4000L, stat.minDurationMs)
        assertEquals(6000L, stat.maxDurationMs)
        assertEquals(2, stat.throughputSampleCount)
        assertEquals(400.0, stat.averageTps)
        assertEquals(300.0, stat.minTps)
        assertEquals(500.0, stat.maxTps)
        assertEquals(1, stat.totalStallCount)
        assertEquals(2500L, stat.p95MaxChunkGapMs)
        assertEquals(2, stat.completedCount)
        assertEquals(3, stat.totalRequests)
    }

    @Test
    fun calculateModelLatencyStatsGroupsByModelIdEvenWithDifferentGroupingKeys() {
        val initialLog = ActivityLog(
            id = "1",
            method = "POST",
            path = "/v1/chat",
            modelIdentity = ActivityModelIdentity(
                requestedModelId = "gemini-3.8-flash-high",
                catalogModelId = "gemini-3.8-flash-high"
            ),
            statusCode = 200,
            durationMs = 4000L,
            firstTokenMs = 1000L
        )
        val completedStreamLog = ActivityLog(
            id = "2",
            method = "POST",
            path = "/v1/chat",
            modelIdentity = ActivityModelIdentity(
                requestedModelId = "gemini-3.8-flash-high",
                catalogModelId = "gemini-3.8-flash-high",
                responseModelId = "gemini-3.8-flash-n"
            ),
            statusCode = 200,
            durationMs = 6000L,
            firstTokenMs = 2000L
        )
        val differentModelLog = ActivityLog(
            id = "3",
            method = "POST",
            path = "/v1/chat",
            modelIdentity = ActivityModelIdentity(
                requestedModelId = "gemini-3.8-flash-tiered",
                catalogModelId = "gemini-3.8-flash-tiered"
            ),
            statusCode = 200,
            durationMs = 3000L,
            firstTokenMs = 500L
        )

        val stats = calculateModelLatencyStats(listOf(initialLog, completedStreamLog, differentModelLog))
        assertEquals(2, stats.size)
        val flashHighStat = stats.first { it.modelId == "gemini-3.8-flash-high" }
        assertEquals(2, flashHighStat.sampleCount)
        assertEquals(2, flashHighStat.completedCount)
        assertEquals(2, flashHighStat.totalRequests)
        assertEquals(1500L, flashHighStat.averageFirstTokenMs)
        assertEquals(5000L, flashHighStat.averageDurationMs)

        val tieredStat = stats.first { it.modelId == "gemini-3.8-flash-tiered" }
        assertEquals(1, tieredStat.sampleCount)
        assertEquals(1, tieredStat.completedCount)
        assertEquals(1, tieredStat.totalRequests)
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
                speedMetricsVersion = com.yuzhiqiang.antigravity.domain.model.SPEED_METRICS_VERSION_GENERATION,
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
                speedMetricsVersion = com.yuzhiqiang.antigravity.domain.model.SPEED_METRICS_VERSION_GENERATION,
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
        assertEquals(50.0, stats.averageTps) // (60.0 + 40.0) / 2 = 50.0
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

    @Test
    fun testActivityClearConfirmStrings() {
        assertEquals("清空调用日志", ActivityStringsZh.activityClearConfirmTitle)
        assertEquals("确定要清空全部调用日志吗？此操作不可恢复。", ActivityStringsZh.activityClearConfirmMessage)
        assertEquals("Clear Activity Logs", ActivityStringsEn.activityClearConfirmTitle)
        assertEquals("Are you sure you want to clear all activity logs? This action cannot be undone.", ActivityStringsEn.activityClearConfirmMessage)
    }

    @Test
    fun testActivityInspectorBreakpointThreshold() {
        assertEquals(1160.dp, ACTIVITY_INSPECTOR_BREAKPOINT)
        assertFalse(isActivityInspectorShown(androidx.compose.ui.unit.Dp.Unspecified))
        assertFalse(isActivityInspectorShown((-10).dp))
        assertFalse(isActivityInspectorShown(0.dp))
        assertFalse(isActivityInspectorShown(800.dp))
        assertFalse(isActivityInspectorShown(1159.dp))
        assertFalse(isActivityInspectorShown(1159.9.dp))
        assertTrue(isActivityInspectorShown(1160.dp))
        assertTrue(isActivityInspectorShown(1200.dp))
        assertTrue(isActivityInspectorShown(1360.dp))
        assertTrue(isActivityInspectorShown(1920.dp))
        assertTrue(isActivityInspectorShown(androidx.compose.ui.unit.Dp.Infinity))
    }

    @Test
    fun testActivityInspectorResponsiveWidth() {
        assertEquals(460.dp, ACTIVITY_INSPECTOR_MIN_WIDTH)
        assertEquals(540.dp, ACTIVITY_INSPECTOR_MAX_WIDTH)
        assertEquals(0.44f, ACTIVITY_INSPECTOR_WIDTH_RATIO)

        // Invalid / unspecified widths safely fallback to default max width
        assertEquals(540.dp, calculateActivityInspectorWidth(androidx.compose.ui.unit.Dp.Unspecified))
        assertEquals(540.dp, calculateActivityInspectorWidth((-10).dp))
        assertEquals(540.dp, calculateActivityInspectorWidth(0.dp))

        // Below minimum clamp boundary
        assertEquals(460.dp, calculateActivityInspectorWidth(1000.dp))
        assertEquals(460.dp, calculateActivityInspectorWidth(1045.dp)) // 1045 * 0.44 = 459.8dp -> 460dp

        // At 1160dp breakpoint: 1160 * 0.44 = 510.4dp, inside [460.dp, 540.dp]
        val widthAt1160 = calculateActivityInspectorWidth(1160.dp)
        assertEquals(510.4.dp, widthAt1160)
        assertTrue(widthAt1160 in 460.dp..540.dp)

        // At 1200dp: 1200 * 0.44 = 528.0dp
        val widthAt1200 = calculateActivityInspectorWidth(1200.dp)
        assertEquals(528.0.dp, widthAt1200)

        // At 1227dp: 1227 * 0.44 = 539.88dp
        val widthAt1227 = calculateActivityInspectorWidth(1227.dp)
        assertEquals(539.88.dp, widthAt1227)

        // At 1228dp: 1228 * 0.44 = 540.32dp -> clamped to 540dp
        assertEquals(540.dp, calculateActivityInspectorWidth(1228.dp))

        // At 1250dp: 1250 * 0.44 = 550dp -> clamped to 540dp
        assertEquals(540.dp, calculateActivityInspectorWidth(1250.dp))

        // At 1360dp: clamped to 540dp
        assertEquals(540.dp, calculateActivityInspectorWidth(1360.dp))

        // At 1920dp: clamped to 540dp
        assertEquals(540.dp, calculateActivityInspectorWidth(1920.dp))

        // At infinity: clamped to 540dp
        assertEquals(540.dp, calculateActivityInspectorWidth(androidx.compose.ui.unit.Dp.Infinity))

        // Verify comfortable breathing room for both sides at 1160dp
        val maxWidth = 1160.dp
        val inspectorWidth = calculateActivityInspectorWidth(maxWidth)
        val spacing = 16.dp
        val remainingForList = maxWidth - inspectorWidth - spacing
        assertEquals(633.6.dp, remainingForList)
        assertTrue(remainingForList > 600.dp, "Left log table must have comfortable breathing room (>600dp)")
    }
}

