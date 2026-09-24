package com.yuzhiqiang.antigravity.data.usage

import com.yuzhiqiang.antigravity.domain.service.ModelObservation
import com.yuzhiqiang.antigravity.domain.model.usage.TokenEntry
import com.yuzhiqiang.antigravity.domain.service.ModelIdentityRegistry
import kotlinx.serialization.json.*
import kotlin.test.Test
import kotlin.test.assertEquals

class UsageExtractorTest {

    @Test
    fun lunaFixtureMergesBothSourcesWithoutPlaceholderBuckets() {
        val fixtureText = requireNotNull(javaClass.getResourceAsStream("/usage/luna_usage_fixture.json"))
            .bufferedReader().use { it.readText() }
        val fixture = Json.parseToJsonElement(fixtureText).jsonObject
        val remote = UsageExtractor.extractFromJsonObjects(
            fixture.getValue("remote").jsonArray.map { it.jsonObject }, "fixture-luna", "standalone"
        )
        val sqlite = Json.decodeFromJsonElement<List<TokenEntry>>(fixture.getValue("sqlite"))
        assertEquals(8, remote.size)
        assertEquals(8, sqlite.size)
        val registry = ModelIdentityRegistry.empty()
        for (entries in listOf(remote + sqlite, sqlite + remote)) {
            val merged = UsageExtractor.dedupEntries(entries)
            assertEquals(8, merged.size)
            assertEquals(2_191_977L, merged.sumOf { it.totalTokens })
            assertEquals(setOf("gpt-5.6-luna"), merged.map { it.modelObservation.responseModelId }.toSet())
            assertEquals(setOf("MODEL_PLACEHOLDER_M539"), merged.map { it.modelObservation.runtimeModelId }.toSet())
            val identities = merged.map { registry.resolve(it.modelObservation) }
            assertEquals(setOf("openai/gpt-5.6-luna"), identities.map { it.canonicalModelId }.toSet())
            assertEquals(1, identities.map { it.groupingKey }.toSet().size)
            assertEquals(false, identities.any { it.groupingKey.contains("MODEL_PLACEHOLDER") })
        }
    }

    @Test
    fun stableUsageIdUsesResponseThenMessageThenLegacyId() {
        for ((fields, expected) in listOf(
            "\"response_id\":\"response\",\"messageId\":\"message\",\"id\":\"legacy\"" to "response",
            "\"responseId\":\"response\",\"message_id\":\"message\"" to "response",
            "\"response_id\":\" \",\"message_id\":\"message\",\"id\":\"legacy\"" to "message",
            "\"messageId\":\"message\",\"id\":\"legacy\"" to "message",
            "\"id\":\"legacy\"" to "legacy"
        )) {
            val entry = UsageExtractor.extractFromTranscript(
                sequenceOf("""{"id":"outer","usage":{"inputTokens":10,$fields}}"""), "cid"
            ).single()
            assertEquals(expected, entry.responseId)
        }
        val withoutUsageId = UsageExtractor.extractFromTranscript(
            sequenceOf("""{"id":"outer","messageId":"outer-message","usage":{"inputTokens":10}}"""), "cid"
        ).single()
        assertEquals(null, withoutUsageId.responseId)
    }

    @Test
    fun identicalTokensWithDifferentMessageIdsRemainSeparate() {
        val entries = UsageExtractor.extractFromTranscript(
            sequenceOf(
                """{"usage":{"inputTokens":10,"outputTokens":1,"message_id":"message-1"}}""",
                """{"usage":{"inputTokens":10,"outputTokens":1,"messageId":"message-2"}}"""
            ), "cid"
        )
        assertEquals(listOf("message-1", "message-2"), entries.map { it.responseId })
    }

    @Test
    fun genericModelSlotsBecomeRuntimeModelsWithoutLosingRealResponseModels() {
        for (key in listOf("model", "model_id", "modelId")) {
            for (model in listOf("MODEL_PLACEHOLDER_M539", "gemini-2.5-pro", "MODEL_PLACEHOLDER_M539-extra")) {
                val entry = UsageExtractor.extractFromTranscript(
                    sequenceOf("""{"usage":{"inputTokens":10,"$key":"$model"}}"""), "cid"
                ).single()
                val isSlot = model == "MODEL_PLACEHOLDER_M539"
                assertEquals(model.takeIf { isSlot }, entry.modelObservation.runtimeModelId)
                assertEquals(model.takeUnless { isSlot }, entry.modelObservation.responseModelId)
            }
        }
        for (runtimeKey in listOf("runtime_model_id", "runtimeModelId", "model_enum", "modelEnum")) {
            val entry = UsageExtractor.extractFromTranscript(
                sequenceOf("""{"$runtimeKey":"explicit-runtime","responseModel":"gemini-2.5-pro","usage":{"inputTokens":10,"model":"MODEL_PLACEHOLDER_M539"}}"""),
                "cid"
            ).single()
            assertEquals("explicit-runtime", entry.modelObservation.runtimeModelId)
            assertEquals("gemini-2.5-pro", entry.modelObservation.responseModelId)
        }
    }

    @Test
    fun cacheAndReasoningDetailsReplaceTheirAggregateGroups() {
        val partial = """{"usage":{"response_id":"same","prompt_tokens":1000,"completion_tokens":300,"total_tokens":1300}}"""
        val complete = """{"usage":{"response_id":"same","prompt_tokens":1000,"prompt_tokens_details":{"cached_tokens":600},"completion_tokens":300,"completion_tokens_details":{"reasoning_tokens":100},"total_tokens":1300}}"""
        for (lines in listOf(listOf(partial, complete), listOf(complete, partial), listOf(partial, complete, complete))) {
            val entry = UsageExtractor.extractFromTranscript(lines.asSequence(), "test").single()
            assertEquals(400L, entry.input)
            assertEquals(600L, entry.cacheRead)
            assertEquals(200L, entry.output)
            assertEquals(100L, entry.reasoning)
            assertEquals(1300L, entry.totalTokens)
            assertEquals(listOf("cacheWrite"), entry.missingUsageFields)
        }
    }

    @Test
    fun nestedReasoningHandlesZeroExplicitResponseAndInvalidCounts() {
        fun parse(usage: String) = UsageExtractor.extractFromTranscript(
            sequenceOf("""{"usage":$usage}"""), "test"
        ).single()
        val zero = parse("""{"input_tokens":10,"output_tokens":30,"output_tokens_details":{"reasoning_tokens":0}}""")
        assertEquals(30L, zero.output)
        assertEquals(0L, zero.reasoning)
        assertEquals(false, "reasoning" in zero.missingUsageFields)
        val explicit = parse("""{"input_tokens":10,"output_tokens":30,"response_output_tokens":20,"output_tokens_details":{"reasoning_tokens":10}}""")
        assertEquals(20L, explicit.output)
        assertEquals(40L, explicit.totalTokens)
        val invalid = parse("""{"input_tokens":10,"output_tokens":30,"output_tokens_details":{"reasoning_tokens":50}}""")
        assertEquals(30L, invalid.output)
        assertEquals(0L, invalid.reasoning)
        assertEquals(true, "inconsistentOutput" in invalid.missingUsageFields)
    }

    @Test
    fun testExtractPlannerResponseUsage() {
        val lines = sequenceOf(
            """{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","content":"hello"}""",
            """{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-08-31T06:15:10Z","usage":{"input_tokens":1000,"output_tokens":250,"response_output_tokens":200,"cache_read_tokens":800,"thinking_output_tokens":50,"model":"claude-3-7-sonnet","response_id":"resp-123"}}"""
        )

        val entries = UsageExtractor.extractFromTranscript(lines, "convo-1", "ide")
        assertEquals(1, entries.size)

        val entry = entries[0]
        assertEquals("resp-123", entry.responseId)
        assertEquals(1000L, entry.input)
        assertEquals(200L, entry.output)
        assertEquals(800L, entry.cacheRead)
        assertEquals(50L, entry.reasoning)
        assertEquals("claude-3-7-sonnet", entry.modelObservation.responseModelId)
        assertEquals("2026-08-31T06:15:10Z", entry.timestamp)
        assertEquals("convo-1", entry.conversationId)
        assertEquals("ide", entry.appSource)
    }

    @Test
    fun testDedupEntriesWithSameResponseId() {
        val entries = listOf(
            TokenEntry(
                responseId = "resp-1",
                input = 100,
                output = 50,
                modelObservation = ModelObservation(responseModelId = "gemini-2.0-flash")
            ),
            TokenEntry(
                responseId = "resp-1",
                input = 100,
                output = 50,
                modelObservation = ModelObservation(responseModelId = "gemini-2.0-flash")
            ),
            TokenEntry(
                responseId = "resp-2",
                input = 200,
                output = 80,
                modelObservation = ModelObservation(responseModelId = "gemini-2.0-flash")
            )
        )

        val deduped = UsageExtractor.dedupEntries(entries)
        assertEquals(2, deduped.size)
        assertEquals("resp-1", deduped[0].responseId)
        assertEquals("resp-2", deduped[1].responseId)
    }

    @Test
    fun testNestedChatModelProvidesModelDisplayNameAndTimestampContext() {
        val lines = sequenceOf(
            """{"chatModel":{"responseModel":"vendor/model-a","displayName":"Model A","chatStartMetadata":{"createdAt":"2026-08-31T06:15:10Z"},"usage":{"input_tokens":100}}}"""
        )

        val entry = UsageExtractor.extractFromTranscript(lines, "nested", "ide").single()

        assertEquals("vendor/model-a", entry.modelObservation.responseModelId)
        assertEquals("Model A", entry.modelObservation.displayName)
        assertEquals("2026-08-31T06:15:10Z", entry.timestamp)
        assertEquals(listOf("output", "cache", "cacheWrite", "reasoning"), entry.missingUsageFields)
    }

    @Test
    fun testStepModelUsageUsesSiblingMetadataTimestamp() {
        val lines = sequenceOf(
            """{"metadata":{"createdAt":"2026-08-31T06:15:10Z"},"modelUsage":{"inputTokens":10,"outputTokens":5,"responseId":"step-rid","model":"model-a"}}"""
        )

        val entry = UsageExtractor.extractFromTranscript(lines, "step", "ide").single()

        assertEquals("2026-08-31T06:15:10Z", entry.timestamp)
        assertEquals("model-a", entry.modelObservation.responseModelId)
    }

    @Test
    fun testInvalidTokenValuesAreMarkedMissingButExplicitZeroIsKnown() {
        val lines = sequenceOf(
            """{"usage":{"input_tokens":"invalid","output_tokens":5,"cache_read_tokens":-1,"cache_write_tokens":0,"reasoning_tokens":false,"model":"model-a"}}"""
        )

        val entry = UsageExtractor.extractFromTranscript(lines, "invalid-values", "ide").single()

        assertEquals(5L, entry.output)
        assertEquals(0L, entry.cacheWrite)
        assertEquals(listOf("input", "cache", "reasoning"), entry.missingUsageFields)
    }

    @Test
    fun testZeroAliasDoesNotHideLaterPositiveValue() {
        val lines = sequenceOf(
            """{"usage":{"input_tokens":0,"prompt_tokens":"12","output_tokens":0,"cache_read_tokens":0,"cache_write_tokens":0,"reasoning_tokens":0,"model":"model-a"}}"""
        )

        val entry = UsageExtractor.extractFromTranscript(lines, "aliases", "ide").single()

        assertEquals(12L, entry.input)
        assertEquals(emptyList(), entry.missingUsageFields)
    }

    @Test
    fun testTotalOnlyUsageIsRetainedAsUnattributed() {
        val entry = UsageExtractor.extractFromTranscript(
            sequenceOf("""{"usage":{"total_tokens":42,"response_id":"total-only"}}"""),
            "total-only",
            "ide"
        ).single()

        assertEquals(42L, entry.unattributed)
        assertEquals(42L, entry.totalTokens)
    }

    @Test
    fun testReportedTotalGapIsRetainedAsUnattributed() {
        val entry = UsageExtractor.extractFromTranscript(
            sequenceOf("""{"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":20}}"""),
            "reported-gap",
            "ide"
        ).single()

        assertEquals(5L, entry.unattributed)
        assertEquals(20L, entry.totalTokens)
    }

    @Test
    fun testReportedTotalCannotReduceKnownComponents() {
        val entry = UsageExtractor.extractFromTranscript(
            sequenceOf("""{"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":8}}"""),
            "small-total",
            "ide"
        ).single()

        assertEquals(0L, entry.unattributed)
        assertEquals(15L, entry.totalTokens)
    }

    @Test
    fun testKeepsCanonicalAndAnthropicInputBucketsExclusive() {
        val entry = UsageExtractor.extractFromTranscript(
            sequenceOf(
                """{"usage":{"input_tokens":21,"output_tokens":5,"cache_read_input_tokens":1886,"cache_creation_input_tokens":99}}"""
            ),
            "anthropic",
            "ide"
        ).single()

        assertEquals(21L, entry.input)
        assertEquals(1_886L, entry.cacheRead)
        assertEquals(99L, entry.cacheWrite)
    }

    @Test
    fun testNormalizesOpenAiInclusivePromptAndOutputBuckets() {
        val entry = UsageExtractor.extractFromTranscript(
            sequenceOf(
                """{"usage":{"prompt_tokens":1000,"prompt_tokens_details":{"cached_tokens":600},"completion_tokens":300,"reasoning_tokens":100,"total_tokens":1300}}"""
            ),
            "openai",
            "ide"
        ).single()

        assertEquals(400L, entry.input)
        assertEquals(600L, entry.cacheRead)
        assertEquals(200L, entry.output)
        assertEquals(100L, entry.reasoning)
        assertEquals(1_300L, entry.totalTokens)
    }

    @Test
    fun testNormalizesOpenAiResponsesInputDetailsAndExplicitResponseOutput() {
        val entry = UsageExtractor.extractFromTranscript(
            sequenceOf(
                """{"usage":{"input_tokens":100,"input_tokens_details":{"cached_tokens":60},"output_tokens":30,"response_output_tokens":20,"thinking_output_tokens":10}}"""
            ),
            "openai-responses",
            "ide"
        ).single()

        assertEquals(40L, entry.input)
        assertEquals(60L, entry.cacheRead)
        assertEquals(20L, entry.output)
        assertEquals(10L, entry.reasoning)
    }

    @Test
    fun testNormalizesGeminiUsageMetadata() {
        val entry = UsageExtractor.extractFromTranscript(
            sequenceOf(
                """{"usageMetadata":{"promptTokenCount":1500,"cachedContentTokenCount":500,"candidatesTokenCount":200,"thoughtsTokenCount":80,"totalTokenCount":1780}}"""
            ),
            "gemini",
            "ide"
        ).single()

        assertEquals(1_000L, entry.input)
        assertEquals(500L, entry.cacheRead)
        assertEquals(200L, entry.output)
        assertEquals(80L, entry.reasoning)
        assertEquals(1_780L, entry.totalTokens)
    }

    @Test
    fun testInvalidInclusiveCacheDoesNotCreateNegativeInputOrDoubleCount() {
        val entry = UsageExtractor.extractFromTranscript(
            sequenceOf(
                """{"usage":{"prompt_tokens":100,"prompt_tokens_details":{"cached_tokens":120},"completion_tokens":10}}"""
            ),
            "invalid-cache",
            "ide"
        ).single()

        assertEquals(100L, entry.input)
        assertEquals(0L, entry.cacheRead)
        assertEquals(110L, entry.totalTokens)
        assertEquals(listOf("cache", "cacheWrite", "reasoning"), entry.missingUsageFields)
    }

    @Test
    fun testTotalOnlyAndDetailedDuplicateMergeWithoutDoubleCounting() {
        val entries = UsageExtractor.extractFromTranscript(
            sequenceOf(
                """{"usage":{"total_tokens":20,"response_id":"same-response"}}""",
                """{"usage":{"input_tokens":10,"output_tokens":5,"response_id":"same-response"}}"""
            ),
            "merged-total",
            "ide"
        )

        val entry = entries.single()
        assertEquals(10L, entry.input)
        assertEquals(5L, entry.output)
        assertEquals(5L, entry.unattributed)
        assertEquals(20L, entry.totalTokens)
    }

    @Test
    fun testFallbackFingerprintKeepsCallsInTheSameSecondSeparateWhenMillisecondsDiffer() {
        val entries = listOf(
            TokenEntry(
                input = 10,
                modelObservation = ModelObservation(responseModelId = "model"),
                timestamp = "2026-08-31T06:15:10.001Z"
            ),
            TokenEntry(
                input = 10,
                modelObservation = ModelObservation(responseModelId = "model"),
                timestamp = "2026-08-31T06:15:10.002Z"
            )
        )

        assertEquals(2, UsageExtractor.dedupEntries(entries).size)
    }
}
