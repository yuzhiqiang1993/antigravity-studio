package com.yuzhiqiang.antigravity.proxy.adapters

import com.yuzhiqiang.antigravity.domain.model.ReasoningMapping
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralChatRequest
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralContent
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralMessage
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralRole
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class AnthropicAdapterTest {

    @Test
    fun mergesMessageStartAndMessageDeltaUsage() {
        val adapter = AnthropicAdapter()
        val start = adapter.parseEvent(
            """
            {
              "type": "message_start",
              "message": {
                "usage": {
                  "input_tokens": 100,
                  "cache_read_input_tokens": 20,
                  "cache_creation_input_tokens": 10,
                  "output_tokens": 0
                }
              }
            }
            """.trimIndent()
        ).getOrThrow()

        assertTrue(start.chunks.isEmpty())
        assertEquals(100L, start.usage?.inputTokens)
        assertEquals(20L, start.usage?.cacheReadTokens)
        assertEquals(10L, start.usage?.cacheWriteTokens)
        assertEquals(130L, start.usage?.totalTokens)

        val delta = adapter.parseEvent(
            """
            {
              "type": "message_delta",
              "delta": {"stop_reason": "end_turn"},
              "usage": {"output_tokens": 30}
            }
            """.trimIndent(),
            previousUsage = start.usage
        ).getOrThrow()
        val completed = delta.chunks.single() as NeutralStreamChunk.Completed

        assertEquals("end_turn", completed.finishReason)
        assertEquals(100L, completed.usage?.inputTokens)
        assertEquals(20L, completed.usage?.cacheReadTokens)
        assertEquals(10L, completed.usage?.cacheWriteTokens)
        assertEquals(30L, completed.usage?.outputTokens)
        assertEquals(160L, completed.usage?.totalTokens)
    }

    @Test
    fun detailedStreamUsageConsumesGapFromEarlierTotalOnlySnapshot() {
        val adapter = AnthropicAdapter()
        val start = adapter.parseEvent(
            """
            {
              "type": "message_start",
              "message": {"usage": {"total_tokens": 100}}
            }
            """.trimIndent()
        ).getOrThrow()

        assertEquals(100L, start.usage?.unattributedTokens)
        assertEquals(100L, start.usage?.totalTokens)

        val delta = adapter.parseEvent(
            """
            {
              "type": "message_delta",
              "delta": {"stop_reason": "end_turn"},
              "usage": {"input_tokens": 60, "output_tokens": 20, "total_tokens": 100}
            }
            """.trimIndent(),
            previousUsage = start.usage
        ).getOrThrow()
        val usage = (delta.chunks.single() as NeutralStreamChunk.Completed).usage

        assertEquals(60L, usage?.inputTokens)
        assertEquals(20L, usage?.outputTokens)
        assertEquals(20L, usage?.unattributedTokens)
        assertEquals(100L, usage?.totalTokens)
    }

    @Test
    fun keepsCacheUsageWhenItExceedsUncachedInput() {
        val adapter = AnthropicAdapter()

        val start = adapter.parseEvent(
            """
            {
              "type": "message_start",
              "message": {
                "usage": {
                  "input_tokens": 21,
                  "cache_read_input_tokens": 1886,
                  "cache_creation_input_tokens": 99,
                  "output_tokens": 0
                }
              }
            }
            """.trimIndent()
        ).getOrThrow()

        assertEquals(21L, start.usage?.inputTokens)
        assertEquals(1886L, start.usage?.cacheReadTokens)
        assertEquals(99L, start.usage?.cacheWriteTokens)
        assertEquals(2006L, start.usage?.totalTokens)
    }

    @Test
    fun parseResponseWithNonObjectOrMalformedContentHandlesGracefully() {
        val adapter = AnthropicAdapter()
        assertTrue(adapter.parseEvent("\"not an object\"").isFailure)
        assertTrue(adapter.parseEvent("[1, 2, 3]").isFailure)
        assertTrue(adapter.parseNonStreamingResponse("\"not an object\"").isFailure)
        assertTrue(adapter.parseNonStreamingResponse("[1, 2, 3]").isFailure)

        val malformedContent = """{"content": "not-an-array", "model": "claude-3-5-sonnet"}"""
        val chunks = adapter.parseNonStreamingResponse(malformedContent).getOrThrow()
        assertTrue(chunks.any { it is NeutralStreamChunk.ResponseMetadata })

        val malformedBlock = """{"content": ["not-an-object"], "model": "claude-3-5-sonnet"}"""
        val chunks2 = adapter.parseNonStreamingResponse(malformedBlock).getOrThrow()
        assertTrue(chunks2.any { it is NeutralStreamChunk.ResponseMetadata })
    }

    @Test
    fun thinkingEnabledStripsTemperatureAndTopPAndClampsBudgetAndProtectsMaxTokens() {
        val adapter = AnthropicAdapter()
        val request = NeutralChatRequest(
            originalModelId = "claude-3-7-sonnet",
            targetUpstreamModelId = "claude-3-7-sonnet-20250219",
            messages = listOf(
                NeutralMessage(NeutralRole.USER, listOf(NeutralContent.Text("hi")))
            ),
            temperature = 0.7f,
            topP = 0.9f,
            maxTokens = 1000,
            reasoningMapping = ReasoningMapping("budget_tokens", JsonPrimitive(500))
        )

        val body = adapter.buildRequestBody(request).getOrThrow()

        // 思考开启时，严格清洗并剔除 temperature 与 top_p，避免 Anthropic 400 阻断
        assertNull(body["temperature"], "开启思考时 temperature 应被剔除")
        assertNull(body["top_p"], "开启思考时 top_p 应被剔除")

        // budget_tokens 下限钳位至 1024
        val thinking = body["thinking"]?.jsonObject
        assertEquals("enabled", thinking?.get("type")?.jsonPrimitive?.content)
        assertEquals(1024, thinking?.get("budget_tokens")?.jsonPrimitive?.intOrNull, "预算小于 1024 应安全提升至 1024")

        // max_tokens 联动保护：max_tokens > budget_tokens (1000 <= 1024 提升为 1024 + 4096 = 5120)
        assertEquals(5120, body["max_tokens"]?.jsonPrimitive?.intOrNull)
    }

    @Test
    fun thinkingEnabledViaReasoningBudgetTokensWithoutMapping() {
        val adapter = AnthropicAdapter()
        val request = NeutralChatRequest(
            originalModelId = "claude-3-7-sonnet",
            targetUpstreamModelId = "claude-3-7-sonnet-20250219",
            messages = listOf(
                NeutralMessage(NeutralRole.USER, listOf(NeutralContent.Text("hi")))
            ),
            temperature = 0.5f,
            topP = 0.8f,
            maxTokens = 2000,
            reasoningBudgetTokens = 500
        )

        val body = adapter.buildRequestBody(request).getOrThrow()

        assertNull(body["temperature"])
        assertNull(body["top_p"])

        val thinking = body["thinking"]?.jsonObject
        assertEquals("enabled", thinking?.get("type")?.jsonPrimitive?.content)
        assertEquals(1024, thinking?.get("budget_tokens")?.jsonPrimitive?.intOrNull)
        // 2000 <= 1024 (false) but max_tokens > budget_tokens: maxOf(2000, 1025) = 2000
        assertEquals(2000, body["max_tokens"]?.jsonPrimitive?.intOrNull)
    }

    @Test
    fun thinkingDisabledPreservesTemperatureAndTopP() {
        val adapter = AnthropicAdapter()
        val request = NeutralChatRequest(
            originalModelId = "claude-3-5-sonnet",
            targetUpstreamModelId = "claude-3-5-sonnet-20241022",
            messages = listOf(
                NeutralMessage(NeutralRole.USER, listOf(NeutralContent.Text("hi")))
            ),
            temperature = 0.7f,
            topP = 0.9f,
            maxTokens = 2048,
            reasoningMapping = ReasoningMapping("disabled", JsonPrimitive("disabled"))
        )

        val body = adapter.buildRequestBody(request).getOrThrow()

        assertEquals("0.7", body["temperature"]?.jsonPrimitive?.content)
        assertEquals("0.9", body["top_p"]?.jsonPrimitive?.content)
        val thinking = body["thinking"]?.jsonObject
        assertEquals("disabled", thinking?.get("type")?.jsonPrimitive?.content)
        assertEquals(2048, body["max_tokens"]?.jsonPrimitive?.intOrNull)
    }

    @Test
    fun streamUsageNeverErasesPositiveCountsWithLaterZero() {
        val adapter = AnthropicAdapter()
        val start = adapter.parseEvent(
            """
            {
              "type": "message_start",
              "message": {
                "usage": {
                  "input_tokens": 15,
                  "output_tokens": 0
                }
              }
            }
            """.trimIndent()
        ).getOrThrow()

        assertEquals(15L, start.usage?.inputTokens)
        assertEquals(0L, start.usage?.outputTokens)

        val delta = adapter.parseEvent(
            """
            {
              "type": "message_delta",
              "delta": {"stop_reason": "end_turn"},
              "usage": {
                "input_tokens": 0,
                "output_tokens": 25
              }
            }
            """.trimIndent(),
            previousUsage = start.usage
        ).getOrThrow()
        val completed = delta.chunks.single() as NeutralStreamChunk.Completed

        assertEquals(15L, completed.usage?.inputTokens, "后到的 0L 绝不能抹除先前的 15L input_tokens")
        assertEquals(25L, completed.usage?.outputTokens)
        assertEquals(40L, completed.usage?.totalTokens)
    }
}

