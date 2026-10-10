package com.yuzhiqiang.antigravity.proxy.encoder

import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import com.yuzhiqiang.antigravity.domain.model.proxy.mergeNonZero
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/** 将中立流事件编码为 Gemini/Cloud Code 响应。 */
object ResponseEncoder {
    private val json = Json { ignoreUnknownKeys = true }
    private val EXPLICITLY_FAILED_REASONS = setOf("FAILED", "ERROR", "CANCELLED", "CANCELED")
    private val NORMAL_FINISH_REASONS = setOf("STOP", "TOOL_CALL")

    class ResponseValidationException(val error: NeutralStreamChunk.Error) : IllegalArgumentException(error.message)

    /** 根据目标协议工厂化创建下发编码器。 */
    fun newStreamEncoder(
        protocol: com.yuzhiqiang.antigravity.domain.model.ProviderProtocol,
        cloudCodeEnvelope: Boolean = false,
        modelVersion: String? = null
    ): DownstreamResponseEncoder {
        return when (protocol) {
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.OPENAI_CHAT_COMPLETIONS ->
                OpenAiChatStreamEncoder(modelVersion)
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.ANTHROPIC_MESSAGES ->
                ClaudeMessagesStreamEncoder(modelVersion)
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.OPENAI_RESPONSES ->
                OpenAiResponsesStreamEncoder(modelVersion)
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.GEMINI_GENERATE_CONTENT ->
                GeminiStreamEncoder(cloudCodeEnvelope, modelVersion)
        }
    }

    /** 默认创建 GeminiStreamEncoder 保证原有调用兼容。 */
    fun newStreamEncoder(
        cloudCodeEnvelope: Boolean = false,
        modelVersion: String? = null
    ): GeminiStreamEncoder {
        return GeminiStreamEncoder(cloudCodeEnvelope, modelVersion)
    }

    /** 将非流式中立事件聚合为目标协议的 JSON 响应。 */
    fun encodeChunksToJsonResult(
        protocol: com.yuzhiqiang.antigravity.domain.model.ProviderProtocol,
        chunks: List<NeutralStreamChunk>,
        modelVersion: String? = null,
        cloudCodeEnvelope: Boolean = false
    ): Result<String> {
        return when (protocol) {
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.GEMINI_GENERATE_CONTENT ->
                encodeChunksToGeminiJsonResult(chunks, modelVersion, cloudCodeEnvelope)
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.OPENAI_CHAT_COMPLETIONS ->
                encodeChunksToOpenAiJsonResult(chunks, modelVersion)
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.ANTHROPIC_MESSAGES ->
                encodeChunksToClaudeJsonResult(chunks, modelVersion)
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.OPENAI_RESPONSES ->
                encodeChunksToResponsesJsonResult(chunks, modelVersion)
        }
    }

    fun encodeErrorToJson(
        protocol: com.yuzhiqiang.antigravity.domain.model.ProviderProtocol,
        message: String,
        statusCode: Int,
        cloudCodeEnvelope: Boolean = false
    ): String {
        return when (protocol) {
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.GEMINI_GENERATE_CONTENT ->
                encodeErrorToGeminiJson(message, statusCode, cloudCodeEnvelope)
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.OPENAI_CHAT_COMPLETIONS ->
                buildJsonObject {
                    put("error", buildJsonObject {
                        put("message", message)
                        put("type", "api_error")
                        put("code", statusCode)
                    })
                }.toString()
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.ANTHROPIC_MESSAGES ->
                buildJsonObject {
                    put("type", "error")
                    put("error", buildJsonObject {
                        put("type", "api_error")
                        put("message", message)
                    })
                }.toString()
            com.yuzhiqiang.antigravity.domain.model.ProviderProtocol.OPENAI_RESPONSES ->
                buildJsonObject {
                    put("error", buildJsonObject {
                        put("message", message)
                        put("code", statusCode)
                    })
                }.toString()
        }
    }

    /** 将非流式中立事件聚合为一个 Gemini JSON 响应。 */
    fun encodeChunksToGeminiJson(
        chunks: List<NeutralStreamChunk>,
        modelVersion: String? = null,
        cloudCodeEnvelope: Boolean = false
    ): String {
        return encodeChunksToGeminiJsonResult(chunks, modelVersion, cloudCodeEnvelope).getOrElse { error ->
            encodeErrorToGeminiJson(
                error.message ?: "Invalid tool arguments",
                (error as? ResponseValidationException)?.error?.statusCode ?: 502,
                cloudCodeEnvelope
            )
        }
    }

    /** 非流式编码结果，保留服务器可识别的结果校验与工具解析错误。 */
    fun encodeChunksToGeminiJsonResult(
        chunks: List<NeutralStreamChunk>,
        modelVersion: String? = null,
        cloudCodeEnvelope: Boolean = false
    ): Result<String> {
        val candidates = linkedMapOf<Int, CandidateBuffer>()
        var usage: NeutralUsage? = null
        var responseModelId: String? = null
        var hasDeliverable = false
        var hasReasoningContent = false
        fun candidate(index: Int): CandidateBuffer = candidates.getOrPut(index) { CandidateBuffer() }
        chunks.forEach { chunk ->
            hasDeliverable = hasDeliverable || isDeliverableContent(chunk)
            when (chunk) {
                is NeutralStreamChunk.ResponseMetadata -> responseModelId = chunk.responseModelId
                is NeutralStreamChunk.TextDelta -> candidate(chunk.choiceIndex).parts.add(
                    buildJsonObject { put("text", chunk.text) }
                )

                is NeutralStreamChunk.ReasoningDelta -> {
                    if (chunk.thinkingText.isNotBlank()) hasReasoningContent = true
                    candidate(chunk.choiceIndex).parts.add(
                        buildJsonObject {
                            put("thought", true)
                            put("text", chunk.thinkingText)
                            chunk.signature?.let { put("thoughtSignature", it) }
                        }
                    )
                }

                is NeutralStreamChunk.InlineDataDelta -> candidate(chunk.choiceIndex).parts.add(
                    buildJsonObject {
                        put("inlineData", buildJsonObject {
                            put("mimeType", chunk.mimeType)
                            put("data", chunk.base64Data)
                        })
                    }
                )

                is NeutralStreamChunk.ToolCallDelta -> {
                    val pending = candidate(chunk.choiceIndex).toolCalls.getOrPut(chunk.index) { PendingToolCall() }
                    if (pending.isComplete && toolDeltaConflicts(pending, chunk)) {
                        return Result.failure(ResponseValidationException(adapterError("工具调用完成后收到参数追加或元数据冲突")))
                    }
                    if (!chunk.id.isNullOrBlank()) pending.id = chunk.id
                    if (!chunk.name.isNullOrBlank()) pending.name = chunk.name
                    pending.arguments.append(chunk.argsText)
                    pending.isComplete = pending.isComplete ||
                            (chunk.isComplete && isNormalFinishReason(candidate(chunk.choiceIndex).finishReason))
                }

                is NeutralStreamChunk.Completed -> {
                    usage = usage.mergeNonZero(chunk.usage)
                    if (chunk.finishReason != null || chunk.usage == null || candidates.isEmpty() || chunk.choiceIndex in candidates) {
                        val buffer = candidate(chunk.choiceIndex)
                        buffer.finishReason = mergeFinishReason(buffer.finishReason, chunk.finishReason)
                        if (chunk.finishReason != null && isNormalFinishReason(buffer.finishReason)) {
                            buffer.toolCalls.values.forEach { it.isComplete = true }
                        }
                    }
                }

                // 错误不是模型正文，不能被后续内容反转为成功。
                is NeutralStreamChunk.Error -> return Result.failure(ResponseValidationException(chunk))
            }
        }
        return try {
            candidates.values.forEach { buffer ->
                // 截断或安全阻断不能把未完成工具变成一次可执行调用；已完成工具仍须保留。
                buffer.toolCalls.toSortedMap().values
                    .filter { it.isComplete || isNormalFinishReason(buffer.finishReason) }
                    .forEach { call ->
                        val arguments = toolArguments(call).getOrElse {
                            throw ResponseValidationException(adapterError(it.message ?: "Invalid tool arguments"))
                        }
                        buffer.parts.add(functionCallPart(call, arguments))
                        hasDeliverable = true
                    }
            }
            validationError(hasDeliverable, candidates.values.map { it.finishReason }, hasReasoningContent)?.let {
                throw ResponseValidationException(it)
            }
            val response = buildJsonObject {
                put("candidates", buildJsonArray {
                    candidates.toSortedMap().forEach { (choiceIndex, buffer) ->
                        val effectiveFinishReason = if (buffer.toolCalls.isNotEmpty() && isNormalFinishReason(buffer.finishReason)) {
                            "TOOL_CALL"
                        } else {
                            finishReasonValue(buffer.finishReason)
                        }
                        add(buildJsonObject {
                            put("index", choiceIndex)
                            put("content", buildJsonObject {
                                put("role", "model")
                                put("parts", JsonArrayBuilderCompat.from(buffer.parts))
                            })
                            put("finishReason", effectiveFinishReason)
                        })
                    }
                })
                (responseModelId ?: modelVersion)?.takeIf { it.isNotBlank() }?.let { put("modelVersion", it) }
                usage?.let { put("usageMetadata", usageMetadata(it)) }
            }
            Result.success(if (cloudCodeEnvelope) wrapEnvelope(response).toString() else response.toString())
        } catch (error: Exception) {
            Result.failure(error)
        }
    }

    fun encodeErrorToGeminiJson(message: String, statusCode: Int, cloudCodeEnvelope: Boolean = false): String {
        return errorPayload(statusCode, message, false).toString()
    }

    private fun isDeliverableContent(chunk: NeutralStreamChunk): Boolean = when (chunk) {
        is NeutralStreamChunk.TextDelta -> chunk.text.isNotBlank()
        is NeutralStreamChunk.InlineDataDelta -> chunk.mimeType.isNotBlank() && chunk.base64Data.isNotBlank()
        else -> false
    }

    private fun validationError(
        hasDeliverable: Boolean,
        finishReasons: Collection<String?>,
        hasReasoning: Boolean = false
    ): NeutralStreamChunk.Error? {
        val explicitlyFailed = finishReasons.any { it?.uppercase() in EXPLICITLY_FAILED_REASONS }
        if (hasDeliverable && !explicitlyFailed) return null
        val reasons = finishReasons.map(::finishReasonValue)
        val message = when {
            explicitlyFailed -> "failed_upstream_response: 上游明确报告响应失败。"
            "SAFETY" in reasons -> "blocked_upstream_response: 上游安全策略阻断了响应，未返回可用结果。"
            "MAX_TOKENS" in reasons -> "truncated_upstream_response: 上游响应被截断，未返回可用结果。"
            "OTHER" in reasons -> "failed_upstream_response: 上游响应异常结束，未返回可用结果。"
            hasReasoning -> return null
            else -> "empty_upstream_response: 上游响应已结束，但未返回可用的正文、工具调用或媒体结果，请重试。"
        }
        return NeutralStreamChunk.Error(
            message,
            if (message.startsWith("empty_upstream_response:")) 502 else 422,
            source = StreamErrorSource.UPSTREAM_RESPONSE
        )
    }

    private fun isNormalFinishReason(reason: String?): Boolean = finishReasonValue(reason) in NORMAL_FINISH_REASONS

    // Anthropic 的 message_stop 可能再次给出通用 stop，不能覆盖先前的截断或安全阻断。
    private fun mergeFinishReason(previous: String?, next: String?): String? =
        if (!isNormalFinishReason(previous)) previous else next ?: previous

    private fun adapterError(message: String): NeutralStreamChunk.Error =
        NeutralStreamChunk.Error(message, 502, source = StreamErrorSource.STUDIO_ADAPTER)

    private fun toolArguments(call: PendingToolCall, rawArguments: String = call.arguments.toString()): Result<JsonObject> =
        if (call.name.isNullOrBlank()) Result.failure(IllegalArgumentException("Tool call name must not be blank"))
        else parseArguments(rawArguments)

    private fun toolDeltaConflicts(call: PendingToolCall, chunk: NeutralStreamChunk.ToolCallDelta): Boolean =
        chunk.argsText.isNotEmpty() || (!chunk.id.isNullOrBlank() && chunk.id != call.id) ||
                (!chunk.name.isNullOrBlank() && chunk.name != call.name)

    private fun finishReasonValue(value: String?): String {
        return when (value?.uppercase()) {
            "STOP", "END_TURN", "STOP_SEQUENCE" -> "STOP"
            "MAX_TOKENS", "MAX_OUTPUT_TOKENS", "MAX_OUTPUT_TOKEN", "LENGTH", "INCOMPLETE" -> "MAX_TOKENS"
            "TOOL_CALL", "TOOL_CALLS", "TOOL_USE", "FUNCTION_CALL", "FUNCTION_CALLS" -> "TOOL_CALL"
            "SAFETY", "CONTENT_FILTER", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII", "RECITATION", "REFUSAL",
            "IMAGE_SAFETY", "IMAGE_PROHIBITED_CONTENT" -> "SAFETY"

            "OTHER" -> "OTHER"
            null -> "STOP"
            else -> "OTHER"
        }
    }

    private fun usageMetadata(usage: NeutralUsage): JsonObject {
        return buildJsonObject {
            val prompt = (usage.inputTokens ?: 0L) +
                    (usage.cacheReadTokens ?: 0L) +
                    (usage.cacheWriteTokens ?: 0L)
            val output = usage.outputTokens ?: 0L
            val reasoning = usage.reasoningTokens ?: 0L
            put("promptTokenCount", prompt)
            put("candidatesTokenCount", output)
            usage.reasoningTokens?.let { put("thoughtsTokenCount", it) }
            put("totalTokenCount", usage.totalTokens ?: prompt + output + reasoning)
            usage.cacheReadTokens?.let { put("cachedContentTokenCount", it) }
        }
    }

    private fun parseArguments(value: String): Result<JsonObject> {
        if (value.isBlank()) return Result.success(JsonObject(emptyMap()))
        return try {
            val parsed = json.parseToJsonElement(value)
            if (parsed is JsonObject) {
                Result.success(parsed)
            } else {
                Result.failure(IllegalArgumentException("Tool arguments must be a JSON object"))
            }
        } catch (error: Exception) {
            Result.failure(IllegalArgumentException("Failed to parse tool arguments JSON: ${error.message}", error))
        }
    }

    private fun functionCallPart(call: PendingToolCall, arguments: JsonObject): JsonElement {
        return buildJsonObject {
            put("functionCall", buildJsonObject {
                call.id?.let { put("id", it) }
                put("name", call.name ?: "")
                put("args", arguments)
            })
        }
    }

    private fun toolCallPayload(candidateIndex: Int, id: String?, name: String?, arguments: JsonObject): JsonObject {
        return buildJsonObject {
            put("candidates", buildJsonArray {
                add(buildJsonObject {
                    put("index", candidateIndex)
                    put("content", buildJsonObject {
                        put("role", "model")
                        put("parts", buildJsonArray {
                            add(buildJsonObject {
                                put("functionCall", buildJsonObject {
                                    id?.let { put("id", it) }
                                    put("name", name ?: "")
                                    put("args", arguments)
                                })
                            })
                        })
                    })
                })
            })
        }
    }

    private fun errorPayload(statusCode: Int, message: String, cloudCodeEnvelope: Boolean): JsonObject {
        val payload = buildJsonObject {
            put("error", buildJsonObject {
                put("code", statusCode)
                put("category", errorCategory(statusCode, message))
                put("message", message)
            })
        }
        return if (cloudCodeEnvelope) wrapEnvelope(payload) else payload
    }

    private fun errorCategory(statusCode: Int, message: String): String {
        return when {
            message.contains("stream", ignoreCase = true) || message.contains("SSE", ignoreCase = true) ||
                    message.contains(
                        "tool arguments",
                        ignoreCase = true
                    ) || message.contains("流") -> "stream_interrupted"

            message.contains("unsupported", ignoreCase = true) || message.contains("不支持") -> "unsupported_feature"
            statusCode == 400 -> "invalid_request"
            statusCode == 401 || statusCode == 403 -> "authentication"
            statusCode == 404 -> "model_not_found"
            statusCode == 408 || statusCode == 504 -> "timeout"
            statusCode == 413 -> "payload_too_large"
            statusCode == 422 -> "unsupported_feature"
            statusCode == 429 -> "rate_limit"
            statusCode in 500..599 -> "upstream_server_error"
            else -> "internal"
        }
    }

    private fun sse(payload: JsonObject): String = "data: ${payload}\n\n"

    private fun wrapEnvelope(payload: JsonObject): JsonObject {
        return buildJsonObject {
            put("response", payload)
            put("traceId", "")
            put("metadata", buildJsonObject {})
        }
    }

    private data class PendingToolCall(
        var id: String? = null,
        var name: String? = null,
        val arguments: StringBuilder = StringBuilder(),
        var isComplete: Boolean = false
    )

    private data class CandidateBuffer(
        val parts: MutableList<JsonElement> = mutableListOf(),
        val toolCalls: MutableMap<Int, PendingToolCall> = linkedMapOf(),
        var finishReason: String? = null
    )

    /**
     * 工具调用参数在请求内聚合，并把 Finish 延迟到上游流真正结束时再发出。
     *
     * byok 的流事件把候选完成与整个响应结束分开处理：多个候选可以分别完成，
     * 最终 usage 也只能在 ResponseEnd 时确定。Studio 因此不能在第一个 Completed
     * 上直接关闭 SSE，否则会丢掉后续候选和最后一帧 usage。
     */
    class GeminiStreamEncoder internal constructor(
        private val cloudCodeEnvelope: Boolean,
        private var modelVersion: String?
    ) : DownstreamResponseEncoder {
        private val pendingToolCalls = linkedMapOf<Pair<Int, Int>, PendingToolCall>()
        private val emittedToolCalls = mutableSetOf<Pair<Int, Int>>()
        override var emittedToolCallCount: Int = 0
            private set
        // 与本次工具帧对应，复用解析后的参数；统计序列化留给后台。
        override var encodedToolContent: List<EncodedToolContent> = emptyList()
            private set
        private val finishReasons = linkedMapOf<Int, String?>()
        private var streamFinished = false
        private var lastUsage: NeutralUsage? = null
        private var hasDeliverableContent = false
        private var hasReasoningContent = false
        override var failureError: NeutralStreamChunk.Error? = null
            private set
        val failureStatusCode: Int? get() = failureError?.statusCode
        val failureMessage: String? get() = failureError?.message

        override fun encode(chunk: NeutralStreamChunk): List<String> {
            encodedToolContent = emptyList()
            if (streamFinished) return emptyList()
            hasDeliverableContent = hasDeliverableContent || isDeliverableContent(chunk)
            return when (chunk) {
                is NeutralStreamChunk.ResponseMetadata -> {
                    modelVersion = chunk.responseModelId
                    emptyList()
                }

                is NeutralStreamChunk.TextDelta -> listOf(encodeTextDeltaFast(chunk.choiceIndex, chunk.text))
                is NeutralStreamChunk.ReasoningDelta -> {
                    if (chunk.thinkingText.isNotBlank()) hasReasoningContent = true
                    listOf(
                        sse(wrapIfNeeded(thinkingPayload(chunk.choiceIndex, chunk.thinkingText, chunk.signature)))
                    )
                }

                is NeutralStreamChunk.InlineDataDelta -> listOf(
                    sse(
                        wrapIfNeeded(
                            inlinePayload(
                                chunk.choiceIndex,
                                chunk.mimeType,
                                chunk.base64Data
                            )
                        )
                    )
                )

                is NeutralStreamChunk.ToolCallDelta -> encodeToolCallDelta(chunk)
                is NeutralStreamChunk.Error -> {
                    failureError = chunk
                    streamFinished = true
                    val frames = mutableListOf<String>()
                    val sourceLabel = when (chunk.source) {
                        StreamErrorSource.UPSTREAM_RESPONSE -> "上游返回错误"
                        StreamErrorSource.UPSTREAM_TRANSPORT -> "上游连接异常"
                        StreamErrorSource.UPSTREAM_PROTOCOL -> "上游响应格式异常"
                        StreamErrorSource.STUDIO_ADAPTER -> "Studio 协议适配异常"
                        StreamErrorSource.STUDIO_PROXY -> "Studio 代理内部异常"
                        StreamErrorSource.REQUEST_CANCELLED -> "请求取消"
                        StreamErrorSource.DOWNSTREAM_TRANSPORT -> "下游连接异常"
                    }
                    val errorText = "\n\n[$sourceLabel (${chunk.statusCode})]: ${chunk.message}"
                    val errorPayload = buildJsonObject {
                        put("candidates", buildJsonArray {
                            add(buildJsonObject {
                                put("index", 0)
                                put("content", buildJsonObject {
                                    put("role", "model")
                                    put("parts", buildJsonArray {
                                        add(buildJsonObject { put("text", errorText) })
                                    })
                                })
                            })
                        })
                        put("error", buildJsonObject {
                            put("code", chunk.statusCode)
                            put("source", chunk.source.name)
                            put("category", errorCategory(chunk.statusCode, chunk.message))
                            put("message", chunk.message)
                        })
                        modelVersion?.takeIf { it.isNotBlank() }?.let { put("modelVersion", it) }
                    }
                    frames.add(sse(wrapIfNeeded(errorPayload)))
                    val candidateIndexes = linkedSetOf<Int>().apply {
                        addAll(finishReasons.keys)
                        addAll(pendingToolCalls.keys.map { it.first })
                        if (isEmpty()) add(0)
                    }
                    val finishPayload = buildJsonObject {
                        put("candidates", buildJsonArray {
                            candidateIndexes.toSortedSet().forEach { choiceIndex ->
                                add(buildJsonObject {
                                    put("index", choiceIndex)
                                    put("content", buildJsonObject {
                                        put("role", "model")
                                        put("parts", buildJsonArray {
                                            add(buildJsonObject { put("text", "") })
                                        })
                                    })
                                    put("finishReason", finishReasonValue(finishReasons[choiceIndex])
                                        .takeUnless { isNormalFinishReason(it) } ?: "OTHER")
                                })
                            }
                        })
                        modelVersion?.takeIf { it.isNotBlank() }?.let { put("modelVersion", it) }
                        lastUsage?.let { put("usageMetadata", usageMetadata(it)) }
                    }
                    frames.add(sse(wrapIfNeeded(finishPayload)))
                    if (!cloudCodeEnvelope) {
                        frames.add("data: [DONE]\n\n")
                    }
                    frames
                }

                is NeutralStreamChunk.Completed -> {
                    lastUsage = lastUsage.mergeNonZero(chunk.usage)
                    // Gemini/OpenAI 可能在所有候选已经结束后单独发送 usage-only
                    // 帧；它只更新最终 usage，不应凭空创建 index=0 候选。
                    if (!(chunk.finishReason == null && chunk.usage != null &&
                                finishReasons.isNotEmpty() && chunk.choiceIndex !in finishReasons)
                    ) {
                        finishReasons[chunk.choiceIndex] = mergeFinishReason(
                            finishReasons[chunk.choiceIndex], chunk.finishReason
                        )
                    }
                    if (chunk.finishReason != null && isNormalFinishReason(finishReasons[chunk.choiceIndex])) {
                        flushToolCalls(chunk.choiceIndex)
                    } else emptyList()
                }
            }
        }

        companion object {
            const val MAX_SINGLE_TOOL_ARGUMENT_CHARS = 16 * 1024 * 1024
            const val MAX_PENDING_TOOL_CALLS = 1000
        }

        private fun encodeToolCallDelta(chunk: NeutralStreamChunk.ToolCallDelta): List<String> {
            val key = chunk.choiceIndex to chunk.index
            if (!pendingToolCalls.containsKey(key) && pendingToolCalls.size >= MAX_PENDING_TOOL_CALLS) {
                return encode(adapterError("单请求工具调用总数超出系统限制 ($MAX_PENDING_TOOL_CALLS)"))
            }
            val pending = pendingToolCalls.getOrPut(key) { PendingToolCall() }
            if (key in emittedToolCalls) {
                if (toolDeltaConflicts(pending, chunk)) {
                    return encode(adapterError("工具调用完成后收到参数追加或元数据冲突"))
                }
                return emptyList()
            }
            if (!chunk.id.isNullOrBlank()) pending.id = chunk.id
            if (!chunk.name.isNullOrBlank()) pending.name = chunk.name
            if (pending.arguments.length + chunk.argsText.length > MAX_SINGLE_TOOL_ARGUMENT_CHARS) {
                return encode(adapterError("单工具参数累计字符数超出系统限制 ($MAX_SINGLE_TOOL_ARGUMENT_CHARS)"))
            }
            pending.arguments.append(chunk.argsText)
            return if (chunk.isComplete) flushToolCalls(chunk.choiceIndex, chunk.index) else emptyList()
        }

        private fun flushToolCalls(choiceIndex: Int? = null, toolIndex: Int? = null): List<String> {
            val calls = pendingToolCalls.filter { (key, _) ->
                key !in emittedToolCalls && isNormalFinishReason(finishReasons[key.first]) &&
                        (choiceIndex == null || key.first == choiceIndex) &&
                        (toolIndex == null || key.second == toolIndex)
            }.toSortedMap(compareBy<Pair<Int, Int>> { it.first }.thenBy { it.second })
            val frames = mutableListOf<String>()
            val toolContent = mutableListOf<EncodedToolContent>()
            // 同批参数全部合法才释放，避免编码失败时把未写出的工具误记为已发送。
            for ((key, pending) in calls) {
                val rawArguments = pending.arguments.toString()
                val arguments = toolArguments(pending, rawArguments)
                if (arguments.isFailure) {
                    return encode(adapterError(arguments.exceptionOrNull()?.message ?: "Invalid tool arguments"))
                }
                frames.add(sse(wrapIfNeeded(toolCallPayload(
                    key.first, pending.id, pending.name, arguments.getOrThrow()
                ))))
                toolContent.add(EncodedToolContent(pending.name.orEmpty(), arguments.getOrThrow(), rawArguments.length,
                    pending.id, key.first, key.second))
            }
            emittedToolCalls.addAll(calls.keys)
            emittedToolCallCount += calls.size
            encodedToolContent = toolContent
            return frames
        }

        /** 结束上游流，刷新所有工具调用、候选 Finish、最终 usage 与 DONE。 */
        override fun finish(): List<String> {
            encodedToolContent = emptyList()
            if (streamFinished || failureStatusCode != null) return emptyList()
            val frames = mutableListOf<String>()
            val candidateIndexes = linkedSetOf<Int>().apply {
                addAll(finishReasons.keys)
                addAll(pendingToolCalls.keys.map { key -> key.first })
                if (isEmpty()) add(0)
            }
            frames.addAll(flushToolCalls())
            if (failureStatusCode != null) return frames
            validationError(
                hasDeliverableContent || emittedToolCallCount > 0,
                finishReasons.values,
                hasReasoningContent
            )?.let {
                return encode(it)
            }
            val toolCandidateIndexes = emittedToolCalls.map { key -> key.first }.toSet()
            val finishPayload = buildJsonObject {
                put("candidates", buildJsonArray {
                    candidateIndexes.toSortedSet().forEach { choiceIndex ->
                        val finishReason = if (choiceIndex in toolCandidateIndexes && isNormalFinishReason(finishReasons[choiceIndex])) {
                            "TOOL_CALL"
                        } else {
                            finishReasonValue(finishReasons[choiceIndex])
                        }
                        add(buildJsonObject {
                            put("index", choiceIndex)
                            put("content", buildJsonObject {
                                put("role", "model")
                                put("parts", buildJsonArray {
                                    add(buildJsonObject { put("text", "") })
                                })
                            })
                            put("finishReason", finishReason)
                        })
                    }
                })
                modelVersion?.takeIf { it.isNotBlank() }?.let { put("modelVersion", it) }
                lastUsage?.let { put("usageMetadata", usageMetadata(it)) }
            }
            frames.add(sse(wrapIfNeeded(finishPayload)))
            if (!cloudCodeEnvelope) frames.add("data: [DONE]\n\n")
            streamFinished = true
            return frames
        }

        private fun wrapIfNeeded(payload: JsonObject): JsonObject {
            return if (cloudCodeEnvelope) wrapEnvelope(payload) else payload
        }

        private fun encodeTextDeltaFast(choiceIndex: Int, text: String): String {
            val escapedText = kotlinx.serialization.json.JsonPrimitive(text).toString()
            val escapedModel = modelVersion?.takeIf { it.isNotBlank() }?.let { kotlinx.serialization.json.JsonPrimitive(it).toString() }
            val inner = if (escapedModel != null) {
                "{\"candidates\":[{\"index\":$choiceIndex,\"content\":{\"role\":\"model\",\"parts\":[{\"text\":$escapedText}]}}],\"modelVersion\":$escapedModel}"
            } else {
                "{\"candidates\":[{\"index\":$choiceIndex,\"content\":{\"role\":\"model\",\"parts\":[{\"text\":$escapedText}]}}]}"
            }
            val formatted = if (cloudCodeEnvelope) {
                "{\"response\":$inner}"
            } else {
                inner
            }
            return "data: $formatted\n\n"
        }

        private fun thinkingPayload(index: Int, text: String, signature: String?): JsonObject = buildJsonObject {
            put("candidates", buildJsonArray {
                add(buildJsonObject {
                    put("index", index)
                    put("content", buildJsonObject {
                        put("role", "model")
                        put("parts", buildJsonArray {
                            add(buildJsonObject {
                                put("thought", true)
                                put("text", text)
                                signature?.let { put("thoughtSignature", it) }
                            })
                        })
                    })
                })
            })
            modelVersion?.takeIf { it.isNotBlank() }?.let { put("modelVersion", it) }
        }

        private fun inlinePayload(index: Int, mimeType: String, data: String): JsonObject = buildJsonObject {
            put("candidates", buildJsonArray {
                add(buildJsonObject {
                    put("index", index)
                    put("content", buildJsonObject {
                        put("role", "model")
                        put("parts", buildJsonArray {
                            add(buildJsonObject {
                                put("inlineData", buildJsonObject {
                                    put("mimeType", mimeType)
                                    put("data", data)
                                })
                            })
                        })
                    })
                })
            })
            modelVersion?.takeIf { it.isNotBlank() }?.let { put("modelVersion", it) }
        }
    }

    private object JsonArrayBuilderCompat {
        fun from(elements: List<JsonElement>): kotlinx.serialization.json.JsonArray {
            return kotlinx.serialization.json.JsonArray(elements)
        }
    }

    private fun encodeChunksToOpenAiJsonResult(
        chunks: List<NeutralStreamChunk>,
        modelVersion: String?
    ): Result<String> {
        val errorChunk = chunks.filterIsInstance<NeutralStreamChunk.Error>().firstOrNull()
        if (errorChunk != null) return Result.failure(ResponseValidationException(errorChunk))

        val textBuilder = StringBuilder()
        var reasoningText: String? = null
        var usage: NeutralUsage? = null
        var responseModelId: String? = null
        val toolCalls = linkedMapOf<Int, PendingToolCall>()
        var finishReason = "stop"

        chunks.forEach { chunk ->
            when (chunk) {
                is NeutralStreamChunk.ResponseMetadata -> responseModelId = chunk.responseModelId
                is NeutralStreamChunk.TextDelta -> textBuilder.append(chunk.text)
                is NeutralStreamChunk.ReasoningDelta -> reasoningText = (reasoningText ?: "") + chunk.thinkingText
                is NeutralStreamChunk.ToolCallDelta -> {
                    val pending = toolCalls.getOrPut(chunk.index) { PendingToolCall() }
                    if (!chunk.id.isNullOrBlank()) pending.id = chunk.id
                    if (!chunk.name.isNullOrBlank()) pending.name = chunk.name
                    pending.arguments.append(chunk.argsText)
                    pending.isComplete = pending.isComplete || chunk.isComplete
                }
                is NeutralStreamChunk.Completed -> {
                    usage = usage.mergeNonZero(chunk.usage)
                    chunk.finishReason?.let { finishReason = it.lowercase() }
                }
                else -> Unit
            }
        }

        val effectiveFinishReason = if (toolCalls.isNotEmpty()) "tool_calls" else finishReason
        val response = buildJsonObject {
            put("id", "chatcmpl-${java.util.UUID.randomUUID().toString().replace("-", "").take(24)}")
            put("object", "chat.completion")
            put("created", System.currentTimeMillis() / 1000L)
            (responseModelId ?: modelVersion)?.takeIf { it.isNotBlank() }?.let { put("model", it) }
            put("choices", buildJsonArray {
                add(buildJsonObject {
                    put("index", 0)
                    put("message", buildJsonObject {
                        put("role", "assistant")
                        val content = textBuilder.toString()
                        if (content.isNotEmpty()) put("content", content) else put("content", kotlinx.serialization.json.JsonNull)
                        reasoningText?.let { put("reasoning_content", it) }
                        if (toolCalls.isNotEmpty()) {
                            put("tool_calls", buildJsonArray {
                                toolCalls.toSortedMap().forEach { (idx, call) ->
                                    add(buildJsonObject {
                                        put("id", call.id ?: "call_$idx")
                                        put("type", "function")
                                        put("function", buildJsonObject {
                                            put("name", call.name.orEmpty())
                                            put("arguments", call.arguments.toString())
                                        })
                                    })
                                }
                            })
                        }
                    })
                    put("finish_reason", effectiveFinishReason)
                })
            })
            usage?.let {
                put("usage", buildJsonObject {
                    put("prompt_tokens", (it.inputTokens ?: 0L) + (it.cacheReadTokens ?: 0L))
                    put("completion_tokens", it.outputTokens ?: 0L)
                    put("total_tokens", it.totalTokens ?: ((it.inputTokens ?: 0L) + (it.outputTokens ?: 0L)))
                })
            }
        }
        return Result.success(response.toString())
    }

    private fun encodeChunksToClaudeJsonResult(
        chunks: List<NeutralStreamChunk>,
        modelVersion: String?
    ): Result<String> {
        val errorChunk = chunks.filterIsInstance<NeutralStreamChunk.Error>().firstOrNull()
        if (errorChunk != null) return Result.failure(ResponseValidationException(errorChunk))

        val textBuilder = StringBuilder()
        var usage: NeutralUsage? = null
        var responseModelId: String? = null
        val toolCalls = linkedMapOf<Int, PendingToolCall>()
        var stopReason = "end_turn"

        chunks.forEach { chunk ->
            when (chunk) {
                is NeutralStreamChunk.ResponseMetadata -> responseModelId = chunk.responseModelId
                is NeutralStreamChunk.TextDelta -> textBuilder.append(chunk.text)
                is NeutralStreamChunk.ToolCallDelta -> {
                    val pending = toolCalls.getOrPut(chunk.index) { PendingToolCall() }
                    if (!chunk.id.isNullOrBlank()) pending.id = chunk.id
                    if (!chunk.name.isNullOrBlank()) pending.name = chunk.name
                    pending.arguments.append(chunk.argsText)
                    pending.isComplete = pending.isComplete || chunk.isComplete
                }
                is NeutralStreamChunk.Completed -> {
                    usage = usage.mergeNonZero(chunk.usage)
                    chunk.finishReason?.let { stopReason = it.lowercase() }
                }
                else -> Unit
            }
        }

        val effectiveStopReason = if (toolCalls.isNotEmpty()) "tool_use" else stopReason
        val response = buildJsonObject {
            put("id", "msg_${java.util.UUID.randomUUID().toString().replace("-", "").take(24)}")
            put("type", "message")
            put("role", "assistant")
            (responseModelId ?: modelVersion)?.takeIf { it.isNotBlank() }?.let { put("model", it) }
            put("content", buildJsonArray {
                val text = textBuilder.toString()
                if (text.isNotEmpty()) {
                    add(buildJsonObject {
                        put("type", "text")
                        put("text", text)
                    })
                }
                toolCalls.toSortedMap().forEach { (idx, call) ->
                    val rawArgs = call.arguments.toString()
                    val parsed = runCatching { json.parseToJsonElement(rawArgs) as? JsonObject }.getOrNull()
                        ?: JsonObject(emptyMap())
                    add(buildJsonObject {
                        put("type", "tool_use")
                        put("id", call.id ?: "toolu_$idx")
                        put("name", call.name.orEmpty())
                        put("input", parsed)
                    })
                }
            })
            put("stop_reason", effectiveStopReason)
            put("stop_sequence", kotlinx.serialization.json.JsonNull)
            put("usage", buildJsonObject {
                put("input_tokens", usage?.inputTokens ?: 0L)
                put("output_tokens", usage?.outputTokens ?: 0L)
            })
        }
        return Result.success(response.toString())
    }

    private fun encodeChunksToResponsesJsonResult(
        chunks: List<NeutralStreamChunk>,
        modelVersion: String?
    ): Result<String> {
        val errorChunk = chunks.filterIsInstance<NeutralStreamChunk.Error>().firstOrNull()
        if (errorChunk != null) return Result.failure(ResponseValidationException(errorChunk))

        val textBuilder = StringBuilder()
        var usage: NeutralUsage? = null
        var responseModelId: String? = null
        val toolCalls = linkedMapOf<Int, PendingToolCall>()

        chunks.forEach { chunk ->
            when (chunk) {
                is NeutralStreamChunk.ResponseMetadata -> responseModelId = chunk.responseModelId
                is NeutralStreamChunk.TextDelta -> textBuilder.append(chunk.text)
                is NeutralStreamChunk.ToolCallDelta -> {
                    val pending = toolCalls.getOrPut(chunk.index) { PendingToolCall() }
                    if (!chunk.id.isNullOrBlank()) pending.id = chunk.id
                    if (!chunk.name.isNullOrBlank()) pending.name = chunk.name
                    pending.arguments.append(chunk.argsText)
                    pending.isComplete = pending.isComplete || chunk.isComplete
                }
                is NeutralStreamChunk.Completed -> usage = usage.mergeNonZero(chunk.usage)
                else -> Unit
            }
        }

        val response = buildJsonObject {
            put("id", "resp_${java.util.UUID.randomUUID().toString().replace("-", "").take(24)}")
            put("status", "completed")
            (responseModelId ?: modelVersion)?.takeIf { it.isNotBlank() }?.let { put("model", it) }
            put("output", buildJsonArray {
                val text = textBuilder.toString()
                if (text.isNotEmpty()) {
                    add(buildJsonObject {
                        put("id", "msg_${java.util.UUID.randomUUID().toString().replace("-", "").take(16)}")
                        put("type", "message")
                        put("role", "assistant")
                        put("content", buildJsonArray {
                            add(buildJsonObject {
                                put("type", "output_text")
                                put("text", text)
                            })
                        })
                    })
                }
                toolCalls.toSortedMap().forEach { (idx, call) ->
                    val rawName = call.name.orEmpty()
                    val (actualName, namespace) = if (rawName.contains("__")) {
                        val parts = rawName.split("__", limit = 2)
                        parts[1] to parts[0]
                    } else {
                        rawName to null
                    }
                    add(buildJsonObject {
                        put("id", call.id ?: "call_$idx")
                        put("type", "function_call")
                        put("name", actualName)
                        namespace?.let { put("namespace", it) }
                        put("arguments", call.arguments.toString())
                        put("status", "completed")
                    })
                }
            })
            usage?.let {
                put("usage", buildJsonObject {
                    put("input_tokens", (it.inputTokens ?: 0L) + (it.cacheReadTokens ?: 0L))
                    put("output_tokens", it.outputTokens ?: 0L)
                    put("total_tokens", it.totalTokens ?: ((it.inputTokens ?: 0L) + (it.outputTokens ?: 0L)))
                })
            }
        }
        return Result.success(response.toString())
    }
}
