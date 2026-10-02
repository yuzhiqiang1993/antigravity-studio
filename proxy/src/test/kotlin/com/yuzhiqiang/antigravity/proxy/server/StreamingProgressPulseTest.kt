package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.ObservedChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.async
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class StreamingProgressPulseTest {

    @Test
    fun realContentStartsModelTimingAndDeliversFrames() = runBlocking {
        val source = Channel<ObservedChunk>()
        val output = Channel<List<String>>(Channel.UNLIMITED)
        val frames = mutableListOf<String>()
        val firstTokens = mutableListOf<Long>()
        var now = 1_000L
        val attempt = async {
            streamProviderAttempt(
                source, ResponseEncoder.newStreamEncoder(), 1_000L, 60_000L,
                clockMs = { now },
                onFrames = { frames += it; output.send(it) },
                onFirstToken = { firstTokens += it }
            )
        }
        withTimeout(2.seconds) {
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
        }
    }

    @Test
    fun idleTimeoutFailsWithUpstreamTransportError() = runBlocking {
        withTimeout(5.seconds) {
            val source = Channel<ObservedChunk>()
            var now = 1_000L
            val attempt = async {
                streamProviderAttempt(
                    source, ResponseEncoder.newStreamEncoder(), 1_000L, 50L,
                    heartbeatIntervalMs = 10L,
                    clockMs = { now },
                    onHeartbeat = { now += 100L },
                    onFrames = { }
                )
            }
            val result = attempt.await()
            assertFalse(result.isSuccessful)
            assertFalse(result.completed)
            val error = result.error
            assertEquals(504, error?.statusCode)
            assertEquals(StreamErrorSource.UPSTREAM_TRANSPORT, error?.source)
        }
    }

    @Test
    fun metadataDoesNotTriggerFirstToken() = runBlocking {
        withTimeout(5.seconds) {
            val source = Channel<ObservedChunk>()
            val output = Channel<List<String>>(Channel.UNLIMITED)
            val firstTokens = mutableListOf<Long>()
            var now = 1_000L
            val attempt = async {
                streamProviderAttempt(
                    source, ResponseEncoder.newStreamEncoder(), 1_000L, 60_000L,
                    clockMs = { now },
                    onFrames = { output.send(it) },
                    onFirstToken = { firstTokens += it }
                )
            }
            now = 2_000L
            source.send(ObservedChunk(NeutralStreamChunk.ResponseMetadata("test-model"), 2000L))
            now = 5_000L
            source.send(ObservedChunk(NeutralStreamChunk.TextDelta("回答内容"), 5000L))
            assertTrue(output.receive().single().contains("回答内容"))
            source.send(ObservedChunk(NeutralStreamChunk.Completed(), 5000L))
            source.close()
            val result = attempt.await()
            assertTrue(result.isSuccessful)
            assertEquals(4_000L, result.firstTokenMs)
            assertEquals(listOf(4_000L), firstTokens)
        }
    }
}
