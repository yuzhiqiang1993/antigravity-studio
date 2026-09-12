package com.yuzhiqiang.antigravity.domain.model

import com.yuzhiqiang.antigravity.ui.dialogs.activity.toJsonString
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull

class ActivitySpeedMeasurementTest {
    private val historical = ActivityLog(
        id = "historical", method = "POST", path = "/generate",
        durationMs = 10_000L, outputTokens = 200L, reasoningTokens = 800L,
        firstTokenMs = 9_000L, lastTokenMs = 9_001L,
        generationDurationMs = 1L, tokensPerSecond = 200_000.0
    )

    @Test
    fun computedThroughputDoesNotAlterStoredSerializationContract() {
        val serialized = Json.parseToJsonElement(Json.encodeToString(historical)).jsonObject
        assertFalse("endToEndTokensPerSecond" in serialized)
        assertFalse("generationSpeedStatus" in serialized)
        assertEquals("200000.0", serialized.getValue("tokens_per_second").jsonPrimitive.content)
    }

    @Test
    fun historicalWindowAndReasoningNeverChangeEndToEndOutputThroughput() {
        assertEquals(20.0, historical.endToEndTokensPerSecond)
        assertEquals(20.0, historical.copy(firstTokenMs = 10L, lastTokenMs = 9_000L).endToEndTokensPerSecond)
        assertEquals(20.0, historical.copy(firstTokenMs = null, lastTokenMs = null).endToEndTokensPerSecond)
        assertNull(historical.copy(durationMs = 0L).endToEndTokensPerSecond)
        assertNull(historical.copy(durationMs = -1L).endToEndTokensPerSecond)
        assertNull(historical.copy(outputTokens = null).endToEndTokensPerSecond)
        assertNull(historical.copy(outputTokens = -1L).endToEndTokensPerSecond)
    }

    @Test
    fun missingMeasurementsNeverBecomeGenerationSpeedForBurstOrMultipleEvents() {
        // 内容到达时间、旧 TPS 和 reasoning 总量都不足以恢复真实生成计时或累计计数序列。
        val logs = listOf(
            historical,
            historical.copy(firstTokenMs = 9_000L, lastTokenMs = 9_000L),
            historical.copy(firstTokenMs = 10L, lastTokenMs = 9_000L),
            historical.copy(firstTokenMs = null, lastTokenMs = null)
        )
        for (log in logs) {
            val exported = Json.parseToJsonElement(log.toJsonString()).jsonObject
            assertEquals("unmeasurable", exported.getValue("generationSpeedStatus").jsonPrimitive.content)
            assertFalse("generationTokensPerSecond" in exported)
            assertEquals("20.0", exported.getValue("endToEndOutputTokensPerSecond").jsonPrimitive.content)
            assertEquals("unknown_or_end_to_end_not_generation", exported.getValue("legacySpeedMetricsScope").jsonPrimitive.content)
        }
    }
}
