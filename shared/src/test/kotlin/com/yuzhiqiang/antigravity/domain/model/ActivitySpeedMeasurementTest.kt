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
    fun testArtificialAnalysisTpsStandardCompliance() {
        // 1. 标准多包流式：outputTokens=394, firstTokenMs=5873, lastTokenMs=17718 (耗时 11845ms)
        // 扣除首包 1 token 增量 393 tokens，速度 = 393 / 11.845 ≈ 33.178 t/s
        val streamMetrics = calculateSpeedMetrics(
            outputTokens = 394L,
            firstChunkTokens = null,
            firstTokenMs = 5_873L,
            lastTokenMs = 17_718L,
            durationMs = 17_853L
        )
        assertNotNull(streamMetrics.tokensPerSecond)
        assertEquals(11_845L, streamMetrics.generationDurationMs)
        assertTrue(streamMetrics.tokensPerSecond!! in 33.1..33.2)
        assertNotNull(streamMetrics.timePerOutputTokenMs)

        // 2. 单包突发响应（首尾同一时间）：以整请求实际耗时 durationMs 计算真实有效 TPS (145 / 9.664 ≈ 15.0 t/s)
        // 既杜绝了除以网络断连数十毫秒算出的 397/727 t/s 伪速率，又保障单条数据拥有真实 TPS
        val burstMetrics = calculateSpeedMetrics(
            outputTokens = 145L,
            firstChunkTokens = null,
            firstTokenMs = 9_299L,
            lastTokenMs = 9_299L,
            durationMs = 9_664L
        )
        assertNotNull(burstMetrics.tokensPerSecond)
        assertEquals(9_664L, burstMetrics.generationDurationMs)
        assertTrue(burstMetrics.tokensPerSecond!! in 14.5..15.5) // 145 / 9.664 ≈ 15.0 t/s
        assertNotNull(burstMetrics.timePerOutputTokenMs)

        // 3. 微短突发 (< 100ms) 同样平滑回退为整请求时长兜底，保障数据不丢失
        val shortBurstMetrics = calculateSpeedMetrics(
            outputTokens = 200L,
            firstChunkTokens = 1L,
            firstTokenMs = 1_000L,
            lastTokenMs = 1_050L,
            durationMs = 2_000L
        )
        assertNotNull(shortBurstMetrics.tokensPerSecond)
        assertEquals(100.0, shortBurstMetrics.tokensPerSecond) // 200 / 2.0 = 100.0 t/s

        // 4. 精确扣除首包多 Token
        val customChunkMetrics = calculateSpeedMetrics(
            outputTokens = 105L,
            firstChunkTokens = 5L,
            firstTokenMs = 1_000L,
            lastTokenMs = 3_000L,
            durationMs = 3_500L
        )
        assertNotNull(customChunkMetrics.tokensPerSecond)
        assertEquals(50.0, customChunkMetrics.tokensPerSecond) // (105 - 5) / 2.0 = 50.0 t/s
        assertEquals(2_000L, customChunkMetrics.generationDurationMs)
        assertEquals(20.0, customChunkMetrics.timePerOutputTokenMs) // 2000ms / 100 tokens = 20ms/tok

        // 5. 无有效输出 Token 时为 null
        val zeroDeltaMetrics = calculateSpeedMetrics(
            outputTokens = 0L,
            firstChunkTokens = 5L,
            firstTokenMs = 1_000L,
            lastTokenMs = 3_000L,
            durationMs = 3_000L
        )
        assertNull(zeroDeltaMetrics.tokensPerSecond)
    }

    @Test
    fun jsonExportRespectsStrictTpsPresence() {
        val streamLog = ActivityLog(
            id = "stream-1", method = "POST", path = "/generate",
            durationMs = 17_853L, outputTokens = 394L,
            firstTokenMs = 5_873L, lastTokenMs = 17_718L,
            generationDurationMs = 11_845L,
            tokensPerSecond = 33.178,
            timePerOutputTokenMs = 30.14
        )
        val streamJson = Json.parseToJsonElement(streamLog.toJsonString()).jsonObject
        assertEquals("33.178", streamJson.getValue("tokensPerSecond").jsonPrimitive.content)
        assertEquals("11845", streamJson.getValue("generationDurationMs").jsonPrimitive.content)
        assertEquals("30.14", streamJson.getValue("timePerOutputTokenMs").jsonPrimitive.content)

        val burstLog = ActivityLog(
            id = "burst-1", method = "POST", path = "/generate",
            durationMs = 9_664L, outputTokens = 145L,
            firstTokenMs = 9_299L, lastTokenMs = 9_299L,
            generationDurationMs = null,
            tokensPerSecond = null,
            timePerOutputTokenMs = null
        )
        val burstJson = Json.parseToJsonElement(burstLog.toJsonString()).jsonObject
        assertFalse("tokensPerSecond" in burstJson)
        assertFalse("generationDurationMs" in burstJson)
    }
}
