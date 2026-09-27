package com.yuzhiqiang.antigravity.proxy.encoder

import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ResponseEncoderValidationTest {
    @Test
    fun emptyMetadataWhitespaceReasoningAndInvalidMediaAreNotDeliverable() {
        val cases = listOf(
            emptyList(),
            listOf(NeutralStreamChunk.Completed()),
            listOf(NeutralStreamChunk.ResponseMetadata("model")),
            listOf(NeutralStreamChunk.Completed(null, NeutralUsage(outputTokens = 9))),
            listOf(NeutralStreamChunk.TextDelta(" \n\t"), NeutralStreamChunk.Completed()),
            listOf(NeutralStreamChunk.ReasoningDelta(" \n\t"), NeutralStreamChunk.Completed()),
            listOf(NeutralStreamChunk.ReasoningDelta("", signature = "signed")),
            listOf(NeutralStreamChunk.ReasoningDelta("")),
            listOf(NeutralStreamChunk.InlineDataDelta("image/png", " ")),
            listOf(NeutralStreamChunk.InlineDataDelta(" ", "YWJj"))
        )
        for (chunks in cases) {
            for (envelope in listOf(false, true)) {
                val error = assertFailureInBothModes(chunks, "empty_upstream_response:", envelope)
                assertEquals(502, error.statusCode)
                assertEquals(StreamErrorSource.UPSTREAM_RESPONSE, error.source)
            }
        }
    }

    @Test
    fun reasoningOnlyOutputDeliversNormallyWithout502OrSynthesizedText() {
        val cases = listOf(
            listOf(NeutralStreamChunk.ReasoningDelta("正在分析"), NeutralStreamChunk.Completed()),
            listOf(NeutralStreamChunk.ReasoningDelta("思考中…"))
        )
        for (chunks in cases) {
            for (envelope in listOf(false, true)) {
                val result = ResponseEncoder.encodeChunksToGeminiJsonResult(chunks, cloudCodeEnvelope = envelope)
                assertTrue(result.isSuccess, result.exceptionOrNull()?.message)
                val body = result.getOrThrow()
                assertTrue(body.contains("\"thought\":true"))

                val encoder = ResponseEncoder.newStreamEncoder(cloudCodeEnvelope = envelope)
                val frames = chunks.flatMap(encoder::encode) + encoder.finish()
                assertNull(encoder.failureError)
                assertFalse(frames.any { it.contains("\"error\"") })
                assertTrue(frames.any { it.contains("\"thought\":true") })
                if (envelope) assertFalse(frames.any { it.contains("[DONE]") })
                else assertEquals("data: [DONE]\n\n", frames.last())
            }
        }
    }

    @Test
    fun realTextRefusalMediaAndCompleteToolsAreDeliverable() {
        val cases = listOf(
            listOf(NeutralStreamChunk.TextDelta("answer"), NeutralStreamChunk.Completed()),
            listOf(NeutralStreamChunk.TextDelta("不能协助该请求。"), NeutralStreamChunk.Completed("SAFETY")),
            listOf(NeutralStreamChunk.InlineDataDelta("image/png", "YWJj"), NeutralStreamChunk.Completed()),
            listOf(NeutralStreamChunk.ToolCallDelta(0, null, "search", "{}", isComplete = true)),
            listOf(NeutralStreamChunk.ToolCallDelta(0, null, "search", ""), NeutralStreamChunk.Completed("tool_calls")),
            listOf(NeutralStreamChunk.ToolCallDelta(0, null, "search", "{}"), NeutralStreamChunk.Completed(null))
        )
        for (chunks in cases) {
            for (envelope in listOf(false, true)) {
                val result = ResponseEncoder.encodeChunksToGeminiJsonResult(chunks, cloudCodeEnvelope = envelope)
                assertTrue(result.isSuccess, result.exceptionOrNull()?.message)
                val encoder = ResponseEncoder.newStreamEncoder(cloudCodeEnvelope = envelope)
                val frames = chunks.flatMap(encoder::encode) + encoder.finish()
                assertNull(encoder.failureError)
                assertFalse(frames.any { it.contains("\"error\"") })
                if (envelope) assertFalse(frames.any { it.contains("[DONE]") })
                else assertEquals("data: [DONE]\n\n", frames.last())
            }
        }
    }

    @Test
    fun namelessOrIncompleteToolsFailAsAdapterErrorsEvenWithText() {
        val invalidTools = listOf(
            NeutralStreamChunk.ToolCallDelta(0, "id", null, "{}"),
            NeutralStreamChunk.ToolCallDelta(0, "id", " ", "{}"),
            NeutralStreamChunk.ToolCallDelta(0, "id", null, ""),
            NeutralStreamChunk.ToolCallDelta(0, "id", "search", "{"),
            NeutralStreamChunk.ToolCallDelta(0, "id", "search", "[]"),
            NeutralStreamChunk.ToolCallDelta(0, "id", "search", "null")
        )
        for (tool in invalidTools) {
            for (complete in listOf(false, true)) {
                val chunks = listOf(NeutralStreamChunk.TextDelta("answer"), tool.copy(isComplete = complete))
                val error = assertFailureInBothModes(chunks)
                assertEquals(StreamErrorSource.STUDIO_ADAPTER, error.source)
                assertEquals(502, error.statusCode)
                assertFalse(error.message.startsWith("empty_upstream_response:"))
            }
        }
    }

    @Test
    fun truncatedOrBlockedToolsNeverFlushAndKeepTheirReasonAfterGenericStop() {
        val cases = listOf(
            Triple("max_tokens", "truncated_upstream_response:", "MAX_TOKENS"),
            Triple("length", "truncated_upstream_response:", "MAX_TOKENS"),
            Triple("incomplete", "truncated_upstream_response:", "MAX_TOKENS"),
            Triple("SAFETY", "blocked_upstream_response:", "SAFETY"),
            Triple("content_filter", "blocked_upstream_response:", "SAFETY"),
            Triple("failed", "failed_upstream_response:", "OTHER")
        )
        for ((reason, marker, mappedReason) in cases) {
            for (arguments in listOf("{", "{}", "")) {
                val chunks = listOf(
                    NeutralStreamChunk.ToolCallDelta(0, null, "search", arguments),
                    NeutralStreamChunk.Completed(reason, NeutralUsage(outputTokens = 3)),
                    NeutralStreamChunk.Completed("stop"),
                    NeutralStreamChunk.Completed(null, NeutralUsage(outputTokens = 4))
                )
                val error = assertFailureInBothModes(chunks, marker)
                assertEquals(422, error.statusCode)
                assertEquals(StreamErrorSource.UPSTREAM_RESPONSE, error.source)
                val encoder = ResponseEncoder.newStreamEncoder()
                assertTrue(chunks.flatMap(encoder::encode).isEmpty())
                val frames = encoder.finish()
                assertTrue(frames.any { it.contains("\"finishReason\":\"$mappedReason\"") })
                assertTrue(frames.any { it.contains("\"candidatesTokenCount\":4") })
                assertEquals(0, encoder.emittedToolCallCount)
            }
        }
    }

    @Test
    fun truncatedTextIsKeptButPendingToolsAreDiscarded() {
        val chunks = listOf(
            NeutralStreamChunk.TextDelta("partial answer", choiceIndex = 2),
            NeutralStreamChunk.ToolCallDelta(0, null, "search", "{", choiceIndex = 2),
            NeutralStreamChunk.Completed("max_tokens", choiceIndex = 2),
            NeutralStreamChunk.Completed("stop", choiceIndex = 2)
        )
        val body = ResponseEncoder.encodeChunksToGeminiJsonResult(chunks).getOrThrow()
        assertTrue(body.contains("partial answer"))
        assertTrue(body.contains("\"finishReason\":\"MAX_TOKENS\""))
        assertFalse(body.contains("functionCall"))
        val encoder = ResponseEncoder.newStreamEncoder()
        val frames = chunks.flatMap(encoder::encode) + encoder.finish()
        assertNull(encoder.failureError)
        assertTrue(frames.any { it.contains("\"finishReason\":\"MAX_TOKENS\"") })
        assertFalse(frames.any { it.contains("functionCall") })
    }

    @Test
    fun explicitFailureCannotBeTurnedIntoSuccessByText() {
        val error = assertFailureInBothModes(
            listOf(NeutralStreamChunk.TextDelta("partial answer"), NeutralStreamChunk.Completed("failed")),
            "failed_upstream_response:"
        )
        assertEquals(422, error.statusCode)
    }

    @Test
    fun upstreamErrorKeepsSourceStatusAndCannotBecomeDeliverableText() {
        val original = NeutralStreamChunk.Error(
            "provider failure", 429, responseStarted = true, source = StreamErrorSource.UPSTREAM_RESPONSE
        )
        val chunks = listOf(NeutralStreamChunk.TextDelta("partial answer"), original)
        assertEquals(original, assertFailureInBothModes(chunks, "provider failure"))
        val body = ResponseEncoder.encodeChunksToGeminiJson(chunks, cloudCodeEnvelope = true)
        assertTrue(body.contains("\"code\":429"))
        assertFalse(body.contains("\"response\""))
    }

    @Test
    fun noIdNoArgumentsToolIsValidAndEmittedAtCandidateCompletion() {
        val chunks = listOf(
            NeutralStreamChunk.ToolCallDelta(0, null, "ping", ""),
            NeutralStreamChunk.Completed("tool_calls")
        )
        val body = ResponseEncoder.encodeChunksToGeminiJsonResult(chunks).getOrThrow()
        assertTrue(body.contains("\"name\":\"ping\",\"args\":{}"))
        assertFalse(body.contains("\"id\""))
        val encoder = ResponseEncoder.newStreamEncoder()
        assertTrue(encoder.encode(chunks.first()).isEmpty())
        val frames = encoder.encode(chunks.last())
        assertEquals(1, frames.size)
        assertTrue(frames.single().contains("\"args\":{}"))
        assertEquals(1, encoder.emittedToolCallCount)
        assertFalse(encoder.finish().any { it.contains("functionCall") })
    }

    @Test
    fun completedToolConflictsRemainAdapterErrorsInBothModes() {
        val chunks = listOf(
            NeutralStreamChunk.ToolCallDelta(0, "id", "search", "{}", isComplete = true),
            NeutralStreamChunk.ToolCallDelta(0, null, null, "{}")
        )
        val result = ResponseEncoder.encodeChunksToGeminiJsonResult(chunks)
        val error = assertIs<ResponseEncoder.ResponseValidationException>(result.exceptionOrNull()).error
        assertEquals(StreamErrorSource.STUDIO_ADAPTER, error.source)
        val encoder = ResponseEncoder.newStreamEncoder()
        assertEquals(1, encoder.encode(chunks.first()).size)
        assertTrue(encoder.encode(chunks.last()).any { it.contains("\"error\"") })
        assertEquals(error, encoder.failureError)
        assertEquals(1, encoder.emittedToolCallCount)
    }

    @Test
    fun completedToolsRemainDeliverableWhenLaterGenerationIsTruncated() {
        val chunks = listOf(
            NeutralStreamChunk.ToolCallDelta(0, null, "search", "{}", isComplete = true),
            NeutralStreamChunk.Completed("max_tokens"),
            NeutralStreamChunk.Completed("stop")
        )
        val body = ResponseEncoder.encodeChunksToGeminiJsonResult(chunks).getOrThrow()
        assertTrue(body.contains("functionCall"))
        assertTrue(body.contains("\"finishReason\":\"MAX_TOKENS\""))
        val encoder = ResponseEncoder.newStreamEncoder()
        val frames = chunks.flatMap(encoder::encode) + encoder.finish()
        assertNull(encoder.failureError)
        assertEquals(1, frames.count { it.contains("functionCall") })
        assertTrue(frames.any { it.contains("\"finishReason\":\"MAX_TOKENS\"") })
    }

    @Test
    fun finalUsageDoesNotCreateExtraCandidateInEitherMode() {
        val chunks = listOf(
            NeutralStreamChunk.TextDelta("answer", choiceIndex = 3),
            NeutralStreamChunk.Completed("stop", choiceIndex = 3),
            NeutralStreamChunk.Completed(null, NeutralUsage(outputTokens = 4))
        )
        val body = ResponseEncoder.encodeChunksToGeminiJsonResult(chunks).getOrThrow()
        assertFalse(body.contains("\"index\":0"))
        assertTrue(body.contains("\"candidatesTokenCount\":4"))
        val encoder = ResponseEncoder.newStreamEncoder()
        chunks.forEach { encoder.encode(it) }
        val frame = encoder.finish().first()
        assertFalse(frame.contains("\"index\":0"))
        assertTrue(frame.contains("\"index\":3"))
        assertTrue(frame.contains("\"candidatesTokenCount\":4"))
    }

    private fun assertFailureInBothModes(
        chunks: List<NeutralStreamChunk>,
        marker: String? = null,
        envelope: Boolean = false
    ): NeutralStreamChunk.Error {
        val result = ResponseEncoder.encodeChunksToGeminiJsonResult(chunks, cloudCodeEnvelope = envelope)
        val error = assertIs<ResponseEncoder.ResponseValidationException>(result.exceptionOrNull()).error
        marker?.let { assertTrue(error.message.startsWith(it), error.message) }
        val encoder = ResponseEncoder.newStreamEncoder(cloudCodeEnvelope = envelope)
        val frames = chunks.flatMap(encoder::encode) + encoder.finish()
        assertEquals(error, encoder.failureError)
        assertEquals(error.statusCode, encoder.failureStatusCode)
        assertEquals(error.message, encoder.failureMessage)
        assertTrue(frames.any { it.contains("\"error\"") })
        assertFalse(frames.any { it.contains("functionCall") })
        assertTrue(encoder.finish().isEmpty())
        assertTrue(encoder.encode(NeutralStreamChunk.TextDelta("late")).isEmpty())
        if (!envelope) assertEquals("data: [DONE]\n\n", frames.last())
        return error
    }
}
