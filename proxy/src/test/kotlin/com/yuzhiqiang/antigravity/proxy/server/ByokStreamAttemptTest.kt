package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.ObservedChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import com.yuzhiqiang.antigravity.proxy.tokenizer.StandardPerformanceTokenizer
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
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
    fun firstTextWaitsForAnswerDeliveryAfterReasoningAndTools() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        channel.send(ObservedChunk(NeutralStreamChunk.ReasoningDelta("thinking"), 1100L))
        channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(0, "tool", "search", "{}", isComplete = true), 1200L))
        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("answer"), 1300L))
        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta(" continued"), 1400L))
        channel.send(ObservedChunk(NeutralStreamChunk.Completed()))
        channel.close()
        var now = 2000L
        val firstText = mutableListOf<Long>()
        val result = streamProviderAttempt(
            channel, ResponseEncoder.newStreamEncoder(), 1000L, 60000L,
            clockMs = { now }, onFrames = { now += 100L }, onFirstText = { firstText += it }
        )
        assertTrue(result.isSuccessful)
        assertEquals(1100L, result.firstTokenMs)
        assertEquals(1300L, result.firstTextMs)
        assertEquals(listOf(1300L), firstText)
    }

    @Test
    fun noAnswerAndFailedAnswerWriteKeepFirstTextUnavailable() = runBlocking {
        for (failAnswer in listOf(false, true)) {
            val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
            channel.send(ObservedChunk(NeutralStreamChunk.TextDelta(""), 1050L))
            channel.send(ObservedChunk(NeutralStreamChunk.ReasoningDelta("", "signature"), 1070L))
            channel.send(ObservedChunk(NeutralStreamChunk.ReasoningDelta("thinking"), 1100L))
            if (failAnswer) channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("answer"), 1200L))
            channel.send(ObservedChunk(NeutralStreamChunk.Completed()))
            channel.close()
            val tracker = StreamTimingTracker(1000L)
            val published = mutableListOf<Long>()
            try {
                val result = streamProviderAttempt(
                    channel, ResponseEncoder.newStreamEncoder(), 1000L, 60000L,
                    clockMs = { 2000L }, timingTracker = tracker,
                    onFrames = { if (failAnswer && it.any { frame -> frame.contains("answer") }) error("write failed") },
                    onFirstText = { published += it }
                )
                assertFalse(failAnswer)
                assertEquals(null, result.firstTextMs)
            } catch (error: IllegalStateException) {
                assertTrue(failAnswer)
                assertEquals("write failed", error.message)
            }
            assertEquals(1000L, tracker.deliveredSnapshot().firstTokenMs)
            assertEquals(null, tracker.deliveredSnapshot().firstTextMs)
            assertTrue(published.isEmpty())
        }
    }

    @Test
    fun toolProgressSeparatesPreparationFromSuccessfulDeliveryForParallelCalls() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(0, "first", "run_command", "{")))
        channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(1, "second", "run_command", "{}", isComplete = true)))
        channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(0, null, null, "}", isComplete = true)))
        channel.send(ObservedChunk(NeutralStreamChunk.Error("late error", 502)))
        channel.close()
        val events = mutableListOf<String>()
        val delivered = mutableListOf<ResponseEncoder.EncodedToolContent>()
        val result = streamProviderAttempt(
            channel, ResponseEncoder.newStreamEncoder(), 0L, 60_000L,
            onFrames = { events += "write" },
            onToolPrepared = { events += "prepare:${it.index}" },
            onToolsDelivered = { batch ->
                assertEquals("write", events.last())
                delivered += batch
                events += "deliver:${batch.single().index}"
            }
        )
        assertEquals(listOf("prepare:0", "prepare:1", "write", "deliver:1",
            "prepare:0", "write", "deliver:0", "write"), events)
        assertEquals(listOf("second", "first"), delivered.map { it.id })
        assertEquals(listOf("run_command", "run_command"), delivered.map { it.name })
        assertTrue(result.committed)
        assertFalse(result.isSuccessful)
    }

    @Test
    fun partialArgumentsInvalidArgumentsAndFailedWritesNeverReportDelivery() = runBlocking {
        for (scenario in listOf("partial", "invalid", "write_failure")) {
            val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
            channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(0, "id", "run_command",
                if (scenario == "write_failure") "{}" else "{", isComplete = scenario != "partial")))
            channel.send(ObservedChunk(NeutralStreamChunk.Error("upstream error", 502)))
            channel.close()
            val delivered = mutableListOf<ResponseEncoder.EncodedToolContent>()
            try {
                val result = streamProviderAttempt(
                    channel, ResponseEncoder.newStreamEncoder(), 0L, 60_000L,
                    onFrames = { error("downstream closed") },
                    onToolsDelivered = { delivered += it }
                )
                assertFalse(result.committed)
                assertFalse(result.isSuccessful)
            } catch (error: IllegalStateException) {
                assertEquals("write_failure", scenario)
                assertEquals("downstream closed", error.message)
            }
            assertTrue(delivered.isEmpty(), scenario)
        }
    }

    @Test
    fun sameUpstreamEventPartsAreDeliveredAndMeasuredAsOneBatch() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        channel.send(ObservedChunk(
            NeutralStreamChunk.TextDelta("hello"),
            observedAtMs = 1_100L,
            eventId = 7L,
            isLastInEvent = false
        ))
        channel.send(ObservedChunk(
            NeutralStreamChunk.TextDelta(" world"),
            observedAtMs = 1_100L,
            eventId = 7L,
            isLastInEvent = true
        ))
        channel.send(ObservedChunk(NeutralStreamChunk.Completed()))
        channel.close()
        var now = 2_000L
        val writes = mutableListOf<List<String>>()

        val result = streamProviderAttempt(
            channel = channel,
            encoder = ResponseEncoder.newStreamEncoder(),
            requestStartTimeMs = 1_000L,
            idleTimeoutMs = 60_000L,
            clockMs = { now },
            onFrames = { frames ->
                writes += frames
                now += 500L
            }
        )

        assertTrue(result.isSuccessful)
        assertEquals(2, writes.size) // 一个正文批次 + 一个结束批次
        assertEquals(1_500L, result.firstTokenMs)
        assertEquals(1_500L, result.lastTokenMs)
        assertEquals(1, result.meaningfulEventCount)
        assertEquals(
            StandardPerformanceTokenizer.countTokens("hello world"),
            result.firstChunkText?.countTokens()
        )
        assertEquals(result.firstChunkText?.countTokens(), result.performanceText?.countTokens())
    }

    @Test
    fun streamingAttemptEmitsFirstBusinessFrameBeforeCompletion() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        val emitted = Channel<List<String>>(Channel.UNLIMITED)
        val attempt = async {
            streamProviderAttempt(
                channel = channel,
                encoder = ResponseEncoder.newStreamEncoder(),
                requestStartTimeMs = monotonicTimeMs(),
                idleTimeoutMs = 1_000L,
                onFrames = { emitted.send(it) }
            )
        }

        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("first token"), 1000L))
        val firstFrames = withTimeout(1.seconds) { emitted.receive() }

        assertTrue(firstFrames.any { it.contains("first token") })
        assertFalse(attempt.isCompleted)

        channel.send(ObservedChunk(NeutralStreamChunk.Completed(), 1000L))
        channel.close()
        assertTrue(attempt.await().isSuccessful)
    }

    @Test
    fun streamingAttemptDoesNotTreatCandidateCompletionAsWholeStreamEnd() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        val frames = mutableListOf<String>()
        val attempt = async {
            streamProviderAttempt(
                channel = channel,
                encoder = ResponseEncoder.newStreamEncoder(),
                requestStartTimeMs = monotonicTimeMs(),
                idleTimeoutMs = 60_000L,
                heartbeatIntervalMs = 500L,
                onFrames = { frames += it }
            )
        }

        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("first", choiceIndex = 0), 1000L))
        channel.send(ObservedChunk(NeutralStreamChunk.Completed(choiceIndex = 0), 1000L))
        delay(60.milliseconds)

        assertFalse(attempt.isCompleted)

        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("second", choiceIndex = 1), 1000L))
        channel.send(ObservedChunk(NeutralStreamChunk.Completed(choiceIndex = 1), 1000L))
        channel.close()
        assertTrue(attempt.await().isSuccessful)
        assertTrue(frames.any { it.contains("first") })
        assertTrue(frames.any { it.contains("second") })
    }

    @Test
    fun streamingAttemptTreatsIdleTimeoutAfterCandidateCompletionAsFailure() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        channel.send(ObservedChunk(NeutralStreamChunk.Completed(choiceIndex = 0), 1000L))

        val result = streamProviderAttempt(
            channel = channel,
            encoder = ResponseEncoder.newStreamEncoder(),
            requestStartTimeMs = monotonicTimeMs(),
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
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        val frames = mutableListOf<String>()
        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("a".repeat(4_096)), 1000L))
        channel.send(ObservedChunk(
            NeutralStreamChunk.Error(
                "stream error: stream disconnected before completion",
                502,
                source = StreamErrorSource.UPSTREAM_RESPONSE
            )
        , 1000L))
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
        assertTrue(frames.any { it.contains("上游返回错误") })
    }

    @Test
    fun streamingAttemptWritesInStreamErrorWhenCommittedStreamClosesBeforeCompletion() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        val frames = mutableListOf<String>()
        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("partial"), 1000L))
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
        assertTrue(frames.any { it.contains("上游连接异常") })
    }

    @Test
    fun streamingAttemptSucceedsOnlyAfterCompletionSignal() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        val frames = mutableListOf<String>()
        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("complete answer"), 1000L))
        channel.send(ObservedChunk(NeutralStreamChunk.Completed(), 1000L))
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
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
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
        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("hello "), 1200L))
        delay(50.milliseconds)

        // Chunk 2 at 1500ms (Gap = 300ms)
        simulatedTime = 1500L
        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("world "), 1500L))
        delay(50.milliseconds)

        // Chunk 3 at 3600ms (Gap = 2100ms >= 2000ms -> stallCount = 1)
        simulatedTime = 3600L
        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("done"), 3600L))
        delay(50.milliseconds)

        simulatedTime = 3700L
        channel.send(ObservedChunk(NeutralStreamChunk.Completed(), 1000L))
        channel.close()

        val result = attempt.await()
        assertTrue(result.isSuccessful)
        assertEquals(200L, result.firstTokenMs)
        assertEquals(2600L, result.lastTokenMs)
        assertEquals(2100L, result.maxChunkGapMs)
        assertEquals(1, result.stallCount)
        assertEquals(2100L, result.stallDurationMs)
    }

    @Test
    fun streamingAttemptStillReportsErrorArrivingAfterCompletionDuringDrain() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        val frames = mutableListOf<String>()
        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("answer"), 1000L))
        channel.send(ObservedChunk(NeutralStreamChunk.Completed(), 1000L))
        channel.send(ObservedChunk(NeutralStreamChunk.Error("late upstream failure", 502), 1000L))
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
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        val frames = mutableListOf<String>()
        channel.send(ObservedChunk(NeutralStreamChunk.ResponseMetadata("actual-model"), 1000L))
        channel.send(ObservedChunk(NeutralStreamChunk.Error("retryable", 502), 1000L))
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
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        val frames = mutableListOf<String>()
        channel.send(ObservedChunk(
            NeutralStreamChunk.ToolCallDelta(
                index = 0,
                id = "call-1",
                name = "search",
                argsText = "{\"query\":",
            )
        , 1000L))
        channel.send(ObservedChunk(NeutralStreamChunk.Error("stream disconnected", 502), 1000L))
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
    fun toolOnlyResponseMeasuresFirstTokenAfterDelayedWrite() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(0, "call", "search", "{}"), 1000L))
        channel.send(ObservedChunk(NeutralStreamChunk.Completed(), 1000L))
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
        assertEquals(null, result.firstTextMs)
        assertEquals(4000L, result.lastTokenMs)
        assertEquals(listOf(4000L), firstTokens)
    }

    @Test
    fun signatureAndEmptyPayloadsDoNotStartFirstToken() = runBlocking {
        assertFalse(isMeaningfulContentChunk(NeutralStreamChunk.TextDelta("")))
        assertFalse(isMeaningfulContentChunk(NeutralStreamChunk.InlineDataDelta("image/png", "")))
        assertFalse(isMeaningfulContentChunk(NeutralStreamChunk.ToolCallDelta(0, "id", null, "")))
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        channel.send(ObservedChunk(NeutralStreamChunk.ReasoningDelta("", "signature"), 1000L))
        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("answer"), 1000L))
        channel.send(ObservedChunk(NeutralStreamChunk.Completed(), 1000L))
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
            val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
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
            channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(0, "id", "search", "{}"), 1000L))
            channel.send(ObservedChunk(if (completeCandidate) NeutralStreamChunk.Completed("tool_calls") else
                NeutralStreamChunk.ToolCallDelta(0, null, null, "", isComplete = true), 1000L))
            val first = withTimeout(2.seconds) { emitted.receive() }
            assertTrue(first.single().contains("functionCall"))
            assertFalse(attempt.isCompleted)
            channel.send(ObservedChunk(NeutralStreamChunk.Error("late failure", 502), 1000L))
            channel.close()
            val result = withTimeout(2.seconds) { attempt.await() }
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
            val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
            val frames = mutableListOf<String>()
            channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(0, "id", "search", "{", isComplete = completeTool), 1000L))
            channel.send(ObservedChunk(NeutralStreamChunk.Completed(finishReason = null), 1000L))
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
    fun finishFallbackToolUpdatesLastDeliveryWithoutInventingObservation() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("hello"), 1000L))
        channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(0, "id", "search", "{}"), 1000L))
        channel.send(ObservedChunk(NeutralStreamChunk.Completed(finishReason = null), 1000L))
        channel.close()
        var now = 1000L
        val result = streamProviderAttempt(
            channel, ResponseEncoder.newStreamEncoder(), 1000L, 60_000L,
            clockMs = { now }, onFrames = { now += 100L }
        )
        assertTrue(result.isSuccessful)
        assertEquals(100L, result.firstTokenMs)
        assertEquals(200L, result.lastTokenMs)
        assertEquals(2, result.meaningfulEventCount)
    }

    @Test
    fun encoderConflictAfterToolWriteStaysCommittedWithoutDuplicateTool() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(0, "id", "search", "{}", isComplete = true), 1000L))
        channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(0, null, null, "{}"), 1000L))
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


    @Test
    fun bufferedSameFrameChunksMeasureEachSuccessfulDelivery() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("text"), 1200L))
        channel.send(ObservedChunk(NeutralStreamChunk.ReasoningDelta("thought"), 1200L))
        channel.send(ObservedChunk(NeutralStreamChunk.Completed()))
        channel.close()
        var now = 9000L // 模拟信封早已进入缓冲，消费发生得更晚。
        val result = streamProviderAttempt(
            channel, ResponseEncoder.newStreamEncoder(), 1000L, 60_000L,
            clockMs = { now }, onFrames = { now += 5000L }
        )
        assertTrue(result.isSuccessful)
        assertEquals(13_000L, result.firstTokenMs)
        assertEquals(18_000L, result.lastTokenMs)
        assertEquals(0L, result.maxChunkGapMs)
        assertEquals(0, result.stallCount)
    }

    @Test
    fun synthesizedContentAndCompletionNeverInventUpstreamTime() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("local")))
        channel.send(ObservedChunk(NeutralStreamChunk.Completed()))
        channel.close()
        val published = mutableListOf<Long>()
        val result = streamProviderAttempt(
            channel, ResponseEncoder.newStreamEncoder(), 1000L, 60_000L,
            clockMs = { 9000L }, onFrames = {}, onFirstToken = { published += it }
        )
        assertTrue(result.isSuccessful)
        assertEquals(null, result.firstTokenMs)
        assertEquals(null, result.lastTokenMs)
        assertTrue(published.isEmpty())
    }

    @Test
    fun failedUncommittedAttemptDoesNotPublishOrPolluteSuccessfulRetry() = runBlocking {
        val failed = Channel<ObservedChunk>(Channel.UNLIMITED)
        failed.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(0, "id", "search", "{"), 1100L))
        failed.send(ObservedChunk(NeutralStreamChunk.Error("retry", 502)))
        failed.close()
        val published = mutableListOf<Long>()
        val failure = streamProviderAttempt(
            failed, ResponseEncoder.newStreamEncoder(), 1000L, 60_000L,
            clockMs = { 2000L }, onFrames = {}, onFirstToken = { published += it }
        )
        assertFalse(failure.committed)
        assertEquals(null, failure.firstTokenMs)
        assertTrue(published.isEmpty())
        val success = Channel<ObservedChunk>(Channel.UNLIMITED)
        success.send(ObservedChunk(NeutralStreamChunk.TextDelta("answer"), 4000L))
        success.send(ObservedChunk(NeutralStreamChunk.Completed()))
        success.close()
        val result = streamProviderAttempt(
            success, ResponseEncoder.newStreamEncoder(), 1000L, 60_000L,
            clockMs = { 5000L }, onFrames = {}, onFirstToken = { published += it }
        )
        assertTrue(result.isSuccessful)
        assertEquals(4000L, result.firstTokenMs)
        assertEquals(4000L, result.firstTextMs)
        assertEquals(listOf(4000L), published)
    }

    @Test
    fun failedDownstreamWriteDoesNotPublishCandidateFirstToken() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("answer"), 1200L))
        channel.close()
        val tracker = StreamTimingTracker(1000L)
        val published = mutableListOf<Long>()
        kotlin.test.assertFailsWith<IllegalStateException> {
            streamProviderAttempt(
                channel, ResponseEncoder.newStreamEncoder(), 1000L, 60_000L,
                clockMs = { 9000L }, timingTracker = tracker,
                onFrames = { error("downstream closed") }, onFirstToken = { published += it }
            )
        }
        assertTrue(published.isEmpty())
        // 失败诊断仍保留实际读到内容的时间，不能重造为失败发生时刻。
        assertEquals(200L, tracker.snapshot().firstTokenMs)
        assertEquals(null, tracker.deliveredSnapshot().firstTokenMs)
    }

    @Test
    fun firstDeliveredToolBatchCountsAllArgumentsAndToolNameOnlyOnce() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(0, "id", "search", "{\"query\":"), 1100L))
        channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(0, "id", "search", "\"hello\"}"), 1200L))
        channel.send(ObservedChunk(NeutralStreamChunk.Completed("tool_calls"), 1300L))
        channel.close()
        var now = 2000L
        val result = streamProviderAttempt(
            channel, ResponseEncoder.newStreamEncoder(), 1000L, 60_000L,
            clockMs = { now }, onFrames = { now += 100L }
        )

        assertTrue(result.isSuccessful)
        val expectedTokens = StandardPerformanceTokenizer.countTokens("search:{\"query\":\"hello\"}")
        assertEquals(expectedTokens, result.performanceText?.countTokens())
        assertEquals(expectedTokens, result.firstChunkText?.countTokens())
        assertEquals(1100L, result.firstTokenMs)
        assertEquals(1100L, result.lastTokenMs)
    }

    @Test
    fun separatelyDeliveredChunksFromOneUpstreamEventHaveSeparateFirstBatches() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("first words"), 1100L, 1L))
        channel.send(ObservedChunk(NeutralStreamChunk.ReasoningDelta(" later reasoning"), 1100L, 1L))
        channel.send(ObservedChunk(NeutralStreamChunk.Completed()))
        channel.close()
        var now = 2000L
        val result = streamProviderAttempt(
            channel, ResponseEncoder.newStreamEncoder(), 1000L, 60_000L,
            clockMs = { now }, onFrames = { now += 100L }
        )

        assertTrue(result.isSuccessful)
        assertEquals(StandardPerformanceTokenizer.countTokens("first words"), result.firstChunkText?.countTokens())
        assertEquals(StandardPerformanceTokenizer.countTokens("first words later reasoning"), result.performanceText?.countTokens())
        assertEquals(1100L, result.firstTokenMs)
        assertEquals(1200L, result.lastTokenMs)
    }

    @Test
    fun bufferedToolArgumentsAreExcludedFromEarlierDeliveredTextBatch() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(0, "id", "search", "{\"query\":"), 1100L))
        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("Let me check."), 1200L))
        channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(0, null, null, "\"hello\"}", isComplete = true), 1300L))
        channel.send(ObservedChunk(NeutralStreamChunk.Completed("tool_calls")))
        channel.close()
        var now = 2000L
        val frames = mutableListOf<String>()
        val result = streamProviderAttempt(
            channel, ResponseEncoder.newStreamEncoder(), 1000L, 60_000L,
            clockMs = { now }, onFrames = { frames += it; now += 100L }
        )

        assertTrue(result.isSuccessful)
        assertTrue(frames.first().contains("Let me check."))
        assertFalse(frames.first().contains("functionCall"))
        assertEquals(StandardPerformanceTokenizer.countTokens("Let me check."), result.firstChunkText?.countTokens())
        assertEquals(
            StandardPerformanceTokenizer.countTokens("Let me check.search:{\"query\":\"hello\"}"),
            result.performanceText?.countTokens()
        )
        assertEquals(1100L, result.firstTokenMs)
        assertEquals(1200L, result.lastTokenMs)
    }

    @Test
    fun firstDeliveredToolBatchExcludesAnotherStillBufferedTool() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(0, "first", "search", "{"), 1100L))
        channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(1, "second", "retrieve_weather", "{"), 1200L))
        channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(0, null, null, "}", isComplete = true), 1300L))
        channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(1, null, null, "}", isComplete = true), 1400L))
        channel.send(ObservedChunk(NeutralStreamChunk.Completed("tool_calls")))
        channel.close()
        var now = 2000L
        val frames = mutableListOf<String>()
        val result = streamProviderAttempt(
            channel, ResponseEncoder.newStreamEncoder(), 1000L, 60_000L,
            clockMs = { now }, onFrames = { frames += it; now += 100L }
        )

        assertTrue(result.isSuccessful)
        assertTrue(frames.first().contains("search"))
        assertFalse(frames.first().contains("retrieve_weather"))
        assertEquals(StandardPerformanceTokenizer.countTokens("search:{}"), result.firstChunkText?.countTokens())
        assertEquals(StandardPerformanceTokenizer.countTokens("search:{}retrieve_weather:{}"), result.performanceText?.countTokens())
        assertEquals(1100L, result.firstTokenMs)
        assertEquals(1200L, result.lastTokenMs)
    }

    @Test
    fun deliveredToolTokensUseCompactArgumentsIncludingEmptyObject() = runBlocking {
        val argumentCases = listOf(
            "{\n  \"query\" : \"hello\",\n  \"count\" : 2\n}" to "{\"query\":\"hello\",\"count\":2}",
            "" to "{}"
        )
        for ((rawArguments, compactArguments) in argumentCases) {
            val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
            channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(0, "id", "search", rawArguments, isComplete = true), 1100L))
            channel.send(ObservedChunk(NeutralStreamChunk.Completed("tool_calls")))
            channel.close()
            val frames = mutableListOf<String>()
            val result = streamProviderAttempt(
                channel, ResponseEncoder.newStreamEncoder(), 1000L, 60_000L,
                clockMs = { 2000L }, onFrames = { frames += it }
            )

            assertTrue(result.isSuccessful)
            assertTrue(frames.first().contains("\"args\":$compactArguments"))
            val expectedTokens = StandardPerformanceTokenizer.countTokens("search:$compactArguments")
            assertEquals(expectedTokens, result.performanceText?.countTokens())
            assertEquals(expectedTokens, result.firstChunkText?.countTokens())
        }
    }

    @Test
    fun laterBufferedToolDeliveryMovesLastTokenWithoutNewContentObservation() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(0, "id", "search", "{}"), 1100L))
        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("Checking now."), 1200L))
        // 结束帧只释放已缓存工具，不携带新的有效内容观测。
        channel.send(ObservedChunk(NeutralStreamChunk.Completed("tool_calls"), 1300L))
        channel.close()
        var now = 2000L
        val result = streamProviderAttempt(
            channel, ResponseEncoder.newStreamEncoder(), 1000L, 60_000L,
            clockMs = { now }, onFrames = { now += 100L }
        )

        assertTrue(result.isSuccessful)
        assertEquals(1100L, result.firstTokenMs)
        assertEquals(1200L, result.lastTokenMs)
        assertEquals(2, result.meaningfulEventCount)
        assertEquals(StandardPerformanceTokenizer.countTokens("Checking now."), result.firstChunkText?.countTokens())
        assertEquals(StandardPerformanceTokenizer.countTokens("Checking now.search:{}"), result.performanceText?.countTokens())
    }

    @Test
    fun metadataDeliveryDoesNotMoveContentTimeOrCreateContentSamples() {
        val tracker = StreamTimingTracker(1000L)
        tracker.recordDelivery(1500L)
        assertEquals(null, tracker.deliveredSnapshot().firstTokenMs)

        tracker.recordMeaningfulContent(1100L)
        tracker.recordDelivery(2000L)
        tracker.recordDelivery(9000L)
        assertEquals(1000L, tracker.deliveredSnapshot().firstTokenMs)
        assertEquals(1000L, tracker.deliveredSnapshot().lastTokenMs)
        assertEquals(1, tracker.deliveredSnapshot().meaningfulEventCount)
    }

    @Test
    fun streamingAttemptNotifiesOnToolCallInFlight() = runBlocking {
        val channel = Channel<ObservedChunk>(Channel.UNLIMITED)
        val frames = mutableListOf<String>()
        val notifiedToolCalls = mutableListOf<String>()

        channel.send(ObservedChunk(NeutralStreamChunk.TextDelta("Let me check files..."), 1100L))
        channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(index = 0, id = "call_1", name = "grep_search", argsText = "{\"query\":"), 1200L))
        channel.send(ObservedChunk(NeutralStreamChunk.ToolCallDelta(index = 0, id = "call_1", name = "grep_search", argsText = "\"error\"}", isComplete = true), 1250L))
        channel.send(ObservedChunk(NeutralStreamChunk.Completed(finishReason = "tool_calls"), 1300L))
        channel.close()

        val result = streamProviderAttempt(
            channel = channel,
            encoder = ResponseEncoder.newStreamEncoder(),
            requestStartTimeMs = 1000L,
            idleTimeoutMs = 60_000L,
            onFrames = { frames += it },
            onToolCall = { notifiedToolCalls += it }
        )

        assertTrue(result.isSuccessful)
        assertEquals("grep_search", result.toolCallName)
        assertEquals(listOf("grep_search"), notifiedToolCalls)
    }
}

