package com.yuzhiqiang.antigravity.proxy.adapters

import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralChatRequest
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralContent
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralMessage
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralRole
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.contentOrNull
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
}
