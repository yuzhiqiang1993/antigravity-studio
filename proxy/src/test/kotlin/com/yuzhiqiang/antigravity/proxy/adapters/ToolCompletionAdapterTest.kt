package com.yuzhiqiang.antigravity.proxy.adapters

import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ToolCompletionAdapterTest {
    @Test
    fun responsesWaitsForFinalMetadataAndDeduplicatesDone() {
        val state = OpenAiResponsesCodec.StreamState()
        fun parse(data: String) = OpenAiResponsesCodec.parseStreamEvent(data, state).getOrThrow()
            .filterIsInstance<NeutralStreamChunk.ToolCallDelta>()
        parse("""{"type":"response.output_item.added","output_index":2,"item":{"type":"function_call","id":"item_2","name":"early"}}""")
        val delta = parse("""{"type":"response.function_call_arguments.delta","output_index":2,"delta":"{\"city\":"}""")
        val args = parse("""{"type":"response.function_call_arguments.done","output_index":2,"arguments":"{\"city\":\"上海\"}"}""")
        assertFalse(delta.single().isComplete)
        assertFalse(args.single().isComplete)
        assertEquals("{\"city\":\"上海\"}", (delta + args).joinToString("") { it.argsText })
        val done = """{"type":"response.output_item.done","output_index":2,"item":{"type":"function_call","call_id":"final_id","name":"weather","arguments":"{\"city\":\"上海\"}"}}"""
        val tool = parse(done).single()
        assertTrue(tool.isComplete)
        assertEquals("final_id", tool.id)
        assertEquals("weather", tool.name)
        assertEquals("", tool.argsText)
        assertTrue(parse(done).isEmpty())
    }

    @Test
    fun responsesItemDoneWithoutArgumentsDoneCompletesEmptyTool() {
        val chunks = OpenAiResponsesCodec.parseStreamEvent(
            """{"type":"response.output_item.done","output_index":0,"item":{"type":"function_call","call_id":"empty","name":"ping","arguments":"{}"}}""",
            OpenAiResponsesCodec.StreamState()
        ).getOrThrow()
        val tool = chunks.single() as NeutralStreamChunk.ToolCallDelta
        assertEquals("{}", tool.argsText)
        assertTrue(tool.isComplete)
    }

    @Test
    fun responsesArgumentsDoneAloneRemainsPendingAndDoesNotDuplicateArguments() {
        val state = OpenAiResponsesCodec.StreamState()
        val event = """{"type":"response.function_call_arguments.done","output_index":0,"arguments":"{}"}"""
        val tool = OpenAiResponsesCodec.parseStreamEvent(event, state).getOrThrow().single() as NeutralStreamChunk.ToolCallDelta
        assertEquals("{}", tool.argsText)
        assertFalse(tool.isComplete)
        assertTrue(OpenAiResponsesCodec.parseStreamEvent(event, state).getOrThrow().isEmpty())
    }

    @Test
    fun responsesItemDoneFillsRemainingArgumentsWithoutArgumentsDone() {
        val state = OpenAiResponsesCodec.StreamState()
        OpenAiResponsesCodec.parseStreamEvent(
            """{"type":"response.function_call_arguments.delta","output_index":0,"delta":"{"}""", state
        ).getOrThrow()
        val tool = OpenAiResponsesCodec.parseStreamEvent(
            """{"type":"response.output_item.done","output_index":0,"item":{"type":"function_call","call_id":"empty","name":"ping","arguments":"{}"}}""", state
        ).getOrThrow().single() as NeutralStreamChunk.ToolCallDelta
        assertEquals("}", tool.argsText)
        assertTrue(tool.isComplete)
    }

    @Test
    fun responsesRejectsConflictingFinalArguments() {
        val state = OpenAiResponsesCodec.StreamState()
        OpenAiResponsesCodec.parseStreamEvent(
            """{"type":"response.function_call_arguments.delta","output_index":0,"delta":"{\"a\":"}""", state
        ).getOrThrow()
        assertTrue(OpenAiResponsesCodec.parseStreamEvent(
            """{"type":"response.output_item.done","output_index":0,"item":{"type":"function_call","arguments":"{}"}}""", state
        ).isFailure)
    }

    @Test
    fun responsesClosedToolRejectsConflictingDoneWithoutChangingState() {
        val state = OpenAiResponsesCodec.StreamState()
        val done = """{"type":"response.output_item.done","output_index":0,"item":{"type":"function_call","call_id":"final","name":"ping","arguments":"{}"}}"""
        OpenAiResponsesCodec.parseStreamEvent(done, state).getOrThrow()
        for (conflict in listOf(
            done.replace("final", "other"),
            done.replace("ping", "other"),
            done.replace("{}", "{ }")
        )) {
            assertTrue(OpenAiResponsesCodec.parseStreamEvent(conflict, state).isFailure)
            assertTrue(OpenAiResponsesCodec.parseStreamEvent(done, state).getOrThrow().isEmpty())
        }
        val argsDone = """{"type":"response.function_call_arguments.done","output_index":0,"arguments":"{}"}"""
        assertTrue(OpenAiResponsesCodec.parseStreamEvent(argsDone, state).getOrThrow().isEmpty())
        assertTrue(OpenAiResponsesCodec.parseStreamEvent(argsDone.replace("{}", "{ }"), state).isFailure)
        assertTrue(OpenAiResponsesCodec.parseStreamEvent(argsDone, state).getOrThrow().isEmpty())
    }

    @Test
    fun anthropicCompletesOnlyStoppedToolAndKeepsItsIdentity() {
        val adapter = AnthropicAdapter()
        val tools = mutableMapOf<Int, NeutralStreamChunk.ToolCallDelta>()
        fun parse(data: String) = adapter.parseEvent(data, tools = tools).getOrThrow().chunks
        for (index in 1..2) {
            val started = parse("""{"type":"content_block_start","index":$index,"content_block":{"type":"tool_use","id":"tool_$index","name":"ping","input":{}}}""")
            assertFalse((started.single() as NeutralStreamChunk.ToolCallDelta).isComplete)
        }
        assertTrue(parse("""{"type":"content_block_stop","index":0}""").isEmpty())
        val stopped = parse("""{"type":"content_block_stop","index":2}""").single() as NeutralStreamChunk.ToolCallDelta
        assertTrue(stopped.isComplete)
        assertEquals(2, stopped.index)
        assertEquals("tool_2", stopped.id)
        assertEquals("ping", stopped.name)
        assertEquals("", stopped.argsText)
        assertEquals(setOf(1), tools.keys)
        assertTrue(parse("""{"type":"content_block_stop","index":2}""").isEmpty())
    }

    @Test
    fun geminiCompleteCallsAcrossFramesHaveDistinctIndicesPerCandidate() {
        val adapter = GeminiAdapter()
        val indices = mutableMapOf<Int, Int>()
        fun parse(candidate: Int) = adapter.parseResponse(
            """{"candidates":[{"index":$candidate,"content":{"parts":[{"functionCall":{"name":"ping","args":{}}}]}}]}""", indices
        ).getOrThrow().filterIsInstance<NeutralStreamChunk.ToolCallDelta>().single()
        val first = parse(1)
        val second = parse(1)
        val other = parse(2)
        assertTrue(first.isComplete && second.isComplete && other.isComplete)
        assertEquals(listOf(0, 1, 0), listOf(first.index, second.index, other.index))
        assertEquals(listOf("call_1_0", "call_1_1", "call_2_0"), listOf(first.id, second.id, other.id))
        assertEquals(1, second.choiceIndex)
        assertEquals("{}", first.argsText)
    }
}
