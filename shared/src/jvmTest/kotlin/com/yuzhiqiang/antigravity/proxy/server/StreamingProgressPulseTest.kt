package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder
import com.yuzhiqiang.antigravity.proxy.model.NeutralStreamChunk
import com.yuzhiqiang.antigravity.proxy.model.ObservedChunk
import com.yuzhiqiang.antigravity.proxy.model.NeutralUsage
import kotlinx.coroutines.async
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class StreamingProgressPulseTest {
    private val message = "[Studio] 正在等待模型响应…\n"

    @Test
    fun progressIsWrittenOnceWithoutStartingModelTiming() = runBlocking {
        val source = Channel<ObservedChunk>()
        val output = Channel<List<String>>(Channel.UNLIMITED)
        val frames = mutableListOf<String>()
        val firstTokens = mutableListOf<Long>()
        var now = 1_000L
        val attempt = async {
            streamProviderAttempt(
                source, ResponseEncoder.newStreamEncoder(), 1_000L, 60_000L,
                clockMs = { now }, progressMessage = message, progressDelayMs = 0L,
                onFrames = { frames += it; output.send(it) },
                onFirstToken = { firstTokens += it }
            )
        }
        withTimeout(2_000L) {
            assertTrue(output.receive().single().contains("\"thought\":true"))
            assertTrue(firstTokens.isEmpty())
            now = 6_000L
            source.send(ObservedChunk(NeutralStreamChunk.ResponseMetadata("test-model"), 1000L))
            now = 9_000L
            source.send(ObservedChunk(NeutralStreamChunk.TextDelta("正式回答"), 9000L))
            assertTrue(output.receive().single().contains("正式回答"))
            source.send(ObservedChunk(NeutralStreamChunk.Completed(), 1000L))
            source.close()
            val result = attempt.await()
            assertTrue(result.isSuccessful)
            assertTrue(result.committed)
            assertEquals(8_000L, result.firstTokenMs)
            assertEquals(8_000L, result.lastTokenMs)
            assertEquals(listOf(8_000L), firstTokens)
            assertEquals(1, frames.count { it.contains("正在等待模型响应") })
        }
    }

    @Test
    fun progressDoesNotMakeEmptyResponseSuccessfulOrRetryable() = runBlocking {
        val source = Channel<ObservedChunk>()
        val output = Channel<List<String>>(Channel.UNLIMITED)
        val frames = mutableListOf<String>()
        val attempt = async {
            streamProviderAttempt(
                source, ResponseEncoder.newStreamEncoder(), monotonicTimeMs(), 60_000L,
                progressMessage = message, progressDelayMs = 0L,
                onFrames = { frames += it; output.send(it) }
            )
        }
        withTimeout(2_000L) {
            output.receive()
            source.send(ObservedChunk(NeutralStreamChunk.Completed(), 1000L))
            source.close()
            val result = attempt.await()
            assertFalse(result.isSuccessful)
            assertTrue(result.committed)
            assertNull(result.firstTokenMs)
            assertNull(result.lastTokenMs)
            assertEquals(0, result.stallCount)
            val error = requireNotNull(result.error)
            assertTrue(ByokForwardHandler.isEmptyResponse(error))
            assertFalse(ByokForwardHandler.canRetryAttempt(error, result.committed, 1, 3, 0))
            assertTrue(frames.any { it.contains("\"error\"") })
            assertTrue(frames.any { it == "data: [DONE]\n\n" })
        }
    }

    @Test
    fun realContentDisablesProgressBeforeDeadline() = runBlocking {
        for (first in listOf(
            NeutralStreamChunk.TextDelta("正文"),
            NeutralStreamChunk.ReasoningDelta("真实思考"),
            NeutralStreamChunk.ToolCallDelta(0, "call", "lookup", "{}")
        )) {
            val source = Channel<ObservedChunk>()
            val frames = mutableListOf<String>()
            var now = 1_000L
            val attempt = async {
                streamProviderAttempt(
                    source, ResponseEncoder.newStreamEncoder(), 1_000L, 60_000L,
                    clockMs = { now }, progressMessage = message,
                    onFrames = { frames += it }
                )
            }
            withTimeout(2_000L) {
                source.send(ObservedChunk(first, 1000L))
                // 无缓冲 channel 的第二次 send 确认第一项已经消费。
                source.send(ObservedChunk(NeutralStreamChunk.ResponseMetadata("model"), 1000L))
                now = 9_000L
                source.send(ObservedChunk(NeutralStreamChunk.TextDelta("最终答案"), 1000L))
                source.send(ObservedChunk(NeutralStreamChunk.Completed(), 1000L))
                source.close()
                assertTrue(attempt.await().isSuccessful)
                assertFalse(frames.any { it.contains("正在等待模型响应") })
            }
        }
    }

    @Test
    fun metadataDoesNotResetProgressDeadline() = runBlocking {
        val source = Channel<ObservedChunk>()
        val output = Channel<List<String>>(Channel.UNLIMITED)
        var now = 1_000L
        val attempt = async {
            streamProviderAttempt(
                source, ResponseEncoder.newStreamEncoder(), 1_000L, 60_000L,
                clockMs = { now }, progressMessage = message,
                onFrames = { output.send(it) }
            )
        }
        withTimeout(2_000L) {
            source.send(ObservedChunk(NeutralStreamChunk.ResponseMetadata("before"), 1000L))
            source.send(ObservedChunk(NeutralStreamChunk.Completed(finishReason = null, usage = NeutralUsage(inputTokens = 3)), 1000L))
            now = 6_000L
            source.send(ObservedChunk(NeutralStreamChunk.ResponseMetadata("at-deadline"), 1000L))
            assertTrue(output.receive().single().contains("正在等待模型响应"))
            source.send(ObservedChunk(NeutralStreamChunk.TextDelta("答案"), 1000L))
            source.send(ObservedChunk(NeutralStreamChunk.Completed(), 1000L))
            source.close()
            assertTrue(attempt.await().isSuccessful)
        }
    }

    @Test
    fun progressDoesNotExtendIdleTimeout() = runBlocking {
        val source = Channel<ObservedChunk>()
        val frames = mutableListOf<String>()
        val result = withTimeout(2_000L) {
            streamProviderAttempt(
                source, ResponseEncoder.newStreamEncoder(), monotonicTimeMs(), 80L,
                progressMessage = message, progressDelayMs = 20L,
                onFrames = { frames += it }
            )
        }
        source.cancel()
        assertEquals(504, result.error?.statusCode)
        assertNull(result.firstTokenMs)
        assertEquals(1, frames.count { it.contains("正在等待模型响应") })
    }

    @Test
    fun queuedResultOrErrorWinsOverDueProgress() = runBlocking {
        for (prefixMetadata in listOf(false, true)) {
            for (payload in listOf(
                listOf(NeutralStreamChunk.TextDelta("就绪答案"), NeutralStreamChunk.Completed()),
                listOf(NeutralStreamChunk.Completed()),
                listOf(NeutralStreamChunk.Error("retryable", 502)),
                emptyList()
            )) {
                val source = Channel<ObservedChunk>(Channel.UNLIMITED)
                if (prefixMetadata) source.send(ObservedChunk(NeutralStreamChunk.ResponseMetadata("model"), 1000L))
                payload.forEach { source.send(ObservedChunk(it, 1000L)) }
                source.close()
                val frames = mutableListOf<String>()
                val result = streamProviderAttempt(
                    source, ResponseEncoder.newStreamEncoder(), 0L, 60_000L,
                    clockMs = { 6_000L }, progressMessage = message,
                    onFrames = { frames += it }
                )
                assertFalse(frames.any { it.contains("正在等待模型响应") })
                assertEquals(payload.firstOrNull() is NeutralStreamChunk.TextDelta, result.committed)
            }
        }
    }

    @Test
    fun cancellationStopsWithoutSendingMoreProgress() = runBlocking {
        val source = Channel<ObservedChunk>()
        val output = Channel<List<String>>(Channel.UNLIMITED)
        val attempt = async {
            streamProviderAttempt(
                source, ResponseEncoder.newStreamEncoder(), monotonicTimeMs(), 60_000L,
                progressMessage = message, progressDelayMs = 0L,
                onFrames = { output.send(it) }
            )
        }
        withTimeout(2_000L) {
            output.receive()
            attempt.cancel()
            attempt.join()
        }
        source.cancel()
        assertTrue(attempt.isCancelled)
        assertTrue(output.tryReceive().isFailure)
    }
}
