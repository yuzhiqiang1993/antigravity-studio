package com.yuzhiqiang.antigravity.domain.model

import com.yuzhiqiang.antigravity.ui.dialogs.activity.toJsonString
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ActivitySpeedMeasurementTest {
    private val historical = ActivityLog(
        id = "historical", method = "POST", path = "/generate",
        durationMs = 10_000L, outputTokens = 200L, reasoningTokens = 800L,
        firstTokenMs = 9_000L, lastTokenMs = 9_001L,
        generationDurationMs = 1L, tokensPerSecond = 200_000.0
    )

    @Test
    fun serializationContractPreservesDatabaseTokensPerSecond() {
        val serialized = Json.parseToJsonElement(Json.encodeToString(historical)).jsonObject
        assertFalse("endToEndTokensPerSecond" in serialized)
        assertFalse("generationSpeedStatus" in serialized)
        assertFalse("outputSpeedStatus" in serialized)
        assertEquals("200000.0", serialized.getValue("tokens_per_second").jsonPrimitive.content)
    }

    @Test
    fun generationSpeedExcludesFirstBatchAndRequestOverhead() {
        val streamMetrics = calculateSpeedMetrics(
            outputTokens = 400L,
            firstChunkTokens = 10L,
            firstTokenMs = 2_000L,
            lastTokenMs = 7_500L,
            durationMs = 8_000L
        )
        assertNotNull(streamMetrics.tokensPerSecond)
        assertEquals(390_000.0 / 5_500.0, streamMetrics.tokensPerSecond)
        assertEquals(5_500L, streamMetrics.generationDurationMs) // 7500 - 2000
        assertEquals(5_500.0 / 390.0, streamMetrics.timePerOutputTokenMs)
        assertEquals(SPEED_METRICS_VERSION_GENERATION, streamMetrics.speedMetricsVersion)
        assertNull(streamMetrics.unmeasurableReason)

        // 单个交付批次没有可观测生成跨度，不使用请求总耗时兜底。
        val toolCallBurstMetrics = calculateSpeedMetrics(
            outputTokens = 500L,
            firstChunkTokens = 2L,
            firstTokenMs = 3_990L,
            lastTokenMs = 3_998L,
            durationMs = 4_000L,
            meaningfulChunkCount = 1
        )
        assertNull(toolCallBurstMetrics.tokensPerSecond)
        assertNull(toolCallBurstMetrics.timePerOutputTokenMs)
        assertEquals(SpeedUnmeasurableReason.SINGLE_CHUNK, toolCallBurstMetrics.unmeasurableReason)

        // 非流式请求不能推断生成速率。
        val nonStreamingMetrics = calculateSpeedMetrics(
            outputTokens = 100L,
            durationMs = 2_000L,
            isStreaming = false
        )
        assertNull(nonStreamingMetrics.tokensPerSecond)
        assertNull(nonStreamingMetrics.generationDurationMs)
        assertEquals(SpeedUnmeasurableReason.NON_STREAMING, nonStreamingMetrics.unmeasurableReason)

        // 即使总耗时存在，也不能补齐缺失的交付时刻与首批计数。
        val zeroDurationMetrics = calculateSpeedMetrics(
            outputTokens = 100L,
            durationMs = 0L
        )
        assertNull(zeroDurationMetrics.tokensPerSecond)
        assertEquals(SpeedUnmeasurableReason.ZERO_DURATION, zeroDurationMetrics.unmeasurableReason)

        // 5. 无有效输出 Token 时为 null
        val zeroTokensMetrics = calculateSpeedMetrics(
            outputTokens = 0L,
            durationMs = 3_000L
        )
        assertNull(zeroTokensMetrics.tokensPerSecond)
        assertEquals(SpeedUnmeasurableReason.INSUFFICIENT_TOKENS, zeroTokensMetrics.unmeasurableReason)
    }

    @Test
    fun missingObservationAndZeroSpanNeverUseEndToEndFallback() {
        val invalid = listOf(
            calculateSpeedMetrics(100L, 10_000L, 2_000L, 5_000L),
            calculateSpeedMetrics(100L, 10_000L, null, 5_000L, firstChunkTokens = 10L),
            calculateSpeedMetrics(100L, 10_000L, 2_000L, null, firstChunkTokens = 10L),
            calculateSpeedMetrics(100L, 10_000L, 2_000L, 2_000L, firstChunkTokens = 10L),
            calculateSpeedMetrics(100L, 10_000L, 5_000L, 2_000L, firstChunkTokens = 10L),
            calculateSpeedMetrics(100L, 1_000L, 200L, 1_001L, firstChunkTokens = 10L),
            calculateSpeedMetrics(100L, 10_000L, -1L, 5_000L, firstChunkTokens = 10L),
            calculateSpeedMetrics(100L, 10_000L, 2_000L, 5_000L, firstChunkTokens = -1L),
            calculateSpeedMetrics(100L, 10_000L, 2_000L, 5_000L, firstChunkTokens = 100L)
        )
        invalid.forEach {
            assertNull(it.tokensPerSecond)
            assertNull(it.timePerOutputTokenMs)
            assertNotNull(it.unmeasurableReason)
        }
        val fast = calculateSpeedMetrics(100L, 8_000L, 2_000L, 5_000L, firstChunkTokens = 10L, meaningfulChunkCount = 5)
        val slow = calculateSpeedMetrics(100L, 80_000L, 2_000L, 5_000L, firstChunkTokens = 10L, meaningfulChunkCount = 5)
        assertEquals(30.0, fast.tokensPerSecond)
        assertEquals(fast.tokensPerSecond, slow.tokensPerSecond)
        assertEquals(fast.timePerOutputTokenMs, slow.timePerOutputTokenMs)
    }

    @Test
    fun bufferedBurstAndSpikesAreIntercepted() {
        // 1. 复现线上 36ms 连续网络读包导致的 2060.6 t/s 伪速率：由于跨度 < 150ms 必须被拦截
        val spike36ms = calculateSpeedMetrics(
            outputTokens = 85L,
            firstChunkTokens = 11L,
            firstTokenMs = 6_500L,
            lastTokenMs = 6_536L, // 仅 36ms 差距
            durationMs = 6_600L,
            meaningfulChunkCount = 2
        )
        assertNull(spike36ms.tokensPerSecond)
        assertEquals(SpeedUnmeasurableReason.BUFFERED_BURST, spike36ms.unmeasurableReason)

        // 2. 复现线上 24ms 连续网络读包导致的 3083.3 t/s 伪速率：同样被拦截
        val spike24ms = calculateSpeedMetrics(
            outputTokens = 85L,
            firstChunkTokens = 11L,
            firstTokenMs = 9_400L,
            lastTokenMs = 9_424L, // 仅 24ms 差距
            durationMs = 9_500L,
            meaningfulChunkCount = 2
        )
        assertNull(spike24ms.tokensPerSecond)
        assertEquals(SpeedUnmeasurableReason.BUFFERED_BURST, spike24ms.unmeasurableReason)

        // 3. 少于 3 个 chunk 且倾泻大量 Token（如 2 个 chunk 吐了 95 Token），属于集中尾包冲刷，被拦截为 BUFFERED_BURST
        val burst2Chunks = calculateSpeedMetrics(
            outputTokens = 100L,
            firstChunkTokens = 5L,
            firstTokenMs = 1_000L,
            lastTokenMs = 1_300L, // 300ms 跨度
            durationMs = 2_000L,
            meaningfulChunkCount = 2
        )
        assertNull(burst2Chunks.tokensPerSecond)
        assertEquals(SpeedUnmeasurableReason.BUFFERED_BURST, burst2Chunks.unmeasurableReason)

        // 4. 算出的速率突破物理极限（> 1200.0 t/s），即使时间跨度达到 200ms 也必须熔断
        val impossibleSpeed = calculateSpeedMetrics(
            outputTokens = 400L,
            firstChunkTokens = 10L,
            firstTokenMs = 1_000L,
            lastTokenMs = 1_200L, // 200ms 内生成 390 tokens = 1950 t/s > 1200 t/s
            durationMs = 2_000L,
            meaningfulChunkCount = 5
        )
        assertNull(impossibleSpeed.tokensPerSecond)
        assertEquals(SpeedUnmeasurableReason.BUFFERED_BURST, impossibleSpeed.unmeasurableReason)

        // 5. 真实长文本流式输出（如线上第一条 2189 tokens / 10.7s），正常保留纯生成速率
        val normalLongStream = calculateSpeedMetrics(
            outputTokens = 2_189L,
            firstChunkTokens = 15L,
            firstTokenMs = 5_700L,
            lastTokenMs = 16_400L, // 10,700ms 跨度
            durationMs = 16_400L,
            meaningfulChunkCount = 80
        )
        assertNotNull(normalLongStream.tokensPerSecond)
        assertEquals(2174L * 1000.0 / 10700.0, normalLongStream.tokensPerSecond)
        assertNull(normalLongStream.unmeasurableReason)
    }

    @Test
    fun aggregateOnlyComparableGenerationSamples() {
        val valid = historical.copy(statusCode = 200, speedMetricsVersion = SPEED_METRICS_VERSION_GENERATION,
            tokensPerSecond = 30.0)
        assertEquals(listOf(30.0), throughputSamples(listOf(historical, valid,
            valid.copy(speedMetricsVersion = SPEED_METRICS_VERSION_NATIVE),
            valid.copy(speedMetricsVersion = SPEED_METRICS_VERSION_VLLM),
            valid.copy(speedUnmeasurableReason = SpeedUnmeasurableReason.OBSERVATION_LOST),
            valid.copy(statusCode = 499), valid.copy(isPending = true))))
        assertTrue(throughputSamples(listOf(historical)).isEmpty())
        assertNull(historical.generationTokensPerSecond)
        assertEquals(30.0, valid.generationTokensPerSecond)
    }

    @Test
    fun jsonExportRespectsStrictTpsPresence() {
        val streamLog = ActivityLog(
            id = "stream-1", method = "POST", path = "/generate",
            durationMs = 10_000L, outputTokens = 400L,
            firstTokenMs = 2_000L, lastTokenMs = 8_000L,
            generationDurationMs = 6_000L,
            tokensPerSecond = 40.0,
            timePerOutputTokenMs = 25.0,
            performanceOutputTokens = 400L,
            firstChunkPerformanceTokens = 160L,
            speedMetricsVersion = SPEED_METRICS_VERSION_GENERATION
        )
        val streamJson = Json.parseToJsonElement(streamLog.toJsonString()).jsonObject
        assertEquals("40.0", streamJson.getValue("tokensPerSecond").jsonPrimitive.content)
        assertEquals("6000", streamJson.getValue("generationDurationMs").jsonPrimitive.content)
        assertEquals("25.0", streamJson.getValue("timePerOutputTokenMs").jsonPrimitive.content)

        val burstLog = ActivityLog(
            id = "burst-1", method = "POST", path = "/generate",
            durationMs = 0L, outputTokens = 145L,
            firstTokenMs = 9_299L, lastTokenMs = 9_299L,
            generationDurationMs = null,
            tokensPerSecond = null,
            timePerOutputTokenMs = null,
            speedMetricsVersion = SPEED_METRICS_VERSION_GENERATION,
            speedUnmeasurableReason = SpeedUnmeasurableReason.ZERO_TIME_SPAN
        )
        val burstJson = Json.parseToJsonElement(burstLog.toJsonString()).jsonObject
        assertFalse("tokensPerSecond" in burstJson)
        assertFalse("generationDurationMs" in burstJson)
        assertEquals(SpeedUnmeasurableReason.ZERO_TIME_SPAN, burstJson.getValue("speedUnmeasurableReason").jsonPrimitive.content)
    }

    @Test
    fun throughputTokensPerSecondCalculationAndIsolation() {
        val logWithThroughput = ActivityLog(
            id = "t1", method = "POST", path = "/generate",
            durationMs = 2_000L, outputTokens = 100L,
            statusCode = 200
        )
        assertEquals(50.0, logWithThroughput.throughputTokensPerSecond)

        // 边界条件：durationMs <= 0 或 outputTokens 为空/<= 0 时返回 null
        assertNull(logWithThroughput.copy(durationMs = 0L).throughputTokensPerSecond)
        assertNull(logWithThroughput.copy(durationMs = -10L).throughputTokensPerSecond)
        assertNull(logWithThroughput.copy(outputTokens = null).throughputTokensPerSecond)
        assertNull(logWithThroughput.copy(outputTokens = 0L).throughputTokensPerSecond)
        assertNull(logWithThroughput.copy(outputTokens = -5L).throughputTokensPerSecond)

        // 大盘纯洁性：端到端吞吐不混入 generationTokensPerSecond 和 averageGenerationTokensPerSecond
        assertNull(logWithThroughput.generationTokensPerSecond)
        val logs = listOf(logWithThroughput)
        assertTrue(throughputSamples(logs).isEmpty())
        assertNull(averageGenerationTokensPerSecond(logs))
    }

    @Test
    fun unmeasurableReasonsAreMappedToDescriptiveStrings() {
        val zh = com.yuzhiqiang.antigravity.i18n.sections.ActivityStringsZh
        val en = com.yuzhiqiang.antigravity.i18n.sections.ActivityStringsEn

        assertEquals("单包交付", zh.activitySpeedUnmeasurableReason(SpeedUnmeasurableReason.SINGLE_CHUNK))
        assertEquals("突发缓冲", zh.activitySpeedUnmeasurableReason(SpeedUnmeasurableReason.BUFFERED_BURST))
        assertEquals("Single Chunk", en.activitySpeedUnmeasurableReason(SpeedUnmeasurableReason.SINGLE_CHUNK))
        assertEquals("Buffered Burst", en.activitySpeedUnmeasurableReason(SpeedUnmeasurableReason.BUFFERED_BURST))
    }
}
