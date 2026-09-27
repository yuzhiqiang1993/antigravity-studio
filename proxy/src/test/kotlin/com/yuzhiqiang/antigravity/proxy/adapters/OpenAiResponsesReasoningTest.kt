package com.yuzhiqiang.antigravity.proxy.adapters

import com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

/**
 * DeepSeek 与 OpenAI 两类 Responses 思维链结构的解析回归测试。
 *
 * DeepSeek 的 reasoning item 把思维链放在 content[].reasoning_text，流式事件为
 * response.reasoning_text.delta；OpenAI 原生格式则使用 summary[].text 与
 * response.reasoning_summary_text.delta。两种结构都必须被识别。
 */
class OpenAiResponsesReasoningTest {

    @Test
    fun streamingParsesDeepSeekReasoningTextDelta() {
        val chunks = OpenAiResponsesCodec.parseStreamEvent(
            """{"type":"response.reasoning_text.delta","delta":"先比较小数位","sequence_number":4}""",
            OpenAiResponsesCodec.StreamState()
        ).getOrThrow()

        val reasoning = chunks.single() as NeutralStreamChunk.ReasoningDelta
        assertEquals("先比较小数位", reasoning.thinkingText)
    }

    @Test
    fun streamingKeepsOpenAiReasoningSummaryTextDelta() {
        val chunks = OpenAiResponsesCodec.parseStreamEvent(
            """{"type":"response.reasoning_summary_text.delta","delta":"summary chunk"}""",
            OpenAiResponsesCodec.StreamState()
        ).getOrThrow()

        val reasoning = chunks.single() as NeutralStreamChunk.ReasoningDelta
        assertEquals("summary chunk", reasoning.thinkingText)
    }

    @Test
    fun nonStreamingParsesDeepSeekReasoningContent() {
        val chunks = OpenAiResponsesCodec.parseNonStreamingResponse(
            """
            {
              "model": "deepseek-flash",
              "status": "completed",
              "output": [
                {
                  "type": "reasoning",
                  "id": "rs_1",
                  "status": "completed",
                  "summary": [],
                  "content": [
                    {"type": "reasoning_text", "text": "9.8 等于 9.80，因此更大。"}
                  ]
                },
                {
                  "type": "message",
                  "role": "assistant",
                  "content": [{"type": "output_text", "text": "9.8 更大"}]
                }
              ]
            }
            """.trimIndent()
        ).getOrThrow()

        val reasoning = chunks.filterIsInstance<NeutralStreamChunk.ReasoningDelta>()
        assertEquals(listOf("9.8 等于 9.80，因此更大。"), reasoning.map { it.thinkingText })
        val text = chunks.filterIsInstance<NeutralStreamChunk.TextDelta>()
        assertEquals(listOf("9.8 更大"), text.map { it.text })
    }

    @Test
    fun nonStreamingKeepsOpenAiReasoningSummary() {
        val chunks = OpenAiResponsesCodec.parseNonStreamingResponse(
            """
            {
              "model": "gpt-5",
              "status": "completed",
              "output": [
                {
                  "type": "reasoning",
                  "summary": [{"type": "summary_text", "text": "摘要版思维链"}]
                }
              ]
            }
            """.trimIndent()
        ).getOrThrow()

        val reasoning = chunks.filterIsInstance<NeutralStreamChunk.ReasoningDelta>()
        assertEquals(listOf("摘要版思维链"), reasoning.map { it.thinkingText })
    }

    @Test
    fun nonStreamingIgnoresNonReasoningContentParts() {
        val chunks = OpenAiResponsesCodec.parseNonStreamingResponse(
            """
            {
              "status": "completed",
              "output": [
                {
                  "type": "reasoning",
                  "summary": [],
                  "content": [
                    {"type": "output_text", "text": "不应作为思维链"},
                    {"type": "reasoning_text", "text": "真正的思维链"}
                  ]
                }
              ]
            }
            """.trimIndent()
        ).getOrThrow()

        val reasoning = chunks.filterIsInstance<NeutralStreamChunk.ReasoningDelta>()
        assertEquals(listOf("真正的思维链"), reasoning.map { it.thinkingText })
    }

    @Test
    fun deepSeekReasoningStreamReachesIdeAsOrderedThoughtParts() {
        val state = OpenAiResponsesCodec.StreamState()
        val encoder = ResponseEncoder.newStreamEncoder()
        val frames = mutableListOf<String>()
        fun feed(json: String) {
            OpenAiResponsesCodec.parseStreamEvent(json, state)
                .getOrThrow()
                .forEach { chunk -> frames += encoder.encode(chunk) }
        }

        // 复刻真实 DeepSeek Responses SSE 事件顺序：思维链 → 正文 → 完成。
        feed("""{"type":"response.created","response":{"model":"deepseek-flash"}}""")
        feed("""{"type":"response.output_item.added","output_index":0,"item":{"type":"reasoning","id":"rs_1","status":"in_progress"}}""")
        feed("""{"type":"response.reasoning_text.delta","delta":"先比较","sequence_number":4}""")
        feed("""{"type":"response.reasoning_text.delta","delta":"小数位","sequence_number":5}""")
        feed("""{"type":"response.reasoning_text.done","text":"先比较小数位","sequence_number":6}""")
        feed("""{"type":"response.output_item.done","output_index":0,"item":{"type":"reasoning","id":"rs_1","status":"completed"}}""")
        feed("""{"type":"response.output_item.added","output_index":1,"item":{"type":"message","id":"msg_1","role":"assistant"}}""")
        feed("""{"type":"response.output_text.delta","delta":"9.8 更大","sequence_number":9}""")
        feed("""{"type":"response.completed","response":{"model":"deepseek-flash","status":"completed","output":[],"usage":{"input_tokens":48,"output_tokens":301,"output_tokens_details":{"reasoning_tokens":238}}}}""")
        frames += encoder.finish()

        // 两条思维链增量各编码为一个 thought part，done 事件不产生重复。
        val thoughtFrames = frames.filter { it.contains("\"thought\":true") }
        assertEquals(2, thoughtFrames.size)
        assertTrue(thoughtFrames[0].contains("\"text\":\"先比较\""))
        assertTrue(thoughtFrames[1].contains("\"text\":\"小数位\""))
        // 正文与结束信令不受影响。
        assertTrue(frames.any { it.contains("\"text\":\"9.8 更大\"") })
        assertTrue(frames.last().contains("[DONE]"))
    }

    @Test
    fun buildRequestBodyIncludesThinkingAsReasoningItem() {
        val request = com.yuzhiqiang.antigravity.domain.model.proxy.NeutralChatRequest(
            originalModelId = "deepseek-flash",
            targetUpstreamModelId = "deepseek-flash",
            messages = listOf(
                com.yuzhiqiang.antigravity.domain.model.proxy.NeutralMessage(
                    role = com.yuzhiqiang.antigravity.domain.model.proxy.NeutralRole.USER,
                    contents = listOf(com.yuzhiqiang.antigravity.domain.model.proxy.NeutralContent.Text("9.8 和 9.11 哪个大？"))
                ),
                com.yuzhiqiang.antigravity.domain.model.proxy.NeutralMessage(
                    role = com.yuzhiqiang.antigravity.domain.model.proxy.NeutralRole.ASSISTANT,
                    contents = listOf(
                        com.yuzhiqiang.antigravity.domain.model.proxy.NeutralContent.Thinking("先比较十分位，8大于1，所以9.8更大。"),
                        com.yuzhiqiang.antigravity.domain.model.proxy.NeutralContent.Text("9.8 比 9.11 大。")
                    )
                )
            )
        )

        val body = OpenAiResponsesCodec.buildRequestBody(request).getOrThrow()
        val input = body["input"] as kotlinx.serialization.json.JsonArray
        assertEquals(3, input.size) // user message, assistant reasoning, assistant message

        val reasoningItem = input[1] as kotlinx.serialization.json.JsonObject
        assertEquals("reasoning", (reasoningItem["type"] as kotlinx.serialization.json.JsonPrimitive).content)

        val summaryParts = reasoningItem["summary"] as kotlinx.serialization.json.JsonArray
        val firstSummary = summaryParts[0] as kotlinx.serialization.json.JsonObject
        assertEquals("summary_text", (firstSummary["type"] as kotlinx.serialization.json.JsonPrimitive).content)
        assertEquals("先比较十分位，8大于1，所以9.8更大。", (firstSummary["text"] as kotlinx.serialization.json.JsonPrimitive).content)

        val contentParts = reasoningItem["content"] as kotlinx.serialization.json.JsonArray
        assertTrue(contentParts.isEmpty(), "OpenAI Responses 规范要求 input 中的 reasoning.content 数组长度必须为 0")
    }
}
