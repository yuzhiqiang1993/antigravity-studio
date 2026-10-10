package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.contracts.port.FakeConfigRepository
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.ModelRouteVariant
import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.domain.model.ProviderModelBinding
import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralChatRequest
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.ObservedChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector
import com.yuzhiqiang.antigravity.proxy.activity.PortHostTracker
import com.yuzhiqiang.antigravity.proxy.adapters.ProviderAdapter
import com.yuzhiqiang.antigravity.proxy.routing.RouteResolver
import io.ktor.client.HttpClient
import io.ktor.client.engine.cio.CIO as ClientCIO
import io.ktor.client.request.header
import io.ktor.client.request.preparePost
import io.ktor.client.statement.bodyAsText
import io.ktor.http.ContentType
import io.ktor.http.content.OutgoingContent
import io.ktor.http.content.TextContent
import io.ktor.server.cio.CIO as ServerCIO
import io.ktor.server.engine.embeddedServer
import io.ktor.server.response.ApplicationSendPipeline
import io.ktor.server.response.respondText
import io.ktor.server.routing.post
import io.ktor.server.routing.routing
import io.ktor.utils.io.ByteWriteChannel
import io.ktor.utils.io.InternalAPI
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.FlowCollector
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.io.Buffer
import kotlinx.io.Sink
import kotlinx.io.readByteArray
import java.io.IOException
import java.util.UUID
import java.util.concurrent.atomic.AtomicInteger
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertTrue

/** Real BYOK entry point on local CIO; provider and response-write failures are injected in memory. */
@OptIn(InternalAPI::class)
class ByokRequestFailureTest {
    @Test
    fun providerCancellationPropagatesSameExceptionAndFinishesBothRequestModesWithoutRetry() = runBlocking {
        for (stream in listOf(false, true)) {
            val cancellation = CancellationException("cancel BYOK stream=$stream")
            val adapter = FakeProviderAdapter { throw cancellation }
            val outcome = exercise(stream, adapter)
            assertCancellationPreserved(cancellation, outcome.failure)
            outcome.assertFinishedFailure(StreamErrorSource.REQUEST_CANCELLED, "请求已取消或连接已关闭")
            assertEquals(1, adapter.attempts.get())
            assertEquals(1, adapter.finishedCollections.get())
            assertEquals(if (stream) 1 else 0, outcome.sendAttempts)
            assertEquals("", outcome.attemptedBody)
            outcome.assertNoErrorFrame()
        }
    }

    @Test
    fun sendPipelineCancellationPropagatesSameExceptionWithoutAnotherResponseOrProviderAttempt() = runBlocking {
        for (stream in listOf(false, true)) {
            val cancellation = CancellationException("cancel downstream send stream=$stream")
            val adapter = successfulAdapter()
            val outcome = exercise(stream, adapter, sendFailure = cancellation)
            assertCancellationPreserved(cancellation, outcome.failure)
            outcome.assertFinishedFailure(StreamErrorSource.REQUEST_CANCELLED, "请求已取消或连接已关闭")
            assertEquals(if (stream) 0 else 1, adapter.attempts.get())
            assertEquals(if (stream) 0 else 1, adapter.finishedCollections.get())
            assertEquals(1, outcome.sendAttempts)
            assertEquals("", outcome.attemptedBody)
            outcome.assertNoErrorFrame()
        }
    }

    @Test
    fun downstreamBrokenPipeIs499AndDoesNotRetryOrAppendAnErrorFrame() = runBlocking {
        for (stream in listOf(false, true)) {
            val failure = IOException("Broken pipe")
            val adapter = successfulAdapter()
            val outcome = exercise(stream, adapter, writeFailure = failure)
            if (!stream) {
                assertOriginalCause(failure, outcome.failure)
            } else {
                // Streaming delivery failures are recorded and terminate the writer, not sent as another frame.
                assertEquals(null, outcome.failure)
            }
            outcome.assertFinishedFailure(StreamErrorSource.DOWNSTREAM_TRANSPORT, "下游连接已关闭，响应交付中断")
            assertEquals(1, adapter.attempts.get())
            assertEquals(1, adapter.finishedCollections.get())
            assertEquals(1, outcome.sendAttempts)
            assertEquals(1, outcome.rejectedWrites)
            assertTrue(outcome.attemptedBody.contains("prefix"))
            outcome.assertNoErrorFrame()
        }
    }

    @Test
    fun committedStreamCancellationKeepsDeliveredPrefixAndDoesNotSendAnErrorFrame() = runBlocking {
        val delivered = CompletableDeferred<Unit>()
        val cancellation = CancellationException("cancel after content delivery")
        val adapter = FakeProviderAdapter {
            emit(ObservedChunk(NeutralStreamChunk.TextDelta("prefix")))
            delivered.await()
            throw cancellation
        }
        val outcome = exercise(true, adapter, onDelivered = { delivered.complete(Unit) })
        assertCancellationPreserved(cancellation, outcome.failure)
        outcome.assertFinishedFailure(StreamErrorSource.REQUEST_CANCELLED, "请求已取消或连接已关闭")
        assertEquals(1, adapter.attempts.get())
        assertEquals(1, adapter.finishedCollections.get())
        assertEquals(1, outcome.sendAttempts)
        assertTrue(outcome.attemptedBody.contains("prefix"))
        outcome.assertNoErrorFrame()
    }

    @Test
    fun proxyStoppingCancellationUsesExplicitFriendlyMessageInBothRequestModes() = runBlocking {
        for (stream in listOf(false, true)) {
            val cancellation = ProxyStoppingCancellationException()
            val adapter = FakeProviderAdapter { throw cancellation }
            val outcome = exercise(stream, adapter)
            assertCancellationPreserved(cancellation, outcome.failure)
            outcome.assertFinishedFailure(StreamErrorSource.REQUEST_CANCELLED, "代理服务停止或重启，请求已中断")
            assertEquals(1, adapter.attempts.get())
            assertEquals(1, adapter.finishedCollections.get())
            outcome.assertNoErrorFrame()
        }
    }

    private fun assertCancellationPreserved(expected: CancellationException, actual: Throwable?) {
        val cancellation = assertIs<CancellationException>(actual)
        assertEquals(expected::class, cancellation::class)
        assertEquals(expected.message, cancellation.message)
        assertOriginalCause(expected, cancellation)
    }

    private fun assertOriginalCause(expected: Throwable, actual: Throwable?) {
        assertTrue(
            generateSequence(actual) { it.cause }.any { it === expected },
            "Original failure must remain in the cause chain"
        )
    }

    private class FakeProviderAdapter(
        private val produce: suspend FlowCollector<ObservedChunk>.() -> Unit
    ) : ProviderAdapter {
        val attempts = AtomicInteger()
        val finishedCollections = AtomicInteger()

        override suspend fun sendStream(
            provider: Provider,
            request: NeutralChatRequest,
            clockMs: () -> Long,
            diagnostics: com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnosticCollector?
        ): Flow<ObservedChunk> {
            attempts.incrementAndGet()
            return flow {
                try {
                    produce()
                } finally {
                    finishedCollections.incrementAndGet()
                }
            }
        }

        override suspend fun fetchModels(provider: Provider): List<String> = error("Must not fetch models")
    }

    private fun successfulAdapter() = FakeProviderAdapter {
        emit(ObservedChunk(NeutralStreamChunk.TextDelta("prefix")))
        emit(ObservedChunk(NeutralStreamChunk.Completed()))
    }

    private data class Outcome(
        val failure: Throwable?,
        val log: ActivityLog,
        val sendAttempts: Int,
        val attemptedBody: String,
        val rejectedWrites: Int
    ) {
        fun assertFinishedFailure(source: StreamErrorSource, message: String) {
            assertEquals(499, log.statusCode)
            assertEquals(source.name, log.errorSource)
            assertEquals(message, log.errorMessage)
            assertFalse(log.isPending)
            assertFalse(log.speedUnmeasurableReason == com.yuzhiqiang.antigravity.domain.model.SpeedUnmeasurableReason.STATISTICS_PENDING)
            assertEquals(0, log.retryCount)
            assertFalse(log.isOfficialPassthrough)
        }

        fun assertNoErrorFrame() {
            assertFalse(attemptedBody.contains("\"error\""), attemptedBody)
            assertFalse(log.responseBody.orEmpty().contains("\"error\""), log.responseBody)
        }
    }

    private suspend fun exercise(
        stream: Boolean,
        adapter: FakeProviderAdapter,
        sendFailure: Throwable? = null,
        writeFailure: Throwable? = null,
        onDelivered: () -> Unit = {}
    ): Outcome {
        val config = seedModel()
        val route = RouteResolver.resolve(
            config,
            NeutralChatRequest("custom-gpt-test", "gpt-test", stream = stream)
        ).getOrThrow()
        val handler = ByokForwardHandler(FakeConfigRepository(config)) { protocol ->
            assertEquals(ProviderProtocol.OPENAI_CHAT_COMPLETIONS, protocol)
            adapter
        }
        val path = "/byok-failure-${UUID.randomUUID()}"
        val completed = CompletableDeferred<Outcome>()
        val sendAttempts = AtomicInteger()
        val sink = RecordingWriteChannel(writeFailure, onDelivered)
        val oldProxyPort = PortHostTracker.currentProxyPort
        val client = HttpClient(ClientCIO) { followRedirects = false }
        val server = embeddedServer(ServerCIO, host = "127.0.0.1", port = 0) {
            routing {
                post("/studio") {
                    var forwarding = true
                    call.pipelineCall.response.pipeline.intercept(ApplicationSendPipeline.After) {
                        if (!forwarding) return@intercept
                        sendAttempts.incrementAndGet()
                        sendFailure?.let { throw it }
                        // Run the real response producer here, before CIO commits headers. The wire carries only
                        // the capture marker, so failure assertions do not depend on TCP disconnect timing.
                        when (val content = subject) {
                            is OutgoingContent.WriteChannelContent -> content.writeTo(sink)
                            is OutgoingContent.ByteArrayContent -> sink.record(content.bytes())
                            else -> error("Unexpected BYOK response content: ${content::class}")
                        }
                        proceedWith(TextContent(CAPTURED, ContentType.Text.Plain))
                    }
                    val result = runCatching {
                        handler.forwardToByok(call, path, RequestTiming(), route)
                    }
                    forwarding = false
                    val log = ActivityRecorder.logs.value.single { it.path == path }
                    completed.complete(
                        Outcome(
                            result.exceptionOrNull(),
                            log,
                            sendAttempts.get(),
                            sink.attemptedBody.toString(),
                            sink.rejectedWrites
                        )
                    )
                    if (!call.response.isCommitted) call.respondText(CAPTURED)
                }
            }
        }
        try {
            return withTimeout(10.seconds) {
                server.startSuspend(wait = false)
                val port = server.engine.resolvedConnectors().single().port
                val body = client.preparePost("http://127.0.0.1:$port/studio") {
                    header("X-Antigravity-Client", ClientSourceDetector.CLIENT_ZED)
                }.execute { it.bodyAsText() }
                assertEquals(CAPTURED, body)
                completed.await()
            }
        } finally {
            try {
                server.stop(0, 1_000)
            } finally {
                sink.cancel(null)
                client.close()
                PortHostTracker.currentProxyPort = oldProxyPort
            }
        }
    }

    private class RecordingWriteChannel(
        private val failure: Throwable?,
        private val onDelivered: () -> Unit
    ) : ByteWriteChannel {
        private val buffer = Buffer()
        val attemptedBody = StringBuilder()
        var rejectedWrites = 0
            private set
        override var isClosedForWrite = false
            private set
        override var closedCause: Throwable? = null
            private set
        override val writeBuffer: Sink get() = buffer

        fun record(bytes: ByteArray) {
            if (bytes.isEmpty()) return
            attemptedBody.append(bytes.toString(Charsets.UTF_8))
            failure?.let {
                rejectedWrites++
                throw it
            }
            onDelivered()
        }

        override suspend fun flush() {
            record(buffer.readByteArray())
        }

        override suspend fun flushAndClose() {
            flush(); isClosedForWrite = true
        }

        override fun cancel(cause: Throwable?) {
            closedCause = cause
            isClosedForWrite = true
            buffer.close()
        }
    }

    private fun seedModel() = AppConfig(
        developerMode = true,
        providers = listOf(
            Provider(
                id = "provider",
                name = "Fake provider",
                protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
                baseUrl = "http://127.0.0.1/never-contacted",
                maxRetries = 3,
                retryDelayMs = 100L
            )
        ),
        providerModelBindings = listOf(
            ProviderModelBinding(
                bindingId = "upstream",
                providerConfigId = "provider",
                providerModelId = "gpt-test",
                displayName = "gpt-test"
            )
        ),
        modelRouteVariants = listOf(
            ModelRouteVariant(
                variantId = "custom-gpt-test",
                bindingId = "upstream",
                catalogModelId = "custom-gpt-test",
                runtimeModelId = "MODEL_PLACEHOLDER_M400",
                displayName = "custom-gpt-test"
            )
        )
    )

    companion object {
        private const val CAPTURED = "BYOK failure captured"
    }
}
