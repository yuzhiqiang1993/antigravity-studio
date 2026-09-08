package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder
import com.yuzhiqiang.antigravity.proxy.model.NeutralStreamChunk
import com.yuzhiqiang.antigravity.proxy.model.StreamErrorSource
import kotlinx.coroutines.async
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ByokStreamAttemptTest {

    @Test
    fun streamingAttemptEmitsFirstBusinessFrameBeforeCompletion() = runBlocking {
        val channel = Channel<NeutralStreamChunk>(Channel.UNLIMITED)
        val emitted = Channel<List<String>>(Channel.UNLIMITED)
        val attempt = async {
            streamProviderAttempt(
                channel = channel,
                encoder = ResponseEncoder.newStreamEncoder(),
                requestStartTimeMs = System.currentTimeMillis(),
                idleTimeoutMs = 1_000L,
                onFrames = { emitted.send(it) }
            )
        }

        channel.send(NeutralStreamChunk.TextDelta("first token"))
        val firstFrames = withTimeout(1_000L) { emitted.receive() }

        assertTrue(firstFrames.any { it.contains("first token") })
        assertFalse(attempt.isCompleted)

        channel.send(NeutralStreamChunk.Completed())
        channel.close()
        assertTrue(attempt.await().isSuccessful)
    }

    @Test
    fun streamingAttemptDoesNotTreatCandidateCompletionAsWholeStreamEnd() = runBlocking {
        val channel = Channel<NeutralStreamChunk>(Channel.UNLIMITED)
        val frames = mutableListOf<String>()
        val attempt = async {
            streamProviderAttempt(
                channel = channel,
                encoder = ResponseEncoder.newStreamEncoder(),
                requestStartTimeMs = System.currentTimeMillis(),
                idleTimeoutMs = 60_000L,
                heartbeatIntervalMs = 500L,
                onFrames = { frames += it }
            )
        }

        channel.send(NeutralStreamChunk.TextDelta("first", choiceIndex = 0))
        channel.send(NeutralStreamChunk.Completed(choiceIndex = 0))
        delay(60L)

        assertFalse(attempt.isCompleted)

        channel.send(NeutralStreamChunk.TextDelta("second", choiceIndex = 1))
        channel.send(NeutralStreamChunk.Completed(choiceIndex = 1))
        channel.close()
        assertTrue(attempt.await().isSuccessful)
        assertTrue(frames.any { it.contains("first") })
        assertTrue(frames.any { it.contains("second") })
    }

    @Test
    fun streamingAttemptTreatsIdleTimeoutAfterCandidateCompletionAsFailure() = runBlocking {
        val channel = Channel<NeutralStreamChunk>(Channel.UNLIMITED)
        channel.send(NeutralStreamChunk.Completed(choiceIndex = 0))

        val result = streamProviderAttempt(
            channel = channel,
            encoder = ResponseEncoder.newStreamEncoder(),
            requestStartTimeMs = System.currentTimeMillis(),
            idleTimeoutMs = 80L,
            heartbeatIntervalMs = 20L,
            onFrames = {}
        )
        channel.close()

        assertFalse(result.isSuccessful)
        assertFalse(result.completed)
        assertEquals(504, result.error?.statusCode)
        assertEquals(StreamErrorSource.UPSTREAM_TRANSPORT, result.error?.source)
    }

    @Test
    fun streamingAttemptEndsCurrentStreamWhenErrorFollowsCommittedOutput() = runBlocking {
        val channel = Channel<NeutralStreamChunk>(Channel.UNLIMITED)
        val frames = mutableListOf<String>()
        channel.send(NeutralStreamChunk.TextDelta("a".repeat(4_096)))
        channel.send(
            NeutralStreamChunk.Error(
                "stream error: stream disconnected before completion",
                502,
                source = StreamErrorSource.UPSTREAM_RESPONSE
            )
        )
        channel.close()

        val result = streamProviderAttempt(
            channel = channel,
            encoder = ResponseEncoder.newStreamEncoder(),
            requestStartTimeMs = 0L,
            idleTimeoutMs = 1_000L,
            onFrames = { frames += it }
        )

        assertFalse(result.isSuccessful)
        assertTrue(result.committed)
        assertEquals(StreamErrorSource.UPSTREAM_RESPONSE, result.error?.source)
        assertTrue(frames.any { it.contains("a".repeat(256)) })
        assertTrue(frames.any { it.contains("Studio 代理异常") })
    }

    @Test
    fun streamingAttemptWritesInStreamErrorWhenCommittedStreamClosesBeforeCompletion() = runBlocking {
        val channel = Channel<NeutralStreamChunk>(Channel.UNLIMITED)
        val frames = mutableListOf<String>()
        channel.send(NeutralStreamChunk.TextDelta("partial"))
        channel.close()

        val result = streamProviderAttempt(
            channel = channel,
            encoder = ResponseEncoder.newStreamEncoder(),
            requestStartTimeMs = 0L,
            idleTimeoutMs = 1_000L,
            onFrames = { frames += it }
        )

        assertFalse(result.isSuccessful)
        assertTrue(result.committed)
        assertEquals(StreamErrorSource.UPSTREAM_TRANSPORT, result.error?.source)
        assertTrue(frames.any { it.contains("partial") })
        assertTrue(frames.any { it.contains("Studio 代理异常") })
    }

    @Test
    fun streamingAttemptSucceedsOnlyAfterCompletionSignal() = runBlocking {
        val channel = Channel<NeutralStreamChunk>(Channel.UNLIMITED)
        val frames = mutableListOf<String>()
        channel.send(NeutralStreamChunk.TextDelta("complete answer"))
        channel.send(NeutralStreamChunk.Completed())
        channel.close()

        val result = streamProviderAttempt(
            channel = channel,
            encoder = ResponseEncoder.newStreamEncoder(),
            requestStartTimeMs = 0L,
            idleTimeoutMs = 1_000L,
            onFrames = { frames += it }
        )

        assertTrue(result.isSuccessful)
        assertTrue(result.completed)
        assertTrue(result.committed)
        assertEquals(null, result.error)
        assertTrue(frames.any { it.contains("complete answer") })
        assertTrue(frames.any { it == "data: [DONE]\n\n" })
    }

    @Test
    fun streamingAttemptTracksTimingAndChunkGapsAndStalls() = runBlocking {
        val channel = Channel<NeutralStreamChunk>(Channel.UNLIMITED)
        var simulatedTime = 1000L
        val frames = mutableListOf<String>()

        val attempt = async {
            streamProviderAttempt(
                channel = channel,
                encoder = ResponseEncoder.newStreamEncoder(),
                requestStartTimeMs = 1000L,
                idleTimeoutMs = 60_000L,
                clockMs = { simulatedTime },
                onFrames = { frames += it }
            )
        }

        // Chunk 1 at 1200ms (TTFT = 200ms)
        simulatedTime = 1200L
        channel.send(NeutralStreamChunk.TextDelta("hello "))
        delay(50L)

        // Chunk 2 at 1500ms (Gap = 300ms)
        simulatedTime = 1500L
        channel.send(NeutralStreamChunk.TextDelta("world "))
        delay(50L)

        // Chunk 3 at 3600ms (Gap = 2100ms >= 2000ms -> stallCount = 1)
        simulatedTime = 3600L
        channel.send(NeutralStreamChunk.TextDelta("done"))
        delay(50L)

        simulatedTime = 3700L
        channel.send(NeutralStreamChunk.Completed())
        channel.close()

        val result = attempt.await()
        assertTrue(result.isSuccessful)
        assertEquals(200L, result.firstByteMs)
        assertEquals(200L, result.firstTokenMs)
        assertEquals(2600L, result.lastTokenMs)
        assertEquals(2100L, result.maxChunkGapMs)
        assertEquals(1, result.stallCount)
        assertEquals(2100L, result.stallDurationMs)
    }

    @Test
    fun streamingAttemptStillReportsErrorArrivingAfterCompletionDuringDrain() = runBlocking {
        val channel = Channel<NeutralStreamChunk>(Channel.UNLIMITED)
        val frames = mutableListOf<String>()
        channel.send(NeutralStreamChunk.TextDelta("answer"))
        channel.send(NeutralStreamChunk.Completed())
        channel.send(NeutralStreamChunk.Error("late upstream failure", 502))
        channel.close()

        val result = streamProviderAttempt(
            channel = channel,
            encoder = ResponseEncoder.newStreamEncoder(),
            requestStartTimeMs = 0L,
            idleTimeoutMs = 1_000L,
            onFrames = { frames += it }
        )

        assertFalse(result.isSuccessful)
        assertTrue(result.committed)
        assertEquals("late upstream failure", result.error?.message)
        assertTrue(frames.any { it.contains("late upstream failure") })
    }

    @Test
    fun responseMetadataIsObservedWithoutCommittingAttempt() = runBlocking {
        val channel = Channel<NeutralStreamChunk>(Channel.UNLIMITED)
        val frames = mutableListOf<String>()
        channel.send(NeutralStreamChunk.ResponseMetadata("actual-model"))
        channel.send(NeutralStreamChunk.Error("retryable", 502))
        channel.close()

        val result = streamProviderAttempt(
            channel = channel,
            encoder = ResponseEncoder.newStreamEncoder(modelVersion = "requested-model"),
            requestStartTimeMs = 0L,
            idleTimeoutMs = 1_000L,
            onFrames = { frames += it }
        )

        assertEquals("actual-model", result.responseModelId)
        assertFalse(result.committed)
        assertTrue(frames.isEmpty())
    }

    @Test
    fun streamingAttemptKeepsToolOnlyFailureUncommittedForSafeRetry() = runBlocking {
        val channel = Channel<NeutralStreamChunk>(Channel.UNLIMITED)
        val frames = mutableListOf<String>()
        channel.send(
            NeutralStreamChunk.ToolCallDelta(
                index = 0,
                id = "call-1",
                name = "search",
                argsText = "{\"query\":",
            )
        )
        channel.send(NeutralStreamChunk.Error("stream disconnected", 502))
        channel.close()

        val result = streamProviderAttempt(
            channel = channel,
            encoder = ResponseEncoder.newStreamEncoder(),
            requestStartTimeMs = 0L,
            idleTimeoutMs = 1_000L,
            onFrames = { frames += it }
        )

        assertFalse(result.isSuccessful)
        assertFalse(result.committed)
        assertTrue(frames.isEmpty())
    }

    @Test
    fun toolOnlyResponseStartsTimingWhenCompleteToolFrameIsWritten() = runBlocking {
        val channel = Channel<NeutralStreamChunk>(Channel.UNLIMITED)
        channel.send(NeutralStreamChunk.ToolCallDelta(0, "call", "search", "{}"))
        channel.send(NeutralStreamChunk.Completed())
        channel.close()
        var now = 1000L
        val frames = mutableListOf<String>()
        val firstTokens = mutableListOf<Long>()
        val result = streamProviderAttempt(
            channel = channel,
            encoder = ResponseEncoder.newStreamEncoder(),
            requestStartTimeMs = 1000L,
            idleTimeoutMs = 1000L,
            clockMs = { now },
            onFrames = {
                frames += it
                now = 5000L
            },
            onFirstToken = { firstTokens += it }
        )
        assertTrue(result.isSuccessful)
        assertTrue(frames.any { it.contains("functionCall") })
        assertEquals(4000L, result.firstTokenMs)
        assertEquals(listOf(4000L), firstTokens)
    }

    @Test
    fun signatureAndEmptyPayloadsDoNotStartFirstToken() = runBlocking {
        assertFalse(isMeaningfulContentChunk(NeutralStreamChunk.TextDelta("")))
        assertFalse(isMeaningfulContentChunk(NeutralStreamChunk.InlineDataDelta("image/png", "")))
        assertFalse(isMeaningfulContentChunk(NeutralStreamChunk.ToolCallDelta(0, "id", null, "")))
        val channel = Channel<NeutralStreamChunk>(Channel.UNLIMITED)
        channel.send(NeutralStreamChunk.ReasoningDelta("", "signature"))
        channel.send(NeutralStreamChunk.TextDelta("answer"))
        channel.send(NeutralStreamChunk.Completed())
        channel.close()
        var now = 1000L
        val firstTokens = mutableListOf<Long>()
        val result = streamProviderAttempt(
            channel = channel,
            encoder = ResponseEncoder.newStreamEncoder(),
            requestStartTimeMs = 1000L,
            idleTimeoutMs = 1000L,
            clockMs = { now },
            onFrames = { now += 100L },
            onFirstToken = { firstTokens += it }
        )
        assertEquals(200L, result.firstTokenMs)
        assertEquals(listOf(200L), firstTokens)
    }
    @Test
    fun toolCompletionWritesBeforeEofAndLateErrorRemainsCommitted() = runBlocking {
        for (completeCandidate in listOf(false, true)) {
            val channel = Channel<NeutralStreamChunk>(Channel.UNLIMITED)
            val emitted = Channel<List<String>>(Channel.UNLIMITED)
            val firstTokens = mutableListOf<Long>()
            var now = 1000L
            val attempt = async {
                streamProviderAttempt(
                    channel, ResponseEncoder.newStreamEncoder(), 1000L, 60_000L,
                    clockMs = { now },
                    onFrames = { now = 2000L; emitted.send(it) },
                    onFirstToken = { firstTokens += it }
                )
            }
            channel.send(NeutralStreamChunk.ToolCallDelta(0, "id", "search", "{}"))
            channel.send(if (completeCandidate) NeutralStreamChunk.Completed("tool_calls") else
                NeutralStreamChunk.ToolCallDelta(0, null, null, "", isComplete = true))
            val first = withTimeout(2_000L) { emitted.receive() }
            assertTrue(first.single().contains("functionCall"))
            assertFalse(attempt.isCompleted)
            channel.send(NeutralStreamChunk.Error("late failure", 502))
            channel.close()
            val result = withTimeout(2_000L) { attempt.await() }
            assertTrue(result.committed)
            assertFalse(result.isSuccessful)
            assertEquals(1000L, result.firstTokenMs)
            assertEquals(1000L, result.lastTokenMs)
            assertEquals(listOf(1000L), firstTokens)
            assertTrue(emitted.receive().any { it.contains("late failure") })
        }
    }

    @Test
    fun encoderFailureBeforeCommitNeverWritesErrorFrames() = runBlocking {
        for (completeTool in listOf(false, true)) {
            val channel = Channel<NeutralStreamChunk>(Channel.UNLIMITED)
            val frames = mutableListOf<String>()
            channel.send(NeutralStreamChunk.ToolCallDelta(0, "id", "search", "{", isComplete = completeTool))
            channel.send(NeutralStreamChunk.Completed(finishReason = null))
            channel.close()
            val result = streamProviderAttempt(
                channel, ResponseEncoder.newStreamEncoder(), 0L, 1_000L,
                onFrames = { frames += it }
            )
            assertFalse(result.committed)
            assertEquals(502, result.error?.statusCode)
            assertEquals(StreamErrorSource.STUDIO_ADAPTER, result.error?.source)
            assertEquals(null, result.firstTokenMs)
            assertTrue(frames.isEmpty())
        }
    }

    @Test
    fun finishFallbackToolUpdatesLastTokenAfterText() = runBlocking {
        val channel = Channel<NeutralStreamChunk>(Channel.UNLIMITED)
        channel.send(NeutralStreamChunk.TextDelta("hello"))
        channel.send(NeutralStreamChunk.ToolCallDelta(0, "id", "search", "{}"))
        channel.send(NeutralStreamChunk.Completed(finishReason = null))
        channel.close()
        var now = 1000L
        val result = streamProviderAttempt(
            channel, ResponseEncoder.newStreamEncoder(), 1000L, 60_000L,
            clockMs = { now }, onFrames = { now += 100L }
        )
        assertTrue(result.isSuccessful)
        assertEquals(100L, result.firstTokenMs)
        assertEquals(200L, result.lastTokenMs)
    }

    @Test
    fun encoderConflictAfterToolWriteStaysCommittedWithoutDuplicateTool() = runBlocking {
        val channel = Channel<NeutralStreamChunk>(Channel.UNLIMITED)
        channel.send(NeutralStreamChunk.ToolCallDelta(0, "id", "search", "{}", isComplete = true))
        channel.send(NeutralStreamChunk.ToolCallDelta(0, null, null, "{}"))
        channel.close()
        val frames = mutableListOf<String>()
        val result = streamProviderAttempt(
            channel, ResponseEncoder.newStreamEncoder(), 0L, 1_000L,
            onFrames = { frames += it }
        )
        assertTrue(result.committed)
        assertFalse(result.isSuccessful)
        assertEquals(StreamErrorSource.STUDIO_ADAPTER, result.error?.source)
        assertEquals(1, frames.count { it.contains("functionCall") })
        assertTrue(frames.any { it.contains("\"error\"") })
    }

}
