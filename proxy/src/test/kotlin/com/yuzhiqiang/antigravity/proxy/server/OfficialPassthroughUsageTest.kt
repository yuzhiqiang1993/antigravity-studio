package com.yuzhiqiang.antigravity.proxy.server

import kotlinx.serialization.json.Json
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class OfficialPassthroughUsageTest {

    @Test
    fun ignoresSignatureAndEmptyPayloadsButAcceptsContent() {
        fun meaningful(part: String): Boolean = OfficialPassthroughUsage.containsMeaningfulContent(
            Json.parseToJsonElement("""{"candidates":[{"content":{"parts":[$part]}}]}""")
        )
        assertFalse(meaningful("""{"thoughtSignature":"signature"}"""))
        assertFalse(meaningful("""{"functionCall":{}}"""))
        assertFalse(meaningful("""{"inlineData":{"data":""}}"""))
        assertTrue(meaningful("""{"text":"thinking", "thought":true}"""))
        assertTrue(meaningful("""{"functionCall":{"name":"search", "args":{}}}"""))
        assertTrue(meaningful("""{"inlineData":{"data":"YWJj"}}"""))
    }

    @Test
    fun extractsUsageAndMeaningfulContentFromCrLfSseEvents() {
        val buffer = StringBuilder(
            ": ping\r\n\r\n" +
                    "data: {\"response\":{\"modelVersion\":\"test\"}}\r\n\r\n" +
                    "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"hello\"}]}}]," +
                    "\"usageMetadata\":{\"promptTokenCount\":20,\"candidatesTokenCount\":12,\"thoughtsTokenCount\":2}}}\r\n\r\n"
        )

        val observation = OfficialPassthroughUsage.extractObservationFromSseBuffer(buffer)

        assertTrue(observation.hasMeaningfulContent)
        assertEquals("test", observation.responseModelId)
        assertEquals(20L, observation.usage?.inputTokens)
        assertEquals(12L, observation.usage?.outputTokens)
        assertEquals(2L, observation.usage?.reasoningTokens)
        assertEquals(34L, observation.usage?.totalTokens)
        assertTrue(buffer.isEmpty())
    }

    @Test
    fun geminiUsageComponentsAddUpToReportedTotal() {
        val usage = OfficialPassthroughUsage.parseGeminiUsage(
            Json.parseToJsonElement(
                """
                {
                  "usageMetadata": {
                    "promptTokenCount": 1500,
                    "cachedContentTokenCount": 500,
                    "candidatesTokenCount": 200,
                    "thoughtsTokenCount": 80,
                    "totalTokenCount": 1780
                  }
                }
                """.trimIndent()
            )
        )

        assertEquals(1000L, usage?.inputTokens)
        assertEquals(500L, usage?.cacheReadTokens)
        assertEquals(200L, usage?.outputTokens)
        assertEquals(80L, usage?.reasoningTokens)
        assertEquals(1780L, usage?.totalTokens)
        val componentTotal = (usage?.inputTokens ?: 0L) +
                (usage?.cacheReadTokens ?: 0L) +
                (usage?.cacheWriteTokens ?: 0L) +
                (usage?.outputTokens ?: 0L) +
                (usage?.reasoningTokens ?: 0L)
        assertEquals(usage?.totalTokens, componentTotal)
    }

    @Test
    fun keepsReportedTotalGapAsUnattributedTokens() {
        val usage = OfficialPassthroughUsage.parseGeminiUsage(
            Json.parseToJsonElement(
                """
                {
                  "usageMetadata": {
                    "promptTokenCount": 10,
                    "candidatesTokenCount": 5,
                    "totalTokenCount": 20
                  }
                }
                """.trimIndent()
            )
        )

        assertEquals(10L, usage?.inputTokens)
        assertEquals(5L, usage?.outputTokens)
        assertEquals(5L, usage?.unattributedTokens)
        assertEquals(20L, usage?.totalTokens)
    }

    @Test
    fun ignoresNegativeCacheBreakdownWithoutInflatingPromptTokens() {
        val usage = OfficialPassthroughUsage.parseGeminiUsage(
            Json.parseToJsonElement(
                """
                {
                  "usageMetadata": {
                    "promptTokenCount": 10,
                    "cachedContentTokenCount": -3,
                    "candidatesTokenCount": 5,
                    "totalTokenCount": 15
                  }
                }
                """.trimIndent()
            )
        )

        assertEquals(10L, usage?.inputTokens)
        assertEquals(null, usage?.cacheReadTokens)
        assertEquals(5L, usage?.outputTokens)
        assertEquals(15L, usage?.totalTokens)
    }

    @Test
    fun keepsPartialEventUntilItCanBeParsed() {
        val buffer = StringBuilder(
            "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"functionCall\":{\"name\":\"search\"}}]}}]}}"
        )

        assertFalse(OfficialPassthroughUsage.extractObservationFromSseBuffer(buffer).hasMeaningfulContent)
        assertTrue(buffer.isNotEmpty())

        buffer.append("\n\n")
        assertTrue(OfficialPassthroughUsage.extractObservationFromSseBuffer(buffer).hasMeaningfulContent)
        assertTrue(buffer.isEmpty())
    }

    @Test
    fun usageOnlyEventDoesNotBecomeFirstToken() {
        val buffer = StringBuilder(
            "data: {\"response\":{\"usageMetadata\":{\"promptTokenCount\":8,\"candidatesTokenCount\":0}}}\n\n"
        )

        val observation = OfficialPassthroughUsage.extractObservationFromSseBuffer(buffer)

        assertFalse(observation.hasMeaningfulContent)
        assertEquals(0L, observation.usage?.outputTokens)
    }
    @Test
    fun observesEachEventInOneReadWithoutTurningUsageOrDoneIntoContent() {
        val content = """data: {"candidates":[{"content":{"parts":[{"text":"hello"}]}}]}"""
        val buffer = StringBuilder("$content\n\n$content\n\ndata: {\"usageMetadata\":{\"candidatesTokenCount\":2}}\n\ndata: [DONE]\n\n")
        val observations = mutableListOf<OfficialSseObservation>()
        val tracker = StreamTimingTracker(100L)
        val aggregate = OfficialPassthroughUsage.extractObservationFromSseBuffer(buffer) {
            observations += it
            if (it.hasMeaningfulContent) tracker.recordMeaningfulContent(120L)
        }

        assertEquals(4, observations.size)
        assertEquals(2, observations.count { it.hasMeaningfulContent })
        assertEquals(2L, aggregate.usage?.outputTokens)
        assertEquals(20L, tracker.snapshot().firstTokenMs)
        assertEquals(20L, tracker.snapshot().lastTokenMs)
        assertEquals(0L, tracker.snapshot().maxChunkGapMs)
        assertTrue(buffer.isEmpty())
    }

    @Test
    fun splitFrameUsesCompletingReadAndEofTailKeepsLastReadDespiteSlowDelivery() {
        val content = """data: {"candidates":[{"content":{"parts":[{"text":"hello"}]}}]}"""
        var nowMs = 100L
        val timing = RequestTiming(wallTimeMs = 99_000L, clockMs = { nowMs })
        val tracker = StreamTimingTracker(timing.startTimeMs)
        val buffer = StringBuilder(content.take(20))
        nowMs = 120L
        var readAt = timing.nowMs()
        OfficialPassthroughUsage.extractObservationFromSseBuffer(buffer) {
            if (it.hasMeaningfulContent) tracker.recordMeaningfulContent(readAt)
        }
        assertEquals(null, tracker.snapshot().firstTokenMs)

        nowMs = 150L
        readAt = timing.nowMs()
        buffer.append(content.drop(20)).append("\n\n").append(content)
        OfficialPassthroughUsage.extractObservationFromSseBuffer(buffer) {
            if (it.hasMeaningfulContent) tracker.recordMeaningfulContent(readAt)
        }
        // 下游慢写和 EOF 等待不能把最后一个上游事件推迟到交付完成时刻。
        nowMs = 9_000L
        OfficialPassthroughUsage.extractObservationFromSseBuffer(buffer, isFinal = true) {
            if (it.hasMeaningfulContent) tracker.recordMeaningfulContent(readAt)
        }
        val snapshot = tracker.snapshot()
        assertEquals(50L, snapshot.firstTokenMs)
        assertEquals(50L, snapshot.lastTokenMs)
        assertEquals(0L, snapshot.maxChunkGapMs)
        assertEquals(0, snapshot.stallCount)
        assertEquals(8_900L, timing.elapsedMs())
        assertTrue(buffer.isEmpty())
    }

    @Test
    fun unterminatedTailIsNotObservedUntilNormalEof() {
        val buffer = StringBuilder("""data: {"candidates":[{"content":{"parts":[{"text":"tail"}]}}]}""")
        val observations = mutableListOf<OfficialSseObservation>()
        OfficialPassthroughUsage.extractObservationFromSseBuffer(buffer, onEvent = observations::add)
        assertTrue(observations.isEmpty())
        assertTrue(buffer.isNotEmpty())

        OfficialPassthroughUsage.extractObservationFromSseBuffer(buffer, isFinal = true, onEvent = observations::add)
        assertEquals(1, observations.size)
        assertTrue(observations.single().hasMeaningfulContent)
        assertTrue(buffer.isEmpty())
    }

    @Test
    fun metadataOnlyStreamHasNoFirstTokenCandidateToPublishAfterFlush() {
        val buffer = StringBuilder(": ping\n\ndata: {\"usageMetadata\":{\"candidatesTokenCount\":0}}\n\ndata: [DONE]\n\n")
        val tracker = StreamTimingTracker(100L)
        OfficialPassthroughUsage.extractObservationFromSseBuffer(buffer, isFinal = true) {
            if (it.hasMeaningfulContent) tracker.recordMeaningfulContent(150L)
        }
        // 即使这些字节已 flush 成功，没有业务内容也不能发布实时 TTFT。
        assertEquals(null, tracker.snapshot().firstTokenMs)
    }

    @Test
    fun extractsToolCallNameFromGeminiFunctionCallPayload() {
        val sse = "data: {\"response\": {\"candidates\": [{\"content\": {\"role\": \"model\", \"parts\": [{\"functionCall\": {\"name\": \"run_command\", \"args\": {\"CommandLine\": \"ls\"}}}]}}]}}\n\n"
        val buffer = StringBuilder(sse)
        val observation = OfficialPassthroughUsage.extractObservationFromSseBuffer(buffer)
        assertEquals("run_command", observation.toolCallName)
        assertTrue(observation.hasMeaningfulContent)
    }

    @Test
    fun plainTextHasNullToolCallName() {
        val sse = "data: {\"response\": {\"candidates\": [{\"content\": {\"role\": \"model\", \"parts\": [{\"text\": \"Hello, how can I help you?\"}]}}]}}\n\n"
        val buffer = StringBuilder(sse)
        val observation = OfficialPassthroughUsage.extractObservationFromSseBuffer(buffer)
        assertEquals(null, observation.toolCallName)
        assertTrue(observation.hasMeaningfulContent)
    }

    @Test
    fun extractsToolCallNameFromClaudeToolUsePayload() {
        val sse = "data: {\"type\": \"message\", \"content\": [{\"type\": \"tool_use\", \"id\": \"toolu_1\", \"name\": \"view_file\", \"input\": {\"path\": \"file.kt\"}}]}\n\n"
        val buffer = StringBuilder(sse)
        val observation = OfficialPassthroughUsage.extractObservationFromSseBuffer(buffer)
        assertEquals("view_file", observation.toolCallName)
        assertTrue(observation.hasMeaningfulContent)
    }

    @Test
    fun extractsToolCallNameFromClaudeContentBlockStart() {
        val sse = "data: {\"type\": \"content_block_start\", \"content_block\": {\"type\": \"tool_use\", \"name\": \"execute_command\"}}\n\n"
        val buffer = StringBuilder(sse)
        val observation = OfficialPassthroughUsage.extractObservationFromSseBuffer(buffer)
        assertEquals("execute_command", observation.toolCallName)
        assertTrue(observation.hasMeaningfulContent)
    }

}
