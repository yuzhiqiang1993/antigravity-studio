package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.core.buffer.ByteArrayPool
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.activity.ActivityStatisticsWorker
import io.ktor.client.HttpClient
import io.ktor.client.call.body
import io.ktor.client.engine.cio.CIO as ClientCIO
import io.ktor.client.request.prepareGet
import io.ktor.http.ContentType
import io.ktor.http.HttpStatusCode
import io.ktor.server.cio.CIO as ServerCIO
import io.ktor.server.engine.embeddedServer
import io.ktor.server.response.respondTextWriter
import io.ktor.server.routing.get
import io.ktor.server.routing.routing
import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.readUTF8Line
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlin.test.Test
import kotlin.test.assertEquals

class OfficialPassthroughObserverLeakEmpiricalTest {

    @Test
    fun testObservationCancellationCausesPooledChunkLeakInHandler() = runBlocking {
        val totalChunks = 25
        ByteArrayPool.clear()
        repeat(totalChunks) { ByteArrayPool.release(ByteArray(ByteArrayPool.BUCKET_8K)) }
        ActivityStatisticsWorker.flush()

        val logId = ActivityRecorder.startActivity(
            "POST",
            "/leak-test",
            providerName = "test",
            isOfficialPassthrough = true
        )

        val upstreamFinished = CompletableDeferred<Unit>()
        val forwardingFinished = CompletableDeferred<Unit>()
        val client = HttpClient(ClientCIO)

        val upstream = embeddedServer(ServerCIO, host = "127.0.0.1", port = 0) {
            routing {
                get("/upstream") {
                    call.respondTextWriter(ContentType.Text.EventStream) {
                        for (i in 0 until totalChunks) {
                            write("data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"chunk-$i\"}]}}]}\n\n")
                            flush()
                            delay(20.milliseconds)
                        }
                        write("data: [DONE]\n\n")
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
                                    logId = logId,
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
                    client.prepareGet("http://127.0.0.1:$studioPort/studio").execute { response ->
                        assertEquals(HttpStatusCode.OK, response.status)
                        val source: ByteReadChannel = response.body()

                        // Read first 2 chunks
                        var chunksRead = 0
                        while (chunksRead < 2) {
                            val line = source.readUTF8Line() ?: break
                            if (line.startsWith("data: ") && !line.contains("[DONE]")) {
                                chunksRead++
                            }
                        }

                        // Now simulate unexpected cancellation of the observation job!
                        // In real life, this can happen on worker shutdown, scope cancellation, or job cancel.
                        val observationJobs = ActivityStatisticsWorker.observationScope.coroutineContext[Job]?.children?.toList()
                        println("Active observation jobs to cancel: ${observationJobs?.size}")
                        observationJobs?.forEach { it.cancel() }

                        // Continue reading rest of stream until EOF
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

                // Give background tasks a moment to flush
                try {
                    withTimeout(2.seconds) { ActivityStatisticsWorker.flush() }
                } catch (e: Throwable) {
                    println("Flush timed out or failed as expected: ${e.message}")
                }

                // Check pool availability
                val pool8k = ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K)
                println("Available 8KB buffers in pool: $pool8k")
                assertEquals(totalChunks, pool8k, "All $totalChunks buffers must be returned to ByteArrayPool even when consumer coroutine is cancelled!")
            } finally {
                studio.stop(100, 500)
            }
        } finally {
            upstream.stop(100, 500)
            client.close()
        }
    }
}
