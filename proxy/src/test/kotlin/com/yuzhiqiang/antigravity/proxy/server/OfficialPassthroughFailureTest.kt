package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.contracts.port.FakeConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.FakeModelRegistry
import com.yuzhiqiang.antigravity.core.buffer.ByteArrayPool
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.activity.ActivityStatisticsWorker
import io.ktor.client.HttpClient
import io.ktor.client.call.HttpClientCall
import io.ktor.client.engine.cio.CIO as ClientCIO
import io.ktor.client.plugins.SaveBodyPlugin
import io.ktor.client.request.HttpRequestBuilder
import io.ktor.client.request.HttpResponseData
import io.ktor.client.request.prepareGet
import io.ktor.client.request.url
import io.ktor.client.statement.HttpResponse
import io.ktor.client.statement.bodyAsText
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpProtocolVersion
import io.ktor.http.HttpStatusCode
import io.ktor.http.content.OutgoingContent
import io.ktor.http.headersOf
import io.ktor.server.cio.CIO as ServerCIO
import io.ktor.server.engine.embeddedServer
import io.ktor.server.response.ApplicationSendPipeline
import io.ktor.server.response.respondText
import io.ktor.server.routing.get
import io.ktor.server.routing.routing
import io.ktor.util.date.GMTDate
import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.ByteWriteChannel
import io.ktor.utils.io.InternalAPI
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Job
import kotlinx.coroutines.TimeoutCancellationException
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.io.Buffer
import kotlinx.io.Sink
import java.io.IOException
import java.net.SocketTimeoutException
import java.util.UUID
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertIs

import kotlin.test.assertTrue

/** 本地 CIO 下游 + fake 上游/写渠道，不使用共享网络客户端，也不依赖 TCP 断连时序。 */
@OptIn(InternalAPI::class)
class OfficialPassthroughFailureTest {
    @BeforeTest
    fun prepare() = runBlocking {
        withTimeout(10.seconds) { ActivityStatisticsWorker.flush() }
        ByteArrayPool.clear()
        repeat(8) {
            ByteArrayPool.release(ByteArray(ByteArrayPool.BUCKET_8K))
            ByteArrayPool.release(ByteArray(ByteArrayPool.BUCKET_16K))
        }
    }

    @AfterTest
    fun cleanup() = runBlocking {
        withTimeout(10.seconds) { ActivityStatisticsWorker.flush() }
        ByteArrayPool.clear()
    }

    @Test
    fun upstreamResetIs502InBothStreamingPathsAndBackfillKeepsItsSource() = runBlocking {
        for (observed in listOf(false, true)) {
            withObservationPaused {
                val outcome = exercise(
                    observed = observed,
                    source = source(PREFIX) { throw IOException("Connection reset by peer") }
                )
                val result = outcome.result.getOrThrow()
                assertEquals(502, result.status)
                assertEquals(StreamErrorSource.UPSTREAM_TRANSPORT, result.errorSource)
                val body = outcome.body.getOrThrow()
                assertTrue(body.contains("prefix"))
                assertTrue(body.contains("\"error\""), "上游失败应追加协议错误帧")
                assertTrue(body.contains(StreamErrorSource.UPSTREAM_TRANSPORT.name), "错误帧必须保留上游来源")
                outcome.assertInitialFailure(502, StreamErrorSource.UPSTREAM_TRANSPORT)
                outcome
            }.assertBackfilledFailure(502, StreamErrorSource.UPSTREAM_TRANSPORT)
        }
    }

    @Test
    fun downstreamFlushResetIs499AndDoesNotAttemptAnErrorFrame() = runBlocking {
        for (observed in listOf(false, true)) {
            val outcome = exercise(
                observed = observed,
                source = source(PREFIX) { error("下游失败后不应继续读取上游") },
                flushFailure = IOException("Connection reset by peer"),
                failAtFlush = 1
            )
            val result = outcome.result.getOrThrow()
            assertEquals(499, result.status)
            assertEquals(StreamErrorSource.DOWNSTREAM_TRANSPORT, result.errorSource)
            assertEquals(1, outcome.flushAttempts, "写不通的渠道不能继续 flush SSE 错误帧")
            outcome.logId?.let { id ->
                val snapshot = ActivityRecorder.requestLogs.value.first { it.id == id }
                kotlin.test.assertNull(snapshot.firstTokenMs)
                kotlin.test.assertNull(snapshot.firstTextMs)
                kotlin.test.assertFalse(snapshot.isPending)
            }
            outcome.assertBackfilledFailure(499, StreamErrorSource.DOWNSTREAM_TRANSPORT)
            assertTrue(ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K) >= 8)
        }
    }

    @Test
    fun downstreamWriteResetIsNotRetriedWithAnErrorFrame() = runBlocking {
        val outcome = exercise(
            observed = true,
            source = source(PREFIX) { error("下游失败后不应继续读取上游") },
            writeFailure = IOException("Broken pipe")
        )
        val result = outcome.result.getOrThrow()
        assertEquals(499, result.status)
        assertEquals(StreamErrorSource.DOWNSTREAM_TRANSPORT, result.errorSource)
        assertEquals(1, outcome.rejectedWrites)
        assertEquals(0, outcome.flushAttempts)
        outcome.logId?.let { id ->
            val snapshot = ActivityRecorder.requestLogs.value.first { it.id == id }
            kotlin.test.assertNull(snapshot.firstTokenMs)
            kotlin.test.assertNull(snapshot.firstTextMs)
            kotlin.test.assertFalse(snapshot.isPending)
        }
        outcome.assertBackfilledFailure(499, StreamErrorSource.DOWNSTREAM_TRANSPORT)
        assertTrue(ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K) >= 8)
    }

    @Test
    fun downstreamClosedForWriteTerminatesLoopPromptly() = runBlocking {
        for (observed in listOf(false, true)) {
            val outcome = exercise(
                observed = observed,
                source = source(PREFIX) { awaitCancellation() },
                closedDownstream = true
            )
            withTimeout(10.seconds) { ActivityStatisticsWorker.flush() }
            outcome.logId?.let { id ->
                val snapshot = ActivityRecorder.requestLogs.value.first { it.id == id }
                kotlin.test.assertFalse(snapshot.isPending)
            }
            assertTrue(ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K) >= 8)
        }
    }

    @Test
    fun otherDownstreamFailureIs502ButStillDoesNotSendAnErrorFrame() = runBlocking {
        val outcome = exercise(
            observed = true,
            source = source(PREFIX) { error("下游失败后不应继续读取上游") },
            flushFailure = IllegalStateException("delivery failed")
        )
        assertEquals(502, outcome.result.getOrThrow().status)
        assertEquals(StreamErrorSource.DOWNSTREAM_TRANSPORT, outcome.result.getOrThrow().errorSource)
        assertEquals(1, outcome.flushAttempts)
        outcome.assertBackfilledFailure(502, StreamErrorSource.DOWNSTREAM_TRANSPORT)
    }

    @Test
    fun initialReadResetIsRetryableButInitialReadCancellationPropagates() = runBlocking {
        val reset = exercise(false, source { throw IOException("Connection reset by peer") })
        assertEquals(502, reset.result.getOrThrow().status)
        assertEquals(StreamErrorSource.UPSTREAM_TRANSPORT, reset.result.getOrThrow().errorSource)
        assertTrue(reset.result.getOrThrow().retryNeeded)
        assertEquals(0, reset.flushAttempts)
        val cancellation = CancellationException("StandaloneCoroutine was cancelled")
        val cancelled = exercise(false, source { throw cancellation })
        assertFailurePreserved(cancellation, cancelled.result.exceptionOrNull())
        assertEquals(0, cancelled.flushAttempts)
        assertTrue(ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K) >= 8)
    }

    @Test
    fun errorFrameDeliveryFailureCannotOverwriteTheUpstreamRootCause() = runBlocking {
        withObservationPaused {
            val outcome = exercise(
                observed = true,
                source = source(PREFIX) { throw IOException("Connection reset by peer") },
                flushFailure = IOException("Broken pipe"),
                failAtFlush = 2
            )
            assertEquals(2, outcome.flushAttempts)
            val result = outcome.result.getOrThrow()
            assertEquals(502, result.status)
            assertEquals(StreamErrorSource.UPSTREAM_TRANSPORT, result.errorSource)
            outcome.assertInitialFailure(502, StreamErrorSource.UPSTREAM_TRANSPORT)
            outcome
        }.assertBackfilledFailure(502, StreamErrorSource.UPSTREAM_TRANSPORT)
    }

    @Test
    fun cancellationPropagatesReturnsBuffersAndNeverSendsAnErrorFrame() = runBlocking {
        for (observed in listOf(false, true)) {
            for (cancellation in listOf(
                CancellationException("StandaloneCoroutine was cancelled"),
                ProxyStoppingCancellationException()
            )) {
                val outcome = exercise(observed, source(PREFIX) { throw cancellation })
                assertFailurePreserved(cancellation, outcome.result.exceptionOrNull())
                assertEquals(1, outcome.flushAttempts, "取消后不得写入错误帧")
                outcome.assertBackfilledFailure(499, StreamErrorSource.REQUEST_CANCELLED)
                if (observed) {
                    val log = ActivityRecorder.logs.value.first { it.id == outcome.logId }
                    assertEquals(requestFailure(cancellation).message, log.errorMessage)
                }
                assertTrue(ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K) >= 8)
            }
        }
    }

    @Test
    fun ownNonStreamingTimeoutIs504ButExternalTimeoutIs499AndPropagates() = runBlocking {
        val own = exercise(
            observed = false,
            source = source { awaitCancellation() },
            streaming = false,
            readTimeoutMs = 50L
        )
        val timeout = assertIs<SocketTimeoutException>(own.result.exceptionOrNull())
        val ownFailure = requestFailure(timeout, StreamErrorSource.UPSTREAM_TRANSPORT)
        assertEquals(504, ownFailure.statusCode)
        assertEquals(StreamErrorSource.UPSTREAM_TRANSPORT, ownFailure.source)

        val external = exercise(
            observed = false,
            source = source { awaitCancellation() },
            streaming = false,
            readTimeoutMs = 10_000L,
            externalTimeoutMs = 50L
        )
        val cancellation = assertIs<TimeoutCancellationException>(external.result.exceptionOrNull())
        val externalFailure = requestFailure(cancellation, StreamErrorSource.UPSTREAM_TRANSPORT)
        assertEquals(499, externalFailure.statusCode)
        assertEquals(StreamErrorSource.REQUEST_CANCELLED, externalFailure.source)
        assertTrue(ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_16K) >= 8)
    }

    @Test
    fun nonStreamingReadFailurePreservesTheOriginalCause() = runBlocking {
        val reset = IOException("Connection reset by peer")
        val outcome = exercise(false, source { throw reset }, streaming = false)
        val error = assertIs<IOException>(outcome.result.exceptionOrNull())
        assertFailurePreserved(reset, error)
        val failure = requestFailure(error, StreamErrorSource.UPSTREAM_TRANSPORT)
        assertEquals(502, failure.statusCode)
        assertEquals(StreamErrorSource.UPSTREAM_TRANSPORT, failure.source)
    }

    @Test
    fun catalogFallbackDeliveryCancellationIsRecordedAs499AndPropagates() = runBlocking {
        val cancellation = ProxyStoppingCancellationException()
        val path = "/catalog-cancellation-${UUID.randomUUID()}"
        val completed = CompletableDeferred<Throwable?>()
        val client = HttpClient(ClientCIO)
        val handler = OfficialPassthroughCatalogHandler(
            FakeConfigRepository(AppConfig(collectNonChatLogs = true)), { 0 }, FakeModelRegistry()
        )
        val server = embeddedServer(ServerCIO, host = "127.0.0.1", port = 0) {
            routing {
                get("/studio") {
                    var rejected = false
                    call.pipelineCall.response.pipeline.intercept(ApplicationSendPipeline.After) {
                        if (!rejected) {
                            rejected = true
                            throw cancellation
                        }
                    }
                    val result = runCatching {
                        handler.respondCatalogFallback(call, path, RequestTiming(), "socket timed out")
                    }
                    completed.complete(result.exceptionOrNull())
                    call.respondText("captured")
                }
            }
        }
        try {
            server.start(wait = false)
            val port = server.engine.resolvedConnectors().single().port
            withTimeout(10.seconds) {
                client.prepareGet("http://127.0.0.1:$port/studio").execute { it.bodyAsText() }
                assertFailurePreserved(cancellation, completed.await())
            }
            val log = ActivityRecorder.logs.value.first { it.path == path }
            assertEquals(499, log.statusCode)
            assertEquals(StreamErrorSource.REQUEST_CANCELLED.name, log.errorSource)
            assertEquals(requestFailure(cancellation).message, log.errorMessage)
        } finally {
            server.stop(100, 500)
            client.close()
        }
    }

    @Test
    fun nonStreamingSuccessfulWritePublishesDeliveryButEmptyBodyDoesNot() = runBlocking {
        for (body in listOf("{\"reply\":\"ok\"}", "")) {
            val outcome = exercise(observed = true, source = ByteReadChannel(body.toByteArray()), streaming = false)
            assertEquals(200, outcome.result.getOrThrow().status)
            withTimeout(10.seconds) { ActivityStatisticsWorker.flush() }
            val snapshot = ActivityRecorder.requestLogs.value.first { it.id == outcome.logId }
            kotlin.test.assertFalse(snapshot.isPending)
            assertEquals(if (body.isNotEmpty()) com.yuzhiqiang.antigravity.domain.model.ActivityRequestPhase.RECEIVING_RESPONSE else null,
                snapshot.requestPhase)
        }
    }

    private fun assertFailurePreserved(expected: Throwable, actual: Throwable?) {
        val error = requireNotNull(actual) { "预期异常应传播至 handler 调用方" }
        assertTrue(expected.javaClass.isInstance(error), "异常类型不符：${error.javaClass.name}")
        assertEquals(expected.message, error.message)
        // Ktor 渠道包装和协程 stack recovery 可生成新异常，但原始异常必须留在 cause 链中。
        assertTrue(generateSequence(error) { it.cause }.any { it === expected }, "原始异常未保留在 cause 链中")
    }

    private data class Outcome(
        val result: Result<OfficialResponseHandlingResult>,
        val body: Result<String>,
        val logId: String?,
        val initialLog: ActivityLog?,
        val flushAttempts: Int,
        val rejectedWrites: Int
    ) {
        fun assertInitialFailure(status: Int, source: StreamErrorSource) {
            if (logId == null) return
            val log = requireNotNull(initialLog)
            assertEquals(status, log.statusCode)
            assertEquals(source.name, log.errorSource)
        }

        suspend fun assertBackfilledFailure(status: Int, source: StreamErrorSource) {
            withTimeout(10.seconds) { ActivityStatisticsWorker.flush() }
            if (logId == null) return
            val log = ActivityRecorder.logs.value.first { it.id == logId }
            assertEquals(status, log.statusCode)
            assertEquals(source.name, log.errorSource)
            assertEquals(initialLog?.errorMessage, log.errorMessage)
        }
    }

    private suspend fun withObservationPaused(block: suspend () -> Outcome): Outcome {
        val entered = CompletableDeferred<Unit>()
        val release = CountDownLatch(1)
        val blocker = ActivityStatisticsWorker.observationScope.launch {
            entered.complete(Unit)
            check(release.await(30, TimeUnit.SECONDS))
        }
        try {
            withTimeout(5.seconds) { entered.await() }
            return block()
        } finally {
            release.countDown()
            withTimeout(10.seconds) { blocker.join() }
        }
    }

    private suspend fun exercise(
        observed: Boolean,
        source: ByteReadChannel,
        streaming: Boolean = true,
        readTimeoutMs: Long = 120_000L,
        externalTimeoutMs: Long? = null,
        flushFailure: Throwable? = null,
        failAtFlush: Int = 1,
        writeFailure: Throwable? = null,
        closedDownstream: Boolean = false
    ): Outcome {
        val logId = if (observed) ActivityRecorder.startActivity(
            "POST", "/official-failure-${UUID.randomUUID()}", providerName = "test", isOfficialPassthrough = true
        ) else null
        val completed = CompletableDeferred<Result<OfficialResponseHandlingResult>>()
        val flushAttempts = AtomicInteger()
        val rejectedWrites = AtomicInteger()
        val client = HttpClient(ClientCIO)
        val responseClient = HttpClient(ClientCIO) {
            // fake 流必须由 handler 按次读取，默认渠道转换的复制协程会提前读尽 prefix 并触发异常。
            useDefaultTransformers = !streaming
            install(SaveBodyPlugin) { disabled = true }
        }
        val responseJob = Job()
        val response = fakeResponse(responseClient, source, streaming, responseJob)
        val server = embeddedServer(ServerCIO, host = "127.0.0.1", port = 0) {
            routing {
                get("/studio") {
                    call.pipelineCall.response.pipeline.intercept(ApplicationSendPipeline.After) {
                        val content = subject as? OutgoingContent.WriteChannelContent ?: return@intercept
                        proceedWith(object : OutgoingContent.WriteChannelContent() {
                            override val contentType = content.contentType
                            override val status = content.status
                            override val headers = content.headers
                            override suspend fun writeTo(channel: ByteWriteChannel) {
                                content.writeTo(object : ByteWriteChannel by channel {
                                    override val isClosedForWrite: Boolean
                                        get() = closedDownstream || channel.isClosedForWrite

                                    override val writeBuffer: Sink
                                        get() {
                                            if (writeFailure != null) {
                                                rejectedWrites.incrementAndGet()
                                                throw writeFailure
                                            }
                                            return channel.writeBuffer
                                        }

                                    override suspend fun flush() {
                                        if (flushAttempts.incrementAndGet() >= failAtFlush && flushFailure != null) {
                                            throw flushFailure
                                        }
                                        channel.flush()
                                    }
                                })
                            }
                        })
                    }
                    var started = false
                    suspend fun handle() = OfficialPassthroughResponseHandler(readTimeoutMs) { 0 }.handle(
                        call = call,
                        path = if (streaming) "/v1/models/local:streamGenerateContent" else "/v1/models/local:generateContent",
                        modelId = "local", timing = RequestTiming(), logId = logId,
                        isDebug = false, isStreaming = streaming, attempt = 1, canRetryStatus = false,
                        onResponseStarted = { started = true }, response = response
                    )

                    val result = runCatching {
                        if (externalTimeoutMs != null) withTimeout(externalTimeoutMs.milliseconds) { handle() } else handle()
                    }
                    completed.complete(result)
                    if (!started) call.respondText("read interrupted")
                }
            }
        }
        try {
            server.start(wait = false)
            val port = server.engine.resolvedConnectors().single().port
            return withTimeout(30.seconds) {
                val body = runCatching {
                    client.prepareGet("http://127.0.0.1:$port/studio").execute { it.bodyAsText() }
                }
                val result = completed.await()
                Outcome(
                    result, body, logId, ActivityRecorder.logs.value.firstOrNull { it.id == logId },
                    flushAttempts.get(), rejectedWrites.get()
                )
            }
        } finally {
            server.stop(100, 500)
            responseJob.cancel()
            source.cancel(null)
            // 非流式默认转换的复制协程归属 client job，外部读取取消后也要显式收回。
            responseClient.coroutineContext.cancel()
            responseClient.close()
            client.close()
        }
    }

    private fun fakeResponse(client: HttpClient, source: ByteReadChannel, streaming: Boolean, job: Job): HttpResponse =
        HttpClientCall(
            client,
            HttpRequestBuilder().apply { url("http://127.0.0.1/fake-upstream") }.build(),
            HttpResponseData(
                statusCode = HttpStatusCode.OK,
                requestTime = GMTDate(),
                headers = headersOf(
                    HttpHeaders.ContentType,
                    (if (streaming) ContentType.Text.EventStream else ContentType.Application.Json).toString()
                ),
                version = HttpProtocolVersion.HTTP_1_1,
                body = source,
                callContext = job
            )
        ).response

    private fun source(prefix: String = "", onEmpty: suspend () -> Boolean): ByteReadChannel =
        object : ByteReadChannel {
            private val buffer = Buffer().apply { write(prefix.toByteArray()) }
            override val readBuffer = buffer
            override val isClosedForRead = false
            override val closedCause: Throwable? = null
            override suspend fun awaitContent(min: Int): Boolean = if (buffer.size >= min) true else onEmpty()
            override fun cancel(cause: Throwable?) = Unit
        }

    companion object {
        private const val PREFIX = "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"prefix\"}]}}]}\n\n"
    }
}
