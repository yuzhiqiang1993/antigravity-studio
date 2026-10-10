package com.yuzhiqiang.antigravity.proxy.adapters

import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralChatRequest
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralContent
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralMessage
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralRole
import com.yuzhiqiang.antigravity.domain.model.ReasoningLevel
import com.yuzhiqiang.antigravity.domain.model.ReasoningMapping
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class GeminiAdapterTest {

    private val adapter = GeminiAdapter()

    @Test
    fun buildRequestBodyDropsUnsignedThinkingAndFallsBackToEmptyTextPart() {
        val request = NeutralChatRequest(
            originalModelId = "gemini-2.5-flash",
            targetUpstreamModelId = "gemini-2.5-flash",
            messages = listOf(
                NeutralMessage(
                    role = NeutralRole.USER,
                    contents = listOf(NeutralContent.Text("你好"))
                ),
                NeutralMessage(
                    role = NeutralRole.ASSISTANT,
                    contents = listOf(
                        NeutralContent.Thinking("未经签名的思考内容", signature = null)
                    )
                )
            )
        )

        val body = adapter.buildRequestBody(request).getOrThrow()
        val contents = body["contents"]!!.jsonArray
        assertEquals(2, contents.size)

        val modelMsg = contents[1].jsonObject
        assertEquals("model", modelMsg["role"]?.jsonPrimitive?.content)

        val parts = modelMsg["parts"]!!.jsonArray
        // 关键断言：parts 不能留空，需回退为空文本以避免 Gemini 上游 400 且保持对话轮流交替
        assertEquals(1, parts.size)
        val part = parts[0].jsonObject
        assertEquals("", part["text"]?.jsonPrimitive?.content)
        assertFalse(part.containsKey("thought"))
        assertFalse(part.containsKey("thoughtSignature"))
    }

    @Test
    fun buildRequestBodyPreservesSignedThinking() {
        val request = NeutralChatRequest(
            originalModelId = "gemini-2.5-flash",
            targetUpstreamModelId = "gemini-2.5-flash",
            messages = listOf(
                NeutralMessage(
                    role = NeutralRole.USER,
                    contents = listOf(NeutralContent.Text("问题"))
                ),
                NeutralMessage(
                    role = NeutralRole.ASSISTANT,
                    contents = listOf(
                        NeutralContent.Thinking("有签名的有效思考", signature = "valid-sig-123"),
                        NeutralContent.Text("正式回答")
                    )
                )
            )
        )

        val body = adapter.buildRequestBody(request).getOrThrow()
        val contents = body["contents"]!!.jsonArray
        val modelParts = contents[1].jsonObject["parts"]!!.jsonArray
        assertEquals(2, modelParts.size)

        val thoughtPart = modelParts[0].jsonObject
        assertEquals(true, thoughtPart["thought"]?.jsonPrimitive?.booleanOrNull)
        assertEquals("有签名的有效思考", thoughtPart["text"]?.jsonPrimitive?.contentOrNull)
        assertEquals("valid-sig-123", thoughtPart["thoughtSignature"]?.jsonPrimitive?.contentOrNull)

        val textPart = modelParts[1].jsonObject
        assertEquals("正式回答", textPart["text"]?.jsonPrimitive?.contentOrNull)
        assertFalse(textPart.containsKey("thought"))
    }

    @Test
    fun buildRequestBodyDropsUnsignedThinkingWhenTextPresent() {
        val request = NeutralChatRequest(
            originalModelId = "gemini-2.5-flash",
            targetUpstreamModelId = "gemini-2.5-flash",
            messages = listOf(
                NeutralMessage(
                    role = NeutralRole.ASSISTANT,
                    contents = listOf(
                        NeutralContent.Thinking("无签名思考", signature = null),
                        NeutralContent.Text("回答文本")
                    )
                )
            )
        )

        val body = adapter.buildRequestBody(request).getOrThrow()
        val contents = body["contents"]!!.jsonArray
        val modelParts = contents[0].jsonObject["parts"]!!.jsonArray
        assertEquals(1, modelParts.size)
        assertEquals("回答文本", modelParts[0].jsonObject["text"]?.jsonPrimitive?.contentOrNull)
    }

    @Test
    fun parseResponseWithNonObjectOrMalformedStructureHandlesGracefully() {
        assertTrue(adapter.parseResponse("\"not an object\"").isFailure)
        assertTrue(adapter.parseResponse("[1, 2, 3]").isFailure)

        val malformedCandidates = """{"candidates": "not-an-array"}"""
        val chunks = adapter.parseResponse(malformedCandidates).getOrThrow()
        assertTrue(chunks.isEmpty())

        val malformedCandidateItem = """{"candidates": ["not-an-object"]}"""
        val chunks2 = adapter.parseResponse(malformedCandidateItem).getOrThrow()
        assertTrue(chunks2.isEmpty())
    }

    @Test
    fun gemini3ConvertsBudgetTokensGradientToThinkingLevel() {
        val testCases = listOf(
            -1 to "OFF",
            0 to "OFF",
            1024 to "LOW",
            2047 to "LOW",
            2048 to "MEDIUM",
            4096 to "MEDIUM",
            8191 to "MEDIUM",
            8192 to "HIGH",
            16384 to "HIGH"
        )

        for ((budget, expectedLevel) in testCases) {
            val request = NeutralChatRequest(
                originalModelId = "gemini-3.7-flash",
                targetUpstreamModelId = "gemini-3.7-flash",
                reasoningMapping = ReasoningMapping("budget_tokens", JsonPrimitive(budget))
            )
            val body = adapter.buildRequestBody(request).getOrThrow()
            val thinkingConfig = body["generationConfig"]!!.jsonObject["thinkingConfig"]!!.jsonObject

            assertEquals(
                expectedLevel,
                thinkingConfig["thinkingLevel"]?.jsonPrimitive?.contentOrNull,
                "Budget $budget 应转换为 thinkingLevel $expectedLevel"
            )
            assertEquals(
                true,
                thinkingConfig["includeThoughts"]?.jsonPrimitive?.booleanOrNull,
                "Gemini 3 思考配置中 includeThoughts 应默认置为 true"
            )
            assertFalse(
                thinkingConfig.containsKey("thinkingBudget"),
                "Gemini 3 绝不应包含 thinkingBudget，避免上游 400"
            )
        }
    }

    @Test
    fun gemini3RespectsExplicitIncludeThoughts() {
        val requestExplicitFalse = NeutralChatRequest(
            originalModelId = "gemini-3.7-flash",
            targetUpstreamModelId = "gemini-3.7-flash",
            reasoningMapping = ReasoningMapping("budget_tokens", JsonPrimitive(4096)),
            includeThoughts = false
        )
        val bodyFalse = adapter.buildRequestBody(requestExplicitFalse).getOrThrow()
        val configFalse = bodyFalse["generationConfig"]!!.jsonObject["thinkingConfig"]!!.jsonObject
        assertEquals("MEDIUM", configFalse["thinkingLevel"]?.jsonPrimitive?.contentOrNull)
        assertEquals(false, configFalse["includeThoughts"]?.jsonPrimitive?.booleanOrNull)

        val requestExplicitTrue = NeutralChatRequest(
            originalModelId = "gemini-3.7-flash",
            targetUpstreamModelId = "gemini-3.7-flash",
            reasoningMapping = ReasoningMapping("budget_tokens", JsonPrimitive(4096)),
            includeThoughts = true
        )
        val bodyTrue = adapter.buildRequestBody(requestExplicitTrue).getOrThrow()
        val configTrue = bodyTrue["generationConfig"]!!.jsonObject["thinkingConfig"]!!.jsonObject
        assertEquals("MEDIUM", configTrue["thinkingLevel"]?.jsonPrimitive?.contentOrNull)
        assertEquals(true, configTrue["includeThoughts"]?.jsonPrimitive?.booleanOrNull)
    }

    @Test
    fun gemini3ConvertsNativeLevel() {
        val mappings = listOf(
            "low" to "LOW",
            "medium" to "MEDIUM",
            "high" to "HIGH",
            "x_high" to "HIGH",
            "off" to "OFF"
        )
        for ((nativeLevel, expected) in mappings) {
            val request = NeutralChatRequest(
                originalModelId = "gemini-3.8-flash",
                targetUpstreamModelId = "gemini-3.8-flash",
                reasoningMapping = ReasoningMapping("native_level", JsonPrimitive(nativeLevel))
            )
            val body = adapter.buildRequestBody(request).getOrThrow()
            val thinkingConfig = body["generationConfig"]!!.jsonObject["thinkingConfig"]!!.jsonObject
            assertEquals(expected, thinkingConfig["thinkingLevel"]?.jsonPrimitive?.contentOrNull)
            assertEquals(true, thinkingConfig["includeThoughts"]?.jsonPrimitive?.booleanOrNull)
            assertFalse(thinkingConfig.containsKey("thinkingBudget"))
        }
    }

    @Test
    fun gemini3HandlesDisabledReasoning() {
        val request = NeutralChatRequest(
            originalModelId = "gemini-3-flash",
            targetUpstreamModelId = "gemini-3-flash",
            reasoningMapping = ReasoningMapping("disabled")
        )
        val body = adapter.buildRequestBody(request).getOrThrow()
        val thinkingConfig = body["generationConfig"]!!.jsonObject["thinkingConfig"]!!.jsonObject
        assertEquals("OFF", thinkingConfig["thinkingLevel"]?.jsonPrimitive?.contentOrNull)
        assertFalse(thinkingConfig.containsKey("thinkingBudget"))
    }

    @Test
    fun gemini25FlashClampsBudgetWithinSafeRange() {
        val testCases = listOf(
            -50 to 0,
            0 to 0,
            1024 to 1024,
            4096 to 4096,
            24576 to 24576,
            50000 to 24576
        )
        for ((budget, expectedClamped) in testCases) {
            val request = NeutralChatRequest(
                originalModelId = "gemini-2.5-flash",
                targetUpstreamModelId = "gemini-2.5-flash",
                reasoningMapping = ReasoningMapping("budget_tokens", JsonPrimitive(budget))
            )
            val body = adapter.buildRequestBody(request).getOrThrow()
            val thinkingConfig = body["generationConfig"]!!.jsonObject["thinkingConfig"]!!.jsonObject
            assertEquals(
                expectedClamped,
                thinkingConfig["thinkingBudget"]?.jsonPrimitive?.intOrNull,
                "Budget $budget 应安全钳位到 $expectedClamped"
            )
            assertFalse(
                thinkingConfig.containsKey("thinkingLevel"),
                "Gemini 2.5 Flash 不应包含 thinkingLevel"
            )
        }
    }

    @Test
    fun gemini25FlashSupportsIncludeThoughts() {
        val request = NeutralChatRequest(
            originalModelId = "gemini-2.5-flash",
            targetUpstreamModelId = "gemini-2.5-flash",
            reasoningMapping = ReasoningMapping("budget_tokens", JsonPrimitive(4096)),
            includeThoughts = true
        )
        val body = adapter.buildRequestBody(request).getOrThrow()
        val thinkingConfig = body["generationConfig"]!!.jsonObject["thinkingConfig"]!!.jsonObject
        assertEquals(4096, thinkingConfig["thinkingBudget"]?.jsonPrimitive?.intOrNull)
        assertEquals(true, thinkingConfig["includeThoughts"]?.jsonPrimitive?.booleanOrNull)
    }

    @Test
    fun gemini25FlashConvertsNativeLevelToBudget() {
        val request = NeutralChatRequest(
            originalModelId = "gemini-2.5-flash",
            targetUpstreamModelId = "gemini-2.5-flash",
            reasoningMapping = ReasoningMapping("native_level", JsonPrimitive("high"))
        )
        val body = adapter.buildRequestBody(request).getOrThrow()
        val thinkingConfig = body["generationConfig"]!!.jsonObject["thinkingConfig"]!!.jsonObject
        assertEquals(24576, thinkingConfig["thinkingBudget"]?.jsonPrimitive?.intOrNull)
        assertFalse(thinkingConfig.containsKey("thinkingLevel"))
    }

    @Test
    fun directReasoningBudgetTokensWithoutMappingConvertsCorrectly() {
        val req3 = NeutralChatRequest(
            originalModelId = "gemini-3.7-flash",
            targetUpstreamModelId = "gemini-3.7-flash",
            reasoningBudgetTokens = 4096
        )
        val body3 = adapter.buildRequestBody(req3).getOrThrow()
        val config3 = body3["generationConfig"]!!.jsonObject["thinkingConfig"]!!.jsonObject
        assertEquals("MEDIUM", config3["thinkingLevel"]?.jsonPrimitive?.contentOrNull)
        assertEquals(true, config3["includeThoughts"]?.jsonPrimitive?.booleanOrNull)

        val reqFlash = NeutralChatRequest(
            originalModelId = "gemini-2.5-flash",
            targetUpstreamModelId = "gemini-2.5-flash",
            reasoningBudgetTokens = 40000
        )
        val bodyFlash = adapter.buildRequestBody(reqFlash).getOrThrow()
        val configFlash = bodyFlash["generationConfig"]!!.jsonObject["thinkingConfig"]!!.jsonObject
        assertEquals(24576, configFlash["thinkingBudget"]?.jsonPrimitive?.intOrNull)
    }

    @Test
    fun omitsThinkingConfigWhenNoReasoningRequested() {
        val request = NeutralChatRequest(
            originalModelId = "gemini-3.7-flash",
            targetUpstreamModelId = "gemini-3.7-flash"
        )
        val body = adapter.buildRequestBody(request).getOrThrow()
        assertFalse(body["generationConfig"]!!.jsonObject.containsKey("thinkingConfig"))
    }

    @Test
    fun gemini3WithOnlyIncludeThoughtsSetsThinkingLevel() {
        val reqTrue = NeutralChatRequest(
            originalModelId = "gemini-3.7-flash",
            targetUpstreamModelId = "gemini-3.7-flash",
            includeThoughts = true
        )
        val bodyTrue = adapter.buildRequestBody(reqTrue).getOrThrow()
        val configTrue = bodyTrue["generationConfig"]!!.jsonObject["thinkingConfig"]!!.jsonObject
        assertEquals("HIGH", configTrue["thinkingLevel"]?.jsonPrimitive?.contentOrNull)
        assertEquals(true, configTrue["includeThoughts"]?.jsonPrimitive?.booleanOrNull)

        val reqFalse = NeutralChatRequest(
            originalModelId = "gemini-3.7-flash",
            targetUpstreamModelId = "gemini-3.7-flash",
            includeThoughts = false
        )
        val bodyFalse = adapter.buildRequestBody(reqFalse).getOrThrow()
        val configFalse = bodyFalse["generationConfig"]!!.jsonObject["thinkingConfig"]!!.jsonObject
        assertEquals("OFF", configFalse["thinkingLevel"]?.jsonPrimitive?.contentOrNull)
        assertEquals(false, configFalse["includeThoughts"]?.jsonPrimitive?.booleanOrNull)
    }

    @Test
    fun gemini3WithDirectReasoningLevel() {
        val reqHigh = NeutralChatRequest(
            originalModelId = "gemini-3.8-flash",
            targetUpstreamModelId = "gemini-3.8-flash",
            reasoningLevel = ReasoningLevel.HIGH
        )
        val bodyHigh = adapter.buildRequestBody(reqHigh).getOrThrow()
        val configHigh = bodyHigh["generationConfig"]!!.jsonObject["thinkingConfig"]!!.jsonObject
        assertEquals("HIGH", configHigh["thinkingLevel"]?.jsonPrimitive?.contentOrNull)
        assertEquals(true, configHigh["includeThoughts"]?.jsonPrimitive?.booleanOrNull)

        val reqOff = NeutralChatRequest(
            originalModelId = "gemini-3.8-flash",
            targetUpstreamModelId = "gemini-3.8-flash",
            reasoningLevel = ReasoningLevel.OFF
        )
        val bodyOff = adapter.buildRequestBody(reqOff).getOrThrow()
        val configOff = bodyOff["generationConfig"]!!.jsonObject["thinkingConfig"]!!.jsonObject
        assertEquals("OFF", configOff["thinkingLevel"]?.jsonPrimitive?.contentOrNull)
        assertEquals(false, configOff["includeThoughts"]?.jsonPrimitive?.booleanOrNull)
    }

    @Test
    fun gemini25FlashWithUnderscoresModelIdClampsCorrectly() {
        val request = NeutralChatRequest(
            originalModelId = "gemini_2.5_flash",
            targetUpstreamModelId = "gemini_2.5_flash",
            reasoningBudgetTokens = 40000
        )
        val body = adapter.buildRequestBody(request).getOrThrow()
        val thinkingConfig = body["generationConfig"]!!.jsonObject["thinkingConfig"]!!.jsonObject
        assertEquals(24576, thinkingConfig["thinkingBudget"]?.jsonPrimitive?.intOrNull)
    }
}

