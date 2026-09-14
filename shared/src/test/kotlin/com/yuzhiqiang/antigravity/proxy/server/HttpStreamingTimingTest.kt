package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.activity.ActivityStatisticsWorker
import com.yuzhiqiang.antigravity.proxy.adapters.OpenAiChatCompletionsCodec
import com.yuzhiqiang.antigravity.proxy.adapters.OpenAiResponsesCodec
import com.yuzhiqiang.antigravity.proxy.adapters.ProviderAdapter
import com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder
import com.yuzhiqiang.antigravity.proxy.model.NeutralStreamChunk
import com.yuzhiqiang.antigravity.proxy.model.ObservedChunk
import io.ktor.client.HttpClient
import io.ktor.client.call.body
import io.ktor.client.engine.cio.CIO as ClientCIO
import io.ktor.client.statement.bodyAsText
import io.ktor.client.request.prepareGet
import io.ktor.http.ContentType
import io.ktor.http.HttpStatusCode
import io.ktor.server.application.call
import io.ktor.server.cio.CIO as ServerCIO
import io.ktor.server.engine.embeddedServer
import io.ktor.server.response.respondText
import io.ktor.server.response.respondTextWriter
import io.ktor.server.routing.get
import io.ktor.server.routing.routing
import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.readUTF8Line
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.produceIn
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

/**
 * 两跳均使用回环地址上的真实 CIO HTTP，不使用固定延时推测首帧是否已交付。
 * 官方覆盖真实响应 handler；BYOK 覆盖 SSE reader、协议 codec、streamProviderAttempt
 * 及与 handler 相同的 respondTextWriter/write/flush，不覆盖配置、选路、重试与活动日志。
 * 不构造 ConfigStore（会更新全局身份注册表），也不使用读取全局网络配置的共享客户端。
 */
class HttpStreamingTimingTest {
    @Test
    fun officialPassthroughDeliversTextAndToolBeforeUpstreamCanFinish() = runBlocking {
        ActivityStatisticsWorker.flush()
        val entered = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        assertTrue(ActivityStatisticsWorker.submit { entered.complete(Unit); release.await() })
        withTimeout(5_000L) { entered.await() }
        val logId = ActivityRecorder.startActivity("POST", "/http-statistics-test",
            providerName = "test", isOfficialPassthrough = true)
        try {
            assertStreamingBeforeRelease(
                earlyEvents = listOf(
                    """{"candidates":[{"content":{"parts":[{"text":"early-text"}]}}]}""",
                    """{"candidates":[{"content":{"parts":[{"functionCall":{"name":"lookup","args":{"city":"Shanghai"}}}]}}]}"""
                ),
                expectedContent = listOf("early-text", "functionCall"),
                tail = """{"usageMetadata":{"promptTokenCount":7,"candidatesTokenCount":3,"totalTokenCount":10}}""",
                decode = null,
                logId = logId
            )
            // 后台统计被闸门暂停时，真实 HTTP 已经读到 EOF 且转发 handler 已返回。
            assertFalse(ActivityRecorder.logs.value.first { it.id == logId }.isPending)
            release.complete(Unit)
            withTimeout(10_000L) { ActivityStatisticsWorker.flush() }
            val log = ActivityRecorder.logs.value.first { it.id == logId }
            assertEquals(10L, log.totalTokens)
            assertTrue(requireNotNull(log.performanceOutputTokens) > 0)
        } finally {
            release.complete(Unit)
            ActivityStatisticsWorker.flush()
        }
    }

    @Test
    fun byokChatCompletionReleasesToolBeforeTailUsageAndEof() = runBlocking {
        assertStreamingBeforeRelease(
            earlyEvents = listOf(
                """{"choices":[{"index":0,"delta":{"content":"early-text"},"finish_reason":null}]}""",
                """{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call-chat","function":{"name":"lookup","arguments":"{\"city\":\"Shanghai\"}"}}]},"finish_reason":null}]}""" +
                    "\n\ndata: " +
                    """{"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}"""
            ),
            expectedContent = listOf("early-text", "functionCall"),
            tail = """{"choices":[],"usage":{"prompt_tokens":7,"completion_tokens":3,"total_tokens":10}}""",
            decode = { OpenAiChatCompletionsCodec.parseChunk(it).getOrThrow() }
        )
    }

    @Test
    fun byokResponsesItemDoneReleasesToolBeforeResponseCompletionAndUsage() = runBlocking {
        val state = OpenAiResponsesCodec.StreamState()
        assertStreamingBeforeRelease(
            earlyEvents = listOf(
                """{"type":"response.output_text.delta","output_index":0,"delta":"early-text"}""",
                """{"type":"response.output_item.done","output_index":1,"item":{"type":"function_call","call_id":"call-responses","name":"lookup","arguments":"{\"city\":\"Shanghai\"}"}}"""
            ),
            expectedContent = listOf("early-text", "functionCall"),
            tail = """{"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":7,"output_tokens":3,"total_tokens":10}}}""",
            decode = { data ->
                OpenAiResponsesCodec.parseStreamEvent(data, state).getOrThrow().also { chunks ->
                    if (data.contains("response.output_item.done")) {
                        assertTrue(chunks.filterIsInstance<NeutralStreamChunk.ToolCallDelta>().any { it.isComplete })
                    }
                }
            }
        )
    }

    @Test
    fun officialNonStreamingReportsStartedOnlyAtDeliveryAndPropagatesDeliveryFailure() = runBlocking {
        for (failDelivery in listOf(false, true)) {
            val completed = CompletableDeferred<Result<OfficialResponseHandlingResult>>()
            val client = HttpClient(ClientCIO)
            var port = 0
            val server = embeddedServer(ServerCIO, host = "127.0.0.1", port = 0) {
                routing {
                    get("/upstream") {
                        call.respondText("{\"ok\":true}", ContentType.Application.Json)
                    }
                    get("/studio") {
                        var nowMs = 10L
                        val timing = RequestTiming(wallTimeMs = 1_000L, clockMs = { nowMs })
                        var started = false
                        val result = runCatching {
                            client.prepareGet("http://127.0.0.1:$port/upstream").execute { response ->
                                OfficialPassthroughResponseHandler { port }.handle(
                                    call = call,
                                    path = "/v1/models/local:generateContent",
                                    modelId = "local",
                                    timing = timing,
                                    logId = null,
                                    isDebug = false,
                                    isStreaming = false,
                                    attempt = 1,
                                    canRetryStatus = false,
                                    onResponseStarted = {
                                        assertFalse(started)
                                        started = true
                                        nowMs = 90L
                                        // 在交付入口注入异常，不依赖不稳定的 TCP 断连时序。
                                        if (failDelivery) error("模拟交付失败")
                                    },
                                    response = response
                                )
                            }
                        }
                        completed.complete(runCatching {
                            assertTrue(started)
                            assertEquals(80L, timing.elapsedMs())
                            if (failDelivery) {
                                assertEquals("模拟交付失败", result.exceptionOrNull()?.message)
                                result.getOrThrow()
                            } else {
                                result.getOrThrow().also {
                                    assertTrue(it.responseStarted)
                                    assertFalse(it.retryNeeded)
                                    assertEquals(200, it.status)
                                }
                            }
                        })
                        if (failDelivery) call.respondText("delivery failed", status = HttpStatusCode.BadGateway)
                    }
                }
            }
            try {
                server.start(wait = false)
                port = server.engine.resolvedConnectors().single().port
                withTimeout(30_000L) {
                    client.prepareGet("http://127.0.0.1:$port/studio").execute { response ->
                        if (failDelivery) {
                            assertEquals(HttpStatusCode.BadGateway, response.status)
                            assertEquals("模拟交付失败", completed.await().exceptionOrNull()?.message)
                        } else {
                            assertEquals(HttpStatusCode.OK, response.status)
                            assertEquals("{\"ok\":true}", response.bodyAsText())
                            completed.await().getOrThrow()
                        }
                    }
                }
            } finally {
                server.stop(0, 1_000)
                client.close()
            }
        }
    }

    private suspend fun assertStreamingBeforeRelease(
        earlyEvents: List<String>,
        expectedContent: List<String>,
        tail: String,
        decode: ((String) -> List<NeutralStreamChunk>)?,
        logId: String? = null
    ) {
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
                            // 只有下游客户端确认收到对应业务帧，才能发送下一段或尾部完成信息。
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
                                if (decode == null) {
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
                                    assertFalse(result.retryNeeded)
                                } else {
                                    coroutineScope {
                                        val source: ByteReadChannel = response.body()
                                        val chunks = flow {
                                            while (true) {
                                                val event = ProviderAdapter.readObservedSseDataEvent(source, ::monotonicTimeMs).getOrThrow() ?: break
                                                if (event.data == "[DONE]") break
                                                decode(event.data).forEach { emit(ObservedChunk(it, event.observedAtMs)) }
                                            }
                                        }.produceIn(this)
                                        try {
                                            call.respondTextWriter(ContentType.Text.EventStream) {
                                                val result = streamProviderAttempt(
                                                    channel = chunks,
                                                    encoder = ResponseEncoder.newStreamEncoder(),
                                                    requestStartTimeMs = monotonicTimeMs(),
                                                    idleTimeoutMs = 30_000L,
                                                    onFrames = { frames ->
                                                        frames.forEach { write(it) }
                                                        flush()
                                                    }
                                                )
                                                assertTrue(result.isSuccessful)
                                                assertTrue(result.committed)
                                                assertEquals(10L, result.usage?.totalTokens)
                                            }
                                        } finally {
                                            chunks.cancel()
                                        }
                                    }
                                }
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
                withTimeout(30_000L) {
                    client.prepareGet("http://127.0.0.1:$studioPort/studio").execute { response ->
                        assertEquals(HttpStatusCode.OK, response.status)
                        val source: ByteReadChannel = response.body()
                        val received = StringBuilder()
                        expectedContent.forEachIndexed { index, expected ->
                            val event = requireNotNull(ProviderAdapter.readSseDataEvent(source).getOrThrow())
                            received.append(event).append('\n')
                            assertTrue(event.contains(expected), "闸门释放前应收到 $expected，实际为 $event")
                            if (expected == "functionCall") {
                                assertTrue(event.contains("lookup"))
                                assertTrue(event.contains("Shanghai"))
                            }
                            assertFalse(releases[index].isCompleted)
                            assertFalse(upstreamFinished.isCompleted)
                            assertFalse(forwardingFinished.isCompleted)
                            releases[index].complete(Unit)
                        }
                        while (true) {
                            val line = source.readUTF8Line() ?: break
                            received.append(line).append('\n')
                        }
                        assertTrue(received.contains("usageMetadata"))
                        assertTrue(received.contains("[DONE]"))
                        assertEquals(1, Regex("functionCall").findAll(received).count())
                    }
                    upstreamFinished.await()
                    forwardingFinished.await()
                }
            } finally {
                releases.forEach { it.complete(Unit) }
                studio.stop(0, 1_000)
            }
        } finally {
            releases.forEach { it.complete(Unit) }
            upstream.stop(0, 1_000)
            client.close()
        }
    }
}
