package com.yuzhiqiang.antigravity.host.usage

import com.yuzhiqiang.antigravity.domain.service.ModelObservation
import com.yuzhiqiang.antigravity.domain.model.usage.TokenEntry
import com.yuzhiqiang.antigravity.domain.model.usage.canonicalize
import kotlinx.serialization.json.*

/**
 * 纯函数日志提取器
 * 负责从 transcript.jsonl 中逐行解析并提取 TokenEntry，并执行特征指纹去重。
 */
object UsageExtractor {

    private data class UsageContext(
        val usage: JsonObject,
        val container: JsonObject,
        val timestampContainer: JsonObject? = null
    )

    private data class TokenFieldValue(
        val value: Long,
        val known: Boolean
    )

    private val runtimeModelSlotPattern = Regex("MODEL_PLACEHOLDER_M[0-9]+")

    private val json = Json {
        ignoreUnknownKeys = true
        isLenient = true
    }

    /**
     * 解析单个 transcript.jsonl 文件内容并提取去重后的 TokenEntry 列表
     */
    fun extractFromTranscript(
        lines: Sequence<String>,
        conversationId: String,
        appSource: String = "ide"
    ): List<TokenEntry> {
        val rawEntries = mutableListOf<TokenEntry>()

        for (line in lines) {
            val trimmed = line.trim()
            if (trimmed.isEmpty() || !trimmed.startsWith("{")) continue

            // 极速快径：跳过绝大多数不包含用量特征的超长文本行（如用户 Prompt、大代码块执行结果等）
            if (!trimmed.contains("usage", ignoreCase = true) &&
                !trimmed.contains("tokens", ignoreCase = true) &&
                !trimmed.contains("tool_calls") &&
                !trimmed.contains("toolCalls")
            ) continue

            try {
                val element = json.parseToJsonElement(trimmed)
                if (element !is JsonObject) continue
                extractEntriesFromJsonObject(element, conversationId, appSource, rawEntries)
            } catch (_: Exception) {
                // 单行解析异常直接跳过，保证鲁棒性
            }
        }

        return dedupEntries(rawEntries)
    }

    /** 将 Language Server 分页返回的 JSON 对象复用同一套本地 usage 解析逻辑。 */
    fun extractFromJsonObjects(
        objects: Iterable<JsonObject>,
        conversationId: String,
        appSource: String = "ide"
    ): List<TokenEntry> {
        val entries = mutableListOf<TokenEntry>()
        objects.forEach { obj ->
            extractEntriesFromJsonObject(obj, conversationId, appSource, entries)
        }
        return dedupEntries(entries)
    }

    /**
     * 对 TokenEntry 集合进行去重（优先保留信息更完整的项）
     */
    fun dedupEntries(entries: List<TokenEntry>): List<TokenEntry> {
        if (entries.isEmpty()) return emptyList()
        val byFingerprint = LinkedHashMap<String, TokenEntry>()

        for (entry in entries) {
            val fp = entry.fingerprint()
            val existing = byFingerprint[fp]
            if (existing == null) {
                byFingerprint[fp] = entry
            } else {
                // 合并/优先保留非空字段
                byFingerprint[fp] = mergeTokenEntry(existing, entry)
            }
        }

        return byFingerprint.values.toList()
    }

    private fun extractEntriesFromJsonObject(
        obj: JsonObject,
        conversationId: String,
        appSource: String,
        out: MutableList<TokenEntry>
    ) {
        val createdAt = getString(obj, "created_at", "createdAt", "timestamp")

        // 尝试探测 usage 对象，同时保留其外层 chatModel/metadata 的模型证据。
        val usageContext = findUsageContext(obj)
        if (usageContext != null) {
            val contextTimestamp = createdAt.ifBlank {
                getString(usageContext.container, "created_at", "createdAt", "timestamp")
                    .ifBlank { getNestedCreatedAt(usageContext.container) }
                    .ifBlank {
                        usageContext.timestampContainer?.let {
                            getString(it, "created_at", "createdAt", "timestamp")
                                .ifBlank { getNestedCreatedAt(it) }
                        }.orEmpty()
                    }
            }
            val entry = parseUsageObject(
                usage = usageContext.usage,
                defaultTs = contextTimestamp,
                conversationId = conversationId,
                appSource = appSource,
                modelContext = usageContext.container
            )
            if (entry != null && entry.totalTokens > 0) {
                out.add(entry)
                return
            }
        }

        // 备选：针对包含 tool_calls / steps / metadata 内部的嵌套 usage
        val toolCalls = obj["tool_calls"]?.jsonArray ?: obj["toolCalls"]?.jsonArray
        if (toolCalls != null) {
            for (call in toolCalls) {
                if (call !is JsonObject) continue
                val callContext = findUsageContext(call)
                if (callContext != null) {
                    val entry = parseUsageObject(
                        usage = callContext.usage,
                        defaultTs = createdAt,
                        conversationId = conversationId,
                        appSource = appSource,
                        modelContext = callContext.container
                    )
                    if (entry != null && entry.totalTokens > 0) {
                        out.add(entry)
                    }
                }
            }
        }
    }

    private fun findUsageContext(obj: JsonObject): UsageContext? {
        val metadata = obj["metadata"] as? JsonObject
        if (metadata != null) {
            val nestedUsage = metadata["usage"]
                ?: metadata["model_usage"]
                ?: metadata["modelUsage"]
                ?: metadata["usage_metadata"]
                ?: metadata["usageMetadata"]
            if (nestedUsage is JsonObject) return UsageContext(nestedUsage, metadata)
        }

        val direct = obj["usage"]
            ?: obj["model_usage"]
            ?: obj["modelUsage"]
            ?: obj["usage_metadata"]
            ?: obj["usageMetadata"]
        if (direct is JsonObject) return UsageContext(direct, obj, timestampContainer = metadata)

        val chatModel = obj["chat_model"] ?: obj["chatModel"]
        if (chatModel is JsonObject) {
            val nestedUsage = chatModel["usage"]
                ?: chatModel["usage_metadata"]
                ?: chatModel["usageMetadata"]
            if (nestedUsage is JsonObject) return UsageContext(nestedUsage, chatModel)
        }

        return null
    }

    private fun parseUsageObject(
        usage: JsonObject,
        defaultTs: String,
        conversationId: String,
        appSource: String,
        modelContext: JsonObject? = null
    ): TokenEntry? {
        val reportedInput = readTokenField(
            usage,
            "input_tokens",
            "inputTokens",
            "prompt_tokens",
            "promptTokens",
            "prompt_token_count",
            "promptTokenCount",
            "input"
        )
        val aggregateOutput = readTokenField(
            usage,
            "output_tokens",
            "outputTokens",
            "completion_tokens",
            "completionTokens",
            "output"
        )
        val responseOutput = readTokenField(
            usage,
            "response_output_tokens",
            "responseOutputTokens",
            "candidates_token_count",
            "candidatesTokenCount"
        )
        val flatCacheRead = readTokenField(
            usage,
            "cache_read_tokens",
            "cacheReadTokens",
            "cache_read_input_tokens",
            "cacheReadInputTokens",
            "cache_read"
        )
        val rawCacheWrite = readTokenField(
            usage,
            "cache_write_tokens",
            "cacheWriteTokens",
            "cache_creation_input_tokens",
            "cacheCreationInputTokens",
            "cache_write"
        )
        val flatReasoning = readTokenField(
            usage,
            "thinking_output_tokens",
            "thinkingOutputTokens",
            "reasoning_tokens",
            "reasoningTokens",
            "thoughts_token_count",
            "thoughtsTokenCount",
            "thinking"
        )
        val detailedReasoning = readNestedTokenField(
            usage,
            objectKeys = arrayOf("completion_tokens_details", "completionTokensDetails", "output_tokens_details", "outputTokensDetails"),
            tokenKeys = arrayOf("reasoning_tokens", "reasoningTokens")
        )
        val reportedReasoning = if (detailedReasoning.known) detailedReasoning else flatReasoning
        val reportedTotal = readTokenField(
            usage,
            "total_tokens",
            "totalTokens",
            "total_token_count",
            "totalTokenCount"
        )
        val detailedCacheRead = readNestedTokenField(
            usage,
            objectKeys = arrayOf(
                "input_tokens_details",
                "inputTokensDetails",
                "prompt_tokens_details",
                "promptTokensDetails"
            ),
            tokenKeys = arrayOf("cached_tokens", "cachedTokens")
        )
        val geminiCacheRead = readTokenField(
            usage,
            "cached_content_token_count",
            "cachedContentTokenCount"
        )
        val rawCacheRead = when {
            detailedCacheRead.known -> detailedCacheRead
            geminiCacheRead.known -> geminiCacheRead
            else -> flatCacheRead
        }
        val inputIncludesCache = hasAnyKey(
            usage,
            "prompt_tokens",
            "promptTokens",
            "prompt_token_count",
            "promptTokenCount",
            "input_tokens_details",
            "inputTokensDetails",
            "prompt_tokens_details",
            "promptTokensDetails",
            "cached_content_token_count",
            "cachedContentTokenCount"
        )
        val cacheWithinReportedInput = !inputIncludesCache || !reportedInput.known ||
                saturatedSum(rawCacheRead.value, rawCacheWrite.value) <= reportedInput.value
        val inputValue = if (inputIncludesCache && reportedInput.known && cacheWithinReportedInput) {
            reportedInput.value - rawCacheRead.value - rawCacheWrite.value
        } else {
            reportedInput.value
        }
        val input = TokenFieldValue(inputValue, reportedInput.known)
        val cacheRead = if (cacheWithinReportedInput) rawCacheRead else TokenFieldValue(0L, known = false)
        val cacheWrite = if (cacheWithinReportedInput) rawCacheWrite else TokenFieldValue(0L, known = false)

        val rawOutputValue = aggregateOutput.value
        val reasoningValue = reportedReasoning.value
        val outputIncludesReasoning = reasoningValue > 0L && (
                detailedReasoning.known || hasAnyKey(usage, "thinking_output_tokens", "thinkingOutputTokens") ||
                        (reportedTotal.known && reportedTotal.value == reportedInput.value + rawOutputValue)
                )
        val inconsistentOutput = !responseOutput.known && aggregateOutput.known &&
                outputIncludesReasoning && reasoningValue > rawOutputValue
        val reasoning = if (inconsistentOutput) TokenFieldValue(0L, known = false) else reportedReasoning
        val effectiveOutputValue = when {
            inconsistentOutput -> rawOutputValue
            responseOutput.known -> responseOutput.value
            aggregateOutput.known && outputIncludesReasoning -> maxOf(0L, rawOutputValue - reasoningValue)
            else -> rawOutputValue
        }
        val output = TokenFieldValue(
            value = effectiveOutputValue,
            known = responseOutput.known || aggregateOutput.known
        )
        val attributedTotal = saturatedSum(
            inputValue,
            effectiveOutputValue,
            cacheRead.value,
            cacheWrite.value,
            reasoning.value
        )
        val unattributed = reportedTotal.value
            .takeIf { reportedTotal.known && it > attributedTotal }
            ?.minus(attributedTotal)
            ?: 0L

        if (attributedTotal == 0L && unattributed == 0L) return null

        val provider = observedString(usage, modelContext, "api_provider", "apiProvider", "provider")
        // 与 SQLite 的稳定标识保持一致，只读取 usage 自身，避免误用外层事件 ID。
        val responseId = getString(usage, "response_id", "responseId", "message_id", "messageId", "id")
        val ts = getString(usage, "created_at", "createdAt", "timestamp").ifBlank { defaultTs }
        // 宿主通用 model 字段可能是运行时槽位，不是服务商实际响应模型。
        val model = observedString(usage, modelContext, "model", "model_id", "modelId")
        val runtimeSlot = model?.takeIf { runtimeModelSlotPattern.matches(it) }
        val observation = ModelObservation(
            requestedModelId = observedString(
                usage,
                modelContext,
                "requested_model_id",
                "requestedModelId",
                "requested_model",
                "requestedModel"
            ),
            variantId = observedString(usage, modelContext, "variant_id", "variantId"),
            catalogModelId = observedString(usage, modelContext, "catalog_model_id", "catalogModelId"),
            runtimeModelId = observedString(
                usage,
                modelContext,
                "runtime_model_id",
                "runtimeModelId",
                "model_enum",
                "modelEnum"
            ) ?: runtimeSlot,
            bindingId = observedString(usage, modelContext, "binding_id", "bindingId"),
            providerConfigId = observedString(
                usage,
                modelContext,
                "provider_config_id",
                "providerConfigId"
            ),
            providerModelId = observedString(
                usage,
                modelContext,
                "provider_model_id",
                "providerModelId"
            ),
            responseModelId = observedString(
                usage,
                modelContext,
                "response_model",
                "responseModel"
            ) ?: model?.takeUnless { it == runtimeSlot },
            providerVendor = provider,
            displayName = observedString(usage, modelContext, "display_name", "displayName", "name")
        )

        return TokenEntry(
            responseId = responseId.takeIf { it.isNotBlank() },
            input = input.value,
            output = effectiveOutputValue,
            cacheRead = cacheRead.value,
            cacheWrite = cacheWrite.value,
            reasoning = reasoning.value,
            unattributed = unattributed,
            modelObservation = observation,
            missingUsageFields = missingUsageFields(input, output, cacheRead, cacheWrite, reasoning) +
                    if (inconsistentOutput) listOf("inconsistentOutput") else emptyList(),
            provider = provider.orEmpty(),
            timestamp = ts,
            conversationId = conversationId,
            appSource = appSource
        ).canonicalize(
            sharedAppSource = appSource,
            sharedConversationId = conversationId
        )
    }

    private fun saturatedSum(vararg values: Long): Long {
        var total = 0L
        for (value in values) {
            total = if (value > Long.MAX_VALUE - total) Long.MAX_VALUE else total + value
        }
        return total
    }

    private fun readTokenField(obj: JsonObject, vararg keys: String): TokenFieldValue {
        var hasValidZero = false
        for (key in keys) {
            val primitive = obj[key] as? JsonPrimitive ?: continue
            val parsed = primitive.longOrNull ?: primitive.contentOrNull?.toLongOrNull()
            when {
                parsed == null || parsed < 0L -> Unit
                parsed > 0L -> return TokenFieldValue(parsed, known = true)
                else -> hasValidZero = true
            }
        }
        return TokenFieldValue(0L, known = hasValidZero)
    }

    private fun readNestedTokenField(
        obj: JsonObject,
        objectKeys: Array<String>,
        tokenKeys: Array<String>
    ): TokenFieldValue {
        for (objectKey in objectKeys) {
            val nested = obj[objectKey] as? JsonObject ?: continue
            val value = readTokenField(nested, *tokenKeys)
            if (value.known) return value
        }
        return TokenFieldValue(0L, known = false)
    }

    private fun hasAnyKey(obj: JsonObject, vararg keys: String): Boolean =
        keys.any(obj::containsKey)

    private fun missingUsageFields(
        input: TokenFieldValue,
        output: TokenFieldValue,
        cacheRead: TokenFieldValue,
        cacheWrite: TokenFieldValue,
        reasoning: TokenFieldValue
    ): List<String> = buildList {
        if (!input.known) add("input")
        if (!output.known) add("output")
        if (!cacheRead.known) add("cache")
        if (!cacheWrite.known) add("cacheWrite")
        if (!reasoning.known) add("reasoning")
    }


    private fun getNestedCreatedAt(obj: JsonObject): String {
        val startMetadata = obj["chatStartMetadata"] ?: obj["chat_start_metadata"]
        return if (startMetadata is JsonObject) {
            getString(startMetadata, "createdAt", "created_at", "timestamp")
        } else {
            ""
        }
    }

    private fun getString(obj: JsonObject, vararg keys: String): String {
        for (k in keys) {
            val el = obj[k] ?: continue
            val str = el.jsonPrimitive.contentOrNull?.trim()
            if (!str.isNullOrEmpty()) return str
        }
        return ""
    }

    private fun observedString(
        usage: JsonObject,
        context: JsonObject?,
        vararg keys: String
    ): String? = getString(usage, *keys)
        .ifBlank { context?.let { getString(it, *keys) }.orEmpty() }
        .trim()
        .takeIf(String::isNotEmpty)

    private fun mergeTokenEntry(first: TokenEntry, second: TokenEntry): TokenEntry {
        // 输入与缓存、输出与思考存在包含关系，必须整组选择，不能逐项取最大值。
        fun selectGroup(fields: Set<String>, values: (TokenEntry) -> List<Long>): TokenEntry {
            val comparator = compareBy<TokenEntry> { entry -> -fields.count { it in entry.missingUsageFields } }
                .thenBy { entry -> saturatedSum(*values(entry).toLongArray()) }
                .thenBy { entry -> values(entry).joinToString(":") }
            return maxOf(first, second, comparator)
        }
        val inputFields = setOf("input", "cache", "cacheWrite")
        val outputFields = setOf("output", "reasoning", "inconsistentOutput")
        val inputEntry = selectGroup(inputFields) { listOf(it.input, it.cacheRead, it.cacheWrite) }
        val outputEntry = selectGroup(outputFields) { listOf(it.output, it.reasoning) }
        val missing = (inputEntry.missingUsageFields.filter { it in inputFields } +
                outputEntry.missingUsageFields.filter { it in outputFields } +
                (first.missingUsageFields + second.missingUsageFields).filter { it !in inputFields && it !in outputFields }).distinct()
        val input = inputEntry.input
        val output = outputEntry.output
        val cacheRead = inputEntry.cacheRead
        val cacheWrite = inputEntry.cacheWrite
        val reasoning = outputEntry.reasoning
        val reportedTotal = maxOf(first.totalTokens, second.totalTokens)
        val unattributed = (reportedTotal - saturatedSum(input, output, cacheRead, cacheWrite, reasoning))
            .coerceAtLeast(0L)
        return first.copy(
            responseId = first.responseId ?: second.responseId,
            input = input,
            output = output,
            cacheRead = cacheRead,
            cacheWrite = cacheWrite,
            reasoning = reasoning,
            unattributed = unattributed,
            modelObservation = mergeObservation(first.modelObservation, second.modelObservation),
            missingUsageFields = missing,
            provider = if (first.provider.isNotBlank()) first.provider else second.provider,
            timestamp = if (first.timestamp.isNotBlank()) first.timestamp else second.timestamp
        )
    }

    private fun mergeObservation(first: ModelObservation, second: ModelObservation): ModelObservation =
        ModelObservation(
            requestedModelId = first.requestedModelId.orSecond(second.requestedModelId),
            variantId = first.variantId.orSecond(second.variantId),
            catalogModelId = first.catalogModelId.orSecond(second.catalogModelId),
            runtimeModelId = first.runtimeModelId.orSecond(second.runtimeModelId),
            bindingId = first.bindingId.orSecond(second.bindingId),
            providerConfigId = first.providerConfigId.orSecond(second.providerConfigId),
            providerModelId = first.providerModelId.orSecond(second.providerModelId),
            responseModelId = first.responseModelId.orSecond(second.responseModelId),
            providerVendor = first.providerVendor.orSecond(second.providerVendor),
            displayName = first.displayName.orSecond(second.displayName),
            reasoningLevel = first.reasoningLevel ?: second.reasoningLevel
        )

    private fun String?.orSecond(second: String?): String? =
        this?.trim()?.takeIf(String::isNotEmpty)
            ?: second?.trim()?.takeIf(String::isNotEmpty)
}
