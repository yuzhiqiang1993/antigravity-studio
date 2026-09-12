package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.proxy.adapters.AnthropicAdapter
import com.yuzhiqiang.antigravity.proxy.adapters.GeminiAdapter
import com.yuzhiqiang.antigravity.proxy.adapters.OpenAiChatCompletionsCodec
import com.yuzhiqiang.antigravity.proxy.adapters.OpenAiResponsesCodec
import com.yuzhiqiang.antigravity.proxy.adapters.ProviderAdapter
import com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder
import com.yuzhiqiang.antigravity.proxy.model.NeutralStreamChunk
import com.yuzhiqiang.antigravity.proxy.model.ObservedChunk
import com.yuzhiqiang.antigravity.proxy.model.NeutralUsage
import com.yuzhiqiang.antigravity.proxy.model.StreamErrorSource
import io.ktor.client.HttpClient
import io.ktor.client.call.body
import io.ktor.client.engine.cio.CIO as ClientCIO
import io.ktor.client.request.prepareGet
import io.ktor.http.ContentType
import io.ktor.http.HttpStatusCode
import io.ktor.server.application.call
import io.ktor.server.cio.CIO as ServerCIO
import io.ktor.server.engine.embeddedServer
import io.ktor.server.response.respondTextWriter
import io.ktor.server.routing.get
import io.ktor.server.routing.routing
import io.ktor.utils.io.ByteReadChannel
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.produceIn
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * 延续 HttpStreamingTimingTest 的两跳真实 CIO HTTP、SSE reader、协议解码及 attempt 链路。
 * 空响应没有业务帧，不能等待旧 helper 的正文/工具闸门；仅正常首帧和提示场景启用闸门。
 * 不构造 ConfigStore、真实 provider 客户端或日志数据库，不覆盖 handler 的选路、重试和日志。
 */
class ByokResponseValidationTest {
    @Test
    fun fourProtocolsDeliverTextBeforeCompletionAndEof() = runBlocking {
        fixtures().forEach { fixture ->
            val response = exchange(
                fixture.completed, fixture.decode, startedEvents = fixture.started,
                earlyEvents = fixture.text, expectedBeforeFinish = "hello"
            )
            assertSuccessful(response)
            assertEquals("hello", response.text, fixture.name)
            assertEquals(listOf("STOP"), response.finishReasons, fixture.name)
            assertEquals(10L, response.attempt.usage?.totalTokens, fixture.name)
            assertEquals(listOf(response.attempt.firstTokenMs), response.firstTokens, fixture.name)
        }
    }

    @Test
    fun fourProtocolsRejectCompletedEmptyResponses() = runBlocking {
        fixtures().forEach { fixture ->
            val response = exchange(fixture.completed, fixture.decode, startedEvents = fixture.started)
            assertFailure(response, 502, empty = true)
            assertFalse(response.attempt.committed, fixture.name)
            assertNull(response.attempt.firstTokenMs, fixture.name)
            assertNull(response.attempt.lastTokenMs, fixture.name)
            assertTrue(response.firstTokens.isEmpty(), fixture.name)
            assertEquals(10L, response.attempt.usage?.totalTokens, fixture.name)
        }
    }

    @Test
    fun fourProtocolsRejectWhitespaceOnlyResponses() = runBlocking {
        fixtures().forEach { fixture ->
            val response = exchange(
                fixture.text.map { it.replace("hello", "   ") } + fixture.completed,
                fixture.decode, startedEvents = fixture.started
            )
            assertFailure(response, 502, empty = true)
        }
    }

    @Test
    fun fourProtocolsRejectThinkingOnlyEvenAfterItWasDelivered() = runBlocking {
        fixtures().forEach { fixture ->
            val response = exchange(
                fixture.completed, fixture.decode, startedEvents = fixture.started,
                earlyEvents = fixture.thinking, expectedBeforeFinish = "thinking-only"
            )
            assertFailure(response, 502, empty = true)
            assertTrue(response.attempt.committed, fixture.name)
            assertEquals(listOf("thinking-only"), response.thoughts, fixture.name)
        }
    }

    @Test
    fun fourProtocolsAcceptToolOnlyOutputBeforeEof() = runBlocking {
        fixtures().forEach { fixture ->
            val completed = when (fixture.name) {
                "Chat" -> listOf("""{"choices":[],"usage":{"prompt_tokens":7,"completion_tokens":3,"total_tokens":10}}""")
                "Anthropic" -> fixture.completed.map { it.replace("end_turn", "tool_use") }
                else -> fixture.completed
            }
            val response = exchange(
                completed, fixture.decode, startedEvents = fixture.started,
                earlyEvents = fixture.tool, expectedBeforeFinish = "functionCall"
            )
            assertSuccessful(response)
            val call = response.parts.mapNotNull { it["functionCall"]?.jsonObject }.single()
            assertEquals("ping", call["name"]?.jsonPrimitive?.content, fixture.name)
            assertEquals(JsonObject(emptyMap()), call["args"], fixture.name)
            assertEquals("", response.text, fixture.name)
            assertEquals(listOf("TOOL_CALL"), response.finishReasons, fixture.name)
        }
    }

    @Test
    fun responsesFinalSnapshotOnlyRecoversTextBeforeEof() = runBlocking {
        val response = exchange(
            emptyList(), responsesDecoder(),
            earlyEvents = listOf(responsesCompleted()), expectedBeforeFinish = "hello"
        )
        assertSuccessful(response)
        assertEquals("hello", response.text)
        assertEquals(listOf("STOP"), response.finishReasons)
    }

    @Test
    fun responsesFinalSnapshotOnlyRecoversToolBeforeEof() = runBlocking {
        val tool = """[{"id":"tool_1","type":"function_call","call_id":"call_1","name":"ping","arguments":"{}"}]"""
        val response = exchange(
            emptyList(), responsesDecoder(),
            earlyEvents = listOf(responsesCompleted(tool)), expectedBeforeFinish = "functionCall"
        )
        assertSuccessful(response)
        assertEquals(1, response.parts.count { "functionCall" in it })
        assertEquals("", response.text)
        assertEquals(listOf("TOOL_CALL"), response.finishReasons)
    }

    @Test
    fun responsesPartialDeltaOnlyAddsMissingSnapshotSuffix() = runBlocking {
        val response = exchange(
            listOf(responsesCompleted()), responsesDecoder(),
            earlyEvents = listOf("""{"type":"response.output_text.delta","output_index":0,"item_id":"msg_1","content_index":0,"delta":"hel"}"""),
            expectedBeforeFinish = "hel"
        )
        assertSuccessful(response)
        assertEquals("hello", response.text)
        assertEquals(listOf("hel", "lo"), response.parts.mapNotNull { it["text"]?.jsonPrimitive?.content }.filter { it.isNotEmpty() })
    }

    @Test
    fun responsesRepeatedTextItemAndFinalSnapshotsDoNotDuplicateOutput() = runBlocking {
        val message = """{"id":"msg_1","type":"message","content":[{"type":"output_text","text":"hello"}]}"""
        val tool = """{"id":"tool_1","type":"function_call","call_id":"call_1","name":"ping","arguments":"{}"}"""
        val textDone = """{"type":"response.output_text.done","output_index":0,"item_id":"msg_1","content_index":0,"text":"hello"}"""
        val itemDone = """{"type":"response.output_item.done","output_index":0,"item":$message}"""
        val toolDone = """{"type":"response.output_item.done","output_index":1,"item":$tool}"""
        val completed = responsesCompleted("[$message,$tool]")
        val response = exchange(
            listOf(textDone, textDone, itemDone, itemDone, toolDone, toolDone, completed, completed),
            responsesDecoder(),
            earlyEvents = listOf("""{"type":"response.output_text.delta","output_index":0,"item_id":"msg_1","content_index":0,"delta":"hello"}"""),
            expectedBeforeFinish = "hello"
        )
        assertSuccessful(response)
        assertEquals("hello", response.text)
        assertEquals(1, response.parts.count { "functionCall" in it })
        assertEquals(listOf("TOOL_CALL"), response.finishReasons)
    }

    @Test
    fun anthropicMaxTokensIsNotOverwrittenByMessageStop() = runBlocking {
        val fixture = fixtures().single { it.name == "Anthropic" }
        val truncated = fixture.completed.map { it.replace("end_turn", "max_tokens") }
        val empty = exchange(truncated, fixture.decode, startedEvents = fixture.started)
        assertFailure(empty, 422, empty = false, expectedFinishReason = "MAX_TOKENS")
        assertTrue(assertNotNull(empty.attempt.error).message.startsWith("truncated_upstream_response:"))
        assertFalse(empty.attempt.committed)
        val thinking = exchange(
            truncated, fixtures().single { it.name == "Anthropic" }.decode,
            startedEvents = fixture.started, earlyEvents = fixture.thinking, expectedBeforeFinish = "thinking-only"
        )
        assertFailure(thinking, 422, empty = false, expectedFinishReason = "MAX_TOKENS")
        assertTrue(assertNotNull(thinking.attempt.error).message.startsWith("truncated_upstream_response:"))
        assertTrue(thinking.attempt.committed)

        // 有正文时仍是有效的截断结果，不能被最后的 message_stop 偷换成 STOP。
        val withText = exchange(
            truncated, fixtures().single { it.name == "Anthropic" }.decode,
            startedEvents = fixture.started, earlyEvents = fixture.text, expectedBeforeFinish = "hello"
        )
        assertSuccessful(withText)
        assertEquals(listOf("MAX_TOKENS"), withText.finishReasons)
        assertEquals("hello", withText.text)
    }

    @Test
    fun geminiCandidateAndPromptSafetyAreNotRetryableEmptyResponses() = runBlocking {
        listOf(
            """{"candidates":[{"index":0,"finishReason":"SAFETY","content":{"parts":[]}}]}""",
            """{"promptFeedback":{"blockReason":"SAFETY"},"usageMetadata":{"promptTokenCount":7,"candidatesTokenCount":0,"totalTokenCount":7}}"""
        ).forEach { event ->
            val response = exchange(listOf(event), fixtures().single { it.name == "Gemini" }.decode)
            assertFailure(response, 422, empty = false, expectedFinishReason = "SAFETY")
            assertTrue(assertNotNull(response.attempt.error).message.startsWith("blocked_upstream_response:"))
            assertFalse(response.attempt.committed)
            assertNull(response.attempt.firstTokenMs)
        }
    }

    @Test
    fun geminiInlineMediaCountsAsOutputButEmptyDataDoesNot() = runBlocking {
        val fixture = fixtures().single { it.name == "Gemini" }
        val image = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Wl6vKQAAAAASUVORK5CYII="
        val media = """{"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"image/png","data":"$image"}}]}}]}"""
        val valid = exchange(fixture.completed, fixture.decode,
            earlyEvents = listOf(media), expectedBeforeFinish = "inlineData")
        assertSuccessful(valid)
        assertEquals(image, valid.parts.single { "inlineData" in it }["inlineData"]?.jsonObject?.get("data")?.jsonPrimitive?.content)
        assertEquals("", valid.text)

        val empty = exchange(listOf(media.replace(image, "")) + fixture.completed,
            fixtures().single { it.name == "Gemini" }.decode)
        assertFailure(empty, 502, empty = true)
    }

    @Test
    fun singleProgressPromptCommitsButDoesNotMakeEmptyResponseSuccessfulOrRecordFirstToken() = runBlocking {
        val fixture = fixtures().single { it.name == "Chat" }
        val prompt = "[Studio] 正在等待模型响应…"
        val response = exchange(
            fixture.completed, fixture.decode, expectedBeforeFinish = prompt, progressMessage = prompt
        )
        assertFailure(response, 502, empty = true)
        assertTrue(response.attempt.committed)
        assertEquals(listOf(prompt), response.thoughts)
        assertNull(response.attempt.firstTokenMs)
        assertNull(response.attempt.lastTokenMs)
        assertTrue(response.firstTokens.isEmpty())
    }

    private fun assertSuccessful(response: HttpResult) {
        assertTrue(response.attempt.isSuccessful, response.attempt.error?.toString())
        assertTrue(response.attempt.committed)
        assertNull(response.attempt.error)
        assertNotNull(response.attempt.firstTokenMs)
        assertTrue(response.payloads.none { "error" in it })
    }

    private fun assertFailure(response: HttpResult, status: Int, empty: Boolean, expectedFinishReason: String = "OTHER") {
        assertFalse(response.attempt.isSuccessful)
        assertFalse(response.attempt.completed)
        val error = assertNotNull(response.attempt.error)
        assertEquals(status, error.statusCode)
        assertEquals(StreamErrorSource.UPSTREAM_RESPONSE, error.source)
        assertEquals(empty, error.message.startsWith("empty_upstream_response:"), error.message)
        val payload = response.payloads.mapNotNull { it["error"]?.jsonObject }.single()
        assertEquals(status, payload["code"]?.jsonPrimitive?.intOrNull)
        assertEquals(error.message, payload["message"]?.jsonPrimitive?.content)
        assertEquals(listOf(expectedFinishReason), response.finishReasons)
    }

    private data class HttpResult(
        val attempt: StreamAttemptResult,
        val payloads: List<JsonObject>,
        val firstTokens: List<Long>
    ) {
        val candidates get() = payloads.flatMap { it["candidates"]?.jsonArray.orEmpty() }.map { it.jsonObject }
        val parts get() = candidates.flatMap { it["content"]?.jsonObject?.get("parts")?.jsonArray.orEmpty() }.map { it.jsonObject }
        val text get() = parts.filter { it["thought"]?.jsonPrimitive?.booleanOrNull != true }
            .joinToString("") { it["text"]?.jsonPrimitive?.content.orEmpty() }
        val thoughts get() = parts.filter { it["thought"]?.jsonPrimitive?.booleanOrNull == true }
            .mapNotNull { it["text"]?.jsonPrimitive?.content }
        val finishReasons get() = candidates.mapNotNull { it["finishReason"]?.jsonPrimitive?.content }
    }

    private data class Fixture(
        val name: String,
        val decode: (String) -> List<NeutralStreamChunk>,
        val text: List<String>,
        val thinking: List<String>,
        val tool: List<String>,
        val completed: List<String>,
        val started: List<String> = emptyList()
    )

    private fun fixtures(): List<Fixture> {
        val anthropic = AnthropicAdapter()
        var anthropicUsage: NeutralUsage? = null
        val anthropicTools = mutableMapOf<Int, NeutralStreamChunk.ToolCallDelta>()
        val gemini = GeminiAdapter()
        val geminiToolIndices = mutableMapOf<Int, Int>()
        return listOf(
            Fixture("Chat", { OpenAiChatCompletionsCodec.parseChunk(it).getOrThrow() },
                listOf("""{"choices":[{"index":0,"delta":{"content":"hello"}}]}"""),
                listOf("""{"choices":[{"index":0,"delta":{"reasoning_content":"thinking-only"}}]}"""),
                listOf("""{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"ping","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}"""),
                listOf("""{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":7,"completion_tokens":3,"total_tokens":10}}""")
            ),
            Fixture("Responses", responsesDecoder(),
                listOf("""{"type":"response.output_text.delta","output_index":0,"item_id":"msg_1","content_index":0,"delta":"hello"}"""),
                listOf("""{"type":"response.reasoning_summary_text.delta","output_index":0,"item_id":"reason_1","summary_index":0,"delta":"thinking-only"}"""),
                listOf("""{"type":"response.output_item.done","output_index":0,"item":{"id":"tool_1","type":"function_call","call_id":"call_1","name":"ping","arguments":"{}"}}"""),
                listOf(responsesCompleted("[]"))
            ),
            Fixture("Anthropic", { data ->
                anthropic.parseEvent(data, anthropicUsage, anthropicTools).getOrThrow().also {
                    anthropicUsage = it.usage
                }.chunks
            },
                listOf(
                    """{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}""",
                    """{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hello"}}""",
                    """{"type":"content_block_stop","index":0}"""
                ),
                listOf(
                    """{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}}""",
                    """{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"thinking-only"}}""",
                    """{"type":"content_block_stop","index":0}"""
                ),
                listOf(
                    """{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"call_1","name":"ping","input":{}}}""",
                    """{"type":"content_block_stop","index":0}"""
                ),
                listOf(
                    """{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":3}}""",
                    """{"type":"message_stop"}"""
                ),
                started = listOf("""{"type":"message_start","message":{"model":"local","usage":{"input_tokens":7}}}""")
            ),
            Fixture("Gemini", { gemini.parseResponse(it, geminiToolIndices).getOrThrow() },
                listOf("""{"candidates":[{"index":0,"content":{"parts":[{"text":"hello"}]}}]}"""),
                listOf("""{"candidates":[{"index":0,"content":{"parts":[{"thought":true,"text":"thinking-only"}]}}]}"""),
                listOf("""{"candidates":[{"index":0,"content":{"parts":[{"functionCall":{"name":"ping","args":{}}}]}}]}"""),
                listOf("""{"candidates":[{"index":0,"content":{"parts":[]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":7,"candidatesTokenCount":3,"totalTokenCount":10}}""")
            )
        )
    }

    private fun responsesDecoder(): (String) -> List<NeutralStreamChunk> {
        val state = OpenAiResponsesCodec.StreamState()
        return { OpenAiResponsesCodec.parseStreamEvent(it, state).getOrThrow() }
    }

    private fun responsesCompleted(
        output: String = """[{"id":"msg_1","type":"message","content":[{"type":"output_text","text":"hello"}]}]"""
    ) = """{"type":"response.completed","response":{"status":"completed","output":$output,"usage":{"input_tokens":7,"output_tokens":3,"total_tokens":10}}}"""

    private suspend fun exchange(
        events: List<String>,
        decode: (String) -> List<NeutralStreamChunk>,
        startedEvents: List<String> = emptyList(),
        earlyEvents: List<String> = emptyList(),
        expectedBeforeFinish: String? = null,
        progressMessage: String? = null
    ): HttpResult {
        val release = CompletableDeferred<Unit>()
        val upstreamFinished = CompletableDeferred<Unit>()
        val forwardingFinished = CompletableDeferred<StreamAttemptResult>()
        val firstTokens = mutableListOf<Long>()
        val progressHeartbeats = CompletableDeferred<Unit>()
        var heartbeatCount = 0
        val client = HttpClient(ClientCIO)
        val upstream = embeddedServer(ServerCIO, host = "127.0.0.1", port = 0) {
            routing {
                get("/upstream") {
                    try {
                        call.respondTextWriter(ContentType.Text.EventStream) {
                            // 提示用例要先交付上游响应头，但不能伪造任何模型事件。
                            write(": connected\n\n")
                            (startedEvents + earlyEvents).forEach { write("data: $it\n\n") }
                            flush()
                            if (expectedBeforeFinish != null) release.await()
                            events.forEach { write("data: $it\n\n") }
                            write("data: [DONE]\n\n")
                            flush()
                        }
                        upstreamFinished.complete(Unit)
                    } catch (error: Throwable) {
                        upstreamFinished.completeExceptionally(error)
                        throw error
                    }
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
                                assertEquals(HttpStatusCode.OK, response.status)
                                coroutineScope {
                                    val source: ByteReadChannel = response.body()
                                    val chunks = flow {
                                        while (true) {
                                            val event = ProviderAdapter.readObservedSseDataEvent(source).getOrThrow() ?: break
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
                                                progressMessage = progressMessage,
                                                progressDelayMs = 0L,
                                                heartbeatIntervalMs = if (progressMessage != null) 10L else 15_000L,
                                                onHeartbeat = {
                                                    if (++heartbeatCount == 2) progressHeartbeats.complete(Unit)
                                                },
                                                onFirstToken = { firstTokens += it },
                                                onFrames = { frames ->
                                                    frames.forEach { write(it) }
                                                    flush()
                                                }
                                            )
                                            // 未提交的错误由 handler 最终兜底；复用原尾帧以保留 usage 和结束原因。
                                            val error = result.error
                                            if (!result.committed && error != null) {
                                                result.errorFrames.ifEmpty {
                                                    ResponseEncoder.newStreamEncoder().encode(error)
                                                }.forEach { write(it) }
                                                flush()
                                            }
                                            forwardingFinished.complete(result)
                                        }
                                    } finally {
                                        chunks.cancel()
                                    }
                                }
                            }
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
                return withTimeout(10_000L) {
                    val received = mutableListOf<String>()
                    client.prepareGet("http://127.0.0.1:$studioPort/studio").execute { response ->
                        assertEquals(HttpStatusCode.OK, response.status)
                        val source: ByteReadChannel = response.body()
                        if (expectedBeforeFinish != null) {
                            val first = assertNotNull(ProviderAdapter.readSseDataEvent(source).getOrThrow())
                            received += first
                            assertTrue(first.contains(expectedBeforeFinish), "释放上游前应收到 $expectedBeforeFinish，实际：$first")
                            assertFalse(release.isCompleted)
                            assertFalse(upstreamFinished.isCompleted)
                            assertFalse(forwardingFinished.isCompleted)
                            // 明确跨过两轮等待，验证提示不会像心跳一样重复发送，不靠固定 sleep 推测。
                            if (progressMessage != null) progressHeartbeats.await()
                            release.complete(Unit)
                        }
                        while (true) {
                            received += ProviderAdapter.readSseDataEvent(source).getOrThrow() ?: break
                        }
                    }
                    upstreamFinished.await()
                    val result = forwardingFinished.await()
                    assertEquals(1, received.count { it == "[DONE]" })
                    assertEquals("[DONE]", received.last())
                    HttpResult(result, received.dropLast(1).map { Json.parseToJsonElement(it).jsonObject }, firstTokens.toList())
                }
            } finally {
                release.complete(Unit)
                studio.stop(0, 1_000)
            }
        } finally {
            release.complete(Unit)
            upstream.stop(0, 1_000)
            client.close()
        }
    }
}
