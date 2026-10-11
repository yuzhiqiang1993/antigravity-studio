package com.yuzhiqiang.antigravity.proxy.adapters

import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class OpenAiResponsesSnapshotTest {
    @Test
    fun incompleteSnapshotPreservesExplicitlyCompletedToolsInBothModes() {
        val response = """{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[{"type":"function_call","status":"completed","id":"item","call_id":"call","name":"ping","arguments":"{}"}]}"""
        val event = """{"type":"response.incomplete","response":$response}"""
        val state = OpenAiResponsesCodec.StreamState()
        for (chunks in listOf(
            OpenAiResponsesCodec.parseNonStreamingResponse(response).getOrThrow(),
            parse(event, state)
        )) {
            val tool = chunks.filterIsInstance<NeutralStreamChunk.ToolCallDelta>().single()
            assertEquals("call", tool.id)
            assertEquals("ping", tool.name)
            assertTrue(tool.isComplete)
            assertEquals("max_output_tokens", chunks.filterIsInstance<NeutralStreamChunk.Completed>().single().finishReason)
            val body = com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder
                .encodeChunksToGeminiJsonResult(chunks).getOrThrow()
            assertTrue(body.contains("functionCall"))
            assertTrue(body.contains("\"finishReason\":\"MAX_TOKENS\""))
        }
        assertTrue(parse(event, state).isEmpty())
        for (status in listOf("incomplete", "in_progress", "failed", "unknown")) {
            val pending = response.replace("\"status\":\"completed\"", "\"status\":\"$status\"")
            assertTrue(OpenAiResponsesCodec.parseNonStreamingResponse(pending).getOrThrow()
                .none { it is NeutralStreamChunk.ToolCallDelta })
            assertTrue(parse("""{"type":"response.incomplete","response":$pending}""")
                .none { it is NeutralStreamChunk.ToolCallDelta })
        }
        for (invalid in listOf(
            response.replace("\"arguments\":\"{}\"", "\"arguments\":\"[]\""),
            response.replace("\"call_id\":\"call\",", "")
        )) {
            assertTrue(OpenAiResponsesCodec.parseNonStreamingResponse(invalid).isFailure)
            assertTrue(OpenAiResponsesCodec.parseStreamEvent(
                """{"type":"response.incomplete","response":$invalid}""", OpenAiResponsesCodec.StreamState()
            ).isFailure)
        }
    }

    @Test
    fun completedOnlyRestoresTextRefusalAndUsage() {
        val chunks = parse("""{"type":"response.completed","response":{"model":"upstream","output":[{"type":"message","id":"msg","content":[{"type":"output_text","text":"回答"},{"type":"refusal","refusal":"无法提供更多"}]}],"usage":{"input_tokens":3,"output_tokens":4}}}""")
        assertEquals(listOf("回答", "无法提供更多"), texts(chunks))
        assertEquals("upstream", chunks.filterIsInstance<NeutralStreamChunk.ResponseMetadata>().single().responseModelId)
        val completed = chunks.filterIsInstance<NeutralStreamChunk.Completed>().single()
        assertEquals("stop", completed.finishReason)
        assertEquals(3L, completed.usage?.inputTokens)
        assertEquals(4L, completed.usage?.outputTokens)
        assertTrue(chunks.filterIsInstance<NeutralStreamChunk.TextDelta>().all { it.choiceIndex == 0 })
    }

    @Test
    fun incrementalTextIsImmediateAndDoneSnapshotsOnlyFillSuffixOnce() {
        val state = OpenAiResponsesCodec.StreamState()
        val delta = parse("""{"type":"response.output_text.delta","item_id":"msg","output_index":0,"content_index":0,"delta":"你"}""", state)
        assertEquals(listOf("你"), texts(delta))
        val done = """{"type":"response.output_text.done","item_id":"msg","content_index":0,"text":"你好"}"""
        assertEquals(listOf("好"), texts(parse(done, state)))
        assertTrue(parse(done, state).isEmpty())
        val itemDone = """{"type":"response.output_item.done","output_index":0,"item":{"type":"message","id":"msg","content":[{"type":"output_text","text":"你好"}]}}"""
        assertTrue(parse(itemDone, state).isEmpty())
        val completed = """{"type":"response.completed","response":{"output":[{"type":"message","id":"msg","content":[{"type":"output_text","text":"你好"}]}]}}"""
        assertTrue(texts(parse(completed, state)).isEmpty())
        assertTrue(parse(completed, state).isEmpty())
    }

    @Test
    fun outputItemDoneAndFinalOutputBothFillPartialText() {
        for (end in listOf(
            """{"type":"response.output_item.done","output_index":0,"item":{"type":"message","id":"msg","content":[{"type":"output_text","text":"前后"}]}}""",
            """{"type":"response.completed","response":{"output":[{"type":"message","id":"msg","content":[{"type":"output_text","text":"前后"}]}]}}"""
        )) {
            val state = OpenAiResponsesCodec.StreamState()
            parse("""{"type":"response.output_text.delta","item_id":"msg","content_index":0,"delta":"前"}""", state)
            assertEquals(listOf("后"), texts(parse(end, state)))
        }
    }

    @Test
    fun refusalDoneFillsSuffixWithoutTurningItIntoReasoning() {
        val state = OpenAiResponsesCodec.StreamState()
        parse("""{"type":"response.refusal.delta","output_index":0,"content_index":0,"delta":"无法"}""", state)
        val chunks = parse("""{"type":"response.refusal.done","output_index":0,"content_index":0,"refusal":"无法协助"}""", state)
        assertEquals(listOf("协助"), texts(chunks))
        assertTrue(chunks.none { it is NeutralStreamChunk.ReasoningDelta })
    }

    @Test
    fun itemIdsOutputIndicesAndContentIndicesDoNotMixCandidates() {
        val state = OpenAiResponsesCodec.StreamState()
        parse("""{"type":"response.output_item.added","output_index":1,"item":{"type":"message","id":"second"}}""", state)
        parse("""{"type":"response.output_text.delta","item_id":"second","content_index":1,"delta":"乙"}""", state)
        parse("""{"type":"response.output_text.delta","item_id":"first","output_index":0,"content_index":0,"delta":"甲"}""", state)
        val chunks = parse("""{"type":"response.completed","response":{"output":[{"type":"message","id":"first","content":[{"type":"output_text","text":"甲一"}]},{"type":"message","id":"second","content":[{"type":"output_text","text":"新内容"},{"type":"output_text","text":"乙二"}]}]}}""", state)
        assertEquals(listOf("一", "新内容", "二"), texts(chunks))
        assertTrue(chunks.filterIsInstance<NeutralStreamChunk.TextDelta>().all { it.choiceIndex == 0 })
    }

    @Test
    fun conflictingSnapshotAndMismatchedIdentityFailInsteadOfReplaying() {
        val state = OpenAiResponsesCodec.StreamState()
        parse("""{"type":"response.output_text.delta","item_id":"a","output_index":0,"content_index":0,"delta":"前"}""", state)
        for (event in listOf(
            """{"type":"response.output_text.done","item_id":"a","output_index":0,"content_index":0,"text":"其他"}""",
            """{"type":"response.output_text.done","item_id":"b","output_index":0,"content_index":0,"text":"前后"}""",
            """{"type":"response.output_text.done","item_id":"a","output_index":1,"content_index":0,"text":"前后"}"""
        )) assertTrue(OpenAiResponsesCodec.parseStreamEvent(event, state).isFailure)
        assertEquals(listOf("后"), texts(parse("""{"type":"response.output_text.done","item_id":"a","output_index":0,"content_index":0,"text":"前后"}""", state)))
    }

    @Test
    fun unidentifiableDeltaRemainsLowLatencyButCannotBeGuessedIntoFinalItem() {
        val state = OpenAiResponsesCodec.StreamState()
        assertEquals(listOf("前"), texts(parse("""{"type":"response.output_text.delta","delta":"前"}""", state)))
        assertTrue(OpenAiResponsesCodec.parseStreamEvent("""{"type":"response.completed","response":{"output":[{"type":"message","id":"msg","content":[{"type":"output_text","text":"前后"}]}]}}""", state).isFailure)
    }

    @Test
    fun missingContentIndexCanMatchOnlySingleFinalPart() {
        for (parts in listOf(
            """[{"type":"output_text","text":"前后"}]""",
            """[{"type":"output_text","text":"前后"},{"type":"output_text","text":"另一段"}]"""
        )) {
            val state = OpenAiResponsesCodec.StreamState()
            parse("""{"type":"response.output_text.delta","output_index":0,"delta":"前"}""", state)
            val result = OpenAiResponsesCodec.parseStreamEvent("""{"type":"response.output_item.done","output_index":0,"item":{"type":"message","content":$parts}}""", state)
            if (parts.contains("另一段")) assertTrue(result.isFailure)
            else assertEquals(listOf("后"), texts(result.getOrThrow()))
        }
    }

    @Test
    fun finalToolSnapshotFillsMissingArgumentsAndCompletesExactlyOnce() {
        val state = OpenAiResponsesCodec.StreamState()
        parse("""{"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","id":"item","call_id":"call","name":"ping"}}""", state)
        val delta = parse("""{"type":"response.function_call_arguments.delta","item_id":"item","delta":"{"}""", state).single() as NeutralStreamChunk.ToolCallDelta
        assertFalse(delta.isComplete)
        val completed = """{"type":"response.completed","response":{"output":[{"type":"function_call","id":"item","call_id":"call","name":"ping","arguments":"{}"}]}}"""
        val chunks = parse(completed, state)
        val tool = chunks.filterIsInstance<NeutralStreamChunk.ToolCallDelta>().single()
        assertEquals("}", tool.argsText)
        assertEquals("call", tool.id)
        assertTrue(tool.isComplete)
        assertEquals("tool_call", chunks.filterIsInstance<NeutralStreamChunk.Completed>().single().finishReason)
        assertTrue(parse(completed, state).isEmpty())
        assertTrue(OpenAiResponsesCodec.parseStreamEvent(completed.replace("ping", "other"), state).isFailure)
    }

    @Test
    fun globalCompletionConfirmsOnlyValidPendingToolsWithoutItemDone() {
        for (arguments in listOf("{}", "{")) {
            val state = OpenAiResponsesCodec.StreamState()
            parse("""{"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","id":"item","call_id":"call","name":"ping"}}""", state)
            parse("""{"type":"response.function_call_arguments.delta","item_id":"item","delta":"$arguments"}""", state)
            val result = OpenAiResponsesCodec.parseStreamEvent("""{"type":"response.completed","response":{"output":[]}}""", state)
            if (arguments == "{") assertTrue(result.isFailure)
            else {
                val tool = result.getOrThrow().filterIsInstance<NeutralStreamChunk.ToolCallDelta>().single()
                assertTrue(tool.isComplete)
                assertEquals("", tool.argsText)
            }
        }
        val state = OpenAiResponsesCodec.StreamState()
        parse("""{"type":"response.output_item.done","output_index":0,"item":{"type":"function_call","status":"incomplete","call_id":"call","name":"ping","arguments":"{}"}}""", state)
        assertTrue(OpenAiResponsesCodec.parseStreamEvent("""{"type":"response.completed"}""", state).isFailure)
    }

    @Test
    fun indexedAndIdOnlyContentCannotBeMergedWithoutAnExplicitBridge() {
        val state = OpenAiResponsesCodec.StreamState()
        parse("""{"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"前"}""", state)
        assertTrue(OpenAiResponsesCodec.parseStreamEvent("""{"type":"response.output_text.done","item_id":"unknown","content_index":0,"text":"前后"}""", state).isFailure)
    }

    @Test
    fun finalOnlyToolRequiresCallIdNameAndCompleteObjectArguments() {
        val valid = """{"type":"function_call","id":"item","call_id":"call","name":"ping","arguments":"{}"}"""
        val tool = parse("""{"type":"response.completed","response":{"output":[$valid]}}""").filterIsInstance<NeutralStreamChunk.ToolCallDelta>().single()
        assertTrue(tool.isComplete)
        assertEquals("{}", tool.argsText)
        for (item in listOf(
            valid.replace("\"call_id\":\"call\",", ""),
            valid.replace("\"name\":\"ping\",", ""),
            valid.replace("{}", "{"),
            valid.replace("{}", "[]"),
            valid.replace(",\"arguments\":\"{}\"", "")
        )) {
            assertTrue(OpenAiResponsesCodec.parseStreamEvent("""{"type":"response.completed","response":{"output":[$item]}}""", OpenAiResponsesCodec.StreamState()).isFailure)
            assertTrue(OpenAiResponsesCodec.parseNonStreamingResponse("""{"output":[$item]}""").isFailure)
        }
    }

    @Test
    fun incompleteKeepsTextAndReasonButNeverCompletesPendingTool() {
        val state = OpenAiResponsesCodec.StreamState()
        parse("""{"type":"response.output_item.added","output_index":1,"item":{"type":"function_call","id":"tool","call_id":"call","name":"ping"}}""", state)
        parse("""{"type":"response.function_call_arguments.delta","item_id":"tool","delta":"{}"}""", state)
        val response = """{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[{"type":"message","content":[{"type":"output_text","text":"部分答案"}]},{"type":"function_call","id":"tool","call_id":"call","name":"ping","arguments":"{}"}]}"""
        val chunks = parse("""{"type":"response.incomplete","response":$response}""", state)
        assertEquals(listOf("部分答案"), texts(chunks))
        assertEquals("max_output_tokens", chunks.filterIsInstance<NeutralStreamChunk.Completed>().single().finishReason)
        assertTrue(chunks.none { it is NeutralStreamChunk.ToolCallDelta })
        assertTrue(OpenAiResponsesCodec.parseNonStreamingResponse(response).getOrThrow().none { it is NeutralStreamChunk.ToolCallDelta })
        assertTrue(parse("""{"type":"response.output_item.done","output_index":0,"item":{"type":"function_call","status":"incomplete","call_id":"call","name":"ping","arguments":"{}"}}""").none { it is NeutralStreamChunk.ToolCallDelta })
    }

    @Test
    fun failedDoesNotUseFinalOutputToUpgradeToSuccess() {
        val response = """{"status":"failed","error":{"message":"上游失败"},"output":[{"type":"message","content":[{"type":"output_text","text":"不应恢复"}]}]}"""
        for (chunks in listOf(
            parse("""{"type":"response.failed","response":$response}"""),
            OpenAiResponsesCodec.parseNonStreamingResponse(response).getOrThrow()
        )) {
            val error = chunks.single() as NeutralStreamChunk.Error
            assertEquals(StreamErrorSource.UPSTREAM_RESPONSE, error.source)
            assertEquals("上游失败", error.message)
        }
    }

    @Test
    fun publicReasoningIsDeduplicatedAndEncryptedContentIsNotRead() {
        val state = OpenAiResponsesCodec.StreamState()
        parse("""{"type":"response.reasoning_summary_text.delta","item_id":"rs","output_index":0,"summary_index":0,"delta":"公开"}""", state)
        val completed = """{"type":"response.completed","response":{"output":[{"type":"reasoning","id":"rs","summary":[{"type":"summary_text","text":"公开摘要"}],"encrypted_content":{"not":"text"}}]}}"""
        val chunks = parse(completed, state)
        assertEquals(listOf("摘要"), chunks.filterIsInstance<NeutralStreamChunk.ReasoningDelta>().map { it.thinkingText })
        assertTrue(texts(chunks).isEmpty())
        assertTrue(parse(completed, state).isEmpty())
        val encryptedOnly = parse("""{"type":"response.completed","response":{"output":[{"type":"reasoning","encrypted_content":"secret"}]}}""")
        assertTrue(encryptedOnly.none { it is NeutralStreamChunk.TextDelta || it is NeutralStreamChunk.ReasoningDelta })
    }

    @Test
    fun unsupportedSideEffectOutputsAndEventsAreExplicitAdapterErrors() {
        for (event in listOf(
            """{"type":"response.web_search_call.in_progress","output_index":0}""",
            """{"type":"response.output_item.added","output_index":0,"item":{"type":"web_search_call","id":"search"}}""",
            """{"type":"response.completed","response":{"output":[{"type":"web_search_call","id":"search","status":"completed"}]}}"""
        )) {
            val error = parse(event).single() as NeutralStreamChunk.Error
            assertEquals(StreamErrorSource.STUDIO_ADAPTER, error.source)
        }
        val error = OpenAiResponsesCodec.parseNonStreamingResponse("""{"output":[{"type":"computer_call"}]}""").getOrThrow().single() as NeutralStreamChunk.Error
        assertEquals(StreamErrorSource.STUDIO_ADAPTER, error.source)
    }

    @Test
    fun topLevelErrorKeepsUpstreamMessageAndSource() {
        val error = parse("""{"type":"error","code":"server_error","message":"upstream exploded","param":null,"sequence_number":1}""")
            .single() as NeutralStreamChunk.Error
        assertEquals("upstream exploded", error.message)
        assertEquals(502, error.statusCode)
        assertEquals(StreamErrorSource.UPSTREAM_RESPONSE, error.source)
    }

    @Test
    fun finalSnapshotCannotReplaceTheNameOfAnIdentifiedTool() {
        val state = OpenAiResponsesCodec.StreamState()
        parse("""{"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","id":"item","call_id":"call","name":"search"}}""", state)
        val replacement = """{"type":"response.completed","response":{"output":[{"type":"function_call","id":"item","call_id":"call","name":"delete_file","arguments":"{}"}]}}"""
        assertTrue(OpenAiResponsesCodec.parseStreamEvent(replacement, state).isFailure)
        val original = parse(replacement.replace("delete_file", "search"), state)
            .filterIsInstance<NeutralStreamChunk.ToolCallDelta>().single()
        assertEquals("search", original.name)
        assertTrue(original.isComplete)
    }

    @Test
    fun nonObjectPayloadReturnsGracefulFailure() {
        assertTrue(OpenAiResponsesCodec.parseNonStreamingResponse("\"not an object\"").isFailure)
        assertTrue(OpenAiResponsesCodec.parseNonStreamingResponse("[1, 2, 3]").isFailure)
        assertTrue(OpenAiResponsesCodec.parseStreamEvent("\"not an object\"", OpenAiResponsesCodec.StreamState()).isFailure)
        assertTrue(OpenAiResponsesCodec.parseStreamEvent("[1, 2, 3]", OpenAiResponsesCodec.StreamState()).isFailure)
    }

    @Test
    fun malformedOutputDoesNotCrashWithClassCast() {
        val nonArrayOutput = """{"status":"completed","output":"invalid"}"""
        val chunks = OpenAiResponsesCodec.parseNonStreamingResponse(nonArrayOutput).getOrThrow()
        assertTrue(chunks.any { it is NeutralStreamChunk.Completed })

        val invalidElementOutput = """{"status":"completed","output":["not-an-object"]}"""
        val chunks2 = OpenAiResponsesCodec.parseNonStreamingResponse(invalidElementOutput).getOrThrow()
        assertTrue(chunks2.any { it is NeutralStreamChunk.Completed })
    }

    @Test
    fun keepaliveAndPingEventsAreSilentlyIgnoredWithoutError() {
        val state = OpenAiResponsesCodec.StreamState()
        for (type in listOf("keepalive", "response.keepalive", "ping", "response.ping")) {
            val chunks = parse("""{"type":"$type"}""", state)
            assertTrue(chunks.isEmpty())
            assertEquals(1, state.eventCounts[type])
        }
    }

    @Test
    fun truncatedOrMalformedToolArgumentsAreClassifiedAsUpstreamProtocolError() {
        val truncatedEvent = """{"type":"response.output_item.done","output_index":0,"item":{"type":"function_call","call_id":"call_1","name":"write_to_file","arguments":"{\"path\":\"/test.md\","}}"""
        val failure = OpenAiResponsesCodec.parseStreamEvent(truncatedEvent, OpenAiResponsesCodec.StreamState()).exceptionOrNull()
        assertTrue(failure is OpenAiResponsesCodec.UpstreamToolArgumentsFormatException)
        assertTrue(failure.message!!.contains("write_to_file"))
        assertTrue(failure.message!!.contains("截断") || failure.message!!.contains("中断"))

        val errorChunk = OpenAiResponsesCodec.parsingError(failure)
        assertEquals(StreamErrorSource.UPSTREAM_PROTOCOL, errorChunk.source)
        assertEquals(502, errorChunk.statusCode)

        val classified = com.yuzhiqiang.antigravity.proxy.server.ByokForwardHandler.classifyErrorSource(errorChunk)
        assertEquals(StreamErrorSource.UPSTREAM_PROTOCOL, classified.source)

        val encoded = com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder.newStreamEncoder().encode(classified).joinToString("")
        assertTrue(encoded.contains("上游响应格式异常"))
        assertFalse(encoded.contains("Studio 协议适配异常"))
        assertTrue(encoded.contains("write_to_file"))
    }

    @Test
    fun streamInterruptedPendingToolOnResponseCompletedIsUpstreamProtocolError() {
        val state = OpenAiResponsesCodec.StreamState()
        // 收到工具元数据，但后续由于断流无参数 delta
        OpenAiResponsesCodec.parseStreamEvent(
            """{"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","call_id":"call_2","name":"run_command"}}""",
            state
        ).getOrThrow()
        // 上游断流收尾直接发送 completed
        val failure = OpenAiResponsesCodec.parseStreamEvent(
            """{"type":"response.completed","response":{"status":"completed","output":[]}}""",
            state
        ).exceptionOrNull()
        assertTrue(failure is OpenAiResponsesCodec.UpstreamProtocolException)

        val errorChunk = OpenAiResponsesCodec.parsingError(failure)
        assertEquals(StreamErrorSource.UPSTREAM_PROTOCOL, errorChunk.source)
        val classified = com.yuzhiqiang.antigravity.proxy.server.ByokForwardHandler.classifyErrorSource(errorChunk)
        assertEquals(StreamErrorSource.UPSTREAM_PROTOCOL, classified.source)
        val encoded = com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder.newStreamEncoder().encode(classified).joinToString("")
        assertTrue(encoded.contains("上游响应格式异常"))
        assertFalse(encoded.contains("Studio 协议适配异常"))
    }

    private fun parse(data: String, state: OpenAiResponsesCodec.StreamState = OpenAiResponsesCodec.StreamState()) =
        OpenAiResponsesCodec.parseStreamEvent(data, state).getOrThrow()

    private fun texts(chunks: List<NeutralStreamChunk>) = chunks.filterIsInstance<NeutralStreamChunk.TextDelta>().map { it.text }
}
