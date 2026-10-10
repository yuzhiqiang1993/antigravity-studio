package com.yuzhiqiang.antigravity.proxy.adapters

import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class ProviderUsageNormalizationTest {

    @Test
    fun openAiChatIgnoresNegativeCacheAndReasoningBreakdowns() {
        val chunks = OpenAiChatCompletionsCodec.parseNonStreamingResponse(
            """
            {
              "choices": [],
              "usage": {
                "prompt_tokens": 10,
                "completion_tokens": 8,
                "total_tokens": 18,
                "prompt_tokens_details": {"cached_tokens": -2},
                "completion_tokens_details": {"reasoning_tokens": -3}
              }
            }
            """.trimIndent()
        ).getOrThrow()
        val usage = (chunks.single() as NeutralStreamChunk.Completed).usage

        assertEquals(10L, usage?.inputTokens)
        assertEquals(8L, usage?.outputTokens)
        assertNull(usage?.cacheReadTokens)
        assertNull(usage?.reasoningTokens)
        assertEquals(18L, usage?.totalTokens)
    }

    @Test
    fun openAiResponsesIgnoresNegativeCacheAndReasoningBreakdowns() {
        val chunks = OpenAiResponsesCodec.parseNonStreamingResponse(
            """
            {
              "status": "completed",
              "output": [],
              "usage": {
                "input_tokens": 10,
                "output_tokens": 8,
                "total_tokens": 18,
                "input_tokens_details": {"cached_tokens": -2},
                "output_tokens_details": {"reasoning_tokens": -3}
              }
            }
            """.trimIndent()
        ).getOrThrow()
        val usage = (chunks.single() as NeutralStreamChunk.Completed).usage

        assertEquals(10L, usage?.inputTokens)
        assertEquals(8L, usage?.outputTokens)
        assertNull(usage?.cacheReadTokens)
        assertNull(usage?.reasoningTokens)
        assertEquals(18L, usage?.totalTokens)
    }

    @Test
    fun openAiChatHandlesNullUsageAndNullErrorInStreamChunk() {
        val chunks = OpenAiChatCompletionsCodec.parseChunk(
            """
            {
              "id": "chatcmpl-test",
              "choices": [
                {
                  "index": 0,
                  "delta": {
                    "content": "hello",
                    "reasoning_content": "thinking"
                  },
                  "finish_reason": null
                }
              ],
              "error": null,
              "usage": null
            }
            """.trimIndent()
        ).getOrThrow()

        assertEquals(2, chunks.size)
        val text = chunks[0] as NeutralStreamChunk.TextDelta
        val reasoning = chunks[1] as NeutralStreamChunk.ReasoningDelta
        assertEquals("hello", text.text)
        assertEquals("thinking", reasoning.thinkingText)
    }

    @Test
    fun openAiResponsesHandlesNullUsageInResponse() {
        val chunks = OpenAiResponsesCodec.parseNonStreamingResponse(
            """
            {
              "status": "completed",
              "output": [],
              "usage": null
            }
            """.trimIndent()
        ).getOrThrow()

        val completed = chunks.single() as NeutralStreamChunk.Completed
        assertNull(completed.usage)
    }

    @Test
    fun openAiChatPreservesFullOutputTokensWithoutDeductingReasoning() {
        val chunks = OpenAiChatCompletionsCodec.parseNonStreamingResponse(
            """
            {
              "choices": [],
              "usage": {
                "prompt_tokens": 100,
                "completion_tokens": 80,
                "total_tokens": 180,
                "completion_tokens_details": {"reasoning_tokens": 30}
              }
            }
            """.trimIndent()
        ).getOrThrow()
        val usage = (chunks.single() as NeutralStreamChunk.Completed).usage

        assertEquals(100L, usage?.inputTokens)
        assertEquals(80L, usage?.outputTokens, "outputTokens 应保持完整的 completion_tokens，不扣减 reasoningTokens 导致缩水")
        assertEquals(30L, usage?.reasoningTokens)
    }
}

