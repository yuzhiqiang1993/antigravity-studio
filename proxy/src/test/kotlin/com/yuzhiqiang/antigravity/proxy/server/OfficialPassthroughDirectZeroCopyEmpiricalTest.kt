package com.yuzhiqiang.antigravity.proxy.server

import io.ktor.client.HttpClient
import io.ktor.client.call.body
import io.ktor.client.engine.cio.CIO as ClientCIO
import io.ktor.client.request.prepareGet
import io.ktor.http.ContentType
import io.ktor.http.HttpStatusCode
import io.ktor.server.cio.CIO as ServerCIO
import io.ktor.server.engine.embeddedServer
import io.ktor.server.response.respondBytesWriter
import io.ktor.server.response.respondTextWriter
import io.ktor.server.routing.get
import io.ktor.server.routing.routing
import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.readAvailable
import io.ktor.utils.io.readUTF8Line
import io.ktor.utils.io.writeFully
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class OfficialPassthroughDirectZeroCopyEmpiricalTest {

    @Test
    fun testDirectPassthroughFlushesChunksIncrementallyWithoutHanging() = runBlocking {
        val earlyEvents = listOf(
            """{"candidates":[{"content":{"parts":[{"text":"chunk-1"}]}}]}""",
            """{"candidates":[{"content":{"parts":[{"text":"chunk-2"}]}}]}"""
        )
        val tail = """{"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":5,"totalTokenCount":10}}"""

        val releases = earlyEvents.map { CompletableDeferred<Unit>() }
        val upstreamFinished = CompletableDeferred<Unit>()
        val forwardingFinished = CompletableDeferred<Unit>()
        val client = HttpClient(ClientCIO)

        val upstream = embeddedServer(ServerCIO, host = "127.0.0.1", port = 0) {
            routing {
                get("/upstream") {
                    call.respondTextWriter(ContentType.Text.EventStream) {
                        earlyEvents.forEachIndexed { index, event ->
                            write("data: $event\n\n")
                            flush()
                            releases[index].await()
                        }
                        write("data: $tail\n\ndata: [DONE]\n\n")
                        flush()
                    }
                    upstreamFinished.complete(Unit)
                }
            }
        }

        try {
            upstream.start(wait = false)
            val upstreamPort = upstream.engine.resolvedConnectors().single().port

            val studio = embeddedServer(ServerCIO, host = "127.0.0.1", port = 0) {
                routing {
                    get("/studio") {
                        try {
                            client.prepareGet("http://127.0.0.1:$upstreamPort/upstream").execute { response ->
                                val result = OfficialPassthroughResponseHandler { 0 }.handle(
                                    call = call,
                                    path = "/v1/models/local:streamGenerateContent",
                                    modelId = "local",
                                    timing = RequestTiming(),
                                    logId = null,
                                    isDebug = false,
                                    isStreaming = true,
                                    attempt = 1,
                                    canRetryStatus = false,
                                    onResponseStarted = {},
                                    response = response
                                )
                                assertEquals(200, result.status)
                                assertFalse(result.retryNeeded)
                            }
                            forwardingFinished.complete(Unit)
                        } catch (error: Throwable) {
                            forwardingFinished.completeExceptionally(error)
                            throw error
                        }
                    }
                }
            }

            try {
                studio.start(wait = false)
                val studioPort = studio.engine.resolvedConnectors().single().port

                withTimeout(15.seconds) {
                    client.prepareGet("http://127.0.0.1:$studioPort/studio").execute { response ->
                        assertEquals(HttpStatusCode.OK, response.status)
                        val source: ByteReadChannel = response.body()

                        earlyEvents.forEachIndexed { index, expected ->
                            var line: String? = null
                            while (line == null || !line.startsWith("data: ")) {
                                line = source.readUTF8Line()
                                checkNotNull(line) { "Premature EOF before event $index" }
                            }
                            assertTrue(line.contains(expected), "Expected $expected in $line")
                            releases[index].complete(Unit)
                        }

                        // Read remaining
                        while (true) {
                            val line = source.readUTF8Line() ?: break
                            if (line.contains("[DONE]")) break
                        }
                    }
                }

                withTimeout(5.seconds) {
                    upstreamFinished.await()
                    forwardingFinished.await()
                }
            } finally {
                studio.stop(100, 500)
            }
        } finally {
            upstream.stop(100, 500)
            client.close()
        }
    }

    @Test
    fun testDirectPassthroughLargePayloadWithoutTruncation() = runBlocking {
        val chunkCount = 50
        val chunkSize = 16 * 1024 // 16KB per chunk = 800KB total
        val pattern = ByteArray(chunkSize) { (it % 128).toByte() }

        val upstreamFinished = CompletableDeferred<Unit>()
        val forwardingFinished = CompletableDeferred<Unit>()
        val client = HttpClient(ClientCIO)

        val upstream = embeddedServer(ServerCIO, host = "127.0.0.1", port = 0) {
            routing {
                get("/upstream-large") {
                    call.respondBytesWriter(ContentType.Application.OctetStream) {
                        for (i in 0 until chunkCount) {
                            writeFully(pattern)
                            flush()
                        }
                    }
                    upstreamFinished.complete(Unit)
                }
            }
        }

        try {
            upstream.start(wait = false)
            val upstreamPort = upstream.engine.resolvedConnectors().single().port

            val studio = embeddedServer(ServerCIO, host = "127.0.0.1", port = 0) {
                routing {
                    get("/studio-large") {
                        try {
                            client.prepareGet("http://127.0.0.1:$upstreamPort/upstream-large").execute { response ->
                                val result = OfficialPassthroughResponseHandler { 0 }.handle(
                                    call = call,
                                    path = "/v1/models/local:streamGenerateContent",
                                    modelId = "local",
                                    timing = RequestTiming(),
                                    logId = null,
                                    isDebug = false,
                                    isStreaming = true,
                                    attempt = 1,
                                    canRetryStatus = false,
                                    onResponseStarted = {},
                                    response = response
                                )
                                assertEquals(200, result.status)
                            }
                            forwardingFinished.complete(Unit)
                        } catch (error: Throwable) {
                            forwardingFinished.completeExceptionally(error)
                            throw error
                        }
                    }
                }
            }

            try {
                studio.start(wait = false)
                val studioPort = studio.engine.resolvedConnectors().single().port

                withTimeout(15.seconds) {
                    client.prepareGet("http://127.0.0.1:$studioPort/studio-large").execute { response ->
                        assertEquals(HttpStatusCode.OK, response.status)
                        val source: ByteReadChannel = response.body()
                        var totalRead = 0L
                        val buf = ByteArray(8192)
                        while (!source.isClosedForRead) {
                            val read = source.readAvailable(buf)
                            if (read < 0) break
                            totalRead += read
                        }
                        assertEquals((chunkCount * chunkSize).toLong(), totalRead, "All bytes must be received without truncation")
                    }
                }

                withTimeout(5.seconds) {
                    upstreamFinished.await()
                    forwardingFinished.await()
                }
            } finally {
                studio.stop(100, 500)
            }
        } finally {
            upstream.stop(100, 500)
            client.close()
        }
    }
}
