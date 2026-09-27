package com.yuzhiqiang.antigravity.proxy.adapters

import io.ktor.utils.io.ByteReadChannel
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.async
import io.ktor.utils.io.writeStringUtf8
import kotlin.test.Test
import kotlin.test.assertEquals

class ProviderSseReaderTest {

    @Test
    fun sseReaderSupportsCommentsCrlfAndMultilineData() = runBlocking {
        val channel = ByteReadChannel(
            ":keep-alive\r\nevent:message\r\ndata: {\"text\":\r\ndata: \"ok\"}\r\n\r\n"
        )
        assertEquals("{\"text\":\n\"ok\"}", ProviderAdapter.readSseDataEvent(channel).getOrThrow())
    }

    @Test
    fun sseReaderSkipsEmptyDataHeartbeatBeforeJsonEvent() = runBlocking {
        val channel = ByteReadChannel(
            "event: ping\ndata:\n\n:keep-alive\ndata: {\"type\":\"message_stop\"}\n\n"
        )

        assertEquals(
            "{\"type\":\"message_stop\"}",
            ProviderAdapter.readSseDataEvent(channel).getOrThrow()
        )
    }

    @Test
    fun observedFrameSamplesOnceBeforeParsingAllChunks() = runBlocking {
        val data = """{"choices":[{"index":0,"delta":{"content":"answer","reasoning_content":"thought"},"finish_reason":null}]}"""
        val channel = ByteReadChannel("data: $data\n\n")
        var samples = 0
        val event = requireNotNull(ProviderAdapter.readObservedSseDataEvent(channel) {
            samples++
            123L
        }.getOrThrow())
        val chunks = OpenAiChatCompletionsCodec
            .parseChunk(event.data).getOrThrow()
            .map { com.yuzhiqiang.antigravity.domain.model.proxy.ObservedChunk(it, event.observedAtMs) }
        kotlin.test.assertTrue(chunks.size >= 2)
        assertEquals(1, samples)
        assertEquals(setOf(123L), chunks.map { it.observedAtMs }.toSet())
        assertEquals(null, ProviderAdapter.readObservedSseDataEvent(channel) { samples++; 999L }.getOrThrow())
        assertEquals(1, samples)
    }

    @Test
    fun observationWaitsForCompleteMultilineFrame() = runBlocking {
        val channel = io.ktor.utils.io.ByteChannel(autoFlush = true)
        var now = 10L
        var samples = 0
        val reading = async {
            ProviderAdapter.readObservedSseDataEvent(channel) { samples++; now }.getOrThrow()
        }
        channel.writeStringUtf8("data: {\n")
        kotlinx.coroutines.yield()
        assertEquals(0, samples)
        now = 20L
        channel.writeStringUtf8("data: \"value\": 1}\n\n")
        val event = requireNotNull(reading.await())
        assertEquals(20L, event.observedAtMs)
        assertEquals(1, samples)
        channel.close()
    }

    @Test
    fun upstreamErrorFrameRetainsItsOriginalObservation() = runBlocking {
        val channel = ByteReadChannel("data: {\"error\":{\"message\":\"overloaded\",\"type\":\"server_error\"}}\n\n")
        val event = requireNotNull(ProviderAdapter.readObservedSseDataEvent(channel) { 321L }.getOrThrow())
        val chunks = OpenAiChatCompletionsCodec.parseChunk(event.data).getOrThrow()
            .map { com.yuzhiqiang.antigravity.domain.model.proxy.ObservedChunk(it, event.observedAtMs) }
        kotlin.test.assertTrue(chunks.any { it.chunk is com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk.Error })
        assertEquals(setOf(321L), chunks.map { it.observedAtMs }.toSet())
    }
}
