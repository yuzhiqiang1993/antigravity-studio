package com.yuzhiqiang.antigravity.proxy.encoder

import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class ResponseEncoderTest {

    @Test
    fun errorFramesIdentifySourceInBothHostEnvelopes() {
        val labels = mapOf(
            StreamErrorSource.UPSTREAM_RESPONSE to "上游返回错误",
            StreamErrorSource.UPSTREAM_TRANSPORT to "上游连接异常",
            StreamErrorSource.UPSTREAM_PROTOCOL to "上游响应格式异常",
            StreamErrorSource.STUDIO_ADAPTER to "Studio 协议适配异常",
            StreamErrorSource.STUDIO_PROXY to "Studio 代理内部异常",
            StreamErrorSource.REQUEST_CANCELLED to "请求取消",
            StreamErrorSource.DOWNSTREAM_TRANSPORT to "下游连接异常"
        )
        for (wrapped in listOf(false, true)) {
            for ((source, label) in labels) {
                val frames = ResponseEncoder.newStreamEncoder(wrapped)
                    .encode(NeutralStreamChunk.Error("test error", 502, source = source)).joinToString("")
                assertTrue(frames.contains("[$label (502)]: test error"))
                assertTrue(frames.contains("\"source\":\"${source.name}\""))
                assertTrue(frames.contains("\"finishReason\":\"OTHER\""))
            }
        }
    }

    @Test
    fun responseEncoderKeepsProviderCandidateIndex() {
        val body = ResponseEncoder.encodeChunksToGeminiJson(
            listOf(
                NeutralStreamChunk.TextDelta("answer", choiceIndex = 4),
                NeutralStreamChunk.Completed("STOP", choiceIndex = 4)
            )
        )

        assertTrue(body.contains("\"index\":4"))
        assertTrue(body.contains("\"text\":\"answer\""))
    }

    @Test
    fun proxyErrorsStayTopLevelOnCloudCodeRoutes() {
        val body = ResponseEncoder.encodeErrorToGeminiJson("stream interrupted", 502, cloudCodeEnvelope = true)
        assertTrue(body.contains("\"error\""))
        assertTrue(!body.contains("\"response\""))
        assertTrue(body.contains("\"category\":\"stream_interrupted\""))
    }

    @Test
    fun streamEncoderKeepsAllCandidatesUntilTheUpstreamStreamEnds() {
        val encoder = ResponseEncoder.newStreamEncoder()
        assertTrue(
            encoder.encode(NeutralStreamChunk.TextDelta("first", choiceIndex = 2))
                .single()
                .contains("\"index\":2")
        )
        assertTrue(encoder.encode(NeutralStreamChunk.Completed("stop", choiceIndex = 2)).isEmpty())
        assertTrue(
            encoder.encode(NeutralStreamChunk.TextDelta("second", choiceIndex = 7))
                .single()
                .contains("\"index\":7")
        )
        assertTrue(encoder.encode(NeutralStreamChunk.Completed("length", choiceIndex = 7)).isEmpty())

        val endFrames = encoder.finish()
        assertEquals(2, endFrames.size)
        assertTrue(endFrames[0].contains("\"index\":2"))
        assertTrue(endFrames[0].contains("\"finishReason\":\"STOP\""))
        assertTrue(endFrames[0].contains("\"index\":7"))
        assertTrue(endFrames[0].contains("\"finishReason\":\"MAX_TOKENS\""))
        assertEquals("data: [DONE]\n\n", endFrames[1])
        assertTrue(encoder.finish().isEmpty())
    }

    @Test
    fun streamEncoderAttachesFinalUsageToFinishFrame() {
        val encoder = ResponseEncoder.newStreamEncoder()
        encoder.encode(NeutralStreamChunk.TextDelta("answer", choiceIndex = 2))
        encoder.encode(
            NeutralStreamChunk.Completed(
                finishReason = "stop",
                choiceIndex = 2
            )
        )
        encoder.encode(
            NeutralStreamChunk.Completed(
                usage = NeutralUsage(
                    inputTokens = 7,
                    outputTokens = 4,
                    cacheReadTokens = 3,
                    reasoningTokens = 5
                ),
                choiceIndex = 2
            )
        )

        val frame = encoder.finish().first()
        assertTrue(frame.contains("\"index\":2"))
        assertTrue(frame.contains("\"text\":\"\""))
        assertTrue(frame.contains("\"promptTokenCount\":10"))
        assertTrue(frame.contains("\"candidatesTokenCount\":4"))
        assertTrue(frame.contains("\"thoughtsTokenCount\":5"))
        assertTrue(frame.contains("\"totalTokenCount\":19"))
    }

    @Test
    fun geminiUsageKeepsUnattributedTokensOnlyInReportedTotal() {
        val body = ResponseEncoder.encodeChunksToGeminiJson(
            listOf(
                NeutralStreamChunk.TextDelta("answer"),
                NeutralStreamChunk.Completed(
                    usage = NeutralUsage(
                        inputTokens = 10,
                        outputTokens = 5,
                        unattributedTokens = 5,
                        totalTokens = 20
                    )
                )
            )
        )

        assertTrue(body.contains("\"promptTokenCount\":10"))
        assertTrue(body.contains("\"candidatesTokenCount\":5"))
        assertTrue(body.contains("\"totalTokenCount\":20"))
        assertTrue(!body.contains("unattributed", ignoreCase = true))
    }

    @Test
    fun streamEncoderEmitsErrorTextAndFinishReasonOnStreamError() {
        val encoder = ResponseEncoder.newStreamEncoder(cloudCodeEnvelope = false)
        val frames = encoder.encode(
            NeutralStreamChunk.Error(
                "stream disconnected before completion: stream closed before response.completed",
                502
            )
        )
        // 1. 必须包含标准 error 帧
        assertTrue(frames.any { it.contains("\"code\":502") && it.contains("stream disconnected") })
        // 2. 必须包含可见的候选文本帧，供客户端界面展示错误
        assertTrue(frames.any { it.contains("[Studio 代理内部异常 (502)]") })
        // 3. 必须包含 finishReason 为 OTHER 的 Candidate 结束帧，使客户端状态机结束生成
        assertTrue(frames.any { it.contains("\"finishReason\":\"OTHER\"") })
        // 4. 标准流下必须包含 [DONE] 帧
        assertTrue(frames.any { it.contains("[DONE]") })
    }

    @Test
    fun streamEncoderWrapsErrorEnvelopeForCloudCode() {
        val encoder = ResponseEncoder.newStreamEncoder(cloudCodeEnvelope = true)
        val frames = encoder.encode(
            NeutralStreamChunk.Error(
                "upstream timeout",
                504
            )
        )
        // 包含带 response 包裹的错误及顶层错误
        assertTrue(frames.any { it.contains("\"response\"") && it.contains("\"code\":504") })
        assertTrue(frames.any { it.contains("\"error\"") && it.contains("\"code\":504") })
        assertTrue(frames.any { it.contains("[Studio 代理内部异常 (504)]") })
        assertTrue(frames.any { it.contains("\"finishReason\":\"OTHER\"") })
    }

    @Test
    fun responseMetadataOverridesRequestedProviderModelId() {
        val body = ResponseEncoder.encodeChunksToGeminiJson(
            chunks = listOf(
                NeutralStreamChunk.ResponseMetadata("provider-response-model"),
                NeutralStreamChunk.TextDelta("answer"),
                NeutralStreamChunk.Completed()
            ),
            modelVersion = "requested-provider-model"
        )

        assertTrue(body.contains("\"modelVersion\":\"provider-response-model\""))
        assertTrue(!body.contains("requested-provider-model"))
    }

    @Test
    fun testCloudCodeErrorFrameAlwaysContainsCandidates() {
        val encoder = ResponseEncoder.newStreamEncoder(cloudCodeEnvelope = true)
        val frames = encoder.encode(
            NeutralStreamChunk.Error(
                "stream disconnected before completion: stream closed before response.completed",
                502
            )
        )
        // 验证所有发送给 Cloud Code 的数据帧都必须含有 candidates，杜绝 IDE 前端 TypeError: Cannot read properties of undefined
        val dataFrames = frames.filter { it.startsWith("data:") && !it.contains("[DONE]") }
        assertTrue(dataFrames.isNotEmpty())
        dataFrames.forEach { frame ->
            assertTrue(frame.contains("\"candidates\""), "Frame must contain candidates array: $frame")
        }
    }
    @Test
    fun completedToolEmitsOnceAndRetainsCandidateAndUsage() {
        val encoder = ResponseEncoder.newStreamEncoder()
        assertTrue(encoder.encode(NeutralStreamChunk.ToolCallDelta(0, "id", "search", "{", choiceIndex = 3)).isEmpty())
        val frames = encoder.encode(NeutralStreamChunk.ToolCallDelta(0, null, null, "}", choiceIndex = 3, isComplete = true))
        assertEquals(1, frames.size)
        assertTrue(frames.single().contains("\"index\":3"))
        assertTrue(frames.single().contains("\"args\":{}"))
        assertEquals(1, encoder.emittedToolCallCount)
        assertTrue(encoder.encode(NeutralStreamChunk.ToolCallDelta(0, "id", "search", "", choiceIndex = 3, isComplete = true)).isEmpty())
        assertTrue(encoder.encode(NeutralStreamChunk.Completed("stop", choiceIndex = 3)).isEmpty())
        encoder.encode(NeutralStreamChunk.Completed(finishReason = null, usage = NeutralUsage(inputTokens = 7)))
        val end = encoder.finish()
        assertTrue(end.none { it.contains("functionCall") })
        assertTrue(end.first().contains("\"finishReason\":\"TOOL_CALL\""))
        assertTrue(end.first().contains("\"promptTokenCount\":7"))
        assertEquals("data: [DONE]\n\n", end.last())
    }

    @Test
    fun candidateCompletionFlushesOnlyItsToolsAndUsageDoesNotFlush() {
        val encoder = ResponseEncoder.newStreamEncoder()
        encoder.encode(NeutralStreamChunk.ToolCallDelta(0, "a", "first", "", choiceIndex = 2))
        encoder.encode(NeutralStreamChunk.ToolCallDelta(0, "b", "second", "{}", choiceIndex = 7))
        assertTrue(encoder.encode(NeutralStreamChunk.Completed(finishReason = null, usage = NeutralUsage(inputTokens = 1))).isEmpty())
        val first = encoder.encode(NeutralStreamChunk.Completed("tool_calls", choiceIndex = 2))
        assertEquals(1, first.size)
        assertTrue(first.single().contains("\"args\":{}"))
        assertTrue(first.single().contains("first"))
        val second = encoder.encode(NeutralStreamChunk.ToolCallDelta(0, null, null, "", choiceIndex = 7, isComplete = true))
        assertTrue(second.single().contains("second"))
        assertEquals(2, encoder.emittedToolCallCount)
        assertTrue(encoder.finish().none { it.contains("functionCall") })
    }

    @Test
    fun invalidCompletedArgumentsFailExplicitly() {
        for (arguments in listOf("{", "[]", "null")) {
            val encoder = ResponseEncoder.newStreamEncoder()
            val frames = encoder.encode(NeutralStreamChunk.ToolCallDelta(0, "id", "search", arguments, isComplete = true))
            assertEquals(502, encoder.failureStatusCode)
            assertEquals(0, encoder.emittedToolCallCount)
            assertTrue(frames.any { it.contains("\"error\"") })
            assertTrue(frames.none { it.contains("functionCall") })
        }
    }

    @Test
    fun completedToolRejectsLaterArgumentsOrConflictingMetadata() {
        for (late in listOf(
            NeutralStreamChunk.ToolCallDelta(0, null, null, "{}"),
            NeutralStreamChunk.ToolCallDelta(0, "other", null, "", isComplete = true),
            NeutralStreamChunk.ToolCallDelta(0, null, "other", "", isComplete = true)
        )) {
            val encoder = ResponseEncoder.newStreamEncoder()
            encoder.encode(NeutralStreamChunk.ToolCallDelta(0, "id", "search", "{}", isComplete = true))
            assertTrue(encoder.encode(late).any { it.contains("\"error\"") })
            assertEquals(502, encoder.failureStatusCode)
            assertEquals(1, encoder.emittedToolCallCount)
        }
    }

}
