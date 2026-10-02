package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.proxy.adapters.AnthropicAdapter
import com.yuzhiqiang.antigravity.proxy.adapters.GeminiAdapter
import com.yuzhiqiang.antigravity.proxy.adapters.OpenAiChatCompletionsCodec
import com.yuzhiqiang.antigravity.proxy.adapters.OpenAiResponsesCodec
import com.yuzhiqiang.antigravity.proxy.adapters.ProviderAdapter
import com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder
import io.ktor.utils.io.ByteReadChannel
import kotlinx.coroutines.runBlocking
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ByokErrorHandlingTest {

    @Test
    fun upstreamEofIsShownAsUpstreamErrorWithoutChangingItsReason() {
        val chunks = OpenAiResponsesCodec.parseStreamEvent(
            """{"type":"response.failed","response":{"error":{"code":"server_error","message":"Codex: unexpected EOF"}}}""",
            OpenAiResponsesCodec.StreamState()
        ).getOrThrow()
        val error = ByokForwardHandler.classifyErrorSource(chunks.single() as NeutralStreamChunk.Error)
        val frames = ResponseEncoder.newStreamEncoder().encode(error).joinToString("")
        assertTrue(frames.contains("[上游返回错误 (502)]: Codex: unexpected EOF"))
        assertFalse(frames.contains("Studio 代理"))
        assertTrue(ByokForwardHandler.canRetryAttempt(error, false, 1, 2, 0))
        assertFalse(ByokForwardHandler.canRetryAttempt(error, true, 1, 2, 0))
    }

    @Test
    fun failureEventAppendedToPartialJsonIsUpstreamProtocolFailureWithoutPayloadLeak() = runBlocking {
        val wire = "data: {\"type\":\"response.output_text.delta\",\"delta\":\"PRIVATE_CONTENT\"" +
            "event: response.failed\ndata: {\"response\":{\"error\":{\"message\":\"Codex: unexpected EOF\"}}}\n\n"
        val data = ProviderAdapter.readSseDataEvent(ByteReadChannel(wire)).getOrThrow()!!
        val failure =
            OpenAiResponsesCodec.parseStreamEvent(data, OpenAiResponsesCodec.StreamState()).exceptionOrNull()!!
        val error =
            ByokForwardHandler.classifyErrorSource(OpenAiResponsesCodec.parsingError(failure, responseStarted = true))
        assertEquals(StreamErrorSource.UPSTREAM_PROTOCOL, error.source)
        val frames = ResponseEncoder.newStreamEncoder().encode(error).joinToString("")
        assertTrue(frames.contains("[上游响应格式异常 (502)]"))
        assertTrue(frames.contains("Studio 已停止处理本次响应"))
        assertFalse(frames.contains("PRIVATE_CONTENT"))
        assertFalse(frames.contains("Unexpected JSON token"))
        assertFalse(frames.contains("event: response.failed"))
        // 更正错误归属不能顺带新增自动重试，也不能把半截结果当作成功。
        assertFalse(ByokForwardHandler.canRetryAttempt(error, false, 1, 2, 0))
        assertFalse(ByokForwardHandler.canRetryAttempt(error, true, 1, 2, 0))
        assertTrue(frames.contains("\"finishReason\":\"OTHER\""))
        assertTrue(frames.contains("[DONE]"))
    }

    @Test
    fun formatClassificationIsLimitedToInvalidUpstreamJson() {
        for (data in listOf("{", "[1]", "null", "\"text\"")) {
            val failure = OpenAiResponsesCodec.parseNonStreamingResponse(data).exceptionOrNull()!!
            val error = ByokForwardHandler.classifyErrorSource(OpenAiResponsesCodec.parsingError(failure))
            assertEquals(StreamErrorSource.UPSTREAM_PROTOCOL, error.source)
        }
        val internal = OpenAiResponsesCodec.parsingError(IllegalStateException("adapter state conflict"))
        assertEquals(StreamErrorSource.STUDIO_ADAPTER, ByokForwardHandler.classifyErrorSource(internal).source)
        assertTrue(ResponseEncoder.newStreamEncoder().encode(internal).joinToString("").contains("Studio 协议适配异常"))
    }

    @Test
    fun openAiResponsesExplicitErrorKeepsUpstreamResponseSource() {
        val chunks = OpenAiResponsesCodec.parseStreamEvent(
            """{"type":"error","error":{"message":"Upstream provider failed","code":502}}""",
            OpenAiResponsesCodec.StreamState()
        ).getOrThrow()

        val error = chunks.single() as NeutralStreamChunk.Error
        assertEquals("Upstream provider failed", error.message)
        assertEquals(StreamErrorSource.UPSTREAM_RESPONSE, error.source)
    }

    @Test
    fun byokConnectionFailureProvidesActionableUpstreamGuidance() {
        val friendlyError = ByokForwardHandler.toUserFacingError(
            NeutralStreamChunk.Error(
                "OpenAI request failed: Failed to connect to /127.0.0.1:8317",
                502,
                source = StreamErrorSource.UPSTREAM_TRANSPORT
            )
        )

        assertTrue(friendlyError.message.startsWith("上游服务连接异常，请检查上游服务是否正常运行"))
        assertTrue(friendlyError.message.contains("服务地址与端口配置正确"))
        assertTrue(friendlyError.message.contains("Failed to connect to /127.0.0.1:8317"))
        assertEquals(StreamErrorSource.UPSTREAM_TRANSPORT, friendlyError.source)
    }

    @Test
    fun officialConnectionFailureIncludesSystemProxyGuidanceAndOriginalError() {
        val friendlyError = ByokForwardHandler.toUserFacingError(
            NeutralStreamChunk.Error(
                "Failed to connect to /127.0.0.1:7890",
                502,
                source = StreamErrorSource.UPSTREAM_TRANSPORT
            ),
            includeSystemProxyGuidance = true
        )

        assertTrue(friendlyError.message.startsWith("上游服务连接异常，请检查上游服务或系统网络代理是否正常运行"))
        assertTrue(friendlyError.message.contains("确认地址与端口配置正确"))
        assertTrue(friendlyError.message.contains("原始错误：Failed to connect to /127.0.0.1:7890"))
        assertEquals(StreamErrorSource.UPSTREAM_TRANSPORT, friendlyError.source)
    }

    @Test
    fun byokErrorClassifierDistinguishesUpstreamResponseTransportAndAdapterFailures() {
        val upstreamResponseError = ByokForwardHandler.classifyErrorSource(
            NeutralStreamChunk.Error(
                "stream error: stream disconnected before completion: stream closed before response.completed",
                502,
                source = StreamErrorSource.STUDIO_ADAPTER
            )
        )
        val transportError = ByokForwardHandler.classifyErrorSource(
            NeutralStreamChunk.Error("OpenAI Responses stream ended before completion", 502)
        )
        val adapterError = ByokForwardHandler.classifyErrorSource(
            NeutralStreamChunk.Error("Invalid OpenAI Responses stream event", 502)
        )

        assertEquals(StreamErrorSource.UPSTREAM_RESPONSE, upstreamResponseError.source)
        assertEquals(StreamErrorSource.UPSTREAM_TRANSPORT, transportError.source)
        assertEquals(StreamErrorSource.STUDIO_ADAPTER, adapterError.source)
    }

    @Test
    fun testRetryableStatusCodes() {
        assertTrue(ByokForwardHandler.isRetryableError(500))
        assertTrue(ByokForwardHandler.isRetryableError(502))
        assertTrue(ByokForwardHandler.isRetryableError(503))
        assertTrue(ByokForwardHandler.isRetryableError(504))
        assertTrue(ByokForwardHandler.isRetryableError(525))
        assertTrue(ByokForwardHandler.isRetryableError(429))
        assertTrue(ByokForwardHandler.isRetryableError(408))
        assertTrue(ByokForwardHandler.isRetryableError(499))

        assertFalse(ByokForwardHandler.isRetryableError(400))
        assertFalse(ByokForwardHandler.isRetryableError(401))
        assertFalse(ByokForwardHandler.isRetryableError(403))
        assertFalse(ByokForwardHandler.isRetryableError(404))
        assertFalse(ByokForwardHandler.isRetryableError(501))

        val tlsEofError = NeutralStreamChunk.Error(
            "OpenAI API error (500): Post \"https://chatgpt.com/backend-api/codex/responses\": utls: TLS handshake: EOF",
            500
        )
        assertTrue(ByokForwardHandler.isRetryableError(tlsEofError))

        val socketError = NeutralStreamChunk.Error("connection reset by peer", 502)
        assertTrue(ByokForwardHandler.isRetryableError(socketError))

        val adapterError = NeutralStreamChunk.Error(
            "Invalid Anthropic response",
            502,
            source = StreamErrorSource.STUDIO_ADAPTER
        )
        assertFalse(ByokForwardHandler.isRetryableError(adapterError))
        assertFalse(
            ByokForwardHandler.isRetryableError(
                NeutralStreamChunk.Error(
                    "Anthropic API error (401): invalid key",
                    401,
                    source = StreamErrorSource.UPSTREAM_RESPONSE
                )
            )
        )
    }

    @Test
    fun emptyResponseRetryRequiresUncommittedAttemptAndBothBudgets() {
        val empty = NeutralStreamChunk.Error(
            "empty_upstream_response: 上游未返回可交付结果",
            502,
            source = StreamErrorSource.UPSTREAM_RESPONSE
        )
        assertTrue(ByokForwardHandler.canRetryAttempt(empty, false, 1, 3, 0))
        assertFalse(ByokForwardHandler.canRetryAttempt(empty, true, 1, 3, 0))
        assertFalse(ByokForwardHandler.canRetryAttempt(empty, false, 2, 3, 1))
        assertFalse(ByokForwardHandler.canRetryAttempt(empty, false, 1, 0, 0))
        assertFalse(ByokForwardHandler.canRetryAttempt(empty, false, 4, 3, 0))

        for (error in listOf(
            empty.copy(source = StreamErrorSource.STUDIO_ADAPTER),
            empty.copy(source = StreamErrorSource.STUDIO_PROXY),
            empty.copy(statusCode = 401),
            empty.copy(statusCode = 422, message = "truncated_upstream_response: max_tokens"),
            empty.copy(statusCode = 422, message = "blocked_upstream_response: safety")
        )) {
            assertFalse(ByokForwardHandler.canRetryAttempt(error, false, 1, 3, 0))
        }
        val transport = empty.copy(message = "connection reset", source = StreamErrorSource.UPSTREAM_TRANSPORT)
        assertTrue(ByokForwardHandler.canRetryAttempt(transport, false, 2, 3, 1))
    }

    @Test
    fun explicitProtocolErrorsRemainRetryable() {
        val errors = listOf(
            OpenAiChatCompletionsCodec.parseChunk(
                """{"error":{"code":429,"message":"Resource exhausted"}}"""
            ).getOrThrow().single() as NeutralStreamChunk.Error,
            AnthropicAdapter().parseEvent(
                """{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}"""
            ).getOrThrow().chunks.single() as NeutralStreamChunk.Error,
            GeminiAdapter().parseResponse(
                """{"error":{"code":429,"message":"Resource exhausted"}}"""
            ).getOrThrow().single() as NeutralStreamChunk.Error
        )
        errors.forEach { error ->
            val classified = ByokForwardHandler.classifyErrorSource(error)
            assertEquals(StreamErrorSource.UPSTREAM_RESPONSE, classified.source)
            assertTrue(ByokForwardHandler.canRetryAttempt(classified, false, 1, 2, 0))
        }
    }

    @Test
    fun requestCancellationAndDownstreamFailureNeverRetryOrChangeSource() {
        for (source in listOf(StreamErrorSource.REQUEST_CANCELLED, StreamErrorSource.DOWNSTREAM_TRANSPORT)) {
            for (status in listOf(499, 502)) {
                val error = NeutralStreamChunk.Error("connection reset", status, source = source)
                assertEquals(source, ByokForwardHandler.classifyErrorSource(error).source)
                assertFalse(ByokForwardHandler.isRetryableError(error))
                assertFalse(ByokForwardHandler.canRetryAttempt(error, false, 1, 3, 0))
            }
        }
    }

    @Test
    fun testExponentialBackoffWithJitter() {
        val delay1 = ByokForwardHandler.calculateBackoff(1, 500L)
        val delay2 = ByokForwardHandler.calculateBackoff(2, 500L)
        val delay3 = ByokForwardHandler.calculateBackoff(3, 500L)

        assertTrue(delay1 in 350L..650L)
        assertTrue(delay2 in 700L..1300L)
        assertTrue(delay3 in 1400L..2600L)
    }

    @Test
    fun testProviderRetryDefaults() {
        val provider = Provider(id = "test-provider", name = "Test")
        assertEquals(2, provider.maxRetries)
        assertEquals(500L, provider.retryDelayMs)
    }
}
