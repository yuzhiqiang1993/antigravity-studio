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
    fun testVllmOutputThroughputCompliance() {
        // 1. 标准流式请求：outputTokens=400, durationMs=8000ms (8.0s)
        // 按照 vLLM 官方标准：tps = 400 / 8.0 = 50.0 t/s
        val streamMetrics = calculateSpeedMetrics(
            outputTokens = 400L,
            firstChunkTokens = 10L,
            firstTokenMs = 2_000L,
            lastTokenMs = 7_500L,
            durationMs = 8_000L
        )
        assertNotNull(streamMetrics.tokensPerSecond)
        assertEquals(50.0, streamMetrics.tokensPerSecond)
        assertEquals(5_500L, streamMetrics.generationDurationMs) // 7500 - 2000
        assertEquals(20.0, streamMetrics.timePerOutputTokenMs) // 8000ms / 400 tokens = 20ms/tok
        assertEquals(SPEED_METRICS_VERSION_VLLM, streamMetrics.speedMetricsVersion)
        assertNull(streamMetrics.unmeasurableReason)

        // 2. 工具调用场景：网络传输跨度仅 8ms (3990ms -> 3998ms)，总耗时 4000ms (4.0s)，输出 500 Token
        // 旧 AA 公式会算出 66875 TPS；而 vLLM 标准吞吐率稳健得出 125.0 TPS，绝不暴涨！
        val toolCallBurstMetrics = calculateSpeedMetrics(
            outputTokens = 500L,
            firstChunkTokens = 2L,
            firstTokenMs = 3_990L,
            lastTokenMs = 3_998L,
            durationMs = 4_000L
        )
        assertNotNull(toolCallBurstMetrics.tokensPerSecond)
        assertEquals(125.0, toolCallBurstMetrics.tokensPerSecond) // 500 / 4.0 = 125.0 t/s
        assertEquals(8L, toolCallBurstMetrics.generationDurationMs)
        assertEquals(8.0, toolCallBurstMetrics.timePerOutputTokenMs) // 4000ms / 500 tokens = 8ms/tok
        assertNull(toolCallBurstMetrics.unmeasurableReason)

        // 3. 非流式请求：同样具备端到端吞吐率，但解码跨度为 null
        val nonStreamingMetrics = calculateSpeedMetrics(
            outputTokens = 100L,
            durationMs = 2_000L,
            isStreaming = false
        )
        assertNotNull(nonStreamingMetrics.tokensPerSecond)
        assertEquals(50.0, nonStreamingMetrics.tokensPerSecond) // 100 / 2.0 = 50.0 t/s
        assertNull(nonStreamingMetrics.generationDurationMs)
        assertNull(nonStreamingMetrics.unmeasurableReason)

        // 4. 零耗时保护：durationMs <= 0 时明确返回 null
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
    fun jsonExportRespectsStrictTpsPresence() {
        val streamLog = ActivityLog(
            id = "stream-1", method = "POST", path = "/generate",
            durationMs = 10_000L, outputTokens = 400L,
            firstTokenMs = 2_000L, lastTokenMs = 8_000L,
            generationDurationMs = 6_000L,
            tokensPerSecond = 40.0,
            timePerOutputTokenMs = 25.0,
            speedMetricsVersion = SPEED_METRICS_VERSION_VLLM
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
            speedMetricsVersion = SPEED_METRICS_VERSION_VLLM,
            speedUnmeasurableReason = SpeedUnmeasurableReason.ZERO_DURATION
        )
        val burstJson = Json.parseToJsonElement(burstLog.toJsonString()).jsonObject
        assertFalse("tokensPerSecond" in burstJson)
        assertFalse("generationDurationMs" in burstJson)
        assertEquals(SpeedUnmeasurableReason.ZERO_DURATION, burstJson.getValue("speedUnmeasurableReason").jsonPrimitive.content)
    }
}
