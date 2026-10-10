package com.yuzhiqiang.antigravity.proxy.golden

import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnostic
import com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnosticCollector
import com.yuzhiqiang.antigravity.domain.model.proxy.ConversionLossException
import com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticCodes
import com.yuzhiqiang.antigravity.domain.model.proxy.DiagnosticSeverity
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import com.yuzhiqiang.antigravity.domain.model.proxy.ToolLossPolicy
import com.yuzhiqiang.antigravity.proxy.encoder.ClaudeMessagesStreamEncoder
import com.yuzhiqiang.antigravity.proxy.encoder.OpenAiChatStreamEncoder
import com.yuzhiqiang.antigravity.proxy.encoder.OpenAiResponsesStreamEncoder
import com.yuzhiqiang.antigravity.proxy.encoder.ResponseEncoder
import com.yuzhiqiang.antigravity.proxy.parser.AntigravityRequestParser
import com.yuzhiqiang.antigravity.proxy.server.ByokForwardHandler
import kotlinx.serialization.json.Json
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue

class GoldenSnapshotTest {

    private val json = Json {
        prettyPrint = true
        ignoreUnknownKeys = true
    }

    private fun sampleTextChunks(): List<NeutralStreamChunk> = listOf(
        NeutralStreamChunk.ResponseMetadata("test-model"),
        NeutralStreamChunk.TextDelta("Hello "),
        NeutralStreamChunk.TextDelta("world!"),
        NeutralStreamChunk.Completed(
            usage = NeutralUsage(inputTokens = 12, outputTokens = 6, totalTokens = 18),
            finishReason = "STOP"
        )
    )

    private fun sampleToolChunks(): List<NeutralStreamChunk> = listOf(
        NeutralStreamChunk.ResponseMetadata("test-model"),
        NeutralStreamChunk.ToolCallDelta(
            choiceIndex = 0,
            index = 0,
            id = "call_abc123",
            name = "calc_sum",
            argsText = "{\"a\": 1, ",
            isComplete = false
        ),
        NeutralStreamChunk.ToolCallDelta(
            choiceIndex = 0,
            index = 0,
            id = "call_abc123",
            name = "calc_sum",
            argsText = "\"b\": 2}",
            isComplete = true
        ),
        NeutralStreamChunk.Completed(
            usage = NeutralUsage(inputTokens = 20, outputTokens = 15, totalTokens = 35),
            finishReason = "TOOL_CALL"
        )
    )

    private fun sampleNamespaceToolChunks(): List<NeutralStreamChunk> = listOf(
        NeutralStreamChunk.ResponseMetadata("test-model"),
        NeutralStreamChunk.ToolCallDelta(
            choiceIndex = 0,
            index = 0,
            id = "call_ns_456",
            name = "github__search_code",
            argsText = "{\"q\": \"antigravity\"}",
            isComplete = true
        ),
        NeutralStreamChunk.Completed(
            usage = NeutralUsage(inputTokens = 30, outputTokens = 10, totalTokens = 40),
            finishReason = "TOOL_CALL"
        )
    )

    @Test
    fun testOpenAiChatStreamingSnapshot() {
        val encoder = OpenAiChatStreamEncoder("gpt-4o")
        val frames = mutableListOf<String>()
        sampleTextChunks().forEach { frames.addAll(encoder.encode(it)) }
        frames.addAll(encoder.finish())

        val content = frames.joinToString("")
        GoldenSnapshotHelper.assertMatchesGolden("openai_chat_stream.golden", content)
    }

    @Test
    fun testOpenAiChatNonStreamingSnapshot() {
        val result = ResponseEncoder.encodeChunksToJsonResult(
            ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            sampleTextChunks(),
            modelVersion = "gpt-4o"
        ).getOrThrow()

        val pretty = json.encodeToString(Json.parseToJsonElement(result))
        GoldenSnapshotHelper.assertMatchesGolden("openai_chat_non_stream.golden", pretty)
    }

    @Test
    fun testOpenAiChatToolStreamingSnapshot() {
        val encoder = OpenAiChatStreamEncoder("gpt-4o")
        val frames = mutableListOf<String>()
        sampleToolChunks().forEach { frames.addAll(encoder.encode(it)) }
        frames.addAll(encoder.finish())

        val content = frames.joinToString("")
        GoldenSnapshotHelper.assertMatchesGolden("openai_chat_tool_stream.golden", content)
    }

    @Test
    fun testOpenAiChatToolNonStreamingSnapshot() {
        val result = ResponseEncoder.encodeChunksToJsonResult(
            ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            sampleToolChunks(),
            modelVersion = "gpt-4o"
        ).getOrThrow()

        val pretty = json.encodeToString(Json.parseToJsonElement(result))
        GoldenSnapshotHelper.assertMatchesGolden("openai_chat_tool_non_stream.golden", pretty)
    }

    @Test
    fun testClaudeMessagesStreamingSnapshot() {
        val encoder = ClaudeMessagesStreamEncoder("claude-3-5-sonnet")
        val frames = mutableListOf<String>()
        sampleTextChunks().forEach { frames.addAll(encoder.encode(it)) }
        frames.addAll(encoder.finish())

        val content = frames.joinToString("")
        GoldenSnapshotHelper.assertMatchesGolden("claude_messages_stream.golden", content)
    }

    @Test
    fun testClaudeMessagesNonStreamingSnapshot() {
        val result = ResponseEncoder.encodeChunksToJsonResult(
            ProviderProtocol.ANTHROPIC_MESSAGES,
            sampleTextChunks(),
            modelVersion = "claude-3-5-sonnet"
        ).getOrThrow()

        val pretty = json.encodeToString(Json.parseToJsonElement(result))
        GoldenSnapshotHelper.assertMatchesGolden("claude_messages_non_stream.golden", pretty)
    }

    @Test
    fun testClaudeMessagesToolStreamingSnapshot() {
        val encoder = ClaudeMessagesStreamEncoder("claude-3-5-sonnet")
        val frames = mutableListOf<String>()
        sampleToolChunks().forEach { frames.addAll(encoder.encode(it)) }
        frames.addAll(encoder.finish())

        val content = frames.joinToString("")
        GoldenSnapshotHelper.assertMatchesGolden("claude_messages_tool_stream.golden", content)
    }

    @Test
    fun testClaudeMessagesToolNonStreamingSnapshot() {
        val result = ResponseEncoder.encodeChunksToJsonResult(
            ProviderProtocol.ANTHROPIC_MESSAGES,
            sampleToolChunks(),
            modelVersion = "claude-3-5-sonnet"
        ).getOrThrow()

        val pretty = json.encodeToString(Json.parseToJsonElement(result))
        GoldenSnapshotHelper.assertMatchesGolden("claude_messages_tool_non_stream.golden", pretty)
    }

    @Test
    fun testGeminiStreamingSnapshot() {
        val encoder = ResponseEncoder.newStreamEncoder(ProviderProtocol.GEMINI_GENERATE_CONTENT, cloudCodeEnvelope = false, modelVersion = "gemini-2.5-pro")
        val frames = mutableListOf<String>()
        sampleTextChunks().forEach { frames.addAll(encoder.encode(it)) }
        frames.addAll(encoder.finish())

        val content = frames.joinToString("")
        GoldenSnapshotHelper.assertMatchesGolden("gemini_stream.golden", content)
    }

    @Test
    fun testGeminiNonStreamingSnapshot() {
        val result = ResponseEncoder.encodeChunksToJsonResult(
            ProviderProtocol.GEMINI_GENERATE_CONTENT,
            sampleTextChunks(),
            modelVersion = "gemini-2.5-pro"
        ).getOrThrow()

        val pretty = json.encodeToString(Json.parseToJsonElement(result))
        GoldenSnapshotHelper.assertMatchesGolden("gemini_non_stream.golden", pretty)
    }

    @Test
    fun testGeminiToolStreamingSnapshot() {
        val encoder = ResponseEncoder.newStreamEncoder(ProviderProtocol.GEMINI_GENERATE_CONTENT, cloudCodeEnvelope = false, modelVersion = "gemini-2.5-pro")
        val frames = mutableListOf<String>()
        sampleToolChunks().forEach { frames.addAll(encoder.encode(it)) }
        frames.addAll(encoder.finish())

        val content = frames.joinToString("")
        GoldenSnapshotHelper.assertMatchesGolden("gemini_tool_stream.golden", content)
    }

    @Test
    fun testGeminiToolNonStreamingSnapshot() {
        val result = ResponseEncoder.encodeChunksToJsonResult(
            ProviderProtocol.GEMINI_GENERATE_CONTENT,
            sampleToolChunks(),
            modelVersion = "gemini-2.5-pro"
        ).getOrThrow()

        val pretty = json.encodeToString(Json.parseToJsonElement(result))
        GoldenSnapshotHelper.assertMatchesGolden("gemini_tool_non_stream.golden", pretty)
    }

    @Test
    fun testOpenAiResponsesStreamingSnapshot() {
        val encoder = OpenAiResponsesStreamEncoder("gpt-4o")
        val frames = mutableListOf<String>()
        sampleTextChunks().forEach { frames.addAll(encoder.encode(it)) }
        frames.addAll(encoder.finish())

        val content = frames.joinToString("")
        GoldenSnapshotHelper.assertMatchesGolden("openai_responses_stream.golden", content)
    }

    @Test
    fun testOpenAiResponsesNonStreamingSnapshot() {
        val result = ResponseEncoder.encodeChunksToJsonResult(
            ProviderProtocol.OPENAI_RESPONSES,
            sampleTextChunks(),
            modelVersion = "gpt-4o"
        ).getOrThrow()

        val pretty = json.encodeToString(Json.parseToJsonElement(result))
        GoldenSnapshotHelper.assertMatchesGolden("openai_responses_non_stream.golden", pretty)
    }

    @Test
    fun testOpenAiResponsesNamespaceToolStreamingSnapshot() {
        val encoder = OpenAiResponsesStreamEncoder("gpt-4o")
        val frames = mutableListOf<String>()
        sampleNamespaceToolChunks().forEach { frames.addAll(encoder.encode(it)) }
        frames.addAll(encoder.finish())

        val content = frames.joinToString("")
        GoldenSnapshotHelper.assertMatchesGolden("openai_responses_namespace_tool_stream.golden", content)
    }

    @Test
    fun testOpenAiResponsesNamespaceToolNonStreamingSnapshot() {
        val result = ResponseEncoder.encodeChunksToJsonResult(
            ProviderProtocol.OPENAI_RESPONSES,
            sampleNamespaceToolChunks(),
            modelVersion = "gpt-4o"
        ).getOrThrow()

        val pretty = json.encodeToString(Json.parseToJsonElement(result))
        GoldenSnapshotHelper.assertMatchesGolden("openai_responses_namespace_tool_non_stream.golden", pretty)
    }

    @Test
    fun testOpenAiResponsesRequestParseWithNamespaceFlattening() {
        val requestJson = """
        {
            "model": "gpt-4o",
            "messages": [{"role": "user", "content": "Search for code"}],
            "tools": [
                {
                    "type": "namespace",
                    "namespace": "github",
                    "tools": [
                        {
                            "type": "function",
                            "name": "search_code",
                            "description": "Search code on GitHub",
                            "parameters": {
                                "type": "object",
                                "properties": {"q": {"type": "string"}},
                                "required": ["q"]
                            }
                        }
                    ]
                }
            ]
        }
        """.trimIndent()

        val collector = ConversionDiagnosticCollector()
        val parsed = AntigravityRequestParser.parse(
            rawJson = requestJson,
            targetUpstreamModelId = "gpt-4o",
            diagnosticCollector = collector
        ).getOrThrow()

        assertEquals(1, parsed.tools.size)
        val tool = parsed.tools.first()
        assertEquals("github__search_code", tool.name)
        assertEquals("github", tool.namespace)

        val diagnostics = collector.getAll()
        assertTrue(diagnostics.any { it.code == DiagnosticCodes.RESPONSES_NAMESPACE_FLATTENED })

        val snapshotJson = json.encodeToString(
            Json.parseToJsonElement(
                """{
                    "tool_name": "${tool.name}",
                    "namespace": "${tool.namespace}",
                    "diagnostic_code": "${diagnostics.first().code}"
                }"""
            )
        )
        GoldenSnapshotHelper.assertMatchesGolden("openai_responses_parse_request.golden", snapshotJson)
    }

    @Test
    fun testToolLossPolicyEnforcement() {
        val collector = ConversionDiagnosticCollector()
        collector.record(
            code = DiagnosticCodes.CLAUDE_BUDGET_CLAMPED,
            message = "预算钳位测试",
            severity = DiagnosticSeverity.WARNING
        )

        // SAFE policy should pass with only WARNINGs
        collector.checkLossPolicy(ToolLossPolicy.SAFE)
        collector.checkLossPolicy(ToolLossPolicy.ALLOW)

        // STRICT policy should throw on WARNINGs
        assertFailsWith<ConversionLossException> {
            collector.checkLossPolicy(ToolLossPolicy.STRICT)
        }

        // Add an ERROR diagnostic
        collector.record(
            code = DiagnosticCodes.UNSUPPORTED_TOOL_TYPE,
            message = "不支持自定义格式工具",
            severity = DiagnosticSeverity.ERROR
        )

        // SAFE policy should now fail
        assertFailsWith<ConversionLossException> {
            collector.checkLossPolicy(ToolLossPolicy.SAFE)
        }

        // ALLOW policy still passes
        collector.checkLossPolicy(ToolLossPolicy.ALLOW)
    }

    @Test
    fun testDiagnosticsHeaderAsciiEscaping() {
        val diagnostics = listOf(
            ConversionDiagnostic(
                code = DiagnosticCodes.GEMINI_BUDGET_CLAMPED,
                message = "Gemini 模型思考预算钳位",
                severity = DiagnosticSeverity.WARNING,
                targetProtocol = ProviderProtocol.GEMINI_GENERATE_CONTENT
            )
        )

        val headerValue = ByokForwardHandler.serializeDiagnosticsHeader(diagnostics)
        assertTrue(headerValue.all { it.code in 32..126 }, "Header value must be pure printable ASCII")
        assertTrue(headerValue.contains("GEMINI_BUDGET_CLAMPED"))
        assertTrue(headerValue.contains("\\u"))
    }
}
