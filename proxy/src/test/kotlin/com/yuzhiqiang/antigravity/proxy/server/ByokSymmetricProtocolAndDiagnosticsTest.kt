package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnostic
import com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticCodes
import com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticSeverity
import com.yuzhiqiang.antigravity.proxy.encoder.ClaudeMessagesStreamEncoder
import com.yuzhiqiang.antigravity.proxy.encoder.OpenAiChatStreamEncoder
import com.yuzhiqiang.antigravity.proxy.encoder.OpenAiResponsesStreamEncoder
import com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put
import kotlinx.serialization.json.putJsonObject
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertIs
import kotlin.test.assertTrue

class ByokSymmetricProtocolAndDiagnosticsTest {

    @Test
    fun testResolveDownstreamProtocol() {
        assertEquals(
            ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            ByokForwardHandler.resolveDownstreamProtocol("/v1/chat/completions")
        )
        assertEquals(
            ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            ByokForwardHandler.resolveDownstreamProtocol("/chat/completions")
        )
        assertEquals(
            ProviderProtocol.ANTHROPIC_MESSAGES,
            ByokForwardHandler.resolveDownstreamProtocol("/v1/messages")
        )
        assertEquals(
            ProviderProtocol.ANTHROPIC_MESSAGES,
            ByokForwardHandler.resolveDownstreamProtocol("/messages")
        )
        assertEquals(
            ProviderProtocol.OPENAI_RESPONSES,
            ByokForwardHandler.resolveDownstreamProtocol("/v1/responses")
        )
        assertEquals(
            ProviderProtocol.OPENAI_RESPONSES,
            ByokForwardHandler.resolveDownstreamProtocol("/responses")
        )
        assertEquals(
            ProviderProtocol.GEMINI_GENERATE_CONTENT,
            ByokForwardHandler.resolveDownstreamProtocol("/v1internal:generateContent")
        )
        assertEquals(
            ProviderProtocol.GEMINI_GENERATE_CONTENT,
            ByokForwardHandler.resolveDownstreamProtocol("/v1beta/models/gemini-pro:streamGenerateContent")
        )
    }

    @Test
    fun testDiagnosticsSerializationAndAsciiHeaderRoundTrip() {
        val originalList = listOf(
            ConversionDiagnostic(
                code = DiagnosticCodes.ANTHROPIC_SAMPLING_STRIPPED,
                message = "Anthropic 采样参数已剥离（temperature/top_p）",
                severity = DiagnosticSeverity.WARNING,
                sourceProtocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
                targetProtocol = ProviderProtocol.ANTHROPIC_MESSAGES
            ),
            ConversionDiagnostic(
                code = DiagnosticCodes.RESPONSES_NAMESPACE_FLATTENED,
                message = "命名空间 tools 已扁平化为 tools__function",
                severity = DiagnosticSeverity.WARNING,
                sourceProtocol = ProviderProtocol.OPENAI_RESPONSES,
                targetProtocol = ProviderProtocol.GEMINI_GENERATE_CONTENT
            )
        )

        val headerString = ByokForwardHandler.serializeDiagnosticsHeader(originalList)

        // Must be purely printable ASCII
        assertTrue(headerString.all { it.code in 32..126 }, "Header must only contain ASCII characters 32..126")

        // Must be deserializable back to original
        val deserialized = Json.decodeFromString(
            ListSerializer(ConversionDiagnostic.serializer()),
            headerString
        )
        assertEquals(originalList.size, deserialized.size)
        assertEquals(originalList[0].code, deserialized[0].code)
        assertEquals(originalList[0].message, deserialized[0].message)
        assertEquals(originalList[1].code, deserialized[1].code)
        assertEquals(originalList[1].message, deserialized[1].message)
    }

    @Test
    fun testSymmetricErrorEncoding() {
        // OpenAI Chat
        val openAiErr = ResponseEncoder.encodeErrorToJson(
            ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            "Bad request",
            400
        )
        val openAiRoot = Json.parseToJsonElement(openAiErr).jsonObject["error"]?.jsonObject
        assertEquals("Bad request", openAiRoot?.get("message")?.jsonPrimitive?.content)
        assertEquals("api_error", openAiRoot?.get("type")?.jsonPrimitive?.content)

        // Anthropic Messages
        val claudeErr = ResponseEncoder.encodeErrorToJson(
            ProviderProtocol.ANTHROPIC_MESSAGES,
            "Rate limited",
            429
        )
        val claudeRoot = Json.parseToJsonElement(claudeErr).jsonObject
        assertEquals("error", claudeRoot["type"]?.jsonPrimitive?.content)
        assertEquals("Rate limited", claudeRoot["error"]?.jsonObject?.get("message")?.jsonPrimitive?.content)

        // OpenAI Responses
        val responsesErr = ResponseEncoder.encodeErrorToJson(
            ProviderProtocol.OPENAI_RESPONSES,
            "Server error",
            500
        )
        val responsesRoot = Json.parseToJsonElement(responsesErr).jsonObject["error"]?.jsonObject
        assertEquals("Server error", responsesRoot?.get("message")?.jsonPrimitive?.content)

        // Gemini
        val geminiErr = ResponseEncoder.encodeErrorToJson(
            ProviderProtocol.GEMINI_GENERATE_CONTENT,
            "Gemini error",
            502
        )
        val geminiRoot = Json.parseToJsonElement(geminiErr).jsonObject["error"]?.jsonObject
        assertEquals("Gemini error", geminiRoot?.get("message")?.jsonPrimitive?.content)
    }

    @Test
    fun testSymmetricStreamEncoderFactory() {
        val openAiEncoder = ResponseEncoder.newStreamEncoder(ProviderProtocol.OPENAI_CHAT_COMPLETIONS)
        assertIs<OpenAiChatStreamEncoder>(openAiEncoder)

        val claudeEncoder = ResponseEncoder.newStreamEncoder(ProviderProtocol.ANTHROPIC_MESSAGES)
        assertIs<ClaudeMessagesStreamEncoder>(claudeEncoder)

        val responsesEncoder = ResponseEncoder.newStreamEncoder(ProviderProtocol.OPENAI_RESPONSES)
        assertIs<OpenAiResponsesStreamEncoder>(responsesEncoder)

        val geminiEncoder = ResponseEncoder.newStreamEncoder(ProviderProtocol.GEMINI_GENERATE_CONTENT)
        assertEquals("GeminiStreamEncoder", geminiEncoder::class.simpleName)
    }

    @Test
    fun testPreconvertAndUnsupportedToolTypeDiagnostics() {
        val customTool = com.yuzhiqiang.antigravity.domain.model.proxy.NeutralToolDefinition(
            name = "custom_tool",
            type = com.yuzhiqiang.antigravity.domain.model.proxy.NeutralToolType.CUSTOM
        )
        val request = com.yuzhiqiang.antigravity.domain.model.proxy.NeutralChatRequest(
            originalModelId = "test-model",
            targetUpstreamModelId = "test-model",
            tools = listOf(customTool)
        )

        // Gemini adapter
        val geminiCollector = com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnosticCollector()
        val geminiAdapter = com.yuzhiqiang.antigravity.proxy.adapters.GeminiAdapter()
        geminiAdapter.preconvertOrValidate(
            com.yuzhiqiang.antigravity.domain.model.Provider(id = "p1", name = "gemini", protocol = ProviderProtocol.GEMINI_GENERATE_CONTENT, baseUrl = "http://localhost"),
            request,
            geminiCollector
        )
        assertTrue(geminiCollector.getAll().any { it.code == DiagnosticCodes.UNSUPPORTED_TOOL_TYPE && it.severity == DiagnosticSeverity.ERROR })

        // Anthropic adapter
        val anthropicCollector = com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnosticCollector()
        val anthropicAdapter = com.yuzhiqiang.antigravity.proxy.adapters.AnthropicAdapter()
        anthropicAdapter.preconvertOrValidate(
            com.yuzhiqiang.antigravity.domain.model.Provider(id = "p2", name = "anthropic", protocol = ProviderProtocol.ANTHROPIC_MESSAGES, baseUrl = "http://localhost"),
            request,
            anthropicCollector
        )
        assertTrue(anthropicCollector.getAll().any { it.code == DiagnosticCodes.UNSUPPORTED_TOOL_TYPE && it.severity == DiagnosticSeverity.ERROR })

        // OpenAI Chat adapter
        val openAiCollector = com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnosticCollector()
        val openAiAdapter = com.yuzhiqiang.antigravity.proxy.adapters.OpenAiAdapter()
        openAiAdapter.preconvertOrValidate(
            com.yuzhiqiang.antigravity.domain.model.Provider(id = "p3", name = "openai", protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS, baseUrl = "http://localhost"),
            request,
            openAiCollector
        )
        assertTrue(openAiCollector.getAll().any { it.code == DiagnosticCodes.UNSUPPORTED_TOOL_TYPE && it.severity == DiagnosticSeverity.ERROR })
    }

    @Test
    fun testToolSchemaSanitizationDiagnostics() {
        val schemaJson = buildJsonObject {
            put("type", "object")
            putJsonObject("properties") {
                putJsonObject("count") {
                    put("type", "integer")
                    put("minimum", kotlinx.serialization.json.JsonPrimitive("1"))
                }
            }
        }
        val tool = com.yuzhiqiang.antigravity.domain.model.proxy.NeutralToolDefinition(
            name = "query_items",
            parametersJson = schemaJson,
            type = com.yuzhiqiang.antigravity.domain.model.proxy.NeutralToolType.FUNCTION
        )
        val request = com.yuzhiqiang.antigravity.domain.model.proxy.NeutralChatRequest(
            originalModelId = "gpt-4o",
            targetUpstreamModelId = "gpt-4o",
            tools = listOf(tool)
        )

        val collector = com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnosticCollector()
        com.yuzhiqiang.antigravity.proxy.adapters.OpenAiChatCompletionsCodec.buildRequestBody(request, collector)
        assertTrue(collector.getAll().any { it.code == DiagnosticCodes.TOOL_SCHEMA_SANITIZED })
    }

    @Test
    fun testGeminiOrphanToolResultSynthesizedDiagnostics() {
        val request = com.yuzhiqiang.antigravity.domain.model.proxy.NeutralChatRequest(
            originalModelId = "gemini-2.5-pro",
            targetUpstreamModelId = "gemini-2.5-pro",
            messages = listOf(
                com.yuzhiqiang.antigravity.domain.model.proxy.NeutralMessage(
                    role = com.yuzhiqiang.antigravity.domain.model.proxy.NeutralRole.TOOL,
                    contents = listOf(
                        com.yuzhiqiang.antigravity.domain.model.proxy.NeutralContent.ToolResult(
                            toolCallId = "orphan_call_1",
                            content = "orphan result content"
                        )
                    )
                )
            )
        )
        val collector = com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnosticCollector()
        com.yuzhiqiang.antigravity.proxy.adapters.GeminiAdapter().buildRequestBody(request, collector)
        assertTrue(collector.getAll().any { it.code == DiagnosticCodes.ORPHAN_TOOL_RESULT_SYNTHESIZED })
    }

    @Test
    fun testOpenAiResponsesStreamEncoderToolCallSingleChunkAddedPrecedesDone() {
        val encoder = OpenAiResponsesStreamEncoder("gpt-4o")
        val frames = encoder.encode(
            com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk.ToolCallDelta(
                choiceIndex = 0,
                index = 0,
                id = "call_fast_1",
                name = "ns__fast_tool",
                argsText = "{\"x\": 1}",
                isComplete = true
            )
        )
        val addedIndex = frames.indexOfFirst { it.contains("response.output_item.added") }
        val doneIndex = frames.indexOfFirst { it.contains("response.output_item.done") }
        assertTrue(addedIndex != -1, "output_item.added must be emitted")
        assertTrue(doneIndex != -1, "output_item.done must be emitted")
        assertTrue(addedIndex < doneIndex, "output_item.added must appear before output_item.done")
    }

    @Test
    fun testConversionDiagnosticCollectorIdempotency() {
        val collector = com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnosticCollector()
        val diagnostic = ConversionDiagnostic(
            code = DiagnosticCodes.CLAUDE_BUDGET_CLAMPED,
            message = "clamped",
            severity = DiagnosticSeverity.WARNING
        )
        collector.record(diagnostic)
        collector.record(diagnostic)
        collector.record(diagnostic)
        assertEquals(1, collector.getAll().size)
    }
}
